package route53

import (
	"encoding/xml"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v5"
)

type xmlChangeBatchSummary struct {
	SubmittedAt time.Time `xml:"SubmittedAt"`
	ChangeID    string    `xml:"ChangeId"`
	Operation   string    `xml:"Operation"`
	Comment     string    `xml:"Comment,omitempty"`
	RequestID   string    `xml:"RequestId"`
	ChangeCount int64     `xml:"ChangeCount"`
}

type xmlHistoryChange struct {
	Action            string               `xml:"Action"`
	ResourceRecordSet xmlResourceRecordSet `xml:"ResourceRecordSet"`
}

type xmlHistoryChangeBatch struct {
	Comment string             `xml:"Comment,omitempty"`
	Changes []xmlHistoryChange `xml:"Changes>Change"`
}

type xmlGetChangeBatchResponse struct {
	XMLName            xml.Name              `xml:"GetHostedZoneChangeBatchResponse"`
	Xmlns              string                `xml:"xmlns,attr"`
	ChangeBatch        xmlHistoryChangeBatch `xml:"ChangeBatch"`
	ChangeBatchSummary xmlChangeBatchSummary `xml:"ChangeBatchSummary"`
}

type xmlListChangeBatchesResponse struct {
	XMLName              xml.Name                `xml:"ListHostedZoneChangeBatchesResponse"`
	Xmlns                string                  `xml:"xmlns,attr"`
	NextToken            string                  `xml:"NextToken,omitempty"`
	ChangeBatchSummaries []xmlChangeBatchSummary `xml:"ChangeBatchSummaries>ChangeBatchSummary"`
}

type xmlRecordSetChange struct {
	SubmittedAt       time.Time            `xml:"SubmittedAt"`
	Action            string               `xml:"Action"`
	ChangeID          string               `xml:"ChangeId"`
	Operation         string               `xml:"Operation"`
	RequestID         string               `xml:"RequestId"`
	ResourceRecordSet xmlResourceRecordSet `xml:"ResourceRecordSet"`
}

type xmlListRecordSetChangesResponse struct {
	XMLName                  xml.Name             `xml:"ListResourceRecordSetChangesResponse"`
	Xmlns                    string               `xml:"xmlns,attr"`
	NextToken                string               `xml:"NextToken,omitempty"`
	ResourceRecordSetChanges []xmlRecordSetChange `xml:"ResourceRecordSetChanges>ResourceRecordSetChange"`
}

type xmlUpdateHostedZoneTierRequest struct {
	XMLName        xml.Name `xml:"UpdateHostedZoneTierRequest"`
	HostedZoneTier string   `xml:"HostedZoneTier"`
	DryRun         bool     `xml:"DryRun"`
}

type xmlUpdateHostedZoneTierResponse struct {
	XMLName xml.Name `xml:"UpdateHostedZoneTierResponse"`
	Xmlns   string   `xml:"xmlns,attr"`
}

func wireChangeID(id string) string { return "/change/" + id }

func toXMLChangeBatchSummary(r ChangeBatchRecord) xmlChangeBatchSummary {
	return xmlChangeBatchSummary{
		SubmittedAt: r.SubmittedAt, ChangeID: wireChangeID(r.ChangeID), Operation: r.Operation,
		Comment: r.Comment, RequestID: r.RequestID, ChangeCount: int64(len(r.Changes)),
	}
}

// changeHistoryQueryFrom reads the shared change history query parameters.
func changeHistoryQueryFrom(c *echo.Context, withRecord bool) (ChangeHistoryQuery, error) {
	q := c.Request().URL.Query()
	hq := ChangeHistoryQuery{
		SortOrder: q.Get("sortorder"), NextToken: q.Get("nexttoken"), MaxResults: queryInt(q, "maxresults"),
		StartAfterID: q.Get("startafterchangeid"),
	}

	if withRecord {
		hq.RecordName, hq.RecordType = q.Get("recordname"), q.Get("recordtype")
	}

	var err error
	if hq.SubmittedAfter, err = parseISOTimeParam(q.Get("submittedafter")); err != nil {
		return hq, errInvalidTimestamp("SubmittedAfter")
	}

	if hq.SubmittedBefore, err = parseISOTimeParam(q.Get("submittedbefore")); err != nil {
		return hq, errInvalidTimestamp("SubmittedBefore")
	}

	return hq, nil
}

func errInvalidTimestamp(name string) error {
	return &invalidInputError{msg: name + " must be an ISO 8601 timestamp with a UTC offset"}
}

type invalidInputError struct{ msg string }

func (e *invalidInputError) Error() string { return ErrInvalidInput.Error() + ": " + e.msg }
func (e *invalidInputError) Unwrap() error { return ErrInvalidInput }

func (h *Handler) listHostedZoneChangeBatches(c *echo.Context, path string) error {
	hq, err := changeHistoryQueryFrom(c, false)
	if err != nil {
		return handleBackendError(c, err)
	}

	batches, next, err := h.Backend.ListHostedZoneChangeBatches(zoneIDBetween(path), hq)
	if err != nil {
		return handleBackendError(c, err)
	}

	resp := xmlListChangeBatchesResponse{Xmlns: route53Namespace, NextToken: next}
	for _, b := range batches {
		resp.ChangeBatchSummaries = append(resp.ChangeBatchSummaries, toXMLChangeBatchSummary(b))
	}

	return writeXML(c, http.StatusOK, resp)
}

func (h *Handler) getHostedZoneChangeBatch(c *echo.Context, path string) error {
	zoneID, changeID, _ := strings.Cut(strings.TrimPrefix(path, route53HZPrefix), route53ChangeBatchesInfix)

	rec, err := h.Backend.GetHostedZoneChangeBatch(zoneID, changeID)
	if err != nil {
		return handleBackendError(c, err)
	}

	resp := xmlGetChangeBatchResponse{
		Xmlns:              route53Namespace,
		ChangeBatchSummary: toXMLChangeBatchSummary(*rec),
		ChangeBatch:        xmlHistoryChangeBatch{Comment: rec.Comment},
	}

	for _, ch := range rec.Changes {
		resp.ChangeBatch.Changes = append(resp.ChangeBatch.Changes, xmlHistoryChange{
			Action: string(ch.Action), ResourceRecordSet: toXMLResourceRecordSet(ch.ResourceRecordSet),
		})
	}

	return writeXML(c, http.StatusOK, resp)
}

func (h *Handler) listResourceRecordSetChanges(c *echo.Context, path string) error {
	hq, err := changeHistoryQueryFrom(c, true)
	if err != nil {
		return handleBackendError(c, err)
	}

	entries, next, err := h.Backend.ListResourceRecordSetChanges(zoneIDBetween(path), hq)
	if err != nil {
		return handleBackendError(c, err)
	}

	resp := xmlListRecordSetChangesResponse{Xmlns: route53Namespace, NextToken: next}
	for _, e := range entries {
		resp.ResourceRecordSetChanges = append(resp.ResourceRecordSetChanges, xmlRecordSetChange{
			SubmittedAt:       e.SubmittedAt,
			Action:            string(e.Action),
			ChangeID:          wireChangeID(e.ChangeID),
			Operation:         e.Operation,
			RequestID:         e.RequestID,
			ResourceRecordSet: toXMLResourceRecordSet(e.ResourceRecordSet),
		})
	}

	return writeXML(c, http.StatusOK, resp)
}

func (h *Handler) updateHostedZoneTier(c *echo.Context, path string) error {
	var req xmlUpdateHostedZoneTierRequest
	if !readXMLBody(c, &req) {
		return nil
	}

	if err := h.Backend.UpdateHostedZoneTier(zoneIDBetween(path), req.HostedZoneTier, req.DryRun); err != nil {
		return handleBackendError(c, err)
	}

	return writeXML(c, http.StatusOK, xmlUpdateHostedZoneTierResponse{Xmlns: route53Namespace})
}
