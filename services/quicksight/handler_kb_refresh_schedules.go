package quicksight

import (
	"net/http"
	"slices"

	"github.com/labstack/echo/v5"
)

const (
	opCreateKnowledgeBaseRefreshSchedule   = "CreateKnowledgeBaseRefreshSchedule"
	opDescribeKnowledgeBaseRefreshSchedule = "DescribeKnowledgeBaseRefreshSchedule"
	opListKnowledgeBaseRefreshSchedules    = "ListKnowledgeBaseRefreshSchedules"
	opUpdateKnowledgeBaseRefreshSchedule   = "UpdateKnowledgeBaseRefreshSchedule"
	opDeleteKnowledgeBaseRefreshSchedule   = "DeleteKnowledgeBaseRefreshSchedule"

	pathSegKBRefreshSchedules = "kb-refresh-schedules"

	keyScheduleID        = "ScheduleId"
	keySchedule          = "Schedule"
	keyScheduleSummaries = "ScheduleSummaries"
	keyScheduleFrequency = "ScheduleFrequency"
	keyInterval          = "Interval"
	keyRefreshOnDay      = "RefreshOnDay"
	keyDayOfWeek         = "DayOfWeek"
	keyDayOfMonth        = "DayOfMonth"
	keyStartTime         = "StartTime"
	keyState             = "State"
)

func kbRefreshScheduleOps() []string {
	return []string{
		opCreateKnowledgeBaseRefreshSchedule, opDescribeKnowledgeBaseRefreshSchedule,
		opListKnowledgeBaseRefreshSchedules, opUpdateKnowledgeBaseRefreshSchedule,
		opDeleteKnowledgeBaseRefreshSchedule,
	}
}

func isKBRefreshScheduleOp(op string) bool {
	return slices.Contains(kbRefreshScheduleOps(), op)
}

// classifyKnowledgeBaseRequest routes the refresh schedule sub-resource, then the knowledge base itself.
func classifyKnowledgeBaseRequest(method string, segs []string, n int) (string, string) {
	if n >= nSegsSubRes && seg(segs, segSubRes) == pathSegKBRefreshSchedules {
		return classifyKBRefreshSchedulePaths(method, segs, n)
	}

	return classifyKnowledgeBasePaths(method, segs, n)
}

// classifyKBRefreshSchedulePaths routes
// /accounts/{id}/knowledge-bases/{kbId}/kb-refresh-schedules[/{scheduleId}] (n counts the
// segments left after the v1 prefix is stripped).
func classifyKBRefreshSchedulePaths(method string, segs []string, n int) (string, string) {
	kbID := seg(segs, segResID)

	switch n {
	case nSegsSubRes:
		switch method {
		case http.MethodPost:
			return opCreateKnowledgeBaseRefreshSchedule, kbID
		case http.MethodGet:
			return opListKnowledgeBaseRefreshSchedules, kbID
		}
	case nSegsSubResID:
		id := seg(segs, segSubResID)
		switch method {
		case http.MethodGet:
			return opDescribeKnowledgeBaseRefreshSchedule, id
		case http.MethodPut:
			return opUpdateKnowledgeBaseRefreshSchedule, id
		case http.MethodDelete:
			return opDeleteKnowledgeBaseRefreshSchedule, id
		}
	}

	return opUnknown, ""
}

func (h *Handler) dispatchKBRefreshSchedule(c *echo.Context, op string) error {
	switch op {
	case opCreateKnowledgeBaseRefreshSchedule:
		return h.handleCreateKBRefreshSchedule(c)
	case opDescribeKnowledgeBaseRefreshSchedule:
		return h.handleDescribeKBRefreshSchedule(c)
	case opListKnowledgeBaseRefreshSchedules:
		return h.handleListKBRefreshSchedules(c)
	case opUpdateKnowledgeBaseRefreshSchedule:
		return h.handleUpdateKBRefreshSchedule(c)
	case opDeleteKnowledgeBaseRefreshSchedule:
		return h.handleDeleteKBRefreshSchedule(c)
	}

	return writeError(c, http.StatusNotImplemented, "UnsupportedOperationException", "operation not implemented: "+op)
}

func kbScheduleFromBody(body map[string]any, scheduleID string) KBRefreshSchedule {
	freq := mapField(body, keyScheduleFrequency)
	day := mapField(freq, keyRefreshOnDay)

	return KBRefreshSchedule{
		ScheduleID: scheduleID, Interval: strField(freq, keyInterval), DayOfWeek: strField(day, keyDayOfWeek),
		DayOfMonth: strField(day, keyDayOfMonth), State: strField(body, keyState),
		StartTime: epochField(body, keyStartTime),
	}
}

func kbScheduleToMap(s KBRefreshSchedule) map[string]any {
	freq := map[string]any{keyInterval: s.Interval}

	switch {
	case s.DayOfWeek != "":
		freq[keyRefreshOnDay] = map[string]any{keyDayOfWeek: s.DayOfWeek}
	case s.DayOfMonth != "":
		freq[keyRefreshOnDay] = map[string]any{keyDayOfMonth: s.DayOfMonth}
	}

	m := map[string]any{keyScheduleID: s.ScheduleID, keyScheduleFrequency: freq, keyState: s.State}
	if !s.StartTime.IsZero() {
		m[keyStartTime] = s.StartTime.Unix()
	}

	return m
}

func kbScheduleResponse(arn, scheduleID string) map[string]any {
	return map[string]any{
		keyScheduleID: scheduleID, keyKnowledgeBaseArn: arn, keyRequestID: reqIDPlaceholder, keyStatus: http.StatusOK,
	}
}

func (h *Handler) handleCreateKBRefreshSchedule(c *echo.Context) error {
	body, err := readBody(c)
	if err != nil {
		return writeError(c, http.StatusBadRequest, errInvalidParam, errInvalidBody)
	}

	s := kbScheduleFromBody(body, strField(body, keyScheduleID))

	arn, err := h.Backend.CreateKnowledgeBaseRefreshSchedule(seg(pathSegsFromCtx(c), segResID), s)
	if err != nil {
		return httpErr(c, err)
	}

	resp := kbScheduleResponse(arn, s.ScheduleID)
	resp[keyStatus] = http.StatusCreated

	return writeJSON(c, http.StatusCreated, resp)
}

func (h *Handler) handleDescribeKBRefreshSchedule(c *echo.Context) error {
	segs := pathSegsFromCtx(c)

	s, arn, err := h.Backend.DescribeKnowledgeBaseRefreshSchedule(seg(segs, segResID), seg(segs, segSubResID))
	if err != nil {
		return httpErr(c, err)
	}

	return writeJSON(c, http.StatusOK, map[string]any{
		keySchedule: kbScheduleToMap(
			s,
		),
		keyKnowledgeBaseArn: arn,
		keyRequestID:        reqIDPlaceholder,
		keyStatus:           http.StatusOK,
	})
}

func (h *Handler) handleListKBRefreshSchedules(c *echo.Context) error {
	items, next, arn, err := h.Backend.ListKnowledgeBaseRefreshSchedules(
		seg(pathSegsFromCtx(c), segResID), maxResultsParam(c), nextTokenParam(c))
	if err != nil {
		return httpErr(c, err)
	}

	summaries := make([]map[string]any, 0, len(items))
	for _, s := range items {
		summaries = append(summaries, kbScheduleToMap(s))
	}

	resp := map[string]any{
		keyScheduleSummaries: summaries,
		keyKnowledgeBaseArn:  arn,
		keyRequestID:         reqIDPlaceholder,
		keyStatus:            http.StatusOK,
	}
	if next != "" {
		resp[keyNextToken] = next
	}

	return writeJSON(c, http.StatusOK, resp)
}

func (h *Handler) handleUpdateKBRefreshSchedule(c *echo.Context) error {
	body, err := readBody(c)
	if err != nil {
		return writeError(c, http.StatusBadRequest, errInvalidParam, errInvalidBody)
	}

	segs := pathSegsFromCtx(c)
	id := seg(segs, segSubResID)

	arn, err := h.Backend.UpdateKnowledgeBaseRefreshSchedule(seg(segs, segResID), kbScheduleFromBody(body, id))
	if err != nil {
		return httpErr(c, err)
	}

	return writeJSON(c, http.StatusOK, kbScheduleResponse(arn, id))
}

func (h *Handler) handleDeleteKBRefreshSchedule(c *echo.Context) error {
	segs := pathSegsFromCtx(c)
	id := seg(segs, segSubResID)

	arn, err := h.Backend.DeleteKnowledgeBaseRefreshSchedule(seg(segs, segResID), id)
	if err != nil {
		return httpErr(c, err)
	}

	return writeJSON(c, http.StatusOK, kbScheduleResponse(arn, id))
}
