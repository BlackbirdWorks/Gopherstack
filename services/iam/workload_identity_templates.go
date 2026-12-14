package iam

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/page"
)

var (
	wiFilterRe           = regexp.MustCompile(`^\s*service_principal\s*=\s*"([^"]*)"\s*$`)
	wiServicePrincipalRe = regexp.MustCompile(`^[a-z0-9-]+(\.[a-z0-9-]+)*\.amazonaws\.com(\.cn)?$`)
	wiPathPrefixRe       = regexp.MustCompile(`^[\w+=,.@-]+(/[\w+=,.@-]+)*$`)
)

// AddWorkloadIdentityTemplateDefinitionInternal seeds a service-owned template
// definition. Definitions are owned by AWS services and have no create
// operation in the IAM API, so this is the only way they enter the backend.
func (b *InMemoryBackend) AddWorkloadIdentityTemplateDefinitionInternal(
	d WorkloadIdentityTemplateDefinition,
) *WorkloadIdentityTemplateDefinition {
	b.mu.Lock("AddWorkloadIdentityTemplateDefinitionInternal")
	defer b.mu.Unlock()

	cp := d
	cp.Parameters = slices.Clone(d.Parameters)
	b.wiDefinitions.Put(&cp)

	out := cp

	return &out
}

func (b *InMemoryBackend) templateDefinition(defArn string) (*WorkloadIdentityTemplateDefinition, bool) {
	for _, bk := range []*InMemoryBackend{b, b.rootBackend()} {
		bk.mu.RLock("templateDefinition")
		d, ok := bk.wiDefinitions.Get(defArn)

		var cp WorkloadIdentityTemplateDefinition
		if ok {
			cp = *d
		}

		bk.mu.RUnlock()

		if ok {
			return &cp, true
		}
	}

	return nil, false
}

func renderTemplateDefinition(
	d *WorkloadIdentityTemplateDefinition, in *CreateWorkloadIdentityTemplateInput,
) error {
	values := make(map[string]string, len(d.Parameters))

	for _, name := range d.Parameters {
		v, ok := in.ReplacementValues[name]
		if !ok || len(v) == 0 {
			return fmt.Errorf("%w: ReplacementValues must supply a value for %q", ErrInvalidInput, name)
		}

		values[name] = strings.Join(v, ",")
	}

	for name := range in.ReplacementValues {
		if !slices.Contains(d.Parameters, name) {
			return fmt.Errorf("%w: template definition has no open value named %q", ErrInvalidInput, name)
		}
	}

	in.Name = substituteTemplateParams(d.Name, values)
	in.ProviderArn = substituteTemplateParams(d.ProviderArn, values)
	in.PathPattern = substituteTemplateParams(d.PathPattern, values)
	in.PathPrefix = substituteTemplateParams(d.PathPrefix, values)
	in.Description = substituteTemplateParams(d.Description, values)
	in.AttestationPolicy = substituteTemplateParams(d.AttestationPolicy, values)
	in.ResourceScope = d.ResourceScope

	return nil
}

func validateWITemplateInput(in *CreateWorkloadIdentityTemplateInput) error {
	if in.TemplateDefinitionID != "" {
		if in.Name != "" || in.ProviderArn != "" || in.PathPattern != "" || in.PathPrefix != "" ||
			in.Description != "" || in.AttestationPolicy != "" || in.ResourceScope != "" {
			return fmt.Errorf("%w: only TemplateDefinition and Tags are allowed in template definition mode",
				ErrInvalidInput)
		}

		return checkTagLimit(nil, in.Tags)
	}

	if len(in.ReplacementValues) > 0 {
		return fmt.Errorf("%w: ReplacementValues requires a TemplateDefinition", ErrInvalidInput)
	}

	if in.Name == "" || in.ProviderArn == "" || in.PathPattern == "" {
		return fmt.Errorf(
			"%w: Name, WorkloadIdentityProviderArn and PathPattern are required without a TemplateDefinition",
			ErrInvalidInput,
		)
	}

	return checkTagLimit(nil, in.Tags)
}

func validateRenderedWITemplate(in *CreateWorkloadIdentityTemplateInput) error {
	if len(in.Name) > wiMaxNameLen || !wiNameRe.MatchString(in.Name) {
		return fmt.Errorf("%w: Name must be 1-%d characters of [\\w+=,.@-]", ErrInvalidInput, wiMaxNameLen)
	}

	if in.PathPrefix != "" && !wiPathPrefixRe.MatchString(in.PathPrefix) {
		return fmt.Errorf("%w: PathPrefix must be slash-separated segments with no leading, trailing or empty segment",
			ErrInvalidInput)
	}

	if len(in.Description) > wiMaxDescriptionLen {
		return fmt.Errorf("%w: Description must be at most %d characters", ErrInvalidInput, wiMaxDescriptionLen)
	}

	if len(in.AttestationPolicy) > wiMaxPolicyLen {
		return fmt.Errorf("%w: AttestationPolicy must be at most %d characters", ErrInvalidInput, wiMaxPolicyLen)
	}

	switch in.ResourceScope {
	case "":
		in.ResourceScope = wiScopeAccount
	case wiScopeAccount, wiScopeOrganization:
	default:
		return fmt.Errorf("%w: ResourceScope %q is not valid", ErrInvalidInput, in.ResourceScope)
	}

	return nil
}

func wiProviderNameFromArn(providerArn string) string {
	_, name, _ := strings.Cut(providerArn, ":workload-identity-provider/")

	return name
}

// CreateWorkloadIdentityTemplate creates a template under a provider.
func (b *InMemoryBackend) CreateWorkloadIdentityTemplate(
	in CreateWorkloadIdentityTemplateInput,
) (*WorkloadIdentityTemplate, error) {
	if err := validateWITemplateInput(&in); err != nil {
		return nil, err
	}

	if in.TemplateDefinitionID != "" {
		d, ok := b.templateDefinition(in.TemplateDefinitionID)
		if !ok {
			return nil, fmt.Errorf("%w: template definition %q not found",
				ErrWorkloadIdentityNotFound, in.TemplateDefinitionID)
		}

		if err := renderTemplateDefinition(d, &in); err != nil {
			return nil, err
		}
	}

	if err := validateRenderedWITemplate(&in); err != nil {
		return nil, err
	}

	owner, err := b.providerOwner(in.ProviderArn, false)
	if err != nil {
		return nil, err
	}

	owner.mu.RLock("CreateWorkloadIdentityTemplate")
	prov, _ := owner.wiProviders.Get(in.ProviderArn)
	providerScope := prov.ResourceScope
	owner.mu.RUnlock()

	if in.ResourceScope == wiScopeOrganization {
		if providerScope != wiScopeOrganization {
			return nil, fmt.Errorf("%w: an ORGANIZATION-scoped template must reference an organization-scoped provider",
				ErrInvalidInput)
		}

		release, bErr := b.beginOrgScopedWrite()
		if bErr != nil {
			return nil, bErr
		}

		defer release()
	}

	b.mu.Lock("CreateWorkloadIdentityTemplate")
	defer b.mu.Unlock()

	tplArn := arn.Build("iam", "", b.accountID,
		"workload-identity-template/"+wiProviderNameFromArn(in.ProviderArn)+"/"+in.Name)

	if _, exists := b.wiTemplates.Get(tplArn); exists {
		return nil, fmt.Errorf("%w: workload identity template %q already exists",
			ErrWorkloadIdentityAlreadyExists, in.Name)
	}

	t := WorkloadIdentityTemplate{
		Arn:                  tplArn,
		TemplateID:           newID("WIT"),
		Name:                 in.Name,
		PathPattern:          in.PathPattern,
		PathPrefix:           in.PathPrefix,
		ResourceScope:        in.ResourceScope,
		ProviderArn:          in.ProviderArn,
		Description:          in.Description,
		AttestationPolicy:    in.AttestationPolicy,
		TemplateDefinitionID: in.TemplateDefinitionID,
		CreateDate:           b.wiNow(),
		Tags:                 maps.Clone(in.Tags),
	}
	b.wiTemplates.Put(&t)

	return cloneWITemplate(&t), nil
}

func cloneWITemplate(t *WorkloadIdentityTemplate) *WorkloadIdentityTemplate {
	cp := *t
	cp.Tags = maps.Clone(t.Tags)

	return &cp
}

func wiTemplateNotFound(tplArn string) error {
	return fmt.Errorf("%w: workload identity template %q not found", ErrWorkloadIdentityNotFound, tplArn)
}

func validateTemplateArn(tplArn string) error {
	if _, ok := arnAccountID(tplArn); !ok || !strings.Contains(tplArn, ":workload-identity-template/") {
		return fmt.Errorf("%w: %q is not a workload identity template ARN", ErrInvalidInput, tplArn)
	}

	return nil
}

func (b *InMemoryBackend) mutateWITemplate(
	tplArn, op string, fn func(*WorkloadIdentityTemplate) error,
) error {
	if err := validateTemplateArn(tplArn); err != nil {
		return err
	}

	b.mu.Lock(op)
	defer b.mu.Unlock()

	t, ok := b.wiTemplates.Get(tplArn)
	if !ok {
		return wiTemplateNotFound(tplArn)
	}

	if err := fn(t); err != nil {
		return err
	}

	b.wiTemplates.Put(t)

	return nil
}

// GetWorkloadIdentityTemplate returns a template by ARN.
func (b *InMemoryBackend) GetWorkloadIdentityTemplate(tplArn string) (*WorkloadIdentityTemplate, error) {
	if err := validateTemplateArn(tplArn); err != nil {
		return nil, err
	}

	b.mu.RLock("GetWorkloadIdentityTemplate")
	defer b.mu.RUnlock()

	t, ok := b.wiTemplates.Get(tplArn)
	if !ok {
		return nil, wiTemplateNotFound(tplArn)
	}

	return cloneWITemplate(t), nil
}

func parseTemplateFilter(filter string) (string, error) {
	m := wiFilterRe.FindStringSubmatch(filter)
	if m == nil || strings.TrimSpace(m[1]) == "" {
		return "", fmt.Errorf(`%w: Filter must read service_principal = "<principal>"`, ErrInvalidInput)
	}

	if !wiServicePrincipalRe.MatchString(m[1]) {
		return "", fmt.Errorf("%w: %q is not a service principal", ErrInvalidInput, m[1])
	}

	return m[1], nil
}

// ListWorkloadIdentityTemplates lists the account's templates under a provider ordered by ARN.
func (b *InMemoryBackend) ListWorkloadIdentityTemplates(
	providerArn, filter, scope, marker string, maxItems int,
) (page.Page[WorkloadIdentityTemplate], error) {
	var principal string

	if filter != "" {
		p, err := parseTemplateFilter(filter)
		if err != nil {
			return page.Page[WorkloadIdentityTemplate]{}, err
		}

		principal = p
	}

	switch scope {
	case "", wiScopeAccount, wiScopeOrganization:
	default:
		return page.Page[WorkloadIdentityTemplate]{}, fmt.Errorf(
			"%w: ResourceScope %q is not valid",
			ErrInvalidInput,
			scope,
		)
	}

	if _, err := b.providerOwner(providerArn, false); err != nil {
		return page.Page[WorkloadIdentityTemplate]{}, err
	}

	b.mu.RLock("ListWorkloadIdentityTemplates")
	defer b.mu.RUnlock()

	var items []WorkloadIdentityTemplate

	for _, t := range b.wiTemplates.All() {
		if t.ProviderArn != providerArn || (scope != "" && t.ResourceScope != scope) {
			continue
		}

		if principal != "" && !strings.Contains(t.AttestationPolicy, `"`+principal+`"`) {
			continue
		}

		items = append(items, *cloneWITemplate(t))
	}

	slices.SortFunc(items, func(x, y WorkloadIdentityTemplate) int { return strings.Compare(x.Arn, y.Arn) })

	return page.New(items, marker, maxItems, iamDefaultMaxItems), nil
}

// DeleteWorkloadIdentityTemplate deletes a template by ARN.
func (b *InMemoryBackend) DeleteWorkloadIdentityTemplate(tplArn string) error {
	if err := validateTemplateArn(tplArn); err != nil {
		return err
	}

	b.mu.RLock("DeleteWorkloadIdentityTemplate")
	t, ok := b.wiTemplates.Get(tplArn)

	var scope string
	if ok {
		scope = t.ResourceScope
	}

	b.mu.RUnlock()

	if !ok {
		return wiTemplateNotFound(tplArn)
	}

	if scope == wiScopeOrganization {
		if err := b.requireOrgAdmin(); err != nil {
			return err
		}
	}

	b.mu.Lock("DeleteWorkloadIdentityTemplate")
	defer b.mu.Unlock()

	if _, still := b.wiTemplates.Get(tplArn); !still {
		return wiTemplateNotFound(tplArn)
	}

	b.wiTemplates.Delete(tplArn)

	return nil
}

// PutWorkloadIdentityTemplateAttestationPolicy sets or replaces the template's attestation policy.
func (b *InMemoryBackend) PutWorkloadIdentityTemplateAttestationPolicy(tplArn, policy string) error {
	if policy == "" || len(policy) > wiMaxPolicyLen {
		return fmt.Errorf("%w: AttestationPolicy must be 1-%d characters", ErrInvalidInput, wiMaxPolicyLen)
	}

	return b.mutateWITemplate(tplArn, "PutWorkloadIdentityTemplateAttestationPolicy",
		func(t *WorkloadIdentityTemplate) error {
			t.AttestationPolicy = policy

			return nil
		})
}

// GetWorkloadIdentityTemplateAttestationPolicy returns the template's attestation policy.
func (b *InMemoryBackend) GetWorkloadIdentityTemplateAttestationPolicy(tplArn string) (string, error) {
	t, err := b.GetWorkloadIdentityTemplate(tplArn)
	if err != nil {
		return "", err
	}

	if t.AttestationPolicy == "" {
		return "", fmt.Errorf("%w: workload identity template %q has no attestation policy",
			ErrWorkloadIdentityNotFound, tplArn)
	}

	return t.AttestationPolicy, nil
}

// DeleteWorkloadIdentityTemplateAttestationPolicy removes the template's attestation policy.
func (b *InMemoryBackend) DeleteWorkloadIdentityTemplateAttestationPolicy(tplArn string) error {
	return b.mutateWITemplate(tplArn, "DeleteWorkloadIdentityTemplateAttestationPolicy",
		func(t *WorkloadIdentityTemplate) error {
			if t.AttestationPolicy == "" {
				return fmt.Errorf("%w: workload identity template %q has no attestation policy",
					ErrWorkloadIdentityNotFound, tplArn)
			}

			t.AttestationPolicy = ""

			return nil
		})
}

// TagWorkloadIdentityTemplate adds tags to a template.
func (b *InMemoryBackend) TagWorkloadIdentityTemplate(tplArn string, tags map[string]string) error {
	return b.mutateWITemplate(tplArn, "TagWorkloadIdentityTemplate", func(t *WorkloadIdentityTemplate) error {
		merged, err := mergeWITags(t.Tags, tags)
		if err != nil {
			return err
		}

		t.Tags = merged

		return nil
	})
}

// UntagWorkloadIdentityTemplate removes tag keys from a template.
func (b *InMemoryBackend) UntagWorkloadIdentityTemplate(tplArn string, keys []string) error {
	return b.mutateWITemplate(tplArn, "UntagWorkloadIdentityTemplate", func(t *WorkloadIdentityTemplate) error {
		for _, k := range keys {
			delete(t.Tags, k)
		}

		return nil
	})
}

// ListWorkloadIdentityTemplateTags returns the template's tags.
func (b *InMemoryBackend) ListWorkloadIdentityTemplateTags(tplArn string) (map[string]string, error) {
	t, err := b.GetWorkloadIdentityTemplate(tplArn)
	if err != nil {
		return nil, err
	}

	return t.Tags, nil
}
