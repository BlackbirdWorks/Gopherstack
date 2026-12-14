package fsx

import (
	"fmt"
	"slices"
	"sort"

	"github.com/google/uuid"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
	"github.com/blackbirdworks/gopherstack/pkgs/store"
)

const (
	lifecycleCreated = "CREATED"

	filterNameStorageVirtualMachineID = "storage-virtual-machine-id"
	filterNameDestinationVolumeID     = "destination-volume-id"

	scopeFileSystem = "FILESYSTEM"
	scopeSVM        = "SVM"
)

func filtersByFileSystem() []string { return []string{filterNameFileSystemID} }

func filtersByFileSystemSVM() []string {
	return []string{filterNameFileSystemID, filterNameStorageVirtualMachineID}
}

func filtersByRelationship() []string {
	return []string{filterNameFileSystemID, filterNameDestinationVolumeID}
}

// protectionScope is the file-system or SVM a policy is attached to.
type protectionScope struct {
	scope string
	fsID  string
	svmID string
}

func newProtectionID(prefix string) string { return awsid.New(prefix) }

func (b *InMemoryBackend) protectionARN(kind, id string) string {
	return arn.Build("fsx", b.region, b.accountID, kind+"/"+id)
}

func (b *InMemoryBackend) requireONTAPFileSystemLocked(fsID string) error {
	fs, ok := b.fileSystems.Get(fsID)
	if !ok {
		return ErrFileSystemNotFound
	}

	if fs.FileSystemType != fileSystemTypeONTAP {
		return fmt.Errorf("%w: file system %s is not an ONTAP file system", ErrValidation, fsID)
	}

	return nil
}

func (b *InMemoryBackend) resolveScopeLocked(fsID, svmID string) (protectionScope, error) {
	if (fsID == "") == (svmID == "") {
		return protectionScope{}, fmt.Errorf(
			"%w: you must specify either FileSystemId or StorageVirtualMachineId, but not both", ErrValidation,
		)
	}

	if svmID != "" {
		svm, ok := b.storageVirtualMachines.Get(svmID)
		if !ok {
			return protectionScope{}, ErrStorageVirtualMachineNotFound
		}

		return protectionScope{scope: scopeSVM, fsID: svm.FileSystemID, svmID: svmID}, nil
	}

	if err := b.requireONTAPFileSystemLocked(fsID); err != nil {
		return protectionScope{}, err
	}

	return protectionScope{scope: scopeFileSystem, fsID: fsID}, nil
}

func (p protectionScope) publicFileSystemID() string {
	if p.scope == scopeFileSystem {
		return p.fsID
	}

	return ""
}

func (p protectionScope) publicSVMID() string { return p.svmID }

func newProtectionUUID() string { return uuid.NewString() }

func requireOneOf(field, value string, allowed ...string) error {
	if !slices.Contains(allowed, value) {
		return fmt.Errorf("%w: %s %q is not valid; expected one of %v", ErrValidation, field, value, allowed)
	}

	return nil
}

func validateFilterNames(filters []wireFilter, allowed []string) error {
	for _, f := range filters {
		if !slices.Contains(allowed, f.Name) {
			return fmt.Errorf("%w: filter name %q is not supported", ErrValidation, f.Name)
		}
	}

	return nil
}

// describeSpec drives describeResources for one resource family.
type describeSpec[V any] struct {
	table      *store.Table[V]
	key        func(*V) string
	field      func(*V, string) (string, bool)
	notFound   error
	nextToken  string
	ids        []string
	filters    []wireFilter
	maxResults int32
}

type describeQuery struct {
	nextToken  string
	ids        []string
	filters    []wireFilter
	maxResults int32
}

type scopedRecord interface {
	recordID() string
	scopeIDs() (string, string)
}

func describeScoped[V any, PV interface {
	*V
	scopedRecord
}, P any](
	b *InMemoryBackend, op string, q describeQuery, t *store.Table[V], notFound error, render func(*V) P,
) ([]P, string, error) {
	if err := validateFilterNames(q.filters, filtersByFileSystemSVM()); err != nil {
		return nil, "", err
	}

	b.mu.RLock(op)
	defer b.mu.RUnlock()

	return describeResources(describeSpec[V]{
		table: t,
		key:   func(v *V) string { return PV(v).recordID() },
		field: func(v *V, name string) (string, bool) {
			fsID, svmID := PV(v).scopeIDs()

			return scopeFilterField(fsID, svmID, name)
		},
		notFound:   notFound,
		ids:        q.ids,
		filters:    q.filters,
		maxResults: q.maxResults,
		nextToken:  q.nextToken,
	}, render)
}

func describeResources[V, P any](s describeSpec[V], render func(*V) P) ([]P, string, error) {
	if s.maxResults <= 0 {
		s.maxResults = maxResultsDefault
	}

	matches := func(v *V) bool {
		return matchesFilters(s.filters, func(n string) (string, bool) { return s.field(v, n) })
	}

	var all []*V

	if len(s.ids) > 0 {
		for _, id := range s.ids {
			v, ok := s.table.Get(id)
			if !ok || !matches(v) {
				return nil, "", s.notFound
			}

			all = append(all, v)
		}
	} else {
		for _, v := range s.table.All() {
			if matches(v) {
				all = append(all, v)
			}
		}

		sort.Slice(all, func(i, j int) bool { return s.key(all[i]) < s.key(all[j]) })
	}

	start, end, next := paginate(len(all), int(s.maxResults), s.nextToken, func(i int) string { return s.key(all[i]) })

	out := make([]P, 0, end-start)
	for _, v := range all[start:end] {
		out = append(out, render(v))
	}

	return out, next, nil
}

// registerProtectionTags records the creation tags under the resource ARN.
func (b *InMemoryBackend) registerProtectionTags(resourceARN string, tags []Tag) {
	b.tags[resourceARN] = tagsSliceToMap(tags)
}

// deleteProtectionForFileSystemLocked cascades a file system delete to every
// ONTAP data-protection resource that belongs to it.
func (b *InMemoryBackend) deleteProtectionForFileSystemLocked(fsID string) {
	deleteMatching(b, b.clusterPeers, func(v *storedClusterPeer) bool { return v.FileSystemID == fsID },
		func(v *storedClusterPeer) string { return v.ClusterPeerID },
		func(v *storedClusterPeer) string { return v.ResourceARN })
	deleteMatching(b, b.snapmirrorPolicies, func(v *storedSnapmirrorPolicy) bool { return v.FileSystemID == fsID },
		func(v *storedSnapmirrorPolicy) string { return v.SnapmirrorPolicyID },
		func(v *storedSnapmirrorPolicy) string { return v.ResourceARN })
	deleteMatching(b, b.snapmirrorRelationships,
		func(v *storedSnapmirrorRelationship) bool { return v.FileSystemID == fsID },
		func(v *storedSnapmirrorRelationship) string { return v.SnapmirrorRelationshipID },
		func(v *storedSnapmirrorRelationship) string { return v.ResourceARN })
	deleteMatching(b, b.snapshotPolicies, func(v *storedSnapshotPolicy) bool { return v.FileSystemID == fsID },
		func(v *storedSnapshotPolicy) string { return v.SnapshotPolicyID },
		func(v *storedSnapshotPolicy) string { return v.ResourceARN })
	deleteMatching(b, b.storageVirtualMachinePeers,
		func(v *storedStorageVirtualMachinePeer) bool { return v.FileSystemID == fsID },
		func(v *storedStorageVirtualMachinePeer) string { return v.StorageVirtualMachinePeerID },
		func(v *storedStorageVirtualMachinePeer) string { return v.ResourceARN })
}

// deleteProtectionForSVMLocked cascades an SVM delete to the policies and
// peers scoped to it.
func (b *InMemoryBackend) deleteProtectionForSVMLocked(svmID string) {
	deleteMatching(
		b,
		b.snapmirrorPolicies,
		func(v *storedSnapmirrorPolicy) bool { return v.StorageVirtualMachineID == svmID },
		func(v *storedSnapmirrorPolicy) string { return v.SnapmirrorPolicyID },
		func(v *storedSnapmirrorPolicy) string { return v.ResourceARN },
	)
	deleteMatching(
		b,
		b.snapshotPolicies,
		func(v *storedSnapshotPolicy) bool { return v.StorageVirtualMachineID == svmID },
		func(v *storedSnapshotPolicy) string { return v.SnapshotPolicyID },
		func(v *storedSnapshotPolicy) string { return v.ResourceARN },
	)
	deleteMatching(b, b.storageVirtualMachinePeers,
		func(v *storedStorageVirtualMachinePeer) bool { return v.StorageVirtualMachineID == svmID },
		func(v *storedStorageVirtualMachinePeer) string { return v.StorageVirtualMachinePeerID },
		func(v *storedStorageVirtualMachinePeer) string { return v.ResourceARN })
}

// deleteProtectionForVolumeLocked drops SnapMirror relationships whose
// destination is the deleted volume.
func (b *InMemoryBackend) deleteProtectionForVolumeLocked(volumeID string) {
	deleteMatching(b, b.snapmirrorRelationships,
		func(v *storedSnapmirrorRelationship) bool { return v.DestinationVolumeID == volumeID },
		func(v *storedSnapmirrorRelationship) string { return v.SnapmirrorRelationshipID },
		func(v *storedSnapmirrorRelationship) string { return v.ResourceARN })
}

func deleteMatching[V any](
	b *InMemoryBackend, t *store.Table[V], match func(*V) bool, keyOf, arnOf func(*V) string,
) {
	var keys []string

	t.Range(func(v *V) bool {
		if match(v) {
			keys = append(keys, keyOf(v))
			delete(b.tags, arnOf(v))
		}

		return true
	})

	for _, k := range keys {
		t.Delete(k)
	}
}

func (b *InMemoryBackend) protectionARNExists(resourceARN string) bool {
	return hasResourceARN(b.clusterPeers, func(v *storedClusterPeer) string { return v.ResourceARN }, resourceARN) ||
		hasResourceARN(
			b.snapmirrorPolicies,
			func(v *storedSnapmirrorPolicy) string { return v.ResourceARN },
			resourceARN,
		) ||
		hasResourceARN(b.snapmirrorRelationships,
			func(v *storedSnapmirrorRelationship) string { return v.ResourceARN }, resourceARN) ||
		hasResourceARN(
			b.snapshotPolicies,
			func(v *storedSnapshotPolicy) string { return v.ResourceARN },
			resourceARN,
		) ||
		hasResourceARN(b.storageVirtualMachinePeers,
			func(v *storedStorageVirtualMachinePeer) string { return v.ResourceARN }, resourceARN)
}
