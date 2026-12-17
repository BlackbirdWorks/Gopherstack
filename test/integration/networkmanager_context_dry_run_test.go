package integration_test

import (
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	networkmanagersdk "github.com/aws/aws-sdk-go-v2/service/networkmanager"
	nmtypes "github.com/aws/aws-sdk-go-v2/service/networkmanager/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIntegration_NetworkManager_PolicyDryRun(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	client := createNetworkManagerClient(t)

	gn, err := client.CreateGlobalNetwork(ctx, &networkmanagersdk.CreateGlobalNetworkInput{})
	require.NoError(t, err)

	cn, err := client.CreateCoreNetwork(
		ctx,
		&networkmanagersdk.CreateCoreNetworkInput{GlobalNetworkId: gn.GlobalNetwork.GlobalNetworkId},
	)
	require.NoError(t, err)

	cnID := cn.CoreNetwork.CoreNetworkId

	t.Cleanup(func() {
		cctx, cancel := networkManagerCleanupCtx()
		defer cancel()

		_, _ = client.DeleteCoreNetwork(cctx, &networkmanagersdk.DeleteCoreNetworkInput{CoreNetworkId: cnID})
		_, _ = client.DeleteGlobalNetwork(
			cctx,
			&networkmanagersdk.DeleteGlobalNetworkInput{GlobalNetworkId: gn.GlobalNetwork.GlobalNetworkId},
		)
	})

	policy := `{"version":"2021.12","core-network-configuration":{"asn-ranges":["64512-64555"],` +
		`"edge-locations":[{"location":"us-east-1"}]},"segments":[{"name":"prod"}]}`

	put, err := client.PutCoreNetworkPolicy(ctx, &networkmanagersdk.PutCoreNetworkPolicyInput{
		CoreNetworkId: cnID, PolicyDocument: aws.String(policy),
	})
	require.NoError(t, err)

	ver := put.CoreNetworkPolicy.PolicyVersionId

	start, err := client.StartCoreNetworkPolicyDryRun(ctx, &networkmanagersdk.StartCoreNetworkPolicyDryRunInput{
		CoreNetworkId: cnID, PolicyVersionId: ver,
	})
	require.NoError(t, err)
	assert.Equal(t, nmtypes.DryRunStatePending, start.DryRunState)

	require.Eventually(t, func() bool {
		out, gErr := client.GetCoreNetworkPolicy(ctx, &networkmanagersdk.GetCoreNetworkPolicyInput{
			CoreNetworkId: cnID, PolicyVersionId: ver,
		})

		return gErr == nil && out.CoreNetworkPolicy.DryRunState == nmtypes.DryRunStateAvailable
	}, 10*time.Second, 100*time.Millisecond)

	routes, err := client.ListCoreNetworkDryRunRoutes(ctx, &networkmanagersdk.ListCoreNetworkDryRunRoutesInput{
		CoreNetworkId: cnID, PolicyVersionId: ver, SegmentName: aws.String("prod"),
		EdgeLocation: aws.String("us-east-1"),
	})
	require.NoError(t, err)
	assert.Empty(t, routes.NetworkRoutes)
}

func TestIntegration_NetworkManager_ContextVersions(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	client := createNetworkManagerClient(t)

	gn, err := client.CreateGlobalNetwork(ctx, &networkmanagersdk.CreateGlobalNetworkInput{})
	require.NoError(t, err)

	cs, err := client.CreateContextStore(
		ctx,
		&networkmanagersdk.CreateContextStoreInput{GlobalNetworkId: gn.GlobalNetwork.GlobalNetworkId},
	)
	require.NoError(t, err)

	id := cs.ContextStore.ContextStoreId

	t.Cleanup(func() {
		cctx, cancel := networkManagerCleanupCtx()
		defer cancel()

		_, _ = client.DeleteContextStore(cctx, &networkmanagersdk.DeleteContextStoreInput{ContextStoreId: id})
		_, _ = client.DeleteGlobalNetwork(
			cctx,
			&networkmanagersdk.DeleteGlobalNetworkInput{GlobalNetworkId: gn.GlobalNetwork.GlobalNetworkId},
		)
	})

	require.Eventually(t, func() bool {
		g, gErr := client.GetContextStore(ctx, &networkmanagersdk.GetContextStoreInput{ContextStoreId: id})

		return gErr == nil && g.ContextStore.State == nmtypes.ContextStoreStateAvailable
	}, 10*time.Second, 100*time.Millisecond)

	ver, err := client.GetContextVersion(ctx, &networkmanagersdk.GetContextVersionInput{ContextStoreId: id})
	require.NoError(t, err)
	assert.NotEmpty(t, aws.ToString(ver.VersionId))

	list, err := client.ListContexts(ctx, &networkmanagersdk.ListContextsInput{ContextStoreId: id})
	require.NoError(t, err)
	assert.Empty(t, list.Contexts)

	changes, err := client.ListContextChanges(ctx, &networkmanagersdk.ListContextChangesInput{
		ContextStoreId: id, FromVersionId: ver.VersionId,
	})
	require.NoError(t, err)
	assert.Empty(t, changes.ContextChanges)

	_, err = client.GetContextVersion(
		ctx,
		&networkmanagersdk.GetContextVersionInput{ContextStoreId: aws.String("cs-nope")},
	)
	assert.Equal(t, "ResourceNotFoundException", networkManagerErrorCode(err))
}
