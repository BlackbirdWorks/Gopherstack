package kinesisanalyticsv2_test

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	kinesisanalyticsv2sdk "github.com/aws/aws-sdk-go-v2/service/kinesisanalyticsv2"
	kav2types "github.com/aws/aws-sdk-go-v2/service/kinesisanalyticsv2/types"
	"github.com/aws/smithy-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/sdktest"
	"github.com/blackbirdworks/gopherstack/services/kinesisanalyticsv2"
)

const (
	enhancedDelay  = 10 * time.Second
	testBucketARN  = "arn:aws:s3:::snapshot-bucket"
	testRoleARN    = "arn:aws:iam::000000000000:role/snapshot-role"
	testKeyPrefix  = "exports/"
	enhancedAppRun = "enhanced-app"
)

func newEnhancedClient(
	t *testing.T, delay time.Duration,
) (*kinesisanalyticsv2.InMemoryBackend, *kinesisanalyticsv2sdk.Client) {
	t.Helper()

	backend := kinesisanalyticsv2.NewInMemoryBackend(kav2RTAccountID, kav2RTRegion)
	backend.SetLifecycleDelay(delay)

	store := wireEnhancedS3(t, backend)
	putSnapshotArtifact(t, store, "in/")

	return backend, newEnhancedSDK(t, backend)
}

func newEnhancedSDK(t *testing.T, backend *kinesisanalyticsv2.InMemoryBackend) *kinesisanalyticsv2sdk.Client {
	t.Helper()

	return kinesisanalyticsv2sdk.NewFromConfig(aws.Config{
		Region:       kav2RTRegion,
		Credentials:  credentials.NewStaticCredentialsProvider("test", "test", ""),
		HTTPClient:   sdktest.ServeInMemory(t, kinesisanalyticsv2.NewHandler(backend)),
		BaseEndpoint: aws.String(sdktest.InMemoryEndpoint),
	})
}

func startEnhancedApp(
	t *testing.T, client *kinesisanalyticsv2sdk.Client, runtime kav2types.RuntimeEnvironment,
	mode kav2types.SnapshotMode, start bool,
) {
	t.Helper()

	_, err := client.CreateApplication(t.Context(), &kinesisanalyticsv2sdk.CreateApplicationInput{
		ApplicationName:      aws.String(enhancedAppRun),
		RuntimeEnvironment:   runtime,
		ServiceExecutionRole: aws.String(testRoleARN),
		ApplicationConfiguration: &kav2types.ApplicationConfiguration{
			ApplicationSnapshotConfiguration: &kav2types.ApplicationSnapshotConfiguration{
				SnapshotsEnabled: aws.Bool(true), SnapshotMode: mode,
			},
		},
	})
	require.NoError(t, err)

	if start {
		_, err = client.StartApplication(t.Context(), &kinesisanalyticsv2sdk.StartApplicationInput{
			ApplicationName: aws.String(enhancedAppRun),
		})
		require.NoError(t, err)
	}
}

func apiCode(t *testing.T, err error) string {
	t.Helper()

	var ae smithy.APIError

	require.ErrorAs(t, err, &ae)

	return ae.ErrorCode()
}

func TestEnhancedSnapshotLifecycle(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		_, client := newEnhancedClient(t, enhancedDelay)
		ctx := t.Context()

		startEnhancedApp(t, client, kav2types.RuntimeEnvironmentFlink120,
			kav2types.SnapshotModeEnhancedSnapshots, true)
		time.Sleep(enhancedDelay)

		created, err := client.CreateSnapshot(ctx, &kinesisanalyticsv2sdk.CreateSnapshotInput{
			ApplicationName:     aws.String(enhancedAppRun),
			SnapshotName:        aws.String("snap-a"),
			SnapshotDescription: aws.String("first"),
			Tags:                []kav2types.Tag{{Key: aws.String("env"), Value: aws.String("dev")}},
		})
		require.NoError(t, err)
		assert.Equal(t, kav2types.SnapshotStatusCreating, created.SnapshotStatus)
		assert.Equal(t, kav2types.SnapshotOperationStatusInProgress, created.SnapshotOperationStatus)
		assert.Equal(
			t,
			"arn:aws:kinesisanalytics:us-east-1:000000000000:snapshot/snap-a",
			aws.ToString(created.SnapshotArn),
		)

		desc, err := client.DescribeSnapshot(
			ctx,
			&kinesisanalyticsv2sdk.DescribeSnapshotInput{SnapshotName: aws.String("snap-a")},
		)
		require.NoError(t, err)

		info := desc.SnapshotInfoDetails
		assert.Equal(t, kav2types.SnapshotStatusCreating, info.SnapshotStatus)
		assert.Equal(t, kav2types.SnapshotInitiatorUser, info.SnapshotInitiator)
		assert.Equal(t, kav2types.SnapshotInitiatorOperationCreateSnapshot, info.SnapshotInitiatorOperation)
		assert.Equal(t, kav2types.SnapshotFormatCanonical, info.SnapshotFormat)
		assert.Equal(t, kav2types.RuntimeEnvironmentFlink120, info.RuntimeEnvironment)
		assert.Equal(t, "first", aws.ToString(info.SnapshotDescription))
		assert.Equal(
			t,
			enhancedAppRun,
			aws.ToString(info.SnapshotSourceDescription.SourceApplicationDescription.ApplicationName),
		)
		assert.Equal(t, kav2types.KeyTypeAwsOwnedKey, info.SnapshotEncryptionConfigurationDescription.KeyType)

		_, err = client.CreateSnapshot(ctx, &kinesisanalyticsv2sdk.CreateSnapshotInput{
			ApplicationName: aws.String(enhancedAppRun), SnapshotName: aws.String("snap-b"),
		})
		require.Error(t, err)
		assert.Equal(t, "LimitExceededException", apiCode(t, err))

		time.Sleep(enhancedDelay)

		desc, err = client.DescribeSnapshot(
			ctx,
			&kinesisanalyticsv2sdk.DescribeSnapshotInput{SnapshotName: aws.String("snap-a")},
		)
		require.NoError(t, err)
		assert.Equal(t, kav2types.SnapshotStatusReady, desc.SnapshotInfoDetails.SnapshotStatus)

		op, err := client.DescribeSnapshotOperation(ctx, &kinesisanalyticsv2sdk.DescribeSnapshotOperationInput{
			SnapshotName: aws.String("snap-a"), SnapshotOperationId: created.SnapshotOperationId,
		})
		require.NoError(t, err)
		assert.Equal(
			t,
			kav2types.SnapshotOperationStatusSuccessful,
			op.SnapshotOperationInfoDetails.SnapshotOperationStatus,
		)
		assert.Equal(t, kav2types.SnapshotOperationCreateSnapshot, op.SnapshotOperationInfoDetails.SnapshotOperation)
		assert.NotNil(t, op.SnapshotOperationInfoDetails.EndTime)

		tags, err := client.ListTagsForResource(
			ctx,
			&kinesisanalyticsv2sdk.ListTagsForResourceInput{ResourceARN: created.SnapshotArn},
		)
		require.NoError(t, err)
		require.Len(t, tags.Tags, 1)

		_, err = client.TagResource(ctx, &kinesisanalyticsv2sdk.TagResourceInput{
			ResourceARN: created.SnapshotArn, Tags: []kav2types.Tag{{Key: aws.String("k2"), Value: aws.String("v2")}},
		})
		require.NoError(t, err)

		_, err = client.UntagResource(ctx, &kinesisanalyticsv2sdk.UntagResourceInput{
			ResourceARN: created.SnapshotArn, TagKeys: []string{"env"},
		})
		require.NoError(t, err)

		tags, err = client.ListTagsForResource(
			ctx,
			&kinesisanalyticsv2sdk.ListTagsForResourceInput{ResourceARN: created.SnapshotArn},
		)
		require.NoError(t, err)
		require.Len(t, tags.Tags, 1)
		assert.Equal(t, "k2", aws.ToString(tags.Tags[0].Key))
	})
}

func TestEnhancedSnapshotCreateErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		runtime kav2types.RuntimeEnvironment
		mode    kav2types.SnapshotMode
		app     string
		snap    string
		code    string
		start   bool
	}{
		{
			name:    "legacy mode",
			runtime: kav2types.RuntimeEnvironmentFlink120,
			mode:    kav2types.SnapshotModeApplicationSnapshotsLegacy,
			start:   true,
			app:     enhancedAppRun,
			snap:    "s",
			code:    "UnsupportedOperationException",
		},
		{
			name:    "old flink",
			runtime: kav2types.RuntimeEnvironmentFlink118,
			mode:    kav2types.SnapshotModeEnhancedSnapshots,
			start:   true,
			app:     enhancedAppRun,
			snap:    "s",
			code:    "UnsupportedOperationException",
		},
		{
			name:    "not running",
			runtime: kav2types.RuntimeEnvironmentFlink120,
			mode:    kav2types.SnapshotModeEnhancedSnapshots,
			start:   false,
			app:     enhancedAppRun,
			snap:    "s",
			code:    "ResourceInUseException",
		},
		{
			name:    "missing app",
			runtime: kav2types.RuntimeEnvironmentFlink120,
			mode:    kav2types.SnapshotModeEnhancedSnapshots,
			start:   true,
			app:     "other-app",
			snap:    "s",
			code:    "ResourceNotFoundException",
		},
		{
			name:    "reserved name",
			runtime: kav2types.RuntimeEnvironmentFlink120,
			mode:    kav2types.SnapshotModeEnhancedSnapshots,
			start:   true,
			app:     enhancedAppRun,
			snap:    "SYSTEMSNAPSHOT-1",
			code:    "InvalidArgumentException",
		},
		{
			name:    "bad name",
			runtime: kav2types.RuntimeEnvironmentFlink120,
			mode:    kav2types.SnapshotModeEnhancedSnapshots,
			start:   true,
			app:     enhancedAppRun,
			snap:    "bad name!",
			code:    "InvalidArgumentException",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, client := newEnhancedClient(t, 0)
			startEnhancedApp(t, client, tt.runtime, tt.mode, tt.start)

			_, err := client.CreateSnapshot(t.Context(), &kinesisanalyticsv2sdk.CreateSnapshotInput{
				ApplicationName: aws.String(tt.app), SnapshotName: aws.String(tt.snap),
			})
			require.Error(t, err)
			assert.Equal(t, tt.code, apiCode(t, err))
		})
	}
}

func TestEnhancedSnapshotDuplicateName(t *testing.T) {
	t.Parallel()

	_, client := newEnhancedClient(t, 0)
	startEnhancedApp(t, client, kav2types.RuntimeEnvironmentFlink120,
		kav2types.SnapshotModeEnhancedSnapshots, true)

	in := &kinesisanalyticsv2sdk.CreateSnapshotInput{
		ApplicationName: aws.String(enhancedAppRun),
		SnapshotName:    aws.String("dup"),
	}
	_, err := client.CreateSnapshot(t.Context(), in)
	require.NoError(t, err)

	_, err = client.CreateSnapshot(t.Context(), in)
	require.Error(t, err)
	assert.Equal(t, "ResourceInUseException", apiCode(t, err))
}

func TestEnhancedSnapshotExportAndDelete(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		_, client := newEnhancedClient(t, enhancedDelay)
		ctx := t.Context()

		imported, err := client.ImportSnapshot(ctx, &kinesisanalyticsv2sdk.ImportSnapshotInput{
			SnapshotName: aws.String("imp"),
			ImportSourceConfiguration: &kav2types.ImportSourceConfiguration{
				ImportRoleArn: aws.String(testRoleARN),
				SourceType:    kav2types.StorageLocationTypeS3,
				SourceS3PrefixLocation: &kav2types.S3PrefixLocation{
					BucketARN: aws.String(testBucketARN),
					KeyPrefix: aws.String("in/"),
				},
			},
			DestinationEncryptionConfiguration: &kav2types.SnapshotEncryptionConfiguration{
				KeyType: kav2types.KeyTypeCustomerManagedKey, KeyId: aws.String("key-1"),
			},
		})
		require.NoError(t, err)
		assert.Equal(t, kav2types.SnapshotStatusCreating, imported.SnapshotStatus)

		_, err = client.ExportSnapshot(ctx, &kinesisanalyticsv2sdk.ExportSnapshotInput{
			SnapshotName:                   aws.String("imp"),
			ExportDestinationConfiguration: exportConfig(),
		})
		require.Error(t, err)
		assert.Equal(t, "ResourceInUseException", apiCode(t, err))

		time.Sleep(enhancedDelay)

		desc, err := client.DescribeSnapshot(
			ctx,
			&kinesisanalyticsv2sdk.DescribeSnapshotInput{SnapshotName: aws.String("imp")},
		)
		require.NoError(t, err)

		info := desc.SnapshotInfoDetails
		assert.Equal(t, kav2types.SnapshotStatusReady, info.SnapshotStatus)
		assert.Equal(t, kav2types.SnapshotInitiatorOperationImportSnapshot, info.SnapshotInitiatorOperation)
		assert.Equal(t, "in/", aws.ToString(info.SnapshotSourceDescription.S3PrefixLocation.KeyPrefix))
		assert.Equal(t, "key-1", aws.ToString(info.SnapshotEncryptionConfigurationDescription.KeyId))

		exp, err := client.ExportSnapshot(ctx, &kinesisanalyticsv2sdk.ExportSnapshotInput{
			SnapshotName:                   aws.String("imp"),
			ExportDestinationConfiguration: exportConfig(),
		})
		require.NoError(t, err)

		_, err = client.ExportSnapshot(ctx, &kinesisanalyticsv2sdk.ExportSnapshotInput{
			SnapshotName:                   aws.String("imp"),
			ExportDestinationConfiguration: exportConfig(),
		})
		require.Error(t, err)
		assert.Equal(t, "LimitExceededException", apiCode(t, err))

		del, err := client.DeleteSnapshot(ctx, &kinesisanalyticsv2sdk.DeleteSnapshotInput{
			SnapshotName: aws.String("imp"), SnapshotCreationTimestamp: info.SnapshotCreationTimestamp,
		})
		require.NoError(t, err)
		assert.Equal(t, kav2types.SnapshotStatusDeleting, del.SnapshotStatus)

		time.Sleep(enhancedDelay / 2)

		op, err := client.DescribeSnapshotOperation(ctx, &kinesisanalyticsv2sdk.DescribeSnapshotOperationInput{
			SnapshotName: aws.String("imp"), SnapshotOperationId: exp.SnapshotOperationId,
		})
		require.NoError(t, err)

		details := op.SnapshotOperationInfoDetails
		assert.Equal(t, kav2types.SnapshotOperationStatusInProgress, details.SnapshotOperationStatus)
		assert.Equal(t, "exports/imp/"+aws.ToString(exp.SnapshotOperationId)+"/",
			aws.ToString(details.SnapshotDestinationLocationDescription.S3PrefixLocation.ExportedPrefix))

		listed, err := client.ListSnapshotOperations(ctx, &kinesisanalyticsv2sdk.ListSnapshotOperationsInput{
			SnapshotName: aws.String("imp"), SnapshotOperation: kav2types.SnapshotOperationExportSnapshot,
		})
		require.NoError(t, err)
		require.Len(t, listed.SnapshotOperationInfoList, 1)

		time.Sleep(enhancedDelay)

		_, err = client.DescribeSnapshot(
			ctx,
			&kinesisanalyticsv2sdk.DescribeSnapshotInput{SnapshotName: aws.String("imp")},
		)
		require.Error(t, err)
		assert.Equal(t, "ResourceNotFoundException", apiCode(t, err))
	})
}

func exportConfig() *kav2types.ExportDestinationConfiguration {
	return &kav2types.ExportDestinationConfiguration{
		DestinationType: kav2types.StorageLocationTypeS3,
		ExportRoleArn:   aws.String(testRoleARN),
		DestinationS3PrefixLocation: &kav2types.S3PrefixLocation{
			BucketARN: aws.String(testBucketARN),
			KeyPrefix: aws.String(testKeyPrefix),
		},
	}
}

func TestEnhancedSnapshotDeleteAndImportErrors(t *testing.T) {
	t.Parallel()

	importIn := func(mut func(*kinesisanalyticsv2sdk.ImportSnapshotInput)) *kinesisanalyticsv2sdk.ImportSnapshotInput {
		in := &kinesisanalyticsv2sdk.ImportSnapshotInput{
			SnapshotName: aws.String("imp"),
			ImportSourceConfiguration: &kav2types.ImportSourceConfiguration{
				ImportRoleArn: aws.String(testRoleARN),
				SourceType:    kav2types.StorageLocationTypeS3,
				SourceS3PrefixLocation: &kav2types.S3PrefixLocation{
					BucketARN: aws.String(testBucketARN),
					KeyPrefix: aws.String("in/"),
				},
			},
		}
		mut(in)

		return in
	}

	tests := []struct {
		name string
		in   *kinesisanalyticsv2sdk.ImportSnapshotInput
		code string
	}{
		{"bad role", importIn(func(in *kinesisanalyticsv2sdk.ImportSnapshotInput) {
			in.ImportSourceConfiguration.ImportRoleArn = aws.String("nope")
		}), "InvalidArgumentException"},
		{"bad bucket", importIn(func(in *kinesisanalyticsv2sdk.ImportSnapshotInput) {
			in.ImportSourceConfiguration.SourceS3PrefixLocation.BucketARN = aws.String("nope")
		}), "InvalidArgumentException"},
		{"cmk without key", importIn(func(in *kinesisanalyticsv2sdk.ImportSnapshotInput) {
			in.DestinationEncryptionConfiguration = &kav2types.SnapshotEncryptionConfiguration{
				KeyType: kav2types.KeyTypeCustomerManagedKey,
			}
		}), "InvalidArgumentException"},
		{"reserved name", importIn(func(in *kinesisanalyticsv2sdk.ImportSnapshotInput) {
			in.SnapshotName = aws.String("SYSTEMSNAPSHOTx")
		}), "InvalidArgumentException"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, client := newEnhancedClient(t, 0)

			_, err := client.ImportSnapshot(t.Context(), tt.in)
			require.Error(t, err)
			assert.Equal(t, tt.code, apiCode(t, err))
		})
	}

	t.Run("delete wrong timestamp", func(t *testing.T) {
		t.Parallel()

		_, client := newEnhancedClient(t, 0)
		_, err := client.ImportSnapshot(t.Context(), importIn(func(*kinesisanalyticsv2sdk.ImportSnapshotInput) {}))
		require.NoError(t, err)

		_, err = client.DeleteSnapshot(t.Context(), &kinesisanalyticsv2sdk.DeleteSnapshotInput{
			SnapshotName: aws.String("imp"), SnapshotCreationTimestamp: aws.Time(time.Unix(1, 0)),
		})
		require.Error(t, err)
		assert.Equal(t, "InvalidArgumentException", apiCode(t, err))
	})

	t.Run("describe missing", func(t *testing.T) {
		t.Parallel()

		_, client := newEnhancedClient(t, 0)

		_, err := client.DescribeSnapshot(
			t.Context(),
			&kinesisanalyticsv2sdk.DescribeSnapshotInput{SnapshotName: aws.String("nope")},
		)
		require.Error(t, err)
		assert.Equal(t, "ResourceNotFoundException", apiCode(t, err))

		_, err = client.ListSnapshotOperations(
			t.Context(),
			&kinesisanalyticsv2sdk.ListSnapshotOperationsInput{SnapshotName: aws.String("nope")},
		)
		require.Error(t, err)
		assert.Equal(t, "ResourceNotFoundException", apiCode(t, err))
	})
}

func TestEnhancedSnapshotListFilters(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		_, client := newEnhancedClient(t, enhancedDelay)
		ctx := t.Context()

		startEnhancedApp(t, client, kav2types.RuntimeEnvironmentFlink120,
			kav2types.SnapshotModeEnhancedSnapshots, true)
		time.Sleep(enhancedDelay)

		for _, n := range []string{"s1", "s2", "s3"} {
			_, err := client.CreateSnapshot(ctx, &kinesisanalyticsv2sdk.CreateSnapshotInput{
				ApplicationName: aws.String(enhancedAppRun), SnapshotName: aws.String(n),
			})
			require.NoError(t, err)
			time.Sleep(enhancedDelay)
			time.Sleep(time.Second)
		}

		_, err := client.ImportSnapshot(ctx, &kinesisanalyticsv2sdk.ImportSnapshotInput{
			SnapshotName: aws.String("imp"),
			ImportSourceConfiguration: &kav2types.ImportSourceConfiguration{
				ImportRoleArn: aws.String(testRoleARN),
				SourceType:    kav2types.StorageLocationTypeS3,
				SourceS3PrefixLocation: &kav2types.S3PrefixLocation{
					BucketARN: aws.String(testBucketARN),
					KeyPrefix: aws.String("in/"),
				},
			},
		})
		require.NoError(t, err)

		names := func(in *kinesisanalyticsv2sdk.ListSnapshotsInput) []string {
			out, listErr := client.ListSnapshots(ctx, in)
			require.NoError(t, listErr)

			got := make([]string, 0, len(out.SnapshotInfoList))
			for _, s := range out.SnapshotInfoList {
				got = append(got, aws.ToString(s.SnapshotName))
			}

			return got
		}

		assert.Equal(t, []string{"imp", "s3", "s2", "s1"}, names(&kinesisanalyticsv2sdk.ListSnapshotsInput{}))
		assert.Equal(t, []string{"s3", "s2", "s1"},
			names(&kinesisanalyticsv2sdk.ListSnapshotsInput{SourceApplicationName: aws.String(enhancedAppRun)}))
		assert.Equal(
			t,
			[]string{"imp"},
			names(
				&kinesisanalyticsv2sdk.ListSnapshotsInput{
					SnapshotInitiatorOperation: kav2types.SnapshotInitiatorOperationImportSnapshot,
				},
			),
		)
		assert.Equal(
			t,
			[]string{"imp"},
			names(&kinesisanalyticsv2sdk.ListSnapshotsInput{SnapshotStatus: kav2types.SnapshotStatusCreating}),
		)

		page1, err := client.ListSnapshots(ctx, &kinesisanalyticsv2sdk.ListSnapshotsInput{Limit: aws.Int32(3)})
		require.NoError(t, err)
		require.Len(t, page1.SnapshotInfoList, 3)
		require.NotNil(t, page1.NextToken)

		page2, err := client.ListSnapshots(ctx, &kinesisanalyticsv2sdk.ListSnapshotsInput{NextToken: page1.NextToken})
		require.NoError(t, err)
		assert.Len(t, page2.SnapshotInfoList, 1)

		_, err = client.ListSnapshots(ctx, &kinesisanalyticsv2sdk.ListSnapshotsInput{
			SourceApplicationName: aws.String(enhancedAppRun), SnapshotStatus: kav2types.SnapshotStatusReady,
		})
		require.Error(t, err)
		assert.Equal(t, "InvalidArgumentException", apiCode(t, err))

		_, err = client.ListSnapshotOperations(ctx, &kinesisanalyticsv2sdk.ListSnapshotOperationsInput{
			SnapshotName:            aws.String("s1"),
			SnapshotOperation:       kav2types.SnapshotOperationCreateSnapshot,
			SnapshotOperationStatus: kav2types.SnapshotOperationStatusSuccessful,
		})
		require.Error(t, err)
		assert.Equal(t, "InvalidArgumentException", apiCode(t, err))
	})
}

func TestEnhancedSnapshotPersistence(t *testing.T) {
	t.Parallel()

	backend, client := newEnhancedClient(t, 0)
	startEnhancedApp(t, client, kav2types.RuntimeEnvironmentFlink120,
		kav2types.SnapshotModeEnhancedSnapshots, true)

	created, err := client.CreateSnapshot(t.Context(), &kinesisanalyticsv2sdk.CreateSnapshotInput{
		ApplicationName: aws.String(enhancedAppRun), SnapshotName: aws.String("persist"),
		Tags: []kav2types.Tag{{Key: aws.String("a"), Value: aws.String("b")}},
	})
	require.NoError(t, err)

	data := backend.Snapshot(t.Context())
	require.NotEmpty(t, data)

	restored, restoredClient := newEnhancedClient(t, 0)
	require.NoError(t, restored.Restore(t.Context(), data))

	desc, err := restoredClient.DescribeSnapshot(
		t.Context(),
		&kinesisanalyticsv2sdk.DescribeSnapshotInput{SnapshotName: aws.String("persist")},
	)
	require.NoError(t, err)
	assert.Equal(t, created.SnapshotArn, desc.SnapshotInfoDetails.SnapshotArn)

	ops, err := restoredClient.ListSnapshotOperations(
		t.Context(),
		&kinesisanalyticsv2sdk.ListSnapshotOperationsInput{SnapshotName: aws.String("persist")},
	)
	require.NoError(t, err)
	assert.Len(t, ops.SnapshotOperationInfoList, 1)

	tags, err := restoredClient.ListTagsForResource(
		t.Context(),
		&kinesisanalyticsv2sdk.ListTagsForResourceInput{ResourceARN: created.SnapshotArn},
	)
	require.NoError(t, err)
	assert.Len(t, tags.Tags, 1)
}

func TestSnapshotModeRoundTrip(t *testing.T) {
	t.Parallel()

	_, client := newEnhancedClient(t, 0)
	startEnhancedApp(t, client, kav2types.RuntimeEnvironmentFlink120,
		kav2types.SnapshotModeApplicationSnapshotsLegacy, false)

	mode := func() kav2types.SnapshotMode {
		out, err := client.DescribeApplication(t.Context(), &kinesisanalyticsv2sdk.DescribeApplicationInput{
			ApplicationName: aws.String(enhancedAppRun),
		})
		require.NoError(t, err)

		desc := out.ApplicationDetail.ApplicationConfigurationDescription

		return desc.ApplicationSnapshotConfigurationDescription.SnapshotMode
	}

	assert.Equal(t, kav2types.SnapshotModeApplicationSnapshotsLegacy, mode())

	_, err := client.UpdateApplication(t.Context(), &kinesisanalyticsv2sdk.UpdateApplicationInput{
		ApplicationName:             aws.String(enhancedAppRun),
		CurrentApplicationVersionId: aws.Int64(1),
		ApplicationConfigurationUpdate: &kav2types.ApplicationConfigurationUpdate{
			ApplicationSnapshotConfigurationUpdate: &kav2types.ApplicationSnapshotConfigurationUpdate{
				SnapshotsEnabledUpdate: aws.Bool(true), SnapshotModeUpdate: kav2types.SnapshotModeEnhancedSnapshots,
			},
		},
	})
	require.NoError(t, err)
	assert.Equal(t, kav2types.SnapshotModeEnhancedSnapshots, mode())
}
