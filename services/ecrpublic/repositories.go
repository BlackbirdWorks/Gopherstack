package ecrpublic

import (
	"fmt"
	"maps"
	"regexp"
	"sort"
	"time"
)

const (
	maxRepositoryNameLen = 205
	minRepositoryNameLen = 2
	maxTagsPerResource   = 50
	maxTagKeyLen         = 128
	maxTagValueLen       = 256
)

// repositoryNameRE matches AWS's public repository naming rule: lowercase
// letters, numbers, hyphens, underscores, periods, and forward slashes for
// namespacing (e.g. "project-a/nginx-web-app"), confirmed against
// CreateRepositoryInput's docs in aws-sdk-go-v2/service/ecrpublic@v1.47.1.
var repositoryNameRE = regexp.MustCompile(`^[a-z0-9]+(?:[._-][a-z0-9]+)*(?:/[a-z0-9]+(?:[._-][a-z0-9]+)*)*$`)

func validateRepositoryName(name string) error {
	if len(name) < minRepositoryNameLen || len(name) > maxRepositoryNameLen || !repositoryNameRE.MatchString(name) {
		return fmt.Errorf("%w: invalid repository name: %s", ErrInvalidParameter, name)
	}

	return nil
}

func validateTags(tags map[string]string) error {
	if len(tags) > maxTagsPerResource {
		return fmt.Errorf("%w: a resource can have a maximum of %d tags", ErrTooManyTags, maxTagsPerResource)
	}

	for k, v := range tags {
		if k == "" || len(k) > maxTagKeyLen {
			return fmt.Errorf("%w: tag key must be between 1 and %d characters", ErrInvalidTagParameter, maxTagKeyLen)
		}

		if len(v) > maxTagValueLen {
			return fmt.Errorf("%w: tag value must be at most %d characters", ErrInvalidTagParameter, maxTagValueLen)
		}
	}

	return nil
}

// CreateRepository creates a new public repository under the caller's account.
func (b *InMemoryBackend) CreateRepository(
	name string, catalogData *CatalogData, tags map[string]string,
) (*Repository, error) {
	if err := validateRepositoryName(name); err != nil {
		return nil, err
	}

	if err := validateCatalogData(catalogData); err != nil {
		return nil, err
	}

	if err := validateTags(tags); err != nil {
		return nil, err
	}

	b.mu.Lock("CreateRepository")
	defer b.mu.Unlock()

	if b.repos.Has(name) {
		return nil, fmt.Errorf("%w: %s", ErrRepositoryAlreadyExists, name)
	}

	cd := CatalogData{}
	if catalogData != nil {
		cd = *catalogData
	}

	repo := &Repository{
		RepositoryName: name,
		RepositoryArn:  repositoryARN(b.region, b.accountID, name),
		RegistryID:     b.accountID,
		RepositoryURI:  repositoryURI(b.registryAlias, name),
		CreatedAt:      time.Now(),
		CatalogData:    cd,
		Tags:           cloneTagMap(tags),
	}

	b.repos.Put(repo)

	cp := *repo
	cp.Tags = cloneTagMap(repo.Tags)

	return &cp, nil
}

// DescribeRepositories returns repositories in the given registry, optionally
// filtered by name. An unknown name in a non-empty filter is a hard error,
// matching AWS.
func (b *InMemoryBackend) DescribeRepositories(registryID string, names []string) ([]*Repository, error) {
	b.mu.RLock("DescribeRepositories")
	defer b.mu.RUnlock()

	if err := b.resolveRegistryIDLocked(registryID); err != nil {
		return nil, err
	}

	if len(names) == 0 {
		all := b.repos.All()
		out := make([]*Repository, 0, len(all))

		for _, r := range all {
			if isPremium(r) {
				continue
			}

			cp := *r
			cp.Tags = cloneTagMap(r.Tags)
			out = append(out, &cp)
		}

		sort.Slice(out, func(i, j int) bool { return out[i].RepositoryName < out[j].RepositoryName })

		return out, nil
	}

	out := make([]*Repository, 0, len(names))

	for _, name := range names {
		r, err := b.repoOfTypeLocked(name, false)
		if err != nil {
			return nil, err
		}

		cp := *r
		cp.Tags = cloneTagMap(r.Tags)
		out = append(out, &cp)
	}

	return out, nil
}

// DeleteRepository deletes a repository. Non-empty repositories are rejected
// unless force is set, matching AWS.
func (b *InMemoryBackend) DeleteRepository(registryID, name string, force bool) (*Repository, error) {
	b.mu.Lock("DeleteRepository")
	defer b.mu.Unlock()

	if err := b.resolveRegistryIDLocked(registryID); err != nil {
		return nil, err
	}

	repo, err := b.repoOfTypeLocked(name, false)
	if err != nil {
		return nil, err
	}

	if !force && len(b.imagesByRepo.Get(name)) > 0 {
		return nil, fmt.Errorf("%w: %s", ErrRepositoryNotEmpty, name)
	}

	for _, img := range b.imagesByRepo.Get(name) {
		b.images.Delete(imageTableKey(name, img.ImageDigest))
	}

	b.clearAssociationLocked(repo)
	b.repos.Delete(name)
	delete(b.tagIndex, name)
	delete(b.uploadedLayers, name)

	cp := *repo
	cp.Tags = cloneTagMap(repo.Tags)

	return &cp, nil
}

func cloneTagMap(tags map[string]string) map[string]string {
	out := make(map[string]string, len(tags))
	maps.Copy(out, tags)

	return out
}

func isPremium(r *Repository) bool { return r.Type == repositoryTypePremium }

// repoOfTypeLocked fetches a repository of the requested type; the other
// type's repositories are invisible to it. Caller must hold b.mu.
func (b *InMemoryBackend) repoOfTypeLocked(name string, premium bool) (*Repository, error) {
	repo, ok := b.repos.Get(name)
	if !ok || isPremium(repo) != premium {
		return nil, fmt.Errorf("%w: %s", ErrRepositoryNotFound, name)
	}

	return repo, nil
}
