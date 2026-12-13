package networkfirewall_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWireProtocols(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		path        string
		target      string
		contentType string
		wantType    string
		match       bool
	}{
		{
			name: "json target", path: "/", target: "NetworkFirewall_20201112.ListFirewalls",
			contentType: "application/x-amz-json-1.0", wantType: "application/x-amz-json-1.0", match: true,
		},
		{
			name: "rpcv2 cbor", path: "/service/NetworkFirewall_20201112/operation/ListFirewalls",
			contentType: "application/cbor", wantType: "application/cbor", match: true,
		},
		{name: "other service", path: "/service/OtherService/operation/ListFirewalls", match: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)

			body := "{}"
			if tt.contentType == "application/cbor" {
				body = "\xa0"
			}

			req := httptest.NewRequest(http.MethodPost, "http://localhost"+tt.path, strings.NewReader(body))
			if tt.target != "" {
				req.Header.Set("X-Amz-Target", tt.target)
			}

			c := echo.New().NewContext(req, httptest.NewRecorder())
			require.Equal(t, tt.match, f.handler.RouteMatcher()(c))

			if !tt.match {
				return
			}

			assert.Equal(t, "ListFirewalls", f.handler.ExtractOperation(c))

			rec := httptest.NewRecorder()
			require.NoError(t, f.handler.Handler()(echo.New().NewContext(req, rec)))
			assert.Equal(t, http.StatusOK, rec.Code)
			assert.Equal(t, tt.wantType, rec.Header().Get("Content-Type"))
		})
	}
}
