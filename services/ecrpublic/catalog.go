package ecrpublic

import "fmt"

// GetRepositoryCatalogData returns the Gallery-visible catalog metadata for a repository.
func (b *InMemoryBackend) GetRepositoryCatalogData(registryID, name string) (*CatalogData, error) {
	b.mu.RLock("GetRepositoryCatalogData")
	defer b.mu.RUnlock()

	if err := b.resolveRegistryIDLocked(registryID); err != nil {
		return nil, err
	}

	repo, err := b.repoOfTypeLocked(name, false)
	if err != nil {
		return nil, err
	}

	cd := repo.CatalogData

	return &cd, nil
}

// PutRepositoryCatalogData replaces the Gallery-visible catalog metadata for a repository.
func (b *InMemoryBackend) PutRepositoryCatalogData(
	registryID, name string, catalogData *CatalogData,
) (*CatalogData, error) {
	b.mu.Lock("PutRepositoryCatalogData")
	defer b.mu.Unlock()

	if err := b.resolveRegistryIDLocked(registryID); err != nil {
		return nil, err
	}

	repo, err := b.repoOfTypeLocked(name, false)
	if err != nil {
		return nil, err
	}

	if err = validateCatalogData(catalogData); err != nil {
		return nil, err
	}

	if catalogData != nil {
		repo.CatalogData = *catalogData
	}

	cd := repo.CatalogData

	return &cd, nil
}

// DescribeRegistries returns the public registries visible to the caller.
// This is a single-tenant emulator: it always returns exactly the caller's
// own registry, never other accounts' registries (there is no cross-account
// Gallery directory modeled here -- see PARITY.md).
func (b *InMemoryBackend) DescribeRegistries() ([]RegistryInfo, error) {
	b.mu.RLock("DescribeRegistries")
	defer b.mu.RUnlock()

	verified := b.registryVerifiedLocked()

	info := RegistryInfo{
		RegistryArn: registryARN(b.region, b.accountID),
		RegistryID:  b.accountID,
		RegistryURI: repositoryURIHost + "/" + b.registryAlias,
		Verified:    verified,
		Aliases: []RegistryAliasInfo{
			{
				Name:                 b.registryAlias,
				DefaultRegistryAlias: true,
				PrimaryRegistryAlias: true,
				Status:               "ACTIVE",
			},
		},
	}

	if verified {
		info.PremiumStatus = "ENABLED"
	}

	return []RegistryInfo{info}, nil
}

// GetRegistryCatalogData returns the account-wide Gallery display metadata.
func (b *InMemoryBackend) GetRegistryCatalogData() (RegistryCatalogData, error) {
	b.mu.RLock("GetRegistryCatalogData")
	defer b.mu.RUnlock()

	return b.registryCatalogData, nil
}

// PutRegistryCatalogData replaces the account-wide Gallery display metadata.
func (b *InMemoryBackend) PutRegistryCatalogData(displayName string) (RegistryCatalogData, error) {
	b.mu.Lock("PutRegistryCatalogData")
	defer b.mu.Unlock()

	b.registryCatalogData = RegistryCatalogData{DisplayName: displayName}

	return b.registryCatalogData, nil
}

const (
	maxAboutTextLen   = 10240
	maxUsageTextLen   = 10240
	maxDescriptionLen = 1024
	maxCatalogListLen = 50
)

func validateCatalogData(cd *CatalogData) error {
	if cd == nil {
		return nil
	}

	switch {
	case len(cd.AboutText) > maxAboutTextLen:
		return fmt.Errorf("%w: aboutText must be at most %d characters", ErrInvalidParameter, maxAboutTextLen)
	case len(cd.UsageText) > maxUsageTextLen:
		return fmt.Errorf("%w: usageText must be at most %d characters", ErrInvalidParameter, maxUsageTextLen)
	case len(cd.Description) > maxDescriptionLen:
		return fmt.Errorf("%w: description must be at most %d characters", ErrInvalidParameter, maxDescriptionLen)
	case len(cd.Architectures) > maxCatalogListLen:
		return fmt.Errorf("%w: architectures can have at most %d entries", ErrInvalidParameter, maxCatalogListLen)
	case len(cd.OperatingSystems) > maxCatalogListLen:
		return fmt.Errorf("%w: operatingSystems can have at most %d entries", ErrInvalidParameter, maxCatalogListLen)
	}

	return validateCategories(cd.Categories)
}

const maxCategories = 3

func isValidCategory(c string) bool {
	switch c {
	case "BASE_IMAGES", "APPLICATION_RUNTIMES", "DATABASES", "AI_ML", "NETWORKING", "SECURITY", "MONITORING",
		"CI_CD_TOOLS", "KUBERNETES_EXTENSIONS", "WEB_SERVERS", "STREAMING":
		return true
	default:
		return false
	}
}

func validateCategories(categories []string) error {
	if len(categories) > maxCategories {
		return fmt.Errorf("%w: categories can have at most %d entries", ErrInvalidParameter, maxCategories)
	}

	seen := make(map[string]bool, len(categories))

	for _, c := range categories {
		if !isValidCategory(c) || seen[c] {
			return fmt.Errorf("%w: invalid or duplicate category %q", ErrInvalidParameter, c)
		}

		seen[c] = true
	}

	return nil
}

// registryVerifiedLocked reports whether the registry counts as verified. The
// real verified-account badge comes from a vendor process the emulator cannot
// drive; a registry display name, which AWS only allows for verified
// accounts, stands in for it. Caller must hold b.mu.
func (b *InMemoryBackend) registryVerifiedLocked() bool {
	return b.registryCatalogData.DisplayName != ""
}
