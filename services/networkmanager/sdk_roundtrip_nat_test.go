package networkmanager_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	networkmanagersdk "github.com/aws/aws-sdk-go-v2/service/networkmanager"
	"github.com/aws/aws-sdk-go-v2/service/networkmanager/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newVpcAttachment(t *testing.T, client *networkmanagersdk.Client) (*string, *string) {
	t.Helper()

	cn := createTestCoreNetwork(t, client)

	created, err := client.CreateVpcAttachment(t.Context(), &networkmanagersdk.CreateVpcAttachmentInput{
		CoreNetworkId: cn.CoreNetwork.CoreNetworkId,
		VpcArn:        aws.String("arn:aws:ec2:us-east-1:000000000000:vpc/vpc-0123456789abcdef0"),
		SubnetArns:    []string{"arn:aws:ec2:us-east-1:000000000000:subnet/subnet-aaa"},
	})
	require.NoError(t, err)

	return cn.CoreNetwork.CoreNetworkId, created.VpcAttachment.Attachment.AttachmentId
}

func natRule(num int32, match, nat string) types.NatRuleRequest {
	return types.NatRuleRequest{
		RuleNumber:      aws.Int32(num),
		MatchSourceCidr: aws.String(match),
		NatCidr:         aws.String(nat),
	}
}

func TestRealClient_AttachmentNatConfiguration(t *testing.T) {
	t.Parallel()

	cases := []struct {
		run  func(t *testing.T, client *networkmanagersdk.Client)
		name string
	}{
		{
			name: "pending acceptance then accept",
			run: func(t *testing.T, client *networkmanagersdk.Client) {
				t.Helper()

				ctx := t.Context()
				coreID, id := newVpcAttachment(t, client)

				out, err := client.UpdateAttachmentNatConfiguration(
					ctx,
					&networkmanagersdk.UpdateAttachmentNatConfigurationInput{
						AttachmentId:          id,
						NatGatewaySupport:     types.NatGatewaySupportValueEnable,
						NatSystemRouteSupport: aws.Bool(true),
						NatGatewayRules:       []types.NatRuleRequest{natRule(10, "10.1.0.0/24", "100.64.0.0/24")},
					},
				)
				require.NoError(t, err)
				assert.Equal(t, types.NatGatewaySupportStatePendingAttachmentAcceptance, out.NatGatewaySupport)
				assert.True(t, aws.ToBool(out.NatSystemRouteSupport))
				require.Len(t, out.NatGatewayRules, 1)
				assert.Equal(t, types.NatRuleStatePendingAttachmentAcceptance, out.NatGatewayRules[0].State)

				_, err = client.AcceptAttachment(ctx, &networkmanagersdk.AcceptAttachmentInput{AttachmentId: id})
				require.NoError(t, err)

				require.Eventually(t, func() bool {
					l, listErr := client.ListAttachmentNatConfigurations(
						ctx,
						&networkmanagersdk.ListAttachmentNatConfigurationsInput{
							AttachmentId: id,
						},
					)

					return listErr == nil && len(l.AttachmentNatConfigurations) == 1 &&
						l.AttachmentNatConfigurations[0].NatGatewaySupport == types.NatGatewaySupportStateEnabled
				}, defaultAsyncWait, defaultAsyncPoll)

				byCore, err := client.ListAttachmentNatConfigurations(
					ctx,
					&networkmanagersdk.ListAttachmentNatConfigurationsInput{
						CoreNetworkId: coreID,
						Filters: map[string][]string{
							"nat-rule-state":      {"ACTIVATED"},
							"nat-gateway-support": {"ENABLED"},
						},
					},
				)
				require.NoError(t, err)
				require.Len(t, byCore.AttachmentNatConfigurations, 1)
				assert.Equal(
					t,
					types.NatRuleStateActivated,
					byCore.AttachmentNatConfigurations[0].NatGatewayRules[0].State,
				)

				none, err := client.ListAttachmentNatConfigurations(
					ctx,
					&networkmanagersdk.ListAttachmentNatConfigurationsInput{
						CoreNetworkId: coreID, Filters: map[string][]string{"rule-number": {"99"}},
					},
				)
				require.NoError(t, err)
				assert.Empty(t, none.AttachmentNatConfigurations)

				got, err := client.GetVpcAttachment(ctx, &networkmanagersdk.GetVpcAttachmentInput{AttachmentId: id})
				require.NoError(t, err)
				assert.Equal(t, types.NatGatewaySupportStateEnabled, got.VpcAttachment.Attachment.NatGatewaySupport)
			},
		},
		{
			name: "update available attachment",
			run: func(t *testing.T, client *networkmanagersdk.Client) {
				t.Helper()

				ctx := t.Context()
				_, id := newVpcAttachment(t, client)

				_, err := client.AcceptAttachment(ctx, &networkmanagersdk.AcceptAttachmentInput{AttachmentId: id})
				require.NoError(t, err)

				require.Eventually(t, func() bool {
					g, getErr := client.GetVpcAttachment(
						ctx,
						&networkmanagersdk.GetVpcAttachmentInput{AttachmentId: id},
					)

					return getErr == nil && g.VpcAttachment.Attachment.State == types.AttachmentStateAvailable
				}, defaultAsyncWait, defaultAsyncPoll)

				out, err := client.UpdateAttachmentNatConfiguration(
					ctx,
					&networkmanagersdk.UpdateAttachmentNatConfigurationInput{
						AttachmentId:      id,
						NatGatewaySupport: types.NatGatewaySupportValueEnable,
						NatGatewayRules: []types.NatRuleRequest{
							natRule(1, "10.1.0.0/24", "100.64.0.0/24"), natRule(2, "10.2.0.0/24", "192.168.5.0/24"),
						},
					},
				)
				require.NoError(t, err)
				assert.Equal(t, types.NatGatewaySupportStateEnabling, out.NatGatewaySupport)
				require.Len(t, out.NatGatewayRules, 2)
				assert.Equal(t, types.NatRuleStateCreating, out.NatGatewayRules[0].State)

				g, err := client.GetVpcAttachment(ctx, &networkmanagersdk.GetVpcAttachmentInput{AttachmentId: id})
				require.NoError(t, err)
				assert.Equal(t, types.AttachmentStateUpdating, g.VpcAttachment.Attachment.State)

				require.Eventually(t, func() bool {
					l, listErr := client.ListAttachmentNatConfigurations(
						ctx,
						&networkmanagersdk.ListAttachmentNatConfigurationsInput{AttachmentId: id},
					)

					return listErr == nil &&
						l.AttachmentNatConfigurations[0].NatGatewaySupport == types.NatGatewaySupportStateEnabled
				}, defaultAsyncWait, defaultAsyncPoll)

				out, err = client.UpdateAttachmentNatConfiguration(
					ctx,
					&networkmanagersdk.UpdateAttachmentNatConfigurationInput{
						AttachmentId:    id,
						NatGatewayRules: []types.NatRuleRequest{natRule(1, "10.1.0.0/24", "100.64.0.0/24")},
					},
				)
				require.NoError(t, err)
				require.Len(t, out.NatGatewayRules, 2)
				assert.Equal(t, types.NatRuleStateDeleting, out.NatGatewayRules[1].State)

				require.Eventually(t, func() bool {
					l, listErr := client.ListAttachmentNatConfigurations(
						ctx,
						&networkmanagersdk.ListAttachmentNatConfigurationsInput{AttachmentId: id},
					)

					return listErr == nil && len(l.AttachmentNatConfigurations[0].NatGatewayRules) == 1
				}, defaultAsyncWait, defaultAsyncPoll)

				_, err = client.UpdateAttachmentNatConfiguration(
					ctx,
					&networkmanagersdk.UpdateAttachmentNatConfigurationInput{
						AttachmentId: id, NatGatewayRules: []types.NatRuleRequest{},
					},
				)
				requireErrorCode(t, err, "ValidationException")

				out, err = client.UpdateAttachmentNatConfiguration(
					ctx,
					&networkmanagersdk.UpdateAttachmentNatConfigurationInput{
						AttachmentId:      id,
						NatGatewayRules:   []types.NatRuleRequest{},
						NatGatewaySupport: types.NatGatewaySupportValueDisable,
					},
				)
				require.NoError(t, err)
				assert.Equal(t, types.NatGatewaySupportStateDisabling, out.NatGatewaySupport)
			},
		},
		{
			name: "validation",
			run: func(t *testing.T, client *networkmanagersdk.Client) {
				t.Helper()

				ctx := t.Context()
				_, id := newVpcAttachment(t, client)

				bad := [][]types.NatRuleRequest{
					{natRule(0, "10.1.0.0/24", "100.64.0.0/24")},
					{natRule(1, "10.1.0.0/24", "100.64.0.0/25")},
					{natRule(1, "10.1.0.0/24", "8.8.8.0/24")},
					{natRule(1, "224.0.0.0/24", "100.64.0.0/24")},
					{natRule(1, "10.1.0.5/24", "100.64.0.0/24")},
					{natRule(1, "10.1.0.0/24", "100.64.0.0/24"), natRule(1, "10.2.0.0/24", "100.64.1.0/24")},
					{natRule(1, "10.1.0.0/24", "100.64.0.0/24"), natRule(2, "10.2.0.0/24", "100.64.0.0/24")},
				}

				for _, rules := range bad {
					_, err := client.UpdateAttachmentNatConfiguration(
						ctx,
						&networkmanagersdk.UpdateAttachmentNatConfigurationInput{
							AttachmentId: id, NatGatewayRules: rules,
						},
					)
					requireErrorCode(t, err, "ValidationException")
				}

				_, err := client.UpdateAttachmentNatConfiguration(
					ctx,
					&networkmanagersdk.UpdateAttachmentNatConfigurationInput{AttachmentId: id},
				)
				requireErrorCode(t, err, "ValidationException")

				_, err = client.UpdateAttachmentNatConfiguration(
					ctx,
					&networkmanagersdk.UpdateAttachmentNatConfigurationInput{
						AttachmentId: id, NatGatewaySupport: types.NatGatewaySupportValueEnable,
					},
				)
				requireErrorCode(t, err, "ValidationException")

				_, err = client.UpdateAttachmentNatConfiguration(
					ctx,
					&networkmanagersdk.UpdateAttachmentNatConfigurationInput{
						AttachmentId: aws.String("attachment-missing"), NatSystemRouteSupport: aws.Bool(true),
					},
				)
				requireErrorCode(t, err, "ResourceNotFoundException")

				_, err = client.ListAttachmentNatConfigurations(
					ctx,
					&networkmanagersdk.ListAttachmentNatConfigurationsInput{},
				)
				requireErrorCode(t, err, "ValidationException")

				_, err = client.ListAttachmentNatConfigurations(
					ctx,
					&networkmanagersdk.ListAttachmentNatConfigurationsInput{
						AttachmentId: id, Filters: map[string][]string{"bogus": {"x"}},
					},
				)
				requireErrorCode(t, err, "ValidationException")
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
