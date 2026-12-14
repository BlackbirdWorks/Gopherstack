package networkmanager

import (
	"context"
	"net/http"
	"net/url"
	"strconv"

	"github.com/blackbirdworks/gopherstack/pkgs/tags"
)

const (
	segSseConnects       = "sse-connects"
	paramSseConnectID    = ":SseConnectId"
	segSseTgwAttachments = "sse-connect-tgw-attachments"
)

type sseRegionWire struct {
	PeerHealthStatus string `json:"PeerHealthStatus,omitempty"`
	RegionName       string `json:"RegionName"`
}

type sseAttachmentRegionWire struct {
	RegionName string `json:"RegionName"`
}

type sseConnectWire struct {
	CreatedAt         *float64                  `json:"CreatedAt,omitempty"`
	UpdatedAt         *float64                  `json:"UpdatedAt,omitempty"`
	Description       string                    `json:"Description,omitempty"`
	PartnerLinkStatus string                    `json:"PartnerLinkStatus,omitempty"`
	SseConnectArn     string                    `json:"SseConnectArn,omitempty"`
	SseConnectID      string                    `json:"SseConnectId,omitempty"`
	SseVendor         string                    `json:"SseVendor,omitempty"`
	State             string                    `json:"State,omitempty"`
	AttachmentRegions []sseAttachmentRegionWire `json:"AttachmentRegions"`
	SseRegions        []sseRegionWire           `json:"SseRegions"`
	Tags              []tags.KV                 `json:"Tags,omitempty"`
}

type sseConnectEnvelope struct {
	SseConnect *sseConnectWire `json:"SseConnect,omitempty"`
}

type listSseConnectsResponse struct {
	NextToken   string           `json:"NextToken,omitempty"`
	SseConnects []sseConnectWire `json:"SseConnects"`
}

type createSseConnectReq struct {
	DryRun          *bool     `json:"DryRun,omitempty"`
	ClientToken     string    `json:"ClientToken,omitempty"`
	Description     string    `json:"Description,omitempty"`
	SseLicenseModel string    `json:"SseLicenseModel,omitempty"`
	SseVendor       string    `json:"SseVendor"`
	SseRegions      []string  `json:"SseRegions"`
	Tags            []tags.KV `json:"Tags,omitempty"`
}

type updateSseConnectReq struct {
	DryRun      *bool    `json:"DryRun,omitempty"`
	Description *string  `json:"Description,omitempty"`
	SseRegions  []string `json:"SseRegions,omitempty"`
}

type listSSERegionsResponse struct {
	NextToken string   `json:"NextToken,omitempty"`
	Regions   []string `json:"Regions"`
}

type sseConnectAttachmentWire struct {
	Attachment    *attachmentWire `json:"Attachment,omitempty"`
	SseConnectArn string          `json:"SseConnectArn,omitempty"`
}

type sseConnectAttachmentEnvelope struct {
	SseConnectAttachment *sseConnectAttachmentWire `json:"SseConnectAttachment,omitempty"`
}

type createSseConnectAttachmentReq struct {
	ClientToken   string    `json:"ClientToken,omitempty"`
	CoreNetworkID string    `json:"CoreNetworkId"`
	SseConnectArn string    `json:"SseConnectArn"`
	Tags          []tags.KV `json:"Tags,omitempty"`
}

type sseTgwAttachmentWire struct {
	CreatedAt         *float64  `json:"CreatedAt,omitempty"`
	UpdatedAt         *float64  `json:"UpdatedAt,omitempty"`
	OwnerAccountID    string    `json:"OwnerAccountId,omitempty"`
	SseConnectID      string    `json:"SseConnectId,omitempty"`
	AttachmentArn     string    `json:"SseConnectTransitGatewayAttachmentArn,omitempty"`
	AttachmentID      string    `json:"SseConnectTransitGatewayAttachmentId,omitempty"`
	State             string    `json:"State,omitempty"`
	TransitGatewayArn string    `json:"TransitGatewayArn,omitempty"`
	Tags              []tags.KV `json:"Tags,omitempty"`
}

type sseTgwAttachmentEnvelope struct {
	Attachment *sseTgwAttachmentWire `json:"SseConnectTransitGatewayAttachment,omitempty"`
}

type listSseTgwAttachmentsResponse struct {
	NextToken   string                 `json:"NextToken,omitempty"`
	Attachments []sseTgwAttachmentWire `json:"SseConnectTransitGatewayAttachments"`
}

type createSseTgwAttachmentReq struct {
	DryRun            *bool     `json:"DryRun,omitempty"`
	ClientToken       string    `json:"ClientToken,omitempty"`
	SseConnectID      string    `json:"SseConnectId"`
	TransitGatewayArn string    `json:"TransitGatewayArn"`
	Tags              []tags.KV `json:"Tags,omitempty"`
}

type getSseConnectRoutesReq struct {
	DestinationFilters map[string][]string `json:"DestinationFilters,omitempty"`
	RegionName         string              `json:"RegionName"`
	NextToken          string              `json:"NextToken,omitempty"`
	ExactCidrMatches   []string            `json:"ExactCidrMatches,omitempty"`
	MaxResults         int                 `json:"MaxResults,omitempty"`
}

type sseCoreDestWire struct {
	AttachmentID string `json:"SseConnectCoreNetworkAttachmentId,omitempty"`
}

type sseSseDestWire struct {
	SseRegion    string `json:"SseRegion,omitempty"`
	SseRouteType string `json:"SseRouteType,omitempty"`
	SseVendor    string `json:"SseVendor,omitempty"`
}

type sseTgwDestWire struct {
	AttachmentID string `json:"SseConnectTransitGatewayAttachmentId,omitempty"`
}

type sseRouteDestinationWire struct {
	CoreNetworkDestination    *sseCoreDestWire `json:"CoreNetworkDestination,omitempty"`
	SseDestination            *sseSseDestWire  `json:"SseDestination,omitempty"`
	TransitGatewayDestination *sseTgwDestWire  `json:"TransitGatewayDestination,omitempty"`
}

type sseRouteWire struct {
	DestinationCidrBlock string                    `json:"DestinationCidrBlock,omitempty"`
	Source               string                    `json:"Source,omitempty"`
	Destinations         []sseRouteDestinationWire `json:"Destinations"`
}

type getSseConnectRoutesResponse struct {
	NextToken string         `json:"NextToken,omitempty"`
	Routes    []sseRouteWire `json:"Routes"`
}

func toSseConnectWire(c *SseConnect) *sseConnectWire {
	health := sseHealthUnhealthy
	if c.State == sseStateAvailable || c.State == sseStateUpdating {
		health = sseHealthHealthy
	}

	regions := make([]sseRegionWire, len(c.SseRegions))
	for i, r := range c.SseRegions {
		regions[i] = sseRegionWire{RegionName: r, PeerHealthStatus: health}
	}

	attached := make([]sseAttachmentRegionWire, len(c.AttachmentRegions))
	for i, r := range c.AttachmentRegions {
		attached[i] = sseAttachmentRegionWire{RegionName: r}
	}

	return &sseConnectWire{
		CreatedAt:         epochPtr(c.CreatedAt),
		UpdatedAt:         epochPtr(c.UpdatedAt),
		Description:       c.Description,
		PartnerLinkStatus: c.PartnerLinkStatus,
		SseConnectArn:     c.SseConnectArn,
		SseConnectID:      c.SseConnectID,
		SseVendor:         c.SseVendor,
		State:             c.State,
		AttachmentRegions: attached,
		SseRegions:        regions,
		Tags:              tagsKV(c.Tags),
	}
}

func toSseTgwAttachmentWire(a *SseConnectTransitGatewayAttachment) *sseTgwAttachmentWire {
	return &sseTgwAttachmentWire{
		CreatedAt:         epochPtr(a.CreatedAt),
		UpdatedAt:         epochPtr(a.UpdatedAt),
		OwnerAccountID:    a.OwnerAccountID,
		SseConnectID:      a.SseConnectID,
		AttachmentArn:     a.AttachmentArn,
		AttachmentID:      a.AttachmentID,
		State:             a.State,
		TransitGatewayArn: a.TransitGatewayArn,
		Tags:              tagsKV(a.Tags),
	}
}

func toSseRouteWire(r SseRoute) sseRouteWire {
	dests := make([]sseRouteDestinationWire, len(r.Destinations))

	for i, d := range r.Destinations {
		switch {
		case d.TgwAttachmentID != "":
			dests[i].TransitGatewayDestination = &sseTgwDestWire{AttachmentID: d.TgwAttachmentID}
		case d.CoreAttachmentID != "":
			dests[i].CoreNetworkDestination = &sseCoreDestWire{AttachmentID: d.CoreAttachmentID}
		default:
			dests[i].SseDestination = &sseSseDestWire{
				SseRegion: d.SseRegion, SseRouteType: d.SseRouteType, SseVendor: d.SseVendor,
			}
		}
	}

	return sseRouteWire{DestinationCidrBlock: r.DestinationCidr, Source: r.Source, Destinations: dests}
}

func boolOf(p *bool) bool { return p != nil && *p }

func queryDryRun(q url.Values) (bool, error) {
	raw := q.Get("dryRun")
	if raw == "" {
		return false, nil
	}

	v, err := strconv.ParseBool(raw)
	if err != nil {
		return false, validationError("dryRun must be true or false")
	}

	return v, nil
}

func (h *Handler) sseConnectRoutes() []route {
	return []route{
		{
			method:  http.MethodPost,
			pattern: []string{segSseConnects},
			op:      "CreateSseConnect",
			fn:      h.dispatchCreateSseConnect,
		},
		{
			method: http.MethodGet, pattern: []string{segSseConnects, paramSseConnectID}, op: "GetSseConnect",
			fn: h.dispatchGetSseConnect,
		},
		{
			method:  http.MethodGet,
			pattern: []string{segSseConnects},
			op:      "ListSseConnects",
			fn:      h.dispatchListSseConnects,
		},
		{
			method: http.MethodPatch, pattern: []string{segSseConnects, paramSseConnectID}, op: "UpdateSseConnect",
			fn: h.dispatchUpdateSseConnect,
		},
		{
			method: http.MethodDelete, pattern: []string{segSseConnects, paramSseConnectID}, op: "DeleteSseConnect",
			fn: h.dispatchDeleteSseConnect,
		},
		{
			method: http.MethodPost, pattern: []string{segSseConnects, paramSseConnectID, "routes"},
			op: "GetSseConnectRoutes", fn: h.dispatchGetSseConnectRoutes,
		},
		{method: http.MethodGet, pattern: []string{"sse-regions"}, op: "ListSSERegions", fn: h.dispatchListSSERegions},
		{
			method: http.MethodPost, pattern: []string{"sse-connect-attachments"}, op: "CreateSseConnectAttachment",
			fn: h.dispatchCreateSseConnectAttachment,
		},
		{
			method: http.MethodGet, pattern: []string{"sse-connect-attachments", paramAttachmentID},
			op: "GetSseConnectAttachment", fn: h.dispatchGetSseConnectAttachment,
		},
		{
			method: http.MethodPost, pattern: []string{segSseTgwAttachments},
			op: "CreateSseConnectTransitGatewayAttachment", fn: h.dispatchCreateSseTgwAttachment,
		},
		{
			method:  http.MethodGet,
			pattern: []string{segSseTgwAttachments, ":SseConnectTransitGatewayAttachmentId"},
			op:      "GetSseConnectTransitGatewayAttachment",
			fn:      h.dispatchGetSseTgwAttachment,
		},
		{
			method: http.MethodGet, pattern: []string{segSseTgwAttachments},
			op: "ListSseConnectTransitGatewayAttachments", fn: h.dispatchListSseTgwAttachments,
		},
		{
			method:  http.MethodDelete,
			pattern: []string{segSseTgwAttachments, ":SseConnectTransitGatewayAttachmentId"},
			op:      "DeleteSseConnectTransitGatewayAttachment",
			fn:      h.dispatchDeleteSseTgwAttachment,
		},
	}
}

func (h *Handler) dispatchCreateSseConnect(
	_ context.Context,
	_ *http.Request,
	_ routeParams,
	body []byte,
) ([]byte, error) {
	var req createSseConnectReq
	if err := decodeJSONBody(body, &req); err != nil {
		return nil, err
	}

	token := req.ClientToken
	req.ClientToken = ""

	c, err := replayCreate(h, opCreateSseConnect, resourceSseConnect, token, req,
		func(c *SseConnect) string { return c.SseConnectID }, h.Backend.GetSseConnect,
		func() (*SseConnect, error) {
			return h.Backend.CreateSseConnect(req.SseVendor, req.Description, req.SseLicenseModel,
				req.SseRegions, boolOf(req.DryRun), tags.MapFromKV(req.Tags))
		})
	if err != nil {
		return nil, err
	}

	return marshalResponse(sseConnectEnvelope{SseConnect: toSseConnectWire(c)})
}

func (h *Handler) dispatchGetSseConnect(
	_ context.Context,
	_ *http.Request,
	params routeParams,
	_ []byte,
) ([]byte, error) {
	c, err := h.Backend.GetSseConnect(params["SseConnectId"])
	if err != nil {
		return nil, err
	}

	return marshalResponse(sseConnectEnvelope{SseConnect: toSseConnectWire(c)})
}

func (h *Handler) dispatchListSseConnects(_ context.Context, r *http.Request, _ routeParams, _ []byte) ([]byte, error) {
	q := r.URL.Query()
	p := h.Backend.ListSseConnects(queryNextToken(q), queryMaxResults(q))

	out := make([]sseConnectWire, len(p.Data))
	for i, c := range p.Data {
		out[i] = *toSseConnectWire(c)
	}

	return marshalResponse(listSseConnectsResponse{SseConnects: out, NextToken: p.Next})
}

func (h *Handler) dispatchUpdateSseConnect(
	_ context.Context,
	_ *http.Request,
	params routeParams,
	body []byte,
) ([]byte, error) {
	var req updateSseConnectReq
	if err := decodeJSONBody(body, &req); err != nil {
		return nil, err
	}

	c, err := h.Backend.UpdateSseConnect(params["SseConnectId"], req.Description, req.SseRegions, boolOf(req.DryRun))
	if err != nil {
		return nil, err
	}

	return marshalResponse(sseConnectEnvelope{SseConnect: toSseConnectWire(c)})
}

func (h *Handler) dispatchDeleteSseConnect(
	_ context.Context,
	r *http.Request,
	params routeParams,
	_ []byte,
) ([]byte, error) {
	dryRun, err := queryDryRun(r.URL.Query())
	if err != nil {
		return nil, err
	}

	c, err := h.Backend.DeleteSseConnect(params["SseConnectId"], dryRun)
	if err != nil {
		return nil, err
	}

	return marshalResponse(sseConnectEnvelope{SseConnect: toSseConnectWire(c)})
}

func (h *Handler) dispatchGetSseConnectRoutes(
	_ context.Context,
	_ *http.Request,
	params routeParams,
	body []byte,
) ([]byte, error) {
	var req getSseConnectRoutesReq
	if err := decodeJSONBody(body, &req); err != nil {
		return nil, err
	}

	limit, err := bodyLimit(req.MaxResults)
	if err != nil {
		return nil, err
	}

	p, err := h.Backend.GetSseConnectRoutes(
		params["SseConnectId"], req.RegionName, req.DestinationFilters, req.ExactCidrMatches, req.NextToken, limit)
	if err != nil {
		return nil, err
	}

	out := make([]sseRouteWire, len(p.Data))
	for i, rt := range p.Data {
		out[i] = toSseRouteWire(rt)
	}

	return marshalResponse(getSseConnectRoutesResponse{Routes: out, NextToken: p.Next})
}

func (h *Handler) dispatchListSSERegions(_ context.Context, r *http.Request, _ routeParams, _ []byte) ([]byte, error) {
	q := r.URL.Query()

	p, err := h.Backend.ListSSERegions(q.Get("sseVendor"), queryNextToken(q), queryMaxResults(q))
	if err != nil {
		return nil, err
	}

	return marshalResponse(listSSERegionsResponse{Regions: append([]string{}, p.Data...), NextToken: p.Next})
}

func (h *Handler) dispatchCreateSseConnectAttachment(
	_ context.Context,
	_ *http.Request,
	_ routeParams,
	body []byte,
) ([]byte, error) {
	var req createSseConnectAttachmentReq
	if err := decodeJSONBody(body, &req); err != nil {
		return nil, err
	}

	token := req.ClientToken
	req.ClientToken = ""

	a, err := replayCreate(h, opCreateSseConnectAttachment, resourceAttachment, token, req,
		func(a *Attachment) string { return a.AttachmentID }, h.Backend.GetSseConnectAttachment,
		func() (*Attachment, error) {
			return h.Backend.CreateSseConnectAttachment(req.CoreNetworkID, req.SseConnectArn, tags.MapFromKV(req.Tags))
		})
	if err != nil {
		return nil, err
	}

	return marshalResponse(sseConnectAttachmentEnvelope{SseConnectAttachment: toSseConnectAttachmentWire(a)})
}

func toSseConnectAttachmentWire(a *Attachment) *sseConnectAttachmentWire {
	return &sseConnectAttachmentWire{Attachment: toAttachmentWire(a), SseConnectArn: a.SseConnectArn}
}

func (h *Handler) dispatchGetSseConnectAttachment(
	_ context.Context,
	_ *http.Request,
	params routeParams,
	_ []byte,
) ([]byte, error) {
	a, err := h.Backend.GetSseConnectAttachment(params["AttachmentId"])
	if err != nil {
		return nil, err
	}

	return marshalResponse(sseConnectAttachmentEnvelope{SseConnectAttachment: toSseConnectAttachmentWire(a)})
}

func (h *Handler) dispatchCreateSseTgwAttachment(
	_ context.Context,
	_ *http.Request,
	_ routeParams,
	body []byte,
) ([]byte, error) {
	var req createSseTgwAttachmentReq
	if err := decodeJSONBody(body, &req); err != nil {
		return nil, err
	}

	token := req.ClientToken
	req.ClientToken = ""

	a, err := replayCreate(h, opCreateSseConnectTransitGatewayAttachment, resourceSseTgwAtt, token, req,
		func(a *SseConnectTransitGatewayAttachment) string { return a.AttachmentID },
		h.Backend.GetSseConnectTransitGatewayAttachment,
		func() (*SseConnectTransitGatewayAttachment, error) {
			return h.Backend.CreateSseConnectTransitGatewayAttachment(
				req.SseConnectID, req.TransitGatewayArn, boolOf(req.DryRun), tags.MapFromKV(req.Tags))
		})
	if err != nil {
		return nil, err
	}

	return marshalResponse(sseTgwAttachmentEnvelope{Attachment: toSseTgwAttachmentWire(a)})
}

func (h *Handler) dispatchGetSseTgwAttachment(
	_ context.Context,
	_ *http.Request,
	params routeParams,
	_ []byte,
) ([]byte, error) {
	a, err := h.Backend.GetSseConnectTransitGatewayAttachment(params["SseConnectTransitGatewayAttachmentId"])
	if err != nil {
		return nil, err
	}

	return marshalResponse(sseTgwAttachmentEnvelope{Attachment: toSseTgwAttachmentWire(a)})
}

func (h *Handler) dispatchListSseTgwAttachments(
	_ context.Context,
	r *http.Request,
	_ routeParams,
	_ []byte,
) ([]byte, error) {
	q := r.URL.Query()
	p := h.Backend.ListSseConnectTransitGatewayAttachments(q.Get("sseConnectId"), queryNextToken(q), queryMaxResults(q))

	out := make([]sseTgwAttachmentWire, len(p.Data))
	for i, a := range p.Data {
		out[i] = *toSseTgwAttachmentWire(a)
	}

	return marshalResponse(listSseTgwAttachmentsResponse{Attachments: out, NextToken: p.Next})
}

func (h *Handler) dispatchDeleteSseTgwAttachment(
	_ context.Context,
	r *http.Request,
	params routeParams,
	_ []byte,
) ([]byte, error) {
	dryRun, err := queryDryRun(r.URL.Query())
	if err != nil {
		return nil, err
	}

	a, err := h.Backend.DeleteSseConnectTransitGatewayAttachment(params["SseConnectTransitGatewayAttachmentId"], dryRun)
	if err != nil {
		return nil, err
	}

	return marshalResponse(sseTgwAttachmentEnvelope{Attachment: toSseTgwAttachmentWire(a)})
}
