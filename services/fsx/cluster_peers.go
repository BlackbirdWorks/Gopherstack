package fsx

import (
	"fmt"
	"slices"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
)

const (
	allowedSvmModeAll       = "ALL"
	allowedSvmModeNone      = "NONE"
	allowedSvmModeSpecified = "SPECIFIED"

	clusterPeerAuthOK          = "ok"
	clusterPeerStatusAvailable = "available"
)

type storedClusterPeer struct {
	ReadyAt             time.Time `json:"readyAt,omitzero"`
	ClusterPeerID       string    `json:"clusterPeerId"`
	FileSystemID        string    `json:"fileSystemId"`
	AllowedSvmMode      string    `json:"allowedSvmMode"`
	PassphraseSecretARN string    `json:"passphraseSecretArn"`
	PeerClusterName     string    `json:"peerClusterName,omitempty"`
	ResourceARN         string    `json:"resourceArn"`
	UUID                string    `json:"uuid"`
	AllowedSvmIDs       []string  `json:"allowedSvmIds,omitempty"`
	PeerAddresses       []string  `json:"peerAddresses"`
}

// ClusterPeerAuthenticationStatus mirrors types.ClusterPeerAuthenticationStatus.
type ClusterPeerAuthenticationStatus struct {
	InUse string `json:"InUse,omitempty"`
	State string `json:"State,omitempty"`
}

// ClusterPeer is the wire shape of types.ClusterPeer.
type ClusterPeer struct {
	AuthenticationStatus *ClusterPeerAuthenticationStatus `json:"AuthenticationStatus,omitempty"`
	AllowedSvmMode       string                           `json:"AllowedSvmMode"`
	ClusterPeerID        string                           `json:"ClusterPeerId"`
	FileSystemID         string                           `json:"FileSystemId"`
	Lifecycle            string                           `json:"Lifecycle"`
	PassphraseSecretARN  string                           `json:"PassphraseSecretArn"`
	PeerClusterName      string                           `json:"PeerClusterName,omitempty"`
	ResourceARN          string                           `json:"ResourceARN"`
	Status               string                           `json:"Status"`
	UUID                 string                           `json:"UUID"`
	AllowedSvmIDs        []string                         `json:"AllowedSvmIds,omitempty"`
	PeerAddresses        []string                         `json:"PeerAddresses"`
	Tags                 []Tag                            `json:"Tags,omitempty"`
}

func (c *storedClusterPeer) toPublic(tags map[string]string) *ClusterPeer {
	return &ClusterPeer{
		AllowedSvmIDs:        slices.Clone(c.AllowedSvmIDs),
		AllowedSvmMode:       c.AllowedSvmMode,
		AuthenticationStatus: &ClusterPeerAuthenticationStatus{InUse: clusterPeerAuthOK, State: clusterPeerAuthOK},
		ClusterPeerID:        c.ClusterPeerID,
		FileSystemID:         c.FileSystemID,
		Lifecycle:            renderLifecycle(lifecycleCreated, c.ReadyAt),
		PassphraseSecretARN:  c.PassphraseSecretARN,
		PeerAddresses:        slices.Clone(c.PeerAddresses),
		PeerClusterName:      c.PeerClusterName,
		ResourceARN:          c.ResourceARN,
		Status:               clusterPeerStatusAvailable,
		Tags:                 tagsMapToSlice(tags),
		UUID:                 c.UUID,
	}
}

type createClusterPeerInput struct {
	AllowedSvmMode      string   `json:"AllowedSvmMode"`
	FileSystemID        string   `json:"FileSystemId"`
	PassphraseSecretARN string   `json:"PassphraseSecretArn"`
	ClientRequestToken  string   `json:"ClientRequestToken,omitempty"`
	PeerClusterName     string   `json:"PeerClusterName,omitempty"`
	AllowedSvmIDs       []string `json:"AllowedSvmIds,omitempty"`
	PeerAddresses       []string `json:"PeerAddresses"`
	Tags                []Tag    `json:"Tags,omitempty"`
}

func validateClusterPeerInput(in *createClusterPeerInput) error {
	if in.FileSystemID == "" || in.PassphraseSecretARN == "" || len(in.PeerAddresses) == 0 {
		return fmt.Errorf("%w: FileSystemId, PassphraseSecretArn and PeerAddresses are required", ErrValidation)
	}

	if err := requireOneOf("AllowedSvmMode", in.AllowedSvmMode,
		allowedSvmModeAll, allowedSvmModeNone, allowedSvmModeSpecified); err != nil {
		return err
	}

	if !arn.HasService(in.PassphraseSecretARN, "secretsmanager") {
		return fmt.Errorf("%w: PassphraseSecretArn must be a Secrets Manager secret ARN", ErrValidation)
	}

	switch {
	case in.AllowedSvmMode == allowedSvmModeSpecified && len(in.AllowedSvmIDs) == 0:
		return fmt.Errorf("%w: AllowedSvmIds is required when AllowedSvmMode is SPECIFIED", ErrValidation)
	case in.AllowedSvmMode != allowedSvmModeSpecified && len(in.AllowedSvmIDs) > 0:
		return fmt.Errorf("%w: AllowedSvmIds can be specified only when AllowedSvmMode is SPECIFIED", ErrValidation)
	}

	return validateCreateTags(in.Tags)
}

// CreateClusterPeer creates a cluster peer relationship on an ONTAP file system.
func (b *InMemoryBackend) CreateClusterPeer(in *createClusterPeerInput) (*ClusterPeer, error) {
	if err := validateClusterPeerInput(in); err != nil {
		return nil, err
	}

	b.mu.Lock("CreateClusterPeer")
	defer b.mu.Unlock()

	fp, replayID, err := b.replayTokenLocked("CreateClusterPeer", in.ClientRequestToken, in)
	if err != nil {
		return nil, err
	}

	if existing, ok := b.clusterPeers.Get(replayID); ok {
		return existing.toPublic(b.tags[existing.ResourceARN]), nil
	}

	if err = b.requireONTAPFileSystemLocked(in.FileSystemID); err != nil {
		return nil, err
	}

	for _, id := range in.AllowedSvmIDs {
		if svm, ok := b.storageVirtualMachines.Get(id); !ok || svm.FileSystemID != in.FileSystemID {
			return nil, ErrStorageVirtualMachineNotFound
		}
	}

	id := newProtectionID("clusterpeer-")
	cp := &storedClusterPeer{
		ReadyAt:             b.readyAt(),
		ClusterPeerID:       id,
		FileSystemID:        in.FileSystemID,
		AllowedSvmMode:      in.AllowedSvmMode,
		PassphraseSecretARN: in.PassphraseSecretARN,
		PeerClusterName:     in.PeerClusterName,
		ResourceARN:         b.protectionARN("cluster-peer", id),
		UUID:                newProtectionUUID(),
		AllowedSvmIDs:       slices.Clone(in.AllowedSvmIDs),
		PeerAddresses:       slices.Clone(in.PeerAddresses),
	}

	b.clusterPeers.Put(cp)
	b.registerProtectionTags(cp.ResourceARN, in.Tags)
	b.recordTokenLocked("CreateClusterPeer", in.ClientRequestToken, fp, id)

	return cp.toPublic(b.tags[cp.ResourceARN]), nil
}

type updateClusterPeerInput struct {
	ClusterPeerID      string   `json:"ClusterPeerId"`
	ClientRequestToken string   `json:"ClientRequestToken,omitempty"`
	PeerClusterName    *string  `json:"PeerClusterName,omitempty"`
	PeerAddresses      []string `json:"PeerAddresses,omitempty"`
}

// UpdateClusterPeer replaces the peer addresses and/or peer cluster name.
func (b *InMemoryBackend) UpdateClusterPeer(in *updateClusterPeerInput) (*ClusterPeer, error) {
	if in.ClusterPeerID == "" {
		return nil, fmt.Errorf("%w: ClusterPeerId is required", ErrValidation)
	}

	b.mu.Lock("UpdateClusterPeer")
	defer b.mu.Unlock()

	cp, ok := b.clusterPeers.Get(in.ClusterPeerID)
	if !ok {
		return nil, ErrClusterPeerNotFound
	}

	if in.PeerClusterName != nil {
		cp.PeerClusterName = *in.PeerClusterName
	}

	if len(in.PeerAddresses) > 0 {
		cp.PeerAddresses = slices.Clone(in.PeerAddresses)
	}

	return cp.toPublic(b.tags[cp.ResourceARN]), nil
}

// DeleteClusterPeer removes a cluster peer relationship.
func (b *InMemoryBackend) DeleteClusterPeer(id string) error {
	if id == "" {
		return fmt.Errorf("%w: ClusterPeerId is required", ErrValidation)
	}

	b.mu.Lock("DeleteClusterPeer")
	defer b.mu.Unlock()

	cp, ok := b.clusterPeers.Get(id)
	if !ok {
		return ErrClusterPeerNotFound
	}

	b.clusterPeers.Delete(id)
	delete(b.tags, cp.ResourceARN)

	return nil
}

// DescribeClusterPeers lists cluster peers filtered by ID or file-system-id.
func (b *InMemoryBackend) DescribeClusterPeers(
	ids []string, filters []wireFilter, maxResults int32, nextToken string,
) ([]*ClusterPeer, string, error) {
	if err := validateFilterNames(filters, filtersByFileSystem()); err != nil {
		return nil, "", err
	}

	b.mu.RLock("DescribeClusterPeers")
	defer b.mu.RUnlock()

	return describeResources(describeSpec[storedClusterPeer]{
		table:      b.clusterPeers,
		key:        func(v *storedClusterPeer) string { return v.ClusterPeerID },
		field:      func(v *storedClusterPeer, _ string) (string, bool) { return v.FileSystemID, true },
		notFound:   ErrClusterPeerNotFound,
		ids:        ids,
		filters:    filters,
		maxResults: maxResults,
		nextToken:  nextToken,
	}, func(v *storedClusterPeer) *ClusterPeer { return v.toPublic(b.tags[v.ResourceARN]) })
}
