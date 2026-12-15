package route53_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	route53sdk "github.com/aws/aws-sdk-go-v2/service/route53"
	"github.com/aws/aws-sdk-go-v2/service/route53/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newZoneForProtections(t *testing.T) (*route53sdk.Client, string) {
	t.Helper()

	client := newTestRoute53Client(t, newHandler(t))
	out, err := client.CreateHostedZone(t.Context(), &route53sdk.CreateHostedZoneInput{
		Name: aws.String("prot.example.com."), CallerReference: aws.String("prot-ref"),
	})
	require.NoError(t, err)

	return client, aws.ToString(out.HostedZone.Id)
}

func protect(name string, rrType types.RRType, comment string) types.ResourceRecordSetProtectionConfig {
	c := types.ResourceRecordSetProtectionConfig{RecordName: aws.String(name), RecordType: rrType}
	if comment != "" {
		c.Comment = aws.String(comment)
	}

	return c
}

func TestRecordSetProtections(t *testing.T) {
	t.Parallel()

	t.Run("create list delete", func(t *testing.T) {
		t.Parallel()

		client, zone := newZoneForProtections(t)
		ctx := t.Context()

		_, err := client.CreateResourceRecordSetProtections(ctx, &route53sdk.CreateResourceRecordSetProtectionsInput{
			HostedZoneId: aws.String(zone),
			Protections: []types.ResourceRecordSetProtectionConfig{
				protect("www.prot.example.com", types.RRTypeA, "do not touch"),
				protect("api.prot.example.com.", types.RRTypeCname, ""),
				protect("prot.example.com", types.RRTypeMx, ""),
			},
		})
		require.NoError(t, err)

		first, err := client.ListResourceRecordSetProtections(ctx, &route53sdk.ListResourceRecordSetProtectionsInput{
			HostedZoneId: aws.String(zone), MaxResults: aws.Int32(2),
		})
		require.NoError(t, err)
		require.Len(t, first.ResourceRecordSetProtections, 2)
		require.NotNil(t, first.NextToken)
		assert.Equal(t, "prot.example.com.", aws.ToString(first.ResourceRecordSetProtections[0].RecordName))

		rest, err := client.ListResourceRecordSetProtections(ctx, &route53sdk.ListResourceRecordSetProtectionsInput{
			HostedZoneId: aws.String(zone), NextToken: first.NextToken,
		})
		require.NoError(t, err)
		require.Len(t, rest.ResourceRecordSetProtections, 1)
		assert.Equal(t, "do not touch", aws.ToString(rest.ResourceRecordSetProtections[0].Comment))

		from, err := client.ListResourceRecordSetProtections(ctx, &route53sdk.ListResourceRecordSetProtectionsInput{
			HostedZoneId: aws.String(zone), StartRecordName: aws.String("www.prot.example.com."),
		})
		require.NoError(t, err)
		require.Len(t, from.ResourceRecordSetProtections, 1)

		_, err = client.DeleteResourceRecordSetProtections(ctx, &route53sdk.DeleteResourceRecordSetProtectionsInput{
			HostedZoneId: aws.String(zone),
			Protections: []types.ResourceRecordSetProtectionKey{
				{RecordName: aws.String("www.prot.example.com."), RecordType: types.RRTypeA},
			},
		})
		require.NoError(t, err)

		all, err := client.ListResourceRecordSetProtections(
			ctx,
			&route53sdk.ListResourceRecordSetProtectionsInput{HostedZoneId: aws.String(zone)},
		)
		require.NoError(t, err)
		assert.Len(t, all.ResourceRecordSetProtections, 2)
	})

	t.Run("blocks record changes and zone delete", func(t *testing.T) {
		t.Parallel()

		client, zone := newZoneForProtections(t)
		ctx := t.Context()

		_, err := client.CreateResourceRecordSetProtections(ctx, &route53sdk.CreateResourceRecordSetProtectionsInput{
			HostedZoneId: aws.String(zone),
			Protections: []types.ResourceRecordSetProtectionConfig{
				protect("www.prot.example.com", types.RRTypeA, "frozen"),
			},
		})
		require.NoError(t, err)

		change := &route53sdk.ChangeResourceRecordSetsInput{
			HostedZoneId: aws.String(zone),
			ChangeBatch: &types.ChangeBatch{Changes: []types.Change{{
				Action: types.ChangeActionCreate,
				ResourceRecordSet: &types.ResourceRecordSet{
					Name: aws.String("www.prot.example.com."), Type: types.RRTypeA, TTL: aws.Int64(60),
					ResourceRecords: []types.ResourceRecord{{Value: aws.String("192.0.2.1")}},
				},
			}}},
		}

		_, err = client.ChangeResourceRecordSets(ctx, change)
		var bad *types.InvalidChangeBatch
		require.ErrorAs(t, err, &bad)
		assert.Contains(t, err.Error(), "frozen")

		_, err = client.DeleteHostedZone(ctx, &route53sdk.DeleteHostedZoneInput{Id: aws.String(zone)})
		var notEmpty *types.HostedZoneNotEmpty
		require.ErrorAs(t, err, &notEmpty)

		_, err = client.DeleteResourceRecordSetProtections(ctx, &route53sdk.DeleteResourceRecordSetProtectionsInput{
			HostedZoneId: aws.String(zone),
			Protections: []types.ResourceRecordSetProtectionKey{
				{RecordName: aws.String("www.prot.example.com."), RecordType: types.RRTypeA},
			},
		})
		require.NoError(t, err)

		_, err = client.ChangeResourceRecordSets(ctx, change)
		require.NoError(t, err)
	})

	t.Run("batch errors", func(t *testing.T) {
		t.Parallel()

		client, zone := newZoneForProtections(t)
		ctx := t.Context()

		_, err := client.CreateResourceRecordSetProtections(ctx, &route53sdk.CreateResourceRecordSetProtectionsInput{
			HostedZoneId: aws.String(zone),
			Protections:  []types.ResourceRecordSetProtectionConfig{protect("a.prot.example.com", types.RRTypeA, "")},
		})
		require.NoError(t, err)

		_, err = client.CreateResourceRecordSetProtections(ctx, &route53sdk.CreateResourceRecordSetProtectionsInput{
			HostedZoneId: aws.String(zone),
			Protections:  []types.ResourceRecordSetProtectionConfig{protect("a.prot.example.com", types.RRTypeA, "")},
		})
		var exists *types.ProtectionAlreadyExists
		require.ErrorAs(t, err, &exists)

		_, err = client.CreateResourceRecordSetProtections(ctx, &route53sdk.CreateResourceRecordSetProtectionsInput{
			HostedZoneId: aws.String(zone),
			Protections: []types.ResourceRecordSetProtectionConfig{
				protect("a.prot.example.com", types.RRTypeA, ""), protect("b.prot.example.com", types.RRTypeA, ""),
			},
		})
		var batch *types.InvalidResourceRecordSetProtectionBatch
		require.ErrorAs(t, err, &batch)
		require.Len(t, batch.Errors, 1)
		assert.Equal(t, "ProtectionAlreadyExists", aws.ToString(batch.Errors[0].Code))
		assert.Equal(t, "a.prot.example.com.", aws.ToString(batch.Errors[0].RecordName))

		_, err = client.CreateResourceRecordSetProtections(ctx, &route53sdk.CreateResourceRecordSetProtectionsInput{
			HostedZoneId: aws.String(zone),
			Protections: []types.ResourceRecordSetProtectionConfig{
				protect("other.example.org", types.RRTypeA, ""), protect("ok.prot.example.com", types.RRTypeA, ""),
			},
		})
		require.ErrorAs(t, err, &batch)
		require.Len(t, batch.Errors, 1)
		assert.Equal(t, "InvalidInput", aws.ToString(batch.Errors[0].Code))

		_, err = client.DeleteResourceRecordSetProtections(ctx, &route53sdk.DeleteResourceRecordSetProtectionsInput{
			HostedZoneId: aws.String(zone),
			Protections: []types.ResourceRecordSetProtectionKey{
				{RecordName: aws.String("a.prot.example.com."), RecordType: types.RRTypeA},
				{RecordName: aws.String("nope.prot.example.com."), RecordType: types.RRTypeA},
			},
		})
		require.ErrorAs(t, err, &batch)
		require.Len(t, batch.Errors, 1)
		assert.Equal(t, "ProtectionNotFound", aws.ToString(batch.Errors[0].Code))

		still, err := client.ListResourceRecordSetProtections(
			ctx,
			&route53sdk.ListResourceRecordSetProtectionsInput{HostedZoneId: aws.String(zone)},
		)
		require.NoError(t, err)
		assert.Len(t, still.ResourceRecordSetProtections, 1)
	})
}
