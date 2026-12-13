---
# PARITY MANIFEST SCHEMA — copy to services/<svc>/PARITY.md, fill, keep updated.
# Purpose: record audit state so the NEXT audit diffs the delta instead of rescanning.
# Re-audit protocol: `git diff <last_audit_commit>..HEAD -- services/<svc>/` for local drift,
# AND check the SDK module for ops added since sdk_version. Only audit changed/new surface;
# trust rows marked ok whose files are unchanged since last_audit_commit.
service: cloudtrail
sdk_module: aws-sdk-go-v2/service/cloudtrail@v1.66.1   # version audited against
last_audit_commit: d522d763f
last_audit_date: 2026-10-07
overall: A            # A = ~1k genuine fixes found; B = already-accurate, proven op-by-op
# Per-op or per-op-family status. Values: ok | partial | gap | deferred.
# wire=response/request shape vs SDK; errors=code+HTTP status; state=real mutate/read; persist=in backendSnapshot.
ops:
  CreateTrail: {wire: ok, errors: fixed, state: fixed, persist: ok, note: "fixed prior pass: response KmsKeyId key case (was KMSKeyId). gopherstack-g9b4 (2026-09-06): now validates S3BucketName exists via the wired S3 backend (SetS3Backend), returning S3BucketDoesNotExistException when missing -- see Notes below. Unwired (no SetS3Backend call): unchanged, permissive. gopherstack-f94x (2026-09-06): S3KeyPrefix's documented 200-character bound (types/types.go:912-914) was never enforced; now rejected with InvalidS3PrefixException, per the exception CreateTrail itself declares (types/errors.go:1565)."}
  GetTrail: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateTrail: {wire: ok, errors: fixed, state: fixed, persist: ok, note: "gopherstack-g9b4 (2026-09-06): same S3BucketName existence check as CreateTrail when a new bucket is supplied; a rejected update leaves the trail's existing bucket unchanged. gopherstack-f94x (2026-09-06): same S3KeyPrefix 200-character bound as CreateTrail now enforced."}
  DeleteTrail: {wire: ok, errors: ok, state: ok, persist: ok}
  DescribeTrails: {wire: ok, errors: ok, state: ok, persist: ok}
  ListTrails: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: NextToken pagination via pkgs/page (was always one page)"}
  StartLogging: {wire: ok, errors: ok, state: ok, persist: ok}
  StopLogging: {wire: ok, errors: ok, state: ok, persist: ok}
  GetTrailStatus: {wire: ok, errors: ok, state: ok, persist: ok, note: "IsLogging/StartLoggingTime/StopLoggingTime/LatestDeliveryTime as epoch numbers, TimeLoggingStarted/Stopped as RFC3339 strings — matches SDK deserializer exactly"}
  PutEventSelectors: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED 2026-08-31 (gopherstack-uox6): basic EventSelector.IncludeManagementEvents/ReadWriteType now default correctly (true/All) when omitted -- see Notes below."}
  GetEventSelectors: {wire: ok, errors: ok, state: ok, persist: ok, note: "echoes PutEventSelectors' resolved (not raw) selector values -- see Notes below."}
  PutInsightSelectors: {wire: fixed, errors: ok, state: ok, persist: ok, note: "FIXED 2026-09-18: PutInsightSelectorsInput.InsightsDestination (required alongside EventDataStore to enable Insights on an event data store, cloudtrail@v1.58.4 api_op_PutInsightSelectors.go:90-95) was decoded off the wire path for TrailName-only handling but had no field at all in the EventDataStore case's request body -- now accepted and stored on EventDataStore.InsightsDestination."}
  GetInsightSelectors: {wire: fixed, errors: ok, state: ok, persist: ok, note: "FIXED 2026-09-18 (gopherstack-6flj): real GetInsightSelectorsOutput's InsightsDestination is the ARN of the destination event data store that logs Insights events (not an S3 ARN as previously mis-described here) -- now echoed for the EventDataStore case. See TestPutInsightSelectors_EventDataStoreInsightsDestinationRoundTrips."}
  LookupEvents: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: EventCategory input field now filters (omitted/'Management' -> management events; 'insight' -> none, this backend never synthesizes Insight events); Event gained EventCategory + a matching UnmarshalJSON (see leaks note)"}
  AddTags: {wire: ok, errors: ok, state: ok, persist: ok}
  RemoveTags: {wire: ok, errors: ok, state: ok, persist: ok}
  ListTags: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateChannel: {wire: fixed, errors: ok, state: ok, persist: ok, note: "FIXED (2026-09-12, gopherstack-n3zi): CreateChannelOutput.Tags (cloudtrail@v1.58.4 api_op_CreateChannel.go:76) was decoded and stored at creation but never echoed back on the response -- a real client's CreateChannel call always saw an empty Tags list even when tags were supplied. Added channelTagsList (handler_channels.go), mirroring the existing edsTagsList pattern for CreateEventDataStore."}
  GetChannel: {wire: ok, errors: ok, state: partial, persist: ok, note: "gopherstack-6flj: real GetChannelOutput additionally has IngestionStatus/SourceConfig (confirmed against cloudtrail@v1.58.4's deserializer); this backend's Channel struct does not model either (no per-channel ingestion tracking or AWS-service-linked source config). Structural gap, disclosed not fabricated -- see gaps."}
  UpdateChannel: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteChannel: {wire: ok, errors: ok, state: ok, persist: ok}
  ListChannels: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: NextToken/MaxResults pagination via pkgs/page"}
  CreateDashboard: {wire: fixed, errors: ok, state: ok, persist: ok, note: "fixed prior pass: Widgets/RefreshSchedule/TerminationProtectionEnabled were accepted on the wire but never modeled/stored/echoed; now real Dashboard fields. gopherstack-4gzs: CORRECTED -- the shared dashToMap helper leaked Status/CreatedTimestamp/UpdatedTimestamp/LastRefreshId/LastRefreshFailureReason (none exist on the real CreateDashboardOutput) and, the inverse bug, never emitted TagsList (the real output's only tag field -- confirmed via cloudtrail@v1.58.4 deserializers.go's CreateDashboardOutput case switch: DashboardArn/Name/RefreshSchedule/TagsList/TerminationProtectionEnabled/Type/Widgets only). Split into a dedicated dashCreateToMap; TagsList now populated from the dashboard's own tags."}
  GetDashboard: {wire: fixed, errors: ok, state: ok, persist: ok, note: "fixed prior pass: now returns Widgets/RefreshSchedule/TerminationProtectionEnabled/LastRefreshId/LastRefreshFailureReason/CreatedTimestamp/UpdatedTimestamp. gopherstack-4gzs: CORRECTED -- the shared dashToMap helper leaked Name (GetDashboardOutput has no Name field; confirmed via deserializers.go's case switch: CreatedTimestamp/DashboardArn/LastRefreshFailureReason/LastRefreshId/RefreshSchedule/Status/TerminationProtectionEnabled/Type/UpdatedTimestamp/Widgets only). Split into a dedicated dashGetToMap."}
  UpdateDashboard: {wire: fixed, errors: ok, state: ok, persist: ok, note: "fixed prior pass: removed a gopherstack-invented Name (rename) parameter -- real UpdateDashboardInput has no Name field, dashboards cannot be renamed. Now takes the real fields: Widgets, RefreshSchedule, TerminationProtectionEnabled. gopherstack-4gzs: CORRECTED -- the shared dashToMap helper leaked Status/LastRefreshId/LastRefreshFailureReason (none exist on the real UpdateDashboardOutput; confirmed via deserializers.go's case switch: CreatedTimestamp/DashboardArn/Name/RefreshSchedule/TerminationProtectionEnabled/Type/UpdatedTimestamp/Widgets only). Split into a dedicated dashUpdateToMap."}
  DeleteDashboard: {wire: ok, errors: ok, state: ok, persist: ok}
  ListDashboards: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: NextToken/MaxResults pagination; narrowed the per-item shape to the real DashboardDetail{DashboardArn,Type} (previously returned the full dashToMap shape, harmless-extra but now exact); added Type/NamePrefix filters"}
  StartDashboardRefresh: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: real StartDashboardRefreshOutput has exactly one field, RefreshId. Previously returned a fabricated {DashboardArn, Status} shape with Status set to \"REFRESHING\", which is not even a valid DashboardStatus enum value (real values: CREATING/CREATED/UPDATING/UPDATED/DELETING)"}
  CreateEventDataStore: {wire: fixed, errors: ok, state: ok, persist: ok, note: "gopherstack-6flj: this pass's prior 'wire: ok' claim was WRONG. The shared edsToMap helper leaked FederationRoleArn/FederationStatus/InsightSelectors (none exist on the real CreateEventDataStoreOutput; confirmed against cloudtrail@v1.58.4's deserializers.go case switch: AdvancedEventSelectors/BillingMode/CreatedTimestamp/EventDataStoreArn/KmsKeyId/MultiRegionEnabled/Name/OrganizationEnabled/RetentionPeriod/Status/TagsList/TerminationProtectionEnabled/UpdatedTimestamp only) and never emitted the real TagsList (a value the backend already held -- tags are captured and stored on the EventDataStore at creation, just never echoed back). Split into a dedicated edsCreateToMap; TagsList now populated, fabricated fields removed."}
  GetEventDataStore: {wire: fixed, errors: ok, state: ok, persist: ok, note: "fixed: CreatedTimestamp/UpdatedTimestamp were raw time.Time values marshaled by encoding/json as RFC3339 strings; the real awsjson1.1 deserializer requires epoch-seconds JSON numbers (ParseEpochSeconds), so a real SDK client would fail to decode these fields entirely. Now emitted as float64(t.Unix()). gopherstack-6flj: CORRECTED -- the shared edsToMap helper also leaked an InsightSelectors field (does not exist on the real GetEventDataStoreOutput; that field belongs only to Get/PutInsightSelectorsOutput). Split into a dedicated edsGetOrUpdateToMap; InsightSelectors removed."}
  UpdateEventDataStore: {wire: fixed, errors: ok, state: ok, persist: ok, note: "same CreatedTimestamp/UpdatedTimestamp epoch fix as GetEventDataStore. gopherstack-6flj: CORRECTED -- same fabricated InsightSelectors leak as GetEventDataStore, same edsGetOrUpdateToMap fix (real UpdateEventDataStoreOutput's fields are identical to GetEventDataStoreOutput's minus PartitionKeys, which this backend already never emitted -- see gaps)."}
  DeleteEventDataStore: {wire: ok, errors: ok, state: ok, persist: ok, note: "termination-protection conflict correctly returns EventDataStoreTerminationProtectedException"}
  ListEventDataStores: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: NextToken/MaxResults pagination; same CreatedTimestamp/UpdatedTimestamp epoch fix. gopherstack-6flj: per-item shape now uses edsGetOrUpdateToMap (fabricated InsightSelectors removed). Note: the real types.EventDataStore item type marks every field except EventDataStoreArn/Name as 'Deprecated: no longer returned by ListEventDataStores' in the SDK's own doc comments -- AWS's real server has stopped populating them for this op even though the shared struct still supports decoding them. gopherstack's list items are therefore richer than what real AWS currently sends; harmless/informational (a typed client just gets extra populated fields), not the silent-empty class this issue targets, so left as-is rather than artificially trimmed."}
  RestoreEventDataStore: {wire: fixed, errors: ok, state: ok, persist: ok, note: "same CreatedTimestamp/UpdatedTimestamp epoch fix. gopherstack-6flj: CORRECTED -- shared edsToMap also leaked FederationRoleArn/FederationStatus/InsightSelectors (none exist on the real RestoreEventDataStoreOutput; same field list as CreateEventDataStoreOutput minus TagsList). Split into a dedicated edsRestoreToMap."}
  StartEventDataStoreIngestion: {wire: ok, errors: ok, state: ok, persist: ok}
  StopEventDataStoreIngestion: {wire: ok, errors: ok, state: ok, persist: ok}
  DisableFederation: {wire: ok, errors: ok, state: ok, persist: ok}
  EnableFederation: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteResourcePolicy: {wire: ok, errors: ok, state: ok, persist: ok}
  GetResourcePolicy: {wire: ok, errors: ok, state: partial, persist: ok, note: "gopherstack-6flj: real GetResourcePolicyOutput additionally has DelegatedAdminResourcePolicy (only populated when queried from an org-member account for a delegated-admin-set policy); consistent with this service's existing, already-documented lack of org-admin state modeling (see RegisterOrganizationDelegatedAdmin/DeregisterOrganizationDelegatedAdmin). Structural gap, disclosed not fabricated -- see gaps."}
  PutResourcePolicy: {wire: ok, errors: ok, state: ok, persist: ok}
  StartQuery: {wire: fixed, errors: ok, state: ok, persist: ok, note: "fixed: removed a gopherstack-invented \"EventDataStore\" JSON input field -- the real StartQueryInput has no such field; the target event data store is embedded in QueryStatement's FROM clause (real CloudTrail Lake SQL syntax). The handler now derives it via a FROM-clause regex. Added the real QueryAlias/QueryParameters/DeliveryS3Uri/EventDataStoreOwnerAccountId fields (output now returns QueryId + EventDataStoreOwnerAccountId, was QueryId only). gopherstack-2wvq (2026-08-21): QueryAlias was decoded off the wire but then discarded -- StartQuery's backend signature had no alias parameter at all, so Query.QueryAlias (a field that already existed on the struct) was always empty. Now threaded through and stored, enabling DescribeQuery's QueryAlias lookup (see DescribeQuery). FIXED 2026-09-18: EventDataStoreOwnerAccountId was echoed back in this op's own response but never persisted onto the created Query, so DescribeQuery on that query always reported no owner even when one was supplied at StartQuery -- now stored on Query.EventDataStoreOwnerID and echoed by DescribeQuery too (StartQuery signature gained an ownerAccountID parameter; only caller is this handler). QueryParameters remains accept-and-drop: no real output member (StartQueryOutput/DescribeQueryOutput/GetQueryResultsOutput) ever echoes it, so there is no observable effect to fix against -- see items_still_open."}
  CancelQuery: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed error codes: not-found now returns QueryIdNotFoundException (was incorrectly InactiveQueryException, which per the real SDK means \"query already in a terminal state\" -- a completely different condition); cancelling an already-terminal query now correctly returns InactiveQueryException (was InvalidParameterException)"}
  DescribeQuery: {wire: ok, errors: ok, state: fixed, persist: ok, note: "fixed: real DescribeQueryOutput has no top-level CreationTime field at all -- it was returning a fabricated one, and was entirely missing the real (required) nested QueryStatistics object (QueryStatisticsForDescribeQuery: BytesScanned/CreationTime/EventsMatched/EventsScanned/ExecutionTimeInMillis). Also fixed the QueryIdNotFoundException error code (see CancelQuery). gopherstack-2wvq (2026-08-21): DescribeQueryInput marks neither QueryId nor QueryAlias required (cloudtrail@v1.58.4 api_op_DescribeQuery.go:12-16) -- 'You must specify either QueryId or QueryAlias. Specifying the QueryAlias parameter returns information about the last query run for the alias.' The handler previously required QueryId unconditionally, a false negative masking that the backend had no alias lookup at all. Added a queriesByAlias store.Index (grouped by StartQuery call order) and DescribeQueryByAlias, which resolves to the last-inserted match -- the documented 'last query run for the alias' semantic; verified with a multi-query-same-alias test. Response shape unchanged and correct on this newly-reachable path: DescribeQueryOutput has no QueryAlias member at all, so the alias-resolved and QueryId-resolved paths share one response-building path with nothing to diverge. RefreshId (view a dashboard query's results as of a specific refresh) is accepted on the real input but not modeled here -- see items_still_open. FIXED 2026-09-18: this op's real output also carries EventDataStoreOwnerAccountId (see StartQuery's note); now echoed when the created query had one, via TestStartQuery_EventDataStoreOwnerAccountIdPersists."}
  GetQueryResults: {wire: ok, errors: ok, state: fixed, persist: ok, note: "fixed (was the #1 deferred item last pass): QueryResultRows was unconditionally empty. Implemented a bounded, honest CloudTrail Lake SQL subset (SELECT <*|cols> FROM <eds> [WHERE col[!]=val [AND ...]] [LIMIT n]) executed lazily against the backend's shared recorded-events log on first read (see query_exec.go); QueryStatistics.BytesScanned/ResultsCount/TotalResultsCount are real, derived counts, not fabricated. Statements outside the supported grammar still reach FINISHED (never rejected) but yield zero rows -- a narrower, more honest version of the previous blanket limitation. Added NextToken/MaxQueryResults pagination over the computed rows. gopherstack-53eh (2026-09-11): the grammar was extended -- OR/NOT/IN/parenthesized precedence and LIKE (%, _, case-sensitive) in WHERE, plus COUNT(*)/COUNT(col) with optional GROUP BY in the SELECT list -- and, per this issue's third requirement, anything still outside the grammar (JOIN/UNION/set-ops across event data stores, SUM/AVG/MIN/MAX, subqueries, HAVING, ORDER BY, DISTINCT, or any other construct the hand-written recursive-descent parser (query_lex.go/query_parse.go/query_where.go) doesn't recognize) now reaches QueryStatus FAILED with a populated ErrorMessage instead of a silent empty FINISHED -- see gaps and DescribeQuery."}
  ListQueries: {wire: ok, errors: fixed, state: fixed, persist: ok, note: "fixed: NextToken/MaxResults pagination; EventDataStore/QueryStatus filters applied; CreationTime epoch-seconds fix (was raw time.Time). gopherstack-53eh (2026-09-11): EventDataStore is now enforced as required (real ListQueriesInput, cloudtrail@v1.58.4 api_op_ListQueries.go:38-41 -- 'This member is required') and an unknown store returns EventDataStoreNotFoundException (that op's error switch, deserializers.go:4909-4910), via the same Backend.GetEventDataStore lookup GetEventDataStore/DeleteEventDataStore already use. The prior permissiveness was kept only for TestCloudTrailListOperationsSmoke's no-args ListQueries call; that test now creates a real event data store first (handler_test.go) instead of driving the backend permissively -- see gaps for the removed entry."}
  GenerateQuery: {wire: ok, errors: ok, state: ok, persist: n/a}
  StartImport: {wire: ok, errors: ok, state: partial, persist: ok, note: "fixed (was a gap last pass): ImportSource.S3 now models all three real (all-required) S3ImportSource fields -- S3LocationUri, S3BucketRegion, S3BucketAccessRoleArn -- not just S3LocationUri; all three are stored and echoed back on Start/Get/Stop via a new ImportSource/S3ImportSource backend type. Import execution itself (actual file replay) remains not real -- unchanged, documented limitation. gopherstack-6flj: StartEventTime/EndEventTime are stored and echoed (fixed 2026-09-30); they bound nothing since import execution is not real."}
  GetImport: {wire: ok, errors: ok, state: partial, persist: ok, note: "same ImportSource fix as StartImport. gopherstack-6flj: StartEventTime/EndEventTime echoed (2026-09-30); ImportStatistics unmodeled because import execution is not real."}
  ListImports: {wire: fixed, errors: ok, state: ok, persist: ok, note: "fixed: NextToken/MaxResults pagination; Destination/ImportStatus filters added. FIXED (2026-09-12, gopherstack-n3zi): each list item was missing Destinations (real types.ImportsListItem.Destinations, cloudtrail@v1.58.4 types/types.go:473) -- a real client's ListImports never saw which event data store an import targeted even though StartImport/GetImport both already emit it. Added to the per-item map (handler_imports.go)."}
  StopImport: {wire: ok, errors: ok, state: ok, persist: ok, note: "same ImportSource fix as StartImport"}
  ListImportFailures: {wire: ok, errors: ok, state: partial, persist: n/a, note: "always empty — consistent since imports never actually execute/fail in this backend"}
  GetEventConfiguration: {wire: ok, errors: ok, state: ok, persist: ok}
  PutEventConfiguration: {wire: ok, errors: ok, state: ok, persist: ok}
  RegisterOrganizationDelegatedAdmin: {wire: ok, errors: ok, state: partial, persist: n/a, note: "re-verified this pass: MemberAccountId field name matches the real (only) input field exactly; accepts/validates only, no org-admin state modeled — genuinely acceptable, since the real CloudTrail API itself has no read-back op for delegated admins either (no GetOrganizationDelegatedAdmins-equivalent exists upstream)"}
  DeregisterOrganizationDelegatedAdmin: {wire: ok, errors: ok, state: partial, persist: n/a, note: "re-verified this pass: DelegatedAdminAccountId field name matches the real (only) input field exactly; same as RegisterOrganizationDelegatedAdmin"}
  SearchSampleQueries: {wire: ok, errors: ok, state: partial, persist: n/a, note: "always empty list; SDK output shape has no other required fields"}
  ListPublicKeys: {wire: ok, errors: ok, state: partial, persist: n/a, note: "always empty; legacy CloudTrail log-file-validation feature, no public keys are ever generated by this backend"}
  ListInsightsData: {wire: fixed, errors: ok, state: partial, persist: n/a, note: "gopherstack-6flj: this pass's prior 'wire: ok' claim was WRONG -- the response was wrapped under a fabricated 'Insights' key; the real ListInsightsDataOutput wraps its list under 'Events' (confirmed against cloudtrail@v1.58.4's awsAwsjson11_deserializeOpDocumentListInsightsDataOutput). Silently dropped by any real JSON-RPC 1.1 client (case-sensitive protocol). Fixed; also added required-field validation for DataType/InsightSource (previously the whole request body was ignored). List itself is still always empty -- no Insights event generation exists."}
  ListInsightsMetricData: {wire: fixed, errors: ok, state: partial, persist: n/a, note: "gopherstack-6flj: this pass's prior 'wire: ok' claim was WRONG -- the real ListInsightsMetricDataOutput is a flat time series (ErrorCode/EventName/EventSource/InsightType/NextToken/Timestamps/TrailARN/Values), not a '{Values: [...]}' wrapped list of records (confirmed against cloudtrail@v1.58.4's awsAwsjson11_deserializeOpDocumentListInsightsMetricDataOutput). Fixed: now echoes EventName/EventSource/InsightType (all required, validated) plus optional ErrorCode/TrailARN (TrailName resolved to TrailARN via the existing trail lookup), and returns Timestamps/Values as the real flat arrays. 2026-10-04: the series is now computed from recorded management events (see Notes) -- no longer always empty."}
gaps: []
items_still_open: []
structural_gaps:
  - "ListInsightsData/ListPublicKeys/SearchSampleQueries return empty lists: no Insight events are generated, no log-file digests are signed, and the sample-query catalog is AWS-owned data. ListInsightsMetricData is computed from recorded events."
  - "Org delegated-admin state is unmodeled (no read-back op upstream), so GetResourcePolicy's DelegatedAdminResourcePolicy is never populated."
  - "GetChannel IngestionStatus/SourceConfig need the CloudTrail Data PutAuditEvents ingest path (no such service exists here); GetImport ImportStatistics needs real import execution."
  - "Log delivery writes one gzipped file per event instead of ~5-minute batches: batching is a real-time property and tests would have to wait out the window."
deferred: []              # both prior deferred items (Lake SQL execution, Dashboard Widgets) were implemented in an earlier pass — see ops above
leaks: {status: fixed, note: "no goroutines/janitors in this service; Reset() closes every tags.Tags (trails/channels/dashboards/eventDataStores) before clearing tables. Fixed this pass: Event had a hand-written MarshalJSON (epoch-seconds EventTime) but no matching UnmarshalJSON, so any Snapshot containing a recorded event failed Restore entirely (100% data loss of the events log on every restart with in-flight events) -- this was a previously-documented-but-unfixed bug (TestInMemoryBackend_SnapshotRestore_EventsPreexistingBug), now fixed with a real UnmarshalJSON and the test repurposed to assert the round trip succeeds (TestInMemoryBackend_SnapshotRestore_EventsRoundTrip). GetQueryResults/DescribeQuery now mutate on read (materializeQueryLocked lazily executes a QUEUED query) -- both switched from RLock to Lock accordingly, no lock-upgrade race since the mutation happens entirely under the single write lock, not via RLock->Lock promotion. gopherstack-h6a (2026-09-04): DeleteTrail never purged b.eventConfigs/b.resourcePolicies (both keyed by the deleted resource's ARN, separate from the store.Table-managed trails/channels/eventDataStores tables and their auto-maintained indexes). A trail's ARN is deterministic from its user-chosen name (arn.Build('trail/'+name)), so DeleteTrail followed by CreateTrail with the same name silently resurrected the previous trail's GetEventConfiguration/GetResourcePolicy state -- the exact reused-identity ghost-row class this campaign flags as severe. Regression tests (both proven to fail against unmodified code first): TestCloudTrailEventConfiguration/recreated_trail_does_not_inherit_deleted_trails_config (handler_event_selectors_test.go) and TestCloudTrailResourcePolicy/recreated_trail_does_not_inherit_deleted_trails_resource_policy (handler_resource_policies_test.go). Fixed by purging both maps in DeleteTrail; DeleteEventDataStore and DeleteChannel got the same two-line cleanup for the matching (lower-severity, since eds-/channel- IDs are counter-generated and never reused) unbounded-growth leak."}
---

## Notes

### 2026-09-19: PGO-profile perf pass (no wire/behavior change)

Profiling under load showed `RecordEvent`->`deliverLogFile` (every mutating call,
system-wide) at 59% of heap allocs (`gzip.NewWriter` per event) and holding
`b.mu` across the gzip+S3-PutObject. Pooled the `*gzip.Writer` and moved that
work out of `RecordEvent`'s critical section (still one coarse `b.mu`, just a
shorter hold); same one-file-per-event delivery, same tests. See
`BenchmarkLogFileBody`/`BenchmarkRecordManagementEvent_Concurrent`.

### 2026-10-07: Lake SQL joins, set operations, subqueries

INNER/LEFT/RIGHT JOIN ... ON col = col [AND ...] (alias-qualified columns, derived-table sources), UNION [ALL],
INTERSECT, EXCEPT (INTERSECT binds tighter; trailing ORDER BY/LIMIT apply to the combined result; column-count
mismatch FAILs), and uncorrelated subqueries (derived tables, IN, scalar =, EXISTS) execute in query_setops.go.
Every event data store reads the shared recorded-events log, so a cross-store join sees the same events on both
sides. FULL/CROSS JOIN, INTERSECT/EXCEPT ALL, non-equality ON and correlated subqueries still reach FAILED with an
ErrorMessage. Tests: `TestQueryGrammar_JoinsSetOpsAndSubqueries`, `TestQueryGrammar_UnsupportedReachesFailed`.

### 2026-10-01: items_still_open re-audit

Re-checked all 7 open items against the pinned SDK: each needs an unmodeled subsystem (Insights, org admin, import execution, AWS-computed channel state) or a flush-timer rewrite. No change.

### 2026-09-30: items_still_open burn-down

Fixed 2 (typed-client proven): StartImport StartEventTime/EndEventTime are stored and echoed by
Start/Get/StopImport (TestImport_EventTimeBoundsRoundTrip); Lake SQL gained ORDER BY (alias,
column, ASC/DESC, multi-key) and SELECT DISTINCT (TestQueryGrammar_OrderByAndDistinct). Merged
the org-admin, PartitionKeys/ImportStatistics and dashboard-internal entries; 11 -> 7.

### 2026-09-18: items_still_open ledger burn-down

Adjudicated every items_still_open entry against the pinned SDK (14 -> 11): removed
2 stale/resolved entries (h6a's S3-bucket-validation gap, already fixed by g9b4; and
GetInsightSelectors' InsightsDestination gap, fixed below) and merged the COUNT(*)
naming footnote into its parent grammar entry. Fixed 2: (1) StartQuery/DescribeQuery's
EventDataStoreOwnerAccountId was echoed by StartQuery but never persisted, so
DescribeQuery always reported no owner -- now stored on Query.EventDataStoreOwnerID
(StartQuery gained an ownerAccountID parameter; sole caller is handler_queries.go).
(2) PutInsightSelectors/GetInsightSelectors dropped InsightsDestination entirely for
the EventDataStore case -- it's the destination event data store's ARN, not an S3 ARN
as the prior note said; now accepted, stored on EventDataStore.InsightsDestination,
and echoed. Both proven via typed aws-sdk-go-v2 client tests
(TestStartQuery_EventDataStoreOwnerAccountIdPersists,
TestPutInsightSelectors_EventDataStoreInsightsDestinationRoundTrips). Kept 9,
each tightened to one line: 5 are structural (no unmodeled subsystem to build against
-- org-admin state, per-channel ingestion tracking, AWS-computed PartitionKeys with no
documented content, an internal dashboard-only QueryParameters field no output ever
echoes), 2 are out-of-scope-for-this-pass (pkgs/service's error-body extraction; a
background flush-timer rewrite of log file batching), 2 are disclosed SQL-grammar
bounds.

Protocol: awsjson1.1 (single POST endpoint, `X-Amz-Target: CloudTrail_20131101.<Op>` —
verified against the real SDK's `httpBindingEncoder.SetHeader("X-Amz-Target").String(...)`
call sites in serializers.go; the service's `cloudtrailTargetPrefix` constant matches
exactly).

### Real bugs found and fixed this pass (field-diffed against aws-sdk-go-v2/service/cloudtrail@v1.55.7)

1. **`GetQueryResults` always returned empty `QueryResultRows`** (the #1 deferred item from
   the prior pass: "CloudTrail Lake SQL query execution... QueryResultRows is always empty
   by design"). Implemented a bounded, honest SQL subset executor (`query_exec.go`):
   `SELECT <* | col[, col...]> FROM <event-data-store> [WHERE <col>[!]=<'value'|value>
   [AND ...]] [LIMIT n]`, executed lazily (on first `GetQueryResults`/`DescribeQuery` read,
   not eagerly at `StartQuery`, so a query cancelled before being read stays cancellable —
   matching AWS's async `QUEUED`->`RUNNING`->`FINISHED` lifecycle) against the backend's
   shared recorded-events log. `QueryStatistics` (`BytesScanned`/`ResultsCount`/
   `TotalResultsCount`, and `DescribeQuery`'s `EventsMatched`/`EventsScanned`/
   `ExecutionTimeInMillis`) are genuine derived counts, not fabricated. Statements outside
   the supported grammar are never rejected (still reach `FINISHED`) but yield zero rows —
   see gaps.

2. **`StartQuery` accepted a gopherstack-invented `"EventDataStore"` JSON field.** The real
   `StartQueryInput` has exactly five fields (`DeliveryS3Uri`, `EventDataStoreOwnerAccountId`,
   `QueryAlias`, `QueryParameters`, `QueryStatement`) — no `EventDataStore` field exists; the
   target event data store is embedded directly in `QueryStatement`'s `FROM` clause, per real
   CloudTrail Lake SQL syntax. Removed the invented field; the handler now derives the target
   via `extractQueryFromTarget` (a `FROM`-clause regex) instead. Also added the real
   `QueryAlias`/`QueryParameters`/`EventDataStoreOwnerAccountId` fields (output was missing
   `EventDataStoreOwnerAccountId` entirely).

3. **`CancelQuery`/`DescribeQuery`/`GetQueryResults` returned the wrong not-found error
   code.** `ErrQueryNotFound` was mapped to `InactiveQueryException`, but that real SDK
   exception means "the specified query cannot be canceled because it is in the FINISHED,
   FAILED, TIMED_OUT, or CANCELLED state" — an entirely different condition from "no such
   query ID". The real not-found code is `QueryIdNotFoundException`. Split into
   `ErrQueryIDNotFound` (404, all three ops) and `ErrQueryInactive` (400, `CancelQuery`'s
   already-terminal-state case, which previously used the equally-wrong
   `InvalidParameterException`).

4. **`DescribeQuery` had a fabricated top-level `CreationTime` field and was missing the
   real, required, nested `QueryStatistics` object entirely.** Real `DescribeQueryOutput`
   has no top-level `CreationTime` — it's nested inside `QueryStatistics`
   (`QueryStatisticsForDescribeQuery`: `BytesScanned`/`CreationTime`/`EventsMatched`/
   `EventsScanned`/`ExecutionTimeInMillis`), none of which were previously populated. Now
   returns the real nested shape with genuine values from query execution.

5. **`UpdateDashboard` accepted a gopherstack-invented `Name` (rename) parameter.** Real
   `UpdateDashboardInput` has exactly `DashboardId`/`RefreshSchedule`/
   `TerminationProtectionEnabled`/`Widgets` — dashboards cannot be renamed via this or any
   other CloudTrail API. Removed the rename capability; added the three real fields, none of
   which were previously modeled at all (also missing from `CreateDashboard`/`GetDashboard`,
   the #2 deferred item from the prior pass: "Dashboard Widgets modeling"). `Dashboard`
   gained `Widgets`, `RefreshSchedule`, `TerminationProtectionEnabled`, `CreatedTimestamp`/
   `UpdatedTimestamp`, and `LastRefreshId`/`LastRefreshFailureReason`.

6. **`StartDashboardRefresh` returned a fabricated response shape.** Real
   `StartDashboardRefreshOutput` has exactly one field, `RefreshId`. The handler instead
   returned `{DashboardArn, Status}`, with `Status` hardcoded to `"REFRESHING"` — not even a
   valid `DashboardStatus` enum value (real values: `CREATING`/`CREATED`/`UPDATING`/
   `UPDATED`/`DELETING`). Fixed to return only `RefreshId`, generated fresh per call and
   stored on the dashboard as `LastRefreshId`.

7. **`EventDataStore` timestamp epoch-seconds bug** (the flagged bug class: raw `time.Time`
   marshaled where the awsjson1.1 deserializer requires an epoch-seconds JSON number).
   `edsToMap`'s `CreatedTimestamp`/`UpdatedTimestamp` were placed directly as `time.Time`
   values, which `encoding/json` renders as RFC3339 strings; the real deserializer calls
   `smithytime.ParseEpochSeconds(f64)` on these fields (confirmed in `deserializers.go`), so
   a real SDK client would fail to decode them (or, since these aren't pointer fields on the
   Go SDK's `*time.Time`, would just always see `nil`). Affects
   `CreateEventDataStore`/`GetEventDataStore`/`UpdateEventDataStore`/
   `RestoreEventDataStore`/`ListEventDataStores` (all share `edsToMap`) and `ListQueries`'
   `CreationTime` (a separate, similar bug in `handleListQueries`). Fixed by emitting
   `float64(t.Unix())` at the map-building call sites, the same pattern already used
   correctly by `trailToMap`/`GetTrailStatus`/the import handlers/`DescribeQuery`.

8. **`Event.MarshalJSON` had no matching `UnmarshalJSON`** — a pre-existing, previously
   *documented-but-deliberately-unfixed* bug (`TestInMemoryBackend_SnapshotRestore_
   EventsPreexistingBug`, added during an earlier store.Table migration pass with a comment
   explicitly deferring the fix). `Event.EventTime` is hand-encoded as an epoch-seconds JSON
   number for the LookupEvents wire response, but with no matching decoder, any `Snapshot`
   containing so much as one recorded event failed `Restore` outright (`b.events` — the one
   raw, non-`store.Table` field — round-trips through the exact same `Event.MarshalJSON`).
   Added the inverse `UnmarshalJSON` and repurposed the test
   (`TestInMemoryBackend_SnapshotRestore_EventsRoundTrip`) to assert the round trip now
   succeeds losslessly, including the new `EventCategory` field.

9. **`StartImport`'s `ImportSource.S3` only modeled `S3LocationUri`** (a gap from the prior
   pass). Real `S3ImportSource` has three fields, *all* marked `required` in the SDK docs:
   `S3LocationUri`, `S3BucketRegion`, `S3BucketAccessRoleArn`. The latter two were accepted
   on the wire and silently discarded. Restructured `Import.ImportSource` from a bare
   `string` into a real `*ImportSource{S3: *S3ImportSource{...}}` type, storing and echoing
   all three fields on `StartImport`/`GetImport`/`StopImport`.

10. **`LookupEvents` ignored the `EventCategory` input field** (a gap from the prior pass).
    Real semantics: omitting `EventCategory` (or passing anything but `"insight"`, its only
    enum value) returns Management events only; passing `"insight"` returns Insight events
    only. Added an `EventCategory` field to `Event` (defaulted to `"Management"` in
    `RecordEvent`, since this backend only ever records management-plane API calls) and wired
    the filter into `eventMatchesFilters`.

### Deliberately NOT flagged (false-positive checks per parity-principles.md rule 4)

- `ListImportFailures`/`SearchSampleQueries`/`ListPublicKeys`/`ListInsightsData`/
  `ListInsightsMetricData` all return empty lists. Each was re-checked against its real SDK
  output shape: the *shape* is correct, and the emptiness reflects a genuinely unimplemented
  downstream capability (import file replay, Insights event synthesis) rather than a
  populated-but-never-returned map — documented simplifications, not disguised no-ops.
- gopherstack-4gzs: CORRECTED — this entry previously argued the single shared `dashToMap`
  helper's extra `Status`/`Name` keys (present on some but not all of Create/Get/Update
  Dashboard's real output structs) were inert, since AWS JSON-protocol deserializers ignore
  unknown response keys. The premise is true but the conclusion was wrong: `CreateDashboardOutput`
  and `UpdateDashboardOutput` have no `Status` field, `GetDashboardOutput` has no `Name` field
  (cloudtrail@v1.58.4, each op's own `case "...":` switch in `deserializers.go`) — a raw-body or
  non-SDK caller sees the leak regardless of SDK-client tolerance. It is a shared-helper bug, not
  a same-type copy: `dashToMap` is now three dedicated converters, `dashCreateToMap`/
  `dashGetToMap`/`dashUpdateToMap` (see ops rows above), each emitting exactly its op's real
  field set — including the inverse gap this surfaced: `CreateDashboardOutput` genuinely has a
  `TagsList` field that the old helper never populated at all. `DeleteDashboard` (empty
  `map[string]any{}`, matching the real empty `DeleteDashboardOutput`) and `ListDashboards`
  (`dashDetailToMap`, already its own dedicated converter) never used `dashToMap` and needed no
  change. `edsToMap`/`importToMap` are separate shared helpers (event data stores / imports) —
  not re-verified this pass, left as previously assessed.

**2026-08-28 (gopherstack-6flj/21my re-audit)**: this service was tasked as "unswept" for
the wrapper-key/per-item bug class, but git history and this manifest's own prior entries
show it was already thoroughly swept (last_audit_date 2026-08-15, gopherstack-6flj, commit
d4e234022). Independently re-verified a representative sample at both layers against
cloudtrail@v1.58.4's own deserializers rather than trusting the manifest: `Trail`
(trailToMap, all 13 fields incl. SnsTopicARN capitalization), `Channel`/`Destination`
(GetChannel/ListChannels/CreateChannel/UpdateChannel), `Widget`
(QueryAlias/QueryParameters/QueryStatement/ViewProperties), and `AdvancedEventSelector`/
`AdvancedFieldSelector` (all 7 nested field names). All matched the real deserializer's case
labels exactly; no new bugs found. Op-routing-table-vs-manifest diff: 60/60 ops match, no
unaudited op. No changes made to this file's `ops:`/`gaps:` this pass.

**2026-08-31 (gopherstack-uox6, value-semantics sweep):** swept the pinned SDK
(`aws-sdk-go-v2/service/cloudtrail@v1.58.4`) for omission-default language, line-wrap
tolerant. One real bug, fixed with a regression test proven to fail against the
unmodified code first (plus a companion test proving the fix doesn't overwrite an
explicit `false`, which already passed unmodified and still passes now):

- **Basic `EventSelector`'s two documented defaults were lost at decode.**
  `types.EventSelector.IncludeManagementEvents` doc: "By default, the value is
  true." — and the real SDK field is `*bool`, i.e. the wire genuinely distinguishes
  omitted from explicit `false`. `types.EventSelector.ReadWriteType` doc: "By
  default, the value is All." gopherstack's `EventSelector` (`models.go`) used a
  plain `bool`/`string` as the *decode* target too, so an omitted
  `IncludeManagementEvents` silently became the Go zero value `false` (inverting the
  documented default) and an omitted `ReadWriteType` became `""` instead of `"All"`
  — then that wrong value was stored and echoed back verbatim by
  `GetEventSelectors`. Fixed by introducing a wire-only decode type
  `eventSelectorWire` (`handler_event_selectors.go`) with `IncludeManagementEvents
  *bool`, matching the real SDK's type, converted to the internal `EventSelector`
  via `toEventSelector()`, which applies both defaults only when the wire value is
  absent (nil pointer / empty string — `""` is not itself a valid `ReadWriteType`,
  so treating it as "omitted" is safe). `PutEventSelectors`'s response and
  `GetEventSelectors` both now echo the resolved values, not the raw request.
  Regression tests in `omission_defaults_test.go`:
  `TestPutEventSelectors_Defaults` (omits both fields, asserts `true`/`"All"` on
  both the `PutEventSelectors` response and a follow-up `GetEventSelectors` —
  failed against unmodified code with `false`/`""`) and
  `TestPutEventSelectors_ExplicitFalseSurvives` (explicit `false`/`"ReadOnly"`
  survive unchanged — already passed against unmodified code, confirming the
  fix must not simply force `true`).

**Checked and confirmed correct, not fixed:** `LookupEvents.MaxResults` (default
50, cap 50, matching "The default number of results returned is 50, with a maximum
of 50 possible" — `events.go`'s `LookupEvents`) and `LookupEvents.EventCategory`
(omitted category correctly excludes Insight events per "if you do not specify an
event category, events of [the Insight] category are not returned" — already
correctly implemented and commented at `events.go:86-94`, predating this pass).

**Gap recorded, not fixed (documentation silent):** `CreateTrail`/`UpdateTrail`'s
`IncludeGlobalServiceEvents` (`*bool` on the real SDK type, same shape as the bug
above) has **no** "by default" wording anywhere in the pinned SDK's doc comments for
`api_op_CreateTrail.go`, `api_op_UpdateTrail.go`, or `types/types.go` — unlike
`IsMultiRegionTrail` on the same structs, which explicitly states "The default is
false." AWS's public web documentation is known to state a default for this field
elsewhere, but per this campaign's discipline that source is not the pinned SDK and
was not used to fabricate a fix; gopherstack's current `IncludeGlobalServiceEvents
bool` (plain, zero-value `false`) is left as-is. Follow-up should re-check this
field's Go doc comment on a future SDK bump before implementing a default.

**Recorded as the other axis, not fixed here:** `DescribeTrails.IncludeShadowTrails`
is decoded (`handler_trails.go`'s `describeTrailsBody`) but never passed to
`Backend.DescribeTrails`, which takes only a name list. Not fixed in this pass
because this backend has no "shadow trail" (cross-Region/organization-member
replica) concept at all in its data model — `IsOrganizationTrail` is stored but
nothing ever creates a replica row keyed off it, so no trail currently in this
store could ever be excluded or included differently by this flag. A real fix
requires modeling shadow-trail replication, which is a structural feature, not a
value-semantics bug in this parameter's handling.

**2026-09-06 (gopherstack-g9b4): CreateTrail/UpdateTrail bucket validation +
log file delivery, both previously recorded as a structural gap
(gopherstack-h6a) and now fixed.**

- **Bucket validation (SDK-verified).** Real `CreateTrail`'s error switch
  declares `S3BucketDoesNotExistException`
  (`awsAwsjson11_deserializeOpErrorCreateTrail`, cloudtrail@v1.58.4
  `deserializers.go`) and so does `UpdateTrail`'s
  (`awsAwsjson11_deserializeOpErrorUpdateTrail`, same file). The type's own
  doc comment (`types/errors.go:2247`): "This exception is thrown when the
  specified S3 bucket does not exist." CreateTrail/UpdateTrail now call a new
  `S3Backend.HeadBucket` hook (wired via `SetS3Backend`, `internal/app/cli.go`'s
  `wireCloudTrailS3`) and return `ErrS3BucketNotFound` when it errors. HTTP
  status (400) is an inference by analogy to the sibling `InvalidS3BucketNameException`
  on the same op (also 400) — the pinned SDK's client-side deserializer code
  does not itself carry a status code (that's server behavior, not part of
  the client model), so this is a reasoned choice, not a wire-verified fact.
  Unwired (no `SetS3Backend` call): both ops stay exactly as permissive as
  before -- see `TestCreateTrail_UnwiredS3StaysPermissive`/
  `TestUpdateTrail_UnwiredS3StaysPermissive`.

- **Log file delivery (documentation-sourced, not SDK-verified).** CloudTrail
  log files are an AWS Developer Guide artifact with no representation in the
  pinned SDK at all (no client ever parses one). A logging trail
  (`StartLogging`) with S3 wired now receives one gzipped JSON file per
  recorded management event (`RecordEvent` -> `deliverLogFileLocked`,
  `delivery.go`), body `{"Records": [<event detail>]}` (the same
  per-event detail JSON already built for `CloudTrailEvent` /
  `management_event.go`), key
  `AWSLogs/{account}/CloudTrail/{region}/{yyyy}/{mm}/{dd}/{account}_CloudTrail_{region}_{yyyyMMddTHHmmZ}_{unique}.json.gz`
  (`S3KeyPrefix`-prefixed when set). Two disclosed simplifications versus
  real AWS: (1) one file per event, not AWS's real ~5-minute batched
  delivery; (2) only events carrying a `CloudTrailEvent` detail (i.e. routed
  through `RecordManagementEvent`, the real activity path -- see
  `pkgs/service/cloudtrail_capture.go`) are delivered; a directly seeded
  `RecordEvent` call with no detail delivers nothing, since there is no
  genuine record content to write. Unwired (no `SetS3Backend` call), or a
  trail that never called `StartLogging`: no delivery, matching this
  backend's pre-existing behavior exactly -- see
  `TestRecordManagementEvent_UnwiredS3StaysPermissive`/
  `TestRecordManagementEvent_TrailNotLogging_NoDelivery`.

- **Assessment of the two original claims, evaluated separately per this
  campaign's discipline:** (a) "no log file is ever delivered" had a real
  prerequisite question -- was there anything to deliver? Yes:
  `RecordManagementEvent` (wired globally via `pkgs/service/cloudtrail_capture.go`,
  landed in an earlier pass) means `b.events` is populated by real
  cross-service mutating API activity, not just test seeding. So this was a
  genuine, fixable gap, not structural. (b) "the bucket is never validated"
  was independently fixable and cheaper, per above.

Gates: `go build ./services/cloudtrail/...`, `go vet ./...` (repo-wide, clean),
`go test -race -count=1 ./services/cloudtrail/...` (all pass), `golangci-lint run
./services/cloudtrail/...` (0 issues, after a `fieldalignment -fix` pass on the new
`eventSelectorWire` struct, re-verified with a plain `golangci-lint run`
afterward). No other service's files touched.

**2026-09-06 (gopherstack-g9b4) gates:** `go build ./...` (repo-wide, clean),
`go test -race -count=1 ./services/cloudtrail/...` (all pass, including the
new `s3_delivery_test.go`), `go test -race -count=1 .` (root package, clean),
`golangci-lint run ./ services/cloudtrail/...` (0 issues, after a `golines`
pass on the new test file and a `govet` shadow fix in `delivery.go`). Files
touched: `services/cloudtrail/{interfaces.go (new), delivery.go (new),
s3_delivery_test.go (new), store.go, trails.go, events.go, errors.go,
handler.go, PARITY.md}` and `internal/app/cli.go` (root). No other service's files
touched.

**2026-09-11 (gopherstack-53eh): GetQueryResults SQL grammar (OR/LIKE/NOT/
IN/parens/COUNT+GROUP BY), FAILED-not-empty for unsupported constructs,
ListQueries required EventDataStore, and the cloudtrail_capture.go
errorCode/errorMessage follow-up. Both prior-pass deferred items ("Lake SQL
execution", the #1 deferred item pre-dating this campaign) and gaps
(ListQueries' permissive filter, GetQueryResults' bounded-grammar-yields-
empty behavior, cloudtrail_capture.go's PARITY-FOLLOWUP) are now addressed --
see the ops rows and gaps above for what's fixed vs. still disclosed.**

Replaced the old single-file regex-based WHERE/SELECT parser
(`query_exec.go`) with a small hand-written lexer/recursive-descent parser
split across `query_lex.go` (tokenizer), `query_parse.go` (SELECT/FROM/
WHERE/GROUP BY/LIMIT grammar), and `query_where.go` (the WHERE boolean
expression AST: `andNode`/`orNode`/`notNode`/`cmpNode`/`inNode`/`likeNode`,
one small `eval` method per SQL construct). `query_exec.go` now holds only
row flattening (`eventToRow`/`flattenJSONInto`, unchanged), projection, and
aggregate execution (`aggregateRows`/`renderAggRow`, new). Confirmed CloudTrail
Lake's SQL dialect via `docs.aws.amazon.com/awscloudtrail/latest/userguide/
query-limitations.html`: "CloudTrail Lake supports all valid Trino SQL SELECT
statements, functions, and operators"; supported condition operators listed
there include AND/OR/IN/NOT/LIKE/parenthesised conditions (BETWEEN/IS (NOT)
NULL/GREATEST/LEAST/IS (NOT) DISTINCT FROM are in that same list but out of
this pass's scope -- not implemented, not claimed). LIKE semantics (`%`/`_`
wildcards, case-sensitive) confirmed against `trino.io/docs/current/
functions/comparison.html` (Trino, not AWS, since CloudTrail Lake's own docs
don't restate operator semantics, only that it *is* Trino SQL) --
`query_where.go`'s `likeNode` doc comment cites both. The previously
unconditional "unsupported grammar still reaches FINISHED with zero rows"
behavior is gone: `parseLakeQuery` returns an error string for anything
outside the grammar (including JOIN/UNION-family queries, explicitly
detected in `parseFromTarget` for a clearer message), and
`materializeQueryLocked` (`queries.go`) now threads that into `QueryStatus
FAILED` + `Query.ErrorMessage` instead of always setting FINISHED --
confirmed against `DescribeQueryOutput.ErrorMessage` ("The error message
returned if a query failed") and `QueryStatus`'s `FAILED` enum value
(cloudtrail@v1.58.4 `api_op_DescribeQuery.go:69`, `types/enums.go:384`).
`ListQueries` (`handler_queries.go`) now enforces `EventDataStore` as
required (`api_op_ListQueries.go:38-41`) and resolves it via the existing
`Backend.GetEventDataStore`, so an unknown store returns
`EventDataStoreNotFoundException` (`deserializers.go:4909-4910`) via the
already-defined `ErrEventDataStoreNotFound` sentinel -- no new error type
needed. `pkgs/service/cloudtrail_capture.go`'s `wrapCloudTrailCapture` now
tees the response through a `captureResponseWriter` (swapping only
`*echo.Response`'s inner raw `http.ResponseWriter`, not
`echo.Context.Response()` itself -- `pkgs/telemetry.WrapEchoHandler`, which
runs *inside* this wrapper, type-asserts `c.Response()` to `*echo.Response`
directly and would nil-panic if that assertion started failing; this was
caught by `TestCloudTrailCapture_MutatingCallRecordedViaRegistry` panicking
under an earlier, cruder version of this change that replaced
`c.Response()` wholesale) to best-effort extract `ErrorCode`/`ErrorMessage`
for a failed mutating call, threaded into `managementEventDetail.ErrorCode`/
`ErrorMessage` (real, documented, top-level CloudTrail record fields --
`docs.aws.amazon.com/awscloudtrail/latest/userguide/
cloudtrail-event-reference-record-contents.html`).

Tests (all proven to fail against the pre-fix parser/handler first, per this
issue's requirement): `query_grammar_client_test.go` drives the real
`aws-sdk-go-v2/service/cloudtrail` client (reusing `handler_create_tags_test.go`'s
`newTestCloudTrailClient` helper) against a backend seeded via
`RecordManagementEvent` (the same real-activity-capture path
`TestGetQueryResults_RealRowsAndPagination` already used) --
`TestQueryGrammar_WhereClause` (table-driven: OR narrows, LIKE `%`/`_`,
LIKE case-sensitivity, NOT, IN/NOT IN, and both directions of
parenthesised-vs-default AND/OR precedence), `TestQueryGrammar_CountAggregate`
(COUNT(*) with and without GROUP BY, asserting the Trino-positional
`_col0`/`_col1` naming), `TestQueryGrammar_JoinReachesFailed` (a JOIN query
reaches FAILED with a non-empty ErrorMessage via DescribeQuery), and
`TestListQueries_ThroughClient_UnknownStoreErrors` (asserts the real
`*cttypes.EventDataStoreNotFoundException` via `errors.As`).
`query_exec_test.go`'s `TestQueryExecution_UnsupportedGrammarStillFinishes`
(a pre-existing test whose entire premise -- unsupported grammar silently
reaching FINISHED -- is exactly what this issue fixes) was replaced with
`TestQueryExecution_UnsupportedGrammarReachesFailed`, asserting FAILED +
ErrorMessage for the same JOIN-shaped query. `handler_queries_test.go` gained
`TestListQueries_RequiredEventDataStore` (missing -> 400, unknown -> 404) and
had its permissive-filter assertion (`EventDataStore: "eds-does-not-exist"`
expecting 200 + empty list) replaced with a second real event data store, since
that store no longer existing was the exact behavior this issue changes.
`handler_test.go`'s `TestCloudTrailListOperationsSmoke` no longer calls
`ListQueries` with an empty body (now a 400, not the 200 that test asserted for
every op in its table) -- it creates a real event data store first.

Not implemented in the SELECT/WHERE grammar, disclosed (see gaps): joins/set
operations across event data stores, SUM/AVG/MIN/MAX, subqueries, HAVING,
ORDER BY, DISTINCT -- all reach FAILED with a message, never silently empty.

Gates: `go build ./...` (repo-wide, clean), `go vet ./...` (repo-wide,
clean), `go test -race -count=1 ./services/cloudtrail/...` and
`./pkgs/service/...` (all pass), `golangci-lint run ./services/cloudtrail/...`
and `./pkgs/service/...` (0 issues each, after a `fieldalignment -fix` pass
over `services/cloudtrail/...` -- which required re-keying two struct
literals in `handler_queries_test.go` whose fields it reordered -- and
manual fixes for a `cyclop` split in the new tokenizer, a few `govet` shadow
renames in the new parser, and a `modernize`/`testifylint` cleanup in
touched test files). Files touched: `services/cloudtrail/{query_lex.go (new),
query_parse.go (new), query_where.go (new), query_grammar_client_test.go
(new), query_exec.go, queries.go, handler_queries.go, management_event.go,
handler_queries_test.go, query_exec_test.go, handler_test.go, PARITY.md}`
and `pkgs/service/cloudtrail_capture.go`. No other service's files touched.

## 2026-09-12: typed-client coverage sweep (gopherstack-n3zi)

Drove every previously-uncovered op (25/60 -> 60/60 typed-client-covered)
through the real `aws-sdk-go-v2/service/cloudtrail` client
(`realclient_channels_trails_and_management_test.go`, 11 cases covering the channel
lifecycle, event data store lifecycle + federation + ingestion + restore,
trail lifecycle, event selectors + event configuration, resource policy,
dashboard list/update, imports lifecycle, the query family
(CancelQuery/GenerateQuery/SearchSampleQueries), organization delegated
admin, ListPublicKeys, and the Insights family). This service already had
very dense prior wire-fidelity audit history (dated sections back to
2026-08-15, most ops annotated with exact SDK deserializer citations);
consistent with this campaign's observation that thick prior-audit services
yield fewer bugs per newly-covered op, only two real bugs were found, both
response-side accept-and-drop.

**Bugs found and fixed, both response-side member never set:**

1. `CreateChannel`'s response never echoed `Tags` (real `CreateChannelOutput.Tags`,
   `cloudtrail@v1.58.4` `api_op_CreateChannel.go:76`) even though the tags were
   correctly decoded and stored at creation -- a real client's `CreateChannel`
   call always saw an empty tag list. Fixed with a new `channelTagsList`
   helper (`handler_channels.go`), mirroring the existing `edsTagsList`
   pattern used by `CreateEventDataStore`.
2. `ListImports`' per-item shape omitted `Destinations` (real
   `types.ImportsListItem.Destinations`, `types/types.go:473`) -- present on
   `StartImport`/`GetImport`'s item shape but dropped from the list view, so
   a real client could never tell which event data store an import targeted
   without a follow-up `GetImport` call. Added to the per-item map
   (`handler_imports.go`).

No persisted (`backendSnapshot`) fields changed; `pkgs/persistence`'s
`TestSnapshotVersionGuard` confirmed no diff to `snapshot_inventory.json`
for cloudtrail. No version bump.

Gates: `go build ./...` (whole module, clean), `go vet ./services/cloudtrail/...`,
`go test -race -count=1 ./services/cloudtrail/...` (all pass, including the
new typed-client tests), `golangci-lint run --new-from-rev=HEAD
./services/cloudtrail/...` (0 issues). `cmd/paritylint` stays at 0 FAIL
(missing-items-still-open). Typed-client census: cloudtrail 25/60 -> 60/60
(100%).

## 2026-09-12 (gopherstack-xhu2t — reqfielddiff tier-1 sweep)

12 tier-1 findings reviewed. 3 fixed, 9 recorded as `items_still_open`.

- **Fixed**:
  - `CreateEventDataStore.StartIngestion` (default true, serializers.go:4461-4463)
    was undeclared; an event data store created with `StartIngestion: false`
    always came up `ENABLED` instead of `STOPPED_INGESTION`. Backend's
    `CreateEventDataStore` now takes a `startIngestion bool` param and sets
    the initial `Status` accordingly, matching `StopEventDataStoreIngestion`'s
    existing status value.
  - `CreateTrail.IsOrganizationTrail` / `UpdateTrail.IsOrganizationTrail`
    (serializers.go:4510-4512/5688-5690) were undeclared even though
    `Trail.IsOrganizationTrail` already existed and was echoed on every
    response — it just could never be set to true. Both ops now read and
    apply it.
- **Recorded** (9 fields across `ListInsightsData`/`ListInsightsMetricData`/
  `ListPublicKeys`/`SearchSampleQueries`): all four ops return a hardcoded
  empty list unconditionally, since CloudTrail Insights, legacy digest-file
  signing public keys, and the AWS-curated sample-query catalog are none of
  them modeled by this backend — see `items_still_open` for the full field
  list and reasoning.

Gates: `go build ./...`, `go vet ./services/cloudtrail/...`,
`go test -race -count=1 ./services/cloudtrail/...`, `golangci-lint run
--new-from-rev=HEAD ./services/cloudtrail/...` — all clean. No persisted
(`backendSnapshot`) fields changed (`Trail.IsOrganizationTrail` and
`EventDataStore.Status` both pre-existed); no `snapshot_inventory.json` rows
needed, no version bump.

## 2026-09-19 (enumcheck sweep)

LookupEvents leaked the persisted `Event.EventCategory` bookkeeping field
directly onto the wire under a top-level "EventCategory" key; the real
`LookupEventsOutput` Event shape (cloudtrail@v1.58.4 types.go:283) has no
such member at all (only nested inside the CloudTrailEvent JSON string).
Added a `lookupEventsEventWire` response type that excludes it while
leaving the persisted domain field and its internal EventCategory-filter
logic untouched. Proof: `TestLookupEvents_WireHasNoEventCategory` asserts
the key's absence from the raw response body.

## 2026-09-19: unbounded event-history growth (gopherstack parity-sweep, Part B)

`RecordEvent` (the pkgs/service CloudTrail-capture chokepoint, invoked
after every mutating API call on any registered service) appended to
`b.events` with no cap or retention — unbounded growth in hours-long
CI/dev sessions. Added a lazy, amortized trim enforcing CloudTrail Event
history's real 90-day window plus a 100k-entry safety cap; proved with
`TestRecordEvent_TrimsPastRetention`.

## 2026-10-04 (gopherstack-jrfzw multi-region)

cloudtrail is region-isolated: Trails, event data stores, channels, dashboards and queries live per region; management events captured by the registry are recorded in the region the call targeted, and siblings inherit the S3 backend. Per-region sibling handlers via `pkgs/regionpeers`; snapshots gain an additive `regions` key only when a sibling exists (no version bump; older snapshots restore). `NewHandler` alone stays single-region. Proof: `TestHandler_MultiRegionIsolation`, `TestHandler_MultiRegionPersistence`, `TestRegionIsolation/cloudtrail`. Limitation: the dashboard shows the home region only.

## 2026-10-04 (reqfielddiff tier-1 pass)

ListInsightsMetricData now returns a real series: recorded management events matching EventSource/EventName (ApiCallRateInsight counts calls; ApiErrorRateInsight counts events whose CloudTrailEvent errorCode equals ErrorCode) bucketed by Period (60/300/3600, default 3600) over [StartTime, EndTime) (default: the last 90 days), with DataType NonZeroData/FillWithZeros, MaxResults (1-21600) and NextToken. Invalid InsightType/DataType/Period/MaxResults, a missing ErrorCode for the error-rate type, or an inverted range return InvalidParameterException (the only validation code the pinned SDK declares for the op). The series reflects this emulator's own API traffic, not an Insights baseline; TrailName only echoes TrailARN and does not scope the events. Proof: `TestListInsightsMetricData_FromRecordedEvents`.

## 2026-10-05 (reqfielddiff tier-2 pagination)

FIXED: ListQueries applies StartTime/EndTime to the query creation time (api_op_ListQueries.go); ListChannels, ListEventDataStores, ListImports, ListImportFailures, GetQueryResults and LookupEvents return InvalidNextTokenException for a malformed NextToken (deserializers.go:3457-5314) instead of restarting; LookupEvents parsed StartTime/EndTime as int64 so the SDK's fractional epoch seconds failed with InvalidParameterCombinationException, now float64. RECORDED: ListPublicKeys/ListTags NextToken is "Reserved for future use" (false positive); ListInsightsData and SearchSampleQueries stay always-empty (see items_still_open); ListImportFailures is always empty (no import engine). Proof: `TestListOps_RejectMalformedNextToken`, `TestListQueries_TimeRange`, `TestLookupEvents_FractionalTimes`.

## 2026-10-05 (reqfielddiff tier-1/2 pass 8)

RECORDED: ListPublicKeys StartTime/EndTime are ignored; the op always returns an empty list (no digest signing keys are modeled).

## 2026-10-05 (pass 9, gopherstack-9x62)

FIXED: CreateDashboard read the creation tags from `Tags`, but the wire member is `TagsList` (api_op_CreateDashboard.go), so every tag a real client sent was dropped; `handler_dashboards_test.go` sent the same wrong key and now sends `TagsList`. StartImport with ImportId retries a STOPPED or FAILED import (back to INITIALIZING; ImportNotFoundException for an unknown ID; InvalidParameterCombinationException when combined with Destinations/ImportSource/event times). Proof: `dropped_members_sdk_test.go`. UNVERIFIED against real AWS: the rejection of a retry on an import that is not STOPPED or FAILED.

Adjudicated (reqfielddiff -adjudicated), unchanged:
- GetQueryResults.EventDataStoreOwnerAccountId: cross-account (delegated administrator) queries; this backend is single-account.
- ListInsightsData.Dimensions: no Insight events are generated to filter (see items_still_open).
- StartDashboardRefresh.QueryParameterValues: dashboard-internal and echoed by no output (see items_still_open).
- SearchSampleQueries.SearchPhrase: the AWS-owned sample-query catalog is unmodeled (see items_still_open).

## 2026-10-10 (service realism pass)

FIXED: botocore-based clients (AWS CLI v1/v2, boto3, CDK) send `X-Amz-Target: com.amazonaws.cloudtrail.v20131101.CloudTrail_20131101.<Op>`; the Go SDK sends the bare `CloudTrail_20131101.<Op>`. The handler only matched the bare form, so every CLI/boto3 call fell through to S3 (`SignatureDoesNotMatch ... scoped to s3`). `RouteMatcher` and `ExtractOperation` now strip the namespace. NOT FIXED here (root wiring, owned by internal/app/cli.go): `routeTargetGates()["CloudTrail"]` in `internal/routegates/gates.go` must also list `com.amazonaws.cloudtrail.v20131101.` or the router index never offers the request to this handler, and `services/iam/actions.go` needs the same prefix for IAM action mapping; `pkgs/chaos` also splits the target on the first `.`.
FIXED: CreateTrail validates the documented name rules (3-128 chars, letters/numbers/`.`/`_`/`-`, alphanumeric ends, no adjacent separators, not an IP address) with `InvalidTrailNameException`; CreateEventDataStore/UpdateEventDataStore validate the name (3-128) and RetentionPeriod (7-3653) with `InvalidParameterException`; LookupEvents rejects MaxResults > 50 (`InvalidMaxResultsException`) and unknown LookupAttribute keys (`InvalidLookupAttributesException`); PutEventSelectors rejects a ReadWriteType outside All/ReadOnly/WriteOnly and more than 5 selectors (`InvalidEventSelectorsException`). Error messages no longer repeat the code (`TrailNotFoundException: ...`). Query IDs are UUIDs (the CLI model requires 36+ chars; `query-000001` failed client-side validation). Proof: `validation_sdk_test.go`.
LENIENT (recorded): the trail's S3 bucket policy, SNS topic existence and KMS key are not checked (`InsufficientS3BucketPolicyException`, `InvalidSnsTopicNameException`, `KmsKeyNotFoundException`) because in-repo callers create trails against bare buckets; StartQuery does not resolve its FROM clause to an existing event data store; DeleteEventDataStore hard-deletes instead of entering PENDING_DELETION (RestoreEventDataStore therefore always reports not-found) because the Terraform provider's delete waiter behaviour against PENDING_DELETION could not be verified here.

## Emulator choices where the vendor is silent

- gopherstack-53eh: unaliased aggregates are named _col<N> by position, inferred from Trino; AWS documents no naming convention, so it is unverifiable.
- GetEventDataStore PartitionKeys content is AWS-computed and undocumented in the SDK; StartQuery QueryParameters ($StartTime$/$EndTime$/$Period$) are recorded on the Query but their substitution semantics are undocumented.
