package fsx

import (
	"fmt"
	"strings"
	"time"
)

const (
	snapmirrorStateUninitialized = "UNINITIALIZED"
	snapmirrorStateSnapmirrored  = "SNAPMIRRORED"
	snapmirrorStatePaused        = "PAUSED"
	snapmirrorStateBrokenOff     = "BROKEN_OFF"
)

type storedSnapmirrorRelationship struct {
	ReadyAt                  time.Time `json:"readyAt,omitzero"`
	SnapmirrorRelationshipID string    `json:"snapmirrorRelationshipId"`
	FileSystemID             string    `json:"fileSystemId"`
	DestinationVolumeID      string    `json:"destinationVolumeId"`
	DestinationPath          string    `json:"destinationPath"`
	SourcePath               string    `json:"sourcePath"`
	PolicyID                 string    `json:"policyId,omitempty"`
	State                    string    `json:"state"`
	TransferSchedule         string    `json:"transferSchedule,omitempty"`
	ResourceARN              string    `json:"resourceArn"`
	UUID                     string    `json:"uuid"`
	ThrottleInKbps           int64     `json:"throttleInKbps"`
}

// SnapmirrorDestination mirrors types.SnapmirrorDestination.
type SnapmirrorDestination struct {
	Path     string `json:"Path"`
	VolumeID string `json:"VolumeId"`
}

// SnapmirrorSource mirrors types.SnapmirrorSource.
type SnapmirrorSource struct {
	Path string `json:"Path"`
}

// SnapmirrorRelationshipPolicy mirrors types.SnapmirrorRelationshipPolicy.
type SnapmirrorRelationshipPolicy struct {
	PolicyID   string `json:"PolicyId"`
	PolicyName string `json:"PolicyName"`
}

// SnapmirrorRelationship is the wire shape of types.SnapmirrorRelationship.
type SnapmirrorRelationship struct {
	Destination              SnapmirrorDestination         `json:"Destination"`
	Source                   SnapmirrorSource              `json:"Source"`
	SnapmirrorPolicy         *SnapmirrorRelationshipPolicy `json:"SnapmirrorPolicy,omitempty"`
	FileSystemID             string                        `json:"FileSystemId"`
	Lifecycle                string                        `json:"Lifecycle"`
	ResourceARN              string                        `json:"ResourceARN"`
	SnapmirrorRelationshipID string                        `json:"SnapmirrorRelationshipId"`
	State                    string                        `json:"State"`
	TransferSchedule         string                        `json:"TransferSchedule,omitempty"`
	UUID                     string                        `json:"UUID"`
	Tags                     []Tag                         `json:"Tags,omitempty"`
	LagTimeInMinutes         int64                         `json:"LagTimeInMinutes"`
	ThrottleInKbps           int64                         `json:"ThrottleInKbps"`
	Healthy                  bool                          `json:"Healthy"`
}

// toPublic renders r; policyName is empty when the relationship has no policy.
func (r *storedSnapmirrorRelationship) toPublic(tags map[string]string, policyName string) *SnapmirrorRelationship {
	lifecycle := renderLifecycle(lifecycleCreated, r.ReadyAt)

	state := r.State
	if lifecycle != lifecycleCreated {
		state = snapmirrorStateUninitialized
	}

	out := &SnapmirrorRelationship{
		Destination:              SnapmirrorDestination{Path: r.DestinationPath, VolumeID: r.DestinationVolumeID},
		FileSystemID:             r.FileSystemID,
		Healthy:                  true,
		Lifecycle:                lifecycle,
		ResourceARN:              r.ResourceARN,
		SnapmirrorRelationshipID: r.SnapmirrorRelationshipID,
		Source:                   SnapmirrorSource{Path: r.SourcePath},
		State:                    state,
		Tags:                     tagsMapToSlice(tags),
		ThrottleInKbps:           r.ThrottleInKbps,
		TransferSchedule:         r.TransferSchedule,
		UUID:                     r.UUID,
	}

	if r.PolicyID != "" {
		out.SnapmirrorPolicy = &SnapmirrorRelationshipPolicy{PolicyID: r.PolicyID, PolicyName: policyName}
	}

	return out
}

func (b *InMemoryBackend) renderRelationshipLocked(r *storedSnapmirrorRelationship) *SnapmirrorRelationship {
	var name string
	if p, ok := b.snapmirrorPolicies.Get(r.PolicyID); ok {
		name = p.Name
	}

	return r.toPublic(b.tags[r.ResourceARN], name)
}

type createSnapmirrorRelationshipInput struct {
	Destination *struct {
		VolumeID string `json:"VolumeId"`
	} `json:"Destination"`
	Source *struct {
		Path string `json:"Path"`
	} `json:"Source"`
	ThrottleInKbps     *int64 `json:"ThrottleInKbps,omitempty"`
	ClientRequestToken string `json:"ClientRequestToken,omitempty"`
	PolicyID           string `json:"PolicyId,omitempty"`
	TransferSchedule   string `json:"TransferSchedule,omitempty"`
	Tags               []Tag  `json:"Tags,omitempty"`
}

func validateSnapmirrorSourcePath(path string) error {
	svm, vol, ok := strings.Cut(path, ":")
	if !ok || svm == "" || vol == "" || strings.Contains(vol, ":") {
		return fmt.Errorf("%w: Source Path must be in the format svm_name:volume_name", ErrValidation)
	}

	return nil
}

// requirePolicyForVolumeLocked checks that a policy exists and is reachable
// from the destination volume's file system or SVM.
func (b *InMemoryBackend) requirePolicyForVolumeLocked(policyID string, vol *storedVolume) error {
	p, ok := b.snapmirrorPolicies.Get(policyID)
	if !ok {
		return ErrSnapmirrorPolicyNotFound
	}

	if p.FileSystemID != vol.FileSystemID ||
		(p.Scope == scopeSVM && p.StorageVirtualMachineID != vol.StorageVirtualMachineID) {
		return fmt.Errorf(
			"%w: SnapMirror policy %s is not available to volume %s",
			ErrValidation,
			policyID,
			vol.VolumeID,
		)
	}

	return nil
}

// CreateSnapmirrorRelationship creates a relationship with an ONTAP volume as destination.
func (b *InMemoryBackend) CreateSnapmirrorRelationship(
	in *createSnapmirrorRelationshipInput,
) (*SnapmirrorRelationship, error) {
	if in.Destination == nil || in.Destination.VolumeID == "" || in.Source == nil {
		return nil, fmt.Errorf("%w: Destination.VolumeId and Source.Path are required", ErrValidation)
	}

	if err := validateSnapmirrorSourcePath(in.Source.Path); err != nil {
		return nil, err
	}

	if err := validateThrottle(in.ThrottleInKbps); err != nil {
		return nil, err
	}

	if err := validateCreateTags(in.Tags); err != nil {
		return nil, err
	}

	b.mu.Lock("CreateSnapmirrorRelationship")
	defer b.mu.Unlock()

	fp, replayID, err := b.replayTokenLocked("CreateSnapmirrorRelationship", in.ClientRequestToken, in)
	if err != nil {
		return nil, err
	}

	if existing, ok := b.snapmirrorRelationships.Get(replayID); ok {
		return b.renderRelationshipLocked(existing), nil
	}

	vol, destPath, err := b.relationshipDestinationLocked(in.Destination.VolumeID)
	if err != nil {
		return nil, err
	}

	if in.PolicyID != "" {
		if err = b.requirePolicyForVolumeLocked(in.PolicyID, vol); err != nil {
			return nil, err
		}
	}

	id := newProtectionID("snapmirrorrel-")
	r := &storedSnapmirrorRelationship{
		ReadyAt:                  b.readyAt(),
		SnapmirrorRelationshipID: id,
		FileSystemID:             vol.FileSystemID,
		DestinationVolumeID:      vol.VolumeID,
		DestinationPath:          destPath,
		SourcePath:               in.Source.Path,
		PolicyID:                 in.PolicyID,
		State:                    snapmirrorStateSnapmirrored,
		TransferSchedule:         in.TransferSchedule,
		ResourceARN:              b.protectionARN("snapmirror-relationship", id),
		UUID:                     newProtectionUUID(),
	}

	if in.ThrottleInKbps != nil {
		r.ThrottleInKbps = *in.ThrottleInKbps
	}

	b.snapmirrorRelationships.Put(r)
	b.registerProtectionTags(r.ResourceARN, in.Tags)
	b.recordTokenLocked("CreateSnapmirrorRelationship", in.ClientRequestToken, fp, id)

	return b.renderRelationshipLocked(r), nil
}

// relationshipDestinationLocked resolves the destination volume and its svm_name:volume_name path.
func (b *InMemoryBackend) relationshipDestinationLocked(volumeID string) (*storedVolume, string, error) {
	vol, ok := b.volumes.Get(volumeID)
	if !ok {
		return nil, "", ErrVolumeNotFound
	}

	svm, ok := b.storageVirtualMachines.Get(vol.StorageVirtualMachineID)
	if vol.VolumeType != fileSystemTypeONTAP || !ok {
		return nil, "", fmt.Errorf("%w: volume %s is not an ONTAP volume", ErrValidation, volumeID)
	}

	taken := false

	b.snapmirrorRelationships.Range(func(r *storedSnapmirrorRelationship) bool {
		taken = r.DestinationVolumeID == volumeID

		return !taken
	})

	if taken {
		return nil, "", fmt.Errorf("%w: volume %s is already the destination of a SnapMirror relationship",
			ErrValidation, volumeID)
	}

	return vol, svm.Name + ":" + vol.Name, nil
}

type updateSnapmirrorRelationshipInput struct {
	ThrottleInKbps           *int64  `json:"ThrottleInKbps,omitempty"`
	TransferSchedule         *string `json:"TransferSchedule,omitempty"`
	SnapmirrorRelationshipID string  `json:"SnapmirrorRelationshipId"`
	ClientRequestToken       string  `json:"ClientRequestToken,omitempty"`
	PolicyID                 string  `json:"PolicyId,omitempty"`
	State                    string  `json:"State,omitempty"`
}

// UpdateSnapmirrorRelationship changes the policy, schedule, throttle or state.
func (b *InMemoryBackend) UpdateSnapmirrorRelationship(
	in *updateSnapmirrorRelationshipInput,
) (*SnapmirrorRelationship, error) {
	if in.SnapmirrorRelationshipID == "" {
		return nil, fmt.Errorf("%w: SnapmirrorRelationshipId is required", ErrValidation)
	}

	if in.State != "" {
		if err := requireOneOf("State", in.State,
			snapmirrorStateSnapmirrored, snapmirrorStatePaused, snapmirrorStateBrokenOff); err != nil {
			return nil, err
		}
	}

	if err := validateThrottle(in.ThrottleInKbps); err != nil {
		return nil, err
	}

	b.mu.Lock("UpdateSnapmirrorRelationship")
	defer b.mu.Unlock()

	r, ok := b.snapmirrorRelationships.Get(in.SnapmirrorRelationshipID)
	if !ok {
		return nil, ErrSnapmirrorRelationshipNotFound
	}

	if renderLifecycle(lifecycleCreated, r.ReadyAt) != lifecycleCreated {
		return nil, fmt.Errorf("%w: SnapMirror relationship %s is not in the CREATED lifecycle state",
			ErrValidation, r.SnapmirrorRelationshipID)
	}

	if in.PolicyID != "" {
		vol, _ := b.volumes.Get(r.DestinationVolumeID)
		if vol == nil {
			return nil, ErrVolumeNotFound
		}

		if err := b.requirePolicyForVolumeLocked(in.PolicyID, vol); err != nil {
			return nil, err
		}

		r.PolicyID = in.PolicyID
	}

	if in.State != "" {
		r.State = in.State
	}

	if in.ThrottleInKbps != nil {
		r.ThrottleInKbps = *in.ThrottleInKbps
	}

	if in.TransferSchedule != nil {
		r.TransferSchedule = *in.TransferSchedule
	}

	return b.renderRelationshipLocked(r), nil
}

// DeleteSnapmirrorRelationship removes a relationship.
func (b *InMemoryBackend) DeleteSnapmirrorRelationship(id string) error {
	if id == "" {
		return fmt.Errorf("%w: SnapmirrorRelationshipId is required", ErrValidation)
	}

	b.mu.Lock("DeleteSnapmirrorRelationship")
	defer b.mu.Unlock()

	r, ok := b.snapmirrorRelationships.Get(id)
	if !ok {
		return ErrSnapmirrorRelationshipNotFound
	}

	b.snapmirrorRelationships.Delete(id)
	delete(b.tags, r.ResourceARN)

	return nil
}

// DescribeSnapmirrorRelationships lists relationships.
func (b *InMemoryBackend) DescribeSnapmirrorRelationships(
	ids []string, filters []wireFilter, maxResults int32, nextToken string,
) ([]*SnapmirrorRelationship, string, error) {
	if err := validateFilterNames(filters, filtersByRelationship()); err != nil {
		return nil, "", err
	}

	b.mu.RLock("DescribeSnapmirrorRelationships")
	defer b.mu.RUnlock()

	return describeResources(describeSpec[storedSnapmirrorRelationship]{
		table: b.snapmirrorRelationships,
		key:   func(v *storedSnapmirrorRelationship) string { return v.SnapmirrorRelationshipID },
		field: func(v *storedSnapmirrorRelationship, name string) (string, bool) {
			switch name {
			case filterNameFileSystemID:
				return v.FileSystemID, true
			case filterNameDestinationVolumeID:
				return v.DestinationVolumeID, true
			}

			return "", false
		},
		notFound:   ErrSnapmirrorRelationshipNotFound,
		ids:        ids,
		filters:    filters,
		maxResults: maxResults,
		nextToken:  nextToken,
	}, b.renderRelationshipLocked)
}
