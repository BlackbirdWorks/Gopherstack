package service_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/datasync/schemas"
	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/encoding/cbor"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/service"
)

func TestRPCv2CBORBridge_SchemaTyping(t *testing.T) {
	t.Parallel()

	bridge := service.RPCv2CBORBridge{
		Name: "Svc_1",
		Outputs: func() map[string]*smithy.Schema {
			return map[string]*smithy.Schema{
				"Describe": schemas.DescribeLocationObjectStorageResponse,
				"Unit":     nil,
			}
		},
	}

	tests := []struct {
		check      func(t *testing.T, m cbor.Map)
		name       string
		op         string
		body       string
		wantStatus int
	}{
		{
			name:       "typed_members",
			op:         "Describe",
			body:       `{"CreationTime":1700000000.5,"ServerCertificate":"AP8Q","ServerPort":-5,"LocationArn":"arn"}`,
			wantStatus: http.StatusOK,
			check: func(t *testing.T, m cbor.Map) {
				t.Helper()

				ts, ok := m["CreationTime"].(*cbor.Tag)
				require.True(t, ok)
				assert.Equal(t, uint64(1), ts.ID)
				secs, isFloat := ts.Value.(cbor.Float64)
				require.True(t, isFloat)
				assert.InDelta(t, 1700000000.5, float64(secs), 1e-6)
				assert.Equal(t, cbor.Slice{0x00, 0xff, 0x10}, m["ServerCertificate"])
				assert.Equal(t, cbor.NegInt(5), m["ServerPort"])
				assert.Equal(t, cbor.String("arn"), m["LocationArn"])
			},
		},
		{
			name:       "integral_timestamp_is_uint_tag",
			op:         "Describe",
			body:       `{"CreationTime":1700000000}`,
			wantStatus: http.StatusOK,
			check: func(t *testing.T, m cbor.Map) {
				t.Helper()

				ts, ok := m["CreationTime"].(*cbor.Tag)
				require.True(t, ok)
				assert.Equal(t, cbor.Uint(1700000000), ts.Value)
			},
		},
		{
			name:       "unit_output_is_empty_map",
			op:         "Unit",
			body:       `{"ignored":1}`,
			wantStatus: http.StatusOK,
			check: func(t *testing.T, m cbor.Map) {
				t.Helper()
				assert.Empty(t, m)
			},
		},
		{
			name:       "wrong_member_type_fails_loudly",
			op:         "Describe",
			body:       `{"ServerPort":"80"}`,
			wantStatus: http.StatusInternalServerError,
			check: func(t *testing.T, m cbor.Map) {
				t.Helper()
				assert.Equal(t, cbor.String("InternalFailure"), m["__type"])
			},
		},
		{
			name:       "invalid_blob_fails_loudly",
			op:         "Describe",
			body:       `{"ServerCertificate":"not base64!"}`,
			wantStatus: http.StatusInternalServerError,
			check: func(t *testing.T, m cbor.Map) {
				t.Helper()
				assert.Equal(t, cbor.String("InternalFailure"), m["__type"])
			},
		},
		{
			name:       "unknown_operation_fails_loudly",
			op:         "Nope",
			body:       `{}`,
			wantStatus: http.StatusInternalServerError,
			check: func(t *testing.T, m cbor.Map) {
				t.Helper()
				assert.Equal(t, cbor.String("InternalFailure"), m["__type"])
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := bridge.Wrap(func(c *echo.Context) error {
				return c.JSONBlob(http.StatusOK, []byte(tt.body))
			})

			req := httptest.NewRequest(http.MethodPost, "/service/Svc_1/operation/"+tt.op, strings.NewReader(""))
			rec := httptest.NewRecorder()
			require.NoError(t, h(echo.New().NewContext(req, rec)))

			assert.Equal(t, tt.wantStatus, rec.Code)

			out, err := cbor.Decode(rec.Body.Bytes())
			require.NoError(t, err)

			m, ok := out.(cbor.Map)
			require.True(t, ok)
			tt.check(t, m)
		})
	}
}

func TestRPCv2CBORBridge_ErrorShape(t *testing.T) {
	t.Parallel()

	bridge := service.RPCv2CBORBridge{Name: "Svc_1", Outputs: func() map[string]*smithy.Schema { return nil }}

	tests := []struct {
		name     string
		body     string
		header   string
		wantType string
		wantMsg  string
	}{
		{"body_type", `{"__type":"Boom","message":"bad"}`, "", "Boom", "bad"},
		{"header_type", `{"Message":"bad"}`, "HeaderBoom", "HeaderBoom", "bad"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := bridge.Wrap(func(c *echo.Context) error {
				if tt.header != "" {
					c.Response().Header().Set("X-Amzn-Errortype", tt.header)
				}

				return c.JSONBlob(http.StatusBadRequest, []byte(tt.body))
			})

			req := httptest.NewRequest(http.MethodPost, "/service/Svc_1/operation/Op", strings.NewReader(""))
			rec := httptest.NewRecorder()
			require.NoError(t, h(echo.New().NewContext(req, rec)))

			assert.Equal(t, http.StatusBadRequest, rec.Code)

			out, err := cbor.Decode(rec.Body.Bytes())
			require.NoError(t, err)

			m, ok := out.(cbor.Map)
			require.True(t, ok)
			assert.Equal(t, cbor.String(tt.wantType), m["__type"])
			assert.Equal(t, cbor.String(tt.wantMsg), m["message"])
		})
	}
}

func TestRPCv2CBORBridge_NestedWrapPassesThrough(t *testing.T) {
	t.Parallel()

	bridge := service.RPCv2CBORBridge{Name: "Svc_1"}

	var calls int

	inner := bridge.Wrap(func(c *echo.Context) error {
		calls++

		return c.JSONBlob(http.StatusOK, []byte(`{}`))
	})
	outer := bridge.Wrap(inner)

	req := httptest.NewRequest(http.MethodPost, "/service/Svc_1/operation/Op", strings.NewReader(""))
	rec := httptest.NewRecorder()
	require.NoError(t, outer(echo.New().NewContext(req, rec)))

	assert.Equal(t, 1, calls)
	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestRPCv2CBORBridge_UntypedNegativeInteger(t *testing.T) {
	t.Parallel()

	h := service.RPCv2CBORBridge{Name: "Svc_1"}.Wrap(func(c *echo.Context) error {
		return c.JSONBlob(http.StatusOK, []byte(`{"N":-100}`))
	})

	req := httptest.NewRequest(http.MethodPost, "/service/Svc_1/operation/Op", strings.NewReader(""))
	rec := httptest.NewRecorder()
	require.NoError(t, h(echo.New().NewContext(req, rec)))

	out, err := cbor.Decode(rec.Body.Bytes())
	require.NoError(t, err)

	m, ok := out.(cbor.Map)
	require.True(t, ok)
	assert.Equal(t, cbor.NegInt(100), m["N"])
}
