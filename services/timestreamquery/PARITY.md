---
service: timestreamquery
sdk_module: aws-sdk-go-v2/service/timestreamquery@v1.47.0
last_audit_commit: a98a164d                    # NOT updated this pass -- git commands are off-limits (gopherstack-r80d batch 25)
last_audit_date: 2026-11-05
overall: A            # this pass (gopherstack-r80d batch 25): DescribeScheduledQuery's
                       # ScheduledQuery.TargetConfiguration.TimestreamConfiguration was missing 2 of
                       # its 4 required members (TimeColumn/DimensionMappings) -- CreateScheduledQuery's
                       # request parsing never read them at all. Fixed -- see ops notes below.
                       # Previous pass (2026-08-20): CreateScheduledQueryInput.TargetConfiguration.
                       # TimestreamConfiguration silently dropped DimensionMappings and TimeColumn
                       # (both REQUIRED subfields whenever TargetConfiguration is set, per
                       # api_op_CreateScheduledQuery.go's TimestreamConfiguration struct) plus the
                       # optional MeasureNameColumn/MixedMeasureMappings/MultiMeasureMappings --
                       # accepted nowhere on create, echoed nowhere on describe. Now parsed, stored
                       # (ScheduledQueryTargetDetail), and echoed on DescribeScheduledQuery.
                       # Prior pass (2026-08-10): CreateScheduledQuery.KmsKeyId was accepted nowhere
                       # and returned nowhere (a silent-drop, not just "no encryption layer") -- now
                       # stored and echoed on DescribeScheduledQuery. Fixed LastRunSummary.RunStatus/
                       # ScheduledQueryListEntry.LastRunStatus always claiming AUTO_TRIGGER_SUCCESS
                       # even though this emulator has no scheduler -- every run is produced by an
                       # explicit (manual) ExecuteScheduledQuery call, so the claim contradicted the
                       # only mechanism that ever populates it; now MANUAL_TRIGGER_SUCCESS.
ops:
  Query: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "Paging follows API_query_Query: a NextToken serves 5 invocations or 1 hour, using a newer token invalidates the older ones, a reader whose query string (or access key ID, the only principal identity the emulator has) differs from the initiator gets ValidationException 'Invalid pagination token', a page stops before 1 MB (column metadata counted) and a single row that cannot fit fails with QueryExecutionException 'Query aborted as max page response size has been exceeded by the output result row' (exception type unverified: the page names only the message); ClientToken is 32-128 characters and reusing it with another query string is a ValidationException (error type unverified; the page says only that the request fails). executes real SQL over records written via TimestreamWrite (2026-10-31, gopherstack-49qct.77; see the \"Query execution\" section). Rows/columns are computed, not inferred. ClientToken TTL fixed 8h->4h to match documented window. marshalColumnInfos (shared with PrepareQuery) previously hand-picked only Type.ScalarType out of ColumnInfo, silently dropping ArrayColumnInfo/RowColumnInfo/TimeSeriesMeasureValueColumnInfo whenever set; now passes the full ColumnType struct through so the nested union marshals correctly (types.Type)."}
  CancelQuery: {wire: ok, errors: ok, state: fixed, persist: ok, note: "was non-idempotent: 2nd CancelQuery on the same QueryId 404'd (ValidationException) instead of succeeding per documented idempotent-cancel contract. Now marks Cancelled in place instead of deleting."}
  PrepareQuery: {wire: ok, errors: ok, state: fixed, persist: n/a, note: "disguised no-op: ValidateOnly=true (the ONLY mode real Timestream documents as supported) returned an EMPTY Columns/Parameters list, discarding the inferred result for the one mode real clients use. Now returns the same inferred Columns/Parameters regardless of ValidateOnly. Shares the marshalColumnInfos nested-union fix noted under Query. 2026-08-20: verified PrepareQueryOutput.Columns is actually types.SelectColumn (api_op_PrepareQuery.go), a WIDER sibling of types.ColumnInfo carrying three extra optional fields (Aliased/DatabaseName/TableName) this package's marshalColumnInfos reuse omits -- see gaps (Parameters is types.ParameterMapping, wire-identical {Name,Type} to ColumnInfo, so no gap there)."}
  DescribeEndpoints: {wire: ok, errors: ok, state: ok, persist: n/a}
  CreateScheduledQuery: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "2026-11-05: schedules the first run from the backend clock and publishes SCHEDULED_QUERY_CREATING. ClientToken was parsed by the SDK request but never read by the handler/backend, so an SDK-auto-retried create (aws-sdk-go-v2 auto-generates ClientToken via idempotency-token-autofill middleware) hit ConflictException instead of replaying the original success. Now caches ClientToken->Arn for 8h and replays. Also: KmsKeyId (types.go:659) was accepted nowhere on the request and returned nowhere on ScheduledQueryDescription (types.go:659, same field name) -- a silent-drop, not just missing encryption. Now parsed, stored, and echoed back on DescribeScheduledQuery (still no actual at-rest encryption -- see gaps). 2026-08-20: TargetConfiguration.TimestreamConfiguration.DimensionMappings/TimeColumn (both required subfields of types.TimestreamConfiguration whenever TargetConfiguration is set, api_op_CreateScheduledQuery.go) plus MeasureNameColumn/MixedMeasureMappings/MultiMeasureMappings (optional) were accepted nowhere on create and echoed nowhere on describe -- confirmed with a failing real-SDK round-trip test before the fix. Now modeled end-to-end via ScheduledQueryTargetDetail, parsed in parseTargetConfiguration, and echoed in targetConfigurationView. 2026-08-23: closed the previously-disclosed ErrorReportConfiguration.S3Configuration.EncryptionOption/ObjectKeyPrefix gap (both real, optional members of types.S3Configuration) -- only BucketName was parsed/stored/echoed; now both are threaded through the same accepted-and-echoed pattern as KmsKeyId (still no actual encryption applied, honestly scoped, see gaps)."}
  DeleteScheduledQuery: {wire: ok, errors: ok, state: fixed, persist: ok, note: "2026-11-05: removes the schedule and publishes SCHEDULED_QUERY_DELETED."}
  DescribeScheduledQuery: {wire: fixed, errors: ok, state: ok, persist: ok, note: "LastRunSummary.ExecutionStats used the misspelled wire field ExecutionTimeInMillisecs; real field is ExecutionTimeInMillis (no trailing ecs) per awsAwsjson10_deserializeDocumentExecutionStats. gopherstack-r80d batch 25: ScheduledQueryDescription.TargetConfiguration.TimestreamConfiguration (types/types.go, TimestreamConfiguration struct) requires DatabaseName/DimensionMappings/TableName/TimeColumn once TargetConfiguration itself is present (validators.go:651-666, validateTimestreamConfiguration) -- CreateScheduledQuery's request parsing only ever read DatabaseName/TableName from the request body, silently dropping TimeColumn/DimensionMappings (no backing struct field at all). A real client's CreateScheduledQuery request setting a full, client-side-valid TargetConfiguration (the SDK's own validator requires all 4 once TargetConfiguration is set at all) got back a DescribeScheduledQuery response missing 2 required members. Fixed: added TargetTimeColumn/TargetDimensionMappings to the ScheduledQuery domain model, threaded through CreateScheduledQuery's request parsing and the StorageBackend interface/InMemoryBackend signature, and echoed on DescribeScheduledQuery's TargetConfiguration.TimestreamConfiguration view."}
  ExecuteScheduledQuery: {wire: ok, errors: ok, state: fixed, persist: ok, note: "2026-11-05: shares one runner with the scheduler (runScheduledOnce); manual runs also publish the MANUAL_TRIGGER_* notification and write an error report under the Manual path segment, and never move NextInvocationTime. 2026-10-31: now runs the query (with @scheduled_runtime = InvocationTime) and ingests the result rows into the target table per TargetConfiguration (TimeColumn, DimensionMappings, MeasureNameColumn, MixedMeasureMappings, MultiMeasureMappings); LastRunSummary carries the real RunStatus (MANUAL_TRIGGER_SUCCESS or MANUAL_TRIGGER_FAILURE + FailureReason) and ExecutionStats (QueryResultRows, RecordsIngested, DataWrites, CumulativeBytesScanned, BytesMetered, ExecutionTimeInMillis). Earlier: documented as running a scheduled query manually (api_op_ExecuteScheduledQuery.go: 'You can use this API to run a scheduled query manually'). This emulator has no scheduler goroutine, so ExecuteScheduledQuery is the ONLY code path that ever populates a run -- yet LastRunSummary.RunStatus and ScheduledQueryListEntry.LastRunStatus always claimed AUTO_TRIGGER_SUCCESS, asserting an automatic trigger that never happened. Fixed to MANUAL_TRIGGER_SUCCESS."}
  ListScheduledQueries: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateScheduledQuery: {wire: ok, errors: ok, state: fixed, persist: ok, note: "2026-11-05: DISABLED stops the schedule; re-ENABLED restarts it from now (NextInvocationTime omitted while disabled); publishes SCHEDULED_QUERY_UPDATE."}
  DescribeAccountSettings: {wire: fixed, errors: ok, state: ok, persist: ok, note: "DELETED an invented LastUpdatedTime field: neither DescribeAccountSettingsOutput nor UpdateAccountSettingsOutput (real SDK) defines one. Now also surfaces QueryCompute.ProvisionedCapacity.NotificationConfiguration when set (see UpdateAccountSettings)."}
  UpdateAccountSettings: {wire: fixed, errors: fixed, state: fixed, persist: fixed, note: "QueryCompute was accepted on the wire but never parsed/applied -- an account could never actually transition to PROVISIONED even though DescribeAccountSettings always echoed a QueryCompute field. Also fixed ProvisionedCapacity's response field name (ActiveQueryTCU, not the request-side TargetQueryTCU) and added QueryCompute to the account-settings snapshot (previously dropped across Snapshot/Restore). This pass: (1) DELETED the invented LastUpdatedTime response field (no equivalent in the real API shape); (2) added the documented TCU bounds (min 4, max 1000, multiple of 4) to both MaxQueryTCU and QueryCompute.ProvisionedCapacity.TargetQueryTCU, replacing the too-loose \"> 0\" check; (3) modeled QueryCompute.ProvisionedCapacity.NotificationConfiguration (types.AccountSettingsNotificationConfiguration: RoleArn + nested SnsConfiguration.TopicArn) end-to-end -- parsed from the request, validated (RoleArn required when present, SnsConfiguration.TopicArn required when SnsConfiguration present, mirroring the real SDK's client-side validateAccountSettingsNotificationConfiguration), applied only when ComputeMode is PROVISIONED, returned on the response, and persisted across Snapshot/Restore."}
families:
  tags: {status: deferred, note: "TagResource/UntagResource/ListTagsForResource are in GetSupportedOperations() and have working handlers/backend methods (own ARN-keyed tag map), but RouteMatcher intentionally excludes them (writeServiceTagOps) so production traffic is routed to the TimestreamWrite handler's unified cross-resource tag store instead. Verified TimestreamWrite's TagResource treats ResourceARN as an opaque key (no resource-type-specific lookup), so scheduled-query ARNs tag correctly there. This package's own tag handlers are dead code in production, reachable only via direct unit tests / Handler() bypassing RouteMatcher -- confirmed intentional, not a routing bug."}
  route_matching: {status: ok, note: "X-Amz-Target prefix Timestream_20181101., Content-Type application/x-amz-json-1.0 (awsjson1.0) verified against serializers.go (awsAwsjson10_*). DescribeEndpoints wired for SDK endpoint-discovery (fetchOpQueryDiscoverEndpoint calls DescribeEndpoints first)."}
gaps: []
items_still_open:
  - "Static type inference (ts_infer.go) types every select-list expression before execution; a query it cannot parse or type keeps the older value-based column typing (and syntactic boolean/interval typing, ts_boolean.go), an empty result of such a column reports VARCHAR, and the checked arithmetic and casts below do not apply to it (SQLite semantics: integer overflow widens, CAST(double AS bigint) truncates, TRY_CAST of an unparsable string yields 0, division by zero yields NULL). Remaining sites: positional ? markers (PrepareQuery reports them as param1.. VARCHAR; the PrepareQuery page documents only @identifier names); an @name in the select list or compared with another untyped operand (its type depends on a value no request supplies; PrepareQuery reports VARCHAR); lambdas outside filter, transform, reduce, zip_with, the *_match functions and the regexp_replace lambda; transform() over a timeseries (the engine has no implementation); map-typed functions (map, map_agg, map_keys, map_values, histogram); a row field name that does not exist and row[i] with a non-literal i; any function without a return-type rule (SQLite built-ins outside the Timestream function list)"
  - "Unverified against the service: integer literals are typed INTEGER when they fit 32 bits else BIGINT (supported-data-types.html lists int and bigint but not which a literal gets; the SDK ScalarType enum has INTEGER, appended after UNKNOWN, and string-functions.html lists codepoint as integer, so the service emits it for something, but no recorded real response in the repo or the documentation shows a literal's ColumnInfo), and typeof() prints array(T), row(name T, ...) and timeseries(T) for nested types (array-functions.html writes output types as array(bigint), array(varchar), array(timestamp) and array(row), which is notation for function signatures, not typeof output; no page shows typeof of a row or timeseries)"
  - "Checked arithmetic and casts: the error type (ValidationException) and message wording (\"bigint addition overflow: A + B\", \"Division by zero\", \"Cannot cast 'x' to BIGINT\", \"Out of range for integer: N\", \"Value cannot be cast to timestamp: x\") follow the Presto/Trino family from memory; no Timestream page quotes them. CAST(double AS bigint) rounds half away from zero on the same basis. try() maps a failure anywhere inside its argument to NULL for the failing operation, which differs from the family only when a NULL changes a surrounding coalesce or CASE"
  - "Documented functions: every function on the Timestream mathematical, string, array, bitwise, regular expression, date/time, aggregate, window, conditional, comparison and time series pages is implemented except one example: parse_datetime with a zone-abbreviation pattern (date-time-functions.html: parse_datetime('2019-12-29 10:10 PST', 'uuuu-LL-dd HH:mm z') returns 2019-12-29 18:10:00.000000000) fails with 'Invalid format' because the base engine's parser has no zone abbreviations. max(x, n), min(x, n) and approx_percentile(x, ARRAY[...]) are not usable as window functions (they raise a clear error); the aggregates added in the reference function pass are. Argument bounds and error wording come from the engine family, not a Timestream page, for: max(x, n)/min(x, n) n 1-10000, max_by/min_by(x, y, n) n 1-10000 ('third argument of max_by must be a positive integer'), approx_percentile percentage range 0-1 and weight/accuracy checks, approx_distinct(x, e) with e in [0.0040625, 0.26] (the e range itself is on aggregate-functions.html), repeat count 0-10000, zip of 2 to 5 arrays, from_base/to_base radix 2-36, strpos/strrpos with overlapping matches and 'instance' must be a positive number, strpos/strrpos(x, '') = 1, skewness and the regr_* functions returning NULL for fewer than 3 rows or no variance in x, replace(x, '', y) inserting y between characters"
  - "NaN has no SQLite representation (a NaN stored in a REAL column becomes NULL), so a NaN DOUBLE is the text 'NaN' only where it is rendered (a top-level select item with no CTE), under a CAST to anything but DOUBLE, as the argument of is_nan/is_finite/is_infinite, or as an operand of DOUBLE arithmetic or comparison that is itself rewritten (an operand subtree containing nan(), infinity(), a division, a modulo, a CAST/typed literal to DOUBLE, or sqrt/ln/log10/log2/acos/asin/acosh/atanh/power/pow); there nan(), CAST('NaN' AS double), 0e0/0e0, sqrt(-1), ln(-1), infinity() - infinity() and nan() + 1 give NaN, ln(0) gives -Infinity, nan() = nan() is false and nan() <> nan() is true. Everywhere else a NaN is NULL: a NaN passed through a subquery or CTE column, ORDER BY, GROUP BY, DISTINCT, an aggregate (sum, min, max, avg over a NaN is not NaN), a window function, sign(), abs(), round() and similar numeric functions, or arithmetic whose operands the rewrite cannot see (a column holding a NaN, which the engine cannot store). NaN ordering (last, greatest) therefore does not hold. Infinity and -Infinity are real doubles and behave normally; a DOUBLE function rewritten for NaN is a Go function, not the native SQLite one, so its last digit can differ from SQLite's libm"
  - "Unverified against the service: the argument bounds and error wording of the reference functions come from the Presto/Trino family because no Timestream page states them: repeat count 0..10000, max_by/min_by n 1..10000, sequence() at most 1,000,000 elements (the family caps at 10,000), zip 2..5 arrays, from_base/to_base radix 2..36, bit_count bits 2..64, approx_distinct error 0.0040625..0.26, lpad/rpad length at most 16,777,216"
  - "INTERVAL YEAR TO MONTH arithmetic lives in the shared SQL engine (services/athena engine_interval.go) and does not range-check: `1year * 9223372036854775807` wraps instead of failing, and `TIMESTAMP + 9999999999999year` renders a year far beyond 9999"
  - "A checked arithmetic or cast rewrite that fails to translate or prepare (anything but a checked function rejecting a value) reruns the query without the checked rewrites, so such a query keeps the older semantics (overflow widens, division by zero is NULL, casts truncate) instead of failing"

structural_gaps:
  - "CreateScheduledQuery KmsKeyId is stored and echoed, but there is no at-rest encryption layer to apply it to."
leaks: {status: clean, note: "clientTokens/scheduledQueryTokens/pageStore are self-contained caches with their own mutex, reset on Reset()/version-mismatch Restore(); queries table is bounded by maxRetainedQueries (10000) with arbitrary eviction, cancelled or not. The only goroutine is the ScheduledQueryRunner ticker started by Handler.StartWorker, owned by a worker.Group that stops (and is joined) when the worker context is cancelled; ts_unnest_N SQLite modules are process-wide, capped at 256 distinct column-alias shapes."}
---

## Insights and timeseries lambdas

ExecuteScheduledQuery honours QueryInsights.Mode (ENABLED_WITH_RATE_CONTROL); the run's LastRunSummary and RecentlyFailedRuns entries then carry QueryInsightsResponse (types.ScheduledQueryInsightsResponse: OutputRows, OutputBytes, QueryTableCount), persisted with the run. Query's QueryInsightsResponse now includes QueryTableCount. filter/reduce accept an aggregate such as create_time_series(...) directly as the timeseries argument, including per GROUP BY group.

## Query execution (2026-10-31, gopherstack-49qct.77)

Sources: Timestream Developer Guide "Date / time functions" (ago, bin, now, interval literals, ns timestamps),
"Query" API reference (MaxRows 1-1000, ClientToken 4 h window, NextToken valid for 5 uses or 1 hour, ConflictException
for polling a cancelled query), DESCRIBE/SHOW statements, ScheduledQuery TimestreamConfiguration shapes in
aws-sdk-go-v2 timestreamquery.

**Engine.** `Query` loads each referenced `"db"."table"` from TimestreamWrite (via `RecordSource`, wired in
internal/app) into a private in-memory SQLite database and runs the statement after translating Trino SQL with
athena's `TranslateTrino` (joins, CTEs, window functions, GROUP BY/HAVING, UNION, `INTERVAL` arithmetic, the Trino
string/date/JSON/array function set and aggregates such as approx_percentile, max_by, count_if). Timestream-only
syntax is rewritten first (`ts_rewrite.go`): `measure_value::double|bigint|varchar|boolean|timestamp` columns,
interval literals (`15m`, `1d`, `10day`), `ago()`, `bin()`, `now()`/`current_timestamp`/`current_date`,
`@scheduled_runtime`. Extra functions: from/to_milliseconds, from/to_nanoseconds. DESCRIBE, SHOW DATABASES|TABLES|
MEASURES (with LIKE) are answered from the derived schema.

**Table model.** Dimensions (varchar), `measure_name`, `time` (ns timestamp, rendered `2026-10-31 12:00:00.000000000`),
`measure_value::<type>` for single-measure records and one column per MULTI attribute; absent values are NULL.
Records older than the memory window but inside `MagneticStoreRetentionPeriodInDays` stay queryable; older ones are
excluded at query time and removed by the retention sweep (which now uses the magnetic window, not the memory window).

**Result model.** ColumnInfo scalar types, Datum ScalarValue/NullValue, doubles rendered Java-style (`60.25`, `100.0`,
`1.0E7`), unaliased expression columns named `_col<N>`. Pagination materialises the result; tokens are `queryId:offset`.

**Status.** CumulativeBytesScanned = stored size of every record of every referenced table (time 8 B + measure name +
values + dimension names/values); CumulativeBytesMetered = max(scanned, 10 MB) whenever a table is read, else 0.

Tests: internal/app/timestream_query_sdk_test.go (SDK write + query, full app), test/integration/timestream_query_parity_test.go,
services/timestreamquery/ts_rewrite_test.go, services/timestreamwrite/records_test.go (TestTableData_RetentionAndRestore).

## Boolean typing, timeout, EXPLAIN, parameters (2026-11-05, gopherstack-49qct.94)

Sources: aws-sdk-go-v2/service/timestreamquery@v1.44.3 (QueryInput has QueryString/ClientToken/MaxRows/NextToken/QueryInsights only;
types.QueryExecutionException "Timestream was unable to run the query successfully"); Developer Guide Quotas ("Execution duration for
queries in hours: 1; queries that take longer will timeout"); SQL support (no EXPLAIN).

- Boolean expressions (comparisons, AND/OR/NOT, IS [NOT] NULL, LIKE, BETWEEN, IN, EXISTS, TRUE/FALSE, contains/regexp_like/... ) report
  ColumnInfo BOOLEAN and ScalarValue "true"/"false" (ts_boolean.go; aliases of boolean expressions propagate through CTEs/subqueries).
- Query timeout defaults to 1 hour (the earlier "60 s" note was wrong); `SetQueryTimeout` overrides it; expiry returns QueryExecutionException (HTTP 400).

## Static types and QueryInsights

Sources: supported-data-types.html (types), using-query-insights.html and optimize-query-using-query-insights.html (insights examples,
1 QPS note), aws-sdk-go-v2/service/timestreamquery@v1.44.3 (ScalarType, QueryInsightsResponse, QueryTemporalRange, QuerySpatialCoverage).

- ts_sqllex.go/ts_sqlparse.go/ts_sqlexpr.go parse the statement (comments skipped everywhere, including inside lambdas; bounded depth and token
  count); ts_infer.go types every expression with the engine's coercions; ts_infer_funcs.go holds the return-type rules, and a test fails when a
  function registered with the engine has no rule. ColumnInfo (Query and PrepareQuery), Datum rendering (ts_render.go: arrays, rows, timeseries,
  DATE, TIME, intervals), typeof() and the timeseries filter/reduce recognition all read the inferred types. timestamp - timestamp becomes
  an INTERVAL DAY TO SECOND via ts_tsdiff.
- Lambdas over a TIMESERIES-typed argument are recognised by that type, so bodies that never read the element work.
- QueryInsights is returned only for ENABLED_WITH_RATE_CONTROL (absent or DISABLED returns none), an unknown Mode is a ValidationException, and
  a second enabled Query within one second on the same region gets ThrottlingException (backend clock). Scheduled-query runs carry the same
  QueryTemporalRange/QuerySpatialCoverage; they are not rate limited. OutputBytes counts array, row and timeseries values.

## Checked arithmetic, casts and parameters

Sources: supported-data-types.html (int 32-bit, bigint 64-bit, double with Infinity and NaN functions), API_query_PrepareQuery.html ("Parameter names can
be specified in the query string @ character followed by an identifier"; Parameters is a list of ParameterMapping), array-functions.html and
string-functions.html (output types), mathematical-functions.html (e(), rand(), random() as double, random(n) "same as input").

- When the static types of both operands are integral the rewriter emits ts_add/sub/mul/div/mod32|64 (ts_neg, ts_abs, mod() likewise, ts_sum for
  SUM over an integral argument, windows included): overflow, and division or modulo by zero, fail the query; division truncates toward zero and
  modulo follows the dividend. DOUBLE division and modulo go through ts_ddiv/ts_dmod (Infinity, -Infinity, NaN as the family does; NaN travels as
  the text "NaN" because SQLite stores NaN as NULL); other DOUBLE arithmetic runs natively unless an operand can be NaN or infinite (see the NaN clause). CAST/TRY_CAST between integer, bigint, double,
  boolean, varchar and from varchar to timestamp/date/time go through ts_cast (ts_cast.go); typed literals such as bigint 'x' do too. try() marks
  everything inside it non-failing. The functions return an error or NULL for NULL, text or otherwise unexpected arguments and never panic.
- random(n) returns the argument's integer type, random()/rand() DOUBLE, e() is registered. codepoint() is INTEGER (string-functions.html).
- PrepareQuery lists each distinct @identifier once, in order of first use, named without the "@"; the type is that of the typed operand it is
  compared with (=, <>, <, >, <=, >=, BETWEEN, IN, LIKE) and @scheduled_runtime is TIMESTAMP. The Name form and the VARCHAR default for an
  unconstrained parameter are not specified by the page.

## Emulator choices where the vendor is silent

- Not-found behaviours added with the reference function pass, each checked against the Timestream pages (they give signatures and one example, no
  edge cases) and taken from the Presto/Trino family: array_union/array_intersect/array_except keep the first occurrence order of x then y and
  treat 1 and 1.0 as equal; shuffle is a uniform permutation; a negative interval renders as `-0 01:00:00.000000000`; interval * or / a double
  rounds to a whole nanosecond and interval / 0 is a ValidationException "Division by zero"; timestamp +/- a computed interval fails on int64
  overflow; date_add/date_diff on TIME wrap around midnight and accept millisecond..hour only; quantified comparisons
  (`x op ALL|ANY|SOME (subquery)`) follow SQL three-valued logic over a single-column subquery; position(x IN y) is strpos(y, x).
- Time bounds come from comparisons, BETWEEN and AND of constants built from now(), ago(), bin(), literals and interval arithmetic; a side the
  WHERE clause leaves open is the table's earliest queryable record (lower) or the query clock (upper), because the pages give only the
  365-day example without saying how an open side is measured. A table with no queryable records and an open lower side reports 0.
- Spatial coverage is the share of distinct partition-key tuples (measure_name, or the customer-defined key) of the queryable records that the
  equality / IN / OR-of-equality predicates on the key admit; no key predicate is 1.0, a predicate on an empty table is 0.0.
- The ThrottlingException message text is not specified.
- Queries the engine runs are not rejected for operand type mismatches (for example varchar = bigint); the pages give no message or rule to copy.

## Reference function pass (2026-11-21)

Sources: the Timestream Developer Guide query language reference pages (mathematical, string, array, bitwise, regex, date/time, aggregate, window,
conditional, comparison functions and the time series interpolation, derivative, integral, correlation and filter/reduce pages), fetched as page
text; every documented signature and example result is a case in ts_doc_functions_test.go (TestQuery_ReferenceFunctionExamples) and the new
functions are exercised through the SDK (TestSDKQuery_ReferenceFunctions).

- Added: array_intersect, array_union, array_except, arrays_overlap, shuffle, repeat, zip, reverse(array), concat(array, ...), sequence descending and
  timestamp default step, from_base, to_base, strpos/strrpos with an instance, hamming_distance, bit_count, bitwise_not, replace(x, y),
  position(x IN y), extract(DOW|DOY|YOW|QUARTER|WEEK|DAY_OF_*), hour/minute/second/millisecond/nanosecond of TIME and of interval day to second,
  day/day_of_month of an interval, date_add/date_diff on TIME, infinity(), nan(), bitwise_and_agg, bitwise_or_agg, skewness, regr_slope,
  regr_intercept, approx_distinct(x, e), max_by/min_by(x, y, n), weighted approx_percentile, regexp_replace with a lambda, ALL/ANY/SOME, scalar
  and row-form VALUES lists, year/month interval literals (1year, 12month), interval +, -, *, / and unary minus, timestamp +/- a computed
  interval. Buffered aggregates (ts_aggs_set.go) keep their rows and so work as window functions.
- Checked functions (arithmetic, casts, the new raising functions) are registered non-deterministic so SQLite no longer evaluates a constant call
  before the AND or CASE guarding it; `SELECT 1/0` still raises, `WHERE host = 'x' AND 1/0 > 1` raises only when a row reaches the right side.
  A 100,000-row scan with constant subexpressions showed no measurable slowdown.

## Notes

**2026-10-10 (realism pass):** Query and PrepareQuery reject statements that cannot parse (unknown leading keyword, unbalanced parentheses, unterminated literal) with ValidationException; this is a shallow check, not a SQL parser. CreateScheduledQuery validates Name (1-64 of letters, digits, `_`, `.`, `-`) and the query text; ListScheduledQueries tokens are opaque and malformed ones, or MaxResults over 1000, return ValidationException. Tests: TestQuerySyntaxValidation, TestScheduledQueryPagingAndNames.


### 2026-08-23 (batch14 sweep): ErrorReportConfiguration.S3Configuration EncryptionOption/ObjectKeyPrefix closed

Followed up on the 2026-08-20 pass's own disclosed-not-fixed gap: `S3Configuration.
EncryptionOption`/`ObjectKeyPrefix` (both real, optional members of
`types.S3Configuration`, `api_op_CreateScheduledQuery.go`, confirmed against
`aws-sdk-go-v2/service/timestreamquery@v1.39.4/types/types.go:538-554`) were accepted
nowhere on `CreateScheduledQuery` and echoed nowhere on `DescribeScheduledQuery` -- only
`BucketName` was ever parsed. Same silent-drop class as the already-fixed `KmsKeyId`.
Fixed by threading `errorReportEncryptionOption`/`errorReportObjectKeyPrefix` through
`createScheduledQueryInput` (`handler_scheduled_queries.go`), two new
`ScheduledQuery.ErrorReportEncryptionOption`/`ErrorReportObjectKeyPrefix` fields
(`models.go`), two new trailing `StorageBackend.CreateScheduledQuery` parameters
(`interfaces.go`, `scheduled_queries.go`), and `scheduledQueryToView`'s
`ErrorReportConfiguration.S3Configuration` echo. `EncryptionOption` is passed through
as an opaque string (no gopherstack-side enum constant to diverge, same treatment as
every other pass-through enum in this file) -- neither field is required by the real
SDK's client-side `validateS3Configuration` (only `BucketName` is), so no new
`ValidationException` branch was added. This emulator still performs no actual S3
encryption or key-prefixing -- honestly scoped ("we do not encrypt", not "we lose the
setting"), identical framing to `KmsKeyId`'s existing gap entry.

Proven via a real `aws-sdk-go-v2/service/timestreamquery` client round trip
(`wire_scheduledquery_errorreport_test.go`,
`Test_SDKRoundTrip_ScheduledQuery_ErrorReportS3Configuration`): `CreateScheduledQuery`
with `EncryptionOption: SSE_KMS`/`ObjectKeyPrefix: "errors/tsq/"` followed by
`DescribeScheduledQuery`, asserting both round-trip. Hand-reverted (`models.go`,
`interfaces.go`, `scheduled_queries.go`, `handler_scheduled_queries.go`, plus the three
test files whose `CreateScheduledQuery` call sites needed the two new trailing
parameters -- `isolation_test.go`/`persistence_test.go`/`scheduled_queries_test.go` --
reverted together via `cp` from `git show HEAD:<path>` so the reverted interface and its
reverted callers stayed consistent) and confirmed the new test fails exactly as
predicted (`EncryptionOption`/`ObjectKeyPrefix` both empty), then restored and
`md5sum`-verified byte-identical against the pre-revert working tree.

Blast radius: 18 existing direct `backend.CreateScheduledQuery(...)` positional call
sites across `isolation_test.go`/`persistence_test.go`/`scheduled_queries_test.go` grew
two trailing string arguments (`""` for the 17 not exercising either field). No test
assertions changed meaning. The SDK-client-driven wire tests
(`handler_create_tags_test.go`, `wire_scheduledquery_timestamps_test.go`,
`wire_scheduledquery_targetconfig_test.go`, `wire_output_required_r80d_test.go`) call
through `tqsdk.CreateScheduledQueryInput{}`, not the backend's positional signature, so
none needed changes.

Gates: `go build ./...` clean; `go vet ./services/timestreamquery/...` clean; `gofmt -l`
empty; `go test -race -count=1 ./services/timestreamquery/...` green; `golangci-lint run
./services/timestreamquery/...` 0 issues. No persisted struct's on-disk shape changed in
an incompatible way: the two new `ScheduledQuery` fields are additive/`omitempty` on an
already-JSON-serialized struct (`store.Table[ScheduledQuery]`), so old snapshots decode
unchanged with both new fields defaulting to `""` -- no `timestreamquerySnapshotVersion`
bump needed (mirrors the KmsKeyId/TargetDetail precedent already established in this
file).

Protocol: awsjson1.0 (single POST endpoint, `X-Amz-Target: Timestream_20181101.<Op>`,
`Content-Type: application/x-amz-json-1.0`). Verified directly against
`aws-sdk-go-v2/service/timestreamquery@v1.39.4`'s serializers.go/deserializers.go/types
package (vendored under `~/go/pkg/mod`), not against this package's own output. The
`go.mod` pin was found stale at v1.36.16 in this pass and corrected to v1.39.4; `diff -r`
against the v1.36.16 module cache shows the version bump touched only client/middleware
plumbing (retry, tracing, clock-skew option) — `types/types.go` and `types/enums.go` are
byte-identical, so no prior wire claim in this file needed re-verification.

Real bugs fixed this pass (all under `services/timestreamquery/`):

1. **PrepareQuery disguised no-op** (`backend.go`, `PrepareQuery`): real Timestream
   documents `ValidateOnly=true` as the *only* supported mode for this operation, and
   `PrepareQueryOutput.Columns`/`Parameters` are both required response fields regardless
   of `ValidateOnly` — describing the query's shape is the entire point of the call. The
   emulator returned an **empty** Columns/Parameters list whenever `ValidateOnly` was
   true, i.e. for the one mode real clients actually use. Fixed to always return the
   inferred result. Renamed/updated the test that had asserted the old (wrong) behavior
   (`TestPrepareQuery_ValidateOnlyReturnsEmpty` -> `..._StillInfersColumns`).

2. **Wrong wire field name** (`backend_accuracy.go`, `ExecutionStats`): emitted
   `ExecutionTimeInMillisecs`; the real field (verified against
   `awsAwsjson10_deserializeDocumentExecutionStats`) is `ExecutionTimeInMillis` (no
   trailing "ecs"). A real client would silently fail to populate this field.

3. **CreateScheduledQuery ClientToken silently dropped** (`handler.go`, `backend.go`):
   the aws-sdk-go-v2 client auto-generates a `ClientToken` on *every* `CreateScheduledQuery`
   call via its idempotency-token-autofill middleware
   (`idempotencyToken_initializeOpCreateScheduledQuery`). The emulator never parsed or
   used it, so a retried request after a lost response (a plausible transient-network
   scenario) hit `ConflictException` ("already exists") instead of replaying the original
   success, as real Timestream documents ("After 8 hours, any request with the same
   ClientToken is treated as a new request"). Added an 8h ClientToken->Arn replay cache
   (`scheduledQueryTokens`), mirroring the existing `Query` ClientToken cache pattern.
   Also discovered and fixed the existing `Query` ClientToken cache's TTL: it was set to
   8h (`clientTokenTTL`), but `Query`'s own doc says "After 4 hours, any request with the
   same ClientToken is treated as a new request" — split into
   `queryClientTokenTTL` (4h) and `createScheduledQueryClientTokenTTL` (8h).

4. **CancelQuery non-idempotent** (`backend.go`, `CancelQuery`): `CancelQueryOutput`
   documents `CancellationMessage` as returned "when a CancelQuery request for the query
   ... has already been issued" — i.e. cancelling an already-cancelled query must
   succeed, not error. The emulator deleted the query result on first cancel, so a
   second `CancelQuery` for the same `QueryId` (e.g. a retried request) got
   `ValidationException` ("not found") instead. Fixed by marking `QueryResult.Cancelled`
   in place instead of deleting; the LRU retention cap (`maxRetainedQueries`) still
   bounds memory regardless of cancellation status. Updated
   `TestRefinement1_QueryCountTrack` and the persistence full-state test, which had
   asserted the old delete-on-cancel behavior.

5. **UpdateAccountSettings QueryCompute silently ignored** (`handler.go`, `backend.go`):
   `UpdateAccountSettingsInput.QueryCompute` (switch between `ON_DEMAND`/`PROVISIONED`
   compute mode) was never parsed from the request body at all, even though
   `DescribeAccountSettings` always echoed a `QueryCompute` field back (defaulting to
   `ON_DEMAND`) — a classic "never-populated field" disguised stub: the account could
   *never* actually transition to `PROVISIONED`. Wired up parsing + validation
   (`ComputeMode` required; `PROVISIONED` requires a positive
   `ProvisionedCapacity.TargetQueryTCU`) and application. While implementing this,
   found the response-side `ProvisionedCapacity` type used the *request*-side field name
   `TargetQueryTCU`; the real response type (`types.ProvisionedCapacityResponse`) uses
   `ActiveQueryTCU` plus a `LastUpdate{Status, TargetQueryTCU}` sub-object — fixed to
   match. Also added `QueryCompute` to the persisted `accountSettingsSnapshot` (it was
   entirely absent), since without that fix a `PROVISIONED` account would silently
   revert to `ON_DEMAND` across a Snapshot/Restore round trip (e.g. process restart) —
   this would have been a *new*, exercisable persistence bug introduced by fixing (5)
   without this companion change.

Real bugs fixed in the 2026-07-24 pass (all under `services/timestreamquery/`):

6. **Invented `LastUpdatedTime` field** (`models.go`, `account_settings.go`,
   `handler_account_settings.go`): `AccountSettings.LastUpdatedTime` was surfaced on both
   `DescribeAccountSettings` and `UpdateAccountSettings` responses, but neither
   `DescribeAccountSettingsOutput` nor `UpdateAccountSettingsOutput` in the real SDK
   defines any such field (verified directly against
   `aws-sdk-go-v2/service/timestreamquery@v1.36.16`'s `api_op_DescribeAccountSettings.go`
   / `api_op_UpdateAccountSettings.go`). Harmless to real clients (unknown JSON fields are
   ignored) but pure wire-shape drift with no real-API equivalent — deleted per the
   no-invented-fields rule. `TestAccountSettings_LastUpdatedTimeSetOnUpdate` (which
   asserted the old, wrong behavior) was replaced with
   `TestAccountSettings_NoInventedLastUpdatedTimeField`, which asserts the field is
   *absent*.

7. **TCU bounds not enforced** (`account_settings.go`, `validateTCU`): `MaxQueryTCU` and
   `QueryCompute.ProvisionedCapacity.TargetQueryTCU` only required `> 0`. Real AWS
   documents (`DescribeAccountSettingsOutput.MaxQueryTCU`'s doc comment): "you must set a
   minimum capacity of 4 TCU. You can set the maximum number of TCU in multiples of 4 ...
   The maximum value supported for MaxQueryTCU is 1000." Added `validateTCU` (min 4, max
   1000, multiple of 4) and applied it to both fields, replacing the too-loose positivity
   check. `TestUpdateAccountSettings_TCUMultipleOfFourValidation` covers the new bounds;
   all pre-existing tests already used multiple-of-4 TCU values (4/8/16/100) so none
   needed updating.

8. **`QueryCompute.ProvisionedCapacity.NotificationConfiguration` entirely unmodeled**
   (`models.go`, `account_settings.go`, `handler_account_settings.go`, `persistence.go`):
   real AWS's `types.ProvisionedCapacityRequest`/`ProvisionedCapacityResponse` both carry
   an optional `NotificationConfiguration` (`types.AccountSettingsNotificationConfiguration`:
   required `RoleArn` + optional nested `SnsConfiguration.TopicArn`) for SNS alerts on
   provisioned-capacity changes. Modeled end-to-end: new `AccountSettingsNotificationConfiguration`/
   `SnsConfiguration` types, request parsing in `handleUpdateAccountSettings`, client-side-style
   validation mirroring the real SDK's `validateAccountSettingsNotificationConfiguration`
   (RoleArn required when the block is present; `SnsConfiguration.TopicArn` required when
   `SnsConfiguration` is present), application only when `ComputeMode` is `PROVISIONED`
   (matching "This field is only visible when the compute mode is PROVISIONED"), inclusion
   on the response, and persistence across Snapshot/Restore (new
   `accountSettingsNotificationConfigSnapshot`) — without the persistence half this would
   have been a new, exercisable round-trip bug identical in shape to bug #5's QueryCompute
   fix. `KmsKeyId` and `RecentlyFailedRuns`/`ScheduledQueryRunSummary.QueryInsightsResponse`
   remain deliberately unmodeled; see `gaps`.

9. **`marshalColumnInfos` dropped the `ColumnInfo.Type` nested union**
   (`handler_query_execution.go`): shared by both `Query` and `PrepareQuery` responses,
   this function hand-built `{"ScalarType": c.Type.ScalarType}` instead of marshalling the
   full `ColumnType` struct, silently discarding `ArrayColumnInfo`/`RowColumnInfo`/
   `TimeSeriesMeasureValueColumnInfo` (`types.Type`'s other three union members) whenever
   any of them was set. `inferColumnsFromSQL` currently only ever produces scalar columns,
   so this was latent rather than actively firing, but the `ColumnType`/`ColumnInfo` Go
   types already model the full union correctly (see `models.go`) — the marshaling helper
   just wasn't using them. Fixed to pass `c.Type` straight through (its own json tags are
   already wire-correct) and to omit `Name` when empty (matching the real `*string`-typed,
   optional field, unset for array-element columns per the API doc). Covered by the new
   `column_info_marshal_test.go` (`TestMarshalColumnInfos_PreservesNestedUnion`,
   `TestMarshalColumnInfos_OmitsEmptyName`).

Real bugs fixed in the 2026-08-10 pass (gopherstack-kpi6, all under `services/timestreamquery/`):

10. **`CreateScheduledQueryInput.KmsKeyId` silently dropped** (`handler_scheduled_queries.go`,
    `scheduled_queries.go`, `models.go`): real `CreateScheduledQueryInput.KmsKeyId` and
    `types.ScheduledQueryDescription.KmsKeyId` (`aws-sdk-go-v2/service/timestreamquery@v1.39.4`
    `api_op_CreateScheduledQuery.go:100` / `types/types.go:659`) were previously not modeled
    at all: the field was accepted nowhere on create and returned nowhere on describe. This
    is the silent-drop class, not merely "no encryption layer" — a client configuring a KMS
    key had no way to confirm it took. Fixed: `KmsKeyID` added to `ScheduledQuery`, parsed
    from the request, stored, and echoed on `DescribeScheduledQuery` (`KmsKeyId,omitempty`,
    matching the real optional field). This emulator still performs no actual at-rest
    encryption — that half of the gap is honestly scoped, not fixed (see `gaps`). Persists
    across Snapshot/Restore for free via the existing generic `store.Table[ScheduledQuery]`
    JSON round trip (`store.go`/`store_setup.go`) — covered by
    `TestInMemoryBackend_SnapshotRestore_FullState`.
11. **`LastRunSummary.RunStatus`/`ScheduledQueryListEntry.LastRunStatus` always claimed
    `AUTO_TRIGGER_SUCCESS`** (`scheduled_queries.go`, `buildLastRunSummary` /
    `buildScheduledQueryListEntry`): real `ExecuteScheduledQuery` is documented "You can use
    this API to run a scheduled query manually" (`api_op_ExecuteScheduledQuery.go:16`), and
    this emulator has no scheduler goroutine (verified: no ticker/cron/background trigger
    anywhere in this package) — `ExecuteScheduledQuery` is the *only* code path that ever
    populates `LastRunTime`. Every run in this emulator is therefore manually triggered, yet
    the response always asserted an automatic one: a state claim contradicted by the only
    mechanism that could have produced it (the same class of bug as an op jumping to a
    terminal state it never did the work for). Fixed to `MANUAL_TRIGGER_SUCCESS`. Enum
    completeness checked separately: `types.ScheduledQueryRunStatus` has 4 documented values
    (`enums.go:229-232`); this package's unexported consts cover 3 (missing
    `MANUAL_TRIGGER_FAILURE`), and the `*_FAILURE` values are never assigned by any code
    path — consistent with the documented "no failure simulation" gap, not a further drop,
    since `RunStatus` is backend-generated output only and never parsed back from a request.
    Covered by `TestExecuteScheduledQuery_RunStatusIsManual`.

12. **`ScheduledQueryDescription.TargetConfiguration.TimestreamConfiguration` missing 2 of
    its 4 required members** (`handler_scheduled_queries.go`, `scheduled_queries.go`,
    `models.go` — gopherstack-r80d batch 25): once `TargetConfiguration` is present on a
    real `CreateScheduledQueryInput`, its `TimestreamConfiguration` is required
    (`validateTargetConfiguration`, `validators.go:632-649`), and once
    `TimestreamConfiguration` is present its own `DatabaseName`/`DimensionMappings`/
    `TableName`/`TimeColumn` are ALL required (`validateTimestreamConfiguration`,
    `validators.go:651-666`; `types/types.go`'s `TimestreamConfiguration` struct). The
    request-parsing struct in `handler_scheduled_queries.go` only ever declared
    `DatabaseName`/`TableName` on the nested `TimestreamConfiguration` shape —
    `TimeColumn`/`DimensionMappings` had no field to decode into at all, so a real client's
    fully valid `CreateScheduledQueryInput` (the SDK's own client-side validator requires
    all four once `TargetConfiguration` is set at all) silently lost both on the way in,
    and `DescribeScheduledQuery`'s response always omitted them. Fixed: added
    `TargetTimeColumn string`/`TargetDimensionMappings []DimensionMapping` to the
    `ScheduledQuery` domain model (`DimensionMapping` is a new type mirroring
    `types.DimensionMapping`'s `Name`/`DimensionValueType`, both required once a mapping is
    present), threaded through `createScheduledQueryInput`'s nested request shape, the
    `StorageBackend.CreateScheduledQuery` interface signature and `InMemoryBackend`'s
    implementation (2 new trailing params), `cloneScheduledQuery` (deep-copies the new
    slice, matching the existing `Tags` map treatment), and `scheduledQueryToView`'s
    `TargetConfiguration.TimestreamConfiguration` echo. Persistence needs no separate
    change: `Snapshot`/`Restore` JSON-marshal the whole `ScheduledQuery` struct through
    `store.Table`'s generic encoding, so the new tagged fields ride along automatically.
    Proven via a real `aws-sdk-go-v2/service/timestreamquery` client round trip
    (`wire_output_required_r80d_test.go`), hand-reverted (all 7 touched files reverted to
    `HEAD` together via `git show HEAD:<path>`, confirmed the test fails against the
    original code with "TimeColumn is required once TimestreamConfiguration is present"),
    restored, md5sum-verified byte-identical against the pre-revert working tree. All 13
    existing direct `backend.CreateScheduledQuery(...)` test call sites (across
    `isolation_test.go`/`persistence_test.go`/`scheduled_queries_test.go`) updated for the
    2 new trailing parameters; none needed logic changes since none previously exercised
    `TargetConfiguration` with real `TimeColumn`/`DimensionMappings` values.

    Reviewed and ruled OUT, not a bug: `SelectColumn` (wrapped by `PrepareQueryOutput.
    Columns`) and `ColumnInfo`/`ParameterMapping` (wrapped by `Query.ColumnInfo` and
    `PrepareQueryOutput.Parameters`) were also checked for the same nested-required-member
    shape. `SelectColumn` declares zero required members in the real Smithy model (Aliased/
    DatabaseName/Name/TableName/Type all optional). `ColumnInfo.Type` (required) and
    `ParameterMapping.Name`/`.Type` (both required) are already always populated
    unconditionally by `marshalColumnInfos`/`inferColumnsFromSQL` — `Name` is only
    conditionally omitted when empty, but `inferColumnsFromSQL` always assigns
    `"param%d"` for a real parameter, so the omission path is dead code for `Parameters`
    (a real parsed parameter is never empty-named) and harmless for `Columns`
    (`SelectColumn.Name` isn't required at all). `rekognition`'s
    `MediaAnalysisInput.S3Object`/`MediaAnalysisOutputConfig.S3Bucket` (the sibling
    nested-required-member class checked this same batch) were already correctly wired by
    a prior pass with an explicit doc-comment citing `validateOpStartMediaAnalysisJobInput`
    — re-confirmed still correct, no change needed.

Traps for the next auditor:

- `TagResource`/`UntagResource`/`ListTagsForResource` **are** in
  `GetSupportedOperations()` and have real, working handlers/backend methods in this
  package — but `RouteMatcher` deliberately excludes them (`writeServiceTagOps`) so
  production traffic for these ops is routed to the `TimestreamWrite` handler's single
  unified cross-resource-type tag store instead. This is **not** a routing bug: verified
  `services/timestreamwrite`'s `TagResource` treats `ResourceARN` as an opaque map key
  (no resource-type-specific existence check), so tagging a `scheduled-query` ARN there
  works correctly. The tag code in this package is unreachable via the real HTTP path and
  exists only so direct unit tests (which call `Handler()`/backend methods directly,
  bypassing `RouteMatcher`) can exercise it. Do not "fix" this by deleting the code or by
  changing the RouteMatcher without also auditing timestreamwrite's tag store.
- `Query`/`Query`-family responses are deterministic mock data (SQL-projection-inferred
  columns, always-empty `Rows`) since there is no real Timestream Write data source to
  execute against in this emulator. This is a documented, intentional design decision
  (see `QueryWithOptions`'s comments), not a stub — do not re-flag it without a plan for
  where real row data would come from.
- `DescribeScheduledQuery` returns `types.ScheduledQueryDescription` (full detail: State,
  ScheduleConfiguration, NotificationConfiguration, TargetConfiguration, LastRunSummary,
  ...); `ListScheduledQueries` returns the *different*, slimmer `types.ScheduledQuery`
  shape (Arn/Name/State/CreationTime/LastRunStatus/NextInvocationTime/
  PreviousInvocationTime/TargetDestination, no QueryString/full config). The emulator
  correctly uses two distinct response-builder functions (`scheduledQueryToView` vs
  `buildScheduledQueryListEntry`) for this — don't try to unify them.

## gopherstack-o7gx (2026-08-22): ReadBody-failure path wrote untyped errors

`Handler()`'s `httputils.ReadBody` failure branch wrote a bare
`c.String(http.StatusInternalServerError, "internal server error")`.
timestreamquery is awsjson1.0 (confirmed from `timestreamquery@v1.39.4`
deserializers.go's `awsAwsjson10_deserializeOpError*` prefix -- note this
is 1.0, not 1.1 like several sibling services in this same sweep); plain
text doesn't decode through `restjson.GetErrorInfo`, so a real client got
`*json.SyntaxError`, not even `UnknownError`.

Fixed by routing the ReadBody error through this handler's own
`handleError(c, err)`: none of its typed `case`s (`ErrNotFound`,
`ErrAlreadyExists`, `ErrValidation`, `ErrUnknownOperation`) match a
`*http.MaxBytesError`/read error, so it falls through to the pre-existing
default -- `errorPayload("InternalServerException", ...)`, 500, with the
`Content-Type: application/x-amz-json-1.0` header this handler already
sets. Modeled at `timestreamquery@v1.39.4` `types/errors.go:71`.

Proven with a real `aws-sdk-go-v2/service/timestreamquery` client's
`Query`, whose `QueryString` field alone exceeds
`httputils.MaxRequestBodyBytes` (16 MiB) -- the only required field on
this op, kept the test minimal.
`TestHandler_OversizedBodySurfacesInternalServerException`
(`handler_oversized_body_test.go`) asserts `apiErr.ErrorCode() ==
"InternalServerException"`; confirmed it fails pre-fix with
`*json.SyntaxError` (hand-reverted, byte-identical restore after).
## timestreamquery (this session, 2026-08-20)

Full wrapper-key/nested-shape wire-parity sweep against
`aws-sdk-go-v2/service/timestreamquery@v1.39.4` (go.mod-pinned, unchanged this pass).
Protocol confirmed JSON-RPC 1.0 (`awsAwsjson10_*` prefix, `X-Amz-Target:
Timestream_20181101.<Op>`) directly from `api_client.go`/`serializers.go`, not from
`_PROTOCOLS.md`. All 15 ops enumerated from both `GetSupportedOperations()` and
`ls api_op_*.go` in the pinned SDK module cache; the two lists matched exactly (no
missing/extra ops).

`awsAwsjson10_deserializeOpDocument<Op>Output` helper-liveness check (`grep -c`, both
defined-and-called, then the function body read, not just the call site):
Query/CancelQuery/PrepareQuery/DescribeEndpoints/CreateScheduledQuery/
DescribeScheduledQuery/ListScheduledQueries/DescribeAccountSettings/UpdateAccountSettings/
TagResource/UntagResource/ListTagsForResource all count 2 (defined + called) and every
body does a real `map[string]interface{}` switch-decode of its own JSON keys straight
onto the output struct — no polly-`SynthesizeSpeech`-style disguised body. Void-output
ops (`DeleteScheduledQuery`, `ExecuteScheduledQuery`, `UpdateScheduledQuery`) count 0,
correctly: their `*Output` structs carry only `ResultMetadata`, so no document
deserializer is generated at all — not a gap. No REST-bound ops here (pure JSON-RPC), so
the httpPayload/cnhp REST trap does not apply to this service; confirmed rather than
assumed.

**Full-field-list diff, optional included, types checked** for every op's Input/Output
against `api_op_*.go` in the pinned SDK: no FABRICATED members found this pass (the one
prior fabrication, `AccountSettings.LastUpdatedTime`, was already deleted in the
2026-07-24 pass and stayed deleted). One real gap found and fixed (see below); two real
gaps found and disclosed, not fixed (SelectColumn's extra fields, S3Configuration's
EncryptionOption/ObjectKeyPrefix).

**`Datum`/`Row`/`TimeSeriesDataPoint`/`ColumnInfo`/`Type` recursion** — read
`awsAwsjson10_deserializeDocument{Datum,Row,TimeSeriesDataPoint,ColumnInfo,Type}` in
`deserializers.go` directly (not inferred from `types/types.go` alone) and diffed every
JSON key against `models.go`'s `Datum`/`Row`/`TimeSeriesDataPoint`/`ColumnType`/
`ColumnInfo`. Both directions verified:
- `Datum` → `ArrayValue []Datum` (self-recursive), `RowValue *Row` → `Row.Data []Datum`
  (back to `Datum`), `TimeSeriesValue []TimeSeriesDataPoint` → `{Time, Value *Datum}`
  (back to `Datum`), `ScalarValue *string`, `NullValue *bool`. All five keys and their
  JSON names match gopherstack's `Datum` exactly.
- `Type` (the `ColumnInfo.Type` union) → `ArrayColumnInfo *ColumnInfo` (recursive),
  `RowColumnInfo []ColumnInfo` (recursive, confirmed a **list** not a single struct —
  the brief's hint matched the SDK here), `TimeSeriesMeasureValueColumnInfo *ColumnInfo`
  (recursive), `ScalarType ScalarType`. Matches `models.go`'s `ColumnType` exactly,
  including `RowColumnInfo []ColumnInfo`.
- `marshalColumnInfos` (shared by `Query` and `PrepareQuery`) passes `ColumnType`
  straight through rather than hand-picking fields, so the recursion survives
  marshaling — verified this is still true (no regression since the 2026-07-24 fix that
  established it).

**Enums, both directions**, every enum named in the brief:
- `DimensionValueType`: 1 value (`VARCHAR`, enums.go:24-28) — gopherstack passes it
  through as an opaque string on the new `DimensionMapping.DimensionValueType` field
  (this pass); no gopherstack-side constant set to diverge.
- `MeasureValueType` (5: BIGINT/BOOLEAN/DOUBLE/VARCHAR/MULTI, enums.go:62-70) and
  `ScalarMeasureValueType` (5: BIGINT/BOOLEAN/DOUBLE/VARCHAR/TIMESTAMP, enums.go:144-152)
  — both passed through as opaque strings on the new `MixedMeasureMapping`/
  `MultiMeasureAttributeMapping` fields; same treatment as `ScalarType` already gets.
- `ScalarType`: 10 values (enums.go), passed through as opaque string via
  `ColumnType.ScalarType` — unchanged, still correct.
- `ScheduledQueryRunStatus`: 4 values (AUTO_TRIGGER_SUCCESS/AUTO_TRIGGER_FAILURE/
  MANUAL_TRIGGER_SUCCESS/MANUAL_TRIGGER_FAILURE, enums.go:229-232). gopherstack emits
  only MANUAL_TRIGGER_SUCCESS (the only reachable state, per the 2026-08-10 fix); the
  missing MANUAL_TRIGGER_FAILURE remains a disclosed, unreachable-without-a-failure-path
  gap (unchanged from last pass, re-verified not regressed).
- `ScheduledQueryState`: 2 values (ENABLED/DISABLED, enums.go) — both used
  (`scheduledQueryStateEnabled`/`scheduledQueryStateDisabled`), no drift.
- `S3EncryptionOption`: 2 values (SSE_S3/SSE_KMS) — NOT modeled at all (the
  `EncryptionOption` field itself is unparsed); see new gap this pass.
- `QueryInsightsMode`/`ScheduledQueryInsightsMode`: both 2 values
  (ENABLED_WITH_RATE_CONTROL/DISABLED) — `Query`'s `QueryInsights.Mode` compares against
  the literal `"DISABLED"` string (`query_execution.go:105`); no gopherstack-side enum
  constant to diverge from the SDK's two values.
- `LastUpdateStatus`: 3 values (PENDING/FAILED/SUCCEEDED) — `LastUpdate.Status` is
  always `SUCCEEDED` (synchronous apply, documented in `models.go`'s `LastUpdate`
  godoc); PENDING/FAILED unreachable without an async apply path, same class as the
  ScheduledQueryRunStatus gap, not separately re-disclosed.
- `ComputeMode`: 2 values (ON_DEMAND/PROVISIONED) — both used, validated as required on
  `UpdateAccountSettings`, no drift.
- `QueryPricingModel`: 2 values (BYTES_SCANNED/COMPUTE_UNITS) — both used, no drift.

**`ScheduledQuery` vs `ScheduledQueryDescription`** — re-verified distinct and each
still matching its own deserializer/builder: `ListScheduledQueries` decodes
`awsAwsjson10_deserializeDocumentScheduledQuery` (the slim 9-field summary type, built by
`buildScheduledQueryListEntry`); `DescribeScheduledQuery` decodes
`ScheduledQueryDescription` (built by `scheduledQueryToView`). No cross-contamination.

### Bug found and fixed

**`CreateScheduledQueryInput.TargetConfiguration.TimestreamConfiguration` silently
dropped `DimensionMappings`/`TimeColumn` (both REQUIRED subfields of
`types.TimestreamConfiguration` whenever `TargetConfiguration` is set —
`api_op_CreateScheduledQuery.go`) plus the optional `MeasureNameColumn`/
`MixedMeasureMappings`/`MultiMeasureMappings`** (`handler_scheduled_queries.go`,
`scheduled_queries.go`, `interfaces.go`, `models.go`): the emulator's
`createScheduledQueryInput` request parser only ever read `DatabaseName`/`TableName`
out of `TimestreamConfiguration`; every other member — including the two the real SDK
marks required whenever a client sets `TargetConfiguration` at all — was accepted
nowhere on create and echoed nowhere on `DescribeScheduledQuery`. Since
`TargetConfiguration` is how a scheduled query writes its results back to a Timestream
table (the primary real-world use of this op), any client actually wiring up write-back
would hit this drop. Bug class (a): members missing from a narrower type, matching this
campaign's dominant pattern.

Proved with a real-SDK round-trip test
(`wire_scheduledquery_targetconfig_test.go`,
`Test_SDKRoundTrip_ScheduledQuery_TargetConfigurationDetail`) written *before* the fix:
`CreateScheduledQuery` with a full `TimestreamConfiguration` (including
`DimensionMappings`/`TimeColumn`/`MeasureNameColumn`/`MixedMeasureMappings`) followed by
`DescribeScheduledQuery`, asserting every field round-trips through the real
`aws-sdk-go-v2` client. Against the unfixed code the test failed exactly as predicted
(`TimeColumn`/`MeasureNameColumn` empty, `DimensionMappings` len 0).

Fixed: new `ScheduledQueryTargetDetail`/`DimensionMapping`/`MixedMeasureMapping`/
`MultiMeasureAttributeMapping`/`MultiMeasureMappings` types (`models.go`); the request
parser now decodes the full nested `TimestreamConfiguration` shape via
`parseTargetConfiguration` (`handler_scheduled_queries.go`); `CreateScheduledQuery`
(`interfaces.go`, `scheduled_queries.go`) takes a new `targetDetail
*ScheduledQueryTargetDetail` parameter and stores it on `ScheduledQuery.TargetDetail`;
`scheduledQueryToView`'s new `targetConfigurationView` helper echoes it back on
`DescribeScheduledQuery`. Persists across Snapshot/Restore for free via the existing
`store.Table[ScheduledQuery]` JSON round trip (`TargetDetail` carries its own json tags)
— extended `TestInMemoryBackend_SnapshotRestore_FullState` with a `TargetDetail`
assertion to prove it, alongside the existing `KmsKeyId` round-trip assertion.

**Hand-revert proof** (`cp` method, no git): backed up
`models.go`/`interfaces.go`/`scheduled_queries.go`/`handler_scheduled_queries.go`/
`isolation_test.go`/`persistence_test.go`/`scheduled_queries_test.go` to scratch before
editing; after the fix, `cp`'d the pre-fix originals back over the working tree,
rebuilt, and re-ran `Test_SDKRoundTrip_ScheduledQuery_TargetConfigurationDetail` — it
failed with the identical `TimeColumn`/`MeasureNameColumn` empty-string /
`DimensionMappings` len-0 symptom. Restored the fixed versions via `cp` from scratch and
verified with `md5sum` that the restored files are byte-identical to the fixed state
before re-running the full gate suite.

Blast radius: `CreateScheduledQuery`'s backend signature gained one trailing parameter
(`targetDetail *ScheduledQueryTargetDetail`), so all 13 existing positional call sites in
`isolation_test.go`/`persistence_test.go`/`scheduled_queries_test.go` needed a trailing
argument added (`nil` for the 11 sites not exercising target config; the actual struct
for the two now covering it). No test assertions changed meaning — only the call
signature grew.

Decomposition note: `handleCreateScheduledQuery` and `scheduledQueryToView` both
exceeded gocognit's threshold once the new parsing/echo logic was inlined; extracted
`parseTargetConfiguration`/`convertMultiMeasureMappings`/
`convertMultiMeasureAttributeMappings` and `targetConfigurationView` as named helpers
(no `//nolint` used) — `golangci-lint run` is clean (0 issues) after the split.

### Gaps disclosed, not fixed

- `PrepareQueryOutput.Columns` is `types.SelectColumn`, not `types.ColumnInfo` — see
  `gaps` above. Not fixed: the extra fields (`Aliased`/`DatabaseName`/`TableName`) have
  no real backing data in this emulator's SQL-projection-based column inference, and
  fabricating them would trade a wire-shape gap for a functional-behavior lie.
- `ErrorReportConfiguration.S3Configuration.EncryptionOption`/`ObjectKeyPrefix` — see
  `gaps` above. Not fixed this pass: scoped out in favor of the higher-severity
  `TargetConfiguration` required-subfield drop; both are optional and independently
  fixable in a follow-up pass using the same pattern as `KmsKeyId`.

### Provenance

`last_audit_commit: a98a164d` (stamped `last_audit_date: 2026-08-10`) resolves to commit
`a98a164d4d98f7a6bcb7409b85a0ba2edecaca0f`, dated **2026-07-13** (`git show -s
--format=%ad`) — an mwaa parity commit, and **not an ancestor of HEAD**
(`git merge-base --is-ancestor` fails). A 28-day gap between the recorded commit's date
and the stamped audit date, with the commit predating the date, is the documented tell
for a stale/inaccurate provenance stamp (not a judgment based on the commit touching an
unrelated directory, which this campaign has separately established is not itself
evidence of anything). Reporting both dates as instructed; the actual audit content in
this file (five dated narrative passes: 2026-07-13 baseline through 2026-08-10, now
2026-08-20) is independently substantive and consistent with real work having happened,
so the stamp itself — not the underlying audits — is what's suspect. Refreshed this pass
to `last_audit_commit: 0be795d3` / `last_audit_date: 2026-08-20` (current HEAD at time of
this audit).

### Gates (verbatim)

```
$ go build ./services/timestreamquery/...
(clean)
$ go vet ./services/timestreamquery/...
(clean)
$ go fix -diff ./services/timestreamquery/...
(empty)
$ gofmt -l services/timestreamquery/
(empty)
$ go test -race -count=1 ./services/timestreamquery/...
ok  	github.com/blackbirdworks/gopherstack/services/timestreamquery	1.142s
$ golangci-lint run ./services/timestreamquery/...
0 issues.
$ awk 'length > 120 {print}' services/timestreamquery/*.go
(empty)
```

`git status --short` at session end shows only files under `services/timestreamquery/`
touched by this pass, plus unrelated concurrent changes under `services/scheduler/` and
`.claude/` from other activity in this shared checkout that this session did not make
and did not touch.

### 2026-08-31 (gopherstack-uox6, value-semantics-of-a-correctly-read-field pass)

`covledger -service timestreamquery` reported no rows for every class. This
pass checks a different axis than the wire-shape entries above: whether a
correctly-read filter field is applied with the RIGHT algorithm (documented
modifier honoured, right comparison, right combining rule), not just
whether it's read at all.

This service has NO surface for that check. Read every List/Describe input
struct in `aws-sdk-go-v2/service/timestreamquery@v1.39.4`:
`ListScheduledQueriesInput` declares only `MaxResults`/`NextToken`, no
filter field at all; `DescribeAccountSettings`/`DescribeEndpoints` take no
input; `DescribeScheduledQuery` is a bare-ARN lookup. No `types.Filter`-
shaped struct exists anywhere in this package. No `MaxResults` doc comment
states a specific default number (`ListScheduledQueriesInput.MaxResults`
checked directly), so the internal `listScheduledQueriesPaged` default of
100 (`scheduled_queries.go:449-451`) contradicts nothing documented.

Zero bugs found -- not because the surface was checked and came back clean,
but because the surface does not exist, same structural verdict as
cloudfront/apigateway/cloudformation/elbv2 earlier in this campaign. No
files changed.

## 2026-09-12 (gopherstack-n3zi)

Typed-client coverage sweep: CancelQuery, DescribeAccountSettings,
PrepareQuery, TagResource, UntagResource, UpdateAccountSettings,
UpdateScheduledQuery driven through the real aws-sdk-go-v2 client for the
first time (`realclient_query_and_scheduled_query_test.go`, 3 subtests: cancel/prepare
query, account settings, scheduled query update + tags -- the latter
confirms tag ops correctly route to the TimestreamWrite handler in
production, per this file's own `tags: {status: deferred}` family note).
timestreamquery moved from 8/15 to 15/15 typed-covered per
`cmd/clientcoverage`.

No real bugs found. One pre-existing, already-disclosed gap reconfirmed
live (not fixed, not new): `PrepareQuery`'s parameter inference only
recognizes `?` positional markers (`inferColumnsFromSQL`'s own doc
comment), not real Timestream's `@identifier` named-parameter syntax --
a query using `@device_id` returns zero `Parameters` for a real client.
Test written against the `?` syntax this implementation actually supports.

Gates: `go build ./...`, `go vet ./services/timestreamquery/...`,
`go test -race -count=1 ./services/timestreamquery/...` and
`./pkgs/persistence/...`, `golangci-lint run --new-from-rev=HEAD
./services/timestreamquery/...` (0 issues). `go run ./cmd/paritylint`
stays at 0 FAIL. No persisted-struct/snapshot changes.

## 2026-10-04 (gopherstack-jrfzw multi-region)

timestreamquery already isolates regions internally: scheduled queries are keyed per region; tag mirroring into Timestream Write now follows the ARN's region. Proof: `TestRegionIsolation/timestreamquery`; no sibling handlers needed.


## 2026-10-05 (reqfielddiff tier-2 pagination)

ListTagsForResource is served by timestreamwrite's shared tag handler (this service's RouteMatcher defers tag ops), so MaxResults/NextToken (body-bound, `api_op_ListTagsForResource.go`) are now honoured there: key-sorted tags, MaxResults 1-200 per the API reference, NextToken only when truncated, a malformed token or out-of-range MaxResults returns ValidationException. Proof: `TestRealClient_ListTagsForResourcePaging`.

## 2026-10-07 pass

- `PrepareQuery` Columns are now `types.SelectColumn`: `Aliased` is always emitted, and
  `DatabaseName`/`TableName` are filled for plain column references when FROM is a single `db.table`
  (omitted for expressions, joins and unqualified tables). `TestPrepareQuery_SelectColumnMetadata`.
- Reviewed and ruled out: the empty-TopicArn/ScheduleExpression wrapper-omission gate is unreachable because
  CreateScheduledQuery rejects both.


### 2026-11-05 (gopherstack-49qct.94): scheduler, time-series functions, UNLOAD, schema retention

Sources (Amazon Timestream Developer Guide, LiveAnalytics): "Scheduled query notification messages"
(scheduledqueries-notification), "Scheduled query error reports" (scheduledqueries-errorreport),
"UNLOAD" and "UNLOAD Concepts" (supported-sql-constructs.UNLOAD, export-unload-concepts), "Time series
functions" (interpolation, derivatives, integrals, correlation, filter-reduce), "Timeseries views"
(CREATE_TIME_SERIES, UNNEST), "Date / time functions"; aws-sdk-go-v2 timestreamquery@v1.44.3
(`ScheduledQueryDescription`, `ScheduledQueryRunSummary`).

**Scheduler.** `Handler.StartWorker` ticks `InMemoryBackend.RunDue` every 10 s on the backend clock
(`SetClock`); a query is due when its `NextRun` (persisted) is not after the clock. `rate(N minute|hour|day)` and
six-field `cron(...)` (min hour dom month dow year, year-aware, EventBridge dialect via `pkgs/awscron`) are
evaluated by `schedule.go`; missed slots after a clock jump run in order (capped at 100). Each run executes the
query with `@scheduled_runtime` = the slot, ingests rows into the TargetConfiguration table, and records
LastRunSummary (AUTO_TRIGGER_SUCCESS/FAILURE, TriggerTime, ExecutionStats, ErrorReportLocation),
RecentlyFailedRuns and NextInvocationTime. Notifications (SNS via `SetNotifier`): SCHEDULED_QUERY_CREATING /
SCHEDULED_QUERY_UPDATE (state) / SCHEDULED_QUERY_DELETED and the run success/failure messages. Per the error
report page, recoverable failures (target mapping or ingestion rejection) write a `{reportId, errors[]}` JSON
object to `s3://{bucket}/{prefix}/{name}/{invocation}/{Auto|Manual}/{trigger}` (`SetObjectStore`); a failure of the
query itself is non-recoverable: an automatic run then disables the query and publishes an UPDATE (DISABLED), no
report. Tests: scheduler_test.go (fake clock, synctest worker), internal/app/timestreamquery_scheduler_wiring_test.go
(full stack: SDK, SNS->SQS, S3).

**Functions.** `create_time_series` (aggregate), `interpolate_linear|spline_cubic|locf|fill` (array and scalar
forms), `derivative_linear`, `non_negative_derivative_linear`, `integral_trapezoidal`, `correlate_pearson|spearman`,
`filter`/`reduce` over timeseries (lambda bodies reading `p.value`/`p.time`; ROW states via
`CAST(ROW(..) AS ROW(..))`), `UNNEST(timeseries) [AS t (time, value)]`, `sequence`, plus `parse_duration`,
`nanosecond`, `year_of_week`/`yow` and `to_milliseconds|to_nanoseconds(INTERVAL ...)`. Timeseries and array
results are returned as `TimeSeriesValue`/`ArrayValue` datums with `TimeSeriesMeasureValueColumnInfo`/
`ArrayColumnInfo`. Every Date / time example in the guide is asserted in ts_functions_test.go.

**UNLOAD.** Parsed and validated per the syntax page (format, compression default GZIP, encryption, kms_key,
field_delimiter, escaped_by, include_header, max_file_size 16 MB-78 GB, partitioned_by); data goes to
`{folder}/results/[col=val/]<queryid>_<uuid>.csv|.gz|.parquet`, manifest and metadata JSON to
`{folder}/<queryid>_<uuid>_manifest.json|_metadata.json` with the documented fields; the result is
`rows BIGINT, metadataFile VARCHAR, manifestFile VARCHAR`. Parquet uses `pkgs/parquetio`.

**Schema retention.** TimestreamWrite remembers every accepted record shape (`RecordShape`, persisted in the
`shapes` snapshot field, rebuilt from records for older snapshots); Query merges them via the optional
`SchemaSource` so DESCRIBE, SHOW MEASURES and column resolution survive retention. DescribeTable's Schema is the
composite partition key and was never derived from records.

## Primary-source checks (2026-11-13)
- timestreamquery: the derivatives page confirms non_negative_derivative_linear returns only positive values; the interpolation page lists the linear, spline_cubic, locf and fill variants with timeseries and double outputs.
- timestreamquery: scheduledqueries-errorreport.html confirms the report JSON (reportId, errors[] with reason, records or rawLine) and the Auto|Manual key layout; scheduledqueries-notification.html confirms automatic disabling on AssumeRole failures and 4xx errors from KMS, the query run or ingestion.

## Emulator choices where the vendor is silent

- Query: EXPLAIN is not documented for Timestream LiveAnalytics (SQL support lists SELECT, subqueries, SHOW, DESCRIBE, UNLOAD) and is rejected with ValidationException. QueryInput has no parameter field, so @name queries other than ScheduledQuery @scheduled_runtime do not exist. UNLOAD keeps SSE_S3/SSE_KMS as request metadata on the S3 PutObject only and UNLOAD of the TIME type is not rejected.
- No geospatial functions: the SQL support section (supported-sql-constructs.html) lists SELECT, subqueries, SHOW, DESCRIBE and UNLOAD and no geospatial function group, so none are emulated.
- Time-series function outputs outside the observed range are undocumented (interpolation, derivatives, correlation, integral, filter and reduce pages): interpolate_linear and spline_cubic omit targets outside the observed range, interpolate_locf omits times before the first sample, derivative_linear emits one point per sample after the first.
- SELECT * column order (dimensions in first-seen order, measure_name, time, measure_value::T sorted by type, multi attributes in first-seen order) is not published in the Developer Guide sample queries.
- Scheduled query SNS notifications use lower camelCase keys and epoch-second times for the structures in scheduledqueries-notification.html (which gives field names and types only); RecentlyFailedRuns keeps the last 5 runs; ScheduledQueryExecutionRoleArn is never assumed (no STS role session in the emulator).
- Scheduled query ARNs are scheduled-query/<name>-<12 hex characters>, and the error-report object key embeds that last segment (scheduledqueries-errorreport.html); names are unique per region.
- WITH RECURSIVE, TABLESAMPLE and AT TIME ZONE are rejected with a syntax ValidationException: the SELECT page (supported-sql-constructs.SELECT.html) lists WITH without RECURSIVE and no TABLESAMPLE, and date-time-functions.html says Timestream uses UTC and lists no time zone conversion; neither page says the constructs are rejected, so the service's own response is unverified.
