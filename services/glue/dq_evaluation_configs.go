package glue

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

const (
	dqEvalModeConfig        = "EVALUATION_CONFIG"
	dqEvalLevelCatalog      = "CATALOG"
	dqEvalLevelDatabase     = "DATABASE"
	dqEvalLevelTable        = "TABLE"
	dqEvalTriggerOnce       = "ONCE"
	dqEvalTriggerSchedule   = "SCHEDULE"
	dqEvalManagedSimple     = "SIMPLE"
	dqEvalDefaultWorkers    = 5
	dqEvalDefaultTimeout    = 2880
	dqEvalMaxScheduleLength = 256
)

const dqEvalNone = "NONE"

func dqEvalLevels() []string {
	return []string{dqEvalLevelCatalog, dqEvalLevelDatabase, dqEvalLevelTable}
}

func dqEvalTriggers() []string {
	return []string{dqEvalTriggerOnce, dqEvalTriggerSchedule, "METADATA_CHANGE"}
}

func dqEvalManaged() []string { return []string{dqEvalManagedSimple, "ADVANCED"} }

// DQEvalConfigGlueTables is the DataQualityEvaluationConfigGlueTables shape.
type DQEvalConfigGlueTables struct {
	AdditionalOptions  map[string]string `json:"AdditionalOptions,omitempty"`
	CatalogID          string            `json:"CatalogId"`
	ConnectionName     string            `json:"ConnectionName,omitempty"`
	DatabaseName       string            `json:"DatabaseName,omitempty"`
	PreProcessingQuery string            `json:"PreProcessingQuery,omitempty"`
	TableNamePattern   string            `json:"TableNamePattern,omitempty"`
}

// DQEvalConfigDataSource is the DataQualityEvaluationConfigDataSource shape.
type DQEvalConfigDataSource struct {
	GlueTables *DQEvalConfigGlueTables `json:"GlueTables,omitempty"`
}

// DataQualityEvaluationConfig is a stored data quality evaluation configuration.
type DataQualityEvaluationConfig struct {
	DataSource            *DQEvalConfigDataSource          `json:"DataSource"`
	AdditionalDataSources map[string]DataQualityDataSource `json:"AdditionalDataSources,omitempty"`
	AdditionalRunOptions  jsontext.Value                   `json:"AdditionalRunOptions,omitempty"`
	Tags                  map[string]string                `json:"-"`
	Name                  string                           `json:"Name"`
	Role                  string                           `json:"Role"`
	Level                 string                           `json:"Level"`
	RulesetName           string                           `json:"RulesetName,omitempty"`
	ManagedRulesetName    string                           `json:"ManagedRulesetName,omitempty"`
	ScheduleExpression    string                           `json:"ScheduleExpression,omitempty"`
	ClientToken           string                           `json:"ClientToken,omitempty"`
	Triggers              []string                         `json:"Triggers"`
	StartAt               float64                          `json:"StartAt,omitempty"`
	EndAt                 float64                          `json:"EndAt,omitempty"`
	CreatedOn             float64                          `json:"CreatedOn"`
	LastModifiedOn        float64                          `json:"LastModifiedOn"`
	NumberOfWorkers       int32                            `json:"NumberOfWorkers"`
	Timeout               int32                            `json:"Timeout"`
	PauseRuns             bool                             `json:"PauseRuns"`
}

func dqEvalConfigKeyFn(v *DataQualityEvaluationConfig) string { return v.Name }

func (b *InMemoryBackend) dqEvalConfigARN(name string) string {
	return arn.Build("glue", b.region, b.accountID, "dataQualityEvaluationConfig/"+name)
}

func (b *InMemoryBackend) findDQEvalConfigByARN(resourceARN string) *DataQualityEvaluationConfig {
	name := glueResourceName(resourceARN, "dataQualityEvaluationConfig")
	if name == "" {
		return nil
	}
	c, ok := b.dqEvalConfigs.Get(name)
	if !ok {
		return nil
	}

	return c
}

func cloneDQEvalConfig(c *DataQualityEvaluationConfig) *DataQualityEvaluationConfig {
	cp := *c
	cp.Tags = maps.Clone(c.Tags)
	cp.Triggers = slices.Clone(c.Triggers)
	cp.AdditionalRunOptions = slices.Clone(c.AdditionalRunOptions)
	cp.AdditionalDataSources = maps.Clone(c.AdditionalDataSources)
	if c.DataSource != nil && c.DataSource.GlueTables != nil {
		gt := *c.DataSource.GlueTables
		gt.AdditionalOptions = maps.Clone(gt.AdditionalOptions)
		cp.DataSource = &DQEvalConfigDataSource{GlueTables: &gt}
	}

	return &cp
}

func (b *InMemoryBackend) normalizeDQEvalRole(role string) string {
	if strings.HasPrefix(role, "arn:") {
		return role
	}

	return arn.Build("iam", b.region, b.accountID, "role/"+role)
}

func validateDQEvalDataSource(level string, ds *DQEvalConfigDataSource) error {
	if ds == nil || ds.GlueTables == nil || ds.GlueTables.CatalogID == "" {
		return fmt.Errorf("%w: DataSource.GlueTables.CatalogId is required", ErrValidation)
	}
	gt := ds.GlueTables
	switch level {
	case dqEvalLevelCatalog:
		if gt.DatabaseName != "" {
			return fmt.Errorf("%w: a CATALOG level configuration can't name a database", ErrValidation)
		}
	case dqEvalLevelDatabase:
		if gt.DatabaseName == "" {
			return fmt.Errorf("%w: a DATABASE level configuration requires DatabaseName", ErrValidation)
		}
	case dqEvalLevelTable:
		if gt.DatabaseName == "" || gt.TableNamePattern == "" {
			return fmt.Errorf(
				"%w: a TABLE level configuration requires DatabaseName and TableNamePattern",
				ErrValidation,
			)
		}
	}

	return nil
}

func validateDQEvalRunOptions(raw jsontext.Value) error {
	if len(raw) == 0 {
		return nil
	}
	var opts struct {
		CompositeRuleEvaluationMethod string `json:"CompositeRuleEvaluationMethod"`
		ObservationMode               string `json:"ObservationMode"`
		ObservationScope              string `json:"ObservationScope"`
	}
	if err := json.Unmarshal(raw, &opts, jsonx.V1()); err != nil {
		return fmt.Errorf("%w: AdditionalRunOptions is malformed", ErrValidation)
	}
	enums := []struct {
		name, val string
		allowed   []string
	}{
		{"CompositeRuleEvaluationMethod", opts.CompositeRuleEvaluationMethod, []string{"COLUMN", "ROW"}},
		{"ObservationMode", opts.ObservationMode, []string{"SCHEDULED", "FIXED"}},
		{"ObservationScope", opts.ObservationScope, []string{"ALL", dqEvalNone}},
	}
	for _, e := range enums {
		if e.val != "" && !slices.Contains(e.allowed, e.val) {
			return fmt.Errorf("%w: invalid %s %q", ErrValidation, e.name, e.val)
		}
	}

	return nil
}

func validateDQEvalSchedule(c *DataQualityEvaluationConfig) error {
	if !slices.Contains(c.Triggers, dqEvalTriggerSchedule) {
		if c.ScheduleExpression != "" {
			return fmt.Errorf("%w: ScheduleExpression requires the SCHEDULE trigger", ErrValidation)
		}
		if c.StartAt != 0 || c.EndAt != 0 {
			return fmt.Errorf("%w: StartAt and EndAt require the SCHEDULE trigger", ErrValidation)
		}

		return nil
	}
	expr := c.ScheduleExpression
	validForm := (strings.HasPrefix(expr, "cron(") || strings.HasPrefix(expr, "rate(")) && strings.HasSuffix(expr, ")")
	if !validForm || len(expr) > dqEvalMaxScheduleLength {
		return fmt.Errorf("%w: ScheduleExpression must be a cron(...) or rate(...) expression", ErrValidation)
	}
	if c.StartAt != 0 && c.EndAt != 0 && c.EndAt <= c.StartAt {
		return fmt.Errorf("%w: EndAt must be after StartAt", ErrValidation)
	}

	return nil
}

func (b *InMemoryBackend) validateDQEvalConfigLocked(c *DataQualityEvaluationConfig) error {
	if !slices.Contains(dqEvalLevels(), c.Level) {
		return fmt.Errorf("%w: Level must be CATALOG, DATABASE or TABLE", ErrValidation)
	}
	if err := validateDQEvalDataSource(c.Level, c.DataSource); err != nil {
		return err
	}
	if c.RulesetName != "" && c.ManagedRulesetName != "" {
		return fmt.Errorf("%w: specify either RulesetName or ManagedRulesetName, not both", ErrValidation)
	}
	if c.ManagedRulesetName != "" && !slices.Contains(dqEvalManaged(), c.ManagedRulesetName) {
		return fmt.Errorf("%w: ManagedRulesetName must be SIMPLE or ADVANCED", ErrValidation)
	}
	if c.RulesetName != "" && !b.dataQualityRulesets.Has(c.RulesetName) {
		return fmt.Errorf("%w: data quality ruleset %q not found", ErrNotFound, c.RulesetName)
	}
	seen := make(map[string]bool, len(c.Triggers))
	for _, t := range c.Triggers {
		if !slices.Contains(dqEvalTriggers(), t) || seen[t] {
			return fmt.Errorf("%w: Triggers must be distinct ONCE, SCHEDULE or METADATA_CHANGE values", ErrValidation)
		}
		seen[t] = true
	}
	if c.NumberOfWorkers < 0 || c.Timeout < 0 {
		return fmt.Errorf("%w: NumberOfWorkers and Timeout can't be negative", ErrValidation)
	}
	if err := validateDQEvalRunOptions(c.AdditionalRunOptions); err != nil {
		return err
	}

	return validateDQEvalSchedule(c)
}

func (b *InMemoryBackend) validateDQEvalAdditionalSources(c *DataQualityEvaluationConfig) error {
	for ref, ds := range c.AdditionalDataSources {
		if ref == "" || (ds.GlueTable == nil) == (ds.DataQualityGlueTable == nil) {
			return fmt.Errorf("%w: each additional data source needs a reference and exactly one table", ErrValidation)
		}
	}

	return nil
}

// CreateDataQualityEvaluationConfig stores a configuration; a repeated ClientToken for the same name returns it.
func (b *InMemoryBackend) CreateDataQualityEvaluationConfig(
	in *DataQualityEvaluationConfig,
) (*DataQualityEvaluationConfig, error) {
	if in.Name == "" || in.Role == "" {
		return nil, fmt.Errorf("%w: Name and Role are required", ErrValidation)
	}
	if err := validateTags(in.Tags); err != nil {
		return nil, err
	}

	b.mu.Lock("CreateDataQualityEvaluationConfig")
	defer b.mu.Unlock()

	if existing, ok := b.dqEvalConfigs.Get(in.Name); ok {
		if in.ClientToken != "" && existing.ClientToken == in.ClientToken {
			return cloneDQEvalConfig(existing), nil
		}

		return nil, fmt.Errorf("%w: data quality evaluation configuration %q", ErrAlreadyExists, in.Name)
	}

	c := cloneDQEvalConfig(in)
	if len(c.Triggers) == 0 {
		c.Triggers = []string{dqEvalTriggerOnce}
	}
	if c.RulesetName == "" && c.ManagedRulesetName == "" {
		c.ManagedRulesetName = dqEvalManagedSimple
	}
	if c.NumberOfWorkers == 0 {
		c.NumberOfWorkers = dqEvalDefaultWorkers
	}
	if c.Timeout == 0 {
		c.Timeout = dqEvalDefaultTimeout
	}
	if err := b.validateDQEvalConfigLocked(c); err != nil {
		return nil, err
	}
	if err := b.validateDQEvalAdditionalSources(c); err != nil {
		return nil, err
	}
	c.Role = b.normalizeDQEvalRole(c.Role)
	c.CreatedOn = awstime.Epoch(time.Now())
	c.LastModifiedOn = c.CreatedOn
	b.dqEvalConfigs.Put(c)

	return cloneDQEvalConfig(c), nil
}

// GetDataQualityEvaluationConfig returns the named configuration.
func (b *InMemoryBackend) GetDataQualityEvaluationConfig(name string) (*DataQualityEvaluationConfig, error) {
	b.mu.RLock("GetDataQualityEvaluationConfig")
	defer b.mu.RUnlock()

	c, ok := b.dqEvalConfigs.Get(name)
	if !ok {
		return nil, fmt.Errorf("%w: data quality evaluation configuration %q", ErrNotFound, name)
	}

	return cloneDQEvalConfig(c), nil
}

// DQEvalConfigPatch holds the members UpdateDataQualityEvaluationConfig may change; nil or empty means unchanged.
type DQEvalConfigPatch struct {
	DataSource            *DQEvalConfigDataSource
	AdditionalDataSources map[string]DataQualityDataSource
	AdditionalRunOptions  jsontext.Value
	StartAt               *float64
	EndAt                 *float64
	NumberOfWorkers       *int32
	Timeout               *int32
	PauseRuns             *bool
	Role                  string
	RulesetName           string
	ManagedRulesetName    string
	ScheduleExpression    string
	Triggers              []string
}

// UpdateDataQualityEvaluationConfig applies the supplied members and returns the stored configuration.
func (b *InMemoryBackend) UpdateDataQualityEvaluationConfig(
	name string,
	p DQEvalConfigPatch,
) (*DataQualityEvaluationConfig, error) {
	b.mu.Lock("UpdateDataQualityEvaluationConfig")
	defer b.mu.Unlock()

	cur, ok := b.dqEvalConfigs.Get(name)
	if !ok {
		return nil, fmt.Errorf("%w: data quality evaluation configuration %q", ErrNotFound, name)
	}
	if p.RulesetName != "" && p.ManagedRulesetName != "" {
		return nil, fmt.Errorf("%w: specify either RulesetName or ManagedRulesetName, not both", ErrValidation)
	}

	c := cloneDQEvalConfig(cur)
	applyDQEvalPatch(c, p)
	if err := b.validateDQEvalConfigLocked(c); err != nil {
		return nil, err
	}
	if err := b.validateDQEvalAdditionalSources(c); err != nil {
		return nil, err
	}
	c.Role = b.normalizeDQEvalRole(c.Role)
	c.LastModifiedOn = awstime.Epoch(time.Now())
	b.dqEvalConfigs.Put(c)

	return cloneDQEvalConfig(c), nil
}

func applyDQEvalPatch(c *DataQualityEvaluationConfig, p DQEvalConfigPatch) {
	if p.DataSource != nil {
		c.DataSource = p.DataSource
	}
	if p.AdditionalDataSources != nil {
		c.AdditionalDataSources = p.AdditionalDataSources
	}
	if len(p.AdditionalRunOptions) > 0 {
		c.AdditionalRunOptions = p.AdditionalRunOptions
	}
	if p.Role != "" {
		c.Role = p.Role
	}
	switch {
	case p.RulesetName != "":
		c.RulesetName, c.ManagedRulesetName = p.RulesetName, ""
	case p.ManagedRulesetName != "":
		c.RulesetName, c.ManagedRulesetName = "", p.ManagedRulesetName
	}
	if p.ScheduleExpression != "" {
		c.ScheduleExpression = p.ScheduleExpression
	}
	if p.Triggers != nil {
		c.Triggers = p.Triggers
	}
	if p.StartAt != nil {
		c.StartAt = *p.StartAt
	}
	if p.EndAt != nil {
		c.EndAt = *p.EndAt
	}
	if p.NumberOfWorkers != nil {
		c.NumberOfWorkers = *p.NumberOfWorkers
	}
	if p.Timeout != nil {
		c.Timeout = *p.Timeout
	}
	if p.PauseRuns != nil {
		c.PauseRuns = *p.PauseRuns
	}
}

// DeleteDataQualityEvaluationConfig removes the named configuration.
func (b *InMemoryBackend) DeleteDataQualityEvaluationConfig(name string) error {
	b.mu.Lock("DeleteDataQualityEvaluationConfig")
	defer b.mu.Unlock()

	if !b.dqEvalConfigs.Has(name) {
		return fmt.Errorf("%w: data quality evaluation configuration %q", ErrNotFound, name)
	}
	b.dqEvalConfigs.Delete(name)

	return nil
}

// ListDataQualityEvaluationConfigs returns the configurations, optionally of one level, ordered by name.
func (b *InMemoryBackend) ListDataQualityEvaluationConfigs(level string) ([]*DataQualityEvaluationConfig, error) {
	if level != "" && !slices.Contains(dqEvalLevels(), level) {
		return nil, fmt.Errorf("%w: Level must be CATALOG, DATABASE or TABLE", ErrValidation)
	}

	b.mu.RLock("ListDataQualityEvaluationConfigs")
	defer b.mu.RUnlock()

	out := make([]*DataQualityEvaluationConfig, 0, b.dqEvalConfigs.Len())
	for _, c := range b.dqEvalConfigs.All() {
		if level == "" || c.Level == level {
			out = append(out, cloneDQEvalConfig(c))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })

	return out, nil
}
