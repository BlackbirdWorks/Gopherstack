package workspaces_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	wssdk "github.com/aws/aws-sdk-go-v2/service/workspaces"
	"github.com/aws/aws-sdk-go-v2/service/workspaces/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupReadyAccount(t *testing.T, client *wssdk.Client) {
	t.Helper()

	_, err := client.StartAgenticAccountSetup(t.Context(), &wssdk.StartAgenticAccountSetupInput{})
	require.NoError(t, err)
}

func activateConnector(t *testing.T, client *wssdk.Client, id string) {
	t.Helper()

	setupReadyAccount(t, client)

	_, err := client.UpdateAgenticConnectorActivationStatus(t.Context(),
		&wssdk.UpdateAgenticConnectorActivationStatusInput{
			AgenticConnectorId: aws.String(id), ActivationStatus: types.AgenticConnectorTargetActivationStatusActivated,
		})
	require.NoError(t, err)
}

func TestAgenticPersona_Lifecycle(t *testing.T) {
	t.Parallel()

	client := newTestHandlerAndClient(t)
	activateConnector(t, client, "filesystem")

	ctxID := createCtx(t, client, "steer", types.AgenticContextTypeSteering)
	agentPol, _, err := policyKinds()["agent"].create(t.Context(), client, "ap", testPolicyBody, "", nil)
	require.NoError(t, err)

	out, err := client.CreateAgenticPersonaConfiguration(t.Context(), &wssdk.CreateAgenticPersonaConfigurationInput{
		Name:                  aws.String("dev"),
		Description:           aws.String("developer persona"),
		ModelIds:              []string{testModelNova},
		AgenticConnectorIds:   []string{"filesystem"},
		AgenticContextIds:     []string{ctxID},
		AgentEnforcedPolicyId: aws.String(agentPol),
		Tags:                  []types.Tag{{Key: aws.String("k"), Value: aws.String("v")}},
	})
	require.NoError(t, err)

	id := aws.ToString(out.AgenticPersonaConfigurationId)

	batch, err := client.BatchGetAgenticPersonaConfiguration(
		t.Context(),
		&wssdk.BatchGetAgenticPersonaConfigurationInput{
			AgenticPersonaConfigurationIds: []string{id, "persona-ghost"},
		},
	)
	require.NoError(t, err)
	require.Len(t, batch.AgenticPersonaConfigurations, 1)

	p := batch.AgenticPersonaConfigurations[0]
	assert.Equal(t, "dev", aws.ToString(p.Name))
	assert.Equal(t, "developer persona", aws.ToString(p.Description))
	assert.Equal(t, types.AgenticManagementModeAmazonManaged, p.AgenticManagementMode)
	assert.Equal(t, []string{testModelNova}, p.ModelIds)
	assert.Equal(t, []string{"filesystem"}, p.AgenticConnectorIds)
	assert.Equal(t, []string{ctxID}, p.AgenticContextIds)
	assert.Equal(t, agentPol, aws.ToString(p.AgentEnforcedPolicyId))
	assert.Nil(t, p.WorkspaceEnforcedPolicyId)
	assert.NotEmpty(t, aws.ToString(p.AgentRuntimeId))
	require.NotNil(t, p.CreatedAt)
	require.Len(t, batch.Errors, 1)
	assert.Equal(t, types.AgenticPersonaConfigurationErrorCodeNotFound, batch.Errors[0].ErrorCode)

	listed, err := client.ListAgenticPersonaConfigurations(t.Context(), &wssdk.ListAgenticPersonaConfigurationsInput{})
	require.NoError(t, err)
	require.Len(t, listed.AgenticPersonaConfigurationSummaries, 1)
	assert.Equal(t, id, aws.ToString(listed.AgenticPersonaConfigurationSummaries[0].Id))

	var conflict *types.ConflictException

	_, err = client.DeleteAgenticContext(
		t.Context(),
		&wssdk.DeleteAgenticContextInput{AgenticContextId: aws.String(ctxID)},
	)
	require.ErrorAs(t, err, &conflict, "context referenced by a persona")
	assert.Equal(t, id, aws.ToString(conflict.ResourceId))
	require.ErrorAs(t, policyKinds()["agent"].del(t.Context(), client, agentPol), &conflict)

	_, err = client.DeleteAgenticPersonaConfiguration(t.Context(), &wssdk.DeleteAgenticPersonaConfigurationInput{
		AgenticPersonaConfigurationId: aws.String(id),
	})
	require.NoError(t, err)

	_, err = client.DeleteAgenticContext(
		t.Context(),
		&wssdk.DeleteAgenticContextInput{AgenticContextId: aws.String(ctxID)},
	)
	require.NoError(t, err)

	_, err = client.DeleteAgenticPersonaConfiguration(t.Context(), &wssdk.DeleteAgenticPersonaConfigurationInput{
		AgenticPersonaConfigurationId: aws.String(id),
	})

	var nf *types.ResourceNotFoundException
	require.ErrorAs(t, err, &nf)
}

func TestCreateAgenticPersonaConfiguration_Errors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		wantAs func(error) bool
		mutate func(*wssdk.CreateAgenticPersonaConfigurationInput)
		name   string
	}{
		{
			name:   "empty name",
			mutate: func(in *wssdk.CreateAgenticPersonaConfigurationInput) { in.Name = aws.String("") },
			wantAs: isValidation,
		},
		{
			name:   "no models",
			mutate: func(in *wssdk.CreateAgenticPersonaConfigurationInput) { in.ModelIds = []string{} },
			wantAs: isValidation,
		},
		{name: "model off list", mutate: func(in *wssdk.CreateAgenticPersonaConfigurationInput) {
			in.ModelIds = []string{testModelLite}
		}, wantAs: isValidation},
		{name: "bad mode", mutate: func(in *wssdk.CreateAgenticPersonaConfigurationInput) {
			in.AgenticManagementMode = "NOPE"
		}, wantAs: isValidation},
		{name: "unactivated connector", mutate: func(in *wssdk.CreateAgenticPersonaConfigurationInput) {
			in.AgenticConnectorIds = []string{"github"}
		}, wantAs: isValidation},
		{name: "unknown connector", mutate: func(in *wssdk.CreateAgenticPersonaConfigurationInput) {
			in.AgenticConnectorIds = []string{"ghost"}
		}, wantAs: isNotFound},
		{name: "unknown context", mutate: func(in *wssdk.CreateAgenticPersonaConfigurationInput) {
			in.AgenticContextIds = []string{"ghost"}
		}, wantAs: isNotFound},
		{name: "unknown agent policy", mutate: func(in *wssdk.CreateAgenticPersonaConfigurationInput) {
			in.AgentEnforcedPolicyId = aws.String("ghost")
		}, wantAs: isNotFound},
		{name: "unknown workspace policy", mutate: func(in *wssdk.CreateAgenticPersonaConfigurationInput) {
			in.WorkspaceEnforcedPolicyId = aws.String("ghost")
		}, wantAs: isNotFound},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client := newTestHandlerAndClient(t)

			in := &wssdk.CreateAgenticPersonaConfigurationInput{
				Name: aws.String("p"), ModelIds: []string{testModelNova},
			}
			tc.mutate(in)

			_, err := client.CreateAgenticPersonaConfiguration(t.Context(), in)
			require.Error(t, err)
			assert.True(t, tc.wantAs(err), "unexpected error %v", err)
		})
	}
}

func TestCreateAgenticPersonaConfiguration_NameAndToken(t *testing.T) {
	t.Parallel()

	client := newTestHandlerAndClient(t)

	in := func(token string) *wssdk.CreateAgenticPersonaConfigurationInput {
		return &wssdk.CreateAgenticPersonaConfigurationInput{
			Name: aws.String("same"), ModelIds: []string{testModelNova},
			AgenticManagementMode: types.AgenticManagementModeSelfManaged, ClientToken: tokenPtr(token),
		}
	}

	first, err := client.CreateAgenticPersonaConfiguration(t.Context(), in("t"))
	require.NoError(t, err)

	replay, err := client.CreateAgenticPersonaConfiguration(t.Context(), in("t"))
	require.NoError(t, err)
	assert.Equal(
		t,
		aws.ToString(first.AgenticPersonaConfigurationId),
		aws.ToString(replay.AgenticPersonaConfigurationId),
	)

	_, err = client.CreateAgenticPersonaConfiguration(t.Context(), in(""))

	var conflict *types.ConflictException
	require.ErrorAs(t, err, &conflict)
	assert.Equal(t, aws.ToString(first.AgenticPersonaConfigurationId), aws.ToString(conflict.ResourceId))

	got, err := client.BatchGetAgenticPersonaConfiguration(t.Context(), &wssdk.BatchGetAgenticPersonaConfigurationInput{
		AgenticPersonaConfigurationIds: []string{aws.ToString(first.AgenticPersonaConfigurationId)},
	})
	require.NoError(t, err)
	assert.Equal(t, types.AgenticManagementModeSelfManaged, got.AgenticPersonaConfigurations[0].AgenticManagementMode)

	_, err = client.DeleteAgenticPersonaConfiguration(t.Context(), &wssdk.DeleteAgenticPersonaConfigurationInput{
		AgenticPersonaConfigurationId: first.AgenticPersonaConfigurationId,
	})
	require.NoError(t, err)

	_, err = client.CreateAgenticPersonaConfiguration(t.Context(), in("t"))

	var nf *types.ResourceNotFoundException
	require.ErrorAs(t, err, &nf)
}

func TestListAgenticPersonaConfigurations_Paging(t *testing.T) {
	t.Parallel()

	client := newTestHandlerAndClient(t)

	for _, n := range []string{"a", "b", "c"} {
		_, err := client.CreateAgenticPersonaConfiguration(t.Context(), &wssdk.CreateAgenticPersonaConfigurationInput{
			Name: aws.String(n), ModelIds: []string{testModelNova},
		})
		require.NoError(t, err)
	}

	var (
		seen  int
		token *string
	)

	for {
		out, err := client.ListAgenticPersonaConfigurations(t.Context(), &wssdk.ListAgenticPersonaConfigurationsInput{
			MaxResults: aws.Int32(2), NextToken: token,
		})
		require.NoError(t, err)

		seen += len(out.AgenticPersonaConfigurationSummaries)

		if token = out.NextToken; token == nil {
			break
		}
	}

	assert.Equal(t, 3, seen)
}
