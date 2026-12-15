package bedrockagent

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

const versionsSegment = "versions"

type retrievalInstructionRequest struct {
	Instruction              *RetrievalInstructionContent `json:"instruction"`
	Tags                     map[string]string            `json:"tags"`
	Name                     string                       `json:"name"`
	Description              string                       `json:"description"`
	ClientToken              string                       `json:"clientToken"`
	CustomerEncryptionKeyArn string                       `json:"customerEncryptionKeyArn"`
}

type retrievalInstructionStateOutput struct {
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
	Name           string    `json:"name"`
	ARN            string    `json:"retrievalInstructionArn"`
	ID             string    `json:"retrievalInstructionId"`
	Status         string    `json:"status"`
	LastTransition string    `json:"lastTransitionStatus"`
}

func stateOutput(r *RetrievalInstruction) retrievalInstructionStateOutput {
	return retrievalInstructionStateOutput{
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, Name: r.Name, ARN: r.ARN, ID: r.ID,
		Status: r.Status, LastTransition: r.LastTransition,
	}
}

type getRetrievalInstructionOutput struct {
	CreatedAt      time.Time                           `json:"createdAt"`
	UpdatedAt      time.Time                           `json:"updatedAt"`
	Instruction    *RetrievalInstructionContent        `json:"instruction,omitempty"`
	Name           string                              `json:"name"`
	ARN            string                              `json:"retrievalInstructionArn"`
	ID             string                              `json:"retrievalInstructionId"`
	Status         string                              `json:"status"`
	LastTransition string                              `json:"lastTransitionStatus"`
	Description    string                              `json:"description,omitempty"`
	KMSKeyARN      string                              `json:"customerEncryptionKeyArn,omitempty"`
	Version        string                              `json:"version"`
	LatestVersion  string                              `json:"latestVersion,omitempty"`
	Reasons        []RetrievalInstructionFailureReason `json:"lastTransitionStatusReasons,omitempty"`
}

type deleteRetrievalInstructionOutput struct {
	ARN     string `json:"retrievalInstructionArn"`
	ID      string `json:"retrievalInstructionId"`
	Version string `json:"version,omitempty"`
}

type retrievalInstructionVersionOutput struct {
	CreatedAt   time.Time `json:"createdAt"`
	ARN         string    `json:"retrievalInstructionArn"`
	ID          string    `json:"retrievalInstructionId"`
	Version     string    `json:"version"`
	Description string    `json:"description,omitempty"`
}

type retrievalInstructionVersionSummary struct {
	CreatedAt time.Time `json:"createdAt"`
	Version   string    `json:"version"`
}

func (h *Handler) handleCreateRetrievalInstruction(ctx context.Context, c *echo.Context, body []byte) error {
	var req retrievalInstructionRequest
	if err := json.Unmarshal(body, &req, jsonx.V1()); err != nil {
		return handleErr(c, err)
	}

	r, err := h.Backend.CreateRetrievalInstruction(ctx, RetrievalInstructionConfig{
		Name: req.Name, Description: req.Description, Instruction: req.Instruction, Tags: req.Tags,
		ClientToken: req.ClientToken, KMSKeyARN: req.CustomerEncryptionKeyArn,
	})
	if err != nil {
		return handleErr(c, err)
	}

	return c.JSON(http.StatusAccepted, stateOutput(r))
}

func (h *Handler) handleUpdateRetrievalInstruction(
	ctx context.Context, c *echo.Context, id string, body []byte,
) error {
	var req retrievalInstructionRequest
	if err := json.Unmarshal(body, &req, jsonx.V1()); err != nil {
		return handleErr(c, err)
	}

	r, err := h.Backend.UpdateRetrievalInstruction(ctx, id, req.Instruction, req.Description)
	if err != nil {
		return handleErr(c, err)
	}

	return c.JSON(http.StatusAccepted, stateOutput(r))
}

func (h *Handler) handleGetRetrievalInstruction(ctx context.Context, c *echo.Context, id string) error {
	v, err := h.Backend.GetRetrievalInstruction(ctx, id, c.QueryParam("retrievalInstructionVersion"))
	if err != nil {
		return handleErr(c, err)
	}

	return c.JSON(http.StatusOK, getRetrievalInstructionOutput{
		CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt, Instruction: v.Instruction, Name: v.Name, ARN: v.ARN,
		ID: v.ID, Status: v.Status, LastTransition: v.LastTransition, Description: v.Description,
		KMSKeyARN: v.KMSKeyARN, Version: v.Version, LatestVersion: v.LatestVersion, Reasons: v.Reasons,
	})
}

func (h *Handler) handleDeleteRetrievalInstruction(ctx context.Context, c *echo.Context, id string) error {
	arnOut, version, err := h.Backend.DeleteRetrievalInstruction(ctx, id, c.QueryParam("retrievalInstructionVersion"))
	if err != nil {
		return handleErr(c, err)
	}

	return c.JSON(http.StatusOK, deleteRetrievalInstructionOutput{ARN: arnOut, ID: id, Version: version})
}

func (h *Handler) handleListRetrievalInstructions(ctx context.Context, c *echo.Context, query url.Values) error {
	maxResults, nextToken := pageParams(query)

	items, token, err := h.Backend.ListRetrievalInstructions(ctx, query.Get("status"), maxResults, nextToken)
	if err != nil {
		return handleErr(c, err)
	}

	out := map[string]any{"retrievalInstructionSummaries": items}
	if token != "" {
		out[keyNextToken] = token
	}

	return c.JSON(http.StatusOK, out)
}

func (h *Handler) handleCreateRetrievalInstructionVersion(
	ctx context.Context, c *echo.Context, id string, body []byte,
) error {
	var req VersionConfig
	if len(body) > 0 {
		var in struct {
			Description string `json:"description"`
			ClientToken string `json:"clientToken"`
		}

		if err := json.Unmarshal(body, &in, jsonx.V1()); err != nil {
			return handleErr(c, err)
		}

		req = VersionConfig{Description: in.Description, ClientToken: in.ClientToken}
	}

	v, arnOut, err := h.Backend.CreateRetrievalInstructionVersion(ctx, id, req)
	if err != nil {
		return handleErr(c, err)
	}

	return c.JSON(http.StatusCreated, retrievalInstructionVersionOutput{
		CreatedAt: v.CreatedAt, ARN: arnOut, ID: id, Version: v.Version, Description: v.Description,
	})
}

func (h *Handler) handleListRetrievalInstructionVersions(
	ctx context.Context, c *echo.Context, id string, query url.Values,
) error {
	maxResults, nextToken := pageParams(query)

	items, token, err := h.Backend.ListRetrievalInstructionVersions(ctx, id, maxResults, nextToken)
	if err != nil {
		return handleErr(c, err)
	}

	summaries := make([]retrievalInstructionVersionSummary, len(items))
	for i, v := range items {
		summaries[i] = retrievalInstructionVersionSummary{CreatedAt: v.CreatedAt, Version: v.Version}
	}

	out := map[string]any{"retrievalInstructionVersionSummaries": summaries}
	if token != "" {
		out[keyNextToken] = token
	}

	return c.JSON(http.StatusOK, out)
}

func (h *Handler) dispatchRetrievalInstructions(
	ctx context.Context, c *echo.Context, path, method string, query url.Values, body []byte,
) error {
	rest := strings.TrimPrefix(strings.TrimPrefix(path, retrievalInstructionsBase), "/")
	if rest == "" {
		switch method {
		case http.MethodPost:
			return h.handleCreateRetrievalInstruction(ctx, c, body)
		case http.MethodGet:
			return h.handleListRetrievalInstructions(ctx, c, query)
		}
	}

	id, suffix, _ := strings.Cut(rest, "/")

	switch {
	case suffix == "" && method == http.MethodGet:
		return h.handleGetRetrievalInstruction(ctx, c, id)
	case suffix == "" && method == http.MethodPut:
		return h.handleUpdateRetrievalInstruction(ctx, c, id, body)
	case suffix == "" && method == http.MethodDelete:
		return h.handleDeleteRetrievalInstruction(ctx, c, id)
	case suffix == versionsSegment && method == http.MethodPost:
		return h.handleCreateRetrievalInstructionVersion(ctx, c, id, body)
	case suffix == versionsSegment && method == http.MethodGet:
		return h.handleListRetrievalInstructionVersions(ctx, c, id, query)
	}

	return c.JSON(http.StatusNotFound, errResp("UnknownOperationException", "unknown retrieval instruction op"))
}

func classifyRetrievalInstructionPath(method, path string) string {
	rest := strings.TrimPrefix(strings.TrimPrefix(path, retrievalInstructionsBase), "/")
	if rest == "" {
		if method == http.MethodPost {
			return opCreateRetrievalInstruction
		}

		return opListRetrievalInstructions
	}

	_, suffix, _ := strings.Cut(rest, "/")

	switch {
	case suffix == versionsSegment && method == http.MethodPost:
		return opCreateRetrievalInstructionVersion
	case suffix == versionsSegment:
		return opListRetrievalInstructionVersions
	case method == http.MethodPut:
		return opUpdateRetrievalInstruction
	case method == http.MethodDelete:
		return opDeleteRetrievalInstruction
	}

	return opGetRetrievalInstruction
}
