package integration_test

import (
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	kafkasvc "github.com/aws/aws-sdk-go-v2/service/kafka"
	kafkatypes "github.com/aws/aws-sdk-go-v2/service/kafka/types"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestIntegration_Kafka_AssessmentsAndTopicReassignments drives assessments and topic
// reassignments through the real SDK.
func TestIntegration_Kafka_AssessmentsAndTopicReassignments(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	client := createKafkaSDKClient(t)

	created, err := client.CreateCluster(ctx, &kafkasvc.CreateClusterInput{
		ClusterName:         aws.String("integ-assess-" + uuid.NewString()[:8]),
		KafkaVersion:        aws.String("3.5.1"),
		NumberOfBrokerNodes: aws.Int32(3),
		BrokerNodeGroupInfo: &kafkatypes.BrokerNodeGroupInfo{
			ClientSubnets: []string{"subnet-00000000", "subnet-00000001"},
			InstanceType:  aws.String("kafka.m5.large"),
		},
	})
	require.NoError(t, err)

	clusterArn := created.ClusterArn

	require.Eventually(t, func() bool {
		d, dErr := client.DescribeCluster(ctx, &kafkasvc.DescribeClusterInput{ClusterArn: clusterArn})

		return dErr == nil && d.ClusterInfo.State == kafkatypes.ClusterStateActive
	}, 30*time.Second, 200*time.Millisecond, "cluster should become ACTIVE")

	for _, topic := range []struct {
		name     string
		replicas int32
	}{{"orders", 3}, {"audit", 1}} {
		_, err = client.CreateTopic(ctx, &kafkasvc.CreateTopicInput{
			ClusterArn: clusterArn, TopicName: aws.String(topic.name),
			PartitionCount: aws.Int32(3), ReplicationFactor: aws.Int32(topic.replicas),
		})
		require.NoError(t, err)
	}

	assessment, err := client.CreateAssessment(ctx, &kafkasvc.CreateAssessmentInput{
		ClusterArn:           clusterArn,
		AssessmentType:       kafkatypes.AssessmentTypeUpdateBrokerType,
		AssessmentParameters: &kafkatypes.AssessmentParameters{TargetInstanceType: aws.String("kafka.m5.xlarge")},
		Tags:                 map[string]string{"env": "integ"},
	})
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		d, dErr := client.DescribeAssessment(ctx, &kafkasvc.DescribeAssessmentInput{
			ClusterArn: clusterArn, AssessmentArn: assessment.AssessmentArn,
		})

		return dErr == nil && d.Status == kafkatypes.AssessmentStatusComplete &&
			d.Summary != nil && aws.ToBool(d.Summary.HasBlockingFindings)
	}, 30*time.Second, 200*time.Millisecond, "assessment should complete with a blocking finding")

	findings, err := client.ListAssessmentFindings(ctx, &kafkasvc.ListAssessmentFindingsInput{
		ClusterArn: clusterArn, AssessmentArn: assessment.AssessmentArn, Severity: aws.String("ERROR"),
	})
	require.NoError(t, err)
	require.Len(t, findings.Findings, 1)
	assert.Equal(t, "TOPIC_REPLICATION_FACTOR", aws.ToString(findings.Findings[0].FindingId))

	listed, err := client.ListAssessments(ctx, &kafkasvc.ListAssessmentsInput{ClusterArn: clusterArn})
	require.NoError(t, err)
	assert.Len(t, listed.Assessments, 1)

	_, err = client.DeleteAssessment(ctx, &kafkasvc.DeleteAssessmentInput{
		ClusterArn: clusterArn, AssessmentArn: assessment.AssessmentArn,
	})
	require.NoError(t, err)

	started, err := client.StartTopicReassignment(ctx, &kafkasvc.StartTopicReassignmentInput{
		ClusterArn: clusterArn, TargetInstanceType: aws.String("kafka.m5.large"),
		TopicsToInclude: []string{".*"}, TopicsToExclude: []string{"audit"},
	})
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		d, dErr := client.DescribeTopicReassignment(ctx, &kafkasvc.DescribeTopicReassignmentInput{
			ClusterArn: clusterArn, TopicReassignmentOperationArn: started.TopicReassignmentOperationArn,
		})

		return dErr == nil && d.Status == kafkatypes.TopicReassignmentStatusComplete &&
			aws.ToInt32(d.TotalTopics) == 1 && aws.ToInt32(d.MigratedPartitions) == 3
	}, 30*time.Second, 200*time.Millisecond, "reassignment should complete")

	_, err = client.StopTopicReassignment(ctx, &kafkasvc.StopTopicReassignmentInput{
		ClusterArn: clusterArn, TopicReassignmentOperationArn: started.TopicReassignmentOperationArn,
	})
	require.Error(t, err, "a completed reassignment cannot be stopped")

	all, err := client.ListTopicReassignments(ctx, &kafkasvc.ListTopicReassignmentsInput{ClusterArn: clusterArn})
	require.NoError(t, err)
	assert.Len(t, all.Reassignments, 1)
}
