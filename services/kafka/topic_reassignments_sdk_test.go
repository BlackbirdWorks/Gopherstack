package kafka_test

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	kafkasdk "github.com/aws/aws-sdk-go-v2/service/kafka"
	"github.com/aws/aws-sdk-go-v2/service/kafka/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/kafka"
)

func TestTopicReassignmentSelection(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		wantErr    string
		include    []string
		exclude    []string
		wantTopics int32
		wantParts  int32
	}{
		{name: "all", include: []string{".*"}, wantTopics: 3, wantParts: 12},
		{name: "prefix", include: []string{"orders-.*"}, wantTopics: 2, wantParts: 9},
		{name: "exclude", include: []string{".*"}, exclude: []string{"audit"}, wantTopics: 2, wantParts: 9},
		{name: "anchored", include: []string{"orders"}, wantTopics: 0, wantParts: 0},
		{name: "bad_regex", include: []string{"("}, wantErr: "BadRequestException"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := newInMemoryKafkaClient(t, 0)
			clusterArn := createActiveCluster(t, client,
				topicSpec{"orders-eu", 6, 3}, topicSpec{"orders-us", 3, 3}, topicSpec{"audit", 3, 3})

			started, err := client.StartTopicReassignment(t.Context(), &kafkasdk.StartTopicReassignmentInput{
				ClusterArn: aws.String(clusterArn), TargetInstanceType: aws.String("kafka.m5.large"),
				TopicsToInclude: tt.include, TopicsToExclude: tt.exclude,
			})
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, types.TopicReassignmentStatusPending, started.Status)

			desc, err := client.DescribeTopicReassignment(t.Context(), &kafkasdk.DescribeTopicReassignmentInput{
				ClusterArn: aws.String(
					clusterArn,
				), TopicReassignmentOperationArn: started.TopicReassignmentOperationArn,
			})
			require.NoError(t, err)
			assert.Equal(t, types.TopicReassignmentStatusComplete, desc.Status)
			assert.Equal(t, tt.wantTopics, aws.ToInt32(desc.TotalTopics))
			assert.Equal(t, tt.wantTopics, aws.ToInt32(desc.CompletedTopics))
			assert.Equal(t, tt.wantParts, aws.ToInt32(desc.TotalPartitions))
			assert.Equal(t, tt.wantParts, aws.ToInt32(desc.MigratedPartitions))
		})
	}
}

func TestTopicReassignmentLifecycle(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		client := newInMemoryKafkaClient(t, 10*time.Second)
		clusterArn := createActiveCluster(t, client, topicSpec{"a", 4, 3}, topicSpec{"b", 4, 3})
		time.Sleep(time.Minute)

		start := func(token string) (*kafkasdk.StartTopicReassignmentOutput, error) {
			return client.StartTopicReassignment(t.Context(), &kafkasdk.StartTopicReassignmentInput{
				ClusterArn: aws.String(clusterArn), TargetInstanceType: aws.String("kafka.m5.large"),
				TopicsToInclude: []string{".*"}, ClientToken: aws.String(token),
			})
		}
		describe := func(arn *string) *kafkasdk.DescribeTopicReassignmentOutput {
			out, err := client.DescribeTopicReassignment(t.Context(), &kafkasdk.DescribeTopicReassignmentInput{
				ClusterArn: aws.String(clusterArn), TopicReassignmentOperationArn: arn,
			})
			require.NoError(t, err)

			return out
		}

		first, err := start("tok")
		require.NoError(t, err)

		again, err := start("tok")
		require.NoError(t, err)
		assert.Equal(t, first.TopicReassignmentOperationArn, again.TopicReassignmentOperationArn)

		_, err = start("other")
		require.ErrorContains(t, err, "ReassignmentInProgressException")

		time.Sleep(6 * time.Second)

		mid := describe(first.TopicReassignmentOperationArn)
		assert.Equal(t, types.TopicReassignmentStatusInProgress, mid.Status)
		assert.EqualValues(t, 1, aws.ToInt32(mid.CompletedTopics))
		assert.EqualValues(t, 4, aws.ToInt32(mid.MigratedPartitions))

		stopped, err := client.StopTopicReassignment(t.Context(), &kafkasdk.StopTopicReassignmentInput{
			ClusterArn: aws.String(clusterArn), TopicReassignmentOperationArn: first.TopicReassignmentOperationArn,
		})
		require.NoError(t, err)
		assert.Equal(t, types.TopicReassignmentStatusStopping, stopped.Status)

		time.Sleep(time.Minute)

		final := describe(first.TopicReassignmentOperationArn)
		assert.Equal(t, types.TopicReassignmentStatusStopped, final.Status)
		assert.EqualValues(t, 1, aws.ToInt32(final.CompletedTopics))

		_, err = client.StopTopicReassignment(t.Context(), &kafkasdk.StopTopicReassignmentInput{
			ClusterArn: aws.String(clusterArn), TopicReassignmentOperationArn: first.TopicReassignmentOperationArn,
		})
		require.ErrorContains(t, err, "ConflictException")

		list, err := client.ListTopicReassignments(t.Context(), &kafkasdk.ListTopicReassignmentsInput{
			ClusterArn: aws.String(clusterArn), StatusFilter: aws.String("STOPPED"),
		})
		require.NoError(t, err)
		require.Len(t, list.Reassignments, 1)

		none, err := client.ListTopicReassignments(t.Context(), &kafkasdk.ListTopicReassignmentsInput{
			ClusterArn: aws.String(clusterArn), StatusFilter: aws.String("COMPLETE"),
		})
		require.NoError(t, err)
		assert.Empty(t, none.Reassignments)

		_, err = start("later")
		require.NoError(t, err)
	})
}

func TestTopicReassignmentErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		target  string
		wantErr string
	}{
		{name: "target_not_in_cluster", target: "kafka.m7g.large", wantErr: "BadRequestException"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := newInMemoryKafkaClient(t, 0)
			clusterArn := createActiveCluster(t, client)

			_, err := client.StartTopicReassignment(t.Context(), &kafkasdk.StartTopicReassignmentInput{
				ClusterArn: aws.String(clusterArn), TargetInstanceType: aws.String(tt.target),
				TopicsToInclude: []string{".*"},
			})
			require.ErrorContains(t, err, tt.wantErr)

			_, err = client.DescribeTopicReassignment(t.Context(), &kafkasdk.DescribeTopicReassignmentInput{
				ClusterArn: aws.String(clusterArn), TopicReassignmentOperationArn: aws.String("arn:x"),
			})
			require.ErrorContains(t, err, "NotFoundException")
		})
	}
}

func TestAssessmentAndReassignmentPersistence(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	src := kafka.NewInMemoryBackend("123456789012", "us-east-1")
	cluster, err := src.CreateCluster(ctx, "persist", "3.5.1", 3,
		kafka.BrokerNodeGroupInfo{InstanceType: "kafka.m5.large"}, nil, nil)
	require.NoError(t, err)

	_, err = src.CreateTopic(ctx, cluster.ClusterArn, "t", 3, 2, "")
	require.NoError(t, err)

	a, err := src.CreateAssessment(ctx, cluster.ClusterArn, kafka.AssessmentTypeUpdateBrokerType, "kafka.m5.large", nil)
	require.NoError(t, err)

	r, err := src.StartTopicReassignment(
		ctx,
		cluster.ClusterArn,
		cluster.BrokerNodeGroupInfo.InstanceType,
		"",
		[]string{".*"},
		nil,
	)
	require.NoError(t, err)

	dst := kafka.NewInMemoryBackend("123456789012", "us-east-1")
	require.NoError(t, dst.Restore(ctx, src.Snapshot(ctx)))

	gotA, err := dst.DescribeAssessment(ctx, cluster.ClusterArn, a.AssessmentArn)
	require.NoError(t, err)
	assert.Equal(t, a.TargetInstanceType, gotA.TargetInstanceType)

	gotR, err := dst.DescribeTopicReassignment(ctx, cluster.ClusterArn, r.OperationArn)
	require.NoError(t, err)
	assert.EqualValues(t, 1, gotR.TotalTopics)
}
