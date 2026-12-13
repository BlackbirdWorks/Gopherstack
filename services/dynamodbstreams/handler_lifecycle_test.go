package dynamodbstreams_test

import (
	"encoding/json/v2"
	"fmt"
	"net/http"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	ddbsdk "github.com/aws/aws-sdk-go-v2/service/dynamodb"
	ddbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	ddbbackend "github.com/blackbirdworks/gopherstack/services/dynamodb"
	"github.com/blackbirdworks/gopherstack/services/dynamodbstreams"
)

// TestHandler_FullLifecycle_StreamsFlow drives the full enable -> put -> iterate ->
// read flow across all four operations (ListStreams, DescribeStream,
// GetShardIterator, GetRecords).
func TestHandler_FullLifecycle_StreamsFlow(t *testing.T) {
	t.Parallel()

	db := ddbbackend.NewInMemoryDB()
	ctx := t.Context()

	const tableName = "LifecycleTable"
	_, err := db.CreateTable(ctx, &ddbsdk.CreateTableInput{
		TableName: aws.String(tableName),
		KeySchema: []ddbtypes.KeySchemaElement{
			{AttributeName: aws.String("pk"), KeyType: ddbtypes.KeyTypeHash},
		},
		AttributeDefinitions: []ddbtypes.AttributeDefinition{
			{AttributeName: aws.String("pk"), AttributeType: ddbtypes.ScalarAttributeTypeS},
		},
		BillingMode: ddbtypes.BillingModePayPerRequest,
		StreamSpecification: &ddbtypes.StreamSpecification{
			StreamEnabled:  aws.Bool(true),
			StreamViewType: ddbtypes.StreamViewTypeNewAndOldImages,
		},
	})
	require.NoError(t, err)

	// Write 3 items: INSERT, MODIFY, REMOVE.
	_, err = db.PutItem(ctx, &ddbsdk.PutItemInput{
		TableName: aws.String(tableName),
		Item: map[string]ddbtypes.AttributeValue{
			"pk": &ddbtypes.AttributeValueMemberS{Value: "lifecycle-1"},
		},
	})
	require.NoError(t, err)

	_, err = db.PutItem(ctx, &ddbsdk.PutItemInput{
		TableName: aws.String(tableName),
		Item: map[string]ddbtypes.AttributeValue{
			"pk": &ddbtypes.AttributeValueMemberS{Value: "lifecycle-1"},
		},
	})
	require.NoError(t, err)

	_, err = db.DeleteItem(ctx, &ddbsdk.DeleteItemInput{
		TableName: aws.String(tableName),
		Key: map[string]ddbtypes.AttributeValue{
			"pk": &ddbtypes.AttributeValueMemberS{Value: "lifecycle-1"},
		},
	})
	require.NoError(t, err)

	table, ok := db.GetTable(tableName)
	require.True(t, ok)

	handler := dynamodbstreams.NewHandler(db)

	// Step 1: ListStreams.
	listResp := doRequest(t, handler, "ListStreams",
		fmt.Sprintf(`{"TableName":"%s"}`, tableName))
	require.Equal(t, http.StatusOK, listResp.Code)
	var listOut map[string]any
	require.NoError(t, json.Unmarshal(listResp.Body.Bytes(), &listOut, jsonx.V1()))
	streams, ok := listOut["Streams"].([]any)
	require.True(t, ok)
	require.Len(t, streams, 1)

	// Step 2: DescribeStream.
	descResp := doRequest(t, handler, "DescribeStream",
		fmt.Sprintf(`{"StreamArn":"%s"}`, table.StreamARN))
	require.Equal(t, http.StatusOK, descResp.Code)
	var descOut map[string]any
	require.NoError(t, json.Unmarshal(descResp.Body.Bytes(), &descOut, jsonx.V1()))
	streamDesc := descOut["StreamDescription"].(map[string]any)
	shards := streamDesc["Shards"].([]any)
	require.NotEmpty(t, shards)

	// Step 3: GetShardIterator.
	shardID := shards[0].(map[string]any)["ShardId"].(string)
	iterResp := doRequest(t, handler, "GetShardIterator",
		fmt.Sprintf(`{"StreamArn":"%s","ShardId":"%s","ShardIteratorType":"TRIM_HORIZON"}`,
			table.StreamARN, shardID))
	require.Equal(t, http.StatusOK, iterResp.Code)
	var iterOut map[string]any
	require.NoError(t, json.Unmarshal(iterResp.Body.Bytes(), &iterOut, jsonx.V1()))
	shardIter, ok := iterOut["ShardIterator"].(string)
	require.True(t, ok)

	// Step 4: GetRecords.
	recResp := doRequest(t, handler, "GetRecords",
		fmt.Sprintf(`{"ShardIterator":"%s"}`, shardIter))
	require.Equal(t, http.StatusOK, recResp.Code)
	var recOut map[string]any
	require.NoError(t, json.Unmarshal(recResp.Body.Bytes(), &recOut, jsonx.V1()))
	records, ok := recOut["Records"].([]any)
	require.True(t, ok)
	require.Len(t, records, 3, "must return all 3 stream events")

	// Verify event names.
	assert.Equal(t, "INSERT", records[0].(map[string]any)["eventName"])
	assert.Equal(t, "MODIFY", records[1].(map[string]any)["eventName"])
	assert.Equal(t, "REMOVE", records[2].(map[string]any)["eventName"])

	// Step 5: Use NextShardIterator to confirm no more records.
	nextIter := recOut["NextShardIterator"].(string)
	emptyResp := doRequest(t, handler, "GetRecords",
		fmt.Sprintf(`{"ShardIterator":"%s"}`, nextIter))
	require.Equal(t, http.StatusOK, emptyResp.Code)
	var emptyOut map[string]any
	require.NoError(t, json.Unmarshal(emptyResp.Body.Bytes(), &emptyOut, jsonx.V1()))
	emptyRecords, ok := emptyOut["Records"].([]any)
	if ok {
		assert.Empty(t, emptyRecords, "NextShardIterator must return no new records")
	}
}

func TestHandler_GetShardIterator_AtTimestampWire(t *testing.T) {
	t.Parallel()

	db, arn := newStreamsBackend(t, "TimestampWireTable")
	_, err := db.PutItem(t.Context(), &ddbsdk.PutItemInput{
		TableName: aws.String("TimestampWireTable"),
		Item:      map[string]ddbtypes.AttributeValue{"pk": &ddbtypes.AttributeValueMemberS{Value: "a"}},
	})
	require.NoError(t, err)

	handler := dynamodbstreams.NewHandler(db)

	tests := []struct {
		name     string
		ts       string
		wantCode int
		wantRecs int
	}{
		{name: "epoch seconds with millis", ts: "1000000000.480", wantCode: http.StatusOK, wantRecs: 1},
		{name: "future", ts: "99999999999", wantCode: http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			resp := doRequest(t, handler, "GetShardIterator", fmt.Sprintf(
				`{"StreamArn":"%s","ShardId":"%s","ShardIteratorType":"AT_TIMESTAMP","Timestamp":%s}`,
				arn, "shardId-00000000000000000001-00000001", tt.ts))
			require.Equal(t, tt.wantCode, resp.Code, resp.Body.String())

			if tt.wantCode != http.StatusOK {
				assert.Contains(t, resp.Body.String(), "ValidationException")

				return
			}

			var out map[string]any
			require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &out, jsonx.V1()))

			rec := doRequest(t, handler, "GetRecords", fmt.Sprintf(`{"ShardIterator":"%s"}`, out["ShardIterator"]))
			require.Equal(t, http.StatusOK, rec.Code)

			var recOut map[string]any
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &recOut, jsonx.V1()))
			assert.Len(t, recOut["Records"], tt.wantRecs)
		})
	}
}
