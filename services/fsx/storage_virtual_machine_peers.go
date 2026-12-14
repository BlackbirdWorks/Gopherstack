package fsx

import (
	"fmt"
	"slices"
	"time"
)

const (
	svmPeerStatePeered    = "PEERED"
	svmPeerStateRejected  = "REJECTED"
	svmPeerStateSuspended = "SUSPENDED"
	svmPeerStateInitiated = "INITIATED"
	svmPeerStatePending   = "PENDING"
)

func svmPeerApplications() []string {
	return []string{"SNAPMIRROR", "FILE_COPY", "LUN_COPY", "FLEXCACHE"}
}

type storedStorageVirtualMachinePeer struct {
	ReadyAt                     time.Time `json:"readyAt,omitzero"`
	StorageVirtualMachinePeerID string    `json:"storageVirtualMachinePeerId"`
	StorageVirtualMachineID     string    `json:"storageVirtualMachineId"`
	FileSystemID                string    `json:"fileSystemId"`
	PeerSvmName                 string    `json:"peerSvmName"`
	PeerSvmAlias                string    `json:"peerSvmAlias,omitempty"`
	PeerClusterName             string    `json:"peerClusterName,omitempty"`
	State                       string    `json:"state"`
	ResourceARN                 string    `json:"resourceArn"`
	UUID                        string    `json:"uuid"`
	Applications                []string  `json:"applications"`
}

// StorageVirtualMachinePeer is the wire shape of types.StorageVirtualMachinePeer.
type StorageVirtualMachinePeer struct {
	FileSystemID                string   `json:"FileSystemId"`
	Lifecycle                   string   `json:"Lifecycle"`
	PeerClusterName             string   `json:"PeerClusterName,omitempty"`
	PeerSvmAlias                string   `json:"PeerSvmAlias,omitempty"`
	PeerSvmName                 string   `json:"PeerSvmName"`
	ResourceARN                 string   `json:"ResourceARN"`
	State                       string   `json:"State"`
	StorageVirtualMachineID     string   `json:"StorageVirtualMachineId"`
	StorageVirtualMachinePeerID string   `json:"StorageVirtualMachinePeerId"`
	UUID                        string   `json:"UUID"`
	Applications                []string `json:"Applications"`
	Tags                        []Tag    `json:"Tags,omitempty"`
}

func (p *storedStorageVirtualMachinePeer) toPublic(tags map[string]string) *StorageVirtualMachinePeer {
	return &StorageVirtualMachinePeer{
		Applications:                slices.Clone(p.Applications),
		FileSystemID:                p.FileSystemID,
		Lifecycle:                   renderLifecycle(lifecycleCreated, p.ReadyAt),
		PeerClusterName:             p.PeerClusterName,
		PeerSvmAlias:                p.PeerSvmAlias,
		PeerSvmName:                 p.PeerSvmName,
		ResourceARN:                 p.ResourceARN,
		State:                       p.State,
		StorageVirtualMachineID:     p.StorageVirtualMachineID,
		StorageVirtualMachinePeerID: p.StorageVirtualMachinePeerID,
		Tags:                        tagsMapToSlice(tags),
		UUID:                        p.UUID,
	}
}

func validateSvmPeerApplications(apps []string) error {
	if len(apps) == 0 {
		return fmt.Errorf("%w: Applications is required", ErrValidation)
	}

	for _, a := range apps {
		if err := requireOneOf("Application", a, svmPeerApplications()...); err != nil {
			return err
		}
	}

	return nil
}

type createStorageVirtualMachinePeerInput struct {
	StorageVirtualMachineID string   `json:"StorageVirtualMachineId"`
	PeerSvmName             string   `json:"PeerSvmName"`
	ClientRequestToken      string   `json:"ClientRequestToken,omitempty"`
	PeerClusterName         string   `json:"PeerClusterName,omitempty"`
	PeerSvmAlias            string   `json:"PeerSvmAlias,omitempty"`
	Applications            []string `json:"Applications"`
	Tags                    []Tag    `json:"Tags,omitempty"`
}

// CreateStorageVirtualMachinePeer creates an SVM peer relationship. A peer on
// the same cluster is PEERED at once; a peer on another cluster waits in
// INITIATED until UpdateStorageVirtualMachinePeer accepts it.
func (b *InMemoryBackend) CreateStorageVirtualMachinePeer(
	in *createStorageVirtualMachinePeerInput,
) (*StorageVirtualMachinePeer, error) {
	if in.StorageVirtualMachineID == "" || in.PeerSvmName == "" {
		return nil, fmt.Errorf("%w: StorageVirtualMachineId and PeerSvmName are required", ErrValidation)
	}

	if err := validateSvmPeerApplications(in.Applications); err != nil {
		return nil, err
	}

	if err := validateCreateTags(in.Tags); err != nil {
		return nil, err
	}

	b.mu.Lock("CreateStorageVirtualMachinePeer")
	defer b.mu.Unlock()

	fp, replayID, err := b.replayTokenLocked("CreateStorageVirtualMachinePeer", in.ClientRequestToken, in)
	if err != nil {
		return nil, err
	}

	if existing, ok := b.storageVirtualMachinePeers.Get(replayID); ok {
		return existing.toPublic(b.tags[existing.ResourceARN]), nil
	}

	svm, ok := b.storageVirtualMachines.Get(in.StorageVirtualMachineID)
	if !ok {
		return nil, ErrStorageVirtualMachineNotFound
	}

	state := svmPeerStatePeered
	if in.PeerClusterName != "" {
		state = svmPeerStateInitiated
	}

	id := newProtectionID("svmpeer-")
	p := &storedStorageVirtualMachinePeer{
		ReadyAt:                     b.readyAt(),
		StorageVirtualMachinePeerID: id,
		StorageVirtualMachineID:     svm.StorageVirtualMachineID,
		FileSystemID:                svm.FileSystemID,
		PeerSvmName:                 in.PeerSvmName,
		PeerSvmAlias:                in.PeerSvmAlias,
		PeerClusterName:             in.PeerClusterName,
		State:                       state,
		ResourceARN:                 b.protectionARN("storage-virtual-machine-peer", id),
		UUID:                        newProtectionUUID(),
		Applications:                slices.Clone(in.Applications),
	}

	b.storageVirtualMachinePeers.Put(p)
	b.registerProtectionTags(p.ResourceARN, in.Tags)
	b.recordTokenLocked("CreateStorageVirtualMachinePeer", in.ClientRequestToken, fp, id)

	return p.toPublic(b.tags[p.ResourceARN]), nil
}

type updateStorageVirtualMachinePeerInput struct {
	PeerSvmAlias                *string  `json:"PeerSvmAlias,omitempty"`
	StorageVirtualMachinePeerID string   `json:"StorageVirtualMachinePeerId"`
	ClientRequestToken          string   `json:"ClientRequestToken,omitempty"`
	State                       string   `json:"State,omitempty"`
	Applications                []string `json:"Applications,omitempty"`
}

func nextSvmPeerState(current, target string) (string, error) {
	switch target {
	case svmPeerStatePeered:
		if current != svmPeerStateRejected {
			return target, nil
		}
	case svmPeerStateRejected:
		if current == svmPeerStatePending || current == svmPeerStateInitiated {
			return target, nil
		}
	case svmPeerStateSuspended:
		if current == svmPeerStatePeered {
			return target, nil
		}
	}

	return "", fmt.Errorf("%w: can't change an SVM peer from %s to %s", ErrValidation, current, target)
}

// UpdateStorageVirtualMachinePeer replaces the applications and alias or moves the peer between states.
func (b *InMemoryBackend) UpdateStorageVirtualMachinePeer(
	in *updateStorageVirtualMachinePeerInput,
) (*StorageVirtualMachinePeer, error) {
	if in.StorageVirtualMachinePeerID == "" {
		return nil, fmt.Errorf("%w: StorageVirtualMachinePeerId is required", ErrValidation)
	}

	if in.State != "" {
		if err := requireOneOf(
			"State",
			in.State,
			svmPeerStatePeered,
			svmPeerStateRejected,
			svmPeerStateSuspended,
		); err != nil {
			return nil, err
		}
	}

	if len(in.Applications) > 0 {
		if err := validateSvmPeerApplications(in.Applications); err != nil {
			return nil, err
		}
	}

	b.mu.Lock("UpdateStorageVirtualMachinePeer")
	defer b.mu.Unlock()

	p, ok := b.storageVirtualMachinePeers.Get(in.StorageVirtualMachinePeerID)
	if !ok {
		return nil, ErrStorageVirtualMachinePeerNotFound
	}

	if in.State != "" {
		next, err := nextSvmPeerState(p.State, in.State)
		if err != nil {
			return nil, err
		}

		p.State = next
	}

	if len(in.Applications) > 0 {
		p.Applications = slices.Clone(in.Applications)
	}

	if in.PeerSvmAlias != nil {
		p.PeerSvmAlias = *in.PeerSvmAlias
	}

	return p.toPublic(b.tags[p.ResourceARN]), nil
}

// DeleteStorageVirtualMachinePeer removes an SVM peer relationship.
func (b *InMemoryBackend) DeleteStorageVirtualMachinePeer(id string) error {
	if id == "" {
		return fmt.Errorf("%w: StorageVirtualMachinePeerId is required", ErrValidation)
	}

	b.mu.Lock("DeleteStorageVirtualMachinePeer")
	defer b.mu.Unlock()

	p, ok := b.storageVirtualMachinePeers.Get(id)
	if !ok {
		return ErrStorageVirtualMachinePeerNotFound
	}

	b.storageVirtualMachinePeers.Delete(id)
	delete(b.tags, p.ResourceARN)

	return nil
}

// DescribeStorageVirtualMachinePeers lists SVM peers.
func (b *InMemoryBackend) DescribeStorageVirtualMachinePeers(
	ids []string, filters []wireFilter, maxResults int32, nextToken string,
) ([]*StorageVirtualMachinePeer, string, error) {
	return describeScoped(b, "DescribeStorageVirtualMachinePeers", describeQuery{
		ids: ids, filters: filters, maxResults: maxResults, nextToken: nextToken,
	}, b.storageVirtualMachinePeers, ErrStorageVirtualMachinePeerNotFound,
		func(v *storedStorageVirtualMachinePeer) *StorageVirtualMachinePeer {
			return v.toPublic(b.tags[v.ResourceARN])
		})
}

func (p *storedStorageVirtualMachinePeer) recordID() string { return p.StorageVirtualMachinePeerID }

func (p *storedStorageVirtualMachinePeer) scopeIDs() (string, string) {
	return p.FileSystemID, p.StorageVirtualMachineID
}
