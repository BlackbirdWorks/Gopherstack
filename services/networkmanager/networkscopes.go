package networkmanager

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
	"github.com/blackbirdworks/gopherstack/pkgs/page"
	"github.com/blackbirdworks/gopherstack/pkgs/tags"
)

const (
	scopeStatePending   = "PENDING"
	scopeStateAvailable = "AVAILABLE"
	scopeStateUpdating  = "UPDATING"
	scopeStateDeleting  = "DELETING"
	scopeStateDeleted   = "DELETED"
	scopeStateFailed    = "FAILED"

	principalAssociating    = "ASSOCIATING"
	principalAssociated     = "ASSOCIATED"
	principalDisassociating = "DISASSOCIATING"

	scopeAccessAccounts      = "ACCOUNTS"
	scopeAccessOrganizations = "ORGANIZATIONS"

	scopeDeletedRetention  = 2 * time.Hour
	maxScopePrincipalQuery = 100
	resourceNetworkScope   = "NETWORK_SCOPE"
	resourceScopePrincipal = "NETWORK_SCOPE_PRINCIPAL"
	resourceTypeScope      = "network-scope"
)

var (
	scopeNameRe = regexp.MustCompile(`^[A-Za-z0-9 ._:/+=@-]{1,128}$`)
	accountIDRe = regexp.MustCompile(`^[0-9]{12}$`)
)

// NetworkScope defines the accounts and Regions that AWS Ops Agent for networking analyzes.
type NetworkScope struct {
	CreatedAt  time.Time
	DeletedAt  time.Time
	Tags       *tags.Tags
	ScopeID    string
	ScopeArn   string
	Name       string
	AccessMode string
	State      string
	Regions    []string
}

func (s *NetworkScope) clone() *NetworkScope {
	if s == nil {
		return nil
	}

	cp := *s
	cp.Regions = slices.Clone(s.Regions)

	return &cp
}

// NetworkScopePrincipal is an account associated with a network scope.
type NetworkScopePrincipal struct {
	ScopeID   string
	Principal string
	State     string
	Regions   []string
}

func (p *NetworkScopePrincipal) clone() *NetworkScopePrincipal {
	if p == nil {
		return nil
	}

	cp := *p
	cp.Regions = slices.Clone(p.Regions)

	return &cp
}

func scopePrincipalKey(scopeID, principal string) string { return scopeID + "#" + principal }

func scopePrincipalKeyFn(p *NetworkScopePrincipal) string {
	return scopePrincipalKey(p.ScopeID, p.Principal)
}

func (b *InMemoryBackend) networkScopeARN(id string) string {
	return arn.BuildGlobal("networkmanager", b.region, b.accountID, "network-scope/"+id)
}

func validateScopeRegions(regions []string) error {
	if len(regions) == 0 {
		return validationError("NetworkScopeRegions must contain at least one Region")
	}

	seen := make(map[string]bool, len(regions))

	for _, r := range regions {
		if !regionNameRe.MatchString(r) {
			return validationError("NetworkScopeRegions contains an invalid Region: " + r)
		}

		if seen[r] {
			return validationError("NetworkScopeRegions contains a duplicate Region: " + r)
		}

		seen[r] = true
	}

	return nil
}

// scopeLocked returns a visible scope; a DELETED scope disappears 2 hours after deletion.
func (b *InMemoryBackend) scopeLocked(id string) (*NetworkScope, bool) {
	s, ok := b.networkScopes.Get(id)
	if !ok || (s.State == scopeStateDeleted && nowUTC().Sub(s.DeletedAt) >= scopeDeletedRetention) {
		return nil, false
	}

	return s, true
}

func (b *InMemoryBackend) purgeExpiredScopesLocked() {
	for _, s := range b.networkScopes.Snapshot() {
		if s.State == scopeStateDeleted && nowUTC().Sub(s.DeletedAt) >= scopeDeletedRetention {
			closeTags(s.Tags)
			b.networkScopes.Delete(s.ScopeID)
		}
	}
}

// CreateNetworkScope creates a network scope.
func (b *InMemoryBackend) CreateNetworkScope(
	name, accessMode string, regions []string, tagMap map[string]string,
) (*NetworkScope, error) {
	if !scopeNameRe.MatchString(name) {
		return nil, validationError("Name must be 1-128 characters of letters, numbers, spaces, and . _ : / + = @ -")
	}

	if accessMode != scopeAccessAccounts && accessMode != scopeAccessOrganizations {
		return nil, validationError("AccessMode must be ACCOUNTS or ORGANIZATIONS")
	}

	if err := validateScopeRegions(regions); err != nil {
		return nil, err
	}

	b.mu.Lock("CreateNetworkScope")
	defer b.mu.Unlock()

	b.purgeExpiredScopesLocked()

	id := awsid.New("network-scope-")
	s := &NetworkScope{
		ScopeID:    id,
		ScopeArn:   b.networkScopeARN(id),
		Name:       name,
		AccessMode: accessMode,
		State:      scopeStatePending,
		Regions:    slices.Clone(regions),
		CreatedAt:  nowUTC(),
		Tags:       tags.FromMap("networkmanager.networkscope."+id+".tags", tagMap),
	}
	b.networkScopes.Put(s)

	scheduleAdvance(b, "NetworkScopeAvailable", b.networkScopes, id,
		func(v *NetworkScope) *string { return &v.State }, scopeStatePending, scopeStateAvailable)

	return s.clone(), nil
}

// GetNetworkScope returns one network scope.
func (b *InMemoryBackend) GetNetworkScope(id string) (*NetworkScope, error) {
	b.mu.RLock("GetNetworkScope")
	defer b.mu.RUnlock()

	s, ok := b.scopeLocked(id)
	if !ok {
		return nil, notFoundError(resourceNetworkScope, id)
	}

	return s.clone(), nil
}

// ListNetworkScopes lists network scopes.
func (b *InMemoryBackend) ListNetworkScopes(token string, limit int) page.Page[*NetworkScope] {
	b.mu.RLock("ListNetworkScopes")
	defer b.mu.RUnlock()

	all := b.networkScopes.Snapshot()
	all = slices.DeleteFunc(all, func(s *NetworkScope) bool {
		_, ok := b.scopeLocked(s.ScopeID)

		return !ok
	})

	return sortAndPage(all, func(s *NetworkScope) string { return s.ScopeID }, (*NetworkScope).clone, token, limit)
}

// UpdateNetworkScope changes the name or Regions of a network scope.
func (b *InMemoryBackend) UpdateNetworkScope(id string, name *string, regions []string) (*NetworkScope, error) {
	if name == nil && regions == nil {
		return nil, validationError("Specify at least one of Name or NetworkScopeRegions")
	}

	if name != nil && !scopeNameRe.MatchString(*name) {
		return nil, validationError("Name must be 1-128 characters of letters, numbers, spaces, and . _ : / + = @ -")
	}

	if regions != nil {
		if err := validateScopeRegions(regions); err != nil {
			return nil, err
		}
	}

	b.mu.Lock("UpdateNetworkScope")
	defer b.mu.Unlock()

	s, ok := b.scopeLocked(id)
	if !ok {
		return nil, notFoundError(resourceNetworkScope, id)
	}

	if s.State != scopeStateAvailable {
		return nil, conflictError(resourceNetworkScope, id, "network scope must be AVAILABLE (state="+s.State+")")
	}

	if name != nil {
		s.Name = *name
	}

	if regions != nil && !slices.Equal(regions, s.Regions) {
		s.Regions = slices.Clone(regions)
		s.State = scopeStateUpdating

		for _, p := range b.networkScopePrincipals.Snapshot() {
			if p.ScopeID == id {
				p.Regions = slices.Clone(regions)
			}
		}

		scheduleAdvance(b, "NetworkScopeUpdated", b.networkScopes, id,
			func(v *NetworkScope) *string { return &v.State }, scopeStateUpdating, scopeStateAvailable)
	}

	return s.clone(), nil
}

// DeleteNetworkScope deletes a network scope; it stays visible as DELETED for 2 hours.
func (b *InMemoryBackend) DeleteNetworkScope(id string) (*NetworkScope, error) {
	b.mu.Lock("DeleteNetworkScope")
	defer b.mu.Unlock()

	s, ok := b.scopeLocked(id)
	if !ok {
		return nil, notFoundError(resourceNetworkScope, id)
	}

	switch s.State {
	case scopeStateDeleting, scopeStateDeleted:
		return s.clone(), nil
	case scopeStateAvailable, scopeStateUpdating, scopeStateFailed:
	default:
		return nil, conflictError(resourceNetworkScope, id, "network scope can't be deleted in state "+s.State)
	}

	for _, p := range b.networkScopePrincipals.Snapshot() {
		if p.ScopeID == id {
			b.networkScopePrincipals.Delete(scopePrincipalKeyFn(p))
		}
	}

	s.State = scopeStateDeleting

	b.work.After("NetworkScopeDeleted", b.transitionDelay, func() {
		b.mu.Lock("NetworkScopeDeleted")
		defer b.mu.Unlock()

		if v, found := b.networkScopes.Get(id); found && v.State == scopeStateDeleting {
			v.State = scopeStateDeleted
			v.DeletedAt = nowUTC()
		}
	})

	return s.clone(), nil
}

// AssociateNetworkScopePrincipal associates an account with a network scope.
func (b *InMemoryBackend) AssociateNetworkScopePrincipal(scopeID, principal string) (*NetworkScopePrincipal, error) {
	if !accountIDRe.MatchString(principal) {
		return nil, validationError("Principal must be a 12-digit AWS account ID")
	}

	b.mu.Lock("AssociateNetworkScopePrincipal")
	defer b.mu.Unlock()

	s, ok := b.scopeLocked(scopeID)
	if !ok {
		return nil, notFoundError(resourceNetworkScope, scopeID)
	}

	if s.State != scopeStateAvailable {
		return nil, conflictError(resourceNetworkScope, scopeID, "network scope must be AVAILABLE (state="+s.State+")")
	}

	key := scopePrincipalKey(scopeID, principal)
	if _, exists := b.networkScopePrincipals.Get(key); exists {
		return nil, conflictError(
			resourceScopePrincipal,
			principal,
			"the account is already a principal of the network scope",
		)
	}

	p := &NetworkScopePrincipal{
		ScopeID: scopeID, Principal: principal, State: principalAssociating, Regions: slices.Clone(s.Regions),
	}
	b.networkScopePrincipals.Put(p)

	scheduleAdvance(b, "NetworkScopePrincipalAssociated", b.networkScopePrincipals, key,
		func(v *NetworkScopePrincipal) *string { return &v.State }, principalAssociating, principalAssociated)

	return p.clone(), nil
}

// DisassociateNetworkScopePrincipal removes a principal from a network scope.
func (b *InMemoryBackend) DisassociateNetworkScopePrincipal(scopeID, principal string) (*NetworkScopePrincipal, error) {
	b.mu.Lock("DisassociateNetworkScopePrincipal")
	defer b.mu.Unlock()

	s, ok := b.scopeLocked(scopeID)
	if !ok {
		return nil, notFoundError(resourceNetworkScope, scopeID)
	}

	if s.State != scopeStateAvailable {
		return nil, conflictError(resourceNetworkScope, scopeID, "network scope must be AVAILABLE (state="+s.State+")")
	}

	key := scopePrincipalKey(scopeID, principal)

	p, exists := b.networkScopePrincipals.Get(key)
	if !exists {
		return nil, notFoundError(resourceScopePrincipal, principal)
	}

	if p.State != principalDisassociating {
		p.State = principalDisassociating
		scheduleRemoval(b, "NetworkScopePrincipalRemoved", b.networkScopePrincipals, key)
	}

	return p.clone(), nil
}

// ListNetworkScopePrincipals lists the principals of a network scope.
func (b *InMemoryBackend) ListNetworkScopePrincipals(
	scopeID string, principals []string, token string, limit int,
) (page.Page[*NetworkScopePrincipal], error) {
	if len(principals) > maxScopePrincipalQuery {
		return page.Page[*NetworkScopePrincipal]{}, validationError(
			fmt.Sprintf("principals accepts at most %d values", maxScopePrincipalQuery))
	}

	b.mu.RLock("ListNetworkScopePrincipals")
	defer b.mu.RUnlock()

	if _, ok := b.scopeLocked(scopeID); !ok {
		return page.Page[*NetworkScopePrincipal]{}, notFoundError(resourceNetworkScope, scopeID)
	}

	all := b.networkScopePrincipals.Snapshot()
	all = slices.DeleteFunc(all, func(p *NetworkScopePrincipal) bool {
		return p.ScopeID != scopeID || (len(principals) > 0 && !slices.Contains(principals, p.Principal))
	})
	sort.Slice(all, func(i, j int) bool { return all[i].Principal < all[j].Principal })

	return page.New(cloneAll(all, (*NetworkScopePrincipal).clone), token, limit, defaultPageLimit), nil
}
