package quicksight_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	quicksightsdk "github.com/aws/aws-sdk-go-v2/service/quicksight"
	"github.com/aws/aws-sdk-go-v2/service/quicksight/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func quickAuthInput() *types.QuickAuthenticationConfigInput {
	return &types.QuickAuthenticationConfigInput{
		QuickAuthenticationType: types.QuickAuthenticationTypeQuickManagedPublicAuthCode,
		QuickAuthenticationConfigurationDetailInput: &types.QuickAuthenticationConfigurationDetailInputMemberQuickManagedPublicAuthCode{ //nolint:lll // SDK union member type names
			Value: types.QuickManagedAuthCodeQuickAuthenticationConfigInput{
				RedirectUris: []string{"https://app.example.com/cb"},
			},
		},
	}
}

func confidentialIdpInput(secretArns map[string]string) *types.IdpAuthorizingConfigInput {
	if secretArns == nil {
		secretArns = map[string]string{}
	}

	return &types.IdpAuthorizingConfigInput{
		IdpAuthorizingType: types.IdpAuthorizingTypeExternalIdpConfidentialAuthCode,
		IdpAuthorizingConfigurationDetailInput: &types.IdpAuthorizingConfigurationDetailInputMemberExternalIdpConfidentialAuthCode{ //nolint:lll // SDK union member type names
			Value: types.ExternalIdpConfidentialAuthCodeAuthorizingConfigInput{
				ClientId: aws.String("client-1"), IssuerUrl: aws.String("https://idp.example.com"),
				ClientSecret: &types.IdpClientSecretInput{RegionalSecretManagerArns: secretArns},
			},
		},
	}
}

func createApp(t *testing.T, c *quicksightsdk.Client, id string) *quicksightsdk.CreateAccessControlApplicationOutput {
	t.Helper()

	out, err := c.CreateAccessControlApplication(t.Context(), &quicksightsdk.CreateAccessControlApplicationInput{
		AwsAccountId:       aws.String(accessLayerAccount),
		ApplicationId:      aws.String(id),
		Name:               aws.String("app " + id),
		Namespace:          aws.String("default"),
		AuthenticationType: types.AccessControlApplicationAuthenticationTypeOidc,
		IdpAuthorizingConfiguration: confidentialIdpInput(
			map[string]string{"us-east-1": "arn:aws:secretsmanager:us-east-1:000000000000:secret:s1"},
		),
		QuickAuthenticationConfiguration: quickAuthInput(),
		Tags:                             []types.Tag{{Key: aws.String("env"), Value: aws.String("dev")}},
	})
	require.NoError(t, err)

	return out
}

func TestAccessControlApplications(t *testing.T) {
	t.Parallel()

	tests := []struct {
		run  func(t *testing.T)
		name string
	}{
		{name: "create describe list", run: func(t *testing.T) {
			t.Helper()

			c := newAccessLayerClient(t)
			created := createApp(t, c, "app-a")
			assert.Equal(t, types.AccessControlApplicationStatusEnabled, created.AccessControlApplicationStatus)
			assert.NotEmpty(t, aws.ToString(created.TenantUrl))
			require.NotNil(t, created.QuickAuthenticationConfiguration)

			desc, err := c.DescribeAccessControlApplication(
				t.Context(),
				&quicksightsdk.DescribeAccessControlApplicationInput{
					AwsAccountId: aws.String(accessLayerAccount), ApplicationId: aws.String("app-a"),
				},
			)
			require.NoError(t, err)
			app := desc.AccessControlApplication
			assert.Equal(t, aws.ToString(created.Arn), aws.ToString(app.Arn))
			assert.Equal(t, "default", aws.ToString(app.Namespace))
			assert.Equal(
				t,
				types.IdpAuthorizingTypeExternalIdpConfidentialAuthCode,
				app.IdpAuthorizingConfiguration.IdpAuthorizingType,
			)

			conf, ok := app.IdpAuthorizingConfiguration.IdpAuthorizingConfigurationDetail.(*types.IdpAuthorizingConfigurationDetailMemberExternalIdpConfidentialAuthCode) //nolint:lll // SDK union member type names
			require.True(t, ok)
			require.Len(t, conf.Value.ClientSecrets, 1)
			assert.NotEmpty(t, aws.ToString(conf.Value.ClientSecrets[0].ClientSecretId))
			assert.Equal(t, "client-1", aws.ToString(conf.Value.ClientId))

			_, err = c.CreateAccessControlApplication(t.Context(), &quicksightsdk.CreateAccessControlApplicationInput{
				AwsAccountId: aws.String(
					accessLayerAccount,
				),
				ApplicationId: aws.String("app-a"),
				Name:          aws.String("dup"),
				Namespace: aws.String(
					"default",
				),
				AuthenticationType:               types.AccessControlApplicationAuthenticationTypeOidc,
				IdpAuthorizingConfiguration:      confidentialIdpInput(nil),
				QuickAuthenticationConfiguration: quickAuthInput(),
			})
			assert.Equal(t, "ResourceExistsException", apiErrorCode(err))

			createApp(t, c, "app-b")

			list, err := c.ListAccessControlApplications(t.Context(), &quicksightsdk.ListAccessControlApplicationsInput{
				AwsAccountId: aws.String(accessLayerAccount), MaxResults: aws.Int32(1),
			})
			require.NoError(t, err)
			require.Len(t, list.AccessControlApplications, 1)
			require.NotNil(t, list.NextToken)
			assert.Equal(t, "app-a", aws.ToString(list.AccessControlApplications[0].ApplicationId))

			other, err := c.ListAccessControlApplications(
				t.Context(),
				&quicksightsdk.ListAccessControlApplicationsInput{
					AwsAccountId: aws.String(accessLayerAccount), Namespace: aws.String("elsewhere"),
				},
			)
			require.NoError(t, err)
			assert.Empty(t, other.AccessControlApplications)
		}},
		{name: "update and delete", run: func(t *testing.T) {
			t.Helper()

			c := newAccessLayerClient(t)
			createApp(t, c, "app-u")

			upd, err := c.UpdateAccessControlApplication(
				t.Context(),
				&quicksightsdk.UpdateAccessControlApplicationInput{
					AwsAccountId: aws.String(accessLayerAccount), ApplicationId: aws.String("app-u"),
					Name: aws.String("renamed"), Description: aws.String("d"),
					Status: types.AccessControlApplicationStatusDisabled,
					QuickAuthenticationConfiguration: &types.QuickAuthenticationConfigInput{
						QuickAuthenticationType: types.QuickAuthenticationTypeQuickManagedPublicAuthCode,
						QuickAuthenticationConfigurationDetailInput: &types.QuickAuthenticationConfigurationDetailInputMemberQuickManagedPublicAuthCode{ //nolint:lll // SDK union member type names
							Value: types.QuickManagedAuthCodeQuickAuthenticationConfigInput{
								RedirectUris: []string{"https://b.example.com"},
							},
						},
					},
				},
			)
			require.NoError(t, err)
			assert.Equal(t, types.AccessControlApplicationStatusDisabled, upd.AccessControlApplicationStatus)

			desc, err := c.DescribeAccessControlApplication(
				t.Context(),
				&quicksightsdk.DescribeAccessControlApplicationInput{
					AwsAccountId: aws.String(accessLayerAccount), ApplicationId: aws.String("app-u"),
				},
			)
			require.NoError(t, err)
			assert.Equal(t, "renamed", aws.ToString(desc.AccessControlApplication.Name))
			assert.Equal(t, "d", aws.ToString(desc.AccessControlApplication.Description))

			quick, ok := desc.AccessControlApplication.QuickAuthenticationConfiguration.QuickAuthenticationConfigurationDetail.(*types.QuickAuthenticationConfigurationDetailMemberQuickManagedPublicAuthCode) //nolint:lll // SDK union member type names
			require.True(t, ok)
			assert.Equal(t, []string{"https://b.example.com"}, quick.Value.RedirectUris)

			_, err = c.DeleteAccessControlApplication(t.Context(), &quicksightsdk.DeleteAccessControlApplicationInput{
				AwsAccountId: aws.String(accessLayerAccount), ApplicationId: aws.String("app-u"),
			})
			require.NoError(t, err)

			_, err = c.DescribeAccessControlApplication(
				t.Context(),
				&quicksightsdk.DescribeAccessControlApplicationInput{
					AwsAccountId: aws.String(accessLayerAccount), ApplicationId: aws.String("app-u"),
				},
			)
			assert.Equal(t, "ResourceNotFoundException", apiErrorCode(err))

			_, err = c.UpdateAccessControlApplication(t.Context(), &quicksightsdk.UpdateAccessControlApplicationInput{
				AwsAccountId: aws.String(accessLayerAccount), ApplicationId: aws.String("app-u"), Name: aws.String("x"),
			})
			assert.Equal(t, "ResourceNotFoundException", apiErrorCode(err))
		}},
		{name: "secrets", run: func(t *testing.T) {
			t.Helper()

			c := newAccessLayerClient(t)
			createApp(t, c, "app-s")

			sec, err := c.CreateAccessControlApplicationSecret(
				t.Context(),
				&quicksightsdk.CreateAccessControlApplicationSecretInput{
					AwsAccountId: aws.String(
						accessLayerAccount,
					),
					ApplicationId: aws.String("app-s"),
					Description:   aws.String("rotation"),
					ClientSecretConfiguration: &types.ClientSecretConfiguration{
						ClientSecretSourceType: types.ClientSecretSourceTypeIdpProvided,
						ClientSecretConfigurationDetail: &types.ClientSecretConfigurationDetailMemberIdp{
							Value: types.IdpClientSecretInput{
								RegionalSecretManagerArns: map[string]string{"eu-west-1": "arn:eu"},
							},
						},
					},
				},
			)
			require.NoError(t, err)

			upd, err := c.UpdateAccessControlApplicationSecret(
				t.Context(),
				&quicksightsdk.UpdateAccessControlApplicationSecretInput{
					AwsAccountId: aws.String(accessLayerAccount), ApplicationId: aws.String("app-s"),
					ClientSecretId:                  sec.ClientSecretId,
					UpdateRegionalSecretManagerArns: map[string]string{"us-west-2": "arn:usw"},
					RemoveRegionalSecretManagerArns: []string{"eu-west-1"},
				},
			)
			require.NoError(t, err)
			assert.Equal(t, map[string]string{"us-west-2": "arn:usw"}, upd.RegionalSecretManagerArns)

			_, err = c.DeleteAccessControlApplicationSecret(
				t.Context(),
				&quicksightsdk.DeleteAccessControlApplicationSecretInput{
					AwsAccountId: aws.String(
						accessLayerAccount,
					),
					ApplicationId:  aws.String("app-s"),
					ClientSecretId: sec.ClientSecretId,
				},
			)
			require.NoError(t, err)

			_, err = c.DeleteAccessControlApplicationSecret(
				t.Context(),
				&quicksightsdk.DeleteAccessControlApplicationSecretInput{
					AwsAccountId: aws.String(
						accessLayerAccount,
					),
					ApplicationId:  aws.String("app-s"),
					ClientSecretId: sec.ClientSecretId,
				},
			)
			assert.Equal(t, "ResourceNotFoundException", apiErrorCode(err))

			_, err = c.CreateAccessControlApplicationSecret(
				t.Context(),
				&quicksightsdk.CreateAccessControlApplicationSecretInput{
					AwsAccountId: aws.String(accessLayerAccount), ApplicationId: aws.String("missing"),
					ClientSecretConfiguration: &types.ClientSecretConfiguration{
						ClientSecretSourceType: types.ClientSecretSourceTypeIdpProvided,
						ClientSecretConfigurationDetail: &types.ClientSecretConfigurationDetailMemberIdp{
							Value: types.IdpClientSecretInput{RegionalSecretManagerArns: map[string]string{}},
						},
					},
				},
			)
			assert.Equal(t, "ResourceNotFoundException", apiErrorCode(err))
		}},
		{name: "validation", run: func(t *testing.T) {
			t.Helper()

			c := newAccessLayerClient(t)

			_, err := c.CreateAccessControlApplication(t.Context(), &quicksightsdk.CreateAccessControlApplicationInput{
				AwsAccountId: aws.String(accessLayerAccount), ApplicationId: aws.String("v"), Name: aws.String("v"),
				Namespace: aws.String("nope"), AuthenticationType: types.AccessControlApplicationAuthenticationTypeOidc,
				IdpAuthorizingConfiguration:      confidentialIdpInput(nil),
				QuickAuthenticationConfiguration: quickAuthInput(),
			})
			assert.Equal(t, "ResourceNotFoundException", apiErrorCode(err), "unknown namespace")

			_, err = c.CreateAccessControlApplication(t.Context(), &quicksightsdk.CreateAccessControlApplicationInput{
				AwsAccountId:  aws.String(accessLayerAccount),
				ApplicationId: aws.String("v"),
				Name:          aws.String("v"),
				Namespace: aws.String(
					"default",
				),
				AuthenticationType: types.AccessControlApplicationAuthenticationTypeOidc,
				IdpAuthorizingConfiguration: &types.IdpAuthorizingConfigInput{
					IdpAuthorizingType: types.IdpAuthorizingTypeExternalIdpPublicAuthCode,
				},
				QuickAuthenticationConfiguration: quickAuthInput(),
			})
			assert.Equal(
				t,
				"InvalidParameterValueException",
				apiErrorCode(err),
				"public idp needs client id and issuer",
			)
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tt.run(t)
		})
	}
}
