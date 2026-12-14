package cognitoidp

import (
	"fmt"
)

const (
	sessionTrackingEnabled  = "ENABLED"
	sessionTrackingDisabled = "DISABLED"

	defaultMaxSessionsPerUser   int32 = 20
	minMaxSessionsPerUser       int32 = 1
	maxMaxSessionsPerUser       int32 = 100
	defaultSSOSessionValidity   int32 = 60
	maxSSOSessionValidityMinute int32 = 129600

	userPoolTierLite = "LITE"
)

// UserPoolSessionConfig is the pool-level session tracking configuration.
type UserPoolSessionConfig struct {
	UserPoolID          string `json:"userPoolId"`
	UserSessionTracking string `json:"userSessionTracking"`
	MaxPerUser          int32  `json:"maxPerUser"`
}

// ClientSessionConfig is the app-client-level SSO session configuration.
type ClientSessionConfig struct {
	UserPoolID         string `json:"userPoolId"`
	ClientID           string `json:"clientId"`
	MaxValidityMinutes int32  `json:"maxValidityMinutes"`
}

func userPoolSessionConfigKeyFn(v *UserPoolSessionConfig) string { return v.UserPoolID }
func clientSessionConfigKeyFn(v *ClientSessionConfig) string     { return v.ClientID }

// requireSessionTierLocked rejects pools on the Lite feature plan.
func (b *InMemoryBackend) requireSessionTierLocked(pool *UserPool) error {
	if pool.Settings.UserPoolTier == userPoolTierLite {
		return fmt.Errorf("%w: session configuration requires the Essentials or Plus feature plan",
			ErrFeatureUnavailableInTier)
	}

	return nil
}

func (b *InMemoryBackend) poolSessionConfigLocked(poolID string) UserPoolSessionConfig {
	if c, ok := b.userPoolSessionConfigs.Get(poolID); ok {
		return *c
	}

	return UserPoolSessionConfig{
		UserPoolID: poolID, UserSessionTracking: sessionTrackingDisabled, MaxPerUser: defaultMaxSessionsPerUser,
	}
}

// GetUserPoolSessionConfiguration returns the session tracking configuration of a user pool.
func (b *InMemoryBackend) GetUserPoolSessionConfiguration(userPoolID string) (UserPoolSessionConfig, error) {
	b.mu.RLock("GetUserPoolSessionConfiguration")
	defer b.mu.RUnlock()

	if _, ok := b.pools.Get(userPoolID); !ok {
		return UserPoolSessionConfig{}, fmt.Errorf("%w: pool %q not found", ErrUserPoolNotFound, userPoolID)
	}

	return b.poolSessionConfigLocked(userPoolID), nil
}

// SetUserPoolSessionConfiguration replaces the session tracking configuration of a user pool.
func (b *InMemoryBackend) SetUserPoolSessionConfiguration(
	userPoolID, tracking string, maxPerUser int32,
) (UserPoolSessionConfig, error) {
	if tracking != sessionTrackingEnabled && tracking != sessionTrackingDisabled {
		return UserPoolSessionConfig{}, fmt.Errorf(
			"%w: UserSessionTracking must be ENABLED or DISABLED",
			ErrInvalidParameter,
		)
	}

	if maxPerUser < minMaxSessionsPerUser || maxPerUser > maxMaxSessionsPerUser {
		return UserPoolSessionConfig{}, fmt.Errorf("%w: MaxPerUser must be between %d and %d",
			ErrInvalidParameter, minMaxSessionsPerUser, maxMaxSessionsPerUser)
	}

	b.mu.Lock("SetUserPoolSessionConfiguration")
	defer b.mu.Unlock()

	pool, ok := b.pools.Get(userPoolID)
	if !ok {
		return UserPoolSessionConfig{}, fmt.Errorf("%w: pool %q not found", ErrUserPoolNotFound, userPoolID)
	}

	if err := b.requireSessionTierLocked(pool); err != nil {
		return UserPoolSessionConfig{}, err
	}

	cfg := &UserPoolSessionConfig{UserPoolID: userPoolID, UserSessionTracking: tracking, MaxPerUser: maxPerUser}
	b.userPoolSessionConfigs.Put(cfg)

	return *cfg, nil
}

// GetUserPoolClientSessionConfiguration returns the SSO session configuration of an app client.
func (b *InMemoryBackend) GetUserPoolClientSessionConfiguration(
	userPoolID, clientID string,
) (ClientSessionConfig, error) {
	b.mu.RLock("GetUserPoolClientSessionConfiguration")
	defer b.mu.RUnlock()

	if err := b.sessionClientLocked(userPoolID, clientID); err != nil {
		return ClientSessionConfig{}, err
	}

	if c, ok := b.clientSessionConfigs.Get(clientID); ok {
		return *c, nil
	}

	return ClientSessionConfig{
		UserPoolID: userPoolID, ClientID: clientID, MaxValidityMinutes: defaultSSOSessionValidity,
	}, nil
}

func (b *InMemoryBackend) sessionClientLocked(userPoolID, clientID string) error {
	if _, ok := b.pools.Get(userPoolID); !ok {
		return fmt.Errorf("%w: pool %q not found", ErrUserPoolNotFound, userPoolID)
	}

	client, ok := b.clients.Get(clientID)
	if !ok || client.UserPoolID != userPoolID {
		return fmt.Errorf("%w: client %q not found in pool %q", ErrClientNotFound, clientID, userPoolID)
	}

	return nil
}

// SetUserPoolClientSessionConfiguration replaces the SSO session configuration of an app client.
func (b *InMemoryBackend) SetUserPoolClientSessionConfiguration(
	userPoolID, clientID string, maxValidityMinutes int32,
) (ClientSessionConfig, error) {
	if maxValidityMinutes < 0 || maxValidityMinutes > maxSSOSessionValidityMinute {
		return ClientSessionConfig{}, fmt.Errorf("%w: MaxValidityMinutes must be between 0 and %d",
			ErrInvalidParameter, maxSSOSessionValidityMinute)
	}

	b.mu.Lock("SetUserPoolClientSessionConfiguration")
	defer b.mu.Unlock()

	if err := b.sessionClientLocked(userPoolID, clientID); err != nil {
		return ClientSessionConfig{}, err
	}

	pool, _ := b.pools.Get(userPoolID)
	if err := b.requireSessionTierLocked(pool); err != nil {
		return ClientSessionConfig{}, err
	}

	if b.poolSessionConfigLocked(userPoolID).UserSessionTracking != sessionTrackingEnabled {
		return ClientSessionConfig{}, fmt.Errorf(
			"%w: session tracking must be enabled for the user pool", ErrInvalidParameter)
	}

	cfg := &ClientSessionConfig{UserPoolID: userPoolID, ClientID: clientID, MaxValidityMinutes: maxValidityMinutes}
	b.clientSessionConfigs.Put(cfg)

	return *cfg, nil
}
