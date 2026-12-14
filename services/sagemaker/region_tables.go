package sagemaker

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"fmt"
	"strings"

	"github.com/blackbirdworks/gopherstack/pkgs/awserr"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	"github.com/blackbirdworks/gopherstack/pkgs/store"
)

// ErrResourceAlreadyExists is the wire ResourceAlreadyExists exception.
var ErrResourceAlreadyExists = awserr.New("ResourceAlreadyExists", awserr.ErrConflict)

var errResourceInUse = awserr.New("ResourceInUse", awserr.ErrConflict)

// idemKey records the ClientToken a resource was created with so a retry with
// the same token and request returns the original resource.
type idemKey struct {
	ClientToken string `json:"ClientToken,omitempty"`
	Fingerprint string `json:"Fingerprint,omitempty"`
}

func newIdemKey(token string, body []byte) idemKey {
	if token == "" {
		return idemKey{}
	}

	sum := sha256.Sum256(body)

	return idemKey{ClientToken: token, Fingerprint: hex.EncodeToString(sum[:])}
}

// matches reports whether k is a retry of the request that created a resource
// stamped with have; a reused token with a different request is an error.
func (k idemKey) matches(have idemKey) (bool, error) {
	if k.ClientToken == "" || k.ClientToken != have.ClientToken {
		return false, nil
	}

	if k.Fingerprint != have.Fingerprint {
		return false, fmt.Errorf("%w: ClientToken %q was used with different parameters", ErrValidation, k.ClientToken)
	}

	return true, nil
}

func regionTable[V any](
	reg *store.Registry, m map[string]*store.Table[V], name, r string, key func(*V) string,
) *store.Table[V] {
	if m[r] == nil {
		m[r] = store.Register(reg, name+":"+r, store.New(key))
	}

	return m[r]
}

func regionTableRO[V any](m map[string]*store.Table[V], r string, key func(*V) string) *store.Table[V] {
	if v := m[r]; v != nil {
		return v
	}

	return store.New(key)
}

func resourceNotFound(kind, id string) error {
	return fmt.Errorf("%w: %s %q not found", ErrResourceNotFound, kind, id)
}

func resourceAlreadyExists(kind, id string) error {
	return fmt.Errorf("%w: %s %q already exists", ErrResourceAlreadyExists, kind, id)
}

func resourceInUse(format string, args ...any) error {
	return fmt.Errorf("%w: %s", errResourceInUse, fmt.Sprintf(format, args...))
}

func conflictErr(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrConflictException, fmt.Sprintf(format, args...))
}

func validationErr(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrValidation, fmt.Sprintf(format, args...))
}

func decodeBody[T any](body []byte) (T, error) {
	var req T

	if err := json.Unmarshal(body, &req, jsonx.V1()); err != nil {
		return req, fmt.Errorf("%w: %w", errInvalidRequest, err)
	}

	return req, nil
}

func marshalWire(v any) ([]byte, error) {
	return json.Marshal(v, jsonx.V1())
}

// requireStrings returns a validation error naming the first empty value.
func requireStrings(pairs ...string) error {
	for i := 0; i+1 < len(pairs); i += 2 {
		if pairs[i+1] == "" {
			return fmt.Errorf("%w: %s is required", errInvalidRequest, pairs[i])
		}
	}

	return nil
}

// arnResource returns the resource part of an ARN after the "prefix/".
func arnResource(arnStr, prefix string) (string, bool) {
	parts := strings.SplitN(arnStr, ":", 6) //nolint:mnd // ARN has six fields
	if len(parts) != 6 || parts[0] != "arn" || parts[2] != sagemakerService {
		return "", false
	}

	rest, ok := strings.CutPrefix(parts[5], prefix+"/")

	return rest, ok && rest != ""
}

func arnRegionAccount(arnStr string) (string, string, bool) {
	parts := strings.SplitN(arnStr, ":", 6) //nolint:mnd // ARN has six fields
	if len(parts) != 6 || parts[0] != "arn" || parts[2] != sagemakerService {
		return "", "", false
	}

	return parts[3], parts[4], true
}
