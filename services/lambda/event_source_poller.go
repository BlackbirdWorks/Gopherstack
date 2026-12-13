package lambda

import (
	"context"
	"encoding/base64"
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	arnpkg "github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"

	"github.com/blackbirdworks/gopherstack/pkgs/lockmetrics"
	"github.com/blackbirdworks/gopherstack/pkgs/logger"
	"github.com/blackbirdworks/gopherstack/pkgs/shardlineage"
)

const (
	// arnKinesisPartCount is the number of colon-separated parts in a Kinesis ARN.
	arnKinesisPartCount = 6
	// millisToSeconds converts Unix milliseconds to a float64 second timestamp.
	millisToSeconds = 1000.0
)

// DynamoDBStreamRecord is a single record from a DynamoDB stream.
// The image fields use DynamoDB JSON wire format (e.g. {"pk": {"S": "value"}}).
type DynamoDBStreamRecord struct {
	NewImage                    map[string]any
	OldImage                    map[string]any
	Keys                        map[string]any
	EventID                     string
	EventName                   string // INSERT, MODIFY, or REMOVE
	SequenceNumber              string
	StreamViewType              string
	ApproximateCreationDateTime float64 // Unix epoch seconds
	SizeBytes                   int64
}

// DynamoDBStreamsReader reads records from a DynamoDB stream.
// It is implemented by the DynamoDB backend adapter in the CLI wiring layer.
type DynamoDBStreamsReader interface {
	// DescribeStreamShards returns the ordered list of shard IDs for the stream.
	// streamARN is the full DynamoDB stream ARN.
	DescribeStreamShards(streamARN string) ([]string, error)
	// GetStreamShardIterator returns an iterator for a specific shard of the stream.
	// streamARN is the full DynamoDB stream ARN, shardID is the shard identifier,
	// and iteratorType is TRIM_HORIZON or LATEST.
	GetStreamShardIterator(streamARN, shardID, iteratorType string) (string, error)
	// GetStreamRecords reads up to limit records from the given iterator.
	GetStreamRecords(iteratorToken string, limit int) ([]DynamoDBStreamRecord, string, error)
}

// DynamoDBShardLineageReader is an optional DynamoDBStreamsReader extension: parent shards are fully
// processed before their children, as a real event source mapping does.
type DynamoDBShardLineageReader interface {
	// StreamShardParents maps each shard ID of the stream to its parent shard ID (absent for roots).
	StreamShardParents(streamARN string) (map[string]string, error)
}

// KinesisShardLineageReader is an optional KinesisReader extension: parent shards are fully processed
// before their children. A merged child lists both parents.
type KinesisShardLineageReader interface {
	// KinesisShardParents maps each shard ID of the stream to its parent shard IDs (absent for roots).
	KinesisShardParents(streamARN string) (map[string][]string, error)
}

// KinesisReader is the interface for reading Kinesis records.
// It is implemented by the kinesis backend. streamARN is the full Kinesis
// stream ARN (not just the bare name): a stream is region-scoped, and the
// ARN is the only place the target region lives at this call boundary.
type KinesisReader interface {
	// GetShardIDs returns the shard IDs for the given stream.
	GetShardIDs(streamARN string) ([]string, error)
	// GetShardIterator returns an iterator token for a shard.
	GetShardIterator(streamARN, shardID, iteratorType, startingSeqNum string) (string, error)
	// GetRecords reads up to limit records from the given iterator, returning records and next iterator.
	GetRecords(iteratorToken string, limit int) ([]KinesisRecord, string, error)
}

// KinesisRecord is a single record from a Kinesis shard.
type KinesisRecord struct {
	ArrivalTime    time.Time
	PartitionKey   string
	SequenceNumber string
	Data           []byte
}

// SQSMessage is a single SQS message delivered to a Lambda function via ESM.
type SQSMessage struct {
	Attributes             map[string]string
	MessageAttributes      map[string]SQSMessageAttribute
	MessageID              string
	ReceiptHandle          string
	Body                   string
	MD5OfBody              string
	MD5OfMessageAttributes string
	// SentTimestampMillis is the SQS SentTimestamp in Unix milliseconds, used to
	// enforce MaximumRecordAgeInSeconds. Zero means unknown (never expired).
	SentTimestampMillis int64
}

// SQSMessageAttribute is a user-supplied SQS message attribute delivered to the
// Lambda function in the event record's messageAttributes map.
type SQSMessageAttribute struct {
	DataType    string `json:"dataType"`
	StringValue string `json:"stringValue,omitempty"`
	BinaryValue []byte `json:"binaryValue,omitempty"`
}

// SQSReader is the interface for consuming SQS messages in the ESM poller.
// It is implemented by the SQS backend adapter in the CLI wiring layer.
type SQSReader interface {
	// ReceiveMessagesLocal pulls up to maxMessages from the queue identified by queueARN.
	ReceiveMessagesLocal(queueARN string, maxMessages int) ([]*SQSMessage, error)
	// DeleteMessagesLocal removes the messages identified by receiptHandles from the queue.
	DeleteMessagesLocal(queueARN string, receiptHandles []string) error
}

// EventSourcePoller polls Kinesis streams, SQS queues, and DynamoDB streams for
// new records and invokes Lambda functions for enabled event source mappings.
type EventSourcePoller struct {
	kinesisReader    KinesisReader
	sqsReader        SQSReader
	ddbStreamsReader DynamoDBStreamsReader
	mskResolver      MSKBrokerResolver
	mqResolver       MQBrokerResolver
	mqSecrets        MQSecretResolver
	lambdaBackend    *InMemoryBackend
	shardIterators   map[string]string
	// finishedShards holds ESM:shard keys whose GetRecords returned no next iterator (closed and drained).
	finishedShards map[string]struct{}
	streamPending  map[string][]*streamBatch
	streamBuffers  map[string]*streamBuffer
	streamWindows  map[string]*tumblingWindow
	// clock overrides time.Now for stream batching windows and tumbling windows in tests.
	clock func() time.Time
	// sqsBatchBuffers holds partial SQS batches per mapping UUID while the
	// MaximumBatchingWindow has not yet elapsed. Keyed by ESM UUID.
	sqsBatchBuffers map[string]*sqsBatchBuffer
	sqsFleets       map[string]*sqsFleet
	mu              *lockmetrics.RWMutex
	// notifyC allows callers to trigger an immediate poll without waiting for the next tick.
	notifyC chan struct{}
	// sqsInvoker is an optional override for the Lambda invocation step used
	// when processing SQS messages. When nil the real InMemoryBackend is used.
	// Returns the raw invocation response body (may be nil) and any error.
	// Intended for use in unit tests only.
	sqsInvoker func(ctx context.Context, fnName string) ([]byte, error)
	// ddbInvoker is an optional override for the Lambda invocation step used
	// when processing DynamoDB stream records. When nil the real InMemoryBackend is used.
	// Intended for use in unit tests only.
	ddbInvoker func(ctx context.Context, fnName string, payload []byte) error
	// cancelSignal is an optional channel that is closed when the poller's context is cancelled.
	// Used only in tests to detect lifecycle shutdown.
	cancelSignal chan struct{}
	// kafkaInvoker overrides the Kafka batch invocation in unit tests.
	kafkaInvoker func(ctx context.Context, fnName string, payload []byte) error
	// streamInvoker overrides the Kinesis/DynamoDB batch invocation in unit tests.
	streamInvoker func(ctx context.Context, fnName string, payload []byte) invokeOutcome
	// kafkaFactory overrides the Kafka consumer constructor in unit tests.
	kafkaFactory kafkaConsumerFactory
	// mqFactory overrides the Amazon MQ consumer constructor in unit tests.
	mqFactory        mqConsumerFactory
	mqWorkers        map[string]*mqWorker
	kafkaWorkers     map[string]*kafkaWorker
	kafkaUnsupported map[string]struct{}
	// stopped is closed when run exits; nil until Start.
	stopped chan struct{}
	kafkaWG sync.WaitGroup
}

// NewEventSourcePoller creates a new EventSourcePoller.
func NewEventSourcePoller(
	lambdaBackend *InMemoryBackend,
	kinesisReader KinesisReader,
) *EventSourcePoller {
	return &EventSourcePoller{
		lambdaBackend:    lambdaBackend,
		kinesisReader:    kinesisReader,
		shardIterators:   make(map[string]string),
		finishedShards:   make(map[string]struct{}),
		streamPending:    make(map[string][]*streamBatch),
		streamBuffers:    make(map[string]*streamBuffer),
		streamWindows:    make(map[string]*tumblingWindow),
		sqsBatchBuffers:  make(map[string]*sqsBatchBuffer),
		sqsFleets:        make(map[string]*sqsFleet),
		kafkaWorkers:     make(map[string]*kafkaWorker),
		mqWorkers:        make(map[string]*mqWorker),
		kafkaUnsupported: make(map[string]struct{}),
		mu:               lockmetrics.New("lambda.esm"),
		notifyC:          make(chan struct{}, 1),
	}
}

// Notify triggers an immediate poll cycle without waiting for the next tick.
// It is safe to call concurrently. If a notification is already pending, this is a no-op.
func (p *EventSourcePoller) Notify() {
	select {
	case p.notifyC <- struct{}{}:
	default:
	}
}

// SetSQSReader sets the SQS reader used to poll SQS queues for ESM delivery.
func (p *EventSourcePoller) SetSQSReader(r SQSReader) {
	p.mu.Lock("SetSQSReader")
	defer p.mu.Unlock()

	p.sqsReader = r
}

// MSKBrokerResolver resolves an MSK cluster ARN to its reachable bootstrap brokers.
// It returns nothing for metadata-only clusters and for brokers that are not up yet.
type MSKBrokerResolver interface {
	BootstrapServers(clusterARN string) []string
}

// MSKConnection is how the poller dials an MSK cluster that is not plaintext.
// RootCAPEM enables TLS; a username and password select SASL/SCRAM-SHA-512; IAM selects AWS_MSK_IAM and MutualTLS
// a client certificate.
type MSKConnection struct {
	Username  string
	Password  string
	IAMRegion string
	Brokers   []string
	RootCAPEM []byte
	// IAM selects AWS_MSK_IAM with the function's execution role; MutualTLS needs the mapping's
	// CLIENT_CERTIFICATE_TLS_AUTH secret.
	IAM       bool
	MutualTLS bool
}

// MSKConnectionResolver is implemented by an MSKBrokerResolver that can reach TLS and SASL/SCRAM clusters.
// access carries the mapping's SourceAccessConfigurations (SASL_SCRAM_512_AUTH names the credential secret).
type MSKConnectionResolver interface {
	MSKConnection(ctx context.Context, clusterARN string, access []SourceAccessConfiguration) (MSKConnection, bool)
}

// SetMSKBrokerResolver sets the resolver used to poll MSK event sources.
func (p *EventSourcePoller) SetMSKBrokerResolver(r MSKBrokerResolver) {
	p.mu.Lock("SetMSKBrokerResolver")
	defer p.mu.Unlock()

	p.mskResolver = r
}

func (p *EventSourcePoller) mskConnection(
	ctx context.Context, clusterARN string, access []SourceAccessConfiguration,
) (MSKConnection, bool) {
	p.mu.RLock("mskConnection")
	r := p.mskResolver
	p.mu.RUnlock()

	cr, ok := r.(MSKConnectionResolver)
	if !ok {
		return MSKConnection{}, false
	}

	return cr.MSKConnection(ctx, clusterARN, access)
}

func (p *EventSourcePoller) mskBrokers(clusterARN string) []string {
	p.mu.RLock("mskBrokers")
	r := p.mskResolver
	p.mu.RUnlock()

	if r == nil {
		return nil
	}

	return r.BootstrapServers(clusterARN)
}

// SetDynamoDBStreamsReader sets the DynamoDB Streams reader used to poll DynamoDB
// streams for ESM delivery.
func (p *EventSourcePoller) SetDynamoDBStreamsReader(r DynamoDBStreamsReader) {
	p.mu.Lock("SetDynamoDBStreamsReader")
	defer p.mu.Unlock()

	p.ddbStreamsReader = r
}

// getDDBStreamsReader returns the DynamoDB Streams reader under a read lock.
func (p *EventSourcePoller) getDDBStreamsReader() DynamoDBStreamsReader {
	p.mu.RLock("getDDBStreamsReader")
	defer p.mu.RUnlock()

	return p.ddbStreamsReader
}

const (
	// defaultPollInterval is how often the poller ticks to check for new records.
	defaultPollInterval = 1 * time.Second
	// maxBackoffInterval is the maximum idle-backoff interval when no enabled mappings exist.
	maxBackoffInterval = 16 * time.Second
)

// Start runs the event source poller as a background goroutine.
// It returns immediately; the goroutine stops when ctx is cancelled.
func (p *EventSourcePoller) Start(ctx context.Context) {
	stopped := make(chan struct{})

	p.mu.Lock("Start")
	p.stopped = stopped
	p.mu.Unlock()

	go p.run(ctx, stopped)
}

func (p *EventSourcePoller) run(ctx context.Context, stopped chan struct{}) {
	interval := defaultPollInterval
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	defer close(stopped)
	defer p.stopAllKafka()
	defer func() {
		if p.cancelSignal != nil {
			close(p.cancelSignal)
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return
		case <-p.notifyC:
			// Received explicit notification; reset to default interval and poll immediately.
			interval = defaultPollInterval
			ticker.Reset(interval)
			p.poll(ctx)
		case <-ticker.C:
			interval = p.pollAndBackoff(ctx, interval, ticker)
		}
	}
}

// pollAndBackoff runs a single poll cycle and adjusts the ticker interval based
// on whether any enabled mappings were found. It returns the new interval.
func (p *EventSourcePoller) pollAndBackoff(
	ctx context.Context,
	interval time.Duration,
	ticker *time.Ticker,
) time.Duration {
	enabled := p.poll(ctx)
	if enabled > 0 {
		if interval != defaultPollInterval {
			interval = defaultPollInterval
			ticker.Reset(interval)
		}

		return interval
	}

	// No enabled mappings; apply exponential backoff up to maxBackoffInterval.
	if interval < maxBackoffInterval {
		interval *= 2
		if interval > maxBackoffInterval {
			interval = maxBackoffInterval
		}

		ticker.Reset(interval)
	}

	return interval
}

// poll iterates over all enabled event source mappings and processes new records.
// It returns the number of enabled mappings found.
func (p *EventSourcePoller) poll(ctx context.Context) int {
	mappings := p.lambdaBackend.ListEventSourceMappings("", "", "", 0).Data

	activeUUIDs := make(map[string]struct{}, len(mappings))
	enabledCount := 0

	for _, m := range mappings {
		activeUUIDs[m.UUID] = struct{}{}

		if m.State != ESMStateEnabled {
			continue
		}

		enabledCount++
		p.processOneMapping(ctx, m)
	}

	p.sweepStaleIterators(activeUUIDs)
	p.reconcileKafka(ctx, mappings)
	p.reconcileMQ(ctx, mappings)

	return enabledCount
}

// processOneMapping dispatches a single enabled event source mapping to the appropriate handler.
func (p *EventSourcePoller) processOneMapping(ctx context.Context, m *EventSourceMapping) {
	if m.EventSourceARN == "" || isUnsupportedBrokerARN(m.EventSourceARN) {
		return
	}

	if isSQSARN(m.EventSourceARN) {
		var sqsR SQSReader

		func() {
			p.mu.RLock("poll")
			defer p.mu.RUnlock()

			sqsR = p.sqsReader
		}()

		if sqsR != nil {
			p.processSQSMapping(ctx, m, sqsR)
		}

		return
	}

	if isDynamoDBStreamARN(m.EventSourceARN) {
		ddbR := p.getDDBStreamsReader()
		if ddbR != nil {
			p.processDynamoDBStreamMapping(ctx, m, ddbR)
		}

		return
	}

	if streamNameFromARN(m.EventSourceARN) == "" {
		return
	}

	// The full ARN (not just the extracted name) is threaded through to
	// kinesisReader: real AWS streams are region-scoped, and the ARN is the
	// only place the target region lives once StartingPosition polling
	// begins -- see cli.go's kinesisReaderAdapter (gopherstack-qowd).
	p.processMapping(ctx, m, m.EventSourceARN)
}

// sweepStaleIterators removes shard iterator entries for ESMs that no longer exist.
// This prevents unbounded map growth when ESMs are deleted.
func (p *EventSourcePoller) sweepStaleIterators(activeUUIDs map[string]struct{}) {
	p.mu.Lock("sweepStaleIterators")
	defer p.mu.Unlock()

	for key := range p.shardIterators {
		uuid, _, ok := strings.Cut(key, ":")
		if !ok {
			continue
		}

		if _, active := activeUUIDs[uuid]; !active {
			delete(p.shardIterators, key)
		}
	}

	p.sweepFinishedShards(activeUUIDs)

	for key := range p.streamPending {
		if _, active := activeUUIDs[p.shardKeyMapping(key)]; !active {
			delete(p.streamPending, key)
		}
	}

	for key := range p.streamBuffers {
		if _, active := activeUUIDs[p.shardKeyMapping(key)]; !active {
			delete(p.streamBuffers, key)
		}
	}

	for key := range p.streamWindows {
		if _, active := activeUUIDs[p.shardKeyMapping(key)]; !active {
			delete(p.streamWindows, key)
		}
	}

	for uuid := range p.sqsBatchBuffers {
		if _, active := activeUUIDs[uuid]; !active {
			delete(p.sqsBatchBuffers, uuid)
		}
	}

	for uuid := range p.sqsFleets {
		if _, active := activeUUIDs[uuid]; !active {
			delete(p.sqsFleets, uuid)
		}
	}
}

// sweepFinishedShards drops finished-shard keys of inactive ESMs. Caller holds p.mu.
func (p *EventSourcePoller) sweepFinishedShards(activeUUIDs map[string]struct{}) {
	for key := range p.finishedShards {
		if uuid, _, ok := strings.Cut(key, ":"); ok {
			if _, active := activeUUIDs[uuid]; !active {
				delete(p.finishedShards, key)
			}
		}
	}
}

// RemoveMapping removes any per-mapping poller state for the given ESM UUID.
func (p *EventSourcePoller) RemoveMapping(uuid string) {
	p.mu.Lock("RemoveMapping")
	defer p.mu.Unlock()

	for key := range p.shardIterators {
		mappingUUID, _, ok := strings.Cut(key, ":")
		if !ok || mappingUUID != uuid {
			continue
		}

		delete(p.shardIterators, key)
	}

	for key := range p.finishedShards {
		if mappingUUID, _, ok := strings.Cut(key, ":"); ok && mappingUUID == uuid {
			delete(p.finishedShards, key)
		}
	}

	for key := range p.streamPending {
		if p.shardKeyMapping(key) == uuid {
			delete(p.streamPending, key)
		}
	}

	for key := range p.streamBuffers {
		if p.shardKeyMapping(key) == uuid {
			delete(p.streamBuffers, key)
		}
	}

	for key := range p.streamWindows {
		if p.shardKeyMapping(key) == uuid {
			delete(p.streamWindows, key)
		}
	}

	delete(p.sqsBatchBuffers, uuid)
	delete(p.sqsFleets, uuid)
	p.stopKafkaWorker(uuid)
	p.stopMQWorker(uuid)
}

// WaitStopped blocks until the poller goroutine and its Kafka workers have exited.
func (p *EventSourcePoller) WaitStopped(ctx context.Context) {
	p.mu.RLock("WaitStopped")
	stopped := p.stopped
	p.mu.RUnlock()

	if stopped == nil {
		return
	}

	select {
	case <-stopped:
	case <-ctx.Done():
	}
}

// processMapping reads new records from all shards and invokes Lambda.
func (p *EventSourcePoller) processMapping(ctx context.Context, m *EventSourceMapping, streamARN string) {
	shardIDs, err := p.kinesisReader.GetShardIDs(streamARN)
	if err != nil {
		logger.Load(ctx).WarnContext(ctx, "event source poller: failed to get shard IDs",
			"stream", streamARN, "error", err)

		return
	}

	var parents map[string][]string

	if lr, ok := p.kinesisReader.(KinesisShardLineageReader); ok {
		if parents, err = lr.KinesisShardParents(streamARN); err != nil {
			logger.Load(ctx).WarnContext(ctx, "event source poller: failed to read Kinesis shard lineage",
				"stream", streamARN, "error", err)

			return
		}
	}

	listed := shardlineage.Listed(shardIDs)

	for _, shardID := range shardIDs {
		iterKey := m.UUID + ":" + shardID

		if p.shardFinished(iterKey) {
			p.resumePendingStream(ctx, m, streamShardRef{shardID: shardID, key: iterKey})

			continue
		}

		if !shardlineage.Ready(parents[shardID], listed, p.parentDone(m.UUID)) {
			continue
		}

		var (
			it     string
			exists bool
		)

		func() {
			p.mu.Lock("processMapping")
			defer p.mu.Unlock()

			it, exists = p.shardIterators[iterKey]
		}()

		if !exists {
			// Initialize iterator at starting position
			it, err = p.kinesisReader.GetShardIterator(streamARN, shardID, m.StartingPosition, "")
			if err != nil {
				logger.Load(ctx).WarnContext(ctx, "event source poller: failed to get shard iterator",
					"stream", streamARN, "shard", shardID, "error", err)

				continue
			}

			func() {
				p.mu.Lock("processMapping")
				defer p.mu.Unlock()

				p.shardIterators[iterKey] = it
			}()
		}

		ref := streamShardRef{shardID: shardID, key: iterKey}
		if p.resumePendingStream(ctx, m, ref) {
			continue
		}

		records, nextIt, readErr := p.kinesisReader.GetRecords(it, m.BatchSize)
		if readErr != nil {
			// Iterator may have expired; reset it
			func() {
				p.mu.Lock("processMapping")
				defer p.mu.Unlock()

				delete(p.shardIterators, iterKey)
			}()
			logger.Load(ctx).WarnContext(ctx, "event source poller: GetRecords failed, resetting iterator",
				"stream", streamARN, "shard", shardID, "error", readErr)

			continue
		}

		func() {
			p.mu.Lock("processMapping")
			defer p.mu.Unlock()

			p.storeNextIterator(iterKey, nextIt)
		}()

		p.esmCount(m, esmMetricPolled, len(records))

		if len(records) == 0 {
			p.settleStreamShard(ctx, m, ref)

			continue
		}

		p.invokeLambda(ctx, m, ref, records)
	}
}

// storeNextIterator records the shard's next iterator; an empty one means the shard is closed and
// drained, so it is finished and never polled again. Caller holds p.mu.
func (p *EventSourcePoller) storeNextIterator(iterKey, nextIt string) {
	if nextIt == "" {
		delete(p.shardIterators, iterKey)
		p.finishedShards[iterKey] = struct{}{}

		return
	}

	p.shardIterators[iterKey] = nextIt
}

func (p *EventSourcePoller) shardFinished(iterKey string) bool {
	p.mu.RLock("shardFinished")
	defer p.mu.RUnlock()

	_, ok := p.finishedShards[iterKey]

	return ok
}

func (p *EventSourcePoller) parentDone(mappingUUID string) func(string) bool {
	return func(shardID string) bool { return p.shardDone(mappingUUID + ":" + shardID) }
}

// shardDone reports a finished shard with no undelivered batches.
func (p *EventSourcePoller) shardDone(iterKey string) bool {
	return p.shardFinished(iterKey) && !p.shardBlocked(iterKey)
}

// invokeLambda formats the Kinesis records as a Lambda event and invokes the function.
func (p *EventSourcePoller) invokeLambda(
	ctx context.Context,
	m *EventSourceMapping,
	ref streamShardRef,
	records []KinesisRecord,
) {
	type kinesisRecord struct {
		KinesisSchemaVersion        string  `json:"kinesisSchemaVersion"`
		PartitionKey                string  `json:"partitionKey"`
		SequenceNumber              string  `json:"sequenceNumber"`
		Data                        string  `json:"data"`
		ApproximateArrivalTimestamp float64 `json:"approximateArrivalTimestamp"`
	}
	type lambdaRecord struct {
		EventSource       string        `json:"eventSource"`
		EventVersion      string        `json:"eventVersion"`
		EventID           string        `json:"eventID"`
		EventName         string        `json:"eventName"`
		InvokeIdentityArn string        `json:"invokeIdentityArn"`
		AWSRegion         string        `json:"awsRegion"`
		EventSourceARN    string        `json:"eventSourceARN"`
		Kinesis           kinesisRecord `json:"kinesis"`
	}
	events := make([]streamEvent, 0, len(records))

	for _, r := range records {
		if !eventFilterMatches(m.FilterCriteria, kinesisFilterView(r.PartitionKey, r.SequenceNumber, r.Data)) {
			continue
		}

		raw, err := json.Marshal(lambdaRecord{
			Kinesis: kinesisRecord{
				KinesisSchemaVersion:        "1.0",
				PartitionKey:                r.PartitionKey,
				SequenceNumber:              r.SequenceNumber,
				Data:                        base64.StdEncoding.EncodeToString(r.Data),
				ApproximateArrivalTimestamp: float64(r.ArrivalTime.UnixMilli()) / millisToSeconds,
			},
			EventSource:       "aws:kinesis",
			EventVersion:      "1.0",
			EventID:           fmt.Sprintf("%s:%s", ref.shardID, r.SequenceNumber),
			EventName:         "aws:kinesis:record",
			InvokeIdentityArn: m.FunctionARN,
			AWSRegion:         p.lambdaBackend.region,
			EventSourceARN:    m.EventSourceARN,
		}, jsonx.V1())
		if err != nil {
			logger.Load(ctx).WarnContext(ctx, "event source poller: failed to marshal event", "error", err)

			continue
		}

		events = append(events, streamEvent{
			arrival: r.ArrivalTime, seq: r.SequenceNumber, key: r.PartitionKey, raw: raw,
		})
	}

	p.esmFilteredMetric(m, len(records)-len(events))

	if len(events) == 0 {
		return
	}

	p.deliverStreamEvents(ctx, m, ref, events)
}

// streamNameFromARN extracts the stream name from a Kinesis ARN.
// Example: arn:aws:kinesis:us-east-1:000000000000:stream/my-stream → my-stream.
func streamNameFromARN(arn string) string {
	const prefix = "arn:aws:kinesis:"
	if len(arn) <= len(prefix) {
		return ""
	}

	// Format: arn:aws:kinesis:region:account:stream/name
	parts := strings.SplitN(arn, ":", arnKinesisPartCount)
	if len(parts) < arnKinesisPartCount {
		return ""
	}

	last := parts[arnKinesisPartCount-1]
	const streamPrefix = "stream/"
	if len(last) <= len(streamPrefix) {
		return ""
	}

	return last[len(streamPrefix):]
}

// functionNameFromARN extracts the bare function name from a Lambda ARN,
// stripping any trailing version/alias qualifier segment.
// Example: arn:aws:lambda:us-east-1:000000000000:function:my-func:PROD → my-func.
//
// Bug fix (parity-sweep-3): this used to SplitN on ":" with a fixed part
// count, which for a qualified ARN left the qualifier glued onto the name
// (e.g. "my-func:PROD") and broke every existence/lookup check that expects
// a bare function name (janitor health checks, tag lookups). It now
// delegates to functionNameAndQualifierFromARN and returns just the name;
// callers that need the qualifier (event delivery) use that helper directly.
func functionNameFromARN(arn string) string {
	name, _ := functionNameAndQualifierFromARN(arn)

	return name
}

// isSQSARN reports whether the given ARN identifies an SQS queue.
func isSQSARN(resourceARN string) bool {
	return arnpkg.HasService(resourceARN, "sqs")
}

// isDynamoDBStreamARN reports whether the given ARN identifies a DynamoDB stream.
func isDynamoDBStreamARN(resourceARN string) bool {
	return arnpkg.HasService(resourceARN, "dynamodb") && strings.Contains(resourceARN, "/stream/")
}

// processDynamoDBStreamMapping polls all shards of a DynamoDB stream and invokes Lambda.
// Shard IDs are discovered via DescribeStreamShards on each poll cycle; new shards are
// detected automatically. Records are batched per shard to preserve ordering guarantees.
func (p *EventSourcePoller) processDynamoDBStreamMapping(
	ctx context.Context,
	m *EventSourceMapping,
	reader DynamoDBStreamsReader,
) {
	shardIDs, err := reader.DescribeStreamShards(m.EventSourceARN)
	if err != nil {
		logger.Load(ctx).WarnContext(ctx, "event source poller: failed to describe DDB stream shards",
			"stream", m.EventSourceARN, "error", err)

		return
	}

	if len(shardIDs) == 0 {
		// No shards yet (stream may be initialising); nothing to poll.
		return
	}

	var parents map[string]string

	if lr, ok := reader.(DynamoDBShardLineageReader); ok {
		var perr error

		if parents, perr = lr.StreamShardParents(m.EventSourceARN); perr != nil {
			logger.Load(ctx).WarnContext(ctx, "event source poller: failed to read DDB shard lineage",
				"stream", m.EventSourceARN, "error", perr)

			return
		}
	}

	listed := shardlineage.Listed(shardIDs)

	for _, shardID := range shardIDs {
		if parent, ok := parents[shardID]; ok &&
			!shardlineage.Ready([]string{parent}, listed, p.parentDone(m.UUID)) {
			continue
		}

		p.processDDBShard(ctx, m, reader, shardID)
	}
}

// processDDBShard polls a single DynamoDB stream shard and invokes Lambda with any records.
func (p *EventSourcePoller) processDDBShard(
	ctx context.Context,
	m *EventSourceMapping,
	reader DynamoDBStreamsReader,
	shardID string,
) {
	iterKey := m.UUID + ":" + shardID

	if p.resumePendingStream(ctx, m, streamShardRef{shardID: shardID, key: iterKey, ddb: true}) ||
		p.shardFinished(iterKey) {
		return
	}

	var (
		it     string
		exists bool
	)

	func() {
		p.mu.RLock("processDDBShard.read")
		defer p.mu.RUnlock()

		it, exists = p.shardIterators[iterKey]
	}()

	var err error

	if !exists {
		it, err = reader.GetStreamShardIterator(m.EventSourceARN, shardID, m.StartingPosition)
		if err != nil {
			logger.Load(ctx).WarnContext(ctx, "event source poller: failed to get DDB shard iterator",
				"stream", m.EventSourceARN, "shard", shardID, "error", err)

			return
		}

		func() {
			p.mu.Lock("processDDBShard.initIter")
			defer p.mu.Unlock()

			p.shardIterators[iterKey] = it
		}()
	}

	records, nextIt, readErr := reader.GetStreamRecords(it, m.BatchSize)
	if readErr != nil {
		func() {
			p.mu.Lock("processDDBShard.resetIter")
			defer p.mu.Unlock()

			delete(p.shardIterators, iterKey)
		}()
		logger.Load(ctx).WarnContext(ctx, "event source poller: DDB GetStreamRecords failed, resetting iterator",
			"stream", m.EventSourceARN, "shard", shardID, "error", readErr)

		return
	}

	func() {
		p.mu.Lock("processDDBShard.advanceIter")
		defer p.mu.Unlock()

		p.storeNextIterator(iterKey, nextIt)
	}()

	p.esmCount(m, esmMetricPolled, len(records))

	ref := streamShardRef{shardID: shardID, key: iterKey, ddb: true}

	if len(records) == 0 {
		p.settleStreamShard(ctx, m, ref)

		return
	}

	p.invokeLambdaForDDB(ctx, m, ref, records)
}

// invokeLambdaForDDB formats DynamoDB stream records as a Lambda event and invokes the function.
func (p *EventSourcePoller) invokeLambdaForDDB(
	ctx context.Context,
	m *EventSourceMapping,
	ref streamShardRef,
	records []DynamoDBStreamRecord,
) {
	type ddbStreamRecord struct {
		Keys                        map[string]any `json:"Keys,omitempty"`
		NewImage                    map[string]any `json:"NewImage,omitempty"`
		OldImage                    map[string]any `json:"OldImage,omitempty"`
		SequenceNumber              string         `json:"SequenceNumber"`
		StreamViewType              string         `json:"StreamViewType,omitempty"`
		ApproximateCreationDateTime float64        `json:"ApproximateCreationDateTime,omitempty"`
		SizeBytes                   int64          `json:"SizeBytes,omitempty"`
	}
	type lambdaRecord struct {
		EventID        string          `json:"eventID"`
		EventName      string          `json:"eventName"`
		EventVersion   string          `json:"eventVersion"`
		EventSource    string          `json:"eventSource"`
		AWSRegion      string          `json:"awsRegion"`
		EventSourceARN string          `json:"eventSourceARN"`
		Dynamodb       ddbStreamRecord `json:"dynamodb"`
	}
	events := make([]streamEvent, 0, len(records))

	for _, r := range records {
		if !eventFilterMatches(m.FilterCriteria, dynamoDBFilterView(r.EventName, r.NewImage, r.OldImage, r.Keys)) {
			continue
		}

		raw, err := json.Marshal(lambdaRecord{
			EventID:        r.EventID,
			EventName:      r.EventName,
			EventVersion:   "1.1",
			EventSource:    "aws:dynamodb",
			AWSRegion:      p.lambdaBackend.region,
			EventSourceARN: m.EventSourceARN,
			Dynamodb: ddbStreamRecord{
				SequenceNumber:              r.SequenceNumber,
				ApproximateCreationDateTime: r.ApproximateCreationDateTime,
				StreamViewType:              r.StreamViewType,
				SizeBytes:                   r.SizeBytes,
				Keys:                        r.Keys,
				NewImage:                    r.NewImage,
				OldImage:                    r.OldImage,
			},
		}, jsonx.V1())
		if err != nil {
			logger.Load(ctx).WarnContext(ctx, "event source poller: failed to marshal DDB event", "error", err)

			continue
		}

		sec := int64(r.ApproximateCreationDateTime)
		arrival := time.Unix(sec, int64((r.ApproximateCreationDateTime-float64(sec))*float64(time.Second)))
		if r.ApproximateCreationDateTime == 0 {
			arrival = time.Time{}
		}

		keyJSON, _ := json.Marshal(r.Keys, jsonx.V1())
		events = append(events, streamEvent{arrival: arrival, seq: r.SequenceNumber, key: string(keyJSON), raw: raw})
	}

	p.esmFilteredMetric(m, len(records)-len(events))

	if len(events) == 0 {
		return
	}

	p.deliverStreamEvents(ctx, m, ref, events)
}

// resumePendingStream flushes due buffers and retries the shard's pending batches; it reports whether the shard is
// still blocked.
func (p *EventSourcePoller) resumePendingStream(ctx context.Context, m *EventSourceMapping, ref streamShardRef) bool {
	p.flushStreamShard(ctx, m, ref, false)

	return p.shardBlocked(ref.key)
}

// processSQSMapping polls an SQS queue, invokes Lambda with the messages, and
// deletes messages that were successfully processed. When ReportBatchItemFailures
// is in the ESM's FunctionResponseTypes and the invocation response contains a
// batchItemFailures list, only messages NOT in that list are deleted; the failed
// ones remain in the queue and become visible again after their visibility timeout.
func (p *EventSourcePoller) processSQSBatch(ctx context.Context, m *EventSourceMapping, reader SQSReader) int {
	msgs, err := receiveSQSMessages(reader, m.EventSourceARN, m.BatchSize)
	if err != nil {
		logger.Load(ctx).WarnContext(ctx, "esm sqs: failed to receive messages",
			"queue", m.EventSourceARN, "error", err)

		return 0
	}

	log := logger.Load(ctx)
	p.esmCount(m, esmMetricPolled, len(msgs))

	// Enforce MaximumRecordAgeInSeconds: messages older than the limit are dropped
	// (deleted) instead of invoked, matching AWS's record-age expiry.
	kept, expired := splitByRecordAge(msgs, m.MaximumRecordAgeInSeconds)
	if len(expired) > 0 {
		if delErr := reader.DeleteMessagesLocal(m.EventSourceARN, receiptHandles(expired)); delErr != nil {
			log.WarnContext(ctx, "esm sqs: failed to delete expired messages", "error", delErr)
		}
	}

	// Apply FilterCriteria: records that match no filter are discarded (deleted)
	// without invoking the function, exactly as AWS drops filtered-out records.
	matched, filtered := splitByFilter(m.FilterCriteria, kept)
	p.esmFilteredMetric(m, len(filtered))
	if len(filtered) > 0 {
		if delErr := reader.DeleteMessagesLocal(m.EventSourceARN, receiptHandles(filtered)); delErr != nil {
			log.WarnContext(ctx, "esm sqs: failed to delete filtered messages", "error", delErr)
		}
	}

	// Honor MaximumBatchingWindowInSeconds: buffer partial batches until the batch
	// fills or the window elapses before invoking.
	batch, flush := p.accumulateSQSBatch(m, matched)
	if !flush || len(batch) == 0 {
		return len(msgs)
	}

	toDelete := p.deliverSQSBatch(ctx, m, batch)
	if len(toDelete) == 0 {
		return len(msgs)
	}

	deleted := len(toDelete)

	if delErr := reader.DeleteMessagesLocal(m.EventSourceARN, toDelete); delErr != nil {
		deleted = 0

		log.WarnContext(ctx, "esm sqs: failed to delete messages",
			"queue", m.EventSourceARN, "error", delErr)
	}

	p.esmCount(m, esmMetricDeleted, deleted)

	return len(msgs)
}

// sqsReceiveLimit is SQS's per-call MaxNumberOfMessages ceiling.
const sqsReceiveLimit = 10

// receiveSQSMessages gathers up to want messages, issuing ReceiveMessage calls of at most
// sqsReceiveLimit each, since SQS rejects larger MaxNumberOfMessages.
func receiveSQSMessages(reader SQSReader, queueARN string, want int) ([]*SQSMessage, error) {
	var all []*SQSMessage

	for len(all) < want {
		n := min(sqsReceiveLimit, want-len(all))

		msgs, err := reader.ReceiveMessagesLocal(queueARN, n)
		if err != nil {
			if len(all) > 0 {
				return all, nil
			}

			return nil, err
		}

		all = append(all, msgs...)

		if len(msgs) < n {
			break
		}
	}

	return all, nil
}

// deliverSQSBatch invokes the function for a batch of SQS messages, honoring
// BisectBatchOnFunctionError. It returns the receipt handles that should be
// deleted from the queue.
func (p *EventSourcePoller) deliverSQSBatch(
	ctx context.Context,
	m *EventSourceMapping,
	batch []*SQSMessage,
) []string {
	toDelete, invErr := p.invokeLambdaForSQS(ctx, m, batch)
	if invErr == nil {
		return toDelete
	}

	log := logger.Load(ctx)

	// BisectBatchOnFunctionError: on a whole-batch function error, split the batch
	// in half and retry each half so a single poison message does not fail the
	// entire batch. Batches of one that still fail are left for redelivery.
	if m.BisectBatchOnFunctionError && len(batch) > 1 {
		const bisectParts = 2

		mid := len(batch) / bisectParts
		left := p.deliverSQSBatch(ctx, m, batch[:mid])
		right := p.deliverSQSBatch(ctx, m, batch[mid:])

		return append(left, right...)
	}

	log.WarnContext(ctx, "esm sqs: Lambda invocation failed",
		"function", m.FunctionARN, "error", invErr)

	return nil
}

// sqsEventRecord is a single record in the SQS event payload delivered to Lambda.
type sqsEventRecord struct {
	Attributes             map[string]string              `json:"attributes,omitempty"`
	MessageAttributes      map[string]SQSMessageAttribute `json:"messageAttributes"`
	MessageID              string                         `json:"messageId"`
	ReceiptHandle          string                         `json:"receiptHandle"`
	Body                   string                         `json:"body"`
	MD5OfBody              string                         `json:"md5OfBody"`
	MD5OfMessageAttributes string                         `json:"md5OfMessageAttributes,omitempty"`
	EventSource            string                         `json:"eventSource"`
	EventSourceARN         string                         `json:"eventSourceARN"`
	AWSRegion              string                         `json:"awsRegion"`
}

// buildSQSEventPayload marshals a batch of SQS messages into the Lambda SQS event
// payload. Each record includes the user message attributes and their MD5, and
// carries the supplied region (derived from the queue ARN).
func buildSQSEventPayload(region, esmARN string, msgs []*SQSMessage) ([]byte, error) {
	type sqsEvent struct {
		Records []sqsEventRecord `json:"Records"`
	}

	records := make([]sqsEventRecord, len(msgs))

	for i, msg := range msgs {
		msgAttrs := msg.MessageAttributes
		if msgAttrs == nil {
			// AWS always emits messageAttributes as an object (empty when none).
			msgAttrs = map[string]SQSMessageAttribute{}
		}

		records[i] = sqsEventRecord{
			MessageID:              msg.MessageID,
			ReceiptHandle:          msg.ReceiptHandle,
			Body:                   msg.Body,
			Attributes:             msg.Attributes,
			MessageAttributes:      msgAttrs,
			MD5OfBody:              msg.MD5OfBody,
			MD5OfMessageAttributes: msg.MD5OfMessageAttributes,
			EventSource:            "aws:sqs",
			EventSourceARN:         esmARN,
			AWSRegion:              region,
		}
	}

	payload, err := json.Marshal(sqsEvent{Records: records}, jsonx.V1())
	if err != nil {
		return nil, fmt.Errorf("marshal sqs event: %w", err)
	}

	return payload, nil
}

// batchItemFailures is the structure returned by a Lambda function when
// FunctionResponseTypes includes ReportBatchItemFailures.
type batchItemFailures struct {
	BatchItemFailures []struct {
		ItemIdentifier string `json:"itemIdentifier"`
	} `json:"batchItemFailures"`
}

// invokeLambdaForSQS formats SQS messages as a Lambda SQS event and invokes the function.
// It returns the receipt handles of messages that should be deleted from the queue.
// When ReportBatchItemFailures is in m.FunctionResponseTypes and the response body
// contains a batchItemFailures list, only handles NOT in that list are returned.
func (p *EventSourcePoller) invokeLambdaForSQS(
	ctx context.Context,
	m *EventSourceMapping,
	msgs []*SQSMessage,
) ([]string, error) {
	// SQS event records carry the ARN's region, not the backend default region.
	region := sqsRegionFromARN(m.EventSourceARN)
	if region == "" {
		region = p.lambdaBackend.region
	}

	payload, err := buildSQSEventPayload(region, m.EventSourceARN, msgs)
	if err != nil {
		return nil, err
	}

	fnName, qualifier := functionNameAndQualifierFromARN(m.FunctionARN)
	if fnName == "" {
		fnName = m.FunctionARN
	}

	reportFailures := slices.Contains(m.FunctionResponseTypes, "ReportBatchItemFailures")

	var (
		respBody  []byte
		invokeErr error
	)

	sctx, span := startESMSpan(ctx, m.FunctionARN, m.EventSourceARN)

	if p.sqsInvoker != nil {
		respBody, invokeErr = p.sqsInvoker(sctx, fnName)
	} else {
		respBody, invokeErr = p.invokeESMFunctionSync(sctx, fnName, qualifier, payload)
	}

	span.FinishErr(invokeErr)

	if invokeErr != nil {
		p.esmInvokeMetrics(m, len(msgs), len(msgs))

		return nil, invokeErr
	}

	logger.Load(ctx).DebugContext(ctx, "esm sqs: invoked Lambda",
		"function", fnName, "messages", len(msgs))

	// Apply partial-batch failure filtering when enabled.
	if handles := filterByBatchItemFailures(reportFailures, respBody, msgs); handles != nil {
		p.esmInvokeMetrics(m, len(msgs), len(msgs)-len(handles))

		return handles, nil
	}

	p.esmInvokeMetrics(m, len(msgs), 0)

	// Default: delete all delivered messages.
	allHandles := make([]string, len(msgs))
	for i, msg := range msgs {
		allHandles[i] = msg.ReceiptHandle
	}

	return allHandles, nil
}

// filterByBatchItemFailures parses the ReportBatchItemFailures response and returns
// receipt handles for messages that succeeded. Returns nil if filtering is not applicable.
func filterByBatchItemFailures(reportFailures bool, respBody []byte, msgs []*SQSMessage) []string {
	if !reportFailures || len(respBody) == 0 {
		return nil
	}

	var failures batchItemFailures
	if jsonErr := json.Unmarshal(
		respBody,
		&failures,
		jsonx.V1(),
	); jsonErr != nil ||
		len(failures.BatchItemFailures) == 0 {
		return nil
	}

	failedIDs := make(map[string]struct{}, len(failures.BatchItemFailures))
	for _, f := range failures.BatchItemFailures {
		failedIDs[f.ItemIdentifier] = struct{}{}
	}

	toDelete := make([]string, 0, len(msgs))
	for _, msg := range msgs {
		if _, failed := failedIDs[msg.MessageID]; !failed {
			toDelete = append(toDelete, msg.ReceiptHandle)
		}
	}

	return toDelete
}

// esmFilteredMetric reports FilteredOutEventCount only for mappings that carry filter criteria.
func (p *EventSourcePoller) esmFilteredMetric(m *EventSourceMapping, n int) {
	if m.FilterCriteria != nil && len(m.FilterCriteria.Filters) > 0 {
		p.esmCount(m, esmMetricFilteredOut, n)
	}
}
