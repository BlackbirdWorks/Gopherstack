package securityhub

import (
	"cmp"
	"slices"
	"strings"
)

const (
	softwareProviderAWS       = "AWS"
	sortAsc                   = "asc"
	sortDesc                  = "desc"
	keyGroupByResults         = "GroupByResults"
	keyRegion                 = "Region"
	keyPackageName            = "PackageName"
	keyPackageVersion         = "PackageVersion"
	keyPackageType            = "PackageType"
	keyResourceRegion         = "ResourceRegion"
	keyResourceCloudPartition = "ResourceCloudPartition"
)

// softwareRows derives the software inventory from stored findings: one row
// per (resource, package) pair named by a Vulnerabilities[].VulnerablePackages
// entry. Caller holds b.mu.
func (b *InMemoryBackend) softwareRowsLocked() []map[string]any {
	seen := map[string]struct{}{}
	rows := []map[string]any{}

	for _, finding := range b.findings {
		account, _ := finding[keyAwsAccountID].(string)
		region, _ := finding[keyRegion].(string)
		resources, _ := finding["Resources"].([]any)
		vulns, _ := finding["Vulnerabilities"].([]any)

		for _, pkg := range vulnerablePackages(vulns) {
			for _, r := range resources {
				res, ok := r.(map[string]any)
				if !ok {
					continue
				}

				row := softwareRow(res, pkg, account, region)
				key := strings.Join([]string{
					asFindingString(row[fieldResourceID]), asFindingString(row[keyPackageName]),
					asFindingString(row[keyPackageVersion]), asFindingString(row[keyPackageType]),
				}, "\x00")

				if _, dup := seen[key]; dup || row[keyPackageName] == "" {
					continue
				}

				seen[key] = struct{}{}
				rows = append(rows, row)
			}
		}
	}

	return rows
}

func vulnerablePackages(vulns []any) []map[string]any {
	var out []map[string]any

	for _, v := range vulns {
		vuln, _ := v.(map[string]any)
		pkgs, _ := vuln["VulnerablePackages"].([]any)

		for _, p := range pkgs {
			if pkg, ok := p.(map[string]any); ok {
				out = append(out, pkg)
			}
		}
	}

	return out
}

func softwareRow(res, pkg map[string]any, account, region string) map[string]any {
	resRegion, _ := res[keyRegion].(string)
	if resRegion == "" {
		resRegion = region
	}

	return map[string]any{
		keyAccountID:              account,
		keyRegion:                 region,
		keyPackageName:            asFindingString(pkg["Name"]),
		keyPackageVersion:         asFindingString(pkg["Version"]),
		keyPackageType:            asFindingString(pkg["PackageManager"]),
		fieldResourceID:           asFindingString(res["Id"]),
		fieldResourceType:         asFindingString(res["Type"]),
		keyResourceRegion:         resRegion,
		"ResourceProvider":        softwareProviderAWS,
		"ResourceOwnerAccountId":  account,
		keyResourceCloudPartition: asFindingString(res["Partition"]),
	}
}

func filterSoftwareRows(rows []map[string]any, filters map[string]any) []map[string]any {
	out := make([]map[string]any, 0, len(rows))

	for _, row := range rows {
		if matchesFiltersV2(resourceTarget(row), filters) {
			out = append(out, row)
		}
	}

	return out
}

// SortCriterion is one entry of a software sort request.
type SortCriterion struct {
	Field string
	Desc  bool
}

// GetSoftwareV2 aggregates the inventory by (name, version, type) and counts
// the distinct resources carrying each package.
func (b *InMemoryBackend) GetSoftwareV2(
	filters map[string]any, sorts []SortCriterion, nextToken string, maxResults int,
) ([]map[string]any, string) {
	b.mu.RLock("GetSoftwareV2")
	defer b.mu.RUnlock()

	type agg struct {
		row   map[string]any
		count int
	}

	groups := map[string]*agg{}

	for _, row := range filterSoftwareRows(b.softwareRowsLocked(), filters) {
		key := strings.Join([]string{
			asFindingString(row[keyPackageName]), asFindingString(row[keyPackageVersion]),
			asFindingString(row[keyPackageType]),
		}, "\x00")

		g, ok := groups[key]
		if !ok {
			g = &agg{row: row}
			groups[key] = g
		}

		g.count++
	}

	all := make([]map[string]any, 0, len(groups))

	for _, g := range groups {
		item := map[string]any{keyPackageName: g.row[keyPackageName], "ResourceCount": g.count}

		for _, k := range []string{keyPackageVersion, keyPackageType} {
			if v := asFindingString(g.row[k]); v != "" {
				item[k] = v
			}
		}

		all = append(all, item)
	}

	sortSoftware(all, sorts, []string{keyPackageName, keyPackageVersion, keyPackageType})

	return paginateSlice(all, nextToken, maxResults, maxDefaultResults)
}

// GetSoftwareResourcesV2 lists the resources that carry the named package.
func (b *InMemoryBackend) GetSoftwareResourcesV2(
	name, version, pkgType string, filters map[string]any, sorts []SortCriterion, nextToken string, maxResults int,
) ([]map[string]any, string) {
	b.mu.RLock("GetSoftwareResourcesV2")
	defer b.mu.RUnlock()

	all := []map[string]any{}

	for _, row := range filterSoftwareRows(b.softwareRowsLocked(), filters) {
		if (name != "" && row[keyPackageName] != name) ||
			(version != "" && row[keyPackageVersion] != version) ||
			(pkgType != "" && row[keyPackageType] != pkgType) {
			continue
		}

		item := map[string]any{}

		for _, k := range []string{
			keyAccountID, keyRegion, fieldResourceID, fieldResourceType, keyResourceCloudPartition,
			"ResourceOwnerAccountId", "ResourceProvider", keyResourceRegion,
		} {
			if v := asFindingString(row[k]); v != "" {
				item[k] = v
			}
		}

		all = append(all, item)
	}

	sortSoftware(all, sorts, []string{fieldResourceID, keyAccountID})

	return paginateSlice(all, nextToken, maxResults, maxDefaultResults)
}

// GetSoftwareStatisticsV2 counts inventory rows per value of each rule's field.
func (b *InMemoryBackend) GetSoftwareStatisticsV2(
	rules []GroupByRule,
	sortOrder string,
	maxResults int,
) []map[string]any {
	b.mu.RLock("GetSoftwareStatisticsV2")
	defer b.mu.RUnlock()

	results := groupByResults(b.softwareRowsLocked(), rules, nil, sortOrder, func(item, filters map[string]any) bool {
		return matchesFiltersV2(resourceTarget(item), filters)
	})

	if maxResults > 0 {
		for _, r := range results {
			if vals, ok := r["GroupByValues"].([]map[string]any); ok && len(vals) > maxResults {
				r["GroupByValues"] = vals[:maxResults]
			}
		}
	}

	return results
}

func sortSoftware(items []map[string]any, sorts []SortCriterion, defaults []string) {
	slices.SortStableFunc(items, func(a, b map[string]any) int {
		for _, s := range sorts {
			if c := compareSoftware(a[s.Field], b[s.Field]); c != 0 {
				if s.Desc {
					return -c
				}

				return c
			}
		}

		for _, f := range defaults {
			if c := compareSoftware(a[f], b[f]); c != 0 {
				return c
			}
		}

		return 0
	})
}

func compareSoftware(a, b any) int {
	ai, aInt := a.(int)
	bi, bInt := b.(int)

	if aInt && bInt {
		return cmp.Compare(ai, bi)
	}

	return strings.Compare(asFindingString(a), asFindingString(b))
}
