package codepipeline_test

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
	codepipelinesdk "github.com/aws/aws-sdk-go-v2/service/codepipeline"
	"github.com/aws/aws-sdk-go-v2/service/codepipeline/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/sdktest"
	"github.com/blackbirdworks/gopherstack/pkgs/testclient"
	"github.com/blackbirdworks/gopherstack/services/codepipeline"
)

type cborHarness struct {
	client   *codepipelinesdk.Client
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
		url: sdktest.Serve(t, codepipeline.NewHandler(codepipeline.NewInMemoryBackend("123456789012", "us-east-1"))),
	}

	cfg, err := awscfg.LoadDefaultConfig(
		t.Context(),
		awscfg.WithRegion("us-east-1"),
		awscfg.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")),
	)
	require.NoError(t, err)

	h.client = codepipelinesdk.NewFromConfig(cfg, func(o *codepipelinesdk.Options) {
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

				_, err := h.client.CreatePipeline(t.Context(), &codepipelinesdk.CreatePipelineInput{
					Pipeline: &types.PipelineDeclaration{
						Name:    aws.String("cbor-pipeline"),
						RoleArn: aws.String("arn:aws:iam::123456789012:role/pipeline-role"),
						ArtifactStore: &types.ArtifactStore{
							Type:     types.ArtifactStoreTypeS3,
							Location: aws.String("my-artifact-bucket"),
						},
						Stages: []types.StageDeclaration{{
							Name: aws.String("Source"),
							Actions: []types.ActionDeclaration{{
								Name: aws.String("SourceAction"),
								ActionTypeId: &types.ActionTypeId{
									Category: types.ActionCategorySource,
									Owner:    types.ActionOwnerAws,
									Provider: aws.String("S3"),
									Version:  aws.String("1"),
								},
							}},
						}},
					},
				})
				require.NoError(t, err)

				got, err := h.client.GetPipeline(t.Context(), &codepipelinesdk.GetPipelineInput{
					Name: aws.String("cbor-pipeline"),
				})
				require.NoError(t, err)
				require.NotNil(t, got.Metadata.Created)
				assert.WithinDuration(t, time.Now(), *got.Metadata.Created, time.Hour)
				assert.Equal(t, int32(1), aws.ToInt32(got.Pipeline.Version))

				list, err := h.client.ListPipelines(t.Context(), &codepipelinesdk.ListPipelinesInput{})
				require.NoError(t, err)
				require.Len(t, list.Pipelines, 1)
				require.NotNil(t, list.Pipelines[0].Created)
				assert.WithinDuration(t, time.Now(), *list.Pipelines[0].Created, time.Hour)
			},
		},
		{
			name: "typed_error",
			run: func(t *testing.T, h *cborHarness) {
				t.Helper()

				_, err := h.client.GetPipeline(t.Context(), &codepipelinesdk.GetPipelineInput{
					Name: aws.String("missing"),
				})

				var notFound *types.PipelineNotFoundException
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
		{"list", "CodePipeline_20150709.ListPipelines", `{}`, `"pipelines"`, http.StatusOK},
		{
			"error", "CodePipeline_20150709.GetPipeline", `{"name":"missing"}`,
			`PipelineNotFoundException`, http.StatusBadRequest,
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
