package service_test

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/datasync/schemas"
	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/encoding/cbor"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/httputils"
	"github.com/blackbirdworks/gopherstack/pkgs/service"
)

func TestRPCv2CBORBridge(t *testing.T) {
	t.Parallel()

	bridge := service.RPCv2CBORBridge{
		Name: "Svc_1",
		Outputs: func() map[string]*smithy.Schema {
			return map[string]*smithy.Schema{
				"Echo": schemas.DescribeLocationObjectStorageResponse,
				"Fail": nil,
			}
		},
	}

	tests := []struct {
		name       string
		path       string
		wantTarget string
		wantStatus int
	}{
		{"ok", "/service/Svc_1/operation/Echo", "Svc_1.Echo", http.StatusOK},
		{"error", "/service/Svc_1/operation/Fail", "Svc_1.Fail", http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var gotTarget string

			var gotBody []byte

			h := bridge.Wrap(func(c *echo.Context) error {
				gotTarget = c.Request().Header.Get("X-Amz-Target")
				gotBody = make([]byte, c.Request().ContentLength)
				_, _ = c.Request().Body.Read(gotBody)
				c.Response().Header().Set("Content-Type", "application/x-amz-json-1.0")

				if tt.wantStatus != http.StatusOK {
					return c.JSONBlob(tt.wantStatus, []byte(`{"__type":"Boom","message":"bad"}`))
				}

				return c.JSONBlob(
					http.StatusOK,
					[]byte(`{"ServerCertificate":"aGk=","CreationTime":1.5,"ServerPort":3}`),
				)
			})

			in := cbor.Encode(cbor.Map{"ServerCertificate": cbor.Slice("hi"), "ServerPort": cbor.Uint(7)})
			req := httptest.NewRequest(http.MethodPost, tt.path, bytes.NewReader(in))
			rec := httptest.NewRecorder()

			require.True(t, bridge.Matches(req))
			require.NoError(t, h(echo.New().NewContext(req, rec)))

			assert.Equal(t, tt.wantTarget, gotTarget)
			assert.JSONEq(t, `{"ServerCertificate":"aGk=","ServerPort":7}`, string(gotBody))
			assert.Equal(t, tt.wantStatus, rec.Code)
			assert.Equal(t, "rpc-v2-cbor", rec.Header().Get("Smithy-Protocol"))

			out, err := cbor.Decode(rec.Body.Bytes())
			require.NoError(t, err)

			m, ok := out.(cbor.Map)
			require.True(t, ok)

			if tt.wantStatus != http.StatusOK {
				assert.Equal(t, cbor.String("Boom"), m["__type"])
				assert.Equal(t, cbor.String("bad"), m["message"])
				assert.Equal(t, cbor.String("bad"), m["Message"])

				return
			}

			assert.Equal(t, cbor.Slice("hi"), m["ServerCertificate"])
			assert.Equal(t, cbor.Uint(3), m["ServerPort"])
			assert.IsType(t, &cbor.Tag{}, m["CreationTime"])
		})
	}
}

type failingBody struct{}

func (failingBody) Read([]byte) (int, error) { return 0, errBodyTooLarge }

func (failingBody) Close() error { return nil }

var errBodyTooLarge = errors.New("body too large")

func TestRPCv2CBORBridgeUnreadableBodyReachesService(t *testing.T) {
	t.Parallel()

	bridge := service.RPCv2CBORBridge{Name: "Svc_1"}

	h := bridge.Wrap(func(c *echo.Context) error {
		_, err := httputils.ReadBody(c.Request())
		require.Error(t, err)

		return c.JSONBlob(
			http.StatusInternalServerError,
			[]byte(`{"__type":"InternalErrorException","message":"too big"}`),
		)
	})

	req := httptest.NewRequest(http.MethodPost, "/service/Svc_1/operation/Echo", failingBody{})
	rec := httptest.NewRecorder()

	require.NoError(t, h(echo.New().NewContext(req, rec)))
	assert.Equal(t, http.StatusInternalServerError, rec.Code)

	out, err := cbor.Decode(rec.Body.Bytes())
	require.NoError(t, err)

	m, ok := out.(cbor.Map)
	require.True(t, ok)
	assert.Equal(t, cbor.String("InternalErrorException"), m["__type"])
}

//nolint:paralleltest // testing.AllocsPerRun panics under t.Parallel
func TestRPCv2CBORBridgeMatchesDoesNotAllocate(t *testing.T) {
	bridge := service.RPCv2CBORBridge{Name: "NetworkFirewall_20201112"}

	tests := []struct {
		name   string
		method string
		path   string
		want   bool
	}{
		{"match", http.MethodPost, "/service/NetworkFirewall_20201112/operation/Echo", true},
		{"other service", http.MethodPost, "/service/Other/operation/Echo", false},
		{"prefix of name", http.MethodPost, "/service/NetworkFirewall_202011120/operation/Echo", false},
		{"wrong method", http.MethodGet, "/service/NetworkFirewall_20201112/operation/Echo", false},
		{"s3 key", http.MethodGet, "/e2e-bucket/key-1", false},
		{"bucket", http.MethodPut, "/e2e-bucket", false},
	}

	for _, tt := range tests {
		req := httptest.NewRequest(tt.method, "http://localhost"+tt.path, nil)

		require.Equal(t, tt.want, bridge.Matches(req), tt.name)
		assert.Zero(t, testing.AllocsPerRun(20, func() { bridge.Matches(req) }), tt.name)
	}
}
