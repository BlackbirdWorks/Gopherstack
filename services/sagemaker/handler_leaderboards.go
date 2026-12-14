package sagemaker

import (
	"context"

	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
)

func leaderboardOpsSupported() []string {
	return []string{
		"CreateLeaderboard", "GetLeaderboard", "ListLeaderboards", "DeleteLeaderboard",
		"AddCandidate", "GetCandidate", "ListCandidates", "DeleteCandidate",
	}
}

type createLeaderboardRequest struct {
	ClientToken     string                      `json:"ClientToken"`
	Name            string                      `json:"Name"`
	Type            string                      `json:"Type"`
	Description     string                      `json:"Description"`
	RequiredMetrics []LeaderboardRequiredMetric `json:"RequiredMetrics"`
	Tags            []tagObject                 `json:"Tags"`
}

func (h *Handler) handleCreateLeaderboard(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[createLeaderboardRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings(keyGenericName, req.Name, "Type", req.Type); err != nil {
		return nil, err
	}

	leaderboardARN, err := h.Backend.CreateLeaderboard(ctx, CreateLeaderboardOptions{
		Name:            req.Name,
		Type:            req.Type,
		Description:     req.Description,
		RequiredMetrics: req.RequiredMetrics,
		Tags:            fromTagObjects(req.Tags),
		Idem:            newIdemKey(req.ClientToken, body),
	})
	if err != nil {
		return nil, err
	}

	return marshalWire(map[string]string{keyGenericArn: leaderboardARN})
}

type leaderboardArnRequest struct {
	Arn string `json:"Arn"`
}

func (h *Handler) handleGetLeaderboard(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[leaderboardArnRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings(keyGenericArn, req.Arn); err != nil {
		return nil, err
	}

	l, err := h.Backend.GetLeaderboard(ctx, req.Arn)
	if err != nil {
		return nil, err
	}

	out := map[string]any{
		keyGenericArn:   l.Arn,
		keyGenericName:  l.Name,
		keyType:         l.Type,
		keyCreationTime: l.CreationTime,
		keyTagsField:    toTagObjects(l.Tags),
	}
	if l.Description != "" {
		out["Description"] = l.Description
	}

	if len(l.RequiredMetrics) > 0 {
		out["RequiredMetrics"] = l.RequiredMetrics
	}

	return marshalWire(out)
}

type pagedRequest struct {
	NextToken  string `json:"NextToken"`
	MaxResults int32  `json:"MaxResults"`
}

func (h *Handler) handleListLeaderboards(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[pagedRequest](body)
	if err != nil {
		return nil, err
	}

	list, next := h.Backend.ListLeaderboards(ctx, req.NextToken, req.MaxResults)
	items := make([]map[string]any, 0, len(list))

	for _, l := range list {
		items = append(items, map[string]any{
			keyGenericArn: l.Arn, keyGenericName: l.Name,
			keyCreationTime: l.CreationTime, keyLastModifiedTime: l.LastModifiedTime,
		})
	}

	return listResp("Items", items, next)
}

func (h *Handler) handleDeleteLeaderboard(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[leaderboardArnRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings(keyGenericArn, req.Arn); err != nil {
		return nil, err
	}

	return nil, h.Backend.DeleteLeaderboard(ctx, req.Arn)
}

type addCandidateRequest struct {
	Labels            map[string]string             `json:"Labels"`
	CandidateConfig   *LeaderboardCandidateConfig   `json:"CandidateConfig"`
	LeaderboardArn    string                        `json:"LeaderboardArn"`
	DisplayName       string                        `json:"DisplayName"`
	EvaluationResults []LeaderboardEvaluationResult `json:"EvaluationResults"`
}

func (h *Handler) handleAddCandidate(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[addCandidateRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings("LeaderboardArn", req.LeaderboardArn); err != nil {
		return nil, err
	}

	if req.CandidateConfig == nil {
		return nil, validationErr("CandidateConfig is required")
	}

	id, err := h.Backend.AddCandidate(ctx, AddCandidateOptions{
		LeaderboardArn:    req.LeaderboardArn,
		CandidateConfig:   *req.CandidateConfig,
		EvaluationResults: req.EvaluationResults,
		DisplayName:       req.DisplayName,
		Labels:            req.Labels,
	})
	if err != nil {
		return nil, err
	}

	return marshalWire(map[string]string{"CandidateId": id})
}

type candidateRequest struct {
	CandidateID    string `json:"CandidateId"`
	LeaderboardArn string `json:"LeaderboardArn"`
}

func (h *Handler) handleGetCandidate(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[candidateRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings("CandidateId", req.CandidateID, "LeaderboardArn", req.LeaderboardArn); err != nil {
		return nil, err
	}

	c, err := h.Backend.GetCandidate(ctx, req.LeaderboardArn, req.CandidateID)
	if err != nil {
		return nil, err
	}

	return marshalWire(c)
}

func (h *Handler) handleDeleteCandidate(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[candidateRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings("CandidateId", req.CandidateID, "LeaderboardArn", req.LeaderboardArn); err != nil {
		return nil, err
	}

	return nil, h.Backend.DeleteCandidate(ctx, req.LeaderboardArn, req.CandidateID)
}

type listCandidatesRequest struct {
	Filters *struct {
		DatasetArn      string `json:"DatasetArn"`
		EvalCriteriaArn string `json:"EvalCriteriaArn"`
	} `json:"Filters"`
	SortMetric     *LeaderboardSortMetric `json:"SortMetric"`
	LeaderboardArn string                 `json:"LeaderboardArn"`
	NextToken      string                 `json:"NextToken"`
	SortBy         string                 `json:"SortBy"`
	SortOrder      string                 `json:"SortOrder"`
	MaxResults     int32                  `json:"MaxResults"`
}

type candidateSummaryResult struct {
	RecordedAt    awstime.EpochTime  `json:"RecordedAt"`
	Metrics       map[string]float64 `json:"Metrics"`
	CriterionName string             `json:"CriterionName"`
	SourceID      string             `json:"SourceId,omitempty"`
}

func (h *Handler) handleListCandidates(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[listCandidatesRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings("LeaderboardArn", req.LeaderboardArn); err != nil {
		return nil, err
	}

	params := ListCandidatesParams{
		LeaderboardArn: req.LeaderboardArn,
		SortBy:         req.SortBy,
		SortOrder:      req.SortOrder,
		SortMetric:     req.SortMetric,
		NextToken:      req.NextToken,
		MaxResults:     req.MaxResults,
	}
	if req.Filters != nil {
		params.DatasetArn = req.Filters.DatasetArn
		params.EvalCriteria = req.Filters.EvalCriteriaArn
	}

	list, next, err := h.Backend.ListCandidates(ctx, params)
	if err != nil {
		return nil, err
	}

	items := make([]map[string]any, 0, len(list))

	for _, c := range list {
		latest := latestResults(c.EvaluationResults)
		results := make([]candidateSummaryResult, 0, len(latest))

		for _, r := range latest {
			results = append(results, candidateSummaryResult{
				CriterionName: r.CriterionName, Metrics: r.Metrics, RecordedAt: r.RecordedAt, SourceID: r.SourceID,
			})
		}

		item := map[string]any{
			"CandidateId":       c.CandidateID,
			"CandidateConfig":   c.CandidateConfig,
			"EvaluationResults": results,
		}
		if c.DisplayName != "" {
			item["DisplayName"] = c.DisplayName
		}

		if len(c.Labels) > 0 {
			item["Labels"] = c.Labels
		}

		items = append(items, item)
	}

	return listResp("Items", items, next)
}
