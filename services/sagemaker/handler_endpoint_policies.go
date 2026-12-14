package sagemaker

import "context"

func endpointPolicyOpsSupported() []string {
	return []string{"PutEndpointPolicy", "GetEndpointPolicy", "DeleteEndpointPolicy"}
}

type endpointPolicyRequest struct {
	EndpointName   string `json:"EndpointName"`
	ResourcePolicy string `json:"ResourcePolicy"`
}

func (h *Handler) handlePutEndpointPolicy(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[endpointPolicyRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings("EndpointName", req.EndpointName, "ResourcePolicy", req.ResourcePolicy); err != nil {
		return nil, err
	}

	endpointARN, err := h.Backend.PutEndpointPolicy(ctx, req.EndpointName, req.ResourcePolicy)
	if err != nil {
		return nil, err
	}

	return marshalWire(map[string]string{keyEndpointArn: endpointARN})
}

func (h *Handler) handleGetEndpointPolicy(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[endpointPolicyRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings("EndpointName", req.EndpointName); err != nil {
		return nil, err
	}

	view, err := h.Backend.GetEndpointPolicy(ctx, req.EndpointName)
	if err != nil {
		return nil, err
	}

	return marshalWire(map[string]string{
		keyEndpointArn: view.EndpointARN, "EndpointName": req.EndpointName, "ResourcePolicy": view.Policy,
	})
}

func (h *Handler) handleDeleteEndpointPolicy(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[endpointPolicyRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings("EndpointName", req.EndpointName); err != nil {
		return nil, err
	}

	return nil, h.Backend.DeleteEndpointPolicy(ctx, req.EndpointName)
}
