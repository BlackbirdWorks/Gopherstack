package fsx

import "context"

// --- cluster peers ---

type clusterPeerOutput struct {
	ClusterPeer *ClusterPeer `json:"ClusterPeer"`
}

func (h *Handler) handleCreateClusterPeer(_ context.Context, in *createClusterPeerInput) (*clusterPeerOutput, error) {
	p, err := h.Backend.CreateClusterPeer(in)
	if err != nil {
		return nil, err
	}

	return &clusterPeerOutput{ClusterPeer: p}, nil
}

func (h *Handler) handleUpdateClusterPeer(_ context.Context, in *updateClusterPeerInput) (*clusterPeerOutput, error) {
	p, err := h.Backend.UpdateClusterPeer(in)
	if err != nil {
		return nil, err
	}

	return &clusterPeerOutput{ClusterPeer: p}, nil
}

type deleteClusterPeerInput struct {
	ClusterPeerID      string `json:"ClusterPeerId"`
	ClientRequestToken string `json:"ClientRequestToken,omitempty"`
}

type deleteClusterPeerOutput struct {
	ClusterPeerID string `json:"ClusterPeerId"`
	Lifecycle     string `json:"Lifecycle"`
}

func (h *Handler) handleDeleteClusterPeer(
	_ context.Context, in *deleteClusterPeerInput,
) (*deleteClusterPeerOutput, error) {
	if err := h.Backend.DeleteClusterPeer(in.ClusterPeerID); err != nil {
		return nil, err
	}

	return &deleteClusterPeerOutput{ClusterPeerID: in.ClusterPeerID, Lifecycle: lifecycleDeleting}, nil
}

type describeClusterPeersInput struct {
	NextToken      string       `json:"NextToken,omitempty"`
	Filters        []wireFilter `json:"Filters,omitempty"`
	ClusterPeerIDs []string     `json:"ClusterPeerIds,omitempty"`
	MaxResults     int32        `json:"MaxResults,omitempty"`
}

type describeClusterPeersOutput struct {
	NextToken    string         `json:"NextToken,omitempty"`
	ClusterPeers []*ClusterPeer `json:"ClusterPeers"`
}

func (h *Handler) handleDescribeClusterPeers(
	_ context.Context, in *describeClusterPeersInput,
) (*describeClusterPeersOutput, error) {
	items, next, err := h.Backend.DescribeClusterPeers(in.ClusterPeerIDs, in.Filters, in.MaxResults, in.NextToken)
	if err != nil {
		return nil, err
	}

	return &describeClusterPeersOutput{ClusterPeers: items, NextToken: next}, nil
}

// --- SnapMirror policies ---

type snapmirrorPolicyOutput struct {
	SnapmirrorPolicy *SnapmirrorPolicy `json:"SnapmirrorPolicy"`
}

func (h *Handler) handleCreateSnapmirrorPolicy(
	_ context.Context, in *createSnapmirrorPolicyInput,
) (*snapmirrorPolicyOutput, error) {
	p, err := h.Backend.CreateSnapmirrorPolicy(in)
	if err != nil {
		return nil, err
	}

	return &snapmirrorPolicyOutput{SnapmirrorPolicy: p}, nil
}

func (h *Handler) handleUpdateSnapmirrorPolicy(
	_ context.Context, in *updateSnapmirrorPolicyInput,
) (*snapmirrorPolicyOutput, error) {
	p, err := h.Backend.UpdateSnapmirrorPolicy(in)
	if err != nil {
		return nil, err
	}

	return &snapmirrorPolicyOutput{SnapmirrorPolicy: p}, nil
}

type deleteSnapmirrorPolicyInput struct {
	SnapmirrorPolicyID string `json:"SnapmirrorPolicyId"`
	ClientRequestToken string `json:"ClientRequestToken,omitempty"`
}

type deleteSnapmirrorPolicyOutput struct {
	Lifecycle          string `json:"Lifecycle"`
	SnapmirrorPolicyID string `json:"SnapmirrorPolicyId"`
}

func (h *Handler) handleDeleteSnapmirrorPolicy(
	_ context.Context, in *deleteSnapmirrorPolicyInput,
) (*deleteSnapmirrorPolicyOutput, error) {
	if err := h.Backend.DeleteSnapmirrorPolicy(in.SnapmirrorPolicyID); err != nil {
		return nil, err
	}

	return &deleteSnapmirrorPolicyOutput{SnapmirrorPolicyID: in.SnapmirrorPolicyID, Lifecycle: lifecycleDeleting}, nil
}

type describeSnapmirrorPoliciesInput struct {
	NextToken           string       `json:"NextToken,omitempty"`
	Filters             []wireFilter `json:"Filters,omitempty"`
	SnapmirrorPolicyIDs []string     `json:"SnapmirrorPolicyIds,omitempty"`
	MaxResults          int32        `json:"MaxResults,omitempty"`
}

type describeSnapmirrorPoliciesOutput struct {
	NextToken          string              `json:"NextToken,omitempty"`
	SnapmirrorPolicies []*SnapmirrorPolicy `json:"SnapmirrorPolicies"`
}

func (h *Handler) handleDescribeSnapmirrorPolicies(
	_ context.Context, in *describeSnapmirrorPoliciesInput,
) (*describeSnapmirrorPoliciesOutput, error) {
	items, next, err := h.Backend.DescribeSnapmirrorPolicies(
		in.SnapmirrorPolicyIDs,
		in.Filters,
		in.MaxResults,
		in.NextToken,
	)
	if err != nil {
		return nil, err
	}

	return &describeSnapmirrorPoliciesOutput{SnapmirrorPolicies: items, NextToken: next}, nil
}

// --- SnapMirror relationships ---

type snapmirrorRelationshipOutput struct {
	SnapmirrorRelationship *SnapmirrorRelationship `json:"SnapmirrorRelationship"`
}

func (h *Handler) handleCreateSnapmirrorRelationship(
	_ context.Context, in *createSnapmirrorRelationshipInput,
) (*snapmirrorRelationshipOutput, error) {
	r, err := h.Backend.CreateSnapmirrorRelationship(in)
	if err != nil {
		return nil, err
	}

	return &snapmirrorRelationshipOutput{SnapmirrorRelationship: r}, nil
}

func (h *Handler) handleUpdateSnapmirrorRelationship(
	_ context.Context, in *updateSnapmirrorRelationshipInput,
) (*snapmirrorRelationshipOutput, error) {
	r, err := h.Backend.UpdateSnapmirrorRelationship(in)
	if err != nil {
		return nil, err
	}

	return &snapmirrorRelationshipOutput{SnapmirrorRelationship: r}, nil
}

type deleteSnapmirrorRelationshipInput struct {
	SnapmirrorRelationshipID string `json:"SnapmirrorRelationshipId"`
	ClientRequestToken       string `json:"ClientRequestToken,omitempty"`
}

type deleteSnapmirrorRelationshipOutput struct {
	Lifecycle                string `json:"Lifecycle"`
	SnapmirrorRelationshipID string `json:"SnapmirrorRelationshipId"`
}

func (h *Handler) handleDeleteSnapmirrorRelationship(
	_ context.Context, in *deleteSnapmirrorRelationshipInput,
) (*deleteSnapmirrorRelationshipOutput, error) {
	if err := h.Backend.DeleteSnapmirrorRelationship(in.SnapmirrorRelationshipID); err != nil {
		return nil, err
	}

	return &deleteSnapmirrorRelationshipOutput{
		SnapmirrorRelationshipID: in.SnapmirrorRelationshipID, Lifecycle: lifecycleDeleting,
	}, nil
}

type describeSnapmirrorRelationshipsInput struct {
	NextToken                 string       `json:"NextToken,omitempty"`
	Filters                   []wireFilter `json:"Filters,omitempty"`
	SnapmirrorRelationshipIDs []string     `json:"SnapmirrorRelationshipIds,omitempty"`
	MaxResults                int32        `json:"MaxResults,omitempty"`
}

type describeSnapmirrorRelationshipsOutput struct {
	NextToken               string                    `json:"NextToken,omitempty"`
	SnapmirrorRelationships []*SnapmirrorRelationship `json:"SnapmirrorRelationships"`
}

func (h *Handler) handleDescribeSnapmirrorRelationships(
	_ context.Context, in *describeSnapmirrorRelationshipsInput,
) (*describeSnapmirrorRelationshipsOutput, error) {
	items, next, err := h.Backend.DescribeSnapmirrorRelationships(
		in.SnapmirrorRelationshipIDs, in.Filters, in.MaxResults, in.NextToken)
	if err != nil {
		return nil, err
	}

	return &describeSnapmirrorRelationshipsOutput{SnapmirrorRelationships: items, NextToken: next}, nil
}

// --- snapshot policies ---

type snapshotPolicyOutput struct {
	SnapshotPolicy *SnapshotPolicy `json:"SnapshotPolicy"`
}

func (h *Handler) handleCreateSnapshotPolicy(
	_ context.Context, in *createSnapshotPolicyInput,
) (*snapshotPolicyOutput, error) {
	p, err := h.Backend.CreateSnapshotPolicy(in)
	if err != nil {
		return nil, err
	}

	return &snapshotPolicyOutput{SnapshotPolicy: p}, nil
}

func (h *Handler) handleUpdateSnapshotPolicy(
	_ context.Context, in *updateSnapshotPolicyInput,
) (*snapshotPolicyOutput, error) {
	p, err := h.Backend.UpdateSnapshotPolicy(in)
	if err != nil {
		return nil, err
	}

	return &snapshotPolicyOutput{SnapshotPolicy: p}, nil
}

type deleteSnapshotPolicyInput struct {
	SnapshotPolicyID   string `json:"SnapshotPolicyId"`
	ClientRequestToken string `json:"ClientRequestToken,omitempty"`
}

type deleteSnapshotPolicyOutput struct {
	Lifecycle        string `json:"Lifecycle"`
	SnapshotPolicyID string `json:"SnapshotPolicyId"`
}

func (h *Handler) handleDeleteSnapshotPolicy(
	_ context.Context, in *deleteSnapshotPolicyInput,
) (*deleteSnapshotPolicyOutput, error) {
	if err := h.Backend.DeleteSnapshotPolicy(in.SnapshotPolicyID); err != nil {
		return nil, err
	}

	return &deleteSnapshotPolicyOutput{SnapshotPolicyID: in.SnapshotPolicyID, Lifecycle: lifecycleDeleting}, nil
}

type describeSnapshotPoliciesInput struct {
	NextToken         string       `json:"NextToken,omitempty"`
	Filters           []wireFilter `json:"Filters,omitempty"`
	SnapshotPolicyIDs []string     `json:"SnapshotPolicyIds,omitempty"`
	MaxResults        int32        `json:"MaxResults,omitempty"`
}

type describeSnapshotPoliciesOutput struct {
	NextToken        string            `json:"NextToken,omitempty"`
	SnapshotPolicies []*SnapshotPolicy `json:"SnapshotPolicies"`
}

func (h *Handler) handleDescribeSnapshotPolicies(
	_ context.Context, in *describeSnapshotPoliciesInput,
) (*describeSnapshotPoliciesOutput, error) {
	items, next, err := h.Backend.DescribeSnapshotPolicies(
		in.SnapshotPolicyIDs,
		in.Filters,
		in.MaxResults,
		in.NextToken,
	)
	if err != nil {
		return nil, err
	}

	return &describeSnapshotPoliciesOutput{SnapshotPolicies: items, NextToken: next}, nil
}

// --- SVM peers ---

type storageVirtualMachinePeerOutput struct {
	StorageVirtualMachinePeer *StorageVirtualMachinePeer `json:"StorageVirtualMachinePeer"`
}

func (h *Handler) handleCreateStorageVirtualMachinePeer(
	_ context.Context, in *createStorageVirtualMachinePeerInput,
) (*storageVirtualMachinePeerOutput, error) {
	p, err := h.Backend.CreateStorageVirtualMachinePeer(in)
	if err != nil {
		return nil, err
	}

	return &storageVirtualMachinePeerOutput{StorageVirtualMachinePeer: p}, nil
}

func (h *Handler) handleUpdateStorageVirtualMachinePeer(
	_ context.Context, in *updateStorageVirtualMachinePeerInput,
) (*storageVirtualMachinePeerOutput, error) {
	p, err := h.Backend.UpdateStorageVirtualMachinePeer(in)
	if err != nil {
		return nil, err
	}

	return &storageVirtualMachinePeerOutput{StorageVirtualMachinePeer: p}, nil
}

type deleteStorageVirtualMachinePeerInput struct {
	StorageVirtualMachinePeerID string `json:"StorageVirtualMachinePeerId"`
	ClientRequestToken          string `json:"ClientRequestToken,omitempty"`
}

type deleteStorageVirtualMachinePeerOutput struct {
	Lifecycle                   string `json:"Lifecycle"`
	StorageVirtualMachinePeerID string `json:"StorageVirtualMachinePeerId"`
}

func (h *Handler) handleDeleteStorageVirtualMachinePeer(
	_ context.Context, in *deleteStorageVirtualMachinePeerInput,
) (*deleteStorageVirtualMachinePeerOutput, error) {
	if err := h.Backend.DeleteStorageVirtualMachinePeer(in.StorageVirtualMachinePeerID); err != nil {
		return nil, err
	}

	return &deleteStorageVirtualMachinePeerOutput{
		StorageVirtualMachinePeerID: in.StorageVirtualMachinePeerID, Lifecycle: lifecycleDeleting,
	}, nil
}

type describeStorageVirtualMachinePeersInput struct {
	NextToken                    string       `json:"NextToken,omitempty"`
	Filters                      []wireFilter `json:"Filters,omitempty"`
	StorageVirtualMachinePeerIDs []string     `json:"StorageVirtualMachinePeerIds,omitempty"`
	MaxResults                   int32        `json:"MaxResults,omitempty"`
}

type describeStorageVirtualMachinePeersOutput struct {
	NextToken                  string                       `json:"NextToken,omitempty"`
	StorageVirtualMachinePeers []*StorageVirtualMachinePeer `json:"StorageVirtualMachinePeers"`
}

func (h *Handler) handleDescribeStorageVirtualMachinePeers(
	_ context.Context, in *describeStorageVirtualMachinePeersInput,
) (*describeStorageVirtualMachinePeersOutput, error) {
	items, next, err := h.Backend.DescribeStorageVirtualMachinePeers(
		in.StorageVirtualMachinePeerIDs, in.Filters, in.MaxResults, in.NextToken)
	if err != nil {
		return nil, err
	}

	return &describeStorageVirtualMachinePeersOutput{StorageVirtualMachinePeers: items, NextToken: next}, nil
}
