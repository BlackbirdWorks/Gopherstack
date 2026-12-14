package rds

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
)

const (
	dataGroupActive           = "active"
	dataGroupCreateFailed     = "create-failed"
	dataGroupInaccessibleKey  = "inaccessible-encryption-credentials"
	dataGroupPreparingForMove = "preparing-for-move"
	dataGroupReadyToMove      = "ready-to-move"
	dataGroupDeleting         = "deleting"

	moveOpPrepare = "prepare-move"
	moveOpExecute = "execute-move"
	moveOpCancel  = "cancel-move"
)

var dataGroupNameRegex = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]{0,35}$`)

// DataGroup is a movable set of databases inside an Aurora DB cluster.
type DataGroup struct {
	CreateTime        time.Time         `json:"createTime"`
	EncryptionContext map[string]string `json:"encryptionContext,omitempty"`
	Identifier        string            `json:"identifier"`
	Arn               string            `json:"arn"`
	Name              string            `json:"name"`
	ClusterID         string            `json:"clusterId"`
	TargetClusterID   string            `json:"targetClusterId,omitempty"`
	Status            string            `json:"status"`
	KmsKeyID          string            `json:"kmsKeyId,omitempty"`
	EndpointName      string            `json:"endpointName,omitempty"`
	Endpoint          string            `json:"endpoint,omitempty"`
	ReaderEndpoint    string            `json:"readerEndpoint,omitempty"`
	EncryptionType    string            `json:"encryptionType"`
}

// DataGroupRestoreWindow is the restorable range of a data group.
type DataGroupRestoreWindow struct {
	Earliest          time.Time
	Latest            time.Time
	EncryptionContext map[string]string
	BackupArn         string
	DataGroupID       string
	KmsKeyID          string
	EncryptionType    string
}

// ClusterSnapshotDataGroup is a data group captured by a DB cluster snapshot.
type ClusterSnapshotDataGroup struct {
	SnapshotCreateTime time.Time
	EncryptionContext  map[string]string
	ClusterID          string
	SnapshotID         string
	DataGroupID        string
	DataGroupName      string
	KmsKeyID           string
	EncryptionType     string
}

// CreateDataGroupInput carries CreateDataGroup parameters.
type CreateDataGroupInput struct {
	EncryptionContext map[string]string
	ClusterID         string
	Name              string
	EndpointName      string
	KmsKeyID          string
	EnableEndpoint    bool
}

// ModifyDataGroupInput carries ModifyDataGroup parameters.
type ModifyDataGroupInput struct {
	EnableEndpoint *bool
	Identifier     string
	EndpointName   string
}

func dataGroupKey(v *DataGroup) string { return v.Identifier }

func (b *InMemoryBackend) findDataGroupLocked(ref string) (*DataGroup, bool) {
	return b.dataGroups.Get(refID(ref))
}

func (b *InMemoryBackend) dataGroupEndpointsLocked(dg *DataGroup, name string) {
	dg.EndpointName = name
	dg.Endpoint = fmt.Sprintf("%s.%s.%s.rds.amazonaws.com", name, dg.Identifier, b.region)
	dg.ReaderEndpoint = fmt.Sprintf("%s.ro.%s.%s.rds.amazonaws.com", name, dg.Identifier, b.region)
}

func (b *InMemoryBackend) endpointNameTakenLocked(name, exceptID string) bool {
	for _, d := range b.dataGroups.All() {
		if d.Identifier != exceptID && idEqual(d.EndpointName, name) {
			return true
		}
	}

	return false
}

func validateCreateDataGroup(in CreateDataGroupInput) error {
	switch {
	case in.ClusterID == "":
		return fmt.Errorf("%w: DBClusterIdentifier is required", ErrInvalidParameter)
	case !dataGroupNameRegex.MatchString(in.Name):
		return fmt.Errorf("%w: DataGroupName %q must be 1 to 36 letters or numbers starting with a letter",
			ErrInvalidParameter, in.Name)
	case in.EnableEndpoint && in.EndpointName == "":
		return fmt.Errorf(
			"%w: DataGroupEndpointName is required when EnableEndpoint is true",
			ErrDataGroupEndpointNameRequired,
		)
	case !in.EnableEndpoint && in.EndpointName != "":
		return fmt.Errorf("%w: DataGroupEndpointName requires EnableEndpoint", ErrInvalidParameterCombination)
	case len(in.EncryptionContext) > 0 && in.KmsKeyID == "":
		return fmt.Errorf("%w: AdditionalEncryptionContext requires KmsKeyId", ErrInvalidParameterCombination)
	}

	return nil
}

// CreateDataGroup creates a data group in a DB cluster.
func (b *InMemoryBackend) CreateDataGroup(in CreateDataGroupInput) (*DataGroup, error) {
	if err := validateCreateDataGroup(in); err != nil {
		return nil, err
	}

	b.mu.Lock("CreateDataGroup")
	defer b.mu.Unlock()

	c, ok := b.clusters.Get(normalizeID(refID(in.ClusterID)))
	if !ok {
		return nil, fmt.Errorf("%w: cluster %s not found", ErrClusterNotFound, in.ClusterID)
	}
	if c.Status != instanceStatusAvailable {
		return nil, fmt.Errorf("%w: cluster %s is %s", ErrInvalidDBClusterStateFault, in.ClusterID, c.Status)
	}
	name := strings.ToLower(in.Name)
	for _, d := range b.dataGroups.All() {
		if idEqual(d.ClusterID, c.DBClusterIdentifier) && d.Name == name {
			return nil, fmt.Errorf("%w: %s", ErrDataGroupNameInUse, in.Name)
		}
	}
	if in.EnableEndpoint && b.endpointNameTakenLocked(in.EndpointName, "") {
		return nil, fmt.Errorf("%w: %s", ErrDataGroupEndpointAlreadyExists, in.EndpointName)
	}
	id := awsid.New("dg-")
	dg := &DataGroup{
		Identifier:        id,
		Arn:               b.rdsARN("data-group", id),
		Name:              name,
		ClusterID:         c.DBClusterIdentifier,
		Status:            dataGroupActive,
		CreateTime:        time.Now().UTC(),
		KmsKeyID:          in.KmsKeyID,
		EncryptionContext: maps.Clone(in.EncryptionContext),
		EncryptionType:    engineEncryptionType(c),
	}
	if in.KmsKeyID != "" {
		dg.EncryptionType = "sse-kms"
	}
	if in.EnableEndpoint {
		b.dataGroupEndpointsLocked(dg, in.EndpointName)
	}
	b.dataGroups.Put(dg)

	return cloneDataGroup(dg), nil
}

func cloneDataGroup(d *DataGroup) *DataGroup {
	cp := *d
	cp.EncryptionContext = maps.Clone(d.EncryptionContext)

	return &cp
}

// DeleteDataGroup deletes a data group.
func (b *InMemoryBackend) DeleteDataGroup(ref string) (*DataGroup, error) {
	b.mu.Lock("DeleteDataGroup")
	defer b.mu.Unlock()

	dg, ok := b.findDataGroupLocked(ref)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrDataGroupNotFound, ref)
	}
	switch dg.Status {
	case dataGroupActive, dataGroupCreateFailed, dataGroupInaccessibleKey:
	default:
		return nil, fmt.Errorf("%w: data group %s is %s", ErrInvalidDataGroupState, ref, dg.Status)
	}
	cp := cloneDataGroup(dg)
	cp.Status = dataGroupDeleting
	b.dataGroups.Delete(dataGroupKey(dg))
	delete(b.tags, dg.Arn)

	return cp, nil
}

// ModifyDataGroup enables, disables or renames the endpoint of a data group.
func (b *InMemoryBackend) ModifyDataGroup(in ModifyDataGroupInput) (*DataGroup, error) {
	if in.EnableEndpoint == nil && in.EndpointName == "" {
		return nil, fmt.Errorf("%w: specify EnableEndpoint or DataGroupEndpointName", ErrInvalidParameterCombination)
	}

	b.mu.Lock("ModifyDataGroup")
	defer b.mu.Unlock()

	dg, ok := b.findDataGroupLocked(in.Identifier)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrDataGroupNotFound, in.Identifier)
	}
	if dg.Status != dataGroupActive {
		return nil, fmt.Errorf("%w: data group %s is %s", ErrInvalidDataGroupState, in.Identifier, dg.Status)
	}
	if err := b.applyEndpointChangeLocked(dg, in); err != nil {
		return nil, err
	}

	return cloneDataGroup(dg), nil
}

func (b *InMemoryBackend) applyEndpointChangeLocked(dg *DataGroup, in ModifyDataGroupInput) error {
	enabled := dg.EndpointName != ""
	if in.EnableEndpoint != nil && !*in.EnableEndpoint {
		if in.EndpointName != "" {
			return fmt.Errorf("%w: DataGroupEndpointName cannot be combined with EnableEndpoint false",
				ErrInvalidParameterCombination)
		}
		dg.EndpointName, dg.Endpoint, dg.ReaderEndpoint = "", "", ""

		return nil
	}
	if in.EnableEndpoint == nil && !enabled {
		return fmt.Errorf("%w: data group %s has no endpoint to rename", ErrInvalidParameterCombination, dg.Identifier)
	}
	name := cmp.Or(in.EndpointName, dg.EndpointName)
	if name == "" {
		return fmt.Errorf(
			"%w: DataGroupEndpointName is required to enable the endpoint",
			ErrDataGroupEndpointNameRequired,
		)
	}
	if b.endpointNameTakenLocked(name, dg.Identifier) {
		return fmt.Errorf("%w: %s", ErrDataGroupEndpointAlreadyExists, name)
	}
	b.dataGroupEndpointsLocked(dg, name)

	return nil
}

// MoveDataGroup runs one step of moving a data group to another DB cluster.
func (b *InMemoryBackend) MoveDataGroup(ref, operation, target string) (*DataGroup, error) {
	if operation != moveOpPrepare && operation != moveOpExecute && operation != moveOpCancel {
		return nil, fmt.Errorf("%w: MoveOperation %q is invalid", ErrInvalidParameter, operation)
	}
	if operation != moveOpCancel && target == "" {
		return nil, fmt.Errorf("%w: TargetDBClusterIdentifier is required for %s", ErrInvalidParameter, operation)
	}

	b.mu.Lock("MoveDataGroup")
	defer b.mu.Unlock()

	dg, ok := b.findDataGroupLocked(ref)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrDataGroupNotFound, ref)
	}
	if err := b.stepMoveLocked(dg, operation, target); err != nil {
		return nil, err
	}

	return cloneDataGroup(dg), nil
}

func (b *InMemoryBackend) stepMoveLocked(dg *DataGroup, operation, target string) error {
	switch operation {
	case moveOpPrepare:
		if dg.Status != dataGroupActive {
			return fmt.Errorf("%w: data group %s is %s", ErrInvalidDataGroupState, dg.Identifier, dg.Status)
		}
		tc, ok := b.clusters.Get(normalizeID(refID(target)))
		if !ok {
			return fmt.Errorf("%w: cluster %s not found", ErrClusterNotFound, target)
		}
		if idEqual(tc.DBClusterIdentifier, dg.ClusterID) {
			return fmt.Errorf("%w: target cluster must differ from the current cluster", ErrInvalidParameterCombination)
		}
		if slices.ContainsFunc(b.dataGroups.All(), func(d *DataGroup) bool {
			return idEqual(d.ClusterID, tc.DBClusterIdentifier) && d.Name == dg.Name
		}) {
			return fmt.Errorf("%w: %s already exists in the target cluster", ErrDataGroupNameInUse, dg.Name)
		}
		dg.TargetClusterID, dg.Status = tc.DBClusterIdentifier, dataGroupReadyToMove
	case moveOpExecute:
		if dg.Status != dataGroupReadyToMove {
			return fmt.Errorf("%w: data group %s is %s", ErrInvalidDataGroupState, dg.Identifier, dg.Status)
		}
		if !idEqual(refID(target), dg.TargetClusterID) {
			return fmt.Errorf("%w: TargetDBClusterIdentifier must match the prepared target %s",
				ErrInvalidParameter, dg.TargetClusterID)
		}
		dg.ClusterID, dg.TargetClusterID, dg.Status = dg.TargetClusterID, "", dataGroupActive
	default:
		if dg.Status != dataGroupPreparingForMove && dg.Status != dataGroupReadyToMove {
			return fmt.Errorf("%w: data group %s is %s", ErrInvalidDataGroupState, dg.Identifier, dg.Status)
		}
		dg.TargetClusterID, dg.Status = "", dataGroupActive
	}

	return nil
}

func dataGroupMatches(d *DataGroup, filters map[string][]string) bool {
	for name, vals := range filters {
		var ok bool
		switch name {
		case "datagroup-id":
			ok = slices.ContainsFunc(vals, func(v string) bool { return refID(v) == d.Identifier })
		case "datagroup-name":
			ok = slices.ContainsFunc(vals, func(v string) bool { return strings.EqualFold(v, d.Name) })
		case "db-cluster-id":
			ok = slices.ContainsFunc(vals, func(v string) bool { return idEqual(refID(v), d.ClusterID) })
		case "target-db-cluster-id":
			ok = d.TargetClusterID != "" && slices.ContainsFunc(vals, func(v string) bool {
				return idEqual(refID(v), d.TargetClusterID)
			})
		case "datagroup-status":
			ok = slices.Contains(vals, d.Status)
		}
		if !ok {
			return false
		}
	}

	return true
}

// DescribeDataGroups lists data groups.
func (b *InMemoryBackend) DescribeDataGroups(ref, clusterID string, filters map[string][]string) ([]DataGroup, error) {
	if err := checkFilterNames(filters, "datagroup-id", "datagroup-name", "db-cluster-id",
		"target-db-cluster-id", "datagroup-status"); err != nil {
		return nil, err
	}

	b.mu.RLock("DescribeDataGroups")
	defer b.mu.RUnlock()

	out := make([]DataGroup, 0)
	for _, d := range b.dataGroups.All() {
		if ref != "" && d.Identifier != refID(ref) {
			continue
		}
		if clusterID != "" && !idEqual(d.ClusterID, refID(clusterID)) {
			continue
		}
		if dataGroupMatches(d, filters) {
			out = append(out, *cloneDataGroup(d))
		}
	}
	if ref != "" && len(out) == 0 {
		return nil, fmt.Errorf("%w: %s", ErrDataGroupNotFound, ref)
	}
	if clusterID != "" && !b.clusters.Has(normalizeID(refID(clusterID))) {
		return nil, fmt.Errorf("%w: cluster %s not found", ErrClusterNotFound, clusterID)
	}

	return out, nil
}

func (b *InMemoryBackend) clusterBackupARN(c *DBCluster) string {
	return b.rdsARN("cluster-auto-backup", c.DBClusterResourceID)
}

func (b *InMemoryBackend) clusterRestoreWindowLocked(c *DBCluster, now time.Time) (time.Time, time.Time, bool) {
	if c.BackupRetentionPeriod <= 0 {
		return time.Time{}, time.Time{}, false
	}

	return maxTime(c.ClusterCreateTime, now.AddDate(0, 0, -c.BackupRetentionPeriod)), now, true
}

func (b *InMemoryBackend) windowFor(c *DBCluster, d *DataGroup, now time.Time) (DataGroupRestoreWindow, bool) {
	earliest, latest, ok := b.clusterRestoreWindowLocked(c, now)
	if !ok {
		return DataGroupRestoreWindow{}, false
	}

	return DataGroupRestoreWindow{
		Earliest:          maxTime(earliest, d.CreateTime),
		Latest:            latest,
		BackupArn:         b.clusterBackupARN(c),
		DataGroupID:       d.Identifier,
		KmsKeyID:          d.KmsKeyID,
		EncryptionType:    d.EncryptionType,
		EncryptionContext: maps.Clone(d.EncryptionContext),
	}, true
}

func (b *InMemoryBackend) restoreWindowFor(
	d *DataGroup, backupArn, ref string, at, now time.Time,
) (DataGroupRestoreWindow, bool) {
	c, ok := b.clusters.Get(normalizeID(d.ClusterID))
	if !ok || (ref != "" && d.Identifier != refID(ref)) {
		return DataGroupRestoreWindow{}, false
	}
	if backupArn != "" && b.clusterBackupARN(c) != backupArn {
		return DataGroupRestoreWindow{}, false
	}
	w, ok := b.windowFor(c, d, now)
	if !ok || (!at.IsZero() && (at.Before(w.Earliest) || at.After(w.Latest))) {
		return DataGroupRestoreWindow{}, false
	}

	return w, true
}

// DescribeDataGroupRestoreWindows reports restorable ranges for data groups.
func (b *InMemoryBackend) DescribeDataGroupRestoreWindows(
	backupArn, ref string, at time.Time,
) ([]DataGroupRestoreWindow, error) {
	if backupArn != "" && at.IsZero() {
		return nil, fmt.Errorf(
			"%w: RestoreToTime is required with DBClusterAutomatedBackupsArn",
			ErrInvalidParameterCombination,
		)
	}
	if backupArn == "" && ref == "" {
		return nil, fmt.Errorf(
			"%w: specify DBClusterAutomatedBackupsArn or DataGroupIdentifier", ErrInvalidParameterCombination)
	}
	now := time.Now().UTC()

	b.mu.RLock("DescribeDataGroupRestoreWindows")
	defer b.mu.RUnlock()

	out := make([]DataGroupRestoreWindow, 0)
	for _, d := range b.dataGroups.All() {
		if w, ok := b.restoreWindowFor(d, backupArn, ref, at, now); ok {
			out = append(out, w)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf(
			"%w: no restore window for %s",
			ErrDataGroupRestoreWindowNotFound,
			cmp.Or(ref, backupArn),
		)
	}

	return out, nil
}

// DescribeDBClusterSnapshotDataGroups lists the data groups present in DB cluster snapshots.
func (b *InMemoryBackend) DescribeDBClusterSnapshotDataGroups(
	snapID, dataGroupRef string,
) ([]ClusterSnapshotDataGroup, error) {
	b.mu.RLock("DescribeDBClusterSnapshotDataGroups")
	defer b.mu.RUnlock()

	if snapID != "" && !b.clusterSnapshots.Has(normalizeID(refID(snapID))) {
		return nil, fmt.Errorf("%w: %s", ErrClusterSnapshotNotFound, snapID)
	}
	out := make([]ClusterSnapshotDataGroup, 0)
	for _, s := range b.clusterSnapshots.All() {
		if snapID != "" && !idEqual(s.DBClusterSnapshotIdentifier, refID(snapID)) {
			continue
		}
		for _, d := range b.dataGroups.All() {
			if !idEqual(d.ClusterID, s.DBClusterIdentifier) || d.CreateTime.After(s.SnapshotCreateTime) {
				continue
			}
			if dataGroupRef != "" && d.Identifier != refID(dataGroupRef) {
				continue
			}
			out = append(out, ClusterSnapshotDataGroup{
				SnapshotCreateTime: s.SnapshotCreateTime,
				ClusterID:          s.DBClusterIdentifier,
				SnapshotID:         s.DBClusterSnapshotIdentifier,
				DataGroupID:        d.Identifier,
				DataGroupName:      d.Name,
				KmsKeyID:           d.KmsKeyID,
				EncryptionType:     d.EncryptionType,
				EncryptionContext:  maps.Clone(d.EncryptionContext),
			})
		}
	}
	if len(out) == 0 && dataGroupRef != "" {
		return nil, fmt.Errorf("%w: no matching data group in cluster snapshot", ErrClusterSnapshotDataGroupNotFound)
	}

	return out, nil
}

func (b *InMemoryBackend) deleteDataGroupsForClusterLocked(clusterID string) {
	for _, d := range b.dataGroups.All() {
		if idEqual(d.ClusterID, clusterID) {
			b.dataGroups.Delete(dataGroupKey(d))
			delete(b.tags, d.Arn)
		}
	}
}
