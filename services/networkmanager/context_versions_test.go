package networkmanager_test

import (
	"sync"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	networkmanagersdk "github.com/aws/aws-sdk-go-v2/service/networkmanager"
	"github.com/aws/aws-sdk-go-v2/service/networkmanager/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/networkmanager"
)

const contextTgwArn = "arn:aws:ec2:us-east-1:000000000000:transit-gateway/tgw-0000000000000001"

type contextResolver struct {
	*fakeEC2Resolver
	entries []networkmanager.EC2ContextEntry
	mu      sync.Mutex
}

func (r *contextResolver) set(e ...networkmanager.EC2ContextEntry) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.entries = e
}

func (r *contextResolver) TransitGatewayContexts(string) []networkmanager.EC2ContextEntry {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]networkmanager.EC2ContextEntry(nil), r.entries...)
}

func newAssociatedContextStore(t *testing.T) (*networkmanagersdk.Client, *contextResolver, *string) {
	t.Helper()

	h, client := newTestHandlerAndClient(t)
	res := &contextResolver{fakeEC2Resolver: &fakeEC2Resolver{}}
	h.Backend.SetEC2Resolver(res)

	ctx := t.Context()
	gn, err := client.CreateGlobalNetwork(ctx, &networkmanagersdk.CreateGlobalNetworkInput{})
	require.NoError(t, err)

	cs, err := client.CreateContextStore(
		ctx,
		&networkmanagersdk.CreateContextStoreInput{GlobalNetworkId: gn.GlobalNetwork.GlobalNetworkId},
	)
	require.NoError(t, err)

	id := cs.ContextStore.ContextStoreId

	require.Eventually(t, func() bool {
		g, getErr := client.GetContextStore(ctx, &networkmanagersdk.GetContextStoreInput{ContextStoreId: id})

		return getErr == nil && g.ContextStore.State == types.ContextStoreStateAvailable
	}, defaultAsyncWait, defaultAsyncPoll)

	_, err = client.RegisterTransitGateway(ctx, &networkmanagersdk.RegisterTransitGatewayInput{
		GlobalNetworkId: gn.GlobalNetwork.GlobalNetworkId, TransitGatewayArn: aws.String(contextTgwArn),
	})
	require.NoError(t, err)

	_, err = client.AssociateContextStore(ctx, &networkmanagersdk.AssociateContextStoreInput{
		ContextStoreId: id, TransitGatewayArn: aws.String(contextTgwArn),
	})
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		g, getErr := client.GetContextStoreAssociation(ctx, &networkmanagersdk.GetContextStoreAssociationInput{
			ContextStoreId: id, TransitGatewayArn: aws.String(contextTgwArn),
		})

		return getErr == nil && g.ContextStoreAssociation.State == types.ContextStoreAssociationStateAssociated
	}, defaultAsyncWait, defaultAsyncPoll)

	return client, res, id
}

func TestContextVersions_ListAndChanges(t *testing.T) {
	t.Parallel()

	attach := networkmanager.EC2ContextEntry{
		ContextType: "Attachment", PublicID: "tgw-attach-1", Region: "us-east-1", AttachmentType: "VPC",
	}
	subnet := networkmanager.EC2ContextEntry{
		ContextType: "Subnet", PublicID: "subnet-1", Region: "us-east-1", AvailabilityZone: "use1-az1",
	}
	sg := networkmanager.EC2ContextEntry{
		ContextType: "SegmentId", PublicID: "sg-1", Region: "us-east-1", SegmentType: "SecurityGroup",
	}

	client, res, id := newAssociatedContextStore(t)
	ctx := t.Context()

	empty, err := client.ListContexts(ctx, &networkmanagersdk.ListContextsInput{ContextStoreId: id})
	require.NoError(t, err)
	assert.Empty(t, empty.Contexts)
	assert.Equal(t, "1", aws.ToString(empty.VersionId))

	res.set(attach, subnet)

	listed, err := client.ListContexts(ctx, &networkmanagersdk.ListContextsInput{ContextStoreId: id})
	require.NoError(t, err)
	require.Len(t, listed.Contexts, 2)
	assert.Equal(t, "2", aws.ToString(listed.VersionId))

	byPublic := map[string]types.ContextEntry{}
	for _, c := range listed.Contexts {
		assert.NotEmpty(t, aws.ToString(c.ContextId))
		byPublic[aws.ToString(c.PublicId)] = c
	}

	assert.Equal(t, "VPC", aws.ToString(byPublic["tgw-attach-1"].AttachmentType))
	assert.Equal(t, "use1-az1", aws.ToString(byPublic["subnet-1"].AvailabilityZone))

	ver, err := client.GetContextVersion(ctx, &networkmanagersdk.GetContextVersionInput{ContextStoreId: id})
	require.NoError(t, err)
	assert.Equal(t, "2", aws.ToString(ver.VersionId))

	res.set(attach, sg)

	changes, err := client.ListContextChanges(ctx, &networkmanagersdk.ListContextChangesInput{
		ContextStoreId: id, FromVersionId: aws.String("2"),
	})
	require.NoError(t, err)
	assert.Equal(t, "2", aws.ToString(changes.FromVersionId))
	assert.Equal(t, "3", aws.ToString(changes.ToVersionId))

	got := map[string]types.ContextChangeType{}
	for _, c := range changes.ContextChanges {
		got[aws.ToString(c.Context.PublicId)] = c.ChangeType
	}

	assert.Equal(t, map[string]types.ContextChangeType{
		"sg-1": types.ContextChangeTypeAdded, "subnet-1": types.ContextChangeTypeRemoved,
	}, got)

	same, err := client.ListContextChanges(ctx, &networkmanagersdk.ListContextChangesInput{
		ContextStoreId: id, FromVersionId: aws.String("3"),
	})
	require.NoError(t, err)
	assert.Empty(t, same.ContextChanges)
}

func TestContextVersions_Paging(t *testing.T) {
	t.Parallel()

	client, res, id := newAssociatedContextStore(t)

	entries := make([]networkmanager.EC2ContextEntry, 0, 3)
	for _, n := range []string{"a", "b", "c"} {
		entries = append(
			entries,
			networkmanager.EC2ContextEntry{ContextType: "Subnet", PublicID: "subnet-" + n, Region: "us-east-1"},
		)
	}

	res.set(entries...)

	var seen []string

	p := networkmanagersdk.NewListContextsPaginator(client, &networkmanagersdk.ListContextsInput{
		ContextStoreId: id, MaxResults: aws.Int32(2),
	})

	for p.HasMorePages() {
		out, err := p.NextPage(t.Context())
		require.NoError(t, err)

		for _, c := range out.Contexts {
			seen = append(seen, aws.ToString(c.PublicId))
		}
	}

	assert.ElementsMatch(t, []string{"subnet-a", "subnet-b", "subnet-c"}, seen)
}

func TestContextVersions_Errors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		call func(t *testing.T, c *networkmanagersdk.Client, id *string) error
		name string
		code string
	}{
		{
			name: "unknown store",
			code: "ResourceNotFoundException",
			call: func(t *testing.T, c *networkmanagersdk.Client, _ *string) error {
				t.Helper()

				_, err := c.GetContextVersion(
					t.Context(),
					&networkmanagersdk.GetContextVersionInput{ContextStoreId: aws.String("cs-nope")},
				)

				return err
			},
		},
		{
			name: "unknown from version",
			code: "ResourceNotFoundException",
			call: func(t *testing.T, c *networkmanagersdk.Client, id *string) error {
				t.Helper()

				_, err := c.ListContextChanges(
					t.Context(),
					&networkmanagersdk.ListContextChangesInput{ContextStoreId: id, FromVersionId: aws.String("77")},
				)

				return err
			},
		},
		{
			name: "store not available",
			code: "ConflictException",
			call: func(t *testing.T, c *networkmanagersdk.Client, _ *string) error {
				t.Helper()

				gn, err := c.CreateGlobalNetwork(t.Context(), &networkmanagersdk.CreateGlobalNetworkInput{})
				require.NoError(t, err)

				cs, err := c.CreateContextStore(
					t.Context(),
					&networkmanagersdk.CreateContextStoreInput{GlobalNetworkId: gn.GlobalNetwork.GlobalNetworkId},
				)
				require.NoError(t, err)

				_, err = c.ListContexts(
					t.Context(),
					&networkmanagersdk.ListContextsInput{ContextStoreId: cs.ContextStore.ContextStoreId},
				)

				return err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client, _, id := newAssociatedContextStore(t)
			requireErrorCode(t, tt.call(t, client, id), tt.code)
		})
	}
}
