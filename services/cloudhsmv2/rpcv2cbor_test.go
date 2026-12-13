package cloudhsmv2_test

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
	cloudhsmv2sdk "github.com/aws/aws-sdk-go-v2/service/cloudhsmv2"
	"github.com/aws/aws-sdk-go-v2/service/cloudhsmv2/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/sdktest"
	"github.com/blackbirdworks/gopherstack/pkgs/testclient"
	"github.com/blackbirdworks/gopherstack/services/cloudhsmv2"
)

func newHSMHandler() *cloudhsmv2.Handler {
	backend := cloudhsmv2.NewInMemoryBackend("123456789012", "us-east-1")
	backend.SetNetwork(newFakeNet())

	return cloudhsmv2.NewHandler(backend)
}

type cborHarness struct {
	client   *cloudhsmv2sdk.Client
	protocol atomic.Value
	url      string
}

func (h *cborHarness) Do(r *http.Request) (*http.Response, error) {
	h.protocol.Store(r.Header.Get("Smithy-Protocol"))

	return sdktest.PlainBodyHTTPClient().Do(r)
}

func newCBORHarness(t *testing.T) *cborHarness {
	t.Helper()

	h := &cborHarness{url: sdktest.Serve(t, newHSMHandler())}

	cfg, err := awscfg.LoadDefaultConfig(
		t.Context(),
		awscfg.WithRegion("us-east-1"),
		awscfg.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")),
	)
	require.NoError(t, err)

	h.client = cloudhsmv2sdk.NewFromConfig(cfg, func(o *cloudhsmv2sdk.Options) {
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
			name: "timestamp_round_trip",
			run: func(t *testing.T, h *cborHarness) {
				t.Helper()

				created, err := h.client.CreateCluster(t.Context(), &cloudhsmv2sdk.CreateClusterInput{
					HsmType:   aws.String("hsm1.medium"),
					SubnetIds: []string{"subnet-a"},
				})
				require.NoError(t, err)
				require.NotNil(t, created.Cluster.CreateTimestamp)
				assert.WithinDuration(t, time.Now(), *created.Cluster.CreateTimestamp, time.Hour)

				out, err := h.client.DescribeClusters(t.Context(), &cloudhsmv2sdk.DescribeClustersInput{})
				require.NoError(t, err)
				require.Len(t, out.Clusters, 1)
				assert.Equal(t, aws.ToString(created.Cluster.ClusterId), aws.ToString(out.Clusters[0].ClusterId))
			},
		},
		{
			name: "typed_error",
			run: func(t *testing.T, h *cborHarness) {
				t.Helper()

				_, err := h.client.DeleteCluster(t.Context(), &cloudhsmv2sdk.DeleteClusterInput{
					ClusterId: aws.String("cluster-missing"),
				})
				require.Error(t, err)

				var notFound *types.CloudHsmResourceNotFoundException
				require.ErrorAs(t, err, &notFound)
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
		{"list", "BaldrApiService.DescribeClusters", `{}`, `"Clusters"`, http.StatusOK},
		{
			"error",
			"BaldrApiService.DeleteCluster",
			`{"ClusterId":"cluster-missing"}`,
			`CloudHsmResourceNotFoundException`,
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
