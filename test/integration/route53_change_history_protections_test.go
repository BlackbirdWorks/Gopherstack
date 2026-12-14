package integration_test

import (
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	route53sdk "github.com/aws/aws-sdk-go-v2/service/route53"
	r53types "github.com/aws/aws-sdk-go-v2/service/route53/types"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestIntegration_Route53_ChangeHistoryAndProtections drives the ADVANCED hosted zone tier, change
// history, record set protections and health check sources through the real SDK.
func TestIntegration_Route53_ChangeHistoryAndProtections(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	client := createRoute53Client(t)
	name := "hist-" + uuid.NewString()[:8] + ".example.com."

	zone, err := client.CreateHostedZone(ctx, &route53sdk.CreateHostedZoneInput{
		Name: aws.String(name), CallerReference: aws.String(uuid.NewString()),
		HostedZoneConfig: &r53types.HostedZoneConfig{HostedZoneTier: r53types.HostedZoneTierAdvanced},
	})
	require.NoError(t, err)

	zoneID := zone.HostedZone.Id
	assert.Equal(t, r53types.HostedZoneTierAdvanced, zone.HostedZone.Config.HostedZoneTier)

	_, err = client.CreateResourceRecordSetProtections(ctx, &route53sdk.CreateResourceRecordSetProtectionsInput{
		HostedZoneId: zoneID,
		Protections: []r53types.ResourceRecordSetProtectionConfig{
			{RecordName: aws.String("www." + name), RecordType: r53types.RRTypeA, Comment: aws.String("frozen")},
		},
	})
	require.NoError(t, err)

	change := func(rec string) *route53sdk.ChangeResourceRecordSetsInput {
		return &route53sdk.ChangeResourceRecordSetsInput{
			HostedZoneId: zoneID,
			ChangeBatch: &r53types.ChangeBatch{
				Comment: aws.String("integ"),
				Changes: []r53types.Change{{
					Action: r53types.ChangeActionUpsert,
					ResourceRecordSet: &r53types.ResourceRecordSet{
						Name: aws.String(rec + name), Type: r53types.RRTypeA, TTL: aws.Int64(60),
						ResourceRecords: []r53types.ResourceRecord{{Value: aws.String("192.0.2.9")}},
					},
				}},
			},
		}
	}

	_, err = client.ChangeResourceRecordSets(ctx, change("www."))
	require.Error(t, err, "protected record must reject changes")

	changed, err := client.ChangeResourceRecordSets(ctx, change("api."))
	require.NoError(t, err)

	batch, err := client.GetHostedZoneChangeBatch(ctx, &route53sdk.GetHostedZoneChangeBatchInput{
		HostedZoneId: zoneID, ChangeId: changed.ChangeInfo.Id,
	})
	require.NoError(t, err)
	assert.Equal(t, "integ", aws.ToString(batch.ChangeBatch.Comment))

	list, err := client.ListHostedZoneChangeBatches(
		ctx,
		&route53sdk.ListHostedZoneChangeBatchesInput{HostedZoneId: zoneID},
	)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, len(list.ChangeBatchSummaries), 2)

	recs, err := client.ListResourceRecordSetChanges(
		ctx,
		&route53sdk.ListResourceRecordSetChangesInput{HostedZoneId: zoneID},
	)
	require.NoError(t, err)
	assert.NotEmpty(t, recs.ResourceRecordSetChanges)

	protections, err := client.ListResourceRecordSetProtections(
		ctx,
		&route53sdk.ListResourceRecordSetProtectionsInput{HostedZoneId: zoneID},
	)
	require.NoError(t, err)
	require.Len(t, protections.ResourceRecordSetProtections, 1)

	_, err = client.DeleteResourceRecordSetProtections(ctx, &route53sdk.DeleteResourceRecordSetProtectionsInput{
		HostedZoneId: zoneID,
		Protections: []r53types.ResourceRecordSetProtectionKey{
			{RecordName: aws.String("www." + name), RecordType: r53types.RRTypeA},
		},
	})
	require.NoError(t, err)

	_, err = client.UpdateHostedZoneTier(ctx, &route53sdk.UpdateHostedZoneTierInput{
		HostedZoneId: zoneID, HostedZoneTier: r53types.HostedZoneTierStandard,
	})
	require.NoError(t, err)

	src, err := client.CreateHealthCheckSource(ctx, &route53sdk.CreateHealthCheckSourceInput{
		CallerReference: aws.String(uuid.NewString()),
		HealthCheckSourceConfig: &r53types.HealthCheckSourceConfig{
			VpcId: aws.String("vpc-0integ"),
			SubnetConfigurationList: []r53types.SubnetConfiguration{
				{
					SubnetId: aws.String(
						"subnet-1",
					),
					AvailabilityZoneId:  aws.String("use1-az1"),
					SecurityGroupIdList: []string{"sg-1"},
				},
			},
		},
	})
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		g, gErr := client.GetHealthCheckSource(
			ctx,
			&route53sdk.GetHealthCheckSourceInput{HealthCheckSourceId: src.HealthCheckSourceId},
		)

		return gErr == nil &&
			g.HealthCheckSource.HealthCheckSourceStatus == r53types.HealthCheckSourceStatusCreateCompleted
	}, 15*time.Second, 200*time.Millisecond, "source should reach CREATE_COMPLETED")

	_, err = client.DeleteHealthCheckSource(
		ctx,
		&route53sdk.DeleteHealthCheckSourceInput{HealthCheckSourceId: src.HealthCheckSourceId},
	)
	require.NoError(t, err)
}
