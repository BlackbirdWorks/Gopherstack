package fsx

import (
	"fmt"
	"slices"
	"time"
)

const (
	copyModeAllSourceSnapshots   = "COPY_ALL_SOURCE_SNAPSHOTS"
	copyModeLatestSourceSnapshot = "COPY_LATEST_SOURCE_SNAPSHOT"
	copyModeNoCreateOnSource     = "NO_CREATE_SNAPSHOT_ON_SOURCE"
)

// SnapmirrorPolicyRetentionRule mirrors types.SnapmirrorPolicyRetentionRule.
type SnapmirrorPolicyRetentionRule struct {
	Count            *int32  `json:"Count"`
	Label            *string `json:"Label"`
	CreationSchedule *string `json:"CreationSchedule,omitempty"`
}

type storedSnapmirrorPolicy struct {
	ReadyAt                   time.Time                       `json:"readyAt,omitzero"`
	SnapmirrorPolicyID        string                          `json:"snapmirrorPolicyId"`
	Name                      string                          `json:"name"`
	Scope                     string                          `json:"scope"`
	FileSystemID              string                          `json:"fileSystemId"`
	StorageVirtualMachineID   string                          `json:"storageVirtualMachineId,omitempty"`
	SnapshotCopyMode          string                          `json:"snapshotCopyMode,omitempty"`
	TransferSchedule          string                          `json:"transferSchedule,omitempty"`
	ResourceARN               string                          `json:"resourceArn"`
	UUID                      string                          `json:"uuid"`
	RetentionRules            []SnapmirrorPolicyRetentionRule `json:"retentionRules,omitempty"`
	ThrottleInKbps            int64                           `json:"throttleInKbps"`
	NetworkCompressionEnabled bool                            `json:"networkCompressionEnabled"`
}

// SnapmirrorPolicy is the wire shape of types.SnapmirrorPolicy.
type SnapmirrorPolicy struct {
	FileSystemID              string                          `json:"FileSystemId,omitempty"`
	Lifecycle                 string                          `json:"Lifecycle"`
	Name                      string                          `json:"Name"`
	ResourceARN               string                          `json:"ResourceARN"`
	Scope                     string                          `json:"Scope"`
	SnapmirrorPolicyID        string                          `json:"SnapmirrorPolicyId"`
	SnapshotCopyMode          string                          `json:"SnapshotCopyMode,omitempty"`
	StorageVirtualMachineID   string                          `json:"StorageVirtualMachineId,omitempty"`
	TransferSchedule          string                          `json:"TransferSchedule,omitempty"`
	UUID                      string                          `json:"UUID"`
	RetentionRules            []SnapmirrorPolicyRetentionRule `json:"RetentionRules,omitempty"`
	Tags                      []Tag                           `json:"Tags,omitempty"`
	ThrottleInKbps            int64                           `json:"ThrottleInKbps"`
	NetworkCompressionEnabled bool                            `json:"NetworkCompressionEnabled"`
}

func (p *storedSnapmirrorPolicy) scope() protectionScope {
	return protectionScope{scope: p.Scope, fsID: p.FileSystemID, svmID: p.StorageVirtualMachineID}
}

func (p *storedSnapmirrorPolicy) toPublic(tags map[string]string) *SnapmirrorPolicy {
	sc := p.scope()

	return &SnapmirrorPolicy{
		FileSystemID:              sc.publicFileSystemID(),
		Lifecycle:                 renderLifecycle(lifecycleCreated, p.ReadyAt),
		Name:                      p.Name,
		NetworkCompressionEnabled: p.NetworkCompressionEnabled,
		ResourceARN:               p.ResourceARN,
		RetentionRules:            slices.Clone(p.RetentionRules),
		Scope:                     p.Scope,
		SnapmirrorPolicyID:        p.SnapmirrorPolicyID,
		SnapshotCopyMode:          p.SnapshotCopyMode,
		StorageVirtualMachineID:   sc.publicSVMID(),
		Tags:                      tagsMapToSlice(tags),
		ThrottleInKbps:            p.ThrottleInKbps,
		TransferSchedule:          p.TransferSchedule,
		UUID:                      p.UUID,
	}
}

type createSnapmirrorPolicyInput struct {
	NetworkCompressionEnabled *bool                           `json:"NetworkCompressionEnabled,omitempty"`
	ThrottleInKbps            *int64                          `json:"ThrottleInKbps,omitempty"`
	Name                      string                          `json:"Name"`
	ClientRequestToken        string                          `json:"ClientRequestToken,omitempty"`
	FileSystemID              string                          `json:"FileSystemId,omitempty"`
	SnapshotCopyMode          string                          `json:"SnapshotCopyMode,omitempty"`
	StorageVirtualMachineID   string                          `json:"StorageVirtualMachineId,omitempty"`
	TransferSchedule          string                          `json:"TransferSchedule,omitempty"`
	RetentionRules            []SnapmirrorPolicyRetentionRule `json:"RetentionRules,omitempty"`
	Tags                      []Tag                           `json:"Tags,omitempty"`
}

func validateRetentionRules(rules []SnapmirrorPolicyRetentionRule, mode string) error {
	for _, r := range rules {
		if r.Count == nil || r.Label == nil || *r.Label == "" || *r.Count < 0 {
			return fmt.Errorf("%w: each retention rule needs a Label and a non-negative Count", ErrValidation)
		}
	}

	switch {
	case (mode == copyModeAllSourceSnapshots || mode == copyModeLatestSourceSnapshot) && len(rules) > 0:
		return fmt.Errorf("%w: RetentionRules can't be specified with SnapshotCopyMode %s", ErrValidation, mode)
	case mode == copyModeNoCreateOnSource && len(rules) == 0:
		return fmt.Errorf("%w: RetentionRules is required with SnapshotCopyMode %s", ErrValidation, mode)
	}

	return nil
}

func validateThrottle(v *int64) error {
	if v != nil && *v < 0 {
		return fmt.Errorf("%w: ThrottleInKbps must not be negative", ErrValidation)
	}

	return nil
}

func validateSnapmirrorPolicyCreate(in *createSnapmirrorPolicyInput) error {
	if in.Name == "" {
		return fmt.Errorf("%w: Name is required", ErrValidation)
	}

	if in.SnapshotCopyMode != "" {
		if err := requireOneOf("SnapshotCopyMode", in.SnapshotCopyMode,
			copyModeAllSourceSnapshots, copyModeLatestSourceSnapshot, copyModeNoCreateOnSource); err != nil {
			return err
		}
	}

	if err := validateThrottle(in.ThrottleInKbps); err != nil {
		return err
	}

	if err := validateRetentionRules(in.RetentionRules, in.SnapshotCopyMode); err != nil {
		return err
	}

	return validateCreateTags(in.Tags)
}

// CreateSnapmirrorPolicy creates a SnapMirror policy on a file system or SVM.
func (b *InMemoryBackend) CreateSnapmirrorPolicy(in *createSnapmirrorPolicyInput) (*SnapmirrorPolicy, error) {
	if err := validateSnapmirrorPolicyCreate(in); err != nil {
		return nil, err
	}

	b.mu.Lock("CreateSnapmirrorPolicy")
	defer b.mu.Unlock()

	fp, replayID, err := b.replayTokenLocked("CreateSnapmirrorPolicy", in.ClientRequestToken, in)
	if err != nil {
		return nil, err
	}

	if existing, ok := b.snapmirrorPolicies.Get(replayID); ok {
		return existing.toPublic(b.tags[existing.ResourceARN]), nil
	}

	sc, err := b.resolveScopeLocked(in.FileSystemID, in.StorageVirtualMachineID)
	if err != nil {
		return nil, err
	}

	if b.snapmirrorPolicyNameTakenLocked(sc, in.Name) {
		return nil, fmt.Errorf("%w: a SnapMirror policy named %s already exists", ErrValidation, in.Name)
	}

	id := newProtectionID("snapmirrorpolicy-")
	p := &storedSnapmirrorPolicy{
		ReadyAt:                 b.readyAt(),
		SnapmirrorPolicyID:      id,
		Name:                    in.Name,
		Scope:                   sc.scope,
		FileSystemID:            sc.fsID,
		StorageVirtualMachineID: sc.svmID,
		SnapshotCopyMode:        in.SnapshotCopyMode,
		TransferSchedule:        in.TransferSchedule,
		ResourceARN:             b.protectionARN("snapmirror-policy", id),
		UUID:                    newProtectionUUID(),
		RetentionRules:          slices.Clone(in.RetentionRules),
	}

	if in.ThrottleInKbps != nil {
		p.ThrottleInKbps = *in.ThrottleInKbps
	}

	if in.NetworkCompressionEnabled != nil {
		p.NetworkCompressionEnabled = *in.NetworkCompressionEnabled
	}

	b.snapmirrorPolicies.Put(p)
	b.registerProtectionTags(p.ResourceARN, in.Tags)
	b.recordTokenLocked("CreateSnapmirrorPolicy", in.ClientRequestToken, fp, id)

	return p.toPublic(b.tags[p.ResourceARN]), nil
}

func (b *InMemoryBackend) snapmirrorPolicyNameTakenLocked(sc protectionScope, name string) bool {
	taken := false

	b.snapmirrorPolicies.Range(func(p *storedSnapmirrorPolicy) bool {
		if p.Name == name && p.Scope == sc.scope && p.FileSystemID == sc.fsID && p.StorageVirtualMachineID == sc.svmID {
			taken = true

			return false
		}

		return true
	})

	return taken
}

type updateSnapmirrorPolicyInput struct {
	NetworkCompressionEnabled *bool                           `json:"NetworkCompressionEnabled,omitempty"`
	ThrottleInKbps            *int64                          `json:"ThrottleInKbps,omitempty"`
	TransferSchedule          *string                         `json:"TransferSchedule,omitempty"`
	SnapmirrorPolicyID        string                          `json:"SnapmirrorPolicyId"`
	ClientRequestToken        string                          `json:"ClientRequestToken,omitempty"`
	RetentionRules            []SnapmirrorPolicyRetentionRule `json:"RetentionRules,omitempty"`
}

// UpdateSnapmirrorPolicy updates a SnapMirror policy; RetentionRules replaces
// the existing rules (an empty list removes them) and an empty
// TransferSchedule removes the schedule.
func (b *InMemoryBackend) UpdateSnapmirrorPolicy(in *updateSnapmirrorPolicyInput) (*SnapmirrorPolicy, error) {
	if in.SnapmirrorPolicyID == "" {
		return nil, fmt.Errorf("%w: SnapmirrorPolicyId is required", ErrValidation)
	}

	if err := validateThrottle(in.ThrottleInKbps); err != nil {
		return nil, err
	}

	b.mu.Lock("UpdateSnapmirrorPolicy")
	defer b.mu.Unlock()

	p, ok := b.snapmirrorPolicies.Get(in.SnapmirrorPolicyID)
	if !ok {
		return nil, ErrSnapmirrorPolicyNotFound
	}

	if in.RetentionRules != nil {
		if err := validateRetentionRules(in.RetentionRules, p.SnapshotCopyMode); err != nil {
			return nil, err
		}

		p.RetentionRules = slices.Clone(in.RetentionRules)
	}

	if in.NetworkCompressionEnabled != nil {
		p.NetworkCompressionEnabled = *in.NetworkCompressionEnabled
	}

	if in.ThrottleInKbps != nil {
		p.ThrottleInKbps = *in.ThrottleInKbps
	}

	if in.TransferSchedule != nil {
		p.TransferSchedule = *in.TransferSchedule
	}

	return p.toPublic(b.tags[p.ResourceARN]), nil
}

// DeleteSnapmirrorPolicy removes a policy that no relationship uses.
func (b *InMemoryBackend) DeleteSnapmirrorPolicy(id string) error {
	if id == "" {
		return fmt.Errorf("%w: SnapmirrorPolicyId is required", ErrValidation)
	}

	b.mu.Lock("DeleteSnapmirrorPolicy")
	defer b.mu.Unlock()

	p, ok := b.snapmirrorPolicies.Get(id)
	if !ok {
		return ErrSnapmirrorPolicyNotFound
	}

	inUse := false

	b.snapmirrorRelationships.Range(func(r *storedSnapmirrorRelationship) bool {
		inUse = r.PolicyID == id

		return !inUse
	})

	if inUse {
		return fmt.Errorf("%w: SnapMirror policy %s is in use by a SnapMirror relationship", ErrValidation, id)
	}

	b.snapmirrorPolicies.Delete(id)
	delete(b.tags, p.ResourceARN)

	return nil
}

// DescribeSnapmirrorPolicies lists SnapMirror policies.
func (b *InMemoryBackend) DescribeSnapmirrorPolicies(
	ids []string, filters []wireFilter, maxResults int32, nextToken string,
) ([]*SnapmirrorPolicy, string, error) {
	return describeScoped(b, "DescribeSnapmirrorPolicies", describeQuery{
		ids: ids, filters: filters, maxResults: maxResults, nextToken: nextToken,
	}, b.snapmirrorPolicies, ErrSnapmirrorPolicyNotFound, func(v *storedSnapmirrorPolicy) *SnapmirrorPolicy {
		return v.toPublic(b.tags[v.ResourceARN])
	})
}

func (p *storedSnapmirrorPolicy) recordID() string { return p.SnapmirrorPolicyID }

func (p *storedSnapmirrorPolicy) scopeIDs() (string, string) {
	return p.FileSystemID, p.StorageVirtualMachineID
}

func scopeFilterField(fsID, svmID, name string) (string, bool) {
	switch name {
	case filterNameFileSystemID:
		return fsID, true
	case filterNameStorageVirtualMachineID:
		return svmID, true
	}

	return "", false
}
