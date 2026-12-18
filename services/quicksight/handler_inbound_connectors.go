package quicksight

import (
	"net/http"
	"slices"

	"github.com/labstack/echo/v5"
)

const (
	opCreateInboundConnector                       = "CreateInboundConnector"
	opDescribeInboundConnector                     = "DescribeInboundConnector"
	opListInboundConnectors                        = "ListInboundConnectors"
	opUpdateInboundConnector                       = "UpdateInboundConnector"
	opDeleteInboundConnector                       = "DeleteInboundConnector"
	opListInboundConnectorApplicationAssociations  = "ListInboundConnectorApplicationAssociations"
	opUpdateInboundConnectorApplicationAssociation = "UpdateInboundConnectorApplicationAssociations"

	pathSegInboundConnectors = "inbound-connectors"
	pathSegAssociations      = "associations"

	keyInboundConnectorID     = "InboundConnectorId"
	keyInboundConnector       = "InboundConnector"
	keyInboundConnectorCfg    = "InboundConnectorConfiguration"
	keyInboundConnectorType   = "InboundConnectorType"
	keyInboundConnectorStatus = "InboundConnectorStatus"
	keyInboundSummaries       = "InboundConnectorSummaries"
	keyApplicationAssocs      = "ApplicationAssociations"
	keyAccessControlAppArn    = "AccessControlApplicationArn"
	keyAssociateApps          = "AssociateAccessControlApplications"
	keyDisassociateApps       = "DisassociateAccessControlApplications"
)

func inboundConnectorOps() []string {
	return []string{
		opCreateInboundConnector, opDescribeInboundConnector, opListInboundConnectors, opUpdateInboundConnector,
		opDeleteInboundConnector, opListInboundConnectorApplicationAssociations,
		opUpdateInboundConnectorApplicationAssociation,
	}
}

func isInboundConnectorOp(op string) bool {
	return slices.Contains(inboundConnectorOps(), op)
}

// classifyInboundConnectorPaths routes /accounts/{id}/inbound-connectors[/{connectorId}[/associations]].
func classifyInboundConnectorPaths(method string, segs []string, n int) (string, string) {
	accountID := seg(segs, segAccountID)

	switch n {
	case nSegsAccountRes:
		switch method {
		case http.MethodPost:
			return opCreateInboundConnector, accountID
		case http.MethodGet:
			return opListInboundConnectors, accountID
		}
	case nSegsAccountResID:
		id := seg(segs, segResID)
		switch method {
		case http.MethodGet:
			return opDescribeInboundConnector, id
		case http.MethodPatch:
			return opUpdateInboundConnector, id
		case http.MethodDelete:
			return opDeleteInboundConnector, id
		}
	case nSegsSubRes:
		if seg(segs, segSubRes) != pathSegAssociations {
			break
		}

		switch method {
		case http.MethodGet:
			return opListInboundConnectorApplicationAssociations, seg(segs, segResID)
		case http.MethodPut:
			return opUpdateInboundConnectorApplicationAssociation, seg(segs, segResID)
		}
	}

	return opUnknown, ""
}

func (h *Handler) dispatchInboundConnector(c *echo.Context, op string) error {
	switch op {
	case opCreateInboundConnector:
		return h.handleCreateInboundConnector(c)
	case opDescribeInboundConnector:
		return h.handleDescribeInboundConnector(c)
	case opListInboundConnectors:
		return h.handleListInboundConnectors(c)
	case opUpdateInboundConnector:
		return h.handleUpdateInboundConnector(c)
	case opDeleteInboundConnector:
		return h.handleDeleteInboundConnector(c)
	case opListInboundConnectorApplicationAssociations:
		return h.handleListConnectorAssociations(c)
	case opUpdateInboundConnectorApplicationAssociation:
		return h.handleUpdateConnectorAssociations(c)
	}

	return writeError(c, http.StatusNotImplemented, "UnsupportedOperationException", "operation not implemented: "+op)
}

func connectorToMap(cn *InboundConnector) map[string]any {
	m := map[string]any{
		keyInboundConnectorID: cn.InboundConnectorID, keyArn: cn.Arn, keyName: cn.Name, keyStatus: cn.Status,
		keyTenantURL: cn.TenantURL, keyCreatedTime: cn.CreatedAt.Unix(), keyLastUpdatedTime: cn.UpdatedAt.Unix(),
		keyInboundConnectorCfg: map[string]any{keyInboundConnectorType: cn.ConnectorType},
	}
	if cn.Description != "" {
		m[keyDescription] = cn.Description
	}

	return m
}

func (h *Handler) handleCreateInboundConnector(c *echo.Context) error {
	body, err := readBody(c)
	if err != nil {
		return writeError(c, http.StatusBadRequest, errInvalidParam, errInvalidBody)
	}

	cn, err := h.Backend.CreateInboundConnector(
		strField(body, keyInboundConnectorID), strField(body, keyName), strField(body, keyDescription),
		strField(mapField(body, keyInboundConnectorCfg), keyInboundConnectorType), tagsFromBody(body))
	if err != nil {
		return httpErr(c, err)
	}

	return writeJSON(c, http.StatusCreated, map[string]any{
		keyInboundConnectorID: cn.InboundConnectorID, keyArn: cn.Arn, keyTenantURL: cn.TenantURL,
		keyInboundConnectorStatus: cn.Status, keyCreatedTime: cn.CreatedAt.Unix(),
		keyRequestID: reqIDPlaceholder, keyStatus: http.StatusCreated,
	})
}

func (h *Handler) handleDescribeInboundConnector(c *echo.Context) error {
	cn, err := h.Backend.DescribeInboundConnector(seg(pathSegsFromCtx(c), segResID))
	if err != nil {
		return httpErr(c, err)
	}

	return writeJSON(c, http.StatusOK, map[string]any{
		keyInboundConnector: connectorToMap(cn), keyRequestID: reqIDPlaceholder, keyStatus: http.StatusOK,
	})
}

func (h *Handler) handleListInboundConnectors(c *echo.Context) error {
	items, next := h.Backend.ListInboundConnectors(
		c.Request().URL.Query()["type"], maxResultsParam(c), nextTokenParam(c))

	summaries := make([]map[string]any, 0, len(items))
	for _, cn := range items {
		summaries = append(summaries, connectorToMap(cn))
	}

	resp := map[string]any{keyInboundSummaries: summaries, keyRequestID: reqIDPlaceholder, keyStatus: http.StatusOK}
	if next != "" {
		resp[keyNextToken] = next
	}

	return writeJSON(c, http.StatusOK, resp)
}

func (h *Handler) handleUpdateInboundConnector(c *echo.Context) error {
	body, err := readBody(c)
	if err != nil {
		return writeError(c, http.StatusBadRequest, errInvalidParam, errInvalidBody)
	}

	var name, desc *string

	if _, ok := body[keyName]; ok {
		v := strField(body, keyName)
		name = &v
	}

	if _, ok := body[keyDescription]; ok {
		v := strField(body, keyDescription)
		desc = &v
	}

	cn, err := h.Backend.UpdateInboundConnector(
		seg(pathSegsFromCtx(c), segResID),
		name,
		desc,
		strField(
			mapField(body, keyInboundConnectorCfg),
			keyInboundConnectorType,
		),
		strField(body, keyInboundConnectorStatus),
	)
	if err != nil {
		return httpErr(c, err)
	}

	return writeJSON(c, http.StatusOK, map[string]any{
		keyInboundConnectorID: cn.InboundConnectorID, keyArn: cn.Arn, keyInboundConnectorStatus: cn.Status,
		keyLastUpdatedTime: cn.UpdatedAt.Unix(), keyRequestID: reqIDPlaceholder, keyStatus: http.StatusOK,
	})
}

func (h *Handler) handleDeleteInboundConnector(c *echo.Context) error {
	id := seg(pathSegsFromCtx(c), segResID)

	if err := h.Backend.DeleteInboundConnector(id); err != nil {
		return httpErr(c, err)
	}

	return writeJSON(c, http.StatusOK, map[string]any{
		keyInboundConnectorID: id, keyRequestID: reqIDPlaceholder, keyStatus: http.StatusOK,
	})
}

func (h *Handler) handleListConnectorAssociations(c *echo.Context) error {
	items, next, err := h.Backend.ListInboundConnectorApplicationAssociations(
		seg(pathSegsFromCtx(c), segResID), maxResultsParam(c), nextTokenParam(c))
	if err != nil {
		return httpErr(c, err)
	}

	assocs := make([]map[string]any, 0, len(items))
	for _, a := range items {
		assocs = append(
			assocs,
			map[string]any{keyAccessControlAppArn: a.ApplicationArn, keyCreatedTime: a.CreatedAt.Unix()},
		)
	}

	resp := map[string]any{keyApplicationAssocs: assocs, keyRequestID: reqIDPlaceholder, keyStatus: http.StatusOK}
	if next != "" {
		resp[keyNextToken] = next
	}

	return writeJSON(c, http.StatusOK, resp)
}

func (h *Handler) handleUpdateConnectorAssociations(c *echo.Context) error {
	body, err := readBody(c)
	if err != nil {
		return writeError(c, http.StatusBadRequest, errInvalidParam, errInvalidBody)
	}

	if err = h.Backend.UpdateInboundConnectorApplicationAssociations(
		seg(
			pathSegsFromCtx(c),
			segResID,
		),
		strSliceField(body, keyAssociateApps),
		strSliceField(body, keyDisassociateApps),
	); err != nil {
		return httpErr(c, err)
	}

	return writeJSON(c, http.StatusOK, map[string]any{keyRequestID: reqIDPlaceholder, keyStatus: http.StatusOK})
}
