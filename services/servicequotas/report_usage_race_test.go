package servicequotas_test

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/servicequotas"
)

type constUsage struct{ v float64 }

func (u constUsage) QuotaUsage(_, _, _, _ string) (float64, bool) { return u.v, true }

func TestReportCompletingBetweenUsageReadAndLock(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
	}{
		{name: "usage carried"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			base := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

			var (
				armed atomic.Bool
				calls atomic.Int32
			)

			b := servicequotas.NewInMemoryBackend(testAccount, "us-east-1")
			b.SetLifecycleDelay(time.Second)
			b.SetUsageSource(constUsage{v: 1})
			b.SetClock(func() time.Time {
				if !armed.Load() {
					return base
				}

				if calls.Add(1) == 1 {
					return base.Add(time.Second)
				}

				return base.Add(time.Hour)
			})

			rep, err := b.StartReport(t.Context())
			require.NoError(t, err)

			armed.Store(true)

			rp, err := b.GetReport(t.Context(), rep.ID, "", nil)
			require.NoError(t, err)
			require.NotEmpty(t, rp.Report.Generated)

			var sum float64
			for _, q := range rp.Quotas.Data {
				sum += q.Utilization
			}

			assert.Positive(t, sum, "completed report must carry computed utilization")
		})
	}
}
