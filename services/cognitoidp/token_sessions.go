package cognitoidp

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
)

const (
	tokenSessionPrefix = "tkn"
	ssoSessionPrefix   = "sso"
	sessionIDLen       = 28

	sessionTypeToken = "TOKEN"

	revokeAssociatedNone   = "NONE"
	revokeAssociatedLinked = "LINKED"
)

// TokenSession tracks one refresh-token chain while session tracking is enabled for its pool.
type TokenSession struct {
	CreatedAt    time.Time `json:"createdAt"`
	LastActiveAt time.Time `json:"lastActiveAt"`
	SessionID    string    `json:"sessionId"`
	ChainID      string    `json:"chainId"`
	UserPoolID   string    `json:"userPoolId"`
	Username     string    `json:"username"`
	ClientID     string    `json:"clientId"`
}

func tokenSessionKeyFn(v *TokenSession) string       { return v.SessionID }
func tokenSessionPoolIndexFn(v *TokenSession) string { return v.UserPoolID }
func tokenSessionUserIndexFn(v *TokenSession) string { return userKey(v.UserPoolID, v.Username) }

// SessionView is a session as reported to callers.
type SessionView struct {
	CreatedAt        time.Time
	LastActiveAt     time.Time
	SessionID        string
	ClientID         string
	IsCurrentSession bool
}

// recordTokenSessionLocked starts a session for a new refresh-token chain when the pool tracks sessions,
// evicting the user's least recently used session once MaxPerUser is reached.
func (b *InMemoryBackend) recordTokenSessionLocked(poolID, clientID, username, chainID string, now time.Time) {
	cfg := b.poolSessionConfigLocked(poolID)
	if cfg.UserSessionTracking != sessionTrackingEnabled || chainID == "" {
		return
	}

	live := b.liveTokenSessionsLocked(poolID, username)
	for len(live) >= int(cfg.MaxPerUser) {
		sort.Slice(live, func(i, j int) bool { return live[i].LastActiveAt.Before(live[j].LastActiveAt) })
		b.endTokenSessionLocked(live[0], true)
		live = live[1:]
	}

	b.tokenSessions.Put(&TokenSession{
		SessionID:    awsid.NewN(tokenSessionPrefix, sessionIDLen-len(tokenSessionPrefix)),
		ChainID:      chainID,
		UserPoolID:   poolID,
		Username:     username,
		ClientID:     clientID,
		CreatedAt:    now.UTC(),
		LastActiveAt: now.UTC(),
	})
}

// touchTokenSessionLocked records refresh activity on the session of chainID.
func (b *InMemoryBackend) touchTokenSessionLocked(poolID, username, chainID string) {
	for _, s := range b.tokenSessionsByUser.Get(userKey(poolID, username)) {
		if s.ChainID == chainID {
			s.LastActiveAt = time.Now().UTC()

			return
		}
	}
}

// chainLiveLocked reports whether a refresh token of the chain can still be exchanged.
func (b *InMemoryBackend) chainLiveLocked(poolID, username, chainID string) bool {
	now := time.Now().UTC()

	for token := range b.refreshTokensByUser[userKey(poolID, username)] {
		e := b.refreshTokens[token]
		if e != nil && e.ChainID == chainID && e.RetiredUntil.IsZero() && e.ExpiresAt.After(now) {
			return true
		}
	}

	return false
}

// liveTokenSessionsLocked returns the user's active sessions, dropping the ones whose chain ended.
func (b *InMemoryBackend) liveTokenSessionsLocked(poolID, username string) []*TokenSession {
	all := slices.Clone(b.tokenSessionsByUser.Get(userKey(poolID, username)))
	live := all[:0]

	for _, s := range all {
		if b.chainLiveLocked(poolID, username, s.ChainID) {
			live = append(live, s)

			continue
		}

		b.tokenSessions.Delete(s.SessionID)
	}

	return live
}

// endTokenSessionLocked deletes a session and, when revoke is set, every token of its chain.
func (b *InMemoryBackend) endTokenSessionLocked(s *TokenSession, revoke bool) {
	if revoke {
		b.revokeChainLocked(&refreshTokenEntry{PoolID: s.UserPoolID, Username: s.Username, ChainID: s.ChainID})
	}

	b.tokenSessions.Delete(s.SessionID)
}

func validateSessionID(id string) error {
	if len(id) != sessionIDLen ||
		(!strings.HasPrefix(id, tokenSessionPrefix) && !strings.HasPrefix(id, ssoSessionPrefix)) {
		return fmt.Errorf("%w: SessionId must be a %d-character ID starting with tkn or sso",
			ErrInvalidParameter, sessionIDLen)
	}

	return nil
}

func validateRevokeAssociated(v string) error {
	if v != "" && v != revokeAssociatedNone && v != revokeAssociatedLinked {
		return fmt.Errorf("%w: RevokeAssociatedSessions must be NONE or LINKED", ErrInvalidParameter)
	}

	return nil
}

func sessionViews(sessions []*TokenSession, currentChain string) []SessionView {
	sort.Slice(sessions, func(i, j int) bool {
		if !sessions[i].LastActiveAt.Equal(sessions[j].LastActiveAt) {
			return sessions[i].LastActiveAt.After(sessions[j].LastActiveAt)
		}

		return sessions[i].SessionID < sessions[j].SessionID
	})

	out := make([]SessionView, len(sessions))
	for i, s := range sessions {
		out[i] = SessionView{
			SessionID: s.SessionID, ClientID: s.ClientID, CreatedAt: s.CreatedAt, LastActiveAt: s.LastActiveAt,
			IsCurrentSession: currentChain != "" && s.ChainID == currentChain,
		}
	}

	return out
}

// AdminListUserSessions lists the active sessions of a user.
func (b *InMemoryBackend) AdminListUserSessions(userPoolID, username string) ([]SessionView, error) {
	b.mu.Lock("AdminListUserSessions")
	defer b.mu.Unlock()

	if err := b.sessionUserLocked(userPoolID, username); err != nil {
		return nil, err
	}

	return sessionViews(b.liveTokenSessionsLocked(userPoolID, username), ""), nil
}

func (b *InMemoryBackend) sessionUserLocked(userPoolID, username string) error {
	if _, ok := b.pools.Get(userPoolID); !ok {
		return fmt.Errorf("%w: pool %q not found", ErrUserPoolNotFound, userPoolID)
	}

	if _, ok := b.users.Get(userKey(userPoolID, username)); !ok {
		return fmt.Errorf("%w: user %q not found", ErrUserNotFound, username)
	}

	return nil
}

// accessTokenSessionSubjectLocked resolves the pool, user and refresh-token chain of an access token.
func (b *InMemoryBackend) accessTokenSessionSubjectLocked(accessToken string) (*UserPool, *User, string, error) {
	for _, pool := range b.pools.All() {
		u, ok := b.userForAccessToken(pool, accessToken)
		if !ok {
			continue
		}

		claims, err := pool.issuer.ParseAccessToken(accessToken)
		if err != nil {
			continue
		}

		chain, _ := claims[claimOriginJTI].(string)

		return pool, u, chain, nil
	}

	return nil, nil, "", fmt.Errorf("%w: access token is invalid or expired", ErrNotAuthorized)
}

// ListUserSessions lists the active sessions of the user an access token belongs to.
func (b *InMemoryBackend) ListUserSessions(accessToken string) ([]SessionView, error) {
	b.mu.Lock("ListUserSessions")
	defer b.mu.Unlock()

	pool, user, chain, err := b.accessTokenSessionSubjectLocked(accessToken)
	if err != nil {
		return nil, err
	}

	return sessionViews(b.liveTokenSessionsLocked(pool.ID, user.Username), chain), nil
}

func (b *InMemoryBackend) revokeSessionLocked(poolID, username, sessionID, callerChain string) error {
	if strings.HasPrefix(sessionID, ssoSessionPrefix) {
		return fmt.Errorf("%w: session %q not found", ErrSessionNotFound, sessionID)
	}

	var target *TokenSession

	for _, s := range b.liveTokenSessionsLocked(poolID, username) {
		if s.SessionID == sessionID {
			target = s

			break
		}
	}

	if target == nil {
		return fmt.Errorf("%w: session %q not found", ErrSessionNotFound, sessionID)
	}

	if callerChain != "" && target.ChainID == callerChain {
		return fmt.Errorf("%w: the session of the calling access token can't be revoked", ErrInvalidParameter)
	}

	b.endTokenSessionLocked(target, true)

	return nil
}

// AdminRevokeUserSession revokes one session of a user.
func (b *InMemoryBackend) AdminRevokeUserSession(userPoolID, username, sessionID, associated string) error {
	if err := validateSessionID(sessionID); err != nil {
		return err
	}

	if err := validateRevokeAssociated(associated); err != nil {
		return err
	}

	b.mu.Lock("AdminRevokeUserSession")
	defer b.mu.Unlock()

	if err := b.sessionUserLocked(userPoolID, username); err != nil {
		return err
	}

	return b.revokeSessionLocked(userPoolID, username, sessionID, "")
}

// RevokeUserSession revokes another session of the user an access token belongs to.
func (b *InMemoryBackend) RevokeUserSession(accessToken, sessionID, associated string) error {
	if err := validateSessionID(sessionID); err != nil {
		return err
	}

	if err := validateRevokeAssociated(associated); err != nil {
		return err
	}

	b.mu.Lock("RevokeUserSession")
	defer b.mu.Unlock()

	pool, user, chain, err := b.accessTokenSessionSubjectLocked(accessToken)
	if err != nil {
		return err
	}

	return b.revokeSessionLocked(pool.ID, user.Username, sessionID, chain)
}
