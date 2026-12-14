package sagemaker_test

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	sagemakersdk "github.com/aws/aws-sdk-go-v2/service/sagemaker"
	smtypes "github.com/aws/aws-sdk-go-v2/service/sagemaker/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/sagemaker"
)

func routingTarget(name string, arns ...string) smtypes.RoutingTarget {
	dests := make([]smtypes.Destination, 0, len(arns))
	for _, a := range arns {
		dests = append(dests, smtypes.Destination{ResourceArn: aws.String(a)})
	}

	return smtypes.RoutingTarget{Name: aws.String(name), Destinations: dests}
}

func waitRouterStatus(t *testing.T, client *sagemakersdk.Client, name string) {
	t.Helper()

	eventually(t, func() bool {
		out, err := client.DescribeInferenceRouter(t.Context(), &sagemakersdk.DescribeInferenceRouterInput{
			InferenceRouterName: aws.String(name),
		})

		return err == nil && out.Status == smtypes.InferenceRouterStatusInService
	})
}

func TestInferenceRouterLifecycle(t *testing.T) {
	t.Parallel()

	const remoteARN = "arn:aws:sagemaker:us-west-2:111122223333:endpoint/remote"

	tests := []struct {
		run  func(t *testing.T, bk *sagemaker.InMemoryBackend, client *sagemakersdk.Client)
		name string
	}{
		{
			name: "routing status per destination",
			run: func(t *testing.T, bk *sagemaker.InMemoryBackend, client *sagemakersdk.Client) {
				t.Helper()

				live := createTestEndpoint(t, bk, client, "live")
				missing := "arn:aws:sagemaker:us-east-1:000000000000:endpoint/missing"

				created, err := client.CreateInferenceRouter(t.Context(), &sagemakersdk.CreateInferenceRouterInput{
					InferenceRouterName: aws.String("router"),
					RoutingTargets:      []smtypes.RoutingTarget{routingTarget("model-a", live, missing, remoteARN)},
					Tags:                []smtypes.Tag{{Key: aws.String("k"), Value: aws.String("v")}},
				})
				require.NoError(t, err)

				waitRouterStatus(t, client, "router")

				desc, err := client.DescribeInferenceRouter(t.Context(), &sagemakersdk.DescribeInferenceRouterInput{
					InferenceRouterName: aws.String("router"),
				})
				require.NoError(t, err)
				require.Len(t, desc.RoutingTargets, 1)
				assert.Equal(
					t,
					smtypes.InferenceRouterRoutingPreferenceLocalRegionFirst,
					desc.RoutingTargets[0].RoutingPreference,
				)

				got := map[string]smtypes.RoutingStatus{}
				for _, d := range desc.RoutingTargets[0].Destinations {
					got[aws.ToString(d.ResourceArn)] = d.RoutingStatus
				}

				assert.Equal(t, smtypes.RoutingStatusRoutable, got[live])
				assert.Equal(t, smtypes.RoutingStatusUnroutable, got[missing])
				assert.Equal(t, smtypes.RoutingStatusUnknown, got[remoteARN])

				tags, err := client.ListTags(
					t.Context(),
					&sagemakersdk.ListTagsInput{ResourceArn: created.InferenceRouterArn},
				)
				require.NoError(t, err)
				assert.Len(t, tags.Tags, 1)
			},
		},
		{
			name: "update replaces targets",
			run: func(t *testing.T, _ *sagemaker.InMemoryBackend, client *sagemakersdk.Client) {
				t.Helper()

				_, err := client.CreateInferenceRouter(t.Context(), &sagemakersdk.CreateInferenceRouterInput{
					InferenceRouterName: aws.String("router"),
					RoutingTargets:      []smtypes.RoutingTarget{routingTarget("a", remoteARN)},
				})
				require.NoError(t, err)

				waitRouterStatus(t, client, "router")

				_, err = client.UpdateInferenceRouter(t.Context(), &sagemakersdk.UpdateInferenceRouterInput{
					InferenceRouterName: aws.String("router"),
					RoutingTargets:      []smtypes.RoutingTarget{routingTarget("b", remoteARN)},
				})
				require.NoError(t, err)
				waitRouterStatus(t, client, "router")

				desc, err := client.DescribeInferenceRouter(t.Context(), &sagemakersdk.DescribeInferenceRouterInput{
					InferenceRouterName: aws.String("router"),
				})
				require.NoError(t, err)
				require.Len(t, desc.RoutingTargets, 1)
				assert.Equal(t, "b", aws.ToString(desc.RoutingTargets[0].Name))
			},
		},
		{
			name: "list and delete",
			run: func(t *testing.T, _ *sagemaker.InMemoryBackend, client *sagemakersdk.Client) {
				t.Helper()

				for _, n := range []string{"r1", "r2"} {
					_, err := client.CreateInferenceRouter(t.Context(), &sagemakersdk.CreateInferenceRouterInput{
						InferenceRouterName: aws.String(
							n,
						),
						RoutingTargets: []smtypes.RoutingTarget{routingTarget("a", remoteARN)},
					})
					require.NoError(t, err)
				}

				list, err := client.ListInferenceRouters(t.Context(), &sagemakersdk.ListInferenceRoutersInput{})
				require.NoError(t, err)
				assert.Len(t, list.InferenceRouters, 2)

				waitRouterStatus(t, client, "r1")

				_, err = client.DeleteInferenceRouter(
					t.Context(),
					&sagemakersdk.DeleteInferenceRouterInput{InferenceRouterName: aws.String("r1")},
				)
				require.NoError(t, err)

				eventually(t, func() bool {
					_, descErr := client.DescribeInferenceRouter(
						t.Context(),
						&sagemakersdk.DescribeInferenceRouterInput{
							InferenceRouterName: aws.String("r1"),
						},
					)

					return descErr != nil
				})

				_, err = client.DeleteInferenceRouter(
					t.Context(),
					&sagemakersdk.DeleteInferenceRouterInput{InferenceRouterName: aws.String("r1")},
				)
				requireAPIError(t, err, "ResourceNotFound")
			},
		},
		{
			name: "validation and duplicates",
			run: func(t *testing.T, _ *sagemaker.InMemoryBackend, client *sagemakersdk.Client) {
				t.Helper()

				_, err := client.CreateInferenceRouter(t.Context(), &sagemakersdk.CreateInferenceRouterInput{
					InferenceRouterName: aws.String("bad"),
					RoutingTargets:      []smtypes.RoutingTarget{routingTarget("a", "not-an-arn")},
				})
				requireAPIError(t, err, "ValidationException")

				_, err = client.CreateInferenceRouter(t.Context(), &sagemakersdk.CreateInferenceRouterInput{
					InferenceRouterName: aws.String("bad"),
					RoutingTargets: []smtypes.RoutingTarget{
						routingTarget("a", remoteARN),
						routingTarget("a", remoteARN),
					},
				})
				requireAPIError(t, err, "ValidationException")

				input := &sagemakersdk.CreateInferenceRouterInput{
					InferenceRouterName: aws.String(
						"dup",
					),
					RoutingTargets: []smtypes.RoutingTarget{routingTarget("a", remoteARN)},
				}
				_, err = client.CreateInferenceRouter(t.Context(), input)
				require.NoError(t, err)

				input.ClientToken = aws.String("different-token")
				_, err = client.CreateInferenceRouter(t.Context(), input)
				requireAPIError(t, err, "ResourceInUse")
			},
		},
		{
			name: "same token returns original",
			run: func(t *testing.T, _ *sagemaker.InMemoryBackend, client *sagemakersdk.Client) {
				t.Helper()

				input := &sagemakersdk.CreateInferenceRouterInput{
					InferenceRouterName: aws.String("idem"), ClientToken: aws.String("tok"),
					RoutingTargets: []smtypes.RoutingTarget{routingTarget("a", remoteARN)},
				}
				first, err := client.CreateInferenceRouter(t.Context(), input)
				require.NoError(t, err)

				second, err := client.CreateInferenceRouter(t.Context(), input)
				require.NoError(t, err)
				assert.Equal(t, aws.ToString(first.InferenceRouterArn), aws.ToString(second.InferenceRouterArn))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				bk, client := newFastBackendClient(t)
				tt.run(t, bk, client)
			})
		})
	}
}

func TestInferenceRouterBusyConflicts(t *testing.T) {
	t.Parallel()

	_, client := newDelayedBackendClient(t, time.Hour)
	targets := []smtypes.RoutingTarget{routingTarget("a", "arn:aws:sagemaker:us-west-2:111122223333:endpoint/remote")}

	_, err := client.CreateInferenceRouter(t.Context(), &sagemakersdk.CreateInferenceRouterInput{
		InferenceRouterName: aws.String("router"), RoutingTargets: targets,
	})
	require.NoError(t, err)

	desc, err := client.DescribeInferenceRouter(
		t.Context(),
		&sagemakersdk.DescribeInferenceRouterInput{InferenceRouterName: aws.String("router")},
	)
	require.NoError(t, err)
	assert.Equal(t, smtypes.InferenceRouterStatusCreating, desc.Status)

	_, err = client.UpdateInferenceRouter(t.Context(), &sagemakersdk.UpdateInferenceRouterInput{
		InferenceRouterName: aws.String("router"), RoutingTargets: targets,
	})
	requireAPIError(t, err, "ConflictException")

	_, err = client.DeleteInferenceRouter(
		t.Context(),
		&sagemakersdk.DeleteInferenceRouterInput{InferenceRouterName: aws.String("router")},
	)
	requireAPIError(t, err, "ConflictException")
}
