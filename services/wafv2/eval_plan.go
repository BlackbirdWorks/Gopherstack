package wafv2

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"sort"

	"github.com/aws/aws-sdk-go-v2/service/wafv2/types"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	"github.com/blackbirdworks/gopherstack/pkgs/wafhook"
)

const (
	defaultBlockStatus   = 403
	captchaStatus        = 405
	challengeStatus      = 202
	defaultMetricDefault = "Default_Action"
	wafHeaderPrefix      = "x-amzn-waf-"
)

type depKind uint8

const (
	depIPSet depKind = iota
	depRegexSet
	depRuleGroup
)

// planDep pins a referenced resource's lock token so a cached plan is dropped when it changes.
type planDep struct {
	arn   string
	token string
	kind  depKind
}

type customBody struct {
	contentType string
	content     string
}

// ruleScope carries what differs between web ACL rules and rule group rules.
type ruleScope struct {
	bodies      map[string]customBody
	labelPrefix string
}

type compiledRule struct {
	stmt        node
	action      *types.RuleAction
	group       *compiledGroup
	scope       *ruleScope
	name        string
	metric      string
	labels      []string
	priority    int32
	overrideCnt bool
	sampled     bool
	cwMetrics   bool
}

type compiledGroup struct {
	overrides map[string]*types.RuleAction
	excluded  map[string]bool
	rules     []*compiledRule
}

type compiledACL struct {
	defaultAction *types.DefaultAction
	scope         *ruleScope
	bodyLimits    map[string]int
	arn           string
	name          string
	scopeKind     string
	lockToken     string
	metric        string
	rules         []*compiledRule
	deps          []planDep
	sampled       bool
	cwMetrics     bool
}

func decodeInto(v any, out any) bool {
	raw, err := json.Marshal(v, jsonx.V1())
	if err != nil {
		return false
	}

	return json.Unmarshal(raw, out, jsonx.V1()) == nil
}

func parseCustomBodies(raw jsontext.Value) map[string]customBody {
	if len(raw) == 0 {
		return nil
	}

	var in map[string]types.CustomResponseBody
	if err := json.Unmarshal(raw, &in, jsonx.V1()); err != nil {
		return nil
	}

	out := make(map[string]customBody, len(in))
	for k, v := range in {
		ct := "text/plain"

		switch v.ContentType {
		case types.ResponseContentTypeTextHtml:
			ct = "text/html"
		case types.ResponseContentTypeApplicationJson:
			ct = "application/json"
		case types.ResponseContentTypeTextPlain:
		}

		out[k] = customBody{contentType: ct, content: deref(v.Content)}
	}

	return out
}

func deref(s *string) string {
	if s == nil {
		return ""
	}

	return *s
}

// compileACLLocked builds an evaluation plan for w. Caller holds b.mu.
func (b *InMemoryBackend) compileACLLocked(w *WebACL) *compiledACL {
	acl := &compiledACL{
		arn: w.ARN, name: w.Name, scopeKind: w.Scope, lockToken: w.LockToken,
		scope: &ruleScope{
			bodies:      parseCustomBodies(w.CustomResponseBodies),
			labelPrefix: labelPrefix(b.accountID, "webacl", w.Name),
		},
		bodyLimits: parseBodyLimits(w.AssociationConfig),
		metric:     defaultMetricDefault,
	}

	var da types.DefaultAction
	if len(w.DefaultAction) > 0 {
		_ = json.Unmarshal(w.DefaultAction, &da, jsonx.V1())
	}

	acl.defaultAction = &da

	var vc types.VisibilityConfig
	if len(w.VisibilityConfig) > 0 {
		_ = json.Unmarshal(w.VisibilityConfig, &vc, jsonx.V1())
	}

	acl.sampled, acl.cwMetrics = vc.SampledRequestsEnabled, vc.CloudWatchMetricsEnabled

	c := &compiler{b: b, region: regionFromARN(w.ARN), aclARN: w.ARN, acl: acl}
	acl.rules = c.compileRules(w.Rules, acl.scope, "")
	acl.deps = c.deps

	return acl
}

func labelPrefix(account, kind, name string) string {
	return "awswaf:" + account + ":" + kind + ":" + name + ":"
}

func parseBodyLimits(raw jsontext.Value) map[string]int {
	if len(raw) == 0 {
		return nil
	}

	var cfg types.AssociationConfig
	if err := json.Unmarshal(raw, &cfg, jsonx.V1()); err != nil {
		return nil
	}

	out := make(map[string]int, len(cfg.RequestBody))
	for k, v := range cfg.RequestBody {
		out[k] = sizeLimitBytes(v.DefaultSizeInspectionLimit)
	}

	return out
}

const (
	kb8  = 8 * 1024
	kb16 = 16 * 1024
	kb32 = 32 * 1024
	kb48 = 48 * 1024
	kb64 = 64 * 1024
)

func sizeLimitBytes(l types.SizeInspectionLimit) int {
	switch l {
	case types.SizeInspectionLimitKb8:
		return kb8
	case types.SizeInspectionLimitKb32:
		return kb32
	case types.SizeInspectionLimitKb48:
		return kb48
	case types.SizeInspectionLimitKb64:
		return kb64
	default:
		return kb16
	}
}

// bodyLimit returns the inspectable body size for a resource type: ALB and
// AppSync are fixed at 8 KB; other resources default to 16 KB, configurable per web ACL.
func (a *compiledACL) bodyLimit(rt wafhook.ResourceType) int {
	if rt == wafhook.ResourceALB {
		return kb8
	}

	if v, ok := a.bodyLimits[string(rt)]; ok {
		return v
	}

	return kb16
}

type compiler struct {
	b      *InMemoryBackend
	acl    *compiledACL
	region string
	aclARN string
	deps   []planDep
}

func (c *compiler) compileRules(raw []map[string]any, scope *ruleScope, pathPrefix string) []*compiledRule {
	out := make([]*compiledRule, 0, len(raw))

	for _, m := range raw {
		var r types.Rule
		if !decodeInto(m, &r) || r.Statement == nil {
			continue
		}

		out = append(out, c.compileRule(&r, scope, pathPrefix))
	}

	sort.SliceStable(out, func(i, j int) bool { return out[i].priority < out[j].priority })

	return out
}

func (c *compiler) compileRule(r *types.Rule, scope *ruleScope, pathPrefix string) *compiledRule {
	name := deref(r.Name)
	path := pathPrefix + name

	cr := &compiledRule{
		name: name, priority: r.Priority, action: r.Action, scope: scope,
		overrideCnt: r.OverrideAction != nil && r.OverrideAction.Count != nil,
	}

	if r.VisibilityConfig != nil {
		cr.metric = deref(r.VisibilityConfig.MetricName)
		cr.sampled = r.VisibilityConfig.SampledRequestsEnabled
		cr.cwMetrics = r.VisibilityConfig.CloudWatchMetricsEnabled
	}

	for _, l := range r.RuleLabels {
		cr.labels = append(cr.labels, scope.labelPrefix+deref(l.Name))
	}

	if ref := r.Statement.RuleGroupReferenceStatement; ref != nil {
		cr.group = c.compileGroupRef(ref, path)
		cr.stmt = neverNode{}

		return cr
	}

	cr.stmt = c.compileStmt(r.Statement, path)

	return cr
}

func (c *compiler) compileGroupRef(ref *types.RuleGroupReferenceStatement, path string) *compiledGroup {
	g := &compiledGroup{excluded: map[string]bool{}, overrides: map[string]*types.RuleAction{}}

	for _, e := range ref.ExcludedRules {
		g.excluded[deref(e.Name)] = true
	}

	for i := range ref.RuleActionOverrides {
		o := &ref.RuleActionOverrides[i]
		g.overrides[deref(o.Name)] = o.ActionToUse
	}

	arn := deref(ref.ARN)
	rg := c.lookupRuleGroup(arn)
	c.deps = append(c.deps, planDep{kind: depRuleGroup, arn: arn, token: tokenOf(rg)})

	if rg == nil {
		return g
	}

	scope := &ruleScope{
		bodies:      parseCustomBodies(rg.CustomResponseBodies),
		labelPrefix: labelPrefix(c.b.accountID, "rulegroup", rg.Name),
	}
	g.rules = c.compileRules(rg.Rules, scope, path+"/")

	return g
}

func tokenOf(rg *RuleGroup) string {
	if rg == nil {
		return ""
	}

	return rg.LockToken
}

func (c *compiler) lookupRuleGroup(arn string) *RuleGroup {
	if rgs := c.b.ruleGroupsByARN.Get(arn); len(rgs) > 0 {
		return rgs[0]
	}

	return nil
}

// depsCurrentLocked reports whether every pinned dependency still has its recorded token.
func (b *InMemoryBackend) depsCurrentLocked(deps []planDep) bool {
	for _, d := range deps {
		var tok string

		switch d.kind {
		case depIPSet:
			if s := b.ipSetsByARN.Get(d.arn); len(s) > 0 {
				tok = s[0].LockToken
			}
		case depRegexSet:
			if s := b.regexPatternSetsByARN.Get(d.arn); len(s) > 0 {
				tok = s[0].LockToken
			}
		case depRuleGroup:
			if s := b.ruleGroupsByARN.Get(d.arn); len(s) > 0 {
				tok = s[0].LockToken
			}
		}

		if tok != d.token {
			return false
		}
	}

	return true
}
