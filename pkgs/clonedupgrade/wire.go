package clonedupgrade

import (
	"fmt"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
)

// StatusCompleted is the status reported for traffic shifts and cutovers, which finish at once.
const StatusCompleted = "Completed"

// Request is the UpdateClone body shared by the OpenSearch and Elasticsearch wire formats.
type Request struct {
	CutoverOptions *struct {
		Target string `json:"Target"`
	} `json:"CutoverOptions"`
	RetentionOptions *Retention `json:"RetentionOptions"`
	TrafficSplit     *struct {
		Strategy                string `json:"Strategy"`
		CloneReadTrafficPercent int32  `json:"CloneReadTrafficPercent"`
	} `json:"TrafficSplitOptions"`
}

// Retention is the RetentionOptions union: exactly one member is set.
type Retention struct {
	RetentionInHours *int32 `json:"RetentionInHours,omitempty"`
	RetentionAction  string `json:"RetentionAction,omitempty"`
}

// TrafficPercents is the split of read traffic between the two clusters.
type TrafficPercents struct {
	CloneReadTrafficPercent   int32 `json:"CloneReadTrafficPercent"`
	PrimaryReadTrafficPercent int32 `json:"PrimaryReadTrafficPercent"`
}

// Response is the UpdateClone output without ChangeId and DomainName.
type Response struct {
	CutoverOptions *struct {
		Status string `json:"Status"`
		Target string `json:"Target"`
	} `json:"CutoverOptions,omitempty"`
	RetentionOptions *Retention `json:"RetentionOptions,omitempty"`
	TrafficSplit     *struct {
		Current *TrafficPercents `json:"Current"`
		Target  *TrafficPercents `json:"Target"`
		Status  string           `json:"Status"`
	} `json:"TrafficSplitOptions,omitempty"`
}

// Details is ClonedBlueGreenUpgradeDetails of a change progress status.
type Details struct {
	RetentionInHours *int32           `json:"RetentionInHours"`
	ScheduledAction  *ScheduledAction `json:"ScheduledAction,omitempty"`
	TrafficSplit     *TrafficPercents `json:"TrafficSplit"`
}

// ScheduledAction is the action the service takes on its own.
type ScheduledAction struct {
	Action        string  `json:"Action"`
	ScheduledTime float64 `json:"ScheduledTime"`
}

func percents(clone int32) *TrafficPercents {
	return &TrafficPercents{CloneReadTrafficPercent: clone, PrimaryReadTrafficPercent: MaxPercent - clone}
}

// Describe renders the upgrade as change-progress details.
func (s *State) Describe(now time.Time) Details {
	hours := s.RemainingHours(now)
	d := Details{RetentionInHours: &hours, TrafficSplit: percents(s.ClonePercent)}

	if action, at, ok := s.ScheduledAction(); ok {
		d.ScheduledAction = &ScheduledAction{Action: action, ScheduledTime: awstime.Epoch(at)}
	}

	return d
}

// Apply runs one UpdateClone request on a copy of the state and returns the new state, how the upgrade
// ended (Active while it continues) and the response; the stored state is not modified.
func Apply(st *State, now time.Time, req *Request, changeID string) (*State, Outcome, *Response, error) {
	set := 0

	for _, present := range []bool{req.CutoverOptions != nil, req.RetentionOptions != nil, req.TrafficSplit != nil} {
		if present {
			set++
		}
	}

	if set != 1 {
		return nil, Active, nil, fmt.Errorf(
			"%w: specify exactly one of TrafficSplitOptions, CutoverOptions or RetentionOptions", ErrInvalid)
	}

	next := *st
	resp := &Response{}

	var (
		outcome Outcome
		err     error
	)

	switch {
	case req.TrafficSplit != nil:
		err = next.ShiftTraffic(now, req.TrafficSplit.Strategy, req.TrafficSplit.CloneReadTrafficPercent, changeID)
	case req.CutoverOptions != nil:
		outcome, err = next.Cutover(now, req.CutoverOptions.Target, changeID)
		if err == nil {
			resp.CutoverOptions = &struct {
				Status string `json:"Status"`
				Target string `json:"Target"`
			}{Status: StatusCompleted, Target: req.CutoverOptions.Target}
		}
	default:
		outcome, err = applyRetention(&next, now, req.RetentionOptions, changeID)
	}

	if err != nil {
		return nil, Active, nil, err
	}

	hours := next.RemainingHours(now)
	resp.RetentionOptions = &Retention{RetentionInHours: &hours}
	resp.TrafficSplit = &struct {
		Current *TrafficPercents `json:"Current"`
		Target  *TrafficPercents `json:"Target"`
		Status  string           `json:"Status"`
	}{Current: percents(next.ClonePercent), Status: StatusCompleted, Target: percents(next.TargetPercent)}

	return &next, outcome, resp, nil
}

func applyRetention(s *State, now time.Time, r *Retention, changeID string) (Outcome, error) {
	switch {
	case (r.RetentionInHours != nil) == (r.RetentionAction != ""):
		return Active, fmt.Errorf("%w: specify exactly one of RetentionInHours or RetentionAction", ErrInvalid)
	case r.RetentionInHours != nil:
		return Active, s.SetRetention(now, *r.RetentionInHours, changeID)
	}

	return s.EndRetention(now, r.RetentionAction, changeID)
}
