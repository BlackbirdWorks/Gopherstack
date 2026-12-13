package pipes

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSweepStaleShardIteratorsClearsFinishedShards(t *testing.T) {
	t.Parallel()

	const (
		running = "arn:aws:pipes:us-east-1:000000000000:pipe/running"
		gone    = "arn:aws:pipes:us-east-1:000000000000:pipe/gone"
	)

	r := NewRunner(nil)

	for _, arn := range []string{running, gone} {
		r.storeNextIterator(arn+":s1", "")
		r.storeNextIterator(arn+":s2", "it")
	}

	r.sweepStaleShardIterators(map[string]struct{}{running: {}})

	assert.True(t, r.shardFinished(running+":s1"))
	assert.False(t, r.shardFinished(gone+":s1"))
	assert.Equal(t, []string{running + ":s2"}, r.shardIterators.Keys())
}
