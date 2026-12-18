package opensearch

import (
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
)

// GetDomainHealth returns computed health metrics for a domain.
//
// TotalShards/TotalUnAssignedShards/DataNodeCount/WarmNodeCount/
// ActiveAvailabilityZoneCount are all NumberOfShards/NumberOfNodes/NumberOfAZs
// shapes, which deserialize as JSON strings -- confirmed against
// aws-sdk-go-v2/service/opensearch@v1.75.4's deserializers.go
// (awsRestjson1_deserializeOpDocumentDescribeDomainHealthOutput). Emitting
// them as raw numbers failed DescribeDomainHealth's decode outright.
// "ActiveShards", "UnAssignedShards" (without "Total") and "DocumentCount"
// are not members of that shape at all -- dropped rather than renamed
// blind, since real AWS's DescribeDomainHealth genuinely has no per-domain
// document count.
func (b *InMemoryBackend) GetDomainHealth(domainName string) (map[string]any, error) {
	b.mu.RLock("GetDomainHealth")
	defer b.mu.RUnlock()

	d, exists := b.domains.Get(domainName)
	if !exists {
		return nil, fmt.Errorf("%w: Domain not found: %s", ErrDomainNotFound, domainName)
	}

	instanceCount := d.ClusterConfig.InstanceCount
	if instanceCount == 0 {
		instanceCount = 1
	}

	totalShards := instanceCount * defaultShardsPerNode

	warmNodes := 0
	if d.ClusterConfig.WarmEnabled {
		warmNodes = d.ClusterConfig.WarmCount
	}

	dedicatedMaster := d.ClusterConfig.DedicatedMasterEnabled

	return map[string]any{
		"DomainState":                 domainStatusActive,
		"TotalShards":                 strconv.Itoa(totalShards),
		"TotalUnAssignedShards":       strconv.Itoa(0),
		"DataNodeCount":               strconv.Itoa(instanceCount),
		"WarmNodeCount":               strconv.Itoa(warmNodes),
		"DedicatedMaster":             dedicatedMaster,
		"ActiveAvailabilityZoneCount": strconv.Itoa(1),
	}, nil
}

// GetDomainNodes returns a list of node descriptors based on cluster config.
func (b *InMemoryBackend) GetDomainNodes(domainName string) ([]map[string]any, error) {
	b.mu.RLock("GetDomainNodes")
	defer b.mu.RUnlock()

	d, exists := b.domains.Get(domainName)
	if !exists {
		return nil, fmt.Errorf("%w: Domain not found: %s", ErrDomainNotFound, domainName)
	}

	count := d.ClusterConfig.InstanceCount
	if count == 0 {
		count = 1
	}

	nodes := make([]map[string]any, 0, count)

	// StorageType/StorageVolumeType/StorageSize (real DomainNodesStatus,
	// opensearch@v1.75.4 types/types.go) only apply to EBS-backed nodes;
	// StorageVolumeType's real enum (standard/gp2/io1/gp3) has no "EBS" member.
	// EBS is assumed unless a request explicitly disabled it, matching most
	// real instance types (which require EBS storage).
	ebsEnabled := d.EBSOptions == nil || d.EBSOptions.EBSEnabled
	storageType := "Instance"
	storageVolumeType := ""
	storageSize := ""

	if ebsEnabled {
		storageType = "EBS"
		volumeSize := 0

		if d.EBSOptions != nil {
			storageVolumeType = d.EBSOptions.VolumeType
			volumeSize = d.EBSOptions.VolumeSize
		}

		if storageVolumeType == "" {
			storageVolumeType = "gp2"
		}

		storageSize = strconv.Itoa(volumeSize)
	}

	for i := range count {
		node := map[string]any{
			"NodeId":            fmt.Sprintf("node-%d", i),
			"NodeType":          nodeRoleData,
			jsonKeyInstanceType: d.ClusterConfig.InstanceType,
			"NodeStatus":        domainStatusActive,
			"StorageType":       storageType,
			"AvailabilityZone":  fmt.Sprintf("%sa", b.region),
		}

		if ebsEnabled {
			node["StorageVolumeType"] = storageVolumeType
			node["StorageSize"] = storageSize
		}

		nodes = append(nodes, node)
	}

	return nodes, nil
}

// GetDryRunProgress returns dry-run progress for a domain. Creates a default entry if none exists.
func (b *InMemoryBackend) GetDryRunProgress(domainName string) (*DryRunStatus, error) {
	b.mu.Lock("GetDryRunProgress")
	defer b.mu.Unlock()

	if !b.domains.Has(domainName) {
		return nil, fmt.Errorf("%w: Domain not found: %s", ErrDomainNotFound, domainName)
	}

	dr, exists := b.dryRuns.Get(domainName)
	if !exists {
		now := time.Now().UTC().Format(time.RFC3339)
		dr = &DryRunStatus{
			// DryRunId is a bare UUID (confirmed pattern on DryRunProgressStatus,
			// docs.aws.amazon.com/opensearch-service).
			DryRunID:           uuid.NewString(),
			DryRunStatus:       softwareUpdateCompleted,
			CreationDate:       now,
			UpdateDate:         now,
			ValidationFailures: []map[string]any{},
			DomainName:         domainName,
		}
		b.dryRuns.Put(dr)
	}

	if dr.ValidationFailures == nil {
		dr.ValidationFailures = []map[string]any{}
	}

	cp := *dr

	return &cp, nil
}

// GetChangeProgress returns the last change progress for a domain.
func (b *InMemoryBackend) GetChangeProgress(domainName string) (map[string]any, error) {
	b.mu.Lock("GetChangeProgress")
	defer b.mu.Unlock()

	d, exists := b.domains.Get(domainName)
	if !exists {
		return nil, fmt.Errorf("%w: Domain not found: %s", ErrDomainNotFound, domainName)
	}

	b.settleClonedLocked(d)

	changeID := d.LastChangeID
	if changeID == "" {
		changeID = changeProgressStub
	}

	// StartTime/LastUpdatedTime deserialize from a json.Number via
	// smithytime.ParseEpochSeconds -- confirmed against
	// aws-sdk-go-v2/service/opensearch@v1.75.4's deserializers.go
	// (awsRestjson1_deserializeDocumentChangeProgressStatusDetails). An
	// RFC3339 string failed GetChangeProgress's/GetDomainChangeProgress's
	// decode outright.
	now := awstime.Epoch(time.Now().UTC())

	out := map[string]any{
		"ChangeId":            changeID,
		jsonKeyStatus:         softwareUpdateCompleted,
		"CompletedProperties": []any{},
		"PendingProperties":   []any{},
		"TotalNumberOfStages": 0,
		"StartTime":           now,
		"LastUpdatedTime":     now,
	}

	if st := d.ClonedUpgrade; st != nil {
		out[jsonKeyStatus] = "PROCESSING"
		out["ClonedBlueGreenUpgradeDetails"] = st.Describe(b.clock())
		out["StartTime"], out["LastUpdatedTime"] = awstime.Epoch(st.StartedAt), awstime.Epoch(st.UpdatedAt)
	}

	return out, nil
}
