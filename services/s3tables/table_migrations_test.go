package s3tables_test

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	s3tablessdk "github.com/aws/aws-sdk-go-v2/service/s3tables"
	s3tablestypes "github.com/aws/aws-sdk-go-v2/service/s3tables/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/s3tables"
)

type fakeMigrationSource struct {
	tables  map[string]*s3tables.SourceTable
	reports map[string][]byte
	badBkt  string
	mu      sync.Mutex
}

func (f *fakeMigrationSource) GlueTable(_, _, db, table string) (*s3tables.SourceTable, error) {
	if t, ok := f.tables[db+"."+table]; ok {
		return t, nil
	}

	return nil, s3tables.ErrSourceNotFound
}

var errNoBucket = errors.New("NoSuchBucket")

func (f *fakeMigrationSource) WriteReport(_, bucket, key string, body []byte) error {
	if bucket == f.badBkt {
		return errNoBucket
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	f.reports[bucket+"/"+key] = body

	return nil
}

type fakeClock struct {
	now time.Time
	mu  sync.Mutex
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.now = c.now.Add(d)
}

type migrationFixture struct {
	client    *s3tablessdk.Client
	src       *fakeMigrationSource
	clock     *fakeClock
	bucketARN string
}

func parquetSource() *s3tables.SourceTable {
	return &s3tables.SourceTable{
		Location: "s3://data/orders", Format: "parquet", Partitions: 2,
		Columns:       []s3tables.SourceColumn{{Name: "id", Type: "bigint"}, {Name: "note", Type: "string"}},
		PartitionKeys: []s3tables.SourceColumn{{Name: "dt", Type: "string"}},
		Objects: []s3tables.SourceObject{
			{Key: "orders/dt=1/a.parquet", Size: 10}, {Key: "orders/dt=2/b.parquet", Size: 10},
			{Key: "orders/_SUCCESS", Size: 0},
		},
	}
}

func newMigrationFixture(t *testing.T) *migrationFixture {
	t.Helper()

	h := newRealClientHandler()
	clock := &fakeClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	h.Backend.SetClock(clock.Now)

	src := &fakeMigrationSource{
		reports: map[string][]byte{}, badBkt: "missing-bucket",
		tables: map[string]*s3tables.SourceTable{
			"sales.orders": parquetSource(),
			"sales.csv":    {Format: "other", Columns: []s3tables.SourceColumn{{Name: "id", Type: "int"}}},
			"sales.mixed": {
				Format: "parquet", Columns: []s3tables.SourceColumn{{Name: "id", Type: "int"}},
				Objects: []s3tables.SourceObject{{Key: "m/a.parquet"}, {Key: "m/b.csv"}},
			},
		},
	}
	h.SetMigrationSource(src)

	client := newTestS3TablesClient(t, h)
	ctx := t.Context()

	b, err := client.CreateTableBucket(ctx, &s3tablessdk.CreateTableBucketInput{Name: aws.String("mig-bucket")})
	require.NoError(t, err)

	_, err = client.CreateNamespace(ctx, &s3tablessdk.CreateNamespaceInput{
		TableBucketARN: b.Arn, Namespace: []string{"ns"},
	})
	require.NoError(t, err)

	return &migrationFixture{client: client, src: src, clock: clock, bucketARN: aws.ToString(b.Arn)}
}

func (f *migrationFixture) start(t *testing.T, srcTable, dest string, review bool, bucket string) (
	*s3tablessdk.StartTableMigrationOutput, error,
) {
	t.Helper()

	return f.client.StartTableMigration(t.Context(), &s3tablessdk.StartTableMigrationInput{
		DestinationTable: &s3tablestypes.DestinationTable{
			TableBucketARN: aws.String(f.bucketARN), Namespace: aws.String("ns"), Name: aws.String(dest),
		},
		MigrationOutput:     &s3tablestypes.MigrationOutputConfiguration{Bucket: aws.String(bucket)},
		RoleARN:             aws.String("arn:aws:iam::123456789012:role/migrate"),
		Source:              &s3tablestypes.SourceConfigurationMemberGlueTable{Value: glueRef(srcTable)},
		SourceType:          s3tablestypes.MigrationSourceTypeGlueTable,
		ReviewMigrationPlan: review,
	})
}

func glueRef(name string) s3tablestypes.GlueTableSource {
	return s3tablestypes.GlueTableSource{
		CatalogId: aws.String("123456789012"), DatabaseName: aws.String("sales"), TableName: aws.String(name),
	}
}

func (f *migrationFixture) state(t *testing.T, id string) *s3tablessdk.GetTableMigrationOutput {
	t.Helper()

	out, err := f.client.GetTableMigration(
		t.Context(),
		&s3tablessdk.GetTableMigrationInput{MigrationId: aws.String(id)},
	)
	require.NoError(t, err)

	return out
}

func (f *migrationFixture) advanceTo(t *testing.T, id string, want s3tablestypes.MigrationState) {
	t.Helper()

	for range 20 {
		f.clock.Advance(250 * time.Millisecond)

		if f.state(t, id).State == want {
			return
		}
	}

	require.Equal(t, want, f.state(t, id).State)
}

func TestTableMigrationLifecycle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		run  func(t *testing.T, f *migrationFixture)
		name string
	}{
		{name: "succeeds", run: testMigrationSucceeds},
		{name: "review_then_continue", run: testMigrationReview},
		{name: "cancel", run: testMigrationCancel},
		{name: "failures", run: testMigrationFailures},
		{name: "sync_and_complete", run: testMigrationSyncComplete},
		{name: "list", run: testMigrationList},
		{name: "validation", run: testMigrationValidation},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tt.run(t, newMigrationFixture(t))
		})
	}
}

func testMigrationSucceeds(t *testing.T, f *migrationFixture) {
	t.Helper()

	started, err := f.start(t, "orders", "orders_ice", false, "reports")
	require.NoError(t, err)
	assert.Equal(t, s3tablestypes.MigrationStateNew, started.State)

	id := aws.ToString(started.MigrationId)
	f.advanceTo(t, id, s3tablestypes.MigrationStateSucceeded)

	got := f.state(t, id)
	assert.Equal(t, s3tablestypes.MigrationTypeStart, got.Type)
	assert.Equal(t, "orders_ice", aws.ToString(got.Name))
	assert.True(t, aws.ToBool(got.HasValidPlan))
	assert.EqualValues(t, 3, aws.ToInt64(got.PlanningStats.ObjectsScanned))
	assert.EqualValues(t, 2, aws.ToInt64(got.PlanningStats.ObjectsPlanned))
	assert.EqualValues(t, 2, aws.ToInt64(got.PlanningStats.PartitionCount))
	assert.EqualValues(t, 2, aws.ToInt64(got.MigrationStats.ObjectsMigrated))
	assert.EqualValues(t, 0, aws.ToInt64(got.MigrationStats.ObjectsPendingMigration))
	assert.Equal(t, "reports", aws.ToString(got.MigrationOutput.Bucket))
	require.NotNil(t, got.MigrationOutput.TableCompatibilityReport)
	assert.NotEmpty(t, aws.ToString(got.MigrationOutput.TableCompatibilityReport.ChecksumCRC64NVME))
	require.NotNil(t, got.MigrationOutput.ObjectMigrationReport)
	assert.Contains(t, f.src.reports, "reports/"+aws.ToString(got.MigrationOutput.ObjectMigrationReport.Key))

	tbl, err := f.client.GetTable(t.Context(), &s3tablessdk.GetTableInput{TableArn: got.TableARN})
	require.NoError(t, err)
	assert.Equal(t, "orders_ice", aws.ToString(tbl.Name))

	byTable, err := f.client.GetTableMigration(t.Context(), &s3tablessdk.GetTableMigrationInput{TableARN: got.TableARN})
	require.NoError(t, err)
	assert.Equal(t, id, aws.ToString(byTable.MigrationId))
}

func testMigrationReview(t *testing.T, f *migrationFixture) {
	t.Helper()

	started, err := f.start(t, "orders", "reviewed", true, "reports")
	require.NoError(t, err)

	id := aws.ToString(started.MigrationId)
	f.advanceTo(t, id, s3tablestypes.MigrationStatePendingReview)
	f.clock.Advance(time.Hour)
	assert.Equal(t, s3tablestypes.MigrationStatePendingReview, f.state(t, id).State)

	_, err = f.client.UpdateTableMigration(t.Context(), &s3tablessdk.UpdateTableMigrationInput{
		MigrationId: aws.String(id), RequestedState: s3tablestypes.MigrationRequestedStateQueued,
	})
	require.NoError(t, err)

	f.advanceTo(t, id, s3tablestypes.MigrationStateSucceeded)

	_, err = f.client.UpdateTableMigration(t.Context(), &s3tablessdk.UpdateTableMigrationInput{
		MigrationId: aws.String(id), RequestedState: s3tablestypes.MigrationRequestedStateQueued,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ConflictException")
}

func testMigrationCancel(t *testing.T, f *migrationFixture) {
	t.Helper()

	started, err := f.start(t, "orders", "cancelled_tbl", true, "reports")
	require.NoError(t, err)

	id := aws.ToString(started.MigrationId)
	f.advanceTo(t, id, s3tablestypes.MigrationStatePendingReview)

	out, err := f.client.UpdateTableMigration(t.Context(), &s3tablessdk.UpdateTableMigrationInput{
		MigrationId: aws.String(id), RequestedState: s3tablestypes.MigrationRequestedStateCancelled,
	})
	require.NoError(t, err)
	assert.Equal(t, s3tablestypes.MigrationStateCancelling, out.State)

	f.advanceTo(t, id, s3tablestypes.MigrationStateCancelled)

	_, err = f.client.UpdateTableMigration(t.Context(), &s3tablessdk.UpdateTableMigrationInput{
		MigrationId: aws.String(id), RequestedState: s3tablestypes.MigrationRequestedStateCancelled,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ConflictException")
}

func testMigrationFailures(t *testing.T, f *migrationFixture) {
	t.Helper()

	tests := []struct {
		name, source, bucket string
		code                 s3tablestypes.MigrationFailureCode
	}{
		{"missing_source", "nope", "reports", s3tablestypes.MigrationFailureCodeResourceNotFound},
		{"not_parquet", "csv", "reports", s3tablestypes.MigrationFailureCodeTableCompatibilityReport},
		{"mixed_objects", "mixed", "reports", s3tablestypes.MigrationFailureCodeObjectCompatibilityReport},
		{"report_bucket", "orders", "missing-bucket", s3tablestypes.MigrationFailureCodeReportBucketNotSupported},
	}

	for _, tt := range tests {
		started, err := f.start(t, tt.source, "fail_"+tt.name, false, tt.bucket)
		require.NoError(t, err, tt.name)

		id := aws.ToString(started.MigrationId)
		f.advanceTo(t, id, s3tablestypes.MigrationStateFailed)

		got := f.state(t, id)
		require.NotNil(t, got.FailureReason, tt.name)
		assert.Equal(t, tt.code, got.FailureReason.Code, tt.name)
	}
}

func testMigrationSyncComplete(t *testing.T, f *migrationFixture) {
	t.Helper()

	started, err := f.start(t, "orders", "synced", false, "reports")
	require.NoError(t, err)

	id := aws.ToString(started.MigrationId)
	f.advanceTo(t, id, s3tablestypes.MigrationStateSucceeded)

	tableARN := f.state(t, id).TableARN
	syncIn := &s3tablessdk.SyncTableMigrationInput{
		TableARN:        tableARN,
		RoleARN:         aws.String("arn:aws:iam::123456789012:role/migrate"),
		MigrationOutput: &s3tablestypes.MigrationOutputConfiguration{Bucket: aws.String("reports")},
	}

	syncOut, err := f.client.SyncTableMigration(t.Context(), syncIn)
	require.NoError(t, err)
	assert.NotEqual(t, id, aws.ToString(syncOut.MigrationId))

	_, err = f.client.SyncTableMigration(t.Context(), syncIn)
	require.Error(t, err, "sync while one is running")
	assert.Contains(t, err.Error(), "ConflictException")

	_, err = f.client.CompleteTableMigration(t.Context(), &s3tablessdk.CompleteTableMigrationInput{TableARN: tableARN})
	require.Error(t, err, "complete while sync runs")

	f.advanceTo(t, aws.ToString(syncOut.MigrationId), s3tablestypes.MigrationStateSucceeded)

	latest, err := f.client.GetTableMigration(t.Context(), &s3tablessdk.GetTableMigrationInput{TableARN: tableARN})
	require.NoError(t, err)
	assert.Equal(t, s3tablestypes.MigrationTypeSync, latest.Type)

	_, err = f.client.CompleteTableMigration(t.Context(), &s3tablessdk.CompleteTableMigrationInput{TableARN: tableARN})
	require.NoError(t, err)

	_, err = f.client.SyncTableMigration(t.Context(), syncIn)
	require.Error(t, err, "sync after complete")
	assert.Contains(t, err.Error(), "ConflictException")
}

func testMigrationList(t *testing.T, f *migrationFixture) {
	t.Helper()

	ids := make([]string, 0, 3)

	for _, name := range []string{"l1", "l2", "l3"} {
		s, err := f.start(t, "orders", name, false, "reports")
		require.NoError(t, err)

		ids = append(ids, aws.ToString(s.MigrationId))
	}

	for _, id := range ids {
		f.advanceTo(t, id, s3tablestypes.MigrationStateSucceeded)
	}

	all, err := f.client.ListTableMigrations(t.Context(), &s3tablessdk.ListTableMigrationsInput{
		TableBucketARN: aws.String(f.bucketARN), MaxResults: aws.Int32(2),
	})
	require.NoError(t, err)
	require.Len(t, all.Migrations, 2)
	assert.Equal(t, ids[2], aws.ToString(all.Migrations[0].MigrationId))
	require.NotNil(t, all.NextToken)

	rest, err := f.client.ListTableMigrations(t.Context(), &s3tablessdk.ListTableMigrationsInput{
		TableBucketARN: aws.String(f.bucketARN), NextToken: all.NextToken,
	})
	require.NoError(t, err)
	require.Len(t, rest.Migrations, 1)

	one, err := f.client.ListTableMigrations(t.Context(), &s3tablessdk.ListTableMigrationsInput{
		TableBucketARN: aws.String(f.bucketARN), Namespace: aws.String("ns"), Name: aws.String("l2"),
		State: s3tablestypes.MigrationStateSucceeded, HasValidPlan: aws.Bool(true),
	})
	require.NoError(t, err)
	require.Len(t, one.Migrations, 1)
	assert.Equal(t, ids[1], aws.ToString(one.Migrations[0].MigrationId))

	none, err := f.client.ListTableMigrations(t.Context(), &s3tablessdk.ListTableMigrationsInput{
		TableBucketARN: aws.String(f.bucketARN), HasValidPlan: aws.Bool(false),
	})
	require.NoError(t, err)
	assert.Empty(t, none.Migrations)
}

func testMigrationValidation(t *testing.T, f *migrationFixture) {
	t.Helper()

	ctx := t.Context()

	_, err := f.client.GetTableMigration(ctx, &s3tablessdk.GetTableMigrationInput{
		MigrationId: aws.String("a"), TableARN: aws.String("b"),
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "BadRequestException")

	_, err = f.client.GetTableMigration(ctx, &s3tablessdk.GetTableMigrationInput{MigrationId: aws.String("nope")})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "NotFoundException")

	_, err = f.client.ListTableMigrations(ctx, &s3tablessdk.ListTableMigrationsInput{
		Name: aws.String("x"),
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "BadRequestException")

	_, err = f.start(t, "orders", "dup", false, "reports")
	require.NoError(t, err)

	_, err = f.start(t, "orders", "dup", false, "reports")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ConflictException")

	_, err = f.client.StartTableMigration(ctx, &s3tablessdk.StartTableMigrationInput{
		DestinationTable: &s3tablestypes.DestinationTable{
			TableBucketARN: aws.String(f.bucketARN), Namespace: aws.String("ghost"), Name: aws.String("t"),
		},
		MigrationOutput: &s3tablestypes.MigrationOutputConfiguration{Bucket: aws.String("reports")},
		RoleARN:         aws.String("arn:aws:iam::123456789012:role/migrate"),
		Source:          &s3tablestypes.SourceConfigurationMemberGlueTable{Value: glueRef("orders")},
		SourceType:      s3tablestypes.MigrationSourceTypeGlueTable,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "NotFoundException")

	_, err = f.client.SyncTableMigration(ctx, &s3tablessdk.SyncTableMigrationInput{
		TableARN:        aws.String("arn:aws:s3tables:us-east-1:123456789012:bucket/x/table/ns/gone"),
		RoleARN:         aws.String("arn:aws:iam::123456789012:role/migrate"),
		MigrationOutput: &s3tablestypes.MigrationOutputConfiguration{Bucket: aws.String("reports")},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "NotFoundException")
}
