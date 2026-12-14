package sagemaker

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	"github.com/blackbirdworks/gopherstack/pkgs/store"
)

const (
	leaderboardTypeCustomerModel = "CUSTOMER_MODEL"
	leaderboardSortByMetric      = "METRIC"
	candidateIDHexLen            = 32
)

var leaderboardLabelPattern = regexp.MustCompile(`^[\p{L}\p{N}\s_.:/=+\-@]*$`)

// Leaderboard ranks candidates by the evaluation metrics added to it.
type Leaderboard struct {
	CreationTime     awstime.EpochTime `json:"CreationTime"`
	LastModifiedTime awstime.EpochTime `json:"LastModifiedTime"`
	Tags             map[string]string `json:"Tags,omitempty"`
	idemKey
	Arn             string                      `json:"Arn"`
	Name            string                      `json:"Name"`
	Type            string                      `json:"Type"`
	Description     string                      `json:"Description,omitempty"`
	RequiredMetrics []LeaderboardRequiredMetric `json:"RequiredMetrics,omitempty"`
}

// LeaderboardRequiredMetric lists the metrics expected per evaluation criterion.
type LeaderboardRequiredMetric struct {
	CriterionName string   `json:"CriterionName"`
	MetricNames   []string `json:"MetricNames"`
}

// LeaderboardDimension is one key/value dimension of a candidate configuration.
type LeaderboardDimension struct {
	Key   string `json:"Key"`
	Value string `json:"Value"`
}

// LeaderboardCustomerModelConfig identifies a customer model candidate.
type LeaderboardCustomerModelConfig struct {
	EvalCriteriaArn   string                 `json:"EvalCriteriaArn"`
	ModelRef          string                 `json:"ModelRef"`
	DatasetArn        string                 `json:"DatasetArn,omitempty"`
	PromptTemplateArn string                 `json:"PromptTemplateArn,omitempty"`
	Dimensions        []LeaderboardDimension `json:"Dimensions,omitempty"`
}

// LeaderboardCandidateConfig is the configuration that identifies a candidate.
type LeaderboardCandidateConfig struct {
	CustomerModelConfig *LeaderboardCustomerModelConfig `json:"CustomerModelConfig,omitempty"`
}

// LeaderboardEvaluationResult is one batch of metrics for an evaluation criterion.
type LeaderboardEvaluationResult struct {
	RecordedAt    awstime.EpochTime  `json:"RecordedAt"`
	IngestedAt    *awstime.EpochTime `json:"IngestedAt,omitempty"`
	Metrics       map[string]float64 `json:"Metrics"`
	References    map[string]string  `json:"References,omitempty"`
	CriterionName string             `json:"CriterionName"`
	Producer      string             `json:"Producer,omitempty"`
	SourceID      string             `json:"SourceId,omitempty"`
	SourceURL     string             `json:"SourceUrl,omitempty"`
}

// LeaderboardCandidate is a ranked entry on a leaderboard.
type LeaderboardCandidate struct {
	CreationTime      awstime.EpochTime             `json:"CreationTime"`
	LastModifiedTime  awstime.EpochTime             `json:"LastModifiedTime"`
	Labels            map[string]string             `json:"Labels,omitempty"`
	CandidateConfig   LeaderboardCandidateConfig    `json:"CandidateConfig"`
	LeaderboardArn    string                        `json:"LeaderboardArn"`
	CandidateID       string                        `json:"CandidateId"`
	DisplayName       string                        `json:"DisplayName,omitempty"`
	EvaluationResults []LeaderboardEvaluationResult `json:"EvaluationResults"`
}

func leaderboardKey(v *Leaderboard) string { return v.Arn }
func leaderboardCandidateKey(v *LeaderboardCandidate) string {
	return v.LeaderboardArn + "|" + v.CandidateID
}

func cloneLeaderboard(l *Leaderboard) *Leaderboard {
	cp := *l
	cp.Tags = maps.Clone(l.Tags)
	cp.RequiredMetrics = slices.Clone(l.RequiredMetrics)

	return &cp
}

func cloneLeaderboardCandidate(c *LeaderboardCandidate) *LeaderboardCandidate {
	cp := *c
	cp.Labels = maps.Clone(c.Labels)
	cp.EvaluationResults = slices.Clone(c.EvaluationResults)

	return &cp
}

func (cfg LeaderboardCandidateConfig) validate() error {
	m := cfg.CustomerModelConfig
	if m == nil {
		return validationErr("CandidateConfig.CustomerModelConfig is required")
	}

	if m.EvalCriteriaArn == "" || m.ModelRef == "" {
		return validationErr("CustomerModelConfig requires EvalCriteriaArn and ModelRef")
	}

	for _, d := range m.Dimensions {
		if d.Key == "" || d.Value == "" {
			return validationErr("CustomerModelConfig.Dimensions entries require Key and Value")
		}
	}

	return nil
}

// candidateID derives the stable candidate identity from the configuration.
func (cfg LeaderboardCandidateConfig) candidateID() string {
	canon := cfg
	if m := cfg.CustomerModelConfig; m != nil {
		cm := *m
		cm.Dimensions = slices.Clone(m.Dimensions)
		sort.Slice(cm.Dimensions, func(i, j int) bool {
			if cm.Dimensions[i].Key != cm.Dimensions[j].Key {
				return cm.Dimensions[i].Key < cm.Dimensions[j].Key
			}

			return cm.Dimensions[i].Value < cm.Dimensions[j].Value
		})
		canon.CustomerModelConfig = &cm
	}

	raw, _ := json.Marshal(canon, jsonx.V1())
	sum := sha256.Sum256(raw)

	return hex.EncodeToString(sum[:])[:candidateIDHexLen]
}

func validateLeaderboardLabels(labels map[string]string) error {
	for k, v := range labels {
		if !leaderboardLabelPattern.MatchString(k) || !leaderboardLabelPattern.MatchString(v) {
			return validationErr("label %q contains unsupported characters", k)
		}
	}

	return nil
}

func validateDisplayName(name string) error {
	for _, r := range name {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return validationErr("DisplayName can't contain control or format characters")
		}
	}

	return nil
}

func (b *InMemoryBackend) leaderboardsStore(r string) *store.Table[Leaderboard] {
	return regionTable(b.registry, b.leaderboards, "leaderboards", r, leaderboardKey)
}

func (b *InMemoryBackend) leaderboardsStoreRO(r string) *store.Table[Leaderboard] {
	return regionTableRO(b.leaderboards, r, leaderboardKey)
}

func (b *InMemoryBackend) leaderboardCandidatesStore(r string) *store.Table[LeaderboardCandidate] {
	return regionTable(b.registry, b.leaderboardCandidates, "leaderboardCandidates", r, leaderboardCandidateKey)
}

func (b *InMemoryBackend) leaderboardCandidatesStoreRO(r string) *store.Table[LeaderboardCandidate] {
	return regionTableRO(b.leaderboardCandidates, r, leaderboardCandidateKey)
}

// CreateLeaderboardOptions holds CreateLeaderboard input.
type CreateLeaderboardOptions struct {
	Tags            map[string]string
	Idem            idemKey
	Name            string
	Type            string
	Description     string
	RequiredMetrics []LeaderboardRequiredMetric
}

// CreateLeaderboard creates a leaderboard and returns its ARN.
func (b *InMemoryBackend) CreateLeaderboard(ctx context.Context, opts CreateLeaderboardOptions) (string, error) {
	if opts.Type != leaderboardTypeCustomerModel {
		return "", validationErr("Type must be %s", leaderboardTypeCustomerModel)
	}

	for _, m := range opts.RequiredMetrics {
		if m.CriterionName == "" || len(m.MetricNames) == 0 {
			return "", validationErr("RequiredMetrics entries require CriterionName and MetricNames")
		}
	}

	region := getRegion(ctx, b.region)

	b.mu.Lock("CreateLeaderboard")
	defer b.mu.Unlock()

	tbl := b.leaderboardsStore(region)
	leaderboardARN := arn.Build(sagemakerService, region, b.accountID, "leaderboard/"+opts.Name)

	if cur, ok := tbl.Get(leaderboardARN); ok {
		same, err := opts.Idem.matches(cur.idemKey)
		if err != nil {
			return "", err
		}

		if same {
			return cur.Arn, nil
		}

		return "", resourceAlreadyExists("leaderboard", opts.Name)
	}

	now := awstime.NewEpochTime(time.Now())
	tbl.Put(&Leaderboard{
		Arn:              leaderboardARN,
		Name:             opts.Name,
		Type:             opts.Type,
		Description:      opts.Description,
		RequiredMetrics:  slices.Clone(opts.RequiredMetrics),
		Tags:             mergeTags(nil, opts.Tags),
		CreationTime:     now,
		LastModifiedTime: now,
		idemKey:          opts.Idem,
	})

	return leaderboardARN, nil
}

// GetLeaderboard returns a leaderboard by ARN.
func (b *InMemoryBackend) GetLeaderboard(ctx context.Context, leaderboardARN string) (*Leaderboard, error) {
	region := getRegion(ctx, b.region)

	b.mu.RLock("GetLeaderboard")
	defer b.mu.RUnlock()

	l, ok := b.leaderboardsStoreRO(region).Get(leaderboardARN)
	if !ok {
		return nil, resourceNotFound("leaderboard", leaderboardARN)
	}

	return cloneLeaderboard(l), nil
}

// ListLeaderboards lists leaderboards, newest first.
func (b *InMemoryBackend) ListLeaderboards(
	ctx context.Context, nextToken string, maxResults int32,
) ([]*Leaderboard, string) {
	region := getRegion(ctx, b.region)

	b.mu.RLock("ListLeaderboards")
	defer b.mu.RUnlock()

	all := b.leaderboardsStoreRO(region).All()
	list := make([]*Leaderboard, 0, len(all))

	for _, l := range all {
		list = append(list, cloneLeaderboard(l))
	}

	sort.Slice(list, func(i, j int) bool {
		if !list[i].CreationTime.Equal(list[j].CreationTime.Time) {
			return list[i].CreationTime.After(list[j].CreationTime.Time)
		}

		return list[i].Name < list[j].Name
	})

	return paginateSlice(list, nextToken, maxResults)
}

// DeleteLeaderboard deletes an empty leaderboard.
func (b *InMemoryBackend) DeleteLeaderboard(ctx context.Context, leaderboardARN string) error {
	region := getRegion(ctx, b.region)

	b.mu.Lock("DeleteLeaderboard")
	defer b.mu.Unlock()

	tbl := b.leaderboardsStore(region)
	if _, ok := tbl.Get(leaderboardARN); !ok {
		return resourceNotFound("leaderboard", leaderboardARN)
	}

	if len(b.candidatesOfLocked(region, leaderboardARN)) > 0 {
		return conflictErr("leaderboard %q still has candidates", leaderboardARN)
	}

	tbl.Delete(leaderboardARN)

	return nil
}

func (b *InMemoryBackend) candidatesOfLocked(region, leaderboardARN string) []*LeaderboardCandidate {
	var out []*LeaderboardCandidate

	for _, c := range b.leaderboardCandidatesStoreRO(region).All() {
		if c.LeaderboardArn == leaderboardARN {
			out = append(out, c)
		}
	}

	return out
}

// AddCandidateOptions holds AddCandidate input.
type AddCandidateOptions struct {
	Labels            map[string]string
	LeaderboardArn    string
	DisplayName       string
	CandidateConfig   LeaderboardCandidateConfig
	EvaluationResults []LeaderboardEvaluationResult
}

// AddCandidate adds a candidate, or adds metrics to the existing one with the same configuration.
func (b *InMemoryBackend) AddCandidate(ctx context.Context, opts AddCandidateOptions) (string, error) {
	if err := opts.CandidateConfig.validate(); err != nil {
		return "", err
	}

	if err := firstErr(validateLeaderboardLabels(opts.Labels), validateDisplayName(opts.DisplayName)); err != nil {
		return "", err
	}

	if len(opts.EvaluationResults) == 0 {
		return "", validationErr("EvaluationResults is required")
	}

	for _, e := range opts.EvaluationResults {
		if e.CriterionName == "" || e.Metrics == nil {
			return "", validationErr("EvaluationResults entries require CriterionName and Metrics")
		}
	}

	region := getRegion(ctx, b.region)

	b.mu.Lock("AddCandidate")
	defer b.mu.Unlock()

	lb, ok := b.leaderboardsStore(region).Get(opts.LeaderboardArn)
	if !ok {
		return "", resourceNotFound("leaderboard", opts.LeaderboardArn)
	}

	now := time.Now()
	ingested := awstime.NewEpochTime(now)
	results := slices.Clone(opts.EvaluationResults)

	for i := range results {
		results[i].IngestedAt = &ingested
	}

	id := opts.CandidateConfig.candidateID()
	tbl := b.leaderboardCandidatesStore(region)
	key := opts.LeaderboardArn + "|" + id

	if cur, found := tbl.Get(key); found {
		cur.EvaluationResults = append(cur.EvaluationResults, results...)
		if opts.Labels != nil {
			cur.Labels = maps.Clone(opts.Labels)
		}

		cur.LastModifiedTime = ingested
		lb.LastModifiedTime = ingested

		return id, nil
	}

	tbl.Put(&LeaderboardCandidate{
		LeaderboardArn:    opts.LeaderboardArn,
		CandidateID:       id,
		DisplayName:       opts.DisplayName,
		CandidateConfig:   opts.CandidateConfig,
		EvaluationResults: results,
		Labels:            maps.Clone(opts.Labels),
		CreationTime:      ingested,
		LastModifiedTime:  ingested,
	})
	lb.LastModifiedTime = ingested

	return id, nil
}

// GetCandidate returns a candidate on a leaderboard.
func (b *InMemoryBackend) GetCandidate(
	ctx context.Context,
	leaderboardARN, candidateID string,
) (*LeaderboardCandidate, error) {
	region := getRegion(ctx, b.region)

	b.mu.RLock("GetCandidate")
	defer b.mu.RUnlock()

	c, ok := b.leaderboardCandidatesStoreRO(region).Get(leaderboardARN + "|" + candidateID)
	if !ok {
		return nil, resourceNotFound("candidate", candidateID)
	}

	return cloneLeaderboardCandidate(c), nil
}

// DeleteCandidate removes a candidate and its metrics from a leaderboard.
func (b *InMemoryBackend) DeleteCandidate(ctx context.Context, leaderboardARN, candidateID string) error {
	region := getRegion(ctx, b.region)

	b.mu.Lock("DeleteCandidate")
	defer b.mu.Unlock()

	tbl := b.leaderboardCandidatesStore(region)
	key := leaderboardARN + "|" + candidateID

	if _, ok := tbl.Get(key); !ok {
		return resourceNotFound("candidate", candidateID)
	}

	tbl.Delete(key)

	if lb, ok := b.leaderboardsStore(region).Get(leaderboardARN); ok {
		lb.LastModifiedTime = awstime.NewEpochTime(time.Now())
	}

	return nil
}

// ListCandidatesParams holds ListCandidates input.
type ListCandidatesParams struct {
	SortMetric     *LeaderboardSortMetric
	LeaderboardArn string
	DatasetArn     string
	EvalCriteria   string
	SortBy         string
	SortOrder      string
	NextToken      string
	MaxResults     int32
}

// LeaderboardSortMetric selects the metric to rank by.
type LeaderboardSortMetric struct {
	CriterionName string `json:"CriterionName"`
	MetricName    string `json:"MetricName"`
}

// latestResults reduces a candidate's results to the most recent run per criterion.
func latestResults(results []LeaderboardEvaluationResult) []LeaderboardEvaluationResult {
	latest := map[string]LeaderboardEvaluationResult{}

	for _, r := range results {
		if cur, ok := latest[r.CriterionName]; !ok || !r.RecordedAt.Before(cur.RecordedAt.Time) {
			latest[r.CriterionName] = r
		}
	}

	out := make([]LeaderboardEvaluationResult, 0, len(latest))
	for _, r := range latest {
		out = append(out, r)
	}

	sort.Slice(out, func(i, j int) bool { return out[i].CriterionName < out[j].CriterionName })

	return out
}

func metricValue(c *LeaderboardCandidate, m LeaderboardSortMetric) (float64, bool) {
	for _, r := range latestResults(c.EvaluationResults) {
		if r.CriterionName != m.CriterionName {
			continue
		}

		v, ok := r.Metrics[m.MetricName]

		return v, ok
	}

	return 0, false
}

func candidateMatches(c *LeaderboardCandidate, p ListCandidatesParams) bool {
	m := c.CandidateConfig.CustomerModelConfig
	if m == nil {
		return false
	}

	return (p.DatasetArn == "" || m.DatasetArn == p.DatasetArn) &&
		(p.EvalCriteria == "" || m.EvalCriteriaArn == p.EvalCriteria)
}

// ListCandidates lists a leaderboard's candidates, filtered and sorted.
func (b *InMemoryBackend) ListCandidates(
	ctx context.Context, p ListCandidatesParams,
) ([]*LeaderboardCandidate, string, error) {
	if p.SortBy == leaderboardSortByMetric && p.SortMetric == nil {
		return nil, "", validationErr("SortMetric is required when SortBy is %s", leaderboardSortByMetric)
	}

	region := getRegion(ctx, b.region)

	b.mu.RLock("ListCandidates")
	defer b.mu.RUnlock()

	if _, ok := b.leaderboardsStoreRO(region).Get(p.LeaderboardArn); !ok {
		return nil, "", resourceNotFound("leaderboard", p.LeaderboardArn)
	}

	var list []*LeaderboardCandidate

	for _, c := range b.candidatesOfLocked(region, p.LeaderboardArn) {
		if candidateMatches(c, p) {
			list = append(list, cloneLeaderboardCandidate(c))
		}
	}

	asc := p.SortOrder == "ASCENDING"
	sort.Slice(list, func(i, j int) bool {
		less := compareCandidates(list[i], list[j], p)
		if asc {
			return less
		}

		return compareCandidates(list[j], list[i], p)
	})

	page, next := paginateSlice(list, p.NextToken, p.MaxResults)

	return page, next, nil
}

func compareCandidates(a, c *LeaderboardCandidate, p ListCandidatesParams) bool {
	if p.SortBy == leaderboardSortByMetric {
		av, aok := metricValue(a, *p.SortMetric)
		cv, cok := metricValue(c, *p.SortMetric)

		if aok != cok {
			return !aok
		}

		if av != cv {
			return av < cv
		}
	}

	if !a.CreationTime.Equal(c.CreationTime.Time) {
		return a.CreationTime.Before(c.CreationTime.Time)
	}

	return strings.Compare(a.CandidateID, c.CandidateID) < 0
}
