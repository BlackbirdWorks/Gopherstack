package lightsail

import "context"

func (h *Handler) subdomainOps() map[string]opFunc {
	return map[string]opFunc{
		"CheckSubdomainAvailability": h.handleCheckSubdomainAvailability,
		"CreateSubdomain":            h.handleCreateSubdomain,
		"DeleteSubdomain":            h.handleDeleteSubdomain,
		"GetSubdomains":              h.handleGetSubdomains,
		"UpdateSubdomainAssociation": h.handleUpdateSubdomainAssociation,
	}
}

type subdomainResourceWire struct {
	AttachedAt *float64 `json:"attachedAt,omitempty"`
	Arn        string   `json:"arn,omitempty"`
	Name       string   `json:"name,omitempty"`
}

type subdomainWire struct {
	CreatedAt         *float64               `json:"createdAt,omitempty"`
	AttachedResource  *subdomainResourceWire `json:"attachedResource,omitempty"`
	AttachingResource *subdomainResourceWire `json:"attachingResource,omitempty"`
	Location          *resourceLocationWire  `json:"location,omitempty"`
	Arn               string                 `json:"arn,omitempty"`
	Fqdn              string                 `json:"fqdn,omitempty"`
	ParentFqdn        string                 `json:"parentFqdn,omitempty"`
	State             string                 `json:"state,omitempty"`
	SubdomainName     string                 `json:"subdomainName,omitempty"`
	Children          []subdomainWire        `json:"children,omitempty"`
	Tags              []tagWire              `json:"tags,omitempty"`
	Depth             int32                  `json:"depth,omitempty"`
}

func subdomainResourceToWire(r *SubdomainResource) *subdomainResourceWire {
	if r == nil {
		return nil
	}

	return &subdomainResourceWire{Arn: r.Arn, Name: r.Name, AttachedAt: epochPtr(r.AttachedAt)}
}

func (h *Handler) subdomainToWire(s *Subdomain) subdomainWire {
	w := subdomainWire{
		Arn: s.Arn, CreatedAt: epochPtr(s.CreatedAt), Depth: int32(SubdomainDepth(s.Name)), //nolint:gosec // at most 2
		Fqdn: SubdomainFqdn(s.Name), State: s.State, SubdomainName: s.Name, Tags: mapFromTags(s.Tags),
		AttachedResource:  subdomainResourceToWire(s.Attached),
		AttachingResource: subdomainResourceToWire(s.Attaching),
		Location:          locationToWire(s.Location),
	}

	if parent := subdomainParent(s.Name); parent != "" {
		w.ParentFqdn = SubdomainFqdn(parent)
	}

	for _, c := range s.Children {
		w.Children = append(w.Children, h.subdomainToWire(c))
	}

	return w
}

type subdomainNameRequest struct {
	SubdomainName string `json:"subdomainName"`
}

type subdomainResult struct {
	Operation *operationWire `json:"operation,omitempty"`
	Subdomain *subdomainWire `json:"subdomain,omitempty"`
}

func (h *Handler) subdomainResponse(op *Operation, s *Subdomain) ([]byte, error) {
	w := operationToWire(op)
	sw := h.subdomainToWire(s)

	return marshalResponse(subdomainResult{Operation: &w, Subdomain: &sw})
}

type checkSubdomainAvailabilityRequest struct {
	Reserve       *bool  `json:"reserve,omitempty"`
	SubdomainName string `json:"subdomainName"`
}

type checkSubdomainAvailabilityResponse struct {
	ReservationExpiresAt *float64 `json:"reservationExpiresAt,omitempty"`
	SubdomainName        string   `json:"subdomainName,omitempty"`
	Available            bool     `json:"available"`
}

func (h *Handler) handleCheckSubdomainAvailability(_ context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[checkSubdomainAvailabilityRequest](body)
	if err != nil {
		return nil, err
	}

	res, checkErr := h.Backend.CheckSubdomainAvailability(req.SubdomainName, req.Reserve != nil && *req.Reserve)
	if checkErr != nil {
		return nil, checkErr
	}

	return marshalResponse(checkSubdomainAvailabilityResponse{
		Available:            res.Available,
		SubdomainName:        res.SubdomainName,
		ReservationExpiresAt: epochPtr(res.ReservationExpiresAt),
	})
}

type createSubdomainRequest struct {
	SubdomainName string    `json:"subdomainName"`
	Tags          []tagWire `json:"tags,omitempty"`
}

func (h *Handler) handleCreateSubdomain(_ context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[createSubdomainRequest](body)
	if err != nil {
		return nil, err
	}

	op, s, createErr := h.Backend.CreateSubdomain(req.SubdomainName, tagsFromWire(req.Tags))
	if createErr != nil {
		return nil, createErr
	}

	return h.subdomainResponse(op, s)
}

func (h *Handler) handleDeleteSubdomain(_ context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[subdomainNameRequest](body)
	if err != nil {
		return nil, err
	}

	op, s, delErr := h.Backend.DeleteSubdomain(req.SubdomainName)
	if delErr != nil {
		return nil, delErr
	}

	return h.subdomainResponse(op, s)
}

type getSubdomainsRequest struct {
	PageToken     string `json:"pageToken,omitempty"`
	SubdomainName string `json:"subdomainName,omitempty"`
}

type getSubdomainsResponse struct {
	NextPageToken string          `json:"nextPageToken,omitempty"`
	Subdomains    []subdomainWire `json:"subdomains,omitempty"`
}

func (h *Handler) handleGetSubdomains(_ context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[getSubdomainsRequest](body)
	if err != nil {
		return nil, err
	}

	pg, getErr := h.Backend.GetSubdomains(req.SubdomainName, req.PageToken)
	if getErr != nil {
		return nil, getErr
	}

	out := make([]subdomainWire, len(pg.Data))
	for i, s := range pg.Data {
		out[i] = h.subdomainToWire(s)
	}

	return marshalResponse(getSubdomainsResponse{Subdomains: out, NextPageToken: pg.Next})
}

type updateSubdomainAssociationRequest struct {
	Action            string `json:"action"`
	SubdomainName     string `json:"subdomainName"`
	TargetResourceArn string `json:"targetResourceArn,omitempty"`
}

func (h *Handler) handleUpdateSubdomainAssociation(_ context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[updateSubdomainAssociationRequest](body)
	if err != nil {
		return nil, err
	}

	op, s, updErr := h.Backend.UpdateSubdomainAssociation(req.Action, req.SubdomainName, req.TargetResourceArn)
	if updErr != nil {
		return nil, updErr
	}

	return h.subdomainResponse(op, s)
}
