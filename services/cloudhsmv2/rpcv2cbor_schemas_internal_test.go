package cloudhsmv2

import (
	"maps"
	"slices"
	"testing"

	cloudhsmv2sdk "github.com/aws/aws-sdk-go-v2/service/cloudhsmv2"
	"github.com/stretchr/testify/assert"

	"github.com/blackbirdworks/gopherstack/pkgs/sdkcheck"
)

func TestCBOROutputSchemasCoverSDK(t *testing.T) {
	t.Parallel()

	got := slices.Sorted(maps.Keys(cborOutputSchemas()))
	assert.Equal(t, sdkcheck.SDKMethods(&cloudhsmv2sdk.Client{}), got,
		"output schema table drifted from the SDK; regenerate with: go run ./cmd/rpcv2cborgen -service cloudhsmv2")
}
