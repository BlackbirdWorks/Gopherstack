package transcribe_test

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
	transcribesdk "github.com/aws/aws-sdk-go-v2/service/transcribe"
	"github.com/aws/aws-sdk-go-v2/service/transcribe/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/sdktest"
	"github.com/blackbirdworks/gopherstack/pkgs/testclient"
	"github.com/blackbirdworks/gopherstack/services/transcribe"
)

type cborHarness struct {
	client   *transcribesdk.Client
	protocol atomic.Value
	url      string
}

func (h *cborHarness) Do(r *http.Request) (*http.Response, error) {
	h.protocol.Store(r.Header.Get("Smithy-Protocol"))

	return sdktest.PlainBodyHTTPClient().Do(r)
}

func newCBORHarness(t *testing.T) *cborHarness {
	t.Helper()

	h := &cborHarness{url: sdktest.Serve(t, transcribe.NewHandler(transcribe.NewInMemoryBackend()))}

	cfg, err := awscfg.LoadDefaultConfig(
		t.Context(),
		awscfg.WithRegion("us-east-1"),
		awscfg.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")),
	)
	require.NoError(t, err)

	h.client = transcribesdk.NewFromConfig(cfg, func(o *transcribesdk.Options) {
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
			name: "create_and_describe_timestamps",
			run: func(t *testing.T, h *cborHarness) {
				t.Helper()

				_, err := h.client.CreateVocabulary(t.Context(), &transcribesdk.CreateVocabularyInput{
					VocabularyName: aws.String("cbor-vocab"),
					LanguageCode:   types.LanguageCodeEnUs,
					Phrases:        []string{"gopher", "stack"},
				})
				require.NoError(t, err)

				got, err := h.client.GetVocabulary(t.Context(), &transcribesdk.GetVocabularyInput{
					VocabularyName: aws.String("cbor-vocab"),
				})
				require.NoError(t, err)
				require.NotNil(t, got.LastModifiedTime)
				assert.WithinDuration(t, time.Now(), *got.LastModifiedTime, time.Hour)
				assert.Equal(t, types.LanguageCodeEnUs, got.LanguageCode)

				list, err := h.client.ListVocabularies(t.Context(), &transcribesdk.ListVocabulariesInput{})
				require.NoError(t, err)
				require.Len(t, list.Vocabularies, 1)
				require.NotNil(t, list.Vocabularies[0].LastModifiedTime)
			},
		},
		{
			name: "typed_error",
			run: func(t *testing.T, h *cborHarness) {
				t.Helper()

				_, err := h.client.GetVocabulary(t.Context(), &transcribesdk.GetVocabularyInput{
					VocabularyName: aws.String("missing"),
				})

				var bad *types.BadRequestException
				require.ErrorAs(t, err, &bad)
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
		{"list", "Transcribe.ListVocabularies", `{}`, `"Vocabularies"`, http.StatusOK},
		{
			"error", "Transcribe.GetVocabulary", `{"VocabularyName":"missing"}`,
			`BadRequestException`, http.StatusBadRequest,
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
