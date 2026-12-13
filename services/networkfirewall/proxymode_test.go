package networkfirewall_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	sdk "github.com/aws/aws-sdk-go-v2/service/networkfirewall"
	"github.com/aws/aws-sdk-go-v2/service/networkfirewall/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeNet struct {
	lists map[string]int
}

func (f fakeNet) PrefixListCIDRCount(arn string) (int, bool) {
	n, ok := f.lists[arn]

	return n, ok
}

const testPrefixList = "arn:aws:ec2:us-east-1:123456789012:prefix-list/pl-0123"

func TestProxyModeFirewallRejected(t *testing.T) {
	t.Parallel()

	endpoint := &types.VpcEndpoint{
		VpcId: aws.String(testVpc), SubnetMappings: []types.SubnetMapping{{SubnetId: aws.String("subnet-aaaa")}},
	}
	nats := []types.NatGatewayCreateMapping{{SubnetId: aws.String("subnet-bbbb"), PrivateIps: []string{"10.0.1.10"}}}

	tests := []struct {
		in   *sdk.CreateFirewallInput
		name string
	}{
		{
			name: "endpoint and nat mappings",
			in:   &sdk.CreateFirewallInput{VpcEndpoint: endpoint, NatGatewayCreateMappings: nats},
		},
		{name: "endpoint only", in: &sdk.CreateFirewallInput{VpcEndpoint: endpoint}},
		{name: "nat mappings only", in: &sdk.CreateFirewallInput{NatGatewayCreateMappings: nats}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)
			tc.in.FirewallName = aws.String("px")
			tc.in.FirewallPolicyArn = f.policy(t, "pol").FirewallPolicyResponse.FirewallPolicyArn

			_, err := f.client.CreateFirewall(t.Context(), tc.in)
			assert.Equal(t, "InvalidRequestException", errCode(t, err))
		})
	}
}

func TestFirewallCapacityUsage(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.handler.SetNetworkResolver(fakeNet{lists: map[string]int{testPrefixList: 7}})

	empty := f.policy(t, "empty")
	fw := f.firewall(t, "fw-empty", aws.ToString(empty.FirewallPolicyResponse.FirewallPolicyArn))
	cidrs := fw.FirewallStatus.CapacityUsageSummary.CIDRs
	assert.EqualValues(t, 0, aws.ToInt32(cidrs.UtilizedCIDRCount))
	assert.EqualValues(t, 1_000_000, aws.ToInt32(cidrs.AvailableCIDRCount))

	group, err := f.client.CreateRuleGroup(t.Context(), &sdk.CreateRuleGroupInput{
		RuleGroupName: aws.String("refs"), Type: types.RuleGroupTypeStateful, Capacity: aws.Int32(10),
		RuleGroup: &types.RuleGroup{
			ReferenceSets: &types.ReferenceSets{IPSetReferences: map[string]types.IPSetReference{
				"PL": {ReferenceArn: aws.String(testPrefixList)},
			}},
			RulesSource: &types.RulesSource{RulesString: aws.String("pass tcp $PL any -> any 80 (sid:1;)\n")},
		},
	})
	require.NoError(t, err)

	pol, err := f.client.CreateFirewallPolicy(t.Context(), &sdk.CreateFirewallPolicyInput{
		FirewallPolicyName: aws.String("with-refs"),
		FirewallPolicy: &types.FirewallPolicy{
			StatelessDefaultActions:         []string{"aws:forward_to_sfe"},
			StatelessFragmentDefaultActions: []string{"aws:forward_to_sfe"},
			StatefulRuleGroupReferences: []types.StatefulRuleGroupReference{
				{ResourceArn: group.RuleGroupResponse.RuleGroupArn},
			},
		},
	})
	require.NoError(t, err)

	created := f.firewall(t, "fw-refs", aws.ToString(pol.FirewallPolicyResponse.FirewallPolicyArn))
	cidrs = created.FirewallStatus.CapacityUsageSummary.CIDRs
	assert.EqualValues(t, 7, aws.ToInt32(cidrs.UtilizedCIDRCount))
	assert.EqualValues(t, 1_000_000-7, aws.ToInt32(cidrs.AvailableCIDRCount))
	assert.EqualValues(t, 7, aws.ToInt32(cidrs.IPSetReferences[testPrefixList].ResolvedCIDRCount))
}
