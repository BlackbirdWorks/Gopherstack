package glue

import (
	"context"
	"encoding/json/jsontext"
	"fmt"
)

const dqEvalConfigListLimit = 100

type dqEvalConfigWriteInput struct {
	DataSource            *DQEvalConfigDataSource          `json:"DataSource"`
	AdditionalDataSources map[string]DataQualityDataSource `json:"AdditionalDataSources"`
	AdditionalRunOptions  jsontext.Value                   `json:"AdditionalRunOptions"`
	NumberOfWorkers       *int32                           `json:"NumberOfWorkers"`
	Timeout               *int32                           `json:"Timeout"`
	StartAt               *float64                         `json:"StartAt"`
	EndAt                 *float64                         `json:"EndAt"`
	Name                  string                           `json:"Name"`
	Role                  string                           `json:"Role"`
	RulesetName           string                           `json:"RulesetName"`
	ManagedRulesetName    string                           `json:"ManagedRulesetName"`
	ScheduleExpression    string                           `json:"ScheduleExpression"`
	Triggers              []string                         `json:"Triggers"`
}

type createDataQualityEvaluationConfigInput struct {
	DataSource            *DQEvalConfigDataSource          `json:"DataSource"`
	NumberOfWorkers       *int32                           `json:"NumberOfWorkers"`
	Timeout               *int32                           `json:"Timeout"`
	StartAt               *float64                         `json:"StartAt"`
	EndAt                 *float64                         `json:"EndAt"`
	AdditionalDataSources map[string]DataQualityDataSource `json:"AdditionalDataSources"`
	Tags                  map[string]string                `json:"Tags"`
	Triggers              []string                         `json:"Triggers"`
	Name                  string                           `json:"Name"`
	Role                  string                           `json:"Role"`
	RulesetName           string                           `json:"RulesetName"`
	ManagedRulesetName    string                           `json:"ManagedRulesetName"`
	ScheduleExpression    string                           `json:"ScheduleExpression"`
	Level                 string                           `json:"Level"`
	ClientToken           string                           `json:"ClientToken"`
	AdditionalRunOptions  jsontext.Value                   `json:"AdditionalRunOptions"`
}

type createDataQualityEvaluationConfigOutput struct {
	EvaluationRunMode string `json:"EvaluationRunMode"`
	Name              string `json:"Name"`
}

func (h *Handler) handleCreateDataQualityEvaluationConfig(
	_ context.Context, in *createDataQualityEvaluationConfigInput,
) (*createDataQualityEvaluationConfigOutput, error) {
	c := &DataQualityEvaluationConfig{
		Name:                  in.Name,
		Role:                  in.Role,
		Level:                 in.Level,
		DataSource:            in.DataSource,
		AdditionalDataSources: in.AdditionalDataSources,
		AdditionalRunOptions:  in.AdditionalRunOptions,
		RulesetName:           in.RulesetName,
		ManagedRulesetName:    in.ManagedRulesetName,
		ScheduleExpression:    in.ScheduleExpression,
		Triggers:              in.Triggers,
		Tags:                  in.Tags,
		ClientToken:           in.ClientToken,
	}
	if in.StartAt != nil {
		c.StartAt = *in.StartAt
	}
	if in.EndAt != nil {
		c.EndAt = *in.EndAt
	}
	if in.NumberOfWorkers != nil {
		c.NumberOfWorkers = *in.NumberOfWorkers
	}
	if in.Timeout != nil {
		c.Timeout = *in.Timeout
	}

	out, err := h.Backend.CreateDataQualityEvaluationConfig(c)
	if err != nil {
		return nil, err
	}

	return &createDataQualityEvaluationConfigOutput{EvaluationRunMode: dqEvalModeConfig, Name: out.Name}, nil
}

type dqEvalConfigNameInput struct {
	Name string `json:"Name"`
}

type dqEvalConfigOutput struct {
	DataSource            *DQEvalConfigDataSource          `json:"DataSource,omitempty"`
	AdditionalDataSources map[string]DataQualityDataSource `json:"AdditionalDataSources,omitempty"`
	AdditionalRunOptions  jsontext.Value                   `json:"AdditionalRunOptions,omitempty"`
	EvaluationRunMode     string                           `json:"EvaluationRunMode"`
	Name                  string                           `json:"Name"`
	Role                  string                           `json:"Role"`
	Level                 string                           `json:"Level"`
	RulesetName           string                           `json:"RulesetName,omitempty"`
	ManagedRulesetName    string                           `json:"ManagedRulesetName,omitempty"`
	ScheduleExpression    string                           `json:"ScheduleExpression,omitempty"`
	Triggers              []string                         `json:"Triggers"`
	StartAt               float64                          `json:"StartAt,omitempty"`
	EndAt                 float64                          `json:"EndAt,omitempty"`
	CreatedOn             float64                          `json:"CreatedOn"`
	LastModifiedOn        float64                          `json:"LastModifiedOn"`
	NumberOfWorkers       int32                            `json:"NumberOfWorkers"`
	Timeout               int32                            `json:"Timeout"`
	PauseRuns             bool                             `json:"PauseRuns"`
}

func toDQEvalConfigOutput(c *DataQualityEvaluationConfig) *dqEvalConfigOutput {
	return &dqEvalConfigOutput{
		DataSource:            c.DataSource,
		AdditionalDataSources: c.AdditionalDataSources,
		AdditionalRunOptions:  c.AdditionalRunOptions,
		EvaluationRunMode:     dqEvalModeConfig,
		Name:                  c.Name,
		Role:                  c.Role,
		Level:                 c.Level,
		RulesetName:           c.RulesetName,
		ManagedRulesetName:    c.ManagedRulesetName,
		ScheduleExpression:    c.ScheduleExpression,
		Triggers:              c.Triggers,
		StartAt:               c.StartAt,
		EndAt:                 c.EndAt,
		CreatedOn:             c.CreatedOn,
		LastModifiedOn:        c.LastModifiedOn,
		NumberOfWorkers:       c.NumberOfWorkers,
		Timeout:               c.Timeout,
		PauseRuns:             c.PauseRuns,
	}
}

func (h *Handler) handleGetDataQualityEvaluationConfig(
	_ context.Context, in *dqEvalConfigNameInput,
) (*dqEvalConfigOutput, error) {
	c, err := h.Backend.GetDataQualityEvaluationConfig(in.Name)
	if err != nil {
		return nil, err
	}

	return toDQEvalConfigOutput(c), nil
}

type updateDataQualityEvaluationConfigInput struct {
	PauseRuns *bool `json:"PauseRuns"`
	dqEvalConfigWriteInput
}

func (h *Handler) handleUpdateDataQualityEvaluationConfig(
	_ context.Context, in *updateDataQualityEvaluationConfigInput,
) (*dqEvalConfigOutput, error) {
	if in.Name == "" {
		return nil, fmt.Errorf("%w: Name is required", ErrValidation)
	}

	c, err := h.Backend.UpdateDataQualityEvaluationConfig(in.Name, DQEvalConfigPatch{
		DataSource:            in.DataSource,
		AdditionalDataSources: in.AdditionalDataSources,
		AdditionalRunOptions:  in.AdditionalRunOptions,
		StartAt:               in.StartAt,
		EndAt:                 in.EndAt,
		NumberOfWorkers:       in.NumberOfWorkers,
		Timeout:               in.Timeout,
		PauseRuns:             in.PauseRuns,
		Role:                  in.Role,
		RulesetName:           in.RulesetName,
		ManagedRulesetName:    in.ManagedRulesetName,
		ScheduleExpression:    in.ScheduleExpression,
		Triggers:              in.Triggers,
	})
	if err != nil {
		return nil, err
	}

	return toDQEvalConfigOutput(c), nil
}

type emptyGlueOutput struct{}

func (h *Handler) handleDeleteDataQualityEvaluationConfig(
	_ context.Context, in *dqEvalConfigNameInput,
) (*emptyGlueOutput, error) {
	if err := h.Backend.DeleteDataQualityEvaluationConfig(in.Name); err != nil {
		return nil, err
	}

	return &emptyGlueOutput{}, nil
}

type listDataQualityEvaluationConfigsInput struct {
	Level      string `json:"Level"`
	NextToken  string `json:"NextToken"`
	MaxResults int32  `json:"MaxResults"`
}

type dqEvalConfigListItem struct {
	DataSource         *dqEvalConfigListDataSource `json:"DataSource,omitempty"`
	EvaluationRunMode  string                      `json:"EvaluationRunMode"`
	Name               string                      `json:"Name"`
	Level              string                      `json:"Level"`
	RulesetName        string                      `json:"RulesetName,omitempty"`
	ManagedRulesetName string                      `json:"ManagedRulesetName,omitempty"`
	CreatedOn          float64                     `json:"CreatedOn"`
	LastModifiedOn     float64                     `json:"LastModifiedOn"`
	PauseRuns          bool                        `json:"PauseRuns"`
}

type dqEvalConfigListDataSource struct {
	GlueTables *dqEvalConfigListGlueTables `json:"GlueTables,omitempty"`
}

type dqEvalConfigListGlueTables struct {
	CatalogID        string `json:"CatalogId"`
	DatabaseName     string `json:"DatabaseName,omitempty"`
	TableNamePattern string `json:"TableNamePattern,omitempty"`
}

type listDataQualityEvaluationConfigsOutput struct {
	NextToken                    string                 `json:"NextToken,omitempty"`
	DataQualityEvaluationConfigs []dqEvalConfigListItem `json:"DataQualityEvaluationConfigs"`
}

func (h *Handler) handleListDataQualityEvaluationConfigs(
	_ context.Context, in *listDataQualityEvaluationConfigsInput,
) (*listDataQualityEvaluationConfigsOutput, error) {
	all, err := h.Backend.ListDataQualityEvaluationConfigs(in.Level)
	if err != nil {
		return nil, err
	}
	pg, next, err := pagedSlice(all, in.NextToken, in.MaxResults, dqEvalConfigListLimit)
	if err != nil {
		return nil, err
	}

	items := make([]dqEvalConfigListItem, 0, len(pg))
	for _, c := range pg {
		item := dqEvalConfigListItem{
			EvaluationRunMode:  dqEvalModeConfig,
			Name:               c.Name,
			Level:              c.Level,
			RulesetName:        c.RulesetName,
			ManagedRulesetName: c.ManagedRulesetName,
			CreatedOn:          c.CreatedOn,
			LastModifiedOn:     c.LastModifiedOn,
			PauseRuns:          c.PauseRuns,
		}
		if c.DataSource != nil && c.DataSource.GlueTables != nil {
			gt := c.DataSource.GlueTables
			item.DataSource = &dqEvalConfigListDataSource{GlueTables: &dqEvalConfigListGlueTables{
				CatalogID: gt.CatalogID, DatabaseName: gt.DatabaseName, TableNamePattern: gt.TableNamePattern,
			}}
		}
		items = append(items, item)
	}

	return &listDataQualityEvaluationConfigsOutput{DataQualityEvaluationConfigs: items, NextToken: next}, nil
}
