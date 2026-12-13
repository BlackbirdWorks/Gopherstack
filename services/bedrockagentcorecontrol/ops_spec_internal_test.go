package bedrockagentcorecontrol

import (
	"maps"
	"slices"
	"testing"

	sdk "github.com/aws/aws-sdk-go-v2/service/bedrockagentcorecontrol"
	"github.com/stretchr/testify/assert"

	"github.com/blackbirdworks/gopherstack/pkgs/sdkcheck"
)

func TestOpsSpecCoversSDK(t *testing.T) {
	t.Parallel()

	assert.Equal(t, sdkcheck.SDKMethods(&sdk.Client{}), slices.Sorted(maps.Keys(specs())),
		"ops.json drifted from the SDK; regenerate with: task rest-ops-gen")
}

func TestOpsSpecRoutes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		op     string
		method string
		path   string
	}{
		{op: "ListDatasets", method: "POST", path: "/datasets/list"},
		{op: "ListDatasetVersions", method: "POST", path: "/datasets/{datasetId}/versions/list"},
		{op: "ListDatasetExamples", method: "POST", path: "/datasets/{datasetId}/examples/list"},
		{op: "GetDataset", method: "GET", path: "/datasets/{datasetId}"},
		{op: "ResetTokenVaultKeyMaterial", method: "POST", path: "/identities/reset-token-vault-key-material"},
	}

	for _, tt := range tests {
		t.Run(tt.op, func(t *testing.T) {
			t.Parallel()

			sp, ok := specs()[tt.op]
			assert.True(t, ok)
			assert.Equal(t, tt.method, sp.Method)

			if tt.path != "" {
				assert.Equal(t, tt.path, sp.Path)
			}
		})
	}
}
