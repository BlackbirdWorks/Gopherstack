package wafv2

import (
	"net/netip"
	"sort"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/wafv2/types"

	"github.com/blackbirdworks/gopherstack/pkgs/lockmetrics"
)

const (
	defaultRateWindowSec = 300
	maxRateRules         = 1000
	maxRateKeysPerRule   = 10_000
)

type rateBucket struct {
	sec   int64
	count int64
}

type rateKeyState struct {
	buckets []rateBucket
	total   int64
}

type rateRuleState struct {
	keys    map[string]*rateKeyState
	limit   int64
	window  int64
	ipKeyed bool
}

// rateStore holds sliding-window request counts per rate-based rule and aggregation key.
type rateStore struct {
	mu    *lockmetrics.RWMutex
	rules map[string]*rateRuleState
}

func newRateStore() *rateStore {
	return &rateStore{mu: lockmetrics.New("wafv2-rate"), rules: map[string]*rateRuleState{}}
}

func (r *rateStore) reset() {
	r.mu.Lock("reset")
	defer r.mu.Unlock()

	r.rules = map[string]*rateRuleState{}
}

func (st *rateKeyState) prune(cutoff int64) {
	i := 0
	for i < len(st.buckets) && st.buckets[i].sec <= cutoff {
		st.total -= st.buckets[i].count
		i++
	}

	st.buckets = st.buckets[i:]
}

// hit records one request and returns the count within the window ending now.
func (r *rateStore) hit(ruleKey, key string, spec rateSpec, now time.Time) int64 {
	r.mu.Lock("hit")
	defer r.mu.Unlock()

	rs := r.rules[ruleKey]
	if rs == nil {
		if len(r.rules) >= maxRateRules {
			return 0
		}

		rs = &rateRuleState{keys: map[string]*rateKeyState{}}
		r.rules[ruleKey] = rs
	}

	rs.limit, rs.window, rs.ipKeyed = spec.limit, spec.window, spec.ipKeyed
	sec := now.Unix()

	st := rs.keys[key]
	if st == nil {
		if len(rs.keys) >= maxRateKeysPerRule {
			rs.evict(sec)
		}

		if len(rs.keys) >= maxRateKeysPerRule {
			return 0
		}

		st = &rateKeyState{}
		rs.keys[key] = st
	}

	st.prune(sec - spec.window)

	if n := len(st.buckets); n > 0 && st.buckets[n-1].sec == sec {
		st.buckets[n-1].count++
	} else {
		st.buckets = append(st.buckets, rateBucket{sec: sec, count: 1})
	}

	st.total++

	return st.total
}

func (rs *rateRuleState) evict(nowSec int64) {
	for k, st := range rs.keys {
		st.prune(nowSec - rs.window)

		if st.total <= 0 {
			delete(rs.keys, k)
		}
	}
}

// limitedKeys returns the IP keys currently over the rule's limit.
func (r *rateStore) limitedKeys(ruleKey string, now time.Time) ([]string, bool) {
	r.mu.Lock("limitedKeys")
	defer r.mu.Unlock()

	rs := r.rules[ruleKey]
	if rs == nil {
		return nil, false
	}

	var out []string

	for k, st := range rs.keys {
		st.prune(now.Unix() - rs.window)

		if st.total > rs.limit {
			out = append(out, k)
		}
	}

	sort.Strings(out)

	return out, rs.ipKeyed
}

type rateSpec struct {
	limit   int64
	window  int64
	ipKeyed bool
}

type rateKeyPart func(s *evalState) (string, bool)

type rateNode struct {
	scopeDown node
	ruleKey   string
	parts     []rateKeyPart
	spec      rateSpec
}

func (c *compiler) compileRate(m *types.RateBasedStatement, path string) node {
	n := &rateNode{ruleKey: c.aclARN + "|" + path}
	n.spec.window = m.EvaluationWindowSec

	if n.spec.window == 0 {
		n.spec.window = defaultRateWindowSec
	}

	if m.Limit != nil {
		n.spec.limit = *m.Limit
	}

	if m.ScopeDownStatement != nil {
		n.scopeDown = c.compileStmt(m.ScopeDownStatement, path)
	}

	switch m.AggregateKeyType {
	case types.RateBasedStatementAggregateKeyTypeIp:
		n.spec.ipKeyed = true
		n.parts = []rateKeyPart{clientIPPart}
	case types.RateBasedStatementAggregateKeyTypeForwardedIp:
		n.spec.ipKeyed = true

		var cfg types.ForwardedIPConfig
		if m.ForwardedIPConfig != nil {
			cfg = *m.ForwardedIPConfig
		}

		n.parts = []rateKeyPart{forwardedIPPart(cfg)}
	case types.RateBasedStatementAggregateKeyTypeConstant:
		n.parts = []rateKeyPart{func(*evalState) (string, bool) { return "constant", true }}
	case types.RateBasedStatementAggregateKeyTypeCustomKeys:
		for i := range m.CustomKeys {
			n.parts = append(n.parts, customKeyPart(&m.CustomKeys[i]))
		}
	}

	return n
}

func clientIPPart(s *evalState) (string, bool) {
	if !s.req.ClientIP.IsValid() {
		return "", false
	}

	return s.req.ClientIP.String(), true
}

func forwardedIPPart(cfg types.ForwardedIPConfig) rateKeyPart {
	return func(s *evalState) (string, bool) {
		addrs := s.forwardedAddrs(deref(cfg.HeaderName))
		if len(addrs) == 0 {
			if cfg.FallbackBehavior == types.FallbackBehaviorMatch && s.req.ClientIP.IsValid() {
				return s.req.ClientIP.String(), true
			}

			return "", false
		}

		return addrs[0].String(), true
	}
}

func customKeyPart(k *types.RateBasedStatementCustomKey) rateKeyPart {
	switch {
	case k.IP != nil:
		return clientIPPart
	case k.ForwardedIP != nil:
		return forwardedIPPart(types.ForwardedIPConfig{HeaderName: new("x-forwarded-for")})
	case k.HTTPMethod != nil:
		return func(s *evalState) (string, bool) { return s.req.Method, true }
	case k.Header != nil:
		xf := compileTransforms(k.Header.TextTransformations)
		name := strings.ToLower(deref(k.Header.Name))

		return func(s *evalState) (string, bool) { return firstOf(s.headerValues(name), xf) }
	case k.Cookie != nil:
		return cookieKeyPart(k.Cookie)
	case k.QueryArgument != nil:
		xf := compileTransforms(k.QueryArgument.TextTransformations)
		name := deref(k.QueryArgument.Name)

		return func(s *evalState) (string, bool) { return firstOf(valuesNamed(s.queryArgs(), name), xf) }
	case k.QueryString != nil:
		xf := compileTransforms(k.QueryString.TextTransformations)

		return func(s *evalState) (string, bool) { return firstOf([]string{s.req.RawQuery}, xf) }
	case k.UriPath != nil:
		xf := compileTransforms(k.UriPath.TextTransformations)

		return func(s *evalState) (string, bool) { return firstOf([]string{s.req.Path}, xf) }
	case k.LabelNamespace != nil:
		ns := deref(k.LabelNamespace.Namespace)

		return func(s *evalState) (string, bool) { return labelInNamespace(s.labels, ns) }
	}

	return func(*evalState) (string, bool) { return "", false }
}

func cookieKeyPart(c *types.RateLimitCookie) rateKeyPart {
	xf := compileTransforms(c.TextTransformations)
	name := deref(c.Name)

	return func(s *evalState) (string, bool) {
		for _, p := range s.cookiePairs() {
			if strings.EqualFold(p.k, name) {
				return applyTransforms(xf, p.v), true
			}
		}

		return "", false
	}
}

func firstOf(vals []string, xf []transformFn) (string, bool) {
	if len(vals) == 0 {
		return "", false
	}

	return applyTransforms(xf, vals[0]), true
}

func labelInNamespace(labels []string, ns string) (string, bool) {
	ns = strings.TrimSuffix(ns, ":") + ":"

	for _, l := range labels {
		if strings.Contains(l, ns) {
			return l, true
		}
	}

	return "", false
}

func (n *rateNode) match(s *evalState) bool {
	if n.scopeDown != nil && !n.scopeDown.match(s) {
		return false
	}

	parts := make([]string, 0, len(n.parts))

	for _, p := range n.parts {
		v, ok := p(s)
		if !ok {
			return false
		}

		parts = append(parts, v)
	}

	key := strings.Join(parts, "\x1f")

	return s.eng.rate.hit(n.ruleKey, key, n.spec, s.now) > n.spec.limit
}

// rateLimitedCIDRs formats limited IP keys as host CIDRs split by family.
func rateLimitedCIDRs(keys []string) ([]string, []string) {
	var v4, v6 []string

	for _, k := range keys {
		a, err := netip.ParseAddr(k)
		if err != nil {
			continue
		}

		cidr := netip.PrefixFrom(a, a.BitLen()).String()
		if a.Is4() {
			v4 = append(v4, cidr)
		} else {
			v6 = append(v6, cidr)
		}
	}

	return v4, v6
}
