package emr

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSystemTables_ProvisioningBecomesActive(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		b := NewInMemoryBackend("000000000000", "us-east-1")
		cfgs, err := b.PutSystemTablesConfiguration(t.Context(), []systemTablesConfiguration{
			{Platform: "EMR_EC2", SystemTables: &systemTablesSelection{Mode: systemTablesModeAll}},
		})
		require.NoError(t, err)
		assert.Equal(t, systemTableProvision, cfgs[0].Tables[0].Status)

		time.Sleep(systemTablesDelay)

		cfgs, err = b.GetSystemTablesConfiguration(t.Context(), "EMR_EC2")
		require.NoError(t, err)
		assert.Equal(t, systemTableActive, cfgs[0].Tables[0].Status)

		snap := b.Snapshot(t.Context())
		restored := NewInMemoryBackend("000000000000", "us-east-1")
		require.NoError(t, restored.Restore(t.Context(), snap))

		cfgs, err = restored.GetSystemTablesConfiguration(t.Context(), "EMR_EC2")
		require.NoError(t, err)
		assert.Equal(t, systemTablesModeAll, cfgs[0].SystemTables.Mode)
		assert.Equal(t, systemTableActive, cfgs[0].Tables[0].Status)
	})
}
