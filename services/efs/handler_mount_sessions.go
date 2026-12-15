package efs

import (
	"encoding/json/v2"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

type createMountSessionBody struct {
	NetworkOrigin               string `json:"NetworkOrigin"`
	PreferredAvailabilityZoneID string `json:"PreferredAvailabilityZoneId"`
}

func (h *Handler) handleCreateMountSession(c *echo.Context, fileSystemID string, body []byte) error {
	var in createMountSessionBody
	if len(body) > 0 {
		if err := json.Unmarshal(body, &in, jsonx.V1()); err != nil {
			return c.JSON(http.StatusBadRequest, errResp("BadRequest", "invalid request body"))
		}
	}

	ms, err := h.Backend.CreateMountSession(
		h.contextWithRegion(c), fileSystemID, in.NetworkOrigin, in.PreferredAvailabilityZoneID,
	)
	if err != nil {
		return h.handleError(c, err)
	}

	resp := map[string]any{
		keyFileSystemID: ms.FileSystemID,
		"Endpoints":     mountSessionEndpointsWire(ms.Endpoints),
	}
	if ms.PreferredAvailabilityZoneID != "" {
		resp["PreferredAvailabilityZoneId"] = ms.PreferredAvailabilityZoneID
	}

	return c.JSON(http.StatusOK, resp)
}
