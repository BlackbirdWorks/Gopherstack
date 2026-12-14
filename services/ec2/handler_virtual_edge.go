package ec2

import (
	"encoding/xml"
	"fmt"
	"maps"
	"net/url"
	"strconv"
)

func registerVirtualEdgeOps(h *Handler, ops map[string]ec2ActionFn) {
	maps.Copy(ops, map[string]ec2ActionFn{
		"CreateVirtualEdgeNetworkGateway":                         h.handleCreateVirtualEdgeNetworkGateway,
		"DeleteVirtualEdgeNetworkGateway":                         h.handleDeleteVirtualEdgeNetworkGateway,
		"DescribeVirtualEdgeNetworkGateways":                      h.handleDescribeVirtualEdgeNetworkGateways,
		"CreateVirtualEdgeNetworkGatewayAllowedAdvertisement":     h.handleCreateVirtualEdgeAllowedAdvertisement,
		"DeleteVirtualEdgeNetworkGatewayAllowedAdvertisement":     h.handleDeleteVirtualEdgeAllowedAdvertisement,
		"DescribeVirtualEdgeNetworkGatewayAllowedAdvertisements":  h.handleDescribeVirtualEdgeAllowedAdvertisements,
		"CreateVirtualEdgeNetworkGatewayRouteTable":               h.handleCreateVirtualEdgeRouteTable,
		"DeleteVirtualEdgeNetworkGatewayRouteTable":               h.handleDeleteVirtualEdgeRouteTable,
		"DescribeVirtualEdgeNetworkGatewayRouteTables":            h.handleDescribeVirtualEdgeRouteTables,
		"CreateVirtualEdgeNetworkGatewayRouteTableAssociation":    h.handleCreateVirtualEdgeRouteTableAssociation,
		"DeleteVirtualEdgeNetworkGatewayRouteTableAssociation":    h.handleDeleteVirtualEdgeRouteTableAssociation,
		"DescribeVirtualEdgeNetworkGatewayRouteTableAssociations": h.handleDescribeVirtualEdgeRouteTableAssociations,
		"CreateVirtualEdgeNetworkGatewayRoutes":                   h.handleCreateVirtualEdgeRoutes,
		"DeleteVirtualEdgeNetworkGatewayRoutes":                   h.handleDeleteVirtualEdgeRoutes,
		"DescribeVirtualEdgeNetworkGatewayRoutes":                 h.handleDescribeVirtualEdgeRoutes,
		"DescribeVirtualEdgeNetworkGatewayRouteTableRib":          h.handleDescribeVirtualEdgeRouteTableRib,
		"DescribeVirtualEdgeNetworkGatewayRouteTableFib":          h.handleDescribeVirtualEdgeRouteTableFib,
		"CreateVirtualEdgeNetworkRouteServerPeer":                 h.handleCreateVirtualEdgeRouteServerPeer,
		"DeleteVirtualEdgeNetworkRouteServerPeer":                 h.handleDeleteVirtualEdgeRouteServerPeer,
		"DescribeVirtualEdgeNetworkRouteServerPeers":              h.handleDescribeVirtualEdgeRouteServerPeers,
	})
}

func virtualEdgeSupportedOperations() []string {
	return []string{
		"CreateVirtualEdgeNetworkGateway",
		"DeleteVirtualEdgeNetworkGateway",
		"DescribeVirtualEdgeNetworkGateways",
		"CreateVirtualEdgeNetworkGatewayAllowedAdvertisement",
		"DeleteVirtualEdgeNetworkGatewayAllowedAdvertisement",
		"DescribeVirtualEdgeNetworkGatewayAllowedAdvertisements",
		"CreateVirtualEdgeNetworkGatewayRouteTable",
		"DeleteVirtualEdgeNetworkGatewayRouteTable",
		"DescribeVirtualEdgeNetworkGatewayRouteTables",
		"CreateVirtualEdgeNetworkGatewayRouteTableAssociation",
		"DeleteVirtualEdgeNetworkGatewayRouteTableAssociation",
		"DescribeVirtualEdgeNetworkGatewayRouteTableAssociations",
		"CreateVirtualEdgeNetworkGatewayRoutes",
		"DeleteVirtualEdgeNetworkGatewayRoutes",
		"DescribeVirtualEdgeNetworkGatewayRoutes",
		"DescribeVirtualEdgeNetworkGatewayRouteTableRib",
		"DescribeVirtualEdgeNetworkGatewayRouteTableFib",
		"CreateVirtualEdgeNetworkRouteServerPeer",
		"DeleteVirtualEdgeNetworkRouteServerPeer",
		"DescribeVirtualEdgeNetworkRouteServerPeers",
	}
}

// ---- wire items ----

type virtualEdgeGatewayItem struct {
	AvailabilityZone            string          `xml:"availabilityZone,omitempty"`
	AvailabilityZoneID          string          `xml:"availabilityZoneId,omitempty"`
	OwnerID                     string          `xml:"ownerId,omitempty"`
	SecondaryNetworkID          string          `xml:"secondaryNetworkId,omitempty"`
	State                       string          `xml:"state,omitempty"`
	GatewayArn                  string          `xml:"virtualEdgeNetworkGatewayArn,omitempty"`
	VirtualEdgeNetworkGatewayID string          `xml:"virtualEdgeNetworkGatewayId,omitempty"`
	TagSet                      []simpleTagItem `xml:"tagSet>item"`
}

func (h *Handler) toVirtualEdgeGatewayItem(g *VirtualEdgeNetworkGateway) virtualEdgeGatewayItem {
	return virtualEdgeGatewayItem{
		AvailabilityZone: g.AvailabilityZone, AvailabilityZoneID: g.AvailabilityZoneID, OwnerID: g.OwnerID,
		SecondaryNetworkID: g.SecondaryNetworkID, State: g.State,
		TagSet:     tagItemsFromMap(h.Backend.TagsForResource(g.ID)),
		GatewayArn: g.Arn, VirtualEdgeNetworkGatewayID: g.ID,
	}
}

type virtualEdgeAllowedAdvertisementItem struct {
	IpamPoolID                  string   `xml:"ipamPoolId,omitempty"`
	Ipv4CidrBlock               string   `xml:"ipv4CidrBlock,omitempty"`
	Ipv6CidrBlock               string   `xml:"ipv6CidrBlock,omitempty"`
	OwnerID                     string   `xml:"ownerId,omitempty"`
	State                       string   `xml:"state,omitempty"`
	VirtualEdgeNetworkGatewayID string   `xml:"virtualEdgeNetworkGatewayId,omitempty"`
	Types                       []string `xml:"typeSet>item"`
}

func toVirtualEdgeAllowedAdvertisementItem(a VirtualEdgeAllowedAdvertisement) virtualEdgeAllowedAdvertisementItem {
	return virtualEdgeAllowedAdvertisementItem{
		IpamPoolID: a.IpamPoolID, Ipv4CidrBlock: a.Ipv4CidrBlock, Ipv6CidrBlock: a.Ipv6CidrBlock,
		OwnerID: a.OwnerID, State: a.State, Types: a.Types, VirtualEdgeNetworkGatewayID: a.GatewayID,
	}
}

type virtualEdgeRouteTableItem struct {
	AddressType                 string          `xml:"addressType,omitempty"`
	AvailabilityZone            string          `xml:"availabilityZone,omitempty"`
	AvailabilityZoneID          string          `xml:"availabilityZoneId,omitempty"`
	OwnerID                     string          `xml:"ownerId,omitempty"`
	State                       string          `xml:"state,omitempty"`
	VirtualEdgeNetworkGatewayID string          `xml:"virtualEdgeNetworkGatewayId,omitempty"`
	RouteTableArn               string          `xml:"virtualEdgeNetworkGatewayRouteTableArn,omitempty"`
	RouteTableID                string          `xml:"virtualEdgeNetworkGatewayRouteTableId,omitempty"`
	TagSet                      []simpleTagItem `xml:"tagSet>item"`
}

func (h *Handler) toVirtualEdgeRouteTableItem(rt *VirtualEdgeRouteTable) virtualEdgeRouteTableItem {
	return virtualEdgeRouteTableItem{
		AddressType: rt.AddressType, AvailabilityZone: rt.AvailabilityZone, AvailabilityZoneID: rt.AvailabilityZoneID,
		OwnerID: rt.OwnerID, State: rt.State, TagSet: tagItemsFromMap(h.Backend.TagsForResource(rt.ID)),
		VirtualEdgeNetworkGatewayID: rt.GatewayID,
		RouteTableArn:               rt.Arn, RouteTableID: rt.ID,
	}
}

type virtualEdgeRouteFilterItem struct {
	MaxPrefixLength int32 `xml:"maxPrefixLength"`
}

type virtualEdgeAssociationBgpItem struct {
	RouteFilter             *virtualEdgeRouteFilterItem `xml:"routeFilter,omitempty"`
	RoutePropagationEnabled bool                        `xml:"routePropagationEnabled"`
}

type virtualEdgeRouteTableAssociationItem struct {
	BgpOptions         virtualEdgeAssociationBgpItem `xml:"bgpOptions"`
	AvailabilityZone   string                        `xml:"availabilityZone,omitempty"`
	AvailabilityZoneID string                        `xml:"availabilityZoneId,omitempty"`
	OwnerID            string                        `xml:"ownerId,omitempty"`
	SecondarySubnetID  string                        `xml:"secondarySubnetId,omitempty"`
	State              string                        `xml:"state,omitempty"`
	AssociationArn     string                        `xml:"virtualEdgeNetworkGatewayRouteTableAssociationArn,omitempty"`
	AssociationID      string                        `xml:"virtualEdgeNetworkGatewayRouteTableAssociationId,omitempty"`
	RouteTableID       string                        `xml:"virtualEdgeNetworkGatewayRouteTableId,omitempty"`
	TagSet             []simpleTagItem               `xml:"tagSet>item"`
}

func (h *Handler) toVirtualEdgeRouteTableAssociationItem(
	a *VirtualEdgeRouteTableAssociation,
) virtualEdgeRouteTableAssociationItem {
	item := virtualEdgeRouteTableAssociationItem{
		BgpOptions:         virtualEdgeAssociationBgpItem{RoutePropagationEnabled: a.RoutePropagationEnabled},
		AvailabilityZone:   a.AvailabilityZone,
		AvailabilityZoneID: a.AvailabilityZoneID,
		OwnerID:            a.OwnerID,
		SecondarySubnetID:  a.SecondarySubnetID,
		State:              a.State,
		TagSet:             tagItemsFromMap(h.Backend.TagsForResource(a.ID)),
		AssociationArn:     a.Arn,
		AssociationID:      a.ID,
		RouteTableID:       a.RouteTableID,
	}

	if a.MaxPrefixLength != 0 {
		item.BgpOptions.RouteFilter = &virtualEdgeRouteFilterItem{MaxPrefixLength: a.MaxPrefixLength}
	}

	return item
}

type virtualEdgeRouteTargetItem struct {
	Ipv4Address          string `xml:"ipv4Address,omitempty"`
	Ipv6Address          string `xml:"ipv6Address,omitempty"`
	SecondaryInterfaceID string `xml:"secondaryInterfaceId,omitempty"`
	SecondarySubnetID    string `xml:"secondarySubnetId,omitempty"`
	Weight               int32  `xml:"weight"`
}

func toVirtualEdgeRouteTargetItems(targets []VirtualEdgeRouteTarget) []virtualEdgeRouteTargetItem {
	out := make([]virtualEdgeRouteTargetItem, 0, len(targets))
	for _, t := range targets {
		out = append(out, virtualEdgeRouteTargetItem(t))
	}

	return out
}

type virtualEdgeRouteItem struct {
	Ipv4DestinationCidrBlock string                       `xml:"ipv4DestinationCidrBlock,omitempty"`
	Ipv6DestinationCidrBlock string                       `xml:"ipv6DestinationCidrBlock,omitempty"`
	OwnerID                  string                       `xml:"ownerId,omitempty"`
	TargetType               string                       `xml:"targetType,omitempty"`
	RouteTableID             string                       `xml:"virtualEdgeNetworkGatewayRouteTableId,omitempty"`
	ReachabilityScopes       []string                     `xml:"reachabilityScopeSet>item"`
	Targets                  []virtualEdgeRouteTargetItem `xml:"targetSet>item"`
	Mtu                      int32                        `xml:"mtu"`
	RoutePreference          int32                        `xml:"routePreference"`
}

func toVirtualEdgeRouteItem(r VirtualEdgeRoute) virtualEdgeRouteItem {
	return virtualEdgeRouteItem{
		Ipv4DestinationCidrBlock: r.Ipv4DestinationCidrBlock, Ipv6DestinationCidrBlock: r.Ipv6DestinationCidrBlock,
		Mtu: r.Mtu, OwnerID: r.OwnerID, ReachabilityScopes: r.ReachabilityScopes,
		RoutePreference: r.RoutePreference, TargetType: r.TargetType,
		Targets:      toVirtualEdgeRouteTargetItems(r.Targets),
		RouteTableID: r.RouteTableID,
	}
}

func toVirtualEdgeRouteItems(routes []VirtualEdgeRoute) []virtualEdgeRouteItem {
	out := make([]virtualEdgeRouteItem, 0, len(routes))
	for _, r := range routes {
		out = append(out, toVirtualEdgeRouteItem(r))
	}

	return out
}

type virtualEdgeRouteFibItem struct {
	Ipv4DestinationCidrBlock string                       `xml:"ipv4DestinationCidrBlock,omitempty"`
	Ipv6DestinationCidrBlock string                       `xml:"ipv6DestinationCidrBlock,omitempty"`
	TargetType               string                       `xml:"targetType,omitempty"`
	Targets                  []virtualEdgeRouteTargetItem `xml:"targetSet>item"`
	Mtu                      int32                        `xml:"mtu"`
}

type virtualEdgeRouteRibItem struct {
	AnnouncementTarget       string                       `xml:"announcementTarget,omitempty"`
	FilteredReason           string                       `xml:"filteredReason,omitempty"`
	Ipv4DestinationCidrBlock string                       `xml:"ipv4DestinationCidrBlock,omitempty"`
	Ipv6DestinationCidrBlock string                       `xml:"ipv6DestinationCidrBlock,omitempty"`
	Origin                   string                       `xml:"origin,omitempty"`
	TargetType               string                       `xml:"targetType,omitempty"`
	Targets                  []virtualEdgeRouteTargetItem `xml:"targetSet>item"`
	Mtu                      int32                        `xml:"mtu"`
	RoutePreference          int32                        `xml:"routePreference"`
	Filtered                 bool                         `xml:"filtered"`
}

type virtualEdgePeerItem struct {
	OwnerID                             string                 `xml:"ownerId,omitempty"`
	AvailabilityZone                    string                 `xml:"availabilityZone,omitempty"`
	AvailabilityZoneID                  string                 `xml:"availabilityZoneId,omitempty"`
	Ipv4PeerAddressRange                string                 `xml:"ipv4PeerAddressRange,omitempty"`
	Ipv6PeerAddressRange                string                 `xml:"ipv6PeerAddressRange,omitempty"`
	RouteServerEndpoint                 string                 `xml:"routeServerEndpoint,omitempty"`
	SecondarySubnetID                   string                 `xml:"secondarySubnetId,omitempty"`
	State                               string                 `xml:"state,omitempty"`
	PeerArn                             string                 `xml:"virtualEdgeNetworkRouteServerPeerArn,omitempty"`
	VirtualEdgeNetworkRouteServerPeerID string                 `xml:"virtualEdgeNetworkRouteServerPeerId,omitempty"`
	BgpOptions                          virtualEdgePeerBgpItem `xml:"bgpOptions"`
	TagSet                              []simpleTagItem        `xml:"tagSet>item"`
	AmazonSideAsn                       int64                  `xml:"amazonSideAsn"`
}

type virtualEdgePeerBgpItem struct {
	BfdConfiguration      *virtualEdgePeerBfdItem `xml:"bfdConfiguration,omitempty"`
	PeerLivenessDetection string                  `xml:"peerLivenessDetection,omitempty"`
	PeerAsn               int64                   `xml:"peerAsn"`
}

type virtualEdgePeerBfdItem struct {
	Duration   int32 `xml:"duration"`
	Multiplier int32 `xml:"multiplier"`
}

func (h *Handler) toVirtualEdgePeerItem(p *VirtualEdgeRouteServerPeer) virtualEdgePeerItem {
	item := virtualEdgePeerItem{
		BgpOptions:    virtualEdgePeerBgpItem{PeerAsn: p.PeerAsn, PeerLivenessDetection: p.PeerLivenessDetection},
		AmazonSideAsn: p.AmazonSideAsn, AvailabilityZone: p.AvailabilityZone, AvailabilityZoneID: p.AvailabilityZoneID,
		Ipv4PeerAddressRange: p.Ipv4PeerAddressRange, Ipv6PeerAddressRange: p.Ipv6PeerAddressRange,
		OwnerID: p.OwnerID, RouteServerEndpoint: p.RouteServerEndpoint, SecondarySubnetID: p.SecondarySubnetID,
		State: p.State, TagSet: tagItemsFromMap(h.Backend.TagsForResource(p.ID)),
		PeerArn: p.Arn, VirtualEdgeNetworkRouteServerPeerID: p.ID,
	}

	if p.PeerLivenessDetection == vengLivenessBFD {
		item.BgpOptions.BfdConfiguration = &virtualEdgePeerBfdItem{Duration: p.BfdDuration, Multiplier: p.BfdMultiplier}
	}

	return item
}

// ---- wire responses ----

type createVirtualEdgeNetworkGatewayResponse struct {
	XMLName                   xml.Name               `xml:"CreateVirtualEdgeNetworkGatewayResponse"`
	Xmlns                     string                 `xml:"xmlns,attr"`
	RequestID                 string                 `xml:"requestId"`
	ClientToken               string                 `xml:"clientToken,omitempty"`
	VirtualEdgeNetworkGateway virtualEdgeGatewayItem `xml:"virtualEdgeNetworkGateway"`
}

type deleteVirtualEdgeNetworkGatewayResponse struct {
	XMLName                   xml.Name               `xml:"DeleteVirtualEdgeNetworkGatewayResponse"`
	Xmlns                     string                 `xml:"xmlns,attr"`
	RequestID                 string                 `xml:"requestId"`
	ClientToken               string                 `xml:"clientToken,omitempty"`
	VirtualEdgeNetworkGateway virtualEdgeGatewayItem `xml:"virtualEdgeNetworkGateway"`
}

type describeVirtualEdgeNetworkGatewaysResponse struct {
	XMLName   xml.Name                 `xml:"DescribeVirtualEdgeNetworkGatewaysResponse"`
	Xmlns     string                   `xml:"xmlns,attr"`
	RequestID string                   `xml:"requestId"`
	NextToken string                   `xml:"nextToken,omitempty"`
	Gateways  []virtualEdgeGatewayItem `xml:"virtualEdgeNetworkGatewaySet>item"`
}

type createVirtualEdgeAllowedAdvertisementResponse struct {
	XMLName       xml.Name                            `xml:"CreateVirtualEdgeNetworkGatewayAllowedAdvertisementResponse"`
	Xmlns         string                              `xml:"xmlns,attr"`
	RequestID     string                              `xml:"requestId"`
	Advertisement virtualEdgeAllowedAdvertisementItem `xml:"virtualEdgeNetworkGatewayAllowedAdvertisement"`
}

type deleteVirtualEdgeAllowedAdvertisementResponse struct {
	XMLName       xml.Name                            `xml:"DeleteVirtualEdgeNetworkGatewayAllowedAdvertisementResponse"`
	Xmlns         string                              `xml:"xmlns,attr"`
	RequestID     string                              `xml:"requestId"`
	Advertisement virtualEdgeAllowedAdvertisementItem `xml:"virtualEdgeNetworkGatewayAllowedAdvertisement"`
}

type describeVirtualEdgeAllowedAdvertisementsResponse struct {
	XMLName xml.Name `xml:"DescribeVirtualEdgeNetworkGatewayAllowedAdvertisementsResponse"`

	Xmlns          string                                `xml:"xmlns,attr"`
	RequestID      string                                `xml:"requestId"`
	NextToken      string                                `xml:"nextToken,omitempty"`
	Advertisements []virtualEdgeAllowedAdvertisementItem `xml:"virtualEdgeNetworkGatewayAllowedAdvertisementSet>item"`
}

type createVirtualEdgeRouteTableResponse struct {
	XMLName     xml.Name                  `xml:"CreateVirtualEdgeNetworkGatewayRouteTableResponse"`
	Xmlns       string                    `xml:"xmlns,attr"`
	RequestID   string                    `xml:"requestId"`
	ClientToken string                    `xml:"clientToken,omitempty"`
	RouteTable  virtualEdgeRouteTableItem `xml:"virtualEdgeNetworkGatewayRouteTable"`
}

type deleteVirtualEdgeRouteTableResponse struct {
	XMLName     xml.Name                  `xml:"DeleteVirtualEdgeNetworkGatewayRouteTableResponse"`
	Xmlns       string                    `xml:"xmlns,attr"`
	RequestID   string                    `xml:"requestId"`
	ClientToken string                    `xml:"clientToken,omitempty"`
	RouteTable  virtualEdgeRouteTableItem `xml:"virtualEdgeNetworkGatewayRouteTable"`
}

type describeVirtualEdgeRouteTablesResponse struct {
	XMLName     xml.Name                    `xml:"DescribeVirtualEdgeNetworkGatewayRouteTablesResponse"`
	Xmlns       string                      `xml:"xmlns,attr"`
	RequestID   string                      `xml:"requestId"`
	NextToken   string                      `xml:"nextToken,omitempty"`
	RouteTables []virtualEdgeRouteTableItem `xml:"virtualEdgeNetworkGatewayRouteTableSet>item"`
}

type createVirtualEdgeRouteTableAssociationResponse struct {
	XMLName     xml.Name                             `xml:"CreateVirtualEdgeNetworkGatewayRouteTableAssociationResponse"`
	Xmlns       string                               `xml:"xmlns,attr"`
	RequestID   string                               `xml:"requestId"`
	ClientToken string                               `xml:"clientToken,omitempty"`
	Association virtualEdgeRouteTableAssociationItem `xml:"virtualEdgeNetworkGatewayRouteTableAssociation"`
}

type deleteVirtualEdgeRouteTableAssociationResponse struct {
	XMLName     xml.Name                             `xml:"DeleteVirtualEdgeNetworkGatewayRouteTableAssociationResponse"`
	Xmlns       string                               `xml:"xmlns,attr"`
	RequestID   string                               `xml:"requestId"`
	ClientToken string                               `xml:"clientToken,omitempty"`
	Association virtualEdgeRouteTableAssociationItem `xml:"virtualEdgeNetworkGatewayRouteTableAssociation"`
}

type describeVirtualEdgeRouteTableAssociationsResponse struct {
	XMLName xml.Name `xml:"DescribeVirtualEdgeNetworkGatewayRouteTableAssociationsResponse"`

	Xmlns        string                                 `xml:"xmlns,attr"`
	RequestID    string                                 `xml:"requestId"`
	NextToken    string                                 `xml:"nextToken,omitempty"`
	Associations []virtualEdgeRouteTableAssociationItem `xml:"virtualEdgeNetworkGatewayRouteTableAssociationSet>item"`
}

type createVirtualEdgeRoutesResponse struct {
	XMLName   xml.Name               `xml:"CreateVirtualEdgeNetworkGatewayRoutesResponse"`
	Xmlns     string                 `xml:"xmlns,attr"`
	RequestID string                 `xml:"requestId"`
	Routes    []virtualEdgeRouteItem `xml:"virtualEdgeNetworkGatewayRouteSet>item"`
}

type deleteVirtualEdgeRoutesResponse struct {
	XMLName   xml.Name               `xml:"DeleteVirtualEdgeNetworkGatewayRoutesResponse"`
	Xmlns     string                 `xml:"xmlns,attr"`
	RequestID string                 `xml:"requestId"`
	Routes    []virtualEdgeRouteItem `xml:"virtualEdgeNetworkGatewayRouteSet>item"`
}

type describeVirtualEdgeRoutesResponse struct {
	XMLName   xml.Name               `xml:"DescribeVirtualEdgeNetworkGatewayRoutesResponse"`
	Xmlns     string                 `xml:"xmlns,attr"`
	RequestID string                 `xml:"requestId"`
	NextToken string                 `xml:"nextToken,omitempty"`
	Routes    []virtualEdgeRouteItem `xml:"virtualEdgeNetworkGatewayRouteSet>item"`
}

type describeVirtualEdgeRouteTableRibResponse struct {
	XMLName   xml.Name                  `xml:"DescribeVirtualEdgeNetworkGatewayRouteTableRibResponse"`
	Xmlns     string                    `xml:"xmlns,attr"`
	RequestID string                    `xml:"requestId"`
	NextToken string                    `xml:"nextToken,omitempty"`
	Routes    []virtualEdgeRouteRibItem `xml:"virtualEdgeNetworkGatewayRouteSet>item"`
}

type describeVirtualEdgeRouteTableFibResponse struct {
	XMLName   xml.Name                  `xml:"DescribeVirtualEdgeNetworkGatewayRouteTableFibResponse"`
	Xmlns     string                    `xml:"xmlns,attr"`
	RequestID string                    `xml:"requestId"`
	NextToken string                    `xml:"nextToken,omitempty"`
	Routes    []virtualEdgeRouteFibItem `xml:"virtualEdgeNetworkGatewayRouteSet>item"`
}

type createVirtualEdgeRouteServerPeerResponse struct {
	XMLName     xml.Name            `xml:"CreateVirtualEdgeNetworkRouteServerPeerResponse"`
	Xmlns       string              `xml:"xmlns,attr"`
	RequestID   string              `xml:"requestId"`
	ClientToken string              `xml:"clientToken,omitempty"`
	Peer        virtualEdgePeerItem `xml:"virtualEdgeNetworkRouteServerPeer"`
}

type deleteVirtualEdgeRouteServerPeerResponse struct {
	XMLName     xml.Name            `xml:"DeleteVirtualEdgeNetworkRouteServerPeerResponse"`
	Xmlns       string              `xml:"xmlns,attr"`
	RequestID   string              `xml:"requestId"`
	ClientToken string              `xml:"clientToken,omitempty"`
	Peer        virtualEdgePeerItem `xml:"virtualEdgeNetworkRouteServerPeer"`
}

type describeVirtualEdgeRouteServerPeersResponse struct {
	XMLName   xml.Name              `xml:"DescribeVirtualEdgeNetworkRouteServerPeersResponse"`
	Xmlns     string                `xml:"xmlns,attr"`
	RequestID string                `xml:"requestId"`
	NextToken string                `xml:"nextToken,omitempty"`
	Peers     []virtualEdgePeerItem `xml:"virtualEdgeNetworkRouteServerPeerSet>item"`
}

// ---- handlers ----

func (h *Handler) handleCreateVirtualEdgeNetworkGateway(vals url.Values, reqID string) (any, error) {
	g, err := h.Backend.CreateVirtualEdgeNetworkGateway(
		vals.Get("SecondaryNetworkId"), vals.Get("ClientToken"),
		parseTagSpecification(vals, "virtual-edge-network-gateway"),
	)
	if err != nil {
		return nil, err
	}

	return &createVirtualEdgeNetworkGatewayResponse{
		Xmlns: ec2XMLNS, RequestID: reqID, ClientToken: g.ClientToken,
		VirtualEdgeNetworkGateway: h.toVirtualEdgeGatewayItem(g),
	}, nil
}

func (h *Handler) handleDeleteVirtualEdgeNetworkGateway(vals url.Values, reqID string) (any, error) {
	id := vals.Get("VirtualEdgeNetworkGatewayId")
	tags := h.Backend.TagsForResource(id)

	g, err := h.Backend.DeleteVirtualEdgeNetworkGateway(id)
	if err != nil {
		return nil, err
	}

	item := h.toVirtualEdgeGatewayItem(g)
	item.TagSet = tagItemsFromMap(tags)

	return &deleteVirtualEdgeNetworkGatewayResponse{
		Xmlns: ec2XMLNS, RequestID: reqID, ClientToken: vals.Get("ClientToken"), VirtualEdgeNetworkGateway: item,
	}, nil
}

func (h *Handler) handleDescribeVirtualEdgeNetworkGateways(vals url.Values, reqID string) (any, error) {
	gws, err := h.Backend.DescribeVirtualEdgeNetworkGateways(parseMemberList(vals, "VirtualEdgeNetworkGatewayId"))
	if err != nil {
		return nil, err
	}

	resp := &describeVirtualEdgeNetworkGatewaysResponse{Xmlns: ec2XMLNS, RequestID: reqID}
	for i := range gws {
		resp.Gateways = append(resp.Gateways, h.toVirtualEdgeGatewayItem(&gws[i]))
	}

	return finishPagedFiltered(vals, resp)
}

func parseInt64Field(vals url.Values, key string) (*int64, error) {
	raw := vals.Get(key)
	if raw == "" {
		return nil, nil //nolint:nilnil // absent optional value
	}

	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid %s %q", ErrInvalidParameter, key, raw)
	}

	return &n, nil
}

func parseBoolField(vals url.Values, key string) (*bool, error) {
	raw := vals.Get(key)
	if raw == "" {
		return nil, nil //nolint:nilnil // absent optional value
	}

	v, err := strconv.ParseBool(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid %s %q", ErrInvalidParameter, key, raw)
	}

	return &v, nil
}

func (h *Handler) handleCreateVirtualEdgeAllowedAdvertisement(vals url.Values, reqID string) (any, error) {
	v4len, err := parseInt32Field(vals, "Ipv4NetmaskLength")
	if err != nil {
		return nil, err
	}

	v6len, err := parseInt32Field(vals, "Ipv6NetmaskLength")
	if err != nil {
		return nil, err
	}

	adv, err := h.Backend.CreateVirtualEdgeNetworkGatewayAllowedAdvertisement(VirtualEdgeAllowedAdvertisementSpec{
		GatewayID: vals.Get("VirtualEdgeNetworkGatewayId"), IpamPoolID: vals.Get("IpamPoolId"),
		Ipv4CidrBlock: vals.Get("Ipv4CidrBlock"), Ipv6CidrBlock: vals.Get("Ipv6CidrBlock"),
		Ipv4NetmaskLength: v4len, Ipv6NetmaskLength: v6len, Types: parseMemberList(vals, "Type"),
	})
	if err != nil {
		return nil, err
	}

	return &createVirtualEdgeAllowedAdvertisementResponse{
		Xmlns: ec2XMLNS, RequestID: reqID,
		Advertisement: toVirtualEdgeAllowedAdvertisementItem(*adv),
	}, nil
}

func (h *Handler) handleDeleteVirtualEdgeAllowedAdvertisement(vals url.Values, reqID string) (any, error) {
	adv, err := h.Backend.DeleteVirtualEdgeNetworkGatewayAllowedAdvertisement(
		vals.Get("VirtualEdgeNetworkGatewayId"), vals.Get("Ipv4CidrBlock"), vals.Get("Ipv6CidrBlock"),
	)
	if err != nil {
		return nil, err
	}

	return &deleteVirtualEdgeAllowedAdvertisementResponse{
		Xmlns: ec2XMLNS, RequestID: reqID,
		Advertisement: toVirtualEdgeAllowedAdvertisementItem(*adv),
	}, nil
}

func (h *Handler) handleDescribeVirtualEdgeAllowedAdvertisements(vals url.Values, reqID string) (any, error) {
	resp := &describeVirtualEdgeAllowedAdvertisementsResponse{Xmlns: ec2XMLNS, RequestID: reqID}
	for _, a := range h.Backend.DescribeVirtualEdgeNetworkGatewayAllowedAdvertisements() {
		resp.Advertisements = append(
			resp.Advertisements, toVirtualEdgeAllowedAdvertisementItem(a),
		)
	}

	return finishPagedFiltered(vals, resp)
}

func (h *Handler) handleCreateVirtualEdgeRouteTable(vals url.Values, reqID string) (any, error) {
	rt, err := h.Backend.CreateVirtualEdgeNetworkGatewayRouteTable(
		vals.Get("VirtualEdgeNetworkGatewayId"), vals.Get("AddressType"), vals.Get("ClientToken"),
		parseTagSpecification(vals, "virtual-edge-network-gateway-route-table"),
	)
	if err != nil {
		return nil, err
	}

	return &createVirtualEdgeRouteTableResponse{
		Xmlns: ec2XMLNS, RequestID: reqID, ClientToken: rt.ClientToken,
		RouteTable: h.toVirtualEdgeRouteTableItem(rt),
	}, nil
}

func (h *Handler) handleDeleteVirtualEdgeRouteTable(vals url.Values, reqID string) (any, error) {
	id := vals.Get("VirtualEdgeNetworkGatewayRouteTableId")
	tags := h.Backend.TagsForResource(id)

	rt, err := h.Backend.DeleteVirtualEdgeNetworkGatewayRouteTable(id)
	if err != nil {
		return nil, err
	}

	item := h.toVirtualEdgeRouteTableItem(rt)
	item.TagSet = tagItemsFromMap(tags)

	return &deleteVirtualEdgeRouteTableResponse{
		Xmlns: ec2XMLNS, RequestID: reqID, ClientToken: vals.Get("ClientToken"),
		RouteTable: item,
	}, nil
}

func (h *Handler) handleDescribeVirtualEdgeRouteTables(vals url.Values, reqID string) (any, error) {
	rts, err := h.Backend.DescribeVirtualEdgeNetworkGatewayRouteTables(
		parseMemberList(vals, "VirtualEdgeNetworkGatewayRouteTableId"),
	)
	if err != nil {
		return nil, err
	}

	resp := &describeVirtualEdgeRouteTablesResponse{Xmlns: ec2XMLNS, RequestID: reqID}
	for i := range rts {
		resp.RouteTables = append(
			resp.RouteTables, h.toVirtualEdgeRouteTableItem(&rts[i]),
		)
	}

	return finishPagedFiltered(vals, resp)
}

func (h *Handler) handleCreateVirtualEdgeRouteTableAssociation(vals url.Values, reqID string) (any, error) {
	maxLen, err := parseOptionalInt32Key(vals, "BgpOptions.RouteFilter.MaxPrefixLength")
	if err != nil {
		return nil, err
	}

	propagate, err := parseBoolField(vals, "BgpOptions.RoutePropagationEnabled")
	if err != nil {
		return nil, err
	}

	a, err := h.Backend.CreateVirtualEdgeNetworkGatewayRouteTableAssociation(VirtualEdgeAssociationSpec{
		RouteTableID: vals.Get(
			"VirtualEdgeNetworkGatewayRouteTableId",
		), SecondarySubnetID: vals.Get("SecondarySubnetId"),
		ClientToken: vals.Get("ClientToken"), MaxPrefixLength: maxLen, RoutePropagationEnabled: propagate,
		Tags: parseTagSpecification(vals, "virtual-edge-network-gateway-route-table-association"),
	})
	if err != nil {
		return nil, err
	}

	return &createVirtualEdgeRouteTableAssociationResponse{
		Xmlns: ec2XMLNS, RequestID: reqID, ClientToken: a.ClientToken,
		Association: h.toVirtualEdgeRouteTableAssociationItem(a),
	}, nil
}

func (h *Handler) handleDeleteVirtualEdgeRouteTableAssociation(vals url.Values, reqID string) (any, error) {
	id := vals.Get("VirtualEdgeNetworkGatewayRouteTableAssociationId")
	tags := h.Backend.TagsForResource(id)

	a, err := h.Backend.DeleteVirtualEdgeNetworkGatewayRouteTableAssociation(id)
	if err != nil {
		return nil, err
	}

	item := h.toVirtualEdgeRouteTableAssociationItem(a)
	item.TagSet = tagItemsFromMap(tags)

	return &deleteVirtualEdgeRouteTableAssociationResponse{
		Xmlns: ec2XMLNS, RequestID: reqID, ClientToken: vals.Get("ClientToken"),
		Association: item,
	}, nil
}

func (h *Handler) handleDescribeVirtualEdgeRouteTableAssociations(vals url.Values, reqID string) (any, error) {
	as, err := h.Backend.DescribeVirtualEdgeNetworkGatewayRouteTableAssociations(
		parseMemberList(vals, "VirtualEdgeNetworkGatewayRouteTableAssociationId"),
	)
	if err != nil {
		return nil, err
	}

	resp := &describeVirtualEdgeRouteTableAssociationsResponse{Xmlns: ec2XMLNS, RequestID: reqID}
	for i := range as {
		resp.Associations = append(
			resp.Associations, h.toVirtualEdgeRouteTableAssociationItem(&as[i]),
		)
	}

	return finishPagedFiltered(vals, resp)
}

func parseVirtualEdgeRouteTargets(vals url.Values, prefix string) ([]VirtualEdgeRouteTargetSpec, error) {
	var out []VirtualEdgeRouteTargetSpec

	for j := 1; hasPrefixKey(vals, fmt.Sprintf("%sTarget.%d.", prefix, j)); j++ {
		p := fmt.Sprintf("%sTarget.%d.", prefix, j)

		weight, err := parseOptionalInt32Key(vals, p+"Weight")
		if err != nil {
			return nil, err
		}

		out = append(out, VirtualEdgeRouteTargetSpec{
			Ipv4Address: vals.Get(p + "Ipv4Address"), Ipv6Address: vals.Get(p + "Ipv6Address"),
			SecondaryInterfaceID: vals.Get(p + "SecondaryInterfaceId"),
			SecondarySubnetID:    vals.Get(p + "SecondarySubnetId"), Weight: weight,
		})
	}

	return out, nil
}

func parseVirtualEdgeRouteSpecs(vals url.Values) ([]VirtualEdgeRouteSpec, error) {
	var specs []VirtualEdgeRouteSpec

	for i := 1; hasPrefixKey(vals, fmt.Sprintf("Route.%d.", i)); i++ {
		p := fmt.Sprintf("Route.%d.", i)

		pref, err := parseOptionalInt32Key(vals, p+"RoutePreference")
		if err != nil {
			return nil, err
		}

		targets, err := parseVirtualEdgeRouteTargets(vals, p)
		if err != nil {
			return nil, err
		}

		specs = append(specs, VirtualEdgeRouteSpec{
			Ipv4Destination: vals.Get(
				p + "Ipv4DestinationCidrBlock",
			), Ipv6Destination: vals.Get(p + "Ipv6DestinationCidrBlock"),
			TargetType: vals.Get(p + "TargetType"), RoutePreference: pref,
			ReachabilityScopes: parseMemberList(vals, p+"ReachabilityScope"), Targets: targets,
		})
	}

	return specs, nil
}

func (h *Handler) handleCreateVirtualEdgeRoutes(vals url.Values, reqID string) (any, error) {
	specs, err := parseVirtualEdgeRouteSpecs(vals)
	if err != nil {
		return nil, err
	}

	routes, err := h.Backend.CreateVirtualEdgeNetworkGatewayRoutes(
		vals.Get("VirtualEdgeNetworkGatewayRouteTableId"),
		specs,
	)
	if err != nil {
		return nil, err
	}

	return &createVirtualEdgeRoutesResponse{
		Xmlns: ec2XMLNS, RequestID: reqID, Routes: toVirtualEdgeRouteItems(routes),
	}, nil
}

func (h *Handler) handleDeleteVirtualEdgeRoutes(vals url.Values, reqID string) (any, error) {
	routes, err := h.Backend.DeleteVirtualEdgeNetworkGatewayRoutes(
		vals.Get("VirtualEdgeNetworkGatewayRouteTableId"),
		parseMemberList(vals, "Ipv4DestinationCidrBlock"), parseMemberList(vals, "Ipv6DestinationCidrBlock"),
	)
	if err != nil {
		return nil, err
	}

	return &deleteVirtualEdgeRoutesResponse{
		Xmlns: ec2XMLNS, RequestID: reqID, Routes: toVirtualEdgeRouteItems(routes),
	}, nil
}

func (h *Handler) handleDescribeVirtualEdgeRoutes(vals url.Values, reqID string) (any, error) {
	resp := &describeVirtualEdgeRoutesResponse{
		Xmlns: ec2XMLNS, RequestID: reqID,
		Routes: toVirtualEdgeRouteItems(h.Backend.DescribeVirtualEdgeNetworkGatewayRoutes()),
	}

	return finishPagedFiltered(vals, resp)
}

func (h *Handler) handleDescribeVirtualEdgeRouteTableRib(vals url.Values, reqID string) (any, error) {
	rib, err := h.Backend.DescribeVirtualEdgeNetworkGatewayRouteTableRib(
		vals.Get("VirtualEdgeNetworkGatewayRouteTableId"),
	)
	if err != nil {
		return nil, err
	}

	resp := &describeVirtualEdgeRouteTableRibResponse{Xmlns: ec2XMLNS, RequestID: reqID}
	for _, e := range rib {
		resp.Routes = append(resp.Routes, virtualEdgeRouteRibItem{
			AnnouncementTarget: e.AnnouncementTarget, Filtered: e.Filtered, FilteredReason: e.FilteredReason,
			Ipv4DestinationCidrBlock: e.Ipv4DestinationCidrBlock, Ipv6DestinationCidrBlock: e.Ipv6DestinationCidrBlock,
			Mtu: e.Mtu, Origin: e.Origin, RoutePreference: e.RoutePreference, TargetType: e.TargetType,
			Targets: toVirtualEdgeRouteTargetItems(e.Targets),
		})
	}

	return finishPagedFiltered(vals, resp)
}

func (h *Handler) handleDescribeVirtualEdgeRouteTableFib(vals url.Values, reqID string) (any, error) {
	fib, err := h.Backend.DescribeVirtualEdgeNetworkGatewayRouteTableFib(
		vals.Get("VirtualEdgeNetworkGatewayRouteTableId"),
	)
	if err != nil {
		return nil, err
	}

	resp := &describeVirtualEdgeRouteTableFibResponse{Xmlns: ec2XMLNS, RequestID: reqID}
	for _, r := range fib {
		resp.Routes = append(resp.Routes, virtualEdgeRouteFibItem{
			Ipv4DestinationCidrBlock: r.Ipv4DestinationCidrBlock, Ipv6DestinationCidrBlock: r.Ipv6DestinationCidrBlock,
			Mtu: r.Mtu, TargetType: r.TargetType, Targets: toVirtualEdgeRouteTargetItems(r.Targets),
		})
	}

	return finishPagedFiltered(vals, resp)
}

func (h *Handler) handleCreateVirtualEdgeRouteServerPeer(vals url.Values, reqID string) (any, error) {
	spec, err := parseVirtualEdgePeerSpec(vals)
	if err != nil {
		return nil, err
	}

	p, err := h.Backend.CreateVirtualEdgeNetworkRouteServerPeer(spec)
	if err != nil {
		return nil, err
	}

	return &createVirtualEdgeRouteServerPeerResponse{
		Xmlns: ec2XMLNS, RequestID: reqID, ClientToken: p.ClientToken, Peer: h.toVirtualEdgePeerItem(p),
	}, nil
}

func parseVirtualEdgePeerSpec(vals url.Values) (VirtualEdgeRouteServerPeerSpec, error) {
	spec := VirtualEdgeRouteServerPeerSpec{
		SecondarySubnetID: vals.Get("SecondarySubnetId"), RouteServerEndpoint: vals.Get("RouteServerEndpoint"),
		Ipv4PeerAddressRange: vals.Get("Ipv4PeerAddressRange"), Ipv6PeerAddressRange: vals.Get("Ipv6PeerAddressRange"),
		PeerLivenessDetection: vals.Get("BgpOptions.PeerLivenessDetection"), ClientToken: vals.Get("ClientToken"),
		Tags: parseTagSpecification(vals, "virtual-edge-network-route-server-peer"),
	}

	var err error

	if spec.AmazonSideAsn, err = parseInt64Field(vals, "AmazonSideAsn"); err != nil {
		return spec, err
	}

	if spec.PeerAsn, err = parseInt64Field(vals, "BgpOptions.PeerAsn"); err != nil {
		return spec, err
	}

	if spec.BfdDuration, err = parseOptionalInt32Key(vals, "BgpOptions.BfdConfiguration.Duration"); err != nil {
		return spec, err
	}

	spec.BfdMultiplier, err = parseOptionalInt32Key(vals, "BgpOptions.BfdConfiguration.Multiplier")

	return spec, err
}

func (h *Handler) handleDeleteVirtualEdgeRouteServerPeer(vals url.Values, reqID string) (any, error) {
	id := vals.Get("VirtualEdgeNetworkRouteServerPeerId")
	tags := h.Backend.TagsForResource(id)

	p, err := h.Backend.DeleteVirtualEdgeNetworkRouteServerPeer(id)
	if err != nil {
		return nil, err
	}

	item := h.toVirtualEdgePeerItem(p)
	item.TagSet = tagItemsFromMap(tags)

	return &deleteVirtualEdgeRouteServerPeerResponse{
		Xmlns: ec2XMLNS, RequestID: reqID, ClientToken: vals.Get("ClientToken"), Peer: item,
	}, nil
}

func (h *Handler) handleDescribeVirtualEdgeRouteServerPeers(vals url.Values, reqID string) (any, error) {
	ps, err := h.Backend.DescribeVirtualEdgeNetworkRouteServerPeers(
		parseMemberList(vals, "VirtualEdgeNetworkRouteServerPeerId"),
	)
	if err != nil {
		return nil, err
	}

	resp := &describeVirtualEdgeRouteServerPeersResponse{Xmlns: ec2XMLNS, RequestID: reqID}
	for i := range ps {
		resp.Peers = append(
			resp.Peers,
			h.toVirtualEdgePeerItem(&ps[i]),
		)
	}

	return finishPagedFiltered(vals, resp)
}
