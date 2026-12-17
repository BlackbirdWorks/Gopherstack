package bedrockagentcore_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	sdk "github.com/aws/aws-sdk-go-v2/service/bedrockagentcore"
	"github.com/aws/aws-sdk-go-v2/service/bedrockagentcore/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testGateway = "arn:aws:bedrock-agentcore:us-east-1:000000000000:gateway/gw-1"
	testRole    = "arn:aws:iam::000000000000:role/ab"
)

func abFixture(t *testing.T) *fixture {
	t.Helper()

	ctl := defaultControl()
	ctl.gateways = map[string]bool{testGateway: true}

	return newFixture(t, ctl)
}

func abVariants(control, treatment int32) []types.Variant {
	cfg := func(target string) *types.VariantConfiguration {
		return &types.VariantConfiguration{Target: &types.TargetRef{Name: aws.String(target)}}
	}

	return []types.Variant{
		{Name: aws.String("C"), Weight: aws.Int32(control), VariantConfiguration: cfg("v1")},
		{Name: aws.String("T1"), Weight: aws.Int32(treatment), VariantConfiguration: cfg("v2")},
	}
}

func abInput(name string) *sdk.CreateABTestInput {
	return &sdk.CreateABTestInput{
		Name: aws.String(name), GatewayArn: aws.String(testGateway), RoleArn: aws.String(testRole),
		Variants: abVariants(50, 50),
		EvaluationConfig: &types.ABTestEvaluationConfigMemberOnlineEvaluationConfigArn{
			Value: "arn:aws:bedrock-agentcore:us-east-1:000000000000:online-evaluation-config/e1",
		},
	}
}

func TestABTestLifecycle(t *testing.T) {
	t.Parallel()

	f := abFixture(t)
	ctx := t.Context()

	created, err := f.client.CreateABTest(ctx, abInput("first"))
	require.NoError(t, err)
	assert.Equal(t, types.ABTestExecutionStatusNotStarted, created.ExecutionStatus)
	assert.Equal(t, types.ABTestStatusActive, created.Status)

	id := created.AbTestId

	run, err := f.client.UpdateABTest(ctx, &sdk.UpdateABTestInput{
		AbTestId: id, ExecutionStatus: types.ABTestExecutionStatusRunning, Description: aws.String("d"),
	})
	require.NoError(t, err)
	assert.Equal(t, types.ABTestExecutionStatusRunning, run.ExecutionStatus)

	got, err := f.client.GetABTest(ctx, &sdk.GetABTestInput{AbTestId: id})
	require.NoError(t, err)
	assert.Equal(t, "d", aws.ToString(got.Description))
	assert.NotNil(t, got.StartedAt)
	assert.NotEmpty(t, aws.ToString(got.CurrentRunId))
	assert.Len(t, got.Variants, 2)

	_, err = f.client.UpdateABTest(ctx, &sdk.UpdateABTestInput{
		AbTestId: id, ExecutionStatus: types.ABTestExecutionStatusStopped,
	})
	require.NoError(t, err)

	_, err = f.client.UpdateABTest(ctx, &sdk.UpdateABTestInput{
		AbTestId: id, ExecutionStatus: types.ABTestExecutionStatusRunning,
	})
	assert.Equal(t, "ConflictException", apiCode(err), "a stopped test cannot restart")

	list, err := f.client.ListABTests(ctx, &sdk.ListABTestsInput{})
	require.NoError(t, err)
	require.Len(t, list.AbTests, 1)

	del, err := f.client.DeleteABTest(ctx, &sdk.DeleteABTestInput{AbTestId: id})
	require.NoError(t, err)
	assert.Equal(t, types.ABTestStatusDeleting, del.Status)

	_, err = f.client.GetABTest(ctx, &sdk.GetABTestInput{AbTestId: id})
	assert.Equal(t, "ResourceNotFoundException", apiCode(err))
}

func TestABTestCreateErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		mutate func(*sdk.CreateABTestInput)
		name   string
		code   string
	}{
		{name: "weights", code: "ValidationException", mutate: func(in *sdk.CreateABTestInput) {
			in.Variants = abVariants(60, 50)
		}},
		{name: "one variant", code: "ValidationException", mutate: func(in *sdk.CreateABTestInput) {
			in.Variants = abVariants(100, 0)[:1]
		}},
		{name: "unknown gateway", code: "ResourceNotFoundException", mutate: func(in *sdk.CreateABTestInput) {
			in.GatewayArn = aws.String("arn:aws:bedrock-agentcore:us-east-1:000000000000:gateway/none")
		}},
		{name: "empty variant config", code: "ValidationException", mutate: func(in *sdk.CreateABTestInput) {
			in.Variants[0].VariantConfiguration = &types.VariantConfiguration{}
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := abFixture(t)
			in := abInput("x")
			tt.mutate(in)

			_, err := f.client.CreateABTest(t.Context(), in)
			assert.Equal(t, tt.code, apiCode(err))
		})
	}
}

func TestABTestNameUnique(t *testing.T) {
	t.Parallel()

	f := abFixture(t)

	_, err := f.client.CreateABTest(t.Context(), abInput("dup"))
	require.NoError(t, err)

	_, err = f.client.CreateABTest(t.Context(), abInput("dup"))
	assert.Equal(t, "ConflictException", apiCode(err))
}

func TestABTestEnableOnCreateAndPaging(t *testing.T) {
	t.Parallel()

	f := abFixture(t)
	ctx := t.Context()

	in := abInput("running")
	in.EnableOnCreate = aws.Bool(true)

	out, err := f.client.CreateABTest(ctx, in)
	require.NoError(t, err)
	assert.Equal(t, types.ABTestExecutionStatusRunning, out.ExecutionStatus)

	_, err = f.client.CreateABTest(ctx, abInput("second"))
	require.NoError(t, err)

	first, err := f.client.ListABTests(ctx, &sdk.ListABTestsInput{MaxResults: aws.Int32(1)})
	require.NoError(t, err)
	require.Len(t, first.AbTests, 1)
	require.NotNil(t, first.NextToken)

	next, err := f.client.ListABTests(ctx, &sdk.ListABTestsInput{MaxResults: aws.Int32(1), NextToken: first.NextToken})
	require.NoError(t, err)
	require.Len(t, next.AbTests, 1)
	assert.NotEqual(t, aws.ToString(first.AbTests[0].AbTestId), aws.ToString(next.AbTests[0].AbTestId))
}
