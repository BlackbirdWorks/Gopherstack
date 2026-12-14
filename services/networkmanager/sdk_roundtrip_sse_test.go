package networkmanager_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	networkmanagersdk "github.com/aws/aws-sdk-go-v2/service/networkmanager"
	"github.com/aws/aws-sdk-go-v2/service/networkmanager/types"
	"github.com/aws/smithy-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const sseTestTgwArn = "arn:aws:ec2:us-west-2:000000000000:transit-gateway/tgw-0123456789abcdef0"

func requireErrorCode(t *testing.T, err error, code string) {
	t.Helper()

	var apiErr smithy.APIError

	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, code, apiErr.ErrorCode())
}

func newAvailableSseConnect(t *testing.T, client *networkmanagersdk.Client) *types.SseConnect {
	t.Helper()

	out, err := client.CreateSseConnect(t.Context(), &networkmanagersdk.CreateSseConnectInput{
		SseVendor:  aws.String("acme-sse"),
		SseRegions: []string{"us-east-1", "us-west-2"},
		Tags:       []types.Tag{{Key: aws.String("env"), Value: aws.String("test")}},
	})
	require.NoError(t, err)
	require.Equal(t, types.SseConnectStateCreating, out.SseConnect.State)

	id := out.SseConnect.SseConnectId

	require.Eventually(t, func() bool {
		g, getErr := client.GetSseConnect(t.Context(), &networkmanagersdk.GetSseConnectInput{SseConnectId: id})

		return getErr == nil && g.SseConnect.State == types.SseConnectStateAvailable
	}, defaultAsyncWait, defaultAsyncPoll)

	g, err := client.GetSseConnect(t.Context(), &networkmanagersdk.GetSseConnectInput{SseConnectId: id})
	require.NoError(t, err)

	return g.SseConnect
}

func TestRealClient_SseConnect(t *testing.T) {
	t.Parallel()

	cases := []struct {
		run  func(t *testing.T, client *networkmanagersdk.Client)
		name string
	}{
		{
			name: "lifecycle",
			run: func(t *testing.T, client *networkmanagersdk.Client) {
				t.Helper()

				ctx := t.Context()
				c := newAvailableSseConnect(t, client)

				assert.Equal(t, "acme-sse", aws.ToString(c.SseVendor))
				assert.Equal(t, types.SseConnectPartnerLinkStatusNotLinked, c.PartnerLinkStatus)
				require.Len(t, c.SseRegions, 2)
				assert.Equal(t, types.SseConnectPeerHealthStatusHealthy, c.SseRegions[0].PeerHealthStatus)
				require.Len(t, c.Tags, 1)
				assert.NotNil(t, c.CreatedAt)

				listed, err := client.ListSseConnects(ctx, &networkmanagersdk.ListSseConnectsInput{})
				require.NoError(t, err)
				require.Len(t, listed.SseConnects, 1)

				_, err = client.CreateSseConnect(ctx, &networkmanagersdk.CreateSseConnectInput{
					SseVendor: aws.String("acme-sse"), SseRegions: []string{"us-east-1", "eu-west-1"},
				})
				requireErrorCode(t, err, "ConflictException")

				upd, err := client.UpdateSseConnect(ctx, &networkmanagersdk.UpdateSseConnectInput{
					SseConnectId: c.SseConnectId,
					Description:  aws.String("edited"),
					SseRegions:   []string{"us-east-1", "eu-west-1"},
				})
				require.NoError(t, err)
				assert.Equal(t, types.SseConnectStateUpdating, upd.SseConnect.State)
				assert.Equal(t, "edited", aws.ToString(upd.SseConnect.Description))

				_, err = client.UpdateSseConnect(ctx, &networkmanagersdk.UpdateSseConnectInput{
					SseConnectId: c.SseConnectId, Description: aws.String("again"),
				})
				requireErrorCode(t, err, "ConflictException")

				_, err = client.DeleteSseConnect(ctx, &networkmanagersdk.DeleteSseConnectInput{
					SseConnectId: c.SseConnectId, DryRun: aws.Bool(true),
				})
				requireErrorCode(t, err, "ConflictException")

				require.Eventually(t, func() bool {
					g, getErr := client.GetSseConnect(
						ctx,
						&networkmanagersdk.GetSseConnectInput{SseConnectId: c.SseConnectId},
					)

					return getErr == nil && g.SseConnect.State == types.SseConnectStateAvailable
				}, defaultAsyncWait, defaultAsyncPoll)

				_, err = client.DeleteSseConnect(ctx, &networkmanagersdk.DeleteSseConnectInput{
					SseConnectId: c.SseConnectId, DryRun: aws.Bool(true),
				})
				requireErrorCode(t, err, "DryRunOperation")

				del, err := client.DeleteSseConnect(
					ctx,
					&networkmanagersdk.DeleteSseConnectInput{SseConnectId: c.SseConnectId},
				)
				require.NoError(t, err)
				assert.Equal(t, types.SseConnectStateDeleting, del.SseConnect.State)

				require.Eventually(t, func() bool {
					_, getErr := client.GetSseConnect(
						ctx,
						&networkmanagersdk.GetSseConnectInput{SseConnectId: c.SseConnectId},
					)

					return getErr != nil
				}, defaultAsyncWait, defaultAsyncPoll)

				_, err = client.GetSseConnect(ctx, &networkmanagersdk.GetSseConnectInput{SseConnectId: c.SseConnectId})
				requireErrorCode(t, err, "ResourceNotFoundException")
			},
		},
		{
			name: "validation",
			run: func(t *testing.T, client *networkmanagersdk.Client) {
				t.Helper()

				ctx := t.Context()

				_, err := client.CreateSseConnect(ctx, &networkmanagersdk.CreateSseConnectInput{
					SseVendor: aws.String("acme-sse"), SseRegions: []string{"us-east-1"},
				})
				requireErrorCode(t, err, "ValidationException")

				_, err = client.CreateSseConnect(ctx, &networkmanagersdk.CreateSseConnectInput{
					SseVendor: aws.String("acme-sse"), SseRegions: []string{"us-east-1", "mars-north-1"},
				})
				requireErrorCode(t, err, "ValidationException")

				_, err = client.CreateSseConnect(ctx, &networkmanagersdk.CreateSseConnectInput{
					SseVendor: aws.String(
						"acme-sse",
					),
					SseRegions: []string{"us-east-1", "us-west-2"},
					DryRun:     aws.Bool(true),
				})
				requireErrorCode(t, err, "DryRunOperation")

				listed, err := client.ListSseConnects(ctx, &networkmanagersdk.ListSseConnectsInput{})
				require.NoError(t, err)
				assert.Empty(t, listed.SseConnects)
			},
		},
		{
			name: "regions",
			run: func(t *testing.T, client *networkmanagersdk.Client) {
				t.Helper()

				out, err := client.ListSSERegions(t.Context(), &networkmanagersdk.ListSSERegionsInput{
					SseVendor: aws.String("acme-sse"), MaxResults: aws.Int32(5),
				})
				require.NoError(t, err)
				assert.Len(t, out.Regions, 5)
				assert.NotNil(t, out.NextToken)

				next, err := client.ListSSERegions(t.Context(), &networkmanagersdk.ListSSERegionsInput{
					SseVendor: aws.String("acme-sse"), NextToken: out.NextToken,
				})
				require.NoError(t, err)
				assert.NotContains(t, next.Regions, out.Regions[0])
			},
		},
		{
			name: "transit gateway attachment",
			run: func(t *testing.T, client *networkmanagersdk.Client) {
				t.Helper()

				ctx := t.Context()
				c := newAvailableSseConnect(t, client)

				created, err := client.CreateSseConnectTransitGatewayAttachment(ctx,
					&networkmanagersdk.CreateSseConnectTransitGatewayAttachmentInput{
						SseConnectId: c.SseConnectId, TransitGatewayArn: aws.String(sseTestTgwArn),
					})
				require.NoError(t, err)

				att := created.SseConnectTransitGatewayAttachment
				id := att.SseConnectTransitGatewayAttachmentId
				assert.Equal(t, types.SseConnectTransitGatewayAttachmentStateCreating, att.State)
				assert.Equal(t, sseTestTgwArn, aws.ToString(att.TransitGatewayArn))
				assert.Equal(t, rtTestAccountID, aws.ToString(att.OwnerAccountId))

				require.Eventually(t, func() bool {
					g, getErr := client.GetSseConnectTransitGatewayAttachment(
						ctx,
						&networkmanagersdk.GetSseConnectTransitGatewayAttachmentInput{
							SseConnectTransitGatewayAttachmentId: id,
						},
					)

					return getErr == nil &&
						g.SseConnectTransitGatewayAttachment.State == types.SseConnectTransitGatewayAttachmentStateAvailable
				}, defaultAsyncWait, defaultAsyncPoll)

				listed, err := client.ListSseConnectTransitGatewayAttachments(ctx,
					&networkmanagersdk.ListSseConnectTransitGatewayAttachmentsInput{SseConnectId: c.SseConnectId})
				require.NoError(t, err)
				require.Len(t, listed.SseConnectTransitGatewayAttachments, 1)

				other, err := client.ListSseConnectTransitGatewayAttachments(
					ctx,
					&networkmanagersdk.ListSseConnectTransitGatewayAttachmentsInput{
						SseConnectId: aws.String("sse-connect-none"),
					},
				)
				require.NoError(t, err)
				assert.Empty(t, other.SseConnectTransitGatewayAttachments)

				got, err := client.GetSseConnect(
					ctx,
					&networkmanagersdk.GetSseConnectInput{SseConnectId: c.SseConnectId},
				)
				require.NoError(t, err)
				require.Len(t, got.SseConnect.AttachmentRegions, 1)
				assert.Equal(t, "us-west-2", aws.ToString(got.SseConnect.AttachmentRegions[0].RegionName))

				routes, err := client.GetSseConnectRoutes(ctx, &networkmanagersdk.GetSseConnectRoutesInput{
					SseConnectId: c.SseConnectId, RegionName: aws.String("us-west-2"),
				})
				require.NoError(t, err)
				require.Len(t, routes.Routes, 4)

				filtered, err := client.GetSseConnectRoutes(ctx, &networkmanagersdk.GetSseConnectRoutesInput{
					SseConnectId: c.SseConnectId,
					RegionName:   aws.String("us-west-2"),
					DestinationFilters: map[string][]string{
						"sse-connect-transit-gateway-attachment-id": {aws.ToString(id)},
					},
					ExactCidrMatches: []string{"0.0.0.0/0"},
				})
				require.NoError(t, err)
				require.Len(t, filtered.Routes, 1)
				assert.Equal(t, types.SseConnectRouteSourceSse, filtered.Routes[0].Source)
				assert.Equal(
					t,
					aws.ToString(id),
					aws.ToString(
						filtered.Routes[0].Destinations[0].TransitGatewayDestination.SseConnectTransitGatewayAttachmentId,
					),
				)

				_, err = client.GetSseConnectRoutes(ctx, &networkmanagersdk.GetSseConnectRoutesInput{
					SseConnectId: c.SseConnectId, RegionName: aws.String("ap-south-1"),
				})
				requireErrorCode(t, err, "ValidationException")

				_, err = client.DeleteSseConnect(
					ctx,
					&networkmanagersdk.DeleteSseConnectInput{SseConnectId: c.SseConnectId},
				)
				requireErrorCode(t, err, "ConflictException")

				_, err = client.DeleteSseConnectTransitGatewayAttachment(
					ctx,
					&networkmanagersdk.DeleteSseConnectTransitGatewayAttachmentInput{
						SseConnectTransitGatewayAttachmentId: id,
					},
				)
				require.NoError(t, err)

				require.Eventually(t, func() bool {
					_, getErr := client.GetSseConnectTransitGatewayAttachment(
						ctx,
						&networkmanagersdk.GetSseConnectTransitGatewayAttachmentInput{
							SseConnectTransitGatewayAttachmentId: id,
						},
					)

					return getErr != nil
				}, defaultAsyncWait, defaultAsyncPoll)

				_, err = client.DeleteSseConnect(
					ctx,
					&networkmanagersdk.DeleteSseConnectInput{SseConnectId: c.SseConnectId},
				)
				require.NoError(t, err)
			},
		},
		{
			name: "core network attachment",
			run: func(t *testing.T, client *networkmanagersdk.Client) {
				t.Helper()

				ctx := t.Context()
				c := newAvailableSseConnect(t, client)
				cn := createTestCoreNetwork(t, client)

				created, err := client.CreateSseConnectAttachment(
					ctx,
					&networkmanagersdk.CreateSseConnectAttachmentInput{
						CoreNetworkId: cn.CoreNetwork.CoreNetworkId, SseConnectArn: c.SseConnectArn,
					},
				)
				require.NoError(t, err)

				att := created.SseConnectAttachment
				assert.Equal(t, aws.ToString(c.SseConnectArn), aws.ToString(att.SseConnectArn))
				assert.Equal(t, types.AttachmentState("CREATING"), att.Attachment.State)

				id := att.Attachment.AttachmentId

				got, err := client.GetSseConnectAttachment(
					ctx,
					&networkmanagersdk.GetSseConnectAttachmentInput{AttachmentId: id},
				)
				require.NoError(t, err)
				assert.Equal(t, aws.ToString(id), aws.ToString(got.SseConnectAttachment.Attachment.AttachmentId))

				_, err = client.CreateSseConnectAttachment(ctx, &networkmanagersdk.CreateSseConnectAttachmentInput{
					CoreNetworkId: cn.CoreNetwork.CoreNetworkId, SseConnectArn: c.SseConnectArn,
				})
				requireErrorCode(t, err, "ConflictException")

				_, err = client.UpdateSseConnect(ctx, &networkmanagersdk.UpdateSseConnectInput{
					SseConnectId: c.SseConnectId, SseRegions: []string{"us-east-1", "eu-west-1"},
				})
				requireErrorCode(t, err, "ConflictException")

				_, err = client.DeleteSseConnect(
					ctx,
					&networkmanagersdk.DeleteSseConnectInput{SseConnectId: c.SseConnectId},
				)
				requireErrorCode(t, err, "ConflictException")

				routes, err := client.GetSseConnectRoutes(ctx, &networkmanagersdk.GetSseConnectRoutesInput{
					SseConnectId: c.SseConnectId, RegionName: aws.String("us-east-1"),
					DestinationFilters: map[string][]string{"sse-route-type": {"DEFAULT"}},
				})
				require.NoError(t, err)
				require.Len(t, routes.Routes, 2)
				assert.Equal(t, types.SseConnectRouteSourceAttachedNetwork, routes.Routes[0].Source)

				_, err = client.GetSseConnectAttachment(ctx, &networkmanagersdk.GetSseConnectAttachmentInput{
					AttachmentId: aws.String("attachment-missing"),
				})
				requireErrorCode(t, err, "ResourceNotFoundException")
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, client := newTestHandlerAndClient(t)
			tc.run(t, client)
		})
	}
}
