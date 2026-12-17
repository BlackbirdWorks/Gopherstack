package sagemaker

import (
	"context"
	"encoding/json/v2"
	"slices"
	"sort"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	"github.com/blackbirdworks/gopherstack/pkgs/store"
)

const (
	clusterOpStatusInProgress = "InProgress"
	clusterOpStatusDone       = "Done"
	clusterOpTypeScaling      = "Scaling"
	clusterOpTypeDeepHealth   = "DeepHealthCheck"

	moveMaxNodes      = 50
	operationIDHexLen = 32
)

// ClusterScalingConfiguration holds instance counts of an instance group.
type ClusterScalingConfiguration struct {
	CurrentCount *int32 `json:"CurrentCount,omitempty"`
	MinCount     *int32 `json:"MinCount,omitempty"`
	TargetCount  *int32 `json:"TargetCount,omitempty"`
}

// ClusterOperationScalingDetail records one instance group's scaling.
type ClusterOperationScalingDetail struct {
	Desired           *ClusterScalingConfiguration `json:"Desired,omitempty"`
	Original          *ClusterScalingConfiguration `json:"Original,omitempty"`
	InstanceGroupName string                       `json:"InstanceGroupName"`
	Status            string                       `json:"Status"`
}

// ClusterOperationHealthCheck records a deep health check request for an instance group.
type ClusterOperationHealthCheck struct {
	InstanceGroupName string   `json:"InstanceGroupName"`
	DeepHealthChecks  []string `json:"DeepHealthChecks"`
	InstanceIDs       []string `json:"InstanceIds,omitempty"`
}

// ClusterOperation records a scaling operation or deep health check on a cluster.
type ClusterOperation struct {
	CreationTime           awstime.EpochTime               `json:"CreationTime"`
	MoveResult             *MoveClusterNodesResult         `json:"MoveResult,omitempty"`
	MoveIdem               idemKey                         `json:"MoveIdem"`
	ClusterArn             string                          `json:"ClusterArn"`
	OperationID            string                          `json:"OperationId"`
	Status                 string                          `json:"Status"`
	Type                   string                          `json:"Type"`
	ScalingDetails         []ClusterOperationScalingDetail `json:"ScalingDetails,omitempty"`
	DeepHealthCheckDetails []ClusterOperationHealthCheck   `json:"DeepHealthCheckDetails,omitempty"`
}

func clusterOperationKey(v *ClusterOperation) string { return v.ClusterArn + "|" + v.OperationID }

func (b *InMemoryBackend) clusterOperationsStore(r string) *store.Table[ClusterOperation] {
	return regionTable(b.registry, b.clusterOperations, "clusterOperations", r, clusterOperationKey)
}

func (b *InMemoryBackend) clusterOperationsStoreRO(r string) *store.Table[ClusterOperation] {
	return regionTableRO(b.clusterOperations, r, clusterOperationKey)
}

func cloneClusterOperation(o *ClusterOperation) *ClusterOperation {
	cp := *o
	cp.ScalingDetails = slices.Clone(o.ScalingDetails)
	cp.DeepHealthCheckDetails = slices.Clone(o.DeepHealthCheckDetails)

	return &cp
}

// dropClusterDependentsLocked removes the extensions and operations of a deleted cluster.
func (b *InMemoryBackend) dropClusterDependentsLocked(region, clusterARN string) {
	exts := b.clusterExtensionsStore(region)
	for _, e := range exts.All() {
		if e.ClusterArn == clusterARN {
			exts.Delete(e.Arn)
		}
	}

	ops := b.clusterOperationsStore(region)
	for _, o := range ops.All() {
		if o.ClusterArn == clusterARN {
			ops.Delete(clusterOperationKey(o))
		}
	}
}

// groupCountsLocked returns the node count per instance group.
func groupCountsLocked(c *Cluster) map[string]int32 {
	counts := map[string]int32{}

	for _, n := range c.Nodes {
		counts[n.InstanceGroupName]++
	}

	for _, ig := range c.InstanceGroups {
		if _, ok := counts[ig.InstanceGroupName]; !ok {
			counts[ig.InstanceGroupName] = 0
		}
	}

	return counts
}

// scalingDetailsBetween lists the groups whose node count differs between two snapshots.
func scalingDetailsBetween(before, after map[string]int32) []ClusterOperationScalingDetail {
	names := make([]string, 0, len(before)+len(after))

	for n := range before {
		names = append(names, n)
	}

	for n := range after {
		if _, ok := before[n]; !ok {
			names = append(names, n)
		}
	}

	sort.Strings(names)

	var out []ClusterOperationScalingDetail

	for _, n := range names {
		from, to := before[n], after[n]
		if from == to {
			continue
		}

		out = append(out, ClusterOperationScalingDetail{
			InstanceGroupName: n,
			Status:            clusterOpStatusDone,
			Original:          &ClusterScalingConfiguration{CurrentCount: &from, TargetCount: &from},
			Desired:           &ClusterScalingConfiguration{CurrentCount: &to, TargetCount: &to},
		})
	}

	return out
}

// recordClusterOperationLocked stores an operation for the cluster and returns it.
func (b *InMemoryBackend) recordClusterOperationLocked(region string, op ClusterOperation) *ClusterOperation {
	op.OperationID = awsid.NewN("", operationIDHexLen)
	op.CreationTime = awstime.NewEpochTime(time.Now())
	stored := cloneClusterOperation(&op)
	b.clusterOperationsStore(region).Put(stored)

	return stored
}

// recordScalingLocked records a Scaling operation when the group counts changed.
func (b *InMemoryBackend) recordScalingLocked(region string, c *Cluster, before map[string]int32) {
	details := scalingDetailsBetween(before, groupCountsLocked(c))
	if len(details) == 0 {
		return
	}

	b.recordClusterOperationLocked(region, ClusterOperation{
		ClusterArn: c.ClusterArn, Type: clusterOpTypeScaling, Status: clusterOpStatusDone, ScalingDetails: details,
	})
}

// recordHealthCheckLocked records a DeepHealthCheck operation that completes shortly after.
func (b *InMemoryBackend) recordHealthCheckLocked(region, clusterARN string, checks []ClusterOperationHealthCheck) {
	op := b.recordClusterOperationLocked(region, ClusterOperation{
		ClusterArn: clusterARN, Type: clusterOpTypeDeepHealth, Status: clusterOpStatusInProgress,
		DeepHealthCheckDetails: checks,
	})
	key := clusterOperationKey(op)

	b.advanceLocked("ClusterOperation.healthCheck", func() {
		if cur, ok := b.clusterOperationsStore(region).Get(key); ok && cur.Status == clusterOpStatusInProgress {
			cur.Status = clusterOpStatusDone
		}
	})
}

// DescribeClusterOperation returns one operation of a cluster.
func (b *InMemoryBackend) DescribeClusterOperation(
	ctx context.Context,
	cluster, operationID string,
) (*ClusterOperation, error) {
	region := getRegion(ctx, b.region)

	b.mu.RLock("DescribeClusterOperation")
	defer b.mu.RUnlock()

	c, err := b.resolveClusterLocked(region, cluster)
	if err != nil {
		return nil, err
	}

	op, ok := b.clusterOperationsStoreRO(region).Get(c.ClusterArn + "|" + operationID)
	if !ok {
		return nil, resourceNotFound("cluster operation", operationID)
	}

	return cloneClusterOperation(op), nil
}

// ListClusterOperationsParams holds ListClusterOperations filters.
type ListClusterOperationsParams struct {
	CreationTimeAfter  *time.Time
	CreationTimeBefore *time.Time
	Cluster            string
	SortOrder          string
	Status             string
	Type               string
	NextToken          string
	MaxResults         int32
}

// ListClusterOperations lists a cluster's operations by creation time.
func (b *InMemoryBackend) ListClusterOperations(
	ctx context.Context,
	p ListClusterOperationsParams,
) ([]*ClusterOperation, string, error) {
	region := getRegion(ctx, b.region)

	b.mu.RLock("ListClusterOperations")
	defer b.mu.RUnlock()

	c, err := b.resolveClusterLocked(region, p.Cluster)
	if err != nil {
		return nil, "", err
	}

	var list []*ClusterOperation

	for _, o := range b.clusterOperationsStoreRO(region).All() {
		if o.ClusterArn != c.ClusterArn || (p.Status != "" && o.Status != p.Status) ||
			(p.Type != "" && o.Type != p.Type) ||
			!timeWindowOK(o.CreationTime.Time, p.CreationTimeAfter, p.CreationTimeBefore) {
			continue
		}

		list = append(list, cloneClusterOperation(o))
	}

	desc := p.SortOrder == sortOrderDescending
	sort.Slice(list, func(i, j int) bool {
		less := list[i].CreationTime.Before(list[j].CreationTime.Time)
		if list[i].CreationTime.Equal(list[j].CreationTime.Time) {
			less = list[i].OperationID < list[j].OperationID
		}

		return less != desc
	})

	page, next := paginateSlice(list, p.NextToken, p.MaxResults)

	return page, next, nil
}

// MoveClusterNodesFailure is a node that could not be moved.
type MoveClusterNodesFailure struct {
	Code    string `json:"Code"`
	Message string `json:"Message"`
	NodeID  string `json:"NodeId"`
}

// MoveClusterNodesResult is the outcome of a MoveClusterNodes request.
type MoveClusterNodesResult struct {
	Failed                   []MoveClusterNodesFailure `json:"Failed,omitempty"`
	Successful               []string                  `json:"Successful,omitempty"`
	FailedNodeLogicalIDs     []MoveClusterNodesFailure `json:"FailedNodeLogicalIds,omitempty"`
	SuccessfulNodeLogicalIDs []string                  `json:"SuccessfulNodeLogicalIds,omitempty"`
}

// MoveClusterNodesOptions holds MoveClusterNodes input.
type MoveClusterNodesOptions struct {
	InstanceCount       *int32
	Idem                idemKey
	SourceCluster       string
	SourceInstanceGroup string
	TargetCluster       string
	TargetInstanceGroup string
	NodeIDs             []string
	NodeLogicalIDs      []string
}

func (o MoveClusterNodesOptions) validate() error {
	given := 0

	if len(o.NodeIDs) > 0 {
		given++
	}

	if len(o.NodeLogicalIDs) > 0 {
		given++
	}

	if o.InstanceCount != nil {
		given++
	}

	if given != 1 {
		return validationErr("specify exactly one of NodeIds, NodeLogicalIds or InstanceCount")
	}

	if len(o.NodeIDs) > moveMaxNodes || len(o.NodeLogicalIDs) > moveMaxNodes {
		return validationErr("at most %d nodes can be moved at once", moveMaxNodes)
	}

	if o.InstanceCount != nil && (*o.InstanceCount < 1 || *o.InstanceCount > moveMaxNodes) {
		return validationErr("InstanceCount must be between 1 and %d", moveMaxNodes)
	}

	return nil
}

func validateMoveClusterLocked(c *Cluster, role string) error {
	if c.ClusterStatus != clusterStatusInService {
		return validationErr("%s cluster %q must be InService", role, c.ClusterName)
	}

	if c.Orchestrator == nil || c.Orchestrator.Eks == nil || c.NodeProvisioningMode != nodeProvisioningContinuous {
		return validationErr(
			"%s cluster %q must use EKS orchestration and %s node provisioning",
			role,
			c.ClusterName,
			nodeProvisioningContinuous,
		)
	}

	return nil
}

func instanceGroupHasLocked(c *Cluster, name string) bool {
	return slices.ContainsFunc(
		c.InstanceGroups,
		func(ig ClusterInstanceGroup) bool { return ig.InstanceGroupName == name },
	)
}

func instanceGroupTypeLocked(c *Cluster, name string) string {
	for _, ig := range c.InstanceGroups {
		if ig.InstanceGroupName == name {
			return ig.InstanceType
		}
	}

	return ""
}

// selectMoveNodesLocked picks the nodes to move and the per-node failures.
func selectMoveNodesLocked(src, dst *Cluster, o MoveClusterNodesOptions) ([]string, []MoveClusterNodesFailure, error) {
	targetType := instanceGroupTypeLocked(dst, o.TargetInstanceGroup)

	eligible := func(id string) *MoveClusterNodesFailure {
		n, ok := src.Nodes[id]

		switch {
		case !ok || n.InstanceGroupName != o.SourceInstanceGroup:
			return &MoveClusterNodesFailure{
				Code:    "NodeIdNotFound",
				NodeID:  id,
				Message: "node not found in the source instance group",
			}
		case n.NodeStatus != statusRunning:
			return &MoveClusterNodesFailure{
				Code:    "InvalidNodeStatus",
				NodeID:  id,
				Message: "node status is " + n.NodeStatus,
			}
		case n.InstanceType != targetType:
			return &MoveClusterNodesFailure{
				Code:    "NodeInstanceTypeMismatch",
				NodeID:  id,
				Message: "node instance type differs from the target instance group",
			}
		}

		return nil
	}

	if o.InstanceCount != nil {
		var picked []string

		for _, id := range countNodeIDsInGroupLocked(src, o.SourceInstanceGroup) {
			if eligible(id) == nil && int32(len(picked)) < *o.InstanceCount { //nolint:gosec // bounded by moveMaxNodes
				picked = append(picked, id)
			}
		}

		if int32(len(picked)) < *o.InstanceCount { //nolint:gosec // bounded by moveMaxNodes
			return nil, nil, validationErr(
				"only %d nodes are eligible to move, fewer than InstanceCount %d",
				len(picked),
				*o.InstanceCount,
			)
		}

		return picked, nil, nil
	}

	var (
		ok     []string
		failed []MoveClusterNodesFailure
	)

	for _, id := range o.NodeIDs {
		if f := eligible(id); f != nil {
			failed = append(failed, *f)
		} else {
			ok = append(ok, id)
		}
	}

	if len(ok) == 0 {
		return nil, nil, validationErr("none of the specified nodes can be moved")
	}

	return ok, failed, nil
}

// adoptNodeLocked adds a moved node to c, keeping its ID unless c already uses it.
func adoptNodeLocked(c *Cluster, node *ClusterNode) {
	if c.Nodes[node.NodeID] != nil {
		node.NodeID = newClusterNode(c, node.InstanceType, node.InstanceGroupName).NodeID
	}

	c.Nodes[node.NodeID] = node
}

// findMoveRetryLocked returns the stored result of an earlier identical request.
func (b *InMemoryBackend) findMoveRetryLocked(region string, idem idemKey) (*MoveClusterNodesResult, bool, error) {
	if idem.ClientToken == "" {
		return nil, false, nil
	}

	for _, op := range b.clusterOperationsStoreRO(region).All() {
		if op.MoveResult == nil {
			continue
		}

		same, err := idem.matches(op.MoveIdem)
		if err != nil {
			return nil, false, err
		}

		if same {
			return op.MoveResult, true, nil
		}
	}

	return nil, false, nil
}

// MoveClusterNodes moves running nodes between instance groups, possibly across clusters.
func (b *InMemoryBackend) MoveClusterNodes(
	ctx context.Context,
	o MoveClusterNodesOptions,
) (*MoveClusterNodesResult, error) {
	if err := o.validate(); err != nil {
		return nil, err
	}

	region := getRegion(ctx, b.region)

	b.mu.Lock("MoveClusterNodes")
	defer b.mu.Unlock()

	if prior, ok, err := b.findMoveRetryLocked(region, o.Idem); err != nil || ok {
		return prior, err
	}

	src, err := b.resolveClusterLocked(region, o.SourceCluster)
	if err != nil {
		return nil, err
	}

	dst, err := b.resolveClusterLocked(region, o.TargetCluster)
	if err != nil {
		return nil, err
	}

	if err = firstErr(validateMoveClusterLocked(src, "source"), validateMoveClusterLocked(dst, "target")); err != nil {
		return nil, err
	}

	if !instanceGroupHasLocked(src, o.SourceInstanceGroup) || !instanceGroupHasLocked(dst, o.TargetInstanceGroup) {
		return nil, resourceNotFound("instance group", o.SourceInstanceGroup+" or "+o.TargetInstanceGroup)
	}

	if src == dst && o.SourceInstanceGroup == o.TargetInstanceGroup {
		return nil, validationErr("the target instance group must differ from the source instance group")
	}

	byLogical := len(o.NodeLogicalIDs) > 0
	if byLogical {
		o.NodeIDs = o.NodeLogicalIDs
	}

	ids, failed, err := selectMoveNodesLocked(src, dst, o)
	if err != nil {
		return nil, err
	}

	srcBefore, dstBefore := groupCountsLocked(src), groupCountsLocked(dst)
	moveNodesLocked(src, dst, ids, o.TargetInstanceGroup)

	result := newMoveResult(ids, failed, byLogical)

	b.recordMoveLocked(region, src, srcBefore, o, result)

	if dst != src {
		b.recordScalingLocked(region, dst, dstBefore)
	}

	return result, nil
}

func moveNodesLocked(src, dst *Cluster, ids []string, targetGroup string) {
	for _, id := range ids {
		node := src.Nodes[id]
		node.InstanceGroupName = targetGroup

		if src != dst {
			delete(src.Nodes, id)
			adoptNodeLocked(dst, node)
		}
	}
}

func newMoveResult(ids []string, failed []MoveClusterNodesFailure, byLogical bool) *MoveClusterNodesResult {
	if byLogical {
		return &MoveClusterNodesResult{SuccessfulNodeLogicalIDs: ids, FailedNodeLogicalIDs: failed}
	}

	return &MoveClusterNodesResult{Successful: ids, Failed: failed}
}

func (b *InMemoryBackend) recordMoveLocked(
	region string, src *Cluster, before map[string]int32, o MoveClusterNodesOptions, result *MoveClusterNodesResult,
) {
	b.recordClusterOperationLocked(region, ClusterOperation{
		ClusterArn: src.ClusterArn, Type: clusterOpTypeScaling, Status: clusterOpStatusDone,
		ScalingDetails: scalingDetailsBetween(before, groupCountsLocked(src)),
		MoveIdem:       o.Idem, MoveResult: result,
	})
}

// marshalMoveResult renders the result for the wire.
func marshalMoveResult(r *MoveClusterNodesResult) ([]byte, error) {
	out := map[string]any{}
	if r.SuccessfulNodeLogicalIDs != nil || r.FailedNodeLogicalIDs != nil {
		out["SuccessfulNodeLogicalIds"] = r.SuccessfulNodeLogicalIDs
	} else {
		out["Successful"] = r.Successful
	}

	if len(r.Failed) > 0 {
		out["Failed"] = r.Failed
	}

	if len(r.FailedNodeLogicalIDs) > 0 {
		out["FailedNodeLogicalIds"] = logicalFailures(r.FailedNodeLogicalIDs)
	}

	return json.Marshal(out, jsonx.V1())
}

func logicalFailures(in []MoveClusterNodesFailure) []map[string]string {
	out := make([]map[string]string, len(in))
	for i, f := range in {
		out[i] = map[string]string{"Code": f.Code, "Message": f.Message, "NodeLogicalId": f.NodeID}
	}

	return out
}
