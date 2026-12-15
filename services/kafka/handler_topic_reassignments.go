package kafka

import (
	"context"
	"net/http"

	"github.com/labstack/echo/v5"
)

type startTopicReassignmentInput struct {
	ClientToken        string   `json:"clientToken"`
	TargetInstanceType string   `json:"targetInstanceType"`
	TopicsToInclude    []string `json:"topicsToInclude"`
	TopicsToExclude    []string `json:"topicsToExclude"`
}

type startTopicReassignmentOutput struct {
	ClusterArn                    string `json:"clusterArn"`
	Status                        string `json:"status"`
	TopicReassignmentOperationArn string `json:"topicReassignmentOperationArn"`
}

type stopTopicReassignmentOutput struct {
	Status                        string `json:"status"`
	TopicReassignmentOperationArn string `json:"topicReassignmentOperationArn"`
}

type describeTopicReassignmentOutput struct {
	ClusterArn                    string   `json:"clusterArn"`
	CreationTime                  string   `json:"creationTime"`
	LastUpdateTime                string   `json:"lastUpdateTime"`
	Status                        string   `json:"status"`
	TargetInstanceType            string   `json:"targetInstanceType"`
	TopicReassignmentOperationArn string   `json:"topicReassignmentOperationArn"`
	TopicsToExclude               []string `json:"topicsToExclude,omitempty"`
	TopicsToInclude               []string `json:"topicsToInclude"`
	CompletedTopics               int32    `json:"completedTopics"`
	MigratedPartitions            int32    `json:"migratedPartitions"`
	TotalPartitions               int32    `json:"totalPartitions"`
	TotalTopics                   int32    `json:"totalTopics"`
}

type topicReassignmentInfoOutput struct {
	CreationTime                  string `json:"creationTime"`
	Status                        string `json:"status"`
	TargetInstanceType            string `json:"targetInstanceType"`
	TopicReassignmentOperationArn string `json:"topicReassignmentOperationArn"`
	CompletedTopics               int32  `json:"completedTopics"`
	TotalTopics                   int32  `json:"totalTopics"`
}

type listTopicReassignmentsOutput struct {
	NextToken     string                        `json:"nextToken,omitempty"`
	Reassignments []topicReassignmentInfoOutput `json:"reassignments"`
}

func (h *Handler) handleStartTopicReassignment(
	ctx context.Context,
	c *echo.Context,
	clusterArn string,
	body []byte,
) error {
	var in startTopicReassignmentInput
	if err := decodeJSONBody(body, &in); err != nil {
		return h.writeError(c, http.StatusBadRequest, "BadRequestException", "invalid request body: "+err.Error())
	}

	v, err := h.Backend.StartTopicReassignment(
		ctx, clusterArn, in.TargetInstanceType, in.ClientToken, in.TopicsToInclude, in.TopicsToExclude,
	)
	if err != nil {
		return h.writeBackendError(c, err)
	}

	return c.JSON(http.StatusOK, startTopicReassignmentOutput{
		ClusterArn:                    v.ClusterArn,
		Status:                        v.Status,
		TopicReassignmentOperationArn: v.OperationArn,
	})
}

func (h *Handler) handleStopTopicReassignment(ctx context.Context, c *echo.Context, resource string) error {
	clusterArn, operationArn, ok := splitChannelResource(resource)
	if !ok {
		return h.writeError(c, http.StatusBadRequest, "BadRequestException", "invalid resource: missing operation ARN")
	}

	v, err := h.Backend.StopTopicReassignment(ctx, clusterArn, operationArn)
	if err != nil {
		return h.writeBackendError(c, err)
	}

	return c.JSON(http.StatusOK, stopTopicReassignmentOutput{
		Status:                        v.Status,
		TopicReassignmentOperationArn: v.OperationArn,
	})
}

func (h *Handler) handleDescribeTopicReassignment(ctx context.Context, c *echo.Context, resource string) error {
	clusterArn, operationArn, ok := splitChannelResource(resource)
	if !ok {
		return h.writeError(c, http.StatusBadRequest, "BadRequestException", "invalid resource: missing operation ARN")
	}

	v, err := h.Backend.DescribeTopicReassignment(ctx, clusterArn, operationArn)
	if err != nil {
		return h.writeBackendError(c, err)
	}

	return c.JSON(http.StatusOK, describeTopicReassignmentOutput{
		ClusterArn:                    v.ClusterArn,
		CompletedTopics:               v.CompletedTopics,
		CreationTime:                  v.CreationTime,
		LastUpdateTime:                v.LastUpdateTime,
		MigratedPartitions:            v.MigratedPartitions,
		Status:                        v.Status,
		TargetInstanceType:            v.TargetInstanceType,
		TopicReassignmentOperationArn: v.OperationArn,
		TopicsToExclude:               v.TopicsToExclude,
		TopicsToInclude:               v.TopicsToInclude,
		TotalPartitions:               v.TotalPartitions,
		TotalTopics:                   v.TotalTopics,
	})
}

func (h *Handler) handleListTopicReassignments(ctx context.Context, c *echo.Context, clusterArn string) error {
	all, err := h.Backend.ListTopicReassignments(ctx, clusterArn, c.Request().URL.Query().Get("statusFilter"))
	if err != nil {
		return h.writeBackendError(c, err)
	}

	page, next := kafkaPage(c, all)
	out := make([]topicReassignmentInfoOutput, len(page))

	for i, v := range page {
		out[i] = topicReassignmentInfoOutput{
			CompletedTopics:               v.CompletedTopics,
			CreationTime:                  v.CreationTime,
			Status:                        v.Status,
			TargetInstanceType:            v.TargetInstanceType,
			TopicReassignmentOperationArn: v.OperationArn,
			TotalTopics:                   v.TotalTopics,
		}
	}

	return c.JSON(http.StatusOK, listTopicReassignmentsOutput{Reassignments: out, NextToken: next})
}
