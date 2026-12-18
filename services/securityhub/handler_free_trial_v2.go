package securityhub

import (
	"net/http"
	"slices"

	"github.com/labstack/echo/v5"
)

const (
	pathFreeTrialStatusV2List = "/freetrial/statusv2/list"
	maxFreeTrialAccountIDs    = 50
)

func classifyFreeTrialPath(method, path string) (string, string) {
	if method == http.MethodPost && path == pathFreeTrialStatusV2List {
		return opListFreeTrialStatusesV2, ""
	}

	return opUnknown, ""
}

func (h *Handler) freeTrialOpHandlers(c *echo.Context, body map[string]any) map[string]func() error {
	return map[string]func() error{
		opListFreeTrialStatusesV2: func() error { return h.handleListFreeTrialStatusesV2(c, body) },
	}
}

func (h *Handler) handleListFreeTrialStatusesV2(c *echo.Context, body map[string]any) error {
	nextToken, _ := body["NextToken"].(string)
	maxResults := intFromBody(body)
	accountIDs := stringListFromBody(body, "AccountIds")
	statuses := stringListFromBody(body, "Statuses")

	if !validPagingMax(maxResults, maxFreeTrialPage, nextToken) ||
		len(accountIDs) > maxFreeTrialAccountIDs ||
		slices.ContainsFunc(statuses, func(s string) bool { return s != freeTrialActive && s != freeTrialInactive }) {
		return pagingErrorResponse(c)
	}

	items, next := h.Backend.ListFreeTrialStatusesV2(accountIDs, statuses, nextToken, maxResults)
	out := make([]map[string]any, 0, len(items))

	for _, it := range items {
		trials := make([]map[string]any, 0, len(it.FreeTrialList))

		for _, t := range it.FreeTrialList {
			trials = append(trials, map[string]any{
				"FeatureType": t.FeatureType,
				keyStatus:     t.Status,
				"StartedAt":   t.StartedAt,
				"ExpiresAt":   t.ExpiresAt,
			})
		}

		out = append(out, map[string]any{
			keyAccountID:        it.AccountID,
			"EvaluatedAt":       it.EvaluatedAt,
			"FreeTrialStatuses": trials,
		})
	}

	resp := map[string]any{"AccountFreeTrialStatuses": out}
	if next != "" {
		resp["NextToken"] = next
	}

	return c.JSON(http.StatusOK, resp)
}
