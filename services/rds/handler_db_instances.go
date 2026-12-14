package rds

import (
	"cmp"
	"encoding/xml"
	"fmt"
	"net/url"
	"strconv"
	"time"

	svcTags "github.com/blackbirdworks/gopherstack/pkgs/tags"
)

// parseDBInstanceIntParams parses numeric form parameters for CreateDBInstance/ModifyDBInstance.
func parseDBInstanceIntParams(
	vals url.Values,
) (int, int, int, int, int, error) {
	var allocatedStorage, iops, storageThroughput, monitoringInterval int
	backupRetention := 1

	if raw := vals.Get("AllocatedStorage"); raw != "" {
		v, e := strconv.Atoi(raw)
		if e != nil {
			return 0, 0, 0, 0, 0, fmt.Errorf("%w: invalid AllocatedStorage %q", ErrInvalidParameter, raw)
		}
		allocatedStorage = v
	}

	if raw := vals.Get("BackupRetentionPeriod"); raw != "" {
		v, e := strconv.Atoi(raw)
		if e != nil {
			return 0, 0, 0, 0, 0, fmt.Errorf("%w: invalid BackupRetentionPeriod %q", ErrInvalidParameter, raw)
		}

		backupRetention = v
	}

	if raw := vals.Get("Iops"); raw != "" {
		if v, e := strconv.Atoi(raw); e == nil {
			iops = v
		}
	}

	if raw := vals.Get("StorageThroughput"); raw != "" {
		if v, e := strconv.Atoi(raw); e == nil {
			storageThroughput = v
		}
	}

	if raw := vals.Get("MonitoringInterval"); raw != "" {
		v, e := strconv.Atoi(raw)
		if e != nil {
			return 0, 0, 0, 0, 0, fmt.Errorf("%w: invalid MonitoringInterval %q", ErrInvalidParameter, raw)
		}

		if !validMonitoringInterval(v) {
			return 0, 0, 0, 0, 0, fmt.Errorf(
				"%w: MonitoringInterval must be one of 0, 1, 5, 10, 15, 30, 60; got %d",
				ErrInvalidParameter, v,
			)
		}

		monitoringInterval = v
	}

	return allocatedStorage, backupRetention, iops, storageThroughput, monitoringInterval, nil
}

func (h *Handler) handleCreateDBInstance(vals url.Values) (any, error) {
	id := vals.Get("DBInstanceIdentifier")
	engine := vals.Get("Engine")
	instanceClass := vals.Get("DBInstanceClass")
	dbName := vals.Get("DBName")
	masterUser := vals.Get("MasterUsername")
	paramGroupName := vals.Get("DBParameterGroupName")

	allocatedStorage, backupRetention, iops, storageThroughput, monitoringInterval, err := parseDBInstanceIntParams(
		vals,
	)
	if err != nil {
		return nil, err
	}

	if backupRetention < 0 || backupRetention > 35 {
		return nil, fmt.Errorf(
			"%w: BackupRetentionPeriod must be between 0 and 35; got %d",
			ErrInvalidParameter, backupRetention,
		)
	}

	// AWS bounds AllocatedStorage to 20–65536 GiB for general-purpose engines.
	// A zero value means the field was omitted (the engine default applies).
	if allocatedStorage != 0 && (allocatedStorage < minAllocatedStorage || allocatedStorage > maxAllocatedStorage) {
		return nil, fmt.Errorf(
			"%w: AllocatedStorage must be between %d and %d; got %d",
			ErrInvalidParameter, minAllocatedStorage, maxAllocatedStorage, allocatedStorage,
		)
	}

	if err = validateMasterPassword(engine, vals.Get("MasterUserPassword")); err != nil {
		return nil, err
	}

	vpcSGIds := parseMultiValueParam(vals, "VpcSecurityGroupIds.VpcSecurityGroupId")
	dbSGNames := parseMultiValueParam(vals, "DBSecurityGroups.DBSecurityGroupName")
	logExports := parseMultiValueParam(vals, "EnableCloudwatchLogsExports.member")

	opts := DBInstanceOptions{
		PinnedDbiResourceID:                pinnedDbiResourceID(vals),
		MasterSecretRequest:                parseMasterSecretRequest(vals),
		MasterUserPassword:                 vals.Get("MasterUserPassword"),
		EngineVersion:                      vals.Get("EngineVersion"),
		StorageType:                        vals.Get("StorageType"),
		AvailabilityZone:                   vals.Get("AvailabilityZone"),
		OptionGroupName:                    vals.Get("OptionGroupName"),
		LicenseModel:                       vals.Get("LicenseModel"),
		MonitoringRoleArn:                  vals.Get("MonitoringRoleArn"),
		PreferredMaintenanceWindow:         vals.Get("PreferredMaintenanceWindow"),
		PreferredBackupWindow:              vals.Get("PreferredBackupWindow"),
		KmsKeyID:                           vals.Get("KmsKeyId"),
		DBClusterIdentifier:                vals.Get("DBClusterIdentifier"),
		DBSubnetGroupName:                  vals.Get("DBSubnetGroupName"),
		BackupRetentionPeriod:              backupRetention,
		Iops:                               iops,
		StorageThroughput:                  storageThroughput,
		MonitoringInterval:                 monitoringInterval,
		MultiAZ:                            vals.Get("MultiAZ") == formTrue,
		StorageEncrypted:                   vals.Get("StorageEncrypted") == formTrue,
		IAMDatabaseAuthenticationEnabled:   vals.Get("EnableIAMDatabaseAuthentication") == formTrue,
		DeletionProtection:                 vals.Get("DeletionProtection") == formTrue,
		CopyTagsToSnapshot:                 vals.Get("CopyTagsToSnapshot") == formTrue,
		PubliclyAccessible:                 vals.Get("PubliclyAccessible") == formTrue,
		PerformanceInsightsEnabled:         vals.Get("EnablePerformanceInsights") == formTrue,
		StorageOptimized:                   vals.Get("StorageOptimized") == formTrue,
		OptimizedWrites:                    vals.Get("EnableOptimizedWrites") == formTrue,
		EngineLifecycleSupport:             vals.Get("EngineLifecycleSupport"),
		VpcSecurityGroupIDs:                vpcSGIds,
		DBSecurityGroupNames:               dbSGNames,
		EnabledCloudwatchLogsExports:       logExports,
		AutoMinorVersionUpgrade:            vals.Get("AutoMinorVersionUpgrade") == formTrue,
		BackupTarget:                       vals.Get("BackupTarget"),
		MultiTenant:                        vals.Get("MultiTenant") == formTrue,
		PromotionTier:                      atoiOrZero(vals.Get("PromotionTier")),
		PerformanceInsightsKMSKeyID:        vals.Get("PerformanceInsightsKMSKeyId"),
		PerformanceInsightsRetentionPeriod: atoiOrZero(vals.Get("PerformanceInsightsRetentionPeriod")),
		NetworkType:                        vals.Get("NetworkType"),
		MaxAllocatedStorage:                atoiOrZero(vals.Get("MaxAllocatedStorage")),
	}

	inst, err := h.Backend.CreateDBInstance(
		id,
		engine,
		instanceClass,
		dbName,
		masterUser,
		paramGroupName,
		allocatedStorage,
		opts,
	)
	if err != nil {
		return nil, err
	}

	h.applyCreateTags(vals, inst.DBInstanceArn)

	return &createDBInstanceResponse{
		Xmlns:      rdsXMLNS,
		DBInstance: toXMLInstance(inst, h.Backend.InstanceAssociatedRoles(inst.DBInstanceIdentifier)),
	}, nil
}

func (h *Handler) handleDeleteDBInstance(vals url.Values) (any, error) {
	id := vals.Get("DBInstanceIdentifier")
	skipFinalSnapshot := vals.Get("SkipFinalSnapshot") == formTrue
	finalSnapshotID := vals.Get("FinalDBSnapshotIdentifier")
	deleteAutomatedBackups := deleteAutomatedBackupsParam(vals)

	inst, err := h.Backend.DeleteDBInstanceWithOptions(id, skipFinalSnapshot, finalSnapshotID, deleteAutomatedBackups)
	if err != nil {
		return nil, err
	}

	return &deleteDBInstanceResponse{
		Xmlns:      rdsXMLNS,
		DBInstance: toXMLInstance(inst, h.Backend.InstanceAssociatedRoles(inst.DBInstanceIdentifier)),
	}, nil
}

// parseDescribeFilters parses the AWS query-protocol "Filters.Filter.N.Name" /
// "Filters.Filter.N.Values.Value.M" parameters into a filter-name -> values
// map. Confirmed against rds@v1.124.1 serializers.go:11730,
// awsAwsquery_serializeDocumentFilterValueList's array element name "Value",
// not the generic "member" -- a real client's Filters never appear on the
// wire as "Filters.Filter.N.Values.member.M".
func parseDescribeFilters(vals url.Values) map[string][]string {
	filters := make(map[string][]string)
	for i := 1; ; i++ {
		name := vals.Get(fmt.Sprintf("Filters.Filter.%d.Name", i))
		if name == "" {
			return filters
		}
		var values []string
		for j := 1; ; j++ {
			v := vals.Get(fmt.Sprintf("Filters.Filter.%d.Values.Value.%d", i, j))
			if v == "" {
				break
			}
			values = append(values, v)
		}
		filters[name] = values
	}
}

func (h *Handler) handleDescribeDBInstances(vals url.Values) (any, error) {
	id := vals.Get("DBInstanceIdentifier")
	instances, err := h.Backend.DescribeDBInstances(id)
	if err != nil {
		return nil, err
	}
	instances, err = applyDBInstanceFilters(vals, instances)
	if err != nil {
		return nil, err
	}
	members, marker, err := paginateDescribe(vals, instances, func(a, b DBInstance) bool {
		return a.DBInstanceIdentifier < b.DBInstanceIdentifier
	}, func(item DBInstance) xmlDBInstance {
		cp := item

		return toXMLInstance(&cp, h.Backend.InstanceAssociatedRoles(cp.DBInstanceIdentifier))
	})
	if err != nil {
		return nil, err
	}

	return &describeDBInstancesResponse{
		Xmlns:       rdsXMLNS,
		DBInstances: xmlDBInstanceList{Members: members},
		Marker:      marker,
	}, nil
}

func (h *Handler) handleModifyDBInstance(vals url.Values) (any, error) {
	id := vals.Get("DBInstanceIdentifier")
	instanceClass := vals.Get("DBInstanceClass")

	allocatedStorage, backupRetention, iops, storageThroughput, monitoringInterval, err := parseDBInstanceIntParams(
		vals,
	)
	if err != nil {
		return nil, err
	}
	// Modify uses -1 as sentinel for "not provided"
	if vals.Get("BackupRetentionPeriod") == "" {
		backupRetention = -1
	}
	if vals.Get("MonitoringInterval") == "" {
		monitoringInterval = -1
	}

	if backupRetention >= 0 && backupRetention > 35 {
		return nil, fmt.Errorf(
			"%w: BackupRetentionPeriod must be between 0 and 35; got %d",
			ErrInvalidParameter, backupRetention,
		)
	}

	vpcSGIds := parseMultiValueParam(vals, "VpcSecurityGroupIds.VpcSecurityGroupId")
	logExports := parseMultiValueParam(vals, "CloudwatchLogsExportConfiguration.EnableLogTypes.member")

	promotionTier := 0
	if v, perr := strconv.Atoi(vals.Get("PromotionTier")); perr == nil {
		promotionTier = v
	}
	piRetention := 0
	if v, perr := strconv.Atoi(vals.Get("PerformanceInsightsRetentionPeriod")); perr == nil {
		piRetention = v
	}
	port := 0
	if v, perr := strconv.Atoi(vals.Get("DBPortNumber")); perr == nil {
		port = v
	}
	resumeMinutes, perr := parseResumeAutomationMinutes(vals)
	if perr != nil {
		return nil, perr
	}

	opts := DBInstanceOptions{
		MasterSecretRequest:                parseMasterSecretRequest(vals),
		AutomationMode:                     vals.Get("AutomationMode"),
		ResumeFullAutomationModeMinutes:    resumeMinutes,
		ResumeFullAutomationModeMinutesSet: vals.Get("ResumeFullAutomationModeMinutes") != "",
		MasterUserPassword:                 vals.Get("MasterUserPassword"),
		EngineVersion:                      vals.Get("EngineVersion"),
		StorageType:                        vals.Get("StorageType"),
		OptionGroupName:                    vals.Get("OptionGroupName"),
		LicenseModel:                       vals.Get("LicenseModel"),
		MonitoringRoleArn:                  vals.Get("MonitoringRoleArn"),
		PreferredMaintenanceWindow:         vals.Get("PreferredMaintenanceWindow"),
		PreferredBackupWindow:              vals.Get("PreferredBackupWindow"),
		DBParameterGroupName:               vals.Get("DBParameterGroupName"),
		BackupRetentionPeriod:              backupRetention,
		Iops:                               iops,
		StorageThroughput:                  storageThroughput,
		MonitoringInterval:                 monitoringInterval,
		MultiAZ:                            vals.Get("MultiAZ") == formTrue,
		MultiAZSet:                         vals.Get("MultiAZ") != "",
		IAMDatabaseAuthenticationEnabled:   vals.Get("EnableIAMDatabaseAuthentication") == formTrue,
		IAMDatabaseAuthSet:                 vals.Get("EnableIAMDatabaseAuthentication") != "",
		DeletionProtection:                 vals.Get("DeletionProtection") == formTrue,
		DeletionProtectionSet:              vals.Get("DeletionProtection") != "",
		CopyTagsToSnapshot:                 vals.Get("CopyTagsToSnapshot") == formTrue,
		AllowMajorVersionUpgrade:           vals.Get("AllowMajorVersionUpgrade") == formTrue,
		ApplyImmediately:                   vals.Get("ApplyImmediately") == formTrue,
		PubliclyAccessible:                 vals.Get("PubliclyAccessible") == formTrue,
		PerformanceInsightsEnabled:         vals.Get("EnablePerformanceInsights") == formTrue,
		StorageOptimized:                   vals.Get("StorageOptimized") == formTrue,
		OptimizedWrites:                    vals.Get("EnableOptimizedWrites") == formTrue,
		EngineLifecycleSupport:             vals.Get("EngineLifecycleSupport"),
		VpcSecurityGroupIDs:                vpcSGIds,
		EnabledCloudwatchLogsExports:       logExports,
		ReplicaMode:                        vals.Get("ReplicaMode"),
		UseDefaultProcessorFeatures:        vals.Get("UseDefaultProcessorFeatures") == formTrue,
		PromotionTier:                      promotionTier,
		PerformanceInsightsKMSKeyID:        vals.Get("PerformanceInsightsKMSKeyId"),
		PerformanceInsightsRetentionPeriod: piRetention,
		DBPortNumber:                       port,
		DBSubnetGroupName:                  vals.Get("DBSubnetGroupName"),
		NetworkType:                        vals.Get("NetworkType"),
		MaxAllocatedStorage:                atoiOrZero(vals.Get("MaxAllocatedStorage")),
	}

	inst, err := h.Backend.ModifyDBInstance(id, instanceClass, allocatedStorage, opts)
	if err != nil {
		return nil, err
	}

	return &modifyDBInstanceResponse{
		Xmlns:      rdsXMLNS,
		DBInstance: toXMLInstance(inst, h.Backend.InstanceAssociatedRoles(inst.DBInstanceIdentifier)),
	}, nil
}

func parseResumeAutomationMinutes(vals url.Values) (int, error) {
	raw := vals.Get("ResumeFullAutomationModeMinutes")
	if raw == "" {
		return 0, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%w: invalid ResumeFullAutomationModeMinutes %q", ErrInvalidParameter, raw)
	}

	return v, nil
}

func toXMLInstance(inst *DBInstance, roles []DBInstanceRole) xmlDBInstance {
	var instanceCreateTime string
	if !inst.InstanceCreateTime.IsZero() {
		instanceCreateTime = inst.InstanceCreateTime.UTC().Format(time.RFC3339)
	}
	result := xmlDBInstance{
		DBInstanceIdentifier:               inst.DBInstanceIdentifier,
		DBInstanceArn:                      inst.DBInstanceArn,
		DbiResourceID:                      inst.DbiResourceID,
		DBInstanceClass:                    inst.DBInstanceClass,
		DBClusterIdentifier:                inst.DBClusterIdentifier,
		Engine:                             inst.Engine,
		EngineVersion:                      inst.EngineVersion,
		DBInstanceStatus:                   inst.DBInstanceStatus,
		MasterUsername:                     inst.MasterUsername,
		DBName:                             inst.DBName,
		Endpoint:                           instanceEndpoint(inst),
		AllocatedStorage:                   inst.AllocatedStorage,
		Iops:                               inst.Iops,
		StorageThroughput:                  inst.StorageThroughput,
		VpcID:                              inst.VpcID,
		DBSubnetGroupName:                  inst.DBSubnetGroupName,
		ReplicaSourceDBInstanceIdentifier:  inst.ReplicaSourceDBInstanceIdentifier,
		ReplicaSourceDBClusterIdentifier:   inst.ReplicaSourceDBClusterIdentifier,
		StorageType:                        inst.StorageType,
		StorageEncrypted:                   inst.StorageEncrypted,
		MultiAZ:                            inst.MultiAZ,
		AvailabilityZone:                   inst.AvailabilityZone,
		BackupRetentionPeriod:              inst.BackupRetentionPeriod,
		IAMDatabaseAuthenticationEnabled:   inst.IAMDatabaseAuthenticationEnabled,
		DeletionProtection:                 inst.DeletionProtection,
		LicenseModel:                       inst.LicenseModel,
		MonitoringInterval:                 inst.MonitoringInterval,
		MonitoringRoleArn:                  inst.MonitoringRoleArn,
		EnhancedMonitoringResourceArn:      inst.EnhancedMonitoringResourceArn,
		PreferredMaintenanceWindow:         inst.PreferredMaintenanceWindow,
		PreferredBackupWindow:              inst.PreferredBackupWindow,
		KmsKeyID:                           inst.KmsKeyID,
		CopyTagsToSnapshot:                 inst.CopyTagsToSnapshot,
		PubliclyAccessible:                 inst.PubliclyAccessible,
		PerformanceInsightsEnabled:         inst.PerformanceInsightsEnabled,
		EngineLifecycleSupport:             inst.EngineLifecycleSupport,
		InstanceCreateTime:                 instanceCreateTime,
		LatestRestorableTime:               formatOptionalTime(inst.LatestRestorableTime),
		AutoMinorVersionUpgrade:            inst.AutoMinorVersionUpgrade,
		BackupTarget:                       inst.BackupTarget,
		MultiTenant:                        inst.MultiTenant,
		PromotionTier:                      inst.PromotionTier,
		ReplicaMode:                        inst.ReplicaMode,
		PerformanceInsightsKMSKeyID:        inst.PerformanceInsightsKMSKeyID,
		PerformanceInsightsRetentionPeriod: inst.PerformanceInsightsRetentionPeriod,
	}

	applyXMLInstanceGroups(inst, &result)
	result.NetworkType, result.MaxAllocatedStorage = inst.NetworkType, inst.MaxAllocatedStorage

	if len(inst.VpcSecurityGroups) > 0 {
		members := make([]xmlVpcSecurityGroupMembership, 0, len(inst.VpcSecurityGroups))
		for _, sg := range inst.VpcSecurityGroups {
			members = append(members, xmlVpcSecurityGroupMembership(sg))
		}

		result.VpcSecurityGroups = &xmlVpcSecurityGroupList{Members: members}
	}

	if len(inst.DBSecurityGroups) > 0 {
		members := make([]xmlDBSecGroupMembership, 0, len(inst.DBSecurityGroups))
		for _, sg := range inst.DBSecurityGroups {
			members = append(members, xmlDBSecGroupMembership(sg))
		}

		result.DBSecurityGroups = &xmlDBSecGroupList{Members: members}
	}

	if len(inst.ReadReplicaIdentifiers) > 0 {
		members := make([]xmlReadReplicaIdentifier, 0, len(inst.ReadReplicaIdentifiers))
		for _, rid := range inst.ReadReplicaIdentifiers {
			members = append(members, xmlReadReplicaIdentifier{Value: rid})
		}

		result.ReadReplicaDBInstanceIdentifiers = &xmlReadReplicaIdentifierList{Members: members}
	}

	if len(inst.EnabledCloudwatchLogsExports) > 0 {
		members := make([]xmlLogTypeMember, 0, len(inst.EnabledCloudwatchLogsExports))
		for _, lt := range inst.EnabledCloudwatchLogsExports {
			members = append(members, xmlLogTypeMember{Value: lt})
		}

		result.EnabledCloudwatchLogsExports = &xmlLogTypeList{Members: members}
	}

	result.AssociatedRoles = xmlDBInstanceRolesOrNil(roles)
	result.MasterUserSecret = inst.MasterSecret.toXML()
	result.AutomationMode = inst.AutomationMode
	if !inst.ResumeFullAutomationModeTime.IsZero() {
		result.ResumeFullAutomationModeTime = inst.ResumeFullAutomationModeTime.UTC().Format(time.RFC3339)
	}

	return result
}

// applyXMLInstanceGroups fills the pending-modified-values, DB parameter
// group, and option group membership fields of result from inst. Split out
// of toXMLInstance to keep that function under the funlen limit.
func applyXMLInstanceGroups(inst *DBInstance, result *xmlDBInstance) {
	result.StatusInfos = xmlStatusInfos(inst.StatusInfos)

	if inst.DBInstanceStatus == instanceStatusModifying {
		if pv := inst.PendingModifiedValues; pv != nil {
			xpv := &xmlPendingModifiedValues{
				DBInstanceClass:  pv.DBInstanceClass,
				EngineVersion:    pv.EngineVersion,
				AllocatedStorage: pv.AllocatedStorage,
				Iops:             pv.Iops,
			}
			if pv.MultiAZChange != nil {
				xpv.MultiAZ = *pv.MultiAZChange
			}
			result.PendingModifiedValues = xpv
		} else {
			result.PendingModifiedValues = &xmlPendingModifiedValues{}
		}
	}

	if inst.DBParameterGroupName != "" {
		result.DBParameterGroups = &xmlDBParamGroupsWrapper{
			Members: []xmlDBParamGroupStatus{
				{
					DBParameterGroupName: inst.DBParameterGroupName,
					ParameterApplyStatus: cmp.Or(inst.ParameterApplyStatus, dbParameterApplyStatusInSync),
				},
			},
		}
	}

	if inst.OptionGroupName != "" {
		result.OptionGroupMemberships = &xmlOptionGroupMembershipList{
			Members: []xmlOptionGroupMembership{
				{OptionGroupName: inst.OptionGroupName, Status: optionGroupMembershipStatusInSync},
			},
		}
	}
}

// xmlDBParamGroupStatus mirrors types.DBParameterGroupStatus
// (rds@v1.124.1 types/types.go:2703). Confirmed against
// awsAwsquery_deserializeDocumentDBParameterGroupStatusList
// (deserializers.go:37336): the list element name is "DBParameterGroup", not
// "DBParameterGroupStatus" -- a prior shape wrapped a single struct under the
// wrong element name, so a real client's DBParameterGroups was always empty.
type xmlDBParamGroupStatus struct {
	DBParameterGroupName string `xml:"DBParameterGroupName,omitempty"`
	ParameterApplyStatus string `xml:"ParameterApplyStatus,omitempty"`
}

// optionGroupMembershipStatusInSync is the status AWS reports for an option
// group membership applied statically (no pending change), matching this
// backend's always-apply-immediately option group model.
const optionGroupMembershipStatusInSync = "in-sync"

// dbParameterApplyStatusInSync is the status AWS reports for a DB parameter
// group applied statically (no pending change), matching this backend's
// always-apply-immediately parameter group model.
const dbParameterApplyStatusInSync = "in-sync"

// dbParameterApplyStatusPendingReboot is reported until the instance reboots after a parameter-group change.
const dbParameterApplyStatusPendingReboot = "pending-reboot"

type xmlOptionGroupMembership struct {
	OptionGroupName string `xml:"OptionGroupName"`
	Status          string `xml:"Status"`
}

type xmlOptionGroupMembershipList struct {
	Members []xmlOptionGroupMembership `xml:"OptionGroupMembership"`
}

type xmlDBParamGroupsWrapper struct {
	Members []xmlDBParamGroupStatus `xml:"DBParameterGroup"`
}

type xmlVpcSecurityGroupMembership struct {
	VpcSecurityGroupID string `xml:"VpcSecurityGroupId"`
	Status             string `xml:"Status"`
}

type xmlVpcSecurityGroupList struct {
	Members []xmlVpcSecurityGroupMembership `xml:"VpcSecurityGroupMembership"`
}

// xmlDBSecGroupMembership mirrors types.DBSecurityGroupMembership
// (rds@v1.124.1 types/types.go:3132); confirmed against
// awsAwsquery_deserializeDocumentDBSecurityGroupMembershipList
// (deserializers.go), the list element name is "DBSecurityGroup".
type xmlDBSecGroupMembership struct {
	DBSecurityGroupName string `xml:"DBSecurityGroupName"`
	Status              string `xml:"Status"`
}

type xmlDBSecGroupList struct {
	Members []xmlDBSecGroupMembership `xml:"DBSecurityGroup"`
}

type xmlReadReplicaIdentifier struct {
	Value string `xml:",chardata"`
}

type xmlReadReplicaIdentifierList struct {
	Members []xmlReadReplicaIdentifier `xml:"ReadReplicaDBInstanceIdentifier"`
}

type xmlLogTypeMember struct {
	Value string `xml:",chardata"`
}

type xmlLogTypeList struct {
	Members []xmlLogTypeMember `xml:"member"`
}

type xmlPendingModifiedValues struct {
	DBInstanceClass  string `xml:"DBInstanceClass,omitempty"`
	EngineVersion    string `xml:"EngineVersion,omitempty"`
	AllocatedStorage int    `xml:"AllocatedStorage,omitempty"`
	Iops             int    `xml:"Iops,omitempty"`
	MultiAZ          bool   `xml:"MultiAZ,omitempty"`
}

// xmlDBInstanceRole is the wire shape of types.DBInstanceRole (rds@v1.124.1
// types.go:2600). The field names and the AssociatedRoles>DBInstanceRole
// nesting are confirmed against awsAwsquery_deserializeDocumentDBInstanceRole
// and awsAwsquery_deserializeDocumentDBInstanceRoles in deserializers.go.
type xmlDBInstanceRole struct {
	RoleArn     string `xml:"RoleArn"`
	FeatureName string `xml:"FeatureName,omitempty"`
	Status      string `xml:"Status"`
}

type xmlDBInstanceRoleList struct {
	Members []xmlDBInstanceRole `xml:"DBInstanceRole"`
}

// xmlDBInstanceRolesOrNil maps roles to their wire shape, or nil if empty.
func xmlDBInstanceRolesOrNil(roles []DBInstanceRole) *xmlDBInstanceRoleList {
	if len(roles) == 0 {
		return nil
	}

	members := make([]xmlDBInstanceRole, 0, len(roles))
	for _, r := range roles {
		members = append(members, xmlDBInstanceRole(r))
	}

	return &xmlDBInstanceRoleList{Members: members}
}

type xmlDBInstance struct {
	Endpoint                         *xmlEndpoint                  `xml:"Endpoint,omitempty"`
	DBParameterGroups                *xmlDBParamGroupsWrapper      `xml:"DBParameterGroups,omitempty"`
	VpcSecurityGroups                *xmlVpcSecurityGroupList      `xml:"VpcSecurityGroups,omitempty"`
	DBSecurityGroups                 *xmlDBSecGroupList            `xml:"DBSecurityGroups,omitempty"`
	ReadReplicaDBInstanceIdentifiers *xmlReadReplicaIdentifierList `xml:"ReadReplicaDBInstanceIdentifiers,omitempty"`
	StatusInfos                      *xmlStatusInfoList            `xml:"StatusInfos,omitempty"`
	EnabledCloudwatchLogsExports     *xmlLogTypeList               `xml:"EnabledCloudwatchLogsExports,omitempty"`
	PendingModifiedValues            *xmlPendingModifiedValues     `xml:"PendingModifiedValues,omitempty"`
	OptionGroupMemberships           *xmlOptionGroupMembershipList `xml:"OptionGroupMemberships,omitempty"`
	AssociatedRoles                  *xmlDBInstanceRoleList        `xml:"AssociatedRoles,omitempty"`
	MasterUserSecret                 *xmlMasterUserSecret          `xml:"MasterUserSecret,omitempty"`
	ResumeFullAutomationModeTime     string                        `xml:"ResumeFullAutomationModeTime,omitempty"`
	AutomationMode                   string                        `xml:"AutomationMode,omitempty"`

	LicenseModel                      string `xml:"LicenseModel,omitempty"`
	PreferredBackupWindow             string `xml:"PreferredBackupWindow,omitempty"`
	DBInstanceClass                   string `xml:"DBInstanceClass"`
	DBClusterIdentifier               string `xml:"DBClusterIdentifier,omitempty"`
	Engine                            string `xml:"Engine"`
	EngineVersion                     string `xml:"EngineVersion,omitempty"`
	DBInstanceStatus                  string `xml:"DBInstanceStatus"`
	MasterUsername                    string `xml:"MasterUsername"`
	DBName                            string `xml:"DBName,omitempty"`
	VpcID                             string `xml:"DBSubnetGroup>VpcId,omitempty"`
	DBSubnetGroupName                 string `xml:"DBSubnetGroup>DBSubnetGroupName,omitempty"`
	NetworkType                       string `xml:"NetworkType,omitempty"`
	ReplicaSourceDBInstanceIdentifier string `xml:"ReadReplicaSourceDBInstanceIdentifier,omitempty"`
	ReplicaSourceDBClusterIdentifier  string `xml:"ReadReplicaSourceDBClusterIdentifier,omitempty"`
	StorageType                       string `xml:"StorageType,omitempty"`
	AvailabilityZone                  string `xml:"AvailabilityZone,omitempty"`
	DBInstanceIdentifier              string `xml:"DBInstanceIdentifier"`
	MonitoringRoleArn                 string `xml:"MonitoringRoleArn,omitempty"`
	EnhancedMonitoringResourceArn     string `xml:"EnhancedMonitoringResourceArn,omitempty"`
	PreferredMaintenanceWindow        string `xml:"PreferredMaintenanceWindow,omitempty"`
	DbiResourceID                     string `xml:"DbiResourceId,omitempty"`
	DBInstanceArn                     string `xml:"DBInstanceArn,omitempty"`
	KmsKeyID                          string `xml:"KmsKeyId,omitempty"`
	InstanceCreateTime                string `xml:"InstanceCreateTime,omitempty"`
	LatestRestorableTime              string `xml:"LatestRestorableTime,omitempty"`
	EngineLifecycleSupport            string `xml:"EngineLifecycleSupport,omitempty"`
	BackupTarget                      string `xml:"BackupTarget,omitempty"`
	ReplicaMode                       string `xml:"ReplicaMode,omitempty"`
	PerformanceInsightsKMSKeyID       string `xml:"PerformanceInsightsKMSKeyId,omitempty"`

	AllocatedStorage                   int `xml:"AllocatedStorage"`
	Iops                               int `xml:"Iops,omitempty"`
	MaxAllocatedStorage                int `xml:"MaxAllocatedStorage,omitempty"`
	StorageThroughput                  int `xml:"StorageThroughput,omitempty"`
	BackupRetentionPeriod              int `xml:"BackupRetentionPeriod"`
	MonitoringInterval                 int `xml:"MonitoringInterval,omitempty"`
	PromotionTier                      int `xml:"PromotionTier,omitempty"`
	PerformanceInsightsRetentionPeriod int `xml:"PerformanceInsightsRetentionPeriod,omitempty"`

	StorageEncrypted                 bool `xml:"StorageEncrypted"`
	IAMDatabaseAuthenticationEnabled bool `xml:"IAMDatabaseAuthenticationEnabled,omitempty"`
	DeletionProtection               bool `xml:"DeletionProtection,omitempty"`
	CopyTagsToSnapshot               bool `xml:"CopyTagsToSnapshot,omitempty"`
	PubliclyAccessible               bool `xml:"PubliclyAccessible,omitempty"`
	PerformanceInsightsEnabled       bool `xml:"PerformanceInsightsEnabled,omitempty"`
	MultiAZ                          bool `xml:"MultiAZ"`
	AutoMinorVersionUpgrade          bool `xml:"AutoMinorVersionUpgrade,omitempty"`
	MultiTenant                      bool `xml:"MultiTenant,omitempty"`
}

type xmlStatusInfo struct {
	StatusType string `xml:"StatusType"`
	Status     string `xml:"Status"`
	Message    string `xml:"Message,omitempty"`
	Normal     bool   `xml:"Normal"`
}

type xmlStatusInfoList struct {
	Members []xmlStatusInfo `xml:"DBInstanceStatusInfo"`
}

func xmlStatusInfos(infos []DBInstanceStatusInfo) *xmlStatusInfoList {
	if len(infos) == 0 {
		return nil
	}

	members := make([]xmlStatusInfo, 0, len(infos))
	for _, si := range infos {
		members = append(members, xmlStatusInfo(si))
	}

	return &xmlStatusInfoList{Members: members}
}

type xmlEndpoint struct {
	Address string `xml:"Address"`
	Port    int    `xml:"Port"`
}

// instanceEndpoint returns the Endpoint element, or nil while the instance has no address.
func instanceEndpoint(inst *DBInstance) *xmlEndpoint {
	if inst.Endpoint == "" {
		return nil
	}

	return &xmlEndpoint{Address: inst.Endpoint, Port: inst.Port}
}

type xmlDBInstanceList struct {
	Members []xmlDBInstance `xml:"DBInstance"`
}

type createDBInstanceResponse struct {
	XMLName    xml.Name      `xml:"CreateDBInstanceResponse"`
	Xmlns      string        `xml:"xmlns,attr"`
	DBInstance xmlDBInstance `xml:"CreateDBInstanceResult>DBInstance"`
}

type deleteDBInstanceResponse struct {
	XMLName    xml.Name      `xml:"DeleteDBInstanceResponse"`
	Xmlns      string        `xml:"xmlns,attr"`
	DBInstance xmlDBInstance `xml:"DeleteDBInstanceResult>DBInstance"`
}

type describeDBInstancesResponse struct {
	XMLName     xml.Name          `xml:"DescribeDBInstancesResponse"`
	Xmlns       string            `xml:"xmlns,attr"`
	Marker      string            `xml:"DescribeDBInstancesResult>Marker,omitempty"`
	DBInstances xmlDBInstanceList `xml:"DescribeDBInstancesResult>DBInstances"`
}

type modifyDBInstanceResponse struct {
	XMLName    xml.Name      `xml:"ModifyDBInstanceResponse"`
	Xmlns      string        `xml:"xmlns,attr"`
	DBInstance xmlDBInstance `xml:"ModifyDBInstanceResult>DBInstance"`
}

func (h *Handler) handleCreateDBInstanceReadReplica(vals url.Values) (any, error) {
	id := vals.Get("DBInstanceIdentifier")
	sourceID := vals.Get("SourceDBInstanceIdentifier")
	sourceRegion := vals.Get("SourceRegion")
	paramGroupName := vals.Get("DBParameterGroupName")
	optionGroupName := vals.Get("OptionGroupName")

	piRetention := 0
	if v, err := strconv.Atoi(vals.Get("PerformanceInsightsRetentionPeriod")); err == nil {
		piRetention = v
	}

	replicaOpts := DBInstanceOptions{
		SourceDBClusterIdentifier:          vals.Get("SourceDBClusterIdentifier"),
		VpcSecurityGroupIDs:                parseMultiValueParam(vals, "VpcSecurityGroupIds.VpcSecurityGroupId"),
		AutoMinorVersionUpgrade:            vals.Get("AutoMinorVersionUpgrade") == formTrue,
		IAMDatabaseAuthenticationEnabled:   vals.Get("EnableIAMDatabaseAuthentication") == formTrue,
		ReplicaMode:                        vals.Get("ReplicaMode"),
		UseDefaultProcessorFeatures:        vals.Get("UseDefaultProcessorFeatures") == formTrue,
		PerformanceInsightsKMSKeyID:        vals.Get("PerformanceInsightsKMSKeyId"),
		PerformanceInsightsRetentionPeriod: piRetention,
		DBInstanceClass:                    vals.Get("DBInstanceClass"),
		DBSubnetGroupName:                  vals.Get("DBSubnetGroupName"),
		StorageType:                        vals.Get("StorageType"),
		KmsKeyID:                           vals.Get("KmsKeyId"),
		MonitoringRoleArn:                  vals.Get("MonitoringRoleArn"),
		AvailabilityZone:                   vals.Get("AvailabilityZone"),
		NetworkType:                        vals.Get("NetworkType"),
		EnabledCloudwatchLogsExports:       parseMultiValueParam(vals, "EnableCloudwatchLogsExports.member"),
		Iops:                               atoiOrZero(vals.Get("Iops")),
		StorageThroughput:                  atoiOrZero(vals.Get("StorageThroughput")),
		MonitoringInterval:                 atoiOrZero(vals.Get("MonitoringInterval")),
		DBPortNumber:                       atoiOrZero(vals.Get("Port")),
		MaxAllocatedStorage:                atoiOrZero(vals.Get("MaxAllocatedStorage")),
		MultiAZ:                            vals.Get("MultiAZ") == formTrue,
		PubliclyAccessible:                 vals.Get("PubliclyAccessible") == formTrue,
		DeletionProtection:                 vals.Get("DeletionProtection") == formTrue,
		CopyTagsToSnapshot:                 vals.Get("CopyTagsToSnapshot") == formTrue,
		PerformanceInsightsEnabled:         vals.Get("EnablePerformanceInsights") == formTrue,
	}

	inst, err := h.Backend.CreateDBInstanceReadReplica(
		id, sourceID, sourceRegion, paramGroupName, optionGroupName, replicaOpts,
	)
	if err != nil {
		return nil, err
	}

	h.applyCreateTags(vals, inst.DBInstanceArn)

	return &createDBInstanceReadReplicaResponse{
		Xmlns:      rdsXMLNS,
		DBInstance: toXMLInstance(inst, h.Backend.InstanceAssociatedRoles(inst.DBInstanceIdentifier)),
	}, nil
}

func (h *Handler) handlePromoteReadReplica(vals url.Values) (any, error) {
	id := vals.Get("DBInstanceIdentifier")
	inst, err := h.Backend.PromoteReadReplica(id)
	if err != nil {
		return nil, err
	}

	return &promoteReadReplicaResponse{
		Xmlns:      rdsXMLNS,
		DBInstance: toXMLInstance(inst, h.Backend.InstanceAssociatedRoles(inst.DBInstanceIdentifier)),
	}, nil
}

func (h *Handler) handleRebootDBInstance(vals url.Values) (any, error) {
	id := vals.Get("DBInstanceIdentifier")
	inst, err := h.Backend.RebootDBInstance(id)
	if err != nil {
		return nil, err
	}

	return &rebootDBInstanceResponse{
		Xmlns:      rdsXMLNS,
		DBInstance: toXMLInstance(inst, h.Backend.InstanceAssociatedRoles(inst.DBInstanceIdentifier)),
	}, nil
}

func (h *Handler) handleDescribeValidDBInstanceModifications(vals url.Values) (any, error) {
	id := vals.Get("DBInstanceIdentifier")
	if _, err := h.Backend.DescribeValidDBInstanceModifications(id); err != nil {
		return nil, err
	}

	features := []xmlAvailableProcessorFeature{
		{Name: "coreCount", DefaultValue: "2", AllowedValues: "1,2,4,8"},
		{Name: "threadsPerCore", DefaultValue: "2", AllowedValues: "1,2"},
	}

	return &describeValidDBInstanceModificationsResponse{
		Xmlns: rdsXMLNS,
		Result: xmlValidDBInstanceModificationsWrapper{
			Message: xmlValidDBInstanceModificationsMessage{
				ValidProcessorFeatures: xmlAvailableProcessorFeatureList{Members: features},
			},
		},
	}, nil
}

type createDBInstanceReadReplicaResponse struct {
	XMLName    xml.Name      `xml:"CreateDBInstanceReadReplicaResponse"`
	Xmlns      string        `xml:"xmlns,attr"`
	DBInstance xmlDBInstance `xml:"CreateDBInstanceReadReplicaResult>DBInstance"`
}

type promoteReadReplicaResponse struct {
	XMLName    xml.Name      `xml:"PromoteReadReplicaResponse"`
	Xmlns      string        `xml:"xmlns,attr"`
	DBInstance xmlDBInstance `xml:"PromoteReadReplicaResult>DBInstance"`
}

type rebootDBInstanceResponse struct {
	XMLName    xml.Name      `xml:"RebootDBInstanceResponse"`
	Xmlns      string        `xml:"xmlns,attr"`
	DBInstance xmlDBInstance `xml:"RebootDBInstanceResult>DBInstance"`
}

type xmlAvailableProcessorFeature struct {
	Name          string `xml:"Name"`
	DefaultValue  string `xml:"DefaultValue"`
	AllowedValues string `xml:"AllowedValues"`
}

type xmlAvailableProcessorFeatureList struct {
	Members []xmlAvailableProcessorFeature `xml:"AvailableProcessorFeature"`
}

type xmlValidDBInstanceModificationsMessage struct {
	ValidProcessorFeatures xmlAvailableProcessorFeatureList `xml:"ValidProcessorFeatures"`
}

type xmlValidDBInstanceModificationsWrapper struct {
	Message xmlValidDBInstanceModificationsMessage `xml:"ValidDBInstanceModificationsMessage"`
}

type describeValidDBInstanceModificationsResponse struct {
	XMLName xml.Name                               `xml:"DescribeValidDBInstanceModificationsResponse"`
	Xmlns   string                                 `xml:"xmlns,attr"`
	Result  xmlValidDBInstanceModificationsWrapper `xml:"DescribeValidDBInstanceModificationsResult"`
}

type restoreDBInstanceToPointInTimeResponse struct {
	XMLName    xml.Name      `xml:"RestoreDBInstanceToPointInTimeResponse"`
	Xmlns      string        `xml:"xmlns,attr"`
	DBInstance xmlDBInstance `xml:"RestoreDBInstanceToPointInTimeResult>DBInstance"`
}

type startDBInstanceResponse struct {
	XMLName    xml.Name      `xml:"StartDBInstanceResponse"`
	Xmlns      string        `xml:"xmlns,attr"`
	DBInstance xmlDBInstance `xml:"StartDBInstanceResult>DBInstance"`
}

type stopDBInstanceResponse struct {
	XMLName    xml.Name      `xml:"StopDBInstanceResponse"`
	Xmlns      string        `xml:"xmlns,attr"`
	DBInstance xmlDBInstance `xml:"StopDBInstanceResult>DBInstance"`
}

// parseRestoreDBInstanceOptions parses the DBInstanceOptions fields shared by
// RestoreDBInstanceToPointInTime and RestoreDBInstanceFromDBSnapshot's request forms.
func parseRestoreDBInstanceOptions(vals url.Values) DBInstanceOptions {
	return DBInstanceOptions{
		MasterSecretRequest:              parseMasterSecretRequest(vals),
		MultiAZ:                          vals.Get("MultiAZ") == formTrue,
		DeletionProtection:               vals.Get("DeletionProtection") == formTrue,
		StorageType:                      vals.Get("StorageType"),
		AvailabilityZone:                 vals.Get("AvailabilityZone"),
		DBParameterGroupName:             vals.Get("DBParameterGroupName"),
		OptionGroupName:                  vals.Get("OptionGroupName"),
		VpcSecurityGroupIDs:              parseMultiValueParam(vals, "VpcSecurityGroupIds.VpcSecurityGroupId"),
		IAMDatabaseAuthenticationEnabled: vals.Get("EnableIAMDatabaseAuthentication") == formTrue,
		UseDefaultProcessorFeatures:      vals.Get("UseDefaultProcessorFeatures") == formTrue,
		BackupTarget:                     vals.Get("BackupTarget"),
		EnabledCloudwatchLogsExports:     parseMultiValueParam(vals, "EnableCloudwatchLogsExports.member"),
		DBInstanceClass:                  vals.Get("DBInstanceClass"),
		DBSubnetGroupName:                vals.Get("DBSubnetGroupName"),
		PubliclyAccessible:               vals.Get("PubliclyAccessible") == formTrue,
		AutoMinorVersionUpgrade:          vals.Get("AutoMinorVersionUpgrade") == formTrue,
		CopyTagsToSnapshot:               vals.Get("CopyTagsToSnapshot") == formTrue,
		NetworkType:                      vals.Get("NetworkType"),
		DBPortNumber:                     atoiOrZero(vals.Get("Port")),
		Iops:                             atoiOrZero(vals.Get("Iops")),
		StorageThroughput:                atoiOrZero(vals.Get("StorageThroughput")),
	}
}

func (h *Handler) handleRestoreDBInstanceToPointInTime(vals url.Values) (any, error) {
	id := vals.Get("TargetDBInstanceIdentifier")
	sourceID := vals.Get("SourceDBInstanceIdentifier")
	if err := rejectRestoreTimeConflict(vals, "RestoreTime"); err != nil {
		return nil, err
	}
	opts := parseRestoreDBInstanceOptions(vals)

	var err error
	if opts.RestoreTime, err = parseRestoreTime(vals, "RestoreTime"); err != nil {
		return nil, err
	}

	opts.UseLatestRestorableTime = vals.Get("UseLatestRestorableTime") == formTrue

	inst, err := h.Backend.RestoreDBInstanceToPointInTime(id, sourceID, opts)
	if err != nil {
		return nil, err
	}

	h.applyCreateTags(vals, inst.DBInstanceArn)

	return &restoreDBInstanceToPointInTimeResponse{
		Xmlns:      rdsXMLNS,
		DBInstance: toXMLInstance(inst, h.Backend.InstanceAssociatedRoles(inst.DBInstanceIdentifier)),
	}, nil
}

func (h *Handler) handleStartDBInstance(vals url.Values) (any, error) {
	id := vals.Get("DBInstanceIdentifier")

	inst, err := h.Backend.StartDBInstance(id)
	if err != nil {
		return nil, err
	}

	return &startDBInstanceResponse{
		Xmlns:      rdsXMLNS,
		DBInstance: toXMLInstance(inst, h.Backend.InstanceAssociatedRoles(inst.DBInstanceIdentifier)),
	}, nil
}

func (h *Handler) handleStopDBInstance(vals url.Values) (any, error) {
	id := vals.Get("DBInstanceIdentifier")

	inst, err := h.Backend.StopDBInstance(id)
	if err != nil {
		return nil, err
	}

	return &stopDBInstanceResponse{
		Xmlns:      rdsXMLNS,
		DBInstance: toXMLInstance(inst, h.Backend.InstanceAssociatedRoles(inst.DBInstanceIdentifier)),
	}, nil
}

type switchoverReadReplicaResponse struct {
	XMLName    xml.Name      `xml:"SwitchoverReadReplicaResponse"`
	Xmlns      string        `xml:"xmlns,attr"`
	DBInstance xmlDBInstance `xml:"SwitchoverReadReplicaResult>DBInstance"`
}

type restoreDBInstanceFromS3Response struct {
	XMLName    xml.Name      `xml:"RestoreDBInstanceFromS3Response"`
	Xmlns      string        `xml:"xmlns,attr"`
	DBInstance xmlDBInstance `xml:"RestoreDBInstanceFromS3Result>DBInstance"`
}

func (h *Handler) handleSwitchoverReadReplica(vals url.Values) (any, error) {
	instanceID := vals.Get("DBInstanceIdentifier")
	inst, err := h.Backend.SwitchoverReadReplica(instanceID)
	if err != nil {
		return nil, err
	}

	return &switchoverReadReplicaResponse{
		Xmlns:      rdsXMLNS,
		DBInstance: toXMLInstance(inst, h.Backend.InstanceAssociatedRoles(inst.DBInstanceIdentifier)),
	}, nil
}

func (h *Handler) handleRestoreDBInstanceFromS3(vals url.Values) (any, error) {
	id := vals.Get("DBInstanceIdentifier")
	engine := vals.Get("Engine")
	dbInstanceClass := vals.Get("DBInstanceClass")
	s3Bucket := vals.Get("S3BucketName")
	s3IngestionRoleArn := vals.Get("S3IngestionRoleArn")
	sourceEngine := vals.Get("SourceEngine")
	sourceEngineVersion := vals.Get("SourceEngineVersion")
	paramGroupName := vals.Get("DBParameterGroupName")
	optionGroupName := vals.Get("OptionGroupName")

	piRetention := 0
	if v, perr := strconv.Atoi(vals.Get("PerformanceInsightsRetentionPeriod")); perr == nil {
		piRetention = v
	}

	s3Opts := DBInstanceOptions{
		MasterSecretRequest:                parseMasterSecretRequest(vals),
		MasterUserPassword:                 vals.Get("MasterUserPassword"),
		AutoMinorVersionUpgrade:            vals.Get("AutoMinorVersionUpgrade") == formTrue,
		IAMDatabaseAuthenticationEnabled:   vals.Get("EnableIAMDatabaseAuthentication") == formTrue,
		UseDefaultProcessorFeatures:        vals.Get("UseDefaultProcessorFeatures") == formTrue,
		PerformanceInsightsKMSKeyID:        vals.Get("PerformanceInsightsKMSKeyId"),
		PerformanceInsightsRetentionPeriod: piRetention,
		PerformanceInsightsEnabled:         vals.Get("EnablePerformanceInsights") == formTrue,
		VpcSecurityGroupIDs:                parseMultiValueParam(vals, "VpcSecurityGroupIds.VpcSecurityGroupId"),
		EnabledCloudwatchLogsExports:       parseMultiValueParam(vals, "EnableCloudwatchLogsExports.member"),
	}

	inst, err := h.Backend.RestoreDBInstanceFromS3(
		id, engine, dbInstanceClass, s3Bucket, s3IngestionRoleArn, sourceEngine, sourceEngineVersion,
		paramGroupName, optionGroupName, s3Opts,
	)
	if err != nil {
		return nil, err
	}

	h.applyCreateTags(vals, inst.DBInstanceArn)

	return &restoreDBInstanceFromS3Response{
		Xmlns:      rdsXMLNS,
		DBInstance: toXMLInstance(inst, h.Backend.InstanceAssociatedRoles(inst.DBInstanceIdentifier)),
	}, nil
}

// parseRestoreTime reads an ISO8601 timestamp parameter; absent yields the zero time.
func parseRestoreTime(vals url.Values, key string) (time.Time, error) {
	raw := vals.Get(key)
	if raw == "" {
		return time.Time{}, nil
	}

	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: %s %q is not a valid timestamp", ErrInvalidParameter, key, raw)
	}

	return t.UTC(), nil
}

// rejectRestoreTimeConflict enforces the SDK-documented exclusivity of the
// restore-time member and UseLatestRestorableTime.
func rejectRestoreTimeConflict(vals url.Values, timeKey string) error {
	if vals.Get(timeKey) != "" && vals.Get("UseLatestRestorableTime") == formTrue {
		return fmt.Errorf(
			"%w: %s can't be specified if UseLatestRestorableTime is enabled", ErrInvalidParameter, timeKey,
		)
	}

	return nil
}

func pinnedDbiResourceID(vals url.Values) string {
	id, _ := svcTags.PinnedIDFromList(parseTagEntries(vals), func(t Tag) (string, string) { return t.Key, t.Value })

	return id
}
