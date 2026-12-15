package opensearch

import (
	"context"
	"encoding/json/jsontext"

	"github.com/blackbirdworks/gopherstack/pkgs/clonedupgrade"
	"github.com/blackbirdworks/gopherstack/pkgs/page"
)

// StorageBackend defines the interface for OpenSearch backend implementations.
// All mutating methods must be safe for concurrent use.
type StorageBackend interface {
	securityBackend
	ingestionBackend

	// Domain operations
	CreateDomain(input CreateDomainInput) (*Domain, error)
	DeleteDomain(name string) (*Domain, error)
	DeleteDomainNow(name string) error
	DescribeDomain(name string) (*Domain, error)
	DescribeDomains(names []string) ([]*Domain, error)
	ListDomainNames() []string
	UpdateDomainConfig(name string, input UpdateDomainConfigInput) (*Domain, error)
	PreviewDomainConfig(name string, input UpdateDomainConfigInput) (*Domain, error)
	GetDomainHealth(domainName string) (map[string]any, error)
	GetDomainNodes(domainName string) ([]map[string]any, error)
	GetChangeProgress(domainName string) (map[string]any, error)
	GetDryRunProgress(domainName string) (*DryRunStatus, error)

	// Tag operations
	ListTags(domainARN string) (map[string]string, error)
	AddTags(domainARN string, kv map[string]string) error
	RemoveTags(domainARN string, keys []string) error

	// Inbound cross-cluster connection operations
	AcceptInboundConnection(connectionID string) (*InboundConnection, error)
	RejectInboundConnection(connectionID string) (*InboundConnection, error)
	DeleteInboundConnection(connectionID string) (*InboundConnection, error)
	DescribeInboundConnections(
		connectionIDs []string, nextToken string, maxResults int,
	) page.Page[*InboundConnection]

	// Outbound cross-cluster connection operations
	CreateOutboundConnection(
		connectionAlias, connectionMode string,
		localDomainInfo, remoteDomainInfo DomainInformation,
		skipUnavailable, endpoint string,
	) (*OutboundConnection, error)
	DescribeOutboundConnections(
		connectionIDs []string, nextToken string, maxResults int,
	) page.Page[*OutboundConnection]
	DeleteOutboundConnection(connectionID string) (*OutboundConnection, error)

	// Data source operations
	AddDataSource(domainName, name, description string, dataSourceType jsontext.Value) (string, error)
	GetDataSource(domainName, name string) (*DataSource, error)
	ListDataSources(domainName string) ([]*DataSource, error)
	UpdateDataSource(domainName, name, description string, dataSourceType jsontext.Value, status string) error
	DeleteDataSource(domainName, name string) error

	// Direct-query data source operations
	AddDirectQueryDataSource(
		name, description string,
		dataSourceType jsontext.Value,
		openSearchArns []string,
		dataSourceAccessPolicy ...string,
	) (string, error)
	ListDirectQueryDataSources() []*DirectQueryDataSource
	GetDirectQueryDataSource(name string) (*DirectQueryDataSource, error)
	UpdateDirectQueryDataSource(
		name, description string,
		dataSourceType jsontext.Value,
		openSearchArns []string,
		dataSourceAccessPolicy string,
	) (*DirectQueryDataSource, error)
	DeleteDirectQueryDataSource(name string) error

	// Package operations
	AssociatePackage(packageID, domainName string) (*DomainPackageDetails, error)
	AssociatePackages(domainName string, packageIDs []string) ([]DomainPackageDetails, error)
	DissociatePackage(packageID, domainName string) (*DomainPackageDetails, error)
	DissociatePackages(domainName string, packageIDs []string) ([]DomainPackageDetails, error)
	CreatePackage(
		name, pkgType, description string,
		source *PackageSource,
		encryptionOpts *PackageEncryptionOptions,
	) (*Package, error)
	DeletePackage(packageID string) (*Package, error)
	DescribePackages(
		filters map[string][]string, nextToken string, maxResults int,
	) (page.Page[*Package], error)
	GetPackageVersionHistory(packageID string) ([]*PackageVersionHistory, error)
	UpdatePackage(packageID, description string) (*Package, error)
	UpdatePackageScope(packageID, operation string, domainNames []string) (*Package, error)
	ListPackagesForDomain(domainName string) []*Package
	ListDomainsForPackage(packageID string) []string

	// VPC endpoint operations
	AuthorizeVpcEndpointAccess(domainName, account, service string) (*AuthorizedPrincipal, error)
	CreateVpcEndpoint(domainArn string, vpcOptions map[string]any) (*VpcEndpoint, error)
	DescribeVpcEndpoints(ids []string) ([]*VpcEndpoint, []map[string]any)
	UpdateVpcEndpoint(id string, vpcOptions map[string]any) (*VpcEndpoint, error)
	DeleteVpcEndpoint(id string) (*VpcEndpoint, error)
	ListVpcEndpoints() []*VpcEndpoint
	ListVpcEndpointsForDomain(domainArn string) []*VpcEndpoint
	RevokeVpcEndpointAccess(domainName, account string) error
	ListVpcEndpointAccess(domainName string) ([]AuthorizedPrincipal, error)

	// Config/software operations
	CancelDomainConfigChange(domainName string, dryRun bool) ([]string, bool, error)
	CancelServiceSoftwareUpdate(domainName string) (*ServiceSoftwareOptions, error)
	StartServiceSoftwareUpdate(domainName, scheduleAt string) (*ServiceSoftwareOptions, error)
	RollbackServiceSoftwareUpdate(domainName string) (*RollbackServiceSoftwareOptions, error)

	// Data source attachment operations (OpenSearch application <-> real
	// domain/serverless-collection data source)
	AttachDataSource(
		applicationID, dataSourceArn string,
		workspaceConfig *WorkspaceConfigInput, workspaceID string,
	) (*DataSourceAttachment, error)
	DetachDataSource(applicationID, dataSourceArn string) (*DataSourceAttachment, error)
	DescribeDataSourceAttachment(applicationID, dataSourceArn string) (*DataSourceAttachment, error)
	ListDataSourceAttachments(
		applicationID, nextToken string, maxResults int,
	) (page.Page[*DataSourceAttachment], error)

	// Capability operations
	RegisterCapability(applicationID, capabilityName string) (*Capability, error)
	DeregisterCapability(applicationID, capabilityName string) error
	GetCapability(applicationID, capabilityName string) (*Capability, error)

	// Insight operations (no analytics engine backs this emulator -- see
	// insights.go)
	ValidateInsightEntity(entityType, entityValue string) error

	// Migration operations
	StartMigration(
		applicationID, sourceArn string,
		workspace *MigrationWorkspaceInput, exportOptions *ExportOptionsInput, conflictResolution string,
	) (*Migration, error)
	GetMigration(migrationID string) (*Migration, error)
	ListMigrations(
		applicationID, statusFilter, nextToken string, maxResults int,
	) (page.Page[*Migration], error)

	// Application operations
	CreateApplication(
		name string, appConfigs []AppConfig, dataSources []AppDataSource, tagMap map[string]string,
		kmsKeyArn ...string,
	) (*Application, error)
	GetApplication(id string) (*Application, error)
	ListApplications(statuses []string, nextToken string, maxResults int) page.Page[*Application]
	UpdateApplication(id string, appConfigs []AppConfig, dataSources []AppDataSource) (*Application, error)
	DeleteApplication(id string) error
	GetDefaultApplicationSetting() string
	PutDefaultApplicationSetting(applicationArn string, setAsDefault bool) (string, error)

	// Scheduled actions
	ListScheduledActions(domainName string) []*ScheduledAction
	UpdateScheduledAction(
		domainName, actionID, actionType, scheduleAt string,
		desiredStartTime int64,
	) (*ScheduledAction, error)

	// Reserved instances
	DescribeReservedInstanceOfferings(offeringID string) []*ReservedInstanceOffering
	DescribeReservedInstances(reservationID string) []*ReservedInstance
	PurchaseReservedInstanceOffering(offeringID, name string, count int) (*ReservedInstance, error)

	// Domain maintenance
	StartDomainMaintenance(domainName, action, nodeID string) (*DomainMaintenance, error)
	GetDomainMaintenanceStatus(domainName, maintenanceID string) (*DomainMaintenance, error)
	ListDomainMaintenances(
		domainName, action, status, nextToken string, maxResults int,
	) (page.Page[*DomainMaintenance], error)

	// Index operations
	CreateIndex(
		domainName, indexName string, mappings, settings, aliases map[string]any, indexSchema any,
	) (*DomainIndex, error)
	DeleteIndex(domainName, indexName string) (*DomainIndex, error)
	GetIndex(domainName, indexName string) (*DomainIndex, error)
	UpdateIndex(domainName, indexName string, mappings, settings map[string]any, indexSchema any) (*DomainIndex, error)

	// Document operations (real per-index document storage + bounded search)
	IndexDocument(domainName, indexName, docID string, doc map[string]any) (string, bool, DocumentMeta, error)
	CreateDocument(domainName, indexName, docID string, doc map[string]any) (string, DocumentMeta, error)
	UpdateDocument(
		domainName, indexName, docID string, doc map[string]any, docAsUpsert bool,
	) (bool, DocumentMeta, error)
	GetDocument(domainName, indexName, docID string) (map[string]any, DocumentMeta, error)
	DeleteDocument(domainName, indexName, docID string) (DocumentMeta, error)
	BulkDeleteDocument(domainName, indexName, docID string) (bool, DocumentMeta, error)
	CountDocuments(domainName, indexName string) (int, error)
	DomainDocumentCount(domainName string) int
	SearchIndex(domainName, indexName string, query map[string]any, size int) (*SearchResult, error)

	// Upgrade operations
	UpgradeDomain(domainName, upgradeName string) error
	UpgradeDomainCloned(domainName, target string, retentionHours *int32) (string, error)
	UpdateClone(domainName string, req *clonedupgrade.Request) (*CloneUpdateResult, error)
	CheckUpgradeDomain(domainName, target string) error
	GetUpgradeHistory(domainName string) ([]*UpgradeHistory, error)
	GetUpgradeStatus(domainName string) (upgradeName, upgradeStatus, upgradeStep string, err error)

	// Auto-tune operations
	SetAutoTune(domainName, desiredState string, schedules []AutoTuneMaintenanceSchedule) error
	GetAutoTune(domainName string) ([]*AutoTune, error)

	// Instance type limits
	DescribeInstanceTypeLimits(instanceType, engineVersion string) (*InstanceTypeLimits, error)

	// Instance type details and compatible versions
	ListInstanceTypeDetails(engineVersion, instanceType string) []map[string]any
	GetCompatibleVersions(domainName string) []map[string]any

	// Engine-type filtered list
	ListDomainNamesByEngine(engineType string) []string

	// ListDomainEntriesFiltered returns name+engine version under a single lock.
	ListDomainEntriesFiltered(engineType string) []DomainEntry

	// Serverless collection operations
	CreateServerlessCollection(
		name, collectionType, description, kmsKeyArn, collectionGroupName string,
		tags map[string]string, st CollectionSettings,
	) (*ServerlessCollection, error)
	BatchGetServerlessCollections(ids, names []string) []*ServerlessCollection
	DeleteServerlessCollection(id string) (*ServerlessCollection, error)
	UpdateServerlessCollection(id, description string, st CollectionSettings) (*ServerlessCollection, error)

	// Serverless resource tagging (collections only; see serverless.go's
	// findServerlessCollectionByARNLocked)
	ListServerlessResourceTags(resourceArn string) (map[string]string, error)
	TagServerlessResource(resourceArn string, tagMap map[string]string) error
	UntagServerlessResource(resourceArn string, tagKeys []string) error

	// Serverless access policy operations
	CreateServerlessAccessPolicy(policyType, name, description, policy string) (*ServerlessAccessPolicy, error)
	GetServerlessAccessPolicy(policyType, name string) (*ServerlessAccessPolicy, error)
	ListServerlessAccessPolicies(policyType string) []*ServerlessAccessPolicy
	UpdateServerlessAccessPolicy(
		policyType, name, description, policy, policyVersion string,
	) (*ServerlessAccessPolicy, error)
	DeleteServerlessAccessPolicy(policyType, name string) error

	// Serverless security config operations
	CreateServerlessSecurityConfig(
		configType, description string,
		samlOptions *ServerlessSAMLOptions,
	) (*ServerlessSecurityConfig, error)
	GetServerlessSecurityConfig(id string) (*ServerlessSecurityConfig, error)
	ListServerlessSecurityConfigs(configType string) []*ServerlessSecurityConfig
	UpdateServerlessSecurityConfig(
		id, description, configVersion string,
		samlOptions *ServerlessSAMLOptions,
	) (*ServerlessSecurityConfig, error)
	DeleteServerlessSecurityConfig(id string) error

	// Serverless encryption policy operations
	CreateServerlessEncryptionPolicy(policyType, name, description, policy string) (*ServerlessEncryptionPolicy, error)
	GetServerlessEncryptionPolicy(policyType, name string) (*ServerlessEncryptionPolicy, error)
	ListServerlessEncryptionPolicies(policyType string) []*ServerlessEncryptionPolicy
	UpdateServerlessEncryptionPolicy(
		policyType, name, description, policy, policyVersion string,
	) (*ServerlessEncryptionPolicy, error)
	DeleteServerlessEncryptionPolicy(policyType, name string) error

	// Serverless network policy operations
	CreateServerlessNetworkPolicy(policyType, name, description, policy string) (*ServerlessNetworkPolicy, error)
	ListServerlessNetworkPolicies(policyType string) []*ServerlessNetworkPolicy
	DeleteServerlessNetworkPolicy(policyType, name string) error

	// Serverless lifecycle (retention) policy operations
	CreateServerlessLifecyclePolicy(policyType, name, description, policy string) (*ServerlessLifecyclePolicy, error)
	UpdateServerlessLifecyclePolicy(
		policyType, name, description, policy, policyVersion string,
	) (*ServerlessLifecyclePolicy, error)
	DeleteServerlessLifecyclePolicy(policyType, name string) error
	ListServerlessLifecyclePolicies(policyType string, resources []string) []*ServerlessLifecyclePolicy
	BatchGetServerlessLifecyclePolicies(
		identifiers []serverlessLifecyclePolicyIdentifier,
	) ([]*ServerlessLifecyclePolicy, []ServerlessLifecyclePolicyError)
	BatchGetServerlessEffectiveLifecyclePolicies(
		identifiers []serverlessLifecyclePolicyIdentifier,
	) ([]ServerlessEffectiveLifecyclePolicyResult, []ServerlessEffectiveLifecyclePolicyErr)

	// Serverless collection group operations
	CreateServerlessCollectionGroup(
		name, standbyReplicas, description, generation string,
		capacityLimits *CollectionGroupCapacityLimits,
		tagMap map[string]string,
	) (*ServerlessCollectionGroup, error)
	UpdateServerlessCollectionGroup(
		id, description string, capacityLimits *CollectionGroupCapacityLimits,
	) (*ServerlessCollectionGroup, error)
	DeleteServerlessCollectionGroup(id string) error
	ListServerlessCollectionGroups() []*ServerlessCollectionGroup
	BatchGetServerlessCollectionGroups(
		ids, names []string,
	) ([]*ServerlessCollectionGroup, []ServerlessCollectionGroupError)

	// Serverless VPC endpoint batch-read (resolved against the AOSS-native
	// store first, then the classic-domain one, vpc_endpoints.go)
	BatchGetServerlessVpcEndpoints(ids []string) ([]ServerlessVpcEndpointResult, []ServerlessVpcEndpointError)

	// Serverless VPC endpoint operations (AOSS-native)
	CreateServerlessVpcEndpoint(
		name, vpcID string, subnetIDs, securityGroupIDs []string,
	) (*ServerlessVpcEndpoint, error)
	UpdateServerlessVpcEndpoint(
		id string,
		addSubnetIDs, removeSubnetIDs, addSecurityGroupIDs, removeSecurityGroupIDs []string,
	) (*ServerlessVpcEndpoint, error)
	DeleteServerlessVpcEndpoint(id string) (*ServerlessVpcEndpoint, error)
	ListServerlessVpcEndpoints(statusFilter string) []*ServerlessVpcEndpoint

	// Serverless index operations (a collection's document-plane index CRUD)
	CreateServerlessIndex(collectionID, indexName string, indexSchema map[string]any) (*ServerlessIndex, error)
	GetServerlessIndex(collectionID, indexName string) (*ServerlessIndex, error)
	UpdateServerlessIndex(collectionID, indexName string, indexSchema map[string]any) (*ServerlessIndex, error)
	DeleteServerlessIndex(collectionID, indexName string) error

	// Serverless collection-group membership count
	CountServerlessCollectionsInGroup(groupName string) int

	// Serverless account settings and policy stats
	GetServerlessAccountSettings() ServerlessCapacityLimits
	UpdateServerlessAccountSettings(capacityLimits ServerlessCapacityLimits) (ServerlessCapacityLimits, error)
	GetServerlessPoliciesStats() ServerlessPoliciesStats

	// Lifecycle
	Reset()
	Region() string
	AccountID() string
	Snapshot(ctx context.Context) []byte
	Restore(ctx context.Context, data []byte) error
}

// compile-time assertion that InMemoryBackend satisfies StorageBackend.
var _ StorageBackend = (*InMemoryBackend)(nil)

// securityBackend is the fine-grained access control surface of a backend.
type securityBackend interface {
	AuthenticateInternalUser(domain, user, pass string) (SecurityPrincipal, bool)
	AnonymousAuthActive(aso *AdvancedSecurityOptions) bool
	EffectivePerms(domain string, p SecurityPrincipal) EffectivePerms
	SecurityTenantAccess(domain string, perms EffectivePerms) map[string]bool
	ChangeOwnPassword(domain, user, current, next string) *SecError
	SecurityList(domain string, kind securityKind) (map[string]any, *SecError)
	SecurityGet(domain string, kind securityKind, name string) (any, *SecError)
	SecurityPut(domain string, kind securityKind, name string, body []byte) (bool, *SecError)
	SecurityDelete(domain string, kind securityKind, name string) *SecError
	SecurityPatch(domain string, kind securityKind, name string, ops []patchOp) *SecError
}

type ingestionBackend interface {
	CreateIngestionJob(ctx context.Context, scope string, spec *IngestionSpec) (IngestionJobView, error)
	GetIngestionJob(scope, scopeID, id string) (IngestionJobView, error)
	ListIngestionJobs(scope, scopeID, token string, maxResults *int32) ([]IngestionJobView, string, error)
	CancelIngestionJob(scope, scopeID, id string) (IngestionJobView, error)
	CreateIngestionStream(ctx context.Context, scope string, spec *IngestionSpec) (IngestionStreamView, error)
	GetIngestionStream(scope, scopeID, id string) (IngestionStreamView, error)
	ListIngestionStreams(scope, scopeID, token string, maxResults *int32) ([]IngestionStreamView, string, error)
	DeleteIngestionStream(scope, scopeID, id string) (IngestionStreamView, error)
}
