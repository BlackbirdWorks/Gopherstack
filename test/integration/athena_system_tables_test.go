package integration_test

import (
	"bytes"
	"io"
	"testing"
	"time"

	"github.com/apache/arrow-go/v18/arrow/ipc"
	"github.com/aws/aws-sdk-go-v2/aws"
	athenasdk "github.com/aws/aws-sdk-go-v2/service/athena"
	athenatypes "github.com/aws/aws-sdk-go-v2/service/athena/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIntegration_Athena_SystemTablesAndResultStream(t *testing.T) {
	t.Parallel()

	client := createAthenaClient(t)
	ctx := t.Context()

	_, err := client.DeleteSystemTableConfiguration(ctx, &athenasdk.DeleteSystemTableConfigurationInput{
		TableName: athenatypes.SystemTableNameAll,
	})
	require.NoError(t, err)

	_, err = client.CreateSystemTableConfiguration(ctx, &athenasdk.CreateSystemTableConfigurationInput{
		TableName: athenatypes.SystemTableNameAll,
	})
	require.NoError(t, err)

	got, err := client.GetSystemTableConfiguration(ctx, &athenasdk.GetSystemTableConfigurationInput{
		TableName: athenatypes.SystemTableNameAll,
	})
	require.NoError(t, err)
	assert.NotNil(t, got.CreatedAt)

	statuses, err := client.ListSystemTableStatuses(ctx, &athenasdk.ListSystemTableStatusesInput{})
	require.NoError(t, err)
	require.NotEmpty(t, statuses.Items)
	assert.True(t, aws.ToBool(statuses.Items[0].Enabled))

	_, err = client.DeleteSystemTableConfiguration(ctx, &athenasdk.DeleteSystemTableConfigurationInput{
		TableName: athenatypes.SystemTableNameAll,
	})
	require.NoError(t, err)

	start, err := client.StartQueryExecution(ctx, &athenasdk.StartQueryExecutionInput{
		QueryString: aws.String("SELECT 1 AS one"),
		WorkGroup:   aws.String("primary"),
	})
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		d, dErr := client.GetQueryExecution(
			ctx,
			&athenasdk.GetQueryExecutionInput{QueryExecutionId: start.QueryExecutionId},
		)

		return dErr == nil && d.QueryExecution.Status.State == athenatypes.QueryExecutionStateSucceeded
	}, 30*time.Second, 50*time.Millisecond, "query should succeed")

	stream, err := client.GetQueryResultStream(
		ctx,
		&athenasdk.GetQueryResultStreamInput{QueryExecutionId: start.QueryExecutionId},
	)
	require.NoError(t, err)

	data, err := io.ReadAll(stream.Body)
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())

	rd, err := ipc.NewReader(bytes.NewReader(data))
	require.NoError(t, err)

	defer rd.Release()

	assert.Equal(t, "one", rd.Schema().Field(0).Name)
}
