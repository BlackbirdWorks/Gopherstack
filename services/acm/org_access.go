package acm

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
)

// ACMServicePrincipal is the Organizations service principal for ACM trusted access and delegated administration.
const ACMServicePrincipal = "acm.amazonaws.com"

// ErrAccessDenied is AccessDeniedException.
var ErrAccessDenied = errors.New("AccessDeniedException")

// OrgAccount is one organization member as the inventory sees it.
type OrgAccount struct {
	ID string
	// Ancestors holds the IDs of the parent OUs and the root, nearest first.
	Ancestors []string
	Active    bool
}

// OrgInfo is a point-in-time view of the caller's organization.
type OrgInfo struct {
	Accounts            map[string]OrgAccount
	ManagementAccountID string
	DelegatedAdmins     []string
	TrustedAccess       bool
}

// OrgReader reads the AWS Organizations state ACM needs; ok is false when no organization exists.
type OrgReader interface {
	ACMOrganization() (OrgInfo, bool)
}

// CARevocation is the subset of a private CA revocation configuration the member operations carry.
type CARevocation struct {
	CrlEnabled       *bool
	OcspEnabled      *bool
	CrlCustomCname   string
	CrlCustomPath    string
	CrlS3BucketName  string
	CrlS3ObjectACL   string
	CrlType          string
	OcspCustomCname  string
	CrlExpiryDays    int32
	CrlOmitExtension bool
}

// CAInfo is what the inventory reads from a private CA.
type CAInfo struct {
	NotBefore, NotAfter, CreatedAt, LastStateChange, RestorableUntil time.Time
	Serial, Status, Type, UsageMode, KeyStorageStandard              string
}

// PrivateCAAdmin performs the private CA actions the member operations delegate to AWS Private CA.
// Errors wrap ErrCertNotFound, ErrConflict or ErrInvalidParameter.
type PrivateCAAdmin interface {
	DeleteCertificateAuthority(ctx context.Context, caARN string, permanentDeletionDays int32) error
	RestoreCertificateAuthority(ctx context.Context, caARN string) error
	UpdateCertificateAuthority(ctx context.Context, caARN, status string, revocation *CARevocation) error
	RevokeIssuedCertificate(ctx context.Context, caARN, serial, reason string) error
	DescribeCertificateAuthority(ctx context.Context, caARN string) (CAInfo, error)
}

// SetOrgReader wires the Organizations reader used by the organization operations.
func (b *InMemoryBackend) SetOrgReader(r OrgReader) {
	b.mu.Lock("SetOrgReader")
	defer b.mu.Unlock()

	b.org = r
}

// SetPrivateCAAdmin wires the private CA actions used by the member CA operations.
func (b *InMemoryBackend) SetPrivateCAAdmin(p PrivateCAAdmin) {
	b.mu.Lock("SetPrivateCAAdmin")
	defer b.mu.Unlock()

	b.caAdmin = p
}

func (b *InMemoryBackend) orgState() (OrgReader, PrivateCAAdmin) {
	b.mu.RLock("orgState")
	defer b.mu.RUnlock()

	return b.org, b.caAdmin
}

type orgCaller struct {
	account   string
	info      OrgInfo
	isManager bool
}

func accessDenied(msg string) error { return fmt.Errorf("%w: %s", ErrAccessDenied, msg) }

// authorizeOrgCaller checks the caller is the management account or the ACM delegated administrator.
func (b *InMemoryBackend) authorizeOrgCaller(ctx context.Context) (orgCaller, error) {
	reader, _ := b.orgState()
	account := b.callerAccount(ctx)

	if reader == nil {
		return orgCaller{}, accessDenied("The caller's account is not in an organization.")
	}

	info, ok := reader.ACMOrganization()
	if !ok {
		return orgCaller{}, accessDenied("The caller's account is not in an organization.")
	}

	if _, member := info.Accounts[account]; !member {
		return orgCaller{}, accessDenied("The caller's account is not in an organization.")
	}

	isManager := account == info.ManagementAccountID
	if !isManager && !slices.Contains(info.DelegatedAdmins, account) {
		return orgCaller{}, accessDenied(
			"The caller is neither the organization's management account nor its delegated administrator.")
	}

	return orgCaller{info: info, account: account, isManager: isManager}, nil
}
