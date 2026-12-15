package integration_test

import (
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	kinesisanalyticsv2svc "github.com/aws/aws-sdk-go-v2/service/kinesisanalyticsv2"
	kav2types "github.com/aws/aws-sdk-go-v2/service/kinesisanalyticsv2/types"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIntegration_KinesisAnalyticsV2_EnhancedSnapshots(t *testing.T) {
	t.Parallel()

	client := createKinesisAnalyticsV2SDKClient(t)
	s3Client := createS3Client(t)
	ctx := t.Context()
	app := "integ-snap-" + uuid.NewString()[:8]
	live := "live-" + uuid.NewString()[:8]
	bucket := "kav2-snap-" + uuid.NewString()[:8]
	roleARN := "arn:aws:iam::000000000000:role/snapshot-role"
	bucketARN := "arn:aws:s3:::" + bucket

	_, err := s3Client.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: aws.String(bucket)})
	require.NoError(t, err)

	_, err = client.CreateApplication(ctx, &kinesisanalyticsv2svc.CreateApplicationInput{
		ApplicationName:      aws.String(app),
		RuntimeEnvironment:   kav2types.RuntimeEnvironmentFlink120,
		ServiceExecutionRole: aws.String(roleARN),
		ApplicationConfiguration: &kav2types.ApplicationConfiguration{
			ApplicationSnapshotConfiguration: &kav2types.ApplicationSnapshotConfiguration{
				SnapshotsEnabled: aws.Bool(true), SnapshotMode: kav2types.SnapshotModeEnhancedSnapshots,
			},
		},
	})
	require.NoError(t, err)

	_, err = client.StartApplication(
		ctx,
		&kinesisanalyticsv2svc.StartApplicationInput{ApplicationName: aws.String(app)},
	)
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		d, dErr := client.DescribeApplication(
			ctx, &kinesisanalyticsv2svc.DescribeApplicationInput{ApplicationName: aws.String(app)},
		)

		return dErr == nil && d.ApplicationDetail.ApplicationStatus == kav2types.ApplicationStatusRunning
	}, 30*time.Second, 200*time.Millisecond, "application should be RUNNING")

	_, err = client.CreateSnapshot(ctx, &kinesisanalyticsv2svc.CreateSnapshotInput{
		ApplicationName: aws.String(app), SnapshotName: aws.String(live),
	})
	require.NoError(t, err)

	var created time.Time

	require.Eventually(t, func() bool {
		d, dErr := client.DescribeSnapshot(
			ctx,
			&kinesisanalyticsv2svc.DescribeSnapshotInput{SnapshotName: aws.String(live)},
		)
		if dErr != nil || d.SnapshotInfoDetails.SnapshotStatus != kav2types.SnapshotStatusReady {
			return false
		}

		created = aws.ToTime(d.SnapshotInfoDetails.SnapshotCreationTimestamp)

		return true
	}, 30*time.Second, 200*time.Millisecond, "created snapshot should become READY")

	exp, err := client.ExportSnapshot(ctx, &kinesisanalyticsv2svc.ExportSnapshotInput{
		SnapshotName: aws.String(live),
		ExportDestinationConfiguration: &kav2types.ExportDestinationConfiguration{
			DestinationType: kav2types.StorageLocationTypeS3,
			ExportRoleArn:   aws.String(roleARN),
			DestinationS3PrefixLocation: &kav2types.S3PrefixLocation{
				BucketARN: aws.String(bucketARN), KeyPrefix: aws.String("out/"),
			},
		},
	})
	require.NoError(t, err)

	var exportedPrefix string

	require.Eventually(t, func() bool {
		d, dErr := client.DescribeSnapshotOperation(ctx, &kinesisanalyticsv2svc.DescribeSnapshotOperationInput{
			SnapshotName: aws.String(live), SnapshotOperationId: exp.SnapshotOperationId,
		})
		if dErr != nil ||
			d.SnapshotOperationInfoDetails.SnapshotOperationStatus != kav2types.SnapshotOperationStatusSuccessful {
			return false
		}

		exportedPrefix = aws.ToString(
			d.SnapshotOperationInfoDetails.SnapshotDestinationLocationDescription.S3PrefixLocation.ExportedPrefix)

		return true
	}, 30*time.Second, 200*time.Millisecond, "export should finish")

	listed, err := s3Client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
		Bucket: aws.String(bucket), Prefix: aws.String(exportedPrefix),
	})
	require.NoError(t, err)

	keys := make([]string, 0, len(listed.Contents))
	for _, o := range listed.Contents {
		keys = append(keys, aws.ToString(o.Key))
	}

	assert.ElementsMatch(t, []string{exportedPrefix + "_metadata", exportedPrefix + "state"}, keys)

	desc, err := client.DescribeSnapshot(
		ctx,
		&kinesisanalyticsv2svc.DescribeSnapshotInput{SnapshotName: aws.String(live)},
	)
	require.NoError(t, err)
	assert.Positive(t, desc.SnapshotInfoDetails.SnapshotSizeInBytes)

	importFrom := func(name, prefix string) {
		t.Helper()

		_, iErr := client.ImportSnapshot(ctx, &kinesisanalyticsv2svc.ImportSnapshotInput{
			SnapshotName: aws.String(name),
			ImportSourceConfiguration: &kav2types.ImportSourceConfiguration{
				ImportRoleArn: aws.String(roleARN),
				SourceType:    kav2types.StorageLocationTypeS3,
				SourceS3PrefixLocation: &kav2types.S3PrefixLocation{
					BucketARN: aws.String(bucketARN), KeyPrefix: aws.String(prefix),
				},
			},
		})
		require.NoError(t, iErr)
	}

	waitStatus := func(name string, want kav2types.SnapshotStatus) *kav2types.SnapshotInfoDetails {
		t.Helper()

		var got *kav2types.SnapshotInfoDetails

		require.Eventually(t, func() bool {
			d, dErr := client.DescribeSnapshot(
				ctx,
				&kinesisanalyticsv2svc.DescribeSnapshotInput{SnapshotName: aws.String(name)},
			)
			if dErr != nil || d.SnapshotInfoDetails.SnapshotStatus != want {
				return false
			}

			got = d.SnapshotInfoDetails

			return true
		}, 30*time.Second, 200*time.Millisecond, "snapshot %s should reach %s", name, want)

		return got
	}

	reimported := "re-" + uuid.NewString()[:8]
	importFrom(reimported, exportedPrefix)

	ready := waitStatus(reimported, kav2types.SnapshotStatusReady)
	assert.Equal(t, desc.SnapshotInfoDetails.SnapshotSizeInBytes, ready.SnapshotSizeInBytes)

	failing := "empty-" + uuid.NewString()[:8]
	importFrom(failing, "no-such-prefix/")
	waitStatus(failing, kav2types.SnapshotStatusFailed)

	ops, err := client.ListSnapshotOperations(ctx, &kinesisanalyticsv2svc.ListSnapshotOperationsInput{
		SnapshotName: aws.String(failing),
	})
	require.NoError(t, err)
	require.Len(t, ops.SnapshotOperationInfoList, 1)

	failedOp, err := client.DescribeSnapshotOperation(ctx, &kinesisanalyticsv2svc.DescribeSnapshotOperationInput{
		SnapshotName: aws.String(failing), SnapshotOperationId: ops.SnapshotOperationInfoList[0].SnapshotOperationId,
	})
	require.NoError(t, err)
	assert.Equal(
		t,
		kav2types.SnapshotOperationStatusFailed,
		failedOp.SnapshotOperationInfoDetails.SnapshotOperationStatus,
	)
	require.NotNil(t, failedOp.SnapshotOperationInfoDetails.SnapshotOperationFailureDetails)
	assert.NotEmpty(t, aws.ToString(
		failedOp.SnapshotOperationInfoDetails.SnapshotOperationFailureDetails.ErrorInfo.ErrorCode))

	missing, err := client.ExportSnapshot(ctx, &kinesisanalyticsv2svc.ExportSnapshotInput{
		SnapshotName: aws.String(live),
		ExportDestinationConfiguration: &kav2types.ExportDestinationConfiguration{
			DestinationType: kav2types.StorageLocationTypeS3,
			ExportRoleArn:   aws.String(roleARN),
			DestinationS3PrefixLocation: &kav2types.S3PrefixLocation{
				BucketARN: aws.String("arn:aws:s3:::" + bucket + "-absent"), KeyPrefix: aws.String("out/"),
			},
		},
	})
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		d, dErr := client.DescribeSnapshotOperation(ctx, &kinesisanalyticsv2svc.DescribeSnapshotOperationInput{
			SnapshotName: aws.String(live), SnapshotOperationId: missing.SnapshotOperationId,
		})

		return dErr == nil &&
			d.SnapshotOperationInfoDetails.SnapshotOperationStatus == kav2types.SnapshotOperationStatusFailed
	}, 30*time.Second, 200*time.Millisecond, "export to a missing bucket should fail")

	_, err = client.DeleteSnapshot(ctx, &kinesisanalyticsv2svc.DeleteSnapshotInput{
		SnapshotName: aws.String(live), SnapshotCreationTimestamp: aws.Time(created),
	})
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		_, dErr := client.DescribeSnapshot(
			ctx,
			&kinesisanalyticsv2svc.DescribeSnapshotInput{SnapshotName: aws.String(live)},
		)

		return dErr != nil
	}, 30*time.Second, 200*time.Millisecond, "deleted snapshot should disappear")
}
