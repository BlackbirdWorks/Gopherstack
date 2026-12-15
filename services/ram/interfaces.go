package ram

import "context"

// StorageBackend defines the interface for the AWS RAM in-memory backend.
// All mutating methods must be safe for concurrent use.
type StorageBackend interface {
	// Resource share operations
	CreateResourceShare(
		name string,
		allowExternalPrincipals bool,
		tags map[string]string,
		principals, resourceARNs []string,
	) (*ResourceShare, error)
	GetResourceShare(shareARN string) (*ResourceShare, error)
	ConfigureResourceShare(shareARN string, retain *bool, sources []string) error
	AssociateResourceShareSources(shareARN string, sources []string) error
	DisassociateResourceShareSources(shareARN string, sources []string) error
	ListSourceAssociations(shareARNs []string, sourceID, status string) []SourceAssociation
	ResourceShareARNsFor(f ShareFilter) map[string]struct{}
	ListResourceShares(resourceOwner, status string) []*ResourceShare
	UpdateResourceShare(shareARN, name string, allowExternalPrincipals *bool) (*ResourceShare, error)
	DeleteResourceShare(shareARN string) error
	AssociateResourceShare(shareARN string, principals, resourceARNs []string) ([]*ResourceShareAssociation, error)
	DisassociateResourceShare(shareARN string, principals, resourceARNs []string) ([]*ResourceShareAssociation, error)
	GetResourceShareAssociations(assocType string, shareARNs []string) []*ResourceShareAssociation
	// AutoAssociateDefaultPermissions attaches the AWS-managed default permission for
	// every resource type present in the share's active resource associations that
	// does not already have an associated permission. Idempotent; safe to call after
	// any resource association even when nothing needs attaching.
	AutoAssociateDefaultPermissions(shareARN string) error

	// Tag operations
	TagResource(shareARN string, tags map[string]string) error
	UntagResource(shareARN string, tagKeys []string) error
	ListTagsForResource(shareARN string) (map[string]string, error)

	// Permission operations
	CreatePermission(name, resourceType, policyTemplate string, tags map[string]string) (*Permission, error)
	CreatePermissionVersion(permissionARN, policyTemplate string) (*Permission, error)
	DeletePermission(permissionARN string) error
	DeletePermissionVersion(permissionARN string, permissionVersion int32) error
	GetPermission(permissionARN string, permissionVersion *int32) (*Permission, *PermissionVersion, error)
	AssociateResourceSharePermission(shareARN, permissionARN string, replace bool, permissionVersion *int32) error
	DisassociateResourceSharePermission(shareARN, permissionARN string) error
	ListResourceSharePermissions(shareARN string) []*ResourceSharePermissionDetail

	// Invitation operations
	AcceptResourceShareInvitation(invitationARN string) (*ResourceShareInvitation, error)
	RejectResourceShareInvitation(invitationARN string) (*ResourceShareInvitation, error)
	GetResourceShareInvitations(invitationARNs, shareARNs []string) []*ResourceShareInvitation
	ListPendingInvitationResources(invitationARN string) ([]*ResourceShareAssociation, error)

	// Permission list/version/promotion operations
	ListPermissions(resourceType string) []*Permission
	ListPermissionVersions(permissionARN string) ([]*PermissionVersion, error)
	ListPermissionAssociations(
		permissionARN string, permissionVersion *int32, defaultVersion *bool,
	) []SharePermissionAssociation
	SetDefaultPermissionVersion(permissionARN string, version int32) (*Permission, error)
	UpdatePermission(permissionARN, status string) (string, error)
	PromotePermissionCreatedFromPolicy(permissionARN, name string) (*Permission, error)
	PromoteResourceShareCreatedFromPolicy(shareARN string) (*ResourceShare, error)
	ReplacePermissionAssociations(
		fromPermissionARN, toPermissionARN string,
		fromPermissionVersion *int32,
	) (*ReplacePermissionAssociationsWork, error)
	ListReplacePermissionAssociationsWork(workIDs []string, status string) []*ReplacePermissionAssociationsWork

	// Resource and principal list operations
	ListResources(resourceOwner string, shareARNs []string, resourceType string) []*ResourceShareAssociation
	ListPrincipals(resourceOwner string, shareARNs []string) []*ResourceShareAssociation

	// Resource policy operations
	GetResourcePolicies(resourceARNs []string) []string

	// EnableSharingWithAwsOrganization creates the RAM service-linked role
	// (AWSServiceRoleForResourceAccessManager) in the IAM backend, mirroring
	// real AWS's side effect of the call. A no-op (not an error) when the
	// IAM backend isn't wired -- e.g. unit tests that construct
	// InMemoryBackend directly, with no sibling registry.
	EnableSharingWithAwsOrganization() error

	// Persistence
	Snapshot(ctx context.Context) []byte
	Restore(ctx context.Context, data []byte) error

	// Lifecycle
	Reset()
	AccountID() string
	Region() string
}

// Verify at compile time that InMemoryBackend satisfies StorageBackend.
var _ StorageBackend = (*InMemoryBackend)(nil)
