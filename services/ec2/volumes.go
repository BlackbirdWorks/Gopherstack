package ec2

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
)

// ModifyVolume records a volume modification request and immediately applies
// the target type/size/throughput so DescribeVolumes reflects the change.
// throughput is an optional trailing arg (api_op_ModifyVolume.go's
// Throughput, MiB/s) -- variadic to stay back-compatible with existing call
// sites.
func (b *InMemoryBackend) ModifyVolume(
	volumeID, volumeType string,
	size, iops int,
	throughput ...int,
) (*VolumeModification, error) {
	if volumeID == "" {
		return nil, fmt.Errorf("%w: VolumeId is required", ErrInvalidParameter)
	}

	b.mu.Lock("ModifyVolume")
	defer b.mu.Unlock()

	vol, ok := b.volumes.Get(volumeID)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrVolumeNotFound, volumeID)
	}

	var newThroughput int
	if len(throughput) > 0 {
		newThroughput = throughput[0]
	}

	mod := &VolumeModification{
		VolumeID:          volumeID,
		ModificationState: stateCompleted,
		OrigVolumeType:    vol.VolumeType,
		OrigSize:          vol.Size,
		OrigThroughput:    vol.Throughput,
		TargetVolumeType:  volumeType,
		TargetSize:        size,
		TargetIops:        iops,
		TargetThroughput:  newThroughput,
		StartTime:         time.Now().UTC(),
		Progress:          progressComplete,
	}
	mod.EndTime = mod.StartTime

	if volumeType != "" {
		vol.VolumeType = volumeType
	} else {
		mod.TargetVolumeType = vol.VolumeType
	}

	if size > 0 {
		vol.Size = size
	} else {
		mod.TargetSize = vol.Size
	}

	if newThroughput > 0 {
		vol.Throughput = newThroughput
	} else {
		mod.TargetThroughput = vol.Throughput
	}
	b.volumeModifications.Put(mod)

	return mod, nil
}

// ---- DescribeVolumeStatus ----

// VolumeStatusItem represents the status of a single EBS volume.
type VolumeStatusItem struct {
	VolumeID         string `json:"volumeID,omitempty"`
	AvailabilityZone string `json:"availabilityZone,omitempty"`
	VolumeStatus     string `json:"volumeStatus,omitempty"`
	StatusMessage    string `json:"statusMessage,omitempty"`
}

// DescribeVolumeStatus returns health status for the given volumes (all if ids is empty).
func (b *InMemoryBackend) DescribeVolumeStatus(ids []string) []VolumeStatusItem {
	b.mu.RLock("DescribeVolumeStatus")
	defer b.mu.RUnlock()

	filter := make(map[string]bool, len(ids))
	for _, id := range ids {
		filter[id] = true
	}

	var out []VolumeStatusItem
	for _, vol := range b.volumes.All() {
		if len(filter) > 0 && !filter[vol.ID] {
			continue
		}
		az := vol.AZ
		if az == "" {
			az = b.Region + "a"
		}
		out = append(out, VolumeStatusItem{
			VolumeID:         vol.ID,
			AvailabilityZone: az,
			VolumeStatus:     "ok",
			StatusMessage:    "",
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].VolumeID < out[j].VolumeID })

	return out
}

// ---- DescribeVolumesModifications ----

// DescribeVolumesModifications returns stored modification records.
func (b *InMemoryBackend) DescribeVolumesModifications(ids []string) []*VolumeModification {
	b.mu.RLock("DescribeVolumesModifications")
	defer b.mu.RUnlock()

	filter := make(map[string]bool, len(ids))
	for _, id := range ids {
		filter[id] = true
	}

	var out []*VolumeModification
	for _, mod := range b.volumeModifications.All() {
		if len(filter) > 0 && !filter[mod.VolumeID] {
			continue
		}
		cp := *mod
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].VolumeID < out[j].VolumeID })

	return out
}

// ---- CopySnapshot ----

// EnableEbsEncryptionByDefault enables EBS encryption by default for the account.
func (b *InMemoryBackend) EnableEbsEncryptionByDefault() {
	b.mu.Lock("EnableEbsEncryptionByDefault")
	defer b.mu.Unlock()

	b.ebsEncryptionByDefault = true
}

// DisableEbsEncryptionByDefault disables EBS encryption by default for the account.
func (b *InMemoryBackend) DisableEbsEncryptionByDefault() {
	b.mu.Lock("DisableEbsEncryptionByDefault")
	defer b.mu.Unlock()

	b.ebsEncryptionByDefault = false
}

// GetEbsEncryptionByDefault returns the current EBS encryption by default setting.
func (b *InMemoryBackend) GetEbsEncryptionByDefault() bool {
	b.mu.RLock("GetEbsEncryptionByDefault")
	defer b.mu.RUnlock()

	return b.ebsEncryptionByDefault
}

// GetEbsDefaultKmsKeyID returns the default KMS key ID for EBS encryption.
func (b *InMemoryBackend) GetEbsDefaultKmsKeyID() string {
	b.mu.RLock("GetEbsDefaultKmsKeyID")
	defer b.mu.RUnlock()

	if b.ebsDefaultKmsKeyID == "" {
		return defaultEBSKmsKeyAlias
	}

	return b.ebsDefaultKmsKeyID
}

// ModifyEbsDefaultKmsKeyID sets the default KMS key ID for EBS encryption.
func (b *InMemoryBackend) ModifyEbsDefaultKmsKeyID(kmsKeyID string) error {
	if kmsKeyID == "" {
		return fmt.Errorf("%w: KmsKeyId is required", ErrInvalidParameter)
	}

	b.mu.Lock("ModifyEbsDefaultKmsKeyID")
	defer b.mu.Unlock()

	b.ebsDefaultKmsKeyID = kmsKeyID

	return nil
}

// ---- EnableVolumeIO ----

// EnableVolumeIO enables IO for a volume stuck in impaired state.
func (b *InMemoryBackend) EnableVolumeIO(volumeID string) error {
	if volumeID == "" {
		return fmt.Errorf("%w: VolumeId is required", ErrInvalidParameter)
	}

	b.mu.Lock("EnableVolumeIO")
	defer b.mu.Unlock()

	if _, ok := b.volumes.Get(volumeID); !ok {
		return fmt.Errorf("%w: %s", ErrVolumeNotFound, volumeID)
	}

	return nil
}

// ---- Snapshot locking ----

// CopyVolumes creates a crash-consistent copy of a single EBS volume. Size, if
// zero, inherits the source volume's size (CopyVolumesInput.Size doc: "If not
// specified, the size defaults to the size of the source volume"); volumeType,
// if empty, defaults to gp2 (doc: "If not specified, the volume type defaults
// to gp2"), not the source's type.
func (b *InMemoryBackend) CopyVolumes(
	sourceVolumeID string,
	size int,
	volumeType string,
	iops, throughput int,
) (*Volume, error) {
	if sourceVolumeID == "" {
		return nil, fmt.Errorf("%w: SourceVolumeId is required", ErrInvalidParameter)
	}

	b.mu.Lock("CopyVolumes")
	defer b.mu.Unlock()

	src, ok := b.volumes.Get(sourceVolumeID)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrVolumeNotFound, sourceVolumeID)
	}

	newSize := size
	if newSize == 0 {
		newSize = src.Size
	}

	newVol := &Volume{
		ID:         newVolumeID(),
		AZ:         src.AZ,
		VolumeType: volumeType,
		Size:       newSize,
		State:      stateAvailable,
		Encrypted:  src.Encrypted,
		KmsKeyID:   src.KmsKeyID,
		Iops:       iops,
		Throughput: throughput,
		CreateTime: time.Now().UTC(),
	}
	b.volumes.Put(newVol)

	cp := *newVol

	return &cp, nil
}

// ---- VPC CIDR disassociation ----

// CreateReplaceRootVolumeTask creates a task to replace an instance's root volume.
func (b *InMemoryBackend) CreateReplaceRootVolumeTask(
	instanceID, snapshotID string,
) (*ReplaceRootVolumeTask, error) {
	if instanceID == "" {
		return nil, fmt.Errorf("%w: InstanceId is required", ErrInvalidParameter)
	}

	b.mu.Lock("CreateReplaceRootVolumeTask")
	defer b.mu.Unlock()

	if _, ok := b.instances.Get(instanceID); !ok {
		return nil, fmt.Errorf("%w: %s", ErrInstanceNotFound, instanceID)
	}

	task := &ReplaceRootVolumeTask{
		ReplaceRootVolumeTaskID: awsid.New("replacevol-"),
		InstanceID:              instanceID,
		SnapshotID:              snapshotID,
		TaskState:               stateCompleted,
		StartTime:               time.Now().UTC(),
	}
	task.CompleteTime = task.StartTime
	b.replaceRootVolumeTasks.Put(task)

	return task, nil
}

// DescribeReplaceRootVolumeTasks returns replace root volume tasks.
func (b *InMemoryBackend) DescribeReplaceRootVolumeTasks(ids []string) []*ReplaceRootVolumeTask {
	b.mu.RLock("DescribeReplaceRootVolumeTasks")
	defer b.mu.RUnlock()

	filter := make(map[string]bool, len(ids))
	for _, id := range ids {
		filter[id] = true
	}

	var out []*ReplaceRootVolumeTask
	for _, task := range b.replaceRootVolumeTasks.All() {
		if len(filter) > 0 && !filter[task.ReplaceRootVolumeTaskID] {
			continue
		}
		cp := *task
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ReplaceRootVolumeTaskID < out[j].ReplaceRootVolumeTaskID
	})

	return out
}

// ---- Address transfers ----

// ResetEbsDefaultKmsKeyID resets the EBS default KMS key to the AWS-managed key.
func (b *InMemoryBackend) ResetEbsDefaultKmsKeyID() {
	b.mu.Lock("ResetEbsDefaultKmsKeyID")
	defer b.mu.Unlock()

	b.ebsDefaultKmsKeyID = ""
}

// ---- UpdateSecurityGroupRuleDescriptions ----

// ListVolumesInRecycleBin returns soft-deleted volumes.
func (b *InMemoryBackend) ListVolumesInRecycleBin(volumeIDs []string) []*RecycleBinVolume {
	b.mu.RLock("ListVolumesInRecycleBin")
	defer b.mu.RUnlock()

	filter := make(map[string]bool, len(volumeIDs))
	for _, id := range volumeIDs {
		filter[id] = true
	}

	var out []*RecycleBinVolume
	for _, vol := range b.recycleBinVolumes.All() {
		if len(filter) > 0 && !filter[vol.VolumeID] {
			continue
		}
		cp := *vol
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].VolumeID < out[j].VolumeID })

	return out
}

// RestoreVolumeFromRecycleBin restores a volume from recycle bin.
func (b *InMemoryBackend) RestoreVolumeFromRecycleBin(volumeID string) error {
	if volumeID == "" {
		return fmt.Errorf("%w: VolumeId is required", ErrInvalidParameter)
	}

	b.mu.Lock("RestoreVolumeFromRecycleBin")
	defer b.mu.Unlock()

	if _, ok := b.recycleBinVolumes.Get(volumeID); !ok {
		return fmt.Errorf("%w: %s", ErrVolumeNotFound, volumeID)
	}
	b.recycleBinVolumes.Delete(volumeID)

	return nil
}

// ---- RestoreAddressToClassic ----

// SetVolumeEncryption marks a volume as encrypted and records its KMS key ID.
// If encrypted is false the KMS key ID is cleared. If encrypted is true and
// kmsKeyID is empty an AWS-managed key ("aws/ebs") is implied.
func (b *InMemoryBackend) SetVolumeEncryption(
	volumeID string,
	encrypted bool,
	kmsKeyID string,
) error {
	b.mu.Lock("SetVolumeEncryption")
	defer b.mu.Unlock()

	vol, ok := b.volumes.Get(volumeID)
	if !ok {
		return fmt.Errorf("%w: %s", ErrVolumeNotFound, volumeID)
	}

	vol.Encrypted = encrypted

	if encrypted {
		if kmsKeyID == "" {
			kmsKeyID = "alias/aws/ebs"
		}

		vol.KmsKeyID = kmsKeyID
	} else {
		vol.KmsKeyID = ""
	}

	return nil
}

// SetVolumePerformance sets the IOPS and throughput (MB/s) on an existing volume.
// A value of 0 leaves that field unchanged.
func (b *InMemoryBackend) SetVolumePerformance(volumeID string, iops, throughput int) error {
	b.mu.Lock("SetVolumePerformance")
	defer b.mu.Unlock()

	vol, ok := b.volumes.Get(volumeID)
	if !ok {
		return fmt.Errorf("%w: %s", ErrVolumeNotFound, volumeID)
	}

	if iops > 0 {
		vol.Iops = iops
	}

	if throughput > 0 {
		vol.Throughput = throughput
	}

	return nil
}

// spotPriceBaseTable holds per-instance-type baseline prices in USD/hr.
// Values are approximate AWS on-demand prices used as a seed for spot history.
//
//nolint:gochecknoglobals,mnd // lookup table of AWS published prices
var spotPriceBaseTable = map[string]float64{
	"t2.micro":                   0.0116,
	"t2.small":                   0.023,
	"t2.medium":                  0.0464,
	"t2.large":                   0.0928,
	instanceTypeT3Micro:          0.0104,
	instanceTypeT3Small:          0.0208,
	instanceTypeT3Medium:         0.0416,
	"t3.large":                   0.0832,
	"t3.xlarge":                  0.1664,
	"t3.2xlarge":                 0.3328,
	spotFleetDefaultInstanceType: 0.096,
	instanceTypeM5Xlarge:         0.192,
	"m5.2xlarge":                 0.384,
	"m5.4xlarge":                 0.768,
	"c5.large":                   0.085,
	instanceTypeC5XL:             0.17,
	"c5.2xlarge":                 0.34,
	"r5.large":                   0.126,
	"r5.xlarge":                  0.252,
	"r5.2xlarge":                 0.504,
	"p3.2xlarge":                 3.06,
	"p3.8xlarge":                 12.24,
	"g4dn.xlarge":                0.526,
}

// Errors for EBS volume operations.
var (
	ErrVolumeNotFound = errors.New("InvalidVolume.NotFound")
	ErrVolumeInUse    = errors.New("VolumeInUse")
	// ErrVolumeNotAvailable is returned for operations on a volume still in the creating state.
	ErrVolumeNotAvailable = errors.New("IncorrectState")
)

const volumeStateCreating = "creating"

const (
	volTypeDefaultGP2 = "gp2"
	volTypeGP3        = "gp3"
)

// Volume represents an EBS volume.
type Volume struct {
	CreateTime time.Time         `json:"createTime"`
	Attachment *VolumeAttachment `json:"attachment,omitempty"`
	ID         string            `json:"id,omitempty"`
	AZ         string            `json:"az,omitempty"`
	VolumeType string            `json:"volumeType,omitempty"`
	State      string            `json:"state,omitempty"`
	KmsKeyID   string            `json:"kmsKeyId,omitempty"`
	// MultiAZStandbyAZ is the standby replica's zone of a Multi-AZ volume; AZ is the active zone.
	MultiAZStandbyAZ string `json:"multiAzStandbyAz,omitempty"`
	// AvailableAt is when a creating volume becomes available.
	AvailableAt time.Time `json:"availableAt,omitzero"`
	// SnapshotID is the EBS snapshot this volume was restored from, or empty
	// for a volume created from scratch. Real AWS lineage field.
	SnapshotID string `json:"snapshotID,omitempty"`
	Size       int    `json:"size,omitempty"`
	Iops       int    `json:"iops,omitempty"`
	Throughput int    `json:"throughput,omitempty"`
	Encrypted  bool   `json:"encrypted,omitempty"`
	// VolumeInitializationRate is CreateVolume's declare+echo-only rate
	// (MiB/s) -- this backend performs no real fast-snapshot-restore or
	// lazy-load initialization to apply it against.
	VolumeInitializationRate int32 `json:"volumeInitializationRate,omitempty"`
}

// VolumeAttachment represents the attachment state of a volume.
type VolumeAttachment struct {
	AttachTime   time.Time `json:"attachTime"`
	VolumeID     string    `json:"volumeID,omitempty"`
	InstanceID   string    `json:"instanceID,omitempty"`
	Device       string    `json:"device,omitempty"`
	State        string    `json:"state,omitempty"`
	EbsCardIndex int32     `json:"ebsCardIndex,omitempty"`
	// DeleteOnTermination deletes the volume when its instance terminates.
	DeleteOnTermination bool `json:"deleteOnTermination,omitempty"`
}

// CreateVolume creates a new EBS volume, optionally restored from an
// existing EBS snapshot (snapshotID, real AWS's CreateVolumeInput.SnapshotId).
// When snapshotID is set: the snapshot must exist (ErrSnapshotNotFound
// otherwise); size defaults to the snapshot's VolumeSize when size is 0 and
// must be at least the snapshot's VolumeSize otherwise (real AWS rejects a
// smaller target); Encrypted/KmsKeyID are inherited from the snapshot, since
// a volume created from an encrypted snapshot is always encrypted in AWS.
func (b *InMemoryBackend) CreateVolume(
	az, volType string, size int, snapshotID string, volumeInitializationRate ...int32,
) (*Volume, error) {
	if az == "" {
		az = b.Region + "a"
	} else if err := b.validateZoneName(az); err != nil {
		return nil, err
	}

	if volType == "" {
		volType = volTypeDefaultGP2
	}

	b.mu.Lock("CreateVolume")
	defer b.mu.Unlock()

	var (
		encrypted bool
		kmsKeyID  string
	)

	if snapshotID != "" {
		snap, ok := b.snapshots.Get(snapshotID)
		if !ok {
			return nil, fmt.Errorf("%w: %s", ErrSnapshotNotFound, snapshotID)
		}

		switch {
		case size == 0:
			size = snap.VolumeSize
		case size < snap.VolumeSize:
			return nil, fmt.Errorf(
				"%w: %d GiB is smaller than snapshot %s's size of %d GiB",
				ErrInvalidParameter, size, snapshotID, snap.VolumeSize,
			)
		}

		encrypted = snap.Encrypted
		kmsKeyID = snap.KmsKeyID
	}

	if size <= 0 {
		size = 8
	}

	id := newVolumeID()
	now := b.now()
	state, availableAt := stateAvailable, time.Time{}

	if b.volumeCreateDelay > 0 {
		state, availableAt = volumeStateCreating, now.Add(b.volumeCreateDelay)
	}

	vol := &Volume{
		ID:          id,
		AZ:          az,
		VolumeType:  volType,
		Size:        size,
		State:       state,
		AvailableAt: availableAt,
		CreateTime:  now,
		SnapshotID:  snapshotID,
		Encrypted:   encrypted,
		KmsKeyID:    kmsKeyID,
	}
	if len(volumeInitializationRate) > 0 {
		vol.VolumeInitializationRate = volumeInitializationRate[0]
	}
	b.volumes.Put(vol)

	cp := *vol

	return &cp, nil
}

// DescribeVolumes returns volumes, optionally filtered by IDs.
// When ids are provided, lookups are O(len(ids)) via the volume map rather
// than scanning every volume in the backend.
func (b *InMemoryBackend) DescribeVolumes(ids []string) []*Volume {
	b.mu.RLock("DescribeVolumes")
	defer b.mu.RUnlock()

	if len(ids) > 0 {
		out := make([]*Volume, 0, len(ids))

		for _, id := range ids {
			vol, ok := b.volumes.Get(id)
			if !ok {
				continue
			}

			cp := *vol
			out = append(out, &cp)
		}

		return out
	}

	out := make([]*Volume, 0, b.volumes.Len())

	for _, vol := range b.volumes.All() {
		cp := *vol
		out = append(out, &cp)
	}

	return out
}

// DeleteVolume removes a volume by ID.
func (b *InMemoryBackend) DeleteVolume(id string) error {
	b.mu.Lock("DeleteVolume")
	defer b.mu.Unlock()

	vol, ok := b.volumes.Get(id)
	if !ok {
		return fmt.Errorf("%w: %s", ErrVolumeNotFound, id)
	}

	if vol.Attachment != nil {
		return fmt.Errorf(
			"%w: volume %s is attached to instance %s",
			ErrVolumeInUse,
			id,
			vol.Attachment.InstanceID,
		)
	}
	b.volumes.Delete(id)
	delete(b.tags, id)

	return nil
}

// AttachVolume attaches a volume to an instance. ebsCardIndex is an
// optional trailing arg (api_op_AttachVolume.go: "Some instance types
// support multiple EBS cards. The default EBS card index is 0") --
// variadic to stay back-compatible with existing call sites.
func (b *InMemoryBackend) AttachVolume(
	volumeID, instanceID, device string, ebsCardIndex ...int32,
) (*VolumeAttachment, error) {
	b.mu.Lock("AttachVolume")
	defer b.mu.Unlock()

	vol, ok := b.volumes.Get(volumeID)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrVolumeNotFound, volumeID)
	}

	if vol.State == volumeStateCreating {
		return nil, fmt.Errorf("%w: volume %s is in the creating state", ErrVolumeNotAvailable, volumeID)
	}

	if vol.Attachment != nil {
		return nil, fmt.Errorf("%w: volume %s is already attached", ErrVolumeInUse, volumeID)
	}

	if _, instOK := b.instances.Get(instanceID); !instOK {
		return nil, fmt.Errorf("%w: %s", ErrInstanceNotFound, instanceID)
	}

	var cardIndex int32
	if len(ebsCardIndex) > 0 {
		cardIndex = ebsCardIndex[0]
	}

	att := &VolumeAttachment{
		VolumeID:     volumeID,
		InstanceID:   instanceID,
		Device:       device,
		EbsCardIndex: cardIndex,
		State:        attachmentStateAttached,
		AttachTime:   time.Now(),
	}
	vol.Attachment = att
	vol.State = stateInUse

	return att, nil
}

// DetachVolume detaches a volume from its instance.
func (b *InMemoryBackend) DetachVolume(volumeID string, _ bool) (*VolumeAttachment, error) {
	b.mu.Lock("DetachVolume")
	defer b.mu.Unlock()

	vol, ok := b.volumes.Get(volumeID)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrVolumeNotFound, volumeID)
	}

	if vol.Attachment == nil {
		return nil, fmt.Errorf("%w: volume %s is not attached", ErrInvalidParameter, volumeID)
	}

	att := *vol.Attachment
	att.State = "detached"
	vol.Attachment = nil
	vol.State = stateAvailable

	return &att, nil
}

// SetVolumeCreateDelay sets how long CreateVolume leaves a volume in the creating state; zero is instant.
func (b *InMemoryBackend) SetVolumeCreateDelay(d time.Duration) {
	b.mu.Lock("SetVolumeCreateDelay")
	defer b.mu.Unlock()

	b.volumeCreateDelay = d
}

// SetClock overrides the clock behind volume creation deadlines; nil restores time.Now.
func (b *InMemoryBackend) SetClock(clock func() time.Time) {
	b.mu.Lock("SetClock")
	defer b.mu.Unlock()

	b.clock = clock
}

func (b *InMemoryBackend) now() time.Time {
	if b.clock != nil {
		return b.clock()
	}

	return time.Now()
}

func (b *InMemoryBackend) volumesTransitionalLocked() bool {
	for _, v := range b.volumes.All() {
		if v.State == volumeStateCreating {
			return true
		}
	}

	return false
}

func (b *InMemoryBackend) advanceVolumesLocked() {
	now := b.now()

	for _, v := range b.volumes.All() {
		if v.State == volumeStateCreating && !now.Before(v.AvailableAt) {
			v.State = stateAvailable
			v.AvailableAt = time.Time{}
		}
	}
}
