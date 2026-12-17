package sagemaker

import (
	"context"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
	"github.com/blackbirdworks/gopherstack/pkgs/store"
)

const (
	monitorStatusActive   = "Active"
	monitorStatusInactive = "Inactive"
	monitorStatusDeleting = "Deleting"

	monitorTargetEndpoint = "SageMakerEndpoint"
	monitorTargetBedrock  = "BedrockModel"

	monitorMaxSamplingPercent = 100.0
	monitorMinSamplingPercent = 0.01
	monitorMaxRecords         = 5000
)

var evalCriteriaVersionPattern = regexp.MustCompile(`^\d{1,4}\.\d{1,4}\.\d{1,4}$`)

// BedrockModelSource monitors an Amazon Bedrock model.
type BedrockModelSource struct {
	RequestMetadata map[string]string `json:"RequestMetadata,omitempty"`
	ModelID         string            `json:"ModelId"`
}

// EndpointSource monitors a SageMaker endpoint.
type EndpointSource struct {
	EndpointName string `json:"EndpointName"`
	VariantName  string `json:"VariantName,omitempty"`
}

// MonitoringSource is a union: exactly one member is set.
type MonitoringSource struct {
	BedrockModel      *BedrockModelSource `json:"BedrockModel,omitempty"`
	SageMakerEndpoint *EndpointSource     `json:"SageMakerEndpoint,omitempty"`
}

// ModelMonitorSampling holds shared sampling settings.
type ModelMonitorSampling struct {
	SamplingPercentage *float64 `json:"SamplingPercentage"`
	MaxRecords         *int32   `json:"MaxRecords,omitempty"`
}

// EvalCriteriaConfig binds an Eval Criteria to sampling settings.
type EvalCriteriaConfig struct {
	Sampling            *ModelMonitorSampling `json:"Sampling"`
	EvalCriteriaArn     string                `json:"EvalCriteriaArn"`
	EvalCriteriaVersion string                `json:"EvalCriteriaVersion,omitempty"`
}

// EvaluationConfig is a union: exactly one member is set.
type EvaluationConfig struct {
	EvalCriteria     *EvalCriteriaConfig  `json:"EvalCriteria,omitempty"`
	EvalCriteriaList []EvalCriteriaConfig `json:"EvalCriteriaList,omitempty"`
}

// ModelMonitorScheduleConfig is the schedule a configuration runs on.
type ModelMonitorScheduleConfig struct {
	ScheduleExpression string `json:"ScheduleExpression"`
}

// ModelMonitorConfig monitors a SageMaker endpoint or Bedrock model on a schedule.
type ModelMonitorConfig struct {
	CreatedAt        awstime.EpochTime `json:"CreatedAt"`
	UpdatedAt        awstime.EpochTime `json:"UpdatedAt"`
	MonitoringSource MonitoringSource  `json:"MonitoringSource"`
	EvaluationConfig *EvaluationConfig `json:"EvaluationConfig,omitempty"`
	Tags             map[string]string `json:"Tags,omitempty"`
	LastUpdate       idemKey           `json:"LastUpdate"`

	ExecutionsSettledThrough awstime.EpochTime `json:"ExecutionsSettledThrough,omitzero"`
	idemKey
	Arn            string                     `json:"ModelMonitorConfigArn"`
	Name           string                     `json:"ModelMonitorConfigName"`
	RoleArn        string                     `json:"RoleArn"`
	Status         string                     `json:"Status"`
	StatusReason   string                     `json:"StatusReason,omitempty"`
	ScheduleConfig ModelMonitorScheduleConfig `json:"ScheduleConfig"`
	Version        int64                      `json:"Version"`
}

func modelMonitorConfigKey(v *ModelMonitorConfig) string { return v.Name }

func cloneModelMonitorConfig(c *ModelMonitorConfig) *ModelMonitorConfig {
	cp := *c
	if c.EvaluationConfig != nil {
		ec := *c.EvaluationConfig
		ec.EvalCriteriaList = slices.Clone(c.EvaluationConfig.EvalCriteriaList)
		cp.EvaluationConfig = &ec
	}

	return &cp
}

// monitorTarget is a monitored target name and type.
type monitorTarget struct {
	name string
	kind string
}

// target returns the monitored target name and type.
func (s MonitoringSource) target() monitorTarget {
	if s.SageMakerEndpoint != nil {
		return monitorTarget{name: s.SageMakerEndpoint.EndpointName, kind: monitorTargetEndpoint}
	}

	return monitorTarget{name: s.BedrockModel.ModelID, kind: monitorTargetBedrock}
}

func (s MonitoringSource) validate() error {
	if (s.BedrockModel == nil) == (s.SageMakerEndpoint == nil) {
		return validationErr("MonitoringSource requires exactly one member")
	}

	if s.target().name == "" {
		return validationErr("MonitoringSource target name is required")
	}

	return nil
}

func (c EvalCriteriaConfig) validate() error {
	if c.EvalCriteriaArn == "" || c.Sampling == nil || c.Sampling.SamplingPercentage == nil {
		return validationErr("EvalCriteria requires EvalCriteriaArn and Sampling.SamplingPercentage")
	}

	p := *c.Sampling.SamplingPercentage
	if p < monitorMinSamplingPercent || p > monitorMaxSamplingPercent {
		return validationErr(
			"SamplingPercentage must be between %v and %v",
			monitorMinSamplingPercent,
			monitorMaxSamplingPercent,
		)
	}

	if m := c.Sampling.MaxRecords; m != nil && (*m < 1 || *m > monitorMaxRecords) {
		return validationErr("MaxRecords must be between 1 and %d", monitorMaxRecords)
	}

	if v := c.EvalCriteriaVersion; v != "" && !evalCriteriaVersionPattern.MatchString(v) {
		return validationErr("EvalCriteriaVersion must be major.minor.patch")
	}

	return nil
}

func (e *EvaluationConfig) validate() error {
	if e == nil {
		return nil
	}

	if (e.EvalCriteria == nil) == (len(e.EvalCriteriaList) == 0) {
		return validationErr("EvaluationConfig requires exactly one of EvalCriteria or EvalCriteriaList")
	}

	if e.EvalCriteria != nil {
		return e.EvalCriteria.validate()
	}

	for _, c := range e.EvalCriteriaList {
		if err := c.validate(); err != nil {
			return err
		}
	}

	return nil
}

func (s ModelMonitorScheduleConfig) validate() error {
	e := s.ScheduleExpression
	if !strings.HasSuffix(e, ")") || (!strings.HasPrefix(e, "rate(") && !strings.HasPrefix(e, "cron(")) {
		return validationErr("ScheduleExpression must be a rate() or cron() expression")
	}

	return nil
}

func (b *InMemoryBackend) modelMonitorConfigsStore(r string) *store.Table[ModelMonitorConfig] {
	return regionTable(b.registry, b.modelMonitorConfigs, "modelMonitorConfigs", r, modelMonitorConfigKey)
}

func (b *InMemoryBackend) modelMonitorConfigsStoreRO(r string) *store.Table[ModelMonitorConfig] {
	return regionTableRO(b.modelMonitorConfigs, r, modelMonitorConfigKey)
}

func (b *InMemoryBackend) resolveModelMonitorConfigLocked(region, nameOrArn string) (*ModelMonitorConfig, error) {
	name := nameOrArn
	if n, ok := arnResource(nameOrArn, "model-monitor-config"); ok {
		name = n
	}

	c, ok := b.modelMonitorConfigsStoreRO(region).Get(name)
	if !ok || c.Status == monitorStatusDeleting {
		return nil, resourceNotFound("model monitor configuration", nameOrArn)
	}

	return c, nil
}

// CreateModelMonitorConfigOptions holds CreateModelMonitorConfig input.
type CreateModelMonitorConfigOptions struct {
	EvaluationConfig *EvaluationConfig
	Tags             map[string]string
	Name             string
	RoleArn          string
	MonitoringSource MonitoringSource
	ScheduleConfig   ModelMonitorScheduleConfig
	Idem             idemKey
}

// CreateModelMonitorConfig creates an Active configuration.
func (b *InMemoryBackend) CreateModelMonitorConfig(
	ctx context.Context,
	opts CreateModelMonitorConfigOptions,
) (string, error) {
	if err := firstErr(
		opts.MonitoringSource.validate(), opts.ScheduleConfig.validate(), opts.EvaluationConfig.validate(),
	); err != nil {
		return "", err
	}

	if len(opts.Name) > routerMaxNameLen || !resourceNamePattern.MatchString(opts.Name) {
		return "", validationErr(
			"ModelMonitorConfigName must be 1 to %d alphanumeric or hyphen characters",
			routerMaxNameLen,
		)
	}

	region := getRegion(ctx, b.region)

	b.mu.Lock("CreateModelMonitorConfig")
	defer b.mu.Unlock()

	tbl := b.modelMonitorConfigsStore(region)

	if cur, ok := tbl.Get(opts.Name); ok {
		same, err := opts.Idem.matches(cur.idemKey)
		if err != nil {
			return "", err
		}

		if same {
			return cur.Arn, nil
		}

		return "", resourceInUse("model monitor configuration %q already exists", opts.Name)
	}

	now := awstime.NewEpochTime(time.Now())
	configARN := arn.Build(sagemakerService, region, b.accountID, "model-monitor-config/"+opts.Name)
	tbl.Put(&ModelMonitorConfig{
		Arn:              configARN,
		Name:             opts.Name,
		RoleArn:          opts.RoleArn,
		Status:           monitorStatusActive,
		MonitoringSource: opts.MonitoringSource,
		ScheduleConfig:   opts.ScheduleConfig,
		EvaluationConfig: opts.EvaluationConfig,
		Tags:             mergeTags(nil, opts.Tags),
		Version:          1,
		CreatedAt:        now,
		UpdatedAt:        now,
		idemKey:          opts.Idem,
	})

	return configARN, nil
}

// GetModelMonitorConfig returns a configuration by name or ARN.
func (b *InMemoryBackend) GetModelMonitorConfig(ctx context.Context, nameOrArn string) (*ModelMonitorConfig, error) {
	region := getRegion(ctx, b.region)

	b.mu.RLock("GetModelMonitorConfig")
	defer b.mu.RUnlock()

	c, err := b.resolveModelMonitorConfigLocked(region, nameOrArn)
	if err != nil {
		return nil, err
	}

	return cloneModelMonitorConfig(c), nil
}

// UpdateModelMonitorConfigOptions holds UpdateModelMonitorConfig input.
type UpdateModelMonitorConfigOptions struct {
	Enabled          *bool
	EvaluationConfig *EvaluationConfig
	ScheduleConfig   *ModelMonitorScheduleConfig
	NameOrArn        string
	RoleArn          string
	Idem             idemKey
}

// UpdateModelMonitorConfig updates the supplied fields and bumps the version.
func (b *InMemoryBackend) UpdateModelMonitorConfig(
	ctx context.Context, opts UpdateModelMonitorConfigOptions,
) (*ModelMonitorConfig, error) {
	if err := opts.EvaluationConfig.validate(); err != nil {
		return nil, err
	}

	if opts.ScheduleConfig != nil {
		if err := opts.ScheduleConfig.validate(); err != nil {
			return nil, err
		}
	}

	region := getRegion(ctx, b.region)

	b.mu.Lock("UpdateModelMonitorConfig")
	defer b.mu.Unlock()

	c, err := b.resolveModelMonitorConfigLocked(region, opts.NameOrArn)
	if err != nil {
		return nil, err
	}

	same, err := opts.Idem.matches(c.LastUpdate)
	if err != nil {
		return nil, err
	}

	if same {
		return cloneModelMonitorConfig(c), nil
	}

	b.settleMonitorExecutionsLocked(region, c, time.Now())

	if opts.Enabled != nil {
		c.Status = monitorStatusInactive
		if *opts.Enabled {
			c.Status = monitorStatusActive
		}
	}

	if opts.EvaluationConfig != nil {
		c.EvaluationConfig = opts.EvaluationConfig
	}

	if opts.ScheduleConfig != nil {
		c.ScheduleConfig = *opts.ScheduleConfig
	}

	if opts.RoleArn != "" {
		c.RoleArn = opts.RoleArn
	}

	c.Version++
	c.UpdatedAt = awstime.NewEpochTime(time.Now())
	c.LastUpdate = opts.Idem

	return cloneModelMonitorConfig(c), nil
}

// DeleteModelMonitorConfig marks the configuration Deleting and removes it shortly after.
func (b *InMemoryBackend) DeleteModelMonitorConfig(ctx context.Context, nameOrArn string) error {
	region := getRegion(ctx, b.region)

	b.mu.Lock("DeleteModelMonitorConfig")
	defer b.mu.Unlock()

	c, err := b.resolveModelMonitorConfigLocked(region, nameOrArn)
	if err != nil {
		return err
	}

	name := c.Name
	c.Status = monitorStatusDeleting
	b.deleteMonitorExecutionsLocked(region, name)
	b.advanceLocked("DeleteModelMonitorConfig.transition", func() {
		if cur, ok := b.modelMonitorConfigsStore(region).Get(name); ok && cur.Status == monitorStatusDeleting {
			b.modelMonitorConfigsStore(region).Delete(name)
		}
	})

	return nil
}

// ListModelMonitorConfigs lists configurations attached to a target, newest first.
func (b *InMemoryBackend) ListModelMonitorConfigs(
	ctx context.Context, targetName, targetType, nextToken string, maxResults int32,
) ([]*ModelMonitorConfig, string, error) {
	if targetType != monitorTargetEndpoint && targetType != monitorTargetBedrock {
		return nil, "", validationErr("TargetType must be %s or %s", monitorTargetEndpoint, monitorTargetBedrock)
	}

	region := getRegion(ctx, b.region)

	b.mu.RLock("ListModelMonitorConfigs")
	defer b.mu.RUnlock()

	var list []*ModelMonitorConfig

	for _, c := range b.modelMonitorConfigsStoreRO(region).All() {
		if t := c.MonitoringSource.target(); t.name == targetName && t.kind == targetType {
			list = append(list, cloneModelMonitorConfig(c))
		}
	}

	sort.Slice(list, func(i, j int) bool {
		if !list[i].CreatedAt.Equal(list[j].CreatedAt.Time) {
			return list[i].CreatedAt.After(list[j].CreatedAt.Time)
		}

		return list[i].Name < list[j].Name
	})

	page, next := paginateSlice(list, nextToken, maxResults)

	return page, next, nil
}
