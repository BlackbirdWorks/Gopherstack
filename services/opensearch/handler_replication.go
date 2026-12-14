package opensearch

import (
	"errors"
	"net/http"
	"slices"
	"strings"
)

const replicationDryRunKey = "DryRun"

func (h *Handler) rootHandler() *Handler {
	if h.home != nil {
		return h.home
	}

	return h
}

func (h *Handler) memBackend() (*InMemoryBackend, error) {
	mb, ok := h.Backend.(*InMemoryBackend)
	if !ok {
		return nil, opValidation("this operation needs the in-memory OpenSearch backend")
	}

	return mb, nil
}

type domainRef struct {
	b    *InMemoryBackend
	name string
	arn  string
}

// resolveDomainARN finds the backend serving the domain an ARN names and checks the domain exists.
func (h *Handler) resolveDomainARN(self *InMemoryBackend, domainARN string) (domainRef, error) {
	p, ok := ParseDomainARN(domainARN)
	if !ok {
		return domainRef{}, opValidation("%q is not a valid OpenSearch domain ARN", domainARN)
	}

	region, name := p.Region, p.Name

	if p.Account != self.accountID {
		return domainRef{}, opValidation("Domain %s belongs to a different account.", domainARN)
	}

	rh := h.rootHandler().RegionHandler(region)

	mb, isMem := rh.Backend.(*InMemoryBackend)
	if !isMem || mb.region != region {
		return domainRef{}, opNotFound("Domain not found: %s", domainARN)
	}

	arnStr, err := mb.DomainARNOf(name)
	if err != nil {
		return domainRef{}, err
	}

	return domainRef{b: mb, name: name, arn: arnStr}, nil
}

func replicationPeerWire(p ReplicationPeerView) map[string]any {
	out := map[string]any{"PeerDomainArn": p.PeerDomainARN, "PeerRole": p.PeerRole, jsonKeyStatus: p.Status}
	if p.StatusMessage != "" {
		out["StatusMessage"] = p.StatusMessage
	}

	return out
}

func (h *Handler) dispatchReplicationRoute(w http.ResponseWriter, r *http.Request, domain string, tail []string) bool {
	var (
		out map[string]any
		err error
	)

	switch {
	case len(tail) == 0 && r.Method == http.MethodGet:
		out, err = h.describeReplication(domain)
	case len(tail) == 1 && r.Method == http.MethodPost:
		var in map[string]any

		if in, err = readJSONMap(r); err == nil {
			out, err = h.replicationAction(tail[0], domain, in)
		}

		if errors.Is(err, errUnknownReplicationAction) {
			return false
		}
	default:
		return false
	}

	if err != nil {
		h.writeOpError(r, w, err)

		return true
	}

	h.writeJSON(r, w, out)

	return true
}

var errUnknownReplicationAction = errors.New("unknown replication action")

func (h *Handler) replicationAction(action, domain string, in map[string]any) (map[string]any, error) {
	self, err := h.memBackend()
	if err != nil {
		return nil, err
	}

	peerARN, _ := in["PeerDomainArn"].(string)

	switch action {
	case "addPeer":
		dry, _ := in[replicationDryRunKey].(bool)

		return h.addReplicationPeer(self, domain, peerARN, dry)
	case "switchover":
		return h.promoteReplica(self, domain, peerARN, false, false)
	case "failover":
		allow, _ := in["AllowDataLoss"].(bool)

		return h.promoteReplica(self, domain, peerARN, true, allow)
	case "removePeer":
		return h.removeReplicationPeer(self, domain, peerARN)
	}

	return nil, errUnknownReplicationAction
}

func (h *Handler) describeReplication(domain string) (map[string]any, error) {
	mb, err := h.memBackend()
	if err != nil {
		return nil, err
	}

	v, err := mb.DescribeDomainReplication(domain)
	if err != nil {
		return nil, err
	}

	peers := make([]map[string]any, 0, len(v.Peers))
	for _, p := range v.Peers {
		peers = append(peers, replicationPeerWire(p))
	}

	out := map[string]any{wireDomainArn: v.DomainARN, "Peers": peers}
	if v.Role != "" {
		out["Role"] = v.Role
	}

	return out, nil
}

func (h *Handler) addReplicationPeer(
	self *InMemoryBackend,
	domain, peerARN string,
	dryRun bool,
) (map[string]any, error) {
	if peerARN == "" {
		return nil, opValidation("PeerDomainArn is required")
	}

	selfARN, err := self.DomainARNOf(domain)
	if err != nil {
		return nil, err
	}

	peer, err := h.resolveDomainARN(self, peerARN)
	if err != nil {
		return nil, err
	}

	if peer.b.region == self.region {
		return nil, opValidation("The peer domain must be in a different Region than %s.", domain)
	}

	for _, d := range []domainRef{{self, domain, selfARN}, peer} {
		if _, paired := d.b.ReplicationPeerOf(d.name); paired {
			return nil, opConflict("Domain %s already has a replication peer.", d.name)
		}
	}

	out := map[string]any{wireDomainArn: selfARN, jsonKeyStatus: replPendingSetup}
	if dryRun {
		return out, nil
	}

	if err = self.ReplicationBegin(domain, ReplicationState{
		Role: replRolePrimary, PeerARN: peer.arn, PeerRole: replRoleSecondary,
		Transitional: replPendingSetup, FinalStatus: replActive,
	}); err != nil {
		return nil, err
	}

	if err = peer.b.ReplicationBegin(peer.name, ReplicationState{
		Role: replRoleSecondary, PeerARN: selfARN, PeerRole: replRolePrimary,
		Transitional: replPendingSetup, FinalStatus: replActive,
	}); err != nil {
		self.ReplicationClear(domain)

		return nil, err
	}

	peer.b.ReplicateIndexesFrom(self, domain, peer.name)

	return out, nil
}

// promoteReplica promotes domain (a secondary) over the primary named by peerARN.
func (h *Handler) promoteReplica(
	self *InMemoryBackend, domain, peerARN string, failover, allowDataLoss bool,
) (map[string]any, error) {
	if peerARN == "" {
		return nil, opValidation("PeerDomainArn is required")
	}

	if failover && !allowDataLoss {
		return nil, opValidation("AllowDataLoss must be true to fail over; writes not yet replicated are lost.")
	}

	selfARN, err := self.DomainARNOf(domain)
	if err != nil {
		return nil, err
	}

	cur, paired := self.ReplicationPeerOf(domain)
	if !paired || cur.PeerARN != peerARN {
		return nil, opValidation("%s is not the peer of domain %s.", peerARN, domain)
	}

	if cur.Role != replRoleSecondary {
		return nil, opConflict("Domain %s is already the primary; call this operation on the secondary.", domain)
	}

	if cur.Status != replActive {
		return nil, opConflict("Replication for domain %s is %s, not ACTIVE.", domain, cur.Status)
	}

	old, err := h.resolveDomainARN(self, peerARN)
	if err != nil {
		return nil, err
	}

	if failover {
		return h.applyFailover(self, domain, selfARN, old)
	}

	self.ReplicateIndexesFrom(old.b, old.name, domain)

	err = self.ReplicationUpdate(domain, ReplicationState{
		Role: replRolePrimary, PeerARN: old.arn, PeerRole: replRoleSecondary,
		Transitional: replSwitchingOver, FinalStatus: replActive,
	})
	if err != nil {
		return nil, err
	}

	err = old.b.ReplicationUpdate(old.name, ReplicationState{
		Role: replRoleSecondary, PeerARN: selfARN, PeerRole: replRolePrimary,
		Transitional: replSwitchingOver, FinalStatus: replActive,
	})
	if err != nil {
		return nil, err
	}

	return map[string]any{wireDomainArn: selfARN, jsonKeyStatus: replSwitchingOver}, nil
}

func (h *Handler) applyFailover(self *InMemoryBackend, domain, selfARN string, old domainRef) (map[string]any, error) {
	err := self.ReplicationUpdate(domain, ReplicationState{
		Role: replRolePrimary, PeerARN: old.arn, PeerRole: replRolePrimary,
		Transitional: replFailingOver, FinalStatus: replDetached,
	})
	if err != nil {
		return nil, err
	}

	err = old.b.ReplicationUpdate(old.name, ReplicationState{
		Role: replRolePrimary, PeerARN: selfARN, PeerRole: replRolePrimary, FinalStatus: replEjected,
		Message: "The peer was promoted by a failover; this domain is read-only until the peer is removed.",
	})
	if err != nil {
		return nil, err
	}

	return map[string]any{wireDomainArn: selfARN, jsonKeyStatus: replFailingOver}, nil
}

func (h *Handler) removeReplicationPeer(self *InMemoryBackend, domain, peerARN string) (map[string]any, error) {
	if peerARN == "" {
		return nil, opValidation("PeerDomainArn is required")
	}

	selfARN, err := self.DomainARNOf(domain)
	if err != nil {
		return nil, err
	}

	cur, paired := self.ReplicationPeerOf(domain)
	if !paired || cur.PeerARN != peerARN {
		return nil, opNotFound("%s is not a replication peer of domain %s.", peerARN, domain)
	}

	if err = self.ReplicationRemove(domain); err != nil {
		return nil, err
	}

	if peer, resolveErr := h.resolveDomainARN(self, peerARN); resolveErr == nil {
		if back, ok := peer.b.ReplicationPeerOf(peer.name); ok && back.PeerARN == selfARN {
			_ = peer.b.ReplicationRemove(peer.name)
		}
	}

	return map[string]any{wireDomainArn: selfARN, jsonKeyStatus: replPendingRemoval}, nil
}

func (h *Handler) handleCompareDomainConfiguration(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.writeError(r, w, http.StatusNotFound, errResourceNotFound, "route not found")

		return
	}

	in, err := readJSONMap(r)
	if err == nil {
		var out map[string]any

		if out, err = h.compareDomains(in); err == nil {
			h.writeJSON(r, w, out)

			return
		}
	}

	h.writeOpError(r, w, err)
}

func (h *Handler) compareDomains(in map[string]any) (map[string]any, error) {
	self, err := h.memBackend()
	if err != nil {
		return nil, err
	}

	srcARN, tgtARN := strOf(in, "SourceDomainArn"), strOf(in, "TargetDomainArn")
	rawCats, _ := in["Categories"].([]any)

	if srcARN == "" || tgtARN == "" || len(rawCats) == 0 {
		return nil, opValidation("SourceDomainArn, TargetDomainArn and at least one category are required")
	}

	cats := make([]string, 0, len(rawCats))

	for _, c := range rawCats {
		name, _ := c.(string)
		if !isCompareCategory(name) {
			return nil, opValidation("Unsupported category %q. Supported categories: %s",
				name, strings.Join(compareCategoryNames(), ", "))
		}

		cats = append(cats, name)
	}

	src, err := h.resolveDomainARN(self, srcARN)
	if err != nil {
		return nil, err
	}

	tgt, err := h.resolveDomainARN(self, tgtARN)
	if err != nil {
		return nil, err
	}

	results := make(map[string]any, len(cats))
	for _, c := range cats {
		results[c] = compareCategoryWire(src, tgt, c)
	}

	return map[string]any{"SourceDomainArn": srcARN, "TargetDomainArn": tgtARN, "Categories": results}, nil
}

func isCompareCategory(name string) bool {
	return slices.Contains(compareCategoryNames(), name)
}

func compareCategoryWire(src, tgt domainRef, category string) map[string]any {
	sItems, sErr := src.b.CategoryItems(src.name, category)
	tItems, tErr := tgt.b.CategoryItems(tgt.name, category)

	if sErr != nil || tErr != nil {
		return map[string]any{
			jsonKeyStatus: "error", "InSync": 0, wireDiverged: 0, wireSourceOnly: 0, wireTargetOnly: 0,
		}
	}

	d := DiffItems(sItems, tItems)
	diverged := make([]map[string]any, 0, len(d.Diverged))

	for _, it := range d.Diverged {
		fields := make([]map[string]any, 0, len(it.Fields))
		for _, f := range it.Fields {
			fields = append(fields, map[string]any{
				"Path": f.Path, "SourceValue": f.SourceValue, "TargetValue": f.TargetValue,
			})
		}

		diverged = append(diverged, map[string]any{"Name": it.Name, "Fields": fields})
	}

	return map[string]any{
		jsonKeyStatus: "compared", "InSync": d.InSync, wireDiverged: d.DivergedN,
		wireSourceOnly: d.SourceOnlyN, wireTargetOnly: d.TargetOnlyN, "Truncated": d.Truncated,
		"Items": map[string]any{
			wireSourceOnly: nonNilStrings(
				d.SourceOnly,
			), wireTargetOnly: nonNilStrings(d.TargetOnly), wireDiverged: diverged,
		},
	}
}
