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

func slurmOrchestrator() *smtypes.ClusterOrchestrator {
	return &smtypes.ClusterOrchestrator{Slurm: &smtypes.ClusterOrchestratorSlurmConfig{}}
}

func eksOrchestrator() *smtypes.ClusterOrchestrator {
	return &smtypes.ClusterOrchestrator{Eks: &smtypes.ClusterOrchestratorEksConfig{
		ClusterArn: aws.String("arn:aws:eks:us-east-1:000000000000:cluster/e"),
	}}
}

func waitExtensionStatus(
	t *testing.T,
	client *sagemakersdk.Client,
	clusterARN, extARN string,
	want smtypes.ExtensionStatus,
) {
	t.Helper()

	eventually(t, func() bool {
		out, err := client.DescribeClusterExtension(t.Context(), &sagemakersdk.DescribeClusterExtensionInput{
			ClusterArn: aws.String(clusterARN), ExtensionArn: aws.String(extARN),
		})

		return err == nil && out.ExtensionDetails.Status == want
	})
}

func TestClusterExtensionLifecycle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		run  func(t *testing.T, client *sagemakersdk.Client, clusterARN string)
		name string
	}{
		{
			name: "create describe update delete",
			run: func(t *testing.T, client *sagemakersdk.Client, clusterARN string) {
				t.Helper()

				created, err := client.CreateClusterExtension(t.Context(), &sagemakersdk.CreateClusterExtensionInput{
					ClusterArn:    aws.String(clusterARN),
					ExtensionName: aws.String("sagemaker-observability"),
					ConfigurationValues: aws.String(
						`{"metricsProvider":{"nodeMetrics":{"level":"BASIC"},"region":"x"}}`,
					),
					Tags: []smtypes.Tag{{Key: aws.String("k"), Value: aws.String("v")}},
				})
				require.NoError(t, err)
				extARN := aws.ToString(created.ExtensionArn)

				waitExtensionStatus(t, client, clusterARN, extARN, smtypes.ExtensionStatusActive)

				_, err = client.UpdateClusterExtension(t.Context(), &sagemakersdk.UpdateClusterExtensionInput{
					ClusterArn:       aws.String(clusterARN),
					ExtensionArn:     aws.String(extARN),
					ExtensionVersion: aws.String("1.2.0"),
					ConfigurationValues: aws.String(
						`{"metricsProvider":{"nodeMetrics":{"level":"ADVANCED"},"region":null}}`,
					),
				})
				require.NoError(t, err)
				waitExtensionStatus(t, client, clusterARN, extARN, smtypes.ExtensionStatusActive)

				desc, err := client.DescribeClusterExtension(t.Context(), &sagemakersdk.DescribeClusterExtensionInput{
					ClusterArn: aws.String(clusterARN), ExtensionArn: aws.String(extARN),
				})
				require.NoError(t, err)
				assert.Equal(t, "1.2.0", aws.ToString(desc.ExtensionDetails.ExtensionVersion))
				assert.JSONEq(
					t,
					`{"metricsProvider":{"nodeMetrics":{"level":"ADVANCED"}}}`,
					aws.ToString(desc.ExtensionDetails.ConfigurationValues),
				)
				assert.EqualValues(t, 2, aws.ToInt32(desc.NodeSummary.ActiveCount))

				_, err = client.UpdateClusterExtension(t.Context(), &sagemakersdk.UpdateClusterExtensionInput{
					ClusterArn: aws.String(
						clusterARN,
					),
					ExtensionArn:     aws.String(extARN),
					ExtensionVersion: aws.String("1.1.0"),
				})
				requireAPIError(t, err, "ValidationException")

				list, err := client.ListClusterExtensions(
					t.Context(),
					&sagemakersdk.ListClusterExtensionsInput{ClusterArn: aws.String(clusterARN)},
				)
				require.NoError(t, err)
				require.Len(t, list.Extensions, 1)
				assert.Equal(t, "1.2.0", aws.ToString(list.Extensions[0].ExtensionVersion))

				tags, err := client.ListTags(t.Context(), &sagemakersdk.ListTagsInput{ResourceArn: aws.String(extARN)})
				require.NoError(t, err)
				assert.Len(t, tags.Tags, 1)

				del, err := client.DeleteClusterExtension(t.Context(), &sagemakersdk.DeleteClusterExtensionInput{
					ClusterArn: aws.String(clusterARN), ExtensionArn: aws.String(extARN),
				})
				require.NoError(t, err)
				assert.Equal(t, extARN, aws.ToString(del.ExtensionArn))

				eventually(t, func() bool {
					_, descErr := client.DescribeClusterExtension(
						t.Context(),
						&sagemakersdk.DescribeClusterExtensionInput{
							ClusterArn: aws.String(clusterARN), ExtensionArn: aws.String(extARN),
						},
					)

					return descErr != nil
				})
			},
		},
		{
			name: "one extension per name",
			run: func(t *testing.T, client *sagemakersdk.Client, clusterARN string) {
				t.Helper()

				in := &sagemakersdk.CreateClusterExtensionInput{
					ClusterArn: aws.String(clusterARN), ExtensionName: aws.String("obs"), ClientToken: aws.String("t"),
				}
				first, err := client.CreateClusterExtension(t.Context(), in)
				require.NoError(t, err)

				again, err := client.CreateClusterExtension(t.Context(), in)
				require.NoError(t, err)
				assert.Equal(t, aws.ToString(first.ExtensionArn), aws.ToString(again.ExtensionArn))

				in.ClientToken = aws.String("other")
				_, err = client.CreateClusterExtension(t.Context(), in)
				requireAPIError(t, err, "ResourceInUse")
			},
		},
		{
			name: "validation",
			run: func(t *testing.T, client *sagemakersdk.Client, clusterARN string) {
				t.Helper()

				_, err := client.CreateClusterExtension(t.Context(), &sagemakersdk.CreateClusterExtensionInput{
					ClusterArn: aws.String(
						clusterARN,
					),
					ExtensionName:    aws.String("obs"),
					ExtensionVersion: aws.String("v1"),
				})
				requireAPIError(t, err, "ValidationException")

				_, err = client.CreateClusterExtension(t.Context(), &sagemakersdk.CreateClusterExtensionInput{
					ClusterArn: aws.String(
						clusterARN,
					),
					ExtensionName:       aws.String("obs"),
					ConfigurationValues: aws.String("[1]"),
				})
				requireAPIError(t, err, "ValidationException")

				eks := createTestCluster(t, client, "eks", eksOrchestrator(), testInstanceGroup("g", 1))
				_, err = client.CreateClusterExtension(t.Context(), &sagemakersdk.CreateClusterExtensionInput{
					ClusterArn: aws.String(eks), ExtensionName: aws.String("obs"),
				})
				requireAPIError(t, err, "ValidationException")

				_, err = client.DescribeClusterExtension(t.Context(), &sagemakersdk.DescribeClusterExtensionInput{
					ClusterArn: aws.String(
						clusterARN,
					),
					ExtensionArn: aws.String("arn:aws:sagemaker:us-east-1:000000000000:cluster-extension/slurm/none"),
				})
				requireAPIError(t, err, "ResourceNotFound")
			},
		},
		{
			name: "deleting the cluster drops its extensions",
			run: func(t *testing.T, client *sagemakersdk.Client, clusterARN string) {
				t.Helper()

				created, err := client.CreateClusterExtension(t.Context(), &sagemakersdk.CreateClusterExtensionInput{
					ClusterArn: aws.String(clusterARN), ExtensionName: aws.String("obs"),
				})
				require.NoError(t, err)

				_, err = client.DeleteCluster(
					t.Context(),
					&sagemakersdk.DeleteClusterInput{ClusterName: aws.String(clusterARN)},
				)
				require.NoError(t, err)

				createTestCluster(t, client, "slurm", slurmOrchestrator(), testInstanceGroup("g", 2))

				_, err = client.DescribeClusterExtension(t.Context(), &sagemakersdk.DescribeClusterExtensionInput{
					ClusterArn: aws.String(clusterARN), ExtensionArn: created.ExtensionArn,
				})
				requireAPIError(t, err, "ResourceNotFound")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				client := newFastClient(t)
				tt.run(t, client, createTestCluster(t, client, "slurm", slurmOrchestrator(), testInstanceGroup("g", 2)))
			})
		})
	}
}

func TestClusterExtensionInstallingStatus(t *testing.T) {
	t.Parallel()

	_, client := newDelayedBackendClient(t, time.Hour)
	clusterARN := createTestCluster(t, client, "slurm", slurmOrchestrator(), testInstanceGroup("g", 2))

	created, err := client.CreateClusterExtension(t.Context(), &sagemakersdk.CreateClusterExtensionInput{
		ClusterArn: aws.String(clusterARN), ExtensionName: aws.String("obs"),
	})
	require.NoError(t, err)

	desc, err := client.DescribeClusterExtension(t.Context(), &sagemakersdk.DescribeClusterExtensionInput{
		ClusterArn: aws.String(clusterARN), ExtensionArn: created.ExtensionArn,
	})
	require.NoError(t, err)
	assert.Equal(t, smtypes.ExtensionStatusCreating, desc.ExtensionDetails.Status)
	assert.EqualValues(t, 2, aws.ToInt32(desc.NodeSummary.TotalCount))
	assert.EqualValues(t, 0, aws.ToInt32(desc.NodeSummary.ActiveCount))

	_, err = client.UpdateClusterExtension(t.Context(), &sagemakersdk.UpdateClusterExtensionInput{
		ClusterArn: aws.String(clusterARN), ExtensionArn: created.ExtensionArn, ExtensionVersion: aws.String("2.0.0"),
	})
	require.NoError(t, err)

	_, err = client.DeleteClusterExtension(t.Context(), &sagemakersdk.DeleteClusterExtensionInput{
		ClusterArn: aws.String(clusterARN), ExtensionArn: created.ExtensionArn,
	})
	require.NoError(t, err)

	_, err = client.UpdateClusterExtension(t.Context(), &sagemakersdk.UpdateClusterExtensionInput{
		ClusterArn: aws.String(clusterARN), ExtensionArn: created.ExtensionArn, ExtensionVersion: aws.String("3.0.0"),
	})
	requireAPIError(t, err, "ConflictException")
}
