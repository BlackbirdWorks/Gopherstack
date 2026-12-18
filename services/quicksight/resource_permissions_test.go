package quicksight_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	quicksightsdk "github.com/aws/aws-sdk-go-v2/service/quicksight"
	"github.com/aws/aws-sdk-go-v2/service/quicksight/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResourcePermissions(t *testing.T) {
	t.Parallel()

	const role = "arn:aws:iam::000000000000:role/qs-service"

	tests := []struct {
		name     string
		roleType types.ServiceRoleType
		roleArn  string
		wantCode string
	}{
		{name: "customer managed", roleType: types.ServiceRoleTypeCustomerManaged, roleArn: role},
		{name: "quicksight managed rejected", roleType: types.ServiceRoleTypeQuicksightManaged, roleArn: role,
			wantCode: "InvalidParameterValueException"},
		{name: "not a role arn", roleType: types.ServiceRoleTypeCustomerManaged,
			roleArn: "arn:aws:iam::000000000000:user/x", wantCode: "InvalidParameterValueException"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := newAccessLayerClient(t)

			before, err := c.DescribeResourcePermissions(t.Context(), &quicksightsdk.DescribeResourcePermissionsInput{
				AwsAccountId: aws.String(accessLayerAccount),
			})
			require.NoError(t, err)
			assert.Equal(t, types.ServiceRoleTypeQuicksightManaged, before.RoleType)
			assert.Nil(t, before.CustomerManagedRoleArn)

			upd, err := c.UpdateResourcePermissions(t.Context(), &quicksightsdk.UpdateResourcePermissionsInput{
				AwsAccountId: aws.String(
					accessLayerAccount,
				),
				RoleType:               tt.roleType,
				CustomerManagedRoleArn: aws.String(tt.roleArn),
			})
			if tt.wantCode != "" {
				assert.Equal(t, tt.wantCode, apiErrorCode(err))

				return
			}

			require.NoError(t, err)
			assert.Equal(t, types.ServiceRoleTypeCustomerManaged, upd.RoleType)

			after, err := c.DescribeResourcePermissions(t.Context(), &quicksightsdk.DescribeResourcePermissionsInput{
				AwsAccountId: aws.String(accessLayerAccount),
			})
			require.NoError(t, err)
			assert.Equal(t, tt.roleArn, aws.ToString(after.CustomerManagedRoleArn))
		})
	}
}
