package opensearch

// Code in this file supports Phase 3.3 of the datalayer refactor: every
// map[string]*T resource field on InMemoryBackend is registered exactly once,
// here, as a *store.Table[T] on b.registry. See pkgs/store's package doc and
// the services/ec2 (commit 12e611a4) / services/sqs (commit 0f09d77c) /
// services/apigateway (commit 6da0334e) conversions this follows.
//
// Two resource families (domainDataSources: domainName -> dataSourceName ->
// *DataSource, and domainIndexes: domainName -> indexName -> *DomainIndex)
// were previously nested per-domain maps. store.Table has no notion of
// nesting, so each becomes a single flat table keyed by a composite
// "<domainName>#<childID>" string, with a secondary [store.Index] grouping by
// domain name for the "all X of domain Y" lookups the nested maps used to
// answer directly. This requires the child value type to carry its parent's
// domain name as a field purely for identity/keying (never on the wire) --
// DataSource and DomainIndex gained a `DomainName string `json:"-"`` field for
// exactly this reason.
//
// One more single-value-per-domain map (dryRuns: domainName -> *DryRunStatus)
// has the same problem in miniature: the value type carried no field of its
// own to key a Table by, so DryRunStatus gained a `DomainName string
// `json:"-"`` field. AutoTuneConfig (Auto-Tune settings) is nested directly
// on Domain instead (Domain.AutoTuneOptions) rather than living in its own
// table -- CreateDomain/UpdateDomainConfig already own the write lock on the
// domain record they're configuring, so no separate identity/keying problem
// exists for it.
//
// A handful of fields are deliberately NOT registered here and remain plain
// maps -- see registerAllTables's doc for the full list and why.
import "github.com/blackbirdworks/gopherstack/pkgs/store"

func domainKeyFn(v *Domain) string    { return v.Name }
func domainARNKeyFn(v *Domain) string { return v.ARN }

func securityConfigKeyFn(v *SecurityConfig) string { return v.Domain }

func inboundConnectionKeyFn(v *InboundConnection) string   { return v.ConnectionID }
func outboundConnectionKeyFn(v *OutboundConnection) string { return v.ConnectionID }

// dataSourceKey builds the composite "<domainName>#<name>" key shared by
// every data source nested under a domain. Access sites use this directly so
// the exact same key is used for Put/Get/Delete.
func dataSourceKey(domainName, name string) string { return domainName + "#" + name }
func dataSourceKeyFn(v *DataSource) string         { return dataSourceKey(v.DomainName, v.Name) }

func directQueryDataSourceKeyFn(v *DirectQueryDataSource) string { return v.Name }

func vpcEndpointKeyFn(v *VpcEndpoint) string { return v.VpcEndpointID }

func applicationKeyFn(v *Application) string     { return v.ID }
func applicationNameKeyFn(v *Application) string { return v.Name }
func applicationARNKeyFn(v *Application) string  { return v.ARN }

func packageKeyFn(v *Package) string { return v.PackageID }

func reservedInstanceKeyFn(v *ReservedInstance) string { return v.ReservedInstanceID }

// domainIndexKey builds the composite "<domainName>#<indexName>" key shared
// by every index nested under a domain.
func domainIndexKey(domainName, indexName string) string { return domainName + "#" + indexName }

// sharedClusterScope is the index scope every domain uses under OPENSEARCH_MULTI_CLUSTER=false.
const sharedClusterScope = "_shared_cluster"

// indexScope names the cluster whose index store backs domainName.
func (b *InMemoryBackend) indexScope(domainName string) string {
	if b.endpoints.SharedOpenSearchCluster() {
		return sharedClusterScope
	}

	return domainName
}
func domainIndexKeyFn(v *DomainIndex) string {
	return domainIndexKey(v.DomainName, v.IndexName)
}

func dryRunKeyFn(v *DryRunStatus) string { return v.DomainName }

// slCollectionKeyFn/slAccessPolicyKeyFn/... reuse the serverless*Key helpers
// (defined in serverless.go, next to the other serverless
// constructors) so the table key matches exactly what every access site
// already computes. Unlike the apigateway "dirty" families, every serverless
// value type already carries the fields (Name, Type, ID) its key is built
// from, so these are all "clean" tables -- no identity field needed.
func slCollectionKeyFn(v *ServerlessCollection) string { return serverlessCollectionKey(v.Name) }

func slAccessPolicyKeyFn(v *ServerlessAccessPolicy) string {
	return serverlessAccessPolicyKey(v.Type, v.Name)
}

func slSecurityConfigKeyFn(v *ServerlessSecurityConfig) string {
	return serverlessSecurityConfigKey(v.ID)
}

func slEncryptionPolicyKeyFn(v *ServerlessEncryptionPolicy) string {
	return serverlessEncryptionPolicyKey(v.Type, v.Name)
}

func slNetworkPolicyKeyFn(v *ServerlessNetworkPolicy) string {
	return serverlessNetworkPolicyKey(v.Type, v.Name)
}

func slLifecyclePolicyKeyFn(v *ServerlessLifecyclePolicy) string {
	return serverlessLifecyclePolicyKey(v.Type, v.Name)
}

func slCollectionGroupKeyFn(v *ServerlessCollectionGroup) string {
	return serverlessCollectionGroupKey(v.ID)
}

// slIndexKeyFn/slVpcEndpointKeyFn are defined alongside their families
// (serverless_indices.go, serverless_vpc_endpoints.go), matching
// slCollectionGroupKeyFn's neighbors above -- see this file's doc comment.

// dataSourceAttachmentKeyFn, capabilityKeyFn, migrationKeyFn, and
// workspaceKeyFn are defined alongside their families
// (data_source_attachments.go, capabilities.go, migrations.go,
// workspaces.go) since each already needs its composite-key helper there;
// only the table/index registrations live here, matching the convention this
// file documents.

// registerAllTables sets up every converted resource collection exactly once,
// at construction time.
//
// Two groups, split by whether their store.Table can be snapshotted directly:
//
//   - "Clean" tables (domains, inboundConnections, outboundConnections,
//     directQueryDataSources, applications,
//     reservedInstances, slCollections, slAccessPolicies, slSecurityConfigs,
//     slEncryptionPolicies, slNetworkPolicies,
//     capabilities, migrations, workspaces) are registered on b.registry via
//     store.Register, so persistence.go's Snapshot/Restore can drive them
//     through b.registry.SnapshotAll()/RestoreAll() -- their value types
//     marshal to JSON with no information loss. Migration.CreatedAt/UpdatedAt
//     carry real tags despite matching this description (gopherstack-ike6y):
//     unlike vpcEndpoints/dataSourceAttachments/packages below, Migration is
//     never marshaled directly onto the wire (migrationJSON in
//     handler_migrations.go always mediates), so nothing needs those two
//     fields hidden from JSON -- see the Migration doc comment in models.go.
//   - "Dirty" tables (dryRuns, domainDataSources, domainIndexes,
//     vpcEndpoints, dataSourceAttachments, packages) are built with store.New
//     but deliberately NOT registered on b.registry.
//     dryRuns/domainDataSources/domainIndexes are dirty because
//     their key depends on a field (DomainName) tagged `json:"-"` on the live
//     type; vpcEndpoints/dataSourceAttachments/packages are dirty for a
//     different reason (gopherstack-8mcb, gopherstack-ike6y) -- each carries
//     a `json:"-"` field that is not an identity field but genuinely needs to
//     stay off the wire (the live type is marshaled directly by one or more
//     handlers, and the real SDK type has no such member; see each field's
//     doc comment in models.go), so the tag must stay. Either way, a direct
//     json.Marshal/Unmarshal round trip through Table.Snapshot/Restore would
//     silently drop the tagged field. persistence.go instead builds a
//     throwaway DTO [store.Registry] purely to get a correctly-tagged JSON
//     encoding (mirrors the services/sqs pilot, commit 0f09d77c, and
//     services/apigateway, commit 6da0334e), then restores the live tables
//     directly via Table.Restore. Because they aren't registered on
//     b.registry, InMemoryBackend.Reset resets each of them with an explicit
//     Table.Reset() call alongside b.registry.ResetAll().
//
// The following fields are deliberately plain maps, not store.Table at all:
//   - vpcAuthorizations (domainName -> []AuthorizedPrincipal),
//     scheduledActions (domainName -> []*ScheduledAction), domainMaintenances
//     (domainName -> []*DomainMaintenance), and upgradeHistory
//     ("upgrade:"+domainName -> []*UpgradeHistory) are all slice-valued maps:
//     the resource collection for a given key is the *whole ordered slice*
//     (append-and-trim-to-cap, or replace-wholesale), not a keyed set of
//     individually addressable *T values, so they don't fit store.Table's
//     keyed-by-identity shape.
//   - packageAssociations (packageID -> domainName -> bool) and
//     domainPackages (domainName -> packageID -> bool) are boolean-set
//     indexes recording a many-to-many association, not map[string]*T
//     resource collections -- the value has no identity of its own to key a
//     Table by, the same class of exception as services/apigateway's
//     usageOverrides / services/ec2's instanceIMDSOptions.
func registerAllTables(b *InMemoryBackend) {
	for _, register := range tableRegistrations {
		register(b)
	}
}

// tableRegistrations is the data-driven list registerAllTables walks: one
// closure per resource table, each binding its own store.New/store.Register
// call (plus any secondary store.AddIndex) to the concrete field and value
// type.
//
//nolint:gochecknoglobals // registration table, analogous to errCodeLookup-style lookup tables elsewhere
var tableRegistrations = []func(*InMemoryBackend){
	func(b *InMemoryBackend) {
		b.securityConfigs = store.Register(b.registry, "securityConfigs", store.New(securityConfigKeyFn))
	},
	func(b *InMemoryBackend) {
		b.domains = store.Register(b.registry, "domains", store.New(domainKeyFn))
		b.domainsByARN = b.domains.AddIndex("byARN", domainARNKeyFn)
	},
	func(b *InMemoryBackend) {
		b.inboundConnections = store.Register(b.registry, "inboundConnections", store.New(inboundConnectionKeyFn))
	},
	func(b *InMemoryBackend) {
		b.outboundConnections = store.Register(b.registry, "outboundConnections", store.New(outboundConnectionKeyFn))
	},
	func(b *InMemoryBackend) {
		b.directQueryDataSources = store.Register(
			b.registry, "directQueryDataSources", store.New(directQueryDataSourceKeyFn),
		)
	},
	func(b *InMemoryBackend) {
		b.applications = store.Register(b.registry, "applications", store.New(applicationKeyFn))
		b.applicationsByName = b.applications.AddIndex("byName", applicationNameKeyFn)
		b.applicationsByARN = b.applications.AddIndex("byARN", applicationARNKeyFn)
	},
	func(b *InMemoryBackend) {
		b.reservedInstances = store.Register(b.registry, "reservedInstances", store.New(reservedInstanceKeyFn))
	},
	func(b *InMemoryBackend) {
		b.slCollections = store.Register(b.registry, "slCollections", store.New(slCollectionKeyFn))
	},
	func(b *InMemoryBackend) {
		b.slAccessPolicies = store.Register(b.registry, "slAccessPolicies", store.New(slAccessPolicyKeyFn))
	},
	func(b *InMemoryBackend) {
		b.slSecurityConfigs = store.Register(b.registry, "slSecurityConfigs", store.New(slSecurityConfigKeyFn))
	},
	func(b *InMemoryBackend) {
		b.slEncryptionPolicies = store.Register(b.registry, "slEncryptionPolicies", store.New(slEncryptionPolicyKeyFn))
	},
	func(b *InMemoryBackend) {
		b.slNetworkPolicies = store.Register(b.registry, "slNetworkPolicies", store.New(slNetworkPolicyKeyFn))
	},
	func(b *InMemoryBackend) {
		b.slLifecyclePolicies = store.Register(b.registry, "slLifecyclePolicies", store.New(slLifecyclePolicyKeyFn))
	},
	func(b *InMemoryBackend) {
		b.slCollectionGroups = store.Register(b.registry, "slCollectionGroups", store.New(slCollectionGroupKeyFn))
	},
	func(b *InMemoryBackend) {
		b.slIndexes = store.Register(b.registry, "slIndexes", store.New(slIndexKeyFn))
	},
	func(b *InMemoryBackend) {
		b.slVpcEndpoints = store.Register(b.registry, "slVpcEndpoints", store.New(slVpcEndpointKeyFn))
	},
	func(b *InMemoryBackend) {
		b.capabilities = store.Register(b.registry, "capabilities", store.New(capabilityKeyFn))
	},
	func(b *InMemoryBackend) {
		b.migrations = store.Register(b.registry, "migrations", store.New(migrationKeyFn))
		b.migrationsByApp = b.migrations.AddIndex(
			"byApplication", func(v *Migration) string { return v.ApplicationID },
		)
	},
	func(b *InMemoryBackend) {
		b.workspaces = store.Register(b.registry, "workspaces", store.New(workspaceKeyFn))
		b.workspacesByApp = b.workspaces.AddIndex(
			"byApplication", func(v *Workspace) string { return v.ApplicationID },
		)
	},
	func(b *InMemoryBackend) {
		b.ingestionJobs = store.Register(b.registry, "ingestionJobs", store.New(ingestionJobKeyFn))
	},
	func(b *InMemoryBackend) {
		b.ingestionStreams = store.Register(b.registry, "ingestionStreams", store.New(ingestionStreamKeyFn))
	},
	func(b *InMemoryBackend) {
		b.replications = store.Register(b.registry, "replications", store.New(replicationKeyFn))
	},
	// "Dirty" tables: store.New only, NOT store.Register -- see
	// registerAllTables doc.
	func(b *InMemoryBackend) {
		b.dryRuns = store.New(dryRunKeyFn)
	},
	func(b *InMemoryBackend) {
		b.domainDataSources = store.New(dataSourceKeyFn)
		b.domainDataSourcesByDomain = b.domainDataSources.AddIndex(
			"byDomain", func(v *DataSource) string { return v.DomainName },
		)
	},
	func(b *InMemoryBackend) {
		b.domainIndexes = store.New(domainIndexKeyFn)
		b.domainIndexesByDomain = b.domainIndexes.AddIndex(
			"byDomain", func(v *DomainIndex) string { return v.DomainName },
		)
	},
	func(b *InMemoryBackend) {
		b.vpcEndpoints = store.New(vpcEndpointKeyFn)
	},
	func(b *InMemoryBackend) {
		b.dataSourceAttachments = store.New(dataSourceAttachmentKeyFn)
		b.dataSourceAttachmentsByApp = b.dataSourceAttachments.AddIndex(
			"byApplication", func(v *DataSourceAttachment) string { return v.ApplicationID },
		)
	},
	func(b *InMemoryBackend) {
		b.packages = store.New(packageKeyFn)
	},
}
