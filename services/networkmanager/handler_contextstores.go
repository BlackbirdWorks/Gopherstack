package networkmanager

import (
	"context"
	"net/http"

	"github.com/blackbirdworks/gopherstack/pkgs/tags"
)

const (
	segContextStores = "context-stores"
	segAssociations  = "associations"
)

type contextStoreWire struct {
	CreatedAt       *float64  `json:"CreatedAt,omitempty"`
	ContextStoreArn string    `json:"ContextStoreArn,omitempty"`
	ContextStoreID  string    `json:"ContextStoreId,omitempty"`
	Description     string    `json:"Description,omitempty"`
	GlobalNetworkID string    `json:"GlobalNetworkId,omitempty"`
	State           string    `json:"State,omitempty"`
	Tags            []tags.KV `json:"Tags,omitempty"`
}

type contextStoreEnvelope struct {
	ContextStore *contextStoreWire `json:"ContextStore,omitempty"`
}

type listContextStoresResponse struct {
	NextToken     string             `json:"NextToken,omitempty"`
	ContextStores []contextStoreWire `json:"ContextStores"`
}

type createContextStoreReq struct {
	ClientToken string    `json:"ClientToken,omitempty"`
	Description string    `json:"Description,omitempty"`
	Tags        []tags.KV `json:"Tags,omitempty"`
}

type updateContextStoreReq struct {
	Description *string `json:"Description,omitempty"`
}

type associateContextStoreReq struct {
	TransitGatewayArn string `json:"TransitGatewayArn"`
}

type contextStoreAssociationWire struct {
	CreatedAt         *float64 `json:"CreatedAt,omitempty"`
	ContextStoreID    string   `json:"ContextStoreId,omitempty"`
	State             string   `json:"State,omitempty"`
	TransitGatewayArn string   `json:"TransitGatewayArn,omitempty"`
}

type contextStoreAssociationEnvelope struct {
	ContextStoreAssociation *contextStoreAssociationWire `json:"ContextStoreAssociation,omitempty"`
}

type listContextStoreAssociationsResponse struct {
	NextToken                string                        `json:"NextToken,omitempty"`
	ContextStoreAssociations []contextStoreAssociationWire `json:"ContextStoreAssociations"`
}

func toContextStoreWire(c *ContextStore) *contextStoreWire {
	return &contextStoreWire{
		CreatedAt:       epochPtr(c.CreatedAt),
		ContextStoreArn: c.ContextStoreArn,
		ContextStoreID:  c.ContextStoreID,
		Description:     c.Description,
		GlobalNetworkID: c.GlobalNetworkID,
		State:           c.State,
		Tags:            tagsKV(c.Tags),
	}
}

func toContextStoreAssociationWire(a *ContextStoreAssociation) *contextStoreAssociationWire {
	return &contextStoreAssociationWire{
		CreatedAt: epochPtr(a.CreatedAt), ContextStoreID: a.ContextStoreID, State: a.State,
		TransitGatewayArn: a.TransitGatewayArn,
	}
}

func (h *Handler) contextStoreRoutes() []route {
	const idParam = ":ContextStoreId"

	const tgwParam = ":TransitGatewayArn"

	return []route{
		{
			method: http.MethodPost, pattern: []string{"global-networks", paramGlobalNetworkID, segContextStores},
			op: "CreateContextStore", fn: h.dispatchCreateContextStore,
		},
		{
			method:  http.MethodGet,
			pattern: []string{segContextStores, idParam},
			op:      "GetContextStore",
			fn:      h.dispatchGetContextStore,
		},
		{
			method:  http.MethodGet,
			pattern: []string{segContextStores},
			op:      "ListContextStores",
			fn:      h.dispatchListContextStores,
		},
		{
			method: http.MethodPatch, pattern: []string{segContextStores, idParam}, op: "UpdateContextStore",
			fn: h.dispatchUpdateContextStore,
		},
		{
			method: http.MethodDelete, pattern: []string{segContextStores, idParam}, op: "DeleteContextStore",
			fn: h.dispatchDeleteContextStore,
		},
		{
			method: http.MethodPost, pattern: []string{segContextStores, idParam, segAssociations},
			op: "AssociateContextStore", fn: h.dispatchAssociateContextStore,
		},
		{
			method: http.MethodDelete, pattern: []string{segContextStores, idParam, segAssociations, tgwParam},
			op: "DisassociateContextStore", fn: h.dispatchDisassociateContextStore,
		},
		{
			method: http.MethodGet, pattern: []string{segContextStores, idParam, segAssociations, tgwParam},
			op: "GetContextStoreAssociation", fn: h.dispatchGetContextStoreAssociation,
		},
		{
			method: http.MethodGet, pattern: []string{segContextStores, idParam, segAssociations},
			op: "ListContextStoreAssociations", fn: h.dispatchListContextStoreAssociations,
		},
	}
}

func (h *Handler) dispatchCreateContextStore(
	_ context.Context,
	_ *http.Request,
	params routeParams,
	body []byte,
) ([]byte, error) {
	var req createContextStoreReq
	if err := decodeJSONBody(body, &req); err != nil {
		return nil, err
	}

	token := req.ClientToken
	req.ClientToken = ""
	gn := params["GlobalNetworkId"]

	c, err := replayCreate(h, opCreateContextStore, resourceContextStore, token, struct {
		GlobalNetworkID string
		Req             createContextStoreReq
	}{gn, req},
		func(c *ContextStore) string { return c.ContextStoreID }, h.Backend.GetContextStore,
		func() (*ContextStore, error) {
			return h.Backend.CreateContextStore(gn, req.Description, tags.MapFromKV(req.Tags))
		})
	if err != nil {
		return nil, err
	}

	return marshalResponse(contextStoreEnvelope{ContextStore: toContextStoreWire(c)})
}

func (h *Handler) dispatchGetContextStore(
	_ context.Context,
	_ *http.Request,
	params routeParams,
	_ []byte,
) ([]byte, error) {
	c, err := h.Backend.GetContextStore(params["ContextStoreId"])
	if err != nil {
		return nil, err
	}

	return marshalResponse(contextStoreEnvelope{ContextStore: toContextStoreWire(c)})
}

func (h *Handler) dispatchListContextStores(
	_ context.Context,
	r *http.Request,
	_ routeParams,
	_ []byte,
) ([]byte, error) {
	q := r.URL.Query()
	p := h.Backend.ListContextStores(q.Get("globalNetworkId"), queryNextToken(q), queryMaxResults(q))

	out := make([]contextStoreWire, len(p.Data))
	for i, c := range p.Data {
		out[i] = *toContextStoreWire(c)
	}

	return marshalResponse(listContextStoresResponse{ContextStores: out, NextToken: p.Next})
}

func (h *Handler) dispatchUpdateContextStore(
	_ context.Context,
	_ *http.Request,
	params routeParams,
	body []byte,
) ([]byte, error) {
	var req updateContextStoreReq
	if err := decodeJSONBody(body, &req); err != nil {
		return nil, err
	}

	c, err := h.Backend.UpdateContextStore(params["ContextStoreId"], req.Description)
	if err != nil {
		return nil, err
	}

	return marshalResponse(contextStoreEnvelope{ContextStore: toContextStoreWire(c)})
}

func (h *Handler) dispatchDeleteContextStore(
	_ context.Context,
	_ *http.Request,
	params routeParams,
	_ []byte,
) ([]byte, error) {
	c, err := h.Backend.DeleteContextStore(params["ContextStoreId"])
	if err != nil {
		return nil, err
	}

	return marshalResponse(contextStoreEnvelope{ContextStore: toContextStoreWire(c)})
}

func (h *Handler) dispatchAssociateContextStore(
	_ context.Context,
	_ *http.Request,
	params routeParams,
	body []byte,
) ([]byte, error) {
	var req associateContextStoreReq
	if err := decodeJSONBody(body, &req); err != nil {
		return nil, err
	}

	a, err := h.Backend.AssociateContextStore(params["ContextStoreId"], req.TransitGatewayArn)
	if err != nil {
		return nil, err
	}

	return marshalResponse(contextStoreAssociationEnvelope{ContextStoreAssociation: toContextStoreAssociationWire(a)})
}

func (h *Handler) dispatchDisassociateContextStore(
	_ context.Context,
	_ *http.Request,
	params routeParams,
	_ []byte,
) ([]byte, error) {
	a, err := h.Backend.DisassociateContextStore(params["ContextStoreId"], params["TransitGatewayArn"])
	if err != nil {
		return nil, err
	}

	return marshalResponse(contextStoreAssociationEnvelope{ContextStoreAssociation: toContextStoreAssociationWire(a)})
}

func (h *Handler) dispatchGetContextStoreAssociation(
	_ context.Context,
	_ *http.Request,
	params routeParams,
	_ []byte,
) ([]byte, error) {
	a, err := h.Backend.GetContextStoreAssociation(params["ContextStoreId"], params["TransitGatewayArn"])
	if err != nil {
		return nil, err
	}

	return marshalResponse(contextStoreAssociationEnvelope{ContextStoreAssociation: toContextStoreAssociationWire(a)})
}

func (h *Handler) dispatchListContextStoreAssociations(
	_ context.Context, r *http.Request, params routeParams, _ []byte,
) ([]byte, error) {
	q := r.URL.Query()

	p, err := h.Backend.ListContextStoreAssociations(params["ContextStoreId"], queryNextToken(q), queryMaxResults(q))
	if err != nil {
		return nil, err
	}

	out := make([]contextStoreAssociationWire, len(p.Data))
	for i, a := range p.Data {
		out[i] = *toContextStoreAssociationWire(a)
	}

	return marshalResponse(listContextStoreAssociationsResponse{ContextStoreAssociations: out, NextToken: p.Next})
}
