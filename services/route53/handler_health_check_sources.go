package route53

import (
	"encoding/xml"
	"net/http"
	"strconv"
	"strings"

	"github.com/labstack/echo/v5"
)

type xmlSubnetConfiguration struct {
	AvailabilityZoneID  string   `xml:"AvailabilityZoneId,omitempty"`
	SubnetID            string   `xml:"SubnetId"`
	SecurityGroupIDList []string `xml:"SecurityGroupIdList>SecurityGroupId"`
}

type xmlHealthCheckSourceConfig struct {
	VpcID                   string                   `xml:"VpcId"`
	SubnetConfigurationList []xmlSubnetConfiguration `xml:"SubnetConfigurationList>SubnetConfiguration"`
}

type xmlHealthCheckSource struct {
	XMLName                 xml.Name                   `xml:"HealthCheckSource"`
	HealthCheckSourceID     string                     `xml:"HealthCheckSourceId"`
	HealthCheckSourceStatus string                     `xml:"HealthCheckSourceStatus"`
	HealthCheckSourceConfig xmlHealthCheckSourceConfig `xml:"HealthCheckSourceConfig"`
}

type xmlCreateHealthCheckSourceRequest struct {
	XMLName                 xml.Name                   `xml:"CreateHealthCheckSourceRequest"`
	CallerReference         string                     `xml:"CallerReference"`
	HealthCheckSourceConfig xmlHealthCheckSourceConfig `xml:"HealthCheckSourceConfig"`
	Tags                    []r53Tag                   `xml:"Tags>Tag"`
}

type xmlCreateHealthCheckSourceResponse struct {
	XMLName                 xml.Name `xml:"CreateHealthCheckSourceResponse"`
	Xmlns                   string   `xml:"xmlns,attr"`
	HealthCheckSourceID     string   `xml:"HealthCheckSourceId"`
	HealthCheckSourceStatus string   `xml:"HealthCheckSourceStatus"`
}

type xmlDeleteHealthCheckSourceResponse struct {
	XMLName                 xml.Name `xml:"DeleteHealthCheckSourceResponse"`
	Xmlns                   string   `xml:"xmlns,attr"`
	HealthCheckSourceID     string   `xml:"HealthCheckSourceId"`
	HealthCheckSourceStatus string   `xml:"HealthCheckSourceStatus"`
}

type xmlGetHealthCheckSourceResponse struct {
	XMLName           xml.Name             `xml:"GetHealthCheckSourceResponse"`
	Xmlns             string               `xml:"xmlns,attr"`
	HealthCheckSource xmlHealthCheckSource `xml:"HealthCheckSource"`
}

type xmlListHealthCheckSourcesResponse struct {
	XMLName            xml.Name               `xml:"ListHealthCheckSourcesResponse"`
	Xmlns              string                 `xml:"xmlns,attr"`
	NextToken          string                 `xml:"NextToken,omitempty"`
	HealthCheckSources []xmlHealthCheckSource `xml:"HealthCheckSources>HealthCheckSource"`
}

type xmlListHealthChecksBySourceResponse struct {
	XMLName      xml.Name         `xml:"ListHealthChecksBySourceResponse"`
	Xmlns        string           `xml:"xmlns,attr"`
	Marker       string           `xml:"Marker"`
	NextMarker   string           `xml:"NextMarker,omitempty"`
	MaxItems     string           `xml:"MaxItems"`
	HealthChecks []xmlHealthCheck `xml:"HealthChecks>HealthCheck"`
	IsTruncated  bool             `xml:"IsTruncated"`
}

func toXMLHealthCheckSource(v HealthCheckSourceView) xmlHealthCheckSource {
	out := xmlHealthCheckSource{
		HealthCheckSourceID:     v.ID,
		HealthCheckSourceStatus: v.Status,
		HealthCheckSourceConfig: xmlHealthCheckSourceConfig{VpcID: v.Config.VpcID},
	}

	for _, sn := range v.Config.SubnetConfigurationList {
		out.HealthCheckSourceConfig.SubnetConfigurationList = append(
			out.HealthCheckSourceConfig.SubnetConfigurationList,
			xmlSubnetConfiguration(sn))
	}

	return out
}

func (h *Handler) createHealthCheckSource(c *echo.Context, _ string) error {
	var req xmlCreateHealthCheckSourceRequest
	if !readXMLBody(c, &req) {
		return nil
	}

	cfg := HealthCheckSourceConfig{VpcID: req.HealthCheckSourceConfig.VpcID}
	for _, sn := range req.HealthCheckSourceConfig.SubnetConfigurationList {
		cfg.SubnetConfigurationList = append(cfg.SubnetConfigurationList, SubnetConfiguration(sn))
	}

	tags := make(map[string]string, len(req.Tags))
	for _, t := range req.Tags {
		tags[t.Key] = t.Value
	}

	src, err := h.Backend.CreateHealthCheckSource(req.CallerReference, cfg, tags)
	if err != nil {
		return handleBackendError(c, err)
	}

	c.Response().Header().Set("Location", route53HealthCheckSourcePrefix+src.ID)

	return writeXML(c, http.StatusCreated, xmlCreateHealthCheckSourceResponse{
		Xmlns: route53Namespace, HealthCheckSourceID: src.ID, HealthCheckSourceStatus: src.Status,
	})
}

func (h *Handler) getHealthCheckSource(c *echo.Context, path string) error {
	src, err := h.Backend.GetHealthCheckSource(strings.TrimPrefix(path, route53HealthCheckSourcePrefix))
	if err != nil {
		return handleBackendError(c, err)
	}

	return writeXML(c, http.StatusOK, xmlGetHealthCheckSourceResponse{
		Xmlns: route53Namespace, HealthCheckSource: toXMLHealthCheckSource(src),
	})
}

func (h *Handler) listHealthCheckSources(c *echo.Context, _ string) error {
	q := c.Request().URL.Query()

	p, err := h.Backend.ListHealthCheckSources(q.Get("nexttoken"), queryInt(q, "maxresults"))
	if err != nil {
		return handleBackendError(c, err)
	}

	resp := xmlListHealthCheckSourcesResponse{Xmlns: route53Namespace, NextToken: p.Next}
	for _, src := range p.Data {
		resp.HealthCheckSources = append(resp.HealthCheckSources, toXMLHealthCheckSource(src))
	}

	return writeXML(c, http.StatusOK, resp)
}

func (h *Handler) deleteHealthCheckSource(c *echo.Context, path string) error {
	src, err := h.Backend.DeleteHealthCheckSource(strings.TrimPrefix(path, route53HealthCheckSourcePrefix))
	if err != nil {
		return handleBackendError(c, err)
	}

	return writeXML(c, http.StatusOK, xmlDeleteHealthCheckSourceResponse{
		Xmlns: route53Namespace, HealthCheckSourceID: src.ID, HealthCheckSourceStatus: src.Status,
	})
}

func (h *Handler) listHealthChecksBySource(c *echo.Context, path string) error {
	q := c.Request().URL.Query()
	marker := q.Get("marker")
	maxItems := queryInt(q, "maxitems")

	p, err := h.Backend.ListHealthChecksBySource(
		strings.TrimPrefix(path, route53HealthChecksBySource),
		marker,
		maxItems,
	)
	if err != nil {
		return handleBackendError(c, err)
	}

	hcs := make([]xmlHealthCheck, len(p.Data))
	for i := range p.Data {
		hcs[i] = toXMLHealthCheck(&p.Data[i])
	}

	return writeXML(c, http.StatusOK, xmlListHealthChecksBySourceResponse{
		Xmlns: route53Namespace, Marker: marker, NextMarker: p.Next, IsTruncated: p.Next != "",
		MaxItems: strconv.Itoa(maxItems), HealthChecks: hcs,
	})
}
