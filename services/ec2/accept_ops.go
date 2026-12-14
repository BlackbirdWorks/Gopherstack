package ec2

import (
	"errors"
	"fmt"
	"sort"
	"time"
)

// ---- errors for new operations ----

var (
	// ErrAddressTransferNotFound is returned when an address transfer is not found.
	ErrAddressTransferNotFound = errors.New("InvalidAddressTransfer.NotFound")
	// ErrCapacityReservationNotFound is returned when a capacity reservation is not found.
	ErrCapacityReservationNotFound = errors.New("InvalidCapacityReservationId.NotFound")
	// ErrReservedInstancesNotFound backs the real EC2 error code
	// "InvalidReservedInstancesId" (docs.aws.amazon.com/AWSEC2/latest/
	// APIReference/errors-overview.html: "The specified Reserved Instance
	// does not exist" -- no ".NotFound" suffix, unlike most other EC2
	// not-found codes).
	ErrReservedInstancesNotFound = errors.New("InvalidReservedInstancesId")
	// ErrReservedInstancesOfferingNotFound backs the real EC2 error code
	// "InvalidReservedInstancesOfferingId" (same errors-overview.html page:
	// "The specified Reserved Instances offering does not exist") -- a
	// distinct code from ErrReservedInstancesNotFound, previously conflated
	// with it (gopherstack-ggu4a).
	ErrReservedInstancesOfferingNotFound = errors.New("InvalidReservedInstancesOfferingId")
	// ErrTransitGatewayAttachmentNotFound is returned when a TGW attachment is not found.
	ErrTransitGatewayAttachmentNotFound = errors.New("InvalidTransitGatewayAttachmentID.NotFound")
	// ErrVpcPeeringConnectionNotFound is returned when a VPC peering connection is not found.
	ErrVpcPeeringConnectionNotFound = errors.New("InvalidVpcPeeringConnectionID.NotFound")
	// ErrVpcEndpointNotFound is returned when a VPC endpoint service is not found.
	ErrVpcEndpointNotFound = errors.New("InvalidVpcEndpointService.NotFound")
	// ErrByoipCidrNotFound is returned when a BYOIP CIDR is not found.
	ErrByoipCidrNotFound = errors.New("InvalidByoipCidr.NotFound")
	// ErrHostNotFound is returned when a dedicated host is not found.
	ErrHostNotFound = errors.New("InvalidHostID.NotFound")
)

// ---- models ----

// AddressTransfer represents a pending Elastic IP address transfer.
type AddressTransfer struct {
	TransferOfferExpiry time.Time `json:"transferOfferExpiry"`
	AllocationID        string    `json:"allocationID,omitempty"`
	PublicIP            string    `json:"publicIP,omitempty"`
	TransferAccountID   string    `json:"transferAccountID,omitempty"`
	TransferOfferStatus string    `json:"transferOfferStatus,omitempty"`
}

// CapacityReservation represents an EC2 Capacity Reservation.
type CapacityReservation struct {
	CreateTime                  time.Time                                   `json:"createTime"`
	StartDate                   time.Time                                   `json:"startDate,omitzero"`
	OriginalStartDate           time.Time                                   `json:"originalStartDate,omitzero"`
	EndDate                     time.Time                                   `json:"endDate,omitzero"`
	AssessmentEnd               time.Time                                   `json:"assessmentEnd,omitzero"`
	CancellingUntil             time.Time                                   `json:"cancellingUntil,omitzero"`
	InterruptibleAllocation     *InterruptibleCapacityReservationAllocation `json:"-"`
	State                       string                                      `json:"state,omitempty"`
	OwnedBy                     string                                      `json:"ownedBy,omitempty"`
	AdjustmentStatus            string                                      `json:"adjustmentStatus,omitempty"`
	SourceCapacityReservationID string                                      `json:"sourceCapacityReservationID,omitempty"`
	CapacityReservationID       string                                      `json:"capacityReservationID,omitempty"`
	InstanceType                string                                      `json:"instanceType,omitempty"`
	AvailabilityZone            string                                      `json:"availabilityZone,omitempty"`
	DeliveryPreference          string                                      `json:"deliveryPreference,omitempty"`
	EndDateType                 string                                      `json:"endDateType,omitempty"`
	InstancePlatform            string                                      `json:"instancePlatform,omitempty"`
	InstanceMatchCriteria       string                                      `json:"instanceMatchCriteria,omitempty"`
	Tenancy                     string                                      `json:"tenancy,omitempty"`
	CommitmentDuration          int64                                       `json:"commitmentDuration,omitempty"`
	AvailableInstanceCount      int                                         `json:"availableInstanceCount,omitempty"`
	TotalInstanceCount          int                                         `json:"totalInstanceCount,omitempty"`
	Interruptible               bool                                        `json:"interruptible,omitempty"`
}

// ReservedInstancesExchange represents a completed reserved instances exchange.
type ReservedInstancesExchange struct {
	ExchangeID              string   `json:"exchangeID,omitempty"`
	Status                  string   `json:"status,omitempty"`
	ReservedInstanceIDs     []string `json:"reservedInstanceIDs,omitempty"`
	TargetReservedInstances []string `json:"targetReservedInstances,omitempty"`
}

// TransitGatewayMulticastDomainAssociation represents a multicast domain association.
type TransitGatewayMulticastDomainAssociation struct {
	TransitGatewayMulticastDomainID string `json:"transitGatewayMulticastDomainID,omitempty"`
	TransitGatewayAttachmentID      string `json:"transitGatewayAttachmentID,omitempty"`
	SubnetID                        string `json:"subnetID,omitempty"`
	State                           string `json:"state,omitempty"`
	ResourceID                      string `json:"resourceID,omitempty"`
	ResourceOwnerID                 string `json:"resourceOwnerID,omitempty"`
	ResourceType                    string `json:"resourceType,omitempty"`
}

// TransitGatewayPeeringAttachment represents a TGW peering attachment.
type TransitGatewayPeeringAttachment struct {
	CreationTime                      time.Time `json:"creationTime"`
	AccepterOwnerID                   string    `json:"accepterOwnerID,omitempty"`
	RequesterTransitGatewayID         string    `json:"requesterTransitGatewayID,omitempty"`
	AccepterTransitGatewayID          string    `json:"accepterTransitGatewayID,omitempty"`
	RequesterOwnerID                  string    `json:"requesterOwnerID,omitempty"`
	RequesterRegion                   string    `json:"requesterRegion,omitempty"`
	TransitGatewayAttachmentID        string    `json:"transitGatewayAttachmentID,omitempty"`
	AccepterRegion                    string    `json:"accepterRegion,omitempty"`
	State                             string    `json:"state,omitempty"`
	RequesterMultipathResilienceMode  string    `json:"requesterMultipathResilienceMode,omitempty"`
	AccepterMultipathResilienceMode   string    `json:"accepterMultipathResilienceMode,omitempty"`
	RequesterAllowMultipathResilience bool      `json:"requesterAllowMultipathResilience,omitempty"`
	AccepterAllowMultipathResilience  bool      `json:"accepterAllowMultipathResilience,omitempty"`
}

// TransitGatewayVpcAttachment represents a TGW VPC attachment.
type TransitGatewayVpcAttachment struct {
	CreationTime                    time.Time `json:"creationTime"`
	TransitGatewayAttachmentID      string    `json:"transitGatewayAttachmentID,omitempty"`
	TransitGatewayID                string    `json:"transitGatewayID,omitempty"`
	VpcID                           string    `json:"vpcID,omitempty"`
	State                           string    `json:"state,omitempty"`
	ApplianceModeSupport            string    `json:"applianceModeSupport,omitempty"`
	DNSSupport                      string    `json:"dnsSupport,omitempty"`
	Ipv6Support                     string    `json:"ipv6Support,omitempty"`
	SecurityGroupReferencingSupport string    `json:"securityGroupReferencingSupport,omitempty"`
	SubnetIDs                       []string  `json:"subnetIDs,omitempty"`
}

// VpcEndpointConnection represents a VPC endpoint connection to a service.
type VpcEndpointConnection struct {
	CreationTime  time.Time `json:"creationTime"`
	ServiceID     string    `json:"serviceID,omitempty"`
	VpcEndpointID string    `json:"vpcEndpointID,omitempty"`
	State         string    `json:"state,omitempty"`
}

// VpcPeeringConnection represents a VPC peering connection.
type VpcPeeringConnection struct {
	ExpirationTime         time.Time `json:"expirationTime"`
	VpcPeeringConnectionID string    `json:"vpcPeeringConnectionID,omitempty"`
	RequesterVpcID         string    `json:"requesterVpcID,omitempty"`
	AccepterVpcID          string    `json:"accepterVpcID,omitempty"`
	AccepterOwnerID        string    `json:"accepterOwnerID,omitempty"`
	RequesterOwnerID       string    `json:"requesterOwnerID,omitempty"`
	RequesterCidrBlock     string    `json:"requesterCidrBlock,omitempty"`
	AccepterCidrBlock      string    `json:"accepterCidrBlock,omitempty"`
	AccepterRegion         string    `json:"accepterRegion,omitempty"`
	RequesterRegion        string    `json:"requesterRegion,omitempty"`
	State                  string    `json:"state,omitempty"`
}

// ByoipCidr represents a Bring Your Own IP (BYOIP) CIDR entry.
type ByoipCidr struct {
	Cidr          string `json:"cidr,omitempty"`
	State         string `json:"state,omitempty"`
	StatusMessage string `json:"statusMessage,omitempty"`
}

// hostSettingOff/hostSettingOn are the AWS enum values shared by Host's
// AutoPlacement, HostRecovery, and HostMaintenance fields.
const (
	hostSettingOff = "off"
	hostSettingOn  = "on"
)

// Host represents a Dedicated Host.
type Host struct {
	HostID           string    `json:"hostID,omitempty"`
	InstanceType     string    `json:"instanceType,omitempty"`
	AvailabilityZone string    `json:"availabilityZone,omitempty"`
	State            string    `json:"state,omitempty"`
	AllocationTime   time.Time `json:"allocationTime"`
	OwnedBy          string    `json:"ownedBy,omitempty"`

	// AutoPlacement, HostRecovery, and HostMaintenance mirror the ModifyHosts
	// input fields of the same name (values are AWS enums: "on"/"off").
	AutoPlacement   string `json:"autoPlacement,omitempty"`
	HostRecovery    string `json:"hostRecovery,omitempty"`
	HostMaintenance string `json:"hostMaintenance,omitempty"`

	// InstanceFamily is set instead of InstanceType via ModifyHosts when the
	// host is reconfigured to support an entire instance family rather than a
	// single instance type.
	InstanceFamily string `json:"instanceFamily,omitempty"`
}

// ---- AcceptAddressTransfer ----

// AcceptAddressTransfer accepts a pending Elastic IP address transfer.
// It looks up a pending transfer for the given public IP address and transitions
// its status to "accepted".
func (b *InMemoryBackend) AcceptAddressTransfer(address string) (*AddressTransfer, error) {
	if address == "" {
		return nil, fmt.Errorf("%w: Address is required", ErrInvalidParameter)
	}

	b.mu.Lock("AcceptAddressTransfer")
	defer b.mu.Unlock()

	transfer, ok := b.addressTransfers[address]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrAddressTransferNotFound, address)
	}

	transfer.TransferOfferStatus = "accepted"
	cp := *transfer

	return &cp, nil
}

// AddAddressTransferInternal inserts an AddressTransfer directly (for seeding in tests).
// The key is the PublicIP field of the transfer. The value is deep-copied.
func (b *InMemoryBackend) AddAddressTransferInternal(t *AddressTransfer) {
	b.mu.Lock("AddAddressTransferInternal")
	defer b.mu.Unlock()

	cp := *t
	b.addressTransfers[cp.PublicIP] = &cp
}

// ---- AcceptCapacityReservationBillingOwnership ----

// AcceptCapacityReservationBillingOwnership accepts the billing ownership of a
// capacity reservation, transitioning it to "active" state.
func (b *InMemoryBackend) AcceptCapacityReservationBillingOwnership(
	capacityReservationID string,
) (*CapacityReservation, error) {
	if capacityReservationID == "" {
		return nil, fmt.Errorf("%w: CapacityReservationId is required", ErrInvalidParameter)
	}

	b.mu.Lock("AcceptCapacityReservationBillingOwnership")
	defer b.mu.Unlock()

	cr, ok := b.capacityReservations.Get(capacityReservationID)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrCapacityReservationNotFound, capacityReservationID)
	}

	cr.State = stateActive
	cr.OwnedBy = b.AccountID
	cp := *cr

	return &cp, nil
}

// AddCapacityReservationInternal inserts a CapacityReservation directly (for seeding in tests).
// OwnedBy is populated from b.AccountID if unset. The value is deep-copied.
func (b *InMemoryBackend) AddCapacityReservationInternal(cr *CapacityReservation) {
	b.mu.Lock("AddCapacityReservationInternal")
	defer b.mu.Unlock()

	cp := *cr
	if cp.OwnedBy == "" {
		cp.OwnedBy = b.AccountID
	}

	if cp.CreateTime.IsZero() {
		cp.CreateTime = time.Now()
	}
	b.capacityReservations.Put(&cp)
}

// DescribeCapacityReservations returns capacity reservations sorted by ID.
// If ids is non-empty, only reservations matching those IDs are returned.
func (b *InMemoryBackend) DescribeCapacityReservations(ids []string) []*CapacityReservation {
	b.mu.RLock("DescribeCapacityReservations")
	defer b.mu.RUnlock()

	idSet := make(map[string]bool, len(ids))
	for _, id := range ids {
		idSet[id] = true
	}

	var result []*CapacityReservation

	for _, cr := range b.capacityReservations.All() {
		if len(idSet) > 0 && !idSet[cr.CapacityReservationID] {
			continue
		}

		cp := *cr
		advanceCapacityReservation(&cp, b.now().UTC())

		if alloc, ok := b.interruptibleCRAllocations.Get(cr.CapacityReservationID); ok {
			allocCopy := *alloc
			cp.InterruptibleAllocation = &allocCopy
		}

		result = append(result, &cp)
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].CapacityReservationID < result[j].CapacityReservationID
	})

	return result
}

// ---- AcceptReservedInstancesExchangeQuote ----

// AcceptReservedInstancesExchangeQuote accepts an exchange quote for reserved instances,
// creating a new exchange record with "successful" status. It applies the
// same eligibility checks as GetReservedInstancesExchangeQuote (gopherstack-1qth):
// an unknown ID is InvalidReservedInstancesId.NotFound, and a non-convertible
// source RI -- which the quote call reports via IsValidExchange=false rather
// than an error -- fails this call with InvalidParameterValue, since Accept
// has no such soft-failure field
// (types.AcceptReservedInstancesExchangeQuoteOutput only has ExchangeId).
func (b *InMemoryBackend) AcceptReservedInstancesExchangeQuote(
	reservedInstanceIDs []string,
) (*ReservedInstancesExchange, error) {
	if len(reservedInstanceIDs) == 0 {
		return nil, fmt.Errorf(
			"%w: at least one ReservedInstanceId is required",
			ErrInvalidParameter,
		)
	}

	b.mu.Lock("AcceptReservedInstancesExchangeQuote")
	defer b.mu.Unlock()

	ris := make([]*ReservedInstance, 0, len(reservedInstanceIDs))

	for _, id := range reservedInstanceIDs {
		ri, ok := b.reservedInstances.Get(id)
		if !ok {
			return nil, fmt.Errorf("%w: %s", ErrReservedInstancesNotFound, id)
		}

		ris = append(ris, ri)
	}

	if reason := nonExchangeableReason(ris); reason != "" {
		return nil, fmt.Errorf("%w: %s", ErrInvalidParameter, reason)
	}

	exchangeID := newReservedInstanceExchangeID()
	targetID := newReservedInstanceTargetID()

	ids := make([]string, len(reservedInstanceIDs))
	copy(ids, reservedInstanceIDs)

	exchange := &ReservedInstancesExchange{
		ExchangeID:              exchangeID,
		ReservedInstanceIDs:     ids,
		TargetReservedInstances: []string{targetID},
		Status:                  "successful",
	}
	b.reservedInstancesExchanges.Put(exchange)

	cp := *exchange
	cp.ReservedInstanceIDs = make([]string, len(exchange.ReservedInstanceIDs))
	copy(cp.ReservedInstanceIDs, exchange.ReservedInstanceIDs)
	cp.TargetReservedInstances = make([]string, len(exchange.TargetReservedInstances))
	copy(cp.TargetReservedInstances, exchange.TargetReservedInstances)

	return &cp, nil
}

// ---- AcceptTransitGatewayMulticastDomainAssociations ----

// AcceptTransitGatewayMulticastDomainAssociations accepts a request to associate
// subnets with a transit gateway multicast domain.
// Returns a non-nil (possibly empty) slice of associations.
func (b *InMemoryBackend) AcceptTransitGatewayMulticastDomainAssociations(
	transitGatewayMulticastDomainID, transitGatewayAttachmentID string,
	subnetIDs []string,
) ([]*TransitGatewayMulticastDomainAssociation, error) {
	if transitGatewayMulticastDomainID == "" {
		return nil, fmt.Errorf(
			"%w: TransitGatewayMulticastDomainId is required",
			ErrInvalidParameter,
		)
	}

	if transitGatewayAttachmentID == "" {
		return nil, fmt.Errorf("%w: TransitGatewayAttachmentId is required", ErrInvalidParameter)
	}

	b.mu.Lock("AcceptTransitGatewayMulticastDomainAssociations")
	defer b.mu.Unlock()

	// Always return a non-nil slice.
	assocs := make([]*TransitGatewayMulticastDomainAssociation, 0, len(subnetIDs))

	for _, subnetID := range subnetIDs {
		assoc := &TransitGatewayMulticastDomainAssociation{
			TransitGatewayMulticastDomainID: transitGatewayMulticastDomainID,
			TransitGatewayAttachmentID:      transitGatewayAttachmentID,
			SubnetID:                        subnetID,
			State:                           "associated",
		}
		b.tgwMulticastDomainAssociations.Put(assoc)

		cp := *assoc
		assocs = append(assocs, &cp)
	}

	return assocs, nil
}

// AddTGWMulticastDomainAssociationInternal inserts a TGW multicast domain association
// directly (for seeding in tests). The value is deep-copied.
func (b *InMemoryBackend) AddTGWMulticastDomainAssociationInternal(
	assoc *TransitGatewayMulticastDomainAssociation,
) {
	b.mu.Lock("AddTGWMulticastDomainAssociationInternal")
	defer b.mu.Unlock()

	cp := *assoc
	b.tgwMulticastDomainAssociations.Put(&cp)
}

// ---- AcceptTransitGatewayPeeringAttachment ----

// acceptTransitGatewayPeeringAttachmentLocal accepts a TGW peering attachment,
// transitioning its state to "available".
func (b *InMemoryBackend) acceptTransitGatewayPeeringAttachmentLocal(
	transitGatewayAttachmentID string,
) (*TransitGatewayPeeringAttachment, error) {
	if transitGatewayAttachmentID == "" {
		return nil, fmt.Errorf("%w: TransitGatewayAttachmentId is required", ErrInvalidParameter)
	}

	b.mu.Lock("AcceptTransitGatewayPeeringAttachment")
	defer b.mu.Unlock()

	att, ok := b.tgwPeeringAttachments.Get(transitGatewayAttachmentID)
	if !ok {
		return nil, fmt.Errorf(
			"%w: %s",
			ErrTransitGatewayAttachmentNotFound,
			transitGatewayAttachmentID,
		)
	}

	att.State = stateAvailable
	cp := *att

	return &cp, nil
}

// AddTGWPeeringAttachmentInternal inserts a TGW peering attachment (for seeding in tests).
// CreationTime is populated if zero. The value is deep-copied.
func (b *InMemoryBackend) AddTGWPeeringAttachmentInternal(att *TransitGatewayPeeringAttachment) {
	b.mu.Lock("AddTGWPeeringAttachmentInternal")
	defer b.mu.Unlock()

	cp := *att
	if cp.CreationTime.IsZero() {
		cp.CreationTime = time.Now()
	}
	b.tgwPeeringAttachments.Put(&cp)
}

// ---- AcceptTransitGatewayVpcAttachment ----

// AcceptTransitGatewayVpcAttachment accepts a TGW VPC attachment,
// transitioning its state to "available".
func (b *InMemoryBackend) AcceptTransitGatewayVpcAttachment(
	transitGatewayAttachmentID string,
) (*TransitGatewayVpcAttachment, error) {
	if transitGatewayAttachmentID == "" {
		return nil, fmt.Errorf("%w: TransitGatewayAttachmentId is required", ErrInvalidParameter)
	}

	b.mu.Lock("AcceptTransitGatewayVpcAttachment")
	defer b.mu.Unlock()

	att, ok := b.tgwVpcAttachments.Get(transitGatewayAttachmentID)
	if !ok {
		return nil, fmt.Errorf(
			"%w: %s",
			ErrTransitGatewayAttachmentNotFound,
			transitGatewayAttachmentID,
		)
	}

	att.State = stateAvailable
	cp := *att

	return &cp, nil
}

// AddTGWVpcAttachmentInternal inserts a TGW VPC attachment (for seeding in tests).
// CreationTime is populated if zero. The value is deep-copied.
func (b *InMemoryBackend) AddTGWVpcAttachmentInternal(att *TransitGatewayVpcAttachment) {
	b.mu.Lock("AddTGWVpcAttachmentInternal")
	defer b.mu.Unlock()

	cp := *att
	if cp.CreationTime.IsZero() {
		cp.CreationTime = time.Now()
	}
	b.tgwVpcAttachments.Put(&cp)
}

// ---- AcceptVpcEndpointConnections ----

// vpcEndpointConnectionStateAvailable matches types.StateAvailable
// (ec2@v1.329.0 types/enums.go) -- see vpcEndpointConnectionStateRejected's
// comment for why this is title-case, unlike most other EC2 state fields.
const vpcEndpointConnectionStateAvailable = "Available"

// AcceptVpcEndpointConnections accepts VPC endpoint connections to the given service,
// transitioning each endpoint's state to "Available".
// Returns a non-nil (possibly empty) slice of accepted connections.
func (b *InMemoryBackend) AcceptVpcEndpointConnections(
	serviceID string,
	vpcEndpointIDs []string,
) ([]*VpcEndpointConnection, error) {
	if serviceID == "" {
		return nil, fmt.Errorf("%w: ServiceId is required", ErrInvalidParameter)
	}

	if len(vpcEndpointIDs) == 0 {
		return nil, fmt.Errorf("%w: at least one VpcEndpointId is required", ErrInvalidParameter)
	}

	b.mu.Lock("AcceptVpcEndpointConnections")
	defer b.mu.Unlock()

	// Always return a non-nil slice.
	accepted := make([]*VpcEndpointConnection, 0, len(vpcEndpointIDs))

	for _, epID := range vpcEndpointIDs {
		key := serviceID + ":" + epID
		conn, ok := b.vpcEndpointConnections.Get(key)

		if !ok {
			conn = &VpcEndpointConnection{
				ServiceID:     serviceID,
				VpcEndpointID: epID,
				CreationTime:  time.Now(),
			}
			b.vpcEndpointConnections.Put(conn)
		}

		conn.State = vpcEndpointConnectionStateAvailable
		cp := *conn
		accepted = append(accepted, &cp)
	}

	return accepted, nil
}

// AddVpcEndpointConnectionInternal inserts a VPC endpoint connection directly
// (for seeding in tests). The value is deep-copied.
func (b *InMemoryBackend) AddVpcEndpointConnectionInternal(conn *VpcEndpointConnection) {
	b.mu.Lock("AddVpcEndpointConnectionInternal")
	defer b.mu.Unlock()

	cp := *conn
	if cp.CreationTime.IsZero() {
		cp.CreationTime = time.Now()
	}

	b.vpcEndpointConnections.Put(&cp)
}

// ---- AcceptVpcPeeringConnection ----

// acceptVpcPeeringConnectionLocal accepts a VPC peering connection, transitioning
// its state to "active".
func (b *InMemoryBackend) acceptVpcPeeringConnectionLocal(
	vpcPeeringConnectionID string,
) (*VpcPeeringConnection, error) {
	if vpcPeeringConnectionID == "" {
		return nil, fmt.Errorf("%w: VpcPeeringConnectionId is required", ErrInvalidParameter)
	}

	b.mu.Lock("AcceptVpcPeeringConnection")
	defer b.mu.Unlock()

	pc, ok := b.vpcPeeringConnections.Get(vpcPeeringConnectionID)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrVpcPeeringConnectionNotFound, vpcPeeringConnectionID)
	}

	pc.State = stateActive
	pc.ExpirationTime = time.Time{}

	if v, found := b.vpcs.Get(pc.AccepterVpcID); found && pc.AccepterCidrBlock == "" {
		pc.AccepterCidrBlock = v.CIDRBlock
	}

	cp := *pc

	return &cp, nil
}

// AddVpcPeeringConnectionInternal inserts a VPC peering connection (for seeding in tests).
// ExpirationTime is set to 7 days from now if zero. The value is deep-copied.
func (b *InMemoryBackend) AddVpcPeeringConnectionInternal(pc *VpcPeeringConnection) {
	b.mu.Lock("AddVpcPeeringConnectionInternal")
	defer b.mu.Unlock()

	cp := *pc
	if cp.ExpirationTime.IsZero() {
		cp.ExpirationTime = time.Now().Add(7 * 24 * time.Hour)
	}
	b.vpcPeeringConnections.Put(&cp)
}

// rejectVpcPeeringConnectionLocal rejects a pending VPC peering connection.
func (b *InMemoryBackend) rejectVpcPeeringConnectionLocal(id string) error {
	if id == "" {
		return fmt.Errorf("%w: VpcPeeringConnectionId is required", ErrInvalidParameter)
	}

	b.mu.Lock("RejectVpcPeeringConnection")
	defer b.mu.Unlock()

	pc, ok := b.vpcPeeringConnections.Get(id)
	if !ok {
		return fmt.Errorf("%w: %s", ErrVpcPeeringConnectionNotFound, id)
	}

	pc.State = "rejected"

	return nil
}

// DescribeVpcPeeringConnections returns VPC peering connections sorted by ID.
// If ids is non-empty, only connections matching those IDs are returned.
func (b *InMemoryBackend) DescribeVpcPeeringConnections(ids []string) []*VpcPeeringConnection {
	b.mu.RLock("DescribeVpcPeeringConnections")
	defer b.mu.RUnlock()

	idSet := make(map[string]bool, len(ids))
	for _, id := range ids {
		idSet[id] = true
	}

	var result []*VpcPeeringConnection

	for _, pc := range b.vpcPeeringConnections.All() {
		if len(idSet) > 0 && !idSet[pc.VpcPeeringConnectionID] {
			continue
		}

		cp := *pc
		result = append(result, &cp)
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].VpcPeeringConnectionID < result[j].VpcPeeringConnectionID
	})

	return result
}

// ---- AdvertiseByoipCidr ----

// AdvertiseByoipCidr marks a BYOIP CIDR as advertised.
// If the CIDR is not yet tracked, it is created in "advertised" state.
func (b *InMemoryBackend) AdvertiseByoipCidr(cidr string) (*ByoipCidr, error) {
	if cidr == "" {
		return nil, fmt.Errorf("%w: Cidr is required", ErrInvalidParameter)
	}

	b.mu.Lock("AdvertiseByoipCidr")
	defer b.mu.Unlock()

	entry, ok := b.byoipCidrs.Get(cidr)
	if !ok {
		entry = &ByoipCidr{
			Cidr:  cidr,
			State: stateByoipAdvertised,
		}
		b.byoipCidrs.Put(entry)
	} else {
		entry.State = stateByoipAdvertised
	}

	cp := *entry

	return &cp, nil
}

// AddByoipCidrInternal inserts a ByoipCidr directly (for seeding in tests).
// The value is deep-copied.
func (b *InMemoryBackend) AddByoipCidrInternal(cidr *ByoipCidr) {
	b.mu.Lock("AddByoipCidrInternal")
	defer b.mu.Unlock()

	cp := *cidr
	b.byoipCidrs.Put(&cp)
}

// DescribeByoipCidrs returns BYOIP CIDRs sorted by CIDR string.
// If state is non-empty, only CIDRs in that state are returned.
func (b *InMemoryBackend) DescribeByoipCidrs(state string) []*ByoipCidr {
	b.mu.RLock("DescribeByoipCidrs")
	defer b.mu.RUnlock()

	var result []*ByoipCidr

	for _, c := range b.byoipCidrs.All() {
		if state != "" && c.State != state {
			continue
		}

		cp := *c
		result = append(result, &cp)
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].Cidr < result[j].Cidr
	})

	return result
}

// ---- AllocateHosts ----

// AllocateHosts allocates one or more Dedicated Hosts in the given availability zone.
func (b *InMemoryBackend) AllocateHosts(
	availabilityZone, instanceType string,
	hostCount int,
	autoPlacement, hostRecovery string,
) ([]*Host, error) {
	if availabilityZone == "" {
		return nil, fmt.Errorf("%w: AvailabilityZone is required", ErrInvalidParameter)
	}

	if instanceType == "" {
		return nil, fmt.Errorf("%w: InstanceType is required", ErrInvalidParameter)
	}

	if hostCount < 1 {
		hostCount = 1
	}

	if autoPlacement == "" {
		autoPlacement = hostSettingOff
	}

	if hostRecovery == "" {
		hostRecovery = hostSettingOff
	}

	b.mu.Lock("AllocateHosts")
	defer b.mu.Unlock()

	// Always return a non-nil slice.
	hosts := make([]*Host, 0, hostCount)

	for range hostCount {
		host := &Host{
			HostID:           newDedicatedHostID(),
			InstanceType:     instanceType,
			AvailabilityZone: availabilityZone,
			State:            stateAvailable,
			AllocationTime:   time.Now(),
			OwnedBy:          b.AccountID,
			AutoPlacement:    autoPlacement,
			HostRecovery:     hostRecovery,
			HostMaintenance:  hostSettingOn,
		}
		b.dedicatedHosts.Put(host)

		cp := *host
		hosts = append(hosts, &cp)
	}

	return hosts, nil
}

// DescribeHosts returns dedicated hosts sorted by host ID.
// If ids is non-empty, only hosts matching those IDs are returned.
func (b *InMemoryBackend) DescribeHosts(ids []string) []*Host {
	b.mu.RLock("DescribeHosts")
	defer b.mu.RUnlock()

	idSet := make(map[string]bool, len(ids))
	for _, id := range ids {
		idSet[id] = true
	}

	var result []*Host

	for _, h := range b.dedicatedHosts.All() {
		if len(idSet) > 0 && !idSet[h.HostID] {
			continue
		}

		cp := *h
		result = append(result, &cp)
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].HostID < result[j].HostID
	})

	return result
}
