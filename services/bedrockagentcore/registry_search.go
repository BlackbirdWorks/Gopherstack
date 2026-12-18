package bedrockagentcore

import (
	"context"
	"encoding/json/v2"
	"errors"
	"slices"
	"strings"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	"github.com/blackbirdworks/gopherstack/pkgs/restroute"
)

const (
	searchDefaultResults = 10
	searchMaxResults     = 20
	maxFilterDepth       = 8
)

func filterableFields() []string { return []string{keyName, "descriptorType", keyVersion} }

func (b *InMemoryBackend) searchRegistryRecords(ctx context.Context, req *restroute.Request) (any, int, error) {
	in, err := decodeDoc(req)
	if err != nil {
		return nil, 0, err
	}

	ids, query := listOf(in, "registryIds"), strOf(in, "searchQuery")
	if len(ids) != 1 || query == "" {
		return nil, 0, invalid("registryIds must name exactly one registry and searchQuery is required")
	}

	limit := searchDefaultResults
	if _, set := in["maxResults"]; set {
		limit = intOf(in, "maxResults")
	}

	if limit < 1 || limit > searchMaxResults {
		return nil, 0, invalid("maxResults must be between 1 and %d", searchMaxResults)
	}

	filter, hasFilter := in["filters"]
	if hasFilter {
		if err = validateFilter(filter, 0); err != nil {
			return nil, 0, err
		}
	}

	registry, _ := ids[0].(string)

	c := b.ctl()
	if c == nil {
		return nil, 0, internal("the control plane is not wired")
	}

	recs, err := c.RegistryRecords(b.scopeOf(ctx), registry)

	switch {
	case errors.Is(err, ErrNotFound):
		return nil, 0, notFound("registry %q not found", registry)
	case err != nil:
		return nil, 0, internal("registry lookup failed")
	}

	return doc{"registryRecords": rankRegistryRecords(recs, query, filter, hasFilter, limit)}, 0, nil
}

func rankRegistryRecords(recs []RegistryRecordInfo, query string, filter any, hasFilter bool, limit int) []any {
	var kept []RegistryRecordInfo

	for _, r := range recs {
		if !hasFilter || filterMatches(filter, r.Summary) {
			kept = append(kept, r)
		}
	}

	texts := make([]string, len(kept))
	for i, r := range kept {
		texts[i] = registryText(r.Summary)
	}

	scores := bm25(query, texts)
	order := make([]int, 0, len(kept))

	for i, s := range scores {
		if s > 0 {
			order = append(order, i)
		}
	}

	slices.SortStableFunc(order, func(x, y int) int {
		switch {
		case scores[x] > scores[y]:
			return -1
		case scores[x] < scores[y]:
			return 1
		default:
			return 0
		}
	})

	out := make([]any, 0, min(limit, len(order)))
	for _, i := range order[:min(limit, len(order))] {
		out = append(out, kept[i].Summary)
	}

	return out
}

func registryText(sum map[string]any) string {
	var sb strings.Builder

	for _, k := range []string{keyName, "description", "descriptorType", "version"} {
		if v, ok := sum[k].(string); ok {
			sb.WriteString(v)
			sb.WriteByte(' ')
		}
	}

	if d, ok := sum["descriptors"]; ok {
		raw, _ := json.Marshal(d, jsonx.V1())
		sb.Write(raw)
	}

	return sb.String()
}

func validateFilter(f any, depth int) error {
	m, ok := f.(map[string]any)
	if !ok || len(m) == 0 || depth > maxFilterDepth {
		return invalid("filters must be a JSON object of field and logical operators")
	}

	for k, v := range m {
		var err error

		if k == "$and" || k == "$or" {
			err = validateLogical(k, v, depth)
		} else {
			err = validateField(k, v)
		}

		if err != nil {
			return err
		}
	}

	return nil
}

func validateLogical(op string, v any, depth int) error {
	list, _ := v.([]any)
	if len(list) == 0 {
		return invalid("%s needs a non-empty list of filters", op)
	}

	for _, sub := range list {
		if err := validateFilter(sub, depth+1); err != nil {
			return err
		}
	}

	return nil
}

func validateField(field string, v any) error {
	if !slices.Contains(filterableFields(), field) {
		return invalid("filters cannot use field %q; filterable fields are %v", field, filterableFields())
	}

	return validateFieldOps(field, v)
}

func validateFieldOps(field string, v any) error {
	ops, ok := v.(map[string]any)
	if !ok || len(ops) == 0 {
		return invalid("filter on %s needs an operator object", field)
	}

	for op, arg := range ops {
		switch op {
		case "$eq", "$ne":
			if _, isStr := arg.(string); !isStr {
				return invalid("%s on %s needs a string", op, field)
			}
		case "$in":
			list, _ := arg.([]any)
			if len(list) == 0 {
				return invalid("$in on %s needs a non-empty list", field)
			}
		default:
			return invalid("unsupported filter operator %q", op)
		}
	}

	return nil
}

func filterMatches(f any, sum map[string]any) bool {
	m, _ := f.(map[string]any)

	for k, v := range m {
		switch k {
		case "$and":
			list, _ := v.([]any)
			if !slices.ContainsFunc(list, func(sub any) bool { return !filterMatches(sub, sum) }) {
				continue
			}

			return false
		case "$or":
			list, _ := v.([]any)
			if !slices.ContainsFunc(list, func(sub any) bool { return filterMatches(sub, sum) }) {
				return false
			}
		default:
			ops, _ := v.(map[string]any)
			if !fieldMatches(ops, strOf(sum, k)) {
				return false
			}
		}
	}

	return true
}

func fieldMatches(ops map[string]any, have string) bool {
	for op, arg := range ops {
		want, _ := arg.(string)
		list, _ := arg.([]any)

		switch {
		case op == "$eq" && have != want, op == "$ne" && have == want:
			return false
		case op == "$in" && !slices.ContainsFunc(list, func(x any) bool { return x == have }):
			return false
		}
	}

	return true
}
