package sagemaker_test

import (
	"testing"
	"testing/synctest"

	"github.com/aws/aws-sdk-go-v2/aws"
	sagemakersdk "github.com/aws/aws-sdk-go-v2/service/sagemaker"
	smtypes "github.com/aws/aws-sdk-go-v2/service/sagemaker/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func sessionInput(name string) *sagemakersdk.CreateTrainingSessionInput {
	return &sagemakersdk.CreateTrainingSessionInput{
		TrainingSessionName: aws.String(name),
		RoleArn:             aws.String("arn:aws:iam::000000000000:role/train"),
		LoraConfig:          &smtypes.LoraConfig{Alpha: aws.Int32(32), Rank: aws.Int32(8)},
		ModelConfig: &smtypes.TrainingSessionModelConfig{
			BaseModelArn: aws.String("arn:aws:sagemaker:us-east-1:aws:hub-content/SageMakerPublicHub/Model/base/1.0"),
			AcceptEula:   aws.Bool(true),
		},
		OutputConfig: &smtypes.TrainingSessionOutputConfig{
			S3Location: &smtypes.TrainingSessionS3Location{Path: aws.String("s3://bucket/out")},
		},
		Tags: []smtypes.Tag{{Key: aws.String("k"), Value: aws.String("v")}},
	}
}

func waitSessionStatus(t *testing.T, client *sagemakersdk.Client, name string, want smtypes.TrainingSessionStatus) {
	t.Helper()

	eventually(t, func() bool {
		out, err := client.DescribeTrainingSession(t.Context(), &sagemakersdk.DescribeTrainingSessionInput{
			TrainingSessionName: aws.String(name),
		})

		return err == nil && out.TrainingSessionDetail.TrainingSessionStatus == want
	})
}

func TestTrainingSessionLifecycle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		run  func(t *testing.T, client *sagemakersdk.Client)
		name string
	}{
		{
			name: "create run stop delete",
			run: func(t *testing.T, client *sagemakersdk.Client) {
				t.Helper()

				created, err := client.CreateTrainingSession(t.Context(), sessionInput("ts"))
				require.NoError(t, err)

				waitSessionStatus(t, client, "ts", smtypes.TrainingSessionStatusRunning)

				desc, err := client.DescribeTrainingSession(t.Context(), &sagemakersdk.DescribeTrainingSessionInput{
					TrainingSessionName: aws.String("ts"),
				})
				require.NoError(t, err)
				d := desc.TrainingSessionDetail
				assert.Equal(t, aws.ToString(created.TrainingSessionArn), aws.ToString(d.TrainingSessionArn))
				assert.EqualValues(t, 8, aws.ToInt32(d.LoraConfig.Rank))
				assert.Len(t, d.Tags, 1)

				_, err = client.DeleteTrainingSession(
					t.Context(),
					&sagemakersdk.DeleteTrainingSessionInput{TrainingSessionName: aws.String("ts")},
				)
				requireAPIError(t, err, "ResourceInUse")

				_, err = client.StopTrainingSession(
					t.Context(),
					&sagemakersdk.StopTrainingSessionInput{TrainingSessionName: aws.String("ts")},
				)
				require.NoError(t, err)
				waitSessionStatus(t, client, "ts", smtypes.TrainingSessionStatusStopped)

				stopped, err := client.DescribeTrainingSession(t.Context(), &sagemakersdk.DescribeTrainingSessionInput{
					TrainingSessionName: aws.String("ts"),
				})
				require.NoError(t, err)
				assert.NotNil(t, stopped.TrainingSessionDetail.EndTime)

				_, err = client.DeleteTrainingSession(
					t.Context(),
					&sagemakersdk.DeleteTrainingSessionInput{TrainingSessionName: aws.String("ts")},
				)
				require.NoError(t, err)

				eventually(t, func() bool {
					_, descErr := client.DescribeTrainingSession(
						t.Context(),
						&sagemakersdk.DescribeTrainingSessionInput{
							TrainingSessionName: aws.String("ts"),
						},
					)

					return descErr != nil
				})
			},
		},
		{
			name: "list filters",
			run: func(t *testing.T, client *sagemakersdk.Client) {
				t.Helper()

				for _, n := range []string{"alpha-1", "alpha-2", "beta-1"} {
					_, err := client.CreateTrainingSession(t.Context(), sessionInput(n))
					require.NoError(t, err)
				}

				all, err := client.ListTrainingSessions(t.Context(), &sagemakersdk.ListTrainingSessionsInput{})
				require.NoError(t, err)
				assert.Len(t, all.TrainingSessionSummaries, 3)

				named, err := client.ListTrainingSessions(
					t.Context(),
					&sagemakersdk.ListTrainingSessionsInput{NameContains: aws.String("alpha")},
				)
				require.NoError(t, err)
				assert.Len(t, named.TrainingSessionSummaries, 2)

				none, err := client.ListTrainingSessions(t.Context(), &sagemakersdk.ListTrainingSessionsInput{
					StatusEquals: smtypes.TrainingSessionStatusFailed,
				})
				require.NoError(t, err)
				assert.Empty(t, none.TrainingSessionSummaries)

				paged, err := client.ListTrainingSessions(
					t.Context(),
					&sagemakersdk.ListTrainingSessionsInput{MaxResults: aws.Int32(2)},
				)
				require.NoError(t, err)
				assert.Len(t, paged.TrainingSessionSummaries, 2)
				assert.NotNil(t, paged.NextToken)
			},
		},
		{
			name: "validation",
			run: func(t *testing.T, client *sagemakersdk.Client) {
				t.Helper()

				in := sessionInput("bad")
				in.OutputConfig.S3Location.Path = aws.String("/not/s3")
				_, err := client.CreateTrainingSession(t.Context(), in)
				requireAPIError(t, err, "ValidationException")

				in = sessionInput("bad")
				in.LoraConfig.Rank = aws.Int32(0)
				_, err = client.CreateTrainingSession(t.Context(), in)
				requireAPIError(t, err, "ValidationException")

				in = sessionInput("bad")
				in.ModelPackageGroupArn = aws.String(
					"arn:aws:sagemaker:us-east-1:000000000000:model-package-group/none",
				)
				_, err = client.CreateTrainingSession(t.Context(), in)
				requireAPIError(t, err, "ResourceNotFound")

				_, err = client.CreateTrainingSession(t.Context(), sessionInput("dup"))
				require.NoError(t, err)
				_, err = client.CreateTrainingSession(t.Context(), sessionInput("dup"))
				requireAPIError(t, err, "ResourceInUse")

				_, err = client.StopTrainingSession(
					t.Context(),
					&sagemakersdk.StopTrainingSessionInput{TrainingSessionName: aws.String("ghost")},
				)
				requireAPIError(t, err, "ResourceNotFound")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				tt.run(t, newFastClient(t))
			})
		})
	}
}
