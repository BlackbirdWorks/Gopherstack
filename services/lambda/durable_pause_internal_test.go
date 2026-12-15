package lambda

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const pauseTestInvokedARN = "arn:aws:lambda:us-east-1:000000000000:function:fn:$LATEST"

func startPauseTestExecution(t *testing.T, s *durableExecutionStore, name string) *DurableExecution {
	t.Helper()

	ex, _, err := s.startOrReuseExecution(pauseTestInvokedARN, pauseTestInvokedARN, "$LATEST", name, nil, []byte(`{}`))
	require.NoError(t, err)

	return ex
}

func deleteErr(s *durableExecutionStore, arn string) error {
	_, err := s.deleteExecution(arn)

	return err
}

func eventTypes(ex *DurableExecution) []string {
	out := make([]string, 0, len(ex.Events))
	for _, ev := range ex.Events {
		out = append(out, ev.EventType)
	}

	return out
}

func TestDurablePauseResumeProgress(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		wantAfterRun DurableExecutionStatus
		wantFinal    DurableExecutionStatus
		wantEvents   []string
		succeeded    bool
		cancelPause  bool
	}{
		{
			name: "success held until resume", succeeded: true,
			wantAfterRun: DurableExecutionStatusPaused, wantFinal: DurableExecutionStatusSucceeded,
			wantEvents: []string{
				eventTypeExecutionStarted,
				eventTypeExecutionPaused,
				eventTypeExecutionResumed,
				eventTypeExecutionSucceeded,
			},
		},
		{
			name: "failure held until resume", succeeded: false,
			wantAfterRun: DurableExecutionStatusPaused, wantFinal: DurableExecutionStatusFailed,
			wantEvents: []string{
				eventTypeExecutionStarted,
				eventTypeExecutionPaused,
				eventTypeExecutionResumed,
				eventTypeExecutionFailed,
			},
		},
		{
			name: "resume cancels pausing", succeeded: true, cancelPause: true,
			wantAfterRun: DurableExecutionStatusSucceeded, wantFinal: DurableExecutionStatusSucceeded,
			wantEvents: []string{
				eventTypeExecutionStarted,
				eventTypeExecutionPaused,
				eventTypeExecutionResumed,
				eventTypeExecutionSucceeded,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := newDurableExecutionStore()
			ex := startPauseTestExecution(t, s, "")

			require.NoError(t, s.pause(ex.ARN, "", nil, true))
			assert.Equal(t, DurableExecutionStatusPausing, ex.Status)

			if tt.cancelPause {
				require.NoError(t, s.resume(ex.ARN, "", nil))
				assert.Equal(t, DurableExecutionStatusRunning, ex.Status)
			}

			s.completeExecution(ex.ARN, tt.succeeded, "out")
			assert.Equal(t, tt.wantAfterRun, ex.Status)

			if !tt.cancelPause {
				assert.True(t, ex.EndTime.IsZero(), "a paused execution must not complete")
				assert.Empty(t, ex.Result)
				require.NoError(t, s.resume(ex.ARN, "", nil))
			}

			assert.Equal(t, tt.wantFinal, ex.Status)
			assert.False(t, ex.EndTime.IsZero())
			assert.Equal(t, tt.wantEvents, eventTypes(ex))

			if tt.succeeded {
				assert.Equal(t, "out", ex.Result)
			}
		})
	}
}

func TestDurablePauseWithoutInflightInvocation(t *testing.T) {
	t.Parallel()

	s := newDurableExecutionStore()
	_, err := s.checkpoint("arn:exec/1", nil)
	require.NoError(t, err)

	require.NoError(t, s.pause("arn:exec/1", "", nil, false))
	assert.Equal(t, DurableExecutionStatusPaused, s.executions["arn:exec/1"].Status)
	assert.False(t, s.executions["arn:exec/1"].Pause.ExecutionTimeoutPaused)

	_, err = s.checkpoint("arn:exec/1", nil)
	require.ErrorIs(t, err, ErrDurableExecutionState)

	require.NoError(t, s.resume("arn:exec/1", "", nil))
	_, err = s.checkpoint("arn:exec/1", nil)
	require.NoError(t, err)
}

func TestDurablePauseErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		wantErr error
		call    func(*durableExecutionStore, string) error
		prepare func(*durableExecutionStore, string)
		name    string
	}{
		{
			name: "pause unknown", wantErr: ErrDurableExecutionNotFound,
			call: func(s *durableExecutionStore, _ string) error { return s.pause("missing", "", nil, true) },
		},
		{
			name: "resume unknown", wantErr: ErrDurableExecutionNotFound,
			call: func(s *durableExecutionStore, _ string) error { return s.resume("missing", "", nil) },
		},
		{
			name: "delete unknown", wantErr: ErrDurableExecutionNotFound,
			call: func(s *durableExecutionStore, _ string) error { return deleteErr(s, "missing") },
		},
		{
			name: "pause twice", wantErr: ErrDurableExecutionState,
			prepare: func(s *durableExecutionStore, arn string) { _ = s.pause(arn, "", nil, true) },
			call:    func(s *durableExecutionStore, arn string) error { return s.pause(arn, "", nil, true) },
		},
		{
			name: "pause finished", wantErr: ErrDurableExecutionState,
			prepare: func(s *durableExecutionStore, arn string) { s.completeExecution(arn, true, "") },
			call:    func(s *durableExecutionStore, arn string) error { return s.pause(arn, "", nil, true) },
		},
		{
			name: "resume running", wantErr: ErrDurableExecutionState,
			call: func(s *durableExecutionStore, arn string) error { return s.resume(arn, "", nil) },
		},
		{
			name: "delete running", wantErr: ErrDurableExecutionState,
			call: deleteErr,
		},
		{
			name: "delete paused", wantErr: ErrDurableExecutionState,
			prepare: func(s *durableExecutionStore, arn string) { _ = s.pause(arn, "", nil, true) },
			call:    deleteErr,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := newDurableExecutionStore()
			ex := startPauseTestExecution(t, s, "")

			if tt.prepare != nil {
				tt.prepare(s, ex.ARN)
			}

			require.ErrorIs(t, tt.call(s, ex.ARN), tt.wantErr)
		})
	}
}

func TestDurablePauseClientToken(t *testing.T) {
	t.Parallel()

	reason := "maintenance"

	tests := []struct {
		second    func(*durableExecutionStore, string) error
		name      string
		elapsed   time.Duration
		wantState bool
	}{
		{
			name:    "same token and parameters",
			second:  func(s *durableExecutionStore, arn string) error { return s.pause(arn, "tok", &reason, true) },
			elapsed: time.Minute,
		},
		{
			name:      "different parameters",
			second:    func(s *durableExecutionStore, arn string) error { return s.pause(arn, "tok", &reason, false) },
			elapsed:   time.Minute,
			wantState: true,
		},
		{
			name:      "token expired",
			second:    func(s *durableExecutionStore, arn string) error { return s.pause(arn, "tok", &reason, true) },
			elapsed:   clientTokenWindow + time.Second,
			wantState: true,
		},
		{
			name:      "different token",
			second:    func(s *durableExecutionStore, arn string) error { return s.pause(arn, "other", &reason, true) },
			elapsed:   time.Minute,
			wantState: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				s := newDurableExecutionStore()
				ex := startPauseTestExecution(t, s, "")

				require.NoError(t, s.pause(ex.ARN, "tok", &reason, true))
				time.Sleep(tt.elapsed)

				err := tt.second(s, ex.ARN)
				if tt.wantState {
					require.ErrorIs(t, err, ErrDurableExecutionState)
				} else {
					require.NoError(t, err)
				}

				assert.Len(t, ex.Events, 2)
			})
		})
	}
}

func TestDurableStopAndDelete(t *testing.T) {
	t.Parallel()

	s := newDurableExecutionStore()
	ex := startPauseTestExecution(t, s, "named")

	require.NoError(t, s.pause(ex.ARN, "", nil, true))
	s.completeExecution(ex.ARN, true, "late")
	require.NotNil(t, ex.Pending)

	_, err := s.stopOutput(ex.ARN, nil)
	require.NoError(t, err)
	assert.Equal(t, DurableExecutionStatusStopped, ex.Status)
	assert.Nil(t, ex.Pending)
	assert.Nil(t, ex.Pause)

	_, err = s.checkpoint(ex.ARN, []DurableOperationUpdate{
		{ID: "cb", Type: string(DurableOperationTypeCallback), Action: operationActionStart},
	})
	require.NoError(t, err)

	at, err := s.deleteExecution(ex.ARN)
	require.NoError(t, err)
	assert.False(t, at.IsZero())
	assert.Empty(t, s.executions)
	assert.Empty(t, s.byName)
	assert.Empty(t, s.callbackOwner)

	reused, isReuse, err := s.startOrReuseExecution(
		pauseTestInvokedARN,
		pauseTestInvokedARN,
		"$LATEST",
		"named",
		nil,
		[]byte(`{"a":1}`),
	)
	require.NoError(t, err)
	assert.False(t, isReuse)
	assert.NotEqual(t, ex.ARN, reused.ARN)
}

func TestDurableSnapshotRestore(t *testing.T) {
	t.Parallel()

	s := newDurableExecutionStore()
	ex := startPauseTestExecution(t, s, "kept")
	reason := "why"

	_, err := s.checkpoint(ex.ARN, []DurableOperationUpdate{
		{ID: "cb", Type: string(DurableOperationTypeCallback), Action: operationActionStart},
	})
	require.NoError(t, err)
	require.NoError(t, s.pause(ex.ARN, "", &reason, true))
	s.completeExecution(ex.ARN, true, "result")

	raw, err := s.snapshot()
	require.NoError(t, err)

	restored := newDurableExecutionStore()
	require.NoError(t, restored.restore(raw))

	got := restored.executions[ex.ARN]
	require.NotNil(t, got)
	assert.Equal(t, DurableExecutionStatusPaused, got.Status)
	assert.Equal(t, "why", *got.Pause.Reason)
	assert.Equal(t, "result", got.Pending.Result)
	assert.Equal(t, ex.ARN, restored.byName["kept"])
	assert.Equal(t, ex.ARN, restored.callbackOwner["cb"])
	assert.False(t, got.inflight)

	require.NoError(t, restored.resume(ex.ARN, "", nil))
	assert.Equal(t, DurableExecutionStatusSucceeded, got.Status)
	assert.Equal(t, int32(len(got.Events)), got.eventSeq)
}
