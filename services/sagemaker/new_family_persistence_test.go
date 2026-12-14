package sagemaker_test

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	sagemakersdk "github.com/aws/aws-sdk-go-v2/service/sagemaker"
	smtypes "github.com/aws/aws-sdk-go-v2/service/sagemaker/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewFamiliesSurviveSnapshotRestore(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		src := newTestHandler(t)
		src.Backend.SetLifecycleDelay(fastTransition)
		client := newInMemoryClient(t, src)

		lbARN := createTestLeaderboard(t, client, "lb")
		cand, err := client.AddCandidate(t.Context(), &sagemakersdk.AddCandidateInput{
			LeaderboardArn: aws.String(
				lbARN,
			),
			CandidateConfig:   testCandidateConfig("m"),
			EvaluationResults: testEvalResults(0.7),
		})
		require.NoError(t, err)

		_, err = client.CreateInferenceRouter(t.Context(), &sagemakersdk.CreateInferenceRouterInput{
			InferenceRouterName: aws.String("router"),
			RoutingTargets: []smtypes.RoutingTarget{
				routingTarget("a", "arn:aws:sagemaker:us-west-2:111122223333:endpoint/r"),
			},
		})
		require.NoError(t, err)

		_, err = client.CreateModelMonitorConfig(t.Context(), monitorInput("mm"))
		require.NoError(t, err)
		_, err = client.CreateTrainingSession(t.Context(), sessionInput("ts"))
		require.NoError(t, err)

		clusterARN := createTestCluster(t, client, "slurm", slurmOrchestrator(), testInstanceGroup("g", 2))
		ext, err := client.CreateClusterExtension(t.Context(), &sagemakersdk.CreateClusterExtensionInput{
			ClusterArn: aws.String(clusterARN), ExtensionName: aws.String("obs"),
		})
		require.NoError(t, err)

		_, err = client.UpdateCluster(t.Context(), &sagemakersdk.UpdateClusterInput{
			ClusterName: aws.String(
				"slurm",
			),
			InstanceGroups: []smtypes.ClusterInstanceGroupSpecification{testInstanceGroup("g", 3)},
		})
		require.NoError(t, err)

		gw := createTestCluster(t, client, "eks", eksOrchestrator(), testInstanceGroup("g", 1))
		_, err = client.CreateGlobalInferenceGateway(t.Context(), &sagemakersdk.CreateGlobalInferenceGatewayInput{
			Name: aws.String("gw"), ExecutionRoleArn: aws.String(gatewayRole),
			Gateways: []smtypes.GlobalInferenceGatewayMember{gatewayMember(gw, "g1")},
		})
		require.NoError(t, err)

		waitGatewayActive(t, client)
		waitRouterStatus(t, client, "router")
		waitExtensionStatus(t, client, clusterARN, aws.ToString(ext.ExtensionArn), smtypes.ExtensionStatusActive)
		waitSessionStatus(t, client, "ts", smtypes.TrainingSessionStatusRunning)

		snap := src.Snapshot(t.Context())
		require.NotEmpty(t, snap)

		dst := newTestHandler(t)
		require.NoError(t, dst.Restore(t.Context(), snap))

		restored := newInMemoryClient(t, dst)

		lb, err := restored.GetLeaderboard(t.Context(), &sagemakersdk.GetLeaderboardInput{Arn: aws.String(lbARN)})
		require.NoError(t, err)
		assert.Equal(t, "lb", aws.ToString(lb.Name))
		assert.False(t, lb.CreationTime.IsZero())
		assert.WithinDuration(t, time.Now(), aws.ToTime(lb.CreationTime), time.Minute)

		got, err := restored.GetCandidate(
			t.Context(),
			&sagemakersdk.GetCandidateInput{LeaderboardArn: aws.String(lbARN), CandidateId: cand.CandidateId},
		)
		require.NoError(t, err)
		assert.Len(t, got.EvaluationResults, 1)

		_, err = restored.DescribeInferenceRouter(
			t.Context(),
			&sagemakersdk.DescribeInferenceRouterInput{InferenceRouterName: aws.String("router")},
		)
		require.NoError(t, err)
		_, err = restored.GetModelMonitorConfig(
			t.Context(),
			&sagemakersdk.GetModelMonitorConfigInput{ModelMonitorConfigNameOrArn: aws.String("mm")},
		)
		require.NoError(t, err)

		session, err := restored.DescribeTrainingSession(
			t.Context(),
			&sagemakersdk.DescribeTrainingSessionInput{TrainingSessionName: aws.String("ts")},
		)
		require.NoError(t, err)
		assert.Equal(t, smtypes.TrainingSessionStatusRunning, session.TrainingSessionDetail.TrainingSessionStatus)

		_, err = restored.DescribeClusterExtension(t.Context(), &sagemakersdk.DescribeClusterExtensionInput{
			ClusterArn: aws.String(clusterARN), ExtensionArn: ext.ExtensionArn,
		})
		require.NoError(t, err)

		ops, err := restored.ListClusterOperations(
			t.Context(),
			&sagemakersdk.ListClusterOperationsInput{ClusterName: aws.String("slurm")},
		)
		require.NoError(t, err)
		assert.Len(t, ops.ClusterOperationSummaries, 1)

		members, err := restored.ListInferenceGateways(
			t.Context(),
			&sagemakersdk.ListInferenceGatewaysInput{Identifier: aws.String("gw")},
		)
		require.NoError(t, err)
		assert.Len(t, members.InferenceGatewaySummaries, 1)
	})
}
