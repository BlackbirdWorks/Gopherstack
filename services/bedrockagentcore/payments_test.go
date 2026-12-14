package bedrockagentcore_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	sdk "github.com/aws/aws-sdk-go-v2/service/bedrockagentcore"
	"github.com/aws/aws-sdk-go-v2/service/bedrockagentcore/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testManager   = "arn:aws:bedrock-agentcore:us-east-1:000000000000:payment-manager/wallet"
	testConnector = "cb"
)

func paymentFixture(t *testing.T) *fixture {
	t.Helper()

	ctl := defaultControl()
	ctl.connectors = map[string]string{testManager + "|" + testConnector: "Stripe"}

	return newFixture(t, ctl)
}

func usd(v string) *types.PaymentIntentAmount {
	return &types.PaymentIntentAmount{Currency: types.PaymentIntentCurrencyUsd, Value: aws.String(v)}
}

func checkout(total string) *types.PaymentIntentCheckoutDetails {
	return &types.PaymentIntentCheckoutDetails{
		Merchant:    &types.Merchant{Name: aws.String("Acme")},
		TotalAmount: usd(total),
	}
}

func createIntent(t *testing.T, f *fixture, strategy types.CaptureStrategy, total string) *types.PaymentIntent {
	t.Helper()

	out, err := f.client.CreatePaymentIntent(t.Context(), &sdk.CreatePaymentIntentInput{
		PaymentManagerArn: aws.String(testManager), PaymentConnectorId: aws.String(testConnector),
		CaptureStrategy: strategy, CheckoutDetails: checkout(total), UserId: aws.String("u1"),
	})
	require.NoError(t, err)

	return out.PaymentIntent
}

func TestPaymentIntentFutureFlow(t *testing.T) {
	t.Parallel()

	f := paymentFixture(t)
	ctx := t.Context()
	pi := createIntent(t, f, types.CaptureStrategyFuture, "10.00")

	assert.Equal(t, types.PaymentIntentStatusCreated, pi.Status)
	assert.Equal(t, int32(1), aws.ToInt32(pi.Version))
	assert.Equal(t, types.BuyerApprovalStatusBuyerApprovalRequired, pi.BuyerApprovalStatus)

	base := func() (*string, *string, *string) {
		return aws.String(testManager), pi.PaymentIntentId, aws.String("u1")
	}
	mgr, id, user := base()

	_, err := f.client.AuthorizePaymentIntent(ctx, &sdk.AuthorizePaymentIntentInput{
		PaymentManagerArn: mgr, PaymentIntentId: id, UserId: user,
	})
	assert.Equal(t, "ConflictException", apiCode(err), "a CREATED intent cannot be authorized")

	url, err := f.client.CreateBuyerApprovalUrl(ctx, &sdk.CreateBuyerApprovalUrlInput{
		PaymentManagerArn: mgr, PaymentIntentId: id, UserId: user, ParentOrigin: aws.String("https://app.example.com"),
	})
	require.NoError(t, err)
	assert.NotEmpty(t, aws.ToString(url.BuyerApprovalUrl))
	assert.False(t, url.ExpiresAt.IsZero())

	init, err := f.client.InitiatePaymentIntent(ctx, &sdk.InitiatePaymentIntentInput{
		PaymentManagerArn: mgr, PaymentIntentId: id, UserId: user,
	})
	require.NoError(t, err)
	assert.NotEmpty(t, aws.ToString(init.PartnerIntentReference))
	assert.NotNil(t, init.PartnerIntentData)

	auth, err := f.client.AuthorizePaymentIntent(ctx, &sdk.AuthorizePaymentIntentInput{
		PaymentManagerArn: mgr, PaymentIntentId: id, UserId: user,
	})
	require.NoError(t, err)
	assert.Equal(t, types.PaymentIntentStatusAuthorized, auth.PaymentIntent.Status)
	assert.Equal(t, "10.00", aws.ToString(auth.PaymentIntent.AuthorizedAmount.Value))
	assert.Nil(t, auth.Capture)

	part, err := f.client.CapturePaymentIntent(ctx, &sdk.CapturePaymentIntentInput{
		PaymentManagerArn: mgr, PaymentIntentId: id, UserId: user, CaptureAmount: usd("4.00"),
		ClientToken: aws.String("c1"),
	})
	require.NoError(t, err)
	assert.Equal(t, types.PaymentIntentStatusPartiallyCaptured, part.PaymentIntent.Status)

	replay, err := f.client.CapturePaymentIntent(ctx, &sdk.CapturePaymentIntentInput{
		PaymentManagerArn: mgr, PaymentIntentId: id, UserId: user, CaptureAmount: usd("4.00"),
		ClientToken: aws.String("c1"),
	})
	require.NoError(t, err)
	assert.Equal(t, aws.ToString(part.Capture.CaptureId), aws.ToString(replay.Capture.CaptureId))

	_, err = f.client.CapturePaymentIntent(ctx, &sdk.CapturePaymentIntentInput{
		PaymentManagerArn: mgr, PaymentIntentId: id, UserId: user, CaptureAmount: usd("7.00"),
	})
	assert.Equal(t, "ValidationException", apiCode(err), "more than the remaining amount")

	rest, err := f.client.CapturePaymentIntent(ctx, &sdk.CapturePaymentIntentInput{
		PaymentManagerArn: mgr, PaymentIntentId: id, UserId: user,
	})
	require.NoError(t, err)
	assert.Equal(t, types.PaymentIntentStatusCaptured, rest.PaymentIntent.Status)
	assert.Equal(t, "10.00", aws.ToString(rest.PaymentIntent.CapturedAmount.Value))

	got, err := f.client.GetPaymentIntent(ctx, &sdk.GetPaymentIntentInput{
		PaymentManagerArn: mgr, PaymentIntentId: id, UserId: user,
	})
	require.NoError(t, err)
	assert.Len(t, got.PaymentIntent.Captures, 2)

	_, err = f.client.CancelPaymentIntent(ctx, &sdk.CancelPaymentIntentInput{
		PaymentManagerArn: mgr, PaymentIntentId: id, UserId: user,
	})
	assert.Equal(t, "ConflictException", apiCode(err), "a captured intent cannot be cancelled")
}

func TestPaymentIntentInstantAndCancel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		strategy types.CaptureStrategy
		want     types.PaymentIntentStatus
		capture  bool
	}{
		{
			name:     "instant captures at authorize",
			strategy: types.CaptureStrategyInstant,
			want:     types.PaymentIntentStatusCaptured,
			capture:  true,
		},
		{name: "setup saves the method", strategy: types.CaptureStrategySetup, want: types.PaymentIntentStatusSaved},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := paymentFixture(t)
			pi := createIntent(t, f, tt.strategy, "5.00")
			in := &sdk.InitiatePaymentIntentInput{
				PaymentManagerArn: aws.String(testManager), PaymentIntentId: pi.PaymentIntentId,
			}

			_, err := f.client.InitiatePaymentIntent(t.Context(), in)
			require.NoError(t, err)

			auth, err := f.client.AuthorizePaymentIntent(t.Context(), &sdk.AuthorizePaymentIntentInput{
				PaymentManagerArn: in.PaymentManagerArn, PaymentIntentId: pi.PaymentIntentId,
			})
			require.NoError(t, err)
			assert.Equal(t, tt.want, auth.PaymentIntent.Status)
			assert.Equal(t, tt.capture, auth.Capture != nil)
		})
	}

	t.Run("cancel", func(t *testing.T) {
		t.Parallel()

		f := paymentFixture(t)
		pi := createIntent(t, f, types.CaptureStrategyFuture, "5.00")

		out, err := f.client.CancelPaymentIntent(t.Context(), &sdk.CancelPaymentIntentInput{
			PaymentManagerArn: aws.String(testManager), PaymentIntentId: pi.PaymentIntentId,
		})
		require.NoError(t, err)
		assert.Equal(t, types.PaymentIntentStatusCancelled, out.PaymentIntent.Status)
	})
}

func TestPaymentIntentValidation(t *testing.T) {
	t.Parallel()

	item := func(sku, v string, qty int32) types.PaymentLineItem {
		return types.PaymentLineItem{Sku: aws.String(sku), Quantity: aws.Int32(qty), Amount: usd(v)}
	}

	tests := []struct {
		mutate func(in *sdk.CreatePaymentIntentInput)
		name   string
		want   string
	}{
		{
			name: "unknown connector", want: "ResourceNotFoundException",
			mutate: func(in *sdk.CreatePaymentIntentInput) { in.PaymentConnectorId = aws.String("ghost") },
		},
		{
			name: "no merchant", want: "ValidationException",
			mutate: func(in *sdk.CreatePaymentIntentInput) {
				in.CheckoutDetails.Merchant = &types.Merchant{Name: aws.String("")}
			},
		},
		{
			name: "bad amount", want: "ValidationException",
			mutate: func(in *sdk.CreatePaymentIntentInput) { in.CheckoutDetails.TotalAmount = usd("ten") },
		},
		{
			name: "line items mismatch", want: "ValidationException",
			mutate: func(in *sdk.CreatePaymentIntentInput) {
				in.CheckoutDetails.LineItems = []types.PaymentLineItem{item("a", "3.00", 2)}
			},
		},
		{
			name: "upto needs setup", want: "ValidationException",
			mutate: func(in *sdk.CreatePaymentIntentInput) { in.CheckoutDetails.AmountMode = types.AmountModeUpto },
		},
		{
			name: "line items add up", want: "",
			mutate: func(in *sdk.CreatePaymentIntentInput) {
				in.CheckoutDetails.LineItems = []types.PaymentLineItem{item("a", "3.00", 2)}
				in.CheckoutDetails.AmountBreakdown = &types.PaymentIntentAmountBreakdown{
					Shipping: usd("5.00"),
					Discount: usd("1.00"),
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			in := &sdk.CreatePaymentIntentInput{
				PaymentManagerArn: aws.String(testManager), PaymentConnectorId: aws.String(testConnector),
				CaptureStrategy: types.CaptureStrategyFuture, CheckoutDetails: checkout("10.00"),
			}
			tt.mutate(in)

			_, err := paymentFixture(t).client.CreatePaymentIntent(t.Context(), in)
			assert.Equal(t, tt.want, apiCode(err))
		})
	}
}

func TestPaymentIntentScoping(t *testing.T) {
	t.Parallel()

	f := paymentFixture(t)
	pi := createIntent(t, f, types.CaptureStrategyFuture, "5.00")

	_, err := f.client.GetPaymentIntent(t.Context(), &sdk.GetPaymentIntentInput{
		PaymentManagerArn: aws.String(
			testManager,
		), PaymentIntentId: pi.PaymentIntentId, UserId: aws.String("someone-else"),
	})
	assert.Equal(t, "ResourceNotFoundException", apiCode(err))

	_, err = f.client.GetPaymentIntent(t.Context(), &sdk.GetPaymentIntentInput{
		PaymentManagerArn: aws.String(testManager), PaymentIntentId: aws.String("pi-missing"), UserId: aws.String("u1"),
	})
	assert.Equal(t, "ResourceNotFoundException", apiCode(err))

	dup := &sdk.CreatePaymentIntentInput{
		PaymentManagerArn: aws.String(testManager), PaymentConnectorId: aws.String(testConnector),
		CaptureStrategy: types.CaptureStrategyFuture, CheckoutDetails: checkout("1.00"), ClientToken: aws.String("tok"),
	}
	a, err := f.client.CreatePaymentIntent(t.Context(), dup)
	require.NoError(t, err)

	b, err := f.client.CreatePaymentIntent(t.Context(), dup)
	require.NoError(t, err)
	assert.Equal(t, aws.ToString(a.PaymentIntent.PaymentIntentId), aws.ToString(b.PaymentIntent.PaymentIntentId))
}

func TestPaymentIntentsSurviveSnapshotRestore(t *testing.T) {
	t.Parallel()

	f := paymentFixture(t)
	pi := createIntent(t, f, types.CaptureStrategyFuture, "5.00")

	snap := f.backend.Snapshot(t.Context())
	f2 := paymentFixture(t)
	require.NoError(t, f2.backend.Restore(t.Context(), snap))

	got, err := f2.client.GetPaymentIntent(t.Context(), &sdk.GetPaymentIntentInput{
		PaymentManagerArn: aws.String(testManager), PaymentIntentId: pi.PaymentIntentId, UserId: aws.String("u1"),
	})
	require.NoError(t, err)
	assert.Equal(t, types.PaymentIntentStatusCreated, got.PaymentIntent.Status)
}
