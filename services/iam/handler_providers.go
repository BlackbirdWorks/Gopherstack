package iam

import (
	"net/url"
)

func (h *Handler) iamSAMLProviderDispatchTable() map[string]iamActionFn {
	return map[string]iamActionFn{
		"CreateSAMLProvider": func(vals url.Values, reqID string) (any, error) {
			p, err := h.Backend.CreateSAMLProviderWithEncryption(
				vals.Get("Name"), vals.Get("SAMLMetadataDocument"),
				vals.Get("AssertionEncryptionMode"), vals.Get("AddPrivateKey"),
			)
			if err != nil {
				return nil, err
			}

			if tags := parseIAMTags(vals); len(tags) > 0 {
				h.setTags("saml:"+p.Arn, tags)
			}

			return &CreateSAMLProviderResponse{
				Xmlns:                    iamXMLNS,
				CreateSAMLProviderResult: CreateSAMLProviderResult{SAMLProviderArn: p.Arn},
				ResponseMetadata:         ResponseMetadata{RequestID: reqID},
			}, nil
		},
		"UpdateSAMLProvider": func(vals url.Values, reqID string) (any, error) {
			p, err := h.Backend.UpdateSAMLProviderWithEncryption(
				vals.Get("SAMLProviderArn"), vals.Get("SAMLMetadataDocument"),
				vals.Get("AssertionEncryptionMode"), vals.Get("AddPrivateKey"), vals.Get("RemovePrivateKey"),
			)
			if err != nil {
				return nil, err
			}

			return &UpdateSAMLProviderResponse{
				Xmlns:                    iamXMLNS,
				UpdateSAMLProviderResult: UpdateSAMLProviderResult{SAMLProviderArn: p.Arn},
				ResponseMetadata:         ResponseMetadata{RequestID: reqID},
			}, nil
		},
		"DeleteSAMLProvider": func(vals url.Values, reqID string) (any, error) {
			arn := vals.Get("SAMLProviderArn")
			if err := h.Backend.DeleteSAMLProvider(arn); err != nil {
				return nil, err
			}

			h.deleteTags("saml:" + arn)

			return &DeleteSAMLProviderResponse{
				Xmlns:            iamXMLNS,
				ResponseMetadata: ResponseMetadata{RequestID: reqID},
			}, nil
		},
		"GetSAMLProvider": h.handleGetSAMLProvider,
		"ListSAMLProviders": func(_ url.Values, reqID string) (any, error) {
			providers, err := h.Backend.ListSAMLProviders()
			if err != nil {
				return nil, err
			}

			entries := make([]SAMLProviderListEntryXML, 0, len(providers))
			for _, p := range providers {
				var validUntil string
				if !p.ValidUntil.IsZero() {
					validUntil = isoTime(p.ValidUntil)
				}

				entries = append(entries, SAMLProviderListEntryXML{
					Arn:        p.Arn,
					CreateDate: isoTime(p.CreateDate),
					ValidUntil: validUntil,
				})
			}

			return &ListSAMLProvidersResponse{
				Xmlns:                   iamXMLNS,
				ListSAMLProvidersResult: ListSAMLProvidersResult{SAMLProviderList: entries},
				ResponseMetadata:        ResponseMetadata{RequestID: reqID},
			}, nil
		},
	}
}

func (h *Handler) iamOIDCProviderDispatchTable() map[string]iamActionFn {
	return map[string]iamActionFn{
		"CreateOpenIDConnectProvider": func(vals url.Values, reqID string) (any, error) {
			clientIDs := parseIndexedValues(vals, "ClientIDList.member.")
			thumbprints := parseIndexedValues(vals, "ThumbprintList.member.")

			p, err := h.Backend.CreateOpenIDConnectProviderWithPropagation(
				vals.Get("Url"), clientIDs, thumbprints,
				parseOIDCContextProvider(vals), vals.Get("IdentityCenterInstanceArn"))
			if err != nil {
				return nil, err
			}

			if tags := parseIAMTags(vals); len(tags) > 0 {
				h.setTags("oidc:"+p.Arn, tags)
			}

			return &CreateOpenIDConnectProviderResponse{
				Xmlns: iamXMLNS,
				CreateOpenIDConnectProviderResult: CreateOpenIDConnectProviderResult{
					OpenIDConnectProviderArn: p.Arn,
				},
				ResponseMetadata: ResponseMetadata{RequestID: reqID},
			}, nil
		},
		"UpdateOpenIDConnectProvider": h.updateOpenIDConnectProvider,
		"UpdateOpenIDConnectProviderThumbprint": func(vals url.Values, reqID string) (any, error) {
			thumbprints := parseIndexedValues(vals, "ThumbprintList.member.")

			if err := h.Backend.UpdateOpenIDConnectProviderThumbprint(
				vals.Get("OpenIDConnectProviderArn"), thumbprints,
			); err != nil {
				return nil, err
			}

			return &UpdateOpenIDConnectProviderThumbprintResponse{
				Xmlns:            iamXMLNS,
				ResponseMetadata: ResponseMetadata{RequestID: reqID},
			}, nil
		},
		"DeleteOpenIDConnectProvider": func(vals url.Values, reqID string) (any, error) {
			arn := vals.Get("OpenIDConnectProviderArn")
			if err := h.Backend.DeleteOpenIDConnectProvider(arn); err != nil {
				return nil, err
			}

			h.deleteTags("oidc:" + arn)

			return &DeleteOpenIDConnectProviderResponse{
				Xmlns:            iamXMLNS,
				ResponseMetadata: ResponseMetadata{RequestID: reqID},
			}, nil
		},
		"GetOpenIDConnectProvider": func(vals url.Values, reqID string) (any, error) {
			p, err := h.Backend.GetOpenIDConnectProvider(vals.Get("OpenIDConnectProviderArn"))
			if err != nil {
				return nil, err
			}

			return &GetOpenIDConnectProviderResponse{
				Xmlns: iamXMLNS,
				GetOpenIDConnectProviderResult: GetOpenIDConnectProviderResult{
					URL:                       p.URL,
					ClientIDList:              p.ClientIDList,
					ThumbprintList:            p.ThumbprintList,
					CreateDate:                isoTime(p.CreateDate),
					ContextProvider:           oidcContextProviderXML(p.ContextProvider),
					IdentityCenterInstanceArn: p.IdentityCenterInstanceArn,
					Tags:                      tagsToXML(h.getTags("oidc:" + p.Arn)),
				},
				ResponseMetadata: ResponseMetadata{RequestID: reqID},
			}, nil
		},
		"ListOpenIDConnectProviders": func(_ url.Values, reqID string) (any, error) {
			providers, err := h.Backend.ListOpenIDConnectProviders()
			if err != nil {
				return nil, err
			}

			entries := make([]OIDCProviderListEntryXML, 0, len(providers))
			for _, p := range providers {
				entries = append(entries, OIDCProviderListEntryXML{Arn: p.Arn})
			}

			return &ListOpenIDConnectProvidersResponse{
				Xmlns: iamXMLNS,
				ListOpenIDConnectProvidersResult: ListOpenIDConnectProvidersResult{
					OpenIDConnectProviderList: entries,
				},
				ResponseMetadata: ResponseMetadata{RequestID: reqID},
			}, nil
		},
	}
}

func (h *Handler) iamLoginProfileDispatchTable() map[string]iamActionFn {
	return map[string]iamActionFn{
		"CreateLoginProfile": func(vals url.Values, reqID string) (any, error) {
			lp, err := h.Backend.CreateLoginProfile(
				vals.Get("UserName"),
				vals.Get("Password"),
				vals.Get("PasswordResetRequired") == "true",
			)
			if err != nil {
				return nil, err
			}

			return &CreateLoginProfileResponse{
				Xmlns: iamXMLNS,
				CreateLoginProfileResult: CreateLoginProfileResult{
					LoginProfile: toLoginProfileXML(lp),
				},
				ResponseMetadata: ResponseMetadata{RequestID: reqID},
			}, nil
		},
		"UpdateLoginProfile": func(vals url.Values, reqID string) (any, error) {
			if err := h.Backend.UpdateLoginProfile(
				vals.Get("UserName"),
				vals.Get("Password"),
				vals.Get("PasswordResetRequired") == "true",
			); err != nil {
				return nil, err
			}

			return &UpdateLoginProfileResponse{
				Xmlns:            iamXMLNS,
				ResponseMetadata: ResponseMetadata{RequestID: reqID},
			}, nil
		},
		"DeleteLoginProfile": func(vals url.Values, reqID string) (any, error) {
			if err := h.Backend.DeleteLoginProfile(vals.Get("UserName")); err != nil {
				return nil, err
			}

			return &DeleteLoginProfileResponse{
				Xmlns:            iamXMLNS,
				ResponseMetadata: ResponseMetadata{RequestID: reqID},
			}, nil
		},
		"GetLoginProfile": func(vals url.Values, reqID string) (any, error) {
			lp, err := h.Backend.GetLoginProfile(vals.Get("UserName"))
			if err != nil {
				return nil, err
			}

			return &GetLoginProfileResponse{
				Xmlns:                 iamXMLNS,
				GetLoginProfileResult: GetLoginProfileResult{LoginProfile: toLoginProfileXML(lp)},
				ResponseMetadata:      ResponseMetadata{RequestID: reqID},
			}, nil
		},
	}
}

func (h *Handler) iamMiscDispatchTable() map[string]iamActionFn {
	return map[string]iamActionFn{
		"SetSecurityTokenServicePreferences": func(vals url.Values, reqID string) (any, error) {
			if err := h.Backend.SetSecurityTokenServicePreferences(vals.Get("GlobalEndpointTokenVersion")); err != nil {
				return nil, err
			}

			return &SetSecurityTokenServicePreferencesResponse{
				Xmlns:            iamXMLNS,
				ResponseMetadata: ResponseMetadata{RequestID: reqID},
			}, nil
		},
		"GetAccountSummary": func(_ url.Values, reqID string) (any, error) {
			summary := h.Backend.GetAccountSummary()

			entries := []AccountSummaryEntry{
				{Key: "Users", Value: summary.Users},
				{Key: "Groups", Value: summary.Groups},
				{Key: "Roles", Value: summary.Roles},
				{Key: "Policies", Value: summary.Policies},
				{Key: "InstanceProfiles", Value: summary.InstanceProfiles},
				// Real SummaryKeyType (enums.go) has no "SAMLProviders" key -- the
				// combined SAML+OIDC identity provider count is reported under the
				// single "Providers" key.
				{Key: "Providers", Value: summary.SAMLProviders + summary.OIDCProviders},
				{Key: "MFADevices", Value: summary.MFADevices},
				{Key: "GlobalEndpointTokenVersion", Value: summary.GlobalEndpointTokenVersion},
			}

			return &GetAccountSummaryResponse{
				Xmlns:                   iamXMLNS,
				GetAccountSummaryResult: GetAccountSummaryResult{SummaryMap: entries},
				ResponseMetadata:        ResponseMetadata{RequestID: reqID},
			}, nil
		},
	}
}

// toLoginProfileXML converts a LoginProfile to its XML representation.
func toLoginProfileXML(lp *LoginProfile) LoginProfileXML {
	return LoginProfileXML{
		UserName:              lp.UserName,
		CreateDate:            isoTime(lp.CreateDate),
		PasswordResetRequired: lp.PasswordResetRequired,
	}
}

// iamOIDCRefinementDispatch adds RemoveClientIDFromOpenIDConnectProvider.
func (h *Handler) iamOIDCRefinementDispatch() map[string]iamActionFn {
	return map[string]iamActionFn{
		"RemoveClientIDFromOpenIDConnectProvider": func(vals url.Values, reqID string) (any, error) {
			if err := h.Backend.RemoveClientIDFromOpenIDConnectProvider(
				vals.Get("OpenIDConnectProviderArn"), vals.Get("ClientID"),
			); err != nil {
				return nil, err
			}

			return &RemoveClientIDFromOpenIDConnectProviderResponse{
				Xmlns:            iamXMLNS,
				ResponseMetadata: ResponseMetadata{RequestID: reqID},
			}, nil
		},
	}
}

// iamOIDCTagDispatch returns the tag dispatch entries for OIDC providers.
func (h *Handler) iamOIDCTagDispatch() map[string]iamActionFn {
	return h.resourceTagDispatch("OpenIDConnectProvider", "oidc:", "OpenIDConnectProviderArn")
}

// iamSAMLTagDispatch returns the tag dispatch entries for SAML providers.
func (h *Handler) iamSAMLTagDispatch() map[string]iamActionFn {
	return h.resourceTagDispatch("SAMLProvider", "saml:", "SAMLProviderArn")
}

func samlPrivateKeysXML(keys []SAMLPrivateKey) []SAMLPrivateKeyXML {
	out := make([]SAMLPrivateKeyXML, 0, len(keys))
	for _, k := range keys {
		out = append(out, SAMLPrivateKeyXML{KeyID: k.KeyID, Timestamp: isoTime(k.Timestamp)})
	}

	return out
}

func (h *Handler) handleGetSAMLProvider(vals url.Values, reqID string) (any, error) {
	p, err := h.Backend.GetSAMLProvider(vals.Get("SAMLProviderArn"))
	if err != nil {
		return nil, err
	}

	var validUntil string
	if !p.ValidUntil.IsZero() {
		validUntil = isoTime(p.ValidUntil)
	}

	return &GetSAMLProviderResponse{
		Xmlns: iamXMLNS,
		GetSAMLProviderResult: GetSAMLProviderResult{
			SAMLMetadataDocument:    p.SAMLMetadataDocument,
			CreateDate:              isoTime(p.CreateDate),
			ValidUntil:              validUntil,
			SAMLProviderUUID:        p.SAMLProviderUUID,
			AssertionEncryptionMode: p.AssertionEncryption,
			Tags:                    tagsToXML(h.getTags("saml:" + p.Arn)),
			PrivateKeyList:          samlPrivateKeysXML(p.PrivateKeys),
		},
		ResponseMetadata: ResponseMetadata{RequestID: reqID},
	}, nil
}

func (h *Handler) updateOpenIDConnectProvider(vals url.Values, reqID string) (any, error) {
	if err := h.Backend.UpdateOpenIDConnectProvider(
		vals.Get("OpenIDConnectProviderArn"), parseUpdateOIDCInput(vals),
	); err != nil {
		return nil, err
	}

	return &UpdateOpenIDConnectProviderResponse{
		Xmlns:            iamXMLNS,
		ResponseMetadata: ResponseMetadata{RequestID: reqID},
	}, nil
}
