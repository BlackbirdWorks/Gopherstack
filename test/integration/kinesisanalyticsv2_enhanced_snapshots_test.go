package integration_test

import (
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	kinesisanalyticsv2svc "github.com/aws/aws-sdk-go-v2/service/kinesisanalyticsv2"
	kav2types "github.com/aws/aws-sdk-go-v2/service/kinesisanalyticsv2/types"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIntegration_KinesisAnalyticsV2_EnhancedSnapshots(t *testing.T) {
	t.Parallel()

	client := createKinesisAnalyticsV2SDKClient(t)
	ctx := t.Context()
	app := "integ-snap-" + uuid.NewString()[:8]
	snap := "imp-" + uuid.NewString()[:8]
	roleARN := "arn:aws:iam::000000000000:role/snapshot-role"
	bucketARN := "arn:aws:s3:::snapshot-bucket"

	_, err := client.CreateApplication(ctx, &kinesisanalyticsv2svc.CreateApplicationInput{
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

	imported, err := client.ImportSnapshot(ctx, &kinesisanalyticsv2svc.ImportSnapshotInput{
		SnapshotName: aws.String(snap),
		ImportSourceConfiguration: &kav2types.ImportSourceConfiguration{
			ImportRoleArn: aws.String(roleARN),
			SourceType:    kav2types.StorageLocationTypeS3,
			SourceS3PrefixLocation: &kav2types.S3PrefixLocation{
				BucketARN: aws.String(bucketARN), KeyPrefix: aws.String("in/"),
			},
		},
	})
	require.NoError(t, err)
	assert.NotEmpty(t, aws.ToString(imported.SnapshotArn))

	var created time.Time

	require.Eventually(t, func() bool {
		d, dErr := client.DescribeSnapshot(
			ctx,
			&kinesisanalyticsv2svc.DescribeSnapshotInput{SnapshotName: aws.String(snap)},
		)
		if dErr != nil || d.SnapshotInfoDetails.SnapshotStatus != kav2types.SnapshotStatusReady {
			return false
		}

		created = aws.ToTime(d.SnapshotInfoDetails.SnapshotCreationTimestamp)

		return true
	}, 30*time.Second, 200*time.Millisecond, "imported snapshot should become READY")

	listed, err := client.ListSnapshots(ctx, &kinesisanalyticsv2svc.ListSnapshotsInput{})
	require.NoError(t, err)

	var seen bool

	for _, s := range listed.SnapshotInfoList {
		seen = seen || aws.ToString(s.SnapshotName) == snap
	}

	assert.True(t, seen, "ListSnapshots should include the imported snapshot")

	exp, err := client.ExportSnapshot(ctx, &kinesisanalyticsv2svc.ExportSnapshotInput{
		SnapshotName: aws.String(snap),
		ExportDestinationConfiguration: &kav2types.ExportDestinationConfiguration{
			DestinationType: kav2types.StorageLocationTypeS3,
			ExportRoleArn:   aws.String(roleARN),
			DestinationS3PrefixLocation: &kav2types.S3PrefixLocation{
				BucketARN: aws.String(bucketARN), KeyPrefix: aws.String("out/"),
			},
		},
	})
	require.NoError(t, err)

	op, err := client.DescribeSnapshotOperation(ctx, &kinesisanalyticsv2svc.DescribeSnapshotOperationInput{
		SnapshotName: aws.String(snap), SnapshotOperationId: exp.SnapshotOperationId,
	})
	require.NoError(t, err)
	assert.Equal(t, kav2types.SnapshotOperationExportSnapshot, op.SnapshotOperationInfoDetails.SnapshotOperation)

	ops, err := client.ListSnapshotOperations(
		ctx,
		&kinesisanalyticsv2svc.ListSnapshotOperationsInput{SnapshotName: aws.String(snap)},
	)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, len(ops.SnapshotOperationInfoList), 2)

	require.Eventually(t, func() bool {
		d, dErr := client.DescribeSnapshotOperation(ctx, &kinesisanalyticsv2svc.DescribeSnapshotOperationInput{
			SnapshotName: aws.String(snap), SnapshotOperationId: exp.SnapshotOperationId,
		})

		return dErr == nil &&
			d.SnapshotOperationInfoDetails.SnapshotOperationStatus == kav2types.SnapshotOperationStatusSuccessful
	}, 30*time.Second, 200*time.Millisecond, "export should finish")

	_, err = client.DeleteSnapshot(ctx, &kinesisanalyticsv2svc.DeleteSnapshotInput{
		SnapshotName: aws.String(snap), SnapshotCreationTimestamp: aws.Time(created),
	})
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		_, dErr := client.DescribeSnapshot(
			ctx,
			&kinesisanalyticsv2svc.DescribeSnapshotInput{SnapshotName: aws.String(snap)},
		)

		return dErr != nil
	}, 30*time.Second, 200*time.Millisecond, "deleted snapshot should disappear")

	started, err := client.StartApplication(
		ctx,
		&kinesisanalyticsv2svc.StartApplicationInput{ApplicationName: aws.String(app)},
	)
	require.NoError(t, err)
	_ = started

	require.Eventually(t, func() bool {
		d, dErr := client.DescribeApplication(
			ctx,
			&kinesisanalyticsv2svc.DescribeApplicationInput{ApplicationName: aws.String(app)},
		)

		return dErr == nil && d.ApplicationDetail.ApplicationStatus == kav2types.ApplicationStatusRunning
	}, 30*time.Second, 200*time.Millisecond, "application should be RUNNING")

	live := "live-" + uuid.NewString()[:8]
	_, err = client.CreateSnapshot(ctx, &kinesisanalyticsv2svc.CreateSnapshotInput{
		ApplicationName: aws.String(app), SnapshotName: aws.String(live),
	})
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		d, dErr := client.DescribeSnapshot(
			ctx,
			&kinesisanalyticsv2svc.DescribeSnapshotInput{SnapshotName: aws.String(live)},
		)

		return dErr == nil && d.SnapshotInfoDetails.SnapshotStatus == kav2types.SnapshotStatusReady
	}, 30*time.Second, 200*time.Millisecond, "created snapshot should become READY")
}
