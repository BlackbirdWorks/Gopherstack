package integration_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	s3tablesclientsdk "github.com/aws/aws-sdk-go-v2/service/s3tables"
	"github.com/aws/aws-sdk-go-v2/service/s3tables/types"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestIntegration_S3Tables_StorageLensAndBucketLogging drives storage lens configurations and
// table bucket logging through the real SDK.
func TestIntegration_S3Tables_StorageLensAndBucketLogging(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	client := createS3TablesClient(t)
	id := "integ-lens-" + uuid.NewString()[:8]

	put, err := client.PutStorageLensConfiguration(ctx, &s3tablesclientsdk.PutStorageLensConfigurationInput{
		StorageLensId: aws.String(id),
		StorageLensConfiguration: &types.StorageLensConfiguration{
			Id:        aws.String(id),
			IsEnabled: aws.Bool(true),
			AdvancedMetricsCategories: []types.StorageLensMetricsCategoryType{
				types.StorageLensMetricsCategoryTypeActivityMetrics,
			},
			Include: &types.StorageLensScope{Regions: []string{"us-east-1"}},
		},
		Tags: map[string]string{"team": "data"},
	})
	require.NoError(t, err)
	assert.Contains(t, aws.ToString(put.Arn), "storage-lens/"+id)

	got, err := client.GetStorageLensConfiguration(ctx, &s3tablesclientsdk.GetStorageLensConfigurationInput{
		StorageLensId: aws.String(id),
	})
	require.NoError(t, err)
	assert.True(t, aws.ToBool(got.StorageLensConfiguration.IsEnabled))

	listed, err := client.ListStorageLensConfigurations(ctx, &s3tablesclientsdk.ListStorageLensConfigurationsInput{})
	require.NoError(t, err)

	found := false

	for _, c := range listed.StorageLensConfigurations {
		found = found || aws.ToString(c.Id) == id
	}

	assert.True(t, found, "storage lens configuration should be listed")

	_, err = client.DeleteStorageLensConfiguration(ctx, &s3tablesclientsdk.DeleteStorageLensConfigurationInput{
		StorageLensId: aws.String(id),
	})
	require.NoError(t, err)

	tb, err := client.CreateTableBucket(ctx, &s3tablesclientsdk.CreateTableBucketInput{
		Name: aws.String("integ-logb-" + uuid.NewString()[:8]),
	})
	require.NoError(t, err)

	t.Cleanup(func() {
		cleanupCtx, cancel := cleanupContext(t)
		defer cancel()

		_, _ = client.DeleteTableBucket(cleanupCtx, &s3tablesclientsdk.DeleteTableBucketInput{TableBucketARN: tb.Arn})
	})

	before, err := client.GetTableBucketLogging(ctx, &s3tablesclientsdk.GetTableBucketLoggingInput{
		TableBucketARN: tb.Arn,
	})
	require.NoError(t, err)
	assert.Nil(t, before.TableBucketLoggingStatus.LoggingEnabled)

	_, err = client.PutTableBucketLogging(ctx, &s3tablesclientsdk.PutTableBucketLoggingInput{
		TableBucketARN: tb.Arn,
		TableBucketLoggingStatus: &types.TableBucketLoggingStatus{LoggingEnabled: &types.LoggingEnabled{
			TargetBucket: aws.String("log-bucket"),
			TargetPrefix: aws.String("logs/"),
			TargetObjectKeyFormat: &types.TargetObjectKeyFormat{
				PartitionedPrefix: &types.PartitionedPrefix{PartitionDateSource: types.PartitionDateSourceEventTime},
			},
		}},
	})
	require.NoError(t, err)

	after, err := client.GetTableBucketLogging(ctx, &s3tablesclientsdk.GetTableBucketLoggingInput{
		TableBucketARN: tb.Arn,
	})
	require.NoError(t, err)
	require.NotNil(t, after.TableBucketLoggingStatus.LoggingEnabled)
	assert.Equal(t, "log-bucket", aws.ToString(after.TableBucketLoggingStatus.LoggingEnabled.TargetBucket))
}
