package app

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/awsmeta"
	"github.com/blackbirdworks/gopherstack/pkgs/service"
	iambackend "github.com/blackbirdworks/gopherstack/services/iam"
	organizationsbackend "github.com/blackbirdworks/gopherstack/services/organizations"
)

func TestIAMOrganizationDirectory(t *testing.T) {
	t.Parallel()

	cases := []struct {
		setup func(t *testing.T, org *organizationsbackend.InMemoryBackend)
		check func(t *testing.T, info iambackend.OrganizationInfo)
		name  string
	}{
		{
			name: "trusted access and delegated admin",
			setup: func(t *testing.T, org *organizationsbackend.InMemoryBackend) {
				t.Helper()

				status, err := org.CreateAccount("admin", "admin@example.com", "", "", nil)
				require.NoError(t, err)
				require.NoError(t, org.EnableAWSServiceAccess("iam.amazonaws.com"))
				require.NoError(t, org.RegisterDelegatedAdministrator(status.AccountID, "iam.amazonaws.com"))
			},
			check: func(t *testing.T, info iambackend.OrganizationInfo) {
				t.Helper()

				assert.Equal(t, "ALL", info.FeatureSet)
				assert.Equal(t, awsmeta.DefaultAccount, info.ManagementAccountID)
				assert.True(t, info.IAMTrustedAccess)
				assert.Len(t, info.DelegatedAdminAccountIDs, 1)
			},
		},
		{name: "no trusted access", setup: func(*testing.T, *organizationsbackend.InMemoryBackend) {},
			check: func(t *testing.T, info iambackend.OrganizationInfo) {
				t.Helper()

				assert.False(t, info.IAMTrustedAccess)
				assert.Empty(t, info.DelegatedAdminAccountIDs)
			}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			org := organizationsbackend.NewInMemoryBackend(awsmeta.DefaultAccount, "us-east-1")
			_, _, err := org.CreateOrganization("ALL")
			require.NoError(t, err)

			tc.setup(t, org)

			iamBk := iambackend.NewInMemoryBackend()
			wireOrganizationsIAM(
				service.Registerable(organizationsbackend.NewHandler(org)),
				service.Registerable(iambackend.NewHandler(iamBk)),
			)

			info, ok := iamOrganizationDirectory{org: org}.IAMOrganization()
			require.True(t, ok)
			tc.check(t, info)

			_, enableErr := iamBk.EnableOrganizationLevelResources()
			if tc.name == "no trusted access" {
				require.ErrorIs(t, enableErr, iambackend.ErrServiceAccessNotEnabled)
			} else {
				require.NoError(t, enableErr)
			}
		})
	}

	t.Run("no organization", func(t *testing.T) {
		t.Parallel()

		_, ok := iamOrganizationDirectory{
			org: organizationsbackend.NewInMemoryBackend(awsmeta.DefaultAccount, "us-east-1"),
		}.IAMOrganization()
		assert.False(t, ok)
	})
}
