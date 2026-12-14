package integration_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	fsxsdk "github.com/aws/aws-sdk-go-v2/service/fsx"
	fsxtypes "github.com/aws/aws-sdk-go-v2/service/fsx/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestIntegration_FSx_OntapDataProtection drives snapshot policies, SnapMirror policies,
// cluster peers and SVM peers on an ONTAP file system through the real SDK.
func TestIntegration_FSx_OntapDataProtection(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	client := createFSxClient(t)

	fsOut, err := client.CreateFileSystem(ctx, &fsxsdk.CreateFileSystemInput{
		FileSystemType:  fsxtypes.FileSystemTypeOntap,
		SubnetIds:       []string{"subnet-0123abcd", "subnet-0456efab"},
		StorageCapacity: aws.Int32(1024),
		OntapConfiguration: &fsxtypes.CreateFileSystemOntapConfiguration{
			DeploymentType:     fsxtypes.OntapDeploymentTypeMultiAz1,
			PreferredSubnetId:  aws.String("subnet-0123abcd"),
			ThroughputCapacity: aws.Int32(128),
		},
	})
	require.NoError(t, err, "CreateFileSystem should succeed")
	fsID := fsOut.FileSystem.FileSystemId

	svmOut, err := client.CreateStorageVirtualMachine(ctx, &fsxsdk.CreateStorageVirtualMachineInput{
		FileSystemId: fsID, Name: aws.String("integ-svm"),
	})
	require.NoError(t, err, "CreateStorageVirtualMachine should succeed")
	svmID := svmOut.StorageVirtualMachine.StorageVirtualMachineId

	t.Cleanup(func() {
		cleanupCtx, cancel := cleanupContext(t)
		defer cancel()

		_, _ = client.DeleteStorageVirtualMachine(cleanupCtx, &fsxsdk.DeleteStorageVirtualMachineInput{
			StorageVirtualMachineId: svmID,
		})
		_, _ = client.DeleteFileSystem(cleanupCtx, &fsxsdk.DeleteFileSystemInput{FileSystemId: fsID})
	})

	policy, err := client.CreateSnapshotPolicy(ctx, &fsxsdk.CreateSnapshotPolicyInput{
		Name: aws.String("integ-policy"), FileSystemId: fsID,
		Schedules: []fsxtypes.SnapshotPolicySchedule{{
			Name:  aws.String("hourly"),
			Count: aws.Int32(5),
			RetentionPeriod: &fsxtypes.SnapshotPolicyRetentionPeriod{
				Type: fsxtypes.SnapshotPolicyRetentionPeriodTypeDays, Value: aws.Int32(7),
			},
		}},
	})
	require.NoError(t, err, "CreateSnapshotPolicy should succeed")
	policyID := policy.SnapshotPolicy.SnapshotPolicyId

	described, err := client.DescribeSnapshotPolicies(ctx, &fsxsdk.DescribeSnapshotPoliciesInput{
		SnapshotPolicyIds: []string{aws.ToString(policyID)},
	})
	require.NoError(t, err)
	require.Len(t, described.SnapshotPolicies, 1)
	assert.Equal(t, fsxtypes.SnapshotPolicyLifecycleCreated, described.SnapshotPolicies[0].Lifecycle)

	updated, err := client.UpdateSnapshotPolicy(ctx, &fsxsdk.UpdateSnapshotPolicyInput{
		SnapshotPolicyId: policyID, Enabled: aws.Bool(false),
	})
	require.NoError(t, err)
	assert.False(t, aws.ToBool(updated.SnapshotPolicy.Enabled))

	mirror, err := client.CreateSnapmirrorPolicy(ctx, &fsxsdk.CreateSnapmirrorPolicyInput{
		Name: aws.String("integ-mirror"), FileSystemId: fsID, TransferSchedule: aws.String("hourly"),
	})
	require.NoError(t, err, "CreateSnapmirrorPolicy should succeed")
	mirrorID := mirror.SnapmirrorPolicy.SnapmirrorPolicyId

	peer, err := client.CreateClusterPeer(ctx, &fsxsdk.CreateClusterPeerInput{
		FileSystemId:        fsID,
		AllowedSvmMode:      fsxtypes.AllowedSvmModeAll,
		PassphraseSecretArn: aws.String("arn:aws:secretsmanager:us-east-1:000000000000:secret:peer-AbCdEf"),
		PeerAddresses:       []string{"10.0.0.1"},
	})
	require.NoError(t, err, "CreateClusterPeer should succeed")
	peerID := peer.ClusterPeer.ClusterPeerId

	peers, err := client.DescribeClusterPeers(ctx, &fsxsdk.DescribeClusterPeersInput{
		ClusterPeerIds: []string{aws.ToString(peerID)},
	})
	require.NoError(t, err)
	require.Len(t, peers.ClusterPeers, 1)

	_, err = client.DeleteClusterPeer(ctx, &fsxsdk.DeleteClusterPeerInput{ClusterPeerId: peerID})
	require.NoError(t, err, "DeleteClusterPeer should succeed")
	_, err = client.DescribeClusterPeers(
		ctx,
		&fsxsdk.DescribeClusterPeersInput{ClusterPeerIds: []string{aws.ToString(peerID)}},
	)
	require.Error(t, err, "deleted cluster peer should be gone")

	_, err = client.DeleteSnapmirrorPolicy(ctx, &fsxsdk.DeleteSnapmirrorPolicyInput{SnapmirrorPolicyId: mirrorID})
	require.NoError(t, err, "DeleteSnapmirrorPolicy should succeed")

	_, err = client.DeleteSnapshotPolicy(ctx, &fsxsdk.DeleteSnapshotPolicyInput{SnapshotPolicyId: policyID})
	require.NoError(t, err, "DeleteSnapshotPolicy should succeed")
}
