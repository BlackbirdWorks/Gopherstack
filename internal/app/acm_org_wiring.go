package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/blackbirdworks/gopherstack/pkgs/service"
	acmbackend "github.com/blackbirdworks/gopherstack/services/acm"
	acmpcabackend "github.com/blackbirdworks/gopherstack/services/acmpca"
	organizationsbackend "github.com/blackbirdworks/gopherstack/services/organizations"
)

const (
	orgParentRoot  = "ROOT"
	orgAccountLive = "ACTIVE"
	maxOUDepth     = 10
	arnRegionPart  = 3
)

// acmOrgAdapter exposes the Organizations backend to the ACM inventory.
type acmOrgAdapter struct {
	org *organizationsbackend.InMemoryBackend
}

// ACMOrganization implements acm.OrgReader.
func (a acmOrgAdapter) ACMOrganization() (acmbackend.OrgInfo, bool) {
	org, err := a.org.DescribeOrganization()
	if err != nil {
		return acmbackend.OrgInfo{}, false
	}

	accounts, err := a.org.ListAccounts()
	if err != nil {
		return acmbackend.OrgInfo{}, false
	}

	info := acmbackend.OrgInfo{
		ManagementAccountID: org.MasterAccountID,
		Accounts:            make(map[string]acmbackend.OrgAccount, len(accounts)),
	}

	for _, acct := range accounts {
		info.Accounts[acct.ID] = acmbackend.OrgAccount{
			ID: acct.ID, Active: acct.Status == orgAccountLive, Ancestors: a.ancestors(acct.ID),
		}
	}

	if admins, derr := a.org.ListDelegatedAdministrators(acmbackend.ACMServicePrincipal); derr == nil {
		for _, d := range admins {
			info.DelegatedAdmins = append(info.DelegatedAdmins, d.AccountID)
		}
	}

	if enabled, serr := a.org.ListAWSServiceAccessForOrganization(); serr == nil {
		info.TrustedAccess = slices.ContainsFunc(enabled, func(e organizationsbackend.EnabledServicePrincipal) bool {
			return e.ServicePrincipal == acmbackend.ACMServicePrincipal
		})
	}

	return info, true
}

func (a acmOrgAdapter) ancestors(childID string) []string {
	var out []string

	for range maxOUDepth {
		parents, err := a.org.ListParents(childID)
		if err != nil || len(parents) == 0 {
			return out
		}

		out = append(out, parents[0].ID)

		if parents[0].Type == orgParentRoot {
			return out
		}

		childID = parents[0].ID
	}

	return out
}

// acmPrivateCAAdapter exposes AWS Private CA actions to the ACM member operations.
type acmPrivateCAAdapter struct {
	pca *acmpcabackend.InMemoryBackend
}

func caContext(ctx context.Context, caARN string) context.Context {
	if parts := strings.Split(caARN, ":"); len(parts) > arnRegionPart && parts[arnRegionPart] != "" {
		return acmpcabackend.WithRegion(ctx, parts[arnRegionPart])
	}

	return ctx
}

func mapPCAError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, acmpcabackend.ErrCANotFound), errors.Is(err, acmpcabackend.ErrCertNotFound):
		return fmt.Errorf("%w: %s", acmbackend.ErrCertNotFound, err.Error())
	case errors.Is(err, acmpcabackend.ErrInvalidState), errors.Is(err, acmpcabackend.ErrRequestAlreadyProcessed):
		return fmt.Errorf("%w: %s", acmbackend.ErrConflict, err.Error())
	case errors.Is(err, acmpcabackend.ErrInvalidArgs), errors.Is(err, acmpcabackend.ErrInvalidArn),
		errors.Is(err, acmpcabackend.ErrInvalidRequest):
		return fmt.Errorf("%w: %s", acmbackend.ErrInvalidParameter, err.Error())
	default:
		return err
	}
}

// DeleteCertificateAuthority implements acm.PrivateCAAdmin.
func (a acmPrivateCAAdapter) DeleteCertificateAuthority(ctx context.Context, caARN string, days int32) error {
	return mapPCAError(a.pca.DeleteCertificateAuthority(caContext(ctx, caARN), caARN, days))
}

// RestoreCertificateAuthority implements acm.PrivateCAAdmin.
func (a acmPrivateCAAdapter) RestoreCertificateAuthority(ctx context.Context, caARN string) error {
	return mapPCAError(a.pca.RestoreCertificateAuthority(caContext(ctx, caARN), caARN))
}

// UpdateCertificateAuthority implements acm.PrivateCAAdmin.
func (a acmPrivateCAAdapter) UpdateCertificateAuthority(
	ctx context.Context, caARN, status string, revocation *acmbackend.CARevocation,
) error {
	ctx = caContext(ctx, caARN)

	var opts []acmpcabackend.UpdateCAOption

	if revocation != nil {
		ca, err := a.pca.DescribeCertificateAuthority(ctx, caARN)
		if err != nil {
			return mapPCAError(err)
		}

		opts = append(
			opts,
			acmpcabackend.WithUpdateCARevocationConfiguration(mergeRevocation(ca.RevocationConfiguration, revocation)),
		)
	}

	return mapPCAError(a.pca.UpdateCertificateAuthority(ctx, caARN, status, opts...))
}

func mergeRevocation(
	current *acmpcabackend.RevocationConfiguration,
	in *acmbackend.CARevocation,
) *acmpcabackend.RevocationConfiguration {
	out := cloneRevocation(current)

	if in.CrlEnabled != nil || in.CrlType != "" || in.CrlCustomCname != "" || in.CrlCustomPath != "" ||
		in.CrlS3ObjectACL != "" ||
		in.CrlExpiryDays > 0 ||
		in.CrlOmitExtension {
		if out.CrlConfiguration == nil {
			out.CrlConfiguration = &acmpcabackend.CrlConfiguration{}
		}

		applyCrl(out.CrlConfiguration, in)
	}

	if in.OcspEnabled != nil || in.OcspCustomCname != "" {
		if out.OcspConfiguration == nil {
			out.OcspConfiguration = &acmpcabackend.OcspConfiguration{}
		}

		if in.OcspEnabled != nil {
			out.OcspConfiguration.Enabled = *in.OcspEnabled
		}

		if in.OcspCustomCname != "" {
			out.OcspConfiguration.OcspCustomCname = in.OcspCustomCname
		}
	}

	return out
}

func cloneRevocation(current *acmpcabackend.RevocationConfiguration) *acmpcabackend.RevocationConfiguration {
	if current == nil {
		return &acmpcabackend.RevocationConfiguration{}
	}

	out := *current

	if current.CrlConfiguration != nil {
		crl := *current.CrlConfiguration
		out.CrlConfiguration = &crl
	}

	if current.OcspConfiguration != nil {
		ocsp := *current.OcspConfiguration
		out.OcspConfiguration = &ocsp
	}

	return &out
}

func applyCrl(crl *acmpcabackend.CrlConfiguration, in *acmbackend.CARevocation) {
	if in.CrlEnabled != nil {
		crl.Enabled = *in.CrlEnabled
	}

	if in.CrlType != "" {
		crl.CrlType = in.CrlType
	}

	if in.CrlCustomCname != "" {
		crl.CustomCname = in.CrlCustomCname
	}

	if in.CrlCustomPath != "" {
		crl.CustomPath = in.CrlCustomPath
	}

	if in.CrlS3ObjectACL != "" {
		crl.S3ObjectACL = in.CrlS3ObjectACL
	}

	if in.CrlExpiryDays > 0 {
		crl.ExpirationInDays = in.CrlExpiryDays
	}

	if in.CrlOmitExtension {
		crl.OmitExtension = true
	}
}

// RevokeIssuedCertificate implements acm.PrivateCAAdmin.
func (a acmPrivateCAAdapter) RevokeIssuedCertificate(ctx context.Context, caARN, serial, reason string) error {
	return mapPCAError(a.pca.RevokeCertificate(caContext(ctx, caARN), caARN, serial, reason))
}

// DescribeCertificateAuthority implements acm.PrivateCAAdmin.
func (a acmPrivateCAAdapter) DescribeCertificateAuthority(
	ctx context.Context,
	caARN string,
) (acmbackend.CAInfo, error) {
	ca, err := a.pca.DescribeCertificateAuthority(caContext(ctx, caARN), caARN)
	if err != nil {
		return acmbackend.CAInfo{}, mapPCAError(err)
	}

	return acmbackend.CAInfo{
		NotBefore: ca.NotBefore, NotAfter: ca.NotAfter, CreatedAt: ca.CreatedAt,
		LastStateChange: ca.LastStateChangeAt, RestorableUntil: ca.RestorableUntil,
		Serial: ca.Serial, Status: ca.Status, Type: ca.Type, UsageMode: ca.UsageMode,
		KeyStorageStandard: ca.KeyStorageSecurityStandard,
	}, nil
}

// wireACMOrganizations connects ACM's organization inventory to Organizations and AWS Private CA.
func wireACMOrganizations(byName map[string]service.Registerable) {
	acmH, ok := byName["ACM"].(*acmbackend.Handler)
	if !ok || acmH.Backend == nil {
		return
	}

	if orgH, ook := byName["Organizations"].(*organizationsbackend.Handler); ook && orgH.Backend != nil {
		if orgBk, bok := orgH.Backend.(*organizationsbackend.InMemoryBackend); bok {
			acmH.Backend.SetOrgReader(acmOrgAdapter{org: orgBk})
		}
	}

	if pcaH, pok := byName["ACMPCA"].(*acmpcabackend.Handler); pok && pcaH.Backend != nil {
		acmH.Backend.SetPrivateCAAdmin(acmPrivateCAAdapter{pca: pcaH.Backend})
	}
}
