package networkmanager_test

import (
	"fmt"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	networkmanagersdk "github.com/aws/aws-sdk-go-v2/service/networkmanager"
	"github.com/aws/aws-sdk-go-v2/service/networkmanager/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/networkmanager"
)

type vpcCidrResolver struct {
	*fakeEC2Resolver
	cidrs map[string][]string
}

func (r *vpcCidrResolver) VpcCidrBlocks(vpcArn string) []string { return r.cidrs[vpcArn] }

const (
	dryRunVpcA = "arn:aws:ec2:us-east-1:000000000000:vpc/vpc-aaa"
	dryRunVpcB = "arn:aws:ec2:us-east-1:000000000000:vpc/vpc-bbb"
)

func dryRunPolicy(extraActions string) string {
	rule := func(n int, seg string) string {
		return fmt.Sprintf(`{"rule-number":%d,"conditions":[{"type":"tag-value","key":"seg","value":%q,`+
			`"operator":"equals"}],"action":{"association-method":"constant","segment":%q}}`, n, seg, seg)
	}

	return `{"version":"2021.12","core-network-configuration":{"asn-ranges":["64512-65534"],` +
		`"edge-locations":[{"location":"us-east-1"},{"location":"eu-west-1"}]},` +
		`"segments":[{"name":"prod"},{"name":"dev"}],"segment-actions":[` + extraActions + `],` +
		`"attachment-policies":[` + rule(100, "prod") + `,` + rule(200, "dev") + `]}`
}

type dryRunEnv struct {
	client *networkmanagersdk.Client
	cnID   *string
}

func newDryRunEnv(t *testing.T) dryRunEnv {
	t.Helper()

	h, client := newTestHandlerAndClient(t)
	h.Backend.SetEC2Resolver(&vpcCidrResolver{
		fakeEC2Resolver: &fakeEC2Resolver{},
		cidrs:           map[string][]string{dryRunVpcA: {"10.1.0.0/16"}, dryRunVpcB: {"10.2.0.0/16"}},
	})

	ctx := t.Context()
	gn, err := client.CreateGlobalNetwork(ctx, &networkmanagersdk.CreateGlobalNetworkInput{})
	require.NoError(t, err)

	cn, err := client.CreateCoreNetwork(ctx, &networkmanagersdk.CreateCoreNetworkInput{
		GlobalNetworkId: gn.GlobalNetwork.GlobalNetworkId, PolicyDocument: aws.String(dryRunPolicy("")),
	})
	require.NoError(t, err)

	for vpc, seg := range map[string]string{dryRunVpcA: "prod", dryRunVpcB: "dev"} {
		att, attErr := client.CreateVpcAttachment(ctx, &networkmanagersdk.CreateVpcAttachmentInput{
			CoreNetworkId: cn.CoreNetwork.CoreNetworkId, VpcArn: aws.String(vpc),
			SubnetArns: []string{"arn:aws:ec2:us-east-1:000000000000:subnet/subnet-1"},
			Tags:       []types.Tag{{Key: aws.String("seg"), Value: aws.String(seg)}},
		})
		require.NoError(t, attErr)

		id := att.VpcAttachment.Attachment.AttachmentId
		_, attErr = client.AcceptAttachment(ctx, &networkmanagersdk.AcceptAttachmentInput{AttachmentId: id})
		require.NoError(t, attErr)

		require.Eventually(t, func() bool {
			g, getErr := client.GetVpcAttachment(ctx, &networkmanagersdk.GetVpcAttachmentInput{AttachmentId: id})

			return getErr == nil && g.VpcAttachment.Attachment.State == types.AttachmentStateAvailable
		}, defaultAsyncWait, defaultAsyncPoll)
	}

	return dryRunEnv{client: client, cnID: cn.CoreNetwork.CoreNetworkId}
}

func (e dryRunEnv) putPolicy(t *testing.T, doc string) int32 {
	t.Helper()

	out, err := e.client.PutCoreNetworkPolicy(t.Context(), &networkmanagersdk.PutCoreNetworkPolicyInput{
		CoreNetworkId: e.cnID, PolicyDocument: aws.String(doc),
	})
	require.NoError(t, err)

	return aws.ToInt32(out.CoreNetworkPolicy.PolicyVersionId)
}

func (e dryRunEnv) dryRunState(t *testing.T, version int32) *types.CoreNetworkPolicy {
	t.Helper()

	out, err := e.client.GetCoreNetworkPolicy(t.Context(), &networkmanagersdk.GetCoreNetworkPolicyInput{
		CoreNetworkId: e.cnID, PolicyVersionId: aws.Int32(version),
	})
	require.NoError(t, err)

	return out.CoreNetworkPolicy
}

func (e dryRunEnv) startAndWait(t *testing.T, version int32, want types.DryRunState) *types.CoreNetworkPolicy {
	t.Helper()

	out, err := e.client.StartCoreNetworkPolicyDryRun(t.Context(), &networkmanagersdk.StartCoreNetworkPolicyDryRunInput{
		CoreNetworkId: e.cnID, PolicyVersionId: aws.Int32(version),
	})
	require.NoError(t, err)
	assert.Equal(t, types.DryRunStatePending, out.DryRunState)
	assert.Equal(t, version, aws.ToInt32(out.PolicyVersionId))

	require.Eventually(t, func() bool { return e.dryRunState(t, version).DryRunState == want },
		defaultAsyncWait, defaultAsyncPoll)

	return e.dryRunState(t, version)
}

func TestDryRunRoutes_Filters(t *testing.T) {
	t.Parallel()

	env := newDryRunEnv(t)
	v2 := env.putPolicy(t, dryRunPolicy(`
{"action":"share","mode":"attachment-route","segment":"prod","share-with":["dev"]},
{"action":"create-route","segment":"prod","destination-cidr-blocks":["0.0.0.0/0"],"destinations":["blackhole"]}`))
	env.startAndWait(t, v2, types.DryRunStateAvailable)

	tests := []struct {
		name    string
		want    []string
		changes []types.DryRunChangeState
		in      networkmanagersdk.ListCoreNetworkDryRunRoutesInput
	}{
		{
			name: "prod all",
			in:   networkmanagersdk.ListCoreNetworkDryRunRoutesInput{SegmentName: aws.String("prod")},
			want: []string{"0.0.0.0/0", "10.1.0.0/16"},
			changes: []types.DryRunChangeState{
				types.DryRunChangeStateAdded, types.DryRunChangeStateNoChanges,
			},
		},
		{
			name: "dev shared",
			in:   networkmanagersdk.ListCoreNetworkDryRunRoutesInput{SegmentName: aws.String("dev")},
			want: []string{"10.1.0.0/16", "10.2.0.0/16"},
			changes: []types.DryRunChangeState{
				types.DryRunChangeStateAdded, types.DryRunChangeStateNoChanges,
			},
		},
		{
			name: "blackhole state",
			in: networkmanagersdk.ListCoreNetworkDryRunRoutesInput{
				SegmentName: aws.String("prod"), States: []types.RouteState{types.RouteStateBlackhole},
			},
			want: []string{"0.0.0.0/0"}, changes: []types.DryRunChangeState{types.DryRunChangeStateAdded},
		},
		{
			name: "static type",
			in: networkmanagersdk.ListCoreNetworkDryRunRoutesInput{
				SegmentName: aws.String("prod"), Types: []types.RouteType{types.RouteTypeStatic},
			},
			want: []string{"0.0.0.0/0"}, changes: []types.DryRunChangeState{types.DryRunChangeStateAdded},
		},
		{
			name: "added only",
			in: networkmanagersdk.ListCoreNetworkDryRunRoutesInput{
				SegmentName: aws.String(
					"dev",
				), DryRunChangeStates: []types.DryRunChangeState{types.DryRunChangeStateAdded},
			},
			want: []string{"10.1.0.0/16"}, changes: []types.DryRunChangeState{types.DryRunChangeStateAdded},
		},
		{
			name: "subnet of",
			in: networkmanagersdk.ListCoreNetworkDryRunRoutesInput{
				SegmentName: aws.String("prod"), SubnetOfMatches: []string{"10.0.0.0/8"},
			},
			want: []string{"10.1.0.0/16"}, changes: []types.DryRunChangeState{types.DryRunChangeStateNoChanges},
		},
		{
			name: "supernet of",
			in: networkmanagersdk.ListCoreNetworkDryRunRoutesInput{
				SegmentName: aws.String("prod"), SupernetOfMatches: []string{"10.1.2.0/24"},
			},
			want: []string{"0.0.0.0/0", "10.1.0.0/16"},
			changes: []types.DryRunChangeState{
				types.DryRunChangeStateAdded, types.DryRunChangeStateNoChanges,
			},
		},
		{
			name: "longest prefix",
			in: networkmanagersdk.ListCoreNetworkDryRunRoutesInput{
				SegmentName: aws.String("prod"), LongestPrefixMatches: []string{"10.1.2.3/32"},
			},
			want: []string{"10.1.0.0/16"}, changes: []types.DryRunChangeState{types.DryRunChangeStateNoChanges},
		},
		{
			name: "exact cidr",
			in: networkmanagersdk.ListCoreNetworkDryRunRoutesInput{
				SegmentName: aws.String("prod"), ExactCidrMatches: []string{"0.0.0.0/0"},
			},
			want: []string{"0.0.0.0/0"}, changes: []types.DryRunChangeState{types.DryRunChangeStateAdded},
		},
		{
			name: "destination resource id",
			in: networkmanagersdk.ListCoreNetworkDryRunRoutesInput{
				SegmentName: aws.String("dev"), DestinationFilters: map[string][]string{"RESOURCE_ID": {"vpc-bbb"}},
			},
			want: []string{"10.2.0.0/16"}, changes: []types.DryRunChangeState{types.DryRunChangeStateNoChanges},
		},
		{
			name: "overlapping only",
			in: networkmanagersdk.ListCoreNetworkDryRunRoutesInput{
				SegmentName: aws.String("prod"), IsOverlappingRoute: true,
			},
			want: []string{"0.0.0.0/0", "10.1.0.0/16"},
			changes: []types.DryRunChangeState{
				types.DryRunChangeStateAdded, types.DryRunChangeStateNoChanges,
			},
		},
		{
			name: "prefix list matches none",
			in: networkmanagersdk.ListCoreNetworkDryRunRoutesInput{
				SegmentName: aws.String("prod"), PrefixListIds: []string{"pl-1"},
			},
		},
		{
			name: "other edge location",
			in: networkmanagersdk.ListCoreNetworkDryRunRoutesInput{
				SegmentName: aws.String("dev"), EdgeLocation: aws.String("eu-west-1"),
			},
			want: []string{"10.1.0.0/16", "10.2.0.0/16"},
			changes: []types.DryRunChangeState{
				types.DryRunChangeStateAdded, types.DryRunChangeStateNoChanges,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			in := tt.in
			in.CoreNetworkId = env.cnID
			in.PolicyVersionId = aws.Int32(v2)

			if in.EdgeLocation == nil {
				in.EdgeLocation = aws.String("us-east-1")
			}

			out, err := env.client.ListCoreNetworkDryRunRoutes(t.Context(), &in)
			require.NoError(t, err)

			var got []string

			var gotChanges []types.DryRunChangeState

			for _, r := range out.NetworkRoutes {
				got = append(got, aws.ToString(r.DestinationCidrBlock))
				gotChanges = append(gotChanges, r.DryRunChangeState)
			}

			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.changes, gotChanges)
		})
	}
}

func TestDryRunRoutes_RouteShape(t *testing.T) {
	t.Parallel()

	env := newDryRunEnv(t)
	v2 := env.putPolicy(
		t,
		dryRunPolicy(
			`{"action":"create-route","segment":"prod","destination-cidr-blocks":["0.0.0.0/0"],"destinations":["blackhole"]}`,
		),
	)
	env.startAndWait(t, v2, types.DryRunStateAvailable)

	out, err := env.client.ListCoreNetworkDryRunRoutes(t.Context(), &networkmanagersdk.ListCoreNetworkDryRunRoutesInput{
		CoreNetworkId: env.cnID, PolicyVersionId: aws.Int32(v2), EdgeLocation: aws.String("us-east-1"),
		SegmentName: aws.String("prod"), ExactCidrMatches: []string{"10.1.0.0/16"},
	})
	require.NoError(t, err)
	require.Len(t, out.NetworkRoutes, 1)

	r := out.NetworkRoutes[0]
	assert.Equal(t, types.RouteTypePropagated, r.Type)
	assert.Equal(t, types.RouteStateActive, r.State)
	assert.True(t, r.IsOverlappingRoute)
	require.Len(t, r.Destinations, 1)
	assert.Equal(t, "vpc-aaa", aws.ToString(r.Destinations[0].ResourceId))
	assert.Equal(t, "VPC", aws.ToString(r.Destinations[0].ResourceType))
	assert.Equal(t, "prod", aws.ToString(r.Destinations[0].SegmentName))
	assert.NotEmpty(t, aws.ToString(r.Destinations[0].CoreNetworkAttachmentId))
}

func TestDryRunRoutes_Lifecycle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		run  func(t *testing.T, env dryRunEnv)
		name string
	}{
		{name: "failed on undefined segment", run: func(t *testing.T, env dryRunEnv) {
			t.Helper()

			v := env.putPolicy(
				t,
				dryRunPolicy(
					`{"action":"create-route","segment":"nope","destination-cidr-blocks":["1.1.1.0/24"],"destinations":["blackhole"]}`,
				),
			)
			p := env.startAndWait(t, v, types.DryRunStateFailed)
			assert.Contains(t, aws.ToString(p.DryRunFailureReason), "nope")
			assert.NotNil(t, p.DryRunUpdatedAt)

			_, err := env.client.ListCoreNetworkDryRunRoutes(
				t.Context(),
				&networkmanagersdk.ListCoreNetworkDryRunRoutesInput{
					CoreNetworkId: env.cnID, PolicyVersionId: aws.Int32(v), EdgeLocation: aws.String("us-east-1"),
					SegmentName: aws.String("prod"),
				},
			)
			requireErrorCode(t, err, "ConflictException")
		}},
		{name: "list before start", run: func(t *testing.T, env dryRunEnv) {
			t.Helper()

			v := env.putPolicy(t, dryRunPolicy(""))
			_, err := env.client.ListCoreNetworkDryRunRoutes(
				t.Context(),
				&networkmanagersdk.ListCoreNetworkDryRunRoutesInput{
					CoreNetworkId: env.cnID, PolicyVersionId: aws.Int32(v), EdgeLocation: aws.String("us-east-1"),
					SegmentName: aws.String("prod"),
				},
			)
			requireErrorCode(t, err, "ConflictException")
		}},
		{name: "needs segment or nfg", run: func(t *testing.T, env dryRunEnv) {
			t.Helper()

			v := env.putPolicy(t, dryRunPolicy(""))
			env.startAndWait(t, v, types.DryRunStateAvailable)
			_, err := env.client.ListCoreNetworkDryRunRoutes(
				t.Context(),
				&networkmanagersdk.ListCoreNetworkDryRunRoutesInput{
					CoreNetworkId: env.cnID, PolicyVersionId: aws.Int32(v), EdgeLocation: aws.String("us-east-1"),
				},
			)
			requireErrorCode(t, err, "ValidationException")
		}},
		{name: "unknown version", run: func(t *testing.T, env dryRunEnv) {
			t.Helper()

			_, err := env.client.StartCoreNetworkPolicyDryRun(
				t.Context(),
				&networkmanagersdk.StartCoreNetworkPolicyDryRunInput{
					CoreNetworkId: env.cnID, PolicyVersionId: aws.Int32(99),
				},
			)
			requireErrorCode(t, err, "ResourceNotFoundException")
		}},
		{name: "stale after execute", run: func(t *testing.T, env dryRunEnv) {
			t.Helper()

			v := env.putPolicy(t, dryRunPolicy(""))
			env.startAndWait(t, v, types.DryRunStateAvailable)

			require.Eventually(t, func() bool {
				_, err := env.client.ExecuteCoreNetworkChangeSet(
					t.Context(),
					&networkmanagersdk.ExecuteCoreNetworkChangeSetInput{
						CoreNetworkId: env.cnID, PolicyVersionId: aws.Int32(v),
					},
				)

				return err == nil
			}, defaultAsyncWait, defaultAsyncPoll)
			require.Eventually(t, func() bool { return env.dryRunState(t, v).DryRunState == types.DryRunStateStale },
				defaultAsyncWait, defaultAsyncPoll)
		}},
		{name: "client token replay", run: func(t *testing.T, env dryRunEnv) {
			t.Helper()

			v := env.putPolicy(t, dryRunPolicy(""))
			in := &networkmanagersdk.StartCoreNetworkPolicyDryRunInput{
				CoreNetworkId: env.cnID, PolicyVersionId: aws.Int32(v), ClientToken: aws.String("tok"),
			}
			_, err := env.client.StartCoreNetworkPolicyDryRun(t.Context(), in)
			require.NoError(t, err)
			require.Eventually(
				t,
				func() bool { return env.dryRunState(t, v).DryRunState == types.DryRunStateAvailable },
				defaultAsyncWait,
				defaultAsyncPoll,
			)

			again, err := env.client.StartCoreNetworkPolicyDryRun(t.Context(), in)
			require.NoError(t, err)
			assert.Equal(t, types.DryRunStateAvailable, again.DryRunState)
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tt.run(t, newDryRunEnv(t))
		})
	}
}

var _ networkmanager.EC2VpcCidrResolver = (*vpcCidrResolver)(nil)
