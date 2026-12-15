package redshift

import (
	"fmt"
	"slices"
)

const (
	identityFederationDefault = "DEFAULT"
	accountAttributesKey      = "account"
)

// systemRoleNames are the Amazon Redshift system-defined roles.
//
//nolint:gochecknoglobals // static lookup table, never mutated
var systemRoleNames = []string{"sys:dba", "sys:monitor", "sys:operator", "sys:secadmin", "sys:superuser"}

// identityFederationModes mirrors types.IdentityFederationValue in the pinned SDK.
//
//nolint:gochecknoglobals // static lookup table, never mutated
var identityFederationModes = []string{identityFederationDefault, "FEDERATED", "FEDERATED_WITH_GROUPS"}

// AccountAttributes holds the Region-wide account settings.
type AccountAttributes struct {
	Key                    string   `json:"key"`
	IdentityFederationMode string   `json:"identityFederationMode"`
	SystemRoles            []string `json:"systemRoles,omitempty"`
}

// AccountIdentityUpdate is a partial ModifyAccountAttributes request.
type AccountIdentityUpdate struct {
	Mode           string
	Roles          []string
	HasMode        bool
	HasSystemRoles bool
}

func accountAttributesKeyFn(v *AccountAttributes) string { return v.Key }

func (b *InMemoryBackend) accountAttributesLocked() *AccountAttributes {
	if a, ok := b.accountAttributes.Get(accountAttributesKey); ok {
		return a
	}

	return &AccountAttributes{Key: accountAttributesKey, IdentityFederationMode: identityFederationDefault}
}

func copyAccountAttributes(a *AccountAttributes) AccountAttributes {
	cp := *a
	cp.SystemRoles = slices.Clone(a.SystemRoles)

	return cp
}

// DescribeAccountIdentity returns the account identity configuration.
func (b *InMemoryBackend) DescribeAccountIdentity() AccountAttributes {
	b.mu.RLock("DescribeAccountIdentity")
	defer b.mu.RUnlock()

	return copyAccountAttributes(b.accountAttributesLocked())
}

// ModifyAccountAttributes applies a partial identity configuration update.
func (b *InMemoryBackend) ModifyAccountAttributes(u AccountIdentityUpdate) (AccountAttributes, error) {
	if u.HasMode && !slices.Contains(identityFederationModes, u.Mode) {
		return AccountAttributes{}, fmt.Errorf(
			"%w: IdentityFederation.Mode %q is not valid",
			ErrInvalidParameter,
			u.Mode,
		)
	}

	for _, r := range u.Roles {
		if !slices.Contains(systemRoleNames, r) {
			return AccountAttributes{}, fmt.Errorf("%w: %q is not a system-defined role", ErrInvalidParameter, r)
		}
	}

	b.mu.Lock("ModifyAccountAttributes")
	defer b.mu.Unlock()

	cur := copyAccountAttributes(b.accountAttributesLocked())

	if u.HasMode {
		cur.IdentityFederationMode = u.Mode
	}

	if u.HasSystemRoles {
		cur.SystemRoles = slices.Compact(slices.Sorted(slices.Values(u.Roles)))
	}

	b.accountAttributes.Put(&cur)

	return copyAccountAttributes(&cur), nil
}
