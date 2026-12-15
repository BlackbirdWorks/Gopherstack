package integration_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	controlsdk "github.com/aws/aws-sdk-go-v2/service/bedrockagentcorecontrol"
	controltypes "github.com/aws/aws-sdk-go-v2/service/bedrockagentcorecontrol/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestIntegration_BedrockAgentCoreControl_DefaultInsightStore drives the per-account default
// agent insight store with the real SDK client and restores its enablement afterwards.
func TestIntegration_BedrockAgentCoreControl_DefaultInsightStore(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	control := controlsdk.NewFromConfig(agentCoreConfig(t), func(o *controlsdk.Options) {
		o.BaseEndpoint = aws.String(endpoint)
	})
	id := aws.String("default")

	got, err := control.GetAgentInsightStore(ctx, &controlsdk.GetAgentInsightStoreInput{AgentInsightStoreId: id})
	require.NoError(t, err)

	original := got.EnablementStatus

	t.Cleanup(func() {
		_, _ = control.UpdateAgentInsightStore(t.Context(), &controlsdk.UpdateAgentInsightStoreInput{
			AgentInsightStoreId: id, EnablementStatus: original,
		})
	})

	list, err := control.ListAgentInsightStores(ctx, &controlsdk.ListAgentInsightStoresInput{})
	require.NoError(t, err)
	require.Len(t, list.AgentInsightStores, 1)
	assert.Equal(
		t,
		aws.ToString(got.AgentInsightStoreArn),
		aws.ToString(list.AgentInsightStores[0].AgentInsightStoreArn),
	)

	_, err = control.UpdateAgentInsightStore(ctx, &controlsdk.UpdateAgentInsightStoreInput{
		AgentInsightStoreId: id, EnablementStatus: controltypes.AgentInsightStoreEnablementStatusDisabled,
	})
	require.NoError(t, err)

	after, err := control.GetAgentInsightStore(ctx, &controlsdk.GetAgentInsightStoreInput{AgentInsightStoreId: id})
	require.NoError(t, err)
	assert.Equal(t, controltypes.AgentInsightStoreEnablementStatusDisabled, after.EnablementStatus)
	assert.Equal(t, controltypes.AgentInsightStoreStatusInactive, after.Status)
}
