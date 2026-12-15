package kinesisanalyticsv2

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
)

const (
	snapshotModeLegacy   = "APPLICATION_SNAPSHOTS_LEGACY"
	snapshotModeEnhanced = "ENHANCED_SNAPSHOTS"

	snapshotStatusCreating = "CREATING"
	snapshotStatusReady    = "READY"
	snapshotStatusDeleting = "DELETING"

	snapOpCreate = "CreateSnapshot"
	snapOpDelete = "DeleteSnapshot"
	snapOpImport = "ImportSnapshot"
	snapOpExport = "ExportSnapshot"

	snapOpStatusInProgress = "IN_PROGRESS"
	snapOpStatusSuccessful = "SUCCESSFUL"

	snapshotFormatCanonical = "CANONICAL"
	initiatorUser           = "USER"

	keyTypeAWSOwned        = "AWS_OWNED_KEY"
	keyTypeCustomerManaged = "CUSTOMER_MANAGED_KEY"
	storageLocationS3      = "S3"

	systemSnapshotPrefix = "SYSTEMSNAPSHOT"
	maxSnapshotNameLen   = 256
	flinkMajorWithMinor  = 2
	enhancedMinFlinkMin  = 20
	timestampTolerance   = 1e-3
)

// EnhancedSnapshot is an account-and-region scoped enhanced snapshot.
type EnhancedSnapshot struct {
	CreatedAt                 time.Time `json:"CreatedAt"`
	SettleAt                  time.Time `json:"SettleAt"`
	DeleteAt                  time.Time `json:"DeleteAt"`
	SourceApplicationCreation time.Time `json:"SourceApplicationCreation"`
	InitiatorOperation        string    `json:"InitiatorOperation"`
	SourceBucketARN           string    `json:"SourceBucketARN,omitempty"`
	ARN                       string    `json:"ARN"`
	Description               string    `json:"Description,omitempty"`
	Format                    string    `json:"Format"`
	Initiator                 string    `json:"Initiator"`
	Region                    string    `json:"Region"`
	RuntimeEnvironment        string    `json:"RuntimeEnvironment,omitempty"`
	SourceApplicationName     string    `json:"SourceApplicationName,omitempty"`
	Name                      string    `json:"Name"`
	SourceKeyPrefix           string    `json:"SourceKeyPrefix,omitempty"`
	KeyType                   string    `json:"KeyType"`
	KeyID                     string    `json:"KeyId,omitempty"`
	SourceApplicationARN      string    `json:"SourceApplicationARN,omitempty"`
	Tags                      []Tag     `json:"Tags,omitempty"`
	SourceApplicationVersion  int64     `json:"SourceApplicationVersion,omitempty"`
	SizeBytes                 int64     `json:"SizeBytes,omitempty"`
	Failed                    bool      `json:"Failed,omitempty"`
}

// SnapshotOperation records one operation performed on an enhanced snapshot.
type SnapshotOperation struct {
	StartTime       time.Time `json:"StartTime"`
	SettleAt        time.Time `json:"SettleAt"`
	Region          string    `json:"Region"`
	SnapshotName    string    `json:"SnapshotName"`
	SnapshotARN     string    `json:"SnapshotARN"`
	ID              string    `json:"Id"`
	Operation       string    `json:"Operation"`
	ApplicationName string    `json:"ApplicationName,omitempty"`
	SrcBucketARN    string    `json:"SrcBucketARN,omitempty"`
	SrcKeyPrefix    string    `json:"SrcKeyPrefix,omitempty"`
	DstBucketARN    string    `json:"DstBucketARN,omitempty"`
	DstKeyPrefix    string    `json:"DstKeyPrefix,omitempty"`
	ExportedPrefix  string    `json:"ExportedPrefix,omitempty"`
	SrcKeyType      string    `json:"SrcKeyType,omitempty"`
	SrcKeyID        string    `json:"SrcKeyId,omitempty"`
	DstKeyType      string    `json:"DstKeyType,omitempty"`
	DstKeyID        string    `json:"DstKeyId,omitempty"`
	FailureCode     string    `json:"FailureCode,omitempty"`
	FailureMessage  string    `json:"FailureMessage,omitempty"`
	SizeBytes       int64     `json:"SizeBytes,omitempty"`
	Settled         bool      `json:"Settled,omitempty"`
}

// EncryptionSpec is a snapshot encryption configuration.
type EncryptionSpec struct {
	KeyType string
	KeyID   string
}

// S3PrefixSpec is an S3 bucket ARN and key prefix.
type S3PrefixSpec struct {
	BucketARN string
	KeyPrefix string
}

// ExportSpec is the validated ExportSnapshot destination.
type ExportSpec struct {
	Encryption      *EncryptionSpec
	Destination     S3PrefixSpec
	DestinationType string
	ExportRoleArn   string
}

// ImportSpec is the validated ImportSnapshot source and options.
type ImportSpec struct {
	SourceType     string
	ImportRoleArn  string
	SnapshotFormat string
	Description    string
	Source         S3PrefixSpec
	SourceEnc      *EncryptionSpec
	DestEnc        *EncryptionSpec
	Tags           []Tag
}

// SnapshotAccepted is the synchronous result of a snapshot-mutating call.
type SnapshotAccepted struct {
	SnapshotARN     string
	OperationID     string
	OperationStatus string
	SnapshotStatus  string
}

func enhancedSnapshotKey(region, name string) string { return region + "#" + name }

func enhancedSnapshotKeyFn(v *EnhancedSnapshot) string { return enhancedSnapshotKey(v.Region, v.Name) }

func enhancedSnapshotARNKeyFn(v *EnhancedSnapshot) string { return v.ARN }

func snapshotOperationKeyFn(v *SnapshotOperation) string {
	return enhancedSnapshotKey(v.Region, v.SnapshotName) + "#" + v.ID
}

func snapshotOperationSnapshotKeyFn(v *SnapshotOperation) string {
	return enhancedSnapshotKey(v.Region, v.SnapshotName)
}

// StatusAt reports the snapshot status derived from its timestamps.
func (s *EnhancedSnapshot) StatusAt(now time.Time) string {
	switch {
	case !s.DeleteAt.IsZero():
		return snapshotStatusDeleting
	case s.Failed && !now.Before(s.SettleAt):
		return operationFailed
	case now.Before(s.SettleAt):
		return snapshotStatusCreating
	default:
		return snapshotStatusReady
	}
}

func (s *EnhancedSnapshot) goneAt(now time.Time) bool {
	return !s.DeleteAt.IsZero() && !now.Before(s.DeleteAt)
}

// StatusAt reports the operation status derived from its timestamps.
func (o *SnapshotOperation) StatusAt(now time.Time) string {
	if now.Before(o.SettleAt) {
		return snapOpStatusInProgress
	}

	if o.FailureCode != "" {
		return operationFailed
	}

	return snapOpStatusSuccessful
}

func validSnapshotName(name string) error {
	if name == "" || len(name) > maxSnapshotNameLen {
		return fmt.Errorf("%w: SnapshotName must be 1-%d characters", ErrValidation, maxSnapshotNameLen)
	}

	for _, r := range name {
		ok := r == '_' || r == '.' || r == '-' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
		if !ok {
			return fmt.Errorf("%w: SnapshotName must match [a-zA-Z0-9_.-]+", ErrValidation)
		}
	}

	if strings.HasPrefix(name, systemSnapshotPrefix) {
		return fmt.Errorf("%w: SnapshotName must not begin with %s", ErrValidation, systemSnapshotPrefix)
	}

	return nil
}

func validEncryption(e *EncryptionSpec) error {
	if e == nil {
		return nil
	}

	switch e.KeyType {
	case keyTypeAWSOwned:
		return nil
	case keyTypeCustomerManaged:
		if e.KeyID == "" {
			return fmt.Errorf("%w: KeyId is required for %s", ErrValidation, keyTypeCustomerManaged)
		}

		return nil
	}

	return fmt.Errorf("%w: unsupported KeyType %q", ErrValidation, e.KeyType)
}

func validS3Prefix(p S3PrefixSpec, field string) error {
	if !arn.HasService(p.BucketARN, "s3") {
		return fmt.Errorf("%w: %s.BucketARN must be an S3 bucket ARN", ErrValidation, field)
	}

	return nil
}

func validRoleARN(role, field string) error {
	if !arn.HasService(role, "iam") {
		return fmt.Errorf("%w: %s must be an IAM role ARN", ErrValidation, field)
	}

	return nil
}

func encOrDefault(e *EncryptionSpec) EncryptionSpec {
	if e == nil || e.KeyType == "" {
		return EncryptionSpec{KeyType: keyTypeAWSOwned}
	}

	return *e
}

func flinkAtLeast120(runtime string) bool {
	rest, ok := strings.CutPrefix(runtime, "FLINK-")
	if !ok {
		return false
	}

	parts := strings.Split(rest, "_")
	if len(parts) != flinkMajorWithMinor {
		return false
	}

	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return false
	}

	return major > 1 || major == 1 && minor >= enhancedMinFlinkMin
}

func (b *InMemoryBackend) snapshotARN(region, name string) string {
	return arn.Build("kinesisanalytics", region, b.accountID, "snapshot/"+name)
}

// purgeGoneSnapshotsLocked drops snapshots whose deletion has completed, with their operations.
func (b *InMemoryBackend) purgeGoneSnapshotsLocked(now time.Time) {
	for _, s := range b.enhancedSnapshots.All() {
		if !s.goneAt(now) {
			continue
		}

		for _, op := range b.snapshotOperationsBySnapshot.Get(enhancedSnapshotKey(s.Region, s.Name)) {
			b.snapshotOperations.Delete(snapshotOperationKeyFn(op))
		}

		b.enhancedSnapshots.Delete(enhancedSnapshotKeyFn(s))
	}
}

// visibleSnapshotLocked returns the live snapshot or ErrNotFound.
func (b *InMemoryBackend) visibleSnapshotLocked(region, name string, now time.Time) (*EnhancedSnapshot, error) {
	s, ok := b.enhancedSnapshots.Get(enhancedSnapshotKey(region, name))
	if !ok || s.goneAt(now) {
		return nil, fmt.Errorf("%w: snapshot %s not found", ErrNotFound, name)
	}

	return s, nil
}

func (b *InMemoryBackend) newSnapshotOpLocked(
	s *EnhancedSnapshot, operation string, now, settle time.Time,
) *SnapshotOperation {
	op := &SnapshotOperation{
		Region:       s.Region,
		SnapshotName: s.Name,
		SnapshotARN:  s.ARN,
		ID:           b.newResourceID("snapop"),
		Operation:    operation,
		StartTime:    now,
		SettleAt:     settle,
	}
	b.snapshotOperations.Put(op)

	return op
}

func (b *InMemoryBackend) operationInProgressLocked(
	region, snapshotName, operation string, now time.Time,
) bool {
	for _, op := range b.snapshotOperationsBySnapshot.Get(enhancedSnapshotKey(region, snapshotName)) {
		if op.Operation == operation && now.Before(op.SettleAt) {
			return true
		}
	}

	return false
}

// CreateSnapshot creates an enhanced snapshot of a running application.
func (b *InMemoryBackend) CreateSnapshot(
	ctx context.Context, appName, snapshotName, description string, tags []Tag,
) (*SnapshotAccepted, error) {
	if err := validSnapshotName(snapshotName); err != nil {
		return nil, err
	}

	region := getRegion(ctx, b.defaultRegion)
	now := time.Now().UTC()

	b.settleSnapshotOps(ctx)

	b.mu.Lock("CreateSnapshot")
	defer b.mu.Unlock()

	b.purgeGoneSnapshotsLocked(now)

	app, ok := b.findApplication(region, appName)
	if !ok {
		return nil, fmt.Errorf("%w: application %s not found", ErrNotFound, appName)
	}

	if app.SnapshotMode != snapshotModeEnhanced || !flinkAtLeast120(app.RuntimeEnvironment) {
		return nil, fmt.Errorf(
			"%w: enhanced snapshots need %s mode on Apache Flink 1.20 or later",
			ErrUnsupportedOperation, snapshotModeEnhanced)
	}

	if app.effectiveStatus() != ApplicationStatusRunning {
		return nil, fmt.Errorf("%w: application %s is not RUNNING", ErrAlreadyExists, appName)
	}

	if b.enhancedSnapshots.Has(enhancedSnapshotKey(region, snapshotName)) {
		return nil, fmt.Errorf("%w: snapshot %s already exists", ErrAlreadyExists, snapshotName)
	}

	if b.createInProgressForAppLocked(region, appName, now) {
		return nil, fmt.Errorf("%w: a CreateSnapshot operation is already in progress", ErrLimitExceeded)
	}

	enc := encOrDefault(nil)
	if app.EncryptionConfig != nil && app.EncryptionConfig.KeyType != "" {
		enc = EncryptionSpec{KeyType: app.EncryptionConfig.KeyType, KeyID: app.EncryptionConfig.KeyID}
	}

	settle := now.Add(b.lifecycleDelay)
	s := &EnhancedSnapshot{
		Region:                    region,
		Name:                      snapshotName,
		ARN:                       b.snapshotARN(region, snapshotName),
		Description:               description,
		Format:                    snapshotFormatCanonical,
		Initiator:                 initiatorUser,
		InitiatorOperation:        snapOpCreate,
		RuntimeEnvironment:        app.RuntimeEnvironment,
		SourceApplicationName:     appName,
		SourceApplicationCreation: app.CreatedAt,
		SourceApplicationVersion:  app.ApplicationVersionID,
		SourceApplicationARN:      app.ApplicationARN,
		KeyType:                   enc.KeyType,
		KeyID:                     enc.KeyID,
		Tags:                      cloneTags(tags),
		CreatedAt:                 now,
		SettleAt:                  settle,
	}
	b.enhancedSnapshots.Put(s)

	op := b.newSnapshotOpLocked(s, snapOpCreate, now, settle)
	op.ApplicationName = appName
	op.DstKeyType, op.DstKeyID = enc.KeyType, enc.KeyID

	return &SnapshotAccepted{
		SnapshotARN:     s.ARN,
		OperationID:     op.ID,
		OperationStatus: snapOpStatusInProgress,
		SnapshotStatus:  snapshotStatusCreating,
	}, nil
}

func (b *InMemoryBackend) createInProgressForAppLocked(region, appName string, now time.Time) bool {
	for _, op := range b.snapshotOperations.All() {
		if op.Region == region && op.Operation == snapOpCreate && op.ApplicationName == appName &&
			now.Before(op.SettleAt) {
			return true
		}
	}

	return false
}

// ImportSnapshot registers an enhanced snapshot imported from an S3 savepoint location.
func (b *InMemoryBackend) ImportSnapshot(
	ctx context.Context, snapshotName string, spec ImportSpec,
) (*SnapshotAccepted, error) {
	if err := validSnapshotName(snapshotName); err != nil {
		return nil, err
	}

	if err := validateImportSpec(&spec); err != nil {
		return nil, err
	}

	region := getRegion(ctx, b.defaultRegion)
	now := time.Now().UTC()

	b.settleSnapshotOps(ctx)

	b.mu.Lock("ImportSnapshot")
	defer b.mu.Unlock()

	b.purgeGoneSnapshotsLocked(now)

	if b.enhancedSnapshots.Has(enhancedSnapshotKey(region, snapshotName)) {
		return nil, fmt.Errorf("%w: snapshot %s already exists", ErrAlreadyExists, snapshotName)
	}

	dest := encOrDefault(spec.DestEnc)
	settle := now.Add(b.lifecycleDelay)
	s := &EnhancedSnapshot{
		Region:             region,
		Name:               snapshotName,
		ARN:                b.snapshotARN(region, snapshotName),
		Description:        spec.Description,
		Format:             snapshotFormatCanonical,
		Initiator:          initiatorUser,
		InitiatorOperation: snapOpImport,
		SourceBucketARN:    spec.Source.BucketARN,
		SourceKeyPrefix:    spec.Source.KeyPrefix,
		KeyType:            dest.KeyType,
		KeyID:              dest.KeyID,
		Tags:               cloneTags(spec.Tags),
		CreatedAt:          now,
		SettleAt:           settle,
	}
	b.enhancedSnapshots.Put(s)

	op := b.newSnapshotOpLocked(s, snapOpImport, now, settle)
	op.SrcBucketARN, op.SrcKeyPrefix = spec.Source.BucketARN, spec.Source.KeyPrefix
	op.DstKeyType, op.DstKeyID = dest.KeyType, dest.KeyID

	if spec.SourceEnc != nil {
		op.SrcKeyType, op.SrcKeyID = spec.SourceEnc.KeyType, spec.SourceEnc.KeyID
	}

	return &SnapshotAccepted{
		SnapshotARN:     s.ARN,
		OperationID:     op.ID,
		OperationStatus: snapOpStatusInProgress,
		SnapshotStatus:  snapshotStatusCreating,
	}, nil
}

func validateImportSpec(spec *ImportSpec) error {
	if spec.SourceType != storageLocationS3 {
		return fmt.Errorf("%w: SourceType must be %s", ErrValidation, storageLocationS3)
	}

	if spec.SnapshotFormat != "" && spec.SnapshotFormat != snapshotFormatCanonical {
		return fmt.Errorf("%w: unsupported SnapshotFormat %q", ErrValidation, spec.SnapshotFormat)
	}

	if err := validRoleARN(spec.ImportRoleArn, "ImportRoleArn"); err != nil {
		return err
	}

	if err := validS3Prefix(spec.Source, "SourceS3PrefixLocation"); err != nil {
		return err
	}

	if err := validEncryption(spec.SourceEnc); err != nil {
		return err
	}

	return validEncryption(spec.DestEnc)
}

// ExportSnapshot starts exporting a READY snapshot to an S3 prefix.
func (b *InMemoryBackend) ExportSnapshot(
	ctx context.Context, snapshotName string, spec ExportSpec,
) (*SnapshotAccepted, error) {
	if spec.DestinationType != storageLocationS3 {
		return nil, fmt.Errorf("%w: DestinationType must be %s", ErrValidation, storageLocationS3)
	}

	if err := validRoleARN(spec.ExportRoleArn, "ExportRoleArn"); err != nil {
		return nil, err
	}

	if err := validS3Prefix(spec.Destination, "DestinationS3PrefixLocation"); err != nil {
		return nil, err
	}

	if err := validEncryption(spec.Encryption); err != nil {
		return nil, err
	}

	region := getRegion(ctx, b.defaultRegion)
	now := time.Now().UTC()

	b.settleSnapshotOps(ctx)

	b.mu.Lock("ExportSnapshot")
	defer b.mu.Unlock()

	b.purgeGoneSnapshotsLocked(now)

	s, err := b.visibleSnapshotLocked(region, snapshotName, now)
	if err != nil {
		return nil, err
	}

	if st := s.StatusAt(now); st != snapshotStatusReady {
		return nil, fmt.Errorf("%w: snapshot %s is %s, not READY", ErrAlreadyExists, snapshotName, st)
	}

	if b.operationInProgressLocked(region, snapshotName, snapOpExport, now) {
		return nil, fmt.Errorf("%w: an export of snapshot %s is already in progress", ErrLimitExceeded, snapshotName)
	}

	op := b.newSnapshotOpLocked(s, snapOpExport, now, now.Add(b.lifecycleDelay))
	op.DstBucketARN, op.DstKeyPrefix = spec.Destination.BucketARN, spec.Destination.KeyPrefix
	op.ExportedPrefix = exportedPrefix(spec.Destination.KeyPrefix, snapshotName, op.ID)
	op.SrcKeyType, op.SrcKeyID = s.KeyType, s.KeyID

	dest := encOrDefault(spec.Encryption)
	op.DstKeyType, op.DstKeyID = dest.KeyType, dest.KeyID

	return &SnapshotAccepted{OperationID: op.ID, OperationStatus: snapOpStatusInProgress}, nil
}

func exportedPrefix(keyPrefix, snapshotName, opID string) string {
	base := strings.TrimSuffix(keyPrefix, "/")
	if base != "" {
		base += "/"
	}

	return base + snapshotName + "/" + opID + "/"
}

// DeleteSnapshot starts deleting a READY or FAILED snapshot once any running export finishes.
func (b *InMemoryBackend) DeleteSnapshot(
	ctx context.Context, snapshotName string, creationSeconds float64,
) (*SnapshotAccepted, error) {
	region := getRegion(ctx, b.defaultRegion)
	now := time.Now().UTC()

	b.settleSnapshotOps(ctx)

	b.mu.Lock("DeleteSnapshot")
	defer b.mu.Unlock()

	b.purgeGoneSnapshotsLocked(now)

	s, err := b.visibleSnapshotLocked(region, snapshotName, now)
	if err != nil {
		return nil, err
	}

	if diff := creationSeconds - awstime.Epoch(s.CreatedAt); diff > timestampTolerance || diff < -timestampTolerance {
		return nil, fmt.Errorf("%w: SnapshotCreationTimestamp does not match snapshot %s", ErrValidation, snapshotName)
	}

	if st := s.StatusAt(now); st != snapshotStatusReady && st != operationFailed {
		return nil, fmt.Errorf("%w: snapshot %s is %s", ErrAlreadyExists, snapshotName, st)
	}

	deleteAt := now.Add(b.lifecycleDelay)

	for _, op := range b.snapshotOperationsBySnapshot.Get(enhancedSnapshotKey(region, snapshotName)) {
		if op.Operation == snapOpExport && op.SettleAt.After(deleteAt) {
			deleteAt = op.SettleAt
		}
	}

	s.DeleteAt = deleteAt
	op := b.newSnapshotOpLocked(s, snapOpDelete, now, deleteAt)

	return &SnapshotAccepted{
		SnapshotARN:     s.ARN,
		OperationID:     op.ID,
		OperationStatus: snapOpStatusInProgress,
		SnapshotStatus:  snapshotStatusDeleting,
	}, nil
}
