package sagemaker_test

import (
	"testing"
	"testing/synctest"

	"github.com/aws/aws-sdk-go-v2/aws"
	sagemakersdk "github.com/aws/aws-sdk-go-v2/service/sagemaker"
	smtypes "github.com/aws/aws-sdk-go-v2/service/sagemaker/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func listNodeIDs(t *testing.T, client *sagemakersdk.Client, cluster, group string) []string {
	t.Helper()

	out, err := client.ListClusterNodes(t.Context(), &sagemakersdk.ListClusterNodesInput{
		ClusterName: aws.String(cluster), InstanceGroupNameContains: aws.String(group),
	})
	require.NoError(t, err)

	ids := make([]string, 0, len(out.ClusterNodeSummaries))
	for _, n := range out.ClusterNodeSummaries {
		ids = append(ids, aws.ToString(n.InstanceId))
	}

	return ids
}

func TestClusterOperations(t *testing.T) {
	t.Parallel()

	tests := []struct {
		run  func(t *testing.T, client *sagemakersdk.Client)
		name string
	}{
		{
			name: "scaling recorded by update cluster",
			run: func(t *testing.T, client *sagemakersdk.Client) {
				t.Helper()

				clusterARN := createTestCluster(t, client, "c", eksOrchestrator(), testInstanceGroup("g", 1))

				_, err := client.UpdateCluster(t.Context(), &sagemakersdk.UpdateClusterInput{
					ClusterName: aws.String(
						"c",
					),
					InstanceGroups: []smtypes.ClusterInstanceGroupSpecification{testInstanceGroup("g", 3)},
				})
				require.NoError(t, err)

				list, err := client.ListClusterOperations(
					t.Context(),
					&sagemakersdk.ListClusterOperationsInput{ClusterName: aws.String("c")},
				)
				require.NoError(t, err)
				require.Len(t, list.ClusterOperationSummaries, 1)
				s := list.ClusterOperationSummaries[0]
				assert.Equal(t, clusterARN, aws.ToString(s.ClusterArn))
				assert.Equal(t, smtypes.ClusterOperationTypeScaling, s.Type)

				desc, err := client.DescribeClusterOperation(t.Context(), &sagemakersdk.DescribeClusterOperationInput{
					ClusterName: aws.String("c"), OperationId: s.OperationId,
				})
				require.NoError(t, err)
				require.Len(t, desc.ScalingDetails, 1)
				assert.EqualValues(t, 1, aws.ToInt32(desc.ScalingDetails[0].Original.CurrentCount))
				assert.EqualValues(t, 3, aws.ToInt32(desc.ScalingDetails[0].Desired.TargetCount))

				_, err = client.UpdateCluster(t.Context(), &sagemakersdk.UpdateClusterInput{
					ClusterName: aws.String(
						"c",
					),
					InstanceGroups: []smtypes.ClusterInstanceGroupSpecification{testInstanceGroup("g", 3)},
				})
				require.NoError(t, err)

				same, err := client.ListClusterOperations(t.Context(), &sagemakersdk.ListClusterOperationsInput{
					ClusterName: aws.String(
						"c",
					),
					Type:      smtypes.ClusterOperationTypeScaling,
					SortOrder: smtypes.SortOrderDescending,
				})
				require.NoError(t, err)
				assert.Len(t, same.ClusterOperationSummaries, 1, "an update that changes no counts records nothing")

				_, err = client.DescribeClusterOperation(t.Context(), &sagemakersdk.DescribeClusterOperationInput{
					ClusterName: aws.String("c"), OperationId: aws.String("nope"),
				})
				requireAPIError(t, err, "ResourceNotFound")
			},
		},
		{
			name: "deep health check recorded",
			run: func(t *testing.T, client *sagemakersdk.Client) {
				t.Helper()

				createTestCluster(t, client, "c", eksOrchestrator(), testInstanceGroup("g", 1))

				_, err := client.StartClusterHealthCheck(t.Context(), &sagemakersdk.StartClusterHealthCheckInput{
					ClusterName: aws.String("c"),
					DeepHealthCheckConfigurations: []smtypes.InstanceGroupHealthCheckConfiguration{
						{
							InstanceGroupName: aws.String(
								"g",
							),
							DeepHealthChecks: []smtypes.DeepHealthCheckType{smtypes.DeepHealthCheckTypeInstanceStress},
						},
					},
				})
				require.NoError(t, err)

				list, err := client.ListClusterOperations(t.Context(), &sagemakersdk.ListClusterOperationsInput{
					ClusterName: aws.String("c"), Type: smtypes.ClusterOperationTypeDhc,
				})
				require.NoError(t, err)
				require.Len(t, list.ClusterOperationSummaries, 1)

				eventually(t, func() bool {
					desc, descErr := client.DescribeClusterOperation(
						t.Context(),
						&sagemakersdk.DescribeClusterOperationInput{
							ClusterName: aws.String("c"), OperationId: list.ClusterOperationSummaries[0].OperationId,
						},
					)

					return descErr == nil && desc.Status == smtypes.ClusterOperationStatusDone &&
						len(desc.DeepHealthCheckDetails) == 1
				})
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				tt.run(t, newFastClient(t))
			})
		})
	}
}

func TestMoveClusterNodes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		run  func(t *testing.T, client *sagemakersdk.Client, src, dst string)
		name string
	}{
		{
			name: "by instance count across clusters",
			run: func(t *testing.T, client *sagemakersdk.Client, src, dst string) {
				t.Helper()

				out, err := client.MoveClusterNodes(t.Context(), &sagemakersdk.MoveClusterNodesInput{
					SourceClusterArn: aws.String(src), SourceInstanceGroupName: aws.String("g"),
					TargetClusterArn: aws.String(dst), TargetInstanceGroupName: aws.String("h"),
					InstanceCount: aws.Int32(2),
				})
				require.NoError(t, err)
				assert.Len(t, out.Successful, 2)

				assert.Len(t, listNodeIDs(t, client, "src", "g"), 1)

				ops, err := client.ListClusterOperations(
					t.Context(),
					&sagemakersdk.ListClusterOperationsInput{ClusterName: aws.String("dst")},
				)
				require.NoError(t, err)
				assert.Len(t, ops.ClusterOperationSummaries, 1)
			},
		},
		{
			name: "by node ids reports failures",
			run: func(t *testing.T, client *sagemakersdk.Client, src, _ string) {
				t.Helper()

				ids := listNodeIDs(t, client, "src", "g")
				require.NotEmpty(t, ids)

				out, err := client.MoveClusterNodes(t.Context(), &sagemakersdk.MoveClusterNodesInput{
					SourceClusterArn: aws.String(src), SourceInstanceGroupName: aws.String("g"),
					TargetClusterArn: aws.String(src), TargetInstanceGroupName: aws.String("h2"),
					NodeIds: []string{ids[0], "i-ghost"},
				})
				require.NoError(t, err)
				assert.Equal(t, []string{ids[0]}, out.Successful)
				require.Len(t, out.Failed, 1)
				assert.Equal(t, smtypes.MoveClusterNodesErrorCodeNodeIdNotFound, out.Failed[0].Code)
			},
		},
		{
			name: "by node logical ids",
			run: func(t *testing.T, client *sagemakersdk.Client, src, _ string) {
				t.Helper()

				ids := listNodeIDs(t, client, "src", "g")
				require.NotEmpty(t, ids)

				out, err := client.MoveClusterNodes(t.Context(), &sagemakersdk.MoveClusterNodesInput{
					SourceClusterArn: aws.String(src), SourceInstanceGroupName: aws.String("g"),
					TargetClusterArn: aws.String(src), TargetInstanceGroupName: aws.String("h2"),
					NodeLogicalIds: []string{ids[0], "ghost"},
				})
				require.NoError(t, err)
				assert.Empty(t, out.Successful)
				assert.Equal(t, []string{ids[0]}, out.SuccessfulNodeLogicalIds)
				require.Len(t, out.FailedNodeLogicalIds, 1)
				assert.Equal(t, "ghost", aws.ToString(out.FailedNodeLogicalIds[0].NodeLogicalId))
				assert.Equal(t, smtypes.MoveClusterNodesErrorCodeNodeIdNotFound, out.FailedNodeLogicalIds[0].Code)
			},
		},
		{
			name: "idempotent by client token",
			run: func(t *testing.T, client *sagemakersdk.Client, src, dst string) {
				t.Helper()

				in := &sagemakersdk.MoveClusterNodesInput{
					SourceClusterArn: aws.String(src), SourceInstanceGroupName: aws.String("g"),
					TargetClusterArn: aws.String(dst), TargetInstanceGroupName: aws.String("h"),
					InstanceCount: aws.Int32(1), ClientToken: aws.String("move-1"),
				}
				first, err := client.MoveClusterNodes(t.Context(), in)
				require.NoError(t, err)
				second, err := client.MoveClusterNodes(t.Context(), in)
				require.NoError(t, err)
				assert.Equal(t, first.Successful, second.Successful)
				assert.Len(t, listNodeIDs(t, client, "dst", "h"), 3)

				in.InstanceCount = aws.Int32(2)
				_, err = client.MoveClusterNodes(t.Context(), in)
				requireAPIError(t, err, "ValidationException")
			},
		},
		{
			name: "validation",
			run: func(t *testing.T, client *sagemakersdk.Client, src, dst string) {
				t.Helper()

				base := func() *sagemakersdk.MoveClusterNodesInput {
					return &sagemakersdk.MoveClusterNodesInput{
						SourceClusterArn: aws.String(src), SourceInstanceGroupName: aws.String("g"),
						TargetClusterArn: aws.String(dst), TargetInstanceGroupName: aws.String("h"),
						InstanceCount: aws.Int32(1),
					}
				}

				in := base()
				in.NodeIds = []string{"i-1"}
				_, err := client.MoveClusterNodes(t.Context(), in)
				requireAPIError(t, err, "ValidationException")

				in = base()
				in.InstanceCount = aws.Int32(10)
				_, err = client.MoveClusterNodes(t.Context(), in)
				requireAPIError(t, err, "ValidationException")

				in = base()
				in.TargetClusterArn, in.TargetInstanceGroupName = in.SourceClusterArn, in.SourceInstanceGroupName
				_, err = client.MoveClusterNodes(t.Context(), in)
				requireAPIError(t, err, "ValidationException")

				in = base()
				in.TargetInstanceGroupName = aws.String("missing")
				_, err = client.MoveClusterNodes(t.Context(), in)
				requireAPIError(t, err, "ResourceNotFound")

				in = base()
				in.InstanceCount = nil
				in.NodeLogicalIds = []string{"logical-1"}
				_, err = client.MoveClusterNodes(t.Context(), in)
				requireAPIError(t, err, "ValidationException")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				client := newFastClient(t)
				src := createTestCluster(
					t,
					client,
					"src",
					eksOrchestrator(),
					testInstanceGroup("g", 3),
					testInstanceGroup("h2", 1),
				)
				dst := createTestCluster(t, client, "dst", eksOrchestrator(), testInstanceGroup("h", 2))
				tt.run(t, client, src, dst)
			})
		})
	}
}
