package route53resolver

import (
	"context"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/lockmetrics"
	"github.com/blackbirdworks/gopherstack/pkgs/store"

	svcTags "github.com/blackbirdworks/gopherstack/pkgs/tags"
)

func currentTime() string {
	return time.Now().UTC().Format(time.RFC3339)
}

// regionContextKey is the context key under which the per-request AWS region is stored.
type regionContextKey struct{}

// getRegion extracts the region from ctx, falling back to defaultRegion when unset.
func getRegion(ctx context.Context, defaultRegion string) string {
	if r, ok := ctx.Value(regionContextKey{}).(string); ok && r != "" {
		return r
	}

	return defaultRegion
}

// regionalKey builds the composite key used by every region-scoped
// store.Table below: id is unique only within a region (AWS resource IDs
// across route53resolver are not globally namespaced), so the primary key
// must fold the region in the same way the old map[region]map[id]*T nesting
// kept regions isolated. See store_setup.go for the per-type key functions
// built on top of this.
func regionalKey(region, id string) string {
	return region + "|" + id
}

type InMemoryBackend struct {
	appConfig       any
	locator         VPCLocator
	logObjects      QueryLogObjectStore
	logStreams      QueryLogStreams
	queryLogConfigs *store.Table[ResolverQueryLogConfig]
	resolverConfigs *store.Table[ResolverConfig]
	// registry lets Reset collapse every table's lifecycle to one call
	// (registry.ResetAll()) instead of hand-rolled re-initialization of each
	// map. See store_setup.go for the full set of registrations.
	registry                              *store.Registry
	endpoints                             *store.Table[ResolverEndpoint]
	endpointsByRegion                     *store.Index[ResolverEndpoint]
	rules                                 *store.Table[ResolverRule]
	rulesByRegion                         *store.Index[ResolverRule]
	firewallRuleGroups                    *store.Table[FirewallRuleGroup]
	firewallRuleGroupsByRegion            *store.Index[FirewallRuleGroup]
	firewallRuleGroupAssociations         *store.Table[FirewallRuleGroupAssociation]
	firewallRuleGroupAssociationsByRegion *store.Index[FirewallRuleGroupAssociation]
	firewallDomainLists                   *store.Table[FirewallDomainList]
	firewallDomainListsByRegion           *store.Index[FirewallDomainList]
	firewallRules                         *store.Table[FirewallRule]
	firewallRulesByRegion                 *store.Index[FirewallRule]
	outpostResolvers                      *store.Table[OutpostResolver]
	autoAllowlistDomains                  *store.Table[AutoAllowlistDomain]
	autoAllowlistDomainsByRule            *store.Index[AutoAllowlistDomain]
	clock                                 func() time.Time
	mu                                    *lockmetrics.RWMutex
	resolverDnssecConfigsByRegion         *store.Index[ResolverDnssecConfig]
	queryLogConfigAssociations            *store.Table[ResolverQueryLogConfigAssociation]
	queryLogConfigAssociationsByRegion    *store.Index[ResolverQueryLogConfigAssociation]
	ruleAssociations                      *store.Table[ResolverRuleAssociation]
	ruleAssociationsByRegion              *store.Index[ResolverRuleAssociation]
	firewallConfigs                       *store.Table[FirewallConfig]
	firewallConfigsByRegion               *store.Index[FirewallConfig]
	outpostResolversByRegion              *store.Index[OutpostResolver]
	resolverConfigsByRegion               *store.Index[ResolverConfig]
	resolverDnssecConfigs                 *store.Table[ResolverDnssecConfig]
	queryLogConfigsByRegion               *store.Index[ResolverQueryLogConfig]
	// tags and the policy maps are plain region-nested maps (not store.Table): their values are
	// not *T, so store.Table's map[string]*V shape does not fit (see store_setup.go).
	tags                      map[string]map[string][]svcTags.KV
	queryHistory              map[string]map[string][]hourCount
	firewallRuleGroupPolicies map[string]map[string]string
	queryLogConfigPolicies    map[string]map[string]string
	resolverRulePolicies      map[string]map[string]string
	accountID                 string
	region                    string
	lifecycleDelay            time.Duration
}

func NewInMemoryBackend(accountID, region string) *InMemoryBackend {
	b := &InMemoryBackend{
		registry:                  store.NewRegistry(),
		tags:                      make(map[string]map[string][]svcTags.KV),
		queryHistory:              make(map[string]map[string][]hourCount),
		firewallRuleGroupPolicies: make(map[string]map[string]string),
		queryLogConfigPolicies:    make(map[string]map[string]string),
		resolverRulePolicies:      make(map[string]map[string]string),
		accountID:                 accountID,
		region:                    region,
		mu:                        lockmetrics.New("route53resolver"),
	}

	registerAllTables(b)

	return b
}

// Region returns the AWS region this backend is configured for.
func (b *InMemoryBackend) Region() string { return b.region }

// AccountID returns the AWS account ID this backend is configured for.
func (b *InMemoryBackend) AccountID() string { return b.accountID }

// Reset clears all backend state, returning it to an empty initial state.
func (b *InMemoryBackend) Reset() {
	b.mu.Lock("Reset")
	defer b.mu.Unlock()

	b.registry.ResetAll()

	b.tags = make(map[string]map[string][]svcTags.KV)
	b.queryHistory = make(map[string]map[string][]hourCount)
	b.firewallRuleGroupPolicies = make(map[string]map[string]string)
	b.queryLogConfigPolicies = make(map[string]map[string]string)
	b.resolverRulePolicies = make(map[string]map[string]string)
}

// Per-region lazy store helpers for the maps left un-converted (see the
// InMemoryBackend field doc comment above).
