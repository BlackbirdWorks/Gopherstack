package timestreaminfluxdb

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"slices"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

const (
	engineV3Enterprise = "INFLUXDB_V3_ENTERPRISE"
	unionEnterprise    = "InfluxDBv3Enterprise"
	defaultPortV3      = 8181

	modeIngest  = "INGEST"
	modeQuery   = "QUERY"
	modeCompact = "COMPACT"
	modeProcess = "PROCESS"

	minGroupCount  = 1
	maxGroupCount  = 13
	maxGroupModes  = 4
	minIngestNodes = 1
	maxIngestNodes = 4
	maxQueryNodes  = 14
)

// NodeGroup is a set of identical nodes of an InfluxDB 3 Enterprise cluster.
type NodeGroup struct {
	InstanceType  string   `json:"instanceType"`
	InstanceModes []string `json:"instanceModes"`
	Count         int32    `json:"count"`
}

// DeploymentConfig is the compute topology of an InfluxDB 3 Enterprise cluster.
type DeploymentConfig struct {
	NodeGroups []NodeGroup `json:"nodeGroups"`
}

func (d *DeploymentConfig) clone() *DeploymentConfig {
	if d == nil {
		return nil
	}

	out := &DeploymentConfig{NodeGroups: make([]NodeGroup, len(d.NodeGroups))}
	for i, g := range d.NodeGroups {
		g.InstanceModes = slices.Clone(g.InstanceModes)
		out.NodeGroups[i] = g
	}

	return out
}

// node is one provisioned node of a topology.
type node struct {
	instanceType string
	modes        []string
}

func (d *DeploymentConfig) nodes() []node {
	var out []node

	for _, g := range d.NodeGroups {
		for range g.Count {
			out = append(out, node{instanceType: g.InstanceType, modes: slices.Clone(g.InstanceModes)})
		}
	}

	return out
}

func (d *DeploymentConfig) setInstanceType(t string) {
	for i := range d.NodeGroups {
		d.NodeGroups[i].InstanceType = t
	}
}

type nodeGroupIn struct {
	Count         *int32   `json:"count"`
	InstanceType  string   `json:"instanceType"`
	InstanceModes []string `json:"instanceModes"`
}

type enterpriseDeploymentIn struct {
	NodeGroups []nodeGroupIn `json:"nodeGroups"`
}

// deploymentIn is the DeploymentConfiguration union as sent by clients.
type deploymentIn map[string]jsontext.Value

func validGroupModes() []string {
	return []string{modeIngest, modeQuery, modeCompact, modeProcess}
}

// deployment validates a present union and returns the topology it describes.
func deployment(in deploymentIn) (*DeploymentConfig, error) {
	raw, ok := in[unionEnterprise]
	if !ok || len(in) != 1 {
		return nil, invalid("deploymentConfiguration must hold exactly one member: %s", unionEnterprise)
	}

	var ent enterpriseDeploymentIn

	if err := json.Unmarshal(raw, &ent, jsonx.V1()); err != nil {
		return nil, invalid("deploymentConfiguration.%s is malformed: %v", unionEnterprise, err)
	}

	cfg := &DeploymentConfig{NodeGroups: make([]NodeGroup, 0, len(ent.NodeGroups))}

	for _, g := range ent.NodeGroups {
		if g.Count == nil {
			return nil, invalid("nodeGroups[].count is required")
		}

		cfg.NodeGroups = append(cfg.NodeGroups, NodeGroup{
			Count: *g.Count, InstanceType: g.InstanceType, InstanceModes: slices.Clone(g.InstanceModes),
		})
	}

	if err := validateDeployment(cfg); err != nil {
		return nil, err
	}

	return cfg, nil
}

func validateDeployment(cfg *DeploymentConfig) error {
	if len(cfg.NodeGroups) == 0 {
		return invalid("nodeGroups must hold at least one node group")
	}

	var ingest, query, compact int32

	for _, g := range cfg.NodeGroups {
		modes, err := validateGroup(g)
		if err != nil {
			return err
		}

		ingest += countIf(modes[modeIngest], g.Count)
		query += countIf(modes[modeQuery], g.Count)
		compact += countIf(modes[modeCompact], g.Count)
	}

	if ingest < minIngestNodes || ingest > maxIngestNodes {
		return invalid("the cluster must include %d to %d nodes with the %s mode",
			minIngestNodes, maxIngestNodes, modeIngest)
	}

	if query > maxQueryNodes {
		return invalid("the cluster must include 0 to %d nodes with the %s mode", maxQueryNodes, modeQuery)
	}

	if compact != 1 {
		return invalid("the cluster must include exactly one node with the %s mode", modeCompact)
	}

	return nil
}

// validateGroup checks one node group and returns its set of modes.
func validateGroup(g NodeGroup) (map[string]bool, error) {
	if g.Count < minGroupCount || g.Count > maxGroupCount {
		return nil, invalid("nodeGroups[].count must be between %d and %d", minGroupCount, maxGroupCount)
	}

	if err := oneOf("nodeGroups[].instanceType", g.InstanceType, instanceTypes()); err != nil {
		return nil, err
	}

	if len(g.InstanceModes) == 0 || len(g.InstanceModes) > maxGroupModes {
		return nil, invalid("nodeGroups[].instanceModes must hold between 1 and %d modes", maxGroupModes)
	}

	seen := map[string]bool{}

	for _, m := range g.InstanceModes {
		if err := oneOf("nodeGroups[].instanceModes", m, validGroupModes()); err != nil {
			return nil, err
		}

		if seen[m] {
			return nil, invalid("nodeGroups[].instanceModes must be unique")
		}

		seen[m] = true
	}

	return seen, nil
}

func countIf(cond bool, n int32) int32 {
	if cond {
		return n
	}

	return 0
}

type wNodeGroup struct {
	InstanceType  string   `json:"instanceType"`
	InstanceModes []string `json:"instanceModes"`
	Count         int32    `json:"count"`
}

type wEnterpriseDeployment struct {
	NodeGroups []wNodeGroup `json:"nodeGroups"`
}

// wDeployment is the DeploymentConfiguration union on the wire.
type wDeployment struct {
	Enterprise *wEnterpriseDeployment `json:"InfluxDBv3Enterprise"`
}

func wireDeployment(d *DeploymentConfig) *wDeployment {
	if d == nil {
		return nil
	}

	groups := make([]wNodeGroup, len(d.NodeGroups))
	for i, g := range d.NodeGroups {
		groups[i] = wNodeGroup{
			Count:         g.Count,
			InstanceType:  g.InstanceType,
			InstanceModes: slices.Clone(g.InstanceModes),
		}
	}

	return &wDeployment{Enterprise: &wEnterpriseDeployment{NodeGroups: groups}}
}
