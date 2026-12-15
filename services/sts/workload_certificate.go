package sts

import (
	"context"
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json/v2"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

const (
	csrMaxLen              = 32768
	certMinSeconds         = 3600
	certMaxSeconds         = 43200
	certBackdate           = 5 * time.Minute
	bundleRefreshHint      = 300
	minRSABits             = 2048
	maxRSABits             = 4096
	signerStatusInTransit  = "IN_TRANSITION"
	signerStatusValidating = "VALIDATING"
)

// ErrWorkloadCANotFound is returned by a CertificateIssuer when the signer's CA is absent from the region.
var ErrWorkloadCANotFound = errors.New("certificate authority not found in region")

// GetCertificateInput carries GetCertificate's parameters and the calling session.
type GetCertificateInput struct {
	CallerSession      *SessionInfo
	MaxDurationSeconds *int32
	CSR                string
	Region             string
}

func parseWorkloadCSR(csrPEM string) error {
	if csrPEM == "" || len(csrPEM) > csrMaxLen {
		return fmt.Errorf("%w: the CSR must be 1 to %d characters", ErrMalformedCertificateSigningRequest, csrMaxLen)
	}

	block, _ := pem.Decode([]byte(csrPEM))
	if block == nil {
		return fmt.Errorf("%w: the CSR is not PEM", ErrMalformedCertificateSigningRequest)
	}

	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil {
		return fmt.Errorf("%w: the CSR cannot be parsed", ErrMalformedCertificateSigningRequest)
	}

	if err = csr.CheckSignature(); err != nil {
		return fmt.Errorf("%w: the CSR signature does not verify", ErrMalformedCertificateSigningRequest)
	}

	switch k := csr.PublicKey.(type) {
	case *rsa.PublicKey:
		if k.N.BitLen() < minRSABits || k.N.BitLen() > maxRSABits {
			return fmt.Errorf(
				"%w: RSA keys must be %d to %d bits", ErrMalformedCertificateSigningRequest, minRSABits, maxRSABits)
		}
	case *ecdsa.PublicKey:
		if k.Curve.Params().BitSize < minECBits {
			return fmt.Errorf("%w: the elliptic curve is too small", ErrMalformedCertificateSigningRequest)
		}
	default:
		return fmt.Errorf("%w: the key type is not supported", ErrMalformedCertificateSigningRequest)
	}

	return nil
}

func (b *InMemoryBackend) issuerAndLookup() (CertificateIssuer, WorkloadIdentityLookup) {
	b.mu.RLock("issuerAndLookup")
	defer b.mu.RUnlock()

	return b.certIssuer, b.workloadLookup
}

// GetCertificate issues an X.509-SVID for the workload identity of the calling session.
func (b *InMemoryBackend) GetCertificate(
	ctx context.Context,
	in *GetCertificateInput,
) (*GetCertificateResponse, error) {
	if err := parseWorkloadCSR(in.CSR); err != nil {
		return nil, err
	}

	seconds, err := ctxDuration(
		in.MaxDurationSeconds,
		certMaxSeconds,
		certMinSeconds,
		certMaxSeconds,
		"MaxDurationSeconds",
	)
	if err != nil {
		return nil, err
	}

	if in.CallerSession == nil || in.CallerSession.WorkloadIdentity == nil {
		return nil, fmt.Errorf("%w: the calling session has no workload identity", ErrAccessDenied)
	}

	wi := in.CallerSession.WorkloadIdentity

	issuer, lookup := b.issuerAndLookup()
	if lookup == nil || issuer == nil {
		return nil, fmt.Errorf("%w: workload identity is not available", ErrAccessDenied)
	}

	prov, err := lookup.WorkloadProvider(wi.ProviderArn)
	if err != nil {
		return nil, fmt.Errorf("%w: the workload identity provider no longer exists", ErrAccessDenied)
	}

	if _, err = lookup.WorkloadTemplate(wi.TemplateArn); err != nil {
		return nil, fmt.Errorf("%w: the workload identity template no longer exists", ErrAccessDenied)
	}

	if prov.Scheme != workloadSchemeSPIFFE {
		return nil, fmt.Errorf(
			"%w: the workload identity provider does not use the SPIFFE naming scheme",
			ErrAccessDenied,
		)
	}

	signer, ok := activeSigner(prov)
	if !ok {
		return nil, fmt.Errorf("%w: the provider has no active X.509 signer", ErrSignerNotConfigured)
	}

	now := time.Now().UTC()
	notBefore, notAfter := now.Add(-certBackdate), now.Add(time.Duration(seconds)*time.Second)

	cert, chain, err := issuer.IssueWorkloadCertificate(ctx, in.Region, signer, in.CSR, wi.Subject, notBefore, notAfter)
	if err != nil {
		if errors.Is(err, ErrWorkloadCANotFound) {
			return nil, fmt.Errorf(
				"%w: the signer's certificate authority is not available in %s",
				ErrRegionalSignerUnavailable,
				in.Region,
			)
		}

		return nil, err
	}

	return &GetCertificateResponse{
		Xmlns: STSNamespace,
		Result: GetCertificateResult{
			Certificate: cert, CertificateChain: chain, NotAfter: notAfter.Format(time.RFC3339),
			NotBefore: notBefore.Format(time.RFC3339), Subject: wi.Subject,
		},
		ResponseMetadata: ResponseMetadata{RequestID: uuid.NewString()},
	}, nil
}

func activeSigner(p *WorkloadProvider) (WorkloadSigner, bool) {
	for _, s := range p.X509Signers {
		if s.Status == signerStatusActive {
			return s, true
		}
	}

	return WorkloadSigner{}, false
}

type jwk struct {
	Use string   `json:"use"`
	Kty string   `json:"kty"`
	Kid string   `json:"kid,omitempty"`
	Alg string   `json:"alg,omitempty"`
	Crv string   `json:"crv,omitempty"`
	X   string   `json:"x,omitempty"`
	Y   string   `json:"y,omitempty"`
	N   string   `json:"n,omitempty"`
	E   string   `json:"e,omitempty"`
	X5C []string `json:"x5c,omitempty"`
}

type bundleDocument struct {
	Keys []jwk `json:"keys"`
	Hint int   `json:"spiffe_refresh_hint"`
}

func publicJWK(pub any) (jwk, error) {
	enc := base64.RawURLEncoding.EncodeToString

	switch k := pub.(type) {
	case *rsa.PublicKey:
		return jwk{Kty: "RSA", N: enc(k.N.Bytes()), E: enc(big.NewInt(int64(k.E)).Bytes())}, nil
	case *ecdsa.PublicKey:
		point, err := k.Bytes()
		if err != nil {
			return jwk{}, err
		}

		size := (len(point) - 1) / ecPointCoordinates

		return jwk{Kty: "EC", Crv: k.Curve.Params().Name, X: enc(point[1 : 1+size]), Y: enc(point[1+size:])}, nil
	default:
		return jwk{}, fmt.Errorf("%w: %T", errUnsupportedKey, pub)
	}
}

func x509SVIDKey(chainPEM string) (jwk, error) {
	var root *x509.Certificate

	for rest := []byte(chainPEM); ; {
		var block *pem.Block

		block, rest = pem.Decode(rest)
		if block == nil {
			break
		}

		c, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return jwk{}, err
		}

		root = c
	}

	if root == nil {
		return jwk{}, errNoCACertificate
	}

	k, err := publicJWK(root.PublicKey)
	if err != nil {
		return jwk{}, err
	}

	k.Use = "x509-svid"
	k.X5C = []string{base64.StdEncoding.EncodeToString(root.Raw)}

	return k, nil
}

func jwtSVIDKey(in WorkloadJWTKey) (jwk, error) {
	pub, err := x509.ParsePKIXPublicKey(in.PublicKeyDER)
	if err != nil {
		return jwk{}, err
	}

	k, err := publicJWK(pub)
	if err != nil {
		return jwk{}, err
	}

	sum := sha256.Sum256(in.PublicKeyDER)
	k.Use, k.Alg, k.Kid = "jwt-svid", in.SigningAlgorithm, hex.EncodeToString(sum[:])

	return k, nil
}

// GetTrustBundles returns the SPIFFE trust bundle of a workload identity provider.
func (b *InMemoryBackend) GetTrustBundles(
	ctx context.Context,
	providerArn, account, region string,
) (*GetTrustBundlesResponse, error) {
	if !validWorkloadProviderArn(providerArn) {
		return nil, fmt.Errorf("%w: %q is not a workload identity provider ARN", ErrValidation, providerArn)
	}

	issuer, lookup := b.issuerAndLookup()
	if lookup == nil {
		return nil, fmt.Errorf("%w: provider %s", ErrResourceNotFound, providerArn)
	}

	prov, err := lookup.WorkloadProvider(providerArn)
	if err != nil || (prov.OwnerAccountID != account && prov.ResourceScope != workloadScopeOrg) {
		return nil, fmt.Errorf("%w: provider %s", ErrResourceNotFound, providerArn)
	}

	if prov.Scheme != workloadSchemeSPIFFE {
		return &GetTrustBundlesResponse{
			Xmlns: STSNamespace, ResponseMetadata: ResponseMetadata{RequestID: uuid.NewString()},
		}, nil
	}

	doc := bundleDocument{Hint: bundleRefreshHint, Keys: []jwk{}}

	for _, s := range prov.X509Signers {
		if issuer == nil {
			break
		}

		chain, chainErr := issuer.WorkloadCAChain(ctx, region, s)
		if chainErr != nil {
			return nil, fmt.Errorf(
				"%w: the signer's certificate authority is not available in %s",
				ErrRegionalSignerUnavailable,
				region,
			)
		}

		k, keyErr := x509SVIDKey(chain)
		if keyErr != nil {
			return nil, keyErr
		}

		doc.Keys = append(doc.Keys, k)
	}

	jwtKeys, err := lookup.WorkloadJWTKeys(providerArn)
	if err != nil {
		return nil, err
	}

	for _, jk := range jwtKeys {
		k, keyErr := jwtSVIDKey(jk)
		if keyErr != nil {
			return nil, keyErr
		}

		doc.Keys = append(doc.Keys, k)
	}

	body, err := json.Marshal(doc, jsonx.V1())
	if err != nil {
		return nil, err
	}

	return &GetTrustBundlesResponse{
		Xmlns: STSNamespace,
		Result: GetTrustBundlesResult{
			TrustBundles: []TrustBundleEntry{{Bundle: string(body), TrustDomain: prov.Domain}},
		},
		ResponseMetadata: ResponseMetadata{RequestID: uuid.NewString()},
	}, nil
}

func validWorkloadProviderArn(a string) bool {
	parts := strings.SplitN(a, ":", arnComponentCount)

	return len(parts) == arnComponentCount && parts[0] == arnPrefix && parts[2] == arnServiceIAM &&
		strings.HasPrefix(parts[5], "workload-identity-provider/") && len(parts[5]) > len("workload-identity-provider/")
}
