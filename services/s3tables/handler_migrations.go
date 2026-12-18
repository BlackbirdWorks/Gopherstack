package s3tables

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	"github.com/blackbirdworks/gopherstack/pkgs/logger"
)

const (
	segStartMigration    = "start-table-migration"
	segSyncMigration     = "sync-table-migration"
	segGetMigration      = "get-table-migration"
	segListMigrations    = "list-table-migrations"
	segUpdateMigration   = "update-table-migration"
	segCompleteMigration = "complete-table-migration"
	keyMigrationID       = "migrationId"
	keyTableARNQuery     = "tableARN"
	timeLayoutRFC3339    = "2006-01-02T15:04:05.999Z"
)

func isMigrationPath(path string) bool {
	for _, p := range []string{
		segStartMigration, segSyncMigration, segListMigrations, segUpdateMigration, segCompleteMigration,
	} {
		if strings.HasPrefix(path, "/"+p) {
			return true
		}
	}

	return false
}

func (h *Handler) routeMigrations(seg, method string) (string, dispatchFunc) {
	switch {
	case seg == segGetMigration && method == http.MethodGet:
		return "GetTableMigration", h.handleGetTableMigration
	case seg == segListMigrations && method == http.MethodGet:
		return "ListTableMigrations", h.handleListTableMigrations
	case method != http.MethodPost:
		return "", nil
	}

	switch seg {
	case segStartMigration:
		return opStartTableMigration, h.handleStartTableMigration
	case segSyncMigration:
		return opSyncTableMigration, h.handleSyncTableMigration
	case segUpdateMigration:
		return "UpdateTableMigration", h.handleUpdateTableMigration
	case segCompleteMigration:
		return "CompleteTableMigration", h.handleCompleteTableMigration
	}

	return "", nil
}

type startMigrationRequest struct {
	DestinationTable    map[string]any `json:"destinationTable"`
	MigrationOutput     map[string]any `json:"migrationOutput"`
	Source              map[string]any `json:"source"`
	DataMigration       map[string]any `json:"dataMigration"`
	RoleARN             string         `json:"roleARN"`
	SourceType          string         `json:"sourceType"`
	ReviewMigrationPlan bool           `json:"reviewMigrationPlan"`
}

func requireString(m map[string]any, key, path string) (string, error) {
	v, _ := m[key].(string)
	if v == "" {
		return "", fmt.Errorf("%w: %s.%s is required", errInvalidRequest, path, key)
	}

	return v, nil
}

func validateMigrationOutput(out map[string]any) error {
	if out == nil {
		return fmt.Errorf("%w: migrationOutput is required", errInvalidRequest)
	}

	_, err := requireString(out, "bucket", "migrationOutput")

	return err
}

func validateEnumValue(m map[string]any, key string, allowed ...string) error {
	v, ok := m[key].(string)
	if ok && !slices.Contains(allowed, v) {
		return fmt.Errorf("%w: %s must be one of %v, got %q", errInvalidRequest, key, allowed, v)
	}

	return nil
}

func validateDataMigration(dm map[string]any) error {
	if pol, ok := dm["migrationPolicies"].(map[string]any); ok {
		if err := validateEnumValue(pol, "incompatibleValuesPolicy", "fail", "setNull"); err != nil {
			return err
		}

		if err := validateEnumValue(pol, "unmatchedSourceFieldsPolicy", "fail", "drop"); err != nil {
			return err
		}
	}

	ms, _ := dm["maintenanceSettings"].(map[string]any)
	if comp, ok := ms["icebergCompaction"].(map[string]any); ok {
		return validateEnumValue(comp, "strategy", "auto", "binpack", "sort", "z-order")
	}

	return nil
}

func parseSource(req *startMigrationRequest) (SourceRef, error) {
	if req.SourceType != sourceTypeGlueTable {
		return SourceRef{}, fmt.Errorf("%w: sourceType must be %s", errInvalidRequest, sourceTypeGlueTable)
	}

	glue, _ := req.Source[sourceTypeGlueTable].(map[string]any)
	if glue == nil {
		return SourceRef{}, fmt.Errorf("%w: source must set the glueTable member", errInvalidRequest)
	}

	db, err := requireString(glue, "databaseName", "source.glueTable")
	if err != nil {
		return SourceRef{}, err
	}

	tbl, err := requireString(glue, "tableName", "source.glueTable")
	if err != nil {
		return SourceRef{}, err
	}

	cat, _ := glue["catalogId"].(string)

	return SourceRef{CatalogID: cat, DatabaseName: db, TableName: tbl}, nil
}

func (h *Handler) parseStartMigration(body []byte) (StartMigrationParams, error) {
	var req startMigrationRequest
	if err := json.Unmarshal(body, &req, jsonx.V1()); err != nil {
		return StartMigrationParams{}, fmt.Errorf("%w: %w", errInvalidRequest, err)
	}

	if req.DestinationTable == nil {
		return StartMigrationParams{}, fmt.Errorf("%w: destinationTable is required", errInvalidRequest)
	}

	for _, k := range []string{keyName, "namespace", "tableBucketARN"} {
		if _, err := requireString(req.DestinationTable, k, "destinationTable"); err != nil {
			return StartMigrationParams{}, err
		}
	}

	if schema, ok := req.DestinationTable["schema"].(map[string]any); ok {
		if err := validateIcebergSchemaV2(schema); err != nil {
			return StartMigrationParams{}, err
		}
	}

	if err := h.validateMigrationCommon(req.RoleARN, req.MigrationOutput, req.DataMigration); err != nil {
		return StartMigrationParams{}, err
	}

	src, err := parseSource(&req)
	if err != nil {
		return StartMigrationParams{}, err
	}

	return StartMigrationParams{
		Destination: req.DestinationTable, DataMigration: req.DataMigration, MigrationOutput: req.MigrationOutput,
		Source: src, RoleARN: req.RoleARN, SourceType: req.SourceType, Review: req.ReviewMigrationPlan,
	}, nil
}

func (h *Handler) validateMigrationCommon(roleARN string, output, dataMigration map[string]any) error {
	prefix := arn.Build("iam", "", h.AccountID, "role/")
	if !strings.HasPrefix(roleARN, prefix) || len(roleARN) == len(prefix) {
		return fmt.Errorf("%w: roleARN must be an IAM role ARN in account %s", errInvalidRequest, h.AccountID)
	}

	if err := validateMigrationOutput(output); err != nil {
		return err
	}

	return validateDataMigration(dataMigration)
}

func (h *Handler) handleStartTableMigration(ctx context.Context, _ *http.Request, body []byte) ([]byte, error) {
	p, err := h.parseStartMigration(body)
	if err != nil {
		return nil, err
	}

	m, err := h.Backend.StartTableMigration(p)
	if err != nil {
		return nil, err
	}

	logger.Load(ctx).InfoContext(ctx, "s3tables: started table migration", keyMigrationID, m.MigrationID)

	return json.Marshal(map[string]any{keyMigrationID: m.MigrationID, keyStateWire: m.State}, jsonx.V1())
}

const keyStateWire = "state"

type syncMigrationRequest struct {
	MigrationOutput     map[string]any `json:"migrationOutput"`
	RoleARN             string         `json:"roleARN"`
	TableARN            string         `json:"tableARN"`
	ReviewMigrationPlan bool           `json:"reviewMigrationPlan"`
}

func (h *Handler) handleSyncTableMigration(ctx context.Context, _ *http.Request, body []byte) ([]byte, error) {
	var req syncMigrationRequest
	if err := json.Unmarshal(body, &req, jsonx.V1()); err != nil {
		return nil, fmt.Errorf("%w: %w", errInvalidRequest, err)
	}

	if req.TableARN == "" {
		return nil, fmt.Errorf("%w: tableARN is required", errInvalidRequest)
	}

	if err := h.validateMigrationCommon(req.RoleARN, req.MigrationOutput, nil); err != nil {
		return nil, err
	}

	m, err := h.Backend.SyncTableMigration(req.TableARN, req.RoleARN, req.MigrationOutput, req.ReviewMigrationPlan)
	if err != nil {
		return nil, err
	}

	logger.Load(ctx).InfoContext(ctx, "s3tables: started table migration sync", keyMigrationID, m.MigrationID)

	return json.Marshal(map[string]any{keyMigrationID: m.MigrationID, keyStateWire: m.State}, jsonx.V1())
}

type updateMigrationRequest struct {
	RequestedState    string `json:"requestedState"`
	UpdateDescription string `json:"updateDescription"`
}

const maxUpdateDescription = 1024

func (h *Handler) handleUpdateTableMigration(ctx context.Context, r *http.Request, body []byte) ([]byte, error) {
	var req updateMigrationRequest
	if err := json.Unmarshal(body, &req, jsonx.V1()); err != nil {
		return nil, fmt.Errorf("%w: %w", errInvalidRequest, err)
	}

	if req.RequestedState == "" {
		return nil, fmt.Errorf("%w: requestedState is required", errInvalidRequest)
	}

	if len(req.UpdateDescription) > maxUpdateDescription || strings.ContainsFunc(req.UpdateDescription, isControl) {
		return nil, fmt.Errorf("%w: updateDescription is invalid", errInvalidRequest)
	}

	q := r.URL.Query()

	m, err := h.Backend.UpdateTableMigration(q.Get(keyMigrationID), q.Get(keyTableARNQuery), req.RequestedState)
	if err != nil {
		return nil, err
	}

	logger.Load(ctx).InfoContext(ctx, "s3tables: updated table migration", keyMigrationID, m.MigrationID)

	out := map[string]any{keyMigrationID: m.MigrationID, keyStateWire: m.State}
	if m.TableARN != "" {
		out[keyTableARN] = m.TableARN
	}

	return json.Marshal(out, jsonx.V1())
}

func isControl(r rune) bool { return r < ' ' || r == 0x7f }

func (h *Handler) handleCompleteTableMigration(ctx context.Context, r *http.Request, _ []byte) ([]byte, error) {
	tableArn := r.URL.Query().Get(keyTableARNQuery)
	if tableArn == "" {
		return nil, fmt.Errorf("%w: tableARN is required", errInvalidRequest)
	}

	if err := h.Backend.CompleteTableMigration(tableArn); err != nil {
		return nil, err
	}

	logger.Load(ctx).InfoContext(ctx, "s3tables: completed table migration", keyTableARN, tableArn)

	return nil, nil
}

func (h *Handler) handleGetTableMigration(_ context.Context, r *http.Request, _ []byte) ([]byte, error) {
	q := r.URL.Query()

	m, err := h.Backend.GetTableMigration(q.Get(keyMigrationID), q.Get(keyTableARNQuery))
	if err != nil {
		return nil, err
	}

	return json.Marshal(migrationWire(m), jsonx.V1())
}

func fmtTime(t time.Time) string { return t.UTC().Format(timeLayoutRFC3339) }

func migrationWire(m *TableMigration) map[string]any {
	out := map[string]any{
		keyMigrationID:        m.MigrationID,
		keyTableBucketARN:     m.TableBucketARN,
		keyNamespace:          m.Namespace,
		keyName:               m.Name,
		keyType:               m.Type,
		keyStateWire:          m.State,
		"roleARN":             m.RoleARN,
		"reviewMigrationPlan": m.Review,
		keyCreatedAt:          fmtTime(m.CreatedAt),
		"stateUpdatedAt":      fmtTime(m.StateUpdatedAt),
		"sourceType":          m.SourceType,
		"source":              map[string]any{sourceTypeGlueTable: m.Source},
		"dataMigration":       dataMigrationOverview(m.DataMigration),
		"migrationOutput":     outputOverview(m),
	}

	if m.TableARN != "" {
		out[keyTableARN] = m.TableARN
	}

	if m.FailureCode != "" {
		out["failureReason"] = map[string]any{"code": m.FailureCode, "detail": m.FailureDetail}
	}

	if m.PlanRecorded {
		out["hasValidPlan"] = m.HasValidPlan
		out["planningStats"] = map[string]any{
			"objectsScanned": m.ObjectsScanned, "objectsPlanned": m.ObjectsPlanned, "partitionCount": m.PartitionCount,
		}
	}

	if m.State == migStateMigrating || m.State == migStateSucceeded {
		out["migrationStats"] = map[string]any{
			"objectsMigrated":         m.ObjectsMigrated,
			"objectsPendingMigration": m.ObjectsPlanned - m.ObjectsMigrated,
			"objectsFailedMigration":  0,
		}
	}

	return out
}

func dataMigrationOverview(dm map[string]any) map[string]any {
	ms, _ := dm["maintenanceSettings"].(map[string]any)
	if ms == nil {
		ms = map[string]any{}
	}

	return map[string]any{
		"maintenanceSettings": ms,
		"migrationPolicies": map[string]any{
			"incompatibleValuesPolicy":    policyOf(dm, "incompatibleValuesPolicy", policyFail),
			"unmatchedSourceFieldsPolicy": policyOf(dm, "unmatchedSourceFieldsPolicy", policyFail),
		},
	}
}

func outputOverview(m *TableMigration) map[string]any {
	bucket, _ := m.MigrationOutput["bucket"].(string)
	out := map[string]any{"bucket": bucket}

	for name, r := range m.Reports {
		rep := map[string]any{"key": r.Key, "prefix": r.Prefix, "checksumCRC64NVME": r.Checksum}
		if len(r.InvalidFindings) > 0 {
			rep["invalidFindings"] = r.InvalidFindings
		}

		out[name] = rep
	}

	return out
}

func (h *Handler) handleListTableMigrations(ctx context.Context, r *http.Request, _ []byte) ([]byte, error) {
	q := r.URL.Query()

	limit, err := queryLimit(q, "maxResults")
	if err != nil {
		return nil, err
	}

	p := ListMigrationsParams{
		TableARN: q.Get(keyTableARNQuery), TableBucketARN: q.Get(keyTableBucketARN), Namespace: q.Get(keyNamespace),
		Name: q.Get(keyName), State: q.Get(keyStateWire), NextToken: q.Get("nextToken"), MaxResults: limit,
	}

	if raw := q.Get("hasValidPlan"); raw != "" {
		v, pErr := strconv.ParseBool(raw)
		if pErr != nil {
			return nil, fmt.Errorf("%w: hasValidPlan must be a boolean", errInvalidRequest)
		}

		p.HasValidPlan = &v
	}

	pg, err := h.Backend.ListTableMigrations(p)
	if err != nil {
		return nil, err
	}

	items := make([]map[string]any, 0, len(pg.Data))

	for _, m := range pg.Data {
		s := map[string]any{
			keyMigrationID: m.MigrationID, keyName: m.Name, keyNamespace: m.Namespace, keyStateWire: m.State,
			"stateUpdatedAt": fmtTime(m.StateUpdatedAt), keyTableBucketARN: m.TableBucketARN, keyType: m.Type,
			keyCreatedAt: fmtTime(m.CreatedAt), "hasValidPlan": m.HasValidPlan,
		}
		if m.TableARN != "" {
			s[keyTableARN] = m.TableARN
		}

		items = append(items, s)
	}

	logger.Load(ctx).InfoContext(ctx, "s3tables: listed table migrations", "count", len(items))

	resp := map[string]any{"migrations": items}
	if pg.Next != "" {
		resp["nextToken"] = pg.Next
	}

	return json.Marshal(resp, jsonx.V1())
}
