package integration_test

import (
	"strconv"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/aws/aws-sdk-go-v2/service/dynamodbstreams"
	streamstypes "github.com/aws/aws-sdk-go-v2/service/dynamodbstreams/types"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ttlExpiredAgo puts an item's TTL far enough in the past that host and
// container wall clocks may disagree by many seconds and it is still expired.
const ttlExpiredAgo = time.Hour

func TestIntegration_DDB_TTL_Eviction(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)
	client := createDynamoDBClient(t)

	tableName := "TTLTestTable-" + uuid.NewString()
	ctx := t.Context()

	// 1. Create a table
	_, err := client.CreateTable(ctx, &dynamodb.CreateTableInput{
		TableName: aws.String(tableName),
		KeySchema: []types.KeySchemaElement{
			{AttributeName: aws.String("pk"), KeyType: types.KeyTypeHash},
		},
		AttributeDefinitions: []types.AttributeDefinition{
			{AttributeName: aws.String("pk"), AttributeType: types.ScalarAttributeTypeS},
		},
		BillingMode: types.BillingModePayPerRequest,
	})
	require.NoError(t, err)

	// Clean up table after test
	defer func() {
		_, _ = client.DeleteTable(t.Context(), &dynamodb.DeleteTableInput{
			TableName: aws.String(tableName),
		})
	}()

	// 2. Enable TTL
	_, err = client.UpdateTimeToLive(ctx, &dynamodb.UpdateTimeToLiveInput{
		TableName: aws.String(tableName),
		TimeToLiveSpecification: &types.TimeToLiveSpecification{
			AttributeName: aws.String("expires"),
			Enabled:       aws.Bool(true),
		},
	})
	require.NoError(t, err)

	// 3. Verify TTL Status
	desc, err := client.DescribeTimeToLive(ctx, &dynamodb.DescribeTimeToLiveInput{
		TableName: aws.String(tableName),
	})
	require.NoError(t, err)
	assert.Equal(t, types.TimeToLiveStatusEnabled, desc.TimeToLiveDescription.TimeToLiveStatus)
	assert.Equal(t, "expires", *desc.TimeToLiveDescription.AttributeName)

	// 4. Put an item that is already expired
	now := time.Now().Unix()
	_, err = client.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: aws.String(tableName),
		Item: map[string]types.AttributeValue{
			"pk":      &types.AttributeValueMemberS{Value: "expired-item"},
			"expires": &types.AttributeValueMemberN{Value: strconv.FormatInt(now-int64(ttlExpiredAgo.Seconds()), 10)},
		},
	})
	require.NoError(t, err)

	// 5. Put an item that is NOT expired
	_, err = client.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: aws.String(tableName),
		Item: map[string]types.AttributeValue{
			"pk":      &types.AttributeValueMemberS{Value: "active-item"},
			"expires": &types.AttributeValueMemberN{Value: strconv.FormatInt(now+3600, 10)},
		},
	})
	require.NoError(t, err)

	// 6. Wait for Janitor to sweep.
	// The Janitor interval in integration tests is likely the default (500ms).
	// We'll give it a few seconds to be sure.
	assert.Eventually(t, func() bool {
		out, scanErr := client.Scan(ctx, &dynamodb.ScanInput{
			TableName: aws.String(tableName),
		})
		if scanErr != nil {
			return false
		}
		// Expect only 1 item (the active one)
		return len(out.Items) == 1
	}, 5*time.Second, 500*time.Millisecond, "Expired item should have been evicted by janitor")

	// 7. Verify the correct item remains
	out, err := client.Scan(ctx, &dynamodb.ScanInput{
		TableName: aws.String(tableName),
	})
	require.NoError(t, err)
	require.Len(t, out.Items, 1)
	assert.Equal(t, "active-item", out.Items[0]["pk"].(*types.AttributeValueMemberS).Value)
}

func TestIntegration_DDB_TTL_StreamRecords(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ddbClient := createDynamoDBClient(t)
	streamsClient := createDynamoDBStreamsClient(t)

	tableName := "TTLStreamTestTable-" + uuid.NewString()
	ctx := t.Context()

	// 1. Create a table with both TTL and Streams enabled.
	_, err := ddbClient.CreateTable(ctx, &dynamodb.CreateTableInput{
		TableName: aws.String(tableName),
		KeySchema: []types.KeySchemaElement{
			{AttributeName: aws.String("pk"), KeyType: types.KeyTypeHash},
		},
		AttributeDefinitions: []types.AttributeDefinition{
			{AttributeName: aws.String("pk"), AttributeType: types.ScalarAttributeTypeS},
		},
		StreamSpecification: &types.StreamSpecification{
			StreamEnabled:  aws.Bool(true),
			StreamViewType: types.StreamViewTypeNewAndOldImages,
		},
		BillingMode: types.BillingModePayPerRequest,
	})
	require.NoError(t, err)

	defer func() {
		_, _ = ddbClient.DeleteTable(t.Context(), &dynamodb.DeleteTableInput{
			TableName: aws.String(tableName),
		})
	}()

	// 2. Enable TTL on the "expires" attribute.
	_, err = ddbClient.UpdateTimeToLive(ctx, &dynamodb.UpdateTimeToLiveInput{
		TableName: aws.String(tableName),
		TimeToLiveSpecification: &types.TimeToLiveSpecification{
			AttributeName: aws.String("expires"),
			Enabled:       aws.Bool(true),
		},
	})
	require.NoError(t, err)

	// 3. Insert an item that is already expired (TTL in the past).
	now := time.Now().Unix()
	_, err = ddbClient.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: aws.String(tableName),
		Item: map[string]types.AttributeValue{
			"pk":      &types.AttributeValueMemberS{Value: "soon-expired"},
			"expires": &types.AttributeValueMemberN{Value: strconv.FormatInt(now-int64(ttlExpiredAgo.Seconds()), 10)},
		},
	})
	require.NoError(t, err)

	// 4. Locate the stream so we can read records from it.
	listOut, err := streamsClient.ListStreams(ctx, &dynamodbstreams.ListStreamsInput{
		TableName: aws.String(tableName),
	})
	require.NoError(t, err)
	require.Len(t, listOut.Streams, 1)
	streamARN := listOut.Streams[0].StreamArn

	descOut, err := streamsClient.DescribeStream(ctx, &dynamodbstreams.DescribeStreamInput{
		StreamArn: streamARN,
	})
	require.NoError(t, err)
	require.NotEmpty(t, descOut.StreamDescription.Shards)
	shardID := descOut.StreamDescription.Shards[0].ShardId

	// 5. Obtain a TRIM_HORIZON iterator once, then chain through the stream by advancing
	// the iterator on each poll. This avoids re-reading records from the beginning on
	// every iteration while still detecting the REMOVE record when it appears.
	startIter, err := streamsClient.GetShardIterator(ctx, &dynamodbstreams.GetShardIteratorInput{
		StreamArn:         streamARN,
		ShardId:           shardID,
		ShardIteratorType: streamstypes.ShardIteratorTypeTrimHorizon,
	})
	require.NoError(t, err)
	require.NotNil(t, startIter.ShardIterator)

	currentIter := startIter.ShardIterator

	require.Eventually(t, func() bool {
		rOut, rErr := streamsClient.GetRecords(ctx, &dynamodbstreams.GetRecordsInput{
			ShardIterator: currentIter,
		})
		if rErr != nil {
			return false
		}

		for _, r := range rOut.Records {
			if r.EventName == streamstypes.OperationTypeRemove {
				return true
			}
		}

		// Advance iterator for the next poll only when no REMOVE found yet.
		if rOut.NextShardIterator != nil {
			currentIter = rOut.NextShardIterator
		}

		return false
	}, 10*time.Second, 500*time.Millisecond, "Expected REMOVE stream record from TTL eviction")

	// 6. Read the final set of records for detailed assertions using a fresh TRIM_HORIZON
	// iterator to capture the complete stream from the start.
	iterOut, err := streamsClient.GetShardIterator(ctx, &dynamodbstreams.GetShardIteratorInput{
		StreamArn:         streamARN,
		ShardId:           shardID,
		ShardIteratorType: streamstypes.ShardIteratorTypeTrimHorizon,
	})
	require.NoError(t, err)

	recordsOut, err := streamsClient.GetRecords(ctx, &dynamodbstreams.GetRecordsInput{
		ShardIterator: iterOut.ShardIterator,
	})
	require.NoError(t, err)

	var removeRecords []streamstypes.Record
	for _, r := range recordsOut.Records {
		if r.EventName == streamstypes.OperationTypeRemove {
			removeRecords = append(removeRecords, r)
		}
	}

	require.Len(t, removeRecords, 1, "expected exactly one REMOVE record in the stream")

	rec := removeRecords[0]
	assert.Equal(t, streamstypes.OperationTypeRemove, rec.EventName)
	require.NotNil(t, rec.Dynamodb, "stream record Dynamodb field must be set")
	require.NotNil(t, rec.Dynamodb.OldImage, "REMOVE record must have OldImage")
	assert.Nil(t, rec.Dynamodb.NewImage, "REMOVE record must not have NewImage")
	assert.Equal(t, "soon-expired", rec.Dynamodb.OldImage["pk"].(*streamstypes.AttributeValueMemberS).Value)
}
