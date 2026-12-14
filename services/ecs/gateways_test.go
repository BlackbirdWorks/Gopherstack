package ecs_test

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	ecssdk "github.com/aws/aws-sdk-go-v2/service/ecs"
	ecstypes "github.com/aws/aws-sdk-go-v2/service/ecs/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/ecs"
)

const gatewayTestRole = "arn:aws:iam::000000000000:role/gateway-infra"

func gatewayInput(name string) *ecssdk.CreateGatewayInput {
	return &ecssdk.CreateGatewayInput{
		Name:                  aws.String(name),
		InfrastructureRoleArn: aws.String(gatewayTestRole),
		DeletionProtection:    aws.Bool(false),
		Configuration:         &ecstypes.GatewayConfigurationMemberHostSharedAlb{},
	}
}

func createGatewayForTest(t *testing.T, client *ecssdk.Client, name string) string {
	t.Helper()

	out, err := client.CreateGateway(t.Context(), gatewayInput(name))
	require.NoError(t, err)

	return aws.ToString(out.GatewayArn)
}

func TestGateway_Lifecycle(t *testing.T) {
	t.Parallel()

	client := newTestECSClient(t, newTestHandler(t))
	ctx := t.Context()

	in := gatewayInput("edge")
	in.DeletionProtection = nil
	in.Tags = []ecstypes.Tag{{Key: aws.String("team"), Value: aws.String("net")}}
	in.Configuration = &ecstypes.GatewayConfigurationMemberHostSharedAlb{Value: ecstypes.HostSharedAlbConfiguration{
		Scheme: ecstypes.GatewayElbSchemeInternal,
		AccessLogs: &ecstypes.GatewayElbAccessLogConfiguration{
			Destination: &ecstypes.GatewayElbAccessLogDestinationMemberS3{
				Value: ecstypes.GatewayElbAccessLogS3Destination{Bucket: aws.String("logs"), Prefix: aws.String("gw")},
			},
		},
	}}

	created, err := client.CreateGateway(ctx, in)
	require.NoError(t, err)
	assert.Equal(t, ecstypes.GatewayStatusActive, created.Status)
	assert.Equal(t, "edge", aws.ToString(created.Name))
	assert.Contains(t, aws.ToString(created.GatewayArn), ":gateway/edge")

	got, err := client.DescribeGateway(ctx, &ecssdk.DescribeGatewayInput{Gateway: created.GatewayArn})
	require.NoError(t, err)
	gw := got.Gateway
	assert.True(t, aws.ToBool(gw.DeletionProtection))
	assert.Equal(t, ecstypes.AccessTypePrivate, gw.AccessType)
	assert.Equal(t, ecstypes.PropagateGatewayTagsGateway, gw.PropagateTags)
	assert.Equal(t, gatewayTestRole, aws.ToString(gw.InfrastructureRoleArn))
	require.NotNil(t, gw.CreatedAt)
	require.Len(t, gw.Tags, 1)

	alb, ok := gw.Configuration.(*ecstypes.DescribeGatewayConfigurationMemberHostSharedAlb)
	require.True(t, ok)
	assert.EqualValues(t, 10, aws.ToInt32(alb.Value.MaxAlbCount))
	assert.EqualValues(t, 443, aws.ToInt32(alb.Value.Port))
	assert.EqualValues(t, 0, aws.ToInt32(alb.Value.CurrentAlbCount))
	assert.Equal(t, ecstypes.GatewayAlbProtocolHttps, alb.Value.Protocol)
	assert.Equal(t, ecstypes.GatewayAlbDesyncMitigationModeDefensive, alb.Value.HttpDesync)
	assert.Equal(t, ecstypes.GatewayElbIpAddressTypeDualstack, alb.Value.NetworkConfiguration.IpAddressType)
	s3, ok := alb.Value.AccessLogs.Destination.(*ecstypes.GatewayElbAccessLogDestinationMemberS3)
	require.True(t, ok)
	assert.Equal(t, "logs", aws.ToString(s3.Value.Bucket))

	upd, err := client.UpdateGateway(ctx, &ecssdk.UpdateGatewayInput{
		Gateway:            created.GatewayArn,
		DeletionProtection: aws.Bool(false),
		Configuration: &ecstypes.UpdateGatewayConfigurationMemberHostSharedAlb{
			Value: ecstypes.UpdateGatewayAlbConfiguration{
				MaxAlbCount: aws.Int32(3),
				HttpDesync:  ecstypes.GatewayAlbDesyncMitigationModeStrictest,
			},
		},
	})
	require.NoError(t, err)
	assert.Equal(t, ecstypes.GatewayStatusUpdateInProgress, upd.Status)

	got, err = client.DescribeGateway(ctx, &ecssdk.DescribeGatewayInput{Gateway: aws.String("edge")})
	require.NoError(t, err)
	alb = got.Gateway.Configuration.(*ecstypes.DescribeGatewayConfigurationMemberHostSharedAlb)
	assert.EqualValues(t, 3, aws.ToInt32(alb.Value.MaxAlbCount))
	assert.Equal(t, ecstypes.GatewayAlbDesyncMitigationModeStrictest, alb.Value.HttpDesync)
	assert.False(t, aws.ToBool(got.Gateway.DeletionProtection))

	list, err := client.ListGateways(ctx, &ecssdk.ListGatewaysInput{Names: []string{"edge", "other"}})
	require.NoError(t, err)
	require.Len(t, list.Gateways, 1)
	assert.Equal(t, "edge", aws.ToString(list.Gateways[0].Name))

	none, err := client.ListGateways(
		ctx,
		&ecssdk.ListGatewaysInput{Status: []ecstypes.GatewayStatus{ecstypes.GatewayStatusActive}},
	)
	require.NoError(t, err)
	assert.Empty(t, none.Gateways)

	res, err := client.DescribeGatewayResources(ctx, &ecssdk.DescribeGatewayResourcesInput{Gateway: created.GatewayArn})
	require.NoError(t, err)
	assert.Equal(t, aws.ToString(created.GatewayArn), aws.ToString(res.GatewayResources.GatewayArn))
}

func TestGateway_ConflictAndDelete(t *testing.T) {
	t.Parallel()

	client := newTestECSClient(t, newTestHandler(t))
	ctx := t.Context()
	createGatewayForTest(t, client, "gw")

	del, err := client.DeleteGateway(ctx, &ecssdk.DeleteGatewayInput{Gateway: aws.String("gw")})
	require.NoError(t, err)
	assert.Equal(t, ecstypes.GatewayStatusDeleted, del.Status)

	_, err = client.DescribeGateway(ctx, &ecssdk.DescribeGatewayInput{Gateway: aws.String("gw")})

	var nf *ecstypes.GatewayNotFoundException
	require.ErrorAs(t, err, &nf)
}

func TestGateway_Errors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		call func(t *testing.T, c *ecssdk.Client) error
		name string
		want string
	}{
		{
			name: "bad name",
			call: func(t *testing.T, c *ecssdk.Client) error {
				t.Helper()
				in := gatewayInput("bad name!")
				_, err := c.CreateGateway(t.Context(), in)

				return err
			},
			want: "InvalidParameterException",
		},
		{
			name: "bad role",
			call: func(t *testing.T, c *ecssdk.Client) error {
				t.Helper()
				in := gatewayInput("g")
				in.InfrastructureRoleArn = aws.String("not-an-arn")
				_, err := c.CreateGateway(t.Context(), in)

				return err
			},
			want: "InvalidParameterException",
		},
		{
			name: "bad port",
			call: func(t *testing.T, c *ecssdk.Client) error {
				t.Helper()
				in := gatewayInput("g")
				in.Configuration = &ecstypes.GatewayConfigurationMemberHostSharedAlb{
					Value: ecstypes.HostSharedAlbConfiguration{Port: aws.Int32(80)},
				}
				_, err := c.CreateGateway(t.Context(), in)

				return err
			},
			want: "InvalidParameterException",
		},
		{
			name: "duplicate",
			call: func(t *testing.T, c *ecssdk.Client) error {
				t.Helper()
				createGatewayForTest(t, c, "dup")
				_, err := c.CreateGateway(t.Context(), gatewayInput("dup"))

				return err
			},
			want: "ConflictException",
		},
		{
			name: "protected delete",
			call: func(t *testing.T, c *ecssdk.Client) error {
				t.Helper()
				in := gatewayInput("prot")
				in.DeletionProtection = aws.Bool(true)
				_, err := c.CreateGateway(t.Context(), in)
				require.NoError(t, err)
				_, err = c.DeleteGateway(t.Context(), &ecssdk.DeleteGatewayInput{Gateway: aws.String("prot")})

				return err
			},
			want: "InvalidParameterException",
		},
		{
			name: "update missing",
			call: func(t *testing.T, c *ecssdk.Client) error {
				t.Helper()
				_, err := c.UpdateGateway(t.Context(), &ecssdk.UpdateGatewayInput{Gateway: aws.String("nope")})

				return err
			},
			want: "GatewayNotFoundException",
		},
		{
			name: "associate missing cluster",
			call: func(t *testing.T, c *ecssdk.Client) error {
				t.Helper()
				createGatewayForTest(t, c, "g")
				_, err := c.AssociateGatewayWithCluster(t.Context(), &ecssdk.AssociateGatewayWithClusterInput{
					Cluster: aws.String("nope"), Gateway: aws.String("g"),
				})

				return err
			},
			want: "ClusterNotFoundException",
		},
		{
			name: "disassociate unassociated",
			call: func(t *testing.T, c *ecssdk.Client) error {
				t.Helper()
				createGatewayForTest(t, c, "g")
				_, err := c.CreateCluster(t.Context(), &ecssdk.CreateClusterInput{ClusterName: aws.String("default")})
				require.NoError(t, err)
				_, err = c.DisassociateGatewayFromCluster(t.Context(), &ecssdk.DisassociateGatewayFromClusterInput{
					Cluster: aws.String("default"), Gateway: aws.String("g"),
				})

				return err
			},
			want: "ResourceNotFoundException",
		},
		{
			name: "describe missing route",
			call: func(t *testing.T, c *ecssdk.Client) error {
				t.Helper()
				_, err := c.DescribeGatewayRoute(t.Context(), &ecssdk.DescribeGatewayRouteInput{
					GatewayRouteArn: aws.String("arn:aws:ecs:us-east-1:000000000000:gateway-route/g/abc"),
				})

				return err
			},
			want: "ResourceNotFoundException",
		},
		{
			name: "too many names",
			call: func(t *testing.T, c *ecssdk.Client) error {
				t.Helper()
				_, err := c.ListGateways(t.Context(), &ecssdk.ListGatewaysInput{
					Names: []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11"},
				})

				return err
			},
			want: "InvalidParameterException",
		},
		{
			name: "too many connectors",
			call: func(t *testing.T, c *ecssdk.Client) error {
				t.Helper()
				_, err := c.CreateService(t.Context(), &ecssdk.CreateServiceInput{
					ServiceName: aws.String("s"), TaskDefinition: aws.String("x"),
					GatewayConnectors: []ecstypes.GatewayConnector{
						{PortName: aws.String("a")}, {PortName: aws.String("b")},
					},
				})

				return err
			},
			want: "InvalidParameterException",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := tc.call(t, newTestECSClient(t, newTestHandler(t)))
			require.Error(t, err)

			var apiErr interface{ ErrorCode() string }
			require.ErrorAs(t, err, &apiErr)
			assert.Equal(t, tc.want, apiErr.ErrorCode())
		})
	}
}

func TestGateway_RoutesFollowServices(t *testing.T) {
	t.Parallel()

	h := newTestHandler(t)
	client := newTestECSClient(t, h)
	ctx := t.Context()

	_, err := client.CreateCluster(ctx, &ecssdk.CreateClusterInput{ClusterName: aws.String("c1")})
	require.NoError(t, err)

	gwArn := createGatewayForTest(t, client, "gw")
	taskDef := registerTestTaskDef(t, h, "web")

	assoc, err := client.AssociateGatewayWithCluster(ctx, &ecssdk.AssociateGatewayWithClusterInput{
		Cluster: aws.String("c1"), Gateway: aws.String("gw"),
	})
	require.NoError(t, err)
	assert.Equal(t, ecstypes.GatewayClusterAssociationStatusActive, assoc.Status)
	assert.Equal(t, gwArn, aws.ToString(assoc.GatewayArn))

	again, err := client.AssociateGatewayWithCluster(ctx, &ecssdk.AssociateGatewayWithClusterInput{
		Cluster: aws.String("c1"), Gateway: aws.String("gw"),
	})
	require.NoError(t, err)
	assert.Equal(t, ecstypes.GatewayClusterAssociationStatusActive, again.Status)

	routes, err := client.ListGatewayRoutes(ctx, &ecssdk.ListGatewayRoutesInput{})
	require.NoError(t, err)
	assert.Empty(t, routes.GatewayRoutes)

	svc, err := client.CreateService(ctx, &ecssdk.CreateServiceInput{
		Cluster: aws.String("c1"), ServiceName: aws.String("web"), TaskDefinition: aws.String(taskDef),
		GatewayConnectors: []ecstypes.GatewayConnector{{PortName: aws.String("http")}},
	})
	require.NoError(t, err)

	routes, err = client.ListGatewayRoutes(ctx, &ecssdk.ListGatewayRoutesInput{Gateway: aws.String("gw")})
	require.NoError(t, err)
	require.Len(t, routes.GatewayRoutes, 1)
	summary := routes.GatewayRoutes[0]
	assert.Equal(t, aws.ToString(svc.Service.ServiceArn), aws.ToString(summary.ServiceArn))
	assert.Equal(t, "http", aws.ToString(summary.ServiceContainerPortName))
	assert.Equal(t, ecstypes.GatewayRouteStatusActive, summary.Status)
	assert.Equal(t, gwArn, aws.ToString(summary.GatewayArn))

	described, err := client.DescribeGatewayRoute(
		ctx,
		&ecssdk.DescribeGatewayRouteInput{GatewayRouteArn: summary.GatewayRouteArn},
	)
	require.NoError(t, err)
	assert.Equal(t, aws.ToString(summary.GatewayRouteArn), aws.ToString(described.GatewayRoute.GatewayRouteArn))

	filters := []struct {
		in   *ecssdk.ListGatewayRoutesInput
		name string
		want int
	}{
		{name: "service", in: &ecssdk.ListGatewayRoutesInput{Service: aws.String("web")}, want: 1},
		{name: "other service", in: &ecssdk.ListGatewayRoutesInput{Service: aws.String("api")}, want: 0},
		{name: "port", in: &ecssdk.ListGatewayRoutesInput{ServiceContainerPortName: aws.String("http")}, want: 1},
		{name: "other port", in: &ecssdk.ListGatewayRoutesInput{ServiceContainerPortName: aws.String("grpc")}, want: 0},
		{name: "cluster", in: &ecssdk.ListGatewayRoutesInput{Cluster: aws.String("c1")}, want: 1},
		{
			name: "status",
			in: &ecssdk.ListGatewayRoutesInput{
				Status: []ecstypes.GatewayRouteStatus{ecstypes.GatewayRouteStatusDeleteInProgress},
			},
			want: 0,
		},
	}

	for _, f := range filters {
		out, ferr := client.ListGatewayRoutes(ctx, f.in)
		require.NoError(t, ferr, f.name)
		assert.Len(t, out.GatewayRoutes, f.want, f.name)
	}

	deployments, err := client.ListServiceDeployments(ctx, &ecssdk.ListServiceDeploymentsInput{
		Cluster: aws.String("c1"), Service: svc.Service.ServiceArn,
	})
	require.NoError(t, err)
	require.NotEmpty(t, deployments.ServiceDeployments)

	revs, err := client.DescribeServiceRevisions(ctx, &ecssdk.DescribeServiceRevisionsInput{
		ServiceRevisionArns: []string{aws.ToString(deployments.ServiceDeployments[0].TargetServiceRevisionArn)},
	})
	require.NoError(t, err)
	require.Len(t, revs.ServiceRevisions, 1)
	require.Len(t, revs.ServiceRevisions[0].GatewayConnectors, 1)
	assert.Equal(t, "http", aws.ToString(revs.ServiceRevisions[0].GatewayConnectors[0].PortName))

	_, err = client.DeleteGateway(ctx, &ecssdk.DeleteGatewayInput{Gateway: aws.String("gw")})
	var conflict *ecstypes.ConflictException
	require.ErrorAs(t, err, &conflict)

	dis, err := client.DisassociateGatewayFromCluster(ctx, &ecssdk.DisassociateGatewayFromClusterInput{
		Cluster: aws.String("c1"), Gateway: aws.String("gw"),
	})
	require.NoError(t, err)
	assert.Equal(t, ecstypes.GatewayClusterAssociationStatusDisassociating, dis.Status)

	assocs, err := client.ListGatewayClusterAssociations(ctx, &ecssdk.ListGatewayClusterAssociationsInput{})
	require.NoError(t, err)
	require.Len(t, assocs.GatewayClusterAssociations, 1)
	assert.Equal(t, ecstypes.GatewayClusterAssociationStatusDisassociating, assocs.GatewayClusterAssociations[0].Status)

	_, err = client.UpdateService(ctx, &ecssdk.UpdateServiceInput{
		Cluster: aws.String("c1"), Service: aws.String("web"), GatewayConnectors: []ecstypes.GatewayConnector{},
	})
	require.NoError(t, err)

	routes, err = client.ListGatewayRoutes(ctx, &ecssdk.ListGatewayRoutesInput{})
	require.NoError(t, err)
	assert.Empty(t, routes.GatewayRoutes)

	assocs, err = client.ListGatewayClusterAssociations(ctx, &ecssdk.ListGatewayClusterAssociationsInput{})
	require.NoError(t, err)
	assert.Empty(t, assocs.GatewayClusterAssociations)

	_, err = client.DeleteGateway(ctx, &ecssdk.DeleteGatewayInput{Gateway: aws.String("gw")})
	require.NoError(t, err)
}

func TestGateway_DeleteServiceRemovesRoutes(t *testing.T) {
	t.Parallel()

	h := newTestHandler(t)
	client := newTestECSClient(t, h)
	ctx := t.Context()
	taskDef := registerTestTaskDef(t, h, "web")

	createGatewayForTest(t, client, "gw")
	_, err := client.AssociateGatewayWithCluster(ctx, &ecssdk.AssociateGatewayWithClusterInput{
		Cluster: aws.String("default"), Gateway: aws.String("gw"),
	})
	require.NoError(t, err)

	_, err = client.CreateService(ctx, &ecssdk.CreateServiceInput{
		ServiceName: aws.String("web"), TaskDefinition: aws.String(taskDef),
		GatewayConnectors: []ecstypes.GatewayConnector{{
			PortName: aws.String("http"),
			Filters:  &ecstypes.GatewayConnectorFilters{AccessTypes: []ecstypes.AccessType{ecstypes.AccessTypePrivate}},
		}},
	})
	require.NoError(t, err)

	routes, err := client.ListGatewayRoutes(ctx, &ecssdk.ListGatewayRoutesInput{})
	require.NoError(t, err)
	assert.Empty(t, routes.GatewayRoutes, "a private-only connector does not match a public gateway")

	_, err = client.UpdateService(ctx, &ecssdk.UpdateServiceInput{
		Service: aws.String("web"),
		GatewayConnectors: []ecstypes.GatewayConnector{{
			PortName: aws.String("http"),
			Filters:  &ecstypes.GatewayConnectorFilters{AccessTypes: []ecstypes.AccessType{ecstypes.AccessTypePublic}},
		}},
	})
	require.NoError(t, err)

	routes, err = client.ListGatewayRoutes(ctx, &ecssdk.ListGatewayRoutesInput{})
	require.NoError(t, err)
	require.Len(t, routes.GatewayRoutes, 1)

	_, err = client.DeleteService(ctx, &ecssdk.DeleteServiceInput{Service: aws.String("web"), Force: aws.Bool(true)})
	require.NoError(t, err)

	routes, err = client.ListGatewayRoutes(ctx, &ecssdk.ListGatewayRoutesInput{})
	require.NoError(t, err)
	assert.Empty(t, routes.GatewayRoutes)
}

func TestGateway_ListPagination(t *testing.T) {
	t.Parallel()

	client := newTestECSClient(t, newTestHandler(t))
	for _, n := range []string{"c", "a", "b"} {
		createGatewayForTest(t, client, n)
	}

	first, err := client.ListGateways(t.Context(), &ecssdk.ListGatewaysInput{MaxResults: aws.Int32(2)})
	require.NoError(t, err)
	require.Len(t, first.Gateways, 2)
	require.NotNil(t, first.NextToken)
	assert.Equal(t, "a", aws.ToString(first.Gateways[0].Name))

	second, err := client.ListGateways(t.Context(), &ecssdk.ListGatewaysInput{NextToken: first.NextToken})
	require.NoError(t, err)
	require.Len(t, second.Gateways, 1)
	assert.Equal(t, "c", aws.ToString(second.Gateways[0].Name))
	assert.Nil(t, second.NextToken)
}

func TestGateway_ClusterAssociationLimit(t *testing.T) {
	t.Parallel()

	client := newTestECSClient(t, newTestHandler(t))
	ctx := t.Context()

	for _, n := range []string{"g1", "g2", "g3", "g4", "g5", "g6"} {
		createGatewayForTest(t, client, n)
	}

	for _, n := range []string{"g1", "g2", "g3", "g4", "g5"} {
		_, err := client.AssociateGatewayWithCluster(ctx, &ecssdk.AssociateGatewayWithClusterInput{
			Cluster: aws.String("default"), Gateway: aws.String(n),
		})
		require.NoError(t, err)
	}

	_, err := client.AssociateGatewayWithCluster(ctx, &ecssdk.AssociateGatewayWithClusterInput{
		Cluster: aws.String("default"), Gateway: aws.String("g6"),
	})

	var limit *ecstypes.LimitExceededException
	require.ErrorAs(t, err, &limit)
}

func TestGateway_UpdateSettlesAfterDelay(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		b := ecs.NewInMemoryBackend(testAccountID, testRegion, ecs.NewNoopRunner())

		_, err := b.CreateGateway(ecs.CreateGatewayInput{
			Name: "gw", InfrastructureRoleArn: gatewayTestRole,
			Configuration: ecs.GatewayConfiguration{HostSharedAlb: &ecs.GatewayAlbConfiguration{}},
		})
		require.NoError(t, err)

		upd, err := b.UpdateGateway(ecs.UpdateGatewayInput{Gateway: "gw", PropagateTags: "NONE"})
		require.NoError(t, err)
		assert.Equal(t, "UPDATE_IN_PROGRESS", upd.Status)

		_, err = b.UpdateGateway(ecs.UpdateGatewayInput{Gateway: "gw"})
		require.Error(t, err)

		time.Sleep(2 * time.Second)

		got, _, err := b.DescribeGateway("gw")
		require.NoError(t, err)
		assert.Equal(t, "UPDATE_COMPLETE", got.Status)
		assert.Equal(t, "NONE", got.PropagateTags)
	})
}

func TestGateway_PersistenceRoundTrip(t *testing.T) {
	t.Parallel()

	h := newTestHandler(t)
	client := newTestECSClient(t, h)
	ctx := t.Context()
	taskDef := registerTestTaskDef(t, h, "web")

	createGatewayForTest(t, client, "gw")
	_, err := client.AssociateGatewayWithCluster(ctx, &ecssdk.AssociateGatewayWithClusterInput{
		Cluster: aws.String("default"), Gateway: aws.String("gw"),
	})
	require.NoError(t, err)

	_, err = client.CreateService(ctx, &ecssdk.CreateServiceInput{
		ServiceName: aws.String("web"), TaskDefinition: aws.String(taskDef),
		GatewayConnectors: []ecstypes.GatewayConnector{{PortName: aws.String("http")}},
	})
	require.NoError(t, err)

	before, err := client.ListGatewayRoutes(ctx, &ecssdk.ListGatewayRoutesInput{})
	require.NoError(t, err)
	require.Len(t, before.GatewayRoutes, 1)

	h2 := newTestHandler(t)
	require.NoError(t, h2.Restore(ctx, h.Snapshot(ctx)))
	client2 := newTestECSClient(t, h2)

	gws, err := client2.ListGateways(ctx, &ecssdk.ListGatewaysInput{})
	require.NoError(t, err)
	require.Len(t, gws.Gateways, 1)

	assocs, err := client2.ListGatewayClusterAssociations(ctx, &ecssdk.ListGatewayClusterAssociationsInput{})
	require.NoError(t, err)
	require.Len(t, assocs.GatewayClusterAssociations, 1)

	after, err := client2.ListGatewayRoutes(ctx, &ecssdk.ListGatewayRoutesInput{})
	require.NoError(t, err)
	require.Len(t, after.GatewayRoutes, 1)
	assert.Equal(
		t,
		aws.ToString(before.GatewayRoutes[0].GatewayRouteArn),
		aws.ToString(after.GatewayRoutes[0].GatewayRouteArn),
	)

	revs, err := client2.DescribeServices(ctx, &ecssdk.DescribeServicesInput{Services: []string{"web"}})
	require.NoError(t, err)
	require.Len(t, revs.Services, 1)
}
