package athena

import (
	"maps"
	"slices"
	"testing"

	sdk "github.com/aws/aws-sdk-go-v2/service/athena"
	"github.com/stretchr/testify/assert"

	"github.com/blackbirdworks/gopherstack/internal/routegates"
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
		query  []string
	}{
		{op: "CreateWorkGroup", method: "POST", path: "/workgroups"},
		{op: "GetWorkGroup", method: "GET", path: "/workgroups/{WorkGroup}"},
		{
			op: "ListTagsForResource", method: "GET", path: "/tags/{ResourceARN}",
			query: []string{"MaxResults", "NextToken"},
		},
		{op: "UntagResource", method: "DELETE", path: "/tags/{ResourceARN}", query: []string{"TagKeys"}},
	}

	for _, tt := range tests {
		t.Run(tt.op, func(t *testing.T) {
			t.Parallel()

			sp, ok := specs()[tt.op]
			assert.True(t, ok)
			assert.Equal(t, tt.method, sp.Method)
			assert.Equal(t, tt.path, sp.Path)
			assert.Equal(t, tt.query, sp.Query)
		})
	}
}

func TestRoutesAreGated(t *testing.T) {
	t.Parallel()

	gate := routegates.AltGates()["Athena"].Path

	for op, sp := range specs() {
		assert.True(t, slices.ContainsFunc(gate, func(p string) bool {
			return len(sp.Path) >= len(p) && sp.Path[:len(p)] == p
		}), "%s %s is not covered by the Athena path gate", op, sp.Path)
	}
}
