package sagemaker_test

import (
	"context"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	sagemakersdk "github.com/aws/aws-sdk-go-v2/service/sagemaker"
	smtypes "github.com/aws/aws-sdk-go-v2/service/sagemaker/types"
	"github.com/aws/smithy-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/sagemaker"
)

const fastTransition = time.Millisecond

func newFastClient(t *testing.T) *sagemakersdk.Client {
	t.Helper()

	_, client := newFastBackendClient(t)

	return client
}

func newFastBackendClient(t *testing.T) (*sagemaker.InMemoryBackend, *sagemakersdk.Client) {
	t.Helper()

	return newDelayedBackendClient(t, fastTransition)
}

// newDelayedBackendClient uses a long delay to hold resources in their transitional status.
func newDelayedBackendClient(t *testing.T, delay time.Duration) (*sagemaker.InMemoryBackend, *sagemakersdk.Client) {
	t.Helper()

	h := newTestHandler(t)
	h.Backend.SetLifecycleDelay(delay)
	t.Cleanup(func() { h.Backend.Shutdown(context.Background()) })

	return h.Backend, newTestSageMakerClient(t, h)
}

// createTestEndpoint creates an endpoint through the backend and waits for InService.
func createTestEndpoint(t *testing.T, bk *sagemaker.InMemoryBackend, client *sagemakersdk.Client, name string) string {
	t.Helper()

	cfg := name + "-config"
	_, err := bk.CreateEndpointConfig(t.Context(), cfg, nil, nil)
	require.NoError(t, err)
	_, err = bk.CreateEndpointFSM(t.Context(), sagemaker.CreateEndpointOptions{Name: name, EndpointConfigName: cfg})
	require.NoError(t, err)

	var arn string

	eventually(t, func() bool {
		out, descErr := client.DescribeEndpoint(
			t.Context(),
			&sagemakersdk.DescribeEndpointInput{EndpointName: aws.String(name)},
		)
		if descErr != nil || out.EndpointStatus != smtypes.EndpointStatusInService {
			return false
		}

		arn = aws.ToString(out.EndpointArn)

		return true
	})

	return arn
}

func requireAPIError(t *testing.T, err error, code string) {
	t.Helper()

	require.Error(t, err)

	var apiErr smithy.APIError

	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, code, apiErr.ErrorCode())
}

func eventually(t *testing.T, cond func() bool) {
	t.Helper()

	require.Eventually(t, cond, 5*time.Second, 2*time.Millisecond)
}

func createTestCluster(
	t *testing.T,
	client *sagemakersdk.Client,
	name string,
	orch *smtypes.ClusterOrchestrator,
	groups ...smtypes.ClusterInstanceGroupSpecification,
) string {
	t.Helper()

	out, err := client.CreateCluster(t.Context(), &sagemakersdk.CreateClusterInput{
		ClusterName:          aws.String(name),
		Orchestrator:         orch,
		NodeProvisioningMode: smtypes.ClusterNodeProvisioningModeContinuous,
		InstanceGroups:       groups,
	})
	require.NoError(t, err)

	return aws.ToString(out.ClusterArn)
}

func testInstanceGroup(name string, count int32) smtypes.ClusterInstanceGroupSpecification {
	return smtypes.ClusterInstanceGroupSpecification{
		InstanceGroupName: aws.String(name),
		InstanceType:      smtypes.ClusterInstanceTypeMlP548xlarge,
		InstanceCount:     aws.Int32(count),
		ExecutionRole:     aws.String("arn:aws:iam::000000000000:role/hyperpod"),
		LifeCycleConfig: &smtypes.ClusterLifeCycleConfig{
			OnCreate:    aws.String("on_create.sh"),
			SourceS3Uri: aws.String("s3://bucket/lifecycle"),
		},
	}
}
