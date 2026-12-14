package acm

import (
	"context"
	"slices"
	"sort"
	"time"
)

const maxAggregateRequests = 25

// AggregateRequest names one requested insight aggregate.
type AggregateRequest struct {
	Aggregate       string
	GroupByCertType bool
}

// AggregateGroup is one group of an aggregate result.
type AggregateGroup struct {
	MinDays *int32
	MaxDays *int32
	Value   string
	Count   int64
}

// CertTypeGroup is the severity breakdown of one certificate type.
type CertTypeGroup struct {
	Type   string
	Groups []AggregateGroup
	Count  int64
}

// AggregateResult is one computed aggregate.
type AggregateResult struct {
	UpdatedAt      time.Time
	Aggregate      string
	Status         string
	Groups         []AggregateGroup
	CertTypeGroups []CertTypeGroup
	OtherCount     int64
}

// InsightsResult is the GetInventoryInsights output.
type InsightsResult struct {
	UpdatedAt        time.Time
	Aggregates       []AggregateResult
	CertificateCount int64
}

func knownAggregate(name string) bool {
	switch name {
	case aggExpiryWindow, "ISSUANCE_TYPE", "REGION", usageInUse, sortKeyAlgoName, aggHighestSeverity:
		return true
	default:
		return false
	}
}

func rankedGroups(views []*InvCertView, value func(*InvCertView) string) ([]AggregateGroup, int64) {
	counts := map[string]int64{}
	for _, v := range views {
		counts[value(v)]++
	}

	groups := make([]AggregateGroup, 0, len(counts))
	for val, n := range counts {
		groups = append(groups, AggregateGroup{Value: val, Count: n})
	}

	sort.Slice(groups, func(i, j int) bool {
		if groups[i].Count != groups[j].Count {
			return groups[i].Count > groups[j].Count
		}

		return groups[i].Value < groups[j].Value
	})

	var other int64

	if len(groups) > maxRankedGroups {
		for _, g := range groups[maxRankedGroups:] {
			other += g.Count
		}

		groups = groups[:maxRankedGroups]
	}

	return groups, other
}

const (
	expiryBucketLow  = 60
	expiryBucketTail = 90
)

func expiryGroups(views []*InvCertView, now time.Time) []AggregateGroup {
	i32 := func(v int32) *int32 { return &v }

	groups := []AggregateGroup{
		{MaxDays: i32(-1)},
		{MinDays: i32(0), MaxDays: i32(expiringHighDays)},
		{MinDays: i32(expiringHighDays + 1), MaxDays: i32(expiringMediumDays)},
		{MinDays: i32(expiringMediumDays + 1), MaxDays: i32(expiryBucketLow)},
		{MinDays: i32(expiryBucketLow + 1), MaxDays: i32(expiryBucketTail)},
		{MinDays: i32(expiryBucketTail + 1)},
	}

	for _, v := range views {
		if v.Cert.NotAfter.Before(now) {
			groups[0].Count++

			continue
		}

		d := daysUntil(v.Cert.NotAfter, now)

		for i := 1; i < len(groups); i++ {
			if d >= int(*groups[i].MinDays) && (groups[i].MaxDays == nil || d <= int(*groups[i].MaxDays)) {
				groups[i].Count++

				break
			}
		}
	}

	return groups
}

func computeAggregate(req AggregateRequest, views []*InvCertView, now time.Time) AggregateResult {
	res := AggregateResult{Aggregate: req.Aggregate, Status: aggStatusComplete, UpdatedAt: now}

	switch req.Aggregate {
	case aggExpiryWindow:
		res.Groups = expiryGroups(views, now)
	case "ISSUANCE_TYPE":
		res.Groups, res.OtherCount = rankedGroups(views, func(v *InvCertView) string { return certIssuance(&v.Cert) })
	case "REGION":
		res.Groups, res.OtherCount = rankedGroups(views, func(v *InvCertView) string { return v.Region })
	case usageInUse:
		res.Groups, res.OtherCount = rankedGroups(views, func(v *InvCertView) string {
			if len(v.Cert.InUseBy) > 0 {
				return "true"
			}

			return "false"
		})
	case sortKeyAlgoName:
		res.Groups, res.OtherCount = rankedGroups(
			views,
			func(v *InvCertView) string { return InventoryKeyAlgorithm(v.Cert.KeyAlgorithm) },
		)
	default:
		res.Groups, res.OtherCount = rankedGroups(views, func(v *InvCertView) string { return v.Highest })

		if req.GroupByCertType {
			res.CertTypeGroups = certTypeGroups(views)
		}
	}

	return res
}

func certTypeGroups(views []*InvCertView) []CertTypeGroup {
	byType := map[string][]*InvCertView{}
	for _, v := range views {
		t := certInventoryType(&v.Cert)
		byType[t] = append(byType[t], v)
	}

	types := make([]string, 0, len(byType))
	for t := range byType {
		types = append(types, t)
	}

	slices.Sort(types)

	out := make([]CertTypeGroup, 0, len(types))

	for _, t := range types {
		groups, _ := rankedGroups(byType[t], func(v *InvCertView) string { return v.Highest })
		out = append(out, CertTypeGroup{Type: t, Count: int64(len(byType[t])), Groups: groups})
	}

	return out
}

// GetInventoryInsights returns certificate counts broken down by the requested aggregates.
func (b *InMemoryBackend) GetInventoryInsights(ctx context.Context, reqs []AggregateRequest) (*InsightsResult, error) {
	caller, err := b.authorizeOrgCaller(ctx)
	if err != nil {
		return nil, err
	}

	if len(reqs) > maxAggregateRequests {
		return nil, validationErr("RequestedAggregates holds at most %d entries", maxAggregateRequests)
	}

	seen := map[string]struct{}{}

	for _, r := range reqs {
		if !knownAggregate(r.Aggregate) {
			return nil, validationErr("Aggregate %q is not supported", r.Aggregate)
		}

		if _, dup := seen[r.Aggregate]; dup {
			return nil, validationErr("Aggregate %s is requested more than once", r.Aggregate)
		}

		seen[r.Aggregate] = struct{}{}
	}

	b.mu.Lock("GetInventoryInsights")
	defer b.mu.Unlock()

	cfg, exists := b.inventoryConfig.Get(inventoryConfigID)
	if !exists && !caller.isManager {
		return nil, accessDenied("The organization has no certificate inventory configuration.")
	}

	now := time.Now().UTC()
	out := &InsightsResult{Aggregates: make([]AggregateResult, 0, len(reqs))}

	if exists {
		b.settleInventoryLocked(ctx, cfg, caller.info.TrustedAccess)
	}

	if !exists || cfg.Provisioning == provEnabling || cfg.Provisioning == provFailed {
		for _, r := range reqs {
			out.Aggregates = append(out.Aggregates, pendingAggregate(r))
		}

		return out, nil
	}

	views := b.collectInventoryLocked(cfg, caller.info, now)
	out.CertificateCount, out.UpdatedAt = int64(len(views)), now

	for _, r := range reqs {
		out.Aggregates = append(out.Aggregates, computeAggregate(r, views, now))
	}

	return out, nil
}

func pendingAggregate(r AggregateRequest) AggregateResult {
	if r.Aggregate == aggExpiryWindow {
		return AggregateResult{Aggregate: r.Aggregate, Status: "FAILED"}
	}

	return AggregateResult{Aggregate: r.Aggregate, Status: aggStatusComplete, Groups: []AggregateGroup{}}
}
