package athena_test

import (
	"bytes"
	"io"
	"strconv"
	"testing"
	"time"

	"github.com/apache/arrow-go/v18/arrow"
	"github.com/apache/arrow-go/v18/arrow/ipc"
	"github.com/aws/aws-sdk-go-v2/aws"
	athenasdk "github.com/aws/aws-sdk-go-v2/service/athena"
	athenatypes "github.com/aws/aws-sdk-go-v2/service/athena/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func runToCompletion(t *testing.T, client *athenasdk.Client, query string) *string {
	t.Helper()

	ctx := t.Context()

	start, err := client.StartQueryExecution(ctx, &athenasdk.StartQueryExecutionInput{
		QueryString:           aws.String(query),
		WorkGroup:             aws.String("primary"),
		QueryExecutionContext: &athenatypes.QueryExecutionContext{Database: aws.String("shop")},
		ResultConfiguration:   &athenatypes.ResultConfiguration{OutputLocation: aws.String("s3://out/res/")},
	})
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		got, gerr := client.GetQueryExecution(
			ctx,
			&athenasdk.GetQueryExecutionInput{QueryExecutionId: start.QueryExecutionId},
		)
		require.NoError(t, gerr)

		return got.QueryExecution.Status.State == athenatypes.QueryExecutionStateSucceeded
	}, 10*time.Second, time.Millisecond)

	return start.QueryExecutionId
}

func readStream(t *testing.T, out *athenasdk.GetQueryResultStreamOutput) []byte {
	t.Helper()

	defer out.Body.Close()

	data, err := io.ReadAll(out.Body)
	require.NoError(t, err)

	return data
}

func TestGetQueryResultStream(t *testing.T) {
	t.Parallel()

	client := docsClient(t)
	ctx := t.Context()
	id := runToCompletion(t, client, "SELECT id, s.name AS name FROM docs ORDER BY id")

	out, err := client.GetQueryResultStream(ctx, &athenasdk.GetQueryResultStreamInput{QueryExecutionId: id})
	require.NoError(t, err)
	assert.Equal(t, "bytes", aws.ToString(out.AcceptRanges))
	assert.Equal(t, "application/vnd.apache.arrow.stream", aws.ToString(out.ContentType))

	data := readStream(t, out)

	rd, err := ipc.NewReader(bytes.NewReader(data))
	require.NoError(t, err)

	defer rd.Release()

	schema := rd.Schema()
	require.Len(t, schema.Fields(), 2)
	assert.Equal(t, "id", schema.Field(0).Name)
	assert.Equal(t, arrow.INT32, schema.Field(0).Type.ID())
	assert.Equal(t, arrow.STRING, schema.Field(1).Type.ID())

	var rows int64

	for rd.Next() {
		rows += rd.RecordBatch().NumRows()
	}

	require.NoError(t, rd.Err())
	assert.Equal(t, int64(2), rows)

	partial, err := client.GetQueryResultStream(ctx, &athenasdk.GetQueryResultStreamInput{
		QueryExecutionId: id, Range: aws.String("bytes=0-7"),
	})
	require.NoError(t, err)
	assert.Equal(t, "bytes 0-7/"+strconv.Itoa(len(data)), aws.ToString(partial.ContentRange))
	assert.Equal(t, data[:8], readStream(t, partial))

	_, err = client.GetQueryResultStream(ctx, &athenasdk.GetQueryResultStreamInput{
		QueryExecutionId: id, Range: aws.String("bytes=" + strconv.Itoa(len(data)+10) + "-"),
	})
	require.Error(t, err)
	assert.Equal(t, "RangeNotSatisfiableException", athenaErrCode(t, err))

	_, err = client.GetQueryResultStream(ctx, &athenasdk.GetQueryResultStreamInput{
		QueryExecutionId: id, Range: aws.String("garbage"),
	})
	require.Error(t, err)
	assert.Equal(t, "InvalidRequestException", athenaErrCode(t, err))

	_, err = client.GetQueryResultStream(ctx, &athenasdk.GetQueryResultStreamInput{
		QueryExecutionId: aws.String("missing"),
	})
	require.Error(t, err)
}
