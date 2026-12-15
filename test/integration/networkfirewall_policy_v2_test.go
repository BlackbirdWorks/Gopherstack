package integration_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	nfsdk "github.com/aws/aws-sdk-go-v2/service/networkfirewall"
	nftypes "github.com/aws/aws-sdk-go-v2/service/networkfirewall/types"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestIntegration_NetworkFirewall_PolicyV2 drives the Next Generation policy lifecycle through the real SDK.
func TestIntegration_NetworkFirewall_PolicyV2(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	client := createNetworkFirewallClient(t)
	suffix := uuid.NewString()[:8]

	group, err := client.CreateRuleGroup(ctx, &nfsdk.CreateRuleGroupInput{
		RuleGroupName: aws.String("integ-v2-rg-" + suffix), Type: nftypes.RuleGroupTypeStateful,
		Capacity: aws.Int32(10), Rules: aws.String("pass tcp any any -> any 80 (sid:1;)\n"),
	})
	require.NoError(t, err)

	groupArn := group.RuleGroupResponse.RuleGroupArn
	name := aws.String("integ-v2-" + suffix)
	body := &nftypes.FirewallPolicyV2{
		FirewallDefaultAction: nftypes.PolicyDefaultActionDrop,
		PolicyMode:            nftypes.PolicyModeEnforce,
		FirewallRuleGroupEntries: []nftypes.FirewallRuleGroupEntry{
			{ResourceArn: groupArn, Priority: aws.Int32(5)},
		},
	}

	created, err := client.CreateFirewallPolicyV2(ctx, &nfsdk.CreateFirewallPolicyV2Input{
		FirewallPolicyV2Name: name, FirewallPolicyV2: body,
		Tags: []nftypes.Tag{{Key: aws.String("env"), Value: aws.String("integ")}},
	})
	require.NoError(t, err)
	assert.EqualValues(t, 10, aws.ToInt32(created.FirewallPolicyV2Response.ConsumedFirewallRuleCapacity))

	_, err = client.DeleteRuleGroup(ctx, &nfsdk.DeleteRuleGroupInput{RuleGroupArn: groupArn})
	require.Error(t, err, "a referenced rule group cannot be deleted")

	body.PolicyMode = nftypes.PolicyModeMonitor
	updated, err := client.UpdateFirewallPolicyV2(ctx, &nfsdk.UpdateFirewallPolicyV2Input{
		FirewallPolicyV2Name: name, FirewallPolicyV2: body, UpdateToken: created.UpdateToken,
	})
	require.NoError(t, err)

	described, err := client.DescribeFirewallPolicyV2(ctx, &nfsdk.DescribeFirewallPolicyV2Input{
		FirewallPolicyV2Arn: created.FirewallPolicyV2Response.FirewallPolicyV2Arn,
	})
	require.NoError(t, err)
	assert.Equal(t, nftypes.PolicyModeMonitor, described.FirewallPolicyV2.PolicyMode)
	assert.Equal(t, aws.ToString(updated.UpdateToken), aws.ToString(described.UpdateToken))

	listed, err := client.ListFirewallPoliciesV2(ctx, &nfsdk.ListFirewallPoliciesV2Input{})
	require.NoError(t, err)

	found := false

	for _, p := range listed.FirewallPoliciesV2 {
		found = found || aws.ToString(p.Name) == aws.ToString(name)
	}

	assert.True(t, found)

	_, err = client.DeleteFirewallPolicyV2(ctx, &nfsdk.DeleteFirewallPolicyV2Input{FirewallPolicyV2Name: name})
	require.NoError(t, err)

	_, err = client.DeleteRuleGroup(ctx, &nfsdk.DeleteRuleGroupInput{RuleGroupArn: groupArn})
	require.NoError(t, err)
}
