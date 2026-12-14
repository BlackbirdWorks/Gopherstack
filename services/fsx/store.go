package fsx

import (
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/lockmetrics"
	"github.com/blackbirdworks/gopherstack/pkgs/store"
)

const (
	lifecycleAvailable = "AVAILABLE"
	// svmLifecycleCreated is the real terminal lifecycle value for a storage
	// virtual machine (types.StorageVirtualMachineLifecycle, fsx@v1.68.4
	// types/enums.go). SVMs never reach "AVAILABLE" -- that's the file-system
	// lifecycle enum; the AWS provider's SVM create waiter targets
	// CREATED/MISCONFIGURED and errors on any other terminal value.
	svmLifecycleCreated     = "CREATED"
	lifecycleDeleting       = "DELETING"
	lifecycleDeleted        = "DELETED"
	backupTypeUserInitiated = "USER_INITIATED"

	// sharedVpcDisabled is the default/reset value of sharedVpcEnabled.
	sharedVpcDisabled = "false"

	fileSystemTypeLustre           = "LUSTRE"
	filterNameVolumeID             = "volume-id"
	svmSubtypeDefault              = "DEFAULT"
	fileSystemTypeWindows          = "WINDOWS"
	fileSystemTypeONTAP            = "ONTAP"
	fileSystemTypeOpenZFS          = "OPENZFS"
	lustreDeploymentTypeScratch1   = "SCRATCH_1"
	windowsDeploymentTypeSingleAZ1 = "SINGLE_AZ_1"
	windowsDeploymentTypeMultiAZ1  = "MULTI_AZ_1"
	ontapDeploymentTypeMultiAZ1    = "MULTI_AZ_1"
	lustreMountNameLen             = 8

	// defaultAutomaticBackupRetentionDays is the real-AWS default backup
	// retention for Windows/ONTAP/OpenZFS file systems when the create
	// request doesn't set AutomaticBackupRetentionDays.
	defaultAutomaticBackupRetentionDays = 30
	// defaultHAPairs is the real-AWS default HAPairs for ONTAP file systems.
	defaultHAPairs = 1
	// openZFSRootVolumeName is the fixed name AWS assigns to the
	// auto-created root volume of every FSx for OpenZFS file system.
	openZFSRootVolumeName = "fsx"
	// openZFSDefaultRecordSizeKiB is real AWS's documented default record
	// size (KiB) for an OpenZFS volume with no RecordSizeKiB override.
	openZFSDefaultRecordSizeKiB = 128
	// defaultNetworkType is CreateFileSystemInput.NetworkType's documented
	// omission default: "The default is IPV4." (api_op_CreateFileSystem.go).
	defaultNetworkType = "IPV4"

	// Minimum StorageCapacity (GiB) enforced by real AWS FSx per file system type.
	minStorageCapacityLustre  = 1200
	minStorageCapacityWindows = 32
	minStorageCapacityONTAP   = 1024
	minStorageCapacityOpenZFS = 64

	maxResultsDefault  = 2147483647
	maxTagKeyLen       = 128
	maxTagValueLen     = 256
	maxTagsPerResource = 50

	// AdministrativeActionType values (types/enums.go), matched exactly for
	// the two ops that synthesize a completed AdministrativeAction inline:
	// RestoreVolumeFromSnapshot and CopySnapshotAndUpdateVolume.
	administrativeActionTypeVolumeRestore            = "VOLUME_RESTORE"
	administrativeActionTypeVolumeUpdateWithSnapshot = "VOLUME_UPDATE_WITH_SNAPSHOT"
	administrativeActionStatusCompleted              = "COMPLETED"

	// S3AccessPointAttachmentType values (types/enums.go).
	s3APTypeOntap   = "ONTAP"
	s3APTypeOpenZFS = "OPENZFS"

	s3AccessPointAliasHexLen = 16

	// DataRepositoryTaskLifecycle values (types/enums.go).
	drtLifecycleExecuting = "EXECUTING"
	drtLifecycleSucceeded = "SUCCEEDED"
	drtLifecycleCanceling = "CANCELING"
	drtLifecycleCanceled  = "CANCELED"

	// dataRepositoryTaskCompletionDelay is the modeled duration a
	// DataRepositoryTask spends EXECUTING before this backend settles it at
	// SUCCEEDED. Real completion time depends on data volume/throughput
	// this emulator has no engine to simulate; a short fixed delay reaches
	// a terminal state deterministically instead of leaving the task
	// EXECUTING forever, matching the lazy-sweep pattern already used by
	// services/glue/reconciler.go and services/swf/timeout_sweep.go.
	dataRepositoryTaskCompletionDelay = 2 * time.Second
)

// InMemoryBackend implements StorageBackend using in-memory maps.
type InMemoryBackend struct {
	fileCaches             *store.Table[storedFileCache]
	storageVirtualMachines *store.Table[storedStorageVirtualMachine]
	fileSystems            *store.Table[storedFileSystem]
	backups                *store.Table[storedBackup]
	tags                   map[string]map[string]string
	aliases                map[string][]string
	dataRepositoryAssocs   *store.Table[storedDataRepositoryAssoc]
	dataRepositoryTasks    *store.Table[storedDataRepositoryTask]
	registry               *store.Registry
	mu                     *lockmetrics.RWMutex
	snapshots              *store.Table[storedSnapshot]
	volumes                *store.Table[storedVolume]
	s3AccessPoints         *store.Table[storedS3AccessPoint]

	clusterPeers               *store.Table[storedClusterPeer]
	snapmirrorPolicies         *store.Table[storedSnapmirrorPolicy]
	snapmirrorRelationships    *store.Table[storedSnapmirrorRelationship]
	snapshotPolicies           *store.Table[storedSnapshotPolicy]
	storageVirtualMachinePeers *store.Table[storedStorageVirtualMachinePeer]

	createFileSystemTokens map[string]fsCreateTokenEntry
	sharedVpcEnabled       string
	accountID              string
	region                 string
	lifecycleDelay         time.Duration
}

// NewInMemoryBackend constructs a new InMemoryBackend.
func NewInMemoryBackend(accountID, region string) *InMemoryBackend {
	b := &InMemoryBackend{
		mu:                     lockmetrics.New("fsx"),
		registry:               store.NewRegistry(),
		tags:                   make(map[string]map[string]string),
		aliases:                make(map[string][]string),
		createFileSystemTokens: make(map[string]fsCreateTokenEntry),
		sharedVpcEnabled:       sharedVpcDisabled,
		accountID:              accountID,
		region:                 region,
	}

	registerAllTables(b)

	return b
}

// AccountID returns the configured AWS account ID.
func (b *InMemoryBackend) AccountID() string { return b.accountID }

// Region returns the configured AWS region.
func (b *InMemoryBackend) Region() string { return b.region }

// Reset clears all stored state.
func (b *InMemoryBackend) Reset() {
	b.mu.Lock("Reset")
	defer b.mu.Unlock()

	b.registry.ResetAll()
	b.tags = make(map[string]map[string]string)
	b.aliases = make(map[string][]string)
	b.createFileSystemTokens = make(map[string]fsCreateTokenEntry)
	b.sharedVpcEnabled = sharedVpcDisabled
}

// hasResourceARN reports whether any value in t has the given ResourceARN, as
// extracted by arnOf. It backs arnExists's per-table checks.
func hasResourceARN[V any](t *store.Table[V], arnOf func(*V) string, resourceARN string) bool {
	found := false

	t.Range(func(v *V) bool {
		if arnOf(v) == resourceARN {
			found = true

			return false
		}

		return true
	})

	return found
}

// arnExists checks whether a resource ARN belongs to any known FSx resource.
func (b *InMemoryBackend) arnExists(resourceARN string) bool {
	if hasResourceARN(b.fileSystems, func(v *storedFileSystem) string { return v.ResourceARN }, resourceARN) {
		return true
	}

	if hasResourceARN(b.backups, func(v *storedBackup) string { return v.ResourceARN }, resourceARN) {
		return true
	}

	if hasResourceARN(b.fileCaches, func(v *storedFileCache) string { return v.ResourceARN }, resourceARN) {
		return true
	}

	if hasResourceARN(b.snapshots, func(v *storedSnapshot) string { return v.ResourceARN }, resourceARN) {
		return true
	}

	if hasResourceARN(
		b.storageVirtualMachines, func(v *storedStorageVirtualMachine) string { return v.ResourceARN }, resourceARN,
	) {
		return true
	}

	if hasResourceARN(b.volumes, func(v *storedVolume) string { return v.ResourceARN }, resourceARN) {
		return true
	}

	if hasResourceARN(
		b.dataRepositoryAssocs, func(v *storedDataRepositoryAssoc) string { return v.ResourceARN }, resourceARN,
	) {
		return true
	}

	if hasResourceARN(b.s3AccessPoints, func(v *storedS3AccessPoint) string { return v.ResourceARN }, resourceARN) {
		return true
	}

	if hasResourceARN(
		b.dataRepositoryTasks, func(v *storedDataRepositoryTask) string { return v.ResourceARN }, resourceARN,
	) {
		return true
	}

	return b.protectionARNExists(resourceARN)
}

// paginate returns (start, end, nextToken) for a sorted slice of length n.
// keyFn maps index → token string.
func paginate(n, maxResults int, nextToken string, keyFn func(int) string) (int, int, string) {
	start := 0
	if nextToken != "" {
		// Every caller sorts its slice ascending by keyFn's key, so a
		// resume point that's since been deleted still sorts between two
		// survivors: find the first surviving key >= nextToken. A miss
		// (nothing left is >= the token) defaults to n, not 0 -- an
		// equality match defaulting to 0 would restart at page one forever
		// on any stale or tampered token.
		start = n

		for i := range n {
			if keyFn(i) >= nextToken {
				start = i

				break
			}
		}
	}

	end := min(start+maxResults, n)

	var next string
	if end < n {
		next = keyFn(end)
	}

	return start, end, next
}

// SetLifecycleDelay sets how long new file systems, backups, volumes, snapshots, caches, storage
// virtual machines and associations report CREATING before AVAILABLE. Zero (the default) settles
// instantly; a negative value is ignored.
func (b *InMemoryBackend) SetLifecycleDelay(d time.Duration) {
	if d < 0 {
		return
	}

	b.mu.Lock("SetLifecycleDelay")
	defer b.mu.Unlock()

	b.lifecycleDelay = d
}

// readyAt returns when a resource created now settles; zero means immediately. Caller holds b.mu.
func (b *InMemoryBackend) readyAt() time.Time {
	if b.lifecycleDelay <= 0 {
		return time.Time{}
	}

	return time.Now().Add(b.lifecycleDelay)
}

// renderLifecycle reports CREATING until readyAt, otherwise the stored lifecycle.
func renderLifecycle(stored string, readyAt time.Time) string {
	if !readyAt.IsZero() && time.Now().Before(readyAt) {
		return "CREATING"
	}

	return stored
}
