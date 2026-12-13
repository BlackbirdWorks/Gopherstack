package datasync_test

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
	datasyncsdk "github.com/aws/aws-sdk-go-v2/service/datasync"
	"github.com/aws/aws-sdk-go-v2/service/datasync/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/sdktest"
	"github.com/blackbirdworks/gopherstack/pkgs/testclient"
	"github.com/blackbirdworks/gopherstack/services/datasync"
)

type cborHarness struct {
	client   *datasyncsdk.Client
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
		url: sdktest.Serve(t, datasync.NewHandler(datasync.NewInMemoryBackend("123456789012", "us-east-1"))),
	}

	cfg, err := awscfg.LoadDefaultConfig(
		t.Context(),
		awscfg.WithRegion("us-east-1"),
		awscfg.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")),
	)
	require.NoError(t, err)

	h.client = datasyncsdk.NewFromConfig(cfg, func(o *datasyncsdk.Options) {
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
			name: "object_storage_blob_and_timestamp",
			run: func(t *testing.T, h *cborHarness) {
				t.Helper()

				cert := []byte{0x00, 0xff, 0x10, 'c', 'e', 'r', 't'}

				created, err := h.client.CreateLocationObjectStorage(
					t.Context(),
					&datasyncsdk.CreateLocationObjectStorageInput{
						ServerHostname:    aws.String("host.example.com"),
						BucketName:        aws.String("bkt"),
						ServerCertificate: cert,
					},
				)
				require.NoError(t, err)

				desc, err := h.client.DescribeLocationObjectStorage(
					t.Context(),
					&datasyncsdk.DescribeLocationObjectStorageInput{
						LocationArn: created.LocationArn,
					},
				)
				require.NoError(t, err)
				assert.Equal(t, cert, desc.ServerCertificate)
				require.NotNil(t, desc.CreationTime)
				assert.WithinDuration(t, time.Now(), *desc.CreationTime, time.Hour)

				list, err := h.client.ListLocations(t.Context(), &datasyncsdk.ListLocationsInput{})
				require.NoError(t, err)
				require.Len(t, list.Locations, 1)
				assert.Equal(t, aws.ToString(created.LocationArn), aws.ToString(list.Locations[0].LocationArn))
			},
		},
		{
			name: "typed_error",
			run: func(t *testing.T, h *cborHarness) {
				t.Helper()

				_, err := h.client.DescribeTask(t.Context(), &datasyncsdk.DescribeTaskInput{
					TaskArn: aws.String("arn:aws:datasync:us-east-1:123456789012:task/task-00000000000000000"),
				})

				var invalid *types.InvalidRequestException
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
		{"list", "FmrsService.ListLocations", `{}`, `"Locations"`, http.StatusOK},
		{
			"error", "FmrsService.DescribeTask",
			`{"TaskArn":"arn:aws:datasync:us-east-1:123456789012:task/task-00000000000000000"}`,
			`InvalidRequestException`, http.StatusBadRequest,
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
