package lakeformation

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/blackbirdworks/gopherstack/pkgs/awserr"
	"github.com/blackbirdworks/gopherstack/pkgs/awsmeta"
)

const rlsStatusValid = "VALID"

// RLSColumn is a column a row-level security policy's filter expression references.
type RLSColumn struct {
	Name string `json:"Name"`
	Type string `json:"Type,omitempty"`
}

// RLSPolicy is a row-level security policy.
type RLSPolicy struct {
	CatalogID         string      `json:"CatalogId"`
	Name              string      `json:"Name"`
	FilterExpression  string      `json:"FilterExpression"`
	Status            string      `json:"Status"`
	StatusReason      string      `json:"StatusReason,omitempty"`
	AttachmentColumns []RLSColumn `json:"AttachmentColumns"`
}

// RLSPolicyAttachment attaches a row-level security policy to a resource.
type RLSPolicyAttachment struct {
	Principal        *DataLakePrincipal `json:"Principal,omitempty"`
	Resource         *Resource          `json:"Resource,omitempty"`
	Condition        *Condition         `json:"Condition,omitempty"`
	CatalogID        string             `json:"CatalogId"`
	PolicyName       string             `json:"PolicyName"`
	DefaultRLSPolicy bool               `json:"DefaultRLSPolicy"`
}

func rlsPolicyKeyFn(v *RLSPolicy) string { return v.Name }

func rlsAttachmentKeyStr(policy string, principal *DataLakePrincipal, resource *Resource) string {
	return policy + "|" + principalID(principal) + "|" + resourceToKey(resource)
}

func rlsAttachmentKeyFn(v *RLSPolicyAttachment) string {
	return rlsAttachmentKeyStr(v.PolicyName, v.Principal, v.Resource)
}

func rlsCatalogID(ctx context.Context) string {
	return awsmeta.Account(ctx)
}

func validateRLSResource(r *Resource) error {
	if r == nil || (r.Table == nil && r.TableWithColumns == nil) {
		return fmt.Errorf("resource must be a Table or TableWithColumns: %w", ErrValidation)
	}

	return nil
}

func validateRLSColumns(cols []RLSColumn) error {
	if len(cols) == 0 {
		return fmt.Errorf("attachment columns are required: %w", ErrValidation)
	}

	for _, c := range cols {
		if strings.TrimSpace(c.Name) == "" {
			return fmt.Errorf("attachment columns entries require a Name: %w", ErrValidation)
		}
	}

	return nil
}

func copyRLSPolicy(p *RLSPolicy) *RLSPolicy {
	cp := *p
	cp.AttachmentColumns = append([]RLSColumn(nil), p.AttachmentColumns...)

	return &cp
}

func copyRLSAttachment(a *RLSPolicyAttachment) *RLSPolicyAttachment {
	cp := *a
	cp.Resource = copyResource(a.Resource)

	if a.Principal != nil {
		p := *a.Principal
		cp.Principal = &p
	}

	if a.Condition != nil {
		c := *a.Condition
		cp.Condition = &c
	}

	return &cp
}

// CreateRLSPolicy stores a new row-level security policy.
func (b *InMemoryBackend) CreateRLSPolicy(
	ctx context.Context, name, filterExpression string, columns []RLSColumn,
) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("name is required: %w", ErrValidation)
	}

	if strings.TrimSpace(filterExpression) == "" {
		return fmt.Errorf("filter expression is required: %w", ErrValidation)
	}

	if err := validateRLSColumns(columns); err != nil {
		return err
	}

	b.mu.Lock("CreateRLSPolicy")
	defer b.mu.Unlock()

	if b.rlsPolicies.Has(name) {
		return awserr.New("row-level security policy "+name+" already exists", awserr.ErrAlreadyExists)
	}

	b.rlsPolicies.Put(&RLSPolicy{
		CatalogID:         rlsCatalogID(ctx),
		Name:              name,
		FilterExpression:  filterExpression,
		AttachmentColumns: append([]RLSColumn(nil), columns...),
		Status:            rlsStatusValid,
	})

	return nil
}

// GetRLSPolicy returns the named row-level security policy.
func (b *InMemoryBackend) GetRLSPolicy(name string) (*RLSPolicy, error) {
	if strings.TrimSpace(name) == "" {
		return nil, fmt.Errorf("name is required: %w", ErrValidation)
	}

	b.mu.RLock("GetRLSPolicy")
	defer b.mu.RUnlock()

	p, ok := b.rlsPolicies.Get(name)
	if !ok {
		return nil, awserr.New("row-level security policy "+name+" not found", awserr.ErrNotFound)
	}

	return copyRLSPolicy(p), nil
}

// UpdateRLSPolicy replaces the filter expression of a policy when one is supplied.
func (b *InMemoryBackend) UpdateRLSPolicy(name string, filterExpression *string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("name is required: %w", ErrValidation)
	}

	if filterExpression != nil && strings.TrimSpace(*filterExpression) == "" {
		return fmt.Errorf("filter expression must not be empty: %w", ErrValidation)
	}

	b.mu.Lock("UpdateRLSPolicy")
	defer b.mu.Unlock()

	p, ok := b.rlsPolicies.Get(name)
	if !ok {
		return awserr.New("row-level security policy "+name+" not found", awserr.ErrNotFound)
	}

	if filterExpression != nil {
		p.FilterExpression = *filterExpression
	}

	return nil
}

// DeleteRLSPolicy removes a policy together with its attachments.
func (b *InMemoryBackend) DeleteRLSPolicy(name string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("name is required: %w", ErrValidation)
	}

	b.mu.Lock("DeleteRLSPolicy")
	defer b.mu.Unlock()

	if !b.rlsPolicies.Delete(name) {
		return awserr.New("row-level security policy "+name+" not found", awserr.ErrNotFound)
	}

	for _, a := range b.rlsAttachments.All() {
		if a.PolicyName == name {
			b.rlsAttachments.Delete(rlsAttachmentKeyFn(a))
		}
	}

	return nil
}

// ListRLSPolicies returns a page of policies ordered by name.
func (b *InMemoryBackend) ListRLSPolicies(maxResults int, nextToken string) ([]*RLSPolicy, string) {
	b.mu.RLock("ListRLSPolicies")
	defer b.mu.RUnlock()

	all := b.rlsPolicies.All()
	sort.Slice(all, func(i, j int) bool { return all[i].Name < all[j].Name })

	out := make([]*RLSPolicy, len(all))
	for i, p := range all {
		out[i] = copyRLSPolicy(p)
	}

	return paginate(out, maxResults, nextToken, defaultMaxResults)
}

// AttachRLSPolicy attaches a policy to a resource, optionally for a principal or as the resource default.
func (b *InMemoryBackend) AttachRLSPolicy(
	ctx context.Context, name string, resource *Resource, principal *DataLakePrincipal,
	condition *Condition, setDefault bool,
) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("name is required: %w", ErrValidation)
	}

	if err := validateRLSResource(resource); err != nil {
		return err
	}

	if principal == nil && !setDefault {
		return fmt.Errorf("principal is required unless SetDefault is true: %w", ErrValidation)
	}

	b.mu.Lock("AttachRLSPolicy")
	defer b.mu.Unlock()

	if !b.rlsPolicies.Has(name) {
		return awserr.New("row-level security policy "+name+" not found", awserr.ErrNotFound)
	}

	att := &RLSPolicyAttachment{
		CatalogID:        rlsCatalogID(ctx),
		PolicyName:       name,
		Principal:        principal,
		Resource:         copyResource(resource),
		Condition:        condition,
		DefaultRLSPolicy: setDefault,
	}

	if b.rlsAttachments.Has(rlsAttachmentKeyFn(att)) {
		return awserr.New("row-level security policy "+name+" is already attached", awserr.ErrAlreadyExists)
	}

	if setDefault {
		b.clearRLSDefaultLocked(resource)
	}

	b.rlsAttachments.Put(copyRLSAttachment(att))

	return nil
}

func (b *InMemoryBackend) clearRLSDefaultLocked(resource *Resource) {
	key := resourceToKey(resource)

	for _, a := range b.rlsAttachments.All() {
		if a.DefaultRLSPolicy && resourceToKey(a.Resource) == key {
			a.DefaultRLSPolicy = false
		}
	}
}

// DetachRLSPolicy removes an attachment; removeDefault only clears the default flag of a principal attachment.
func (b *InMemoryBackend) DetachRLSPolicy(
	name string, resource *Resource, principal *DataLakePrincipal, removeDefault bool,
) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("name is required: %w", ErrValidation)
	}

	if err := validateRLSResource(resource); err != nil {
		return err
	}

	b.mu.Lock("DetachRLSPolicy")
	defer b.mu.Unlock()

	key := rlsAttachmentKeyStr(name, principal, resource)

	att, ok := b.rlsAttachments.Get(key)
	if !ok {
		return awserr.New("row-level security policy "+name+" is not attached", awserr.ErrNotFound)
	}

	if removeDefault && principal != nil {
		att.DefaultRLSPolicy = false

		return nil
	}

	b.rlsAttachments.Delete(key)

	return nil
}

// ListRLSPolicyAttachments returns a page of attachments matching the optional filters.
func (b *InMemoryBackend) ListRLSPolicyAttachments(
	policyName string, principal *DataLakePrincipal, resource *Resource, maxResults int, nextToken string,
) ([]*RLSPolicyAttachment, string) {
	b.mu.RLock("ListRLSPolicyAttachments")
	defer b.mu.RUnlock()

	var out []*RLSPolicyAttachment

	for _, a := range b.rlsAttachments.All() {
		if policyName != "" && a.PolicyName != policyName {
			continue
		}

		if principal != nil && principalID(a.Principal) != principalID(principal) {
			continue
		}

		if resource != nil && resourceToKey(a.Resource) != resourceToKey(resource) {
			continue
		}

		out = append(out, copyRLSAttachment(a))
	}

	sort.Slice(out, func(i, j int) bool { return rlsAttachmentKeyFn(out[i]) < rlsAttachmentKeyFn(out[j]) })

	return paginate(out, maxResults, nextToken, defaultMaxResults)
}
