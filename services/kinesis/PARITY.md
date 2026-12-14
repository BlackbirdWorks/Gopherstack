---
service: kinesis
sdk_module: aws-sdk-go-v2/service/kinesis@v1.59.1
last_audit_commit: 49cff86c4
last_audit_date: 2026-10-11
overall: A            # this pass (gopherstack-nbg8): the 2026-07-23 audit's "wire: ok" claim was false for DescribeAccountSettings/UpdateAccountSettings/UpdateMaxRecordSize/UpdateStreamWarmThroughput -- all four decoded wholly fabricated request/response shapes with no basis in the real SDK. Rebuilt all four around their real Input/Output shapes (MinimumThroughputBillingCommitmentInput/Output; MaxRecordSizeInKiB, not Bytes; WarmThroughputMiBps + the previously-unmodeled WarmThroughput Output object). Also found and fixed, while reading the whole operation rather than just the flagged field: DescribeLimits was silently dropping two of its four *required* output members (OnDemandStreamCount/OnDemandStreamCountLimit) -- also marked "wire: ok" -- and UpdateMaxRecordSize's Input had a StreamName field with no basis in the real shape (only StreamARN exists). This is the second and third time this service's manifest has positively claimed verification that was false (see gopherstack-3jqz for the first). Only remaining gap is KMSAccessDeniedException, honestly undeliverable without an IAM policy engine. gopherstack-r80d (required-OUTPUT-member sweep): re-extracted every "This member is required." field from every *Output struct across all 39 ops in the pinned SDK (17 required fields across 11 ops) and cross-checked each against the handler's success path. DescribeLimits (above) was the only miss, already fixed; the other 10 ops (DescribeStream, DescribeStreamConsumer, DescribeStreamSummary, GetRecords, GetResourcePolicy, ListStreams, ListTagsForStream, PutRecord, PutRecords, RegisterStreamConsumer) all populate their required members correctly. Service is settled for this bug class.
ops:
  IncreaseStreamRetentionPeriod: {wire: fixed, errors: ok, state: ok, persist: ok, note: "reverted 2b2086c9: that commit made equal-to-current RetentionPeriodHours return InvalidArgumentException (a strict reading of the aws-sdk-go-v2 doc comment 'Must be more than the current retention period'), which broke TestTerraform_Kinesis in CI -- terraform's aws_kinesis_stream resource issues IncreaseStreamRetentionPeriod even when the requested value already equals the stream's current retention (confirmed live: CreateStream -> 24h default -> Increase(48) OK -> a second Increase(48) against the already-48h stream 400'd with InvalidArgumentException before this fix). Real AWS tolerates the equal case rather than erroring on every no-drift re-apply, so restored equal-value == no-op success. Strictly-lower and out-of-[24,8760] values are still rejected. gopherstack-enpq (2026-08-22): Input had no StreamARN member at all (api_op_IncreaseStreamRetentionPeriod.go:43-58 (StreamARN:52) -- 'you must use either the StreamARN or the StreamName parameter, or both'); an ARN-only caller silently resolved to an empty stream name and 400'd. Fixed via resolveStreamNameAndRegion."}
  DecreaseStreamRetentionPeriod: {wire: fixed, errors: ok, state: ok, persist: ok, note: "reverted 2b2086c9, mirrored: equal-to-current RetentionPeriodHours is a no-op success again (not InvalidArgumentException), matching real AWS/terraform tolerance. Strictly-greater and below-24h-min values are still rejected. gopherstack-enpq (2026-08-22): same missing-StreamARN bug as IncreaseStreamRetentionPeriod (api_op_DecreaseStreamRetentionPeriod.go:39-54 (StreamARN:48)), fixed the same way."}
  CreateStream: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "fixed: ON_DEMAND now defaults to 4 shards (was 1); inline Tags now validated pre-mutation and persisted via TagResource instead of a lost handler-local map. 2026-08-23 (request-side accept-and-drop sweep): CreateStreamInput's own MaxRecordSizeInKiB/WarmThroughputMiBps members (api_op_CreateStream.go:101-121 -- distinct from the same-named UpdateMaxRecordSize/UpdateStreamWarmThroughput fields) had no Go field at all; the backend already tracks both (Stream.MaxRecordSizeBytes/WarmThroughputMiBps, read back by DescribeStreamSummary), so a caller specifying either at creation time silently got the 1 MiB default / zero throughput instead. Fixed via resolveCreateStreamMaxRecordSize plus the same range checks UpdateMaxRecordSize/UpdateStreamWarmThroughput already apply. 2026-09-26 (gopherstack-nbg8, transient-state pass): CreateStream/UpdateShardCount/MergeShards/SplitShard/StartStreamEncryption/StopStreamEncryption/UpdateStreamMode/DeleteStream now model real transient state (CREATING/UPDATING/DELETING via a lazy ReadyAt deadline resolved on the next read, no goroutines -- see services/dsql's resolveClusterLocked/services/dax's sweepClusterTransitionsLocked for the same pattern) instead of a stream always being ACTIVE. DescribeStream/DescribeStreamSummary/ListStreams now show the transient status; each of these ops now rejects a non-ACTIVE stream with ResourceInUseException, matching its declared SDK error set."}
  DeleteStream: {wire: fixed, errors: fixed, state: fixed, persist: ok, note: "fixed (gopherstack-enpq, cmd/structfielddiff): EnforceConsumerDeletion (real DeleteStreamInput member) was not accepted at all, so this backend deleted a stream unconditionally regardless of registered enhanced fan-out consumers -- more permissive than AWS, whose own doc comment says 'If this parameter is unset (null) or if you set it to false, and the stream has registered consumers, the call to DeleteStream fails with a ResourceInUseException.' Now checked against stream.Consumers before any mutation; new ErrStreamHasConsumers sentinel (ResourceInUseException) wired through resourceErrorDetails. Consumers themselves need no separate deletion step -- they are already keyed off the parent Stream struct (stream.Consumers), not a standalone global table, so they vanish with the stream regardless of EnforceConsumerDeletion's value once the delete is allowed to proceed. FIXED (gopherstack-6kj0, b8484292f): also left b.resourcePolicies[region][streamARN] behind, inherited by a recreated stream of the same name via GetResourcePolicy; now cleared alongside the FIS fault-injection entry. Regression: TestDeleteStream_ClearsResourcePolicyOnRecreate. 2026-09-26 (gopherstack-nbg8, transient-state pass): CreateStream/UpdateShardCount/MergeShards/SplitShard/StartStreamEncryption/StopStreamEncryption/UpdateStreamMode/DeleteStream now model real transient state (CREATING/UPDATING/DELETING via a lazy ReadyAt deadline resolved on the next read, no goroutines -- see services/dsql's resolveClusterLocked/services/dax's sweepClusterTransitionsLocked for the same pattern) instead of a stream always being ACTIVE. DescribeStream/DescribeStreamSummary/ListStreams now show the transient status; each of these ops now rejects a non-ACTIVE stream with ResourceInUseException, matching its declared SDK error set."}
  DescribeStream: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: Shards list now paginates (Limit/ExclusiveStartShardId/HasMoreShards); previously returned every shard in one page with HasMoreShards hardcoded false"}
  DescribeStreamSummary: {wire: fixed, errors: ok, state: ok, persist: ok, note: "gopherstack-enpq (2026-08-22): MaxRecordSizeInKiB and WarmThroughput (both real, optional StreamDescriptionSummary members, types/types.go) had no Go field at all -- the backend already tracks the underlying Stream.MaxRecordSizeBytes/WarmThroughputMiBps (set by UpdateMaxRecordSize/UpdateStreamWarmThroughput) but never surfaced either back on describe, so a client had no way to read back settings it had itself just applied. Fixed by adding both to DescribeStreamOutput and the wire response (WarmThroughput.Current/Target both mirror the synchronous-apply model UpdateStreamWarmThroughput already documents)."}
  ListStreams: {wire: fixed, errors: ok, state: ok, persist: ok, note: "gopherstack-wksw (2026-08-29): Limit's documented default AND max of 100 was not applied -- fixed, both directions now resolve to 100 (TestListStreams_DefaultLimit). 2026-09-18 (gopherstack-ud2): StreamSummaries (optional, types.StreamSummary) is now populated alongside the required StreamNames -- ListStreams was reshaped to paginate over []*Stream instead of []string so ARN/Status/CreatedAt/StreamMode ride along for free; previously only StreamNames was ever returned. TestListStreams_StreamSummaries (real aws-sdk-go-v2 client)."}
  PutRecord: {wire: ok, errors: ok, state: ok, persist: ok, note: "MD5 hash routing, explicit hash key, per-shard monotonic sequence numbers verified correct. SequenceNumberForOrdering is format-validated (2026-10-04) but otherwise needs no gate: confirmed non-issue for ordering (gopherstack-enpq) -- it is a client-side ordering hint only ('If this parameter is not set, records are coarsely ordered based on arrival time'), not a server-enforced/validated field, and this backend already assigns strictly increasing per-shard sequence numbers regardless of it."}
  PutRecords: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: empty Records list now rejected (was silently 200); stream-not-found now fails the whole call with top-level ResourceNotFoundException instead of InternalFailure on every result entry"}
  GetShardIterator: {wire: ok, errors: ok, state: fixed, persist: n/a, note: "TRIM_HORIZON/LATEST/AT_(AFTER_)SEQUENCE_NUMBER/AT_TIMESTAMP all verified; iterator token carries region so cross-region record stores stay isolated; fixed: AT_TIMESTAMP with a genuinely omitted Timestamp (JSON field absent, distinguished from an explicit epoch-zero value via *float64) now rejected InvalidArgumentException instead of silently reading from position 0. 2026-09-11 (gopherstack-s0ju item 3): TRIM_HORIZON previously always resolved to ring-buffer position 0, which is only actually the oldest untrimmed record once the background janitor sweep (janitor.go, real 1-minute ticker) has physically evicted expired ones -- a query issued between a DecreaseStreamRetentionPeriod call and the next sweep could return records already outside the new, shorter retention window. Now resolves synchronously via retentionCutoff(stream, now) (shards.go) and searches for the first record at/after that cutoff, matching 'TRIM_HORIZON - Start reading at the last untrimmed record in the shard' (api_op_GetShardIterator.go) exactly, independent of janitor timing. AT_TIMESTAMP with a Timestamp older than the retention cutoff now clamps up to the cutoff before searching, per the Input's own doc comment: 'If the time stamp is older than the current trim horizon, the iterator returned is for the oldest untrimmed data record (TRIM_HORIZON)' (same file). now is InMemoryBackend.nowFunc (new WithClock seam, store.go, mirroring services/polly's pattern) rather than time.Now(), so tests can drive retention edge cases deterministically. Tests: TestGetShardIterator_HonoursRetentionWindow, TestGetShardIterator_RetentionDecreaseAppliesBeforeJanitorSweep (retention_iterator_test.go)."}
  GetRecords: {wire: fixed, errors: ok, state: ok, persist: n/a, note: "fixed (gopherstack-enpq, cmd/structfielddiff): ChildShards (real GetRecordsOutput member, populated 'only when the end of the current shard is reached') had no Go field at all and was never returned, even though this backend already computes the exact end-of-shard condition (Closed && fully-consumed) to null out NextShardIterator. Same fix also caught a second, independent bug in that shared condition: NextShardIterator was always sent as an explicit empty string rather than omitted, and the real SDK deserializer reads an explicit \"\" as a non-nil *string, not nil -- so GetRecordsOutput's own doc-documented end-of-shard signal ('If set to null, the shard has been closed...') never actually fired for a real client, only json:\",omitempty\" makes that true. New childShardsOf walks stream.Shards for ParentShardID/AdjacentParentShardID matches (split children have one parent, merge children have two) and builds the real ChildShard{ShardId,ParentShards,HashKeyRange} shape. 10k-record / 10MiB caps and MillisBehindLatest re-verified unchanged. gopherstack-wksw (2026-08-29): Limit's documented default of 10,000 (api_op_GetRecords.go: 'Specify a value of up to 10,000 ... The default value is 10,000.') was wired as 1,000 (defaultGetRecordsLimit, models.go) -- a real client omitting Limit got a 10x-smaller page than AWS returns, silently changing pagination cadence (not a data-loss bug: the shard iterator still advances correctly and a follow-up GetRecords reads the rest, but every omitted-Limit call under-returned relative to the documented contract). Fixed: constant corrected to 10000. TestGetRecords_ZeroLimitDefaultsTo10000 (records_get_test.go) confirmed failing pre-fix (10500 records seeded, 0 Limit -> 1000 returned, not 10000); the pre-existing TestGetRecords_ZeroLimitUsesDefault only used 5 records so never crossed either candidate default and could not have caught this."}
  ListShards: {wire: fixed, errors: ok, state: ok, persist: n/a, note: "fixed: deleted invented 'AT_SHARD_ID' ShardFilterType (not in the real SDK enum) and its lineage-matching behavior; AFTER_SHARD_ID now implements the real exclusive-start-cursor-over-all-shards semantics; AT_TRIM_HORIZON/AT_TIMESTAMP/FROM_TIMESTAMP now do true per-shard-timestamp filtering (Shard.StartedAt/ClosedAt) instead of approximating as 'include everything'; AT_TIMESTAMP/FROM_TIMESTAMP now require ShardFilterTimestamp (InvalidArgumentException if omitted). gopherstack-enpq (2026-08-22): Input also had no StreamARN member (api_op_ListShards.go:46-126 (StreamARN:110)); fixed via resolveStreamNameAndRegion, also added StreamARN to the NextToken mutual-exclusion check. gopherstack-wksw (2026-08-29): MaxResults' documented default AND max of 1000 (api_op_ListShards.go) was applied only when MaxResults was explicitly set and smaller than the result -- an omitted MaxResults (or one > 1000) returned every matching shard unbounded. Ordinarily masked because the default filter (open shards only) is capped by maxShardsPerStream=100, but AT_TRIM_HORIZON/FROM_TRIM_HORIZON/FROM_TIMESTAMP include CLOSED lineage shards too, which DescribeStream's own comment notes 'accumulates ... forever' for a heavily-resharded stream -- a real account can cross 1000. Fixed both directions to resolve to 1000. TestListShards_DefaultMaxResults (whitebox_test.go, package kinesis -- 1500 shards fabricated directly since reaching this count via real resharding isn't the thing under test) confirmed failing pre-fix (1500 returned). 2026-10-05: StreamCreationTimestamp is applied (a mismatch is ResourceNotFoundException) and conflicts with NextToken."}
  RegisterStreamConsumer: {wire: fixed, errors: ok, state: ok, persist: ok, note: "fixed: added missing 20-consumers-per-stream limit (LimitExceededException). gopherstack-enpq (2026-08-22): Tags (real, optional RegisterStreamConsumerInput member -- api_op_RegisterStreamConsumer.go: 'You can add tags to the registered consumer when making a RegisterStreamConsumer request by setting the Tags parameter') had no Go field at all and was silently dropped. Fixed: Consumer gained a Tags map (additive, no snapshot version bump), and ListTagsForResource/TagResource/UntagResource now route to it for a consumer ARN -- previously these three only ever resolved a *stream* ARN (streamNameFromARN unconditionally), so a consumer ARN always 404'd even after this fix's own Tags parameter worked. 2026-08-19 wrapper-key/nested-shape sweep: the Consumer object in the response was wired from the same jsonConsumer struct DescribeStreamConsumer uses, which carries a StreamARN key -- but the real types.Consumer (deserializers.go:6279-6349, used by RegisterStreamConsumer and ListStreamConsumers) has no StreamARN member at all; only types.ConsumerDescription (deserializers.go:6353-6432, DescribeStreamConsumer only) does. Fabricated key with no case in the real per-field switch (falls to its silent default, so a real client never broke, just received an extra ignored key). Split into jsonConsumer (no StreamARN) and jsonConsumerDescription (StreamARN); handler_consumers.go."}
  DescribeStreamConsumer: {wire: ok, errors: ok, state: ok, persist: ok, note: "2026-08-19: ConsumerDescription's StreamARN confirmed correct (real types.ConsumerDescription member, deserializers.go:6403-6410) -- only the sibling ops' fabricated copy of it was wrong; see RegisterStreamConsumer."}
  ListStreamConsumers: {wire: fixed, errors: ok, state: ok, persist: ok, note: "2026-08-19: same fabricated Consumer.StreamARN key as RegisterStreamConsumer (real types.Consumer has no StreamARN), same fix (jsonConsumer). gopherstack-wksw (2026-08-29): MaxResults' documented default of 100 (api_op_ListStreamConsumers.go) is also only applied when explicitly set and smaller than the result (same pattern as ListShards, consumers.go:197) -- judged NOT to need fixing: RegisterStreamConsumer enforces maxConsumersPerStream=20 (models.go:93) as a hard cap with no deletion-then-recreation-past-the-cap path modeled, so the unbounded branch can never actually return more than 20 consumers, structurally under the 100 default. Left as-is per RESTRAINT (medialive ListOfferings precedent) rather than fixed defensively."}
  DeregisterStreamConsumer: {wire: ok, errors: ok, state: ok, persist: ok}
  SubscribeToShard: {wire: fixed, errors: ok, state: fixed, persist: n/a, note: "event-stream binary framing verified byte-for-byte (prelude/CRC/headers); polling goroutine bounded by a real 5-min deadline, no leak; fixed: AT_TIMESTAMP with a genuinely omitted Timestamp now rejected InvalidArgumentException (was previously ambiguous between omitted and explicit-zero, both silently read from position 0). 2026-08-19: prior byte-level framing checks never ran the real aws-sdk-go-v2 client's own event-stream reader end to end -- new TestSubscribeToShard_RoundTrip (subscribe_roundtrip_test.go) drives client.SubscribeToShard + out.GetStream().Events() for real and confirms the SDK decodes a SubscribeToShardEvent with the record; SubscribeToShardEvent field names (ContinuationSequenceNumber/MillisBehindLatest/Records, deserializers.go:5549-5605) re-confirmed against the per-field switch. ChildShards (optional member of the same event, deserializers.go:5570-5573) is not populated on SubscribeToShardEvent -- see gaps. 2026-09-11 (gopherstack-s0ju item 4): fixed a real cadence bug -- the emulator closed an idle stream after 3 empty polls (~600ms, subscribeToShardMaxIdlePolls, now removed), directly contradicting 'The connection remains open for up to 5 minutes' (docs.aws.amazon.com/streams/latest/dev/building-enhanced-consumers-api.html); a real client idle-polling for more than 600ms would see the stream close and have to resubscribe, far more often than the documented 5-minute cadence. Now the stream stays open for the full (Handler-configurable, WithSubscribeToShardTiming) deadline, sending a heartbeat SubscribeToShardEvent (empty Records, real ContinuationSequenceNumber, MillisBehindLatest=0) once subscribeToShardHeartbeatInterval has elapsed since the last frame instead of closing -- API_SubscribeToShardEvent.html documents ContinuationSequenceNumber as required even with no data ('captures your shard progress even when no data is written to the shard'), which only makes sense if heartbeats are sent; SubscribeToShard's own backend method previously left ContinuationSequenceNumber empty whenever it returned zero new records, which is also now fixed (subscribeToShardContinuationSeq, consumers.go), reusing the last delivered record's sequence number, or the shard's own last record if the subscriber never advanced past a real delivery, or '' only for a shard with literally zero records ever (disclosed approximation, see gaps). TRIM_HORIZON/AT_TIMESTAMP StartingPosition now honor the same retentionCutoff GetShardIterator does (see that op's note above) instead of assuming position 0 is always untrimmed. Neither building-enhanced-consumers-api.html nor API_SubscribeToShardEvent.html states an exact heartbeat interval, so defaultSubscribeToShardHeartbeatInterval (5s) is a disclosed inference, not a verified AWS constant -- see gaps. Tests: TestSubscribeToShard_IdleCloseIsGraceful (rewritten to assert deadline-close-with-heartbeats instead of the old idle-close, via WithSubscribeToShardTiming), TestSubscribeToShard_HonoursRetentionWindow (retention_iterator_test.go), plus the existing 5-min-window default is exercised via short per-test overrides everywhere newTestHandler/subscribe_idle_close_test.go build a Handler -- the previous idle-close self-terminated fast enough that no test needed this before. 2026-09-18 (gopherstack-j60e, gopherstack-i8q7): openSubscribeToShardStream now sends Connection: close on this response -- i8q7's root cause (a keep-alive connection from an earlier ordinary call on the same client getting torn down by net/http's writeLoop while the event-stream reader is still mid-read on it here, surfacing as 'use of closed network connection') is a property of connection REUSE, previously worked around only in the internal test client (DisableKeepAlives, newTestKinesisClient). Marking this specific long-lived response non-reusable fixes it server-side for every caller, not just callers that remember to disable keep-alives themselves -- including test/integration/kinesis_test.go's real HTTP client, which is outside this pass's services/kinesis-only scope to edit directly. j60e itself was never reproduced locally (documented as unreproducible in-process, container/NAT-layer suspected); this closes the one deterministic, in-process root cause found for the shared symptom class rather than claiming j60e itself is fixed."}
  UpdateShardCount: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "double/half scaling window, parent/adjacent-parent lineage, old shards kept CLOSED verified. gopherstack-enpq (2026-08-22): Input had no StreamARN member (api_op_UpdateShardCount.go:77-108 (StreamARN:102)); fixed via resolveStreamNameAndRegion. 2026-09-26 (gopherstack-nbg8, transient-state pass): CreateStream/UpdateShardCount/MergeShards/SplitShard/StartStreamEncryption/StopStreamEncryption/UpdateStreamMode/DeleteStream now model real transient state (CREATING/UPDATING/DELETING via a lazy ReadyAt deadline resolved on the next read, no goroutines -- see services/dsql's resolveClusterLocked/services/dax's sweepClusterTransitionsLocked for the same pattern) instead of a stream always being ACTIVE. DescribeStream/DescribeStreamSummary/ListStreams now show the transient status; each of these ops now rejects a non-ACTIVE stream with ResourceInUseException, matching its declared SDK error set."}
  EnableEnhancedMonitoring: {wire: fixed, errors: ok, state: ok, persist: ok, note: "gopherstack-enpq (2026-08-22): Input had no StreamARN member (api_op_EnableEnhancedMonitoring.go:34-71 (StreamARN:65)); fixed via resolveStreamNameAndRegion."}
  DisableEnhancedMonitoring: {wire: fixed, errors: ok, state: ok, persist: ok, note: "gopherstack-enpq (2026-08-22): same missing-StreamARN bug as EnableEnhancedMonitoring (api_op_DisableEnhancedMonitoring.go:34-71 (StreamARN:65)), fixed the same way (shared jsonEnhancedMonitoringReq)."}
  DescribeLimits: {wire: fixed, errors: ok, state: ok, persist: n/a, note: "gopherstack-nbg8: OnDemandStreamCount/OnDemandStreamCountLimit are both required output members (api_op_DescribeLimits.go:34-51, alongside ShardLimit/OpenShardCount) that were silently dropped -- a real client decoded zero values for both regardless of backend state. Wired to new CountOnDemandStreams (region-scoped, mirrors CountOpenShards) and OnDemandStreamCountLimit (the account-level ON_DEMAND cap CreateStream already enforced -- previously only reachable, incorrectly, through UpdateAccountSettings' fabricated shape below)."}
  DescribeAccountSettings: {wire: fixed, errors: ok, state: ok, persist: ok, note: "gopherstack-nbg8: the prior wire: ok claim was false. The real Output has exactly one member, MinimumThroughputBillingCommitment (api_op_DescribeAccountSettings.go:34-45); ShardLimit/OnDemandStreamCount/OnDemandStreamCountLimit were never real members of this op -- they belong to DescribeLimits (see above), suggesting the original audit confused the two sibling ops. Rebuilt around the real MinimumThroughputBillingCommitmentOutput shape (Status/StartedAt/EndedAt/EarliestAllowedEndAt, all epoch-seconds timestamps via pkgs/awstime.Epoch). This backend has no billing engine: no billing behaviour follows from an ENABLED commitment, and EarliestAllowedEndAt is never populated (it needs a commitment-window model this backend doesn't have -- see gaps). Status/StartedAt/EndedAt now persist across snapshot/restore."}
  UpdateAccountSettings: {wire: fixed, errors: ok, state: ok, persist: ok, note: "gopherstack-nbg8: the prior wire: ok claim was false. The real Input has exactly one, required, member, MinimumThroughputBillingCommitment (api_op_UpdateAccountSettings.go:42-51); ShardLimit/OnDemandStreamCount/OnDemandStreamCountLimit were fabricated with no basis in the real shape, so every real client's request was silently ignored. Now decodes and validates the real Status enum (ENABLED/DISABLED -> InvalidArgumentException otherwise), stores it as account-level state, and returns the real Output shape. The on-demand-stream cap this field used to (mis)configure is real internal state (CreateStream's checkOnDemandLimit via b.onDemandStreamCountLimit) -- real AWS manages it as a Service Quota, not via this op, so it moved to a Go-level-only SetOnDemandStreamCountLimit config knob (no wire equivalent, mirroring WithKMSValidator's cross-service config pattern) rather than being deleted."}
  UpdateMaxRecordSize: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "gopherstack-nbg8: the prior wire: ok claim was false. Decoded a JSON key MaxRecordSizeBytes; the real (and only) required field is MaxRecordSizeInKiB (api_op_UpdateMaxRecordSize.go:30-47), and the unit is KiB, not bytes -- a real request left the value at zero, which the existing bounds check then always rejected with InvalidArgumentException (every real call 400'd). Also found while reading the whole operation, not just the flagged field: the real Input has no StreamName member at all -- only StreamARN, plus StreamId (reserved for future use, not modeled) -- but gopherstack was additionally decoding and consuming a fabricated StreamName field. Now resolves the stream from StreamARN only and converts the requested KiB value to bytes via bytesPerKiB before applying it to Stream.MaxRecordSizeBytes. 2026-09-26 (gopherstack-nbg8): now that CreateStream/UpdateShardCount/MergeShards/SplitShard/StartStreamEncryption/StopStreamEncryption/UpdateStreamMode/DeleteStream model real CREATING/UPDATING/DELETING transient state, this op's declared ResourceInUseException is reachable (rejects a non-ACTIVE stream); the op itself still applies synchronously (no separate UPDATING transition of its own)."}
  UpdateStreamWarmThroughput: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "gopherstack-nbg8: the prior wire: ok claim was false, and 'intentional no-op' was not: the op decoded fabricated WriteCapacityUnits/ReadCapacityUnits fields with no basis in the real shape, so every real client's request silently no-op'd. The real required field is WarmThroughputMiBps (api_op_UpdateStreamWarmThroughput.go:63-70). Also unmodeled: the real Output (StreamARN/StreamName/WarmThroughput{CurrentMiBps,TargetMiBps}, api_op_UpdateStreamWarmThroughput.go:76-88) -- the handler returned an empty struct{}. Now decodes/validates WarmThroughputMiBps (bounds-checked against AWS's documented 10 GiBps default cap, maxWarmThroughputMiBps), stores it on Stream.WarmThroughputMiBps, and returns the real Output shape. Applied synchronously since this backend has no UPDATING transient-state model (unlike real AWS, which returns the stream to ACTIVE asynchronously) -- Current/Target always match on read; see gaps. 2026-09-26 (gopherstack-nbg8): now that CreateStream/UpdateShardCount/MergeShards/SplitShard/StartStreamEncryption/StopStreamEncryption/UpdateStreamMode/DeleteStream model real CREATING/UPDATING/DELETING transient state, this op's declared ResourceInUseException is reachable (rejects a non-ACTIVE stream); the op itself still applies synchronously (no separate UPDATING transition of its own)."}
  MergeShards: {wire: ok, errors: ok, state: fixed, persist: ok, note: "adjacency check (either shard may be passed first), closed-parent lineage verified 2026-09-26 (gopherstack-nbg8, transient-state pass): CreateStream/UpdateShardCount/MergeShards/SplitShard/StartStreamEncryption/StopStreamEncryption/UpdateStreamMode/DeleteStream now model real transient state (CREATING/UPDATING/DELETING via a lazy ReadyAt deadline resolved on the next read, no goroutines -- see services/dsql's resolveClusterLocked/services/dax's sweepClusterTransitionsLocked for the same pattern) instead of a stream always being ACTIVE. DescribeStream/DescribeStreamSummary/ListStreams now show the transient status; each of these ops now rejects a non-ACTIVE stream with ResourceInUseException, matching its declared SDK error set."}
  SplitShard: {wire: ok, errors: ok, state: fixed, persist: ok, note: "NewStartingHashKey must be strictly inside parent range, verified 2026-09-26 (gopherstack-nbg8, transient-state pass): CreateStream/UpdateShardCount/MergeShards/SplitShard/StartStreamEncryption/StopStreamEncryption/UpdateStreamMode/DeleteStream now model real transient state (CREATING/UPDATING/DELETING via a lazy ReadyAt deadline resolved on the next read, no goroutines -- see services/dsql's resolveClusterLocked/services/dax's sweepClusterTransitionsLocked for the same pattern) instead of a stream always being ACTIVE. DescribeStream/DescribeStreamSummary/ListStreams now show the transient status; each of these ops now rejects a non-ACTIVE stream with ResourceInUseException, matching its declared SDK error set."}
  StartStreamEncryption: {wire: ok, errors: ok, state: fixed, persist: ok, note: "fixed: KeyId is now required and format-validated (UUID/key ARN/alias ARN/alias name, matching the four shapes the SDK doc comment enumerates) -- InvalidArgumentException if malformed; optional KMSKeyValidator (WithKMSValidator, wired to the real kms backend by internal/app/cli.go's wireKinesisKMS) additionally verifies the key exists and is usable, returning KMSNotFoundException/KMSDisabledException/KMSInvalidStateException -- all three are real types.KMSNotFoundException-class exceptions confirmed present in the SDK's StartStreamEncryption error set (deserializers.go), contradicting the previous audit's claim that no KMS-specific exception exists for this op. With no validator wired, only the format check applies (a well-formed but nonexistent KeyId is accepted, same permissive behavior as before). 2026-09-26 (gopherstack-nbg8, transient-state pass): CreateStream/UpdateShardCount/MergeShards/SplitShard/StartStreamEncryption/StopStreamEncryption/UpdateStreamMode/DeleteStream now model real transient state (CREATING/UPDATING/DELETING via a lazy ReadyAt deadline resolved on the next read, no goroutines -- see services/dsql's resolveClusterLocked/services/dax's sweepClusterTransitionsLocked for the same pattern) instead of a stream always being ACTIVE. DescribeStream/DescribeStreamSummary/ListStreams now show the transient status; each of these ops now rejects a non-ACTIVE stream with ResourceInUseException, matching its declared SDK error set."}
  StopStreamEncryption: {wire: ok, errors: ok, state: fixed, persist: ok, note: "fixed: KeyId is now required and format-validated like StartStreamEncryption (matches the SDK's required-field validator); never calls the KMS validator since disabling encryption must succeed even if the key was later disabled/deleted 2026-09-26 (gopherstack-nbg8, transient-state pass): CreateStream/UpdateShardCount/MergeShards/SplitShard/StartStreamEncryption/StopStreamEncryption/UpdateStreamMode/DeleteStream now model real transient state (CREATING/UPDATING/DELETING via a lazy ReadyAt deadline resolved on the next read, no goroutines -- see services/dsql's resolveClusterLocked/services/dax's sweepClusterTransitionsLocked for the same pattern) instead of a stream always being ACTIVE. DescribeStream/DescribeStreamSummary/ListStreams now show the transient status; each of these ops now rejects a non-ACTIVE stream with ResourceInUseException, matching its declared SDK error set."}
  DeleteResourcePolicy: {wire: ok, errors: ok, state: ok, persist: n/a, note: "resource policies not yet in backendSnapshot; see gaps"}
  GetResourcePolicy: {wire: ok, errors: ok, state: ok, persist: n/a}
  PutResourcePolicy: {wire: ok, errors: ok, state: ok, persist: n/a}
  ListTagsForResource: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: now reads backend stream.Tags via Backend.ListTagsForResource instead of a handler-local map that was previously the ONLY store for tags applied via CreateStream/AddTagsToStream/RemoveTagsFromStream"}
  AddTagsToStream: {wire: fixed, errors: ok, state: ok, persist: ok, note: "fixed: now writes through Backend.TagResource (stream.Tags) instead of a handler-local map dropped on Snapshot. gopherstack-enpq (2026-08-22): Input also had no StreamARN member (api_op_AddTagsToStream.go:39-54 (StreamARN:48)); fixed via resolveStreamNameAndRegion."}
  RemoveTagsFromStream: {wire: fixed, errors: ok, state: ok, persist: ok, note: "fixed: now writes through Backend.UntagResource. gopherstack-enpq (2026-08-22): same missing-StreamARN bug (api_op_RemoveTagsFromStream.go:38-52 (StreamARN:46)), fixed the same way."}
  ListTagsForStream: {wire: fixed, errors: ok, state: ok, persist: ok, note: "fixed: now reads Backend.ListTagsForResource. gopherstack-enpq (2026-08-22): same missing-StreamARN bug (api_op_ListTagsForStream.go:35-53 (StreamARN:47)), fixed the same way."}
  TagResource: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: now enforces the 50-tag cap consistently with AddTagsToStream (previously uncapped)"}
  UntagResource: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateStreamMode: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "2026-09-11 (gopherstack-s0ju item 2): CORRECTED this pass -- the prior 'fixed: PROVISIONED -> ON_DEMAND now auto-reshards up to defaultOnDemandShardCount (4)...when the stream is currently below that floor' behavior was itself wrong, contradicting the real doc it cited: 'When you switch from provisioned to on-demand capacity mode, your data stream initially retains whatever shard count it had before the transition, and from this point on, Kinesis Data Streams monitors your data traffic and scales the shard count' (docs.aws.amazon.com/streams/latest/dev/how-do-i-size-a-stream.html#switchingmodes). A 1-shard PROVISIONED stream switching to ON_DEMAND was being resharded up to 4 shards immediately, which real AWS never does -- it keeps 1. Removed the flooring reshard entirely; the transition now only flips StreamMode, matching the doc exactly for both directions (ON_DEMAND -> PROVISIONED already correctly kept the shard count, unchanged). CreateStream's own separate ON_DEMAND default (4 shards for a brand-new stream, 'A data stream in the on-demand mode accommodates up to double the peak write throughput observed in the previous 30 days,' same page's #ondemandmode section) is untouched by this fix -- that is a different, still-correct code path. Reactive scaling is now real, not absent: maybeAutoScaleOnDemand (new ondemand_scaling.go) tracks each ON_DEMAND stream's write-rate over a 60s sliding window (transient, in-memory only, InMemoryBackend.throughputTrackers -- never wired into backendSnapshot, so it does not appear in snapshot_inventory.json) and doubles the open shard count (capped at maxShardsPerStream, via the same reshardTo helper UpdateShardCount uses) once the aggregate rate exceeds the documented per-shard trigger: 'Kinesis Data Streams monitors traffic for each shard. When the incoming traffic exceeds 500 KB/s per shard, it splits the shard within 15 minutes' (same page, 'Handle read and write throughput exceptions'). Disclosed approximations, all in ondemand_scaling.go's own doc comments: (1) a 60-second window stands in for AWS's real 30-day peak-throughput history, which this emulator has no model for; (2) the whole stream's open shard count is doubled rather than splitting only the specific overloaded shard, since write-rate is tracked per-stream, not per-shard; (3) '500 KB' is read as 500 KiB (binary), matching this file's existing UpdateMaxRecordSize KiB convention, since AWS's own docs are not consistent about decimal vs. binary KB/MB. WarmThroughputMiBps handling (2026-08-23, request-side accept-and-drop sweep fix) is unchanged by this pass. Tests: TestUpdateStreamMode_OnDemandTransitionKeepsShardCount (replaces the old, now-incorrect TestUpdateStreamMode_OnDemandTransitionReshardsUpToFloor), TestUpdateStreamMode_ProvisionedToOnDemand_RealClientKeepsShardCount (real aws-sdk-go-v2 client round trip), TestUpdateStreamMode_OnDemandAutoScalesOnSustainedWrite, TestUpdateStreamMode_OnDemandAutoScaleIgnoresProvisioned (stream_modes_test.go). 2026-09-26 (gopherstack-nbg8, transient-state pass): CreateStream/UpdateShardCount/MergeShards/SplitShard/StartStreamEncryption/StopStreamEncryption/UpdateStreamMode/DeleteStream now model real transient state (CREATING/UPDATING/DELETING via a lazy ReadyAt deadline resolved on the next read, no goroutines -- see services/dsql's resolveClusterLocked/services/dax's sweepClusterTransitionsLocked for the same pattern) instead of a stream always being ACTIVE. DescribeStream/DescribeStreamSummary/ListStreams now show the transient status; each of these ops now rejects a non-ACTIVE stream with ResourceInUseException, matching its declared SDK error set."}
  CreateQueue: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "2026-12-13: api_op_CreateQueue.go + request/response snapshots. ON_DEMAND ACTIVE stream only, exactly one StreamConfiguration, CREATING->ACTIVE lazily via streamTransitionDelay, duplicate name ResourceInUseException; counts toward the 20-consumer limit."}
  UpdateQueue: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "2026-12-13: visibility timeout and dead-letter config; ACTIVE->UPDATING->ACTIVE lazily; switching to NONE clears dead-letter flags."}
  DeleteQueue: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "2026-12-13: ACTIVE/UPDATING -> DELETING then removed; in-flight records dropped; empty body."}
  DescribeQueue: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "2026-12-13: starting position timestamp resolved against stream retention (assumption: SDK silent on the exact value)."}
  ListQueues: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "2026-12-13: pkgs/page tokens, StreamFilter by ARN (and creation timestamp when given), MaxResults default 100."}
  ReceiveQueueRecords: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "2026-12-13: per-shard cursors take records in; visibility timeout, ReceiveCount, ReceiptHandle rotates on each receive. WaitTimeSeconds default 9 capped at 20 (assumption)."}
  AcknowledgeQueueRecords: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "2026-12-13: per-entry Successful/Failed; unknown or stale handle ResourceNotFoundException, dead-letter handle InvalidArgumentException."}
  UpdateQueueRecordsVisibility: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "2026-12-13: only in-flight records; per-entry failures."}
  ReceiveDeadLetterQueueRecords: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "2026-12-13: BUILT_IN dead-letter records after MaxReceiveCount receives; stays inside the queue."}
  AcknowledgeDeadLetterQueueRecords: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "2026-12-13: same batch semantics as AcknowledgeQueueRecords for dead-letter handles."}
  UpdateDeadLetterQueueRecordsVisibility: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "2026-12-13: same semantics as UpdateQueueRecordsVisibility for dead-letter handles."}
  RestoreDeadLetterQueueRecords: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "2026-12-13: resets ReceiveCount and returns the record to the normal receive path."}
  UpdateStreamRecordDistributionStrategy: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "2026-12-13: ON_DEMAND ACTIVE streams only; AUTO spreads writes to the least-loaded open shard, USER_PARTITION_KEY hashes. Also accepted in CreateStream and reported by DescribeStreamSummary; reset when switching to PROVISIONED (assumption)."}
families:
  hash_key_routing: {status: ok, note: "MD5-based partition-key routing and explicit-hash-key routing verified against big.Int range math; shardForHashKey fallback-to-first-open-shard behavior documented"}
  sequence_numbers: {status: ok, note: "per-shard monotonic NextSeq counter, 49-prefixed AWS-shaped sequence string, persisted via Shard.NextSeq"}
  reshard_lineage: {status: ok, note: "SplitShard/MergeShards/UpdateShardCount/UpdateStreamMode all set ParentShardID/AdjacentParentShardID correctly; closed shards retained forever for DescribeStream/ListShards lineage (see leaks note); Shard gained StartedAt/ClosedAt (set by every shard-creation/closeShard call site) so ListShards' timestamp-bounded ShardFilter types can do real time-bounded filtering instead of approximating"}
  error_codes: {status: ok, note: "ResourceNotFoundException/ResourceInUseException/InvalidArgumentException/ProvisionedThroughputExceededException/ExpiredIteratorException/LimitExceededException/UnknownOperationException all verified exact string + 400 status. fixed: KMSNotFoundException/KMSDisabledException/KMSInvalidStateException are now modeled and reachable via StartStreamEncryption's optional KMSKeyValidator (see StartStreamEncryption note) -- the previous audit's claim that Kinesis has no KMS-specific exceptions was wrong; deserializers.go's awsAwsjson11_deserializeOpErrorStartStreamEncryption lists KMSAccessDeniedException/KMSDisabledException/KMSInvalidStateException/KMSNotFoundException/KMSOptInRequired/KMSThrottlingException/AccessDeniedException as real modeled errors for this op. KMSAccessDeniedException specifically remains unreachable -- see gaps."}
  CreateChannel: {wire: new, errors: ok, state: fixed, persist: ok, note: "2026-09-11 (channels sweep, gopherstack channels): implemented per api_op_CreateChannel.go. Requires exactly one of S3DestinationConfiguration/S3TablesDestinationConfiguration (InvalidArgumentException otherwise, per the doc comment's exact wording); rejects PROVISIONED-mode source streams with InvalidArgumentException per 'This operation is only supported for data streams with the on-demand capacity mode' -- the doc comment names no specific exception for this case, so InvalidArgumentException was chosen as the closest declared CreateChannel exception (deserializers.go's awsAwsjson11_deserializeOpErrorCreateChannel lists AccessDeniedException/InvalidArgumentException/KMS*/LimitExceededException/ResourceInUseException/ResourceNotFoundException/ValidationException); ChannelName collision -> ResourceInUseException (doc: 'unique within your Amazon Web Services account and Amazon Web Services Region'); unknown source stream ARN -> ResourceNotFoundException. 'state: fixed' documents this backend's disclosed simplification: real AWS is asynchronous (CREATING then ACTIVE); this backend applies it synchronously and returns ACTIVE immediately, the same precedent already set by UpdateStreamWarmThroughput/UpdateStreamMode in this file. UPDATE 2026-09-11 (gopherstack-s781r): records put to the source stream ARE now delivered to an S3DestinationConfiguration destination (buffered, then flushed to the real S3 backend) -- see the new 'Channel record delivery' dated note below. S3TablesDestinationConfiguration (Iceberg on S3 Tables) delivery remains unmodeled -- see gaps."}
  DeleteChannel: {wire: new, errors: ok, state: ok, persist: ok, note: "2026-09-11: implemented per api_op_DeleteChannel.go. Unlike CreateChannel/UpdateChannel, DeleteChannel's own doc comment describes no asynchronous CREATING/UPDATING-style transition, so there is no documented DELETING state to model; the channel is removed synchronously. Unknown ChannelARN -> ResourceNotFoundException. UPDATE 2026-09-11 (gopherstack-s781r): now flushes any buffered records to S3 (best-effort) before removing the channel row, so accepted-but-unflushed records are not silently dropped by deletion."}
  DescribeChannel: {wire: new, errors: ok, state: ok, persist: ok, note: "2026-09-11: implemented per api_op_DescribeChannel.go. Keyed by ChannelARN only (the op takes no other identifier). Unknown ChannelARN -> ResourceNotFoundException."}
  ListChannels: {wire: new, errors: ok, state: ok, persist: ok, note: "2026-09-11: implemented per api_op_ListChannels.go. MaxResults defaults to and caps at 100 ('If you specify a value greater than 100, at most 100 results are returned'); NextToken is an exclusive-start ChannelName cursor, mirroring ListStreamConsumers' existing pagination shape in this file. StreamFilter.StreamARN filters by association; StreamFilter.StreamCreationTimestamp is accepted but not applied as a filter -- see gaps."}
  UpdateChannel: {wire: new, errors: ok, state: fixed, persist: ok, note: "2026-09-11: implemented per api_op_UpdateChannel.go. Only LoggingConfiguration and the existing destination's DataFreshnessInSeconds can change ('You cannot change the destination, source stream, record format, schema, encryption configuration, or service execution role of an existing channel'); supplying the destination type the channel does NOT already have, or both destination update blocks at once, is InvalidArgumentException. 'state: fixed' documents the same disclosed synchronous-apply simplification as CreateChannel (real AWS: UPDATING then ACTIVE). Unknown ChannelARN -> ResourceNotFoundException."}
gaps: []
items_still_open: []
structural_gaps:
  - "Read/WriteProvisionedThroughputExceeded counts outside the FIS throughput fault, and SubscribeToShard.* metrics: no per-shard throughput model."
  - "Channel S3Tables (Iceberg) delivery is unmodeled (no services/s3tables data-file write path): such a channel accepts PutRecord but never buffers or flushes. Plain S3 delivery is real. (gopherstack-s781r)"
  - "Channel control-plane 5 TPS throttle (LimitExceededException) and S3Tables PartitionSpec verification: no rate limiting and no Iceberg partitioning backend."
  - "KMSAccessDeniedException (Start/StopStreamEncryption) is wire-mapped but has no trigger: no KMS key-grant model. UpdateMaxRecordSize applies synchronously (SDK docs state no UPDATING transition for it). (gopherstack-ud2, gopherstack-nbg8)"
  - "StreamId is 'Not Implemented. Reserved for future use.' in the SDK."
deferred: []
leaks: {status: clean, note: "stream.mu (lockmetrics) and stream.Tags always Close()'d on DeleteStream/Purge; SubscribeToShard polling goroutine bounded by a real 5-minute deadline (subscribeToShardMaxIdlePolls removed 2026-09-11, gopherstack-s0ju item 4 -- the stream now heartbeats instead of self-closing on idle, but the same deadline-bounded, ctx.Done()-exiting goroutine lifecycle applies), exits on ctx.Done(); FIS throughput-fault goroutines bound to experiment ctx or scheduled cleanup, lazily evict on read; janitor retention sweep is a single ticker goroutine stopped via context cancellation, no per-stream goroutines; this pass's reshardTo/closeShard/KMSKeyValidator additions introduce no goroutines, tickers, or new lock-acquisition orderings -- KMS validation is a synchronous in-process call into the kms package's own locked backend while kinesis holds stream.mu, safe because kms never calls back into kinesis. 2026-09-11 (gopherstack-s0ju items 2-4): the new InMemoryBackend.throughputMu (ondemand_scaling.go) is acquired only from putRecordLocked while the caller already holds that stream's mu (stream.mu -> throughputMu, a new but consistent ordering never reversed elsewhere) and is released before reshardTo/maybeAutoScaleOnDemand mutate shard state, so it never overlaps b.mu; introduces no goroutines or tickers."}
---

## Notes

**2026-10-09 realism pass:** PutRecords no longer silently truncates a request above 500 records (rejected); GetRecords Limit above 10000 is `InvalidArgumentException` as documented; Enable/DisableEnhancedMonitoring validate metric names, expand `ALL` to the seven metrics and carry field-specific ValidationException text; CreateStream name errors name the `streamName` member.

**2026-10-07:** CreateChannel now enforces the documented S3 OutputKeyTemplate rules (data-delivery-s3-key-template): no leading slash, `..`, `.` segment or `//`; closed placeholders with supported names only; literal characters limited to alphanumerics and `! - _ . * ( ) / = '`; at most one trailing `!{extension}` / `!{extension:.lowercase}`, required when compression is GZIP or ZSTD; expanded length at most 986 (checked as a lower bound). TestCreateChannel_OutputKeyTemplate.

### 2026-10-01: UpdateStreamWarmThroughput UPDATING window

UpdateStreamWarmThroughput now sets UPDATING for streamTransitionDelay (SDK api_op_UpdateStreamWarmThroughput.go:24-27); Current stays at the old value until ACTIVE. Proof: TestUpdateStreamWarmThroughput_UpdatingWindow. New persisted field Stream.PrevWarmThroughputMiBps.

### 2026-09-24 (gopherstack-j60e re-verification: no new server-side root cause, one test fixed)

No SubscribeToShard server code changed this pass. Re-verified the
2026-09-18 Connection: close fix (this file's SubscribeToShard row) against
the pinned SDK's actual reader (kinesis@v1.53.0 eventstream.go:80-104,
subscribeToShardEventStreamReader.readEventStream): it treats io.EOF as a
clean end (no error), any other read error as a real one -- UNLESS the
consumer already called stream.Close() first, which closes r.done and makes
every later read error take the swallowed-error branch instead. A live
container-based repro attempt (go test -race -count=15 -timeout 9m -run
TestIntegration_Kinesis_EnhancedFanOut) never completed even one iteration:
its goroutine dump showed the SDK reader blocked exactly in
eventstream.Decoder.Decode -> persistConn.Read, waiting out the real 5-minute
SubscribeToShard deadline (the integration harness runs real server timing,
no WithSubscribeToShardTiming override) -- confirms the server side is
behaving, not hanging.

New data point for gopherstack-j60e (recorded in bd, not repeated here):
reproduced the same "use of closed network connection" symptom locally and
in-process, with no artificial load, via `go test -race -count=100 -run
'TestSubscribeToShard' ./services/kinesis/...` (1 failure/100, at
TestSubscribeToShard_IdleCloseIsGraceful's stream.Err() check) -- ordinary
parallel-subtest contention under -race was enough. Confirms the prior
finding (a rare Go net/http client-side race, not a server defect) rather
than superseding it.

Fixed test/integration/kinesis_test.go's TestIntegration_Kinesis_EnhancedFanOut:
it drained stream.Events() until the channel closed on its own, which only
happens at that real 5-minute deadline, instead of calling stream.Close()
once it had the record it asserts on -- exactly what SubscribeToShardEventStream.Close's
own doc comment calls for ("Close must be called when done using the stream
API. Not calling Close may result in resource leaks."). Not a
retry/sleep/tolerance change. Verified: 20x -v and 200x plain against the
real container all green, and a full -shuffle=on 20x run of every Kinesis
integration test together also green -- total runtime for 200 EnhancedFanOut
runs dropped from >9 minutes (didn't finish one) to ~26s.

Recommendation: gopherstack-j60e should stay OPEN. The one deterministic
root cause found for its symptom class was fixed server-side on 2026-09-18
(Connection: close); what's left is a documented, rare net/http client-side
race with no server-side fix possible. Not closing it myself per the issue's
own standing instruction.

### 2026-09-19 (zeroguard int/float-widening sweep)

Fixed UpdateStreamMode.WarmThroughputMiBps (optional *int32; now *int,
applies any non-nil value incl. 0). UpdateShardCount/UpdateMaxRecordSize/
UpdateStreamWarmThroughput: false positives, required + already reject 0.

### 2026-09-18 (ledger burn-down, gopherstack parity sweep)

Adjudicated every items_still_open/deferred entry: removed 10 (RESOLVED/
CORRECTED history, or already fixed at HEAD -- StreamDescriptionSummary's
MaxRecordSizeInKiB/WarmThroughput and per-record EncryptionType were already
wired). Fixed 2 for real: UpdateShardCountOutput.StreamARN (now populated)
and ListStreamsOutput.StreamSummaries (ListStreams reshaped to paginate over
`[]*Stream`). Server-side fix for i8q7's root cause: Connection: close on
SubscribeToShard's response. Kept 5 structural items, condensed. Ledger:
12+1 -> 5+0. staleclaims flagged 7 rows; 1 real (folded in above), 6 heuristic
false positives (dated history / substring collisions).

### 2026-09-18 (zeroguard omitted-vs-zero sweep): all 13 rows false positive

`cmd/zeroguard` flagged 13 rows across 8 Put/Update ops, all identifiers used
only for lookup (StreamName/StreamARN/ChannelARN/ResourceARN) or per-request
values with no "preserve stored state" semantics (PutRecord.PartitionKey/
ExplicitHashKey, PutResourcePolicy.Policy — full-replace, required). No code
changes; zeroguard count unchanged at 13.

### 2026-09-18 (reqfielddiff tier-1): PutRecord.SequenceNumberForOrdering -- false positive

Unread, but shards.go:77 nextSequenceNumber() already assigns a strictly increasing
per-shard counter unconditionally under the coarse lock, meeting/exceeding the field's
documented guarantee ("coarsely ordered" is the fallback without it) -- nothing to gate.

### 2026-09-11: implemented the Kinesis Data Streams "channels" API (CreateChannel/DeleteChannel/DescribeChannel/ListChannels/UpdateChannel)

The pinned SDK bump to kinesis@v1.53.0 added five new operations for the
"channels" feature (delivering records from a stream to a general-purpose S3
bucket or to Apache Iceberg / Amazon S3 Tables streaming tables), previously
listed in sdk_completeness_test.go's notImplemented slice. All five are now
routed and backed by a real store.Table[Channel] (channels.go/models.go/
handler_channels.go); see each op's own ops: entry above for its specific
wire/error notes and the gaps: entries below for what is honestly NOT
modeled.

Authority used: the pinned SDK's api_op_CreateChannel.go / DeleteChannel /
DescribeChannel / ListChannels / UpdateChannel doc comments and Input/Output
structs, types/types.go (ChannelDescription, ChannelSummary,
S3DestinationConfiguration/Description/UpdateInput,
S3TablesDestinationConfiguration/Description/UpdateInput,
S3StorageConfiguration, DeadLetterQueueS3Configuration, RecordConfiguration,
PartitionSpec/PartitionField, StreamFilter), types/enums.go (ChannelStatus,
ChannelDestinationType, ChannelEncryptionType, RecordFormatType,
S3CompressionType/S3StorageClass/S3TablesCompressionType), types/errors.go
(confirmed no new exception TYPES were added for channels -- they reuse the
existing ResourceNotFoundException/ResourceInUseException/
InvalidArgumentException/LimitExceededException/ValidationException/
AccessDeniedException/KMS* family), and validators.go/deserializers.go for
exact required-field sets and the declared exception list per op (see each
ops: entry). WebFetch against
docs.aws.amazon.com/streams/latest/dev/introduction-to-kinesis-data-streams-channels.html
and the dev-guide index returned no usable page content this pass (tool
limitation, not a 404 confirmed by other means), and a WebSearch/WebFetch of
the IAM access-control guide (controlling-access.html) turned up no
channel-specific ARN format or additional detail either -- every claim in
this note and the ops:/gaps: entries above is therefore sourced from the SDK
doc comments and generated validator/deserializer code only, never the
developer guide.

Semantics modeled honestly, per instruction:

- Exactly one of S3DestinationConfiguration/S3TablesDestinationConfiguration
  is required on CreateChannel (InvalidArgumentException otherwise) --
  verbatim from the CreateChannelInput doc comment.
- Only on-demand streams: CreateChannel checks the referenced stream's
  StreamMode and rejects PROVISIONED with InvalidArgumentException. The doc
  comment states the restriction ("This operation is only supported for data
  streams with the on-demand capacity mode") but names no specific exception
  for it; InvalidArgumentException was chosen as CreateChannel's closest
  declared, semantically-appropriate exception -- documented as an inference,
  not a verified fact.
- Async CREATING->ACTIVE (Create) / UPDATING->ACTIVE (Update) lifecycle is
  applied synchronously, i.e. a channel is ACTIVE immediately on
  CreateChannel/UpdateChannel's own return. This is the same disclosed
  simplification this file already documents for UpdateStreamWarmThroughput
  and UpdateStreamMode (no transient-state model anywhere in this backend).
- DeleteChannel removes the channel synchronously -- its own doc comment,
  unlike Create/Update's, describes no asynchronous transition at all, so
  there is no DELETING state to honestly model here (this differs from the
  general instruction's "DELETING then gone" framing, which describes real
  AWS's Create/Update async pattern, not what DeleteChannel's own doc
  comment actually says).
- ResourceNotFoundException for an unknown ChannelARN (Describe/Update/
  Delete) or an unknown source StreamARN (Create); ResourceInUseException
  for a duplicate ChannelName within account+region (the doc comment's own
  uniqueness statement).
- The documented 5 TPS LimitExceededException is NOT modeled -- see gaps.
  Not fabricated.

Delivery: after checking whether an S3Writer-style seam (services/awsconfig's
S3Writer, wired in internal/app/cli.go) could honestly deliver put records to a channel's
S3 destination, the answer was no: S3StorageConfiguration.OutputKeyTemplate's
own doc comment only says "If not specified, a default template is used"
with no template given anywhere reachable (SDK doc comments or the
unfetchable dev-guide page). Inventing an object-key layout not backed by
verified AWS behavior would itself be exactly the kind of fabricated stub
this repo's no-stub rule exists to prevent, so no S3Writer seam was added and
internal/app/cli.go was NOT touched. Channels exist and are fully manageable
(create/describe/list/update/delete, plus tagging); records put to their
source stream are simply never delivered. See gaps.

Persistence: added a new "channels" store.Table[Channel], registered
additively on the existing b.registry alongside "streams"
(store.Registry.RestoreAll resets any table absent from an older snapshot to
empty), so kinesisSnapshotVersion stayed at 1 -- confirmed via
`go test ./pkgs/persistence/... -run TestSnapshotVersionGuard -update`,
whose diff is 45 pure-addition lines all under the existing "kinesis" golden
entry, version unchanged.

Tags: CreateChannelInput.Tags is stored and reachable through the existing
generic ARN-routed ListTagsForResource/TagResource/UntagResource ops (new
isChannelARN/listChannelTags/tagChannel/untagChannel in tags.go), mirroring
the consumer-ARN routing precedent already established for
RegisterStreamConsumer.Tags (see that op's own ops: entry/PARITY note above)
-- chosen specifically because this exact service's history includes two
prior real "accept a Tags field, never expose a way to read it back" bugs
(RegisterStreamConsumer.Tags, gopherstack-enpq), so the same class was closed
proactively here rather than left as a new instance of it.

Tests: services/kinesis/channels_test.go drives the full lifecycle
(Create->Describe->List->Update->Delete) for both destination variants
through the real aws-sdk-go-v2 kinesis client over httptest
(newTestKinesisClient, existing helper), plus the exactly-one-destination
rule, provisioned-stream rejection, unknown-stream rejection, duplicate
ChannelName, not-found across Describe/Update/Delete, ListChannels
MaxResults/NextToken pagination, and the tag round trip described above.

### 2026-09-11: channel record delivery to general purpose S3 (gopherstack-s781r)

The dated note above (same day, earlier pass) left channel record delivery
unimplemented because the object-key layout could not be verified: WebFetch
against the streams dev-guide returned no usable content that pass. Re-run
this pass, WebFetch against
docs.aws.amazon.com/streams/latest/dev/data-delivery-s3-key-template.html
and docs.aws.amazon.com/streams/latest/dev/data-delivery-s3-about.html
returned full page content, so delivery to S3DestinationConfiguration is now
implemented for real. Also fetched: docs.aws.amazon.com/streams/latest/dev/
data-delivery.html (data flow / capabilities overview),
docs.aws.amazon.com/kinesis/latest/APIReference/API_S3DestinationConfiguration.html,
and aws.amazon.com/about-aws/whats-new/2026/08/kinesis/
data-delivery-general-purpose-s3-buckets.html and
.../data-delivery-s3-tables.html (the two "What's New" announcements). The
pinned SDK's types.go (S3DestinationConfiguration/S3StorageConfiguration,
kinesis@v1.53.0) was cross-checked and confirmed to have no separate
size-based BufferingHints field -- DataFreshnessInSeconds (300-900s, default
300) is the only documented buffering control, matching the fetched pages.

Verified facts used (see channel_delivery.go's own doc comments for the
per-function citation):

- Default OutputKeyTemplate:
  `kinesis-channel/!{channel-name}/!{channel-id}/!{yyyy}/!{MM}/!{dd}/!{HH}/!{channel-name}-!{channel-id}-!{yyyy}-!{MM}-!{dd}-!{HH}-!{mm}!{extension}`,
  and the full template-variable table (!{channel-name}, !{channel-id},
  !{stream-name}, !{yyyy}, !{yy}, !{MM}, !{dd}, !{HH}, !{mm}, !{extension},
  !{extension:.literal}) -- data-delivery-s3-key-template.html.
- !{extension} is derived from CompressionType: ".gz" for GZIP, ".zst" for
  ZSTD -- same page.
- Buffering is DataFreshnessInSeconds only (5-15 min, default 300s); no
  size-based trigger is documented for channel S3 delivery -- confirmed both
  by data-delivery-s3-about.html's "Data freshness" section and by the
  absence of any BufferingHints-shaped field on the pinned SDK's
  S3DestinationConfiguration/S3StorageConfiguration Go types.
- Compression: NONE/GZIP/ZSTD, CompressionType required --
  data-delivery-s3-about.html's "Compression options", matching
  types.S3CompressionType's three enum values exactly.
- Record formats: JSON/STRING/BYTE_ARRAY for general purpose S3;
  GSR_JSON is documented as streaming-tables-only -- same page's "Record
  formats" section.
- Validation: STRING records must be valid UTF-8, JSON records must be
  valid JSON; records failing validation go to the dead-letter queue --
  data-delivery-s3-about.html's "How delivery works" steps 3/6.
- Dead-letter queue: optional for general purpose S3; when unset, "defaults
  to the destination bucket with an error prefix" (exact prefix string not
  documented -- see gaps); failure metadata includes stream ARN, shard ID,
  sequence number, and error context (exact JSON schema not documented --
  see gaps) -- same page's "Dead-letter queue" section, plus the
  general-purpose-S3-buckets "What's New" announcement's "Dead-letter
  queue" bullet.
- Records "are delivered in their original source format with no
  transformation applied" for general purpose S3 (vs. Parquet/Iceberg
  conversion for streaming tables) -- data-delivery.html's "Delivery
  destinations" section; read literally as "concatenate raw bytes, no
  delimiter" since no delimiter option is documented anywhere for channels
  (unlike Firehose, which has an explicit, separate newline-delimiter
  toggle).
- "Amazon Kinesis Data Streams automatically appends a unique suffix to
  every object key" -- exact insertion point/format not documented; see
  gaps for the disclosed inference used.

Implemented (see services/kinesis/channel_delivery.go unless noted):

- ChannelS3Writer interface (interfaces.go), mirroring
  services/firehose/interfaces.go's S3Storer and
  services/awsconfig/interfaces.go's S3Writer; wired via
  InMemoryBackend.SetS3Writer and internal/app/cli.go's new wireKinesisS3Delivery
  (next to wireAWSConfigDelivery), which binds it directly to
  s3backend.InMemoryBackend.PutObject (no adapter needed, same as
  wireFirehoseDelivery's SetS3Backend(s3Bk)).
- PutRecord (records.go) delivers the record to every ACTIVE channel
  sourced from the stream, AFTER stream.mu is released (PutRecord was
  split into PutRecord + putRecordLocked so the caller can run channel
  delivery, which needs b.mu, without violating this file's established
  b.mu-then-stream.mu lock order).
- Per-channel buffering keyed by ChannelARN (channelBuffer), guarded by a
  new leaf lock (InMemoryBackend.deliveryMu) that is never held while
  acquiring b.mu or a Stream's mu, so it is safe to take regardless of
  what the caller already holds.
- Interval flush: runChannelFlusher polls a real 1-second time.Ticker
  (Kinesis has NO injectable clock anywhere -- see gaps -- so this mirrors
  Firehose's own real-ticker intervalFlusher design exactly, including
  never sleeping in tests: FlushChannel/FlushAllChannels force an
  immediate flush for tests, DeleteChannel, and Handler.Shutdown).
- Delivery runs outside every backend lock: extractChannelBufferLocked
  snapshots-and-clears a buffer under deliveryMu, deliveryMu is released,
  then the S3 PutObject call happens with no lock held at all -- the
  capture/release/write pattern services/lambda/lifecycle.go's Reset
  already uses in this codebase.
- DeleteChannel and DeleteStream now flush any buffered records for the
  affected channel(s) before removing state, so accepted-but-unflushed
  records are not silently dropped by deletion (DeleteStream does this via
  a thin wrapper around the original locked delete, capturing affected
  channel ARNs before deletion and flushing them afterward with no lock
  held, to avoid the same b.mu/stream.mu ordering hazard).
- Handler.Shutdown (new, implements service.Shutdowner) best-effort
  flushes every channel before the process exits, mirroring Firehose's
  Handler.Shutdown exactly.

NOT implemented / disclosed (see gaps for the full list with citations):
S3TablesDestinationConfiguration (Iceberg on Amazon S3 Tables) delivery --
services/s3tables has no data-file/manifest write path, only table-bucket/
namespace/table metadata management, so there is no honest way to write
Iceberg data even now that the destination itself is documented; channels
with only that destination type never buffer records at all (filtered out
before appendToChannelBuffer, deliberately, rather than buffering into a
dead end). OutputKeyTemplate's documented validation RULES (length cap,
path-traversal/slash restrictions, single-extension-at-end) are not
enforced at CreateChannel/UpdateChannel time, only template EXPANSION at
flush time. The unique-suffix insertion point/format, the dead-letter
queue's exact object schema, and the default dead-letter error prefix are
all disclosed inferences, not verified facts -- see gaps for each.

Persistence: channelBuffers is NOT added to backendSnapshot (buffered
records are runtime-only state, flushed best-effort on
DeleteChannel/DeleteStream/Handler.Shutdown -- see gaps for what an
ungraceful exit loses). No new persisted field was added anywhere, so
pkgs/persistence/testdata/snapshot_inventory.json needed no update and
`go test ./pkgs/persistence/... -run TestSnapshotVersionGuard` (no
-update) passes unchanged; kinesisSnapshotVersion stays at 1.

Tests: services/kinesis/channel_delivery_internal_test.go (package kinesis,
table-driven: object-key expansion for the default/custom/Hive-style
templates and the extension variable, GZIP/ZSTD/NONE compression round
trips, STRING/JSON/BYTE_ARRAY record validation, DataFreshnessInSeconds-due
logic) and services/kinesis/channel_delivery_test.go (package kinesis_test,
table-driven, real SDK client + a fake ChannelS3Writer: single-record and
PutRecords-batch delivery with a decompressed body assertion, custom
OutputKeyTemplate, invalid-UTF8-record-to-dead-letter-queue routing,
DeleteChannel flushing a buffered record, and the no-writer-wired no-op
case). internal/app/kinesis_channel_s3_delivery_wiring_test.go (root package, mirrors
internal/app/mgn_s3_import_wiring_test.go) drives the real initializeServices
composition root end to end: a bucket created through the real S3 backend,
a real CreateStream/CreateChannel/PutRecord/FlushChannel call sequence
against the real Kinesis backend, and a real gzip-compressed object read
back from the real S3 backend's GetObject.

### 2026-08-29 constraint-not-honoured sweep (gopherstack-wksw, this pass)

New bug class for this campaign: a parameter that constrains a result (filter/sort/page
limit) present in the real Input but not correctly honoured by the handler/backend --
distinct from the wire-shape (wrong key/type) bugs the 16 passes above already swept for.
Read every collection-returning op's real `<Op>Input` (kinesis@v1.46.4) against its
handler and backend method.

**3 real bugs found and fixed** (all the same "documented default silently unapplied"
shape -- see `ListStreams`/`ListShards`/`GetRecords` ops entries above for full detail,
SDK line references, and the failing-pre-fix test for each): `ListStreams.Limit` (default
100 not applied, unbounded instead), `ListShards.MaxResults` (default 1000 not applied for
filter types that include closed shards), `GetRecords.Limit` (default wired as 1000
instead of the documented 10000 -- the one case in this sweep that under-returns relative
to spec rather than over-returns). **1 gap judged not worth fixing**: `ListStreamConsumers`
has the identical unapplied-default shape but is structurally bounded to 20 consumers by
`RegisterStreamConsumer`'s own limit, well under the 100 default, so the missing cap is
unobservable (see its own ops entry).

Everything else checked out already correct: `DescribeStream`'s `Limit`/
`ExclusiveStartShardId` default-100/max-10000 pagination (the "good sibling" that showed
the other three were wrong); `ListShards`' `ShardFilter` semantics (already fixed by a
prior pass, re-confirmed here); `ListStreamConsumers`/`ListStreams` `NextToken` cursor
round-trip; `ListTagsForStream`'s `Limit`/`ExclusiveStartTagKey` (default 10/max 50,
`handler_tags.go:180-198`) -- correctly plumbed at the handler layer, not the backend;
`ListTagsForResource` correctly has no pagination member in the real Input (`ResourceARN`
only) so nothing was missing there. No mismatched required-vs-optional-ARN target filters
found (`ListStreamConsumers.StreamARN`, `ListTagsForStream`/`ListTagsForResource`'s
resource-ARN resolution) -- all correctly scope results to the named resource, verified by
reading `regionFromARNOrCtx`/`streamNameFromARN`/`consumerInfoFromARN` call sites.

Real-SDK-client round trip not used for these 3 fixes: each bug is purely in what the
backend does with a value it already decodes correctly (`input.Limit`/`input.MaxResults`
already arrive as the right Go int; the bug is the `<= 0` fallback branch), so a hand-built
`*Input` struct via the exported Go backend method inherits the bug identically to a real
typed client call -- the narrow exception the campaign brief allows. `go vet ./...`
(repo-wide, no backend signatures changed), `go test -race -count=1 ./services/kinesis/...`,
and `golangci-lint run ./services/kinesis/...` (0 issues) all clean after the fix.

### 2026-08-23 request-side accept-and-drop sweep (this pass)

kinesis's request side had not been swept in this campaign before now: its only prior lead
(`StreamId` missing from ~25 ops) was already correctly closed as not-a-bug -- every op that carries
it marks it `// Not Implemented. Reserved for future use.` on the real SDK Input, so an absent Go
field there is inert, not a defect. This pass instead compared every one of the 39 real `<Op>Input`
struct's members (`api_op_*.go`, kinesis@v1.46.4) against each op's actual decode struct, looking
for a member the real Input declares that the decode struct silently drops.

Kinesis is pure `awsjson1.1` (JSON-RPC) end to end -- confirmed no op has a
`serializeOpHttpBindings<Op>Input` function in `serializers.go` -- so every member lives in the body;
there is no query- or URI-bound member anywhere in this service to trip on (rule 3 from the sweep
charter is a non-issue here, unlike dynamodb's mixed query+body binding).

**Signal size**: 39 ops read end to end; 34 wired handlers plus `SubscribeToShard`'s separate
event-stream path checked against their decode structs. **2 real accept-and-drop bugs found and
fixed** (both optional-member-dropped / silent-no-op class, both backed by state the backend already
tracks and reads back elsewhere -- see `CreateStream`/`UpdateStreamMode` ops entries above for detail
and SDK line references). **0 false positives hand-checked away** -- every other candidate absence
(`GetRecordsInput.StreamName`, `PutRecordInput.SequenceNumberForOrdering`, every `StreamId`) had
already been individually confirmed as not-a-bug by a prior pass (see those ops' own entries and the
"Rejected candidates" note above); this pass re-confirmed rather than re-litigating them and found no
new false positive.

Both fixes proven via a real `aws-sdk-go-v2/service/kinesis` client round trip
(`TestCreateStream_MaxRecordSizeAndWarmThroughput`, `TestUpdateStreamMode_WarmThroughputMiBps`,
`wire_field_fixes_test.go`): each confirmed failing against the unfixed code first (CreateStream
reported the 1024 KiB default / a nil `WarmThroughput` instead of the requested values;
UpdateStreamMode reported `0` instead of the requested `WarmThroughputMiBps`), then passing after the
fix. Hand-reverted (`streams.go`, `stream_modes.go`, `handler_streams.go`, `handler_stream_modes.go`,
`models.go` restored from `git show HEAD:...`) -- both tests failed against the reverted tree with the
same errors, then restored byte-identical (`md5sum` match). `streams.go`'s `CreateStream` was
decomposed into `resolveCreateStreamModeAndShardCount`/`resolveCreateStreamMaxRecordSize` helpers to
stay under `cyclop`'s complexity ceiling after the added validation branches -- no `//nolint` used.
`golangci-lint run ./services/kinesis/...` 0 issues; `go test -race ./services/kinesis/...` and this
service's `persistence_test.go` both green; `go build ./cmd/pgoload/... ./test/integration/...`
confirmed no out-of-package literal broke (both structs' new fields are purely additive, all call
sites use named-field literals). Neither `CreateStreamInput` nor `UpdateStreamModeInput` participates
in `Stream`'s persisted JSON shape directly -- both are transient wire/domain input types, not the
persisted struct itself -- so no `kinesisSnapshotVersion` bump was needed or made.

### 2026-08-19 wrapper-key / nested-shape sweep (this pass)

Full sweep of all 39 ops against `aws-sdk-go-v2/service/kinesis@v1.46.4`'s live deserializer path
(`awsAwsjson11_*`, JSON-RPC 1.1 confirmed from `api_client.go`'s `X-Amz-Target:
Kinesis_20131202.<Op>` headers in `serializers.go`). For JSON-RPC, every op's `HandleDeserialize`
calls its `deserializeOpDocument<Op>Output` directly on the raw JSON body -- there is no REST-style
httpPayload dead-code trap here (that trap is specific to REST protocols with a single-structure-member
Output and no header bindings); confirmed via `grep -c` on a sample of OpDocument helpers (count 2:
one definition, one live call site).

**1 real bug found and fixed**: `RegisterStreamConsumer`/`ListStreamConsumers` (see those ops'
entries) shared one `jsonConsumer` wire struct with `DescribeStreamConsumer` that carried a `StreamARN`
key -- but real `types.Consumer` (used by the first two) has no such member; only `types.ConsumerDescription`
(`DescribeStreamConsumer` only) does. Benign in practice (the real deserializer's per-field switch
silently drops unrecognized keys via its `default` case, so no client call ever broke), but a genuine
fabricated-member bug per the sweep's bug-class definition. Fixed by splitting into `jsonConsumer`
(no `StreamARN`) and `jsonConsumerDescription` (`StreamARN`); `handler_consumers.go`. An existing test
(`TestConsumerLifecycle` in `consumers_test.go`) asserted `regResp.Consumer.StreamARN` on the
RegisterStreamConsumer response, locking in the fabricated key -- corrected to a raw-JSON absence
check instead (a typed client can't observe an extra key it has no field for). New dedicated regression
test: `TestConsumerWireShape_StreamARN` (`consumer_wire_shape_test.go`), table-driven over
RegisterStreamConsumer/ListStreamConsumers (must NOT carry `StreamARN`) vs DescribeStreamConsumer
(must carry it), via raw-body checks since this is exactly the "typed client can't see it" case the
sweep's method calls out. Hand-revert reproduced the exact predicted symptom (both
`TestConsumerLifecycle` subtests and both `TestConsumerWireShape_StreamARN` negative subtests failed
with the leaked key present; `describe_has_StreamARN` correctly kept passing throughout since that
path was never wrong); restore confirmed byte-identical.

**Nested shapes re-verified clean** against their own deserializers (`Shard`/`HashKeyRange`/
`SequenceNumberRange`, `StreamDescription`/`StreamDescriptionSummary` as a genuine summary-vs-full
pair, `Consumer`/`ConsumerDescription`, `Record` including its base64 `Data` and epoch-seconds
`ApproximateArrivalTimestamp`, `EnhancedMetrics`, `StreamModeDetails`, `ChildShard`,
`PutRecordsResultEntry`, `WarmThroughputObject`, `MinimumThroughputBillingCommitmentOutput`): every
key name, nesting level, and JSON type in `handler_streams.go`, `handler_records.go`,
`handler_shards.go`, `handler_resharding.go`, `handler_account_settings.go`, `handler_stream_modes.go`
matches its deserializer's per-field switch exactly. No summary-vs-full type confusion (the dominant
bug class found elsewhere this campaign) -- `StreamDescription` and `StreamDescriptionSummary` are
each read from their own, separately-verified deserializer.

**New real-SDK-client round-trip proof for `SubscribeToShard`**: no prior test drove the real
`aws-sdk-go-v2` client's own event-stream reader end to end (existing tests parsed the binary frames
by hand). `TestSubscribeToShard_RoundTrip` (`subscribe_roundtrip_test.go`) does: CreateStream ->
RegisterStreamConsumer -> PutRecord -> `client.SubscribeToShard` -> `out.GetStream().Events()`,
and confirms the SDK's own reader decodes a `SubscribeToShardEvent` carrying the record. Confirms the
`:event-type`/`:message-type` event-stream framing (`buildEventStreamHeaders`/`encodeEventStreamMsg`
in `handler_consumers.go`) is correct, not just byte-identical to a hand-checked expectation.

Three new disclosed (not fixed, Layer 3 -- never-emitted optional members, out of scope as a hunt
per this sweep's charter) gaps recorded below: `StreamDescriptionSummary`'s
`MaxRecordSizeInKiB`/`WarmThroughput`, `UpdateShardCountOutput.StreamARN`, and `Record.EncryptionType`.

### Account-settings and throughput ops decoded wholly fabricated shapes (this pass: gopherstack-nbg8)

The 2026-07-23 audit claimed `wire: ok` for `DescribeAccountSettings`, `UpdateAccountSettings`,
`UpdateMaxRecordSize`, and `UpdateStreamWarmThroughput`. All four were false, verified against the
pinned `aws-sdk-go-v2/service/kinesis@v1.46.4` (resolved from `go.mod`, read only from that path under
`$(go env GOMODCACHE)`; kinesis confirmed JSON-RPC 1.1, `awsAwsjson11_*` serializer prefix).

**`UpdateAccountSettings` / `DescribeAccountSettings`.** The real `UpdateAccountSettingsInput`
(`api_op_UpdateAccountSettings.go:42-51`) has exactly one member, `MinimumThroughputBillingCommitment
*types.MinimumThroughputBillingCommitmentInput` (required), whose own only member is `Status`
(`ENABLED`/`DISABLED`, `types/types.go:168-176`). `DescribeAccountSettingsInput` has *no* members at
all, and `DescribeAccountSettingsOutput`/`UpdateAccountSettingsOutput` both echo a single
`MinimumThroughputBillingCommitment *types.MinimumThroughputBillingCommitmentOutput`
(`types/types.go:178-197`: `Status` required, plus optional `StartedAt`/`EndedAt`/`EarliestAllowedEndAt`
timestamps). gopherstack instead modeled `ShardLimit`/`OnDemandStreamCount`/`OnDemandStreamCountLimit` --
none of which are real members of *either* op. `ShardLimit`/`OnDemandStreamCount`/
`OnDemandStreamCountLimit` are real, but they belong to the sibling op `DescribeLimits`
(`api_op_DescribeLimits.go:34-51`, all four members required) -- the original audit appears to have
conflated the two.

Rebuilt around the real shape: `MinimumThroughputBillingCommitmentInput`/`Output` (Go-level, mirroring
the SDK types), decoded/encoded via `Status` and epoch-seconds timestamps
(`pkgs/awstime.Epoch`, confirmed against `deserializers.go:6758-6790` -- this protocol's Timestamp shape
is `unixTimestamp`, a JSON number, not RFC3339). `UpdateAccountSettings` validates `Status` against the
two real input values (`InvalidArgumentException` otherwise, matching the op's declared error switch:
`InvalidArgumentException`/`LimitExceededException`/`ValidationException`), stamps `StartedAt` on a
`DISABLED -> ENABLED` transition and `EndedAt` on `ENABLED -> DISABLED`, and persists across
snapshot/restore. Per the task's fixing rule for a real-but-unbacked billing concept: this backend has no
billing engine, so **no billing behaviour follows from `ENABLED`** -- it is state that is stored and
echoed, nothing more. `EarliestAllowedEndAt` and the output-only `ENABLED_UNTIL_EARLIEST_ALLOWED_END`
status are never produced, since computing them needs a commitment-window model this backend doesn't
have (see `gaps`).

`OnDemandStreamCountLimit` was real internal state (`CreateStream`'s `checkOnDemandLimit`, backing the
actual per-account ON_DEMAND-stream cap), just reachable through the wrong op. There is no real AWS wire
operation that lets a caller change it (AWS manages it as a Service Quota); it is now set via a
Go-level-only `InMemoryBackend.SetOnDemandStreamCountLimit`, mirroring `WithKMSValidator`'s
cross-service-config-outside-the-wire-protocol pattern, rather than deleted outright or left reachable
through a fabricated field.

**`UpdateMaxRecordSize`.** Decoded a JSON key `MaxRecordSizeBytes`; the real (and only required) field is
`MaxRecordSizeInKiB` (`api_op_UpdateMaxRecordSize.go:30-47`), and the unit differs too -- KiB, not bytes
-- so this was not a simple rename. A real client's request left the decoded value at its Go zero (0),
which the backend's own bounds check (`< defaultMaxRecordSizeBytes || > absoluteMaxRecordSizeBytes`) then
always rejected with `InvalidArgumentException`: **the op 400'd on every real call**, reproduced and
confirmed via a hand-revert of the fix. Reading the whole operation (not just the flagged field) surfaced
a second, independent fabrication: the real Input has **no `StreamName` member at all** -- only
`StreamARN` and `StreamId` (the latter explicitly "Not Implemented. Reserved for future use" per the
SDK's own doc comment) -- yet gopherstack was decoding and consuming a `StreamName` field with no basis
in the real shape. Fixed by converting the requested KiB value to bytes (`bytesPerKiB`) before applying
it to `Stream.MaxRecordSizeBytes` (kept as the internal representation; only the wire unit changed), and
by resolving the target stream from `StreamARN` alone.

**`UpdateStreamWarmThroughput`.** Decoded fabricated `WriteCapacityUnits`/`ReadCapacityUnits`; the real
required field is `WarmThroughputMiBps` (`api_op_UpdateStreamWarmThroughput.go:63-70`), so a real client's
request **silently no-op'd** -- reproduced and confirmed via hand-revert. The real Output
(`StreamARN`/`StreamName`/`WarmThroughput *types.WarmThroughputObject{CurrentMiBps,TargetMiBps}`,
`api_op_UpdateStreamWarmThroughput.go:76-88`) was entirely unmodeled: the handler returned an empty
`struct{}{}`. Fixed: `WarmThroughputMiBps` is decoded, bounds-checked against AWS's documented default cap
("you cannot scale to more than 10 GiBps for an on-demand stream", `maxWarmThroughputMiBps`), stored on
`Stream.WarmThroughputMiBps`, and echoed in the real Output shape (`StreamARN`/`StreamName` resolved from
the target stream, `WarmThroughput.CurrentMiBps`/`TargetMiBps` both set to the requested value). Applied
synchronously, since this backend has no `UPDATING` transient-state model for any stream-level op (real
AWS applies this asynchronously); see `gaps`.

**`DescribeLimits`** (also flagged `wire: ok`, not itself in the reported bug but immediately adjacent):
its real Output (`api_op_DescribeLimits.go:34-51`) has **four required members**
(`ShardLimit`/`OpenShardCount`/`OnDemandStreamCount`/`OnDemandStreamCountLimit`); gopherstack modeled only
the first two, so a real client decoded `0` for `OnDemandStreamCount`/`OnDemandStreamCountLimit`
regardless of actual backend state -- the exact "required-member drop" bug class this campaign is
hunting, found only because fixing the account-settings ops required tracing where the real
`OnDemandStreamCount`/`OnDemandStreamCountLimit` concept actually belongs. Fixed by adding
`InMemoryBackend.CountOnDemandStreams` (region-scoped, mirrors the existing `CountOpenShards` convention)
and `InMemoryBackend.OnDemandStreamCountLimit`, both wired into `handleDescribeLimits`.

**Test fallout.** Two existing tests encoded the fabricated shapes and asserted only a status code, not a
real round trip: `TestKinesis_UpdateAccountSettings` sent an unrelated `ShardLevelMetrics` field (matching
neither the fabricated nor the real shape) and asserted 200 only; `TestKinesis_UpdateStreamWarmThroughput`
sent `ConsumersToPut`/`WriteProvisionedUnits` (matching neither shape either) and accepted `200-299 or
400` as passing -- a test that could not fail. Both replaced with real-`aws-sdk-go-v2`-client round trips
(`TestUpdateAccountSettings_RoundTrip`, `TestUpdateStreamWarmThroughput_RoundTrip`) that assert on decoded
response fields, not just status. Five more tests only used
`UpdateAccountSettingsInput.OnDemandStreamCountLimit` as a setup mechanism for the real
`checkOnDemandLimit` behavior in `streams_test.go`/`persistence_test.go`/`persistence_roundtrip_test.go`;
converted to `SetOnDemandStreamCountLimit`, preserving their actual assertions unchanged. Four
`UpdateMaxRecordSize` call sites in `records_get_test.go` used the old `MaxRecordSizeBytes` field name and
(for one) a `StreamName` the real op doesn't accept; converted to `MaxRecordSizeInKiB` plus
`StreamARN` resolved via a new `mustStreamARN` test helper. New round-trip tests
(`TestUpdateAccountSettings_RoundTrip`, `TestUpdateMaxRecordSize_RoundTrip`,
`TestUpdateStreamWarmThroughput_RoundTrip`, `TestDescribeLimits_OnDemandStreamCount_RoundTrip`) were each
verified to fail against the pre-fix code by hand-reverting the relevant wire-field rename/addition and
re-running just that test, then restoring the fix.

### KMS KeyId validation (this pass: closed the KMSAccessDeniedException gap for real, minus the truly undeliverable part)

The previous audit's `gaps:` entry claimed "there is no KMS-specific exception in the Kinesis API
itself" for `StartStreamEncryption`. This was wrong: `aws-sdk-go-v2/service/kinesis`'s
`deserializers.go` (`awsAwsjson11_deserializeOpErrorStartStreamEncryption`) explicitly lists
`KMSAccessDeniedException`, `KMSDisabledException`, `KMSInvalidStateException`, `KMSNotFoundException`,
`KMSOptInRequired`, and `KMSThrottlingException` as modeled errors for this op, and
`types/errors.go` defines all of them with `ErrorFault() smithy.FaultClient` (400-class). The op was
also missing `KeyId`'s required-field validation entirely -- any string, including empty, was accepted.

Fixed in two layers:

1. **Format validation** (`validateKMSKeyIDFormat` in `stream_encryption.go`, always active): `KeyId`
   must match one of the four shapes the SDK's own doc comment enumerates -- a bare key UUID, a key
   ARN (`arn:*:kms:*:*:key/<uuid>`), an alias ARN (`arn:*:kms:*:*:alias/<name>`), or an alias name
   (`alias/<name>`, including the Kinesis-owned `alias/aws/kinesis`). A malformed or empty `KeyId`
   returns `InvalidArgumentException`. This applies to both `StartStreamEncryption` and
   `StopStreamEncryption` (the SDK requires `KeyId` on both, even though stopping encryption never
   needs to resolve it).
2. **Optional cross-service existence/state check** (`KMSKeyValidator` interface + `WithKMSValidator`
   setter, mirroring `services/ssm`'s `KMSEncryptor`/`WithKMS` pattern exactly): when wired --
   `internal/app/cli.go`'s `wireKinesisKMS` does this in production, adapting the real `services/kms` backend's
   `DescribeKey` -- `StartStreamEncryption` additionally verifies the key exists and is `Enabled`,
   returning `KMSNotFoundException` (key doesn't exist), `KMSDisabledException` (key is `Disabled`), or
   `KMSInvalidStateException` (any other non-`Enabled` state, e.g. `PendingDeletion`/`PendingImport`).
   With no validator wired (e.g. a bare `kinesis.NewInMemoryBackend()` in a unit test), only the format
   check applies -- a well-formed but nonexistent key is accepted, identical to pre-existing permissive
   behavior, so no existing caller regresses.

`KMSAccessDeniedException` remains genuinely undeliverable: it requires evaluating a KMS key policy or
grant against a calling principal, and gopherstack has no IAM policy evaluation engine to produce that
decision from anywhere in the codebase, not just kinesis. The sentinel and wire mapping are defined (so
the error type string is correct if a future IAM engine ever wires into it), but nothing can trigger it
today -- see `gaps`.

### UpdateStreamMode PROVISIONED -> ON_DEMAND auto-reshard (this pass: closed for real, with a documented approximation)

AWS's docs for `UpdateStreamMode` state that switching to on-demand "automatically scales your data
stream to handle up to double the maximum throughput ... or up to double the peak throughput within
the last 30 days, whichever is higher." This emulator tracks no throughput history, so an exact
implementation isn't possible without inventing one. Instead, `UpdateStreamMode` now reuses the same
`reshardTo` helper `UpdateShardCount` uses (extracted from it this pass) to reshard a stream up to
`defaultOnDemandShardCount` (4 -- the same floor `CreateStream` gives a fresh `ON_DEMAND` stream)
whenever the transitioning stream is currently below it, closing the old open shards (retained CLOSED
for lineage, exactly like `UpdateShardCount`/`MergeShards`/`SplitShard` do) and opening new ones
spanning the full hash range. A stream already at or above the floor is left alone. The reverse
transition (`ON_DEMAND -> PROVISIONED`) still never reshards, matching AWS (the current auto-scaled
shard count becomes the new provisioned baseline). See
`TestUpdateStreamMode_OnDemandTransitionReshardsUpToFloor` and
`TestUpdateStreamMode_OnDemandToProvisionedKeepsShardCount`.

### GetShardIterator / SubscribeToShard AT_TIMESTAMP now requires Timestamp (this pass: closed for real)

Both ops silently treated an *omitted* `Timestamp` the same as an *explicit* epoch-zero `Timestamp`
(both decoded to the Go zero value), reading from position 0 either way. The wire types for both
(`jsonGetShardIteratorReq.Timestamp`, `jsonStartingPosition.Timestamp`) are now `*float64` instead of
`float64`, so JSON-field-absent (nil) is distinguished from an explicit `"Timestamp": 0` (non-nil,
pointing at 0.0) -- the existing `TestGetShardIteratorAtTimestamp` test, which explicitly sends
`"Timestamp": 0` and expects success, continues to pass unchanged, while a genuinely omitted
`Timestamp` on `AT_TIMESTAMP` now returns `InvalidArgumentException` from both the backend
(`GetShardIteratorInput.Timestamp`/`SubscribeToShardInput.StartingPosition.Timestamp` are now
`*time.Time`) and the HTTP layer. See `TestGetShardIterator_AtTimestampRequiresTimestamp`,
`TestGetShardIterator_AtTimestampNilRejectedAtBackend`, `TestSubscribeToShard_AtTimestampRequiresTimestamp`.

### ListShards ShardFilter: deleted an invented type, implemented the real ones for real (this pass)

Two separate problems, found while field-diffing `ListShards` against
`aws-sdk-go-v2/service/kinesis/types.ShardFilterType`'s real enum
(`AFTER_SHARD_ID`/`AT_TRIM_HORIZON`/`FROM_TRIM_HORIZON`/`AT_LATEST`/`AT_TIMESTAMP`/`FROM_TIMESTAMP`):

1. **Invented op**: the backend special-cased a `"AT_SHARD_ID"` filter type that does not exist in the
   real SDK, with behavior (`listShardsAtShardID`: return every shard whose ID *or*
   `ParentShardID`/`AdjacentParentShardID` equals the target) that doesn't correspond to any real
   `ShardFilterType`'s documented semantics either. No test exercised it. Deleted per the no-invented-ops
   rule, replaced with a real implementation of `AFTER_SHARD_ID` (exclusive-start cursor over *all*
   shards, open and closed -- unlike the default/`AT_LATEST` filter, which only ever considers open
   shards).
2. **Approximated filters**: `AT_TRIM_HORIZON`/`AT_TIMESTAMP`/`FROM_TIMESTAMP` were previously
   approximated as "include every shard, open and closed" (`shardFilterIncludesAll`), which is not what
   any of them mean -- `AT_TIMESTAMP`/`AT_TRIM_HORIZON` should return only shards *open at* a given
   instant, and `FROM_TIMESTAMP` only open shards plus closed shards whose end postdates the instant.
   `Shard` gained `StartedAt`/`ClosedAt time.Time` fields (set at every shard-creation site --
   `buildInitialShards`, `SplitShard`, `MergeShards`, `reshardTo` -- and by a new `closeShard` helper
   that keeps `Closed`/`ClosedAt` in sync everywhere a shard retires), and `resolveShardFilter` in
   `shards.go` now implements real per-shard timestamp predicates (`shardOpenAt`/`shardClosedAtOrAfter`)
   against them. `AT_TIMESTAMP`/`FROM_TIMESTAMP` now require `ShardFilterTimestamp`
   (`InvalidArgumentException` if omitted, using the same `*float64`-presence-detection fix as
   `GetShardIterator`). `AT_TRIM_HORIZON`'s trim-horizon instant is clamped to never predate the
   stream's own oldest shard (see `trimHorizon`), so a freshly created stream doesn't spuriously return
   an empty result just because its retention window is mathematically older than the stream itself --
   see `gaps` for the residual approximation this clamp represents.
   Legacy Go-level callers that set the plain `ShardFilter` string field (not `ShardFilterType`, which
   only the HTTP handler populates) continue to work unchanged -- `resolveShardFilter` falls back to
   `ShardFilter` when `ShardFilterType` is empty.
   See `TestListShards_ShardFilterType_AfterShardID`, `_AtTimestamp`, `_FromTimestamp`,
   `_AtTrimHorizon`, `_TimestampRequired`, `_UnrecognizedRejected`.

### Retention-period equality bug — reverted after breaking real terraform apply (CI: TestTerraform_Kinesis)

A previous pass (`2b2086c9`) changed `IncreaseStreamRetentionPeriod`/`DecreaseStreamRetentionPeriod`
from treating an equal `RetentionPeriodHours` as an idempotent no-op (200 OK) to rejecting it with
`InvalidArgumentException`, reasoning from the literal aws-sdk-go-v2 doc comments:
`IncreaseStreamRetentionPeriodInput.RetentionPeriodHours` "Must be more than the current retention
period" and `DecreaseStreamRetentionPeriodInput.RetentionPeriodHours` "Must be less than the current
retention period" — both strict inequalities on their face.

That change broke `TestTerraform_Kinesis` in CI: `aws_kinesis_stream` with `retention_period = 48`
started failing at `apply` with `IncreaseStreamRetentionPeriod, 400, InvalidArgumentException`.
Reproduced live against a running gopherstack instance with the real `aws-sdk-go-v2/service/kinesis`
client: `CreateStream` (shard count 1) → stream ACTIVE at the 24h default → first
`IncreaseStreamRetentionPeriod(48)` succeeds → **a second `IncreaseStreamRetentionPeriod(48)` issued
against the now-already-48h stream (mimicking the OpenTofu/Terraform AWS provider's create-then-set /
idempotent-reapply flow) returns `InvalidArgumentException`** even though the stream is already at the
requested value. Real AWS tolerates this — the terraform provider relies on the API being idempotent
for a no-drift re-apply, and a strict reading of the doc comment that rejects the equal case does not
survive contact with the provider's actual call pattern.

Reverted both backend methods to treat an equal `RetentionPeriodHours` as a no-op success again, while
keeping strict rejection of the wrong direction (lower value on Increase, higher value on Decrease) and
the min/max bounds (24h floor / 8760h ceiling, unaffected). Updated the three tests that `2b2086c9` had
changed to assert the strict-rejection behavior
(`backend_test.go`'s `increase_same_value_rejected`/`decrease_same_value_rejected` table cases, and
`handler_refinement3_test.go`'s `TestRefinement3_RetentionPeriod_IncreaseToSameValueRejected`) back to
asserting the no-op-success behavior, and added
`TestRefinement3_RetentionPeriod_IncreaseFromDefaultEqualsDefault` to cover the exact default-24h
create-then-set-24h terraform pattern.

### Resource-policy persistence gap correction (documentation-only)

The previous ledger's `gaps:` list claimed `PutResourcePolicy`/`GetResourcePolicy`/
`DeleteResourcePolicy` state was not part of `backendSnapshot` and was lost across a persistence
restart. This was stale/incorrect: `persistence.go`'s `backendSnapshot.ResourcePolicies` field is
already wired into both `Snapshot` and `Restore`, and
`TestInMemoryBackend_FullStateSnapshotRestoreRoundTrip` already exercises `PutResourcePolicy` through
an actual snapshot→restore cycle and passes. No backend/handler code changed for this item — the gap
entry has been corrected to reflect reality.

### Tag persistence bug (fixed in a prior pass)

Before this pass, `Handler` kept a **second, parallel tag store** (`h.tags map[string]*svcTags.Tags`,
keyed by `region+"/"+streamName`) that was the *only* backing store for tags applied via
`CreateStream` (inline `Tags`), `AddTagsToStream`, `RemoveTagsFromStream`, `ListTagsForStream`, and
`ListTagsForResource`. The backend's own `stream.Tags` field — the one that actually participates in
`Snapshot`/`Restore` (`backendSnapshot.Streams[region][name].Tags` via the `Stream` struct's `json:"tags"`
tag) — was only ever written by `TagResource`/`UntagResource` (the ARN-based API), and the handler's
`ListTagsForResource` never read it (it read `h.tags` too, so this went unnoticed operationally). Net
effect: **every tag applied through the legacy AddTagsToStream/CreateStream API path silently vanished
on process restart**, even though the stream itself, its shards, and its records persisted correctly —
a textbook "persist when persistence is enabled" violation per the no-stub rule, made worse by two
existing tests (`TestRefinement1_ListTagsForResource_SortedOutput`,
`TestRefinement2_ListTagsForResource_UsesHandlerTags`) that had *rationalized the bug as intentional
design* rather than flagging it (the exact "looks-wrong-but-correct" trap the parity playbook warns
about, except here the previous audit got the call wrong).

Fix: every tag-mutating handler now writes through `Backend.TagResource`/`Backend.UntagResource`
(single source of truth = `stream.Tags`), and every tag-reading handler reads through
`Backend.ListTagsForResource`. The handler-local `h.tags`/`tagsMu` map, `tagKey`/`setTags`/`getTags`/
`removeTags`, and the `OnStreamPurged` tag-cleanup closure in `WithJanitor` were deleted entirely (dead
weight once the backend is the only store — `stream.Tags.Close()` is already called by the backend on
`DeleteStream`/`Purge`). `CreateStream` now validates inline `Tags` (length + 50-tag cap) *before*
creating the stream, matching AWS's all-or-nothing semantics, and `TagResource` now enforces the same
50-tag cap `AddTagsToStream` always enforced (previously uncapped). See
`TestRefinement2_Tags_SurvivePersistenceRestore` for the regression test that exercises all three
write paths (CreateStream / AddTagsToStream / TagResource) through an actual Snapshot→Restore cycle.

### PutRecords request-level vs. per-record errors

AWS's `PutRecords` contract distinguishes **request-level** failures (fail the whole call with a
single top-level exception, HTTP 4xx, no `Records` envelope) from **per-record** failures (200 OK,
each failed entry gets its own `ErrorCode`/`ErrorMessage`, `FailedRecordCount` > 0). Stream-not-found
and an empty `Records` list are request-level. Before this pass, the backend looped
`PutRecord` per entry with no upfront existence check, so a `PutRecords` call against a nonexistent
stream returned **200 OK** with every entry marked `"InternalFailure"` — wrong on three counts (wrong
HTTP status class, wrong error code, wrong response shape). Fixed by resolving the stream once before
the loop and returning `ErrStreamNotFound` at the top level; an empty `Records` slice is now rejected
the same way (AWS's SDK model has `MinItems: 1`).

### ON_DEMAND default shard count

AWS allocates **4 shards** to a freshly created `ON_DEMAND` stream (capacity is auto-managed
thereafter); a caller-supplied `ShardCount` is ignored for `ON_DEMAND`. The backend previously fell
through to `defaultShardCount = 1` for `ON_DEMAND` streams with no explicit `ShardCount`, which is
wrong for any test/tool that inspects shard count immediately after creating an on-demand stream (e.g.
to compute expected parallelism). `streamMode` is now resolved *before* `shardCount`, and `ON_DEMAND`
always gets `defaultOnDemandShardCount = 4` regardless of the caller's `ShardCount`.

### DescribeStream shard pagination

`DescribeStream`'s `Shards` list has an AWS-documented page contract: default 100, max 10000,
resumed via `ExclusiveStartShardId`, with `HasMoreShards` signaling truncation. The previous
implementation returned **every** shard in the stream in one response and hardcoded
`HasMoreShards: false` — invisible on a fresh stream (≤100 shards from `CreateStream`, capped by
`maxShardsPerStream`), but real once a stream has been resharded enough times: `MergeShards`/
`SplitShard`/`UpdateShardCount` never remove CLOSED shards from `stream.Shards` (correctly — AWS keeps
closed shards visible for lineage), so a long-lived, heavily-resharded stream's total shard count
(open + closed) is unbounded and can exceed one page. `DescribeStreamInput` gained
`ExclusiveStartShardID`/`Limit` fields (additive; every existing call site that only sets `StreamName`
is unaffected) and `DescribeStreamOutput` gained `HasMoreShards`.

### Shard hash-range and sequence-number traps (unchanged this pass, re-confirmed correct)

- **Hash key range**: the full space is `[0, 2^128-1]`. `shardForHashKey` matches a partition key's
  MD5-derived `big.Int` against `[HashKeyRangeStart, HashKeyRangeEnd]` inclusive on both ends; the
  fallback to "first open shard" (and then `shards[0]` even if closed) only fires if no shard's stored
  range covers the hash, which should not happen for internally-generated shards but protects against
  a corrupted/hand-seeded stream (see `AddStreamInternal`, test-only) from panicking on `nil`.
- **Sequence numbers** are per-shard monotonic (`Shard.NextSeq`), formatted as
  `49<14-digit ms timestamp><4-digit shard idx><20-digit seq>` — this is a plausible-shaped AWS
  sequence number (49-prefix) but is **not** globally comparable across shards the way real AWS
  sequence numbers are within a single call; `findSequencePosition` binary-searches assuming
  ascending order *within one shard's own record list*, which holds because records are always
  appended in arrival order — do not assume cross-shard ordering from the string value.
  `EndingSequenceNumber` is only populated once a shard is `Closed` — an open shard with records
  reports `SequenceNumberRangeEnd: ""` deliberately (real AWS/KCL treats the *presence* of
  `EndingSequenceNumber` as the "this shard is closed, move to children" signal; populating it on an
  open shard would make consumers abandon it prematurely). This is intentional, not a gap.
- **Reshard lineage**: `MergeShards` accepts either shard as "first" as long as they are hash-range
  adjacent (`s1.end+1 == s2.start` or `s2.end+1 == s1.start`); `SplitShard` requires
  `NewStartingHashKey` strictly inside `(shard.start, shard.end)` (not equal to either bound).
  `UpdateShardCount`'s `findOverlappingParents` assigns up to 2 parent IDs per new shard based on hash
  range overlap with the previously-open shard set — this can only ever find 0, 1, or 2 overlapping
  parents given the reshard math, matching AWS's parent/adjacent-parent model.

### Consumer registration limit

`RegisterStreamConsumer` had no upper bound; AWS caps enhanced fan-out consumers at 20 per stream
(`LimitExceededException` beyond that). Added the check; see
`TestAudit2_RegisterStreamConsumer_LimitExceeded`.

### Account settings persistence

`UpdateAccountSettings`'s `OnDemandStreamCountLimit` was backend in-memory state not included in
`backendSnapshot` — every restart silently reset the account's on-demand limit back to the compiled-in
default (10), even if an operator had explicitly raised or lowered it. Added to the snapshot.

### KMS error codes (deferred, not fabricated)

The task brief calls out `KMSAccessDenied` as an error code to verify. The real Kinesis API (per the
`aws-sdk-go-v2/service/kinesis` model) does not define a KMS-specific exception for
`StartStreamEncryption`/`StopStreamEncryption`/`UpdateMaxRecordSize` — the modeled exceptions are
`InvalidArgumentException`, `LimitExceededException`, `ResourceInUseException`,
`ResourceNotFoundException`, and a generic `AccessDeniedException` (not currently in this package's
error set at all). Actually validating a `KeyId` would require calling into the `kms` service's
backend, which is a cross-service dependency out of scope for a `services/kinesis/`-only pass per this
sweep's constraints. Fabricating a KMS validation error path not backed by real state would itself be
a stub, so this is left as a documented gap rather than implemented.

### structfielddiff pass (gopherstack-enpq, 2026-08-22): re-audited from scratch, found a real StreamARN family and a consumer-tagging gap the prior "SETTLED" note missed

This issue's own notes claimed kinesis was SETTLED after a prior pass (structfielddiff pass 3,
2026-08-14) that reported "only 4 of 39 ops had a real candidate field miss" and fixed 2
(`DeleteStream.EnforceConsumerDeletion`, `GetRecords.ChildShards`/`NextShardIterator`). Per this
session's explicit instruction not to trust that ledger, this pass re-ran
`go run ./cmd/structfielddiff -service kinesis` against the pinned
`aws-sdk-go-v2/service/kinesis@v1.46.4` (confirmed via `go.mod` -- `kinesis` is not in any
`dirModuleOverride` table, so the directory name IS the module name; siblings
`kinesisanalytics`/`kinesisanalyticsv2`/`kinesisvideo`/`firehose` are separate modules and were not
touched) and hand-verified every one of the 39 ops' request/response fields against gopherstack's
actual wire structs (not just the two the prior pass's table showed as fixed), reading each op's
`api_op_*.go` doc comment for its required-identifier contract as well as its struct fields.

**9 ops had no `StreamARN` Go field at all** -- `AddTagsToStream`, `RemoveTagsFromStream`,
`ListTagsForStream`, `IncreaseStreamRetentionPeriod`, `DecreaseStreamRetentionPeriod`, `ListShards`,
`EnableEnhancedMonitoring`, `DisableEnhancedMonitoring`, `UpdateShardCount`. Every one of these ops'
own doc comment states, verbatim: "When invoking this API, you must use either the StreamARN or the
StreamName parameter, or both... It is recommended that you use the StreamARN input parameter." A
real client identifying the stream by ARN alone (the AWS-recommended pattern) silently resolved to an
empty stream name in gopherstack and failed with `ResourceNotFoundException` even though the ARN was
valid -- structurally absent field, genuinely reachable (this is the documented preferred calling
convention, not an edge case). Fixed via a new `resolveStreamNameAndRegion` helper in `store.go`
(mirrors the ARN-resolution pattern already used at the backend layer by
`MergeShards`/`SplitShard`/`StartStreamEncryption`/`UpdateStreamMode`, lifted to the handler layer for
these 9 ops whose domain Input types have no StreamARN member): each handler now resolves the target
stream name and per-request region from either identifier before calling the backend. `ListShards`
additionally needed `StreamARN` added to its existing NextToken-mutual-exclusion validation (AWS
rejects `NextToken` combined with `StreamARN` the same as with `StreamName`). Proven via
`TestStreamIdentifiedByARNOnly` (`wire_field_fixes_test.go`), one subtest per op, each driving the
real `aws-sdk-go-v2` client with `StreamARN` set and `StreamName` omitted entirely -- confirmed to
fail with `ResourceNotFoundException` against the unfixed code (hand-reverted: `store.go`,
`handler_tags.go`, `handler_stream_retention.go`, `handler_shards.go`, `handler_monitoring.go`,
`handler_resharding.go` restored from `git show HEAD:<path>`, all 9 subtests failed, then restored
byte-identical via md5sum).

**`RegisterStreamConsumer.Tags`** (real, optional member -- its own doc comment: "You can add tags to
the registered consumer when making a RegisterStreamConsumer request by setting the Tags parameter...
Tags will take effect from the CREATING status of the consumer") had no Go field at all and was
silently dropped. Worse, `ListTagsForResource`/`TagResource`/`UntagResource` (all three real,
resource-agnostic per their own doc comments -- "the specified Kinesis resource") only ever resolved
a *stream* ARN (`streamNameFromARN` unconditionally, which mis-parses a consumer ARN's
`stream/{s}/consumer/{c}` resource segment as a literal stream name that can never match), so even a
caller using `TagResource` directly against a consumer's own ARN had no way to tag it. Fixed:
`Consumer` gained a `Tags map[string]string` field (purely additive to the JSON shape `Stream`/
`Consumer` are persisted under directly -- confirmed against `persistence.go`'s
`kinesisSnapshotVersion` doc comment, no version bump needed, same class as `gopherstack-hjdd`'s
precedent for additive-only persisted-model changes); `RegisterStreamConsumer` now validates
(`validateTagKVs`, 50-tag cap) and stores the caller's `Tags`; `ListTagsForResource`/`TagResource`/
`UntagResource` now detect a consumer ARN via the existing `consumerInfoFromARN` helper and route to
new `listConsumerTags`/`tagConsumer`/`untagConsumer` backend methods that read/write `Consumer.Tags`
under the same `stream.mu` the consumer map itself is already guarded by (no new lock or goroutine).
Proven via `TestRegisterStreamConsumer_TagsRoundTrip`: registers a consumer with `Tags`, confirms
`ListTagsForResource` against the *consumer's* ARN sees them, then drives `TagResource`/
`UntagResource` against the same consumer ARN. Hand-reverted (`models.go`, `consumers.go`,
`handler_consumers.go`, `tags.go` restored from HEAD; also had to revert `streams.go`/
`handler_streams.go` alongside to keep the tree compiling, since `models.go` is shared with the
DescribeStreamSummary fix below) -- failed with `ResourceNotFoundException` on `ListTagsForResource`
against the unfixed code, then restored byte-identical.

**`DescribeStreamSummary`** was missing `MaxRecordSizeInKiB` and `WarmThroughput`, both real optional
`StreamDescriptionSummary` members (`types/types.go`). The backend already tracks the underlying
values (`Stream.MaxRecordSizeBytes`/`WarmThroughputMiBps`, set by `UpdateMaxRecordSize`/
`UpdateStreamWarmThroughput`) but never surfaced either back through `DescribeStream`/
`DescribeStreamSummary` -- `DescribeStreamOutput` (the shared domain type) carried neither field, so
a client had no way to read back settings it had itself just applied. (`DescribeStream`'s own
`StreamDescription` shape genuinely has neither field in the real SDK, confirmed via
`structfielddiff` -- only the Summary variant does, so `DescribeStream` itself needed no change.)
Fixed by adding both to `DescribeStreamOutput` and wiring `handleDescribeStreamSummary` to convert
bytes to KiB and echo `WarmThroughput.Current`/`Target` both equal to the stored value, consistent
with `UpdateStreamWarmThroughput`'s already-documented synchronous-apply model (no `UPDATING`
transient state in this backend). Proven via
`TestDescribeStreamSummary_MaxRecordSizeAndWarmThroughput`: asserts the 1024 KiB default is reported
even with no prior `UpdateMaxRecordSize` call, then that both fields reflect a subsequent
`UpdateMaxRecordSize`/`UpdateStreamWarmThroughput` call. Hand-reverted (`streams.go`,
`handler_streams.go` restored from HEAD) -- all three assertions failed against the unfixed code
(reported `0` instead of `1024`/`2048`, and a nil `WarmThroughput`), then restored byte-identical.

**Rejected candidates, not counted:** `GetRecordsInput` genuinely has no `StreamName` member in the
real SDK (only `StreamARN`/`StreamId`, both optional) despite carrying the same "StreamARN or
StreamName" doc-comment boilerplate as its siblings -- `ShardIterator` alone already fully
disambiguates the target in both the real API and this backend, so an unread `StreamARN` here is
more-permissive-not-less (a real client's optional cross-check is simply skipped), not a functional
gap; left as-is. `PutRecordOutput.EncryptionType` (non-pointer `types.EncryptionType`) was
already correctly populated and is a non-pointer enum in any case (not provable per this campaign's
own rule). `RegisterStreamConsumerInput.StreamId`/every other op's `StreamId` sibling field remain
unmodeled: all are the SDK's own "Not Implemented. Reserved for future use." fields, the same noise
class already documented for this service.

**No existing test ratified either defect this pass** -- both were previously untested gaps (no test
exercised `StreamARN`-only calling or a consumer-ARN tag round trip), not asserted-wrong behavior.

All three fix groups: full gate suite green (`go build`, `go vet`, `gofmt -l` clean, `go test -race`,
`golangci-lint run` 0 findings / 0 nolints added after fixing 1 `err113` + 3 `modernize` (mapsloop) +
1 `golines` finding by refactoring, `go fix -diff` no diff, `task build-check` clean). Working tree
left uncommitted per this session's constraints.

### 2026-09-11: gopherstack-s0ju items 2-4 (on-demand auto-scale, retention-aware trim horizon, SubscribeToShard cadence)

Scope: items 2-4 of the four-item follow-up filed after the 2026-07-23 audit
(item 1, KMSAccessDeniedException, is left untouched -- it needs an IAM
policy-evaluation engine gopherstack does not have anywhere, not just in
kinesis; the existing gaps entry for it already discloses this honestly and
required no change).

**Item 2 (UpdateStreamMode):** the previous "fixed" behavior --
PROVISIONED -> ON_DEMAND reshards up to a fixed floor of
`defaultOnDemandShardCount` (4) -- was itself wrong, contradicting the very
doc it cited. Verified via WebFetch against
docs.aws.amazon.com/streams/latest/dev/how-do-i-size-a-stream.html (both the
`#ondemandmode` and `#switchingmodes` sections): switching
PROVISIONED -> ON_DEMAND "initially retains whatever shard count it had
before the transition" -- no immediate reshard at all. Removed the floor
reshard. Real AWS then "monitors your data traffic and scales the shard
count... depending on your write throughput" reactively; this is now
modeled honestly with a disclosed approximation via the new
`ondemand_scaling.go`: a 60-second in-memory sliding write-rate window
(transient, never persisted -- `InMemoryBackend.throughputTrackers`, no
`backendSnapshot`/`snapshot_inventory.json` changes needed) doubles the open
shard count when the aggregate rate crosses the documented per-shard
trigger, "When the incoming traffic exceeds 500 KB/s per shard, it splits
the shard within 15 minutes" (same page, "Handle read and write throughput
exceptions"). Disclosed, not fabricated: the 60s window stands in for AWS's
real 30-day peak history; a stream-wide doubling stands in for AWS's
per-shard split (this backend has no per-shard write-rate attribution, only
a per-stream aggregate); "500 KB" is read as 500 KiB.

**Item 3 (retention-aware TRIM_HORIZON/AT_TIMESTAMP):** GetShardIterator's
TRIM_HORIZON previously always resolved to ring-buffer position 0, correct
only once the background janitor's periodic sweep (real 1-minute ticker,
`janitor.go`) has physically evicted expired records -- a query issued
between a `DecreaseStreamRetentionPeriod` call and the next sweep could
return records already outside the new retention window. Added
`retentionCutoff` (shards.go), used directly (unclamped) by
GetShardIterator and SubscribeToShard's TRIM_HORIZON/AT_TIMESTAMP position
resolution, distinct from the existing `trimHorizon` (kept, unchanged,
still clamped to the stream's oldest shard `StartedAt`) which remains
correct for its actual purpose: ListShards' `AT_TRIM_HORIZON`/
`FROM_TIMESTAMP` ShardFilter, a shard-existence/lineage query where an empty
result for a young stream would be wrong. Conflating the two was the root
cause of a real regression caught by this pass's own new tests: an early
draft that reused the clamped `trimHorizon` for GetShardIterator broke
`TestGetRecords_MillisBehindLatest`'s and `TestRetentionPeriod_
JanitorEvictsOldRecords`' fixtures (both use `PushOldRecordForTest`, whose
short backdates fell before the stream's own creation-time clamp) --
resolved by keeping the two cutoffs genuinely separate rather than papering
over the test failures. Added `InMemoryBackend.nowFunc`/`WithClock` (new
seam, `store.go`, mirroring `services/polly/store.go`'s existing
`nowFunc`/`WithClock` pattern per this task's own instruction), used by
`GetShardIterator`, `SubscribeToShard`, and `PutRecord`'s
`ApproximateArrivalTimestamp` for deterministic retention-edge-case tests
with no wall-clock sleeps.

**Item 4 (SubscribeToShard cadence):** verified against
docs.aws.amazon.com/streams/latest/dev/building-enhanced-consumers-api.html
("The connection remains open for up to 5 minutes") and
docs.aws.amazon.com/kinesis/latest/APIReference/API_SubscribeToShardEvent.html
(`ContinuationSequenceNumber`, "Required: Yes," "captures your shard
progress even when no data is written to the shard"). The emulator's
polling emulation previously self-closed an idle stream after 3 empty polls
(~600ms, `subscribeToShardMaxIdlePolls`, removed) -- a real client idle for
longer than 600ms would see the connection close and have to resubscribe,
nowhere near the documented 5-minute cadence, and heartbeats were never
sent at all (zero-record polls were silently skipped). Fixed:
`handleSubscribeToShardHTTP` (decomposed into `parseSubscribeToShardRequest`
/ `openSubscribeToShardStream` / `runSubscribeToShardStream` to keep
cognitive complexity under this repo's gocognit threshold without a nolint)
now keeps the stream open for a real (Handler-configurable,
`WithSubscribeToShardTiming`) deadline and sends a heartbeat
`SubscribeToShardEvent` (empty `Records`, real `ContinuationSequenceNumber`,
`MillisBehindLatest: 0`) once `subscribeToShardHeartbeatInterval` has
elapsed since the last frame. Neither fetched page states an exact
heartbeat interval, so the chosen 5s default is a disclosed inference, not
a verified AWS constant. The backend's own `SubscribeToShard` method also
had a latent bug this surfaced: `ContinuationSequenceNumber` was left empty
whenever zero new records were returned, even mid-subscription after real
records had already been delivered -- fixed via
`subscribeToShardContinuationSeq` (consumers.go), which reuses the position
already advanced past (`StartingPosition.SequenceNumber`) or, absent that,
the shard's last record's sequence number; a shard with literally zero
records ever has no real sequence number to report and gets `""` rather
than a fabricated one (disclosed edge case, not fixed further). TRIM_HORIZON/
AT_TIMESTAMP `StartingPosition` resolution (`subscribeToShardStartPos`) now
shares the same `retentionCutoff` fix as GetShardIterator (item 3).

Flake-avoidance (gopherstack-byku): the fixed-duration stream-open
behavior would make every synchronous `httptest.NewRecorder`-driven test in
this package (which blocks on `h.Handler()(c)` until the stream closes, with
no goroutine to interrupt it) hang for the real 5-minute default. Rather
than reintroducing timing fragility, `Handler` gained
`WithSubscribeToShardTiming(streamDuration, pollInterval,
heartbeatInterval)` (zero argument = keep current value, mirroring
`services/polly`'s `WithStreamLimits`); `newTestHandler` (handler_test.go)
now applies short values (500ms/10ms/50ms) so every test built on it stays
fast and deterministic, and `subscribe_idle_close_test.go`'s real-client
test does the same (300ms/10ms/40ms) while also asserting at least one
heartbeat frame is observed before the deadline closes the stream -- proof
the fix does something a defect-ratifying "stream closes fast" assertion
alone would have hidden. No `time.Sleep` anywhere in the new/changed tests;
`go test -race -count=10 -run 'SubscribeToShard' ./services/kinesis/...`
passed clean.

Tests added/changed: `retention_iterator_test.go` (new --
`TestGetShardIterator_HonoursRetentionWindow` table-driven over
TRIM_HORIZON/AT_TIMESTAMP, `TestGetShardIterator_
RetentionDecreaseAppliesBeforeJanitorSweep`, `TestSubscribeToShard_
HonoursRetentionWindow`); `stream_modes_test.go` (`TestUpdateStreamMode_
OnDemandTransitionReshardsUpToFloor` replaced with `TestUpdateStreamMode_
OnDemandTransitionKeepsShardCount` -- the old test asserted the now-removed
incorrect floor-reshard behavior and would have ratified the defect if left
in place; added `TestUpdateStreamMode_ProvisionedToOnDemand_
RealClientKeepsShardCount` (real aws-sdk-go-v2 client round trip),
`TestUpdateStreamMode_OnDemandAutoScalesOnSustainedWrite`,
`TestUpdateStreamMode_OnDemandAutoScaleIgnoresProvisioned`);
`janitor_test.go` (`TestRetentionPeriod_JanitorEvictsOldRecords` updated --
its pre-sweep assertion of "2 records visible" was itself testing the old
bug, now asserts the correct pre-sweep-exclusion behavior plus a new
physical-ring-buffer-count sanity check via `ShardRecordCountForTest`);
`subscribe_idle_close_test.go` (rewritten per above);
`handler_test.go`/`consumers_test.go` (short `WithSubscribeToShardTiming`
defaults and updated doc comments, no behavior change to the assertions
themselves).

Snapshot: no `backendSnapshot`-reachable struct was touched (the new
`InMemoryBackend.nowFunc`/`throughputMu`/`throughputTrackers` fields all
live on the backend itself, not on `Stream`/`Shard`/`Channel`), so
`pkgs/persistence/testdata/snapshot_inventory.json` needed no kinesis
changes and none were made; `kinesisSnapshotVersion` unchanged.
`go test -race ./pkgs/persistence/...` fails only on a pre-existing,
concurrent, out-of-scope `eks` violation (another agent's in-flight work,
confirmed via `git status` showing only `services/eks/*` files modified
besides this pass's own kinesis changes) -- not sagemaker, not kinesis.

Gates: `go build ./...`, `go vet ./services/kinesis/...`, `gofmt -l`/
`goimports -l`/`golines -l` clean, `go test -race -count=1
./services/kinesis/...` and the broader `... ./pkgs/persistence/...` (eks-only
failure as above), `go test -race -count=10 -run 'SubscribeToShard'
./services/kinesis/...`, `golangci-lint run ./services/kinesis/...` (0
issues, 0 new nolints -- one `gocognit` finding on
`handleSubscribeToShardHTTP` resolved by decomposition, one `mnd` finding
resolved with a named constant, all formatting findings resolved by
gofmt/goimports/golines) all green.

## 2026-09-19: goroutine-leak audit (gopherstack parity-sweep)

Added `leak_main_test.go` (goleak TestMain). `runChannelFlusher` and the
SubscribeToShard poll ticker already correctly stop on ctx cancellation
(wired to the janitor lifecycle context); no leak found.

## 2026-10-03 (gopherstack-uox6, value-semantics sweep)

Clean (ListShards filter types/timestamps, ListStreams, ListStreamConsumers). Recorded: ListTagsForStream `Limit` states no default in the SDK; the 10-tag default here is unverified against the service.

## 2026-10-04: in-process metric inventory (gopherstack-4m1qr)

Emits AWS/Kinesis (StreamName; docs.aws.amazon.com/streams/latest/dev/monitoring-with-cloudwatch.html) through pkgs/cwmetric: IncomingRecords/IncomingBytes, PutRecord.{Success,Bytes,Latency}, PutRecords.{Success,Records,Bytes,TotalRecords,SuccessfulRecords,FailedRecords,ThrottledRecords,Latency}, GetRecords.{Success,Records,Bytes,Latency,IteratorAgeMilliseconds}, and Read/WriteProvisionedThroughputExceeded when the FIS throughput fault fires. PutRecords reuses the internal putRecord so records are not double-counted. Points are folded per series per second into statistic sets (Sum/SampleCount/Min/Max exact, percentiles not preserved); metrics are off until wired. Verified by internal/app/service_metrics_test.go (typed SDK, ListMetrics + GetMetricStatistics).

## 2026-10-04 (reqfielddiff tier-1 pass)

PutRecord now reads SequenceNumberForOrdering and rejects a malformed value (not "0" or 1-129 digits without a leading zero) with InvalidArgumentException. The documented guarantee (strictly increasing numbers when chaining the previous sequence number) already holds by construction because shard sequence numbers only increase; a well-formed value above the shard's next number is accepted and does not push the shard counter. Proof: `TestPutRecord_SequenceNumberForOrdering`.

## 2026-10-05 (zeroguard omitted-vs-zero audit)

Tool false positives (cmd/zeroguard): required path/identifier members (Name, *Id, *Arn), Put* operations that replace the whole resource (PutRule, PutPermission, PutResourcePolicy, PutCodeBinding), and PatchOperations-based Update* ops.

## 2026-10-11 deep realism pass

- Shard `SequenceNumberRange` was `"0"` for empty or freshly split shards and shifted as the ring evicted records. Start/end are now derived from the shard's open/close time in the record sequence-number layout, so children start at a real number and closed parents end after their last record. Proof: `TestShardSequenceNumberRanges`.
- Probed and found correct: split ordering and child shards, stream-exists waiter, PutRecord routing, ListShards filters.

## 2026-10-11 pagination tokens and local inspection (gopherstack-cefu7.39)

- ListShards and ListStreamConsumers `NextToken` are opaque (stream identity, cursor, issue time) and expire after 300 s with `ExpiredNextTokenException` (api_op_ListShards.go, api_op_ListStreamConsumers.go: "Tokens expire after 300 seconds"). A malformed token or one issued for a deleted-and-recreated stream is `InvalidArgumentException`.
- ListShards: `NextToken` with `StreamName`, `StreamARN`, `StreamCreationTimestamp`, `ExclusiveStartShardId` or `ShardFilter` is `InvalidArgumentException` (was `ValidationException`, which is not in ListShards' modeled error set). `MaxResults` outside 1..10000 is `InvalidArgumentException`; 1001..10000 is clamped to the documented 1000 page cap.
- ListStreams `NextToken` has no documented expiry or semantics in the pinned SDK, so it stays a plain last-name cursor. SubscribeToShard has no pagination token.
- Emulator-only read-only inspection API (not an AWS API; registered on the Echo router via `RegisterInspectionRoutes`, `?region=` overrides the request region):
  - `GET /_gopherstack/kinesis/streams/<name>/shards`: every shard (open and closed) with hash range, sequence range, parent/adjacent parent, child shard ids, retained record count.
  - `GET /_gopherstack/kinesis/streams/<name>/shards/<shardId>/records?from=<seq>&limit=N`: retained records at or after `from` without a shard iterator; `limit` defaults to 100, capped at 1000; nothing is consumed.
  - `GET /_gopherstack/kinesis/consumers/<consumer-arn>`: consumer status plus the SubscribeToShard streams currently open (shard, starting position type, start and expiry).

## Primary-source checks (2026-11-13)
- kinesis: channel ARN is arn:aws:kinesis:<region>:<account>:channel/<id> per API_ChannelSummary and data-delivery-s3-describe (fixed: was the channel name); the default key template matches data-delivery-s3-key-template; the guide states a unique suffix is appended to every key.

## Emulator choices where the vendor is silent

- Channel S3 delivery: the unique-suffix position in the object key, the delivered byte layout per record format and compression, and the dead-letter JSON schema and default error prefix are not published (data-delivery-s3-about, data-delivery-s3-key-template and the SDK checked); the emulator picks one layout and keeps it stable.
