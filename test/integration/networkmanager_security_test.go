package integration_test

import (
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	networkmanagersdk "github.com/aws/aws-sdk-go-v2/service/networkmanager"
	nmtypes "github.com/aws/aws-sdk-go-v2/service/networkmanager/types"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestIntegration_NetworkManager_SseNetworkScopeContextStore drives SSE connects,
// network scopes and context stores through the real SDK.
func TestIntegration_NetworkManager_SseNetworkScopeContextStore(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	client := createNetworkManagerClient(t)

	sse, err := client.CreateSseConnect(ctx, &networkmanagersdk.CreateSseConnectInput{
		SseVendor:  aws.String("integ-" + uuid.NewString()[:8]),
		SseRegions: []string{"us-east-1", "us-west-2"},
	})
	require.NoError(t, err, "CreateSseConnect should succeed")

	sseID := sse.SseConnect.SseConnectId

	require.Eventually(t, func() bool {
		g, gErr := client.GetSseConnect(ctx, &networkmanagersdk.GetSseConnectInput{SseConnectId: sseID})

		return gErr == nil && g.SseConnect.State == nmtypes.SseConnectStateAvailable
	}, 10*time.Second, 100*time.Millisecond, "SSE connect should reach AVAILABLE")

	listed, err := client.ListSseConnects(ctx, &networkmanagersdk.ListSseConnectsInput{})
	require.NoError(t, err)

	found := false

	for _, s := range listed.SseConnects {
		found = found || aws.ToString(s.SseConnectId) == aws.ToString(sseID)
	}

	assert.True(t, found, "created SSE connect should be listed")

	regions, err := client.ListSSERegions(ctx, &networkmanagersdk.ListSSERegionsInput{
		SseVendor: sse.SseConnect.SseVendor,
	})
	require.NoError(t, err)
	assert.NotEmpty(t, regions.Regions)

	_, err = client.DeleteSseConnect(ctx, &networkmanagersdk.DeleteSseConnectInput{SseConnectId: sseID})
	require.NoError(t, err, "DeleteSseConnect should succeed")

	scope, err := client.CreateNetworkScope(ctx, &networkmanagersdk.CreateNetworkScopeInput{
		AccessMode:          nmtypes.NetworkScopeAccessModeAccounts,
		Name:                aws.String("integ-scope"),
		NetworkScopeRegions: []string{"us-east-1"},
	})
	require.NoError(t, err, "CreateNetworkScope should succeed")

	scopeID := scope.NetworkScope.NetworkScopeId

	require.Eventually(t, func() bool {
		g, gErr := client.GetNetworkScope(ctx, &networkmanagersdk.GetNetworkScopeInput{NetworkScopeId: scopeID})

		return gErr == nil && g.NetworkScope.State == nmtypes.NetworkScopeStateAvailable
	}, 10*time.Second, 100*time.Millisecond, "network scope should reach AVAILABLE")

	_, err = client.AssociateNetworkScopePrincipal(ctx, &networkmanagersdk.AssociateNetworkScopePrincipalInput{
		NetworkScopeId: scopeID, Principal: aws.String("123456789012"),
	})
	require.NoError(t, err)

	principals, err := client.ListNetworkScopePrincipals(ctx, &networkmanagersdk.ListNetworkScopePrincipalsInput{
		NetworkScopeId: scopeID,
	})
	require.NoError(t, err)
	assert.Len(t, principals.NetworkScopePrincipals, 1)

	_, err = client.DeleteNetworkScope(ctx, &networkmanagersdk.DeleteNetworkScopeInput{NetworkScopeId: scopeID})
	require.NoError(t, err)

	gn, err := client.CreateGlobalNetwork(ctx, &networkmanagersdk.CreateGlobalNetworkInput{})
	require.NoError(t, err)

	gnID := gn.GlobalNetwork.GlobalNetworkId

	t.Cleanup(func() {
		cctx, cancel := networkManagerCleanupCtx()
		defer cancel()

		_, _ = client.DeleteGlobalNetwork(cctx, &networkmanagersdk.DeleteGlobalNetworkInput{GlobalNetworkId: gnID})
	})

	cs, err := client.CreateContextStore(ctx, &networkmanagersdk.CreateContextStoreInput{
		GlobalNetworkId: gnID, Description: aws.String("integ"),
	})
	require.NoError(t, err, "CreateContextStore should succeed")

	csID := cs.ContextStore.ContextStoreId

	require.Eventually(t, func() bool {
		g, gErr := client.GetContextStore(ctx, &networkmanagersdk.GetContextStoreInput{ContextStoreId: csID})

		return gErr == nil && g.ContextStore.State == nmtypes.ContextStoreStateAvailable
	}, 10*time.Second, 100*time.Millisecond, "context store should reach AVAILABLE")

	_, err = client.DeleteContextStore(ctx, &networkmanagersdk.DeleteContextStoreInput{ContextStoreId: csID})
	require.NoError(t, err)

	_, err = client.GetNetworkScope(ctx, &networkmanagersdk.GetNetworkScopeInput{NetworkScopeId: aws.String("missing")})
	assert.Equal(t, "ResourceNotFoundException", networkManagerErrorCode(err))
}
