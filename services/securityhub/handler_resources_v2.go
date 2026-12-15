package securityhub

import (
	"net/http"

	"github.com/labstack/echo/v5"
)

func classifyResourcesV2Path(method, path string) (string, string) {
	switch {
	case method == http.MethodPost && path == "/resourcesv2":
		return opGetResourcesV2, ""
	case method == http.MethodPost && path == "/resourcesv2/statistics":
		return opGetResourcesStatisticsV2, ""
	case method == http.MethodPost && path == "/resourcesTrendsv2":
		return opGetResourcesTrendsV2, ""
	}

	return opUnknown, ""
}

func (h *Handler) handleGetResourcesV2(c *echo.Context, body map[string]any) error {
	var filters map[string]any

	if f, ok := body["Filters"].(map[string]any); ok {
		filters = f
	}

	nextToken, _ := body["NextToken"].(string)
	maxResults := 0

	if v, ok := body[keyMaxResults].(float64); ok {
		maxResults = int(v)
	}

	resources, next := h.Backend.GetResourcesV2(filters, nextToken, maxResults)

	if resources == nil {
		resources = []map[string]any{}
	}

	resp := map[string]any{"Resources": resources}

	if next != "" {
		resp["NextToken"] = next
	}

	return c.JSON(http.StatusOK, resp)
}

func (h *Handler) handleGetResourcesStatisticsV2(c *echo.Context, body map[string]any) error {
	if msg := validateStatisticsRequest(body); msg != "" {
		return typedErrorResponse(c, http.StatusBadRequest, "ValidationException", msg)
	}

	rules := groupByRulesFromBody(body[keyGroupByRules])
	sortOrder, _ := body[keySortOrder].(string)

	stats := h.Backend.GetResourcesStatisticsV2(rules, sortOrder)

	if stats == nil {
		stats = []map[string]any{}
	}

	return c.JSON(http.StatusOK, map[string]any{
		keyGroupByResults: stats,
	})
}

func (h *Handler) handleGetResourcesTrendsV2(c *echo.Context, body map[string]any) error {
	startTime, _ := body["StartTime"].(string)
	endTime, _ := body["EndTime"].(string)
	filters, _ := body["Filters"].(map[string]any)

	nextToken, _ := body["NextToken"].(string)
	maxResults := intFromBody(body)

	if !validPaging(maxResults, nextToken) {
		return pagingErrorResponse(c)
	}

	trends, next := paginateSlice(
		h.Backend.GetResourcesTrendsV2(startTime, endTime, filters),
		nextToken,
		maxResults,
		maxTrendPoints,
	)

	resp := map[string]any{
		"Granularity":   trendGranularity(startTime, endTime),
		"TrendsMetrics": trends,
	}
	if next != "" {
		resp["NextToken"] = next
	}

	return c.JSON(http.StatusOK, resp)
}

// resourcesV2OpHandlers returns the Resources V2 operation dispatch table
// for handleREST.
func (h *Handler) resourcesV2OpHandlers(c *echo.Context, body map[string]any) map[string]func() error {
	return map[string]func() error{
		opGetResourcesV2:           func() error { return h.handleGetResourcesV2(c, body) },
		opGetResourcesStatisticsV2: func() error { return h.handleGetResourcesStatisticsV2(c, body) },
		opGetResourcesTrendsV2:     func() error { return h.handleGetResourcesTrendsV2(c, body) },
	}
}
