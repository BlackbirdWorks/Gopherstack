package networkfirewall_test

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	sdk "github.com/aws/aws-sdk-go-v2/service/networkfirewall"
	"github.com/aws/aws-sdk-go-v2/service/networkfirewall/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	nf "github.com/blackbirdworks/gopherstack/services/networkfirewall"
)

type fakeContextStores struct {
	byTGW     map[string][]nf.ContextStoreRef
	resources map[string][]nf.ContextStoreResource
}

func (f fakeContextStores) ContextStoresForTransitGateway(id string) []nf.ContextStoreRef {
	return f.byTGW[id]
}

func (f fakeContextStores) ContextStoreResources(id string) []nf.ContextStoreResource {
	return f.resources[id]
}

func newContextStoreFixture(t *testing.T) *fixture {
	t.Helper()

	f := newFixture(t)
	f.handler.SetTransitGatewayResolver(fakeTGWs{"tgw-1": testAccount, "tgw-2": testAccount})
	f.handler.SetContextStoreResolver(fakeContextStores{
		byTGW: map[string][]nf.ContextStoreRef{
			"tgw-1": {{ID: "cs-1", OwnerAccount: testAccount}},
			"tgw-2": {{ID: "cs-2", OwnerAccount: "999999999999"}, {ID: "cs-1", OwnerAccount: testAccount}},
		},
		resources: map[string][]nf.ContextStoreResource{
			"cs-1": {
				{ContextType: "ResourceId", PublicID: "vpc-1", Region: "us-east-1"},
				{ContextType: "Subnet", PublicID: "subnet-1", Region: "us-east-1", AvailabilityZone: "use1-az1"},
				{ContextType: "Subnet", PublicID: "subnet-2", Region: "eu-west-1", AvailabilityZone: "euw1-az1"},
				{ContextType: "SegmentId", PublicID: "sg-1", Region: "us-east-1"},
				{ContextType: "Attachment", PublicID: "tgw-attach-1", Region: "us-east-1", AttachmentType: "VPC"},
			},
		},
	})

	return f
}

func TestContextStores(t *testing.T) {
	t.Parallel()

	ids := func(in []types.ContextStore) []string {
		out := make([]string, 0, len(in))
		for _, c := range in {
			out = append(out, aws.ToString(c.ContextStoreId)+"@"+aws.ToString(c.ContextStoreOwnerAccountId))
		}

		return out
	}

	tests := []struct {
		run  func(t *testing.T, f *fixture)
		name string
	}{
		{name: "none without firewalls", run: func(t *testing.T, f *fixture) {
			t.Helper()

			out, err := f.client.ListContextStores(t.Context(), &sdk.ListContextStoresInput{})
			require.NoError(t, err)
			assert.Empty(t, out.ContextStores)

			_, err = f.client.ListResourcesInContextStore(t.Context(), &sdk.ListResourcesInContextStoreInput{
				ContextStoreId: aws.String("cs-1"),
			})
			var apiErr interface{ ErrorCode() string }
			require.ErrorAs(t, err, &apiErr)
			assert.Equal(t, "ResourceNotFoundException", apiErr.ErrorCode())
		}},
		{name: "attached firewalls expose stores", run: func(t *testing.T, f *fixture) {
			t.Helper()

			_, err := f.tgwFirewall(t, "fw1", "tgw-1", "us-east-1a")
			require.NoError(t, err)

			time.Sleep(10 * transition)

			out, err := f.client.ListContextStores(t.Context(), &sdk.ListContextStoresInput{})
			require.NoError(t, err)
			assert.Equal(t, []string{"cs-1@" + testAccount}, ids(out.ContextStores))

			_, err = f.tgwFirewall(t, "fw2", "tgw-2", "us-east-1a")
			require.NoError(t, err)

			time.Sleep(10 * transition)

			p := sdk.NewListContextStoresPaginator(f.client, &sdk.ListContextStoresInput{MaxResults: aws.Int32(1)})

			var all []types.ContextStore

			for p.HasMorePages() {
				page, perr := p.NextPage(t.Context())
				require.NoError(t, perr)

				all = append(all, page.ContextStores...)
			}

			assert.Equal(t, []string{"cs-1@" + testAccount, "cs-2@999999999999"}, ids(all))
		}},
		{name: "attachment not ready hides stores", run: func(t *testing.T, f *fixture) {
			t.Helper()

			_, err := f.tgwFirewall(t, "fw1", "tgw-1", "us-east-1a")
			require.NoError(t, err)

			out, err := f.client.ListContextStores(t.Context(), &sdk.ListContextStoresInput{})
			require.NoError(t, err)
			assert.Empty(t, out.ContextStores)
		}},
		{name: "resources and filters", run: func(t *testing.T, f *fixture) {
			t.Helper()

			_, err := f.tgwFirewall(t, "fw1", "tgw-1", "us-east-1a")
			require.NoError(t, err)

			time.Sleep(10 * transition)

			cases := []struct {
				filters *types.ContextFilters
				want    []string
			}{
				{nil, []string{"vpc-1", "subnet-1", "subnet-2", "sg-1", "tgw-attach-1"}},
				{&types.ContextFilters{Region: aws.String("eu-west-1")}, []string{"subnet-2"}},
				{&types.ContextFilters{ResourceType: types.ResourceTypeSubnet}, []string{"subnet-1", "subnet-2"}},
				{&types.ContextFilters{ResourceType: types.ResourceTypeVpc}, []string{"vpc-1"}},
				{&types.ContextFilters{ResourceType: types.ResourceTypeSecurityGroup}, []string{"sg-1"}},
				{&types.ContextFilters{ResourceType: types.ResourceTypeTgwAttachment}, []string{"tgw-attach-1"}},
				{&types.ContextFilters{
					Region: aws.String("us-east-1"), ResourceType: types.ResourceTypeSubnet,
				}, []string{"subnet-1"}},
			}

			for _, c := range cases {
				out, lerr := f.client.ListResourcesInContextStore(t.Context(), &sdk.ListResourcesInContextStoreInput{
					ContextStoreId: aws.String("cs-1"), Filters: c.filters,
				})
				require.NoError(t, lerr)

				var got []string

				for _, r := range out.ResourceContexts {
					got = append(got, aws.ToString(r.PublicId))
				}

				assert.Equal(t, c.want, got)
			}

			out, err := f.client.ListResourcesInContextStore(t.Context(), &sdk.ListResourcesInContextStoreInput{
				ContextStoreId: aws.String(
					"cs-1",
				), Filters: &types.ContextFilters{ResourceType: types.ResourceTypeSubnet},
			})
			require.NoError(t, err)
			assert.Equal(t, "use1-az1", aws.ToString(out.ResourceContexts[0].AvailabilityZone))
			assert.Equal(t, types.ContextTypeSubnet, out.ResourceContexts[0].ContextType)
			assert.Equal(t, "us-east-1", aws.ToString(out.ResourceContexts[0].Region))

			_, err = f.client.ListResourcesInContextStore(t.Context(), &sdk.ListResourcesInContextStoreInput{
				ContextStoreId: aws.String("cs-9"),
			})
			require.Error(t, err)
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				tt.run(t, newContextStoreFixture(t))
			})
		})
	}
}
