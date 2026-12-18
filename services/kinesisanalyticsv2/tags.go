package kinesisanalyticsv2

import (
	"context"
	"slices"
	"sort"
	"time"
)

// tagsRefLocked returns the tag slice of the application or live enhanced snapshot with this ARN.
func (b *InMemoryBackend) tagsRefLocked(region, resourceARN string) *[]Tag {
	if app := b.findByARN(region, resourceARN); app != nil {
		return &app.Tags
	}

	now := time.Now().UTC()

	for _, s := range b.enhancedSnapshotsByARN.Get(resourceARN) {
		if s.Region == region && !s.goneAt(now) {
			return &s.Tags
		}
	}

	return nil
}

// TagResource adds tags to an application or enhanced snapshot.
func (b *InMemoryBackend) TagResource(_ context.Context, resourceARN string, tags []Tag) error {
	region := regionFromARN(resourceARN, b.defaultRegion)

	b.mu.Lock("TagResource")
	defer b.mu.Unlock()

	ref := b.tagsRefLocked(region, resourceARN)
	if ref == nil {
		return ErrNotFound
	}

	for _, t := range tags {
		idx := slices.IndexFunc(*ref, func(e Tag) bool { return e.Key == t.Key })
		if idx >= 0 {
			(*ref)[idx].Value = t.Value
		} else {
			*ref = append(*ref, t)
		}
	}

	return nil
}

// UntagResource removes tags from an application or enhanced snapshot.
func (b *InMemoryBackend) UntagResource(_ context.Context, resourceARN string, tagKeys []string) error {
	region := regionFromARN(resourceARN, b.defaultRegion)

	b.mu.Lock("UntagResource")
	defer b.mu.Unlock()

	ref := b.tagsRefLocked(region, resourceARN)
	if ref == nil {
		return ErrNotFound
	}

	filtered := make([]Tag, 0, len(*ref))

	for _, t := range *ref {
		if !slices.Contains(tagKeys, t.Key) {
			filtered = append(filtered, t)
		}
	}

	*ref = filtered

	return nil
}

// ListTagsForResource returns tags for an application or enhanced snapshot, sorted by key.
func (b *InMemoryBackend) ListTagsForResource(_ context.Context, resourceARN string) ([]Tag, error) {
	region := regionFromARN(resourceARN, b.defaultRegion)

	b.mu.RLock("ListTagsForResource")
	defer b.mu.RUnlock()

	ref := b.tagsRefLocked(region, resourceARN)
	if ref == nil {
		return nil, ErrNotFound
	}

	cp := cloneTags(*ref)
	sort.Slice(cp, func(i, j int) bool { return cp[i].Key < cp[j].Key })

	return cp, nil
}

// findByARN finds an application by its ARN using O(1) index lookup, scoped
// to region. Must be called with lock held.
func (b *InMemoryBackend) findByARN(region, resourceARN string) *Application {
	for _, app := range b.applicationsByARN.Get(resourceARN) {
		if app.Region == region {
			return app
		}
	}

	return nil
}

// TaggedEntry pairs a resource ARN with its tags.
type TaggedEntry struct {
	Tags map[string]string
	ARN  string
}

// TaggedResources lists every application that carries at least one tag.
func (b *InMemoryBackend) TaggedResources() []TaggedEntry {
	return b.entries(true)
}

// InventoryResources lists every application, tagged or not.
func (b *InMemoryBackend) InventoryResources() []TaggedEntry {
	return b.entries(false)
}

func (b *InMemoryBackend) entries(taggedOnly bool) []TaggedEntry {
	b.mu.RLock("TaggedResources")
	defer b.mu.RUnlock()

	apps := b.applications.All()
	out := make([]TaggedEntry, 0, len(apps))

	for _, app := range apps {
		if taggedOnly && len(app.Tags) == 0 {
			continue
		}

		tags := make(map[string]string, len(app.Tags))
		for _, t := range app.Tags {
			tags[t.Key] = t.Value
		}

		out = append(out, TaggedEntry{ARN: app.ApplicationARN, Tags: tags})
	}

	now := time.Now().UTC()

	for _, s := range b.enhancedSnapshots.All() {
		if s.goneAt(now) || taggedOnly && len(s.Tags) == 0 {
			continue
		}

		out = append(out, TaggedEntry{ARN: s.ARN, Tags: tagsToMap(s.Tags)})
	}

	return out
}
