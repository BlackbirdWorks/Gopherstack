package redshift

import (
	"encoding/xml"
	"net/url"
	"slices"
	"strings"
)

const modelVersion10 = "1.0"

// ---- DescribeAccountAttributes ----

type xmlAccountAttribute struct {
	AttributeName   string `xml:"AttributeName"`
	AttributeValues string `xml:"AttributeValues>AttributeValueTarget>AttributeValue,omitempty"`
}

type xmlAccountAttributeList struct {
	Attributes []xmlAccountAttribute `xml:"AccountAttribute,omitempty"`
}

type xmlIdentityFederation struct {
	Mode string `xml:"Mode"`
}

type xmlSystemRolesFederation struct {
	Roles []string `xml:"Roles>SystemRoleName"`
}

type xmlIdentityConfiguration struct {
	IdentityFederation    *xmlIdentityFederation    `xml:"IdentityFederation,omitempty"`
	SystemRolesFederation *xmlSystemRolesFederation `xml:"SystemRolesFederation,omitempty"`
}

type xmlDescribeAccountAttributesResult struct {
	IdentityConfiguration *xmlIdentityConfiguration `xml:"IdentityConfiguration,omitempty"`
	AccountAttributeList  xmlAccountAttributeList   `xml:"AccountAttributes"`
}

type describeAccountAttributesResponse struct {
	XMLName xml.Name                           `xml:"DescribeAccountAttributesResponse"`
	Xmlns   string                             `xml:"xmlns,attr"`
	Result  xmlDescribeAccountAttributesResult `xml:"DescribeAccountAttributesResult"`
}

type modifyAccountAttributesResponse struct {
	Result struct {
		IdentityConfiguration *xmlIdentityConfiguration `xml:"IdentityConfiguration,omitempty"`
	} `xml:"ModifyAccountAttributesResult"`
	XMLName xml.Name `xml:"ModifyAccountAttributesResponse"`
	Xmlns   string   `xml:"xmlns,attr"`
}

const (
	attrMaxDeferMaintenanceDuration  = "max-defer-maintenance-duration"
	maxDeferMaintenanceDurationValue = "45"
	identityConfigPrefix             = "IdentityConfiguration."
	identityModeParam                = identityConfigPrefix + "IdentityFederation.Mode"
	systemRolesParam                 = identityConfigPrefix + "SystemRolesFederation.Roles"
)

func toXMLIdentityConfiguration(a *AccountAttributes) *xmlIdentityConfiguration {
	return &xmlIdentityConfiguration{
		IdentityFederation:    &xmlIdentityFederation{Mode: a.IdentityFederationMode},
		SystemRolesFederation: &xmlSystemRolesFederation{Roles: a.SystemRoles},
	}
}

func (h *Handler) handleDescribeAccountAttributes(vals url.Values) (any, error) {
	names := parseStringList(vals, "AttributeNames.AttributeName.")
	resp := &describeAccountAttributesResponse{Xmlns: redshiftXMLNS}

	if len(names) == 0 || slices.Contains(names, attrMaxDeferMaintenanceDuration) {
		resp.Result.AccountAttributeList.Attributes = []xmlAccountAttribute{{
			AttributeName:   attrMaxDeferMaintenanceDuration,
			AttributeValues: maxDeferMaintenanceDurationValue,
		}}
	}

	attrs := h.Backend.DescribeAccountIdentity()
	resp.Result.IdentityConfiguration = toXMLIdentityConfiguration(&attrs)

	return resp, nil
}

func (h *Handler) handleModifyAccountAttributes(vals url.Values) (any, error) {
	u := AccountIdentityUpdate{
		Mode:    vals.Get(identityModeParam),
		Roles:   parseStringList(vals, systemRolesParam+".SystemRoleName."),
		HasMode: vals.Has(identityModeParam),
	}

	for key := range vals {
		if strings.HasPrefix(key, systemRolesParam) {
			u.HasSystemRoles = true
		}
	}

	attrs, err := h.Backend.ModifyAccountAttributes(u)
	if err != nil {
		return nil, err
	}

	resp := &modifyAccountAttributesResponse{Xmlns: redshiftXMLNS}
	resp.Result.IdentityConfiguration = toXMLIdentityConfiguration(&attrs)

	return resp, nil
}

// ---- DescribeClusterTracks ----

type xmlMaintenanceTrack struct {
	MaintenanceTrackName string `xml:"MaintenanceTrackName"`
	DatabaseVersion      string `xml:"DatabaseVersion,omitempty"`
}

type xmlMaintenanceTracks struct {
	Tracks []xmlMaintenanceTrack `xml:"MaintenanceTrack,omitempty"`
}

type xmlDescribeClusterTracksResult struct {
	MaintenanceTracks xmlMaintenanceTracks `xml:"MaintenanceTracks"`
}

type describeClusterTracksResponse struct {
	XMLName xml.Name                       `xml:"DescribeClusterTracksResponse"`
	Xmlns   string                         `xml:"xmlns,attr"`
	Result  xmlDescribeClusterTracksResult `xml:"DescribeClusterTracksResult"`
}

func (h *Handler) handleDescribeClusterTracks(_ url.Values) (any, error) {
	tracks := make([]xmlMaintenanceTrack, 0, len(maintenanceTrackNames()))
	for _, name := range maintenanceTrackNames() {
		tracks = append(tracks, xmlMaintenanceTrack{MaintenanceTrackName: name, DatabaseVersion: modelVersion10})
	}

	return &describeClusterTracksResponse{
		Xmlns: redshiftXMLNS,
		Result: xmlDescribeClusterTracksResult{
			MaintenanceTracks: xmlMaintenanceTracks{Tracks: tracks},
		},
	}, nil
}

// ---- DescribeClusterVersions ----

type xmlClusterVersion struct {
	ClusterVersion              string `xml:"ClusterVersion"`
	ClusterParameterGroupFamily string `xml:"ClusterParameterGroupFamily"`
	Description                 string `xml:"Description,omitempty"`
}

type xmlClusterVersionList struct {
	Versions []xmlClusterVersion `xml:"ClusterVersion,omitempty"`
}

type xmlDescribeClusterVersionsResult struct {
	Marker          string                `xml:"Marker,omitempty"`
	ClusterVersions xmlClusterVersionList `xml:"ClusterVersions"`
}

type describeClusterVersionsResponse struct {
	XMLName xml.Name                         `xml:"DescribeClusterVersionsResponse"`
	Xmlns   string                           `xml:"xmlns,attr"`
	Result  xmlDescribeClusterVersionsResult `xml:"DescribeClusterVersionsResult"`
}

func (h *Handler) handleDescribeClusterVersions(vals url.Values) (any, error) {
	maxRecords, err := parseRedshiftMaxRecords(vals)
	if err != nil {
		return nil, err
	}

	versions := []xmlClusterVersion{
		{
			ClusterVersion:              modelVersion10,
			ClusterParameterGroupFamily: "redshift-1.0",
			Description:                 "Amazon Redshift 1.0",
		},
	}

	versions, nextMarker := paginateByMarker(versions, vals.Get("Marker"), maxRecords,
		func(v xmlClusterVersion) string { return v.ClusterVersion })

	return &describeClusterVersionsResponse{
		Xmlns: redshiftXMLNS,
		Result: xmlDescribeClusterVersionsResult{
			Marker:          nextMarker,
			ClusterVersions: xmlClusterVersionList{Versions: versions},
		},
	}, nil
}

// ---- DescribeOrderableClusterOptions ----

type xmlOrderableClusterOption struct {
	ClusterVersion string `xml:"ClusterVersion"`
	ClusterType    string `xml:"ClusterType"`
	NodeType       string `xml:"NodeType"`
}

type xmlOrderableClusterOptionList struct {
	Options []xmlOrderableClusterOption `xml:"OrderableClusterOption,omitempty"`
}

type xmlDescribeOrderableClusterOptionsResult struct {
	Marker                  string                        `xml:"Marker,omitempty"`
	OrderableClusterOptions xmlOrderableClusterOptionList `xml:"OrderableClusterOptions"`
}

type describeOrderableClusterOptionsResponse struct {
	XMLName xml.Name                                 `xml:"DescribeOrderableClusterOptionsResponse"`
	Xmlns   string                                   `xml:"xmlns,attr"`
	Result  xmlDescribeOrderableClusterOptionsResult `xml:"DescribeOrderableClusterOptionsResult"`
}

// handleDescribeOrderableClusterOptions applies the documented ClusterVersion
// filter (DescribeOrderableClusterOptionsInput: "Specify this parameter to
// show only the available offerings matching the specified version") -- this
// backend's only modeled version is modelVersion10 ("1.0"), so a
// ClusterVersion that doesn't match it returns an empty list rather than
// silently ignoring the filter.
func (h *Handler) handleDescribeOrderableClusterOptions(vals url.Values) (any, error) {
	maxRecords, err := parseRedshiftMaxRecords(vals)
	if err != nil {
		return nil, err
	}

	options := []xmlOrderableClusterOption{
		{ClusterVersion: modelVersion10, ClusterType: "multi-node", NodeType: defaultNodeType},
		{ClusterVersion: modelVersion10, ClusterType: "single-node", NodeType: defaultNodeType},
		{ClusterVersion: modelVersion10, ClusterType: "multi-node", NodeType: nodeTypeDC28xlarge},
		{ClusterVersion: modelVersion10, ClusterType: "single-node", NodeType: nodeTypeDC28xlarge},
	}

	if cv := vals.Get("ClusterVersion"); cv != "" && cv != modelVersion10 {
		options = nil
	}

	options, nextMarker := paginateByMarker(options, vals.Get("Marker"), maxRecords,
		func(o xmlOrderableClusterOption) string { return o.ClusterType + "#" + o.NodeType })

	return &describeOrderableClusterOptionsResponse{
		Xmlns: redshiftXMLNS,
		Result: xmlDescribeOrderableClusterOptionsResult{
			Marker:                  nextMarker,
			OrderableClusterOptions: xmlOrderableClusterOptionList{Options: options},
		},
	}, nil
}

// ---- DescribeStorage ----

type describeStorageResponse struct {
	XMLName                            xml.Name `xml:"DescribeStorageResponse"`
	Xmlns                              string   `xml:"xmlns,attr"`
	TotalBackupSizeInMegaBytes         float64  `xml:"DescribeStorageResult>TotalBackupSizeInMegaBytes"`
	TotalProvisionedStorageInMegaBytes float64  `xml:"DescribeStorageResult>TotalProvisionedStorageInMegaBytes"`
}

func (h *Handler) handleDescribeStorage(_ url.Values) (any, error) {
	return &describeStorageResponse{Xmlns: redshiftXMLNS}, nil
}
