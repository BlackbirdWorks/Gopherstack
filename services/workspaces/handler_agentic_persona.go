package workspaces

import (
	"context"

	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
	"github.com/blackbirdworks/gopherstack/pkgs/service"
)

func (h *Handler) buildAgenticPersonaOps() map[string]service.JSONOpFunc {
	return map[string]service.JSONOpFunc{
		"CreateAgenticPersonaConfiguration":   service.WrapOp(h.handleCreateAgenticPersonaConfiguration),
		"BatchGetAgenticPersonaConfiguration": service.WrapOp(h.handleBatchGetAgenticPersonaConfiguration),
		"ListAgenticPersonaConfigurations":    service.WrapOp(h.handleListAgenticPersonaConfigurations),
		"DeleteAgenticPersonaConfiguration":   service.WrapOp(h.handleDeleteAgenticPersonaConfiguration),
	}
}

type createAgenticPersonaConfigurationInput struct {
	AgenticManagementMode     string    `json:"AgenticManagementMode"`
	AgentEnforcedPolicyID     string    `json:"AgentEnforcedPolicyId"`
	ClientToken               string    `json:"ClientToken"`
	Description               string    `json:"Description"`
	Name                      string    `json:"Name"`
	WorkspaceEnforcedPolicyID string    `json:"WorkspaceEnforcedPolicyId"`
	AgenticConnectorIds       []string  `json:"AgenticConnectorIds"` //nolint:revive // wire key
	AgenticContextIds         []string  `json:"AgenticContextIds"`   //nolint:revive // wire key
	ModelIds                  []string  `json:"ModelIds"`            //nolint:revive // wire key
	Tags                      []tagItem `json:"Tags"`
}

type createAgenticPersonaConfigurationOutput struct {
	AgenticPersonaConfigurationID string `json:"AgenticPersonaConfigurationId"`
}

func (h *Handler) handleCreateAgenticPersonaConfiguration(
	_ context.Context, req *createAgenticPersonaConfigurationInput,
) (*createAgenticPersonaConfigurationOutput, error) {
	tags, err := agenticTagMap(req.Tags)
	if err != nil {
		return nil, err
	}

	id, err := h.Backend.CreateAgenticPersonaConfiguration(&AgenticCreateSpec{
		ClientToken: req.ClientToken, Name: req.Name, Description: req.Description,
		Mode: req.AgenticManagementMode, AgentPolicy: req.AgentEnforcedPolicyID,
		WsPolicy: req.WorkspaceEnforcedPolicyID, Models: req.ModelIds,
		Connectors: req.AgenticConnectorIds, Contexts: req.AgenticContextIds, Tags: tags,
	})
	if err != nil {
		return nil, err
	}

	return &createAgenticPersonaConfigurationOutput{AgenticPersonaConfigurationID: id}, nil
}

type personaResp struct {
	ID                        string   `json:"Id"`
	Name                      string   `json:"Name"`
	Description               string   `json:"Description,omitempty"`
	AgenticManagementMode     string   `json:"AgenticManagementMode,omitempty"`
	AgentRuntimeID            string   `json:"AgentRuntimeId"`
	AgentEnforcedPolicyID     string   `json:"AgentEnforcedPolicyId,omitempty"`
	WorkspaceEnforcedPolicyID string   `json:"WorkspaceEnforcedPolicyId,omitempty"`
	ModelIDs                  []string `json:"ModelIds"`
	AgenticConnectorIDs       []string `json:"AgenticConnectorIds,omitempty"`
	AgenticContextIDs         []string `json:"AgenticContextIds,omitempty"`
	CreatedAt                 float64  `json:"CreatedAt"`
}

type personaErrorResp struct {
	AgenticPersonaConfigurationID string `json:"AgenticPersonaConfigurationId"`
	ErrorCode                     string `json:"ErrorCode"`
	Message                       string `json:"Message"`
}

type batchGetAgenticPersonaConfigurationInput struct {
	AgenticPersonaConfigurationIds []string `json:"AgenticPersonaConfigurationIds"` //nolint:revive // wire key
}

type batchGetAgenticPersonaConfigurationOutput struct {
	AgenticPersonaConfigurations []personaResp      `json:"AgenticPersonaConfigurations"`
	Errors                       []personaErrorResp `json:"Errors"`
}

func (h *Handler) handleBatchGetAgenticPersonaConfiguration(
	_ context.Context, req *batchGetAgenticPersonaConfigurationInput,
) (*batchGetAgenticPersonaConfigurationOutput, error) {
	found, missing, err := h.Backend.BatchGetAgenticPersonaConfiguration(req.AgenticPersonaConfigurationIds)
	if err != nil {
		return nil, err
	}

	out := &batchGetAgenticPersonaConfigurationOutput{
		AgenticPersonaConfigurations: make([]personaResp, 0, len(found)), Errors: []personaErrorResp{},
	}
	for _, v := range found {
		out.AgenticPersonaConfigurations = append(out.AgenticPersonaConfigurations, personaResp{
			ID: v.ID, Name: v.Name, Description: v.Description, AgenticManagementMode: v.Mode,
			AgentRuntimeID: v.AgentRuntimeID, AgentEnforcedPolicyID: v.AgentPolicyID,
			WorkspaceEnforcedPolicyID: v.WorkspacePolicyID, ModelIDs: v.ModelIDs,
			AgenticConnectorIDs: v.ConnectorIDs, AgenticContextIDs: v.ContextIDs,
			CreatedAt: awstime.Epoch(v.CreatedAt),
		})
	}

	for _, e := range missing {
		out.Errors = append(out.Errors, personaErrorResp{
			AgenticPersonaConfigurationID: e.ID, ErrorCode: errCodeNotFound, Message: e.Message,
		})
	}

	return out, nil
}

type personaSummaryResp struct {
	ID                    string `json:"Id"`
	Name                  string `json:"Name"`
	Description           string `json:"Description,omitempty"`
	AgenticManagementMode string `json:"AgenticManagementMode,omitempty"`
}

type listAgenticPersonaConfigurationsOutput struct {
	NextToken                            string               `json:"NextToken,omitempty"`
	AgenticPersonaConfigurationSummaries []personaSummaryResp `json:"AgenticPersonaConfigurationSummaries"`
}

func (h *Handler) handleListAgenticPersonaConfigurations(
	_ context.Context, req *pagedInput,
) (*listAgenticPersonaConfigurationsOutput, error) {
	views, next, err := h.Backend.ListAgenticPersonaConfigurations(req.NextToken, req.MaxResults)
	if err != nil {
		return nil, err
	}

	out := &listAgenticPersonaConfigurationsOutput{
		NextToken: next, AgenticPersonaConfigurationSummaries: make([]personaSummaryResp, 0, len(views)),
	}
	for _, v := range views {
		out.AgenticPersonaConfigurationSummaries = append(out.AgenticPersonaConfigurationSummaries,
			personaSummaryResp{ID: v.ID, Name: v.Name, Description: v.Description, AgenticManagementMode: v.Mode})
	}

	return out, nil
}

type deleteAgenticPersonaConfigurationInput struct {
	AgenticPersonaConfigurationID string `json:"AgenticPersonaConfigurationId"`
}

func (h *Handler) handleDeleteAgenticPersonaConfiguration(
	_ context.Context, req *deleteAgenticPersonaConfigurationInput,
) (*emptyOutput, error) {
	return &emptyOutput{}, h.Backend.DeleteAgenticPersonaConfiguration(req.AgenticPersonaConfigurationID)
}
