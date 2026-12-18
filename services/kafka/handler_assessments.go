package kafka

import (
	"context"
	"net/http"

	"github.com/labstack/echo/v5"
)

type assessmentParametersWire struct {
	TargetInstanceType string `json:"targetInstanceType,omitempty"`
}

type createAssessmentInput struct {
	AssessmentParameters *assessmentParametersWire `json:"assessmentParameters"`
	Tags                 map[string]string         `json:"tags"`
	AssessmentType       string                    `json:"assessmentType"`
}

type createAssessmentOutput struct {
	AssessmentArn  string `json:"assessmentArn"`
	AssessmentType string `json:"assessmentType"`
	ClusterArn     string `json:"clusterArn"`
	CreationTime   string `json:"creationTime"`
	Status         string `json:"status"`
}

type deleteAssessmentOutput struct {
	AssessmentArn string `json:"assessmentArn"`
	Status        string `json:"status"`
}

type describeAssessmentOutput struct {
	AssessmentParameters *assessmentParametersWire `json:"assessmentParameters,omitempty"`
	Summary              *AssessmentSummary        `json:"summary,omitempty"`
	Tags                 map[string]string         `json:"tags,omitempty"`
	AssessmentArn        string                    `json:"assessmentArn"`
	AssessmentType       string                    `json:"assessmentType"`
	ClusterArn           string                    `json:"clusterArn"`
	CompletionTime       string                    `json:"completionTime,omitempty"`
	CreationTime         string                    `json:"creationTime"`
	Status               string                    `json:"status"`
	StatusMessage        string                    `json:"statusMessage,omitempty"`
}

type assessmentInfoOutput struct {
	Tags           map[string]string `json:"tags,omitempty"`
	AssessmentArn  string            `json:"assessmentArn"`
	AssessmentType string            `json:"assessmentType"`
	ClusterArn     string            `json:"clusterArn"`
	CreationTime   string            `json:"creationTime"`
	Status         string            `json:"status"`
}

type listAssessmentsOutput struct {
	NextToken   string                 `json:"nextToken,omitempty"`
	Assessments []assessmentInfoOutput `json:"assessments"`
}

type listAssessmentFindingsOutput struct {
	NextToken string              `json:"nextToken,omitempty"`
	Findings  []AssessmentFinding `json:"findings"`
}

func (h *Handler) handleCreateAssessment(
	ctx context.Context,
	c *echo.Context,
	clusterArn string,
	body []byte,
) error {
	var in createAssessmentInput
	if err := decodeJSONBody(body, &in); err != nil {
		return h.writeError(c, http.StatusBadRequest, "BadRequestException", "invalid request body: "+err.Error())
	}

	var target string
	if in.AssessmentParameters != nil {
		target = in.AssessmentParameters.TargetInstanceType
	}

	a, err := h.Backend.CreateAssessment(ctx, clusterArn, in.AssessmentType, target, in.Tags)
	if err != nil {
		return h.writeBackendError(c, err)
	}

	return c.JSON(http.StatusOK, createAssessmentOutput{
		AssessmentArn:  a.AssessmentArn,
		AssessmentType: a.AssessmentType,
		ClusterArn:     a.ClusterArn,
		CreationTime:   a.CreationTime,
		Status:         a.Status,
	})
}

func (h *Handler) handleDeleteAssessment(ctx context.Context, c *echo.Context, resource string) error {
	clusterArn, assessmentArn, ok := splitChannelResource(resource)
	if !ok {
		return h.writeError(c, http.StatusBadRequest, "BadRequestException", "invalid resource: missing assessment ARN")
	}

	a, err := h.Backend.DeleteAssessment(ctx, clusterArn, assessmentArn)
	if err != nil {
		return h.writeBackendError(c, err)
	}

	return c.JSON(http.StatusOK, deleteAssessmentOutput{AssessmentArn: a.AssessmentArn, Status: a.Status})
}

func (h *Handler) handleDescribeAssessment(ctx context.Context, c *echo.Context, resource string) error {
	clusterArn, assessmentArn, ok := splitChannelResource(resource)
	if !ok {
		return h.writeError(c, http.StatusBadRequest, "BadRequestException", "invalid resource: missing assessment ARN")
	}

	a, err := h.Backend.DescribeAssessment(ctx, clusterArn, assessmentArn)
	if err != nil {
		return h.writeBackendError(c, err)
	}

	out := describeAssessmentOutput{
		AssessmentArn:        a.AssessmentArn,
		AssessmentType:       a.AssessmentType,
		ClusterArn:           a.ClusterArn,
		CompletionTime:       a.CompletionTime,
		CreationTime:         a.CreationTime,
		Status:               a.Status,
		Tags:                 a.Tags,
		AssessmentParameters: &assessmentParametersWire{TargetInstanceType: a.TargetInstanceType},
	}
	if a.Status == AssessmentStatusComplete {
		out.Summary = a.Summary
	}

	return c.JSON(http.StatusOK, out)
}

func (h *Handler) handleListAssessments(ctx context.Context, c *echo.Context, clusterArn string) error {
	all, err := h.Backend.ListAssessments(ctx, clusterArn, c.Request().URL.Query().Get("assessmentType"))
	if err != nil {
		return h.writeBackendError(c, err)
	}

	page, next := kafkaPage(c, all)
	out := make([]assessmentInfoOutput, len(page))

	for i, a := range page {
		out[i] = assessmentInfoOutput{
			AssessmentArn:  a.AssessmentArn,
			AssessmentType: a.AssessmentType,
			ClusterArn:     a.ClusterArn,
			CreationTime:   a.CreationTime,
			Status:         a.Status,
			Tags:           a.Tags,
		}
	}

	return c.JSON(http.StatusOK, listAssessmentsOutput{Assessments: out, NextToken: next})
}

func (h *Handler) handleListAssessmentFindings(ctx context.Context, c *echo.Context, resource string) error {
	clusterArn, assessmentArn, ok := splitChannelResource(resource)
	if !ok {
		return h.writeError(c, http.StatusBadRequest, "BadRequestException", "invalid resource: missing assessment ARN")
	}

	q := c.Request().URL.Query()

	all, err := h.Backend.ListAssessmentFindings(ctx, clusterArn, assessmentArn, q.Get("category"), q.Get("severity"))
	if err != nil {
		return h.writeBackendError(c, err)
	}

	page, next := kafkaPage(c, all)
	if page == nil {
		page = []AssessmentFinding{}
	}

	return c.JSON(http.StatusOK, listAssessmentFindingsOutput{Findings: page, NextToken: next})
}
