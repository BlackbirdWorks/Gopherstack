package wafv2

import (
	"net/netip"
	"regexp"
	"slices"
	"strings"

	"github.com/aws/aws-sdk-go-v2/service/wafv2/types"
	"github.com/corazawaf/libinjection-go"
)

// node is one compiled statement.
type node interface {
	match(s *evalState) bool
}

type neverNode struct{}

func (neverNode) match(*evalState) bool { return false }

type andNode []node

func (n andNode) match(s *evalState) bool {
	for _, c := range n {
		if !c.match(s) {
			return false
		}
	}

	return len(n) > 0
}

type orNode []node

func (n orNode) match(s *evalState) bool {
	for _, c := range n {
		if c.match(s) {
			return true
		}
	}

	return false
}

type notNode struct{ inner node }

func (n notNode) match(s *evalState) bool { return !n.inner.match(s) }

// fieldNode matches a predicate against a transformed request component.
type fieldNode struct {
	pred     func(string) bool
	oversize types.OversizeHandling
	xform    []transformFn
	field    fieldSpec
}

func (n *fieldNode) match(s *evalState) bool {
	res := n.field.extract(s)

	switch res.decided {
	case fallbackMatch:
		return true
	case fallbackNoMatch:
		return false
	case fallbackNone:
	}

	if res.oversize {
		switch n.oversize {
		case types.OversizeHandlingMatch:
			return true
		case types.OversizeHandlingNoMatch:
			return false
		default:
		}
	}

	for _, v := range res.vals {
		if n.pred(applyTransforms(n.xform, v)) {
			return true
		}
	}

	return false
}

func (c *compiler) compileStmt(st *types.Statement, path string) node {
	switch {
	case st.AndStatement != nil:
		return andNode(c.compileAll(st.AndStatement.Statements, path))
	case st.OrStatement != nil:
		return orNode(c.compileAll(st.OrStatement.Statements, path))
	case st.NotStatement != nil && st.NotStatement.Statement != nil:
		return notNode{inner: c.compileStmt(st.NotStatement.Statement, path)}
	case st.ByteMatchStatement != nil:
		return compileByteMatch(st.ByteMatchStatement)
	case st.RegexMatchStatement != nil:
		return compileRegexMatch(st.RegexMatchStatement)
	case st.RegexPatternSetReferenceStatement != nil:
		return c.compileRegexSet(st.RegexPatternSetReferenceStatement)
	case st.SizeConstraintStatement != nil:
		return compileSize(st.SizeConstraintStatement)
	case st.SqliMatchStatement != nil:
		s := st.SqliMatchStatement

		return newFieldNode(s.FieldToMatch, s.TextTransformations, s.PreParseTextTransformations, detectSQLi)
	case st.XssMatchStatement != nil:
		s := st.XssMatchStatement

		return newFieldNode(s.FieldToMatch, s.TextTransformations, s.PreParseTextTransformations, detectXSS)
	case st.IPSetReferenceStatement != nil:
		return c.compileIPSet(st.IPSetReferenceStatement)
	case st.GeoMatchStatement != nil:
		return compileGeo(st.GeoMatchStatement)
	case st.LabelMatchStatement != nil:
		return labelNode{key: deref(st.LabelMatchStatement.Key), scope: st.LabelMatchStatement.Scope}
	case st.RateBasedStatement != nil:
		return c.compileRate(st.RateBasedStatement, path)
	}

	return neverNode{}
}

func (c *compiler) compileAll(sts []types.Statement, path string) []node {
	out := make([]node, 0, len(sts))
	for i := range sts {
		out = append(out, c.compileStmt(&sts[i], path))
	}

	return out
}

func newFieldNode(
	f *types.FieldToMatch,
	tt []types.TextTransformation,
	pre []types.PreParseTextTransformation,
	pred func(string) bool,
) *fieldNode {
	fs := compileField(f)
	fs.pre = compilePreParse(pre)

	return &fieldNode{field: fs, oversize: fs.oversize, pred: pred, xform: compileTransforms(tt)}
}

func compileByteMatch(m *types.ByteMatchStatement) node {
	search := string(m.SearchString)

	var pred func(string) bool

	switch m.PositionalConstraint {
	case types.PositionalConstraintExactly:
		pred = func(v string) bool { return v == search }
	case types.PositionalConstraintStartsWith:
		pred = func(v string) bool { return strings.HasPrefix(v, search) }
	case types.PositionalConstraintEndsWith:
		pred = func(v string) bool { return strings.HasSuffix(v, search) }
	case types.PositionalConstraintContains:
		pred = func(v string) bool { return strings.Contains(v, search) }
	case types.PositionalConstraintContainsWord:
		pred = func(v string) bool { return containsWord(v, search) }
	default:
		return neverNode{}
	}

	return newFieldNode(m.FieldToMatch, m.TextTransformations, m.PreParseTextTransformations, pred)
}

func isWordByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func containsWord(v, word string) bool {
	if word == "" {
		return false
	}

	for from := 0; from <= len(v)-len(word); {
		i := strings.Index(v[from:], word)
		if i < 0 {
			return false
		}

		i += from
		end := i + len(word)

		if (i == 0 || !isWordByte(v[i-1])) && (end == len(v) || !isWordByte(v[end])) {
			return true
		}

		from = i + 1
	}

	return false
}

func compileRegexMatch(m *types.RegexMatchStatement) node {
	re, err := regexp.Compile(deref(m.RegexString))
	if err != nil {
		return neverNode{}
	}

	return newFieldNode(m.FieldToMatch, m.TextTransformations, m.PreParseTextTransformations, re.MatchString)
}

func (c *compiler) compileRegexSet(m *types.RegexPatternSetReferenceStatement) node {
	arn := deref(m.ARN)

	var tok string

	var res []*regexp.Regexp

	if sets := c.b.regexPatternSetsByARN.Get(arn); len(sets) > 0 {
		tok = sets[0].LockToken

		for _, e := range sets[0].RegularExpressionList {
			if re, err := regexp.Compile(e.RegexString); err == nil {
				res = append(res, re)
			}
		}
	}

	c.deps = append(c.deps, planDep{kind: depRegexSet, arn: arn, token: tok})

	pred := func(v string) bool {
		for _, re := range res {
			if re.MatchString(v) {
				return true
			}
		}

		return false
	}

	return newFieldNode(m.FieldToMatch, m.TextTransformations, m.PreParseTextTransformations, pred)
}

func compileSize(m *types.SizeConstraintStatement) node {
	size, op := m.Size, m.ComparisonOperator

	pred := func(v string) bool {
		n := int64(len(v))

		switch op {
		case types.ComparisonOperatorEq:
			return n == size
		case types.ComparisonOperatorNe:
			return n != size
		case types.ComparisonOperatorLe:
			return n <= size
		case types.ComparisonOperatorLt:
			return n < size
		case types.ComparisonOperatorGe:
			return n >= size
		case types.ComparisonOperatorGt:
			return n > size
		}

		return false
	}

	return newFieldNode(m.FieldToMatch, m.TextTransformations, m.PreParseTextTransformations, pred)
}

// detectSQLi approximates WAF's SQL injection engine with libinjection's tokenizer-based detector.
func detectSQLi(v string) bool {
	hit, _ := libinjection.IsSQLi(v)

	return hit
}

// detectXSS approximates WAF's cross-site scripting engine with libinjection's HTML5 tokenizer detector.
func detectXSS(v string) bool { return libinjection.IsXSS(v) }

type ipMatcher struct {
	byLen map[int]map[netip.Addr]struct{}
	bits  []int
}

func newIPMatcher(addrs []string) *ipMatcher {
	m := &ipMatcher{byLen: map[int]map[netip.Addr]struct{}{}}

	for _, a := range addrs {
		p, err := netip.ParsePrefix(a)
		if err != nil {
			ip, perr := netip.ParseAddr(a)
			if perr != nil {
				continue
			}

			p = netip.PrefixFrom(ip, ip.BitLen())
		}

		p = p.Masked()
		if m.byLen[p.Bits()] == nil {
			m.byLen[p.Bits()] = map[netip.Addr]struct{}{}
			m.bits = append(m.bits, p.Bits())
		}

		m.byLen[p.Bits()][p.Addr()] = struct{}{}
	}

	return m
}

func (m *ipMatcher) contains(a netip.Addr) bool {
	a = a.Unmap()

	for _, b := range m.bits {
		p, err := a.Prefix(b)
		if err != nil {
			continue
		}

		if _, ok := m.byLen[b][p.Addr()]; ok {
			return true
		}
	}

	return false
}

type ipSetNode struct {
	set      *ipMatcher
	header   string
	position types.ForwardedIPPosition
	fallback types.FallbackBehavior
	forward  bool
}

func (c *compiler) compileIPSet(m *types.IPSetReferenceStatement) node {
	arn := deref(m.ARN)

	var tok string

	set := newIPMatcher(nil)

	if sets := c.b.ipSetsByARN.Get(arn); len(sets) > 0 {
		tok = sets[0].LockToken
		set = newIPMatcher(sets[0].Addresses)
	}

	c.deps = append(c.deps, planDep{kind: depIPSet, arn: arn, token: tok})

	n := &ipSetNode{set: set}
	if f := m.IPSetForwardedIPConfig; f != nil {
		n.forward, n.header, n.position, n.fallback = true, deref(f.HeaderName), f.Position, f.FallbackBehavior
	}

	return n
}

func (n *ipSetNode) match(s *evalState) bool {
	if !n.forward {
		return s.req.ClientIP.IsValid() && n.set.contains(s.req.ClientIP)
	}

	addrs := s.forwardedAddrs(n.header)
	if len(addrs) == 0 {
		return n.fallback == types.FallbackBehaviorMatch
	}

	switch n.position {
	case types.ForwardedIPPositionFirst:
		return n.set.contains(addrs[0])
	case types.ForwardedIPPositionLast:
		return n.set.contains(addrs[len(addrs)-1])
	default:
		return slices.ContainsFunc(addrs, n.set.contains)
	}
}

type geoNode struct {
	header    string
	countries map[string]bool
	fallback  types.FallbackBehavior
	forward   bool
}

func compileGeo(m *types.GeoMatchStatement) node {
	g := &geoNode{countries: map[string]bool{}}
	for _, cc := range m.CountryCodes {
		g.countries[strings.ToUpper(string(cc))] = true
	}

	if f := m.ForwardedIPConfig; f != nil {
		g.forward, g.header, g.fallback = true, deref(f.HeaderName), f.FallbackBehavior
	}

	return g
}

func (g *geoNode) match(s *evalState) bool {
	addr, labelNS := s.req.ClientIP, "clientip"

	if g.forward {
		addrs := s.forwardedAddrs(g.header)
		if len(addrs) == 0 {
			return g.fallback == types.FallbackBehaviorMatch
		}

		addr, labelNS = addrs[0], "forwardedip"
	}

	cc := s.eng.geo.lookup(addr)
	if cc == "" {
		return false
	}

	s.addLabel("awswaf:" + labelNS + ":geo:country:" + cc)

	return g.countries[cc]
}

type labelNode struct {
	key   string
	scope types.LabelMatchScope
}

func (l labelNode) match(s *evalState) bool {
	for _, lbl := range s.labels {
		if labelMatches(lbl, l.key, l.scope) {
			return true
		}
	}

	return false
}

// labelMatches compares on colon-delimited segments: LABEL matches the label's trailing
// segments, NAMESPACE matches contiguous namespace segments of the label (all but its name).
func labelMatches(label, key string, scope types.LabelMatchScope) bool {
	key = strings.Trim(key, ":")
	if key == "" {
		return false
	}

	if scope == types.LabelMatchScopeLabel {
		return label == key || strings.HasSuffix(label, ":"+key)
	}

	ns, _, found := strings.CutLast(label, ":")
	if !found {
		return false
	}

	return ns == key || strings.HasPrefix(ns, key+":") || strings.HasSuffix(ns, ":"+key) ||
		strings.Contains(ns, ":"+key+":")
}
