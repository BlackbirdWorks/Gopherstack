package kinesis

import "context"

const (
	recordDistributionAuto             = "AUTO"
	recordDistributionUserPartitionKey = "USER_PARTITION_KEY"
)

// resolveRecordDistributionStrategy validates a requested strategy for a
// stream mode; AUTO is on-demand only (api_op_UpdateStreamRecordDistributionStrategy.go).
func resolveRecordDistributionStrategy(strategy, streamMode string) (string, error) {
	switch strategy {
	case "", recordDistributionUserPartitionKey:
		return "", nil
	case recordDistributionAuto:
		if streamMode != streamModeOnDemand {
			return "", ErrInvalidArgument
		}

		return recordDistributionAuto, nil
	default:
		return "", ErrInvalidArgument
	}
}

// effectiveDistributionStrategy is what DescribeStreamSummary reports: only
// on-demand streams carry a strategy.
func effectiveDistributionStrategy(stream *Stream) string {
	if stream.StreamMode != streamModeOnDemand {
		return ""
	}

	if stream.RecordDistributionStrategy == "" {
		return recordDistributionUserPartitionKey
	}

	return stream.RecordDistributionStrategy
}

// leastLoadedOpenShard spreads AUTO-strategy writes evenly: the open shard
// that has taken the fewest records, lowest index first on ties.
func leastLoadedOpenShard(shards []*Shard) *Shard {
	var best *Shard

	for _, s := range shards {
		if !s.Closed && (best == nil || s.NextSeq < best.NextSeq) {
			best = s
		}
	}

	return best
}

// UpdateStreamRecordDistributionStrategy switches an on-demand stream's strategy.
func (b *InMemoryBackend) UpdateStreamRecordDistributionStrategy(
	ctx context.Context, streamARN, strategy string,
) error {
	if strategy != recordDistributionAuto && strategy != recordDistributionUserPartitionKey {
		return ErrInvalidArgument
	}

	region := regionFromARNOrCtx(ctx, streamARN, b.region)

	b.mu.Lock("UpdateStreamRecordDistributionStrategy")
	defer b.mu.Unlock()

	stream, err := b.resolveStreamTransitionLocked(region, streamNameFromARN(streamARN))
	if err != nil {
		return err
	}

	stream.mu.Lock("UpdateStreamRecordDistributionStrategy.stream")
	defer stream.mu.Unlock()

	if stream.Status != streamStatusActive {
		return ErrStreamNotActive
	}

	if stream.StreamMode != streamModeOnDemand {
		return ErrInvalidArgument
	}

	if strategy == recordDistributionUserPartitionKey {
		strategy = ""
	}

	stream.RecordDistributionStrategy = strategy

	return nil
}
