package kafka_test

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	kafkasdk "github.com/aws/aws-sdk-go-v2/service/kafka"
	"github.com/aws/aws-sdk-go-v2/service/kafka/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/sdktest"
	"github.com/blackbirdworks/gopherstack/services/kafka"
)

const assessDelay = time.Minute

type topicSpec struct {
	name       string
	partitions int32
	replicas   int32
}

func newInMemoryKafkaClient(t *testing.T, delay time.Duration) *kafkasdk.Client {
	t.Helper()

	backend := kafka.NewInMemoryBackend("123456789012", "us-east-1")
	backend.SetLifecycleDelay(delay)
	h := kafka.NewHandler(backend)

	return kafkasdk.NewFromConfig(aws.Config{
		Region:       "us-east-1",
		Credentials:  credentials.NewStaticCredentialsProvider("test", "test", ""),
		HTTPClient:   sdktest.ServeInMemory(t, h),
		BaseEndpoint: aws.String(sdktest.InMemoryEndpoint),
	})
}

func createActiveCluster(t *testing.T, client *kafkasdk.Client, topics ...topicSpec) string {
	t.Helper()

	created, err := client.CreateCluster(t.Context(), &kafkasdk.CreateClusterInput{
		ClusterName:         aws.String("assess-cluster"),
		KafkaVersion:        aws.String("3.5.1"),
		NumberOfBrokerNodes: aws.Int32(3),
		BrokerNodeGroupInfo: &types.BrokerNodeGroupInfo{
			ClientSubnets: []string{"subnet-1", "subnet-2"},
			InstanceType:  aws.String("kafka.m5.large"),
		},
	})
	require.NoError(t, err)

	_, err = client.DescribeCluster(t.Context(), &kafkasdk.DescribeClusterInput{ClusterArn: created.ClusterArn})
	require.NoError(t, err)

	for _, tp := range topics {
		_, err = client.CreateTopic(t.Context(), &kafkasdk.CreateTopicInput{
			ClusterArn:        created.ClusterArn,
			TopicName:         aws.String(tp.name),
			PartitionCount:    aws.Int32(tp.partitions),
			ReplicationFactor: aws.Int32(tp.replicas),
		})
		require.NoError(t, err)
	}

	return aws.ToString(created.ClusterArn)
}

func TestAssessmentFindings(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		target       string
		topics       []topicSpec
		wantIDs      []string
		wantBlocking bool
	}{
		{name: "clean", target: "kafka.m5.xlarge", topics: []topicSpec{{"a", 3, 3}}},
		{name: "same_type", target: "kafka.m5.large", wantIDs: []string{"SAME_INSTANCE_TYPE"}},
		{
			name: "family_change", target: "express.m7g.large",
			wantIDs: []string{"BROKER_FAMILY_CHANGE"},
		},
		{
			name: "low_replication", target: "kafka.m5.xlarge", topics: []topicSpec{{"a", 3, 1}},
			wantIDs: []string{"TOPIC_REPLICATION_FACTOR"}, wantBlocking: true,
		},
		{
			name: "capacity", target: "kafka.t3.small", topics: []topicSpec{{"a", 1000, 3}},
			wantIDs: []string{"PARTITIONS_PER_BROKER"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				client := newInMemoryKafkaClient(t, assessDelay)
				clusterArn := createActiveCluster(t, client, tt.topics...)
				synctest.Wait()
				time.Sleep(assessDelay)

				created, err := client.CreateAssessment(t.Context(), &kafkasdk.CreateAssessmentInput{
					ClusterArn:           aws.String(clusterArn),
					AssessmentType:       types.AssessmentTypeUpdateBrokerType,
					AssessmentParameters: &types.AssessmentParameters{TargetInstanceType: aws.String(tt.target)},
				})
				require.NoError(t, err)
				assert.Equal(t, types.AssessmentStatusInProgress, created.Status)

				time.Sleep(assessDelay)

				desc, err := client.DescribeAssessment(t.Context(), &kafkasdk.DescribeAssessmentInput{
					ClusterArn: aws.String(clusterArn), AssessmentArn: created.AssessmentArn,
				})
				require.NoError(t, err)
				assert.Equal(t, types.AssessmentStatusComplete, desc.Status)
				require.NotNil(t, desc.Summary)
				assert.Equal(t, tt.wantBlocking, aws.ToBool(desc.Summary.HasBlockingFindings))
				assert.EqualValues(t, len(tt.wantIDs), aws.ToInt32(desc.Summary.TotalFindings))

				listed, err := client.ListAssessmentFindings(t.Context(), &kafkasdk.ListAssessmentFindingsInput{
					ClusterArn: aws.String(clusterArn), AssessmentArn: created.AssessmentArn,
				})
				require.NoError(t, err)

				var ids []string
				for _, f := range listed.Findings {
					ids = append(ids, aws.ToString(f.FindingId))
				}

				assert.ElementsMatch(t, tt.wantIDs, ids)
			})
		})
	}
}

func TestAssessmentLifecycle(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		client := newInMemoryKafkaClient(t, assessDelay)
		clusterArn := createActiveCluster(t, client, topicSpec{"low", 3, 1})
		time.Sleep(assessDelay)

		create := func(tags map[string]string) *kafkasdk.CreateAssessmentOutput {
			out, err := client.CreateAssessment(t.Context(), &kafkasdk.CreateAssessmentInput{
				ClusterArn:           aws.String(clusterArn),
				AssessmentType:       types.AssessmentTypeUpdateBrokerType,
				AssessmentParameters: &types.AssessmentParameters{TargetInstanceType: aws.String("kafka.m5.xlarge")},
				Tags:                 tags,
			})
			require.NoError(t, err)

			return out
		}

		first := create(map[string]string{"env": "dev"})
		create(nil)

		_, err := client.ListAssessmentFindings(t.Context(), &kafkasdk.ListAssessmentFindingsInput{
			ClusterArn: aws.String(clusterArn), AssessmentArn: first.AssessmentArn,
		})
		require.Error(t, err, "findings are unavailable while the scan runs")

		time.Sleep(assessDelay)

		list, err := client.ListAssessments(t.Context(), &kafkasdk.ListAssessmentsInput{
			ClusterArn: aws.String(clusterArn), MaxResults: aws.Int32(1),
		})
		require.NoError(t, err)
		require.Len(t, list.Assessments, 1)
		require.NotNil(t, list.NextToken)

		rest, err := client.ListAssessments(t.Context(), &kafkasdk.ListAssessmentsInput{
			ClusterArn: aws.String(clusterArn), NextToken: list.NextToken,
		})
		require.NoError(t, err)
		assert.Len(t, rest.Assessments, 1)

		filtered, err := client.ListAssessmentFindings(t.Context(), &kafkasdk.ListAssessmentFindingsInput{
			ClusterArn: aws.String(clusterArn), AssessmentArn: first.AssessmentArn, Severity: aws.String("WARNING"),
		})
		require.NoError(t, err)
		assert.Empty(t, filtered.Findings)

		tags, err := client.ListTagsForResource(
			t.Context(),
			&kafkasdk.ListTagsForResourceInput{ResourceArn: first.AssessmentArn},
		)
		require.NoError(t, err)
		assert.Equal(t, "dev", tags.Tags["env"])

		del, err := client.DeleteAssessment(t.Context(), &kafkasdk.DeleteAssessmentInput{
			ClusterArn: aws.String(clusterArn), AssessmentArn: first.AssessmentArn,
		})
		require.NoError(t, err)
		assert.Equal(t, types.AssessmentStatusDeleting, del.Status)

		_, err = client.DescribeAssessment(t.Context(), &kafkasdk.DescribeAssessmentInput{
			ClusterArn: aws.String(clusterArn), AssessmentArn: first.AssessmentArn,
		})
		require.ErrorContains(t, err, "NotFoundException")
	})
}

func TestAssessmentValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   func(clusterArn string) *kafkasdk.CreateAssessmentInput
		wantErr string
	}{
		{
			name: "missing_target",
			input: func(arn string) *kafkasdk.CreateAssessmentInput {
				return &kafkasdk.CreateAssessmentInput{
					ClusterArn: aws.String(arn), AssessmentType: types.AssessmentTypeUpdateBrokerType,
				}
			},
			wantErr: "BadRequestException",
		},
		{
			name: "bad_target",
			input: func(arn string) *kafkasdk.CreateAssessmentInput {
				return &kafkasdk.CreateAssessmentInput{
					ClusterArn: aws.String(arn), AssessmentType: types.AssessmentTypeUpdateBrokerType,
					AssessmentParameters: &types.AssessmentParameters{TargetInstanceType: aws.String("m5.large")},
				}
			},
			wantErr: "BadRequestException",
		},
		{
			name: "unknown_cluster",
			input: func(string) *kafkasdk.CreateAssessmentInput {
				return &kafkasdk.CreateAssessmentInput{
					ClusterArn:           aws.String("arn:aws:kafka:us-east-1:123456789012:cluster/none/abc"),
					AssessmentType:       types.AssessmentTypeUpdateBrokerType,
					AssessmentParameters: &types.AssessmentParameters{TargetInstanceType: aws.String("kafka.m5.large")},
				}
			},
			wantErr: "NotFoundException",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := newInMemoryKafkaClient(t, 0)
			clusterArn := createActiveCluster(t, client)

			_, err := client.CreateAssessment(t.Context(), tt.input(clusterArn))
			require.ErrorContains(t, err, tt.wantErr)
		})
	}
}
