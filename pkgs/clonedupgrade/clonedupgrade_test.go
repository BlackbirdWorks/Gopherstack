package clonedupgrade_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/clonedupgrade"
)

func epoch() time.Time { return time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC) }

func started(t *testing.T) *clonedupgrade.State {
	t.Helper()

	s, err := clonedupgrade.Start(epoch(), "OpenSearch_2.3", "OpenSearch_2.5", 24, "c1")
	require.NoError(t, err)

	return s
}

func TestStart(t *testing.T) {
	t.Parallel()

	_, err := clonedupgrade.Start(epoch(), "a", "b", 0, "c")
	require.ErrorIs(t, err, clonedupgrade.ErrInvalid)

	s := started(t)
	assert.Equal(t, "OpenSearch_2.3", s.ServingVersion())
	assert.Equal(t, int32(24), s.RemainingHours(epoch()))

	_, _, ok := s.ScheduledAction()
	assert.False(t, ok)
}

func TestShiftTraffic(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		strategy string
		percent  int32
		cutover  bool
		wantErr  bool
	}{
		{name: "half", strategy: clonedupgrade.StrategyShiftReadTrafficPercent, percent: 50},
		{name: "zero", strategy: clonedupgrade.StrategyShiftReadTrafficPercent, percent: 0},
		{name: "over", strategy: clonedupgrade.StrategyShiftReadTrafficPercent, percent: 101, wantErr: true},
		{name: "negative", strategy: clonedupgrade.StrategyShiftReadTrafficPercent, percent: -1, wantErr: true},
		{name: "strategy", strategy: "bogus", percent: 10, wantErr: true},
		{
			name:     "after cutover",
			strategy: clonedupgrade.StrategyShiftReadTrafficPercent,
			percent:  10,
			cutover:  true,
			wantErr:  true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			s := started(t)
			if tc.cutover {
				_, err := s.Cutover(epoch(), clonedupgrade.TargetClonedCluster, "c2")
				require.NoError(t, err)
			}

			err := s.ShiftTraffic(epoch().Add(time.Minute), tc.strategy, tc.percent, "c3")
			if tc.wantErr {
				require.ErrorIs(t, err, clonedupgrade.ErrInvalid)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.percent, s.ClonePercent)
			assert.Equal(t, "c3", s.ChangeID)
		})
	}
}

func TestCutoverAndRetention(t *testing.T) {
	t.Parallel()

	s := started(t)

	out, err := s.Cutover(epoch(), clonedupgrade.TargetClonedCluster, "c2")
	require.NoError(t, err)
	assert.Equal(t, clonedupgrade.Active, out)
	assert.Equal(t, "OpenSearch_2.5", s.ServingVersion())
	assert.Equal(t, int32(100), s.ClonePercent)

	action, at, ok := s.ScheduledAction()
	require.True(t, ok)
	assert.Equal(t, clonedupgrade.ScheduledDeletePrimary, action)
	assert.Equal(t, epoch().Add(24*time.Hour), at)

	assert.Equal(t, int32(24), s.RemainingHours(epoch()))
	assert.Equal(t, int32(2), s.RemainingHours(epoch().Add(22*time.Hour+time.Minute)))
	assert.Equal(t, clonedupgrade.Active, s.Settle(epoch().Add(23*time.Hour)))
	assert.Equal(t, clonedupgrade.Promoted, s.Settle(epoch().Add(24*time.Hour)))

	_, err = s.Cutover(epoch(), clonedupgrade.TargetPrimaryCluster, "c3")
	require.ErrorIs(t, err, clonedupgrade.ErrInvalid)

	require.NoError(t, s.SetRetention(epoch().Add(time.Hour), 48, "c4"))
	assert.Equal(t, clonedupgrade.Active, s.Settle(epoch().Add(24*time.Hour)))
	require.ErrorIs(t, s.SetRetention(epoch(), 0, "c5"), clonedupgrade.ErrInvalid)
}

func TestCutoverToPrimaryAndActions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		act     func(*clonedupgrade.State) (clonedupgrade.Outcome, error)
		name    string
		want    clonedupgrade.Outcome
		cutover bool
		wantErr bool
	}{
		{
			name: "primary", want: clonedupgrade.Abandoned,
			act: func(s *clonedupgrade.State) (clonedupgrade.Outcome, error) {
				return s.Cutover(epoch(), clonedupgrade.TargetPrimaryCluster, "x")
			},
		},
		{
			name: "bad target", wantErr: true,
			act: func(s *clonedupgrade.State) (clonedupgrade.Outcome, error) {
				return s.Cutover(epoch(), "bogus", "x")
			},
		},
		{
			name: "delete primary", cutover: true, want: clonedupgrade.Promoted,
			act: func(s *clonedupgrade.State) (clonedupgrade.Outcome, error) {
				return s.EndRetention(epoch(), clonedupgrade.ActionDeletePrimary, "x")
			},
		},
		{
			name: "rollback", cutover: true, want: clonedupgrade.Abandoned,
			act: func(s *clonedupgrade.State) (clonedupgrade.Outcome, error) {
				return s.EndRetention(epoch(), clonedupgrade.ActionRollbackToPrimary, "x")
			},
		},
		{
			name: "action before cutover", wantErr: true,
			act: func(s *clonedupgrade.State) (clonedupgrade.Outcome, error) {
				return s.EndRetention(epoch(), clonedupgrade.ActionDeletePrimary, "x")
			},
		},
		{
			name: "bad action", cutover: true, wantErr: true,
			act: func(s *clonedupgrade.State) (clonedupgrade.Outcome, error) {
				return s.EndRetention(epoch(), "bogus", "x")
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			s := started(t)
			if tc.cutover {
				_, err := s.Cutover(epoch(), clonedupgrade.TargetClonedCluster, "c2")
				require.NoError(t, err)
			}

			out, err := tc.act(s)
			if tc.wantErr {
				require.ErrorIs(t, err, clonedupgrade.ErrInvalid)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.want, out)
		})
	}
}
