package signin

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json/v2"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

const (
	grantTokenExchange   = "urn:ietf:params:oauth:grant-type:token-exchange" //nolint:gosec // G101: OAuth URN
	grantJWTBearer       = "urn:ietf:params:oauth:grant-type:jwt-bearer"     //nolint:gosec // G101: OAuth URN
	tokenTypeJWT         = "urn:ietf:params:oauth:token-type:jwt"            //nolint:gosec // G101: OAuth URN
	tokenTypeAccessToken = "urn:ietf:params:oauth:token-type:access_token"   //nolint:gosec // G101: OAuth URN

	bearerDefaultTTL = 12 * time.Hour
	bearerMinSeconds = 300
	bearerMaxSeconds = 43200
	exchangeMaxTTL   = time.Hour

	oauthInvalidGrant     = "invalid_grant"
	oauthInvalidTarget    = "invalid_target"
	oauthInvalidScope     = "invalid_scope"
	oauthInvalidClient    = "invalid_client"
	oauthUnsupportedGrant = "unsupported_grant_type"
	oauthInvalidReq       = "invalid_request"
)

var (
	servicePrincipalPattern = regexp.MustCompile(`^[a-z0-9-]+(\.[a-z0-9-]+)*\.amazonaws\.com(\.cn)?$`)
	policyArnPattern        = regexp.MustCompile(`^arn:aws[a-z-]*:iam::(\d{12}|aws):policy/.+$`)
)

// BearerResult is the CreateBearerToken result.
type BearerResult struct {
	AccessToken string
	ExpiresIn   int32
}

// ExchangeRequest is the CreateOAuth2TokenWithTokenExchange body.
type ExchangeRequest struct {
	GrantType        string
	Assertion        string
	ClientID         string
	Resource         string
	Scope            string
	SubjectToken     string
	SubjectTokenType string
}

// ExchangeResult is the CreateOAuth2TokenWithTokenExchange result.
type ExchangeResult struct {
	AccessToken     string
	IssuedTokenType string
	Resource        string
	Scope           string
	ExpiresIn       int32
}

func oauthValidation(code, msg string) error {
	return &signinError{kind: ErrValidation, msg: msg, oauth: code}
}

// CreateBearerToken issues a bearer token for the caller's identity, scoped to an AWS service.
func (b *InMemoryBackend) CreateBearerToken(
	ctx context.Context, grantType, resource string, durationSeconds *int32,
) (*BearerResult, error) {
	if grantType != grantClientCredentials {
		return nil, validation("grant_type must be client_credentials")
	}

	if !servicePrincipalPattern.MatchString(resource) {
		return nil, validation("resource must be an AWS service principal such as ecr.amazonaws.com")
	}

	ttl := bearerDefaultTTL

	if durationSeconds != nil {
		if *durationSeconds < bearerMinSeconds || *durationSeconds > bearerMaxSeconds {
			return nil, validation("duration must be between 300 and 43200 seconds")
		}

		ttl = time.Duration(*durationSeconds) * time.Second
	}

	c := b.callerOf(ctx)
	if c.anon {
		return nil, accessDenied(oauthInsufficientPerms, statusForbidden, "anonymous callers cannot request tokens")
	}

	b.mu.Lock("CreateBearerToken")
	defer b.mu.Unlock()

	b.sweepLocked()

	tok := b.issueAccessTokenLocked(c, resource, ttl)

	return &BearerResult{AccessToken: tok, ExpiresIn: int32(ttl / time.Second)}, nil
}

// verifiedClaims checks the JWT signature and returns its claims.
func (b *InMemoryBackend) verifiedClaims(tok string) (map[string]any, bool) {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 { //nolint:mnd // header.payload.signature
		return nil, false
	}

	if subtle.ConstantTimeCompare([]byte(b.sign(parts[0]+"."+parts[1])), []byte(parts[2])) != 1 {
		return nil, false
	}

	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, false
	}

	var claims map[string]any
	if json.Unmarshal(raw, &claims, jsonx.V1()) != nil {
		return nil, false
	}

	return claims, true
}

// liveTokenLocked resolves a signed token to its active access-token session.
func (b *InMemoryBackend) liveTokenLocked(tok string) (*AccessToken, map[string]any, error) {
	claims, ok := b.verifiedClaims(tok)
	if !ok {
		return nil, nil, oauthValidation(oauthInvalidGrant, "the token was not issued by this service")
	}

	jti, _ := claims["jti"].(string)

	t, found := b.accessTokens.Get(jti)
	if !found || t.Revoked || !b.now().Before(t.ExpiresAt) {
		return nil, nil, oauthValidation(oauthInvalidGrant, "the token is expired or revoked")
	}

	return t, claims, nil
}

// CreateOAuth2TokenWithTokenExchange exchanges a token issued by this service for an access token scoped to a resource.
func (b *InMemoryBackend) CreateOAuth2TokenWithTokenExchange(req ExchangeRequest) (*ExchangeResult, error) {
	b.mu.Lock("CreateOAuth2TokenWithTokenExchange")
	defer b.mu.Unlock()

	b.sweepLocked()

	switch req.GrantType {
	case grantTokenExchange:
		return b.tokenExchangeLocked(req)
	case grantJWTBearer:
		return b.jwtBearerLocked(req)
	case "":
		return nil, oauthValidation(oauthInvalidReq, "grant_type is required")
	}

	return nil, oauthValidation(oauthUnsupportedGrant, "grant_type must be token-exchange or jwt-bearer")
}

func (b *InMemoryBackend) exchangeTTLLocked(subject *AccessToken) time.Duration {
	return min(subject.ExpiresAt.Sub(b.now()), exchangeMaxTTL)
}

func subjectCaller(t *AccessToken, region string) caller {
	return caller{account: t.Account, region: region, arn: t.Subject, userID: t.UserID}
}

func (b *InMemoryBackend) tokenExchangeLocked(req ExchangeRequest) (*ExchangeResult, error) {
	if req.SubjectToken == "" || req.SubjectTokenType == "" || req.Resource == "" {
		return nil, oauthValidation(oauthInvalidReq, "subject_token, subject_token_type and resource are required")
	}

	if req.SubjectTokenType != tokenTypeJWT {
		return nil, oauthValidation(oauthInvalidReq, "subject_token_type must be "+tokenTypeJWT)
	}

	if !servicePrincipalPattern.MatchString(req.Resource) {
		return nil, oauthValidation(oauthInvalidTarget, "resource must be an AWS service principal")
	}

	subject, _, err := b.liveTokenLocked(req.SubjectToken)
	if err != nil {
		return nil, err
	}

	ttl := b.exchangeTTLLocked(subject)
	tok := b.issueAccessTokenLocked(subjectCaller(subject, b.region), req.Resource, ttl)

	return &ExchangeResult{
		AccessToken:     tok,
		IssuedTokenType: tokenTypeAccessToken,
		ExpiresIn:       int32(ttl / time.Second), //nolint:gosec // <= 3600
	}, nil
}

func validResourceURI(raw string) bool {
	u, err := url.Parse(raw)

	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != ""
}

func (b *InMemoryBackend) jwtBearerLocked(req ExchangeRequest) (*ExchangeResult, error) {
	if req.Assertion == "" {
		return nil, oauthValidation(oauthInvalidReq, "assertion is required")
	}

	subject, claims, err := b.liveTokenLocked(req.Assertion)
	if err != nil {
		return nil, err
	}

	if cid, has := claims["client_id"].(string); has && req.ClientID != "" && cid != req.ClientID {
		return nil, oauthValidation(oauthInvalidClient, "client_id does not match the assertion")
	}

	resource, err := bearerResource(req, claims)
	if err != nil {
		return nil, err
	}

	scope, err := bearerScope(req, claims)
	if err != nil {
		return nil, err
	}

	ttl := b.exchangeTTLLocked(subject)
	tok := b.issueAccessTokenLocked(subjectCaller(subject, b.region), resource, ttl)

	return &ExchangeResult{
		AccessToken: tok,
		Resource:    resource,
		Scope:       scope,
		ExpiresIn:   int32(ttl / time.Second), //nolint:gosec // <= 3600
	}, nil
}

func bearerResource(req ExchangeRequest, claims map[string]any) (string, error) {
	claim, _ := claims["resource"].(string)

	resource := req.Resource
	if resource == "" {
		resource = claim
	}

	switch {
	case resource == "":
		return "", oauthValidation(oauthInvalidTarget, "resource is required when the assertion has no resource claim")
	case claim != "" && req.Resource != "" && claim != req.Resource:
		return "", oauthValidation(oauthInvalidTarget, "resource does not match the assertion")
	case !validResourceURI(resource):
		return "", oauthValidation(oauthInvalidTarget, "resource must be a URI")
	}

	return resource, nil
}

func bearerScope(req ExchangeRequest, claims map[string]any) (string, error) {
	claim, _ := claims["scope"].(string)

	if req.Scope != "" && claim != "" && req.Scope != claim {
		return "", oauthValidation(oauthInvalidScope, "scope does not match the assertion")
	}

	scope := req.Scope
	if scope == "" {
		scope = claim
	}

	for p := range strings.FieldsSeq(scope) {
		if !policyArnPattern.MatchString(p) {
			return "", oauthValidation(oauthInvalidScope, "scope must list IAM managed policy ARNs")
		}
	}

	return scope, nil
}
