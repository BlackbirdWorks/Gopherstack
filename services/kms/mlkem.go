package kms

import (
	"context"
	"crypto/mlkem"
	"crypto/x509/pkix"
	"encoding/asn1"
	"errors"
	"fmt"
)

const (
	keySpecMLKEM512  = "ML_KEM_512"
	keySpecMLKEM768  = "ML_KEM_768"
	keySpecMLKEM1024 = "ML_KEM_1024"

	// KeyUsageEncapsulateDecapsulate is the key usage for ML-KEM keys.
	KeyUsageEncapsulateDecapsulate = "ENCAPSULATE_DECAPSULATE"

	algoMLKEM     = "ML_KEM"
	opEncapsulate = "Encapsulate"
	opDecapsulate = "Decapsulate"

	bitsPerByte            = 8
	mlkemSharedSecretBytes = 32
	mlkem768CiphertextLen  = 1088
	mlkem1024CiphertextLen = 1568
)

var errMLKEMNotAvailable = errors.New("ML_KEM_512 is not implemented")

func oidMLKEM768() asn1.ObjectIdentifier {
	return asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 4, 2}
}
func oidMLKEM1024() asn1.ObjectIdentifier {
	return asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 4, 3}
}

func generateMLKEMKeyMaterial(spec string) (*keyMaterial, error) {
	switch spec {
	case keySpecMLKEM768:
		dk, err := mlkem.GenerateKey768()
		if err != nil {
			return nil, fmt.Errorf("generating ML-KEM-768 key: %w", err)
		}

		return &keyMaterial{mlkem768: dk}, nil
	case keySpecMLKEM1024:
		dk, err := mlkem.GenerateKey1024()
		if err != nil {
			return nil, fmt.Errorf("generating ML-KEM-1024 key: %w", err)
		}

		return &keyMaterial{mlkem1024: dk}, nil
	default:
		return nil, fmt.Errorf("%w: %w: %s", ErrUnsupportedParameter, errMLKEMNotAvailable, spec)
	}
}

func mlkemSeed(km *keyMaterial) (string, []byte, bool) {
	switch {
	case km.mlkem768 != nil:
		return keySpecMLKEM768, km.mlkem768.Bytes(), true
	case km.mlkem1024 != nil:
		return keySpecMLKEM1024, km.mlkem1024.Bytes(), true
	default:
		return "", nil, false
	}
}

func mlkemFromSeed(spec string, seed []byte) (*keyMaterial, error) {
	switch spec {
	case keySpecMLKEM768:
		dk, err := mlkem.NewDecapsulationKey768(seed)
		if err != nil {
			return nil, fmt.Errorf("restoring ML-KEM-768 key: %w", err)
		}

		return &keyMaterial{mlkem768: dk}, nil
	case keySpecMLKEM1024:
		dk, err := mlkem.NewDecapsulationKey1024(seed)
		if err != nil {
			return nil, fmt.Errorf("restoring ML-KEM-1024 key: %w", err)
		}

		return &keyMaterial{mlkem1024: dk}, nil
	default:
		return nil, fmt.Errorf("%w: %s", errUnsupportedKeyType, spec)
	}
}

type mlkemSubjectPublicKeyInfo struct {
	Algorithm pkix.AlgorithmIdentifier
	PublicKey asn1.BitString
}

func mlkemPublicKeyDER(km *keyMaterial) ([]byte, bool, error) {
	var (
		oid asn1.ObjectIdentifier
		raw []byte
	)

	switch {
	case km.mlkem768 != nil:
		oid, raw = oidMLKEM768(), km.mlkem768.EncapsulationKey().Bytes()
	case km.mlkem1024 != nil:
		oid, raw = oidMLKEM1024(), km.mlkem1024.EncapsulationKey().Bytes()
	default:
		return nil, false, nil
	}

	der, err := asn1.Marshal(mlkemSubjectPublicKeyInfo{
		Algorithm: pkix.AlgorithmIdentifier{Algorithm: oid},
		PublicKey: asn1.BitString{Bytes: raw, BitLength: len(raw) * bitsPerByte},
	})
	if err != nil {
		return nil, true, fmt.Errorf("marshaling ML-KEM public key: %w", err)
	}

	return der, true, nil
}

func validateMLKEMRequest(algorithm string) error {
	if algorithm != algoMLKEM {
		return fmt.Errorf("%w: EncapsulationAlgorithm must be %s, got %q", ErrValidation, algoMLKEM, algorithm)
	}

	return nil
}

func (b *InMemoryBackend) mlkemKey(
	ctx context.Context, keyID, op string, grantTokens []string,
) (*Key, *keyMaterial, error) {
	region := getRegion(ctx, b.defaultRegion)

	key, err := b.lookupKey(ctx, keyID, ErrKeyNotFound)
	if err != nil {
		return nil, nil, err
	}

	if key.KeyState != KeyStateEnabled {
		return nil, nil, keyStateError(key)
	}

	if key.KeyUsage != KeyUsageEncapsulateDecapsulate {
		return nil, nil, fmt.Errorf(
			"%w: key %q must have KeyUsage=%s for %s",
			ErrInvalidKeyUsage, key.KeyID, KeyUsageEncapsulateDecapsulate, op,
		)
	}

	if err = b.validateGrantTokenPresence(grantTokens, op); err != nil {
		return nil, nil, err
	}

	km, err := b.requireKeyMaterial(region, key)
	if err != nil {
		return nil, nil, err
	}

	return key, km, nil
}

// Encapsulate generates a shared secret and its ML-KEM encapsulation under the key's public key.
func (b *InMemoryBackend) Encapsulate(ctx context.Context, input *EncapsulateInput) (*EncapsulateOutput, error) {
	if err := validateMLKEMRequest(input.EncapsulationAlgorithm); err != nil {
		return nil, err
	}

	b.mu.RLock(opEncapsulate)
	defer b.mu.RUnlock()

	key, km, err := b.mlkemKey(ctx, input.KeyID, opEncapsulate, input.GrantTokens)
	if err != nil {
		return nil, err
	}

	if input.DryRun {
		return nil, ErrDryRun
	}

	var secret, ciphertext []byte

	switch {
	case km.mlkem768 != nil:
		secret, ciphertext = km.mlkem768.EncapsulationKey().Encapsulate()
	case km.mlkem1024 != nil:
		secret, ciphertext = km.mlkem1024.EncapsulationKey().Encapsulate()
	default:
		return nil, errNoAsymmetricKey
	}

	b.recordLastUsage(getRegion(ctx, b.defaultRegion), key.KeyID, opEncapsulate)

	return &EncapsulateOutput{
		KeyID:                      key.Arn,
		EncapsulationAlgorithm:     algoMLKEM,
		SharedSecret:               secret,
		SharedSecretCiphertextBlob: ciphertext,
	}, nil
}

// Decapsulate recovers the shared secret from an ML-KEM encapsulation; a wrong-key or altered
// ciphertext of the right length yields an unrelated pseudo-random secret (implicit rejection).
func (b *InMemoryBackend) Decapsulate(ctx context.Context, input *DecapsulateInput) (*DecapsulateOutput, error) {
	if err := validateMLKEMRequest(input.EncapsulationAlgorithm); err != nil {
		return nil, err
	}

	if len(input.SharedSecretCiphertextBlob) == 0 {
		return nil, fmt.Errorf("%w: SharedSecretCiphertextBlob must not be empty", ErrValidation)
	}

	b.mu.RLock(opDecapsulate)
	defer b.mu.RUnlock()

	key, km, err := b.mlkemKey(ctx, input.KeyID, opDecapsulate, input.GrantTokens)
	if err != nil {
		return nil, err
	}

	var secret []byte

	switch {
	case km.mlkem768 != nil:
		secret, err = decapsulate(len(input.SharedSecretCiphertextBlob), mlkem768CiphertextLen, key.KeyID,
			func() ([]byte, error) { return km.mlkem768.Decapsulate(input.SharedSecretCiphertextBlob) })
	case km.mlkem1024 != nil:
		secret, err = decapsulate(len(input.SharedSecretCiphertextBlob), mlkem1024CiphertextLen, key.KeyID,
			func() ([]byte, error) { return km.mlkem1024.Decapsulate(input.SharedSecretCiphertextBlob) })
	default:
		err = errNoAsymmetricKey
	}

	if err != nil {
		return nil, err
	}

	if input.DryRun {
		return nil, ErrDryRun
	}

	b.recordLastUsage(getRegion(ctx, b.defaultRegion), key.KeyID, opDecapsulate)

	return &DecapsulateOutput{
		KeyID:                  key.Arn,
		EncapsulationAlgorithm: algoMLKEM,
		SharedSecret:           secret,
	}, nil
}

func decapsulate(got, want int, keyID string, run func() ([]byte, error)) ([]byte, error) {
	if got != want {
		return nil, fmt.Errorf(
			"%w: SharedSecretCiphertextBlob is %d bytes, key %q needs %d", ErrInvalidCiphertext, got, keyID, want,
		)
	}

	return run()
}
