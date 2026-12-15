package bedrockagent_test

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	bedrockagentsdk "github.com/aws/aws-sdk-go-v2/service/bedrockagent"
	"github.com/aws/aws-sdk-go-v2/service/bedrockagent/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/sdktest"
	"github.com/blackbirdworks/gopherstack/services/bedrockagent"
)

const reviewDelay = 10 * time.Second

func newRetrievalClient(t *testing.T, delay time.Duration) *bedrockagentsdk.Client {
	t.Helper()

	b := bedrockagent.NewTestBackend("us-east-1", "123456789012")
	b.SetLifecycleDelay(delay)

	return bedrockagentsdk.NewFromConfig(aws.Config{
		Region:       "us-east-1",
		Credentials:  credentials.NewStaticCredentialsProvider("test", "test", ""),
		HTTPClient:   sdktest.ServeInMemory(t, bedrockagent.NewTestHandler(b)),
		BaseEndpoint: aws.String(sdktest.InMemoryEndpoint),
	})
}

func createInstruction(
	t *testing.T,
	c *bedrockagentsdk.Client,
	name string,
	content *types.RetrievalInstructionContent,
) string {
	t.Helper()

	out, err := c.CreateRetrievalInstruction(t.Context(), &bedrockagentsdk.CreateRetrievalInstructionInput{
		Name:        aws.String(name),
		Instruction: content,
		Description: aws.String("first"),
		Tags:        map[string]string{"env": "dev"},
	})
	require.NoError(t, err)
	assert.Equal(t, types.RetrievalInstructionStatusInactive, out.Status)
	assert.Equal(t, types.RetrievalInstructionLastTransitionStatusCreating, out.LastTransitionStatus)
	assert.Contains(t, aws.ToString(out.RetrievalInstructionArn), ":retrieval-instruction/")

	return aws.ToString(out.RetrievalInstructionId)
}

func TestRetrievalInstructionReview(t *testing.T) {
	t.Parallel()

	tests := []struct {
		content    *types.RetrievalInstructionContent
		name       string
		wantStatus types.RetrievalInstructionLastTransitionStatus
		wantField  types.RetrievalInstructionFieldName
		wantServed bool
	}{
		{
			name:       "accepted",
			content:    &types.RetrievalInstructionContent{Persona: aws.String("support agent")},
			wantStatus: types.RetrievalInstructionLastTransitionStatusCreateSuccessful, wantServed: true,
		},
		{
			name:       "oversized field",
			content:    &types.RetrievalInstructionContent{AnswerFormat: aws.String(strings.Repeat("x", 2001))},
			wantStatus: types.RetrievalInstructionLastTransitionStatusCreateFailed,
			wantField:  types.RetrievalInstructionFieldNameAnswerFormat,
		},
		{
			name:       "blank field",
			content:    &types.RetrievalInstructionContent{AnswerPolicy: aws.String("   ")},
			wantStatus: types.RetrievalInstructionLastTransitionStatusCreateFailed,
			wantField:  types.RetrievalInstructionFieldNameAnswerPolicy,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				c := newRetrievalClient(t, reviewDelay)
				id := createInstruction(t, c, "ri", tt.content)

				mid, err := c.GetRetrievalInstruction(t.Context(), &bedrockagentsdk.GetRetrievalInstructionInput{
					RetrievalInstructionId: aws.String(id),
				})
				require.NoError(t, err)
				assert.Equal(t, types.RetrievalInstructionLastTransitionStatusCreating, mid.LastTransitionStatus)
				assert.Nil(t, mid.Instruction)

				time.Sleep(reviewDelay)

				got, err := c.GetRetrievalInstruction(t.Context(), &bedrockagentsdk.GetRetrievalInstructionInput{
					RetrievalInstructionId: aws.String(id),
				})
				require.NoError(t, err)
				assert.Equal(t, tt.wantStatus, got.LastTransitionStatus)
				assert.Equal(t, "DRAFT", aws.ToString(got.Version))

				if tt.wantServed {
					assert.Equal(t, types.RetrievalInstructionStatusActive, got.Status)
					assert.Equal(t, "support agent", aws.ToString(got.Instruction.Persona))
					assert.Equal(t, "first", aws.ToString(got.Description))

					return
				}

				assert.Equal(t, types.RetrievalInstructionStatusInactive, got.Status)
				require.Len(t, got.LastTransitionStatusReasons, 1)
				assert.Equal(t, tt.wantField, got.LastTransitionStatusReasons[0].FieldName)
			})
		})
	}
}

func TestRetrievalInstructionLifecycle(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		c := newRetrievalClient(t, reviewDelay)
		id := createInstruction(t, c, "ri", &types.RetrievalInstructionContent{Persona: aws.String("v1")})

		_, err := c.UpdateRetrievalInstruction(ctx, &bedrockagentsdk.UpdateRetrievalInstructionInput{
			RetrievalInstructionId: aws.String(id),
			Instruction:            &types.RetrievalInstructionContent{Persona: aws.String("v2")},
		})
		require.ErrorContains(t, err, "ConflictException", "creating instruction rejects updates")

		_, err = c.CreateRetrievalInstructionVersion(ctx, &bedrockagentsdk.CreateRetrievalInstructionVersionInput{
			RetrievalInstructionId: aws.String(id),
		})
		require.ErrorContains(t, err, "ConflictException", "no reviewed content yet")

		_, err = c.CreateRetrievalInstruction(ctx, &bedrockagentsdk.CreateRetrievalInstructionInput{
			Name: aws.String("ri"), Instruction: &types.RetrievalInstructionContent{Persona: aws.String("x")},
		})
		require.ErrorContains(t, err, "ConflictException", "duplicate name")

		time.Sleep(reviewDelay)

		v1, err := c.CreateRetrievalInstructionVersion(ctx, &bedrockagentsdk.CreateRetrievalInstructionVersionInput{
			RetrievalInstructionId: aws.String(id), Description: aws.String("first version"),
		})
		require.NoError(t, err)
		assert.Equal(t, "1", aws.ToString(v1.Version))

		upd, err := c.UpdateRetrievalInstruction(ctx, &bedrockagentsdk.UpdateRetrievalInstructionInput{
			RetrievalInstructionId: aws.String(id),
			Instruction:            &types.RetrievalInstructionContent{Persona: aws.String("v2")},
		})
		require.NoError(t, err)
		assert.Equal(t, types.RetrievalInstructionLastTransitionStatusUpdating, upd.LastTransitionStatus)
		assert.Equal(t, types.RetrievalInstructionStatusActive, upd.Status)

		during, err := c.GetRetrievalInstruction(ctx, &bedrockagentsdk.GetRetrievalInstructionInput{
			RetrievalInstructionId: aws.String(id),
		})
		require.NoError(t, err)
		assert.Equal(t, "v1", aws.ToString(during.Instruction.Persona), "served content is unchanged while updating")

		time.Sleep(reviewDelay)

		after, err := c.GetRetrievalInstruction(ctx, &bedrockagentsdk.GetRetrievalInstructionInput{
			RetrievalInstructionId: aws.String(id),
		})
		require.NoError(t, err)
		assert.Equal(t, "v2", aws.ToString(after.Instruction.Persona))
		assert.Equal(t, "1", aws.ToString(after.LatestVersion))
		assert.Empty(t, aws.ToString(after.Description), "update without description clears it")

		pinned, err := c.GetRetrievalInstruction(ctx, &bedrockagentsdk.GetRetrievalInstructionInput{
			RetrievalInstructionId: aws.String(id), RetrievalInstructionVersion: aws.String("1"),
		})
		require.NoError(t, err)
		assert.Equal(t, "v1", aws.ToString(pinned.Instruction.Persona))
		assert.Equal(t, "first version", aws.ToString(pinned.Description))
		assert.Equal(t, types.RetrievalInstructionStatusActive, pinned.Status)

		v2, err := c.CreateRetrievalInstructionVersion(ctx, &bedrockagentsdk.CreateRetrievalInstructionVersionInput{
			RetrievalInstructionId: aws.String(id),
		})
		require.NoError(t, err)
		assert.Equal(t, "2", aws.ToString(v2.Version))

		versions, err := c.ListRetrievalInstructionVersions(ctx, &bedrockagentsdk.ListRetrievalInstructionVersionsInput{
			RetrievalInstructionId: aws.String(id), MaxResults: aws.Int32(1),
		})
		require.NoError(t, err)
		require.Len(t, versions.RetrievalInstructionVersionSummaries, 1)
		assert.Equal(t, "1", aws.ToString(versions.RetrievalInstructionVersionSummaries[0].Version))
		require.NotNil(t, versions.NextToken)

		_, err = c.DeleteRetrievalInstruction(ctx, &bedrockagentsdk.DeleteRetrievalInstructionInput{
			RetrievalInstructionId: aws.String(id),
		})
		require.ErrorContains(t, err, "ConflictException", "versions block deletion")

		for _, v := range []string{"1", "2"} {
			del, delErr := c.DeleteRetrievalInstruction(ctx, &bedrockagentsdk.DeleteRetrievalInstructionInput{
				RetrievalInstructionId: aws.String(id), RetrievalInstructionVersion: aws.String(v),
			})
			require.NoError(t, delErr)
			assert.Equal(t, v, aws.ToString(del.Version))
		}

		v3, err := c.CreateRetrievalInstructionVersion(ctx, &bedrockagentsdk.CreateRetrievalInstructionVersionInput{
			RetrievalInstructionId: aws.String(id),
		})
		require.NoError(t, err)
		assert.Equal(t, "3", aws.ToString(v3.Version), "version numbers are never reused")

		_, err = c.DeleteRetrievalInstruction(ctx, &bedrockagentsdk.DeleteRetrievalInstructionInput{
			RetrievalInstructionId: aws.String(id), RetrievalInstructionVersion: aws.String("3"),
		})
		require.NoError(t, err)

		del, err := c.DeleteRetrievalInstruction(ctx, &bedrockagentsdk.DeleteRetrievalInstructionInput{
			RetrievalInstructionId: aws.String(id),
		})
		require.NoError(t, err)
		assert.Empty(t, aws.ToString(del.Version))

		_, err = c.GetRetrievalInstruction(ctx, &bedrockagentsdk.GetRetrievalInstructionInput{
			RetrievalInstructionId: aws.String(id),
		})
		require.ErrorContains(t, err, "ResourceNotFoundException")
	})
}

func TestRetrievalInstructionListAndIdempotency(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		c := newRetrievalClient(t, reviewDelay)
		ok := &types.RetrievalInstructionContent{Persona: aws.String("p")}
		bad := &types.RetrievalInstructionContent{Persona: aws.String(strings.Repeat("x", 2001))}

		first, err := c.CreateRetrievalInstruction(ctx, &bedrockagentsdk.CreateRetrievalInstructionInput{
			Name: aws.String("a"), Instruction: ok, ClientToken: aws.String("tok"),
		})
		require.NoError(t, err)

		again, err := c.CreateRetrievalInstruction(ctx, &bedrockagentsdk.CreateRetrievalInstructionInput{
			Name: aws.String("a"), Instruction: ok, ClientToken: aws.String("tok"),
		})
		require.NoError(t, err)
		assert.Equal(t, aws.ToString(first.RetrievalInstructionId), aws.ToString(again.RetrievalInstructionId))

		_, err = c.CreateRetrievalInstruction(ctx, &bedrockagentsdk.CreateRetrievalInstructionInput{
			Name: aws.String("b"), Instruction: bad,
		})
		require.NoError(t, err)

		_, err = c.CreateRetrievalInstruction(ctx, &bedrockagentsdk.CreateRetrievalInstructionInput{
			Name: aws.String("c"), Instruction: &types.RetrievalInstructionContent{},
		})
		require.ErrorContains(t, err, "ValidationException")

		time.Sleep(reviewDelay)

		all, err := c.ListRetrievalInstructions(ctx, &bedrockagentsdk.ListRetrievalInstructionsInput{})
		require.NoError(t, err)
		assert.Len(t, all.RetrievalInstructionSummaries, 2)

		active, err := c.ListRetrievalInstructions(ctx, &bedrockagentsdk.ListRetrievalInstructionsInput{
			Status: types.RetrievalInstructionStatusActive,
		})
		require.NoError(t, err)
		require.Len(t, active.RetrievalInstructionSummaries, 1)
		assert.Equal(t, "a", aws.ToString(active.RetrievalInstructionSummaries[0].Name))

		page, err := c.ListRetrievalInstructions(
			ctx,
			&bedrockagentsdk.ListRetrievalInstructionsInput{MaxResults: aws.Int32(1)},
		)
		require.NoError(t, err)
		assert.Len(t, page.RetrievalInstructionSummaries, 1)
		assert.NotNil(t, page.NextToken)

		tags, err := c.ListTagsForResource(
			ctx,
			&bedrockagentsdk.ListTagsForResourceInput{ResourceArn: first.RetrievalInstructionArn},
		)
		require.NoError(t, err)
		assert.Empty(t, tags.Tags)
	})
}

func TestRetrievalInstructionPersistence(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	src := bedrockagent.NewTestBackend("us-east-1", "123456789012")

	r, err := src.CreateRetrievalInstruction(ctx, bedrockagent.RetrievalInstructionConfig{
		Name: "p", Instruction: &bedrockagent.RetrievalInstructionContent{Persona: "x"},
	})
	require.NoError(t, err)

	_, err = src.GetRetrievalInstruction(ctx, r.ID, "")
	require.NoError(t, err)

	_, _, err = src.CreateRetrievalInstructionVersion(ctx, r.ID, bedrockagent.VersionConfig{})
	require.NoError(t, err)

	dst := bedrockagent.NewTestBackend("us-east-1", "123456789012")
	require.NoError(t, dst.Restore(ctx, src.Snapshot(ctx)))

	got, err := dst.GetRetrievalInstruction(ctx, r.ID, "")
	require.NoError(t, err)
	assert.Equal(t, "1", got.LatestVersion)
}
