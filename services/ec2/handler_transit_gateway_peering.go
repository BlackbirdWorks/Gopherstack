package ec2

import (
	"encoding/xml"
	"net/url"
	"strconv"
	"time"
)

type createTransitGatewayPeeringAttachmentResponse struct {
	XMLName                         xml.Name                 `xml:"CreateTransitGatewayPeeringAttachmentResponse"`
	RequestID                       string                   `xml:"requestId"`
	TransitGatewayPeeringAttachment tgwPeeringAttachmentItem `xml:"transitGatewayPeeringAttachment"`
}

type describeTransitGatewayPeeringAttachmentsResponse struct {
	XMLName                          xml.Name `xml:"DescribeTransitGatewayPeeringAttachmentsResponse"`
	RequestID                        string   `xml:"requestId"`
	NextToken                        string   `xml:"nextToken,omitempty"`
	TransitGatewayPeeringAttachments struct {
		Items []tgwPeeringAttachmentItem `xml:"item"`
	} `xml:"transitGatewayPeeringAttachments"`
}

type tgwConnectItem struct {
	CreationTime                        string                 `xml:"creationTime,omitempty"`
	TransitGatewayAttachmentID          string                 `xml:"transitGatewayAttachmentId"`
	TransportTransitGatewayAttachmentID string                 `xml:"transportTransitGatewayAttachmentId"`
	TransitGatewayID                    string                 `xml:"transitGatewayId"`
	State                               string                 `xml:"state"`
	Options                             *tgwConnectOptionsItem `xml:"options,omitempty"`
	TagSet                              []simpleTagItem        `xml:"tagSet>item"`
}

type tgwConnectOptionsItem struct {
	Protocol string `xml:"protocol,omitempty"`
}

type createTransitGatewayConnectResponse struct {
	XMLName               xml.Name       `xml:"CreateTransitGatewayConnectResponse"`
	RequestID             string         `xml:"requestId"`
	TransitGatewayConnect tgwConnectItem `xml:"transitGatewayConnect"`
}

// describeTransitGatewayConnectsResponse's wrapper key is
// "transitGatewayConnectSet" (ec2@v1.319.1 deserializers.go,
// awsEc2query_deserializeOpDocumentDescribeTransitGatewayConnectsOutput) -
// not "transitGatewayConnects", which the real deserializer never matches,
// so a real client always saw an empty TransitGatewayConnects slice.
type describeTransitGatewayConnectsResponse struct {
	XMLName                xml.Name `xml:"DescribeTransitGatewayConnectsResponse"`
	RequestID              string   `xml:"requestId"`
	NextToken              string   `xml:"nextToken,omitempty"`
	TransitGatewayConnects struct {
		Items []tgwConnectItem `xml:"item"`
	} `xml:"transitGatewayConnectSet"`
}

// tgwBgpConfigurationItem mirrors TransitGatewayAttachmentBgpConfiguration
// (ec2@v1.329.0 deserializers.go,
// awsEc2query_deserializeDocumentTransitGatewayAttachmentBgpConfiguration).
// terraform-provider-aws's finder (internal/service/ec2/find.go,
// findTransitGatewayConnectPeer) requires at least one of these on the
// wire, or it treats an otherwise-available peer as not found.
type tgwBgpConfigurationItem struct {
	BgpStatus             string `xml:"bgpStatus,omitempty"`
	PeerAddress           string `xml:"peerAddress,omitempty"`
	TransitGatewayAddress string `xml:"transitGatewayAddress,omitempty"`
	PeerAsn               int64  `xml:"peerAsn,omitempty"`
	TransitGatewayAsn     int64  `xml:"transitGatewayAsn,omitempty"`
}

// tgwConnectPeerConfigurationItem mirrors the real
// TransitGatewayConnectPeerConfiguration wire shape: PeerAddress and
// InsideCidrBlocks nest under connectPeerConfiguration, not flat top-level
// fields (ec2@v1.319.1 deserializers.go,
// awsEc2query_deserializeDocumentTransitGatewayConnectPeerConfiguration).
type tgwConnectPeerConfigurationItem struct {
	PeerAddress           string                    `xml:"peerAddress,omitempty"`
	TransitGatewayAddress string                    `xml:"transitGatewayAddress,omitempty"`
	InsideCidrBlocks      []string                  `xml:"insideCidrBlocks>item,omitempty"`
	BgpConfigurations     []tgwBgpConfigurationItem `xml:"bgpConfigurations>item,omitempty"`
}

type tgwConnectPeerItem struct {
	TransitGatewayConnectPeerID string                          `xml:"transitGatewayConnectPeerId"`
	TransitGatewayAttachmentID  string                          `xml:"transitGatewayAttachmentId"`
	State                       string                          `xml:"state"`
	ConnectPeerConfiguration    tgwConnectPeerConfigurationItem `xml:"connectPeerConfiguration"`
	TagSet                      []simpleTagItem                 `xml:"tagSet>item"`
}

type createTransitGatewayConnectPeerResponse struct {
	XMLName                   xml.Name           `xml:"CreateTransitGatewayConnectPeerResponse"`
	RequestID                 string             `xml:"requestId"`
	TransitGatewayConnectPeer tgwConnectPeerItem `xml:"transitGatewayConnectPeer"`
}

// describeTransitGatewayConnectPeersResponse's wrapper key is
// "transitGatewayConnectPeerSet" (ec2@v1.319.1 deserializers.go,
// awsEc2query_deserializeOpDocumentDescribeTransitGatewayConnectPeersOutput)
// - not "transitGatewayConnectPeers", which the real deserializer never
// matches, so a real client always saw an empty TransitGatewayConnectPeers
// slice.
type describeTransitGatewayConnectPeersResponse struct {
	XMLName                    xml.Name `xml:"DescribeTransitGatewayConnectPeersResponse"`
	RequestID                  string   `xml:"requestId"`
	NextToken                  string   `xml:"nextToken,omitempty"`
	TransitGatewayConnectPeers struct {
		Items []tgwConnectPeerItem `xml:"item"`
	} `xml:"transitGatewayConnectPeerSet"`
}

type tgwPrefixListRefAttachmentItem struct {
	TransitGatewayAttachmentID string `xml:"transitGatewayAttachmentId,omitempty"`
}

type tgwPrefixListRefItem struct {
	TransitGatewayAttachment   *tgwPrefixListRefAttachmentItem `xml:"transitGatewayAttachment,omitempty"`
	PrefixListID               string                          `xml:"prefixListId"`
	TransitGatewayRouteTableID string                          `xml:"transitGatewayRouteTableId"`
	State                      string                          `xml:"state"`
	Blackhole                  bool                            `xml:"blackhole"`
}

// tgwPrefixListRefToItem converts a backend TGW prefix list reference into its
// XML wire item, nesting the attachment ID under transitGatewayAttachment as
// AWS does, when one is set.

// tgwPrefixListRefToItem converts a backend TGW prefix list reference into its
// XML wire item, nesting the attachment ID under transitGatewayAttachment as
// AWS does, when one is set.
func tgwPrefixListRefToItem(ref *TransitGatewayPrefixListReference) tgwPrefixListRefItem {
	item := tgwPrefixListRefItem{
		PrefixListID:               ref.PrefixListID,
		TransitGatewayRouteTableID: ref.TransitGatewayRouteTableID,
		State:                      ref.State,
		Blackhole:                  ref.Blackhole,
	}

	if ref.TransitGatewayAttachmentID != "" {
		item.TransitGatewayAttachment = &tgwPrefixListRefAttachmentItem{
			TransitGatewayAttachmentID: ref.TransitGatewayAttachmentID,
		}
	}

	return item
}

type createTransitGatewayPrefixListReferenceResponse struct {
	XMLName                           xml.Name             `xml:"CreateTransitGatewayPrefixListReferenceResponse"`
	RequestID                         string               `xml:"requestId"`
	TransitGatewayPrefixListReference tgwPrefixListRefItem `xml:"transitGatewayPrefixListReference"`
}

type getTransitGatewayPrefixListReferencesResponse struct {
	XMLName                              xml.Name `xml:"GetTransitGatewayPrefixListReferencesResponse"`
	RequestID                            string   `xml:"requestId"`
	NextToken                            string   `xml:"nextToken,omitempty"`
	TransitGatewayPrefixListReferenceSet struct {
		Items []tgwPrefixListRefItem `xml:"item"`
	} `xml:"transitGatewayPrefixListReferenceSet"`
}

type verifiedAccessEndpointItem struct {
	VerifiedAccessEndpointID string          `xml:"verifiedAccessEndpointId"`
	VerifiedAccessGroupID    string          `xml:"verifiedAccessGroupId"`
	Status                   string          `xml:"status"`
	Description              string          `xml:"description,omitempty"`
	EndpointType             string          `xml:"endpointType,omitempty"`
	TagSet                   []simpleTagItem `xml:"tagSet>item"`
}

// toVerifiedAccessEndpointItem converts a backend VerifiedAccessEndpoint
// into its wire item, including any tags applied via the shared CreateTags
// op.
func (h *Handler) toVerifiedAccessEndpointItem(ep *VerifiedAccessEndpoint) verifiedAccessEndpointItem {
	return verifiedAccessEndpointItem{
		VerifiedAccessEndpointID: ep.VerifiedAccessEndpointID,
		VerifiedAccessGroupID:    ep.VerifiedAccessGroupID,
		Status:                   ep.Status,
		Description:              ep.Description,
		EndpointType:             ep.EndpointType,
		TagSet:                   tagItemsFromMap(h.Backend.TagsForResource(ep.VerifiedAccessEndpointID)),
	}
}

func toTGWPeeringAttachmentItem(
	att *TransitGatewayPeeringAttachment, tags map[string]string,
) tgwPeeringAttachmentItem {
	item := tgwPeeringAttachmentItem{
		TransitGatewayAttachmentID: att.TransitGatewayAttachmentID,
		RequesterTgwInfo: peeringTgwInfoItem{
			TransitGatewayID: att.RequesterTransitGatewayID,
			OwnerID:          att.RequesterOwnerID,
			Region:           att.RequesterRegion,
		},
		AccepterTgwInfo: peeringTgwInfoItem{
			TransitGatewayID: att.AccepterTransitGatewayID,
			OwnerID:          att.AccepterOwnerID,
			Region:           att.AccepterRegion,
		},
		State:  att.State,
		TagSet: tagItemsFromMap(tags),
	}
	if !att.CreationTime.IsZero() {
		item.CreationTime = att.CreationTime.Format(time.RFC3339)
	}

	if att.RequesterAllowMultipathResilience || att.AccepterAllowMultipathResilience {
		item.Options = &tgwPeeringOptionsItem{
			AccepterAllowMultipathResilience:  att.AccepterAllowMultipathResilience,
			AccepterMultipathResilienceMode:   att.AccepterMultipathResilienceMode,
			DynamicRouting:                    tgwNatValueEnable,
			MultipathResilienceStatus:         peeringMultipathStatus(att),
			RequesterAllowMultipathResilience: att.RequesterAllowMultipathResilience,
			RequesterMultipathResilienceMode:  att.RequesterMultipathResilienceMode,
		}
	}

	return item
}

func (h *Handler) handleCreateTransitGatewayPeeringAttachment(
	vals url.Values,
	reqID string,
) (any, error) {
	tgwID := vals.Get("TransitGatewayId")
	peerTGWID := vals.Get("PeerTransitGatewayId")
	peerAccountID := vals.Get("PeerAccountId")
	peerRegion := vals.Get("PeerRegion")

	att, err := h.Backend.CreateTransitGatewayPeeringAttachment(tgwID, peerTGWID, peerAccountID, peerRegion)
	if err != nil {
		return nil, err
	}

	tags := parseTagSpecification(vals, "transit-gateway-attachment")
	if len(tags) > 0 {
		if err = h.Backend.CreateTags([]string{att.TransitGatewayAttachmentID}, tags); err != nil {
			return nil, err
		}
	}

	return &createTransitGatewayPeeringAttachmentResponse{
		RequestID:                       reqID,
		TransitGatewayPeeringAttachment: toTGWPeeringAttachmentItem(att, tags),
	}, nil
}

func (h *Handler) handleDeleteTransitGatewayPeeringAttachment(
	vals url.Values,
	reqID string,
) (any, error) {
	id := vals.Get("TransitGatewayAttachmentId")
	att, err := h.Backend.DeleteTransitGatewayPeeringAttachment(id)
	if err != nil {
		return nil, err
	}

	return &deleteTransitGatewayPeeringAttachmentResponse{
		RequestID:                       reqID,
		TransitGatewayPeeringAttachment: toTGWPeeringAttachmentItem(att, nil),
	}, nil
}

type deleteTransitGatewayPeeringAttachmentResponse struct {
	XMLName                         xml.Name                 `xml:"DeleteTransitGatewayPeeringAttachmentResponse"`
	RequestID                       string                   `xml:"requestId"`
	TransitGatewayPeeringAttachment tgwPeeringAttachmentItem `xml:"transitGatewayPeeringAttachment"`
}

func (h *Handler) handleDescribeTransitGatewayPeeringAttachments(
	vals url.Values,
	reqID string,
) (any, error) {
	ids := parseMemberList(vals, "TransitGatewayAttachmentIds")
	atts := h.Backend.DescribeTransitGatewayPeeringAttachments(ids)
	atts = applyTGWPeeringAttachmentFilters(atts, parseEC2Filters(vals), h.Backend)

	resp := &describeTransitGatewayPeeringAttachmentsResponse{RequestID: reqID}
	for _, att := range atts {
		resp.TransitGatewayPeeringAttachments.Items = append(
			resp.TransitGatewayPeeringAttachments.Items,
			toTGWPeeringAttachmentItem(att, h.Backend.TagsForResource(att.TransitGatewayAttachmentID)),
		)
	}

	return finishPaged(vals, resp)
}

// ---- TGW Connect handlers ----

func toTGWConnectItem(conn *TransitGatewayConnect, tags map[string]string) tgwConnectItem {
	item := tgwConnectItem{
		TransitGatewayAttachmentID:          conn.TransitGatewayAttachmentID,
		TransportTransitGatewayAttachmentID: conn.TransportTransitGatewayAttachmentID,
		TransitGatewayID:                    conn.TransitGatewayID,
		State:                               conn.State,
		TagSet:                              tagItemsFromMap(tags),
	}
	if conn.Protocol != "" {
		item.Options = &tgwConnectOptionsItem{Protocol: conn.Protocol}
	}
	if !conn.CreationTime.IsZero() {
		item.CreationTime = conn.CreationTime.Format(time.RFC3339)
	}

	return item
}

func (h *Handler) handleCreateTransitGatewayConnect(vals url.Values, reqID string) (any, error) {
	transportID := vals.Get("TransportTransitGatewayAttachmentId")

	// The real CreateTransitGatewayConnectInput has no TransitGatewayId
	// parameter at all (api_op_CreateTransitGatewayConnect.go) - it is
	// derived from the transport attachment. Prefer an explicit
	// TransitGatewayId if a caller sends one (back-compat), otherwise look
	// it up from the transport VPC attachment.
	tgwID := vals.Get("TransitGatewayId")
	if tgwID == "" {
		transportAtts := h.Backend.DescribeTransitGatewayVpcAttachments([]string{transportID})
		if len(transportAtts) == 1 {
			tgwID = transportAtts[0].TransitGatewayID
		}
	}

	conn, err := h.Backend.CreateTransitGatewayConnect(transportID, tgwID)
	if err != nil {
		return nil, err
	}

	tags := parseTagSpecification(vals, "transit-gateway-attachment")
	if len(tags) > 0 {
		if err = h.Backend.CreateTags([]string{conn.TransitGatewayAttachmentID}, tags); err != nil {
			return nil, err
		}
	}

	return &createTransitGatewayConnectResponse{
		RequestID:             reqID,
		TransitGatewayConnect: toTGWConnectItem(conn, tags),
	}, nil
}

func (h *Handler) handleDeleteTransitGatewayConnect(vals url.Values, reqID string) (any, error) {
	id := vals.Get("TransitGatewayAttachmentId")
	conn, err := h.Backend.DeleteTransitGatewayConnect(id)
	if err != nil {
		return nil, err
	}

	return &deleteTransitGatewayConnectResponse{
		RequestID:             reqID,
		TransitGatewayConnect: toTGWConnectItem(conn, nil),
	}, nil
}

type deleteTransitGatewayConnectResponse struct {
	XMLName               xml.Name       `xml:"DeleteTransitGatewayConnectResponse"`
	RequestID             string         `xml:"requestId"`
	TransitGatewayConnect tgwConnectItem `xml:"transitGatewayConnect"`
}

func (h *Handler) handleDescribeTransitGatewayConnects(vals url.Values, reqID string) (any, error) {
	ids := parseMemberList(vals, "TransitGatewayAttachmentIds")
	conns := h.Backend.DescribeTransitGatewayConnects(ids)
	conns = applyTGWConnectFilters(conns, parseEC2Filters(vals))

	resp := &describeTransitGatewayConnectsResponse{RequestID: reqID}
	for _, conn := range conns {
		resp.TransitGatewayConnects.Items = append(
			resp.TransitGatewayConnects.Items,
			toTGWConnectItem(conn, h.Backend.TagsForResource(conn.TransitGatewayAttachmentID)),
		)
	}

	return finishPaged(vals, resp)
}

func toTGWBgpConfigurationItems(configs []TransitGatewayBgpConfiguration) []tgwBgpConfigurationItem {
	items := make([]tgwBgpConfigurationItem, 0, len(configs))
	for _, c := range configs {
		items = append(items, tgwBgpConfigurationItem(c))
	}

	return items
}

func toTGWConnectPeerItem(peer *TransitGatewayConnectPeer, tags map[string]string) tgwConnectPeerItem {
	return tgwConnectPeerItem{
		TransitGatewayConnectPeerID: peer.TransitGatewayConnectPeerID,
		TransitGatewayAttachmentID:  peer.TransitGatewayAttachmentID,
		State:                       peer.State,
		ConnectPeerConfiguration: tgwConnectPeerConfigurationItem{
			PeerAddress:           peer.PeerAddress,
			TransitGatewayAddress: peer.TransitGatewayAddress,
			InsideCidrBlocks:      peer.InsideCidrBlocks,
			BgpConfigurations:     toTGWBgpConfigurationItems(peer.BgpConfigurations),
		},
		TagSet: tagItemsFromMap(tags),
	}
}

func (h *Handler) handleCreateTransitGatewayConnectPeer(vals url.Values, reqID string) (any, error) {
	connectID := vals.Get("TransitGatewayAttachmentId")
	peerAddress := vals.Get("PeerAddress")
	tgwAddress := vals.Get("TransitGatewayAddress")
	insideCidrs := parseMemberList(vals, "InsideCidrBlocks")
	bgpAsn, _ := strconv.ParseInt(vals.Get("BgpOptions.PeerAsn"), 10, 64)

	peer, err := h.Backend.CreateTransitGatewayConnectPeer(connectID, peerAddress, tgwAddress, insideCidrs, bgpAsn)
	if err != nil {
		return nil, err
	}

	tags := parseTagSpecification(vals, "transit-gateway-connect-peer")
	if len(tags) > 0 {
		if err = h.Backend.CreateTags([]string{peer.TransitGatewayConnectPeerID}, tags); err != nil {
			return nil, err
		}
	}

	return &createTransitGatewayConnectPeerResponse{
		RequestID:                 reqID,
		TransitGatewayConnectPeer: toTGWConnectPeerItem(peer, tags),
	}, nil
}

func (h *Handler) handleDeleteTransitGatewayConnectPeer(vals url.Values, reqID string) (any, error) {
	id := vals.Get("TransitGatewayConnectPeerId")
	peer, err := h.Backend.DeleteTransitGatewayConnectPeer(id)
	if err != nil {
		return nil, err
	}

	return &deleteTransitGatewayConnectPeerResponse{
		RequestID:                 reqID,
		TransitGatewayConnectPeer: toTGWConnectPeerItem(peer, nil),
	}, nil
}

type deleteTransitGatewayConnectPeerResponse struct {
	XMLName                   xml.Name           `xml:"DeleteTransitGatewayConnectPeerResponse"`
	RequestID                 string             `xml:"requestId"`
	TransitGatewayConnectPeer tgwConnectPeerItem `xml:"transitGatewayConnectPeer"`
}

func (h *Handler) handleDescribeTransitGatewayConnectPeers(
	vals url.Values,
	reqID string,
) (any, error) {
	ids := parseMemberList(vals, "TransitGatewayConnectPeerIds")
	peers := h.Backend.DescribeTransitGatewayConnectPeers(ids)
	peers = applyTGWConnectPeerFilters(peers, parseEC2Filters(vals))

	resp := &describeTransitGatewayConnectPeersResponse{RequestID: reqID}
	for _, peer := range peers {
		resp.TransitGatewayConnectPeers.Items = append(
			resp.TransitGatewayConnectPeers.Items,
			toTGWConnectPeerItem(peer, h.Backend.TagsForResource(peer.TransitGatewayConnectPeerID)),
		)
	}

	return finishPaged(vals, resp)
}

// ---- TGW PrefixListRef handlers ----

func (h *Handler) handleCreateTransitGatewayPrefixListReference(
	vals url.Values,
	reqID string,
) (any, error) {
	routeTableID := vals.Get("TransitGatewayRouteTableId")
	prefixListID := vals.Get("PrefixListId")
	attachmentID := vals.Get("TransitGatewayAttachmentId")
	blackhole := vals.Get("Blackhole") == ec2BooleanTrue

	ref, err := h.Backend.CreateTransitGatewayPrefixListReference(routeTableID, prefixListID, attachmentID, blackhole)
	if err != nil {
		return nil, err
	}

	return &createTransitGatewayPrefixListReferenceResponse{
		RequestID:                         reqID,
		TransitGatewayPrefixListReference: tgwPrefixListRefToItem(ref),
	}, nil
}

func (h *Handler) handleDeleteTransitGatewayPrefixListReference(
	vals url.Values,
	reqID string,
) (any, error) {
	routeTableID := vals.Get("TransitGatewayRouteTableId")
	prefixListID := vals.Get("PrefixListId")

	ref, err := h.Backend.DeleteTransitGatewayPrefixListReference(routeTableID, prefixListID)
	if err != nil {
		return nil, err
	}

	return &deleteTransitGatewayPrefixListReferenceResponse{
		RequestID:                         reqID,
		TransitGatewayPrefixListReference: tgwPrefixListRefToItem(ref),
	}, nil
}

type deleteTransitGatewayPrefixListReferenceResponse struct {
	XMLName                           xml.Name             `xml:"DeleteTransitGatewayPrefixListReferenceResponse"`
	RequestID                         string               `xml:"requestId"`
	TransitGatewayPrefixListReference tgwPrefixListRefItem `xml:"transitGatewayPrefixListReference"`
}

func (h *Handler) handleGetTransitGatewayPrefixListReferences(
	vals url.Values,
	reqID string,
) (any, error) {
	routeTableID := vals.Get("TransitGatewayRouteTableId")
	refs, err := h.Backend.GetTransitGatewayPrefixListReferences(routeTableID)
	if err != nil {
		return nil, err
	}

	refs = applyTGWPrefixListRefFilters(refs, parseEC2Filters(vals))

	resp := &getTransitGatewayPrefixListReferencesResponse{RequestID: reqID}
	for _, ref := range refs {
		resp.TransitGatewayPrefixListReferenceSet.Items = append(
			resp.TransitGatewayPrefixListReferenceSet.Items,
			tgwPrefixListRefToItem(ref),
		)
	}

	return finishPaged(vals, resp)
}

// ---- VerifiedAccess handlers ----

// registerTransitGatewayPeeringOps registers the TransitGatewayPeering operation handlers.
func registerTransitGatewayPeeringOps(h *Handler, ops map[string]ec2ActionFn) {
	ops["CreateTransitGatewayPeeringAttachment"] = h.handleCreateTransitGatewayPeeringAttachment
	ops["DeleteTransitGatewayPeeringAttachment"] = h.handleDeleteTransitGatewayPeeringAttachment
	ops["DescribeTransitGatewayPeeringAttachments"] = h.handleDescribeTransitGatewayPeeringAttachments
	ops["CreateTransitGatewayConnect"] = h.handleCreateTransitGatewayConnect
	ops["DeleteTransitGatewayConnect"] = h.handleDeleteTransitGatewayConnect
	ops["DescribeTransitGatewayConnects"] = h.handleDescribeTransitGatewayConnects
	ops["CreateTransitGatewayConnectPeer"] = h.handleCreateTransitGatewayConnectPeer
	ops["DeleteTransitGatewayConnectPeer"] = h.handleDeleteTransitGatewayConnectPeer
	ops["DescribeTransitGatewayConnectPeers"] = h.handleDescribeTransitGatewayConnectPeers
	ops["CreateTransitGatewayPrefixListReference"] = h.handleCreateTransitGatewayPrefixListReference
	ops["DeleteTransitGatewayPrefixListReference"] = h.handleDeleteTransitGatewayPrefixListReference
	ops["GetTransitGatewayPrefixListReferences"] = h.handleGetTransitGatewayPrefixListReferences
}

// transitGatewayPeeringSupportedOperations lists the operation names registered by
// registerTransitGatewayPeeringOps, for GetSupportedOperations().
func transitGatewayPeeringSupportedOperations() []string {
	return []string{
		"CreateTransitGatewayPeeringAttachment",
		"DeleteTransitGatewayPeeringAttachment",
		"DescribeTransitGatewayPeeringAttachments",
		"CreateTransitGatewayConnect",
		"DeleteTransitGatewayConnect",
		"DescribeTransitGatewayConnects",
		"CreateTransitGatewayConnectPeer",
		"DeleteTransitGatewayConnectPeer",
		"DescribeTransitGatewayConnectPeers",
		"CreateTransitGatewayPrefixListReference",
		"DeleteTransitGatewayPrefixListReference",
		"GetTransitGatewayPrefixListReferences",
	}
}
