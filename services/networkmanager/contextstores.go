package networkmanager

import (
	"slices"
	"sort"
	"time"
	"unicode"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
	"github.com/blackbirdworks/gopherstack/pkgs/page"
	"github.com/blackbirdworks/gopherstack/pkgs/tags"
)

const (
	contextStorePending   = "PENDING"
	contextStoreAvailable = "AVAILABLE"
	contextStoreUpdating  = "UPDATING"
	contextStoreDeleting  = "DELETING"

	contextAssocAssociating    = "ASSOCIATING"
	contextAssocAssociated     = "ASSOCIATED"
	contextAssocDisassociating = "DISASSOCIATING"
	contextAssocFailed         = "FAILED"

	resourceContextStore      = "CONTEXT_STORE"
	resourceContextStoreAssoc = "CONTEXT_STORE_ASSOCIATION"
	resourceTypeContextStore  = "context-store"
)

// ContextStore holds context entries for the resources behind associated transit gateways.
type ContextStore struct {
	CreatedAt       time.Time
	Tags            *tags.Tags
	ContextStoreID  string
	ContextStoreArn string
	GlobalNetworkID string
	Description     string
	State           string
}

func (c *ContextStore) clone() *ContextStore {
	if c == nil {
		return nil
	}

	cp := *c

	return &cp
}

// ContextStoreAssociation links a transit gateway to a context store.
type ContextStoreAssociation struct {
	CreatedAt         time.Time
	ContextStoreID    string
	TransitGatewayArn string
	State             string
}

func (a *ContextStoreAssociation) clone() *ContextStoreAssociation {
	if a == nil {
		return nil
	}

	cp := *a

	return &cp
}

func contextAssocKey(storeID, tgwArn string) string { return storeID + "#" + tgwArn }

func contextAssocKeyFn(a *ContextStoreAssociation) string {
	return contextAssocKey(a.ContextStoreID, a.TransitGatewayArn)
}

func (b *InMemoryBackend) contextStoreARN(id string) string {
	return arn.BuildGlobal("networkmanager", b.region, b.accountID, "context-store/"+id)
}

func validatePrintableASCII(field, v string) error {
	for _, r := range v {
		if r > unicode.MaxASCII || !unicode.IsPrint(r) {
			return validationError(field + " may contain only printable ASCII characters")
		}
	}

	return nil
}

// CreateContextStore creates a context store in a global network.
func (b *InMemoryBackend) CreateContextStore(
	globalNetworkID, description string, tagMap map[string]string,
) (*ContextStore, error) {
	if err := validatePrintableASCII("Description", description); err != nil {
		return nil, err
	}

	b.mu.Lock("CreateContextStore")
	defer b.mu.Unlock()

	if _, ok := b.globalNetworks.Get(globalNetworkID); !ok {
		return nil, notFoundError(resourceGlobalNetwork, globalNetworkID)
	}

	id := awsid.New("context-store-")
	c := &ContextStore{
		ContextStoreID:  id,
		ContextStoreArn: b.contextStoreARN(id),
		GlobalNetworkID: globalNetworkID,
		Description:     description,
		State:           contextStorePending,
		CreatedAt:       nowUTC(),
		Tags:            tags.FromMap("networkmanager.contextstore."+id+".tags", tagMap),
	}
	b.contextStores.Put(c)

	scheduleAdvance(b, "ContextStoreAvailable", b.contextStores, id,
		func(v *ContextStore) *string { return &v.State }, contextStorePending, contextStoreAvailable)

	return c.clone(), nil
}

// GetContextStore returns one context store.
func (b *InMemoryBackend) GetContextStore(id string) (*ContextStore, error) {
	b.mu.RLock("GetContextStore")
	defer b.mu.RUnlock()

	c, ok := b.contextStores.Get(id)
	if !ok {
		return nil, notFoundError(resourceContextStore, id)
	}

	return c.clone(), nil
}

// ListContextStores lists context stores, optionally within one global network.
func (b *InMemoryBackend) ListContextStores(globalNetworkID, token string, limit int) page.Page[*ContextStore] {
	b.mu.RLock("ListContextStores")
	defer b.mu.RUnlock()

	all := filterOptional(
		b.contextStores.Snapshot(),
		globalNetworkID,
		func(c *ContextStore) string { return c.GlobalNetworkID },
	)

	return sortAndPage(
		all,
		func(c *ContextStore) string { return c.ContextStoreID },
		(*ContextStore).clone,
		token,
		limit,
	)
}

// UpdateContextStore changes the description of a context store.
func (b *InMemoryBackend) UpdateContextStore(id string, description *string) (*ContextStore, error) {
	if description != nil {
		if err := validatePrintableASCII("Description", *description); err != nil {
			return nil, err
		}
	}

	b.mu.Lock("UpdateContextStore")
	defer b.mu.Unlock()

	c, ok := b.contextStores.Get(id)
	if !ok {
		return nil, notFoundError(resourceContextStore, id)
	}

	if c.State != contextStoreAvailable {
		return nil, conflictError(resourceContextStore, id, "context store must be AVAILABLE (state="+c.State+")")
	}

	if description != nil {
		c.Description = *description
	}

	c.State = contextStoreUpdating

	scheduleAdvance(b, "ContextStoreUpdated", b.contextStores, id,
		func(v *ContextStore) *string { return &v.State }, contextStoreUpdating, contextStoreAvailable)

	return c.clone(), nil
}

// DeleteContextStore deletes a context store with no associations.
func (b *InMemoryBackend) DeleteContextStore(id string) (*ContextStore, error) {
	b.mu.Lock("DeleteContextStore")
	defer b.mu.Unlock()

	c, ok := b.contextStores.Get(id)
	if !ok {
		return nil, notFoundError(resourceContextStore, id)
	}

	if c.State == contextStoreDeleting {
		return c.clone(), nil
	}

	if c.State != contextStoreAvailable {
		return nil, conflictError(resourceContextStore, id, "context store must be AVAILABLE (state="+c.State+")")
	}

	if tableHasMatch(
		b.contextStoreAssociations,
		func(a *ContextStoreAssociation) bool { return a.ContextStoreID == id },
	) {
		return nil, conflictError(resourceContextStore, id, "disassociate all transit gateways first")
	}

	c.State = contextStoreDeleting
	b.deleteContextVersionsLocked(id)
	scheduleRemoval(b, "ContextStoreDeleted", b.contextStores, id)

	return c.clone(), nil
}

// AssociateContextStore associates a registered transit gateway with a context store.
func (b *InMemoryBackend) AssociateContextStore(storeID, transitGatewayArn string) (*ContextStoreAssociation, error) {
	if transitGatewayArn == "" {
		return nil, validationError("TransitGatewayArn is required")
	}

	b.mu.Lock("AssociateContextStore")
	defer b.mu.Unlock()

	c, ok := b.contextStores.Get(storeID)
	if !ok {
		return nil, notFoundError(resourceContextStore, storeID)
	}

	if c.State != contextStoreAvailable {
		return nil, conflictError(resourceContextStore, storeID, "context store must be AVAILABLE (state="+c.State+")")
	}

	if _, registered := b.transitGatewayRegistrations.Get(
		transitGatewayRegistrationKey(c.GlobalNetworkID, transitGatewayArn)); !registered {
		return nil, notFoundError(resourceTgwReg, transitGatewayArn)
	}

	for _, a := range b.contextStoreAssociations.Snapshot() {
		if a.TransitGatewayArn == transitGatewayArn {
			return nil, conflictError(resourceContextStoreAssoc, transitGatewayArn,
				"the transit gateway is already associated with context store "+a.ContextStoreID)
		}
	}

	a := &ContextStoreAssociation{
		ContextStoreID:    storeID,
		TransitGatewayArn: transitGatewayArn,
		State:             contextAssocAssociating,
		CreatedAt:         nowUTC(),
	}
	b.contextStoreAssociations.Put(a)

	scheduleAdvance(b, "ContextStoreAssociated", b.contextStoreAssociations, contextAssocKeyFn(a),
		func(v *ContextStoreAssociation) *string { return &v.State }, contextAssocAssociating, contextAssocAssociated)

	return a.clone(), nil
}

// DisassociateContextStore removes a transit gateway association from a context store.
func (b *InMemoryBackend) DisassociateContextStore(
	storeID, transitGatewayArn string,
) (*ContextStoreAssociation, error) {
	b.mu.Lock("DisassociateContextStore")
	defer b.mu.Unlock()

	if _, ok := b.contextStores.Get(storeID); !ok {
		return nil, notFoundError(resourceContextStore, storeID)
	}

	key := contextAssocKey(storeID, transitGatewayArn)

	a, ok := b.contextStoreAssociations.Get(key)
	if !ok {
		return nil, notFoundError(resourceContextStoreAssoc, transitGatewayArn)
	}

	if a.State != contextAssocAssociated && a.State != contextAssocFailed {
		return nil, conflictError(resourceContextStoreAssoc, transitGatewayArn,
			"association must be ASSOCIATED or FAILED (state="+a.State+")")
	}

	a.State = contextAssocDisassociating
	scheduleRemoval(b, "ContextStoreDisassociated", b.contextStoreAssociations, key)

	return a.clone(), nil
}

// GetContextStoreAssociation returns one context store association.
func (b *InMemoryBackend) GetContextStoreAssociation(
	storeID, transitGatewayArn string,
) (*ContextStoreAssociation, error) {
	b.mu.RLock("GetContextStoreAssociation")
	defer b.mu.RUnlock()

	if _, ok := b.contextStores.Get(storeID); !ok {
		return nil, notFoundError(resourceContextStore, storeID)
	}

	a, ok := b.contextStoreAssociations.Get(contextAssocKey(storeID, transitGatewayArn))
	if !ok {
		return nil, notFoundError(resourceContextStoreAssoc, transitGatewayArn)
	}

	return a.clone(), nil
}

// ListContextStoreAssociations lists the associations of a context store.
func (b *InMemoryBackend) ListContextStoreAssociations(
	storeID, token string, limit int,
) (page.Page[*ContextStoreAssociation], error) {
	b.mu.RLock("ListContextStoreAssociations")
	defer b.mu.RUnlock()

	if _, ok := b.contextStores.Get(storeID); !ok {
		return page.Page[*ContextStoreAssociation]{}, notFoundError(resourceContextStore, storeID)
	}

	all := b.contextStoreAssociations.Snapshot()
	all = slices.DeleteFunc(all, func(a *ContextStoreAssociation) bool { return a.ContextStoreID != storeID })
	sort.Slice(all, func(i, j int) bool { return all[i].TransitGatewayArn < all[j].TransitGatewayArn })

	return page.New(cloneAll(all, (*ContextStoreAssociation).clone), token, limit, defaultPageLimit), nil
}
