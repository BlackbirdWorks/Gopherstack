package organizations

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOneTimePasscodeClock(t *testing.T) {
	t.Parallel()

	cases := []struct {
		run  func(t *testing.T, b *InMemoryBackend, clk *time.Time, id string)
		name string
	}{
		{name: "expires after fifteen minutes", run: func(t *testing.T, b *InMemoryBackend, clk *time.Time, id string) {
			t.Helper()

			hs, err := b.DescribeHandshake(id)
			require.NoError(t, err)

			*clk = clk.Add(passcodeValidity + time.Second)

			_, err = b.AcceptHandshakeWithPasscode(t.Context(), id, hs.OTP.Code)
			require.ErrorIs(t, err, ErrPasscodeExpired)
		}},
		{
			name: "resend replaces and counts down",
			run: func(t *testing.T, b *InMemoryBackend, clk *time.Time, id string) {
				t.Helper()

				first, err := b.DescribeHandshake(id)
				require.NoError(t, err)

				for want := 2; want >= 0; want-- {
					*clk = clk.Add(passcodeResendCooldown)

					remaining, resendErr := b.ResendOneTimePasscode(t.Context(), id)
					require.NoError(t, resendErr)
					assert.Equal(t, want, remaining)
				}

				*clk = clk.Add(passcodeResendCooldown)

				_, err = b.ResendOneTimePasscode(t.Context(), id)
				require.ErrorIs(t, err, ErrPasscodeResendLimit)

				latest, err := b.DescribeHandshake(id)
				require.NoError(t, err)

				_, err = b.AcceptHandshakeWithPasscode(t.Context(), id, first.OTP.Code)
				if first.OTP.Code != latest.OTP.Code {
					require.ErrorIs(t, err, ErrPasscodeInvalid)
				}

				_, err = b.AcceptHandshakeWithPasscode(t.Context(), id, latest.OTP.Code)
				require.NoError(t, err)
			},
		},
		{name: "cooldown reports next time", run: func(t *testing.T, b *InMemoryBackend, clk *time.Time, id string) {
			t.Helper()

			*clk = clk.Add(passcodeResendCooldown / 2)

			_, err := b.ResendOneTimePasscode(t.Context(), id)
			require.ErrorIs(t, err, ErrPasscodeCooldown)

			cd, ok := asPasscodeCooldown(err)
			require.True(t, ok)
			assert.Equal(t, clk.Add(passcodeResendCooldown/2), cd.NextAvailableAt)
		}},
		{
			name: "resend resets attempts and expiry",
			run: func(t *testing.T, b *InMemoryBackend, clk *time.Time, id string) {
				t.Helper()

				for range passcodeMaxAttempts {
					_, err := b.AcceptHandshakeWithPasscode(t.Context(), id, "x")
					require.ErrorIs(t, err, ErrPasscodeInvalid)
				}

				*clk = clk.Add(passcodeResendCooldown)

				_, err := b.ResendOneTimePasscode(t.Context(), id)
				require.NoError(t, err)

				latest, err := b.DescribeHandshake(id)
				require.NoError(t, err)

				_, err = b.AcceptHandshakeWithPasscode(t.Context(), id, latest.OTP.Code)
				require.NoError(t, err)
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			clk := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
			b := NewInMemoryBackend("000000000000", "us-east-1")
			b.clock = func() time.Time { return clk }
			b.SetPasscodeSender(func(context.Context, string, string, string) {})

			_, _, err := b.CreateOrganization("ALL")
			require.NoError(t, err)

			hs, err := b.InviteAccountToOrganization(HandshakeParty{ID: "a@example.com", Type: "EMAIL"}, "", nil)
			require.NoError(t, err)

			tc.run(t, b, &clk, hs.ID)
		})
	}
}
