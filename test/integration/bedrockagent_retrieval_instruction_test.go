package integration_test

import (
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	bedrockagentsdk "github.com/aws/aws-sdk-go-v2/service/bedrockagent"
	batypes "github.com/aws/aws-sdk-go-v2/service/bedrockagent/types"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestIntegration_BedrockAgent_RetrievalInstruction drives the retrieval instruction lifecycle through the real SDK.
func TestIntegration_BedrockAgent_RetrievalInstruction(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	client := createBedrockAgentClient(t)

	created, err := client.CreateRetrievalInstruction(ctx, &bedrockagentsdk.CreateRetrievalInstructionInput{
		Name:        aws.String("integ-ri-" + uuid.NewString()[:8]),
		Instruction: &batypes.RetrievalInstructionContent{Persona: aws.String("support agent")},
		Description: aws.String("integration"),
	})
	require.NoError(t, err)

	id := created.RetrievalInstructionId
	settled := func(want batypes.RetrievalInstructionLastTransitionStatus) func() bool {
		return func() bool {
			g, gErr := client.GetRetrievalInstruction(ctx, &bedrockagentsdk.GetRetrievalInstructionInput{
				RetrievalInstructionId: id,
			})

			return gErr == nil && g.LastTransitionStatus == want
		}
	}

	require.Eventually(t, settled(batypes.RetrievalInstructionLastTransitionStatusCreateSuccessful),
		30*time.Second, 200*time.Millisecond, "create review should pass")

	version, err := client.CreateRetrievalInstructionVersion(
		ctx,
		&bedrockagentsdk.CreateRetrievalInstructionVersionInput{
			RetrievalInstructionId: id,
		},
	)
	require.NoError(t, err)
	assert.Equal(t, "1", aws.ToString(version.Version))

	_, err = client.UpdateRetrievalInstruction(ctx, &bedrockagentsdk.UpdateRetrievalInstructionInput{
		RetrievalInstructionId: id,
		Instruction:            &batypes.RetrievalInstructionContent{Persona: aws.String("v2")},
	})
	require.NoError(t, err)
	require.Eventually(t, settled(batypes.RetrievalInstructionLastTransitionStatusUpdateSuccessful),
		30*time.Second, 200*time.Millisecond, "update review should pass")

	pinned, err := client.GetRetrievalInstruction(ctx, &bedrockagentsdk.GetRetrievalInstructionInput{
		RetrievalInstructionId: id, RetrievalInstructionVersion: aws.String("1"),
	})
	require.NoError(t, err)
	assert.Equal(t, "support agent", aws.ToString(pinned.Instruction.Persona))

	versions, err := client.ListRetrievalInstructionVersions(
		ctx,
		&bedrockagentsdk.ListRetrievalInstructionVersionsInput{
			RetrievalInstructionId: id,
		},
	)
	require.NoError(t, err)
	assert.Len(t, versions.RetrievalInstructionVersionSummaries, 1)

	_, err = client.DeleteRetrievalInstruction(ctx, &bedrockagentsdk.DeleteRetrievalInstructionInput{
		RetrievalInstructionId: id,
	})
	require.Error(t, err, "an instruction with versions cannot be deleted")

	_, err = client.DeleteRetrievalInstruction(ctx, &bedrockagentsdk.DeleteRetrievalInstructionInput{
		RetrievalInstructionId: id, RetrievalInstructionVersion: aws.String("1"),
	})
	require.NoError(t, err)

	_, err = client.DeleteRetrievalInstruction(ctx, &bedrockagentsdk.DeleteRetrievalInstructionInput{
		RetrievalInstructionId: id,
	})
	require.NoError(t, err)

	active, err := client.ListRetrievalInstructions(ctx, &bedrockagentsdk.ListRetrievalInstructionsInput{
		Status: batypes.RetrievalInstructionStatusActive,
	})
	require.NoError(t, err)

	for _, s := range active.RetrievalInstructionSummaries {
		assert.NotEqual(t, aws.ToString(id), aws.ToString(s.RetrievalInstructionId))
	}
}
