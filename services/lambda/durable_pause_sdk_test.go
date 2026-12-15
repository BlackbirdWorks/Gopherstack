package lambda_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	lambdasdk "github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/lambda/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/lambda"
)

const pauseTestExecARN = "arn:aws:lambda:us-east-1:123456789012:function:fn:$LATEST/durable-execution/a1/b2"

func newDurableSDKClient(t *testing.T) *lambdasdk.Client {
	t.Helper()

	h := lambda.NewHandler(newLayerBackend(t))
	h.DefaultRegion = "us-east-1"
	h.AccountID = "123456789012"

	client := newTestLambdaClient(t, h)

	_, err := client.CheckpointDurableExecution(t.Context(), &lambdasdk.CheckpointDurableExecutionInput{
		DurableExecutionArn: aws.String(pauseTestExecARN),
		CheckpointToken:     aws.String("t"),
	})
	require.NoError(t, err)

	return client
}

func execStatus(t *testing.T, client *lambdasdk.Client, includeData bool) *lambdasdk.GetDurableExecutionOutput {
	t.Helper()

	out, err := client.GetDurableExecution(t.Context(), &lambdasdk.GetDurableExecutionInput{
		DurableExecutionArn: aws.String(pauseTestExecARN), IncludeExecutionData: aws.Bool(includeData),
	})
	require.NoError(t, err)

	return out
}

func TestDurableExecutionPauseResumeSDK(t *testing.T) {
	t.Parallel()

	client := newDurableSDKClient(t)
	ctx := t.Context()

	_, err := client.PauseDurableExecution(ctx, &lambdasdk.PauseDurableExecutionInput{
		DurableExecutionArn:    aws.String(pauseTestExecARN),
		ClientToken:            aws.String("pause-1"),
		ExecutionTimeoutPaused: aws.Bool(false),
		Reason:                 aws.String("deploy freeze"),
	})
	require.NoError(t, err)

	paused := execStatus(t, client, true)
	assert.Equal(t, types.ExecutionStatusPaused, paused.Status)
	require.NotNil(t, paused.PauseDetails)
	assert.False(t, aws.ToBool(paused.PauseDetails.ExecutionTimeoutPaused))
	assert.Equal(t, "deploy freeze", aws.ToString(paused.PauseDetails.Reason))
	assert.NotNil(t, paused.PauseDetails.PauseRequestTimestamp)

	compact := execStatus(t, client, false)
	require.NotNil(t, compact.PauseDetails)
	assert.Nil(t, compact.PauseDetails.Reason)

	_, err = client.PauseDurableExecution(ctx, &lambdasdk.PauseDurableExecutionInput{
		DurableExecutionArn:    aws.String(pauseTestExecARN),
		ClientToken:            aws.String("pause-1"),
		ExecutionTimeoutPaused: aws.Bool(false),
		Reason:                 aws.String("deploy freeze"),
	})
	require.NoError(t, err, "same client token is idempotent")

	_, err = client.PauseDurableExecution(ctx, &lambdasdk.PauseDurableExecutionInput{
		DurableExecutionArn: aws.String(pauseTestExecARN),
	})
	require.Error(t, err)
	assert.Equal(t, "ResourceConflictException", sdkErrCode(t, err))

	_, err = client.CheckpointDurableExecution(ctx, &lambdasdk.CheckpointDurableExecutionInput{
		DurableExecutionArn: aws.String(pauseTestExecARN), CheckpointToken: aws.String("t"),
	})
	require.Error(t, err)
	assert.Equal(t, "ResourceConflictException", sdkErrCode(t, err))

	_, err = client.ResumeDurableExecution(ctx, &lambdasdk.ResumeDurableExecutionInput{
		DurableExecutionArn: aws.String(pauseTestExecARN), Reason: aws.String("done"),
	})
	require.NoError(t, err)

	resumed := execStatus(t, client, true)
	assert.Equal(t, types.ExecutionStatusRunning, resumed.Status)
	assert.Nil(t, resumed.PauseDetails)

	hist, err := client.GetDurableExecutionHistory(ctx, &lambdasdk.GetDurableExecutionHistoryInput{
		DurableExecutionArn: aws.String(pauseTestExecARN),
	})
	require.NoError(t, err)

	kinds := make([]types.EventType, 0, len(hist.Events))
	for _, ev := range hist.Events {
		kinds = append(kinds, ev.EventType)

		if ev.EventType == types.EventTypeExecutionPaused {
			d := ev.ExecutionPausedDetails
			require.NotNil(t, d)
			assert.False(t, aws.ToBool(d.ExecutionTimeoutPaused))
			assert.Equal(t, "deploy freeze", aws.ToString(d.Reason.Payload))
		}

		if ev.EventType == types.EventTypeExecutionResumed {
			require.NotNil(t, ev.ExecutionResumedDetails)
			assert.Equal(t, "done", aws.ToString(ev.ExecutionResumedDetails.Reason.Payload))
		}
	}

	assert.Equal(
		t,
		[]types.EventType{
			types.EventTypeExecutionStarted,
			types.EventTypeExecutionPaused,
			types.EventTypeExecutionResumed,
		},
		kinds,
	)

	redacted, err := client.GetDurableExecutionHistory(ctx, &lambdasdk.GetDurableExecutionHistoryInput{
		DurableExecutionArn: aws.String(pauseTestExecARN), IncludeExecutionData: aws.Bool(false),
	})
	require.NoError(t, err)

	for _, ev := range redacted.Events {
		if ev.EventType == types.EventTypeExecutionPaused {
			assert.Nil(t, ev.ExecutionPausedDetails.Reason.Payload)
			assert.True(t, aws.ToBool(ev.ExecutionPausedDetails.Reason.Truncated))
		}
	}
}

func TestDurableExecutionDeleteSDK(t *testing.T) {
	t.Parallel()

	client := newDurableSDKClient(t)
	ctx := t.Context()

	_, err := client.DeleteDurableExecution(ctx, &lambdasdk.DeleteDurableExecutionInput{
		DurableExecutionArn: aws.String(pauseTestExecARN),
	})
	require.Error(t, err)
	assert.Equal(t, "ResourceConflictException", sdkErrCode(t, err), "a running execution cannot be deleted")

	_, err = client.StopDurableExecution(ctx, &lambdasdk.StopDurableExecutionInput{
		DurableExecutionArn: aws.String(pauseTestExecARN),
	})
	require.NoError(t, err)

	deleted, err := client.DeleteDurableExecution(ctx, &lambdasdk.DeleteDurableExecutionInput{
		DurableExecutionArn: aws.String(pauseTestExecARN),
	})
	require.NoError(t, err)
	assert.NotNil(t, deleted.DeletionRequestTimestamp)

	_, err = client.GetDurableExecution(ctx, &lambdasdk.GetDurableExecutionInput{
		DurableExecutionArn: aws.String(pauseTestExecARN),
	})
	require.Error(t, err)
	assert.Equal(t, "ResourceNotFoundException", sdkErrCode(t, err))
}

func TestDurableExecutionUnknownARNSDK(t *testing.T) {
	t.Parallel()

	client := newDurableSDKClient(t)
	missing := aws.String(pauseTestExecARN + "-missing")

	tests := []struct {
		call func() error
		name string
	}{
		{
			name: "pause",
			call: func() error {
				_, err := client.PauseDurableExecution(
					t.Context(), &lambdasdk.PauseDurableExecutionInput{DurableExecutionArn: missing})

				return err
			},
		},
		{
			name: "resume",
			call: func() error {
				_, err := client.ResumeDurableExecution(
					t.Context(), &lambdasdk.ResumeDurableExecutionInput{DurableExecutionArn: missing})

				return err
			},
		},
		{
			name: "delete",
			call: func() error {
				_, err := client.DeleteDurableExecution(
					t.Context(), &lambdasdk.DeleteDurableExecutionInput{DurableExecutionArn: missing})

				return err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.call()
			require.Error(t, err)
			assert.Equal(t, "ResourceNotFoundException", sdkErrCode(t, err))
		})
	}
}
