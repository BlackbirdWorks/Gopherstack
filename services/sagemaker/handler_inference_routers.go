package sagemaker

import "context"

func inferenceRouterOpsSupported() []string {
	return []string{
		"CreateInferenceRouter", "DescribeInferenceRouter", "UpdateInferenceRouter",
		"DeleteInferenceRouter", "ListInferenceRouters",
	}
}

type createInferenceRouterRequest struct {
	ClientToken         string          `json:"ClientToken"`
	InferenceRouterName string          `json:"InferenceRouterName"`
	RoutingTargets      []RoutingTarget `json:"RoutingTargets"`
	Tags                []tagObject     `json:"Tags"`
}

func (h *Handler) handleCreateInferenceRouter(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[createInferenceRouterRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings("InferenceRouterName", req.InferenceRouterName); err != nil {
		return nil, err
	}

	routerARN, err := h.Backend.CreateInferenceRouter(ctx, CreateInferenceRouterOptions{
		Name:           req.InferenceRouterName,
		RoutingTargets: req.RoutingTargets,
		Tags:           fromTagObjects(req.Tags),
		Idem:           newIdemKey(req.ClientToken, body),
	})
	if err != nil {
		return nil, err
	}

	return marshalWire(map[string]string{keyInferenceRouterArn: routerARN})
}

type inferenceRouterNameRequest struct {
	InferenceRouterName string `json:"InferenceRouterName"`
}

func (h *Handler) handleDescribeInferenceRouter(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[inferenceRouterNameRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings("InferenceRouterName", req.InferenceRouterName); err != nil {
		return nil, err
	}

	r, err := h.Backend.DescribeInferenceRouter(ctx, req.InferenceRouterName)
	if err != nil {
		return nil, err
	}

	out := map[string]any{
		keyInferenceRouterArn: r.Arn, "InferenceRouterName": r.Name, keyStatus: r.Status,
		keyCreationTime: r.CreationTime, keyLastModifiedTime: r.LastModifiedTime,
		"RoutingTargets": r.RoutingTargets,
	}
	if r.StatusReason != "" {
		out["StatusReason"] = r.StatusReason
	}

	return marshalWire(out)
}

type updateInferenceRouterRequest struct {
	InferenceRouterName string          `json:"InferenceRouterName"`
	RoutingTargets      []RoutingTarget `json:"RoutingTargets"`
}

func (h *Handler) handleUpdateInferenceRouter(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[updateInferenceRouterRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings("InferenceRouterName", req.InferenceRouterName); err != nil {
		return nil, err
	}

	routerARN, err := h.Backend.UpdateInferenceRouter(ctx, req.InferenceRouterName, req.RoutingTargets)
	if err != nil {
		return nil, err
	}

	return marshalWire(map[string]string{keyInferenceRouterArn: routerARN})
}

func (h *Handler) handleDeleteInferenceRouter(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[inferenceRouterNameRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings("InferenceRouterName", req.InferenceRouterName); err != nil {
		return nil, err
	}

	return nil, h.Backend.DeleteInferenceRouter(ctx, req.InferenceRouterName)
}

func (h *Handler) handleListInferenceRouters(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[pagedRequest](body)
	if err != nil {
		return nil, err
	}

	list, next := h.Backend.ListInferenceRouters(ctx, req.NextToken, req.MaxResults)
	items := make([]map[string]any, 0, len(list))

	for _, r := range list {
		items = append(items, map[string]any{
			keyInferenceRouterArn: r.Arn, "InferenceRouterName": r.Name,
			keyCreationTime: r.CreationTime, keyLastModifiedTime: r.LastModifiedTime,
		})
	}

	return listResp("InferenceRouters", items, next)
}
