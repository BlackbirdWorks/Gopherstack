package ram_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	ramsdk "github.com/aws/aws-sdk-go-v2/service/ram"
	ramtypes "github.com/aws/aws-sdk-go-v2/service/ram/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/ram"
)

func TestUpdatePermission(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		status     ramtypes.UpdatePermissionStatus
		managedARN string
		wantErr    string
		wantStatus ramtypes.PermissionStatus
		missing    bool
	}{
		{
			name:       "deprecate",
			status:     ramtypes.UpdatePermissionStatusDeprecated,
			wantStatus: ramtypes.PermissionStatusDeprecated,
		},
		{
			name:       "attachable",
			status:     ramtypes.UpdatePermissionStatusAttachable,
			wantStatus: ramtypes.PermissionStatusAttachable,
		},
		{
			name:    "unknown permission",
			status:  ramtypes.UpdatePermissionStatusDeprecated,
			missing: true,
			wantErr: "UnknownResourceException",
		},
		{name: "bad status", status: "BOGUS", wantErr: "InvalidParameterException"},
		{
			name: "aws managed", status: ramtypes.UpdatePermissionStatusDeprecated,
			managedARN: "arn:aws:ram::aws:permission/AWSRAMDefaultPermissionEC2Subnet",
			wantErr:    "OperationNotPermittedException",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := newRoundTripClient(t, ram.NewHandler(ram.NewInMemoryBackend("000000000000", "us-east-1")))
			ctx := t.Context()

			perm, err := client.CreatePermission(ctx, &ramsdk.CreatePermissionInput{
				Name:           aws.String("upd-perm"),
				ResourceType:   aws.String("ec2:Subnet"),
				PolicyTemplate: aws.String(`{"Effect":"Allow","Action":["ec2:DescribeSubnets"]}`),
			})
			require.NoError(t, err)

			arn := perm.Permission.Arn
			if tt.missing {
				arn = aws.String("arn:aws:ram:us-east-1:000000000000:permission/nope")
			}

			if tt.managedARN != "" {
				arn = aws.String(tt.managedARN)
			}

			out, err := client.UpdatePermission(ctx, &ramsdk.UpdatePermissionInput{
				PermissionArn: arn, Status: tt.status, ClientToken: aws.String("tok-" + tt.name),
			})
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, string(tt.status), string(out.PermissionStatus))

			got, err := client.GetPermission(ctx, &ramsdk.GetPermissionInput{PermissionArn: arn})
			require.NoError(t, err)
			assert.Equal(t, tt.wantStatus, got.Permission.Status)
		})
	}
}

func TestUpdatePermission_DeprecatedBlocksAssociation(t *testing.T) {
	t.Parallel()

	client := newRoundTripClient(t, ram.NewHandler(ram.NewInMemoryBackend("000000000000", "us-east-1")))
	ctx := t.Context()

	share, err := client.CreateResourceShare(ctx, &ramsdk.CreateResourceShareInput{Name: aws.String("dep-share")})
	require.NoError(t, err)

	perm, err := client.CreatePermission(ctx, &ramsdk.CreatePermissionInput{
		Name:           aws.String("dep-perm"),
		ResourceType:   aws.String("ec2:Subnet"),
		PolicyTemplate: aws.String(`{"Effect":"Allow","Action":["ec2:DescribeSubnets"]}`),
	})
	require.NoError(t, err)

	assoc := &ramsdk.AssociateResourceSharePermissionInput{
		ResourceShareArn: share.ResourceShare.ResourceShareArn, PermissionArn: perm.Permission.Arn,
	}

	_, err = client.UpdatePermission(ctx, &ramsdk.UpdatePermissionInput{
		PermissionArn: perm.Permission.Arn, Status: ramtypes.UpdatePermissionStatusDeprecated,
	})
	require.NoError(t, err)

	_, err = client.AssociateResourceSharePermission(ctx, assoc)
	require.ErrorContains(t, err, "OperationNotPermittedException")

	_, err = client.UpdatePermission(ctx, &ramsdk.UpdatePermissionInput{
		PermissionArn: perm.Permission.Arn, Status: ramtypes.UpdatePermissionStatusAttachable,
	})
	require.NoError(t, err)

	_, err = client.AssociateResourceSharePermission(ctx, assoc)
	require.NoError(t, err)
}
