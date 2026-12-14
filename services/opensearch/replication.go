package opensearch

import (
	"strings"
	"time"
)

const (
	replRolePrimary   = "PRIMARY"
	replRoleSecondary = "SECONDARY"

	replPendingSetup   = "PENDING_SETUP"
	replActive         = "ACTIVE"
	replSwitchingOver  = "SWITCHING_OVER"
	replFailingOver    = "FAILING_OVER"
	replPendingRemoval = "PENDING_REMOVAL"
	replEjected        = "EJECTED"
	replDetached       = "DETACHED"
	replRemoved        = "REMOVED"
)

// ReplicationState is one domain's side of a cross-region replication relationship.
type ReplicationState struct {
	SettleAt     time.Time `json:"settleAt"`
	DomainName   string    `json:"domainName"`
	Role         string    `json:"role"`
	PeerARN      string    `json:"peerArn"`
	PeerRole     string    `json:"peerRole"`
	Transitional string    `json:"transitional,omitempty"`
	FinalStatus  string    `json:"finalStatus"`
	Message      string    `json:"message,omitempty"`
}

// ReplicationView is the observable replication state of a domain.
type ReplicationView struct {
	DomainARN string
	Role      string
	Peers     []ReplicationPeerView
}

// ReplicationPeerView is one peer relationship.
type ReplicationPeerView struct {
	PeerDomainARN string
	PeerRole      string
	Status        string
	StatusMessage string
}

func replicationKeyFn(v *ReplicationState) string { return v.DomainName }

func replicationStatus(s *ReplicationState, now time.Time) string {
	if s.Transitional != "" && now.Before(s.SettleAt) {
		return s.Transitional
	}

	return s.FinalStatus
}

// replicationLiveLocked returns a domain's live relationship, dropping one whose removal has settled.
func (b *InMemoryBackend) replicationLiveLocked(domain string) (*ReplicationState, bool) {
	s, ok := b.replications.Get(domain)
	if !ok {
		return nil, false
	}

	if s.FinalStatus == replRemoved && !b.clock().Before(s.SettleAt) {
		return nil, false
	}

	return s, true
}

func (b *InMemoryBackend) liveDomainLocked(name string) (*Domain, error) {
	d, ok := b.domains.Get(name)
	if !ok || deleteWindowElapsed(d, b.clock()) {
		return nil, opNotFound("Domain not found: %s", name)
	}

	return d, nil
}

// DomainARNOf returns the ARN of an existing domain.
func (b *InMemoryBackend) DomainARNOf(name string) (string, error) {
	b.mu.RLock("DomainARNOf")
	defer b.mu.RUnlock()

	d, err := b.liveDomainLocked(name)
	if err != nil {
		return "", err
	}

	return d.ARN, nil
}

// DescribeDomainReplication returns a domain's replication role and peers.
func (b *InMemoryBackend) DescribeDomainReplication(name string) (ReplicationView, error) {
	b.mu.RLock("DescribeDomainReplication")
	defer b.mu.RUnlock()

	d, err := b.liveDomainLocked(name)
	if err != nil {
		return ReplicationView{}, err
	}

	v := ReplicationView{DomainARN: d.ARN, Peers: []ReplicationPeerView{}}

	if s, ok := b.replicationLiveLocked(name); ok {
		v.Role = s.Role
		v.Peers = append(v.Peers, ReplicationPeerView{
			PeerDomainARN: s.PeerARN, PeerRole: s.PeerRole,
			Status: replicationStatus(s, b.clock()), StatusMessage: s.Message,
		})
	}

	return v, nil
}

// ReplicationBegin records name's side of a new relationship; the domain must exist and be unpaired.
func (b *InMemoryBackend) ReplicationBegin(name string, st ReplicationState) error {
	b.mu.Lock("ReplicationBegin")
	defer b.mu.Unlock()

	if _, err := b.liveDomainLocked(name); err != nil {
		return err
	}

	if _, ok := b.replicationLiveLocked(name); ok {
		return opConflict("Domain %s already replicates with a peer.", name)
	}

	st.DomainName = name
	st.SettleAt = b.settleDeadline()
	b.replications.Put(&st)

	return nil
}

// ReplicationPeerInfo is a domain's live peer, its own role and the settled status.
type ReplicationPeerInfo struct {
	PeerARN string
	Role    string
	Status  string
}

// ReplicationPeerOf returns name's live relationship, if any.
func (b *InMemoryBackend) ReplicationPeerOf(name string) (ReplicationPeerInfo, bool) {
	b.mu.RLock("ReplicationPeerOf")
	defer b.mu.RUnlock()

	s, live := b.replicationLiveLocked(name)
	if !live {
		return ReplicationPeerInfo{}, false
	}

	return ReplicationPeerInfo{PeerARN: s.PeerARN, Role: s.Role, Status: replicationStatus(s, b.clock())}, true
}

// ReplicationUpdate rewrites name's side of an existing relationship.
func (b *InMemoryBackend) ReplicationUpdate(name string, st ReplicationState) error {
	b.mu.Lock("ReplicationUpdate")
	defer b.mu.Unlock()

	if _, ok := b.replicationLiveLocked(name); !ok {
		return opNotFound("Domain %s has no replication peer.", name)
	}

	st.DomainName = name
	st.SettleAt = b.settleDeadline()
	b.replications.Put(&st)

	return nil
}

// ReplicationClear drops name's side of a relationship at once.
func (b *InMemoryBackend) ReplicationClear(name string) {
	b.mu.Lock("ReplicationClear")
	defer b.mu.Unlock()

	b.replications.Delete(name)
}

// ReplicationRemove marks name's side of the relationship for removal.
func (b *InMemoryBackend) ReplicationRemove(name string) error {
	b.mu.Lock("ReplicationRemove")
	defer b.mu.Unlock()

	s, ok := b.replicationLiveLocked(name)
	if !ok {
		return opNotFound("Domain %s has no replication peer.", name)
	}

	cp := *s
	cp.Transitional, cp.FinalStatus = replPendingRemoval, replRemoved
	cp.SettleAt = b.settleDeadline()
	b.replications.Put(&cp)

	return nil
}

// ReplicateIndexesFrom copies every index (with documents) of src's domain into this backend's domain.
func (b *InMemoryBackend) ReplicateIndexesFrom(src *InMemoryBackend, srcDomain, dstDomain string) {
	src.mu.RLock("ReplicateIndexesFrom")

	held := src.domainIndexesByDomain.Get(src.indexScope(srcDomain))
	indexes := make([]*DomainIndex, 0, len(held))

	for _, idx := range held {
		cp := *idx
		cp.Documents = make(map[string]map[string]any, len(idx.Documents))

		for id, doc := range idx.Documents {
			cp.Documents[id] = cloneDoc(doc)
		}

		indexes = append(indexes, &cp)
	}

	src.mu.RUnlock()

	for _, idx := range indexes {
		_, _ = b.CreateIndex(dstDomain, idx.IndexName, idx.Mappings, idx.Settings, idx.Aliases, idx.IndexSchema)

		for id, doc := range idx.Documents {
			_, _, _, _ = b.IndexDocument(dstDomain, idx.IndexName, id, doc)
		}
	}
}

// DomainARNParts is a parsed OpenSearch domain ARN.
type DomainARNParts struct {
	Region  string
	Account string
	Name    string
}

// ParseDomainARN splits an OpenSearch domain ARN into region, account and domain name.
func ParseDomainARN(a string) (DomainARNParts, bool) {
	parts := strings.SplitN(a, ":", 6) //nolint:mnd // ARN has six fields
	if len(parts) != 6 || parts[0] != "arn" || (parts[2] != "es" && parts[2] != "opensearch") {
		return DomainARNParts{}, false
	}

	name, found := strings.CutPrefix(parts[5], "domain/")
	if !found || name == "" || strings.Contains(name, "/") {
		return DomainARNParts{}, false
	}

	return DomainARNParts{Region: parts[3], Account: parts[4], Name: name}, true
}
