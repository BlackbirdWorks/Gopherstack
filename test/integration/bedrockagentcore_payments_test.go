package integration_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	agentcoresdk "github.com/aws/aws-sdk-go-v2/service/bedrockagentcore"
	agentcoretypes "github.com/aws/aws-sdk-go-v2/service/bedrockagentcore/types"
	controlsdk "github.com/aws/aws-sdk-go-v2/service/bedrockagentcorecontrol"
	controltypes "github.com/aws/aws-sdk-go-v2/service/bedrockagentcorecontrol/types"
	iamsdk "github.com/aws/aws-sdk-go-v2/service/iam"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func agentCoreConfig(t *testing.T) aws.Config {
	t.Helper()

	cfg, err := config.LoadDefaultConfig(
		t.Context(),
		config.WithRegion("us-east-1"),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")),
	)
	require.NoError(t, err, "unable to load SDK config")

	return cfg
}

// TestIntegration_BedrockAgentCore_PaymentIntentLifecycle drives a payment intent through
// a control-plane payment manager and connector with the real SDK clients.
func TestIntegration_BedrockAgentCore_PaymentIntentLifecycle(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	cfg := agentCoreConfig(t)
	control := controlsdk.NewFromConfig(cfg, func(o *controlsdk.Options) { o.BaseEndpoint = aws.String(endpoint) })
	data := agentcoresdk.NewFromConfig(cfg, func(o *agentcoresdk.Options) { o.BaseEndpoint = aws.String(endpoint) })

	suffix := uuid.NewString()[:8]

	provider, err := control.CreatePaymentCredentialProvider(ctx, &controlsdk.CreatePaymentCredentialProviderInput{
		Name:                     aws.String("pay-" + suffix),
		CredentialProviderVendor: controltypes.PaymentCredentialProviderVendorTypeCoinbaseCDP,
		ProviderConfigurationInput: &controltypes.PaymentProviderConfigurationInputMemberCoinbaseCdpConfiguration{
			Value: controltypes.CoinbaseCdpConfigurationInput{
				ApiKeyId: aws.String("kid"), ApiKeySecret: aws.String("s1"), WalletSecret: aws.String("s2"),
			},
		},
	})
	require.NoError(t, err)

	role, err := createIAMClient(t).CreateRole(ctx, &iamsdk.CreateRoleInput{
		RoleName: aws.String("payments-" + suffix),
		AssumeRolePolicyDocument: aws.String(
			`{"Version":"2012-10-17","Statement":[{"Effect":"Allow",` +
				`"Principal":{"Service":"bedrock-agentcore.amazonaws.com"},"Action":"sts:AssumeRole"}]}`,
		),
	})
	require.NoError(t, err)

	mgr, err := control.CreatePaymentManager(ctx, &controlsdk.CreatePaymentManagerInput{
		Name: aws.String("mgr-" + suffix), AuthorizerType: controltypes.PaymentsAuthorizerTypeAwsIam,
		RoleArn: role.Role.Arn,
	})
	require.NoError(t, err)

	conn, err := control.CreatePaymentConnector(ctx, &controlsdk.CreatePaymentConnectorInput{
		PaymentManagerId: mgr.PaymentManagerId, Name: aws.String("cb-" + suffix),
		Type: controltypes.PaymentConnectorTypeCoinbaseCdp,
		CredentialProviderConfigurations: []controltypes.CredentialsProviderConfiguration{
			&controltypes.CredentialsProviderConfigurationMemberCoinbaseCDP{
				Value: controltypes.PaymentCredentialProviderConfiguration{
					CredentialProviderArn: provider.CredentialProviderArn,
				},
			},
		},
	})
	require.NoError(t, err)

	amount := &agentcoretypes.PaymentIntentAmount{
		Currency: agentcoretypes.PaymentIntentCurrencyUsd, Value: aws.String("12.50"),
	}

	var intent *agentcoretypes.PaymentIntent

	require.Eventually(t, func() bool {
		out, cErr := data.CreatePaymentIntent(ctx, &agentcoresdk.CreatePaymentIntentInput{
			PaymentManagerArn:  mgr.PaymentManagerArn,
			PaymentConnectorId: conn.PaymentConnectorId,
			CaptureStrategy:    agentcoretypes.CaptureStrategyFuture,
			CheckoutDetails: &agentcoretypes.PaymentIntentCheckoutDetails{
				Merchant: &agentcoretypes.Merchant{Name: aws.String("Acme")}, TotalAmount: amount,
			},
			UserId: aws.String("user-" + suffix),
		})
		if cErr == nil {
			intent = out.PaymentIntent
		}

		return cErr == nil
	}, mgnAsyncWait, mgnAsyncPoll, "payment connector never became usable")

	ref := func() (*string, *string, *string) {
		return mgr.PaymentManagerArn, intent.PaymentIntentId, aws.String("user-" + suffix)
	}
	arn, id, user := ref()

	_, err = data.InitiatePaymentIntent(ctx, &agentcoresdk.InitiatePaymentIntentInput{
		PaymentManagerArn: arn, PaymentIntentId: id, UserId: user,
	})
	require.NoError(t, err)

	auth, err := data.AuthorizePaymentIntent(ctx, &agentcoresdk.AuthorizePaymentIntentInput{
		PaymentManagerArn: arn, PaymentIntentId: id, UserId: user,
	})
	require.NoError(t, err)
	assert.Equal(t, agentcoretypes.PaymentIntentStatusAuthorized, auth.PaymentIntent.Status)

	captured, err := data.CapturePaymentIntent(ctx, &agentcoresdk.CapturePaymentIntentInput{
		PaymentManagerArn: arn, PaymentIntentId: id, UserId: user,
	})
	require.NoError(t, err)
	assert.Equal(t, agentcoretypes.PaymentIntentStatusCaptured, captured.PaymentIntent.Status)
	assert.Equal(t, "12.50", aws.ToString(captured.Capture.CaptureAmount.Value))

	got, err := data.GetPaymentIntent(ctx, &agentcoresdk.GetPaymentIntentInput{
		PaymentManagerArn: arn, PaymentIntentId: id, UserId: user,
	})
	require.NoError(t, err)
	assert.Len(t, got.PaymentIntent.Captures, 1)
}
