package integration_test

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

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/acmpca"
	acmpcatypes "github.com/aws/aws-sdk-go-v2/service/acmpca/types"
	iamsdk "github.com/aws/aws-sdk-go-v2/service/iam"
	iamtypes "github.com/aws/aws-sdk-go-v2/service/iam/types"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	ststypes "github.com/aws/aws-sdk-go-v2/service/sts/types"
	smithyhttp "github.com/aws/smithy-go/transport/http"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

const (
	wlIntegrationService = "bedrock-agentcore.amazonaws.com"
	wlIntegrationSource  = "arn:aws:bedrock-agentcore:us-east-1:000000000000:runtime/rt"
)

func withCallingService(o *sts.Options) {
	o.APIOptions = append(o.APIOptions,
		smithyhttp.AddHeaderValue("X-Amz-Source-Account", "000000000000"),
		smithyhttp.AddHeaderValue("X-Amz-Source-Arn", wlIntegrationSource))
}

func TestIntegration_STS_WorkloadIdentity(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	iamClient, pcaClient, stsClient := createIAMClient(t), createACMPCAClient(t), createSTSClient(t)
	ctx := t.Context()
	suffix := uuid.NewString()[:8]

	ca, err := pcaClient.CreateCertificateAuthority(ctx, &acmpca.CreateCertificateAuthorityInput{
		CertificateAuthorityType: acmpcatypes.CertificateAuthorityTypeRoot,
		CertificateAuthorityConfiguration: &acmpcatypes.CertificateAuthorityConfiguration{
			KeyAlgorithm:     acmpcatypes.KeyAlgorithmEcPrime256v1,
			SigningAlgorithm: acmpcatypes.SigningAlgorithmSha256withecdsa,
			Subject:          &acmpcatypes.ASN1Subject{CommonName: aws.String("workload-" + suffix)},
		},
	})
	require.NoError(t, err)

	caID := aws.ToString(ca.CertificateAuthorityArn)
	caID = caID[strings.LastIndex(caID, "/")+1:]

	domain := "wl" + suffix + ".example.org"

	provider, err := iamClient.CreateWorkloadIdentityProvider(ctx, &iamsdk.CreateWorkloadIdentityProviderInput{
		ProviderName: aws.String("prov-" + suffix), Scheme: iamtypes.WorkloadIdentityProviderSchemeTypeSpiffe,
		WorkloadIdentityDomain: aws.String(domain),
	})
	require.NoError(t, err)

	_, err = iamClient.CreateWorkloadIdentityProviderOutboundSigner(
		ctx,
		&iamsdk.CreateWorkloadIdentityProviderOutboundSignerInput{
			WorkloadIdentityProviderArn: provider.Arn, SigningDelayInHours: aws.Int32(0),
			OutboundSigner: &iamtypes.WorkloadIdentityOutboundSignerConfigurationMemberX509{
				Value: iamtypes.WorkloadIdentityPrivateCa{
					AccountId:              aws.String("000000000000"),
					CertificateAuthorityId: aws.String(caID),
				},
			},
		},
	)
	require.NoError(t, err)

	policy := `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"Service":"` + wlIntegrationService +
		`"},"Action":"sts:IssueWorkloadIdentityContext"}]}`

	tpl, err := iamClient.CreateWorkloadIdentityTemplate(ctx, &iamsdk.CreateWorkloadIdentityTemplateInput{
		Name: aws.String("tpl-" + suffix), PathPattern: aws.String("agents/${agent}"),
		WorkloadIdentityProviderArn: provider.Arn, AttestationPolicy: aws.String(policy),
	})
	require.NoError(t, err)

	trust := `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"Service":"` + wlIntegrationService +
		`"},"Action":"sts:AssumeRole"}]}`

	role, err := iamClient.CreateRole(ctx, &iamsdk.CreateRoleInput{
		RoleName: aws.String("wl-role-" + suffix), AssumeRolePolicyDocument: aws.String(trust),
	})
	require.NoError(t, err)

	issued, err := stsClient.IssueWorkloadIdentityContext(ctx, &sts.IssueWorkloadIdentityContextInput{
		AttestationDocument: aws.String(`{"agent":"checkout"}`), WorkloadIdentityTemplateArn: tpl.Arn,
		TargetRoleArn: role.Role.Arn, SessionDurationSeconds: aws.Int32(3600),
	}, withCallingService)
	require.NoError(t, err)

	wantSubject := "spiffe://" + domain + "/agents/checkout"
	assert.Equal(t, wantSubject, aws.ToString(issued.Subject))
	assert.Equal(t, wlIntegrationService, aws.ToString(issued.Audience))
	require.NotNil(t, issued.ProvidedContext)

	assumed, err := stsClient.AssumeRole(ctx, &sts.AssumeRoleInput{
		RoleArn: role.Role.Arn, RoleSessionName: aws.String("wl"),
		ProvidedContexts: []ststypes.ProvidedContext{*issued.ProvidedContext},
	}, withCallingService)
	require.NoError(t, err)

	sessionClient := createSTSClientWithCreds(t, aws.ToString(assumed.Credentials.AccessKeyId),
		aws.ToString(assumed.Credentials.SecretAccessKey), aws.ToString(assumed.Credentials.SessionToken))

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	csr, err := x509.CreateCertificateRequest(
		rand.Reader,
		&x509.CertificateRequest{Subject: pkix.Name{CommonName: "x"}},
		key,
	)
	require.NoError(t, err)

	certOut, err := sessionClient.GetCertificate(ctx, &sts.GetCertificateInput{
		CertificateSigningRequest: aws.String(
			string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: csr})),
		),
	})
	require.NoError(t, err)
	assert.Equal(t, wantSubject, aws.ToString(certOut.Subject))

	block, _ := pem.Decode([]byte(aws.ToString(certOut.Certificate)))
	require.NotNil(t, block)

	leaf, err := x509.ParseCertificate(block.Bytes)
	require.NoError(t, err)
	require.Len(t, leaf.URIs, 1)
	assert.Equal(t, wantSubject, leaf.URIs[0].String())

	bundles, err := stsClient.GetTrustBundles(ctx, &sts.GetTrustBundlesInput{ProviderArn: provider.Arn})
	require.NoError(t, err)
	require.Len(t, bundles.TrustBundles, 1)
	assert.Equal(t, domain, aws.ToString(bundles.TrustBundles[0].TrustDomain))

	var jwks struct {
		Keys []struct {
			Use string `json:"use"`
		} `json:"keys"`
	}

	require.NoError(t, json.Unmarshal([]byte(aws.ToString(bundles.TrustBundles[0].Bundle)), &jwks, jsonx.V1()))

	uses := make([]string, 0, len(jwks.Keys))

	for _, k := range jwks.Keys {
		uses = append(uses, k.Use)
	}

	assert.Contains(t, uses, "x509-svid")
	assert.Contains(t, uses, "jwt-svid")
}
