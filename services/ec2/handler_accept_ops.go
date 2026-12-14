package ec2

import (
	"encoding/xml"
	"fmt"
	"net/url"
	"strconv"
)

// ---- XML response types for accept/advertise/allocate operations ----

// acceptAddressTransferResponse reuses addressTransferDetailItem
// (handler_volumes.go), the same real types.AddressTransfer shape
// EnableAddressTransfer/DescribeAddressTransfers already render correctly
// (addressTransferStatus/transferOfferExpirationTimestamp element names,
// ec2@v1.319.1 deserializers.go awsEc2query_deserializeDocumentAddressTransfer)
// -- the previous addressTransferItem here had the same wrapper-key bug that
// struct's own doc comment already fixed for its sibling ops, plus a missing
// publicIp member.
type acceptAddressTransferResponse struct {
	XMLName         xml.Name                  `xml:"AcceptAddressTransferResponse"`
	Xmlns           string                    `xml:"xmlns,attr"`
	RequestID       string                    `xml:"requestId"`
	AddressTransfer addressTransferDetailItem `xml:"addressTransfer"`
}

type capacityReservationItem struct {
	InterruptibleCapacityAllocation *interruptibleAllocationDetail `xml:"interruptibleCapacityAllocation,omitempty"`
	InterruptionInfo                *interruptionInfoItem          `xml:"interruptionInfo,omitempty"`
	CommitmentInfo                  *crCommitmentInfoItem          `xml:"commitmentInfo,omitempty"`
	AdjustmentDetails               *crAdjustmentItem              `xml:"adjustmentDetails,omitempty"`
	CreateDate                      string                         `xml:"createDate,omitempty"`
	StartDate                       string                         `xml:"startDate,omitempty"`
	OriginalStartDate               string                         `xml:"originalStartDate,omitempty"`
	EndDate                         string                         `xml:"endDate,omitempty"`
	EndDateType                     string                         `xml:"endDateType,omitempty"`
	DeliveryPreference              string                         `xml:"deliveryPreference,omitempty"`
	AdjustmentStatus                string                         `xml:"adjustmentStatus,omitempty"`
	CapacityReservationID           string                         `xml:"capacityReservationId"`
	InstanceType                    string                         `xml:"instanceType"`
	AvailabilityZone                string                         `xml:"availabilityZone"`
	OwnedBy                         string                         `xml:"ownerId,omitempty"`
	State                           string                         `xml:"state"`
	InstanceMatchCriteria           string                         `xml:"instanceMatchCriteria,omitempty"`
	Tenancy                         string                         `xml:"tenancy,omitempty"`
	InstancePlatform                string                         `xml:"instancePlatform,omitempty"`
	TagSet                          []simpleTagItem                `xml:"tagSet>item"`
	AvailableInstanceCount          int                            `xml:"availableInstanceCount"`
	TotalInstanceCount              int                            `xml:"totalInstanceCount"`
	Interruptible                   bool                           `xml:"interruptible,omitempty"`
}

// acceptCapacityReservationBillingOwnershipResponse matches the real
// AcceptCapacityReservationBillingOwnershipOutput shape: it has no
// CapacityReservation member at all, only Return
// (ec2@v1.319.1 deserializers.go's
// awsEc2query_deserializeOpDocumentAcceptCapacityReservationBillingOwnershipOutput).
type acceptCapacityReservationBillingOwnershipResponse struct {
	XMLName   xml.Name `xml:"AcceptCapacityReservationBillingOwnershipResponse"`
	Xmlns     string   `xml:"xmlns,attr"`
	RequestID string   `xml:"requestId"`
	Return    bool     `xml:"return"`
}

type acceptReservedInstancesExchangeQuoteResponse struct {
	XMLName    xml.Name `xml:"AcceptReservedInstancesExchangeQuoteResponse"`
	Xmlns      string   `xml:"xmlns,attr"`
	RequestID  string   `xml:"requestId"`
	ExchangeID string   `xml:"exchangeId"`
}

// acceptTransitGatewayMulticastDomainAssociationsResponse mirrors the real
// AcceptTransitGatewayMulticastDomainAssociationsOutput shape: Associations is
// a single types.TransitGatewayMulticastDomainAssociations aggregate (one
// record with a nested Subnets list), not a flat per-subnet item list
// (ec2@v1.329.0 deserializers.go's
// awsEc2query_deserializeOpDocumentAcceptTransitGatewayMulticastDomainAssociationsOutput
// -> awsEc2query_deserializeDocumentTransitGatewayMulticastDomainAssociations).
// Reuses the same tgwMulticastDomainAssociationsAggregate/assocsToAggregate
// this file's sibling AssociateTransitGatewayMulticastDomain already gets
// right (handler_tgw_multicast.go).
type acceptTransitGatewayMulticastDomainAssociationsResponse struct {
	XMLName      xml.Name                                `xml:"AcceptTransitGatewayMulticastDomainAssociationsResponse"`
	Xmlns        string                                  `xml:"xmlns,attr"`
	RequestID    string                                  `xml:"requestId"`
	Associations tgwMulticastDomainAssociationsAggregate `xml:"associations"`
}

type peeringTgwInfoItem struct {
	TransitGatewayID string `xml:"transitGatewayId,omitempty"`
	OwnerID          string `xml:"ownerId,omitempty"`
	Region           string `xml:"region,omitempty"`
}

// tgwPeeringAttachmentItem mirrors the real TransitGatewayPeeringAttachment
// wire shape (ec2@v1.319.1 deserializers.go,
// awsEc2query_deserializeDocumentTransitGatewayPeeringAttachment): the
// requester/accepter transit gateway IDs nest under requesterTgwInfo/
// accepterTgwInfo, not flat top-level fields.
type tgwPeeringAttachmentItem struct {
	Options                    *tgwPeeringOptionsItem `xml:"options,omitempty"`
	RequesterTgwInfo           peeringTgwInfoItem     `xml:"requesterTgwInfo"`
	AccepterTgwInfo            peeringTgwInfoItem     `xml:"accepterTgwInfo"`
	TransitGatewayAttachmentID string                 `xml:"transitGatewayAttachmentId"`
	State                      string                 `xml:"state"`
	CreationTime               string                 `xml:"creationTime,omitempty"`
	TagSet                     []simpleTagItem        `xml:"tagSet>item"`
}

type tgwPeeringOptionsItem struct {
	AccepterMultipathResilienceMode   string `xml:"accepterMultipathResilienceMode,omitempty"`
	DynamicRouting                    string `xml:"dynamicRouting,omitempty"`
	MultipathResilienceStatus         string `xml:"multipathResilienceStatus,omitempty"`
	RequesterMultipathResilienceMode  string `xml:"requesterMultipathResilienceMode,omitempty"`
	AccepterAllowMultipathResilience  bool   `xml:"accepterAllowMultipathResilience"`
	RequesterAllowMultipathResilience bool   `xml:"requesterAllowMultipathResilience"`
}

type acceptTransitGatewayPeeringAttachmentResponse struct {
	XMLName                  xml.Name                 `xml:"AcceptTransitGatewayPeeringAttachmentResponse"`
	Xmlns                    string                   `xml:"xmlns,attr"`
	RequestID                string                   `xml:"requestId"`
	TransitGatewayPeeringAtt tgwPeeringAttachmentItem `xml:"transitGatewayPeeringAttachment"`
}

type tgwVpcAttachmentOptionsItem struct {
	ApplianceModeSupport            string `xml:"applianceModeSupport,omitempty"`
	DNSSupport                      string `xml:"dnsSupport,omitempty"`
	Ipv6Support                     string `xml:"ipv6Support,omitempty"`
	SecurityGroupReferencingSupport string `xml:"securityGroupReferencingSupport,omitempty"`
}

type tgwVpcAttachmentItem struct {
	TransitGatewayAttachmentID string                      `xml:"transitGatewayAttachmentId"`
	TransitGatewayID           string                      `xml:"transitGatewayId,omitempty"`
	VpcID                      string                      `xml:"vpcId,omitempty"`
	State                      string                      `xml:"state"`
	CreationTime               string                      `xml:"creationTime,omitempty"`
	SubnetIDs                  []string                    `xml:"subnetIds>item,omitempty"`
	Options                    tgwVpcAttachmentOptionsItem `xml:"options"`
	TagSet                     []simpleTagItem             `xml:"tagSet>item"`
}

type acceptTransitGatewayVpcAttachmentResponse struct {
	XMLName              xml.Name             `xml:"AcceptTransitGatewayVpcAttachmentResponse"`
	Xmlns                string               `xml:"xmlns,attr"`
	RequestID            string               `xml:"requestId"`
	TransitGatewayVpcAtt tgwVpcAttachmentItem `xml:"transitGatewayVpcAttachment"`
}

type vpcEndpointConnectionItem struct {
	ServiceID     string `xml:"serviceId"`
	VpcEndpointID string `xml:"vpcEndpointId"`
	State         string `xml:"vpcEndpointState"`
}

type vpcEndpointConnectionSet struct {
	Items []vpcEndpointConnectionItem `xml:"item"`
}

type acceptVpcEndpointConnectionsResponse struct {
	XMLName xml.Name `xml:"AcceptVpcEndpointConnectionsResponse"`
	Xmlns   string   `xml:"xmlns,attr"`
	// RequestID is the AWS request identifier.
	RequestID string `xml:"requestId"`
	// Unsuccessful holds items that FAILED to be accepted.
	// On full success this list is empty; the XML element name matches the AWS API.
	Unsuccessful vpcEndpointConnectionSet `xml:"unsuccessful"`
}

type vpcPeeringConnectionVpcInfoItem struct {
	PeeringOptions *peeringOptionsItem `xml:"peeringOptions,omitempty"`
	VpcID          string              `xml:"vpcId,omitempty"`
	CidrBlock      string              `xml:"cidrBlock,omitempty"`
	OwnerID        string              `xml:"ownerId,omitempty"`
	Region         string              `xml:"region,omitempty"`
}

type vpcPeeringConnectionStatusItem struct {
	Code string `xml:"code,omitempty"`
}

// vpcPeeringConnectionItem mirrors the real VpcPeeringConnection wire shape
// (ec2@v1.319.1 deserializers.go, awsEc2query_deserializeDocumentVpcPeeringConnection):
// the VPC IDs nest under requesterVpcInfo/accepterVpcInfo, and status is a
// {code, message} object, not flat top-level fields.
type vpcPeeringConnectionItem struct {
	VpcPeeringConnectionID string                          `xml:"vpcPeeringConnectionId"`
	RequesterVpcInfo       vpcPeeringConnectionVpcInfoItem `xml:"requesterVpcInfo"`
	AccepterVpcInfo        vpcPeeringConnectionVpcInfoItem `xml:"accepterVpcInfo"`
	Status                 vpcPeeringConnectionStatusItem  `xml:"status"`
	ExpirationTime         string                          `xml:"expirationTime,omitempty"`
	TagSet                 []simpleTagItem                 `xml:"tagSet>item"`
}

func toVpcPeeringConnectionItem(
	pc *VpcPeeringConnection,
	tags map[string]string,
	opts *PeeringConnectionOptionsBoth,
) vpcPeeringConnectionItem {
	item := vpcPeeringConnectionItem{
		VpcPeeringConnectionID: pc.VpcPeeringConnectionID,
		RequesterVpcInfo: vpcPeeringConnectionVpcInfoItem{
			VpcID: pc.RequesterVpcID, CidrBlock: pc.RequesterCidrBlock,
			OwnerID: pc.RequesterOwnerID, Region: pc.RequesterRegion,
		},
		AccepterVpcInfo: vpcPeeringConnectionVpcInfoItem{
			VpcID: pc.AccepterVpcID, CidrBlock: pc.AccepterCidrBlock,
			OwnerID: pc.AccepterOwnerID, Region: pc.AccepterRegion,
		},
		Status: vpcPeeringConnectionStatusItem{Code: pc.State},
		TagSet: tagItemsFromMap(tags),
	}

	if !pc.ExpirationTime.IsZero() {
		item.ExpirationTime = pc.ExpirationTime.UTC().Format(timeLayoutISO)
	}

	if opts != nil {
		reqItem := toPeeringOptionsItem(opts.Requester)
		item.RequesterVpcInfo.PeeringOptions = &reqItem
		accItem := toPeeringOptionsItem(opts.Accepter)
		item.AccepterVpcInfo.PeeringOptions = &accItem
	}

	return item
}

type acceptVpcPeeringConnectionResponse struct {
	XMLName              xml.Name                 `xml:"AcceptVpcPeeringConnectionResponse"`
	Xmlns                string                   `xml:"xmlns,attr"`
	RequestID            string                   `xml:"requestId"`
	VpcPeeringConnection vpcPeeringConnectionItem `xml:"vpcPeeringConnection"`
}

type byoipCidrItem struct {
	Cidr          string `xml:"cidr"`
	State         string `xml:"state"`
	StatusMessage string `xml:"statusMessage,omitempty"`
}

type advertiseByoipCidrResponse struct {
	XMLName   xml.Name      `xml:"AdvertiseByoipCidrResponse"`
	Xmlns     string        `xml:"xmlns,attr"`
	RequestID string        `xml:"requestId"`
	ByoipCidr byoipCidrItem `xml:"byoipCidr"`
}

type hostIDSet struct {
	Items []string `xml:"item"`
}

type allocateHostsResponse struct {
	XMLName   xml.Name  `xml:"AllocateHostsResponse"`
	Xmlns     string    `xml:"xmlns,attr"`
	RequestID string    `xml:"requestId"`
	HostIDs   hostIDSet `xml:"hostIdSet"`
}

// ---- handler functions ----

func (h *Handler) handleAcceptAddressTransfer(vals url.Values, reqID string) (any, error) {
	address := vals.Get("Address")
	if address == "" {
		return nil, fmt.Errorf("%w: Address is required", ErrInvalidParameter)
	}

	transfer, err := h.Backend.AcceptAddressTransfer(address)
	if err != nil {
		return nil, err
	}

	return &acceptAddressTransferResponse{
		Xmlns:           ec2XMLNS,
		RequestID:       reqID,
		AddressTransfer: toAddressTransferDetailItem(transfer),
	}, nil
}

func (h *Handler) handleAcceptCapacityReservationBillingOwnership(
	vals url.Values,
	reqID string,
) (any, error) {
	capacityReservationID := vals.Get("CapacityReservationId")
	if capacityReservationID == "" {
		return nil, fmt.Errorf("%w: CapacityReservationId is required", ErrInvalidParameter)
	}

	if _, err := h.Backend.AcceptCapacityReservationBillingOwnership(capacityReservationID); err != nil {
		return nil, err
	}

	return &acceptCapacityReservationBillingOwnershipResponse{
		Xmlns:     ec2XMLNS,
		RequestID: reqID,
		Return:    true,
	}, nil
}

func (h *Handler) handleAcceptReservedInstancesExchangeQuote(
	vals url.Values,
	reqID string,
) (any, error) {
	var ids []string
	for i := 1; ; i++ {
		id := vals.Get(fmt.Sprintf("ReservedInstanceId.%d", i))
		if id == "" {
			break
		}

		ids = append(ids, id)
	}

	if len(ids) == 0 {
		return nil, fmt.Errorf(
			"%w: at least one ReservedInstanceId is required",
			ErrInvalidParameter,
		)
	}

	exchange, err := h.Backend.AcceptReservedInstancesExchangeQuote(ids)
	if err != nil {
		return nil, err
	}

	return &acceptReservedInstancesExchangeQuoteResponse{
		Xmlns:      ec2XMLNS,
		RequestID:  reqID,
		ExchangeID: exchange.ExchangeID,
	}, nil
}

func (h *Handler) handleAcceptTransitGatewayMulticastDomainAssociations(
	vals url.Values,
	reqID string,
) (any, error) {
	domainID := vals.Get("TransitGatewayMulticastDomainId")
	attachmentID := vals.Get("TransitGatewayAttachmentId")

	var subnetIDs []string
	for i := 1; ; i++ {
		id := vals.Get(fmt.Sprintf("SubnetIds.%d", i))
		if id == "" {
			break
		}

		subnetIDs = append(subnetIDs, id)
	}

	assocs, err := h.Backend.AcceptTransitGatewayMulticastDomainAssociations(
		domainID,
		attachmentID,
		subnetIDs,
	)
	if err != nil {
		return nil, err
	}

	return &acceptTransitGatewayMulticastDomainAssociationsResponse{
		Xmlns:        ec2XMLNS,
		RequestID:    reqID,
		Associations: assocsToAggregate(assocs),
	}, nil
}

func (h *Handler) handleAcceptTransitGatewayPeeringAttachment(
	vals url.Values,
	reqID string,
) (any, error) {
	attachmentID := vals.Get("TransitGatewayAttachmentId")
	if attachmentID == "" {
		return nil, fmt.Errorf("%w: TransitGatewayAttachmentId is required", ErrInvalidParameter)
	}

	att, err := h.Backend.AcceptTransitGatewayPeeringAttachment(attachmentID)
	if err != nil {
		return nil, err
	}

	return &acceptTransitGatewayPeeringAttachmentResponse{
		Xmlns:     ec2XMLNS,
		RequestID: reqID,
		TransitGatewayPeeringAtt: toTGWPeeringAttachmentItem(
			att, h.Backend.TagsForResource(att.TransitGatewayAttachmentID),
		),
	}, nil
}

func (h *Handler) handleAcceptTransitGatewayVpcAttachment(
	vals url.Values,
	reqID string,
) (any, error) {
	attachmentID := vals.Get("TransitGatewayAttachmentId")
	if attachmentID == "" {
		return nil, fmt.Errorf("%w: TransitGatewayAttachmentId is required", ErrInvalidParameter)
	}

	att, err := h.Backend.AcceptTransitGatewayVpcAttachment(attachmentID)
	if err != nil {
		return nil, err
	}

	return &acceptTransitGatewayVpcAttachmentResponse{
		Xmlns:                ec2XMLNS,
		RequestID:            reqID,
		TransitGatewayVpcAtt: tgwVpcAttachmentToItem(att, h.Backend.TagsForResource(att.TransitGatewayAttachmentID)),
	}, nil
}

func (h *Handler) handleAcceptVpcEndpointConnections(vals url.Values, reqID string) (any, error) {
	serviceID := vals.Get("ServiceId")
	if serviceID == "" {
		return nil, fmt.Errorf("%w: ServiceId is required", ErrInvalidParameter)
	}

	var endpointIDs []string
	for i := 1; ; i++ {
		id := vals.Get(fmt.Sprintf("VpcEndpointId.%d", i))
		if id == "" {
			break
		}

		endpointIDs = append(endpointIDs, id)
	}

	accepted, err := h.Backend.AcceptVpcEndpointConnections(serviceID, endpointIDs)
	if err != nil {
		return nil, err
	}

	// AWS returns the connections in vpcEndpointConnectionSet.item on success.
	// The "unsuccessful" wrapper is empty because all connections were accepted.
	_ = accepted // connections were accepted; unsuccessful set is empty

	return &acceptVpcEndpointConnectionsResponse{
		Xmlns:     ec2XMLNS,
		RequestID: reqID,
	}, nil
}

func (h *Handler) handleAcceptVpcPeeringConnection(vals url.Values, reqID string) (any, error) {
	connectionID := vals.Get("VpcPeeringConnectionId")
	if connectionID == "" {
		return nil, fmt.Errorf("%w: VpcPeeringConnectionId is required", ErrInvalidParameter)
	}

	pc, err := h.Backend.AcceptVpcPeeringConnection(connectionID)
	if err != nil {
		return nil, err
	}

	return &acceptVpcPeeringConnectionResponse{
		Xmlns:     ec2XMLNS,
		RequestID: reqID,
		VpcPeeringConnection: toVpcPeeringConnectionItem(
			pc,
			h.Backend.TagsForResource(pc.VpcPeeringConnectionID),
			h.Backend.GetVpcPeeringConnectionOptions(pc.VpcPeeringConnectionID),
		),
	}, nil
}

func (h *Handler) handleAdvertiseByoipCidr(vals url.Values, reqID string) (any, error) {
	cidr := vals.Get("Cidr")
	if cidr == "" {
		return nil, fmt.Errorf("%w: Cidr is required", ErrInvalidParameter)
	}

	entry, err := h.Backend.AdvertiseByoipCidr(cidr)
	if err != nil {
		return nil, err
	}

	return &advertiseByoipCidrResponse{
		Xmlns:     ec2XMLNS,
		RequestID: reqID,
		ByoipCidr: byoipCidrItem{
			Cidr:          entry.Cidr,
			State:         entry.State,
			StatusMessage: entry.StatusMessage,
		},
	}, nil
}

func (h *Handler) handleAllocateHosts(vals url.Values, reqID string) (any, error) {
	az := vals.Get("AvailabilityZone")
	instanceType := vals.Get("InstanceType")

	count := 1
	if v := vals.Get("Quantity"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			count = n
		}
	}

	autoPlacement := vals.Get("AutoPlacement")
	if autoPlacement == "" {
		autoPlacement = hostSettingOff
	}

	hostRecovery := vals.Get("HostRecovery")
	if hostRecovery == "" {
		hostRecovery = hostSettingOff
	}

	hosts, err := h.Backend.AllocateHosts(az, instanceType, count, autoPlacement, hostRecovery)
	if err != nil {
		return nil, err
	}

	resp := &allocateHostsResponse{
		Xmlns:     ec2XMLNS,
		RequestID: reqID,
	}

	for _, host := range hosts {
		resp.HostIDs.Items = append(resp.HostIDs.Items, host.HostID)
	}

	return resp, nil
}

// ---- Describe handlers for new resource types ----

type capacityReservationSet struct {
	Items []capacityReservationItem `xml:"item"`
}

type describeCapacityReservationsResponse struct {
	XMLName              xml.Name               `xml:"DescribeCapacityReservationsResponse"`
	Xmlns                string                 `xml:"xmlns,attr"`
	RequestID            string                 `xml:"requestId"`
	NextToken            string                 `xml:"nextToken,omitempty"`
	CapacityReservations capacityReservationSet `xml:"capacityReservationSet"`
}

func (h *Handler) handleDescribeCapacityReservations(vals url.Values, reqID string) (any, error) {
	var ids []string

	for i := 1; ; i++ {
		id := vals.Get(fmt.Sprintf("CapacityReservationId.%d", i))
		if id == "" {
			break
		}

		ids = append(ids, id)
	}

	reservations := h.Backend.DescribeCapacityReservations(ids)

	if err := requireAllIDsPresent(
		ids, reservations, func(cr *CapacityReservation) string { return cr.CapacityReservationID },
		ErrCapacityReservationNotFound,
	); err != nil {
		return nil, err
	}

	reservations = applyCapacityReservationFilters(reservations, parseEC2Filters(vals))

	maxResults, offset, err := parseEC2Pagination(vals, ec2PageMinDefault, ec2PageMaxDefault, ec2PageMaxDefault)
	if err != nil {
		return nil, err
	}

	var nextToken string
	reservations, nextToken = pageSlice(reservations, offset, maxResults)

	resp := &describeCapacityReservationsResponse{
		Xmlns:     ec2XMLNS,
		RequestID: reqID,
		NextToken: nextToken,
	}

	for _, cr := range reservations {
		resp.CapacityReservations.Items = append(resp.CapacityReservations.Items,
			toCapacityReservationItem(cr, h.Backend.TagsForResource(cr.CapacityReservationID)))
	}

	return resp, nil
}

type byoipCidrSet struct {
	Items []byoipCidrItem `xml:"item"`
}

type describeByoipCidrsResponse struct {
	XMLName    xml.Name     `xml:"DescribeByoipCidrsResponse"`
	Xmlns      string       `xml:"xmlns,attr"`
	RequestID  string       `xml:"requestId"`
	NextToken  string       `xml:"nextToken,omitempty"`
	ByoipCidrs byoipCidrSet `xml:"byoipCidrSet"`
}

func (h *Handler) handleDescribeByoipCidrs(vals url.Values, reqID string) (any, error) {
	state := vals.Get("State")

	cidrs := h.Backend.DescribeByoipCidrs(state)

	resp := &describeByoipCidrsResponse{
		Xmlns:     ec2XMLNS,
		RequestID: reqID,
	}

	for _, c := range cidrs {
		resp.ByoipCidrs.Items = append(resp.ByoipCidrs.Items, byoipCidrItem{
			Cidr:          c.Cidr,
			State:         c.State,
			StatusMessage: c.StatusMessage,
		})
	}

	return finishPaged(vals, resp)
}

// hostPropertiesItem mirrors the real Host.HostProperties nested shape
// (ec2@v1.319.1 types.go's HostProperties): InstanceType and InstanceFamily
// live here, not as top-level Host fields.
type hostPropertiesItem struct {
	InstanceType   string `xml:"instanceType,omitempty"`
	InstanceFamily string `xml:"instanceFamily,omitempty"`
}

type hostItem struct {
	HostID           string             `xml:"hostId"`
	AvailabilityZone string             `xml:"availabilityZone"`
	State            string             `xml:"state"`
	OwnedBy          string             `xml:"ownerId,omitempty"`
	AutoPlacement    string             `xml:"autoPlacement,omitempty"`
	HostRecovery     string             `xml:"hostRecovery,omitempty"`
	HostMaintenance  string             `xml:"hostMaintenance,omitempty"`
	HostProperties   hostPropertiesItem `xml:"hostProperties"`
}

type hostSet struct {
	Items []hostItem `xml:"item"`
}

type describeHostsResponse struct {
	XMLName   xml.Name `xml:"DescribeHostsResponse"`
	Xmlns     string   `xml:"xmlns,attr"`
	RequestID string   `xml:"requestId"`
	NextToken string   `xml:"nextToken,omitempty"`
	Hosts     hostSet  `xml:"hostSet"`
}

func (h *Handler) handleDescribeHosts(vals url.Values, reqID string) (any, error) {
	if err := checkPageIDCombo(vals, specHosts()); err != nil {
		return nil, err
	}

	var ids []string

	for i := 1; ; i++ {
		id := vals.Get(fmt.Sprintf("HostId.%d", i))
		if id == "" {
			break
		}

		ids = append(ids, id)
	}

	// HostId.N is a soft filter here, not a hard lookup: TestHostReservations_HTTP_Lifecycle
	// pins "released/unknown host id -> empty result, no error" (gopherstack-ggu4a:
	// verified, not the silent-omission bug for this particular op).
	hosts := h.Backend.DescribeHosts(ids)
	hosts = applyHostFilters(hosts, parseEC2Filters(vals), h.Backend)

	resp := &describeHostsResponse{
		Xmlns:     ec2XMLNS,
		RequestID: reqID,
	}

	for _, host := range hosts {
		resp.Hosts.Items = append(resp.Hosts.Items, hostItem{
			HostID:           host.HostID,
			AvailabilityZone: host.AvailabilityZone,
			State:            host.State,
			OwnedBy:          host.OwnedBy,
			AutoPlacement:    host.AutoPlacement,
			HostRecovery:     host.HostRecovery,
			HostMaintenance:  host.HostMaintenance,
			HostProperties: hostPropertiesItem{
				InstanceType:   host.InstanceType,
				InstanceFamily: host.InstanceFamily,
			},
		})
	}

	return finishDescribe(vals, resp, describeOpts{spec: specHosts()})
}

type vpcPeeringConnectionSet struct {
	Items []vpcPeeringConnectionItem `xml:"item"`
}

type describeVpcPeeringConnectionsResponse struct {
	XMLName               xml.Name                `xml:"DescribeVpcPeeringConnectionsResponse"`
	Xmlns                 string                  `xml:"xmlns,attr"`
	RequestID             string                  `xml:"requestId"`
	NextToken             string                  `xml:"nextToken,omitempty"`
	VpcPeeringConnections vpcPeeringConnectionSet `xml:"vpcPeeringConnectionSet"`
}

func (h *Handler) handleDescribeVpcPeeringConnections(vals url.Values, reqID string) (any, error) {
	var ids []string

	for i := 1; ; i++ {
		id := vals.Get(fmt.Sprintf("VpcPeeringConnectionId.%d", i))
		if id == "" {
			break
		}

		ids = append(ids, id)
	}

	connections := applyVpcPeeringConnectionFilters(
		h.Backend.DescribeVpcPeeringConnections(ids), parseEC2Filters(vals), h.Backend,
	)

	resp := &describeVpcPeeringConnectionsResponse{
		Xmlns:     ec2XMLNS,
		RequestID: reqID,
	}

	for _, pc := range connections {
		resp.VpcPeeringConnections.Items = append(
			resp.VpcPeeringConnections.Items,
			toVpcPeeringConnectionItem(
				pc,
				h.Backend.TagsForResource(pc.VpcPeeringConnectionID),
				h.Backend.GetVpcPeeringConnectionOptions(pc.VpcPeeringConnectionID),
			),
		)
	}

	return finishPaged(vals, resp)
}
