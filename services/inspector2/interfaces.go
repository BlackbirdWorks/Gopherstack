package inspector2

import (
	"context"

	"github.com/blackbirdworks/gopherstack/pkgs/page"
)

// StorageBackend is the interface for Inspector2 storage operations.
type StorageBackend interface {
	Enable(resourceTypes []string) error
	Disable(resourceTypes []string) error
	IsEnabled() bool
	GetStatus() *AccountStatusResponse
	EnableAccounts(accountIDs, resourceTypes []string) AccountOutcome
	DisableAccounts(accountIDs, resourceTypes []string) AccountOutcome
	GetAccountStatuses(accountIDs []string) StatusLookup

	CreateFilter(
		name, action, description, reason string,
		criteria map[string]any,
		tags map[string]string,
	) (*Filter, error)
	UpdateFilter(arn, name, action, description, reason string, criteria map[string]any) (*Filter, error)
	DeleteFilter(arn string) error
	ListFilters(arns []string, action string, maxResults int, nextToken string) ([]*Filter, string, error)

	ListFindings(
		maxResults int32, nextToken string, filterCriteria map[string]any, sortField, sortOrder string,
	) ([]*Finding, string, error)
	SeedFinding(f Finding) (*Finding, error)
	FindingSeverityCounts() map[string]int64
	AddFinding(findingType, severityLabel, status, title, description string, resources []FindingResource) string

	GetConfiguration(accountID string) (*Configuration, error)
	UpdateConfiguration(
		accountID, ec2ScanMode, ecrRescanDuration string,
		resetEc2ToInherit, resetEcrToInherit bool,
	) error

	TagResource(resourceARN string, tags map[string]string) error
	UntagResource(resourceARN string, tagKeys []string) error
	ListTagsForResource(resourceARN string) (map[string]string, error)

	// Member operations
	AssociateMember(accountID string) error
	DisassociateMember(accountID string) error
	GetMember(accountID string) (*Member, error)
	ListMembers(onlyAssociated bool) ([]*Member, error)

	// Delegated admin operations
	EnableDelegatedAdminAccount(accountID string) error
	DisableDelegatedAdminAccount(accountID string) error
	GetDelegatedAdminAccount() (*DelegatedAdminAccount, error)
	ListDelegatedAdminAccounts() ([]*DelegatedAdminAccount, error)

	// Organization configuration
	DescribeOrganizationConfiguration() OrgConfiguration
	UpdateOrganizationConfiguration(cfg OrgConfiguration) error

	// EC2 deep inspection
	GetEc2DeepInspectionConfiguration() Ec2DeepInspectionConfig
	UpdateEc2DeepInspectionConfiguration(paths []string, activate *bool) error
	UpdateOrgEc2DeepInspectionConfiguration(paths []string) error
	BatchGetMemberEc2DeepInspectionStatus(accountIDs []string) []*MemberEc2DeepInspectionStatus
	BatchUpdateMemberEc2DeepInspectionStatus(updates []*MemberEc2DeepInspectionStatus) []*MemberEc2DeepInspectionStatus

	// Encryption key operations
	GetEncryptionKey(resourceType, scanType string) (*EncryptionKey, error)
	ResetEncryptionKey(resourceType, scanType string) error
	UpdateEncryptionKey(kmsKeyID, resourceType, scanType string) error

	// CIS scan configuration
	CreateCisScanConfiguration(
		name, securityLevel string,
		schedule map[string]any,
		targets map[string]any,
		tags map[string]string,
	) (*CisScanConfiguration, error)
	DeleteCisScanConfiguration(configARN string) error
	UpdateCisScanConfiguration(
		configARN, name, securityLevel string,
		schedule map[string]any,
		targets map[string]any,
	) (*CisScanConfiguration, error)
	ListCisScanConfigurations() ([]*CisScanConfiguration, error)

	// CIS session operations
	StartCisSession(scanJobID, sessionToken string) (*CisSession, error)
	StopCisSession(scanJobID string) error
	SendCisSessionHealth(scanJobID string) error
	SendCisSessionTelemetry(scanJobID string, messages []map[string]any) error
	GetCisScanReport(scanJobID string) (map[string]any, error)
	GetCisScanResultDetails(scanJobID, accountID, targetResourceID string) (map[string]any, error)
	ListCisScans() ([]map[string]any, error)
	ListCisScanResultsAggregatedByChecks(scanJobID string) ([]map[string]any, error)
	ListCisScanResultsAggregatedByTargetResource(scanJobID string) ([]map[string]any, error)

	// Code security integration
	CreateCodeSecurityIntegration(
		name, integType string,
		tags map[string]string,
		details map[string]any,
	) (*CodeSecurityIntegration, error)
	DeleteCodeSecurityIntegration(integrationARN string) error
	GetCodeSecurityIntegration(integrationARN string) (*CodeSecurityIntegration, error)
	UpdateCodeSecurityIntegration(integrationARN string, details map[string]any) (*CodeSecurityIntegration, error)
	ListCodeSecurityIntegrations() ([]*CodeSecurityIntegration, error)

	// Code security scan configuration
	CreateCodeSecurityScanConfiguration(
		name, level string,
		ruleSetCategories []string,
		continuousIntegrationScanConfig map[string]any,
		periodicConfig map[string]any,
		scopeSettings map[string]any,
		tags map[string]string,
	) (*CodeSecurityScanConfiguration, error)
	DeleteCodeSecurityScanConfiguration(scanConfigARN string) error
	GetCodeSecurityScanConfiguration(scanConfigARN string) (*CodeSecurityScanConfiguration, error)
	UpdateCodeSecurityScanConfiguration(
		scanConfigARN string,
		ruleSetCategories []string,
		continuousIntegrationScanConfig map[string]any,
		periodicConfig map[string]any,
	) (*CodeSecurityScanConfiguration, error)
	ListCodeSecurityScanConfigurations() ([]*CodeSecurityScanConfiguration, error)
	BatchAssociateCodeSecurityScanConfiguration(scanConfigARN string, resources []string) ([]map[string]any, error)
	BatchDisassociateCodeSecurityScanConfiguration(scanConfigARN string, resources []string) ([]map[string]any, error)
	ListCodeSecurityScanConfigurationAssociations(
		scanConfigARN string,
	) ([]*CodeSecurityScanConfigurationAssociation, error)
	StartCodeSecurityScan(projectID string) (map[string]any, error)
	GetCodeSecurityScan(scanID, projectID string) (map[string]any, error)
	StartOnDemandScan(resourceType, resourceID string) (string, error)
	GetOnDemandScanStatus(resourceType, resourceID, scanID string) (OnDemandScan, error)
	ListOnDemandScans(resourceType, resourceID, nextToken string, maxResults int) (page.Page[OnDemandScan], error)

	// Findings report
	CreateFindingsReport(destination, filterCriteria map[string]any, reportFormat string) (*FindingsReport, error)
	CancelFindingsReport(reportID string) error
	GetFindingsReportStatus(reportID string) (*FindingsReport, error)

	// SBOM export
	CreateSbomExport(destination, filterCriteria map[string]any, format string) (*SbomExport, error)
	CancelSbomExport(reportID string) error
	GetSbomExport(reportID string) (*SbomExport, error)

	// Coverage
	ListCoverage(filters map[string]any, maxResults int32, nextToken string) ([]*CoverageEntry, string, error)
	ListCoverageStatistics(filters map[string]any, groupBy string) (map[string]any, error)
	SeedCoverage(e CoverageEntry) (*CoverageEntry, error)

	// Finding aggregations / usage
	ListFindingAggregations(aggregationType string, filters map[string]any) (map[string]any, error)
	ListFindingAggregationsForAccounts(
		aggregationType string, filters map[string]any, accountIDs []stringFilter,
	) (map[string]any, error)
	ListUsageTotals(accountIDs []string) ([]map[string]any, error)
	ListAccountPermissions(service string) ([]*AccountPermission, error)
	SearchVulnerabilities(filterCriteria map[string]any, nextToken string) ([]*Vulnerability, string, error)
	SeedVulnerability(v Vulnerability) (*Vulnerability, error)

	// Connectors
	CreateConnector(
		name, description, provider string,
		tags map[string]string,
		awsConfigConnectorArn string,
		azureRegions []string,
		autoInstallVMScanner *bool,
		scopeConfig *ConnectorScopeConfiguration,
	) (*Connector, error)
	UpdateConnector(
		connectorArn string,
		description *string,
		azureRegions []string,
		autoInstallVMScanner *bool,
		scopeConfig *ConnectorScopeConfiguration,
	) (*Connector, error)
	DeleteConnector(connectorArn string) error
	ListConnectors(
		providers, connectorArns, awsConfigConnectorArns []string,
		maxResults int32,
		nextToken string,
	) ([]*Connector, string, error)
	ListConnectorScanConfigurations(
		awsConfigConnectorArns []string,
		maxResults int32,
		nextToken string,
	) ([]*ConnectorScanConfigurationItem, string, error)
	UpdateConnectorScanConfiguration(
		awsConfigConnectorArn string,
		containerImageScanning *ConnectorContainerImageScanConfig,
	) error

	// Batch / misc
	BatchGetCodeSnippet(findingARNs []string) (map[string]any, error)
	BatchGetFindingDetails(findingARNs []string) (map[string]any, error)
	BatchGetFreeTrialInfo(accountIDs []string) (map[string]any, error)
	GetClustersForImage(resourceID string) (map[string]any, error)
	SeedCodeSnippet(findingARN string, lines []CodeLine, fixes []SuggestedFix) error

	AccountID() string
	Region() string
	Reset()
	Snapshot(ctx context.Context) []byte
	Restore(ctx context.Context, data []byte) error
}

var _ StorageBackend = (*InMemoryBackend)(nil)
