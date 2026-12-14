package rds

import (
	"fmt"
	"net/url"
	"slices"
)

const (
	filterNameClusterGroupID         = "db-cluster-group-id"
	filterNameClusterGroupResourceID = "db-cluster-group-resource-id"
	filterNameClusterGroupSnapshotID = "db-cluster-group-snapshot-id"
)

// applyNamedFilters applies Filters.Filter.N to items: filters AND together,
// a filter's values OR-match, and an unknown name is InvalidParameterValue.
func applyNamedFilters[T any](
	vals url.Values, items []T, match func(item T, name string, values []string) bool, known ...string,
) ([]T, error) {
	filters := parseDescribeFilters(vals)
	if len(filters) == 0 {
		return items, nil
	}
	for name, values := range filters {
		if !slices.Contains(known, name) || len(values) == 0 {
			return nil, fmt.Errorf("%w: Unrecognized filter name: %s", ErrInvalidParameter, name)
		}
	}

	out := make([]T, 0, len(items))
	for _, it := range items {
		ok := true
		for name, values := range filters {
			if !match(it, name, values) {
				ok = false

				break
			}
		}
		if ok {
			out = append(out, it)
		}
	}

	return out, nil
}

// The SDK documents no filter names for the cluster-group describe ops; these
// follow the sibling Describe* naming.
func applyClusterGroupFilters(vals url.Values, groups []DBClusterGroup) ([]DBClusterGroup, error) {
	return applyNamedFilters(vals, groups, func(g DBClusterGroup, name string, values []string) bool {
		switch name {
		case filterNameClusterGroupID:
			return containsFoldIDOrARN(values, g.Identifier)
		case filterNameClusterGroupResourceID:
			return slices.Contains(values, g.ResourceID)
		case filterNameEngine:
			return slices.Contains(values, g.Engine)
		default:
			return slices.Contains(values, g.Status)
		}
	}, filterNameClusterGroupID, filterNameClusterGroupResourceID, filterNameEngine, filterNameStatus)
}

func applyClusterGroupSnapshotFilters(
	vals url.Values, snaps []DBClusterGroupSnapshot,
) ([]DBClusterGroupSnapshot, error) {
	return applyNamedFilters(vals, snaps, func(s DBClusterGroupSnapshot, name string, values []string) bool {
		switch name {
		case filterNameClusterGroupID:
			return containsFoldIDOrARN(values, s.GroupIdentifier)
		case filterNameClusterGroupSnapshotID:
			return containsFoldIDOrARN(values, s.Identifier)
		case filterNameSnapshotType:
			return slices.Contains(values, s.SnapshotType)
		default:
			return slices.Contains(values, s.Engine)
		}
	}, filterNameClusterGroupID, filterNameClusterGroupSnapshotID, filterNameSnapshotType, filterNameEngine)
}

func applyClusterGroupBackupFilters(
	vals url.Values, backups []DBClusterGroupAutomatedBackup,
) ([]DBClusterGroupAutomatedBackup, error) {
	return applyNamedFilters(vals, backups, func(b DBClusterGroupAutomatedBackup, name string, values []string) bool {
		switch name {
		case filterNameClusterGroupID:
			return containsFoldIDOrARN(values, b.GroupIdentifier)
		case filterNameClusterGroupResourceID:
			return slices.Contains(values, b.ResourceID)
		case filterNameEngine:
			return slices.Contains(values, b.Engine)
		default:
			return slices.Contains(values, b.Status)
		}
	}, filterNameClusterGroupID, filterNameClusterGroupResourceID, filterNameEngine, filterNameStatus)
}
