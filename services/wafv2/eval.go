package wafv2

import (
	"context"
	"net/netip"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/wafv2/types"

	"github.com/blackbirdworks/gopherstack/pkgs/safemap"
	"github.com/blackbirdworks/gopherstack/pkgs/wafhook"
)

const (
	countAction    = "COUNT"
	maxPlansCached = 4096
)

// ruleEvent records one matched rule (or the default action) for samples and metrics.
type ruleEvent struct {
	metric     string
	inner      string
	innerMet   string
	action     string
	overridden string
	labels     []string
	inserted   []wafhook.Header
	respCode   int32
	sampled    bool
	cw         bool
}

type evalState struct {
	now      time.Time
	eng      *engine
	acl      *compiledACL
	req      *wafhook.Request
	hdrs     map[string][]string
	labelSet map[string]struct{}
	query    []kv
	cookies  []kv
	labels   []string
	insert   []wafhook.Header
	events   []ruleEvent
	queryOK  bool
	cookieOK bool
}

type groupCtx struct {
	outer      *compiledRule
	grp        *compiledGroup
	forceCount bool
}

// WebACLFor resolves the web ACL associated with resourceARN, or "" when none is.
func (b *InMemoryBackend) WebACLFor(_ context.Context, resourceARN string) string {
	b.mu.RLock("WebACLFor")
	defer b.mu.RUnlock()

	if len(b.associations) == 0 {
		return ""
	}

	region := regionFromARN(resourceARN)

	id, ok := b.associations[region][resourceARN]
	if !ok {
		return ""
	}

	w, ok := b.webACLs.Get(regionKey(region, id))
	if !ok {
		return ""
	}

	return w.ARN
}

// Evaluate runs req through the web ACL identified by webACLARN and records the outcome.
func (b *InMemoryBackend) Evaluate(_ context.Context, webACLARN string, req *wafhook.Request) wafhook.Decision {
	acl := b.planFor(webACLARN)
	if acl == nil {
		return wafhook.Decision{Action: wafhook.ActionAllow}
	}

	s := &evalState{eng: b.eng, acl: acl, req: req, now: b.eng.now()}
	d := s.run()
	b.eng.record(b, s, d)

	return d
}

func (b *InMemoryBackend) planFor(webACLARN string) *compiledACL {
	b.mu.RLock("Evaluate")
	defer b.mu.RUnlock()

	ws := b.webACLsByARN.Get(webACLARN)
	if len(ws) == 0 {
		return nil
	}

	if p, ok := b.eng.plans.Get(webACLARN); ok && p.lockToken == ws[0].LockToken && b.depsCurrentLocked(p.deps) {
		return p
	}

	p := b.compileACLLocked(ws[0])
	if b.eng.plans.Len() >= maxPlansCached {
		b.eng.plans.Clear()
	}

	b.eng.plans.Set(webACLARN, p)

	return p
}

func (s *evalState) run() wafhook.Decision {
	if d, ok := s.runRules(s.acl.rules, nil); ok {
		return d
	}

	return s.defaultDecision()
}

func (s *evalState) runRules(rules []*compiledRule, g *groupCtx) (wafhook.Decision, bool) {
	for _, r := range rules {
		if r.group != nil {
			gc := &groupCtx{outer: r, grp: r.group, forceCount: r.overrideCnt}
			if d, ok := s.runRules(r.group.rules, gc); ok {
				return d, true
			}

			continue
		}

		if !r.stmt.match(s) {
			continue
		}

		for _, l := range r.labels {
			s.addLabel(l)
		}

		if d, ok := s.apply(r, g); ok {
			return d, true
		}
	}

	return wafhook.Decision{}, false
}

// apply resolves the action of a matched rule; it reports true when the action terminates evaluation.
func (s *evalState) apply(r *compiledRule, g *groupCtx) (wafhook.Decision, bool) {
	action, overridden := r.action, ""
	ev := ruleEvent{metric: r.metric, sampled: r.sampled, cw: r.cwMetrics}

	if g != nil {
		ev.metric, ev.inner, ev.innerMet = g.outer.metric, r.name, r.metric
		ev.sampled = g.outer.sampled || r.sampled
		ev.cw = r.cwMetrics

		switch o, hasOverride := g.grp.overrides[r.name]; {
		case g.grp.excluded[r.name], g.forceCount:
			overridden = actionName(action)
			action = &types.RuleAction{Count: &types.CountAction{}}
		case hasOverride:
			overridden = actionName(action)
			action = o
		}
	}

	ev.overridden = overridden

	kind := actionName(action)
	if kind == "" || kind == "MONETIZE" {
		kind = countAction
	}

	ev.action = kind

	if kind == countAction {
		s.insert = append(s.insert, insertHeaders(countHandling(action))...)
		s.finish(&ev, nil)

		return wafhook.Decision{}, false
	}

	d := s.terminal(kind, action, r.scope)
	ev.inserted = d.InsertHeaders
	ev.respCode = int32(d.Status) //nolint:gosec // HTTP status fits int32
	s.finish(&ev, &d)

	return d, true
}

func (s *evalState) finish(ev *ruleEvent, _ *wafhook.Decision) {
	ev.labels = append([]string(nil), s.labels...)
	s.events = append(s.events, *ev)
}

func actionName(a *types.RuleAction) string {
	switch {
	case a == nil:
		return ""
	case a.Allow != nil:
		return string(wafhook.ActionAllow)
	case a.Block != nil:
		return string(wafhook.ActionBlock)
	case a.Captcha != nil:
		return string(wafhook.ActionCaptcha)
	case a.Challenge != nil:
		return string(wafhook.ActionChallenge)
	case a.Count != nil:
		return countAction
	case a.Monetize != nil:
		return "MONETIZE"
	}

	return ""
}

func countHandling(a *types.RuleAction) *types.CustomRequestHandling {
	if a == nil || a.Count == nil {
		return nil
	}

	return a.Count.CustomRequestHandling
}

func insertHeaders(h *types.CustomRequestHandling) []wafhook.Header {
	if h == nil {
		return nil
	}

	out := make([]wafhook.Header, 0, len(h.InsertHeaders))
	for _, ih := range h.InsertHeaders {
		out = append(out, wafhook.Header{Name: wafHeaderPrefix + deref(ih.Name), Value: deref(ih.Value)})
	}

	return out
}

func (s *evalState) terminal(kind string, a *types.RuleAction, scope *ruleScope) wafhook.Decision {
	switch wafhook.Action(kind) {
	case wafhook.ActionAllow:
		return wafhook.Decision{
			Action:        wafhook.ActionAllow,
			InsertHeaders: append(s.insert, insertHeaders(a.Allow.CustomRequestHandling)...),
		}
	case wafhook.ActionBlock:
		return blockDecision(scope, a.Block)
	case wafhook.ActionCaptcha:
		return interstitial(wafhook.ActionCaptcha, captchaStatus, "captcha")
	default:
		return interstitial(wafhook.ActionChallenge, challengeStatus, "challenge")
	}
}

func interstitial(act wafhook.Action, status int, header string) wafhook.Decision {
	return wafhook.Decision{
		Action: act, Status: status, CustomResponse: true, ContentType: "text/html",
		Headers: []wafhook.Header{{Name: wafHeaderPrefix + "action", Value: header}},
		Body:    []byte("<html><body><h1>" + header + " required</h1></body></html>"),
	}
}

func blockDecision(scope *ruleScope, b *types.BlockAction) wafhook.Decision {
	d := wafhook.Decision{Action: wafhook.ActionBlock, Status: defaultBlockStatus}
	if b == nil || b.CustomResponse == nil {
		return d
	}

	cr := b.CustomResponse
	d.CustomResponse = true

	if cr.ResponseCode != nil {
		d.Status = int(*cr.ResponseCode)
	}

	for _, h := range cr.ResponseHeaders {
		d.Headers = append(d.Headers, wafhook.Header{Name: deref(h.Name), Value: deref(h.Value)})
	}

	if body, ok := scope.bodies[deref(cr.CustomResponseBodyKey)]; ok {
		d.Body, d.ContentType = []byte(body.content), body.contentType
	}

	return d
}

func (s *evalState) defaultDecision() wafhook.Decision {
	da := s.acl.defaultAction
	ev := ruleEvent{metric: defaultMetricDefault, sampled: s.acl.sampled, cw: s.acl.cwMetrics}

	var d wafhook.Decision

	if da.Block != nil {
		d = blockDecision(s.acl.scope, da.Block)
		ev.action = string(wafhook.ActionBlock)
	} else {
		d = wafhook.Decision{
			Action:        wafhook.ActionAllow,
			InsertHeaders: append(s.insert, insertHeaders(allowHandling(da))...),
		}
		ev.action = string(wafhook.ActionAllow)
	}

	ev.inserted, ev.respCode = d.InsertHeaders, int32(d.Status) //nolint:gosec // HTTP status fits int32
	s.finish(&ev, &d)

	return d
}

func allowHandling(da *types.DefaultAction) *types.CustomRequestHandling {
	if da.Allow == nil {
		return nil
	}

	return da.Allow.CustomRequestHandling
}

func (s *evalState) addLabel(l string) {
	if s.labelSet == nil {
		s.labelSet = map[string]struct{}{}
	}

	if _, ok := s.labelSet[l]; ok {
		return
	}

	s.labelSet[l] = struct{}{}
	s.labels = append(s.labels, l)
}

func (s *evalState) headerValues(lowerName string) []string {
	if s.hdrs == nil {
		s.hdrs = make(map[string][]string, len(s.req.Headers))
		for _, h := range s.req.Headers {
			k := strings.ToLower(h.Name)
			s.hdrs[k] = append(s.hdrs[k], h.Value)
		}
	}

	return s.hdrs[lowerName]
}

func (s *evalState) queryArgs() []kv {
	if !s.queryOK {
		s.query, s.queryOK = parseQueryPairs(s.req.RawQuery), true
	}

	return s.query
}

func (s *evalState) cookiePairs() []kv {
	if !s.cookieOK {
		s.cookies, s.cookieOK = parseCookies(s.headerValues("cookie")), true
	}

	return s.cookies
}

func (s *evalState) headerOrder() string {
	names := make([]string, 0, len(s.req.Headers))
	for _, h := range s.req.Headers {
		names = append(names, strings.ToLower(h.Name))
	}

	return strings.Join(names, ",")
}

func (s *evalState) inspectedBody() ([]byte, bool) {
	limit := s.acl.bodyLimit(s.req.ResourceType)
	body := s.req.Body

	if len(body) > limit {
		return body[:limit], true
	}

	return body, s.req.BodyTruncated
}

// forwardedAddrs parses a comma-separated IP header into addresses, skipping unparsable entries.
func (s *evalState) forwardedAddrs(header string) []netip.Addr {
	var out []netip.Addr

	for _, v := range s.headerValues(strings.ToLower(header)) {
		for part := range strings.SplitSeq(v, ",") {
			if a, ok := parseHeaderAddr(strings.TrimSpace(part)); ok {
				out = append(out, a)
			}
		}
	}

	return out
}

func parseHeaderAddr(v string) (netip.Addr, bool) {
	if a, err := netip.ParseAddr(v); err == nil {
		return a.Unmap(), true
	}

	if ap, err := netip.ParseAddrPort(v); err == nil {
		return ap.Addr().Unmap(), true
	}

	return netip.Addr{}, false
}

type engine struct {
	plans   *safemap.Map[string, *compiledACL]
	now     func() time.Time
	rate    *rateStore
	geo     *geoTable
	traffic *trafficStore
	metrics metricSink
}

func newEngine() *engine {
	return &engine{
		plans:   safemap.New[string, *compiledACL]("wafv2-plans"),
		now:     time.Now,
		rate:    newRateStore(),
		geo:     &geoTable{},
		traffic: newTrafficStore(),
	}
}

// reset drops cached plans and recorded traffic; the geo table is configuration and survives.
func (e *engine) reset() {
	e.plans.Clear()
	e.rate.reset()
	e.traffic.reset()
}
