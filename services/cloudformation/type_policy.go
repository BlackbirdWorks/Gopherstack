package cloudformation

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

const (
	typePolicyMaxLen        = 8192
	typePolicyMaxStatements = 25
	typePolicyMaxPrincipals = 50
	typePolicyVersion       = "2012-10-17"
	typePolicyAction        = "cloudformation:DescribeType"
	registryTypeResource    = "RESOURCE"
)

var (
	// ErrTypePolicyNotFound is a GetTypePolicy for a type with no policy.
	ErrTypePolicyNotFound = errors.New("type policy not found")
	// ErrTypePolicyInvalid is a PutTypePolicy document that breaks the policy rules.
	ErrTypePolicyInvalid = errors.New("invalid type policy")
	// ErrTypePolicyUnsupportedType is a type policy request for a type that cannot be shared.
	ErrTypePolicyUnsupportedType = errors.New("only private resource types can have a type policy")
)

var (
	sidPattern       = regexp.MustCompile(`^[A-Za-z0-9]+$`)
	accountPrincipal = regexp.MustCompile(`^(\d{12}|arn:aws[a-z-]*:iam::\d{12}:root)$`)
)

// TypePolicy is the sharing policy attached to a private resource type.
type TypePolicy struct {
	PolicyDocument string `json:"typePolicyDoc"`
	UpdatedAt      string `json:"updatedAt"`
}

type typePolicyStatement struct {
	Action       any            `json:"Action"`
	Resource     any            `json:"Resource"`
	Principal    any            `json:"Principal"`
	NotAction    any            `json:"NotAction"`
	NotResource  any            `json:"NotResource"`
	NotPrincipal any            `json:"NotPrincipal"`
	Condition    map[string]any `json:"Condition"`
	Sid          string         `json:"Sid"`
	Effect       string         `json:"Effect"`
}

type typePolicyDoc struct {
	Statement any    `json:"Statement"`
	Version   string `json:"Version"`
}

func (b *InMemoryBackend) privateResourceTypeARNLocked(typeKind, typeName string) (string, error) {
	if typeKind != registryTypeResource {
		return "", fmt.Errorf("%w: Type must be RESOURCE", ErrTypePolicyUnsupportedType)
	}

	key := b.buildTypeARN(typeName)

	t, ok := b.typeRegistry.Get(key)
	if !ok {
		return "", fmt.Errorf("%w: %s", ErrTypeNotFound, typeName)
	}

	if t.IsActivated || t.IsPublished {
		return "", fmt.Errorf("%w: %s", ErrTypePolicyUnsupportedType, typeName)
	}

	return key, nil
}

// PutTypePolicy replaces the type's sharing policy after checking it against the documented rules.
func (b *InMemoryBackend) PutTypePolicy(typeKind, typeName, document string) error {
	b.mu.Lock("PutTypePolicy")
	defer b.mu.Unlock()

	key, err := b.privateResourceTypeARNLocked(typeKind, typeName)
	if err != nil {
		return err
	}

	if err = validateTypePolicy(document, key); err != nil {
		return err
	}

	b.typePolicies[key] = TypePolicy{PolicyDocument: document, UpdatedAt: time.Now().UTC().Format(time.RFC3339)}

	return nil
}

// GetTypePolicy returns the type's sharing policy and the account that owns it.
func (b *InMemoryBackend) GetTypePolicy(typeKind, typeName string) (TypePolicy, string, error) {
	b.mu.RLock("GetTypePolicy")
	defer b.mu.RUnlock()

	key, err := b.privateResourceTypeARNLocked(typeKind, typeName)
	if err != nil {
		return TypePolicy{}, "", err
	}

	p, ok := b.typePolicies[key]
	if !ok {
		return TypePolicy{}, "", fmt.Errorf("%w: %s", ErrTypePolicyNotFound, typeName)
	}

	return p, b.accountID, nil
}

// DeleteTypePolicy drops the type's sharing policy; a type with none is left unchanged.
func (b *InMemoryBackend) DeleteTypePolicy(typeKind, typeName string) error {
	b.mu.Lock("DeleteTypePolicy")
	defer b.mu.Unlock()

	key, err := b.privateResourceTypeARNLocked(typeKind, typeName)
	if err != nil {
		return err
	}

	delete(b.typePolicies, key)

	return nil
}

func validateTypePolicy(document, typeARN string) error {
	if len(document) > typePolicyMaxLen {
		return fmt.Errorf("%w: document exceeds %d characters", ErrTypePolicyInvalid, typePolicyMaxLen)
	}

	var doc typePolicyDoc
	if err := json.Unmarshal([]byte(document), &doc, jsonx.V1()); err != nil {
		return fmt.Errorf("%w: document is not valid JSON", ErrTypePolicyInvalid)
	}

	if doc.Version != typePolicyVersion {
		return fmt.Errorf("%w: Version must be %s", ErrTypePolicyInvalid, typePolicyVersion)
	}

	stmts, err := typePolicyStatements(doc.Statement)
	if err != nil {
		return err
	}

	for _, st := range stmts {
		if err = validateTypePolicyStatement(st, typeARN); err != nil {
			return err
		}
	}

	return nil
}

func typePolicyStatements(raw any) ([]typePolicyStatement, error) {
	buf, err := json.Marshal(raw, jsonx.V1())
	if err != nil {
		return nil, fmt.Errorf("%w: Statement is malformed", ErrTypePolicyInvalid)
	}

	var stmts []typePolicyStatement

	switch raw.(type) {
	case []any:
		err = json.Unmarshal(buf, &stmts, jsonx.V1())
	case map[string]any:
		var one typePolicyStatement
		if err = json.Unmarshal(buf, &one, jsonx.V1()); err == nil {
			stmts = []typePolicyStatement{one}
		}
	default:
		err = ErrTypePolicyInvalid
	}

	if err != nil || len(stmts) < 1 || len(stmts) > typePolicyMaxStatements {
		return nil, fmt.Errorf(
			"%w: Statement must hold 1 to %d statements",
			ErrTypePolicyInvalid,
			typePolicyMaxStatements,
		)
	}

	return stmts, nil
}

func validateTypePolicyStatement(st typePolicyStatement, typeARN string) error {
	if st.NotAction != nil || st.NotResource != nil || st.NotPrincipal != nil {
		return fmt.Errorf("%w: NotAction, NotResource and NotPrincipal are not supported", ErrTypePolicyInvalid)
	}

	if st.Sid != "" && !sidPattern.MatchString(st.Sid) {
		return fmt.Errorf("%w: Sid must be alphanumeric", ErrTypePolicyInvalid)
	}

	if st.Effect != stackPolicyEffectAllow && st.Effect != stackPolicyEffectDeny {
		return fmt.Errorf("%w: Effect must be Allow or Deny", ErrTypePolicyInvalid)
	}

	if !singleValue(st.Action, typePolicyAction) {
		return fmt.Errorf("%w: Action must be exactly %s", ErrTypePolicyInvalid, typePolicyAction)
	}

	if !singleValue(st.Resource, typeARN) {
		return fmt.Errorf("%w: Resource must be the unversioned type ARN %s", ErrTypePolicyInvalid, typeARN)
	}

	return validatePolicyPrincipal(st.Principal, st.Condition)
}

func singleValue(raw any, want string) bool {
	switch v := raw.(type) {
	case string:
		return v == want
	case []any:
		return len(v) == 1 && v[0] == want
	}

	return false
}

func validatePolicyPrincipal(principal any, cond map[string]any) error {
	if s, ok := principal.(string); ok && s == "*" {
		return validateOrgCondition(cond)
	}

	m, ok := principal.(map[string]any)
	if !ok || len(m) != 1 || m["AWS"] == nil {
		return fmt.Errorf("%w: Principal must be \"*\" or an AWS principal", ErrTypePolicyInvalid)
	}

	var ids []string

	switch v := m["AWS"].(type) {
	case string:
		ids = []string{v}
	case []any:
		for _, e := range v {
			s, isStr := e.(string)
			if !isStr {
				return fmt.Errorf("%w: AWS principals must be strings", ErrTypePolicyInvalid)
			}

			ids = append(ids, s)
		}
	}

	if len(ids) < 1 || len(ids) > typePolicyMaxPrincipals ||
		slices.ContainsFunc(ids, func(id string) bool { return !accountPrincipal.MatchString(id) }) {
		return fmt.Errorf("%w: AWS principal must list 1 to %d account IDs or account root ARNs",
			ErrTypePolicyInvalid, typePolicyMaxPrincipals)
	}

	return nil
}

func validateOrgCondition(cond map[string]any) error {
	if len(cond) == 0 {
		return fmt.Errorf("%w: a \"*\" principal needs an aws:PrincipalOrgID or aws:PrincipalOrgPaths condition",
			ErrTypePolicyInvalid)
	}

	for op, raw := range cond {
		keys, _ := raw.(map[string]any)

		for key := range keys {
			valid := (op == "StringEquals" && key == "aws:PrincipalOrgID") ||
				((op == "ForAnyValue:StringEquals" || op == "ForAnyValue:StringLike") && key == "aws:PrincipalOrgPaths")
			if !valid {
				return fmt.Errorf("%w: unsupported condition %s on %s", ErrTypePolicyInvalid, op, key)
			}
		}

		if len(keys) == 0 {
			return fmt.Errorf("%w: empty condition operator %s", ErrTypePolicyInvalid, op)
		}
	}

	return nil
}
