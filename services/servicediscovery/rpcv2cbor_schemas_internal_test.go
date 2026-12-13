package servicediscovery

import (
	"maps"
	"slices"
	"testing"

	servicediscoverysdk "github.com/aws/aws-sdk-go-v2/service/servicediscovery"
	"github.com/stretchr/testify/assert"

	"github.com/blackbirdworks/gopherstack/pkgs/sdkcheck"
)

func TestCBOROutputSchemasCoverSDK(t *testing.T) {
	t.Parallel()

	got := slices.Sorted(maps.Keys(cborOutputSchemas()))
	assert.Equal(
		t,
		sdkcheck.SDKMethods(&servicediscoverysdk.Client{}),
		got,
		"output schema table drifted from the SDK; regenerate with: go run ./cmd/rpcv2cborgen -service servicediscovery",
	)
}
