package sagemaker

import "context"

func trainingSessionOpsSupported() []string {
	return []string{
		"CreateTrainingSession", "DescribeTrainingSession", "StopTrainingSession",
		"DeleteTrainingSession", "ListTrainingSessions",
	}
}

type createTrainingSessionRequest struct {
	LoraConfig           *LoraConfig                  `json:"LoraConfig"`
	ModelConfig          *TrainingSessionModelConfig  `json:"ModelConfig"`
	OutputConfig         *TrainingSessionOutputConfig `json:"OutputConfig"`
	VpcConfig            *VpcConfig                   `json:"VpcConfig"`
	RoleArn              string                       `json:"RoleArn"`
	TrainingSessionName  string                       `json:"TrainingSessionName"`
	ModelPackageGroupArn string                       `json:"ModelPackageGroupArn"`
	Tags                 []tagObject                  `json:"Tags"`
}

func (h *Handler) handleCreateTrainingSession(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[createTrainingSessionRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings(keyRoleArn, req.RoleArn, "TrainingSessionName", req.TrainingSessionName); err != nil {
		return nil, err
	}

	if req.LoraConfig == nil || req.ModelConfig == nil || req.OutputConfig == nil {
		return nil, validationErr("LoraConfig, ModelConfig and OutputConfig are required")
	}

	sessionARN, err := h.Backend.CreateTrainingSession(ctx, CreateTrainingSessionOptions{
		Name:                 req.TrainingSessionName,
		RoleArn:              req.RoleArn,
		LoraConfig:           *req.LoraConfig,
		ModelConfig:          *req.ModelConfig,
		OutputConfig:         *req.OutputConfig,
		ModelPackageGroupArn: req.ModelPackageGroupArn,
		VpcConfig:            req.VpcConfig,
		Tags:                 fromTagObjects(req.Tags),
	})
	if err != nil {
		return nil, err
	}

	return marshalWire(map[string]string{keyTrainingSessionArn: sessionARN})
}

type trainingSessionNameRequest struct {
	TrainingSessionName string `json:"TrainingSessionName"`
}

func (h *Handler) handleDescribeTrainingSession(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[trainingSessionNameRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings("TrainingSessionName", req.TrainingSessionName); err != nil {
		return nil, err
	}

	s, err := h.Backend.DescribeTrainingSession(ctx, req.TrainingSessionName)
	if err != nil {
		return nil, err
	}

	detail := map[string]any{
		keyCreationTime: s.CreationTime, keyLastModifiedTime: s.LastModifiedTime,
		keyTrainingSessionArn: s.Arn, "TrainingSessionName": s.Name, "TrainingSessionStatus": s.Status,
		"LoraConfig": s.LoraConfig, "ModelConfig": s.ModelConfig, "OutputConfig": s.OutputConfig,
		keyRoleArn: s.RoleArn, keyTagsField: toTagObjects(s.Tags),
	}
	if s.EndTime != nil {
		detail["EndTime"] = s.EndTime
	}

	if s.ModelPackageGroupArn != "" {
		detail["ModelPackageGroupArn"] = s.ModelPackageGroupArn
	}

	if s.VpcConfig != nil {
		detail["VpcConfig"] = s.VpcConfig
	}

	return marshalWire(map[string]any{"TrainingSessionDetail": detail})
}

func (h *Handler) handleStopTrainingSession(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[trainingSessionNameRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings("TrainingSessionName", req.TrainingSessionName); err != nil {
		return nil, err
	}

	return nil, h.Backend.StopTrainingSession(ctx, req.TrainingSessionName)
}

func (h *Handler) handleDeleteTrainingSession(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[trainingSessionNameRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings("TrainingSessionName", req.TrainingSessionName); err != nil {
		return nil, err
	}

	return nil, h.Backend.DeleteTrainingSession(ctx, req.TrainingSessionName)
}

type listTrainingSessionsRequest struct {
	CreationTimeAfter  *float64 `json:"CreationTimeAfter"`
	CreationTimeBefore *float64 `json:"CreationTimeBefore"`
	NameContains       string   `json:"NameContains"`
	NextToken          string   `json:"NextToken"`
	StatusEquals       string   `json:"StatusEquals"`
	MaxResults         int32    `json:"MaxResults"`
}

func (h *Handler) handleListTrainingSessions(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[listTrainingSessionsRequest](body)
	if err != nil {
		return nil, err
	}

	list, next := h.Backend.ListTrainingSessions(ctx, ListTrainingSessionsParams{
		CreationTimeAfter:  epochPtr(req.CreationTimeAfter),
		CreationTimeBefore: epochPtr(req.CreationTimeBefore),
		NameContains:       req.NameContains,
		StatusEquals:       req.StatusEquals,
		NextToken:          req.NextToken,
		MaxResults:         req.MaxResults,
	})
	items := make([]map[string]any, 0, len(list))

	for _, s := range list {
		items = append(items, map[string]any{
			keyTrainingSessionArn: s.Arn, "TrainingSessionStatus": s.Status,
			keyCreationTime: s.CreationTime, keyLastModifiedTime: s.LastModifiedTime,
		})
	}

	return listResp("TrainingSessionSummaries", items, next)
}
