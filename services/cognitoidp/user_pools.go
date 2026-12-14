package cognitoidp

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/tags"
)

// deletionProtectionActive is the UserPool.DeletionProtection value that makes
// DeleteUserPool refuse to delete the pool.
const deletionProtectionActive = "ACTIVE"

// CreateUserPool creates a new user pool with the given name.
func (b *InMemoryBackend) CreateUserPool(name string) (*UserPool, error) {
	limit := b.userPoolLimit()

	b.mu.Lock("CreateUserPool")
	defer b.mu.Unlock()

	if err := b.checkUserPoolQuotaLocked(limit); err != nil {
		return nil, err
	}

	poolID := b.region + "_" + randomAlphanumeric(poolIDSuffixLen)
	issuerURL := fmt.Sprintf("%s/%s", b.endpoint, poolID)

	issuer, err := newTokenIssuer(issuerURL)
	if err != nil {
		return nil, fmt.Errorf("creating token issuer: %w", err)
	}

	pool := &UserPool{
		ID:        poolID,
		Name:      name,
		ARN:       arn.Build("cognito-idp", b.region, b.accountID, fmt.Sprintf("userpool/%s", poolID)),
		CreatedAt: time.Now(),
		issuer:    issuer,
	}

	b.pools.Put(pool)

	cp := *pool

	return &cp, nil
}

// DescribeUserPool returns the user pool with the given ID.
func (b *InMemoryBackend) DescribeUserPool(userPoolID string) (*UserPool, error) {
	b.mu.RLock("DescribeUserPool")
	defer b.mu.RUnlock()

	pool, ok := b.pools.Get(userPoolID)
	if !ok {
		return nil, fmt.Errorf("%w: pool %q not found", ErrUserPoolNotFound, userPoolID)
	}

	cp := *pool

	return &cp, nil
}

// DeleteUserPool removes the user pool with the given ID and all of its associated clients.
func (b *InMemoryBackend) DeleteUserPool(userPoolID string) error {
	b.mu.Lock("DeleteUserPool")
	defer b.mu.Unlock()

	pool, ok := b.pools.Get(userPoolID)
	if !ok {
		return fmt.Errorf("%w: pool %q not found", ErrUserPoolNotFound, userPoolID)
	}

	// AWS refuses to delete a user pool with deletion protection ACTIVE; the caller must
	// first UpdateUserPool to set DeletionProtection back to INACTIVE.
	if pool.DeletionProtection == deletionProtectionActive {
		return fmt.Errorf(
			"%w: User pool cannot be deleted because deletion protection is activated, "+
				"set deletion protection to INACTIVE and retry to delete the user pool",
			ErrInvalidParameter,
		)
	}

	// Real AWS refuses DeleteUserPool outright when a domain is still attached
	// (InvalidParameterException: "User pool cannot be deleted. It has a domain
	// configured that should be deleted first.") rather than cascading the
	// domain delete -- confirmed via the AWS API's own documented error
	// response (github.com/hashicorp/terraform-provider-aws#16479). The caller
	// must DeleteUserPoolDomain first.
	if b.findPoolDomainLocked(userPoolID) != nil {
		return fmt.Errorf(
			"%w: User pool cannot be deleted, it has a domain configured that should be deleted first",
			ErrInvalidParameter,
		)
	}

	b.pools.Delete(userPoolID)
	delete(b.resourceTags, pool.ARN)

	// Copy the index result before deleting: Delete mutates the byPool index's
	// backing slice in place, so ranging directly over it while deleting would
	// skip entries.
	for _, u := range slices.Clone(b.usersByPool.Get(userPoolID)) {
		b.deleteUserStateLocked(userPoolID, u.Username)
	}

	for _, client := range slices.Clone(b.clientsByPool.Get(userPoolID)) {
		b.clients.Delete(client.ClientID)
		b.deleteRefreshTokensForClientAndUserIndexLocked(client.ClientID)
	}

	// Clean up groups and group memberships for this pool.
	for _, g := range slices.Clone(b.groupsByPool.Get(userPoolID)) {
		b.groups.Delete(groupKey(userPoolID, g.GroupName))
	}

	delete(b.groupMembers, userPoolID)
	b.deletePoolScopedStateLocked(userPoolID)
	b.deletePoolSessionStateLocked(userPoolID)

	return nil
}

// deletePoolScopedStateLocked drops every pool-keyed resource DeleteUserPool would otherwise
// orphan. Caller must hold b.mu in write mode.
func (b *InMemoryBackend) deletePoolScopedStateLocked(poolID string) {
	for _, v := range slices.Clone(b.resourceServersByPool.Get(poolID)) {
		b.resourceServers.Delete(resourceServerKey(poolID, v.Identifier))
	}

	for _, v := range slices.Clone(b.identityProvidersByPool.Get(poolID)) {
		b.identityProviders.Delete(identityProviderKey(poolID, v.ProviderName))
	}

	for _, v := range slices.Clone(b.termsByPool.Get(poolID)) {
		b.terms.Delete(v.TermsID)
	}

	for _, v := range slices.Clone(b.userImportJobsByPool.Get(poolID)) {
		b.userImportJobs.Delete(userImportJobKey(poolID, v.JobID))
	}

	for _, v := range slices.Clone(b.managedLoginBrandingsByPool.Get(poolID)) {
		b.managedLoginBrandings.Delete(managedLoginBrandingKey(poolID, v.ManagedLoginBrandingID))
	}

	for _, v := range slices.Clone(b.userPoolReplicasByPool.Get(poolID)) {
		b.userPoolReplicas.Delete(replicaKey(poolID, v.RegionName))
		delete(b.resourceTags, v.ARN)
	}

	for _, v := range b.uiCustomizations.All() {
		if v.UserPoolID == poolID {
			b.uiCustomizations.Delete(uiKey(poolID, v.ClientID))
		}
	}

	for _, v := range b.typedRiskConfigurations.All() {
		if v.UserPoolID == poolID {
			b.typedRiskConfigurations.Delete(poolID + ":" + v.ClientID)
		}
	}

	b.deletePoolKeyedMapsLocked(poolID)
}

// deletePoolKeyedMapsLocked drops the plain-map entries keyed by (or prefixed with) poolID.
// Caller must hold b.mu in write mode.
func (b *InMemoryBackend) deletePoolKeyedMapsLocked(poolID string) {
	prefix := poolID + ":"

	for k := range b.riskConfigurations {
		if strings.HasPrefix(k, prefix) {
			delete(b.riskConfigurations, k)
		}
	}

	for k := range b.attrVerificationCodes {
		if strings.HasPrefix(k, prefix) {
			delete(b.attrVerificationCodes, k)
		}
	}

	for k, e := range b.mfaSessions {
		if e.PoolID == poolID {
			delete(b.mfaSessions, k)
		}
	}

	delete(b.logDeliveryConfigs, poolID)
	delete(b.poolMfaConfigs, poolID)
}

// ListUserPools returns all user pools sorted by name, tiebroken by ID.
// PoolName is not unique -- CreateUserPool has no "already exists" exception
// (real AWS Cognito allows multiple pools with the same name), so a Name-only
// sort admits ties; handleListUserPools' marker-based pagination (which
// resumes by pool ID) needs the complete order, not just the marker, to be
// reproducible across calls.
func (b *InMemoryBackend) ListUserPools() []*UserPool {
	b.mu.RLock("ListUserPools")
	defer b.mu.RUnlock()

	pools := b.pools.All()
	out := make([]*UserPool, 0, len(pools))

	for _, p := range pools {
		cp := *p
		out = append(out, &cp)
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}

		return out[i].ID < out[j].ID
	})

	return out
}

// SetUserPoolMfaConfig sets the MFA configuration for a user pool.
func (b *InMemoryBackend) SetUserPoolMfaConfig(userPoolID, mfaConfig string) error {
	b.mu.Lock("SetUserPoolMfaConfig")
	defer b.mu.Unlock()

	pool, ok := b.pools.Get(userPoolID)
	if !ok {
		return fmt.Errorf("%w: pool %q not found", ErrUserPoolNotFound, userPoolID)
	}

	pool.MfaConfiguration = mfaConfig

	return nil
}

// UpdateUserPool updates mutable properties of an existing user pool.
func (b *InMemoryBackend) UpdateUserPool(userPoolID, mfaConfiguration string) error {
	b.mu.Lock("UpdateUserPool")
	defer b.mu.Unlock()

	pool, ok := b.pools.Get(userPoolID)
	if !ok {
		return fmt.Errorf("%w: pool %q not found", ErrUserPoolNotFound, userPoolID)
	}

	if mfaConfiguration != "" {
		pool.MfaConfiguration = mfaConfiguration
	}

	pool.UpdatedAt = time.Now()

	return nil
}

// AddUserPoolInternal seeds a user pool directly into the backend, bypassing normal
// creation logic. Intended for use in tests only.
func (b *InMemoryBackend) AddUserPoolInternal(pool *UserPool) {
	b.mu.Lock("AddUserPoolInternal")
	defer b.mu.Unlock()

	b.pools.Put(pool)
}

// GetPoolMetrics returns aggregate statistics for a user pool.
func (b *InMemoryBackend) GetPoolMetrics(userPoolID string) (*PoolMetrics, error) {
	b.mu.RLock("GetPoolMetrics")
	defer b.mu.RUnlock()

	if _, ok := b.pools.Get(userPoolID); !ok {
		return nil, fmt.Errorf("%w: pool %q not found", ErrUserPoolNotFound, userPoolID)
	}

	tokenCount := 0
	now := time.Now().UTC()
	for _, entry := range b.refreshTokens {
		if entry.PoolID == userPoolID && (entry.ExpiresAt.IsZero() || entry.ExpiresAt.After(now)) {
			tokenCount++
		}
	}

	return &PoolMetrics{
		UserCount:        len(b.usersByPool.Get(userPoolID)),
		ClientCount:      len(b.clientsByPool.Get(userPoolID)),
		GroupCount:       len(b.groupsByPool.Get(userPoolID)),
		ActiveTokenCount: tokenCount,
	}, nil
}

// validatePasswordPolicy checks AWS-imposed bounds on a PasswordPolicy at
// pool create / update time. AWS rejects MinimumLength outside [6, 99] and
// TemporaryPasswordValidityDays outside [0, 365] with InvalidParameterException.
func validatePasswordPolicy(pp *PasswordPolicy) error {
	if pp == nil {
		return nil
	}

	const (
		minPasswordLength   = 6
		maxPasswordLength   = 99
		maxTempPwdValidDays = 365
	)

	if pp.MinimumLength != 0 && (pp.MinimumLength < minPasswordLength || pp.MinimumLength > maxPasswordLength) {
		return fmt.Errorf("%w: MinimumLength must be in [%d, %d]",
			ErrInvalidParameter, minPasswordLength, maxPasswordLength)
	}

	if pp.TemporaryPasswordValidityDays < 0 || pp.TemporaryPasswordValidityDays > maxTempPwdValidDays {
		return fmt.Errorf("%w: TemporaryPasswordValidityDays must be in [0, %d]",
			ErrInvalidParameter, maxTempPwdValidDays)
	}

	if pp.PasswordHistorySize < 0 {
		return fmt.Errorf("%w: PasswordHistorySize must not be negative", ErrInvalidParameter)
	}

	return nil
}

// validateSignInPolicy checks AllowedFirstAuthFactors values against the real, documented
// set (AuthFactorType: PASSWORD, EMAIL_OTP, SMS_OTP, WEB_AUTHN -- SOFTWARE_TOKEN is
// explicitly documented as invalid here, cognitoidentityprovider@v1.67.4
// types/types.go:2045-2046).
func validateSignInPolicy(sp *SignInPolicy) error {
	if sp == nil {
		return nil
	}

	for _, factor := range sp.AllowedFirstAuthFactors {
		switch factor {
		case authFactorPassword, challengeEmailOTP, authFactorSMSOTP, authFactorWebAuthn:
		default:
			return fmt.Errorf(
				"%w: AllowedFirstAuthFactors contains invalid factor %q", ErrInvalidParameter, factor,
			)
		}
	}

	return nil
}

// validatePassword checks the proposed password against the pool's PasswordPolicy.
// Returns ErrInvalidPassword if the policy is violated.
func validatePassword(policy *PasswordPolicy, password string) error {
	if policy == nil {
		return nil
	}

	minLen := policy.MinimumLength
	if minLen <= 0 {
		minLen = 8
	}

	if len(password) < minLen {
		return fmt.Errorf("%w: password must be at least %d characters", ErrInvalidPassword, minLen)
	}

	if policy.RequireUppercase && !strings.ContainsFunc(password, unicode.IsUpper) {
		return fmt.Errorf("%w: password must contain at least one uppercase letter", ErrInvalidPassword)
	}

	if policy.RequireLowercase && !strings.ContainsFunc(password, unicode.IsLower) {
		return fmt.Errorf("%w: password must contain at least one lowercase letter", ErrInvalidPassword)
	}

	if policy.RequireNumbers && !strings.ContainsFunc(password, unicode.IsDigit) {
		return fmt.Errorf("%w: password must contain at least one number", ErrInvalidPassword)
	}

	if policy.RequireSymbols {
		isSymbol := func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsSpace(r) }
		if !strings.ContainsFunc(password, isSymbol) {
			return fmt.Errorf("%w: password must contain at least one symbol", ErrInvalidPassword)
		}
	}

	return nil
}

// CreateUserPoolWithOpts creates a user pool with optional PasswordPolicy and AutoVerifiedAttributes.
func (b *InMemoryBackend) CreateUserPoolWithOpts(name string, opts UserPoolOptions) (*UserPool, error) {
	limit := b.userPoolLimit()

	b.mu.Lock("CreateUserPoolWithOpts")
	defer b.mu.Unlock()

	if err := b.checkUserPoolQuotaLocked(limit); err != nil {
		return nil, err
	}

	poolID, err := b.newPoolID(opts.PinnedPoolID)
	if err != nil {
		return nil, err
	}

	issuerURL := fmt.Sprintf("%s/%s", b.endpoint, poolID)

	issuer, err := newTokenIssuer(issuerURL)
	if err != nil {
		return nil, fmt.Errorf("creating token issuer: %w", err)
	}

	autoVerified := make([]string, len(opts.AutoVerifiedAttributes))
	copy(autoVerified, opts.AutoVerifiedAttributes)

	// Schema entries for custom attributes are recorded the same way
	// AddCustomAttributes stores them (custom:/dev:-prefixed, per
	// SchemaAttributeType.Name's doc comment). Standard-attribute entries
	// (email, phone_number, etc, unprefixed) aren't modeled -- this backend
	// tracks no schema for built-in standard attributes at all, the same
	// pre-existing simplification DescribeUserPool's SchemaAttributes
	// (custom attributes only) already embodies.
	var customSchema []SchemaAttribute

	for _, a := range opts.Schema {
		if strings.HasPrefix(a.Name, "custom:") || strings.HasPrefix(a.Name, "dev:") {
			customSchema = append(customSchema, a)
		}
	}

	pool := &UserPool{
		ID:                     poolID,
		Name:                   name,
		ARN:                    arn.Build("cognito-idp", b.region, b.accountID, fmt.Sprintf("userpool/%s", poolID)),
		CreatedAt:              time.Now(),
		issuer:                 issuer,
		AutoVerifiedAttributes: autoVerified,
		PasswordPolicy:         opts.PasswordPolicy,
		SignInPolicy:           opts.SignInPolicy,
		LambdaConfig:           opts.LambdaConfig,
		EmailConfiguration:     opts.EmailConfiguration,
		AccountRecoverySetting: opts.AccountRecoverySetting,
		DeletionProtection:     opts.DeletionProtection,
		MfaConfiguration:       opts.MfaConfiguration,
		CustomAttributes:       customSchema,
		Settings:               opts.Settings,
	}

	if pool.Settings.UserPoolTier == "" {
		pool.Settings.UserPoolTier = defaultUserPoolTier
	}

	b.pools.Put(pool)

	cp := *pool

	return &cp, nil
}

// UpdateUserPoolWithOpts updates user pool PasswordPolicy, AutoVerifiedAttributes, and MFA config.
func (b *InMemoryBackend) UpdateUserPoolWithOpts(
	userPoolID, mfaConfiguration string,
	opts UserPoolOptions,
) error {
	b.mu.Lock("UpdateUserPoolWithOpts")
	defer b.mu.Unlock()

	pool, ok := b.pools.Get(userPoolID)
	if !ok {
		return fmt.Errorf("%w: pool %q not found", ErrUserPoolNotFound, userPoolID)
	}

	// UpdateUserPool resets every omitted attribute to its default.
	pool.MfaConfiguration = mfaConfiguration
	pool.PasswordPolicy = nil
	pool.SignInPolicy = nil

	if opts.PasswordPolicy != nil {
		pp := *opts.PasswordPolicy
		pool.PasswordPolicy = &pp
	}

	if opts.SignInPolicy != nil {
		sp := *opts.SignInPolicy
		sp.AllowedFirstAuthFactors = slices.Clone(opts.SignInPolicy.AllowedFirstAuthFactors)
		pool.SignInPolicy = &sp
	}

	pool.AutoVerifiedAttributes = slices.Clone(opts.AutoVerifiedAttributes)
	pool.LambdaConfig = opts.LambdaConfig
	pool.EmailConfiguration = opts.EmailConfiguration
	pool.AccountRecoverySetting = opts.AccountRecoverySetting
	pool.DeletionProtection = opts.DeletionProtection

	settings := opts.Settings
	settings.UsernameConfiguration = pool.Settings.UsernameConfiguration
	settings.UsernameAttributes = pool.Settings.UsernameAttributes
	settings.AliasAttributes = pool.Settings.AliasAttributes

	if settings.UserPoolTier == "" {
		settings.UserPoolTier = defaultUserPoolTier
	}

	pool.Settings = settings

	if opts.PoolName != "" {
		pool.Name = opts.PoolName
	}

	pool.UpdatedAt = time.Now()

	return nil
}

// cloudFrontDistIDLen is the length of the random part in generated CloudFront distribution IDs.
const cloudFrontDistIDLen = 13

// SetUserPoolMfaConfigFull stores the full MFA configuration for a pool.
func (b *InMemoryBackend) SetUserPoolMfaConfigFull(userPoolID string, cfg UserPoolMfaFullConfig) error {
	b.mu.Lock("SetUserPoolMfaConfigFull")
	defer b.mu.Unlock()

	pool, ok := b.pools.Get(userPoolID)
	if !ok {
		return fmt.Errorf("%w: pool %q not found", ErrUserPoolNotFound, userPoolID)
	}

	if err := validateWebAuthnConfiguration(cfg.WebAuthnConfiguration); err != nil {
		return err
	}

	if cfg.MfaConfiguration != "" {
		pool.MfaConfiguration = cfg.MfaConfiguration
	}

	b.poolMfaConfigs[userPoolID] = &cfg

	return nil
}

// GetUserPoolMfaConfigFull returns the full MFA configuration for a pool.
func (b *InMemoryBackend) GetUserPoolMfaConfigFull(userPoolID string) (*UserPoolMfaFullConfig, error) {
	b.mu.RLock("GetUserPoolMfaConfigFull")
	defer b.mu.RUnlock()

	pool, ok := b.pools.Get(userPoolID)
	if !ok {
		return nil, fmt.Errorf("%w: pool %q not found", ErrUserPoolNotFound, userPoolID)
	}

	cfg, ok := b.poolMfaConfigs[userPoolID]
	if !ok {
		mfaVal := pool.MfaConfiguration
		if mfaVal == "" {
			mfaVal = mfaConfigOFF
		}

		return &UserPoolMfaFullConfig{MfaConfiguration: mfaVal}, nil
	}

	cp := *cfg

	return &cp, nil
}

// newPoolID returns the pinned pool ID when set, else a random one. Callers hold b.mu.
func (b *InMemoryBackend) newPoolID(pinned string) (string, error) {
	if pinned == "" {
		return b.region + "_" + randomAlphanumeric(poolIDSuffixLen), nil
	}

	re := regexp.MustCompile("^" + regexp.QuoteMeta(b.region) + "_[0-9a-zA-Z]+$")
	if err := tags.ValidatePinnedID(pinned, re, b.region+"_<alphanumeric>"); err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalidParameter, err)
	}

	if _, exists := b.pools.Get(pinned); exists {
		return "", fmt.Errorf("%w: user pool %q already exists", ErrInvalidParameter, pinned)
	}

	return pinned, nil
}
