package azurequeue

import (
	"encoding/xml"
	"errors"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/blackbirdworks/gopherstack/pkgs/azureauth"
	"github.com/blackbirdworks/gopherstack/pkgs/httputils"
)

const maxSignedIdentifiers = 5

func (h *Handler) handleQueueACL(c *echo.Context, queue string) error {
	switch c.Request().Method {
	case http.MethodPut:
		return h.setQueueACL(c, queue)
	case http.MethodGet, http.MethodHead:
		return h.getQueueACL(c, queue)
	default:
		return h.writeError(c, http.StatusMethodNotAllowed, "UnsupportedHttpVerb",
			"The resource doesn't support the specified HTTP verb.")
	}
}

func validPolicy(si SignedIdentifier) bool {
	if si.ID == "" || len(si.ID) > 64 {
		return false
	}

	for _, t := range []string{si.AccessPolicy.Start, si.AccessPolicy.Expiry} {
		if _, ok := azureauth.ParseSASTime(t); t != "" && !ok {
			return false
		}
	}

	for _, r := range si.AccessPolicy.Permission {
		if !strings.ContainsRune("raup", r) {
			return false
		}
	}

	return true
}

func (h *Handler) setQueueACL(c *echo.Context, queue string) error {
	body, err := httputils.ReadBody(c.Request())
	if err != nil {
		return h.writeError(c, http.StatusInternalServerError, "InternalError", "Failed to read request body.")
	}

	var req signedIdentifiersXML
	if len(body) > 0 {
		if unmarshalErr := xml.Unmarshal(body, &req); unmarshalErr != nil {
			return h.writeError(
				c,
				http.StatusBadRequest,
				"InvalidXmlDocument",
				"XML specified is not syntactically valid.",
			)
		}
	}

	seen := map[string]bool{}

	for _, si := range req.Identifiers {
		if !validPolicy(si) || seen[si.ID] {
			return h.writeError(
				c,
				http.StatusBadRequest,
				"InvalidXmlDocument",
				"XML specified is not syntactically valid.",
			)
		}

		seen[si.ID] = true
	}

	if len(req.Identifiers) > maxSignedIdentifiers {
		return h.writeError(c, http.StatusBadRequest, "InvalidXmlDocument",
			"A maximum of 5 access policies may be set on a queue.")
	}

	if err = h.Backend.SetQueueACL(queue, req.Identifiers); err != nil {
		return h.writeACLError(c, err)
	}

	return c.NoContent(http.StatusNoContent)
}

func (h *Handler) getQueueACL(c *echo.Context, queue string) error {
	ids, err := h.Backend.GetQueueACL(queue)
	if err != nil {
		return h.writeACLError(c, err)
	}

	return h.writeXML(c, http.StatusOK, signedIdentifiersXML{Identifiers: ids})
}

func (h *Handler) writeACLError(c *echo.Context, err error) error {
	if errors.Is(err, ErrQueueNotFound) {
		return h.writeQueueNotFoundError(c)
	}

	return h.writeError(c, http.StatusInternalServerError, "InternalError", err.Error())
}
