package codedeploy

import (
	"maps"
	"slices"
	"testing"

	codedeploysdk "github.com/aws/aws-sdk-go-v2/service/codedeploy"
	"github.com/stretchr/testify/assert"

	"github.com/blackbirdworks/gopherstack/pkgs/sdkcheck"
)

func TestCBOROutputSchemasCoverSDK(t *testing.T) {
	t.Parallel()

	got := slices.Sorted(maps.Keys(cborOutputSchemas()))
	assert.Equal(t, sdkcheck.SDKMethods(&codedeploysdk.Client{}), got)
}
