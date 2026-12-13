package lambda

import (
	"context"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	ddbsdk "github.com/aws/aws-sdk-go-v2/service/dynamodb"
	ddbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/aws/aws-sdk-go-v2/service/dynamodbstreams"
	streamstypes "github.com/aws/aws-sdk-go-v2/service/dynamodbstreams/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	ddbbackend "github.com/blackbirdworks/gopherstack/services/dynamodb"
	kinesisbackend "github.com/blackbirdworks/gopherstack/services/kinesis"
)

var errScriptedStream = errors.New("scripted stream")

const closedShardDDBARN = "arn:aws:dynamodb:us-east-1:000000000000:table/t/stream/2026-01-01T00:00:00.000"

type scriptedShard struct {
	id       string
	parent   string
	adjacent string
	seqs     []string
	closed   bool
}

// scriptedStream serves a fixed shard layout; a closed shard returns an empty next iterator once drained.
type scriptedStream struct {
	iterCalls map[string]int
	recCalls  map[string]int
	shards    []scriptedShard
	mu        sync.Mutex
}

func newScriptedStream(shards []scriptedShard) *scriptedStream {
	return &scriptedStream{shards: shards, iterCalls: map[string]int{}, recCalls: map[string]int{}}
}

func (s *scriptedStream) ids() []string {
	out := make([]string, len(s.shards))
	for i, sh := range s.shards {
		out[i] = sh.id
	}

	return out
}

func (s *scriptedStream) iterator(shardID string) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.iterCalls[shardID]++

	return shardID + "|0"
}

func (s *scriptedStream) read(token string, limit int) ([]string, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	id, posStr, _ := strings.Cut(token, "|")
	pos, err := strconv.Atoi(posStr)
	if err != nil || id == "" {
		return nil, "", fmt.Errorf("%w: %q", errScriptedStream, token)
	}

	s.recCalls[id]++

	for _, sh := range s.shards {
		if sh.id != id {
			continue
		}

		end := min(pos+limit, len(sh.seqs))
		out := sh.seqs[pos:end]

		if sh.closed && end >= len(sh.seqs) {
			return out, "", nil
		}

		return out, id + "|" + strconv.Itoa(end), nil
	}

	return nil, "", fmt.Errorf("%w: shard %q", errScriptedStream, id)
}

type scriptedDDBStream struct{ *scriptedStream }

func (r scriptedDDBStream) DescribeStreamShards(string) ([]string, error) { return r.ids(), nil }

func (r scriptedDDBStream) StreamShardParents(string) (map[string]string, error) {
	out := map[string]string{}

	for _, sh := range r.shards {
		if sh.parent != "" {
			out[sh.id] = sh.parent
		}
	}

	return out, nil
}

func (r scriptedDDBStream) GetStreamShardIterator(_, shardID, _ string) (string, error) {
	return r.iterator(shardID), nil
}

func (r scriptedDDBStream) GetStreamRecords(token string, limit int) ([]DynamoDBStreamRecord, string, error) {
	seqs, next, err := r.read(token, limit)
	if err != nil {
		return nil, "", err
	}

	recs := make([]DynamoDBStreamRecord, len(seqs))
	for i, q := range seqs {
		recs[i] = DynamoDBStreamRecord{EventID: q, EventName: "INSERT", SequenceNumber: q}
	}

	return recs, next, nil
}

type scriptedKinesisStream struct{ *scriptedStream }

func (r scriptedKinesisStream) GetShardIDs(string) ([]string, error) { return r.ids(), nil }

func (r scriptedKinesisStream) KinesisShardParents(string) (map[string][]string, error) {
	out := map[string][]string{}

	for _, sh := range r.shards {
		for _, id := range []string{sh.parent, sh.adjacent} {
			if id != "" {
				out[sh.id] = append(out[sh.id], id)
			}
		}
	}

	return out, nil
}

func (r scriptedKinesisStream) GetShardIterator(_, shardID, _, _ string) (string, error) {
	return r.iterator(shardID), nil
}

func (r scriptedKinesisStream) GetRecords(token string, limit int) ([]KinesisRecord, string, error) {
	seqs, next, err := r.read(token, limit)
	if err != nil {
		return nil, "", err
	}

	recs := make([]KinesisRecord, len(seqs))
	for i, q := range seqs {
		recs[i] = KinesisRecord{PartitionKey: "p", SequenceNumber: q, Data: []byte(q)}
	}

	return recs, next, nil
}

type seqCollector struct {
	seqs []string
	mu   sync.Mutex
}

func (c *seqCollector) invoker(t *testing.T) func(context.Context, string, []byte) invokeOutcome {
	t.Helper()

	return func(_ context.Context, _ string, payload []byte) invokeOutcome {
		var ev struct {
			Records []struct {
				Dynamodb struct {
					Seq string `json:"SequenceNumber"`
				} `json:"dynamodb"`
				Kinesis struct {
					Seq string `json:"sequenceNumber"`
				} `json:"kinesis"`
			} `json:"Records"`
		}

		require.NoError(t, json.Unmarshal(payload, &ev, jsonx.V1()))

		c.mu.Lock()
		defer c.mu.Unlock()

		for _, r := range ev.Records {
			c.seqs = append(c.seqs, r.Dynamodb.Seq+r.Kinesis.Seq)
		}

		return invokeOutcome{}
	}
}

func TestPollerClosedShardFinishedOnce(t *testing.T) {
	t.Parallel()

	shards := []scriptedShard{
		{id: "s1", seqs: []string{"1", "2", "3"}, closed: true},
		{id: "s2", parent: "s1", seqs: []string{"4", "5"}},
	}

	tests := []struct {
		wire func(p *EventSourcePoller, st *scriptedStream)
		name string
		arn  string
	}{
		{
			name: "dynamodb",
			arn:  closedShardDDBARN,
			wire: func(p *EventSourcePoller, st *scriptedStream) {
				p.SetDynamoDBStreamsReader(scriptedDDBStream{st})
			},
		},
		{
			name: "kinesis",
			arn:  testKinesisARN,
			wire: func(p *EventSourcePoller, st *scriptedStream) { p.kinesisReader = scriptedKinesisStream{st} },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newKafkaTestBackend(t)
			require.NoError(t, b.CreateFunction(&FunctionConfiguration{FunctionName: "f"}))
			_, err := b.CreateEventSourceMapping(&CreateEventSourceMappingInput{
				FunctionName: "f", EventSourceARN: tt.arn, StartingPosition: "TRIM_HORIZON",
				Enabled: true, BatchSize: 2,
			})
			require.NoError(t, err)

			st := newScriptedStream(shards)
			p := NewEventSourcePoller(b, nil)
			tt.wire(p, st)

			var got seqCollector

			p.streamInvoker = got.invoker(t)

			for range 6 {
				p.poll(t.Context())
			}

			assert.Equal(t, []string{"1", "2", "3", "4", "5"}, got.seqs)
			assert.Equal(t, 1, st.iterCalls["s1"], "a finished shard must not be re-iterated")
			assert.Equal(t, 2, st.recCalls["s1"], "a finished shard must not be re-read")
			assert.Equal(t, 1, st.iterCalls["s2"])
		})
	}
}

func TestPollerDDBChildWaitsForParent(t *testing.T) {
	t.Parallel()

	b := newKafkaTestBackend(t)
	require.NoError(t, b.CreateFunction(&FunctionConfiguration{FunctionName: "f"}))
	_, err := b.CreateEventSourceMapping(&CreateEventSourceMappingInput{
		FunctionName: "f", EventSourceARN: closedShardDDBARN, StartingPosition: "TRIM_HORIZON",
		Enabled: true, BatchSize: 2,
	})
	require.NoError(t, err)

	st := newScriptedStream([]scriptedShard{
		{id: "s1", seqs: []string{"1", "2", "3"}, closed: true},
		{id: "s2", parent: "s1", seqs: []string{"4"}},
	})
	p := NewEventSourcePoller(b, nil)
	p.SetDynamoDBStreamsReader(scriptedDDBStream{st})

	var got seqCollector

	p.streamInvoker = got.invoker(t)

	p.poll(t.Context())
	assert.Equal(t, []string{"1", "2"}, got.seqs, "the child must not be read while the parent has records")
	assert.Zero(t, st.iterCalls["s2"])

	p.poll(t.Context())
	assert.Equal(t, []string{"1", "2", "3", "4"}, got.seqs)
}

type countingDDB struct {
	db        *ddbbackend.InMemoryDB
	iterCalls map[string]int
	mu        sync.Mutex
}

func (r *countingDDB) DescribeStreamShards(arn string) ([]string, error) {
	out, err := r.db.DescribeStream(
		context.Background(), &dynamodbstreams.DescribeStreamInput{StreamArn: aws.String(arn)},
	)
	if err != nil {
		return nil, err
	}

	var ids []string
	for _, s := range out.StreamDescription.Shards {
		ids = append(ids, aws.ToString(s.ShardId))
	}

	return ids, nil
}

func (r *countingDDB) StreamShardParents(arn string) (map[string]string, error) {
	out, err := r.db.DescribeStream(
		context.Background(), &dynamodbstreams.DescribeStreamInput{StreamArn: aws.String(arn)},
	)
	if err != nil {
		return nil, err
	}

	parents := map[string]string{}

	for _, s := range out.StreamDescription.Shards {
		if s.ParentShardId != nil {
			parents[aws.ToString(s.ShardId)] = aws.ToString(s.ParentShardId)
		}
	}

	return parents, nil
}

func (r *countingDDB) GetStreamShardIterator(arn, shardID, iType string) (string, error) {
	r.mu.Lock()
	r.iterCalls[shardID]++
	r.mu.Unlock()

	out, err := r.db.GetShardIterator(context.Background(), &dynamodbstreams.GetShardIteratorInput{
		StreamArn: aws.String(arn), ShardId: aws.String(shardID),
		ShardIteratorType: streamstypes.ShardIteratorType(iType),
	})
	if err != nil {
		return "", err
	}

	return aws.ToString(out.ShardIterator), nil
}

func (r *countingDDB) GetStreamRecords(token string, limit int) ([]DynamoDBStreamRecord, string, error) {
	out, err := r.db.GetRecords(context.Background(), &dynamodbstreams.GetRecordsInput{
		ShardIterator: aws.String(token), Limit: aws.Int32(int32(limit)),
	})
	if err != nil {
		return nil, "", err
	}

	recs := make([]DynamoDBStreamRecord, len(out.Records))
	for i, rec := range out.Records {
		recs[i] = DynamoDBStreamRecord{
			EventID: aws.ToString(rec.EventID), EventName: string(rec.EventName),
			SequenceNumber: aws.ToString(rec.Dynamodb.SequenceNumber),
		}
	}

	return recs, aws.ToString(out.NextShardIterator), nil
}

func TestPollerDDBRingWrapDeliversEachRecordOnce(t *testing.T) {
	t.Parallel()

	db := ddbbackend.NewInMemoryDB()
	_, err := db.CreateTable(t.Context(), &ddbsdk.CreateTableInput{
		TableName: aws.String("t"),
		KeySchema: []ddbtypes.KeySchemaElement{{AttributeName: aws.String("pk"), KeyType: ddbtypes.KeyTypeHash}},
		AttributeDefinitions: []ddbtypes.AttributeDefinition{
			{AttributeName: aws.String("pk"), AttributeType: ddbtypes.ScalarAttributeTypeS},
		},
		BillingMode: ddbtypes.BillingModePayPerRequest,
		StreamSpecification: &ddbtypes.StreamSpecification{
			StreamEnabled: aws.Bool(true), StreamViewType: ddbtypes.StreamViewTypeKeysOnly,
		},
	})
	require.NoError(t, err)

	table, ok := db.GetTable("t")
	require.True(t, ok)

	put := func(from, to int) {
		for i := from; i <= to; i++ {
			_, perr := db.PutItem(t.Context(), &ddbsdk.PutItemInput{
				TableName: aws.String("t"),
				Item: map[string]ddbtypes.AttributeValue{
					"pk": &ddbtypes.AttributeValueMemberS{Value: strconv.Itoa(i)},
				},
			})
			require.NoError(t, perr)
		}
	}

	b := newKafkaTestBackend(t)
	require.NoError(t, b.CreateFunction(&FunctionConfiguration{FunctionName: "f"}))
	_, err = b.CreateEventSourceMapping(&CreateEventSourceMappingInput{
		FunctionName: "f", EventSourceARN: table.StreamARN, StartingPosition: "TRIM_HORIZON",
		Enabled: true, BatchSize: 100,
	})
	require.NoError(t, err)

	reader := &countingDDB{db: db, iterCalls: map[string]int{}}
	p := NewEventSourcePoller(b, nil)
	p.SetDynamoDBStreamsReader(reader)

	var got seqCollector

	p.streamInvoker = got.invoker(t)

	put(1, 990)

	for range 12 {
		p.poll(t.Context())
	}

	put(991, 1030)

	for range 12 {
		p.poll(t.Context())
	}

	require.Len(t, got.seqs, 1030)

	seen := map[string]struct{}{}
	for _, q := range got.seqs {
		seen[q] = struct{}{}
	}

	assert.Len(t, seen, 1030, "every record must be delivered exactly once")
	assert.Equal(t, 1, reader.iterCalls["shardId-00000000000000000001-00000001"], "the closed parent is iterated once")
}

func TestPollerKinesisChildWaitsForBothParents(t *testing.T) {
	t.Parallel()

	b := newKafkaTestBackend(t)
	require.NoError(t, b.CreateFunction(&FunctionConfiguration{FunctionName: "f"}))
	_, err := b.CreateEventSourceMapping(&CreateEventSourceMappingInput{
		FunctionName: "f", EventSourceARN: testKinesisARN, StartingPosition: "TRIM_HORIZON",
		Enabled: true, BatchSize: 2,
	})
	require.NoError(t, err)

	st := newScriptedStream([]scriptedShard{
		{id: "m", parent: "a", adjacent: "b", seqs: []string{"7"}},
		{id: "a", seqs: []string{"1", "2", "3"}, closed: true},
		{id: "b", seqs: []string{"4", "5", "6"}, closed: true},
	})
	p := NewEventSourcePoller(b, nil)
	p.kinesisReader = scriptedKinesisStream{st}

	var got seqCollector

	p.streamInvoker = got.invoker(t)

	for range 2 {
		p.poll(t.Context())
		assert.Zero(t, st.iterCalls["m"], "the merged child must wait for both parents")
	}

	p.poll(t.Context())

	assert.Equal(t, []string{"1", "2", "4", "5", "3", "6", "7"}, got.seqs)
}

type kinesisLineage struct {
	*kinesisbackend.InMemoryBackend
	name string
}

func (r kinesisLineage) GetShardIDs(string) ([]string, error) {
	out, err := r.DescribeStream(context.Background(), &kinesisbackend.DescribeStreamInput{StreamName: r.name})
	if err != nil {
		return nil, err
	}

	ids := make([]string, len(out.Shards))
	for i, s := range out.Shards {
		ids[i] = s.ShardID
	}

	return ids, nil
}

func (r kinesisLineage) KinesisShardParents(string) (map[string][]string, error) {
	out, err := r.DescribeStream(context.Background(), &kinesisbackend.DescribeStreamInput{StreamName: r.name})
	if err != nil {
		return nil, err
	}

	parents := map[string][]string{}

	for _, s := range out.Shards {
		for _, id := range []string{s.ParentShardID, s.AdjacentParentShardID} {
			if id != "" {
				parents[s.ShardID] = append(parents[s.ShardID], id)
			}
		}
	}

	return parents, nil
}

func (r kinesisLineage) GetShardIterator(_, shardID, iType, _ string) (string, error) {
	out, err := r.InMemoryBackend.GetShardIterator(context.Background(), &kinesisbackend.GetShardIteratorInput{
		StreamName: r.name, ShardID: shardID, ShardIteratorType: iType,
	})
	if err != nil {
		return "", err
	}

	return out.ShardIterator, nil
}

func (r kinesisLineage) GetRecords(token string, limit int) ([]KinesisRecord, string, error) {
	out, err := r.InMemoryBackend.GetRecords(context.Background(), &kinesisbackend.GetRecordsInput{
		ShardIterator: token, Limit: limit,
	})
	if err != nil {
		return nil, "", err
	}

	recs := make([]KinesisRecord, len(out.Records))
	for i, rec := range out.Records {
		recs[i] = KinesisRecord{PartitionKey: rec.PartitionKey, SequenceNumber: rec.SequenceNumber, Data: rec.Data}
	}

	return recs, out.NextShardIterator, nil
}

const kinesisUpperHashKey = "170141183460469231731687303715884105733"

func putKinesis(t *testing.T, bk *kinesisbackend.InMemoryBackend, stream, phase string, n int) {
	t.Helper()

	entries := make([]kinesisbackend.PutRecordsEntry, 0, 2*n)

	for i := range n {
		entries = append(entries,
			kinesisbackend.PutRecordsEntry{
				PartitionKey: "pkA", ExplicitHashKey: "1", Data: []byte(fmt.Sprintf("A-%s-%d", phase, i)),
			},
			kinesisbackend.PutRecordsEntry{
				PartitionKey:    "pkB",
				ExplicitHashKey: kinesisUpperHashKey,
				Data:            []byte(fmt.Sprintf("B-%s-%d", phase, i)),
			},
		)
	}

	_, err := bk.PutRecords(t.Context(), &kinesisbackend.PutRecordsInput{StreamName: stream, Records: entries})
	require.NoError(t, err)
}

func TestPollerKinesisReshardKeepsOrderExactlyOnce(t *testing.T) {
	t.Parallel()

	tests := []struct {
		reshard func(t *testing.T, bk *kinesisbackend.InMemoryBackend, stream string)
		name    string
		shards  int
	}{
		{
			name: "split", shards: 1,
			reshard: func(t *testing.T, bk *kinesisbackend.InMemoryBackend, stream string) {
				t.Helper()

				require.NoError(t, bk.SplitShard(t.Context(), &kinesisbackend.SplitShardInput{
					StreamName:         stream,
					ShardToSplit:       "shardId-000000000000",
					NewStartingHashKey: "170141183460469231731687303715884105728",
				}))
			},
		},
		{
			name: "merge", shards: 2,
			reshard: func(t *testing.T, bk *kinesisbackend.InMemoryBackend, stream string) {
				t.Helper()

				require.NoError(t, bk.MergeShards(t.Context(), &kinesisbackend.MergeShardsInput{
					StreamName:           stream,
					ShardToMerge:         "shardId-000000000000",
					AdjacentShardToMerge: "shardId-000000000001",
				}))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			const stream = "s"

			var clock atomic.Int64

			clock.Store(time.Now().UnixNano())

			bk := kinesisbackend.NewInMemoryBackendWithConfig("000000000000", "us-east-1").
				WithClock(func() time.Time { return time.Unix(0, clock.Load()) })
			settle := func() { clock.Add(int64(time.Minute)) }

			require.NoError(t, bk.CreateStream(t.Context(), &kinesisbackend.CreateStreamInput{
				StreamName: stream, ShardCount: tt.shards,
			}))

			settle()
			putKinesis(t, bk, stream, "pre", 5)
			tt.reshard(t, bk, stream)
			settle()
			putKinesis(t, bk, stream, "post", 5)

			b := newKafkaTestBackend(t)
			require.NoError(t, b.CreateFunction(&FunctionConfiguration{FunctionName: "f"}))
			_, err := b.CreateEventSourceMapping(&CreateEventSourceMappingInput{
				FunctionName: "f", EventSourceARN: testKinesisARN, StartingPosition: "TRIM_HORIZON",
				Enabled: true, BatchSize: 2,
			})
			require.NoError(t, err)

			p := NewEventSourcePoller(b, nil)
			p.kinesisReader = kinesisLineage{InMemoryBackend: bk, name: stream}

			var got dataCollector

			p.streamInvoker = got.invoker(t)

			for range 40 {
				p.poll(t.Context())
			}

			assertReshardDelivery(t, got.data)
		})
	}
}

type dataCollector struct {
	data []string
	mu   sync.Mutex
}

func (c *dataCollector) invoker(t *testing.T) func(context.Context, string, []byte) invokeOutcome {
	t.Helper()

	return func(_ context.Context, _ string, payload []byte) invokeOutcome {
		var ev struct {
			Records []struct {
				Kinesis struct {
					Data string `json:"data"`
				} `json:"kinesis"`
			} `json:"Records"`
		}

		require.NoError(t, json.Unmarshal(payload, &ev, jsonx.V1()))

		c.mu.Lock()
		defer c.mu.Unlock()

		for _, r := range ev.Records {
			raw, err := base64.StdEncoding.DecodeString(r.Kinesis.Data)
			require.NoError(t, err)

			c.data = append(c.data, string(raw))
		}

		return invokeOutcome{}
	}
}

func assertReshardDelivery(t *testing.T, data []string) {
	t.Helper()

	want := make([]string, 0, 20)

	for _, key := range []string{"A", "B"} {
		for _, phase := range []string{"pre", "post"} {
			for i := range 5 {
				want = append(want, fmt.Sprintf("%s-%s-%d", key, phase, i))
			}
		}
	}

	require.ElementsMatch(t, want, data, "every record exactly once")

	index := map[string]int{}
	for i, d := range data {
		index[d] = i
	}

	for _, key := range []string{"A", "B"} {
		for _, phase := range []string{"pre", "post"} {
			for i := 1; i < 5; i++ {
				assert.Less(
					t,
					index[fmt.Sprintf("%s-%s-%d", key, phase, i-1)],
					index[fmt.Sprintf("%s-%s-%d", key, phase, i)],
				)
			}
		}

		assert.Less(t, index[key+"-pre-4"], index[key+"-post-0"], "per-key order across the reshard")
	}

	lastPre, firstPost := 0, len(data)

	for d, i := range index {
		if strings.Contains(d, "-pre-") {
			lastPre = max(lastPre, i)
		} else {
			firstPost = min(firstPost, i)
		}
	}

	assert.Less(t, lastPre, firstPost, "children are read only after every parent is drained")
}
