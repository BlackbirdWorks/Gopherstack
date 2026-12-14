package cloudwatch_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/cloudwatch"
)

func TestSetAlarmState_HeldUntilNextPeriod(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		set        string
		offsets    []time.Duration
		wantStates []string
		period     int32
	}{
		{
			name:       "alarm held then reverts",
			set:        "ALARM",
			period:     60,
			offsets:    []time.Duration{time.Second, 30 * time.Second, 2 * time.Minute},
			wantStates: []string{"ALARM", "ALARM", "INSUFFICIENT_DATA"},
		},
		{
			name:       "ok held then reverts",
			set:        "OK",
			period:     300,
			offsets:    []time.Duration{time.Second, 4 * time.Minute, 10 * time.Minute},
			wantStates: []string{"OK", "OK", "INSUFFICIENT_DATA"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := cloudwatch.NewInMemoryBackend()
			require.NoError(t, b.PutMetricAlarm(&cloudwatch.MetricAlarm{
				AlarmName:          "held",
				Namespace:          "Test/Hold",
				MetricName:         "Nothing",
				Statistic:          "Average",
				Period:             tt.period,
				EvaluationPeriods:  1,
				Threshold:          1,
				ComparisonOperator: "GreaterThanThreshold",
				StateValue:         "INSUFFICIENT_DATA",
			}))
			require.NoError(t, b.SetAlarmState(t.Context(), "held", tt.set, "manual", ""))

			base := time.Now()
			for i, off := range tt.offsets {
				b.EvaluateAlarms(t.Context(), base.Add(off))

				pages, _, _, err := b.DescribeAlarms([]string{"held"}, nil, "", "", "", 100, "", "", "")
				require.NoError(t, err)
				require.Len(t, pages.Data, 1)
				assert.Equal(t, tt.wantStates[i], pages.Data[0].StateValue, "tick %d", i)
			}
		})
	}
}
