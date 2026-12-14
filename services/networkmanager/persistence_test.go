package networkmanager_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/networkmanager"
)

func TestBackend_SnapshotRestoreSecurityAndContextState(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	src := networkmanager.NewInMemoryBackend(ctx, rtTestAccountID, rtTestRegion)
	t.Cleanup(src.Close)

	gn := src.CreateGlobalNetwork("", nil)

	store, err := src.CreateContextStore(gn.GlobalNetworkID, "ctx", map[string]string{"k": "v"})
	require.NoError(t, err)

	scope, err := src.CreateNetworkScope("scope", "ACCOUNTS", []string{"us-east-1"}, map[string]string{"k": "v"})
	require.NoError(t, err)

	sse, err := src.CreateSseConnect(
		"acme",
		"d",
		"",
		[]string{"us-east-1", "us-west-2"},
		false,
		map[string]string{"k": "v"},
	)
	require.NoError(t, err)

	snap := src.Snapshot(ctx)
	require.NotEmpty(t, snap)

	dst := networkmanager.NewInMemoryBackend(ctx, rtTestAccountID, rtTestRegion)
	t.Cleanup(dst.Close)
	require.NoError(t, dst.Restore(ctx, snap))

	gotStore, err := dst.GetContextStore(store.ContextStoreID)
	require.NoError(t, err)
	assert.Equal(t, "ctx", gotStore.Description)

	gotScope, err := dst.GetNetworkScope(scope.ScopeID)
	require.NoError(t, err)
	assert.Equal(t, []string{"us-east-1"}, gotScope.Regions)

	gotSse, err := dst.GetSseConnect(sse.SseConnectID)
	require.NoError(t, err)
	assert.Equal(t, "acme", gotSse.SseVendor)

	tagged := dst.TaggedResources()
	arns := make([]string, 0, len(tagged))

	for _, r := range tagged {
		arns = append(arns, r.ARN)
	}

	assert.Contains(t, arns, store.ContextStoreArn)
	assert.Contains(t, arns, scope.ScopeArn)
	assert.Contains(t, arns, sse.SseConnectArn)
}
