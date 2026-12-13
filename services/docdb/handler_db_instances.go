package docdb

import (
	"context"
	"encoding/xml"
	"net/url"
	"strconv"
	"time"
)

func (h *Handler) handleCreateDBInstance(ctx context.Context, vals url.Values) (any, error) {
	id := vals.Get("DBInstanceIdentifier")
	clusterID := vals.Get("DBClusterIdentifier")
	instanceClass := vals.Get("DBInstanceClass")
	engine := vals.Get("Engine")
	promotionTier := 1 // AWS default
	if ptStr := vals.Get("PromotionTier"); ptStr != "" {
		promotionTier, _ = strconv.Atoi(ptStr)
	}
	tags := parseTags(vals)
	opts := &CreateDBInstanceOptions{
		CACertificateIdentifier:     vals.Get("CACertificateIdentifier"),
		PerformanceInsightsKMSKeyID: vals.Get("PerformanceInsightsKMSKeyId"),
		CopyTagsToSnapshot:          vals.Get("CopyTagsToSnapshot") == stringTrue,
		EnablePerformanceInsights:   vals.Get("EnablePerformanceInsights") == stringTrue,
	}
	inst, err := h.Backend.CreateDBInstance(ctx, id, clusterID, instanceClass, engine, promotionTier, tags, opts)
	if err != nil {
		return nil, err
	}

	return &createDBInstanceResponse{
		Xmlns:      docdbXMLNS,
		DBInstance: toXMLInstance(inst),
	}, nil
}

func (h *Handler) handleDescribeDBInstances(ctx context.Context, vals url.Values) (any, error) {
	id := vals.Get("DBInstanceIdentifier")
	instances, err := h.Backend.DescribeDBInstances(ctx, id, "")
	if err != nil {
		return nil, err
	}
	instances, err = filterDBInstances(vals, instances)
	if err != nil {
		return nil, err
	}
	members := make([]xmlDBInstance, 0, len(instances))
	for _, inst := range instances {
		cp := inst
		members = append(members, toXMLInstance(&cp))
	}

	members, nextMarker := applyDocDBMarker(members, vals.Get("Marker"), vals.Get("MaxRecords"))

	return &describeDBInstancesResponse{
		Xmlns: docdbXMLNS,
		Result: describeDBInstancesResult{
			DBInstances: xmlDBInstanceList{Members: members},
			Marker:      nextMarker,
		},
	}, nil
}

func (h *Handler) handleDeleteDBInstance(ctx context.Context, vals url.Values) (any, error) {
	id := vals.Get("DBInstanceIdentifier")
	inst, err := h.Backend.DeleteDBInstance(ctx, id)
	if err != nil {
		return nil, err
	}

	return &deleteDBInstanceResponse{
		Xmlns:      docdbXMLNS,
		DBInstance: toXMLInstance(inst),
	}, nil
}

func (h *Handler) handleModifyDBInstance(ctx context.Context, vals url.Values) (any, error) {
	id := vals.Get("DBInstanceIdentifier")
	instanceClass := vals.Get("DBInstanceClass")
	autoMinorVersionUpgrade := parseBoolParam(vals, "AutoMinorVersionUpgrade")
	preferredMaintenanceWindow := vals.Get("PreferredMaintenanceWindow")

	opts := &ModifyDBInstanceOptions{
		CACertificateIdentifier:     vals.Get("CACertificateIdentifier"),
		NewDBInstanceIdentifier:     vals.Get("NewDBInstanceIdentifier"),
		PerformanceInsightsKMSKeyID: vals.Get("PerformanceInsightsKMSKeyId"),
		CopyTagsToSnapshot:          parseBoolParam(vals, "CopyTagsToSnapshot"),
		EnablePerformanceInsights:   parseBoolParam(vals, "EnablePerformanceInsights"),
		ApplyImmediately:            vals.Get("ApplyImmediately") == stringTrue,
		CertificateRotationRestart:  vals.Get("CertificateRotationRestart") == stringTrue,
	}
	if ptStr := vals.Get("PromotionTier"); ptStr != "" {
		pt, _ := strconv.Atoi(ptStr)
		opts.PromotionTier = &pt
	}

	inst, err := h.Backend.ModifyDBInstance(
		ctx, id, instanceClass, autoMinorVersionUpgrade, preferredMaintenanceWindow, opts,
	)
	if err != nil {
		return nil, err
	}

	return &modifyDBInstanceResponse{
		Xmlns:      docdbXMLNS,
		DBInstance: toXMLInstance(inst),
	}, nil
}

func (h *Handler) handleRebootDBInstance(ctx context.Context, vals url.Values) (any, error) {
	id := vals.Get("DBInstanceIdentifier")
	inst, err := h.Backend.RebootDBInstance(ctx, id)
	if err != nil {
		return nil, err
	}

	return &rebootDBInstanceResponse{
		Xmlns:      docdbXMLNS,
		DBInstance: toXMLInstance(inst),
	}, nil
}

func (h *Handler) handleDescribeOrderableDBInstanceOptions(vals url.Values) (any, error) {
	catalog := []xmlOrderableDBInstanceOption{
		{Engine: docDBEngine, EngineVersion: defaultEngineVersion, DBInstanceClass: "db.t3.medium", Vpc: true},
		{Engine: docDBEngine, EngineVersion: defaultEngineVersion, DBInstanceClass: "db.r5.large", Vpc: true},
		{Engine: docDBEngine, EngineVersion: docDBEngineVersion5, DBInstanceClass: "db.t3.medium", Vpc: true},
		{Engine: docDBEngine, EngineVersion: docDBEngineVersion5, DBInstanceClass: "db.r5.large", Vpc: true},
	}

	engine := vals.Get("Engine")
	engineVersion := vals.Get("EngineVersion")
	instanceClass := vals.Get("DBInstanceClass")
	vpcFilter := vals.Get("Vpc")
	members := make([]xmlOrderableDBInstanceOption, 0, len(catalog))
	for _, opt := range catalog {
		if engine != "" && opt.Engine != engine {
			continue
		}
		if engineVersion != "" && opt.EngineVersion != engineVersion {
			continue
		}
		if instanceClass != "" && opt.DBInstanceClass != instanceClass {
			continue
		}
		if vpcFilter != "" && opt.Vpc != (vpcFilter == stringTrue) {
			continue
		}
		members = append(members, opt)
	}

	members, nextMarker := applyDocDBMarker(members, vals.Get("Marker"), vals.Get("MaxRecords"))

	return &describeOrderableDBInstanceOptionsResponse{
		Xmlns: docdbXMLNS,
		Result: describeOrderableDBInstanceOptionsResult{
			Marker:                     nextMarker,
			OrderableDBInstanceOptions: xmlOrderableDBInstanceOptionList{Members: members},
		},
	}, nil
}

func toXMLInstance(inst *DBInstance) xmlDBInstance {
	logTypes := make([]string, len(inst.EnabledCloudwatchLogsExports))
	copy(logTypes, inst.EnabledCloudwatchLogsExports)

	return xmlDBInstance{
		DBInstanceIdentifier:         inst.DBInstanceIdentifier,
		DBClusterIdentifier:          inst.DBClusterIdentifier,
		DBInstanceClass:              inst.DBInstanceClass,
		Engine:                       inst.Engine,
		DBInstanceStatus:             observedStatus(inst.DBInstanceStatus, inst.readyAt),
		Endpoint:                     xmlInstanceEndpoint{Address: inst.Endpoint, Port: inst.Port},
		DBInstanceArn:                inst.DBInstanceArn,
		EngineVersion:                inst.EngineVersion,
		AvailabilityZone:             inst.AvailabilityZone,
		DBSubnetGroupName:            inst.DBSubnetGroupName,
		AutoMinorVersionUpgrade:      inst.AutoMinorVersionUpgrade,
		PubliclyAccessible:           inst.PubliclyAccessible,
		StorageEncrypted:             inst.StorageEncrypted,
		PromotionTier:                inst.PromotionTier,
		PreferredMaintenanceWindow:   inst.PreferredMaintenanceWindow,
		CACertificateIdentifier:      inst.CACertificateIdentifier,
		CertificateDetails:           toXMLCertificateDetails(inst.CACertificateIdentifier),
		CopyTagsToSnapshot:           inst.CopyTagsToSnapshot,
		InstanceCreateTime:           inst.InstanceCreateTime,
		DbiResourceID:                inst.DbiResourceID,
		LatestRestorableTime:         time.Now().UTC().Format(time.RFC3339),
		PerformanceInsightsKMSKeyID:  inst.PerformanceInsightsKMSKeyID,
		PerformanceInsightsEnabled:   inst.PerformanceInsightsEnabled,
		EnabledCloudwatchLogsExports: xmlLogTypeList{Members: logTypes},
	}
}

type xmlCertificateDetails struct {
	CAIdentifier string `xml:"CAIdentifier"`
	ValidTill    string `xml:"ValidTill,omitempty"`
}

func toXMLCertificateDetails(caID string) *xmlCertificateDetails {
	if caID == "" {
		return nil
	}

	return &xmlCertificateDetails{CAIdentifier: caID, ValidTill: certificateValidTill(caID)}
}

type xmlInstanceEndpoint struct {
	Address string `xml:"Address,omitempty"`
	Port    int    `xml:"Port"`
}

type xmlDBInstance struct {
	CertificateDetails           *xmlCertificateDetails `xml:"CertificateDetails,omitempty"`
	DBInstanceIdentifier         string                 `xml:"DBInstanceIdentifier"`
	DBClusterIdentifier          string                 `xml:"DBClusterIdentifier,omitempty"`
	DBInstanceClass              string                 `xml:"DBInstanceClass"`
	Engine                       string                 `xml:"Engine"`
	DBInstanceStatus             string                 `xml:"DBInstanceStatus"`
	Endpoint                     xmlInstanceEndpoint    `xml:"Endpoint"`
	DBInstanceArn                string                 `xml:"DBInstanceArn,omitempty"`
	EngineVersion                string                 `xml:"EngineVersion,omitempty"`
	AvailabilityZone             string                 `xml:"AvailabilityZone,omitempty"`
	DBSubnetGroupName            string                 `xml:"DBSubnetGroup>DBSubnetGroupName,omitempty"`
	PreferredMaintenanceWindow   string                 `xml:"PreferredMaintenanceWindow,omitempty"`
	CACertificateIdentifier      string                 `xml:"CACertificateIdentifier,omitempty"`
	InstanceCreateTime           string                 `xml:"InstanceCreateTime,omitempty"`
	DbiResourceID                string                 `xml:"DbiResourceId,omitempty"`
	LatestRestorableTime         string                 `xml:"LatestRestorableTime,omitempty"`
	PerformanceInsightsKMSKeyID  string                 `xml:"PerformanceInsightsKMSKeyId,omitempty"`
	EnabledCloudwatchLogsExports xmlLogTypeList         `xml:"EnabledCloudwatchLogsExports"`
	StorageEncrypted             bool                   `xml:"StorageEncrypted"`
	AutoMinorVersionUpgrade      bool                   `xml:"AutoMinorVersionUpgrade"`
	PubliclyAccessible           bool                   `xml:"PubliclyAccessible"`
	CopyTagsToSnapshot           bool                   `xml:"CopyTagsToSnapshot"`
	PerformanceInsightsEnabled   bool                   `xml:"PerformanceInsightsEnabled"`
	PromotionTier                int                    `xml:"PromotionTier"`
}

type xmlDBInstanceList struct {
	Members []xmlDBInstance `xml:"DBInstance"`
}

type createDBInstanceResponse struct {
	XMLName    xml.Name      `xml:"CreateDBInstanceResponse"`
	Xmlns      string        `xml:"xmlns,attr"`
	DBInstance xmlDBInstance `xml:"CreateDBInstanceResult>DBInstance"`
}

type describeDBInstancesResult struct {
	Marker      string            `xml:"Marker,omitempty"`
	DBInstances xmlDBInstanceList `xml:"DBInstances"`
}

type describeDBInstancesResponse struct {
	XMLName xml.Name                  `xml:"DescribeDBInstancesResponse"`
	Xmlns   string                    `xml:"xmlns,attr"`
	Result  describeDBInstancesResult `xml:"DescribeDBInstancesResult"`
}

type deleteDBInstanceResponse struct {
	XMLName    xml.Name      `xml:"DeleteDBInstanceResponse"`
	Xmlns      string        `xml:"xmlns,attr"`
	DBInstance xmlDBInstance `xml:"DeleteDBInstanceResult>DBInstance"`
}

type modifyDBInstanceResponse struct {
	XMLName    xml.Name      `xml:"ModifyDBInstanceResponse"`
	Xmlns      string        `xml:"xmlns,attr"`
	DBInstance xmlDBInstance `xml:"ModifyDBInstanceResult>DBInstance"`
}

type rebootDBInstanceResponse struct {
	XMLName    xml.Name      `xml:"RebootDBInstanceResponse"`
	Xmlns      string        `xml:"xmlns,attr"`
	DBInstance xmlDBInstance `xml:"RebootDBInstanceResult>DBInstance"`
}

type xmlOrderableDBInstanceOption struct {
	Engine          string `xml:"Engine"`
	EngineVersion   string `xml:"EngineVersion"`
	DBInstanceClass string `xml:"DBInstanceClass"`
	Vpc             bool   `xml:"Vpc"`
}

type xmlOrderableDBInstanceOptionList struct {
	Members []xmlOrderableDBInstanceOption `xml:"OrderableDBInstanceOption"`
}

type describeOrderableDBInstanceOptionsResult struct {
	Marker                     string                           `xml:"Marker,omitempty"`
	OrderableDBInstanceOptions xmlOrderableDBInstanceOptionList `xml:"OrderableDBInstanceOptions"`
}

type describeOrderableDBInstanceOptionsResponse struct {
	XMLName xml.Name                                 `xml:"DescribeOrderableDBInstanceOptionsResponse"`
	Xmlns   string                                   `xml:"xmlns,attr"`
	Result  describeOrderableDBInstanceOptionsResult `xml:"DescribeOrderableDBInstanceOptionsResult"`
}
