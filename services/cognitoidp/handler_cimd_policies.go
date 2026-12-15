package cognitoidp

import (
	"context"

	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
	"github.com/blackbirdworks/gopherstack/pkgs/service"
)

type cimdPolicyWire struct {
	CacheDuration    *int32   `json:"CacheDuration,omitempty"`
	CIMDPolicyID     string   `json:"CIMDPolicyId"`
	PolicyName       string   `json:"PolicyName"`
	UserPoolID       string   `json:"UserPoolId"`
	ClientID         string   `json:"ClientId,omitempty"`
	URLPatterns      []string `json:"URLPatterns,omitempty"`
	CreationDate     float64  `json:"CreationDate"`
	LastModifiedDate float64  `json:"LastModifiedDate"`
}

type cimdPolicySummaryWire struct {
	CacheDuration    *int32  `json:"CacheDuration,omitempty"`
	CIMDPolicyID     string  `json:"CIMDPolicyId"`
	PolicyName       string  `json:"PolicyName"`
	ClientID         string  `json:"ClientId,omitempty"`
	CreationDate     float64 `json:"CreationDate"`
	LastModifiedDate float64 `json:"LastModifiedDate"`
}

type createCIMDPolicyInput struct {
	CacheDuration *int32   `json:"CacheDuration,omitempty"`
	ClientID      string   `json:"ClientId"`
	PolicyName    string   `json:"PolicyName"`
	UserPoolID    string   `json:"UserPoolId"`
	URLPatterns   []string `json:"URLPatterns"`
}

type updateCIMDPolicyInput struct {
	CacheDuration *int32   `json:"CacheDuration,omitempty"`
	PolicyName    *string  `json:"PolicyName,omitempty"`
	CIMDPolicyID  string   `json:"CIMDPolicyId"`
	ClientID      string   `json:"ClientId"`
	UserPoolID    string   `json:"UserPoolId"`
	URLPatterns   []string `json:"URLPatterns"`
}

type cimdPolicyRefInput struct {
	CIMDPolicyID string `json:"CIMDPolicyId"`
	UserPoolID   string `json:"UserPoolId"`
}

type cimdPolicyOutput struct {
	CIMDPolicy *cimdPolicyWire `json:"CIMDPolicy"`
}

type listCIMDPoliciesInput struct {
	UserPoolID string `json:"UserPoolId"`
	NextToken  string `json:"NextToken,omitempty"`
	MaxResults int    `json:"MaxResults,omitempty"`
}

type listCIMDPoliciesOutput struct {
	NextToken    string                  `json:"NextToken,omitempty"`
	CIMDPolicies []cimdPolicySummaryWire `json:"CIMDPolicies"`
}

type emptyCIMDOutput struct{}

func cacheDurationPtr(p *CIMDPolicy) *int32 {
	if p.CacheDuration == 0 {
		return nil
	}

	d := p.CacheDuration

	return &d
}

func clientIDIfExists(v CIMDPolicyView) string {
	if !v.ClientExists {
		return ""
	}

	return v.ClientID
}

func toCIMDPolicyWire(v CIMDPolicyView) *cimdPolicyWire {
	return &cimdPolicyWire{
		CIMDPolicyID:     v.PolicyID,
		PolicyName:       v.PolicyName,
		UserPoolID:       v.UserPoolID,
		ClientID:         clientIDIfExists(v),
		URLPatterns:      v.URLPatterns,
		CacheDuration:    cacheDurationPtr(v.CIMDPolicy),
		CreationDate:     awstime.Epoch(v.CreatedAt),
		LastModifiedDate: awstime.Epoch(v.LastModifiedAt),
	}
}

func (h *Handler) handleCreateCIMDPolicy(_ context.Context, in *createCIMDPolicyInput) (*cimdPolicyOutput, error) {
	v, err := h.Backend.CreateCIMDPolicy(in.UserPoolID, in.ClientID, in.PolicyName, in.URLPatterns, in.CacheDuration)
	if err != nil {
		return nil, err
	}

	return &cimdPolicyOutput{CIMDPolicy: toCIMDPolicyWire(v)}, nil
}

func (h *Handler) handleDescribeCIMDPolicy(_ context.Context, in *cimdPolicyRefInput) (*cimdPolicyOutput, error) {
	v, err := h.Backend.DescribeCIMDPolicy(in.UserPoolID, in.CIMDPolicyID)
	if err != nil {
		return nil, err
	}

	return &cimdPolicyOutput{CIMDPolicy: toCIMDPolicyWire(v)}, nil
}

func (h *Handler) handleUpdateCIMDPolicy(_ context.Context, in *updateCIMDPolicyInput) (*cimdPolicyOutput, error) {
	v, err := h.Backend.UpdateCIMDPolicy(
		in.UserPoolID, in.CIMDPolicyID, in.ClientID, in.URLPatterns, in.PolicyName, in.CacheDuration)
	if err != nil {
		return nil, err
	}

	return &cimdPolicyOutput{CIMDPolicy: toCIMDPolicyWire(v)}, nil
}

func (h *Handler) handleDeleteCIMDPolicy(_ context.Context, in *cimdPolicyRefInput) (*emptyCIMDOutput, error) {
	if err := h.Backend.DeleteCIMDPolicy(in.UserPoolID, in.CIMDPolicyID); err != nil {
		return nil, err
	}

	return &emptyCIMDOutput{}, nil
}

func (h *Handler) handleListCIMDPolicies(
	_ context.Context,
	in *listCIMDPoliciesInput,
) (*listCIMDPoliciesOutput, error) {
	limit, err := validateCognitoMaxResults(in.MaxResults)
	if err != nil {
		return nil, err
	}

	views, token, err := h.Backend.ListCIMDPolicies(in.UserPoolID, limit, in.NextToken)
	if err != nil {
		return nil, err
	}

	out := make([]cimdPolicySummaryWire, len(views))

	for i, v := range views {
		out[i] = cimdPolicySummaryWire{
			CIMDPolicyID:     v.PolicyID,
			PolicyName:       v.PolicyName,
			ClientID:         clientIDIfExists(v),
			CacheDuration:    cacheDurationPtr(v.CIMDPolicy),
			CreationDate:     awstime.Epoch(v.CreatedAt),
			LastModifiedDate: awstime.Epoch(v.LastModifiedAt),
		}
	}

	return &listCIMDPoliciesOutput{CIMDPolicies: out, NextToken: token}, nil
}

func (h *Handler) cimdPolicyOps() map[string]service.JSONOpFunc {
	return map[string]service.JSONOpFunc{
		"CreateCIMDPolicy":   service.WrapOp(h.handleCreateCIMDPolicy),
		"DescribeCIMDPolicy": service.WrapOp(h.handleDescribeCIMDPolicy),
		"UpdateCIMDPolicy":   service.WrapOp(h.handleUpdateCIMDPolicy),
		"DeleteCIMDPolicy":   service.WrapOp(h.handleDeleteCIMDPolicy),
		"ListCIMDPolicies":   service.WrapOp(h.handleListCIMDPolicies),

		"ListClientMetadataURLs":       service.WrapOp(h.handleListClientMetadataURLs),
		"UpdateClientMetadataURLState": service.WrapOp(h.handleUpdateClientMetadataURLState),
	}
}

type listClientMetadataURLsInput struct {
	CIMDPolicyID string `json:"CIMDPolicyId"`
	UserPoolID   string `json:"UserPoolId"`
	NextToken    string `json:"NextToken,omitempty"`
	MaxResults   int    `json:"MaxResults,omitempty"`
}

type clientMetadataURLWire struct {
	URL            string  `json:"URL"`
	CachedDate     float64 `json:"CachedDate"`
	ExpirationDate float64 `json:"ExpirationDate"`
}

type listClientMetadataURLsOutput struct {
	NextToken          string                  `json:"NextToken,omitempty"`
	ClientMetadataURLs []clientMetadataURLWire `json:"ClientMetadataURLs"`
}

type updateClientMetadataURLStateInput struct {
	Action       string `json:"Action"`
	CIMDPolicyID string `json:"CIMDPolicyId"`
	URL          string `json:"URL"`
	UserPoolID   string `json:"UserPoolId"`
}

func (h *Handler) handleListClientMetadataURLs(
	_ context.Context,
	in *listClientMetadataURLsInput,
) (*listClientMetadataURLsOutput, error) {
	limit, err := validateCognitoMaxResults(in.MaxResults)
	if err != nil {
		return nil, err
	}

	urls, token, err := h.Backend.ListClientMetadataURLs(in.UserPoolID, in.CIMDPolicyID, limit, in.NextToken)
	if err != nil {
		return nil, err
	}

	out := make([]clientMetadataURLWire, len(urls))
	for i, u := range urls {
		out[i] = clientMetadataURLWire{
			URL: u.URL, CachedDate: awstime.Epoch(u.CachedAt), ExpirationDate: awstime.Epoch(u.ExpiresAt),
		}
	}

	return &listClientMetadataURLsOutput{ClientMetadataURLs: out, NextToken: token}, nil
}

func (h *Handler) handleUpdateClientMetadataURLState(
	ctx context.Context,
	in *updateClientMetadataURLStateInput,
) (*emptyCIMDOutput, error) {
	if err := h.Backend.UpdateClientMetadataURLState(
		ctx,
		in.UserPoolID,
		in.CIMDPolicyID,
		in.URL,
		in.Action,
	); err != nil {
		return nil, err
	}

	return &emptyCIMDOutput{}, nil
}
