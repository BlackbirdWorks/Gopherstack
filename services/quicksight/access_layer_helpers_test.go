package quicksight_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	quicksightsdk "github.com/aws/aws-sdk-go-v2/service/quicksight"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/quicksight"
)

const accessLayerAccount = "000000000000"

func newAccessLayerBackendClient(t *testing.T) (*quicksight.InMemoryBackend, *quicksightsdk.Client) {
	t.Helper()

	backend := quicksight.NewInMemoryBackend(accessLayerAccount, rtQSTestRegion)

	return backend, newTestQuickSightClient(t, quicksight.NewHandler(backend))
}

func newAccessLayerClient(t *testing.T) *quicksightsdk.Client {
	t.Helper()

	_, client := newAccessLayerBackendClient(t)

	return client
}

func accessLayerPrincipal(kind, name string) *string {
	return aws.String("arn:aws:quicksight:us-east-1:" + accessLayerAccount + ":" + kind + "/default/" + name)
}

func mustCustomPermissions(t *testing.T, b *quicksight.InMemoryBackend, name string) string {
	t.Helper()

	cp, err := b.CreateCustomPermissions(accessLayerAccount, name, map[string]any{}, nil)
	require.NoError(t, err)

	return cp.Arn
}
