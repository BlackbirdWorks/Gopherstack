package bedrockagentcorecontrol_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	sdk "github.com/aws/aws-sdk-go-v2/service/bedrockagentcorecontrol"
	"github.com/aws/aws-sdk-go-v2/service/bedrockagentcorecontrol/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAgentInsightStore_Default(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := t.Context()

	got, err := f.client.GetAgentInsightStore(
		ctx,
		&sdk.GetAgentInsightStoreInput{AgentInsightStoreId: aws.String("default")},
	)
	require.NoError(t, err)
	assert.Equal(
		t,
		"arn:aws:bedrock-agentcore:us-east-1:"+testAccount+":agent-insight-store/default",
		aws.ToString(got.AgentInsightStoreArn),
	)
	assert.Equal(t, types.AgentInsightStoreEnablementStatusEnabled, got.EnablementStatus)
	assert.Equal(t, types.AgentInsightStoreStatusActive, got.Status)
	assert.Equal(t, types.AgentInsightStoreEncryptionModeAwsOwnedKmsKey, got.EncryptionConfiguration.Mode)
	assert.NotNil(t, got.CreatedAt)

	list, err := f.client.ListAgentInsightStores(ctx, &sdk.ListAgentInsightStoresInput{})
	require.NoError(t, err)
	require.Len(t, list.AgentInsightStores, 1)
	assert.Equal(t, aws.ToString(got.AgentInsightStoreId), aws.ToString(list.AgentInsightStores[0].AgentInsightStoreId))

	_, err = f.client.GetAgentInsightStore(
		ctx,
		&sdk.GetAgentInsightStoreInput{AgentInsightStoreId: aws.String("other")},
	)
	assert.Equal(t, "ResourceNotFoundException", apiCode(err))
}

func TestUpdateAgentInsightStore(t *testing.T) {
	t.Parallel()

	key := "arn:aws:kms:us-east-1:" + testAccount + ":key/abc"

	tests := []struct {
		name       string
		in         *sdk.UpdateAgentInsightStoreInput
		wantErr    string
		wantEnable types.AgentInsightStoreEnablementStatus
		wantStatus types.AgentInsightStoreStatus
		wantMode   types.AgentInsightStoreEncryptionMode
	}{
		{
			name: "disable",
			in: &sdk.UpdateAgentInsightStoreInput{
				EnablementStatus: types.AgentInsightStoreEnablementStatusDisabled,
			},
			wantEnable: types.AgentInsightStoreEnablementStatusDisabled,
			wantStatus: types.AgentInsightStoreStatusInactive,
			wantMode:   types.AgentInsightStoreEncryptionModeAwsOwnedKmsKey,
		},
		{
			name: "customer key",
			in: &sdk.UpdateAgentInsightStoreInput{
				EncryptionConfiguration: &types.AgentInsightStoreEncryptionConfiguration{
					Mode: types.AgentInsightStoreEncryptionModeCustomerManagedKms, KmsKeyArn: aws.String(key),
				},
			},
			wantEnable: types.AgentInsightStoreEnablementStatusEnabled,
			wantStatus: types.AgentInsightStoreStatusActive,
			wantMode:   types.AgentInsightStoreEncryptionModeCustomerManagedKms,
		},
		{
			name: "customer key without arn",
			in: &sdk.UpdateAgentInsightStoreInput{
				EncryptionConfiguration: &types.AgentInsightStoreEncryptionConfiguration{
					Mode: types.AgentInsightStoreEncryptionModeCustomerManagedKms,
				},
			},
			wantErr: "ValidationException",
		},
		{
			name: "owned key with arn",
			in: &sdk.UpdateAgentInsightStoreInput{
				EncryptionConfiguration: &types.AgentInsightStoreEncryptionConfiguration{
					Mode: types.AgentInsightStoreEncryptionModeAwsOwnedKmsKey, KmsKeyArn: aws.String(key),
				},
			},
			wantErr: "ValidationException",
		},
		{
			name:    "unknown store",
			in:      &sdk.UpdateAgentInsightStoreInput{AgentInsightStoreId: aws.String("nope")},
			wantErr: "ResourceNotFoundException",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)
			in := tt.in
			if in.AgentInsightStoreId == nil {
				in.AgentInsightStoreId = aws.String("default")
			}

			out, err := f.client.UpdateAgentInsightStore(t.Context(), in)
			if tt.wantErr != "" {
				assert.Equal(t, tt.wantErr, apiCode(err))

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.wantEnable, out.EnablementStatus)
			assert.Equal(t, tt.wantStatus, out.Status)

			got, err := f.client.GetAgentInsightStore(
				t.Context(),
				&sdk.GetAgentInsightStoreInput{AgentInsightStoreId: aws.String("default")},
			)
			require.NoError(t, err)
			assert.Equal(t, tt.wantEnable, got.EnablementStatus)
			assert.Equal(t, tt.wantMode, got.EncryptionConfiguration.Mode)
		})
	}
}

func TestUpdateAgentInsightStore_ClientToken(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := t.Context()
	id := aws.String("default")

	_, err := f.client.UpdateAgentInsightStore(ctx, &sdk.UpdateAgentInsightStoreInput{
		AgentInsightStoreId: id, ClientToken: aws.String("token-0123456789-abcdefghijklmnopqrstuvwxyz"),
		EnablementStatus: types.AgentInsightStoreEnablementStatusDisabled,
	})
	require.NoError(t, err)

	out, err := f.client.UpdateAgentInsightStore(ctx, &sdk.UpdateAgentInsightStoreInput{
		AgentInsightStoreId: id, ClientToken: aws.String("token-0123456789-abcdefghijklmnopqrstuvwxyz"),
		EnablementStatus: types.AgentInsightStoreEnablementStatusEnabled,
	})
	require.NoError(t, err)
	assert.Equal(t, types.AgentInsightStoreEnablementStatusDisabled, out.EnablementStatus, "same token is ignored")
}
