package sdkwire

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/middleware"
	"github.com/aws/smithy-go/traits"
	smithyhttp "github.com/aws/smithy-go/transport/http"
	"github.com/google/uuid"
)

const (
	splitOnce       = 2
	headerAccountID = "X-Amz-Account-Id"
	userAgent       = "aws-sdk-go-v2/gopherstack-sfn "
)

var (
	// ErrUnknownOp is returned for an operation the service does not define.
	ErrUnknownOp = errors.New("unknown AWS SDK action")
	// ErrEventStream is returned for operations that stream events.
	ErrEventStream = errors.New("event stream operations are not supported")
)

// Target is where and as whom a call is made.
type Target struct {
	Handler     http.Handler
	Credentials aws.CredentialsProvider
	Endpoint    string
	Region      string
	// Account is sent as X-Amz-Account-Id; empty for the default account.
	Account string
}

// Call invokes operation op (e.g. "SendMessage") with Step Functions style
// params and returns the response as a JSON-shaped value. Service errors come
// back as *awshttp.ResponseError wrapping a smithy.APIError.
func (s *Service) Call(ctx context.Context, tgt Target, op string, params any) (any, error) {
	o, ok := s.Ops[op]
	if !ok {
		return nil, fmt.Errorf("%w %q", ErrUnknownOp, op)
	}

	if o.Schema.IsInputEventStream() || o.Schema.IsOutputEventStream() {
		return nil, fmt.Errorf("%w: %s", ErrEventStream, op)
	}

	req, err := s.buildRequest(ctx, tgt, op, o, sanitize(o, withToken(o, params)))
	if err != nil {
		return nil, err
	}

	rec := httptest.NewRecorder()
	tgt.Handler.ServeHTTP(rec, req)

	res := rec.Result()
	res.Request = req

	if res.StatusCode/100 == 2 && (voidOutput(o) || rec.Body.Len() == 0 && !headerBound(o)) {
		return map[string]any{}, nil
	}

	resp := &smithyhttp.Response{Response: res}
	out := &output{schema: o.Schema.Output}

	if derr := s.Protocol.DeserializeResponse(ctx, o.Schema, &smithy.TypeRegistry{}, resp, out); derr != nil {
		derr = unknownRestXMLError(s, res, derr)

		return nil, &awshttp.ResponseError{
			ResponseError: &smithyhttp.ResponseError{Response: resp, Err: derr},
			RequestID:     requestID(res.Header),
		}
	}

	if out.value == nil {
		return map[string]any{}, nil
	}

	return out.value, nil
}

func (s *Service) buildRequest(ctx context.Context, tgt Target, op string, o *Op, params any) (*http.Request, error) {
	base, err := url.Parse(tgt.Endpoint)
	if err != nil {
		return nil, fmt.Errorf("endpoint: %w", err)
	}

	sreq, _ := smithyhttp.NewStackRequest().(*smithyhttp.Request)
	sreq.URL = base

	in := &input{value: withoutSkipped(o, params), schema: o.Schema.Input}
	if o.Schema.Input != nil && params == nil {
		in.value = map[string]any{}
	}

	if serr := s.Protocol.SerializeRequest(middleware.WithOperationName(ctx, op), o.Schema, in, sreq); serr != nil {
		return nil, fmt.Errorf("serialize request: %w", serr)
	}

	if in.err != nil {
		return nil, in.err
	}

	req := sreq.Build(ctx)
	if req.Body == nil {
		req.Body = http.NoBody
	}

	req.Header.Set("User-Agent", userAgent+s.UserAgentAPI)

	for k, v := range s.Headers {
		req.Header.Set(k, v)
	}

	if tgt.Account != "" {
		req.Header.Set(headerAccountID, tgt.Account)
	}

	return req, s.sign(ctx, tgt, req)
}

func (s *Service) sign(ctx context.Context, tgt Target, req *http.Request) error {
	creds, err := tgt.Credentials.Retrieve(ctx)
	if err != nil {
		return fmt.Errorf("retrieve credentials: %w", err)
	}

	body := []byte{}

	if req.Body != nil {
		if body, err = io.ReadAll(req.Body); err != nil {
			return fmt.Errorf("read request body: %w", err)
		}

		req.Body = io.NopCloser(bytes.NewReader(body))
	}

	req.ContentLength = int64(len(body))

	sum := sha256.Sum256(body)

	signingName := s.SigningName
	if signingName == "" {
		signingName = strings.TrimPrefix(strings.SplitN(s.UserAgentAPI, "#", splitOnce)[0], "api/")
	}

	return v4.NewSigner().SignHTTP(ctx, creds, req, hex.EncodeToString(sum[:]), signingName, tgt.Region, time.Now())
}

func requestID(h http.Header) string {
	for _, name := range []string{"X-Amzn-Requestid", "X-Amz-Requestid"} {
		if v := h.Get(name); v != "" {
			return v
		}
	}

	return ""
}

// withToken copies params with the operation's idempotency token filled in.
func withToken(o *Op, params any) any {
	if o.Token == "" {
		return params
	}

	m, ok := params.(map[string]any)
	if !ok && params != nil {
		return params
	}

	if v, found := lookupKey(m, o.Token); found && v != nil {
		return params
	}

	out := maps.Clone(m)
	if out == nil {
		out = map[string]any{}
	}

	out[o.Token] = uuid.NewString()

	return out
}

// voidOutput reports an operation without output members, whose success body the SDK discards.
func voidOutput(o *Op) bool {
	return o.Schema.Output == nil || len(o.Schema.Output.Members()) == 0
}

// headerBound reports an output with members read from response headers or the status code,
// which an empty body still carries.
func headerBound(o *Op) bool {
	if o.Schema.Output == nil {
		return false
	}

	for _, m := range o.Schema.Output.Members() {
		if _, ok := smithy.SchemaTrait[*traits.HTTPHeader](m); ok {
			return true
		}

		if _, ok := smithy.SchemaTrait[*traits.HTTPPrefixHeaders](m); ok {
			return true
		}

		if _, ok := smithy.SchemaTrait[*traits.HTTPResponseCode](m); ok {
			return true
		}
	}

	return false
}

// withoutSkipped drops the input members the SDK's serializer never writes.
func withoutSkipped(o *Op, params any) any {
	m, ok := params.(map[string]any)
	if !ok || len(o.Skip) == 0 {
		return params
	}

	out := maps.Clone(m)
	for _, name := range o.Skip {
		delete(out, name)
	}

	return out
}

// sanitize cuts the operation's ID members to their last "/" segment, as the
// Route53 client does so one call's output (/hostedzone/Z1) can feed the next.
func sanitize(o *Op, params any) any {
	m, ok := params.(map[string]any)
	if !ok || len(o.Sanitize) == 0 {
		return params
	}

	out := maps.Clone(m)

	for _, name := range o.Sanitize {
		for k, v := range out {
			if str, isStr := v.(string); isStr && strings.EqualFold(k, name) {
				out[k] = str[strings.LastIndex(str, "/")+1:]
			}
		}
	}

	return out
}

// unknownRestXMLError maps a restXml error body without an <Error> element to
// the UnknownError the SDK reports for it.
func unknownRestXMLError(s *Service, res *http.Response, err error) error {
	if res.StatusCode/100 == 2 || !errors.Is(err, io.EOF) || s.Protocol.ID().Name != "restXml" {
		return err
	}

	return &smithy.GenericAPIError{Code: "UnknownError", Message: "UnknownError"}
}
