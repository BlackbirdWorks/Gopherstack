package iam

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"fmt"
)

const wiRSAKeyBits = 2048

// WorkloadJWTKey is the public half of a JWT signer's key.
type WorkloadJWTKey struct {
	SigningAlgorithm string
	KeyAlgorithm     string
	PublicKeyDER     []byte
}

func generateWISignerKey(keyAlgorithm string) ([]byte, []byte, error) {
	var (
		priv any
		pub  any
	)

	switch keyAlgorithm {
	case "RSA_2048":
		k, genErr := rsa.GenerateKey(rand.Reader, wiRSAKeyBits)
		if genErr != nil {
			return nil, nil, genErr
		}

		priv, pub = k, &k.PublicKey
	case "EC_prime256v1":
		k, genErr := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if genErr != nil {
			return nil, nil, genErr
		}

		priv, pub = k, &k.PublicKey
	default:
		return nil, nil, fmt.Errorf("%w: key algorithm %q", ErrInvalidInput, keyAlgorithm)
	}

	privPKCS8, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, nil, err
	}

	pubDER, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return nil, nil, err
	}

	return privPKCS8, pubDER, nil
}

// WorkloadJWTPublicKeys returns the provider's JWT signer public keys, generating each key pair on first use.
func (b *InMemoryBackend) WorkloadJWTPublicKeys(providerArn string) ([]WorkloadJWTKey, error) {
	owner, err := b.providerOwner(providerArn, false)
	if err != nil {
		return nil, err
	}

	owner.mu.Lock("WorkloadJWTPublicKeys")
	defer owner.mu.Unlock()

	p, ok := owner.wiProviders.Get(providerArn)
	if !ok {
		return nil, wiProviderNotFound(providerArn)
	}

	out := make([]WorkloadJWTKey, 0, len(p.JWTSigners))

	for i := range p.JWTSigners {
		s := &p.JWTSigners[i]
		if len(s.PublicKeyDER) == 0 {
			priv, pub, genErr := generateWISignerKey(s.KeyAlgorithm)
			if genErr != nil {
				return nil, genErr
			}

			s.PrivateKeyPKCS8, s.PublicKeyDER = priv, pub
		}

		out = append(out, WorkloadJWTKey{
			SigningAlgorithm: s.SigningAlgorithm, KeyAlgorithm: s.KeyAlgorithm,
			PublicKeyDER: append([]byte(nil), s.PublicKeyDER...),
		})
	}

	owner.wiProviders.Put(p)

	return out, nil
}

// WorkloadTemplateByARN returns a workload identity template from the account its ARN names.
func (b *InMemoryBackend) WorkloadTemplateByARN(tplArn string) (*WorkloadIdentityTemplate, error) {
	if err := validateTemplateArn(tplArn); err != nil {
		return nil, err
	}

	acct, _ := arnAccountID(tplArn)

	owner, ok := b.existingShard(acct)
	if !ok {
		return nil, wiTemplateNotFound(tplArn)
	}

	return owner.GetWorkloadIdentityTemplate(tplArn)
}
