package codebuild_test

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
	codebuildsdk "github.com/aws/aws-sdk-go-v2/service/codebuild"
	"github.com/aws/aws-sdk-go-v2/service/codebuild/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/sdktest"
	"github.com/blackbirdworks/gopherstack/pkgs/testclient"
	"github.com/blackbirdworks/gopherstack/services/codebuild"
)

type cborHarness struct {
	client   *codebuildsdk.Client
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
		url: sdktest.Serve(t, codebuild.NewHandler(codebuild.NewInMemoryBackend("123456789012", "us-east-1"))),
	}

	cfg, err := awscfg.LoadDefaultConfig(
		t.Context(),
		awscfg.WithRegion("us-east-1"),
		awscfg.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")),
	)
	require.NoError(t, err)

	h.client = codebuildsdk.NewFromConfig(cfg, func(o *codebuildsdk.Options) {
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

				_, err := h.client.CreateProject(t.Context(), &codebuildsdk.CreateProjectInput{
					Name:        aws.String("cbor-project"),
					ServiceRole: aws.String("arn:aws:iam::123456789012:role/service-role"),
					Source:      &types.ProjectSource{Type: types.SourceTypeNoSource},
					Artifacts:   &types.ProjectArtifacts{Type: types.ArtifactsTypeNoArtifacts},
					Environment: &types.ProjectEnvironment{
						Type:        types.EnvironmentTypeLinuxContainer,
						Image:       aws.String("aws/codebuild/standard:7.0"),
						ComputeType: types.ComputeTypeBuildGeneral1Small,
					},
				})
				require.NoError(t, err)

				out, err := h.client.BatchGetProjects(t.Context(), &codebuildsdk.BatchGetProjectsInput{
					Names: []string{"cbor-project"},
				})
				require.NoError(t, err)
				require.Len(t, out.Projects, 1)
				require.NotNil(t, out.Projects[0].Created)
				assert.WithinDuration(t, time.Now(), *out.Projects[0].Created, time.Hour)
				assert.Equal(t, "cbor-project", aws.ToString(out.Projects[0].Name))

				list, err := h.client.ListProjects(t.Context(), &codebuildsdk.ListProjectsInput{})
				require.NoError(t, err)
				assert.Equal(t, []string{"cbor-project"}, list.Projects)
			},
		},
		{
			name: "typed_error",
			run: func(t *testing.T, h *cborHarness) {
				t.Helper()

				_, err := h.client.StartBuild(t.Context(), &codebuildsdk.StartBuildInput{
					ProjectName: aws.String("missing"),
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
		{"list", "CodeBuild_20161006.ListProjects", `{}`, `"projects"`, http.StatusOK},
		{
			"error",
			"CodeBuild_20161006.StartBuild",
			`{"projectName":"missing"}`,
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
