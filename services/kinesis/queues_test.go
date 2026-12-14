package kinesis_test

import (
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	kinesissdk "github.com/aws/aws-sdk-go-v2/service/kinesis"
	"github.com/aws/aws-sdk-go-v2/service/kinesis/types"
	"github.com/aws/smithy-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/kinesis"
)

type queueEnv struct {
	backend   *kinesis.InMemoryBackend
	client    *kinesissdk.Client
	clock     *fakeClock
	streamARN string
}

func newQueueEnv(t *testing.T) *queueEnv {
	t.Helper()

	clock := newFakeClock(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))
	backend := kinesis.NewInMemoryBackendWithConfig("000000000000", "us-east-1").WithClock(clock.Now)
	client := newTestKinesisClient(t, newTestHandlerWithBackend(t, backend))

	_, err := client.CreateStream(t.Context(), &kinesissdk.CreateStreamInput{
		StreamName:        aws.String("src"),
		StreamModeDetails: &types.StreamModeDetails{StreamMode: types.StreamModeOnDemand},
	})
	require.NoError(t, err)
	clock.Advance(time.Second)

	sum, err := client.DescribeStreamSummary(t.Context(), &kinesissdk.DescribeStreamSummaryInput{
		StreamName: aws.String("src"),
	})
	require.NoError(t, err)

	return &queueEnv{backend: backend, client: client, clock: clock, streamARN: *sum.StreamDescriptionSummary.StreamARN}
}

func (e *queueEnv) createQueue(
	t *testing.T,
	name string,
	attrs *types.QueueAttributes,
	pos types.QueueStartingPosition,
) string {
	t.Helper()

	out, err := e.client.CreateQueue(t.Context(), &kinesissdk.CreateQueueInput{
		QueueName:       aws.String(name),
		QueueAttributes: attrs,
		StreamConfigurationList: []types.QueueStreamConfiguration{
			{StreamARN: aws.String(e.streamARN), StartingPosition: &pos},
		},
	})
	require.NoError(t, err)
	e.clock.Advance(time.Second)

	return *out.QueueDescription.QueueARN
}

func (e *queueEnv) put(t *testing.T, data string) {
	t.Helper()

	_, err := e.client.PutRecord(t.Context(), &kinesissdk.PutRecordInput{
		StreamName: aws.String("src"), PartitionKey: aws.String("k"), Data: []byte(data),
	})
	require.NoError(t, err)
}

func (e *queueEnv) receive(t *testing.T, queueARN string, limit int32) []types.QueueRecord {
	t.Helper()

	out, err := e.client.ReceiveQueueRecords(t.Context(), &kinesissdk.ReceiveQueueRecordsInput{
		QueueARN: aws.String(queueARN), Limit: aws.Int32(limit), WaitTimeSeconds: aws.Int32(0),
	})
	require.NoError(t, err)

	return out.QueueRecords
}

func apiCode(t *testing.T, err error) string {
	t.Helper()

	var ae smithy.APIError
	require.ErrorAs(t, err, &ae)

	return ae.ErrorCode()
}

func TestQueue_CreateDescribeUpdateDelete_SDK(t *testing.T) {
	t.Parallel()

	e := newQueueEnv(t)
	arn := e.createQueue(t, "q1", nil, types.QueueStartingPosition{Type: types.QueueStartingPositionTypeTrimHorizon})

	d, err := e.client.DescribeQueue(t.Context(), &kinesissdk.DescribeQueueInput{QueueARN: aws.String(arn)})
	require.NoError(t, err)
	assert.Equal(t, types.QueueStatusActive, d.QueueDescription.QueueStatus)
	assert.EqualValues(t, 30, *d.QueueDescription.QueueAttributes.VisibilityTimeoutSeconds)
	assert.Equal(t, types.TargetTypeBuiltIn,
		d.QueueDescription.QueueAttributes.DeadLetterConfiguration.TargetType)

	up, err := e.client.UpdateQueue(t.Context(), &kinesissdk.UpdateQueueInput{
		QueueARN:        aws.String(arn),
		QueueAttributes: &types.QueueAttributes{VisibilityTimeoutSeconds: aws.Int32(5)},
	})
	require.NoError(t, err)
	assert.Equal(t, types.QueueStatusUpdating, up.QueueDescription.QueueStatus)
	e.clock.Advance(time.Second)

	d, err = e.client.DescribeQueue(t.Context(), &kinesissdk.DescribeQueueInput{QueueARN: aws.String(arn)})
	require.NoError(t, err)
	assert.EqualValues(t, 5, *d.QueueDescription.QueueAttributes.VisibilityTimeoutSeconds)

	l, err := e.client.ListQueues(t.Context(), &kinesissdk.ListQueuesInput{})
	require.NoError(t, err)
	require.Len(t, l.QueueSummaries, 1)
	assert.Equal(t, "q1", *l.QueueSummaries[0].QueueName)

	_, err = e.client.DeleteQueue(t.Context(), &kinesissdk.DeleteQueueInput{QueueARN: aws.String(arn)})
	require.NoError(t, err)
	e.clock.Advance(time.Second)

	_, err = e.client.DescribeQueue(t.Context(), &kinesissdk.DescribeQueueInput{QueueARN: aws.String(arn)})
	require.Error(t, err)
	assert.Equal(t, "ResourceNotFoundException", apiCode(t, err))
}

func TestQueue_CreateErrors_SDK(t *testing.T) {
	t.Parallel()

	tests := []struct {
		mutate   func(e *queueEnv, in *kinesissdk.CreateQueueInput)
		name     string
		wantCode string
	}{
		{
			name:     "bad name",
			wantCode: "InvalidArgumentException",
			mutate: func(_ *queueEnv, in *kinesissdk.CreateQueueInput) {
				in.QueueName = aws.String("bad name!")
			},
		},
		{
			name:     "unknown stream",
			wantCode: "ResourceNotFoundException",
			mutate: func(e *queueEnv, in *kinesissdk.CreateQueueInput) {
				in.StreamConfigurationList[0].StreamARN = aws.String(e.streamARN + "x")
			},
		},
		{
			name:     "timestamp without type",
			wantCode: "ValidationException",
			mutate: func(_ *queueEnv, in *kinesissdk.CreateQueueInput) {
				in.StreamConfigurationList[0].StartingPosition.Timestamp = aws.Time(time.Now())
			},
		},
		{
			name:     "at timestamp missing time",
			wantCode: "ValidationException",
			mutate: func(_ *queueEnv, in *kinesissdk.CreateQueueInput) {
				in.StreamConfigurationList[0].StartingPosition.Type = types.QueueStartingPositionTypeAtTimestamp
			},
		},
		{
			name:     "builtin without max",
			wantCode: "ValidationException",
			mutate: func(_ *queueEnv, in *kinesissdk.CreateQueueInput) {
				in.QueueAttributes = &types.QueueAttributes{
					DeadLetterConfiguration: &types.DeadLetterConfiguration{TargetType: types.TargetTypeBuiltIn},
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			e := newQueueEnv(t)
			in := &kinesissdk.CreateQueueInput{
				QueueName: aws.String("q"),
				StreamConfigurationList: []types.QueueStreamConfiguration{{
					StreamARN:        aws.String(e.streamARN),
					StartingPosition: &types.QueueStartingPosition{Type: types.QueueStartingPositionTypeLatest},
				}},
			}
			tc.mutate(e, in)

			_, err := e.client.CreateQueue(t.Context(), in)
			require.Error(t, err)
			assert.Equal(t, tc.wantCode, apiCode(t, err))
		})
	}
}

func TestQueue_DuplicateNameAndProvisionedStream_SDK(t *testing.T) {
	t.Parallel()

	e := newQueueEnv(t)
	e.createQueue(t, "dup", nil, types.QueueStartingPosition{Type: types.QueueStartingPositionTypeLatest})

	_, err := e.client.CreateQueue(t.Context(), &kinesissdk.CreateQueueInput{
		QueueName: aws.String("dup"),
		StreamConfigurationList: []types.QueueStreamConfiguration{{
			StreamARN:        aws.String(e.streamARN),
			StartingPosition: &types.QueueStartingPosition{Type: types.QueueStartingPositionTypeLatest},
		}},
	})
	require.Error(t, err)
	assert.Equal(t, "ResourceInUseException", apiCode(t, err))

	_, err = e.client.DeleteStream(t.Context(), &kinesissdk.DeleteStreamInput{
		StreamARN: aws.String(e.streamARN), EnforceConsumerDeletion: aws.Bool(true),
	})
	require.Error(t, err)
	assert.Equal(t, "ResourceInUseException", apiCode(t, err))

	_, err = e.client.CreateStream(t.Context(), &kinesissdk.CreateStreamInput{
		StreamName: aws.String("prov"), ShardCount: aws.Int32(1),
	})
	require.NoError(t, err)
	e.clock.Advance(time.Second)

	_, err = e.client.CreateQueue(t.Context(), &kinesissdk.CreateQueueInput{
		QueueName: aws.String("onprov"),
		StreamConfigurationList: []types.QueueStreamConfiguration{{
			StreamARN:        aws.String(e.streamARN[:len(e.streamARN)-3] + "prov"),
			StartingPosition: &types.QueueStartingPosition{Type: types.QueueStartingPositionTypeLatest},
		}},
	})
	require.Error(t, err)
	assert.Equal(t, "InvalidArgumentException", apiCode(t, err))
}

func TestQueue_ReceiveAcknowledge_SDK(t *testing.T) {
	t.Parallel()

	e := newQueueEnv(t)
	e.put(t, "before")
	arn := e.createQueue(t, "q", &types.QueueAttributes{VisibilityTimeoutSeconds: aws.Int32(10)},
		types.QueueStartingPosition{Type: types.QueueStartingPositionTypeLatest})

	assert.Empty(t, e.receive(t, arn, 10), "latest skips existing records")

	e.put(t, "a")
	e.put(t, "b")

	recs := e.receive(t, arn, 1)
	require.Len(t, recs, 1)
	assert.Equal(t, []byte("a"), recs[0].Data)
	assert.EqualValues(t, 1, *recs[0].ReceiveCount)

	rest := e.receive(t, arn, 10)
	require.Len(t, rest, 1, "in-flight record stays hidden")
	assert.Equal(t, []byte("b"), rest[0].Data)

	ack, err := e.client.AcknowledgeQueueRecords(t.Context(), &kinesissdk.AcknowledgeQueueRecordsInput{
		QueueARN: aws.String(arn),
		Entries: []types.AcknowledgeQueueRecordsRequestEntry{
			{ReceiptHandle: recs[0].ReceiptHandle},
			{ReceiptHandle: aws.String("nope")},
		},
	})
	require.NoError(t, err)
	require.Len(t, ack.Successful, 1)
	require.Len(t, ack.Failed, 1)
	assert.Equal(t, "ResourceNotFoundException", *ack.Failed[0].ErrorCode)

	e.clock.Advance(11 * time.Second)

	again := e.receive(t, arn, 10)
	require.Len(t, again, 1, "unacked record redelivered")
	assert.Equal(t, []byte("b"), again[0].Data)
	assert.EqualValues(t, 2, *again[0].ReceiveCount)
}

func TestQueue_VisibilityUpdate_SDK(t *testing.T) {
	t.Parallel()

	e := newQueueEnv(t)
	arn := e.createQueue(t, "q", &types.QueueAttributes{VisibilityTimeoutSeconds: aws.Int32(5)},
		types.QueueStartingPosition{Type: types.QueueStartingPositionTypeTrimHorizon})
	e.put(t, "a")

	recs := e.receive(t, arn, 1)
	require.Len(t, recs, 1)

	up, err := e.client.UpdateQueueRecordsVisibility(t.Context(), &kinesissdk.UpdateQueueRecordsVisibilityInput{
		QueueARN: aws.String(arn),
		Entries: []types.UpdateQueueRecordsVisibilityRequestEntry{
			{ReceiptHandle: recs[0].ReceiptHandle, VisibilityTimeoutSeconds: aws.Int32(60)},
		},
	})
	require.NoError(t, err)
	require.Len(t, up.Successful, 1)

	e.clock.Advance(10 * time.Second)
	assert.Empty(t, e.receive(t, arn, 1))

	e.clock.Advance(60 * time.Second)
	assert.Len(t, e.receive(t, arn, 1), 1)

	_, err = e.client.UpdateQueueRecordsVisibility(t.Context(), &kinesissdk.UpdateQueueRecordsVisibilityInput{
		QueueARN: aws.String(arn),
		Entries: []types.UpdateQueueRecordsVisibilityRequestEntry{
			{ReceiptHandle: recs[0].ReceiptHandle, VisibilityTimeoutSeconds: aws.Int32(-1)},
		},
	})
	require.Error(t, err)
}

func TestQueue_DeadLetterFlow_SDK(t *testing.T) {
	t.Parallel()

	e := newQueueEnv(t)
	arn := e.createQueue(t, "q", &types.QueueAttributes{
		VisibilityTimeoutSeconds: aws.Int32(1),
		DeadLetterConfiguration: &types.DeadLetterConfiguration{
			TargetType: types.TargetTypeBuiltIn, MaxReceiveCount: aws.Int32(2),
		},
	}, types.QueueStartingPosition{Type: types.QueueStartingPositionTypeTrimHorizon})
	e.put(t, "poison")

	for range 2 {
		require.Len(t, e.receive(t, arn, 1), 1)
		e.clock.Advance(2 * time.Second)
	}

	assert.Empty(t, e.receive(t, arn, 1), "exhausted record leaves the normal path")

	dl, err := e.client.ReceiveDeadLetterQueueRecords(t.Context(), &kinesissdk.ReceiveDeadLetterQueueRecordsInput{
		QueueARN: aws.String(arn), WaitTimeSeconds: aws.Int32(0),
	})
	require.NoError(t, err)
	require.Len(t, dl.QueueRecords, 1)

	wrong, err := e.client.AcknowledgeQueueRecords(t.Context(), &kinesissdk.AcknowledgeQueueRecordsInput{
		QueueARN: aws.String(arn),
		Entries:  []types.AcknowledgeQueueRecordsRequestEntry{{ReceiptHandle: dl.QueueRecords[0].ReceiptHandle}},
	})
	require.NoError(t, err)
	require.Len(t, wrong.Failed, 1)
	assert.Equal(t, "InvalidArgumentException", *wrong.Failed[0].ErrorCode)

	rs, err := e.client.RestoreDeadLetterQueueRecords(t.Context(), &kinesissdk.RestoreDeadLetterQueueRecordsInput{
		QueueARN: aws.String(arn),
		Entries:  []types.RestoreDeadLetterQueueRecordsRequestEntry{{ReceiptHandle: dl.QueueRecords[0].ReceiptHandle}},
	})
	require.NoError(t, err)
	require.Len(t, rs.Successful, 1)

	back := e.receive(t, arn, 1)
	require.Len(t, back, 1)
	assert.EqualValues(t, 1, *back[0].ReceiveCount)
}

func TestQueue_ListFilterAndTags_SDK(t *testing.T) {
	t.Parallel()

	e := newQueueEnv(t)
	a := e.createQueue(t, "a", nil, types.QueueStartingPosition{Type: types.QueueStartingPositionTypeLatest})
	e.createQueue(t, "b", nil, types.QueueStartingPosition{Type: types.QueueStartingPositionTypeLatest})

	p1, err := e.client.ListQueues(t.Context(), &kinesissdk.ListQueuesInput{MaxResults: aws.Int32(1)})
	require.NoError(t, err)
	require.Len(t, p1.QueueSummaries, 1)
	require.NotNil(t, p1.NextToken)

	p2, err := e.client.ListQueues(t.Context(), &kinesissdk.ListQueuesInput{NextToken: p1.NextToken})
	require.NoError(t, err)
	require.Len(t, p2.QueueSummaries, 1)
	assert.Equal(t, "b", *p2.QueueSummaries[0].QueueName)

	none, err := e.client.ListQueues(t.Context(), &kinesissdk.ListQueuesInput{
		StreamFilter: []types.QueueStreamFilter{{StreamARN: aws.String(e.streamARN + "z")}},
	})
	require.NoError(t, err)
	assert.Empty(t, none.QueueSummaries)

	_, err = e.client.TagResource(t.Context(), &kinesissdk.TagResourceInput{
		ResourceARN: aws.String(a), Tags: map[string]string{"k": "v"},
	})
	require.NoError(t, err)

	tags, err := e.client.ListTagsForResource(
		t.Context(),
		&kinesissdk.ListTagsForResourceInput{ResourceARN: aws.String(a)},
	)
	require.NoError(t, err)
	require.Len(t, tags.Tags, 1)

	_, err = e.client.ListQueues(t.Context(), &kinesissdk.ListQueuesInput{NextToken: aws.String("garbage")})
	require.Error(t, err)
}

func TestQueue_BatchValidation_SDK(t *testing.T) {
	t.Parallel()

	e := newQueueEnv(t)
	arn := e.createQueue(t, "q", nil, types.QueueStartingPosition{Type: types.QueueStartingPositionTypeLatest})

	tests := []struct {
		name  string
		count int
	}{
		{name: "empty", count: 0},
		{name: "too many", count: 11},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			entries := make([]types.AcknowledgeQueueRecordsRequestEntry, tc.count)
			for i := range entries {
				entries[i] = types.AcknowledgeQueueRecordsRequestEntry{ReceiptHandle: aws.String("h")}
			}

			_, err := e.client.AcknowledgeQueueRecords(t.Context(), &kinesissdk.AcknowledgeQueueRecordsInput{
				QueueARN: aws.String(arn), Entries: entries,
			})
			require.Error(t, err)
		})
	}

	_, err := e.client.ReceiveQueueRecords(t.Context(), &kinesissdk.ReceiveQueueRecordsInput{
		QueueARN: aws.String(arn), Limit: aws.Int32(11),
	})
	require.Error(t, err)
	assert.Equal(t, "InvalidArgumentException", apiCode(t, err))
}

func TestQueue_PersistenceRoundTrip(t *testing.T) {
	t.Parallel()

	e := newQueueEnv(t)
	arn := e.createQueue(t, "q", &types.QueueAttributes{VisibilityTimeoutSeconds: aws.Int32(7)},
		types.QueueStartingPosition{Type: types.QueueStartingPositionTypeTrimHorizon})
	e.put(t, "keep")
	require.Len(t, e.receive(t, arn, 1), 1)

	snap := e.backend.Snapshot(t.Context())
	require.NotNil(t, snap)

	restored := kinesis.NewInMemoryBackendWithConfig("000000000000", "us-east-1").WithClock(e.clock.Now)
	require.NoError(t, restored.Restore(t.Context(), snap))
	client := newTestKinesisClient(t, newTestHandlerWithBackend(t, restored))

	d, err := client.DescribeQueue(t.Context(), &kinesissdk.DescribeQueueInput{QueueARN: aws.String(arn)})
	require.NoError(t, err)
	assert.EqualValues(t, 7, *d.QueueDescription.QueueAttributes.VisibilityTimeoutSeconds)

	e.clock.Advance(8 * time.Second)

	out, err := client.ReceiveQueueRecords(t.Context(), &kinesissdk.ReceiveQueueRecordsInput{
		QueueARN: aws.String(arn), WaitTimeSeconds: aws.Int32(0),
	})
	require.NoError(t, err)
	require.Len(t, out.QueueRecords, 1)
	assert.EqualValues(t, 2, *out.QueueRecords[0].ReceiveCount)
}

func TestStreamRecordDistributionStrategy_SDK(t *testing.T) {
	t.Parallel()

	e := newQueueEnv(t)

	sum := func() types.RecordDistributionStrategy {
		out, err := e.client.DescribeStreamSummary(t.Context(), &kinesissdk.DescribeStreamSummaryInput{
			StreamARN: aws.String(e.streamARN),
		})
		require.NoError(t, err)

		return out.StreamDescriptionSummary.RecordDistributionStrategy
	}

	assert.Equal(t, types.RecordDistributionStrategyUserPartitionKey, sum())

	_, err := e.client.UpdateStreamRecordDistributionStrategy(t.Context(),
		&kinesissdk.UpdateStreamRecordDistributionStrategyInput{
			StreamARN: aws.String(e.streamARN), RecordDistributionStrategy: types.RecordDistributionStrategyAuto,
		})
	require.NoError(t, err)
	assert.Equal(t, types.RecordDistributionStrategyAuto, sum())

	_, err = e.client.CreateStream(t.Context(), &kinesissdk.CreateStreamInput{
		StreamName: aws.String("prov"), ShardCount: aws.Int32(1),
	})
	require.NoError(t, err)
	e.clock.Advance(time.Second)

	_, err = e.client.UpdateStreamRecordDistributionStrategy(t.Context(),
		&kinesissdk.UpdateStreamRecordDistributionStrategyInput{
			StreamARN:                  aws.String(e.streamARN[:len(e.streamARN)-3] + "prov"),
			RecordDistributionStrategy: types.RecordDistributionStrategyAuto,
		})
	require.Error(t, err)
	assert.Equal(t, "InvalidArgumentException", apiCode(t, err))
}
