package networkfirewall

import (
	"context"
	"slices"
	"strings"
	"time"
)

// ContextStoreResolver reads the context stores that Network Manager associates with transit gateways.
type ContextStoreResolver interface {
	ContextStoresForTransitGateway(transitGatewayID string) []ContextStoreRef
	ContextStoreResources(contextStoreID string) []ContextStoreResource
}

// ContextStoreRef identifies a context store and its owning account.
type ContextStoreRef struct {
	ID           string
	OwnerAccount string
}

// ContextStoreResource is one resource a context store records.
type ContextStoreResource struct {
	ContextType      string
	PublicID         string
	Region           string
	AvailabilityZone string
	AttachmentType   string
}

// ListContextStoresInput is the ListContextStores request.
type ListContextStoresInput struct {
	MaxResults *int32 `json:"MaxResults"`
	NextToken  string `json:"NextToken"`
}

// ContextStore is a ListContextStores entry.
type ContextStore struct {
	ContextStoreID             string `json:"ContextStoreId"`
	ContextStoreOwnerAccountID string `json:"ContextStoreOwnerAccountId"`
}

// ListContextStoresOutput is the ListContextStores response.
type ListContextStoresOutput struct {
	NextToken     string         `json:"NextToken,omitempty"`
	ContextStores []ContextStore `json:"ContextStores"`
}

// ContextFilters filters ListResourcesInContextStore.
type ContextFilters struct {
	Region       string `json:"Region,omitempty"`
	ResourceType string `json:"ResourceType,omitempty"`
}

// ListResourcesInContextStoreInput is the ListResourcesInContextStore request.
type ListResourcesInContextStoreInput struct {
	Filters        *ContextFilters `json:"Filters"`
	MaxResults     *int32          `json:"MaxResults"`
	ContextStoreID string          `json:"ContextStoreId"`
	NextToken      string          `json:"NextToken"`
}

// ResourceContext is a ListResourcesInContextStore entry.
type ResourceContext struct {
	PublicID         string `json:"PublicId"`
	AttachmentType   string `json:"AttachmentType,omitempty"`
	AvailabilityZone string `json:"AvailabilityZone,omitempty"`
	ContextType      string `json:"ContextType,omitempty"`
	Region           string `json:"Region,omitempty"`
}

// ListResourcesInContextStoreOutput is the ListResourcesInContextStore response.
type ListResourcesInContextStoreOutput struct {
	NextToken        string            `json:"NextToken,omitempty"`
	ResourceContexts []ResourceContext `json:"ResourceContexts"`
}

func contextTypeForResource(resourceType string) string {
	switch resourceType {
	case "SecurityGroup":
		return "SegmentId"
	case "VPC":
		return "ResourceId"
	case "Subnet":
		return "Subnet"
	case "TGWAttachment":
		return "Attachment"
	}

	return ""
}

// SetContextStoreResolver wires Network Manager context store lookups.
func (b *InMemoryBackend) SetContextStoreResolver(r ContextStoreResolver) {
	b.mu.Lock("SetContextStoreResolver")
	defer b.mu.Unlock()

	b.contextStores = r
}

// SetContextStoreResolver wires context store lookups into the home backend and every sibling.
func (h *Handler) SetContextStoreResolver(r ContextStoreResolver) {
	h.Backend.SetContextStoreResolver(r)

	for _, p := range h.peers.All() {
		p.Backend.SetContextStoreResolver(r)
	}
}

// attachedContextStoresLocked lists the context stores of every transit gateway a firewall is attached to.
func (b *InMemoryBackend) attachedContextStoresLocked(now time.Time) []ContextStoreRef {
	if b.contextStores == nil {
		return nil
	}

	var out []ContextStoreRef

	seen := map[string]bool{}

	for _, r := range b.firewalls.All() {
		if r.expired(now) || r.TGWID == "" || r.tgwStatusAt(now) != tgwReady {
			continue
		}

		for _, cs := range b.contextStores.ContextStoresForTransitGateway(r.TGWID) {
			if !seen[cs.ID] {
				seen[cs.ID] = true

				out = append(out, cs)
			}
		}
	}

	slices.SortFunc(out, func(a, c ContextStoreRef) int { return strings.Compare(a.ID, c.ID) })

	return out
}

// ListContextStores lists the context stores of the transit gateways the account's firewalls are attached to.
func (b *InMemoryBackend) ListContextStores(
	_ context.Context,
	in *ListContextStoresInput,
) (*ListContextStoresOutput, error) {
	b.mu.RLock("ListContextStores")
	defer b.mu.RUnlock()

	refs := b.attachedContextStoresLocked(time.Now())
	all := make([]ContextStore, len(refs))

	for i, r := range refs {
		all[i] = ContextStore{ContextStoreID: r.ID, ContextStoreOwnerAccountID: r.OwnerAccount}
	}

	pg, err := paginate(all, in.NextToken, in.MaxResults)
	if err != nil {
		return nil, err
	}

	return &ListContextStoresOutput{ContextStores: pg.Data, NextToken: pg.Next}, nil
}

// ListResourcesInContextStore lists what a context store records, filtered by Region and resource type.
func (b *InMemoryBackend) ListResourcesInContextStore(
	_ context.Context, in *ListResourcesInContextStoreInput,
) (*ListResourcesInContextStoreOutput, error) {
	if in.ContextStoreID == "" {
		return nil, invalid("ContextStoreId is required")
	}

	var wantType, wantRegion string

	if in.Filters != nil {
		wantRegion = in.Filters.Region

		if in.Filters.ResourceType != "" {
			if wantType = contextTypeForResource(in.Filters.ResourceType); wantType == "" {
				return nil, invalid("ResourceType %s is not valid", in.Filters.ResourceType)
			}
		}
	}

	b.mu.RLock("ListResourcesInContextStore")
	defer b.mu.RUnlock()

	refs := b.attachedContextStoresLocked(time.Now())
	if !slices.ContainsFunc(refs, func(r ContextStoreRef) bool { return r.ID == in.ContextStoreID }) {
		return nil, notFound("ContextStore", in.ContextStoreID)
	}

	var all []ResourceContext

	for _, r := range b.contextStores.ContextStoreResources(in.ContextStoreID) {
		if (wantType != "" && r.ContextType != wantType) || (wantRegion != "" && r.Region != wantRegion) {
			continue
		}

		all = append(all, ResourceContext{
			PublicID: r.PublicID, AttachmentType: r.AttachmentType, AvailabilityZone: r.AvailabilityZone,
			ContextType: r.ContextType, Region: r.Region,
		})
	}

	pg, err := paginate(all, in.NextToken, in.MaxResults)
	if err != nil {
		return nil, err
	}

	return &ListResourcesInContextStoreOutput{ResourceContexts: pg.Data, NextToken: pg.Next}, nil
}
