package athena_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/athena"
)

const restAuth = "AWS4-HMAC-SHA256 Credential=test/20260101/us-east-1/athena/aws4_request, " +
	"SignedHeaders=host, Signature=x"

type restStep struct {
	method     string
	path       string
	body       string
	errType    string
	contains   string
	wantStatus int
}

func doREST(t *testing.T, h *athena.Handler, s restStep) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(s.method, "http://localhost"+s.path, strings.NewReader(s.body))
	req.Header.Set("Authorization", restAuth)

	rec := httptest.NewRecorder()
	require.NoError(t, h.Handler()(echo.New().NewContext(req, rec)))

	return rec
}

func TestRESTWire(t *testing.T) {
	t.Parallel()

	arn := url.PathEscape("arn:aws:athena:us-east-1:000000000000:workgroup/wg1")

	tests := []struct {
		name  string
		steps []restStep
	}{
		{name: "create get delete", steps: []restStep{
			{method: "POST", path: "/workgroups", body: `{"Name":"wg1"}`, wantStatus: 200},
			{method: "GET", path: "/workgroups/wg1", wantStatus: 200, contains: `"wg1"`},
			{method: "DELETE", path: "/workgroups/wg1?RecursiveDeleteOption=true", wantStatus: 200},
			{method: "GET", path: "/workgroups/wg1", wantStatus: 400, errType: "InvalidRequestException"},
		}},
		{name: "not found codes", steps: []restStep{
			{method: "GET", path: "/workgroups/ghost", wantStatus: 400, errType: "InvalidRequestException"},
			{method: "GET", path: "/sessions/ghost", wantStatus: 400, errType: "ResourceNotFoundException"},
		}},
		{name: "typed query members", steps: []restStep{
			{method: "POST", path: "/workgroups", body: `{"Name":"wg1"}`, wantStatus: 200},
			{method: "GET", path: "/workgroups?MaxResults=1", wantStatus: 200, contains: "WorkGroups"},
			{method: "GET", path: "/workgroups?MaxResults=x", wantStatus: 400, errType: "InvalidRequestException"},
			{method: "DELETE", path: "/workgroups/wg1?RecursiveDeleteOption=maybe", wantStatus: 400,
				errType: "InvalidRequestException"},
		}},
		{name: "escaped arn label and list query", steps: []restStep{
			{
				method: "POST", path: "/workgroups", wantStatus: 200,
				body: `{"Name":"wg1","Tags":[{"Key":"k","Value":"v"}]}`,
			},
			{method: "GET", path: "/tags/" + arn, wantStatus: 200, contains: `"k"`},
			{method: "DELETE", path: "/tags/" + arn + "?TagKeys=k", wantStatus: 200},
			{method: "GET", path: "/tags/" + arn, wantStatus: 200},
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := newTestHandler(t)

			for _, s := range tt.steps {
				rec := doREST(t, h, s)
				require.Equal(t, s.wantStatus, rec.Code, "%s %s: %s", s.method, s.path, rec.Body.String())

				if s.errType != "" {
					assert.Equal(t, s.errType, rec.Header().Get("X-Amzn-Errortype"))
					assert.NotEmpty(t, a1Unmarshal(t, rec)["message"])
				}

				if s.contains != "" {
					assert.Contains(t, rec.Body.String(), s.contains)
				}
			}
		})
	}
}

func TestRESTRouteMatcher(t *testing.T) {
	t.Parallel()

	const (
		s3Auth = "AWS4-HMAC-SHA256 Credential=test/20260101/us-east-1/s3/aws4_request, SignedHeaders=host, Signature=x"
		sdkUA  = "aws-sdk-go-v2/1.41.0 api/athena#1.71.0"
	)

	tests := []struct {
		header map[string]string
		name   string
		method string
		path   string
		want   bool
	}{
		{name: "signed rest route", method: "GET", path: "/workgroups/wg1",
			header: map[string]string{"Authorization": restAuth}, want: true},
		{name: "sdk user agent", method: "GET", path: "/workgroups/wg1",
			header: map[string]string{"User-Agent": sdkUA}, want: true},
		{name: "legacy target", method: "POST", path: "/",
			header: map[string]string{"X-Amz-Target": "AmazonAthena.ListWorkGroups"}, want: true},
		{name: "unsigned rest route", method: "GET", path: "/workgroups/wg1", want: false},
		{name: "other service scope", method: "GET", path: "/tags/arn",
			header: map[string]string{"Authorization": s3Auth}, want: false},
		{name: "unknown path", method: "GET", path: "/nothing/here",
			header: map[string]string{"Authorization": restAuth}, want: false},
	}

	h := newTestHandler(t)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest(tt.method, "http://localhost"+tt.path, nil)
			for k, v := range tt.header {
				req.Header.Set(k, v)
			}

			c := echo.New().NewContext(req, httptest.NewRecorder())
			assert.Equal(t, tt.want, h.RouteMatcher()(c))
		})
	}
}

func TestRESTOperationAndResource(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodGet, "http://localhost/workgroups/wg9", nil)
	c := echo.New().NewContext(req, httptest.NewRecorder())

	h := newTestHandler(t)
	assert.Equal(t, "GetWorkGroup", h.ExtractOperation(c))
	assert.Equal(t, "wg9", h.ExtractResource(c))
}
