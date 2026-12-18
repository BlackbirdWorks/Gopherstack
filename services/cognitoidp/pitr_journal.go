package cognitoidp

import (
	"slices"
	"sync/atomic"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/lockmetrics"
)

const (
	userPoolTierEssentials = "ESSENTIALS"
	userPoolTierPlus       = "PLUS"

	// Recovery windows per feature plan (InitiatePointInTimeRecovery doc).
	essentialsRecoveryWindow = 24 * time.Hour
	plusRecoveryWindow       = 14 * 24 * time.Hour

	// pitrMaxDeltasPerPool and pitrMaxDeltasTotal bound history memory; the oldest changes are
	// folded into the pool's base image first, which shortens the recoverable range.
	pitrMaxDeltasPerPool = 1024
	pitrMaxDeltasTotal   = 16384

	// pitrMaxUsersPerPool is the largest pool whose user data is journaled; bigger pools are
	// one of the "user pools that don't support point-in-time recovery".
	pitrMaxUsersPerPool = 20000
)

// journalMutex is the backend lock. Unlock marks the user data changed and the next Lock records
// the change as a history delta before any new write runs, so every mutation made under the
// lock is journaled without a hook at its call site.
type journalMutex struct {
	*lockmetrics.RWMutex
	b *InMemoryBackend
}

func (m *journalMutex) Lock(op string) {
	m.RWMutex.Lock(op)
	m.b.pitr.beforeWrite(m.b)
}

func (m *journalMutex) Unlock() {
	m.b.pitr.dirty = true
	m.b.pitr.dirtyAt = m.b.now()
	m.RWMutex.Unlock()
}

type tierPoint struct {
	At   time.Time `json:"at"`
	Tier string    `json:"tier"`
}

type poolDelta struct {
	At      time.Time  `json:"at"`
	Changes *poolImage `json:"changes"`
}

// poolHistory is a pool's time-indexed user data: a base image at BaseAt plus the deltas after it.
type poolHistory struct {
	BaseAt time.Time `json:"baseAt"`
	// cur mirrors the live user data as of the last capture; it is rebuilt after an emulator restore.
	cur    *poolImage
	Base   *poolImage   `json:"base"`
	Deltas []*poolDelta `json:"deltas,omitempty"`
	Tiers  []tierPoint  `json:"tiers,omitempty"`
}

type pitrState struct {
	histories    map[string]*poolHistory
	restorations map[string]*Restoration
	dirtyAt      time.Time
	active       atomic.Int32
	dirty        bool
}

func newPitrState() *pitrState {
	return &pitrState{
		histories:    make(map[string]*poolHistory),
		restorations: make(map[string]*Restoration),
	}
}

func (s *pitrState) reset() {
	s.histories = make(map[string]*poolHistory)
	s.restorations = make(map[string]*Restoration)
	s.dirty = false
	s.active.Store(0)
}

func poolTier(p *UserPool) string {
	if p.Settings.UserPoolTier != "" {
		return p.Settings.UserPoolTier
	}

	return defaultUserPoolTier
}

func tierRetention(tier string) time.Duration {
	switch tier {
	case userPoolTierEssentials:
		return essentialsRecoveryWindow
	case userPoolTierPlus:
		return plusRecoveryWindow
	default:
		return 0
	}
}

// beforeWrite runs with the write lock just taken: it journals the previous writer's changes,
// then settles recovery state that moves with time.
func (s *pitrState) beforeWrite(b *InMemoryBackend) {
	if s.dirty {
		s.flush(b)
	}

	if s.active.Load() > 0 {
		s.advance(b)
	}
}

func (s *pitrState) flush(b *InMemoryBackend) {
	s.dirty = false

	for id := range s.histories {
		if _, ok := b.pools.Get(id); !ok {
			delete(s.histories, id)
		}
	}

	for id, r := range s.restorations {
		if _, ok := b.pools.Get(r.UserPoolID); !ok {
			delete(s.restorations, id)
		}
	}

	for _, p := range b.pools.All() {
		s.capturePool(b, p, s.dirtyAt)
	}

	s.prune(b)
	s.pruneRestorations(b.now())
	s.recount()
}

func (s *pitrState) capturePool(b *InMemoryBackend, p *UserPool, at time.Time) {
	tier := poolTier(p)

	if tierRetention(tier) == 0 || len(b.usersByPool.Get(p.ID)) > pitrMaxUsersPerPool {
		delete(s.histories, p.ID)

		return
	}

	h := s.histories[p.ID]
	if h == nil {
		cur := b.fullImageLocked(p.ID)
		s.histories[p.ID] = &poolHistory{
			BaseAt: at,
			Base:   cur.copyShallow(),
			Tiers:  []tierPoint{{At: at, Tier: tier}},
			cur:    cur,
		}

		return
	}

	if h.cur == nil {
		h.cur = b.fullImageLocked(p.ID)
	} else if ch := b.diffPoolLocked(p.ID, h.cur); ch != nil {
		h.Deltas = append(h.Deltas, &poolDelta{At: at, Changes: ch})
		h.cur.apply(ch)
	}

	if len(h.Tiers) == 0 || h.Tiers[len(h.Tiers)-1].Tier != tier {
		h.Tiers = append(h.Tiers, tierPoint{At: at, Tier: tier})
	}
}

func (b *InMemoryBackend) fullImageLocked(poolID string) *poolImage {
	img := &poolImage{}

	if ch := b.diffPoolLocked(poolID, img); ch != nil {
		img.apply(ch)
	}

	return img
}

// foldOldest merges the oldest delta into the base image, moving the earliest recoverable time forward.
func (h *poolHistory) foldOldest() {
	d := h.Deltas[0]
	h.Base.apply(d.Changes)
	h.BaseAt = d.At
	h.Deltas = slices.Delete(h.Deltas, 0, 1)
}

// prune drops history older than each pool's recovery window and enforces the delta caps.
func (s *pitrState) prune(b *InMemoryBackend) {
	now := b.now()
	total := 0

	for id, h := range s.histories {
		if p, ok := b.pools.Get(id); ok {
			horizon := now.Add(-tierRetention(poolTier(p)))
			for len(h.Deltas) > 0 && !h.Deltas[0].At.After(horizon) {
				h.foldOldest()
			}

			for len(h.Tiers) > 1 && !h.Tiers[1].At.After(horizon) {
				h.Tiers = h.Tiers[1:]
			}
		}

		for len(h.Deltas) > pitrMaxDeltasPerPool {
			h.foldOldest()
		}

		total += len(h.Deltas)
	}

	for total > pitrMaxDeltasTotal {
		var biggest *poolHistory

		for _, h := range s.histories {
			if biggest == nil || len(h.Deltas) > len(biggest.Deltas) {
				biggest = h
			}
		}

		biggest.foldOldest()
		total--
	}
}

// imageAt materializes the pool's user data as of t. ok is false when t precedes the retained history.
func (h *poolHistory) imageAt(t time.Time) (*poolImage, bool) {
	if t.Before(h.BaseAt) {
		return nil, false
	}

	img := h.Base.copyShallow()

	for _, d := range h.Deltas {
		if d.At.After(t) {
			break
		}

		img.apply(d.Changes)
	}

	return img, true
}

// tierCovers reports whether the pool was on a feature plan that allows recovering ago for the whole of [t, now].
func (h *poolHistory) tierCovers(t, now time.Time) bool {
	ago := now.Sub(t)

	for i, pt := range h.Tiers {
		end := now
		if i+1 < len(h.Tiers) {
			end = h.Tiers[i+1].At
		}

		if end.After(t) && tierRetention(pt.Tier) < ago {
			return false
		}
	}

	return true
}

// pitrSnapshot is the additive persisted form of the recovery state.
type pitrSnapshot struct {
	Histories    map[string]*poolHistory `json:"histories,omitempty"`
	Restorations []*Restoration          `json:"restorations,omitempty"`
}

// snapshotLocked copies the recovery state, including changes not yet journaled. Caller holds b.mu (read or write).
func (s *pitrState) snapshotLocked(b *InMemoryBackend) *pitrSnapshot {
	out := &pitrSnapshot{Histories: make(map[string]*poolHistory, len(s.histories))}

	for id, h := range s.histories {
		hc := *h
		hc.Deltas = slices.Clone(h.Deltas)

		if s.dirty && h.cur != nil {
			if _, ok := b.pools.Get(id); ok {
				if ch := b.diffPoolLocked(id, h.cur); ch != nil {
					hc.Deltas = append(hc.Deltas, &poolDelta{At: s.dirtyAt, Changes: ch})
				}
			}
		}

		out.Histories[id] = &hc
	}

	for _, r := range s.restorations {
		out.Restorations = append(out.Restorations, r)
	}

	slices.SortFunc(out.Restorations, func(a, c *Restoration) int {
		return a.InitiatedAt.Compare(c.InitiatedAt)
	})

	return out
}

// restoreLocked replaces the recovery state from a snapshot. Caller holds b.mu in write mode.
func (s *pitrState) restoreLocked(b *InMemoryBackend, snap *pitrSnapshot) {
	s.reset()

	if snap == nil {
		return
	}

	for id, h := range snap.Histories {
		if h != nil && h.Base != nil {
			s.histories[id] = h
		}
	}

	for _, r := range snap.Restorations {
		if r != nil && r.RestoreID != "" {
			s.restorations[r.RestoreID] = r
		}
	}

	s.dirty = true
	s.dirtyAt = b.now()
	s.recount()
}
