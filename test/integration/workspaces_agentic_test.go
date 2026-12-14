package integration_test

import (
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	workspacessdk "github.com/aws/aws-sdk-go-v2/service/workspaces"
	workspacestypes "github.com/aws/aws-sdk-go-v2/service/workspaces/types"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestIntegration_WorkSpaces_AgenticPersonaLifecycle drives account setup, connector activation,
// contexts, enforced policies and personas through the real SDK.
func TestIntegration_WorkSpaces_AgenticPersonaLifecycle(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	client := createWorkSpacesClient(t)
	suffix := uuid.NewString()[:8]

	_, err := client.StartAgenticAccountSetup(ctx, &workspacessdk.StartAgenticAccountSetupInput{})
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		g, gErr := client.GetAgenticAccountSetup(ctx, &workspacessdk.GetAgenticAccountSetupInput{})

		return gErr == nil && g.AgenticAccountSetup != nil &&
			g.AgenticAccountSetup.Status == workspacestypes.AgenticAccountSetupStatusReady
	}, 15*time.Second, 100*time.Millisecond, "account setup should reach READY")

	models, err := client.ListSupportedModels(ctx, &workspacessdk.ListSupportedModelsInput{})
	require.NoError(t, err)
	require.NotEmpty(t, models.ModelSummaries)

	_, err = client.UpdateAgenticConnectorActivationStatus(
		ctx,
		&workspacessdk.UpdateAgenticConnectorActivationStatusInput{
			AgenticConnectorId: aws.String("filesystem"),
			ActivationStatus:   workspacestypes.AgenticConnectorTargetActivationStatusActivated,
		},
	)
	require.NoError(t, err)

	agenticCtx, err := client.CreateAgenticContext(ctx, &workspacessdk.CreateAgenticContextInput{
		Name:           aws.String("integ-ctx-" + suffix),
		ContextType:    workspacestypes.AgenticContextTypeSteering,
		TargetFilePath: aws.String("steer-" + suffix + ".md"),
		ContextBody:    aws.String("# steer"),
	})
	require.NoError(t, err)

	ctxID := aws.ToString(agenticCtx.AgenticContextId)

	persona, err := client.CreateAgenticPersonaConfiguration(ctx, &workspacessdk.CreateAgenticPersonaConfigurationInput{
		Name:                aws.String("integ-persona-" + suffix),
		ModelIds:            []string{"amazon.nova-pro-v1:0"},
		AgenticConnectorIds: []string{"filesystem"},
		AgenticContextIds:   []string{ctxID},
	})
	require.NoError(t, err)

	personaID := aws.ToString(persona.AgenticPersonaConfigurationId)

	got, err := client.BatchGetAgenticPersonaConfiguration(ctx, &workspacessdk.BatchGetAgenticPersonaConfigurationInput{
		AgenticPersonaConfigurationIds: []string{personaID},
	})
	require.NoError(t, err)
	require.Len(t, got.AgenticPersonaConfigurations, 1)
	assert.Equal(t, []string{ctxID}, got.AgenticPersonaConfigurations[0].AgenticContextIds)

	_, err = client.DeleteAgenticContext(
		ctx,
		&workspacessdk.DeleteAgenticContextInput{AgenticContextId: aws.String(ctxID)},
	)
	require.Error(t, err, "a context referenced by a persona cannot be deleted")

	_, err = client.DeleteAgenticPersonaConfiguration(ctx, &workspacessdk.DeleteAgenticPersonaConfigurationInput{
		AgenticPersonaConfigurationId: aws.String(personaID),
	})
	require.NoError(t, err)

	_, err = client.DeleteAgenticContext(
		ctx,
		&workspacessdk.DeleteAgenticContextInput{AgenticContextId: aws.String(ctxID)},
	)
	require.NoError(t, err)
}
