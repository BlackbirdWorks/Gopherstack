package app

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json/v2"
	"encoding/pem"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	"github.com/blackbirdworks/gopherstack/pkgs/service"
	acmpcabackend "github.com/blackbirdworks/gopherstack/services/acmpca"
	iambackend "github.com/blackbirdworks/gopherstack/services/iam"
	stsbackend "github.com/blackbirdworks/gopherstack/services/sts"
)

const (
	wlService = "bedrock-agentcore.amazonaws.com"
	wlPolicy  = `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"Service":"` + wlService +
		`"},"Action":"sts:IssueWorkloadIdentityContext",` +
		`"Condition":{"StringEquals":{"aws:WorkloadAttestation/aws/agent":"checkout"}}}]}`
)

type workloadWorld struct {
	iam         *iambackend.InMemoryBackend
	sts         *stsbackend.InMemoryBackend
	pca         *acmpcabackend.InMemoryBackend
	caARN       string
	providerArn string
	templateArn string
}

func newWorkloadWorld(t *testing.T) *workloadWorld {
	t.Helper()

	w := &workloadWorld{
		iam: iambackend.NewInMemoryBackend(), sts: stsbackend.NewInMemoryBackend(),
		pca: acmpcabackend.NewInMemoryBackend("000000000000", "us-east-1"),
	}

	byName := map[string]service.Registerable{
		"IAM": iambackend.NewHandler(
			w.iam,
		), "STS": stsbackend.NewHandler(w.sts), "ACMPCA": acmpcabackend.NewHandler(w.pca),
	}
	wireIAMToSTS(byName["IAM"], byName["STS"])
	wireWorkloadIdentity(byName)

	ca, err := w.pca.CreateCertificateAuthority(t.Context(), "ROOT", acmpcabackend.CertificateAuthorityConfiguration{
		Subject: acmpcabackend.CertificateAuthoritySubject{CommonName: "workload root"},
	})
	require.NoError(t, err)

	w.caARN = ca.ARN

	prov, err := w.iam.CreateWorkloadIdentityProvider(iambackend.CreateWorkloadIdentityProviderInput{
		ProviderName: "prov", Scheme: "SPIFFE", WorkloadIdentityDomain: "example.org", ResourceScope: "ACCOUNT",
	})
	require.NoError(t, err)

	w.providerArn = prov.Arn

	zero := int32(0)
	require.NoError(t, w.iam.CreateWorkloadIdentityProviderOutboundSigner(t.Context(), w.providerArn,
		iambackend.WorkloadIdentitySignerKey{AccountID: "000000000000", CertificateAuthorityID: caID(ca.ARN)}, &zero))

	tpl, err := w.iam.CreateWorkloadIdentityTemplate(iambackend.CreateWorkloadIdentityTemplateInput{
		Name: "tpl", ProviderArn: w.providerArn, PathPattern: "payments/${agent}", AttestationPolicy: wlPolicy,
	})
	require.NoError(t, err)

	w.templateArn = tpl.Arn

	return w
}

func caID(caARN string) string { return caARN[strings.LastIndex(caARN, "/")+1:] }

func workloadCSR(t *testing.T) string {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	der, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
		Subject: pkix.Name{CommonName: "ignored"},
	}, key)
	require.NoError(t, err)

	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der}))
}

func TestWorkloadIdentityEndToEnd(t *testing.T) {
	t.Parallel()

	w := newWorkloadWorld(t)

	ctxOut, err := w.sts.IssueWorkloadIdentityContext(&stsbackend.IssueWorkloadIdentityContextInput{
		AttestationDocument: `{"agent":"checkout"}`, WorkloadIdentityTemplateArn: w.templateArn,
		SourceAccount: "000000000000", SourceArn: "arn:aws:bedrock-agentcore:us-east-1:000000000000:runtime/rt",
	})
	require.NoError(t, err)
	assert.Equal(t, "spiffe://example.org/payments/checkout", ctxOut.Result.Subject)
	assert.Empty(t, ctxOut.Result.ProvidedContext.ContextAssertion)

	bundles, err := w.sts.GetTrustBundles(t.Context(), w.providerArn, "000000000000", "us-east-1")
	require.NoError(t, err)
	require.Len(t, bundles.Result.TrustBundles, 1)

	var doc struct {
		Keys []struct {
			Use string   `json:"use"`
			X5C []string `json:"x5c"`
		} `json:"keys"`
	}

	require.NoError(t, json.Unmarshal([]byte(bundles.Result.TrustBundles[0].Bundle), &doc, jsonx.V1()))

	uses := make([]string, 0, len(doc.Keys))

	for _, k := range doc.Keys {
		uses = append(uses, k.Use)
	}

	assert.ElementsMatch(t, []string{"x509-svid", "jwt-svid", "jwt-svid"}, uses)

	again, err := w.sts.GetTrustBundles(t.Context(), w.providerArn, "000000000000", "us-east-1")
	require.NoError(t, err)
	assert.Equal(t, bundles.Result.TrustBundles[0].Bundle, again.Result.TrustBundles[0].Bundle)

	snap := w.iam.Snapshot(t.Context())

	restored := iambackend.NewInMemoryBackend()
	require.NoError(t, restored.Restore(t.Context(), snap))

	keys, err := restored.WorkloadJWTPublicKeys(w.providerArn)
	require.NoError(t, err)
	require.Len(t, keys, 2)
	assert.NotEmpty(t, keys[0].PublicKeyDER)
}

func TestWorkloadIdentityCertificateFromPrivateCA(t *testing.T) {
	t.Parallel()

	w := newWorkloadWorld(t)

	issueIn := &stsbackend.IssueWorkloadIdentityContextInput{
		AttestationDocument: `{"agent":"checkout"}`, WorkloadIdentityTemplateArn: w.templateArn,
		SourceAccount: "000000000000", SourceArn: "arn:aws:bedrock-agentcore:us-east-1:000000000000:runtime/rt",
	}
	issued, err := w.sts.IssueWorkloadIdentityContext(issueIn)
	require.NoError(t, err)

	session := &stsbackend.SessionInfo{
		WorkloadIdentity: &stsbackend.WorkloadIdentity{
			Subject: issued.Result.Subject, ProviderArn: w.providerArn, TemplateArn: w.templateArn,
		},
	}

	cert, err := w.sts.GetCertificate(t.Context(), &stsbackend.GetCertificateInput{
		CallerSession: session, CSR: workloadCSR(t), Region: "us-east-1",
	})
	require.NoError(t, err)

	block, _ := pem.Decode([]byte(cert.Result.Certificate))
	require.NotNil(t, block)

	leaf, err := x509.ParseCertificate(block.Bytes)
	require.NoError(t, err)
	require.Len(t, leaf.URIs, 1)
	assert.Equal(t, issued.Result.Subject, leaf.URIs[0].String())
	assert.Empty(t, leaf.Subject.CommonName)
	assert.WithinDuration(t, time.Now().Add(12*time.Hour), leaf.NotAfter, time.Minute)

	rootPEM, err := w.pca.CertificatePEMForARN(t.Context(), w.caARN)
	require.NoError(t, err)

	pool := x509.NewCertPool()
	require.True(t, pool.AppendCertsFromPEM(rootPEM))

	_, err = leaf.Verify(x509.VerifyOptions{Roots: pool, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageAny}})
	require.NoError(t, err)

	listed := w.pca.ListCertificates(t.Context(), w.caARN, "", 10)
	assert.Len(t, listed.Data, 1)

	_, err = w.sts.GetCertificate(t.Context(), &stsbackend.GetCertificateInput{
		CallerSession: session, CSR: workloadCSR(t), Region: "eu-west-1",
	})
	require.ErrorIs(t, err, stsbackend.ErrRegionalSignerUnavailable)
}
