package ce_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/ce"
)

func TestLedgerPrincipalSpend(t *testing.T) {
	t.Parallel()

	start := time.Date(2031, 5, 1, 1, 0, 0, 0, time.UTC)

	tests := []struct {
		filter    *ce.SpendFilter
		name      string
		ptype     string
		wantIDs   []string
		wantTotal float64
	}{
		{name: "iam principals", ptype: "IAM_PRINCIPAL", wantIDs: []string{"alice", "bob"}, wantTotal: 3},
		{name: "other type", ptype: "IDENTITY_CENTER_USER", wantIDs: []string{"u1"}, wantTotal: 1},
		{
			name: "filtered by tag", ptype: "IAM_PRINCIPAL", wantIDs: []string{"alice", "bob"}, wantTotal: 3,
			filter: &ce.SpendFilter{Tags: &ce.SpendValues{Key: "Team", Values: []string{"core"}}},
		},
		{
			name: "filter excludes all", ptype: "IAM_PRINCIPAL", wantIDs: []string{},
			filter: &ce.SpendFilter{Tags: &ce.SpendValues{Key: "Team", Values: []string{"none"}}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			clock := newTestClock(start.Add(2 * time.Hour))
			b := newMeteredBackend(clock)

			for _, p := range []struct{ typ, id string }{
				{"IAM_PRINCIPAL", "alice"}, {"IAM_PRINCIPAL", "bob"}, {"IDENTITY_CENTER_USER", "u1"},
			} {
				u := ec2Usage(start, start.Add(time.Hour), "i-"+p.id, 1)
				u.PrincipalID, u.PrincipalType = p.id, p.typ
				b.RecordUsage(u)
			}

			u := ec2Usage(start, start.Add(time.Hour), "i-alice", 1)
			u.PrincipalID, u.PrincipalType = "alice", "IAM_PRINCIPAL"
			b.RecordUsage(u)

			rows := b.LedgerPrincipalSpend("2031-05-01", "2031-05-02", tc.ptype, tc.filter, nil, "PublicOnDemandCost")

			ids := []string{}
			total := 0.0

			for _, r := range rows {
				ids = append(ids, r.ID)
				total += r.Amount / t3mediumRate
				assert.Equal(t, start.Add(time.Hour), r.LastUsage)
			}

			assert.ElementsMatch(t, tc.wantIDs, ids)
			assert.InDelta(t, tc.wantTotal, total, 1e-6)
			require.Len(t, rows, len(tc.wantIDs))
		})
	}
}
