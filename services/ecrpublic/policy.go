package ecrpublic

import (
	"encoding/json/jsontext"
	"fmt"
	"strings"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

// GetRepositoryPolicy returns the repository's resource policy text.
func (b *InMemoryBackend) GetRepositoryPolicy(registryID, name string) (string, error) {
	return b.getPolicy(registryID, name, false)
}

func (b *InMemoryBackend) getPolicy(registryID, name string, premium bool) (string, error) {
	b.mu.RLock("GetRepositoryPolicy")
	defer b.mu.RUnlock()

	if err := b.resolveRegistryIDLocked(registryID); err != nil {
		return "", err
	}

	repo, err := b.repoOfTypeLocked(name, premium)
	if err != nil {
		return "", err
	}

	if !repo.HasPolicy {
		return "", fmt.Errorf("%w: %s", ErrRepositoryPolicyNotFound, name)
	}

	return repo.PolicyText, nil
}

// SetRepositoryPolicy sets or replaces the repository's resource policy text.
func (b *InMemoryBackend) SetRepositoryPolicy(registryID, name, policyText string) (string, error) {
	return b.setPolicy(registryID, name, policyText, false)
}

func (b *InMemoryBackend) setPolicy(registryID, name, policyText string, premium bool) (string, error) {
	if !jsontext.Value([]byte(policyText)).IsValid(jsonx.V1()) ||
		!strings.HasPrefix(strings.TrimSpace(policyText), "{") {
		return "", fmt.Errorf(
			"%w: Invalid parameter at 'PolicyText' failed to satisfy constraint: 'Invalid repository policy provided'",
			ErrInvalidParameter)
	}

	b.mu.Lock("SetRepositoryPolicy")
	defer b.mu.Unlock()

	if err := b.resolveRegistryIDLocked(registryID); err != nil {
		return "", err
	}

	repo, err := b.repoOfTypeLocked(name, premium)
	if err != nil {
		return "", err
	}

	repo.PolicyText = policyText
	repo.HasPolicy = true

	return repo.PolicyText, nil
}

// DeleteRepositoryPolicy deletes the repository's resource policy, returning
// the deleted policy text.
func (b *InMemoryBackend) DeleteRepositoryPolicy(registryID, name string) (string, error) {
	return b.deletePolicy(registryID, name, false)
}

func (b *InMemoryBackend) deletePolicy(registryID, name string, premium bool) (string, error) {
	b.mu.Lock("DeleteRepositoryPolicy")
	defer b.mu.Unlock()

	if err := b.resolveRegistryIDLocked(registryID); err != nil {
		return "", err
	}

	repo, err := b.repoOfTypeLocked(name, premium)
	if err != nil {
		return "", err
	}

	if !repo.HasPolicy {
		return "", fmt.Errorf("%w: %s", ErrRepositoryPolicyNotFound, name)
	}

	deleted := repo.PolicyText
	repo.PolicyText = ""
	repo.HasPolicy = false

	return deleted, nil
}
