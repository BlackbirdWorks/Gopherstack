package sagemaker

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/awscron"
	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
	"github.com/blackbirdworks/gopherstack/pkgs/store"
)

const (
	execStatusInProgress = "InProgress"
	execStatusCompleted  = "Completed"

	reasonNoTraffic          = "NoTraffic"
	reasonSamplingExcluded   = "SamplingExcludedAll"
	reasonAllUnevaluable     = "AllUnevaluable"
	reasonMostlyUnparsable   = "MostlyUnparsable"
	monitorExecutionDuration = time.Minute
	monitorMaxSettlePerCall  = 200
	monitorMaxCronScan       = 7 * 24 * 60
	cronFieldCount           = 6
	percentDivisor           = 100.0
	failureMajorityDivisor   = 2
	hoursPerDay              = 24
	rateFieldCount           = 2
)

// MonitoredInvocation is one observed call to a monitored endpoint or model.
type MonitoredInvocation struct {
	At        time.Time
	Evaluable bool
}

// MonitoredTraffic reads the invocations of a monitored target (kind is SageMakerEndpoint or BedrockModel).
type MonitoredTraffic interface {
	Invocations(kind, target string) []MonitoredInvocation
}

// SetMonitoredTraffic wires the invocation history that model monitor executions read.
func (b *InMemoryBackend) SetMonitoredTraffic(t MonitoredTraffic) {
	b.mu.Lock("SetMonitoredTraffic")
	defer b.mu.Unlock()

	b.monitoredTraffic = t
}

// ModelMonitorScorerStat is the per-evaluator invocation count of an execution.
type ModelMonitorScorerStat struct {
	EvaluatorArn               string `json:"EvaluatorArn"`
	ScorerInvocationsRun       int64  `json:"ScorerInvocationsRun"`
	ScorerInvocationsSucceeded int64  `json:"ScorerInvocationsSucceeded"`
	ScorerInvocationsFailed    int64  `json:"ScorerInvocationsFailed"`
}

// ModelMonitorExecution is one scheduled run of a model monitor configuration.
type ModelMonitorExecution struct {
	ScheduledAt         awstime.EpochTime        `json:"ScheduledAt"`
	StartedAt           awstime.EpochTime        `json:"StartedAt"`
	EndedAt             awstime.EpochTime        `json:"EndedAt"`
	ConfigArn           string                   `json:"ConfigArn"`
	ConfigName          string                   `json:"ConfigName"`
	Status              string                   `json:"Status"`
	ReasonCode          string                   `json:"ReasonCode,omitempty"`
	FailureReason       string                   `json:"FailureReason,omitempty"`
	EvalCriteriaVersion string                   `json:"EvalCriteriaVersion,omitempty"`
	PerScorer           []ModelMonitorScorerStat `json:"PerScorer,omitempty"`
	ConfigVersion       int64                    `json:"ConfigVersion"`
	TracesRead          int64                    `json:"TracesRead"`
	TracesSampled       int64                    `json:"TracesSampled"`
	ScorerCount         int32                    `json:"ScorerCount"`
}

func modelMonitorExecutionKey(v *ModelMonitorExecution) string {
	return v.ConfigName + "|" + strconv.FormatInt(v.ScheduledAt.Unix(), 10)
}

func (b *InMemoryBackend) modelMonitorExecutionsStore(r string) *store.Table[ModelMonitorExecution] {
	return regionTable(b.registry, b.modelMonitorExecutions, "modelMonitorExecutions", r, modelMonitorExecutionKey)
}

func (b *InMemoryBackend) modelMonitorExecutionsStoreRO(r string) *store.Table[ModelMonitorExecution] {
	return regionTableRO(b.modelMonitorExecutions, r, modelMonitorExecutionKey)
}

func (c *ModelMonitorConfig) criteria() []EvalCriteriaConfig {
	switch {
	case c.EvaluationConfig == nil:
		return nil
	case c.EvaluationConfig.EvalCriteria != nil:
		return []EvalCriteriaConfig{*c.EvaluationConfig.EvalCriteria}
	}

	return c.EvaluationConfig.EvalCriteriaList
}

var rateUnits = map[string]time.Duration{ //nolint:gochecknoglobals // fixed expression units
	"minute": time.Minute, "minutes": time.Minute,
	"hour": time.Hour, "hours": time.Hour,
	"day": hoursPerDay * time.Hour, "days": hoursPerDay * time.Hour,
}

// scheduleTimes lists the times in (from, to] at which expr fires; rate() counts from anchor.
func scheduleTimes(expr string, anchor, from, to time.Time) []time.Time {
	switch {
	case strings.HasPrefix(expr, "rate("):
		f := strings.Fields(strings.TrimSuffix(strings.TrimPrefix(expr, "rate("), ")"))
		if len(f) != rateFieldCount {
			return nil
		}

		n, err := strconv.Atoi(f[0])
		unit, ok := rateUnits[f[1]]

		if err != nil || n < 1 || !ok {
			return nil
		}

		step := time.Duration(n) * unit
		k := int64(1)

		if from.After(anchor) {
			k = int64(from.Sub(anchor)/step) + 1
		}

		var out []time.Time

		for t := anchor.Add(time.Duration(k) * step); !t.After(to); t = t.Add(step) {
			if t.After(from) {
				out = append(out, t)
			}
		}

		return out
	case strings.HasPrefix(expr, "cron("):
		return cronScheduleTimes(strings.Fields(strings.TrimSuffix(strings.TrimPrefix(expr, "cron("), ")")), from, to)
	}

	return nil
}

func cronScheduleTimes(f []string, from, to time.Time) []time.Time {
	if len(f) != cronFieldCount {
		return nil
	}

	end := to.UTC().Truncate(time.Minute)
	start := from.UTC().Truncate(time.Minute).Add(time.Minute)

	if floor := end.Add(-monitorMaxCronScan * time.Minute); start.Before(floor) {
		start = floor
	}

	var out []time.Time

	for t := start; !t.After(end); t = t.Add(time.Minute) {
		if awscron.MatchField(awscron.FieldMinute, f[0], t.Minute(), awscron.MinuteMin, awscron.MinuteMax) &&
			awscron.MatchField(awscron.FieldHour, f[1], t.Hour(), awscron.HourMin, awscron.HourMax) &&
			awscron.MatchField(awscron.FieldMonth, f[3], int(t.Month()), awscron.MonthMin, awscron.MonthMax) &&
			awscron.MatchField(awscron.FieldYear, f[5], t.Year(), awscron.YearMin, awscron.YearMax) &&
			awscron.MatchDayFields(f[2], f[4], t) {
			out = append(out, t)
		}
	}

	return out
}

// sampleCount is how many of read traces a criteria's sampling keeps.
func sampleCount(read int64, s *ModelMonitorSampling) int64 {
	pct, limit := percentDivisor, int64(monitorMaxRecords)

	if s != nil {
		if s.SamplingPercentage != nil {
			pct = *s.SamplingPercentage
		}

		if s.MaxRecords != nil {
			limit = int64(*s.MaxRecords)
		}
	}

	return min(int64(float64(read)*pct/percentDivisor), limit)
}

func (b *InMemoryBackend) newMonitorExecutionLocked(
	c *ModelMonitorConfig, at time.Time, window []MonitoredInvocation,
) *ModelMonitorExecution {
	x := &ModelMonitorExecution{
		ScheduledAt: awstime.NewEpochTime(at), StartedAt: awstime.NewEpochTime(at),
		EndedAt:   awstime.NewEpochTime(at.Add(monitorExecutionDuration)),
		ConfigArn: c.Arn, ConfigName: c.Name, ConfigVersion: c.Version, Status: execStatusCompleted,
		TracesRead: int64(len(window)),
	}

	crit := c.criteria()
	x.ScorerCount = int32(len(crit)) //nolint:gosec // bounded by request validation

	if len(crit) == 0 {
		x.TracesSampled = sampleCount(x.TracesRead, nil)
	}

	var run, failed int64

	for i := range crit {
		n := sampleCount(x.TracesRead, crit[i].Sampling)
		x.TracesSampled = max(x.TracesSampled, n)

		var bad int64

		for _, inv := range window[:n] {
			if !inv.Evaluable {
				bad++
			}
		}

		x.PerScorer = append(x.PerScorer, ModelMonitorScorerStat{
			EvaluatorArn: crit[i].EvalCriteriaArn, ScorerInvocationsRun: n,
			ScorerInvocationsSucceeded: n - bad, ScorerInvocationsFailed: bad,
		})
		run += n
		failed += bad
	}

	if len(crit) > 0 {
		x.EvalCriteriaVersion = crit[0].EvalCriteriaVersion
	}

	switch {
	case x.TracesRead == 0:
		x.ReasonCode = reasonNoTraffic
	case x.TracesSampled == 0:
		x.ReasonCode = reasonSamplingExcluded
	case run > 0 && failed == run:
		x.ReasonCode = reasonAllUnevaluable
	case run > 0 && failed*failureMajorityDivisor > run:
		x.ReasonCode = reasonMostlyUnparsable
	}

	if x.EndedAt.After(time.Now()) {
		x.Status = execStatusInProgress
	}

	return x
}

// settleMonitorExecutionsLocked records the executions of c scheduled since its last settlement, counting the
// monitored target's invocations in each run's window, and completes InProgress ones whose run has ended.
func (b *InMemoryBackend) settleMonitorExecutionsLocked(region string, c *ModelMonitorConfig, now time.Time) {
	tbl := b.modelMonitorExecutionsStore(region)

	for _, x := range tbl.All() {
		if x.ConfigName == c.Name && x.Status == execStatusInProgress && !x.EndedAt.After(now) {
			x.Status = execStatusCompleted
		}
	}

	from := c.ExecutionsSettledThrough.Time
	if from.IsZero() {
		from = c.CreatedAt.Time
	}

	if c.Status != monitorStatusActive || b.monitoredTraffic == nil {
		c.ExecutionsSettledThrough = awstime.NewEpochTime(now)

		return
	}

	times := scheduleTimes(c.ScheduleConfig.ScheduleExpression, c.CreatedAt.Time, from, now)
	if len(times) > monitorMaxSettlePerCall {
		times = times[len(times)-monitorMaxSettlePerCall:]
	}

	tgt := c.MonitoringSource.target()
	invs := b.monitoredTraffic.Invocations(tgt.kind, tgt.name)
	slices.SortFunc(invs, func(x, y MonitoredInvocation) int { return x.At.Compare(y.At) })

	prev := from

	for _, at := range times {
		var window []MonitoredInvocation

		for _, inv := range invs {
			if inv.At.After(prev) && !inv.At.After(at) {
				window = append(window, inv)
			}
		}

		x := b.newMonitorExecutionLocked(c, at, window)
		tbl.Put(x)

		prev = at
	}

	c.ExecutionsSettledThrough = awstime.NewEpochTime(now)
}

func (b *InMemoryBackend) deleteMonitorExecutionsLocked(region, configName string) {
	tbl := b.modelMonitorExecutionsStore(region)

	for _, x := range tbl.All() {
		if x.ConfigName == configName {
			tbl.Delete(modelMonitorExecutionKey(x))
		}
	}
}

// GetModelMonitorExecution returns the execution of a configuration scheduled at scheduledAt.
func (b *InMemoryBackend) GetModelMonitorExecution(
	ctx context.Context, nameOrArn string, scheduledAt time.Time,
) (*ModelMonitorExecution, error) {
	region := getRegion(ctx, b.region)

	b.mu.Lock("GetModelMonitorExecution")
	defer b.mu.Unlock()

	c, err := b.resolveModelMonitorConfigLocked(region, nameOrArn)
	if err != nil {
		return nil, err
	}

	b.settleMonitorExecutionsLocked(region, c, time.Now())

	x, ok := b.modelMonitorExecutionsStoreRO(region).Get(c.Name + "|" + strconv.FormatInt(scheduledAt.Unix(), 10))
	if !ok {
		return nil, resourceNotFound("model monitor execution", fmt.Sprintf("%s at %d", c.Name, scheduledAt.Unix()))
	}

	cp := *x
	cp.PerScorer = slices.Clone(x.PerScorer)

	return &cp, nil
}

// ModelMonitorExecutionFilter filters ListModelMonitorExecutions.
type ModelMonitorExecutionFilter struct {
	ScheduledAfter  *time.Time
	ScheduledBefore *time.Time
	StatusEquals    string
}

// ListModelMonitorExecutions lists a configuration's executions, newest first.
func (b *InMemoryBackend) ListModelMonitorExecutions(
	ctx context.Context, nameOrArn string, f ModelMonitorExecutionFilter, nextToken string, maxResults int32,
) ([]*ModelMonitorExecution, string, error) {
	region := getRegion(ctx, b.region)

	b.mu.Lock("ListModelMonitorExecutions")
	defer b.mu.Unlock()

	c, err := b.resolveModelMonitorConfigLocked(region, nameOrArn)
	if err != nil {
		return nil, "", err
	}

	b.settleMonitorExecutionsLocked(region, c, time.Now())

	var list []*ModelMonitorExecution

	for _, x := range b.modelMonitorExecutionsStoreRO(region).All() {
		switch {
		case x.ConfigName != c.Name,
			f.StatusEquals != "" && x.Status != f.StatusEquals,
			f.ScheduledAfter != nil && !x.ScheduledAt.After(*f.ScheduledAfter),
			f.ScheduledBefore != nil && !x.ScheduledAt.Before(*f.ScheduledBefore):
			continue
		}

		cp := *x
		list = append(list, &cp)
	}

	slices.SortFunc(
		list,
		func(a, c *ModelMonitorExecution) int { return cmp.Compare(c.ScheduledAt.Unix(), a.ScheduledAt.Unix()) },
	)

	page, next := paginateSlice(list, nextToken, maxResults)

	return page, next, nil
}
