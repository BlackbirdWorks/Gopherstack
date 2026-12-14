package workspaces_test

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	wssdk "github.com/aws/aws-sdk-go-v2/service/workspaces"
	"github.com/aws/aws-sdk-go-v2/service/workspaces/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func getAgenticConfig(t *testing.T, client *wssdk.Client, ws string) *types.AgenticWorkspaceConfiguration {
	t.Helper()

	out, err := client.GetAgenticWorkspaceConfiguration(t.Context(), &wssdk.GetAgenticWorkspaceConfigurationInput{
		WorkspaceId: aws.String(ws),
	})
	require.NoError(t, err)

	return out.AgenticWorkspaceConfiguration
}

func modelIDsOf(models []types.WorkspaceModel) []string {
	ids := make([]string, 0, len(models))
	for _, m := range models {
		ids = append(ids, aws.ToString(m.Id))
	}

	return ids
}

func TestAgenticWorkspaceConfiguration_Defaults(t *testing.T) {
	t.Parallel()

	client := newTestHandlerAndClient(t)
	ws := createSDKWorkspace(t, client)

	cfg := getAgenticConfig(t, client, ws)
	assert.Equal(t, "claude-code", aws.ToString(cfg.AgentRuntime.Id))
	assert.Equal(t, "Claude Code", aws.ToString(cfg.AgentRuntime.Name))
	assert.Equal(t, []string{testModelNova}, modelIDsOf(cfg.Models))
	assert.Equal(t, types.AgenticManagementModeAmazonManaged, cfg.AgenticManagementMode)
	assert.Empty(t, cfg.Connectors)
	assert.Empty(t, cfg.Contexts)
	assert.Nil(t, cfg.AgentEnforcedPolicy)
	assert.Nil(t, cfg.WorkspaceEnforcedPolicy)
	require.NotNil(t, cfg.AgenticRuntimeState)

	_, err := client.GetAgenticWorkspaceConfiguration(t.Context(), &wssdk.GetAgenticWorkspaceConfigurationInput{
		WorkspaceId: aws.String("ws-missing"),
	})
	assert.True(t, isNotFound(err))
}

func TestAgenticWorkspaceConfiguration_Associations(t *testing.T) {
	t.Parallel()

	client := newTestHandlerAndClient(t)
	ws := createSDKWorkspace(t, client)

	_, err := client.AssociateAccountModels(t.Context(), &wssdk.AssociateAccountModelsInput{
		ModelIds: []string{testModelLite, testModelSonet},
	})
	require.NoError(t, err)
	activateConnector(t, client, "filesystem")

	ctxID := createCtx(t, client, "wf", types.AgenticContextTypeWorkflow)

	_, err = client.AssociateWorkspaceModels(t.Context(), &wssdk.AssociateWorkspaceModelsInput{
		WorkspaceId: aws.String(ws), ModelIds: []string{testModelSonet, testModelNova},
	})
	require.NoError(t, err)

	_, err = client.AssociateWorkspaceAgenticConnectors(t.Context(), &wssdk.AssociateWorkspaceAgenticConnectorsInput{
		WorkspaceId: aws.String(ws), AgenticConnectorIds: []string{"filesystem"},
	})
	require.NoError(t, err)

	_, err = client.AssociateWorkspaceAgenticContexts(t.Context(), &wssdk.AssociateWorkspaceAgenticContextsInput{
		WorkspaceId: aws.String(ws), AgenticContextIds: []string{ctxID},
	})
	require.NoError(t, err)

	for name, ops := range policyKinds() {
		require.NoError(t, ops.associate(t.Context(), client, ws, ops.amazonID), name)
	}

	cfg := getAgenticConfig(t, client, ws)
	assert.Equal(t, []string{testModelNova, testModelSonet}, modelIDsOf(cfg.Models))
	require.Len(t, cfg.Connectors, 1)
	assert.Equal(t, "Filesystem", aws.ToString(cfg.Connectors[0].Name))
	require.Len(t, cfg.Contexts, 1)
	assert.Equal(t, "wf.md", aws.ToString(cfg.Contexts[0].FileName))
	assert.Equal(t, types.AgenticContextTypeWorkflow, cfg.Contexts[0].ContextType)
	require.NotNil(t, cfg.AgentEnforcedPolicy)
	assert.Equal(t, types.EnforcedPolicySyncStatusInSync, cfg.AgentEnforcedPolicy.SyncStatus)
	require.NotNil(t, cfg.WorkspaceEnforcedPolicy)

	var conflict *types.ConflictException

	_, err = client.DeleteAgenticContext(
		t.Context(),
		&wssdk.DeleteAgenticContextInput{AgenticContextId: aws.String(ctxID)},
	)
	require.ErrorAs(t, err, &conflict)
	assert.Equal(t, ws, aws.ToString(conflict.ResourceId))

	_, err = client.DisassociateWorkspaceAgenticContexts(t.Context(), &wssdk.DisassociateWorkspaceAgenticContextsInput{
		WorkspaceId: aws.String(ws), AgenticContextIds: []string{ctxID, "never-associated"},
	})
	require.NoError(t, err)

	_, err = client.DisassociateWorkspaceAgenticConnectors(
		t.Context(),
		&wssdk.DisassociateWorkspaceAgenticConnectorsInput{
			WorkspaceId: aws.String(ws), AgenticConnectorIds: []string{"filesystem"},
		},
	)
	require.NoError(t, err)

	_, err = client.DisassociateWorkspaceModels(t.Context(), &wssdk.DisassociateWorkspaceModelsInput{
		WorkspaceId: aws.String(ws), ModelIds: []string{testModelSonet},
	})
	require.NoError(t, err)

	cfg = getAgenticConfig(t, client, ws)
	assert.Equal(t, []string{testModelNova}, modelIDsOf(cfg.Models))
	assert.Empty(t, cfg.Connectors)
	assert.Empty(t, cfg.Contexts)

	_, err = client.DeleteAgenticContext(
		t.Context(),
		&wssdk.DeleteAgenticContextInput{AgenticContextId: aws.String(ctxID)},
	)
	require.NoError(t, err)
}

func TestAgenticWorkspaceAssociations_Errors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		run  func(ctx context.Context, c *wssdk.Client, ws string) error
		want func(error) bool
		name string
	}{
		{
			name: "model not on account list",
			want: isValidation,
			run: func(ctx context.Context, c *wssdk.Client, ws string) error {
				_, err := c.AssociateWorkspaceModels(ctx, &wssdk.AssociateWorkspaceModelsInput{
					WorkspaceId: aws.String(ws), ModelIds: []string{testModelLite},
				})

				return err
			},
		},
		{name: "last model", want: isValidation, run: func(ctx context.Context, c *wssdk.Client, ws string) error {
			_, err := c.DisassociateWorkspaceModels(ctx, &wssdk.DisassociateWorkspaceModelsInput{
				WorkspaceId: aws.String(ws), ModelIds: []string{testModelNova},
			})

			return err
		}},
		{
			name: "unactivated connector",
			want: isValidation,
			run: func(ctx context.Context, c *wssdk.Client, ws string) error {
				_, err := c.AssociateWorkspaceAgenticConnectors(ctx, &wssdk.AssociateWorkspaceAgenticConnectorsInput{
					WorkspaceId: aws.String(ws), AgenticConnectorIds: []string{"github"},
				})

				return err
			},
		},
		{name: "unknown connector", want: isNotFound, run: func(ctx context.Context, c *wssdk.Client, ws string) error {
			_, err := c.AssociateWorkspaceAgenticConnectors(ctx, &wssdk.AssociateWorkspaceAgenticConnectorsInput{
				WorkspaceId: aws.String(ws), AgenticConnectorIds: []string{"ghost"},
			})

			return err
		}},
		{name: "unknown context", want: isNotFound, run: func(ctx context.Context, c *wssdk.Client, ws string) error {
			_, err := c.AssociateWorkspaceAgenticContexts(ctx, &wssdk.AssociateWorkspaceAgenticContextsInput{
				WorkspaceId: aws.String(ws), AgenticContextIds: []string{"ghost"},
			})

			return err
		}},
		{name: "unknown workspace", want: isNotFound, run: func(ctx context.Context, c *wssdk.Client, _ string) error {
			_, err := c.AssociateWorkspaceModels(ctx, &wssdk.AssociateWorkspaceModelsInput{
				WorkspaceId: aws.String("ws-missing"), ModelIds: []string{testModelNova},
			})

			return err
		}},
		{name: "empty ids", want: isValidation, run: func(ctx context.Context, c *wssdk.Client, ws string) error {
			_, err := c.DisassociateWorkspaceAgenticContexts(ctx, &wssdk.DisassociateWorkspaceAgenticContextsInput{
				WorkspaceId: aws.String(ws), AgenticContextIds: []string{},
			})

			return err
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client := newTestHandlerAndClient(t)
			ws := createSDKWorkspace(t, client)

			err := tc.run(t.Context(), client, ws)
			require.Error(t, err)
			assert.True(t, tc.want(err), "unexpected error %v", err)
		})
	}
}

func TestAgenticWorkspaceAssociations_StateConflict(t *testing.T) {
	t.Parallel()

	client := newTestHandlerAndClient(t)
	ws := createSDKWorkspace(t, client)

	_, err := client.TerminateWorkspaces(t.Context(), &wssdk.TerminateWorkspacesInput{
		TerminateWorkspaceRequests: []types.TerminateRequest{{WorkspaceId: aws.String(ws)}},
	})
	require.NoError(t, err)

	_, err = client.AssociateWorkspaceModels(t.Context(), &wssdk.AssociateWorkspaceModelsInput{
		WorkspaceId: aws.String(ws), ModelIds: []string{testModelNova},
	})
	require.Error(t, err)
	assert.True(t, isNotFound(err) || isConflict(err), "unexpected error %v", err)
}

func isConflict(err error) bool {
	var ce *types.ConflictException

	return errors.As(err, &ce)
}
