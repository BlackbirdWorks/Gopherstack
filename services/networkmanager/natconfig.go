package networkmanager

import (
	"fmt"
	"net/netip"
	"slices"
	"sort"
	"strconv"

	"github.com/blackbirdworks/gopherstack/pkgs/page"
)

const (
	natSupportEnabled                     = "ENABLED"
	natSupportEnabling                    = "ENABLING"
	natSupportDisabled                    = "DISABLED"
	natSupportDisabling                   = "DISABLING"
	natSupportPendingAttachmentAcceptance = "PENDING_ATTACHMENT_ACCEPTANCE"

	natValueEnable  = "ENABLE"
	natValueDisable = "DISABLE"

	natRuleCreating                    = "CREATING"
	natRuleModifying                   = "MODIFYING"
	natRuleDeleting                    = "DELETING"
	natRuleActivated                   = "ACTIVATED"
	natRuleDeactivated                 = "DEACTIVATED"
	natRulePendingAttachmentAcceptance = "PENDING_ATTACHMENT_ACCEPTANCE"

	maxNatRules          = 50
	maxNatRuleNumber     = 32766
	maxNatFilterValues   = 10
	attachmentStatePTA   = "PENDING_TAG_ACCEPTANCE"
	filterNatSupport     = "nat-gateway-support"
	filterNatSystemRoute = "nat-system-route-support"
	filterRuleNumber     = "rule-number"
	filterMatchSource    = "match-source-cidr"
	filterNatCidr        = "nat-cidr"
	filterNatRuleState   = "nat-rule-state"
)

// NatRule is one NAT rule of an attachment.
type NatRule struct {
	MatchSourceCidr string
	NatCidr         string
	State           string
	RuleNumber      int32
}

// NatRuleRequest is one rule of an UpdateAttachmentNatConfiguration request.
type NatRuleRequest struct {
	MatchSourceCidr string
	NatCidr         string
	RuleNumber      int32
}

// NatConfigUpdate carries the optional members of UpdateAttachmentNatConfiguration.
type NatConfigUpdate struct {
	SystemRouteSupport *bool
	GatewaySupport     string
	Rules              []NatRuleRequest
	RulesSet           bool
}

// AttachmentNatConfiguration is the NAT view of one attachment.
type AttachmentNatConfiguration struct {
	SystemRouteSupport *bool
	AttachmentID       string
	GatewaySupport     string
	Rules              []NatRule
}

func natPrivateRanges() []netip.Prefix {
	return []netip.Prefix{
		netip.MustParsePrefix("10.0.0.0/8"),
		netip.MustParsePrefix("172.16.0.0/12"),
		netip.MustParsePrefix("192.168.0.0/16"),
		netip.MustParsePrefix("100.64.0.0/10"),
	}
}

func parseNatCIDR(name, v string) (netip.Prefix, error) {
	p, err := netip.ParsePrefix(v)
	if err != nil || !p.Addr().Is4() || p.Masked() != p {
		return netip.Prefix{}, validationError(name + " must be a valid IPv4 CIDR block")
	}

	return p, nil
}

func validateNatRule(r NatRuleRequest) (netip.Prefix, error) {
	if r.RuleNumber < 1 || r.RuleNumber > maxNatRuleNumber {
		return netip.Prefix{}, validationError(
			fmt.Sprintf("RuleNumber must be between 1 and %d", maxNatRuleNumber))
	}

	match, err := parseNatCIDR("MatchSourceCidr", r.MatchSourceCidr)
	if err != nil {
		return netip.Prefix{}, err
	}

	if match.Overlaps(netip.MustParsePrefix("224.0.0.0/4")) {
		return netip.Prefix{}, validationError("MatchSourceCidr can't overlap the multicast range")
	}

	nat, err := parseNatCIDR("NatCidr", r.NatCidr)
	if err != nil {
		return netip.Prefix{}, err
	}

	if match.Bits() != nat.Bits() {
		return netip.Prefix{}, validationError("NatCidr must have the same prefix length as MatchSourceCidr")
	}

	for _, rng := range natPrivateRanges() {
		if rng.Bits() <= nat.Bits() && rng.Contains(nat.Addr()) {
			return nat, nil
		}
	}

	return netip.Prefix{}, validationError("NatCidr must be within a private (RFC 1918) or shared (RFC 6598) range")
}

func validateNatRules(rules []NatRuleRequest) error {
	if len(rules) > maxNatRules {
		return validationError(fmt.Sprintf("NatGatewayRules accepts at most %d rules", maxNatRules))
	}

	seen := make(map[int32]bool, len(rules))
	nats := make([]netip.Prefix, 0, len(rules))

	for _, r := range rules {
		nat, err := validateNatRule(r)
		if err != nil {
			return err
		}

		if seen[r.RuleNumber] {
			return validationError(fmt.Sprintf("RuleNumber %d is used by more than one rule", r.RuleNumber))
		}

		seen[r.RuleNumber] = true

		for _, other := range nats {
			if other.Overlaps(nat) {
				return validationError("The NatCidr blocks of the rules can't overlap")
			}
		}

		nats = append(nats, nat)
	}

	return nil
}

func validateNatUpdate(u NatConfigUpdate) error {
	if u.GatewaySupport != "" && u.GatewaySupport != natValueEnable && u.GatewaySupport != natValueDisable {
		return validationError("NatGatewaySupport must be ENABLE or DISABLE")
	}

	if u.GatewaySupport == "" && u.SystemRouteSupport == nil && !u.RulesSet {
		return validationError("Specify at least one of NatGatewaySupport, NatSystemRouteSupport, or NatGatewayRules")
	}

	return validateNatRules(u.Rules)
}

func natSupportActive(state string) bool {
	return state == natSupportEnabled || state == natSupportEnabling ||
		state == natSupportPendingAttachmentAcceptance
}

// mergeNatRules returns the new rule set: requested rules replace by number, absent ones are
// marked DELETING.
func mergeNatRules(existing []NatRule, req []NatRuleRequest, pending bool) []NatRule {
	byNumber := make(map[int32]NatRule, len(existing))
	for _, r := range existing {
		byNumber[r.RuleNumber] = r
	}

	out := make([]NatRule, 0, len(req)+len(existing))
	kept := make(map[int32]bool, len(req))

	for _, r := range req {
		kept[r.RuleNumber] = true
		rule := NatRule{
			RuleNumber: r.RuleNumber, MatchSourceCidr: r.MatchSourceCidr, NatCidr: r.NatCidr,
			State: natRuleCreating,
		}

		if old, ok := byNumber[r.RuleNumber]; ok {
			rule.State = old.State
			if old.MatchSourceCidr != r.MatchSourceCidr || old.NatCidr != r.NatCidr {
				rule.State = natRuleModifying
			}
		}

		out = append(out, rule)
	}

	if !pending {
		for _, r := range existing {
			if !kept[r.RuleNumber] {
				r.State = natRuleDeleting
				out = append(out, r)
			}
		}
	}

	sort.Slice(out, func(i, j int) bool { return out[i].RuleNumber < out[j].RuleNumber })

	return out
}

// settleNatLocked resolves transitional NAT states once an attachment has finished updating.
func settleNatLocked(a *Attachment) {
	switch a.NatGatewaySupport {
	case natSupportEnabling, natSupportPendingAttachmentAcceptance:
		a.NatGatewaySupport = natSupportEnabled
	case natSupportDisabling:
		a.NatGatewaySupport = natSupportDisabled
	}

	if a.NatGatewaySupport == "" && len(a.NatRules) == 0 {
		return
	}

	rules := a.NatRules[:0:0]

	for _, r := range a.NatRules {
		if r.State == natRuleDeleting {
			continue
		}

		r.State = natRuleDeactivated
		if a.NatGatewaySupport == natSupportEnabled {
			r.State = natRuleActivated
		}

		rules = append(rules, r)
	}

	a.NatRules = rules
}

func (b *InMemoryBackend) scheduleNatSettle(id string) {
	b.work.After("AttachmentNatSettled", b.transitionDelay, func() {
		b.mu.Lock("AttachmentNatSettled")
		defer b.mu.Unlock()

		a, ok := b.attachments.Get(id)
		if !ok || a.State == attachmentStateDeleting {
			return
		}

		if a.State == attachmentStateUpdating {
			a.State = attachmentStateAvailable
			a.UpdatedAt = nowUTC()
		}

		if a.State == attachmentStateAvailable {
			settleNatLocked(a)
		}
	})
}

func natConfigurationOf(a *Attachment) *AttachmentNatConfiguration {
	support := a.NatGatewaySupport
	if support == "" {
		support = natSupportDisabled
	}

	sys := a.NatSystemRouteSupport

	return &AttachmentNatConfiguration{
		AttachmentID:       a.AttachmentID,
		GatewaySupport:     support,
		SystemRouteSupport: &sys,
		Rules:              append([]NatRule(nil), a.NatRules...),
	}
}

// UpdateAttachmentNatConfiguration replaces the NAT configuration of an attachment.
func (b *InMemoryBackend) UpdateAttachmentNatConfiguration(
	attachmentID string, u NatConfigUpdate,
) (*AttachmentNatConfiguration, error) {
	if err := validateNatUpdate(u); err != nil {
		return nil, err
	}

	b.mu.Lock("UpdateAttachmentNatConfiguration")
	defer b.mu.Unlock()

	a, ok := b.attachments.Get(attachmentID)
	if !ok {
		return nil, notFoundError(resourceAttachment, attachmentID)
	}

	pending := a.State == attachmentStatePendingAttachmentAcceptance || a.State == attachmentStatePTA
	if !pending && a.State != attachmentStateAvailable {
		return nil, conflictError(resourceAttachment, attachmentID,
			"attachment must be AVAILABLE or pending acceptance (state="+a.State+")")
	}

	enable := natSupportActive(a.NatGatewaySupport)
	if u.GatewaySupport != "" {
		enable = u.GatewaySupport == natValueEnable
	}

	rules := a.NatRules
	if u.RulesSet {
		rules = mergeNatRules(a.NatRules, u.Rules, pending)
	}

	live := 0

	for _, r := range rules {
		if r.State != natRuleDeleting {
			live++
		}
	}

	if enable && live == 0 {
		return nil, validationError(
			"NAT gateway support requires at least one NAT rule; delete all rules only while it is disabled")
	}

	a.NatRules = rules
	if u.SystemRouteSupport != nil {
		a.NatSystemRouteSupport = *u.SystemRouteSupport
	}

	b.applyNatSupportLocked(a, enable, pending)
	a.UpdatedAt = nowUTC()

	return natConfigurationOf(a), nil
}

func (b *InMemoryBackend) applyNatSupportLocked(a *Attachment, enable, pending bool) {
	switch {
	case pending && enable:
		a.NatGatewaySupport = natSupportPendingAttachmentAcceptance

		for i := range a.NatRules {
			a.NatRules[i].State = natRulePendingAttachmentAcceptance
		}
	case pending:
		a.NatGatewaySupport = natSupportDisabled

		for i := range a.NatRules {
			a.NatRules[i].State = natRuleDeactivated
		}
	default:
		switch {
		case enable && a.NatGatewaySupport != natSupportEnabled:
			a.NatGatewaySupport = natSupportEnabling
		case !enable && a.NatGatewaySupport != natSupportDisabled && a.NatGatewaySupport != "":
			a.NatGatewaySupport = natSupportDisabling
		case a.NatGatewaySupport == "":
			a.NatGatewaySupport = natSupportDisabled
		}

		a.State = attachmentStateUpdating
		b.scheduleNatSettle(a.AttachmentID)
	}
}

// natFilters is the parsed Filters member of ListAttachmentNatConfigurations.
type natFilters map[string][]string

func validateNatFilters(f map[string][]string) (natFilters, error) {
	total := 0

	for k, vals := range f {
		switch k {
		case filterNatSupport, filterNatSystemRoute, filterRuleNumber, filterMatchSource, filterNatCidr,
			filterNatRuleState:
		default:
			return nil, validationError("unsupported filter " + k)
		}

		total += len(vals)
	}

	if total > maxNatFilterValues {
		return nil, validationError(fmt.Sprintf("Filters accepts at most %d values in total", maxNatFilterValues))
	}

	return natFilters(f), nil
}

func (f natFilters) attachmentMatches(c *AttachmentNatConfiguration) bool {
	if vals, ok := f[filterNatSupport]; ok && !slices.Contains(vals, c.GatewaySupport) {
		return false
	}

	if vals, ok := f[filterNatSystemRoute]; ok && !slices.Contains(vals, strconv.FormatBool(*c.SystemRouteSupport)) {
		return false
	}

	return true
}

func (f natFilters) ruleMatches(r NatRule) bool {
	if vals, ok := f[filterRuleNumber]; ok && !slices.Contains(vals, strconv.Itoa(int(r.RuleNumber))) {
		return false
	}

	if vals, ok := f[filterMatchSource]; ok && !slices.Contains(vals, r.MatchSourceCidr) {
		return false
	}

	if vals, ok := f[filterNatCidr]; ok && !slices.Contains(vals, r.NatCidr) {
		return false
	}

	if vals, ok := f[filterNatRuleState]; ok && !slices.Contains(vals, r.State) {
		return false
	}

	return true
}

func (f natFilters) hasRuleFilters() bool {
	for _, k := range []string{filterRuleNumber, filterMatchSource, filterNatCidr, filterNatRuleState} {
		if _, ok := f[k]; ok {
			return true
		}
	}

	return false
}

// ListAttachmentNatConfigurations lists NAT configurations by attachment or core network.
func (b *InMemoryBackend) ListAttachmentNatConfigurations(
	attachmentID, coreNetworkID string, filters map[string][]string, token string, limit int,
) (page.Page[*AttachmentNatConfiguration], error) {
	f, err := validateNatFilters(filters)
	if err != nil {
		return page.Page[*AttachmentNatConfiguration]{}, err
	}

	if attachmentID == "" && coreNetworkID == "" {
		return page.Page[*AttachmentNatConfiguration]{}, validationError(
			"Specify either AttachmentId or CoreNetworkId")
	}

	b.mu.RLock("ListAttachmentNatConfigurations")
	defer b.mu.RUnlock()

	var attachments []*Attachment

	if attachmentID != "" {
		a, ok := b.attachments.Get(attachmentID)
		if !ok {
			return page.Page[*AttachmentNatConfiguration]{}, notFoundError(resourceAttachment, attachmentID)
		}

		attachments = []*Attachment{a}
	} else {
		if !b.coreNetworkExists(coreNetworkID) {
			return page.Page[*AttachmentNatConfiguration]{}, notFoundError(resourceCoreNetwork, coreNetworkID)
		}

		attachments = filterOptional(b.attachments.Snapshot(), coreNetworkID,
			func(a *Attachment) string { return a.CoreNetworkID })
	}

	sort.Slice(attachments, func(i, j int) bool { return attachments[i].AttachmentID < attachments[j].AttachmentID })

	out := make([]*AttachmentNatConfiguration, 0, len(attachments))

	for _, a := range attachments {
		c := natConfigurationOf(a)
		if !f.attachmentMatches(c) {
			continue
		}

		if f.hasRuleFilters() {
			c.Rules = slices.DeleteFunc(c.Rules, func(r NatRule) bool { return !f.ruleMatches(r) })
			if len(c.Rules) == 0 {
				continue
			}
		}

		out = append(out, c)
	}

	return page.New(out, token, limit, defaultPageLimit), nil
}
