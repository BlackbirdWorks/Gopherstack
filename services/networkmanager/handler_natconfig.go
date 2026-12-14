package networkmanager

import (
	"context"
	"fmt"
	"net/http"
)

type natRuleRequestWire struct {
	MatchSourceCidr string `json:"MatchSourceCidr"`
	NatCidr         string `json:"NatCidr"`
	RuleNumber      int32  `json:"RuleNumber"`
}

type natRuleWire struct {
	MatchSourceCidr string `json:"MatchSourceCidr,omitempty"`
	NatCidr         string `json:"NatCidr,omitempty"`
	State           string `json:"State,omitempty"`
	RuleNumber      int32  `json:"RuleNumber"`
}

type updateAttachmentNatConfigurationReq struct {
	NatSystemRouteSupport *bool                `json:"NatSystemRouteSupport,omitempty"`
	NatGatewaySupport     string               `json:"NatGatewaySupport,omitempty"`
	ClientToken           string               `json:"ClientToken,omitempty"`
	NatGatewayRules       []natRuleRequestWire `json:"NatGatewayRules,omitempty"`
}

type attachmentNatConfigurationWire struct {
	NatSystemRouteSupport *bool         `json:"NatSystemRouteSupport,omitempty"`
	AttachmentID          string        `json:"AttachmentId,omitempty"`
	NatGatewaySupport     string        `json:"NatGatewaySupport,omitempty"`
	NatGatewayRules       []natRuleWire `json:"NatGatewayRules"`
}

type listAttachmentNatConfigurationsReq struct {
	Filters       map[string][]string `json:"Filters,omitempty"`
	AttachmentID  string              `json:"AttachmentId,omitempty"`
	CoreNetworkID string              `json:"CoreNetworkId,omitempty"`
	NextToken     string              `json:"NextToken,omitempty"`
	MaxResults    int                 `json:"MaxResults,omitempty"`
}

type listAttachmentNatConfigurationsResponse struct {
	NextToken                   string                           `json:"NextToken,omitempty"`
	AttachmentNatConfigurations []attachmentNatConfigurationWire `json:"AttachmentNatConfigurations"`
}

func toAttachmentNatConfigurationWire(c *AttachmentNatConfiguration) attachmentNatConfigurationWire {
	rules := make([]natRuleWire, len(c.Rules))
	for i, r := range c.Rules {
		rules[i] = natRuleWire(r)
	}

	return attachmentNatConfigurationWire{
		AttachmentID:          c.AttachmentID,
		NatGatewaySupport:     c.GatewaySupport,
		NatSystemRouteSupport: c.SystemRouteSupport,
		NatGatewayRules:       rules,
	}
}

func (h *Handler) natConfigRoutes() []route {
	return []route{
		{
			method:  http.MethodPatch,
			pattern: []string{"attachments", paramAttachmentID, "nat-configuration"},
			op:      "UpdateAttachmentNatConfiguration",
			fn:      h.dispatchUpdateAttachmentNatConfiguration,
		},
		{
			method:  http.MethodPost,
			pattern: []string{"nat-configurations"},
			op:      "ListAttachmentNatConfigurations",
			fn:      h.dispatchListAttachmentNatConfigurations,
		},
	}
}

func (h *Handler) dispatchUpdateAttachmentNatConfiguration(
	_ context.Context, _ *http.Request, params routeParams, body []byte,
) ([]byte, error) {
	var req updateAttachmentNatConfigurationReq
	if err := decodeJSONBody(body, &req); err != nil {
		return nil, err
	}

	update := NatConfigUpdate{
		GatewaySupport:     req.NatGatewaySupport,
		SystemRouteSupport: req.NatSystemRouteSupport,
		RulesSet:           req.NatGatewayRules != nil,
	}

	for _, r := range req.NatGatewayRules {
		update.Rules = append(update.Rules, NatRuleRequest(r))
	}

	cfg, err := h.Backend.UpdateAttachmentNatConfiguration(params["AttachmentId"], update)
	if err != nil {
		return nil, err
	}

	return marshalResponse(toAttachmentNatConfigurationWire(cfg))
}

func (h *Handler) dispatchListAttachmentNatConfigurations(
	_ context.Context, _ *http.Request, _ routeParams, body []byte,
) ([]byte, error) {
	var req listAttachmentNatConfigurationsReq
	if err := decodeJSONBody(body, &req); err != nil {
		return nil, err
	}

	limit, err := bodyLimit(req.MaxResults)
	if err != nil {
		return nil, err
	}

	p, err := h.Backend.ListAttachmentNatConfigurations(
		req.AttachmentID, req.CoreNetworkID, req.Filters, req.NextToken, limit)
	if err != nil {
		return nil, err
	}

	out := make([]attachmentNatConfigurationWire, len(p.Data))
	for i, c := range p.Data {
		out[i] = toAttachmentNatConfigurationWire(c)
	}

	return marshalResponse(listAttachmentNatConfigurationsResponse{AttachmentNatConfigurations: out, NextToken: p.Next})
}

// bodyLimit validates a MaxResults carried in a JSON body, where validateRequest cannot see it.
func bodyLimit(n int) (int, error) {
	if n == 0 {
		return defaultPageLimit, nil
	}

	if n < minMaxResults || n > maxMaxResults {
		return 0, validationError(fmt.Sprintf("MaxResults must be between %d and %d", minMaxResults, maxMaxResults))
	}

	return n, nil
}
