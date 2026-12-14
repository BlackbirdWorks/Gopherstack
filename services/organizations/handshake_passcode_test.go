package organizations_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	organizationssdk "github.com/aws/aws-sdk-go-v2/service/organizations"
	organizationstypes "github.com/aws/aws-sdk-go-v2/service/organizations/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/organizations"
)

type passcodeInbox struct {
	codes map[string]string
	mu    sync.Mutex
}

func (i *passcodeInbox) send(_ context.Context, _, handshakeID, passcode string) {
	i.mu.Lock()
	defer i.mu.Unlock()

	i.codes[handshakeID] = passcode
}

func (i *passcodeInbox) code(handshakeID string) string {
	i.mu.Lock()
	defer i.mu.Unlock()

	return i.codes[handshakeID]
}

func newPasscodeClient(t *testing.T) (*organizationssdk.Client, *organizations.InMemoryBackend, *passcodeInbox) {
	t.Helper()

	backend := organizations.NewInMemoryBackend("000000000000", tagsRTRegion)
	inbox := &passcodeInbox{codes: make(map[string]string)}
	backend.SetPasscodeSender(inbox.send)

	client := newTestOrganizationsClient(t, organizations.NewHandler(backend))
	_, err := client.CreateOrganization(t.Context(), &organizationssdk.CreateOrganizationInput{})
	require.NoError(t, err)

	return client, backend, inbox
}

func inviteByEmail(t *testing.T, c *organizationssdk.Client, email string) string {
	t.Helper()

	out, err := c.InviteAccountToOrganization(t.Context(), &organizationssdk.InviteAccountToOrganizationInput{
		Target: &organizationstypes.HandshakeParty{
			Id: aws.String(email), Type: organizationstypes.HandshakePartyTypeEmail,
		},
	})
	require.NoError(t, err)

	return aws.ToString(out.Handshake.Id)
}

func constraintReason(t *testing.T, err error) organizationstypes.ConstraintViolationExceptionReason {
	t.Helper()

	var cv *organizationstypes.ConstraintViolationException

	require.ErrorAs(t, err, &cv)

	return cv.Reason
}

func TestResendOneTimePasscode(t *testing.T) {
	t.Parallel()

	cases := []struct {
		run  func(t *testing.T, c *organizationssdk.Client, inbox *passcodeInbox, id string)
		name string
	}{
		{
			name: "invitation carries verification method",
			run: func(t *testing.T, c *organizationssdk.Client, inbox *passcodeInbox, id string) {
				t.Helper()

				got, err := c.DescribeHandshake(
					t.Context(),
					&organizationssdk.DescribeHandshakeInput{HandshakeId: aws.String(id)},
				)
				require.NoError(t, err)

				var found bool

				for _, r := range got.Handshake.Resources {
					if r.Type == organizationstypes.HandshakeResourceTypeVerificationMethod {
						found = true

						assert.Equal(t, "ONE_TIME_PASSCODE", aws.ToString(r.Value))
					}
				}

				assert.True(t, found)
				assert.Len(t, inbox.code(id), 6)
			},
		},
		{
			name: "accept needs the passcode",
			run: func(t *testing.T, c *organizationssdk.Client, inbox *passcodeInbox, id string) {
				t.Helper()

				_, err := c.AcceptHandshake(
					t.Context(),
					&organizationssdk.AcceptHandshakeInput{HandshakeId: aws.String(id)},
				)
				assert.Equal(
					t,
					organizationstypes.ConstraintViolationExceptionReasonOneTimePasscodeRequired,
					constraintReason(t, err),
				)

				_, err = c.AcceptHandshake(t.Context(), &organizationssdk.AcceptHandshakeInput{
					HandshakeId: aws.String(id), OneTimePasscode: aws.String("not-it"),
				})
				assert.Equal(
					t,
					organizationstypes.ConstraintViolationExceptionReasonOneTimePasscodeInvalid,
					constraintReason(t, err),
				)

				out, err := c.AcceptHandshake(t.Context(), &organizationssdk.AcceptHandshakeInput{
					HandshakeId: aws.String(id), OneTimePasscode: aws.String(inbox.code(id)),
				})
				require.NoError(t, err)
				assert.Equal(t, organizationstypes.HandshakeStateAccepted, out.Handshake.State)
			},
		},
		{
			name: "attempts exceeded",
			run: func(t *testing.T, c *organizationssdk.Client, inbox *passcodeInbox, id string) {
				t.Helper()

				for range 5 {
					_, err := c.AcceptHandshake(t.Context(), &organizationssdk.AcceptHandshakeInput{
						HandshakeId: aws.String(id), OneTimePasscode: aws.String("x"),
					})
					assert.Equal(
						t,
						organizationstypes.ConstraintViolationExceptionReasonOneTimePasscodeInvalid,
						constraintReason(t, err),
					)
				}

				_, err := c.AcceptHandshake(t.Context(), &organizationssdk.AcceptHandshakeInput{
					HandshakeId: aws.String(id), OneTimePasscode: aws.String(inbox.code(id)),
				})
				assert.Equal(
					t,
					organizationstypes.ConstraintViolationExceptionReasonOneTimePasscodeAttemptsExceeded,
					constraintReason(t, err),
				)
			},
		},
		{name: "resend cooldown", run: func(t *testing.T, c *organizationssdk.Client, _ *passcodeInbox, id string) {
			t.Helper()

			_, err := c.ResendOneTimePasscode(
				t.Context(),
				&organizationssdk.ResendOneTimePasscodeInput{ResourceId: aws.String(id)},
			)
			require.Error(t, err)

			var cd *organizationstypes.OneTimePasscodeResendCooldownException

			require.ErrorAs(t, err, &cd)
			require.NotNil(t, cd.NextPasscodeAvailableAt)
			assert.True(t, cd.NextPasscodeAvailableAt.After(time.Now()))
		}},
		{name: "unknown handshake", run: func(t *testing.T, c *organizationssdk.Client, _ *passcodeInbox, _ string) {
			t.Helper()

			_, err := c.ResendOneTimePasscode(
				t.Context(),
				&organizationssdk.ResendOneTimePasscodeInput{ResourceId: aws.String("h-doesnotexist")},
			)

			var nf *organizationstypes.HandshakeNotFoundException

			require.ErrorAs(t, err, &nf)
		}},
		{
			name: "not applicable to account invite",
			run: func(t *testing.T, c *organizationssdk.Client, _ *passcodeInbox, _ string) {
				t.Helper()

				out, err := c.InviteAccountToOrganization(
					t.Context(),
					&organizationssdk.InviteAccountToOrganizationInput{
						Target: &organizationstypes.HandshakeParty{
							Id: aws.String("123456789012"), Type: organizationstypes.HandshakePartyTypeAccount,
						},
					},
				)
				require.NoError(t, err)

				_, err = c.ResendOneTimePasscode(
					t.Context(),
					&organizationssdk.ResendOneTimePasscodeInput{ResourceId: out.Handshake.Id},
				)
				assert.Equal(
					t,
					organizationstypes.ConstraintViolationExceptionReasonOneTimePasscodeNotApplicable,
					constraintReason(t, err),
				)

				_, err = c.AcceptHandshake(t.Context(), &organizationssdk.AcceptHandshakeInput{
					HandshakeId: out.Handshake.Id, OneTimePasscode: aws.String("123456"),
				})
				assert.Equal(
					t,
					organizationstypes.ConstraintViolationExceptionReasonOneTimePasscodeNotApplicable,
					constraintReason(t, err),
				)
			},
		},
		{name: "declined handshake", run: func(t *testing.T, c *organizationssdk.Client, _ *passcodeInbox, id string) {
			t.Helper()

			_, err := c.DeclineHandshake(
				t.Context(),
				&organizationssdk.DeclineHandshakeInput{HandshakeId: aws.String(id)},
			)
			require.NoError(t, err)

			_, err = c.ResendOneTimePasscode(
				t.Context(),
				&organizationssdk.ResendOneTimePasscodeInput{ResourceId: aws.String(id)},
			)
			require.Error(t, err)
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			c, _, inbox := newPasscodeClient(t)
			tc.run(t, c, inbox, inviteByEmail(t, c, "invitee@example.com"))
		})
	}
}

func TestResendOneTimePasscodePersistence(t *testing.T) {
	t.Parallel()

	c, b, inbox := newPasscodeClient(t)
	id := inviteByEmail(t, c, "invitee@example.com")

	restored := organizations.NewInMemoryBackend("000000000000", tagsRTRegion)
	require.NoError(t, restored.Restore(t.Context(), b.Snapshot(t.Context())))

	rc := newTestOrganizationsClient(t, organizations.NewHandler(restored))
	out, err := rc.AcceptHandshake(t.Context(), &organizationssdk.AcceptHandshakeInput{
		HandshakeId: aws.String(id), OneTimePasscode: aws.String(inbox.code(id)),
	})
	require.NoError(t, err)
	assert.Equal(t, organizationstypes.HandshakeStateAccepted, out.Handshake.State)
}
