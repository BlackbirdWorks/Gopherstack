package ssm_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	ssmsdk "github.com/aws/aws-sdk-go-v2/service/ssm"
	ssmtypes "github.com/aws/aws-sdk-go-v2/service/ssm/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/ssm"
)

const dhmcSetting = "/ssm/managed-instance/default-ec2-instance-management-role"

func TestRegisterDefaultHostManagementConfiguration(t *testing.T) {
	t.Parallel()

	const role = "arn:aws:iam::123456789012:role/MyDhmcRole"

	tests := []struct {
		in      *ssmsdk.RegisterDefaultHostManagementConfigurationInput
		name    string
		wantArn string
		wantVal string
		wantErr bool
	}{
		{
			name: "service managed",
			in: &ssmsdk.RegisterDefaultHostManagementConfigurationInput{
				PermissionModel: ssmtypes.DHMCPermissionModelServiceManaged,
			},
			wantArn: "arn:aws:iam::123456789012:role/service-role/AWSSystemsManagerDefaultEC2InstanceManagementRole",
			wantVal: "service-role/AWSSystemsManagerDefaultEC2InstanceManagementRole",
		},
		{
			name: "self managed",
			in: &ssmsdk.RegisterDefaultHostManagementConfigurationInput{
				PermissionModel: ssmtypes.DHMCPermissionModelSelfManaged, RoleArn: aws.String(role),
			},
			wantArn: role,
			wantVal: "MyDhmcRole",
		},
		{
			name: "self managed without role",
			in: &ssmsdk.RegisterDefaultHostManagementConfigurationInput{
				PermissionModel: ssmtypes.DHMCPermissionModelSelfManaged,
			},
			wantErr: true,
		},
		{
			name: "service managed with role",
			in: &ssmsdk.RegisterDefaultHostManagementConfigurationInput{
				PermissionModel: ssmtypes.DHMCPermissionModelServiceManaged, RoleArn: aws.String(role),
			},
			wantErr: true,
		},
		{
			name: "role not an iam role",
			in: &ssmsdk.RegisterDefaultHostManagementConfigurationInput{
				PermissionModel: ssmtypes.DHMCPermissionModelSelfManaged,
				RoleArn:         aws.String("arn:aws:s3:::my-bucket-name-here"),
			},
			wantErr: true,
		},
		{
			name: "unknown model",
			in: &ssmsdk.RegisterDefaultHostManagementConfigurationInput{
				PermissionModel: ssmtypes.DHMCPermissionModel("BOGUS"),
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := newTestSSMClient(t, ssm.NewHandler(ssm.NewInMemoryBackend()))
			out, err := client.RegisterDefaultHostManagementConfiguration(t.Context(), tt.in)

			if tt.wantErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.wantArn, aws.ToString(out.RoleArn))

			got, err := client.GetServiceSetting(t.Context(), &ssmsdk.GetServiceSettingInput{
				SettingId: aws.String(dhmcSetting),
			})
			require.NoError(t, err)
			assert.Equal(t, tt.wantVal, aws.ToString(got.ServiceSetting.SettingValue))
			assert.Equal(t, "Customized", aws.ToString(got.ServiceSetting.Status))
		})
	}
}

func TestDefaultHostManagementConfiguration_Lifecycle(t *testing.T) {
	t.Parallel()

	client := newTestSSMClient(t, ssm.NewHandler(ssm.NewInMemoryBackend()))
	ctx := t.Context()

	_, err := client.RegisterDefaultHostManagementConfiguration(
		ctx,
		&ssmsdk.RegisterDefaultHostManagementConfigurationInput{
			PermissionModel: ssmtypes.DHMCPermissionModelServiceManaged,
		},
	)
	require.NoError(t, err)

	self := &ssmsdk.RegisterDefaultHostManagementConfigurationInput{
		PermissionModel: ssmtypes.DHMCPermissionModelSelfManaged,
		RoleArn:         aws.String("arn:aws:iam::123456789012:role/Other"),
	}
	_, err = client.RegisterDefaultHostManagementConfiguration(ctx, self)
	require.Error(t, err, "replacing a registered role needs Overwrite")

	self.Overwrite = true
	out, err := client.RegisterDefaultHostManagementConfiguration(ctx, self)
	require.NoError(t, err)
	assert.Equal(t, "arn:aws:iam::123456789012:role/Other", aws.ToString(out.RoleArn))

	_, err = client.DeregisterDefaultHostManagementConfiguration(
		ctx,
		&ssmsdk.DeregisterDefaultHostManagementConfigurationInput{},
	)
	require.NoError(t, err)

	got, err := client.GetServiceSetting(ctx, &ssmsdk.GetServiceSettingInput{SettingId: aws.String(dhmcSetting)})
	require.NoError(t, err)
	assert.Equal(t, "Default", aws.ToString(got.ServiceSetting.Status))
	assert.Empty(t, aws.ToString(got.ServiceSetting.SettingValue))
}
