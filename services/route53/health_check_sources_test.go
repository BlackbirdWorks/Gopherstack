package route53_test

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	route53sdk "github.com/aws/aws-sdk-go-v2/service/route53"
	"github.com/aws/aws-sdk-go-v2/service/route53/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/sdktest"
	"github.com/blackbirdworks/gopherstack/services/route53"
)

func newInMemoryRoute53Client(t *testing.T) *route53sdk.Client {
	t.Helper()

	return route53sdk.NewFromConfig(aws.Config{
		Region:       "us-east-1",
		Credentials:  credentials.NewStaticCredentialsProvider("test", "test", ""),
		HTTPClient:   sdktest.ServeInMemory(t, route53.NewHandler(route53.NewInMemoryBackend())),
		BaseEndpoint: aws.String(sdktest.InMemoryEndpoint),
	})
}

func sourceConfig() *types.HealthCheckSourceConfig {
	return &types.HealthCheckSourceConfig{
		VpcId: aws.String("vpc-0abc"),
		SubnetConfigurationList: []types.SubnetConfiguration{
			{
				SubnetId:            aws.String("subnet-1"),
				AvailabilityZoneId:  aws.String("use1-az1"),
				SecurityGroupIdList: []string{"sg-1"},
			},
		},
	}
}

func TestHealthCheckSourceLifecycle(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		client := newInMemoryRoute53Client(t)
		ctx := t.Context()

		created, err := client.CreateHealthCheckSource(ctx, &route53sdk.CreateHealthCheckSourceInput{
			CallerReference: aws.String("ref-1"), HealthCheckSourceConfig: sourceConfig(),
			Tags: []types.Tag{{Key: aws.String("env"), Value: aws.String("dev")}},
		})
		require.NoError(t, err)

		id := aws.ToString(created.HealthCheckSourceId)
		assert.Equal(t, types.HealthCheckSourceStatusCreatePending, created.HealthCheckSourceStatus)
		assert.Equal(t, "/2013-04-01/healthchecksource/"+id, aws.ToString(created.Location))

		again, err := client.CreateHealthCheckSource(ctx, &route53sdk.CreateHealthCheckSourceInput{
			CallerReference: aws.String("ref-1"), HealthCheckSourceConfig: sourceConfig(),
		})
		require.NoError(t, err)
		assert.Equal(t, id, aws.ToString(again.HealthCheckSourceId))

		_, err = client.CreateHealthCheckSource(ctx, &route53sdk.CreateHealthCheckSourceInput{
			CallerReference: aws.String("ref-1"),
			HealthCheckSourceConfig: &types.HealthCheckSourceConfig{
				VpcId:                   aws.String("vpc-other"),
				SubnetConfigurationList: sourceConfig().SubnetConfigurationList,
			},
		})
		var exists *types.HealthCheckSourceAlreadyExists
		require.ErrorAs(t, err, &exists)

		_, err = client.CreateHealthCheck(ctx, &route53sdk.CreateHealthCheckInput{
			CallerReference: aws.String("hc-early"),
			HealthCheckConfig: &types.HealthCheckConfig{
				Type: types.HealthCheckTypeTcp, IPAddress: aws.String("10.0.0.5"), Port: aws.Int32(80),
				EndpointType: types.EndpointTypePrivate, HealthCheckSourceId: aws.String(id),
			},
		})
		var invalid *types.InvalidInput
		require.ErrorAs(t, err, &invalid, "source still pending")

		time.Sleep(3 * time.Second)

		got, err := client.GetHealthCheckSource(
			ctx,
			&route53sdk.GetHealthCheckSourceInput{HealthCheckSourceId: aws.String(id)},
		)
		require.NoError(t, err)
		assert.Equal(t, types.HealthCheckSourceStatusCreateCompleted, got.HealthCheckSource.HealthCheckSourceStatus)
		assert.Equal(t, "vpc-0abc", aws.ToString(got.HealthCheckSource.HealthCheckSourceConfig.VpcId))
		require.Len(t, got.HealthCheckSource.HealthCheckSourceConfig.SubnetConfigurationList, 1)
		assert.Equal(
			t,
			[]string{"sg-1"},
			got.HealthCheckSource.HealthCheckSourceConfig.SubnetConfigurationList[0].SecurityGroupIdList,
		)

		tags, err := client.ListTagsForResource(ctx, &route53sdk.ListTagsForResourceInput{
			ResourceType: types.TagResourceTypeHealthchecksource, ResourceId: aws.String(id),
		})
		require.NoError(t, err)
		require.Len(t, tags.ResourceTagSet.Tags, 1)

		hc, err := client.CreateHealthCheck(ctx, &route53sdk.CreateHealthCheckInput{
			CallerReference: aws.String("hc-1"),
			HealthCheckConfig: &types.HealthCheckConfig{
				Type: types.HealthCheckTypeTcp, IPAddress: aws.String("10.0.0.5"), Port: aws.Int32(80),
				EndpointType: types.EndpointTypePrivate, HealthCheckSourceId: aws.String(id),
			},
		})
		require.NoError(t, err)
		assert.Equal(t, id, aws.ToString(hc.HealthCheck.HealthCheckConfig.HealthCheckSourceId))
		assert.Equal(t, types.EndpointTypePrivate, hc.HealthCheck.HealthCheckConfig.EndpointType)

		by, err := client.ListHealthChecksBySource(
			ctx,
			&route53sdk.ListHealthChecksBySourceInput{HealthCheckSourceId: aws.String(id)},
		)
		require.NoError(t, err)
		require.Len(t, by.HealthChecks, 1)
		assert.Equal(t, aws.ToString(hc.HealthCheck.Id), aws.ToString(by.HealthChecks[0].Id))

		list, err := client.ListHealthCheckSources(ctx, &route53sdk.ListHealthCheckSourcesInput{})
		require.NoError(t, err)
		require.Len(t, list.HealthCheckSources, 1)

		_, err = client.DeleteHealthCheckSource(
			ctx,
			&route53sdk.DeleteHealthCheckSourceInput{HealthCheckSourceId: aws.String(id)},
		)
		require.ErrorAs(t, err, &invalid, "source still used")

		_, err = client.DeleteHealthCheck(ctx, &route53sdk.DeleteHealthCheckInput{HealthCheckId: hc.HealthCheck.Id})
		require.NoError(t, err)

		del, err := client.DeleteHealthCheckSource(
			ctx,
			&route53sdk.DeleteHealthCheckSourceInput{HealthCheckSourceId: aws.String(id)},
		)
		require.NoError(t, err)
		assert.Equal(t, types.HealthCheckSourceStatusDeletePending, del.HealthCheckSourceStatus)

		time.Sleep(3 * time.Second)

		_, err = client.GetHealthCheckSource(
			ctx,
			&route53sdk.GetHealthCheckSourceInput{HealthCheckSourceId: aws.String(id)},
		)
		var missing *types.NoSuchHealthCheckSource
		require.ErrorAs(t, err, &missing)
	})
}

func TestHealthCheckSourceValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		cfg  *types.HealthCheckSourceConfig
		name string
	}{
		{name: "empty vpc", cfg: &types.HealthCheckSourceConfig{
			VpcId: aws.String(""), SubnetConfigurationList: sourceConfig().SubnetConfigurationList,
		}},
		{name: "no subnets", cfg: &types.HealthCheckSourceConfig{
			VpcId: aws.String("vpc-1"), SubnetConfigurationList: []types.SubnetConfiguration{},
		}},
		{name: "no groups", cfg: &types.HealthCheckSourceConfig{
			VpcId: aws.String("vpc-1"),
			SubnetConfigurationList: []types.SubnetConfiguration{
				{
					SubnetId:            aws.String("subnet-1"),
					AvailabilityZoneId:  aws.String("use1-az1"),
					SecurityGroupIdList: []string{},
				},
			},
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := newTestRoute53Client(t, newHandler(t))
			_, err := client.CreateHealthCheckSource(t.Context(), &route53sdk.CreateHealthCheckSourceInput{
				CallerReference: aws.String("ref"), HealthCheckSourceConfig: tt.cfg,
			})
			var invalid *types.InvalidInput
			require.ErrorAs(t, err, &invalid)
		})
	}
}
