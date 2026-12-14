package rds

import (
	"net/url"
)

type xmlBranchScaling struct {
	MaxCapacity           float64 `xml:"MaxCapacity"`
	SecondsUntilAutoPause int     `xml:"SecondsUntilAutoPause"`
}

type xmlBranchSecurityGroup struct {
	VpcSecurityGroupID string `xml:"VpcSecurityGroupId"`
	Status             string `xml:"Status"`
}

type xmlBranch struct {
	ScalingConfiguration             *xmlBranchScaling                 `xml:"ScalingConfiguration"`
	VpcSecurityGroups                *xmlItems[xmlBranchSecurityGroup] `xml:"VpcSecurityGroups,omitempty"`
	TagList                          *xmlTagList                       `xml:"TagList,omitempty"`
	BranchArn                        string                            `xml:"BranchArn"`
	BranchCreateTime                 string                            `xml:"BranchCreateTime"`
	BranchExpiryTime                 string                            `xml:"BranchExpiryTime"`
	BranchName                       string                            `xml:"BranchName"`
	BranchResourceID                 string                            `xml:"BranchResourceId"`
	DBClusterParameterGroup          string                            `xml:"DBClusterParameterGroup,omitempty"`
	DBSubnetGroup                    string                            `xml:"DBSubnetGroup,omitempty"`
	Endpoint                         string                            `xml:"Endpoint"`
	Engine                           string                            `xml:"Engine"`
	EngineVersion                    string                            `xml:"EngineVersion"`
	RootArn                          string                            `xml:"RootArn"`
	SourceArn                        string                            `xml:"SourceArn"`
	Status                           string                            `xml:"Status"`
	Port                             int                               `xml:"Port"`
	TTLSeconds                       int64                             `xml:"TtlSeconds"`
	HTTPEndpointEnabled              bool                              `xml:"HttpEndpointEnabled"`
	IAMDatabaseAuthenticationEnabled bool                              `xml:"IAMDatabaseAuthenticationEnabled"`
	InternetAccessGatewayEnabled     bool                              `xml:"InternetAccessGatewayEnabled"`
}

func (h *Handler) toXMLBranch(b *Branch) xmlBranch {
	x := xmlBranch{
		BranchArn:                        b.Arn,
		BranchCreateTime:                 fmtTime(b.CreateTime),
		BranchExpiryTime:                 fmtTime(b.ExpiryTime),
		BranchName:                       b.Name,
		BranchResourceID:                 b.ResourceID,
		DBClusterParameterGroup:          b.ParameterGroup,
		DBSubnetGroup:                    b.SubnetGroup,
		Endpoint:                         b.Endpoint,
		Engine:                           b.Engine,
		EngineVersion:                    b.EngineVersion,
		HTTPEndpointEnabled:              b.HTTPEndpointEnabled,
		IAMDatabaseAuthenticationEnabled: b.IAMAuthEnabled,
		Port:                             b.Port,
		RootArn:                          b.RootArn,
		ScalingConfiguration: &xmlBranchScaling{
			MaxCapacity: b.MaxCapacity, SecondsUntilAutoPause: b.SecondsUntilAutoPause,
		},
		SourceArn:  b.SourceArn,
		Status:     b.Status,
		TagList:    xmlTags(h.Backend.ListTagsForResource(b.Arn)),
		TTLSeconds: b.TTLSeconds,
	}
	if len(b.SecurityGroups) > 0 {
		sgs := make([]xmlBranchSecurityGroup, 0, len(b.SecurityGroups))
		for _, id := range b.SecurityGroups {
			sgs = append(sgs, xmlBranchSecurityGroup{VpcSecurityGroupID: id, Status: "active"})
		}
		it := items("VpcSecurityGroupMembership", sgs)
		x.VpcSecurityGroups = &it
	}

	return x
}

func (h *Handler) handleCreateBranch(vals url.Values) (any, error) {
	in := CreateBranchInput{
		Name:                  vals.Get("BranchName"),
		SourceCluster:         vals.Get("SourceDBClusterIdentifier"),
		SourceBranch:          vals.Get("SourceBranchName"),
		TTLSeconds:            int64(parseInt(vals.Get("TtlSeconds"))),
		MaxCapacity:           parseFloat(vals.Get("ScalingConfiguration.MaxCapacity")),
		SecondsUntilAutoPause: parseInt(vals.Get("ScalingConfiguration.SecondsUntilAutoPause")),
	}
	br, err := h.Backend.CreateBranch(in)
	if err != nil {
		return nil, err
	}
	h.applyCreateTags(vals, br.Arn)

	return newQueryResult("CreateBranch", nv("Branch", h.toXMLBranch(br))), nil
}

func (h *Handler) handleDeleteBranch(vals url.Values) (any, error) {
	br, err := h.Backend.DeleteBranch(vals.Get("BranchName"), vals.Get("DBClusterIdentifier"))
	if err != nil {
		return nil, err
	}

	return newQueryResult("DeleteBranch", nv("Branch", h.toXMLBranch(br))), nil
}

func (h *Handler) handleDescribeBranches(vals url.Values) (any, error) {
	found, err := h.Backend.DescribeBranches(
		vals.Get("BranchName"), vals.Get("DBClusterIdentifier"), parseDescribeFilters(vals))
	if err != nil {
		return nil, err
	}
	members, marker, err := paginateDescribe(vals, found,
		lessByString(func(b Branch) string { return b.Arn }),
		func(b Branch) xmlBranch { return h.toXMLBranch(&b) })
	if err != nil {
		return nil, err
	}

	return listResult("DescribeBranches", "Branches", "Branch", members, marker), nil
}

type xmlDataGroup struct {
	AdditionalEncryptionContext *xmlEntryMap `xml:"AdditionalEncryptionContext,omitempty"`
	TagList                     *xmlTagList  `xml:"TagList,omitempty"`
	DBClusterIdentifier         string       `xml:"DBClusterIdentifier"`
	DataGroupArn                string       `xml:"DataGroupArn"`
	DataGroupCreateTime         string       `xml:"DataGroupCreateTime"`
	DataGroupIdentifier         string       `xml:"DataGroupIdentifier"`
	DataGroupName               string       `xml:"DataGroupName"`
	Endpoint                    string       `xml:"Endpoint,omitempty"`
	KmsKeyID                    string       `xml:"KmsKeyId,omitempty"`
	ReaderEndpoint              string       `xml:"ReaderEndpoint,omitempty"`
	Status                      string       `xml:"Status"`
	StorageEncryptionType       string       `xml:"StorageEncryptionType"`
	TargetDBClusterIdentifier   string       `xml:"TargetDBClusterIdentifier,omitempty"`
}

func (h *Handler) toXMLDataGroup(d *DataGroup) xmlDataGroup {
	return xmlDataGroup{
		AdditionalEncryptionContext: toEntryMap(d.EncryptionContext),
		DBClusterIdentifier:         d.ClusterID,
		DataGroupArn:                d.Arn,
		DataGroupCreateTime:         fmtTime(d.CreateTime),
		DataGroupIdentifier:         d.Identifier,
		DataGroupName:               d.Name,
		Endpoint:                    d.Endpoint,
		KmsKeyID:                    d.KmsKeyID,
		ReaderEndpoint:              d.ReaderEndpoint,
		Status:                      d.Status,
		StorageEncryptionType:       d.EncryptionType,
		TagList:                     xmlTags(h.Backend.ListTagsForResource(d.Arn)),
		TargetDBClusterIdentifier:   d.TargetClusterID,
	}
}

func (h *Handler) dataGroupResult(action string, d *DataGroup) *queryResult {
	return newQueryResult(action, nv("DataGroup", h.toXMLDataGroup(d)))
}

func (h *Handler) handleCreateDataGroup(vals url.Values) (any, error) {
	d, err := h.Backend.CreateDataGroup(CreateDataGroupInput{
		ClusterID:         vals.Get("DBClusterIdentifier"),
		Name:              vals.Get("DataGroupName"),
		EndpointName:      vals.Get("DataGroupEndpointName"),
		EnableEndpoint:    vals.Get("EnableEndpoint") == formTrue,
		KmsKeyID:          vals.Get("KmsKeyId"),
		EncryptionContext: parseEntryMap(vals, "AdditionalEncryptionContext"),
	})
	if err != nil {
		return nil, err
	}
	h.applyCreateTags(vals, d.Arn)

	return h.dataGroupResult("CreateDataGroup", d), nil
}

func (h *Handler) handleDeleteDataGroup(vals url.Values) (any, error) {
	d, err := h.Backend.DeleteDataGroup(vals.Get("DataGroupIdentifier"))
	if err != nil {
		return nil, err
	}

	return h.dataGroupResult("DeleteDataGroup", d), nil
}

func (h *Handler) handleModifyDataGroup(vals url.Values) (any, error) {
	d, err := h.Backend.ModifyDataGroup(ModifyDataGroupInput{
		Identifier:     vals.Get("DataGroupIdentifier"),
		EndpointName:   vals.Get("DataGroupEndpointName"),
		EnableEndpoint: parseOptBool(vals, "EnableEndpoint"),
	})
	if err != nil {
		return nil, err
	}

	return h.dataGroupResult("ModifyDataGroup", d), nil
}

func (h *Handler) handleMoveDataGroup(vals url.Values) (any, error) {
	d, err := h.Backend.MoveDataGroup(
		vals.Get("DataGroupIdentifier"), vals.Get("MoveOperation"), vals.Get("TargetDBClusterIdentifier"))
	if err != nil {
		return nil, err
	}

	return h.dataGroupResult("MoveDataGroup", d), nil
}

func (h *Handler) handleDescribeDataGroups(vals url.Values) (any, error) {
	found, err := h.Backend.DescribeDataGroups(
		vals.Get("DataGroupIdentifier"), vals.Get("DBClusterIdentifier"), parseDescribeFilters(vals))
	if err != nil {
		return nil, err
	}
	members, marker, err := paginateDescribe(vals, found,
		lessByString(func(d DataGroup) string { return d.Identifier }),
		func(d DataGroup) xmlDataGroup { return h.toXMLDataGroup(&d) })
	if err != nil {
		return nil, err
	}

	return listResult("DescribeDataGroups", "DataGroups", "DataGroup", members, marker), nil
}

type xmlDataGroupRestoreWindow struct {
	AdditionalEncryptionContext  *xmlEntryMap     `xml:"AdditionalEncryptionContext,omitempty"`
	RestoreWindow                xmlRestoreWindow `xml:"RestoreWindow"`
	DBClusterAutomatedBackupsArn string           `xml:"DBClusterAutomatedBackupsArn"`
	DataGroupIdentifier          string           `xml:"DataGroupIdentifier"`
	KmsKeyID                     string           `xml:"KmsKeyId,omitempty"`
	StorageEncryptionType        string           `xml:"StorageEncryptionType"`
}

func (h *Handler) handleDescribeDataGroupRestoreWindows(vals url.Values) (any, error) {
	at, err := parseTimeParam(vals, "RestoreToTime")
	if err != nil {
		return nil, err
	}
	found, err := h.Backend.DescribeDataGroupRestoreWindows(
		vals.Get("DBClusterAutomatedBackupsArn"), vals.Get("DataGroupIdentifier"), at)
	if err != nil {
		return nil, err
	}
	members, marker, err := paginateDescribe(vals, found,
		lessByString(func(w DataGroupRestoreWindow) string { return w.DataGroupID }),
		func(w DataGroupRestoreWindow) xmlDataGroupRestoreWindow {
			return xmlDataGroupRestoreWindow{
				AdditionalEncryptionContext:  toEntryMap(w.EncryptionContext),
				DBClusterAutomatedBackupsArn: w.BackupArn,
				DataGroupIdentifier:          w.DataGroupID,
				KmsKeyID:                     w.KmsKeyID,
				RestoreWindow: xmlRestoreWindow{
					EarliestTime: fmtTime(w.Earliest),
					LatestTime:   fmtTime(w.Latest),
				},
				StorageEncryptionType: w.EncryptionType,
			}
		})
	if err != nil {
		return nil, err
	}

	return listResult("DescribeDataGroupRestoreWindows", "DataGroupRestoreWindows", "DataGroupRestoreWindow",
		members, marker), nil
}

type xmlSnapshotDataGroup struct {
	AdditionalEncryptionContext *xmlEntryMap `xml:"AdditionalEncryptionContext,omitempty"`
	DBClusterIdentifier         string       `xml:"DBClusterIdentifier"`
	DBClusterSnapshotCreateTime string       `xml:"DBClusterSnapshotCreateTime"`
	DBClusterSnapshotIdentifier string       `xml:"DBClusterSnapshotIdentifier"`
	DataGroupIdentifier         string       `xml:"DataGroupIdentifier"`
	DataGroupName               string       `xml:"DataGroupName"`
	KmsKeyID                    string       `xml:"KmsKeyId,omitempty"`
	StorageEncryptionType       string       `xml:"StorageEncryptionType"`
}

func (h *Handler) handleDescribeDBClusterSnapshotDataGroups(vals url.Values) (any, error) {
	found, err := h.Backend.DescribeDBClusterSnapshotDataGroups(
		vals.Get("DBClusterSnapshotIdentifier"), vals.Get("DataGroupIdentifier"))
	if err != nil {
		return nil, err
	}
	members, marker, err := paginateDescribe(vals, found,
		lessByString(func(d ClusterSnapshotDataGroup) string { return d.SnapshotID + "/" + d.DataGroupID }),
		func(d ClusterSnapshotDataGroup) xmlSnapshotDataGroup {
			return xmlSnapshotDataGroup{
				AdditionalEncryptionContext: toEntryMap(d.EncryptionContext),
				DBClusterIdentifier:         d.ClusterID,
				DBClusterSnapshotCreateTime: fmtTime(d.SnapshotCreateTime),
				DBClusterSnapshotIdentifier: d.SnapshotID,
				DataGroupIdentifier:         d.DataGroupID,
				DataGroupName:               d.DataGroupName,
				KmsKeyID:                    d.KmsKeyID,
				StorageEncryptionType:       d.EncryptionType,
			}
		})
	if err != nil {
		return nil, err
	}

	return listResult("DescribeDBClusterSnapshotDataGroups", "DBClusterSnapshotDataGroups",
		"DBClusterSnapshotDataGroup", members, marker), nil
}
