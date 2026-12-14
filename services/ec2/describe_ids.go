package ec2

import (
	"fmt"
	"maps"
	"net/url"
	"strings"

	"github.com/blackbirdworks/gopherstack/pkgs/store"
)

// listByIDs copies every row, or the rows named by ids, failing with notFound
// for an unknown ID. Callers hold b.mu.
func listByIDs[V any](t *store.Table[V], ids []string, notFound error) ([]V, error) {
	if len(ids) == 0 {
		all := t.All()
		out := make([]V, 0, len(all))

		for _, v := range all {
			out = append(out, *v)
		}

		return out, nil
	}

	out := make([]V, 0, len(ids))

	for _, id := range ids {
		v, ok := t.Get(id)
		if !ok {
			return nil, fmt.Errorf("%w: %s", notFound, id)
		}

		out = append(out, *v)
	}

	return out, nil
}

func requireParam(name, value string) error {
	if value == "" {
		return fmt.Errorf("%w: %s is required", ErrMissingParameter, name)
	}

	return nil
}

// renameFilter rewrites filter name from to to in a copy of vals, for filters
// whose documented name differs from the wire field they match.
func renameFilter(vals url.Values, from, to string) url.Values {
	out := maps.Clone(vals)

	for k, v := range out {
		if strings.HasSuffix(k, ".Name") && len(v) == 1 && v[0] == from {
			out[k] = []string{to}
		}
	}

	return out
}
