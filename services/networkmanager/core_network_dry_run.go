package networkmanager

import (
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"github.com/blackbirdworks/gopherstack/pkgs/page"
)

// DryRunRouteFilter is the filter set of ListCoreNetworkDryRunRoutes.
type DryRunRouteFilter struct {
	DestinationFilters       map[string][]string
	EdgeLocation             string
	SegmentName              string
	NetworkFunctionGroupName string
	ExactCidrMatches         []string
	LongestPrefixMatches     []string
	SubnetOfMatches          []string
	SupernetOfMatches        []string
	PrefixListIDs            []string
	States                   []string
	Types                    []string
	DryRunChangeStates       []string
	IsOverlappingRoute       bool
}

func markDryRunsStale(h *CoreNetworkPolicyHistory) {
	for _, v := range h.Versions {
		if v.DryRunState == dryRunAvailable {
			v.DryRunState = dryRunStale
			v.DryRunUpdatedAt = nowUTC()
		}
	}
}

func (b *InMemoryBackend) vpcCidrs(a *Attachment) []string {
	r, ok := b.ec2Resolver.(EC2VpcCidrResolver)
	if !ok || a.VpcArn == "" {
		return nil
	}

	return r.VpcCidrBlocks(a.VpcArn)
}

func (b *InMemoryBackend) coreNetworkAttachmentsLocked(coreNetworkID string) []*Attachment {
	var out []*Attachment

	for _, a := range b.attachments.All() {
		if a.CoreNetworkID == coreNetworkID && a.State != attachmentStateDeleting {
			out = append(out, a)
		}
	}

	slices.SortFunc(out, func(x, y *Attachment) int { return strings.Compare(x.AttachmentID, y.AttachmentID) })

	return out
}

// StartCoreNetworkPolicyDryRun computes the routes a policy version would produce without applying it. The
// state is PENDING until the async worker finishes, then AVAILABLE (or FAILED when the document is not routable).
func (b *InMemoryBackend) StartCoreNetworkPolicyDryRun(
	coreNetworkID string, policyVersionID int32, clientToken string,
) (string, error) {
	b.mu.Lock("StartCoreNetworkPolicyDryRun")
	defer b.mu.Unlock()

	h, ok := b.policyHistories.Get(coreNetworkID)
	if !ok {
		return "", notFoundError(resourceCoreNetwork, coreNetworkID)
	}

	v, ok := h.Versions[policyVersionID]
	if !ok {
		return "", notFoundError(resourcePolicyVersion, coreNetworkID)
	}

	if clientToken != "" && v.DryRunClientToken == clientToken && v.DryRunState != "" && v.DryRunState != dryRunFailed {
		return v.DryRunState, nil
	}

	v.DryRunState = dryRunPending
	v.DryRunClientToken = clientToken
	v.DryRunFailureReason = ""
	v.DryRunRoutes = nil
	v.DryRunUpdatedAt = nowUTC()

	b.work.After("CoreNetworkPolicyDryRun", b.transitionDelay, func() {
		b.mu.Lock("CoreNetworkPolicyDryRun-async")
		defer b.mu.Unlock()

		b.finishDryRunLocked(coreNetworkID, policyVersionID)
	})

	return dryRunPending, nil
}

func (b *InMemoryBackend) finishDryRunLocked(coreNetworkID string, policyVersionID int32) {
	h, ok := b.policyHistories.Get(coreNetworkID)
	if !ok {
		return
	}

	v, ok := h.Versions[policyVersionID]
	if !ok || v.DryRunState != dryRunPending {
		return
	}

	v.DryRunUpdatedAt = nowUTC()
	doc := parseCoreNetworkDoc(v.PolicyDocument)

	if reason := validateCoreNetworkDoc(&doc, parseAttachmentRules(v.PolicyDocument)); reason != "" {
		v.DryRunState = dryRunFailed
		v.DryRunFailureReason = reason

		return
	}

	atts := b.coreNetworkAttachmentsLocked(coreNetworkID)

	var current []CoreRoute

	if live, liveOK := h.Versions[h.LiveID]; liveOK {
		current = computeCoreRoutes(live.PolicyDocument, atts, b.vpcCidrs)
	}

	v.DryRunRoutes = diffCoreRoutes(current, computeCoreRoutes(v.PolicyDocument, atts, b.vpcCidrs))
	v.DryRunState = dryRunAvailable
}

// ListCoreNetworkDryRunRoutes returns the routes of a finished dry run for one segment or network function group
// at one edge location.
func (b *InMemoryBackend) ListCoreNetworkDryRunRoutes(
	coreNetworkID string, policyVersionID int32, f *DryRunRouteFilter, token string, limit int,
) (page.Page[CoreRoute], error) {
	if f.EdgeLocation == "" {
		return page.Page[CoreRoute]{}, validationError("EdgeLocation is required")
	}

	if (f.SegmentName == "") == (f.NetworkFunctionGroupName == "") {
		return page.Page[CoreRoute]{}, validationError("specify either SegmentName or NetworkFunctionGroupName")
	}

	for _, cidrs := range [][]string{
		f.ExactCidrMatches, f.LongestPrefixMatches, f.SubnetOfMatches, f.SupernetOfMatches,
	} {
		for _, c := range cidrs {
			if _, err := netip.ParsePrefix(c); err != nil {
				return page.Page[CoreRoute]{}, validationError(fmt.Sprintf("invalid CIDR block %q", c))
			}
		}
	}

	b.mu.RLock("ListCoreNetworkDryRunRoutes")
	defer b.mu.RUnlock()

	h, ok := b.policyHistories.Get(coreNetworkID)
	if !ok {
		return page.Page[CoreRoute]{}, notFoundError(resourceCoreNetwork, coreNetworkID)
	}

	v, ok := h.Versions[policyVersionID]
	if !ok {
		return page.Page[CoreRoute]{}, notFoundError(resourcePolicyVersion, coreNetworkID)
	}

	if v.DryRunState != dryRunAvailable {
		return page.Page[CoreRoute]{}, conflictError(resourcePolicyVersion, coreNetworkID,
			"dry run is not AVAILABLE (state="+v.DryRunState+")")
	}

	var out []CoreRoute

	for i := range v.DryRunRoutes {
		if routeMatches(&v.DryRunRoutes[i], f) {
			out = append(out, v.DryRunRoutes[i])
		}
	}

	longestPrefixFilter(&out, f.LongestPrefixMatches)

	return page.New(out, token, limit, defaultPageLimit), nil
}

func routeMatches(r *CoreRoute, f *DryRunRouteFilter) bool {
	table := f.SegmentName
	if f.NetworkFunctionGroupName != "" {
		table = f.NetworkFunctionGroupName
	}

	p, _ := netip.ParsePrefix(r.Cidr)

	switch {
	case r.Edge != f.EdgeLocation, r.Table != table, r.IsNFG != (f.NetworkFunctionGroupName != ""):
		return false
	case len(f.States) > 0 && !slices.Contains(f.States, r.State),
		len(f.Types) > 0 && !slices.Contains(f.Types, r.Type),
		len(f.DryRunChangeStates) > 0 && !slices.Contains(f.DryRunChangeStates, r.ChangeState),
		f.IsOverlappingRoute && !r.Overlapping,
		len(f.PrefixListIDs) > 0,
		len(f.ExactCidrMatches) > 0 && !slices.Contains(f.ExactCidrMatches, r.Cidr),
		len(f.SubnetOfMatches) > 0 && !cidrAny(f.SubnetOfMatches, func(q netip.Prefix) bool {
			return q.Bits() <= p.Bits() && q.Contains(p.Addr())
		}),
		len(f.SupernetOfMatches) > 0 && !cidrAny(f.SupernetOfMatches, func(q netip.Prefix) bool {
			return p.Bits() <= q.Bits() && p.Contains(q.Addr())
		}):
		return false
	}

	return destinationsMatch(r.Dests, f.DestinationFilters)
}

func cidrAny(cidrs []string, pred func(netip.Prefix) bool) bool {
	for _, c := range cidrs {
		if q, err := netip.ParsePrefix(c); err == nil && pred(q) {
			return true
		}
	}

	return false
}

func destinationsMatch(dests []RouteDestination, filters map[string][]string) bool {
	for key, vals := range filters {
		if len(vals) == 0 {
			continue
		}

		if !slices.ContainsFunc(dests, func(d RouteDestination) bool {
			switch key {
			case "TRANSIT_GATEWAY_ATTACHMENT_ID":
				return false
			case "RESOURCE_ID":
				return slices.Contains(vals, d.ResourceID)
			case "RESOURCE_TYPE":
				return slices.Contains(vals, d.ResourceType)
			}

			return false
		}) {
			return false
		}
	}

	return true
}

// longestPrefixFilter keeps, per requested CIDR, only the most specific route that contains it.
func longestPrefixFilter(routes *[]CoreRoute, cidrs []string) {
	if len(cidrs) == 0 {
		return
	}

	keep := map[string]bool{}

	for _, c := range cidrs {
		q, err := netip.ParsePrefix(c)
		if err != nil {
			continue
		}

		best, bestBits := "", -1

		for i := range *routes {
			p, perr := netip.ParsePrefix((*routes)[i].Cidr)
			if perr == nil && p.Bits() <= q.Bits() && p.Contains(q.Addr()) && p.Bits() > bestBits {
				best, bestBits = (*routes)[i].Cidr, p.Bits()
			}
		}

		if best != "" {
			keep[best] = true
		}
	}

	*routes = slices.DeleteFunc(*routes, func(r CoreRoute) bool { return !keep[r.Cidr] })
}
