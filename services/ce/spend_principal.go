package ce

import "time"

// PrincipalSpend is one principal's spend over a ledger window.
type PrincipalSpend struct {
	LastUsage time.Time
	Type      string
	ID        string
	Amount    float64
}

// LedgerPrincipalSpend sums metric per principal of principalType over start <= date < end (YYYY-MM-DD),
// applying the same filters as LedgerSpendFiltered. Rows without a principal are skipped.
func (b *InMemoryBackend) LedgerPrincipalSpend(
	start, end, principalType string, f *SpendFilter, filters map[string][]string, metric string,
) []PrincipalSpend {
	b.Accrue()

	b.mu.RLock("LedgerPrincipalSpend")
	defer b.mu.RUnlock()

	cat := b.categoryResolverLocked()
	byID := map[string]*PrincipalSpend{}

	var order []string

	for _, e := range b.costLedgerInBucket(start, end) {
		if e.PrincipalID == "" || e.PrincipalType != principalType {
			continue
		}

		if !ledgerMatches(e, filters, cat) || !f.matches(e, cat) {
			continue
		}

		ps, ok := byID[e.PrincipalID]
		if !ok {
			ps = &PrincipalSpend{Type: e.PrincipalType, ID: e.PrincipalID}
			byID[e.PrincipalID] = ps
			order = append(order, e.PrincipalID)
		}

		ps.Amount += getMetricValue(e, metric)

		if t, err := time.Parse(time.RFC3339, e.LastUsage); err == nil && t.After(ps.LastUsage) {
			ps.LastUsage = t
		}
	}

	out := make([]PrincipalSpend, 0, len(order))
	for _, id := range order {
		out = append(out, *byID[id])
	}

	return out
}
