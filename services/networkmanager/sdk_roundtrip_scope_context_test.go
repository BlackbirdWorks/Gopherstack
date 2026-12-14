package networkmanager_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	networkmanagersdk "github.com/aws/aws-sdk-go-v2/service/networkmanager"
	"github.com/aws/aws-sdk-go-v2/service/networkmanager/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newAvailableNetworkScope(t *testing.T, client *networkmanagersdk.Client) *types.NetworkScope {
	t.Helper()

	out, err := client.CreateNetworkScope(t.Context(), &networkmanagersdk.CreateNetworkScopeInput{
		AccessMode:          types.NetworkScopeAccessModeAccounts,
		Name:                aws.String("prod scope"),
		NetworkScopeRegions: []string{"us-east-1", "eu-west-1"},
		Tags:                []types.Tag{{Key: aws.String("env"), Value: aws.String("test")}},
	})
	require.NoError(t, err)
	require.Equal(t, types.NetworkScopeStatePending, out.NetworkScope.State)

	id := out.NetworkScope.NetworkScopeId

	require.Eventually(t, func() bool {
		g, getErr := client.GetNetworkScope(t.Context(), &networkmanagersdk.GetNetworkScopeInput{NetworkScopeId: id})

		return getErr == nil && g.NetworkScope.State == types.NetworkScopeStateAvailable
	}, defaultAsyncWait, defaultAsyncPoll)

	g, err := client.GetNetworkScope(t.Context(), &networkmanagersdk.GetNetworkScopeInput{NetworkScopeId: id})
	require.NoError(t, err)

	return g.NetworkScope
}

func TestRealClient_NetworkScope(t *testing.T) {
	t.Parallel()

	cases := []struct {
		run  func(t *testing.T, client *networkmanagersdk.Client)
		name string
	}{
		{
			name: "lifecycle",
			run: func(t *testing.T, client *networkmanagersdk.Client) {
				t.Helper()

				ctx := t.Context()
				s := newAvailableNetworkScope(t, client)

				assert.Equal(t, "prod scope", aws.ToString(s.Name))
				assert.Equal(t, types.NetworkScopeAccessModeAccounts, s.AccessMode)
				assert.Equal(t, []string{"us-east-1", "eu-west-1"}, s.NetworkScopeRegions)
				assert.NotNil(t, s.CreatedAt)

				listed, err := client.ListNetworkScopes(ctx, &networkmanagersdk.ListNetworkScopesInput{})
				require.NoError(t, err)
				require.Len(t, listed.NetworkScopes, 1)

				upd, err := client.UpdateNetworkScope(ctx, &networkmanagersdk.UpdateNetworkScopeInput{
					NetworkScopeId: s.NetworkScopeId, Name: aws.String("renamed"),
				})
				require.NoError(t, err)
				assert.Equal(t, "renamed", aws.ToString(upd.NetworkScope.Name))
				assert.Equal(t, types.NetworkScopeStateAvailable, upd.NetworkScope.State)

				upd, err = client.UpdateNetworkScope(ctx, &networkmanagersdk.UpdateNetworkScopeInput{
					NetworkScopeId: s.NetworkScopeId, NetworkScopeRegions: []string{"us-east-1"},
				})
				require.NoError(t, err)
				assert.Equal(t, types.NetworkScopeStateUpdating, upd.NetworkScope.State)

				_, err = client.UpdateNetworkScope(ctx, &networkmanagersdk.UpdateNetworkScopeInput{
					NetworkScopeId: s.NetworkScopeId,
				})
				requireErrorCode(t, err, "ValidationException")

				del, err := client.DeleteNetworkScope(
					ctx,
					&networkmanagersdk.DeleteNetworkScopeInput{NetworkScopeId: s.NetworkScopeId},
				)
				require.NoError(t, err)
				assert.Equal(t, types.NetworkScopeStateDeleting, del.NetworkScope.State)

				require.Eventually(t, func() bool {
					g, getErr := client.GetNetworkScope(
						ctx,
						&networkmanagersdk.GetNetworkScopeInput{NetworkScopeId: s.NetworkScopeId},
					)

					return getErr == nil && g.NetworkScope.State == types.NetworkScopeStateDeleted
				}, defaultAsyncWait, defaultAsyncPoll)

				again, err := client.DeleteNetworkScope(
					ctx,
					&networkmanagersdk.DeleteNetworkScopeInput{NetworkScopeId: s.NetworkScopeId},
				)
				require.NoError(t, err)
				assert.Equal(t, types.NetworkScopeStateDeleted, again.NetworkScope.State)

				_, err = client.GetNetworkScope(
					ctx,
					&networkmanagersdk.GetNetworkScopeInput{NetworkScopeId: aws.String("missing")},
				)
				requireErrorCode(t, err, "ResourceNotFoundException")
			},
		},
		{
			name: "validation",
			run: func(t *testing.T, client *networkmanagersdk.Client) {
				t.Helper()

				ctx := t.Context()

				cases := []networkmanagersdk.CreateNetworkScopeInput{
					{
						AccessMode:          types.NetworkScopeAccessModeAccounts,
						Name:                aws.String("bad|name"),
						NetworkScopeRegions: []string{"us-east-1"},
					},
					{
						AccessMode:          types.NetworkScopeAccessModeAccounts,
						Name:                aws.String("ok"),
						NetworkScopeRegions: []string{},
					},
					{
						AccessMode:          types.NetworkScopeAccessModeAccounts,
						Name:                aws.String("ok"),
						NetworkScopeRegions: []string{"us-east-1", "us-east-1"},
					},
					{
						AccessMode:          types.NetworkScopeAccessModeAccounts,
						Name:                aws.String("ok"),
						NetworkScopeRegions: []string{"nowhere"},
					},
					{AccessMode: "OTHER", Name: aws.String("ok"), NetworkScopeRegions: []string{"us-east-1"}},
				}

				for i := range cases {
					_, err := client.CreateNetworkScope(ctx, &cases[i])
					requireErrorCode(t, err, "ValidationException")
				}
			},
		},
		{
			name: "principals",
			run: func(t *testing.T, client *networkmanagersdk.Client) {
				t.Helper()

				ctx := t.Context()
				s := newAvailableNetworkScope(t, client)

				assoc, err := client.AssociateNetworkScopePrincipal(
					ctx,
					&networkmanagersdk.AssociateNetworkScopePrincipalInput{
						NetworkScopeId: s.NetworkScopeId, Principal: aws.String("111122223333"),
					},
				)
				require.NoError(t, err)
				assert.Equal(t, types.NetworkScopePrincipalStateAssociating, assoc.State)
				assert.Equal(t, []string{"us-east-1", "eu-west-1"}, assoc.PrincipalRegions)

				_, err = client.AssociateNetworkScopePrincipal(
					ctx,
					&networkmanagersdk.AssociateNetworkScopePrincipalInput{
						NetworkScopeId: s.NetworkScopeId, Principal: aws.String("111122223333"),
					},
				)
				requireErrorCode(t, err, "ConflictException")

				_, err = client.AssociateNetworkScopePrincipal(
					ctx,
					&networkmanagersdk.AssociateNetworkScopePrincipalInput{
						NetworkScopeId: s.NetworkScopeId, Principal: aws.String("not-an-account"),
					},
				)
				requireErrorCode(t, err, "ValidationException")

				_, err = client.AssociateNetworkScopePrincipal(
					ctx,
					&networkmanagersdk.AssociateNetworkScopePrincipalInput{
						NetworkScopeId: s.NetworkScopeId, Principal: aws.String("444455556666"),
					},
				)
				require.NoError(t, err)

				require.Eventually(t, func() bool {
					l, listErr := client.ListNetworkScopePrincipals(
						ctx,
						&networkmanagersdk.ListNetworkScopePrincipalsInput{
							NetworkScopeId: s.NetworkScopeId, Principals: []string{"111122223333"},
						},
					)

					return listErr == nil && len(l.NetworkScopePrincipals) == 1 &&
						l.NetworkScopePrincipals[0].State == types.NetworkScopePrincipalStateAssociated
				}, defaultAsyncWait, defaultAsyncPoll)

				all, err := client.ListNetworkScopePrincipals(ctx, &networkmanagersdk.ListNetworkScopePrincipalsInput{
					NetworkScopeId: s.NetworkScopeId, MaxResults: aws.Int32(1),
				})
				require.NoError(t, err)
				require.Len(t, all.NetworkScopePrincipals, 1)
				assert.NotNil(t, all.NextToken)

				dis, err := client.DisassociateNetworkScopePrincipal(
					ctx,
					&networkmanagersdk.DisassociateNetworkScopePrincipalInput{
						NetworkScopeId: s.NetworkScopeId, Principal: aws.String("111122223333"),
					},
				)
				require.NoError(t, err)
				assert.Equal(t, types.NetworkScopePrincipalStateDisassociating, dis.State)

				require.Eventually(t, func() bool {
					_, disErr := client.DisassociateNetworkScopePrincipal(
						ctx,
						&networkmanagersdk.DisassociateNetworkScopePrincipalInput{
							NetworkScopeId: s.NetworkScopeId, Principal: aws.String("111122223333"),
						},
					)

					return disErr != nil
				}, defaultAsyncWait, defaultAsyncPoll)

				_, err = client.DisassociateNetworkScopePrincipal(
					ctx,
					&networkmanagersdk.DisassociateNetworkScopePrincipalInput{
						NetworkScopeId: s.NetworkScopeId, Principal: aws.String("111122223333"),
					},
				)
				requireErrorCode(t, err, "ResourceNotFoundException")
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, client := newTestHandlerAndClient(t)
			tc.run(t, client)
		})
	}
}

func TestRealClient_ContextStore(t *testing.T) {
	t.Parallel()

	const tgwArn = "arn:aws:ec2:us-east-1:000000000000:transit-gateway/tgw-0123456789abcdef0"

	cases := []struct {
		run  func(t *testing.T, client *networkmanagersdk.Client)
		name string
	}{
		{
			name: "lifecycle",
			run: func(t *testing.T, client *networkmanagersdk.Client) {
				t.Helper()

				ctx := t.Context()

				gn, err := client.CreateGlobalNetwork(ctx, &networkmanagersdk.CreateGlobalNetworkInput{})
				require.NoError(t, err)

				gnID := gn.GlobalNetwork.GlobalNetworkId

				created, err := client.CreateContextStore(ctx, &networkmanagersdk.CreateContextStoreInput{
					GlobalNetworkId: gnID,
					Description:     aws.String("ctx"),
					Tags:            []types.Tag{{Key: aws.String("env"), Value: aws.String("test")}},
				})
				require.NoError(t, err)

				store := created.ContextStore
				id := store.ContextStoreId
				assert.Equal(t, types.ContextStoreStatePending, store.State)
				assert.Equal(t, aws.ToString(gnID), aws.ToString(store.GlobalNetworkId))
				assert.NotEmpty(t, aws.ToString(store.ContextStoreArn))
				require.Len(t, store.Tags, 1)

				_, err = client.AssociateContextStore(ctx, &networkmanagersdk.AssociateContextStoreInput{
					ContextStoreId: id, TransitGatewayArn: aws.String(tgwArn),
				})
				requireErrorCode(t, err, "ConflictException")

				require.Eventually(t, func() bool {
					g, getErr := client.GetContextStore(
						ctx,
						&networkmanagersdk.GetContextStoreInput{ContextStoreId: id},
					)

					return getErr == nil && g.ContextStore.State == types.ContextStoreStateAvailable
				}, defaultAsyncWait, defaultAsyncPoll)

				_, err = client.AssociateContextStore(ctx, &networkmanagersdk.AssociateContextStoreInput{
					ContextStoreId: id, TransitGatewayArn: aws.String(tgwArn),
				})
				requireErrorCode(t, err, "ResourceNotFoundException")

				_, err = client.RegisterTransitGateway(ctx, &networkmanagersdk.RegisterTransitGatewayInput{
					GlobalNetworkId: gnID, TransitGatewayArn: aws.String(tgwArn),
				})
				require.NoError(t, err)

				assoc, err := client.AssociateContextStore(ctx, &networkmanagersdk.AssociateContextStoreInput{
					ContextStoreId: id, TransitGatewayArn: aws.String(tgwArn),
				})
				require.NoError(t, err)
				assert.Equal(t, types.ContextStoreAssociationStateAssociating, assoc.ContextStoreAssociation.State)

				_, err = client.DisassociateContextStore(ctx, &networkmanagersdk.DisassociateContextStoreInput{
					ContextStoreId: id, TransitGatewayArn: aws.String(tgwArn),
				})
				requireErrorCode(t, err, "ConflictException")

				_, err = client.AssociateContextStore(ctx, &networkmanagersdk.AssociateContextStoreInput{
					ContextStoreId: id, TransitGatewayArn: aws.String(tgwArn),
				})
				requireErrorCode(t, err, "ConflictException")

				require.Eventually(t, func() bool {
					g, getErr := client.GetContextStoreAssociation(
						ctx,
						&networkmanagersdk.GetContextStoreAssociationInput{
							ContextStoreId: id, TransitGatewayArn: aws.String(tgwArn),
						},
					)

					return getErr == nil &&
						g.ContextStoreAssociation.State == types.ContextStoreAssociationStateAssociated
				}, defaultAsyncWait, defaultAsyncPoll)

				listedAssocs, err := client.ListContextStoreAssociations(
					ctx,
					&networkmanagersdk.ListContextStoreAssociationsInput{ContextStoreId: id},
				)
				require.NoError(t, err)
				require.Len(t, listedAssocs.ContextStoreAssociations, 1)
				assert.Equal(t, tgwArn, aws.ToString(listedAssocs.ContextStoreAssociations[0].TransitGatewayArn))

				upd, err := client.UpdateContextStore(ctx, &networkmanagersdk.UpdateContextStoreInput{
					ContextStoreId: id, Description: aws.String("edited"),
				})
				require.NoError(t, err)
				assert.Equal(t, "edited", aws.ToString(upd.ContextStore.Description))
				assert.Equal(t, types.ContextStoreStateUpdating, upd.ContextStore.State)

				require.Eventually(t, func() bool {
					g, getErr := client.GetContextStore(
						ctx,
						&networkmanagersdk.GetContextStoreInput{ContextStoreId: id},
					)

					return getErr == nil && g.ContextStore.State == types.ContextStoreStateAvailable
				}, defaultAsyncWait, defaultAsyncPoll)

				_, err = client.DeleteContextStore(ctx, &networkmanagersdk.DeleteContextStoreInput{ContextStoreId: id})
				requireErrorCode(t, err, "ConflictException")

				_, err = client.DeleteGlobalNetwork(
					ctx,
					&networkmanagersdk.DeleteGlobalNetworkInput{GlobalNetworkId: gnID},
				)
				requireErrorCode(t, err, "ConflictException")

				dis, err := client.DisassociateContextStore(ctx, &networkmanagersdk.DisassociateContextStoreInput{
					ContextStoreId: id, TransitGatewayArn: aws.String(tgwArn),
				})
				require.NoError(t, err)
				assert.Equal(t, types.ContextStoreAssociationStateDisassociating, dis.ContextStoreAssociation.State)

				require.Eventually(t, func() bool {
					l, listErr := client.ListContextStoreAssociations(
						ctx,
						&networkmanagersdk.ListContextStoreAssociationsInput{ContextStoreId: id},
					)

					return listErr == nil && len(l.ContextStoreAssociations) == 0
				}, defaultAsyncWait, defaultAsyncPoll)

				listed, err := client.ListContextStores(
					ctx,
					&networkmanagersdk.ListContextStoresInput{GlobalNetworkId: gnID},
				)
				require.NoError(t, err)
				require.Len(t, listed.ContextStores, 1)

				del, err := client.DeleteContextStore(
					ctx,
					&networkmanagersdk.DeleteContextStoreInput{ContextStoreId: id},
				)
				require.NoError(t, err)
				assert.Equal(t, types.ContextStoreStateDeleting, del.ContextStore.State)

				require.Eventually(t, func() bool {
					_, getErr := client.GetContextStore(
						ctx,
						&networkmanagersdk.GetContextStoreInput{ContextStoreId: id},
					)

					return getErr != nil
				}, defaultAsyncWait, defaultAsyncPoll)
			},
		},
		{
			name: "unknown global network",
			run: func(t *testing.T, client *networkmanagersdk.Client) {
				t.Helper()

				_, err := client.CreateContextStore(t.Context(), &networkmanagersdk.CreateContextStoreInput{
					GlobalNetworkId: aws.String("global-network-missing"),
				})
				requireErrorCode(t, err, "ResourceNotFoundException")

				_, err = client.CreateContextStore(t.Context(), &networkmanagersdk.CreateContextStoreInput{
					GlobalNetworkId: aws.String("global-network-missing"), Description: aws.String("café"),
				})
				requireErrorCode(t, err, "ValidationException")
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, client := newTestHandlerAndClient(t)
			tc.run(t, client)
		})
	}
}
