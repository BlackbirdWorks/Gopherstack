package quicksight_test

import (
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	quicksightsdk "github.com/aws/aws-sdk-go-v2/service/quicksight"
	"github.com/aws/aws-sdk-go-v2/service/quicksight/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func createTestKnowledgeBase(t *testing.T, c *quicksightsdk.Client) string {
	t.Helper()

	out, err := c.CreateKnowledgeBase(t.Context(), &quicksightsdk.CreateKnowledgeBaseInput{
		AwsAccountId:    aws.String(accessLayerAccount),
		KnowledgeBaseId: aws.String("kb-1"),
		Name:            aws.String("kb-1"),
		DataSourceArn:   aws.String("arn:aws:quicksight:us-east-1:000000000000:datasource/ds-1"),
		KnowledgeBaseConfiguration: &types.KnowledgeBaseConfiguration{
			TemplateConfiguration: &types.KbTemplateConfiguration{},
		},
	})
	require.NoError(t, err)

	return aws.ToString(out.KnowledgeBaseArn)
}

func TestKnowledgeBaseRefreshSchedules(t *testing.T) {
	t.Parallel()

	start := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	tests := []struct {
		freq     *types.KnowledgeBaseRefreshFrequency
		name     string
		wantCode string
	}{
		{name: "daily", freq: &types.KnowledgeBaseRefreshFrequency{Interval: types.KbRefreshIntervalDaily}},
		{name: "weekly", freq: &types.KnowledgeBaseRefreshFrequency{
			Interval:     types.KbRefreshIntervalWeekly,
			RefreshOnDay: &types.KnowledgeBaseScheduleRefreshOnEntity{DayOfWeek: types.KbDayOfWeekFriday},
		}},
		{name: "monthly", freq: &types.KnowledgeBaseRefreshFrequency{
			Interval:     types.KbRefreshIntervalMonthly,
			RefreshOnDay: &types.KnowledgeBaseScheduleRefreshOnEntity{DayOfMonth: aws.String("LAST_DAY_OF_MONTH")},
		}},
		{name: "weekly without day", wantCode: "InvalidParameterValueException",
			freq: &types.KnowledgeBaseRefreshFrequency{Interval: types.KbRefreshIntervalWeekly}},
		{
			name:     "monthly out of range",
			wantCode: "InvalidParameterValueException",
			freq: &types.KnowledgeBaseRefreshFrequency{
				Interval:     types.KbRefreshIntervalMonthly,
				RefreshOnDay: &types.KnowledgeBaseScheduleRefreshOnEntity{DayOfMonth: aws.String("31")},
			},
		},
		{name: "hourly", wantCode: "InvalidParameterValueException",
			freq: &types.KnowledgeBaseRefreshFrequency{Interval: types.KbRefreshIntervalHourly}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := newAccessLayerClient(t)
			kbArn := createTestKnowledgeBase(t, c)

			created, err := c.CreateKnowledgeBaseRefreshSchedule(
				t.Context(),
				&quicksightsdk.CreateKnowledgeBaseRefreshScheduleInput{
					AwsAccountId:    aws.String(accessLayerAccount),
					KnowledgeBaseId: aws.String("kb-1"),
					ScheduleId: aws.String(
						"s1",
					),
					ScheduleFrequency: tt.freq,
					StartTime:         aws.Time(start),
					State:             types.ScheduleStateEnabled,
				},
			)
			if tt.wantCode != "" {
				assert.Equal(t, tt.wantCode, apiErrorCode(err))

				return
			}

			require.NoError(t, err)
			assert.Equal(t, kbArn, aws.ToString(created.KnowledgeBaseArn))

			desc, err := c.DescribeKnowledgeBaseRefreshSchedule(
				t.Context(),
				&quicksightsdk.DescribeKnowledgeBaseRefreshScheduleInput{
					AwsAccountId: aws.String(
						accessLayerAccount,
					),
					KnowledgeBaseId: aws.String("kb-1"),
					ScheduleId:      aws.String("s1"),
				},
			)
			require.NoError(t, err)
			assert.Equal(t, tt.freq.Interval, desc.Schedule.ScheduleFrequency.Interval)
			assert.Equal(t, tt.freq.RefreshOnDay, desc.Schedule.ScheduleFrequency.RefreshOnDay)
			assert.True(t, start.Equal(aws.ToTime(desc.Schedule.StartTime)))
			assert.Equal(t, types.ScheduleStateEnabled, desc.Schedule.State)
		})
	}
}

func TestKnowledgeBaseRefreshScheduleLifecycle(t *testing.T) {
	t.Parallel()

	c := newAccessLayerClient(t)
	ctx := t.Context()
	daily := &types.KnowledgeBaseRefreshFrequency{Interval: types.KbRefreshIntervalDaily}
	createTestKnowledgeBase(t, c)

	for _, id := range []string{"b", "a"} {
		_, err := c.CreateKnowledgeBaseRefreshSchedule(ctx, &quicksightsdk.CreateKnowledgeBaseRefreshScheduleInput{
			AwsAccountId: aws.String(accessLayerAccount), KnowledgeBaseId: aws.String("kb-1"),
			ScheduleId: aws.String(id), ScheduleFrequency: daily, State: types.ScheduleStateEnabled,
		})
		require.NoError(t, err)
	}

	_, err := c.CreateKnowledgeBaseRefreshSchedule(ctx, &quicksightsdk.CreateKnowledgeBaseRefreshScheduleInput{
		AwsAccountId: aws.String(accessLayerAccount), KnowledgeBaseId: aws.String("kb-1"),
		ScheduleId: aws.String("a"), ScheduleFrequency: daily, State: types.ScheduleStateEnabled,
	})
	assert.Equal(t, "ResourceExistsException", apiErrorCode(err))

	_, err = c.CreateKnowledgeBaseRefreshSchedule(ctx, &quicksightsdk.CreateKnowledgeBaseRefreshScheduleInput{
		AwsAccountId: aws.String(accessLayerAccount), KnowledgeBaseId: aws.String("missing"),
		ScheduleId: aws.String("a"), ScheduleFrequency: daily, State: types.ScheduleStateEnabled,
	})
	assert.Equal(t, "ResourceNotFoundException", apiErrorCode(err))

	first, err := c.ListKnowledgeBaseRefreshSchedules(ctx, &quicksightsdk.ListKnowledgeBaseRefreshSchedulesInput{
		AwsAccountId: aws.String(accessLayerAccount), KnowledgeBaseId: aws.String("kb-1"), MaxResults: aws.Int32(1),
	})
	require.NoError(t, err)
	require.Len(t, first.ScheduleSummaries, 1)
	require.NotNil(t, first.NextToken)
	assert.Equal(t, "a", aws.ToString(first.ScheduleSummaries[0].ScheduleId))

	_, err = c.UpdateKnowledgeBaseRefreshSchedule(ctx, &quicksightsdk.UpdateKnowledgeBaseRefreshScheduleInput{
		AwsAccountId: aws.String(accessLayerAccount), KnowledgeBaseId: aws.String("kb-1"), ScheduleId: aws.String("a"),
		ScheduleFrequency: daily, State: types.ScheduleStateDisabled,
	})
	require.NoError(t, err)

	desc, err := c.DescribeKnowledgeBaseRefreshSchedule(ctx, &quicksightsdk.DescribeKnowledgeBaseRefreshScheduleInput{
		AwsAccountId: aws.String(accessLayerAccount), KnowledgeBaseId: aws.String("kb-1"), ScheduleId: aws.String("a"),
	})
	require.NoError(t, err)
	assert.Equal(t, types.ScheduleStateDisabled, desc.Schedule.State)

	_, err = c.UpdateKnowledgeBaseRefreshSchedule(ctx, &quicksightsdk.UpdateKnowledgeBaseRefreshScheduleInput{
		AwsAccountId: aws.String(accessLayerAccount), KnowledgeBaseId: aws.String("kb-1"), ScheduleId: aws.String("zz"),
		ScheduleFrequency: daily, State: types.ScheduleStateDisabled,
	})
	assert.Equal(t, "ResourceNotFoundException", apiErrorCode(err))

	_, err = c.DeleteKnowledgeBaseRefreshSchedule(ctx, &quicksightsdk.DeleteKnowledgeBaseRefreshScheduleInput{
		AwsAccountId: aws.String(accessLayerAccount), KnowledgeBaseId: aws.String("kb-1"), ScheduleId: aws.String("a"),
	})
	require.NoError(t, err)

	_, err = c.DeleteKnowledgeBase(ctx, &quicksightsdk.DeleteKnowledgeBaseInput{
		AwsAccountId: aws.String(accessLayerAccount), KnowledgeBaseId: aws.String("kb-1"),
	})
	require.NoError(t, err)

	createTestKnowledgeBase(t, c)

	list, err := c.ListKnowledgeBaseRefreshSchedules(ctx, &quicksightsdk.ListKnowledgeBaseRefreshSchedulesInput{
		AwsAccountId: aws.String(accessLayerAccount), KnowledgeBaseId: aws.String("kb-1"),
	})
	require.NoError(t, err)
	assert.Empty(t, list.ScheduleSummaries, "deleting a knowledge base drops its schedules")
}
