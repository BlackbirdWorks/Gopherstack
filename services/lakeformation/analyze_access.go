package lakeformation

import (
	"fmt"
	"slices"
	"strings"
)

const (
	maxContextAttributes = 50
	maxAnalyzeGroups     = 1

	issuerGranted   = "Explicitly Granted"
	issuerAdmin     = "Data Lake Administrator"
	issuerReadAdmin = "Read-Only Administrator"
	issuerAttached  = "Explicitly Attached"
	issuerDefault   = "Default Policy"
)

// ContextAttribute is a principal attribute supplied to AnalyzeAccess.
type ContextAttribute struct {
	Key          string `json:"Key,omitempty"`
	ProviderType string `json:"ProviderType,omitempty"`
	Value        string `json:"Value,omitempty"`
}

// AccessContribution is a permission that contributed to a principal's access.
type AccessContribution struct {
	Principal     *DataLakePrincipal `json:"Principal,omitempty"`
	Resource      *Resource          `json:"Resource,omitempty"`
	Condition     *Condition         `json:"Condition,omitempty"`
	IssuingSource string             `json:"IssuingSource,omitempty"`
	Actions       []string           `json:"Actions,omitempty"`
}

// RLSContribution is a row-level security policy that contributed to a principal's access.
type RLSContribution struct {
	Principal     *DataLakePrincipal `json:"Principal,omitempty"`
	Resource      *Resource          `json:"Resource,omitempty"`
	Condition     *Condition         `json:"Condition,omitempty"`
	IssuingSource string             `json:"IssuingSource,omitempty"`
	PolicyName    string             `json:"PolicyName,omitempty"`
}

// CellFilter is a per-column row filter that applies to a SELECT.
type CellFilter struct {
	ColumnName          string `json:"ColumnName,omitempty"`
	RowFilterExpression string `json:"RowFilterExpression,omitempty"`
}

// SelectActionDetails describes what a SELECT on the analyzed resource may read.
type SelectActionDetails struct {
	RowFilter         *RowFilter   `json:"RowFilter,omitempty"`
	AuthorizedColumns []string     `json:"AuthorizedColumns,omitempty"`
	CellFilters       []CellFilter `json:"CellFilters,omitempty"`
}

// AccessDecision is the result of AnalyzeAccess.
type AccessDecision struct {
	Principal               *DataLakePrincipal   `json:"Principal,omitempty"`
	SelectActionDetails     *SelectActionDetails `json:"SelectActionDetails,omitempty"`
	AuthorizedActions       []string             `json:"AuthorizedActions,omitempty"`
	ContributingGrants      []AccessContribution `json:"ContributingGrants,omitempty"`
	ContributingRLSPolicies []RLSContribution    `json:"ContributingRLSPolicies,omitempty"`
}

func validateAnalyzeAccess(
	principal *DataLakePrincipal, resource *Resource, attrs []ContextAttribute, groups []string,
) error {
	if principal == nil || strings.TrimSpace(principal.DataLakePrincipalIdentifier) == "" {
		return fmt.Errorf("principal is required: %w", ErrValidation)
	}

	if resource == nil || resourceToKey(resource) == "" {
		return fmt.Errorf("resource is required: %w", ErrValidation)
	}

	if len(attrs) > maxContextAttributes {
		return fmt.Errorf("at most %d context attributes are allowed: %w", maxContextAttributes, ErrValidation)
	}

	for _, a := range attrs {
		if a.ProviderType != "" && a.ProviderType != "IAM" && a.ProviderType != "IDP" {
			return fmt.Errorf("context attribute provider type %q is invalid: %w", a.ProviderType, ErrValidation)
		}
	}

	if len(groups) > maxAnalyzeGroups {
		return fmt.Errorf("only one group role is supported: %w", ErrValidation)
	}

	return nil
}

// tableTarget returns the Table form of a Table or TableWithColumns resource, nil otherwise.
func tableTarget(r *Resource) *Resource {
	switch {
	case r.Table != nil:
		return &Resource{Table: r.Table}
	case r.TableWithColumns != nil:
		twc := r.TableWithColumns

		return &Resource{
			Table: &TableResource{CatalogID: twc.CatalogID, DatabaseName: twc.DatabaseName, Name: twc.Name},
		}
	default:
		return nil
	}
}

func grantCoversResource(grant, target *Resource) bool {
	if grant == nil {
		return false
	}

	if resourceToKey(grant) == resourceToKey(target) {
		return true
	}

	tt := tableTarget(target)
	if tt == nil {
		return false
	}

	if t := grant.Table; t != nil && t.TableWildcard != nil && t.DatabaseName == tt.Table.DatabaseName {
		return true
	}

	f := grant.DataCellsFilter

	return f != nil && f.DatabaseName == tt.Table.DatabaseName && f.TableName == tt.Table.Name
}

func grantHasSelect(perms []string) bool {
	return slices.Contains(perms, permissionSelect) || slices.Contains(perms, permissionAll)
}

// AnalyzeAccess computes a principal's access to a resource from grants, administrators and RLS attachments.
func (b *InMemoryBackend) AnalyzeAccess(
	principal *DataLakePrincipal, resource *Resource, attrs []ContextAttribute, groups []string,
) (*AccessDecision, error) {
	if err := validateAnalyzeAccess(principal, resource, attrs, groups); err != nil {
		return nil, err
	}

	b.mu.RLock("AnalyzeAccess")
	defer b.mu.RUnlock()

	pid := principal.DataLakePrincipalIdentifier
	grants := b.analyzeGrantsLocked(pid, resource)

	decision := &AccessDecision{Principal: &DataLakePrincipal{DataLakePrincipalIdentifier: pid}}

	for _, g := range grants {
		decision.ContributingGrants = append(decision.ContributingGrants, AccessContribution{
			Principal:     decision.Principal,
			Resource:      copyResource(g.resource),
			Condition:     g.condition,
			IssuingSource: g.source,
			Actions:       slices.Clone(g.permissions),
		})

		for _, perm := range g.permissions {
			if !slices.Contains(decision.AuthorizedActions, perm) {
				decision.AuthorizedActions = append(decision.AuthorizedActions, perm)
			}
		}
	}

	policies := b.analyzeRLSLocked(pid, resource)
	decision.ContributingRLSPolicies = policies

	if tableTarget(resource) != nil && slices.ContainsFunc(grants, func(g analyzedGrant) bool {
		return grantHasSelect(g.permissions)
	}) {
		decision.SelectActionDetails = b.selectDetailsLocked(resource, grants, policies)
	}

	return decision, nil
}

type analyzedGrant struct {
	resource     *Resource
	condition    *Condition
	source       string
	permissions  []string
	unrestricted bool
}

func (b *InMemoryBackend) analyzeGrantsLocked(pid string, resource *Resource) []analyzedGrant {
	var out []analyzedGrant

	if s := b.dataLakeSettings; s != nil {
		if slices.ContainsFunc(s.DataLakeAdmins, func(p DataLakePrincipal) bool {
			return p.DataLakePrincipalIdentifier == pid
		}) {
			out = append(out, analyzedGrant{
				resource: resource, source: issuerAdmin, permissions: []string{permissionAll}, unrestricted: true,
			})
		}

		if slices.ContainsFunc(s.ReadOnlyAdmins, func(p DataLakePrincipal) bool {
			return p.DataLakePrincipalIdentifier == pid
		}) {
			out = append(out, analyzedGrant{
				resource: resource, source: issuerReadAdmin,
				permissions: []string{permissionDescribe, permissionSelect}, unrestricted: true,
			})
		}
	}

	candidates := slices.Clone(b.permissionsList)
	if tt := tableTarget(resource); tt != nil {
		candidates = append(candidates, b.expandLFTagPolicyGrantsForResourceLocked(tt)...)
	}

	for _, p := range candidates {
		if principalID(p.Principal) != pid || !grantCoversResource(p.Resource, resource) {
			continue
		}

		out = append(out, analyzedGrant{
			resource: p.Resource, condition: p.Condition, source: issuerGranted, permissions: p.Permissions,
		})
	}

	return out
}

func (b *InMemoryBackend) analyzeRLSLocked(pid string, resource *Resource) []RLSContribution {
	key := resourceToKey(resource)
	attached := make([]*RLSPolicyAttachment, 0)
	defaults := make([]*RLSPolicyAttachment, 0)

	for _, a := range b.rlsAttachments.All() {
		if resourceToKey(a.Resource) != key {
			continue
		}

		switch {
		case a.Principal != nil && principalID(a.Principal) == pid:
			attached = append(attached, a)
		case a.Principal == nil && a.DefaultRLSPolicy:
			defaults = append(defaults, a)
		}
	}

	source := issuerAttached
	if len(attached) == 0 {
		attached, source = defaults, issuerDefault
	}

	slices.SortFunc(
		attached,
		func(x, y *RLSPolicyAttachment) int { return strings.Compare(x.PolicyName, y.PolicyName) },
	)

	out := make([]RLSContribution, 0, len(attached))
	for _, a := range attached {
		out = append(out, RLSContribution{
			Principal:     &DataLakePrincipal{DataLakePrincipalIdentifier: pid},
			Resource:      copyResource(a.Resource),
			Condition:     a.Condition,
			IssuingSource: source,
			PolicyName:    a.PolicyName,
		})
	}

	return out
}

func (b *InMemoryBackend) selectDetailsLocked(
	resource *Resource, grants []analyzedGrant, policies []RLSContribution,
) *SelectActionDetails {
	details := &SelectActionDetails{}
	whole := false

	var granted []string

	for _, g := range grants {
		if !grantHasSelect(g.permissions) {
			continue
		}

		cols, isWhole := b.grantColumnsLocked(g.resource)
		whole = whole || isWhole || g.unrestricted

		for _, c := range cols {
			if !slices.Contains(granted, c) {
				granted = append(granted, c)
			}
		}

		details.CellFilters = append(details.CellFilters, b.cellFiltersLocked(g.resource)...)
	}

	details.AuthorizedColumns = authorizedColumns(resource, granted, whole)
	details.RowFilter = b.rowFilterLocked(policies, len(details.CellFilters) > 0)

	return details
}

func (b *InMemoryBackend) grantColumnsLocked(r *Resource) ([]string, bool) {
	switch {
	case r == nil:
		return nil, false
	case r.DataCellsFilter != nil:
		f, ok := b.dataCellsFilters.Get(dataCellsFilterKeyStr(
			r.DataCellsFilter.TableCatalogID, r.DataCellsFilter.DatabaseName,
			r.DataCellsFilter.TableName, r.DataCellsFilter.Name))
		if !ok {
			return nil, false
		}

		return slices.Clone(f.ColumnNames), false
	case r.TableWithColumns != nil && r.TableWithColumns.ColumnWildcard == nil:
		return slices.Clone(r.TableWithColumns.ColumnNames), false
	default:
		return nil, true
	}
}

func (b *InMemoryBackend) cellFiltersLocked(r *Resource) []CellFilter {
	if r == nil || r.DataCellsFilter == nil {
		return nil
	}

	f, ok := b.dataCellsFilters.Get(dataCellsFilterKeyStr(
		r.DataCellsFilter.TableCatalogID, r.DataCellsFilter.DatabaseName,
		r.DataCellsFilter.TableName, r.DataCellsFilter.Name))
	if !ok || f.RowFilter == nil || f.RowFilter.FilterExpression == "" {
		return nil
	}

	out := make([]CellFilter, 0, len(f.ColumnNames))
	for _, c := range f.ColumnNames {
		out = append(out, CellFilter{ColumnName: c, RowFilterExpression: f.RowFilter.FilterExpression})
	}

	return out
}

func authorizedColumns(resource *Resource, granted []string, whole bool) []string {
	var requested []string
	if resource.TableWithColumns != nil {
		requested = resource.TableWithColumns.ColumnNames
	}

	switch {
	case len(requested) == 0 && whole:
		return nil
	case len(requested) == 0:
		return granted
	case whole:
		return slices.Clone(requested)
	default:
		return slices.DeleteFunc(slices.Clone(requested), func(c string) bool { return !slices.Contains(granted, c) })
	}
}

func (b *InMemoryBackend) rowFilterLocked(policies []RLSContribution, hasCellFilters bool) *RowFilter {
	exprs := make([]string, 0, len(policies))

	for _, pc := range policies {
		if p, ok := b.rlsPolicies.Get(pc.PolicyName); ok {
			exprs = append(exprs, p.FilterExpression)
		}
	}

	switch {
	case len(exprs) == 1:
		return &RowFilter{FilterExpression: exprs[0]}
	case len(exprs) > 1:
		return &RowFilter{FilterExpression: "(" + strings.Join(exprs, ") AND (") + ")"}
	case hasCellFilters:
		return nil
	default:
		return &RowFilter{AllRowsWildcard: &AllRowsWildcard{}}
	}
}
