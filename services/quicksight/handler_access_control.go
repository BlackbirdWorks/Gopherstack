package quicksight

import (
	"net/http"
	"slices"

	"github.com/labstack/echo/v5"
)

const (
	opCreateAccessControlApplication       = "CreateAccessControlApplication"
	opDescribeAccessControlApplication     = "DescribeAccessControlApplication"
	opListAccessControlApplications        = "ListAccessControlApplications"
	opUpdateAccessControlApplication       = "UpdateAccessControlApplication"
	opDeleteAccessControlApplication       = "DeleteAccessControlApplication"
	opCreateAccessControlApplicationSecret = "CreateAccessControlApplicationSecret"
	opUpdateAccessControlApplicationSecret = "UpdateAccessControlApplicationSecret"
	opDeleteAccessControlApplicationSecret = "DeleteAccessControlApplicationSecret"

	pathSegAccessControlApps = "access-control-applications"
	pathSegClientSecrets     = "client-secrets"

	keyApplicationIDQuery  = "ApplicationId"
	keyAccessControlApp    = "AccessControlApplication"
	keyAccessControlApps   = "AccessControlApplications"
	keyAccessControlStatus = "AccessControlApplicationStatus"
	keyTenantURL           = "TenantUrl"
	keyIdcApplicationArn   = "IdcApplicationArn"
	keyIdpAuthorizingCfg   = "IdpAuthorizingConfiguration"
	keyIdpAuthorizingType  = "IdpAuthorizingType"
	keyIdpDetailInput      = "IdpAuthorizingConfigurationDetailInput"
	keyIdpDetail           = "IdpAuthorizingConfigurationDetail"
	keyIdpSummaryDetail    = "IdpAuthorizingConfigurationSummaryDetail"
	keyIdcTokenIssuerCfg   = "IdcTrustedTokenIssuerConfiguration"
	keyIdcTokenIssuerArn   = "IdcTrustedTokenIssuerArn"
	keyExtIdpPublic        = "ExternalIdpPublicAuthCode"
	keyExtIdpConfidential  = "ExternalIdpConfidentialAuthCode"
	keyClientID            = "ClientId"
	keyIssuerURL           = "IssuerUrl"
	keyClientSecret        = "ClientSecret"
	keyClientSecrets       = "ClientSecrets"
	keyClientSecretID      = "ClientSecretId"
	keyClientSecretCfg     = "ClientSecretConfiguration"
	keyClientSecretSource  = "ClientSecretSourceType"
	keyClientSecretDetail  = "ClientSecretConfigurationDetail"
	keyIdp                 = "Idp"
	keyRegionalSecretArns  = "RegionalSecretManagerArns"
	keyUpdateRegionalArns  = "UpdateRegionalSecretManagerArns"
	keyRemoveRegionalArns  = "RemoveRegionalSecretManagerArns"
	keyQuickAuthCfg        = "QuickAuthenticationConfiguration"
	keyQuickAuthType       = "QuickAuthenticationType"
	keyQuickDetailInput    = "QuickAuthenticationConfigurationDetailInput"
	keyQuickDetail         = "QuickAuthenticationConfigurationDetail"
	keyQuickDetailCreate   = "QuickAuthenticationConfigurationDetailCreateOutput"
	keyQuickManagedPublic  = "QuickManagedPublicAuthCode"
	keyRedirectURIs        = "RedirectUris"
)

func accessControlOps() []string {
	return []string{
		opCreateAccessControlApplication, opDescribeAccessControlApplication, opListAccessControlApplications,
		opUpdateAccessControlApplication, opDeleteAccessControlApplication, opCreateAccessControlApplicationSecret,
		opUpdateAccessControlApplicationSecret, opDeleteAccessControlApplicationSecret,
	}
}

func isAccessControlOp(op string) bool {
	return slices.Contains(accessControlOps(), op)
}

// classifyAccessControlPaths routes /accounts/{id}/access-control-applications[/{appId}[/client-secrets[/{secretId}]]].
func classifyAccessControlPaths(method string, segs []string, n int) (string, string) {
	accountID := seg(segs, segAccountID)

	switch n {
	case nSegsAccountRes:
		switch method {
		case http.MethodPost:
			return opCreateAccessControlApplication, accountID
		case http.MethodGet:
			return opListAccessControlApplications, accountID
		case http.MethodDelete:
			return opDeleteAccessControlApplication, accountID
		}
	case nSegsAccountResID:
		id := seg(segs, segResID)
		switch method {
		case http.MethodGet:
			return opDescribeAccessControlApplication, id
		case http.MethodPatch:
			return opUpdateAccessControlApplication, id
		}
	case nSegsSubRes:
		if seg(segs, segSubRes) == pathSegClientSecrets && method == http.MethodPost {
			return opCreateAccessControlApplicationSecret, seg(segs, segResID)
		}
	case nSegsSubResID:
		if seg(segs, segSubRes) != pathSegClientSecrets {
			break
		}

		switch method {
		case http.MethodPut:
			return opUpdateAccessControlApplicationSecret, seg(segs, segSubResID)
		case http.MethodDelete:
			return opDeleteAccessControlApplicationSecret, seg(segs, segSubResID)
		}
	}

	return opUnknown, ""
}

func (h *Handler) dispatchAccessControl(c *echo.Context, op string) error {
	switch op {
	case opCreateAccessControlApplication:
		return h.handleCreateAccessControlApplication(c)
	case opDescribeAccessControlApplication:
		return h.handleDescribeAccessControlApplication(c)
	case opListAccessControlApplications:
		return h.handleListAccessControlApplications(c)
	case opUpdateAccessControlApplication:
		return h.handleUpdateAccessControlApplication(c)
	case opDeleteAccessControlApplication:
		return h.handleDeleteAccessControlApplication(c)
	case opCreateAccessControlApplicationSecret:
		return h.handleCreateAccessControlApplicationSecret(c)
	case opUpdateAccessControlApplicationSecret:
		return h.handleUpdateAccessControlApplicationSecret(c)
	case opDeleteAccessControlApplicationSecret:
		return h.handleDeleteAccessControlApplicationSecret(c)
	}

	return writeError(c, http.StatusNotImplemented, "UnsupportedOperationException", "operation not implemented: "+op)
}

func stringMap(m map[string]any) map[string]string {
	if len(m) == 0 {
		return nil
	}

	out := make(map[string]string, len(m))

	for k, v := range m {
		if s, ok := v.(string); ok {
			out[k] = s
		}
	}

	return out
}

// idpInput is the parsed IdpAuthorizingConfiguration request member.
type idpInput struct {
	secretArns   map[string]string
	typ          string
	clientID     string
	issuerURL    string
	idcIssuerArn string
	present      bool
	hasSecret    bool
}

func parseIdp(body map[string]any) idpInput {
	cfg := mapField(body, keyIdpAuthorizingCfg)
	if cfg == nil {
		return idpInput{}
	}

	in := idpInput{present: true, typ: strField(cfg, keyIdpAuthorizingType)}
	detail := mapField(cfg, keyIdpDetailInput)

	for _, k := range []string{keyExtIdpPublic, keyExtIdpConfidential} {
		if m := mapField(detail, k); m != nil {
			in.clientID, in.issuerURL = strField(m, keyClientID), strField(m, keyIssuerURL)

			if secret := mapField(m, keyClientSecret); secret != nil {
				in.hasSecret = true
				in.secretArns = stringMap(mapField(secret, keyRegionalSecretArns))
			}
		}
	}

	in.idcIssuerArn = strField(mapField(cfg, keyIdcTokenIssuerCfg), keyIdcTokenIssuerArn)

	return in
}

func parseQuickRedirects(body map[string]any) (string, []string, bool) {
	cfg := mapField(body, keyQuickAuthCfg)
	if cfg == nil {
		return "", nil, false
	}

	managed := mapField(mapField(cfg, keyQuickDetailInput), keyQuickManagedPublic)

	return strField(cfg, keyQuickAuthType), strSliceField(managed, keyRedirectURIs), true
}

func idpToMap(a *AccessControlApplication, summary bool) map[string]any {
	m := map[string]any{keyIdpAuthorizingType: a.IdpType}

	detailKey := keyIdpDetail
	if summary {
		detailKey = keyIdpSummaryDetail
	}

	switch a.IdpType {
	case idpTypeExternalPublic:
		m[detailKey] = map[string]any{
			keyExtIdpPublic: map[string]any{keyClientID: a.IdpClientID, keyIssuerURL: a.IdpIssuerURL},
		}
	case idpTypeExternalConfidential:
		conf := map[string]any{keyClientID: a.IdpClientID, keyIssuerURL: a.IdpIssuerURL}

		if !summary {
			secrets := make([]map[string]any, 0, len(a.Secrets))
			for _, s := range a.Secrets {
				sm := map[string]any{
					keyClientSecretID: s.ClientSecretID,
					keyCreatedAt:      s.CreatedAt.Unix(),
					keyUpdatedAt:      s.UpdatedAt.Unix(),
				}
				if len(s.RegionalSecretManagerArns) > 0 {
					sm[keyRegionalSecretArns] = s.RegionalSecretManagerArns
				}

				if s.Description != "" {
					sm[keyDescription] = s.Description
				}

				secrets = append(secrets, sm)
			}

			conf[keyClientSecrets] = secrets
		}

		m[detailKey] = map[string]any{keyExtIdpConfidential: conf}
	}

	if a.IdcTokenIssuerArn != "" {
		m[keyIdcTokenIssuerCfg] = map[string]any{keyIdcTokenIssuerArn: a.IdcTokenIssuerArn}
	}

	return m
}

func quickToMap(a *AccessControlApplication, detailKey string) map[string]any {
	uris := a.RedirectURIs
	if uris == nil {
		uris = []string{}
	}

	return map[string]any{
		keyQuickAuthType: a.QuickType,
		detailKey: map[string]any{keyQuickManagedPublic: map[string]any{
			keyRedirectURIs: uris, keyClientID: a.QuickClientID,
		}},
	}
}

func accessControlAppToMap(a *AccessControlApplication, summary bool) map[string]any {
	m := map[string]any{
		keyApplicationID: a.ApplicationID, keyArn: a.Arn, keyName: a.Name, keyNamespace: a.Namespace,
		keyAuthenticationType: a.AuthenticationType, keyStatus: a.Status,
		keyCreatedTime: a.CreatedAt.Unix(), keyLastUpdatedTime: a.UpdatedAt.Unix(), keyTenantURL: a.TenantURL,
		keyIdpAuthorizingCfg: idpToMap(a, summary),
		keyQuickAuthCfg:      quickToMap(a, keyQuickDetail),
	}

	if a.Description != "" {
		m[keyDescription] = a.Description
	}

	if a.IdcApplicationArn != "" {
		m[keyIdcApplicationArn] = a.IdcApplicationArn
	}

	return m
}

func (h *Handler) handleCreateAccessControlApplication(c *echo.Context) error {
	body, err := readBody(c)
	if err != nil {
		return writeError(c, http.StatusBadRequest, errInvalidParam, errInvalidBody)
	}

	idp := parseIdp(body)
	quickType, uris, _ := parseQuickRedirects(body)

	a, err := h.Backend.CreateAccessControlApplication(AccessControlApplicationInput{
		ApplicationID: strField(body, keyApplicationIDQuery), Name: strField(body, keyName),
		Namespace: strField(body, keyNamespace), Description: strField(body, keyDescription),
		AuthenticationType: strField(body, keyAuthenticationType),
		IdpType:            idp.typ, IdpClientID: idp.clientID, IdpIssuerURL: idp.issuerURL,
		IdcTokenIssuerArn: idp.idcIssuerArn, IdpSecretArns: idp.secretArns, HasIdpSecret: idp.hasSecret,
		QuickType: quickType, RedirectURIs: uris,
	}, tagsFromBody(body))
	if err != nil {
		return httpErr(c, err)
	}

	resp := map[string]any{
		keyApplicationID:       a.ApplicationID,
		keyArn:                 a.Arn,
		keyAccessControlStatus: a.Status,
		keyCreatedTime:         a.CreatedAt.Unix(),
		keyTenantURL:           a.TenantURL,
		keyQuickAuthCfg:        quickToMap(a, keyQuickDetailCreate),
		keyRequestID:           reqIDPlaceholder,
		keyStatus:              http.StatusCreated,
	}
	if a.IdcApplicationArn != "" {
		resp[keyIdcApplicationArn] = a.IdcApplicationArn
	}

	return writeJSON(c, http.StatusCreated, resp)
}

func (h *Handler) handleDescribeAccessControlApplication(c *echo.Context) error {
	a, err := h.Backend.DescribeAccessControlApplication(seg(pathSegsFromCtx(c), segResID))
	if err != nil {
		return httpErr(c, err)
	}

	return writeJSON(c, http.StatusOK, map[string]any{
		keyAccessControlApp: accessControlAppToMap(a, false), keyRequestID: reqIDPlaceholder, keyStatus: http.StatusOK,
	})
}

func (h *Handler) handleListAccessControlApplications(c *echo.Context) error {
	items, next := h.Backend.ListAccessControlApplications(
		queryParam(c, "namespace"),
		maxResultsParam(c),
		nextTokenParam(c),
	)

	summaries := make([]map[string]any, 0, len(items))
	for _, a := range items {
		summaries = append(summaries, accessControlAppToMap(a, true))
	}

	resp := map[string]any{keyAccessControlApps: summaries, keyRequestID: reqIDPlaceholder, keyStatus: http.StatusOK}
	if next != "" {
		resp[keyNextToken] = next
	}

	return writeJSON(c, http.StatusOK, resp)
}

func (h *Handler) handleUpdateAccessControlApplication(c *echo.Context) error {
	body, err := readBody(c)
	if err != nil {
		return writeError(c, http.StatusBadRequest, errInvalidParam, errInvalidBody)
	}

	idp := parseIdp(body)
	_, uris, quickPresent := parseQuickRedirects(body)
	upd := AccessControlApplicationUpdate{
		HasIdp: idp.present, IdpType: idp.typ, IdpClientID: idp.clientID, IdpIssuerURL: idp.issuerURL,
		Status: strField(body, keyStatus),
	}

	if _, ok := body[keyName]; ok {
		v := strField(body, keyName)
		upd.Name = &v
	}

	if _, ok := body[keyDescription]; ok {
		v := strField(body, keyDescription)
		upd.Description = &v
	}

	if idp.present {
		upd.IdcIssuerArn = &idp.idcIssuerArn
	}

	if quickPresent {
		upd.RedirectURIs = &uris
	}

	a, err := h.Backend.UpdateAccessControlApplication(seg(pathSegsFromCtx(c), segResID), upd)
	if err != nil {
		return httpErr(c, err)
	}

	return writeJSON(c, http.StatusOK, map[string]any{
		keyApplicationID: a.ApplicationID, keyArn: a.Arn, keyAccessControlStatus: a.Status,
		keyLastUpdatedTime: a.UpdatedAt.Unix(), keyRequestID: reqIDPlaceholder, keyStatus: http.StatusOK,
	})
}

func (h *Handler) handleDeleteAccessControlApplication(c *echo.Context) error {
	id := queryParam(c, keyApplicationIDQuery)
	if id == "" {
		return writeError(c, http.StatusBadRequest, errInvalidParam, "ApplicationId is required.")
	}

	if err := h.Backend.DeleteAccessControlApplication(id); err != nil {
		return httpErr(c, err)
	}

	return writeJSON(c, http.StatusOK, map[string]any{
		keyApplicationID: id, keyRequestID: reqIDPlaceholder, keyStatus: http.StatusOK,
	})
}

func (h *Handler) handleCreateAccessControlApplicationSecret(c *echo.Context) error {
	body, err := readBody(c)
	if err != nil {
		return writeError(c, http.StatusBadRequest, errInvalidParam, errInvalidBody)
	}

	cfg := mapField(body, keyClientSecretCfg)

	s, err := h.Backend.CreateAccessControlApplicationSecret(seg(pathSegsFromCtx(c), segResID), ClientSecretInput{
		Description: strField(body, keyDescription),
		SourceType:  strField(cfg, keyClientSecretSource),
		RegionalSecretManagerArns: stringMap(
			mapField(mapField(mapField(cfg, keyClientSecretDetail), keyIdp), keyRegionalSecretArns),
		),
	})
	if err != nil {
		return httpErr(c, err)
	}

	return writeJSON(c, http.StatusCreated, map[string]any{
		keyClientSecretID: s.ClientSecretID, keyCreatedAt: s.CreatedAt.Unix(),
		keyRequestID: reqIDPlaceholder, keyStatus: http.StatusCreated,
	})
}

func (h *Handler) handleUpdateAccessControlApplicationSecret(c *echo.Context) error {
	body, err := readBody(c)
	if err != nil {
		return writeError(c, http.StatusBadRequest, errInvalidParam, errInvalidBody)
	}

	segs := pathSegsFromCtx(c)

	s, err := h.Backend.UpdateAccessControlApplicationSecret(
		seg(segs, segResID), seg(segs, segSubResID),
		stringMap(mapField(body, keyUpdateRegionalArns)), strSliceField(body, keyRemoveRegionalArns))
	if err != nil {
		return httpErr(c, err)
	}

	arns := s.RegionalSecretManagerArns
	if arns == nil {
		arns = map[string]string{}
	}

	return writeJSON(c, http.StatusOK, map[string]any{
		keyClientSecretID: s.ClientSecretID, keyUpdatedAt: s.UpdatedAt.Unix(), keyRegionalSecretArns: arns,
		keyRequestID: reqIDPlaceholder, keyStatus: http.StatusOK,
	})
}

func (h *Handler) handleDeleteAccessControlApplicationSecret(c *echo.Context) error {
	segs := pathSegsFromCtx(c)

	if err := h.Backend.DeleteAccessControlApplicationSecret(seg(segs, segResID), seg(segs, segSubResID)); err != nil {
		return httpErr(c, err)
	}

	return writeJSON(c, http.StatusOK, map[string]any{keyRequestID: reqIDPlaceholder, keyStatus: http.StatusOK})
}
