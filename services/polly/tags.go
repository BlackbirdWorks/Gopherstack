package polly

import (
	"fmt"
	"maps"
	"strings"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
)

const (
	maxTagsPerResource = 50
	maxTagKeyLen       = 128
	maxTagValueLen     = 256
)

func validateTagMap(tags map[string]string) error {
	if len(tags) > maxTagsPerResource {
		return fmt.Errorf("%w: a resource can have at most %d tags", ErrTooManyTags, maxTagsPerResource)
	}

	for k, v := range tags {
		if k == "" || len(k) > maxTagKeyLen || len(v) > maxTagValueLen ||
			strings.HasPrefix(strings.ToLower(k), "aws:") {
			return fmt.Errorf("%w: tag %q is not valid", ErrInvalidTagParameter, k)
		}
	}

	return nil
}

// tagTarget resolves a lexicon or custom voice ARN to its tag map slot; the caller holds b.mu.
func (b *InMemoryBackend) tagTarget(resourceARN string) (func() map[string]string, func(map[string]string), error) {
	if !arn.HasService(resourceARN, "polly") {
		return nil, nil, fmt.Errorf("%w: %q is not a Polly ARN", ErrValidation, resourceARN)
	}

	_, resource, _ := strings.Cut(resourceARN, ":polly:")
	_, rest, _ := strings.Cut(resource, ":")
	_, rest, _ = strings.Cut(rest, ":")
	kind, id, _ := strings.Cut(rest, "/")

	switch kind {
	case "lexicon":
		if l, ok := b.lexicons.Get(id); ok && resourceARN == l.ARN {
			return func() map[string]string { return l.Tags }, func(m map[string]string) { l.Tags = m }, nil
		}
	case "voice":
		if v, ok := b.customVoices.Get(id); ok && resourceARN == b.customVoiceARN(id) {
			return func() map[string]string { return v.Tags }, func(m map[string]string) { v.Tags = m }, nil
		}
	}

	return nil, nil, fmt.Errorf("%w: resource %q", ErrResourceNotFound, resourceARN)
}

// TagResource adds or overwrites tags on a lexicon or custom voice.
func (b *InMemoryBackend) TagResource(resourceARN string, tags map[string]string) error {
	if err := validateTagMap(tags); err != nil {
		return err
	}

	b.mu.Lock("TagResource")
	defer b.mu.Unlock()

	get, set, err := b.tagTarget(resourceARN)
	if err != nil {
		return err
	}

	merged := maps.Clone(get())
	if merged == nil {
		merged = make(map[string]string, len(tags))
	}

	maps.Copy(merged, tags)

	if err = validateTagMap(merged); err != nil {
		return err
	}

	set(merged)

	return nil
}

// UntagResource removes tags by key; absent keys are ignored.
func (b *InMemoryBackend) UntagResource(resourceARN string, keys []string) error {
	b.mu.Lock("UntagResource")
	defer b.mu.Unlock()

	get, set, err := b.tagTarget(resourceARN)
	if err != nil {
		return err
	}

	remaining := maps.Clone(get())
	for _, k := range keys {
		delete(remaining, k)
	}

	set(remaining)

	return nil
}

// ListTagsForResource returns a copy of the resource's tags.
func (b *InMemoryBackend) ListTagsForResource(resourceARN string) (map[string]string, error) {
	b.mu.RLock("ListTagsForResource")
	defer b.mu.RUnlock()

	get, _, err := b.tagTarget(resourceARN)
	if err != nil {
		return nil, err
	}

	out := maps.Clone(get())
	if out == nil {
		out = map[string]string{}
	}

	return out, nil
}
