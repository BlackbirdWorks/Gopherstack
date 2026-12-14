package sagemaker

import "context"

func clusterOperationOpsSupported() []string {
	return []string{"DescribeClusterOperation", "ListClusterOperations", "MoveClusterNodes"}
}

type describeClusterOperationRequest struct {
	ClusterName string `json:"ClusterName"`
	OperationID string `json:"OperationId"`
}

func (h *Handler) handleDescribeClusterOperation(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[describeClusterOperationRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings("ClusterName", req.ClusterName, "OperationId", req.OperationID); err != nil {
		return nil, err
	}

	op, err := h.Backend.DescribeClusterOperation(ctx, req.ClusterName, req.OperationID)
	if err != nil {
		return nil, err
	}

	out := map[string]any{
		keyClusterArn: op.ClusterArn, keyCreationTime: op.CreationTime, "OperationId": op.OperationID,
		keyStatus: op.Status, "Type": op.Type,
	}
	if len(op.ScalingDetails) > 0 {
		out["ScalingDetails"] = op.ScalingDetails
	}

	if len(op.DeepHealthCheckDetails) > 0 {
		out["DeepHealthCheckDetails"] = op.DeepHealthCheckDetails
	}

	return marshalWire(out)
}

type listClusterOperationsRequest struct {
	CreationTimeAfter  *float64 `json:"CreationTimeAfter"`
	CreationTimeBefore *float64 `json:"CreationTimeBefore"`
	ClusterName        string   `json:"ClusterName"`
	NextToken          string   `json:"NextToken"`
	SortBy             string   `json:"SortBy"`
	SortOrder          string   `json:"SortOrder"`
	Status             string   `json:"Status"`
	Type               string   `json:"Type"`
	MaxResults         int32    `json:"MaxResults"`
}

func (h *Handler) handleListClusterOperations(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[listClusterOperationsRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings("ClusterName", req.ClusterName); err != nil {
		return nil, err
	}

	list, next, err := h.Backend.ListClusterOperations(ctx, ListClusterOperationsParams{
		Cluster:            req.ClusterName,
		CreationTimeAfter:  epochPtr(req.CreationTimeAfter),
		CreationTimeBefore: epochPtr(req.CreationTimeBefore),
		SortOrder:          req.SortOrder,
		Status:             req.Status,
		Type:               req.Type,
		NextToken:          req.NextToken,
		MaxResults:         req.MaxResults,
	})
	if err != nil {
		return nil, err
	}

	items := make([]map[string]any, 0, len(list))

	for _, o := range list {
		items = append(items, map[string]any{
			keyClusterArn: o.ClusterArn, keyCreationTime: o.CreationTime, "OperationId": o.OperationID,
			keyStatus: o.Status, "Type": o.Type,
		})
	}

	return listResp("ClusterOperationSummaries", items, next)
}

type moveClusterNodesRequest struct {
	InstanceCount           *int32   `json:"InstanceCount"`
	SourceClusterArn        string   `json:"SourceClusterArn"`
	SourceInstanceGroupName string   `json:"SourceInstanceGroupName"`
	TargetClusterArn        string   `json:"TargetClusterArn"`
	TargetInstanceGroupName string   `json:"TargetInstanceGroupName"`
	ClientToken             string   `json:"ClientToken"`
	NodeIDs                 []string `json:"NodeIds"`
	NodeLogicalIDs          []string `json:"NodeLogicalIds"`
}

func (h *Handler) handleMoveClusterNodes(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[moveClusterNodesRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings(
		"SourceClusterArn", req.SourceClusterArn, "SourceInstanceGroupName", req.SourceInstanceGroupName,
		"TargetClusterArn", req.TargetClusterArn, "TargetInstanceGroupName", req.TargetInstanceGroupName,
	); err != nil {
		return nil, err
	}

	res, err := h.Backend.MoveClusterNodes(ctx, MoveClusterNodesOptions{
		SourceCluster:       req.SourceClusterArn,
		SourceInstanceGroup: req.SourceInstanceGroupName,
		TargetCluster:       req.TargetClusterArn,
		TargetInstanceGroup: req.TargetInstanceGroupName,
		NodeIDs:             req.NodeIDs,
		NodeLogicalIDs:      req.NodeLogicalIDs,
		InstanceCount:       req.InstanceCount,
		Idem:                newIdemKey(req.ClientToken, body),
	})
	if err != nil {
		return nil, err
	}

	return marshalMoveResult(res)
}
