package integration_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	agentcoresdk "github.com/aws/aws-sdk-go-v2/service/bedrockagentcore"
	agentcoretypes "github.com/aws/aws-sdk-go-v2/service/bedrockagentcore/types"
	controlsdk "github.com/aws/aws-sdk-go-v2/service/bedrockagentcorecontrol"
	controltypes "github.com/aws/aws-sdk-go-v2/service/bedrockagentcorecontrol/types"
	iamsdk "github.com/aws/aws-sdk-go-v2/service/iam"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const agentCoreTrust = `{"Version":"2012-10-17","Statement":[{"Effect":"Allow",` +
	`"Principal":{"Service":"bedrock-agentcore.amazonaws.com"},"Action":"sts:AssumeRole"}]}`

func TestIntegration_BedrockAgentCore_ABTestAndRegistrySearch(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	cfg := agentCoreConfig(t)
	control := controlsdk.NewFromConfig(cfg, func(o *controlsdk.Options) { o.BaseEndpoint = aws.String(endpoint) })
	data := agentcoresdk.NewFromConfig(cfg, func(o *agentcoresdk.Options) { o.BaseEndpoint = aws.String(endpoint) })
	suffix := uuid.NewString()[:8]

	role, err := createIAMClient(t).CreateRole(ctx, &iamsdk.CreateRoleInput{
		RoleName: aws.String("ab-" + suffix), AssumeRolePolicyDocument: aws.String(agentCoreTrust),
	})
	require.NoError(t, err)

	gw, err := control.CreateGateway(ctx, &controlsdk.CreateGatewayInput{
		Name: aws.String("gw-" + suffix), RoleArn: role.Role.Arn, ProtocolType: controltypes.GatewayProtocolTypeMcp,
		AuthorizerType: controltypes.AuthorizerTypeNone,
	})
	require.NoError(t, err)

	target := func(name string, weight int32) agentcoretypes.Variant {
		return agentcoretypes.Variant{
			Name: aws.String(name), Weight: aws.Int32(weight),
			VariantConfiguration: &agentcoretypes.VariantConfiguration{
				Target: &agentcoretypes.TargetRef{Name: aws.String("t-" + name)},
			},
		}
	}

	created, err := data.CreateABTest(ctx, &agentcoresdk.CreateABTestInput{
		Name: aws.String("ab_" + suffix), GatewayArn: gw.GatewayArn, RoleArn: role.Role.Arn,
		Variants: []agentcoretypes.Variant{target("C", 70), target("T1", 30)},
		EvaluationConfig: &agentcoretypes.ABTestEvaluationConfigMemberOnlineEvaluationConfigArn{
			Value: "arn:aws:bedrock-agentcore:us-east-1:000000000000:online-evaluation-config/e-" + suffix,
		},
		EnableOnCreate: aws.Bool(true),
	})
	require.NoError(t, err)
	assert.Equal(t, agentcoretypes.ABTestExecutionStatusRunning, created.ExecutionStatus)

	got, err := data.GetABTest(ctx, &agentcoresdk.GetABTestInput{AbTestId: created.AbTestId})
	require.NoError(t, err)
	assert.Equal(t, aws.ToString(gw.GatewayArn), aws.ToString(got.GatewayArn))
	assert.NotNil(t, got.StartedAt)

	_, err = data.UpdateABTest(ctx, &agentcoresdk.UpdateABTestInput{
		AbTestId: created.AbTestId, ExecutionStatus: agentcoretypes.ABTestExecutionStatusPaused,
	})
	require.NoError(t, err)

	list, err := data.ListABTests(ctx, &agentcoresdk.ListABTestsInput{})
	require.NoError(t, err)

	var seen bool

	for _, s := range list.AbTests {
		seen = seen || aws.ToString(s.AbTestId) == aws.ToString(created.AbTestId)
	}

	assert.True(t, seen)

	_, err = data.DeleteABTest(ctx, &agentcoresdk.DeleteABTestInput{AbTestId: created.AbTestId})
	require.NoError(t, err)

	reg, err := control.CreateRegistry(ctx, &controlsdk.CreateRegistryInput{Name: aws.String("reg_" + suffix)})
	require.NoError(t, err)

	arn := aws.ToString(reg.RegistryArn)
	regID := arn[len(arn)-len(regIDSuffix(arn)):]

	rec, err := control.CreateRegistryRecord(ctx, &controlsdk.CreateRegistryRecordInput{
		RegistryId: aws.String(
			regID,
		), Name: aws.String("weather_" + suffix), DescriptorType: controltypes.DescriptorTypeCustom,
		Description: aws.String("forecast service"),
		Descriptors: &controltypes.Descriptors{
			Custom: &controltypes.CustomDescriptor{InlineContent: aws.String(`{"a":1}`)},
		},
	})
	require.NoError(t, err)

	recID := regIDSuffix(aws.ToString(rec.RecordArn))

	_, err = control.SubmitRegistryRecordForApproval(ctx, &controlsdk.SubmitRegistryRecordForApprovalInput{
		RegistryId: aws.String(regID), RecordId: aws.String(recID),
	})
	require.NoError(t, err)

	_, err = control.UpdateRegistryRecordStatus(ctx, &controlsdk.UpdateRegistryRecordStatusInput{
		RegistryId: aws.String(regID), RecordId: aws.String(recID),
		Status: controltypes.RegistryRecordStatusApproved, StatusReason: aws.String("ok"),
	})
	require.NoError(t, err)

	found, err := data.SearchRegistryRecords(ctx, &agentcoresdk.SearchRegistryRecordsInput{
		RegistryIds: []string{regID}, SearchQuery: aws.String("forecast"),
	})
	require.NoError(t, err)
	require.Len(t, found.RegistryRecords, 1)
	assert.Equal(t, recID, aws.ToString(found.RegistryRecords[0].RecordId))
}

func regIDSuffix(arn string) string {
	for i := len(arn) - 1; i >= 0; i-- {
		if arn[i] == '/' {
			return arn[i+1:]
		}
	}

	return arn
}
