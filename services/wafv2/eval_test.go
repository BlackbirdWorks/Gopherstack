package wafv2 //nolint:testpackage // needs the engine clock and plan cache.

import (
	"context"
	"encoding/base64"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	"github.com/blackbirdworks/gopherstack/pkgs/wafhook"
)

const evalVis = `{"SampledRequestsEnabled":true,"CloudWatchMetricsEnabled":true,"MetricName":"%s"}`

type evalFixture struct {
	b     *InMemoryBackend
	clock time.Time
}

func newEvalFixture(t *testing.T) *evalFixture {
	t.Helper()

	f := &evalFixture{b: NewInMemoryBackend("111122223333", "us-east-1"), clock: time.Unix(1_700_000_000, 0)}
	f.b.eng.now = func() time.Time { return f.clock }

	return f
}

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

func ruleJSON(name string, prio int, stmt, action string) string {
	return fmt.Sprintf(`{"Name":%q,"Priority":%d,"Statement":%s,"Action":%s,"VisibilityConfig":`+evalVis+`}`,
		name, prio, stmt, action, name)
}

func parseRules(t *testing.T, rules ...string) []map[string]any {
	t.Helper()

	out := make([]map[string]any, 0, len(rules))

	for _, r := range rules {
		var m map[string]any

		require.NoError(t, json.Unmarshal([]byte(r), &m, jsonx.V1()))

		out = append(out, m)
	}

	return out
}

func (f *evalFixture) acl(t *testing.T, name, defaultAction string, extra []jsontext.Value, rules ...string) string {
	t.Helper()

	var bodies, assoc jsontext.Value

	if len(extra) > 0 {
		bodies = extra[0]
	}

	if len(extra) > 1 {
		assoc = extra[1]
	}

	w, err := f.b.CreateWebACL(context.Background(), name, ScopeRegional, "", jsontext.Value(defaultAction),
		jsontext.Value(fmt.Sprintf(evalVis, name)), parseRules(t, rules...), nil, bodies, assoc,
		nil, nil, nil, nil, nil, nil, nil)
	require.NoError(t, err)

	return w.ARN
}

func (f *evalFixture) eval(arn string, r *wafhook.Request) wafhook.Decision {
	return f.b.Evaluate(context.Background(), arn, r)
}

func get(path, query string) *wafhook.Request {
	return &wafhook.Request{
		Method: "GET", Path: path, RawQuery: query, Proto: "HTTP/1.1",
		ClientIP: netip.MustParseAddr("203.0.113.9"), ResourceType: wafhook.ResourceAPIGateway,
	}
}

func withHeader(r *wafhook.Request, k, v string) *wafhook.Request {
	r.Headers = append(r.Headers, wafhook.Header{Name: k, Value: v})

	return r
}

func withBody(r *wafhook.Request, body string) *wafhook.Request {
	r.Method, r.Body = "POST", []byte(body)

	return r
}

const (
	allowDefault = `{"Allow":{}}`
	blockDefault = `{"Block":{}}`
	blockRule    = `{"Block":{}}`
	countRule    = `{"Count":{}}`
	allowRule    = `{"Allow":{}}`
)

func bm(field, constraint, search string, transforms ...string) string {
	parts := make([]string, 0, len(transforms))
	for i, tr := range transforms {
		parts = append(parts, fmt.Sprintf(`{"Priority":%d,"Type":%q}`, i, tr))
	}

	tt := strings.Join(parts, ",")

	return fmt.Sprintf(`{"ByteMatchStatement":{"FieldToMatch":%s,"PositionalConstraint":%q,"SearchString":%q,`+
		`"TextTransformations":[%s]}}`, field, constraint, b64(search), tt)
}

func TestStatementMatching(t *testing.T) {
	t.Parallel()

	cases := []struct {
		req  *wafhook.Request
		name string
		stmt string
		want wafhook.Action
	}{
		{get("/admin", ""), "exactly path", bm(`{"UriPath":{}}`, "EXACTLY", "/admin"), wafhook.ActionBlock},
		{get("/admin/x", ""), "exactly path miss", bm(`{"UriPath":{}}`, "EXACTLY", "/admin"), wafhook.ActionAllow},
		{get("/admin/x", ""), "starts with", bm(`{"UriPath":{}}`, "STARTS_WITH", "/admin"), wafhook.ActionBlock},
		{get("/a/b.php", ""), "ends with", bm(`{"UriPath":{}}`, "ENDS_WITH", ".php"), wafhook.ActionBlock},
		{get("/a/evil/b", ""), "contains", bm(`{"UriPath":{}}`, "CONTAINS", "evil"), wafhook.ActionBlock},
		{
			get("/a/evil_x/b", ""),
			"contains word miss",
			bm(`{"UriPath":{}}`, "CONTAINS_WORD", "evil"),
			wafhook.ActionAllow,
		},
		{get("/a/evil/b", ""), "contains word", bm(`{"UriPath":{}}`, "CONTAINS_WORD", "evil"), wafhook.ActionBlock},
		{get("/ADMIN", ""), "lowercase", bm(`{"UriPath":{}}`, "EXACTLY", "/admin", "LOWERCASE"), wafhook.ActionBlock},
		{
			get("/%61dmin", ""),
			"url decode",
			bm(`{"UriPath":{}}`, "EXACTLY", "/admin", "URL_DECODE"),
			wafhook.ActionBlock,
		},
		{
			get("/a/../admin", ""),
			"normalize path",
			bm(`{"UriPath":{}}`, "EXACTLY", "/admin", "NORMALIZE_PATH"),
			wafhook.ActionBlock,
		},
		{get("/", "q=bad"), "query string", bm(`{"QueryString":{}}`, "CONTAINS", "bad"), wafhook.ActionBlock},
		{
			get("/", "a=1&token=bad"),
			"single query arg",
			bm(`{"SingleQueryArgument":{"Name":"token"}}`, "EXACTLY", "bad"),
			wafhook.ActionBlock,
		},
		{get("/", "a=bad"), "all query args", bm(`{"AllQueryArguments":{}}`, "EXACTLY", "bad"), wafhook.ActionBlock},
		{
			withHeader(get("/", ""), "User-Agent", "sqlmap/1.0"),
			"single header",
			bm(`{"SingleHeader":{"Name":"user-agent"}}`, "CONTAINS", "sqlmap"),
			wafhook.ActionBlock,
		},
		{get("/", ""), "method", bm(`{"Method":{}}`, "EXACTLY", "GET"), wafhook.ActionBlock},
		{
			withHeader(get("/", ""), "Cookie", "a=1; session=bad"), "cookie value",
			bm(
				`{"Cookies":{"MatchPattern":{"All":{}},"MatchScope":"VALUE","OversizeHandling":"CONTINUE"}}`,
				"EXACTLY",
				"bad",
			),
			wafhook.ActionBlock,
		},
		{
			withHeader(get("/", ""), "X-Token", "bad"), "headers included",
			bm(
				`{"Headers":{"MatchPattern":{"IncludedHeaders":["x-token"]},`+
					`"MatchScope":"VALUE","OversizeHandling":"CONTINUE"}}`,
				"EXACTLY",
				"bad",
			),
			wafhook.ActionBlock,
		},
		{
			withBody(get("/", ""), "hello bad world"), "body",
			bm(`{"Body":{"OversizeHandling":"CONTINUE"}}`, "CONTAINS", "bad"), wafhook.ActionBlock,
		},
		{
			withBody(get("/", ""), `{"user":{"name":"bad"}}`), "json body value",
			bm(
				`{"JsonBody":{"MatchPattern":{"All":{}},"MatchScope":"VALUE","OversizeHandling":"CONTINUE"}}`,
				"EXACTLY",
				"bad",
			),
			wafhook.ActionBlock,
		},
		{
			withBody(get("/", ""), `{"user":{"name":"bad"},"other":"ok"}`), "json included path miss",
			bm(
				`{"JsonBody":{"MatchPattern":{"IncludedPaths":["/other"]},`+
					`"MatchScope":"VALUE","OversizeHandling":"CONTINUE"}}`,
				"EXACTLY",
				"bad",
			),
			wafhook.ActionAllow,
		},
		{
			withBody(get("/", ""), `not json`), "json invalid fallback match",
			bm(
				`{"JsonBody":{"MatchPattern":{"All":{}},"MatchScope":"VALUE","InvalidFallbackBehavior":"MATCH"}}`,
				"EXACTLY",
				"x",
			),
			wafhook.ActionBlock,
		},
		{
			get("/", ""), "ja3 fallback match",
			bm(`{"JA3Fingerprint":{"FallbackBehavior":"MATCH"}}`, "EXACTLY", "x"), wafhook.ActionBlock,
		},
		{
			get("/a/b", ""), "regex match",
			`{"RegexMatchStatement":{"RegexString":"^/a/[a-z]$","FieldToMatch":{"UriPath":{}},` +
				`"TextTransformations":[{"Priority":0,"Type":"NONE"}]}}`,
			wafhook.ActionBlock,
		},
		{
			get("/a/bb", ""), "regex miss",
			`{"RegexMatchStatement":{"RegexString":"^/a/[a-z]$","FieldToMatch":{"UriPath":{}},` +
				`"TextTransformations":[{"Priority":0,"Type":"NONE"}]}}`,
			wafhook.ActionAllow,
		},
		{
			get("/12345", ""), "size gt",
			`{"SizeConstraintStatement":{"FieldToMatch":{"UriPath":{}},"ComparisonOperator":"GT",` +
				`"Size":5,"TextTransformations":[{"Priority":0,"Type":"NONE"}]}}`,
			wafhook.ActionBlock,
		},
		{
			get("/", "q=1' OR '1'='1"), "sqli",
			`{"SqliMatchStatement":{"FieldToMatch":{"QueryString":{}},"TextTransformations":[{"Priority":0,` +
				`"Type":"URL_DECODE"}]}}`,
			wafhook.ActionBlock,
		},
		{
			get("/", "q=hello"), "sqli miss",
			`{"SqliMatchStatement":{"FieldToMatch":{"QueryString":{}},"TextTransformations":[{"Priority":0,` +
				`"Type":"URL_DECODE"}]}}`,
			wafhook.ActionAllow,
		},
		{
			get("/", "q=%3Cscript%3Ealert(1)%3C/script%3E"), "xss",
			`{"XssMatchStatement":{"FieldToMatch":{"QueryString":{}},"TextTransformations":[{"Priority":0,` +
				`"Type":"URL_DECODE"}]}}`,
			wafhook.ActionBlock,
		},
		{
			get("/", ""), "not statement",
			`{"NotStatement":{"Statement":` + bm(`{"UriPath":{}}`, "EXACTLY", "/other") + `}}`, wafhook.ActionBlock,
		},
		{
			get("/a", "x=1"), "and statement",
			`{"AndStatement":{"Statements":[` + bm(
				`{"UriPath":{}}`,
				"EXACTLY",
				"/a",
			) + `,` + bm(
				`{"QueryString":{}}`,
				"EXACTLY",
				"x=2",
			) + `]}}`,
			wafhook.ActionAllow,
		},
		{
			get("/a", "x=1"), "or statement",
			`{"OrStatement":{"Statements":[` + bm(
				`{"UriPath":{}}`,
				"EXACTLY",
				"/zzz",
			) + `,` + bm(
				`{"QueryString":{}}`,
				"EXACTLY",
				"x=1",
			) + `]}}`,
			wafhook.ActionBlock,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newEvalFixture(t)
			arn := f.acl(t, "acl", allowDefault, nil, ruleJSON("r1", 0, tc.stmt, blockRule))

			assert.Equal(t, tc.want, f.eval(arn, tc.req).Action)
		})
	}
}

func TestBodyOversize(t *testing.T) {
	t.Parallel()

	big := make([]byte, 20*1024)
	for i := range big {
		big[i] = 'a'
	}

	tail := string(big) + "bad"

	cases := []struct {
		name     string
		oversize string
		rt       wafhook.ResourceType
		want     wafhook.Action
		assoc    jsontext.Value
	}{
		{
			name:     "continue beyond limit misses",
			oversize: "CONTINUE",
			rt:       wafhook.ResourceAPIGateway,
			want:     wafhook.ActionAllow,
		},
		{name: "match on oversize", oversize: "MATCH", rt: wafhook.ResourceAPIGateway, want: wafhook.ActionBlock},
		{name: "no match on oversize", oversize: "NO_MATCH", rt: wafhook.ResourceAPIGateway, want: wafhook.ActionAllow},
		{
			name: "raised limit sees tail", oversize: "CONTINUE", rt: wafhook.ResourceAPIGateway,
			assoc: jsontext.Value(`{"RequestBody":{"API_GATEWAY":{"DefaultSizeInspectionLimit":"KB_32"}}}`),
			want:  wafhook.ActionBlock,
		},
		{name: "alb limit is 8kb", oversize: "NO_MATCH", rt: wafhook.ResourceALB, want: wafhook.ActionAllow},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newEvalFixture(t)
			stmt := bm(`{"Body":{"OversizeHandling":"`+tc.oversize+`"}}`, "ENDS_WITH", "bad")
			extra := []jsontext.Value{nil, tc.assoc}
			arn := f.acl(t, "acl", allowDefault, extra, ruleJSON("r1", 0, stmt, blockRule))

			r := withBody(get("/", ""), tail)
			r.ResourceType = tc.rt

			assert.Equal(t, tc.want, f.eval(arn, r).Action)
		})
	}
}

func TestRulePriorityAndTermination(t *testing.T) {
	t.Parallel()

	path := bm(`{"UriPath":{}}`, "EXACTLY", "/x")

	cases := []struct {
		name    string
		def     string
		want    wafhook.Action
		rules   []string
		wantHdr int
	}{
		{
			"lowest priority wins",
			allowDefault,
			wafhook.ActionAllow,
			[]string{ruleJSON("b", 5, path, blockRule), ruleJSON("a", 1, path, allowRule)},
			0,
		},
		{
			"count does not terminate",
			allowDefault,
			wafhook.ActionBlock,
			[]string{ruleJSON("c", 0, path, countRule), ruleJSON("b", 1, path, blockRule)},
			0,
		},
		{
			"count only falls to default allow",
			allowDefault,
			wafhook.ActionAllow,
			[]string{ruleJSON("c", 0, path, countRule)},
			0,
		},
		{"default block", blockDefault, wafhook.ActionBlock, nil, 0},
		{
			"allow beats later block",
			blockDefault,
			wafhook.ActionAllow,
			[]string{ruleJSON("a", 0, path, allowRule), ruleJSON("b", 1, path, blockRule)},
			0,
		},
		{"count inserts headers", allowDefault, wafhook.ActionAllow, []string{
			ruleJSON(
				"c",
				0,
				path,
				`{"Count":{"CustomRequestHandling":{"InsertHeaders":[{"Name":"seen","Value":"1"}]}}}`,
			),
		}, 1},
		{"allow inserts headers", blockDefault, wafhook.ActionAllow, []string{
			ruleJSON(
				"a",
				0,
				path,
				`{"Allow":{"CustomRequestHandling":{"InsertHeaders":[{"Name":"ok","Value":"y"}]}}}`,
			),
		}, 1},
		{
			"captcha terminates",
			allowDefault,
			wafhook.ActionCaptcha,
			[]string{ruleJSON("a", 0, path, `{"Captcha":{}}`)},
			0,
		},
		{
			"challenge terminates",
			allowDefault,
			wafhook.ActionChallenge,
			[]string{ruleJSON("a", 0, path, `{"Challenge":{}}`)},
			0,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newEvalFixture(t)
			arn := f.acl(t, "acl", tc.def, nil, tc.rules...)

			d := f.eval(arn, get("/x", ""))
			assert.Equal(t, tc.want, d.Action)
			assert.Len(t, d.InsertHeaders, tc.wantHdr)

			for _, h := range d.InsertHeaders {
				assert.Contains(t, h.Name, "x-amzn-waf-")
			}
		})
	}
}

func TestInterstitialStatuses(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		action string
		status int
	}{
		{"captcha", `{"Captcha":{}}`, 405},
		{"challenge", `{"Challenge":{}}`, 202},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newEvalFixture(t)
			arn := f.acl(t, "acl", allowDefault, nil,
				ruleJSON("a", 0, bm(`{"UriPath":{}}`, "EXACTLY", "/x"), tc.action))

			d := f.eval(arn, get("/x", ""))
			assert.Equal(t, tc.status, d.Status)
			assert.Equal(t, tc.name, d.Headers[0].Value)
		})
	}
}

func TestCustomResponse(t *testing.T) {
	t.Parallel()

	bodies := jsontext.Value(`{"deny":{"ContentType":"APPLICATION_JSON","Content":"{\"no\":true}"}}`)
	action := `{"Block":{"CustomResponse":{"ResponseCode":451,"CustomResponseBodyKey":"deny",` +
		`"ResponseHeaders":[{"Name":"x-why","Value":"policy"}]}}}`

	f := newEvalFixture(t)
	arn := f.acl(t, "acl", allowDefault, []jsontext.Value{bodies},
		ruleJSON("a", 0, bm(`{"UriPath":{}}`, "EXACTLY", "/x"), action))

	d := f.eval(arn, get("/x", ""))
	assert.Equal(t, wafhook.ActionBlock, d.Action)
	assert.Equal(t, 451, d.Status)
	assert.True(t, d.CustomResponse)
	assert.Equal(t, "application/json", d.ContentType)
	assert.JSONEq(t, `{"no":true}`, string(d.Body))
	assert.Equal(t, []wafhook.Header{{Name: "x-why", Value: "policy"}}, d.Headers)

	plain := f.eval(f.acl(t, "plain", blockDefault, nil), get("/y", ""))
	assert.Equal(t, defaultBlockStatus, plain.Status)
	assert.False(t, plain.CustomResponse)
}

func TestLabels(t *testing.T) {
	t.Parallel()

	labeler := `{"Name":"lab","Priority":0,"Statement":` + bm(`{"UriPath":{}}`, "STARTS_WITH", "/") +
		`,"Action":{"Count":{}},"RuleLabels":[{"Name":"suspicious"}],` +
		`"VisibilityConfig":` + fmt.Sprintf(evalVis, "lab") + `}`

	cases := []struct {
		name  string
		stmt  string
		want  wafhook.Action
		order []int
	}{
		{"label scope", `{"LabelMatchStatement":{"Scope":"LABEL","Key":"suspicious"}}`, wafhook.ActionBlock, []int{1}},
		{
			"fully qualified label",
			`{"LabelMatchStatement":{"Scope":"LABEL","Key":"awswaf:111122223333:webacl:acl:suspicious"}}`,
			wafhook.ActionBlock,
			[]int{1},
		},
		{
			"namespace scope",
			`{"LabelMatchStatement":{"Scope":"NAMESPACE","Key":"awswaf:111122223333:webacl:acl:"}}`,
			wafhook.ActionBlock,
			[]int{1},
		},
		{"wrong label", `{"LabelMatchStatement":{"Scope":"LABEL","Key":"other"}}`, wafhook.ActionAllow, []int{1}},
		{
			"label from later rule not visible",
			`{"LabelMatchStatement":{"Scope":"LABEL","Key":"suspicious"}}`,
			wafhook.ActionAllow,
			[]int{-1},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newEvalFixture(t)
			reader := ruleJSON("reader", 5, tc.stmt, blockRule)

			lab := labeler
			if tc.order[0] < 0 {
				lab = `{"Name":"lab","Priority":9,"Statement":` + bm(`{"UriPath":{}}`, "STARTS_WITH", "/") +
					`,"Action":{"Count":{}},"RuleLabels":[{"Name":"suspicious"}],` +
					`"VisibilityConfig":` + fmt.Sprintf(evalVis, "lab") + `}`
			}

			arn := f.acl(t, "acl", allowDefault, nil, lab, reader)
			assert.Equal(t, tc.want, f.eval(arn, get("/", "")).Action)
		})
	}
}

func TestIPSetReference(t *testing.T) {
	t.Parallel()

	cases := []struct {
		req      *wafhook.Request
		name     string
		cfg      string
		version  string
		addrs    []string
		wantHit  bool
		fallback bool
	}{
		{get("/", ""), "source ip in cidr", ``, IPVersionIPv4, []string{"203.0.113.0/24"}, true, false},
		{get("/", ""), "source ip outside", ``, IPVersionIPv4, []string{"198.51.100.0/24"}, false, false},
		{
			withHeader(get("/", ""), "X-Forwarded-For", "198.51.100.7, 10.0.0.1"),
			"forwarded first",
			`,"IPSetForwardedIPConfig":{"HeaderName":"X-Forwarded-For",` +
				`"Position":"FIRST","FallbackBehavior":"NO_MATCH"}`,
			IPVersionIPv4,
			[]string{"198.51.100.7/32"},
			true,
			false,
		},
		{
			withHeader(get("/", ""), "X-Forwarded-For", "198.51.100.7, 10.0.0.1"),
			"forwarded last",
			`,"IPSetForwardedIPConfig":{"HeaderName":"X-Forwarded-For",` +
				`"Position":"LAST","FallbackBehavior":"NO_MATCH"}`,
			IPVersionIPv4,
			[]string{"198.51.100.7/32"},
			false,
			false,
		},
		{
			withHeader(get("/", ""), "X-Forwarded-For", "198.51.100.7, 10.0.0.1"),
			"forwarded any",
			`,"IPSetForwardedIPConfig":{"HeaderName":"X-Forwarded-For","Position":"ANY","FallbackBehavior":"NO_MATCH"}`,
			IPVersionIPv4,
			[]string{"10.0.0.0/8"},
			true,
			false,
		},
		{
			get("/", ""),
			"forwarded missing header match fallback",
			`,"IPSetForwardedIPConfig":{"HeaderName":"X-Forwarded-For","Position":"FIRST","FallbackBehavior":"MATCH"}`,
			IPVersionIPv4,
			[]string{"10.0.0.0/8"},
			true,
			true,
		},
		{func() *wafhook.Request {
			r := get("/", "")
			r.ClientIP = netip.MustParseAddr("2001:db8::5")

			return r
		}(), "ipv6", ``, IPVersionIPv6, []string{"2001:db8::/32"}, true, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newEvalFixture(t)
			set, err := f.b.CreateIPSet(context.Background(), "set", ScopeRegional, "", tc.version, tc.addrs, nil)
			require.NoError(t, err)

			stmt := fmt.Sprintf(`{"IPSetReferenceStatement":{"ARN":%q%s}}`, set.ARN, tc.cfg)
			arn := f.acl(t, "acl", allowDefault, nil, ruleJSON("r", 0, stmt, blockRule))

			want := wafhook.ActionAllow
			if tc.wantHit {
				want = wafhook.ActionBlock
			}

			assert.Equal(t, want, f.eval(arn, tc.req).Action)
		})
	}
}

func TestIPSetUpdateInvalidatesPlan(t *testing.T) {
	t.Parallel()

	f := newEvalFixture(t)
	set, err := f.b.CreateIPSet(
		context.Background(),
		"set",
		ScopeRegional,
		"",
		IPVersionIPv4,
		[]string{"198.51.100.0/24"},
		nil,
	)
	require.NoError(t, err)

	stmt := fmt.Sprintf(`{"IPSetReferenceStatement":{"ARN":%q}}`, set.ARN)
	arn := f.acl(t, "acl", allowDefault, nil, ruleJSON("r", 0, stmt, blockRule))

	assert.Equal(t, wafhook.ActionAllow, f.eval(arn, get("/", "")).Action)

	_, err = f.b.UpdateIPSet(context.Background(), set.ID, "", set.LockToken, []string{"203.0.113.0/24"})
	require.NoError(t, err)

	assert.Equal(t, wafhook.ActionBlock, f.eval(arn, get("/", "")).Action)
}

func TestRegexPatternSetReference(t *testing.T) {
	t.Parallel()

	f := newEvalFixture(t)
	set, err := f.b.CreateRegexPatternSet(context.Background(), "rs", ScopeRegional, "",
		[]RegexEntry{{RegexString: `^/secret/.*`}, {RegexString: `\.bak$`}}, nil)
	require.NoError(t, err)

	stmt := fmt.Sprintf(`{"RegexPatternSetReferenceStatement":{"ARN":%q,"FieldToMatch":{"UriPath":{}},`+
		`"TextTransformations":[{"Priority":0,"Type":"NONE"}]}}`, set.ARN)
	arn := f.acl(t, "acl", allowDefault, nil, ruleJSON("r", 0, stmt, blockRule))

	assert.Equal(t, wafhook.ActionBlock, f.eval(arn, get("/secret/a", "")).Action)
	assert.Equal(t, wafhook.ActionBlock, f.eval(arn, get("/a.bak", "")).Action)
	assert.Equal(t, wafhook.ActionAllow, f.eval(arn, get("/a", "")).Action)
}

func TestGeoMatch(t *testing.T) {
	t.Parallel()

	stmt := `{"GeoMatchStatement":{"CountryCodes":["DE"]}}`

	cases := []struct {
		name string
		geo  map[string]string
		want wafhook.Action
	}{
		{"no mapping means no country", nil, wafhook.ActionAllow},
		{"mapped country matches", map[string]string{"203.0.113.0/24": "de"}, wafhook.ActionBlock},
		{"mapped other country", map[string]string{"203.0.113.0/24": "US"}, wafhook.ActionAllow},
		{"longest prefix wins", map[string]string{"203.0.0.0/8": "US", "203.0.113.0/24": "DE"}, wafhook.ActionBlock},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newEvalFixture(t)
			require.NoError(t, f.b.SetGeoCIDRs(tc.geo))

			arn := f.acl(t, "acl", allowDefault, nil, ruleJSON("r", 0, stmt, blockRule))
			assert.Equal(t, tc.want, f.eval(arn, get("/", "")).Action)
		})
	}
}

func TestGeoMatchLabelsRequest(t *testing.T) {
	t.Parallel()

	f := newEvalFixture(t)
	require.NoError(t, f.b.SetGeoCIDRs(map[string]string{"203.0.113.0/24": "FR"}))

	geo := ruleJSON("geo", 0, `{"GeoMatchStatement":{"CountryCodes":["DE"]}}`, countRule)
	reader := ruleJSON(
		"reader",
		1,
		`{"LabelMatchStatement":{"Scope":"LABEL","Key":"awswaf:clientip:geo:country:FR"}}`,
		blockRule,
	)
	arn := f.acl(t, "acl", allowDefault, nil, geo, reader)

	assert.Equal(t, wafhook.ActionBlock, f.eval(arn, get("/", "")).Action)
}

func TestRuleGroupReference(t *testing.T) {
	t.Parallel()

	inner := ruleJSON("inner", 0, bm(`{"UriPath":{}}`, "EXACTLY", "/x"), blockRule) // metric name inner

	cases := []struct {
		name string
		ref  string
		over string
		want wafhook.Action
	}{
		{"inner block applies", `"ExcludedRules":[]`, ``, wafhook.ActionBlock},
		{"excluded rule counts", `"ExcludedRules":[{"Name":"inner"}]`, ``, wafhook.ActionAllow},
		{
			"action override to allow",
			`"RuleActionOverrides":[{"Name":"inner","ActionToUse":{"Allow":{}}}]`,
			``,
			wafhook.ActionAllow,
		},
		{"override action count", `"ExcludedRules":[]`, `,"OverrideAction":{"Count":{}}`, wafhook.ActionAllow},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newEvalFixture(t)
			rg, err := f.b.CreateRuleGroup(context.Background(), "rg", ScopeRegional, "", "{}", 10,
				parseRules(t, inner), nil, nil, nil)
			require.NoError(t, err)

			rule := fmt.Sprintf(`{"Name":"grp","Priority":0,"Statement":{"RuleGroupReferenceStatement":{"ARN":%q,%s}},`+
				`"VisibilityConfig":%s%s}`, rg.ARN, tc.ref, fmt.Sprintf(evalVis, "grp"), tc.over)
			arn := f.acl(t, "acl", allowDefault, nil, rule)

			assert.Equal(t, tc.want, f.eval(arn, get("/x", "")).Action)
		})
	}
}

func TestManagedRuleGroupNeverMatches(t *testing.T) {
	t.Parallel()

	f := newEvalFixture(t)
	rule := `{"Name":"m","Priority":0,"OverrideAction":{"None":{}},"Statement":{"ManagedRuleGroupStatement":` +
		`{"VendorName":"AWS","Name":"AWSManagedRulesCommonRuleSet"}},` +
		`"VisibilityConfig":` + fmt.Sprintf(evalVis, "m") + `}`
	arn := f.acl(t, "acl", allowDefault, nil, rule)

	assert.Equal(t, wafhook.ActionAllow, f.eval(arn, get("/<script>", "")).Action)
}

func TestRateBased(t *testing.T) {
	t.Parallel()

	rate := func(extra string) string {
		return ruleJSON("rate", 0, `{"RateBasedStatement":{"Limit":100,"EvaluationWindowSec":60,`+extra+`}}`, blockRule)
	}

	t.Run("blocks over limit then recovers after window", func(t *testing.T) {
		t.Parallel()

		f := newEvalFixture(t)
		arn := f.acl(t, "acl", allowDefault, nil, rate(`"AggregateKeyType":"IP"`))

		for i := range 100 {
			require.Equal(t, wafhook.ActionAllow, f.eval(arn, get("/", "")).Action, "request %d", i)
		}

		assert.Equal(t, wafhook.ActionBlock, f.eval(arn, get("/", "")).Action)

		other := get("/", "")
		other.ClientIP = netip.MustParseAddr("198.51.100.1")
		assert.Equal(t, wafhook.ActionAllow, f.eval(arn, other).Action)

		f.clock = f.clock.Add(61 * time.Second)
		assert.Equal(t, wafhook.ActionAllow, f.eval(arn, get("/", "")).Action)
	})

	t.Run("scope down only counts matching requests", func(t *testing.T) {
		t.Parallel()

		f := newEvalFixture(t)
		scope := `"ScopeDownStatement":` + bm(`{"UriPath":{}}`, "STARTS_WITH", "/login") + `,`
		arn := f.acl(t, "acl", allowDefault, nil, rate(scope+`"AggregateKeyType":"IP"`))

		for range 150 {
			assert.Equal(t, wafhook.ActionAllow, f.eval(arn, get("/other", "")).Action)
		}

		for range 100 {
			f.eval(arn, get("/login", ""))
		}

		assert.Equal(t, wafhook.ActionBlock, f.eval(arn, get("/login", "")).Action)
	})

	t.Run("custom keys count per header value", func(t *testing.T) {
		t.Parallel()

		f := newEvalFixture(t)
		keys := `"AggregateKeyType":"CUSTOM_KEYS","CustomKeys":[{"Header":{"Name":"x-tenant",` +
			`"TextTransformations":[{"Priority":0,"Type":"LOWERCASE"}]}}]`
		arn := f.acl(t, "acl", allowDefault, nil, rate(keys))

		for range 101 {
			f.eval(arn, withHeader(get("/", ""), "X-Tenant", "A"))
		}

		assert.Equal(t, wafhook.ActionBlock, f.eval(arn, withHeader(get("/", ""), "X-Tenant", "a")).Action)
		assert.Equal(t, wafhook.ActionAllow, f.eval(arn, withHeader(get("/", ""), "X-Tenant", "b")).Action)
		assert.Equal(t, wafhook.ActionAllow, f.eval(arn, get("/", "")).Action, "missing key component is not counted")
	})

	t.Run("managed keys list limited ips", func(t *testing.T) {
		t.Parallel()

		f := newEvalFixture(t)
		arn := f.acl(t, "acl", allowDefault, nil, rate(`"AggregateKeyType":"IP"`))

		for range 101 {
			f.eval(arn, get("/", ""))
		}

		v4, v6 := f.b.RateBasedManagedKeys(context.Background(), arn, "rate", "")
		assert.Equal(t, []string{"203.0.113.9/32"}, v4)
		assert.Empty(t, v6)

		f.clock = f.clock.Add(2 * time.Minute)
		v4, _ = f.b.RateBasedManagedKeys(context.Background(), arn, "rate", "")
		assert.Empty(t, v4)
	})
}

func TestTextTransformations(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		fn   transformFn
		in   string
		want string
	}{
		{"compress white space", compressWhiteSpace, "a \t\n b", "a b"},
		{"html entity decode", htmlEntityDecode, "&lt;b&gt;&#65;&#x42;", "<b>AB"},
		{"cmd line", cmdLine, `C:\Foo ; Bar,"x"`, "c:foo bar x"},
		{"url decode", urlDecode, "a%20b+c%zz", "a b c%zz"},
		{"url decode uni", urlDecodeUni, "%u0041%42", "AB"},
		{"base64 decode", base64Decode, "aGVsbG8=", "hello"},
		{"hex decode", hexDecode, "68656c6c6f", "hello"},
		{"replace comments", replaceComments, "a/*x*/b/*y", "a b "},
		{"escape seq decode", escapeSeqDecode, `a\x41\n\101`, "aA\nA"},
		{"sql hex decode", sqlHexDecode, "0x414243", "ABC"},
		{"css decode", cssDecode, `\41 b`, "Ab"},
		{"js decode", jsDecode, `\u0041\x42`, "AB"},
		{"normalize path", normalizePath, "/a//b/./c/../d", "/a/b/d"},
		{"normalize path win", transformFor("NORMALIZE_PATH_WIN"), `\a\..\b`, "/b"},
		{"remove nulls", transformFor("REMOVE_NULLS"), "a\x00b", "ab"},
		{"replace nulls", transformFor("REPLACE_NULLS"), "a\x00b", "a b"},
		{"base64 decode ext", base64DecodeExt, "aGV!sbG8", "hello"},
		{"utf8 to unicode", utf8ToUnicode, "a\u00e9", "a%u00E9"},
		{"md5", md5Digest, "a", "\x0c\xc1\x75\xb9\xc0\xf1\xb6\xa8\x31\xc3\x99\xe2\x69\x77\x26\x61"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			require.NotNil(t, tc.fn)
			assert.Equal(t, tc.want, tc.fn(tc.in))
		})
	}
}

func TestTransformOrderByPriority(t *testing.T) {
	t.Parallel()

	f := newEvalFixture(t)
	stmt := `{"ByteMatchStatement":{"FieldToMatch":{"UriPath":{}},"PositionalConstraint":"EXACTLY","SearchString":"` +
		b64(
			"/admin",
		) + `","TextTransformations":[{"Priority":2,"Type":"LOWERCASE"},{"Priority":1,"Type":"URL_DECODE"}]}}`
	arn := f.acl(t, "acl", allowDefault, nil, ruleJSON("r", 0, stmt, blockRule))

	assert.Equal(t, wafhook.ActionBlock, f.eval(arn, get("/%41DMIN", "")).Action)
}

func TestUnknownACLAllows(t *testing.T) {
	t.Parallel()

	f := newEvalFixture(t)
	assert.Equal(t, wafhook.ActionAllow, f.eval("arn:aws:wafv2:us-east-1:1:regional/webacl/x/y", get("/", "")).Action)
}

func TestWebACLForResource(t *testing.T) {
	t.Parallel()

	f := newEvalFixture(t)
	arn := f.acl(t, "acl", blockDefault, nil)
	resource := "arn:aws:apigateway:us-east-1::/restapis/abc/stages/prod"

	assert.Empty(t, f.b.WebACLFor(context.Background(), resource))

	require.NoError(t, f.b.AssociateWebACL(context.Background(), arn, resource))
	assert.Equal(t, arn, f.b.WebACLFor(context.Background(), resource))

	require.NoError(t, f.b.DisassociateWebACL(context.Background(), resource))
	assert.Empty(t, f.b.WebACLFor(context.Background(), resource))
}

func TestSampledRequests(t *testing.T) {
	t.Parallel()

	f := newEvalFixture(t)
	block := ruleJSON("blocker", 0, bm(`{"UriPath":{}}`, "EXACTLY", "/bad"), blockRule)
	count := ruleJSON("counter", 1, bm(`{"UriPath":{}}`, "STARTS_WITH", "/"), countRule)
	arn := f.acl(t, "acl", allowDefault, nil, block, count)

	f.eval(arn, withHeader(get("/bad", ""), "User-Agent", "curl"))
	f.eval(arn, get("/good", ""))

	from, to := f.clock.Add(-time.Minute), f.clock.Add(time.Minute)

	blocked, pop := f.b.SampledRequests(context.Background(), arn, "blocker", from, to, 10)
	require.Len(t, blocked, 1)
	assert.EqualValues(t, 1, pop)
	assert.Equal(t, "BLOCK", blocked[0].Action)
	assert.Equal(t, "/bad", blocked[0].URI)
	assert.Equal(t, "203.0.113.9", blocked[0].ClientIP)
	assert.Contains(t, blocked[0].Headers, SampleHeader{Name: "User-Agent", Value: "curl"})
	assert.EqualValues(t, defaultBlockStatus, blocked[0].ResponseCode)

	counted, _ := f.b.SampledRequests(context.Background(), arn, "counter", from, to, 10)
	require.Len(t, counted, 1)
	assert.Equal(t, "COUNT", counted[0].Action)

	def, _ := f.b.SampledRequests(context.Background(), arn, defaultMetricDefault, from, to, 10)
	require.Len(t, def, 1)
	assert.Equal(t, "ALLOW", def[0].Action)

	late, _ := f.b.SampledRequests(context.Background(), arn, "blocker", to.Add(time.Hour), to.Add(2*time.Hour), 10)
	assert.Empty(t, late)
}

func TestSampleBounds(t *testing.T) {
	t.Parallel()

	f := newEvalFixture(t)
	arn := f.acl(t, "acl", allowDefault, nil, ruleJSON("r", 0, bm(`{"UriPath":{}}`, "STARTS_WITH", "/"), countRule))

	for range maxSamplesPerBucket + 50 {
		f.eval(arn, get("/", ""))
	}

	from, to := f.clock.Add(-time.Minute), f.clock.Add(time.Minute)
	got, pop := f.b.SampledRequests(context.Background(), arn, "r", from, to, 500)

	assert.Len(t, got, maxSamplesPerBucket)
	assert.EqualValues(t, maxSamplesPerBucket+50, pop)

	f.clock = f.clock.Add(sampleRetention + time.Hour)
	f.eval(arn, get("/", ""))

	got, _ = f.b.SampledRequests(
		context.Background(),
		arn,
		"r",
		f.clock.Add(-4*time.Hour),
		f.clock.Add(time.Minute),
		500,
	)
	assert.Len(t, got, 1, "samples older than the retention window are dropped")
}

func TestSamplesPersistRoundTrip(t *testing.T) {
	t.Parallel()

	f := newEvalFixture(t)
	arn := f.acl(t, "acl", blockDefault, nil)
	f.eval(arn, get("/p", ""))

	snap := f.b.Snapshot(context.Background())
	require.NotEmpty(t, snap)

	g := newEvalFixture(t)
	g.clock = f.clock
	require.NoError(t, g.b.Restore(context.Background(), snap))

	got, pop := g.b.SampledRequests(
		context.Background(),
		arn,
		defaultMetricDefault,
		f.clock.Add(-time.Minute),
		f.clock.Add(time.Minute),
		5,
	)
	require.Len(t, got, 1)
	assert.EqualValues(t, 1, pop)
	assert.Equal(t, "/p", got[0].URI)
	assert.Equal(t, wafhook.ActionBlock, g.eval(arn, get("/p", "")).Action, "restored ACL still evaluates")
}

func TestVisibilityDisablesSampling(t *testing.T) {
	t.Parallel()

	f := newEvalFixture(t)
	rule := `{"Name":"r","Priority":0,"Statement":` + bm(`{"UriPath":{}}`, "EXACTLY", "/x") +
		`,"Action":{"Block":{}},"VisibilityConfig":{"SampledRequestsEnabled":false,` +
		`"CloudWatchMetricsEnabled":false,"MetricName":"r"}}`
	arn := f.acl(t, "acl", allowDefault, nil, rule)

	f.eval(arn, get("/x", ""))

	got, _ := f.b.SampledRequests(
		context.Background(),
		arn,
		"r",
		f.clock.Add(-time.Minute),
		f.clock.Add(time.Minute),
		5,
	)
	assert.Empty(t, got)
}
