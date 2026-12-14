package iam

import (
	"context"
	"encoding/xml"
	"fmt"
	"maps"
	"net/url"
	"strconv"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/page"
)

const wiIssuerBase = "https://workload-identity.iam.amazonaws.com/"

func wiTime(t time.Time) string { return isoTime(t) }

func wiTimePtr(t *time.Time) string {
	if t == nil {
		return ""
	}

	return isoTime(*t)
}

func emptyWIResult(action string) *wiEmptyResult {
	return &wiEmptyResult{XMLName: wiName(action, "Result")}
}

func wiName(action, suffix string) xml.Name { return xml.Name{Local: action + suffix} }

func providerResult(action string, d *WorkloadIdentityProviderDetail) *wiProviderResult {
	signers := &wiOutboundSignersXML{OidcIssuerURI: wiIssuerBase + d.ProviderID}
	if d.Scheme == wiSchemeSpiffe {
		signers.BundleEndpointURL = wiIssuerBase + d.ProviderID + "/bundle"
	}

	for _, j := range d.JWTSigners {
		signers.Jwt = append(signers.Jwt, wiJWTSignerXML{
			Configuration:    wiJWTConfigXML{KeyAlgorithm: j.KeyAlgorithm},
			SigningAlgorithm: j.SigningAlgorithm,
			StartSigningTime: wiTime(j.StartSigningTime),
		})
	}

	for _, x := range d.ActiveX509 {
		signers.X509 = append(signers.X509, wiX509SignerXML{
			Configuration: wiPrivateCAXML{
				AccountID:              x.AccountID,
				CertificateAuthorityID: x.CertificateAuthorityID,
			},
			DiscoveryExpirationTime: wiTimePtr(x.DiscoveryExpirationTime),
			EndSigningTime:          wiTimePtr(x.EndSigningTime),
			StartSigningTime:        wiTime(x.StartSigningTime),
			Status:                  x.Status,
		})
	}

	return &wiProviderResult{
		XMLName:                wiName(action, "Result"),
		Arn:                    d.Arn,
		CreateDate:             wiTime(d.CreateDate),
		ProviderID:             d.ProviderID,
		ProviderName:           d.ProviderName,
		ResourceScope:          d.ResourceScope,
		Scheme:                 d.Scheme,
		Description:            d.Description,
		OutboundSigners:        signers,
		Tags:                   tagsMapToKV(d.Tags),
		WorkloadIdentityDomain: d.WorkloadIdentityDomain,
	}
}

func signerSummary(v WorkloadIdentitySignerView) wiSignerSummaryXML {
	out := wiSignerSummaryXML{
		SignerType:       v.SignerType,
		StartSigningTime: wiTime(v.StartSigningTime),
	}

	if v.SignerType == wiSignerTypeJWT {
		out.Configuration.Jwt = &wiJWTConfigXML{KeyAlgorithm: v.KeyAlgorithm}
		out.SigningAlgorithm = v.SigningAlgorithm

		return out
	}

	out.Configuration.X509 = &wiPrivateCAXML{AccountID: v.AccountID, CertificateAuthorityID: v.CertificateAuthorityID}
	out.DiscoveryExpirationTime = wiTimePtr(v.DiscoveryExpirationTime)
	out.EndSigningTime = wiTimePtr(v.EndSigningTime)
	out.Status = v.Status

	return out
}

func parseSignerKey(vals url.Values) (WorkloadIdentitySignerKey, error) {
	k := WorkloadIdentitySignerKey{
		AccountID:              vals.Get("OutboundSigner.X509.AccountId"),
		CertificateAuthorityID: vals.Get("OutboundSigner.X509.CertificateAuthorityId"),
	}

	if k.AccountID == "" && k.CertificateAuthorityID == "" {
		return k, fmt.Errorf("%w: OutboundSigner must set the X509 member", ErrInvalidInput)
	}

	return k, nil
}

func parseSigningDelay(vals url.Values) (*int32, error) {
	return parseOptionalInt32(vals, "SigningDelayInHours")
}

func pageMarker[T any](pg page.Page[T]) (string, bool) { return pg.Next, pg.Next != "" }

func (h *Handler) iamWorkloadIdentityDispatchTable() map[string]iamActionFn {
	table := make(map[string]iamActionFn)
	maps.Copy(table, h.wiProviderActions())
	maps.Copy(table, h.wiSignerActions())
	maps.Copy(table, h.wiPolicyActions())
	maps.Copy(table, h.wiTemplateActions())
	maps.Copy(table, h.wiTagActions())
	maps.Copy(table, h.wiOrganizationActions())

	return table
}

func (h *Handler) iamWorkloadIdentityCallerActions() map[string]iamCallerActionFn {
	return map[string]iamCallerActionFn{
		"CreateWorkloadIdentityProviderOutboundSigner": func(
			ctx context.Context, vals url.Values, reqID string,
		) (any, error) {
			k, err := parseSignerKey(vals)
			if err != nil {
				return nil, err
			}

			delay, err := parseSigningDelay(vals)
			if err != nil {
				return nil, err
			}

			if err = h.Backend.CreateWorkloadIdentityProviderOutboundSigner(
				ctx, vals.Get("WorkloadIdentityProviderArn"), k, delay,
			); err != nil {
				return nil, err
			}

			return newWIEnvelope(
				"CreateWorkloadIdentityProviderOutboundSigner",
				reqID,
				emptyWIResult("CreateWorkloadIdentityProviderOutboundSigner"),
			), nil
		},
	}
}

func (h *Handler) wiProviderActions() map[string]iamActionFn {
	return map[string]iamActionFn{
		"CreateWorkloadIdentityProvider": func(vals url.Values, reqID string) (any, error) {
			d, err := h.Backend.CreateWorkloadIdentityProvider(CreateWorkloadIdentityProviderInput{
				ProviderName:           vals.Get("ProviderName"),
				Scheme:                 vals.Get("Scheme"),
				Description:            vals.Get("Description"),
				ResourceScope:          vals.Get("ResourceScope"),
				WorkloadIdentityDomain: vals.Get("WorkloadIdentityDomain"),
				Tags:                   parseIAMTags(vals),
			})
			if err != nil {
				return nil, err
			}

			return newWIEnvelope("CreateWorkloadIdentityProvider", reqID,
				providerResult("CreateWorkloadIdentityProvider", d)), nil
		},
		"GetWorkloadIdentityProvider": func(vals url.Values, reqID string) (any, error) {
			d, err := h.Backend.GetWorkloadIdentityProvider(vals.Get("WorkloadIdentityProviderArn"))
			if err != nil {
				return nil, err
			}

			return newWIEnvelope("GetWorkloadIdentityProvider", reqID,
				providerResult("GetWorkloadIdentityProvider", d)), nil
		},
		"ListWorkloadIdentityProviders": func(vals url.Values, reqID string) (any, error) {
			pg, err := h.Backend.ListWorkloadIdentityProviders(
				vals.Get("ResourceScope"), vals.Get("Marker"), parseMaxItems(vals.Get("MaxItems")))
			if err != nil {
				return nil, err
			}

			res := &wiProviderListResult{XMLName: wiName("ListWorkloadIdentityProviders", "Result")}
			res.Marker, res.IsTruncated = pageMarker(pg)

			for _, p := range pg.Data {
				res.Providers = append(res.Providers, wiProviderEntryXML{
					Arn:                    p.Arn,
					CreateDate:             wiTime(p.CreateDate),
					ProviderID:             p.ProviderID,
					ProviderName:           p.ProviderName,
					ResourceScope:          p.ResourceScope,
					Scheme:                 p.Scheme,
					Description:            p.Description,
					WorkloadIdentityDomain: p.WorkloadIdentityDomain,
				})
			}

			return newWIEnvelope("ListWorkloadIdentityProviders", reqID, res), nil
		},
		"DeleteWorkloadIdentityProvider": func(vals url.Values, reqID string) (any, error) {
			id, err := h.Backend.DeleteWorkloadIdentityProvider(vals.Get("WorkloadIdentityProviderArn"))
			if err != nil {
				return nil, err
			}

			return newWIEnvelope("DeleteWorkloadIdentityProvider", reqID, &wiDeleteProviderResult{
				XMLName:        wiName("DeleteWorkloadIdentityProvider", "Result"),
				DeletionTaskID: id,
			}), nil
		},
		"GetWorkloadIdentityProviderDeletionStatus": func(vals url.Values, reqID string) (any, error) {
			providerArn, status, err := h.Backend.GetWorkloadIdentityProviderDeletionStatus(vals.Get("DeletionTaskId"))
			if err != nil {
				return nil, err
			}

			return newWIEnvelope("GetWorkloadIdentityProviderDeletionStatus", reqID, &wiDeletionStatusResult{
				XMLName:     wiName("GetWorkloadIdentityProviderDeletionStatus", "Result"),
				Status:      status,
				ProviderArn: providerArn,
			}), nil
		},
	}
}

func (h *Handler) wiSignerActions() map[string]iamActionFn {
	return map[string]iamActionFn{
		"UpdateWorkloadIdentityProviderOutboundSigner": func(vals url.Values, reqID string) (any, error) {
			k, err := parseSignerKey(vals)
			if err != nil {
				return nil, err
			}

			delay, err := parseSigningDelay(vals)
			if err != nil {
				return nil, err
			}

			if err = h.Backend.UpdateWorkloadIdentityProviderOutboundSigner(
				vals.Get("WorkloadIdentityProviderArn"), k, delay,
			); err != nil {
				return nil, err
			}

			return newWIEnvelope(
				"UpdateWorkloadIdentityProviderOutboundSigner",
				reqID,
				emptyWIResult("UpdateWorkloadIdentityProviderOutboundSigner"),
			), nil
		},
		"DeleteWorkloadIdentityProviderOutboundSigner": func(vals url.Values, reqID string) (any, error) {
			k, err := parseSignerKey(vals)
			if err != nil {
				return nil, err
			}

			providerArn := vals.Get("WorkloadIdentityProviderArn")
			if err = h.Backend.DeleteWorkloadIdentityProviderOutboundSigner(providerArn, k); err != nil {
				return nil, err
			}

			return newWIEnvelope("DeleteWorkloadIdentityProviderOutboundSigner", reqID, &wiDeleteSignerResult{
				XMLName: wiName("DeleteWorkloadIdentityProviderOutboundSigner", "Result"),
				OutboundSigner: wiSignerUnionXML{
					X509: &wiPrivateCAXML{AccountID: k.AccountID, CertificateAuthorityID: k.CertificateAuthorityID},
				},
				Status:      wiStatusSucceeded,
				ProviderArn: providerArn,
			}), nil
		},
		"DisableWorkloadIdentityProviderOutboundSigner": func(vals url.Values, reqID string) (any, error) {
			if err := h.Backend.DisableWorkloadIdentityProviderOutboundSigner(
				vals.Get("WorkloadIdentityProviderArn"), vals.Get("SignerType"),
			); err != nil {
				return nil, err
			}

			return newWIEnvelope(
				"DisableWorkloadIdentityProviderOutboundSigner",
				reqID,
				emptyWIResult("DisableWorkloadIdentityProviderOutboundSigner"),
			), nil
		},
		"EnableWorkloadIdentityProviderOutboundSigner": func(vals url.Values, reqID string) (any, error) {
			delay, err := parseSigningDelay(vals)
			if err != nil {
				return nil, err
			}

			if err = h.Backend.EnableWorkloadIdentityProviderOutboundSigner(
				vals.Get("WorkloadIdentityProviderArn"), vals.Get("SignerType"), delay,
			); err != nil {
				return nil, err
			}

			return newWIEnvelope(
				"EnableWorkloadIdentityProviderOutboundSigner",
				reqID,
				emptyWIResult("EnableWorkloadIdentityProviderOutboundSigner"),
			), nil
		},
		"ListWorkloadIdentityProviderOutboundSigners": func(vals url.Values, reqID string) (any, error) {
			pg, err := h.Backend.ListWorkloadIdentityProviderOutboundSigners(
				vals.Get("WorkloadIdentityProviderArn"), vals.Get("Marker"), parseMaxItems(vals.Get("MaxItems")))
			if err != nil {
				return nil, err
			}

			res := &wiSignerListResult{XMLName: wiName("ListWorkloadIdentityProviderOutboundSigners", "Result")}
			res.Marker, res.IsTruncated = pageMarker(pg)

			for _, v := range pg.Data {
				res.Signers = append(res.Signers, signerSummary(v))
			}

			return newWIEnvelope("ListWorkloadIdentityProviderOutboundSigners", reqID, res), nil
		},
	}
}

func (h *Handler) wiPolicyActions() map[string]iamActionFn {
	return map[string]iamActionFn{
		"PutWorkloadIdentityProviderResourcePolicy": func(vals url.Values, reqID string) (any, error) {
			if err := h.Backend.PutWorkloadIdentityProviderResourcePolicy(
				vals.Get("WorkloadIdentityProviderArn"), vals.Get("PolicyDocument"),
			); err != nil {
				return nil, err
			}

			return newWIEnvelope(
				"PutWorkloadIdentityProviderResourcePolicy",
				reqID,
				emptyWIResult("PutWorkloadIdentityProviderResourcePolicy"),
			), nil
		},
		"GetWorkloadIdentityProviderResourcePolicy": func(vals url.Values, reqID string) (any, error) {
			providerArn := vals.Get("WorkloadIdentityProviderArn")

			doc, err := h.Backend.GetWorkloadIdentityProviderResourcePolicy(providerArn)
			if err != nil {
				return nil, err
			}

			return newWIEnvelope("GetWorkloadIdentityProviderResourcePolicy", reqID, &wiPolicyResult{
				XMLName:        wiName("GetWorkloadIdentityProviderResourcePolicy", "Result"),
				Arn:            providerArn,
				PolicyDocument: encodePolicyDocument(doc),
			}), nil
		},
		"DeleteWorkloadIdentityProviderResourcePolicy": func(vals url.Values, reqID string) (any, error) {
			if err := h.Backend.DeleteWorkloadIdentityProviderResourcePolicy(
				vals.Get("WorkloadIdentityProviderArn"),
			); err != nil {
				return nil, err
			}

			return newWIEnvelope(
				"DeleteWorkloadIdentityProviderResourcePolicy",
				reqID,
				emptyWIResult("DeleteWorkloadIdentityProviderResourcePolicy"),
			), nil
		},
		"PutWorkloadIdentityTemplateAttestationPolicy": func(vals url.Values, reqID string) (any, error) {
			if err := h.Backend.PutWorkloadIdentityTemplateAttestationPolicy(
				vals.Get("WorkloadIdentityTemplateArn"), vals.Get("AttestationPolicy"),
			); err != nil {
				return nil, err
			}

			return newWIEnvelope(
				"PutWorkloadIdentityTemplateAttestationPolicy",
				reqID,
				emptyWIResult("PutWorkloadIdentityTemplateAttestationPolicy"),
			), nil
		},
		"GetWorkloadIdentityTemplateAttestationPolicy": func(vals url.Values, reqID string) (any, error) {
			tplArn := vals.Get("WorkloadIdentityTemplateArn")

			policy, err := h.Backend.GetWorkloadIdentityTemplateAttestationPolicy(tplArn)
			if err != nil {
				return nil, err
			}

			return newWIEnvelope("GetWorkloadIdentityTemplateAttestationPolicy", reqID, &wiAttestationResult{
				XMLName:           wiName("GetWorkloadIdentityTemplateAttestationPolicy", "Result"),
				AttestationPolicy: policy,
				TemplateArn:       tplArn,
			}), nil
		},
		"DeleteWorkloadIdentityTemplateAttestationPolicy": func(vals url.Values, reqID string) (any, error) {
			if err := h.Backend.DeleteWorkloadIdentityTemplateAttestationPolicy(
				vals.Get("WorkloadIdentityTemplateArn"),
			); err != nil {
				return nil, err
			}

			return newWIEnvelope(
				"DeleteWorkloadIdentityTemplateAttestationPolicy",
				reqID,
				emptyWIResult("DeleteWorkloadIdentityTemplateAttestationPolicy"),
			), nil
		},
	}
}

func templateResult(action string, t *WorkloadIdentityTemplate, withPolicy bool) *wiTemplateResult {
	res := &wiTemplateResult{
		XMLName:       wiName(action, "Result"),
		Arn:           t.Arn,
		CreateDate:    wiTime(t.CreateDate),
		Name:          t.Name,
		PathPattern:   t.PathPattern,
		ResourceScope: t.ResourceScope,
		TemplateID:    t.TemplateID,
		ProviderArn:   t.ProviderArn,
		Description:   t.Description,
		PathPrefix:    t.PathPrefix,
		Tags:          tagsMapToKV(t.Tags),
	}

	if withPolicy {
		res.AttestationPolicy = t.AttestationPolicy
	}

	return res
}

func parseTemplateDefinition(vals url.Values) (string, map[string][]string) {
	defArn := vals.Get("TemplateDefinition.TemplateDefinitionArn")
	rv := make(map[string][]string)

	for i := 1; ; i++ {
		key := vals.Get("TemplateDefinition.ReplacementValues.entry." + strconv.Itoa(i) + ".key")
		if key == "" {
			return defArn, rv
		}

		var values []string

		for j := 1; ; j++ {
			v := vals.Get(fmt.Sprintf("TemplateDefinition.ReplacementValues.entry.%d.value.Values.member.%d", i, j))
			if v == "" {
				break
			}

			values = append(values, v)
		}

		rv[key] = values
	}
}

func (h *Handler) wiTemplateActions() map[string]iamActionFn {
	return map[string]iamActionFn{
		"CreateWorkloadIdentityTemplate": func(vals url.Values, reqID string) (any, error) {
			defArn, rv := parseTemplateDefinition(vals)

			t, err := h.Backend.CreateWorkloadIdentityTemplate(CreateWorkloadIdentityTemplateInput{
				Name:                 vals.Get("Name"),
				PathPattern:          vals.Get("PathPattern"),
				PathPrefix:           vals.Get("PathPrefix"),
				ResourceScope:        vals.Get("ResourceScope"),
				ProviderArn:          vals.Get("WorkloadIdentityProviderArn"),
				Description:          vals.Get("Description"),
				AttestationPolicy:    vals.Get("AttestationPolicy"),
				TemplateDefinitionID: defArn,
				ReplacementValues:    rv,
				Tags:                 parseIAMTags(vals),
			})
			if err != nil {
				return nil, err
			}

			return newWIEnvelope("CreateWorkloadIdentityTemplate", reqID,
				templateResult("CreateWorkloadIdentityTemplate", t, true)), nil
		},
		"GetWorkloadIdentityTemplate": func(vals url.Values, reqID string) (any, error) {
			t, err := h.Backend.GetWorkloadIdentityTemplate(vals.Get("WorkloadIdentityTemplateArn"))
			if err != nil {
				return nil, err
			}

			return newWIEnvelope("GetWorkloadIdentityTemplate", reqID,
				templateResult("GetWorkloadIdentityTemplate", t, false)), nil
		},
		"ListWorkloadIdentityTemplates": func(vals url.Values, reqID string) (any, error) {
			pg, err := h.Backend.ListWorkloadIdentityTemplates(
				vals.Get("WorkloadIdentityProviderArn"), vals.Get("Filter"), vals.Get("ResourceScope"),
				vals.Get("Marker"), parseMaxItems(vals.Get("MaxItems")))
			if err != nil {
				return nil, err
			}

			res := &wiTemplateListResult{XMLName: wiName("ListWorkloadIdentityTemplates", "Result")}
			res.Marker, res.IsTruncated = pageMarker(pg)

			for _, t := range pg.Data {
				res.Templates = append(res.Templates, wiTemplateEntryXML{
					Arn:           t.Arn,
					CreateDate:    wiTime(t.CreateDate),
					Name:          t.Name,
					PathPattern:   t.PathPattern,
					ResourceScope: t.ResourceScope,
					ProviderArn:   t.ProviderArn,
					Description:   t.Description,
					PathPrefix:    t.PathPrefix,
				})
			}

			return newWIEnvelope("ListWorkloadIdentityTemplates", reqID, res), nil
		},
		"DeleteWorkloadIdentityTemplate": func(vals url.Values, reqID string) (any, error) {
			tplArn := vals.Get("WorkloadIdentityTemplateArn")
			if err := h.Backend.DeleteWorkloadIdentityTemplate(tplArn); err != nil {
				return nil, err
			}

			return newWIEnvelope("DeleteWorkloadIdentityTemplate", reqID, &wiDeleteTemplateResult{
				XMLName:     wiName("DeleteWorkloadIdentityTemplate", "Result"),
				Status:      wiStatusSucceeded,
				TemplateArn: tplArn,
			}), nil
		},
	}
}

func (h *Handler) wiTagActions() map[string]iamActionFn {
	table := make(map[string]iamActionFn)

	kinds := []struct {
		tag         func(string, map[string]string) error
		untag       func(string, []string) error
		list        func(string) (map[string]string, error)
		kind, param string
	}{
		{
			tag:   func(a string, t map[string]string) error { return h.Backend.TagWorkloadIdentityProvider(a, t) },
			untag: func(a string, k []string) error { return h.Backend.UntagWorkloadIdentityProvider(a, k) },
			list:  func(a string) (map[string]string, error) { return h.Backend.ListWorkloadIdentityProviderTags(a) },
			kind:  "WorkloadIdentityProvider", param: "WorkloadIdentityProviderArn",
		},
		{
			tag:   func(a string, t map[string]string) error { return h.Backend.TagWorkloadIdentityTemplate(a, t) },
			untag: func(a string, k []string) error { return h.Backend.UntagWorkloadIdentityTemplate(a, k) },
			list:  func(a string) (map[string]string, error) { return h.Backend.ListWorkloadIdentityTemplateTags(a) },
			kind:  "WorkloadIdentityTemplate", param: "WorkloadIdentityTemplateArn",
		},
	}

	for _, k := range kinds {
		table["Tag"+k.kind] = func(vals url.Values, reqID string) (any, error) {
			if err := k.tag(vals.Get(k.param), parseIAMTags(vals)); err != nil {
				return nil, err
			}

			return newWIEnvelope("Tag"+k.kind, reqID, nil), nil
		}
		table["Untag"+k.kind] = func(vals url.Values, reqID string) (any, error) {
			if err := k.untag(vals.Get(k.param), parseIAMTagKeys(vals)); err != nil {
				return nil, err
			}

			return newWIEnvelope("Untag"+k.kind, reqID, nil), nil
		}
		table["List"+k.kind+"Tags"] = func(vals url.Values, reqID string) (any, error) {
			tags, err := k.list(vals.Get(k.param))
			if err != nil {
				return nil, err
			}

			pg := pageForm(tagsMapToKV(tags), vals)

			return &iamListTagsResponse{
				XMLName: wiName("List"+k.kind+"Tags", "Response"),
				Xmlns:   iamXMLNS,
				Result: iamListTagsResult{
					XMLName:     wiName("List"+k.kind+"Tags", "Result"),
					Tags:        pg.Data,
					Marker:      pg.Next,
					IsTruncated: pg.Next != "",
				},
				ResponseMetadata: ResponseMetadata{RequestID: reqID},
			}, nil
		}
	}

	return table
}

func (h *Handler) wiOrganizationActions() map[string]iamActionFn {
	result := func(action, reqID string, f OrganizationFeatures) any {
		return newWIEnvelope(action, reqID, &wiOrgFeaturesResult{
			XMLName:         wiName(action, "Result"),
			OrganizationID:  f.OrganizationID,
			EnabledFeatures: f.EnabledFeatures,
		})
	}

	return map[string]iamActionFn{
		"EnableOrganizationLevelResources": func(_ url.Values, reqID string) (any, error) {
			f, err := h.Backend.EnableOrganizationLevelResources()
			if err != nil {
				return nil, err
			}

			return result("EnableOrganizationLevelResources", reqID, f), nil
		},
		"DisableOrganizationLevelResources": func(_ url.Values, reqID string) (any, error) {
			f, err := h.Backend.DisableOrganizationLevelResources()
			if err != nil {
				return nil, err
			}

			return result("DisableOrganizationLevelResources", reqID, f), nil
		},
	}
}
