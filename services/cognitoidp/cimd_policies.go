package cognitoidp

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
	"github.com/blackbirdworks/gopherstack/pkgs/page"
)

const (
	minCIMDURLPatterns   = 1
	maxCIMDURLPatterns   = 5
	minCIMDCacheDuration = int32(86400)
	maxCIMDCacheDuration = int32(31556952)
)

// CIMDPolicy is a Client ID Metadata Document policy of an app client.
type CIMDPolicy struct {
	CreatedAt      time.Time `json:"createdAt"`
	LastModifiedAt time.Time `json:"lastModifiedAt"`
	PolicyID       string    `json:"policyId"`
	UserPoolID     string    `json:"userPoolId"`
	ClientID       string    `json:"clientId"`
	PolicyName     string    `json:"policyName"`
	URLPatterns    []string  `json:"urlPatterns"`
	CacheDuration  int32     `json:"cacheDuration,omitempty"`
}

func (p *CIMDPolicy) clone() *CIMDPolicy {
	cp := *p
	cp.URLPatterns = slices.Clone(p.URLPatterns)

	return &cp
}

func cimdPolicyKey(poolID, policyID string) string { return poolID + ":" + policyID }

func cimdPolicyKeyFn(v *CIMDPolicy) string       { return cimdPolicyKey(v.UserPoolID, v.PolicyID) }
func cimdPolicyPoolIndexFn(v *CIMDPolicy) string { return v.UserPoolID }
func validateCIMDPatterns(patterns []string) error {
	if len(patterns) < minCIMDURLPatterns || len(patterns) > maxCIMDURLPatterns {
		return fmt.Errorf("%w: URLPatterns must contain %d to %d patterns",
			ErrInvalidParameter, minCIMDURLPatterns, maxCIMDURLPatterns)
	}

	for _, p := range patterns {
		if !strings.HasPrefix(p, "https://") || len(p) == len("https://") {
			return fmt.Errorf("%w: URL pattern %q must be an HTTPS URL", ErrInvalidParameter, p)
		}
	}

	return nil
}

func validateCIMDCacheDuration(d *int32) error {
	if d != nil && (*d < minCIMDCacheDuration || *d > maxCIMDCacheDuration) {
		return fmt.Errorf("%w: CacheDuration must be between %d and %d seconds",
			ErrInvalidParameter, minCIMDCacheDuration, maxCIMDCacheDuration)
	}

	return nil
}

// CIMDPolicyView is a policy plus whether its app client still exists.
type CIMDPolicyView struct {
	*CIMDPolicy
	ClientExists bool
}

func (b *InMemoryBackend) cimdViewLocked(p *CIMDPolicy) CIMDPolicyView {
	_, ok := b.clients.Get(p.ClientID)

	return CIMDPolicyView{CIMDPolicy: p.clone(), ClientExists: ok}
}

func (b *InMemoryBackend) cimdClientLocked(userPoolID, clientID string) error {
	return b.sessionClientLocked(userPoolID, clientID)
}

// CreateCIMDPolicy creates a CIMD policy for an app client.
func (b *InMemoryBackend) CreateCIMDPolicy(
	userPoolID, clientID, name string, patterns []string, cacheDuration *int32,
) (CIMDPolicyView, error) {
	if strings.TrimSpace(name) == "" {
		return CIMDPolicyView{}, fmt.Errorf("%w: PolicyName is required", ErrInvalidParameter)
	}

	if err := validateCIMDPatterns(patterns); err != nil {
		return CIMDPolicyView{}, err
	}

	if err := validateCIMDCacheDuration(cacheDuration); err != nil {
		return CIMDPolicyView{}, err
	}

	b.mu.Lock("CreateCIMDPolicy")
	defer b.mu.Unlock()

	if err := b.cimdClientLocked(userPoolID, clientID); err != nil {
		return CIMDPolicyView{}, err
	}

	now := time.Now().UTC()
	p := &CIMDPolicy{
		PolicyID:       awsid.New("cimd-"),
		UserPoolID:     userPoolID,
		ClientID:       clientID,
		PolicyName:     name,
		URLPatterns:    slices.Clone(patterns),
		CreatedAt:      now,
		LastModifiedAt: now,
	}
	if cacheDuration != nil {
		p.CacheDuration = *cacheDuration
	}

	b.cimdPolicies.Put(p)

	return b.cimdViewLocked(p), nil
}

// DescribeCIMDPolicy returns one CIMD policy.
func (b *InMemoryBackend) DescribeCIMDPolicy(userPoolID, policyID string) (CIMDPolicyView, error) {
	b.mu.RLock("DescribeCIMDPolicy")
	defer b.mu.RUnlock()

	p, err := b.cimdPolicyLocked(userPoolID, policyID)
	if err != nil {
		return CIMDPolicyView{}, err
	}

	return b.cimdViewLocked(p), nil
}

func (b *InMemoryBackend) cimdPolicyLocked(userPoolID, policyID string) (*CIMDPolicy, error) {
	if _, ok := b.pools.Get(userPoolID); !ok {
		return nil, fmt.Errorf("%w: pool %q not found", ErrUserPoolNotFound, userPoolID)
	}

	p, ok := b.cimdPolicies.Get(cimdPolicyKey(userPoolID, policyID))
	if !ok {
		return nil, fmt.Errorf("%w: CIMD policy %q not found in pool %q", ErrCIMDPolicyNotFound, policyID, userPoolID)
	}

	return p, nil
}

// UpdateCIMDPolicy replaces the client, URL patterns and, when given, the name and cache duration.
func (b *InMemoryBackend) UpdateCIMDPolicy(
	userPoolID, policyID, clientID string, patterns []string, name *string, cacheDuration *int32,
) (CIMDPolicyView, error) {
	if err := validateCIMDPatterns(patterns); err != nil {
		return CIMDPolicyView{}, err
	}

	if err := validateCIMDCacheDuration(cacheDuration); err != nil {
		return CIMDPolicyView{}, err
	}

	if name != nil && strings.TrimSpace(*name) == "" {
		return CIMDPolicyView{}, fmt.Errorf("%w: PolicyName must not be empty", ErrInvalidParameter)
	}

	b.mu.Lock("UpdateCIMDPolicy")
	defer b.mu.Unlock()

	p, err := b.cimdPolicyLocked(userPoolID, policyID)
	if err != nil {
		return CIMDPolicyView{}, err
	}

	if cErr := b.cimdClientLocked(userPoolID, clientID); cErr != nil {
		return CIMDPolicyView{}, cErr
	}

	p.ClientID = clientID
	p.URLPatterns = slices.Clone(patterns)

	if name != nil {
		p.PolicyName = *name
	}

	if cacheDuration != nil {
		p.CacheDuration = *cacheDuration
	}

	p.LastModifiedAt = time.Now().UTC()

	return b.cimdViewLocked(p), nil
}

// DeleteCIMDPolicy deletes a CIMD policy.
func (b *InMemoryBackend) DeleteCIMDPolicy(userPoolID, policyID string) error {
	b.mu.Lock("DeleteCIMDPolicy")
	defer b.mu.Unlock()

	if _, err := b.cimdPolicyLocked(userPoolID, policyID); err != nil {
		return err
	}

	b.cimdPolicies.Delete(cimdPolicyKey(userPoolID, policyID))
	b.dropClientMetadataURLs(userPoolID, policyID)

	return nil
}

// ListCIMDPolicies lists the CIMD policies of a user pool.
func (b *InMemoryBackend) ListCIMDPolicies(
	userPoolID string,
	limit int,
	nextToken string,
) ([]CIMDPolicyView, string, error) {
	b.mu.RLock("ListCIMDPolicies")
	defer b.mu.RUnlock()

	if _, ok := b.pools.Get(userPoolID); !ok {
		return nil, "", fmt.Errorf("%w: pool %q not found", ErrUserPoolNotFound, userPoolID)
	}

	all := slices.Clone(b.cimdPoliciesByPool.Get(userPoolID))
	sort.Slice(all, func(i, j int) bool { return all[i].PolicyID < all[j].PolicyID })

	pg := page.New(all, nextToken, limit, cognitoMaxResultsCap)
	out := make([]CIMDPolicyView, len(pg.Data))

	for i, p := range pg.Data {
		out[i] = b.cimdViewLocked(p)
	}

	return out, pg.Next, nil
}

// deletePoolSessionStateLocked drops the CIMD policies, session configs and sessions of a pool.
func (b *InMemoryBackend) deletePoolSessionStateLocked(poolID string) {
	for _, p := range slices.Clone(b.cimdPoliciesByPool.Get(poolID)) {
		b.cimdPolicies.Delete(cimdPolicyKey(poolID, p.PolicyID))
		b.dropClientMetadataURLs(poolID, p.PolicyID)
	}

	b.userPoolSessionConfigs.Delete(poolID)

	for _, c := range b.clientSessionConfigs.All() {
		if c.UserPoolID == poolID {
			b.clientSessionConfigs.Delete(c.ClientID)
		}
	}

	for _, s := range slices.Clone(b.tokenSessionsByPool.Get(poolID)) {
		b.tokenSessions.Delete(s.SessionID)
	}
}

func (b *InMemoryBackend) dropClientMetadataURLs(poolID, policyID string) {
	for _, v := range b.clientMetadataURLs.All() {
		if v.UserPoolID == poolID && v.PolicyID == policyID {
			b.clientMetadataURLs.Delete(clientMetadataURLKey(v))
		}
	}
}
