package s3tables

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/blackbirdworks/gopherstack/pkgs/awserr"
	"github.com/blackbirdworks/gopherstack/pkgs/page"
)

// Migration states, mirroring types.MigrationState.
const (
	migStateNew           = "new"
	migStatePlanning      = "planning"
	migStatePendingReview = "pendingReview"
	migStateQueued        = "queued"
	migStateMigrating     = "migrating"
	migStateSucceeded     = "succeeded"
	migStateFailed        = "failed"
	migStateCancelling    = "cancelling"
	migStateCancelled     = "cancelled"

	migTypeStart = "start"
	migTypeSync  = "sync"

	sourceTypeGlueTable = "glueTable"

	failResourceNotFound  = "resourceNotFound"
	failSourceNotSupport  = "sourceNotSupported"
	failTableCompat       = "tableCompatibilityReport"
	failObjectCompat      = "objectCompatibilityReport"
	failReportBucket      = "reportBucketNotSupported"
	failInternalError     = "internalError"
	reportTable           = "tableCompatibilityReport"
	reportObjectCompat    = "objectCompatibilityReport"
	reportObjectMigration = "objectMigrationReport"

	migrationStageDelay   = 200 * time.Millisecond
	migrationReviewWindow = 30 * 24 * time.Hour
	defaultMaxMigrations  = 100
	maxMigrationsLimit    = 1000
)

// ErrSourceNotFound is returned by a MigrationSource when the source table does not exist.
var ErrSourceNotFound = errors.New("migration source not found")

// ErrMigrationNotFound is returned when a migration cannot be located.
var ErrMigrationNotFound = awserr.New("NotFoundException", awserr.ErrNotFound)

// ErrMigrationConflict is returned when a migration cannot move to the requested state.
var ErrMigrationConflict = awserr.New("ConflictException", awserr.ErrConflict)

// ErrInvalidMigration is returned for a malformed migration request.
var ErrInvalidMigration = awserr.New("BadRequestException", awserr.ErrInvalidParameter)

// SourceColumn is one column of a migration source table.
type SourceColumn struct {
	Name    string
	Type    string
	Comment string
}

// SourceObject is one data object under a migration source table.
type SourceObject struct {
	Key  string
	Size int64
}

// SourceTable is the resolved definition of a migration source.
type SourceTable struct {
	Location      string
	Format        string
	Columns       []SourceColumn
	PartitionKeys []SourceColumn
	Objects       []SourceObject
	Partitions    int64
}

// MigrationSource resolves migration sources and receives migration reports.
type MigrationSource interface {
	GlueTable(region, catalogID, database, table string) (*SourceTable, error)
	WriteReport(region, bucket, key string, body []byte) error
}

// SourceRef identifies a Glue table.
type SourceRef struct {
	CatalogID    string `json:"catalogId,omitempty"`
	DatabaseName string `json:"databaseName"`
	TableName    string `json:"tableName"`
}

// MigrationReport is the overview of a report written to the migration output bucket.
type MigrationReport struct {
	InvalidFindings map[string]int64 `json:"invalidFindings,omitempty"`
	Key             string           `json:"key"`
	Prefix          string           `json:"prefix"`
	Checksum        string           `json:"checksum"`
}

// TableMigration is one Glue table migration (start or sync) into an S3 table.
type TableMigration struct {
	CreatedAt       time.Time                  `json:"createdAt"`
	StateUpdatedAt  time.Time                  `json:"stateUpdatedAt"`
	Destination     map[string]any             `json:"destination,omitempty"`
	DataMigration   map[string]any             `json:"dataMigration,omitempty"`
	MigrationOutput map[string]any             `json:"migrationOutput,omitempty"`
	Reports         map[string]MigrationReport `json:"reports,omitempty"`
	Source          SourceRef                  `json:"source"`
	MigrationID     string                     `json:"migrationID"`
	Type            string                     `json:"type"`
	State           string                     `json:"state"`
	TableBucketARN  string                     `json:"tableBucketARN"`
	Namespace       string                     `json:"namespace"`
	Name            string                     `json:"name"`
	TableARN        string                     `json:"tableARN,omitempty"`
	RoleARN         string                     `json:"roleARN"`
	SourceType      string                     `json:"sourceType"`
	FailureCode     string                     `json:"failureCode,omitempty"`
	FailureDetail   string                     `json:"failureDetail,omitempty"`
	ObjectsScanned  int64                      `json:"objectsScanned"`
	ObjectsPlanned  int64                      `json:"objectsPlanned"`
	PartitionCount  int64                      `json:"partitionCount"`
	ObjectsMigrated int64                      `json:"objectsMigrated"`
	Seq             int64                      `json:"seq"`
	Review          bool                       `json:"review,omitempty"`
	HasValidPlan    bool                       `json:"hasValidPlan,omitempty"`
	PlanRecorded    bool                       `json:"planRecorded,omitempty"`
	Completed       bool                       `json:"completed,omitempty"`
}

// StartMigrationParams carries the validated StartTableMigration input.
type StartMigrationParams struct {
	Destination     map[string]any
	DataMigration   map[string]any
	MigrationOutput map[string]any
	Source          SourceRef
	RoleARN         string
	SourceType      string
	Review          bool
}

// ListMigrationsParams carries ListTableMigrations filters and paging.
type ListMigrationsParams struct {
	HasValidPlan   *bool
	TableARN       string
	TableBucketARN string
	Namespace      string
	Name           string
	State          string
	NextToken      string
	MaxResults     int
}

// SetMigrationSource wires the resolver used to read migration sources and write reports.
func (h *Handler) SetMigrationSource(s MigrationSource) {
	h.migrationSource = s
	h.Backend.setMigrationSource(s)
}

func (b *InMemoryBackend) setMigrationSource(s MigrationSource) { b.migrationSource.Store(&s) }

// SetClock overrides the clock that drives migration state progression.
func (b *InMemoryBackend) SetClock(now func() time.Time) { b.clock.Store(&now) }

func (b *InMemoryBackend) now() time.Time {
	if c := b.clock.Load(); c != nil && *c != nil {
		return (*c)()
	}

	return time.Now()
}

func (b *InMemoryBackend) source() MigrationSource {
	if s := b.migrationSource.Load(); s != nil {
		return *s
	}

	return nil
}

// lockForMigrations takes every backend lock in documented order and returns the matching unlock.
func (b *InMemoryBackend) lockForMigrations(op string) func() {
	b.muBuckets.RLock(op)
	b.muNamespaces.Lock(op)
	b.muTables.Lock(op)
	b.muState.Lock(op)

	return func() {
		b.muState.Unlock()
		b.muTables.Unlock()
		b.muNamespaces.Unlock()
		b.muBuckets.RUnlock()
	}
}

func isTerminalMigration(state string) bool {
	return state == migStateSucceeded || state == migStateFailed || state == migStateCancelled
}

func (b *InMemoryBackend) nextMigrationSeq() int64 {
	var maxSeq int64
	for _, m := range b.tableMigrations.All() {
		maxSeq = max(maxSeq, m.Seq)
	}

	return maxSeq + 1
}

func (b *InMemoryBackend) newMigration(typ string, now time.Time) *TableMigration {
	return &TableMigration{
		MigrationID:    uuid.NewString(),
		Type:           typ,
		State:          migStateNew,
		CreatedAt:      now.UTC(),
		StateUpdatedAt: now.UTC(),
		Seq:            b.nextMigrationSeq(),
	}
}

// StartTableMigration records a migration of a Glue table into a new S3 table.
func (b *InMemoryBackend) StartTableMigration(p StartMigrationParams) (*TableMigration, error) {
	defer b.lockForMigrations("StartTableMigration")()

	bucketARN, _ := p.Destination["tableBucketARN"].(string)
	ns, _ := p.Destination["namespace"].(string)
	name, _ := p.Destination["name"].(string)

	if err := validateTableOrNamespaceName(name); err != nil {
		return nil, err
	}

	if !b.tableBuckets.Has(bucketARN) {
		return nil, fmt.Errorf("%w: table bucket %q not found", ErrTableBucketNotFound, bucketARN)
	}

	if !b.namespaces.Has(namespaceKey(bucketARN, ns)) {
		return nil, fmt.Errorf("%w: namespace %q not found in bucket %s", ErrNamespaceNotFound, ns, bucketARN)
	}

	if _, exists := b.tableByComposite(bucketARN, ns, name); exists {
		return nil, fmt.Errorf("%w: table %q already exists in namespace %s", ErrTableAlreadyExists, name, ns)
	}

	if b.activeMigrationInto(bucketARN, ns, name) != nil {
		return nil, fmt.Errorf("%w: a migration into table %q is already in progress", ErrMigrationConflict, name)
	}

	m := b.newMigration(migTypeStart, b.now())
	m.TableBucketARN, m.Namespace, m.Name = bucketARN, ns, name
	m.Destination, m.DataMigration, m.MigrationOutput = p.Destination, p.DataMigration, p.MigrationOutput
	m.Source, m.RoleARN, m.SourceType, m.Review = p.Source, p.RoleARN, p.SourceType, p.Review
	b.tableMigrations.Put(m)

	return cloneMigration(m), nil
}

func (b *InMemoryBackend) activeMigrationInto(bucketARN, ns, name string) *TableMigration {
	for _, m := range b.tableMigrations.All() {
		if m.TableBucketARN == bucketARN && m.Namespace == ns && m.Name == name && !isTerminalMigration(m.State) {
			return m
		}
	}

	return nil
}

// latestMigrationFor returns the most recent migration into the table ARN.
func (b *InMemoryBackend) latestMigrationFor(tableArn string) *TableMigration {
	var latest *TableMigration

	for _, m := range b.tableMigrations.All() {
		if m.TableARN == tableArn && (latest == nil || m.Seq > latest.Seq) {
			latest = m
		}
	}

	return latest
}

func (b *InMemoryBackend) resolveMigration(migrationID, tableArn string) (*TableMigration, error) {
	switch {
	case migrationID != "" && tableArn != "":
		return nil, fmt.Errorf("%w: specify either migrationId or tableARN, not both", ErrInvalidMigration)
	case migrationID != "":
		m, ok := b.tableMigrations.Get(migrationID)
		if !ok {
			return nil, fmt.Errorf("%w: migration %q not found", ErrMigrationNotFound, migrationID)
		}

		return m, nil
	case tableArn != "":
		m := b.latestMigrationFor(tableArn)
		if m == nil {
			return nil, fmt.Errorf("%w: table %q has no migration", ErrMigrationNotFound, tableArn)
		}

		return m, nil
	}

	return nil, fmt.Errorf("%w: either migrationId or tableARN is required", ErrInvalidMigration)
}

// GetTableMigration returns a migration by ID or by destination table ARN.
func (b *InMemoryBackend) GetTableMigration(migrationID, tableArn string) (*TableMigration, error) {
	defer b.lockForMigrations("GetTableMigration")()

	m, err := b.resolveMigration(migrationID, tableArn)
	if err != nil {
		return nil, err
	}

	b.advanceMigration(m)

	return cloneMigration(m), nil
}

// ListTableMigrations lists migrations newest first, once their plan has been recorded.
func (b *InMemoryBackend) ListTableMigrations(p ListMigrationsParams) (page.Page[*TableMigration], error) {
	if err := page.ValidateToken(p.NextToken); err != nil {
		return page.Page[*TableMigration]{}, fmt.Errorf("%w: invalid nextToken", ErrInvalidMigration)
	}

	if err := validateListMigrationsScope(p); err != nil {
		return page.Page[*TableMigration]{}, err
	}

	defer b.lockForMigrations("ListTableMigrations")()

	all := b.tableMigrations.All()
	out := make([]*TableMigration, 0, len(all))

	for _, m := range all {
		b.advanceMigration(m)

		if migrationMatches(m, p) {
			out = append(out, cloneMigration(m))
		}
	}

	slices.SortFunc(out, func(a, c *TableMigration) int { return int(c.Seq - a.Seq) })

	return page.New(out, p.NextToken, p.MaxResults, defaultMaxMigrations), nil
}

func validateListMigrationsScope(p ListMigrationsParams) error {
	switch {
	case p.TableARN != "" && p.TableBucketARN != "":
		return fmt.Errorf("%w: specify either tableARN or tableBucketARN, not both", ErrInvalidMigration)
	case p.Name != "" && (p.TableBucketARN == "" || p.Namespace == ""):
		return fmt.Errorf("%w: name requires tableBucketARN and namespace", ErrInvalidMigration)
	case p.Namespace != "" && p.TableBucketARN == "":
		return fmt.Errorf("%w: namespace requires tableBucketARN", ErrInvalidMigration)
	}

	return nil
}

func migrationMatches(m *TableMigration, p ListMigrationsParams) bool {
	switch {
	case !m.PlanRecorded,
		p.State != "" && m.State != p.State,
		p.HasValidPlan != nil && m.HasValidPlan != *p.HasValidPlan,
		p.TableARN != "" && m.TableARN != p.TableARN,
		p.TableBucketARN != "" && m.TableBucketARN != p.TableBucketARN,
		p.Namespace != "" && m.Namespace != p.Namespace,
		p.Name != "" && m.Name != p.Name:
		return false
	}

	return true
}

// UpdateTableMigration continues a migration waiting for review or cancels it.
func (b *InMemoryBackend) UpdateTableMigration(migrationID, tableArn, requested string) (*TableMigration, error) {
	defer b.lockForMigrations("UpdateTableMigration")()

	m, err := b.resolveMigration(migrationID, tableArn)
	if err != nil {
		return nil, err
	}

	b.advanceMigration(m)

	switch requested {
	case migStateQueued:
		if m.State != migStatePendingReview {
			return nil, fmt.Errorf("%w: migration is %s, not pendingReview", ErrMigrationConflict, m.State)
		}

		b.setMigrationState(m, migStateQueued, b.now())
	case "cancelled":
		if isTerminalMigration(m.State) || m.State == migStateCancelling {
			return nil, fmt.Errorf("%w: migration is already %s", ErrMigrationConflict, m.State)
		}

		b.cancelMigrationLocked(m)
	default:
		return nil, fmt.Errorf("%w: requestedState must be queued or cancelled", ErrInvalidMigration)
	}

	b.advanceMigration(m)

	return cloneMigration(m), nil
}

func (b *InMemoryBackend) cancelMigrationLocked(m *TableMigration) {
	if m.Type == migTypeStart && m.TableARN != "" {
		b.tables.Delete(m.TableARN)
		b.tableChannels.Delete(m.TableARN)
		m.TableARN = ""
	}

	b.setMigrationState(m, migStateCancelling, b.now())
}

// SyncTableMigration starts a sync migration into a table that already has a migration.
func (b *InMemoryBackend) SyncTableMigration(
	tableArn, roleARN string,
	output map[string]any,
	review bool,
) (*TableMigration, error) {
	defer b.lockForMigrations("SyncTableMigration")()

	last := b.latestMigrationFor(tableArn)
	if last == nil {
		return nil, fmt.Errorf("%w: table %q has no migration", ErrMigrationNotFound, tableArn)
	}

	b.advanceMigration(last)

	if last.Completed {
		return nil, fmt.Errorf("%w: the migration of table %q is already completed", ErrMigrationConflict, tableArn)
	}

	if !isTerminalMigration(last.State) {
		return nil, fmt.Errorf("%w: a migration into table %q is already in progress", ErrMigrationConflict, tableArn)
	}

	if !b.tables.Has(tableArn) {
		return nil, fmt.Errorf("%w: table %q not found", ErrTableNotFound, tableArn)
	}

	m := b.newMigration(migTypeSync, b.now())
	m.TableBucketARN, m.Namespace, m.Name, m.TableARN = last.TableBucketARN, last.Namespace, last.Name, tableArn
	m.Destination, m.DataMigration, m.MigrationOutput = last.Destination, last.DataMigration, output
	m.Source, m.RoleARN, m.SourceType, m.Review = last.Source, roleARN, last.SourceType, review
	b.tableMigrations.Put(m)

	return cloneMigration(m), nil
}

// CompleteTableMigration ends the sync relationship with the source; the migrated table stays writable.
func (b *InMemoryBackend) CompleteTableMigration(tableArn string) error {
	defer b.lockForMigrations("CompleteTableMigration")()

	last := b.latestMigrationFor(tableArn)
	if last == nil {
		return fmt.Errorf("%w: table %q has no migration", ErrMigrationNotFound, tableArn)
	}

	b.advanceMigration(last)

	if last.State != migStateSucceeded || last.Completed {
		return fmt.Errorf("%w: the latest migration is %s", ErrMigrationConflict, last.State)
	}

	for _, m := range b.tableMigrations.All() {
		if m.TableARN == tableArn {
			m.Completed = true
		}
	}

	return nil
}

func cloneMigration(m *TableMigration) *TableMigration {
	cp := *m
	cp.Reports = make(map[string]MigrationReport, len(m.Reports))

	maps.Copy(cp.Reports, m.Reports)

	return &cp
}
