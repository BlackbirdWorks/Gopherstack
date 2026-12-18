package elasticache_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	elasticachesdk "github.com/aws/aws-sdk-go-v2/service/elasticache"
	elasticachetypes "github.com/aws/aws-sdk-go-v2/service/elasticache/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func prepareInput(name string) *elasticachesdk.PrepareMigrationInput {
	return &elasticachesdk.PrepareMigrationInput{
		ServerlessCacheName: aws.String(name),
		CustomerNodeEndpointList: []elasticachetypes.CustomerNodeEndpoint{
			{Address: aws.String("source.example.com"), Port: aws.Int32(6379)},
		},
	}
}

func TestPrepareMigration(t *testing.T) {
	t.Parallel()

	secret := "arn:aws:secretsmanager:us-east-1:123456789012:secret:src-AbCdEf"

	tests := []struct {
		mutate  func(in *elasticachesdk.PrepareMigrationInput)
		name    string
		wantErr string
	}{
		{name: "plain", mutate: func(*elasticachesdk.PrepareMigrationInput) {}},
		{
			name: "secret and tls",
			mutate: func(in *elasticachesdk.PrepareMigrationInput) {
				in.SourceAuthenticationConfiguration = &elasticachetypes.SourceAuthenticationConfiguration{
					SecretManagerConfig: &elasticachetypes.SecretManagerAuthConfig{SecretArn: aws.String(secret)},
				}
				in.SourceTlsConfiguration = &elasticachetypes.SourceTlsConfiguration{
					SourceTlsMode: elasticachetypes.TlsModeVerifyCa, SourceTlsCertificate: aws.String("PEM"),
				}
			},
		},
		{
			name:    "missing cache",
			mutate:  func(in *elasticachesdk.PrepareMigrationInput) { in.ServerlessCacheName = aws.String("nope") },
			wantErr: "ServerlessCacheNotFoundFault",
		},
		{
			name: "two endpoints",
			mutate: func(in *elasticachesdk.PrepareMigrationInput) {
				in.CustomerNodeEndpointList = append(in.CustomerNodeEndpointList, in.CustomerNodeEndpointList[0])
			},
			wantErr: "InvalidParameterValue",
		},
		{
			name: "bad secret",
			mutate: func(in *elasticachesdk.PrepareMigrationInput) {
				in.SourceAuthenticationConfiguration = &elasticachetypes.SourceAuthenticationConfiguration{
					SecretManagerConfig: &elasticachetypes.SecretManagerAuthConfig{SecretArn: aws.String("nope")},
				}
			},
			wantErr: "InvalidParameterValue",
		},
		{
			name: "verify ca without certificate",
			mutate: func(in *elasticachesdk.PrepareMigrationInput) {
				in.SourceTlsConfiguration = &elasticachetypes.SourceTlsConfiguration{
					SourceTlsMode: elasticachetypes.TlsModeVerifyCa,
				}
			},
			wantErr: "InvalidParameterValue",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := newTestStack(t)
			_, err := client.CreateServerlessCache(t.Context(), &elasticachesdk.CreateServerlessCacheInput{
				ServerlessCacheName: aws.String("sc"), Engine: aws.String("redis"),
			})
			require.NoError(t, err)

			in := prepareInput("sc")
			tt.mutate(in)

			out, err := client.PrepareMigration(t.Context(), in)
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			require.NotNil(t, out.ServerlessCache.Migration)
			assert.Equal(t, "syncing", aws.ToString(out.ServerlessCache.Migration.Status))
			assert.Equal(
				t,
				out.ServerlessCache.Endpoint.Address,
				out.ServerlessCache.Migration.MigrationEndpoint.Address,
			)

			desc, err := client.DescribeServerlessCaches(t.Context(), &elasticachesdk.DescribeServerlessCachesInput{
				ServerlessCacheName: aws.String("sc"),
			})
			require.NoError(t, err)
			require.Len(t, desc.ServerlessCaches, 1)
			assert.Equal(t, "syncing", aws.ToString(desc.ServerlessCaches[0].Migration.Status))

			_, err = client.PrepareMigration(t.Context(), prepareInput("sc"))
			require.ErrorContains(t, err, "InvalidServerlessCacheStateFault")
		})
	}
}

func TestStopMigration(t *testing.T) {
	t.Parallel()

	client := newTestStack(t)
	ctx := t.Context()

	_, err := client.CreateServerlessCache(ctx, &elasticachesdk.CreateServerlessCacheInput{
		ServerlessCacheName: aws.String("sc"), Engine: aws.String("redis"),
	})
	require.NoError(t, err)

	_, err = client.StopMigration(ctx, &elasticachesdk.StopMigrationInput{ServerlessCacheName: aws.String("sc")})
	require.ErrorContains(t, err, "InvalidServerlessCacheStateFault", "no migration yet")

	_, err = client.StopMigration(ctx, &elasticachesdk.StopMigrationInput{ServerlessCacheName: aws.String("nope")})
	require.ErrorContains(t, err, "ServerlessCacheNotFoundFault")

	_, err = client.PrepareMigration(ctx, prepareInput("sc"))
	require.NoError(t, err)

	out, err := client.StopMigration(ctx, &elasticachesdk.StopMigrationInput{ServerlessCacheName: aws.String("sc")})
	require.NoError(t, err)
	assert.Equal(t, "stopped", aws.ToString(out.ServerlessCache.Migration.Status))

	_, err = client.StopMigration(ctx, &elasticachesdk.StopMigrationInput{ServerlessCacheName: aws.String("sc")})
	require.ErrorContains(t, err, "InvalidServerlessCacheStateFault", "already stopped")
}
