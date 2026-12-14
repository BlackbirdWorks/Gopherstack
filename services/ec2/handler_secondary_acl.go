package ec2

import (
	"encoding/xml"
	"fmt"
	"net/url"
	"strings"
)

func registerSecondaryACLOps(h *Handler, ops map[string]ec2ActionFn) {
	ops["CreateSecondaryNetworkAcl"] = h.handleCreateSecondaryNetworkACL
	ops["DeleteSecondaryNetworkAcl"] = h.handleDeleteSecondaryNetworkACL
	ops["DescribeSecondaryNetworkAcls"] = h.handleDescribeSecondaryNetworkACLs
	ops["CreateSecondaryNetworkAclAssociation"] = h.handleCreateSecondaryNetworkACLAssociation
	ops["DeleteSecondaryNetworkAclAssociation"] = h.handleDeleteSecondaryNetworkACLAssociation
	ops["DescribeSecondaryNetworkAclAssociations"] = h.handleDescribeSecondaryNetworkACLAssociations
	ops["CreateSecondaryNetworkAclEntries"] = h.handleCreateSecondaryNetworkACLEntries
	ops["DeleteSecondaryNetworkAclEntries"] = h.handleDeleteSecondaryNetworkACLEntries
	ops["DescribeSecondaryNetworkAclEntries"] = h.handleDescribeSecondaryNetworkACLEntries
}

func secondaryACLSupportedOperations() []string {
	return []string{
		"CreateSecondaryNetworkAcl",
		"DeleteSecondaryNetworkAcl",
		"DescribeSecondaryNetworkAcls",
		"CreateSecondaryNetworkAclAssociation",
		"DeleteSecondaryNetworkAclAssociation",
		"DescribeSecondaryNetworkAclAssociations",
		"CreateSecondaryNetworkAclEntries",
		"DeleteSecondaryNetworkAclEntries",
		"DescribeSecondaryNetworkAclEntries",
	}
}

type secondaryNetworkACLItem struct {
	AddressType            string          `xml:"addressType,omitempty"`
	AvailabilityZone       string          `xml:"availabilityZone,omitempty"`
	AvailabilityZoneID     string          `xml:"availabilityZoneId,omitempty"`
	OwnerID                string          `xml:"ownerId,omitempty"`
	SecondaryNetworkACLArn string          `xml:"secondaryNetworkAclArn,omitempty"`
	SecondaryNetworkACLID  string          `xml:"secondaryNetworkAclId,omitempty"`
	SecondaryNetworkID     string          `xml:"secondaryNetworkId,omitempty"`
	State                  string          `xml:"state,omitempty"`
	TagSet                 []simpleTagItem `xml:"tagSet>item"`
}

func (h *Handler) toSecondaryNetworkACLItem(a *SecondaryNetworkACL) secondaryNetworkACLItem {
	return secondaryNetworkACLItem{
		AddressType:            a.AddressType,
		AvailabilityZone:       a.AvailabilityZone,
		AvailabilityZoneID:     a.AvailabilityZoneID,
		OwnerID:                a.OwnerID,
		SecondaryNetworkACLArn: a.SecondaryNetworkACLArn,
		SecondaryNetworkACLID:  a.SecondaryNetworkACLID,
		SecondaryNetworkID:     a.SecondaryNetworkID,
		State:                  a.State,
		TagSet:                 tagItemsFromMap(h.Backend.TagsForResource(a.SecondaryNetworkACLID)),
	}
}

type secondaryNetworkACLAssociationItem struct {
	AvailabilityZone                  string          `xml:"availabilityZone,omitempty"`
	AvailabilityZoneID                string          `xml:"availabilityZoneId,omitempty"`
	OwnerID                           string          `xml:"ownerId,omitempty"`
	SecondaryNetworkACLAssociationArn string          `xml:"secondaryNetworkAclAssociationArn,omitempty"`
	SecondaryNetworkACLAssociationID  string          `xml:"secondaryNetworkAclAssociationId,omitempty"`
	SecondaryNetworkACLID             string          `xml:"secondaryNetworkAclId,omitempty"`
	SecondarySubnetID                 string          `xml:"secondarySubnetId,omitempty"`
	State                             string          `xml:"state,omitempty"`
	TagSet                            []simpleTagItem `xml:"tagSet>item"`
}

func (h *Handler) toSecondaryNetworkACLAssociationItem(
	a *SecondaryNetworkACLAssociation,
) secondaryNetworkACLAssociationItem {
	return secondaryNetworkACLAssociationItem{
		AvailabilityZone:                  a.AvailabilityZone,
		AvailabilityZoneID:                a.AvailabilityZoneID,
		OwnerID:                           a.OwnerID,
		SecondaryNetworkACLAssociationArn: a.AssociationArn,
		SecondaryNetworkACLAssociationID:  a.AssociationID,
		SecondaryNetworkACLID:             a.ACLID,
		SecondarySubnetID:                 a.SecondarySubnetID,
		State:                             a.State,
		TagSet:                            tagItemsFromMap(h.Backend.TagsForResource(a.AssociationID)),
	}
}

type secondaryNetworkACLIcmpItem struct {
	Code int32 `xml:"code"`
	Type int32 `xml:"type"`
}

type secondaryNetworkACLPortRangeItem struct {
	From int32 `xml:"from"`
	To   int32 `xml:"to"`
}

type secondaryNetworkACLEntryItem struct {
	IcmpTypeCode          *secondaryNetworkACLIcmpItem      `xml:"icmpTypeCode,omitempty"`
	PortRange             *secondaryNetworkACLPortRangeItem `xml:"portRange,omitempty"`
	Action                string                            `xml:"action"`
	Direction             string                            `xml:"direction"`
	Ipv4CidrBlock         string                            `xml:"ipv4CidrBlock,omitempty"`
	Ipv6CidrBlock         string                            `xml:"ipv6CidrBlock,omitempty"`
	OwnerID               string                            `xml:"ownerId,omitempty"`
	SecondaryNetworkACLID string                            `xml:"secondaryNetworkAclId"`
	Protocol              int32                             `xml:"protocol"`
	RuleNumber            int32                             `xml:"ruleNumber"`
}

func toSecondaryNetworkACLEntryItem(e SecondaryNetworkACLEntry) secondaryNetworkACLEntryItem {
	item := secondaryNetworkACLEntryItem{
		Action: e.Action, Direction: e.Direction, Ipv4CidrBlock: e.Ipv4CidrBlock, Ipv6CidrBlock: e.Ipv6CidrBlock,
		OwnerID: e.OwnerID, SecondaryNetworkACLID: e.ACLID, Protocol: e.Protocol, RuleNumber: e.RuleNumber,
		PortRange: &secondaryNetworkACLPortRangeItem{From: e.PortFrom, To: e.PortTo},
	}

	if e.Protocol == secondaryACLProtoICMP || e.Protocol == secondaryACLProtoICMPv6 {
		item.IcmpTypeCode = &secondaryNetworkACLIcmpItem{Code: e.IcmpCode, Type: e.IcmpType}
	}

	return item
}

func toSecondaryNetworkACLEntryItems(entries []SecondaryNetworkACLEntry) []secondaryNetworkACLEntryItem {
	out := make([]secondaryNetworkACLEntryItem, 0, len(entries))
	for _, e := range entries {
		out = append(out, toSecondaryNetworkACLEntryItem(e))
	}

	return out
}

type createSecondaryNetworkACLResponse struct {
	XMLName             xml.Name                `xml:"CreateSecondaryNetworkAclResponse"`
	Xmlns               string                  `xml:"xmlns,attr"`
	RequestID           string                  `xml:"requestId"`
	ClientToken         string                  `xml:"clientToken,omitempty"`
	SecondaryNetworkACL secondaryNetworkACLItem `xml:"secondaryNetworkAcl"`
}

type deleteSecondaryNetworkACLResponse struct {
	XMLName             xml.Name                `xml:"DeleteSecondaryNetworkAclResponse"`
	Xmlns               string                  `xml:"xmlns,attr"`
	RequestID           string                  `xml:"requestId"`
	ClientToken         string                  `xml:"clientToken,omitempty"`
	SecondaryNetworkACL secondaryNetworkACLItem `xml:"secondaryNetworkAcl"`
}

type describeSecondaryNetworkACLsResponse struct {
	XMLName              xml.Name                  `xml:"DescribeSecondaryNetworkAclsResponse"`
	Xmlns                string                    `xml:"xmlns,attr"`
	RequestID            string                    `xml:"requestId"`
	NextToken            string                    `xml:"nextToken,omitempty"`
	SecondaryNetworkACLs []secondaryNetworkACLItem `xml:"secondaryNetworkAclSet>item"`
}

type createSecondaryNetworkACLAssociationResponse struct {
	XMLName                        xml.Name                           `xml:"CreateSecondaryNetworkAclAssociationResponse"`
	Xmlns                          string                             `xml:"xmlns,attr"`
	RequestID                      string                             `xml:"requestId"`
	ClientToken                    string                             `xml:"clientToken,omitempty"`
	SecondaryNetworkACLAssociation secondaryNetworkACLAssociationItem `xml:"secondaryNetworkAclAssociation"`
}

type deleteSecondaryNetworkACLAssociationResponse struct {
	XMLName                        xml.Name                           `xml:"DeleteSecondaryNetworkAclAssociationResponse"`
	Xmlns                          string                             `xml:"xmlns,attr"`
	RequestID                      string                             `xml:"requestId"`
	ClientToken                    string                             `xml:"clientToken,omitempty"`
	SecondaryNetworkACLAssociation secondaryNetworkACLAssociationItem `xml:"secondaryNetworkAclAssociation"`
}

type describeSecondaryNetworkACLAssociationsResponse struct {
	XMLName xml.Name `xml:"DescribeSecondaryNetworkAclAssociationsResponse"`

	Xmlns                           string                               `xml:"xmlns,attr"`
	RequestID                       string                               `xml:"requestId"`
	NextToken                       string                               `xml:"nextToken,omitempty"`
	SecondaryNetworkACLAssociations []secondaryNetworkACLAssociationItem `xml:"secondaryNetworkAclAssociationSet>item"`
}

type createSecondaryNetworkACLEntriesResponse struct {
	XMLName                    xml.Name                       `xml:"CreateSecondaryNetworkAclEntriesResponse"`
	Xmlns                      string                         `xml:"xmlns,attr"`
	RequestID                  string                         `xml:"requestId"`
	SecondaryNetworkACLEntries []secondaryNetworkACLEntryItem `xml:"secondaryNetworkAclEntrySet>item"`
}

type deleteSecondaryNetworkACLEntriesResponse struct {
	XMLName                    xml.Name                       `xml:"DeleteSecondaryNetworkAclEntriesResponse"`
	Xmlns                      string                         `xml:"xmlns,attr"`
	RequestID                  string                         `xml:"requestId"`
	SecondaryNetworkACLEntries []secondaryNetworkACLEntryItem `xml:"secondaryNetworkAclEntrySet>item"`
}

type describeSecondaryNetworkACLEntriesResponse struct {
	XMLName                    xml.Name                       `xml:"DescribeSecondaryNetworkAclEntriesResponse"`
	Xmlns                      string                         `xml:"xmlns,attr"`
	RequestID                  string                         `xml:"requestId"`
	NextToken                  string                         `xml:"nextToken,omitempty"`
	SecondaryNetworkACLEntries []secondaryNetworkACLEntryItem `xml:"secondaryNetworkAclEntrySet>item"`
}

func (h *Handler) handleCreateSecondaryNetworkACL(vals url.Values, reqID string) (any, error) {
	acl, err := h.Backend.CreateSecondaryNetworkACL(
		vals.Get("SecondaryNetworkId"), vals.Get("AddressType"), vals.Get("ClientToken"),
		parseTagSpecification(vals, "secondary-network-acl"),
	)
	if err != nil {
		return nil, err
	}

	return &createSecondaryNetworkACLResponse{
		Xmlns: ec2XMLNS, RequestID: reqID, ClientToken: acl.ClientToken,
		SecondaryNetworkACL: h.toSecondaryNetworkACLItem(acl),
	}, nil
}

func (h *Handler) handleDeleteSecondaryNetworkACL(vals url.Values, reqID string) (any, error) {
	id := vals.Get("SecondaryNetworkAclId")
	tags := h.Backend.TagsForResource(id)

	acl, err := h.Backend.DeleteSecondaryNetworkACL(id)
	if err != nil {
		return nil, err
	}

	item := h.toSecondaryNetworkACLItem(acl)
	item.TagSet = tagItemsFromMap(tags)

	return &deleteSecondaryNetworkACLResponse{
		Xmlns: ec2XMLNS, RequestID: reqID, ClientToken: vals.Get("ClientToken"), SecondaryNetworkACL: item,
	}, nil
}

func (h *Handler) handleDescribeSecondaryNetworkACLs(vals url.Values, reqID string) (any, error) {
	acls, err := h.Backend.DescribeSecondaryNetworkACLs(parseMemberList(vals, "SecondaryNetworkAclId"))
	if err != nil {
		return nil, err
	}

	resp := &describeSecondaryNetworkACLsResponse{Xmlns: ec2XMLNS, RequestID: reqID}
	for i := range acls {
		resp.SecondaryNetworkACLs = append(resp.SecondaryNetworkACLs, h.toSecondaryNetworkACLItem(&acls[i]))
	}

	return finishPagedFiltered(vals, resp)
}

func (h *Handler) handleCreateSecondaryNetworkACLAssociation(vals url.Values, reqID string) (any, error) {
	assoc, err := h.Backend.CreateSecondaryNetworkACLAssociation(
		vals.Get("SecondaryNetworkAclId"), vals.Get("SecondarySubnetId"), vals.Get("ClientToken"),
		parseTagSpecification(vals, "secondary-network-acl-association"),
	)
	if err != nil {
		return nil, err
	}

	return &createSecondaryNetworkACLAssociationResponse{
		Xmlns: ec2XMLNS, RequestID: reqID, ClientToken: assoc.ClientToken,
		SecondaryNetworkACLAssociation: h.toSecondaryNetworkACLAssociationItem(assoc),
	}, nil
}

func (h *Handler) handleDeleteSecondaryNetworkACLAssociation(vals url.Values, reqID string) (any, error) {
	id := vals.Get("SecondaryNetworkAclAssociationId")
	tags := h.Backend.TagsForResource(id)

	assoc, err := h.Backend.DeleteSecondaryNetworkACLAssociation(id)
	if err != nil {
		return nil, err
	}

	item := h.toSecondaryNetworkACLAssociationItem(assoc)
	item.TagSet = tagItemsFromMap(tags)

	return &deleteSecondaryNetworkACLAssociationResponse{
		Xmlns: ec2XMLNS, RequestID: reqID, ClientToken: vals.Get("ClientToken"),
		SecondaryNetworkACLAssociation: item,
	}, nil
}

func (h *Handler) handleDescribeSecondaryNetworkACLAssociations(vals url.Values, reqID string) (any, error) {
	assocs, err := h.Backend.DescribeSecondaryNetworkACLAssociations(
		parseMemberList(vals, "SecondaryNetworkAclAssociationId"),
	)
	if err != nil {
		return nil, err
	}

	resp := &describeSecondaryNetworkACLAssociationsResponse{Xmlns: ec2XMLNS, RequestID: reqID}
	for i := range assocs {
		resp.SecondaryNetworkACLAssociations = append(
			resp.SecondaryNetworkACLAssociations, h.toSecondaryNetworkACLAssociationItem(&assocs[i]),
		)
	}

	return finishPagedFiltered(vals, resp)
}

func parseOptionalInt32Key(vals url.Values, key string) (*int32, error) {
	if vals.Get(key) == "" {
		return nil, nil //nolint:nilnil // absent optional value
	}

	v, err := parseInt32Field(vals, key)
	if err != nil {
		return nil, err
	}

	return &v, nil
}

func hasPrefixKey(vals url.Values, prefix string) bool {
	for k := range vals {
		if strings.HasPrefix(k, prefix) {
			return true
		}
	}

	return false
}

func parseSecondaryACLEntrySpecs(vals url.Values) ([]SecondaryNetworkACLEntrySpec, error) {
	var specs []SecondaryNetworkACLEntrySpec

	for i := 1; hasPrefixKey(vals, fmt.Sprintf("Entry.%d.", i)); i++ {
		p := fmt.Sprintf("Entry.%d.", i)
		spec := SecondaryNetworkACLEntrySpec{
			Direction: vals.Get(p + "Direction"), Action: vals.Get(p + "Action"),
			Ipv4CidrBlock: vals.Get(p + "Ipv4CidrBlock"), Ipv6CidrBlock: vals.Get(p + "Ipv6CidrBlock"),
		}

		fields := []struct {
			dst **int32
			key string
		}{
			{&spec.Protocol, "Protocol"}, {&spec.RuleNumber, "RuleNumber"},
			{&spec.PortFrom, "PortRange.From"}, {&spec.PortTo, "PortRange.To"},
			{&spec.IcmpType, "IcmpTypeCode.Type"}, {&spec.IcmpCode, "IcmpTypeCode.Code"},
		}

		for _, f := range fields {
			n, err := parseOptionalInt32Key(vals, p+f.key)
			if err != nil {
				return nil, err
			}

			*f.dst = n
		}

		specs = append(specs, spec)
	}

	return specs, nil
}

func parseSecondaryACLEntryKeys(vals url.Values) ([]SecondaryNetworkACLEntryKey, error) {
	var keys []SecondaryNetworkACLEntryKey

	for i := 1; hasPrefixKey(vals, fmt.Sprintf("Entry.%d.", i)); i++ {
		p := fmt.Sprintf("Entry.%d.", i)

		rule, err := parseOptionalInt32Key(vals, p+"RuleNumber")
		if err != nil {
			return nil, err
		}

		keys = append(keys, SecondaryNetworkACLEntryKey{Direction: vals.Get(p + "Direction"), RuleNumber: rule})
	}

	return keys, nil
}

func (h *Handler) handleCreateSecondaryNetworkACLEntries(vals url.Values, reqID string) (any, error) {
	specs, err := parseSecondaryACLEntrySpecs(vals)
	if err != nil {
		return nil, err
	}

	entries, err := h.Backend.CreateSecondaryNetworkACLEntries(vals.Get("SecondaryNetworkAclId"), specs)
	if err != nil {
		return nil, err
	}

	return &createSecondaryNetworkACLEntriesResponse{
		Xmlns: ec2XMLNS, RequestID: reqID, SecondaryNetworkACLEntries: toSecondaryNetworkACLEntryItems(entries),
	}, nil
}

func (h *Handler) handleDeleteSecondaryNetworkACLEntries(vals url.Values, reqID string) (any, error) {
	keys, err := parseSecondaryACLEntryKeys(vals)
	if err != nil {
		return nil, err
	}

	entries, err := h.Backend.DeleteSecondaryNetworkACLEntries(vals.Get("SecondaryNetworkAclId"), keys)
	if err != nil {
		return nil, err
	}

	return &deleteSecondaryNetworkACLEntriesResponse{
		Xmlns: ec2XMLNS, RequestID: reqID, SecondaryNetworkACLEntries: toSecondaryNetworkACLEntryItems(entries),
	}, nil
}

func (h *Handler) handleDescribeSecondaryNetworkACLEntries(vals url.Values, reqID string) (any, error) {
	resp := &describeSecondaryNetworkACLEntriesResponse{
		Xmlns: ec2XMLNS, RequestID: reqID,
		SecondaryNetworkACLEntries: toSecondaryNetworkACLEntryItems(h.Backend.DescribeSecondaryNetworkACLEntries()),
	}

	return finishPagedFiltered(vals, resp)
}
