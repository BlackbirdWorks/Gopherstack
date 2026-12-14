package ec2

import (
	"errors"
	"fmt"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
)

var (
	// ErrSecondaryNetworkACLNotFound is returned when a secondary network ACL does not exist.
	ErrSecondaryNetworkACLNotFound = errors.New("InvalidSecondaryNetworkAclID.NotFound")

	// ErrSecondaryNetworkACLAssociationNotFound is returned when an ACL association does not exist.
	ErrSecondaryNetworkACLAssociationNotFound = errors.New("InvalidSecondaryNetworkAclAssociationID.NotFound")

	// ErrSecondaryNetworkACLEntryNotFound is returned when an ACL entry does not exist.
	ErrSecondaryNetworkACLEntryNotFound = errors.New("InvalidSecondaryNetworkAclEntry.NotFound")

	// ErrSecondaryNetworkACLEntryExists is returned when an ACL entry already exists.
	ErrSecondaryNetworkACLEntryExists = errors.New("SecondaryNetworkAclEntryAlreadyExists")
)

const (
	secondaryACLAddressIPv4 = "ipv4"
	secondaryACLAddressIPv6 = "ipv6"

	secondaryACLDirectionIngress = "ingress"
	secondaryACLDirectionEgress  = "egress"
	secondaryACLActionAllow      = "allow"
	secondaryACLActionDeny       = "deny"

	secondaryACLMaxRuleNumber = 32766
	secondaryACLMaxProtocol   = 255
	secondaryACLAllProtocols  = -1
	secondaryACLProtoICMP     = 1
	secondaryACLProtoTCP      = 6
	secondaryACLProtoUDP      = 17
	secondaryACLProtoICMPv6   = 58
	secondaryACLAllPorts      = -1
	maxTCPPort                = 65535
)

// SecondaryNetworkACL is a stateless packet filter for the secondary subnets of
// a virtual-edge secondary network.
type SecondaryNetworkACL struct {
	SecondaryNetworkACLID  string `json:"secondaryNetworkAclId,omitempty"`
	SecondaryNetworkACLArn string `json:"secondaryNetworkAclArn,omitempty"`
	SecondaryNetworkID     string `json:"secondaryNetworkId,omitempty"`
	OwnerID                string `json:"ownerId,omitempty"`
	AddressType            string `json:"addressType,omitempty"`
	State                  string `json:"state,omitempty"`
	AvailabilityZone       string `json:"availabilityZone,omitempty"`
	AvailabilityZoneID     string `json:"availabilityZoneId,omitempty"`
	ClientToken            string `json:"clientToken,omitempty"`
}

// SecondaryNetworkACLAssociation binds a secondary network ACL to a secondary subnet.
type SecondaryNetworkACLAssociation struct {
	AssociationID      string `json:"associationId,omitempty"`
	AssociationArn     string `json:"associationArn,omitempty"`
	ACLID              string `json:"aclId,omitempty"`
	SecondarySubnetID  string `json:"secondarySubnetId,omitempty"`
	OwnerID            string `json:"ownerId,omitempty"`
	State              string `json:"state,omitempty"`
	AvailabilityZone   string `json:"availabilityZone,omitempty"`
	AvailabilityZoneID string `json:"availabilityZoneId,omitempty"`
	ClientToken        string `json:"clientToken,omitempty"`
}

// SecondaryNetworkACLEntry is one numbered rule of a secondary network ACL.
type SecondaryNetworkACLEntry struct {
	ACLID         string `json:"aclId,omitempty"`
	OwnerID       string `json:"ownerId,omitempty"`
	Direction     string `json:"direction,omitempty"`
	Action        string `json:"action,omitempty"`
	Ipv4CidrBlock string `json:"ipv4CidrBlock,omitempty"`
	Ipv6CidrBlock string `json:"ipv6CidrBlock,omitempty"`
	RuleNumber    int32  `json:"ruleNumber,omitempty"`
	Protocol      int32  `json:"protocol"`
	PortFrom      int32  `json:"portFrom"`
	PortTo        int32  `json:"portTo"`
	IcmpType      int32  `json:"icmpType"`
	IcmpCode      int32  `json:"icmpCode"`
}

// SecondaryNetworkACLEntrySpec is one entry of a CreateSecondaryNetworkACLEntries request.
type SecondaryNetworkACLEntrySpec struct {
	Protocol      *int32
	RuleNumber    *int32
	PortFrom      *int32
	PortTo        *int32
	IcmpType      *int32
	IcmpCode      *int32
	Direction     string
	Action        string
	Ipv4CidrBlock string
	Ipv6CidrBlock string
}

// SecondaryNetworkACLEntryKey identifies an entry by direction and rule number.
type SecondaryNetworkACLEntryKey struct {
	RuleNumber *int32
	Direction  string
}

func secondaryACLEntryKey(aclID, direction string, rule int32) string {
	return fmt.Sprintf("%s/%s/%d", aclID, direction, rule)
}

func secondaryACLEntryRowKey(e *SecondaryNetworkACLEntry) string {
	return secondaryACLEntryKey(e.ACLID, e.Direction, e.RuleNumber)
}

func (b *InMemoryBackend) requireVirtualEdgeNetworkLocked(id string) (*SecondaryNetwork, error) {
	if err := requireParam("SecondaryNetworkId", id); err != nil {
		return nil, err
	}

	net, ok := b.secondaryNetworks.Get(id)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrSecondaryNetworkNotFound, id)
	}

	if net.Type != secondaryNetworkTypeVirtualEdge {
		return nil, fmt.Errorf("%w: %s is not a virtual-edge secondary network", ErrInvalidParameter, id)
	}

	return net, nil
}

// CreateSecondaryNetworkACL creates a secondary network ACL in a virtual-edge secondary network.
func (b *InMemoryBackend) CreateSecondaryNetworkACL(
	networkID, addressType, clientToken string, tags map[string]string,
) (*SecondaryNetworkACL, error) {
	switch addressType {
	case "":
		addressType = secondaryACLAddressIPv4
	case secondaryACLAddressIPv4, secondaryACLAddressIPv6:
	default:
		return nil, fmt.Errorf("%w: AddressType %q is not valid", ErrInvalidParameter, addressType)
	}

	b.mu.Lock("CreateSecondaryNetworkAcl")
	defer b.mu.Unlock()

	net, err := b.requireVirtualEdgeNetworkLocked(networkID)
	if err != nil {
		return nil, err
	}

	if clientToken != "" {
		for _, a := range b.secondaryNetworkACLs.All() {
			if a.ClientToken == clientToken {
				cp := *a

				return &cp, nil
			}
		}
	}

	id := awsid.New("secnacl-")
	acl := &SecondaryNetworkACL{
		SecondaryNetworkACLID:  id,
		SecondaryNetworkACLArn: arn.Build("ec2", b.Region, b.AccountID, "secondary-network-acl/"+id),
		SecondaryNetworkID:     networkID,
		OwnerID:                b.AccountID,
		AddressType:            addressType,
		State:                  secondaryStateCreateComplete,
		AvailabilityZone:       net.AvailabilityZone,
		AvailabilityZoneID:     net.AvailabilityZoneID,
		ClientToken:            clientToken,
	}
	b.secondaryNetworkACLs.Put(acl)
	b.setTagsLocked(id, tags)

	cp := *acl

	return &cp, nil
}

// DeleteSecondaryNetworkACL deletes an ACL that has no associations, with its entries.
func (b *InMemoryBackend) DeleteSecondaryNetworkACL(id string) (*SecondaryNetworkACL, error) {
	if err := requireParam("SecondaryNetworkAclId", id); err != nil {
		return nil, err
	}

	b.mu.Lock("DeleteSecondaryNetworkAcl")
	defer b.mu.Unlock()

	acl, ok := b.secondaryNetworkACLs.Get(id)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrSecondaryNetworkACLNotFound, id)
	}

	for _, assoc := range b.secondaryNetworkACLAssociations.All() {
		if assoc.ACLID == id {
			return nil, fmt.Errorf("%w: %s still has associations", ErrDependencyViolation, id)
		}
	}

	for _, e := range b.secondaryNetworkACLEntries.All() {
		if e.ACLID == id {
			b.secondaryNetworkACLEntries.Delete(secondaryACLEntryRowKey(e))
		}
	}

	out := *acl
	out.State = secondaryStateDeleteComplete

	b.secondaryNetworkACLs.Delete(id)
	delete(b.tags, id)

	return &out, nil
}

// DescribeSecondaryNetworkACLs returns the named ACLs, or all of them.
func (b *InMemoryBackend) DescribeSecondaryNetworkACLs(ids []string) ([]SecondaryNetworkACL, error) {
	b.mu.RLock("DescribeSecondaryNetworkAcls")
	defer b.mu.RUnlock()

	return listByIDs(b.secondaryNetworkACLs, ids, ErrSecondaryNetworkACLNotFound)
}

// CreateSecondaryNetworkACLAssociation associates an ACL with a secondary subnet of the same network.
func (b *InMemoryBackend) CreateSecondaryNetworkACLAssociation(
	aclID, subnetID, clientToken string, tags map[string]string,
) (*SecondaryNetworkACLAssociation, error) {
	if err := requireParam("SecondaryNetworkAclId", aclID); err != nil {
		return nil, err
	}

	if err := requireParam("SecondarySubnetId", subnetID); err != nil {
		return nil, err
	}

	b.mu.Lock("CreateSecondaryNetworkAclAssociation")
	defer b.mu.Unlock()

	acl, ok := b.secondaryNetworkACLs.Get(aclID)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrSecondaryNetworkACLNotFound, aclID)
	}

	sub, ok := b.secondarySubnets.Get(subnetID)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrSecondarySubnetNotFound, subnetID)
	}

	if err := b.checkACLAssociationLocked(acl, sub); err != nil {
		return nil, err
	}

	if clientToken != "" {
		for _, a := range b.secondaryNetworkACLAssociations.All() {
			if a.ClientToken == clientToken {
				cp := *a

				return &cp, nil
			}
		}
	}

	id := awsid.New("secnacl-assoc-")
	assoc := &SecondaryNetworkACLAssociation{
		AssociationID:      id,
		AssociationArn:     arn.Build("ec2", b.Region, b.AccountID, "secondary-network-acl-association/"+id),
		ACLID:              aclID,
		SecondarySubnetID:  subnetID,
		OwnerID:            b.AccountID,
		State:              secondaryStateCreateComplete,
		AvailabilityZone:   sub.AvailabilityZone,
		AvailabilityZoneID: sub.AvailabilityZoneID,
		ClientToken:        clientToken,
	}
	b.secondaryNetworkACLAssociations.Put(assoc)
	b.setTagsLocked(id, tags)

	cp := *assoc

	return &cp, nil
}

func (b *InMemoryBackend) checkACLAssociationLocked(acl *SecondaryNetworkACL, sub *SecondarySubnet) error {
	if sub.SecondaryNetworkID != acl.SecondaryNetworkID {
		return fmt.Errorf(
			"%w: the ACL and the subnet must belong to the same secondary network", ErrInvalidParameter,
		)
	}

	hasV4 := len(sub.Ipv4CidrBlockAssociations) > 0
	hasV6 := len(sub.Ipv6CidrBlockAssociations) > 0

	if (acl.AddressType == secondaryACLAddressIPv4 && !hasV4) ||
		(acl.AddressType == secondaryACLAddressIPv6 && !hasV6) {
		return fmt.Errorf(
			"%w: the %s ACL does not match the CIDR blocks of the subnet", ErrInvalidParameter, acl.AddressType,
		)
	}

	for _, a := range b.secondaryNetworkACLAssociations.All() {
		if a.SecondarySubnetID != sub.SecondarySubnetID {
			continue
		}

		if other, ok := b.secondaryNetworkACLs.Get(a.ACLID); ok && other.AddressType == acl.AddressType {
			return fmt.Errorf(
				"%w: %s already has a %s ACL association", ErrResourceAlreadyAssociated,
				sub.SecondarySubnetID, acl.AddressType,
			)
		}
	}

	return nil
}

// DeleteSecondaryNetworkACLAssociation removes an ACL association.
func (b *InMemoryBackend) DeleteSecondaryNetworkACLAssociation(id string) (*SecondaryNetworkACLAssociation, error) {
	if err := requireParam("SecondaryNetworkAclAssociationId", id); err != nil {
		return nil, err
	}

	b.mu.Lock("DeleteSecondaryNetworkAclAssociation")
	defer b.mu.Unlock()

	assoc, ok := b.secondaryNetworkACLAssociations.Get(id)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrSecondaryNetworkACLAssociationNotFound, id)
	}

	out := *assoc
	out.State = secondaryStateDeleteComplete

	b.secondaryNetworkACLAssociations.Delete(id)
	delete(b.tags, id)

	return &out, nil
}

// DescribeSecondaryNetworkACLAssociations returns the named associations, or all of them.
func (b *InMemoryBackend) DescribeSecondaryNetworkACLAssociations(
	ids []string,
) ([]SecondaryNetworkACLAssociation, error) {
	b.mu.RLock("DescribeSecondaryNetworkAclAssociations")
	defer b.mu.RUnlock()

	return listByIDs(b.secondaryNetworkACLAssociations, ids, ErrSecondaryNetworkACLAssociationNotFound)
}

func validateSecondaryACLEntry(acl *SecondaryNetworkACL, spec SecondaryNetworkACLEntrySpec) error {
	if spec.RuleNumber == nil || *spec.RuleNumber < 1 || *spec.RuleNumber > secondaryACLMaxRuleNumber {
		return fmt.Errorf("%w: RuleNumber must be from 1 to %d", ErrInvalidParameter, secondaryACLMaxRuleNumber)
	}

	if spec.Direction != secondaryACLDirectionIngress && spec.Direction != secondaryACLDirectionEgress {
		return fmt.Errorf("%w: Direction must be ingress or egress", ErrInvalidParameter)
	}

	if spec.Action != secondaryACLActionAllow && spec.Action != secondaryACLActionDeny {
		return fmt.Errorf("%w: Action must be allow or deny", ErrInvalidParameter)
	}

	if spec.Protocol == nil || *spec.Protocol < secondaryACLAllProtocols || *spec.Protocol > secondaryACLMaxProtocol {
		return fmt.Errorf("%w: Protocol must be -1 or from 0 to %d", ErrInvalidParameter, secondaryACLMaxProtocol)
	}

	if (spec.Ipv4CidrBlock == "") == (spec.Ipv6CidrBlock == "") {
		return fmt.Errorf("%w: specify either Ipv4CidrBlock or Ipv6CidrBlock", ErrInvalidParameter)
	}

	if (spec.Ipv4CidrBlock != "") != (acl.AddressType == secondaryACLAddressIPv4) {
		return fmt.Errorf("%w: the CIDR block must match the %s ACL", ErrInvalidParameter, acl.AddressType)
	}

	return validateSecondaryACLEntryPorts(spec)
}

func validateSecondaryACLEntryPorts(spec SecondaryNetworkACLEntrySpec) error {
	proto := *spec.Protocol
	portedProto := proto == secondaryACLProtoTCP || proto == secondaryACLProtoUDP
	icmpProto := proto == secondaryACLProtoICMP || proto == secondaryACLProtoICMPv6
	hasPorts := spec.PortFrom != nil || spec.PortTo != nil
	hasIcmp := spec.IcmpType != nil || spec.IcmpCode != nil

	if portedProto != hasPorts || (portedProto && (spec.PortFrom == nil || spec.PortTo == nil)) {
		return fmt.Errorf("%w: a port range is required for TCP and UDP only", ErrInvalidParameter)
	}

	if portedProto && !validSecondaryACLPortRange(*spec.PortFrom, *spec.PortTo) {
		return fmt.Errorf("%w: invalid port range", ErrInvalidParameter)
	}

	if icmpProto != hasIcmp || (icmpProto && (spec.IcmpType == nil || spec.IcmpCode == nil)) {
		return fmt.Errorf("%w: an ICMP type and code is required for ICMP and ICMPv6 only", ErrInvalidParameter)
	}

	return nil
}

func validSecondaryACLPortRange(from, to int32) bool {
	return from >= 0 && to <= maxTCPPort && from <= to
}

func secondaryACLEntryFromSpec(owner, aclID string, spec SecondaryNetworkACLEntrySpec) *SecondaryNetworkACLEntry {
	e := &SecondaryNetworkACLEntry{
		ACLID: aclID, OwnerID: owner, Direction: spec.Direction, Action: spec.Action,
		Ipv4CidrBlock: spec.Ipv4CidrBlock, Ipv6CidrBlock: spec.Ipv6CidrBlock,
		RuleNumber: *spec.RuleNumber, Protocol: *spec.Protocol,
		PortFrom: secondaryACLAllPorts, PortTo: secondaryACLAllPorts,
		IcmpType: secondaryACLAllPorts, IcmpCode: secondaryACLAllPorts,
	}

	if spec.PortFrom != nil {
		e.PortFrom, e.PortTo = *spec.PortFrom, *spec.PortTo
	}

	if spec.IcmpType != nil {
		e.IcmpType, e.IcmpCode = *spec.IcmpType, *spec.IcmpCode
	}

	return e
}

// CreateSecondaryNetworkACLEntries adds entries to an ACL, all or none.
func (b *InMemoryBackend) CreateSecondaryNetworkACLEntries(
	aclID string, specs []SecondaryNetworkACLEntrySpec,
) ([]SecondaryNetworkACLEntry, error) {
	if err := requireParam("SecondaryNetworkAclId", aclID); err != nil {
		return nil, err
	}

	if len(specs) == 0 {
		return nil, fmt.Errorf("%w: at least one Entry is required", ErrMissingParameter)
	}

	b.mu.Lock("CreateSecondaryNetworkAclEntries")
	defer b.mu.Unlock()

	acl, ok := b.secondaryNetworkACLs.Get(aclID)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrSecondaryNetworkACLNotFound, aclID)
	}

	rows := make([]*SecondaryNetworkACLEntry, 0, len(specs))
	seen := make(map[string]bool, len(specs))

	for _, spec := range specs {
		if err := validateSecondaryACLEntry(acl, spec); err != nil {
			return nil, err
		}

		row := secondaryACLEntryFromSpec(b.AccountID, aclID, spec)
		key := secondaryACLEntryRowKey(row)

		if seen[key] || b.secondaryNetworkACLEntries.Has(key) {
			return nil, fmt.Errorf(
				"%w: %s rule %d", ErrSecondaryNetworkACLEntryExists, row.Direction, row.RuleNumber,
			)
		}

		seen[key] = true
		rows = append(rows, row)
	}

	out := make([]SecondaryNetworkACLEntry, 0, len(rows))

	for _, row := range rows {
		b.secondaryNetworkACLEntries.Put(row)
		out = append(out, *row)
	}

	return out, nil
}

// DeleteSecondaryNetworkACLEntries removes entries by direction and rule number, all or none.
func (b *InMemoryBackend) DeleteSecondaryNetworkACLEntries(
	aclID string, keys []SecondaryNetworkACLEntryKey,
) ([]SecondaryNetworkACLEntry, error) {
	if err := requireParam("SecondaryNetworkAclId", aclID); err != nil {
		return nil, err
	}

	if len(keys) == 0 {
		return nil, fmt.Errorf("%w: at least one Entry is required", ErrMissingParameter)
	}

	b.mu.Lock("DeleteSecondaryNetworkAclEntries")
	defer b.mu.Unlock()

	if !b.secondaryNetworkACLs.Has(aclID) {
		return nil, fmt.Errorf("%w: %s", ErrSecondaryNetworkACLNotFound, aclID)
	}

	rows := make([]*SecondaryNetworkACLEntry, 0, len(keys))

	for _, k := range keys {
		if k.RuleNumber == nil ||
			(k.Direction != secondaryACLDirectionIngress && k.Direction != secondaryACLDirectionEgress) {
			return nil, fmt.Errorf("%w: each Entry needs a Direction and RuleNumber", ErrInvalidParameter)
		}

		row, ok := b.secondaryNetworkACLEntries.Get(secondaryACLEntryKey(aclID, k.Direction, *k.RuleNumber))
		if !ok {
			return nil, fmt.Errorf("%w: %s rule %d", ErrSecondaryNetworkACLEntryNotFound, k.Direction, *k.RuleNumber)
		}

		rows = append(rows, row)
	}

	out := make([]SecondaryNetworkACLEntry, 0, len(rows))

	for _, row := range rows {
		out = append(out, *row)
		b.secondaryNetworkACLEntries.Delete(secondaryACLEntryRowKey(row))
	}

	return out, nil
}

// DescribeSecondaryNetworkACLEntries returns every entry of every ACL.
func (b *InMemoryBackend) DescribeSecondaryNetworkACLEntries() []SecondaryNetworkACLEntry {
	b.mu.RLock("DescribeSecondaryNetworkAclEntries")
	defer b.mu.RUnlock()

	out, _ := listByIDs(b.secondaryNetworkACLEntries, nil, ErrSecondaryNetworkACLEntryNotFound)

	return out
}

func (b *InMemoryBackend) secondarySubnetHasACLAssociationLocked(subnetID string) bool {
	for _, a := range b.secondaryNetworkACLAssociations.All() {
		if a.SecondarySubnetID == subnetID {
			return true
		}
	}

	return false
}
