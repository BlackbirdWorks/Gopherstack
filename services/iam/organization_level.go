package iam

import (
	"fmt"
	"slices"
)

const (
	orgFeatureIAMResources = "OrganizationIamResources"
	orgFeatureSetAll       = "ALL"
	iamServicePrincipal    = "iam.amazonaws.com"
)

// OrganizationFeatures is the result of Enable/DisableOrganizationLevelResources.
type OrganizationFeatures struct {
	OrganizationID  string
	EnabledFeatures []string
}

// SetOrganizationDirectory wires the organization lookup used by organization-scoped operations.
func (b *InMemoryBackend) SetOrganizationDirectory(d OrganizationDirectory) {
	root := b.rootBackend()
	root.orgDirectory.Store(&d)
}

func (b *InMemoryBackend) rootBackend() *InMemoryBackend {
	if b.parent != nil {
		return b.parent
	}

	return b
}

func (b *InMemoryBackend) organizationInfo() (OrganizationInfo, error) {
	p := b.rootBackend().orgDirectory.Load()
	if p == nil || *p == nil {
		return OrganizationInfo{}, fmt.Errorf("%w: the account is not part of an organization", ErrOrganizationNotFound)
	}

	info, ok := (*p).IAMOrganization()
	if !ok {
		return OrganizationInfo{}, fmt.Errorf("%w: the account is not part of an organization", ErrOrganizationNotFound)
	}

	return info, nil
}

func (b *InMemoryBackend) requireManagementAccount() (OrganizationInfo, error) {
	info, err := b.organizationInfo()
	if err != nil {
		return info, err
	}

	if b.AccountID() != info.ManagementAccountID {
		return info, fmt.Errorf("%w: only the organization's management account can call this operation",
			ErrCallerNotManagementAccount)
	}

	return info, nil
}

func (b *InMemoryBackend) requireOrgAdmin() error {
	info, err := b.organizationInfo()
	if err != nil {
		return err
	}

	acct := b.AccountID()
	if acct == info.ManagementAccountID || slices.Contains(info.DelegatedAdminAccountIDs, acct) {
		return nil
	}

	return fmt.Errorf("%w: only the management account or a delegated administrator can call this operation",
		ErrAccountNotManagementOrDelegatedAdmin)
}

func (b *InMemoryBackend) allBackends() []*InMemoryBackend {
	root := b.rootBackend()

	return append([]*InMemoryBackend{root}, root.shardList()...)
}

func (b *InMemoryBackend) hasOrganizationScopedResources() bool {
	for _, bk := range b.allBackends() {
		bk.mu.RLock("hasOrganizationScopedResources")

		found := slices.ContainsFunc(bk.wiProviders.All(), func(p *WorkloadIdentityProvider) bool {
			return p.ResourceScope == wiScopeOrganization
		}) || slices.ContainsFunc(bk.wiTemplates.All(), func(t *WorkloadIdentityTemplate) bool {
			return t.ResourceScope == wiScopeOrganization
		})

		bk.mu.RUnlock()

		if found {
			return true
		}
	}

	return false
}

// EnableOrganizationLevelResources lets the organization own workload identity providers and templates.
func (b *InMemoryBackend) EnableOrganizationLevelResources() (OrganizationFeatures, error) {
	info, err := b.requireManagementAccount()
	if err != nil {
		return OrganizationFeatures{}, err
	}

	if info.FeatureSet != orgFeatureSetAll {
		return OrganizationFeatures{}, fmt.Errorf(
			"%w: the organization must have all features enabled", ErrOrganizationNotInAllFeaturesMode)
	}

	if !info.IAMTrustedAccess {
		return OrganizationFeatures{}, fmt.Errorf(
			"%w: trusted access for IAM is not enabled in Organizations", ErrServiceAccessNotEnabled)
	}

	root := b.rootBackend()

	root.orgMu.Lock("EnableOrganizationLevelResources")
	defer root.orgMu.Unlock()

	if root.orgIAMResources.Load() {
		return OrganizationFeatures{}, fmt.Errorf(
			"%w: organization-level resources are already enabled", ErrFeatureEnabled)
	}

	root.orgIAMResources.Store(true)

	return OrganizationFeatures{OrganizationID: info.ID, EnabledFeatures: []string{orgFeatureIAMResources}}, nil
}

// DisableOrganizationLevelResources returns the organization to its default state.
func (b *InMemoryBackend) DisableOrganizationLevelResources() (OrganizationFeatures, error) {
	info, err := b.requireManagementAccount()
	if err != nil {
		return OrganizationFeatures{}, err
	}

	root := b.rootBackend()

	root.orgMu.Lock("DisableOrganizationLevelResources")
	defer root.orgMu.Unlock()

	if !root.orgIAMResources.Load() {
		return OrganizationFeatures{}, fmt.Errorf(
			"%w: organization-level resources are not enabled", ErrFeatureDisabled)
	}

	if b.hasOrganizationScopedResources() {
		return OrganizationFeatures{}, fmt.Errorf(
			"%w: delete the organization's workload identity providers and templates first",
			ErrOrganizationLevelResourcesExist)
	}

	root.orgIAMResources.Store(false)

	return OrganizationFeatures{OrganizationID: info.ID, EnabledFeatures: []string{}}, nil
}
