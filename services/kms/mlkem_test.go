package kms_test

import (
	"crypto/mlkem"
	"crypto/x509/pkix"
	"encoding/asn1"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	kmssdk "github.com/aws/aws-sdk-go-v2/service/kms"
	"github.com/aws/aws-sdk-go-v2/service/kms/types"
	"github.com/aws/smithy-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/kms"
)

func createMLKEMKey(t *testing.T, c *kmssdk.Client, spec types.KeySpec) string {
	t.Helper()

	out, err := c.CreateKey(t.Context(), &kmssdk.CreateKeyInput{
		KeySpec: spec, KeyUsage: types.KeyUsageTypeEncapsulateDecapsulate,
	})
	require.NoError(t, err)

	return aws.ToString(out.KeyMetadata.KeyId)
}

func mlkemErrCode(t *testing.T, err error) string {
	t.Helper()

	var ae smithy.APIError

	require.ErrorAs(t, err, &ae)

	return ae.ErrorCode()
}

func TestEncapsulateDecapsulate(t *testing.T) {
	t.Parallel()

	cases := []struct {
		spec   types.KeySpec
		ctSize int
	}{
		{spec: types.KeySpecMlKem768, ctSize: 1088},
		{spec: types.KeySpecMlKem1024, ctSize: 1568},
	}

	for _, tc := range cases {
		t.Run(string(tc.spec), func(t *testing.T) {
			t.Parallel()

			c := newTestKMSClient(t, newTestKMSHandler())
			keyID := createMLKEMKey(t, c, tc.spec)

			enc, err := c.Encapsulate(t.Context(), &kmssdk.EncapsulateInput{
				KeyId: aws.String(keyID), EncapsulationAlgorithm: types.EncapsulationAlgorithmSpecMlKem,
			})
			require.NoError(t, err)
			assert.Len(t, enc.SharedSecret, 32)
			assert.Len(t, enc.SharedSecretCiphertextBlob, tc.ctSize)
			assert.Contains(t, aws.ToString(enc.KeyId), keyID)
			assert.Equal(t, types.EncapsulationAlgorithmSpecMlKem, enc.EncapsulationAlgorithm)

			dec, err := c.Decapsulate(t.Context(), &kmssdk.DecapsulateInput{
				KeyId: aws.String(keyID), EncapsulationAlgorithm: types.EncapsulationAlgorithmSpecMlKem,
				SharedSecretCiphertextBlob: enc.SharedSecretCiphertextBlob,
			})
			require.NoError(t, err)
			assert.Equal(t, enc.SharedSecret, dec.SharedSecret)

			other := createMLKEMKey(t, c, tc.spec)
			rejected, err := c.Decapsulate(t.Context(), &kmssdk.DecapsulateInput{
				KeyId: aws.String(other), EncapsulationAlgorithm: types.EncapsulationAlgorithmSpecMlKem,
				SharedSecretCiphertextBlob: enc.SharedSecretCiphertextBlob,
			})
			require.NoError(t, err)
			assert.Len(t, rejected.SharedSecret, 32)
			assert.NotEqual(t, enc.SharedSecret, rejected.SharedSecret)
		})
	}
}

func TestEncapsulateErrors(t *testing.T) {
	t.Parallel()

	cases := []struct {
		run  func(t *testing.T, c *kmssdk.Client, mlkemKey string)
		name string
	}{
		{name: "missing key", run: func(t *testing.T, c *kmssdk.Client, _ string) {
			t.Helper()

			_, err := c.Encapsulate(t.Context(), &kmssdk.EncapsulateInput{
				KeyId: aws.String(
					"1234abcd-12ab-34cd-56ef-1234567890ab",
				), EncapsulationAlgorithm: types.EncapsulationAlgorithmSpecMlKem,
			})
			assert.Equal(t, "NotFoundException", mlkemErrCode(t, err))
		}},
		{name: "wrong usage", run: func(t *testing.T, c *kmssdk.Client, _ string) {
			t.Helper()

			sym, err := c.CreateKey(t.Context(), &kmssdk.CreateKeyInput{})
			require.NoError(t, err)

			_, err = c.Encapsulate(t.Context(), &kmssdk.EncapsulateInput{
				KeyId: sym.KeyMetadata.KeyId, EncapsulationAlgorithm: types.EncapsulationAlgorithmSpecMlKem,
			})
			assert.Equal(t, "InvalidKeyUsageException", mlkemErrCode(t, err))
		}},
		{name: "disabled key", run: func(t *testing.T, c *kmssdk.Client, key string) {
			t.Helper()

			_, err := c.DisableKey(t.Context(), &kmssdk.DisableKeyInput{KeyId: aws.String(key)})
			require.NoError(t, err)

			_, err = c.Encapsulate(t.Context(), &kmssdk.EncapsulateInput{
				KeyId: aws.String(key), EncapsulationAlgorithm: types.EncapsulationAlgorithmSpecMlKem,
			})
			assert.Equal(t, "DisabledException", mlkemErrCode(t, err))
		}},
		{name: "bad ciphertext length", run: func(t *testing.T, c *kmssdk.Client, key string) {
			t.Helper()

			_, err := c.Decapsulate(t.Context(), &kmssdk.DecapsulateInput{
				KeyId: aws.String(key), EncapsulationAlgorithm: types.EncapsulationAlgorithmSpecMlKem,
				SharedSecretCiphertextBlob: []byte("short"),
			})
			assert.Equal(t, "InvalidCiphertextException", mlkemErrCode(t, err))
		}},
		{name: "dry run", run: func(t *testing.T, c *kmssdk.Client, key string) {
			t.Helper()

			_, err := c.Encapsulate(t.Context(), &kmssdk.EncapsulateInput{
				KeyId: aws.String(
					key,
				), EncapsulationAlgorithm: types.EncapsulationAlgorithmSpecMlKem, DryRun: aws.Bool(true),
			})
			assert.Equal(t, "DryRunOperationException", mlkemErrCode(t, err))
		}},
		{name: "unsupported spec 512", run: func(t *testing.T, c *kmssdk.Client, _ string) {
			t.Helper()

			_, err := c.CreateKey(t.Context(), &kmssdk.CreateKeyInput{
				KeySpec: types.KeySpecMlKem512, KeyUsage: types.KeyUsageTypeEncapsulateDecapsulate,
			})
			assert.Equal(t, "UnsupportedOperationException", mlkemErrCode(t, err))
		}},
		{name: "spec usage mismatch", run: func(t *testing.T, c *kmssdk.Client, _ string) {
			t.Helper()

			_, err := c.CreateKey(t.Context(), &kmssdk.CreateKeyInput{
				KeySpec: types.KeySpecMlKem768, KeyUsage: types.KeyUsageTypeSignVerify,
			})
			assert.Equal(t, "UnsupportedOperationException", mlkemErrCode(t, err))
		}},
		{name: "encrypt rejects mlkem key", run: func(t *testing.T, c *kmssdk.Client, key string) {
			t.Helper()

			_, err := c.Encrypt(t.Context(), &kmssdk.EncryptInput{KeyId: aws.String(key), Plaintext: []byte("x")})
			require.Error(t, err)
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			c := newTestKMSClient(t, newTestKMSHandler())
			tc.run(t, c, createMLKEMKey(t, c, types.KeySpecMlKem768))
		})
	}
}

func TestMLKEMPublicKeyAndPersistence(t *testing.T) {
	t.Parallel()

	b := kms.NewInMemoryBackend()
	c := newTestKMSClient(t, kms.NewHandler(b))
	keyID := createMLKEMKey(t, c, types.KeySpecMlKem768)

	pub, err := c.GetPublicKey(t.Context(), &kmssdk.GetPublicKeyInput{KeyId: aws.String(keyID)})
	require.NoError(t, err)
	assert.Equal(t, types.KeySpecMlKem768, pub.KeySpec)
	assert.Equal(t, types.KeyUsageTypeEncapsulateDecapsulate, pub.KeyUsage)

	var spki struct {
		Algorithm pkix.AlgorithmIdentifier
		PublicKey asn1.BitString
	}

	_, err = asn1.Unmarshal(pub.PublicKey, &spki)
	require.NoError(t, err)
	assert.Equal(t, "2.16.840.1.101.3.4.4.2", spki.Algorithm.Algorithm.String())

	ek, err := mlkem.NewEncapsulationKey768(spki.PublicKey.Bytes)
	require.NoError(t, err)

	secret, ct := ek.Encapsulate()

	restored := kms.NewInMemoryBackend()
	require.NoError(t, restored.Restore(t.Context(), b.Snapshot(t.Context())))

	rc := newTestKMSClient(t, kms.NewHandler(restored))
	dec, err := rc.Decapsulate(t.Context(), &kmssdk.DecapsulateInput{
		KeyId: aws.String(keyID), EncapsulationAlgorithm: types.EncapsulationAlgorithmSpecMlKem,
		SharedSecretCiphertextBlob: ct,
	})
	require.NoError(t, err)
	assert.Equal(t, secret, dec.SharedSecret)
}
