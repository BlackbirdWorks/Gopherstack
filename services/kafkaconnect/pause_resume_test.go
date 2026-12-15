package kafkaconnect_test

import (
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	kafkaconnectsdk "github.com/aws/aws-sdk-go-v2/service/kafkaconnect"
	"github.com/aws/aws-sdk-go-v2/service/kafkaconnect/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func connectorStateOf(t *testing.T, c *kafkaconnectsdk.Client, arn *string) types.ConnectorState {
	t.Helper()

	d, err := c.DescribeConnector(t.Context(), &kafkaconnectsdk.DescribeConnectorInput{ConnectorArn: arn})
	require.NoError(t, err)

	return d.ConnectorState
}

func TestPauseResumeConnector(t *testing.T) {
	t.Parallel()

	client := newTestClient(t, newTestHandler())
	ctx := t.Context()

	created, err := client.CreateConnector(ctx, connectorInput(t, client, "pause-resume"))
	require.NoError(t, err)
	waitConnectorRunning(t, client, created.ConnectorArn)

	_, err = client.ResumeConnector(ctx, &kafkaconnectsdk.ResumeConnectorInput{ConnectorArn: created.ConnectorArn})
	require.ErrorContains(t, err, "ConflictException", "resume needs PAUSED")

	paused, err := client.PauseConnector(ctx, &kafkaconnectsdk.PauseConnectorInput{ConnectorArn: created.ConnectorArn})
	require.NoError(t, err)
	assert.Equal(t, aws.ToString(created.ConnectorArn), aws.ToString(paused.ConnectorArn))
	assert.Equal(t, types.ConnectorStatePausing, connectorStateOf(t, client, created.ConnectorArn))

	_, err = client.PauseConnector(ctx, &kafkaconnectsdk.PauseConnectorInput{ConnectorArn: created.ConnectorArn})
	require.ErrorContains(t, err, "ConflictException", "pause needs RUNNING")

	op, err := client.DescribeConnectorOperation(ctx, &kafkaconnectsdk.DescribeConnectorOperationInput{
		ConnectorOperationArn: paused.ConnectorOperationArn,
	})
	require.NoError(t, err)
	assert.Equal(t, types.ConnectorOperationStatePauseInProgress, op.ConnectorOperationState)
	assert.Equal(t, types.ConnectorOperationTypePauseConnector, op.ConnectorOperationType)

	require.Eventually(t, func() bool {
		return connectorStateOf(t, client, created.ConnectorArn) == types.ConnectorStatePaused
	}, 10*time.Second, 20*time.Millisecond)

	op, err = client.DescribeConnectorOperation(ctx, &kafkaconnectsdk.DescribeConnectorOperationInput{
		ConnectorOperationArn: paused.ConnectorOperationArn,
	})
	require.NoError(t, err)
	assert.Equal(t, types.ConnectorOperationStatePauseComplete, op.ConnectorOperationState)

	resumed, err := client.ResumeConnector(
		ctx,
		&kafkaconnectsdk.ResumeConnectorInput{ConnectorArn: created.ConnectorArn},
	)
	require.NoError(t, err)
	assert.Equal(t, types.ConnectorStateResuming, connectorStateOf(t, client, created.ConnectorArn))

	waitConnectorRunning(t, client, created.ConnectorArn)

	op, err = client.DescribeConnectorOperation(ctx, &kafkaconnectsdk.DescribeConnectorOperationInput{
		ConnectorOperationArn: resumed.ConnectorOperationArn,
	})
	require.NoError(t, err)
	assert.Equal(t, types.ConnectorOperationStateResumeComplete, op.ConnectorOperationState)
	assert.Equal(t, types.ConnectorOperationTypeResumeConnector, op.ConnectorOperationType)
}

func TestPauseResumeConnector_NotFound(t *testing.T) {
	t.Parallel()

	client := newTestClient(t, newTestHandler())
	missing := aws.String("arn:aws:kafkaconnect:us-east-1:123456789012:connector/nope/abc")

	_, err := client.PauseConnector(t.Context(), &kafkaconnectsdk.PauseConnectorInput{ConnectorArn: missing})
	require.ErrorContains(t, err, "NotFoundException")

	_, err = client.ResumeConnector(t.Context(), &kafkaconnectsdk.ResumeConnectorInput{ConnectorArn: missing})
	require.ErrorContains(t, err, "NotFoundException")
}
