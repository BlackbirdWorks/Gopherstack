package integration_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	quicksightsdk "github.com/aws/aws-sdk-go-v2/service/quicksight"
	qstypes "github.com/aws/aws-sdk-go-v2/service/quicksight/types"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestIntegration_QuickSight_AccessLayer drives policy assignments, access control applications,
// inbound connectors, knowledge base refresh schedules and resource permissions through the real SDK.
func TestIntegration_QuickSight_AccessLayer(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	client := createQuickSightClient(t)
	suffix := uuid.NewString()[:8]
	acct := aws.String(quicksightAccountID)

	cp, err := client.CreateCustomPermissions(ctx, &quicksightsdk.CreateCustomPermissionsInput{
		AwsAccountId: acct, CustomPermissionsName: aws.String("integ-" + suffix),
		Capabilities: &qstypes.Capabilities{},
	})
	require.NoError(t, err)

	principal := aws.String("arn:aws:quicksight:us-east-1:" + quicksightAccountID + ":user/default/integ-" + suffix)

	put, err := client.PutPolicyAssignment(ctx, &quicksightsdk.PutPolicyAssignmentInput{
		AccountId: acct, PolicyArn: cp.Arn, PrincipalArn: principal,
	})
	require.NoError(t, err)
	assert.EqualValues(t, 1, aws.ToInt64(put.Revision))

	got, err := client.GetPolicyAssignment(ctx, &quicksightsdk.GetPolicyAssignmentInput{
		AccountId: acct, PolicyType: qstypes.PolicyTypeCustomPermissions, PrincipalArn: principal,
	})
	require.NoError(t, err)
	assert.Equal(t, aws.ToString(cp.Arn), aws.ToString(got.PolicyArn))

	principals, err := client.ListPrincipalsForPolicy(
		ctx,
		&quicksightsdk.ListPrincipalsForPolicyInput{AccountId: acct, PolicyArn: cp.Arn},
	)
	require.NoError(t, err)
	require.Len(t, principals.Principals, 1)

	_, err = client.DeletePolicyAssignment(ctx, &quicksightsdk.DeletePolicyAssignmentInput{
		AccountId: acct, PolicyArn: cp.Arn, PrincipalArn: principal,
	})
	require.NoError(t, err)

	appID := aws.String("app-" + suffix)

	app, err := client.CreateAccessControlApplication(ctx, &quicksightsdk.CreateAccessControlApplicationInput{
		AwsAccountId: acct, ApplicationId: appID, Name: appID, Namespace: aws.String("default"),
		AuthenticationType: qstypes.AccessControlApplicationAuthenticationTypeOidc,
		IdpAuthorizingConfiguration: &qstypes.IdpAuthorizingConfigInput{
			IdpAuthorizingType: qstypes.IdpAuthorizingTypeExternalIdpPublicAuthCode,
			IdpAuthorizingConfigurationDetailInput: &qstypes.IdpAuthorizingConfigurationDetailInputMemberExternalIdpPublicAuthCode{ //nolint:lll // SDK union member type name
				Value: qstypes.ExternalIdpPublicAuthCodeAuthorizingConfig{
					ClientId: aws.String("client"), IssuerUrl: aws.String("https://idp.example.com"),
				},
			},
		},
		QuickAuthenticationConfiguration: &qstypes.QuickAuthenticationConfigInput{
			QuickAuthenticationType: qstypes.QuickAuthenticationTypeQuickManagedPublicAuthCode,
			QuickAuthenticationConfigurationDetailInput: &qstypes.QuickAuthenticationConfigurationDetailInputMemberQuickManagedPublicAuthCode{ //nolint:lll // SDK union member type name
				Value: qstypes.QuickManagedAuthCodeQuickAuthenticationConfigInput{
					RedirectUris: []string{"https://app.example.com"},
				},
			},
		},
	})
	require.NoError(t, err)

	connID := aws.String("conn-" + suffix)

	_, err = client.CreateInboundConnector(ctx, &quicksightsdk.CreateInboundConnectorInput{
		AwsAccountId:       acct,
		InboundConnectorId: connID,
		Name:               connID,
		InboundConnectorConfiguration: &qstypes.InboundConnectorConfig{
			InboundConnectorType: qstypes.InboundConnectorTypeQuickDesktop,
		},
	})
	require.NoError(t, err)

	_, err = client.UpdateInboundConnectorApplicationAssociations(
		ctx,
		&quicksightsdk.UpdateInboundConnectorApplicationAssociationsInput{
			AwsAccountId:                       acct,
			InboundConnectorId:                 connID,
			AssociateAccessControlApplications: []string{aws.ToString(app.Arn)},
		},
	)
	require.NoError(t, err)

	assocs, err := client.ListInboundConnectorApplicationAssociations(
		ctx,
		&quicksightsdk.ListInboundConnectorApplicationAssociationsInput{
			AwsAccountId: acct, InboundConnectorId: connID,
		},
	)
	require.NoError(t, err)
	assert.Len(t, assocs.ApplicationAssociations, 1)

	_, err = client.DeleteInboundConnector(
		ctx,
		&quicksightsdk.DeleteInboundConnectorInput{AwsAccountId: acct, InboundConnectorId: connID},
	)
	require.NoError(t, err)

	_, err = client.DeleteAccessControlApplication(
		ctx,
		&quicksightsdk.DeleteAccessControlApplicationInput{AwsAccountId: acct, ApplicationId: appID},
	)
	require.NoError(t, err)

	kbID := aws.String("kb-" + suffix)

	_, err = client.CreateKnowledgeBase(ctx, &quicksightsdk.CreateKnowledgeBaseInput{
		AwsAccountId:    acct,
		KnowledgeBaseId: kbID,
		Name:            kbID,
		DataSourceArn: aws.String(
			"arn:aws:quicksight:us-east-1:" + quicksightAccountID + ":datasource/ds",
		),
		KnowledgeBaseConfiguration: &qstypes.KnowledgeBaseConfiguration{
			TemplateConfiguration: &qstypes.KbTemplateConfiguration{},
		},
	})
	require.NoError(t, err)

	_, err = client.CreateKnowledgeBaseRefreshSchedule(ctx, &quicksightsdk.CreateKnowledgeBaseRefreshScheduleInput{
		AwsAccountId: acct, KnowledgeBaseId: kbID, ScheduleId: aws.String("daily"), State: qstypes.ScheduleStateEnabled,
		ScheduleFrequency: &qstypes.KnowledgeBaseRefreshFrequency{Interval: qstypes.KbRefreshIntervalDaily},
	})
	require.NoError(t, err)

	schedules, err := client.ListKnowledgeBaseRefreshSchedules(
		ctx,
		&quicksightsdk.ListKnowledgeBaseRefreshSchedulesInput{
			AwsAccountId: acct, KnowledgeBaseId: kbID,
		},
	)
	require.NoError(t, err)
	assert.Len(t, schedules.ScheduleSummaries, 1)

	_, err = client.UpdateResourcePermissions(ctx, &quicksightsdk.UpdateResourcePermissionsInput{
		AwsAccountId: acct, RoleType: qstypes.ServiceRoleTypeCustomerManaged,
		CustomerManagedRoleArn: aws.String("arn:aws:iam::" + quicksightAccountID + ":role/integ-" + suffix),
	})
	require.NoError(t, err)

	perms, err := client.DescribeResourcePermissions(
		ctx,
		&quicksightsdk.DescribeResourcePermissionsInput{AwsAccountId: acct},
	)
	require.NoError(t, err)
	assert.Equal(t, qstypes.ServiceRoleTypeCustomerManaged, perms.RoleType)
}
