package fsx

import (
	"fmt"
	"slices"
	"time"
)

const retentionPeriodInfinite = "INFINITE"

// SnapshotPolicyRetentionPeriod mirrors types.SnapshotPolicyRetentionPeriod.
type SnapshotPolicyRetentionPeriod struct {
	Value *int32 `json:"Value,omitempty"`
	Type  string `json:"Type"`
}

// SnapshotPolicySchedule mirrors types.SnapshotPolicySchedule.
type SnapshotPolicySchedule struct {
	Count           *int32                         `json:"Count"`
	Name            *string                        `json:"Name"`
	Prefix          *string                        `json:"Prefix,omitempty"`
	RetentionPeriod *SnapshotPolicyRetentionPeriod `json:"RetentionPeriod,omitempty"`
	SnapmirrorLabel *string                        `json:"SnapmirrorLabel,omitempty"`
}

type storedSnapshotPolicy struct {
	ReadyAt                 time.Time                `json:"readyAt,omitzero"`
	SnapshotPolicyID        string                   `json:"snapshotPolicyId"`
	Name                    string                   `json:"name"`
	Scope                   string                   `json:"scope"`
	FileSystemID            string                   `json:"fileSystemId"`
	StorageVirtualMachineID string                   `json:"storageVirtualMachineId,omitempty"`
	ResourceARN             string                   `json:"resourceArn"`
	UUID                    string                   `json:"uuid"`
	Schedules               []SnapshotPolicySchedule `json:"schedules"`
	Enabled                 bool                     `json:"enabled"`
}

// SnapshotPolicy is the wire shape of types.SnapshotPolicy.
type SnapshotPolicy struct {
	FileSystemID            string                   `json:"FileSystemId,omitempty"`
	Lifecycle               string                   `json:"Lifecycle"`
	Name                    string                   `json:"Name"`
	ResourceARN             string                   `json:"ResourceARN"`
	Scope                   string                   `json:"Scope"`
	SnapshotPolicyID        string                   `json:"SnapshotPolicyId"`
	StorageVirtualMachineID string                   `json:"StorageVirtualMachineId,omitempty"`
	UUID                    string                   `json:"UUID"`
	Schedules               []SnapshotPolicySchedule `json:"Schedules"`
	Tags                    []Tag                    `json:"Tags,omitempty"`
	Enabled                 bool                     `json:"Enabled"`
}

func (p *storedSnapshotPolicy) toPublic(tags map[string]string) *SnapshotPolicy {
	sc := protectionScope{scope: p.Scope, fsID: p.FileSystemID, svmID: p.StorageVirtualMachineID}

	return &SnapshotPolicy{
		Enabled:                 p.Enabled,
		FileSystemID:            sc.publicFileSystemID(),
		Lifecycle:               renderLifecycle(lifecycleCreated, p.ReadyAt),
		Name:                    p.Name,
		ResourceARN:             p.ResourceARN,
		Schedules:               slices.Clone(p.Schedules),
		Scope:                   p.Scope,
		SnapshotPolicyID:        p.SnapshotPolicyID,
		StorageVirtualMachineID: sc.publicSVMID(),
		Tags:                    tagsMapToSlice(tags),
		UUID:                    p.UUID,
	}
}

type createSnapshotPolicyInput struct {
	Enabled                 *bool                    `json:"Enabled,omitempty"`
	Name                    string                   `json:"Name"`
	ClientRequestToken      string                   `json:"ClientRequestToken,omitempty"`
	FileSystemID            string                   `json:"FileSystemId,omitempty"`
	StorageVirtualMachineID string                   `json:"StorageVirtualMachineId,omitempty"`
	Schedules               []SnapshotPolicySchedule `json:"Schedules"`
	Tags                    []Tag                    `json:"Tags,omitempty"`
}

func validateSnapshotSchedules(schedules []SnapshotPolicySchedule) error {
	if len(schedules) == 0 {
		return fmt.Errorf("%w: Schedules is required", ErrValidation)
	}

	for _, s := range schedules {
		if s.Name == nil || *s.Name == "" || s.Count == nil || *s.Count < 0 {
			return fmt.Errorf("%w: each schedule needs a Name and a non-negative Count", ErrValidation)
		}

		if rp := s.RetentionPeriod; rp != nil {
			if err := validateSnapshotRetention(rp); err != nil {
				return err
			}
		}
	}

	return nil
}

func validateSnapshotRetention(rp *SnapshotPolicyRetentionPeriod) error {
	if err := requireOneOf("RetentionPeriod Type", rp.Type,
		"SECONDS", "MINUTES", "HOURS", "DAYS", "MONTHS", "YEARS", retentionPeriodInfinite); err != nil {
		return err
	}

	switch {
	case rp.Type == retentionPeriodInfinite && rp.Value != nil:
		return fmt.Errorf("%w: RetentionPeriod Value can't be set when Type is INFINITE", ErrValidation)
	case rp.Type != retentionPeriodInfinite && (rp.Value == nil || *rp.Value < 0):
		return fmt.Errorf("%w: RetentionPeriod Value is required when Type is %s", ErrValidation, rp.Type)
	}

	return nil
}

// CreateSnapshotPolicy creates a snapshot policy on a file system or SVM.
func (b *InMemoryBackend) CreateSnapshotPolicy(in *createSnapshotPolicyInput) (*SnapshotPolicy, error) {
	if in.Name == "" {
		return nil, fmt.Errorf("%w: Name is required", ErrValidation)
	}

	if err := validateSnapshotSchedules(in.Schedules); err != nil {
		return nil, err
	}

	if err := validateCreateTags(in.Tags); err != nil {
		return nil, err
	}

	b.mu.Lock("CreateSnapshotPolicy")
	defer b.mu.Unlock()

	fp, replayID, err := b.replayTokenLocked("CreateSnapshotPolicy", in.ClientRequestToken, in)
	if err != nil {
		return nil, err
	}

	if existing, ok := b.snapshotPolicies.Get(replayID); ok {
		return existing.toPublic(b.tags[existing.ResourceARN]), nil
	}

	sc, err := b.resolveScopeLocked(in.FileSystemID, in.StorageVirtualMachineID)
	if err != nil {
		return nil, err
	}

	if b.snapshotPolicyNameTakenLocked(sc, in.Name) {
		return nil, fmt.Errorf("%w: a snapshot policy named %s already exists", ErrValidation, in.Name)
	}

	id := newProtectionID("snapshotpolicy-")
	p := &storedSnapshotPolicy{
		ReadyAt:                 b.readyAt(),
		SnapshotPolicyID:        id,
		Name:                    in.Name,
		Scope:                   sc.scope,
		FileSystemID:            sc.fsID,
		StorageVirtualMachineID: sc.svmID,
		ResourceARN:             b.protectionARN("snapshot-policy", id),
		UUID:                    newProtectionUUID(),
		Schedules:               slices.Clone(in.Schedules),
		Enabled:                 in.Enabled == nil || *in.Enabled,
	}

	b.snapshotPolicies.Put(p)
	b.registerProtectionTags(p.ResourceARN, in.Tags)
	b.recordTokenLocked("CreateSnapshotPolicy", in.ClientRequestToken, fp, id)

	return p.toPublic(b.tags[p.ResourceARN]), nil
}

func (b *InMemoryBackend) snapshotPolicyNameTakenLocked(sc protectionScope, name string) bool {
	taken := false

	b.snapshotPolicies.Range(func(p *storedSnapshotPolicy) bool {
		taken = p.Name == name && p.Scope == sc.scope && p.FileSystemID == sc.fsID &&
			p.StorageVirtualMachineID == sc.svmID

		return !taken
	})

	return taken
}

type updateSnapshotPolicyInput struct {
	Enabled            *bool  `json:"Enabled,omitempty"`
	SnapshotPolicyID   string `json:"SnapshotPolicyId"`
	ClientRequestToken string `json:"ClientRequestToken,omitempty"`
}

// UpdateSnapshotPolicy enables or disables a snapshot policy.
func (b *InMemoryBackend) UpdateSnapshotPolicy(in *updateSnapshotPolicyInput) (*SnapshotPolicy, error) {
	if in.SnapshotPolicyID == "" {
		return nil, fmt.Errorf("%w: SnapshotPolicyId is required", ErrValidation)
	}

	b.mu.Lock("UpdateSnapshotPolicy")
	defer b.mu.Unlock()

	p, ok := b.snapshotPolicies.Get(in.SnapshotPolicyID)
	if !ok {
		return nil, ErrSnapshotPolicyNotFound
	}

	if in.Enabled != nil {
		p.Enabled = *in.Enabled
	}

	return p.toPublic(b.tags[p.ResourceARN]), nil
}

// DeleteSnapshotPolicy removes a snapshot policy.
func (b *InMemoryBackend) DeleteSnapshotPolicy(id string) error {
	if id == "" {
		return fmt.Errorf("%w: SnapshotPolicyId is required", ErrValidation)
	}

	b.mu.Lock("DeleteSnapshotPolicy")
	defer b.mu.Unlock()

	p, ok := b.snapshotPolicies.Get(id)
	if !ok {
		return ErrSnapshotPolicyNotFound
	}

	b.snapshotPolicies.Delete(id)
	delete(b.tags, p.ResourceARN)

	return nil
}

// DescribeSnapshotPolicies lists snapshot policies.
func (b *InMemoryBackend) DescribeSnapshotPolicies(
	ids []string, filters []wireFilter, maxResults int32, nextToken string,
) ([]*SnapshotPolicy, string, error) {
	return describeScoped(b, "DescribeSnapshotPolicies", describeQuery{
		ids: ids, filters: filters, maxResults: maxResults, nextToken: nextToken,
	}, b.snapshotPolicies, ErrSnapshotPolicyNotFound, func(v *storedSnapshotPolicy) *SnapshotPolicy {
		return v.toPublic(b.tags[v.ResourceARN])
	})
}

func (p *storedSnapshotPolicy) recordID() string { return p.SnapshotPolicyID }

func (p *storedSnapshotPolicy) scopeIDs() (string, string) {
	return p.FileSystemID, p.StorageVirtualMachineID
}
