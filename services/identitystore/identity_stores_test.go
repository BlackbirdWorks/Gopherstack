package identitystore_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	identitystoresdk "github.com/aws/aws-sdk-go-v2/service/identitystore"
	identitystoretypes "github.com/aws/aws-sdk-go-v2/service/identitystore/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIdentityStores(t *testing.T) {
	t.Parallel()

	seed := func(t *testing.T, id string) *identitystoresdk.Client {
		t.Helper()

		c := newRealClient(t)
		_, err := c.CreateGroup(t.Context(), &identitystoresdk.CreateGroupInput{
			IdentityStoreId: aws.String(id),
			DisplayName:     aws.String("g"),
		})
		require.NoError(t, err)

		return c
	}

	t.Run("describe", func(t *testing.T) {
		t.Parallel()

		c := seed(t, "d-1234567890")
		out, err := c.DescribeIdentityStore(t.Context(), &identitystoresdk.DescribeIdentityStoreInput{
			IdentityStoreId: aws.String("d-1234567890"),
		})
		require.NoError(t, err)
		assert.Equal(t, "d-1234567890", aws.ToString(out.IdentityStoreId))
		assert.Equal(t, "arn:aws:identitystore::123456789012:identitystore/d-1234567890",
			aws.ToString(out.IdentityStoreArn))
		assert.Nil(t, out.NetworkConfiguration)
	})

	t.Run("describe missing", func(t *testing.T) {
		t.Parallel()

		c := newRealClient(t)
		_, err := c.DescribeIdentityStore(t.Context(), &identitystoresdk.DescribeIdentityStoreInput{
			IdentityStoreId: aws.String("d-1234567890"),
		})
		var nf *identitystoretypes.ResourceNotFoundException
		require.ErrorAs(t, err, &nf)
		assert.Equal(t, identitystoretypes.ResourceTypeIdentityStore, nf.ResourceType)
	})

	t.Run("update network configuration", func(t *testing.T) {
		t.Parallel()

		c := seed(t, "d-1234567890")
		upd, err := c.UpdateIdentityStore(t.Context(), &identitystoresdk.UpdateIdentityStoreInput{
			IdentityStoreId: aws.String("d-1234567890"),
			NetworkConfiguration: &identitystoretypes.NetworkConfiguration{
				VpceAccessRequired: aws.Bool(true),
				ApiAllowSourceIps:  []string{"10.0.0.0/8"},
				ScimAllowSourceIps: []string{"192.168.0.0/16"},
			},
		})
		require.NoError(t, err)
		assert.Equal(t, "d-1234567890", aws.ToString(upd.IdentityStoreId))

		out, err := c.DescribeIdentityStore(t.Context(), &identitystoresdk.DescribeIdentityStoreInput{
			IdentityStoreId: aws.String("d-1234567890"),
		})
		require.NoError(t, err)
		require.NotNil(t, out.NetworkConfiguration)
		assert.True(t, aws.ToBool(out.NetworkConfiguration.VpceAccessRequired))
		assert.Equal(t, []string{"10.0.0.0/8"}, out.NetworkConfiguration.ApiAllowSourceIps)
		assert.Equal(t, []string{"192.168.0.0/16"}, out.NetworkConfiguration.ScimAllowSourceIps)
	})

	t.Run("update missing", func(t *testing.T) {
		t.Parallel()

		c := newRealClient(t)
		_, err := c.UpdateIdentityStore(t.Context(), &identitystoresdk.UpdateIdentityStoreInput{
			IdentityStoreId: aws.String("d-1234567890"),
		})
		var nf *identitystoretypes.ResourceNotFoundException
		require.ErrorAs(t, err, &nf)
	})

	t.Run("list pages", func(t *testing.T) {
		t.Parallel()

		c := seed(t, "d-1111111111")
		_, err := c.CreateGroup(t.Context(), &identitystoresdk.CreateGroupInput{
			IdentityStoreId: aws.String("d-2222222222"),
			DisplayName:     aws.String("g"),
		})
		require.NoError(t, err)

		first, err := c.ListIdentityStores(t.Context(), &identitystoresdk.ListIdentityStoresInput{
			MaxResults: aws.Int32(1),
		})
		require.NoError(t, err)
		require.Len(t, first.IdentityStores, 1)
		require.NotNil(t, first.NextToken)
		assert.Equal(t, "d-1111111111", aws.ToString(first.IdentityStores[0].IdentityStoreId))

		second, err := c.ListIdentityStores(t.Context(), &identitystoresdk.ListIdentityStoresInput{
			NextToken: first.NextToken,
		})
		require.NoError(t, err)
		require.Len(t, second.IdentityStores, 1)
		assert.Nil(t, second.NextToken)
		assert.Equal(t, "d-2222222222", aws.ToString(second.IdentityStores[0].IdentityStoreId))
	})
}
