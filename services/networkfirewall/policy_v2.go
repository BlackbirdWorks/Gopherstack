package networkfirewall

import (
	"context"
	"encoding/json/jsontext"
	"slices"
	"strings"
	"time"
)

const resolvedDomainKeyword = "aws_route_53_resolved_domain"

const alertValue = "ALERT"

const (
	dropValue   = "DROP"
	rejectValue = "REJECT"
)

func policyDefaultActions() []string { return []string{dropValue, "ACCEPT", rejectValue, alertValue} }
func policyModes() []string          { return []string{"ENFORCE", "MONITOR"} }
func resolvedIPActions() []string    { return []string{alertValue, dropValue, rejectValue} }
func dnsExpiryPolicies() []string    { return []string{"CONTINUE", dropValue, rejectValue} }
func streamExceptionsV2() []string   { return []string{dropValue, rejectValue} }

// FirewallRuleGroupEntry is one firewall-engine entry of a Next Generation policy.
type FirewallRuleGroupEntry struct {
	Priority        *int32         `json:"Priority,omitempty"`
	ResourceArn     string         `json:"ResourceArn,omitempty"`
	InlineRuleGroup jsontext.Value `json:"InlineRuleGroup,omitempty"`
}

// IpsRuleGroupOverride overrides an IPS rule group's action.
type IpsRuleGroupOverride struct {
	Action string `json:"Action,omitempty"`
}

// IpsRuleGroupEntry is one IPS-engine entry of a Next Generation policy.
type IpsRuleGroupEntry struct {
	Override        *IpsRuleGroupOverride `json:"Override,omitempty"`
	ResourceArn     string                `json:"ResourceArn,omitempty"`
	InlineRuleGroup jsontext.Value        `json:"InlineRuleGroup,omitempty"`
}

// Route53ResolvedIPValidation configures resolved IP validation.
type Route53ResolvedIPValidation struct {
	Action                              string    `json:"Action"`
	DNSExpiryExceptionPolicy            string    `json:"DNSExpiryExceptionPolicy"`
	DNSFirewallRuleGroupID              string    `json:"DNSFirewallRuleGroupId"`
	BypassDestinationValidationIPRanges []Address `json:"BypassDestinationValidationIPRanges,omitempty"`
	SourceIPRanges                      []Address `json:"SourceIPRanges,omitempty"`
}

// StatefulEngineOptionsV2 configures the Next Generation stateful engine.
type StatefulEngineOptionsV2 struct {
	FlowTimeouts          *FlowTimeouts `json:"FlowTimeouts,omitempty"`
	StreamExceptionPolicy string        `json:"StreamExceptionPolicy,omitempty"`
}

// FirewallPolicyV2 is the Next Generation policy body.
type FirewallPolicyV2 struct {
	StatefulEngineOptions         *StatefulEngineOptionsV2     `json:"StatefulEngineOptions,omitempty"`
	PolicyVariables               *PolicyVariables             `json:"PolicyVariables,omitempty"`
	Route53ResolvedIPValidation   *Route53ResolvedIPValidation `json:"Route53ResolvedIPValidation,omitempty"`
	FirewallDefaultAction         string                       `json:"FirewallDefaultAction,omitempty"`
	PolicyMode                    string                       `json:"PolicyMode,omitempty"`
	TLSInspectionConfigurationArn string                       `json:"TLSInspectionConfigurationArn,omitempty"`
	FirewallRuleGroupEntries      []FirewallRuleGroupEntry     `json:"FirewallRuleGroupEntries,omitempty"`
	IpsRuleGroupEntries           []IpsRuleGroupEntry          `json:"IpsRuleGroupEntries,omitempty"`
}

// FirewallPolicyError reports a problem found in a policy.
type FirewallPolicyError struct {
	Code       string `json:"Code"`
	Message    string `json:"Message"`
	ResourceID string `json:"ResourceId,omitempty"`
}

// FirewallPolicyV2Response is the Next Generation policy summary.
type FirewallPolicyV2Response struct {
	ConsumedFirewallRuleCapacity *int32                   `json:"ConsumedFirewallRuleCapacity,omitempty"`
	ConsumedIpsRuleCapacity      *int32                   `json:"ConsumedIpsRuleCapacity,omitempty"`
	NumberOfAssociations         *int32                   `json:"NumberOfAssociations,omitempty"`
	LastModifiedTime             *float64                 `json:"LastModifiedTime,omitempty"`
	EncryptionConfiguration      *EncryptionConfiguration `json:"EncryptionConfiguration,omitempty"`
	FirewallPolicyV2Arn          string                   `json:"FirewallPolicyV2Arn"`
	FirewallPolicyV2ID           string                   `json:"FirewallPolicyV2Id"`
	FirewallPolicyV2Name         string                   `json:"FirewallPolicyV2Name"`
	Description                  string                   `json:"Description,omitempty"`
	FirewallPolicyV2Status       string                   `json:"FirewallPolicyV2Status,omitempty"`
	Errors                       []FirewallPolicyError    `json:"Errors,omitempty"`
	Tags                         []Tag                    `json:"Tags,omitempty"`
}

// CreateFirewallPolicyV2Input is the CreateFirewallPolicyV2 request.
type CreateFirewallPolicyV2Input struct {
	EncryptionConfiguration *EncryptionConfiguration `json:"EncryptionConfiguration"`
	FirewallPolicyV2        *FirewallPolicyV2        `json:"FirewallPolicyV2"`
	FirewallPolicyV2Name    string                   `json:"FirewallPolicyV2Name"`
	Description             string                   `json:"Description"`
	Tags                    []Tag                    `json:"Tags"`
	DryRun                  bool                     `json:"DryRun"`
}

// FirewallPolicyV2Output is the Create/Update response.
type FirewallPolicyV2Output struct {
	UpdateToken              string                   `json:"UpdateToken"`
	FirewallPolicyV2Response FirewallPolicyV2Response `json:"FirewallPolicyV2Response"`
}

// DescribeFirewallPolicyV2Input is the DescribeFirewallPolicyV2 request.
type DescribeFirewallPolicyV2Input struct {
	FirewallPolicyV2Arn  string `json:"FirewallPolicyV2Arn"`
	FirewallPolicyV2Name string `json:"FirewallPolicyV2Name"`
	RuleOutputFormat     string `json:"RuleOutputFormat"`
}

// DescribeFirewallPolicyV2Output is the DescribeFirewallPolicyV2 response.
type DescribeFirewallPolicyV2Output struct {
	FirewallPolicyV2         *FirewallPolicyV2        `json:"FirewallPolicyV2,omitempty"`
	UpdateToken              string                   `json:"UpdateToken"`
	FirewallPolicyV2Response FirewallPolicyV2Response `json:"FirewallPolicyV2Response"`
}

// FirewallPolicyV2Metadata is one ListFirewallPoliciesV2 entry.
type FirewallPolicyV2Metadata struct {
	Arn  string `json:"Arn"`
	Name string `json:"Name"`
}

// ListFirewallPoliciesV2Input is the ListFirewallPoliciesV2 request.
type ListFirewallPoliciesV2Input struct {
	MaxResults *int32 `json:"MaxResults"`
	NextToken  string `json:"NextToken"`
}

// ListFirewallPoliciesV2Output is the ListFirewallPoliciesV2 response.
type ListFirewallPoliciesV2Output struct {
	NextToken          string                     `json:"NextToken,omitempty"`
	FirewallPoliciesV2 []FirewallPolicyV2Metadata `json:"FirewallPoliciesV2"`
}

// UpdateFirewallPolicyV2Input is the UpdateFirewallPolicyV2 request.
type UpdateFirewallPolicyV2Input struct {
	EncryptionConfiguration *EncryptionConfiguration `json:"EncryptionConfiguration"`
	FirewallPolicyV2        *FirewallPolicyV2        `json:"FirewallPolicyV2"`
	UpdateToken             string                   `json:"UpdateToken"`
	FirewallPolicyV2Arn     string                   `json:"FirewallPolicyV2Arn"`
	FirewallPolicyV2Name    string                   `json:"FirewallPolicyV2Name"`
	Description             string                   `json:"Description"`
	DryRun                  bool                     `json:"DryRun"`
}

// DeleteFirewallPolicyV2Input is the DeleteFirewallPolicyV2 request.
type DeleteFirewallPolicyV2Input struct {
	FirewallPolicyV2Arn  string `json:"FirewallPolicyV2Arn"`
	FirewallPolicyV2Name string `json:"FirewallPolicyV2Name"`
}

// DeleteFirewallPolicyV2Output is the DeleteFirewallPolicyV2 response.
type DeleteFirewallPolicyV2Output struct {
	FirewallPolicyV2Response FirewallPolicyV2Response `json:"FirewallPolicyV2Response"`
}

type policyV2Record struct {
	policyMeta
	Policy FirewallPolicyV2 `json:"policy"`
}

func newPolicyMeta(name, desc, policyARN string, enc *EncryptionConfiguration, tags []Tag) policyMeta {
	return policyMeta{
		Name:         name,
		ID:           newResourceID(),
		ARN:          policyARN,
		Description:  desc,
		UpdateToken:  newToken(),
		Encryption:   normalizeEncryption(enc),
		Tags:         tagMap(tags),
		LastModified: time.Now(),
	}
}

func (m *policyMeta) revise(desc string, enc *EncryptionConfiguration) {
	m.Description = desc
	m.Encryption = normalizeEncryption(enc)
	m.UpdateToken = newToken()
	m.LastModified = time.Now()
}

func validateCreatePolicyFields(
	label, name, desc string, enc *EncryptionConfiguration, tags []Tag,
) error {
	if err := validateName(label, name); err != nil {
		return err
	}

	if err := validateDescription(desc); err != nil {
		return err
	}

	if err := validateEncryption(enc); err != nil {
		return err
	}

	return validateTags(tagMap(tags))
}

func validateUpdatePolicyFields(desc string, enc *EncryptionConfiguration) error {
	if err := validateDescription(desc); err != nil {
		return err
	}

	return validateEncryption(enc)
}

func (p *FirewallPolicyV2) referencedGroupARNs() []string {
	var out []string

	for _, e := range p.FirewallRuleGroupEntries {
		if e.ResourceArn != "" {
			out = append(out, e.ResourceArn)
		}
	}

	for _, e := range p.IpsRuleGroupEntries {
		if e.ResourceArn != "" {
			out = append(out, e.ResourceArn)
		}
	}

	return out
}

func validateEnum(field, val string, allowed []string) error {
	if val != "" && !slices.Contains(allowed, val) {
		return invalid("%s %q is not one of %s", field, val, strings.Join(allowed, ", "))
	}

	return nil
}

func validateFirewallEntries(entries []FirewallRuleGroupEntry) error {
	seen := map[int32]bool{}

	for _, e := range entries {
		if (e.ResourceArn == "") == (len(e.InlineRuleGroup) == 0) {
			return invalid("Each FirewallRuleGroupEntries entry needs exactly one of ResourceArn or InlineRuleGroup")
		}

		if e.Priority == nil {
			return invalid("Each FirewallRuleGroupEntries entry needs a Priority")
		}

		if seen[*e.Priority] {
			return invalid("Firewall section priority %d is used more than once", *e.Priority)
		}

		seen[*e.Priority] = true
	}

	return nil
}

func validateIpsEntries(entries []IpsRuleGroupEntry) error {
	for _, e := range entries {
		if (e.ResourceArn == "") == (len(e.InlineRuleGroup) == 0) {
			return invalid("Each IpsRuleGroupEntries entry needs exactly one of ResourceArn or InlineRuleGroup")
		}

		if e.Override != nil {
			if err := validateEnum("Override.Action", e.Override.Action, []string{"DROP_TO_ALERT"}); err != nil {
				return err
			}
		}
	}

	return nil
}

func validateResolvedIP(v *Route53ResolvedIPValidation) error {
	if v == nil {
		return nil
	}

	if v.Action == "" || v.DNSExpiryExceptionPolicy == "" || v.DNSFirewallRuleGroupID == "" {
		return invalid(
			"Route53ResolvedIPValidation requires Action, DNSExpiryExceptionPolicy and DNSFirewallRuleGroupId",
		)
	}

	if err := validateEnum("Route53ResolvedIPValidation.Action", v.Action, resolvedIPActions()); err != nil {
		return err
	}

	return validateEnum("DNSExpiryExceptionPolicy", v.DNSExpiryExceptionPolicy, dnsExpiryPolicies())
}

func (b *InMemoryBackend) validatePolicyV2Locked(p *FirewallPolicyV2) error {
	if p == nil {
		return invalid("FirewallPolicyV2 is required")
	}

	if err := validateEnum("FirewallDefaultAction", p.FirewallDefaultAction, policyDefaultActions()); err != nil {
		return err
	}

	if err := validateEnum("PolicyMode", p.PolicyMode, policyModes()); err != nil {
		return err
	}

	if p.StatefulEngineOptions != nil {
		policy := p.StatefulEngineOptions.StreamExceptionPolicy
		if err := validateEnum("StreamExceptionPolicy", policy, streamExceptionsV2()); err != nil {
			return err
		}
	}

	if err := validateFirewallEntries(p.FirewallRuleGroupEntries); err != nil {
		return err
	}

	if err := validateIpsEntries(p.IpsRuleGroupEntries); err != nil {
		return err
	}

	if err := validateResolvedIP(p.Route53ResolvedIPValidation); err != nil {
		return err
	}

	for _, ref := range p.referencedGroupARNs() {
		if !b.ruleGroups.Has(ref) {
			return notFound("rule group", ref)
		}
	}

	if p.TLSInspectionConfigurationArn != "" && !b.tlsConfigs.Has(p.TLSInspectionConfigurationArn) {
		return notFound("TLS inspection configuration", p.TLSInspectionConfigurationArn)
	}

	return nil
}

func (b *InMemoryBackend) policyV2ErrorsLocked(p *FirewallPolicyV2) []FirewallPolicyError {
	if p.Route53ResolvedIPValidation != nil {
		return nil
	}

	var out []FirewallPolicyError

	uses := func(resource string, rules string) {
		if strings.Contains(rules, resolvedDomainKeyword) {
			out = append(out, FirewallPolicyError{
				Code: "ROUTE53_RESOLVED_IP_VALIDATION_MISSING",
				Message: "A rule group uses the " + resolvedDomainKeyword + " keyword but the policy has no " +
					"Route53ResolvedIPValidation; those rules are inactive until it is configured.",
				ResourceID: resource,
			})
		}
	}

	for _, ref := range p.referencedGroupARNs() {
		if g, ok := b.ruleGroups.Get(ref); ok {
			uses(g.ID, g.RuleGroup.RulesSource.RulesString)
		}
	}

	for _, e := range p.FirewallRuleGroupEntries {
		uses("", string(e.InlineRuleGroup))
	}

	for _, e := range p.IpsRuleGroupEntries {
		uses("", string(e.InlineRuleGroup))
	}

	return out
}

func (b *InMemoryBackend) policyV2ResponseLocked(r *policyV2Record) FirewallPolicyV2Response {
	var fwCap, ipsCap, users int32

	for _, e := range r.Policy.FirewallRuleGroupEntries {
		if g, ok := b.ruleGroups.Get(e.ResourceArn); ok {
			fwCap += g.Capacity
		}
	}

	for _, e := range r.Policy.IpsRuleGroupEntries {
		if g, ok := b.ruleGroups.Get(e.ResourceArn); ok {
			ipsCap += g.Capacity
		}
	}

	now := time.Now()

	for _, fw := range b.firewalls.All() {
		if fw.PolicyARN == r.ARN && !fw.expired(now) {
			users++
		}
	}

	return FirewallPolicyV2Response{
		FirewallPolicyV2Arn:          r.ARN,
		FirewallPolicyV2ID:           r.ID,
		FirewallPolicyV2Name:         r.Name,
		Description:                  r.Description,
		FirewallPolicyV2Status:       resourceStatusActive,
		ConsumedFirewallRuleCapacity: new(fwCap),
		ConsumedIpsRuleCapacity:      new(ipsCap),
		NumberOfAssociations:         new(users),
		LastModifiedTime:             epoch(r.LastModified),
		EncryptionConfiguration:      normalizeEncryption(r.Encryption),
		Errors:                       b.policyV2ErrorsLocked(&r.Policy),
		Tags:                         tagList(r.Tags),
	}
}

func (b *InMemoryBackend) findPolicyV2Locked(arnStr, name string) (*policyV2Record, error) {
	if err := targetNeeded(arnStr, name); err != nil {
		return nil, err
	}

	key := arnStr
	if key == "" {
		key = b.arnFor(kindPolicy, name)
	}

	r, ok := b.policiesV2.Get(key)
	if !ok {
		return nil, notFound("firewall policy", strings.TrimPrefix(key, "arn:"))
	}

	return r, nil
}

// policyExistsLocked reports whether arn names a firewall policy of either generation.
func (b *InMemoryBackend) policyExistsLocked(policyARN string) bool {
	return b.policies.Has(policyARN) || b.policiesV2.Has(policyARN)
}

// CreateFirewallPolicyV2 creates a Next Generation policy.
func (b *InMemoryBackend) CreateFirewallPolicyV2(
	_ context.Context, in *CreateFirewallPolicyV2Input,
) (*FirewallPolicyV2Output, error) {
	var out *FirewallPolicyV2Output

	err := createPolicy(b, policyCreate{
		label: "FirewallPolicyV2Name", op: "CreateFirewallPolicyV2", name: in.FirewallPolicyV2Name,
		desc: in.Description, enc: in.EncryptionConfiguration, tags: in.Tags, dryRun: in.DryRun,
	}, b.policiesV2,
		func() error { return b.validatePolicyV2Locked(in.FirewallPolicyV2) },
		func(m policyMeta) *policyV2Record {
			return &policyV2Record{policyMeta: m, Policy: *in.FirewallPolicyV2}
		},
		func(r *policyV2Record) {
			out = &FirewallPolicyV2Output{
				UpdateToken: r.UpdateToken, FirewallPolicyV2Response: b.policyV2ResponseLocked(r),
			}
		})
	if err != nil {
		return nil, err
	}

	return out, nil
}

// DescribeFirewallPolicyV2 returns a Next Generation policy and its body.
func (b *InMemoryBackend) DescribeFirewallPolicyV2(
	_ context.Context, in *DescribeFirewallPolicyV2Input,
) (*DescribeFirewallPolicyV2Output, error) {
	if err := validateEnum("RuleOutputFormat", in.RuleOutputFormat, []string{"DEFAULT", "SURICATA"}); err != nil {
		return nil, err
	}

	b.mu.RLock("DescribeFirewallPolicyV2")
	defer b.mu.RUnlock()

	r, err := b.findPolicyV2Locked(in.FirewallPolicyV2Arn, in.FirewallPolicyV2Name)
	if err != nil {
		return nil, err
	}

	body := r.Policy

	return &DescribeFirewallPolicyV2Output{
		FirewallPolicyV2: &body, UpdateToken: r.UpdateToken, FirewallPolicyV2Response: b.policyV2ResponseLocked(r),
	}, nil
}

// ListFirewallPoliciesV2 lists Next Generation policies by name.
func (b *InMemoryBackend) ListFirewallPoliciesV2(
	_ context.Context, in *ListFirewallPoliciesV2Input,
) (*ListFirewallPoliciesV2Output, error) {
	b.mu.RLock("ListFirewallPoliciesV2")
	defer b.mu.RUnlock()

	all := make([]FirewallPolicyV2Metadata, 0, b.policiesV2.Len())
	for _, r := range b.policiesV2.All() {
		all = append(all, FirewallPolicyV2Metadata{Arn: r.ARN, Name: r.Name})
	}

	slices.SortFunc(all, func(a, c FirewallPolicyV2Metadata) int { return strings.Compare(a.Name, c.Name) })

	pg, err := paginate(all, in.NextToken, in.MaxResults)
	if err != nil {
		return nil, err
	}

	return &ListFirewallPoliciesV2Output{FirewallPoliciesV2: pg.Data, NextToken: pg.Next}, nil
}

// UpdateFirewallPolicyV2 replaces a Next Generation policy body, guarded by the update token.
func (b *InMemoryBackend) UpdateFirewallPolicyV2(
	_ context.Context, in *UpdateFirewallPolicyV2Input,
) (*FirewallPolicyV2Output, error) {
	return updatePolicy(b, policyUpdate{
		op: "UpdateFirewallPolicyV2", arn: in.FirewallPolicyV2Arn, name: in.FirewallPolicyV2Name,
		token: in.UpdateToken, desc: in.Description, enc: in.EncryptionConfiguration, dryRun: in.DryRun,
	}, in.FirewallPolicyV2, policyKind[policyV2Record, FirewallPolicyV2, FirewallPolicyV2Output]{
		find: b.findPolicyV2Locked, meta: policyV2RecordMeta, validate: b.validatePolicyV2Locked,
		apply: applyPolicyV2Body, respond: b.policyV2Output,
	})
}

func applyPolicyV2Body(r *policyV2Record, body *FirewallPolicyV2) { r.Policy = *body }

func (b *InMemoryBackend) policyV2Output(r *policyV2Record) *FirewallPolicyV2Output {
	return &FirewallPolicyV2Output{UpdateToken: r.UpdateToken, FirewallPolicyV2Response: b.policyV2ResponseLocked(r)}
}

// DeleteFirewallPolicyV2 deletes an unused Next Generation policy.
func (b *InMemoryBackend) DeleteFirewallPolicyV2(
	_ context.Context, in *DeleteFirewallPolicyV2Input,
) (*DeleteFirewallPolicyV2Output, error) {
	return deletePolicy(b, "DeleteFirewallPolicyV2", in.FirewallPolicyV2Arn, in.FirewallPolicyV2Name, b.policiesV2,
		b.findPolicyV2Locked, policyV2RecordMeta, b.deletedPolicyV2Response)
}

func policyV2RecordMeta(r *policyV2Record) *policyMeta { return &r.policyMeta }

func (b *InMemoryBackend) deletedPolicyV2Response(r *policyV2Record) *DeleteFirewallPolicyV2Output {
	resp := b.policyV2ResponseLocked(r)
	resp.FirewallPolicyV2Status = statusDeleting

	return &DeleteFirewallPolicyV2Output{FirewallPolicyV2Response: resp}
}
