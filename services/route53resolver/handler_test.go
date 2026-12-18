package route53resolver_test

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	"github.com/blackbirdworks/gopherstack/services/route53resolver"
)

func newTestHandler(t *testing.T) *route53resolver.Handler {
	t.Helper()

	return route53resolver.NewHandler(
		route53resolver.NewInMemoryBackend("000000000000", "us-east-1"),
	)
}

func doRequest(
	t *testing.T,
	h *route53resolver.Handler,
	action string,
	body any,
) *httptest.ResponseRecorder {
	t.Helper()

	var bodyBytes []byte
	if body != nil {
		var err error
		bodyBytes, err = json.Marshal(body, jsonx.V1())
		require.NoError(t, err)
	} else {
		bodyBytes = []byte("{}")
	}

	e := echo.New()
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/x-amz-json-1.1")
	req.Header.Set("X-Amz-Target", "Route53Resolver."+action)

	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	err := h.Handler()(c)
	require.NoError(t, err)

	return rec
}

// doInvalidJSONRequest sends a request with invalid JSON body to test parse errors.
func doInvalidJSONRequest(
	t *testing.T,
	h *route53resolver.Handler,
	action string,
) *httptest.ResponseRecorder {
	t.Helper()

	e := echo.New()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("not-json"))
	req.Header.Set("Content-Type", "application/x-amz-json-1.1")
	req.Header.Set("X-Amz-Target", "Route53Resolver."+action)

	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	err := h.Handler()(c)
	require.NoError(t, err)

	return rec
}

func TestHandlerName(t *testing.T) {
	t.Parallel()

	h := newTestHandler(t)
	assert.Equal(t, "Route53Resolver", h.Name())
}

func TestHandlerGetSupportedOperations(t *testing.T) {
	t.Parallel()

	h := newTestHandler(t)
	ops := h.GetSupportedOperations()

	tests := []struct {
		name   string
		wantOp string
	}{
		{name: "CreateResolverEndpoint", wantOp: "CreateResolverEndpoint"},
		{name: "DeleteResolverEndpoint", wantOp: "DeleteResolverEndpoint"},
		{name: "ListResolverEndpoints", wantOp: "ListResolverEndpoints"},
		{name: "GetResolverEndpoint", wantOp: "GetResolverEndpoint"},
		{name: "CreateResolverRule", wantOp: "CreateResolverRule"},
		{name: "DeleteResolverRule", wantOp: "DeleteResolverRule"},
		{name: "ListResolverRules", wantOp: "ListResolverRules"},
		{name: "GetResolverRule", wantOp: "GetResolverRule"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Contains(t, ops, tt.wantOp)
		})
	}
}

func TestHandlerMatchPriority(t *testing.T) {
	t.Parallel()

	h := newTestHandler(t)
	assert.Equal(t, 100, h.MatchPriority())
}

func TestHandlerRouteMatcher(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		target    string
		wantMatch bool
	}{
		{
			name:      "Match",
			target:    "Route53Resolver.CreateResolverEndpoint",
			wantMatch: true,
		},
		{
			name:      "NoMatch",
			target:    "Firehose_20150804.CreateDeliveryStream",
			wantMatch: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := newTestHandler(t)
			matcher := h.RouteMatcher()

			e := echo.New()
			req := httptest.NewRequest(http.MethodPost, "/", nil)
			req.Header.Set("X-Amz-Target", tt.target)
			c := e.NewContext(req, httptest.NewRecorder())

			assert.Equal(t, tt.wantMatch, matcher(c))
		})
	}
}

func TestHandlerExtractOperation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		target string
		wantOp string
	}{
		{
			name:   "WithTarget",
			target: "Route53Resolver.CreateResolverEndpoint",
			wantOp: "CreateResolverEndpoint",
		},
		{
			name:   "NoTarget",
			target: "",
			wantOp: "Unknown",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := newTestHandler(t)
			e := echo.New()
			req := httptest.NewRequest(http.MethodPost, "/", nil)
			if tt.target != "" {
				req.Header.Set("X-Amz-Target", tt.target)
			}
			c := e.NewContext(req, httptest.NewRecorder())

			assert.Equal(t, tt.wantOp, h.ExtractOperation(c))
		})
	}
}

func TestHandlerExtractResource(t *testing.T) {
	t.Parallel()

	h := newTestHandler(t)
	e := echo.New()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"Name":"my-endpoint"}`))
	c := e.NewContext(req, httptest.NewRecorder())

	assert.Equal(t, "my-endpoint", h.ExtractResource(c))
}

func TestHandlerRequestErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		body     any
		name     string
		action   string
		wantCode int
	}{
		{
			name:     "GetResolverEndpoint_NotFound",
			action:   "GetResolverEndpoint",
			body:     map[string]any{"ResolverEndpointId": "nonexistent"},
			wantCode: http.StatusNotFound,
		},
		{
			name:     "DeleteResolverEndpoint_NotFound",
			action:   "DeleteResolverEndpoint",
			body:     map[string]any{"ResolverEndpointId": "nonexistent"},
			wantCode: http.StatusNotFound,
		},
		{
			name:     "DeleteResolverRule_NotFound",
			action:   "DeleteResolverRule",
			body:     map[string]any{"ResolverRuleId": "nonexistent"},
			wantCode: http.StatusNotFound,
		},
		{
			name:     "GetResolverRule_NotFound",
			action:   "GetResolverRule",
			body:     map[string]any{"ResolverRuleId": "nonexistent"},
			wantCode: http.StatusNotFound,
		},
		{
			name:     "UnknownAction",
			action:   "UnknownAction",
			body:     nil,
			wantCode: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := newTestHandler(t)
			rec := doRequest(t, h, tt.action, tt.body)
			assert.Equal(t, tt.wantCode, rec.Code)
		})
	}
}

func TestHandlerInvalidJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		action   string
		wantCode int
	}{
		{
			name:     "CreateResolverEndpoint",
			action:   "CreateResolverEndpoint",
			wantCode: http.StatusBadRequest,
		},
		{
			name:     "DeleteResolverEndpoint",
			action:   "DeleteResolverEndpoint",
			wantCode: http.StatusBadRequest,
		},
		{
			name:     "GetResolverEndpoint",
			action:   "GetResolverEndpoint",
			wantCode: http.StatusBadRequest,
		},
		{name: "CreateResolverRule", action: "CreateResolverRule", wantCode: http.StatusBadRequest},
		{name: "GetResolverRule", action: "GetResolverRule", wantCode: http.StatusBadRequest},
		{name: "DeleteResolverRule", action: "DeleteResolverRule", wantCode: http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := newTestHandler(t)
			rec := doInvalidJSONRequest(t, h, tt.action)
			assert.Equal(t, tt.wantCode, rec.Code)
		})
	}
}

func TestHandlerReset(t *testing.T) {
	t.Parallel()

	h := newTestHandler(t)
	doRequest(t, h, "CreateResolverEndpoint", map[string]any{
		"Name":      "ep-to-reset",
		"Direction": "INBOUND",
	})

	h.Reset()

	rec := doRequest(t, h, "ListResolverEndpoints", nil)
	require.Equal(t, http.StatusOK, rec.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp, jsonx.V1()))
	endpoints, ok := resp["ResolverEndpoints"].([]any)
	require.True(t, ok)
	assert.Empty(t, endpoints)
}

func TestHandlerOpsLen(t *testing.T) {
	t.Parallel()

	h := newTestHandler(t)
	assert.Equal(t, 73, route53resolver.HandlerOpsLen(h))
}

func decodeJSON(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()

	var m map[string]any
	require.NoError(t, json.UnmarshalDecode(jsontext.NewDecoder(rec.Body), &m, jsonx.V1()))

	return m
}
