package route53

import (
	"encoding/xml"
	"net/http"

	"github.com/labstack/echo/v5"
)

type xmlProtectionConfig struct {
	RecordName string `xml:"RecordName"`
	RecordType string `xml:"RecordType"`
	Comment    string `xml:"Comment,omitempty"`
}

type xmlProtectionKey struct {
	RecordName string `xml:"RecordName"`
	RecordType string `xml:"RecordType"`
}

type xmlCreateProtectionsRequest struct {
	XMLName     xml.Name              `xml:"CreateResourceRecordSetProtectionsRequest"`
	Protections []xmlProtectionConfig `xml:"Protections>ResourceRecordSetProtectionConfig"`
}

type xmlDeleteProtectionsRequest struct {
	XMLName     xml.Name           `xml:"DeleteResourceRecordSetProtectionsRequest"`
	Protections []xmlProtectionKey `xml:"Protections>ResourceRecordSetProtectionKey"`
}

type xmlCreateProtectionsResponse struct {
	XMLName xml.Name `xml:"CreateResourceRecordSetProtectionsResponse"`
	Xmlns   string   `xml:"xmlns,attr"`
}

type xmlDeleteProtectionsResponse struct {
	XMLName xml.Name `xml:"DeleteResourceRecordSetProtectionsResponse"`
	Xmlns   string   `xml:"xmlns,attr"`
}

type xmlRecordSetProtection struct {
	RecordName string `xml:"RecordName"`
	RecordType string `xml:"RecordType"`
	Comment    string `xml:"Comment,omitempty"`
}

type xmlListProtectionsResponse struct {
	XMLName     xml.Name                 `xml:"ListResourceRecordSetProtectionsResponse"`
	Xmlns       string                   `xml:"xmlns,attr"`
	NextToken   string                   `xml:"NextToken,omitempty"`
	Protections []xmlRecordSetProtection `xml:"ResourceRecordSetProtections>ResourceRecordSetProtection"`
}

func (h *Handler) createRecordSetProtections(c *echo.Context, path string) error {
	var req xmlCreateProtectionsRequest
	if !readXMLBody(c, &req) {
		return nil
	}

	entries := make([]ProtectionEntry, len(req.Protections))
	for i, p := range req.Protections {
		entries[i] = ProtectionEntry(p)
	}

	if err := h.Backend.CreateResourceRecordSetProtections(zoneIDBetween(path), entries); err != nil {
		return handleNewFamilyError(c, err)
	}

	return writeXML(c, http.StatusOK, xmlCreateProtectionsResponse{Xmlns: route53Namespace})
}

func (h *Handler) deleteRecordSetProtections(c *echo.Context, path string) error {
	var req xmlDeleteProtectionsRequest
	if !readXMLBody(c, &req) {
		return nil
	}

	keys := make([]ProtectionEntry, len(req.Protections))
	for i, p := range req.Protections {
		keys[i] = ProtectionEntry{RecordName: p.RecordName, RecordType: p.RecordType}
	}

	if err := h.Backend.DeleteResourceRecordSetProtections(zoneIDBetween(path), keys); err != nil {
		return handleNewFamilyError(c, err)
	}

	return writeXML(c, http.StatusOK, xmlDeleteProtectionsResponse{Xmlns: route53Namespace})
}

func (h *Handler) listRecordSetProtections(c *echo.Context, path string) error {
	q := c.Request().URL.Query()

	p, err := h.Backend.ListResourceRecordSetProtections(
		zoneIDBetween(path), q.Get("name"), q.Get("type"), q.Get("nexttoken"), queryInt(q, "maxresults"))
	if err != nil {
		return handleBackendError(c, err)
	}

	resp := xmlListProtectionsResponse{Xmlns: route53Namespace, NextToken: p.Next}
	for _, pr := range p.Data {
		resp.Protections = append(resp.Protections, xmlRecordSetProtection{
			RecordName: pr.RecordName, RecordType: pr.RecordType, Comment: pr.Comment,
		})
	}

	return writeXML(c, http.StatusOK, resp)
}
