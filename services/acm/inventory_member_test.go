package acm_test

import (
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	acmsdk "github.com/aws/aws-sdk-go-v2/service/acm"
	"github.com/aws/aws-sdk-go-v2/service/acm/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/acm"
)

func newMemberEnv(t *testing.T, ca acm.PrivateCAAdmin) *orgEnv {
	t.Helper()

	env := newOrgEnv(t, newFakeOrg(true), ca)
	in := basePut()
	in.LifecycleManagement = &types.LifecycleManagement{Status: types.LifecycleManagementStatusEnabled}
	_, err := env.client(t, acctMgmt, homeRegion).PutInventoryConfiguration(t.Context(), in)
	require.NoError(t, err)

	return env
}

func TestMemberCertificate_Actions(t *testing.T) {
	t.Parallel()

	env := newMemberEnv(t, nil)
	client := env.client(t, acctMgmt, homeRegion)
	member := callCtx(acctMember, homeRegion)

	t.Run("revoke", func(t *testing.T) {
		t.Parallel()

		c := env.cert(t, acctMember, homeRegion, "revoke.example.com")
		out, err := client.RevokeMemberCertificate(t.Context(), &acmsdk.RevokeMemberCertificateInput{
			CertificateArn: aws.String(c.ARN), RevocationReason: types.AcmRevocationReasonKeyCompromise,
		})
		require.NoError(t, err)
		assert.Equal(t, c.ARN, aws.ToString(out.CertificateArn))

		got, err := env.backend.DescribeCertificate(member, c.ARN)
		require.NoError(t, err)
		assert.Equal(t, "REVOKED", got.Status)

		_, err = client.RevokeMemberCertificate(t.Context(), &acmsdk.RevokeMemberCertificateInput{
			CertificateArn: aws.String(c.ARN), RevocationReason: types.AcmRevocationReasonKeyCompromise,
		})
		requireAPICode(t, err, "ConflictException")
	})

	t.Run("delete", func(t *testing.T) {
		t.Parallel()

		c := env.cert(t, acctMember, homeRegion, "delete.example.com")
		_, err := client.DeleteMemberCertificate(
			t.Context(),
			&acmsdk.DeleteMemberCertificateInput{CertificateArn: aws.String(c.ARN)},
		)
		require.NoError(t, err)

		_, err = env.backend.DescribeCertificate(member, c.ARN)
		require.Error(t, err)

		_, err = client.DeleteMemberCertificate(
			t.Context(),
			&acmsdk.DeleteMemberCertificateInput{CertificateArn: aws.String(c.ARN)},
		)
		requireAPICode(t, err, "ResourceNotFoundException")
	})

	t.Run("delete_in_use", func(t *testing.T) {
		t.Parallel()

		c := env.cert(t, acctOther, homeRegion, "inuse.example.com")
		env.backend.AddInUseBy(
			callCtx(acctOther, homeRegion),
			c.ARN,
			"arn:aws:elasticloadbalancing:us-east-1:"+acctOther+":loadbalancer/app/x/1",
		)

		_, err := client.DeleteMemberCertificate(
			t.Context(),
			&acmsdk.DeleteMemberCertificateInput{CertificateArn: aws.String(c.ARN)},
		)
		requireAPICode(t, err, "ConflictException")
	})

	t.Run("renew", func(t *testing.T) {
		t.Parallel()

		c := env.cert(t, acctMember, homeRegion, "renew.example.com")
		_, err := client.RenewMemberCertificate(
			t.Context(),
			&acmsdk.RenewMemberCertificateInput{CertificateArn: aws.String(c.ARN)},
		)
		require.NoError(t, err)

		got, err := env.backend.DescribeCertificate(member, c.ARN)
		require.NoError(t, err)
		assert.NotNil(t, got.RenewalSummary)
	})

	t.Run("update_options", func(t *testing.T) {
		t.Parallel()

		c := env.cert(t, acctMember, homeRegion, "opts.example.com")
		_, err := client.UpdateMemberCertificateOptions(t.Context(), &acmsdk.UpdateMemberCertificateOptionsInput{
			CertificateArn: aws.String(
				c.ARN,
			), Options: &types.AcmCertificateOptions{Export: types.AcmCertificateExportDisabled},
		})
		require.NoError(t, err, "an unchanged option is accepted")

		_, err = client.UpdateMemberCertificateOptions(t.Context(), &acmsdk.UpdateMemberCertificateOptionsInput{
			CertificateArn: aws.String(
				c.ARN,
			), Options: &types.AcmCertificateOptions{Export: types.AcmCertificateExportEnabled},
		})
		requireAPICode(t, err, "ValidationException")

		_, err = client.UpdateMemberCertificateOptions(t.Context(), &acmsdk.UpdateMemberCertificateOptionsInput{
			CertificateArn: aws.String(
				c.ARN,
			), Options: &types.AcmCertificateOptions{ValidationMethod: types.AcmValidationMethodEmail},
		})
		requireAPICode(t, err, "ConflictException")

		_, err = client.UpdateMemberCertificateOptions(t.Context(), &acmsdk.UpdateMemberCertificateOptionsInput{
			CertificateArn: aws.String(c.ARN), Options: &types.AcmCertificateOptions{},
		})
		requireAPICode(t, err, "ValidationException")
	})
}

func TestMemberCertificate_Authorization(t *testing.T) {
	t.Parallel()

	env := newMemberEnv(t, nil)
	mgmt := env.client(t, acctMgmt, homeRegion)
	own := env.cert(t, acctMgmt, homeRegion, "own.example.com")
	member := env.cert(t, acctMember, homeRegion, "member.example.com")
	west := env.cert(t, acctMember, "us-west-2", "west.example.com")
	inactive := env.cert(t, acctInactive, homeRegion, "inactive.example.com")
	stranger := env.cert(t, acctStranger, homeRegion, "stranger.example.com")

	tests := []struct {
		name    string
		client  *acmsdk.Client
		arn     string
		code    string
		message string
	}{
		{name: "own_account", client: mgmt, arn: own.ARN, code: "AccessDeniedException"},
		{name: "inactive_member", client: mgmt, arn: inactive.ARN, code: "AccessDeniedException"},
		{name: "not_in_organization", client: mgmt, arn: stranger.ARN, code: "AccessDeniedException"},
		{
			name:   "plain_member_caller",
			client: env.client(t, acctMember, homeRegion),
			arn:    west.ARN,
			code:   "AccessDeniedException",
		},
		{
			name:    "malformed_arn",
			client:  mgmt,
			arn:     "not-an-arn",
			code:    "AccessDeniedException",
			message: "Unauthorized",
		},
		{
			name:    "other_partition",
			client:  mgmt,
			arn:     "arn:aws-cn:acm:cn-north-1:" + acctMember + ":certificate/x",
			code:    "AccessDeniedException",
			message: "Unauthorized",
		},
		{
			name:   "outside_home_region",
			client: env.client(t, acctMgmt, "us-west-2"),
			arn:    member.ARN,
			code:   "ResourceNotFoundException",
		},
		{
			name:   "unknown_certificate",
			client: mgmt,
			arn:    "arn:aws:acm:us-east-1:" + acctMember + ":certificate/missing",
			code:   "ResourceNotFoundException",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := tc.client.DeleteMemberCertificate(
				t.Context(),
				&acmsdk.DeleteMemberCertificateInput{CertificateArn: aws.String(tc.arn)},
			)
			requireAPICode(t, err, tc.code)

			if tc.message != "" {
				assert.Contains(t, err.Error(), tc.message)
			}
		})
	}
}

func TestMemberCertificate_LifecycleAndScope(t *testing.T) {
	t.Parallel()

	t.Run("lifecycle_off", func(t *testing.T) {
		t.Parallel()

		env := newOrgEnv(t, newFakeOrg(true), nil)
		env.putConfig(t)
		c := env.cert(t, acctMember, homeRegion, "off.example.com")

		_, err := env.client(t, acctMgmt, homeRegion).
			DeleteMemberCertificate(t.Context(), &acmsdk.DeleteMemberCertificateInput{CertificateArn: aws.String(c.ARN)})
		requireAPICode(t, err, "AccessDeniedException")
	})

	t.Run("no_configuration", func(t *testing.T) {
		t.Parallel()

		env := newOrgEnv(t, newFakeOrg(true), nil)
		c := env.cert(t, acctMember, homeRegion, "none.example.com")

		_, err := env.client(t, acctMgmt, homeRegion).
			DeleteMemberCertificate(t.Context(), &acmsdk.DeleteMemberCertificateInput{CertificateArn: aws.String(c.ARN)})
		requireAPICode(t, err, "AccessDeniedException")
	})

	t.Run("outside_scope", func(t *testing.T) {
		t.Parallel()

		env := newOrgEnv(t, newFakeOrg(true), nil)
		in := basePut()
		in.InventoryTier = types.InventoryTierEssentials
		in.AccountScope = &types.AccountScope{Mode: types.AccountScopeModeInclude, AccountIds: []string{acctOther}}
		in.RegionalScope = &types.RegionalScope{Mode: types.RegionalScopeModeInclude, Regions: []string{homeRegion}}
		in.LifecycleManagement = &types.LifecycleManagement{Status: types.LifecycleManagementStatusEnabled}

		client := env.client(t, acctMgmt, homeRegion)
		_, err := client.PutInventoryConfiguration(t.Context(), in)
		require.NoError(t, err)

		outAccount := env.cert(t, acctMember, homeRegion, "scope-a.example.com")
		_, err = client.DeleteMemberCertificate(
			t.Context(),
			&acmsdk.DeleteMemberCertificateInput{CertificateArn: aws.String(outAccount.ARN)},
		)
		requireAPICode(t, err, "AccessDeniedException")

		outRegion := env.cert(t, acctOther, "us-west-2", "scope-b.example.com")
		_, err = client.DeleteMemberCertificate(
			t.Context(),
			&acmsdk.DeleteMemberCertificateInput{CertificateArn: aws.String(outRegion.ARN)},
		)
		requireAPICode(t, err, "AccessDeniedException")

		inScope := env.cert(t, acctOther, homeRegion, "scope-c.example.com")
		_, err = client.DeleteMemberCertificate(
			t.Context(),
			&acmsdk.DeleteMemberCertificateInput{CertificateArn: aws.String(inScope.ARN)},
		)
		require.NoError(t, err)
	})

	t.Run("delegated_admin", func(t *testing.T) {
		t.Parallel()

		env := newMemberEnv(t, nil)
		c := env.cert(t, acctMember, homeRegion, "delegated.example.com")

		_, err := env.client(t, acctAdmin, homeRegion).
			DeleteMemberCertificate(t.Context(), &acmsdk.DeleteMemberCertificateInput{CertificateArn: aws.String(c.ARN)})
		require.NoError(t, err)
	})
}

func TestMemberCertificateAuthority_Actions(t *testing.T) {
	t.Parallel()

	caARN := "arn:aws:acm-pca:us-east-1:" + acctMember + ":certificate-authority/abc-123"

	tests := []struct {
		call  func(c *acmsdk.Client) error
		name  string
		want  string
		fails string
	}{
		{name: "delete", want: "delete " + caARN, call: func(c *acmsdk.Client) error {
			_, err := c.DeleteMemberCertificateAuthority(t.Context(), &acmsdk.DeleteMemberCertificateAuthorityInput{
				CertificateAuthorityArn: aws.String(caARN), PermanentDeletionTimeInDays: aws.Int32(14),
			})

			return err
		}},
		{name: "restore", want: "restore " + caARN, call: func(c *acmsdk.Client) error {
			_, err := c.RestoreMemberCertificateAuthority(
				t.Context(),
				&acmsdk.RestoreMemberCertificateAuthorityInput{CertificateAuthorityArn: aws.String(caARN)},
			)

			return err
		}},
		{name: "update", want: "update " + caARN + " DISABLED", call: func(c *acmsdk.Client) error {
			_, err := c.UpdateMemberCertificateAuthority(t.Context(), &acmsdk.UpdateMemberCertificateAuthorityInput{
				CertificateAuthorityArn: aws.String(caARN), Status: types.PrivateCaCertificateAuthorityStatusDisabled,
				RevocationConfiguration: &types.PrivateCaRevocationConfiguration{
					OcspConfiguration: &types.PrivateCaOcspConfiguration{Enabled: aws.Bool(true)},
				},
			})

			return err
		}},
		{name: "revoke_issued", want: "revoke " + caARN + " 0A", call: func(c *acmsdk.Client) error {
			_, err := c.RevokeMemberIssuedCertificate(t.Context(), &acmsdk.RevokeMemberIssuedCertificateInput{
				CertificateAuthorityArn: aws.String(caARN), CertificateSerial: aws.String("0A"),
				RevocationReason: types.PrivateCaRevocationReasonKeyCompromise,
			})

			return err
		}},
		{name: "delete_bad_days", fails: "ValidationException", call: func(c *acmsdk.Client) error {
			_, err := c.DeleteMemberCertificateAuthority(t.Context(), &acmsdk.DeleteMemberCertificateAuthorityInput{
				CertificateAuthorityArn: aws.String(caARN), PermanentDeletionTimeInDays: aws.Int32(3),
			})

			return err
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ca := &fakeCA{}
			env := newMemberEnv(t, ca)
			err := tc.call(env.client(t, acctMgmt, homeRegion))

			if tc.fails != "" {
				requireAPICode(t, err, tc.fails)
				assert.Empty(t, ca.calls)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, []string{tc.want}, ca.calls)
		})
	}
}

func TestMemberCertificateAuthority_Errors(t *testing.T) {
	t.Parallel()

	caARN := "arn:aws:acm-pca:us-east-1:" + acctMember + ":certificate-authority/abc-123"
	ownARN := "arn:aws:acm-pca:us-east-1:" + acctMgmt + ":certificate-authority/abc-123"

	tests := []struct {
		caErr  error
		name   string
		arn    string
		code   string
		region string
		noCA   bool
	}{
		{name: "not_found", arn: caARN, caErr: acm.ErrCertNotFound, code: "ResourceNotFoundException"},
		{name: "conflict", arn: caARN, caErr: acm.ErrInvalidState, code: "ConflictException"},
		{name: "validation", arn: caARN, caErr: acm.ErrInvalidArgs, code: "ValidationException"},
		{name: "own_account", arn: ownARN, code: "AccessDeniedException"},
		{name: "no_pca_wired", arn: caARN, noCA: true, code: "AccessDeniedException"},
		{name: "bad_arn", arn: "arn:aws:acm-pca:us-east-1:" + acctMember + ":x/abc", code: "AccessDeniedException"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var ca acm.PrivateCAAdmin
			if !tc.noCA {
				ca = &fakeCA{err: errors.Join(tc.caErr)}
				if tc.caErr == nil {
					ca = &fakeCA{}
				}
			}

			env := newMemberEnv(t, ca)
			_, err := env.client(t, acctMgmt, homeRegion).
				RestoreMemberCertificateAuthority(t.Context(), &acmsdk.RestoreMemberCertificateAuthorityInput{
					CertificateAuthorityArn: aws.String(tc.arn),
				})
			requireAPICode(t, err, tc.code)
		})
	}
}
