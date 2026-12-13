package bedrockagentcorecontrol

import (
	"maps"
	"slices"
	"strings"
)

const (
	keyFilter         = "filter"
	keyCountByField   = "exampleCountByField"
	keyExampleFields  = "exampleFields"
	keyGenerationIDs  = "generationIds"
	keyAnyOf          = "anyOf"
	opListDatasets    = "ListDatasets"
	opListVersions    = "ListDatasetVersions"
	opListExamples    = "ListDatasetExamples"
	maxGenerationIDs  = 1
	exampleFieldTurns = "TURNS"
)

// exampleFieldKeys maps the ExampleField enum to the example member it names.
func exampleFieldKeys() map[string]string {
	return map[string]string{exampleFieldTurns: "turns", "INPUT": "input", "ACTOR_PROFILE": "actor_profile"}
}

// countKeys maps the ExampleField enum to the ExampleCountByField member that counts it.
func countKeys() map[string]string {
	return map[string]string{exampleFieldTurns: "turns", "INPUT": "input", "ACTOR_PROFILE": "actorProfile"}
}

func hasField(ex any, field string) bool {
	m, ok := ex.(map[string]any)

	return ok && m[exampleFieldKeys()[field]] != nil
}

func hasAny(ex any, fields []string) bool {
	return slices.ContainsFunc(fields, func(f string) bool { return hasField(ex, f) })
}

// countByField is the ExampleCountByField value of a set of examples.
func countByField(examples []any) map[string]any {
	out := map[string]any{}

	for field, key := range countKeys() {
		n := 0

		for _, ex := range examples {
			if hasField(ex, field) {
				n++
			}
		}

		out[key] = float64(n)
	}

	return out
}

// withCounts records the example count and the per-field counts of examples on a dataset or version document.
func withCounts(doc map[string]any, examples []any) {
	doc["exampleCount"] = float64(len(examples))
	doc[keyCountByField] = countByField(examples)
}

type countCondition struct {
	min   *float64
	max   *float64
	anyOf []string
}

func fieldNames(v any) ([]string, error) {
	list, _ := v.([]any)
	if len(list) == 0 {
		return nil, invalid("anyOf must name at least one example field")
	}

	out := make([]string, 0, len(list))

	for _, e := range list {
		s, _ := e.(string)
		if _, ok := exampleFieldKeys()[s]; !ok {
			return nil, invalid(
				"Value '%v' at 'anyOf' failed to satisfy constraint: Member must satisfy enum value set: [%s]",
				e,
				strings.Join(slices.Sorted(maps.Keys(exampleFieldKeys())), ", "),
			)
		}

		out = append(out, s)
	}

	return out, nil
}

func number(m map[string]any, k string) *float64 {
	if v, ok := m[k].(float64); ok {
		return &v
	}

	return nil
}

func countConditions(f map[string]any) ([]countCondition, error) {
	raw, _ := f[keyCountByField].([]any)
	out := make([]countCondition, 0, len(raw))

	for _, e := range raw {
		m, _ := e.(map[string]any)

		fields, err := fieldNames(m[keyAnyOf])
		if err != nil {
			return nil, err
		}

		c := countCondition{anyOf: fields, min: number(m, "min"), max: number(m, "max")}
		if c.min != nil && c.max != nil && *c.min > *c.max {
			return nil, invalid("min must not be greater than max")
		}

		out = append(out, c)
	}

	return out, nil
}

// validateDatasetFilter checks the filter of the three dataset list operations.
func validateDatasetFilter(op string, in args) error {
	f := in.obj(keyFilter)
	if f == nil {
		return nil
	}

	switch op {
	case opListDatasets, opListVersions:
		_, err := countConditions(f)

		return err
	case opListExamples:
		if len(listOf(f, keyGenerationIDs)) > maxGenerationIDs {
			return invalid("generationIds must hold at most %d id", maxGenerationIDs)
		}

		for _, e := range listOf(f, keyExampleFields) {
			m, _ := e.(map[string]any)
			if _, err := fieldNames(m[keyAnyOf]); err != nil {
				return err
			}
		}
	}

	return nil
}

func examplesOf(r *Resource) []any {
	if _, ok := r.Doc["examples"]; ok {
		return listOf(r.Doc, "examples")
	}

	return exampleList(r)
}

// matchesCountFilter keeps a dataset or version whose example counts meet at least one condition.
func matchesCountFilter(r *Resource, f map[string]any) bool {
	conds, err := countConditions(f)
	if err != nil || len(conds) == 0 {
		return true
	}

	examples := examplesOf(r)

	return slices.ContainsFunc(conds, func(c countCondition) bool {
		n := 0

		for _, ex := range examples {
			if hasAny(ex, c.anyOf) {
				n++
			}
		}

		v := float64(n)

		return (c.min == nil || v >= *c.min) && (c.max == nil || v <= *c.max)
	})
}

// filterExamples applies ListDatasetExamples filters. No example records a dataset generation, so a
// generationIds filter matches none.
func filterExamples(examples []any, f map[string]any) []any {
	if f == nil {
		return examples
	}

	if len(listOf(f, keyGenerationIDs)) > 0 {
		return []any{}
	}

	conds := listOf(f, keyExampleFields)
	if len(conds) == 0 {
		return examples
	}

	out := make([]any, 0, len(examples))

	for _, ex := range examples {
		for _, c := range conds {
			m, _ := c.(map[string]any)

			fields, _ := fieldNames(m[keyAnyOf])
			if hasAny(ex, fields) {
				out = append(out, ex)

				break
			}
		}
	}

	return out
}
