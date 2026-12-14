package sagemaker

import (
	"context"
)

func globalInferenceGatewayOpsSupported() []string {
	return []string{
		"CreateGlobalInferenceGateway", "DescribeGlobalInferenceGateway", "UpdateGlobalInferenceGateway",
		"DeleteGlobalInferenceGateway", "ListGlobalInferenceGateways",
		"AddInferenceGateway", "RemoveInferenceGateway", "ListInferenceGateways",
	}
}

type gatewayFilter struct {
	Name  string `json:"Name"`
	Value string `json:"Value"`
}

func filterValue(filters []gatewayFilter, name string) string {
	for _, f := range filters {
		if f.Name == name {
			return f.Value
		}
	}

	return ""
}

func validateGatewayFilters(filters []gatewayFilter, allowed ...string) error {
	for _, f := range filters {
		if f.Value == "" {
			return validationErr("filter %q requires a Value", f.Name)
		}

		ok := false

		for _, a := range allowed {
			ok = ok || a == f.Name
		}

		if !ok {
			return validationErr("unsupported filter name %q", f.Name)
		}
	}

	return nil
}

type createGlobalInferenceGatewayRequest struct {
	Routing          *GlobalInferenceGatewayRouting `json:"Routing"`
	ClientToken      string                         `json:"ClientToken"`
	ExecutionRoleArn string                         `json:"ExecutionRoleArn"`
	Name             string                         `json:"Name"`
	Gateways         []GlobalInferenceGatewayMember `json:"Gateways"`
	Tags             []tagObject                    `json:"Tags"`
}

func (h *Handler) handleCreateGlobalInferenceGateway(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[createGlobalInferenceGatewayRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings("ExecutionRoleArn", req.ExecutionRoleArn, keyGenericName, req.Name); err != nil {
		return nil, err
	}

	g, err := h.Backend.CreateGlobalInferenceGateway(ctx, CreateGlobalInferenceGatewayOptions{
		Name:             req.Name,
		ExecutionRoleArn: req.ExecutionRoleArn,
		Gateways:         req.Gateways,
		Routing:          req.Routing,
		Tags:             fromTagObjects(req.Tags),
		Idem:             newIdemKey(req.ClientToken, body),
	})
	if err != nil {
		return nil, err
	}

	return marshalWire(map[string]any{
		keyGenericArn: g.Arn, "Id": g.ID, keyGenericName: g.Name, keyStatus: g.Status,
		"ExecutionRoleArn": g.ExecutionRoleArn, "Gateways": req.Gateways, keyRouting: g.Routing,
	})
}

type gatewayIdentifierRequest struct {
	Identifier string `json:"Identifier"`
}

func (h *Handler) handleDescribeGlobalInferenceGateway(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[gatewayIdentifierRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings("Identifier", req.Identifier); err != nil {
		return nil, err
	}

	g, err := h.Backend.DescribeGlobalInferenceGateway(ctx, req.Identifier)
	if err != nil {
		return nil, err
	}

	out := map[string]any{
		keyGenericArn: g.Arn, "Id": g.ID, keyGenericName: g.Name, keyStatus: g.Status,
		"ExecutionRoleArn": g.ExecutionRoleArn, keyCreationTime: g.CreationTime, "Routing": g.Routing,
	}
	if g.FailureReason != "" {
		out["FailureReason"] = g.FailureReason
	}

	return marshalWire(out)
}

type updateGlobalInferenceGatewayRequest struct {
	Routing    *GlobalInferenceGatewayRouting `json:"Routing"`
	Identifier string                         `json:"Identifier"`
}

func (h *Handler) handleUpdateGlobalInferenceGateway(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[updateGlobalInferenceGatewayRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings("Identifier", req.Identifier); err != nil {
		return nil, err
	}

	g, err := h.Backend.UpdateGlobalInferenceGateway(ctx, req.Identifier, req.Routing)
	if err != nil {
		return nil, err
	}

	return marshalWire(map[string]any{
		keyGenericArn: g.Arn, "Id": g.ID, keyGenericName: g.Name, keyStatus: g.Status, "Routing": g.Routing,
	})
}

func (h *Handler) handleDeleteGlobalInferenceGateway(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[gatewayIdentifierRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings("Identifier", req.Identifier); err != nil {
		return nil, err
	}

	ident, err := h.Backend.DeleteGlobalInferenceGateway(ctx, req.Identifier)
	if err != nil {
		return nil, err
	}

	out := map[string]string{}
	if ident.ARN != "" {
		out[keyGenericArn] = ident.ARN
	}

	if ident.ID != "" {
		out["Id"] = ident.ID
	}

	if ident.Name != "" {
		out[keyGenericName] = ident.Name
	}

	return marshalWire(out)
}

type listGlobalInferenceGatewaysRequest struct {
	NextToken  string          `json:"NextToken"`
	Filters    []gatewayFilter `json:"Filters"`
	MaxResults int32           `json:"MaxResults"`
}

func (h *Handler) handleListGlobalInferenceGateways(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[listGlobalInferenceGatewaysRequest](body)
	if err != nil {
		return nil, err
	}

	if err = validateGatewayFilters(req.Filters, keyStatus); err != nil {
		return nil, err
	}

	list, next := h.Backend.ListGlobalInferenceGateways(
		ctx, filterValue(req.Filters, keyStatus), req.NextToken, req.MaxResults,
	)
	items := make([]map[string]any, 0, len(list))

	for _, g := range list {
		items = append(items, map[string]any{
			keyGenericArn:   g.Arn,
			"Id":            g.ID,
			keyGenericName:  g.Name,
			keyStatus:       g.Status,
			keyCreationTime: g.CreationTime,
		})
	}

	return listResp("GlobalInferenceGatewaySummaries", items, next)
}

type gatewayMemberRequest struct {
	Identifier string `json:"Identifier"`
	ClusterArn string `json:"ClusterArn"`
	Name       string `json:"Name"`
	Namespace  string `json:"Namespace"`
}

func (r gatewayMemberRequest) member() GlobalInferenceGatewayMember {
	return GlobalInferenceGatewayMember{ClusterArn: r.ClusterArn, Name: r.Name, Namespace: r.Namespace}
}

func memberResultWire(res *GatewayMemberResult) ([]byte, error) {
	out := map[string]any{
		keyGenericArn: res.Gateway.Arn, "Id": res.Gateway.ID, keyGenericName: res.Gateway.Name, "Gateway": res.Member,
	}
	if res.Status != "" {
		out[keyStatus] = res.Status
	}

	return marshalWire(out)
}

func (h *Handler) handleAddInferenceGateway(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[gatewayMemberRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings("Identifier", req.Identifier, keyClusterArn, req.ClusterArn,
		keyGenericName, req.Name, "Namespace", req.Namespace); err != nil {
		return nil, err
	}

	res, err := h.Backend.AddInferenceGateway(ctx, req.Identifier, req.member())
	if err != nil {
		return nil, err
	}

	return memberResultWire(res)
}

func (h *Handler) handleRemoveInferenceGateway(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[gatewayMemberRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings("Identifier", req.Identifier, keyClusterArn, req.ClusterArn,
		keyGenericName, req.Name, "Namespace", req.Namespace); err != nil {
		return nil, err
	}

	res, err := h.Backend.RemoveInferenceGateway(ctx, req.Identifier, req.member())
	if err != nil {
		return nil, err
	}

	return memberResultWire(res)
}

type listInferenceGatewaysRequest struct {
	Identifier string          `json:"Identifier"`
	NextToken  string          `json:"NextToken"`
	Filters    []gatewayFilter `json:"Filters"`
	MaxResults int32           `json:"MaxResults"`
}

func (h *Handler) handleListInferenceGateways(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[listInferenceGatewaysRequest](body)
	if err != nil {
		return nil, err
	}

	if err = firstErr(
		requireStrings("Identifier", req.Identifier),
		validateGatewayFilters(req.Filters, keyStatus, keyClusterArn),
	); err != nil {
		return nil, err
	}

	list, next, err := h.Backend.ListInferenceGateways(
		ctx, req.Identifier, filterValue(req.Filters, keyStatus), filterValue(req.Filters, keyClusterArn),
		req.NextToken, req.MaxResults,
	)
	if err != nil {
		return nil, err
	}

	items := make([]map[string]any, 0, len(list))

	for _, m := range list {
		item := map[string]any{
			keyClusterArn: m.ClusterArn, keyGenericName: m.Name, "Namespace": m.Namespace, keyStatus: m.Status,
		}
		if m.FailureReason != "" {
			item["FailureReason"] = m.FailureReason
		}

		items = append(items, item)
	}

	return listResp("InferenceGatewaySummaries", items, next)
}
