package textract_test

import (
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	awscfg "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	textractsdk "github.com/aws/aws-sdk-go-v2/service/textract"
	"github.com/aws/aws-sdk-go-v2/service/textract/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/sdktest"
	"github.com/blackbirdworks/gopherstack/pkgs/testclient"
	"github.com/blackbirdworks/gopherstack/services/textract"
)

type cborHarness struct {
	client   *textractsdk.Client
	protocol atomic.Value
	url      string
}

func (h *cborHarness) Do(r *http.Request) (*http.Response, error) {
	h.protocol.Store(r.Header.Get("Smithy-Protocol"))

	return sdktest.PlainBodyHTTPClient().Do(r)
}

func newCBORHarness(t *testing.T) *cborHarness {
	t.Helper()

	h := &cborHarness{}
	h.client, h.url = newClientForBackendWithHTTP(t, textract.NewInMemoryBackendSync("123456789012", "us-east-1"), h)

	return h
}

func newClientForBackend(t *testing.T, b *textract.InMemoryBackend) *textractsdk.Client {
	t.Helper()

	c, _ := newClientForBackendWithHTTP(t, b, sdktest.PlainBodyHTTPClient())

	return c
}

func newClientForBackendWithHTTP(
	t *testing.T, b *textract.InMemoryBackend, httpClient interface {
		Do(*http.Request) (*http.Response, error)
	},
) (*textractsdk.Client, string) {
	t.Helper()

	url := sdktest.Serve(t, textract.NewHandler(b))
	cfg, err := awscfg.LoadDefaultConfig(
		t.Context(),
		awscfg.WithRegion("us-east-1"),
		awscfg.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")),
	)
	require.NoError(t, err)

	return textractsdk.NewFromConfig(cfg, func(o *textractsdk.Options) {
		o.BaseEndpoint = aws.String(url)
		o.HTTPClient = httpClient
	}), url
}

func TestRPCv2CBOR(t *testing.T) {
	t.Parallel()

	tests := []struct {
		run  func(t *testing.T, h *cborHarness)
		name string
	}{
		{
			name: "blob_round_trip",
			run: func(t *testing.T, h *cborHarness) {
				t.Helper()

				out, err := h.client.DetectDocumentText(t.Context(), &textractsdk.DetectDocumentTextInput{
					Document: &types.Document{Bytes: []byte("%PDF-1.4 cbor")},
				})
				require.NoError(t, err)
				require.NotNil(t, out.DocumentMetadata)
				assert.Equal(t, int32(1), aws.ToInt32(out.DocumentMetadata.Pages))
			},
		},
		{
			name: "typed_error",
			run: func(t *testing.T, h *cborHarness) {
				t.Helper()

				_, err := h.client.GetDocumentAnalysis(t.Context(), &textractsdk.GetDocumentAnalysisInput{
					JobId: aws.String("missing-job"),
				})
				require.Error(t, err)

				var invalid *types.InvalidJobIdException
				require.ErrorAs(t, err, &invalid)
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
		{
			"error",
			"Textract.GetDocumentAnalysis",
			`{"JobId":"missing-job"}`,
			`InvalidJobIdException`,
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
