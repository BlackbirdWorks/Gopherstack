// Package clonedupgrade models a cloned blue/green engine upgrade shared by the OpenSearch and
// Elasticsearch emulators: a cloned cluster on the target version runs next to the primary until
// traffic is shifted, the domain is cut over, and the retention period ends.
package clonedupgrade

import (
	"errors"
	"fmt"
	"math"
	"time"
)

const (
	StrategyShiftReadTrafficPercent = "ShiftReadTrafficPercent"
	TargetClonedCluster             = "ClonedCluster"
	TargetPrimaryCluster            = "PrimaryCluster"
	ActionRollbackToPrimary         = "RollbackToPrimaryCluster"
	ActionDeletePrimary             = "DeletePrimaryCluster"
	ScheduledDeletePrimary          = "DeletePrimaryCluster"

	MaxPercent = 100
	MinHours   = 1
)

// ErrInvalid marks a request the upgrade state rejects (a ValidationException on the wire).
var ErrInvalid = errors.New("invalid cloned upgrade request")

// State is one cloned upgrade in progress; zero outcome means still active.
type State struct {
	StartedAt       time.Time `json:"startedAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
	CutoverAt       time.Time `json:"cutoverAt,omitzero"`
	ChangeID        string    `json:"changeId"`
	PreviousVersion string    `json:"previousVersion"`
	TargetVersion   string    `json:"targetVersion"`
	CutoverTarget   string    `json:"cutoverTarget,omitempty"`
	RetentionHours  int32     `json:"retentionHours"`
	ClonePercent    int32     `json:"clonePercent"`
	TargetPercent   int32     `json:"targetPercent"`
}

// Outcome says how a finished upgrade ended.
type Outcome int

const (
	// Active means the upgrade is still in progress.
	Active Outcome = iota
	// Promoted means the cloned cluster now serves the domain and the primary is gone.
	Promoted
	// Abandoned means the primary cluster kept serving and the clone was dropped.
	Abandoned
)

// Start begins an upgrade; retentionHours below one is rejected.
func Start(now time.Time, previous, target string, retentionHours int32, changeID string) (*State, error) {
	if retentionHours < MinHours {
		return nil, fmt.Errorf("%w: RetentionInHours must be at least %d", ErrInvalid, MinHours)
	}

	return &State{
		StartedAt: now, UpdatedAt: now, ChangeID: changeID, PreviousVersion: previous,
		TargetVersion: target, RetentionHours: retentionHours,
	}, nil
}

func (s *State) cutOver() bool {
	return s.CutoverTarget == TargetClonedCluster && !s.CutoverAt.IsZero()
}

// ServingVersion is the engine version the domain reports.
func (s *State) ServingVersion() string {
	if s.cutOver() {
		return s.TargetVersion
	}

	return s.PreviousVersion
}

func (s *State) touch(now time.Time, changeID string) {
	s.UpdatedAt, s.ChangeID = now, changeID
}

// Settle ends the upgrade once the retention period after cutover has elapsed.
func (s *State) Settle(now time.Time) Outcome {
	if s.cutOver() && !now.Before(s.retentionEnd()) {
		return Promoted
	}

	return Active
}

func (s *State) retentionEnd() time.Time {
	return s.CutoverAt.Add(time.Duration(s.RetentionHours) * time.Hour)
}

// ShiftTraffic moves the clone's share of read traffic; only before cutover.
func (s *State) ShiftTraffic(now time.Time, strategy string, percent int32, changeID string) error {
	switch {
	case strategy != StrategyShiftReadTrafficPercent:
		return fmt.Errorf("%w: Strategy must be %s", ErrInvalid, StrategyShiftReadTrafficPercent)
	case percent < 0 || percent > MaxPercent:
		return fmt.Errorf("%w: CloneReadTrafficPercent must be between 0 and %d", ErrInvalid, MaxPercent)
	case s.cutOver():
		return fmt.Errorf("%w: traffic cannot be shifted after cutover", ErrInvalid)
	}

	s.ClonePercent, s.TargetPercent = percent, percent
	s.touch(now, changeID)

	return nil
}

// Cutover makes the clone serve the domain, or keeps the primary and ends the upgrade.
func (s *State) Cutover(now time.Time, target, changeID string) (Outcome, error) {
	switch {
	case target != TargetClonedCluster && target != TargetPrimaryCluster:
		return Active, fmt.Errorf("%w: Target must be %s or %s", ErrInvalid, TargetClonedCluster, TargetPrimaryCluster)
	case s.cutOver():
		return Active, fmt.Errorf("%w: the domain has already cut over", ErrInvalid)
	}

	s.touch(now, changeID)
	s.CutoverTarget = target

	if target == TargetPrimaryCluster {
		return Abandoned, nil
	}

	s.CutoverAt, s.ClonePercent, s.TargetPercent = now, MaxPercent, MaxPercent

	return Active, nil
}

// SetRetention changes the retention period; the clock restarts from the cutover.
func (s *State) SetRetention(now time.Time, hours int32, changeID string) error {
	if hours < MinHours {
		return fmt.Errorf("%w: RetentionInHours must be at least %d", ErrInvalid, MinHours)
	}

	s.RetentionHours = hours
	s.touch(now, changeID)

	return nil
}

// EndRetention ends the retention period now; valid only after cutover.
func (s *State) EndRetention(now time.Time, action, changeID string) (Outcome, error) {
	switch {
	case action != ActionRollbackToPrimary && action != ActionDeletePrimary:
		return Active, fmt.Errorf("%w: RetentionAction must be %s or %s",
			ErrInvalid, ActionRollbackToPrimary, ActionDeletePrimary)
	case !s.cutOver():
		return Active, fmt.Errorf("%w: RetentionAction is valid only after cutover completes", ErrInvalid)
	}

	s.touch(now, changeID)

	if action == ActionRollbackToPrimary {
		return Abandoned, nil
	}

	return Promoted, nil
}

// RemainingHours is the retention left after cutover, rounded up, or the configured hours before it.
func (s *State) RemainingHours(now time.Time) int32 {
	if !s.cutOver() {
		return s.RetentionHours
	}

	left := s.retentionEnd().Sub(now)
	if left <= 0 {
		return 0
	}

	return int32(min((left+time.Hour-1)/time.Hour, math.MaxInt32))
}

// ScheduledAction is the action the service takes on its own and when; ok is false when none is pending.
func (s *State) ScheduledAction() (string, time.Time, bool) {
	if s.cutOver() {
		return ScheduledDeletePrimary, s.retentionEnd(), true
	}

	return "", time.Time{}, false
}
