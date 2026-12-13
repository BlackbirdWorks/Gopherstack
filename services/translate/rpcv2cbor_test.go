package translate_test

import (
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awscfg "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	translatesdk "github.com/aws/aws-sdk-go-v2/service/translate"
	"github.com/aws/aws-sdk-go-v2/service/translate/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/sdktest"
	"github.com/blackbirdworks/gopherstack/services/translate"
)

type cborHarness struct {
	client   *translatesdk.Client
	protocol atomic.Value
}

func (h *cborHarness) Do(r *http.Request) (*http.Response, error) {
	h.protocol.Store(r.Header.Get("Smithy-Protocol"))

	return sdktest.PlainBodyHTTPClient().Do(r)
}

func newCBORHarness(t *testing.T) *cborHarness {
	t.Helper()

	url := sdktest.Serve(t, translate.NewHandler(translate.NewInMemoryBackend("123456789012", "us-east-1")))
	h := &cborHarness{}

	cfg, err := awscfg.LoadDefaultConfig(
		t.Context(),
		awscfg.WithRegion("us-east-1"),
		awscfg.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")),
	)
	require.NoError(t, err)

	h.client = translatesdk.NewFromConfig(cfg, func(o *translatesdk.Options) {
		o.BaseEndpoint = aws.String(url)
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

				_, err := h.client.CreateParallelData(t.Context(), &translatesdk.CreateParallelDataInput{
					Name: aws.String("cbor-pd"),
					ParallelDataConfig: &types.ParallelDataConfig{
						S3Uri:  aws.String("s3://bucket/pd.csv"),
						Format: types.ParallelDataFormatCsv,
					},
				})
				require.NoError(t, err)

				out, err := h.client.GetParallelData(t.Context(), &translatesdk.GetParallelDataInput{
					Name: aws.String("cbor-pd"),
				})
				require.NoError(t, err)
				require.NotNil(t, out.ParallelDataProperties.CreatedAt)
				assert.WithinDuration(t, time.Now(), *out.ParallelDataProperties.CreatedAt, time.Hour)
			},
		},
		{
			name: "blob_round_trip",
			run: func(t *testing.T, h *cborHarness) {
				t.Helper()

				out, err := h.client.TranslateDocument(t.Context(), &translatesdk.TranslateDocumentInput{
					SourceLanguageCode: aws.String("en"),
					TargetLanguageCode: aws.String("es"),
					Document: &types.Document{
						Content:     []byte("Hello world"),
						ContentType: aws.String("text/plain"),
					},
				})
				require.NoError(t, err)
				require.NotNil(t, out.TranslatedDocument)
				assert.Contains(t, string(out.TranslatedDocument.Content), "Hello world")
			},
		},
		{
			name: "typed_error",
			run: func(t *testing.T, h *cborHarness) {
				t.Helper()

				_, err := h.client.GetTerminology(t.Context(), &translatesdk.GetTerminologyInput{
					Name: aws.String("missing"),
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
