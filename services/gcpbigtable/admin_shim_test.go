package gcpbigtable_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"cloud.google.com/go/bigtable"
	admin "cloud.google.com/go/bigtable/admin/apiv2"
	"cloud.google.com/go/bigtable/admin/apiv2/adminpb"
	"cloud.google.com/go/iam"
	"google.golang.org/api/iterator"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

var errNotConsistent = errors.New("table is not consistent")

func instancePath() string { return "projects/" + project + "/instances/" + instance }

func tableName(table string) string { return instancePath() + "/tables/" + table }

func backupPath(cl, backup string) string {
	return instancePath() + "/clusters/" + cl + "/backups/" + backup
}

func lastSegment(name string) string { return name[strings.LastIndex(name, "/")+1:] }

func maxVersions(n int32) *adminpb.GcRule {
	return &adminpb.GcRule{Rule: &adminpb.GcRule_MaxNumVersions{MaxNumVersions: n}}
}

func maxAge(d time.Duration) *adminpb.GcRule {
	return &adminpb.GcRule{Rule: &adminpb.GcRule_MaxAge{MaxAge: durationpb.New(d)}}
}

func unionRule(rules ...*adminpb.GcRule) *adminpb.GcRule {
	return &adminpb.GcRule{Rule: &adminpb.GcRule_Union_{Union: &adminpb.GcRule_Union{Rules: rules}}}
}

func intersectionRule(rules ...*adminpb.GcRule) *adminpb.GcRule {
	return &adminpb.GcRule{Rule: &adminpb.GcRule_Intersection_{
		Intersection: &adminpb.GcRule_Intersection{Rules: rules},
	}}
}

func noGCRule() *adminpb.GcRule { return &adminpb.GcRule{} }

func gcFamily(rule *adminpb.GcRule) *adminpb.ColumnFamily { return &adminpb.ColumnFamily{GcRule: rule} }

// tableSpec describes a table to create.
type tableSpec struct {
	families        map[string]*adminpb.ColumnFamily
	id              string
	splits          []string
	changeStream    time.Duration
	deletionProtect bool
}

// tableAdmin drives the table admin API of the emulator through the GAPIC client.
type tableAdmin struct {
	c    *admin.BigtableTableAdminClient
	iamc *iamClients
}

func (a *tableAdmin) CreateTableFromConf(ctx context.Context, spec *tableSpec) error {
	tbl := &adminpb.Table{ColumnFamilies: spec.families, DeletionProtection: spec.deletionProtect}
	if spec.changeStream != 0 {
		tbl.ChangeStreamConfig = &adminpb.ChangeStreamConfig{RetentionPeriod: durationpb.New(spec.changeStream)}
	}

	req := &adminpb.CreateTableRequest{Parent: instancePath(), TableId: spec.id, Table: tbl}
	for _, s := range spec.splits {
		req.InitialSplits = append(req.InitialSplits, &adminpb.CreateTableRequest_Split{Key: []byte(s)})
	}

	_, err := a.c.CreateTable(ctx, req)

	return err
}

func (a *tableAdmin) CreateTable(ctx context.Context, id string) error {
	return a.CreateTableFromConf(ctx, &tableSpec{id: id})
}

func (a *tableAdmin) CreatePresplitTable(ctx context.Context, id string, splits []string) error {
	return a.CreateTableFromConf(ctx, &tableSpec{id: id, splits: splits})
}

func (a *tableAdmin) modify(
	ctx context.Context,
	table string,
	m *adminpb.ModifyColumnFamiliesRequest_Modification,
) error {
	_, err := a.c.ModifyColumnFamilies(ctx, &adminpb.ModifyColumnFamiliesRequest{
		Name: tableName(table), Modifications: []*adminpb.ModifyColumnFamiliesRequest_Modification{m},
	})

	return err
}

func (a *tableAdmin) CreateColumnFamilyWithConfig(
	ctx context.Context,
	table, family string,
	cf *adminpb.ColumnFamily,
) error {
	return a.modify(ctx, table, &adminpb.ModifyColumnFamiliesRequest_Modification{
		Id: family, Mod: &adminpb.ModifyColumnFamiliesRequest_Modification_Create{Create: cf},
	})
}

func (a *tableAdmin) CreateColumnFamily(ctx context.Context, table, family string) error {
	return a.CreateColumnFamilyWithConfig(ctx, table, family, &adminpb.ColumnFamily{})
}

func (a *tableAdmin) UpdateFamily(
	ctx context.Context,
	table, family string,
	cf *adminpb.ColumnFamily,
	paths ...string,
) error {
	return a.modify(ctx, table, &adminpb.ModifyColumnFamiliesRequest_Modification{
		Id: family, Mod: &adminpb.ModifyColumnFamiliesRequest_Modification_Update{Update: cf},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: paths},
	})
}

func (a *tableAdmin) SetGCPolicy(ctx context.Context, table, family string, rule *adminpb.GcRule) error {
	return a.UpdateFamily(ctx, table, family, gcFamily(rule), "gc_rule")
}

func (a *tableAdmin) DeleteColumnFamily(ctx context.Context, table, family string) error {
	return a.modify(ctx, table, &adminpb.ModifyColumnFamiliesRequest_Modification{
		Id: family, Mod: &adminpb.ModifyColumnFamiliesRequest_Modification_Drop{Drop: true},
	})
}

func (a *tableAdmin) DeleteTable(ctx context.Context, table string) error {
	return a.c.DeleteTable(ctx, &adminpb.DeleteTableRequest{Name: tableName(table)})
}

func (a *tableAdmin) DropRowRange(ctx context.Context, table, prefix string) error {
	return a.c.DropRowRange(ctx, &adminpb.DropRowRangeRequest{
		Name: tableName(table), Target: &adminpb.DropRowRangeRequest_RowKeyPrefix{RowKeyPrefix: []byte(prefix)},
	})
}

func (a *tableAdmin) DropAllRows(ctx context.Context, table string) error {
	return a.c.DropRowRange(ctx, &adminpb.DropRowRangeRequest{
		Name: tableName(
			table,
		),
		Target: &adminpb.DropRowRangeRequest_DeleteAllDataFromTable{DeleteAllDataFromTable: true},
	})
}

func (a *tableAdmin) WaitForReplication(ctx context.Context, table string) error {
	tok, err := a.c.GenerateConsistencyToken(ctx, &adminpb.GenerateConsistencyTokenRequest{Name: tableName(table)})
	if err != nil {
		return err
	}

	res, err := a.c.CheckConsistency(ctx, &adminpb.CheckConsistencyRequest{
		Name: tableName(table), ConsistencyToken: tok.GetConsistencyToken(),
	})
	if err != nil {
		return err
	}

	if !res.GetConsistent() {
		return errNotConsistent
	}

	return nil
}

func (a *tableAdmin) Tables(ctx context.Context) ([]string, error) {
	var out []string

	it := a.c.ListTables(ctx, &adminpb.ListTablesRequest{Parent: instancePath()})
	for {
		t, err := it.Next()
		if errors.Is(err, iterator.Done) {
			return out, nil
		}

		if err != nil {
			return nil, err
		}

		out = append(out, lastSegment(t.GetName()))
	}
}

func (a *tableAdmin) TableInfo(ctx context.Context, table string) (*adminpb.Table, error) {
	return a.c.GetTable(ctx, &adminpb.GetTableRequest{Name: tableName(table), View: adminpb.Table_SCHEMA_VIEW})
}

func (a *tableAdmin) EncryptionInfo(ctx context.Context, table string) (map[string][]*adminpb.EncryptionInfo, error) {
	res, err := a.c.GetTable(ctx, &adminpb.GetTableRequest{Name: tableName(table), View: adminpb.Table_ENCRYPTION_VIEW})
	if err != nil {
		return nil, err
	}

	out := map[string][]*adminpb.EncryptionInfo{}
	for cl, st := range res.GetClusterStates() {
		out[cl] = st.GetEncryptionInfo()
	}

	return out, nil
}

func (a *tableAdmin) updateTable(ctx context.Context, table string, tbl *adminpb.Table, paths ...string) error {
	tbl.Name = tableName(table)

	op, err := a.c.UpdateTable(ctx, &adminpb.UpdateTableRequest{
		Table: tbl, UpdateMask: &fieldmaskpb.FieldMask{Paths: paths},
	})
	if err != nil {
		return err
	}

	_, err = op.Wait(ctx)

	return err
}

func (a *tableAdmin) UpdateTableWithDeletionProtection(ctx context.Context, table string, protected bool) error {
	return a.updateTable(ctx, table, &adminpb.Table{DeletionProtection: protected}, "deletion_protection")
}

func (a *tableAdmin) UpdateTableWithChangeStream(ctx context.Context, table string, retention time.Duration) error {
	return a.updateTable(ctx, table, &adminpb.Table{
		ChangeStreamConfig: &adminpb.ChangeStreamConfig{RetentionPeriod: durationpb.New(retention)},
	}, "change_stream_config.retention_period")
}

func (a *tableAdmin) UpdateTableDisableChangeStream(ctx context.Context, table string) error {
	return a.updateTable(ctx, table, &adminpb.Table{}, "change_stream_config")
}

func (a *tableAdmin) TableIAM(table string) *iam.Handle {
	return iam.InternalNewHandleGRPCClient(a.iamc.table, tableName(table))
}

func (a *tableAdmin) CreateBackup(ctx context.Context, table, cl, backup string, expire time.Time) error {
	op, err := a.c.CreateBackup(ctx, &adminpb.CreateBackupRequest{
		Parent:   instancePath() + "/clusters/" + cl,
		BackupId: backup,
		Backup:   &adminpb.Backup{SourceTable: tableName(table), ExpireTime: timestamppb.New(expire)},
	})
	if err != nil {
		return err
	}

	_, err = op.Wait(ctx)

	return err
}

func (a *tableAdmin) BackupInfo(ctx context.Context, cl, backup string) (*adminpb.Backup, error) {
	return a.c.GetBackup(ctx, &adminpb.GetBackupRequest{Name: backupPath(cl, backup)})
}

func (a *tableAdmin) Backups(ctx context.Context, cl string) ([]*adminpb.Backup, error) {
	var out []*adminpb.Backup

	it := a.c.ListBackups(ctx, &adminpb.ListBackupsRequest{Parent: instancePath() + "/clusters/" + cl})
	for {
		b, err := it.Next()
		if errors.Is(err, iterator.Done) {
			return out, nil
		}

		if err != nil {
			return nil, err
		}

		out = append(out, b)
	}
}

func (a *tableAdmin) UpdateBackup(ctx context.Context, cl, backup string, expire time.Time) error {
	_, err := a.c.UpdateBackup(ctx, &adminpb.UpdateBackupRequest{
		Backup:     &adminpb.Backup{Name: backupPath(cl, backup), ExpireTime: timestamppb.New(expire)},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"expire_time"}},
	})

	return err
}

func (a *tableAdmin) DeleteBackup(ctx context.Context, cl, backup string) error {
	return a.c.DeleteBackup(ctx, &adminpb.DeleteBackupRequest{Name: backupPath(cl, backup)})
}

func (a *tableAdmin) RestoreTable(ctx context.Context, table, cl, backup string) error {
	return a.c.RestoreTable(ctx, &adminpb.RestoreTableRequest{
		Parent: instancePath(), TableId: table,
		Source: &adminpb.RestoreTableRequest_Backup{Backup: backupPath(cl, backup)},
	})
}

func authorizedViewPath(table, view string) string {
	return tableName(table) + "/authorizedViews/" + view
}

func (a *tableAdmin) CreateAuthorizedView(ctx context.Context, table, id string, v *adminpb.AuthorizedView) error {
	op, err := a.c.CreateAuthorizedView(ctx, &adminpb.CreateAuthorizedViewRequest{
		Parent: tableName(table), AuthorizedViewId: id, AuthorizedView: v,
	})
	if err != nil {
		return err
	}

	_, err = op.Wait(ctx)

	return err
}

func (a *tableAdmin) AuthorizedViewInfo(ctx context.Context, table, id string) (*adminpb.AuthorizedView, error) {
	return a.c.GetAuthorizedView(ctx, &adminpb.GetAuthorizedViewRequest{Name: authorizedViewPath(table, id)})
}

func (a *tableAdmin) AuthorizedViews(ctx context.Context, table string) ([]string, error) {
	var out []string

	it := a.c.ListAuthorizedViews(ctx, &adminpb.ListAuthorizedViewsRequest{Parent: tableName(table)})
	for {
		v, err := it.Next()
		if errors.Is(err, iterator.Done) {
			return out, nil
		}

		if err != nil {
			return nil, err
		}

		out = append(out, lastSegment(v.GetName()))
	}
}

func (a *tableAdmin) UpdateAuthorizedView(
	ctx context.Context,
	table, id string,
	v *adminpb.AuthorizedView,
	paths ...string,
) error {
	v.Name = authorizedViewPath(table, id)

	op, err := a.c.UpdateAuthorizedView(ctx, &adminpb.UpdateAuthorizedViewRequest{
		AuthorizedView: v, UpdateMask: &fieldmaskpb.FieldMask{Paths: paths},
	})
	if err != nil {
		return err
	}

	_, err = op.Wait(ctx)

	return err
}

func (a *tableAdmin) DeleteAuthorizedView(ctx context.Context, table, id string) error {
	return a.c.DeleteAuthorizedView(ctx, &adminpb.DeleteAuthorizedViewRequest{Name: authorizedViewPath(table, id)})
}

func (a *tableAdmin) AuthorizedViewIAM(table, id string) *iam.Handle {
	return iam.InternalNewHandleGRPCClient(a.iamc.table, authorizedViewPath(table, id))
}

func schemaBundlePath(table, id string) string { return tableName(table) + "/schemaBundles/" + id }

func (a *tableAdmin) CreateSchemaBundle(ctx context.Context, table, id string, b *adminpb.SchemaBundle) error {
	op, err := a.c.CreateSchemaBundle(ctx, &adminpb.CreateSchemaBundleRequest{
		Parent: tableName(table), SchemaBundleId: id, SchemaBundle: b,
	})
	if err != nil {
		return err
	}

	_, err = op.Wait(ctx)

	return err
}

func (a *tableAdmin) GetSchemaBundle(ctx context.Context, table, id string) (*adminpb.SchemaBundle, error) {
	return a.c.GetSchemaBundle(ctx, &adminpb.GetSchemaBundleRequest{Name: schemaBundlePath(table, id)})
}

func (a *tableAdmin) SchemaBundles(ctx context.Context, table string) ([]string, error) {
	var out []string

	it := a.c.ListSchemaBundles(ctx, &adminpb.ListSchemaBundlesRequest{Parent: tableName(table)})
	for {
		b, err := it.Next()
		if errors.Is(err, iterator.Done) {
			return out, nil
		}

		if err != nil {
			return nil, err
		}

		out = append(out, lastSegment(b.GetName()))
	}
}

func (a *tableAdmin) UpdateSchemaBundle(
	ctx context.Context, table, id string, b *adminpb.SchemaBundle, ignoreWarnings bool, paths ...string,
) error {
	b.Name = schemaBundlePath(table, id)

	op, err := a.c.UpdateSchemaBundle(ctx, &adminpb.UpdateSchemaBundleRequest{
		SchemaBundle: b, UpdateMask: &fieldmaskpb.FieldMask{Paths: paths}, IgnoreWarnings: ignoreWarnings,
	})
	if err != nil {
		return err
	}

	_, err = op.Wait(ctx)

	return err
}

func (a *tableAdmin) DeleteSchemaBundle(ctx context.Context, table, id string) error {
	return a.c.DeleteSchemaBundle(ctx, &adminpb.DeleteSchemaBundleRequest{Name: schemaBundlePath(table, id)})
}

// iamClients are the raw gRPC clients the IAM handles talk to.
type iamClients struct {
	table    adminpb.BigtableTableAdminClient
	instance adminpb.BigtableInstanceAdminClient
}

func newIAMClients(conn *grpc.ClientConn) *iamClients {
	return &iamClients{
		table:    adminpb.NewBigtableTableAdminClient(conn),
		instance: adminpb.NewBigtableInstanceAdminClient(conn),
	}
}

// instanceAdmin drives the instance admin API of the emulator through the GAPIC client.
type instanceAdmin struct {
	c    *admin.BigtableInstanceAdminClient
	iamc *iamClients
}

func storageTypeProto(s bigtable.StorageType) adminpb.StorageType {
	switch s {
	case bigtable.SSD:
		return adminpb.StorageType_SSD
	case bigtable.HDD:
		return adminpb.StorageType_HDD
	default:
		return adminpb.StorageType_STORAGE_TYPE_UNSPECIFIED
	}
}

func storageTypeFromProto(s adminpb.StorageType) bigtable.StorageType {
	switch s {
	case adminpb.StorageType_SSD:
		return bigtable.SSD
	case adminpb.StorageType_HDD:
		return bigtable.HDD
	default:
		return bigtable.SSD
	}
}

func autoscalingProto(a *bigtable.AutoscalingConfig) *adminpb.Cluster_ClusterAutoscalingConfig {
	return &adminpb.Cluster_ClusterAutoscalingConfig{
		AutoscalingLimits: &adminpb.AutoscalingLimits{
			MinServeNodes: int32(a.MinNodes), MaxServeNodes: int32(a.MaxNodes),
		},
		AutoscalingTargets: &adminpb.AutoscalingTargets{
			CpuUtilizationPercent:        int32(a.CPUTargetPercent),
			StorageUtilizationGibPerNode: int32(a.StorageUtilizationPerNode),
		},
	}
}

func clusterProto(cc *bigtable.ClusterConfig) *adminpb.Cluster {
	cl := &adminpb.Cluster{
		ServeNodes:         cc.NumNodes,
		DefaultStorageType: storageTypeProto(cc.StorageType),
		Location:           "projects/" + project + "/locations/" + cc.Zone,
		EncryptionConfig:   &adminpb.Cluster_EncryptionConfig{KmsKeyName: cc.KMSKeyName},
	}

	if cc.AutoscalingConfig != nil {
		cl.Config = &adminpb.Cluster_ClusterConfig_{ClusterConfig: &adminpb.Cluster_ClusterConfig{
			ClusterAutoscalingConfig: autoscalingProto(cc.AutoscalingConfig),
		}}
	}

	return cl
}

func clusterInfo(c *adminpb.Cluster) *bigtable.ClusterInfo {
	ci := &bigtable.ClusterInfo{
		Name:        lastSegment(c.GetName()),
		Zone:        lastSegment(c.GetLocation()),
		ServeNodes:  int(c.GetServeNodes()),
		State:       c.GetState().String(),
		StorageType: storageTypeFromProto(c.GetDefaultStorageType()),
		KMSKeyName:  c.GetEncryptionConfig().GetKmsKeyName(),
	}

	asc := c.GetClusterConfig().GetClusterAutoscalingConfig()
	if asc.GetAutoscalingLimits() != nil && asc.GetAutoscalingTargets() != nil {
		ci.AutoscalingConfig = &bigtable.AutoscalingConfig{
			MinNodes:                  int(asc.GetAutoscalingLimits().GetMinServeNodes()),
			MaxNodes:                  int(asc.GetAutoscalingLimits().GetMaxServeNodes()),
			CPUTargetPercent:          int(asc.GetAutoscalingTargets().GetCpuUtilizationPercent()),
			StorageUtilizationPerNode: int(asc.GetAutoscalingTargets().GetStorageUtilizationGibPerNode()),
		}
	}

	return ci
}

func (i *instanceAdmin) CreateInstanceWithClusters(
	ctx context.Context,
	conf *bigtable.InstanceWithClustersConfig,
) error {
	clusters := map[string]*adminpb.Cluster{}
	for idx := range conf.Clusters {
		clusters[conf.Clusters[idx].ClusterID] = clusterProto(&conf.Clusters[idx])
	}

	op, err := i.c.CreateInstance(ctx, &adminpb.CreateInstanceRequest{
		Parent: "projects/" + project, InstanceId: conf.InstanceID, Clusters: clusters,
		Instance: &adminpb.Instance{
			DisplayName: conf.DisplayName, Type: adminpb.Instance_Type(conf.InstanceType), Labels: conf.Labels,
		},
	})
	if err != nil {
		return err
	}

	_, err = op.Wait(ctx)

	return err
}

func (i *instanceAdmin) CreateInstance(ctx context.Context, conf *bigtable.InstanceConf) error {
	return i.CreateInstanceWithClusters(ctx, &bigtable.InstanceWithClustersConfig{
		InstanceID: conf.InstanceId, DisplayName: conf.DisplayName, InstanceType: conf.InstanceType,
		Labels: conf.Labels,
		Clusters: []bigtable.ClusterConfig{{
			InstanceID: conf.InstanceId, ClusterID: conf.ClusterId, Zone: conf.Zone, NumNodes: conf.NumNodes,
			StorageType: conf.StorageType, AutoscalingConfig: conf.AutoscalingConfig,
		}},
	})
}

func (i *instanceAdmin) UpdateInstanceWithClusters(
	ctx context.Context,
	conf *bigtable.InstanceWithClustersConfig,
) error {
	inst := &adminpb.Instance{Name: instanceName(conf.InstanceID)}
	mask := &fieldmaskpb.FieldMask{}

	if conf.DisplayName != "" {
		inst.DisplayName = conf.DisplayName
		mask.Paths = append(mask.Paths, "display_name")
	}

	if adminpb.Instance_Type(conf.InstanceType) != adminpb.Instance_TYPE_UNSPECIFIED {
		inst.Type = adminpb.Instance_Type(conf.InstanceType)
		mask.Paths = append(mask.Paths, "type")
	}

	if conf.Labels != nil {
		inst.Labels = conf.Labels
		mask.Paths = append(mask.Paths, "labels")
	}

	if len(mask.GetPaths()) > 0 {
		op, err := i.c.PartialUpdateInstance(
			ctx,
			&adminpb.PartialUpdateInstanceRequest{Instance: inst, UpdateMask: mask},
		)
		if err != nil {
			return err
		}

		if _, err = op.Wait(ctx); err != nil {
			return err
		}
	}

	return nil
}

func instanceName(id string) string { return "projects/" + project + "/instances/" + id }

func clusterName(inst, cl string) string { return instanceName(inst) + "/clusters/" + cl }

func (i *instanceAdmin) InstanceInfo(ctx context.Context, id string) (*bigtable.InstanceInfo, error) {
	res, err := i.c.GetInstance(ctx, &adminpb.GetInstanceRequest{Name: instanceName(id)})
	if err != nil {
		return nil, err
	}

	return instanceInfo(res), nil
}

func instanceInfo(res *adminpb.Instance) *bigtable.InstanceInfo {
	return &bigtable.InstanceInfo{
		Name:          lastSegment(res.GetName()),
		DisplayName:   res.GetDisplayName(),
		InstanceState: bigtable.InstanceState(res.GetState()),
		InstanceType:  bigtable.InstanceType(res.GetType()),
		Labels:        res.GetLabels(),
	}
}

func (i *instanceAdmin) Instances(ctx context.Context) ([]*bigtable.InstanceInfo, error) {
	res, err := i.c.ListInstances(ctx, &adminpb.ListInstancesRequest{Parent: "projects/" + project})
	if err != nil {
		return nil, err
	}

	out := make([]*bigtable.InstanceInfo, 0, len(res.GetInstances()))
	for _, inst := range res.GetInstances() {
		out = append(out, instanceInfo(inst))
	}

	return out, nil
}

func (i *instanceAdmin) DeleteInstance(ctx context.Context, id string) error {
	return i.c.DeleteInstance(ctx, &adminpb.DeleteInstanceRequest{Name: instanceName(id)})
}

func (i *instanceAdmin) CreateCluster(ctx context.Context, conf *bigtable.ClusterConfig) error {
	op, err := i.c.CreateCluster(ctx, &adminpb.CreateClusterRequest{
		Parent: instanceName(conf.InstanceID), ClusterId: conf.ClusterID, Cluster: clusterProto(conf),
	})
	if err != nil {
		return err
	}

	_, err = op.Wait(ctx)

	return err
}

func (i *instanceAdmin) DeleteCluster(ctx context.Context, inst, cl string) error {
	return i.c.DeleteCluster(ctx, &adminpb.DeleteClusterRequest{Name: clusterName(inst, cl)})
}

func (i *instanceAdmin) partialUpdateCluster(ctx context.Context, c *adminpb.Cluster, paths ...string) error {
	op, err := i.c.PartialUpdateCluster(ctx, &adminpb.PartialUpdateClusterRequest{
		Cluster: c, UpdateMask: &fieldmaskpb.FieldMask{Paths: paths},
	})
	if err != nil {
		return err
	}

	_, err = op.Wait(ctx)

	return err
}

func (i *instanceAdmin) SetAutoscaling(ctx context.Context, inst, cl string, conf bigtable.AutoscalingConfig) error {
	return i.partialUpdateCluster(ctx, &adminpb.Cluster{
		Name: clusterName(inst, cl),
		Config: &adminpb.Cluster_ClusterConfig_{ClusterConfig: &adminpb.Cluster_ClusterConfig{
			ClusterAutoscalingConfig: autoscalingProto(&conf),
		}},
	}, "cluster_config.cluster_autoscaling_config")
}

func (i *instanceAdmin) UpdateCluster(ctx context.Context, inst, cl string, nodes int32) error {
	return i.partialUpdateCluster(ctx, &adminpb.Cluster{Name: clusterName(inst, cl), ServeNodes: nodes},
		"serve_nodes", "cluster_config.cluster_autoscaling_config")
}

func (i *instanceAdmin) Clusters(ctx context.Context, inst string) ([]*bigtable.ClusterInfo, error) {
	res, err := i.c.ListClusters(ctx, &adminpb.ListClustersRequest{Parent: instanceName(inst)})
	if err != nil {
		return nil, err
	}

	out := make([]*bigtable.ClusterInfo, 0, len(res.GetClusters()))
	for _, c := range res.GetClusters() {
		out = append(out, clusterInfo(c))
	}

	return out, nil
}

func (i *instanceAdmin) GetCluster(ctx context.Context, inst, cl string) (*bigtable.ClusterInfo, error) {
	c, err := i.c.GetCluster(ctx, &adminpb.GetClusterRequest{Name: clusterName(inst, cl)})
	if err != nil {
		return nil, err
	}

	return clusterInfo(c), nil
}

func (i *instanceAdmin) InstanceIAM(inst string) *iam.Handle {
	return iam.InternalNewHandleGRPCClient(i.iamc.instance, instanceName(inst))
}

func appProfileName(inst, id string) string { return instanceName(inst) + "/appProfiles/" + id }

func singleClusterRouting(cl string, transactional bool) *adminpb.AppProfile {
	return &adminpb.AppProfile{RoutingPolicy: &adminpb.AppProfile_SingleClusterRouting_{
		SingleClusterRouting: &adminpb.AppProfile_SingleClusterRouting{
			ClusterId: cl, AllowTransactionalWrites: transactional,
		},
	}}
}

func multiClusterRouting(clusters ...string) *adminpb.AppProfile {
	return &adminpb.AppProfile{RoutingPolicy: &adminpb.AppProfile_MultiClusterRoutingUseAny_{
		MultiClusterRoutingUseAny: &adminpb.AppProfile_MultiClusterRoutingUseAny{ClusterIds: clusters},
	}}
}

func (i *instanceAdmin) CreateAppProfile(
	ctx context.Context,
	inst, id string,
	p *adminpb.AppProfile,
) (*adminpb.AppProfile, error) {
	return i.c.CreateAppProfile(ctx, &adminpb.CreateAppProfileRequest{
		Parent: instanceName(inst), AppProfileId: id, AppProfile: p,
	})
}

func (i *instanceAdmin) GetAppProfile(ctx context.Context, inst, id string) (*adminpb.AppProfile, error) {
	return i.c.GetAppProfile(ctx, &adminpb.GetAppProfileRequest{Name: appProfileName(inst, id)})
}

func (i *instanceAdmin) ListAppProfiles(ctx context.Context, inst string) ([]*adminpb.AppProfile, error) {
	var out []*adminpb.AppProfile

	it := i.c.ListAppProfiles(ctx, &adminpb.ListAppProfilesRequest{Parent: instanceName(inst)})
	for {
		p, err := it.Next()
		if errors.Is(err, iterator.Done) {
			return out, nil
		}

		if err != nil {
			return nil, err
		}

		out = append(out, p)
	}
}

func (i *instanceAdmin) UpdateAppProfile(
	ctx context.Context,
	inst, id string,
	p *adminpb.AppProfile,
	paths ...string,
) error {
	p.Name = appProfileName(inst, id)

	op, err := i.c.UpdateAppProfile(ctx, &adminpb.UpdateAppProfileRequest{
		AppProfile: p, UpdateMask: &fieldmaskpb.FieldMask{Paths: slices.Clone(paths)},
	})
	if err != nil {
		return err
	}

	_, err = op.Wait(ctx)

	return err
}

func (i *instanceAdmin) DeleteAppProfile(ctx context.Context, inst, id string) error {
	return i.c.DeleteAppProfile(ctx, &adminpb.DeleteAppProfileRequest{
		Name: appProfileName(inst, id), IgnoreWarnings: true,
	})
}

func logicalViewName(inst, id string) string { return instanceName(inst) + "/logicalViews/" + id }

func (i *instanceAdmin) CreateLogicalView(ctx context.Context, inst, id string, v *adminpb.LogicalView) error {
	op, err := i.c.CreateLogicalView(ctx, &adminpb.CreateLogicalViewRequest{
		Parent: instanceName(inst), LogicalViewId: id, LogicalView: v,
	})
	if err != nil {
		return err
	}

	_, err = op.Wait(ctx)

	return err
}

func (i *instanceAdmin) LogicalViewInfo(ctx context.Context, inst, id string) (*adminpb.LogicalView, error) {
	return i.c.GetLogicalView(ctx, &adminpb.GetLogicalViewRequest{Name: logicalViewName(inst, id)})
}

func (i *instanceAdmin) LogicalViews(ctx context.Context, inst string) ([]*adminpb.LogicalView, error) {
	var out []*adminpb.LogicalView

	it := i.c.ListLogicalViews(ctx, &adminpb.ListLogicalViewsRequest{Parent: instanceName(inst)})
	for {
		v, err := it.Next()
		if errors.Is(err, iterator.Done) {
			return out, nil
		}

		if err != nil {
			return nil, err
		}

		out = append(out, v)
	}
}

func (i *instanceAdmin) UpdateLogicalView(
	ctx context.Context,
	inst, id string,
	v *adminpb.LogicalView,
	paths ...string,
) error {
	v.Name = logicalViewName(inst, id)

	op, err := i.c.UpdateLogicalView(ctx, &adminpb.UpdateLogicalViewRequest{
		LogicalView: v, UpdateMask: &fieldmaskpb.FieldMask{Paths: paths},
	})
	if err != nil {
		return err
	}

	_, err = op.Wait(ctx)

	return err
}

func (i *instanceAdmin) DeleteLogicalView(ctx context.Context, inst, id string) error {
	return i.c.DeleteLogicalView(ctx, &adminpb.DeleteLogicalViewRequest{Name: logicalViewName(inst, id)})
}

func materializedViewName(inst, id string) string {
	return instanceName(inst) + "/materializedViews/" + id
}

func (i *instanceAdmin) CreateMaterializedView(
	ctx context.Context,
	inst, id string,
	v *adminpb.MaterializedView,
) error {
	op, err := i.c.CreateMaterializedView(ctx, &adminpb.CreateMaterializedViewRequest{
		Parent: instanceName(inst), MaterializedViewId: id, MaterializedView: v,
	})
	if err != nil {
		return err
	}

	_, err = op.Wait(ctx)

	return err
}

func (i *instanceAdmin) MaterializedViewInfo(ctx context.Context, inst, id string) (*adminpb.MaterializedView, error) {
	return i.c.GetMaterializedView(ctx, &adminpb.GetMaterializedViewRequest{Name: materializedViewName(inst, id)})
}

func (i *instanceAdmin) MaterializedViews(ctx context.Context, inst string) ([]*adminpb.MaterializedView, error) {
	var out []*adminpb.MaterializedView

	it := i.c.ListMaterializedViews(ctx, &adminpb.ListMaterializedViewsRequest{Parent: instanceName(inst)})
	for {
		v, err := it.Next()
		if errors.Is(err, iterator.Done) {
			return out, nil
		}

		if err != nil {
			return nil, err
		}

		out = append(out, v)
	}
}

func (i *instanceAdmin) UpdateMaterializedView(
	ctx context.Context, inst, id string, v *adminpb.MaterializedView, paths ...string,
) error {
	v.Name = materializedViewName(inst, id)

	op, err := i.c.UpdateMaterializedView(ctx, &adminpb.UpdateMaterializedViewRequest{
		MaterializedView: v, UpdateMask: &fieldmaskpb.FieldMask{Paths: paths},
	})
	if err != nil {
		return err
	}

	_, err = op.Wait(ctx)

	return err
}

func (i *instanceAdmin) DeleteMaterializedView(ctx context.Context, inst, id string) error {
	return i.c.DeleteMaterializedView(ctx, &adminpb.DeleteMaterializedViewRequest{
		Name: materializedViewName(inst, id),
	})
}
