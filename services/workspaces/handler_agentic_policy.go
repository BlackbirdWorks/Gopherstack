package workspaces

import (
	"context"

	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
	"github.com/blackbirdworks/gopherstack/pkgs/service"
)

func (h *Handler) buildAgenticPolicyOps() map[string]service.JSONOpFunc {
	return map[string]service.JSONOpFunc{
		"CreateAgentEnforcedPolicy": service.WrapOp(
			func(_ context.Context, r *createPolicyInput) (*createPolicyOutput, error) {
				return h.createPolicy(policyKindAgent, r)
			}),
		"CreateWorkspaceEnforcedPolicy": service.WrapOp(
			func(_ context.Context, r *createPolicyInput) (*createPolicyOutput, error) {
				return h.createPolicy(policyKindWorkspace, r)
			}),
		"BatchGetAgentEnforcedPolicy": service.WrapOp(
			func(_ context.Context, r *batchGetPolicyInput) (*batchGetPolicyOutput, error) {
				return h.batchGetPolicy(policyKindAgent, r)
			}),
		"BatchGetWorkspaceEnforcedPolicy": service.WrapOp(
			func(_ context.Context, r *batchGetPolicyInput) (*batchGetPolicyOutput, error) {
				return h.batchGetPolicy(policyKindWorkspace, r)
			}),
		"ListAgentEnforcedPolicies": service.WrapOp(
			func(_ context.Context, r *listPoliciesInput) (*listPoliciesOutput, error) {
				return h.listPolicies(policyKindAgent, r)
			}),
		"ListWorkspaceEnforcedPolicies": service.WrapOp(
			func(_ context.Context, r *listPoliciesInput) (*listPoliciesOutput, error) {
				return h.listPolicies(policyKindWorkspace, r)
			}),
		"DeleteAgentEnforcedPolicy": service.WrapOp(
			func(_ context.Context, r *deletePolicyInput) (*emptyOutput, error) {
				return &emptyOutput{}, h.Backend.DeleteEnforcedPolicy(policyKindAgent, r.PolicyID)
			}),
		"DeleteWorkspaceEnforcedPolicy": service.WrapOp(
			func(_ context.Context, r *deletePolicyInput) (*emptyOutput, error) {
				return &emptyOutput{}, h.Backend.DeleteEnforcedPolicy(policyKindWorkspace, r.PolicyID)
			}),
		"AssociateAgentEnforcedPolicy": service.WrapOp(
			func(_ context.Context, r *associatePolicyInput) (*emptyOutput, error) {
				return &emptyOutput{}, h.Backend.AssociateEnforcedPolicy(policyKindAgent, r.WorkspaceID, r.PolicyID)
			}),
		"AssociateWorkspaceEnforcedPolicy": service.WrapOp(
			func(_ context.Context, r *associatePolicyInput) (*emptyOutput, error) {
				return &emptyOutput{}, h.Backend.AssociateEnforcedPolicy(policyKindWorkspace, r.WorkspaceID, r.PolicyID)
			}),
	}
}

type createPolicyInput struct {
	ClientToken string    `json:"ClientToken"`
	Name        string    `json:"Name"`
	PolicyBody  string    `json:"PolicyBody"`
	Tags        []tagItem `json:"Tags"`
}

type policySummaryResp struct {
	ID        string  `json:"Id"`
	Name      string  `json:"Name"`
	Owner     string  `json:"Owner"`
	CreatedAt float64 `json:"CreatedAt"`
}

type createPolicyOutput struct {
	PolicySummary policySummaryResp `json:"PolicySummary"`
}

func (h *Handler) createPolicy(kind string, req *createPolicyInput) (*createPolicyOutput, error) {
	tags, err := agenticTagMap(req.Tags)
	if err != nil {
		return nil, err
	}

	v, err := h.Backend.CreateEnforcedPolicy(kind, &AgenticCreateSpec{
		ClientToken: req.ClientToken, Name: req.Name, PolicyBody: req.PolicyBody, Tags: tags,
	})
	if err != nil {
		return nil, err
	}

	return &createPolicyOutput{PolicySummary: policySummaryResp{
		ID: v.ID, Name: v.Name, Owner: v.Owner, CreatedAt: awstime.Epoch(v.CreatedAt),
	}}, nil
}

type policyResp struct {
	ID         string  `json:"Id"`
	Name       string  `json:"Name"`
	Owner      string  `json:"Owner"`
	PolicyBody string  `json:"PolicyBody"`
	CreatedAt  float64 `json:"CreatedAt"`
}

type policyErrorResp struct {
	ErrorCode string `json:"ErrorCode"`
	Message   string `json:"Message"`
	PolicyID  string `json:"PolicyId"`
}

type batchGetPolicyInput struct {
	PolicyIds []string `json:"PolicyIds"` //nolint:revive // wire key
}

type batchGetPolicyOutput struct {
	Policies []policyResp      `json:"Policies"`
	Errors   []policyErrorResp `json:"Errors"`
}

func (h *Handler) batchGetPolicy(kind string, req *batchGetPolicyInput) (*batchGetPolicyOutput, error) {
	found, missing, err := h.Backend.BatchGetEnforcedPolicy(kind, req.PolicyIds)
	if err != nil {
		return nil, err
	}

	out := &batchGetPolicyOutput{Policies: make([]policyResp, 0, len(found)), Errors: []policyErrorResp{}}
	for _, v := range found {
		out.Policies = append(out.Policies, policyResp{
			ID: v.ID, Name: v.Name, Owner: v.Owner, PolicyBody: v.PolicyBody, CreatedAt: awstime.Epoch(v.CreatedAt),
		})
	}

	for _, e := range missing {
		out.Errors = append(out.Errors, policyErrorResp{ErrorCode: errCodeNotFound, Message: e.Message, PolicyID: e.ID})
	}

	return out, nil
}

type listPoliciesInput struct {
	MaxResults *int32 `json:"MaxResults"`
	Owner      string `json:"Owner"`
	NextToken  string `json:"NextToken"`
}

type policyListSummaryResp struct {
	ID    string `json:"Id"`
	Name  string `json:"Name"`
	Owner string `json:"Owner"`
}

type listPoliciesOutput struct {
	NextToken       string                  `json:"NextToken,omitempty"`
	PolicySummaries []policyListSummaryResp `json:"PolicySummaries"`
}

func (h *Handler) listPolicies(kind string, req *listPoliciesInput) (*listPoliciesOutput, error) {
	views, next, err := h.Backend.ListEnforcedPolicies(kind, req.Owner, req.NextToken, req.MaxResults)
	if err != nil {
		return nil, err
	}

	out := &listPoliciesOutput{NextToken: next, PolicySummaries: make([]policyListSummaryResp, 0, len(views))}
	for _, v := range views {
		out.PolicySummaries = append(out.PolicySummaries, policyListSummaryResp{ID: v.ID, Name: v.Name, Owner: v.Owner})
	}

	return out, nil
}

type deletePolicyInput struct {
	PolicyID string `json:"PolicyId"`
}

type associatePolicyInput struct {
	PolicyID    string `json:"PolicyId"`
	WorkspaceID string `json:"WorkspaceId"`
}
