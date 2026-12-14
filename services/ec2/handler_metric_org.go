package ec2

import (
	"encoding/xml"
	"net/url"
)

func registerMetricOrgOps(h *Handler, ops map[string]ec2ActionFn) {
	ops["CreateMetricCategory"] = h.handleCreateMetricCategory
	ops["ModifyMetricCategory"] = h.handleModifyMetricCategory
	ops["DeleteMetricCategory"] = h.handleDeleteMetricCategory
	ops["DescribeMetricCategories"] = h.handleDescribeMetricCategories
	ops["EnableAwsOrganizationsManagement"] = h.handleEnableAwsOrganizationsManagement
	ops["DisableAwsOrganizationsManagement"] = h.handleDisableAwsOrganizationsManagement
	ops["EnableAwsOrganizationsFeature"] = h.handleEnableAwsOrganizationsFeature
	ops["DisableAwsOrganizationsFeature"] = h.handleDisableAwsOrganizationsFeature
	ops["GetAwsOrganizationsFeatureState"] = h.handleGetAwsOrganizationsFeatureState
}

func metricOrgSupportedOperations() []string {
	return []string{
		"CreateMetricCategory",
		"ModifyMetricCategory",
		"DeleteMetricCategory",
		"DescribeMetricCategories",
		"EnableAwsOrganizationsManagement",
		"DisableAwsOrganizationsManagement",
		"EnableAwsOrganizationsFeature",
		"DisableAwsOrganizationsFeature",
		"GetAwsOrganizationsFeatureState",
	}
}

type metricCategoryItem struct {
	MetricCategoryID string          `xml:"metricCategoryId"`
	Metrics          []string        `xml:"metricSet>item"`
	TagSet           []simpleTagItem `xml:"tagSet>item"`
}

func (h *Handler) toMetricCategoryItem(c *MetricCategory) metricCategoryItem {
	return metricCategoryItem{
		MetricCategoryID: c.ID, Metrics: c.Metrics, TagSet: tagItemsFromMap(h.Backend.TagsForResource(c.ID)),
	}
}

type createMetricCategoryResponse struct {
	XMLName        xml.Name           `xml:"CreateMetricCategoryResponse"`
	Xmlns          string             `xml:"xmlns,attr"`
	RequestID      string             `xml:"requestId"`
	MetricCategory metricCategoryItem `xml:"metricCategory"`
}

type modifyMetricCategoryResponse struct {
	XMLName        xml.Name           `xml:"ModifyMetricCategoryResponse"`
	Xmlns          string             `xml:"xmlns,attr"`
	RequestID      string             `xml:"requestId"`
	MetricCategory metricCategoryItem `xml:"metricCategory"`
}

type deleteMetricCategoryResponse struct {
	XMLName          xml.Name `xml:"DeleteMetricCategoryResponse"`
	Xmlns            string   `xml:"xmlns,attr"`
	RequestID        string   `xml:"requestId"`
	MetricCategoryID string   `xml:"metricCategoryId"`
}

type describeMetricCategoriesResponse struct {
	XMLName          xml.Name             `xml:"DescribeMetricCategoriesResponse"`
	Xmlns            string               `xml:"xmlns,attr"`
	RequestID        string               `xml:"requestId"`
	NextToken        string               `xml:"nextToken,omitempty"`
	MetricCategories []metricCategoryItem `xml:"metricCategorySet>item"`
}

type awsOrganizationsReturnResponse struct {
	XMLName   xml.Name
	Xmlns     string `xml:"xmlns,attr"`
	RequestID string `xml:"requestId"`
	Return    bool   `xml:"return"`
}

type getAwsOrganizationsFeatureStateResponse struct {
	XMLName   xml.Name `xml:"GetAwsOrganizationsFeatureStateResponse"`
	Xmlns     string   `xml:"xmlns,attr"`
	RequestID string   `xml:"requestId"`
	Feature   string   `xml:"feature"`
	State     string   `xml:"state"`
}

func (h *Handler) handleCreateMetricCategory(vals url.Values, reqID string) (any, error) {
	c, err := h.Backend.CreateMetricCategory(
		parseMemberList(vals, "Metric"), vals.Get("ClientToken"), parseTagSpecification(vals, "metric-category"),
	)
	if err != nil {
		return nil, err
	}

	return &createMetricCategoryResponse{
		Xmlns:          ec2XMLNS,
		RequestID:      reqID,
		MetricCategory: h.toMetricCategoryItem(c),
	}, nil
}

func (h *Handler) handleModifyMetricCategory(vals url.Values, reqID string) (any, error) {
	c, err := h.Backend.ModifyMetricCategory(vals.Get("MetricCategoryId"), parseMemberList(vals, "Metric"))
	if err != nil {
		return nil, err
	}

	return &modifyMetricCategoryResponse{
		Xmlns:          ec2XMLNS,
		RequestID:      reqID,
		MetricCategory: h.toMetricCategoryItem(c),
	}, nil
}

func (h *Handler) handleDeleteMetricCategory(vals url.Values, reqID string) (any, error) {
	id := vals.Get("MetricCategoryId")
	if err := h.Backend.DeleteMetricCategory(id); err != nil {
		return nil, err
	}

	return &deleteMetricCategoryResponse{Xmlns: ec2XMLNS, RequestID: reqID, MetricCategoryID: id}, nil
}

const (
	metricCategoryPageMin = 5
	metricCategoryPageMax = 100
)

func (h *Handler) handleDescribeMetricCategories(vals url.Values, reqID string) (any, error) {
	ids := parseMemberList(vals, "MetricCategoryId")

	cats, err := h.Backend.DescribeMetricCategories(ids)
	if err != nil {
		return nil, err
	}

	resp := &describeMetricCategoriesResponse{Xmlns: ec2XMLNS, RequestID: reqID}
	for i := range cats {
		resp.MetricCategories = append(resp.MetricCategories, h.toMetricCategoryItem(&cats[i]))
	}

	return finishDescribe(renameFilter(vals, "metric-name", "metricSet"), resp, describeOpts{
		spec: pageSpec{
			idParam: "MetricCategoryId", min: metricCategoryPageMin, max: metricCategoryPageMax,
			defaultTo: metricCategoryPageMax,
		},
		filters: true,
	})
}

func (h *Handler) handleEnableAwsOrganizationsManagement(vals url.Values, reqID string) (any, error) {
	if err := h.Backend.EnableAwsOrganizationsManagement(parseMemberList(vals, "Feature")); err != nil {
		return nil, err
	}

	return &awsOrganizationsReturnResponse{
		XMLName: xml.Name{
			Local: "EnableAwsOrganizationsManagementResponse",
		}, Xmlns: ec2XMLNS, RequestID: reqID, Return: true,
	}, nil
}

func (h *Handler) handleDisableAwsOrganizationsManagement(_ url.Values, reqID string) (any, error) {
	if err := h.Backend.DisableAwsOrganizationsManagement(); err != nil {
		return nil, err
	}

	return &awsOrganizationsReturnResponse{
		XMLName: xml.Name{
			Local: "DisableAwsOrganizationsManagementResponse",
		}, Xmlns: ec2XMLNS, RequestID: reqID, Return: true,
	}, nil
}

func (h *Handler) handleEnableAwsOrganizationsFeature(vals url.Values, reqID string) (any, error) {
	if err := h.Backend.EnableAwsOrganizationsFeature(vals.Get("Feature")); err != nil {
		return nil, err
	}

	return &awsOrganizationsReturnResponse{
		XMLName: xml.Name{
			Local: "EnableAwsOrganizationsFeatureResponse",
		}, Xmlns: ec2XMLNS, RequestID: reqID, Return: true,
	}, nil
}

func (h *Handler) handleDisableAwsOrganizationsFeature(vals url.Values, reqID string) (any, error) {
	if err := h.Backend.DisableAwsOrganizationsFeature(vals.Get("Feature")); err != nil {
		return nil, err
	}

	return &awsOrganizationsReturnResponse{
		XMLName: xml.Name{
			Local: "DisableAwsOrganizationsFeatureResponse",
		}, Xmlns: ec2XMLNS, RequestID: reqID, Return: true,
	}, nil
}

func (h *Handler) handleGetAwsOrganizationsFeatureState(vals url.Values, reqID string) (any, error) {
	feature := vals.Get("Feature")

	state, err := h.Backend.GetAwsOrganizationsFeatureState(feature)
	if err != nil {
		return nil, err
	}

	return &getAwsOrganizationsFeatureStateResponse{
		Xmlns:     ec2XMLNS,
		RequestID: reqID,
		Feature:   feature,
		State:     state,
	}, nil
}
