package directoryservice_test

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
	directoryservicesdk "github.com/aws/aws-sdk-go-v2/service/directoryservice"
	"github.com/aws/aws-sdk-go-v2/service/directoryservice/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/sdktest"
	"github.com/blackbirdworks/gopherstack/pkgs/testclient"
	"github.com/blackbirdworks/gopherstack/services/directoryservice"
)

type cborHarness struct {
	client   *directoryservicesdk.Client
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
			directoryservice.NewHandler(directoryservice.NewInMemoryBackend("123456789012", "us-east-1")),
		),
	}

	cfg, err := awscfg.LoadDefaultConfig(
		t.Context(),
		awscfg.WithRegion("us-east-1"),
		awscfg.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")),
	)
	require.NoError(t, err)

	h.client = directoryservicesdk.NewFromConfig(cfg, func(o *directoryservicesdk.Options) {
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

				created, err := h.client.CreateDirectory(t.Context(), &directoryservicesdk.CreateDirectoryInput{
					Name:     aws.String("corp.example.com"),
					Password: aws.String("Passw0rd!"),
					Size:     types.DirectorySizeSmall,
					VpcSettings: &types.DirectoryVpcSettings{
						VpcId:     aws.String("vpc-12345678"),
						SubnetIds: []string{"subnet-1", "subnet-2"},
					},
				})
				require.NoError(t, err)

				out, err := h.client.DescribeDirectories(t.Context(), &directoryservicesdk.DescribeDirectoriesInput{
					DirectoryIds: []string{aws.ToString(created.DirectoryId)},
				})
				require.NoError(t, err)
				require.Len(t, out.DirectoryDescriptions, 1)
				require.NotNil(t, out.DirectoryDescriptions[0].LaunchTime)
				assert.WithinDuration(t, time.Now(), *out.DirectoryDescriptions[0].LaunchTime, time.Hour)
			},
		},
		{
			name: "typed_error",
			run: func(t *testing.T, h *cborHarness) {
				t.Helper()

				_, err := h.client.DescribeDirectories(t.Context(), &directoryservicesdk.DescribeDirectoriesInput{
					DirectoryIds: []string{"d-0000000000"},
				})
				require.Error(t, err)

				var notFound *types.EntityDoesNotExistException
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
		{"list", "DirectoryService_20150416.DescribeDirectories", `{}`, `"DirectoryDescriptions"`, http.StatusOK},
		{
			"error",
			"DirectoryService_20150416.DescribeDirectories",
			`{"DirectoryIds":["d-0000000000"]}`,
			`EntityDoesNotExistException`,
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
