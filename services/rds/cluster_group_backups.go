package rds

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
)

// GroupMemberInterval records when a cluster belonged to a DB cluster group.
type GroupMemberInterval struct {
	Start                 time.Time `json:"start"`
	End                   time.Time `json:"end,omitzero"`
	ClusterIdentifier     string    `json:"clusterIdentifier"`
	ClusterResourceID     string    `json:"clusterResourceId"`
	EngineVersion         string    `json:"engineVersion,omitempty"`
	KmsKeyID              string    `json:"kmsKeyId,omitempty"`
	StorageEncryptionType string    `json:"storageEncryptionType"`
	EnableIAMAuth         bool      `json:"enableIamAuth,omitempty"`
}

// DBClusterGroupAutomatedBackup is the automated-backup record of a DB cluster group.
type DBClusterGroupAutomatedBackup struct {
	GroupCreateTime       time.Time             `json:"groupCreateTime"`
	RetiredAt             time.Time             `json:"retiredAt,omitzero"`
	RestoreEarliest       time.Time             `json:"-"`
	RestoreLatest         time.Time             `json:"-"`
	ResourceID            string                `json:"resourceId"`
	GroupIdentifier       string                `json:"groupIdentifier"`
	GroupArn              string                `json:"groupArn"`
	Arn                   string                `json:"arn"`
	Engine                string                `json:"engine"`
	PreferredBackupWindow string                `json:"preferredBackupWindow"`
	Status                string                `json:"status"`
	Region                string                `json:"-"`
	Members               []GroupMemberInterval `json:"members,omitempty"`
	BackupRetentionPeriod int                   `json:"backupRetentionPeriod"`
}

// GroupMemberSnapshot is one member cluster captured in a DB cluster group snapshot.
type GroupMemberSnapshot struct {
	ClusterIdentifier     string `json:"clusterIdentifier"`
	ClusterResourceID     string `json:"clusterResourceId"`
	EngineVersion         string `json:"engineVersion,omitempty"`
	KmsKeyID              string `json:"kmsKeyId,omitempty"`
	StorageEncryptionType string `json:"storageEncryptionType"`
	ClusterSnapshotID     string `json:"clusterSnapshotId"`
}

// DBClusterGroupSnapshot is a manual snapshot of a DB cluster group.
type DBClusterGroupSnapshot struct {
	CreateTime            time.Time             `json:"createTime"`
	Identifier            string                `json:"identifier"`
	Arn                   string                `json:"arn"`
	GroupIdentifier       string                `json:"groupIdentifier"`
	GroupResourceID       string                `json:"groupResourceId"`
	Engine                string                `json:"engine"`
	AdminUsername         string                `json:"adminUsername,omitempty"`
	PreferredBackupWindow string                `json:"preferredBackupWindow"`
	Status                string                `json:"status"`
	SnapshotType          string                `json:"snapshotType"`
	Members               []GroupMemberSnapshot `json:"members,omitempty"`
	BackupRetentionPeriod int                   `json:"backupRetentionPeriod"`
}

func clusterGroupSnapshotKey(v *DBClusterGroupSnapshot) string { return normalizeID(v.Identifier) }
func clusterGroupBackupKey(v *DBClusterGroupAutomatedBackup) string {
	return v.ResourceID
}

func (b *InMemoryBackend) groupBackupARN(resourceID string) string {
	return b.rdsARN("cluster-group-auto-backup", resourceID)
}

// ClusterGroupBackupARN returns the automated-backup ARN of the group with the given identifier.
func (b *InMemoryBackend) ClusterGroupBackupARN(groupID string) string {
	b.mu.RLock("ClusterGroupBackupARN")
	defer b.mu.RUnlock()

	if g, ok := b.clusterGroups.Get(normalizeID(refID(groupID))); ok {
		return b.groupBackupARN(g.ResourceID)
	}

	return ""
}

func (b *InMemoryBackend) registerGroupBackupLocked(g *DBClusterGroup) {
	b.clusterGroupBackups.Put(&DBClusterGroupAutomatedBackup{
		ResourceID:            g.ResourceID,
		GroupIdentifier:       g.Identifier,
		GroupArn:              g.Arn,
		Arn:                   b.groupBackupARN(g.ResourceID),
		Engine:                g.Engine,
		GroupCreateTime:       g.CreateTime,
		PreferredBackupWindow: g.PreferredBackupWindow,
		BackupRetentionPeriod: g.BackupRetentionPeriod,
		Status:                clusterGroupBackupActive,
	})
}

func (b *InMemoryBackend) syncGroupBackupLocked(g *DBClusterGroup) {
	if bk, ok := b.clusterGroupBackups.Get(g.ResourceID); ok {
		bk.BackupRetentionPeriod = g.BackupRetentionPeriod
		bk.PreferredBackupWindow = g.PreferredBackupWindow
	}
}

func (b *InMemoryBackend) retireGroupBackupLocked(g *DBClusterGroup, remove bool) {
	bk, ok := b.clusterGroupBackups.Get(g.ResourceID)
	if !ok {
		return
	}
	if remove {
		b.clusterGroupBackups.Delete(g.ResourceID)
		delete(b.tags, bk.Arn)

		return
	}
	bk.Status = clusterGroupBackupRetained
	bk.RetiredAt = time.Now().UTC()
}

func (b *InMemoryBackend) openMemberIntervalLocked(g *DBClusterGroup, c *DBCluster) {
	bk, ok := b.clusterGroupBackups.Get(g.ResourceID)
	if !ok {
		return
	}
	bk.Members = append(bk.Members, GroupMemberInterval{
		Start:                 time.Now().UTC().Truncate(time.Second),
		ClusterIdentifier:     c.DBClusterIdentifier,
		ClusterResourceID:     c.DBClusterResourceID,
		EngineVersion:         c.EngineVersion,
		KmsKeyID:              c.KmsKeyID,
		StorageEncryptionType: engineEncryptionType(c),
		EnableIAMAuth:         c.IAMDatabaseAuthenticationEnabled,
	})
}

func (b *InMemoryBackend) closeMemberIntervalLocked(g *DBClusterGroup, c *DBCluster) {
	bk, ok := b.clusterGroupBackups.Get(g.ResourceID)
	if !ok {
		return
	}
	for i := range bk.Members {
		m := &bk.Members[i]
		if m.End.IsZero() && m.ClusterResourceID == c.DBClusterResourceID {
			m.End = time.Now().UTC()
		}
	}
}

func (b *InMemoryBackend) backupViewLocked(bk *DBClusterGroupAutomatedBackup) DBClusterGroupAutomatedBackup {
	cp := *bk
	cp.Region = b.region
	cp.Members = slices.Clone(bk.Members)
	latest := time.Now().UTC()
	if bk.Status == clusterGroupBackupRetained {
		latest = bk.RetiredAt
	}
	cp.RestoreLatest = latest
	cp.RestoreEarliest = maxTime(bk.GroupCreateTime, latest.AddDate(0, 0, -bk.BackupRetentionPeriod))

	return cp
}

func groupBackupMatches(bk *DBClusterGroupAutomatedBackup, groupID, resourceID string) bool {
	if resourceID != "" && bk.ResourceID != resourceID {
		return false
	}

	return groupID == "" || idEqual(bk.GroupIdentifier, refID(groupID))
}

// DescribeDBClusterGroupAutomatedBackups lists group automated backups.
func (b *InMemoryBackend) DescribeDBClusterGroupAutomatedBackups(
	groupID, resourceID string,
) ([]DBClusterGroupAutomatedBackup, error) {
	b.mu.RLock("DescribeDBClusterGroupAutomatedBackups")
	defer b.mu.RUnlock()

	out := make([]DBClusterGroupAutomatedBackup, 0)
	for _, bk := range b.clusterGroupBackups.All() {
		if groupBackupMatches(bk, groupID, resourceID) {
			out = append(out, b.backupViewLocked(bk))
		}
	}
	if len(out) == 0 && (groupID != "" || resourceID != "") {
		return nil, fmt.Errorf("%w: automated backups for %s not found",
			ErrDBClusterGroupAutomatedBackupNotFound, cmp.Or(groupID, resourceID))
	}

	return out, nil
}

// DeleteDBClusterGroupAutomatedBackup removes the retained backups of a deleted DB cluster group.
func (b *InMemoryBackend) DeleteDBClusterGroupAutomatedBackup(
	resourceID string,
) (*DBClusterGroupAutomatedBackup, error) {
	b.mu.Lock("DeleteDBClusterGroupAutomatedBackup")
	defer b.mu.Unlock()

	bk, ok := b.clusterGroupBackups.Get(resourceID)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrDBClusterGroupAutomatedBackupNotFound, resourceID)
	}
	if bk.Status == clusterGroupBackupActive {
		return nil, fmt.Errorf("%w: automated backups of %s are in use by an existing DB cluster group",
			ErrInvalidDBClusterGroupAutomatedBackupState, bk.GroupIdentifier)
	}
	view := b.backupViewLocked(bk)
	view.Status = clusterGroupBackupDeleting
	b.clusterGroupBackups.Delete(resourceID)
	delete(b.tags, bk.Arn)

	return &view, nil
}

// MembersQuery selects the members returned by DescribeDBClusterGroupAutomatedBackupMembers.
type MembersQuery struct {
	RestoreToTime     time.Time
	GroupIdentifier   string
	GroupResourceID   string
	ClusterResourceID string
}

func (b *InMemoryBackend) resolveGroupBackupLocked(groupID, resourceID string) (*DBClusterGroupAutomatedBackup, error) {
	if groupID == "" && resourceID == "" {
		return nil, fmt.Errorf(
			"%w: DBClusterGroupIdentifier or DBClusterGroupResourceId is required", ErrInvalidParameterCombination,
		)
	}
	if resourceID == "" {
		g, ok := b.clusterGroups.Get(normalizeID(refID(groupID)))
		if !ok {
			return nil, fmt.Errorf("%w: DB cluster group %s not found", ErrDBClusterGroupNotFound, groupID)
		}
		resourceID = g.ResourceID
	}
	bk, ok := b.clusterGroupBackups.Get(resourceID)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrDBClusterGroupAutomatedBackupNotFound, resourceID)
	}

	return bk, nil
}

func membersAt(bk *DBClusterGroupAutomatedBackup, at time.Time, clusterResourceID string) []GroupMemberInterval {
	var out []GroupMemberInterval
	for _, m := range bk.Members {
		if m.Start.After(at) || (!m.End.IsZero() && !at.Before(m.End)) {
			continue
		}
		if clusterResourceID != "" && m.ClusterResourceID != clusterResourceID {
			continue
		}
		out = append(out, m)
	}
	slices.SortFunc(
		out,
		func(a, c GroupMemberInterval) int { return strings.Compare(a.ClusterIdentifier, c.ClusterIdentifier) },
	)

	return out
}

// DescribeDBClusterGroupAutomatedBackupMembers lists the clusters that belonged to a group at a point in time.
func (b *InMemoryBackend) DescribeDBClusterGroupAutomatedBackupMembers(
	q MembersQuery,
) ([]GroupMemberInterval, error) {
	if q.RestoreToTime.IsZero() {
		return nil, fmt.Errorf("%w: RestoreToTime is required", ErrInvalidParameter)
	}
	b.mu.RLock("DescribeDBClusterGroupAutomatedBackupMembers")
	defer b.mu.RUnlock()

	bk, err := b.resolveGroupBackupLocked(q.GroupIdentifier, q.GroupResourceID)
	if err != nil {
		return nil, err
	}
	view := b.backupViewLocked(bk)
	if q.RestoreToTime.Before(view.RestoreEarliest) || q.RestoreToTime.After(view.RestoreLatest) {
		return nil, fmt.Errorf("%w: RestoreToTime %s is outside the restore window %s to %s", ErrInvalidParameter,
			rfc(q.RestoreToTime.UTC()), rfc(view.RestoreEarliest), rfc(view.RestoreLatest))
	}

	return membersAt(bk, q.RestoreToTime.UTC(), q.ClusterResourceID), nil
}

func groupSnapshotClusterID(snapID, clusterID string) string {
	return "cgs-" + normalizeID(snapID) + "-" + normalizeID(clusterID)
}

// CreateDBClusterGroupSnapshot snapshots every member cluster of a group.
func (b *InMemoryBackend) CreateDBClusterGroupSnapshot(groupID, snapID string) (*DBClusterGroupSnapshot, error) {
	if err := validateGroupIdentifier(snapID, "DBClusterGroupSnapshotIdentifier"); err != nil {
		return nil, err
	}
	snap, err := b.planGroupSnapshot(groupID, snapID)
	if err != nil {
		return nil, err
	}
	for i := range snap.Members {
		m := &snap.Members[i]
		if _, err = b.CreateDBClusterSnapshot(m.ClusterSnapshotID, m.ClusterIdentifier); err != nil {
			b.dropMemberSnapshots(snap.Members[:i])

			return nil, err
		}
	}

	out, err := b.commitGroupSnapshot(snap)
	if err != nil {
		b.dropMemberSnapshots(snap.Members)

		return nil, err
	}

	return out, nil
}

func (b *InMemoryBackend) commitGroupSnapshot(snap *DBClusterGroupSnapshot) (*DBClusterGroupSnapshot, error) {
	b.mu.Lock("CreateDBClusterGroupSnapshot")
	defer b.mu.Unlock()

	g, ok := b.clusterGroups.Get(normalizeID(snap.GroupIdentifier))
	if !ok {
		return nil, fmt.Errorf("%w: DB cluster group %s not found", ErrDBClusterGroupNotFound, snap.GroupIdentifier)
	}
	if b.clusterGroupSnapshots.Has(normalizeID(snap.Identifier)) {
		return nil, fmt.Errorf("%w: %s", ErrDBClusterGroupSnapshotAlreadyExists, snap.Identifier)
	}
	snap.CreateTime = time.Now().UTC()
	b.clusterGroupSnapshots.Put(snap)
	if g.CopyTagsToSnapshot && len(b.tags[g.Arn]) > 0 {
		b.tags[snap.Arn] = slices.Clone(b.tags[g.Arn])
	}
	cp := *snap
	cp.Members = slices.Clone(snap.Members)

	return &cp, nil
}

func (b *InMemoryBackend) planGroupSnapshot(groupID, snapID string) (*DBClusterGroupSnapshot, error) {
	b.mu.RLock("CreateDBClusterGroupSnapshot")
	defer b.mu.RUnlock()

	g, err := b.requireAvailableGroupLocked(groupID)
	if err != nil {
		return nil, err
	}
	if b.clusterGroupSnapshots.Has(normalizeID(snapID)) {
		return nil, fmt.Errorf("%w: %s", ErrDBClusterGroupSnapshotAlreadyExists, snapID)
	}
	snap := &DBClusterGroupSnapshot{
		Identifier:            snapID,
		Arn:                   b.rdsARN("cluster-group-snapshot", snapID),
		GroupIdentifier:       g.Identifier,
		GroupResourceID:       g.ResourceID,
		Engine:                g.Engine,
		AdminUsername:         g.AdminUsername,
		PreferredBackupWindow: g.PreferredBackupWindow,
		BackupRetentionPeriod: g.BackupRetentionPeriod,
		Status:                clusterGroupStatusAvailable,
		SnapshotType:          snapshotTypeManual,
	}
	for _, c := range b.groupMembersLocked(g) {
		snap.Members = append(snap.Members, GroupMemberSnapshot{
			ClusterIdentifier:     c.DBClusterIdentifier,
			ClusterResourceID:     c.DBClusterResourceID,
			EngineVersion:         c.EngineVersion,
			KmsKeyID:              c.KmsKeyID,
			StorageEncryptionType: engineEncryptionType(c),
			ClusterSnapshotID:     groupSnapshotClusterID(snapID, c.DBClusterIdentifier),
		})
	}

	return snap, nil
}

func (b *InMemoryBackend) dropMemberSnapshots(members []GroupMemberSnapshot) {
	for _, m := range members {
		_, _ = b.DeleteDBClusterSnapshot(m.ClusterSnapshotID)
	}
}

// DeleteDBClusterGroupSnapshot removes a group snapshot and its member cluster snapshots.
func (b *InMemoryBackend) DeleteDBClusterGroupSnapshot(id string) (*DBClusterGroupSnapshot, error) {
	b.mu.Lock("DeleteDBClusterGroupSnapshot")
	snap, ok := b.clusterGroupSnapshots.Get(normalizeID(refID(id)))
	if !ok {
		b.mu.Unlock()

		return nil, fmt.Errorf("%w: %s", ErrDBClusterGroupSnapshotNotFound, id)
	}
	cp := *snap
	cp.Members = slices.Clone(snap.Members)
	cp.Status = clusterGroupStatusDeleting
	b.clusterGroupSnapshots.Delete(normalizeID(snap.Identifier))
	delete(b.tags, snap.Arn)
	b.mu.Unlock()

	b.dropMemberSnapshots(cp.Members)

	return &cp, nil
}

func groupSnapshotMatches(s *DBClusterGroupSnapshot, snapID, groupID, snapType string) bool {
	return (snapID == "" || idEqual(s.Identifier, refID(snapID))) &&
		(groupID == "" || idEqual(s.GroupIdentifier, refID(groupID))) &&
		(snapType == "" || s.SnapshotType == snapType)
}

// DescribeDBClusterGroupSnapshots lists group snapshots.
func (b *InMemoryBackend) DescribeDBClusterGroupSnapshots(
	snapID, groupID, snapType string,
) ([]DBClusterGroupSnapshot, error) {
	switch snapType {
	case "", snapshotTypeManual, "automated", "awsbackup":
	default:
		return nil, fmt.Errorf("%w: SnapshotType %q is invalid", ErrInvalidParameter, snapType)
	}
	b.mu.RLock("DescribeDBClusterGroupSnapshots")
	defer b.mu.RUnlock()

	out := make([]DBClusterGroupSnapshot, 0)
	for _, s := range b.clusterGroupSnapshots.All() {
		if !groupSnapshotMatches(s, snapID, groupID, snapType) {
			continue
		}
		cp := *s
		cp.Members = slices.Clone(s.Members)
		out = append(out, cp)
	}
	if len(out) == 0 && snapID != "" {
		return nil, fmt.Errorf("%w: %s", ErrDBClusterGroupSnapshotNotFound, snapID)
	}
	if len(out) == 0 && groupID != "" && !b.clusterGroups.Has(normalizeID(refID(groupID))) {
		return nil, fmt.Errorf("%w: DB cluster group %s not found", ErrDBClusterGroupNotFound, groupID)
	}

	return out, nil
}

const restoredSuffixLen = 5

// MemberProvisioning is per-member cluster provisioning for restored groups.
type MemberProvisioning struct {
	DBSubnetGroupName      string
	EngineLifecycleSupport string
	KmsKeyID               string
	Tags                   []Tag
	CopyTagsToSnapshot     bool
	DeletionProtection     bool
}

// MemberClusterOverride overrides provisioning for one source cluster.
type MemberClusterOverride struct {
	Provisioning          *MemberProvisioning
	SourceClusterResource string
	DBClusterIdentifier   string
}

// RestoreDBClusterGroupInput carries both group restore ops' parameters.
type RestoreDBClusterGroupInput struct {
	RestoreToTime         time.Time
	Routing               *RoutingInput
	BackupRetentionPeriod *int
	Provisioning          *MemberProvisioning
	GroupIdentifier       string
	SnapshotIdentifier    string
	SourceGroupID         string
	SourceGroupResourceID string
	AdminUsername         string
	AdminUserPassword     string
	PreferredBackupWindow string
	PreferredMaintWindow  string
	Overrides             []MemberClusterOverride
	CopyTagsToSnapshot    bool
	DeletionProtection    bool
	EnableRouting         bool
	UseLatest             bool
}

type restoreMember struct {
	source      string
	newID       string
	snapshotID  string
	engine      string
	provisioned *MemberProvisioning
	resourceID  string
}

type restorePlan struct {
	group   *DBClusterGroup
	members []restoreMember
}

func mergeProvisioning(base, over *MemberProvisioning) *MemberProvisioning {
	if over == nil {
		return base
	}
	if base == nil {
		return over
	}
	m := *base
	m.DBSubnetGroupName = cmp.Or(over.DBSubnetGroupName, m.DBSubnetGroupName)
	m.EngineLifecycleSupport = cmp.Or(over.EngineLifecycleSupport, m.EngineLifecycleSupport)
	m.KmsKeyID = cmp.Or(over.KmsKeyID, m.KmsKeyID)
	m.CopyTagsToSnapshot = over.CopyTagsToSnapshot || m.CopyTagsToSnapshot
	m.DeletionProtection = over.DeletionProtection || m.DeletionProtection
	m.Tags = append(slices.Clone(m.Tags), over.Tags...)

	return &m
}

func (b *InMemoryBackend) restoredMemberID(
	src string, groupResourceID string, taken map[string]bool,
) string {
	suffix := normalizeID(groupResourceID)
	if len(suffix) > restoredSuffixLen {
		suffix = suffix[len(suffix)-restoredSuffixLen:]
	}
	base := src + "-" + suffix
	id := base
	for n := 1; taken[normalizeID(id)] || b.clusters.Has(normalizeID(id)); n++ {
		id = fmt.Sprintf("%s-%d", base, n)
	}
	taken[normalizeID(id)] = true

	return id
}

func (b *InMemoryBackend) assignRestoreIDsLocked(plan *restorePlan, in RestoreDBClusterGroupInput) error {
	taken := map[string]bool{}
	byResource := map[string]MemberClusterOverride{}
	for _, o := range in.Overrides {
		if o.SourceClusterResource == "" {
			return fmt.Errorf(
				"%w: SourceDBClusterResourceId is required in MemberClusterOverrides",
				ErrInvalidParameter,
			)
		}
		if !slices.ContainsFunc(
			plan.members,
			func(m restoreMember) bool { return m.resourceID == o.SourceClusterResource },
		) {
			return fmt.Errorf("%w: %s is not a member of the source DB cluster group",
				ErrInvalidParameter, o.SourceClusterResource)
		}
		byResource[o.SourceClusterResource] = o
		if o.DBClusterIdentifier != "" {
			if err := validateDBClusterIdentifier(o.DBClusterIdentifier); err != nil {
				return err
			}
			if taken[normalizeID(o.DBClusterIdentifier)] || b.clusters.Has(normalizeID(o.DBClusterIdentifier)) {
				return fmt.Errorf("%w: cluster %s already exists", ErrClusterAlreadyExists, o.DBClusterIdentifier)
			}
			taken[normalizeID(o.DBClusterIdentifier)] = true
		}
	}
	for i := range plan.members {
		m := &plan.members[i]
		o := byResource[m.resourceID]
		m.newID = o.DBClusterIdentifier
		if m.newID == "" {
			m.newID = b.restoredMemberID(m.source, plan.group.ResourceID, taken)
		}
		m.provisioned = mergeProvisioning(in.Provisioning, o.Provisioning)
	}

	return nil
}

func (b *InMemoryBackend) restoreGroupRecordLocked(
	in RestoreDBClusterGroupInput, engine, adminUser, backupWindow string, retention int,
) (*DBClusterGroup, error) {
	if err := validateGroupIdentifier(in.GroupIdentifier, "DBClusterGroupIdentifier"); err != nil {
		return nil, err
	}
	if b.clusterGroups.Has(normalizeID(in.GroupIdentifier)) {
		return nil, fmt.Errorf(
			"%w: DB cluster group %s already exists",
			ErrDBClusterGroupAlreadyExists,
			in.GroupIdentifier,
		)
	}
	if in.AdminUsername != "" && adminUser != "" {
		return nil, fmt.Errorf("%w: the source already has an admin user", ErrInvalidParameterCombination)
	}
	if in.BackupRetentionPeriod != nil {
		retention = *in.BackupRetentionPeriod
	}
	if err := validateGroupRetention(retention); err != nil {
		return nil, err
	}
	if err := validateRoutingInput(in.Routing); err != nil {
		return nil, err
	}
	backup, maint, err := resolveGroupWindows(
		cmp.Or(in.PreferredBackupWindow, backupWindow), in.PreferredMaintWindow)
	if err != nil {
		return nil, err
	}
	g := b.newClusterGroupLocked(in.GroupIdentifier, engine, backup, maint, retention)
	g.AdminUsername = cmp.Or(adminUser, in.AdminUsername)
	g.CopyTagsToSnapshot = in.CopyTagsToSnapshot
	g.DeletionProtection = in.DeletionProtection
	if in.EnableRouting {
		rc := b.buildRouting(g, in.Routing)
		if err = validateRoutingEnable(
			rc,
			g.AdminUsername,
			cmp.Or(in.AdminUserPassword, passwordOnFile(g)),
		); err != nil {
			return nil, err
		}
		g.Routing, g.RoutingEnabled = rc, true
	}

	return g, nil
}

// RestoreDBClusterGroupFromSnapshot restores a DB cluster group from a group snapshot.
func (b *InMemoryBackend) RestoreDBClusterGroupFromSnapshot(in RestoreDBClusterGroupInput) (*DBClusterGroup, error) {
	plan, err := b.planRestoreFromSnapshot(in)
	if err != nil {
		return nil, err
	}

	return b.executeGroupRestore(plan, func(m restoreMember, opts DBClusterOptions) (*DBCluster, error) {
		return b.RestoreDBClusterFromSnapshot(m.newID, m.snapshotID, m.engine, opts)
	})
}

func (b *InMemoryBackend) planRestoreFromSnapshot(in RestoreDBClusterGroupInput) (*restorePlan, error) {
	if in.SnapshotIdentifier == "" {
		return nil, fmt.Errorf("%w: DBClusterGroupSnapshotIdentifier is required", ErrInvalidParameter)
	}
	b.mu.Lock("RestoreDBClusterGroupFromSnapshot")
	defer b.mu.Unlock()

	snap, ok := b.clusterGroupSnapshots.Get(normalizeID(refID(in.SnapshotIdentifier)))
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrDBClusterGroupSnapshotNotFound, in.SnapshotIdentifier)
	}
	if snap.Status != clusterGroupStatusAvailable {
		return nil, fmt.Errorf("%w: %s is %s", ErrInvalidDBClusterGroupSnapshotState, snap.Identifier, snap.Status)
	}
	g, err := b.restoreGroupRecordLocked(
		in, snap.Engine, snap.AdminUsername, snap.PreferredBackupWindow, snap.BackupRetentionPeriod)
	if err != nil {
		return nil, err
	}
	plan := &restorePlan{group: g}
	for _, m := range snap.Members {
		plan.members = append(plan.members, restoreMember{
			source: m.ClusterIdentifier, resourceID: m.ClusterResourceID,
			snapshotID: m.ClusterSnapshotID, engine: snap.Engine,
		})
	}
	if err = b.assignRestoreIDsLocked(plan, in); err != nil {
		return nil, err
	}
	b.reserveRestoredGroupLocked(g)

	return plan, nil
}

func (b *InMemoryBackend) reserveRestoredGroupLocked(g *DBClusterGroup) {
	g.Status = clusterGroupStatusCreating
	b.clusterGroups.Put(g)
	b.registerGroupBackupLocked(g)
}

// RestoreDBClusterGroupToPointInTime restores a DB cluster group to a point in time.
func (b *InMemoryBackend) RestoreDBClusterGroupToPointInTime(in RestoreDBClusterGroupInput) (*DBClusterGroup, error) {
	plan, err := b.planRestorePIT(in)
	if err != nil {
		return nil, err
	}

	return b.executeGroupRestore(plan, func(m restoreMember, opts DBClusterOptions) (*DBCluster, error) {
		opts.RestoreTime = in.RestoreToTime.UTC()
		opts.UseLatestRestorableTime = in.UseLatest

		return b.RestoreDBClusterToPointInTime(m.newID, m.source, opts)
	})
}

func (b *InMemoryBackend) planRestorePIT(in RestoreDBClusterGroupInput) (*restorePlan, error) {
	if in.UseLatest == !in.RestoreToTime.IsZero() {
		return nil, fmt.Errorf(
			"%w: specify exactly one of RestoreToTime and UseLatestRestorableTime", ErrInvalidParameterCombination)
	}
	b.mu.Lock("RestoreDBClusterGroupToPointInTime")
	defer b.mu.Unlock()

	bk, err := b.resolveGroupBackupLocked(in.SourceGroupID, in.SourceGroupResourceID)
	if err != nil {
		return nil, err
	}
	view := b.backupViewLocked(bk)
	at := view.RestoreLatest
	if !in.UseLatest {
		at = in.RestoreToTime.UTC()
		if at.Before(view.RestoreEarliest) || at.After(view.RestoreLatest) {
			return nil, fmt.Errorf("%w: restore time %s is outside the restorable range %s to %s",
				ErrInvalidRestore, rfc(at), rfc(view.RestoreEarliest), rfc(view.RestoreLatest))
		}
	}
	admin := ""
	if live, ok := b.clusterGroups.Get(normalizeID(bk.GroupIdentifier)); ok && live.ResourceID == bk.ResourceID {
		admin = live.AdminUsername
	}
	g, err := b.restoreGroupRecordLocked(in, bk.Engine, admin, bk.PreferredBackupWindow, bk.BackupRetentionPeriod)
	if err != nil {
		return nil, err
	}
	plan := &restorePlan{group: g}
	for _, m := range membersAt(bk, at, "") {
		if !b.clusters.Has(normalizeID(m.ClusterIdentifier)) {
			return nil, fmt.Errorf("%w: source cluster %s no longer exists", ErrInvalidRestore, m.ClusterIdentifier)
		}
		plan.members = append(plan.members, restoreMember{
			source: m.ClusterIdentifier, resourceID: m.ClusterResourceID, engine: bk.Engine,
		})
	}
	if err = b.assignRestoreIDsLocked(plan, in); err != nil {
		return nil, err
	}
	b.reserveRestoredGroupLocked(g)

	return plan, nil
}

func memberOptions(p *MemberProvisioning) DBClusterOptions {
	if p == nil {
		return DBClusterOptions{}
	}

	return DBClusterOptions{
		DBSubnetGroupName:      p.DBSubnetGroupName,
		EngineLifecycleSupport: p.EngineLifecycleSupport,
		KmsKeyID:               p.KmsKeyID,
		CopyTagsToSnapshot:     p.CopyTagsToSnapshot,
		DeletionProtection:     p.DeletionProtection,
		DeletionProtectionSet:  true,
	}
}

func (b *InMemoryBackend) executeGroupRestore(
	plan *restorePlan,
	restore func(restoreMember, DBClusterOptions) (*DBCluster, error),
) (*DBClusterGroup, error) {
	created := make([]restoreMember, 0, len(plan.members))
	for _, m := range plan.members {
		if _, err := restore(m, memberOptions(m.provisioned)); err != nil {
			b.abortGroupRestore(plan.group, created)

			return nil, err
		}
		created = append(created, m)
	}

	b.mu.Lock("RestoreDBClusterGroup")
	defer b.mu.Unlock()

	g, ok := b.clusterGroups.Get(normalizeID(plan.group.Identifier))
	if !ok || g.ResourceID != plan.group.ResourceID {
		return nil, fmt.Errorf("%w: DB cluster group %s not found", ErrDBClusterGroupNotFound, plan.group.Identifier)
	}
	for _, m := range created {
		if c, exists := b.clusters.Get(normalizeID(m.newID)); exists {
			b.joinGroupLocked(g, c, minGroupUpgradeWave)
			if m.provisioned != nil && len(m.provisioned.Tags) > 0 {
				b.tags[c.DBClusterArn] = slices.Clone(m.provisioned.Tags)
			}
		}
	}
	g.Status = clusterGroupStatusAvailable

	return b.viewGroupLocked(g), nil
}

func (b *InMemoryBackend) abortGroupRestore(g *DBClusterGroup, created []restoreMember) {
	for _, m := range created {
		_, _ = b.DeleteDBClusterWithOptions(m.newID, true, "", true)
	}
	b.mu.Lock("RestoreDBClusterGroupAbort")
	defer b.mu.Unlock()
	b.retireGroupBackupLocked(g, true)
	b.clusterGroups.Delete(normalizeID(g.Identifier))
	delete(b.tags, g.Arn)
}
