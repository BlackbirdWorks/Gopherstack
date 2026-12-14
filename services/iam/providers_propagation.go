package iam

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
)

// UpdateOIDCProviderInput carries UpdateOpenIDConnectProvider's parameters.
type UpdateOIDCProviderInput struct {
	ContextProvider              *OIDCContextProvider
	IdentityCenterInstanceArn    string
	RemoveContextProvider        bool
	RemoveIdentityCenterInstance bool
}

func parseOIDCContextProvider(vals url.Values) *OIDCContextProvider {
	const prefix = "ContextProvider."

	cp := &OIDCContextProvider{
		SubjectSourceKey:     vals.Get(prefix + "SubjectSourceKey"),
		SubjectTypeSourceKey: vals.Get(prefix + "SubjectTypeSourceKey"),
		SubjectTypeValue:     vals.Get(prefix + "SubjectTypeValue"),
	}

	for i := 1; ; i++ {
		src := vals.Get(fmt.Sprintf("%sKeyDefinitionList.member.%d.SourceKey", prefix, i))
		dst := vals.Get(fmt.Sprintf("%sKeyDefinitionList.member.%d.TargetKey", prefix, i))

		if src == "" && dst == "" {
			break
		}

		cp.KeyDefinitionList = append(cp.KeyDefinitionList, OIDCContextProviderKey{SourceKey: src, TargetKey: dst})
	}

	if cp.SubjectSourceKey == "" && cp.SubjectTypeSourceKey == "" && cp.SubjectTypeValue == "" &&
		len(cp.KeyDefinitionList) == 0 {
		return nil
	}

	return cp
}

func parseUpdateOIDCInput(vals url.Values) UpdateOIDCProviderInput {
	return UpdateOIDCProviderInput{
		ContextProvider:              parseOIDCContextProvider(vals),
		IdentityCenterInstanceArn:    vals.Get("IdentityCenterInstanceArn"),
		RemoveContextProvider:        vals.Get("RemoveContextProvider") == credTrue,
		RemoveIdentityCenterInstance: vals.Get("RemoveIdentityCenterInstance") == credTrue,
	}
}

func cloneOIDCContextProvider(cp *OIDCContextProvider) *OIDCContextProvider {
	if cp == nil {
		return nil
	}

	out := *cp
	out.KeyDefinitionList = slices.Clone(cp.KeyDefinitionList)

	return &out
}

func oidcContextProviderXML(cp *OIDCContextProvider) *OIDCContextProviderXML {
	if cp == nil {
		return nil
	}

	out := &OIDCContextProviderXML{
		SubjectSourceKey:     cp.SubjectSourceKey,
		SubjectTypeSourceKey: cp.SubjectTypeSourceKey,
		SubjectTypeValue:     cp.SubjectTypeValue,
	}

	for _, k := range cp.KeyDefinitionList {
		out.KeyDefinitionList = append(out.KeyDefinitionList, OIDCContextProviderKeyXML(k))
	}

	return out
}

func validateOIDCPropagation(cp *OIDCContextProvider, identityCenterArn string) error {
	if cp != nil {
		for _, k := range cp.KeyDefinitionList {
			if k.SourceKey == "" || k.TargetKey == "" {
				return fmt.Errorf("%w: each KeyDefinitionList entry needs a SourceKey and a TargetKey", ErrInvalidInput)
			}
		}
	}

	if identityCenterArn != "" && !strings.Contains(identityCenterArn, ":sso:::instance/") {
		return fmt.Errorf("%w: IdentityCenterInstanceArn %q is not an IAM Identity Center instance ARN",
			ErrInvalidInput, identityCenterArn)
	}

	if identityCenterArn != "" && cp == nil {
		return fmt.Errorf("%w: an IAM Identity Center association requires a ContextProvider", ErrInvalidInput)
	}

	return nil
}

func validateOIDCUpdate(in UpdateOIDCProviderInput) error {
	setsContext := in.ContextProvider != nil || in.RemoveContextProvider
	setsCenter := in.IdentityCenterInstanceArn != "" || in.RemoveIdentityCenterInstance

	switch {
	case in.ContextProvider != nil && in.RemoveContextProvider:
		return fmt.Errorf("%w: ContextProvider and RemoveContextProvider cannot be combined", ErrInvalidInput)
	case in.IdentityCenterInstanceArn != "" && in.RemoveIdentityCenterInstance:
		return fmt.Errorf(
			"%w: IdentityCenterInstanceArn and RemoveIdentityCenterInstance cannot be combined", ErrInvalidInput)
	case setsContext && setsCenter:
		return fmt.Errorf(
			"%w: a request can change either the context provider or the Identity Center association, not both",
			ErrInvalidInput)
	case !setsContext && !setsCenter:
		return fmt.Errorf("%w: the request does not change anything", ErrInvalidInput)
	}

	if in.IdentityCenterInstanceArn != "" && !strings.Contains(in.IdentityCenterInstanceArn, ":sso:::instance/") {
		return fmt.Errorf("%w: IdentityCenterInstanceArn %q is not an IAM Identity Center instance ARN",
			ErrInvalidInput, in.IdentityCenterInstanceArn)
	}

	return validateOIDCPropagation(in.ContextProvider, "")
}

// UpdateOpenIDConnectProvider sets, changes or removes the context provider or the IAM Identity Center association.
func (b *InMemoryBackend) UpdateOpenIDConnectProvider(providerArn string, in UpdateOIDCProviderInput) error {
	if err := validateOIDCUpdate(in); err != nil {
		return err
	}

	b.mu.Lock("UpdateOpenIDConnectProvider")
	defer b.mu.Unlock()

	p, ok := b.oidcProviders.Get(providerArn)
	if !ok {
		return fmt.Errorf("%w: OIDC provider %q not found", ErrOIDCProviderNotFound, providerArn)
	}

	switch {
	case in.ContextProvider != nil:
		p.ContextProvider = cloneOIDCContextProvider(in.ContextProvider)
	case in.RemoveContextProvider:
		if p.IdentityCenterInstanceArn != "" {
			return fmt.Errorf("%w: remove the IAM Identity Center association before the context provider",
				ErrInvalidInput)
		}

		p.ContextProvider = nil
	case in.IdentityCenterInstanceArn != "":
		if p.ContextProvider == nil {
			return fmt.Errorf("%w: an IAM Identity Center association requires a ContextProvider", ErrInvalidInput)
		}

		p.IdentityCenterInstanceArn = in.IdentityCenterInstanceArn
	case in.RemoveIdentityCenterInstance:
		p.IdentityCenterInstanceArn = ""
	}

	b.oidcProviders.Put(p)

	return nil
}
