package networkmanager

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strconv"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/page"
)

const (
	contextChangeAdded   = "ADDED"
	contextChangeRemoved = "REMOVED"
	maxContextVersions   = 50
	contextIDHexLen      = 17
)

// ContextEntry is one resource in a context store, derived from the EC2 inventory behind an associated transit gateway.
type ContextEntry struct {
	ContextID        string `json:"ContextId"`
	ContextType      string `json:"ContextType"`
	PublicID         string `json:"PublicId"`
	Region           string `json:"Region"`
	AvailabilityZone string `json:"AvailabilityZone,omitempty"`
	AttachmentType   string `json:"AttachmentType,omitempty"`
	SegmentType      string `json:"SegmentType,omitempty"`
}

// ContextChange is a context entry added to or removed from a store between two versions.
type ContextChange struct {
	ChangeType string
	Context    ContextEntry
}

// ContextVersion is a recorded set of context entries of a store; Seq orders the versions.
type ContextVersion struct {
	CreatedAt time.Time      `json:"CreatedAt"`
	StoreID   string         `json:"StoreId"`
	VersionID string         `json:"VersionId"`
	Entries   []ContextEntry `json:"Entries"`
	Seq       int            `json:"Seq"`
}

func contextVersionKey(storeID, versionID string) string { return storeID + "#" + versionID }

func contextVersionKeyFn(v *ContextVersion) string { return contextVersionKey(v.StoreID, v.VersionID) }

func newContextID(e *ContextEntry) string {
	sum := sha256.Sum256([]byte(e.ContextType + "|" + e.PublicID + "|" + e.Region))

	return "ctx-" + hex.EncodeToString(sum[:])[:contextIDHexLen]
}

// contextEntriesLocked recomputes a store's entries from the EC2 inventory behind its ASSOCIATED transit gateways.
func (b *InMemoryBackend) contextEntriesLocked(storeID string) []ContextEntry {
	resolver, ok := b.ec2Resolver.(EC2ContextResolver)
	if !ok {
		return nil
	}

	seen := map[string]bool{}

	var out []ContextEntry

	for _, a := range b.contextStoreAssociations.All() {
		if a.ContextStoreID != storeID || a.State != contextAssocAssociated {
			continue
		}

		for _, src := range resolver.TransitGatewayContexts(a.TransitGatewayArn) {
			e := ContextEntry{
				ContextType: src.ContextType, PublicID: src.PublicID, Region: src.Region,
				AvailabilityZone: src.AvailabilityZone, AttachmentType: src.AttachmentType,
				SegmentType: src.SegmentType,
			}
			e.ContextID = newContextID(&e)

			if !seen[e.ContextID] {
				seen[e.ContextID] = true

				out = append(out, e)
			}
		}
	}

	slices.SortFunc(out, func(x, y ContextEntry) int { return cmp.Compare(x.ContextID, y.ContextID) })

	return out
}

func sameContextEntries(a, b []ContextEntry) bool {
	return slices.EqualFunc(a, b, func(x, y ContextEntry) bool { return x == y })
}

func (b *InMemoryBackend) latestContextVersionLocked(storeID string) *ContextVersion {
	var latest *ContextVersion

	for _, v := range b.contextVersions.All() {
		if v.StoreID == storeID && (latest == nil || v.Seq > latest.Seq) {
			latest = v
		}
	}

	return latest
}

// currentContextVersionLocked records a new version when the entries differ from the latest, and returns the
// current one. The store must be AVAILABLE.
func (b *InMemoryBackend) currentContextVersionLocked(storeID string) (*ContextVersion, error) {
	c, ok := b.contextStores.Get(storeID)
	if !ok {
		return nil, notFoundError(resourceContextStore, storeID)
	}

	if c.State != contextStoreAvailable {
		return nil, conflictError(resourceContextStore, storeID, "context store must be AVAILABLE (state="+c.State+")")
	}

	entries := b.contextEntriesLocked(storeID)
	latest := b.latestContextVersionLocked(storeID)

	if latest != nil && sameContextEntries(latest.Entries, entries) {
		return latest, nil
	}

	seq := 1
	if latest != nil {
		seq = latest.Seq + 1
	}

	v := &ContextVersion{
		StoreID: storeID, VersionID: strconv.Itoa(seq), Seq: seq, Entries: entries, CreatedAt: nowUTC(),
	}
	b.contextVersions.Put(v)

	if seq > maxContextVersions {
		for _, old := range b.contextVersions.All() {
			if old.StoreID == storeID && old.Seq <= seq-maxContextVersions {
				b.contextVersions.Delete(contextVersionKeyFn(old))
			}
		}
	}

	return v, nil
}

// GetContextVersion returns the current version ID of a context store's entries.
func (b *InMemoryBackend) GetContextVersion(storeID string) (string, error) {
	b.mu.Lock("GetContextVersion")
	defer b.mu.Unlock()

	v, err := b.currentContextVersionLocked(storeID)
	if err != nil {
		return "", err
	}

	return v.VersionID, nil
}

// ListContexts returns the current entries of a context store and their version ID.
func (b *InMemoryBackend) ListContexts(
	storeID, token string, limit int,
) (page.Page[ContextEntry], string, error) {
	b.mu.Lock("ListContexts")
	defer b.mu.Unlock()

	v, err := b.currentContextVersionLocked(storeID)
	if err != nil {
		return page.Page[ContextEntry]{}, "", err
	}

	return page.New(slices.Clone(v.Entries), token, limit, defaultPageLimit), v.VersionID, nil
}

// ListContextChanges returns the entries added or removed between fromVersionID and the current version.
func (b *InMemoryBackend) ListContextChanges(
	storeID, fromVersionID, token string, limit int,
) (page.Page[ContextChange], string, string, error) {
	if fromVersionID == "" {
		return page.Page[ContextChange]{}, "", "", validationError("FromVersionId is required")
	}

	b.mu.Lock("ListContextChanges")
	defer b.mu.Unlock()

	cur, err := b.currentContextVersionLocked(storeID)
	if err != nil {
		return page.Page[ContextChange]{}, "", "", err
	}

	from, ok := b.contextVersions.Get(contextVersionKey(storeID, fromVersionID))
	if !ok {
		return page.Page[ContextChange]{}, "", "", notFoundError("CONTEXT_VERSION", fromVersionID)
	}

	var changes []ContextChange

	for _, e := range cur.Entries {
		if !slices.ContainsFunc(from.Entries, func(o ContextEntry) bool { return o.ContextID == e.ContextID }) {
			changes = append(changes, ContextChange{ChangeType: contextChangeAdded, Context: e})
		}
	}

	for _, e := range from.Entries {
		if !slices.ContainsFunc(cur.Entries, func(o ContextEntry) bool { return o.ContextID == e.ContextID }) {
			changes = append(changes, ContextChange{ChangeType: contextChangeRemoved, Context: e})
		}
	}

	return page.New(changes, token, limit, defaultPageLimit), from.VersionID, cur.VersionID, nil
}

func (b *InMemoryBackend) deleteContextVersionsLocked(storeID string) {
	for _, v := range b.contextVersions.All() {
		if v.StoreID == storeID {
			b.contextVersions.Delete(contextVersionKeyFn(v))
		}
	}
}

// ContextStoreIDsForTransitGateway returns the stores a transit gateway is ASSOCIATED with, by transit gateway ID.
func (b *InMemoryBackend) ContextStoreIDsForTransitGateway(transitGatewayID string) []string {
	b.mu.RLock("ContextStoreIDsForTransitGateway")
	defer b.mu.RUnlock()

	var out []string

	for _, a := range b.contextStoreAssociations.All() {
		if a.State == contextAssocAssociated && resourceIDOf(a.TransitGatewayArn) == transitGatewayID {
			out = append(out, a.ContextStoreID)
		}
	}

	slices.Sort(out)

	return slices.Compact(out)
}

// ContextStoreEntries returns the current entries of an AVAILABLE context store.
func (b *InMemoryBackend) ContextStoreEntries(storeID string) []ContextEntry {
	b.mu.Lock("ContextStoreEntries")
	defer b.mu.Unlock()

	v, err := b.currentContextVersionLocked(storeID)
	if err != nil {
		return nil
	}

	return slices.Clone(v.Entries)
}
