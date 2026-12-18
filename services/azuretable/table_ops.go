package azuretable

import (
	"encoding/json/v2"
	"errors"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/blackbirdworks/gopherstack/pkgs/httputils"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	"github.com/blackbirdworks/gopherstack/pkgs/odatatable"
)

// preferReturnNoContent is the Prefer request header value that makes a
// Create Table/Insert Entity respond 204 (with Preference-Applied echoed
// back) instead of 201 + body. aztables sends this on every Create/Insert
// call whose ResponsePreference isn't overridden -- see
// TableClientCreateOptions.ResponsePreference in aztables' generated client.
const preferReturnNoContent = "return-no-content"

// createTableBody is the request body shape for POST /<account>/Tables.
type createTableBody struct {
	TableName string `json:"TableName"`
}

func (h *Handler) createTable(c *echo.Context) error {
	r := c.Request()

	body, err := httputils.ReadBody(r)
	if err != nil {
		return h.writeError(c, http.StatusInternalServerError, "InternalError", "Failed to read request body.")
	}

	var req createTableBody
	if unmarshalErr := json.Unmarshal(body, &req, jsonx.V1()); unmarshalErr != nil {
		return h.writeError(c, http.StatusBadRequest, "InvalidInput", "The input is not valid.")
	}

	if req.TableName == "" {
		return h.writeError(c, http.StatusBadRequest, "InvalidInput", "TableName must not be empty.")
	}

	if !validTableName(req.TableName) {
		return h.writeError(c, http.StatusBadRequest, "InvalidResourceName",
			"The specifed resource name contains invalid characters.")
	}

	if createErr := h.Backend.CreateTable(req.TableName); createErr != nil {
		if errors.Is(createErr, ErrTableAlreadyExists) {
			return h.writeError(c, http.StatusConflict, "TableAlreadyExists",
				"The table specified already exists.")
		}

		return h.writeError(c, http.StatusInternalServerError, "InternalError", createErr.Error())
	}

	if r.Header.Get("Prefer") == preferReturnNoContent {
		c.Response().Header().Set("Preference-Applied", preferReturnNoContent)

		return c.NoContent(http.StatusNoContent)
	}

	level := odataLevelFromAccept(r.Header.Get("Accept"))

	return h.writeJSON(c, http.StatusCreated, h.tableEntityBody(req.TableName, level))
}

func (h *Handler) listTables(c *echo.Context) error {
	top, topErr := odatatable.ParseTop(c.QueryParam("$top"))
	if topErr != nil {
		return h.writeError(c, http.StatusBadRequest, "InvalidInput", "The value for $top is invalid.")
	}

	if top <= 0 || top > odatatable.MaxPageSize {
		top = odatatable.MaxPageSize
	}

	var filter odatatable.Node

	if expr := c.QueryParam("$filter"); expr != "" {
		node, parseErr := odatatable.ParseFilter(expr)
		if parseErr != nil {
			return h.writeError(c, http.StatusBadRequest, "InvalidInput", "The specified $filter is invalid.")
		}

		filter = node
	}

	start := c.QueryParam(headerNextTableNameParam)
	level := odataLevelFromAccept(c.Request().Header.Get("Accept"))
	tables := matchingTables(visibleTables(h.Backend.ListTables()), filter)
	values := make([]map[string]any, 0, len(tables))

	for _, ti := range tables {
		if ti.Name < start {
			continue
		}

		if len(values) >= top {
			c.Response().Header().Set(headerNextTableName, ti.Name)

			break
		}

		values = append(values, h.tableEntityBody(ti.Name, level))
	}

	return h.writeJSON(c, http.StatusOK, map[string]any{"value": values})
}

// getTable serves GET /<account>/Tables('name') -- real Azure's "Query
// Table" (a single-table Query Tables lookup), used by
// terraform-provider-azurerm's azurerm_storage_table (via
// jackofallops/giovanni's tables.Client.Exists) to check whether the table
// already exists before creating it.
func (h *Handler) getTable(c *echo.Context, quotedName string) error {
	name, ok := unquoteODataString(quotedName)
	if !ok {
		return h.writeError(c, http.StatusBadRequest, "InvalidInput", "The specified table name is invalid.")
	}

	for _, ti := range h.Backend.ListTables() {
		if ti.Name == name {
			level := odataLevelFromAccept(c.Request().Header.Get("Accept"))

			return h.writeJSON(c, http.StatusOK, h.tableEntityBody(ti.Name, level))
		}
	}

	return h.writeTableNotFoundError(c)
}

func (h *Handler) deleteTable(c *echo.Context, quotedName string) error {
	name, ok := unquoteODataString(quotedName)
	if !ok {
		return h.writeError(c, http.StatusBadRequest, "InvalidInput", "The specified table name is invalid.")
	}

	if err := h.Backend.DeleteTable(name); err != nil {
		return h.writeTableNotFoundError(c)
	}

	return c.NoContent(http.StatusNoContent)
}

// tableEntityBody builds a Table Storage table entity's OData JSON body,
// varying by metadata level: nometadata carries only TableName;
// minimalmetadata (the default) adds odata.metadata; fullmetadata further
// adds odata.type/odata.id/odata.editLink.
func (h *Handler) tableEntityBody(name, level string) map[string]any {
	m := map[string]any{"TableName": name}

	if level == odataLevelNoMetadata {
		return m
	}

	endpoint := h.serviceEndpoint()
	m["odata.metadata"] = endpoint + "/$metadata#Tables/@Element"

	if level == odataLevelFullMetadata {
		m["odata.type"] = devstoreAccountName + ".Tables"
		m["odata.id"] = endpoint + "/Tables('" + escapeODataKey(name) + "')"
		m["odata.editLink"] = "Tables('" + escapeODataKey(name) + "')"
	}

	return m
}

// visibleTables drops Storage Analytics metrics tables, which Query Tables never lists.
func visibleTables(in []TableInfo) []TableInfo {
	out := make([]TableInfo, 0, len(in))

	for _, ti := range in {
		if !strings.HasPrefix(ti.Name, "$Metrics") {
			out = append(out, ti)
		}
	}

	return out
}

// matchingTables keeps the tables whose TableName satisfies filter; a nil filter keeps all.
func matchingTables(in []TableInfo, filter odatatable.Node) []TableInfo {
	if filter == nil {
		return in
	}

	out := make([]TableInfo, 0, len(in))

	for _, ti := range in {
		row := odatatable.EntityInfo{Properties: map[string]odatatable.EntityProperty{
			"TableName": {Type: odatatable.EdmString, Value: ti.Name},
		}}
		if odatatable.EvaluateFilter(filter, row) {
			out = append(out, ti)
		}
	}

	return out
}
