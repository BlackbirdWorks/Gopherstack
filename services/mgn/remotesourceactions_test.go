package mgn_test

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	mgnsdk "github.com/aws/aws-sdk-go-v2/service/mgn"
	mgntypes "github.com/aws/aws-sdk-go-v2/service/mgn/types"
	"github.com/aws/smithy-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/mgn"
)

const rsaServerARN = "arn:aws:mgn:us-east-1:" + rtTestAccountID + ":source-server/s-rsa1"

func errCode(err error) string {
	if ae, ok := errors.AsType[smithy.APIError](err); ok {
		return ae.ErrorCode()
	}

	return ""
}

func newRSAFixture(t *testing.T) (*mgn.Handler, *mgnsdk.Client, string) {
	t.Helper()

	h, client := newInMemoryHandlerAndClient(t)
	h.Backend.PutSourceServerForTest(&mgn.SourceServer{SourceServerID: "s-rsa1", Arn: rsaServerARN})

	conn, err := client.CreateConnector(t.Context(), &mgnsdk.CreateConnectorInput{
		Name: aws.String("c1"), SsmInstanceID: aws.String("mi-1234567890abcdef0"),
	})
	require.NoError(t, err)

	return h, client, aws.ToString(conn.Arn)
}

func TestRemoteSourceActionCrud(t *testing.T) {
	t.Parallel()

	_, client, _ := newRSAFixture(t)
	ctx := t.Context()

	created, err := client.CreateRemoteSourceAction(ctx, &mgnsdk.CreateRemoteSourceActionInput{
		Name: aws.String("patch"), SsmParameterName: aws.String("/mgn/patch"), OperatingSystem: aws.String("all"),
		TimeoutSeconds: aws.Int32(60), Tags: map[string]string{"team": "a"},
	})
	require.NoError(t, err)
	assert.Contains(t, aws.ToString(created.Arn), ":remote-source-action/"+aws.ToString(created.RemoteSourceActionID))
	assert.Nil(t, created.OperatingSystem, "all is reported as absent")
	assert.Equal(t, map[string]string{"team": "a"}, created.Tags)

	updated, err := client.UpdateRemoteSourceAction(ctx, &mgnsdk.UpdateRemoteSourceActionInput{
		RemoteSourceActionID: created.RemoteSourceActionID, Name: aws.String("patch2"),
		OperatingSystem: aws.String("linux"), Description: aws.String("d"),
	})
	require.NoError(t, err)
	assert.Equal(t, "patch2", aws.ToString(updated.Name))
	assert.Equal(t, "linux", aws.ToString(updated.OperatingSystem))
	assert.Equal(t, "/mgn/patch", aws.ToString(updated.SsmParameterName), "omitted members are kept")
	assert.Equal(t, int32(60), aws.ToInt32(updated.TimeoutSeconds))

	listed, err := client.ListRemoteSourceActions(ctx, &mgnsdk.ListRemoteSourceActionsInput{
		Filters: &mgntypes.ListRemoteSourceActionsRequestFilters{
			RemoteSourceActionIDs: []string{aws.ToString(created.RemoteSourceActionID)},
		},
	})
	require.NoError(t, err)
	require.Len(t, listed.Items, 1)

	_, err = client.TagResource(ctx, &mgnsdk.TagResourceInput{
		ResourceArn: created.Arn, Tags: map[string]string{"extra": "b"},
	})
	require.NoError(t, err)

	tags, err := client.ListTagsForResource(ctx, &mgnsdk.ListTagsForResourceInput{ResourceArn: created.Arn})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"team": "a", "extra": "b"}, tags.Tags)

	_, err = client.DeleteRemoteSourceAction(ctx, &mgnsdk.DeleteRemoteSourceActionInput{
		RemoteSourceActionID: created.RemoteSourceActionID,
	})
	require.NoError(t, err)

	_, err = client.DeleteRemoteSourceAction(ctx, &mgnsdk.DeleteRemoteSourceActionInput{
		RemoteSourceActionID: created.RemoteSourceActionID,
	})
	assert.Equal(t, "ResourceNotFoundException", errCode(err))
}

func TestRemoteSourceActionValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in   *mgnsdk.CreateRemoteSourceActionInput
		name string
		want string
	}{
		{
			name: "bad os",
			in: &mgnsdk.CreateRemoteSourceActionInput{
				Name: aws.String("a"), SsmParameterName: aws.String("p"), OperatingSystem: aws.String("beos"),
			},
			want: "ValidationException",
		},
		{
			name: "bad timeout",
			in: &mgnsdk.CreateRemoteSourceActionInput{
				Name: aws.String("a"), SsmParameterName: aws.String("p"), TimeoutSeconds: aws.Int32(0),
			},
			want: "ValidationException",
		},
		{
			name: "other account",
			in: &mgnsdk.CreateRemoteSourceActionInput{
				Name: aws.String("a"), SsmParameterName: aws.String("p"), AccountID: aws.String("999999999999"),
			},
			want: "AccessDeniedException",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, client := newInMemoryHandlerAndClient(t)
			_, err := client.CreateRemoteSourceAction(t.Context(), tt.in)
			assert.Equal(t, tt.want, errCode(err))
		})
	}
}

func TestRemoteSourceActionJobLifecycle(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		h, client, connARN := newRSAFixture(t)
		h.Backend.SetTransitionDelay(10 * time.Millisecond)
		ctx := t.Context()

		act, err := client.CreateRemoteSourceAction(ctx, &mgnsdk.CreateRemoteSourceActionInput{
			Name: aws.String("patch"), SsmParameterName: aws.String("/mgn/patch"),
		})
		require.NoError(t, err)

		start := &mgnsdk.StartRemoteSourceActionJobInput{
			ConnectorArn: aws.String(connARN), RemoteSourceActionArns: []string{aws.ToString(act.Arn)},
			SourceServerArns: []string{rsaServerARN}, ClientToken: aws.String("tok"),
		}

		job, err := client.StartRemoteSourceActionJob(ctx, start)
		require.NoError(t, err)
		assert.Equal(t, mgntypes.RemoteSourceActionJobStatusPending, job.RemoteSourceActionJob.Status)

		again, err := client.StartRemoteSourceActionJob(ctx, start)
		require.NoError(t, err)
		assert.Equal(t, aws.ToString(job.RemoteSourceActionJob.RemoteSourceActionJobID),
			aws.ToString(again.RemoteSourceActionJob.RemoteSourceActionJobID), "client token replays the job")

		jobID := job.RemoteSourceActionJob.RemoteSourceActionJobID

		_, err = client.DeleteRemoteSourceAction(ctx, &mgnsdk.DeleteRemoteSourceActionInput{
			RemoteSourceActionID: act.RemoteSourceActionID,
		})
		assert.Equal(t, "ConflictException", errCode(err), "an unfinished job pins its actions")

		time.Sleep(time.Second)
		synctest.Wait()

		jobs, err := client.ListRemoteSourceActionJobs(ctx, &mgnsdk.ListRemoteSourceActionJobsInput{
			Filters: &mgntypes.ListRemoteSourceActionJobsRequestFilters{
				RemoteSourceActionJobIDs: []string{aws.ToString(jobID)},
			},
		})
		require.NoError(t, err)
		require.Len(t, jobs.Items, 1)
		assert.Equal(t, mgntypes.RemoteSourceActionJobStatusCompleted, jobs.Items[0].Status)
		require.NotNil(t, jobs.Items[0].StartedAt)
		require.NotNil(t, jobs.Items[0].EndedAt)

		invs, err := client.ListRemoteSourceActionInvocations(ctx, &mgnsdk.ListRemoteSourceActionInvocationsInput{
			RemoteSourceActionJobID: jobID,
			Filters: &mgntypes.ListRemoteSourceActionInvocationsRequestFilters{
				Statuses: []mgntypes.RemoteSourceActionInvocationStatus{
					mgntypes.RemoteSourceActionInvocationStatusSuccess,
				},
			},
		})
		require.NoError(t, err)
		require.Len(t, invs.Items, 1)
		assert.Equal(t, rsaServerARN, aws.ToString(invs.Items[0].SourceServerArn))
		assert.NotEmpty(t, aws.ToString(invs.Items[0].SsmCommandInvocationID))

		results, err := client.ListRemoteSourceActionInvocationResults(ctx,
			&mgnsdk.ListRemoteSourceActionInvocationResultsInput{SourceServerID: aws.String("s-rsa1")})
		require.NoError(t, err)
		require.Len(t, results.Items, 1)
		assert.Equal(t, aws.ToString(act.RemoteSourceActionID), aws.ToString(results.Items[0].RemoteSourceActionID))
		assert.Equal(t, rtTestAccountID, aws.ToString(results.Items[0].ConnectorOwnerAccountID))
		assert.Equal(t, mgntypes.RemoteSourceActionInvocationStatusSuccess, results.Items[0].Status)

		_, err = client.DeleteRemoteSourceAction(ctx, &mgnsdk.DeleteRemoteSourceActionInput{
			RemoteSourceActionID: act.RemoteSourceActionID,
		})
		require.NoError(t, err)
	})
}

func TestStartRemoteSourceActionJobErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		mutate func(in *mgnsdk.StartRemoteSourceActionJobInput, actARN, connARN string)
		name   string
		want   string
	}{
		{
			name: "missing connector", want: "ResourceNotFoundException",
			mutate: func(in *mgnsdk.StartRemoteSourceActionJobInput, _, connARN string) {
				in.ConnectorArn = aws.String(connARN + "-gone")
			},
		},
		{
			name: "missing action", want: "ResourceNotFoundException",
			mutate: func(in *mgnsdk.StartRemoteSourceActionJobInput, actARN, _ string) {
				in.RemoteSourceActionArns = []string{actARN + "-gone"}
			},
		},
		{
			name: "missing server", want: "ResourceNotFoundException",
			mutate: func(in *mgnsdk.StartRemoteSourceActionJobInput, _, _ string) {
				in.SourceServerArns = []string{rsaServerARN + "-gone"}
			},
		},
		{
			name: "not an action arn", want: "ValidationException",
			mutate: func(in *mgnsdk.StartRemoteSourceActionJobInput, _, connARN string) {
				in.RemoteSourceActionArns = []string{connARN}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, client, connARN := newRSAFixture(t)

			act, err := client.CreateRemoteSourceAction(t.Context(), &mgnsdk.CreateRemoteSourceActionInput{
				Name: aws.String("a"), SsmParameterName: aws.String("p"),
			})
			require.NoError(t, err)

			in := &mgnsdk.StartRemoteSourceActionJobInput{
				ConnectorArn: aws.String(connARN), RemoteSourceActionArns: []string{aws.ToString(act.Arn)},
				SourceServerArns: []string{rsaServerARN},
			}
			tt.mutate(in, aws.ToString(act.Arn), connARN)

			_, err = client.StartRemoteSourceActionJob(t.Context(), in)
			assert.Equal(t, tt.want, errCode(err))
		})
	}
}

func TestLaunchConfigurationDefaults(t *testing.T) {
	t.Parallel()

	_, client, _ := newRSAFixture(t)
	ctx := t.Context()
	id := aws.String("s-rsa1")

	empty, err := client.GetLaunchConfigurationDefaults(
		ctx,
		&mgnsdk.GetLaunchConfigurationDefaultsInput{SourceServerID: id},
	)
	require.NoError(t, err)
	assert.Nil(t, empty.SmallVolumeConfiguration)
	assert.Zero(t, empty.SmallVolumeMaxSize)

	set, err := client.UpdateLaunchConfigurationDefaults(ctx, &mgnsdk.UpdateLaunchConfigurationDefaultsInput{
		SourceServerID: id, SmallVolumeMaxSize: 100,
		SmallVolumeConfiguration: &mgntypes.SourceServerVolumeConfiguration{
			VolumeType: mgntypes.VolumeTypeGp3, Iops: aws.Int64(3000), Throughput: aws.Int64(125),
		},
		LargeVolumeConfiguration: &mgntypes.SourceServerVolumeConfiguration{VolumeType: mgntypes.VolumeTypeSt1},
	})
	require.NoError(t, err)
	assert.Equal(t, int64(100), set.SmallVolumeMaxSize)
	assert.Equal(t, mgntypes.VolumeTypeGp3, set.SmallVolumeConfiguration.VolumeType)

	cleared, err := client.UpdateLaunchConfigurationDefaults(ctx, &mgnsdk.UpdateLaunchConfigurationDefaultsInput{
		SourceServerID: id, LargeVolumeConfiguration: &mgntypes.SourceServerVolumeConfiguration{},
	})
	require.NoError(t, err)
	assert.Nil(t, cleared.LargeVolumeConfiguration, "an empty configuration clears the member")
	require.NotNil(t, cleared.SmallVolumeConfiguration, "an omitted member is kept")
	assert.Equal(t, int64(100), cleared.SmallVolumeMaxSize)

	got, err := client.GetLaunchConfigurationDefaults(
		ctx,
		&mgnsdk.GetLaunchConfigurationDefaultsInput{SourceServerID: id},
	)
	require.NoError(t, err)
	assert.Equal(t, int64(3000), aws.ToInt64(got.SmallVolumeConfiguration.Iops))
}

func TestLaunchConfigurationDefaultsErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in   *mgnsdk.UpdateLaunchConfigurationDefaultsInput
		name string
		want string
	}{
		{
			name: "unknown server", want: "ResourceNotFoundException",
			in: &mgnsdk.UpdateLaunchConfigurationDefaultsInput{SourceServerID: aws.String("s-gone")},
		},
		{
			name: "bad volume type", want: "ValidationException",
			in: &mgnsdk.UpdateLaunchConfigurationDefaultsInput{
				SourceServerID:           aws.String("s-rsa1"),
				SmallVolumeConfiguration: &mgntypes.SourceServerVolumeConfiguration{VolumeType: "floppy"},
			},
		},
		{
			name: "negative max", want: "ValidationException",
			in: &mgnsdk.UpdateLaunchConfigurationDefaultsInput{
				SourceServerID:     aws.String("s-rsa1"),
				SmallVolumeMaxSize: -1,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, client, _ := newRSAFixture(t)
			_, err := client.UpdateLaunchConfigurationDefaults(t.Context(), tt.in)
			assert.Equal(t, tt.want, errCode(err))
		})
	}
}

func TestRemoteSourceStateSurvivesSnapshotRestore(t *testing.T) {
	t.Parallel()

	h, client, _ := newRSAFixture(t)

	act, err := client.CreateRemoteSourceAction(t.Context(), &mgnsdk.CreateRemoteSourceActionInput{
		Name: aws.String("a"), SsmParameterName: aws.String("p"), Tags: map[string]string{"k": "v"},
	})
	require.NoError(t, err)

	_, err = client.UpdateLaunchConfigurationDefaults(t.Context(), &mgnsdk.UpdateLaunchConfigurationDefaultsInput{
		SourceServerID: aws.String("s-rsa1"), SmallVolumeMaxSize: 7,
	})
	require.NoError(t, err)

	snap := h.Backend.Snapshot(t.Context())

	h2, client2 := newInMemoryHandlerAndClient(t)
	require.NoError(t, h2.Backend.Restore(t.Context(), snap))

	listed, err := client2.ListRemoteSourceActions(t.Context(), &mgnsdk.ListRemoteSourceActionsInput{})
	require.NoError(t, err)
	require.Len(t, listed.Items, 1)
	assert.Equal(t, aws.ToString(act.RemoteSourceActionID), aws.ToString(listed.Items[0].RemoteSourceActionID))
	assert.Equal(t, map[string]string{"k": "v"}, listed.Items[0].Tags)

	got, err := client2.GetLaunchConfigurationDefaults(t.Context(), &mgnsdk.GetLaunchConfigurationDefaultsInput{
		SourceServerID: aws.String("s-rsa1"),
	})
	require.NoError(t, err)
	assert.Equal(t, int64(7), got.SmallVolumeMaxSize)
}
