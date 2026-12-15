package integration_test

import (
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	lambdaclientsdk "github.com/aws/aws-sdk-go-v2/service/lambda"
	lambdatypes "github.com/aws/aws-sdk-go-v2/service/lambda/types"
	"github.com/aws/smithy-go"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func lambdaAPIErrorCode(t *testing.T, err error) string {
	t.Helper()

	var ae smithy.APIError

	require.ErrorAs(t, err, &ae)

	return ae.ErrorCode()
}

func TestLambdaLayerResource_Lifecycle(t *testing.T) {
	t.Parallel()

	client := createLambdaClient(t)
	ctx := t.Context()
	name := "layer-res-" + uuid.NewString()[:8]

	created, err := client.CreateLayer(ctx, &lambdaclientsdk.CreateLayerInput{
		LayerName:   aws.String(name),
		Description: aws.String("v0"),
		Tags:        map[string]string{"env": "test"},
	})
	require.NoError(t, err)
	assert.Equal(t, lambdatypes.LayerStatePending, created.State)

	waiter := lambdaclientsdk.NewLayerActiveWaiter(client)
	require.NoError(t, waiter.Wait(ctx, &lambdaclientsdk.GetLayerInput{LayerName: aws.String(name)}, 30*time.Second))

	_, err = client.PublishLayerVersion(ctx, &lambdaclientsdk.PublishLayerVersionInput{
		LayerName: aws.String(name),
		Content:   &lambdatypes.LayerVersionContentInput{ZipFile: buildMinimalZip("lib.py", "x = 1")},
	})
	require.NoError(t, err)

	updated, err := client.UpdateLayer(ctx, &lambdaclientsdk.UpdateLayerInput{
		LayerName: aws.String(name), Description: aws.String("v1"),
	})
	require.NoError(t, err)
	assert.Equal(t, "v1", aws.ToString(updated.Description))

	got, err := client.GetLayer(ctx, &lambdaclientsdk.GetLayerInput{LayerName: aws.String(name)})
	require.NoError(t, err)
	assert.Equal(t, lambdatypes.LayerStateActive, got.State)
	assert.Equal(t, lambdatypes.LastUpdateStatusSuccessful, got.LastUpdateStatus)

	tags, err := client.ListTags(ctx, &lambdaclientsdk.ListTagsInput{Resource: got.LayerArn})
	require.NoError(t, err)
	assert.Equal(t, "test", tags.Tags["env"])

	listed, err := client.ListLayers(ctx, &lambdaclientsdk.ListLayersInput{
		States: []lambdatypes.LayerStateFilter{lambdatypes.LayerStateFilterActive},
	})
	require.NoError(t, err)

	var found bool

	for _, l := range listed.Layers {
		if aws.ToString(l.LayerName) == name {
			found = true

			assert.Equal(t, "v1", aws.ToString(l.Description))
			require.NotNil(t, l.LatestMatchingVersion)
		}
	}

	assert.True(t, found, "ListLayers should include the layer resource")

	deleted, err := client.DeleteLayer(ctx, &lambdaclientsdk.DeleteLayerInput{LayerName: aws.String(name)})
	require.NoError(t, err)
	assert.Equal(t, lambdatypes.LayerStateDeleting, deleted.State)

	_, err = client.GetLayer(ctx, &lambdaclientsdk.GetLayerInput{LayerName: aws.String(name)})
	require.Error(t, err)
	assert.Equal(t, "ResourceNotFoundException", lambdaAPIErrorCode(t, err))

	_, err = client.GetLayerVersion(ctx, &lambdaclientsdk.GetLayerVersionInput{
		LayerName: aws.String(name), VersionNumber: aws.Int64(1),
	})
	require.Error(t, err)
}

func TestLambdaDurableExecution_PauseResumeDelete(t *testing.T) {
	t.Parallel()

	client := createLambdaClient(t)
	ctx := t.Context()
	arn := "arn:aws:lambda:us-east-1:000000000000:function:durable-pause-" + uuid.NewString()[:8] +
		":$LATEST/durable-execution/" + uuid.NewString() + "/" + uuid.NewString()

	_, err := client.CheckpointDurableExecution(ctx, &lambdaclientsdk.CheckpointDurableExecutionInput{
		DurableExecutionArn: aws.String(arn), CheckpointToken: aws.String("t"),
	})
	require.NoError(t, err)

	status := func() lambdatypes.ExecutionStatus {
		out, getErr := client.GetDurableExecution(ctx, &lambdaclientsdk.GetDurableExecutionInput{
			DurableExecutionArn: aws.String(arn),
		})
		require.NoError(t, getErr)

		return out.Status
	}

	_, err = client.PauseDurableExecution(ctx, &lambdaclientsdk.PauseDurableExecutionInput{
		DurableExecutionArn: aws.String(arn), Reason: aws.String("hold"),
	})
	require.NoError(t, err)
	assert.Equal(t, lambdatypes.ExecutionStatusPaused, status())

	_, err = client.CheckpointDurableExecution(ctx, &lambdaclientsdk.CheckpointDurableExecutionInput{
		DurableExecutionArn: aws.String(arn), CheckpointToken: aws.String("t"),
	})
	require.Error(t, err)
	assert.Equal(t, "ResourceConflictException", lambdaAPIErrorCode(t, err))

	_, err = client.ResumeDurableExecution(ctx, &lambdaclientsdk.ResumeDurableExecutionInput{
		DurableExecutionArn: aws.String(arn),
	})
	require.NoError(t, err)
	assert.Equal(t, lambdatypes.ExecutionStatusRunning, status())

	_, err = client.DeleteDurableExecution(ctx, &lambdaclientsdk.DeleteDurableExecutionInput{
		DurableExecutionArn: aws.String(arn),
	})
	require.Error(t, err)
	assert.Equal(t, "ResourceConflictException", lambdaAPIErrorCode(t, err))

	_, err = client.StopDurableExecution(ctx, &lambdaclientsdk.StopDurableExecutionInput{
		DurableExecutionArn: aws.String(arn),
	})
	require.NoError(t, err)

	_, err = client.DeleteDurableExecution(ctx, &lambdaclientsdk.DeleteDurableExecutionInput{
		DurableExecutionArn: aws.String(arn),
	})
	require.NoError(t, err)

	_, err = client.GetDurableExecution(ctx, &lambdaclientsdk.GetDurableExecutionInput{
		DurableExecutionArn: aws.String(arn),
	})
	require.Error(t, err)
	assert.Equal(t, "ResourceNotFoundException", lambdaAPIErrorCode(t, err))
}
