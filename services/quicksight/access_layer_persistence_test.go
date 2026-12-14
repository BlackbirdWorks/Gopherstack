package quicksight_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	quicksightsdk "github.com/aws/aws-sdk-go-v2/service/quicksight"
	"github.com/aws/aws-sdk-go-v2/service/quicksight/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/quicksight"
)

func TestAccessLayerSnapshotRestore(t *testing.T) {
	t.Parallel()

	src, c := newAccessLayerBackendClient(t)
	ctx := t.Context()

	policy := mustCustomPermissions(t, src, "p")
	alice := accessLayerPrincipal("user", "alice")

	_, err := c.PutPolicyAssignment(ctx, &quicksightsdk.PutPolicyAssignmentInput{
		AccountId: aws.String(accessLayerAccount), PolicyArn: aws.String(policy), PrincipalArn: alice,
	})
	require.NoError(t, err)

	app := createApp(t, c, "app-1")
	createConnector(t, c, "conn-1")

	_, err = c.UpdateInboundConnectorApplicationAssociations(
		ctx,
		&quicksightsdk.UpdateInboundConnectorApplicationAssociationsInput{
			AwsAccountId: aws.String(accessLayerAccount), InboundConnectorId: aws.String("conn-1"),
			AssociateAccessControlApplications: []string{aws.ToString(app.Arn)},
		},
	)
	require.NoError(t, err)

	createTestKnowledgeBase(t, c)

	_, err = c.CreateKnowledgeBaseRefreshSchedule(ctx, &quicksightsdk.CreateKnowledgeBaseRefreshScheduleInput{
		AwsAccountId: aws.String(accessLayerAccount), KnowledgeBaseId: aws.String("kb-1"), ScheduleId: aws.String("s1"),
		ScheduleFrequency: &types.KnowledgeBaseRefreshFrequency{Interval: types.KbRefreshIntervalDaily},
		State:             types.ScheduleStateEnabled,
	})
	require.NoError(t, err)

	_, err = c.UpdateResourcePermissions(ctx, &quicksightsdk.UpdateResourcePermissionsInput{
		AwsAccountId: aws.String(accessLayerAccount), RoleType: types.ServiceRoleTypeCustomerManaged,
		CustomerManagedRoleArn: aws.String("arn:aws:iam::000000000000:role/qs"),
	})
	require.NoError(t, err)

	dst := quicksight.NewInMemoryBackend(accessLayerAccount, rtQSTestRegion)
	require.NoError(t, dst.Restore(ctx, src.Snapshot(ctx)))

	c2 := newTestQuickSightClient(t, quicksight.NewHandler(dst))

	got, err := c2.GetPolicyAssignment(ctx, &quicksightsdk.GetPolicyAssignmentInput{
		AccountId: aws.String(accessLayerAccount), PolicyType: types.PolicyTypeCustomPermissions, PrincipalArn: alice,
	})
	require.NoError(t, err)
	assert.Equal(t, policy, aws.ToString(got.PolicyArn))

	desc, err := c2.DescribeAccessControlApplication(ctx, &quicksightsdk.DescribeAccessControlApplicationInput{
		AwsAccountId: aws.String(accessLayerAccount), ApplicationId: aws.String("app-1"),
	})
	require.NoError(t, err)
	assert.Equal(t, "app app-1", aws.ToString(desc.AccessControlApplication.Name))

	assocs, err := c2.ListInboundConnectorApplicationAssociations(
		ctx,
		&quicksightsdk.ListInboundConnectorApplicationAssociationsInput{
			AwsAccountId: aws.String(accessLayerAccount), InboundConnectorId: aws.String("conn-1"),
		},
	)
	require.NoError(t, err)
	assert.Len(t, assocs.ApplicationAssociations, 1)

	sched, err := c2.DescribeKnowledgeBaseRefreshSchedule(ctx, &quicksightsdk.DescribeKnowledgeBaseRefreshScheduleInput{
		AwsAccountId: aws.String(accessLayerAccount), KnowledgeBaseId: aws.String("kb-1"), ScheduleId: aws.String("s1"),
	})
	require.NoError(t, err)
	assert.Equal(t, types.ScheduleStateEnabled, sched.Schedule.State)

	perm, err := c2.DescribeResourcePermissions(ctx, &quicksightsdk.DescribeResourcePermissionsInput{
		AwsAccountId: aws.String(accessLayerAccount),
	})
	require.NoError(t, err)
	assert.Equal(t, "arn:aws:iam::000000000000:role/qs", aws.ToString(perm.CustomerManagedRoleArn))
}
