package wafv2

import (
	"encoding/json/v2"
	"net/url"
	"strconv"
	"strings"

	"github.com/aws/aws-sdk-go-v2/service/wafv2/types"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

const (
	maxInspectedHeaderBytes = 8192
	maxInspectedHeaders     = 200
	maxInspectedCookies     = 200
)

type kv struct{ k, v string }

type fallback int8

const (
	fallbackNone fallback = iota
	fallbackMatch
	fallbackNoMatch
)

// fieldResult is what a FieldToMatch yielded for one request.
type fieldResult struct {
	vals     []string
	decided  fallback
	oversize bool
}

type fieldKind uint8

const (
	fkNone fieldKind = iota
	fkAllQuery
	fkBody
	fkCookies
	fkHeaderOrder
	fkHeaders
	fkFingerprint
	fkJSON
	fkMethod
	fkQueryString
	fkSingleHeader
	fkSingleQuery
	fkFragment
	fkURIPath
)

type fieldSpec struct {
	json       *types.JsonBody
	name       string
	scope      types.MapMatchScope
	oversize   types.OversizeHandling
	fallback   types.FallbackBehavior
	included   []string
	excluded   []string
	pre        preParse
	kind       fieldKind
	matchAll   bool
	pathFilter bool
}

func compileField(f *types.FieldToMatch) fieldSpec {
	switch {
	case f == nil:
		return fieldSpec{}
	case f.UriPath != nil:
		return fieldSpec{kind: fkURIPath}
	case f.QueryString != nil:
		return fieldSpec{kind: fkQueryString}
	case f.Method != nil:
		return fieldSpec{kind: fkMethod}
	case f.AllQueryArguments != nil:
		return fieldSpec{kind: fkAllQuery}
	case f.Body != nil:
		return fieldSpec{kind: fkBody, oversize: f.Body.OversizeHandling}
	case f.SingleHeader != nil:
		return fieldSpec{kind: fkSingleHeader, name: strings.ToLower(deref(f.SingleHeader.Name))}
	case f.SingleQueryArgument != nil:
		return fieldSpec{kind: fkSingleQuery, name: strings.ToLower(deref(f.SingleQueryArgument.Name))}
	}

	return compileMapField(f)
}

func compileMapField(f *types.FieldToMatch) fieldSpec {
	switch {
	case f.Headers != nil:
		return compileHeaders(f.Headers)
	case f.Cookies != nil:
		return compileCookies(f.Cookies)
	case f.JsonBody != nil:
		return compileJSONField(f.JsonBody)
	case f.HeaderOrder != nil:
		return fieldSpec{kind: fkHeaderOrder, oversize: f.HeaderOrder.OversizeHandling}
	case f.JA3Fingerprint != nil:
		return fieldSpec{kind: fkFingerprint, fallback: f.JA3Fingerprint.FallbackBehavior}
	case f.JA4Fingerprint != nil:
		return fieldSpec{kind: fkFingerprint, fallback: f.JA4Fingerprint.FallbackBehavior}
	case f.UriFragment != nil:
		return fieldSpec{kind: fkFragment, fallback: f.UriFragment.FallbackBehavior}
	}

	return fieldSpec{}
}

func compileHeaders(h *types.Headers) fieldSpec {
	fs := fieldSpec{kind: fkHeaders, scope: h.MatchScope, oversize: h.OversizeHandling}
	if p := h.MatchPattern; p != nil {
		fs.matchAll = p.All != nil
		fs.included = lowerAll(p.IncludedHeaders)
		fs.excluded = lowerAll(p.ExcludedHeaders)
	}

	return fs
}

func compileCookies(c *types.Cookies) fieldSpec {
	fs := fieldSpec{kind: fkCookies, scope: c.MatchScope, oversize: c.OversizeHandling}
	if p := c.MatchPattern; p != nil {
		fs.matchAll = p.All != nil
		fs.included = p.IncludedCookies
		fs.excluded = p.ExcludedCookies
	}

	return fs
}

func compileJSONField(j *types.JsonBody) fieldSpec {
	fs := fieldSpec{kind: fkJSON, json: j, scope: types.MapMatchScope(j.MatchScope), oversize: j.OversizeHandling}
	if p := j.MatchPattern; p != nil {
		fs.matchAll = p.All != nil
		fs.included = p.IncludedPaths
		fs.pathFilter = len(p.IncludedPaths) > 0
	}

	return fs
}

func lowerAll(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = strings.ToLower(s)
	}

	return out
}

func (f *fieldSpec) extract(s *evalState) fieldResult {
	switch f.kind {
	case fkURIPath:
		return fieldResult{vals: []string{s.req.Path}}
	case fkQueryString:
		return fieldResult{vals: []string{f.pre.rewrite(s.req.RawQuery)}}
	case fkMethod:
		return fieldResult{vals: []string{s.req.Method}}
	case fkAllQuery:
		return fieldResult{vals: valuesOf(f.queryPairs(s))}
	case fkSingleQuery:
		return fieldResult{vals: valuesNamed(f.queryPairs(s), f.name)}
	case fkSingleHeader:
		return fieldResult{vals: s.headerValues(f.name)}
	case fkBody:
		return f.extractBody(s)
	case fkHeaders:
		return f.extractHeaders(s)
	case fkCookies:
		return f.extractCookies(s)
	case fkJSON:
		return f.extractJSON(s)
	case fkHeaderOrder:
		return fieldResult{vals: []string{s.headerOrder()}}
	case fkFingerprint, fkFragment:
		return fieldResult{decided: fallbackOf(f.fallback)}
	case fkNone:
	}

	return fieldResult{}
}

func fallbackOf(b types.FallbackBehavior) fallback {
	if b == types.FallbackBehaviorMatch {
		return fallbackMatch
	}

	return fallbackNoMatch
}

func (f *fieldSpec) extractBody(s *evalState) fieldResult {
	body, over := s.inspectedBody()

	return fieldResult{vals: []string{string(body)}, oversize: over}
}

func (f *fieldSpec) wantScope(isKey bool) bool {
	switch f.scope {
	case types.MapMatchScopeKey:
		return isKey
	case types.MapMatchScopeValue:
		return !isKey
	default:
		return true
	}
}

func (f *fieldSpec) selected(name string, lower bool) bool {
	cmp := name
	if lower {
		cmp = strings.ToLower(name)
	}

	switch {
	case f.matchAll:
		return true
	case len(f.included) > 0:
		return contains(f.included, cmp, !lower)
	case len(f.excluded) > 0:
		return !contains(f.excluded, cmp, !lower)
	}

	return false
}

func contains(list []string, v string, fold bool) bool {
	for _, x := range list {
		if x == v || (fold && strings.EqualFold(x, v)) {
			return true
		}
	}

	return false
}

func (f *fieldSpec) collect(pairs []kv, lower bool) []string {
	var out []string

	for _, p := range pairs {
		if !f.selected(p.k, lower) {
			continue
		}

		if f.wantScope(true) {
			out = append(out, p.k)
		}

		if f.wantScope(false) {
			out = append(out, p.v)
		}
	}

	return out
}

func (f *fieldSpec) extractHeaders(s *evalState) fieldResult {
	pairs := make([]kv, 0, len(s.req.Headers))
	size := 0

	for _, h := range s.req.Headers {
		pairs = append(pairs, kv{k: strings.ToLower(h.Name), v: h.Value})
		size += len(h.Name) + len(h.Value)
	}

	return fieldResult{
		vals:     f.collect(pairs, true),
		oversize: size > maxInspectedHeaderBytes || len(pairs) > maxInspectedHeaders,
	}
}

func (f *fieldSpec) extractCookies(s *evalState) fieldResult {
	pairs := s.cookiePairs()
	size := 0

	for _, p := range pairs {
		size += len(p.k) + len(p.v)
	}

	return fieldResult{
		vals:     f.collect(pairs, false),
		oversize: size > maxInspectedHeaderBytes || len(pairs) > maxInspectedCookies,
	}
}

func (f *fieldSpec) extractJSON(s *evalState) fieldResult {
	body, over := s.inspectedBody()

	var doc any
	if err := json.Unmarshal(body, &doc, jsonx.V1()); err != nil {
		switch f.json.InvalidFallbackBehavior {
		case types.BodyParsingFallbackBehaviorMatch:
			return fieldResult{decided: fallbackMatch}
		case types.BodyParsingFallbackBehaviorEvaluateAsString:
			return fieldResult{vals: []string{string(body)}, oversize: over}
		default:
			return fieldResult{decided: fallbackNoMatch}
		}
	}

	var out []string

	walkJSON(doc, "", func(ptr, key, val string) {
		if f.pathFilter && !pathIncluded(f.included, ptr) {
			return
		}

		if f.wantScope(false) {
			out = append(out, val)
		}

		if key != "" && f.wantScope(true) {
			out = append(out, key)
		}
	})

	return fieldResult{vals: out, oversize: over}
}

func pathIncluded(paths []string, ptr string) bool {
	for _, p := range paths {
		if ptr == p || strings.HasPrefix(ptr, p+"/") {
			return true
		}
	}

	return false
}

func escapePointer(k string) string {
	return strings.ReplaceAll(strings.ReplaceAll(k, "~", "~0"), "/", "~1")
}

// walkJSON visits every scalar with its JSON pointer and the key it sits under.
func walkJSON(v any, ptr string, fn func(ptr, key, val string)) {
	walkJSONKey(v, ptr, "", fn)
}

func walkJSONKey(v any, ptr, key string, fn func(ptr, key, val string)) {
	switch t := v.(type) {
	case map[string]any:
		for k, c := range t {
			if isScalar(c) {
				fn(ptr+"/"+escapePointer(k), k, scalarString(c))

				continue
			}

			walkJSONKey(c, ptr+"/"+escapePointer(k), k, fn)
		}
	case []any:
		for i, c := range t {
			p := ptr + "/" + strconv.Itoa(i)
			if isScalar(c) {
				fn(p, key, scalarString(c))

				continue
			}

			walkJSONKey(c, p, key, fn)
		}
	default:
		fn(ptr, key, scalarString(v))
	}
}

func isScalar(v any) bool {
	switch v.(type) {
	case map[string]any, []any:
		return false
	}

	return true
}

func scalarString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case bool:
		return strconv.FormatBool(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	}

	return ""
}

func valuesOf(pairs []kv) []string {
	out := make([]string, 0, len(pairs))
	for _, p := range pairs {
		out = append(out, p.v)
	}

	return out
}

func valuesNamed(pairs []kv, name string) []string {
	var out []string

	for _, p := range pairs {
		if strings.EqualFold(p.k, name) {
			out = append(out, p.v)
		}
	}

	return out
}

func parseQueryPairs(raw string) []kv {
	if raw == "" {
		return nil
	}

	var out []kv

	for part := range strings.SplitSeq(raw, "&") {
		if part == "" {
			continue
		}

		k, v, _ := strings.Cut(part, "=")
		out = append(out, kv{k: unescapeQuery(k), v: unescapeQuery(v)})
	}

	return out
}

func unescapeQuery(s string) string {
	if u, err := url.QueryUnescape(s); err == nil {
		return u
	}

	return s
}

func parseCookies(headers []string) []kv {
	var out []kv

	for _, h := range headers {
		for part := range strings.SplitSeq(h, ";") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}

			k, v, _ := strings.Cut(part, "=")
			out = append(out, kv{k: strings.TrimSpace(k), v: strings.TrimSpace(v)})
		}
	}

	return out
}

// preParse holds the PreParseTextTransformations that apply to query strings and arguments.
type preParse struct {
	urlDecode, urlDecodeUni, semicolons, combine bool
}

func compilePreParse(in []types.PreParseTextTransformation) preParse {
	var p preParse

	for _, t := range in {
		switch t.Type {
		case types.PreParseTextTransformationTypeUrlDecode:
			p.urlDecode = true
		case types.PreParseTextTransformationTypeUrlDecodeUni:
			p.urlDecodeUni = true
		case types.PreParseTextTransformationTypeReplaceSemicolonsWithAmpersands:
			p.semicolons = true
		case types.PreParseTextTransformationTypeCombineDuplicateQueryArgsByComma:
			p.combine = true
		case types.PreParseTextTransformationTypeNone:
		}
	}

	return p
}

func (p preParse) rewrite(raw string) string {
	if p.semicolons {
		raw = strings.ReplaceAll(raw, ";", "&")
	}

	if p.urlDecodeUni {
		raw = urlDecodeUni(raw)
	} else if p.urlDecode {
		raw = urlDecode(raw)
	}

	if p.combine {
		raw = combineDuplicateArgs(raw)
	}

	return raw
}

func combineDuplicateArgs(raw string) string {
	var order []string

	vals := map[string][]string{}

	for part := range strings.SplitSeq(raw, "&") {
		k, v, _ := strings.Cut(part, "=")
		if _, seen := vals[k]; !seen {
			order = append(order, k)
		}

		vals[k] = append(vals[k], v)
	}

	out := make([]string, 0, len(order))
	for _, k := range order {
		out = append(out, k+"="+strings.Join(vals[k], ","))
	}

	return strings.Join(out, "&")
}

func (f *fieldSpec) queryPairs(s *evalState) []kv {
	if f.pre == (preParse{}) {
		return s.queryArgs()
	}

	return parseQueryPairs(f.pre.rewrite(s.req.RawQuery))
}
