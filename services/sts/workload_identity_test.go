package sts_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json/v2"
	"encoding/pem"
	"errors"
	"math/big"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	stssdk "github.com/aws/aws-sdk-go-v2/service/sts"
	"github.com/aws/aws-sdk-go-v2/service/sts/types"
	"github.com/aws/smithy-go"
	smithyhttp "github.com/aws/smithy-go/transport/http"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	"github.com/blackbirdworks/gopherstack/services/sts"
)

const (
	wlAccount     = "000000000000"
	wlProviderArn = "arn:aws:iam::000000000000:workload-identity-provider/prov"
	wlTemplateArn = "arn:aws:iam::000000000000:workload-identity-template/tpl"
	wlRoleArn     = "arn:aws:iam::000000000000:role/workload"
	wlSourceArn   = "arn:aws:bedrock-agentcore:us-east-1:000000000000:runtime/rt1"
	wlService     = "bedrock-agentcore.amazonaws.com"
	wlSubject     = "spiffe://example.org/payments/checkout"
	wlDoc         = `{"agent":"checkout"}`
	wlPolicy      = `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"Service":"` + wlService +
		`"},"Action":"sts:IssueWorkloadIdentityContext",` +
		`"Condition":{"StringEquals":{"aws:WorkloadAttestation/aws/agent":"checkout"}}}]}`
	wlTrust = `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"Service":"` + wlService +
		`"},"Action":"sts:AssumeRole"}]}`
)

type workloadFixture struct {
	provider *sts.WorkloadProvider
	template *sts.WorkloadTemplate
	caCert   *x509.Certificate
	caKey    *ecdsa.PrivateKey
	caPEM    string
	region   string
	jwtKeys  []sts.WorkloadJWTKey
}

func (f *workloadFixture) WorkloadProvider(arn string) (*sts.WorkloadProvider, error) {
	if f.provider == nil || f.provider.Arn != arn {
		return nil, sts.ErrWorkloadNotFound
	}

	return f.provider, nil
}

func (f *workloadFixture) WorkloadTemplate(arn string) (*sts.WorkloadTemplate, error) {
	if f.template == nil || f.template.Arn != arn {
		return nil, sts.ErrWorkloadNotFound
	}

	return f.template, nil
}

func (f *workloadFixture) WorkloadJWTKeys(string) ([]sts.WorkloadJWTKey, error) {
	return f.jwtKeys, nil
}

func (f *workloadFixture) IssueWorkloadCertificate(
	_ context.Context, region string, _ sts.WorkloadSigner, csrPEM, spiffeID string, notBefore, notAfter time.Time,
) (string, string, error) {
	if region != f.region {
		return "", "", sts.ErrWorkloadCANotFound
	}

	block, _ := pem.Decode([]byte(csrPEM))
	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil {
		return "", "", err
	}

	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()), NotBefore: notBefore, NotAfter: notAfter,
		URIs: parseURIs(spiffeID),
	}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, f.caCert, csr.PublicKey, f.caKey)
	if err != nil {
		return "", "", err
	}

	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})), f.caPEM, nil
}

func (f *workloadFixture) WorkloadCAChain(_ context.Context, region string, _ sts.WorkloadSigner) (string, error) {
	if region != f.region {
		return "", sts.ErrWorkloadCANotFound
	}

	return f.caPEM, nil
}

type workloadRoles struct{}

func (workloadRoles) GetRoleByArn(arn string) (*sts.RoleMeta, error) {
	if arn != wlRoleArn {
		return nil, sts.ErrSessionNotFound
	}

	return &sts.RoleMeta{TrustPolicy: wlTrust}, nil
}

func newWorkloadFixture(t *testing.T) (*workloadFixture, *sts.InMemoryBackend) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "root"}, IsCA: true, BasicConstraintsValid: true,
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour * 24),
		KeyUsage: x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	require.NoError(t, err)

	caCert, err := x509.ParseCertificate(der)
	require.NoError(t, err)

	jwtPub, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	require.NoError(t, err)

	f := &workloadFixture{
		caCert: caCert, caKey: key, region: "us-east-1",
		caPEM: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		provider: &sts.WorkloadProvider{
			Arn: wlProviderArn, OwnerAccountID: wlAccount, Scheme: "SPIFFE", Domain: "example.org",
			ResourceScope: "ACCOUNT",
			X509Signers: []sts.WorkloadSigner{
				{AccountID: wlAccount, CertificateAuthorityID: "ca-1", Status: "ACTIVE"},
			},
		},
		template: &sts.WorkloadTemplate{
			Arn: wlTemplateArn, OwnerAccountID: wlAccount, ProviderArn: wlProviderArn, PathPattern: "payments/${agent}",
			AttestationPolicy: wlPolicy, ResourceScope: "ACCOUNT",
		},
		jwtKeys: []sts.WorkloadJWTKey{{SigningAlgorithm: "ES256", KeyAlgorithm: "EC_prime256v1", PublicKeyDER: jwtPub}},
	}

	b := sts.NewInMemoryBackendWithConfig(wlAccount)
	b.SetRoleLookup(workloadRoles{})
	b.SetWorkloadIdentityLookup(f)
	b.SetCertificateIssuer(f)

	return f, b
}

func withSource(account, arn string) func(*stssdk.Options) {
	return func(o *stssdk.Options) {
		o.APIOptions = append(
			o.APIOptions,
			smithyhttp.AddHeaderValue(
				"X-Amz-Source-Account",
				account,
			),
			smithyhttp.AddHeaderValue("X-Amz-Source-Arn", arn),
		)
	}
}

func issueContext(t *testing.T, c *stssdk.Client, doc string) (*stssdk.IssueWorkloadIdentityContextOutput, error) {
	t.Helper()

	return c.IssueWorkloadIdentityContext(t.Context(), &stssdk.IssueWorkloadIdentityContextInput{
		AttestationDocument: aws.String(doc), WorkloadIdentityTemplateArn: aws.String(wlTemplateArn),
		TargetRoleArn: aws.String(wlRoleArn), SessionDurationSeconds: aws.Int32(3600),
	}, withSource(wlAccount, wlSourceArn))
}

func codeOf(err error) string {
	if ae, ok := errors.AsType[smithy.APIError](err); ok {
		return ae.ErrorCode()
	}

	return ""
}

func csrFor(t *testing.T) string {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	der, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
		Subject: pkix.Name{CommonName: "ignored"},
	}, key)
	require.NoError(t, err)

	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der}))
}

func assumeWorkloadRole(
	t *testing.T,
	c *stssdk.Client,
	out *stssdk.IssueWorkloadIdentityContextOutput,
) *stssdk.AssumeRoleOutput {
	t.Helper()

	res, err := c.AssumeRole(t.Context(), &stssdk.AssumeRoleInput{
		RoleArn: aws.String(wlRoleArn), RoleSessionName: aws.String("wl"),
		ProvidedContexts: []types.ProvidedContext{*out.ProvidedContext},
	}, withSource(wlAccount, wlSourceArn))
	require.NoError(t, err)

	return res
}

func TestIssueWorkloadIdentityContext(t *testing.T) {
	t.Parallel()

	tests := []struct {
		mutate   func(*workloadFixture)
		name     string
		doc      string
		wantCode string
	}{
		{name: "issues", doc: wlDoc},
		{name: "not json", doc: `nope`, wantCode: "InvalidAttestationDocument"},
		{name: "empty object", doc: `{}`, wantCode: "InvalidAttestationDocument"},
		{name: "duplicate key", doc: `{"agent":"a","agent":"b"}`, wantCode: "InvalidAttestationDocument"},
		{name: "non string", doc: `{"agent":1}`, wantCode: "InvalidAttestationDocument"},
		{name: "unexpected key", doc: `{"agent":"checkout","extra":"x"}`, wantCode: "InvalidAttestationDocument"},
		{
			name: "missing variable", doc: `{"other":"x"}`, wantCode: "InvalidAttestationDocument",
			mutate: func(f *workloadFixture) {
				f.template.AttestationPolicy = `{"Statement":[{"Effect":"Allow","Principal":{"Service":"` +
					wlService + `"}}]}`
			},
		},
		{
			name:     "too large",
			doc:      `{"agent":"` + strings.Repeat("a", 2100) + `"}`,
			wantCode: "InvalidAttestationDocument",
		},
		{name: "policy denies", doc: `{"agent":"other"}`, wantCode: "AccessDenied"},
		{
			name: "no policy", doc: wlDoc, wantCode: "AccessDenied",
			mutate: func(f *workloadFixture) { f.template.AttestationPolicy = "" },
		},
		{
			name: "provider gone", doc: wlDoc, wantCode: "InvalidAttestationDocument",
			mutate: func(f *workloadFixture) { f.provider = nil },
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f, b := newWorkloadFixture(t)
			if tc.mutate != nil {
				tc.mutate(f)
			}

			c := newDeepSTSClient(t, b, "AKIAUSERKEY", "secret", "")
			out, err := issueContext(t, c, tc.doc)

			if tc.wantCode != "" {
				assert.Equal(t, tc.wantCode, codeOf(err))

				return
			}

			require.NoError(t, err)
			assert.Equal(t, wlSubject, aws.ToString(out.Subject))
			assert.Equal(t, wlService, aws.ToString(out.Audience))
			assert.Equal(t, wlProviderArn, aws.ToString(out.ProvidedContext.ProviderArn))
			assert.NotEmpty(t, aws.ToString(out.ProvidedContext.ContextAssertion))
			require.NotNil(t, out.Expiration)
			require.NotNil(t, out.SessionExpiration)
			assert.WithinDuration(t, time.Now().Add(time.Minute), *out.Expiration, 10*time.Second)
		})
	}
}

func TestIssueWorkloadIdentityContextRequest(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in       func(*stssdk.IssueWorkloadIdentityContextInput)
		source   func(*stssdk.Options)
		name     string
		wantCode string
		noRole   bool
	}{
		{
			name:   "no role has no assertion",
			noRole: true,
			in:     func(i *stssdk.IssueWorkloadIdentityContextInput) { i.TargetRoleArn = nil },
		},
		{
			name:     "duration too short",
			wantCode: "ValidationError",
			in:       func(i *stssdk.IssueWorkloadIdentityContextInput) { i.DurationSeconds = aws.Int32(10) },
		},
		{
			name:     "session duration too short",
			wantCode: "ValidationError",
			in:       func(i *stssdk.IssueWorkloadIdentityContextInput) { i.SessionDurationSeconds = aws.Int32(60) },
		},
		{name: "no source", wantCode: "AccessDenied", source: func(*stssdk.Options) {}},
		{name: "other source account", wantCode: "AccessDenied", source: withSource("111111111111", wlSourceArn)},
		{name: "role elsewhere", wantCode: "AccessDenied", in: func(i *stssdk.IssueWorkloadIdentityContextInput) {
			i.TargetRoleArn = aws.String("arn:aws:iam::111111111111:role/workload")
		}},
		{name: "unknown role", wantCode: "AccessDenied", in: func(i *stssdk.IssueWorkloadIdentityContextInput) {
			i.TargetRoleArn = aws.String("arn:aws:iam::000000000000:role/none")
		}},
		{name: "unknown template", wantCode: "AccessDenied", in: func(i *stssdk.IssueWorkloadIdentityContextInput) {
			i.WorkloadIdentityTemplateArn = aws.String("arn:aws:iam::000000000000:workload-identity-template/none")
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, b := newWorkloadFixture(t)
			c := newDeepSTSClient(t, b, "AKIAUSERKEY", "secret", "")

			in := &stssdk.IssueWorkloadIdentityContextInput{
				AttestationDocument: aws.String(wlDoc), WorkloadIdentityTemplateArn: aws.String(wlTemplateArn),
				TargetRoleArn: aws.String(wlRoleArn),
			}
			if tc.in != nil {
				tc.in(in)
			}

			src := withSource(wlAccount, wlSourceArn)
			if tc.source != nil {
				src = tc.source
			}

			out, err := c.IssueWorkloadIdentityContext(t.Context(), in, src)
			if tc.wantCode != "" {
				assert.Equal(t, tc.wantCode, codeOf(err))

				return
			}

			require.NoError(t, err)
			assert.Equal(t, wlSubject, aws.ToString(out.Subject))
			assert.Nil(t, out.ProvidedContext.ContextAssertion)
			assert.Nil(t, out.Audience)
			assert.Nil(t, out.Expiration)
		})
	}
}

func TestWorkloadContextRedemption(t *testing.T) {
	t.Parallel()

	tests := []struct {
		redeem   func(*testing.T, *stssdk.Client, *stssdk.IssueWorkloadIdentityContextOutput) error
		name     string
		wantCode string
	}{
		{
			name: "same service and source",
			redeem: func(t *testing.T, c *stssdk.Client, out *stssdk.IssueWorkloadIdentityContextOutput) error {
				t.Helper()

				assumeWorkloadRole(t, c, out)

				return nil
			},
		},
		{
			name: "other service", wantCode: "InvalidContextAssertion",
			redeem: func(t *testing.T, c *stssdk.Client, out *stssdk.IssueWorkloadIdentityContextOutput) error {
				t.Helper()

				_, err := c.AssumeRole(t.Context(), &stssdk.AssumeRoleInput{
					RoleArn: aws.String(wlRoleArn), RoleSessionName: aws.String("wl"),
					ProvidedContexts: []types.ProvidedContext{*out.ProvidedContext},
				}, withSource(wlAccount, "arn:aws:lambda:us-east-1:000000000000:function:f"))

				return err
			},
		},
		{
			name: "unknown assertion", wantCode: "InvalidContextAssertion",
			redeem: func(t *testing.T, c *stssdk.Client, out *stssdk.IssueWorkloadIdentityContextOutput) error {
				t.Helper()

				_, err := c.AssumeRole(t.Context(), &stssdk.AssumeRoleInput{
					RoleArn: aws.String(wlRoleArn), RoleSessionName: aws.String("wl"),
					ProvidedContexts: []types.ProvidedContext{{
						ProviderArn: out.ProvidedContext.ProviderArn, ContextAssertion: aws.String("wic1.nope"),
					}},
				}, withSource(wlAccount, wlSourceArn))

				return err
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, b := newWorkloadFixture(t)
			c := newDeepSTSClient(t, b, "AKIAUSERKEY", "secret", "")

			out, err := issueContext(t, c, wlDoc)
			require.NoError(t, err)

			assert.Equal(t, tc.wantCode, codeOf(tc.redeem(t, c, out)))
		})
	}
}

func TestWorkloadContextSurvivesRestoreUntilExpiry(t *testing.T) {
	t.Parallel()

	_, b := newWorkloadFixture(t)
	c := newDeepSTSClient(t, b, "AKIAUSERKEY", "secret", "")

	out, err := issueContext(t, c, wlDoc)
	require.NoError(t, err)

	snap := b.Snapshot(t.Context())

	_, b2 := newWorkloadFixture(t)
	require.NoError(t, b2.Restore(t.Context(), snap))

	c2 := newDeepSTSClient(t, b2, "AKIAUSERKEY", "secret", "")
	assumeWorkloadRole(t, c2, out)

	var raw map[string]any

	require.NoError(t, json.Unmarshal(snap, &raw, jsonx.V1()))
	ctxs, ok := raw["workload_contexts"].(map[string]any)
	require.True(t, ok)

	for _, v := range ctxs {
		v.(map[string]any)["expiration"] = time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano)
	}

	expired, err := json.Marshal(raw, jsonx.V1())
	require.NoError(t, err)

	_, b3 := newWorkloadFixture(t)
	require.NoError(t, b3.Restore(t.Context(), expired))

	_, err = newDeepSTSClient(t, b3, "AKIAUSERKEY", "secret", "").AssumeRole(t.Context(), &stssdk.AssumeRoleInput{
		RoleArn: aws.String(wlRoleArn), RoleSessionName: aws.String("wl"),
		ProvidedContexts: []types.ProvidedContext{*out.ProvidedContext},
	}, withSource(wlAccount, wlSourceArn))
	assert.Equal(t, "InvalidContextAssertion", codeOf(err))
}

func TestGetCertificate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		mutate   func(*workloadFixture)
		in       func(*testing.T, *stssdk.GetCertificateInput)
		name     string
		wantCode string
		plain    bool
	}{
		{name: "issues"},
		{
			name: "custom duration",
			in:   func(_ *testing.T, i *stssdk.GetCertificateInput) { i.MaxDurationSeconds = aws.Int32(3600) },
		},
		{
			name:     "duration too long",
			wantCode: "ValidationError",
			in:       func(_ *testing.T, i *stssdk.GetCertificateInput) { i.MaxDurationSeconds = aws.Int32(50000) },
		},
		{
			name:     "blank csr",
			wantCode: "MalformedCertificateSigningRequestException",
			in: func(_ *testing.T, i *stssdk.GetCertificateInput) {
				i.CertificateSigningRequest = aws.String(" ")
			},
		},
		{
			name:     "garbage csr",
			wantCode: "MalformedCertificateSigningRequestException",
			in: func(_ *testing.T, i *stssdk.GetCertificateInput) {
				i.CertificateSigningRequest = aws.String(
					"-----BEGIN CERTIFICATE REQUEST-----\nAAAA\n-----END CERTIFICATE REQUEST-----",
				)
			},
		},
		{name: "no workload identity", wantCode: "AccessDenied", plain: true},
		{
			name:     "no signer",
			wantCode: "SignerNotConfiguredException",
			mutate:   func(f *workloadFixture) { f.provider.X509Signers = nil },
		},
		{name: "provider gone", wantCode: "AccessDenied", mutate: func(f *workloadFixture) { f.provider = nil }},
		{name: "template gone", wantCode: "AccessDenied", mutate: func(f *workloadFixture) { f.template = nil }},
		{name: "not spiffe", wantCode: "AccessDenied", mutate: func(f *workloadFixture) { f.provider.Scheme = "NONE" }},
		{
			name:     "other region",
			wantCode: "RegionalSignerUnavailableException",
			mutate:   func(f *workloadFixture) { f.region = "eu-west-1" },
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f, b := newWorkloadFixture(t)

			c := newDeepSTSClient(t, b, "AKIAUSERKEY", "secret", "")

			var certClient *stssdk.Client

			if tc.plain {
				certClient = c
			} else {
				out, err := issueContext(t, c, wlDoc)
				require.NoError(t, err)

				role := assumeWorkloadRole(t, c, out)
				certClient = newDeepSTSClient(t, b, aws.ToString(role.Credentials.AccessKeyId),
					aws.ToString(role.Credentials.SecretAccessKey), aws.ToString(role.Credentials.SessionToken))
			}

			if tc.mutate != nil {
				tc.mutate(f)
			}

			in := &stssdk.GetCertificateInput{CertificateSigningRequest: aws.String(csrFor(t))}
			if tc.in != nil {
				tc.in(t, in)
			}

			out, err := certClient.GetCertificate(t.Context(), in)
			if tc.wantCode != "" {
				assert.Equal(t, tc.wantCode, codeOf(err))

				return
			}

			require.NoError(t, err)
			assert.Equal(t, wlSubject, aws.ToString(out.Subject))

			block, _ := pem.Decode([]byte(aws.ToString(out.Certificate)))
			require.NotNil(t, block)

			cert, err := x509.ParseCertificate(block.Bytes)
			require.NoError(t, err)
			require.Len(t, cert.URIs, 1)
			assert.Equal(t, wlSubject, cert.URIs[0].String())
			assert.Equal(t, out.NotAfter.UTC().Truncate(time.Second), cert.NotAfter.UTC().Truncate(time.Second))
			assert.WithinDuration(t, time.Now().Add(-5*time.Minute), *out.NotBefore, 10*time.Second)
			assert.NotEmpty(t, aws.ToString(out.CertificateChain))

			wantLife := 12 * time.Hour
			if tc.name == "custom duration" {
				wantLife = time.Hour
			}

			assert.WithinDuration(t, time.Now().Add(wantLife), *out.NotAfter, 10*time.Second)
		})
	}
}

func TestGetTrustBundles(t *testing.T) {
	t.Parallel()

	tests := []struct {
		mutate     func(*workloadFixture)
		name       string
		arn        string
		wantCode   string
		wantDomain string
		wantUses   []string
	}{
		{
			name:       "x509 and jwt keys",
			arn:        wlProviderArn,
			wantUses:   []string{"x509-svid", "jwt-svid"},
			wantDomain: "example.org",
		},
		{
			name: "no signers", arn: wlProviderArn, wantUses: []string{"jwt-svid"}, wantDomain: "example.org",
			mutate: func(f *workloadFixture) { f.provider.X509Signers = nil },
		},
		{
			name: "no scheme has no bundle", arn: wlProviderArn,
			mutate: func(f *workloadFixture) { f.provider.Scheme = "NONE" },
		},
		{
			name:     "unknown provider",
			arn:      "arn:aws:iam::000000000000:workload-identity-provider/none",
			wantCode: "ResourceNotFoundException",
		},
		{name: "invalid arn", arn: "nope", wantCode: "InvalidParameterValue"},
		{
			name: "other account", arn: wlProviderArn, wantCode: "ResourceNotFoundException",
			mutate: func(f *workloadFixture) { f.provider.OwnerAccountID = "111111111111" },
		},
		{
			name: "organization scope visible", arn: wlProviderArn, wantUses: []string{"x509-svid", "jwt-svid"},
			wantDomain: "example.org",
			mutate: func(f *workloadFixture) {
				f.provider.OwnerAccountID, f.provider.ResourceScope = "111111111111", "ORGANIZATION"
			},
		},
		{
			name:     "other region",
			arn:      wlProviderArn,
			wantCode: "RegionalSignerUnavailableException",
			mutate:   func(f *workloadFixture) { f.region = "eu-west-1" },
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f, b := newWorkloadFixture(t)
			if tc.mutate != nil {
				tc.mutate(f)
			}

			c := newDeepSTSClient(t, b, "AKIAUSERKEY", "secret", "")
			out, err := c.GetTrustBundles(t.Context(), &stssdk.GetTrustBundlesInput{ProviderArn: aws.String(tc.arn)})

			if tc.wantCode != "" {
				assert.Equal(t, tc.wantCode, codeOf(err))

				return
			}

			require.NoError(t, err)

			if tc.wantUses == nil {
				assert.Empty(t, out.TrustBundles)

				return
			}

			require.Len(t, out.TrustBundles, 1)
			assert.Equal(t, tc.wantDomain, aws.ToString(out.TrustBundles[0].TrustDomain))

			var doc struct {
				Keys []struct {
					Use string   `json:"use"`
					Kid string   `json:"kid"`
					X5C []string `json:"x5c"`
				} `json:"keys"`
				Hint int `json:"spiffe_refresh_hint"`
			}

			require.NoError(t, json.Unmarshal([]byte(aws.ToString(out.TrustBundles[0].Bundle)), &doc, jsonx.V1()))
			assert.Positive(t, doc.Hint)

			var uses []string

			for _, k := range doc.Keys {
				uses = append(uses, k.Use)

				switch k.Use {
				case "x509-svid":
					require.Len(t, k.X5C, 1)
				case "jwt-svid":
					assert.NotEmpty(t, k.Kid)
				}
			}

			assert.Equal(t, tc.wantUses, uses)
		})
	}
}

func parseURIs(raw string) []*url.URL {
	u, err := url.Parse(raw)
	if err != nil {
		return nil
	}

	return []*url.URL{u}
}
