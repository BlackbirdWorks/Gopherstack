package workspaces_test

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
	workspacessdk "github.com/aws/aws-sdk-go-v2/service/workspaces"
	"github.com/aws/aws-sdk-go-v2/service/workspaces/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/sdktest"
	"github.com/blackbirdworks/gopherstack/pkgs/testclient"
	"github.com/blackbirdworks/gopherstack/services/workspaces"
)

type cborHarness struct {
	client   *workspacessdk.Client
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
		url: sdktest.Serve(t, workspaces.NewHandler(workspaces.NewInMemoryBackend("000000000000", "us-east-1"))),
	}

	cfg, err := awscfg.LoadDefaultConfig(
		t.Context(),
		awscfg.WithRegion("us-east-1"),
		awscfg.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")),
	)
	require.NoError(t, err)

	h.client = workspacessdk.NewFromConfig(cfg, func(o *workspacessdk.Options) {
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
			name: "bundle_timestamps",
			run: func(t *testing.T, h *cborHarness) {
				t.Helper()

				img, err := h.client.CreateWorkspaceImage(t.Context(), &workspacessdk.CreateWorkspaceImageInput{
					Name: aws.String("src"), Description: aws.String("d"),
					WorkspaceId: aws.String(createSDKWorkspace(t, h.client)),
				})
				require.NoError(t, err)

				created, err := h.client.CreateWorkspaceBundle(t.Context(), &workspacessdk.CreateWorkspaceBundleInput{
					BundleName:        aws.String("b"),
					BundleDescription: aws.String("d"),
					ComputeType:       &types.ComputeType{Name: types.ComputeValue},
					ImageId:           img.ImageId,
					UserStorage:       &types.UserStorage{Capacity: aws.String("50")},
					RootStorage:       &types.RootStorage{Capacity: aws.String("80")},
				})
				require.NoError(t, err)

				out, err := h.client.DescribeWorkspaceBundles(t.Context(), &workspacessdk.DescribeWorkspaceBundlesInput{
					BundleIds: []string{aws.ToString(created.WorkspaceBundle.BundleId)},
				})
				require.NoError(t, err)
				require.Len(t, out.Bundles, 1)
				require.NotNil(t, out.Bundles[0].CreationTime)
				assert.WithinDuration(t, time.Now(), *out.Bundles[0].CreationTime, time.Hour)
				assert.Equal(t, "80", aws.ToString(out.Bundles[0].RootStorage.Capacity))
			},
		},
		{
			name: "blob_request_member",
			run: func(t *testing.T, h *cborHarness) {
				t.Helper()

				_, err := h.client.ImportClientBranding(t.Context(), &workspacessdk.ImportClientBrandingInput{
					ResourceId: aws.String("d-cborbranding"),
					DeviceTypeWindows: &types.DefaultImportClientBrandingAttributes{
						Logo:         []byte{0x89, 'P', 'N', 'G', 0x00},
						SupportEmail: aws.String("support@example.com"),
					},
				})
				require.NoError(t, err)

				desc, err := h.client.DescribeClientBranding(t.Context(), &workspacessdk.DescribeClientBrandingInput{
					ResourceId: aws.String("d-cborbranding"),
				})
				require.NoError(t, err)
				require.NotNil(t, desc.DeviceTypeWindows)
				assert.Equal(t, "support@example.com", aws.ToString(desc.DeviceTypeWindows.SupportEmail))
			},
		},
		{
			name: "typed_error",
			run: func(t *testing.T, h *cborHarness) {
				t.Helper()

				_, err := h.client.DeregisterWorkspaceDirectory(
					t.Context(),
					&workspacessdk.DeregisterWorkspaceDirectoryInput{
						DirectoryId: aws.String("d-missing0"),
					},
				)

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
		{"list", "WorkspacesService.DescribeWorkspaceBundles", `{}`, `"Bundles"`, http.StatusOK},
		{
			"error", "WorkspacesService.DeregisterWorkspaceDirectory", `{"DirectoryId":"d-missing0"}`,
			`ResourceNotFoundException`, http.StatusNotFound,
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
