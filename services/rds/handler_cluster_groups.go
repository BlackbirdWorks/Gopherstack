package rds

import "net/url"

type xmlGroupMember struct {
	DBClusterArn string `xml:"DBClusterArn"`
}

type xmlGroupPending struct {
	EngineVersion string `xml:"EngineVersion,omitempty"`
}

type xmlRoutingInfo struct {
	Parameters          *xmlEntryMap      `xml:"Parameters,omitempty"`
	VpcSecurityGroupIDs *xmlItems[string] `xml:"VpcSecurityGroupIds,omitempty"`
	VpcSubnetIDs        *xmlItems[string] `xml:"VpcSubnetIds,omitempty"`
	Endpoint            string            `xml:"Endpoint,omitempty"`
	NetworkType         string            `xml:"NetworkType,omitempty"`
	ReaderEndpoint      string            `xml:"ReaderEndpoint,omitempty"`
	Status              string            `xml:"Status,omitempty"`
	Port                int               `xml:"Port,omitempty"`
}

type xmlDBClusterGroup struct {
	DBClusterGroupMembers            *xmlItems[xmlGroupMember] `xml:"DBClusterGroupMembers,omitempty"`
	PendingModifiedValues            *xmlGroupPending          `xml:"PendingModifiedValues,omitempty"`
	RoutingEndpointConfigurationInfo *xmlRoutingInfo           `xml:"RoutingEndpointConfigurationInfo,omitempty"`
	TagList                          *xmlTagList               `xml:"TagList,omitempty"`
	AdminUsername                    string                    `xml:"AdminUsername,omitempty"`
	DBClusterGroupArn                string                    `xml:"DBClusterGroupArn"`
	DBClusterGroupCreateTime         string                    `xml:"DBClusterGroupCreateTime"`
	DBClusterGroupIdentifier         string                    `xml:"DBClusterGroupIdentifier"`
	DBClusterGroupResourceID         string                    `xml:"DBClusterGroupResourceId"`
	EarliestRestorableTime           string                    `xml:"EarliestRestorableTime,omitempty"`
	Engine                           string                    `xml:"Engine"`
	LatestRestorableTime             string                    `xml:"LatestRestorableTime,omitempty"`
	MaxEngineVersion                 string                    `xml:"MaxEngineVersion,omitempty"`
	MinEngineVersion                 string                    `xml:"MinEngineVersion,omitempty"`
	PreferredBackupWindow            string                    `xml:"PreferredBackupWindow"`
	PreferredMaintenanceWindow       string                    `xml:"PreferredMaintenanceWindow"`
	Status                           string                    `xml:"Status"`
	BackupRetentionPeriod            int                       `xml:"BackupRetentionPeriod"`
	CopyTagsToSnapshot               bool                      `xml:"CopyTagsToSnapshot"`
	DeletionProtection               bool                      `xml:"DeletionProtection"`
	RoutingEnabled                   bool                      `xml:"RoutingEnabled"`
}

type xmlMemberSnapshot struct {
	ClusterIdentifier     string `xml:"DBClusterIdentifier"`
	ClusterResourceID     string `xml:"DBClusterResourceId"`
	EngineVersion         string `xml:"EngineVersion,omitempty"`
	KmsKeyID              string `xml:"KmsKeyId,omitempty"`
	StorageEncryptionType string `xml:"StorageEncryptionType"`
}

type xmlDBClusterGroupSnapshot struct {
	DBClusterGroupMemberSnapshots *xmlItems[xmlMemberSnapshot] `xml:"DBClusterGroupMemberSnapshots,omitempty"`
	TagList                       *xmlTagList                  `xml:"TagList,omitempty"`
	AdminUsername                 string                       `xml:"AdminUsername,omitempty"`
	DBClusterGroupIdentifier      string                       `xml:"DBClusterGroupIdentifier"`
	DBClusterGroupResourceID      string                       `xml:"DBClusterGroupResourceId"`
	DBClusterGroupSnapshotArn     string                       `xml:"DBClusterGroupSnapshotArn"`
	DBClusterGroupSnapshotID      string                       `xml:"DBClusterGroupSnapshotIdentifier"`
	Engine                        string                       `xml:"Engine"`
	PreferredBackupWindow         string                       `xml:"PreferredBackupWindow"`
	SnapshotCreateTime            string                       `xml:"SnapshotCreateTime"`
	SnapshotDatabaseTime          string                       `xml:"SnapshotDatabaseTime"`
	SnapshotType                  string                       `xml:"SnapshotType"`
	Status                        string                       `xml:"Status"`
	BackupRetentionPeriod         int                          `xml:"BackupRetentionPeriod"`
}

type xmlGroupBackup struct {
	RestoreWindow                    *xmlRestoreWindow `xml:"RestoreWindow,omitempty"`
	TagList                          *xmlTagList       `xml:"TagList,omitempty"`
	DBClusterGroupArn                string            `xml:"DBClusterGroupArn"`
	DBClusterGroupAutomatedBackupArn string            `xml:"DBClusterGroupAutomatedBackupArn"`
	DBClusterGroupCreateTime         string            `xml:"DBClusterGroupCreateTime"`
	DBClusterGroupIdentifier         string            `xml:"DBClusterGroupIdentifier"`
	DBClusterGroupResourceID         string            `xml:"DBClusterGroupResourceId"`
	Engine                           string            `xml:"Engine"`
	PreferredBackupWindow            string            `xml:"PreferredBackupWindow"`
	Region                           string            `xml:"Region"`
	Status                           string            `xml:"Status"`
	BackupRetentionPeriod            int               `xml:"BackupRetentionPeriod"`
}

type xmlMembershipInterval struct {
	End   string `xml:"End,omitempty"`
	Start string `xml:"Start"`
}

type xmlGroupBackupMember struct {
	MembershipInterval              xmlMembershipInterval `xml:"MembershipInterval"`
	DBClusterIdentifier             string                `xml:"DBClusterIdentifier"`
	DBClusterResourceID             string                `xml:"DBClusterResourceId"`
	EngineVersion                   string                `xml:"EngineVersion,omitempty"`
	KmsKeyID                        string                `xml:"KmsKeyId,omitempty"`
	StorageEncryptionType           string                `xml:"StorageEncryptionType"`
	EnableIAMDatabaseAuthentication bool                  `xml:"EnableIAMDatabaseAuthentication"`
}

func strItems(member string, xs []string) *xmlItems[string] {
	if len(xs) == 0 {
		return nil
	}
	it := items(member, xs)

	return &it
}

func (h *Handler) toXMLClusterGroup(g *DBClusterGroup) xmlDBClusterGroup {
	x := xmlDBClusterGroup{
		AdminUsername:              g.AdminUsername,
		BackupRetentionPeriod:      g.BackupRetentionPeriod,
		CopyTagsToSnapshot:         g.CopyTagsToSnapshot,
		DBClusterGroupArn:          g.Arn,
		DBClusterGroupCreateTime:   fmtTime(g.CreateTime),
		DBClusterGroupIdentifier:   g.Identifier,
		DBClusterGroupResourceID:   g.ResourceID,
		DeletionProtection:         g.DeletionProtection,
		EarliestRestorableTime:     fmtTime(g.EarliestRestorableTime),
		Engine:                     g.Engine,
		LatestRestorableTime:       fmtTime(g.LatestRestorableTime),
		MaxEngineVersion:           g.MaxEngineVersion,
		MinEngineVersion:           g.MinEngineVersion,
		PreferredBackupWindow:      g.PreferredBackupWindow,
		PreferredMaintenanceWindow: g.PreferredMaintWindow,
		RoutingEnabled:             g.RoutingEnabled,
		Status:                     g.Status,
		TagList:                    xmlTags(h.Backend.ListTagsForResource(g.Arn)),
	}
	members := make([]xmlGroupMember, 0, len(g.MemberARNs))
	for _, a := range g.MemberARNs {
		members = append(members, xmlGroupMember{DBClusterArn: a})
	}
	if len(members) > 0 {
		it := items("DBClusterGroupMember", members)
		x.DBClusterGroupMembers = &it
	}
	if g.PendingEngineVersion != "" {
		x.PendingModifiedValues = &xmlGroupPending{EngineVersion: g.PendingEngineVersion}
	}
	if rc := g.Routing; rc != nil {
		x.RoutingEndpointConfigurationInfo = &xmlRoutingInfo{
			Endpoint:            rc.Endpoint,
			NetworkType:         rc.NetworkType,
			Parameters:          toEntryMap(rc.Parameters),
			Port:                rc.Port,
			ReaderEndpoint:      rc.ReaderEndpoint,
			Status:              rc.Status,
			VpcSecurityGroupIDs: strItems("VpcSecurityGroupId", rc.VpcSecurityGroupIDs),
			VpcSubnetIDs:        strItems("SubnetIdentifier", rc.VpcSubnetIDs),
		}
	}

	return x
}

func (h *Handler) toXMLGroupSnapshot(s *DBClusterGroupSnapshot) xmlDBClusterGroupSnapshot {
	x := xmlDBClusterGroupSnapshot{
		AdminUsername:             s.AdminUsername,
		BackupRetentionPeriod:     s.BackupRetentionPeriod,
		DBClusterGroupIdentifier:  s.GroupIdentifier,
		DBClusterGroupResourceID:  s.GroupResourceID,
		DBClusterGroupSnapshotArn: s.Arn,
		DBClusterGroupSnapshotID:  s.Identifier,
		Engine:                    s.Engine,
		PreferredBackupWindow:     s.PreferredBackupWindow,
		SnapshotCreateTime:        fmtTime(s.CreateTime),
		SnapshotDatabaseTime:      fmtTime(s.CreateTime),
		SnapshotType:              s.SnapshotType,
		Status:                    s.Status,
		TagList:                   xmlTags(h.Backend.ListTagsForResource(s.Arn)),
	}
	members := make([]xmlMemberSnapshot, 0, len(s.Members))
	for _, m := range s.Members {
		members = append(members, xmlMemberSnapshot{
			ClusterIdentifier:     m.ClusterIdentifier,
			ClusterResourceID:     m.ClusterResourceID,
			EngineVersion:         m.EngineVersion,
			KmsKeyID:              m.KmsKeyID,
			StorageEncryptionType: m.StorageEncryptionType,
		})
	}
	if len(members) > 0 {
		it := items("DBClusterGroupMemberSnapshot", members)
		x.DBClusterGroupMemberSnapshots = &it
	}

	return x
}

func (h *Handler) toXMLGroupBackup(bk *DBClusterGroupAutomatedBackup) xmlGroupBackup {
	return xmlGroupBackup{
		BackupRetentionPeriod:            bk.BackupRetentionPeriod,
		DBClusterGroupArn:                bk.GroupArn,
		DBClusterGroupAutomatedBackupArn: bk.Arn,
		DBClusterGroupCreateTime:         fmtTime(bk.GroupCreateTime),
		DBClusterGroupIdentifier:         bk.GroupIdentifier,
		DBClusterGroupResourceID:         bk.ResourceID,
		Engine:                           bk.Engine,
		PreferredBackupWindow:            bk.PreferredBackupWindow,
		Region:                           bk.Region,
		RestoreWindow: &xmlRestoreWindow{
			EarliestTime: fmtTime(bk.RestoreEarliest), LatestTime: fmtTime(bk.RestoreLatest),
		},
		Status:  bk.Status,
		TagList: xmlTags(h.Backend.ListTagsForResource(bk.Arn)),
	}
}

func lessByString[T any](key func(T) string) func(a, b T) bool {
	return func(a, b T) bool { return key(a) < key(b) }
}

func (h *Handler) handleCreateDBClusterGroup(vals url.Values) (any, error) {
	g, err := h.Backend.CreateDBClusterGroup(CreateDBClusterGroupInput{
		Identifier:            vals.Get("DBClusterGroupIdentifier"),
		Engine:                vals.Get("Engine"),
		AdminUsername:         vals.Get("AdminUsername"),
		AdminUserPassword:     vals.Get("AdminUserPassword"),
		BackupRetentionPeriod: parseInt(vals.Get("BackupRetentionPeriod")),
		CopyTagsToSnapshot:    vals.Get("CopyTagsToSnapshot") == formTrue,
		DeletionProtection:    vals.Get("DeletionProtection") == formTrue,
		EnableRouting:         vals.Get("EnableRouting") == formTrue,
		PreferredBackupWindow: vals.Get("PreferredBackupWindow"),
		PreferredMaintWindow:  vals.Get("PreferredMaintenanceWindow"),
		Routing:               parseRoutingInput(vals, "RoutingEndpointConfiguration"),
	})
	if err != nil {
		return nil, err
	}
	h.applyCreateTags(vals, g.Arn)
	h.applyAutoBackupTags(vals, "TagSpecifications", h.Backend.ClusterGroupBackupARN(g.Identifier))

	return newQueryResult("CreateDBClusterGroup", nv("DBClusterGroup", h.toXMLClusterGroup(g))), nil
}

func (h *Handler) handleModifyDBClusterGroup(vals url.Values) (any, error) {
	g, err := h.Backend.ModifyDBClusterGroup(ModifyDBClusterGroupInput{
		Identifier:            vals.Get("DBClusterGroupIdentifier"),
		AdminUsername:         vals.Get("AdminUsername"),
		AdminUserPassword:     vals.Get("AdminUserPassword"),
		ApplyImmediately:      vals.Get("ApplyImmediately") == formTrue,
		BackupRetentionPeriod: parseOptInt(vals, "BackupRetentionPeriod"),
		CopyTagsToSnapshot:    parseOptBool(vals, "CopyTagsToSnapshot"),
		DeletionProtection:    parseOptBool(vals, "DeletionProtection"),
		EnableRouting:         parseOptBool(vals, "EnableRouting"),
		EngineVersion:         vals.Get("EngineVersion"),
		PreferredBackupWindow: vals.Get("PreferredBackupWindow"),
		PreferredMaintWindow:  vals.Get("PreferredMaintenanceWindow"),
		Routing:               parseRoutingInput(vals, "RoutingEndpointConfiguration"),
	})
	if err != nil {
		return nil, err
	}

	return newQueryResult("ModifyDBClusterGroup", nv("DBClusterGroup", h.toXMLClusterGroup(g))), nil
}

func (h *Handler) handleDeleteDBClusterGroup(vals url.Values) (any, error) {
	g, err := h.Backend.DeleteDBClusterGroup(
		vals.Get("DBClusterGroupIdentifier"), deleteAutomatedBackupsParam(vals))
	if err != nil {
		return nil, err
	}

	return newQueryResult("DeleteDBClusterGroup", nv("DBClusterGroup", h.toXMLClusterGroup(g))), nil
}

func (h *Handler) handleDescribeDBClusterGroups(vals url.Values) (any, error) {
	groups, err := h.Backend.DescribeDBClusterGroups(vals.Get("DBClusterGroupIdentifier"))
	if err != nil {
		return nil, err
	}
	groups, err = applyClusterGroupFilters(vals, groups)
	if err != nil {
		return nil, err
	}
	members, marker, err := paginateDescribe(vals, groups,
		lessByString(func(g DBClusterGroup) string { return normalizeID(g.Identifier) }),
		func(g DBClusterGroup) xmlDBClusterGroup { return h.toXMLClusterGroup(&g) })
	if err != nil {
		return nil, err
	}

	return listResult("DescribeDBClusterGroups", "DBClusterGroups", "DBClusterGroup", members, marker), nil
}

func (h *Handler) handleAddDBClusterToDBClusterGroup(vals url.Values) (any, error) {
	err := h.Backend.AddDBClusterToDBClusterGroup(
		vals.Get("DBClusterGroupIdentifier"), vals.Get("DBClusterIdentifier"),
		parseInt(vals.Get("DBClusterGroupUpgradeWave")))
	if err != nil {
		return nil, err
	}

	return newQueryResult("AddDBClusterToDBClusterGroup"), nil
}

func (h *Handler) handleRemoveDBClusterFromDBClusterGroup(vals url.Values) (any, error) {
	err := h.Backend.RemoveDBClusterFromDBClusterGroup(
		vals.Get("DBClusterGroupIdentifier"), vals.Get("DBClusterIdentifier"))
	if err != nil {
		return nil, err
	}

	return newQueryResult("RemoveDBClusterFromDBClusterGroup"), nil
}

func (h *Handler) handleCreateDBClusterGroupSnapshot(vals url.Values) (any, error) {
	s, err := h.Backend.CreateDBClusterGroupSnapshot(
		vals.Get("DBClusterGroupIdentifier"), vals.Get("DBClusterGroupSnapshotIdentifier"))
	if err != nil {
		return nil, err
	}
	h.applyCreateTags(vals, s.Arn)

	return newQueryResult("CreateDBClusterGroupSnapshot", nv("DBClusterGroupSnapshot", h.toXMLGroupSnapshot(s))), nil
}

func (h *Handler) handleDeleteDBClusterGroupSnapshot(vals url.Values) (any, error) {
	s, err := h.Backend.DeleteDBClusterGroupSnapshot(vals.Get("DBClusterGroupSnapshotIdentifier"))
	if err != nil {
		return nil, err
	}

	return newQueryResult("DeleteDBClusterGroupSnapshot", nv("DBClusterGroupSnapshot", h.toXMLGroupSnapshot(s))), nil
}

func (h *Handler) handleDescribeDBClusterGroupSnapshots(vals url.Values) (any, error) {
	snaps, err := h.Backend.DescribeDBClusterGroupSnapshots(
		vals.Get("DBClusterGroupSnapshotIdentifier"), vals.Get("DBClusterGroupIdentifier"), vals.Get("SnapshotType"))
	if err != nil {
		return nil, err
	}
	snaps, err = applyClusterGroupSnapshotFilters(vals, snaps)
	if err != nil {
		return nil, err
	}
	members, marker, err := paginateDescribe(vals, snaps,
		lessByString(func(s DBClusterGroupSnapshot) string { return normalizeID(s.Identifier) }),
		func(s DBClusterGroupSnapshot) xmlDBClusterGroupSnapshot { return h.toXMLGroupSnapshot(&s) })
	if err != nil {
		return nil, err
	}

	return listResult("DescribeDBClusterGroupSnapshots", "DBClusterGroupSnapshots", "DBClusterGroupSnapshot",
		members, marker), nil
}

func (h *Handler) handleDescribeDBClusterGroupAutomatedBackups(vals url.Values) (any, error) {
	backups, err := h.Backend.DescribeDBClusterGroupAutomatedBackups(
		vals.Get("DBClusterGroupIdentifier"), vals.Get("DBClusterGroupResourceId"))
	if err != nil {
		return nil, err
	}
	backups, err = applyClusterGroupBackupFilters(vals, backups)
	if err != nil {
		return nil, err
	}
	members, marker, err := paginateDescribe(vals, backups,
		lessByString(func(b DBClusterGroupAutomatedBackup) string { return b.ResourceID }),
		func(b DBClusterGroupAutomatedBackup) xmlGroupBackup { return h.toXMLGroupBackup(&b) })
	if err != nil {
		return nil, err
	}

	return listResult("DescribeDBClusterGroupAutomatedBackups", "DBClusterGroupAutomatedBackups",
		"DBClusterGroupAutomatedBackup", members, marker), nil
}

func (h *Handler) handleDeleteDBClusterGroupAutomatedBackup(vals url.Values) (any, error) {
	bk, err := h.Backend.DeleteDBClusterGroupAutomatedBackup(vals.Get("DBClusterGroupResourceId"))
	if err != nil {
		return nil, err
	}

	return newQueryResult("DeleteDBClusterGroupAutomatedBackup",
		nv("DBClusterGroupAutomatedBackup", h.toXMLGroupBackup(bk))), nil
}

func (h *Handler) handleDescribeDBClusterGroupAutomatedBackupMembers(vals url.Values) (any, error) {
	at, err := parseTimeParam(vals, "RestoreToTime")
	if err != nil {
		return nil, err
	}
	found, err := h.Backend.DescribeDBClusterGroupAutomatedBackupMembers(MembersQuery{
		RestoreToTime:     at,
		GroupIdentifier:   vals.Get("DBClusterGroupIdentifier"),
		GroupResourceID:   vals.Get("DBClusterGroupResourceId"),
		ClusterResourceID: vals.Get("DBClusterResourceId"),
	})
	if err != nil {
		return nil, err
	}
	members, marker, err := paginateDescribe(vals, found,
		lessByString(func(m GroupMemberInterval) string { return m.ClusterIdentifier }),
		func(m GroupMemberInterval) xmlGroupBackupMember {
			return xmlGroupBackupMember{
				DBClusterIdentifier:             m.ClusterIdentifier,
				DBClusterResourceID:             m.ClusterResourceID,
				EnableIAMDatabaseAuthentication: m.EnableIAMAuth,
				EngineVersion:                   m.EngineVersion,
				KmsKeyID:                        m.KmsKeyID,
				MembershipInterval:              xmlMembershipInterval{Start: fmtTime(m.Start), End: fmtTime(m.End)},
				StorageEncryptionType:           m.StorageEncryptionType,
			}
		})
	if err != nil {
		return nil, err
	}

	return listResult("DescribeDBClusterGroupAutomatedBackupMembers", "DBClusterGroupAutomatedBackupMembers",
		"DBClusterGroupAutomatedBackupMember", members, marker), nil
}

func parseRestoreGroupInput(vals url.Values) (RestoreDBClusterGroupInput, error) {
	at, err := parseTimeParam(vals, "RestoreToTime")
	if err != nil {
		return RestoreDBClusterGroupInput{}, err
	}

	return RestoreDBClusterGroupInput{
		GroupIdentifier:       vals.Get("DBClusterGroupIdentifier"),
		SnapshotIdentifier:    vals.Get("DBClusterGroupSnapshotIdentifier"),
		SourceGroupID:         vals.Get("SourceDBClusterGroupIdentifier"),
		SourceGroupResourceID: vals.Get("SourceDBClusterGroupResourceId"),
		RestoreToTime:         at,
		UseLatest:             vals.Get("UseLatestRestorableTime") == formTrue,
		AdminUsername:         vals.Get("AdminUsername"),
		AdminUserPassword:     vals.Get("AdminUserPassword"),
		BackupRetentionPeriod: parseOptInt(vals, "BackupRetentionPeriod"),
		CopyTagsToSnapshot:    vals.Get("CopyTagsToSnapshot") == formTrue,
		DeletionProtection:    vals.Get("DeletionProtection") == formTrue,
		EnableRouting:         vals.Get("EnableRouting") == formTrue,
		PreferredBackupWindow: vals.Get("PreferredBackupWindow"),
		PreferredMaintWindow:  vals.Get("PreferredMaintenanceWindow"),
		Routing:               parseRoutingInput(vals, "RoutingEndpointConfiguration"),
		Provisioning:          parseMemberProvisioning(vals, "MemberClusterProvisioningConfiguration"),
		Overrides:             parseMemberOverrides(vals),
	}, nil
}

func (h *Handler) handleRestoreDBClusterGroupFromSnapshot(vals url.Values) (any, error) {
	in, err := parseRestoreGroupInput(vals)
	if err != nil {
		return nil, err
	}
	g, err := h.Backend.RestoreDBClusterGroupFromSnapshot(in)
	if err != nil {
		return nil, err
	}
	h.applyCreateTags(vals, g.Arn)

	return newQueryResult("RestoreDBClusterGroupFromSnapshot", nv("DBClusterGroup", h.toXMLClusterGroup(g))), nil
}

func (h *Handler) handleRestoreDBClusterGroupToPointInTime(vals url.Values) (any, error) {
	in, err := parseRestoreGroupInput(vals)
	if err != nil {
		return nil, err
	}
	g, err := h.Backend.RestoreDBClusterGroupToPointInTime(in)
	if err != nil {
		return nil, err
	}
	h.applyCreateTags(vals, g.Arn)

	return newQueryResult("RestoreDBClusterGroupToPointInTime", nv("DBClusterGroup", h.toXMLClusterGroup(g))), nil
}
