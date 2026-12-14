package kinesis

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
)

const (
	maxQueueBatch            = 10
	defaultQueueReceiveLimit = 10
	defaultQueueWaitSeconds  = 9
	maxQueueWaitSeconds      = 20
	queueWaitPollInterval    = 50 * time.Millisecond

	entryErrNotFound = "ResourceNotFoundException"
	entryErrInvalid  = "InvalidArgumentException"
)

// QueueRecord is a record delivered by a queue.
type QueueRecord struct {
	ApproximateArrivalTimestamp time.Time
	FirstReceiveTimestamp       time.Time
	PartitionKey                string
	ReceiptHandle               string
	RecordID                    string
	Data                        []byte
	ReceiveCount                int
}

// ReceiveQueueRecordsInput is the input for ReceiveQueueRecords and ReceiveDeadLetterQueueRecords.
type ReceiveQueueRecordsInput struct {
	Limit                    *int
	VisibilityTimeoutSeconds *int
	WaitTimeSeconds          *int
	QueueARN                 string
}

// QueueVisibilityEntry is one UpdateQueueRecordsVisibility entry.
type QueueVisibilityEntry struct {
	TimeoutSeconds *int
	ReceiptHandle  string
}

// QueueEntryFailure is one failed batch entry.
type QueueEntryFailure struct {
	ErrorCode     string
	ErrorMessage  string
	ReceiptHandle string
}

// QueueBatchResult is the per-entry outcome of a batch queue operation.
type QueueBatchResult struct {
	Successful []string
	Failed     []QueueEntryFailure
}

func recordIDFor(streamARN, shardID, seq string) string {
	sum := sha256.Sum256([]byte(streamARN + "|" + shardID + "|" + seq))

	return hex.EncodeToString(sum[:16])
}

// syncQueueLocked takes in records that arrived on the stream since the last
// sync, drops those past the stream's retention, and turns exhausted records
// into dead letters. Caller must hold b.mu.
func (b *InMemoryBackend) syncQueueLocked(q *Queue, now time.Time) {
	if stream := b.streamOfQueueLocked(q); stream != nil {
		b.introduceRecordsLocked(q, stream)

		cutoff := now.Add(-time.Duration(stream.RetentionPeriod) * time.Hour)
		kept := q.Items[:0]

		for _, it := range q.Items {
			if !it.ArrivalAt.Before(cutoff) {
				kept = append(kept, it)
			}
		}

		q.Items = kept
	}

	if q.DeadLetterType != deadLetterBuiltIn {
		return
	}

	for _, it := range q.Items {
		if !it.DeadLetter && it.ReceiveCount >= q.MaxReceiveCount && !it.VisibleAt.After(now) {
			it.DeadLetter = true
		}
	}
}

func (b *InMemoryBackend) introduceRecordsLocked(q *Queue, stream *Stream) {
	stream.mu.RLock("syncQueue.stream")
	defer stream.mu.RUnlock()

	before := len(q.Items)

	for _, s := range stream.Shards {
		cursor := q.Cursors[s.ID]

		pos := 0
		if cursor != "" {
			pos = findSequencePosition(&s.Records, cursor, true)
		}

		for i := pos; i < s.Records.len(); i++ {
			rec := s.Records.at(i)
			cursor = rec.SequenceNumber

			if q.StartType == startAtTimestamp && rec.ApproximateArrivalTimestamp.Before(q.StartTimestamp) {
				continue
			}

			q.Items = append(q.Items, &QueueItem{
				RecordID:     recordIDFor(q.StreamARN, s.ID, rec.SequenceNumber),
				ShardID:      s.ID,
				PartitionKey: rec.PartitionKey,
				Data:         rec.Data,
				ArrivalAt:    rec.ApproximateArrivalTimestamp,
			})
		}

		if cursor != "" {
			if q.Cursors == nil {
				q.Cursors = map[string]string{}
			}

			q.Cursors[s.ID] = cursor
		}
	}

	if len(q.Items) > before {
		sort.SliceStable(q.Items, func(i, j int) bool { return q.Items[i].ArrivalAt.Before(q.Items[j].ArrivalAt) })
	}
}

// activeQueueLocked resolves a queue for a data-plane call: it must be ACTIVE
// or UPDATING, and is synced to now.
func (b *InMemoryBackend) activeQueueLocked(queueARN string, now time.Time) (*Queue, error) {
	q, err := b.lookupQueueLocked(queueARN, now)
	if err != nil {
		return nil, err
	}

	if q.Status != queueStatusActive && q.Status != queueStatusUpdating {
		return nil, ErrQueueNotActive
	}

	b.syncQueueLocked(q, now)

	return q, nil
}

func validateReceive(in *ReceiveQueueRecordsInput) (int, int, error) {
	limit, wait := defaultQueueReceiveLimit, defaultQueueWaitSeconds

	if in.Limit != nil {
		limit = *in.Limit
	}

	if in.WaitTimeSeconds != nil {
		wait = *in.WaitTimeSeconds
	}

	if limit < 1 || limit > maxQueueBatch || wait < 0 {
		return 0, 0, ErrInvalidArgument
	}

	if v := in.VisibilityTimeoutSeconds; v != nil && (*v < 0 || *v > maxQueueVisibilityTimeout) {
		return 0, 0, ErrInvalidArgument
	}

	return limit, min(wait, maxQueueWaitSeconds), nil
}

// receiveOnce hands out up to limit visible records, putting each in flight.
func (b *InMemoryBackend) receiveOnce(
	in *ReceiveQueueRecordsInput, limit int, dead bool,
) ([]QueueRecord, error) {
	b.mu.Lock("ReceiveQueueRecords")
	defer b.mu.Unlock()

	now := b.nowFunc()

	q, err := b.activeQueueLocked(in.QueueARN, now)
	if err != nil {
		return nil, err
	}

	timeout := q.VisibilityTO
	if in.VisibilityTimeoutSeconds != nil {
		timeout = *in.VisibilityTimeoutSeconds
	}

	out := make([]QueueRecord, 0, limit)

	for _, it := range q.Items {
		if len(out) == limit {
			break
		}

		if it.DeadLetter != dead || it.VisibleAt.After(now) {
			continue
		}

		if !dead {
			it.ReceiveCount++
		}

		if it.FirstReceiveAt.IsZero() {
			it.FirstReceiveAt = now
		}

		it.VisibleAt = now.Add(time.Duration(timeout) * time.Second)
		it.ReceiptHandle = awsid.NewN("", receiptHandleLen)

		out = append(out, QueueRecord{
			ApproximateArrivalTimestamp: it.ArrivalAt,
			FirstReceiveTimestamp:       it.FirstReceiveAt,
			PartitionKey:                it.PartitionKey,
			ReceiptHandle:               it.ReceiptHandle,
			RecordID:                    it.RecordID,
			Data:                        it.Data,
			ReceiveCount:                it.ReceiveCount,
		})
	}

	return out, nil
}

const receiptHandleLen = 64

func (b *InMemoryBackend) receive(ctx context.Context, in *ReceiveQueueRecordsInput, dead bool) ([]QueueRecord, error) {
	limit, wait, err := validateReceive(in)
	if err != nil {
		return nil, err
	}

	timer := time.NewTimer(time.Duration(wait) * time.Second)
	defer timer.Stop()

	for {
		records, rerr := b.receiveOnce(in, limit, dead)
		if rerr != nil || len(records) > 0 {
			return records, rerr
		}

		select {
		case <-timer.C:
			return records, nil
		case <-ctx.Done():
			return records, nil
		case <-time.After(queueWaitPollInterval):
		}
	}
}

// ReceiveQueueRecords receives visible records from a queue.
func (b *InMemoryBackend) ReceiveQueueRecords(
	ctx context.Context,
	in *ReceiveQueueRecordsInput,
) ([]QueueRecord, error) {
	return b.receive(ctx, in, false)
}

// ReceiveDeadLetterQueueRecords receives visible dead-letter records from a queue.
func (b *InMemoryBackend) ReceiveDeadLetterQueueRecords(
	ctx context.Context, in *ReceiveQueueRecordsInput,
) ([]QueueRecord, error) {
	return b.receive(ctx, in, true)
}

func validateBatchSize(n int) error {
	if n < 1 || n > maxQueueBatch {
		return ErrInvalidArgument
	}

	return nil
}

func findItemByHandle(q *Queue, handle string) (int, *QueueItem) {
	if handle == "" {
		return -1, nil
	}

	for i, it := range q.Items {
		if it.ReceiptHandle == handle {
			return i, it
		}
	}

	return -1, nil
}

// batchOnQueue runs fn for each handle against the queue's current items and
// collects per-entry results. fn returns an error code ("" for success).
func (b *InMemoryBackend) batchOnQueue(
	queueARN string, handles []string, dead bool, fn func(q *Queue, idx int, it *QueueItem, now time.Time) string,
) (*QueueBatchResult, error) {
	if err := validateBatchSize(len(handles)); err != nil {
		return nil, err
	}

	b.mu.Lock("QueueBatch")
	defer b.mu.Unlock()

	now := b.nowFunc()

	q, err := b.activeQueueLocked(queueARN, now)
	if err != nil {
		return nil, err
	}

	res := &QueueBatchResult{}

	for _, h := range handles {
		idx, it := findItemByHandle(q, h)

		switch {
		case it == nil:
			res.Failed = append(res.Failed, QueueEntryFailure{
				ReceiptHandle: h, ErrorCode: entryErrNotFound, ErrorMessage: "The receipt handle is not valid.",
			})
		case it.DeadLetter != dead:
			res.Failed = append(res.Failed, QueueEntryFailure{
				ReceiptHandle: h, ErrorCode: entryErrInvalid,
				ErrorMessage: "The receipt handle does not belong to a record of this kind.",
			})
		default:
			if code := fn(q, idx, it, now); code != "" {
				res.Failed = append(
					res.Failed,
					QueueEntryFailure{ReceiptHandle: h, ErrorCode: code, ErrorMessage: "Rejected."},
				)

				continue
			}

			res.Successful = append(res.Successful, h)
		}
	}

	return res, nil
}

// AcknowledgeQueueRecords discards received records; dead selects dead-letter records.
func (b *InMemoryBackend) AcknowledgeQueueRecords(
	_ context.Context, queueARN string, handles []string, dead bool,
) (*QueueBatchResult, error) {
	return b.batchOnQueue(queueARN, handles, dead, func(q *Queue, idx int, _ *QueueItem, _ time.Time) string {
		q.Items = append(q.Items[:idx], q.Items[idx+1:]...)

		return ""
	})
}

// RestoreDeadLetterQueueRecords returns dead-letter records to the normal receive path.
func (b *InMemoryBackend) RestoreDeadLetterQueueRecords(
	_ context.Context, queueARN string, handles []string,
) (*QueueBatchResult, error) {
	return b.batchOnQueue(queueARN, handles, true, func(_ *Queue, _ int, it *QueueItem, _ time.Time) string {
		it.DeadLetter = false
		it.ReceiveCount = 0
		it.FirstReceiveAt = time.Time{}
		it.VisibleAt = time.Time{}
		it.ReceiptHandle = ""

		return ""
	})
}

// UpdateQueueRecordsVisibility changes the visibility timeout of in-flight records.
func (b *InMemoryBackend) UpdateQueueRecordsVisibility(
	_ context.Context, queueARN string, entries []QueueVisibilityEntry, dead bool,
) (*QueueBatchResult, error) {
	handles := make([]string, len(entries))
	timeouts := make(map[string]int, len(entries))

	for i, e := range entries {
		if e.TimeoutSeconds == nil || *e.TimeoutSeconds < 0 || *e.TimeoutSeconds > maxQueueVisibilityTimeout {
			return nil, ErrInvalidArgument
		}

		handles[i] = e.ReceiptHandle
		timeouts[e.ReceiptHandle] = *e.TimeoutSeconds
	}

	return b.batchOnQueue(queueARN, handles, dead, func(_ *Queue, _ int, it *QueueItem, now time.Time) string {
		if !it.VisibleAt.After(now) {
			return entryErrInvalid
		}

		it.VisibleAt = now.Add(time.Duration(timeouts[it.ReceiptHandle]) * time.Second)

		return ""
	})
}
