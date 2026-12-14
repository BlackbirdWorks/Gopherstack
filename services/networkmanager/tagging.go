package networkmanager

import (
	"sort"
	"strings"

	"github.com/blackbirdworks/gopherstack/pkgs/store"
	"github.com/blackbirdworks/gopherstack/pkgs/tags"
)

// This file implements PARITY.md family X (the tagging trio, 3 ops) plus
// TaggedResources/TagResource/UntagResource, the cross-service entry points
// cli.go's wireTaggingNetworkManager (Resource Groups Tagging API) calls
// into -- following services/mgn/directconnect's identical
// wireTaggingCtxARNResources pattern for a multi-kind ARN dispatch.
//
// All 9 taggable NetworkManager resource kinds (GlobalNetwork/Site/Device/
// Link/Connection/ConnectPeer/CoreNetwork/Peering/Attachment) share the one
// generic /tags/{ResourceArn} path and are dispatched here by the
// resource-kind segment of the ARN (arn:{partition}:networkmanager::
// {account}:{kind}/{...} -- confirmed global, no region segment, PARITY.md).

// resourceKindFromARN extracts the resource-kind segment (e.g. "site",
// "device") from a NetworkManager ARN's resource part.
func resourceKindFromARN(resourceArn string) string {
	_, after, ok := strings.CutLast(resourceArn, ":")
	if !ok {
		return ""
	}

	resourcePart := after

	kind, _, _ := strings.Cut(resourcePart, "/")

	return kind
}

// lastARNSegment returns the final "/"-separated segment of resourceArn --
// the resource's own ID, regardless of whether the kind nests under a
// GlobalNetworkId (site/device/link/connection) or not.
func lastARNSegment(resourceArn string) string {
	_, after, ok := strings.CutLast(resourceArn, "/")
	if !ok {
		return resourceArn
	}

	return after
}

// tagResolver looks up one taggable resource kind's *tags.Tags by ID.
type tagResolver func(b *InMemoryBackend, id string) *tags.Tags

// tagResolvers maps each of the 9 taggable ARN resource-kind segments to the
// resolver that reaches its table -- a lookup table rather than a long
// switch, so tagsFor stays a flat dispatch instead of a high-complexity
// branch chain. A function (not a package-level var) so no caller can
// accidentally mutate shared state (gochecknoglobals) -- matches
// services/mgn's identical dataReplicationInitiationStepNames() idiom.
func tagResolvers() map[string]tagResolver {
	return map[string]tagResolver{
		"global-network": resolveTags(
			func(b *InMemoryBackend) *store.Table[GlobalNetwork] { return b.globalNetworks },
			tagsOf[GlobalNetwork],
		),
		"site": resolveTags(
			func(b *InMemoryBackend) *store.Table[Site] { return b.sites },
			tagsOf[Site],
		),
		"device": resolveTags(
			func(b *InMemoryBackend) *store.Table[Device] { return b.devices },
			tagsOf[Device],
		),
		"link": resolveTags(
			func(b *InMemoryBackend) *store.Table[Link] { return b.links },
			tagsOf[Link],
		),
		resourceTypeConnection: resolveTags(
			func(b *InMemoryBackend) *store.Table[Connection] { return b.connections },
			tagsOf[Connection],
		),
		resourceTypeConnectPeer: resolveTags(
			func(b *InMemoryBackend) *store.Table[ConnectPeer] { return b.connectPeers },
			tagsOf[ConnectPeer],
		),
		resourceTypeCoreNetwork: resolveTags(
			func(b *InMemoryBackend) *store.Table[CoreNetwork] { return b.coreNetworks },
			tagsOf[CoreNetwork],
		),
		"peering": resolveTags(
			func(b *InMemoryBackend) *store.Table[Peering] { return b.peerings },
			tagsOf[Peering],
		),
		resourceTypeSse: resolveTags(
			func(b *InMemoryBackend) *store.Table[SseConnect] { return b.sseConnects },
			tagsOf[SseConnect],
		),
		resourceTypeSseTgw: resolveTags(
			func(b *InMemoryBackend) *store.Table[SseConnectTransitGatewayAttachment] { return b.sseTgwAttachments },
			tagsOf[SseConnectTransitGatewayAttachment],
		),
		resourceTypeScope: resolveTags(
			func(b *InMemoryBackend) *store.Table[NetworkScope] { return b.networkScopes },
			tagsOf[NetworkScope],
		),
		resourceTypeContextStore: resolveTags(
			func(b *InMemoryBackend) *store.Table[ContextStore] { return b.contextStores },
			tagsOf[ContextStore],
		),
		resourceTypeAttachment: resolveTags(
			func(b *InMemoryBackend) *store.Table[Attachment] { return b.attachments },
			tagsOf[Attachment],
		),
	}
}

// taggedResource is any stored resource carrying a *tags.Tags field.
type taggedResource interface {
	GlobalNetwork | Site | Device | Link | Connection | ConnectPeer | CoreNetwork | Peering | Attachment |
		SseConnect | SseConnectTransitGatewayAttachment | NetworkScope | ContextStore
}

func tagsOf[V taggedResource](v *V) *tags.Tags {
	switch r := any(v).(type) {
	case *GlobalNetwork:
		return r.Tags
	case *Site:
		return r.Tags
	case *Device:
		return r.Tags
	case *Link:
		return r.Tags
	case *Connection:
		return r.Tags
	case *ConnectPeer:
		return r.Tags
	case *CoreNetwork:
		return r.Tags
	case *Peering:
		return r.Tags
	case *Attachment:
		return r.Tags
	case *SseConnect:
		return r.Tags
	case *SseConnectTransitGatewayAttachment:
		return r.Tags
	case *NetworkScope:
		return r.Tags
	case *ContextStore:
		return r.Tags
	}

	return nil
}

func resolveTags[V taggedResource](table func(*InMemoryBackend) *store.Table[V], pick func(*V) *tags.Tags) tagResolver {
	return func(b *InMemoryBackend, id string) *tags.Tags {
		v, ok := table(b).Get(id)
		if !ok {
			return nil
		}

		return pick(v)
	}
}

// tagsFor resolves resourceArn to its owning resource's *tags.Tags, or nil
// if the ARN does not name a known, currently-existing resource of one of
// the 9 taggable kinds.
func (b *InMemoryBackend) tagsFor(resourceArn string) *tags.Tags {
	resolver, ok := tagResolvers()[resourceKindFromARN(resourceArn)]
	if !ok {
		return nil
	}

	return resolver(b, lastARNSegment(resourceArn))
}

// TagResource adds/updates tags on resourceArn.
func (b *InMemoryBackend) TagResource(resourceArn string, tagMap map[string]string) error {
	b.mu.Lock("TagResource")
	defer b.mu.Unlock()

	t := b.tagsFor(resourceArn)
	if t == nil {
		return notFoundError(resourceTaggable, resourceArn)
	}

	t.Merge(tagMap)

	return nil
}

// UntagResource removes the given tag keys from resourceArn.
func (b *InMemoryBackend) UntagResource(resourceArn string, tagKeys []string) error {
	b.mu.Lock("UntagResource")
	defer b.mu.Unlock()

	t := b.tagsFor(resourceArn)
	if t == nil {
		return notFoundError(resourceTaggable, resourceArn)
	}

	t.DeleteKeys(tagKeys)

	return nil
}

// ListTagsForResource returns the tags currently on resourceArn.
func (b *InMemoryBackend) ListTagsForResource(resourceArn string) (map[string]string, error) {
	b.mu.RLock("ListTagsForResource")
	defer b.mu.RUnlock()

	t := b.tagsFor(resourceArn)
	if t == nil {
		return nil, notFoundError(resourceTaggable, resourceArn)
	}

	return t.Clone(), nil
}

// TaggedResource is one entry in TaggedResources' cross-service tagging
// rollup.
type TaggedResource struct {
	Tags map[string]string
	ARN  string
}

// TaggedResources lists every resource of the 9 taggable kinds that carries at least one tag.
func (b *InMemoryBackend) TaggedResources() []TaggedResource {
	return b.entries(true)
}

// InventoryResources lists every resource of the 9 taggable kinds, tagged or not.
func (b *InMemoryBackend) InventoryResources() []TaggedResource {
	return b.entries(false)
}

func (b *InMemoryBackend) entries(taggedOnly bool) []TaggedResource {
	b.mu.RLock("TaggedResources")
	defer b.mu.RUnlock()

	var out []TaggedResource

	add := func(arn string, t *tags.Tags) {
		empty := t == nil || t.Len() == 0
		if taggedOnly && empty {
			return
		}

		entry := TaggedResource{ARN: arn}
		if !empty {
			entry.Tags = t.Clone()
		}

		out = append(out, entry)
	}

	arnOf := []func(add func(string, *tags.Tags)){
		func(add func(string, *tags.Tags)) {
			addTagged(b.globalNetworks, func(v *GlobalNetwork) string { return v.GlobalNetworkArn }, add)
		},
		func(add func(string, *tags.Tags)) { addTagged(b.sites, func(v *Site) string { return v.SiteArn }, add) },
		func(add func(string, *tags.Tags)) {
			addTagged(b.devices, func(v *Device) string { return v.DeviceArn }, add)
		},
		func(add func(string, *tags.Tags)) { addTagged(b.links, func(v *Link) string { return v.LinkArn }, add) },
		func(add func(string, *tags.Tags)) {
			addTagged(b.connections, func(v *Connection) string { return v.ConnectionArn }, add)
		},
		func(add func(string, *tags.Tags)) {
			addTagged(b.connectPeers, func(v *ConnectPeer) string { return b.connectPeerARN(v.ConnectPeerID) }, add)
		},
		func(add func(string, *tags.Tags)) {
			addTagged(b.coreNetworks, func(v *CoreNetwork) string { return v.CoreNetworkArn }, add)
		},
		func(add func(string, *tags.Tags)) {
			addTagged(b.peerings, func(v *Peering) string { return b.peeringARN(v.PeeringID) }, add)
		},
		func(add func(string, *tags.Tags)) {
			addTagged(b.attachments, func(v *Attachment) string { return b.attachmentARN(v.AttachmentID) }, add)
		},
		func(add func(string, *tags.Tags)) {
			addTagged(b.sseConnects, func(v *SseConnect) string { return v.SseConnectArn }, add)
		},
		func(add func(string, *tags.Tags)) {
			addTagged(
				b.sseTgwAttachments,
				func(v *SseConnectTransitGatewayAttachment) string { return v.AttachmentArn },
				add,
			)
		},
		func(add func(string, *tags.Tags)) {
			addTagged(b.networkScopes, func(v *NetworkScope) string { return v.ScopeArn }, add)
		},
		func(add func(string, *tags.Tags)) {
			addTagged(b.contextStores, func(v *ContextStore) string { return v.ContextStoreArn }, add)
		},
	}

	for _, collect := range arnOf {
		collect(add)
	}

	sort.Slice(out, func(i, j int) bool { return out[i].ARN < out[j].ARN })

	return out
}

func addTagged[V taggedResource](table *store.Table[V], arn func(*V) string, add func(string, *tags.Tags)) {
	for _, v := range table.Snapshot() {
		add(arn(v), tagsOf(v))
	}
}
