package azurequeue

import (
	"encoding/xml"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/blackbirdworks/gopherstack/pkgs/azsvcprops"
	"github.com/blackbirdworks/gopherstack/pkgs/httputils"
	"github.com/blackbirdworks/gopherstack/pkgs/page"
)

const defaultMaxResults = 5000

// handleAccountLevel serves List Queues and the service properties and stats operations.
func (h *Handler) handleAccountLevel(c *echo.Context) error {
	switch operationFor(c.Request()) {
	case opGetServiceProperties:
		return h.writeXML(c, http.StatusOK, h.Backend.GetServiceProperties())
	case opSetServiceProperties:
		return h.setServiceProperties(c)
	case opGetServiceStats:
		return h.getServiceStats(c)
	case opListQueues:
		return h.listQueues(c)
	default:
		return h.writeError(c, http.StatusBadRequest, "InvalidQueryParameterValue",
			"A query parameter is not supported for this operation.")
	}
}

// listQueues serves GET /<account>?comp=list with prefix, marker, maxresults and include=metadata.
func (h *Handler) listQueues(c *echo.Context) error {
	maxResults, ok := parseMaxResults(c.QueryParam("maxresults"))
	if !ok {
		return h.writeError(c, http.StatusBadRequest, "OutOfRangeQueryParameterValue",
			"A query parameter specified in the request URI is outside the permissible range.")
	}

	prefix := c.QueryParam("prefix")
	includeMeta := slices.Contains(strings.Split(c.QueryParam("include"), ","), compMetadata)

	var queues []QueueInfo

	for _, qi := range h.Backend.ListQueues() {
		if strings.HasPrefix(qi.Name, prefix) {
			queues = append(queues, qi)
		}
	}

	pg := page.New(queues, c.QueryParam("marker"), maxResults, defaultMaxResults)
	result := enumerationResults{
		ServiceEndpoint: h.serviceEndpoint(),
		Prefix:          prefix,
		Marker:          c.QueryParam("marker"),
		NextMarker:      pg.Next,
		Queues:          &queueList{Queue: make([]queueEntry, 0, len(pg.Data))},
	}

	if maxResults > 0 {
		result.MaxResults = &maxResults
	}

	for _, qi := range pg.Data {
		entry := queueEntry{Name: qi.Name}
		if includeMeta {
			entry.Metadata = metadataToXML(qi.Metadata)
		}

		result.Queues.Queue = append(result.Queues.Queue, entry)
	}

	return h.writeXML(c, http.StatusOK, result)
}

func parseMaxResults(v string) (int, bool) {
	if v == "" {
		return 0, true
	}

	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || n > defaultMaxResults {
		return 0, false
	}

	return n, true
}

func (h *Handler) setServiceProperties(c *echo.Context) error {
	body, err := httputils.ReadBody(c.Request())
	if err != nil {
		return h.writeError(c, http.StatusInternalServerError, "InternalError", "Failed to read request body.")
	}

	var in azsvcprops.Properties
	if len(body) > azsvcprops.MaxXMLBytes || xml.Unmarshal(body, &in) != nil ||
		h.Backend.SetServiceProperties(in) != nil {
		return h.writeError(c, http.StatusBadRequest, "InvalidXmlDocument", "XML specified is not syntactically valid.")
	}

	return c.NoContent(http.StatusAccepted)
}

func (h *Handler) getServiceStats(c *echo.Context) error {
	var out serviceStatsXML

	out.GeoReplication.Status = "live"
	out.GeoReplication.LastSyncTime = h.Backend.ReplicationTime().UTC().Format(http.TimeFormat)

	return h.writeXML(c, http.StatusOK, out)
}
