package kinesis

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"sort"
	"strings"
	"time"
)

// consumerNameRe validates Kinesis consumer names: same charset as stream names.
var consumerNameRe = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,128}$`)

// isValidConsumerName reports whether s is a valid Kinesis consumer name.
func isValidConsumerName(s string) bool {
	return consumerNameRe.MatchString(s)
}

// consumerInfoFromARN extracts the stream name and consumer name from a consumer ARN.
// Consumer ARN format: arn:aws:kinesis:{region}:{account}:stream/{stream}/consumer/{name}:{timestamp}.
func consumerInfoFromARN(consumerARN string) (string, string) {
	parts := strings.Split(consumerARN, ":")
	const arnConsumerResourceIdx = 5
	if len(parts) <= arnConsumerResourceIdx {
		return "", ""
	}

	resourcePath := parts[arnConsumerResourceIdx]
	segments := strings.Split(resourcePath, "/")
	// segments: ["stream", "{streamName}", "consumer", "{consumerName}"]
	const expectedSegments = 4
	if len(segments) < expectedSegments {
		return "", ""
	}

	return segments[1], segments[3]
}

// buildConsumerARN builds a Kinesis consumer ARN from stream ARN, consumer name, and creation timestamp.
func buildConsumerARN(streamARN, consumerName string, createdAt time.Time) string {
	return fmt.Sprintf("%s/consumer/%s:%d", streamARN, consumerName, createdAt.Unix())
}

// RegisterStreamConsumer registers a new enhanced fan-out consumer on a stream.
func (b *InMemoryBackend) RegisterStreamConsumer(
	ctx context.Context,
	input *RegisterStreamConsumerInput,
) (*RegisterStreamConsumerOutput, error) {
	region := regionFromARNOrCtx(ctx, input.StreamARN, b.region)

	b.mu.RLock("RegisterStreamConsumer")

	streamName := streamNameFromARN(input.StreamARN)
	stream, ok := b.streams.Get(streamKey(region, streamName))

	if !ok {
		b.mu.RUnlock()

		return nil, ErrStreamNotFound
	}
	stream.mu.Lock("RegisterStreamConsumer.stream")
	queueCount := b.queuesOnStreamLocked(stream.ARN)
	b.mu.RUnlock()
	defer stream.mu.Unlock()

	if stream.Consumers == nil {
		stream.Consumers = make(map[string]*Consumer)
	}

	if !isValidConsumerName(input.ConsumerName) {
		return nil, ErrInvalidArgument
	}

	if _, exists := stream.Consumers[input.ConsumerName]; exists {
		return nil, ErrConsumerAlreadyExists
	}

	// AWS caps enhanced fan-out registrations at 20 consumers per stream.
	if len(stream.Consumers)+queueCount >= maxConsumersPerStream {
		return nil, ErrLimitExceeded
	}

	if err := validateTagKVs(input.Tags); err != nil {
		return nil, err
	}
	if len(input.Tags) > maxTagsPerStream {
		return nil, ErrTagLimitExceeded
	}

	now := time.Now()
	consumerARN := buildConsumerARN(input.StreamARN, input.ConsumerName, now)

	var consumerTags map[string]string
	if len(input.Tags) > 0 {
		consumerTags = make(map[string]string, len(input.Tags))
		maps.Copy(consumerTags, input.Tags)
	}

	consumer := &Consumer{
		ConsumerName:              input.ConsumerName,
		ConsumerARN:               consumerARN,
		ConsumerStatus:            consumerStatusActive,
		ConsumerCreationTimestamp: now,
		StreamARN:                 input.StreamARN,
		Tags:                      consumerTags,
	}
	stream.Consumers[input.ConsumerName] = consumer

	return &RegisterStreamConsumerOutput{Consumer: *consumer}, nil
}

// DescribeStreamConsumer returns details about a registered consumer.
// Lookup is by ConsumerARN, or by StreamARN + ConsumerName.
func (b *InMemoryBackend) DescribeStreamConsumer(
	ctx context.Context,
	input *DescribeStreamConsumerInput,
) (*DescribeStreamConsumerOutput, error) {
	var sName string
	var cName string
	var arnForRegion string
	if input.ConsumerARN != "" {
		sName, cName = consumerInfoFromARN(input.ConsumerARN)
		arnForRegion = input.ConsumerARN
	} else {
		sName = streamNameFromARN(input.StreamARN)
		cName = input.ConsumerName
		arnForRegion = input.StreamARN
	}

	region := regionFromARNOrCtx(ctx, arnForRegion, b.region)

	b.mu.RLock("DescribeStreamConsumer")
	stream, ok := b.streams.Get(streamKey(region, sName))
	if !ok {
		b.mu.RUnlock()
		if input.ConsumerARN != "" {
			return nil, ErrConsumerNotFound
		}

		return nil, ErrStreamNotFound
	}
	stream.mu.RLock("DescribeStreamConsumer.stream")
	b.mu.RUnlock()
	defer stream.mu.RUnlock()

	consumer, ok := stream.Consumers[cName]
	if !ok {
		return nil, ErrConsumerNotFound
	}

	cd := *consumer
	cd.Tags = maps.Clone(consumer.Tags)

	return &DescribeStreamConsumerOutput{ConsumerDescription: cd}, nil
}

// ListStreamConsumers lists all registered consumers for a stream.
func (b *InMemoryBackend) ListStreamConsumers(
	ctx context.Context,
	input *ListStreamConsumersInput,
) (*ListStreamConsumersOutput, error) {
	region := regionFromARNOrCtx(ctx, input.StreamARN, b.region)
	now := b.nowFunc()

	var token pageToken
	if input.NextToken != "" {
		var err error
		if token, err = decodePageToken(pageTokenKindConsumers, input.NextToken, now); err != nil {
			return nil, err
		}
	}

	b.mu.RLock("ListStreamConsumers")

	streamName := streamNameFromARN(input.StreamARN)
	stream, ok := b.streams.Get(streamKey(region, streamName))

	if !ok {
		b.mu.RUnlock()

		return nil, ErrStreamNotFound
	}
	stream.mu.RLock("ListStreamConsumers.stream")
	b.mu.RUnlock()
	defer stream.mu.RUnlock()

	consumers := make([]Consumer, 0, len(stream.Consumers))
	for _, c := range stream.Consumers {
		cp := *c
		cp.Tags = maps.Clone(c.Tags)
		consumers = append(consumers, cp)
	}

	// Sort for deterministic ordering.
	sort.Slice(consumers, func(i, j int) bool {
		return consumers[i].ConsumerName < consumers[j].ConsumerName
	})

	if input.NextToken != "" {
		if !token.matchesStream(stream) {
			return nil, ErrInvalidArgument
		}

		start := 0
		for start < len(consumers) && consumers[start].ConsumerName <= token.Cursor {
			start++
		}
		consumers = consumers[start:]
	}

	// Apply MaxResults cap.
	var nextToken string
	if input.MaxResults > 0 && input.MaxResults < len(consumers) {
		nextToken = encodePageToken(pageTokenKindConsumers, stream, consumers[input.MaxResults-1].ConsumerName, now)
		consumers = consumers[:input.MaxResults]
	}

	return &ListStreamConsumersOutput{Consumers: consumers, NextToken: nextToken}, nil
}

// DeregisterStreamConsumer removes a registered consumer from a stream.
func (b *InMemoryBackend) DeregisterStreamConsumer(ctx context.Context, input *DeregisterStreamConsumerInput) error {
	sName, cName := func() (string, string) {
		if input.ConsumerARN != "" {
			return consumerInfoFromARN(input.ConsumerARN)
		}

		return streamNameFromARN(input.StreamARN), input.ConsumerName
	}()

	arnForRegion := input.StreamARN
	if input.ConsumerARN != "" {
		arnForRegion = input.ConsumerARN
	}
	region := regionFromARNOrCtx(ctx, arnForRegion, b.region)

	b.mu.RLock("DeregisterStreamConsumer")
	stream, ok := b.streams.Get(streamKey(region, sName))
	if !ok {
		b.mu.RUnlock()

		return ErrStreamNotFound
	}
	stream.mu.Lock("DeregisterStreamConsumer.stream")
	b.mu.RUnlock()
	defer stream.mu.Unlock()

	if _, ok = stream.Consumers[cName]; !ok {
		return ErrConsumerNotFound
	}

	delete(stream.Consumers, cName)

	return nil
}

// subscribeToShardStartPos resolves a StartingPosition to a record index
// within shard. cutoff is the stream's retention cutoff (retentionCutoff,
// evaluated at the caller's now) -- TRIM_HORIZON and a too-old AT_TIMESTAMP
// both honor it the same way GetShardIterator does (see shard_iterators.go),
// instead of assuming ring-buffer position 0 is always still within
// retention.
func subscribeToShardStartPos(shard *Shard, pos StartingPosition, cutoff time.Time) (int, error) {
	switch pos.Type {
	case iteratorTypeTrimHorizon:
		return findTimestampPosition(&shard.Records, cutoff), nil
	case iteratorTypeLatest:
		return shard.Records.len(), nil
	case iteratorTypeAtSequenceNumber:
		return findSequencePosition(&shard.Records, pos.SequenceNumber, false), nil
	case iteratorTypeAfterSequenceNumber:
		return findSequencePosition(&shard.Records, pos.SequenceNumber, true), nil
	case iteratorTypeAtTimestamp:
		// Timestamp is required for AT_TIMESTAMP; a genuinely omitted value
		// (nil) is rejected rather than silently treated as position 0,
		// mirroring GetShardIterator (see shard_iterators.go).
		if pos.Timestamp == nil {
			return 0, ErrInvalidArgument
		}

		ts := *pos.Timestamp
		if ts.Before(cutoff) {
			ts = cutoff
		}

		return findTimestampPosition(&shard.Records, ts), nil
	default:
		return 0, ErrInvalidArgument
	}
}

// subscribeToShardContinuationSeq derives SubscribeToShardEvent's
// ContinuationSequenceNumber for the "no new records this poll" case.
// api_op's own doc comment requires it even then: "Use this as SequenceNumber
// in the next call to SubscribeToShard ... captures your shard progress even
// when no data is written to the shard." (API_SubscribeToShardEvent.html).
// When the caller already advanced past a real delivered record
// (pos.SequenceNumber set, via AFTER_SEQUENCE_NUMBER), that value is reused
// unchanged. Otherwise, if the shard already holds records (the subscriber
// started at LATEST/TRIM_HORIZON/AT_TIMESTAMP and is caught up to the tip),
// the last record's sequence number is used. A shard with no records at all
// yet has no real sequence number to report; "" is returned rather than
// fabricating one -- disclosed in PARITY.md as an approximation for that
// edge case only.
func subscribeToShardContinuationSeq(shard *Shard, pos StartingPosition) string {
	if pos.SequenceNumber != "" {
		return pos.SequenceNumber
	}
	if last := shard.Records.last(); last != nil {
		return last.SequenceNumber
	}

	return ""
}

// SubscribeToShard delivers records from a shard to an enhanced fan-out consumer.
// For mock purposes this is a single-shot delivery of all available records.
func (b *InMemoryBackend) SubscribeToShard(
	ctx context.Context,
	input *SubscribeToShardInput,
) (*SubscribeToShardOutput, error) {
	sName, cName := consumerInfoFromARN(input.ConsumerARN)
	region := regionFromARNOrCtx(ctx, input.ConsumerARN, b.region)

	b.mu.RLock("SubscribeToShard")

	stream, ok := b.streams.Get(streamKey(region, sName))
	if !ok {
		b.mu.RUnlock()

		return nil, ErrStreamNotFound
	}
	stream.mu.RLock("SubscribeToShard.stream")
	b.mu.RUnlock()
	defer stream.mu.RUnlock()

	if _, exists := stream.Consumers[cName]; !exists {
		return nil, ErrConsumerNotFound
	}

	shard := findShard(stream.Shards, input.ShardID)
	if shard == nil {
		return nil, ErrInvalidArgument
	}

	cutoff := retentionCutoff(stream, b.nowFunc())

	startPos, err := subscribeToShardStartPos(shard, input.StartingPosition, cutoff)
	if err != nil {
		return nil, err
	}

	enc := stream.EncryptionType
	if enc == "" {
		enc = encryptionTypeNone
	}

	n := shard.Records.len()
	records := make([]GetRecordResult, 0, n-startPos)

	for i := startPos; i < n; i++ {
		r := shard.Records.at(i)
		records = append(records, GetRecordResult{
			Data:                        r.Data,
			PartitionKey:                r.PartitionKey,
			SequenceNumber:              r.SequenceNumber,
			ApproximateArrivalTimestamp: r.ApproximateArrivalTimestamp,
			EncryptionType:              enc,
		})
	}

	continuationSeq := subscribeToShardContinuationSeq(shard, input.StartingPosition)
	if len(records) > 0 {
		continuationSeq = records[len(records)-1].SequenceNumber
	}

	millisBehind := int64(0)
	if n > 0 && startPos < n {
		millisBehind = time.Since(shard.Records.last().ApproximateArrivalTimestamp).Milliseconds()
	}

	return &SubscribeToShardOutput{
		Event: SubscribeToShardEvent{
			Records:                    records,
			ContinuationSequenceNumber: continuationSeq,
			MillisBehindLatest:         millisBehind,
		},
	}, nil
}
