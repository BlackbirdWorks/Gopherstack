package sagemaker

import (
	"context"

	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
)

func modelMonitorConfigOpsSupported() []string {
	return []string{
		"CreateModelMonitorConfig", "GetModelMonitorConfig", "UpdateModelMonitorConfig",
		"DeleteModelMonitorConfig", "ListModelMonitorConfigs", "GetModelMonitorExecution", "ListModelMonitorExecutions",
	}
}

type createModelMonitorConfigRequest struct {
	ScheduleConfig         *ModelMonitorScheduleConfig `json:"ScheduleConfig"`
	EvaluationConfig       *EvaluationConfig           `json:"EvaluationConfig"`
	MonitoringSource       *MonitoringSource           `json:"MonitoringSource"`
	ClientToken            string                      `json:"ClientToken"`
	ModelMonitorConfigName string                      `json:"ModelMonitorConfigName"`
	RoleArn                string                      `json:"RoleArn"`
	Tags                   []tagObject                 `json:"Tags"`
}

func (h *Handler) handleCreateModelMonitorConfig(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[createModelMonitorConfigRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings("ModelMonitorConfigName", req.ModelMonitorConfigName, keyRoleArn, req.RoleArn); err != nil {
		return nil, err
	}

	if req.MonitoringSource == nil || req.ScheduleConfig == nil {
		return nil, validationErr("MonitoringSource and ScheduleConfig are required")
	}

	configARN, err := h.Backend.CreateModelMonitorConfig(ctx, CreateModelMonitorConfigOptions{
		Name:             req.ModelMonitorConfigName,
		RoleArn:          req.RoleArn,
		MonitoringSource: *req.MonitoringSource,
		ScheduleConfig:   *req.ScheduleConfig,
		EvaluationConfig: req.EvaluationConfig,
		Tags:             fromTagObjects(req.Tags),
		Idem:             newIdemKey(req.ClientToken, body),
	})
	if err != nil {
		return nil, err
	}

	return marshalWire(map[string]string{keyModelMonitorConfigArn: configARN})
}

type modelMonitorConfigRefRequest struct {
	ModelMonitorConfigNameOrArn string `json:"ModelMonitorConfigNameOrArn"`
}

func (h *Handler) handleGetModelMonitorConfig(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[modelMonitorConfigRefRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings("ModelMonitorConfigNameOrArn", req.ModelMonitorConfigNameOrArn); err != nil {
		return nil, err
	}

	c, err := h.Backend.GetModelMonitorConfig(ctx, req.ModelMonitorConfigNameOrArn)
	if err != nil {
		return nil, err
	}

	out := map[string]any{
		keyCreatedAt: c.CreatedAt, "UpdatedAt": c.UpdatedAt,
		keyModelMonitorConfigArn: c.Arn, "ModelMonitorConfigName": c.Name,
		"MonitoringSource": c.MonitoringSource, keyRoleArn: c.RoleArn,
		"ScheduleConfig": c.ScheduleConfig, keyStatus: c.Status, "Version": c.Version,
	}
	if c.EvaluationConfig != nil {
		out["EvaluationConfig"] = c.EvaluationConfig
	}

	if c.StatusReason != "" {
		out["StatusReason"] = c.StatusReason
	}

	return marshalWire(out)
}

type updateModelMonitorConfigRequest struct {
	Enabled                     *bool                       `json:"Enabled"`
	EvaluationConfig            *EvaluationConfig           `json:"EvaluationConfig"`
	ScheduleConfig              *ModelMonitorScheduleConfig `json:"ScheduleConfig"`
	ModelMonitorConfigNameOrArn string                      `json:"ModelMonitorConfigNameOrArn"`
	ClientToken                 string                      `json:"ClientToken"`
	RoleArn                     string                      `json:"RoleArn"`
}

func (h *Handler) handleUpdateModelMonitorConfig(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[updateModelMonitorConfigRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings("ModelMonitorConfigNameOrArn", req.ModelMonitorConfigNameOrArn); err != nil {
		return nil, err
	}

	c, err := h.Backend.UpdateModelMonitorConfig(ctx, UpdateModelMonitorConfigOptions{
		NameOrArn:        req.ModelMonitorConfigNameOrArn,
		Enabled:          req.Enabled,
		EvaluationConfig: req.EvaluationConfig,
		ScheduleConfig:   req.ScheduleConfig,
		RoleArn:          req.RoleArn,
		Idem:             newIdemKey(req.ClientToken, body),
	})
	if err != nil {
		return nil, err
	}

	return marshalWire(map[string]any{
		keyModelMonitorConfigArn: c.Arn, keyStatus: c.Status, "Version": c.Version,
	})
}

func (h *Handler) handleDeleteModelMonitorConfig(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[modelMonitorConfigRefRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings("ModelMonitorConfigNameOrArn", req.ModelMonitorConfigNameOrArn); err != nil {
		return nil, err
	}

	return nil, h.Backend.DeleteModelMonitorConfig(ctx, req.ModelMonitorConfigNameOrArn)
}

type listModelMonitorConfigsRequest struct {
	TargetName string `json:"TargetName"`
	TargetType string `json:"TargetType"`
	NextToken  string `json:"NextToken"`
	MaxResults int32  `json:"MaxResults"`
}

func (h *Handler) handleListModelMonitorConfigs(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[listModelMonitorConfigsRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings("TargetName", req.TargetName, "TargetType", req.TargetType); err != nil {
		return nil, err
	}

	list, next, err := h.Backend.ListModelMonitorConfigs(
		ctx,
		req.TargetName,
		req.TargetType,
		req.NextToken,
		req.MaxResults,
	)
	if err != nil {
		return nil, err
	}

	items := make([]map[string]any, 0, len(list))

	for _, c := range list {
		tgt := c.MonitoringSource.target()
		items = append(items, map[string]any{
			"CreatedAt": c.CreatedAt, keyModelMonitorConfigArn: c.Arn, "ModelMonitorConfigName": c.Name,
			keyStatus: c.Status, "Target": map[string]string{"TargetName": tgt.name, "TargetType": tgt.kind},
		})
	}

	return listResp("ModelMonitorConfigSummaries", items, next)
}

type modelMonitorExecutionRequest struct {
	ScheduledAt                 awstime.EpochTime `json:"ScheduledAt"`
	ModelMonitorConfigNameOrArn string            `json:"ModelMonitorConfigNameOrArn"`
}

func monitorExecutionWire(x *ModelMonitorExecution) map[string]any {
	m := map[string]any{
		"ScheduledAt": x.ScheduledAt, "Status": x.Status, "StartedAt": x.StartedAt, "EndedAt": x.EndedAt,
		"TracesSampled": x.TracesSampled,
	}

	if x.ReasonCode != "" {
		m["ReasonCode"] = x.ReasonCode
	}

	return m
}

func (h *Handler) handleGetModelMonitorExecution(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[modelMonitorExecutionRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings("ModelMonitorConfigNameOrArn", req.ModelMonitorConfigNameOrArn); err != nil {
		return nil, err
	}

	if req.ScheduledAt.IsZero() {
		return nil, validationErr("ScheduledAt is required")
	}

	x, err := h.Backend.GetModelMonitorExecution(ctx, req.ModelMonitorConfigNameOrArn, req.ScheduledAt.Time)
	if err != nil {
		return nil, err
	}

	m := monitorExecutionWire(x)
	m[keyModelMonitorConfigArn] = x.ConfigArn
	m["ModelMonitorConfigName"] = x.ConfigName
	m["ConfigVersion"] = x.ConfigVersion
	m["ScorerCount"] = x.ScorerCount
	m["TracesRead"] = x.TracesRead

	var run, ok, failed int64

	for _, s := range x.PerScorer {
		run += s.ScorerInvocationsRun
		ok += s.ScorerInvocationsSucceeded
		failed += s.ScorerInvocationsFailed
	}

	m["ScorerInvocationsRun"], m["ScorerInvocationsSucceeded"], m["ScorerInvocationsFailed"] = run, ok, failed

	if x.EvalCriteriaVersion != "" {
		m["EvalCriteriaVersion"] = x.EvalCriteriaVersion
	}

	if x.FailureReason != "" {
		m["FailureReason"] = x.FailureReason
	}

	if len(x.PerScorer) > 0 {
		m["PerScorer"] = x.PerScorer
	}

	return marshalWire(m)
}

type listModelMonitorExecutionsRequest struct {
	ScheduledAfter              *awstime.EpochTime `json:"ScheduledAfter"`
	ScheduledBefore             *awstime.EpochTime `json:"ScheduledBefore"`
	ModelMonitorConfigNameOrArn string             `json:"ModelMonitorConfigNameOrArn"`
	StatusEquals                string             `json:"StatusEquals"`
	NextToken                   string             `json:"NextToken"`
	MaxResults                  int32              `json:"MaxResults"`
}

func (h *Handler) handleListModelMonitorExecutions(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[listModelMonitorExecutionsRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings("ModelMonitorConfigNameOrArn", req.ModelMonitorConfigNameOrArn); err != nil {
		return nil, err
	}

	f := ModelMonitorExecutionFilter{StatusEquals: req.StatusEquals}

	if req.ScheduledAfter != nil {
		f.ScheduledAfter = &req.ScheduledAfter.Time
	}

	if req.ScheduledBefore != nil {
		f.ScheduledBefore = &req.ScheduledBefore.Time
	}

	list, next, err := h.Backend.ListModelMonitorExecutions(
		ctx, req.ModelMonitorConfigNameOrArn, f, req.NextToken, req.MaxResults)
	if err != nil {
		return nil, err
	}

	items := make([]map[string]any, len(list))
	for i, x := range list {
		items[i] = monitorExecutionWire(x)
	}

	return listResp("ModelMonitorExecutionSummaries", items, next)
}
