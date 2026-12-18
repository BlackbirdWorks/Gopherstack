package securityhub

import (
	"net/http"

	"github.com/labstack/echo/v5"
)

const (
	pathSoftwareV2          = "/softwarev2"
	pathSoftwareResourcesV2 = "/softwarev2/resources"
	pathSoftwareStatsV2     = "/softwarev2/statistics"
)

func classifySoftwareV2Path(method, path string) (string, string) {
	if method != http.MethodPost {
		return opUnknown, ""
	}

	switch path {
	case pathSoftwareV2:
		return opGetSoftwareV2, ""
	case pathSoftwareResourcesV2:
		return opGetSoftwareResourcesV2, ""
	case pathSoftwareStatsV2:
		return opGetSoftwareStatisticsV2, ""
	}

	return opUnknown, ""
}

func (h *Handler) softwareV2OpHandlers(c *echo.Context, body map[string]any) map[string]func() error {
	return map[string]func() error{
		opGetSoftwareV2:           func() error { return h.handleGetSoftwareV2(c, body) },
		opGetSoftwareResourcesV2:  func() error { return h.handleGetSoftwareResourcesV2(c, body) },
		opGetSoftwareStatisticsV2: func() error { return h.handleGetSoftwareStatisticsV2(c, body) },
	}
}

func sortCriteriaFromBody(body map[string]any) ([]SortCriterion, bool) {
	raw, _ := body["SortCriteria"].([]any)
	out := make([]SortCriterion, 0, len(raw))

	for _, r := range raw {
		m, _ := r.(map[string]any)
		field, _ := m["Field"].(string)
		order, _ := m["SortOrder"].(string)

		if field == "" || (order != "" && order != sortAsc && order != sortDesc) {
			return nil, false
		}

		out = append(out, SortCriterion{Field: field, Desc: order == sortDesc})
	}

	return out, true
}

func (h *Handler) handleGetSoftwareV2(c *echo.Context, body map[string]any) error {
	nextToken, _ := body["NextToken"].(string)
	maxResults := intFromBody(body)
	sorts, sortOK := sortCriteriaFromBody(body)
	filters, _ := body["Filters"].(map[string]any)

	if !sortOK || !validPagingMax(maxResults, maxFindingsPage, nextToken) {
		return pagingErrorResponse(c)
	}

	items, next := h.Backend.GetSoftwareV2(filters, sorts, nextToken, maxResults)
	resp := map[string]any{"Software": items}

	if next != "" {
		resp["NextToken"] = next
	}

	return c.JSON(http.StatusOK, resp)
}

func (h *Handler) handleGetSoftwareResourcesV2(c *echo.Context, body map[string]any) error {
	nextToken, _ := body["NextToken"].(string)
	maxResults := intFromBody(body)
	sorts, sortOK := sortCriteriaFromBody(body)
	filters, _ := body["Filters"].(map[string]any)
	name, _ := body[keyPackageName].(string)
	version, _ := body[keyPackageVersion].(string)
	pkgType, _ := body[keyPackageType].(string)

	if name == "" || pkgType == "" {
		return typedErrorResponse(
			c,
			http.StatusBadRequest,
			"ValidationException",
			"PackageName and PackageType are required",
		)
	}

	if !sortOK || !validPagingMax(maxResults, maxFindingsPage, nextToken) {
		return pagingErrorResponse(c)
	}

	items, next := h.Backend.GetSoftwareResourcesV2(name, version, pkgType, filters, sorts, nextToken, maxResults)
	resp := map[string]any{"SoftwareResources": items}

	if next != "" {
		resp["NextToken"] = next
	}

	return c.JSON(http.StatusOK, resp)
}

func (h *Handler) handleGetSoftwareStatisticsV2(c *echo.Context, body map[string]any) error {
	if msg := validateStatisticsRequest(body); msg != "" {
		return typedErrorResponse(c, http.StatusBadRequest, "ValidationException", msg)
	}

	rules := groupByRulesFromBody(body[keyGroupByRules])
	sortOrder, _ := body[keySortOrder].(string)
	maxStat, _ := body["MaxStatisticResults"].(float64)

	return c.JSON(http.StatusOK, map[string]any{
		keyGroupByResults: h.Backend.GetSoftwareStatisticsV2(rules, sortOrder, int(maxStat)),
	})
}
