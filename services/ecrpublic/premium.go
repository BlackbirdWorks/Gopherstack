package ecrpublic

import (
	"fmt"
	"slices"
	"sort"
	"time"
)

const (
	repositoryTypeFree    = "FREE"
	repositoryTypePremium = "PREMIUM"

	stateDraft     = "DRAFT"
	stateAvailable = "AVAILABLE"
	stateHidden    = "HIDDEN"

	maxMarketplaceProducts = 5
	maxProductIDLen        = 255
)

func validateRepositoryType(t string) error {
	if t != repositoryTypeFree && t != repositoryTypePremium {
		return fmt.Errorf("%w: repositoryType must be FREE or PREMIUM", ErrInvalidParameter)
	}

	return nil
}

func validateProducts(products []string) error {
	if len(products) < 1 || len(products) > maxMarketplaceProducts {
		return fmt.Errorf("%w: marketplaceProducts must contain between 1 and %d entries",
			ErrInvalidParameter, maxMarketplaceProducts)
	}

	seen := make(map[string]bool, len(products))

	for _, p := range products {
		if p == "" || len(p) > maxProductIDLen || seen[p] {
			return fmt.Errorf("%w: marketplaceProducts must be unique, non-empty product IDs", ErrInvalidParameter)
		}

		seen[p] = true
	}

	return nil
}

func copyRepository(r *Repository) *Repository {
	cp := *r
	cp.Tags = cloneTagMap(r.Tags)
	cp.MarketplaceProducts = slices.Clone(r.MarketplaceProducts)

	return &cp
}

// CreatePremiumRepository creates a PREMIUM repository in the DRAFT state.
func (b *InMemoryBackend) CreatePremiumRepository(
	name string, products []string, catalogData *CatalogData, tags map[string]string,
) (*Repository, error) {
	if err := validateRepositoryName(name); err != nil {
		return nil, err
	}

	if err := validateProducts(products); err != nil {
		return nil, err
	}

	if err := validateCatalogData(catalogData); err != nil {
		return nil, err
	}

	if err := validateTags(tags); err != nil {
		return nil, err
	}

	b.mu.Lock("CreatePremiumRepository")
	defer b.mu.Unlock()

	if !b.registryVerifiedLocked() {
		return nil, fmt.Errorf(
			"%w: the registry must be verified and have an approved custom registry alias to create a premium repository",
			ErrValidation,
		)
	}

	if b.repos.Has(name) {
		return nil, fmt.Errorf("%w: %s", ErrRepositoryAlreadyExists, name)
	}

	cd := CatalogData{}
	if catalogData != nil {
		cd = *catalogData
	}

	repo := &Repository{
		RepositoryName:      name,
		RepositoryArn:       repositoryARN(b.region, b.accountID, name),
		RegistryID:          b.accountID,
		RepositoryURI:       repositoryURI(b.registryAlias, name),
		CreatedAt:           time.Now(),
		CatalogData:         cd,
		Tags:                cloneTagMap(tags),
		Type:                repositoryTypePremium,
		State:               stateDraft,
		MarketplaceProducts: slices.Clone(products),
	}

	b.repos.Put(repo)

	return copyRepository(repo), nil
}

// DescribePremiumRepositories lists PREMIUM repositories, optionally by name.
func (b *InMemoryBackend) DescribePremiumRepositories(registryID string, names []string) ([]*Repository, error) {
	b.mu.RLock("DescribePremiumRepositories")
	defer b.mu.RUnlock()

	if err := b.resolveRegistryIDLocked(registryID); err != nil {
		return nil, err
	}

	if len(names) > 0 {
		out := make([]*Repository, 0, len(names))

		for _, name := range names {
			r, err := b.repoOfTypeLocked(name, true)
			if err != nil {
				return nil, err
			}

			out = append(out, copyRepository(r))
		}

		return out, nil
	}

	var out []*Repository

	for _, r := range b.repos.All() {
		if isPremium(r) {
			out = append(out, copyRepository(r))
		}
	}

	sort.Slice(out, func(i, j int) bool { return out[i].RepositoryName < out[j].RepositoryName })

	return out, nil
}

// DeletePremiumRepository deletes an empty PREMIUM repository and clears any association.
func (b *InMemoryBackend) DeletePremiumRepository(registryID, name string) (*Repository, error) {
	b.mu.Lock("DeletePremiumRepository")
	defer b.mu.Unlock()

	if err := b.resolveRegistryIDLocked(registryID); err != nil {
		return nil, err
	}

	repo, err := b.repoOfTypeLocked(name, true)
	if err != nil {
		return nil, err
	}

	b.purgeExpiredImagesLocked(name, time.Now())

	if len(b.imagesByRepo.Get(name)) > 0 {
		return nil, fmt.Errorf("%w: %s", ErrRepositoryNotEmpty, name)
	}

	b.clearAssociationLocked(repo)

	b.repos.Delete(name)
	delete(b.tagIndex, name)
	delete(b.uploadedLayers, name)

	return copyRepository(repo), nil
}

// GetPremiumRepositoryCatalogData returns a premium repository's catalog data.
func (b *InMemoryBackend) GetPremiumRepositoryCatalogData(registryID, name string) (*CatalogData, error) {
	b.mu.RLock("GetPremiumRepositoryCatalogData")
	defer b.mu.RUnlock()

	if err := b.resolveRegistryIDLocked(registryID); err != nil {
		return nil, err
	}

	repo, err := b.repoOfTypeLocked(name, true)
	if err != nil {
		return nil, err
	}

	cd := repo.CatalogData

	return &cd, nil
}

// PutPremiumRepositoryCatalogData applies a partial catalog update.
func (b *InMemoryBackend) PutPremiumRepositoryCatalogData(
	registryID, name string, patch CatalogPatch,
) (*CatalogData, error) {
	b.mu.Lock("PutPremiumRepositoryCatalogData")
	defer b.mu.Unlock()

	if err := b.resolveRegistryIDLocked(registryID); err != nil {
		return nil, err
	}

	repo, err := b.repoOfTypeLocked(name, true)
	if err != nil {
		return nil, err
	}

	merged := applyCatalogPatch(repo.CatalogData, patch)
	if err = validateCatalogData(&merged); err != nil {
		return nil, err
	}

	repo.CatalogData = merged
	cd := merged

	return &cd, nil
}

func applyCatalogPatch(cd CatalogData, p CatalogPatch) CatalogData {
	if p.AboutText != nil {
		cd.AboutText = *p.AboutText
	}

	if p.Description != nil {
		cd.Description = *p.Description
	}

	if p.UsageText != nil {
		cd.UsageText = *p.UsageText
	}

	if p.LogoImageBlob != nil {
		cd.LogoImageBlob = *p.LogoImageBlob
	}

	if p.Architectures != nil {
		cd.Architectures = p.Architectures
	}

	if p.OperatingSystems != nil {
		cd.OperatingSystems = p.OperatingSystems
	}

	if p.Categories != nil {
		cd.Categories = p.Categories
	}

	return cd
}

// PutPremiumRepositoryProducts replaces the product list; once the repository
// leaves DRAFT products can only be added.
func (b *InMemoryBackend) PutPremiumRepositoryProducts(
	registryID, name string, products []string,
) ([]string, error) {
	if err := validateProducts(products); err != nil {
		return nil, err
	}

	b.mu.Lock("PutPremiumRepositoryProducts")
	defer b.mu.Unlock()

	if err := b.resolveRegistryIDLocked(registryID); err != nil {
		return nil, err
	}

	repo, err := b.repoOfTypeLocked(name, true)
	if err != nil {
		return nil, err
	}

	if repo.State != stateDraft {
		for _, existing := range repo.MarketplaceProducts {
			if !slices.Contains(products, existing) {
				return nil, fmt.Errorf("%w: product %s can only be removed while the repository is in the DRAFT state",
					ErrInvalidParameter, existing)
			}
		}
	}

	repo.MarketplaceProducts = slices.Clone(products)

	return slices.Clone(products), nil
}

// SetRepositoryState moves a premium repository between DRAFT, AVAILABLE and HIDDEN.
func (b *InMemoryBackend) SetRepositoryState(registryID, name, repoType, state string) (string, error) {
	if err := validateRepositoryType(repoType); err != nil {
		return "", err
	}

	if repoType == repositoryTypeFree {
		return "", fmt.Errorf("%w: the state can be set only for a PREMIUM repository", ErrInvalidParameter)
	}

	if state != stateDraft && state != stateAvailable && state != stateHidden {
		return "", fmt.Errorf("%w: state must be DRAFT, AVAILABLE or HIDDEN", ErrInvalidParameter)
	}

	b.mu.Lock("SetRepositoryState")
	defer b.mu.Unlock()

	if err := b.resolveRegistryIDLocked(registryID); err != nil {
		return "", err
	}

	repo, err := b.repoOfTypeLocked(name, true)
	if err != nil {
		return "", err
	}

	if state != repo.State {
		if state == stateDraft || (repo.State == stateDraft && state != stateAvailable) {
			return "", fmt.Errorf("%w: a repository cannot move from %s to %s", ErrInvalidParameter, repo.State, state)
		}

		repo.State = state
	}

	return repo.State, nil
}

// GetPremiumRepositoryPolicy returns a premium repository's policy text.
func (b *InMemoryBackend) GetPremiumRepositoryPolicy(registryID, name string) (string, error) {
	return b.getPolicy(registryID, name, true)
}

// SetPremiumRepositoryPolicy sets a premium repository's policy text.
func (b *InMemoryBackend) SetPremiumRepositoryPolicy(registryID, name, policyText string) (string, error) {
	return b.setPolicy(registryID, name, policyText, true)
}

// DeletePremiumRepositoryPolicy deletes a premium repository's policy.
func (b *InMemoryBackend) DeletePremiumRepositoryPolicy(registryID, name string) (string, error) {
	return b.deletePolicy(registryID, name, true)
}

// withAssociation validates and fetches both sides of an association under
// the write lock and runs fn on them.
func (b *InMemoryBackend) withAssociation(
	op, registryID string, src, assoc AssociatedRepository, fn func(s, a *Repository) error,
) error {
	if err := validateRepositoryType(src.RepositoryType); err != nil {
		return err
	}

	if err := validateRepositoryType(assoc.RepositoryType); err != nil {
		return err
	}

	if src.RepositoryType == assoc.RepositoryType {
		return fmt.Errorf("%w: the associated repository type must differ from the source repository type",
			ErrInvalidParameter)
	}

	b.mu.Lock(op)
	defer b.mu.Unlock()

	if err := b.resolveRegistryIDLocked(registryID); err != nil {
		return err
	}

	srcRepo, err := b.repoOfTypeLocked(src.RepositoryName, src.RepositoryType == repositoryTypePremium)
	if err != nil {
		return err
	}

	assocRepo, err := b.repoOfTypeLocked(assoc.RepositoryName, assoc.RepositoryType == repositoryTypePremium)
	if err != nil {
		return err
	}

	return fn(srcRepo, assocRepo)
}

// AssociateRepositories links one FREE and one PREMIUM repository.
func (b *InMemoryBackend) AssociateRepositories(registryID string, src, assoc AssociatedRepository) error {
	return b.withAssociation("AssociateRepositories", registryID, src, assoc, func(s, a *Repository) error {
		if s.AssociatedRepositoryName == assoc.RepositoryName && a.AssociatedRepositoryName == src.RepositoryName {
			return fmt.Errorf("%w: %s and %s", ErrAssociationAlreadyExists, src.RepositoryName, assoc.RepositoryName)
		}

		if s.AssociatedRepositoryName != "" || a.AssociatedRepositoryName != "" {
			return fmt.Errorf("%w: a repository can have at most one associated repository", ErrLimitExceeded)
		}

		s.AssociatedRepositoryName, s.AssociatedRepositoryType = assoc.RepositoryName, assoc.RepositoryType
		a.AssociatedRepositoryName, a.AssociatedRepositoryType = src.RepositoryName, src.RepositoryType

		return nil
	})
}

// DisassociateRepositories removes the link between two repositories.
func (b *InMemoryBackend) DisassociateRepositories(registryID string, src, assoc AssociatedRepository) error {
	return b.withAssociation("DisassociateRepositories", registryID, src, assoc, func(s, a *Repository) error {
		if s.AssociatedRepositoryName != assoc.RepositoryName || a.AssociatedRepositoryName != src.RepositoryName {
			return fmt.Errorf("%w: %s and %s", ErrAssociationNotFound, src.RepositoryName, assoc.RepositoryName)
		}

		s.AssociatedRepositoryName, s.AssociatedRepositoryType = "", ""
		a.AssociatedRepositoryName, a.AssociatedRepositoryType = "", ""

		return nil
	})
}

// clearAssociationLocked unlinks repo from its peer. Caller must hold b.mu.
func (b *InMemoryBackend) clearAssociationLocked(repo *Repository) {
	if peer, ok := b.repos.Get(repo.AssociatedRepositoryName); ok {
		peer.AssociatedRepositoryName, peer.AssociatedRepositoryType = "", ""
	}
}
