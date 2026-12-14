package organizations

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/awserr"
	"github.com/blackbirdworks/gopherstack/pkgs/logger"
)

const (
	handshakeResourceVerificationMethod = "VERIFICATION_METHOD"
	verificationMethodOneTimePasscode   = "ONE_TIME_PASSCODE"

	passcodeValidity         = 15 * time.Minute
	passcodeResendCooldown   = time.Minute
	passcodeMaxResends       = 3
	passcodeMaxAttempts      = 5
	passcodeDigits           = 1000000
	passcodeFormat           = "%06d"
	passcodeReasonNotApplic  = "ONE_TIME_PASSCODE_NOT_APPLICABLE"
	passcodeReasonResendMax  = "ONE_TIME_PASSCODE_RESEND_LIMIT_EXCEEDED"
	passcodeReasonRequired   = "ONE_TIME_PASSCODE_REQUIRED"
	passcodeReasonInvalid    = "ONE_TIME_PASSCODE_INVALID"
	passcodeReasonExpired    = "ONE_TIME_PASSCODE_EXPIRED"
	passcodeReasonAttemptsEx = "ONE_TIME_PASSCODE_ATTEMPTS_EXCEEDED"
)

var (
	ErrPasscodeNotApplicable = awserr.New(
		"ConstraintViolationException: "+passcodeReasonNotApplic, awserr.ErrConflict)
	ErrPasscodeResendLimit = awserr.New(
		"ConstraintViolationException: "+passcodeReasonResendMax, awserr.ErrConflict)
	ErrPasscodeRequired = awserr.New(
		"ConstraintViolationException: "+passcodeReasonRequired, awserr.ErrConflict)
	ErrPasscodeInvalid = awserr.New(
		"ConstraintViolationException: "+passcodeReasonInvalid, awserr.ErrConflict)
	ErrPasscodeExpired = awserr.New(
		"ConstraintViolationException: "+passcodeReasonExpired, awserr.ErrConflict)
	ErrPasscodeAttemptsExceeded = awserr.New(
		"ConstraintViolationException: "+passcodeReasonAttemptsEx, awserr.ErrConflict)
	ErrPasscodeCooldown = awserr.New(
		"OneTimePasscodeResendCooldownException: wait before requesting another passcode", awserr.ErrConflict)
)

// PasscodeCooldownError carries the time the next passcode may be requested.
type PasscodeCooldownError struct {
	NextAvailableAt time.Time
}

func (e *PasscodeCooldownError) Error() string {
	return ErrPasscodeCooldown.Error()
}

func (e *PasscodeCooldownError) Is(target error) bool {
	return target == ErrPasscodeCooldown
}

// HandshakePasscode is the one-time passcode state of an invitation that requires one.
type HandshakePasscode struct {
	IssuedAt        time.Time `json:"issuedAt"`
	NextAvailableAt time.Time `json:"nextAvailableAt"`
	Code            string    `json:"code"`
	Attempts        int       `json:"attempts,omitempty"`
	Resends         int       `json:"resends,omitempty"`
}

// PasscodeSender delivers a one-time passcode to an invited account's primary email address.
type PasscodeSender func(ctx context.Context, email, handshakeID, passcode string)

// SetPasscodeSender replaces the default sender, which only logs what it would email.
func (b *InMemoryBackend) SetPasscodeSender(s PasscodeSender) {
	b.mu.Lock("SetPasscodeSender")
	defer b.mu.Unlock()

	b.passcodeSender = s
}

func (b *InMemoryBackend) passcodeNow() time.Time {
	if b.clock != nil {
		return b.clock()
	}

	return time.Now()
}

func logPasscode(ctx context.Context, email, handshakeID, passcode string) {
	logger.Load(ctx).InfoContext(ctx, "organizations: would email one-time passcode",
		"email", email, "handshakeId", handshakeID, "passcode", passcode)
}

func newPasscode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(passcodeDigits))
	if err != nil {
		return "", fmt.Errorf("generating one-time passcode: %w", err)
	}

	return fmt.Sprintf(passcodeFormat, n.Int64()), nil
}

func (b *InMemoryBackend) deliverPasscode(ctx context.Context, email, handshakeID, passcode string) {
	b.mu.RLock("deliverPasscode")
	send := b.passcodeSender
	b.mu.RUnlock()

	if send == nil {
		send = logPasscode
	}

	send(ctx, email, handshakeID, passcode)
}

func handshakeRecipientEmail(h *Handshake) string {
	for _, p := range h.Parties[1:] {
		if p.Type == handshakeTargetEmail {
			return p.ID
		}
	}

	return ""
}

// ResendOneTimePasscode replaces the passcode of a handshake that requires one and returns how
// many further passcodes may still be requested.
func (b *InMemoryBackend) ResendOneTimePasscode(ctx context.Context, resourceID string) (int, error) {
	remaining, email, code, err := b.reissuePasscode(ctx, resourceID)
	if err != nil {
		return 0, err
	}

	b.deliverPasscode(ctx, email, resourceID, code)

	return remaining, nil
}

func (b *InMemoryBackend) reissuePasscode(ctx context.Context, resourceID string) (int, string, string, error) {
	b.mu.Lock("ResendOneTimePasscode")
	defer b.mu.Unlock()

	b.pruneStaleHandshakesLocked()

	h, ok := b.handshakes.Get(resourceID)
	if !ok {
		return 0, "", "", ErrHandshakeNotFound
	}

	if err := b.authorizeHandshakeCaller(ctx, h, false); err != nil {
		return 0, "", "", err
	}

	if h.OTP == nil {
		return 0, "", "", fmt.Errorf("%w: handshake %s", ErrPasscodeNotApplicable, resourceID)
	}

	if h.State != handshakeStateOpen {
		return 0, "", "", handshakeStateError(h.State, handshakeStateOpen)
	}

	now := b.passcodeNow()

	if now.Before(h.OTP.NextAvailableAt) {
		return 0, "", "", &PasscodeCooldownError{NextAvailableAt: h.OTP.NextAvailableAt}
	}

	if h.OTP.Resends >= passcodeMaxResends {
		return 0, "", "", ErrPasscodeResendLimit
	}

	code, err := newPasscode()
	if err != nil {
		return 0, "", "", err
	}

	h.OTP.Code = code
	h.OTP.IssuedAt = now
	h.OTP.NextAvailableAt = now.Add(passcodeResendCooldown)
	h.OTP.Attempts = 0
	h.OTP.Resends++

	return passcodeMaxResends - h.OTP.Resends, handshakeRecipientEmail(h), code, nil
}

// checkPasscodeLocked validates the passcode supplied to AcceptHandshake. Must hold b.mu.
func (b *InMemoryBackend) checkPasscodeLocked(h *Handshake, supplied string) error {
	if h.OTP == nil {
		if supplied != "" {
			return ErrPasscodeNotApplicable
		}

		return nil
	}

	if supplied == "" {
		return ErrPasscodeRequired
	}

	if h.OTP.Attempts >= passcodeMaxAttempts {
		return ErrPasscodeAttemptsExceeded
	}

	if b.passcodeNow().After(h.OTP.IssuedAt.Add(passcodeValidity)) {
		return ErrPasscodeExpired
	}

	if supplied != h.OTP.Code {
		h.OTP.Attempts++

		return ErrPasscodeInvalid
	}

	return nil
}

func asPasscodeCooldown(err error) (*PasscodeCooldownError, bool) {
	var c *PasscodeCooldownError

	return c, errors.As(err, &c)
}
