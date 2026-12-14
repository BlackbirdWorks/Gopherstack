package lakeformation

import (
	"context"
	"encoding/json/v2"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

type createRLSPolicyInput struct {
	Name              string      `json:"Name"`
	FilterExpression  string      `json:"FilterExpression"`
	AttachmentColumns []RLSColumn `json:"AttachmentColumns"`
}

type rlsPolicyNameInput struct {
	Name string `json:"Name"`
}

type updateRLSPolicyInput struct {
	FilterExpression *string `json:"FilterExpression"`
	Name             string  `json:"Name"`
}

type attachRLSPolicyInput struct {
	Resource   *Resource          `json:"Resource"`
	Condition  *Condition         `json:"Condition"`
	Principal  *DataLakePrincipal `json:"Principal"`
	Name       string             `json:"Name"`
	SetDefault bool               `json:"SetDefault"`
}

type detachRLSPolicyInput struct {
	Resource      *Resource          `json:"Resource"`
	Principal     *DataLakePrincipal `json:"Principal"`
	Name          string             `json:"Name"`
	RemoveDefault bool               `json:"RemoveDefault"`
}

type listRLSPoliciesInput struct {
	NextToken  string `json:"NextToken"`
	MaxResults int    `json:"MaxResults"`
}

type listRLSPolicyAttachmentsInput struct {
	Principal  *DataLakePrincipal `json:"Principal"`
	Resource   *Resource          `json:"Resource"`
	PolicyName string             `json:"PolicyName"`
	NextToken  string             `json:"NextToken"`
	MaxResults int                `json:"MaxResults"`
}

type analyzeAccessInput struct {
	Principal         *DataLakePrincipal `json:"Principal"`
	Resource          *Resource          `json:"Resource"`
	ContextAttributes []ContextAttribute `json:"ContextAttributes"`
	Groups            []string           `json:"Groups"`
}

type getGlueFunctionSessionContextInput struct {
	DurationSeconds         *int32   `json:"DurationSeconds"`
	UserDefinedFunctionArns []string `json:"UserDefinedFunctionArns"`
}

type getTemporaryGlueFunctionCredentialsInput struct {
	UserDefinedFunctionArn string `json:"UserDefinedFunctionArn"`
}

func decodeRLSInput(h *Handler, c *echo.Context, body []byte, in any) bool {
	if len(body) == 0 {
		return true
	}

	if err := json.Unmarshal(body, in, jsonx.V1()); err != nil {
		_ = h.writeError(c, http.StatusBadRequest, "InvalidInputException", err.Error())

		return false
	}

	return true
}

func (h *Handler) handleCreateRLSPolicy(ctx context.Context, c *echo.Context, body []byte) error {
	var in createRLSPolicyInput
	if !decodeRLSInput(h, c, body, &in) {
		return nil
	}

	if err := h.Backend.CreateRLSPolicy(ctx, in.Name, in.FilterExpression, in.AttachmentColumns); err != nil {
		return h.handleError(c, err)
	}

	return c.JSON(http.StatusOK, struct{}{})
}

func (h *Handler) handleGetRLSPolicy(_ context.Context, c *echo.Context, body []byte) error {
	var in rlsPolicyNameInput
	if !decodeRLSInput(h, c, body, &in) {
		return nil
	}

	p, err := h.Backend.GetRLSPolicy(in.Name)
	if err != nil {
		return h.handleError(c, err)
	}

	return c.JSON(http.StatusOK, struct {
		RLSPolicy *RLSPolicy `json:"RLSPolicy"`
	}{RLSPolicy: p})
}

func (h *Handler) handleUpdateRLSPolicy(_ context.Context, c *echo.Context, body []byte) error {
	var in updateRLSPolicyInput
	if !decodeRLSInput(h, c, body, &in) {
		return nil
	}

	if err := h.Backend.UpdateRLSPolicy(in.Name, in.FilterExpression); err != nil {
		return h.handleError(c, err)
	}

	return c.JSON(http.StatusOK, struct{}{})
}

func (h *Handler) handleDeleteRLSPolicy(_ context.Context, c *echo.Context, body []byte) error {
	var in rlsPolicyNameInput
	if !decodeRLSInput(h, c, body, &in) {
		return nil
	}

	if err := h.Backend.DeleteRLSPolicy(in.Name); err != nil {
		return h.handleError(c, err)
	}

	return c.JSON(http.StatusOK, struct{}{})
}

func (h *Handler) handleListRLSPolicies(_ context.Context, c *echo.Context, body []byte) error {
	var in listRLSPoliciesInput
	if !decodeRLSInput(h, c, body, &in) {
		return nil
	}

	policies, next := h.Backend.ListRLSPolicies(in.MaxResults, in.NextToken)

	return c.JSON(http.StatusOK, struct {
		NextToken   string       `json:"NextToken,omitempty"`
		RLSPolicies []*RLSPolicy `json:"RLSPolicies"`
	}{NextToken: next, RLSPolicies: policies})
}

func (h *Handler) handleAttachRLSPolicy(ctx context.Context, c *echo.Context, body []byte) error {
	var in attachRLSPolicyInput
	if !decodeRLSInput(h, c, body, &in) {
		return nil
	}

	if err := h.Backend.AttachRLSPolicy(
		ctx,
		in.Name,
		in.Resource,
		in.Principal,
		in.Condition,
		in.SetDefault,
	); err != nil {
		return h.handleError(c, err)
	}

	return c.JSON(http.StatusOK, struct{}{})
}

func (h *Handler) handleDetachRLSPolicy(_ context.Context, c *echo.Context, body []byte) error {
	var in detachRLSPolicyInput
	if !decodeRLSInput(h, c, body, &in) {
		return nil
	}

	if err := h.Backend.DetachRLSPolicy(in.Name, in.Resource, in.Principal, in.RemoveDefault); err != nil {
		return h.handleError(c, err)
	}

	return c.JSON(http.StatusOK, struct{}{})
}

func (h *Handler) handleListRLSPolicyAttachments(_ context.Context, c *echo.Context, body []byte) error {
	var in listRLSPolicyAttachmentsInput
	if !decodeRLSInput(h, c, body, &in) {
		return nil
	}

	atts, next := h.Backend.ListRLSPolicyAttachments(
		in.PolicyName,
		in.Principal,
		in.Resource,
		in.MaxResults,
		in.NextToken,
	)

	return c.JSON(http.StatusOK, struct {
		NextToken            string                 `json:"NextToken,omitempty"`
		RLSPolicyAttachments []*RLSPolicyAttachment `json:"RLSPolicyAttachments"`
	}{NextToken: next, RLSPolicyAttachments: atts})
}

func (h *Handler) handleAnalyzeAccess(_ context.Context, c *echo.Context, body []byte) error {
	var in analyzeAccessInput
	if !decodeRLSInput(h, c, body, &in) {
		return nil
	}

	decision, err := h.Backend.AnalyzeAccess(in.Principal, in.Resource, in.ContextAttributes, in.Groups)
	if err != nil {
		return h.handleError(c, err)
	}

	return c.JSON(http.StatusOK, struct {
		AccessDecision *AccessDecision `json:"AccessDecision"`
	}{AccessDecision: decision})
}

func (h *Handler) handleGetGlueFunctionSessionContext(_ context.Context, c *echo.Context, body []byte) error {
	var in getGlueFunctionSessionContextInput
	if !decodeRLSInput(h, c, body, &in) {
		return nil
	}

	s, err := h.Backend.GetGlueFunctionSessionContext(in.UserDefinedFunctionArns, in.DurationSeconds)
	if err != nil {
		return h.handleError(c, err)
	}

	return c.JSON(http.StatusOK, struct {
		SessionContextID string  `json:"SessionContextId"`
		Expiration       float64 `json:"Expiration"`
	}{SessionContextID: s.ID, Expiration: awstime.Epoch(s.Expiration)})
}

func (h *Handler) handleGetTemporaryGlueFunctionCredentials(_ context.Context, c *echo.Context, body []byte) error {
	var in getTemporaryGlueFunctionCredentialsInput
	if !decodeRLSInput(h, c, body, &in) {
		return nil
	}

	creds, err := h.Backend.GetTemporaryGlueFunctionCredentials(in.UserDefinedFunctionArn)
	if err != nil {
		return h.handleError(c, err)
	}

	return c.JSON(http.StatusOK, creds)
}
