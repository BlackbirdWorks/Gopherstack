package route53

import (
	"encoding/xml"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/blackbirdworks/gopherstack/pkgs/httputils"
)

const (
	featureEnabled  = "ENABLED"
	featureDisabled = "DISABLED"

	route53HealthCheckSourceRoot   = "/2013-04-01/healthchecksource"
	route53HealthCheckSourcePrefix = "/2013-04-01/healthchecksource/"
	route53HealthChecksBySource    = "/2013-04-01/healthchecks/source/"
	route53ProtectionSuffix        = "/rrsetprotection"
	route53ProtectionDeleteSuffix  = "/rrsetprotection/delete"
	route53RRSetChangesSuffix      = "/rrsetchanges"
	route53ChangeBatchesSuffix     = "/changebatches"
	route53ChangeBatchesInfix      = "/changebatches/"
	route53TierSuffix              = "/tier"

	opCreateHealthCheckSource            = "CreateHealthCheckSource"
	opDeleteHealthCheckSource            = "DeleteHealthCheckSource"
	opGetHealthCheckSource               = "GetHealthCheckSource"
	opListHealthCheckSources             = "ListHealthCheckSources"
	opListHealthChecksBySource           = "ListHealthChecksBySource"
	opCreateResourceRecordSetProtections = "CreateResourceRecordSetProtections"
	opDeleteResourceRecordSetProtections = "DeleteResourceRecordSetProtections"
	opListResourceRecordSetProtections   = "ListResourceRecordSetProtections"
	opListResourceRecordSetChanges       = "ListResourceRecordSetChanges"
	opGetHostedZoneChangeBatch           = "GetHostedZoneChangeBatch"
	opListHostedZoneChangeBatches        = "ListHostedZoneChangeBatches"
	opUpdateHostedZoneTier               = "UpdateHostedZoneTier"
)

// newFamilyOperations lists the operations resolved by newFamilyOp.
func newFamilyOperations() []string {
	return []string{
		opCreateHealthCheckSource, opDeleteHealthCheckSource, opGetHealthCheckSource, opListHealthCheckSources,
		opListHealthChecksBySource, opCreateResourceRecordSetProtections, opDeleteResourceRecordSetProtections,
		opListResourceRecordSetProtections, opListResourceRecordSetChanges, opGetHostedZoneChangeBatch,
		opListHostedZoneChangeBatches, opUpdateHostedZoneTier,
	}
}

// newFamilyOp resolves health check source, record set protection, change history and tier
// requests to their operation name, or "" when the request is none of them.
func newFamilyOp(path, method string) string {
	switch {
	case path == route53HealthCheckSourceRoot:
		return pickOp(method, opCreateHealthCheckSource, opListHealthCheckSources, "")
	case strings.HasPrefix(path, route53HealthCheckSourcePrefix):
		return pickOp(method, "", opGetHealthCheckSource, opDeleteHealthCheckSource)
	case strings.HasPrefix(path, route53HealthChecksBySource):
		return pickOp(method, "", opListHealthChecksBySource, "")
	case strings.HasPrefix(path, route53HZPrefix):
		return newFamilyZoneOp(path, method)
	}

	return ""
}

// pickOp selects by HTTP method: POST, GET, DELETE.
func pickOp(method, post, get, del string) string {
	switch method {
	case http.MethodPost:
		return post
	case http.MethodGet:
		return get
	case http.MethodDelete:
		return del
	}

	return ""
}

func newFamilyZoneOp(path, method string) string {
	switch {
	case strings.HasSuffix(path, route53ProtectionDeleteSuffix):
		return pickOp(method, opDeleteResourceRecordSetProtections, "", "")
	case strings.HasSuffix(path, route53ProtectionSuffix):
		return pickOp(method, opCreateResourceRecordSetProtections, opListResourceRecordSetProtections, "")
	case strings.HasSuffix(path, route53RRSetChangesSuffix):
		return pickOp(method, "", opListResourceRecordSetChanges, "")
	case strings.HasSuffix(path, route53ChangeBatchesSuffix):
		return pickOp(method, "", opListHostedZoneChangeBatches, "")
	case strings.Contains(path, route53ChangeBatchesInfix):
		return pickOp(method, "", opGetHostedZoneChangeBatch, "")
	case strings.HasSuffix(path, route53TierSuffix):
		return pickOp(method, opUpdateHostedZoneTier, "", "")
	}

	return ""
}

// routeNewFamily serves a request newFamilyOp resolved; it reports false for any other request.
func (h *Handler) routeNewFamily(c *echo.Context, path, method string) (bool, error) {
	op := newFamilyOp(path, method)
	if op == "" {
		return false, nil
	}

	handlers := map[string]func(*echo.Context, string) error{
		opCreateHealthCheckSource:            h.createHealthCheckSource,
		opGetHealthCheckSource:               h.getHealthCheckSource,
		opListHealthCheckSources:             h.listHealthCheckSources,
		opDeleteHealthCheckSource:            h.deleteHealthCheckSource,
		opListHealthChecksBySource:           h.listHealthChecksBySource,
		opCreateResourceRecordSetProtections: h.createRecordSetProtections,
		opDeleteResourceRecordSetProtections: h.deleteRecordSetProtections,
		opListResourceRecordSetProtections:   h.listRecordSetProtections,
		opListResourceRecordSetChanges:       h.listResourceRecordSetChanges,
		opListHostedZoneChangeBatches:        h.listHostedZoneChangeBatches,
		opGetHostedZoneChangeBatch:           h.getHostedZoneChangeBatch,
		opUpdateHostedZoneTier:               h.updateHostedZoneTier,
	}

	return true, handlers[op](c, path)
}

// zoneIDBetween returns the hosted zone ID in /2013-04-01/hostedzone/{id}/....
func zoneIDBetween(path string) string { return extractZoneID(path) }

func queryInt(q url.Values, key string) int {
	n, _ := strconv.Atoi(q.Get(key))

	return n
}

type xmlProtectionErrors struct {
	Errors []xmlProtectionError `xml:"Errors>ProtectionError,omitempty"`
}

type xmlProtectionError struct {
	Code       string `xml:"Code"`
	Message    string `xml:"Message"`
	RecordName string `xml:"RecordName"`
	RecordType string `xml:"RecordType"`
}

type xmlProtectionBatchErrDetail struct {
	Type    string `xml:"Type"`
	Code    string `xml:"Code"`
	Message string `xml:"Message"`
	xmlProtectionErrors
}

type xmlProtectionBatchErrResp struct {
	XMLName xml.Name                    `xml:"ErrorResponse"`
	Xmlns   string                      `xml:"xmlns,attr"`
	Error   xmlProtectionBatchErrDetail `xml:"Error"`
}

// writeProtectionBatchError writes the per-entry error body of a rejected protection batch.
func writeProtectionBatchError(c *echo.Context, status int, code string, be *ProtectionBatchError) error {
	resp := xmlProtectionBatchErrResp{Xmlns: route53Namespace}
	resp.Error.Type = "Sender"
	resp.Error.Code = code
	resp.Error.Message = strings.TrimPrefix(be.Error(), be.Cause.Error()+": ")

	for _, f := range be.Failures {
		resp.Error.Errors = append(resp.Error.Errors, xmlProtectionError(f))
	}

	return writeXMLWithStatus(c, status, resp)
}

func writeXMLWithStatus(c *echo.Context, status int, v any) error {
	data, err := xml.MarshalIndent(v, "", "  ")
	if err != nil {
		return xmlError(c, http.StatusInternalServerError, "InternalError", err.Error())
	}

	c.Response().Header().Set("Content-Type", "application/xml")
	c.Response().WriteHeader(status)
	_, _ = c.Response().Write([]byte(xml.Header))
	_, _ = c.Response().Write(data)

	return nil
}

// handleNewFamilyError maps backend errors, adding the per-entry body of protection batch errors.
func handleNewFamilyError(c *echo.Context, err error) error {
	if be, ok := errors.AsType[*ProtectionBatchError](err); ok {
		if errors.Is(err, ErrProtectionAlreadyExists) {
			return writeProtectionBatchError(c, http.StatusConflict, "ProtectionAlreadyExists", be)
		}

		return writeProtectionBatchError(c, http.StatusBadRequest, "InvalidResourceRecordSetProtectionBatch", be)
	}

	return handleBackendError(c, err)
}

// readXMLBody decodes the request body into v, writing the InvalidInput response itself on failure.
func readXMLBody(c *echo.Context, v any) bool {
	body, err := httputils.ReadBody(c.Request())
	if err != nil {
		_ = xmlError(c, http.StatusBadRequest, "InvalidInput", "failed to read request body")

		return false
	}

	if err = xml.Unmarshal(body, v); err != nil {
		_ = xmlError(c, http.StatusBadRequest, "InvalidInput", "failed to parse XML: "+err.Error())

		return false
	}

	return true
}

// parseISOTimeParam parses an optional ISO 8601 timestamp query value.
func parseISOTimeParam(raw string) (*time.Time, error) {
	if raw == "" {
		return nil, nil //nolint:nilnil // absent
	}

	t, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return nil, err
	}

	t = t.UTC()

	return &t, nil
}
