package app

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/awsmeta"
	"github.com/blackbirdworks/gopherstack/pkgs/service"
	acmbackend "github.com/blackbirdworks/gopherstack/services/acm"
	acmpcabackend "github.com/blackbirdworks/gopherstack/services/acmpca"
	organizationsbackend "github.com/blackbirdworks/gopherstack/services/organizations"
)

const acmWiringRegion = "us-east-1"

func acmWiringCtx(account string) context.Context {
	return acmbackend.WithRegion(
		awsmeta.Set(
			context.Background(),
			&awsmeta.Metadata{Account: account, Region: acmWiringRegion},
		),
		acmWiringRegion,
	)
}

func newACMWiring(t *testing.T) (*acmbackend.InMemoryBackend, *acmpcabackend.InMemoryBackend, string) {
	t.Helper()

	orgBk := organizationsbackend.NewInMemoryBackend(awsmeta.DefaultAccount, acmWiringRegion)
	_, _, err := orgBk.CreateOrganization("ALL")
	require.NoError(t, err)

	status, err := orgBk.CreateAccount("admin", "admin@example.com", "", "", nil)
	require.NoError(t, err)

	require.NoError(t, orgBk.EnableAWSServiceAccess(acmbackend.ACMServicePrincipal))
	require.NoError(t, orgBk.RegisterDelegatedAdministrator(status.AccountID, acmbackend.ACMServicePrincipal))

	acmBk := acmbackend.NewInMemoryBackend(awsmeta.DefaultAccount, acmWiringRegion)
	pcaBk := acmpcabackend.NewInMemoryBackend(awsmeta.DefaultAccount, acmWiringRegion)

	wireACMOrganizations(map[string]service.Registerable{
		"ACM":           acmbackend.NewHandler(acmBk),
		"ACMPCA":        acmpcabackend.NewHandler(pcaBk),
		"Organizations": organizationsbackend.NewHandler(orgBk),
	})

	return acmBk, pcaBk, status.AccountID
}

func TestWireACMOrganizations_Reader(t *testing.T) {
	t.Parallel()

	acmBk, _, admin := newACMWiring(t)

	_, err := acmBk.PutInventoryConfiguration(acmWiringCtx(awsmeta.DefaultAccount), acmbackend.PutInventoryParams{
		AccountScope:  acmbackend.InventoryAccountScope{Mode: "ALL_ACCOUNTS"},
		RegionalScope: acmbackend.InventoryRegionalScope{Mode: "ALL_REGIONS"},
		Status:        "ENABLED", Tier: "ESSENTIALS",
	})
	require.NoError(t, err)

	cfg, err := acmBk.GetInventoryConfiguration(acmWiringCtx(admin))
	require.NoError(t, err, "the delegated administrator is recognized")
	assert.Equal(t, acmWiringRegion, cfg.HomeRegion)

	_, err = acmBk.GetInventoryConfiguration(acmWiringCtx("999999999999"))
	require.ErrorIs(t, err, acmbackend.ErrAccessDenied)
}

func TestWireACMOrganizations_MemberCertificateAuthority(t *testing.T) {
	t.Parallel()

	acmBk, pcaBk, admin := newACMWiring(t)

	_, err := acmBk.PutInventoryConfiguration(acmWiringCtx(awsmeta.DefaultAccount), acmbackend.PutInventoryParams{
		AccountScope:  acmbackend.InventoryAccountScope{Mode: "ALL_ACCOUNTS"},
		RegionalScope: acmbackend.InventoryRegionalScope{Mode: "ALL_REGIONS"},
		Status:        "ENABLED", Tier: "ESSENTIALS", Lifecycle: "ENABLED",
	})
	require.NoError(t, err)

	ca, err := pcaBk.CreateCertificateAuthority(
		context.Background(),
		"ROOT",
		acmpcabackend.CertificateAuthorityConfiguration{
			KeyAlgorithm: "RSA_2048", SigningAlgorithm: "SHA256WITHRSA",
			Subject: acmpcabackend.CertificateAuthoritySubject{CommonName: "root"},
		},
	)
	require.NoError(t, err)

	adminCtx := acmWiringCtx(admin)

	require.ErrorIs(t, acmBk.DeleteMemberCertificateAuthority(adminCtx, ca.ARN, 7), acmbackend.ErrConflict)

	enabled := true
	require.NoError(
		t,
		acmBk.UpdateMemberCertificateAuthority(
			adminCtx,
			ca.ARN,
			"DISABLED",
			&acmbackend.CARevocation{OcspEnabled: &enabled},
		),
	)

	disabled, err := pcaBk.DescribeCertificateAuthority(context.Background(), ca.ARN)
	require.NoError(t, err)
	assert.Equal(t, "DISABLED", disabled.Status)
	require.NotNil(t, disabled.RevocationConfiguration)
	assert.True(t, disabled.RevocationConfiguration.OcspConfiguration.Enabled)

	require.NoError(t, acmBk.DeleteMemberCertificateAuthority(adminCtx, ca.ARN, 7))

	got, err := pcaBk.DescribeCertificateAuthority(context.Background(), ca.ARN)
	require.NoError(t, err)
	assert.Equal(t, "DELETED", got.Status)

	require.NoError(t, acmBk.RestoreMemberCertificateAuthority(adminCtx, ca.ARN))

	got, err = pcaBk.DescribeCertificateAuthority(context.Background(), ca.ARN)
	require.NoError(t, err)
	assert.Equal(t, "DISABLED", got.Status)

	err = acmBk.RestoreMemberCertificateAuthority(adminCtx, ca.ARN)
	require.ErrorIs(t, err, acmbackend.ErrConflict)

	missing := "arn:aws:acm-pca:us-east-1:" + awsmeta.DefaultAccount + ":certificate-authority/missing"
	require.ErrorIs(t, acmBk.RestoreMemberCertificateAuthority(adminCtx, missing), acmbackend.ErrCertNotFound)
}
