package dynamodb_test

import (
	"fmt"
	"slices"
	"testing"
	"testing/synctest"
	"time"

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

// chainWrapped fills the stream past the ring buffer: 1005 writes leave seq 6..1005 retained and trimSeq 6.
func chainWrapped(t *testing.T) (*ddb.InMemoryDB, string, string) {
	t.Helper()

	db := newStreamsTestDB(t)
	require.NoError(t, db.EnableStream(t.Context(), chainTable, "KEYS_ONLY"))

	for i := 1; i <= 1005; i++ {
		chainPut(t, db, fmt.Sprintf("k%d", i))
	}

	table, ok := db.GetTable(chainTable)
	require.True(t, ok)

	desc, err := db.DescribeStream(t.Context(), &dynamodbstreams.DescribeStreamInput{
		StreamArn: aws.String(table.StreamARN),
	})
	require.NoError(t, err)

	shards := desc.StreamDescription.Shards
	require.Len(t, shards, 2)
	require.Equal(t, int64(6), db.StreamTrimSeq(chainTable))

	return db, table.StreamARN, aws.ToString(shards[1].ShardId)
}

func chainSeqStr(seq int64) *string { return aws.String(fmt.Sprintf("%020d", seq)) }

func TestUnit_Streams_IteratorsAfterRingWrap(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		iType     streamstypes.ShardIteratorType
		seq       *string
		wantErr   string
		wantFirst int
		wantCount int
	}{
		{name: "trim horizon", iType: streamstypes.ShardIteratorTypeTrimHorizon, wantFirst: 1001, wantCount: 5},
		{
			name: "at child start", iType: streamstypes.ShardIteratorTypeAtSequenceNumber,
			seq: chainSeqStr(1001), wantFirst: 1001, wantCount: 5,
		},
		{
			name: "after child start", iType: streamstypes.ShardIteratorTypeAfterSequenceNumber,
			seq: chainSeqStr(1001), wantFirst: 1002, wantCount: 4,
		},
		{
			name: "at newest", iType: streamstypes.ShardIteratorTypeAtSequenceNumber,
			seq: chainSeqStr(1005), wantFirst: 1005, wantCount: 1,
		},
		{
			name: "at trimmed", iType: streamstypes.ShardIteratorTypeAtSequenceNumber,
			seq: chainSeqStr(5), wantErr: "TrimmedDataAccessException",
		},
		{
			name: "after trimmed", iType: streamstypes.ShardIteratorTypeAfterSequenceNumber,
			seq: chainSeqStr(5), wantErr: "TrimmedDataAccessException",
		},
		{name: "latest", iType: streamstypes.ShardIteratorTypeLatest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db, streamARN, shardID := chainWrapped(t)

			it, err := db.GetShardIterator(t.Context(), &dynamodbstreams.GetShardIteratorInput{
				StreamArn:         aws.String(streamARN),
				ShardId:           aws.String(shardID),
				ShardIteratorType: tt.iType,
				SequenceNumber:    tt.seq,
			})
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)

				return
			}

			require.NoError(t, err)

			iter := it.ShardIterator
			got := chainRead(t, db, &iter, 1000)
			require.Len(t, got, tt.wantCount)

			for i, k := range got {
				assert.Equal(t, fmt.Sprintf("k%d", tt.wantFirst+i), k)
			}

			assert.Empty(t, chainRead(t, db, &iter, 1000))
		})
	}
}

func TestUnit_Streams_IteratorTrimmedAfterIssue(t *testing.T) {
	t.Parallel()

	db, streamARN, _ := chainWrapped(t)
	shardID := ddb.StreamShardID

	it, err := db.GetShardIterator(t.Context(), &dynamodbstreams.GetShardIteratorInput{
		StreamArn:         aws.String(streamARN),
		ShardId:           aws.String(shardID),
		ShardIteratorType: streamstypes.ShardIteratorTypeTrimHorizon,
	})
	require.NoError(t, err)

	chainPut(t, db, "k1006", "k1007", "k1008")

	_, err = db.GetRecords(t.Context(), &dynamodbstreams.GetRecordsInput{ShardIterator: it.ShardIterator})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "TrimmedDataAccessException")

	fresh, err := db.GetShardIterator(t.Context(), &dynamodbstreams.GetShardIteratorInput{
		StreamArn:         aws.String(streamARN),
		ShardId:           aws.String(shardID),
		ShardIteratorType: streamstypes.ShardIteratorTypeTrimHorizon,
	})
	require.NoError(t, err)

	out, err := db.GetRecords(
		t.Context(),
		&dynamodbstreams.GetRecordsInput{ShardIterator: fresh.ShardIterator, Limit: aws.Int32(1000)},
	)
	require.NoError(t, err)
	require.Len(t, out.Records, 992)
	assert.Equal(t, "k9", chainKey(t, out.Records[0]))
	assert.Equal(t, "k1000", chainKey(t, out.Records[len(out.Records)-1]))
	assert.Nil(t, out.NextShardIterator)
}

func TestUnit_Streams_ClosedParentAfterRingWrap(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		iType     streamstypes.ShardIteratorType
		seq       *string
		wantErr   string
		wantFirst int
	}{
		{name: "trim horizon", iType: streamstypes.ShardIteratorTypeTrimHorizon, wantFirst: 6},
		{
			name: "at oldest retained", iType: streamstypes.ShardIteratorTypeAtSequenceNumber,
			seq: chainSeqStr(6), wantFirst: 6,
		},
		{
			name: "after oldest retained", iType: streamstypes.ShardIteratorTypeAfterSequenceNumber,
			seq: chainSeqStr(6), wantFirst: 7,
		},
		{
			name: "at trimmed", iType: streamstypes.ShardIteratorTypeAtSequenceNumber,
			seq: chainSeqStr(5), wantErr: "TrimmedDataAccessException",
		},
		{
			name: "past shard end", iType: streamstypes.ShardIteratorTypeAtSequenceNumber,
			seq: chainSeqStr(1001), wantErr: "outside the bounds",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db, streamARN, _ := chainWrapped(t)

			it, err := db.GetShardIterator(t.Context(), &dynamodbstreams.GetShardIteratorInput{
				StreamArn:         aws.String(streamARN),
				ShardId:           aws.String(ddb.StreamShardID),
				ShardIteratorType: tt.iType,
				SequenceNumber:    tt.seq,
			})
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)

				return
			}

			require.NoError(t, err)

			out, err := db.GetRecords(
				t.Context(),
				&dynamodbstreams.GetRecordsInput{ShardIterator: it.ShardIterator, Limit: aws.Int32(1000)},
			)
			require.NoError(t, err)
			require.Len(t, out.Records, 1001-tt.wantFirst)
			assert.Equal(t, fmt.Sprintf("k%d", tt.wantFirst), chainKey(t, out.Records[0]))
			assert.Equal(t, "k1000", chainKey(t, out.Records[len(out.Records)-1]))
			assert.Nil(t, out.NextShardIterator, "reading to a closed shard's end returns no next iterator")
		})
	}
}

func TestUnit_Streams_IteratorChainAcrossRingWrap(t *testing.T) {
	t.Parallel()

	db := newStreamsTestDB(t)
	require.NoError(t, db.EnableStream(t.Context(), chainTable, "KEYS_ONLY"))

	for i := 1; i <= 998; i++ {
		chainPut(t, db, fmt.Sprintf("k%d", i))
	}

	table, ok := db.GetTable(chainTable)
	require.True(t, ok)

	it, err := db.GetShardIterator(t.Context(), &dynamodbstreams.GetShardIteratorInput{
		StreamArn:         aws.String(table.StreamARN),
		ShardId:           aws.String(ddb.StreamShardID),
		ShardIteratorType: streamstypes.ShardIteratorTypeLatest,
	})
	require.NoError(t, err)

	iter := it.ShardIterator

	var got []string

	for i := 999; i <= 1004; i++ {
		chainPut(t, db, fmt.Sprintf("k%d", i))

		out, rerr := db.GetRecords(
			t.Context(),
			&dynamodbstreams.GetRecordsInput{ShardIterator: iter, Limit: aws.Int32(10)},
		)
		require.NoError(t, rerr)

		for _, r := range out.Records {
			got = append(got, chainKey(t, r))
		}

		iter = out.NextShardIterator
		if iter != nil {
			continue
		}

		desc, derr := db.DescribeStream(t.Context(), &dynamodbstreams.DescribeStreamInput{
			StreamArn: aws.String(table.StreamARN),
		})
		require.NoError(t, derr)
		require.Len(t, desc.StreamDescription.Shards, 2)

		iter = chainIterator(
			t, db, table.StreamARN,
			aws.ToString(desc.StreamDescription.Shards[1].ShardId),
			streamstypes.ShardIteratorTypeTrimHorizon,
		)
		got = append(got, chainRead(t, db, &iter, 10)...)
	}

	assert.Equal(t, []string{"k999", "k1000", "k1001", "k1002", "k1003", "k1004"}, got)
	assert.Positive(t, db.StreamTrimSeq(chainTable), "the chain must have crossed a ring wrap")
	assert.Empty(t, chainRead(t, db, &iter, 10))
}

func TestUnit_Streams_TrimHorizonOnFullyTrimmedClosedShard(t *testing.T) {
	t.Parallel()

	db := newStreamsTestDB(t)
	require.NoError(t, db.EnableStream(t.Context(), chainTable, "KEYS_ONLY"))

	for i := 1; i <= 2005; i++ {
		chainPut(t, db, fmt.Sprintf("k%d", i))
	}

	table, ok := db.GetTable(chainTable)
	require.True(t, ok)

	streamARN := table.StreamARN

	desc, err := db.DescribeStream(t.Context(), &dynamodbstreams.DescribeStreamInput{StreamArn: aws.String(streamARN)})
	require.NoError(t, err)

	parent := desc.StreamDescription.Shards[0]
	require.NotNil(t, parent.SequenceNumberRange.EndingSequenceNumber, "precondition: parent shard is closed")

	it, err := db.GetShardIterator(t.Context(), &dynamodbstreams.GetShardIteratorInput{
		StreamArn:         aws.String(streamARN),
		ShardId:           parent.ShardId,
		ShardIteratorType: streamstypes.ShardIteratorTypeTrimHorizon,
	})
	require.NoError(t, err)

	out, err := db.GetRecords(t.Context(), &dynamodbstreams.GetRecordsInput{ShardIterator: it.ShardIterator})
	require.NoError(t, err)
	assert.Empty(t, out.Records)
	assert.Nil(t, out.NextShardIterator, "an exhausted closed shard returns no next iterator")
}

func chainIterator(
	t *testing.T, db *ddb.InMemoryDB, arn, shardID string, iType streamstypes.ShardIteratorType,
) *string {
	t.Helper()

	it, err := db.GetShardIterator(t.Context(), &dynamodbstreams.GetShardIteratorInput{
		StreamArn:         aws.String(arn),
		ShardId:           aws.String(shardID),
		ShardIteratorType: iType,
	})
	require.NoError(t, err)

	return it.ShardIterator
}

func TestUnit_Streams_ClosedShardCapNoDuplicates(t *testing.T) {
	t.Parallel()

	db := newStreamsTestDB(t)
	require.NoError(t, db.EnableStream(t.Context(), chainTable, "KEYS_ONLY"))

	for i := 1; i <= 998; i++ {
		chainPut(t, db, fmt.Sprintf("k%d", i))
	}

	table, ok := db.GetTable(chainTable)
	require.True(t, ok)

	parentIter := chainIterator(
		t, db, table.StreamARN, ddb.StreamShardID, streamstypes.ShardIteratorTypeTrimHorizon,
	)

	var parent []string

	parent = append(parent, chainRead(t, db, &parentIter, 1000)...)

	for i := 999; i <= 1002; i++ {
		chainPut(t, db, fmt.Sprintf("k%d", i))

		for parentIter != nil {
			out, err := db.GetRecords(
				t.Context(),
				&dynamodbstreams.GetRecordsInput{ShardIterator: parentIter, Limit: aws.Int32(1000)},
			)
			require.NoError(t, err)

			for _, r := range out.Records {
				parent = append(parent, chainKey(t, r))
			}

			parentIter = out.NextShardIterator
			if len(out.Records) == 0 {
				break
			}
		}
	}

	assert.Nil(t, parentIter, "closed parent must end with a nil NextShardIterator")

	desc, err := db.DescribeStream(t.Context(), &dynamodbstreams.DescribeStreamInput{
		StreamArn: aws.String(table.StreamARN),
	})
	require.NoError(t, err)
	require.Len(t, desc.StreamDescription.Shards, 2)

	child := desc.StreamDescription.Shards[1]
	require.Equal(t, ddb.StreamShardID, aws.ToString(child.ParentShardId))

	childIter := chainIterator(
		t, db, table.StreamARN, aws.ToString(child.ShardId), streamstypes.ShardIteratorTypeTrimHorizon,
	)
	childKeys := chainRead(t, db, &childIter, 1000)

	want := make([]string, 0, 1002)
	for i := 1; i <= 1002; i++ {
		want = append(want, fmt.Sprintf("k%d", i))
	}

	assert.True(t, slices.Equal(want, append(parent, childKeys...)), "parent+child must be the written sequence once")

	end := aws.ToString(desc.StreamDescription.Shards[0].SequenceNumberRange.EndingSequenceNumber)
	assert.Equal(t, fmt.Sprintf("%020d", len(parent)), end, "parent range must end at its last record")
}

func TestUnit_Streams_IteratorAtTimestamp(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		at      func(base time.Time) *time.Time
		wantErr string
		want    []string
	}{
		{
			name: "before first record",
			at:   func(b time.Time) *time.Time { return aws.Time(b.Add(-time.Hour)) },
			want: []string{"a1", "a2", "b1", "b2"},
		},
		{
			name: "exact first record",
			at:   aws.Time,
			want: []string{"a1", "a2", "b1", "b2"},
		},
		{
			name: "between batches",
			at:   func(b time.Time) *time.Time { return aws.Time(b.Add(5 * time.Second)) },
			want: []string{"b1", "b2"},
		},
		{
			name: "exact second batch",
			at:   func(b time.Time) *time.Time { return aws.Time(b.Add(10 * time.Second)) },
			want: []string{"b1", "b2"},
		},
		{
			name: "after newest",
			at:   func(b time.Time) *time.Time { return aws.Time(b.Add(15 * time.Second)) },
			want: []string{},
		},
		{
			name:    "future",
			at:      func(b time.Time) *time.Time { return aws.Time(b.Add(time.Hour)) },
			wantErr: "ValidationException",
		},
		{
			name:    "missing timestamp",
			at:      func(time.Time) *time.Time { return nil },
			wantErr: "ValidationException",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				db := newStreamsTestDB(t)
				require.NoError(t, db.EnableStream(t.Context(), chainTable, "KEYS_ONLY"))

				base := time.Now()

				chainPut(t, db, "a1", "a2")
				time.Sleep(10 * time.Second)
				chainPut(t, db, "b1", "b2")
				time.Sleep(5 * time.Second)

				table, ok := db.GetTable(chainTable)
				require.True(t, ok)

				it, err := db.GetShardIterator(t.Context(), &dynamodbstreams.GetShardIteratorInput{
					StreamArn:         aws.String(table.StreamARN),
					ShardId:           aws.String(ddb.StreamShardID),
					ShardIteratorType: streamstypes.ShardIteratorTypeAtTimestamp,
					Timestamp:         tt.at(base),
				})
				if tt.wantErr != "" {
					require.Error(t, err)
					assert.Contains(t, err.Error(), tt.wantErr)

					return
				}

				require.NoError(t, err)

				iter := it.ShardIterator
				assert.Equal(t, tt.want, chainRead(t, db, &iter, 100))

				chainPut(t, db, "c1")
				assert.Equal(t, []string{"c1"}, chainRead(t, db, &iter, 100))
			})
		})
	}
}
