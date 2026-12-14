package textract

import "maps"

// TaggedEntry pairs a resource ARN with its tags.
type TaggedEntry struct {
	Tags map[string]string
	ARN  string
}

// TaggedResources lists every adapter and adapter version of region that carries at least one tag.
func (b *InMemoryBackend) TaggedResources(region string) []TaggedEntry {
	return b.entries(region, true)
}

// InventoryResources lists every adapter and adapter version of region, tagged or not.
func (b *InMemoryBackend) InventoryResources(region string) []TaggedEntry {
	return b.entries(region, false)
}

func (b *InMemoryBackend) entries(region string, taggedOnly bool) []TaggedEntry {
	b.mu.RLock("TaggedResources")
	defer b.mu.RUnlock()

	var out []TaggedEntry

	for _, a := range b.adapters.All() {
		if a.Region == region && (!taggedOnly || len(a.Tags) > 0) {
			out = append(out, TaggedEntry{
				ARN:  buildAdapterARN(region, b.accountID, a.AdapterID),
				Tags: maps.Clone(a.Tags),
			})
		}
	}

	for _, v := range b.adapterVersions.All() {
		if v.Region == region && (!taggedOnly || len(v.Tags) > 0) {
			out = append(out, TaggedEntry{
				ARN:  buildAdapterVersionARN(region, b.accountID, v.AdapterID, v.AdapterVersion),
				Tags: maps.Clone(v.Tags),
			})
		}
	}

	add := func(arn string, tags map[string]string) {
		if !taggedOnly || len(tags) > 0 {
			out = append(out, TaggedEntry{ARN: arn, Tags: maps.Clone(tags)})
		}
	}
	b.eachDocumentResource(region, add)

	return out
}

func (b *InMemoryBackend) eachDocumentResource(region string, add func(string, map[string]string)) {
	for _, bp := range b.blueprints.All() {
		if bp.Region == region {
			add(bp.ARN, bp.Tags)
		}
	}

	for _, p := range b.projects.All() {
		if p.Region == region {
			add(p.ARN, p.Tags)
		}
	}

	for _, j := range b.insightsJobs.All() {
		if j.Region == region {
			add(j.ARN, j.Tags)
		}
	}
}
