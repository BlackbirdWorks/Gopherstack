package sagemaker_test

import (
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	sagemakersdk "github.com/aws/aws-sdk-go-v2/service/sagemaker"
	smtypes "github.com/aws/aws-sdk-go-v2/service/sagemaker/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testCandidateConfig(model string) *smtypes.LeaderboardCandidateConfig {
	return &smtypes.LeaderboardCandidateConfig{
		CustomerModelConfig: &smtypes.LeaderboardCustomerModelConfig{
			EvalCriteriaArn: aws.String("arn:aws:sagemaker:us-east-1:000000000000:hub-content/crit"),
			ModelRef:        aws.String(model),
			DatasetArn:      aws.String("arn:aws:sagemaker:us-east-1:000000000000:hub-content/ds"),
		},
	}
}

func testEvalResults(accuracy float64) []smtypes.LeaderboardEvaluationResult {
	return []smtypes.LeaderboardEvaluationResult{{
		CriterionName: aws.String("quality"),
		Metrics:       map[string]float64{"accuracy": accuracy},
		RecordedAt:    aws.Time(time.Unix(1_700_000_000, 0)),
	}}
}

func createTestLeaderboard(t *testing.T, client *sagemakersdk.Client, name string) string {
	t.Helper()

	out, err := client.CreateLeaderboard(t.Context(), &sagemakersdk.CreateLeaderboardInput{
		Name: aws.String(name),
		Type: smtypes.LeaderboardTypeCustomerModel,
		RequiredMetrics: []smtypes.LeaderboardRequiredMetric{
			{CriterionName: aws.String("quality"), MetricNames: []string{"accuracy"}},
		},
		Tags: []smtypes.Tag{{Key: aws.String("team"), Value: aws.String("ml")}},
	})
	require.NoError(t, err)

	return aws.ToString(out.Arn)
}

func TestLeaderboardLifecycle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		run  func(t *testing.T, client *sagemakersdk.Client)
		name string
	}{
		{
			name: "create get list delete",
			run: func(t *testing.T, client *sagemakersdk.Client) {
				t.Helper()

				lbARN := createTestLeaderboard(t, client, "lb1")

				got, err := client.GetLeaderboard(
					t.Context(),
					&sagemakersdk.GetLeaderboardInput{Arn: aws.String(lbARN)},
				)
				require.NoError(t, err)
				assert.Equal(t, "lb1", aws.ToString(got.Name))
				assert.Equal(t, smtypes.LeaderboardTypeCustomerModel, got.Type)
				require.Len(t, got.RequiredMetrics, 1)
				require.Len(t, got.Tags, 1)

				list, err := client.ListLeaderboards(t.Context(), &sagemakersdk.ListLeaderboardsInput{})
				require.NoError(t, err)
				require.Len(t, list.Items, 1)
				assert.Equal(t, lbARN, aws.ToString(list.Items[0].Arn))

				tags, err := client.ListTags(t.Context(), &sagemakersdk.ListTagsInput{ResourceArn: aws.String(lbARN)})
				require.NoError(t, err)
				require.Len(t, tags.Tags, 1)

				_, err = client.DeleteLeaderboard(
					t.Context(),
					&sagemakersdk.DeleteLeaderboardInput{Arn: aws.String(lbARN)},
				)
				require.NoError(t, err)

				_, err = client.GetLeaderboard(t.Context(), &sagemakersdk.GetLeaderboardInput{Arn: aws.String(lbARN)})
				requireAPIError(t, err, "ResourceNotFound")
			},
		},
		{
			name: "duplicate name",
			run: func(t *testing.T, client *sagemakersdk.Client) {
				t.Helper()

				createTestLeaderboard(t, client, "dup")

				_, err := client.CreateLeaderboard(t.Context(), &sagemakersdk.CreateLeaderboardInput{
					Name: aws.String("dup"), Type: smtypes.LeaderboardTypeCustomerModel,
				})
				requireAPIError(t, err, "ResourceAlreadyExists")
			},
		},
		{
			name: "delete with candidates conflicts",
			run: func(t *testing.T, client *sagemakersdk.Client) {
				t.Helper()

				lbARN := createTestLeaderboard(t, client, "busy")
				add, err := client.AddCandidate(t.Context(), &sagemakersdk.AddCandidateInput{
					LeaderboardArn: aws.String(lbARN), CandidateConfig: testCandidateConfig("m1"),
					EvaluationResults: testEvalResults(0.5),
				})
				require.NoError(t, err)

				_, err = client.DeleteLeaderboard(
					t.Context(),
					&sagemakersdk.DeleteLeaderboardInput{Arn: aws.String(lbARN)},
				)
				requireAPIError(t, err, "ConflictException")

				_, err = client.DeleteCandidate(t.Context(), &sagemakersdk.DeleteCandidateInput{
					LeaderboardArn: aws.String(lbARN), CandidateId: add.CandidateId,
				})
				require.NoError(t, err)

				_, err = client.DeleteLeaderboard(
					t.Context(),
					&sagemakersdk.DeleteLeaderboardInput{Arn: aws.String(lbARN)},
				)
				require.NoError(t, err)
			},
		},
		{
			name: "missing leaderboard",
			run: func(t *testing.T, client *sagemakersdk.Client) {
				t.Helper()

				_, err := client.AddCandidate(t.Context(), &sagemakersdk.AddCandidateInput{
					LeaderboardArn:  aws.String("arn:aws:sagemaker:us-east-1:000000000000:leaderboard/none"),
					CandidateConfig: testCandidateConfig("m1"), EvaluationResults: testEvalResults(1),
				})
				requireAPIError(t, err, "ResourceNotFound")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tt.run(t, newFastClient(t))
		})
	}
}

func TestLeaderboardCandidates(t *testing.T) {
	t.Parallel()

	tests := []struct {
		run  func(t *testing.T, client *sagemakersdk.Client, lbARN string)
		name string
	}{
		{
			name: "same config same id and metrics merge",
			run: func(t *testing.T, client *sagemakersdk.Client, lbARN string) {
				t.Helper()

				first, err := client.AddCandidate(t.Context(), &sagemakersdk.AddCandidateInput{
					LeaderboardArn: aws.String(lbARN), CandidateConfig: testCandidateConfig("m1"),
					EvaluationResults: testEvalResults(0.5), DisplayName: aws.String("first"),
					Labels: map[string]string{"stage": "a"},
				})
				require.NoError(t, err)

				second, err := client.AddCandidate(t.Context(), &sagemakersdk.AddCandidateInput{
					LeaderboardArn: aws.String(lbARN), CandidateConfig: testCandidateConfig("m1"),
					EvaluationResults: []smtypes.LeaderboardEvaluationResult{{
						CriterionName: aws.String("safety"), Metrics: map[string]float64{"score": 1},
						RecordedAt: aws.Time(time.Unix(1_700_000_100, 0)),
					}},
					DisplayName: aws.String("ignored"),
				})
				require.NoError(t, err)
				assert.Equal(t, aws.ToString(first.CandidateId), aws.ToString(second.CandidateId))

				got, err := client.GetCandidate(t.Context(), &sagemakersdk.GetCandidateInput{
					LeaderboardArn: aws.String(lbARN), CandidateId: first.CandidateId,
				})
				require.NoError(t, err)
				assert.Equal(t, "first", aws.ToString(got.DisplayName))
				assert.Equal(t, map[string]string{"stage": "a"}, got.Labels)
				assert.Len(t, got.EvaluationResults, 2)
				assert.NotNil(t, got.EvaluationResults[0].IngestedAt)
			},
		},
		{
			name: "sort by metric and filter",
			run: func(t *testing.T, client *sagemakersdk.Client, lbARN string) {
				t.Helper()

				for model, acc := range map[string]float64{"low": 0.1, "high": 0.9, "mid": 0.5} {
					_, err := client.AddCandidate(t.Context(), &sagemakersdk.AddCandidateInput{
						LeaderboardArn: aws.String(lbARN), CandidateConfig: testCandidateConfig(model),
						EvaluationResults: testEvalResults(acc), DisplayName: aws.String(model),
					})
					require.NoError(t, err)
				}

				list, err := client.ListCandidates(t.Context(), &sagemakersdk.ListCandidatesInput{
					LeaderboardArn: aws.String(lbARN), SortBy: smtypes.LeaderboardSortByMetric,
					SortMetric: &smtypes.LeaderboardSortMetric{
						CriterionName: aws.String("quality"), MetricName: aws.String("accuracy"),
					},
					SortOrder: smtypes.LeaderboardSortOrderDescending,
				})
				require.NoError(t, err)
				require.Len(t, list.Items, 3)
				assert.Equal(t, "high", aws.ToString(list.Items[0].DisplayName))
				assert.Equal(t, "low", aws.ToString(list.Items[2].DisplayName))

				none, err := client.ListCandidates(t.Context(), &sagemakersdk.ListCandidatesInput{
					LeaderboardArn: aws.String(lbARN),
					Filters:        &smtypes.LeaderboardCandidateFilters{DatasetArn: aws.String("other")},
				})
				require.NoError(t, err)
				assert.Empty(t, none.Items)

				paged, err := client.ListCandidates(t.Context(), &sagemakersdk.ListCandidatesInput{
					LeaderboardArn: aws.String(lbARN), MaxResults: aws.Int32(2),
				})
				require.NoError(t, err)
				assert.Len(t, paged.Items, 2)
				assert.NotNil(t, paged.NextToken)
			},
		},
		{
			name: "metric sort needs metric",
			run: func(t *testing.T, client *sagemakersdk.Client, lbARN string) {
				t.Helper()

				_, err := client.ListCandidates(t.Context(), &sagemakersdk.ListCandidatesInput{
					LeaderboardArn: aws.String(lbARN), SortBy: smtypes.LeaderboardSortByMetric,
				})
				requireAPIError(t, err, "ValidationException")
			},
		},
		{
			name: "invalid labels and config",
			run: func(t *testing.T, client *sagemakersdk.Client, lbARN string) {
				t.Helper()

				_, err := client.AddCandidate(t.Context(), &sagemakersdk.AddCandidateInput{
					LeaderboardArn: aws.String(lbARN), CandidateConfig: testCandidateConfig("m"),
					EvaluationResults: testEvalResults(1), Labels: map[string]string{"bad": "v!"},
				})
				requireAPIError(t, err, "ValidationException")

				_, err = client.AddCandidate(t.Context(), &sagemakersdk.AddCandidateInput{
					LeaderboardArn: aws.String(lbARN), CandidateConfig: &smtypes.LeaderboardCandidateConfig{},
					EvaluationResults: testEvalResults(1),
				})
				requireAPIError(t, err, "ValidationException")
			},
		},
		{
			name: "get missing candidate",
			run: func(t *testing.T, client *sagemakersdk.Client, lbARN string) {
				t.Helper()

				_, err := client.GetCandidate(t.Context(), &sagemakersdk.GetCandidateInput{
					LeaderboardArn: aws.String(lbARN), CandidateId: aws.String("nope"),
				})
				requireAPIError(t, err, "ResourceNotFound")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := newFastClient(t)
			tt.run(t, client, createTestLeaderboard(t, client, "lb"))
		})
	}
}
