package integration_test

import (
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	sagemakersdk "github.com/aws/aws-sdk-go-v2/service/sagemaker"
	smtypes "github.com/aws/aws-sdk-go-v2/service/sagemaker/types"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	smNewOpsRole    = "arn:aws:iam::000000000000:role/sagemaker-role"
	smNewOpsTimeout = 15 * time.Second
	smNewOpsTick    = 100 * time.Millisecond
)

func smUnique(prefix string) string { return prefix + "-" + uuid.NewString()[:8] }

func smInstanceGroup(name string, count int32) smtypes.ClusterInstanceGroupSpecification {
	return smtypes.ClusterInstanceGroupSpecification{
		InstanceGroupName: aws.String(name),
		InstanceType:      smtypes.ClusterInstanceTypeMlP548xlarge,
		InstanceCount:     aws.Int32(count),
		ExecutionRole:     aws.String(smNewOpsRole),
		LifeCycleConfig: &smtypes.ClusterLifeCycleConfig{
			OnCreate: aws.String("on_create.sh"), SourceS3Uri: aws.String("s3://bucket/lifecycle"),
		},
	}
}

func smCreateCluster(
	t *testing.T,
	client *sagemakersdk.Client,
	name string,
	orch *smtypes.ClusterOrchestrator,
	groups ...smtypes.ClusterInstanceGroupSpecification,
) string {
	t.Helper()

	out, err := client.CreateCluster(t.Context(), &sagemakersdk.CreateClusterInput{
		ClusterName: aws.String(name), Orchestrator: orch, InstanceGroups: groups,
		NodeProvisioningMode: smtypes.ClusterNodeProvisioningModeContinuous,
	})
	require.NoError(t, err)

	t.Cleanup(func() {
		ctx, cancel := cleanupContext(t)
		defer cancel()

		_, _ = client.DeleteCluster(ctx, &sagemakersdk.DeleteClusterInput{ClusterName: aws.String(name)})
	})

	return aws.ToString(out.ClusterArn)
}

// TestIntegration_SageMaker_LeaderboardCandidates drives leaderboards and their candidates through the SDK.
func TestIntegration_SageMaker_LeaderboardCandidates(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	client := createSageMakerIntegClient(t)
	name := smUnique("integ-lb")

	created, err := client.CreateLeaderboard(ctx, &sagemakersdk.CreateLeaderboardInput{
		Name:        aws.String(name),
		Type:        smtypes.LeaderboardTypeCustomerModel,
		Description: aws.String("d"),
		RequiredMetrics: []smtypes.LeaderboardRequiredMetric{
			{CriterionName: aws.String("quality"), MetricNames: []string{"accuracy"}},
		},
		Tags: []smtypes.Tag{{Key: aws.String("env"), Value: aws.String("integ")}},
	})
	require.NoError(t, err)

	lbARN := created.Arn
	cfg := func(model string) *smtypes.LeaderboardCandidateConfig {
		return &smtypes.LeaderboardCandidateConfig{CustomerModelConfig: &smtypes.LeaderboardCustomerModelConfig{
			EvalCriteriaArn: aws.String("arn:aws:sagemaker:us-east-1:000000000000:hub-content/crit"),
			ModelRef:        aws.String(model),
		}}
	}
	results := func(v float64) []smtypes.LeaderboardEvaluationResult {
		return []smtypes.LeaderboardEvaluationResult{
			{
				CriterionName: aws.String(
					"quality",
				),
				Metrics:    map[string]float64{"accuracy": v},
				RecordedAt: aws.Time(time.Now()),
			},
		}
	}

	ids := make([]string, 0, 2)

	for model, v := range map[string]float64{"small": 0.4, "large": 0.9} {
		out, addErr := client.AddCandidate(ctx, &sagemakersdk.AddCandidateInput{
			LeaderboardArn:    lbARN,
			CandidateConfig:   cfg(model),
			EvaluationResults: results(v),
			DisplayName:       aws.String(model),
		})
		require.NoError(t, addErr)

		ids = append(ids, aws.ToString(out.CandidateId))
	}

	ranked, err := client.ListCandidates(ctx, &sagemakersdk.ListCandidatesInput{
		LeaderboardArn: lbARN,
		SortBy:         smtypes.LeaderboardSortByMetric,
		SortOrder:      smtypes.LeaderboardSortOrderDescending,
		SortMetric: &smtypes.LeaderboardSortMetric{
			CriterionName: aws.String("quality"),
			MetricName:    aws.String("accuracy"),
		},
	})
	require.NoError(t, err)
	require.Len(t, ranked.Items, 2)
	assert.Equal(t, "large", aws.ToString(ranked.Items[0].DisplayName))

	more, err := client.AddCandidate(ctx, &sagemakersdk.AddCandidateInput{
		LeaderboardArn: lbARN, CandidateConfig: cfg("large"), EvaluationResults: results(0.95),
	})
	require.NoError(t, err)

	got, err := client.GetCandidate(
		ctx,
		&sagemakersdk.GetCandidateInput{LeaderboardArn: lbARN, CandidateId: more.CandidateId},
	)
	require.NoError(t, err)
	assert.Len(t, got.EvaluationResults, 2)
	assert.Equal(t, "large", aws.ToString(got.DisplayName))

	_, err = client.DeleteLeaderboard(ctx, &sagemakersdk.DeleteLeaderboardInput{Arn: lbARN})
	require.Error(t, err, "a leaderboard with candidates can't be deleted")

	for _, id := range ids {
		_, err = client.DeleteCandidate(
			ctx,
			&sagemakersdk.DeleteCandidateInput{LeaderboardArn: lbARN, CandidateId: aws.String(id)},
		)
		require.NoError(t, err)
	}

	_, err = client.DeleteLeaderboard(ctx, &sagemakersdk.DeleteLeaderboardInput{Arn: lbARN})
	require.NoError(t, err)

	_, err = client.GetLeaderboard(ctx, &sagemakersdk.GetLeaderboardInput{Arn: lbARN})
	require.Error(t, err)
}

// TestIntegration_SageMaker_GlobalInferenceGatewayAndRouter covers gateways, members and routers.
func TestIntegration_SageMaker_GlobalInferenceGatewayAndRouter(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	client := createSageMakerIntegClient(t)
	eks := &smtypes.ClusterOrchestrator{
		Eks: &smtypes.ClusterOrchestratorEksConfig{
			ClusterArn: aws.String("arn:aws:eks:us-east-1:000000000000:cluster/e"),
		},
	}
	c1 := smCreateCluster(t, client, smUnique("integ-gw1"), eks, smInstanceGroup("g", 1))
	c2 := smCreateCluster(t, client, smUnique("integ-gw2"), eks, smInstanceGroup("g", 1))
	name := smUnique("integ-gateway")

	created, err := client.CreateGlobalInferenceGateway(ctx, &sagemakersdk.CreateGlobalInferenceGatewayInput{
		Name:             aws.String(name),
		ExecutionRoleArn: aws.String(smNewOpsRole),
		Gateways: []smtypes.GlobalInferenceGatewayMember{
			{ClusterArn: aws.String(c1), Name: aws.String("gw-a"), Namespace: aws.String("ns")},
		},
		Routing: &smtypes.GlobalInferenceGatewayRouting{Weights: &smtypes.GlobalInferenceGatewayRoutingWeights{
			ErrorRate: aws.Float32(
				0.25,
			),
			KVHeadroom:      aws.Float32(0.25),
			QueueDepth:      aws.Float32(0.25),
			RegionProximity: aws.Float32(0.25),
		}},
	})
	require.NoError(t, err)
	assert.Equal(t, smtypes.GlobalInferenceGatewayStatusCreating, created.Status)

	waitActive := func() {
		require.Eventually(t, func() bool {
			d, dErr := client.DescribeGlobalInferenceGateway(
				ctx,
				&sagemakersdk.DescribeGlobalInferenceGatewayInput{Identifier: aws.String(name)},
			)

			return dErr == nil && d.Status == smtypes.GlobalInferenceGatewayStatusActive
		}, smNewOpsTimeout, smNewOpsTick)
	}
	waitActive()

	_, err = client.AddInferenceGateway(ctx, &sagemakersdk.AddInferenceGatewayInput{
		Identifier: created.Id, ClusterArn: aws.String(c2), Name: aws.String("gw-b"), Namespace: aws.String("ns"),
	})
	require.NoError(t, err)
	waitActive()

	members, err := client.ListInferenceGateways(ctx, &sagemakersdk.ListInferenceGatewaysInput{Identifier: created.Arn})
	require.NoError(t, err)
	assert.Len(t, members.InferenceGatewaySummaries, 2)

	_, err = client.RemoveInferenceGateway(ctx, &sagemakersdk.RemoveInferenceGatewayInput{
		Identifier: aws.String(name), ClusterArn: aws.String(c2), Name: aws.String("gw-b"), Namespace: aws.String("ns"),
	})
	require.NoError(t, err)
	waitActive()

	list, err := client.ListGlobalInferenceGateways(ctx, &sagemakersdk.ListGlobalInferenceGatewaysInput{})
	require.NoError(t, err)
	assert.NotEmpty(t, list.GlobalInferenceGatewaySummaries)

	_, err = client.DeleteGlobalInferenceGateway(
		ctx,
		&sagemakersdk.DeleteGlobalInferenceGatewayInput{Identifier: aws.String(name)},
	)
	require.NoError(t, err)

	routerName := smUnique("integ-router")
	remote := "arn:aws:sagemaker:us-west-2:111122223333:endpoint/remote"
	target := func(n string) smtypes.RoutingTarget {
		return smtypes.RoutingTarget{
			Name:         aws.String(n),
			Destinations: []smtypes.Destination{{ResourceArn: aws.String(remote)}},
		}
	}

	_, err = client.CreateInferenceRouter(ctx, &sagemakersdk.CreateInferenceRouterInput{
		InferenceRouterName: aws.String(routerName), RoutingTargets: []smtypes.RoutingTarget{target("model-a")},
	})
	require.NoError(t, err)

	waitRouter := func() {
		require.Eventually(t, func() bool {
			d, dErr := client.DescribeInferenceRouter(
				ctx,
				&sagemakersdk.DescribeInferenceRouterInput{InferenceRouterName: aws.String(routerName)},
			)

			return dErr == nil && d.Status == smtypes.InferenceRouterStatusInService
		}, smNewOpsTimeout, smNewOpsTick)
	}
	waitRouter()

	_, err = client.UpdateInferenceRouter(ctx, &sagemakersdk.UpdateInferenceRouterInput{
		InferenceRouterName: aws.String(routerName), RoutingTargets: []smtypes.RoutingTarget{target("model-b")},
	})
	require.NoError(t, err)
	waitRouter()

	desc, err := client.DescribeInferenceRouter(
		ctx,
		&sagemakersdk.DescribeInferenceRouterInput{InferenceRouterName: aws.String(routerName)},
	)
	require.NoError(t, err)
	require.Len(t, desc.RoutingTargets, 1)
	assert.Equal(t, "model-b", aws.ToString(desc.RoutingTargets[0].Name))
	assert.Equal(t, smtypes.RoutingStatusUnknown, desc.RoutingTargets[0].Destinations[0].RoutingStatus)

	_, err = client.DeleteInferenceRouter(
		ctx,
		&sagemakersdk.DeleteInferenceRouterInput{InferenceRouterName: aws.String(routerName)},
	)
	require.NoError(t, err)
}

// TestIntegration_SageMaker_ModelMonitorAndTrainingSession covers monitor configs and training sessions.
func TestIntegration_SageMaker_ModelMonitorAndTrainingSession(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	client := createSageMakerIntegClient(t)
	monitor := smUnique("integ-monitor")
	endpointName := smUnique("integ-ep")

	created, err := client.CreateModelMonitorConfig(ctx, &sagemakersdk.CreateModelMonitorConfigInput{
		ModelMonitorConfigName: aws.String(monitor),
		RoleArn:                aws.String(smNewOpsRole),
		MonitoringSource: &smtypes.MonitoringSourceMemberSageMakerEndpoint{
			Value: smtypes.SageMakerEndpointSource{EndpointName: aws.String(endpointName)},
		},
		ScheduleConfig: &smtypes.ModelMonitorScheduleConfig{ScheduleExpression: aws.String("rate(1 hour)")},
	})
	require.NoError(t, err)

	updated, err := client.UpdateModelMonitorConfig(ctx, &sagemakersdk.UpdateModelMonitorConfigInput{
		ModelMonitorConfigNameOrArn: created.ModelMonitorConfigArn, Enabled: aws.Bool(false),
	})
	require.NoError(t, err)
	assert.Equal(t, smtypes.ModelMonitorConfigStatusInactive, updated.Status)
	assert.EqualValues(t, 2, aws.ToInt64(updated.Version))

	listed, err := client.ListModelMonitorConfigs(ctx, &sagemakersdk.ListModelMonitorConfigsInput{
		TargetName: aws.String(endpointName), TargetType: smtypes.ModelMonitorTargetTypeSagemakerEndpoint,
	})
	require.NoError(t, err)
	require.Len(t, listed.ModelMonitorConfigSummaries, 1)

	_, err = client.DeleteModelMonitorConfig(
		ctx,
		&sagemakersdk.DeleteModelMonitorConfigInput{ModelMonitorConfigNameOrArn: aws.String(monitor)},
	)
	require.NoError(t, err)

	session := smUnique("integ-session")
	_, err = client.CreateTrainingSession(ctx, &sagemakersdk.CreateTrainingSessionInput{
		TrainingSessionName: aws.String(session),
		RoleArn:             aws.String(smNewOpsRole),
		LoraConfig:          &smtypes.LoraConfig{Alpha: aws.Int32(16), Rank: aws.Int32(4)},
		ModelConfig: &smtypes.TrainingSessionModelConfig{
			BaseModelArn: aws.String("arn:aws:sagemaker:us-east-1:aws:hub-content/base"),
			AcceptEula:   aws.Bool(true),
		},
		OutputConfig: &smtypes.TrainingSessionOutputConfig{
			S3Location: &smtypes.TrainingSessionS3Location{Path: aws.String("s3://bucket/out")},
		},
	})
	require.NoError(t, err)

	status := func() smtypes.TrainingSessionStatus {
		d, dErr := client.DescribeTrainingSession(
			ctx,
			&sagemakersdk.DescribeTrainingSessionInput{TrainingSessionName: aws.String(session)},
		)
		if dErr != nil {
			return ""
		}

		return d.TrainingSessionDetail.TrainingSessionStatus
	}

	require.Eventually(
		t,
		func() bool { return status() == smtypes.TrainingSessionStatusRunning },
		smNewOpsTimeout,
		smNewOpsTick,
	)

	_, err = client.StopTrainingSession(
		ctx,
		&sagemakersdk.StopTrainingSessionInput{TrainingSessionName: aws.String(session)},
	)
	require.NoError(t, err)
	require.Eventually(
		t,
		func() bool { return status() == smtypes.TrainingSessionStatusStopped },
		smNewOpsTimeout,
		smNewOpsTick,
	)

	_, err = client.DeleteTrainingSession(
		ctx,
		&sagemakersdk.DeleteTrainingSessionInput{TrainingSessionName: aws.String(session)},
	)
	require.NoError(t, err)
	require.Eventually(t, func() bool { return status() == "" }, smNewOpsTimeout, smNewOpsTick)
}

// TestIntegration_SageMaker_ClusterExtensionsOperationsAndMove covers extensions, operations and node moves.
func TestIntegration_SageMaker_ClusterExtensionsOperationsAndMove(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	client := createSageMakerIntegClient(t)

	slurmName := smUnique("integ-slurm")
	slurm := smCreateCluster(
		t,
		client,
		slurmName,
		&smtypes.ClusterOrchestrator{Slurm: &smtypes.ClusterOrchestratorSlurmConfig{}},
		smInstanceGroup("g", 2),
	)

	ext, err := client.CreateClusterExtension(ctx, &sagemakersdk.CreateClusterExtensionInput{
		ClusterArn: aws.String(slurm), ExtensionName: aws.String("sagemaker-observability"),
		ConfigurationValues: aws.String(`{"metricsProvider":{"nodeMetrics":{"level":"BASIC"}}}`),
	})
	require.NoError(t, err)

	extStatus := func() smtypes.ExtensionStatus {
		d, dErr := client.DescribeClusterExtension(
			ctx,
			&sagemakersdk.DescribeClusterExtensionInput{ClusterArn: aws.String(slurm), ExtensionArn: ext.ExtensionArn},
		)
		if dErr != nil {
			return ""
		}

		return d.ExtensionDetails.Status
	}

	require.Eventually(
		t,
		func() bool { return extStatus() == smtypes.ExtensionStatusActive },
		smNewOpsTimeout,
		smNewOpsTick,
	)

	_, err = client.UpdateClusterExtension(ctx, &sagemakersdk.UpdateClusterExtensionInput{
		ClusterArn: aws.String(slurm), ExtensionArn: ext.ExtensionArn, ExtensionVersion: aws.String("1.1.0"),
		ConfigurationValues: aws.String(`{"metricsProvider":{"nodeMetrics":{"level":"ADVANCED"}}}`),
	})
	require.NoError(t, err)
	require.Eventually(
		t,
		func() bool { return extStatus() == smtypes.ExtensionStatusActive },
		smNewOpsTimeout,
		smNewOpsTick,
	)

	exts, err := client.ListClusterExtensions(
		ctx,
		&sagemakersdk.ListClusterExtensionsInput{ClusterArn: aws.String(slurm)},
	)
	require.NoError(t, err)
	require.Len(t, exts.Extensions, 1)
	assert.Equal(t, "1.1.0", aws.ToString(exts.Extensions[0].ExtensionVersion))

	_, err = client.DeleteClusterExtension(
		ctx,
		&sagemakersdk.DeleteClusterExtensionInput{ClusterArn: aws.String(slurm), ExtensionArn: ext.ExtensionArn},
	)
	require.NoError(t, err)
	require.Eventually(t, func() bool { return extStatus() == "" }, smNewOpsTimeout, smNewOpsTick)

	eks := &smtypes.ClusterOrchestrator{
		Eks: &smtypes.ClusterOrchestratorEksConfig{
			ClusterArn: aws.String("arn:aws:eks:us-east-1:000000000000:cluster/e"),
		},
	}
	srcName, dstName := smUnique("integ-src"), smUnique("integ-dst")
	src := smCreateCluster(t, client, srcName, eks, smInstanceGroup("g", 3))
	dst := smCreateCluster(t, client, dstName, eks, smInstanceGroup("h", 1))

	moved, err := client.MoveClusterNodes(ctx, &sagemakersdk.MoveClusterNodesInput{
		SourceClusterArn: aws.String(src), SourceInstanceGroupName: aws.String("g"),
		TargetClusterArn: aws.String(dst), TargetInstanceGroupName: aws.String("h"), InstanceCount: aws.Int32(2),
	})
	require.NoError(t, err)
	assert.Len(t, moved.Successful, 2)

	srcOps, err := client.ListClusterOperations(
		ctx,
		&sagemakersdk.ListClusterOperationsInput{ClusterName: aws.String(srcName)},
	)
	require.NoError(t, err)
	require.Len(t, srcOps.ClusterOperationSummaries, 1)

	op, err := client.DescribeClusterOperation(ctx, &sagemakersdk.DescribeClusterOperationInput{
		ClusterName: aws.String(srcName), OperationId: srcOps.ClusterOperationSummaries[0].OperationId,
	})
	require.NoError(t, err)
	require.Len(t, op.ScalingDetails, 1)
	assert.EqualValues(t, 3, aws.ToInt32(op.ScalingDetails[0].Original.CurrentCount))
	assert.EqualValues(t, 1, aws.ToInt32(op.ScalingDetails[0].Desired.TargetCount))
}

// TestIntegration_SageMaker_EndpointPolicyAndTrainingPlanTargets covers endpoint policies and training plan targets.
func TestIntegration_SageMaker_EndpointPolicyAndTrainingPlanTargets(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	client := createSageMakerIntegClient(t)

	modelName, cfgName, epName := smUnique("integ-pm"), smUnique("integ-pc"), smUnique("integ-pe")
	_, err := client.CreateModel(ctx, &sagemakersdk.CreateModelInput{
		ModelName:        aws.String(modelName),
		ExecutionRoleArn: aws.String(smNewOpsRole),
		PrimaryContainer: &smtypes.ContainerDefinition{
			Image: aws.String("123456789012.dkr.ecr.us-east-1.amazonaws.com/img:latest"),
		},
	})
	require.NoError(t, err)

	_, err = client.CreateEndpointConfig(ctx, &sagemakersdk.CreateEndpointConfigInput{
		EndpointConfigName: aws.String(cfgName),
		ProductionVariants: []smtypes.ProductionVariant{{
			VariantName: aws.String("v"), ModelName: aws.String(modelName),
			InitialInstanceCount: aws.Int32(1), InstanceType: smtypes.ProductionVariantInstanceTypeMlM5Large,
		}},
	})
	require.NoError(t, err)

	_, err = client.CreateEndpoint(
		ctx,
		&sagemakersdk.CreateEndpointInput{EndpointName: aws.String(epName), EndpointConfigName: aws.String(cfgName)},
	)
	require.NoError(t, err)

	t.Cleanup(func() {
		cctx, cancel := cleanupContext(t)
		defer cancel()

		_, _ = client.DeleteEndpoint(cctx, &sagemakersdk.DeleteEndpointInput{EndpointName: aws.String(epName)})
	})

	policy := `{"Version":"2012-10-17","Statement":[{"Effect":"Allow",` +
		`"Principal":{"AWS":"arn:aws:iam::111122223333:root"},"Action":"sagemaker:InvokeEndpoint","Resource":"*"}]}`

	put, err := client.PutEndpointPolicy(
		ctx,
		&sagemakersdk.PutEndpointPolicyInput{EndpointName: aws.String(epName), ResourcePolicy: aws.String(policy)},
	)
	require.NoError(t, err)

	got, err := client.GetEndpointPolicy(ctx, &sagemakersdk.GetEndpointPolicyInput{EndpointName: aws.String(epName)})
	require.NoError(t, err)
	assert.Equal(t, policy, aws.ToString(got.ResourcePolicy))
	assert.Equal(t, aws.ToString(put.EndpointArn), aws.ToString(got.EndpointArn))

	_, err = client.DeleteEndpointPolicy(ctx, &sagemakersdk.DeleteEndpointPolicyInput{EndpointName: aws.String(epName)})
	require.NoError(t, err)

	_, err = client.GetEndpointPolicy(ctx, &sagemakersdk.GetEndpointPolicyInput{EndpointName: aws.String(epName)})
	require.Error(t, err)

	planName := smUnique("integ-plan")
	plan, err := client.CreateTrainingPlan(ctx, &sagemakersdk.CreateTrainingPlanInput{
		TrainingPlanName: aws.String(planName), TrainingPlanOfferingId: aws.String("tpo-trn2-48xlarge-14d"),
	})
	require.NoError(t, err)

	upd, err := client.UpdateTrainingPlan(ctx, &sagemakersdk.UpdateTrainingPlanInput{
		TrainingPlanArn: plan.TrainingPlanArn,
		TargetResources: []smtypes.SageMakerResourceName{
			smtypes.SageMakerResourceNameTrainingJob,
			smtypes.SageMakerResourceNameHyperpodCluster,
			smtypes.SageMakerResourceNameEndpoint,
		},
	})
	require.NoError(t, err)
	assert.Len(t, upd.TargetResources, 3)

	require.Eventually(t, func() bool {
		d, dErr := client.DescribeTrainingPlan(
			ctx,
			&sagemakersdk.DescribeTrainingPlanInput{TrainingPlanName: aws.String(planName)},
		)
		if dErr != nil || len(d.ResourceAssociations) != 3 {
			return false
		}

		for _, a := range d.ResourceAssociations {
			if a.Status != smtypes.ResourceAssociationStatusActive {
				return false
			}
		}

		return true
	}, smNewOpsTimeout, smNewOpsTick)
}
