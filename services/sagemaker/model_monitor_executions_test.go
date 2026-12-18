package sagemaker_test

import (
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	sagemakersdk "github.com/aws/aws-sdk-go-v2/service/sagemaker"
	smtypes "github.com/aws/aws-sdk-go-v2/service/sagemaker/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/sagemaker"
)

type fakeTraffic struct {
	invs []sagemaker.MonitoredInvocation
	mu   sync.Mutex
}

func (f *fakeTraffic) add(inv ...sagemaker.MonitoredInvocation) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.invs = append(f.invs, inv...)
}

func (f *fakeTraffic) Invocations(kind, target string) []sagemaker.MonitoredInvocation {
	f.mu.Lock()
	defer f.mu.Unlock()

	if kind != "SageMakerEndpoint" || target != "ep" {
		return nil
	}

	return slices.Clone(f.invs)
}

func monitorFixture(
	t *testing.T,
	mutate func(*sagemakersdk.CreateModelMonitorConfigInput),
) (*fakeTraffic, *sagemakersdk.Client) {
	t.Helper()

	be, client := newFastBackendClient(t)
	traffic := &fakeTraffic{}
	be.SetMonitoredTraffic(traffic)

	in := monitorInput("mm")
	in.ScheduleConfig = &smtypes.ModelMonitorScheduleConfig{ScheduleExpression: aws.String("rate(1 hour)")}

	if mutate != nil {
		mutate(in)
	}

	_, err := client.CreateModelMonitorConfig(t.Context(), in)
	require.NoError(t, err)

	return traffic, client
}

func fullSampling(in *sagemakersdk.CreateModelMonitorConfigInput) {
	in.EvaluationConfig = &smtypes.EvaluationConfigMemberEvalCriteria{Value: smtypes.EvalCriteriaConfig{
		EvalCriteriaArn: aws.String("arn:aws:sagemaker:us-east-1:000000000000:hub-content/crit"),
		Sampling:        &smtypes.ModelMonitorSampling{SamplingPercentage: aws.Float64(100)},
	}}
}

func TestModelMonitorExecutions(t *testing.T) {
	t.Parallel()

	good := func(at time.Time) sagemaker.MonitoredInvocation {
		return sagemaker.MonitoredInvocation{At: at, Evaluable: true}
	}

	tests := []struct {
		run  func(t *testing.T)
		name string
	}{
		{name: "no traffic", run: func(t *testing.T) {
			t.Helper()

			_, client := monitorFixture(t, nil)
			time.Sleep(3*time.Hour + time.Minute)

			out, err := client.ListModelMonitorExecutions(t.Context(), &sagemakersdk.ListModelMonitorExecutionsInput{
				ModelMonitorConfigNameOrArn: aws.String("mm"),
			})
			require.NoError(t, err)
			require.Len(t, out.ModelMonitorExecutionSummaries, 3)

			s := out.ModelMonitorExecutionSummaries
			assert.True(t, s[0].ScheduledAt.After(*s[1].ScheduledAt), "newest first")

			for _, x := range s {
				assert.Equal(t, smtypes.ModelMonitorExecutionReasonCodeNoTraffic, x.ReasonCode)
				assert.Equal(t, smtypes.ModelMonitorExecutionStatusCompleted, x.Status)
				assert.EqualValues(t, 0, aws.ToInt64(x.TracesSampled))
			}
		}},
		{name: "sampled traffic and scorers", run: func(t *testing.T) {
			t.Helper()

			traffic, client := monitorFixture(t, func(in *sagemakersdk.CreateModelMonitorConfigInput) {
				in.EvaluationConfig = &smtypes.EvaluationConfigMemberEvalCriteria{Value: smtypes.EvalCriteriaConfig{
					EvalCriteriaArn:     aws.String("arn:aws:sagemaker:us-east-1:000000000000:hub-content/crit"),
					EvalCriteriaVersion: aws.String("1.2.3"),
					Sampling:            &smtypes.ModelMonitorSampling{SamplingPercentage: aws.Float64(50)},
				}}
			})

			start := time.Now()
			for i := range 10 {
				traffic.add(good(start.Add(time.Duration(i+1) * time.Minute)))
			}

			traffic.add(
				sagemaker.MonitoredInvocation{At: start.Add(11 * time.Minute)},
				sagemaker.MonitoredInvocation{At: start.Add(12 * time.Minute)},
			)

			time.Sleep(time.Hour + time.Minute)

			list, err := client.ListModelMonitorExecutions(t.Context(), &sagemakersdk.ListModelMonitorExecutionsInput{
				ModelMonitorConfigNameOrArn: aws.String("mm"),
			})
			require.NoError(t, err)
			require.Len(t, list.ModelMonitorExecutionSummaries, 1)
			assert.EqualValues(t, 6, aws.ToInt64(list.ModelMonitorExecutionSummaries[0].TracesSampled))

			got, err := client.GetModelMonitorExecution(t.Context(), &sagemakersdk.GetModelMonitorExecutionInput{
				ModelMonitorConfigNameOrArn: aws.String("mm"),
				ScheduledAt:                 list.ModelMonitorExecutionSummaries[0].ScheduledAt,
			})
			require.NoError(t, err)
			assert.EqualValues(t, 12, aws.ToInt64(got.TracesRead))
			assert.EqualValues(t, 6, aws.ToInt64(got.TracesSampled))
			assert.EqualValues(t, 1, aws.ToInt32(got.ScorerCount))
			assert.EqualValues(t, 6, aws.ToInt64(got.ScorerInvocationsRun))
			assert.EqualValues(t, 6, aws.ToInt64(got.ScorerInvocationsSucceeded))
			assert.Equal(t, "1.2.3", aws.ToString(got.EvalCriteriaVersion))
			assert.EqualValues(t, 1, aws.ToInt64(got.ConfigVersion))
			require.Len(t, got.PerScorer, 1)
			assert.Empty(t, got.ReasonCode)
		}},
		{name: "unevaluable traffic", run: func(t *testing.T) {
			t.Helper()

			traffic, client := monitorFixture(t, fullSampling)
			traffic.add(sagemaker.MonitoredInvocation{At: time.Now().Add(time.Minute)})

			time.Sleep(time.Hour + time.Minute)

			out, err := client.ListModelMonitorExecutions(t.Context(), &sagemakersdk.ListModelMonitorExecutionsInput{
				ModelMonitorConfigNameOrArn: aws.String("mm"),
			})
			require.NoError(t, err)
			require.Len(t, out.ModelMonitorExecutionSummaries, 1)
			assert.Equal(
				t,
				smtypes.ModelMonitorExecutionReasonCodeAllUnevaluable,
				out.ModelMonitorExecutionSummaries[0].ReasonCode,
			)
		}},
		{name: "windows do not overlap", run: func(t *testing.T) {
			t.Helper()

			traffic, client := monitorFixture(t, fullSampling)
			traffic.add(good(time.Now().Add(time.Minute)))

			time.Sleep(2*time.Hour + time.Minute)

			out, err := client.ListModelMonitorExecutions(t.Context(), &sagemakersdk.ListModelMonitorExecutionsInput{
				ModelMonitorConfigNameOrArn: aws.String("mm"),
			})
			require.NoError(t, err)
			require.Len(t, out.ModelMonitorExecutionSummaries, 2)
			assert.EqualValues(t, 0, aws.ToInt64(out.ModelMonitorExecutionSummaries[0].TracesSampled))
			assert.EqualValues(t, 1, aws.ToInt64(out.ModelMonitorExecutionSummaries[1].TracesSampled))
		}},
		{name: "filters and paging", run: func(t *testing.T) {
			t.Helper()

			_, client := monitorFixture(t, nil)
			time.Sleep(3*time.Hour + time.Minute)

			all, err := client.ListModelMonitorExecutions(t.Context(), &sagemakersdk.ListModelMonitorExecutionsInput{
				ModelMonitorConfigNameOrArn: aws.String("mm"),
			})
			require.NoError(t, err)
			require.Len(t, all.ModelMonitorExecutionSummaries, 3)

			mid := all.ModelMonitorExecutionSummaries[1].ScheduledAt

			after, err := client.ListModelMonitorExecutions(t.Context(), &sagemakersdk.ListModelMonitorExecutionsInput{
				ModelMonitorConfigNameOrArn: aws.String("mm"), ScheduledAfter: mid,
			})
			require.NoError(t, err)
			assert.Len(t, after.ModelMonitorExecutionSummaries, 1)

			before, err := client.ListModelMonitorExecutions(t.Context(), &sagemakersdk.ListModelMonitorExecutionsInput{
				ModelMonitorConfigNameOrArn: aws.String("mm"), ScheduledBefore: mid,
			})
			require.NoError(t, err)
			assert.Len(t, before.ModelMonitorExecutionSummaries, 1)

			failed, err := client.ListModelMonitorExecutions(t.Context(), &sagemakersdk.ListModelMonitorExecutionsInput{
				ModelMonitorConfigNameOrArn: aws.String("mm"), StatusEquals: smtypes.ModelMonitorExecutionStatusFailed,
			})
			require.NoError(t, err)
			assert.Empty(t, failed.ModelMonitorExecutionSummaries)

			p := sagemakersdk.NewListModelMonitorExecutionsPaginator(
				client,
				&sagemakersdk.ListModelMonitorExecutionsInput{
					ModelMonitorConfigNameOrArn: aws.String("mm"), MaxResults: aws.Int32(2),
				},
			)

			var n int

			for p.HasMorePages() {
				page, perr := p.NextPage(t.Context())
				require.NoError(t, perr)

				n += len(page.ModelMonitorExecutionSummaries)
			}

			assert.Equal(t, 3, n)
		}},
		{name: "inactive config records nothing", run: func(t *testing.T) {
			t.Helper()

			_, client := monitorFixture(t, nil)
			_, err := client.UpdateModelMonitorConfig(t.Context(), &sagemakersdk.UpdateModelMonitorConfigInput{
				ModelMonitorConfigNameOrArn: aws.String("mm"), Enabled: aws.Bool(false),
			})
			require.NoError(t, err)

			time.Sleep(3 * time.Hour)

			out, err := client.ListModelMonitorExecutions(t.Context(), &sagemakersdk.ListModelMonitorExecutionsInput{
				ModelMonitorConfigNameOrArn: aws.String("mm"),
			})
			require.NoError(t, err)
			assert.Empty(t, out.ModelMonitorExecutionSummaries)
		}},
		{name: "errors", run: func(t *testing.T) {
			t.Helper()

			_, client := monitorFixture(t, nil)
			time.Sleep(time.Hour + time.Minute)

			_, err := client.GetModelMonitorExecution(t.Context(), &sagemakersdk.GetModelMonitorExecutionInput{
				ModelMonitorConfigNameOrArn: aws.String("mm"), ScheduledAt: aws.Time(time.Unix(1, 0)),
			})
			requireAPIError(t, err, "ResourceNotFound")

			_, err = client.ListModelMonitorExecutions(t.Context(), &sagemakersdk.ListModelMonitorExecutionsInput{
				ModelMonitorConfigNameOrArn: aws.String("nope"),
			})
			requireAPIError(t, err, "ResourceNotFound")
		}},
		{name: "cron schedule", run: func(t *testing.T) {
			t.Helper()

			_, client := monitorFixture(t, func(in *sagemakersdk.CreateModelMonitorConfigInput) {
				in.ScheduleConfig = &smtypes.ModelMonitorScheduleConfig{
					ScheduleExpression: aws.String("cron(0/30 * * * ? *)"),
				}
			})
			time.Sleep(2*time.Hour + time.Minute)

			out, err := client.ListModelMonitorExecutions(t.Context(), &sagemakersdk.ListModelMonitorExecutionsInput{
				ModelMonitorConfigNameOrArn: aws.String("mm"),
			})
			require.NoError(t, err)
			assert.GreaterOrEqual(t, len(out.ModelMonitorExecutionSummaries), 4)
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, tt.run)
		})
	}
}
