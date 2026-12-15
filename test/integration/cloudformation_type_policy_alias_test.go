package integration_test

import (
	"encoding/json/v2"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	cloudformationsdk "github.com/aws/aws-sdk-go-v2/service/cloudformation"
	cfntypes "github.com/aws/aws-sdk-go-v2/service/cloudformation/types"
	smithy "github.com/aws/smithy-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

// TestIntegration_CloudFormation_TypePolicyAndStackAlias drives type policies and
// stack aliases through the real SDK.
func TestIntegration_CloudFormation_TypePolicyAndStackAlias(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	client := createCloudFormationClient(t)
	id := cfnStackID()
	typeName := "Integ::Policy::T" + id

	_, err := client.RegisterType(ctx, &cloudformationsdk.RegisterTypeInput{
		TypeName: aws.String(typeName), Type: cfntypes.RegistryTypeResource,
		SchemaHandlerPackage: aws.String("s3://bucket/pkg.zip"),
	})
	require.NoError(t, err)

	described, err := client.DescribeType(ctx, &cloudformationsdk.DescribeTypeInput{
		Type: cfntypes.RegistryTypeResource, TypeName: aws.String(typeName),
	})
	require.NoError(t, err)

	doc, err := json.Marshal(map[string]any{
		"Version": "2012-10-17",
		"Statement": []any{map[string]any{
			"Effect": "Allow", "Action": "cloudformation:DescribeType", "Resource": aws.ToString(described.Arn),
			"Principal": map[string]any{"AWS": []string{"111122223333"}},
		}},
	}, jsonx.V1())
	require.NoError(t, err)

	_, err = client.PutTypePolicy(ctx, &cloudformationsdk.PutTypePolicyInput{
		Type: cfntypes.RegistryTypeResource, TypeName: aws.String(typeName), PolicyDocument: aws.String(string(doc)),
	})
	require.NoError(t, err)

	got, err := client.GetTypePolicy(ctx, &cloudformationsdk.GetTypePolicyInput{
		Type: cfntypes.RegistryTypeResource, TypeName: aws.String(typeName),
	})
	require.NoError(t, err)
	assert.JSONEq(t, string(doc), aws.ToString(got.PolicyDocument))

	_, err = client.DeleteTypePolicy(ctx, &cloudformationsdk.DeleteTypePolicyInput{
		Type: cfntypes.RegistryTypeResource, TypeName: aws.String(typeName),
	})
	require.NoError(t, err)

	_, err = client.GetTypePolicy(ctx, &cloudformationsdk.GetTypePolicyInput{
		Type: cfntypes.RegistryTypeResource, TypeName: aws.String(typeName),
	})

	var apiErr smithy.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, "TypePolicyNotFoundException", apiErr.ErrorCode())

	stackName := "integ-alias-" + id
	alias := "alias-" + id

	_, err = client.CreateStack(ctx, &cloudformationsdk.CreateStackInput{
		StackName:    aws.String(stackName),
		TemplateBody: aws.String(`{"Resources":{"H":{"Type":"AWS::CloudFormation::WaitConditionHandle"}}}`),
	})
	require.NoError(t, err)

	_, err = client.SetAlias(ctx, &cloudformationsdk.SetAliasInput{
		AliasName: aws.String(alias), StackName: aws.String(stackName),
	})
	require.NoError(t, err)

	byAlias, err := client.DescribeStacks(ctx, &cloudformationsdk.DescribeStacksInput{StackName: aws.String(alias)})
	require.NoError(t, err)
	require.Len(t, byAlias.Stacks, 1)
	assert.Equal(t, stackName, aws.ToString(byAlias.Stacks[0].StackName))

	_, err = client.RemoveAlias(ctx, &cloudformationsdk.RemoveAliasInput{AliasName: aws.String(alias)})
	require.NoError(t, err)

	_, err = client.DescribeStacks(ctx, &cloudformationsdk.DescribeStacksInput{StackName: aws.String(alias)})
	require.Error(t, err)
}
