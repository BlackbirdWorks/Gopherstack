package cognitoidp

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json/v2"
	"encoding/pem"
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

// rsaKeyBits is the size of the RSA key generated for JWT signing.
const rsaKeyBits = 2048

// keyIDLen is the byte length of the random key ID.
const keyIDLen = 8

// refreshTokenLen is the byte length of the random refresh token.
const refreshTokenLen = 32

// confirmCodeLen is the length of the random confirmation code generated on SignUp.
const confirmCodeLen = 6

// tokenExpirySeconds is the lifetime in seconds for ID and access tokens.
const tokenExpirySeconds = 3600

// signingCertValidityYears is the validity window of the generated signing certificate.
const signingCertValidityYears = 10

// tokenIssuer generates and signs JWTs for a user pool.
type tokenIssuer struct {
	certErr    error
	privateKey *rsa.PrivateKey
	keyID      string
	issuerURL  string
	certPEM    string
	certOnce   sync.Once
}

// newTokenIssuer generates a stable RSA-2048 keypair for this user pool.
func newTokenIssuer(issuerURL string) (*tokenIssuer, error) {
	privateKey, err := rsa.GenerateKey(rand.Reader, rsaKeyBits)
	if err != nil {
		return nil, fmt.Errorf("generating RSA key: %w", err)
	}

	kidBytes := make([]byte, keyIDLen)
	if _, err = rand.Read(kidBytes); err != nil {
		return nil, fmt.Errorf("generating key ID: %w", err)
	}

	return &tokenIssuer{
		privateKey: privateKey,
		keyID:      base64.RawURLEncoding.EncodeToString(kidBytes),
		issuerURL:  issuerURL,
	}, nil
}

// newTokenIssuerFromKey reconstructs a tokenIssuer from an existing key, keyID and issuerURL.
// This is used to restore persisted user pool state.
func newTokenIssuerFromKey(privateKey *rsa.PrivateKey, keyID, issuerURL string) *tokenIssuer {
	return &tokenIssuer{
		privateKey: privateKey,
		keyID:      keyID,
		issuerURL:  issuerURL,
	}
}

type JWKSResponse struct {
	Keys []JWK `json:"keys,omitempty"`
}

// JWK represents a JSON Web Key.
type JWK struct {
	Kty string `json:"kty,omitempty"`
	N   string `json:"n,omitempty"`
	E   string `json:"e,omitempty"`
	Kid string `json:"kid,omitempty"`
	Use string `json:"use,omitempty"`
	Alg string `json:"alg,omitempty"`
}

// PublicKeyForKID returns the RSA public key if kid matches this issuer's key ID.
func (t *tokenIssuer) PublicKeyForKID(kid string) (*rsa.PublicKey, bool) {
	if t.keyID != kid {
		return nil, false
	}

	return &t.privateKey.PublicKey, true
}

// JWKS returns the JSON Web Key Set for this token issuer.
func (t *tokenIssuer) JWKS() JWKSResponse {
	pub := &t.privateKey.PublicKey
	n := base64.RawURLEncoding.EncodeToString(pub.N.Bytes())
	eBytes := big.NewInt(int64(pub.E)).Bytes()
	e := base64.RawURLEncoding.EncodeToString(eBytes)

	return JWKSResponse{
		Keys: []JWK{{
			Kty: "RSA",
			N:   n,
			E:   e,
			Kid: t.keyID,
			Use: "sig",
			Alg: algRS256,
		}},
	}
}

// SigningCertificatePEM returns a deterministic, PEM-encoded, self-signed X.509
// certificate that wraps this issuer's RSA public key. AWS Cognito returns such a
// certificate from GetSigningCertificate for clients that validate JWT signatures
// against an X.509 chain rather than the JWKS endpoint.
//
// The certificate is generated once and cached, so repeated calls for the same pool
// return the identical PEM. The template fields (serial number, validity window) are
// derived deterministically from the issuer key ID so the result is stable for the
// pool's lifetime and across snapshot restore (which preserves the RSA key + key ID).
func (t *tokenIssuer) SigningCertificatePEM() (string, error) {
	t.certOnce.Do(func() {
		t.certPEM, t.certErr = t.buildSigningCertificate()
	})

	return t.certPEM, t.certErr
}

func (t *tokenIssuer) buildSigningCertificate() (string, error) {
	// Derive a deterministic serial number from the key ID so the certificate is
	// stable for a given pool.
	digest := sha256.Sum256([]byte(t.keyID + "|" + t.issuerURL))
	serial := new(big.Int).SetBytes(digest[:])

	// Use a fixed validity window so the certificate bytes do not change between calls.
	notBefore := time.Date(2020, time.January, 1, 0, 0, 0, 0, time.UTC)
	notAfter := notBefore.AddDate(signingCertValidityYears, 0, 0)

	template := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   t.issuerURL,
			Organization: []string{"gopherstack-cognito-idp"},
		},
		NotBefore:             notBefore,
		NotAfter:              notAfter,
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageAny},
		BasicConstraintsValid: true,
		IsCA:                  true,
	}

	der, err := x509.CreateCertificate(rand.Reader, template, template, &t.privateKey.PublicKey, t.privateKey)
	if err != nil {
		return "", fmt.Errorf("creating signing certificate: %w", err)
	}

	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})

	return string(pemBytes), nil
}

// TokenResult contains the three tokens returned on successful authentication.
type TokenResult struct {
	IDToken      string `json:"idToken,omitempty"`
	AccessToken  string `json:"accessToken,omitempty"`
	RefreshToken string `json:"refreshToken,omitempty"`
	ExpiresIn    int32  `json:"expiresIn,omitempty"`
}

// TokenParams holds the inputs for token issuance.
type TokenParams struct {
	Overrides             *preTokenOverride `json:"-"`
	Actor                 map[string]any    `json:"-"`
	Attributes            map[string]string `json:"attributes,omitempty"`
	ClaimsToAddOrOverride map[string]string `json:"claimsToAddOrOverride,omitempty"`
	ClientID              string            `json:"clientID,omitempty"`
	Nonce                 string            `json:"nonce,omitempty"`
	OriginJTI             string            `json:"originJti,omitempty"`
	PreferredRole         string            `json:"preferredRole,omitempty"`
	Username              string            `json:"username,omitempty"`
	UserSub               string            `json:"userSub,omitempty"`
	Scopes                []string          `json:"scopes,omitempty"`
	Groups                []string          `json:"groups,omitempty"`
	ClaimsToSuppress      []string          `json:"claimsToSuppress,omitempty"`
	Roles                 []string          `json:"roles,omitempty"`
	Audiences             []string          `json:"-"`
	AuthTime              int64             `json:"authTime,omitempty"`
	// AuthSeq is a monotonic per-mint sequence number (InMemoryBackend.tokenSeq),
	// distinct from AuthTime: AuthTime is real-AWS-shaped (JWT NumericDate,
	// whole seconds) and cannot distinguish a token minted just before vs.
	// just after a same-second GlobalSignOut. AuthSeq can, with no clock
	// dependency at all -- see claimAuthSeq's doc comment.
	AuthSeq           int64         `json:"authSeq,omitempty"`
	AccessTokenExpiry time.Duration `json:"accessTokenExpiry,omitempty"`
	IDTokenExpiry     time.Duration `json:"idTokenExpiry,omitempty"`
}

// JWT/Cognito claim names, factored into constants so the id-token map, the
// access-token map, and protectedTokenClaims below all reference the same
// literal exactly once (avoids triplicated "sub"/"iss"/... string literals).
const (
	claimSub             = "sub"
	claimAud             = "aud"
	claimIss             = "iss"
	claimExp             = "exp"
	claimIat             = "iat"
	claimAuthTime        = "auth_time"
	claimTokenUse        = "token_use"
	claimCognitoUsername = "cognito:username"
	claimCognitoGroups   = "cognito:groups"
	claimJTI             = "jti"
	claimNonce           = "nonce"
	claimEventID         = "event_id"
	claimScope           = "scope"
	claimClientID        = "client_id"
	claimUsername        = "username"
	claimOriginJTI       = "origin_jti"
	// claimAuthSeq is a gopherstack-private claim (not part of real Cognito's
	// token shape) used only by findUserByAccessTokenLocked's GlobalSignOut
	// check -- see TokenParams.AuthSeq's doc comment. Real clients never
	// inspect token claims (they pass tokens back opaquely), so an extra
	// private claim is invisible to real-world usage.
	claimAuthSeq   = "gs_auth_seq"
	tokenUseID     = "id"
	tokenUseAccess = "access"
)

// protectedTokenClaims lists claim names a PreTokenGeneration trigger's
// claimsOverrideDetails cannot add, override, or suppress because they are
// structural to the JWT or to how gopherstack itself validates tokens (e.g.
// ParseAccessToken's token_use check). AWS Cognito documents an equivalent
// protected-claim list and silently ignores attempts to touch them.
var protectedTokenClaims = map[string]struct{}{ //nolint:gochecknoglobals // static lookup table
	claimSub:             {},
	claimAud:             {},
	claimIss:             {},
	claimExp:             {},
	claimIat:             {},
	claimAuthTime:        {},
	claimAuthSeq:         {},
	claimTokenUse:        {},
	claimCognitoUsername: {},
	claimCognitoGroups:   {},
	claimJTI:             {},
	claimNonce:           {},
	claimEventID:         {},
	claimScope:           {},
	claimClientID:        {},
	claimUsername:        {},
	claimOriginJTI:       {},
	"identities":         {},
	"device_key":         {},
	"version":            {},
	"acr":                {},
	"amr":                {},
	"at_hash":            {},
	"azp":                {},
	"nbf":                {},
}

// applyClaimsOverride merges addOrOverride into claims and deletes claims named in
// suppress, skipping any protectedTokenClaims entry either list names.
func applyClaimsOverride(claims jwt.MapClaims, addOrOverride map[string]string, suppress []string) {
	for k, v := range addOrOverride {
		if _, protected := protectedTokenClaims[k]; protected {
			continue
		}

		claims[k] = v
	}

	for _, k := range suppress {
		if _, protected := protectedTokenClaims[k]; protected {
			continue
		}

		delete(claims, k)
	}
}

// defaultAccessScope is the default scope on access tokens when the client has no configured scopes.
const defaultAccessScope = "aws.cognito.signin.user.admin"

// resolveTokenExpiries computes the ID and access token lifetimes, honoring
// any per-client overrides in TokenParams and falling back to the default
// token expiry otherwise.
func resolveTokenExpiries(p TokenParams) (time.Duration, time.Duration) {
	defaultExpiry := time.Duration(tokenExpirySeconds) * time.Second

	accessExpiry := defaultExpiry
	if p.AccessTokenExpiry > 0 {
		accessExpiry = p.AccessTokenExpiry
	}

	idExpiry := defaultExpiry
	if p.IDTokenExpiry > 0 {
		idExpiry = p.IDTokenExpiry
	}

	return idExpiry, accessExpiry
}

// idClaimValue types the attributes real Cognito emits as non-strings in ID tokens.
func idClaimValue(attr, val string) any {
	switch attr {
	case attrEmailVerified, attrPhoneVerified:
		return val == "true"
	case attrUpdatedAt:
		if n, err := strconv.ParseInt(val, 10, 64); err == nil {
			return n
		}
	}

	return val
}

// signIDToken builds and signs the ID token claims for p.
func (t *tokenIssuer) signIDToken(p TokenParams, now time.Time, idExpiry time.Duration) (string, error) {
	idClaims := jwt.MapClaims{
		claimSub:             p.UserSub,
		claimIss:             t.issuerURL,
		claimAud:             p.ClientID,
		claimTokenUse:        tokenUseID,
		claimCognitoUsername: p.Username,
		claimIat:             now.Unix(),
		claimExp:             now.Add(idExpiry).Unix(),
		claimAuthTime:        p.AuthTime,
	}
	if len(p.Groups) > 0 {
		idClaims[claimCognitoGroups] = p.Groups
	}

	p.applyExchange(idClaims)

	if len(p.Roles) > 0 {
		idClaims[claimCognitoRoles] = p.Roles
	}

	if p.PreferredRole != "" {
		idClaims[claimPreferredRole] = p.PreferredRole
	}

	if p.Nonce != "" {
		idClaims[claimNonce] = p.Nonce
	}

	// Include standard user attributes in the ID token (email, phone_number, name, etc.)
	standardAttrs := []string{
		attrEmail, attrEmailVerified, "phone_number", attrPhoneVerified,
		"name", attrGivenName, attrFamilyName, "middle_name", "nickname",
		"preferred_username", "website", "zoneinfo", "locale", "birthdate",
		"gender", "address", attrUpdatedAt,
	}
	for _, attr := range standardAttrs {
		if val, ok := p.Attributes[attr]; ok {
			idClaims[attr] = idClaimValue(attr, val)
		}
	}

	for attr, val := range p.Attributes {
		if strings.HasPrefix(attr, "custom:") {
			idClaims[attr] = val
		}
	}

	if raw := p.Attributes[attrIdentities]; raw != "" {
		var identities []any
		if json.Unmarshal([]byte(raw), &identities, jsonx.V1()) == nil {
			idClaims[attrIdentities] = identities
		}
	}

	idClaims[claimJTI] = uuid.NewString()
	idClaims[claimEventID] = uuid.NewString()

	applyClaimsOverride(idClaims, p.ClaimsToAddOrOverride, p.ClaimsToSuppress)
	p.Overrides.applyID(idClaims)

	idToken := jwt.NewWithClaims(jwt.SigningMethodRS256, idClaims)
	idToken.Header["kid"] = t.keyID

	idTokenString, err := idToken.SignedString(t.privateKey)
	if err != nil {
		return "", fmt.Errorf("signing ID token: %w", err)
	}

	return idTokenString, nil
}

// resolveAccessScope dedupes and sorts the requested scopes, joining them into
// the space-separated scope string, or defaultAccessScope if none are given.
func resolveAccessScope(scopes []string) string {
	if len(scopes) == 0 {
		return defaultAccessScope
	}

	deduped := make([]string, 0, len(scopes))
	seen := make(map[string]struct{}, len(scopes))

	for _, s := range scopes {
		if s == "" {
			continue
		}

		if _, dup := seen[s]; dup {
			continue
		}

		seen[s] = struct{}{}
		deduped = append(deduped, s)
	}

	if len(deduped) == 0 {
		return defaultAccessScope
	}

	sort.Strings(deduped)

	return strings.Join(deduped, " ")
}

// signAccessToken builds and signs the access token claims for p.
func (t *tokenIssuer) signAccessToken(
	p TokenParams, now time.Time, accessExpiry time.Duration, scope string,
) (string, error) {
	accessClaims := jwt.MapClaims{
		claimSub:      p.UserSub,
		claimIss:      t.issuerURL,
		claimClientID: p.ClientID,
		claimTokenUse: tokenUseAccess,
		claimUsername: p.Username,
		claimScope:    scope,
		claimIat:      now.Unix(),
		claimExp:      now.Add(accessExpiry).Unix(),
		claimAuthTime: p.AuthTime,
		claimAuthSeq:  p.AuthSeq,
		claimJTI:      uuid.NewString(),
		claimEventID:  uuid.NewString(),
		claimVersion:  clientCredentialsTokenVersion,
	}
	if len(p.Groups) > 0 {
		accessClaims[claimCognitoGroups] = p.Groups
	}

	p.applyExchange(accessClaims)

	if p.OriginJTI != "" {
		accessClaims[claimOriginJTI] = p.OriginJTI
	}

	applyClaimsOverride(accessClaims, p.ClaimsToAddOrOverride, p.ClaimsToSuppress)
	p.Overrides.applyAccess(accessClaims)

	if scope == "" {
		delete(accessClaims, claimScope)
	}

	accessToken := jwt.NewWithClaims(jwt.SigningMethodRS256, accessClaims)
	accessToken.Header["kid"] = t.keyID

	accessTokenString, err := accessToken.SignedString(t.privateKey)
	if err != nil {
		return "", fmt.Errorf("signing access token: %w", err)
	}

	return accessTokenString, nil
}

// generateRefreshToken returns a new random refresh token string.
func generateRefreshToken() (string, error) {
	refreshBytes := make([]byte, refreshTokenLen)
	if _, err := rand.Read(refreshBytes); err != nil {
		return "", fmt.Errorf("generating refresh token: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(refreshBytes), nil
}

// Issue generates ID, Access, and Refresh tokens for the given user.
func (t *tokenIssuer) Issue(p TokenParams) (*TokenResult, error) {
	now := time.Now()
	if p.AuthTime == 0 {
		p.AuthTime = now.Unix()
	}

	idExpiry, accessExpiry := resolveTokenExpiries(p)

	idTokenString, err := t.signIDToken(p, now, idExpiry)
	if err != nil {
		return nil, err
	}

	scope := p.Overrides.accessScope(resolveAccessScope(p.Scopes))

	accessTokenString, err := t.signAccessToken(p, now, accessExpiry, scope)
	if err != nil {
		return nil, err
	}

	refreshTokenString, err := generateRefreshToken()
	if err != nil {
		return nil, err
	}

	return &TokenResult{
		IDToken:      idTokenString,
		AccessToken:  accessTokenString,
		RefreshToken: refreshTokenString,
		ExpiresIn:    int32(accessExpiry.Seconds()),
	}, nil
}

// ParseAccessToken validates and parses an access token, returning its claims.
func (t *tokenIssuer) ParseAccessToken(tokenString string) (jwt.MapClaims, error) {
	return t.parseToken(tokenString, tokenUseAccess)
}

// parseToken validates a signed token and requires its token_use claim to equal use.
// AWS Cognito stamps every token with "access" or "id"; operations that take one kind
// must reject the other.
func (t *tokenIssuer) parseToken(tokenString, use string) (jwt.MapClaims, error) {
	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodRSA); !ok {
			return nil, fmt.Errorf("%w: unexpected signing method", ErrInvalidToken)
		}

		return &t.privateKey.PublicKey, nil
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidToken, err)
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok || !token.Valid {
		return nil, fmt.Errorf("%w: token claims are not valid", ErrInvalidToken)
	}

	if tu, _ := claims[claimTokenUse].(string); tu != use {
		return nil, fmt.Errorf("%w: token is not an %s token", ErrInvalidToken, use)
	}

	return claims, nil
}

// jwksResponseJSON serializes JWKSResponse as JSON bytes.
func jwksResponseJSON(r JWKSResponse) ([]byte, error) {
	return json.Marshal(r, jsonx.V1())
}

const claimAct = "act"

func (p TokenParams) applyExchange(claims jwt.MapClaims) {
	if p.Actor != nil {
		claims[claimAct] = p.Actor
	}

	if len(p.Audiences) > 0 {
		claims[claimAud] = p.Audiences
	}
}
