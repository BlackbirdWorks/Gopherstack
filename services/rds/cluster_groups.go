package rds

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
)

const (
	groupBackupWindowStart      = "03:00"
	clusterGroupStatusAvailable = "available"
	clusterGroupStatusCreating  = "creating"
	clusterGroupStatusDeleting  = "deleting"

	clusterGroupBackupActive   = "active"
	clusterGroupBackupRetained = "retained"
	clusterGroupBackupDeleting = "deleting"

	routingStatusAvailable = "available"

	minGroupUpgradeWave      = 1
	maxGroupUpgradeWave      = 10
	minWindowMinutes         = 30
	minutesPerDay            = 24 * 60
	minutesPerHour           = 60
	minutesPerWeek           = 7 * minutesPerDay
	defaultGroupBackupDays   = 1
	groupBackupWindowDefault = groupBackupWindowStart + "-03:30"
)

var (
	backupWindowRegex      = regexp.MustCompile(`^([01]\d|2[0-3]):([0-5]\d)-([01]\d|2[0-3]):([0-5]\d)$`)
	maintenanceWindowRegex = regexp.MustCompile(
		`^(?i:(mon|tue|wed|thu|fri|sat|sun)):([01]\d|2[0-3]):([0-5]\d)-` +
			`(?i:(mon|tue|wed|thu|fri|sat|sun)):([01]\d|2[0-3]):([0-5]\d)$`,
	)
)

// RoutingEndpointConfig is the routing endpoint of a DB cluster group.
type RoutingEndpointConfig struct {
	Parameters          map[string]string `json:"parameters,omitempty"`
	NetworkType         string            `json:"networkType,omitempty"`
	Endpoint            string            `json:"endpoint,omitempty"`
	ReaderEndpoint      string            `json:"readerEndpoint,omitempty"`
	Status              string            `json:"status,omitempty"`
	VpcSecurityGroupIDs []string          `json:"vpcSecurityGroupIds,omitempty"`
	VpcSubnetIDs        []string          `json:"vpcSubnetIds,omitempty"`
	Port                int               `json:"port,omitempty"`
}

// DBClusterGroup groups Aurora DB clusters for coordinated backup and upgrade.
type DBClusterGroup struct {
	CreateTime             time.Time              `json:"createTime"`
	EarliestRestorableTime time.Time              `json:"-"`
	LatestRestorableTime   time.Time              `json:"-"`
	Routing                *RoutingEndpointConfig `json:"routing,omitempty"`
	Identifier             string                 `json:"identifier"`
	Arn                    string                 `json:"arn"`
	ResourceID             string                 `json:"resourceId"`
	Engine                 string                 `json:"engine"`
	AdminUsername          string                 `json:"adminUsername,omitempty"`
	PreferredBackupWindow  string                 `json:"preferredBackupWindow"`
	PreferredMaintWindow   string                 `json:"preferredMaintenanceWindow"`
	Status                 string                 `json:"status"`
	PendingEngineVersion   string                 `json:"pendingEngineVersion,omitempty"`
	MinEngineVersion       string                 `json:"-"`
	MaxEngineVersion       string                 `json:"-"`
	MemberARNs             []string               `json:"-"`
	BackupRetentionPeriod  int                    `json:"backupRetentionPeriod"`
	CopyTagsToSnapshot     bool                   `json:"copyTagsToSnapshot,omitempty"`
	DeletionProtection     bool                   `json:"deletionProtection,omitempty"`
	RoutingEnabled         bool                   `json:"routingEnabled,omitempty"`
}

// RoutingInput is the user-supplied RoutingEndpointConfiguration.
type RoutingInput struct {
	Parameters          map[string]string
	NetworkType         string
	VpcSecurityGroupIDs []string
	VpcSubnetIDs        []string
}

// CreateDBClusterGroupInput carries CreateDBClusterGroup parameters.
type CreateDBClusterGroupInput struct {
	Routing               *RoutingInput
	Identifier            string
	Engine                string
	AdminUsername         string
	AdminUserPassword     string
	PreferredBackupWindow string
	PreferredMaintWindow  string
	BackupRetentionPeriod int
	CopyTagsToSnapshot    bool
	DeletionProtection    bool
	EnableRouting         bool
}

// ModifyDBClusterGroupInput carries ModifyDBClusterGroup parameters; nil pointers are unchanged.
type ModifyDBClusterGroupInput struct {
	BackupRetentionPeriod *int
	CopyTagsToSnapshot    *bool
	DeletionProtection    *bool
	EnableRouting         *bool
	Routing               *RoutingInput
	Identifier            string
	AdminUsername         string
	AdminUserPassword     string
	EngineVersion         string
	PreferredBackupWindow string
	PreferredMaintWindow  string
	ApplyImmediately      bool
}

func clusterGroupKey(v *DBClusterGroup) string { return normalizeID(v.Identifier) }

func refID(ref string) string { return rdsIDFromARN(ref) }

func validateGroupIdentifier(id, field string) error {
	if id == "" {
		return fmt.Errorf("%w: %s is required", ErrInvalidParameter, field)
	}
	if len(id) > maxDBIdentifierLen || !dbClusterIDRegex.MatchString(id) {
		return fmt.Errorf("%w: %s %q is invalid", ErrInvalidParameter, field, id)
	}

	return nil
}

func parseBackupWindow(w string) (int, int, error) {
	m := backupWindowRegex.FindStringSubmatch(w)
	if m == nil {
		return 0, 0, fmt.Errorf("%w: PreferredBackupWindow %q must be hh24:mi-hh24:mi", ErrInvalidParameter, w)
	}
	start := atoiOrZero(m[1])*minutesPerHour + atoiOrZero(m[2])
	end := atoiOrZero(m[3])*minutesPerHour + atoiOrZero(m[4])
	length := (end - start + minutesPerDay) % minutesPerDay
	if length < minWindowMinutes {
		return 0, 0, fmt.Errorf(
			"%w: PreferredBackupWindow must be at least %d minutes",
			ErrInvalidParameter,
			minWindowMinutes,
		)
	}

	return start, length, nil
}

func parseMaintenanceWindow(w string) (int, int, error) {
	m := maintenanceWindowRegex.FindStringSubmatch(w)
	if m == nil {
		return 0, 0, fmt.Errorf(
			"%w: PreferredMaintenanceWindow %q must be ddd:hh24:mi-ddd:hh24:mi", ErrInvalidParameter, w,
		)
	}
	day := func(s string) int { return slices.Index(weekDays(), strings.ToLower(s)) }
	start := day(m[1])*minutesPerDay + atoiOrZero(m[2])*minutesPerHour + atoiOrZero(m[3])
	end := day(m[4])*minutesPerDay + atoiOrZero(m[5])*minutesPerHour + atoiOrZero(m[6])
	length := (end - start + minutesPerWeek) % minutesPerWeek
	if length < minWindowMinutes {
		return 0, 0, fmt.Errorf(
			"%w: PreferredMaintenanceWindow must be at least %d minutes", ErrInvalidParameter, minWindowMinutes,
		)
	}

	return start, length, nil
}

func windowsOverlap(backup, maint string) (bool, error) {
	bs, bl, err := parseBackupWindow(backup)
	if err != nil {
		return false, err
	}
	ms, ml, err := parseMaintenanceWindow(maint)
	if err != nil {
		return false, err
	}
	for d := range 7 {
		start := d*minutesPerDay + bs
		if circularOverlap(start, bl, ms, ml) {
			return true, nil
		}
	}

	return false, nil
}

func circularOverlap(aStart, aLen, bStart, bLen int) bool {
	forward := (bStart - aStart + minutesPerWeek) % minutesPerWeek
	backward := (aStart - bStart + minutesPerWeek) % minutesPerWeek

	return forward < aLen || backward < bLen
}

func defaultMaintenanceWindow(backup string) string {
	for _, d := range weekDays() {
		cand := d + ":09:00-" + d + ":09:30"
		if overlap, err := windowsOverlap(backup, cand); err == nil && !overlap {
			return cand
		}
	}

	return "sun:09:00-sun:09:30"
}

func resolveGroupWindows(backup, maint string) (string, string, error) {
	if backup == "" {
		backup = groupBackupWindowDefault
	}
	if _, _, err := parseBackupWindow(backup); err != nil {
		return "", "", err
	}
	if maint == "" {
		maint = defaultMaintenanceWindow(backup)
	}
	overlap, err := windowsOverlap(backup, maint)
	if err != nil {
		return "", "", err
	}
	if overlap {
		return "", "", fmt.Errorf(
			"%w: PreferredBackupWindow must not overlap PreferredMaintenanceWindow", ErrInvalidParameter,
		)
	}

	return backup, maint, nil
}

func validateGroupEngine(engine string) error {
	if engine != engineAuroraMySQL && engine != engineAuroraPostgresql {
		return fmt.Errorf("%w: Engine must be aurora-mysql or aurora-postgresql", ErrInvalidParameter)
	}

	return nil
}

func validateGroupRetention(days int) error {
	if days < minClusterBackupRetention || days > maxClusterBackupRetention {
		return fmt.Errorf("%w: BackupRetentionPeriod must be between %d and %d",
			ErrInvalidParameter, minClusterBackupRetention, maxClusterBackupRetention)
	}

	return nil
}

func validateRoutingInput(in *RoutingInput) error {
	if in == nil || in.NetworkType == "" {
		return nil
	}
	switch in.NetworkType {
	case networkTypeIPv4, "IPV6", networkTypeDual:
		return nil
	}

	return fmt.Errorf("%w: NetworkType must be IPV4, IPV6 or DUAL", ErrInvalidParameter)
}

func groupPort(engine string) int {
	if engine == engineAuroraPostgresql {
		return defaultPort
	}

	return mysqlPort
}

func (b *InMemoryBackend) buildRouting(g *DBClusterGroup, in *RoutingInput) *RoutingEndpointConfig {
	rc := g.Routing
	if rc == nil {
		rc = &RoutingEndpointConfig{
			NetworkType:    "IPV4",
			Endpoint:       fmt.Sprintf("%s.routing.%s.rds.amazonaws.com", g.Identifier, b.region),
			ReaderEndpoint: fmt.Sprintf("%s.routing-ro.%s.rds.amazonaws.com", g.Identifier, b.region),
			Port:           groupPort(g.Engine),
			Status:         routingStatusAvailable,
		}
	}
	if in != nil {
		rc.NetworkType = cmp.Or(in.NetworkType, rc.NetworkType)
		if in.Parameters != nil {
			rc.Parameters = in.Parameters
		}
		if in.VpcSecurityGroupIDs != nil {
			rc.VpcSecurityGroupIDs = in.VpcSecurityGroupIDs
		}
		if in.VpcSubnetIDs != nil {
			rc.VpcSubnetIDs = in.VpcSubnetIDs
		}
	}

	return rc
}

func validateRoutingEnable(rc *RoutingEndpointConfig, adminUser, adminPassword string) error {
	if rc == nil || len(rc.VpcSubnetIDs) == 0 {
		return fmt.Errorf(
			"%w: VpcSubnetIds in RoutingEndpointConfiguration is required when routing is enabled",
			ErrInvalidParameterCombination,
		)
	}
	if adminUser == "" || adminPassword == "" {
		return fmt.Errorf(
			"%w: AdminUsername and AdminUserPassword are required when routing is enabled",
			ErrInvalidParameterCombination,
		)
	}

	return nil
}

// CreateDBClusterGroup creates a DB cluster group and its automated-backup record.
func (b *InMemoryBackend) CreateDBClusterGroup(in CreateDBClusterGroupInput) (*DBClusterGroup, error) {
	if err := validateGroupIdentifier(in.Identifier, "DBClusterGroupIdentifier"); err != nil {
		return nil, err
	}
	if err := validateGroupEngine(in.Engine); err != nil {
		return nil, err
	}
	if (in.AdminUsername == "") != (in.AdminUserPassword == "") {
		return nil, fmt.Errorf(
			"%w: AdminUsername and AdminUserPassword must be specified together", ErrInvalidParameterCombination,
		)
	}
	if in.BackupRetentionPeriod == 0 {
		in.BackupRetentionPeriod = defaultGroupBackupDays
	}
	if err := validateGroupRetention(in.BackupRetentionPeriod); err != nil {
		return nil, err
	}
	if err := validateRoutingInput(in.Routing); err != nil {
		return nil, err
	}
	backup, maint, err := resolveGroupWindows(in.PreferredBackupWindow, in.PreferredMaintWindow)
	if err != nil {
		return nil, err
	}

	b.mu.Lock("CreateDBClusterGroup")
	defer b.mu.Unlock()

	if b.clusterGroups.Has(normalizeID(in.Identifier)) {
		return nil, fmt.Errorf("%w: DB cluster group %s already exists", ErrDBClusterGroupAlreadyExists, in.Identifier)
	}
	g := b.newClusterGroupLocked(in.Identifier, in.Engine, backup, maint, in.BackupRetentionPeriod)
	g.AdminUsername = in.AdminUsername
	g.CopyTagsToSnapshot = in.CopyTagsToSnapshot
	g.DeletionProtection = in.DeletionProtection
	if in.EnableRouting {
		rc := b.buildRouting(g, in.Routing)
		if err = validateRoutingEnable(rc, in.AdminUsername, in.AdminUserPassword); err != nil {
			return nil, err
		}
		g.Routing, g.RoutingEnabled = rc, true
	} else if in.Routing != nil {
		g.Routing = b.buildRouting(g, in.Routing)
		g.Routing.Status = ""
	}
	b.clusterGroups.Put(g)
	b.registerGroupBackupLocked(g)

	return b.viewGroupLocked(g), nil
}

func (b *InMemoryBackend) newClusterGroupLocked(id, engine, backup, maint string, retention int) *DBClusterGroup {
	return &DBClusterGroup{
		Identifier:            id,
		Arn:                   b.rdsARN("cluster-group", id),
		ResourceID:            awsid.New("cg-"),
		Engine:                engine,
		CreateTime:            time.Now().UTC().Truncate(time.Second),
		Status:                clusterGroupStatusAvailable,
		BackupRetentionPeriod: retention,
		PreferredBackupWindow: backup,
		PreferredMaintWindow:  maint,
	}
}

// groupMembersLocked returns the clusters currently in group g, sorted by identifier.
func (b *InMemoryBackend) groupMembersLocked(g *DBClusterGroup) []*DBCluster {
	var out []*DBCluster
	for _, c := range b.clusters.All() {
		if idEqual(c.DBClusterGroupIdentifier, g.Identifier) {
			out = append(out, c)
		}
	}
	slices.SortFunc(
		out,
		func(a, c *DBCluster) int { return strings.Compare(a.DBClusterIdentifier, c.DBClusterIdentifier) },
	)

	return out
}

func compareVersions(a, b string) int {
	split := func(s string) []int {
		fields := strings.FieldsFunc(s, func(r rune) bool { return r < '0' || r > '9' })
		nums := make([]int, 0, len(fields))
		for _, f := range fields {
			n, _ := strconv.Atoi(f)
			nums = append(nums, n)
		}

		return nums
	}

	return slices.Compare(split(a), split(b))
}

func (b *InMemoryBackend) viewGroupLocked(g *DBClusterGroup) *DBClusterGroup {
	cp := *g
	if g.Routing != nil {
		rc := *g.Routing
		cp.Routing = &rc
	}
	members := b.groupMembersLocked(g)
	cp.MemberARNs = make([]string, 0, len(members))
	for _, c := range members {
		cp.MemberARNs = append(cp.MemberARNs, c.DBClusterArn)
		if cp.MinEngineVersion == "" || compareVersions(c.EngineVersion, cp.MinEngineVersion) < 0 {
			cp.MinEngineVersion = c.EngineVersion
		}
		if cp.MaxEngineVersion == "" || compareVersions(c.EngineVersion, cp.MaxEngineVersion) > 0 {
			cp.MaxEngineVersion = c.EngineVersion
		}
	}
	if len(members) > 0 {
		now := time.Now().UTC()
		cp.LatestRestorableTime = now
		cp.EarliestRestorableTime = maxTime(g.CreateTime, now.AddDate(0, 0, -g.BackupRetentionPeriod))
	}

	return &cp
}

// DescribeDBClusterGroups lists DB cluster groups, optionally narrowed to one identifier or ARN.
func (b *InMemoryBackend) DescribeDBClusterGroups(id string) ([]DBClusterGroup, error) {
	b.mu.RLock("DescribeDBClusterGroups")
	defer b.mu.RUnlock()

	if id != "" {
		g, ok := b.clusterGroups.Get(normalizeID(refID(id)))
		if !ok {
			return nil, fmt.Errorf("%w: DB cluster group %s not found", ErrDBClusterGroupNotFound, id)
		}

		return []DBClusterGroup{*b.viewGroupLocked(g)}, nil
	}
	out := make([]DBClusterGroup, 0, b.clusterGroups.Len())
	for _, g := range b.clusterGroups.All() {
		out = append(out, *b.viewGroupLocked(g))
	}

	return out, nil
}

func (b *InMemoryBackend) requireAvailableGroupLocked(id string) (*DBClusterGroup, error) {
	g, ok := b.clusterGroups.Get(normalizeID(refID(id)))
	if !ok {
		return nil, fmt.Errorf("%w: DB cluster group %s not found", ErrDBClusterGroupNotFound, id)
	}
	if g.Status != clusterGroupStatusAvailable {
		return nil, fmt.Errorf("%w: DB cluster group %s is %s", ErrInvalidDBClusterGroupState, id, g.Status)
	}

	return g, nil
}

func (b *InMemoryBackend) applyGroupEngineVersionLocked(g *DBClusterGroup, version string, immediately bool) {
	if version == "" {
		return
	}
	if !immediately {
		g.PendingEngineVersion = version

		return
	}
	for _, c := range b.groupMembersLocked(g) {
		c.EngineVersion = version
	}
	g.PendingEngineVersion = ""
}

func (b *InMemoryBackend) validateGroupModify(g *DBClusterGroup, in ModifyDBClusterGroupInput) error {
	if in.BackupRetentionPeriod != nil {
		if err := validateGroupRetention(*in.BackupRetentionPeriod); err != nil {
			return err
		}
		for _, c := range b.groupMembersLocked(g) {
			if *in.BackupRetentionPeriod > c.BackupRetentionPeriod {
				return fmt.Errorf(
					"%w: BackupRetentionPeriod cannot exceed that of member cluster %s",
					ErrInvalidParameterCombination, c.DBClusterIdentifier,
				)
			}
		}
	}

	return validateRoutingInput(in.Routing)
}

// ModifyDBClusterGroup updates a DB cluster group.
func (b *InMemoryBackend) ModifyDBClusterGroup(in ModifyDBClusterGroupInput) (*DBClusterGroup, error) {
	b.mu.Lock("ModifyDBClusterGroup")
	defer b.mu.Unlock()

	g, err := b.requireAvailableGroupLocked(in.Identifier)
	if err != nil {
		return nil, err
	}
	if err = b.validateGroupModify(g, in); err != nil {
		return nil, err
	}
	backup := cmp.Or(in.PreferredBackupWindow, g.PreferredBackupWindow)
	maint := cmp.Or(in.PreferredMaintWindow, g.PreferredMaintWindow)
	if backup, maint, err = resolveGroupWindows(backup, maint); err != nil {
		return nil, err
	}
	adminUser := cmp.Or(in.AdminUsername, g.AdminUsername)
	enable := g.RoutingEnabled
	if in.EnableRouting != nil {
		enable = *in.EnableRouting
	}
	if err = b.applyGroupRoutingLocked(g, in, adminUser, enable); err != nil {
		return nil, err
	}
	g.AdminUsername = adminUser
	g.PreferredBackupWindow, g.PreferredMaintWindow = backup, maint
	applyGroupScalars(g, in)
	b.applyGroupEngineVersionLocked(g, in.EngineVersion, in.ApplyImmediately)
	b.syncGroupBackupLocked(g)

	return b.viewGroupLocked(g), nil
}

func (b *InMemoryBackend) applyGroupRoutingLocked(
	g *DBClusterGroup, in ModifyDBClusterGroupInput, adminUser string, enable bool,
) error {
	if in.Routing != nil || enable {
		rc := b.buildRouting(g, in.Routing)
		if enable && (in.EnableRouting != nil || in.Routing != nil) {
			if err := validateRoutingEnable(
				rc,
				adminUser,
				cmp.Or(in.AdminUserPassword, passwordOnFile(g)),
			); err != nil {
				return err
			}
		}
		g.Routing = rc
	}
	g.RoutingEnabled = enable
	if g.Routing != nil {
		g.Routing.Status = ""
		if enable {
			g.Routing.Status = routingStatusAvailable
		}
	}

	return nil
}

func applyGroupScalars(g *DBClusterGroup, in ModifyDBClusterGroupInput) {
	if in.BackupRetentionPeriod != nil {
		g.BackupRetentionPeriod = *in.BackupRetentionPeriod
	}
	if in.CopyTagsToSnapshot != nil {
		g.CopyTagsToSnapshot = *in.CopyTagsToSnapshot
	}
	if in.DeletionProtection != nil {
		g.DeletionProtection = *in.DeletionProtection
	}
}

// passwordOnFile reports a placeholder when the group already has an admin user; passwords are never stored.
func passwordOnFile(g *DBClusterGroup) string {
	if g.AdminUsername != "" {
		return "stored"
	}

	return ""
}

// DeleteDBClusterGroup deletes a group that has no members.
func (b *InMemoryBackend) DeleteDBClusterGroup(id string, deleteAutomatedBackups bool) (*DBClusterGroup, error) {
	b.mu.Lock("DeleteDBClusterGroup")
	defer b.mu.Unlock()

	g, err := b.requireAvailableGroupLocked(id)
	if err != nil {
		return nil, err
	}
	if g.DeletionProtection {
		return nil, fmt.Errorf(
			"%w: DB cluster group %s has deletion protection enabled", ErrInvalidParameterCombination, id,
		)
	}
	if len(b.groupMembersLocked(g)) > 0 {
		return nil, fmt.Errorf("%w: DB cluster group %s still has member clusters", ErrInvalidDBClusterGroupState, id)
	}
	out := b.viewGroupLocked(g)
	out.Status = clusterGroupStatusDeleting
	b.retireGroupBackupLocked(g, deleteAutomatedBackups)
	b.clusterGroups.Delete(normalizeID(g.Identifier))
	delete(b.tags, g.Arn)

	return out, nil
}

func (b *InMemoryBackend) joinGroupLocked(g *DBClusterGroup, c *DBCluster, wave int) {
	c.DBClusterGroupIdentifier = g.Identifier
	c.DBClusterGroupUpgradeWave = wave
	b.openMemberIntervalLocked(g, c)
}

func (b *InMemoryBackend) leaveGroupLocked(c *DBCluster) {
	if c.DBClusterGroupIdentifier == "" {
		return
	}
	if g, ok := b.clusterGroups.Get(normalizeID(c.DBClusterGroupIdentifier)); ok {
		b.closeMemberIntervalLocked(g, c)
	}
	c.DBClusterGroupIdentifier = ""
	c.DBClusterGroupUpgradeWave = 0
}

// AddDBClusterToDBClusterGroup adds a cluster to a group.
func (b *InMemoryBackend) AddDBClusterToDBClusterGroup(groupID, clusterID string, wave int) error {
	if wave == 0 {
		wave = minGroupUpgradeWave
	}
	if wave < minGroupUpgradeWave || wave > maxGroupUpgradeWave {
		return fmt.Errorf("%w: DBClusterGroupUpgradeWave must be between %d and %d",
			ErrInvalidParameter, minGroupUpgradeWave, maxGroupUpgradeWave)
	}

	b.mu.Lock("AddDBClusterToDBClusterGroup")
	defer b.mu.Unlock()

	g, err := b.requireAvailableGroupLocked(groupID)
	if err != nil {
		return err
	}
	c, ok := b.clusters.Get(normalizeID(refID(clusterID)))
	if !ok {
		return fmt.Errorf("%w: cluster %s not found", ErrClusterNotFound, clusterID)
	}
	switch {
	case c.DBClusterGroupIdentifier != "":
		return fmt.Errorf("%w: cluster %s is already a member of DB cluster group %s",
			ErrInvalidDBClusterStateFault, clusterID, c.DBClusterGroupIdentifier)
	case c.Status != instanceStatusAvailable:
		return fmt.Errorf("%w: cluster %s is %s", ErrInvalidDBClusterStateFault, clusterID, c.Status)
	case c.Engine != g.Engine:
		return fmt.Errorf("%w: cluster engine %s does not match group engine %s",
			ErrInvalidParameterCombination, c.Engine, g.Engine)
	case c.BackupRetentionPeriod < g.BackupRetentionPeriod:
		return fmt.Errorf("%w: cluster backup retention is below the group's %d days",
			ErrInvalidParameterCombination, g.BackupRetentionPeriod)
	}
	b.joinGroupLocked(g, c, wave)

	return nil
}

// RemoveDBClusterFromDBClusterGroup removes a cluster from a group.
func (b *InMemoryBackend) RemoveDBClusterFromDBClusterGroup(groupID, clusterID string) error {
	b.mu.Lock("RemoveDBClusterFromDBClusterGroup")
	defer b.mu.Unlock()

	g, err := b.requireAvailableGroupLocked(groupID)
	if err != nil {
		return err
	}
	c, ok := b.clusters.Get(normalizeID(refID(clusterID)))
	if !ok {
		return fmt.Errorf("%w: cluster %s not found", ErrClusterNotFound, clusterID)
	}
	if !idEqual(c.DBClusterGroupIdentifier, g.Identifier) {
		return fmt.Errorf("%w: cluster %s is not a member of DB cluster group %s",
			ErrInvalidDBClusterStateFault, clusterID, groupID)
	}
	b.leaveGroupLocked(c)

	return nil
}

func applyClusterGroupWave(c *DBCluster, wave int) error {
	if wave == 0 {
		return nil
	}
	if wave < minGroupUpgradeWave || wave > maxGroupUpgradeWave {
		return fmt.Errorf("%w: DBClusterGroupUpgradeWave must be between %d and %d",
			ErrInvalidParameter, minGroupUpgradeWave, maxGroupUpgradeWave)
	}
	if c.DBClusterGroupIdentifier == "" {
		return fmt.Errorf("%w: cluster %s is not a member of a DB cluster group",
			ErrInvalidDBClusterStateFault, c.DBClusterIdentifier)
	}
	c.DBClusterGroupUpgradeWave = wave

	return nil
}

func engineEncryptionType(c *DBCluster) string {
	switch {
	case c.KmsKeyID != "":
		return "sse-kms"
	case c.StorageEncrypted:
		return "sse-rds"
	default:
		return "none"
	}
}

func weekDays() []string { return []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"} }
