package integration_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	mgnsdk "github.com/aws/aws-sdk-go-v2/service/mgn"
	mgntypes "github.com/aws/aws-sdk-go-v2/service/mgn/types"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestIntegration_MGN_RemoteSourceActionsAndLaunchDefaults drives remote source actions,
// their jobs and per-server launch configuration defaults through the real SDK.
func TestIntegration_MGN_RemoteSourceActionsAndLaunchDefaults(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	client := createMGNClient(t)
	s3c := createS3Client(t)
	initializeMGNAccount(t, client)

	suffix := uuid.NewString()[:8]
	server := importMGNSourceServer(t, client, s3c, "mgn-rsa-"+suffix, "rsa-"+suffix, "host-"+suffix)

	conn, err := client.CreateConnector(ctx, &mgnsdk.CreateConnectorInput{
		Name: aws.String("rsa-conn-" + suffix), SsmInstanceID: aws.String("mi-1234567890abcdef0"),
	})
	require.NoError(t, err)

	action, err := client.CreateRemoteSourceAction(ctx, &mgnsdk.CreateRemoteSourceActionInput{
		Name: aws.String("patch-" + suffix), SsmParameterName: aws.String("/mgn/patch"),
		OperatingSystem: aws.String("linux"),
	})
	require.NoError(t, err, "CreateRemoteSourceAction should succeed")

	job, err := client.StartRemoteSourceActionJob(ctx, &mgnsdk.StartRemoteSourceActionJobInput{
		ConnectorArn:           conn.Arn,
		RemoteSourceActionArns: []string{aws.ToString(action.Arn)},
		SourceServerArns:       []string{aws.ToString(server.Arn)},
	})
	require.NoError(t, err, "StartRemoteSourceActionJob should succeed")
	jobID := job.RemoteSourceActionJob.RemoteSourceActionJobID

	require.Eventually(t, func() bool {
		out, lErr := client.ListRemoteSourceActionJobs(ctx, &mgnsdk.ListRemoteSourceActionJobsInput{
			Filters: &mgntypes.ListRemoteSourceActionJobsRequestFilters{
				RemoteSourceActionJobIDs: []string{aws.ToString(jobID)},
			},
		})

		return lErr == nil && len(out.Items) == 1 &&
			out.Items[0].Status == mgntypes.RemoteSourceActionJobStatusCompleted
	}, mgnAsyncWait, mgnAsyncPoll, "job never reached COMPLETED")

	invs, err := client.ListRemoteSourceActionInvocations(ctx, &mgnsdk.ListRemoteSourceActionInvocationsInput{
		RemoteSourceActionJobID: jobID,
	})
	require.NoError(t, err)
	require.Len(t, invs.Items, 1)
	assert.Equal(t, mgntypes.RemoteSourceActionInvocationStatusSuccess, invs.Items[0].Status)

	results, err := client.ListRemoteSourceActionInvocationResults(ctx,
		&mgnsdk.ListRemoteSourceActionInvocationResultsInput{SourceServerID: server.SourceServerID})
	require.NoError(t, err)
	require.Len(t, results.Items, 1)

	_, err = client.UpdateLaunchConfigurationDefaults(ctx, &mgnsdk.UpdateLaunchConfigurationDefaultsInput{
		SourceServerID: server.SourceServerID, SmallVolumeMaxSize: 50,
		SmallVolumeConfiguration: &mgntypes.SourceServerVolumeConfiguration{VolumeType: mgntypes.VolumeTypeGp3},
	})
	require.NoError(t, err)

	defaults, err := client.GetLaunchConfigurationDefaults(ctx, &mgnsdk.GetLaunchConfigurationDefaultsInput{
		SourceServerID: server.SourceServerID,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(50), defaults.SmallVolumeMaxSize)
	assert.Equal(t, mgntypes.VolumeTypeGp3, defaults.SmallVolumeConfiguration.VolumeType)

	_, err = client.UpdateRemoteSourceAction(ctx, &mgnsdk.UpdateRemoteSourceActionInput{
		RemoteSourceActionID: action.RemoteSourceActionID, Description: aws.String("patched"),
	})
	require.NoError(t, err)

	_, err = client.DeleteRemoteSourceAction(ctx, &mgnsdk.DeleteRemoteSourceActionInput{
		RemoteSourceActionID: action.RemoteSourceActionID,
	})
	require.NoError(t, err)
}
