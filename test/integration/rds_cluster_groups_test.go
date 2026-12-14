package integration_test

import (
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	rdssdk "github.com/aws/aws-sdk-go-v2/service/rds"
	rdstypes "github.com/aws/aws-sdk-go-v2/service/rds/types"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestIntegration_RDS_ClusterGroupLifecycle drives a DB cluster group with a member cluster,
// snapshot and restore through the real SDK.
func TestIntegration_RDS_ClusterGroupLifecycle(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	client := createRDSClient(t)
	suffix := uuid.NewString()[:8]
	groupID := "cg-" + suffix
	clusterID := "cgc-" + suffix
	restoredID := "cgr-" + suffix

	_, err := client.CreateDBCluster(ctx, &rdssdk.CreateDBClusterInput{
		DBClusterIdentifier:   aws.String(clusterID),
		Engine:                aws.String("aurora-mysql"),
		MasterUsername:        aws.String("admin"),
		MasterUserPassword:    aws.String("password123"),
		BackupRetentionPeriod: aws.Int32(7),
	})
	require.NoError(t, err, "CreateDBCluster should succeed")

	require.NoError(t, rdssdk.NewDBClusterAvailableWaiter(client, func(o *rdssdk.DBClusterAvailableWaiterOptions) {
		o.MinDelay = 100 * time.Millisecond
	}).Wait(ctx, &rdssdk.DescribeDBClustersInput{DBClusterIdentifier: aws.String(clusterID)}, 30*time.Second))

	group, err := client.CreateDBClusterGroup(ctx, &rdssdk.CreateDBClusterGroupInput{
		DBClusterGroupIdentifier: aws.String(groupID),
		Engine:                   aws.String("aurora-mysql"),
		Tags:                     []rdstypes.Tag{{Key: aws.String("suite"), Value: aws.String("integration")}},
	})
	require.NoError(t, err, "CreateDBClusterGroup should succeed")
	assert.Equal(t, rdstypes.DBClusterGroupStatusAvailable, group.DBClusterGroup.Status)

	_, err = client.AddDBClusterToDBClusterGroup(ctx, &rdssdk.AddDBClusterToDBClusterGroupInput{
		DBClusterGroupIdentifier: aws.String(groupID), DBClusterIdentifier: aws.String(clusterID),
	})
	require.NoError(t, err, "AddDBClusterToDBClusterGroup should succeed")

	snapID := "cgs-" + suffix
	_, err = client.CreateDBClusterGroupSnapshot(ctx, &rdssdk.CreateDBClusterGroupSnapshotInput{
		DBClusterGroupIdentifier: aws.String(groupID), DBClusterGroupSnapshotIdentifier: aws.String(snapID),
	})
	require.NoError(t, err, "CreateDBClusterGroupSnapshot should succeed")

	restored, err := client.RestoreDBClusterGroupFromSnapshot(ctx, &rdssdk.RestoreDBClusterGroupFromSnapshotInput{
		DBClusterGroupIdentifier:         aws.String(restoredID),
		DBClusterGroupSnapshotIdentifier: aws.String(snapID),
	})
	require.NoError(t, err, "RestoreDBClusterGroupFromSnapshot should succeed")
	assert.Len(t, restored.DBClusterGroup.DBClusterGroupMembers, 1)

	members, err := client.DescribeDBClusterGroupAutomatedBackupMembers(ctx,
		&rdssdk.DescribeDBClusterGroupAutomatedBackupMembersInput{
			DBClusterGroupIdentifier: aws.String(groupID), RestoreToTime: aws.Time(time.Now()),
		})
	require.NoError(t, err)
	assert.Len(t, members.DBClusterGroupAutomatedBackupMembers, 1)

	_, err = client.DeleteDBClusterGroup(ctx, &rdssdk.DeleteDBClusterGroupInput{
		DBClusterGroupIdentifier: aws.String(groupID),
	})
	require.Error(t, err, "a group with members cannot be deleted")

	for _, id := range []string{groupID, restoredID} {
		desc, descErr := client.DescribeDBClusterGroups(ctx, &rdssdk.DescribeDBClusterGroupsInput{
			DBClusterGroupIdentifier: aws.String(id),
		})
		require.NoError(t, descErr)
		require.Len(t, desc.DBClusterGroups, 1)
	}
}

// TestIntegration_RDS_CapacityReservationAndBranch drives a capacity reservation and an Aurora
// PostgreSQL branch through the real SDK.
func TestIntegration_RDS_CapacityReservationAndBranch(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	client := createRDSClient(t)
	suffix := uuid.NewString()[:8]

	res, err := client.CreateDBCapacityReservation(ctx, &rdssdk.CreateDBCapacityReservationInput{
		DBCapacityReservationName:   aws.String("res-" + suffix),
		DBInstanceClass:             aws.String("db.r6g.large"),
		Engine:                      aws.String("postgres"),
		AvailabilityZones:           []string{"us-east-1a"},
		CapacityPerAvailabilityZone: aws.Int32(2),
	})
	require.NoError(t, err, "CreateDBCapacityReservation should succeed")
	assert.Equal(t, rdstypes.DBCapacityReservationStateActive, res.DBCapacityReservation.State)

	cancelled, err := client.CancelDBCapacityReservation(ctx, &rdssdk.CancelDBCapacityReservationInput{
		DBCapacityReservationIdentifier: res.DBCapacityReservation.DBCapacityReservationIdentifier,
	})
	require.NoError(t, err, "CancelDBCapacityReservation should succeed")
	assert.Equal(t, rdstypes.DBCapacityReservationStateCancelled, cancelled.DBCapacityReservation.State)

	clusterID := "pg-" + suffix
	_, err = client.CreateDBCluster(ctx, &rdssdk.CreateDBClusterInput{
		DBClusterIdentifier: aws.String(clusterID),
		Engine:              aws.String("aurora-postgresql"),
		MasterUsername:      aws.String("admin"),
		MasterUserPassword:  aws.String("password123"),
	})
	require.NoError(t, err, "CreateDBCluster should succeed")

	require.NoError(t, rdssdk.NewDBClusterAvailableWaiter(client, func(o *rdssdk.DBClusterAvailableWaiterOptions) {
		o.MinDelay = 100 * time.Millisecond
	}).Wait(ctx, &rdssdk.DescribeDBClustersInput{DBClusterIdentifier: aws.String(clusterID)}, 30*time.Second))

	branch, err := client.CreateBranch(ctx, &rdssdk.CreateBranchInput{
		BranchName: aws.String("feature"), SourceDBClusterIdentifier: aws.String(clusterID),
	})
	require.NoError(t, err, "CreateBranch should succeed")
	assert.Equal(t, rdstypes.BranchStatusAvailable, branch.Branch.Status)

	list, err := client.DescribeBranches(ctx, &rdssdk.DescribeBranchesInput{DBClusterIdentifier: aws.String(clusterID)})
	require.NoError(t, err)
	require.Len(t, list.Branches, 1)

	_, err = client.DeleteBranch(ctx, &rdssdk.DeleteBranchInput{
		BranchName: aws.String("feature"), DBClusterIdentifier: aws.String(clusterID),
	})
	require.NoError(t, err, "DeleteBranch should succeed")
}
