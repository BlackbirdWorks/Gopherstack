package sagemaker_test

import (
	"testing"
	"testing/synctest"

	"github.com/aws/aws-sdk-go-v2/aws"
	sagemakersdk "github.com/aws/aws-sdk-go-v2/service/sagemaker"
	smtypes "github.com/aws/aws-sdk-go-v2/service/sagemaker/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/sagemaker"
)

const endpointPolicyDoc = `{"Version":"2012-10-17","Statement":[{"Effect":"Allow",` +
	`"Principal":{"AWS":"arn:aws:iam::111122223333:root"},"Action":"sagemaker:InvokeEndpoint","Resource":"*"}]}`

func TestEndpointPolicy(t *testing.T) {
	t.Parallel()

	tests := []struct {
		run  func(t *testing.T, bk *sagemaker.InMemoryBackend, client *sagemakersdk.Client, endpointARN string)
		name string
	}{
		{
			name: "put get replace delete",
			run: func(t *testing.T, _ *sagemaker.InMemoryBackend, client *sagemakersdk.Client, endpointARN string) {
				t.Helper()

				_, err := client.GetEndpointPolicy(
					t.Context(),
					&sagemakersdk.GetEndpointPolicyInput{EndpointName: aws.String("ep")},
				)
				requireAPIError(t, err, "ValidationException")

				put, err := client.PutEndpointPolicy(t.Context(), &sagemakersdk.PutEndpointPolicyInput{
					EndpointName: aws.String("ep"), ResourcePolicy: aws.String(endpointPolicyDoc),
				})
				require.NoError(t, err)
				assert.Equal(t, endpointARN, aws.ToString(put.EndpointArn))

				got, err := client.GetEndpointPolicy(
					t.Context(),
					&sagemakersdk.GetEndpointPolicyInput{EndpointName: aws.String("ep")},
				)
				require.NoError(t, err)
				assert.JSONEq(t, endpointPolicyDoc, aws.ToString(got.ResourcePolicy))
				assert.Equal(t, "ep", aws.ToString(got.EndpointName))

				replacement := `{"Statement":[]}`
				_, err = client.PutEndpointPolicy(t.Context(), &sagemakersdk.PutEndpointPolicyInput{
					EndpointName: aws.String("ep"), ResourcePolicy: aws.String(replacement),
				})
				require.NoError(t, err)

				got, err = client.GetEndpointPolicy(
					t.Context(),
					&sagemakersdk.GetEndpointPolicyInput{EndpointName: aws.String("ep")},
				)
				require.NoError(t, err)
				assert.Equal(t, replacement, aws.ToString(got.ResourcePolicy))

				for range 2 {
					_, err = client.DeleteEndpointPolicy(
						t.Context(),
						&sagemakersdk.DeleteEndpointPolicyInput{EndpointName: aws.String("ep")},
					)
					require.NoError(t, err)
				}

				_, err = client.GetEndpointPolicy(
					t.Context(),
					&sagemakersdk.GetEndpointPolicyInput{EndpointName: aws.String("ep")},
				)
				requireAPIError(t, err, "ValidationException")
			},
		},
		{
			name: "invalid document and missing endpoint",
			run: func(t *testing.T, _ *sagemaker.InMemoryBackend, client *sagemakersdk.Client, _ string) {
				t.Helper()

				_, err := client.PutEndpointPolicy(t.Context(), &sagemakersdk.PutEndpointPolicyInput{
					EndpointName: aws.String("ep"), ResourcePolicy: aws.String("not json"),
				})
				requireAPIError(t, err, "ValidationException")

				_, err = client.PutEndpointPolicy(t.Context(), &sagemakersdk.PutEndpointPolicyInput{
					EndpointName: aws.String("ghost"), ResourcePolicy: aws.String(endpointPolicyDoc),
				})
				requireAPIError(t, err, "ValidationException")
			},
		},
		{
			name: "policy dies with the endpoint",
			run: func(t *testing.T, bk *sagemaker.InMemoryBackend, client *sagemakersdk.Client, _ string) {
				t.Helper()

				_, err := client.PutEndpointPolicy(t.Context(), &sagemakersdk.PutEndpointPolicyInput{
					EndpointName: aws.String("ep"), ResourcePolicy: aws.String(endpointPolicyDoc),
				})
				require.NoError(t, err)

				_, err = client.DeleteEndpoint(
					t.Context(),
					&sagemakersdk.DeleteEndpointInput{EndpointName: aws.String("ep")},
				)
				require.NoError(t, err)

				_, err = client.PutEndpointPolicy(t.Context(), &sagemakersdk.PutEndpointPolicyInput{
					EndpointName: aws.String("ep"), ResourcePolicy: aws.String(endpointPolicyDoc),
				})
				requireAPIError(t, err, "ValidationException")

				eventually(t, func() bool {
					_, descErr := client.DescribeEndpoint(
						t.Context(),
						&sagemakersdk.DescribeEndpointInput{EndpointName: aws.String("ep")},
					)

					return descErr != nil
				})

				_, err = bk.CreateEndpointFSM(
					t.Context(),
					sagemaker.CreateEndpointOptions{Name: "ep", EndpointConfigName: "ep-config"},
				)
				require.NoError(t, err)

				eventually(t, func() bool {
					out, descErr := client.DescribeEndpoint(
						t.Context(),
						&sagemakersdk.DescribeEndpointInput{EndpointName: aws.String("ep")},
					)

					return descErr == nil && out.EndpointStatus == smtypes.EndpointStatusInService
				})

				_, err = client.GetEndpointPolicy(
					t.Context(),
					&sagemakersdk.GetEndpointPolicyInput{EndpointName: aws.String("ep")},
				)
				requireAPIError(t, err, "ValidationException")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				bk, client := newFastBackendClient(t)
				tt.run(t, bk, client, createTestEndpoint(t, bk, client, "ep"))
			})
		})
	}
}
