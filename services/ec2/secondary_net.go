package ec2

import (
	"errors"
	"fmt"
	"sort"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
)

// secondary_net.go: secondary interfaces, Outpost LAGs, and service link virtual
// interfaces have no Create API in EC2 -- they're physical/attached, Describe-only
// resources, so (like local_gateway.go's LocalGatewayVirtualInterface) they're
// exposed via Seed* methods for tests and start out empty.

var (
	// ErrSecondaryNetworkNotFound is returned when a secondary network ID does not exist.
	ErrSecondaryNetworkNotFound = errors.New("InvalidSecondaryNetworkID.NotFound")

	// ErrSecondarySubnetNotFound is returned when a secondary subnet ID does not exist.
	ErrSecondarySubnetNotFound = errors.New("InvalidSecondarySubnetID.NotFound")

	// ErrSecondaryNetworkHasSubnets is returned when DeleteSecondaryNetwork is
	// called on a secondary network that still has secondary subnets.
	ErrSecondaryNetworkHasSubnets = errors.New("DependencyViolation")
)

const (
	secondaryNetworkTypeRdma        = "rdma"
	secondaryNetworkTypeVirtualEdge = "virtual-edge"
	secondaryVlanModeAccess         = "access"
	secondaryDefaultNativeVlan      = 1
	secondaryMinVlan                = 1
	secondaryMaxVlan                = 4094

	secondaryStateCreateComplete = "create-complete"
	secondaryStateDeleteComplete = "delete-complete"

	secondaryCidrStateAssociated = "associated"
)

// SecondaryNetworkCidrAssoc represents an IPv4 CIDR block association on a
// SecondaryNetwork.
type SecondaryNetworkCidrAssoc struct {
	AssociationID string `json:"associationId,omitempty"`
	CidrBlock     string `json:"cidrBlock,omitempty"`
	State         string `json:"state,omitempty"`
}

// SecondaryNetwork represents an EC2 secondary network (e.g. an RDMA network
// used by EFA-capable instance types).
type SecondaryNetwork struct {
	SecondaryNetworkID        string                      `json:"secondaryNetworkId,omitempty"`
	SecondaryNetworkArn       string                      `json:"secondaryNetworkArn,omitempty"`
	OwnerID                   string                      `json:"ownerId,omitempty"`
	Type                      string                      `json:"type,omitempty"`
	State                     string                      `json:"state,omitempty"`
	AvailabilityZone          string                      `json:"availabilityZone,omitempty"`
	AvailabilityZoneID        string                      `json:"availabilityZoneId,omitempty"`
	VlanMode                  string                      `json:"vlanMode,omitempty"`
	ClientToken               string                      `json:"clientToken,omitempty"`
	Ipv4CidrBlockAssociations []SecondaryNetworkCidrAssoc `json:"ipv4CidrBlockAssociations,omitempty"`
	DefaultNativeVlan         int32                       `json:"defaultNativeVlan,omitempty"`
}

// SecondarySubnetCidrAssoc represents an IPv4 CIDR block association on a
// SecondarySubnet.
type SecondarySubnetCidrAssoc struct {
	AssociationID string `json:"associationId,omitempty"`
	CidrBlock     string `json:"cidrBlock,omitempty"`
	State         string `json:"state,omitempty"`
}

// SecondarySubnet represents an EC2 secondary subnet within a SecondaryNetwork.
type SecondarySubnet struct {
	SecondarySubnetID         string                     `json:"secondarySubnetId,omitempty"`
	SecondarySubnetArn        string                     `json:"secondarySubnetArn,omitempty"`
	SecondaryNetworkID        string                     `json:"secondaryNetworkId,omitempty"`
	SecondaryNetworkType      string                     `json:"secondaryNetworkType,omitempty"`
	OwnerID                   string                     `json:"ownerId,omitempty"`
	AvailabilityZone          string                     `json:"availabilityZone,omitempty"`
	AvailabilityZoneID        string                     `json:"availabilityZoneId,omitempty"`
	State                     string                     `json:"state,omitempty"`
	ClientToken               string                     `json:"clientToken,omitempty"`
	Ipv4CidrBlockAssociations []SecondarySubnetCidrAssoc `json:"ipv4CidrBlockAssociations,omitempty"`
	Ipv6CidrBlockAssociations []SecondarySubnetIpv6Assoc `json:"ipv6CidrBlockAssociations,omitempty"`
}

// SecondarySubnetIpv6Assoc represents an IPv6 CIDR block association on a SecondarySubnet.
type SecondarySubnetIpv6Assoc struct {
	AssociationID string `json:"associationId,omitempty"`
	CidrBlock     string `json:"cidrBlock,omitempty"`
	State         string `json:"state,omitempty"`
}

// SecondaryInterface represents an EC2 secondary network interface attached to
// an RDMA-capable instance. Secondary interfaces have no Create API in EC2 --
// they are exposed for Describe only and populated via SeedSecondaryInterface.
type SecondaryInterface struct {
	OwnerID                string   `json:"ownerId,omitempty"`
	AvailabilityZoneID     string   `json:"availabilityZoneId,omitempty"`
	SecondaryNetworkID     string   `json:"secondaryNetworkId,omitempty"`
	SecondaryNetworkType   string   `json:"secondaryNetworkType,omitempty"`
	SecondarySubnetID      string   `json:"secondarySubnetId,omitempty"`
	SecondaryInterfaceID   string   `json:"secondaryInterfaceId,omitempty"`
	AvailabilityZone       string   `json:"availabilityZone,omitempty"`
	SecondaryInterfaceType string   `json:"secondaryInterfaceType,omitempty"`
	MacAddress             string   `json:"macAddress,omitempty"`
	Status                 string   `json:"status,omitempty"`
	SecondaryInterfaceArn  string   `json:"secondaryInterfaceArn,omitempty"`
	InstanceID             string   `json:"instanceId,omitempty"`
	InstanceOwnerID        string   `json:"instanceOwnerId,omitempty"`
	AttachmentID           string   `json:"attachmentId,omitempty"`
	PrivateIpv4Addresses   []string `json:"privateIpv4Addresses,omitempty"`
	SourceDestCheck        bool     `json:"sourceDestCheck,omitempty"`
}

// ServiceLinkVirtualInterface represents an Outpost service link virtual
// interface. Like LocalGatewayVirtualInterface, these are Outpost-provisioned
// hardware resources with no Create API in EC2; SeedServiceLinkVirtualInterface
// injects them for tests.
type ServiceLinkVirtualInterface struct {
	ServiceLinkVirtualInterfaceID  string `json:"serviceLinkVirtualInterfaceId,omitempty"`
	ServiceLinkVirtualInterfaceArn string `json:"serviceLinkVirtualInterfaceArn,omitempty"`
	OutpostID                      string `json:"outpostId,omitempty"`
	OutpostArn                     string `json:"outpostArn,omitempty"`
	OutpostLagID                   string `json:"outpostLagId,omitempty"`
	OwnerID                        string `json:"ownerId,omitempty"`
	LocalAddress                   string `json:"localAddress,omitempty"`
	PeerAddress                    string `json:"peerAddress,omitempty"`
	ConfigurationState             string `json:"configurationState,omitempty"`
	PeerBgpAsn                     int64  `json:"peerBgpAsn,omitempty"`
	Vlan                           int32  `json:"vlan,omitempty"`
}

// OutpostLag represents an Outpost link aggregation group (LAG). Like
// LocalGatewayVirtualInterface, this is an Outpost-provisioned hardware
// resource with no Create API in EC2; SeedOutpostLag injects it for tests.
type OutpostLag struct {
	OutpostLagID                    string   `json:"outpostLagId,omitempty"`
	OutpostArn                      string   `json:"outpostArn,omitempty"`
	OwnerID                         string   `json:"ownerId,omitempty"`
	State                           string   `json:"state,omitempty"`
	LocalGatewayVirtualInterfaceIDs []string `json:"localGatewayVirtualInterfaceIds,omitempty"`
	ServiceLinkVirtualInterfaceIDs  []string `json:"serviceLinkVirtualInterfaceIds,omitempty"`
}

// resetSecondaryNetworkMapsLocked re-initialises all maps owned by this file.
// Must be called with b.mu held.
func (b *InMemoryBackend) resetSecondaryNetworkMapsLocked() {
}

// ---- Secondary Networks ----

// SecondaryNetworkSpec is the full CreateSecondaryNetwork request.
type SecondaryNetworkSpec struct {
	Tags               map[string]string
	Ipv4CidrBlock      string
	NetworkType        string
	AvailabilityZone   string
	AvailabilityZoneID string
	VlanMode           string
	ClientToken        string
	DefaultNativeVlan  int32
}

// CreateSecondaryNetwork creates an rdma or virtual-edge secondary network from
// an IPv4 CIDR block and network type.
func (b *InMemoryBackend) CreateSecondaryNetwork(
	ipv4CidrBlock, networkType string, tags map[string]string,
) (*SecondaryNetwork, error) {
	return b.CreateSecondaryNetworkFromSpec(SecondaryNetworkSpec{
		Ipv4CidrBlock: ipv4CidrBlock, NetworkType: networkType, Tags: tags,
	})
}

func (s *SecondaryNetworkSpec) validate() error {
	switch s.NetworkType {
	case "", secondaryNetworkTypeRdma:
		s.NetworkType = secondaryNetworkTypeRdma

		if s.Ipv4CidrBlock == "" {
			return fmt.Errorf("%w: Ipv4CidrBlock is required", ErrInvalidParameter)
		}

		if s.VlanMode != "" || s.DefaultNativeVlan != 0 || s.AvailabilityZone != "" || s.AvailabilityZoneID != "" {
			return fmt.Errorf(
				"%w: VlanMode, DefaultNativeVlan and the Availability Zone are supported only for virtual-edge",
				ErrInvalidParameter,
			)
		}
	case secondaryNetworkTypeVirtualEdge:
		return s.validateVirtualEdge()
	default:
		return fmt.Errorf("%w: NetworkType %q is not valid", ErrInvalidParameter, s.NetworkType)
	}

	return nil
}

func (s *SecondaryNetworkSpec) validateVirtualEdge() error {
	if s.Ipv4CidrBlock != "" {
		return fmt.Errorf("%w: Ipv4CidrBlock is not supported for virtual-edge", ErrInvalidParameter)
	}

	if s.VlanMode != secondaryVlanModeAccess {
		return fmt.Errorf("%w: VlanMode is required for virtual-edge", ErrInvalidParameter)
	}

	if (s.AvailabilityZone == "") == (s.AvailabilityZoneID == "") {
		return fmt.Errorf(
			"%w: specify either AvailabilityZone or AvailabilityZoneId, but not both", ErrInvalidParameter,
		)
	}

	if s.DefaultNativeVlan == 0 {
		s.DefaultNativeVlan = secondaryDefaultNativeVlan
	}

	if s.DefaultNativeVlan < secondaryMinVlan || s.DefaultNativeVlan > secondaryMaxVlan {
		return fmt.Errorf("%w: DefaultNativeVlan must be from 1 to 4094", ErrInvalidParameter)
	}

	return nil
}

// CreateSecondaryNetworkFromSpec creates a secondary network, replaying an
// earlier network created with the same ClientToken.
func (b *InMemoryBackend) CreateSecondaryNetworkFromSpec(spec SecondaryNetworkSpec) (*SecondaryNetwork, error) {
	if err := spec.validate(); err != nil {
		return nil, err
	}

	b.mu.Lock("CreateSecondaryNetwork")
	defer b.mu.Unlock()

	if spec.ClientToken != "" {
		for _, n := range b.secondaryNetworks.All() {
			if n.ClientToken == spec.ClientToken {
				cp := *n

				return &cp, nil
			}
		}
	}

	id := newSecondaryNetworkID()
	net := &SecondaryNetwork{
		SecondaryNetworkID:  id,
		SecondaryNetworkArn: arn.Build("ec2", b.Region, b.AccountID, fmt.Sprintf("secondary-network/%s", id)),
		OwnerID:             b.AccountID,
		Type:                spec.NetworkType,
		State:               secondaryStateCreateComplete,
		VlanMode:            spec.VlanMode,
		DefaultNativeVlan:   spec.DefaultNativeVlan,
		ClientToken:         spec.ClientToken,
	}

	if spec.Ipv4CidrBlock != "" {
		net.Ipv4CidrBlockAssociations = []SecondaryNetworkCidrAssoc{{
			AssociationID: awsid.New("secnet-cidr-"),
			CidrBlock:     spec.Ipv4CidrBlock,
			State:         secondaryCidrStateAssociated,
		}}
	}

	if spec.NetworkType == secondaryNetworkTypeVirtualEdge {
		zone, err := b.resolveRegionalZoneLocked(spec.AvailabilityZone, spec.AvailabilityZoneID)
		if err != nil {
			return nil, err
		}

		net.AvailabilityZone = zone
		net.AvailabilityZoneID = availabilityZoneID(zone)
	}

	b.secondaryNetworks.Put(net)
	b.setTagsLocked(id, spec.Tags)

	cp := *net

	return &cp, nil
}

// DeleteSecondaryNetwork deletes a secondary network. Fails with
// ErrSecondaryNetworkHasSubnets if any secondary subnets still reference it.
func (b *InMemoryBackend) DeleteSecondaryNetwork(id string) (*SecondaryNetwork, error) {
	if id == "" {
		return nil, fmt.Errorf("%w: SecondaryNetworkId is required", ErrInvalidParameter)
	}

	b.mu.Lock("DeleteSecondaryNetwork")
	defer b.mu.Unlock()

	net, ok := b.secondaryNetworks.Get(id)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrSecondaryNetworkNotFound, id)
	}

	for _, s := range b.secondarySubnets.All() {
		if s.SecondaryNetworkID == id {
			return nil, fmt.Errorf(
				"%w: secondary network %s still has secondary subnets", ErrSecondaryNetworkHasSubnets, id,
			)
		}
	}

	if b.secondaryNetworkInUseLocked(id) {
		return nil, fmt.Errorf("%w: secondary network %s is in use", ErrDependencyViolation, id)
	}

	b.secondaryNetworks.Delete(id)
	delete(b.tags, id)

	cp := *net
	cp.State = secondaryStateDeleteComplete

	return &cp, nil
}

// DescribeSecondaryNetworks returns secondary networks, optionally filtered by ID.
func (b *InMemoryBackend) DescribeSecondaryNetworks(ids []string) []*SecondaryNetwork {
	b.mu.RLock("DescribeSecondaryNetworks")
	defer b.mu.RUnlock()

	idSet := make(map[string]bool, len(ids))
	for _, id := range ids {
		idSet[id] = true
	}

	out := make([]*SecondaryNetwork, 0, b.secondaryNetworks.Len())

	for _, n := range b.secondaryNetworks.All() {
		if len(idSet) > 0 && !idSet[n.SecondaryNetworkID] {
			continue
		}

		cp := *n
		out = append(out, &cp)
	}

	sort.Slice(out, func(i, j int) bool { return out[i].SecondaryNetworkID < out[j].SecondaryNetworkID })

	return out
}

// ---- Secondary Subnets ----

// SecondarySubnetSpec is the full CreateSecondarySubnet request.
type SecondarySubnetSpec struct {
	Tags               map[string]string
	Ipv4CidrBlock      string
	Ipv6CidrBlock      string
	SecondaryNetworkID string
	AvailabilityZone   string
	AvailabilityZoneID string
	ClientToken        string
}

// CreateSecondarySubnet creates a secondary subnet within a secondary network.
func (b *InMemoryBackend) CreateSecondarySubnet(
	ipv4CidrBlock, secondaryNetworkID, availabilityZone, availabilityZoneID string, tags map[string]string,
) (*SecondarySubnet, error) {
	return b.CreateSecondarySubnetFromSpec(SecondarySubnetSpec{
		Ipv4CidrBlock: ipv4CidrBlock, SecondaryNetworkID: secondaryNetworkID,
		AvailabilityZone: availabilityZone, AvailabilityZoneID: availabilityZoneID, Tags: tags,
	})
}

// CreateSecondarySubnetFromSpec creates a secondary subnet, replaying an
// earlier subnet created with the same ClientToken.
func (b *InMemoryBackend) CreateSecondarySubnetFromSpec(spec SecondarySubnetSpec) (*SecondarySubnet, error) {
	if spec.SecondaryNetworkID == "" {
		return nil, fmt.Errorf("%w: SecondaryNetworkId is required", ErrInvalidParameter)
	}

	b.mu.Lock("CreateSecondarySubnet")
	defer b.mu.Unlock()

	net, ok := b.secondaryNetworks.Get(spec.SecondaryNetworkID)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrSecondaryNetworkNotFound, spec.SecondaryNetworkID)
	}

	if spec.ClientToken != "" {
		for _, s := range b.secondarySubnets.All() {
			if s.ClientToken == spec.ClientToken {
				cp := *s

				return &cp, nil
			}
		}
	}

	if err := validateSecondarySubnetCidrs(net.Type, spec); err != nil {
		return nil, err
	}

	zone, zoneID, err := b.secondarySubnetZoneLocked(net, spec)
	if err != nil {
		return nil, err
	}

	id := newSecondarySubnetID()
	sub := &SecondarySubnet{
		SecondarySubnetID:    id,
		SecondarySubnetArn:   arn.Build("ec2", b.Region, b.AccountID, fmt.Sprintf("secondary-subnet/%s", id)),
		SecondaryNetworkID:   spec.SecondaryNetworkID,
		SecondaryNetworkType: net.Type,
		OwnerID:              b.AccountID,
		AvailabilityZone:     zone,
		AvailabilityZoneID:   zoneID,
		State:                secondaryStateCreateComplete,
		ClientToken:          spec.ClientToken,
	}

	if spec.Ipv4CidrBlock != "" {
		sub.Ipv4CidrBlockAssociations = []SecondarySubnetCidrAssoc{{
			AssociationID: awsid.New("secsubnet-cidr-"),
			CidrBlock:     spec.Ipv4CidrBlock,
			State:         secondaryCidrStateAssociated,
		}}
	}

	if spec.Ipv6CidrBlock != "" {
		sub.Ipv6CidrBlockAssociations = []SecondarySubnetIpv6Assoc{{
			AssociationID: awsid.New("secsubnet-cidr-"),
			CidrBlock:     spec.Ipv6CidrBlock,
			State:         secondaryCidrStateAssociated,
		}}
	}

	b.secondarySubnets.Put(sub)
	b.setTagsLocked(id, spec.Tags)

	cp := *sub

	return &cp, nil
}

func validateSecondarySubnetCidrs(networkType string, spec SecondarySubnetSpec) error {
	if spec.Ipv4CidrBlock == "" && spec.Ipv6CidrBlock == "" {
		return fmt.Errorf("%w: Ipv4CidrBlock is required", ErrInvalidParameter)
	}

	if spec.Ipv6CidrBlock != "" && networkType != secondaryNetworkTypeVirtualEdge {
		return fmt.Errorf("%w: Ipv6CidrBlock is supported only for virtual-edge", ErrInvalidParameter)
	}

	return nil
}

func (b *InMemoryBackend) secondarySubnetZoneLocked(
	net *SecondaryNetwork, spec SecondarySubnetSpec,
) (string, string, error) {
	if net.Type == secondaryNetworkTypeVirtualEdge {
		zone, err := b.resolveRegionalZoneLocked(spec.AvailabilityZone, spec.AvailabilityZoneID)
		if err != nil || zone != net.AvailabilityZone {
			return "", "", fmt.Errorf(
				"%w: the Availability Zone must be %s, the zone of the secondary network",
				ErrInvalidParameter, net.AvailabilityZone,
			)
		}

		return zone, availabilityZoneID(zone), nil
	}

	zone := spec.AvailabilityZone
	if zone == "" && spec.AvailabilityZoneID == "" {
		zone = b.Region + "a"
	}

	return zone, spec.AvailabilityZoneID, nil
}

// DeleteSecondarySubnet deletes a secondary subnet.
func (b *InMemoryBackend) DeleteSecondarySubnet(id string) (*SecondarySubnet, error) {
	if id == "" {
		return nil, fmt.Errorf("%w: SecondarySubnetId is required", ErrInvalidParameter)
	}

	b.mu.Lock("DeleteSecondarySubnet")
	defer b.mu.Unlock()

	sub, ok := b.secondarySubnets.Get(id)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrSecondarySubnetNotFound, id)
	}

	if b.secondarySubnetInUseLocked(id) {
		return nil, fmt.Errorf("%w: secondary subnet %s is in use", ErrDependencyViolation, id)
	}

	b.secondarySubnets.Delete(id)
	delete(b.tags, id)

	cp := *sub
	cp.State = secondaryStateDeleteComplete

	return &cp, nil
}

// DescribeSecondarySubnets returns secondary subnets, optionally filtered by ID.
func (b *InMemoryBackend) DescribeSecondarySubnets(ids []string) []*SecondarySubnet {
	b.mu.RLock("DescribeSecondarySubnets")
	defer b.mu.RUnlock()

	idSet := make(map[string]bool, len(ids))
	for _, id := range ids {
		idSet[id] = true
	}

	out := make([]*SecondarySubnet, 0, b.secondarySubnets.Len())

	for _, s := range b.secondarySubnets.All() {
		if len(idSet) > 0 && !idSet[s.SecondarySubnetID] {
			continue
		}

		cp := *s
		out = append(out, &cp)
	}

	sort.Slice(out, func(i, j int) bool { return out[i].SecondarySubnetID < out[j].SecondarySubnetID })

	return out
}

// ---- Secondary Interfaces (Describe-only; seeded for tests) ----

// SeedSecondaryInterface injects a secondary interface into the backend for
// testing. Secondary interfaces are created implicitly when an RDMA-capable
// instance is launched into a secondary subnet; EC2 exposes no Create API for
// them directly, so this emulator seeds them the same way it seeds
// LocalGatewayVirtualInterface. The value is deep-copied; a generated ID is
// assigned if si.SecondaryInterfaceID is empty.
func (b *InMemoryBackend) SeedSecondaryInterface(si SecondaryInterface) (*SecondaryInterface, error) {
	b.mu.Lock("SeedSecondaryInterface")
	defer b.mu.Unlock()

	if si.SecondaryInterfaceID == "" {
		si.SecondaryInterfaceID = newSecondaryInterfaceID()
	}

	if si.OwnerID == "" {
		si.OwnerID = b.AccountID
	}

	if si.InstanceID != "" {
		if si.InstanceOwnerID == "" {
			si.InstanceOwnerID = si.OwnerID
		}

		if si.AttachmentID == "" {
			si.AttachmentID = "eni-attach-" + newHexUUID(ec2IDHexLen)
		}
	}

	cp := si
	b.secondaryInterfaces.Put(&cp)

	out := cp

	return &out, nil
}

// DescribeSecondaryInterfaces returns secondary interfaces, optionally
// filtered by ID.
func (b *InMemoryBackend) DescribeSecondaryInterfaces(ids []string) []*SecondaryInterface {
	b.mu.RLock("DescribeSecondaryInterfaces")
	defer b.mu.RUnlock()

	idSet := make(map[string]bool, len(ids))
	for _, id := range ids {
		idSet[id] = true
	}

	out := make([]*SecondaryInterface, 0, b.secondaryInterfaces.Len())

	for _, si := range b.secondaryInterfaces.All() {
		if len(idSet) > 0 && !idSet[si.SecondaryInterfaceID] {
			continue
		}

		cp := *si
		out = append(out, &cp)
	}

	sort.Slice(out, func(i, j int) bool { return out[i].SecondaryInterfaceID < out[j].SecondaryInterfaceID })

	return out
}

// ---- Outpost LAGs / Service Link Virtual Interfaces (Describe-only; seeded) ----

// SeedServiceLinkVirtualInterface injects a service link virtual interface
// into the backend for testing. Like LocalGatewayVirtualInterface, these are
// Outpost-provisioned hardware resources with no Create API in EC2. The value
// is deep-copied; a generated ID is assigned if empty.
func (b *InMemoryBackend) SeedServiceLinkVirtualInterface(
	vif ServiceLinkVirtualInterface,
) (*ServiceLinkVirtualInterface, error) {
	b.mu.Lock("SeedServiceLinkVirtualInterface")
	defer b.mu.Unlock()

	if vif.ServiceLinkVirtualInterfaceID == "" {
		vif.ServiceLinkVirtualInterfaceID = newServiceLinkVirtualInterfaceID()
	}

	if vif.OwnerID == "" {
		vif.OwnerID = b.AccountID
	}

	if vif.ConfigurationState == "" {
		vif.ConfigurationState = stateAvailable
	}

	cp := vif
	b.serviceLinkVirtualInterfaces.Put(&cp)

	out := cp

	return &out, nil
}

// DescribeServiceLinkVirtualInterfaces returns service link virtual
// interfaces, optionally filtered by ID.
func (b *InMemoryBackend) DescribeServiceLinkVirtualInterfaces(ids []string) []*ServiceLinkVirtualInterface {
	b.mu.RLock("DescribeServiceLinkVirtualInterfaces")
	defer b.mu.RUnlock()

	idSet := make(map[string]bool, len(ids))
	for _, id := range ids {
		idSet[id] = true
	}

	out := make([]*ServiceLinkVirtualInterface, 0, b.serviceLinkVirtualInterfaces.Len())

	for _, vif := range b.serviceLinkVirtualInterfaces.All() {
		if len(idSet) > 0 && !idSet[vif.ServiceLinkVirtualInterfaceID] {
			continue
		}

		cp := *vif
		out = append(out, &cp)
	}

	sort.Slice(out, func(i, j int) bool {
		return out[i].ServiceLinkVirtualInterfaceID < out[j].ServiceLinkVirtualInterfaceID
	})

	return out
}

// SeedOutpostLag injects an Outpost LAG into the backend for testing. Like
// LocalGatewayVirtualInterface, this is an Outpost-provisioned hardware
// resource with no Create API in EC2. The value is deep-copied; a generated ID
// is assigned if empty.
func (b *InMemoryBackend) SeedOutpostLag(lag OutpostLag) (*OutpostLag, error) {
	b.mu.Lock("SeedOutpostLag")
	defer b.mu.Unlock()

	if lag.OutpostLagID == "" {
		lag.OutpostLagID = newOutpostLagID()
	}

	if lag.OwnerID == "" {
		lag.OwnerID = b.AccountID
	}

	if lag.State == "" {
		lag.State = stateAvailable
	}

	cp := lag
	b.outpostLags.Put(&cp)

	out := cp

	return &out, nil
}

// DescribeOutpostLags returns Outpost LAGs, optionally filtered by ID.
func (b *InMemoryBackend) DescribeOutpostLags(ids []string) []*OutpostLag {
	b.mu.RLock("DescribeOutpostLags")
	defer b.mu.RUnlock()

	idSet := make(map[string]bool, len(ids))
	for _, id := range ids {
		idSet[id] = true
	}

	out := make([]*OutpostLag, 0, b.outpostLags.Len())

	for _, lag := range b.outpostLags.All() {
		if len(idSet) > 0 && !idSet[lag.OutpostLagID] {
			continue
		}

		cp := *lag
		out = append(out, &cp)
	}

	sort.Slice(out, func(i, j int) bool { return out[i].OutpostLagID < out[j].OutpostLagID })

	return out
}
