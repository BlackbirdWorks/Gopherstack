package networkfirewall_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	sdk "github.com/aws/aws-sdk-go-v2/service/networkfirewall"
	"github.com/aws/aws-sdk-go-v2/service/networkfirewall/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func v2Body(groupArn string) *types.FirewallPolicyV2 {
	return &types.FirewallPolicyV2{
		FirewallDefaultAction: types.PolicyDefaultActionDrop,
		PolicyMode:            types.PolicyModeEnforce,
		FirewallRuleGroupEntries: []types.FirewallRuleGroupEntry{
			{ResourceArn: aws.String(groupArn), Priority: aws.Int32(10)},
		},
		StatefulEngineOptions: &types.StatefulEngineOptionsV2{
			StreamExceptionPolicy: types.StreamExceptionPolicyV2Reject,
		},
	}
}

func TestFirewallPolicyV2(t *testing.T) {
	t.Parallel()

	tests := []struct {
		run  func(t *testing.T, f *fixture)
		name string
	}{
		{name: "round trip", run: func(t *testing.T, f *fixture) {
			t.Helper()

			g := f.statefulGroup(t, "sf")
			created, err := f.client.CreateFirewallPolicyV2(t.Context(), &sdk.CreateFirewallPolicyV2Input{
				FirewallPolicyV2Name: aws.String("ng"),
				FirewallPolicyV2:     v2Body(aws.ToString(g.RuleGroupResponse.RuleGroupArn)),
				Description:          aws.String("next gen"),
				Tags:                 []types.Tag{{Key: aws.String("env"), Value: aws.String("dev")}},
			})
			require.NoError(t, err)

			resp := created.FirewallPolicyV2Response
			assert.Contains(t, aws.ToString(resp.FirewallPolicyV2Arn), ":firewall-policy/ng")
			assert.Equal(t, types.ResourceStatusActive, resp.FirewallPolicyV2Status)
			assert.EqualValues(t, 10, aws.ToInt32(resp.ConsumedFirewallRuleCapacity))

			d, err := f.client.DescribeFirewallPolicyV2(t.Context(), &sdk.DescribeFirewallPolicyV2Input{
				FirewallPolicyV2Name: aws.String("ng"),
			})
			require.NoError(t, err)
			assert.Equal(t, types.PolicyDefaultActionDrop, d.FirewallPolicyV2.FirewallDefaultAction)
			assert.Equal(
				t,
				types.StreamExceptionPolicyV2Reject,
				d.FirewallPolicyV2.StatefulEngineOptions.StreamExceptionPolicy,
			)
			assert.Equal(t, "dev", aws.ToString(d.FirewallPolicyV2Response.Tags[0].Value))
			assert.Equal(t, aws.ToString(created.UpdateToken), aws.ToString(d.UpdateToken))

			list, err := f.client.ListFirewallPoliciesV2(t.Context(), &sdk.ListFirewallPoliciesV2Input{})
			require.NoError(t, err)
			require.Len(t, list.FirewallPoliciesV2, 1)
			assert.Equal(t, "ng", aws.ToString(list.FirewallPoliciesV2[0].Name))

			v1, err := f.client.ListFirewallPolicies(t.Context(), &sdk.ListFirewallPoliciesInput{})
			require.NoError(t, err)
			assert.Empty(t, v1.FirewallPolicies)
		}},
		{name: "update delete and in use", run: func(t *testing.T, f *fixture) {
			t.Helper()

			g := f.statefulGroup(t, "sf")
			groupArn := aws.ToString(g.RuleGroupResponse.RuleGroupArn)
			created, err := f.client.CreateFirewallPolicyV2(t.Context(), &sdk.CreateFirewallPolicyV2Input{
				FirewallPolicyV2Name: aws.String("ng"), FirewallPolicyV2: v2Body(groupArn),
			})
			require.NoError(t, err)

			_, err = f.client.DeleteRuleGroup(
				t.Context(),
				&sdk.DeleteRuleGroupInput{RuleGroupArn: aws.String(groupArn)},
			)
			require.Error(t, err)
			assert.Equal(t, "InvalidOperationException", errCode(t, err))

			_, err = f.client.UpdateFirewallPolicyV2(t.Context(), &sdk.UpdateFirewallPolicyV2Input{
				FirewallPolicyV2Name: aws.String(
					"ng",
				), FirewallPolicyV2: v2Body(groupArn), UpdateToken: aws.String("stale"),
			})
			require.Error(t, err)
			assert.Equal(t, "InvalidTokenException", errCode(t, err))

			body := v2Body(groupArn)
			body.PolicyMode = types.PolicyModeMonitor
			updated, err := f.client.UpdateFirewallPolicyV2(t.Context(), &sdk.UpdateFirewallPolicyV2Input{
				FirewallPolicyV2Name: aws.String("ng"), FirewallPolicyV2: body, UpdateToken: created.UpdateToken,
				DryRun: true,
			})
			require.NoError(t, err)
			assert.NotEqual(t, aws.ToString(created.UpdateToken), aws.ToString(updated.UpdateToken))

			d, err := f.client.DescribeFirewallPolicyV2(t.Context(), &sdk.DescribeFirewallPolicyV2Input{
				FirewallPolicyV2Name: aws.String("ng"),
			})
			require.NoError(t, err)
			assert.Equal(t, types.PolicyModeEnforce, d.FirewallPolicyV2.PolicyMode, "dry run changes nothing")

			updated, err = f.client.UpdateFirewallPolicyV2(t.Context(), &sdk.UpdateFirewallPolicyV2Input{
				FirewallPolicyV2Name: aws.String("ng"), FirewallPolicyV2: body, UpdateToken: created.UpdateToken,
			})
			require.NoError(t, err)

			d, err = f.client.DescribeFirewallPolicyV2(t.Context(), &sdk.DescribeFirewallPolicyV2Input{
				FirewallPolicyV2Arn: created.FirewallPolicyV2Response.FirewallPolicyV2Arn,
			})
			require.NoError(t, err)
			assert.Equal(t, types.PolicyModeMonitor, d.FirewallPolicyV2.PolicyMode)
			assert.Equal(t, aws.ToString(updated.UpdateToken), aws.ToString(d.UpdateToken))

			del, err := f.client.DeleteFirewallPolicyV2(t.Context(), &sdk.DeleteFirewallPolicyV2Input{
				FirewallPolicyV2Name: aws.String("ng"),
			})
			require.NoError(t, err)
			assert.Equal(t, types.ResourceStatusDeleting, del.FirewallPolicyV2Response.FirewallPolicyV2Status)

			_, err = f.client.DescribeFirewallPolicyV2(t.Context(), &sdk.DescribeFirewallPolicyV2Input{
				FirewallPolicyV2Name: aws.String("ng"),
			})
			require.Error(t, err)
			assert.Equal(t, "ResourceNotFoundException", errCode(t, err))

			_, err = f.client.DeleteRuleGroup(
				t.Context(),
				&sdk.DeleteRuleGroupInput{RuleGroupArn: aws.String(groupArn)},
			)
			require.NoError(t, err)
		}},
		{name: "resolved ip validation error", run: func(t *testing.T, f *fixture) {
			t.Helper()

			g, err := f.client.CreateRuleGroup(t.Context(), &sdk.CreateRuleGroupInput{
				RuleGroupName: aws.String("dns"), Type: types.RuleGroupTypeStateful, Capacity: aws.Int32(5),
				Rules: aws.String("pass tls any any -> any any (aws_route_53_resolved_domain; sid:1;)\n"),
			})
			require.NoError(t, err)

			body := v2Body(aws.ToString(g.RuleGroupResponse.RuleGroupArn))
			created, err := f.client.CreateFirewallPolicyV2(t.Context(), &sdk.CreateFirewallPolicyV2Input{
				FirewallPolicyV2Name: aws.String("ng"), FirewallPolicyV2: body,
			})
			require.NoError(t, err)
			require.Len(t, created.FirewallPolicyV2Response.Errors, 1)
			assert.Equal(t, types.FirewallPolicyErrorCodeRoute53ResolvedIpValidationMissing,
				created.FirewallPolicyV2Response.Errors[0].Code)

			body.Route53ResolvedIPValidation = &types.Route53ResolvedIPValidation{
				Action:                   types.Route53ResolvedIPValidationActionAlert,
				DNSExpiryExceptionPolicy: types.DNSExpiryExceptionPolicyContinue,
				DNSFirewallRuleGroupId:   aws.String("rslvr-frg-1"),
			}
			fixed, err := f.client.UpdateFirewallPolicyV2(t.Context(), &sdk.UpdateFirewallPolicyV2Input{
				FirewallPolicyV2Name: aws.String("ng"), FirewallPolicyV2: body, UpdateToken: created.UpdateToken,
			})
			require.NoError(t, err)
			assert.Empty(t, fixed.FirewallPolicyV2Response.Errors)
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tt.run(t, newFixture(t))
		})
	}
}

func TestFirewallPolicyV2Validation(t *testing.T) {
	t.Parallel()

	missing := "arn:aws:network-firewall:us-east-1:123456789012:stateful-rulegroup/none"
	tests := []struct {
		mutate  func(p *types.FirewallPolicyV2)
		name    string
		wantErr string
	}{
		{name: "duplicate priority", wantErr: "InvalidRequestException", mutate: func(p *types.FirewallPolicyV2) {
			p.FirewallRuleGroupEntries = append(p.FirewallRuleGroupEntries, p.FirewallRuleGroupEntries[0])
		}},
		{name: "missing rule group", wantErr: "ResourceNotFoundException", mutate: func(p *types.FirewallPolicyV2) {
			p.FirewallRuleGroupEntries[0].ResourceArn = aws.String(missing)
		}},
		{name: "entry without source", wantErr: "InvalidRequestException", mutate: func(p *types.FirewallPolicyV2) {
			p.FirewallRuleGroupEntries[0].ResourceArn = nil
		}},
		{name: "missing tls config", wantErr: "ResourceNotFoundException", mutate: func(p *types.FirewallPolicyV2) {
			p.TLSInspectionConfigurationArn = aws.String(
				"arn:aws:network-firewall:us-east-1:123456789012:tls-configuration/none",
			)
		}},
		{name: "bad default action", wantErr: "InvalidRequestException", mutate: func(p *types.FirewallPolicyV2) {
			p.FirewallDefaultAction = "PASS"
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)
			g := f.statefulGroup(t, "sf")
			body := v2Body(aws.ToString(g.RuleGroupResponse.RuleGroupArn))
			tt.mutate(body)

			_, err := f.client.CreateFirewallPolicyV2(t.Context(), &sdk.CreateFirewallPolicyV2Input{
				FirewallPolicyV2Name: aws.String("ng"), FirewallPolicyV2: body,
			})
			require.Error(t, err)
			assert.Equal(t, tt.wantErr, errCode(t, err))
		})
	}
}
