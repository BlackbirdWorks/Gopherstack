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
)

const gatewayRole = "arn:aws:iam::000000000000:role/gateway"

func gatewayMember(clusterARN, name string) smtypes.GlobalInferenceGatewayMember {
	return smtypes.GlobalInferenceGatewayMember{
		ClusterArn: aws.String(clusterARN), Name: aws.String(name), Namespace: aws.String("inference"),
	}
}

func weights(e, k, q, p float32) *smtypes.GlobalInferenceGatewayRouting {
	return &smtypes.GlobalInferenceGatewayRouting{Weights: &smtypes.GlobalInferenceGatewayRoutingWeights{
		ErrorRate: aws.Float32(
			e,
		),
		KVHeadroom:      aws.Float32(k),
		QueueDepth:      aws.Float32(q),
		RegionProximity: aws.Float32(p),
	}}
}

func waitGatewayActive(t *testing.T, client *sagemakersdk.Client) {
	t.Helper()

	eventually(t, func() bool {
		out, err := client.DescribeGlobalInferenceGateway(
			t.Context(),
			&sagemakersdk.DescribeGlobalInferenceGatewayInput{
				Identifier: aws.String("gw"),
			},
		)

		return err == nil && out.Status == smtypes.GlobalInferenceGatewayStatusActive
	})
}

func TestGlobalInferenceGatewayLifecycle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		run  func(t *testing.T, client *sagemakersdk.Client, c1, c2 string)
		name string
	}{
		{
			name: "create describe list update delete",
			run: func(t *testing.T, client *sagemakersdk.Client, c1, _ string) {
				t.Helper()

				created, err := client.CreateGlobalInferenceGateway(
					t.Context(),
					&sagemakersdk.CreateGlobalInferenceGatewayInput{
						Name: aws.String("gw"), ExecutionRoleArn: aws.String(gatewayRole),
						Gateways: []smtypes.GlobalInferenceGatewayMember{gatewayMember(c1, "g1")},
						Tags:     []smtypes.Tag{{Key: aws.String("k"), Value: aws.String("v")}},
					},
				)
				require.NoError(t, err)
				assert.Equal(t, smtypes.GlobalInferenceGatewayStatusCreating, created.Status)
				assert.Len(t, aws.ToString(created.Id), 12)
				require.NotNil(t, created.Routing)

				waitGatewayActive(t, client)

				byARN, err := client.DescribeGlobalInferenceGateway(
					t.Context(),
					&sagemakersdk.DescribeGlobalInferenceGatewayInput{
						Identifier: created.Arn,
					},
				)
				require.NoError(t, err)
				assert.Equal(t, gatewayRole, aws.ToString(byARN.ExecutionRoleArn))

				list, err := client.ListGlobalInferenceGateways(
					t.Context(),
					&sagemakersdk.ListGlobalInferenceGatewaysInput{
						Filters: []smtypes.GlobalInferenceGatewayFilter{{
							Name: smtypes.GlobalInferenceGatewayFilterNameStatus, Value: aws.String("ACTIVE"),
						}},
					},
				)
				require.NoError(t, err)
				require.Len(t, list.GlobalInferenceGatewaySummaries, 1)

				tags, err := client.ListTags(t.Context(), &sagemakersdk.ListTagsInput{ResourceArn: created.Arn})
				require.NoError(t, err)
				assert.Len(t, tags.Tags, 1)

				updated, err := client.UpdateGlobalInferenceGateway(
					t.Context(),
					&sagemakersdk.UpdateGlobalInferenceGatewayInput{
						Identifier: created.Id, Routing: weights(0.4, 0.3, 0.2, 0.1),
					},
				)
				require.NoError(t, err)
				assert.Equal(t, smtypes.GlobalInferenceGatewayStatusUpdating, updated.Status)
				waitGatewayActive(t, client)

				_, err = client.DeleteGlobalInferenceGateway(
					t.Context(),
					&sagemakersdk.DeleteGlobalInferenceGatewayInput{
						Identifier: aws.String("gw"),
					},
				)
				require.NoError(t, err)

				eventually(t, func() bool {
					_, descErr := client.DescribeGlobalInferenceGateway(
						t.Context(),
						&sagemakersdk.DescribeGlobalInferenceGatewayInput{
							Identifier: aws.String("gw"),
						},
					)

					return descErr != nil
				})
			},
		},
		{
			name: "validation",
			run: func(t *testing.T, client *sagemakersdk.Client, c1, _ string) {
				t.Helper()

				base := func() *sagemakersdk.CreateGlobalInferenceGatewayInput {
					return &sagemakersdk.CreateGlobalInferenceGatewayInput{
						Name: aws.String("v"), ExecutionRoleArn: aws.String(gatewayRole),
						Gateways: []smtypes.GlobalInferenceGatewayMember{gatewayMember(c1, "g1")},
					}
				}

				bad := base()
				bad.Routing = weights(0.5, 0.5, 0.5, 0.5)
				_, err := client.CreateGlobalInferenceGateway(t.Context(), bad)
				requireAPIError(t, err, "ValidationException")

				bad = base()
				bad.Name = aws.String("abcdefghij12")
				_, err = client.CreateGlobalInferenceGateway(t.Context(), bad)
				requireAPIError(t, err, "ValidationException")

				bad = base()
				bad.Gateways = []smtypes.GlobalInferenceGatewayMember{}
				_, err = client.CreateGlobalInferenceGateway(t.Context(), bad)
				requireAPIError(t, err, "ValidationException")

				bad = base()
				bad.Gateways = []smtypes.GlobalInferenceGatewayMember{gatewayMember(c1+"-missing", "g1")}
				_, err = client.CreateGlobalInferenceGateway(t.Context(), bad)
				require.Error(t, err)
			},
		},
		{
			name: "member add remove",
			run: func(t *testing.T, client *sagemakersdk.Client, c1, c2 string) {
				t.Helper()

				_, err := client.CreateGlobalInferenceGateway(
					t.Context(),
					&sagemakersdk.CreateGlobalInferenceGatewayInput{
						Name: aws.String("gw"), ExecutionRoleArn: aws.String(gatewayRole),
						Gateways: []smtypes.GlobalInferenceGatewayMember{gatewayMember(c1, "g1")},
					},
				)
				require.NoError(t, err)
				waitGatewayActive(t, client)

				m2 := gatewayMember(c2, "g2")
				added, err := client.AddInferenceGateway(t.Context(), &sagemakersdk.AddInferenceGatewayInput{
					Identifier: aws.String("gw"), ClusterArn: m2.ClusterArn, Name: m2.Name, Namespace: m2.Namespace,
				})
				require.NoError(t, err)
				assert.Equal(t, smtypes.GlobalInferenceGatewayMemberStatusAdding, added.Status)

				waitGatewayActive(t, client)

				members, err := client.ListInferenceGateways(t.Context(), &sagemakersdk.ListInferenceGatewaysInput{
					Identifier: aws.String("gw"),
				})
				require.NoError(t, err)
				require.Len(t, members.InferenceGatewaySummaries, 2)
				assert.Equal(t, "g1", aws.ToString(members.InferenceGatewaySummaries[0].Name))
				assert.Equal(
					t,
					smtypes.GlobalInferenceGatewayMemberStatusActive,
					members.InferenceGatewaySummaries[1].Status,
				)

				removed, err := client.RemoveInferenceGateway(t.Context(), &sagemakersdk.RemoveInferenceGatewayInput{
					Identifier: aws.String("gw"), ClusterArn: m2.ClusterArn, Name: m2.Name, Namespace: m2.Namespace,
				})
				require.NoError(t, err)
				assert.Equal(t, smtypes.GlobalInferenceGatewayMemberStatusRemoving, removed.Status)
				waitGatewayActive(t, client)

				m1 := gatewayMember(c1, "g1")
				_, err = client.RemoveInferenceGateway(t.Context(), &sagemakersdk.RemoveInferenceGatewayInput{
					Identifier: aws.String("gw"), ClusterArn: m1.ClusterArn, Name: m1.Name, Namespace: m1.Namespace,
				})
				requireAPIError(t, err, "ValidationException")

				absent, err := client.RemoveInferenceGateway(t.Context(), &sagemakersdk.RemoveInferenceGatewayInput{
					Identifier: aws.String("gw"), ClusterArn: m2.ClusterArn, Name: m2.Name, Namespace: m2.Namespace,
				})
				require.NoError(t, err)
				assert.Empty(t, absent.Status)
			},
		},
		{
			name: "member owned by another gateway",
			run: func(t *testing.T, client *sagemakersdk.Client, c1, _ string) {
				t.Helper()

				for _, name := range []string{"first", "second"} {
					_, err := client.CreateGlobalInferenceGateway(
						t.Context(),
						&sagemakersdk.CreateGlobalInferenceGatewayInput{
							Name: aws.String(name), ExecutionRoleArn: aws.String(gatewayRole),
							Gateways: []smtypes.GlobalInferenceGatewayMember{gatewayMember(c1, "shared")},
						},
					)
					if name == "first" {
						require.NoError(t, err)
					} else {
						requireAPIError(t, err, "ResourceInUse")
					}
				}
			},
		},
		{
			name: "delete missing is idempotent",
			run: func(t *testing.T, client *sagemakersdk.Client, _, _ string) {
				t.Helper()

				out, err := client.DeleteGlobalInferenceGateway(
					t.Context(),
					&sagemakersdk.DeleteGlobalInferenceGatewayInput{
						Identifier: aws.String("ghost"),
					},
				)
				require.NoError(t, err)
				assert.Equal(t, "ghost", aws.ToString(out.Name))
				assert.Nil(t, out.Arn)

				out, err = client.DeleteGlobalInferenceGateway(
					t.Context(),
					&sagemakersdk.DeleteGlobalInferenceGatewayInput{
						Identifier: aws.String("abcdefghij12"),
					},
				)
				require.NoError(t, err)
				assert.Equal(t, "abcdefghij12", aws.ToString(out.Id))
				assert.NotNil(t, out.Arn)

				_, err = client.DescribeGlobalInferenceGateway(
					t.Context(),
					&sagemakersdk.DescribeGlobalInferenceGatewayInput{
						Identifier: aws.String("ghost"),
					},
				)
				requireAPIError(t, err, "ResourceNotFound")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				client := newFastClient(t)
				slurm := &smtypes.ClusterOrchestrator{
					Eks: &smtypes.ClusterOrchestratorEksConfig{
						ClusterArn: aws.String("arn:aws:eks:us-east-1:000000000000:cluster/e"),
					},
				}
				c1 := createTestCluster(t, client, "c1", slurm, testInstanceGroup("g", 1))
				c2 := createTestCluster(t, client, "c2", slurm, testInstanceGroup("g", 1))
				tt.run(t, client, c1, c2)
			})
		})
	}
}

func TestGlobalInferenceGatewayBusyConflicts(t *testing.T) {
	t.Parallel()

	_, client := newDelayedBackendClient(t, time.Hour)
	eks := &smtypes.ClusterOrchestrator{
		Eks: &smtypes.ClusterOrchestratorEksConfig{
			ClusterArn: aws.String("arn:aws:eks:us-east-1:000000000000:cluster/e"),
		},
	}
	c1 := createTestCluster(t, client, "c1", eks, testInstanceGroup("g", 1))
	c2 := createTestCluster(t, client, "c2", eks, testInstanceGroup("g", 1))

	_, err := client.CreateGlobalInferenceGateway(t.Context(), &sagemakersdk.CreateGlobalInferenceGatewayInput{
		Name: aws.String("gw"), ExecutionRoleArn: aws.String(gatewayRole),
		Gateways: []smtypes.GlobalInferenceGatewayMember{gatewayMember(c1, "g1")},
	})
	require.NoError(t, err)

	m2 := gatewayMember(c2, "g2")
	_, err = client.AddInferenceGateway(t.Context(), &sagemakersdk.AddInferenceGatewayInput{
		Identifier: aws.String("gw"), ClusterArn: m2.ClusterArn, Name: m2.Name, Namespace: m2.Namespace,
	})
	requireAPIError(t, err, "ConflictException")

	_, err = client.UpdateGlobalInferenceGateway(t.Context(), &sagemakersdk.UpdateGlobalInferenceGatewayInput{
		Identifier: aws.String("gw"), Routing: weights(0.25, 0.25, 0.25, 0.25),
	})
	requireAPIError(t, err, "ConflictException")
}
