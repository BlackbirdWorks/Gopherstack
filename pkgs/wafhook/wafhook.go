// Package wafhook is the shared contract between data planes that serve real
// traffic and the WAFv2 request evaluator.
package wafhook

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/netip"
	"sort"
	"strconv"
)

// MaxCapturedBody is the most body bytes a data plane hands to the evaluator:
// the largest WAF body inspection limit (64 KB) plus one byte to expose truncation.
const MaxCapturedBody = 64*1024 + 1

// ResourceType names the kind of protected resource, which fixes body inspection limits.
type ResourceType string

const (
	// ResourceALB is an Application Load Balancer.
	ResourceALB ResourceType = "APPLICATION_LOAD_BALANCER"
	// ResourceAPIGateway is an API Gateway REST API stage.
	ResourceAPIGateway ResourceType = "API_GATEWAY"
	// ResourceCloudFront is a CloudFront distribution.
	ResourceCloudFront ResourceType = "CLOUDFRONT"
)

// Action is the terminal outcome of a web ACL evaluation.
type Action string

const (
	// ActionAllow lets the request through.
	ActionAllow Action = "ALLOW"
	// ActionBlock rejects the request.
	ActionBlock Action = "BLOCK"
	// ActionCaptcha answers the request with a CAPTCHA interstitial.
	ActionCaptcha Action = "CAPTCHA"
	// ActionChallenge answers the request with a silent challenge interstitial.
	ActionChallenge Action = "CHALLENGE"
)

// Header is one HTTP header name/value pair.
type Header struct {
	Name  string
	Value string
}

// Request is the inspectable view of one inbound request.
type Request struct {
	ClientIP      netip.Addr
	Method        string
	Path          string
	RawQuery      string
	Host          string
	Proto         string
	ResourceType  ResourceType
	Headers       []Header
	Body          []byte
	BodyTruncated bool
}

// Decision is the evaluation outcome the data plane must enforce.
type Decision struct {
	ContentType    string
	Action         Action
	Headers        []Header
	InsertHeaders  []Header
	Body           []byte
	Status         int
	CustomResponse bool
}

// Evaluator resolves and evaluates a web ACL for a request.
type Evaluator interface {
	// WebACLFor returns the ARN of the web ACL associated with resourceARN, or "".
	WebACLFor(ctx context.Context, resourceARN string) string
	// Evaluate runs req through the web ACL identified by webACLARN.
	Evaluate(ctx context.Context, webACLARN string, req *Request) Decision
}

// Target identifies what a data plane is protecting.
type Target struct {
	ClientIP     netip.Addr
	BlockPage    func(w http.ResponseWriter, status int)
	ResourceARN  string
	WebACLARN    string
	ResourceType ResourceType
}

// Enforce evaluates r and reports true when it wrote a terminal response.
// Allowed requests are left untouched apart from any inserted request headers.
func Enforce(ctx context.Context, w http.ResponseWriter, r *http.Request, ev Evaluator, t Target) bool {
	if ev == nil {
		return false
	}

	aclARN := t.WebACLARN
	if aclARN == "" {
		aclARN = ev.WebACLFor(ctx, t.ResourceARN)
	}

	if aclARN == "" {
		return false
	}

	d := ev.Evaluate(ctx, aclARN, FromHTTP(r, t))
	if d.Action == ActionAllow || d.Action == "" {
		for _, h := range d.InsertHeaders {
			r.Header.Set(h.Name, h.Value)
		}

		return false
	}

	write(w, d, t.BlockPage)

	return true
}

// FromHTTP builds a Request from r, buffering up to MaxCapturedBody body bytes
// and restoring r.Body so downstream handlers still read the full body.
func FromHTTP(r *http.Request, t Target) *Request {
	req := &Request{
		Method:       r.Method,
		Path:         r.URL.EscapedPath(),
		RawQuery:     r.URL.RawQuery,
		Host:         r.Host,
		Proto:        r.Proto,
		ResourceType: t.ResourceType,
		ClientIP:     t.ClientIP,
	}

	if req.Path == "" {
		req.Path = "/"
	}

	if !req.ClientIP.IsValid() {
		req.ClientIP = remoteIP(r.RemoteAddr)
	}

	names := make([]string, 0, len(r.Header))
	for k := range r.Header {
		names = append(names, k)
	}

	sort.Strings(names)

	for _, k := range names {
		for _, v := range r.Header[k] {
			req.Headers = append(req.Headers, Header{Name: k, Value: v})
		}
	}

	if req.Host != "" {
		req.Headers = append(req.Headers, Header{Name: "Host", Value: req.Host})
	}

	if r.Body != nil && r.Body != http.NoBody {
		buf, _ := io.ReadAll(io.LimitReader(r.Body, MaxCapturedBody))
		req.BodyTruncated = len(buf) >= MaxCapturedBody
		r.Body = readCloser{Reader: io.MultiReader(bytes.NewReader(buf), r.Body), Closer: r.Body}
		req.Body = buf
	}

	return req
}

type readCloser struct {
	io.Reader
	io.Closer
}

func remoteIP(addr string) netip.Addr {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}

	a, _ := netip.ParseAddr(host)

	return a.Unmap()
}

func write(w http.ResponseWriter, d Decision, page func(http.ResponseWriter, int)) {
	for _, h := range d.Headers {
		w.Header().Add(h.Name, h.Value)
	}

	if d.CustomResponse {
		if d.ContentType != "" {
			w.Header().Set("Content-Type", d.ContentType)
		}

		w.Header().Set("Content-Length", strconv.Itoa(len(d.Body)))
		w.WriteHeader(d.Status)
		_, _ = w.Write(d.Body)

		return
	}

	if page != nil {
		page(w, d.Status)

		return
	}

	w.WriteHeader(d.Status)
}
