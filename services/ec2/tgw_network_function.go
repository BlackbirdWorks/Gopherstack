package ec2

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
)

// ErrTransitGatewayNetworkFunctionAttachmentNotFound is returned for an unknown network function attachment.
var ErrTransitGatewayNetworkFunctionAttachmentNotFound = errors.New("InvalidTransitGatewayAttachmentID.NotFound")

// ErrIncorrectState is returned when a resource is not in a state that permits the operation.
var ErrIncorrectState = errors.New(errCodeIncorrectState)

// ErrDuplicateNetworkFunction is returned when a service is already attached to the transit gateway.
var ErrDuplicateNetworkFunction = errors.New("DuplicateTransitGatewayAttachment")

const tgwStatePendingAcceptance = "pendingAcceptance"

// TransitGatewayNetworkFunctionAttachment attaches a Gateway Load Balancer endpoint service to a transit gateway.
type TransitGatewayNetworkFunctionAttachment struct {
	CreationTime      time.Time `json:"creationTime"`
	ID                string    `json:"id,omitempty"`
	TransitGatewayID  string    `json:"transitGatewayId,omitempty"`
	ServiceName       string    `json:"serviceName,omitempty"`
	OwnerID           string    `json:"ownerId,omitempty"`
	State             string    `json:"state,omitempty"`
	AvailabilityZones []string  `json:"availabilityZones,omitempty"`
}

func cloneNetworkFunctionAttachment(
	a *TransitGatewayNetworkFunctionAttachment,
) TransitGatewayNetworkFunctionAttachment {
	cp := *a
	cp.AvailabilityZones = slices.Clone(a.AvailabilityZones)

	return cp
}

func (b *InMemoryBackend) resolveNetworkFunctionZonesLocked(names, ids []string) ([]string, error) {
	var out []string

	for _, n := range names {
		az, err := b.resolveRegionalZoneLocked(n, "")
		if err != nil {
			return nil, err
		}

		out = append(out, az)
	}

	for _, id := range ids {
		az, err := b.resolveRegionalZoneLocked("", id)
		if err != nil {
			return nil, err
		}

		out = append(out, az)
	}

	slices.Sort(out)

	return slices.Compact(out), nil
}

// CreateTransitGatewayNetworkFunctionAttachment attaches an endpoint service to a transit gateway.
func (b *InMemoryBackend) CreateTransitGatewayNetworkFunctionAttachment(
	serviceName, transitGatewayID string, zoneNames, zoneIDs []string, tags map[string]string,
) (*TransitGatewayNetworkFunctionAttachment, error) {
	if err := requireParam("ServiceName", serviceName); err != nil {
		return nil, err
	}

	if err := requireParam("TransitGatewayId", transitGatewayID); err != nil {
		return nil, err
	}

	if len(zoneNames)+len(zoneIDs) == 0 {
		return nil, fmt.Errorf("%w: specify AvailabilityZone or AvailabilityZoneId", ErrMissingParameter)
	}

	b.mu.Lock("CreateTransitGatewayNetworkFunctionAttachment")
	defer b.mu.Unlock()

	tgw, ok := b.transitGateways.Get(transitGatewayID)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrTransitGatewayNotFound, transitGatewayID)
	}

	if tgw.State != stateAvailable {
		return nil, fmt.Errorf("%w: transit gateway %s is not available", ErrIncorrectState, transitGatewayID)
	}

	if !b.endpointServiceNameExistsLocked(serviceName) {
		return nil, fmt.Errorf("%w: %s", ErrVpcEndpointServiceNotFound, serviceName)
	}

	zones, err := b.resolveNetworkFunctionZonesLocked(zoneNames, zoneIDs)
	if err != nil {
		return nil, err
	}

	for _, a := range b.tgwNetworkFunctionAttachments.All() {
		if a.TransitGatewayID == transitGatewayID && a.ServiceName == serviceName {
			return nil, fmt.Errorf(
				"%w: %s is already attached to %s",
				ErrDuplicateNetworkFunction,
				serviceName,
				transitGatewayID,
			)
		}
	}

	a := &TransitGatewayNetworkFunctionAttachment{
		ID: awsid.New("tgw-attach-"), TransitGatewayID: transitGatewayID, ServiceName: serviceName,
		OwnerID: b.AccountID, State: stateAvailable, AvailabilityZones: zones, CreationTime: b.now().UTC(),
	}
	b.tgwNetworkFunctionAttachments.Put(a)
	b.setTagsLocked(a.ID, tags)

	cp := cloneNetworkFunctionAttachment(a)

	return &cp, nil
}

func (b *InMemoryBackend) endpointServiceNameExistsLocked(name string) bool {
	for _, s := range b.vpcEndpointServiceConfigs.All() {
		if s.ServiceName == name {
			return true
		}
	}

	return false
}

// ModifyTransitGatewayNetworkFunctionAttachment adds and removes Availability Zones.
func (b *InMemoryBackend) ModifyTransitGatewayNetworkFunctionAttachment(
	id string, addNames, addIDs, removeNames, removeIDs []string,
) (*TransitGatewayNetworkFunctionAttachment, error) {
	if err := requireParam("TransitGatewayAttachmentId", id); err != nil {
		return nil, err
	}

	if len(addNames)+len(addIDs)+len(removeNames)+len(removeIDs) == 0 {
		return nil, fmt.Errorf("%w: specify zones to add or remove", ErrMissingParameter)
	}

	b.mu.Lock("ModifyTransitGatewayNetworkFunctionAttachment")
	defer b.mu.Unlock()

	a, ok := b.tgwNetworkFunctionAttachments.Get(id)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrTransitGatewayNetworkFunctionAttachmentNotFound, id)
	}

	if a.State != stateAvailable {
		return nil, fmt.Errorf("%w: attachment %s is not available", ErrIncorrectState, id)
	}

	add, err := b.resolveNetworkFunctionZonesLocked(addNames, addIDs)
	if err != nil {
		return nil, err
	}

	remove, err := b.resolveNetworkFunctionZonesLocked(removeNames, removeIDs)
	if err != nil {
		return nil, err
	}

	if slices.ContainsFunc(add, func(z string) bool { return slices.Contains(remove, z) }) {
		return nil, fmt.Errorf("%w: a zone cannot be added and removed together", ErrInvalidParameterCombination)
	}

	for _, z := range remove {
		if !slices.Contains(a.AvailabilityZones, z) {
			return nil, fmt.Errorf("%w: %s is not part of the attachment", ErrInvalidParameter, z)
		}
	}

	zones := slices.DeleteFunc(
		slices.Clone(a.AvailabilityZones),
		func(z string) bool { return slices.Contains(remove, z) },
	)
	zones = append(zones, add...)
	slices.Sort(zones)
	zones = slices.Compact(zones)

	if len(zones) == 0 {
		return nil, fmt.Errorf("%w: an attachment needs at least one Availability Zone", ErrInvalidParameter)
	}

	a.AvailabilityZones = zones
	cp := cloneNetworkFunctionAttachment(a)

	return &cp, nil
}

// DeleteTransitGatewayNetworkFunctionAttachment deletes an available attachment.
func (b *InMemoryBackend) DeleteTransitGatewayNetworkFunctionAttachment(
	id string,
) (*TransitGatewayNetworkFunctionAttachment, error) {
	if err := requireParam("TransitGatewayAttachmentId", id); err != nil {
		return nil, err
	}

	b.mu.Lock("DeleteTransitGatewayNetworkFunctionAttachment")
	defer b.mu.Unlock()

	a, ok := b.tgwNetworkFunctionAttachments.Get(id)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrTransitGatewayNetworkFunctionAttachmentNotFound, id)
	}

	if a.State != stateAvailable && a.State != tgwStatePendingAcceptance {
		return nil, fmt.Errorf("%w: attachment %s cannot be deleted in state %s", ErrIncorrectState, id, a.State)
	}

	cp := cloneNetworkFunctionAttachment(a)
	cp.State = tgwStateDeleting

	b.tgwNetworkFunctionAttachments.Delete(id)
	delete(b.tags, id)

	return &cp, nil
}

// DescribeTransitGatewayNetworkFunctionAttachments returns the named attachments, or all of them.
func (b *InMemoryBackend) DescribeTransitGatewayNetworkFunctionAttachments(
	ids []string,
) ([]TransitGatewayNetworkFunctionAttachment, error) {
	b.mu.RLock("DescribeTransitGatewayNetworkFunctionAttachments")
	defer b.mu.RUnlock()

	rows, err := listByIDs(b.tgwNetworkFunctionAttachments, ids, ErrTransitGatewayNetworkFunctionAttachmentNotFound)
	if err != nil {
		return nil, err
	}

	for i := range rows {
		rows[i] = cloneNetworkFunctionAttachment(&rows[i])
	}

	return rows, nil
}
