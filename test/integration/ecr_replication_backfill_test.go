package integration_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/ecr"
	ecrtypes "github.com/aws/aws-sdk-go-v2/service/ecr/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestIntegration_ECR_ReplicationBackfill walks a backfill through start, list, describe and stop.
func TestIntegration_ECR_ReplicationBackfill(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()

	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion("us-east-1"),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")))
	require.NoError(t, err)

	client := ecr.NewFromConfig(cfg, func(o *ecr.Options) { o.BaseEndpoint = aws.String(endpoint) })

	reg, err := client.DescribeRegistry(ctx, &ecr.DescribeRegistryInput{})
	require.NoError(t, err)

	dest := &ecrtypes.ReplicationDestination{Region: aws.String("us-west-2"), RegistryId: reg.RegistryId}

	_, err = client.PutReplicationConfiguration(ctx, &ecr.PutReplicationConfigurationInput{
		ReplicationConfiguration: &ecrtypes.ReplicationConfiguration{
			Rules: []ecrtypes.ReplicationRule{{Destinations: []ecrtypes.ReplicationDestination{*dest}}},
		},
	})
	require.NoError(t, err)

	started, err := client.StartReplicationBackfill(ctx, &ecr.StartReplicationBackfillInput{Destination: dest})
	require.NoError(t, err)
	assert.Equal(t, ecrtypes.ReplicationBackfillStatusPreparing, started.Status)

	_, err = client.StartReplicationBackfill(ctx, &ecr.StartReplicationBackfillInput{Destination: dest})
	require.Error(t, err)

	list, err := client.ListReplicationBackfills(ctx, &ecr.ListReplicationBackfillsInput{})
	require.NoError(t, err)
	require.NotEmpty(t, list.Backfills)

	stopped, err := client.StopReplicationBackfill(ctx, &ecr.StopReplicationBackfillInput{
		ReplicationBackfillId: started.ReplicationBackfillId,
	})
	if err == nil {
		assert.Contains(t, []ecrtypes.ReplicationBackfillStatus{
			ecrtypes.ReplicationBackfillStatusStopped, ecrtypes.ReplicationBackfillStatusStopping,
		}, stopped.Status)
	}

	d, err := client.DescribeReplicationBackfillResults(ctx, &ecr.DescribeReplicationBackfillResultsInput{
		ReplicationBackfillId: started.ReplicationBackfillId,
	})
	require.NoError(t, err)
	assert.NotEmpty(t, d.Status)
}
