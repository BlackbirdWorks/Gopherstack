package networkmanager

import (
	"context"
	"net/http"

	"github.com/blackbirdworks/gopherstack/pkgs/tags"
)

const (
	segNetworkScopes = "network-scopes"
	segPrincipals    = "principals"
)

type networkScopeWire struct {
	CreatedAt           *float64 `json:"CreatedAt,omitempty"`
	AccessMode          string   `json:"AccessMode,omitempty"`
	Name                string   `json:"Name,omitempty"`
	NetworkScopeArn     string   `json:"NetworkScopeArn,omitempty"`
	NetworkScopeID      string   `json:"NetworkScopeId,omitempty"`
	State               string   `json:"State,omitempty"`
	NetworkScopeRegions []string `json:"NetworkScopeRegions,omitempty"`
}

type networkScopeSummaryWire struct {
	CreatedAt       *float64 `json:"CreatedAt,omitempty"`
	AccessMode      string   `json:"AccessMode,omitempty"`
	Name            string   `json:"Name,omitempty"`
	NetworkScopeArn string   `json:"NetworkScopeArn,omitempty"`
	NetworkScopeID  string   `json:"NetworkScopeId,omitempty"`
	State           string   `json:"State,omitempty"`
}

type networkScopeEnvelope struct {
	NetworkScope *networkScopeWire `json:"NetworkScope,omitempty"`
}

type listNetworkScopesResponse struct {
	NextToken     string                    `json:"NextToken,omitempty"`
	NetworkScopes []networkScopeSummaryWire `json:"NetworkScopes"`
}

type createNetworkScopeReq struct {
	ClientToken         string    `json:"ClientToken,omitempty"`
	AccessMode          string    `json:"AccessMode"`
	Name                string    `json:"Name"`
	NetworkScopeRegions []string  `json:"NetworkScopeRegions"`
	Tags                []tags.KV `json:"Tags,omitempty"`
}

type updateNetworkScopeReq struct {
	Name                *string  `json:"Name,omitempty"`
	NetworkScopeRegions []string `json:"NetworkScopeRegions,omitempty"`
}

type associateNetworkScopePrincipalReq struct {
	Principal string `json:"Principal"`
}

type networkScopePrincipalWire struct {
	NetworkScopeID   string   `json:"NetworkScopeId,omitempty"`
	Principal        string   `json:"Principal,omitempty"`
	State            string   `json:"State,omitempty"`
	PrincipalRegions []string `json:"PrincipalRegions,omitempty"`
}

type listNetworkScopePrincipalsResponse struct {
	NextToken              string                      `json:"NextToken,omitempty"`
	NetworkScopePrincipals []networkScopePrincipalWire `json:"NetworkScopePrincipals"`
}

func toNetworkScopeWire(s *NetworkScope) *networkScopeWire {
	return &networkScopeWire{
		CreatedAt:           epochPtr(s.CreatedAt),
		AccessMode:          s.AccessMode,
		Name:                s.Name,
		NetworkScopeArn:     s.ScopeArn,
		NetworkScopeID:      s.ScopeID,
		State:               s.State,
		NetworkScopeRegions: append([]string{}, s.Regions...),
	}
}

func toNetworkScopePrincipalWire(p *NetworkScopePrincipal) networkScopePrincipalWire {
	return networkScopePrincipalWire{
		NetworkScopeID: p.ScopeID, Principal: p.Principal, State: p.State, PrincipalRegions: p.Regions,
	}
}

func (h *Handler) networkScopeRoutes() []route {
	const idParam = ":NetworkScopeId"

	return []route{
		{
			method:  http.MethodPost,
			pattern: []string{segNetworkScopes},
			op:      "CreateNetworkScope",
			fn:      h.dispatchCreateNetworkScope,
		},
		{
			method:  http.MethodGet,
			pattern: []string{segNetworkScopes, idParam},
			op:      "GetNetworkScope",
			fn:      h.dispatchGetNetworkScope,
		},
		{
			method:  http.MethodGet,
			pattern: []string{segNetworkScopes},
			op:      "ListNetworkScopes",
			fn:      h.dispatchListNetworkScopes,
		},
		{
			method: http.MethodPatch, pattern: []string{segNetworkScopes, idParam}, op: "UpdateNetworkScope",
			fn: h.dispatchUpdateNetworkScope,
		},
		{
			method: http.MethodDelete, pattern: []string{segNetworkScopes, idParam}, op: "DeleteNetworkScope",
			fn: h.dispatchDeleteNetworkScope,
		},
		{
			method: http.MethodPost, pattern: []string{segNetworkScopes, idParam, segPrincipals},
			op: "AssociateNetworkScopePrincipal", fn: h.dispatchAssociateNetworkScopePrincipal,
		},
		{
			method: http.MethodDelete, pattern: []string{segNetworkScopes, idParam, segPrincipals, ":Principal"},
			op: "DisassociateNetworkScopePrincipal", fn: h.dispatchDisassociateNetworkScopePrincipal,
		},
		{
			method: http.MethodGet, pattern: []string{segNetworkScopes, idParam, segPrincipals},
			op: "ListNetworkScopePrincipals", fn: h.dispatchListNetworkScopePrincipals,
		},
	}
}

func (h *Handler) dispatchCreateNetworkScope(
	_ context.Context,
	_ *http.Request,
	_ routeParams,
	body []byte,
) ([]byte, error) {
	var req createNetworkScopeReq
	if err := decodeJSONBody(body, &req); err != nil {
		return nil, err
	}

	token := req.ClientToken
	req.ClientToken = ""

	s, err := replayCreate(h, opCreateNetworkScope, resourceNetworkScope, token, req,
		func(s *NetworkScope) string { return s.ScopeID }, h.Backend.GetNetworkScope,
		func() (*NetworkScope, error) {
			return h.Backend.CreateNetworkScope(
				req.Name,
				req.AccessMode,
				req.NetworkScopeRegions,
				tags.MapFromKV(req.Tags),
			)
		})
	if err != nil {
		return nil, err
	}

	return marshalResponse(networkScopeEnvelope{NetworkScope: toNetworkScopeWire(s)})
}

func (h *Handler) dispatchGetNetworkScope(
	_ context.Context,
	_ *http.Request,
	params routeParams,
	_ []byte,
) ([]byte, error) {
	s, err := h.Backend.GetNetworkScope(params["NetworkScopeId"])
	if err != nil {
		return nil, err
	}

	return marshalResponse(networkScopeEnvelope{NetworkScope: toNetworkScopeWire(s)})
}

func (h *Handler) dispatchListNetworkScopes(
	_ context.Context,
	r *http.Request,
	_ routeParams,
	_ []byte,
) ([]byte, error) {
	q := r.URL.Query()
	p := h.Backend.ListNetworkScopes(queryNextToken(q), queryMaxResults(q))

	out := make([]networkScopeSummaryWire, len(p.Data))

	for i, s := range p.Data {
		out[i] = networkScopeSummaryWire{
			CreatedAt: epochPtr(s.CreatedAt), AccessMode: s.AccessMode, Name: s.Name,
			NetworkScopeArn: s.ScopeArn, NetworkScopeID: s.ScopeID, State: s.State,
		}
	}

	return marshalResponse(listNetworkScopesResponse{NetworkScopes: out, NextToken: p.Next})
}

func (h *Handler) dispatchUpdateNetworkScope(
	_ context.Context,
	_ *http.Request,
	params routeParams,
	body []byte,
) ([]byte, error) {
	var req updateNetworkScopeReq
	if err := decodeJSONBody(body, &req); err != nil {
		return nil, err
	}

	s, err := h.Backend.UpdateNetworkScope(params["NetworkScopeId"], req.Name, req.NetworkScopeRegions)
	if err != nil {
		return nil, err
	}

	return marshalResponse(networkScopeEnvelope{NetworkScope: toNetworkScopeWire(s)})
}

func (h *Handler) dispatchDeleteNetworkScope(
	_ context.Context,
	_ *http.Request,
	params routeParams,
	_ []byte,
) ([]byte, error) {
	s, err := h.Backend.DeleteNetworkScope(params["NetworkScopeId"])
	if err != nil {
		return nil, err
	}

	return marshalResponse(networkScopeEnvelope{NetworkScope: toNetworkScopeWire(s)})
}

func (h *Handler) dispatchAssociateNetworkScopePrincipal(
	_ context.Context, _ *http.Request, params routeParams, body []byte,
) ([]byte, error) {
	var req associateNetworkScopePrincipalReq
	if err := decodeJSONBody(body, &req); err != nil {
		return nil, err
	}

	p, err := h.Backend.AssociateNetworkScopePrincipal(params["NetworkScopeId"], req.Principal)
	if err != nil {
		return nil, err
	}

	return marshalResponse(toNetworkScopePrincipalWire(p))
}

func (h *Handler) dispatchDisassociateNetworkScopePrincipal(
	_ context.Context, _ *http.Request, params routeParams, _ []byte,
) ([]byte, error) {
	p, err := h.Backend.DisassociateNetworkScopePrincipal(params["NetworkScopeId"], params["Principal"])
	if err != nil {
		return nil, err
	}

	w := toNetworkScopePrincipalWire(p)
	w.PrincipalRegions = nil

	return marshalResponse(w)
}

func (h *Handler) dispatchListNetworkScopePrincipals(
	_ context.Context, r *http.Request, params routeParams, _ []byte,
) ([]byte, error) {
	q := r.URL.Query()

	p, err := h.Backend.ListNetworkScopePrincipals(
		params["NetworkScopeId"],
		q[segPrincipals],
		queryNextToken(q),
		queryMaxResults(q),
	)
	if err != nil {
		return nil, err
	}

	out := make([]networkScopePrincipalWire, len(p.Data))
	for i, v := range p.Data {
		out[i] = toNetworkScopePrincipalWire(v)
	}

	return marshalResponse(listNetworkScopePrincipalsResponse{NetworkScopePrincipals: out, NextToken: p.Next})
}
