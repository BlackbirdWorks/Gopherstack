package acmpca_test

import (
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awscfg "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	acmpcasdk "github.com/aws/aws-sdk-go-v2/service/acmpca"
	"github.com/aws/aws-sdk-go-v2/service/acmpca/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/sdktest"
	"github.com/blackbirdworks/gopherstack/pkgs/testclient"
	"github.com/blackbirdworks/gopherstack/services/acmpca"
)

type cborHarness struct {
	client   *acmpcasdk.Client
	protocol atomic.Value
	url      string
}

func (h *cborHarness) Do(r *http.Request) (*http.Response, error) {
	h.protocol.Store(r.Header.Get("Smithy-Protocol"))

	return sdktest.PlainBodyHTTPClient().Do(r)
}

func newCBORHarness(t *testing.T) *cborHarness {
	t.Helper()

	h := &cborHarness{url: sdktest.Serve(t, acmpca.NewHandler(acmpca.NewInMemoryBackend("123456789012", "us-east-1")))}

	cfg, err := awscfg.LoadDefaultConfig(
		t.Context(),
		awscfg.WithRegion("us-east-1"),
		awscfg.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")),
	)
	require.NoError(t, err)

	h.client = acmpcasdk.NewFromConfig(cfg, func(o *acmpcasdk.Options) {
		o.BaseEndpoint = aws.String(h.url)
		o.HTTPClient = h
	})

	return h
}

func TestRPCv2CBOR(t *testing.T) {
	t.Parallel()

	tests := []struct {
		run  func(t *testing.T, h *cborHarness)
		name string
	}{
		{
			name: "timestamp_round_trip",
			run: func(t *testing.T, h *cborHarness) {
				t.Helper()

				created, err := h.client.CreateCertificateAuthority(
					t.Context(),
					&acmpcasdk.CreateCertificateAuthorityInput{
						CertificateAuthorityType: types.CertificateAuthorityTypeRoot,
						CertificateAuthorityConfiguration: &types.CertificateAuthorityConfiguration{
							KeyAlgorithm:     types.KeyAlgorithmEcPrime256v1,
							SigningAlgorithm: types.SigningAlgorithmSha256withecdsa,
							Subject:          &types.ASN1Subject{CommonName: aws.String("cbor-ca")},
						},
					},
				)
				require.NoError(t, err)

				out, err := h.client.DescribeCertificateAuthority(
					t.Context(),
					&acmpcasdk.DescribeCertificateAuthorityInput{
						CertificateAuthorityArn: created.CertificateAuthorityArn,
					},
				)
				require.NoError(t, err)
				require.NotNil(t, out.CertificateAuthority.CreatedAt)
				assert.WithinDuration(t, time.Now(), *out.CertificateAuthority.CreatedAt, time.Hour)
			},
		},
		{
			name: "typed_error",
			run: func(t *testing.T, h *cborHarness) {
				t.Helper()

				_, err := h.client.DescribeCertificateAuthority(
					t.Context(),
					&acmpcasdk.DescribeCertificateAuthorityInput{
						CertificateAuthorityArn: aws.String(
							"arn:aws:acm-pca:us-east-1:123456789012:certificate-authority/00000000-0000-0000-0000-000000000000",
						),
					},
				)
				require.Error(t, err)

				var notFound *types.ResourceNotFoundException
				require.ErrorAs(t, err, &notFound)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := newCBORHarness(t)
			tt.run(t, h)
			assert.Equal(t, "rpc-v2-cbor", h.protocol.Load())
		})
	}
}

func TestRPCv2CBOR_JSONProtocolStillServed(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		target     string
		body       string
		wantBody   string
		wantStatus int
	}{
		{"list", "ACMPrivateCA.ListCertificateAuthorities", `{}`, `"CertificateAuthorities"`, http.StatusOK},
		{
			"error",
			"ACMPrivateCA.DescribeCertificateAuthority",
			`{"CertificateAuthorityArn":"arn:aws:acm-pca:us-east-1:123456789012:` +
				`certificate-authority/00000000-0000-0000-0000-000000000000"}`,
			`ResourceNotFoundException`,
			http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := newCBORHarness(t)

			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, h.url, strings.NewReader(tt.body))
			require.NoError(t, err)
			req.Header.Set("X-Amz-Target", tt.target)
			req.Header.Set("Content-Type", "application/x-amz-json-1.1")

			resp, err := testclient.New(t).Do(req)
			require.NoError(t, err)

			defer resp.Body.Close()

			buf := new(strings.Builder)
			_, err = io.Copy(buf, resp.Body)
			require.NoError(t, err)

			assert.Equal(t, tt.wantStatus, resp.StatusCode)
			assert.Contains(t, buf.String(), tt.wantBody)
			assert.Empty(t, resp.Header.Get("Smithy-Protocol"))
		})
	}
}
