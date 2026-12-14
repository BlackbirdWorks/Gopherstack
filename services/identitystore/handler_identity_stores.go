package identitystore

import (
	"context"
	"encoding/json/v2"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

func (h *Handler) handleDescribeIdentityStore(ctx context.Context, c *echo.Context, body []byte) error {
	var req struct {
		IdentityStoreID string `json:"IdentityStoreId"`
	}
	if err := json.Unmarshal(body, &req, jsonx.V1()); err != nil {
		return h.writeError(c, http.StatusBadRequest, "ValidationException", "invalid request body")
	}

	if err := h.requireIdentityStoreID(c, req.IdentityStoreID); err != nil {
		return err
	}

	info, err := h.Backend.DescribeIdentityStore(ctx, req.IdentityStoreID)
	if err != nil {
		return h.handleBackendError(c, err)
	}

	return c.JSON(http.StatusOK, info)
}

func (h *Handler) handleListIdentityStores(ctx context.Context, c *echo.Context, body []byte) error {
	var req struct {
		NextToken  string `json:"NextToken"`
		MaxResults int32  `json:"MaxResults"`
	}
	if err := json.Unmarshal(body, &req, jsonx.V1()); err != nil {
		return h.writeError(c, http.StatusBadRequest, "ValidationException", "invalid request body")
	}

	if err := validateMaxResults(req.MaxResults); err != nil {
		return h.writeError(c, http.StatusBadRequest, "ValidationException", err.Error())
	}

	all := h.Backend.ListIdentityStores(ctx)
	items := make([]map[string]string, 0, len(all))

	for _, s := range all {
		items = append(items, map[string]string{
			"IdentityStoreArn": s.IdentityStoreArn,
			"IdentityStoreId":  s.IdentityStoreID,
		})
	}

	page, nextToken := paginateSlice(items, req.MaxResults, req.NextToken)
	if page == nil {
		page = []map[string]string{}
	}

	return c.JSON(http.StatusOK, map[string]any{
		"IdentityStores": page,
		keyNextToken:     nextToken,
	})
}

func (h *Handler) handleUpdateIdentityStore(ctx context.Context, c *echo.Context, body []byte) error {
	var req struct {
		NetworkConfiguration *NetworkConfiguration `json:"NetworkConfiguration"`
		IdentityStoreID      string                `json:"IdentityStoreId"`
	}
	if err := json.Unmarshal(body, &req, jsonx.V1()); err != nil {
		return h.writeError(c, http.StatusBadRequest, "ValidationException", "invalid request body")
	}

	if err := h.requireIdentityStoreID(c, req.IdentityStoreID); err != nil {
		return err
	}

	if req.NetworkConfiguration != nil && req.NetworkConfiguration.VpceAccessRequired == nil {
		return h.writeError(c, http.StatusBadRequest, "ValidationException",
			"NetworkConfiguration.VpceAccessRequired is required")
	}

	info, err := h.Backend.UpdateIdentityStore(ctx, req.IdentityStoreID, req.NetworkConfiguration)
	if err != nil {
		return h.handleBackendError(c, err)
	}

	return c.JSON(http.StatusOK, map[string]string{
		"IdentityStoreArn": info.IdentityStoreArn,
		"IdentityStoreId":  info.IdentityStoreID,
	})
}
