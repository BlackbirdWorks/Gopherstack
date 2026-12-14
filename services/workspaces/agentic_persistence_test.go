package workspaces_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/workspaces"
)

func TestAgenticState_SnapshotRestoreAndReset(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	src := workspaces.NewInMemoryBackend("000000000000", "us-east-1")

	require.NoError(t, src.RegisterWorkspaceDirectory("d-1234567890", []string{"subnet-1"}, nil, ""))

	ws, err := src.CreateWorkspace(ctx, &workspaces.WorkspaceCreationSpec{
		DirectoryID: "d-1234567890", UserName: "alice", BundleID: "wsb-bh8rsxt14",
	})
	require.NoError(t, err)

	_, err = src.StartAgenticAccountSetup("")
	require.NoError(t, err)
	require.NoError(t, src.AssociateAccountModels([]string{testModelLite}))

	_, err = src.UpdateAgenticConnectorActivationStatus("filesystem", "ACTIVATED")
	require.NoError(t, err)

	body := "# steer"
	ctxID, err := src.CreateAgenticContext(&workspaces.AgenticCreateSpec{
		Name: "steer", ContextType: "STEERING", TargetFile: "steer.md", ContextBody: &body,
		Tags: map[string]string{"k": "v"},
	})
	require.NoError(t, err)

	pol, err := src.CreateEnforcedPolicy("AGENT", &workspaces.AgenticCreateSpec{Name: "p", PolicyBody: testPolicyBody})
	require.NoError(t, err)

	personaID, err := src.CreateAgenticPersonaConfiguration(&workspaces.AgenticCreateSpec{
		Name: "persona", Models: []string{testModelNova}, Connectors: []string{"filesystem"},
		Contexts: []string{ctxID}, AgentPolicy: pol.ID,
	})
	require.NoError(t, err)

	require.NoError(t, src.AssociateWorkspaceAgenticContexts(ws.WorkspaceID, []string{ctxID}))
	require.NoError(t, src.AssociateEnforcedPolicy("AGENT", ws.WorkspaceID, pol.ID))

	snap := src.Snapshot(ctx)
	require.NotEmpty(t, snap)

	dst := workspaces.NewInMemoryBackend("000000000000", "us-east-1")
	require.NoError(t, dst.Restore(ctx, snap))

	setup, err := dst.GetAgenticAccountSetup()
	require.NoError(t, err)
	assert.Equal(t, "READY", setup.Status)

	models, _, err := dst.ListAccountModels("", nil)
	require.NoError(t, err)
	assert.Len(t, models, 2)

	conns, _, err := dst.ListAgenticConnectors("ACTIVATED", "", nil)
	require.NoError(t, err)
	require.Len(t, conns, 1)

	c, err := dst.GetAgenticContext(ctxID)
	require.NoError(t, err)
	assert.Equal(t, body, c.Body)

	personas, _, err := dst.ListAgenticPersonaConfigurations("", nil)
	require.NoError(t, err)
	require.Len(t, personas, 1)
	assert.Equal(t, personaID, personas[0].ID)

	cfg, err := dst.GetAgenticWorkspaceConfiguration(ws.WorkspaceID)
	require.NoError(t, err)
	require.Len(t, cfg.Contexts, 1)
	require.NotNil(t, cfg.AgentPolicy)
	assert.Equal(t, pol.ID, cfg.AgentPolicy.PolicyID)

	tags, err := dst.DescribeTags(ctxID)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"k": "v"}, tags)

	dst.Reset()

	setup, err = dst.GetAgenticAccountSetup()
	require.NoError(t, err)
	assert.Equal(t, "NOT_SET_UP", setup.Status)

	personas, _, err = dst.ListAgenticPersonaConfigurations("", nil)
	require.NoError(t, err)
	assert.Empty(t, personas)
}

func TestAgenticAccountSetup_SettlesAfterDelay(t *testing.T) {
	t.Parallel()

	b := workspaces.NewInMemoryBackend("000000000000", "us-east-1")

	now := int64(0)
	b.SetClock(func() time.Time { return time.Unix(now, 0) })
	b.SetLifecycleDelay(time.Minute)

	started, err := b.StartAgenticAccountSetup("")
	require.NoError(t, err)
	assert.Equal(t, "SETTING_UP", started.Status)

	now = 30

	got, err := b.GetAgenticAccountSetup()
	require.NoError(t, err)
	assert.Equal(t, "SETTING_UP", got.Status)

	now = 61

	got, err = b.GetAgenticAccountSetup()
	require.NoError(t, err)
	assert.Equal(t, "READY", got.Status)
}
