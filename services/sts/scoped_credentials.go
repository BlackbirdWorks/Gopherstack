package sts

import (
	"encoding/base64"
	"fmt"
	"time"

	"github.com/google/uuid"
)

const (
	maxScopedCredentialsDurationSeconds = 129600
	maxScopedPoliciesCount              = 3
	maxScopedSessionDescriptionLen      = 256
	maxSessionTokenSize                 = 4096
	maxScopedPolicyLen                  = 2048
	base64GroupBytes                    = 3
	base64GroupChars                    = 4
)

// GetScopedCredentialsInput holds the parameters for a GetScopedCredentials call.
type GetScopedCredentialsInput struct {
	CallerSession            *SessionInfo
	Policy                   string
	ScopedSessionDescription string
	DurationSeconds          int32
	MinimumSessionTokenSize  int32
}

// GetScopedCredentials issues credentials for the caller's own identity narrowed by a scope-down
// policy and/or a shorter lifetime.
func (b *InMemoryBackend) GetScopedCredentials(
	input *GetScopedCredentialsInput,
) (*GetScopedCredentialsResponse, error) {
	caller := input.CallerSession
	if caller == nil {
		return nil, ErrScopedCredentialsNeedSession
	}

	if err := validateScopedCredentialsInput(input); err != nil {
		return nil, err
	}

	if input.Policy != "" && caller.ScopedPoliciesCount >= maxScopedPoliciesCount {
		return nil, ErrScopedPolicyLayersExceeded
	}

	expiration := caller.Expiration

	if input.DurationSeconds > 0 {
		requested := time.Now().UTC().Add(time.Duration(input.DurationSeconds) * time.Second)
		if requested.Before(expiration) {
			expiration = requested
		}
	}

	creds, err := generateCredentialSet()
	if err != nil {
		return nil, err
	}

	if input.MinimumSessionTokenSize > 0 {
		creds.SessionToken = padSessionToken(creds.SessionToken, int(input.MinimumSessionTokenSize))
	}

	scoped := *caller
	scoped.AccessKeyID = creds.AccessKeyID
	scoped.SecretAccessKey = creds.SecretAccessKey
	scoped.SessionToken = creds.SessionToken
	scoped.Expiration = expiration
	scoped.Tags = append([]Tag(nil), caller.Tags...)
	scoped.TransitiveTagKeys = append([]string(nil), caller.TransitiveTagKeys...)
	scoped.ScopedPolicies = append([]string(nil), caller.ScopedPolicies...)

	if input.Policy != "" {
		scoped.ScopedPolicies = append(scoped.ScopedPolicies, input.Policy)
	}

	scoped.ScopedPoliciesCount = len(scoped.ScopedPolicies)
	b.storeSession(&scoped)

	tokenSize := len(creds.SessionToken)

	return &GetScopedCredentialsResponse{
		Xmlns: STSNamespace,
		GetScopedCredentialsResult: GetScopedCredentialsResult{
			Credentials: Credentials{
				AccessKeyID:     creds.AccessKeyID,
				SecretAccessKey: creds.SecretAccessKey,
				SessionToken:    creds.SessionToken,
				Expiration:      expiration.Format(time.RFC3339),
			},
			ScopedPoliciesCount: scoped.ScopedPoliciesCount,
			SessionInfo: ScopedSessionInfo{
				Arn:             caller.AssumedRoleArn,
				ScopedSessionID: caller.AssumedRoleID,
			},
			SessionTokenSize:        tokenSize,
			SessionTokenUtilization: tokenSize * 100 / maxSessionTokenSize,
			SourceIdentity:          caller.SourceIdentity,
		},
		ResponseMetadata: ResponseMetadata{RequestID: uuid.NewString()},
	}, nil
}

func validateScopedCredentialsInput(input *GetScopedCredentialsInput) error {
	if input.Policy == "" && input.DurationSeconds == 0 {
		return fmt.Errorf("%w: at least one of Policy or DurationSeconds is required", ErrValidation)
	}

	if input.DurationSeconds != 0 &&
		(input.DurationSeconds < 1 || input.DurationSeconds > maxScopedCredentialsDurationSeconds) {
		return fmt.Errorf(
			"%w: DurationSeconds must be between 1 and %d", ErrInvalidDuration, maxScopedCredentialsDurationSeconds,
		)
	}

	if input.MinimumSessionTokenSize < 0 || input.MinimumSessionTokenSize > maxSessionTokenSize {
		return fmt.Errorf("%w: MinimumSessionTokenSize must be between 0 and %d", ErrValidation, maxSessionTokenSize)
	}

	if len(input.ScopedSessionDescription) > maxScopedSessionDescriptionLen {
		return fmt.Errorf(
			"%w: ScopedSessionDescription cannot exceed %d characters", ErrValidation, maxScopedSessionDescriptionLen,
		)
	}

	if len(input.Policy) > maxScopedPolicyLen {
		return fmt.Errorf("%w: Policy cannot exceed %d characters", ErrPackedPolicyTooLarge, maxScopedPolicyLen)
	}

	return validateInlinePolicy(input.Policy)
}

// padSessionToken grows token to at least size characters by appending random base64 bytes.
func padSessionToken(token string, size int) string {
	if len(token) >= size {
		return token
	}

	missing := size - len(token)
	groups := (missing + base64GroupChars - 1) / base64GroupChars
	raw := make([]byte, groups*base64GroupBytes)

	pad, err := generateSessionTokenBytes(len(raw))
	if err != nil {
		return token
	}

	copy(raw, pad)

	return token + base64.StdEncoding.EncodeToString(raw)
}
