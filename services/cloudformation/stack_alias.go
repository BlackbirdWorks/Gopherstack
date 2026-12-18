package cloudformation

import (
	"errors"
	"fmt"
	"regexp"
)

var (
	// ErrAliasInvalid is a SetAlias alias that breaks the naming rules.
	ErrAliasInvalid = errors.New("invalid alias name")
	// ErrAliasExists is an alias that matches a stack name or another active alias.
	ErrAliasExists = errors.New("alias already in use")
	// ErrAliasNotFound is a RemoveAlias for an alias that is not set.
	ErrAliasNotFound = errors.New("alias does not exist")
	// ErrStackHasAlias is a SetAlias on a stack that already has one.
	ErrStackHasAlias = errors.New("stack already has an alias; remove it first")
)

var stackAliasPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]{0,127}$`)

// liveAliasLocked reports whether alias points at a stack that still exists.
func (b *InMemoryBackend) liveAliasLocked(alias string) bool {
	id, ok := b.stackAliases[alias]
	if !ok {
		return false
	}

	name, found := b.stackIDIndex[id]
	if !found {
		return false
	}

	s, ok := b.stacks.Get(name)

	return ok && s.StackStatus != statusDeleteComplete
}

// SetAlias lets alias stand in for the stack's name in every call that takes a StackName.
func (b *InMemoryBackend) SetAlias(alias, stackName string) error {
	b.mu.Lock("SetAlias")
	defer b.mu.Unlock()

	if !stackAliasPattern.MatchString(alias) {
		return fmt.Errorf(
			"%w: %q must start with a letter, use only letters, digits and hyphens, and be at most 128 characters",
			ErrAliasInvalid,
			alias,
		)
	}

	stack, ok := b.resolveStack(stackName)
	if !ok || stack.StackStatus == statusDeleteComplete {
		return fmt.Errorf("%w: Stack [%s] does not exist", ErrStackNotFound, stackName)
	}

	if existing, taken := b.stacks.Get(alias); taken && existing.StackStatus != statusDeleteComplete {
		return fmt.Errorf("%w: %s matches an existing stack name", ErrAliasExists, alias)
	}

	if b.liveAliasLocked(alias) {
		return fmt.Errorf("%w: %s", ErrAliasExists, alias)
	}

	for other, id := range b.stackAliases {
		if id != stack.StackID {
			continue
		}

		if b.liveAliasLocked(other) {
			return fmt.Errorf("%w: %s", ErrStackHasAlias, other)
		}

		delete(b.stackAliases, other)
	}

	b.stackAliases[alias] = stack.StackID

	return nil
}

// RemoveAlias unsets an alias; the stack keeps its name.
func (b *InMemoryBackend) RemoveAlias(alias string) error {
	b.mu.Lock("RemoveAlias")
	defer b.mu.Unlock()

	if _, ok := b.stackAliases[alias]; !ok {
		return fmt.Errorf("%w: %s", ErrAliasNotFound, alias)
	}

	delete(b.stackAliases, alias)

	return nil
}
