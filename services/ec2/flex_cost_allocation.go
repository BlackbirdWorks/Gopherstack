package ec2

import (
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
)

var (
	// ErrFcaPolicyNotFound is returned when a flex cost allocation policy does not exist.
	ErrFcaPolicyNotFound = errors.New("InvalidFcaPolicyId.NotFound")

	// ErrFcaAssociationNotFound is returned when a policy association does not exist.
	ErrFcaAssociationNotFound = errors.New("InvalidFcaPolicyAssociationId.NotFound")

	// ErrFcaLimitExceeded is returned when a flex cost allocation quota is exhausted.
	ErrFcaLimitExceeded = errors.New("LimitExceeded")
)

const (
	fcaTypeNat      = "natgw"
	fcaTypePcx      = "pcx"
	fcaTypeInstance = "ec2"

	fcaScopeAccount = "account"
	fcaScopeVpc     = "vpc"
	fcaScopeSubnet  = "subnet"

	fcaModeDirect = "direct"
	fcaModeScope  = "scope"

	fcaGranularityCidr   = "cidr"
	fcaGranularityPeer   = "peering-id"
	fcaDimTransfer       = "data-transfer"
	fcaDimProcessing     = "data-processing"
	fcaPrefixesSource    = "source-prefixes"
	fcaPrefixesDest      = "destination-prefixes"
	fcaMaxPolicies       = 100
	fcaMaxVersions       = 100
	fcaMaxAssociations   = 100
	fcaMaxRequestIDs     = 20
	fcaMaxDeletePolicies = 50
	fcaMaxDisassociate   = 100
	fcaMaxPrefixes       = 100
	fcaMaxLabelLen       = 64
	fcaMaxDescriptionLen = 1024

	fcaFailNotFound       = "ResourceNotFound"
	fcaFailInvalidState   = "InvalidResourceState"
	fcaFailInvalidRes     = "InvalidResource"
	fcaFailAlreadyAssoc   = "ResourceAlreadyAssociated"
	fcaFailReasonNotFound = "The policy does not exist"
)

var fcaLabelRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)

// FcaCidrMapping labels a CIDR range of a flex cost allocation policy.
type FcaCidrMapping struct {
	CidrLabel string `json:"cidrLabel,omitempty"`
	CidrRange string `json:"cidrRange,omitempty"`
}

// FcaPolicyDocument is the cost allocation document of one network resource type.
type FcaPolicyDocument struct {
	PrefixesType         string           `json:"prefixesType,omitempty"`
	Dimensions           []string         `json:"dimensions,omitempty"`
	ReportingGranularity []string         `json:"reportingGranularity,omitempty"`
	Prefixes             []FcaCidrMapping `json:"prefixes,omitempty"`
}

// FcaPolicyVersion is one immutable version of a flex cost allocation policy.
type FcaPolicyVersion struct {
	CreatedAt           time.Time          `json:"createdAt"`
	ExpectedEffectiveAt time.Time          `json:"expectedEffectiveAt"`
	Document            *FcaPolicyDocument `json:"document,omitempty"`
	Description         string             `json:"description,omitempty"`
	ShowBackEnabled     bool               `json:"showBackEnabled"`
	Version             int32              `json:"version"`
}

// FcaPolicy is a networking flex cost allocation policy.
type FcaPolicy struct {
	CreatedAt           time.Time          `json:"createdAt"`
	UpdatedAt           time.Time          `json:"updatedAt"`
	ExpectedEffectiveAt time.Time          `json:"expectedEffectiveAt"`
	Document            *FcaPolicyDocument `json:"document,omitempty"`
	ID                  string             `json:"id,omitempty"`
	Arn                 string             `json:"arn,omitempty"`
	Description         string             `json:"description,omitempty"`
	NetworkResourceType string             `json:"networkResourceType,omitempty"`
	OwnerAccount        string             `json:"ownerAccount,omitempty"`
	ClientToken         string             `json:"clientToken,omitempty"`
	Versions            []FcaPolicyVersion `json:"versions,omitempty"`
	LatestVersion       int32              `json:"latestVersion"`
	ShowBackEnabled     bool               `json:"showBackEnabled"`
}

// FcaAssociation links a flex cost allocation policy to a network resource or scope.
type FcaAssociation struct {
	AssociatedAt        time.Time `json:"associatedAt"`
	ExpectedEffectiveAt time.Time `json:"expectedEffectiveAt"`
	ID                  string    `json:"id,omitempty"`
	PolicyID            string    `json:"policyId,omitempty"`
	NetworkResourceID   string    `json:"networkResourceId,omitempty"`
	OwnerAccount        string    `json:"ownerAccount,omitempty"`
	AssociationMode     string    `json:"associationMode,omitempty"`
}

// FcaOperationFailure is a per-resource failure of a batch flex cost allocation call.
type FcaOperationFailure struct {
	FailureCode   string
	FailureReason string
	ResourceID    string
}

// FcaBatchResult is the outcome of a batch flex cost allocation call.
type FcaBatchResult struct {
	Done         []string
	Associations []FcaAssociation
	Failures     []FcaOperationFailure
}

// FcaPolicySpec is a Create or Modify flex cost allocation policy request.
type FcaPolicySpec struct {
	Document            *FcaPolicyDocument
	ShowBackEnabled     *bool
	Description         *string
	Tags                map[string]string
	DocumentType        string
	NetworkResourceType string
	ClientToken         string
}

// FcaAssociateSpec is an AssociateNetworkingFlexCostAllocationPolicy request.
type FcaAssociateSpec struct {
	PolicyID   string
	ScopeType  string
	NetworkIDs []string
	ScopeIDs   []string
}

func validFcaDimension(resourceType, d string) bool {
	return d == fcaDimTransfer || (resourceType == fcaTypeNat && d == fcaDimProcessing)
}

func validFcaGranularity(resourceType, g string) bool {
	switch g {
	case "eni", "ec2", "subnet", "vpc", "account", fcaGranularityCidr:
		return true
	case fcaGranularityPeer:
		return resourceType == fcaTypePcx
	default:
		return false
	}
}

func (d *FcaPolicyDocument) validate(resourceType string) error {
	if len(d.Dimensions) == 0 {
		return fmt.Errorf("%w: Dimensions is required", ErrMissingParameter)
	}

	for _, dim := range d.Dimensions {
		if !validFcaDimension(resourceType, dim) {
			return fmt.Errorf("%w: Dimension %q is not valid for %s", ErrInvalidParameter, dim, resourceType)
		}
	}

	if len(d.ReportingGranularity) != 1 {
		return fmt.Errorf("%w: specify exactly one ReportingGranularity", ErrInvalidParameter)
	}

	g := d.ReportingGranularity[0]
	if !validFcaGranularity(resourceType, g) {
		return fmt.Errorf("%w: ReportingGranularity %q is not valid for %s", ErrInvalidParameter, g, resourceType)
	}

	if (g == fcaGranularityCidr) != (len(d.Prefixes) > 0 || d.PrefixesType != "") {
		return fmt.Errorf(
			"%w: CidrRangeSpecifications is required for the cidr granularity and not allowed otherwise",
			ErrInvalidParameter,
		)
	}

	return d.validateCidrRanges()
}

func (d *FcaPolicyDocument) validateCidrRanges() error {
	if len(d.Prefixes) == 0 {
		return nil
	}

	if d.PrefixesType != fcaPrefixesSource && d.PrefixesType != fcaPrefixesDest {
		return fmt.Errorf("%w: PrefixesType must be source-prefixes or destination-prefixes", ErrInvalidParameter)
	}

	if len(d.Prefixes) > fcaMaxPrefixes {
		return fmt.Errorf("%w: at most %d Prefixes are allowed", ErrInvalidParameter, fcaMaxPrefixes)
	}

	for _, p := range d.Prefixes {
		if len(p.CidrLabel) > fcaMaxLabelLen || !fcaLabelRe.MatchString(p.CidrLabel) {
			return fmt.Errorf("%w: CidrLabel %q is not valid", ErrInvalidParameter, p.CidrLabel)
		}

		if _, err := netip.ParsePrefix(p.CidrRange); err != nil {
			return fmt.Errorf("%w: CidrRange %q is not a valid CIDR block", ErrInvalidParameter, p.CidrRange)
		}
	}

	return nil
}

func (d *FcaPolicyDocument) clone() *FcaPolicyDocument {
	if d == nil {
		return nil
	}

	cp := *d
	cp.Dimensions = slices.Clone(d.Dimensions)
	cp.ReportingGranularity = slices.Clone(d.ReportingGranularity)
	cp.Prefixes = slices.Clone(d.Prefixes)

	return &cp
}

func validateFcaDescription(desc *string) error {
	if desc != nil && len(*desc) > fcaMaxDescriptionLen {
		return fmt.Errorf("%w: Description is longer than %d characters", ErrInvalidParameter, fcaMaxDescriptionLen)
	}

	return nil
}

func (p *FcaPolicy) currentVersion() FcaPolicyVersion {
	return FcaPolicyVersion{
		Version: p.LatestVersion, CreatedAt: p.UpdatedAt, ExpectedEffectiveAt: p.ExpectedEffectiveAt,
		Document: p.Document.clone(), Description: p.Description, ShowBackEnabled: p.ShowBackEnabled,
	}
}

func cloneFcaPolicy(p *FcaPolicy) FcaPolicy {
	cp := *p
	cp.Document = p.Document.clone()
	cp.Versions = slices.Clone(p.Versions)

	return cp
}

// CreateNetworkingFlexCostAllocationPolicy creates a flex cost allocation policy.
func (b *InMemoryBackend) CreateNetworkingFlexCostAllocationPolicy(spec FcaPolicySpec) (*FcaPolicy, error) {
	switch spec.NetworkResourceType {
	case fcaTypeNat, fcaTypePcx, fcaTypeInstance:
	case "":
		return nil, fmt.Errorf("%w: NetworkResourceType is required", ErrMissingParameter)
	default:
		return nil, fmt.Errorf("%w: NetworkResourceType %q is not valid", ErrInvalidParameter, spec.NetworkResourceType)
	}

	if spec.Document == nil || spec.DocumentType != spec.NetworkResourceType {
		return nil, fmt.Errorf(
			"%w: specify only the policy document that matches NetworkResourceType %s",
			ErrInvalidParameter, spec.NetworkResourceType,
		)
	}

	if err := spec.Document.validate(spec.NetworkResourceType); err != nil {
		return nil, err
	}

	if err := validateFcaDescription(spec.Description); err != nil {
		return nil, err
	}

	b.mu.Lock("CreateNetworkingFlexCostAllocationPolicy")
	defer b.mu.Unlock()

	if spec.ClientToken != "" {
		for _, p := range b.fcaPolicies.All() {
			if p.ClientToken == spec.ClientToken {
				cp := cloneFcaPolicy(p)

				return &cp, nil
			}
		}
	}

	if b.fcaPolicies.Len() >= fcaMaxPolicies {
		return nil, fmt.Errorf(
			"%w: at most %d flex cost allocation policies are allowed",
			ErrFcaLimitExceeded,
			fcaMaxPolicies,
		)
	}

	now := b.now().UTC()
	id := awsid.New("fcap-")
	p := &FcaPolicy{
		ID: id, Arn: arn.Build("ec2", b.Region, b.AccountID, "fca-policy/"+id),
		NetworkResourceType: spec.NetworkResourceType, OwnerAccount: b.AccountID, ClientToken: spec.ClientToken,
		CreatedAt: now, UpdatedAt: now, ExpectedEffectiveAt: now, LatestVersion: 1,
		ShowBackEnabled: spec.ShowBackEnabled == nil || *spec.ShowBackEnabled, Document: spec.Document.clone(),
	}

	if spec.Description != nil {
		p.Description = *spec.Description
	}

	p.Versions = []FcaPolicyVersion{p.currentVersion()}
	b.fcaPolicies.Put(p)
	b.setTagsLocked(id, spec.Tags)

	cp := cloneFcaPolicy(p)

	return &cp, nil
}

// ModifyNetworkingFlexCostAllocationPolicy changes a policy; a new document or showback setting adds a version.
func (b *InMemoryBackend) ModifyNetworkingFlexCostAllocationPolicy(id string, spec FcaPolicySpec) (*FcaPolicy, error) {
	if err := requireParam("FcaPolicyId", id); err != nil {
		return nil, err
	}

	if err := validateFcaDescription(spec.Description); err != nil {
		return nil, err
	}

	b.mu.Lock("ModifyNetworkingFlexCostAllocationPolicy")
	defer b.mu.Unlock()

	p, ok := b.fcaPolicies.Get(id)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrFcaPolicyNotFound, id)
	}

	if spec.Document != nil {
		if spec.DocumentType != p.NetworkResourceType {
			return nil, fmt.Errorf(
				"%w: the policy document must be a %s document",
				ErrInvalidParameter,
				p.NetworkResourceType,
			)
		}

		if err := spec.Document.validate(p.NetworkResourceType); err != nil {
			return nil, err
		}
	}

	versioned := spec.Document != nil || (spec.ShowBackEnabled != nil && *spec.ShowBackEnabled != p.ShowBackEnabled)
	if versioned && p.LatestVersion >= fcaMaxVersions {
		return nil, fmt.Errorf("%w: a policy can have at most %d versions", ErrFcaLimitExceeded, fcaMaxVersions)
	}

	now := b.now().UTC()
	p.UpdatedAt = now

	if spec.Description != nil {
		p.Description = *spec.Description
	}

	if versioned {
		if spec.Document != nil {
			p.Document = spec.Document.clone()
		}

		if spec.ShowBackEnabled != nil {
			p.ShowBackEnabled = *spec.ShowBackEnabled
		}

		p.LatestVersion++
		p.ExpectedEffectiveAt = now
		p.Versions = append(slices.Clone(p.Versions), p.currentVersion())
	}

	cp := cloneFcaPolicy(p)

	return &cp, nil
}

// DescribeNetworkingFlexCostAllocationPolicies returns the named policies, or all of them.
func (b *InMemoryBackend) DescribeNetworkingFlexCostAllocationPolicies(ids []string) ([]FcaPolicy, error) {
	b.mu.RLock("DescribeNetworkingFlexCostAllocationPolicies")
	defer b.mu.RUnlock()

	rows, err := listByIDs(b.fcaPolicies, ids, ErrFcaPolicyNotFound)
	if err != nil {
		return nil, err
	}

	for i := range rows {
		rows[i] = cloneFcaPolicy(&rows[i])
	}

	return rows, nil
}

// GetNetworkingFlexCostAllocationPolicyVersions returns the versions of a policy.
func (b *InMemoryBackend) GetNetworkingFlexCostAllocationPolicyVersions(
	id string, include []int32,
) ([]FcaPolicyVersion, error) {
	if err := requireParam("FcaPolicyId", id); err != nil {
		return nil, err
	}

	b.mu.RLock("GetNetworkingFlexCostAllocationPolicyVersions")
	defer b.mu.RUnlock()

	p, ok := b.fcaPolicies.Get(id)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrFcaPolicyNotFound, id)
	}

	for _, v := range include {
		if v < 1 || v > p.LatestVersion {
			return nil, fmt.Errorf("%w: policy %s has no version %d", ErrInvalidParameter, id, v)
		}
	}

	out := make([]FcaPolicyVersion, 0, len(p.Versions))

	for _, v := range p.Versions {
		if len(include) == 0 || slices.Contains(include, v.Version) {
			v.Document = v.Document.clone()
			out = append(out, v)
		}
	}

	return out, nil
}

// DeleteNetworkingFlexCostAllocationPolicies deletes policies, reporting per-policy failures.
func (b *InMemoryBackend) DeleteNetworkingFlexCostAllocationPolicies(
	ids []string,
) (FcaBatchResult, error) {
	if len(ids) == 0 {
		return FcaBatchResult{}, fmt.Errorf("%w: FcaPolicyId is required", ErrMissingParameter)
	}

	if len(ids) > fcaMaxDeletePolicies {
		return FcaBatchResult{}, fmt.Errorf(
			"%w: at most %d policies can be deleted at once",
			ErrInvalidParameter,
			fcaMaxDeletePolicies,
		)
	}

	b.mu.Lock("DeleteNetworkingFlexCostAllocationPolicies")
	defer b.mu.Unlock()

	var res FcaBatchResult

	for _, id := range ids {
		switch {
		case !b.fcaPolicies.Has(id):
			res.Failures = append(res.Failures, FcaOperationFailure{fcaFailNotFound, fcaFailReasonNotFound, id})
		case b.fcaPolicyHasAssociationsLocked(id):
			res.Failures = append(
				res.Failures,
				FcaOperationFailure{fcaFailInvalidState, "The policy has active associations", id},
			)
		default:
			b.fcaPolicies.Delete(id)
			delete(b.tags, id)

			res.Done = append(res.Done, id)
		}
	}

	return res, nil
}

func (b *InMemoryBackend) fcaPolicyHasAssociationsLocked(id string) bool {
	for _, a := range b.fcaAssociations.All() {
		if a.PolicyID == id {
			return true
		}
	}

	return false
}

func fcaResourceIDPrefix(resourceType string) string {
	switch resourceType {
	case fcaTypeNat:
		return "nat-"
	case fcaTypePcx:
		return "pcx-"
	default:
		return "i-"
	}
}

func (b *InMemoryBackend) fcaResourceAssociatedLocked(resourceID string) bool {
	for _, a := range b.fcaAssociations.All() {
		if a.NetworkResourceID == resourceID {
			return true
		}
	}

	return false
}

func (b *InMemoryBackend) fcaScopeExistsLocked(scopeType, id string) bool {
	switch scopeType {
	case fcaScopeAccount:
		return id == b.AccountID
	case fcaScopeVpc:
		return b.vpcs.Has(id)
	case fcaScopeSubnet:
		return b.subnets.Has(id)
	default:
		return false
	}
}

// AssociateNetworkingFlexCostAllocationPolicy associates a policy with resources or scopes, reporting failures.
func (b *InMemoryBackend) AssociateNetworkingFlexCostAllocationPolicy(
	spec FcaAssociateSpec,
) (FcaBatchResult, error) {
	if err := requireParam("FcaPolicyId", spec.PolicyID); err != nil {
		return FcaBatchResult{}, err
	}

	if len(spec.NetworkIDs)+len(spec.ScopeIDs) == 0 {
		return FcaBatchResult{}, fmt.Errorf(
			"%w: specify NetworkResourceIds, NetworkResourceScope, or both",
			ErrMissingParameter,
		)
	}

	if len(spec.NetworkIDs)+len(spec.ScopeIDs) > fcaMaxRequestIDs {
		return FcaBatchResult{}, fmt.Errorf(
			"%w: at most %d resources per request",
			ErrInvalidParameter,
			fcaMaxRequestIDs,
		)
	}

	if len(spec.ScopeIDs) > 0 &&
		!slices.Contains([]string{fcaScopeAccount, fcaScopeVpc, fcaScopeSubnet}, spec.ScopeType) {
		return FcaBatchResult{}, fmt.Errorf("%w: ResourceType %q is not valid", ErrInvalidParameter, spec.ScopeType)
	}

	b.mu.Lock("AssociateNetworkingFlexCostAllocationPolicy")
	defer b.mu.Unlock()

	policy, ok := b.fcaPolicies.Get(spec.PolicyID)
	if !ok {
		return FcaBatchResult{}, fmt.Errorf("%w: %s", ErrFcaPolicyNotFound, spec.PolicyID)
	}

	now := b.now().UTC()
	active := b.fcaActiveAssociationsLocked(spec.PolicyID)

	var res FcaBatchResult

	add := func(resourceID, mode string, valid bool) {
		switch {
		case !valid:
			res.Failures = append(
				res.Failures,
				FcaOperationFailure{fcaFailInvalidRes, "The resource is not valid for this policy", resourceID},
			)
		case b.fcaResourceAssociatedLocked(resourceID):
			res.Failures = append(
				res.Failures,
				FcaOperationFailure{fcaFailAlreadyAssoc, "The resource already has an active association", resourceID},
			)
		case active >= fcaMaxAssociations:
			res.Failures = append(
				res.Failures,
				FcaOperationFailure{
					fcaFailInvalidState,
					"The policy has the maximum number of associations",
					resourceID,
				},
			)
		default:
			a := &FcaAssociation{
				ID: awsid.New("fcaa-"), PolicyID: spec.PolicyID, NetworkResourceID: resourceID,
				OwnerAccount: b.AccountID, AssociationMode: mode, AssociatedAt: now, ExpectedEffectiveAt: now,
			}
			b.fcaAssociations.Put(a)
			res.Associations = append(res.Associations, *a)
			active++
		}
	}

	prefix := fcaResourceIDPrefix(policy.NetworkResourceType)

	for _, id := range spec.NetworkIDs {
		add(id, fcaModeDirect, strings.HasPrefix(id, prefix) && b.resourceExistsLocked(id))
	}

	for _, id := range spec.ScopeIDs {
		add(id, fcaModeScope, b.fcaScopeExistsLocked(spec.ScopeType, id))
	}

	return res, nil
}

func (b *InMemoryBackend) fcaActiveAssociationsLocked(policyID string) int {
	n := 0

	for _, a := range b.fcaAssociations.All() {
		if a.PolicyID == policyID {
			n++
		}
	}

	return n
}

// DisassociateNetworkingFlexCostAllocationPolicy removes associations, reporting failures.
func (b *InMemoryBackend) DisassociateNetworkingFlexCostAllocationPolicy(
	ids []string,
) (FcaBatchResult, error) {
	if len(ids) == 0 {
		return FcaBatchResult{}, fmt.Errorf("%w: FcaPolicyAssociationId is required", ErrMissingParameter)
	}

	if len(ids) > fcaMaxDisassociate {
		return FcaBatchResult{}, fmt.Errorf(
			"%w: at most %d associations can be removed at once",
			ErrInvalidParameter,
			fcaMaxDisassociate,
		)
	}

	b.mu.Lock("DisassociateNetworkingFlexCostAllocationPolicy")
	defer b.mu.Unlock()

	var res FcaBatchResult

	for _, id := range ids {
		if !b.fcaAssociations.Has(id) {
			res.Failures = append(
				res.Failures,
				FcaOperationFailure{fcaFailInvalidRes, "The association does not exist or was already removed", id},
			)

			continue
		}

		b.fcaAssociations.Delete(id)

		res.Done = append(res.Done, id)
	}

	return res, nil
}

// DescribeNetworkingFlexCostAllocationPolicyAssociations returns the named associations, or all of them.
func (b *InMemoryBackend) DescribeNetworkingFlexCostAllocationPolicyAssociations(
	ids []string,
) ([]FcaAssociation, error) {
	b.mu.RLock("DescribeNetworkingFlexCostAllocationPolicyAssociations")
	defer b.mu.RUnlock()

	rows, err := listByIDs(b.fcaAssociations, ids, ErrFcaAssociationNotFound)
	if err != nil {
		return nil, err
	}

	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })

	return rows, nil
}
