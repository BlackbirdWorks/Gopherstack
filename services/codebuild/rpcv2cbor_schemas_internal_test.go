package codebuild

import (
	"maps"
	"slices"
	"testing"

	codebuildsdk "github.com/aws/aws-sdk-go-v2/service/codebuild"
	"github.com/stretchr/testify/assert"

	"github.com/blackbirdworks/gopherstack/pkgs/sdkcheck"
)

func TestCBOROutputSchemasCoverSDK(t *testing.T) {
	t.Parallel()

	got := slices.Sorted(maps.Keys(cborOutputSchemas()))
	assert.Equal(t, sdkcheck.SDKMethods(&codebuildsdk.Client{}), got,
		"output schema table drifted from the SDK; regenerate with: go run ./cmd/rpcv2cborgen -service codebuild")
}
