package codeconnections_test

import (
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awscfg "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	codeconnectionssdk "github.com/aws/aws-sdk-go-v2/service/codeconnections"
	"github.com/aws/aws-sdk-go-v2/service/codeconnections/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/sdktest"
	"github.com/blackbirdworks/gopherstack/services/codeconnections"
)

type cborHarness struct {
	client   *codeconnectionssdk.Client
	protocol atomic.Value
}

func (h *cborHarness) Do(r *http.Request) (*http.Response, error) {
	h.protocol.Store(r.Header.Get("Smithy-Protocol"))

	return sdktest.PlainBodyHTTPClient().Do(r)
}

func newCBORHarness(t *testing.T) *cborHarness {
	t.Helper()

	url := sdktest.Serve(t, codeconnections.NewHandler(codeconnections.NewInMemoryBackend("123456789012", "us-east-1")))
	h := &cborHarness{}

	cfg, err := awscfg.LoadDefaultConfig(
		t.Context(),
		awscfg.WithRegion("us-east-1"),
		awscfg.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")),
	)
	require.NoError(t, err)

	h.client = codeconnectionssdk.NewFromConfig(cfg, func(o *codeconnectionssdk.Options) {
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

				conn, err := h.client.CreateConnection(t.Context(), &codeconnectionssdk.CreateConnectionInput{
					ConnectionName: aws.String("cbor-conn"),
					ProviderType:   types.ProviderTypeGithub,
				})
				require.NoError(t, err)

				link, err := h.client.CreateRepositoryLink(t.Context(), &codeconnectionssdk.CreateRepositoryLinkInput{
					ConnectionArn:  conn.ConnectionArn,
					OwnerId:        aws.String("owner"),
					RepositoryName: aws.String("repo"),
				})
				require.NoError(t, err)

				_, err = h.client.CreateSyncConfiguration(t.Context(), &codeconnectionssdk.CreateSyncConfigurationInput{
					Branch:           aws.String("main"),
					ConfigFile:       aws.String("config.yaml"),
					RepositoryLinkId: link.RepositoryLinkInfo.RepositoryLinkId,
					ResourceName:     aws.String("my-stack"),
					RoleArn:          aws.String("arn:aws:iam::123456789012:role/sync-role"),
					SyncType:         types.SyncConfigurationTypeCfnStackSync,
				})
				require.NoError(t, err)

				out, err := h.client.GetResourceSyncStatus(t.Context(), &codeconnectionssdk.GetResourceSyncStatusInput{
					ResourceName: aws.String("my-stack"),
					SyncType:     types.SyncConfigurationTypeCfnStackSync,
				})
				require.NoError(t, err)
				require.NotNil(t, out.LatestSync)
				require.NotNil(t, out.LatestSync.StartedAt)
				assert.WithinDuration(t, time.Now(), *out.LatestSync.StartedAt, time.Hour)
			},
		},
		{
			name: "typed_error",
			run: func(t *testing.T, h *cborHarness) {
				t.Helper()

				_, err := h.client.GetConnection(t.Context(), &codeconnectionssdk.GetConnectionInput{
					ConnectionArn: aws.String(
						"arn:aws:codeconnections:us-east-1:123456789012:connection/00000000-0000-0000-0000-000000000000",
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
