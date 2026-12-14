package ec2

import (
	"encoding/xml"
	"fmt"
	"net/url"
	"time"
)

func registerTgwExtraOps(h *Handler, ops map[string]ec2ActionFn) {
	ops["CreateTransitGatewayNetworkFunctionAttachment"] = h.handleCreateTgwNetworkFunctionAttachment
	ops["ModifyTransitGatewayNetworkFunctionAttachment"] = h.handleModifyTgwNetworkFunctionAttachment
	ops["DeleteTransitGatewayNetworkFunctionAttachment"] = h.handleDeleteTgwNetworkFunctionAttachment
	ops["DescribeTransitGatewayNetworkFunctionAttachments"] = h.handleDescribeTgwNetworkFunctionAttachments
	ops["GetTransitGatewayAttachmentNatConfiguration"] = h.handleGetTgwAttachmentNatConfiguration
	ops["ModifyTransitGatewayAttachmentNatConfiguration"] = h.handleModifyTgwAttachmentNatConfiguration
	ops["ModifyTransitGatewayPeeringAttachment"] = h.handleModifyTgwPeeringAttachment
	ops["AssociateKmsKeyId"] = h.handleAssociateKmsKeyID
	ops["DisassociateKmsKeyId"] = h.handleDisassociateKmsKeyID
}

func tgwExtraSupportedOperations() []string {
	return []string{
		"CreateTransitGatewayNetworkFunctionAttachment",
		"ModifyTransitGatewayNetworkFunctionAttachment",
		"DeleteTransitGatewayNetworkFunctionAttachment",
		"DescribeTransitGatewayNetworkFunctionAttachments",
		"GetTransitGatewayAttachmentNatConfiguration",
		"ModifyTransitGatewayAttachmentNatConfiguration",
		"ModifyTransitGatewayPeeringAttachment",
		"AssociateKmsKeyId",
		"DisassociateKmsKeyId",
	}
}

type tgwNetworkFunctionAttachmentItem struct {
	CreationTime               string          `xml:"creationTime"`
	ResourceID                 string          `xml:"resourceId"`
	ResourceOwnerID            string          `xml:"resourceOwnerId"`
	State                      string          `xml:"state"`
	TransitGatewayAttachmentID string          `xml:"transitGatewayAttachmentId"`
	TransitGatewayID           string          `xml:"transitGatewayId"`
	TransitGatewayOwnerID      string          `xml:"transitGatewayOwnerId"`
	AvailabilityZoneIDs        []string        `xml:"availabilityZoneIdSet>item"`
	AvailabilityZones          []string        `xml:"availabilityZoneSet>item"`
	TagSet                     []simpleTagItem `xml:"tagSet>item"`
}

func (h *Handler) toTgwNetworkFunctionAttachmentItem(
	a *TransitGatewayNetworkFunctionAttachment,
) tgwNetworkFunctionAttachmentItem {
	ids := make([]string, 0, len(a.AvailabilityZones))
	for _, z := range a.AvailabilityZones {
		ids = append(ids, availabilityZoneID(z))
	}

	return tgwNetworkFunctionAttachmentItem{
		CreationTime: a.CreationTime.UTC().Format(time.RFC3339), ResourceID: a.ServiceName, ResourceOwnerID: a.OwnerID,
		State: a.State, TransitGatewayAttachmentID: a.ID, TransitGatewayID: a.TransitGatewayID,
		TransitGatewayOwnerID: a.OwnerID, AvailabilityZoneIDs: ids, AvailabilityZones: a.AvailabilityZones,
		TagSet: tagItemsFromMap(h.Backend.TagsForResource(a.ID)),
	}
}

type tgwNetworkFunctionAttachmentResponse struct {
	XMLName    xml.Name
	Xmlns      string                           `xml:"xmlns,attr"`
	RequestID  string                           `xml:"requestId"`
	Attachment tgwNetworkFunctionAttachmentItem `xml:"transitGatewayNetworkFunctionAttachment"`
}

type describeTgwNetworkFunctionAttachmentsResponse struct {
	XMLName     xml.Name                           `xml:"DescribeTransitGatewayNetworkFunctionAttachmentsResponse"`
	Xmlns       string                             `xml:"xmlns,attr"`
	RequestID   string                             `xml:"requestId"`
	NextToken   string                             `xml:"nextToken,omitempty"`
	Attachments []tgwNetworkFunctionAttachmentItem `xml:"transitGatewayNetworkFunctionAttachmentSet>item"`
}

func (h *Handler) tgwNetworkFunctionResponse(
	op, reqID string, a *TransitGatewayNetworkFunctionAttachment,
) *tgwNetworkFunctionAttachmentResponse {
	return &tgwNetworkFunctionAttachmentResponse{
		XMLName: xml.Name{Local: op + "Response"}, Xmlns: ec2XMLNS, RequestID: reqID,
		Attachment: h.toTgwNetworkFunctionAttachmentItem(a),
	}
}

func (h *Handler) handleCreateTgwNetworkFunctionAttachment(vals url.Values, reqID string) (any, error) {
	a, err := h.Backend.CreateTransitGatewayNetworkFunctionAttachment(
		vals.Get("ServiceName"), vals.Get("TransitGatewayId"),
		parseMemberList(vals, "AvailabilityZone"), parseMemberList(vals, "AvailabilityZoneId"),
		parseTagSpecification(vals, "transit-gateway-attachment"),
	)
	if err != nil {
		return nil, err
	}

	return h.tgwNetworkFunctionResponse("CreateTransitGatewayNetworkFunctionAttachment", reqID, a), nil
}

func (h *Handler) handleModifyTgwNetworkFunctionAttachment(vals url.Values, reqID string) (any, error) {
	a, err := h.Backend.ModifyTransitGatewayNetworkFunctionAttachment(
		vals.Get("TransitGatewayAttachmentId"),
		parseMemberList(vals, "AddAvailabilityZone"), parseMemberList(vals, "AddAvailabilityZoneId"),
		parseMemberList(vals, "RemoveAvailabilityZone"), parseMemberList(vals, "RemoveAvailabilityZoneId"),
	)
	if err != nil {
		return nil, err
	}

	return h.tgwNetworkFunctionResponse("ModifyTransitGatewayNetworkFunctionAttachment", reqID, a), nil
}

func (h *Handler) handleDeleteTgwNetworkFunctionAttachment(vals url.Values, reqID string) (any, error) {
	a, err := h.Backend.DeleteTransitGatewayNetworkFunctionAttachment(vals.Get("TransitGatewayAttachmentId"))
	if err != nil {
		return nil, err
	}

	return h.tgwNetworkFunctionResponse("DeleteTransitGatewayNetworkFunctionAttachment", reqID, a), nil
}

func (h *Handler) handleDescribeTgwNetworkFunctionAttachments(vals url.Values, reqID string) (any, error) {
	rows, err := h.Backend.DescribeTransitGatewayNetworkFunctionAttachments(
		parseMemberList(vals, "TransitGatewayAttachmentIds"),
	)
	if err != nil {
		return nil, err
	}

	resp := &describeTgwNetworkFunctionAttachmentsResponse{Xmlns: ec2XMLNS, RequestID: reqID}
	for i := range rows {
		resp.Attachments = append(resp.Attachments, h.toTgwNetworkFunctionAttachmentItem(&rows[i]))
	}

	return finishDescribe(vals, resp, describeOpts{
		spec: pageSpec{min: fcaPageMin, max: ec2PageMaxDefault, defaultTo: fcaPageDefault}, filters: true,
	})
}

type tgwNatRuleItem struct {
	MatchSourceCidr string `xml:"matchSourceCidr"`
	NatCidr         string `xml:"natCidr"`
	State           string `xml:"state"`
	RuleNumber      int32  `xml:"ruleNumber"`
}

type tgwNatConfigurationResponse struct {
	XMLName               xml.Name
	Xmlns                 string           `xml:"xmlns,attr"`
	RequestID             string           `xml:"requestId"`
	NatGatewaySupport     string           `xml:"natGatewaySupport"`
	NatSystemRouteSupport string           `xml:"natSystemRouteSupport"`
	AttachmentID          string           `xml:"transitGatewayAttachmentId"`
	Rules                 []tgwNatRuleItem `xml:"natGatewayRuleSet>item"`
}

func tgwNatConfigurationResult(op, reqID string, c *TransitGatewayNatConfiguration) *tgwNatConfigurationResponse {
	state := TgwNatRuleState(c.NatGatewaySupport)
	resp := &tgwNatConfigurationResponse{
		XMLName:               xml.Name{Local: op + "Response"},
		Xmlns:                 ec2XMLNS,
		RequestID:             reqID,
		NatGatewaySupport:     c.NatGatewaySupport,
		NatSystemRouteSupport: c.NatSystemRouteSupport,
		AttachmentID:          c.AttachmentID,
	}

	for _, r := range c.Rules {
		resp.Rules = append(resp.Rules, tgwNatRuleItem{
			MatchSourceCidr: r.MatchSourceCidr, NatCidr: r.NatCidr, State: state, RuleNumber: r.RuleNumber,
		})
	}

	return resp
}

func (h *Handler) handleGetTgwAttachmentNatConfiguration(vals url.Values, reqID string) (any, error) {
	c, err := h.Backend.GetTransitGatewayAttachmentNatConfiguration(vals.Get("TransitGatewayAttachmentId"))
	if err != nil {
		return nil, err
	}

	return tgwNatConfigurationResult("GetTransitGatewayAttachmentNatConfiguration", reqID, c), nil
}

func (h *Handler) handleModifyTgwAttachmentNatConfiguration(vals url.Values, reqID string) (any, error) {
	u := TransitGatewayNatConfigurationUpdate{
		NatGatewaySupport: vals.Get("NatGatewaySupport"), NatSystemRouteSupport: vals.Get("NatSystemRouteSupport"),
		RulesSet: hasPrefixKey(vals, "NatGatewayRule."),
	}

	var err error
	if u.ResetRules, err = parseBoolField(vals, "ResetNatGatewayRules"); err != nil {
		return nil, err
	}

	for i := 1; hasPrefixKey(vals, fmt.Sprintf("NatGatewayRule.%d.", i)); i++ {
		p := fmt.Sprintf("NatGatewayRule.%d.", i)

		n, perr := parseOptionalInt32Key(vals, p+"RuleNumber")
		if perr != nil {
			return nil, perr
		}

		rule := TransitGatewayNatRule{
			MatchSourceCidr: vals.Get(p + "MatchSourceCidr"),
			NatCidr:         vals.Get(p + "NatCidr"),
		}
		if n != nil {
			rule.RuleNumber = *n
		}

		u.Rules = append(u.Rules, rule)
	}

	c, err := h.Backend.ModifyTransitGatewayAttachmentNatConfiguration(vals.Get("TransitGatewayAttachmentId"), u)
	if err != nil {
		return nil, err
	}

	return tgwNatConfigurationResult("ModifyTransitGatewayAttachmentNatConfiguration", reqID, c), nil
}

type modifyTgwPeeringAttachmentResponse struct {
	XMLName    xml.Name                 `xml:"ModifyTransitGatewayPeeringAttachmentResponse"`
	Xmlns      string                   `xml:"xmlns,attr"`
	RequestID  string                   `xml:"requestId"`
	Attachment tgwPeeringAttachmentItem `xml:"transitGatewayPeeringAttachment"`
}

func (h *Handler) handleModifyTgwPeeringAttachment(vals url.Values, reqID string) (any, error) {
	allow, err := parseBoolField(vals, "Options.AllowMultipathResilience")
	if err != nil {
		return nil, err
	}

	id := vals.Get("TransitGatewayAttachmentId")

	att, err := h.Backend.ModifyTransitGatewayPeeringAttachment(id, TransitGatewayPeeringMultipathUpdate{
		Allow: allow, Mode: vals.Get("Options.MultipathResilienceMode"),
	})
	if err != nil {
		return nil, err
	}

	return &modifyTgwPeeringAttachmentResponse{
		Xmlns: ec2XMLNS, RequestID: reqID, Attachment: toTGWPeeringAttachmentItem(att, h.Backend.TagsForResource(id)),
	}, nil
}

type kmsAssociationResponse struct {
	XMLName   xml.Name
	Xmlns     string `xml:"xmlns,attr"`
	RequestID string `xml:"requestId"`
	Return    bool   `xml:"return"`
}

func (h *Handler) handleAssociateKmsKeyID(vals url.Values, reqID string) (any, error) {
	if err := h.Backend.AssociateKmsKeyID(vals.Get("SnapshotId"), vals.Get("KmsKeyId")); err != nil {
		return nil, err
	}

	return &kmsAssociationResponse{
		XMLName: xml.Name{Local: "AssociateKmsKeyIdResponse"}, Xmlns: ec2XMLNS, RequestID: reqID, Return: true,
	}, nil
}

func (h *Handler) handleDisassociateKmsKeyID(vals url.Values, reqID string) (any, error) {
	if err := h.Backend.DisassociateKmsKeyID(vals.Get("SnapshotId"), vals.Get("KmsKeyId")); err != nil {
		return nil, err
	}

	return &kmsAssociationResponse{
		XMLName: xml.Name{Local: "DisassociateKmsKeyIdResponse"}, Xmlns: ec2XMLNS, RequestID: reqID, Return: true,
	}, nil
}
