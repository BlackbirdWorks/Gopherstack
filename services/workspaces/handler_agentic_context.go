package workspaces

import (
	"context"

	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
	"github.com/blackbirdworks/gopherstack/pkgs/service"
)

func (h *Handler) buildAgenticContextOps() map[string]service.JSONOpFunc {
	return map[string]service.JSONOpFunc{
		"CreateAgenticContext":              service.WrapOp(h.handleCreateAgenticContext),
		"GetAgenticContext":                 service.WrapOp(h.handleGetAgenticContext),
		"BatchGetAgenticContextMetadata":    service.WrapOp(h.handleBatchGetAgenticContextMetadata),
		"ListAgenticContexts":               service.WrapOp(h.handleListAgenticContexts),
		"DeleteAgenticContext":              service.WrapOp(h.handleDeleteAgenticContext),
		"AssociateWorkspaceAgenticContexts": service.WrapOp(h.handleAssociateWorkspaceAgenticContexts),
		"DisassociateWorkspaceAgenticContexts": service.WrapOp(
			h.handleDisassociateWorkspaceAgenticContexts,
		),
	}
}

func agenticTagMap(tags []tagItem) (map[string]string, error) {
	out := make(map[string]string, len(tags))

	for _, t := range tags {
		if _, dup := out[t.Key]; dup {
			return nil, validationErr("tag key %q appears more than once", t.Key)
		}

		out[t.Key] = t.Value
	}

	return out, nil
}

type createAgenticContextInput struct {
	ContextBody    *string   `json:"ContextBody"`
	ClientToken    string    `json:"ClientToken"`
	ContextType    string    `json:"ContextType"`
	Name           string    `json:"Name"`
	TargetFilePath string    `json:"TargetFilePath"`
	Description    string    `json:"Description"`
	Tags           []tagItem `json:"Tags"`
}

type createAgenticContextOutput struct {
	AgenticContextID string `json:"AgenticContextId"`
}

func (h *Handler) handleCreateAgenticContext(
	_ context.Context, req *createAgenticContextInput,
) (*createAgenticContextOutput, error) {
	tags, err := agenticTagMap(req.Tags)
	if err != nil {
		return nil, err
	}

	id, err := h.Backend.CreateAgenticContext(&AgenticCreateSpec{
		ClientToken: req.ClientToken, Name: req.Name, Description: req.Description,
		ContextType: req.ContextType, TargetFile: req.TargetFilePath, ContextBody: req.ContextBody, Tags: tags,
	})
	if err != nil {
		return nil, err
	}

	return &createAgenticContextOutput{AgenticContextID: id}, nil
}

type agenticContextResp struct {
	ID                   string  `json:"Id"`
	Name                 string  `json:"Name"`
	ContextType          string  `json:"ContextType"`
	TargetFilePath       string  `json:"TargetFilePath"`
	ContextBody          string  `json:"ContextBody,omitempty"`
	Description          string  `json:"Description,omitempty"`
	ContextBodySizeBytes int32   `json:"ContextBodySizeBytes"`
	CreatedAt            float64 `json:"CreatedAt"`
	UpdatedAt            float64 `json:"UpdatedAt"`
}

type agenticContextMetadataResp struct {
	ID                   string  `json:"Id"`
	Name                 string  `json:"Name"`
	ContextType          string  `json:"ContextType"`
	TargetFilePath       string  `json:"TargetFilePath"`
	Description          string  `json:"Description,omitempty"`
	ContextBodySizeBytes int32   `json:"ContextBodySizeBytes"`
	CreatedAt            float64 `json:"CreatedAt"`
	UpdatedAt            float64 `json:"UpdatedAt"`
}

type agenticContextSummaryResp struct {
	ID          string `json:"Id"`
	Name        string `json:"Name"`
	ContextType string `json:"ContextType"`
	Description string `json:"Description,omitempty"`
}

type agenticContextIDInput struct {
	AgenticContextID string `json:"AgenticContextId"`
}

type getAgenticContextOutput struct {
	AgenticContext agenticContextResp `json:"AgenticContext"`
}

func (h *Handler) handleGetAgenticContext(
	_ context.Context, req *agenticContextIDInput,
) (*getAgenticContextOutput, error) {
	v, err := h.Backend.GetAgenticContext(req.AgenticContextID)
	if err != nil {
		return nil, err
	}

	return &getAgenticContextOutput{AgenticContext: agenticContextResp{
		ID: v.ID, Name: v.Name, ContextType: v.ContextType, TargetFilePath: v.TargetFilePath,
		ContextBody: v.Body, Description: v.Description, ContextBodySizeBytes: v.BodySize,
		CreatedAt: awstime.Epoch(v.CreatedAt), UpdatedAt: awstime.Epoch(v.UpdatedAt),
	}}, nil
}

type contextErrorResp struct {
	AgenticContextID string `json:"AgenticContextId"`
	ErrorCode        string `json:"ErrorCode"`
	Message          string `json:"Message"`
}

type batchGetAgenticContextMetadataInput struct {
	AgenticContextIds []string `json:"AgenticContextIds"` //nolint:revive // wire key
}

type batchGetAgenticContextMetadataOutput struct {
	AgenticContextMetadata []agenticContextMetadataResp `json:"AgenticContextMetadata"`
	Errors                 []contextErrorResp           `json:"Errors"`
}

func (h *Handler) handleBatchGetAgenticContextMetadata(
	_ context.Context, req *batchGetAgenticContextMetadataInput,
) (*batchGetAgenticContextMetadataOutput, error) {
	found, missing, err := h.Backend.BatchGetAgenticContextMetadata(req.AgenticContextIds)
	if err != nil {
		return nil, err
	}

	out := &batchGetAgenticContextMetadataOutput{
		AgenticContextMetadata: make([]agenticContextMetadataResp, 0, len(found)), Errors: []contextErrorResp{},
	}
	for _, v := range found {
		out.AgenticContextMetadata = append(out.AgenticContextMetadata, agenticContextMetadataResp{
			ID: v.ID, Name: v.Name, ContextType: v.ContextType, TargetFilePath: v.TargetFilePath,
			Description: v.Description, ContextBodySizeBytes: v.BodySize,
			CreatedAt: awstime.Epoch(v.CreatedAt), UpdatedAt: awstime.Epoch(v.UpdatedAt),
		})
	}

	for _, e := range missing {
		out.Errors = append(
			out.Errors,
			contextErrorResp{AgenticContextID: e.ID, ErrorCode: errCodeNotFound, Message: e.Message},
		)
	}

	return out, nil
}

type listAgenticContextsInput struct {
	MaxResults  *int32 `json:"MaxResults"`
	ContextType string `json:"ContextType"`
	NextToken   string `json:"NextToken"`
}

type listAgenticContextsOutput struct {
	NextToken               string                      `json:"NextToken,omitempty"`
	AgenticContextSummaries []agenticContextSummaryResp `json:"AgenticContextSummaries"`
}

func (h *Handler) handleListAgenticContexts(
	_ context.Context, req *listAgenticContextsInput,
) (*listAgenticContextsOutput, error) {
	views, next, err := h.Backend.ListAgenticContexts(req.ContextType, req.NextToken, req.MaxResults)
	if err != nil {
		return nil, err
	}

	out := &listAgenticContextsOutput{
		NextToken:               next,
		AgenticContextSummaries: make([]agenticContextSummaryResp, 0, len(views)),
	}
	for _, v := range views {
		out.AgenticContextSummaries = append(out.AgenticContextSummaries, agenticContextSummaryResp{
			ID: v.ID, Name: v.Name, ContextType: v.ContextType, Description: v.Description,
		})
	}

	return out, nil
}

func (h *Handler) handleDeleteAgenticContext(_ context.Context, req *agenticContextIDInput) (*emptyOutput, error) {
	return &emptyOutput{}, h.Backend.DeleteAgenticContext(req.AgenticContextID)
}

type workspaceContextIDsInput struct {
	WorkspaceID       string   `json:"WorkspaceId"`
	AgenticContextIds []string `json:"AgenticContextIds"` //nolint:revive // wire key
}

func (h *Handler) handleAssociateWorkspaceAgenticContexts(
	_ context.Context, req *workspaceContextIDsInput,
) (*emptyOutput, error) {
	return &emptyOutput{}, h.Backend.AssociateWorkspaceAgenticContexts(req.WorkspaceID, req.AgenticContextIds)
}

func (h *Handler) handleDisassociateWorkspaceAgenticContexts(
	_ context.Context, req *workspaceContextIDsInput,
) (*emptyOutput, error) {
	return &emptyOutput{}, h.Backend.DisassociateWorkspaceAgenticContexts(req.WorkspaceID, req.AgenticContextIds)
}
