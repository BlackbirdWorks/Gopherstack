package ecrpublic

import (
	"fmt"
	"slices"
	"sort"
	"time"
)

const (
	imageStatusActive     = "ACTIVE"
	imageStatusDeprecated = "DEPRECATED"

	minDeprecationDays = 90
	maxDeprecationDays = 365

	scanStatusComplete = "COMPLETE"
)

func initialImageStatus(repo *Repository) string {
	if isPremium(repo) {
		return imageStatusActive
	}

	return ""
}

func imageExpired(img *Image, now time.Time) bool {
	return img.ImageStatus == imageStatusDeprecated && !img.ScheduledDeletionAt.After(now)
}

// purgeExpiredImagesLocked removes deprecated images whose deletion time has
// passed, with their tag bindings. Caller must hold b.mu.
func (b *InMemoryBackend) purgeExpiredImagesLocked(repositoryName string, now time.Time) {
	for _, img := range b.imagesByRepo.Get(repositoryName) {
		if !imageExpired(img, now) {
			continue
		}

		for tag, binding := range b.tagIndex[repositoryName] {
			if binding.Digest == img.ImageDigest {
				delete(b.tagIndex[repositoryName], tag)
			}
		}

		b.images.Delete(imageTableKey(repositoryName, img.ImageDigest))
	}
}

// entitledRepoLocked resolves a premium repository the caller can pull from.
// The emulator has no Marketplace, so the registry owner counts as entitled
// to its own repositories once they leave DRAFT. Caller must hold b.mu.
func (b *InMemoryBackend) entitledRepoLocked(alias, name string) error {
	repo, ok := b.repos.Get(name)
	if alias != b.registryAlias || !ok || !isPremium(repo) || repo.State == stateDraft {
		return fmt.Errorf("%w: no entitlement to repository %s in registry %s", ErrEntitlementNotFound, name, alias)
	}

	return nil
}

// DescribeEntitledRepositories lists the premium repositories the caller is entitled to.
func (b *InMemoryBackend) DescribeEntitledRepositories() []EntitledRepository {
	b.mu.RLock("DescribeEntitledRepositories")
	defer b.mu.RUnlock()

	var out []EntitledRepository

	for _, r := range b.repos.All() {
		if !isPremium(r) || r.State == stateDraft {
			continue
		}

		out = append(out, EntitledRepository{
			EntitledViaProductID: r.MarketplaceProducts[0],
			RegistryAlias:        b.registryAlias,
			RegistryDisplayName:  b.registryCatalogData.DisplayName,
			RepositoryArn:        r.RepositoryArn,
			RepositoryName:       r.RepositoryName,
			RepositoryURI:        r.RepositoryURI,
			State:                r.State,
		})
	}

	sort.Slice(out, func(i, j int) bool { return out[i].RepositoryName < out[j].RepositoryName })

	return out
}

// DescribeEntitledImages returns images of an entitled repository, optionally filtered.
func (b *InMemoryBackend) DescribeEntitledImages(
	alias, name string, imageIDs []ImageIdentifier,
) ([]ImageDetail, error) {
	if len(imageIDs) > maxBatchSize {
		return nil, validateBatchSize("imageIds", len(imageIDs))
	}

	b.mu.RLock("DescribeEntitledImages")
	defer b.mu.RUnlock()

	if err := b.entitledRepoLocked(alias, name); err != nil {
		return nil, err
	}

	now := time.Now()

	if len(imageIDs) == 0 {
		var out []ImageDetail

		for _, img := range b.imagesByRepo.Get(name) {
			if !imageExpired(img, now) {
				out = append(out, toImageDetail(img, b.tagsForDigestLocked(name, img.ImageDigest)))
			}
		}

		sort.Slice(out, func(i, j int) bool { return out[i].ImageDigest < out[j].ImageDigest })

		return out, nil
	}

	out := make([]ImageDetail, 0, len(imageIDs))

	for _, id := range imageIDs {
		img, ok := b.resolveImageLocked(name, id)
		if !ok || imageExpired(img, now) {
			return nil, fmt.Errorf("%w: The image with imageId {imageDigest:'%s', imageTag:'%s'} does not exist "+
				"within the repository with name '%s'", ErrImageNotFound, orNull(id.ImageDigest), orNull(id.ImageTag), name)
		}

		out = append(out, toImageDetail(img, b.tagsForDigestLocked(name, img.ImageDigest)))
	}

	return out, nil
}

// DescribeEntitledImageTags returns tag details of an entitled repository.
func (b *InMemoryBackend) DescribeEntitledImageTags(alias, name string) ([]ImageTagDetail, error) {
	b.mu.RLock("DescribeEntitledImageTags")
	defer b.mu.RUnlock()

	if err := b.entitledRepoLocked(alias, name); err != nil {
		return nil, err
	}

	now := time.Now()

	var out []ImageTagDetail

	for tag, binding := range b.tagIndex[name] {
		img, ok := b.images.Get(imageTableKey(name, binding.Digest))
		if !ok || imageExpired(img, now) {
			continue
		}

		out = append(out, ImageTagDetail{
			ArtifactMediaType:      img.ArtifactMediaType,
			CreatedAt:              binding.CreatedAt,
			ImageDigest:            img.ImageDigest,
			ImageManifestMediaType: img.ImageManifestMediaType,
			ImagePushedAt:          img.ImagePushedAt,
			ImageSizeInBytes:       img.ImageSizeInBytes,
			ImageStatus:            img.ImageStatus,
			ScheduledDeletionAt:    img.ScheduledDeletionAt,
			ImageTag:               tag,
		})
	}

	sort.Slice(out, func(i, j int) bool { return out[i].ImageTag < out[j].ImageTag })

	return out, nil
}

// SetImageStatus deprecates (scheduling deletion) or reactivates an image in a premium repository.
func (b *InMemoryBackend) SetImageStatus(
	registryID, name, repoType string, id ImageIdentifier, status string, days *int32,
) (*ImageStatusResult, error) {
	if err := validateImageStatusRequest(repoType, id, status, days); err != nil {
		return nil, err
	}

	b.mu.Lock("SetImageStatus")
	defer b.mu.Unlock()

	if err := b.resolveRegistryIDLocked(registryID); err != nil {
		return nil, err
	}

	repo, err := b.repoOfTypeLocked(name, true)
	if err != nil {
		return nil, err
	}

	if repo.State == stateDraft {
		return nil, fmt.Errorf("%w: the image status cannot be set while the repository is in the DRAFT state",
			ErrValidation)
	}

	now := time.Now()
	b.purgeExpiredImagesLocked(name, now)

	img, ok := b.resolveImageLocked(name, id)
	if !ok {
		return nil, fmt.Errorf("%w: The image with imageId {imageDigest:'%s', imageTag:'%s'} does not exist "+
			"within the repository with name '%s' in the registry with id '%s'",
			ErrImageNotFound, orNull(id.ImageDigest), orNull(id.ImageTag), name, b.accountID)
	}

	var scheduled time.Time
	if status == imageStatusDeprecated {
		scheduled = now.Add(time.Duration(*days) * 24 * time.Hour)
	}

	if err = b.checkManifestListRulesLocked(name, img, status, scheduled); err != nil {
		return nil, err
	}

	img.ImageStatus, img.ScheduledDeletionAt = status, scheduled

	return &ImageStatusResult{
		ImageID:             ImageIdentifier{ImageDigest: img.ImageDigest, ImageTag: id.ImageTag},
		RepositoryName:      name,
		Status:              status,
		ScheduledDeletionAt: scheduled,
	}, nil
}

func validateImageStatusRequest(repoType string, id ImageIdentifier, status string, days *int32) error {
	if err := validateRepositoryType(repoType); err != nil {
		return err
	}

	if repoType != repositoryTypePremium {
		return fmt.Errorf("%w: the image status can be set only in a PREMIUM repository", ErrInvalidParameter)
	}

	if id.ImageDigest == "" && id.ImageTag == "" {
		return fmt.Errorf("%w: imageId must specify a digest or a tag", ErrInvalidParameter)
	}

	switch status {
	case imageStatusDeprecated:
		if days == nil || *days < minDeprecationDays || *days > maxDeprecationDays {
			return fmt.Errorf("%w: deprecationPeriodDays must be between %d and %d when deprecating an image",
				ErrInvalidParameter, minDeprecationDays, maxDeprecationDays)
		}
	case imageStatusActive:
		if days != nil {
			return fmt.Errorf(
				"%w: deprecationPeriodDays must not be set when the status is ACTIVE",
				ErrInvalidParameter,
			)
		}
	default:
		return fmt.Errorf("%w: status must be ACTIVE or DEPRECATED", ErrInvalidParameter)
	}

	return nil
}

// checkManifestListRulesLocked enforces that a manifest list is deprecated
// before, and never later than, the images it references. Caller must hold b.mu.
func (b *InMemoryBackend) checkManifestListRulesLocked(
	name string, img *Image, status string, scheduled time.Time,
) error {
	doc := parseManifest(img.ImageManifest)
	children := referencedManifests(doc)

	if status == imageStatusActive {
		for _, c := range children {
			if child, ok := b.images.Get(imageTableKey(name, c)); ok && child.ImageStatus == imageStatusDeprecated {
				return fmt.Errorf("%w: a manifest list cannot be set to ACTIVE while it references deprecated images",
					ErrValidation)
			}
		}

		return nil
	}

	for _, parent := range b.imagesByRepo.Get(name) {
		pdoc := parseManifest(parent.ImageManifest)
		if !slices.Contains(referencedManifests(pdoc), img.ImageDigest) {
			continue
		}

		if parent.ImageStatus != imageStatusDeprecated || parent.ScheduledDeletionAt.After(scheduled) {
			return fmt.Errorf(
				"%w: deprecate the manifest list %s first, with a scheduled deletion time before the image's",
				ErrValidation, parent.ImageDigest)
		}
	}

	return nil
}

// DescribeImageScanFindings returns the scan of an image in a premium repository.
// There is no vulnerability database to scan against, so a completed scan
// reports no findings.
func (b *InMemoryBackend) DescribeImageScanFindings(
	registryID, name, repoType string, id ImageIdentifier,
) (*ImageScan, error) {
	b.mu.RLock("DescribeImageScanFindings")
	defer b.mu.RUnlock()

	if err := b.resolveRegistryIDLocked(registryID); err != nil {
		return nil, err
	}

	repo, ok := b.repos.Get(name)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrRepositoryNotFound, name)
	}

	if !isPremium(repo) || repoType == repositoryTypeFree {
		return nil, fmt.Errorf("%w: image scanning is not supported for free repositories", ErrUnsupportedCommand)
	}

	img, ok := b.resolveImageLocked(name, id)
	if !ok || imageExpired(img, time.Now()) {
		return nil, fmt.Errorf("%w: The image with imageId {imageDigest:'%s', imageTag:'%s'} does not exist "+
			"within the repository with name '%s' in the registry with id '%s'",
			ErrImageNotFound, orNull(id.ImageDigest), orNull(id.ImageTag), name, b.accountID)
	}

	return &ImageScan{
		ImageID:     ImageIdentifier{ImageDigest: img.ImageDigest, ImageTag: id.ImageTag},
		Status:      scanStatusComplete,
		Description: "The scan was completed successfully.",
		CompletedAt: img.ImagePushedAt,
	}, nil
}
