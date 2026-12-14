package opensearch

import (
	"encoding/json/v2"
	"errors"
	"maps"
	"slices"
	"sort"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

const maxDiffItems = 100

var errCategoryUnreadable = errors.New("category could not be read")

func compareCategoryNames() []string {
	return []string{
		"aliases", "alerting_monitors", "cluster_settings", "component_templates", "ingest_pipelines",
		"ism_policies", "security_action_groups", "security_internal_users", "security_role_mappings",
		"security_roles", "templates",
	}
}

// CompareCategories returns the supported category names.
func CompareCategories() []string { return compareCategoryNames() }

// DivergentFieldDiff is one differing field of an item present on both domains.
type DivergentFieldDiff struct {
	Path        string
	SourceValue string
	TargetValue string
}

// DivergentItemDiff is one item present on both domains that differs.
type DivergentItemDiff struct {
	Name   string
	Fields []DivergentFieldDiff
}

// CategoryDiff is the comparison result for one category.
type CategoryDiff struct {
	SourceOnly  []string
	TargetOnly  []string
	Diverged    []DivergentItemDiff
	InSync      int32
	SourceOnlyN int
	TargetOnlyN int
	DivergedN   int32
	Compared    bool
	Truncated   bool
}

func securityKindOf(category string) (securityKind, bool) {
	switch category {
	case "security_roles":
		return kindRoles, true
	case "security_role_mappings":
		return kindRolesMapping, true
	case "security_internal_users":
		return kindInternalUsers, true
	case "security_action_groups":
		return kindActionGroups, true
	}

	return "", false
}

// CategoryItems reads the named category of a domain as name -> JSON-comparable value.
// Categories the emulator holds no data for read as empty.
func (b *InMemoryBackend) CategoryItems(domain, category string) (map[string]any, error) {
	b.mu.RLock("CategoryItems")
	_, err := b.liveDomainLocked(domain)
	b.mu.RUnlock()

	if err != nil {
		return nil, err
	}

	if kind, ok := securityKindOf(category); ok {
		items, secErr := b.SecurityList(domain, kind)
		if secErr != nil {
			return nil, errCategoryUnreadable
		}

		if kind == kindInternalUsers {
			for _, v := range items {
				if m := asMap(v); m != nil {
					delete(m, "hash")
				}
			}
		}

		return items, nil
	}

	if category == "aliases" {
		return b.aliasItems(domain), nil
	}

	return map[string]any{}, nil
}

func asMap(v any) map[string]any {
	raw, err := json.Marshal(v, jsonx.V1())
	if err != nil {
		return nil
	}

	var m map[string]any
	if json.Unmarshal(raw, &m, jsonx.V1()) != nil {
		return nil
	}

	return m
}

func (b *InMemoryBackend) aliasItems(domain string) map[string]any {
	b.mu.RLock("aliasItems")
	defer b.mu.RUnlock()

	holders := map[string][]string{}

	for _, idx := range b.domainIndexesByDomain.Get(b.indexScope(domain)) {
		for alias := range idx.Aliases {
			holders[alias] = append(holders[alias], idx.IndexName)
		}
	}

	out := make(map[string]any, len(holders))

	for alias, indexes := range holders {
		sort.Strings(indexes)
		out[alias] = map[string]any{"indexes": indexes}
	}

	return out
}

func jsonString(v any) string {
	raw, err := json.Marshal(v, jsonx.V1())
	if err != nil {
		return ""
	}

	return string(raw)
}

// DiffItems compares two name -> value maps.
func DiffItems(source, target map[string]any) CategoryDiff {
	d := CategoryDiff{Compared: true}

	for _, name := range slices.Sorted(maps.Keys(source)) {
		tv, ok := target[name]
		if !ok {
			d.SourceOnly = append(d.SourceOnly, name)

			continue
		}

		fields := diffFields(asMap(source[name]), asMap(tv))
		if len(fields) == 0 {
			d.InSync++

			continue
		}

		d.DivergedN++
		d.Diverged = append(d.Diverged, DivergentItemDiff{Name: name, Fields: fields})
	}

	for _, name := range slices.Sorted(maps.Keys(target)) {
		if _, ok := source[name]; !ok {
			d.TargetOnly = append(d.TargetOnly, name)
		}
	}

	d.SourceOnlyN, d.TargetOnlyN = len(d.SourceOnly), len(d.TargetOnly)
	d.truncate()

	return d
}

func (d *CategoryDiff) truncate() {
	if len(d.SourceOnly) > maxDiffItems {
		d.SourceOnly, d.Truncated = d.SourceOnly[:maxDiffItems], true
	}

	if len(d.TargetOnly) > maxDiffItems {
		d.TargetOnly, d.Truncated = d.TargetOnly[:maxDiffItems], true
	}

	if len(d.Diverged) > maxDiffItems {
		d.Diverged, d.Truncated = d.Diverged[:maxDiffItems], true
	}
}

func diffFields(src, dst map[string]any) []DivergentFieldDiff {
	keys := map[string]struct{}{}
	for k := range src {
		keys[k] = struct{}{}
	}

	for k := range dst {
		keys[k] = struct{}{}
	}

	var out []DivergentFieldDiff

	for _, k := range slices.Sorted(maps.Keys(keys)) {
		sv, tv := jsonString(src[k]), jsonString(dst[k])
		if sv != tv {
			out = append(out, DivergentFieldDiff{Path: k, SourceValue: sv, TargetValue: tv})
		}
	}

	return out
}
