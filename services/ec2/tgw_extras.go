package ec2

import (
	"fmt"
	"net/netip"
	"slices"
	"sort"
	"strings"
)

const (
	tgwNatSupportEnabled   = "enabled"
	tgwNatSupportDisabled  = "disabled"
	tgwNatValueEnable      = "enable"
	tgwNatValueDisable     = "disable"
	tgwNatRuleActivated    = "activated"
	tgwNatRuleDeactivated  = "deactivated"
	tgwNatMaxRules         = 50
	tgwNatMaxRuleNumber    = 32766
	tgwMultipathAlwaysOn   = "always-on"
	tgwMultipathEnabled    = "enabled"
	tgwMultipathPending    = "pending"
	tgwMultipathDisabled   = "disabled"
	snapshotKmsKeyMaxCount = 5
)

// TransitGatewayNatRule translates the source addresses of an attachment.
type TransitGatewayNatRule struct {
	MatchSourceCidr string `json:"matchSourceCidr,omitempty"`
	NatCidr         string `json:"natCidr,omitempty"`
	RuleNumber      int32  `json:"ruleNumber"`
}

// TransitGatewayNatConfiguration is the NAT configuration of a transit gateway attachment.
type TransitGatewayNatConfiguration struct {
	AttachmentID          string                  `json:"attachmentId,omitempty"`
	NatGatewaySupport     string                  `json:"natGatewaySupport,omitempty"`
	NatSystemRouteSupport string                  `json:"natSystemRouteSupport,omitempty"`
	Rules                 []TransitGatewayNatRule `json:"rules,omitempty"`
}

// TransitGatewayNatConfigurationUpdate is a ModifyTransitGatewayAttachmentNatConfiguration request.
type TransitGatewayNatConfigurationUpdate struct {
	ResetRules            *bool
	NatGatewaySupport     string
	NatSystemRouteSupport string
	Rules                 []TransitGatewayNatRule
	RulesSet              bool
}

func defaultTgwNatConfiguration(attachmentID string) *TransitGatewayNatConfiguration {
	return &TransitGatewayNatConfiguration{
		AttachmentID: attachmentID, NatGatewaySupport: tgwNatSupportDisabled, NatSystemRouteSupport: tgwNatValueEnable,
	}
}

func (b *InMemoryBackend) tgwAttachmentExistsLocked(id string) bool {
	return b.tgwVpcAttachments.Has(id) || b.tgwPeeringAttachments.Has(id) ||
		b.tgwConnects.Has(id) || b.tgwClientVpnAttachments.Has(id)
}

// GetTransitGatewayAttachmentNatConfiguration returns the NAT configuration of an attachment.
func (b *InMemoryBackend) GetTransitGatewayAttachmentNatConfiguration(
	attachmentID string,
) (*TransitGatewayNatConfiguration, error) {
	if err := requireParam("TransitGatewayAttachmentId", attachmentID); err != nil {
		return nil, err
	}

	b.mu.RLock("GetTransitGatewayAttachmentNatConfiguration")
	defer b.mu.RUnlock()

	if !b.tgwAttachmentExistsLocked(attachmentID) {
		return nil, fmt.Errorf("%w: %s", ErrTransitGatewayAttachmentNotFound, attachmentID)
	}

	cfg, ok := b.tgwNatConfigurations.Get(attachmentID)
	if !ok {
		cfg = defaultTgwNatConfiguration(attachmentID)
	}

	out := *cfg
	out.Rules = slices.Clone(cfg.Rules)

	return &out, nil
}

func validateTgwNatRules(rules []TransitGatewayNatRule) error {
	if len(rules) > tgwNatMaxRules {
		return fmt.Errorf("%w: at most %d NAT gateway rules are allowed", ErrInvalidParameter, tgwNatMaxRules)
	}

	private := []netip.Prefix{
		netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("172.16.0.0/12"),
		netip.MustParsePrefix("192.168.0.0/16"), netip.MustParsePrefix("100.64.0.0/10"),
	}
	blocked := []netip.Prefix{netip.MustParsePrefix("224.0.0.0/4"), netip.MustParsePrefix("169.254.0.0/16")}
	seen := make(map[int32]bool, len(rules))
	nats := make([]netip.Prefix, 0, len(rules))

	for _, r := range rules {
		match, err := parseCanonicalPrefix("MatchSourceCidr", r.MatchSourceCidr, false)
		if err != nil {
			return err
		}

		nat, err := parseCanonicalPrefix("NatCidr", r.NatCidr, false)
		if err != nil {
			return err
		}

		switch {
		case r.RuleNumber < 1 || r.RuleNumber > tgwNatMaxRuleNumber || seen[r.RuleNumber]:
			return fmt.Errorf(
				"%w: RuleNumber %d must be unique and from 1 to %d",
				ErrInvalidParameter,
				r.RuleNumber,
				tgwNatMaxRuleNumber,
			)
		case match.Bits() != nat.Bits():
			return fmt.Errorf("%w: NatCidr must have the same prefix length as MatchSourceCidr", ErrInvalidParameter)
		case !coveredByAny(nat, private):
			return fmt.Errorf("%w: NatCidr %s must be in a private or shared address range", ErrInvalidParameter, nat)
		case slices.ContainsFunc(blocked, match.Overlaps):
			return fmt.Errorf("%w: MatchSourceCidr %s overlaps a reserved range", ErrInvalidParameter, match)
		case slices.ContainsFunc(nats, nat.Overlaps):
			return fmt.Errorf("%w: NatCidr %s overlaps another rule", ErrInvalidParameter, nat)
		}

		seen[r.RuleNumber] = true
		nats = append(nats, nat)
	}

	return nil
}

func validateTgwNatValues(u TransitGatewayNatConfigurationUpdate) error {
	for _, v := range []string{u.NatGatewaySupport, u.NatSystemRouteSupport} {
		if v != "" && v != tgwNatValueEnable && v != tgwNatValueDisable {
			return fmt.Errorf("%w: %q is not valid, use enable or disable", ErrInvalidParameter, v)
		}
	}

	if u.ResetRules != nil && *u.ResetRules && u.RulesSet {
		return fmt.Errorf(
			"%w: ResetNatGatewayRules cannot be combined with NatGatewayRules",
			ErrInvalidParameterCombination,
		)
	}

	return nil
}

// ModifyTransitGatewayAttachmentNatConfiguration changes the NAT configuration of an attachment.
func (b *InMemoryBackend) ModifyTransitGatewayAttachmentNatConfiguration(
	attachmentID string, u TransitGatewayNatConfigurationUpdate,
) (*TransitGatewayNatConfiguration, error) {
	if err := requireParam("TransitGatewayAttachmentId", attachmentID); err != nil {
		return nil, err
	}

	if err := validateTgwNatValues(u); err != nil {
		return nil, err
	}

	if u.RulesSet {
		if err := validateTgwNatRules(u.Rules); err != nil {
			return nil, err
		}
	}

	b.mu.Lock("ModifyTransitGatewayAttachmentNatConfiguration")
	defer b.mu.Unlock()

	if !b.tgwAttachmentExistsLocked(attachmentID) {
		return nil, fmt.Errorf("%w: %s", ErrTransitGatewayAttachmentNotFound, attachmentID)
	}

	cfg, ok := b.tgwNatConfigurations.Get(attachmentID)
	if !ok {
		cfg = defaultTgwNatConfiguration(attachmentID)
	}

	next := *cfg
	next.Rules = slices.Clone(cfg.Rules)

	if err := b.applyTgwNatUpdateLocked(&next, attachmentID, u); err != nil {
		return nil, err
	}

	b.tgwNatConfigurations.Put(&next)

	out := next
	out.Rules = slices.Clone(next.Rules)

	return &out, nil
}

func (b *InMemoryBackend) applyTgwNatUpdateLocked(
	next *TransitGatewayNatConfiguration, attachmentID string, u TransitGatewayNatConfigurationUpdate,
) error {
	switch {
	case u.ResetRules != nil && *u.ResetRules:
		next.Rules = nil
	case u.RulesSet:
		next.Rules = slices.Clone(u.Rules)
		sort.Slice(next.Rules, func(i, j int) bool { return next.Rules[i].RuleNumber < next.Rules[j].RuleNumber })
	}

	if u.NatGatewaySupport != "" {
		next.NatGatewaySupport = tgwNatSupportDisabled
		if u.NatGatewaySupport == tgwNatValueEnable {
			next.NatGatewaySupport = tgwNatSupportEnabled
		}
	}

	if next.NatGatewaySupport == tgwNatSupportEnabled && len(next.Rules) == 0 {
		return fmt.Errorf("%w: NAT gateway support needs at least one NAT gateway rule", ErrInvalidParameter)
	}

	if u.NatSystemRouteSupport != "" {
		if b.tgwVpcAttachments.Has(attachmentID) && u.NatSystemRouteSupport != tgwNatValueEnable {
			return fmt.Errorf("%w: a VPC attachment always installs the NAT system routes", ErrInvalidParameter)
		}

		next.NatSystemRouteSupport = u.NatSystemRouteSupport
	}

	return nil
}

// TgwNatRuleState is the reported state of a NAT rule given the attachment's support setting.
func TgwNatRuleState(support string) string {
	if support == tgwNatSupportEnabled {
		return tgwNatRuleActivated
	}

	return tgwNatRuleDeactivated
}

// TransitGatewayPeeringMultipathUpdate is a ModifyTransitGatewayPeeringAttachment request.
type TransitGatewayPeeringMultipathUpdate struct {
	Allow *bool
	Mode  string
}

func peeringMultipathStatus(att *TransitGatewayPeeringAttachment) string {
	switch {
	case att.RequesterAllowMultipathResilience && att.AccepterAllowMultipathResilience:
		return tgwMultipathEnabled
	case att.RequesterAllowMultipathResilience || att.AccepterAllowMultipathResilience:
		return tgwMultipathPending
	default:
		return tgwMultipathDisabled
	}
}

func (b *InMemoryBackend) modifyTransitGatewayPeeringAttachmentLocal(
	id string, u TransitGatewayPeeringMultipathUpdate,
) (*TransitGatewayPeeringAttachment, error) {
	b.mu.Lock("ModifyTransitGatewayPeeringAttachment")
	defer b.mu.Unlock()

	att, ok := b.tgwPeeringAttachments.Get(id)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrTransitGatewayAttachmentNotFound, id)
	}

	if att.State != stateAvailable {
		return nil, fmt.Errorf("%w: the peering attachment must be available", ErrOperationNotPermitted)
	}

	if att.RequesterRegion == att.AccepterRegion {
		return nil, fmt.Errorf(
			"%w: multipath resilience isn't supported for a peering attachment in the same Region", ErrInvalidParameter,
		)
	}

	if err := applyPeeringMultipath(att, b.Region, u); err != nil {
		return nil, err
	}

	cp := *att

	return &cp, nil
}

func applyPeeringMultipath(
	att *TransitGatewayPeeringAttachment,
	region string,
	u TransitGatewayPeeringMultipathUpdate,
) error {
	if u.Allow == nil && u.Mode == "" {
		return fmt.Errorf("%w: specify Options", ErrMissingParameter)
	}

	if u.Mode != "" && u.Mode != tgwMultipathAlwaysOn {
		return fmt.Errorf("%w: MultipathResilienceMode %q is not valid", ErrInvalidParameter, u.Mode)
	}

	if u.Mode != "" && (u.Allow == nil || !*u.Allow) {
		return fmt.Errorf("%w: a mode requires AllowMultipathResilience", ErrInvalidParameterCombination)
	}

	allow, mode := u.Allow != nil && *u.Allow, ""
	if allow {
		mode = tgwMultipathAlwaysOn
	}

	switch region {
	case att.RequesterRegion:
		att.RequesterAllowMultipathResilience, att.RequesterMultipathResilienceMode = allow, mode
	case att.AccepterRegion:
		att.AccepterAllowMultipathResilience, att.AccepterMultipathResilienceMode = allow, mode
	default:
		return fmt.Errorf("%w: send the request in the Region of the side to modify", ErrInvalidParameter)
	}

	return nil
}

// ModifyTransitGatewayPeeringAttachment changes one side's multipath resilience and mirrors it.
func (b *InMemoryBackend) ModifyTransitGatewayPeeringAttachment(
	id string, u TransitGatewayPeeringMultipathUpdate,
) (*TransitGatewayPeeringAttachment, error) {
	if err := requireParam("TransitGatewayAttachmentId", id); err != nil {
		return nil, err
	}

	att, err := b.modifyTransitGatewayPeeringAttachmentLocal(id, u)
	if err != nil {
		return nil, err
	}

	if peer := b.peerRegionBackend(b.counterpartRegion(att.RequesterRegion, att.AccepterRegion)); peer != nil {
		peer.putTGWPeeringAttachmentMirror(att)
	}

	return att, nil
}

// AssociateKmsKeyID associates an additional KMS key with an encrypted snapshot.
func (b *InMemoryBackend) AssociateKmsKeyID(snapshotID, kmsKeyID string) error {
	if err := requireParam("SnapshotId", snapshotID); err != nil {
		return err
	}

	if err := requireParam("KmsKeyId", kmsKeyID); err != nil {
		return err
	}

	b.mu.Lock("AssociateKmsKeyId")
	defer b.mu.Unlock()

	snap, ok := b.snapshots.Get(snapshotID)
	if !ok {
		return fmt.Errorf("%w: %s", ErrSnapshotNotFound, snapshotID)
	}

	if !snap.Encrypted {
		return fmt.Errorf("%w: %s is not encrypted", ErrInvalidParameter, snapshotID)
	}

	if kmsKeyID == snap.KmsKeyID {
		return fmt.Errorf("%w: %s is the key of the snapshot", ErrInvalidParameter, kmsKeyID)
	}

	if slices.Contains(snap.AssociatedKmsKeyIDs, kmsKeyID) {
		return nil
	}

	if len(snap.AssociatedKmsKeyIDs) >= snapshotKmsKeyMaxCount {
		return fmt.Errorf(
			"%w: a snapshot can have at most %d associated KMS keys",
			ErrFcaLimitExceeded,
			snapshotKmsKeyMaxCount,
		)
	}

	snap.AssociatedKmsKeyIDs = append(slices.Clone(snap.AssociatedKmsKeyIDs), kmsKeyID)

	return nil
}

// DisassociateKmsKeyID removes an associated KMS key from a snapshot.
func (b *InMemoryBackend) DisassociateKmsKeyID(snapshotID, kmsKeyID string) error {
	if err := requireParam("SnapshotId", snapshotID); err != nil {
		return err
	}

	if err := requireParam("KmsKeyId", kmsKeyID); err != nil {
		return err
	}

	b.mu.Lock("DisassociateKmsKeyId")
	defer b.mu.Unlock()

	snap, ok := b.snapshots.Get(snapshotID)
	if !ok {
		return fmt.Errorf("%w: %s", ErrSnapshotNotFound, snapshotID)
	}

	if !slices.Contains(snap.AssociatedKmsKeyIDs, kmsKeyID) {
		return fmt.Errorf("%w: %s is not associated with %s", ErrInvalidParameter, kmsKeyID, snapshotID)
	}

	snap.AssociatedKmsKeyIDs = slices.DeleteFunc(
		slices.Clone(
			snap.AssociatedKmsKeyIDs,
		),
		func(k string) bool { return strings.EqualFold(k, kmsKeyID) && k == kmsKeyID },
	)

	return nil
}
