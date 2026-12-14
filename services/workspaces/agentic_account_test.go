package workspaces_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	wssdk "github.com/aws/aws-sdk-go-v2/service/workspaces"
	"github.com/aws/aws-sdk-go-v2/service/workspaces/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testModelNova  = "amazon.nova-pro-v1:0"
	testModelLite  = "amazon.nova-lite-v1:0"
	testModelSonet = "anthropic.claude-sonnet-4-5-20250929-v1:0"
)

func TestAgenticAccountSetup_Lifecycle(t *testing.T) {
	t.Parallel()

	client := newTestHandlerAndClient(t)

	got, err := client.GetAgenticAccountSetup(t.Context(), &wssdk.GetAgenticAccountSetupInput{})
	require.NoError(t, err)
	assert.Equal(t, types.AgenticAccountSetupStatusNotSetUp, got.AgenticAccountSetup.Status)

	started, err := client.StartAgenticAccountSetup(t.Context(), &wssdk.StartAgenticAccountSetupInput{
		ClientToken: aws.String("tok-1"),
	})
	require.NoError(t, err)
	assert.Equal(t, types.AgenticAccountSetupStatusReady, started.AgenticAccountSetup.Status)

	again, err := client.StartAgenticAccountSetup(t.Context(), &wssdk.StartAgenticAccountSetupInput{
		ClientToken: aws.String("tok-2"),
	})
	require.NoError(t, err)
	assert.Equal(t, types.AgenticAccountSetupStatusReady, again.AgenticAccountSetup.Status)

	got, err = client.GetAgenticAccountSetup(t.Context(), &wssdk.GetAgenticAccountSetupInput{})
	require.NoError(t, err)
	assert.Equal(t, types.AgenticAccountSetupStatusReady, got.AgenticAccountSetup.Status)
}

func TestListSupportedModels_Pagination(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		pageSize int32
		wantPage int
	}{
		{name: "one per page", pageSize: 1, wantPage: 4},
		{name: "two per page", pageSize: 2, wantPage: 2},
		{name: "single page", pageSize: 100, wantPage: 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client := newTestHandlerAndClient(t)

			var ids []string

			pages := 0
			var token *string

			for {
				out, err := client.ListSupportedModels(t.Context(), &wssdk.ListSupportedModelsInput{
					MaxResults: aws.Int32(tc.pageSize), NextToken: token,
				})
				require.NoError(t, err)

				pages++

				for _, m := range out.ModelSummaries {
					ids = append(ids, aws.ToString(m.ModelId))
					assert.NotEmpty(t, aws.ToString(m.Name))
				}

				if token = out.NextToken; token == nil {
					break
				}
			}

			assert.Equal(t, tc.wantPage, pages)
			assert.Len(t, ids, 4)
			assert.IsIncreasing(t, ids)
		})
	}
}

func TestListSupportedModels_Validation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input wssdk.ListSupportedModelsInput
	}{
		{name: "zero max", input: wssdk.ListSupportedModelsInput{MaxResults: aws.Int32(0)}},
		{name: "huge max", input: wssdk.ListSupportedModelsInput{MaxResults: aws.Int32(101)}},
		{name: "bad token", input: wssdk.ListSupportedModelsInput{NextToken: aws.String("!!")}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client := newTestHandlerAndClient(t)

			_, err := client.ListSupportedModels(t.Context(), &tc.input)

			var ve *types.ValidationException
			require.ErrorAs(t, err, &ve)
		})
	}
}

func TestBatchGetModel_KnownAndUnknown(t *testing.T) {
	t.Parallel()

	client := newTestHandlerAndClient(t)

	out, err := client.BatchGetModel(t.Context(), &wssdk.BatchGetModelInput{
		ModelIds: []string{testModelLite, "nope", testModelLite},
	})
	require.NoError(t, err)
	require.Len(t, out.Models, 1)
	assert.Equal(t, testModelLite, aws.ToString(out.Models[0].ModelId))
	assert.Equal(t, "Amazon Nova Lite", aws.ToString(out.Models[0].Name))
	require.Len(t, out.Errors, 1)
	assert.Equal(t, "nope", aws.ToString(out.Errors[0].ModelId))
	assert.Equal(t, types.ModelErrorCodeNotFound, out.Errors[0].ErrorCode)

	_, err = client.BatchGetModel(t.Context(), &wssdk.BatchGetModelInput{ModelIds: []string{}})

	var ve *types.ValidationException
	require.ErrorAs(t, err, &ve)
}

func TestAccountModels_Lifecycle(t *testing.T) {
	t.Parallel()

	client := newTestHandlerAndClient(t)

	list := func() []string {
		out, err := client.ListAccountModels(t.Context(), &wssdk.ListAccountModelsInput{})
		require.NoError(t, err)

		ids := make([]string, 0, len(out.Models))
		for _, m := range out.Models {
			assert.Equal(t, types.AccountModelStatusAssociated, m.Status)
			assert.NotEmpty(t, aws.ToString(m.Name))

			ids = append(ids, aws.ToString(m.ModelId))
		}

		return ids
	}

	assert.Equal(t, []string{testModelNova}, list())

	_, err := client.AssociateAccountModels(t.Context(), &wssdk.AssociateAccountModelsInput{
		ModelIds: []string{testModelSonet, testModelLite, testModelNova},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{testModelLite, testModelNova, testModelSonet}, list())

	_, err = client.DisassociateAccountModels(t.Context(), &wssdk.DisassociateAccountModelsInput{
		ModelIds: []string{testModelLite, "never-there"},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{testModelNova, testModelSonet}, list())

	_, err = client.DisassociateAccountModels(t.Context(), &wssdk.DisassociateAccountModelsInput{
		ModelIds: []string{testModelNova, testModelSonet},
	})

	var ve *types.ValidationException
	require.ErrorAs(t, err, &ve, "the last model can't be removed")
	assert.Len(t, list(), 2)

	_, err = client.AssociateAccountModels(t.Context(), &wssdk.AssociateAccountModelsInput{
		ModelIds: []string{"not-in-catalog"},
	})

	var nf *types.ResourceNotFoundException
	require.ErrorAs(t, err, &nf)
}

func TestAccountModels_Pagination(t *testing.T) {
	t.Parallel()

	client := newTestHandlerAndClient(t)

	_, err := client.AssociateAccountModels(t.Context(), &wssdk.AssociateAccountModelsInput{
		ModelIds: []string{testModelLite, testModelSonet},
	})
	require.NoError(t, err)

	first, err := client.ListAccountModels(t.Context(), &wssdk.ListAccountModelsInput{MaxResults: aws.Int32(2)})
	require.NoError(t, err)
	require.Len(t, first.Models, 2)
	require.NotNil(t, first.NextToken)

	second, err := client.ListAccountModels(t.Context(), &wssdk.ListAccountModelsInput{
		MaxResults: aws.Int32(2), NextToken: first.NextToken,
	})
	require.NoError(t, err)
	require.Len(t, second.Models, 1)
	assert.Nil(t, second.NextToken)
}

func TestAgenticConnectors_Lifecycle(t *testing.T) {
	t.Parallel()

	client := newTestHandlerAndClient(t)

	_, err := client.UpdateAgenticConnectorActivationStatus(t.Context(),
		&wssdk.UpdateAgenticConnectorActivationStatusInput{
			AgenticConnectorId: aws.String("github"),
			ActivationStatus:   types.AgenticConnectorTargetActivationStatusActivated,
		})

	var conflict *types.ConflictException
	require.ErrorAs(t, err, &conflict, "setup must be READY first")

	_, err = client.StartAgenticAccountSetup(t.Context(), &wssdk.StartAgenticAccountSetupInput{})
	require.NoError(t, err)

	listed, err := client.ListAgenticConnectors(t.Context(), &wssdk.ListAgenticConnectorsInput{})
	require.NoError(t, err)
	require.Len(t, listed.AgenticConnectorSummaries, 3)

	for _, s := range listed.AgenticConnectorSummaries {
		assert.Equal(t, types.AgenticConnectorActivationStatusDeactivated, s.ActivationStatus)
	}

	upd, err := client.UpdateAgenticConnectorActivationStatus(t.Context(),
		&wssdk.UpdateAgenticConnectorActivationStatusInput{
			AgenticConnectorId: aws.String("github"),
			ActivationStatus:   types.AgenticConnectorTargetActivationStatusActivated,
		})
	require.NoError(t, err)
	assert.Equal(t, types.AgenticConnectorActivationStatusActivated, upd.AgenticConnector.ActivationStatus)
	assert.NotNil(t, upd.AgenticConnector.UpdatedAt)
	assert.Equal(t, types.AgenticConnectorAuthTypeOauth, upd.AgenticConnector.AuthType)
	require.NotNil(t, upd.AgenticConnector.OAuthConfig)
	assert.NotEmpty(t, upd.AgenticConnector.OAuthConfig.Scopes)

	active, err := client.ListAgenticConnectors(t.Context(), &wssdk.ListAgenticConnectorsInput{
		ActivationStatus: types.AgenticConnectorActivationStatusActivated,
	})
	require.NoError(t, err)
	require.Len(t, active.AgenticConnectorSummaries, 1)
	assert.Equal(t, "github", aws.ToString(active.AgenticConnectorSummaries[0].Id))

	batch, err := client.BatchGetAgenticConnector(t.Context(), &wssdk.BatchGetAgenticConnectorInput{
		AgenticConnectorIds: []string{"filesystem", "github", "missing", "filesystem"},
	})
	require.NoError(t, err)
	require.Len(t, batch.Connectors, 2)
	assert.Equal(t, types.AgenticConnectorServerTypeLocal, batch.Connectors[0].ServerType)
	assert.Equal(t, "npx", aws.ToString(batch.Connectors[0].Command))
	assert.Equal(t, types.AgenticConnectorActivationStatusDeactivated, batch.Connectors[0].ActivationStatus)
	require.Len(t, batch.Errors, 1)
	assert.Equal(t, "missing", aws.ToString(batch.Errors[0].AgenticConnectorId))

	deact, err := client.UpdateAgenticConnectorActivationStatus(t.Context(),
		&wssdk.UpdateAgenticConnectorActivationStatusInput{
			AgenticConnectorId: aws.String("github"),
			ActivationStatus:   types.AgenticConnectorTargetActivationStatusDeactivated,
		})
	require.NoError(t, err)
	assert.Equal(t, types.AgenticConnectorActivationStatusDeactivated, deact.AgenticConnector.ActivationStatus)

	_, err = client.UpdateAgenticConnectorActivationStatus(t.Context(),
		&wssdk.UpdateAgenticConnectorActivationStatusInput{
			AgenticConnectorId: aws.String("missing"),
			ActivationStatus:   types.AgenticConnectorTargetActivationStatusActivated,
		})

	var nf *types.ResourceNotFoundException
	require.ErrorAs(t, err, &nf)
}

func TestBatchGetAgentRuntime_KnownAndUnknown(t *testing.T) {
	t.Parallel()

	client := newTestHandlerAndClient(t)

	out, err := client.BatchGetAgentRuntime(t.Context(), &wssdk.BatchGetAgentRuntimeInput{
		AgentRuntimeIds: []string{"claude-code", "ghost"},
	})
	require.NoError(t, err)
	require.Len(t, out.AgentRuntimes, 1)
	assert.Equal(t, "Claude Code", aws.ToString(out.AgentRuntimes[0].Name))
	require.Len(t, out.Errors, 1)
	assert.Equal(t, types.AgentRuntimeErrorCodeNotFound, out.Errors[0].ErrorCode)
	assert.Equal(t, "ghost", aws.ToString(out.Errors[0].AgentRuntimeId))
}
