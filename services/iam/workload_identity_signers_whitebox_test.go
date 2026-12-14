package iam

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type wiClock struct{ now time.Time }

func (c *wiClock) advance(d time.Duration) { c.now = c.now.Add(d) }

func newSignerTestBackend(t *testing.T) (*InMemoryBackend, *wiClock, string) {
	t.Helper()

	clk := &wiClock{now: time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)}
	b := NewInMemoryBackend()
	b.clock = func() time.Time { return clk.now }

	d, err := b.CreateWorkloadIdentityProvider(CreateWorkloadIdentityProviderInput{
		ProviderName: "p", Scheme: wiSchemeNone,
	})
	require.NoError(t, err)

	return b, clk, d.Arn
}

func signerKey(id string) WorkloadIdentitySignerKey {
	return WorkloadIdentitySignerKey{AccountID: "111122223333", CertificateAuthorityID: id}
}

func statuses(t *testing.T, b *InMemoryBackend, arn string) map[string]string {
	t.Helper()

	pg, err := b.ListWorkloadIdentityProviderOutboundSigners(arn, "", 0)
	require.NoError(t, err)

	out := make(map[string]string)

	for _, s := range pg.Data {
		if s.SignerType == wiSignerTypeX509 {
			out[s.CertificateAuthorityID] = s.Status
		}
	}

	return out
}

func TestWorkloadIdentitySignerLifecycle(t *testing.T) {
	t.Parallel()

	cases := []struct {
		run  func(t *testing.T, b *InMemoryBackend, clk *wiClock, arn string)
		name string
	}{
		{name: "transition to active", run: func(t *testing.T, b *InMemoryBackend, clk *wiClock, arn string) {
			t.Helper()

			require.NoError(t, b.CreateWorkloadIdentityProviderOutboundSigner(t.Context(), arn, signerKey("a"), nil))
			assert.Equal(t, map[string]string{"a": wiStatusInTransition}, statuses(t, b, arn))

			clk.advance(time.Hour)
			assert.Equal(t, map[string]string{"a": wiStatusActive}, statuses(t, b, arn))
		}},
		{name: "rotation", run: func(t *testing.T, b *InMemoryBackend, clk *wiClock, arn string) {
			t.Helper()

			require.NoError(
				t,
				b.CreateWorkloadIdentityProviderOutboundSigner(t.Context(), arn, signerKey("a"), new(int32(0))),
			)
			require.NoError(t, b.UpdateWorkloadIdentityProviderOutboundSigner(arn, signerKey("b"), nil))
			assert.Equal(t, map[string]string{"a": wiStatusActive, "b": wiStatusInTransition}, statuses(t, b, arn))

			clk.advance(24 * time.Hour)
			assert.Equal(t, map[string]string{"a": wiStatusValidating, "b": wiStatusActive}, statuses(t, b, arn))

			clk.advance(12 * time.Hour)
			assert.Equal(t, map[string]string{"a": wiStatusInactive, "b": wiStatusActive}, statuses(t, b, arn))

			require.NoError(t, b.DeleteWorkloadIdentityProviderOutboundSigner(arn, signerKey("a")))
			assert.Equal(t, map[string]string{"b": wiStatusActive}, statuses(t, b, arn))
		}},
		{name: "cancel rotation", run: func(t *testing.T, b *InMemoryBackend, clk *wiClock, arn string) {
			t.Helper()

			require.NoError(
				t,
				b.CreateWorkloadIdentityProviderOutboundSigner(t.Context(), arn, signerKey("a"), new(int32(0))),
			)
			require.NoError(t, b.UpdateWorkloadIdentityProviderOutboundSigner(arn, signerKey("b"), nil))
			require.NoError(t, b.UpdateWorkloadIdentityProviderOutboundSigner(arn, signerKey("a"), nil))

			clk.advance(48 * time.Hour)
			got := statuses(t, b, arn)
			assert.Equal(t, wiStatusActive, got["a"])
			assert.NotEqual(t, wiStatusActive, got["b"])
		}},
		{name: "retime rotation", run: func(t *testing.T, b *InMemoryBackend, clk *wiClock, arn string) {
			t.Helper()

			require.NoError(
				t,
				b.CreateWorkloadIdentityProviderOutboundSigner(t.Context(), arn, signerKey("a"), new(int32(0))),
			)
			require.NoError(t, b.UpdateWorkloadIdentityProviderOutboundSigner(arn, signerKey("b"), nil))
			require.NoError(t, b.UpdateWorkloadIdentityProviderOutboundSigner(arn, signerKey("b"), new(int32(1))))

			clk.advance(time.Hour)
			assert.Equal(t, map[string]string{"a": wiStatusValidating, "b": wiStatusActive}, statuses(t, b, arn))
		}},
		{name: "reattach stopped signer", run: func(t *testing.T, b *InMemoryBackend, clk *wiClock, arn string) {
			t.Helper()

			require.NoError(
				t,
				b.CreateWorkloadIdentityProviderOutboundSigner(t.Context(), arn, signerKey("a"), new(int32(0))),
			)
			require.NoError(t, b.UpdateWorkloadIdentityProviderOutboundSigner(arn, signerKey("b"), new(int32(1))))

			clk.advance(2 * time.Hour)
			require.NoError(t, b.UpdateWorkloadIdentityProviderOutboundSigner(arn, signerKey("a"), new(int32(1))))
			assert.Equal(t, map[string]string{"a": wiStatusInTransition, "b": wiStatusActive}, statuses(t, b, arn))

			clk.advance(time.Hour)
			assert.Equal(t, map[string]string{"a": wiStatusActive, "b": wiStatusValidating}, statuses(t, b, arn))
		}},
		{name: "slot limit", run: func(t *testing.T, b *InMemoryBackend, clk *wiClock, arn string) {
			t.Helper()

			require.NoError(
				t,
				b.CreateWorkloadIdentityProviderOutboundSigner(t.Context(), arn, signerKey("c0"), new(int32(0))),
			)

			for _, id := range []string{"c1", "c2", "c3", "c4"} {
				require.NoError(t, b.UpdateWorkloadIdentityProviderOutboundSigner(arn, signerKey(id), new(int32(0))))
				clk.advance(time.Hour)
			}

			err := b.UpdateWorkloadIdentityProviderOutboundSigner(arn, signerKey("c5"), new(int32(0)))
			require.ErrorIs(t, err, ErrLimitExceeded)

			clk.advance(24 * time.Hour)
			require.NoError(t, b.UpdateWorkloadIdentityProviderOutboundSigner(arn, signerKey("c5"), new(int32(0))))
			assert.Len(t, statuses(t, b, arn), 5)
			assert.NotContains(t, statuses(t, b, arn), "c0")
		}},
		{
			name: "disable cancels pending and enable resumes",
			run: func(t *testing.T, b *InMemoryBackend, clk *wiClock, arn string) {
				t.Helper()

				require.NoError(
					t,
					b.CreateWorkloadIdentityProviderOutboundSigner(t.Context(), arn, signerKey("a"), new(int32(0))),
				)
				require.NoError(t, b.UpdateWorkloadIdentityProviderOutboundSigner(arn, signerKey("b"), nil))
				require.NoError(t, b.DisableWorkloadIdentityProviderOutboundSigner(arn, wiSignerTypeX509))
				assert.Equal(
					t,
					map[string]string{"a": wiStatusValidating, "b": wiStatusValidating},
					statuses(t, b, arn),
				)

				require.NoError(t, b.DisableWorkloadIdentityProviderOutboundSigner(arn, wiSignerTypeX509))

				clk.advance(13 * time.Hour)
				assert.Equal(t, map[string]string{"a": wiStatusInactive, "b": wiStatusInactive}, statuses(t, b, arn))

				require.NoError(t, b.EnableWorkloadIdentityProviderOutboundSigner(arn, wiSignerTypeX509, nil))
				assert.Equal(
					t,
					map[string]string{"a": wiStatusInTransition, "b": wiStatusInactive},
					statuses(t, b, arn),
				)
			},
		},
		{name: "deletion task expires", run: func(t *testing.T, b *InMemoryBackend, clk *wiClock, arn string) {
			t.Helper()

			id, err := b.DeleteWorkloadIdentityProvider(arn)
			require.NoError(t, err)

			clk.advance(23 * time.Hour)

			_, status, err := b.GetWorkloadIdentityProviderDeletionStatus(id)
			require.NoError(t, err)
			assert.Equal(t, wiStatusSucceeded, status)

			clk.advance(2 * time.Hour)

			_, _, err = b.GetWorkloadIdentityProviderDeletionStatus(id)
			require.ErrorIs(t, err, ErrWorkloadIdentityNotFound)
		}},
		{name: "delete blocked by signers", run: func(t *testing.T, b *InMemoryBackend, _ *wiClock, arn string) {
			t.Helper()

			require.NoError(t, b.CreateWorkloadIdentityProviderOutboundSigner(t.Context(), arn, signerKey("a"), nil))

			_, err := b.DeleteWorkloadIdentityProvider(arn)
			require.ErrorIs(t, err, ErrDeleteConflict)
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			b, clk, arn := newSignerTestBackend(t)
			tc.run(t, b, clk, arn)
		})
	}
}
