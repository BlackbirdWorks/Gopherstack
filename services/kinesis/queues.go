package kinesis

import (
	"context"
	"maps"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
	"github.com/blackbirdworks/gopherstack/pkgs/page"
)

const (
	queueStatusCreating = "CREATING"
	queueStatusActive   = "ACTIVE"
	queueStatusUpdating = "UPDATING"
	queueStatusDeleting = "DELETING"

	deadLetterBuiltIn = "BUILT_IN"
	deadLetterNone    = "NONE"

	startLatest      = "LATEST"
	startTrimHorizon = "TRIM_HORIZON"
	startAtTimestamp = "AT_TIMESTAMP"

	defaultQueueVisibilityTimeout = 30
	maxQueueVisibilityTimeout     = 43200
	defaultQueueMaxReceiveCount   = 6
	defaultListQueuesPage         = 100
)

var queueNameRe = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,128}$`)

// Queue is a delivery queue over one data stream. Items holds every record the
// queue has taken in and not yet acknowledged; Cursors is, per shard, the last
// sequence number taken in.
type Queue struct {
	CreatedAt       time.Time         `json:"createdAt"`
	ReadyAt         time.Time         `json:"readyAt"`
	StartTimestamp  time.Time         `json:"startTimestamp"`
	StreamCreatedAt time.Time         `json:"streamCreatedAt"`
	Tags            map[string]string `json:"tags,omitempty"`
	Cursors         map[string]string `json:"cursors,omitempty"`
	ARN             string            `json:"arn"`
	Name            string            `json:"name"`
	Region          string            `json:"region"`
	Status          string            `json:"status"`
	StreamARN       string            `json:"streamARN"`
	StartType       string            `json:"startType"`
	DeadLetterType  string            `json:"deadLetterType"`
	Items           []*QueueItem      `json:"items,omitempty"`
	VisibilityTO    int               `json:"visibilityTimeoutSeconds"`
	MaxReceiveCount int               `json:"maxReceiveCount,omitempty"`
}

// QueueItem is one stream record held by a queue and its delivery state.
type QueueItem struct {
	ArrivalAt      time.Time `json:"arrivalAt"`
	FirstReceiveAt time.Time `json:"firstReceiveAt"`
	VisibleAt      time.Time `json:"visibleAt"`
	RecordID       string    `json:"recordId"`
	ShardID        string    `json:"shardId"`
	PartitionKey   string    `json:"partitionKey"`
	ReceiptHandle  string    `json:"receiptHandle,omitempty"`
	Data           []byte    `json:"data"`
	ReceiveCount   int       `json:"receiveCount"`
	DeadLetter     bool      `json:"deadLetter,omitempty"`
}

// QueueDeadLetterInput is a request's DeadLetterConfiguration.
type QueueDeadLetterInput struct {
	MaxReceiveCount *int
	TargetType      string
}

// QueueAttributesInput is a request's QueueAttributes; nil members are unset.
type QueueAttributesInput struct {
	VisibilityTimeoutSeconds *int
	DeadLetter               *QueueDeadLetterInput
}

// CreateQueueInput is the input for CreateQueue.
type CreateQueueInput struct {
	StartTimestamp *time.Time
	Attributes     *QueueAttributesInput
	Tags           map[string]string
	QueueName      string
	StreamARN      string
	StartType      string
	StreamCount    int
}

// QueueStartPosition is a queue's starting position as reported.
type QueueStartPosition struct {
	Timestamp *time.Time
	Type      string
}

// QueueDescription describes a queue (CreateQueue/UpdateQueue/DescribeQueue).
type QueueDescription struct {
	CreatedAt       time.Time
	Tags            map[string]string
	StartPosition   QueueStartPosition
	ARN             string
	Name            string
	Status          string
	StreamARN       string
	DeadLetterType  string
	VisibilityTO    int
	MaxReceiveCount int
}

// QueueSummary is a ListQueues entry.
type QueueSummary struct {
	CreatedAt       time.Time
	StreamCreatedAt time.Time
	ARN             string
	Name            string
	Status          string
	StreamARN       string
}

// ListQueuesInput is the input for ListQueues.
type ListQueuesInput struct {
	NextToken    string
	StreamFilter []QueueStreamFilterInput
	MaxResults   int
}

// QueueStreamFilterInput is one ListQueues StreamFilter entry.
type QueueStreamFilterInput struct {
	CreatedAt *time.Time
	StreamARN string
}

func buildQueueARN(region, accountID, id string) string {
	return arn.Build("kinesis", region, accountID, "queue/"+id)
}

func isQueueARN(a string) bool {
	const arnResourceIdx = 5

	parts := strings.Split(a, ":")

	return len(parts) > arnResourceIdx && strings.HasPrefix(parts[arnResourceIdx], "queue/")
}

func validateQueueAttributes(a *QueueAttributesInput) error {
	if a == nil {
		return nil
	}

	if a.VisibilityTimeoutSeconds != nil &&
		(*a.VisibilityTimeoutSeconds < 0 || *a.VisibilityTimeoutSeconds > maxQueueVisibilityTimeout) {
		return newValidationError("visibilityTimeoutSeconds must be between 0 and %d", maxQueueVisibilityTimeout)
	}

	if dl := a.DeadLetter; dl != nil {
		switch dl.TargetType {
		case deadLetterBuiltIn:
			if dl.MaxReceiveCount == nil || *dl.MaxReceiveCount < 1 {
				return newValidationError("maxReceiveCount of at least 1 is required when targetType is BUILT_IN")
			}
		case deadLetterNone:
		default:
			return newValidationError("targetType must be BUILT_IN or NONE")
		}
	}

	return nil
}

func validateQueueStart(in *CreateQueueInput) (string, error) {
	if in.StreamCount != 1 || in.StreamARN == "" {
		return "", ErrInvalidArgument
	}

	switch in.StartType {
	case "", startLatest, startTrimHorizon:
		if in.StartTimestamp != nil {
			return "", newValidationError("timestamp can be specified only when the starting position is AT_TIMESTAMP")
		}

		if in.StartType == "" {
			return startLatest, nil
		}

		return in.StartType, nil
	case startAtTimestamp:
		if in.StartTimestamp == nil {
			return "", newValidationError("timestamp is required when the starting position is AT_TIMESTAMP")
		}

		return startAtTimestamp, nil
	default:
		return "", newValidationError("starting position type must be TRIM_HORIZON, LATEST or AT_TIMESTAMP")
	}
}

func applyQueueAttributes(q *Queue, a *QueueAttributesInput) {
	if a == nil {
		return
	}

	if a.VisibilityTimeoutSeconds != nil {
		q.VisibilityTO = *a.VisibilityTimeoutSeconds
	}

	if dl := a.DeadLetter; dl != nil {
		q.DeadLetterType = dl.TargetType
		q.MaxReceiveCount = 0

		if dl.TargetType == deadLetterBuiltIn {
			q.MaxReceiveCount = *dl.MaxReceiveCount
		}
	}
}

// queuesOnStreamLocked counts queues, in any state, reading stream streamARN.
func (b *InMemoryBackend) queuesOnStreamLocked(streamARN string) int {
	n := 0

	for _, q := range b.queues.All() {
		if q.StreamARN == streamARN {
			n++
		}
	}

	return n
}

// CreateQueue creates a queue on an ON_DEMAND stream.
func (b *InMemoryBackend) CreateQueue(ctx context.Context, in *CreateQueueInput) (*QueueDescription, error) {
	if !queueNameRe.MatchString(in.QueueName) {
		return nil, ErrInvalidArgument
	}

	startType, err := validateQueueStart(in)
	if err != nil {
		return nil, err
	}

	if err = validateQueueAttributes(in.Attributes); err != nil {
		return nil, err
	}

	if err = validateTagKVs(in.Tags); err != nil {
		return nil, err
	}

	if len(in.Tags) > maxTagsPerStream {
		return nil, ErrTagLimitExceeded
	}

	region := regionFromARNOrCtx(ctx, in.StreamARN, b.region)

	b.mu.Lock("CreateQueue")
	defer b.mu.Unlock()

	stream, err := b.resolveStreamTransitionLocked(region, streamNameFromARN(in.StreamARN))
	if err != nil {
		return nil, err
	}

	now := b.nowFunc()

	stream.mu.RLock("CreateQueue.stream")
	defer stream.mu.RUnlock()

	if stream.Status != streamStatusActive {
		return nil, ErrStreamNotActive
	}

	if stream.StreamMode != streamModeOnDemand {
		return nil, ErrInvalidArgument
	}

	if b.queueNameTakenLocked(region, in.QueueName) {
		return nil, ErrQueueAlreadyExists
	}

	if len(stream.Consumers)+b.queuesOnStreamLocked(stream.ARN) >= maxConsumersPerStream {
		return nil, ErrLimitExceeded
	}

	q := &Queue{
		ARN:             buildQueueARN(region, b.accountID, awsid.New("")),
		Name:            in.QueueName,
		Region:          region,
		Status:          queueStatusCreating,
		CreatedAt:       now,
		ReadyAt:         now.Add(streamTransitionDelay),
		StreamARN:       stream.ARN,
		StreamCreatedAt: stream.CreatedAt,
		StartType:       startType,
		VisibilityTO:    defaultQueueVisibilityTimeout,
		DeadLetterType:  deadLetterBuiltIn,
		MaxReceiveCount: defaultQueueMaxReceiveCount,
		Tags:            maps.Clone(in.Tags),
		Cursors:         map[string]string{},
	}

	if in.StartTimestamp != nil {
		q.StartTimestamp = *in.StartTimestamp
	}

	applyQueueAttributes(q, in.Attributes)

	if startType == startLatest {
		for _, s := range stream.Shards {
			if last := s.Records.last(); last != nil {
				q.Cursors[s.ID] = last.SequenceNumber
			}
		}
	}

	b.queues.Put(q)

	return b.describeQueueLocked(q, stream, now), nil
}

func (b *InMemoryBackend) queueNameTakenLocked(region, name string) bool {
	for _, q := range b.queuesByRegion.Get(region) {
		if q.Name == name {
			return true
		}
	}

	return false
}

// advanceQueueLocked resolves a due CREATING/UPDATING->ACTIVE transition, or
// removes a queue whose DELETING deadline passed (returning false).
func (b *InMemoryBackend) advanceQueueLocked(q *Queue, now time.Time) bool {
	if q.ReadyAt.IsZero() || now.Before(q.ReadyAt) {
		return true
	}

	if q.Status == queueStatusDeleting {
		b.queues.Delete(q.ARN)

		return false
	}

	q.Status = queueStatusActive
	q.ReadyAt = time.Time{}

	return true
}

// lookupQueueLocked resolves a queue by ARN with its lazy transition applied.
func (b *InMemoryBackend) lookupQueueLocked(queueARN string, now time.Time) (*Queue, error) {
	if !isQueueARN(queueARN) {
		return nil, ErrInvalidArgument
	}

	q, ok := b.queues.Get(queueARN)
	if !ok || !b.advanceQueueLocked(q, now) {
		return nil, ErrQueueNotFound
	}

	return q, nil
}

// streamOfQueueLocked returns the queue's data stream, nil if it is gone.
func (b *InMemoryBackend) streamOfQueueLocked(q *Queue) *Stream {
	s, _ := b.streams.Get(streamKey(q.Region, streamNameFromARN(q.StreamARN)))

	return s
}

func (b *InMemoryBackend) describeQueueLocked(q *Queue, stream *Stream, now time.Time) *QueueDescription {
	d := &QueueDescription{
		ARN:             q.ARN,
		Name:            q.Name,
		Status:          q.Status,
		CreatedAt:       q.CreatedAt,
		StreamARN:       q.StreamARN,
		VisibilityTO:    q.VisibilityTO,
		DeadLetterType:  q.DeadLetterType,
		MaxReceiveCount: q.MaxReceiveCount,
		StartPosition:   QueueStartPosition{Type: q.StartType},
	}

	if q.Status == queueStatusCreating {
		if q.StartType == startAtTimestamp {
			ts := q.StartTimestamp
			d.StartPosition.Timestamp = &ts
		}

		return d
	}

	earliest := q.CreatedAt
	if stream != nil {
		earliest = stream.CreatedAt
		if cutoff := now.Add(-time.Duration(stream.RetentionPeriod) * time.Hour); cutoff.After(earliest) {
			earliest = cutoff
		}
	}

	ts := earliest

	switch q.StartType {
	case startLatest:
		ts = q.CreatedAt
	case startAtTimestamp:
		if q.StartTimestamp.After(earliest) {
			ts = q.StartTimestamp
		}
	}

	d.StartPosition.Timestamp = &ts

	return d
}

// DescribeQueue returns a queue's description.
func (b *InMemoryBackend) DescribeQueue(ctx context.Context, queueARN string) (*QueueDescription, error) {
	b.mu.Lock("DescribeQueue")
	defer b.mu.Unlock()

	now := b.nowFunc()

	q, err := b.lookupQueueLocked(queueARN, now)
	if err != nil {
		return nil, err
	}

	_ = ctx

	return b.describeQueueLocked(q, b.streamOfQueueLocked(q), now), nil
}

// UpdateQueue changes a queue's visibility timeout and dead-letter handling.
func (b *InMemoryBackend) UpdateQueue(
	_ context.Context, queueARN string, attrs *QueueAttributesInput,
) (*QueueDescription, error) {
	if attrs == nil {
		return nil, ErrInvalidArgument
	}

	if err := validateQueueAttributes(attrs); err != nil {
		return nil, err
	}

	b.mu.Lock("UpdateQueue")
	defer b.mu.Unlock()

	now := b.nowFunc()

	q, err := b.lookupQueueLocked(queueARN, now)
	if err != nil {
		return nil, err
	}

	if q.Status != queueStatusActive {
		return nil, ErrQueueNotActive
	}

	applyQueueAttributes(q, attrs)

	if q.DeadLetterType == deadLetterNone {
		for _, it := range q.Items {
			it.DeadLetter = false
		}
	}

	q.Status = queueStatusUpdating
	q.ReadyAt = now.Add(streamTransitionDelay)

	return b.describeQueueLocked(q, b.streamOfQueueLocked(q), now), nil
}

// DeleteQueue starts deleting a queue; in-flight records and handles are dropped at once.
func (b *InMemoryBackend) DeleteQueue(_ context.Context, queueARN string) error {
	b.mu.Lock("DeleteQueue")
	defer b.mu.Unlock()

	now := b.nowFunc()

	q, err := b.lookupQueueLocked(queueARN, now)
	if err != nil {
		return err
	}

	if q.Status == queueStatusDeleting || q.Status == queueStatusCreating {
		return ErrQueueNotActive
	}

	q.Status = queueStatusDeleting
	q.ReadyAt = now.Add(streamTransitionDelay)
	q.Items = nil

	return nil
}

func queueMatchesFilter(q *Queue, filters []QueueStreamFilterInput) bool {
	if len(filters) == 0 {
		return true
	}

	for _, f := range filters {
		if f.StreamARN != q.StreamARN {
			continue
		}

		if f.CreatedAt == nil || f.CreatedAt.Unix() == q.StreamCreatedAt.Unix() {
			return true
		}
	}

	return false
}

// ListQueues lists the region's queues, optionally for given streams.
func (b *InMemoryBackend) ListQueues(
	ctx context.Context, in *ListQueuesInput,
) ([]QueueSummary, string, error) {
	if in.MaxResults < 0 {
		return nil, "", ErrInvalidArgument
	}

	if err := page.ValidateToken(in.NextToken); err != nil {
		return nil, "", ErrInvalidArgument
	}

	region := getRegion(ctx, b.region)

	b.mu.Lock("ListQueues")
	defer b.mu.Unlock()

	now := b.nowFunc()
	all := make([]QueueSummary, 0)

	for _, q := range b.queuesByRegion.Get(region) {
		if !b.advanceQueueLocked(q, now) || !queueMatchesFilter(q, in.StreamFilter) {
			continue
		}

		all = append(all, QueueSummary{
			ARN: q.ARN, Name: q.Name, Status: q.Status, CreatedAt: q.CreatedAt,
			StreamARN: q.StreamARN, StreamCreatedAt: q.StreamCreatedAt,
		})
	}

	sort.Slice(all, func(i, j int) bool { return all[i].Name < all[j].Name })

	pg := page.New(all, in.NextToken, in.MaxResults, defaultListQueuesPage)

	return pg.Data, pg.Next, nil
}

func (b *InMemoryBackend) deleteQueuesOnStreamLocked(streamARN string) {
	for _, q := range b.queues.All() {
		if q.StreamARN == streamARN {
			b.queues.Delete(q.ARN)
		}
	}
}
