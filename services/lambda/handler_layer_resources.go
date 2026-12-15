package lambda

import (
	"encoding/json/v2"
	"errors"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/blackbirdworks/gopherstack/pkgs/httputils"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

type createLayerRequest struct {
	Tags        map[string]string `json:"Tags"`
	LayerName   string            `json:"LayerName"`
	Description string            `json:"Description"`
}

type updateLayerRequest struct {
	Description *string `json:"Description"`
}

func (h *Handler) writeLayerError(c *echo.Context, err error, name string) error {
	switch {
	case errors.Is(err, ErrInvalidParameterValue):
		return h.writeError(c, http.StatusBadRequest, "InvalidParameterValueException", err.Error())
	case errors.Is(err, ErrFunctionAlreadyExists):
		return h.writeError(c, http.StatusConflict, "ResourceConflictException", err.Error())
	case errors.Is(err, ErrLayerNotFound):
		return h.writeError(c, http.StatusNotFound, "ResourceNotFoundException", "Layer not found: "+name)
	}

	return h.writeError(c, http.StatusInternalServerError, "ServiceException", err.Error())
}

// handleLayerResourceRoute serves POST /layers and {GET,PUT,DELETE} /layers/{LayerName}.
func (h *Handler) handleLayerResourceRoute(c *echo.Context, bk *InMemoryBackend, rest, method string) (bool, error) {
	if rest == "" {
		if method == http.MethodPost {
			return true, h.handleCreateLayer(c, bk)
		}

		return false, nil
	}

	if strings.Contains(rest, "/") {
		return false, nil
	}

	switch method {
	case http.MethodGet:
		return true, h.handleGetLayer(c, bk, rest)
	case http.MethodPut:
		return true, h.handleUpdateLayer(c, bk, rest)
	case http.MethodDelete:
		return true, h.handleDeleteLayer(c, bk, rest)
	}

	return false, nil
}

func (h *Handler) handleCreateLayer(c *echo.Context, bk *InMemoryBackend) error {
	body, err := httputils.ReadBody(c.Request())
	if err != nil {
		return h.writeError(c, http.StatusBadRequest, "InvalidParameterValueException", "failed to read body")
	}

	var in createLayerRequest
	if len(body) > 0 {
		if uErr := json.Unmarshal(body, &in, jsonx.V1()); uErr != nil {
			return h.writeError(c, http.StatusBadRequest, "InvalidParameterValueException", "invalid JSON")
		}
	}

	name, err := layerNameFromParam(in.LayerName)
	if err != nil {
		return h.writeLayerError(c, err, in.LayerName)
	}

	out, err := bk.CreateLayer(name, in.Description, in.Tags)
	if err != nil {
		return h.writeLayerError(c, err, name)
	}

	return c.JSON(http.StatusAccepted, out)
}

func (h *Handler) handleGetLayer(c *echo.Context, bk *InMemoryBackend, param string) error {
	name, err := layerNameFromParam(param)
	if err != nil {
		return h.writeLayerError(c, err, param)
	}

	out, err := bk.GetLayer(name)
	if err != nil {
		return h.writeLayerError(c, err, name)
	}

	return c.JSON(http.StatusOK, out)
}

func (h *Handler) handleUpdateLayer(c *echo.Context, bk *InMemoryBackend, param string) error {
	name, err := layerNameFromParam(param)
	if err != nil {
		return h.writeLayerError(c, err, param)
	}

	body, err := httputils.ReadBody(c.Request())
	if err != nil {
		return h.writeError(c, http.StatusBadRequest, "InvalidParameterValueException", "failed to read body")
	}

	var in updateLayerRequest
	if len(body) > 0 {
		if uErr := json.Unmarshal(body, &in, jsonx.V1()); uErr != nil {
			return h.writeError(c, http.StatusBadRequest, "InvalidParameterValueException", "invalid JSON")
		}
	}

	out, err := bk.UpdateLayer(name, in.Description)
	if err != nil {
		return h.writeLayerError(c, err, name)
	}

	return c.JSON(http.StatusAccepted, out)
}

func (h *Handler) handleDeleteLayer(c *echo.Context, bk *InMemoryBackend, param string) error {
	name, err := layerNameFromParam(param)
	if err != nil {
		return h.writeLayerError(c, err, param)
	}

	out, err := bk.DeleteLayer(name)
	if err != nil {
		return h.writeLayerError(c, err, name)
	}

	return c.JSON(http.StatusAccepted, out)
}
