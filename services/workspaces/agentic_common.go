package workspaces

import (
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/blackbirdworks/gopherstack/pkgs/idempotency"
	"github.com/blackbirdworks/gopherstack/pkgs/page"
)

func validateAgenticMaxResults(maxResults *int32, hi int) (int, error) {
	if maxResults == nil {
		return 0, nil
	}

	if *maxResults < 1 || int(*maxResults) > hi {
		return 0, validationErr("MaxResults must be between 1 and %d", hi)
	}

	return int(*maxResults), nil
}

func paginateAgentic[T any](all []T, token string, maxResults *int32, hi, def int) (page.Page[T], error) {
	limit, err := validateAgenticMaxResults(maxResults, hi)
	if err != nil {
		return page.Page[T]{}, err
	}

	if token != "" && page.ValidateToken(token) != nil {
		return page.Page[T]{}, validationErr("The NextToken is invalid.")
	}

	return page.New(all, token, limit, def), nil
}

func validateAgenticName(name string) error {
	if name == "" || len(name) > maxAgenticNameLen {
		return validationErr("Name must be between 1 and %d characters", maxAgenticNameLen)
	}

	return nil
}

func validateAgenticTags(tags map[string]string) error {
	if len(tags) > maxAgenticTags {
		return quotaErr("a resource can have at most %d tags", maxAgenticTags)
	}

	for k, v := range tags {
		if err := validateNewTagEntry(k, v); err != nil {
			return err
		}
	}

	return nil
}

func validateNewTagEntry(k, v string) error {
	if k == "" || len(k) > maxTagKeyLen {
		return validationErr("tag key must be between 1 and %d characters", maxTagKeyLen)
	}

	if len(v) > maxTagValueLen {
		return validationErr("tag value for key %q exceeds %d characters", k, maxTagValueLen)
	}

	return nil
}

// uniqueStrings keeps the first occurrence of each value.
func uniqueStrings(in []string) []string {
	out := make([]string, 0, len(in))

	for _, s := range in {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}

	return out
}

func requireIDs(field string, ids []string) ([]string, error) {
	ids = uniqueStrings(ids)
	if len(ids) == 0 {
		return nil, validationErr("%s must contain at least one identifier", field)
	}

	if slices.Contains(ids, "") {
		return nil, validationErr("%s must not contain empty identifiers", field)
	}

	return ids, nil
}

func validTextBody(s string, maxBytes int) bool {
	return utf8.ValidString(s) && len(s) <= maxBytes
}

func hasDisallowedControl(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool {
		return r < 0x20 && r != '\t' && r != '\n' && r != '\r' || r == 0x7f
	}) >= 0
}

func sortedCopy(in []string) []string {
	out := slices.Clone(in)
	sort.Strings(out)

	return out
}

func removeStrings(from []string, drop []string) []string {
	out := make([]string, 0, len(from))

	for _, s := range from {
		if !slices.Contains(drop, s) {
			out = append(out, s)
		}
	}

	return out
}

func appendMissing(to []string, add []string) []string {
	out := slices.Clone(to)

	for _, s := range add {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}

	return out
}

func agenticFingerprint(v any) string { return idempotency.Fingerprint(v) }

func (b *InMemoryBackend) putTagsLocked(id string, tags map[string]string) {
	if len(tags) == 0 {
		return
	}

	b.tags[id] = cloneTags(tags)
}
