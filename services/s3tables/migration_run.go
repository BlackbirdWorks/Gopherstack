package s3tables

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/iceberg"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

const (
	findingUnsupportedFormat = "unsupportedTableFormat"
	findingUnsupportedColumn = "unsupportedColumnType"
	findingUnmatchedField    = "unmatchedSourceField"
	findingUnsupportedFile   = "unsupportedFileFormat"
	policyFail               = "fail"
	maxMigrationStages       = 8
)

func (b *InMemoryBackend) setMigrationState(m *TableMigration, state string, at time.Time) {
	m.State = state
	m.StateUpdatedAt = at.UTC()
}

func (b *InMemoryBackend) failMigration(m *TableMigration, at time.Time, code, detail string) {
	m.FailureCode, m.FailureDetail = code, detail
	b.setMigrationState(m, migStateFailed, at)
}

// advanceMigration moves a migration through its stages according to the elapsed clock time.
func (b *InMemoryBackend) advanceMigration(m *TableMigration) {
	now := b.now()

	for range maxMigrationStages {
		if m.State == migStatePendingReview {
			if now.Sub(m.StateUpdatedAt) >= migrationReviewWindow {
				b.failMigration(m, m.StateUpdatedAt.Add(migrationReviewWindow), failInternalError,
					"The migration was not continued or cancelled within 30 days of its review.")
			}

			return
		}

		due := m.StateUpdatedAt.Add(migrationStageDelay)
		if isTerminalMigration(m.State) || now.Before(due) {
			return
		}

		switch m.State {
		case migStateNew:
			b.setMigrationState(m, migStatePlanning, due)
		case migStatePlanning:
			b.planMigration(m, due)
		case migStateQueued:
			b.startMigrating(m, due)
		case migStateMigrating:
			b.finishMigration(m, due)
		case migStateCancelling:
			b.setMigrationState(m, migStateCancelled, due)
		}
	}
}

func (b *InMemoryBackend) resolveSource(m *TableMigration) (*SourceTable, string, string) {
	src := b.source()
	if src == nil {
		return nil, failSourceNotSupport, "No migration source is available."
	}

	t, err := src.GlueTable(b.region, m.Source.CatalogID, m.Source.DatabaseName, m.Source.TableName)

	switch {
	case errors.Is(err, ErrSourceNotFound):
		return nil, failResourceNotFound, fmt.Sprintf("Glue table %s.%s was not found.",
			m.Source.DatabaseName, m.Source.TableName)
	case err != nil:
		return nil, failInternalError, err.Error()
	}

	return t, "", ""
}

func sourceColumnSpecs(t *SourceTable) []iceberg.ColumnSpec {
	specs := make([]iceberg.ColumnSpec, 0, len(t.Columns)+len(t.PartitionKeys))

	for _, c := range append(append([]SourceColumn{}, t.Columns...), t.PartitionKeys...) {
		specs = append(specs, iceberg.ColumnSpec{Name: c.Name, Type: c.Type, Comment: c.Comment})
	}

	return specs
}

func policyOf(data map[string]any, key, def string) string {
	pol, _ := data["migrationPolicies"].(map[string]any)
	if v, ok := pol[key].(string); ok && v != "" {
		return v
	}

	return def
}

func destinationSchemaNames(dest map[string]any) map[string]bool {
	schema, _ := dest["schema"].(map[string]any)
	if schema == nil {
		return nil
	}

	names := map[string]bool{}

	for _, f := range asMapSlice(schema[metaKeyFields]) {
		if n, ok := f["name"].(string); ok {
			names[n] = true
		}
	}

	return names
}

func tableFindings(m *TableMigration, t *SourceTable) map[string]int64 {
	out := map[string]int64{}

	if !strings.EqualFold(t.Format, "parquet") {
		out[findingUnsupportedFormat] = 1
	}

	if _, err := iceberg.SchemaFromColumns(sourceColumnSpecs(t)); err != nil {
		out[findingUnsupportedColumn] = 1
	}

	if names := destinationSchemaNames(m.Destination); names != nil &&
		policyOf(m.DataMigration, "unmatchedSourceFieldsPolicy", policyFail) == policyFail {
		for _, c := range append(append([]SourceColumn{}, t.Columns...), t.PartitionKeys...) {
			if !names[c.Name] {
				out[findingUnmatchedField]++
			}
		}
	}

	return out
}

func isDataObject(o SourceObject) bool {
	base := o.Key[strings.LastIndexByte(o.Key, '/')+1:]

	return base != "" && !strings.HasPrefix(base, "_") && !strings.HasPrefix(base, ".")
}

func objectFindings(t *SourceTable) (map[string]int64, int64) {
	out := map[string]int64{}

	var valid int64

	for _, o := range t.Objects {
		switch {
		case !isDataObject(o):
		case strings.HasSuffix(o.Key, ".parquet"):
			valid++
		default:
			out[findingUnsupportedFile]++
		}
	}

	return out, valid
}

func (b *InMemoryBackend) planMigration(m *TableMigration, at time.Time) {
	t, code, detail := b.resolveSource(m)
	if t == nil {
		b.failMigration(m, at, code, detail)

		return
	}

	tf := tableFindings(m, t)

	var of map[string]int64

	of, m.ObjectsPlanned = objectFindings(t)
	if len(tf) > 0 {
		m.ObjectsPlanned = 0
	}

	m.ObjectsScanned, m.PartitionCount = int64(len(t.Objects)), t.Partitions

	for name, f := range map[string]map[string]int64{reportTable: tf, reportObjectCompat: of} {
		if err := b.writeReport(m, name, f); err != nil {
			b.failMigration(m, at, failReportBucket, err.Error())

			return
		}
	}

	m.PlanRecorded = true
	m.HasValidPlan = len(tf) == 0 && len(of) == 0

	switch {
	case m.Review:
		b.setMigrationState(m, migStatePendingReview, at)
	case !m.HasValidPlan:
		b.failInvalidPlan(m, at, tf)
	default:
		b.setMigrationState(m, migStateQueued, at)
	}
}

func (b *InMemoryBackend) failInvalidPlan(m *TableMigration, at time.Time, tf map[string]int64) {
	if len(tf) > 0 {
		b.failMigration(
			m,
			at,
			failTableCompat,
			"The source table is not compatible; see the table compatibility report.",
		)

		return
	}

	b.failMigration(m, at, failObjectCompat, "Source objects are not compatible; see the object compatibility report.")
}

func (b *InMemoryBackend) writeReport(m *TableMigration, name string, findings map[string]int64) error {
	bucket, _ := m.MigrationOutput["bucket"].(string)
	prefixes, _ := m.MigrationOutput["prefixes"].(map[string]any)

	prefix, _ := prefixes[name].(string)
	if prefix == "" {
		prefix = "table-migration/" + name
	}

	key := strings.TrimSuffix(prefix, "/") + "/" + m.MigrationID + ".json"

	body, err := json.Marshal(map[string]any{
		"migrationId":    m.MigrationID,
		keyType:          m.Type,
		"report":         name,
		"source":         m.Source,
		"objectsScanned": m.ObjectsScanned,
		"objectsPlanned": m.ObjectsPlanned,
		"findings":       findings,
	}, jsonx.V1())
	if err != nil {
		return err
	}

	src := b.source()
	if src == nil {
		return errNoReportWriter
	}

	if err = src.WriteReport(b.region, bucket, key, body); err != nil {
		return fmt.Errorf("write report to bucket %q: %w", bucket, err)
	}

	h := newChecksumHash("CRC64NVME")
	_, _ = h.Write(body)

	if m.Reports == nil {
		m.Reports = map[string]MigrationReport{}
	}

	m.Reports[name] = MigrationReport{Key: key, Prefix: prefix, Checksum: checksumB64(h), InvalidFindings: findings}

	return nil
}

var (
	errNoReportWriter    = errors.New("no report writer is available")
	errSourceUnavailable = errors.New("migration source unavailable")
)

func (b *InMemoryBackend) startMigrating(m *TableMigration, at time.Time) {
	if !m.HasValidPlan {
		tf := map[string]int64{}
		if t, _, _ := b.resolveSource(m); t != nil {
			tf = tableFindings(m, t)
		}

		b.failInvalidPlan(m, at, tf)

		return
	}

	if m.Type == migTypeStart {
		if err := b.createMigrationTable(m); err != nil {
			b.failMigration(m, at, failInternalError, err.Error())

			return
		}
	}

	b.setMigrationState(m, migStateMigrating, at)
}

func (b *InMemoryBackend) createMigrationTable(m *TableMigration) error {
	t, code, detail := b.resolveSource(m)
	if t == nil {
		return fmt.Errorf("%w: %s (%s)", errSourceUnavailable, detail, code)
	}

	meta, err := migrationMetadata(m.Destination, t)
	if err != nil {
		return err
	}

	opts := CreateTableOptions{Metadata: meta, Tags: stringMap(m.Destination["tags"])}
	if enc, ok := m.Destination["encryptionConfiguration"].(map[string]any); ok {
		opts.Encryption = enc
	}

	if sc, ok := m.Destination["storageClassConfiguration"].(map[string]any); ok {
		opts.StorageClass = storageClassFromConfig(sc)
	}

	table, err := b.createTableLocked(m.TableBucketARN, splitNamespace(m.Namespace), m.Name, "ICEBERG", opts)
	if err != nil {
		return err
	}

	applyMigrationMaintenance(table, m.DataMigration)

	if len(opts.Tags) > 0 {
		b.tags[table.ARN] = opts.Tags
	}

	b.replicateLocked(table, b.bucketReplicationRulesLocked(table.TableBucketARN))
	m.TableARN = table.ARN

	return nil
}

func stringMap(v any) map[string]string {
	raw, _ := v.(map[string]any)
	out := make(map[string]string, len(raw))

	for k, val := range raw {
		if s, ok := val.(string); ok {
			out[k] = s
		}
	}

	return out
}

func applyMigrationMaintenance(t *Table, data map[string]any) {
	settings, _ := data["maintenanceSettings"].(map[string]any)

	for _, kind := range []string{maintenanceTypeIcebergCompaction, maintenanceTypeIcebergSnapshotManagement} {
		cfg, ok := settings[kind].(map[string]any)
		if !ok {
			continue
		}

		t.MaintenanceConfiguration[kind] = map[string]any{
			keyStatusField: statusEnabled,
			keySettings:    map[string]any{kind: cfg},
		}
	}
}

func (b *InMemoryBackend) finishMigration(m *TableMigration, at time.Time) {
	if err := b.writeReport(m, reportObjectMigration, map[string]int64{}); err != nil {
		b.failMigration(m, at, failReportBucket, err.Error())

		return
	}

	m.ObjectsMigrated = m.ObjectsPlanned
	b.setMigrationState(m, migStateSucceeded, at)
}

func migrationTableProperties() map[string]string {
	return map[string]string{
		"compressionCodec":   "write.parquet.compression-codec",
		"writeFormat":        "write.format.default",
		"dictionaryEncoding": "write.parquet.enable.dictionary",
	}
}

// migrationMetadata builds the CreateTable metadata for a migrated table from the destination settings and source.
func migrationMetadata(dest map[string]any, t *SourceTable) (map[string]any, error) {
	ice := map[string]any{}

	if schema, ok := dest["schema"].(map[string]any); ok {
		ice["schemaV2"] = schema
	} else {
		derived, spec, err := derivedSchema(t)
		if err != nil {
			return nil, err
		}

		ice["schemaV2"], ice["partitionSpec"] = derived, spec
	}

	if order, ok := dest["icebergSortOrder"].(map[string]any); ok {
		ice["writeOrder"] = order
	}

	if props := migrationProps(dest); len(props) > 0 {
		ice["properties"] = props
	}

	return map[string]any{metaKeyIceberg: ice}, nil
}

func migrationProps(dest map[string]any) map[string]any {
	src, _ := dest["properties"].(map[string]any)
	props := map[string]any{}

	for k, name := range migrationTableProperties() {
		if v, ok := src[k]; ok {
			props[name] = fmt.Sprint(v)
		}
	}

	if v, ok := src["icebergFormatVersion"]; ok {
		props["format-version"] = fmt.Sprint(v)
	}

	return props
}

func derivedSchema(t *SourceTable) (map[string]any, map[string]any, error) {
	schema, err := iceberg.SchemaFromColumns(sourceColumnSpecs(t))
	if err != nil {
		return nil, nil, err
	}

	raw, err := json.Marshal(schema, jsonx.V1())
	if err != nil {
		return nil, nil, err
	}

	var schemaMap map[string]any
	if err = json.Unmarshal(raw, &schemaMap, jsonx.V1()); err != nil {
		return nil, nil, err
	}

	fields := make([]any, 0, len(t.PartitionKeys))

	for i, pk := range t.PartitionKeys {
		fields = append(fields, map[string]any{
			keyName: pk.Name, keyTransform: "identity", keySourceID: len(t.Columns) + i + 1,
			"field-id": firstPartitionFieldID + i,
		})
	}

	return schemaMap, map[string]any{"spec-id": 0, metaKeyFields: fields}, nil
}
