package networkfirewall

import (
	"strings"

	"github.com/blackbirdworks/gopherstack/pkgs/collections"
)

// maxReferencedCIDRs is the documented limit of CIDRs across all IP set references of one firewall.
const maxReferencedCIDRs = 1_000_000

// NetworkResolver looks up the EC2 managed prefix lists a firewall refers to.
type NetworkResolver interface {
	PrefixListCIDRCount(arn string) (count int, ok bool)
}

func (b *InMemoryBackend) netResolver() NetworkResolver {
	b.mu.RLock("netResolver")
	defer b.mu.RUnlock()

	return b.nets
}

// SetNetworkResolver wires EC2 prefix list lookups; nil keeps standalone behaviour.
func (b *InMemoryBackend) SetNetworkResolver(r NetworkResolver) {
	b.mu.Lock("SetNetworkResolver")
	defer b.mu.Unlock()

	b.nets = r
}

// SetNetworkResolver wires EC2 lookups into the home backend and all current and future siblings.
func (h *Handler) SetNetworkResolver(r NetworkResolver) {
	h.Backend.SetNetworkResolver(r)

	for _, p := range h.peers.All() {
		p.Backend.SetNetworkResolver(r)
	}
}

func validateProxyFirewall(in *CreateFirewallInput) error {
	if in.VpcEndpoint != nil || len(in.NatGatewayCreateMappings) > 0 {
		return invalid("Proxy mode firewalls (VpcEndpoint with NatGatewayCreateMappings) are not supported")
	}

	return nil
}

// capacityUsageLocked sums the CIDRs behind the IP set references of the firewall's stateful rule groups.
func (b *InMemoryBackend) capacityUsageLocked(r *firewallRecord) *CapacityUsageSummary {
	refs := map[string]IPSetMetadata{}
	used := int32(0)

	if p, ok := b.policies.Get(r.PolicyARN); ok {
		for _, ref := range p.Policy.StatefulRuleGroupReferences {
			g, found := b.ruleGroups.Get(ref.ResourceArn)
			if !found || g.RuleGroup.ReferenceSets == nil {
				continue
			}

			for _, key := range collections.SortedKeys(g.RuleGroup.ReferenceSets.IPSetReferences) {
				arnStr := g.RuleGroup.ReferenceSets.IPSetReferences[key].ReferenceArn
				if _, seen := refs[arnStr]; seen || arnStr == "" {
					continue
				}

				n := b.resolvedCIDRs(arnStr)
				refs[arnStr] = IPSetMetadata{ResolvedCIDRCount: n}
				used += n
			}
		}
	}

	return &CapacityUsageSummary{CIDRs: &CIDRSummary{
		AvailableCIDRCount: max(maxReferencedCIDRs-used, 0), UtilizedCIDRCount: used, IPSetReferences: refs,
	}}
}

// ReferenceResolver counts the addresses behind resource group and container cluster references.
type ReferenceResolver interface {
	ResourceGroupCIDRCount(groupARN string) (count int, ok bool)
	ECSClusterCIDRCount(clusterARN string, attributeFilters map[string]string) (count int, ok bool)
}

// resolvedCIDRs counts the addresses behind an IP set reference: a managed prefix list, a resource
// group or a container association. Unresolvable references count 0.
func (b *InMemoryBackend) resolvedCIDRs(referenceARN string) int32 {
	if b.nets == nil {
		return 0
	}

	var (
		n  int
		ok bool
	)

	switch {
	case strings.Contains(referenceARN, ":prefix-list/"):
		n, ok = b.nets.PrefixListCIDRCount(referenceARN)
	case strings.Contains(referenceARN, ":group/"):
		if r, isRef := b.nets.(ReferenceResolver); isRef {
			n, ok = r.ResourceGroupCIDRCount(referenceARN)
		}
	case strings.Contains(referenceARN, ":"+kindContainer+"/"):
		if rec, found := b.containers.Get(referenceARN); found {
			n, ok = b.containerCIDRs(rec), true
		}
	}

	if !ok {
		return 0
	}

	return toInt32(min(n, maxReferencedCIDRs))
}

// containerCIDRs sums the running task addresses of every ECS monitoring configuration.
func (b *InMemoryBackend) containerCIDRs(r *containerRecord) int {
	res, ok := b.nets.(ReferenceResolver)
	if !ok || r.Type != "ECS" {
		return 0
	}

	total := 0

	for _, c := range r.Configs {
		filters := make(map[string]string, len(c.AttributeFilters))
		for _, f := range c.AttributeFilters {
			filters[f.Key] = f.Value
		}

		if n, found := res.ECSClusterCIDRCount(c.ClusterArn, filters); found {
			total += n
		}
	}

	return total
}
