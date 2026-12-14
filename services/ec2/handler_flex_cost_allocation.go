package ec2

import (
	"encoding/xml"
	"fmt"
	"net/url"
	"strconv"
	"time"
)

const fcaManagedByAccount = "account"

func registerFlexCostAllocationOps(h *Handler, ops map[string]ec2ActionFn) {
	ops["CreateNetworkingFlexCostAllocationPolicy"] = h.handleCreateFcaPolicy
	ops["ModifyNetworkingFlexCostAllocationPolicy"] = h.handleModifyFcaPolicy
	ops["DescribeNetworkingFlexCostAllocationPolicies"] = h.handleDescribeFcaPolicies
	ops["GetNetworkingFlexCostAllocationPolicyVersions"] = h.handleGetFcaPolicyVersions
	ops["DeleteNetworkingFlexCostAllocationPolicies"] = h.handleDeleteFcaPolicies
	ops["AssociateNetworkingFlexCostAllocationPolicy"] = h.handleAssociateFcaPolicy
	ops["DisassociateNetworkingFlexCostAllocationPolicy"] = h.handleDisassociateFcaPolicy
	ops["DescribeNetworkingFlexCostAllocationPolicyAssociations"] = h.handleDescribeFcaAssociations
}

func flexCostAllocationSupportedOperations() []string {
	return []string{
		"CreateNetworkingFlexCostAllocationPolicy",
		"ModifyNetworkingFlexCostAllocationPolicy",
		"DescribeNetworkingFlexCostAllocationPolicies",
		"GetNetworkingFlexCostAllocationPolicyVersions",
		"DeleteNetworkingFlexCostAllocationPolicies",
		"AssociateNetworkingFlexCostAllocationPolicy",
		"DisassociateNetworkingFlexCostAllocationPolicy",
		"DescribeNetworkingFlexCostAllocationPolicyAssociations",
	}
}

func fcaTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }

type fcaPrefixItem struct {
	CidrLabel string `xml:"CidrLabel"`
	CidrRange string `xml:"CidrRange"`
}

type fcaCidrRangeItem struct {
	PrefixesType string          `xml:"PrefixesType"`
	Prefixes     []fcaPrefixItem `xml:"Prefixes>item"`
}

type fcaDocumentItem struct {
	CidrRangeSpecifications *fcaCidrRangeItem `xml:"CidrRangeSpecifications,omitempty"`
	Dimensions              []string          `xml:"Dimensions>item"`
	ReportingGranularity    []string          `xml:"ReportingGranularity>item"`
}

func toFcaDocumentItem(d *FcaPolicyDocument) *fcaDocumentItem {
	if d == nil {
		return nil
	}

	item := &fcaDocumentItem{Dimensions: d.Dimensions, ReportingGranularity: d.ReportingGranularity}

	if len(d.Prefixes) > 0 {
		spec := &fcaCidrRangeItem{PrefixesType: d.PrefixesType}
		for _, p := range d.Prefixes {
			spec.Prefixes = append(spec.Prefixes, fcaPrefixItem(p))
		}

		item.CidrRangeSpecifications = spec
	}

	return item
}

type fcaDocuments struct {
	Instance *fcaDocumentItem
	Nat      *fcaDocumentItem
	Pcx      *fcaDocumentItem
}

func toFcaDocuments(resourceType string, d *FcaPolicyDocument) fcaDocuments {
	item := toFcaDocumentItem(d)

	switch resourceType {
	case fcaTypeNat:
		return fcaDocuments{Nat: item}
	case fcaTypePcx:
		return fcaDocuments{Pcx: item}
	default:
		return fcaDocuments{Instance: item}
	}
}

type fcaPolicyItem struct {
	InstanceFcaPolicyDocument  *fcaDocumentItem `xml:"instanceFcaPolicyDocument,omitempty"`
	NatFcaPolicyDocument       *fcaDocumentItem `xml:"natFcaPolicyDocument,omitempty"`
	PcxFcaPolicyDocument       *fcaDocumentItem `xml:"pcxFcaPolicyDocument,omitempty"`
	Description                string           `xml:"description,omitempty"`
	FcaPolicyArn               string           `xml:"fcaPolicyArn,omitempty"`
	FcaPolicyID                string           `xml:"fcaPolicyId,omitempty"`
	ManagedBy                  string           `xml:"managedBy,omitempty"`
	NetworkResourceType        string           `xml:"networkResourceType,omitempty"`
	OwnerAccount               string           `xml:"ownerAccount,omitempty"`
	PolicyCreatedAt            string           `xml:"policyCreatedAt,omitempty"`
	UpdatedAt                  string           `xml:"updatedAt,omitempty"`
	VersionExpectedEffectiveAt string           `xml:"versionExpectedEffectiveAt,omitempty"`
	Tags                       []simpleTagItem  `xml:"tags>item"`
	LatestVersion              int32            `xml:"latestVersion"`
	ShowBackEnabled            bool             `xml:"showBackEnabled"`
}

func (h *Handler) toFcaPolicyItem(p *FcaPolicy) fcaPolicyItem {
	docs := toFcaDocuments(p.NetworkResourceType, p.Document)

	return fcaPolicyItem{
		InstanceFcaPolicyDocument: docs.Instance, NatFcaPolicyDocument: docs.Nat, PcxFcaPolicyDocument: docs.Pcx,
		Description: p.Description, FcaPolicyArn: p.Arn, FcaPolicyID: p.ID, ManagedBy: fcaManagedByAccount,
		NetworkResourceType: p.NetworkResourceType, OwnerAccount: p.OwnerAccount,
		PolicyCreatedAt: fcaTime(p.CreatedAt), UpdatedAt: fcaTime(p.UpdatedAt),
		VersionExpectedEffectiveAt: fcaTime(p.ExpectedEffectiveAt),
		Tags:                       tagItemsFromMap(h.Backend.TagsForResource(p.ID)),
		LatestVersion:              p.LatestVersion, ShowBackEnabled: p.ShowBackEnabled,
	}
}

type fcaVersionItem struct {
	InstanceFcaPolicyDocument *fcaDocumentItem `xml:"instanceFcaPolicyDocument,omitempty"`
	NatFcaPolicyDocument      *fcaDocumentItem `xml:"natFcaPolicyDocument,omitempty"`
	PcxFcaPolicyDocument      *fcaDocumentItem `xml:"pcxFcaPolicyDocument,omitempty"`
	CreatedAt                 string           `xml:"createdAt,omitempty"`
	Description               string           `xml:"description,omitempty"`
	ExpectedEffectiveAt       string           `xml:"expectedEffectiveAt,omitempty"`
	FcaPolicyID               string           `xml:"fcaPolicyId,omitempty"`
	NetworkResourceType       string           `xml:"networkResourceType,omitempty"`
	Version                   int32            `xml:"version"`
	ShowBackEnabled           bool             `xml:"showBackEnabled"`
}

type fcaAssociationItem struct {
	AssociatedAt           string `xml:"associatedAt,omitempty"`
	AssociationMode        string `xml:"associationMode,omitempty"`
	ExpectedEffectiveAt    string `xml:"expectedEffectiveAt,omitempty"`
	FcaPolicyAssociationID string `xml:"fcaPolicyAssociationId,omitempty"`
	FcaPolicyID            string `xml:"fcaPolicyId,omitempty"`
	ManagedBy              string `xml:"managedBy,omitempty"`
	NetworkResourceID      string `xml:"networkResourceId,omitempty"`
	OwnerAccount           string `xml:"ownerAccount,omitempty"`
}

func toFcaAssociationItem(a FcaAssociation) fcaAssociationItem {
	return fcaAssociationItem{
		AssociatedAt: fcaTime(a.AssociatedAt), AssociationMode: a.AssociationMode,
		ExpectedEffectiveAt: fcaTime(a.ExpectedEffectiveAt), FcaPolicyAssociationID: a.ID, FcaPolicyID: a.PolicyID,
		ManagedBy: fcaManagedByAccount, NetworkResourceID: a.NetworkResourceID, OwnerAccount: a.OwnerAccount,
	}
}

type fcaFailureItem struct {
	FailureCode   string `xml:"failureCode"`
	FailureReason string `xml:"failureReason"`
	ResourceID    string `xml:"resourceId"`
}

func toFcaFailureItems(failures []FcaOperationFailure) []fcaFailureItem {
	out := make([]fcaFailureItem, 0, len(failures))
	for _, f := range failures {
		out = append(out, fcaFailureItem(f))
	}

	return out
}

type createFcaPolicyResponse struct {
	XMLName             xml.Name `xml:"CreateNetworkingFlexCostAllocationPolicyResponse"`
	Xmlns               string   `xml:"xmlns,attr"`
	RequestID           string   `xml:"requestId"`
	CreatedAt           string   `xml:"createdAt"`
	ExpectedEffectiveAt string   `xml:"expectedEffectiveAt"`
	FcaPolicyArn        string   `xml:"fcaPolicyArn"`
	FcaPolicyID         string   `xml:"fcaPolicyId"`
}

type modifyFcaPolicyResponse struct {
	XMLName                    xml.Name `xml:"ModifyNetworkingFlexCostAllocationPolicyResponse"`
	Xmlns                      string   `xml:"xmlns,attr"`
	RequestID                  string   `xml:"requestId"`
	FcaPolicyID                string   `xml:"fcaPolicyId"`
	UpdatedAt                  string   `xml:"updatedAt"`
	VersionExpectedEffectiveAt string   `xml:"versionExpectedEffectiveAt"`
	Version                    int32    `xml:"version"`
}

type describeFcaPoliciesResponse struct {
	XMLName   xml.Name        `xml:"DescribeNetworkingFlexCostAllocationPoliciesResponse"`
	Xmlns     string          `xml:"xmlns,attr"`
	RequestID string          `xml:"requestId"`
	NextToken string          `xml:"nextToken,omitempty"`
	Policies  []fcaPolicyItem `xml:"flexCostAllocationPolicies>item"`
}

type getFcaPolicyVersionsResponse struct {
	XMLName   xml.Name         `xml:"GetNetworkingFlexCostAllocationPolicyVersionsResponse"`
	Xmlns     string           `xml:"xmlns,attr"`
	RequestID string           `xml:"requestId"`
	Versions  []fcaVersionItem `xml:"fcaPolicyVersions>item"`
}

type deleteFcaPoliciesResponse struct {
	XMLName    xml.Name         `xml:"DeleteNetworkingFlexCostAllocationPoliciesResponse"`
	Xmlns      string           `xml:"xmlns,attr"`
	RequestID  string           `xml:"requestId"`
	Failed     []fcaFailureItem `xml:"failed>item"`
	Successful []string         `xml:"successful>item"`
}

type associateFcaPolicyResponse struct {
	XMLName      xml.Name             `xml:"AssociateNetworkingFlexCostAllocationPolicyResponse"`
	Xmlns        string               `xml:"xmlns,attr"`
	RequestID    string               `xml:"requestId"`
	Failures     []fcaFailureItem     `xml:"fcaPolicyAssociationFailures>item"`
	Associations []fcaAssociationItem `xml:"fcaPolicyAssociations>item"`
}

type disassociateFcaPolicyResponse struct {
	XMLName       xml.Name         `xml:"DisassociateNetworkingFlexCostAllocationPolicyResponse"`
	Xmlns         string           `xml:"xmlns,attr"`
	RequestID     string           `xml:"requestId"`
	Failures      []fcaFailureItem `xml:"fcaPolicyDisassociationFailures>item"`
	Disassociated []string         `xml:"fcaPolicyDisassociations>item"`
}

type describeFcaAssociationsResponse struct {
	XMLName      xml.Name             `xml:"DescribeNetworkingFlexCostAllocationPolicyAssociationsResponse"`
	Xmlns        string               `xml:"xmlns,attr"`
	RequestID    string               `xml:"requestId"`
	NextToken    string               `xml:"nextToken,omitempty"`
	Associations []fcaAssociationItem `xml:"fcaPolicyAssociations>item"`
}

func parseFcaDocument(vals url.Values, prefix string) *FcaPolicyDocument {
	if !hasPrefixKey(vals, prefix) {
		return nil
	}

	d := &FcaPolicyDocument{
		Dimensions:           parseMemberList(vals, prefix+"Dimensions"),
		ReportingGranularity: parseMemberList(vals, prefix+"ReportingGranularity"),
		PrefixesType:         vals.Get(prefix + "CidrRangeSpecifications.PrefixesType"),
	}

	for i := 1; hasPrefixKey(vals, fmt.Sprintf("%sCidrRangeSpecifications.Prefixes.%d.", prefix, i)); i++ {
		p := fmt.Sprintf("%sCidrRangeSpecifications.Prefixes.%d.", prefix, i)
		d.Prefixes = append(
			d.Prefixes,
			FcaCidrMapping{CidrLabel: vals.Get(p + "CidrLabel"), CidrRange: vals.Get(p + "CidrRange")},
		)
	}

	return d
}

func parseFcaPolicySpec(vals url.Values) (FcaPolicySpec, error) {
	spec := FcaPolicySpec{
		NetworkResourceType: vals.Get("NetworkResourceType"), ClientToken: vals.Get("ClientToken"),
		Tags: parseTagSpecificationPlural(vals, "fca-policy"),
	}

	if vals.Has("Description") {
		d := vals.Get("Description")
		spec.Description = &d
	}

	var err error
	if spec.ShowBackEnabled, err = parseBoolField(vals, "ShowBackEnabled"); err != nil {
		return spec, err
	}

	for _, doc := range []struct{ prefix, kind string }{
		{"InstanceFcaPolicyDocument.", fcaTypeInstance}, {"NatFcaPolicyDocument.", fcaTypeNat},
		{"PcxFcaPolicyDocument.", fcaTypePcx},
	} {
		if d := parseFcaDocument(vals, doc.prefix); d != nil {
			if spec.Document != nil {
				return spec, fmt.Errorf("%w: specify only one policy document", ErrInvalidParameter)
			}

			spec.Document, spec.DocumentType = d, doc.kind
		}
	}

	return spec, nil
}

func (h *Handler) handleCreateFcaPolicy(vals url.Values, reqID string) (any, error) {
	spec, err := parseFcaPolicySpec(vals)
	if err != nil {
		return nil, err
	}

	p, err := h.Backend.CreateNetworkingFlexCostAllocationPolicy(spec)
	if err != nil {
		return nil, err
	}

	return &createFcaPolicyResponse{
		Xmlns: ec2XMLNS, RequestID: reqID, CreatedAt: fcaTime(p.CreatedAt),
		ExpectedEffectiveAt: fcaTime(p.ExpectedEffectiveAt), FcaPolicyArn: p.Arn, FcaPolicyID: p.ID,
	}, nil
}

func (h *Handler) handleModifyFcaPolicy(vals url.Values, reqID string) (any, error) {
	spec, err := parseFcaPolicySpec(vals)
	if err != nil {
		return nil, err
	}

	p, err := h.Backend.ModifyNetworkingFlexCostAllocationPolicy(vals.Get("FcaPolicyId"), spec)
	if err != nil {
		return nil, err
	}

	return &modifyFcaPolicyResponse{
		Xmlns: ec2XMLNS, RequestID: reqID, FcaPolicyID: p.ID, UpdatedAt: fcaTime(p.UpdatedAt),
		VersionExpectedEffectiveAt: fcaTime(p.ExpectedEffectiveAt), Version: p.LatestVersion,
	}, nil
}

func (h *Handler) handleDescribeFcaPolicies(vals url.Values, reqID string) (any, error) {
	policies, err := h.Backend.DescribeNetworkingFlexCostAllocationPolicies(parseMemberList(vals, "FcaPolicyIds"))
	if err != nil {
		return nil, err
	}

	resp := &describeFcaPoliciesResponse{Xmlns: ec2XMLNS, RequestID: reqID}
	for i := range policies {
		resp.Policies = append(resp.Policies, h.toFcaPolicyItem(&policies[i]))
	}

	return finishDescribe(vals, resp, describeOpts{
		spec: pageSpec{min: fcaPageMin, max: ec2PageMaxDefault, defaultTo: fcaPageDefault}, filters: true,
	})
}

const (
	fcaPageMin     = 5
	fcaPageDefault = 100
)

func (h *Handler) handleGetFcaPolicyVersions(vals url.Values, reqID string) (any, error) {
	var include []int32

	for _, raw := range parseMemberList(vals, "VersionsToInclude") {
		n, err := strconv.ParseInt(raw, 10, 32)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid VersionsToInclude %q", ErrInvalidParameter, raw)
		}

		include = append(include, int32(n))
	}

	id := vals.Get("FcaPolicyId")

	versions, err := h.Backend.GetNetworkingFlexCostAllocationPolicyVersions(id, include)
	if err != nil {
		return nil, err
	}

	policies, err := h.Backend.DescribeNetworkingFlexCostAllocationPolicies([]string{id})
	if err != nil {
		return nil, err
	}

	resp := &getFcaPolicyVersionsResponse{Xmlns: ec2XMLNS, RequestID: reqID}

	for _, v := range versions {
		docs := toFcaDocuments(policies[0].NetworkResourceType, v.Document)
		resp.Versions = append(resp.Versions, fcaVersionItem{
			InstanceFcaPolicyDocument: docs.Instance, NatFcaPolicyDocument: docs.Nat, PcxFcaPolicyDocument: docs.Pcx,
			CreatedAt: fcaTime(
				v.CreatedAt,
			), Description: v.Description, ExpectedEffectiveAt: fcaTime(v.ExpectedEffectiveAt),
			FcaPolicyID: id, NetworkResourceType: policies[0].NetworkResourceType, Version: v.Version,
			ShowBackEnabled: v.ShowBackEnabled,
		})
	}

	return resp, nil
}

func (h *Handler) handleDeleteFcaPolicies(vals url.Values, reqID string) (any, error) {
	res, err := h.Backend.DeleteNetworkingFlexCostAllocationPolicies(parseMemberList(vals, "FcaPolicyIds"))
	if err != nil {
		return nil, err
	}

	return &deleteFcaPoliciesResponse{
		Xmlns: ec2XMLNS, RequestID: reqID, Failed: toFcaFailureItems(res.Failures), Successful: res.Done,
	}, nil
}

func (h *Handler) handleAssociateFcaPolicy(vals url.Values, reqID string) (any, error) {
	res, err := h.Backend.AssociateNetworkingFlexCostAllocationPolicy(FcaAssociateSpec{
		PolicyID: vals.Get("FcaPolicyId"), NetworkIDs: parseMemberList(vals, "NetworkResourceIds"),
		ScopeType: vals.Get("NetworkResourceScope.ResourceType"),
		ScopeIDs:  parseMemberList(vals, "NetworkResourceScope.ResourceIds"),
	})
	if err != nil {
		return nil, err
	}

	resp := &associateFcaPolicyResponse{Xmlns: ec2XMLNS, RequestID: reqID, Failures: toFcaFailureItems(res.Failures)}
	for _, a := range res.Associations {
		resp.Associations = append(resp.Associations, toFcaAssociationItem(a))
	}

	return resp, nil
}

func (h *Handler) handleDisassociateFcaPolicy(vals url.Values, reqID string) (any, error) {
	res, err := h.Backend.DisassociateNetworkingFlexCostAllocationPolicy(
		parseMemberList(vals, "FcaPolicyAssociationIds"),
	)
	if err != nil {
		return nil, err
	}

	return &disassociateFcaPolicyResponse{
		Xmlns: ec2XMLNS, RequestID: reqID, Failures: toFcaFailureItems(res.Failures), Disassociated: res.Done,
	}, nil
}

func (h *Handler) handleDescribeFcaAssociations(vals url.Values, reqID string) (any, error) {
	assocs, err := h.Backend.DescribeNetworkingFlexCostAllocationPolicyAssociations(
		parseMemberList(vals, "FcaPolicyAssociationIds"),
	)
	if err != nil {
		return nil, err
	}

	resp := &describeFcaAssociationsResponse{Xmlns: ec2XMLNS, RequestID: reqID}
	for _, a := range assocs {
		resp.Associations = append(resp.Associations, toFcaAssociationItem(a))
	}

	return finishDescribe(renameFilter(vals, "resource-id", "network-resource-id"), resp, describeOpts{
		spec: pageSpec{min: fcaPageMin, max: ec2PageMaxDefault, defaultTo: fcaPageDefault}, filters: true,
	})
}
