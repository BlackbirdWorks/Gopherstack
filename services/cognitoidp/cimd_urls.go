package cognitoidp

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/httpclient"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	"github.com/blackbirdworks/gopherstack/pkgs/page"
)

const (
	cimdActionRefresh    = "REFRESH"
	cimdActionInvalidate = "INVALIDATE"
	cimdFetchTimeout     = 5 * time.Second
	cimdMaxDocumentBytes = 64 << 10
	cimdDefaultCacheSecs = 86400
)

// CIMDFetcher retrieves a client metadata document.
type CIMDFetcher func(ctx context.Context, rawURL string) ([]byte, error)

// ClientMetadataURL is a cached client metadata document of a CIMD policy.
type ClientMetadataURL struct {
	CachedAt   time.Time `json:"cachedAt"`
	ExpiresAt  time.Time `json:"expiresAt"`
	UserPoolID string    `json:"userPoolId"`
	PolicyID   string    `json:"policyId"`
	URL        string    `json:"url"`
	Document   string    `json:"document"`
}

func clientMetadataURLKey(v *ClientMetadataURL) string {
	return cimdPolicyKey(v.UserPoolID, v.PolicyID) + ":" + v.URL
}

var cimdHTTPClient = httpclient.New(cimdFetchTimeout) //nolint:gochecknoglobals // one pooled client per service package

func defaultCIMDFetch(ctx context.Context, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Accept", "application/json")

	client := *cimdHTTPClient
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: status %d", errCIMDFetch, resp.StatusCode)
	}

	return io.ReadAll(io.LimitReader(resp.Body, cimdMaxDocumentBytes))
}

var errCIMDFetch = errors.New("client metadata document fetch failed")

// SetCIMDFetcher overrides how client metadata documents are retrieved.
func (b *InMemoryBackend) SetCIMDFetcher(f CIMDFetcher) { b.cimdFetcher.Store(&f) }

func (b *InMemoryBackend) fetcher() CIMDFetcher {
	if f := b.cimdFetcher.Load(); f != nil && *f != nil {
		return *f
	}

	return defaultCIMDFetch
}

func cimdURLMatches(patterns []string, rawURL string) bool {
	for _, p := range patterns {
		if ok, _ := path.Match(
			p,
			rawURL,
		); ok ||
			strings.HasSuffix(p, "*") && strings.HasPrefix(rawURL, strings.TrimSuffix(p, "*")) {
			return true
		}
	}

	return false
}

func validateCIMDDocument(rawURL string, doc []byte) error {
	var m map[string]any
	if err := json.Unmarshal(doc, &m, jsonx.V1()); err != nil {
		return fmt.Errorf("%w: the client metadata document is not a JSON object", ErrInvalidParameter)
	}

	if id, _ := m["client_id"].(string); id != rawURL {
		return fmt.Errorf("%w: the client_id of the client metadata document must equal its URL", ErrInvalidParameter)
	}

	return nil
}

func validateCIMDURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return fmt.Errorf("%w: URL %q must be an HTTPS URL", ErrInvalidParameter, raw)
	}

	return nil
}

// UpdateClientMetadataURLState refreshes or invalidates the cached client metadata document of a URL.
func (b *InMemoryBackend) UpdateClientMetadataURLState(
	ctx context.Context,
	userPoolID, policyID, rawURL, action string,
) error {
	if action != cimdActionRefresh && action != cimdActionInvalidate {
		return fmt.Errorf("%w: Action must be REFRESH or INVALIDATE", ErrInvalidParameter)
	}

	if err := validateCIMDURL(rawURL); err != nil {
		return err
	}

	b.mu.RLock("UpdateClientMetadataURLState")
	p, err := b.cimdPolicyLocked(userPoolID, policyID)

	var patterns []string

	var ttl time.Duration

	if err == nil {
		patterns, ttl = slices.Clone(p.URLPatterns), cimdTTL(p)
	}

	b.mu.RUnlock()

	if err != nil {
		return err
	}

	if !cimdURLMatches(patterns, rawURL) {
		return fmt.Errorf("%w: URL %q does not match a URL pattern of the policy", ErrInvalidParameter, rawURL)
	}

	if action == cimdActionInvalidate {
		return b.invalidateClientMetadataURL(userPoolID, policyID, rawURL)
	}

	doc, ferr := b.fetcher()(ctx, rawURL)
	if ferr != nil {
		return fmt.Errorf("%w: could not retrieve the client metadata document: %w", ErrInvalidParameter, ferr)
	}

	if vErr := validateCIMDDocument(rawURL, doc); vErr != nil {
		return vErr
	}

	return b.storeClientMetadataURL(userPoolID, policyID, rawURL, doc, ttl)
}

func cimdTTL(p *CIMDPolicy) time.Duration {
	if p.CacheDuration > 0 {
		return time.Duration(p.CacheDuration) * time.Second
	}

	return cimdDefaultCacheSecs * time.Second
}

func (b *InMemoryBackend) storeClientMetadataURL(poolID, policyID, rawURL string, doc []byte, ttl time.Duration) error {
	b.mu.Lock("UpdateClientMetadataURLState")
	defer b.mu.Unlock()

	if _, err := b.cimdPolicyLocked(poolID, policyID); err != nil {
		return err
	}

	now := time.Now().UTC()
	b.clientMetadataURLs.Put(&ClientMetadataURL{
		UserPoolID: poolID, PolicyID: policyID, URL: rawURL, Document: string(doc),
		CachedAt: now, ExpiresAt: now.Add(ttl),
	})

	return nil
}

func (b *InMemoryBackend) invalidateClientMetadataURL(poolID, policyID, rawURL string) error {
	b.mu.Lock("UpdateClientMetadataURLState")
	defer b.mu.Unlock()

	key := cimdPolicyKey(poolID, policyID) + ":" + rawURL
	if _, ok := b.clientMetadataURLs.Get(key); !ok {
		return fmt.Errorf("%w: URL %q is not cached for policy %q", ErrCIMDPolicyNotFound, rawURL, policyID)
	}

	b.clientMetadataURLs.Delete(key)

	return nil
}

// ListClientMetadataURLs lists the cached, unexpired client metadata document URLs of a CIMD policy.
func (b *InMemoryBackend) ListClientMetadataURLs(
	userPoolID, policyID string, limit int, nextToken string,
) ([]ClientMetadataURL, string, error) {
	b.mu.RLock("ListClientMetadataURLs")
	defer b.mu.RUnlock()

	if _, err := b.cimdPolicyLocked(userPoolID, policyID); err != nil {
		return nil, "", err
	}

	now := time.Now()
	all := make([]ClientMetadataURL, 0)

	for _, v := range b.clientMetadataURLs.All() {
		if v.UserPoolID == userPoolID && v.PolicyID == policyID && v.ExpiresAt.After(now) {
			all = append(all, *v)
		}
	}

	slices.SortFunc(all, func(a, c ClientMetadataURL) int { return strings.Compare(a.URL, c.URL) })

	pg := page.New(all, nextToken, limit, cognitoMaxResultsCap)

	return pg.Data, pg.Next, nil
}
