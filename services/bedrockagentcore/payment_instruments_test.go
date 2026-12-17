package bedrockagentcore_test

import (
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	sdk "github.com/aws/aws-sdk-go-v2/service/bedrockagentcore"
	"github.com/aws/aws-sdk-go-v2/service/bedrockagentcore/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func walletDetails(network types.CryptoWalletNetwork) types.PaymentInstrumentDetails {
	return &types.PaymentInstrumentDetailsMemberEmbeddedCryptoWallet{Value: types.EmbeddedCryptoWallet{
		Network: network,
		LinkedAccounts: []types.LinkedAccount{
			&types.LinkedAccountMemberEmail{Value: types.LinkedAccountEmail{EmailAddress: aws.String("a@example.com")}},
		},
	}}
}

func createInstrument(t *testing.T, f *fixture, user string) *types.PaymentInstrument {
	t.Helper()

	out, err := f.client.CreatePaymentInstrument(t.Context(), &sdk.CreatePaymentInstrumentInput{
		PaymentManagerArn: aws.String(testManager), PaymentConnectorId: aws.String(testConnector),
		PaymentInstrumentType:    types.PaymentInstrumentTypeEmbeddedCryptoWallet,
		PaymentInstrumentDetails: walletDetails(types.CryptoWalletNetworkEthereum), UserId: aws.String(user),
	})
	require.NoError(t, err)

	return out.PaymentInstrument
}

func TestPaymentInstrumentLifecycle(t *testing.T) {
	t.Parallel()

	f := paymentFixture(t)
	ctx := t.Context()
	pi := createInstrument(t, f, "u1")

	assert.Equal(t, types.PaymentInstrumentStatusActive, pi.Status)
	assert.Equal(t, "u1", aws.ToString(pi.UserId))

	wallet, ok := pi.PaymentInstrumentDetails.(*types.PaymentInstrumentDetailsMemberEmbeddedCryptoWallet)
	require.True(t, ok)
	assert.Regexp(t, `^0x[0-9a-f]{40}$`, aws.ToString(wallet.Value.WalletAddress))

	got, err := f.client.GetPaymentInstrument(ctx, &sdk.GetPaymentInstrumentInput{
		PaymentManagerArn: aws.String(
			testManager,
		), PaymentInstrumentId: pi.PaymentInstrumentId, UserId: aws.String("u1"),
	})
	require.NoError(t, err)
	assert.Equal(t, aws.ToString(pi.PaymentInstrumentId), aws.ToString(got.PaymentInstrument.PaymentInstrumentId))

	list, err := f.client.ListPaymentInstruments(ctx, &sdk.ListPaymentInstrumentsInput{
		PaymentManagerArn: aws.String(testManager), UserId: aws.String("u1"),
	})
	require.NoError(t, err)
	require.Len(t, list.PaymentInstruments, 1)

	del, err := f.client.DeletePaymentInstrument(ctx, &sdk.DeletePaymentInstrumentInput{
		PaymentManagerArn: aws.String(testManager), PaymentConnectorId: aws.String(testConnector),
		PaymentInstrumentId: pi.PaymentInstrumentId, UserId: aws.String("u1"),
	})
	require.NoError(t, err)
	assert.Equal(t, types.PaymentInstrumentStatusDeleted, del.Status)

	_, err = f.client.GetPaymentInstrument(ctx, &sdk.GetPaymentInstrumentInput{
		PaymentManagerArn: aws.String(testManager), PaymentInstrumentId: pi.PaymentInstrumentId,
	})
	assert.Equal(t, "ResourceNotFoundException", apiCode(err))

	list, err = f.client.ListPaymentInstruments(ctx, &sdk.ListPaymentInstrumentsInput{
		PaymentManagerArn: aws.String(testManager),
	})
	require.NoError(t, err)
	assert.Empty(t, list.PaymentInstruments)
}

func TestPaymentInstrumentErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		mutate func(*sdk.CreatePaymentInstrumentInput)
		name   string
		code   string
	}{
		{
			name: "unknown connector",
			code: "ResourceNotFoundException",
			mutate: func(in *sdk.CreatePaymentInstrumentInput) {
				in.PaymentConnectorId = aws.String("ghost")
			},
		},
		{name: "bad network", code: "ValidationException", mutate: func(in *sdk.CreatePaymentInstrumentInput) {
			in.PaymentInstrumentDetails = walletDetails(types.CryptoWalletNetwork("BITCOIN"))
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := paymentFixture(t)
			in := &sdk.CreatePaymentInstrumentInput{
				PaymentManagerArn: aws.String(testManager), PaymentConnectorId: aws.String(testConnector),
				PaymentInstrumentType:    types.PaymentInstrumentTypeEmbeddedCryptoWallet,
				PaymentInstrumentDetails: walletDetails(types.CryptoWalletNetworkSolana),
			}
			tt.mutate(in)

			_, err := f.client.CreatePaymentInstrument(t.Context(), in)
			assert.Equal(t, tt.code, apiCode(err))
		})
	}
}

func TestPaymentInstrumentOwnership(t *testing.T) {
	t.Parallel()

	f := paymentFixture(t)
	pi := createInstrument(t, f, "u1")

	_, err := f.client.DeletePaymentInstrument(t.Context(), &sdk.DeletePaymentInstrumentInput{
		PaymentManagerArn: aws.String(testManager), PaymentConnectorId: aws.String(testConnector),
		PaymentInstrumentId: pi.PaymentInstrumentId, UserId: aws.String("u2"),
	})
	assert.Equal(t, "ResourceNotFoundException", apiCode(err))
}

func TestPaymentSessionLifecycle(t *testing.T) {
	t.Parallel()

	f := paymentFixture(t)
	ctx := t.Context()

	out, err := f.client.CreatePaymentSession(ctx, &sdk.CreatePaymentSessionInput{
		PaymentManagerArn: aws.String(testManager), ExpiryTimeInMinutes: aws.Int32(30), UserId: aws.String("u1"),
		Limits: &types.SessionLimits{
			MaxSpendAmount: &types.Amount{Currency: types.CurrencyUsd, Value: aws.String("25.5")},
		},
	})
	require.NoError(t, err)

	s := out.PaymentSession
	assert.Equal(t, "25.50", aws.ToString(s.Limits.MaxSpendAmount.Value))
	assert.Equal(t, "25.50", aws.ToString(s.AvailableLimits.AvailableSpendAmount.Value))

	list, err := f.client.ListPaymentSessions(ctx, &sdk.ListPaymentSessionsInput{
		PaymentManagerArn: aws.String(testManager), UserId: aws.String("u1"),
	})
	require.NoError(t, err)
	require.Len(t, list.PaymentSessions, 1)

	f.clock.advance(31 * time.Minute)

	_, err = f.client.GetPaymentSession(ctx, &sdk.GetPaymentSessionInput{
		PaymentManagerArn: aws.String(testManager), PaymentSessionId: s.PaymentSessionId,
	})
	assert.Equal(t, "ResourceNotFoundException", apiCode(err), "an expired session is gone")
}

func TestPaymentSessionDeleteAndErrors(t *testing.T) {
	t.Parallel()

	f := paymentFixture(t)
	ctx := t.Context()

	for _, minutes := range []int32{14, 481} {
		_, err := f.client.CreatePaymentSession(ctx, &sdk.CreatePaymentSessionInput{
			PaymentManagerArn: aws.String(testManager), ExpiryTimeInMinutes: aws.Int32(minutes),
		})
		assert.Equal(t, "ValidationException", apiCode(err))
	}

	_, err := f.client.CreatePaymentSession(ctx, &sdk.CreatePaymentSessionInput{
		PaymentManagerArn:   aws.String("arn:aws:bedrock-agentcore:us-east-1:000000000000:payment-manager/none"),
		ExpiryTimeInMinutes: aws.Int32(30),
	})
	assert.Equal(t, "ResourceNotFoundException", apiCode(err))

	out, err := f.client.CreatePaymentSession(ctx, &sdk.CreatePaymentSessionInput{
		PaymentManagerArn: aws.String(
			testManager,
		), ExpiryTimeInMinutes: aws.Int32(30), ClientToken: aws.String("tok-1234567890"),
	})
	require.NoError(t, err)

	again, err := f.client.CreatePaymentSession(ctx, &sdk.CreatePaymentSessionInput{
		PaymentManagerArn: aws.String(
			testManager,
		), ExpiryTimeInMinutes: aws.Int32(30), ClientToken: aws.String("tok-1234567890"),
	})
	require.NoError(t, err)
	assert.Equal(
		t,
		aws.ToString(out.PaymentSession.PaymentSessionId),
		aws.ToString(again.PaymentSession.PaymentSessionId),
	)

	del, err := f.client.DeletePaymentSession(ctx, &sdk.DeletePaymentSessionInput{
		PaymentManagerArn: aws.String(testManager), PaymentSessionId: out.PaymentSession.PaymentSessionId,
	})
	require.NoError(t, err)
	assert.Equal(t, types.PaymentSessionStatusDeleted, del.Status)

	_, err = f.client.DeletePaymentSession(ctx, &sdk.DeletePaymentSessionInput{
		PaymentManagerArn: aws.String(testManager), PaymentSessionId: out.PaymentSession.PaymentSessionId,
	})
	assert.Equal(t, "ResourceNotFoundException", apiCode(err))
}
