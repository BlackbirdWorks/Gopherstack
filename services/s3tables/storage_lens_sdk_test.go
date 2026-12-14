package s3tables_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	s3tablessdk "github.com/aws/aws-sdk-go-v2/service/s3tables"
	"github.com/aws/aws-sdk-go-v2/service/s3tables/types"
	smithy "github.com/aws/smithy-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/s3tables"
)

func newLensClient(t *testing.T) *s3tablessdk.Client {
	t.Helper()

	return newTestS3TablesClient(t, s3tables.NewHandler(s3tables.NewInMemoryBackend("123456789012", rtTestRegion)))
}

func lensErrCode(t *testing.T, err error) string {
	t.Helper()

	var ae smithy.APIError
	require.ErrorAs(t, err, &ae)

	return ae.ErrorCode()
}

func lensConfig(id string) *types.StorageLensConfiguration {
	return &types.StorageLensConfiguration{
		Id:        aws.String(id),
		IsEnabled: aws.Bool(true),
		AdvancedMetricsCategories: []types.StorageLensMetricsCategoryType{
			types.StorageLensMetricsCategoryTypeActivityMetrics,
		},
		Include: &types.StorageLensScope{Regions: []string{"us-east-1"}},
		DataExport: &types.StorageLensDataExport{
			CloudWatchMetrics: &types.StorageLensConfigurationItem{IsEnabled: aws.Bool(true)},
			S3BucketDestination: &types.S3BucketDestination{
				AccountId:           aws.String("123456789012"),
				Arn:                 aws.String("arn:aws:s3:::lens-out"),
				Format:              types.StorageLensOutputFormatParquet,
				OutputSchemaVersion: types.StorageLensOutputSchemaVersionV1,
				Prefix:              aws.String("lens/"),
				Encryption:          &types.EncryptionConfiguration{SseAlgorithm: types.SSEAlgorithmAes256},
			},
		},
	}
}

func TestStorageLensConfigurations(t *testing.T) {
	t.Parallel()

	t.Run("lifecycle", func(t *testing.T) {
		t.Parallel()

		c := newLensClient(t)
		put, err := c.PutStorageLensConfiguration(t.Context(), &s3tablessdk.PutStorageLensConfigurationInput{
			StorageLensId:            aws.String("lens-a"),
			StorageLensConfiguration: lensConfig("lens-a"),
			Tags:                     map[string]string{"team": "data"},
		})
		require.NoError(t, err)
		lensARN := aws.ToString(put.Arn)
		assert.Contains(t, lensARN, ":storage-lens/lens-a")

		got, err := c.GetStorageLensConfiguration(t.Context(), &s3tablessdk.GetStorageLensConfigurationInput{
			StorageLensId: aws.String("lens-a"),
		})
		require.NoError(t, err)
		cfg := got.StorageLensConfiguration
		assert.Equal(t, lensARN, aws.ToString(cfg.StorageLensArn))
		assert.True(t, aws.ToBool(cfg.IsEnabled))
		assert.Equal(t, []string{"us-east-1"}, cfg.Include.Regions)
		assert.Nil(t, cfg.Exclude)
		assert.Equal(t, types.StorageLensOutputFormatParquet, cfg.DataExport.S3BucketDestination.Format)
		assert.Equal(t, "lens/", aws.ToString(cfg.DataExport.S3BucketDestination.Prefix))

		tags, err := c.ListTagsForResource(t.Context(), &s3tablessdk.ListTagsForResourceInput{ResourceArn: put.Arn})
		require.NoError(t, err)
		assert.Equal(t, map[string]string{"team": "data"}, tags.Tags)

		replaced := lensConfig("lens-a")
		replaced.IsEnabled = aws.Bool(false)
		_, err = c.PutStorageLensConfiguration(t.Context(), &s3tablessdk.PutStorageLensConfigurationInput{
			StorageLensId: aws.String("lens-a"), StorageLensConfiguration: replaced,
		})
		require.NoError(t, err)
		tags, err = c.ListTagsForResource(t.Context(), &s3tablessdk.ListTagsForResourceInput{ResourceArn: put.Arn})
		require.NoError(t, err)
		assert.Equal(t, map[string]string{"team": "data"}, tags.Tags, "omitted tags leave existing tags")

		_, err = c.PutStorageLensConfiguration(t.Context(), &s3tablessdk.PutStorageLensConfigurationInput{
			StorageLensId: aws.String("lens-a"), StorageLensConfiguration: replaced, Tags: map[string]string{},
		})
		require.NoError(t, err)
		tags, err = c.ListTagsForResource(t.Context(), &s3tablessdk.ListTagsForResourceInput{ResourceArn: put.Arn})
		require.NoError(t, err)
		assert.Empty(t, tags.Tags, "empty tags map removes all tags")

		_, err = c.DeleteStorageLensConfiguration(t.Context(), &s3tablessdk.DeleteStorageLensConfigurationInput{
			StorageLensId: aws.String("lens-a"),
		})
		require.NoError(t, err)
		_, err = c.GetStorageLensConfiguration(t.Context(), &s3tablessdk.GetStorageLensConfigurationInput{
			StorageLensId: aws.String("lens-a"),
		})
		assert.Equal(t, "NotFoundException", lensErrCode(t, err))
		_, err = c.DeleteStorageLensConfiguration(t.Context(), &s3tablessdk.DeleteStorageLensConfigurationInput{
			StorageLensId: aws.String("lens-a"),
		})
		assert.Equal(t, "NotFoundException", lensErrCode(t, err))
	})

	t.Run("list", func(t *testing.T) {
		t.Parallel()

		c := newLensClient(t)
		for _, id := range []string{"b", "a", "c"} {
			_, err := c.PutStorageLensConfiguration(t.Context(), &s3tablessdk.PutStorageLensConfigurationInput{
				StorageLensId: aws.String(id), StorageLensConfiguration: lensConfig(id),
			})
			require.NoError(t, err)
		}
		out, err := c.ListStorageLensConfigurations(t.Context(), &s3tablessdk.ListStorageLensConfigurationsInput{})
		require.NoError(t, err)
		require.Len(t, out.StorageLensConfigurations, 3)
		assert.Equal(t, "a", aws.ToString(out.StorageLensConfigurations[0].Id))
		assert.Equal(t, rtTestRegion, aws.ToString(out.StorageLensConfigurations[0].HomeRegion))
		assert.True(t, aws.ToBool(out.StorageLensConfigurations[0].IsEnabled))
		assert.Nil(t, out.NextToken)
	})

	tests := []struct {
		mutate func(*s3tablessdk.PutStorageLensConfigurationInput)
		name   string
	}{
		{
			name:   "id mismatch",
			mutate: func(in *s3tablessdk.PutStorageLensConfigurationInput) { in.StorageLensId = aws.String("other") },
		},
		{name: "include and exclude", mutate: func(in *s3tablessdk.PutStorageLensConfigurationInput) {
			in.StorageLensConfiguration.Exclude = &types.StorageLensScope{Regions: []string{"eu-west-1"}}
		}},
		{name: "empty include", mutate: func(in *s3tablessdk.PutStorageLensConfigurationInput) {
			in.StorageLensConfiguration.Include = &types.StorageLensScope{}
		}},
		{name: "duplicate category", mutate: func(in *s3tablessdk.PutStorageLensConfigurationInput) {
			in.StorageLensConfiguration.AdvancedMetricsCategories = []types.StorageLensMetricsCategoryType{
				types.StorageLensMetricsCategoryTypeActivityMetrics,
				types.StorageLensMetricsCategoryTypeActivityMetrics,
			}
		}},
		{name: "empty export", mutate: func(in *s3tablessdk.PutStorageLensConfigurationInput) {
			in.StorageLensConfiguration.DataExport = &types.StorageLensDataExport{}
		}},
		{name: "kms without key", mutate: func(in *s3tablessdk.PutStorageLensConfigurationInput) {
			in.StorageLensConfiguration.DataExport.S3BucketDestination.Encryption = &types.EncryptionConfiguration{
				SseAlgorithm: types.SSEAlgorithmAwsKms,
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			in := &s3tablessdk.PutStorageLensConfigurationInput{
				StorageLensId: aws.String("lens-v"), StorageLensConfiguration: lensConfig("lens-v"),
			}
			tt.mutate(in)
			_, err := newLensClient(t).PutStorageLensConfiguration(t.Context(), in)
			assert.Equal(t, "BadRequestException", lensErrCode(t, err))
		})
	}
}

func TestTableBucketLogging(t *testing.T) {
	t.Parallel()

	enabled := &types.TableBucketLoggingStatus{LoggingEnabled: &types.LoggingEnabled{
		TargetBucket: aws.String("logs"),
		TargetPrefix: aws.String("tb/"),
		TargetObjectKeyFormat: &types.TargetObjectKeyFormat{
			PartitionedPrefix: &types.PartitionedPrefix{PartitionDateSource: types.PartitionDateSourceEventTime},
		},
	}}

	t.Run("lifecycle", func(t *testing.T) {
		t.Parallel()

		c := newLensClient(t)
		tb, err := c.CreateTableBucket(t.Context(), &s3tablessdk.CreateTableBucketInput{Name: aws.String("logbkt")})
		require.NoError(t, err)

		got, err := c.GetTableBucketLogging(
			t.Context(),
			&s3tablessdk.GetTableBucketLoggingInput{TableBucketARN: tb.Arn},
		)
		require.NoError(t, err)
		require.NotNil(t, got.TableBucketLoggingStatus)
		assert.Nil(t, got.TableBucketLoggingStatus.LoggingEnabled)

		_, err = c.PutTableBucketLogging(t.Context(), &s3tablessdk.PutTableBucketLoggingInput{
			TableBucketARN: tb.Arn, TableBucketLoggingStatus: enabled,
		})
		require.NoError(t, err)
		got, err = c.GetTableBucketLogging(t.Context(), &s3tablessdk.GetTableBucketLoggingInput{TableBucketARN: tb.Arn})
		require.NoError(t, err)
		le := got.TableBucketLoggingStatus.LoggingEnabled
		require.NotNil(t, le)
		assert.Equal(t, "logs", aws.ToString(le.TargetBucket))
		assert.Equal(t, "tb/", aws.ToString(le.TargetPrefix))
		assert.Equal(
			t,
			types.PartitionDateSourceEventTime,
			le.TargetObjectKeyFormat.PartitionedPrefix.PartitionDateSource,
		)

		_, err = c.PutTableBucketLogging(t.Context(), &s3tablessdk.PutTableBucketLoggingInput{
			TableBucketARN: tb.Arn, TableBucketLoggingStatus: &types.TableBucketLoggingStatus{},
		})
		require.NoError(t, err)
		got, err = c.GetTableBucketLogging(t.Context(), &s3tablessdk.GetTableBucketLoggingInput{TableBucketARN: tb.Arn})
		require.NoError(t, err)
		assert.Nil(t, got.TableBucketLoggingStatus.LoggingEnabled)
	})

	t.Run("not found", func(t *testing.T) {
		t.Parallel()

		c := newLensClient(t)
		missing := aws.String("arn:aws:s3tables:us-east-1:123456789012:bucket/nope")
		_, err := c.GetTableBucketLogging(t.Context(), &s3tablessdk.GetTableBucketLoggingInput{TableBucketARN: missing})
		assert.Equal(t, "NotFoundException", lensErrCode(t, err))
		_, err = c.PutTableBucketLogging(t.Context(), &s3tablessdk.PutTableBucketLoggingInput{
			TableBucketARN: missing, TableBucketLoggingStatus: enabled,
		})
		assert.Equal(t, "NotFoundException", lensErrCode(t, err))
	})

	t.Run("bucket deletion drops logging", func(t *testing.T) {
		t.Parallel()

		backend := s3tables.NewInMemoryBackend("123456789012", rtTestRegion)
		c := newTestS3TablesClient(t, s3tables.NewHandler(backend))
		tb, err := c.CreateTableBucket(t.Context(), &s3tablessdk.CreateTableBucketInput{Name: aws.String("logbkt")})
		require.NoError(t, err)
		_, err = c.PutTableBucketLogging(t.Context(), &s3tablessdk.PutTableBucketLoggingInput{
			TableBucketARN: tb.Arn, TableBucketLoggingStatus: enabled,
		})
		require.NoError(t, err)
		_, err = c.DeleteTableBucket(t.Context(), &s3tablessdk.DeleteTableBucketInput{TableBucketARN: tb.Arn})
		require.NoError(t, err)
		tb, err = c.CreateTableBucket(t.Context(), &s3tablessdk.CreateTableBucketInput{Name: aws.String("logbkt")})
		require.NoError(t, err)
		got, err := c.GetTableBucketLogging(
			t.Context(),
			&s3tablessdk.GetTableBucketLoggingInput{TableBucketARN: tb.Arn},
		)
		require.NoError(t, err)
		assert.Nil(t, got.TableBucketLoggingStatus.LoggingEnabled)
	})
}

func TestStorageLensAndLoggingPersistence(t *testing.T) {
	t.Parallel()

	src := s3tables.NewInMemoryBackend("123456789012", rtTestRegion)
	c := newTestS3TablesClient(t, s3tables.NewHandler(src))
	tb, err := c.CreateTableBucket(t.Context(), &s3tablessdk.CreateTableBucketInput{Name: aws.String("persist")})
	require.NoError(t, err)
	_, err = c.PutTableBucketLogging(t.Context(), &s3tablessdk.PutTableBucketLoggingInput{
		TableBucketARN: tb.Arn,
		TableBucketLoggingStatus: &types.TableBucketLoggingStatus{LoggingEnabled: &types.LoggingEnabled{
			TargetBucket: aws.String("logs"), TargetPrefix: aws.String("p/"),
			TargetObjectKeyFormat: &types.TargetObjectKeyFormat{
				PartitionedPrefix: &types.PartitionedPrefix{PartitionDateSource: types.PartitionDateSourceDeliveryTime},
			},
		}},
	})
	require.NoError(t, err)
	_, err = c.PutStorageLensConfiguration(t.Context(), &s3tablessdk.PutStorageLensConfigurationInput{
		StorageLensId: aws.String("lens-p"), StorageLensConfiguration: lensConfig("lens-p"),
	})
	require.NoError(t, err)

	dst := s3tables.NewInMemoryBackend("123456789012", rtTestRegion)
	require.NoError(t, dst.Restore(t.Context(), src.Snapshot(t.Context())))
	c2 := newTestS3TablesClient(t, s3tables.NewHandler(dst))

	log, err := c2.GetTableBucketLogging(t.Context(), &s3tablessdk.GetTableBucketLoggingInput{TableBucketARN: tb.Arn})
	require.NoError(t, err)
	assert.Equal(t, "logs", aws.ToString(log.TableBucketLoggingStatus.LoggingEnabled.TargetBucket))
	lens, err := c2.GetStorageLensConfiguration(t.Context(), &s3tablessdk.GetStorageLensConfigurationInput{
		StorageLensId: aws.String("lens-p"),
	})
	require.NoError(t, err)
	assert.Equal(t, "lens-p", aws.ToString(lens.StorageLensConfiguration.Id))
}
