package integration_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	bedrocksdk "github.com/aws/aws-sdk-go-v2/service/bedrock"
	bedrocktypes "github.com/aws/aws-sdk-go-v2/service/bedrock/types"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestIntegration_Bedrock_TrustedAccessPrograms drives program resolution,
// enrollment and application handoff through the real SDK.
func TestIntegration_Bedrock_TrustedAccessPrograms(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	client := createBedrockClient(t)

	proj, err := client.CreateProject(ctx, &bedrocksdk.CreateProjectInput{
		Name: aws.String("integ-ta-" + uuid.NewString()[:8]),
	})
	require.NoError(t, err)

	list, err := client.ListTrustedAccessPrograms(ctx, &bedrocksdk.ListTrustedAccessProgramsInput{
		ProjectIdentifier: proj.Id,
	})
	require.NoError(t, err)
	assert.NotEmpty(t, list.ProgramSummaries)

	_, err = client.PutTrustedAccessProgramAccountEnrollment(ctx,
		&bedrocksdk.PutTrustedAccessProgramAccountEnrollmentInput{
			ProgramIdentifier: aws.String("demo-requestable"), OptIn: bedrocktypes.TrustedAccessProgramOptInEnabled,
		})
	require.Error(t, err, "unapproved program cannot be enabled")

	_, err = client.PutTrustedAccessProgramProjectEnrollment(ctx,
		&bedrocksdk.PutTrustedAccessProgramProjectEnrollmentInput{
			ProgramIdentifier: aws.String("demo-account-approved"), ProjectIdentifier: proj.Arn,
			OptIn: bedrocktypes.TrustedAccessProgramOptInEnabled,
		})
	require.NoError(t, err)

	got, err := client.GetTrustedAccessProgram(ctx, &bedrocksdk.GetTrustedAccessProgramInput{
		ProgramIdentifier: aws.String("demo-account-approved"), ProjectIdentifier: proj.Id,
	})
	require.NoError(t, err)
	assert.Equal(t, bedrocktypes.TrustedAccessProgramStatusEnabled, got.Status)
	assert.Equal(t, bedrocktypes.TrustedAccessProgramScopeProject, got.Source)

	org, err := client.GetTrustedAccessProgramOrganizationEnrollment(
		ctx,
		&bedrocksdk.GetTrustedAccessProgramOrganizationEnrollmentInput{
			ProgramIdentifier: aws.String("demo-org-approved"),
		},
	)
	require.NoError(t, err)
	assert.NotEmpty(t, org.OptIn)

	app, err := client.StartTrustedAccessProgramProjectApplication(ctx,
		&bedrocksdk.StartTrustedAccessProgramProjectApplicationInput{
			ProgramIdentifier: aws.String("demo-requestable"), ProjectIdentifier: proj.Id,
		})
	require.NoError(t, err)

	hand, ok := app.Result.(*bedrocktypes.TrustedAccessProgramApplicationResultMemberProviderHandoff)
	require.True(t, ok)
	assert.NotEmpty(t, aws.ToString(hand.Value.ApplicationToken))
}
