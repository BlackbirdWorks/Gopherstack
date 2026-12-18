package azuretable

import (
	"encoding/xml"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/blackbirdworks/gopherstack/pkgs/azsvcprops"
	"github.com/blackbirdworks/gopherstack/pkgs/httputils"
)

// servicePropsBackend is what the service-level operations need beyond StorageBackend; the in-memory backend
// provides it.
type servicePropsBackend interface {
	GetServiceProperties() azsvcprops.Properties
	SetServiceProperties(azsvcprops.Properties) error
	ReplicationTime() time.Time
}

type serviceStatsXML struct {
	XMLName        xml.Name `xml:"StorageServiceStats"`
	GeoReplication struct {
		Status       string `xml:"Status"`
		LastSyncTime string `xml:"LastSyncTime"`
	} `xml:"GeoReplication"`
}

// handleServiceLevel serves the account-scoped operations: Get/Set Table Service Properties and Get Table
// Service Stats.
func (h *Handler) handleServiceLevel(c *echo.Context) error {
	op := operationFor(c.Request())
	if op == unknownOperation {
		return h.writeError(c, http.StatusBadRequest, "InvalidUri",
			"The requested URI does not represent any resource on the server.")
	}

	sb, ok := h.Backend.(servicePropsBackend)
	if !ok {
		return h.writeError(c, http.StatusNotImplemented, "NotImplemented",
			"The backend does not keep service properties.")
	}

	switch op {
	case opGetServiceProperties:
		return h.writeXML(c, http.StatusOK, sb.GetServiceProperties())
	case opSetServiceProperties:
		return h.setServiceProperties(c, sb)
	default:
		var out serviceStatsXML

		out.GeoReplication.Status = "live"
		out.GeoReplication.LastSyncTime = sb.ReplicationTime().UTC().Format(http.TimeFormat)

		return h.writeXML(c, http.StatusOK, out)
	}
}

func (h *Handler) setServiceProperties(c *echo.Context, sb servicePropsBackend) error {
	body, err := httputils.ReadBody(c.Request())
	if err != nil {
		return h.writeError(c, http.StatusInternalServerError, "InternalError", "Failed to read request body.")
	}

	var in azsvcprops.Properties
	if len(body) > azsvcprops.MaxXMLBytes || xml.Unmarshal(body, &in) != nil || sb.SetServiceProperties(in) != nil {
		return h.writeError(c, http.StatusBadRequest, "InvalidXmlDocument", "XML specified is not syntactically valid.")
	}

	return c.NoContent(http.StatusAccepted)
}
