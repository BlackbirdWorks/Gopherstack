package quicksight

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
)

const (
	acaAuthTypeOIDC = "OIDC"

	acaStatusEnabled  = "ENABLED"
	acaStatusDisabled = "DISABLED"

	idpTypeExternalPublic       = "EXTERNAL_IDP_PUBLIC_AUTH_CODE"
	idpTypeExternalConfidential = "EXTERNAL_IDP_CONFIDENTIAL_AUTH_CODE"
	idpTypeQuickManaged         = "QUICK_MANAGED_AUTH_CODE"
	idpTypeIdc                  = "IDC_AUTH_CODE"

	quickAuthTypeManagedPublic = "QUICK_MANAGED_PUBLIC_AUTH_CODE"
	clientSecretSourceIdp      = "IDP_PROVIDED"

	shortIDHexLen = 12
)

func accessControlApplicationKey(accountID, id string) string { return accountID + "/" + id }

type storedClientSecret struct {
	CreatedAt                 time.Time         `json:"createdAt"`
	UpdatedAt                 time.Time         `json:"updatedAt"`
	RegionalSecretManagerArns map[string]string `json:"regionalSecretManagerArns,omitempty"`
	ClientSecretID            string            `json:"clientSecretId"`
	Description               string            `json:"description,omitempty"`
}

type storedAccessControlApplication struct {
	CreatedAt          time.Time            `json:"createdAt"`
	UpdatedAt          time.Time            `json:"updatedAt"`
	ApplicationID      string               `json:"applicationId"`
	Arn                string               `json:"arn"`
	Name               string               `json:"name"`
	Namespace          string               `json:"namespace"`
	Description        string               `json:"description,omitempty"`
	AuthenticationType string               `json:"authenticationType"`
	Status             string               `json:"status"`
	TenantURL          string               `json:"tenantUrl"`
	IdcApplicationArn  string               `json:"idcApplicationArn,omitempty"`
	IdpType            string               `json:"idpType"`
	IdpClientID        string               `json:"idpClientId,omitempty"`
	IdpIssuerURL       string               `json:"idpIssuerUrl,omitempty"`
	IdcTokenIssuerArn  string               `json:"idcTrustedTokenIssuerArn,omitempty"`
	QuickType          string               `json:"quickAuthenticationType"`
	QuickClientID      string               `json:"quickClientId"`
	RedirectURIs       []string             `json:"redirectUris,omitempty"`
	Secrets            []storedClientSecret `json:"secrets,omitempty"`
}

// AccessControlApplication is a registered OAuth/OIDC application.
type AccessControlApplication = storedAccessControlApplication

// AccessControlApplicationInput carries the create request members.
type AccessControlApplicationInput struct {
	IdpSecretArns      map[string]string
	ApplicationID      string
	Name               string
	Namespace          string
	Description        string
	AuthenticationType string
	IdpType            string
	IdpClientID        string
	IdpIssuerURL       string
	IdcTokenIssuerArn  string
	QuickType          string
	RedirectURIs       []string
	HasIdpSecret       bool
}

// AccessControlApplicationUpdate carries the update request members; nil pointers are left unchanged.
type AccessControlApplicationUpdate struct {
	Name         *string
	Description  *string
	IdpType      string
	IdpClientID  string
	IdpIssuerURL string
	IdcIssuerArn *string
	RedirectURIs *[]string
	Status       string
	HasIdp       bool
}

func (b *InMemoryBackend) tenantURL(kind, id string) string {
	return fmt.Sprintf("https://%s.%s.quicksight.aws.amazon.com/%s/%s", b.accountID, b.region, kind, id)
}

func cloneApp(a *storedAccessControlApplication) *AccessControlApplication {
	cp := *a
	cp.RedirectURIs = slices.Clone(a.RedirectURIs)
	cp.Secrets = make([]storedClientSecret, len(a.Secrets))

	for i, s := range a.Secrets {
		s.RegionalSecretManagerArns = maps.Clone(s.RegionalSecretManagerArns)
		cp.Secrets[i] = s
	}

	return &cp
}

func validateIdp(t, clientID, issuer string) error {
	switch t {
	case idpTypeExternalPublic, idpTypeExternalConfidential:
		if clientID == "" || issuer == "" {
			return fmt.Errorf("%w: %s requires ClientId and IssuerUrl", ErrValidation, t)
		}
	case idpTypeQuickManaged, idpTypeIdc:
	default:
		return fmt.Errorf("%w: IdpAuthorizingType %q is not valid", ErrValidation, t)
	}

	return nil
}

func (b *InMemoryBackend) newSecretLocked(desc string, arns map[string]string, now time.Time) storedClientSecret {
	return storedClientSecret{
		ClientSecretID: awsid.NewN("", shortIDHexLen), Description: desc,
		RegionalSecretManagerArns: maps.Clone(arns), CreatedAt: now, UpdatedAt: now,
	}
}

// CreateAccessControlApplication registers an application.
func (b *InMemoryBackend) CreateAccessControlApplication(
	in AccessControlApplicationInput,
	tags map[string]string,
) (*AccessControlApplication, error) {
	if in.ApplicationID == "" || in.Name == "" {
		return nil, fmt.Errorf("%w: ApplicationId and Name are required", ErrValidation)
	}

	if in.AuthenticationType != acaAuthTypeOIDC {
		return nil, fmt.Errorf("%w: AuthenticationType must be %s", ErrValidation, acaAuthTypeOIDC)
	}

	if err := validateIdp(in.IdpType, in.IdpClientID, in.IdpIssuerURL); err != nil {
		return nil, err
	}

	if in.QuickType != quickAuthTypeManagedPublic {
		return nil, fmt.Errorf("%w: QuickAuthenticationType must be %s", ErrValidation, quickAuthTypeManagedPublic)
	}

	b.mu.Lock("CreateAccessControlApplication")
	defer b.mu.Unlock()

	if !b.namespaces.Has(nsKey(b.accountID, in.Namespace)) {
		return nil, ErrNamespaceNotFound
	}

	key := accessControlApplicationKey(b.accountID, in.ApplicationID)
	if b.accessControlApps.Has(key) {
		return nil, fmt.Errorf("%w: application %s already exists", ErrAccessControlApplicationExists, in.ApplicationID)
	}

	now := time.Now().UTC()
	a := &storedAccessControlApplication{
		CreatedAt: now, UpdatedAt: now, ApplicationID: in.ApplicationID,
		Arn:  b.buildARN("access-control-application", in.ApplicationID),
		Name: in.Name, Namespace: in.Namespace, Description: in.Description,
		AuthenticationType: in.AuthenticationType, Status: acaStatusEnabled,
		TenantURL: b.tenantURL("access-control", in.ApplicationID),
		IdpType:   in.IdpType, IdpClientID: in.IdpClientID, IdpIssuerURL: in.IdpIssuerURL,
		IdcTokenIssuerArn: in.IdcTokenIssuerArn, QuickType: in.QuickType,
		QuickClientID: awsid.NewN("", clientIDHexLen), RedirectURIs: slices.Clone(in.RedirectURIs),
	}

	if in.IdpType == idpTypeIdc || in.IdcTokenIssuerArn != "" {
		a.IdcApplicationArn = arn.Build(
			"sso",
			"",
			b.accountID,
			"application/ssoins-"+awsid.NewN("", shortIDHexLen)+"/apl-"+awsid.NewN("", shortIDHexLen),
		)
	}

	if in.HasIdpSecret && in.IdpType == idpTypeExternalConfidential {
		a.Secrets = append(a.Secrets, b.newSecretLocked("", in.IdpSecretArns, now))
	}

	b.accessControlApps.Put(a)

	if len(tags) > 0 {
		b.tags[a.Arn] = maps.Clone(tags)
	}

	return cloneApp(a), nil
}

const clientIDHexLen = 26

// DescribeAccessControlApplication returns one application.
func (b *InMemoryBackend) DescribeAccessControlApplication(id string) (*AccessControlApplication, error) {
	b.mu.RLock("DescribeAccessControlApplication")
	defer b.mu.RUnlock()

	a, ok := b.accessControlApps.Get(accessControlApplicationKey(b.accountID, id))
	if !ok {
		return nil, fmt.Errorf("%w: application %s not found", ErrAccessControlApplicationNotFound, id)
	}

	return cloneApp(a), nil
}

// ListAccessControlApplications lists applications, optionally in one namespace, ordered by ID.
func (b *InMemoryBackend) ListAccessControlApplications(
	namespace string,
	maxResults int32,
	nextToken string,
) ([]*AccessControlApplication, string) {
	b.mu.RLock("ListAccessControlApplications")
	defer b.mu.RUnlock()

	var all []*AccessControlApplication

	for _, a := range b.accessControlApps.All() {
		if namespace == "" || a.Namespace == namespace {
			all = append(all, cloneApp(a))
		}
	}

	sort.Slice(all, func(i, j int) bool { return all[i].ApplicationID < all[j].ApplicationID })

	return paginateOffset(all, maxResults, nextToken)
}

// UpdateAccessControlApplication changes an application's settings.
func (b *InMemoryBackend) UpdateAccessControlApplication(
	id string,
	upd AccessControlApplicationUpdate,
) (*AccessControlApplication, error) {
	if upd.Status != "" && upd.Status != acaStatusEnabled && upd.Status != acaStatusDisabled {
		return nil, fmt.Errorf("%w: Status %q is not valid", ErrValidation, upd.Status)
	}

	if upd.HasIdp {
		if err := validateIdp(upd.IdpType, upd.IdpClientID, upd.IdpIssuerURL); err != nil {
			return nil, err
		}
	}

	b.mu.Lock("UpdateAccessControlApplication")
	defer b.mu.Unlock()

	a, ok := b.accessControlApps.Get(accessControlApplicationKey(b.accountID, id))
	if !ok {
		return nil, fmt.Errorf("%w: application %s not found", ErrAccessControlApplicationNotFound, id)
	}

	if upd.Name != nil {
		a.Name = *upd.Name
	}

	if upd.Description != nil {
		a.Description = *upd.Description
	}

	if upd.HasIdp {
		a.IdpType, a.IdpClientID, a.IdpIssuerURL = upd.IdpType, upd.IdpClientID, upd.IdpIssuerURL
		if upd.IdpType != idpTypeExternalConfidential {
			a.Secrets = nil
		}
	}

	if upd.IdcIssuerArn != nil {
		a.IdcTokenIssuerArn = *upd.IdcIssuerArn
	}

	if upd.RedirectURIs != nil {
		a.RedirectURIs = slices.Clone(*upd.RedirectURIs)
	}

	if upd.Status != "" {
		a.Status = upd.Status
	}

	a.UpdatedAt = time.Now().UTC()

	return cloneApp(a), nil
}

// DeleteAccessControlApplication removes an application and its connector associations.
func (b *InMemoryBackend) DeleteAccessControlApplication(id string) error {
	b.mu.Lock("DeleteAccessControlApplication")
	defer b.mu.Unlock()

	key := accessControlApplicationKey(b.accountID, id)

	a, ok := b.accessControlApps.Get(key)
	if !ok {
		return fmt.Errorf("%w: application %s not found", ErrAccessControlApplicationNotFound, id)
	}

	for _, c := range b.inboundConnectors.All() {
		c.Associations = slices.DeleteFunc(c.Associations, func(x storedConnectorAssociation) bool {
			return x.ApplicationArn == a.Arn
		})
	}

	b.accessControlApps.Delete(key)
	delete(b.tags, a.Arn)

	return nil
}

// ClientSecretInput carries a secret's create request members.
type ClientSecretInput struct {
	RegionalSecretManagerArns map[string]string
	Description               string
	SourceType                string
}

// CreateAccessControlApplicationSecret adds a client secret to a confidential application.
func (b *InMemoryBackend) CreateAccessControlApplicationSecret(
	appID string,
	in ClientSecretInput,
) (storedClientSecret, error) {
	if in.SourceType != clientSecretSourceIdp {
		return storedClientSecret{}, fmt.Errorf(
			"%w: ClientSecretSourceType must be %s",
			ErrValidation,
			clientSecretSourceIdp,
		)
	}

	b.mu.Lock("CreateAccessControlApplicationSecret")
	defer b.mu.Unlock()

	a, ok := b.accessControlApps.Get(accessControlApplicationKey(b.accountID, appID))
	if !ok {
		return storedClientSecret{}, fmt.Errorf(
			"%w: application %s not found",
			ErrAccessControlApplicationNotFound,
			appID,
		)
	}

	if a.IdpType != idpTypeExternalConfidential {
		return storedClientSecret{}, fmt.Errorf("%w: only %s applications hold client secrets",
			ErrStateConflict, idpTypeExternalConfidential)
	}

	s := b.newSecretLocked(in.Description, in.RegionalSecretManagerArns, time.Now().UTC())
	a.Secrets = append(a.Secrets, s)
	a.UpdatedAt = s.CreatedAt

	return s, nil
}

func (b *InMemoryBackend) secretLocked(appID, secretID string) (*storedAccessControlApplication, int, error) {
	a, ok := b.accessControlApps.Get(accessControlApplicationKey(b.accountID, appID))
	if !ok {
		return nil, 0, fmt.Errorf("%w: application %s not found", ErrAccessControlApplicationNotFound, appID)
	}

	i := slices.IndexFunc(a.Secrets, func(s storedClientSecret) bool { return s.ClientSecretID == secretID })
	if i < 0 {
		return nil, 0, fmt.Errorf("%w: client secret %s not found", ErrClientSecretNotFound, secretID)
	}

	return a, i, nil
}

// UpdateAccessControlApplicationSecret merges and removes a secret's regional Secrets Manager ARNs.
func (b *InMemoryBackend) UpdateAccessControlApplicationSecret(
	appID, secretID string,
	set map[string]string,
	remove []string,
) (storedClientSecret, error) {
	b.mu.Lock("UpdateAccessControlApplicationSecret")
	defer b.mu.Unlock()

	a, i, err := b.secretLocked(appID, secretID)
	if err != nil {
		return storedClientSecret{}, err
	}

	s := &a.Secrets[i]
	if s.RegionalSecretManagerArns == nil {
		s.RegionalSecretManagerArns = map[string]string{}
	}

	for _, r := range remove {
		delete(s.RegionalSecretManagerArns, r)
	}

	maps.Copy(s.RegionalSecretManagerArns, set)
	s.UpdatedAt = time.Now().UTC()

	out := *s
	out.RegionalSecretManagerArns = maps.Clone(s.RegionalSecretManagerArns)

	return out, nil
}

// DeleteAccessControlApplicationSecret removes one client secret.
func (b *InMemoryBackend) DeleteAccessControlApplicationSecret(appID, secretID string) error {
	b.mu.Lock("DeleteAccessControlApplicationSecret")
	defer b.mu.Unlock()

	a, i, err := b.secretLocked(appID, secretID)
	if err != nil {
		return err
	}

	a.Secrets = slices.Delete(a.Secrets, i, i+1)

	return nil
}
