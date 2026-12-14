package workspaces

import (
	"context"

	"github.com/blackbirdworks/gopherstack/pkgs/service"
)

func (h *Handler) buildAgenticWorkspaceOps() map[string]service.JSONOpFunc {
	return map[string]service.JSONOpFunc{
		"AssociateWorkspaceModels":               service.WrapOp(h.handleAssociateWorkspaceModels),
		"DisassociateWorkspaceModels":            service.WrapOp(h.handleDisassociateWorkspaceModels),
		"AssociateWorkspaceAgenticConnectors":    service.WrapOp(h.handleAssociateWorkspaceAgenticConnectors),
		"DisassociateWorkspaceAgenticConnectors": service.WrapOp(h.handleDisassociateWorkspaceAgenticConnectors),
		"GetAgenticWorkspaceConfiguration":       service.WrapOp(h.handleGetAgenticWorkspaceConfiguration),
	}
}

type workspaceModelIDsInput struct {
	WorkspaceID string   `json:"WorkspaceId"`
	ModelIds    []string `json:"ModelIds"` //nolint:revive // wire key
}

func (h *Handler) handleAssociateWorkspaceModels(_ context.Context, req *workspaceModelIDsInput) (*emptyOutput, error) {
	return &emptyOutput{}, h.Backend.AssociateWorkspaceModels(req.WorkspaceID, req.ModelIds)
}

func (h *Handler) handleDisassociateWorkspaceModels(
	_ context.Context, req *workspaceModelIDsInput,
) (*emptyOutput, error) {
	return &emptyOutput{}, h.Backend.DisassociateWorkspaceModels(req.WorkspaceID, req.ModelIds)
}

type workspaceConnectorIDsInput struct {
	WorkspaceID         string   `json:"WorkspaceId"`
	AgenticConnectorIds []string `json:"AgenticConnectorIds"` //nolint:revive // wire key
}

func (h *Handler) handleAssociateWorkspaceAgenticConnectors(
	_ context.Context, req *workspaceConnectorIDsInput,
) (*emptyOutput, error) {
	return &emptyOutput{}, h.Backend.AssociateWorkspaceAgenticConnectors(req.WorkspaceID, req.AgenticConnectorIds)
}

func (h *Handler) handleDisassociateWorkspaceAgenticConnectors(
	_ context.Context, req *workspaceConnectorIDsInput,
) (*emptyOutput, error) {
	return &emptyOutput{}, h.Backend.DisassociateWorkspaceAgenticConnectors(req.WorkspaceID, req.AgenticConnectorIds)
}

type getAgenticWorkspaceConfigurationInput struct {
	WorkspaceID string `json:"WorkspaceId"`
}

type policyAssociationResp struct {
	PolicyID   string `json:"PolicyId"`
	SyncStatus string `json:"SyncStatus"`
}

type runtimeStateResp struct {
	Status       string `json:"Status"`
	ErrorCode    string `json:"ErrorCode,omitempty"`
	ErrorMessage string `json:"ErrorMessage,omitempty"`
}

type workspaceContextResp struct {
	ID          string `json:"Id"`
	Name        string `json:"Name"`
	ContextType string `json:"ContextType"`
	FileName    string `json:"FileName"`
}

type agenticWorkspaceConfigurationResp struct {
	AgentRuntime            runtimeResp            `json:"AgentRuntime"`
	AgentEnforcedPolicy     *policyAssociationResp `json:"AgentEnforcedPolicy,omitempty"`
	WorkspaceEnforcedPolicy *policyAssociationResp `json:"WorkspaceEnforcedPolicy,omitempty"`
	AgenticRuntimeState     *runtimeStateResp      `json:"AgenticRuntimeState,omitempty"`
	AgenticManagementMode   string                 `json:"AgenticManagementMode,omitempty"`
	Models                  []runtimeResp          `json:"Models"`
	Connectors              []runtimeResp          `json:"Connectors"`
	Contexts                []workspaceContextResp `json:"Contexts"`
}

type getAgenticWorkspaceConfigurationOutput struct {
	AgenticWorkspaceConfiguration agenticWorkspaceConfigurationResp `json:"AgenticWorkspaceConfiguration"`
}

func toPolicyAssociationResp(a *AgenticPolicyAssociationView) *policyAssociationResp {
	if a == nil {
		return nil
	}

	return &policyAssociationResp{PolicyID: a.PolicyID, SyncStatus: a.SyncStatus}
}

func namedResps(in []AgenticNamed) []runtimeResp {
	out := make([]runtimeResp, 0, len(in))
	for _, n := range in {
		out = append(out, runtimeResp(n))
	}

	return out
}

func (h *Handler) handleGetAgenticWorkspaceConfiguration(
	_ context.Context, req *getAgenticWorkspaceConfigurationInput,
) (*getAgenticWorkspaceConfigurationOutput, error) {
	v, err := h.Backend.GetAgenticWorkspaceConfiguration(req.WorkspaceID)
	if err != nil {
		return nil, err
	}

	resp := agenticWorkspaceConfigurationResp{
		AgentRuntime:            runtimeResp{ID: v.Runtime.ID, Name: v.Runtime.Name},
		AgentEnforcedPolicy:     toPolicyAssociationResp(v.AgentPolicy),
		WorkspaceEnforcedPolicy: toPolicyAssociationResp(v.WorkspacePolicy),
		AgenticManagementMode:   v.Mode,
		Models:                  namedResps(v.Models),
		Connectors:              namedResps(v.Connectors),
		Contexts:                make([]workspaceContextResp, 0, len(v.Contexts)),
	}

	if v.RuntimeState != nil {
		resp.AgenticRuntimeState = &runtimeStateResp{
			Status:       v.RuntimeState.Status,
			ErrorCode:    v.RuntimeState.ErrorCode,
			ErrorMessage: v.RuntimeState.ErrorMessage,
		}
	}

	for _, c := range v.Contexts {
		resp.Contexts = append(resp.Contexts, workspaceContextResp{
			ID: c.ID, Name: c.Name, ContextType: c.ContextType, FileName: c.TargetFilePath,
		})
	}

	return &getAgenticWorkspaceConfigurationOutput{AgenticWorkspaceConfiguration: resp}, nil
}
