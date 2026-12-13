package app

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	kinesisbackend "github.com/blackbirdworks/gopherstack/services/kinesis"
)

func TestKinesisAdaptersReportShardLineage(t *testing.T) {
	t.Parallel()

	const arn = "arn:aws:kinesis:us-east-1:000000000000:stream/lineage"

	var clock atomic.Int64

	clock.Store(time.Now().UnixNano())

	bk := kinesisbackend.NewInMemoryBackendWithConfig("000000000000", "us-east-1").
		WithClock(func() time.Time { return time.Unix(0, clock.Load()) })

	require.NoError(t, bk.CreateStream(context.Background(), &kinesisbackend.CreateStreamInput{
		StreamName: "lineage", ShardCount: 2,
	}))
	clock.Add(int64(time.Minute))
	require.NoError(t, bk.MergeShards(context.Background(), &kinesisbackend.MergeShardsInput{
		StreamName: "lineage", ShardToMerge: "shardId-000000000000", AdjacentShardToMerge: "shardId-000000000001",
	}))

	want := map[string][]string{"shardId-000000000002": {"shardId-000000000000", "shardId-000000000001"}}

	lambdaParents, err := (&kinesisReaderAdapter{backend: bk}).KinesisShardParents(arn)
	require.NoError(t, err)
	assert.Equal(t, want, lambdaParents)

	pipeParents, err := (&pipesKinesisReaderAdapter{backend: bk}).KinesisShardParents(arn)
	require.NoError(t, err)
	assert.Equal(t, want, pipeParents)
}
