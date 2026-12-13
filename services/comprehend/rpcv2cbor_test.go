package comprehend_test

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
	comprehendsdk "github.com/aws/aws-sdk-go-v2/service/comprehend"
	"github.com/aws/aws-sdk-go-v2/service/comprehend/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/sdktest"
	"github.com/blackbirdworks/gopherstack/pkgs/testclient"
	"github.com/blackbirdworks/gopherstack/services/comprehend"
)

type cborHarness struct {
	client   *comprehendsdk.Client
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
		url: sdktest.Serve(t, comprehend.NewHandler(comprehend.NewInMemoryBackend("123456789012", "us-east-1"))),
	}

	cfg, err := awscfg.LoadDefaultConfig(
		t.Context(),
		awscfg.WithRegion("us-east-1"),
		awscfg.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")),
	)
	require.NoError(t, err)

	h.client = comprehendsdk.NewFromConfig(cfg, func(o *comprehendsdk.Options) {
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

				created, err := h.client.CreateEndpoint(t.Context(), &comprehendsdk.CreateEndpointInput{
					EndpointName:          aws.String("cbor-endpoint"),
					DesiredInferenceUnits: aws.Int32(2),
				})
				require.NoError(t, err)

				out, err := h.client.DescribeEndpoint(t.Context(), &comprehendsdk.DescribeEndpointInput{
					EndpointArn: created.EndpointArn,
				})
				require.NoError(t, err)
				require.NotNil(t, out.EndpointProperties.CreationTime)
				assert.WithinDuration(t, time.Now(), *out.EndpointProperties.CreationTime, time.Hour)
				assert.Equal(t, int32(2), aws.ToInt32(out.EndpointProperties.CurrentInferenceUnits))
			},
		},
		{
			name: "typed_error",
			run: func(t *testing.T, h *cborHarness) {
				t.Helper()

				_, err := h.client.DescribeEndpoint(t.Context(), &comprehendsdk.DescribeEndpointInput{
					EndpointArn: aws.String(
						"arn:aws:comprehend:us-east-1:123456789012:document-classifier-endpoint/missing",
					),
				})
				require.Error(t, err)

				var notFound *types.ResourceNotFoundException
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
		{"list", "Comprehend_20171127.ListEndpoints", `{}`, `"EndpointPropertiesList"`, http.StatusOK},
		{
			"error",
			"Comprehend_20171127.DescribeEndpoint",
			`{"EndpointArn":"arn:aws:comprehend:us-east-1:123456789012:document-classifier-endpoint/missing"}`,
			`ResourceNotFoundException`,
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
