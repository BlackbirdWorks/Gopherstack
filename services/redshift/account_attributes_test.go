package redshift_test

import (
	"testing"

	redshiftsdk "github.com/aws/aws-sdk-go-v2/service/redshift"
	rstypes "github.com/aws/aws-sdk-go-v2/service/redshift/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/redshift"
)

func TestModifyAccountAttributes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		in        *redshiftsdk.ModifyAccountAttributesInput
		wantMode  rstypes.IdentityFederationValue
		wantRoles []string
		wantErr   bool
	}{
		{
			name:     "mode only",
			in:       federationInput(rstypes.IdentityFederationValueFederated),
			wantMode: rstypes.IdentityFederationValueFederated,
		},
		{
			name: "roles only",
			in: &redshiftsdk.ModifyAccountAttributesInput{IdentityConfiguration: &rstypes.AccountIdentityConfiguration{
				SystemRolesFederation: &rstypes.AccountSystemRolesFederation{Roles: []string{"sys:monitor", "sys:dba"}},
			}},
			wantMode:  rstypes.IdentityFederationValueDefault,
			wantRoles: []string{"sys:dba", "sys:monitor"},
		},
		{
			name: "both",
			in: &redshiftsdk.ModifyAccountAttributesInput{IdentityConfiguration: &rstypes.AccountIdentityConfiguration{
				IdentityFederation: &rstypes.AccountIdentityFederation{
					Mode: rstypes.IdentityFederationValueFederatedWithGroups,
				},
				SystemRolesFederation: &rstypes.AccountSystemRolesFederation{Roles: []string{"sys:operator"}},
			}},
			wantMode:  rstypes.IdentityFederationValueFederatedWithGroups,
			wantRoles: []string{"sys:operator"},
		},
		{
			name:    "bad mode",
			in:      federationInput("NOPE"),
			wantErr: true,
		},
		{
			name: "bad role",
			in: &redshiftsdk.ModifyAccountAttributesInput{IdentityConfiguration: &rstypes.AccountIdentityConfiguration{
				SystemRolesFederation: &rstypes.AccountSystemRolesFederation{Roles: []string{"sys:wizard"}},
			}},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := newTestRedshiftClient(
				t,
				redshift.NewHandler(redshift.NewInMemoryBackend("000000000000", rtTestRegion)),
			)

			out, err := client.ModifyAccountAttributes(t.Context(), tt.in)
			if tt.wantErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.wantMode, out.IdentityConfiguration.IdentityFederation.Mode)
			assert.ElementsMatch(t, tt.wantRoles, out.IdentityConfiguration.SystemRolesFederation.Roles)

			desc, err := client.DescribeAccountAttributes(t.Context(), &redshiftsdk.DescribeAccountAttributesInput{})
			require.NoError(t, err)
			assert.Equal(t, tt.wantMode, desc.IdentityConfiguration.IdentityFederation.Mode)
			assert.ElementsMatch(t, tt.wantRoles, desc.IdentityConfiguration.SystemRolesFederation.Roles)
		})
	}
}

func federationInput(mode rstypes.IdentityFederationValue) *redshiftsdk.ModifyAccountAttributesInput {
	return &redshiftsdk.ModifyAccountAttributesInput{IdentityConfiguration: &rstypes.AccountIdentityConfiguration{
		IdentityFederation: &rstypes.AccountIdentityFederation{Mode: mode},
	}}
}

func TestModifyAccountAttributesPartialAndClear(t *testing.T) {
	t.Parallel()

	client := newTestRedshiftClient(t, redshift.NewHandler(redshift.NewInMemoryBackend("000000000000", rtTestRegion)))

	_, err := client.ModifyAccountAttributes(t.Context(), &redshiftsdk.ModifyAccountAttributesInput{
		IdentityConfiguration: &rstypes.AccountIdentityConfiguration{
			IdentityFederation:    &rstypes.AccountIdentityFederation{Mode: rstypes.IdentityFederationValueFederated},
			SystemRolesFederation: &rstypes.AccountSystemRolesFederation{Roles: []string{"sys:dba"}},
		},
	})
	require.NoError(t, err)

	out, err := client.ModifyAccountAttributes(t.Context(), &redshiftsdk.ModifyAccountAttributesInput{
		IdentityConfiguration: &rstypes.AccountIdentityConfiguration{
			SystemRolesFederation: &rstypes.AccountSystemRolesFederation{Roles: []string{}},
		},
	})
	require.NoError(t, err)
	assert.Equal(t, rstypes.IdentityFederationValueFederated, out.IdentityConfiguration.IdentityFederation.Mode)
	assert.Empty(t, out.IdentityConfiguration.SystemRolesFederation.Roles)

	none, err := client.ModifyAccountAttributes(t.Context(), &redshiftsdk.ModifyAccountAttributesInput{})
	require.NoError(t, err)
	assert.Equal(t, rstypes.IdentityFederationValueFederated, none.IdentityConfiguration.IdentityFederation.Mode)
}
