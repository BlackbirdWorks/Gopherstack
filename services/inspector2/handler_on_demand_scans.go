package inspector2

import (
	"encoding/json/v2"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/blackbirdworks/gopherstack/pkgs/httputils"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

const (
	keyResourceType         = "resourceType"
	keyScanID               = "scanId"
	opStartOnDemandScan     = "StartOnDemandScan"
	opGetOnDemandScanStatus = "GetOnDemandScanStatus"
	opListOnDemandScans     = "ListOnDemandScans"

	pathOnDemandScanStart  = "/ondemand/scan"
	pathOnDemandScanStatus = "/ondemand/scan/status"
	pathOnDemandScanList   = "/ondemand/scans"
)

type onDemandScanRequest struct {
	ClientToken  string `json:"clientToken"`
	ResourceID   string `json:"resourceId"`
	ResourceType string `json:"resourceType"`
	ScanID       string `json:"scanId"`
	NextToken    string `json:"nextToken"`
	MaxResults   int32  `json:"maxResults"`
}

func readOnDemandScanRequest(c *echo.Context) (onDemandScanRequest, bool) {
	var req onDemandScanRequest

	body, err := httputils.ReadBody(c.Request())
	if err != nil {
		_ = c.JSON(http.StatusBadRequest, errorResponse(errValidation, "invalid body"))

		return req, false
	}

	if len(body) > 0 {
		if jsonErr := json.Unmarshal(body, &req, jsonx.V1()); jsonErr != nil {
			_ = c.JSON(http.StatusBadRequest, errorResponse(errValidation, "invalid JSON"))

			return req, false
		}
	}

	return req, true
}

func onDemandScanWire(s OnDemandScan) map[string]any {
	out := map[string]any{
		"resourceId": s.ResourceID, keyResourceType: s.ResourceType, keyScanID: s.ScanID,
		"scanStatus": s.Status, "startedAt": s.StartedAt.UTC().Format(time.RFC3339),
	}

	if !s.CompletedAt.IsZero() {
		out["completedAt"] = s.CompletedAt.UTC().Format(time.RFC3339)
	}

	if s.StatusReason != "" {
		out["scanStatusReason"] = s.StatusReason
	}

	return out
}

func (h *Handler) handleStartOnDemandScan(c *echo.Context) error {
	req, ok := readOnDemandScanRequest(c)
	if !ok {
		return nil
	}

	result, err := h.replay(opStartOnDemandScan, req.ClientToken, req.ResourceType+"/"+req.ResourceID,
		func() (map[string]any, error) {
			id, startErr := h.Backend.StartOnDemandScan(req.ResourceType, req.ResourceID)
			if startErr != nil {
				return nil, startErr
			}

			return map[string]any{keyScanID: id}, nil
		})
	if err != nil {
		return h.mapError(c, err)
	}

	return c.JSON(http.StatusAccepted, result)
}

func (h *Handler) handleGetOnDemandScanStatus(c *echo.Context) error {
	req, ok := readOnDemandScanRequest(c)
	if !ok {
		return nil
	}

	scan, err := h.Backend.GetOnDemandScanStatus(req.ResourceType, req.ResourceID, req.ScanID)
	if err != nil {
		return h.mapError(c, err)
	}

	return c.JSON(http.StatusOK, onDemandScanWire(scan))
}

func (h *Handler) handleListOnDemandScans(c *echo.Context) error {
	req, ok := readOnDemandScanRequest(c)
	if !ok {
		return nil
	}

	pg, err := h.Backend.ListOnDemandScans(req.ResourceType, req.ResourceID, req.NextToken, int(req.MaxResults))
	if err != nil {
		return h.mapError(c, err)
	}

	items := make([]map[string]any, 0, len(pg.Data))
	for _, s := range pg.Data {
		items = append(items, onDemandScanWire(s))
	}

	out := map[string]any{"items": items}
	if pg.Next != "" {
		out["nextToken"] = pg.Next
	}

	return c.JSON(http.StatusOK, out)
}
