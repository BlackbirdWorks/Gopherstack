package ssm

import (
	"context"
	"fmt"
	"strings"
	"time"

	awsarn "github.com/aws/aws-sdk-go-v2/aws/arn"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awsmeta"
)

const (
	dhmcSettingID          = "/ssm/managed-instance/default-ec2-instance-management-role"
	dhmcServiceManagedRole = "AWSSystemsManagerDefaultEC2InstanceManagementRole"
	dhmcServiceManagedPath = "service-role/"
	dhmcSelfManaged        = "SELF_MANAGED"
	dhmcServiceManaged     = "SERVICE_MANAGED"
	dhmcRoleResourcePrefix = "role/"
	dhmcMaxRoleArnLength   = 2048
	dhmcMinRoleArnLength   = 20
)

// RegisterDefaultHostManagementConfigurationInput is the request payload.
type RegisterDefaultHostManagementConfigurationInput struct {
	PermissionModel string `json:"PermissionModel"`
	RoleArn         string `json:"RoleArn,omitempty"`
	Overwrite       bool   `json:"Overwrite,omitempty"`
}

// RegisterDefaultHostManagementConfigurationOutput is the response payload.
type RegisterDefaultHostManagementConfigurationOutput struct {
	RoleArn string `json:"RoleArn,omitempty"`
}

// DeregisterDefaultHostManagementConfigurationInput is the request payload.
type DeregisterDefaultHostManagementConfigurationInput struct{}

// DeregisterDefaultHostManagementConfigurationOutput is the response payload.
type DeregisterDefaultHostManagementConfigurationOutput struct{}

func dhmcRoleArn(accountID, value string) string {
	return arn.Build("iam", "", accountID, dhmcRoleResourcePrefix+value)
}

func validateDHMCRegistration(in *RegisterDefaultHostManagementConfigurationInput) (string, error) {
	switch in.PermissionModel {
	case dhmcServiceManaged:
		if in.RoleArn != "" {
			return "", fmt.Errorf("%w: RoleArn must not be set when PermissionModel is %s",
				ErrValidationException, dhmcServiceManaged)
		}

		return dhmcServiceManagedPath + dhmcServiceManagedRole, nil
	case dhmcSelfManaged:
		if in.RoleArn == "" {
			return "", fmt.Errorf("%w: RoleArn is required when PermissionModel is %s",
				ErrValidationException, dhmcSelfManaged)
		}

		parsed, err := awsarn.Parse(in.RoleArn)
		if err != nil || parsed.Service != "iam" || !strings.HasPrefix(parsed.Resource, dhmcRoleResourcePrefix) ||
			len(in.RoleArn) < dhmcMinRoleArnLength || len(in.RoleArn) > dhmcMaxRoleArnLength {
			return "", fmt.Errorf("%w: RoleArn must be the ARN of an IAM role", ErrValidationException)
		}

		return strings.TrimPrefix(parsed.Resource, dhmcRoleResourcePrefix), nil
	default:
		return "", fmt.Errorf("%w: PermissionModel must be %s or %s",
			ErrValidationException, dhmcServiceManaged, dhmcSelfManaged)
	}
}

// RegisterDefaultHostManagementConfiguration stores the DHMC role in its service setting.
func (b *InMemoryBackend) RegisterDefaultHostManagementConfiguration(
	ctx context.Context,
	input *RegisterDefaultHostManagementConfigurationInput,
) (*RegisterDefaultHostManagementConfigurationOutput, error) {
	value, err := validateDHMCRegistration(input)
	if err != nil {
		return nil, err
	}

	region := getRegion(ctx)

	b.mu.Lock("RegisterDefaultHostManagementConfiguration")
	defer b.mu.Unlock()

	tbl := b.serviceSettingsStore(region)
	if cur, ok := tbl.Get(dhmcSettingID); ok && cur.SettingValue != value && !input.Overwrite {
		return nil, fmt.Errorf("%w: a role is already registered for Default Host Management Configuration; "+
			"set Overwrite to replace it", ErrValidationException)
	}

	tbl.Put(&ServiceSetting{
		SettingID:        dhmcSettingID,
		SettingValue:     value,
		Status:           settingStatusCustomized,
		LastModifiedUser: awsmeta.CallerArn(ctx),
		LastModifiedDate: UnixTimeFloat(time.Now()),
	})

	roleArn := input.RoleArn
	if roleArn == "" {
		roleArn = dhmcRoleArn(defaultAccountID, value)
	}

	return &RegisterDefaultHostManagementConfigurationOutput{RoleArn: roleArn}, nil
}

// DeregisterDefaultHostManagementConfiguration resets the DHMC service setting.
func (b *InMemoryBackend) DeregisterDefaultHostManagementConfiguration(
	ctx context.Context,
	_ *DeregisterDefaultHostManagementConfigurationInput,
) (*DeregisterDefaultHostManagementConfigurationOutput, error) {
	region := getRegion(ctx)

	b.mu.Lock("DeregisterDefaultHostManagementConfiguration")
	defer b.mu.Unlock()

	b.serviceSettingsStore(region).Delete(dhmcSettingID)

	return &DeregisterDefaultHostManagementConfigurationOutput{}, nil
}
