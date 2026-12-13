package directconnect_test

import (
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awscfg "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	directconnectsdk "github.com/aws/aws-sdk-go-v2/service/directconnect"
	"github.com/aws/aws-sdk-go-v2/service/directconnect/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/sdktest"
	"github.com/blackbirdworks/gopherstack/pkgs/testclient"
	"github.com/blackbirdworks/gopherstack/services/directconnect"
)

type cborHarness struct {
	client   *directconnectsdk.Client
	protocol atomic.Value
	url      string
}

func (h *cborHarness) Do(r *http.Request) (*http.Response, error) {
	h.protocol.Store(r.Header.Get("Smithy-Protocol"))

	return sdktest.PlainBodyHTTPClient().Do(r)
}

func newCBORHarness(t *testing.T) *cborHarness {
	t.Helper()

	h := &cborHarness{
		url: sdktest.Serve(
			t,
			directconnect.NewHandler(directconnect.NewInMemoryBackend(t.Context(), "123456789012", "us-east-1")),
		),
	}

	cfg, err := awscfg.LoadDefaultConfig(
		t.Context(),
		awscfg.WithRegion("us-east-1"),
		awscfg.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")),
	)
	require.NoError(t, err)

	h.client = directconnectsdk.NewFromConfig(cfg, func(o *directconnectsdk.Options) {
		o.BaseEndpoint = aws.String(h.url)
		o.HTTPClient = h
	})

	return h
}

func TestRPCv2CBOR(t *testing.T) {
	t.Parallel()

	tests := []struct {
		run  func(t *testing.T, h *cborHarness)
		name string
	}{
		{
			name: "timestamp_and_blob_round_trip",
			run: func(t *testing.T, h *cborHarness) {
				t.Helper()

				conn, err := h.client.CreateConnection(t.Context(), &directconnectsdk.CreateConnectionInput{
					Bandwidth:      aws.String("1Gbps"),
					ConnectionName: aws.String("cbor-conn"),
					Location:       aws.String("EqDC2"),
				})
				require.NoError(t, err)

				loa, err := h.client.DescribeLoa(t.Context(), &directconnectsdk.DescribeLoaInput{
					ConnectionId: conn.ConnectionId,
				})
				require.NoError(t, err)
				assert.NotEmpty(t, loa.LoaContent)

				vif, err := h.client.CreatePrivateVirtualInterface(
					t.Context(),
					&directconnectsdk.CreatePrivateVirtualInterfaceInput{
						ConnectionId: conn.ConnectionId,
						NewPrivateVirtualInterface: &types.NewPrivateVirtualInterface{
							VirtualInterfaceName: aws.String("cbor-vif"),
							Vlan:                 500,
						},
					},
				)
				require.NoError(t, err)

				_, err = h.client.CreateBGPPeer(t.Context(), &directconnectsdk.CreateBGPPeerInput{
					VirtualInterfaceId: vif.VirtualInterfaceId,
					NewBGPPeer:         &types.NewBGPPeer{Asn: 65001},
				})
				require.NoError(t, err)

				started, err := h.client.StartBgpFailoverTest(t.Context(), &directconnectsdk.StartBgpFailoverTestInput{
					VirtualInterfaceId:    vif.VirtualInterfaceId,
					TestDurationInMinutes: aws.Int32(60),
				})
				require.NoError(t, err)
				require.NotNil(t, started.VirtualInterfaceTest.StartTime)
				assert.WithinDuration(t, time.Now(), *started.VirtualInterfaceTest.StartTime, time.Hour)
			},
		},
		{
			name: "typed_error",
			run: func(t *testing.T, h *cborHarness) {
				t.Helper()

				_, err := h.client.DeleteConnection(t.Context(), &directconnectsdk.DeleteConnectionInput{
					ConnectionId: aws.String("dxcon-missing"),
				})
				require.Error(t, err)

				var clientErr *types.DirectConnectClientException
				require.ErrorAs(t, err, &clientErr)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := newCBORHarness(t)
			tt.run(t, h)
			assert.Equal(t, "rpc-v2-cbor", h.protocol.Load())
		})
	}
}

func TestRPCv2CBOR_JSONProtocolStillServed(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		target     string
		body       string
		wantBody   string
		wantStatus int
	}{
		{"list", "OvertureService.DescribeConnections", `{}`, `{}`, http.StatusOK},
		{
			"error",
			"OvertureService.DeleteConnection",
			`{"connectionId":"dxcon-missing"}`,
			`DirectConnectClientException`,
			http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := newCBORHarness(t)

			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, h.url, strings.NewReader(tt.body))
			require.NoError(t, err)
			req.Header.Set("X-Amz-Target", tt.target)
			req.Header.Set("Content-Type", "application/x-amz-json-1.1")

			resp, err := testclient.New(t).Do(req)
			require.NoError(t, err)

			defer resp.Body.Close()

			buf := new(strings.Builder)
			_, err = io.Copy(buf, resp.Body)
			require.NoError(t, err)

			assert.Equal(t, tt.wantStatus, resp.StatusCode)
			assert.Contains(t, buf.String(), tt.wantBody)
			assert.Empty(t, resp.Header.Get("Smithy-Protocol"))
		})
	}
}
