package workspaces

import (
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/idempotency"
	"github.com/blackbirdworks/gopherstack/pkgs/lockmetrics"
	"github.com/blackbirdworks/gopherstack/pkgs/store"
)

// storedWorkspace holds a workspace with all persisted fields.
type storedWorkspace struct {
	Properties                  *WorkspaceProperties     `json:"properties,omitempty"`
	Tags                        map[string]string        `json:"tags"`
	DataReplicationSettings     *DataReplicationSettings `json:"dataReplicationSettings,omitempty"`
	VolumeEncryptionKey         string                   `json:"volumeEncryptionKey,omitempty"`
	State                       string                   `json:"state"`
	DataReplication             string                   `json:"dataReplication,omitempty"`
	WorkspaceID                 string                   `json:"workspaceId"`
	WorkspaceName               string                   `json:"workspaceName,omitempty"`
	DirectoryID                 string                   `json:"directoryId"`
	UserName                    string                   `json:"userName"`
	IPAddress                   string                   `json:"ipAddress,omitempty"`
	BundleID                    string                   `json:"bundleId"`
	PrimaryWorkspaceID          string                   `json:"primaryWorkspaceId,omitempty"`
	ComputerName                string                   `json:"computerName"`
	SubnetID                    string                   `json:"subnetId"`
	Region                      string                   `json:"region"`
	ErrorCode                   string                   `json:"errorCode"`
	ErrorMessage                string                   `json:"errorMessage"`
	pendingUntil                time.Time
	StandbyWorkspacesProperties []StandbyWorkspaceProperties `json:"standbyWorkspacesProperties,omitempty"`
	RelatedWorkspaces           []RelatedWorkspace           `json:"relatedWorkspaces,omitempty"`
	ModificationStates          []ModificationState          `json:"modificationStates,omitempty"`
	UserVolumeEncryptionEnabled bool                         `json:"userVolumeEncryptionEnabled"`
	RootVolumeEncryptionEnabled bool                         `json:"rootVolumeEncryptionEnabled"`
}

// InMemoryBackend implements StorageBackend using in-memory maps.
//
// Phase 3.3: every map[string]*T resource field is a *store.Table[T]
// registered on b.registry (see store_setup.go); registry.SnapshotAll /
// RestoreAll / ResetAll now drive Reset/Snapshot/Restore below (see
// persistence.go) instead of per-map hand-written boilerplate. tags,
// directoryIpGroups, imagePermissions, clientProperties, and appAssociations
// are left as plain maps -- their values are not *T (a map, a scalar, or a
// set), so there is no identity for store.Table to key on; see the field
// comments below and persistence.go's doc comment for which of these were
// persisted before this refactor and remain so.
type InMemoryBackend struct {
	applications        *store.Table[storedApplication]
	images              *store.Table[storedImage]
	workspaces          *store.Table[storedWorkspace]
	ipGroups            *store.Table[storedIpGroup]
	connAliases         *store.Table[storedConnAlias]
	customBundles       *store.Table[storedCustomBundle]
	accountLinks        *store.Table[storedAccountLink]
	pools               *store.Table[storedPool]
	poolSessions        *store.Table[storedPoolSession]
	connectAddIns       *store.Table[storedConnectAddIn]
	agenticContexts     *store.Table[storedAgenticContext]
	enforcedPolicies    *store.Table[storedEnforcedPolicy]
	agenticPersonas     *store.Table[storedPersona]
	agenticWorkspaces   *store.Table[storedAgenticWorkspace]
	agenticAccount      *store.Table[storedAgenticAccount]
	registry            *store.Registry
	clientBranding      *store.Table[storedClientBranding]
	imagePermissions    map[string]map[string]bool
	dirSettings         *store.Table[storedDirSettings]
	tags                map[string]map[string]string
	directoryIpGroups   map[string]map[string]struct{} //nolint:revive,staticcheck // existing issue.
	mu                  *lockmetrics.RWMutex
	clientProperties    map[string]storedClientProps
	appAssociations     map[string]map[string]*storedAppAssociation
	idem                *idempotency.Memo
	clock               func() time.Time
	dirRegisteringUntil map[string]time.Time
	// appConfig is service.AppContext.Config, captured for lazy sibling-service
	// lookup (the Directory Service backend) -- see cross_service.go.
	appConfig            any
	accountConfig        storedAccountConfig
	region               string
	accountID            string
	accountModifications []AccountModification
	lifecycleDelay       time.Duration
	counter              int
}

// ---------------------------------------------------------------------------
// IP Groups
// ---------------------------------------------------------------------------

type ipRuleItem struct {
	IpRule   string `json:"ipRule"` //nolint:revive,staticcheck // existing issue.
	RuleDesc string `json:"ruleDesc"`
}

type storedIpGroup struct { //nolint:revive,staticcheck // existing issue.
	Tags      map[string]string `json:"tags"`
	GroupID   string            `json:"groupId"`
	GroupName string            `json:"groupName"`
	GroupDesc string            `json:"groupDesc"`
	UserRules []ipRuleItem      `json:"userRules"`
}

// ---------------------------------------------------------------------------
// Connection Aliases
// ---------------------------------------------------------------------------

type connAliasPermission struct {
	AccountID        string `json:"accountId"`
	AllowAssociation bool   `json:"allowAssociation"`
}

type storedConnAlias struct {
	Tags                 map[string]string     `json:"tags"`
	AliasID              string                `json:"aliasId"`
	ConnectionString     string                `json:"connectionString"`
	State                string                `json:"state"`
	OwnerAccountID       string                `json:"ownerAccountId"`
	AssociatedResource   string                `json:"associatedResource"`
	ConnectionIdentifier string                `json:"connectionIdentifier"`
	SharedAccounts       []connAliasPermission `json:"sharedAccounts"`
}

// ---------------------------------------------------------------------------
// Bundles
// ---------------------------------------------------------------------------

type storedCustomBundle struct {
	CreatedAt      time.Time         `json:"createdAt,omitzero"`
	UpdatedAt      time.Time         `json:"updatedAt,omitzero"`
	Tags           map[string]string `json:"tags"`
	BundleID       string            `json:"bundleId"`
	Name           string            `json:"name"`
	Description    string            `json:"description"`
	ImageID        string            `json:"imageId"`
	ComputeType    string            `json:"computeType"`
	UserStorageGiB int32             `json:"userStorageGiB"`
	RootStorageGiB int32             `json:"rootStorageGiB"`
}

// ---------------------------------------------------------------------------
// Images
// ---------------------------------------------------------------------------

// ImageSource models the ImageSourceIdentifier tagged union
// (workspaces@v1.73.1 types.go:739-770): exactly one field is populated,
// mirroring whichever member the caller supplied on
// ImportCustomWorkspaceImage.
type ImageSource struct {
	Ec2ImageID           string `json:"ec2ImageId,omitempty"`
	Ec2ImportTaskID      string `json:"ec2ImportTaskId,omitempty"`
	ImageBuildVersionArn string `json:"imageBuildVersionArn,omitempty"`
}

type storedImage struct {
	Created     time.Time         `json:"created"`
	Tags        map[string]string `json:"tags"`
	ImageSource *ImageSource      `json:"imageSource,omitempty"`

	ImageID                        string `json:"imageId"`
	Name                           string `json:"name"`
	Description                    string `json:"description"`
	State                          string `json:"state"`
	SourceImageID                  string `json:"sourceImageId"`
	ComputeType                    string `json:"computeType,omitempty"`
	InfrastructureConfigurationArn string `json:"infrastructureConfigurationArn,omitempty"`
	OsVersion                      string `json:"osVersion,omitempty"`
	Platform                       string `json:"platform,omitempty"`
	Protocol                       string `json:"protocol,omitempty"`
	IngestionProcess               string `json:"ingestionProcess,omitempty"`
}

// ---------------------------------------------------------------------------
// Pools
// ---------------------------------------------------------------------------

type storedPool struct {
	ApplicationSettings *PoolApplicationSettings `json:"applicationSettings,omitempty"`
	TimeoutSettings     *PoolTimeoutSettings     `json:"timeoutSettings,omitempty"`
	CreatedAt           time.Time                `json:"createdAt"`
	Tags                map[string]string        `json:"tags"`
	PoolID              string                   `json:"poolId"`
	PoolArn             string                   `json:"poolArn"`
	PoolName            string                   `json:"poolName"`
	BundleID            string                   `json:"bundleId"`
	DirectoryID         string                   `json:"directoryId"`
	Description         string                   `json:"description"`
	State               string                   `json:"state"`
	RunningMode         string                   `json:"runningMode"`
	DesiredUserSessions int32                    `json:"desiredUserSessions"`
}

type storedPoolSession struct {
	SessionID string `json:"sessionId"`
	PoolID    string `json:"poolId"`
	UserID    string `json:"userId"`
}

// ---------------------------------------------------------------------------
// Connect Client Add-Ins
// ---------------------------------------------------------------------------

type storedConnectAddIn struct {
	AddInID    string `json:"addInId"`
	Name       string `json:"name"`
	ResourceID string `json:"resourceId"`
	URL        string `json:"url"`
}

// ---------------------------------------------------------------------------
// Client Branding / Client Properties
// ---------------------------------------------------------------------------

type storedClientBranding struct {
	Platforms  map[string]map[string]any `json:"platforms"`
	ResourceID string                    `json:"resourceId"`
}

// storedClientProps mirrors aws-sdk-go-v2/service/workspaces@v1.73.1
// types.ClientProperties (types/types.go:263). ClientExperiencePolicy is a
// bare *string in the SDK -- no @enum trait, no generated Go enum type like
// LogUploadEnabled/ReconnectEnabled have -- so any value is accepted here.
type storedClientProps struct {
	ClientExperiencePolicy string `json:"clientExperiencePolicy,omitempty"`
	LogUploadEnabled       string `json:"logUploadEnabled,omitempty"`
	ReconnectEnabled       string `json:"reconnectEnabled"`
}

// ---------------------------------------------------------------------------
// Account Links
// ---------------------------------------------------------------------------

type storedAccountLink struct {
	LinkID          string `json:"linkId"`
	Status          string `json:"status"`
	SourceAccountID string `json:"sourceAccountId"`
	TargetAccountID string `json:"targetAccountId"`
}

// ---------------------------------------------------------------------------
// Account
// ---------------------------------------------------------------------------

type storedAccountConfig struct {
	DedicatedTenancySupport string `json:"dedicatedTenancySupport"`
	ManagementCidrRange     string `json:"managementCidrRange"`
}

// ---------------------------------------------------------------------------
// Applications
// ---------------------------------------------------------------------------

type storedApplication struct {
	AppID string `json:"appId"`
	Name  string `json:"name"`
	Owner string `json:"owner"`
	State string `json:"state"`
}

// storedAppAssociation tracks a workspace<->application association.
// appAssociations is ephemeral (not part of backendSnapshot), so this
// carries no json tags -- see persistence.go.
type storedAppAssociation struct {
	CreatedAt       time.Time
	LastUpdatedTime time.Time
	State           string
}

// ---------------------------------------------------------------------------
// Directories
// ---------------------------------------------------------------------------

type storedDirSettings struct {
	Properties  map[string]string `json:"properties"`
	DirectoryID string            `json:"directoryId"`
}
