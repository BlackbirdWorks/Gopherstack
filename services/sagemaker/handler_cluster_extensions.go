package sagemaker

import "context"

func clusterExtensionOpsSupported() []string {
	return []string{
		"CreateClusterExtension", "DescribeClusterExtension", "UpdateClusterExtension",
		"DeleteClusterExtension", "ListClusterExtensions",
	}
}

type createClusterExtensionRequest struct {
	ClusterArn          string      `json:"ClusterArn"`
	ExtensionName       string      `json:"ExtensionName"`
	ExtensionVersion    string      `json:"ExtensionVersion"`
	ConfigurationValues string      `json:"ConfigurationValues"`
	ClientToken         string      `json:"ClientToken"`
	Tags                []tagObject `json:"Tags"`
}

func (h *Handler) handleCreateClusterExtension(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[createClusterExtensionRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings(keyClusterArn, req.ClusterArn, "ExtensionName", req.ExtensionName); err != nil {
		return nil, err
	}

	extARN, err := h.Backend.CreateClusterExtension(ctx, CreateClusterExtensionOptions{
		ClusterArn:          req.ClusterArn,
		ExtensionName:       req.ExtensionName,
		ExtensionVersion:    req.ExtensionVersion,
		ConfigurationValues: req.ConfigurationValues,
		Tags:                fromTagObjects(req.Tags),
		Idem:                newIdemKey(req.ClientToken, body),
	})
	if err != nil {
		return nil, err
	}

	return marshalWire(map[string]string{keyExtensionArn: extARN})
}

type clusterExtensionRefRequest struct {
	ClusterArn   string `json:"ClusterArn"`
	ExtensionArn string `json:"ExtensionArn"`
}

func (h *Handler) handleDescribeClusterExtension(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[clusterExtensionRefRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings(keyClusterArn, req.ClusterArn, keyExtensionArn, req.ExtensionArn); err != nil {
		return nil, err
	}

	v, err := h.Backend.DescribeClusterExtension(ctx, req.ClusterArn, req.ExtensionArn)
	if err != nil {
		return nil, err
	}

	details := map[string]any{
		keyClusterArn: v.ClusterArn, keyExtensionArn: v.Arn, "ExtensionName": v.Name,
		"ExtensionVersion": v.Version, keyStatus: v.Status,
		keyCreationTime: v.CreationTime, keyLastModifiedTime: v.LastModifiedTime,
	}
	if v.ConfigurationValues != "" {
		details["ConfigurationValues"] = v.ConfigurationValues
	}

	return marshalWire(map[string]any{
		"ExtensionDetails": details,
		"Health":           map[string]any{"Issues": []any{}},
		"NodeSummary":      map[string]int32{"ActiveCount": v.ActiveCount, "TotalCount": v.TotalCount},
	})
}

type updateClusterExtensionRequest struct {
	ClusterArn          string `json:"ClusterArn"`
	ExtensionArn        string `json:"ExtensionArn"`
	ExtensionVersion    string `json:"ExtensionVersion"`
	ConfigurationValues string `json:"ConfigurationValues"`
	ClientToken         string `json:"ClientToken"`
}

func (h *Handler) handleUpdateClusterExtension(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[updateClusterExtensionRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings(keyClusterArn, req.ClusterArn, keyExtensionArn, req.ExtensionArn); err != nil {
		return nil, err
	}

	extARN, err := h.Backend.UpdateClusterExtension(
		ctx, req.ClusterArn, req.ExtensionArn, req.ExtensionVersion, req.ConfigurationValues,
		newIdemKey(req.ClientToken, body),
	)
	if err != nil {
		return nil, err
	}

	return marshalWire(map[string]string{keyExtensionArn: extARN})
}

func (h *Handler) handleDeleteClusterExtension(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[clusterExtensionRefRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings(keyClusterArn, req.ClusterArn, keyExtensionArn, req.ExtensionArn); err != nil {
		return nil, err
	}

	extARN, err := h.Backend.DeleteClusterExtension(ctx, req.ClusterArn, req.ExtensionArn)
	if err != nil {
		return nil, err
	}

	return marshalWire(map[string]string{keyExtensionArn: extARN})
}

type listClusterExtensionsRequest struct {
	CreationTimeAfter  *float64 `json:"CreationTimeAfter"`
	CreationTimeBefore *float64 `json:"CreationTimeBefore"`
	ClusterArn         string   `json:"ClusterArn"`
	NextToken          string   `json:"NextToken"`
	MaxResults         int32    `json:"MaxResults"`
}

func (h *Handler) handleListClusterExtensions(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[listClusterExtensionsRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings(keyClusterArn, req.ClusterArn); err != nil {
		return nil, err
	}

	list, next, err := h.Backend.ListClusterExtensions(
		ctx,
		req.ClusterArn,
		epochPtr(req.CreationTimeAfter),
		epochPtr(req.CreationTimeBefore),
		req.NextToken,
		req.MaxResults,
	)
	if err != nil {
		return nil, err
	}

	items := make([]map[string]any, 0, len(list))

	for _, e := range list {
		items = append(items, map[string]any{
			keyExtensionArn: e.Arn, "ExtensionName": e.Name, "ExtensionVersion": e.Version,
			keyStatus: e.Status, keyCreationTime: e.CreationTime,
		})
	}

	return listResp("Extensions", items, next)
}
