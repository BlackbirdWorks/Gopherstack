package ec2

import (
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"sort"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
)

var (
	// ErrVirtualEdgeNetworkGatewayNotFound is returned when a virtual edge network gateway does not exist.
	ErrVirtualEdgeNetworkGatewayNotFound = errors.New("InvalidVirtualEdgeNetworkGatewayID.NotFound")

	// ErrVirtualEdgeAllowedAdvertisementNotFound is returned when an allowed advertisement does not exist.
	ErrVirtualEdgeAllowedAdvertisementNotFound = errors.New(
		"InvalidVirtualEdgeNetworkGatewayAllowedAdvertisement.NotFound",
	)

	// ErrVirtualEdgeAllowedAdvertisementExists is returned for an overlapping allowed advertisement.
	ErrVirtualEdgeAllowedAdvertisementExists = errors.New(
		"VirtualEdgeNetworkGatewayAllowedAdvertisementAlreadyExists",
	)

	// ErrVirtualEdgeRouteTableNotFound is returned when a gateway route table does not exist.
	ErrVirtualEdgeRouteTableNotFound = errors.New("InvalidVirtualEdgeNetworkGatewayRouteTableID.NotFound")

	// ErrVirtualEdgeRouteTableAssociationNotFound is returned when a route table association does not exist.
	ErrVirtualEdgeRouteTableAssociationNotFound = errors.New(
		"InvalidVirtualEdgeNetworkGatewayRouteTableAssociationID.NotFound",
	)

	// ErrVirtualEdgeRouteNotFound is returned when a gateway route does not exist.
	ErrVirtualEdgeRouteNotFound = errors.New("InvalidVirtualEdgeNetworkGatewayRoute.NotFound")

	// ErrVirtualEdgeRouteExists is returned when a gateway route already exists.
	ErrVirtualEdgeRouteExists = errors.New("RouteAlreadyExists")

	// ErrVirtualEdgeRouteServerPeerNotFound is returned when a route server peer does not exist.
	ErrVirtualEdgeRouteServerPeerNotFound = errors.New("InvalidVirtualEdgeNetworkRouteServerPeerID.NotFound")
)

const (
	vengAddressIPv4 = "ipv4"
	vengAddressIPv6 = "ipv6"

	vengTargetBlackhole = "blackhole"
	vengTargetInternet  = "internet"
	vengTargetSubnet    = "subnet"

	vengScopeInternet = "internet"
	vengScopeGlobal   = "aws-global-network"
	vengScopeLocal    = "local"

	vengOriginStatic = "create-virtual-edge-network-gateway-route"

	vengMtuInternet = 1500
	vengMtuDefault  = 8500

	vengDefaultRoutePreference = 1
	vengMaxRoutePreference     = 255
	vengDefaultWeight          = 1
	vengMinMaxPrefixLenV4      = 12
	vengMaxMaxPrefixLenV4      = 28
	vengMinMaxPrefixLenV6      = 44
	vengMaxMaxPrefixLenV6      = 64
	vengAdvMaxLenV4            = 24
	vengAdvMaxLenV6            = 48
	vengScopeMaxLenV4Global    = 28
	vengScopeMaxLenV6Global    = 64
	vengScopeMaxLenV4Internet  = 24
	vengScopeMaxLenV6Internet  = 48
	vengEndpoint1              = "endpoint-1"
	vengEndpoint2              = "endpoint-2"
	vengLivenessKeepalive      = "bgp-keepalive"
	vengLivenessBFD            = "bfd"
	vengBfdDefaultDuration     = 100
	vengBfdMinDuration         = 100
	vengBfdMaxDuration         = 30000
	vengBfdDefaultMultiplier   = 3
	vengBfdMinMultiplier       = 3
	vengBfdMaxMultiplier       = 10
	vengAsnPrivateMin2         = 64512
	vengAsnPrivateMax2         = 65534
	vengAsnPrivateMin4         = 4200000000
	vengAsnPrivateMax4         = 4294967294
)

// VirtualEdgeNetworkGateway routes traffic for a virtual-edge secondary network.
type VirtualEdgeNetworkGateway struct {
	ID                 string `json:"id,omitempty"`
	Arn                string `json:"arn,omitempty"`
	SecondaryNetworkID string `json:"secondaryNetworkId,omitempty"`
	OwnerID            string `json:"ownerId,omitempty"`
	State              string `json:"state,omitempty"`
	AvailabilityZone   string `json:"availabilityZone,omitempty"`
	AvailabilityZoneID string `json:"availabilityZoneId,omitempty"`
	ClientToken        string `json:"clientToken,omitempty"`
}

// VirtualEdgeAllowedAdvertisement is a CIDR block a gateway may advertise.
type VirtualEdgeAllowedAdvertisement struct {
	Key           string   `json:"key,omitempty"`
	GatewayID     string   `json:"gatewayId,omitempty"`
	IpamPoolID    string   `json:"ipamPoolId,omitempty"`
	Ipv4CidrBlock string   `json:"ipv4CidrBlock,omitempty"`
	Ipv6CidrBlock string   `json:"ipv6CidrBlock,omitempty"`
	OwnerID       string   `json:"ownerId,omitempty"`
	State         string   `json:"state,omitempty"`
	Types         []string `json:"types,omitempty"`
}

// VirtualEdgeRouteTable is a route table of a virtual edge network gateway.
type VirtualEdgeRouteTable struct {
	ID                 string `json:"id,omitempty"`
	Arn                string `json:"arn,omitempty"`
	GatewayID          string `json:"gatewayId,omitempty"`
	AddressType        string `json:"addressType,omitempty"`
	OwnerID            string `json:"ownerId,omitempty"`
	State              string `json:"state,omitempty"`
	AvailabilityZone   string `json:"availabilityZone,omitempty"`
	AvailabilityZoneID string `json:"availabilityZoneId,omitempty"`
	ClientToken        string `json:"clientToken,omitempty"`
}

// VirtualEdgeRouteTableAssociation binds a gateway route table to a secondary subnet.
type VirtualEdgeRouteTableAssociation struct {
	ID                      string `json:"id,omitempty"`
	Arn                     string `json:"arn,omitempty"`
	RouteTableID            string `json:"routeTableId,omitempty"`
	SecondarySubnetID       string `json:"secondarySubnetId,omitempty"`
	OwnerID                 string `json:"ownerId,omitempty"`
	State                   string `json:"state,omitempty"`
	AvailabilityZone        string `json:"availabilityZone,omitempty"`
	AvailabilityZoneID      string `json:"availabilityZoneId,omitempty"`
	ClientToken             string `json:"clientToken,omitempty"`
	MaxPrefixLength         int32  `json:"maxPrefixLength,omitempty"`
	RoutePropagationEnabled bool   `json:"routePropagationEnabled"`
}

// VirtualEdgeRouteTarget is one target of a gateway route.
type VirtualEdgeRouteTarget struct {
	Ipv4Address          string `json:"ipv4Address,omitempty"`
	Ipv6Address          string `json:"ipv6Address,omitempty"`
	SecondaryInterfaceID string `json:"secondaryInterfaceId,omitempty"`
	SecondarySubnetID    string `json:"secondarySubnetId,omitempty"`
	Weight               int32  `json:"weight"`
}

// VirtualEdgeRoute is a static route of a gateway route table.
type VirtualEdgeRoute struct {
	Key                      string                   `json:"key,omitempty"`
	RouteTableID             string                   `json:"routeTableId,omitempty"`
	Ipv4DestinationCidrBlock string                   `json:"ipv4DestinationCidrBlock,omitempty"`
	Ipv6DestinationCidrBlock string                   `json:"ipv6DestinationCidrBlock,omitempty"`
	TargetType               string                   `json:"targetType,omitempty"`
	OwnerID                  string                   `json:"ownerId,omitempty"`
	ReachabilityScopes       []string                 `json:"reachabilityScopes,omitempty"`
	Targets                  []VirtualEdgeRouteTarget `json:"targets,omitempty"`
	RoutePreference          int32                    `json:"routePreference"`
	Mtu                      int32                    `json:"mtu,omitempty"`
}

// VirtualEdgeRouteServerPeer authorizes a BGP session from a subnet to a route server endpoint.
type VirtualEdgeRouteServerPeer struct {
	ID                    string `json:"id,omitempty"`
	Arn                   string `json:"arn,omitempty"`
	SecondarySubnetID     string `json:"secondarySubnetId,omitempty"`
	RouteServerEndpoint   string `json:"routeServerEndpoint,omitempty"`
	Ipv4PeerAddressRange  string `json:"ipv4PeerAddressRange,omitempty"`
	Ipv6PeerAddressRange  string `json:"ipv6PeerAddressRange,omitempty"`
	PeerLivenessDetection string `json:"peerLivenessDetection,omitempty"`
	OwnerID               string `json:"ownerId,omitempty"`
	State                 string `json:"state,omitempty"`
	AvailabilityZone      string `json:"availabilityZone,omitempty"`
	AvailabilityZoneID    string `json:"availabilityZoneId,omitempty"`
	ClientToken           string `json:"clientToken,omitempty"`
	AmazonSideAsn         int64  `json:"amazonSideAsn"`
	PeerAsn               int64  `json:"peerAsn"`
	BfdDuration           int32  `json:"bfdDuration,omitempty"`
	BfdMultiplier         int32  `json:"bfdMultiplier,omitempty"`
}

// VirtualEdgeRouteEntry is a RIB or FIB row.
type VirtualEdgeRouteEntry struct {
	AnnouncementTarget string
	FilteredReason     string
	Origin             string
	VirtualEdgeRoute
	Filtered bool
}

func vengRouteKey(tableID, cidr string) string { return tableID + "|" + cidr }

func parseCanonicalPrefix(name, raw string, v6 bool) (netip.Prefix, error) {
	p, err := netip.ParsePrefix(raw)
	if err != nil || p.Masked() != p || p.Addr().Is6() != v6 {
		family := "IPv4"
		if v6 {
			family = "IPv6"
		}

		return p, fmt.Errorf("%w: %s %q is not a valid %s CIDR block", ErrInvalidParameter, name, raw, family)
	}

	return p, nil
}

func (b *InMemoryBackend) vengLocked(id string) (*VirtualEdgeNetworkGateway, error) {
	if err := requireParam("VirtualEdgeNetworkGatewayId", id); err != nil {
		return nil, err
	}

	g, ok := b.virtualEdgeGateways.Get(id)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrVirtualEdgeNetworkGatewayNotFound, id)
	}

	return g, nil
}

func (b *InMemoryBackend) vengRouteTableLocked(id string) (*VirtualEdgeRouteTable, error) {
	if err := requireParam("VirtualEdgeNetworkGatewayRouteTableId", id); err != nil {
		return nil, err
	}

	rt, ok := b.virtualEdgeRouteTables.Get(id)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrVirtualEdgeRouteTableNotFound, id)
	}

	return rt, nil
}

// CreateVirtualEdgeNetworkGateway creates a gateway in a virtual-edge secondary network.
func (b *InMemoryBackend) CreateVirtualEdgeNetworkGateway(
	networkID, clientToken string, tags map[string]string,
) (*VirtualEdgeNetworkGateway, error) {
	b.mu.Lock("CreateVirtualEdgeNetworkGateway")
	defer b.mu.Unlock()

	net, err := b.requireVirtualEdgeNetworkLocked(networkID)
	if err != nil {
		return nil, err
	}

	if clientToken != "" {
		for _, g := range b.virtualEdgeGateways.All() {
			if g.ClientToken == clientToken {
				cp := *g

				return &cp, nil
			}
		}
	}

	id := awsid.New("veng-")
	g := &VirtualEdgeNetworkGateway{
		ID:                 id,
		Arn:                arn.Build("ec2", b.Region, b.AccountID, "virtual-edge-network-gateway/"+id),
		SecondaryNetworkID: networkID,
		OwnerID:            b.AccountID,
		State:              secondaryStateCreateComplete,
		AvailabilityZone:   net.AvailabilityZone,
		AvailabilityZoneID: net.AvailabilityZoneID,
		ClientToken:        clientToken,
	}
	b.virtualEdgeGateways.Put(g)
	b.setTagsLocked(id, tags)

	cp := *g

	return &cp, nil
}

// DeleteVirtualEdgeNetworkGateway deletes a gateway with no route tables or allowed advertisements.
func (b *InMemoryBackend) DeleteVirtualEdgeNetworkGateway(id string) (*VirtualEdgeNetworkGateway, error) {
	b.mu.Lock("DeleteVirtualEdgeNetworkGateway")
	defer b.mu.Unlock()

	g, err := b.vengLocked(id)
	if err != nil {
		return nil, err
	}

	for _, rt := range b.virtualEdgeRouteTables.All() {
		if rt.GatewayID == id {
			return nil, fmt.Errorf("%w: %s still has route tables", ErrDependencyViolation, id)
		}
	}

	for _, adv := range b.virtualEdgeAllowedAdvertisements.All() {
		if adv.GatewayID == id {
			return nil, fmt.Errorf("%w: %s still has allowed advertisements", ErrDependencyViolation, id)
		}
	}

	out := *g
	out.State = secondaryStateDeleteComplete

	b.virtualEdgeGateways.Delete(id)
	delete(b.tags, id)

	return &out, nil
}

// DescribeVirtualEdgeNetworkGateways returns the named gateways, or all of them.
func (b *InMemoryBackend) DescribeVirtualEdgeNetworkGateways(ids []string) ([]VirtualEdgeNetworkGateway, error) {
	b.mu.RLock("DescribeVirtualEdgeNetworkGateways")
	defer b.mu.RUnlock()

	return listByIDs(b.virtualEdgeGateways, ids, ErrVirtualEdgeNetworkGatewayNotFound)
}

// VirtualEdgeAllowedAdvertisementSpec is a CreateVirtualEdgeNetworkGatewayAllowedAdvertisement request.
type VirtualEdgeAllowedAdvertisementSpec struct {
	GatewayID         string
	IpamPoolID        string
	Ipv4CidrBlock     string
	Ipv6CidrBlock     string
	Types             []string
	Ipv4NetmaskLength int32
	Ipv6NetmaskLength int32
}

func (s *VirtualEdgeAllowedAdvertisementSpec) validate() (netip.Prefix, error) {
	var zero netip.Prefix

	if s.Ipv4NetmaskLength != 0 || s.Ipv6NetmaskLength != 0 {
		return zero, fmt.Errorf(
			"%w: Amazon-allocated CIDR blocks are not available, specify IpamPoolId and a CIDR block",
			ErrInvalidParameter,
		)
	}

	if s.IpamPoolID == "" {
		return zero, fmt.Errorf("%w: IpamPoolId is required", ErrMissingParameter)
	}

	if (s.Ipv4CidrBlock == "") == (s.Ipv6CidrBlock == "") {
		return zero, fmt.Errorf("%w: specify exactly one of Ipv4CidrBlock or Ipv6CidrBlock", ErrInvalidParameter)
	}

	if len(s.Types) == 0 {
		return zero, fmt.Errorf("%w: at least one type is required", ErrInvalidParameter)
	}

	for _, t := range s.Types {
		if t != vengScopeInternet && t != vengScopeGlobal {
			return zero, fmt.Errorf("%w: Type %q is not valid", ErrInvalidParameter, t)
		}
	}

	if slices.Contains(s.Types, vengScopeInternet) && slices.Contains(s.Types, vengScopeGlobal) {
		return zero, fmt.Errorf("%w: internet includes aws-global-network, specify only one", ErrInvalidParameter)
	}

	if s.Ipv4CidrBlock != "" {
		return parseAdvertisementPrefix("Ipv4CidrBlock", s.Ipv4CidrBlock, false, vengAdvMaxLenV4)
	}

	return parseAdvertisementPrefix("Ipv6CidrBlock", s.Ipv6CidrBlock, true, vengAdvMaxLenV6)
}

func parseAdvertisementPrefix(name, raw string, v6 bool, maxLen int) (netip.Prefix, error) {
	p, err := parseCanonicalPrefix(name, raw, v6)
	if err != nil {
		return p, err
	}

	if p.Bits() > maxLen {
		return p, fmt.Errorf("%w: %s must have a prefix length of /%d or shorter", ErrInvalidParameter, name, maxLen)
	}

	return p, nil
}

func (b *InMemoryBackend) ipamPoolCoversLocked(poolID string, p netip.Prefix) error {
	pool, ok := b.ipamPools.Get(poolID)
	if !ok {
		return fmt.Errorf("%w: %s", ErrIpamPoolNotFound, poolID)
	}

	wantFamily := addressFamilyIPv4
	if p.Addr().Is6() {
		wantFamily = "ipv6"
	}

	if pool.AddressFamily != "" && pool.AddressFamily != wantFamily {
		return fmt.Errorf("%w: pool %s is not an %s pool", ErrInvalidParameter, poolID, wantFamily)
	}

	for _, c := range b.ipamPoolCidrs[poolID] {
		if c.State != ipamPoolCidrStateProvisioned {
			continue
		}

		if pc, err := netip.ParsePrefix(c.Cidr); err == nil && pc.Bits() <= p.Bits() && pc.Contains(p.Addr()) {
			return nil
		}
	}

	return fmt.Errorf("%w: %s is not within a CIDR provisioned to %s", ErrInvalidParameter, p, poolID)
}

// CreateVirtualEdgeNetworkGatewayAllowedAdvertisement allows a gateway to advertise an IPAM pool CIDR block.
func (b *InMemoryBackend) CreateVirtualEdgeNetworkGatewayAllowedAdvertisement(
	spec VirtualEdgeAllowedAdvertisementSpec,
) (*VirtualEdgeAllowedAdvertisement, error) {
	if err := requireParam("VirtualEdgeNetworkGatewayId", spec.GatewayID); err != nil {
		return nil, err
	}

	prefix, err := spec.validate()
	if err != nil {
		return nil, err
	}

	b.mu.Lock("CreateVirtualEdgeNetworkGatewayAllowedAdvertisement")
	defer b.mu.Unlock()

	gw, err := b.vengLocked(spec.GatewayID)
	if err != nil {
		return nil, err
	}

	if err = b.ipamPoolCoversLocked(spec.IpamPoolID, prefix); err != nil {
		return nil, err
	}

	for _, other := range b.virtualEdgeAllowedAdvertisements.All() {
		if b.advertisementOverlapsLocked(other, gw, spec.IpamPoolID, prefix) {
			return nil, fmt.Errorf("%w: %s overlaps %s", ErrVirtualEdgeAllowedAdvertisementExists, prefix, other.Key)
		}
	}

	adv := &VirtualEdgeAllowedAdvertisement{
		Key:        vengRouteKey(spec.GatewayID, prefix.String()),
		GatewayID:  spec.GatewayID,
		IpamPoolID: spec.IpamPoolID,
		OwnerID:    b.AccountID,
		State:      secondaryStateCreateComplete,
		Types:      slices.Clone(spec.Types),
	}

	if prefix.Addr().Is4() {
		adv.Ipv4CidrBlock = prefix.String()
	} else {
		adv.Ipv6CidrBlock = prefix.String()
	}

	b.virtualEdgeAllowedAdvertisements.Put(adv)

	cp := *adv

	return &cp, nil
}

func (b *InMemoryBackend) advertisementOverlapsLocked(
	other *VirtualEdgeAllowedAdvertisement, gw *VirtualEdgeNetworkGateway, poolID string, p netip.Prefix,
) bool {
	if other.IpamPoolID != poolID {
		return false
	}

	og, ok := b.virtualEdgeGateways.Get(other.GatewayID)
	if !ok || og.AvailabilityZoneID != gw.AvailabilityZoneID {
		return false
	}

	return prefixOf(other).Overlaps(p)
}

func prefixOf(adv *VirtualEdgeAllowedAdvertisement) netip.Prefix {
	raw := adv.Ipv4CidrBlock
	if raw == "" {
		raw = adv.Ipv6CidrBlock
	}

	p, _ := netip.ParsePrefix(raw)

	return p
}

// DeleteVirtualEdgeNetworkGatewayAllowedAdvertisement removes an allowed advertisement that no advertised route needs.
func (b *InMemoryBackend) DeleteVirtualEdgeNetworkGatewayAllowedAdvertisement(
	gatewayID, ipv4, ipv6 string,
) (*VirtualEdgeAllowedAdvertisement, error) {
	if err := requireParam("VirtualEdgeNetworkGatewayId", gatewayID); err != nil {
		return nil, err
	}

	if (ipv4 == "") == (ipv6 == "") {
		return nil, fmt.Errorf("%w: specify exactly one of Ipv4CidrBlock or Ipv6CidrBlock", ErrInvalidParameter)
	}

	raw := ipv4 + ipv6

	p, err := parseCanonicalPrefix("CidrBlock", raw, ipv6 != "")
	if err != nil {
		return nil, err
	}

	b.mu.Lock("DeleteVirtualEdgeNetworkGatewayAllowedAdvertisement")
	defer b.mu.Unlock()

	if _, err = b.vengLocked(gatewayID); err != nil {
		return nil, err
	}

	adv, ok := b.virtualEdgeAllowedAdvertisements.Get(vengRouteKey(gatewayID, p.String()))
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrVirtualEdgeAllowedAdvertisementNotFound, p)
	}

	for _, r := range b.virtualEdgeRoutes.All() {
		if b.routeUsesAdvertisementLocked(r, gatewayID, p) {
			return nil, fmt.Errorf("%w: route %s is advertised within %s", ErrDependencyViolation, routeDest(r), p)
		}
	}

	out := *adv
	out.State = secondaryStateDeleteComplete

	b.virtualEdgeAllowedAdvertisements.Delete(adv.Key)

	return &out, nil
}

func (b *InMemoryBackend) routeUsesAdvertisementLocked(r *VirtualEdgeRoute, gatewayID string, p netip.Prefix) bool {
	rt, ok := b.virtualEdgeRouteTables.Get(r.RouteTableID)
	if !ok || rt.GatewayID != gatewayID || len(r.ReachabilityScopes) == 0 {
		return false
	}

	dest, err := netip.ParsePrefix(routeDest(r))

	return err == nil && p.Overlaps(dest) && p.Bits() <= dest.Bits()
}

func routeDest(r *VirtualEdgeRoute) string {
	if r.Ipv4DestinationCidrBlock != "" {
		return r.Ipv4DestinationCidrBlock
	}

	return r.Ipv6DestinationCidrBlock
}

// DescribeVirtualEdgeNetworkGatewayAllowedAdvertisements returns every allowed advertisement.
func (b *InMemoryBackend) DescribeVirtualEdgeNetworkGatewayAllowedAdvertisements() []VirtualEdgeAllowedAdvertisement {
	b.mu.RLock("DescribeVirtualEdgeNetworkGatewayAllowedAdvertisements")
	defer b.mu.RUnlock()

	out, _ := listByIDs(b.virtualEdgeAllowedAdvertisements, nil, ErrVirtualEdgeAllowedAdvertisementNotFound)

	return out
}

// CreateVirtualEdgeNetworkGatewayRouteTable creates a route table for a gateway.
func (b *InMemoryBackend) CreateVirtualEdgeNetworkGatewayRouteTable(
	gatewayID, addressType, clientToken string, tags map[string]string,
) (*VirtualEdgeRouteTable, error) {
	switch addressType {
	case "":
		addressType = vengAddressIPv4
	case vengAddressIPv4, vengAddressIPv6:
	default:
		return nil, fmt.Errorf("%w: AddressType %q is not valid", ErrInvalidParameter, addressType)
	}

	b.mu.Lock("CreateVirtualEdgeNetworkGatewayRouteTable")
	defer b.mu.Unlock()

	gw, err := b.vengLocked(gatewayID)
	if err != nil {
		return nil, err
	}

	if clientToken != "" {
		for _, rt := range b.virtualEdgeRouteTables.All() {
			if rt.ClientToken == clientToken {
				cp := *rt

				return &cp, nil
			}
		}
	}

	id := awsid.New("vengrtb-")
	rt := &VirtualEdgeRouteTable{
		ID:                 id,
		Arn:                arn.Build("ec2", b.Region, b.AccountID, "virtual-edge-network-gateway-route-table/"+id),
		GatewayID:          gatewayID,
		AddressType:        addressType,
		OwnerID:            b.AccountID,
		State:              secondaryStateCreateComplete,
		AvailabilityZone:   gw.AvailabilityZone,
		AvailabilityZoneID: gw.AvailabilityZoneID,
		ClientToken:        clientToken,
	}
	b.virtualEdgeRouteTables.Put(rt)
	b.setTagsLocked(id, tags)

	cp := *rt

	return &cp, nil
}

// DeleteVirtualEdgeNetworkGatewayRouteTable deletes a route table with no associations, with its routes.
func (b *InMemoryBackend) DeleteVirtualEdgeNetworkGatewayRouteTable(id string) (*VirtualEdgeRouteTable, error) {
	b.mu.Lock("DeleteVirtualEdgeNetworkGatewayRouteTable")
	defer b.mu.Unlock()

	rt, err := b.vengRouteTableLocked(id)
	if err != nil {
		return nil, err
	}

	for _, a := range b.virtualEdgeRouteTableAssociations.All() {
		if a.RouteTableID == id {
			return nil, fmt.Errorf("%w: %s still has associations", ErrDependencyViolation, id)
		}
	}

	for _, r := range b.virtualEdgeRoutes.All() {
		if r.RouteTableID == id {
			b.virtualEdgeRoutes.Delete(r.Key)
		}
	}

	out := *rt
	out.State = secondaryStateDeleteComplete

	b.virtualEdgeRouteTables.Delete(id)
	delete(b.tags, id)

	return &out, nil
}

// DescribeVirtualEdgeNetworkGatewayRouteTables returns the named route tables, or all of them.
func (b *InMemoryBackend) DescribeVirtualEdgeNetworkGatewayRouteTables(ids []string) ([]VirtualEdgeRouteTable, error) {
	b.mu.RLock("DescribeVirtualEdgeNetworkGatewayRouteTables")
	defer b.mu.RUnlock()

	return listByIDs(b.virtualEdgeRouteTables, ids, ErrVirtualEdgeRouteTableNotFound)
}

// VirtualEdgeAssociationSpec is a CreateVirtualEdgeNetworkGatewayRouteTableAssociation request.
type VirtualEdgeAssociationSpec struct {
	Tags                    map[string]string
	RoutePropagationEnabled *bool
	MaxPrefixLength         *int32
	RouteTableID            string
	SecondarySubnetID       string
	ClientToken             string
}

// CreateVirtualEdgeNetworkGatewayRouteTableAssociation associates a route table with a secondary subnet.
func (b *InMemoryBackend) CreateVirtualEdgeNetworkGatewayRouteTableAssociation(
	spec VirtualEdgeAssociationSpec,
) (*VirtualEdgeRouteTableAssociation, error) {
	if err := requireParam("SecondarySubnetId", spec.SecondarySubnetID); err != nil {
		return nil, err
	}

	b.mu.Lock("CreateVirtualEdgeNetworkGatewayRouteTableAssociation")
	defer b.mu.Unlock()

	rt, err := b.vengRouteTableLocked(spec.RouteTableID)
	if err != nil {
		return nil, err
	}

	sub, ok := b.secondarySubnets.Get(spec.SecondarySubnetID)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrSecondarySubnetNotFound, spec.SecondarySubnetID)
	}

	if err = b.checkRouteTableAssociationLocked(rt, sub, spec); err != nil {
		return nil, err
	}

	if spec.ClientToken != "" {
		for _, a := range b.virtualEdgeRouteTableAssociations.All() {
			if a.ClientToken == spec.ClientToken {
				cp := *a

				return &cp, nil
			}
		}
	}

	id := awsid.New("vengrtbassoc-")
	assoc := &VirtualEdgeRouteTableAssociation{
		ID: id,
		Arn: arn.Build(
			"ec2",
			b.Region,
			b.AccountID,
			"virtual-edge-network-gateway-route-table-association/"+id,
		),
		RouteTableID:            spec.RouteTableID,
		SecondarySubnetID:       spec.SecondarySubnetID,
		OwnerID:                 b.AccountID,
		State:                   secondaryStateCreateComplete,
		AvailabilityZone:        sub.AvailabilityZone,
		AvailabilityZoneID:      sub.AvailabilityZoneID,
		ClientToken:             spec.ClientToken,
		RoutePropagationEnabled: spec.RoutePropagationEnabled == nil || *spec.RoutePropagationEnabled,
	}

	if spec.MaxPrefixLength != nil {
		assoc.MaxPrefixLength = *spec.MaxPrefixLength
	}

	b.virtualEdgeRouteTableAssociations.Put(assoc)
	b.setTagsLocked(id, spec.Tags)

	cp := *assoc

	return &cp, nil
}

func (b *InMemoryBackend) checkRouteTableAssociationLocked(
	rt *VirtualEdgeRouteTable, sub *SecondarySubnet, spec VirtualEdgeAssociationSpec,
) error {
	gw, _ := b.virtualEdgeGateways.Get(rt.GatewayID)
	if gw == nil || gw.SecondaryNetworkID != sub.SecondaryNetworkID {
		return fmt.Errorf(
			"%w: the route table and the subnet must belong to the same secondary network", ErrInvalidParameter,
		)
	}

	v6 := rt.AddressType == vengAddressIPv6
	if (v6 && len(sub.Ipv6CidrBlockAssociations) == 0) || (!v6 && len(sub.Ipv4CidrBlockAssociations) == 0) {
		return fmt.Errorf(
			"%w: the %s route table does not match the CIDR blocks of the subnet", ErrInvalidParameter, rt.AddressType,
		)
	}

	if spec.MaxPrefixLength != nil {
		lo, hi := int32(vengMinMaxPrefixLenV4), int32(vengMaxMaxPrefixLenV4)
		if v6 {
			lo, hi = vengMinMaxPrefixLenV6, vengMaxMaxPrefixLenV6
		}

		if *spec.MaxPrefixLength < lo || *spec.MaxPrefixLength > hi {
			return fmt.Errorf("%w: MaxPrefixLength must be from %d to %d", ErrInvalidParameter, lo, hi)
		}
	}

	for _, a := range b.virtualEdgeRouteTableAssociations.All() {
		if a.SecondarySubnetID != sub.SecondarySubnetID {
			continue
		}

		if other, ok := b.virtualEdgeRouteTables.Get(a.RouteTableID); ok && other.AddressType == rt.AddressType {
			return fmt.Errorf(
				"%w: %s already has a %s route table association", ErrResourceAlreadyAssociated,
				sub.SecondarySubnetID, rt.AddressType,
			)
		}
	}

	return nil
}

// DeleteVirtualEdgeNetworkGatewayRouteTableAssociation removes a route table association.
func (b *InMemoryBackend) DeleteVirtualEdgeNetworkGatewayRouteTableAssociation(
	id string,
) (*VirtualEdgeRouteTableAssociation, error) {
	if err := requireParam("VirtualEdgeNetworkGatewayRouteTableAssociationId", id); err != nil {
		return nil, err
	}

	b.mu.Lock("DeleteVirtualEdgeNetworkGatewayRouteTableAssociation")
	defer b.mu.Unlock()

	a, ok := b.virtualEdgeRouteTableAssociations.Get(id)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrVirtualEdgeRouteTableAssociationNotFound, id)
	}

	out := *a
	out.State = secondaryStateDeleteComplete

	b.virtualEdgeRouteTableAssociations.Delete(id)
	delete(b.tags, id)

	return &out, nil
}

// DescribeVirtualEdgeNetworkGatewayRouteTableAssociations returns the named associations, or all of them.
func (b *InMemoryBackend) DescribeVirtualEdgeNetworkGatewayRouteTableAssociations(
	ids []string,
) ([]VirtualEdgeRouteTableAssociation, error) {
	b.mu.RLock("DescribeVirtualEdgeNetworkGatewayRouteTableAssociations")
	defer b.mu.RUnlock()

	return listByIDs(b.virtualEdgeRouteTableAssociations, ids, ErrVirtualEdgeRouteTableAssociationNotFound)
}

// VirtualEdgeRouteSpec is one route of a CreateVirtualEdgeNetworkGatewayRoutes request.
type VirtualEdgeRouteSpec struct {
	RoutePreference    *int32
	Ipv4Destination    string
	Ipv6Destination    string
	TargetType         string
	ReachabilityScopes []string
	Targets            []VirtualEdgeRouteTargetSpec
}

// VirtualEdgeRouteTargetSpec is one target of a route request.
type VirtualEdgeRouteTargetSpec struct {
	Weight               *int32
	Ipv4Address          string
	Ipv6Address          string
	SecondaryInterfaceID string
	SecondarySubnetID    string
}

func (b *InMemoryBackend) buildVirtualEdgeRouteLocked(
	rt *VirtualEdgeRouteTable, spec VirtualEdgeRouteSpec,
) (*VirtualEdgeRoute, error) {
	v6 := rt.AddressType == vengAddressIPv6

	raw, other := spec.Ipv4Destination, spec.Ipv6Destination
	if v6 {
		raw, other = other, raw
	}

	if raw == "" || other != "" {
		return nil, fmt.Errorf(
			"%w: specify only the destination CIDR block that matches the %s route table", ErrInvalidParameter,
			rt.AddressType,
		)
	}

	dest, err := parseCanonicalPrefix("DestinationCidrBlock", raw, v6)
	if err != nil {
		return nil, err
	}

	pref := int32(vengDefaultRoutePreference)
	if spec.RoutePreference != nil {
		pref = *spec.RoutePreference
	}

	if pref < 0 || pref > vengMaxRoutePreference {
		return nil, fmt.Errorf("%w: RoutePreference must be from 0 to %d", ErrInvalidParameter, vengMaxRoutePreference)
	}

	targets, err := b.buildRouteTargetsLocked(rt, spec)
	if err != nil {
		return nil, err
	}

	r := &VirtualEdgeRoute{
		Key: vengRouteKey(rt.ID, dest.String()), RouteTableID: rt.ID, TargetType: spec.TargetType,
		OwnerID: b.AccountID, ReachabilityScopes: slices.Clone(spec.ReachabilityScopes), Targets: targets,
		RoutePreference: pref, Mtu: vengMtuDefault,
	}

	if spec.TargetType == vengTargetInternet {
		r.Mtu = vengMtuInternet
	}

	if v6 {
		r.Ipv6DestinationCidrBlock = dest.String()
	} else {
		r.Ipv4DestinationCidrBlock = dest.String()
	}

	return r, nil
}

func (b *InMemoryBackend) buildRouteTargetsLocked(
	rt *VirtualEdgeRouteTable, spec VirtualEdgeRouteSpec,
) ([]VirtualEdgeRouteTarget, error) {
	switch spec.TargetType {
	case vengTargetBlackhole, vengTargetInternet:
		if len(spec.Targets) > 0 {
			return nil, fmt.Errorf("%w: %s routes cannot have targets", ErrInvalidParameter, spec.TargetType)
		}

		if len(spec.ReachabilityScopes) > 0 {
			return nil, fmt.Errorf("%w: reachability scopes apply only to subnet routes", ErrInvalidParameter)
		}

		return nil, nil
	case vengTargetSubnet:
	default:
		return nil, fmt.Errorf("%w: TargetType %q is not valid", ErrInvalidParameter, spec.TargetType)
	}

	if len(spec.Targets) == 0 {
		return nil, fmt.Errorf("%w: a subnet route needs at least one target", ErrInvalidParameter)
	}

	for _, s := range spec.ReachabilityScopes {
		if s != vengScopeInternet && s != vengScopeGlobal {
			return nil, fmt.Errorf("%w: ReachabilityScope %q is not valid", ErrInvalidParameter, s)
		}
	}

	out := make([]VirtualEdgeRouteTarget, 0, len(spec.Targets))

	for _, ts := range spec.Targets {
		t, err := b.buildRouteTargetLocked(rt, ts)
		if err != nil {
			return nil, err
		}

		out = append(out, t)
	}

	return out, nil
}

func (b *InMemoryBackend) buildRouteTargetLocked(
	rt *VirtualEdgeRouteTable, ts VirtualEdgeRouteTargetSpec,
) (VirtualEdgeRouteTarget, error) {
	t := VirtualEdgeRouteTarget{
		Ipv4Address: ts.Ipv4Address, Ipv6Address: ts.Ipv6Address,
		SecondaryInterfaceID: ts.SecondaryInterfaceID, SecondarySubnetID: ts.SecondarySubnetID,
		Weight: vengDefaultWeight,
	}

	if ts.Weight != nil {
		t.Weight = *ts.Weight
	}

	if t.Weight != 0 && t.Weight != vengDefaultWeight {
		return t, fmt.Errorf("%w: a target weight must be 0 or 1", ErrInvalidParameter)
	}

	if t.Ipv4Address == "" && t.Ipv6Address == "" && t.SecondaryInterfaceID == "" && t.SecondarySubnetID == "" {
		return t, fmt.Errorf("%w: a target needs an address, an interface or a subnet", ErrInvalidParameter)
	}

	if err := checkTargetAddress(rt.AddressType, t); err != nil {
		return t, err
	}

	if t.SecondarySubnetID != "" {
		sub, found := b.secondarySubnets.Get(t.SecondarySubnetID)
		if !found {
			return t, fmt.Errorf("%w: %s", ErrSecondarySubnetNotFound, t.SecondarySubnetID)
		}

		if gw, gwOK := b.virtualEdgeGateways.Get(rt.GatewayID); !gwOK ||
			gw.SecondaryNetworkID != sub.SecondaryNetworkID {
			return t, fmt.Errorf("%w: %s is in another secondary network", ErrInvalidParameter, t.SecondarySubnetID)
		}
	}

	if t.SecondaryInterfaceID != "" && !b.secondaryInterfaces.Has(t.SecondaryInterfaceID) {
		return t, fmt.Errorf("%w: %s", ErrInvalidParameter, t.SecondaryInterfaceID)
	}

	return t, nil
}

func checkTargetAddress(addressType string, t VirtualEdgeRouteTarget) error {
	for _, c := range []struct {
		raw string
		v6  bool
	}{{t.Ipv4Address, false}, {t.Ipv6Address, true}} {
		if c.raw == "" {
			continue
		}

		a, err := netip.ParseAddr(c.raw)
		if err != nil || a.Is6() != c.v6 || c.v6 != (addressType == vengAddressIPv6) {
			return fmt.Errorf(
				"%w: target address %q does not match the %s route table", ErrInvalidParameter, c.raw, addressType,
			)
		}
	}

	return nil
}

// CreateVirtualEdgeNetworkGatewayRoutes creates static routes, all or none.
func (b *InMemoryBackend) CreateVirtualEdgeNetworkGatewayRoutes(
	tableID string, specs []VirtualEdgeRouteSpec,
) ([]VirtualEdgeRoute, error) {
	if len(specs) == 0 {
		return nil, fmt.Errorf("%w: at least one Route is required", ErrMissingParameter)
	}

	b.mu.Lock("CreateVirtualEdgeNetworkGatewayRoutes")
	defer b.mu.Unlock()

	rt, err := b.vengRouteTableLocked(tableID)
	if err != nil {
		return nil, err
	}

	rows := make([]*VirtualEdgeRoute, 0, len(specs))
	seen := make(map[string]bool, len(specs))

	for _, spec := range specs {
		row, buildErr := b.buildVirtualEdgeRouteLocked(rt, spec)
		if buildErr != nil {
			return nil, buildErr
		}

		if seen[row.Key] || b.virtualEdgeRoutes.Has(row.Key) {
			return nil, fmt.Errorf("%w: %s", ErrVirtualEdgeRouteExists, routeDest(row))
		}

		seen[row.Key] = true
		rows = append(rows, row)
	}

	out := make([]VirtualEdgeRoute, 0, len(rows))

	for _, row := range rows {
		b.virtualEdgeRoutes.Put(row)
		out = append(out, *row)
	}

	return out, nil
}

// DeleteVirtualEdgeNetworkGatewayRoutes deletes static routes by destination, all or none.
func (b *InMemoryBackend) DeleteVirtualEdgeNetworkGatewayRoutes(
	tableID string, ipv4, ipv6 []string,
) ([]VirtualEdgeRoute, error) {
	if (len(ipv4) == 0) == (len(ipv6) == 0) {
		return nil, fmt.Errorf(
			"%w: specify either Ipv4DestinationCidrBlocks or Ipv6DestinationCidrBlocks", ErrInvalidParameter,
		)
	}

	b.mu.Lock("DeleteVirtualEdgeNetworkGatewayRoutes")
	defer b.mu.Unlock()

	if _, err := b.vengRouteTableLocked(tableID); err != nil {
		return nil, err
	}

	dests, v6 := ipv4, false
	if len(ipv6) > 0 {
		dests, v6 = ipv6, true
	}

	rows := make([]*VirtualEdgeRoute, 0, len(dests))

	for _, raw := range dests {
		p, err := parseCanonicalPrefix("DestinationCidrBlock", raw, v6)
		if err != nil {
			return nil, err
		}

		row, ok := b.virtualEdgeRoutes.Get(vengRouteKey(tableID, p.String()))
		if !ok {
			return nil, fmt.Errorf("%w: %s", ErrVirtualEdgeRouteNotFound, p)
		}

		rows = append(rows, row)
	}

	out := make([]VirtualEdgeRoute, 0, len(rows))

	for _, row := range rows {
		out = append(out, *row)
		b.virtualEdgeRoutes.Delete(row.Key)
	}

	return out, nil
}

// DescribeVirtualEdgeNetworkGatewayRoutes returns the static routes of every route table.
func (b *InMemoryBackend) DescribeVirtualEdgeNetworkGatewayRoutes() []VirtualEdgeRoute {
	b.mu.RLock("DescribeVirtualEdgeNetworkGatewayRoutes")
	defer b.mu.RUnlock()

	out, _ := listByIDs(b.virtualEdgeRoutes, nil, ErrVirtualEdgeRouteNotFound)

	return out
}

// DescribeVirtualEdgeNetworkGatewayRouteTableRib returns every candidate route of a route table.
func (b *InMemoryBackend) DescribeVirtualEdgeNetworkGatewayRouteTableRib(
	tableID string,
) ([]VirtualEdgeRouteEntry, error) {
	b.mu.RLock("DescribeVirtualEdgeNetworkGatewayRouteTableRib")
	defer b.mu.RUnlock()

	rt, err := b.vengRouteTableLocked(tableID)
	if err != nil {
		return nil, err
	}

	var out []VirtualEdgeRouteEntry

	for _, r := range b.virtualEdgeRoutes.All() {
		if r.RouteTableID != tableID {
			continue
		}

		e := VirtualEdgeRouteEntry{
			VirtualEdgeRoute: *r, AnnouncementTarget: announcementTarget(r), Origin: vengOriginStatic,
		}
		e.FilteredReason = b.routeFilteredReasonLocked(rt, r, e.AnnouncementTarget)
		e.Filtered = e.FilteredReason != ""
		out = append(out, e)
	}

	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })

	return out, nil
}

// DescribeVirtualEdgeNetworkGatewayRouteTableFib returns the routes of a route table that carry traffic.
func (b *InMemoryBackend) DescribeVirtualEdgeNetworkGatewayRouteTableFib(
	tableID string,
) ([]VirtualEdgeRoute, error) {
	rib, err := b.DescribeVirtualEdgeNetworkGatewayRouteTableRib(tableID)
	if err != nil {
		return nil, err
	}

	out := make([]VirtualEdgeRoute, 0, len(rib))

	for _, e := range rib {
		if !e.Filtered {
			out = append(out, e.VirtualEdgeRoute)
		}
	}

	return out, nil
}

func announcementTarget(r *VirtualEdgeRoute) string {
	switch {
	case slices.Contains(r.ReachabilityScopes, vengScopeInternet):
		return vengScopeInternet
	case slices.Contains(r.ReachabilityScopes, vengScopeGlobal):
		return vengScopeGlobal
	default:
		return vengScopeLocal
	}
}

func vengPrivatePrefixes() []netip.Prefix {
	return mustPrefixes("10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "100.64.0.0/10", "fd00::/8")
}

func vengBogonPrefixes() []netip.Prefix {
	return mustPrefixes(
		"0.0.0.0/8", "127.0.0.0/8", "169.254.0.0/16", "192.0.2.0/24", "198.51.100.0/24", "203.0.113.0/24",
		"240.0.0.0/4", "2001:db8::/32", "fc00::/7",
	)
}

func mustPrefixes(raw ...string) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(raw))
	for _, r := range raw {
		out = append(out, netip.MustParsePrefix(r))
	}

	return out
}

func coveredByAny(p netip.Prefix, set []netip.Prefix) bool {
	return slices.ContainsFunc(set, func(s netip.Prefix) bool {
		return s.Bits() <= p.Bits() && s.Contains(p.Addr())
	})
}

// routeFilteredReasonLocked applies the documented FIB filter reasons to a static route.
func (b *InMemoryBackend) routeFilteredReasonLocked(
	rt *VirtualEdgeRouteTable, r *VirtualEdgeRoute, target string,
) string {
	if target == vengScopeLocal {
		return ""
	}

	dest, err := netip.ParsePrefix(routeDest(r))
	if err != nil {
		return ""
	}

	switch {
	case dest.Bits() == 0 || coveredByAny(dest, vengBogonPrefixes()):
		return "bogon-or-martian"
	case coveredByAny(dest, vengPrivatePrefixes()):
		return "private-prefix-requires-community"
	case dest.Bits() > maxScopePrefixLen(dest.Addr().Is6(), target):
		return "prefix-length-exceeded"
	case !b.advertisementCoversLocked(rt.GatewayID, dest):
		return "prefix-not-allowed"
	}

	return ""
}

func maxScopePrefixLen(v6 bool, target string) int {
	switch {
	case target == vengScopeGlobal && v6:
		return vengScopeMaxLenV6Global
	case target == vengScopeGlobal:
		return vengScopeMaxLenV4Global
	case v6:
		return vengScopeMaxLenV6Internet
	default:
		return vengScopeMaxLenV4Internet
	}
}

func (b *InMemoryBackend) advertisementCoversLocked(gatewayID string, dest netip.Prefix) bool {
	for _, adv := range b.virtualEdgeAllowedAdvertisements.All() {
		if adv.GatewayID == gatewayID && coveredByAny(dest, []netip.Prefix{prefixOf(adv)}) {
			return true
		}
	}

	return false
}

// VirtualEdgeRouteServerPeerSpec is a CreateVirtualEdgeNetworkRouteServerPeer request.
type VirtualEdgeRouteServerPeerSpec struct {
	Tags                  map[string]string
	AmazonSideAsn         *int64
	PeerAsn               *int64
	BfdDuration           *int32
	BfdMultiplier         *int32
	SecondarySubnetID     string
	RouteServerEndpoint   string
	Ipv4PeerAddressRange  string
	Ipv6PeerAddressRange  string
	PeerLivenessDetection string
	ClientToken           string
}

func privateAsn(n int64) bool {
	return (n >= vengAsnPrivateMin2 && n <= vengAsnPrivateMax2) || (n >= vengAsnPrivateMin4 && n <= vengAsnPrivateMax4)
}

func (s *VirtualEdgeRouteServerPeerSpec) validate() error {
	if s.AmazonSideAsn == nil || !privateAsn(*s.AmazonSideAsn) {
		return fmt.Errorf("%w: AmazonSideAsn must be a private ASN", ErrInvalidParameter)
	}

	if s.PeerAsn == nil || !privateAsn(*s.PeerAsn) {
		return fmt.Errorf("%w: PeerAsn must be a private ASN", ErrInvalidParameter)
	}

	switch s.RouteServerEndpoint {
	case "":
		s.RouteServerEndpoint = vengEndpoint1
	case vengEndpoint1, vengEndpoint2:
	default:
		return fmt.Errorf("%w: RouteServerEndpoint %q is not valid", ErrInvalidParameter, s.RouteServerEndpoint)
	}

	if (s.Ipv4PeerAddressRange == "") == (s.Ipv6PeerAddressRange == "") {
		return fmt.Errorf(
			"%w: specify either Ipv4PeerAddressRange or Ipv6PeerAddressRange", ErrInvalidParameter,
		)
	}

	return s.validateLiveness()
}

func (s *VirtualEdgeRouteServerPeerSpec) validateLiveness() error {
	switch s.PeerLivenessDetection {
	case "":
		s.PeerLivenessDetection = vengLivenessKeepalive
	case vengLivenessKeepalive, vengLivenessBFD:
	default:
		return fmt.Errorf("%w: PeerLivenessDetection %q is not valid", ErrInvalidParameter, s.PeerLivenessDetection)
	}

	hasBfd := s.BfdDuration != nil || s.BfdMultiplier != nil
	if hasBfd && s.PeerLivenessDetection != vengLivenessBFD {
		return fmt.Errorf("%w: BfdConfiguration requires PeerLivenessDetection bfd", ErrInvalidParameter)
	}

	if s.BfdDuration != nil && (*s.BfdDuration < vengBfdMinDuration || *s.BfdDuration > vengBfdMaxDuration) {
		return fmt.Errorf(
			"%w: BFD Duration must be from %d to %d",
			ErrInvalidParameter,
			vengBfdMinDuration,
			vengBfdMaxDuration,
		)
	}

	if s.BfdMultiplier != nil && (*s.BfdMultiplier < vengBfdMinMultiplier || *s.BfdMultiplier > vengBfdMaxMultiplier) {
		return fmt.Errorf(
			"%w: BFD Multiplier must be from %d to %d", ErrInvalidParameter, vengBfdMinMultiplier, vengBfdMaxMultiplier,
		)
	}

	return nil
}

// CreateVirtualEdgeNetworkRouteServerPeer creates a BGP route server peer in a secondary subnet.
func (b *InMemoryBackend) CreateVirtualEdgeNetworkRouteServerPeer(
	spec VirtualEdgeRouteServerPeerSpec,
) (*VirtualEdgeRouteServerPeer, error) {
	if err := requireParam("SecondarySubnetId", spec.SecondarySubnetID); err != nil {
		return nil, err
	}

	if err := spec.validate(); err != nil {
		return nil, err
	}

	b.mu.Lock("CreateVirtualEdgeNetworkRouteServerPeer")
	defer b.mu.Unlock()

	sub, ok := b.secondarySubnets.Get(spec.SecondarySubnetID)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrSecondarySubnetNotFound, spec.SecondarySubnetID)
	}

	if sub.SecondaryNetworkType != secondaryNetworkTypeVirtualEdge {
		return nil, fmt.Errorf(
			"%w: %s is not in a virtual-edge secondary network",
			ErrInvalidParameter,
			sub.SecondarySubnetID,
		)
	}

	if err := b.checkPeerRangeLocked(sub, spec); err != nil {
		return nil, err
	}

	if spec.ClientToken != "" {
		for _, p := range b.virtualEdgeRouteServerPeers.All() {
			if p.ClientToken == spec.ClientToken {
				cp := *p

				return &cp, nil
			}
		}
	}

	id := awsid.New("vengrsp-")
	peer := &VirtualEdgeRouteServerPeer{
		ID:                    id,
		Arn:                   arn.Build("ec2", b.Region, b.AccountID, "virtual-edge-network-route-server-peer/"+id),
		SecondarySubnetID:     spec.SecondarySubnetID,
		RouteServerEndpoint:   spec.RouteServerEndpoint,
		Ipv4PeerAddressRange:  spec.Ipv4PeerAddressRange,
		Ipv6PeerAddressRange:  spec.Ipv6PeerAddressRange,
		PeerLivenessDetection: spec.PeerLivenessDetection,
		OwnerID:               b.AccountID,
		State:                 secondaryStateCreateComplete,
		AvailabilityZone:      sub.AvailabilityZone,
		AvailabilityZoneID:    sub.AvailabilityZoneID,
		ClientToken:           spec.ClientToken,
		AmazonSideAsn:         *spec.AmazonSideAsn,
		PeerAsn:               *spec.PeerAsn,
	}

	if spec.PeerLivenessDetection == vengLivenessBFD {
		peer.BfdDuration, peer.BfdMultiplier = vengBfdDefaultDuration, vengBfdDefaultMultiplier

		if spec.BfdDuration != nil {
			peer.BfdDuration = *spec.BfdDuration
		}

		if spec.BfdMultiplier != nil {
			peer.BfdMultiplier = *spec.BfdMultiplier
		}
	}

	b.virtualEdgeRouteServerPeers.Put(peer)
	b.setTagsLocked(id, spec.Tags)

	cp := *peer

	return &cp, nil
}

func (b *InMemoryBackend) checkPeerRangeLocked(sub *SecondarySubnet, spec VirtualEdgeRouteServerPeerSpec) error {
	v6 := spec.Ipv6PeerAddressRange != ""
	raw := spec.Ipv4PeerAddressRange + spec.Ipv6PeerAddressRange

	p, err := parseCanonicalPrefix("PeerAddressRange", raw, v6)
	if err != nil {
		return err
	}

	var subnetCidrs []string
	for _, a := range sub.Ipv4CidrBlockAssociations {
		subnetCidrs = append(subnetCidrs, a.CidrBlock)
	}

	if v6 {
		subnetCidrs = nil
		for _, a := range sub.Ipv6CidrBlockAssociations {
			subnetCidrs = append(subnetCidrs, a.CidrBlock)
		}
	}

	inside := slices.ContainsFunc(subnetCidrs, func(c string) bool {
		sp, perr := netip.ParsePrefix(c)

		return perr == nil && sp.Bits() <= p.Bits() && sp.Contains(p.Addr())
	})
	if !inside {
		return fmt.Errorf("%w: %s is not within a CIDR block of %s", ErrInvalidParameter, p, sub.SecondarySubnetID)
	}

	for _, other := range b.virtualEdgeRouteServerPeers.All() {
		if other.SecondarySubnetID != sub.SecondarySubnetID || other.RouteServerEndpoint != spec.RouteServerEndpoint {
			continue
		}

		if op, perr := netip.ParsePrefix(other.Ipv4PeerAddressRange + other.Ipv6PeerAddressRange); perr == nil &&
			op.Overlaps(p) {
			return fmt.Errorf("%w: %s overlaps the peer address range of %s", ErrInvalidParameter, p, other.ID)
		}
	}

	return nil
}

// DeleteVirtualEdgeNetworkRouteServerPeer deletes a route server peer.
func (b *InMemoryBackend) DeleteVirtualEdgeNetworkRouteServerPeer(id string) (*VirtualEdgeRouteServerPeer, error) {
	if err := requireParam("VirtualEdgeNetworkRouteServerPeerId", id); err != nil {
		return nil, err
	}

	b.mu.Lock("DeleteVirtualEdgeNetworkRouteServerPeer")
	defer b.mu.Unlock()

	p, ok := b.virtualEdgeRouteServerPeers.Get(id)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrVirtualEdgeRouteServerPeerNotFound, id)
	}

	out := *p
	out.State = secondaryStateDeleteComplete

	b.virtualEdgeRouteServerPeers.Delete(id)
	delete(b.tags, id)

	return &out, nil
}

// DescribeVirtualEdgeNetworkRouteServerPeers returns the named peers, or all of them.
func (b *InMemoryBackend) DescribeVirtualEdgeNetworkRouteServerPeers(
	ids []string,
) ([]VirtualEdgeRouteServerPeer, error) {
	b.mu.RLock("DescribeVirtualEdgeNetworkRouteServerPeers")
	defer b.mu.RUnlock()

	return listByIDs(b.virtualEdgeRouteServerPeers, ids, ErrVirtualEdgeRouteServerPeerNotFound)
}

// secondaryNetworkInUseLocked reports a dependent of a secondary network.
func (b *InMemoryBackend) secondaryNetworkInUseLocked(id string) bool {
	for _, a := range b.secondaryNetworkACLs.All() {
		if a.SecondaryNetworkID == id {
			return true
		}
	}

	for _, g := range b.virtualEdgeGateways.All() {
		if g.SecondaryNetworkID == id {
			return true
		}
	}

	return false
}

// secondarySubnetInUseLocked reports a dependent of a secondary subnet.
func (b *InMemoryBackend) secondarySubnetInUseLocked(id string) bool {
	if b.secondarySubnetHasACLAssociationLocked(id) {
		return true
	}

	for _, a := range b.virtualEdgeRouteTableAssociations.All() {
		if a.SecondarySubnetID == id {
			return true
		}
	}

	for _, p := range b.virtualEdgeRouteServerPeers.All() {
		if p.SecondarySubnetID == id {
			return true
		}
	}

	return false
}
