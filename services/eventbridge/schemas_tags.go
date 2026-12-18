package eventbridge

import (
	"fmt"
	"maps"
	"strings"
)

const (
	maxSchemasTags      = 50
	maxSchemasTagKeyLen = 128
	maxSchemasTagValLen = 256
)

func validateSchemasTags(tags map[string]string) error {
	for k, v := range tags {
		if k == "" || len(k) > maxSchemasTagKeyLen || len(v) > maxSchemasTagValLen {
			return fmt.Errorf("%w: tag key must be 1-%d and value at most %d characters",
				ErrInvalidParameter, maxSchemasTagKeyLen, maxSchemasTagValLen)
		}
	}

	return nil
}

// schemasTagTarget resolves a Schemas resource ARN to a getter/setter on its tag map.
// Callers must hold b.mu.
type schemasTagTarget struct {
	get func() map[string]string
	set func(map[string]string)
}

func (b *InMemoryBackend) schemasTagTargetLocked(resourceARN string) (schemasTagTarget, error) {
	notFound := fmt.Errorf("%w: resource %s not found", ErrNotFound, resourceARN)

	parts := strings.SplitN(resourceARN, ":", schemasARNFields)
	if len(parts) != schemasARNFields || parts[0] != arnToken || parts[2] != schemasServiceToken {
		return schemasTagTarget{}, fmt.Errorf("%w: invalid resource ARN %s", ErrInvalidParameter, resourceARN)
	}

	kind, rest, _ := strings.Cut(parts[5], "/")

	switch kind {
	case "registry":
		reg, ok := b.registriesTable().Get(rest)
		if !ok || reg.RegistryArn != resourceARN {
			return schemasTagTarget{}, notFound
		}

		return schemasTagTarget{
			get: func() map[string]string { return reg.Tags },
			set: func(m map[string]string) { reg.Tags = m },
		}, nil
	case "schema":
		registryName, schemaName, ok := strings.Cut(rest, "/")
		if !ok {
			return schemasTagTarget{}, notFound
		}

		sch, found := b.getSchema(registryName, schemaName)
		if !found || sch.SchemaArn != resourceARN {
			return schemasTagTarget{}, notFound
		}

		return schemasTagTarget{
			get: func() map[string]string { return sch.Tags },
			set: func(m map[string]string) { sch.Tags = m },
		}, nil
	case "discoverer":
		d, found := b.discoverersTable().Get(rest)
		if !found || d.DiscovererArn != resourceARN {
			return schemasTagTarget{}, notFound
		}

		return schemasTagTarget{
			get: func() map[string]string { return d.Tags },
			set: func(m map[string]string) { d.Tags = m },
		}, nil
	}

	return schemasTagTarget{}, fmt.Errorf("%w: invalid resource ARN %s", ErrInvalidParameter, resourceARN)
}

// TagSchemasResource merges tags into a registry, schema or discoverer.
func (b *InMemoryBackend) TagSchemasResource(resourceARN string, tags map[string]string) error {
	if err := validateSchemasTags(tags); err != nil {
		return err
	}

	b.mu.Lock("TagSchemasResource")
	defer b.mu.Unlock()

	target, err := b.schemasTagTargetLocked(resourceARN)
	if err != nil {
		return err
	}

	merged := maps.Clone(target.get())
	if merged == nil {
		merged = make(map[string]string, len(tags))
	}

	maps.Copy(merged, tags)

	if len(merged) > maxSchemasTags {
		return fmt.Errorf("%w: a resource can have at most %d tags", ErrInvalidParameter, maxSchemasTags)
	}

	target.set(merged)

	return nil
}

// UntagSchemasResource removes tag keys from a registry, schema or discoverer.
func (b *InMemoryBackend) UntagSchemasResource(resourceARN string, keys []string) error {
	b.mu.Lock("UntagSchemasResource")
	defer b.mu.Unlock()

	target, err := b.schemasTagTargetLocked(resourceARN)
	if err != nil {
		return err
	}

	kept := maps.Clone(target.get())
	for _, k := range keys {
		delete(kept, k)
	}

	if len(kept) == 0 {
		kept = nil
	}

	target.set(kept)

	return nil
}

// ListSchemasResourceTags returns a copy of the tags on a registry, schema or discoverer.
func (b *InMemoryBackend) ListSchemasResourceTags(resourceARN string) (map[string]string, error) {
	b.mu.RLock("ListSchemasResourceTags")
	defer b.mu.RUnlock()

	target, err := b.schemasTagTargetLocked(resourceARN)
	if err != nil {
		return nil, err
	}

	out := maps.Clone(target.get())
	if out == nil {
		out = map[string]string{}
	}

	return out, nil
}
