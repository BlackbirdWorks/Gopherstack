package iam

import (
	"encoding/json/v2"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	"github.com/blackbirdworks/gopherstack/pkgs/page"
	"github.com/blackbirdworks/gopherstack/pkgs/strs"
)

const (
	wiMaxNameLen        = 128
	wiMaxDescriptionLen = 1000
	wiMaxPolicyLen      = 20480
	wiDeletionTTL       = 24 * time.Hour
)

var (
	wiNameRe   = regexp.MustCompile(`^[\w+=,.@-]+$`)
	wiDomainRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$`)
)

func wiJWTSigners() []struct{ signingAlgorithm, keyAlgorithm string } {
	return []struct{ signingAlgorithm, keyAlgorithm string }{
		{"RS256", "RSA_2048"},
		{"ES256", "EC_prime256v1"},
	}
}

func (b *InMemoryBackend) wiNow() time.Time {
	if b.clock != nil {
		return b.clock().UTC()
	}

	return time.Now().UTC()
}

func validateWIProviderInput(in *CreateWorkloadIdentityProviderInput) error {
	if in.ProviderName == "" || len(in.ProviderName) > wiMaxNameLen || !wiNameRe.MatchString(in.ProviderName) {
		return fmt.Errorf("%w: ProviderName must be 1-%d characters of [\\w+=,.@-]", ErrInvalidInput, wiMaxNameLen)
	}

	if in.ResourceScope == "" {
		in.ResourceScope = wiScopeAccount
	}

	if in.ResourceScope != wiScopeAccount && in.ResourceScope != wiScopeOrganization {
		return fmt.Errorf("%w: ResourceScope %q is not valid", ErrInvalidInput, in.ResourceScope)
	}

	if len(in.Description) > wiMaxDescriptionLen {
		return fmt.Errorf("%w: Description must be at most %d characters", ErrInvalidInput, wiMaxDescriptionLen)
	}

	switch in.Scheme {
	case wiSchemeSpiffe:
		if in.WorkloadIdentityDomain == "" {
			return fmt.Errorf("%w: WorkloadIdentityDomain is required when Scheme is SPIFFE", ErrInvalidInput)
		}

		if !wiDomainRe.MatchString(in.WorkloadIdentityDomain) {
			return fmt.Errorf("%w: WorkloadIdentityDomain must use lowercase characters only", ErrInvalidInput)
		}
	case wiSchemeNone:
		if in.WorkloadIdentityDomain != "" {
			return fmt.Errorf("%w: WorkloadIdentityDomain is not allowed when Scheme is NONE", ErrInvalidInput)
		}
	default:
		return fmt.Errorf("%w: Scheme %q is not valid", ErrInvalidInput, in.Scheme)
	}

	return checkTagLimit(nil, in.Tags)
}

func cloneSigners(in []WorkloadIdentitySigner) []WorkloadIdentitySigner {
	if in == nil {
		return nil
	}

	out := make([]WorkloadIdentitySigner, len(in))

	for i, s := range in {
		out[i] = s

		if s.EndSigningTime != nil {
			t := *s.EndSigningTime
			out[i].EndSigningTime = &t
		}

		if s.DiscoveryExpirationTime != nil {
			t := *s.DiscoveryExpirationTime
			out[i].DiscoveryExpirationTime = &t
		}
	}

	return out
}

func cloneWIProvider(p *WorkloadIdentityProvider) *WorkloadIdentityProvider {
	cp := *p
	cp.Tags = maps.Clone(p.Tags)
	cp.JWTSigners = cloneSigners(p.JWTSigners)
	cp.X509Signers = cloneSigners(p.X509Signers)

	return &cp
}

func (b *InMemoryBackend) wiProviderArn(name string) string {
	return arn.Build("iam", "", b.accountID, "workload-identity-provider/"+name)
}

// beginOrgScopedWrite pins the organization-level resources feature on for the
// duration of the returned release func and checks the caller may own
// organization-scoped resources.
func (b *InMemoryBackend) beginOrgScopedWrite() (func(), error) {
	root := b.rootBackend()

	root.orgMu.RLock("beginOrgScopedWrite")

	if !root.orgIAMResources.Load() {
		root.orgMu.RUnlock()

		return nil, fmt.Errorf("%w: organization-level resources are not enabled", ErrFeatureDisabled)
	}

	if err := b.requireOrgAdmin(); err != nil {
		root.orgMu.RUnlock()

		return nil, err
	}

	return root.orgMu.RUnlock, nil
}

func (b *InMemoryBackend) orgProviderNameTaken(name string) bool {
	for _, bk := range b.allBackends() {
		bk.mu.RLock("orgProviderNameTaken")

		taken := slices.ContainsFunc(bk.wiProviders.All(), func(p *WorkloadIdentityProvider) bool {
			return p.ResourceScope == wiScopeOrganization && p.ProviderName == name
		})

		bk.mu.RUnlock()

		if taken {
			return true
		}
	}

	return false
}

// CreateWorkloadIdentityProvider creates a provider with its IAM-managed JWT signers.
func (b *InMemoryBackend) CreateWorkloadIdentityProvider(
	in CreateWorkloadIdentityProviderInput,
) (*WorkloadIdentityProviderDetail, error) {
	if err := validateWIProviderInput(&in); err != nil {
		return nil, err
	}

	if in.ResourceScope == wiScopeOrganization {
		release, err := b.beginOrgScopedWrite()
		if err != nil {
			return nil, err
		}

		defer release()

		if b.orgProviderNameTaken(in.ProviderName) {
			return nil, fmt.Errorf("%w: workload identity provider %q already exists",
				ErrWorkloadIdentityAlreadyExists, in.ProviderName)
		}
	}

	b.mu.Lock("CreateWorkloadIdentityProvider")
	defer b.mu.Unlock()

	providerArn := b.wiProviderArn(in.ProviderName)

	if b.wiProviderNameTakenLocked(in.ProviderName) {
		return nil, fmt.Errorf("%w: workload identity provider %q already exists",
			ErrWorkloadIdentityAlreadyExists, in.ProviderName)
	}

	now := b.wiNow()

	p := WorkloadIdentityProvider{
		Arn:                    providerArn,
		ProviderID:             newID("WIP"),
		ProviderName:           in.ProviderName,
		Scheme:                 in.Scheme,
		ResourceScope:          in.ResourceScope,
		Description:            in.Description,
		WorkloadIdentityDomain: in.WorkloadIdentityDomain,
		CreateDate:             now,
		Tags:                   maps.Clone(in.Tags),
	}

	for _, j := range wiJWTSigners() {
		p.JWTSigners = append(p.JWTSigners, WorkloadIdentitySigner{
			StartSigningTime: now,
			SigningAlgorithm: j.signingAlgorithm,
			KeyAlgorithm:     j.keyAlgorithm,
		})
	}

	b.wiProviders.Put(&p)

	return &WorkloadIdentityProviderDetail{WorkloadIdentityProvider: *cloneWIProvider(&p)}, nil
}

func (b *InMemoryBackend) wiProviderNameTakenLocked(name string) bool {
	return slices.ContainsFunc(b.wiProviders.All(), func(p *WorkloadIdentityProvider) bool {
		return p.ProviderName == name
	})
}

// providerOwner returns the backend holding the provider named by providerArn.
// Another account's provider is visible only when organization-scoped, and only
// the management account or a delegated administrator may modify one.
func (b *InMemoryBackend) providerOwner(providerArn string, write bool) (*InMemoryBackend, error) {
	acct, ok := arnAccountID(providerArn)
	if !ok || !strings.Contains(providerArn, ":workload-identity-provider/") {
		return nil, fmt.Errorf("%w: %q is not a workload identity provider ARN", ErrInvalidInput, providerArn)
	}

	owner := b

	if acct != b.AccountID() {
		s, exists := b.existingShard(acct)
		if !exists {
			return nil, wiProviderNotFound(providerArn)
		}

		owner = s
	}

	owner.mu.RLock("providerOwner")
	p, found := owner.wiProviders.Get(providerArn)

	var scope string
	if found {
		scope = p.ResourceScope
	}

	owner.mu.RUnlock()

	if !found || (owner != b && scope != wiScopeOrganization) {
		return nil, wiProviderNotFound(providerArn)
	}

	if write && scope == wiScopeOrganization {
		if err := b.requireOrgAdmin(); err != nil {
			return nil, err
		}
	}

	return owner, nil
}

func wiProviderNotFound(providerArn string) error {
	return fmt.Errorf("%w: workload identity provider %q not found", ErrWorkloadIdentityNotFound, providerArn)
}

// GetWorkloadIdentityProvider returns a provider by ARN.
func (b *InMemoryBackend) GetWorkloadIdentityProvider(providerArn string) (*WorkloadIdentityProviderDetail, error) {
	owner, err := b.providerOwner(providerArn, false)
	if err != nil {
		return nil, err
	}

	owner.mu.RLock("GetWorkloadIdentityProvider")
	defer owner.mu.RUnlock()

	p, ok := owner.wiProviders.Get(providerArn)
	if !ok {
		return nil, wiProviderNotFound(providerArn)
	}

	cp := cloneWIProvider(p)

	return &WorkloadIdentityProviderDetail{WorkloadIdentityProvider: *cp, ActiveX509: owner.x509Views(cp, false)}, nil
}

// ListWorkloadIdentityProviders lists the providers of one collection ordered by ARN.
func (b *InMemoryBackend) ListWorkloadIdentityProviders(
	scope, marker string, maxItems int,
) (page.Page[WorkloadIdentityProvider], error) {
	switch scope {
	case "":
		scope = wiScopeAccount
	case wiScopeAccount, wiScopeOrganization:
	default:
		return page.Page[WorkloadIdentityProvider]{}, fmt.Errorf(
			"%w: ResourceScope %q is not valid",
			ErrInvalidInput,
			scope,
		)
	}

	var items []WorkloadIdentityProvider

	collect := func(bk *InMemoryBackend) {
		bk.mu.RLock("ListWorkloadIdentityProviders")
		defer bk.mu.RUnlock()

		for _, p := range bk.wiProviders.All() {
			if p.ResourceScope == scope {
				items = append(items, *cloneWIProvider(p))
			}
		}
	}

	if scope == wiScopeOrganization {
		if _, err := b.organizationInfo(); err != nil {
			return page.Page[WorkloadIdentityProvider]{}, err
		}

		for _, bk := range b.allBackends() {
			collect(bk)
		}
	} else {
		collect(b)
	}

	slices.SortFunc(items, func(x, y WorkloadIdentityProvider) int { return strings.Compare(x.Arn, y.Arn) })

	return page.New(items, marker, maxItems, iamDefaultMaxItems), nil
}

func (b *InMemoryBackend) templatesReferencing(providerArn string) bool {
	for _, bk := range b.allBackends() {
		bk.mu.RLock("templatesReferencing")

		found := slices.ContainsFunc(bk.wiTemplates.All(), func(t *WorkloadIdentityTemplate) bool {
			return t.ProviderArn == providerArn
		})

		bk.mu.RUnlock()

		if found {
			return true
		}
	}

	return false
}

// DeleteWorkloadIdentityProvider deletes an empty provider and returns the deletion task ID.
func (b *InMemoryBackend) DeleteWorkloadIdentityProvider(providerArn string) (string, error) {
	owner, err := b.providerOwner(providerArn, true)
	if err != nil {
		return "", err
	}

	if b.templatesReferencing(providerArn) {
		return "", fmt.Errorf("%w: workload identity templates still reference provider %q",
			ErrDeleteConflict, providerArn)
	}

	owner.mu.Lock("DeleteWorkloadIdentityProvider")

	p, ok := owner.wiProviders.Get(providerArn)
	if !ok {
		owner.mu.Unlock()

		return "", wiProviderNotFound(providerArn)
	}

	if len(p.X509Signers) > 0 {
		owner.mu.Unlock()

		return "", fmt.Errorf("%w: delete the X.509 outbound signers of provider %q first",
			ErrDeleteConflict, providerArn)
	}

	owner.wiProviders.Delete(providerArn)
	owner.mu.Unlock()

	b.mu.Lock("DeleteWorkloadIdentityProvider")
	defer b.mu.Unlock()

	now := b.wiNow()
	b.pruneWIDeletionsLocked(now)

	task := WorkloadIdentityDeletion{TaskID: awsid.New("wip-task-"), ProviderArn: providerArn, CreatedAt: now}
	b.wiDeletions.Put(&task)

	return task.TaskID, nil
}

func (b *InMemoryBackend) pruneWIDeletionsLocked(now time.Time) {
	for _, t := range b.wiDeletions.All() {
		if now.Sub(t.CreatedAt) >= wiDeletionTTL {
			b.wiDeletions.Delete(t.TaskID)
		}
	}
}

// GetWorkloadIdentityProviderDeletionStatus returns the provider ARN and status of a deletion.
func (b *InMemoryBackend) GetWorkloadIdentityProviderDeletionStatus(taskID string) (string, string, error) {
	b.mu.Lock("GetWorkloadIdentityProviderDeletionStatus")
	defer b.mu.Unlock()

	b.pruneWIDeletionsLocked(b.wiNow())

	t, ok := b.wiDeletions.Get(taskID)
	if !ok {
		return "", "", fmt.Errorf("%w: deletion task %q not found", ErrWorkloadIdentityNotFound, taskID)
	}

	return t.ProviderArn, wiStatusSucceeded, nil
}

func validateWIResourcePolicy(doc string) error {
	if doc == "" || len(doc) > wiMaxPolicyLen {
		return fmt.Errorf("%w: PolicyDocument must be 1-%d characters", ErrMalformedPolicyDocument, wiMaxPolicyLen)
	}

	var top map[string]any
	if err := json.Unmarshal([]byte(doc), &top, jsonx.V1()); err != nil {
		return fmt.Errorf("%w: policy document must be a JSON object", ErrMalformedPolicyDocument)
	}

	if _, ok := top["Statement"]; !ok {
		return fmt.Errorf("%w: policy document must contain a Statement element", ErrMalformedPolicyDocument)
	}

	return nil
}

// PutWorkloadIdentityProviderResourcePolicy sets or replaces the provider's resource policy.
func (b *InMemoryBackend) PutWorkloadIdentityProviderResourcePolicy(providerArn, doc string) error {
	if err := validateWIResourcePolicy(doc); err != nil {
		return err
	}

	return b.mutateWIProvider(providerArn, "PutWorkloadIdentityProviderResourcePolicy",
		func(p *WorkloadIdentityProvider) error {
			p.ResourcePolicy = doc

			return nil
		})
}

// GetWorkloadIdentityProviderResourcePolicy returns the provider's resource policy.
func (b *InMemoryBackend) GetWorkloadIdentityProviderResourcePolicy(providerArn string) (string, error) {
	p, err := b.GetWorkloadIdentityProvider(providerArn)
	if err != nil {
		return "", err
	}

	if p.ResourcePolicy == "" {
		return "", fmt.Errorf("%w: workload identity provider %q has no resource policy",
			ErrWorkloadIdentityNotFound, providerArn)
	}

	return p.ResourcePolicy, nil
}

// DeleteWorkloadIdentityProviderResourcePolicy removes the provider's resource policy.
func (b *InMemoryBackend) DeleteWorkloadIdentityProviderResourcePolicy(providerArn string) error {
	return b.mutateWIProvider(providerArn, "DeleteWorkloadIdentityProviderResourcePolicy",
		func(p *WorkloadIdentityProvider) error {
			p.ResourcePolicy = ""

			return nil
		})
}

// mutateWIProvider applies fn to the provider under its owner's write lock.
func (b *InMemoryBackend) mutateWIProvider(
	providerArn, op string, fn func(*WorkloadIdentityProvider) error,
) error {
	owner, err := b.providerOwner(providerArn, true)
	if err != nil {
		return err
	}

	owner.mu.Lock(op)
	defer owner.mu.Unlock()

	p, ok := owner.wiProviders.Get(providerArn)
	if !ok {
		return wiProviderNotFound(providerArn)
	}

	if fnErr := fn(p); fnErr != nil {
		return fnErr
	}

	owner.wiProviders.Put(p)

	return nil
}

// mergeWITags adds tags to existing, rejecting keys that differ only in case.
func mergeWITags(existing, add map[string]string) (map[string]string, error) {
	if err := checkTagLimit(existing, add); err != nil {
		return nil, err
	}

	merged := maps.Clone(existing)
	if merged == nil {
		merged = make(map[string]string, len(add))
	}

	for k, v := range add {
		for e := range merged {
			if e != k && strs.Equal(e, k) {
				return nil, fmt.Errorf("%w: tag keys %q and %q differ only in case", ErrInvalidInput, e, k)
			}
		}

		merged[k] = v
	}

	return merged, nil
}

// TagWorkloadIdentityProvider adds tags to a provider.
func (b *InMemoryBackend) TagWorkloadIdentityProvider(providerArn string, tags map[string]string) error {
	return b.mutateWIProvider(providerArn, "TagWorkloadIdentityProvider", func(p *WorkloadIdentityProvider) error {
		merged, err := mergeWITags(p.Tags, tags)
		if err != nil {
			return err
		}

		p.Tags = merged

		return nil
	})
}

// UntagWorkloadIdentityProvider removes tag keys from a provider.
func (b *InMemoryBackend) UntagWorkloadIdentityProvider(providerArn string, keys []string) error {
	return b.mutateWIProvider(providerArn, "UntagWorkloadIdentityProvider", func(p *WorkloadIdentityProvider) error {
		for _, k := range keys {
			delete(p.Tags, k)
		}

		return nil
	})
}

// ListWorkloadIdentityProviderTags returns the provider's tags.
func (b *InMemoryBackend) ListWorkloadIdentityProviderTags(providerArn string) (map[string]string, error) {
	p, err := b.GetWorkloadIdentityProvider(providerArn)
	if err != nil {
		return nil, err
	}

	return p.Tags, nil
}
