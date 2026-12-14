package kinesis

import "context"

// UpdateStreamWarmThroughput configures pre-warmed throughput for a stream
// (kinesis@v1.53.0 api_op_UpdateStreamWarmThroughput.go:24-27: the stream goes
// UPDATING, then back to ACTIVE; Current stays at the old value until then).
func (b *InMemoryBackend) UpdateStreamWarmThroughput(
	ctx context.Context,
	input *UpdateStreamWarmThroughputInput,
) (*UpdateStreamWarmThroughputOutput, error) {
	if input.WarmThroughputMiBps <= 0 || input.WarmThroughputMiBps > maxWarmThroughputMiBps {
		return nil, ErrInvalidArgument
	}

	region := regionFromARNOrCtx(ctx, input.StreamARN, b.region)

	b.mu.Lock("UpdateStreamWarmThroughput")
	defer b.mu.Unlock()

	streamName := input.StreamName
	if streamName == "" {
		streamName = streamNameFromARN(input.StreamARN)
	}

	stream, err := b.resolveStreamTransitionLocked(region, streamName)
	if err != nil {
		return nil, err
	}
	stream.mu.Lock("UpdateStreamWarmThroughput.stream")
	defer stream.mu.Unlock()

	if stream.Status != streamStatusActive {
		return nil, ErrStreamNotActive
	}

	prev := stream.WarmThroughputMiBps
	stream.PrevWarmThroughputMiBps = prev
	stream.WarmThroughputMiBps = input.WarmThroughputMiBps
	stream.Status = streamStatusUpdating
	stream.ReadyAt = b.nowFunc().Add(streamTransitionDelay)
	arnOut, nameOut := stream.ARN, stream.Name

	return &UpdateStreamWarmThroughputOutput{
		StreamARN:  arnOut,
		StreamName: nameOut,
		WarmThroughput: WarmThroughputObject{
			CurrentMiBps: prev,
			TargetMiBps:  input.WarmThroughputMiBps,
		},
	}, nil
}

// UpdateStreamMode changes the mode of a stream identified by its ARN.
func (b *InMemoryBackend) UpdateStreamMode(ctx context.Context, input *UpdateStreamModeInput) error {
	region := regionFromARNOrCtx(ctx, input.StreamARN, b.region)

	b.mu.Lock("UpdateStreamMode")
	defer b.mu.Unlock()

	streamName := streamNameFromARN(input.StreamARN)
	stream, err := b.resolveStreamTransitionLocked(region, streamName)
	if err != nil {
		return err
	}
	stream.mu.Lock("UpdateStreamMode.stream")
	defer stream.mu.Unlock()

	if stream.Status != streamStatusActive {
		return ErrStreamNotActive
	}

	newMode := input.StreamModeDetails.StreamMode
	if newMode != streamModeProvisioned && newMode != streamModeOnDemand {
		return ErrInvalidArgument
	}

	// PROVISIONED -> ON_DEMAND does NOT reshard at transition time: "When you
	// switch from provisioned to on-demand capacity mode, your data stream
	// initially retains whatever shard count it had before the transition,
	// and from this point on, Kinesis Data Streams monitors your data
	// traffic and scales the shard count of this on-demand data stream
	// depending on your write throughput." (docs.aws.amazon.com/streams/
	// latest/dev/how-do-i-size-a-stream.html#switchingmodes). Any needed
	// growth happens reactively afterward, via maybeAutoScaleOnDemand on
	// subsequent PutRecord calls (see ondemand_scaling.go and PARITY.md) --
	// not here. A brand-new ON_DEMAND stream still starts at
	// defaultOnDemandShardCount via CreateStream, which this transition path
	// does not touch. ON_DEMAND -> PROVISIONED also keeps the current shard
	// count as the new provisioned baseline; AWS does not reshard on that
	// direction either.
	if newMode == streamModeProvisioned && b.queuesOnStreamLocked(stream.ARN) > 0 {
		return ErrStreamHasQueues
	}

	stream.StreamMode = newMode
	if newMode == streamModeProvisioned {
		stream.RecordDistributionStrategy = ""
	}

	// WarmThroughputMiBps is "only valid when the stream mode is being
	// updated to on-demand" (api_op_UpdateStreamMode.go); a value supplied
	// alongside a PROVISIONED transition is ignored, matching that
	// documented constraint. It is optional -- nil (omitted) preserves the
	// stream's stored value; any non-nil value, including 0, is applied.
	if newMode == streamModeOnDemand && input.WarmThroughputMiBps != nil {
		v := *input.WarmThroughputMiBps
		if v < 0 || v > maxWarmThroughputMiBps {
			return ErrInvalidArgument
		}
		stream.PrevWarmThroughputMiBps = stream.WarmThroughputMiBps
		stream.WarmThroughputMiBps = v
	}

	stream.Status = streamStatusUpdating
	stream.ReadyAt = b.nowFunc().Add(streamTransitionDelay)

	return nil
}
