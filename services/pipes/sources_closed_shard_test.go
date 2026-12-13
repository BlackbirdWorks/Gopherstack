package pipes_test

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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	kinesisbackend "github.com/blackbirdworks/gopherstack/services/kinesis"
	"github.com/blackbirdworks/gopherstack/services/pipes"
)

var errScriptedStream = errors.New("scripted stream")

const (
	closedShardKinesisARN = "arn:aws:kinesis:us-east-1:000000000000:stream/s"
	closedShardDDBARN     = "arn:aws:dynamodb:us-east-1:000000000000:table/t/stream/2026-01-01T00:00:00.000"
)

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

func (s *scriptedStream) counts(shardID string) (int, int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.iterCalls[shardID], s.recCalls[shardID]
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

type scriptedKinesis struct{ *scriptedStream }

func (r scriptedKinesis) GetShardIDs(string) ([]string, error) { return r.ids(), nil }

func (r scriptedKinesis) KinesisShardParents(string) (map[string][]string, error) {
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

func (r scriptedKinesis) GetShardIterator(_, shardID, _, _ string) (string, error) {
	return r.iterator(shardID), nil
}

func (r scriptedKinesis) GetRecords(token string, limit int) ([]pipes.KinesisRecord, string, error) {
	seqs, next, err := r.read(token, limit)
	if err != nil {
		return nil, "", err
	}

	recs := make([]pipes.KinesisRecord, len(seqs))
	for i, q := range seqs {
		recs[i] = pipes.KinesisRecord{PartitionKey: "p", SequenceNumber: q, Data: []byte(q)}
	}

	return recs, next, nil
}

type scriptedDDB struct{ *scriptedStream }

func (r scriptedDDB) DescribeStreamShards(string) ([]string, error) { return r.ids(), nil }

func (r scriptedDDB) StreamShardParents(string) (map[string]string, error) {
	out := map[string]string{}

	for _, sh := range r.shards {
		if sh.parent != "" {
			out[sh.id] = sh.parent
		}
	}

	return out, nil
}

func (r scriptedDDB) GetStreamShardIterator(_, shardID, _ string) (string, error) {
	return r.iterator(shardID), nil
}

func (r scriptedDDB) GetStreamRecords(token string, limit int) ([]pipes.DynamoDBStreamRecord, string, error) {
	seqs, next, err := r.read(token, limit)
	if err != nil {
		return nil, "", err
	}

	recs := make([]pipes.DynamoDBStreamRecord, len(seqs))
	for i, q := range seqs {
		recs[i] = pipes.DynamoDBStreamRecord{EventID: q, EventName: "INSERT", SequenceNumber: q}
	}

	return recs, next, nil
}

// dataCollector records the payload of every record a pipe delivers to its Lambda target.
type dataCollector struct {
	invoker mockPipeLambdaInvoker
}

func (c *dataCollector) data(t *testing.T) []string {
	t.Helper()

	c.invoker.mu.Lock()
	defer c.invoker.mu.Unlock()

	var out []string

	for _, payload := range c.invoker.payloads {
		var ev struct {
			Records []struct {
				Dynamodb struct {
					Seq string `json:"SequenceNumber"`
				} `json:"dynamodb"`
				Kinesis struct {
					Data string `json:"data"`
				} `json:"kinesis"`
			} `json:"Records"`
		}

		require.NoError(t, json.Unmarshal(payload, &ev, jsonx.V1()))

		for _, r := range ev.Records {
			if r.Dynamodb.Seq != "" {
				out = append(out, r.Dynamodb.Seq)

				continue
			}

			raw, err := base64.StdEncoding.DecodeString(r.Kinesis.Data)
			require.NoError(t, err)

			out = append(out, string(raw))
		}
	}

	return out
}

func newStreamPipe(t *testing.T, source string, ddb bool) (*pipes.Runner, *dataCollector) {
	t.Helper()

	backend := newTestPipeBackend(t)
	sp := &pipes.SourceParameters{}

	if ddb {
		sp.DynamoDBStreamParameters = &pipes.DynamoDBStreamSourceParameters{
			StartingPosition: "TRIM_HORIZON",
			BatchSize:        2,
		}
	} else {
		sp.KinesisStreamParameters = &pipes.KinesisStreamSourceParameters{
			StartingPosition: "TRIM_HORIZON",
			BatchSize:        2,
		}
	}

	_, err := backend.CreatePipe(t.Context(), pipes.CreatePipeInput{
		Name: "p", RoleARN: "arn:aws:iam::000000000000:role/r", Source: source,
		Target: "arn:aws:lambda:us-east-1:000000000000:function:fn", DesiredState: "RUNNING", SourceParameters: sp,
	})
	require.NoError(t, err)
	waitPipeRunning(t, backend, "p")

	col := &dataCollector{}
	runner := pipes.NewRunner(backend)
	runner.SetLambdaInvoker(&col.invoker)

	return runner, col
}

func TestPipeClosedShardFinishedOnce(t *testing.T) {
	t.Parallel()

	shards := []scriptedShard{
		{id: "s1", seqs: []string{"1", "2", "3"}, closed: true},
		{id: "s2", parent: "s1", seqs: []string{"4", "5"}},
	}

	tests := []struct {
		wire func(r *pipes.Runner, st *scriptedStream)
		name string
		arn  string
		ddb  bool
	}{
		{
			name: "dynamodb", arn: closedShardDDBARN, ddb: true,
			wire: func(r *pipes.Runner, st *scriptedStream) { r.SetDynamoDBStreamsReader(scriptedDDB{st}) },
		},
		{
			name: "kinesis", arn: closedShardKinesisARN,
			wire: func(r *pipes.Runner, st *scriptedStream) { r.SetKinesisReader(scriptedKinesis{st}) },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			runner, col := newStreamPipe(t, tt.arn, tt.ddb)
			st := newScriptedStream(shards)
			tt.wire(runner, st)

			for range 6 {
				pipes.PollAllPipesOnce(t.Context(), runner)
			}

			assert.Equal(t, []string{"1", "2", "3", "4", "5"}, col.data(t))

			iters, recs := st.counts("s1")
			assert.Equal(t, 1, iters, "a finished shard must not be re-iterated")
			assert.Equal(t, 2, recs, "a finished shard must not be re-read")
		})
	}
}

func TestPipeChildWaitsForParents(t *testing.T) {
	t.Parallel()

	tests := []struct {
		wire   func(r *pipes.Runner, st *scriptedStream)
		name   string
		arn    string
		shards []scriptedShard
		want   []string
		ddb    bool
	}{
		{
			name: "dynamodb", arn: closedShardDDBARN, ddb: true,
			shards: []scriptedShard{
				{id: "c", parent: "p", seqs: []string{"7"}},
				{id: "p", seqs: []string{"1", "2", "3"}, closed: true},
			},
			want: []string{"1", "2", "3", "7"},
			wire: func(r *pipes.Runner, st *scriptedStream) { r.SetDynamoDBStreamsReader(scriptedDDB{st}) },
		},
		{
			name: "kinesis split", arn: closedShardKinesisARN,
			shards: []scriptedShard{
				{id: "c", parent: "p", seqs: []string{"7"}},
				{id: "p", seqs: []string{"1", "2", "3"}, closed: true},
			},
			want: []string{"1", "2", "3", "7"},
			wire: func(r *pipes.Runner, st *scriptedStream) { r.SetKinesisReader(scriptedKinesis{st}) },
		},
		{
			name: "kinesis merge", arn: closedShardKinesisARN,
			shards: []scriptedShard{
				{id: "m", parent: "a", adjacent: "b", seqs: []string{"7"}},
				{id: "a", seqs: []string{"1", "2", "3"}, closed: true},
				{id: "b", seqs: []string{"4", "5", "6"}, closed: true},
			},
			want: []string{"1", "2", "4", "5", "3", "6", "7"},
			wire: func(r *pipes.Runner, st *scriptedStream) { r.SetKinesisReader(scriptedKinesis{st}) },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			runner, col := newStreamPipe(t, tt.arn, tt.ddb)
			st := newScriptedStream(tt.shards)
			tt.wire(runner, st)

			for range 2 {
				pipes.PollAllPipesOnce(t.Context(), runner)

				iters, _ := st.counts(tt.shards[0].id)
				assert.Zero(t, iters, "the child must not be read while a parent has records")
			}

			pipes.PollAllPipesOnce(t.Context(), runner)
			pipes.PollAllPipesOnce(t.Context(), runner)

			assert.Equal(t, tt.want, col.data(t))
		})
	}
}

type kinesisLineage struct {
	*kinesisbackend.InMemoryBackend
	name string
}

func (r kinesisLineage) describe() ([]kinesisbackend.ShardDescription, error) {
	out, err := r.DescribeStream(context.Background(), &kinesisbackend.DescribeStreamInput{StreamName: r.name})
	if err != nil {
		return nil, err
	}

	return out.Shards, nil
}

func (r kinesisLineage) GetShardIDs(string) ([]string, error) {
	shards, err := r.describe()
	if err != nil {
		return nil, err
	}

	ids := make([]string, len(shards))
	for i, s := range shards {
		ids[i] = s.ShardID
	}

	return ids, nil
}

func (r kinesisLineage) KinesisShardParents(string) (map[string][]string, error) {
	shards, err := r.describe()
	if err != nil {
		return nil, err
	}

	parents := map[string][]string{}

	for _, s := range shards {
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

func (r kinesisLineage) GetRecords(token string, limit int) ([]pipes.KinesisRecord, string, error) {
	out, err := r.InMemoryBackend.GetRecords(context.Background(), &kinesisbackend.GetRecordsInput{
		ShardIterator: token, Limit: limit,
	})
	if err != nil {
		return nil, "", err
	}

	recs := make([]pipes.KinesisRecord, len(out.Records))
	for i, rec := range out.Records {
		recs[i] = pipes.KinesisRecord{
			PartitionKey:   rec.PartitionKey,
			SequenceNumber: rec.SequenceNumber,
			Data:           rec.Data,
		}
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

func TestPipeKinesisReshardKeepsOrderExactlyOnce(t *testing.T) {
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
					StreamName: stream, ShardToSplit: "shardId-000000000000",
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

			runner, col := newStreamPipe(t, closedShardKinesisARN, false)
			runner.SetKinesisReader(kinesisLineage{InMemoryBackend: bk, name: stream})

			for range 40 {
				pipes.PollAllPipesOnce(t.Context(), runner)
			}

			assertReshardDelivery(t, col.data(t))
		})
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
