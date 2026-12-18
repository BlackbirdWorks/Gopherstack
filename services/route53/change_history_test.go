package route53_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	route53sdk "github.com/aws/aws-sdk-go-v2/service/route53"
	"github.com/aws/aws-sdk-go-v2/service/route53/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func upsert(t *testing.T, client *route53sdk.Client, zone, name, comment string) string {
	t.Helper()

	out, err := client.ChangeResourceRecordSets(t.Context(), &route53sdk.ChangeResourceRecordSetsInput{
		HostedZoneId: aws.String(zone),
		ChangeBatch: &types.ChangeBatch{
			Comment: aws.String(comment),
			Changes: []types.Change{{
				Action: types.ChangeActionUpsert,
				ResourceRecordSet: &types.ResourceRecordSet{
					Name: aws.String(name), Type: types.RRTypeA, TTL: aws.Int64(60),
					ResourceRecords: []types.ResourceRecord{{Value: aws.String("192.0.2.1")}},
				},
			}},
		},
	})
	require.NoError(t, err)

	return aws.ToString(out.ChangeInfo.Id)
}

func TestHostedZoneTierAndChangeHistory(t *testing.T) {
	t.Parallel()

	t.Run("standard zone has no history", func(t *testing.T) {
		t.Parallel()

		client := newTestRoute53Client(t, newHandler(t))
		ctx := t.Context()

		z, err := client.CreateHostedZone(ctx, &route53sdk.CreateHostedZoneInput{
			Name: aws.String("std.example.com."), CallerReference: aws.String("std"),
		})
		require.NoError(t, err)
		assert.Equal(t, types.HostedZoneTierStandard, z.HostedZone.Config.HostedZoneTier)
		require.NotNil(t, z.HostedZone.Features.ChangeHistory)
		assert.Equal(t, types.FeatureEnablementDisabled, z.HostedZone.Features.ChangeHistory.Status)

		_, err = client.ListHostedZoneChangeBatches(
			ctx,
			&route53sdk.ListHostedZoneChangeBatchesInput{HostedZoneId: z.HostedZone.Id},
		)
		var off *types.FeatureNotEnabled
		require.ErrorAs(t, err, &off)

		_, err = client.ListResourceRecordSetChanges(
			ctx,
			&route53sdk.ListResourceRecordSetChangesInput{HostedZoneId: z.HostedZone.Id},
		)
		require.ErrorAs(t, err, &off)

		_, err = client.GetHostedZoneChangeBatch(ctx, &route53sdk.GetHostedZoneChangeBatchInput{
			HostedZoneId: z.HostedZone.Id, ChangeId: aws.String("C1"),
		})
		require.ErrorAs(t, err, &off)
	})

	t.Run("advanced zone records history", func(t *testing.T) {
		t.Parallel()

		client := newTestRoute53Client(t, newHandler(t))
		ctx := t.Context()

		z, err := client.CreateHostedZone(ctx, &route53sdk.CreateHostedZoneInput{
			Name: aws.String("adv.example.com."), CallerReference: aws.String("adv"),
			HostedZoneConfig: &types.HostedZoneConfig{HostedZoneTier: types.HostedZoneTierAdvanced},
		})
		require.NoError(t, err)
		zone := aws.ToString(z.HostedZone.Id)
		require.NotNil(t, z.HostedZone.Features.ChangeHistory.RetentionStartsAt)
		assert.Equal(t, types.FeatureEnablementEnabled, z.HostedZone.Features.ChangeHistory.Status)

		wwwChange := upsert(t, client, zone, "www.adv.example.com.", "first")
		upsert(t, client, zone, "api.adv.example.com.", "second")

		desc, err := client.ListHostedZoneChangeBatches(
			ctx,
			&route53sdk.ListHostedZoneChangeBatchesInput{HostedZoneId: aws.String(zone)},
		)
		require.NoError(t, err)
		require.Len(t, desc.ChangeBatchSummaries, 3)
		assert.Equal(t, types.ChangeHistoryOperationChangeResourceRecordSets, desc.ChangeBatchSummaries[0].Operation)
		assert.Equal(t, "second", aws.ToString(desc.ChangeBatchSummaries[0].Comment))
		assert.Equal(t, types.ChangeHistoryOperationCreateHostedZone, desc.ChangeBatchSummaries[2].Operation)
		assert.Zero(t, aws.ToInt64(desc.ChangeBatchSummaries[2].ChangeCount))
		assert.EqualValues(t, 1, aws.ToInt64(desc.ChangeBatchSummaries[0].ChangeCount))

		asc, err := client.ListHostedZoneChangeBatches(ctx, &route53sdk.ListHostedZoneChangeBatchesInput{
			HostedZoneId: aws.String(zone), SortOrder: types.ChangeHistorySortOrderAscending, MaxResults: aws.Int32(2),
		})
		require.NoError(t, err)
		require.Len(t, asc.ChangeBatchSummaries, 2)
		require.NotNil(t, asc.NextToken)
		assert.Equal(t, types.ChangeHistoryOperationCreateHostedZone, asc.ChangeBatchSummaries[0].Operation)

		_, err = client.ListHostedZoneChangeBatches(ctx, &route53sdk.ListHostedZoneChangeBatchesInput{
			HostedZoneId: aws.String(zone), NextToken: asc.NextToken,
		})
		var invalid *types.InvalidInput
		require.ErrorAs(t, err, &invalid, "token reused with different parameters")

		next, err := client.ListHostedZoneChangeBatches(ctx, &route53sdk.ListHostedZoneChangeBatchesInput{
			HostedZoneId: aws.String(
				zone,
			),
			NextToken:  asc.NextToken,
			SortOrder:  types.ChangeHistorySortOrderAscending,
			MaxResults: aws.Int32(2),
		})
		require.NoError(t, err)
		require.Len(t, next.ChangeBatchSummaries, 1)
		assert.Nil(t, next.NextToken)

		_, err = client.ListHostedZoneChangeBatches(ctx, &route53sdk.ListHostedZoneChangeBatchesInput{
			HostedZoneId: aws.String(zone), NextToken: aws.String("not-a-token"),
		})
		var badToken *types.InvalidPaginationToken
		require.ErrorAs(t, err, &badToken)

		after, err := client.ListHostedZoneChangeBatches(ctx, &route53sdk.ListHostedZoneChangeBatchesInput{
			HostedZoneId: aws.String(
				zone,
			),
			SortOrder:          types.ChangeHistorySortOrderAscending,
			StartAfterChangeId: aws.String(wwwChange),
		})
		require.NoError(t, err)
		require.Len(t, after.ChangeBatchSummaries, 1)
		assert.Equal(t, "second", aws.ToString(after.ChangeBatchSummaries[0].Comment))

		got, err := client.GetHostedZoneChangeBatch(ctx, &route53sdk.GetHostedZoneChangeBatchInput{
			HostedZoneId: aws.String(zone), ChangeId: aws.String(wwwChange),
		})
		require.NoError(t, err)
		assert.Equal(t, "first", aws.ToString(got.ChangeBatch.Comment))
		require.Len(t, got.ChangeBatch.Changes, 1)
		assert.Equal(t, types.ChangeActionUpsert, got.ChangeBatch.Changes[0].Action)
		assert.Equal(t, "www.adv.example.com.", aws.ToString(got.ChangeBatch.Changes[0].ResourceRecordSet.Name))
		assert.Equal(t, wwwChange, aws.ToString(got.ChangeBatchSummary.ChangeId))

		_, err = client.GetHostedZoneChangeBatch(ctx, &route53sdk.GetHostedZoneChangeBatchInput{
			HostedZoneId: aws.String(zone), ChangeId: aws.String("CNOSUCH"),
		})
		var noChange *types.NoSuchChange
		require.ErrorAs(t, err, &noChange)

		recs, err := client.ListResourceRecordSetChanges(
			ctx,
			&route53sdk.ListResourceRecordSetChangesInput{HostedZoneId: aws.String(zone)},
		)
		require.NoError(t, err)
		require.Len(t, recs.ResourceRecordSetChanges, 2)
		assert.Equal(t, "api.adv.example.com.", aws.ToString(recs.ResourceRecordSetChanges[0].ResourceRecordSet.Name))

		filtered, err := client.ListResourceRecordSetChanges(ctx, &route53sdk.ListResourceRecordSetChangesInput{
			HostedZoneId: aws.String(zone), RecordName: aws.String("www.adv.example.com"), RecordType: types.RRTypeA,
		})
		require.NoError(t, err)
		require.Len(t, filtered.ResourceRecordSetChanges, 1)
		assert.Equal(t, wwwChange, aws.ToString(filtered.ResourceRecordSetChanges[0].ChangeId))

		_, err = client.ListResourceRecordSetChanges(ctx, &route53sdk.ListResourceRecordSetChangesInput{
			HostedZoneId: aws.String(zone), RecordName: aws.String("www.adv.example.com"),
		})
		require.ErrorAs(t, err, &invalid, "name without type")
	})

	t.Run("update tier", func(t *testing.T) {
		t.Parallel()

		client := newTestRoute53Client(t, newHandler(t))
		ctx := t.Context()

		z, err := client.CreateHostedZone(ctx, &route53sdk.CreateHostedZoneInput{
			Name: aws.String("tier.example.com."), CallerReference: aws.String("tier"),
		})
		require.NoError(t, err)

		_, err = client.UpdateHostedZoneTier(ctx, &route53sdk.UpdateHostedZoneTierInput{
			HostedZoneId: z.HostedZone.Id, HostedZoneTier: types.HostedZoneTierAdvanced, DryRun: true,
		})
		require.NoError(t, err)

		got, err := client.GetHostedZone(ctx, &route53sdk.GetHostedZoneInput{Id: z.HostedZone.Id})
		require.NoError(t, err)
		assert.Equal(t, types.HostedZoneTierStandard, got.HostedZone.Config.HostedZoneTier)

		_, err = client.UpdateHostedZoneTier(ctx, &route53sdk.UpdateHostedZoneTierInput{
			HostedZoneId: z.HostedZone.Id, HostedZoneTier: types.HostedZoneTierAdvanced,
		})
		require.NoError(t, err)

		got, err = client.GetHostedZone(ctx, &route53sdk.GetHostedZoneInput{Id: z.HostedZone.Id})
		require.NoError(t, err)
		assert.Equal(t, types.HostedZoneTierAdvanced, got.HostedZone.Config.HostedZoneTier)
		assert.Equal(t, types.FeatureEnablementEnabled, got.HostedZone.Features.ChangeHistory.Status)

		upsert(t, client, aws.ToString(z.HostedZone.Id), "x.tier.example.com.", "after")

		list, err := client.ListHostedZoneChangeBatches(
			ctx,
			&route53sdk.ListHostedZoneChangeBatchesInput{HostedZoneId: z.HostedZone.Id},
		)
		require.NoError(t, err)
		assert.Len(t, list.ChangeBatchSummaries, 1, "history starts when the tier is raised")

		_, err = client.UpdateHostedZoneTier(ctx, &route53sdk.UpdateHostedZoneTierInput{
			HostedZoneId: z.HostedZone.Id, HostedZoneTier: types.HostedZoneTierStandard,
		})
		require.NoError(t, err)

		_, err = client.ListHostedZoneChangeBatches(
			ctx,
			&route53sdk.ListHostedZoneChangeBatchesInput{HostedZoneId: z.HostedZone.Id},
		)
		var off *types.FeatureNotEnabled
		require.ErrorAs(t, err, &off)

		_, err = client.UpdateHostedZoneTier(ctx, &route53sdk.UpdateHostedZoneTierInput{
			HostedZoneId: aws.String("ZNOPE"), HostedZoneTier: types.HostedZoneTierAdvanced,
		})
		var missing *types.NoSuchHostedZone
		require.ErrorAs(t, err, &missing)
	})
}
