package codedeploy_test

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
	codedeploysdk "github.com/aws/aws-sdk-go-v2/service/codedeploy"
	"github.com/aws/aws-sdk-go-v2/service/codedeploy/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/sdktest"
	"github.com/blackbirdworks/gopherstack/pkgs/testclient"
	"github.com/blackbirdworks/gopherstack/services/codedeploy"
)

type cborHarness struct {
	client   *codedeploysdk.Client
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
		url: sdktest.Serve(t, codedeploy.NewHandler(codedeploy.NewInMemoryBackend("123456789012", "us-east-1"))),
	}

	cfg, err := awscfg.LoadDefaultConfig(
		t.Context(),
		awscfg.WithRegion("us-east-1"),
		awscfg.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")),
	)
	require.NoError(t, err)

	h.client = codedeploysdk.NewFromConfig(cfg, func(o *codedeploysdk.Options) {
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

				_, err := h.client.CreateApplication(t.Context(), &codedeploysdk.CreateApplicationInput{
					ApplicationName: aws.String("cbor-app"),
				})
				require.NoError(t, err)

				got, err := h.client.GetApplication(t.Context(), &codedeploysdk.GetApplicationInput{
					ApplicationName: aws.String("cbor-app"),
				})
				require.NoError(t, err)
				require.NotNil(t, got.Application.CreateTime)
				assert.WithinDuration(t, time.Now(), *got.Application.CreateTime, time.Hour)
				assert.Equal(t, "cbor-app", aws.ToString(got.Application.ApplicationName))

				list, err := h.client.ListApplications(t.Context(), &codedeploysdk.ListApplicationsInput{})
				require.NoError(t, err)
				assert.Equal(t, []string{"cbor-app"}, list.Applications)
			},
		},
		{
			name: "typed_error",
			run: func(t *testing.T, h *cborHarness) {
				t.Helper()

				_, err := h.client.GetApplication(t.Context(), &codedeploysdk.GetApplicationInput{
					ApplicationName: aws.String("missing"),
				})

				var notFound *types.ApplicationDoesNotExistException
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
		{"list", "CodeDeploy_20141006.ListApplications", `{}`, `"applications"`, http.StatusOK},
		{
			"error", "CodeDeploy_20141006.GetApplication", `{"applicationName":"missing"}`,
			`ApplicationDoesNotExistException`, http.StatusNotFound,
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
