package dynamodb_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodbstreams"
	streamstypes "github.com/aws/aws-sdk-go-v2/service/dynamodbstreams/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	ddb "github.com/blackbirdworks/gopherstack/services/dynamodb"
)

const chainTable = "StreamsTestTable"

func chainKey(t *testing.T, r streamstypes.Record) string {
	t.Helper()

	s, ok := r.Dynamodb.Keys["pk"].(*streamstypes.AttributeValueMemberS)
	require.True(t, ok)

	return s.Value
}

func chainPut(t *testing.T, db *ddb.InMemoryDB, keys ...string) {
	t.Helper()

	for _, k := range keys {
		_, err := db.PutItem(t.Context(), makePutItem(chainTable, "pk", k))
		require.NoError(t, err)
	}
}

func chainRead(t *testing.T, db *ddb.InMemoryDB, iter **string, limit int32) []string {
	t.Helper()

	out, err := db.GetRecords(
		t.Context(),
		&dynamodbstreams.GetRecordsInput{ShardIterator: *iter, Limit: aws.Int32(limit)},
	)
	require.NoError(t, err)
	require.NotNil(t, out.NextShardIterator)

	*iter = out.NextShardIterator

	keys := make([]string, 0, len(out.Records))
	for _, r := range out.Records {
		keys = append(keys, chainKey(t, r))
	}

	return keys
}

func TestUnit_Streams_IteratorChainNoReplay(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		iType  streamstypes.ShardIteratorType
		want   []string
		seqIdx int
	}{
		{name: "latest", iType: streamstypes.ShardIteratorTypeLatest, want: []string{"w1", "w2", "w3"}},
		{
			name:  "trim horizon",
			iType: streamstypes.ShardIteratorTypeTrimHorizon,
			want:  []string{"p0", "p1", "p2", "w1", "w2", "w3"},
		},
		{
			name:   "at sequence",
			iType:  streamstypes.ShardIteratorTypeAtSequenceNumber,
			seqIdx: 1,
			want:   []string{"p1", "p2", "w1", "w2", "w3"},
		},
		{
			name:   "after sequence",
			iType:  streamstypes.ShardIteratorTypeAfterSequenceNumber,
			seqIdx: 1,
			want:   []string{"p2", "w1", "w2", "w3"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db := newStreamsTestDB(t)
			require.NoError(t, db.EnableStream(t.Context(), chainTable, "KEYS_ONLY"))
			chainPut(t, db, "p0", "p1", "p2")

			table, ok := db.GetTable(chainTable)
			require.True(t, ok)

			in := &dynamodbstreams.GetShardIteratorInput{
				StreamArn:         aws.String(table.StreamARN),
				ShardId:           aws.String(ddb.StreamShardID),
				ShardIteratorType: tt.iType,
			}

			if tt.iType == streamstypes.ShardIteratorTypeAtSequenceNumber ||
				tt.iType == streamstypes.ShardIteratorTypeAfterSequenceNumber {
				all, err := db.GetShardIterator(t.Context(), &dynamodbstreams.GetShardIteratorInput{
					StreamArn:         in.StreamArn,
					ShardId:           in.ShardId,
					ShardIteratorType: streamstypes.ShardIteratorTypeTrimHorizon,
				})
				require.NoError(t, err)

				recs, err := db.GetRecords(
					t.Context(),
					&dynamodbstreams.GetRecordsInput{ShardIterator: all.ShardIterator},
				)
				require.NoError(t, err)
				in.SequenceNumber = recs.Records[tt.seqIdx].Dynamodb.SequenceNumber
			}

			it, err := db.GetShardIterator(t.Context(), in)
			require.NoError(t, err)

			iter := it.ShardIterator

			got := make([]string, 0, len(tt.want))

			got = append(got, chainRead(t, db, &iter, 100)...)
			assert.Empty(t, chainRead(t, db, &iter, 100))
			assert.Empty(t, chainRead(t, db, &iter, 100))
			chainPut(t, db, "w1")
			got = append(got, chainRead(t, db, &iter, 100)...)
			assert.Empty(t, chainRead(t, db, &iter, 100))
			chainPut(t, db, "w2", "w3")
			got = append(got, chainRead(t, db, &iter, 1)...)
			got = append(got, chainRead(t, db, &iter, 1)...)
			assert.Empty(t, chainRead(t, db, &iter, 1))
			assert.Empty(t, chainRead(t, db, &iter, 1))

			assert.Equal(t, tt.want, got)
		})
	}
}

func TestUnit_Streams_IteratorChainTTLRemove(t *testing.T) {
	t.Parallel()

	db := newStreamsTestDB(t)
	require.NoError(t, db.EnableStream(t.Context(), chainTable, "KEYS_ONLY"))

	table, ok := db.GetTable(chainTable)
	require.True(t, ok)

	it, err := db.GetShardIterator(t.Context(), &dynamodbstreams.GetShardIteratorInput{
		StreamArn:         aws.String(table.StreamARN),
		ShardId:           aws.String(ddb.StreamShardID),
		ShardIteratorType: streamstypes.ShardIteratorTypeLatest,
	})
	require.NoError(t, err)

	iter := it.ShardIterator

	chainPut(t, db, "d")
	assert.Equal(t, []string{"d"}, chainRead(t, db, &iter, 10))
	assert.Empty(t, chainRead(t, db, &iter, 10))

	_, err = db.DeleteItem(t.Context(), makeDeleteItem(chainTable, "pk", "d"))
	require.NoError(t, err)

	out, err := db.GetRecords(t.Context(), &dynamodbstreams.GetRecordsInput{ShardIterator: iter})
	require.NoError(t, err)
	require.Len(t, out.Records, 1)
	assert.Equal(t, streamstypes.OperationTypeRemove, out.Records[0].EventName)

	out2, err := db.GetRecords(t.Context(), &dynamodbstreams.GetRecordsInput{ShardIterator: out.NextShardIterator})
	require.NoError(t, err)
	assert.Empty(t, out2.Records)
}
