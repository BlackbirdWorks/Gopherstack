package integration_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	redshiftsdk "github.com/aws/aws-sdk-go-v2/service/redshift"
	rstypes "github.com/aws/aws-sdk-go-v2/service/redshift/types"
	rssl "github.com/aws/aws-sdk-go-v2/service/redshiftserverless"
	rssltypes "github.com/aws/aws-sdk-go-v2/service/redshiftserverless/types"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIntegration_Redshift_ExpressAndIdentity(t *testing.T) {
	t.Parallel()

	cfg, err := config.LoadDefaultConfig(
		t.Context(),
		config.WithRegion("us-east-1"),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")),
	)
	require.NoError(t, err)

	classic := redshiftsdk.NewFromConfig(cfg, func(o *redshiftsdk.Options) { o.BaseEndpoint = aws.String(endpoint) })
	serverless := rssl.NewFromConfig(cfg, func(o *rssl.Options) { o.BaseEndpoint = aws.String(endpoint) })
	ctx := t.Context()

	_, err = classic.ModifyAccountAttributes(ctx, &redshiftsdk.ModifyAccountAttributesInput{
		IdentityConfiguration: &rstypes.AccountIdentityConfiguration{
			IdentityFederation: &rstypes.AccountIdentityFederation{Mode: rstypes.IdentityFederationValueDefault},
		},
	})
	require.NoError(t, err)

	got, err := serverless.GetExpressConfiguration(ctx, &rssl.GetExpressConfigurationInput{})
	require.NoError(t, err)
	assert.Equal(t, "express-default", aws.ToString(got.ExpressConfiguration.WorkgroupName))

	upd, err := serverless.UpdateExpressConfiguration(ctx, &rssl.UpdateExpressConfigurationInput{
		ConfigParameters: []rssltypes.ConfigParameter{
			{ParameterKey: aws.String("query_group"), ParameterValue: aws.String("integ")},
		},
	})
	require.NoError(t, err)

	var group string

	for _, p := range upd.ExpressConfiguration.ConfigParameters {
		if aws.ToString(p.ParameterKey) == "query_group" {
			group = aws.ToString(p.ParameterValue)
		}
	}

	assert.Equal(t, "integ", group)

	target := aws.ToString(got.ExpressConfiguration.WorkgroupArn)
	role := "arn:aws:iam::000000000000:role/integ-" + uuid.NewString()[:8]
	principal := &rssltypes.PrincipalInputMemberIam{Value: rssltypes.IamPrincipalInput{Arn: aws.String(role)}}

	_, err = serverless.CreateRoleAssociation(ctx, &rssl.CreateRoleAssociationInput{
		Principal: principal, RoleType: aws.String("sys:monitor"), TargetArn: aws.String(target),
	})
	require.NoError(t, err)

	listed, err := serverless.ListRoleAssociations(ctx, &rssl.ListRoleAssociationsInput{
		TargetArn: aws.String(target), RoleType: aws.String("sys:monitor"),
	})
	require.NoError(t, err)
	require.NotEmpty(t, listed.RoleAssociations)

	_, err = serverless.DeleteRoleAssociation(ctx, &rssl.DeleteRoleAssociationInput{
		Principal: principal, RoleType: aws.String("sys:monitor"), TargetArn: aws.String(target),
	})
	require.NoError(t, err)
}
