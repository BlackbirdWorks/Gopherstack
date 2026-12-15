package securityhub

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/labstack/echo/v5"
)

func classifyFindingsPath(method, path string) (string, string) {
	switch {
	case method == http.MethodPost && path == "/findings":
		return opGetFindings, ""
	case method == http.MethodPost && path == "/findings/import":
		return opBatchImportFindings, ""
	case method == http.MethodPatch && path == "/findings/batchupdate":
		return opBatchUpdateFindings, ""
	case method == http.MethodPatch && path == "/findings":
		return opUpdateFindings, ""
	case method == http.MethodPost && path == "/findingHistory/get":
		return opGetFindingHistory, ""
	}

	return opUnknown, ""
}

func (h *Handler) handleGetFindings(c *echo.Context, body map[string]any) error {
	filters, _ := body["Filters"].(map[string]any)
	sortCriteria, _ := body["SortCriteria"].([]any)
	nextToken, _ := body["NextToken"].(string)
	maxResults := intFromBody(body)

	var sortMaps []map[string]any

	for _, s := range sortCriteria {
		if m, ok := s.(map[string]any); ok {
			sortMaps = append(sortMaps, m)
		}
	}

	if !validPagingMax(maxResults, maxFindingsPage, nextToken) {
		return pagingErrorResponse(c)
	}

	findings, nextOut := h.Backend.GetFindings(filters, sortMaps, nextToken, maxResults)

	resp := map[string]any{"Findings": findings}
	if nextOut != "" {
		resp["NextToken"] = nextOut
	}

	return c.JSON(http.StatusOK, resp)
}

func (h *Handler) handleBatchImportFindings(c *echo.Context, body map[string]any) error {
	rawFindings, _ := body["Findings"].([]any)

	var findings []map[string]any

	for _, f := range rawFindings {
		if m, ok := f.(map[string]any); ok {
			findings = append(findings, m)
		}
	}

	const maxImportFindings = 100
	if len(findings) > maxImportFindings {
		return typedErrorResponse(
			c, http.StatusBadRequest, "InvalidInputException",
			fmt.Sprintf("Findings list must not exceed %d entries", maxImportFindings),
		)
	}

	successCount, failedCount, failedFindings := h.Backend.ImportFindings(findings)

	return c.JSON(http.StatusOK, map[string]any{
		"SuccessCount":   successCount,
		"FailedCount":    failedCount,
		"FailedFindings": failedFindings,
	})
}

func (h *Handler) handleBatchUpdateFindings(c *echo.Context, body map[string]any) error {
	rawIdents, _ := body["FindingIdentifiers"].([]any)

	var identifiers []map[string]any

	for _, i := range rawIdents {
		if m, ok := i.(map[string]any); ok {
			identifiers = append(identifiers, m)
		}
	}

	// Collect updates (all body fields except FindingIdentifiers)
	updates := make(map[string]any)

	for k, v := range body {
		if k != "FindingIdentifiers" {
			updates[k] = v
		}
	}

	if msg := validateBatchUpdateFindings(rawIdents, updates); msg != "" {
		return typedErrorResponse(c, http.StatusBadRequest, "InvalidInputException", msg)
	}

	processed, unprocessed := h.Backend.BatchUpdateFindings(identifiers, updates)

	return c.JSON(http.StatusOK, map[string]any{
		"ProcessedFindings":   processed,
		"UnprocessedFindings": unprocessed,
	})
}

func (h *Handler) handleUpdateFindings(c *echo.Context, body map[string]any) error {
	filters, _ := body["Filters"].(map[string]any)
	note, _ := body["Note"].(map[string]any)
	recordState, _ := body["RecordState"].(string)

	if err := h.Backend.UpdateFindings(filters, note, recordState); err != nil {
		if errors.Is(err, ErrHubNotEnabled) {
			return hubNotSubscribed(c)
		}

		return typedErrorResponse(c, http.StatusInternalServerError, "InternalException", err.Error())
	}

	return c.JSON(http.StatusOK, map[string]any{})
}

func (h *Handler) handleGetFindingHistory(c *echo.Context, body map[string]any) error {
	ident, _ := body[keyFindingIdentifier].(map[string]any)
	startTime, _ := body["StartTime"].(string)
	endTime, _ := body["EndTime"].(string)
	nextToken, _ := body["NextToken"].(string)
	maxResults := intFromBody(body)

	records, nextOut := h.Backend.GetFindingHistory(ident, startTime, endTime, nextToken, maxResults)

	resp := map[string]any{"Records": records}
	if nextOut != "" {
		resp["NextToken"] = nextOut
	}

	return c.JSON(http.StatusOK, resp)
}

func classifyFindingsV2Path(method, path string) (string, string) {
	switch {
	case method == http.MethodPost && path == "/findingsv2":
		return opGetFindingsV2, ""
	case method == http.MethodPatch && path == "/findingsv2/batchupdatev2":
		return opBatchUpdateFindingsV2, ""
	case method == http.MethodPost && path == "/findingsv2/statistics":
		return opGetFindingStatisticsV2, ""
	case method == http.MethodPost && path == "/findingsTrendsv2":
		return opGetFindingsTrendsV2, ""
	}

	return opUnknown, ""
}

func (h *Handler) handleGetFindingsV2(c *echo.Context, body map[string]any) error {
	var filters map[string]any

	if f, ok := body["Filters"].(map[string]any); ok {
		filters = f
	}

	var sortCriteria []map[string]any

	if raw, ok := body["SortCriteria"].([]any); ok {
		for _, item := range raw {
			if m, ok := item.(map[string]any); ok { //nolint:govet // existing issue.
				sortCriteria = append(sortCriteria, m)
			}
		}
	}

	nextToken, _ := body["NextToken"].(string)
	maxResults := 0

	if v, ok := body[keyMaxResults].(float64); ok {
		maxResults = int(v)
	}

	if !validPagingMax(maxResults, maxFindingsPage, nextToken) {
		return pagingErrorResponse(c)
	}

	findings, next := h.Backend.GetFindingsV2(filters, sortCriteria, nextToken, maxResults)

	if findings == nil {
		findings = []map[string]any{}
	}

	resp := map[string]any{"Findings": findings}

	if next != "" {
		resp["NextToken"] = next
	}

	return c.JSON(http.StatusOK, resp)
}

// handleBatchUpdateFindingsV2 parses the real BatchUpdateFindingsV2 wire
// shape: FindingIdentifiers ([]types.OcsfFindingIdentifier), MetadataUids
// ([]string), and the flat Comment/SeverityId/StatusId fields -- there is no
// "FindingFieldsUpdate" wrapper key on the real request
// (aws-sdk-go-v2/service/securityhub/api_op_BatchUpdateFindingsV2.go).
func (h *Handler) handleBatchUpdateFindingsV2(c *echo.Context, body map[string]any) error {
	var findingIdentifiers []map[string]any

	if raw, ok := body["FindingIdentifiers"].([]any); ok {
		for _, item := range raw {
			if m, ok := item.(map[string]any); ok { //nolint:govet // existing issue.
				findingIdentifiers = append(findingIdentifiers, m)
			}
		}
	}

	var metadataUids []string

	if raw, ok := body["MetadataUids"].([]any); ok {
		for _, item := range raw {
			if s, ok := item.(string); ok { //nolint:govet // existing issue.
				metadataUids = append(metadataUids, s)
			}
		}
	}

	updates := make(map[string]any)

	if v, ok := body["Comment"].(string); ok {
		updates["Comment"] = v
	}

	if v, ok := body["SeverityId"].(float64); ok {
		updates["SeverityId"] = v
	}

	if v, ok := body["StatusId"].(float64); ok {
		updates["StatusId"] = v
	}

	processed, unprocessed := h.Backend.BatchUpdateFindingsV2(findingIdentifiers, metadataUids, updates)

	if processed == nil {
		processed = []map[string]any{}
	}

	if unprocessed == nil {
		unprocessed = []map[string]any{}
	}

	return c.JSON(http.StatusOK, map[string]any{
		"ProcessedFindings":   processed,
		"UnprocessedFindings": unprocessed,
	})
}

const (
	maxStatisticResultsLimit = 400
	maxStatisticsGroupByRule = 5
)

// validateStatisticsRequest applies the GetFindingStatisticsV2/GetResourcesStatisticsV2 API reference
// constraints: MaxStatisticResults 1-400, SortOrder asc|desc, up to 5 GroupByRules.
func validateStatisticsRequest(body map[string]any) string {
	if v, ok := body["MaxStatisticResults"].(float64); ok && (v < 1 || v > maxStatisticResultsLimit) {
		return "MaxStatisticResults must be between 1 and 400"
	}

	if so, ok := body[keySortOrder].(string); ok && so != "" && so != sortAsc && so != sortDesc {
		return "SortOrder must be asc or desc"
	}

	if rules, ok := body[keyGroupByRules].([]any); ok && len(rules) > maxStatisticsGroupByRule {
		return "GroupByRules accepts up to 5 rules"
	}

	return ""
}

func (h *Handler) handleGetFindingStatisticsV2(c *echo.Context, body map[string]any) error {
	if msg := validateStatisticsRequest(body); msg != "" {
		return typedErrorResponse(c, http.StatusBadRequest, "ValidationException", msg)
	}

	rules := groupByRulesFromBody(body[keyGroupByRules])
	sortOrder, _ := body[keySortOrder].(string)

	stats := h.Backend.GetFindingStatisticsV2(rules, sortOrder)

	if stats == nil {
		stats = []map[string]any{}
	}

	return c.JSON(http.StatusOK, map[string]any{
		keyGroupByResults: stats,
	})
}

// maxTrendPoints is the page cap for the trend ops; the SDK documents none.
const maxTrendPoints = 100

func (h *Handler) handleGetFindingsTrendsV2(c *echo.Context, body map[string]any) error {
	startTime, _ := body["StartTime"].(string)
	endTime, _ := body["EndTime"].(string)
	filters, _ := body["Filters"].(map[string]any)

	nextToken, _ := body["NextToken"].(string)
	maxResults := intFromBody(body)

	if !validPaging(maxResults, nextToken) {
		return pagingErrorResponse(c)
	}

	trends, next := paginateSlice(
		h.Backend.GetFindingsTrendsV2(startTime, endTime, filters),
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

// findingsOpHandlers returns the Findings (V1 + V2) operation dispatch table
// for handleREST.
func (h *Handler) findingsOpHandlers(c *echo.Context, body map[string]any) map[string]func() error {
	return map[string]func() error{
		opGetFindings:            func() error { return h.handleGetFindings(c, body) },
		opBatchImportFindings:    func() error { return h.handleBatchImportFindings(c, body) },
		opBatchUpdateFindings:    func() error { return h.handleBatchUpdateFindings(c, body) },
		opUpdateFindings:         func() error { return h.handleUpdateFindings(c, body) },
		opGetFindingHistory:      func() error { return h.handleGetFindingHistory(c, body) },
		opGetFindingsV2:          func() error { return h.handleGetFindingsV2(c, body) },
		opBatchUpdateFindingsV2:  func() error { return h.handleBatchUpdateFindingsV2(c, body) },
		opGetFindingStatisticsV2: func() error { return h.handleGetFindingStatisticsV2(c, body) },
		opGetFindingsTrendsV2:    func() error { return h.handleGetFindingsTrendsV2(c, body) },
	}
}

const (
	maxBatchUpdateFindings = 100
	maxScore               = 100
)

// validateBatchUpdateFindings enforces BatchUpdateFindingsInput's documented limits: at
// most 100 findings, Confidence/Criticality/Severity.Normalized in 0-100, and a known
// Severity.Label. It returns the error message, or "" when the request is valid.
func validateBatchUpdateFindings(identifiers []any, updates map[string]any) string {
	if len(identifiers) > maxBatchUpdateFindings {
		return "FindingIdentifiers can hold at most 100 findings"
	}

	for _, key := range []string{"Confidence", "Criticality"} {
		if v, ok := updates[key].(float64); ok && (v < 0 || v > maxScore) {
			return key + " must be between 0 and 100"
		}
	}

	sev, _ := updates["Severity"].(map[string]any)
	if v, ok := sev["Normalized"].(float64); ok && (v < 0 || v > maxScore) {
		return "Severity.Normalized must be between 0 and 100"
	}

	if label, ok := sev["Label"].(string); ok && !validSeverityLabel(label) {
		return "Severity.Label must be INFORMATIONAL, LOW, MEDIUM, HIGH or CRITICAL"
	}

	return ""
}

func validSeverityLabel(label string) bool {
	switch label {
	case severityLabelInformational, severityLabelLow, severityLabelMedium, severityLabelHigh, severityLabelCritical:
		return true
	}

	return false
}
