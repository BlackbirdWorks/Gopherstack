package identitystore

import (
	"context"
	"slices"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
)

// NetworkConfiguration controls how an identity store can be accessed.
type NetworkConfiguration struct {
	VpceAccessRequired    *bool    `json:"VpceAccessRequired"`
	APIAllowSourceIPs     []string `json:"ApiAllowSourceIps,omitempty"`
	APIRestrictSourceVPCs []string `json:"ApiRestrictSourceVpcs,omitempty"`
	SCIMAllowSourceIPs    []string `json:"ScimAllowSourceIps,omitempty"`
}

// StoreConfig holds mutable settings for one identity store.
type StoreConfig struct {
	NetworkConfiguration *NetworkConfiguration `json:"NetworkConfiguration,omitempty"`
	IdentityStoreID      string                `json:"IdentityStoreId"`
	region               string
}

// StoreInfo is the Describe/List view of an identity store.
type StoreInfo struct {
	NetworkConfiguration *NetworkConfiguration `json:"NetworkConfiguration,omitempty"`
	IdentityStoreArn     string                `json:"IdentityStoreArn"`
	IdentityStoreID      string                `json:"IdentityStoreId"`
}

func storeConfigKeyFn(v *StoreConfig) string {
	return regionKey(v.region, v.IdentityStoreID)
}

func cloneNetworkConfiguration(n *NetworkConfiguration) *NetworkConfiguration {
	if n == nil {
		return nil
	}

	cp := *n
	if n.VpceAccessRequired != nil {
		v := *n.VpceAccessRequired
		cp.VpceAccessRequired = &v
	}

	cp.APIAllowSourceIPs = slices.Clone(n.APIAllowSourceIPs)
	cp.APIRestrictSourceVPCs = slices.Clone(n.APIRestrictSourceVPCs)
	cp.SCIMAllowSourceIPs = slices.Clone(n.SCIMAllowSourceIPs)

	return &cp
}

func (b *InMemoryBackend) identityStoreARN(storeID string) string {
	return arn.Build("identitystore", "", b.accountID, "identitystore/"+storeID)
}

// identityStoreExistsLocked reports whether storeID holds any data or settings
// in region. No SDK operation creates an identity store, so one exists once it
// has a user, group or stored configuration. Callers must hold b.mu.
func (b *InMemoryBackend) identityStoreExistsLocked(region, storeID string) bool {
	key := storeKey(region, storeID)

	return b.identityStores.Has(regionKey(region, storeID)) ||
		len(b.usersByStore.Get(key)) > 0 ||
		len(b.groupsByStore.Get(key)) > 0
}

func (b *InMemoryBackend) identityStoreInfoLocked(region, storeID string) *StoreInfo {
	info := &StoreInfo{
		IdentityStoreArn: b.identityStoreARN(storeID),
		IdentityStoreID:  storeID,
	}

	if cfg, ok := b.identityStores.Get(regionKey(region, storeID)); ok {
		info.NetworkConfiguration = cloneNetworkConfiguration(cfg.NetworkConfiguration)
	}

	return info
}

// DescribeIdentityStore returns the identity store, or ErrIdentityStoreNotFound.
func (b *InMemoryBackend) DescribeIdentityStore(ctx context.Context, storeID string) (*StoreInfo, error) {
	region := getRegion(ctx, b.region)

	b.mu.RLock("DescribeIdentityStore")
	defer b.mu.RUnlock()

	if !b.identityStoreExistsLocked(region, storeID) {
		return nil, ErrIdentityStoreNotFound
	}

	return b.identityStoreInfoLocked(region, storeID), nil
}

// ListIdentityStores returns every identity store in the request region sorted by ID.
func (b *InMemoryBackend) ListIdentityStores(ctx context.Context) []*StoreInfo {
	region := getRegion(ctx, b.region)

	b.mu.RLock("ListIdentityStores")
	defer b.mu.RUnlock()

	ids := map[string]struct{}{}

	for _, u := range b.users.All() {
		if u.region == region {
			ids[u.IdentityStoreID] = struct{}{}
		}
	}

	for _, g := range b.groups.All() {
		if g.region == region {
			ids[g.IdentityStoreID] = struct{}{}
		}
	}

	for _, c := range b.identityStores.All() {
		if c.region == region {
			ids[c.IdentityStoreID] = struct{}{}
		}
	}

	sorted := make([]string, 0, len(ids))
	for id := range ids {
		sorted = append(sorted, id)
	}

	slices.Sort(sorted)

	out := make([]*StoreInfo, 0, len(sorted))
	for _, id := range sorted {
		out = append(out, b.identityStoreInfoLocked(region, id))
	}

	return out
}

// UpdateIdentityStore replaces the store's network configuration when one is supplied.
func (b *InMemoryBackend) UpdateIdentityStore(
	ctx context.Context,
	storeID string,
	network *NetworkConfiguration,
) (*StoreInfo, error) {
	region := getRegion(ctx, b.region)

	b.mu.Lock("UpdateIdentityStore")
	defer b.mu.Unlock()

	if !b.identityStoreExistsLocked(region, storeID) {
		return nil, ErrIdentityStoreNotFound
	}

	if network != nil {
		b.identityStores.Put(&StoreConfig{
			IdentityStoreID:      storeID,
			NetworkConfiguration: cloneNetworkConfiguration(network),
			region:               region,
		})
	}

	return b.identityStoreInfoLocked(region, storeID), nil
}
