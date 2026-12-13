package azurefunctions

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSetJobStatus_CancelledCtxKeepsStop(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		from      string
		to        string
		want      string
		cancelled bool
	}{
		{name: "late pending after stop", from: jobStatusStopped, to: jobStatusPending,
			want: jobStatusStopped, cancelled: true},
		{name: "late running after stop", from: jobStatusStopped, to: jobStatusRunning,
			want: jobStatusStopped, cancelled: true},
		{name: "late init after stop", from: jobStatusStopped, to: jobStatusInit,
			want: jobStatusStopped, cancelled: true},
		{name: "stopped write after cancel", from: jobStatusRunning, to: jobStatusStopped,
			want: jobStatusStopped, cancelled: true},
		{name: "live ctx transitions", from: jobStatusRunning, to: jobStatusPending, want: jobStatusPending},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := NewInMemoryBackend()
			j := &contJob{status: tt.from}
			b.apps["app"] = &app{cont: map[string]*contJob{"w": j}}

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			if tt.cancelled {
				cancel()
			}

			b.setJobStatus(ctx, "app", "w", j, tt.to)

			b.mu.RLock("test")
			defer b.mu.RUnlock()

			require.Same(t, j, b.apps["app"].cont["w"])
			assert.Equal(t, tt.want, j.status)
		})
	}
}
