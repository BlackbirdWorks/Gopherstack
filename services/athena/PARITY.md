---
service: athena
sdk_module: aws-sdk-go-v2/service/athena@v1.71.0
last_audit_commit: 0c1472972  # 2026-09-23 lakeformation-appsync-neptune-and-athena terraform coverage; prior: d522d763f
last_audit_date: 2026-10-11
overall: A            # genuine wire-shape fixes found in a previously well-built, well-tested service
                       # 2026-10-09 realism pass: error messages no longer repeat the exception name;
                       # QueryExecutionId/NamedQueryId/session/notebook/calculation IDs are UUIDs (were 10 hex chars); SELECT against a
                       # table absent from the catalog and loaded rows now FAILs with TABLE_NOT_FOUND (was an empty SUCCEEDED result);
                       # GetQueryResults on a FAILED/CANCELLED query says "Query did not finish successfully. Final query state: X";
                       # WorkGroup name pattern; WorkGroup/QueryExecution not-found wording.
                       # 2026-08-28 (gopherstack-6flj write-only-state sweep): CreateWorkGroup silently
                       # dropped Configuration.EngineConfiguration/MonitoringConfiguration entirely (no
                       # model field existed); EngineConfiguration.Classifications was missing too,
                       # affecting the pre-existing StartSession path as well since real AWS reuses one
                       # EngineConfiguration type for both. Fixed with a real-client round-trip test. See
                       # the WorkGroup op row and Notes.
                       # 2026-08-21 (gopherstack-1vv2): fixed UpdateWorkGroup wholesale-replacing
                       # Configuration with the narrower ConfigurationUpdates payload, destroying
                       # fields (ResultConfiguration/EngineVersion/etc.) any single-field Update
                       # didn't mention. See the WorkGroup op row.
# Per-op or per-op-family status. Values: ok | partial | gap | deferred.
# wire=response/request shape vs SDK; errors=code+HTTP status; state=real mutate/read; persist=in backendSnapshot.
ops:
  BatchGetPreparedStatement: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED — request field was StatementNames, real wire is PreparedStatementNames; response field was UnprocessedStatementNames, real wire is UnprocessedPreparedStatementNames. Op was silently non-functional for real SDK clients (request always parsed as an empty name list)."}
  GetSessionEndpoint: {wire: ok, errors: ok, state: ok, persist: n/a, note: "FIXED — response was {SessionEndpoint: url}; real shape is {EndpointUrl, AuthToken, AuthTokenExpirationTime} (all three required). Client previously got a fully empty result."}
  CreatePresignedNotebookUrl: {wire: ok, errors: ok, state: ok, persist: n/a, note: "FIXED — response was {NotebookSessionUrl: url}; real shape is {NotebookUrl, AuthToken, AuthTokenExpirationTime} (all three required). Same class of bug as GetSessionEndpoint; both now share backend.newSessionAuthToken()."}
  GetResourceDashboard: {wire: ok, errors: ok, state: ok, persist: n/a, note: "FIXED — was a disguised no-op ignoring the required ResourceARN input and returning {ResourceDashboard: {}}; real shape is {Url: string}. Now validates ResourceARN is non-empty (InvalidRequestException otherwise) and returns a synthesized dashboard URL. FIXED 2026-09-26 (gopherstack parity sweep): the prior fix still fabricated a dashboard URL for a session that does not exist -- only the empty-string case was rejected. Real GetResourceDashboard declares ResourceNotFoundException (api_op_GetResourceDashboard.go); now looks up the session and returns that error when it is not found. See wire_get_resource_dashboard_test.go."}
  StartQueryExecution: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED (gopherstack-zgfq) — ResultConfiguration.OutputLocation and EncryptionConfiguration were validated, stored, and echoed back, but no S3 object was ever written, so a client that ran a query and then fetched the result file from OutputLocation found nothing. Added athena.S3Storer + SetS3Backend, wired in internal/app/cli.go's wireAthenaS3 from services/s3's real PutObject (no adapter needed -- s3.InMemoryBackend.PutObject already matches the interface). On a succeeded execution, writes an object to \"<OutputLocation>/<QueryExecutionId>.csv\": DISCLOSED APPROXIMATION, not a verified wire shape -- the pinned SDK (types.ResultConfiguration.OutputLocation doc) states only that results are stored under that S3 location, and documents neither an object key nor a file format. The .csv body is a plain header-row-then-rows encoding/csv dump of the query's result columns; SSE_S3/SSE_KMS map to the object's ServerSideEncryption/SSEKMSKeyId, CSE_KMS (client-side) is accepted but not actually encrypted (no KMS simulation exists to encrypt against). When S3 is unwired (every test that constructs the backend directly), writeResultObject is a no-op and StartQueryExecution's existing store/echo behavior is unchanged. ClientRequestToken replays the first call (a changed parameter is InvalidRequestException)."}
  StopQueryExecution: {wire: ok, errors: ok, state: ok, persist: ok}
  GetQueryExecution: {wire: ok, errors: ok, state: ok, persist: ok, note: "DDL and legacy in-memory SELECTs finish inline (terminal state before StartQueryExecution returns). SELECT/WITH over a Glue table with an S3 Location runs in a background goroutine: QUEUED -> RUNNING -> SUCCEEDED/FAILED/CANCELLED (StopQueryExecution cancels the engine context). Statistics.DataScannedInBytes is the compressed S3 bytes read; EngineExecutionTimeInMillis is measured. QUEUED/RUNNING executions found in a restored snapshot are FAILED (the goroutine does not survive a restart)."}
  SqlEngine (StartQueryExecution over S3/Glue): {wire: ok, errors: ok, state: ok, persist: ok, note: "SELECT/WITH over Glue tables loads each table's S3 objects (all of Location, or each registered partition's location with partition keys as columns) into a per-query in-memory SQLite (modernc, no new deps), translates the Presto/Trino subset (quoted identifiers, catalog.db.table, approx_distinct, if, strpos, CAST types, DATE/TIMESTAMP literals, EXTRACT, date_trunc/date_add/date_diff/year/month/day/hour, regexp_like, CTEs, joins, window functions) and runs it. Formats: OpenCSVSerde (separatorChar), LazySimpleSerDe (field.delim, skip.header.line.count, \\N nulls), openx/hcatalog JsonSerDe lines; gzip detected by magic bytes. Parquet, ORC (pkgs/orcio) and Avro tables are read for real; ORC files written by older Hive with _colN names are matched by position. Trino syntax layer (2026-10-19): subscripts a[1]/m['k'] (1-based, Trino error text), col.field on ROW columns, lambdas, INTERVAL +/- date arithmetic, GROUP BY ROLLUP/CUBE/GROUPING SETS with grouping(), ORDER BY NULLS LAST default, partition projection, and Trino rendering of ARRAY/MAP/ROW results ([1, 2], {k=v}). Glue-routed DDL: CREATE [EXTERNAL] TABLE ... LOCATION, DROP TABLE, MSCK REPAIR TABLE (Hive key=value dirs), ALTER TABLE ADD PARTITION, SHOW TABLES/DATABASES/PARTITIONS/COLUMNS, DESCRIBE. Failures: SYNTAX_ERROR, COLUMN_NOT_FOUND, TABLE_NOT_FOUND, EXCEEDED_LIMIT (SetEngineLimits caps loaded rows, result rows/bytes, scanned bytes; 30m default timeout -> FAILED). CREATE EXTERNAL TABLE without a LOCATION clause fails with SYNTAX_ERROR "External tables must specify a LOCATION clause" (failure itself is Athena behaviour; the exact message text is UNVERIFIED against live Athena, gopherstack-cefu7.45). Result CSV (all fields quoted, as Athena writes it) plus a JSON <id>.csv.metadata (AWS's binary layout is undocumented) go to OutputLocation. Wired through GlueTableCatalog (internal/app/athena_engine.go methods on athenaGlueAdapter) and the s3 backend's GetObject/ListObjectsV2."}
  GetQueryResults: {wire: ok, errors: ok, state: ok, persist: ok, note: "ResultSet/Row/Datum/ColumnInfo shapes verified against awsAwsjson11 deserializers; header row only on first page, matching AWS. SQL NULL is a Datum with no VarCharValue (distinct from an empty string); the result CSV leaves NULL empty and unquoted and writes '' as \"\" (Athena's documented CSV behaviour per third-party client docs, not the pinned SDK)."}
  CTAS/INSERT/UNLOAD (S3 + Glue writes): {wire: ok, errors: ok, state: ok, persist: ok, note: "CREATE TABLE [IF NOT EXISTS] ... WITH (format, external_location, partitioned_by, field_delimiter, write_compression) AS SELECT [WITH [NO] DATA], INSERT INTO t [(cols)] SELECT|VALUES and UNLOAD (SELECT) TO 's3://..' WITH (format, compression, field_delimiter, partitioned_by) run the SELECT through the SQL engine and write PARQUET (default, as Athena), ORC, AVRO, TEXTFILE/CSV (LazySimpleSerDe, \\N nulls) or JSON-lines objects, optionally gzip (Parquet: SNAPPY/GZIP/ZSTD/LZ4/NONE; ORC: ZLIB/SNAPPY/LZ4/ZSTD/NONE via write_compression or orc_compression), to the table location (default <OutputLocation>/tables/<query-id>/), partitioned as key=value/ dirs. CTAS registers the Glue table (StorageDescriptor, SerDe, partition keys) and partitions; INSERT appends objects and registers new partitions. A non-empty target fails HIVE_PATH_ALREADY_EXISTS, an existing table TABLE_ALREADY_EXISTS. Written bytes are capped by SetEngineLimits MaxResultBytes. Error wording and file names are modeled on, not verified against, real Athena."}
  Iceberg and Delta Lake tables (Athena SQL engine): {wire: ok, errors: partial, state: ok, persist: ok, note: "Read: Glue tables with Parameters table_type=ICEBERG (metadata_location) and S3 Tables through the federated catalog s3tablescatalog/<table-bucket> (database = namespace) resolve the current snapshot from metadata.json, read the manifest list and manifests (Avro, hamba/avro), then the PARQUET, ORC or AVRO data files, matching columns by Parquet field id before name, using identity-partition values for columns a file lacks and applying position and equality deletes (equality-delete files scope by sequence number and partition; ORC data files match columns by iceberg.id), pruning data files from manifest lower/upper bounds, null counts and identity-partition values for single-table WHERE conjuncts (=, <, <=, >, >=, BETWEEN, IN, IS [NOT] NULL), and the $partitions metadata table (Trino layout: partition row, record_count, file_count, total_size, data row of min/max/null_count/nan_count). FOR TIMESTAMP AS OF / FOR VERSION AS OF and the $snapshots, $history, $files, $manifests and $refs metadata tables follow https://docs.aws.amazon.com/athena/latest/ug/querying-iceberg-time-travel-and-version-travel-queries.html and .../querying-iceberg-table-data.html. Write: CREATE TABLE ... PARTITIONED BY (col, year|month|day|hour(col), bucket(N,col), truncate(W,col)) LOCATION ... TBLPROPERTIES ('table_type'='ICEBERG') writes a v2 metadata.json (pkgs/iceberg, shared with services/s3tables) and registers a Glue table with table_type/metadata_location; INSERT INTO writes field-id-tagged Parquet files, a manifest, a manifest list and a new snapshot (data files split at write_target_data_file_size_bytes, with bounds and null counts; nested array/map/struct columns are written with Iceberg field ids), then swaps metadata_location with an optimistic compare-and-set (Glue SwapTableParameters, or S3 Tables UpdateTableMetadataLocation's version token) and re-plans on a lost race (up to 4 attempts, then ICEBERG_COMMIT_ERROR); DELETE/UPDATE/MERGE/OPTIMIZE re-plan the whole statement on a lost race. Property allow-list, the External-keyword error and the Delta CREATE EXTERNAL TABLE form are from .../querying-iceberg-creating-tables.html and .../delta-lake-tables-getting-started.html. Delta Lake: CREATE EXTERNAL TABLE ... LOCATION ... TBLPROPERTIES ('table_type'='DELTA') syncs columns and partition keys from the _delta_log schema into Glue; SELECT replays JSON commits plus the latest checkpoint Parquet (pkgs/deltalog), handles name and id column mapping, deletion vectors (inline, relative and absolute; portable and native roaring layouts) and reader features columnMapping/deletionVectors/timestampNtz/vacuumProtocolCheck, and rejects reader versions above 3 and other reader features (e.g. v2Checkpoint) as NOT_SUPPORTED. Delta is read-only without time travel, as documented (.../delta-lake-tables.html). Error names ICEBERG_MISSING_METADATA, ICEBERG_INVALID_METADATA, ICEBERG_FILESYSTEM_ERROR, ICEBERG_COMMIT_ERROR, INVALID_ARGUMENTS (unknown snapshot / no history at or before) and DELTA_LAKE_* follow Trino's connector conventions and are NOT stated in the Athena docs: UNVERIFIED against live Athena. Written metadata is validated by round-tripping through this package's own reader, not the Apache Iceberg library (not in go.mod)."}
  ListQueryExecutions: {wire: ok, errors: ok, state: ok, persist: ok, note: "opaque-token pagination via pkgs' page-token codec"}
  BatchGetQueryExecution: {wire: ok, errors: ok, state: ok, persist: ok}
  WorkGroup (Create/Get/List/Update/Delete): {wire: ok, errors: ok, state: ok, persist: fixed, note: "FIXED 2026-08-28 (gopherstack-6flj) — WorkGroupConfiguration had no EngineConfiguration or MonitoringConfiguration field at all (both real members on types.WorkGroupConfiguration/types.WorkGroupConfigurationUpdates), so CreateWorkGroup/UpdateWorkGroup silently dropped them; added both, wired through MergeInto for Update's partial-update semantics. Also fixed EngineConfiguration.Classifications ([]types.Classification), missing from the shared EngineConfiguration model used by both WorkGroup and Session. IdentityCenterConfiguration/ManagedQueryResultsConfiguration/QueryResultsS3AccessGrantsConfiguration remain unmodeled -- see gaps. FIXED (2026-07-23) — WorkGroup carried an invented Tags field (real GetWorkGroupOutput.WorkGroup has none; tags are TagResource/ListTagsForResource-only) that also went stale the moment TagResource/UntagResource were called, since those never touched it. Field removed; CreateWorkGroup's Tags input now flows only into resourceTags. Also FIXED (previous pass) — ResultConfiguration.ACLConfiguration was tagged json:\"ACLConfiguration\"; real wire key is \"AclConfiguration\". 2026-08-21 (gopherstack-1vv2): persist was accept-and-corrupt — UpdateWorkGroupInput.ConfigurationUpdates is types.WorkGroupConfigurationUpdates, a partial-update shape a real client only ever sends the changed fields of, but the handler decoded it into the same WorkGroupConfiguration type as Create and the backend wholesale-replaced wg.Configuration with it -- so any single-field Update (e.g. just EnforceWorkGroupConfiguration) silently erased ResultConfiguration/EngineVersion/etc. set at Create. Fixed: new WorkGroupConfigurationUpdates type (pointer scalars, so omitted is distinguishable from explicit false/0/empty) with a MergeInto that only touches fields actually present. See TestHandler_UpdateWorkGroup_PreservesUnmentionedConfiguration. ResultConfigurationUpdates' Remove* explicit-clear flags remain unmodeled -- separate gap, not fixed this pass."}
  NamedQuery (Create/Get/List/BatchGet/Delete/Update): {wire: ok, errors: ok, state: ok, persist: ok, note: "CreateNamedQuery replays ClientRequestToken like StartQueryExecution."}
  DataCatalog (Create/Get/List/Update/Delete): {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED (2026-07-23) — CreateDataCatalogOutput/DeleteDataCatalogOutput now populate the optional DataCatalog object (SDK v1.57.2) with the created/just-deleted record. Also FIXED — DataCatalog carried the same invented Tags field as WorkGroup (see above); removed, CreateDataCatalog's Tags input now flows only into resourceTags."}
  PreparedStatement (Create/Get/List/BatchGet/Delete/Update): {wire: ok, errors: ok, state: ok, persist: ok}
  CapacityReservation (Create/Get/List/Update/Cancel/Delete): {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED (2026-07-23) — CapacityReservation carried the same invented Tags field as WorkGroup/DataCatalog, but worse: CreateCapacityReservation had never built an ARN or written to resourceTags at all, so a capacity reservation's tags were previously unreachable via TagResource/ListTagsForResource entirely (no arn.Build call existed for this resource kind). Added InMemoryBackend.capacityReservationARN and wired Create/Delete to mirror/cascade-clean resourceTags like WorkGroup/DataCatalog already did."}
  CapacityAssignmentConfiguration (Put/Get): {wire: ok, errors: ok, state: ok, persist: ok}
  Notebook (Create/Delete/Export/Import/Update/UpdateMetadata/GetMetadata/ListMetadata): {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED (2026-07-23) — CreateNotebookInput carried an invented Tags field; the real CreateNotebookInput has only Name/WorkGroup/ClientRequestToken (unlike WorkGroup/DataCatalog/CapacityReservation, notebooks cannot be tagged at creation in the real API). Removed; a client sending Tags anyway (as no real SDK client would) is now harmlessly ignored rather than silently accepted. A notebook remains taggable after creation via TagResource against its ARN. CreateNotebook/ImportNotebook replay ClientRequestToken; UpdateNotebook/UpdateNotebookMetadata accept it without tracking, since a retry converges on the same state."}
  Session (Start/Get/GetStatus/Terminate/List/ListNotebookSessions): {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED 2026-08-28 (gopherstack-6flj) — EngineConfiguration.Classifications ([]types.Classification{Name,Properties}) was missing from the shared EngineConfiguration model, affecting StartSession the same way it affected CreateWorkGroup; see the WorkGroup row. FIXED (gopherstack-cgq3) — StartSession was missing the real optional MonitoringConfiguration field (types.MonitoringConfiguration: CloudWatchLoggingConfiguration/ManagedLoggingConfiguration/S3LoggingConfiguration, per GetSessionOutput.MonitoringConfiguration). Now accepted, stored on Session, and echoed by GetSession, matching the real API's own StartSession->GetSession round trip. StartSession's own request struct also still carries a SessionConfiguration field with no counterpart on the real StartSessionInput (only GetSessionOutput has SessionConfiguration, and it's workgroup-derived there, not client-supplied) — out of this fix's scope, left as-is and noted here for a future pass. FIXED 2026-09-18 (list-summary-shapes sweep, overwidecandidates re-audit) — ListNotebookSessions marshaled the full SessionSummary (ListSessions' own, richer shape: Description/EngineVersion/NotebookVersion/Status) straight onto the wire; the real ListNotebookSessionsOutput uses a distinct, narrower types.NotebookSessionSummary (CreationTime+SessionId only) -- a real client's deserializer ignores unknown keys so this wasn't a hard break, but it leaked internal session state (Description, live Status) that AWS's own API never exposes at this list granularity. Fixed via a new NotebookSessionSummary type; CreationTime sourced from the session's own Status.StartDateTime (no separate creation timestamp tracked, and a session's start IS its creation). See list_summary_shapes_test.go. StartSession replays ClientRequestToken and applies Tags and CopyWorkGroupTags to the session ARN (session/<id>), where TagResource and ListTagsForResource reach them."}
  Calculation (Start/Get/GetStatus/GetCode/Stop/List): {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED 2026-08-21 (gopherstack-us9u kind-mismatch sweep) -- CalculationStatistics.Progress was int64, hardcoded to 100 on every calculation; the real types.CalculationStatistics.Progress is *string (deserializers.go case \"Progress\": expected DescriptionString to be of type string), so every real SDK client's GetCalculationExecutionStatus/GetCalculationExecution call failed outright since Progress is always populated. Fixed by changing the field to string (now \"COMPLETED\"). Proven via a real aws-sdk-go-v2/service/athena client round trip (wire_calculation_progress_test.go), hand-reverted/confirmed-failing (expected DescriptionString to be of type string, got json.Number instead)/restored, md5sum-verified byte-identical. StartCalculationExecution replays ClientRequestToken."}
  Database/TableMetadata (Get/List): {wire: ok, errors: ok, state: ok, persist: ok, note: "'dirty' tables round-trip through the DTO registry in persistence.go; verified by persistence_test.go (the store_setup_test.go filename this note previously cited does not exist in the tree — stale reference, the coverage itself is real and passing). FIXED (gopherstack-yabd) — GetDatabase/ListDatabases/GetTableMetadata/ListTableMetadata never branched on a DataCatalog's Type, so a GLUE-type catalog (including the built-in AwsDataCatalog, which real AWS backs with the account's Glue Data Catalog) was always served from Athena's own internal database/table simulation, never from services/glue. Added GlueMetadataSource (interfaces.go) + SetGlueMetadataSource, wired in internal/app/cli.go's wireAthenaGlue from services/glue's real GetDatabase/GetDatabases/GetTable/GetTables. When unwired (e.g. every test that constructs the backend directly), GLUE-type catalogs keep falling back to the internal simulation — permissive by default, matching this repo's cross-service hook convention."}
  Tags (Tag/Untag/ListTagsForResource): {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED (2026-07-23) — TagResource/UntagResource/ListTagsForResource now validate ResourceARN resolves to a currently existing taggable resource (workgroup/datacatalog/capacity-reservation/notebook, parsed from the ARN's kind/id resource segment), returning InvalidRequestException (ErrNotFound) otherwise instead of silently no-oping or returning an empty tag list. ListTagsForResource now also honors MaxResults/NextToken pagination (previously ignored both, always returning every tag in one response)."}
  ListEngineVersions: {wire: ok, errors: ok, state: ok, persist: n/a, note: "FIXED (2026-07-23) — EngineVersionDescriptor carried a fabricated AuthEngineVersion field that does not exist on the real EngineVersion type (only SelectedEngineVersion/EffectiveEngineVersion); removed."}
  ListApplicationDPUSizes: {wire: ok, errors: ok, state: ok, persist: n/a}
  ListExecutors: {wire: ok, errors: ok, state: ok, persist: n/a}
  GetQueryRuntimeStatistics: {wire: ok, errors: ok, state: ok, persist: n/a}
families:
  pagination: {status: ok, note: "FIXED (2026-07-23) — WorkGroups/NamedQueries/DataCatalogs/PreparedStatements/(new) ListTagsForResource all sort + NextToken/MaxResults correctly, and an unrecognized/stale NextToken (e.g. its boundary item was deleted between calls) now resumes at the first surviving item at-or-after the boundary (pagination.paginationStart, mutation-stable via sort.Search) instead of silently restarting the page from offset 0 and re-emitting already-consumed results. Locked in by TestListWorkGroups_Pagination_StaleTokenResumesStably."}
  janitor/leaks: {status: clean, note: "worker.Group-based ticker with ctx cancellation; sweeps queryExecutions+queryResults, sessions, calculations under RLock-collect/Lock-delete with re-verification to avoid racing a concurrent revival. No goroutine leak risk found."}
gaps: []
items_still_open:
  - "Trino functions Athena v3 documents but the engine lacks (each fails 'Function not registered'): aggregates listagg, checksum, map_union, multimap_agg, approx_most_frequent, numeric_histogram, approx_set/merge, qdigest_agg, tdigest_agg, reduce_agg; arrays array_histogram, combinations, ngrams; vector/stat functions cosine_distance, cosine_similarity, dot_product, euclidean_distance, beta_cdf, normal_cdf, t_cdf, t_pdf, inverse_beta_cdf, inverse_normal_cdf, wilson_interval_lower/upper; width_bucket(x, bins array) overload; date/time at_timezone, with_timezone, timezone_hour, timezone_minute, current_timezone, now, localtimestamp, from_unixtime_nanos, from_iso8601_timestamp_nanos, human_readable_seconds; string/binary luhn_check, normalize, regexp_position, split_to_map, split_to_multimap, title_case, word_stem, soundex, to_base64url, from_base64url, hmac_md5/sha1/sha256/sha512, xxhash64, spooky_hash_v2_32/64, JSON json_array_contains, json_array_get, is_json_scalar; maps map_entries, map_from_entries, map_concat, multimap_from_entries; position(x IN y) and overlay(... PLACING ...) syntax."
  - "nan() cannot be a real DOUBLE: SQLite stores NaN as NULL, so nan() yields the text NaN (ColumnInfo varchar, not double) that is_nan/is_finite/is_infinite recognise; arithmetic on it and NaN results of skewness/kurtosis with zero variance surface as NULL."
  - "Aggregates over zero rows (bitwise_*_agg, skewness, kurtosis, regr_*) report ColumnInfo varchar, not bigint/double: result types are inferred from the first non-NULL value."
structural_gaps:
  - "SQL is SQLite semantics behind a Presto/Trino translation layer, not Trino; TABLESAMPLE and multi-argument UNNEST fail as SYNTAX_ERROR."
  - "DeleteDataCatalogInput.DeleteCatalogOnly has no effect: a FEDERATED catalog's CFN Stack/Lambda/Glue Connection resources are not simulated."
  - "WorkGroup.IdentityCenterApplicationArn is never set: the IAM Identity Center application AWS provisions for an Identity Center workgroup does not exist here."
  - "WorkGroup on GetDatabase/ListDatabases/GetTableMetadata/ListTableMetadata/GetDataCatalog/ListDataCatalogs is accepted and ignored: it only matters for IAM Identity Center-enabled Glue catalogs, which do not exist here."
  - "StartCalculationExecution.CalculationConfiguration (deprecated CodeBlock) is unobservable (no Spark engine, no output echoes it); GetQueryResults QueryResultType=DATA_MANIFEST is unmodeled because the UNLOAD/CTAS/INSERT data manifest is never written."
  - "StartQueryExecution.EngineConfiguration is validated (classification and min/max-dpu-count) but cannot change anything: query execution is never routed through Capacity Reservation DPU accounting."
deferred:
  - none — full routed-op surface re-audited this pass (base + extended dispatch tables, 70 ops total)
leaks: {status: clean, note: "janitor uses pkgs/worker.Group with proper ctx.Done() teardown; no raw goroutines spawned elsewhere in the service. New capacityReservationARN-based resourceTags entries are cascade-deleted on DeleteCapacityReservation (TestInMemoryBackend_DeleteCapacityReservation_CascadesTags), matching the existing WorkGroup/DataCatalog cascade-delete behavior — no ghost tag rows after delete."}
---

## Notes

### Grouping sets, intervals, ROW values

- GROUP BY ROLLUP/CUBE/GROUPING SETS combine with plain columns, grouping(), set operations in either operand, WITH, and ORDER BY on expressions outside the select list (hidden per-branch columns). Per trino.io/docs/current/sql/select.html (GROUP BY).
- INTERVAL YEAR TO MONTH / DAY TO SECOND are real values (ordered blobs, ColumnInfo type `interval year to month` / `interval day to second`, printed `Y-M` and `D HH:MM:SS.mmm`): literals incl. fractional seconds and all Trino unit ranges, + - * / with date/timestamp/interval/number, comparison, ordering, CAST to/from varchar and INTERVAL, extract/year/month/day/hour/minute/second/millisecond, to_milliseconds, parse_duration. Per trino.io/docs/current/functions/datetime.html. `timestamp - timestamp` is not an operator in the documented table; use date_diff. date + hour/minute/second interval fails as in Trino (wording UNVERIFIED). TIME is not a supported type here. CTAS of an interval column fails NOT_SUPPORTED.
- ROW(...) constructors, CAST(... AS ROW(a T, b U)) (also inside ARRAY(...)), name and subscript access, nesting in ARRAY/MAP, `{a=1, b=x}` / anonymous `[1, x]` rendering, ColumnInfo type `row`. Per trino.io/docs/current/language/types.html#row.
- Table-less FROM (subquery or CTE over constants) now runs in the SQL engine instead of returning no rows.

### Trino collection, bitwise, base and statistics functions

Added natively under the `athena_` prefix (no dependency on any other service engine): sequence (bigint, date and
timestamp with day-to-second / year-to-month steps, 10000-entry cap), repeat (count 0..10000), zip (2-5 arrays, null padded,
anonymous ROW elements), array_union/array_intersect/array_except/arrays_overlap, shuffle, array_first/array_last, flatten,
trim_array, contains_sequence, from_base/to_base, bit_count, bitwise_not, bitwise_left_shift/right_shift/right_shift_arithmetic,
hamming_distance, infinity, nan, e, is_infinite, year_of_week/yow, width_bucket (4-argument form), ends_with, translate,
url_encode/url_decode, and the aggregates bitwise_and_agg/bitwise_or_agg/bitwise_xor_agg, skewness, kurtosis,
regr_slope, regr_intercept. Signatures per trino.io/docs/current/functions/{array,math,bitwise,string,datetime,aggregate}.html.
Names Timestream Query registered plain that are NOT Trino functions (strrpos, from_milliseconds, from_nanoseconds,
to_nanoseconds, nanosecond) are deliberately not registered here: real Athena rejects them. Error wording for sequence,
repeat, from_base, bit_count and hamming_distance follows Trino's source; trim_array, width_bucket and the shift errors are
UNVERIFIED wording. skewness uses the sample-adjusted estimator and kurtosis the sample excess estimator (min 3 / 4 rows)
from memory of Trino's implementation: UNVERIFIED against live Athena.

### 2026-11-06 booleans, Avro, Iceberg row-level DML

Docs authority (fetched 2026-11-06): Athena user guide pages `optimize-statement`, `vacuum-statement`,
`querying-iceberg-data-optimization`, `querying-iceberg-creating-tables`, `create-table-as`,
`querying-iceberg-evolving-table-schema`, `querying-iceberg-alter-table-change-column`.

- Boolean expression results now report ColumnInfo type `boolean` and VarCharValue `true`/`false`
  (`engine_bool.go`); previously 1/0 with type bigint. Boolean table columns already rendered correctly.
- Avro: `AvroSerDe`/`AvroContainerInputFormat` tables are read (OCF, null/deflate/snappy codecs, logical
  date/timestamp-millis/decimal, nested array/map/record; `engine_avro.go`), and `format='AVRO'` works for
  CTAS, INSERT INTO and UNLOAD with `write_compression` NONE/DEFLATE/SNAPPY. Pure-Go `iskorotkov/avro/v2`
  was already a direct dependency (Iceberg manifests); no new module. CTAS of ARRAY/MAP/ROW expression values
  still produces string (JSON) columns because result columns carry no inner type.
- Iceberg: `DELETE FROM`, `UPDATE ... SET`, `MERGE INTO` write merge-on-read position delete files
  (field ids 2147483546/2147483545, one file per partition) plus new data files in one `delete`/`overwrite`
  snapshot; `OPTIMIZE ... REWRITE DATA USING BIN_PACK [WHERE partition-predicate]` replaces data files and drops
  delete files they covered (`replace` snapshot; thresholds `optimize_rewrite_data_file_threshold` default 5,
  `optimize_rewrite_delete_file_threshold` default 2, size window 0.75x-1.8x of 512 MiB); `VACUUM` expires snapshots
  by `vacuum_max_snapshot_age_seconds` (432000) / `vacuum_min_snapshots_to_keep` (1), trims
  `vacuum_max_metadata_files_to_keep` (100) and deletes unreachable and old orphan files;
  `CREATE TABLE ... WITH (table_type='ICEBERG', location=..., partitioning=ARRAY[...], format PARQUET|AVRO)` CTAS;
  `ALTER TABLE ADD COLUMNS / DROP COLUMN / CHANGE COLUMN [FIRST|AFTER] / RENAME COLUMN / SET TBLPROPERTIES`
  (type promotion int->bigint, float->double, wider decimal) as metadata-only schema commits. Reads of the current
  snapshot now use the table's current schema (older data files resolve by field id).
- Iceberg tables may use `format='AVRO'` data files (read and write).

### 2026-09-26 parity sweep: GetResourceDashboard fabricated a URL for a nonexistent session

The prior fix (see op row) validated ResourceARN was non-empty but never checked
the referenced session actually existed, so any garbage ARN got back a fake
dashboard URL instead of the SDK-declared ResourceNotFoundException
(`api_op_GetResourceDashboard.go`). Fixed by looking the session up in
`b.sessions` before synthesizing the URL. `wire_get_resource_dashboard_test.go`
proves both the not-found and found-session paths with a real
aws-sdk-go-v2/service/athena client.

### 2026-09-23 lakeformation-appsync-neptune-and-athena terraform coverage

`aws_athena_database`'s real create flow (StartQueryExecution "create database" DDL, then GetDatabase) failed: execCreateDatabase/execDropDatabase always wrote to Athena's own simulated `b.databases` map, never to the wired Glue backend, while GetDatabase/ListDatabases route a GLUE-type catalog (AwsDataCatalog is one by default) straight to Glue -- so a DDL-created database was invisible. Fixed: both DDL paths now check `isGlueBacked` and call through the (now read+write) `GlueMetadataSource` interface.

### 2026-09-19 leak-audit follow-up (gopherstack-1x2u0 Part 2)

Audited the method-value goroutine launch site(s) here; added `leak_main_test.go` and `go test -race -count=1` passes clean with no code change (false alarm).

### 2026-09-18: list-summary-shapes sweep (overwidecandidates re-audit)

9 flagged ops, member-by-member verified against `athena@v1.60.4`
(`structfielddiff`). 1 real fix: ListNotebookSessions marshaled the full
`SessionSummary` (ListSessions' shape) instead of the real, distinct
`NotebookSessionSummary` (CreationTime+SessionId only), leaking
Description/EngineVersion/NotebookVersion/Status onto the wire; fixed with
a new narrow type, CreationTime sourced from Status.StartDateTime. The
other 8 (ListCalculationExecutions, ListDataCatalogs, ListExecutors,
ListNotebookMetadata, ListPreparedStatements, ListSessions,
ListTableMetadata, ListWorkGroups) already matched their real Summary/
ListItem type exactly, modulo pre-existing disclosed gaps (WorkGroupSummary.
IdentityCenterApplicationArn). Proof: list_summary_shapes_test.go, real
aws-sdk-go-v2 client, hand-verified failing pre-fix (leaked keys present,
CreationTime absent).

### 2026-09-18 (reqfielddiff tier-1): StartQueryExecution.EngineConfiguration -- missing feature

Only meaningful for Capacity Reservation DPU-range validation, which StartQueryExecution
never consults today. See items_still_open.

**Protocol**: awsjson1.1 (`application/x-amz-json-1.1`, single POST endpoint,
`X-Amz-Target: AmazonAthena.<Op>` dispatch). Route matcher
(`strings.HasPrefix(target, "AmazonAthena")`) is correct and was verified against
the real SDK's target prefix.

**Bugs fixed this pass** (all genuine wire-shape breaks verified against
`aws-sdk-go-v2/service/athena@v1.57.2`'s generated `serializers.go`/`deserializers.go`,
not against gopherstack's own output):

1. **`ResultConfiguration.ACLConfiguration` JSON tag was `"ACLConfiguration"`**;
   the real deserializer switches on the exact-case key `"AclConfiguration"`.
   Any GetWorkGroup/GetQueryExecution/StartQueryExecution response carrying this
   field was silently dropped by a real SDK client. `backend.go`.

2. **`BatchGetPreparedStatement` request field was `"StatementNames"`**; real
   wire key is `"PreparedStatementNames"` — a real client's request always
   parsed to an empty name list, so the op was non-functional. The response's
   `"UnprocessedStatementNames"` was likewise wrong (`"UnprocessedPreparedStatementNames"`
   is correct). `handler.go`.

3. **`GetSessionEndpoint` returned `{"SessionEndpoint": url}`**; the real
   `GetSessionEndpointOutput` has three *required* fields:
   `EndpointUrl`, `AuthToken`, `AuthTokenExpirationTime` (epoch seconds). A real
   client got a completely empty result. `handler_extra.go` + `backend_extra.go`.

4. **`CreatePresignedNotebookUrl` returned `{"NotebookSessionUrl": url}`**; the
   real `CreatePresignedNotebookUrlOutput` has three *required* fields:
   `NotebookUrl`, `AuthToken`, `AuthTokenExpirationTime`. Same bug class as #3;
   both now share `backend.newSessionAuthToken()` (a stateless synthesized
   bearer-token helper — neither op models real authentication server-side).
   `handler.go` + `backend.go`.

5. **`GetResourceDashboard` ignored its `ResourceARN` input entirely** and
   returned a fabricated `{"ResourceDashboard": {}}` envelope; the real op's
   input requires `ResourceARN` and its output is a single required `Url`
   string field. This was a disguised no-op per the no-stub rule — fixed to
   validate `ResourceARN` and return a synthesized dashboard URL.
   `handler_extra.go` + `backend_extra.go` (new `GetResourceDashboard` method,
   added to `StorageBackend`).

**Bugs fixed 2026-07-23** (this pass; verified against
`aws-sdk-go-v2/service/athena@v1.57.2`'s `types/types.go` and per-op
`api_op_*.go` files, not against gopherstack's own output). Four of these are
gopherstack-INVENTED fields with no counterpart on the real SDK type — the
no-stub/no-invented-field rule requires deleting them, not documenting them
as harmless:

6. **`WorkGroup`/`DataCatalog`/`CapacityReservation` each carried an invented
   `Tags map[string]string` field**, serialized into `GetWorkGroup`/
   `ListWorkGroups`/`GetDataCatalog`/`ListDataCatalogs`/`GetCapacityReservation`/
   `ListCapacityReservations` responses. AWS's real `types.WorkGroup`,
   `types.DataCatalog`, and `types.CapacityReservation` carry no `Tags` field
   at all — real Athena manages tags exclusively through `TagResource`/
   `UntagResource`/`ListTagsForResource`, never echoing them back on the
   resource itself. Worse than a harmless extra field: gopherstack's copy went
   stale the instant `TagResource`/`UntagResource` were called against the
   same resource, since those ops only ever touched the separate
   `resourceTags` map, never the resource's own `.Tags` field — so
   `GetWorkGroup` and `ListTagsForResource` could disagree about a
   workgroup's tags. All three `Tags` fields removed; `Create*`'s `Tags`
   input now flows only into `resourceTags`. `models.go`, `work_groups.go`,
   `data_catalogs.go`, `capacity_reservations.go`.

7. **`CreateNotebookInput` carried an invented `Tags []Tag` field.** The real
   `CreateNotebookInput` has only `Name`/`WorkGroup`/`ClientRequestToken` — no
   real AWS SDK client can populate `Tags` on notebook creation (unlike
   `CreateWorkGroup`/`CreateDataCatalog`/`CreateCapacityReservation`, which do
   accept `Tags` in the real API and were left as-is). Removed the field and
   the `tags` parameter from `InMemoryBackend.CreateNotebook`; a notebook
   remains taggable after creation via `TagResource` against its ARN.
   `handler_notebooks.go`, `notebooks.go`, `interfaces.go`.

8. **`EngineVersionDescriptor` carried an invented `AuthEngineVersion`
   field.** The real `types.EngineVersion` has exactly two fields
   (`EffectiveEngineVersion`, `SelectedEngineVersion`); `AuthEngineVersion`
   does not exist on it. Removed. `models.go`, `sessions.go`.

9. **`CreateDataCatalogOutput`/`DeleteDataCatalogOutput` never populated their
   optional `DataCatalog` field.** The real SDK v1.57.2 output types for both
   ops carry `DataCatalog *types.DataCatalog` (the created record for Create,
   the just-deleted record for Delete); gopherstack returned an empty
   `struct{}{}` body, so a real client's `output.DataCatalog` was always
   `nil`. `CreateDataCatalog`/`DeleteDataCatalog` on `InMemoryBackend` now
   return `(*DataCatalog, error)` and the handler wires the result into the
   response. `data_catalogs.go`, `handler_data_catalogs.go`, `interfaces.go`.

10. **`TagResource`/`UntagResource`/`ListTagsForResource` never validated that
    `ResourceARN` resolved to an existing resource**, and `ListTagsForResource`
    ignored its `MaxResults`/`NextToken` inputs entirely. Real AWS returns
    `InvalidRequestException` for an unknown/malformed `ResourceARN` and
    paginates `ListTagsForResource` like every other List op. Added
    `resourceExistsForARN`, which parses the ARN's `kind/id` resource segment
    and checks the corresponding table (`workgroup`, `datacatalog`,
    `capacity-reservation`, or `notebook`); wired into all three ops. This
    also surfaced (and fixed) that capacity reservations had never been wired
    into `resourceTags` via an ARN at all — `CreateCapacityReservation` built
    no ARN and wrote nothing to `resourceTags`, so a capacity reservation's
    tags were previously unreachable through `TagResource`/
    `ListTagsForResource` regardless of validation. `tags.go`,
    `handler_tags.go`, `capacity_reservations.go`, `store.go`.

11. **`ListWorkGroups`/`ListNamedQueries`/`ListDataCatalogs`/
    `ListPreparedStatements` (and the new `ListTagsForResource`) silently
    restarted pagination from offset 0 whenever `NextToken` did not exactly
    match an existing item's key** (e.g. the boundary item was deleted
    between calls) — re-emitting already-consumed results to the caller
    instead of erroring or resuming correctly. Added
    `pagination.paginationStart` (a `sort.Search`-based mutation-stable
    resume, mirroring `pageTokenCodec.paginateQueryExecutionIDs`'s existing
    approach for `ListQueryExecutions`) and switched all five call sites to
    it. `pagination.go`, `work_groups.go`, `named_queries.go`,
    `data_catalogs.go`, `prepared_statements.go`, `tags.go`.

**Looks-wrong-but-correct traps** (do not re-flag):

- `StartQueryExecution` runs the statement *synchronously* and stores a
  terminal `SUCCEEDED`/`FAILED` state before the op returns — there is no
  `QUEUED`/`RUNNING` window. This is intentional: it guarantees an SDK poll
  loop against `GetQueryExecution` never hangs, and matches how a fast local
  emulator should behave.
- `handleGetQueryResults`'s `UpdateCount` is always `0` at the top level of the
  response (not nested under `ResultSet`) — this matches
  `GetQueryResultsOutput`'s real shape (`UpdateCount` is a sibling of
  `ResultSet`, not a child).
- `TagResource`/`UntagResource`-style ops returning `struct{}{}` (empty JSON
  object) is correct for AWS Athena's void outputs — confirmed against each
  op's deserializer (no case statements at all = an empty response body is
  fully valid). `CreateDataCatalog`/`DeleteDataCatalog` are NOT in this
  category as of 2026-07-23 — see bug #9 above; they carry an optional
  `DataCatalog` field gopherstack now populates.
- Prepared-statement and calculation/session lookups use
  `ResourceNotFoundException` (`ErrResourceNotFound`); workgroup/named-query/
  data-catalog/query-execution/capacity-reservation/notebook lookups use
  `InvalidRequestException` (`ErrNotFound`). This split is intentional and
  matches AWS's documented per-resource exception types, not an inconsistency.

**Persistence**: `persistence.go` (added recently, verified intact) round-trips
all "clean" `store.Table`-backed resources through `b.registry.SnapshotAll`/
`RestoreAll`, and the two "dirty" tables (`databases`, `tables`, which need a
`Catalog`/`Database` identity their value types deliberately exclude from JSON)
through an ephemeral DTO registry. `queryResults`, `tableData`, and
`resourceTags` are persisted explicitly as documented on `backendSnapshot`.
The three ops fixed in the previous pass (`GetSessionEndpoint`,
`CreatePresignedNotebookUrl`, `GetResourceDashboard`) are all pure/derived (no
new backend fields), so nothing new needed wiring into `Snapshot`/`Restore`.
This pass (2026-07-23) removed the `Tags` field from `WorkGroup`/
`DataCatalog`/`CapacityReservation` (round-trip-safe: `encoding/json` silently
drops a removed struct field on both marshal and unmarshal, so an
old-shaped snapshot restores cleanly) and added `capacityReservationARN`-keyed
entries to the already-persisted `resourceTags` map (no new top-level
`backendSnapshot` field required) — round trip verified by
`TestInMemoryBackend_TagResource_CapacityReservation` and
`TestInMemoryBackend_DeleteCapacityReservation_CascadesTags`.

## 2026-08-21 (gopherstack-hjdd): snapshot-version guard, unbumped retype

`athenaSnapshotVersion` bumped 1 -> 2. `d83f4b5d3` retyped
`CalculationExecution.Statistics.Progress` (nested inside the registered `calculations`
table's value type) from `int64` to `string`, matching the real deserializer's type
switch, without bumping the snapshot version. A pre-fix (v1) snapshot's numeric
`"Progress"` no longer unmarshals into the new string field at all -- `RestoreAll` now
errors outright rather than silently losing data, but the whole backend then fails to
restore, which the version guard exists to convert into a clean, recoverable "discard and
start empty" instead.

Found via `pkgs/persistence`'s snapshot-version guard, extended this session
(gopherstack-hjdd) to recursively expand fields of every type reached through a
`store.Register`/`store.New` table registration.

**Proof:** `Test_InMemoryBackend_Restore_V1CalculationProgressDiscarded` (persistence_test.go)
builds a v1-shaped `calculations` snapshot with a numeric `Statistics.Progress` and asserts
`Restore` succeeds (discarding cleanly) rather than erroring. Hand-reverted to version 1:
the same test then fails with `Restore` returning `json: cannot unmarshal number into Go
struct field CalculationStatistics.Statistics.Progress of type string`, confirming the
symptom; restored and `md5sum`-verified byte-identical.

**Gates:** `go build`, `go vet` (default/e2e/integration), `gofmt -l` (clean), `go test -race`
(pass), `golangci-lint run` (0 issues).

## 2026-08-28 pass (gopherstack-6flj): write-only-state sweep

An existing `wire_field_fixes_test.go` (1 test, `ResultReuseInformation`
nesting) marked this service PARTIAL, not finished, per this campaign's own
established rule; `wire_calculation_progress_test.go` (a second, separate
dedicated test) was also present and likewise not treated as proof of
completeness. Ran the write-only-state method first: for every write op this
task named (`UpdateWorkGroup`, `UpdateDataCatalog`, `UpdateNamedQuery`,
`UpdatePreparedStatement`, `UpdateNotebookMetadata`, the capacity-reservation
ops), field-diffed the real `aws-sdk-go-v2/service/athena@v1.60.4`
request/response types directly against gopherstack's models (never against
gopherstack's own prior output).

`UpdateDataCatalog`/`UpdateNamedQuery`/`UpdatePreparedStatement`/
`UpdateNotebookMetadata`/`CreateCapacityReservation`/
`UpdateCapacityReservation`/`PutCapacityAssignmentConfiguration` all
field-diffed clean: every accepted field is genuinely stored and every
stored field has a real read path (`GetDataCatalog`/`GetNamedQuery`/
`GetPreparedStatement`/`GetNotebookMetadata`/`GetCapacityReservation`).
`NamedQuery`/`PreparedStatement`/`DataCatalog`/`TableMetadata`/`Database`
model shapes all match `types.go` exactly, field for field.

**One genuine bug found and fixed**, in `WorkGroup`/`Session` — the two
resources that share Athena's `EngineConfiguration` type:

1. **`WorkGroupConfiguration` had no `EngineConfiguration` or
   `MonitoringConfiguration` field at all.** Both are real members of
   `types.WorkGroupConfiguration` (`serializers.go`'s
   `awsAwsjson11_serializeDocumentWorkGroupConfiguration` "EngineConfiguration"/
   "MonitoringConfiguration" cases) and of the partial-update
   `types.WorkGroupConfigurationUpdates` shape. A real client configuring a
   Spark-notebook workgroup's default engine sizing
   (`CoordinatorDpuSize`/`DefaultExecutorDpuSize`/`MaxConcurrentDpus`) or
   log delivery (`CloudWatchLoggingConfiguration`/etc.) on `CreateWorkGroup`
   had it silently dropped before ever reaching the backend — accepted,
   never stored, an accept-then-drop bug on the primary method's own list.
   Fixed: added both fields to `WorkGroupConfiguration` and
   `WorkGroupConfigurationUpdates` (`models.go`), reusing the identical
   `EngineConfiguration`/`MonitoringConfiguration` types this service
   already defines for `Session` (confirmed the real SDK genuinely shares
   one generated type for both uses, not two separately-named ones), and
   extended `MergeInto` so `UpdateWorkGroup`'s partial-update semantics
   (established by the 2026-08-21 `gopherstack-1vv2` pass) cover the two
   new fields the same way as every other member.
2. **`EngineConfiguration.Classifications` was missing from the model
   entirely.** `types.EngineConfiguration` has a `Classifications
   []types.Classification{Name, Properties}` member (a real, commonly-used
   Spark/EMR-style named-configuration-block list) with no counterpart in
   gopherstack's `EngineConfiguration` model — silently dropped on both
   `CreateWorkGroup` and the pre-existing `StartSession`, since real AWS
   reuses this one type for both. Fixed: added `Classification` (new type)
   and `EngineConfiguration.Classifications` (`models.go`); flows through
   automatically on both `WorkGroup` and `Session` since both already wire
   `EngineConfiguration` straight through with no per-field handler code.

Swept one hop further into `types.QueryExecution` and found
`SubstatementType` (a real `*string`, further classifying a DDL
`StatementType`, e.g. `CTAS`) also unmodeled — a genuinely lower-value
single descriptive field, documented as a new `gaps:` entry rather than
fixed this pass given the time this sweep already spent on the two real
accept-then-drop bugs above.

`WorkGroupConfiguration.IdentityCenterConfiguration`/
`ManagedQueryResultsConfiguration`/`QueryResultsS3AccessGrantsConfiguration`
(and `WorkGroup.IdentityCenterApplicationArn`) were also confirmed present
on the real type this pass but are NOT fixed — each represents a
substantial real feature (IAM Identity Center-gated workgroup access,
Athena-managed query-result-object lifecycle, S3 Access Grants) that would
need real design work to simulate, not a wire-shape passthrough; documented
as `gaps:` entries. `IdentityCenterConfiguration`/
`ManagedQueryResultsConfiguration` specifically were already flagged
unmodeled by the 2026-08-21 pass; this pass additionally confirmed
`QueryResultsS3AccessGrantsConfiguration` belongs in the same bucket.

Round-trip test: `TestCreateWorkGroup_EngineAndMonitoringConfiguration_RealClient`
(`wire_field_fixes_test.go`), driving the real `aws-sdk-go-v2/service/athena`
client through `CreateWorkGroup` → `GetWorkGroup` → `UpdateWorkGroup` →
`GetWorkGroup`, asserting `EngineConfiguration`/`MonitoringConfiguration`/
`Classifications` all round-trip and that `UpdateWorkGroup`'s
`ConfigurationUpdates` still merges rather than wholesale-replaces (guarding
against a regression of the 2026-08-21 `gopherstack-1vv2` fix). Hand-verified
to fail against the pre-fix `models.go` (`git stash` of only that file) and
pass after.

`enumcheck` (`go run ./cmd/enumcheck`) reports 0 findings for athena.

Gates: `go build`, `go vet`, `go test -race -count=1`, `golangci-lint run` —
all clean (`./services/athena/...`).

## 2026-08-28 — wrapper-key-sweep: request-side member-name bugs (acceptguard)

`cmd/acceptguard` flagged two request-side bugs in `services/athena/`:

1. `CreateDataCatalog`/`UpdateDataCatalog` read a top-level `ConnectionType`
   request field. Neither `CreateDataCatalogInput` nor `UpdateDataCatalogInput`
   has such a member (`athena@v1.60.4` `api_op_{Create,Update}DataCatalog.go`)
   -- `ConnectionType` exists only on the response types (`DataCatalog`,
   `DataCatalogSummary`). Real AWS derives it from the `"connection-type"`
   key inside the `Parameters` map for a `FEDERATED` catalog (documented on
   `CreateDataCatalogInput.Parameters`). A real client can only ever set
   `Parameters["connection-type"]`, so the response field was always empty.
   Fixed by removing `ConnectionType` from both wire input structs and both
   backend signatures (`CreateDataCatalog`/`UpdateDataCatalog` dropped the
   `connectionType string` parameter), deriving it instead from
   `params[dataCatalogConnectionTypeParam]` (`"connection-type"`,
   `data_catalogs.go`).
2. `StartSession` read a top-level `SessionConfiguration` object.
   `StartSessionInput` has no such member (`api_op_StartSession.go`) --
   `SessionConfiguration` exists only on `GetSessionOutput`, and real AWS
   derives it server-side from the real top-level `ExecutionRole` and
   `SessionIdleTimeoutInMinutes` request fields, which gopherstack didn't
   read at all. Fixed by replacing the `SessionConfiguration` wire field
   with `ExecutionRole`/`SessionIdleTimeoutInMinutes` (matching the real
   wire keys) and building the internal `SessionConfiguration` from them in
   the handler (`IdleTimeoutSeconds = minutes * 60`, since gopherstack's
   internal model tracks seconds).

Both proven via a real `aws-sdk-go-v2/service/athena` client round trip in
`wire_field_fixes_test.go`: `TestCreateDataCatalog_ConnectionTypeRealClient`
(Create/Update with `Parameters: {"connection-type": ...}` → `GetDataCatalog`
echoes it) and `TestStartSession_ExecutionRoleRealClient` (`StartSession`
with `ExecutionRole`/`SessionIdleTimeoutInMinutes` → `GetSession` echoes
both, converted to seconds). Hand-reverted `data_catalogs.go`,
`handler_data_catalogs.go`, `handler_sessions.go`, `interfaces.go` (plus
`export_test.go`'s now-mismatched call site) together, confirmed both tests
fail pre-fix (`ConnectionType`/`ExecutionRole` empty on the real client's
response), restored the fix.

`handler_data_catalogs_test.go`'s `TestHandler_DataCatalog_FederatedStatus`
and `TestHandler_DataCatalog_ListIncludesStatus` sent the wrong top-level
`ConnectionType` request key directly as raw JSON -- updated both to send
`Parameters: {"connection-type": ...}`, the real derivation path.

Gates: `go build`, `go vet`, `go test -race -count=1`, `golangci-lint run` —
all clean (`./services/athena/...`).

## 2026-08-29 (pagination-arithmetic sweep, wrapper-key-sweep-rds-cloudwatch-sqs-sns branch)

Census: `paginationStart` (`pagination.go`) is a shared threshold-search cursor
(`sort.Search` for the first key `>= boundary`, defaulting a full miss to `n` — the
end of the collection, never `0`) used by `ListNamedQueries`, `ListDataCatalogs`,
`ListPreparedStatements`, `ListWorkGroups`, `ListTagsForResource`. It is already the
appmesh-style safe-by-construction pattern this campaign is looking for — the bug class
(Class B/C: a scan-miss defaulting to offset 0) cannot be expressed here. Separately,
`pageTokenCodec.paginateQueryExecutionIDs` (`ListQueryExecutions`) uses
`sort.SearchStrings`, the same threshold-search shape, over an opaque HMAC-signed token.
`GetQueryResults` (`sql.go`) uses a plain numeric row-offset token, clamped
(`offset >= len(res.rows)` returns an empty page) before every slice — safe against
Class A. No hand-rolled equality-scan cursor exists anywhere in this service; this
service does not import `pkgs/page` (its own threshold-search codec/helper predates
and supersedes it). Verdict: correct, no bug found.

Added `pagination_arithmetic_test.go`: a real `aws-sdk-go-v2` typed-client boundary
walk over `ListWorkGroups` (N=7 workgroups + the default "primary", page size 3,
concatenation checked for completeness/no-dupes). The pre-existing
`TestListWorkGroups_Pagination_StaleTokenResumesStably`
(`handler_work_groups_test.go`) already covers the stale-cursor case end-to-end
(delete the boundary workgroup a token names, resume, assert it lands on the next
surviving item rather than restarting at offset 0) — a genuinely strong existing test,
not a gap.

Gates: `go build`, `go vet`, `go test -race -count=1`, `golangci-lint run` — all clean
(`./services/athena/...`).

## 2026-08-31: PARITY-gap targeting (gopherstack-6flj/21my)

Queue derivation: real `List*` ops in athena@v1.60.4 (16 total, athena has zero `Describe*`
ops) whose full name never appears verbatim anywhere in this file. Mechanical grep gave 5:
`ListCalculationExecutions`, `ListDatabases`, `ListNotebookMetadata`, `ListSessions`,
`ListTableMetadata`. All 5 turned out to be false positives from this file's grouped-row
notation (e.g. `Session (Start/Get/GetStatus/Terminate/List/ListNotebookSessions)` names
`ListSessions` only as the bare abbreviation `List`) -- the rows themselves already carry
`wire: ok`. Per this session's explicit "do not trust existing notes" mandate, verified
each independently against athena@v1.60.4's own deserializers/types rather than accepting
the `wire: ok` claim at face value.

`ListCalculationExecutions`, `ListDatabases`, `ListTableMetadata`, `ListNotebookMetadata`
came back genuinely clean: wrapper keys (`Calculations`/`DatabaseList`/`TableMetadataList`/
`NotebookMetadataList`) and every per-item field name verified byte-exact against
`awsAwsjson11_deserializeDocument*` (JSON protocol, case-sensitive, confirmed from
deserializers.go's function prefix -- no case-folding risk here unlike cloudfront's XML).

**`ListSessions` was not clean.** One real bug spanning both `GetSession` and
`ListSessions`, found by diffing the List item type against its singular Get sibling per
this issue's core heuristic:

1. **`GetSession`'s response (`handler_sessions.go`) emitted `s.NotebookVersion` under the
   `"EngineVersion"` key.** Real `GetSessionOutput.EngineVersion` (api_op_GetSession.go) is
   a distinct required-shape `*string` member (e.g. `"PySpark engine version 3"`), unrelated
   to `NotebookVersion` -- a wrong VALUE under a correct key and correct Go type (both
   strings), so no wrapper-key or type-mismatch sweep would have caught it; only a real
   client asserting the decoded value does. Fixed to emit the `pysparkEngineV3` constant
   (this backend's Sessions API is Spark-only, matching real Athena-for-Spark semantics).

2. **`SessionSummary` (`models.go`) had no `EngineVersion` field at all.** Real
   `types.SessionSummary.EngineVersion` (deserializers.go
   `awsAwsjson11_deserializeDocumentSessionSummary`, case `"EngineVersion"`) is a NESTED
   `*types.EngineVersion` OBJECT (`SelectedEngineVersion`/`EffectiveEngineVersion`) --  the
   same shape `ListEngineVersions` already returns -- not the flat string `GetSession` uses
   for the same English name. A genuine Get/List type divergence in the real API itself,
   not a gopherstack bug in isolation, but gopherstack modeled neither side's version of the
   field for `SessionSummary`, so `ListSessions`/`ListNotebookSessions` always decoded
   `EngineVersion` nil. Fixed: added the field, factored a shared `sessionSummaryOf` builder
   (`sessions.go`) used by both list ops, populated with
   `{SelectedEngineVersion: pysparkEngineV3, EffectiveEngineVersion: pysparkEngineV3}`.

Test: `TestSession_EngineVersion_RealClient` (`wire_field_fixes_test.go`), drives the real
aws-sdk-go-v2 client through StartSession -> GetSession -> ListSessions and asserts both the
flat `GetSession.EngineVersion` string and the nested `ListSessions[].EngineVersion` object.
Verified failing pre-fix by hand-revert (`GetSession.EngineVersion` decoded empty string;
`ListSessions[0].EngineVersion` decoded nil).

**Recorded, not fixed** (different axis -- state never tracked at all, not a naming
mismatch, so out of this issue's wire-shape scope): `TableMetadata.CreateTime`/
`.LastAccessTime` (real, optional `*time.Time` members, confirmed present in gopherstack's
own model with correct JSON tags) are never populated by any of the 3 call sites that
construct a `TableMetadata` (`ddl.go` x2, `store.go` x1) -- always the float64 zero value,
which `omitempty` then drops from the wire entirely. Right key, right type, just never
computed; a real client's `GetTableMetadata`/`ListTableMetadata.CreateTime` is always absent
regardless of when the table was actually created. Also recorded: `ListDatabases`/
`ListTableMetadata` (`handler_databases.go`) read no `NextToken`/`MaxResults` from their
request at all and the backend methods take no pagination parameters -- a real client's
`MaxResults` is silently ignored and every result page is unbounded. This is the same
never-honoured-pagination class already tracked in the `families: pagination` section above
for other ops, not a wrapper-key/per-item-name bug; not fixed this pass (bd: unfiled).

No hard-decode-error or panic findings this batch. No case-only mismatches (JSON protocol
here, not XML -- a case mismatch would be a hard failure, not silently tolerated, and none
was found). Pages fetched this batch: 0 (module cache used throughout).

Gates (`services/athena/` only, plus repo-wide `go vet`): `go build ./...` clean;
`go vet ./...` clean; `go test -race -count=1 ./services/athena/...` clean;
`golangci-lint run ./services/athena/...` 0 issues (one `golines -m 120` reformat applied
to `sessions.go` after the fix, scoped to the touched lines only). No `nolint` directives in
any file touched this batch (`models.go`, `sessions.go`, `handler_sessions.go`,
`wire_field_fixes_test.go`). `models.go` was touched (new `SessionSummary.EngineVersion`
field) -- `SessionSummary` is a derived list-view type, not part of `backendSnapshot`
(confirmed against `persistence.go`), so no snapshot version bump was needed;
`TestSnapshotVersionGuard` run anyway per this session's mandate and passed.

## 2026-09-12 (typed-client coverage sweep, gopherstack-n3zi)

Added `realclient_notebooks_sessions_and_catalogs_test.go` covering all 51 of athena's
typed-client-uncovered ops (per `cmd/clientcoverage`): capacity
reservation lifecycle, notebook lifecycle (create/export/import/update/
metadata/presigned URL/delete), session read/list/dashboard/terminate
ops, calculation execution lifecycle, prepared statement lifecycle,
named-query batch-get/update, data catalog list/delete, database/table
metadata reads, tags, and query-execution batch-get/list/runtime-stats/
stop.

**Three real bugs found and fixed, all invisible to every prior pass**
because none drove these ops through the real SDK client:

1. `CreatePresignedNotebookUrlOutput.AuthTokenExpirationTime` is a plain
   `*int64` on the real wire (athena@v1.60.4
   `api_op_CreatePresignedNotebookUrl.go`) -- its deserializer calls
   `strconv.ParseInt`, which errors outright on a fractional value. The
   shared `newSessionAuthToken()` helper returns a fractional
   epoch-seconds `float64` (correct for `GetSessionEndpointOutput`'s
   sibling field, which really is a smithy timestamp/`*time.Time`), but
   `handler_notebooks.go`'s `CreatePresignedNotebookUrl` response echoed
   that same fractional value under the int64-typed field -- every real
   client's call failed to decode the response at all, not just that
   field. Fixed by truncating to `int64` at that one call site only
   (`handler_notebooks.go`); `GetSessionEndpoint` untouched, still correct
   as a float.
2. Same bug class, `ListExecutors`/`Executor.StartDateTime`/
   `TerminationDateTime`: the real `types.ExecutorsSummary` (athena@v1.60.4
   types.go) models both as plain `*int64`, but gopherstack's `Executor`
   struct (`models.go`) declared them `float64` and populated
   `StartDateTime` from the same fractional `SessionStatus.StartDateTime`
   -- every real client's `ListExecutors` call on a session with an active
   executor failed to decode. Fixed by changing `Executor.StartDateTime`/
   `TerminationDateTime` to `int64` and truncating at the one construction
   site (`sessions.go`).
3. `StartSessionInput` has **no top-level `NotebookId` member** on the
   real wire at all -- confirmed against athena@v1.60.4 `serializers.go`'s
   `awsAwsjson11_serializeOpDocumentStartSessionInput`, which emits only
   `NotebookVersion`; the SDK's own doc comment on
   `EngineConfiguration.AdditionalConfigs` says NotebookId travels there
   instead ("add a key named NotebookId to AdditionalConfigs"). gopherstack's
   `startSessionInput` (`handler_sessions.go`) read a top-level
   `NotebookId` field that a real client never sends, so `Session.NotebookID`
   was always empty from any real client -- silently breaking
   `ListNotebookSessions`'s notebook association for every real caller.
   Fixed by extracting NotebookId from
   `EngineConfiguration.AdditionalConfigs["NotebookId"]` instead
   (`startSessionInput.notebookID()`). The pre-existing
   `TestHandler_ListNotebookSessions` unit test posted the old,
   wire-inaccurate top-level shape and only asserted HTTP status (not the
   session-notebook link), so it passed both before and after the fix
   without exercising the bug -- updated to post the real nested shape and
   assert the linked session actually appears in the list.

No persisted struct fields changed (Executor/CreatePresignedNotebookUrl
fields are derived/response-only, not part of `backendSnapshot`); no
version bump; no `snapshot_inventory.json` changes for this service this
pass.

Typed-client coverage: 19/70 -> 70/70 (100%).

Gates: `go build ./...` (whole module, clean). `go vet ./services/athena/...`
(clean). `go test -race -count=1 ./services/athena/...` (pass, including
the updated `TestHandler_ListNotebookSessions`). `golangci-lint run
--new-from-rev=HEAD ./services/athena/...` (0 issues). `cmd/paritylint`
stays at 0 FAIL.

## 2026-09-18 invented-field census (acceptguard)

CreateWorkGroup's handler read a "State" field CreateWorkGroupInput
(athena@v1.60.4) does not declare -- every real workgroup is created
ENABLED; State is only settable via UpdateWorkGroup. Removed the read;
rewrote `TestWorkGroup_StateValidation`'s create-side cases (which assumed
State was accepted/validated at creation) and added
`TestCreateWorkGroup_AlwaysEnabled_NoStateMember` proving the create path
now always yields ENABLED regardless of client input.

## 2026-10-03 (gopherstack-1izbr multi-region)

Athena is region-isolated: per-region sibling handlers: each non-home region gets a lazily built sibling Handler (own workgroups, queries, catalogs and janitor, region-correct ARNs) via `pkgs/regionpeers`. A sibling's GLUE data catalog resolves the Glue backend of its own region (`SetGlueSourceFactory`). Same-named resources coexist per region. Snapshots gain an additive `regions` key only when a sibling exists (no version bump; older snapshots restore). `NewHandler` alone stays single-region. Proof: `TestHandler_MultiRegionIsolation`, `TestHandler_MultiRegionPersistence`, `TestRegionIsolation/athena`, `TestInitializeServices_RegionAwareCrossServiceWiring`. Limitation: Non-home regions are not visible to the tagging-API bridge or the dashboard.

## Notes (2026-10-03 pass — gopherstack-uox6 value-semantics audit)

Fixed (list_default_workgroup_test.go): ListNamedQueries and ListQueryExecutions default to the primary workgroup ("If a workgroup is not specified, ... the primary workgroup"). Recorded: ListTableMetadata Expression ("A regex filter that pattern-matches table names") is matched unanchored; ListNotebookMetadata FilterDefinition.Name ("The name of the notebook to search for") is a prefix match, mode unspecified.

## 2026-10-03 (gopherstack-taq78 multi-region)

The Resource Groups Tagging API bridge now lists the request region's tagged resources and resolves TagResources/UntagResources by the ARN's region, superseding the earlier home-region-only limitation. Proof: `TestInitializeServices_TaggingBridgeFollowsRegion`.

## 2026-10-05 (reqfielddiff tier-2 pagination)

ListDatabases, ListTableMetadata, ListCalculationExecutions, ListNotebookMetadata, ListSessions, ListNotebookSessions, ListExecutors, ListCapacityReservations, ListEngineVersions and ListApplicationDPUSizes honour body MaxResults/NextToken (`pageByKey`, pagination.go: key-sorted, HMAC-signed token, default 50, forged token is InvalidRequestException). Proof: `TestRealClient_ListOpsHonourMaxResults`, `TestRealClient_ListOpsRejectForgedToken`.

## 2026-10-18: Parquet tables, Parquet CTAS/INSERT/UNLOAD, Presto function coverage (cefu7.8 / 49qct.12)

- Parquet read (`pkgs/parquetio`, parquet-go): ParquetHiveSerDe / MapredParquetInputFormat tables are read from S3 into the per-query SQLite store. Columns match by name, case-insensitively; a column absent from a file is NULL. Only columns the query references are decoded and `DataScannedInBytes` counts just those column chunks plus the footer (a `SELECT *` or `t.*` reads all). Hive `key=value` partitions work through the registered-partition path as for every format. Nested struct/array/map columns arrive as JSON text; date, timestamp (INT64/INT96), time and decimal are formatted as Athena prints them.
- Parquet write: CTAS (default format, as Athena), INSERT INTO a Parquet table and UNLOAD write real Parquet (column order preserved, nullable columns, decimal up to 38 digits, `parquet_compression`/`write_compression`/`compression` of SNAPPY, GZIP, ZSTD, LZ4, NONE). CTAS registers ParquetHiveSerDe/MapredParquetInputFormat/MapredParquetOutputFormat. Object names are `<queryId>_<seq>.parquet` (modeled on, not verified against, Athena). Nested types cannot be written (an array/map/struct result column is a JSON varchar).
- SQL: added regexp_extract/_all/regexp_replace/regexp_count/regexp_split, json_extract_scalar, json_extract, json_size, json_parse/json_format, date_parse, date_format, format_datetime, parse_datetime, from_iso8601_timestamp/_date, to_iso8601, from_unixtime, to_unixtime, day_of_week/dow, day_of_year, week, quarter, minute, second, millisecond, last_day_of_month, split, split_part, element_at, cardinality, contains, array_join, array_distinct, array_sort, array_max/min, array_position, array_remove, array_concat, slice, map_keys/map_values, MAP(keys, values), ARRAY[...] literals, UNNEST (arrays, maps, WITH ORDINALITY, correlated CROSS JOIN, standalone), lpad/rpad/reverse/starts_with/chr/codepoint/levenshtein_distance, md5/sha1/sha256/sha512/crc32, to_hex/from_hex/to_base64/from_base64, url_extract_*, greatest/least/ceiling/truncate/cbrt/rand/is_nan/is_finite/bitwise_*, and aggregates approx_percentile, arbitrary/any_value, max_by/min_by, array_agg, map_agg, histogram, count_if, bool_and/bool_or/every, stddev/variance (samp/pop), geometric_mean, covar_*/corr. JOINs (incl. RIGHT/FULL OUTER), CTEs and window functions were already supported through SQLite. Timestamp-with-zone values are returned as plain UTC timestamps. FROM-less SELECTs (and `FROM UNNEST(...)`) now run through the engine instead of the legacy evaluator.

### 2026-10-19 Trino SQL gaps (gopherstack-49qct.27)

Closed in the SQL translation layer (`engine_sql_*.go`, `engine_complex.go`,
`engine_projection.go`): subscripts and ROW field access, lambda functions,
INTERVAL arithmetic, grouping sets, partition projection and Trino complex-type
rendering. ARRAY/MAP values carry a `\x01` marker through SQLite so results
render Trino-style while JSON-typed and varchar text stay raw; CTAS/UNLOAD strip
it and keep JSON text. date_add on month/quarter/year now clamps to month end as
Trino does. Remaining gaps are listed in `items_still_open`.

## 2026-11-13 partition projection
Injected projection: string columns only, filter required, IN list at most 1,000 values; SHOW PARTITIONS does not list projected partitions. Sources: https://docs.aws.amazon.com/athena/latest/ug/partition-projection-supported-types.html and https://docs.aws.amazon.com/athena/latest/ug/partition-projection.html. SubstatementType remains unlisted at https://docs.aws.amazon.com/athena/latest/APIReference/API_QueryExecution.html.

- S3 Tables catalog (s3tablescatalog/<bucket>): CREATE TABLE (Iceberg, LOCATION omitted), CTAS, DROP TABLE and ListDatabases/GetDatabase/GetTableMetadata/ListTableMetadata are served from services/s3tables (the table is allocated through S3 Tables CreateTable, metadata.json written, pointer committed with the version token; a failed CTAS deletes the allocated table). Columns come from the table's current metadata.json, so col.field on ROW columns resolves at plan time. Docs: https://docs.aws.amazon.com/athena/latest/ug/s3-tables-getting-started.html.
- Delta deletion vectors follow PROTOCOL.md "Deletion Vector Descriptor Schema" (u/i/p storage, Z85, 1-byte version + size/data/CRC-32 framing); the inline example and the u-path example in the protocol document are asserted in pkgs/deltalog/dv_test.go. No real Delta writer is available offline, so the other fixtures are built to the spec in tests.
- Partition projection prunes each top-level OR branch separately (union of partitions) and folds column-free predicate operands (e.g. arithmetic, date_add, interval) through the engine before enumerating.
- Lambdas: array_sort(arr, comparator), map_zip_with and reduce_agg per https://trino.io/docs/current/functions/lambda.html, /array.html, /map.html and /aggregate.html; zip_with takes exactly two arrays in Trino.

## Emulator choices where the vendor is silent

- QueryExecution.SubstatementType is not modeled: the pinned SDK documents it only as "The kind of query statement that was run" with no enum or value list, so the vocabulary cannot be verified.

## Emulator choices where the vendor is silent

- ROW comparison (=, <>, <, <=, >, >=, ORDER BY, min, max) is rewritten at translate time to athena_row_compare / athena_row_sortkey / athena_row_min / athena_row_max when an operand is a ROW constructor, a CAST to ROW, or a column declared ROW or struct; a ROW expression reached any other way (a subquery alias, a function result) still compares as JSON text. NULL fields make an ordering comparison NULL.
- ORC and nested Parquet writers are checked against Apache Arrow's C++ readers (pyarrow) and read pyarrow-written ORC in every codec; the Iceberg manifests and metadata this emulator writes are checked only by its own reader and spec-driven unit tests.
- CTAS of ARRAY/MAP/ROW result columns into Parquet, ORC, Avro or Iceberg infers the Hive element types from the values (integral numbers become bigint, fractional double, anonymous ROW fields are named _field0, _field1); AWS types them from the query plan.
- Iceberg data files are split at write_target_data_file_size_bytes by encoding the group once and cutting equal row slices; AWS's exact split points are undocumented. Position-delete files are always written as Parquet.
- Iceberg time-travel, VACUUM/OPTIMIZE/MERGE error wording (MERGE_TARGET_ROW_MULTIPLE_MATCHES, the non-transactional Hive DELETE message) and ICEBERG_* error names follow Trino conventions and are unverified against live Athena.
- Partition projection failures (INVALID_TABLE_PROPERTY/EXCEEDED_LIMIT for a missing injected filter, an injected IN list over 1,000 values, a non-string injected column, an oversized enumeration) are modeled; the docs state only that these queries fail.
- Athena TIMESTAMP is millisecond precision (docs.aws.amazon.com/athena/latest/ug/data-types.html), so Iceberg and ORC/Parquet microsecond values are read and printed truncated to milliseconds.
- ORC TIMESTAMP values are read as wall-clock time from the 2015-01-01 base and the writer timezone is not applied.

### 2026-12-13: athena@v1.71.0 speaks restJson1

The SDK moved from awsJson1.1 to restJson1. The route table (`ops.json`) is generated from the SDK's
`schemas/schemas.go` by `task rest-ops-gen` (`cmd/restopsgen`); `TestOpsSpecCoversSDK` fails when it drifts.
`rest.go` merges the JSON body, path labels and query members (typed from the schema: `MaxResults` integer,
`RecursiveDeleteOption` boolean, `TagKeys` list) into the existing per-operation handler input and answers
with status 200 and a JSON body; errors carry `X-Amzn-Errortype` plus `message`/`Message` (status 400 for
every modeled client exception, 500 for InternalServerException; the only modeled non-400 status is the 416
of the new stream operation). REST routes are claimed only for requests signed for `athena` or carrying the
SDK `api/athena` user agent, so the generic `/tags/{ResourceARN}` and `/sessions` shapes never take other
services' traffic; the router pre-filters on the path prefixes in `routegates.AltGates()["Athena"]`
(`TestRoutesAreGated`). The awsJson1.1 path (`X-Amz-Target: AmazonAthena.<Op>`) still works for older SDKs
and CLIs.

### System tables and the Arrow result stream

- The system table configuration is one account-level record per Region (TableName is always ALL). Create on an existing configuration fails with InvalidRequestException, Get/Update on a missing one with ResourceNotFoundException (the docs name the Get case only; Update follows it), Delete of a missing one succeeds. KmsKeyArn must be a KMS ARN and is stored and echoed but nothing is encrypted. Tags set on create are reachable through the tag ops on `system-table-configuration/ALL`. Create replays a repeated ClientRequestToken. ListSystemTableStatuses reports the single QUERY_EXECUTIONS table, enabled while the configuration exists; no system table rows are ever published, since there is no table to query.
- GetQueryResultStream encodes the stored result set as an Arrow IPC stream (arrow-go) in batches of 1000 rows. The SDK documents no type mapping, so boolean, tinyint/smallint/integer/bigint, real/float and double map to the matching Arrow type and every other Athena type (including decimal, date, timestamp and nested types) is a string column carrying the same text GetQueryResults returns; a numeric column holding text that does not parse also becomes a string column. All fields are nullable. Range supports bytes=N-M, bytes=N- and bytes=-N (206 with Content-Range); a malformed header is InvalidRequestException and a start past the end is RangeNotSatisfiableException (416). The stream is built per call, so it is only stable between writes.
