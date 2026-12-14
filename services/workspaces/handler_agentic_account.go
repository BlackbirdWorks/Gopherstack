package workspaces

import (
	"context"

	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
	"github.com/blackbirdworks/gopherstack/pkgs/service"
)

func (h *Handler) buildAgenticAccountOps() map[string]service.JSONOpFunc {
	return map[string]service.JSONOpFunc{
		"GetAgenticAccountSetup":                 service.WrapOp(h.handleGetAgenticAccountSetup),
		"StartAgenticAccountSetup":               service.WrapOp(h.handleStartAgenticAccountSetup),
		"ListSupportedModels":                    service.WrapOp(h.handleListSupportedModels),
		"BatchGetModel":                          service.WrapOp(h.handleBatchGetModel),
		"AssociateAccountModels":                 service.WrapOp(h.handleAssociateAccountModels),
		"DisassociateAccountModels":              service.WrapOp(h.handleDisassociateAccountModels),
		"ListAccountModels":                      service.WrapOp(h.handleListAccountModels),
		"ListAgenticConnectors":                  service.WrapOp(h.handleListAgenticConnectors),
		"BatchGetAgenticConnector":               service.WrapOp(h.handleBatchGetAgenticConnector),
		"UpdateAgenticConnectorActivationStatus": service.WrapOp(h.handleUpdateConnectorActivation),
		"BatchGetAgentRuntime":                   service.WrapOp(h.handleBatchGetAgentRuntime),
	}
}

type agenticSetupResp struct {
	Status string `json:"Status"`
}

type agenticSetupOutput struct {
	AgenticAccountSetup agenticSetupResp `json:"AgenticAccountSetup"`
}

type emptyInput struct{}

func (h *Handler) handleGetAgenticAccountSetup(_ context.Context, _ *emptyInput) (*agenticSetupOutput, error) {
	v, err := h.Backend.GetAgenticAccountSetup()
	if err != nil {
		return nil, err
	}

	return &agenticSetupOutput{AgenticAccountSetup: agenticSetupResp(v)}, nil
}

type startAgenticAccountSetupInput struct {
	ClientToken string `json:"ClientToken"`
}

func (h *Handler) handleStartAgenticAccountSetup(
	_ context.Context, req *startAgenticAccountSetupInput,
) (*agenticSetupOutput, error) {
	v, err := h.Backend.StartAgenticAccountSetup(req.ClientToken)
	if err != nil {
		return nil, err
	}

	return &agenticSetupOutput{AgenticAccountSetup: agenticSetupResp(v)}, nil
}

type pagedInput struct {
	MaxResults *int32 `json:"MaxResults"`
	NextToken  string `json:"NextToken"`
}

type modelResp struct {
	ModelID string `json:"ModelId"`
	Name    string `json:"Name"`
}

type accountModelResp struct {
	ModelID string `json:"ModelId"`
	Name    string `json:"Name,omitempty"`
	Status  string `json:"Status"`
}

type listSupportedModelsOutput struct {
	NextToken      string      `json:"NextToken,omitempty"`
	ModelSummaries []modelResp `json:"ModelSummaries"`
}

func (h *Handler) handleListSupportedModels(_ context.Context, req *pagedInput) (*listSupportedModelsOutput, error) {
	models, next, err := h.Backend.ListSupportedModels(req.NextToken, req.MaxResults)
	if err != nil {
		return nil, err
	}

	out := &listSupportedModelsOutput{NextToken: next, ModelSummaries: make([]modelResp, 0, len(models))}
	for _, m := range models {
		out.ModelSummaries = append(out.ModelSummaries, modelResp{ModelID: m.ID, Name: m.Name})
	}

	return out, nil
}

type modelErrorResp struct {
	ErrorCode string `json:"ErrorCode"`
	Message   string `json:"Message"`
	ModelID   string `json:"ModelId"`
}

type batchGetModelInput struct {
	ModelIds []string `json:"ModelIds"` //nolint:revive // wire key
}

type batchGetModelOutput struct {
	Models []modelResp      `json:"Models"`
	Errors []modelErrorResp `json:"Errors"`
}

func (h *Handler) handleBatchGetModel(_ context.Context, req *batchGetModelInput) (*batchGetModelOutput, error) {
	found, missing, err := h.Backend.BatchGetModel(req.ModelIds)
	if err != nil {
		return nil, err
	}

	out := &batchGetModelOutput{Models: make([]modelResp, 0, len(found)), Errors: []modelErrorResp{}}
	for _, m := range found {
		out.Models = append(out.Models, modelResp{ModelID: m.ID, Name: m.Name})
	}

	for _, e := range missing {
		out.Errors = append(out.Errors, modelErrorResp{ErrorCode: errCodeNotFound, Message: e.Message, ModelID: e.ID})
	}

	return out, nil
}

type modelIDsInput struct {
	ModelIds []string `json:"ModelIds"` //nolint:revive // wire key
}

func (h *Handler) handleAssociateAccountModels(_ context.Context, req *modelIDsInput) (*emptyOutput, error) {
	return &emptyOutput{}, h.Backend.AssociateAccountModels(req.ModelIds)
}

func (h *Handler) handleDisassociateAccountModels(_ context.Context, req *modelIDsInput) (*emptyOutput, error) {
	return &emptyOutput{}, h.Backend.DisassociateAccountModels(req.ModelIds)
}

type listAccountModelsOutput struct {
	NextToken string             `json:"NextToken,omitempty"`
	Models    []accountModelResp `json:"Models"`
}

func (h *Handler) handleListAccountModels(_ context.Context, req *pagedInput) (*listAccountModelsOutput, error) {
	models, next, err := h.Backend.ListAccountModels(req.NextToken, req.MaxResults)
	if err != nil {
		return nil, err
	}

	out := &listAccountModelsOutput{NextToken: next, Models: make([]accountModelResp, 0, len(models))}
	for _, m := range models {
		out.Models = append(out.Models, accountModelResp{ModelID: m.ID, Name: m.Name, Status: accountModelAssociated})
	}

	return out, nil
}

type connectorOAuthResp struct {
	AuthorizationURL string   `json:"AuthorizationUrl,omitempty"`
	ClientID         string   `json:"ClientId,omitempty"`
	ClientSecretArn  string   `json:"ClientSecretArn,omitempty"`
	TokenURL         string   `json:"TokenUrl,omitempty"`
	Scopes           []string `json:"Scopes,omitempty"`
}

type connectorResp struct {
	OAuthConfig      *connectorOAuthResp `json:"OAuthConfig,omitempty"`
	ID               string              `json:"Id"`
	Name             string              `json:"Name"`
	Description      string              `json:"Description,omitempty"`
	ActivationStatus string              `json:"ActivationStatus"`
	AuthType         string              `json:"AuthType"`
	ServerType       string              `json:"ServerType"`
	URL              string              `json:"Url,omitempty"`
	Command          string              `json:"Command,omitempty"`
	Args             []string            `json:"Args,omitempty"`
	AllowedTools     []string            `json:"AllowedTools,omitempty"`
	BlockedTools     []string            `json:"BlockedTools,omitempty"`
	CreatedAt        float64             `json:"CreatedAt,omitempty"`
	UpdatedAt        float64             `json:"UpdatedAt,omitempty"`
}

type connectorSummaryResp struct {
	ID               string `json:"Id"`
	Name             string `json:"Name"`
	Description      string `json:"Description,omitempty"`
	ActivationStatus string `json:"ActivationStatus"`
	AuthType         string `json:"AuthType"`
	ServerType       string `json:"ServerType"`
}

func toConnectorResp(v AgenticConnectorView) connectorResp {
	c := v.Catalog
	r := connectorResp{
		ID: c.ID, Name: c.Name, Description: c.Description, ActivationStatus: v.Status,
		AuthType: c.AuthType, ServerType: c.ServerType, URL: c.URL, Command: c.Command,
		Args: c.Args, AllowedTools: c.AllowedTools, BlockedTools: c.BlockedTools,
		CreatedAt: awstime.Epoch(agenticCatalogEpoch()), UpdatedAt: awstime.Epoch(v.UpdatedAt),
	}

	if c.OAuth != nil {
		r.OAuthConfig = &connectorOAuthResp{
			AuthorizationURL: c.OAuth.AuthorizationURL, ClientID: c.OAuth.ClientID,
			ClientSecretArn: c.OAuth.ClientSecretArn, TokenURL: c.OAuth.TokenURL, Scopes: c.OAuth.Scopes,
		}
	}

	return r
}

type listAgenticConnectorsInput struct {
	MaxResults       *int32 `json:"MaxResults"`
	ActivationStatus string `json:"ActivationStatus"`
	NextToken        string `json:"NextToken"`
}

type listAgenticConnectorsOutput struct {
	NextToken                 string                 `json:"NextToken,omitempty"`
	AgenticConnectorSummaries []connectorSummaryResp `json:"AgenticConnectorSummaries"`
}

func (h *Handler) handleListAgenticConnectors(
	_ context.Context, req *listAgenticConnectorsInput,
) (*listAgenticConnectorsOutput, error) {
	views, next, err := h.Backend.ListAgenticConnectors(req.ActivationStatus, req.NextToken, req.MaxResults)
	if err != nil {
		return nil, err
	}

	out := &listAgenticConnectorsOutput{
		NextToken:                 next,
		AgenticConnectorSummaries: make([]connectorSummaryResp, 0, len(views)),
	}
	for _, v := range views {
		out.AgenticConnectorSummaries = append(out.AgenticConnectorSummaries, connectorSummaryResp{
			ID: v.Catalog.ID, Name: v.Catalog.Name, Description: v.Catalog.Description,
			ActivationStatus: v.Status, AuthType: v.Catalog.AuthType, ServerType: v.Catalog.ServerType,
		})
	}

	return out, nil
}

type connectorErrorResp struct {
	AgenticConnectorID string `json:"AgenticConnectorId"`
	ErrorCode          string `json:"ErrorCode"`
	Message            string `json:"Message"`
}

type batchGetAgenticConnectorInput struct {
	AgenticConnectorIds []string `json:"AgenticConnectorIds"` //nolint:revive // wire key
}

type batchGetAgenticConnectorOutput struct {
	Connectors []connectorResp      `json:"Connectors"`
	Errors     []connectorErrorResp `json:"Errors"`
}

func (h *Handler) handleBatchGetAgenticConnector(
	_ context.Context, req *batchGetAgenticConnectorInput,
) (*batchGetAgenticConnectorOutput, error) {
	found, missing, err := h.Backend.BatchGetAgenticConnector(req.AgenticConnectorIds)
	if err != nil {
		return nil, err
	}

	out := &batchGetAgenticConnectorOutput{
		Connectors: make([]connectorResp, 0, len(found)), Errors: []connectorErrorResp{},
	}
	for _, v := range found {
		out.Connectors = append(out.Connectors, toConnectorResp(v))
	}

	for _, e := range missing {
		out.Errors = append(out.Errors, connectorErrorResp{
			AgenticConnectorID: e.ID, ErrorCode: errCodeNotFound, Message: e.Message,
		})
	}

	return out, nil
}

type updateConnectorActivationInput struct {
	ActivationStatus   string `json:"ActivationStatus"`
	AgenticConnectorID string `json:"AgenticConnectorId"`
}

type updateConnectorActivationOutput struct {
	AgenticConnector connectorResp `json:"AgenticConnector"`
}

func (h *Handler) handleUpdateConnectorActivation(
	_ context.Context, req *updateConnectorActivationInput,
) (*updateConnectorActivationOutput, error) {
	v, err := h.Backend.UpdateAgenticConnectorActivationStatus(req.AgenticConnectorID, req.ActivationStatus)
	if err != nil {
		return nil, err
	}

	return &updateConnectorActivationOutput{AgenticConnector: toConnectorResp(v)}, nil
}

type runtimeResp struct {
	ID   string `json:"Id"`
	Name string `json:"Name"`
}

type runtimeErrorResp struct {
	AgentRuntimeID string `json:"AgentRuntimeId"`
	ErrorCode      string `json:"ErrorCode"`
	Message        string `json:"Message"`
}

type batchGetAgentRuntimeInput struct {
	AgentRuntimeIds []string `json:"AgentRuntimeIds"` //nolint:revive // wire key
}

type batchGetAgentRuntimeOutput struct {
	AgentRuntimes []runtimeResp      `json:"AgentRuntimes"`
	Errors        []runtimeErrorResp `json:"Errors"`
}

func (h *Handler) handleBatchGetAgentRuntime(
	_ context.Context, req *batchGetAgentRuntimeInput,
) (*batchGetAgentRuntimeOutput, error) {
	found, missing, err := h.Backend.BatchGetAgentRuntime(req.AgentRuntimeIds)
	if err != nil {
		return nil, err
	}

	out := &batchGetAgentRuntimeOutput{AgentRuntimes: make([]runtimeResp, 0, len(found)), Errors: []runtimeErrorResp{}}
	for _, r := range found {
		out.AgentRuntimes = append(out.AgentRuntimes, runtimeResp(r))
	}

	for _, e := range missing {
		out.Errors = append(
			out.Errors,
			runtimeErrorResp{AgentRuntimeID: e.ID, ErrorCode: errCodeNotFound, Message: e.Message},
		)
	}

	return out, nil
}
