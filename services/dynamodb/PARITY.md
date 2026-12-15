---
service: dynamodb
sdk_module: aws-sdk-go-v2/service/dynamodb@v1.75.1   # version audited against (go.mod pin)
last_audit_commit: e1e3f187f  # 2026-09-26 global-tables-v2-autoscaling pass: ReplicaUpdates + AutoScalingRoleArn/ScalingPolicies; prior: cd027034c
last_audit_date: 2026-10-10
  # 2026-09-26 (this audit): UpdateTableReplicaAutoScaling's ReplicaUpdates
  # (per-replica read-capacity + per-replica-per-GSI read-capacity) is now
  # wired end to end (wire, backend, Describe echo) -- previously accepted
  # nowhere on the wire, the exact "no per-replica field to route into" gap
  # the 2026-09-20 audit re-verified genuine. AutoScalingRoleArn and
  # ScalingPolicies (TargetTrackingScalingPolicyConfiguration) are now
  # accepted, stored, and echoed back exactly as the caller supplied them
  # (not fabricated -- no IAM/policy engine backs them). Also found and fixed
  # PARITY.md staleness: the gopherstack-1vv2 items_still_open entry claiming
  # ReplicaAutoScalingDescription.GlobalSecondaryIndexes was "never populated"
  # was already false by the time of this audit -- a prior commit had already
  # wired the per-GSI write-capacity echo into replicaAutoScalingDescriptionsRLocked
  # without updating items_still_open (see autoscaling family below).
overall: A   # gopherstack-rkmp deep pass (this audit, 2026-08-14): struct-field-diffed every wire model against the pinned SDK (see Notes) and fixed 3 more wire drops -- Query/Scan AttributesToGet (undeclared, and even where declared elsewhere the projection resolver never consulted it for these two ops), GSI/LSI IndexArn (+GSI IndexSizeBytes/Backfilling), ListBackups BackupSummary.BackupSizeBytes. PARITY.md itself was stale by 6 commits (7a2189b06..bc2e6285a) before this update -- see Notes. CONFIRMED FIXED, previously an open gap here: GSI/LSI Query full-scan (17c0ac7a7 added real per-GSI/LSI indexes; gopherstack-anlc verified 4.8-5.0us flat vs 1.82-28.0ms before). gopherstack-lze5 (2026-08-14, follow-up pass): PutItem/UpdateItem/DeleteItem's legacy Expected/ConditionalOperator/AttributeUpdates parameters -- the conditional-check-bypass and no-op-write bugs -- are now FIXED by translation into the existing expr evaluator. gopherstack-yvs8 (2026-08-14, follow-up to lze5): Query/Scan's legacy KeyConditions/QueryFilter/ScanFilter -- the "ScanFilter/QueryFilter silently returns every item" and "KeyConditions silently dropped" failure modes -- are now FIXED the same way (translation into KeyConditionExpression/FilterExpression, reusing the existing evaluator paths); see gaps for the KeySchema-reordering writeup. ReturnConsumedCapacity=INDEXES (gopherstack-glfv) is fixed -- see the 2026-10-01 note.
protocol: json-1.0 (DynamoDB_20120810 targets)
families:
  item_crud:    {status: ok, note: PROVEN — condition eval, all ReturnValues, ItemCollectionMetrics/LSI 10GB, WCU/RCU formulas. 2026-08-13: GetItem's wire model (models.GetItemInput/GetItemOutput) was silently dropping ReturnConsumedCapacity, ConsistentRead, AttributesToGet on input and ConsumedCapacity on output even though the backend computed everything correctly -- fixed at the wire boundary in models/convert_ops.go, not the backend. Same day, separately: CreateTable dropped SSESpecification/OnDemandThroughput on input (7a2189b06); UpdateTable dropped DeletionProtectionEnabled/TableClass/BillingMode/SSESpecification (7a2189b06); DescribeBackup/DeleteBackup dropped two required SourceTableDetails members (bc2e6285a). 2026-08-14 (this audit): ListBackups' BackupSummary had no BackupSizeBytes field at all, even though CreateBackup/DescribeBackup's BackupDetails already carried it for the same backup via the real per-backup b.SizeBytes -- fixed in models/types.go + backup_ops.go's collectBackupSummaries. 2026-08-14 (gopherstack-lze5): PutItem/UpdateItem/DeleteItem's legacy Expected/ConditionalOperator (conditional-write) and UpdateItem's AttributeUpdates (legacy update) parameters were wire-serialized (confirmed against serializers.go) but declared nowhere in models/types.go, so a legacy client's conditional check or update silently never happened -- 200 OK either way. Fixed by translating them into an equivalent ConditionExpression/UpdateExpression (synthesized #name/:value placeholders) and reusing the exact same evaluator path PutItem/UpdateItem/DeleteItem already use for the modern expression API, rather than a second evaluation engine -- see gaps for the full writeup and citations. legacy_conditional_params_test.go drives the real aws-sdk-go-v2 client and asserts behaviour (blocked writes stay unchanged, ADD/DELETE/PUT actually mutate the item), each hand-verified to fail against unfixed code.}
  query_scan:   {status: ok, note: PROVEN pagination (LastEvaluatedKey w/ base-PK fusion for GSI/LSI, 1MB/Limit); FIXED Select/COUNT omits Items + Select constraint validation. 2026-08-13: ToSDKQueryInput never copied ReturnConsumedCapacity/Select despite models.QueryInput declaring ReturnConsumedCapacity (Select wasn't declared at all); models.ScanInput was missing ReturnConsumedCapacity/ConsistentRead/Select entirely and models.ScanOutput was missing ConsumedCapacity -- all fixed at the wire boundary. A real client could never get ConsumedCapacity from Query/Scan, nor a COUNT-only Scan/Query response, regardless of what it requested. GSI/LSI Query full-scan gap (previously documented here) is FIXED -- see overall. 2026-08-14 (this audit): AttributesToGet (the legacy pre-expression projection parameter, still real and wire-serialized per api_op_Query.go:92/api_op_Scan.go) was declared on neither models.QueryInput nor models.ScanInput, so it was silently dropped by json.Unmarshal regardless of what a client sent. Fixing the wire model alone was not enough: item_ops_query.go's collectQueryPage and item_ops_scan.go's doScan built their Projector from ProjectionExpression only, never falling back to AttributesToGet the way GetItem/BatchGetItem's resolveProjection() already did -- so even a correctly-wired AttributesToGet would have been silently ignored by the projection logic itself. Fixed both layers (models/types.go + convert_ops.go for the wire, item_ops_query.go/item_ops_scan.go for resolveProjection() reuse), and added the AttributesToGet+ProjectionExpression mutual-exclusion validation Query/Scan were missing (validateProjectionParams, already used by GetItem/BatchGetItem). Test: TestQueryScan_AttributesToGet_SurvivesWireConversion (hand-verified to fail against unfixed code: both subtests failed with "AttributesToGet should have excluded 'other'"). 2026-08-14 (gopherstack-yvs8): KeyConditions/QueryFilter (Query) and ScanFilter (Scan), the remaining legacy pre-expression parameters, were declared on neither models.QueryInput nor models.ScanInput (same wire-drop class as AttributesToGet above, and as Expected/AttributeUpdates on item_crud) -- fixed by adding models.LegacyCondition + the KeyConditions/QueryFilter/ScanFilter/ConditionalOperator fields, and translating them (legacy_query_scan.go) into KeyConditionExpression/FilterExpression through the same evaluator paths item_ops_query.go/item_ops_scan.go already use. See gaps for the KeySchema-reordering fix to item_ops_query.go's PK-position-dependent fast path, and citations.}
  batch:        {status: ok, note: FIXED BatchWriteItem duplicate-key validation (was missing; BatchGetItem had it). 2026-08-13: BatchGetItem/BatchWriteItem never called the throttler at all (db.throttler.ConsumeRead/ConsumeWrite) despite ProvisionedThroughputExceededException being a real, documented error for both ops (confirmed against deserializers.go's per-op error switch) -- provisioned-capacity tables never throttled batch calls even though every single-item op did; fixed with per-table charging mirroring the existing single-item formulas, PAY_PER_REQUEST still bypasses. Also: models.BatchGetItemInput/BatchWriteItemInput had no ReturnConsumedCapacity field at all (BatchWriteItemInput also missing ReturnItemCollectionMetrics) -- silently dropped on the wire regardless of client request; fixed in models/convert_ops.go. BatchWriteItemOutput.ItemCollectionMetrics (a real, conditionally-populated SDK field per api_op_BatchWriteItem.go) was never populated by the backend even when requested on an LSI table -- wired using the same per-item SizeEstimateRangeGB formula PutItem/DeleteItem already use. BatchExecuteStatement dropped per-statement ConsistentRead on input, already forwarded correctly once it arrived (fbc2cfe1f).}
  transactions: {status: ok, note: FIXED TransactWriteItems Update key-mutation — was NOT validated, silently corrupted pkIndex/pkskIndex (state corruption bug). 2026-07-24: FIXED gopherstack-daa — Put/Update/Delete/ConditionCheck now reject an ExpressionAttributeNames/Values placeholder unused by that item's expression(s), matching plain PutItem/UpdateItem/DeleteItem (checkUnusedExpressionAttributeNames/Values in expressions.go); Update correctly considers both UpdateExpression AND ConditionExpression when deciding "used". Enforced pre-lock in validateTransactWriteItems (transact_validation.go) so it's a plain ValidationException, not wrapped in CancellationReasons — matches AWS request-validation-time semantics. 2026-08-13: TransactWriteItems/TransactGetItems never called the throttler (same gap as BatchWriteItem/BatchGetItem above); fixed with per-table charging. ToSDKTransactWriteItemsInput had a dangling `// ReturnItemCollectionMetrics` comment instead of actually copying the field, so it was always dropped on the wire even though models.TransactWriteItemsInput declared it and TransactWriteItemsOutput.ItemCollectionMetrics (a real SDK field) was never populated by the backend regardless; both fixed. 2026-10-30: transaction conflicts modeled (see 'Transaction conflicts' section below): items of an in-flight TransactWriteItems/TransactGetItems/ExecuteTransaction are tracked, and genuinely overlapping requests get the documented TransactionConflictException / TransactionCanceledException(TransactionConflict) / UnprocessedItems outcome; the chaos effect dynamodb:transaction-conflict forces it.}
  streams:      {status: ok, note: PROVEN shard-iterator sequence clamping, trim-horizon; streamARNIndex now a store.Table, verified Put/Delete key derivation unchanged. 2026-07-24 (gopherstack-exg7): (1) DescribeStream's ShardFilter{Type:CHILD_SHARDS,ShardId} was accepted on the wire but silently ignored — now filters found.streamShards by ParentShardID (parseShardFilter/filterChildShards in streams_ops.go), rejecting unsupported filter Types and a missing ShardId with ValidationException; verified a filter that legitimately matches zero shards returns a real empty Shards list rather than the "stream just enabled" placeholder shard (buildSDKShardsList's synthesizePlaceholder flag). (2) ShardIteratorStore gained a clock-injection seam (now func() time.Time, SetClock/Now) — resolveIterator's expiry check now reads db.iteratorStore.Now() instead of time.Now() directly, so ExpiredIteratorException is exercised end-to-end via GetShardIterator -> advance fake clock -> GetRecords in a test, not just via the pre-existing ExpireAllShardIteratorsForTest backdate-hack. (3) De-duplicated the wire<->SDK AttributeValue conversion functions that were split across streams_ops.go (wire->SDK: toStreamAttributeValue/dispatchStreamType/buildSDKStreamItem/buildSDKRecord) and streams_wire.go (SDK->wire: FromStreamAttributeValue/FromStreamItem) — both directions (and their shared sentinel errors) now live together in streams_wire.go; streams_ops.go keeps only shard/record-management logic.}
  janitor_ttl:  {status: ok, note: PROVEN batched-lock, ctx-cancel, quickselect eviction, ring-buffer compaction}
  datalayer:    {status: ok, note: RE-AUDITED — ce30166a converted db.Tables/Backups/GlobalTables/exports/imports/streamARNIndex from raw maps to pkgs/store.Table+Index (composite key tableKey(region,name), region derived by parsing TableArn via tableRegion()). Verified every insertion site (CreateTable, RestoreTable, CreateGlobalTable replicas, cloneTableSchema, applyOneReplicaTableEntry) builds TableArn with the same region string used as the store key *before* Put, so tableRegion(t) round-trips correctly; TableArn is never mutated post-insert. No stale map-key leaks (tablesByRegion Index auto-empties groups on last delete, unlike the old per-region submap). Persistence snapshot reshaped map->sorted slice + added a schema version gate (old snapshots discarded cleanly on upgrade, matching the sqs/ec2 precedent) — intentional, not a parity bug.}
  admin_lists:  {status: ok, note: gopherstack-6flj (2026-08-15) wrapper-key sweep of all 22 List+Describe+Get ops (ListBackups/ListContributorInsights/ListExports/ListGlobalTables/ListImports/ListTables/ListTagsOfResource, the 13 Describe* ops, GetItem, GetResourcePolicy) — every top-level wrapper key diffed field-by-field against its own api_op_*.go Output struct in the pinned aws-sdk-go-v2/service/dynamodb@v1.63.1 module cache; all correct, no wrong/silent-empty key found, no shared-converter cross-op mismatch (exportTableToPointInTimeOutput is legitimately shared by ExportTableToPointInTime/DescribeExport — both real Outputs are ExportDescription-only). One real gap found and fixed: DescribeContributorInsightsOutput.LastUpdateDateTime (deserializers.go:18441, epoch-seconds) was entirely unmodeled — the backend never tracked when contributor insights was last toggled. Fixed by adding Table.ContributorInsightsLastUpdate (set in setContributorInsightsLocked on every UpdateContributorInsights call) and emitting it only once non-zero (a never-toggled table reports it absent, matching AWS's own "populated once an action has occurred" behavior, not a fabricated zero time). See gaps for FailureException (same struct, correctly left unmodeled). Re-verified 2026-09-19 (over-wide-response sweep, gopherstack): this prior pass only diffed top-level wrapper keys; this pass diffed each List op's item shape member-by-member against dynamodb@v1.67.0 and confirmed all four already exact -- ListBackups' BackupSummary (backup_ops.go:187-198; BackupExpiryDateTime correctly absent, genuinely inapplicable since CreateBackup only ever produces BackupTypeUser backups, per the real API's own "applicable ... for backups created by AWS Backup" doc), ListContributorInsights' ContributorInsightsSummary (contributor_insights.go:164-168; IndexName correctly absent -- table-level summaries only, matching this backend's documented GSI-mirrors-table design), ListExports' ExportSummary (import_export_s3.go:995-1000), ListImports' ImportSummary (import_export_s3.go:700-709). Proven via TestListSummaryShapes (list_summary_shapes_test.go, real client, all four ops).}
  autoscaling:  {status: fixed, note: "2026-08-21 (gopherstack-1vv2, InMemoryDB receiver-scope sweep): UpdateTableReplicaAutoScaling built a brand-new autoScalingSettings from only the current call's fields and assigned it wholesale over table.AutoScaling. GlobalSecondaryIndexUpdates and ProvisionedWriteCapacityAutoScalingUpdate are independently optional on the real input (api_op_UpdateTableReplicaAutoScaling.go) -- a call updating only one GSI's auto scaling settings silently wiped a previously-set table-level write-capacity autoscaling config, and vice versa. Fixed: autoScalingSettingsFromInput -> mergeAutoScalingSettingsFromInput, which merges into the existing table.AutoScaling (creating one only if nil) instead of replacing it. TestUpdateTableReplicaAutoScaling_WriteAndGSIUpdatesDontClobberEachOther (autoscaling_status_agreement_internal_test.go), hand-verified to fail against unfixed code. Other InMemoryDB Update* methods checked in the same sweep (UpdateContinuousBackups/UpdateContributorInsights/UpdateGlobalTable/UpdateGlobalTableSettings/UpdateItem/UpdateKinesisStreamingDestination/UpdateTable/UpdateTimeToLive) already merge field-by-field or are single-scalar toggles -- no further bugs of this shape found. GlobalSecondaryIndexes autoscaling settings being stored but never echoed on ReplicaAutoScalingDescription was fixed in a later, undated commit (confirmed by reading replicaAutoScalingDescriptionsRLocked, which already builds gsiDescriptions from table.AutoScaling.GlobalSecondaryIndexes) -- items_still_open still listed it as open until this audit corrected the staleness. 2026-09-26 (this pass, global-tables-v2-autoscaling): (1) ReplicaUpdates ([]types.ReplicaAutoScalingUpdate, RegionName + ReplicaProvisionedReadCapacityAutoScalingUpdate + ReplicaGlobalSecondaryIndexUpdates) is now accepted on the wire (handler_autoscaling.go's replicaAutoScalingUpdateWire), merged per-replica without clobbering other replicas (mergeReplicaAutoScalingFromUpdates, store.go's new Table.ReplicaAutoScaling map keyed by RegionName), validated (ResourceNotFoundException if the named region isn't one of the table's replicas, ValidationException if MinimumUnits>MaximumUnits), and echoed back as ReplicaProvisionedReadCapacityAutoScalingSettings + per-GSI ProvisionedReadCapacityAutoScalingSettings on both Update and Describe. (2) AutoScalingRoleArn and ScalingPolicyUpdate/ScalingPolicies (TargetTrackingScalingPolicyConfiguration: TargetValue/DisableScaleIn/ScaleInCooldown/ScaleOutCooldown) are now accepted, stored on autoScalingThroughput, and echoed back exactly as the caller supplied them on every AutoScalingSettingsDescription this package emits (table-level write, per-GSI write, per-replica read, per-replica-per-GSI read) -- an honest echo of the caller's own input, not fabrication: this backend still has no IAM-role or scaling-policy evaluation engine behind these values. (3) UpdateTableReplicaAutoScaling now validates BillingMode==PROVISIONED before accepting any actual settings change (ValidationException on a PAY_PER_REQUEST table; a bare TableName-only call, as used to refresh replica status, is exempt) -- own wording, disclosed: no verbatim AWS rejection string was found (see AutoScalingSettingsUpdate docs + Terraform/CDK issue reports establishing the underlying PROVISIONED-only constraint). Tests: autoscaling_replica_updates_test.go (real aws-sdk-go-v2 client, table-driven validation cases, ReplicaUpdates round-trip, unknown-region ResourceNotFoundException). 2026-09-26 (gopherstack-101r, applicationautoscaling cross-service wiring): the deferred cross-service decision above is now wired. services/applicationautoscaling (source: itself, not this package -- avoids the dynamodb<->applicationautoscaling import cycle) pushes RegisterScalableTarget/PutScalingPolicy(ServiceNamespace=dynamodb) straight into this table's own AutoScaling/ReplicaAutoScaling state via this package's own UpdateTableReplicaAutoScaling/DescribeTableReplicaAutoScaling (dynamodb remains the single source of truth; applicationautoscaling keeps no separate copy for the dynamodb namespace), so a target/policy registered through either API is immediately visible through the other. Also required here, found while making that wiring actually usable for the common case: DescribeTableReplicaAutoScaling/UpdateTableReplicaAutoScaling's Replicas list was empty for a plain (non-global-table) table -- table.Replicas (see buildReplicasExcluding in global_tables.go) intentionally excludes a table's own home region once real Global Tables replicas exist elsewhere, but was never populated with anything for a table that has no Global Tables replication at all, even though real DynamoDB reports exactly one Replicas entry (its own region) for a single-region table -- the dominant real-world case for Application Auto Scaling against DynamoDB, per Terraform's aws_appautoscaling_target/aws_appautoscaling_policy needing zero Global Tables involvement. Fixed with autoScalingReplicaEntries (autoscaling.go): synthesizes one virtual replica entry for the table's own home region (tableRegion(table)) when table.Replicas is empty, used by both replicaAutoScalingDescriptionsRLocked (Describe/Update's response) and tableHasReplicaRegion (ReplicaUpdates' region validation) -- confined to this file, does not touch table.Replicas itself or any other consumer (DescribeTable, ListGlobalTables, etc.). TestDescribeTableReplicaAutoScaling/DescribeTableReplicaAutoScaling_NoReplicas (backup_replica_test.go), which had asserted the old empty-Replicas behavior as correct, was updated to assert the single home-region entry instead. Not wired, disclosed (matches real AWS, confirmed via Application Auto Scaling's own docs + a real-account error transcript, not guessed): DeregisterScalableTarget does not clear this table's AutoScaling/ReplicaAutoScaling state, and deleting a table does not deregister its Application Auto Scaling scalable targets -- real AWS leaves both orphaned the same way (Application Auto Scaling's RegisterScalableTarget/DeregisterScalableTarget docs describe cleanup as the caller's own responsibility; see services/applicationautoscaling/PARITY.md for the full writeup and citations)."}
  global_table_settings_autoscaling: {status: fixed, note: "2026-08-23 (manifest-harvest pass): UpdateGlobalTableSettingsInput's GlobalTableProvisionedWriteCapacityAutoScalingSettingsUpdate, GlobalTableGlobalSecondaryIndexSettingsUpdate (global, not per-replica, per-GSI write autoscaling), ReplicaSettingsUpdate[].ReplicaProvisionedReadCapacityAutoScalingSettingsUpdate, and ReplicaGlobalSecondaryIndexSettingsUpdate[].ProvisionedReadCapacityAutoScalingSettingsUpdate (api_op_UpdateGlobalTableSettings.go, types.go:2891/2962/1881) were all accepted on the wire (handler_global_tables.go's updateGlobalTableSettingsInput had no struct fields for any of them) then silently dropped -- an accept-and-drop wire gap, same class as UpdateTableReplicaAutoScaling's pre-1vv2-fix clobber bug but never wired at all rather than clobbered. Fixed: StoredGlobalTable gained WriteCapacityAutoScaling/GSIWriteCapacityAutoScaling, StoredReplicaSettings/StoredReplicaGSISettings gained ReadCapacityAutoScaling, all reusing the existing autoScalingThroughput persisted shape and throughputFromUpdate/sdkAutoScalingSettingsDescription converters UpdateTableReplicaAutoScaling already has (autoscaling.go) -- no new evaluator. Both UpdateGlobalTableSettings and DescribeGlobalTableSettings now echo the same stored settings (global write-capacity autoscaling applies uniformly across replicas, matching how WriteCapacityUnits already does, since it is a global-table-level setting in the v1 API, not per-replica). Verified via TestGlobalTableSettings_AutoScaling, driven through the real aws-sdk-go-v2 client, hand-reverted (services/dynamodb/{global_tables,handler_global_tables,store}.go) to confirm it fails against unfixed code (nil ReplicaProvisionedWriteCapacityAutoScalingSettings), restored, md5sum identical. Additive-only struct fields; pkgs/persistence snapshot-version guard confirmed no bump needed."}
  kinesis_streaming_disable_echo: {status: fixed, note: "2026-08-23 (manifest-harvest pass): DisableKinesisStreamingDestinationOutput.EnableKinesisStreamingConfiguration (deserializers.go:18931 -- a real modeled response member on Disable despite its SDK doc comment reading 'the destination for the Kinesis streaming information that is being enabled', a codegen doc-comment artifact shared with Enable/Update, not evidence the field is request-only) was never populated; DisableKinesisStreamingDestination always returned it as nil/absent even though the backend already tracked the destination's precision (KinesisDestinationEntry.Precision) right up until deleting it. Fixed: removeKinesisDestinationLocked now returns the removed entry's precision, echoed back as EnableKinesisStreamingConfiguration (defaulting to MILLISECOND, matching Enable/Describe's existing default). Verified via TestDisableKinesisStreamingDestination_EchoesConfig, hand-reverted (kinesis_streaming.go, handler_kinesis_streaming.go) to confirm nil response before the fix, restored, md5sum identical."}
  pagination_sweep: {status: fixed, note: "2026-08-28/29 (wrapper-key-sweep-rds-cloudwatch-sqs-sns pagination pass): audited every List/Describe/Query/Scan op with a page-size + continuation member against the pinned SDK. ListGlobalTables' applyGlobalTableLimit only capped the page when the caller supplied an explicit Limit; an omitted Limit (ListGlobalTablesInput.Limit doc, api_op_ListGlobalTables.go:35, 'if the parameter is not specified, DynamoDB defaults to 100') returned every global table uncapped with no LastEvaluatedGlobalTableName. Fixed: applyGlobalTableLimit now falls back to defaultListGlobalTablesLimit=100. TestListGlobalTables_DefaultLimitPagination (wire_field_fixes_test.go) creates 105 global tables, drives the real SDK client through the full pagination loop with no Limit set, and asserts each page is <=100 and the union is exactly the 105 names with no duplicates; hand-reverted to confirm it fails against unfixed code (page of 105), restored. Everything else audited CORRECT: Query/Scan's Limit-as-items-examined + post-limit-filter + ExclusiveStartKey/LastEvaluatedKey semantics (item_ops_query.go/item_ops_scan.go) match AWS's own documented 'LastEvaluatedKey may be non-nil with nothing left to return' behavior -- collectQueryPage emits LastEvaluatedKey whenever the Limit boundary is hit, including on the true last item (no i<len-1 guard, unlike scanPage's), which is correct-but-surprising, not a bug: a client resuming from that key gets an empty page with a nil LastEvaluatedKey next call, one harmless extra round trip, exactly the documented AWS gotcha. ListBackups/ListContributorInsights/ListExports/ListImports/ListTables all correctly consume+truncate+emit. ListTagsOfResource ignores NextToken/returns everything in one call by design: the real op has no MaxResults input member at all and no documented default page size to impose (DO-NOT-INVENT-A-PAGE-SIZE), so returning the full <=50-tag set in one page is the only non-fabricated implementation."}
  global_table_settings_rcu_writethrough: {status: fixed, note: "2026-09-11 (gopherstack-l3vv part b): UpdateGlobalTableSettings cached ReplicaSettingsUpdate[].ReplicaProvisionedReadCapacityUnits into gt.ReplicaSettings[region].ReadCapacityUnits and echoed it back on its own response, but never wrote it through to the real replica Table's ProvisionedThroughput.ReadCapacityUnits. DescribeGlobalTableSettings reads that value from the real table (replicaTableCapacityRLocked -> getTableInRegionRLocked/provisionedThroughputRLocked), never from the cache, so after a single UpdateGlobalTableSettings call the two ops could permanently disagree with no way to reconcile. Fixed with a collect-then-apply split rather than nesting locks: updateGlobalTableSettingsLocked (already under db.mu.Lock) now also resolves each updated region's real *Table pointer via the new collectReplicaCapacityWritesLocked and returns it as []pendingReplicaCapacityWrite; UpdateGlobalTableSettings applies them (applyPendingReplicaCapacityWrites, one table.mu.Lock per replica) only after updateGlobalTableSettingsLocked's defer has released db.mu. This package never holds db.mu and a Table's own mu at the same time anywhere -- every table.mu acquisition (getTable/tableStatusRLocked, replicaTableCapacityRLocked/provisionedThroughputRLocked, applyUpdateTableLocked/table_ops.go:1028) happens strictly after the db.mu-holding call that looked the Table pointer up has already returned; the one place in this exact file that mutates a live *Table's fields while db.mu is still held (ensureReplicaTablesLocked's `existing.GlobalTableName = name`/`t.Replicas = ...`) does so WITHOUT table.mu at all, which is a pre-existing lock-bypass, not evidence of a safe nested order -- so no established nested precedent existed to follow, and restructuring to release-then-lock was the correct call per the issue's own guidance. GlobalTableProvisionedWriteCapacityUnits (a global, not per-replica, v1 field) has the identical read-from-real-table-only divergence in replicaTableCapacityRLocked's wcu return, confirmed while fixing this, but is OUT OF SCOPE here (the issue's own triage names only ReplicaProvisionedReadCapacityUnits) -- flagged for a follow-up, not fixed. TestGlobalTableSettings_UpdateWritesThroughToReplicaTable (global_table_settings_writethrough_test.go) drives the real aws-sdk-go-v2 client against two differently-configured region clients, updates RCU on one replica, and asserts both DescribeTable on that replica and DescribeGlobalTableSettings agree on the new value; hand-verified to fail against the pre-fix code (both read back the stale initial RCU). Also fixed in the same file, unrelated to the lock work: buildGlobalTableReplicaDesc built its ReplicaGlobalSecondaryIndexSettings slice by ranging rs.GSISettings (a map) directly -- nondeterministic order; now goes through the new sortedGSISettingsNames. No persisted field added; pkgs/persistence snapshot-version guard unaffected."}
  expr_partiql_behavioral_audit: {status: fixed, note: "2026-09-11 (gopherstack-hpzv): first fresh behavioral audit of services/dynamodb/expr (condition/filter/update/projection/key-condition expressions) and PartiQL execution (partiql.go, execute_transaction.go) against the DynamoDB developer guide, not just wire-shape diffing. Rules audited (verdict): condition/filter comparators incl. binary/set/cross-type-false (ok, pre-existing), BETWEEN/IN/attribute_exists/attribute_not_exists/attribute_type/begins_with/contains incl. set+list membership (ok), contains(a,a) must error (fixed -- was silently allowed), AND/OR/NOT precedence+parens (ok, verified against ql operator precedence list), document paths incl. nested maps/list indexes (ok), IN capped at 100 values (fixed -- was unbounded), reserved words (unmodeled, see below), SET arithmetic on non-Number operands (fixed -- silently coerced to 0, now errors), list_append/if_not_exists (ok), SET creating a nested path when the parent map does not exist (fixed -- was silently auto-vivifying the parent map; AWS: 'You cannot update nested map attributes if the parent map does not exist ... ValidationException: The document path provided in the update expression is invalid for update' -- Expressions.UpdateExpressions.html), duplicate/overlapping document paths across actions e.g. `SET a = :x, a.b = :y` (fixed -- was unchecked; AWS observed wording 'Two document paths overlap', exact developer-guide text not found so closest-known wording used), each action keyword (SET/REMOVE/ADD/DELETE) usable only once (fixed -- was unchecked; guide: 'each action keyword can appear only once'), REMOVE list index / non-existent path no-op (ok), ADD for Number and Set incl. type-mismatch rejection (fixed -- ADD against an existing non-Number/non-Set attribute, or with a non-Number/non-Set value, silently no-op'd instead of erroring; guide: 'The ADD action supports only number and set data types'), DELETE from sets incl. type-mismatch rejection (fixed -- same silent-no-op class as ADD), multiple update clauses evaluate against the PRE-UPDATE item snapshot, not sequential left-to-right mutation (fixed -- was sequential, so e.g. `REMOVE a SET b = a, c = b` gave `c` the just-assigned `b` instead of the original `a`'s value per the guide's own worked example), key-condition partition-equality + sort comparators/begins_with/BETWEEN + non-key-attribute rejection (ok, pre-existing), projection nested paths/list indexes (ok). PartiQL: SELECT WHERE on key vs non-key (full-table scan allowed, ok/documented), ORDER BY/LIMIT/BEGINS_WITH/CONTAINS/ATTRIBUTE_TYPE/SIZE/MISSING/IN/BETWEEN/nested paths (ok, pre-existing), INSERT duplicate-key DuplicateItemException (ok, pre-existing), UPDATE/DELETE with WHERE, parameters, BatchExecuteStatement per-statement Error entries and the 25-statement cap (ok, pre-existing), RETURNING clause (verified NOT a real feature for write statements -- ql-reference.multiplestatements.transactions.html explicitly states 'This statement doesn't return any values for Write operations (INSERT, UPDATE, or DELETE)'; no RETURNING support exists in real DynamoDB PartiQL to add), EXISTS(SELECT ...) statement for ExecuteTransaction (fixed -- was completely unimplemented, any EXISTS statement failed with ErrInvalidStatement; added as a transaction-only read-as-condition-check per the guide's documented EXISTS-is-the-mixing-exception rule, contributing no Responses[i].Item and failing the statement/cancelling the transaction when the inner SELECT matches nothing), ExecuteTransaction TransactionCanceledException with CancellationReasons (fixed -- a failing statement previously returned its raw underlying error directly with no CancellationReasons array at all; now wrapped with a full-length reasons array, 'None' for untried statements and the real code -- ConditionalCheckFailed or ValidationError -- at the failing index, matching TransactWriteItems' existing shape). Systemic fix, not tied to one rule: raw expr-package errors (parser syntax errors, evaluator errors like an undefined :value/#name placeholder) previously fell through classifyError's default branch to 500 InternalServerError for PutItem/UpdateItem/DeleteItem/TransactWriteItems' condition and update expressions -- now wrapped as ValidationException in EvaluateExpression/applyUpdate. Separately, Query/Scan's FilterExpression/KeyConditionExpression used ParsedCondition.Evaluate, which swallows ALL per-item evaluation errors as a silent non-match -- an undefined placeholder there previously returned zero items with no error rather than rejecting the request; added upfront checkUndefinedExpressionAttributeNames/Values (mirroring the existing checkUnused* pattern) at Put/Update/Delete/Query/Scan so undefined-placeholder is now always a 400 ValidationException, matching AWS's request-validation-time behavior. Three items left unmodeled by this pass were closed by the gopherstack-tjgbr follow-up immediately below. Tests: services/dynamodb/expr/{evaluator_test.go,parser_error_test.go,aws_spec_test.go} (table-driven, t.Parallel()), services/dynamodb/expr_audit_test.go (drives the real backend end-to-end through PutItem/UpdateItem/Query/Scan), services/dynamodb/execute_transaction_test.go (EXISTS pass/fail, CancellationReasons shape) -- every new test hand-verified against pre-fix code (see evaluator_test.go's superseded 'create intermediate map on SET' and DeleteAction subtests, which pinned the old wrong behavior and were rewritten, not just skipped)."}
  reserved_words_batch_mix_exists_followup: {status: fixed, note: "2026-09-11 (gopherstack-tjgbr, follow-up to gopherstack-hpzv's expr_partiql_behavioral_audit above): closed the three items that audit left unmodeled. (1) Reserved-word enforcement: DynamoDB rejects a bare (unescaped) reserved-word attribute name in an expression -- confirmed real runtime wording 'Invalid <Label>: Attribute name is a reserved keyword; reserved keyword: <WORD>' via https://github.com/aws/aws-sdk-php/issues/1233 (the developer guide's ReservedWords.html and Expressions.ExpressionAttributeNames.html document the underlying rule and the full 573-word list, fetched 2026-09-11, but not this verbatim ValidationException string). Added services/dynamodb/expr/reserved_words.go (the fetched 573-word set, sorted, cited) and reserved_words_check.go (CheckReservedWords walks the parsed AST, checking every non-#placeholder PathElement segment case-insensitively -- so a nested path like a.SIZE is rejected exactly like a bare SIZE, verified: DynamoDB requires an alias at whichever path level the reserved word appears, per the guide's own 'alias each element in the document path' nested-attribute guidance). Wired into all 5 expr entry points in expressions.go (EvaluateExpression/applyUpdate/projectItem/ParseProjector/ParseConditionStr), covering condition, filter, key-condition, update, and projection expressions alike (PartiQL WHERE/SET/REMOVE clauses route through the same functions, so this covers PartiQL too). Found and fixed a real false-positive this introduced: resolveProjection (projection.go) synthesizes a ProjectionExpression string by comma-joining the legacy AttributesToGet parameter's raw names -- AWS never expression-validates AttributesToGet (it is a plain name list, not parsed text), so a table with a reserved-word attribute like 'name' would wrongly reject a plain AttributesToGet=['name'] GetItem/BatchGetItem/Query/Scan. Fixed by having resolveProjection alias each AttributesToGet entry as a synthetic #atgN placeholder (mergeAttrNames merges these into the caller's ExpressionAttributeNames) instead of splicing the raw name into expression text. Existing tests that used a reserved word bare (status/total/data/counter/count/year/missing/name) were fixed to use a non-reserved name or, where testing AttributesToGet specifically, needed no change once the false positive above was fixed. (2) Batch/transaction read-write mixing: BatchExecuteStatement -- 'The entire batch must consist of either read statements or write statements, you cannot mix both in one batch' (verbatim, API_BatchExecuteStatement.html) -- enforced upfront in InMemoryDB.BatchExecuteStatement (backup_interface.go's new validateBatchStatementMix) before any statement runs, same as the pre-existing 25-statement cap. ExecuteTransaction -- 'The entire transaction must consist of either read statements or write statements. You can't mix both in one transaction. The EXISTS function is an exception' (verbatim, ql-reference.multiplestatements.transactions.html) -- enforced upfront in ExecuteTransaction (execute_transaction.go's new validateTransactStatementMix; EXISTS(...) statements are excluded from the read/write tally, matching the documented exception, and TestExecuteTransaction_ExistsWithWrite_StillSucceeds_RealClient confirms the pre-existing EXISTS+write pattern still works). Also verified and enforced the previously-noted BatchExecuteStatement SELECT restriction: 'Each read statement in a BatchExecuteStatement must specify an equality condition on all key attributes. This enforces that each SELECT statement in a batch returns at most a single item' (verbatim, API_BatchExecuteStatement.html) -- new validateBatchSelectIsFullyKeyed (partiql.go) rejects a batch SELECT whose WHERE clause doesn't cover every key attribute with an equality condition; a statement whose table/index can't be resolved is left for real execution to reject with its own accurate error, avoiding a fabricated validation message. (3) EXISTS(SELECT ...) standalone: verified via ql-functions.exists.html -- 'The EXISTS function can only be used in transactions' / 'This function can only be used in transactional operations' (both verbatim on that page) -- so it is NOT valid outside ExecuteTransaction. Rather than wiring the existing EXISTS implementation into standalone ExecuteStatement, added a case in the shared executeStatement dispatcher (partiql.go, used by both ExecuteStatement and BatchExecuteStatement -- ExecuteTransaction never reaches it for EXISTS, since executeTransactionStatement intercepts EXISTS first) that rejects it with that documented wording; own-wording used only for the batch/transaction-mixing messages, which the docs state as a rule but never show as a raised-exception string verbatim. Tests: services/dynamodb/expr/reserved_words_test.go (table-driven AST-walk unit tests for condition/update/projection, incl. nested-path and placeholder-escape cases), services/dynamodb/parity_followup_test.go (drives the real aws-sdk-go-v2 client against httptest for one case per item plus the AttributesToGet false-positive fix and the EXISTS-with-write positive case) -- every new rejection hand-verified to fail against pre-fix code (each was reachable and silently divergent before this pass, per the gaps this closes below)."}
gaps: []

    2026-08-14 (gopherstack-yvs8, follow-up pass, FIXED): KeyConditions,
    QueryFilter (Query) and ScanFilter (Scan) -- the remaining legacy
    parameters this issue named -- are now implemented, closing the "returns
    every item, caller believes it was filtered" failure mode for
    QueryFilter/ScanFilter and the "KeyConditions silently dropped" failure
    mode for Query. Two layers were wrong, same as every prior wire-drop in
    this family: (1) models.QueryInput/ScanInput didn't declare these fields
    at all, so json.Unmarshal dropped them before any backend code ran --
    fixed by adding models.LegacyCondition (mirrors types.Condition: just
    ComparisonOperator + AttributeValueList, confirmed against
    types/types.go:672-770, no Value/Exists shorthand unlike
    ExpectedAttributeValue) plus KeyConditions/QueryFilter/ConditionalOperator
    on models.QueryInput and ScanFilter/ConditionalOperator on
    models.ScanInput, wired through models/convert_ops.go's new
    toSDKLegacyConditions into the SDK struct's KeyConditions/QueryFilter/
    ScanFilter/ConditionalOperator fields (api_op_Query.go:98,284,316;
    api_op_Scan.go:95,248). (2) legacy_query_scan.go translates the now-arriving
    fields the same way legacy_conditions.go translates
    Expected/AttributeUpdates: QueryFilter/ScanFilter (combined per
    ConditionalOperator, default AND) become a FilterExpression fragment via
    translateLegacyFilterConditions, reusing renderComparison and the full
    12-operator mapping from legacy_conditions.go unchanged.

    KeyConditions -> KeyConditionExpression needed the reordering this issue
    flagged as the blocker: item_ops_query.go's
    filterCandidatesForKeyCondition/preParseQueryPKValue assume the first
    AND-clause of the expression is the partition-key equality condition, for
    their indexed-lookup fast path. A legacy KeyConditions map has no
    inherent order (Go maps don't), so translateKeyConditionsToKeyConditionExpression
    (legacy_query_scan.go) explicitly looks up the partition key and sort key
    by name against the resolved KeySchema (base table, or the named GSI/LSI
    via a new legacyKeySchemaForQuery, which takes its own short table.mu
    RLock -- this translation must run before snapshotTableForQuery's own
    lock cycle, which needs KeyConditionExpression already resolved to know
    what to snapshot) and always emits [partition-key clause, sort-key clause]
    in that order, regardless of the map's order. Tested with the sort key
    listed first in the Go map literal (TestQuery_LegacyKeyConditions/
    sort_key_listed_first_in_the_map...) -- the case that would silently
    break the existing fast path if reordering were skipped -- and it passes;
    hand-reverting either the wire-model fix or the translation/reordering
    logic reproduces the original bug (see below).

    Operator restrictions enforced: KeyConditions' partition-key entry must
    use EQ; its optional sort-key entry is restricted to
    EQ/LE/LT/GE/GT/BEGINS_WITH/BETWEEN (keyConditionsAllowedOps). This subset
    is documented in AWS's KeyConditions developer guide, which
    api_op_Query.go:281-284's KeyConditions field doc links to but does not
    inline -- disclosed in legacy_query_scan.go as our own transcription of
    that guide, not an SDK-cited fact, same honesty standard as the
    ConditionalOperator wording below. ConditionalOperator is associated with
    QueryFilter/ScanFilter only, not KeyConditions (KeyConditions is always
    ANDed) -- this does have a concrete citation: ConditionalOperator's own
    SDK doc comment says "Use FilterExpression instead"
    (api_op_Query.go:92-98, api_op_Scan.go:89-95), tying it to
    FilterExpression's legacy counterpart, not KeyConditionExpression's.

    Mutual exclusion enforced per parameter pair (KeyConditions vs
    KeyConditionExpression; QueryFilter/ConditionalOperator vs
    FilterExpression on Query; ScanFilter/ConditionalOperator vs
    FilterExpression on Scan) -- same disclosure as the Put/Update/Delete gap
    above: this is real DynamoDB behavior with no SDK-side validation to cite
    a line against, so the wording is ours.

    Tested driving the real aws-sdk-go-v2 client and asserting behaviour, not
    call success: a ScanFilter that excludes items returns fewer items than
    an unfiltered Scan (TestScan_LegacyScanFilter), a QueryFilter narrows a
    KeyConditions-matched set (TestQuery_LegacyQueryFilter), and a
    KeyConditions query with a sort-key BETWEEN/GT condition returns only the
    matching range, not the whole partition (TestQuery_LegacyKeyConditions) --
    legacy_query_scan_test.go. Hand-reverted both fix layers independently to
    confirm each is load-bearing: with models/types.go+convert_ops.go reverted
    to pre-fix (fields undeclared again), every filter/key-condition test
    failed with 4 items returned instead of 3 (or 2) -- the exact
    'ScanFilter/QueryFilter returns everything' and 'KeyConditions dropped'
    symptoms this issue was filed for. Restored byte-identical, then reverted
    item_ops_query.go/item_ops_scan.go's integration (translation layer)
    instead, wire layer left fixed: same failures reproduced (fields now
    reach the SDK struct but are never read). Restored byte-identical again;
    all gates green with both layers in place."
items_still_open: []
structural_gaps:
  - "ReplicaDescription.ReplicaInaccessibleDateTime / INACCESSIBLE_ENCRYPTION_CREDENTIALS (2026-10-07): set when a replica's customer-managed KMS key becomes unusable; the replica KMSMasterKeyId is stored and echoed but dynamodb holds no live KMS key-state wiring."
  - "BackupExpiryDateTime applies to SYSTEM backups only; the emulator creates none."
  - "DescribeContributorInsights FailureException: there is no insights processing to fail."
deferred:
  - expr/ lexer/parser/evaluator subpackage (has own aws_spec_test.go/evaluator_test.go) — not line-by-line re-audited this sweep; genuinely large surface, out of scope for this streams/transactions-focused follow-up pass. No known bugs, just not freshly field-diffed against the SDK this cycle.
  - PartiQL execution (partiql.go, ~37KB) — not re-audited this sweep, same reason as above.
leaks: {status: clean, note: TTL sweeper + stream trimming verified, ctx-cancel present. ShardIteratorStore's SetClock mutates the store's `now` field under s.mu (same lock Put/Get/Sweep already take), so the clock-injection seam introduces no new race — verified via `go test -race`.}
---

## Notes

**2026-10-09 realism pass:** key attribute types are checked against AttributeDefinitions (PutItem/BatchWrite put: `Type mismatch for key`, GSI/LSI keys: `Type mismatch for Index Key`, Get/Update/Delete: `The provided key element does not match the schema`); Query without KeyConditions/KeyConditionExpression is a ValidationException; attribute nesting over 32 levels is rejected; ListTables Limit messages follow the real wording and a negative Limit is rejected. Not modeled: an explicit ListTables `Limit: 0` (models.ListTablesInput.Limit is a plain int, so 0 reads as unset).

### 2026-10-07 WarmThroughput and remaining metrics

- WarmThroughput on CreateTable, UpdateTable and GSI create/update is stored (merged per unit on update) and echoed as TableDescription.WarmThroughput and GlobalSecondaryIndexDescription.WarmThroughput with Status ACTIVE; unset stays nil (no AWS defaults invented). A GSI WarmThroughput naming neither unit is a ValidationException (SDK doc: "must specify ReadUnitsPerSecond, WriteUnitsPerSecond, or both"). Proof: `TestRealClient_WarmThroughput`.
- BatchWriteItem and TransactWriteItems now emit GlobalSecondaryIndexName-dimensioned ConsumedWriteCapacityUnits (deletes use the removed item): `TestMetrics_IndexWriteCapacityForBatchAndTransact`. ExecuteStatement emits latency, ReturnedItemCount (SELECT) and error metrics: `TestMetrics_ExecuteStatement`. GetRecords emits ReturnedRecordsCount and ReturnedBytes under TableName+StreamLabel: `TestMetrics_StreamReturned`.

### 2026-10-01 on-demand ProvisionedThroughput

Create/Update/Delete/DescribeTable now return ProvisionedThroughput (and per-GSI) with RCU=WCU=NumberOfDecreasesToday=0 for PAY_PER_REQUEST (types.ProvisionedThroughputDescription: "0, because on-demand mode does not use provisioned throughput"); GSI create output honours the requested throughput. Proved by realclient_ondemand_throughput_test.go.

### 2026-10-01 items_still_open burn-down

Already fixed, entries removed: ReturnConsumedCapacity=INDEXES (TestConsumedCapacity_Indexes_TableDriven); legacy Expected/AttributeUpdates (legacy_conditional_params_test.go). Fixed with typed-client tests (table_wire_fields_test.go): CreateTable ResourcePolicy (20 KB cap per SDK doc), ProvisionedThroughputDescription LastIncrease/LastDecreaseDateTime and per-UTC-day NumberOfDecreasesToday (omitted when 0), RestoreTableFromBackup/ToPointInTime LocalSecondaryIndexOverride (subset by name), ReplicaDescription.ReplicaArn (table ARN with the replica region).

### 2026-09-24 TransactWriteItems prepare/commit split (gopherstack-wdapu)

Removed the O(table-size) `snapshotTables`/`rollbackTables` GSI/LSI clone-and-
undo path from TransactWriteItems (the 2026-09-19 perf-sweep note below said
this "stays" after a COW prototype regressed; this replaces it with a
different approach instead of COW). Every apply-phase failure mode was
provably movable to a pre-validation phase that runs before any table is
touched (item_ops_crud.go's `doUpdate` split into pure `computeUpdate` +
mutating `commitUpdate`; transact_ops.go gained `prepareTransactWrites`), so
the commit loop is now infallible by construction and never needs to roll
back. `ExecuteTransaction`'s own PartiQL snapshot/restore is untouched (still
genuinely needs it: that op's statement set is heterogeneous and can fail
mid-apply). Benchmarks (`perf_sweep_bench_test.go`, `-count=5`, benchstat):
a 10-item transaction against a 10,000-item/2-GSI table dropped from
1410us/1311KiB/1.72k-allocs to 206us/144KiB/1.58k-allocs per op (-85%/-89%/
-8%) and now costs the same as a 20-item table (previously 224us, a 6x gap).
Differential test: `transact_write_differential_test.go`, 200 seeds x 40
transactions, exported API only, reference-model-checked table/GSI/LSI state
and CancellationReasons after every transaction.

### 2026-09-20 autoscaling-dynamodb-kms-and-cloudwatch terraform sweep

DisableKinesisStreamingDestination removed the destination entirely instead
of marking it DISABLED. Real AWS keeps a disabled destination visible, and
Terraform's delete waiter polls for exactly this entry to reach DISABLED --
an empty list looked like NotFound and the waiter failed after 21 retries.
`KinesisDestinationEntry` gained a `Status` field (additive, persisted).

### 2026-09-19 perf sweep (gopherstack, pgoload-guided)

Removed a redundant double-unwrap in Scan/Query's sort-key extraction (behavior identical, golden-tested).
A secondary-index copy-on-write for TransactWriteItems/Query was prototyped, then reverted: it regresses under pgoload's low-cardinality GSI (`gsiBucketCount=6`); the full deep copy in `snapshotTables` stays.

### 2026-09-19 over-wide-response sweep (gopherstack)

All four flagged List ops (ListBackups/ListContributorInsights/ListExports/
ListImports) already match their real Summary type member-by-member; no code
change. See admin_lists row above for per-op file:line and why the two
absent optional members (BackupExpiryDateTime, IndexName) are structural,
not gaps.

- 2026-08-14 (gopherstack-rkmp): methodology for this audit was a mechanical
  struct-field diff, not another manual read-through: a small Go/AST program
  (not checked in) parsed every `*Input`/`*Output` struct from the pinned
  aws-sdk-go-v2/service/dynamodb@v1.63.1 (both the top-level api_op_*.go files
  and types/types.go) and every struct in services/dynamodb/models/types.go,
  normalized Go's `Id`/`Arn`/`Kms`/`Sse` vs `ID`/`ARN`/`KMS`/`SSE` naming
  variance, and reported SDK fields with no same-named counterpart in the
  matching gopherstack struct. This is exactly the "required response member
  never populated" bug class this pass was asked to hunt, made systematic
  instead of op-by-op. It over-reports (ResultMetadata is SDK-internal
  middleware state, not a wire field; a handful of hits were the Go-naming
  false positives the normalization pass didn't fully catch, e.g. TableId vs
  TableID before normalization was added) so every hit was hand-verified
  against the actual SDK serializer/type before being treated as a bug --
  three were real and fixed (AttributesToGet, IndexArn, BackupSizeBytes,
  see families above), two are real and flagged as feature work (see gaps),
  the rest are honest structural absences (see gaps) or SDK-internal noise.
  The diff also caught `SearchVectorsInput.SearchConditionExpression` as
  "declared but never read outside models/" -- checked against search_vectors.go
  and confirmed this is the ALREADY-documented SearchVectors gap below (the
  field is validated for wire-shape correctness but the success path that
  would consume it is never reached), not a new bug -- included here as a
  cross-check that the diff produces real signal rather than only false
  positives.
- 2026-08-13 (gopherstack-rkmp): two existing tests exercised the SDK-typed backend
  method directly (or patched the SDK struct after conversion) rather than going
  through the wire-format models.*Input -> ToSDK*Input path a real client's JSON
  body actually takes, which is exactly why they never caught the ReturnConsumedCapacity
  wire-drop bugs above: TestTransactWriteItems_ConsumedCapacity calls
  db.TransactWriteItems with a hand-built *sdk.TransactWriteItemsInput{ReturnConsumedCapacity: ...}
  (bypassing ToSDKTransactWriteItemsInput entirely), and TestQuery_ConsistentRead_ConsumedCapacity
  calls models.ToSDKQueryInput then manually overwrites
  sdkQuery.ReturnConsumedCapacity afterward (masking that ToSDKQueryInput itself
  never set it). Neither test was asserting anything false — they just couldn't see
  the gap they were standing next to. New tests (`*_SurvivesWireConversion`) added
  alongside each to close that blind spot; the old tests are left as-is since they
  still correctly cover the backend-level ConsumedCapacity math.
- BatchWriteItem rejects same-key Put+Delete / Put+Put / Delete+Delete in one call: "Provided list of item keys contains duplicates" (verified docs + boto3 history). A prior test asserted the opposite — corrected.
- Select=COUNT returns Count/ScannedCount only, Items omitted.
- Select=SPECIFIC_ATTRIBUTES requires a projection; ALL_PROJECTED_ATTRIBUTES invalid on bare table.
- 2026-07-11 re-audit: aws-sdk-go-v2/service/dynamodb bumped f459c9fa's v1.59.2 -> HEAD's v1.60.0 (e51c0de9); diffed api_op_*.go/types.go between the two module versions — zero surface change (v1.60.0's only changelog entry is "Add request serialization snapshot tests"), so no new-op audit was needed this cycle.
- 2026-07-11 re-audit: no real bugs found. All gates pass (build, vet, race tests, go fix -diff empty, golangci-lint 0 issues) with zero working-tree changes required.
- 2026-07-24 follow-up sweep: verified against dynamodbstreams@v1.35.0 (go.mod) that ShardFilter is the only new DescribeStreamInput field this backend hadn't wired up (types.ShardFilter{ShardId, Type}, only CHILD_SHARDS defined in ShardFilterType.Values()). services/dynamodbstreams (the sibling client-facing service that reads this backend's stream buffer) required no changes — it passes ShardFilter straight through the SDK input struct, which already carried the field; the gap was entirely on the dynamodb-backend side. `go build ./...` and `go test -race ./services/dynamodbstreams/...` both verified clean after the change.

## gopherstack-wlo1 (2026-08-22): CBOR request/response path had its own untyped dispatch errors, missed by c6554e9f8

`c6554e9f8` typed `Handler()`'s own dispatch errors (`writeDynamoDBDispatchError`)
but never touched `handleCBORRequest` (`cbor.go`), a separate hand-rolled path
branched into *before* `Handler()`'s own `httputils.ReadBody` call
(`if service.IsCBORRequest(c.Request()) { return h.handleCBORRequest(...) }`).
All three of its own failure branches (ReadBody failure, response
`json.Marshal` failure, `service.JSONToCBOR` encode failure) wrote a bare
`c.String(http.StatusInternalServerError, "internal server error")`.

DynamoDB is JSON-RPC 1.0 (`dynamodb@v1.63.1` `awsAwsjson10_` prefix), and its
error deserializer (`deserializers.go:86-121`,
`awsAwsjson10_deserializeOpErrorBatchExecuteStatement`) always JSON-decodes the
response body via `json.NewDecoder` regardless of the *request's* content
type -- there is no CBOR handling anywhere in the error path. So a real client
saw `smithy.GenericAPIError{Code:"UnknownError"}` for every one of these three
failures on the CBOR wire option, same shape as `c6554e9f8`'s finding on the
main dispatch path.

Fixed: all three sites now call the existing `writeDynamoDBDispatchError(c,
http.StatusInternalServerError, "InternalFailure", "internal server error")`
helper (handler.go), the same helper and code `c6554e9f8` already established
for this class on the JSON path.

Proof: `aws-sdk-go-v2/service/dynamodb` never sends
`application/x-amz-cbor-1.1` itself (that wire option is used by other
language SDKs), so `TestHandleCBORRequest_OversizedBodySurfacesInternalFailure`
(`handler_cbor_dispatch_malformed_test.go`) drives a real client's `PutItem`
through a Finalize-stage middleware that rewrites the Content-Type header to
CBOR post-signing, with an item attribute large enough to exceed
`httputils.MaxRequestBodyBytes`, forcing the ReadBody-failure branch.
Hand-reverted `cbor.go` to `git show HEAD`, confirmed the test fails with
`*json.SyntaxError: "invalid character 'i' looking for beginning of value"`,
restored the fix, `md5sum`-confirmed byte-identical.

The other two branches (response marshal/CBOR-encode failure) are fixed
defensively for consistency with the same helper but not independently
proven by a client -- `response` is backend-constructed and `json.Marshal`
essentially cannot fail on it.

## 2026-08-29: error-path sweep (failure-side wire shape) -- one live bug fixed, rest confirmed clean

Campaign-wide hunt for the class distinct from wrapper-key/nesting sweeps:
what a client sees when a request *fails* -- HTTP status, AWS error code, and
whether the operation actually models that code, checked against each op's
own `awsAwsjson10_deserializeOpError<Op>` switch in `deserializers.go`
(dynamodb@v1.63.1), not the shared `types/errors.go` list.

**Error path**: every backend method returns a Go error, either a typed
`*Error{Type, Message}` (errors.go's `New*Exception` constructors, `Type`
holding the full `com.amazonaws.dynamodb.v20120810#<Name>` shape) or a plain
`errors.New`. `Handler.classifyError` (handler.go) maps a typed `*Error` to
HTTP 500 only for `InternalServerError`, HTTP 400 for every other type --
confirmed correct against the SDK: DynamoDB's JSON-RPC (awsjson10) protocol
never varies HTTP status per exception type on the real service either; the
client determines the concrete exception type purely from the body's
`__type`/`X-Amzn-ErrorType`, so a uniform 400 for all client-fault codes is
not a bug.

**58 ops' declared code sets extracted and spot-checked** against the
sentinels each backend method actually raises (BatchGetItem/BatchWriteItem/
Get/Put/Update/DeleteItem/Query/Scan/Transact*/Execute*/Create*/Delete*/
Describe*/List*/Update* families). No wrong-code or wrong-status findings
this pass; `NewDuplicateItemException` (`ExecuteStatement`'s own switch
models `DuplicateItemException`) and the Backup/Export/Import/GlobalTable
`Not*Found` constructors all match their respective op's own declared set.

**One real bug found and fixed**: `TransactWriteItems`' `ClientRequestToken`
idempotency tracking (`transact_ops.go`'s `txnTokens`) recorded only an
expiry, no record of what request actually committed under a token. AWS
raises `IdempotentParameterMismatchException` (confirmed modeled on this
op's own `awsAwsjson10_deserializeOpErrorTransactWriteItems` switch,
`deserializers.go`) when a caller reuses a `ClientRequestToken` with a
*different* request; gopherstack instead treated any second call with a
matching token as a matching replay and returned a bare empty success --
even when `TransactItems` was entirely different. This is the "AWS models
an error, gopherstack returns a bare success" direction of the class.

Fixed: `txnTokens` now stores a `txnTokenRecord{expiry, hash}` (`store.go`),
where `hash` is a SHA-256 of the JSON-encoded `TransactItems`
(`hashTransactWriteItems`, `transact_ops.go`) -- JSON's built-in map-key
sorting makes this deterministic regardless of item ordering. A token reused
with a mismatched hash now returns the new
`NewIdempotentParameterMismatchException` (`errors.go`). `janitor.go`'s
sweep/eviction logic (`evictOldestTokens`, `scanExpiredTxnTokensRLocked`)
updated for the new value type; `txnTokens` is not part of `persistence.go`'s
snapshot (idempotency tokens are process-local and short-TTL by design), so
no snapshot/restore format changed.

`ExecuteTransaction` (PartiQL) also models `IdempotentParameterMismatchException`
but its `ClientRequestToken` wire field is parsed
(`handler_execute_transaction.go`) and then never passed to the backend at
all -- **disclosed, not fixed**: this op has zero idempotency-token
plumbing to extend (unlike `TransactWriteItems`, which already had a
commit/pending token store this pass could add a hash to), and building
that from scratch is a larger, separate change than this pass's scope.

Proof: `TestTransactWriteItems_ReusedTokenDifferentPayload_IdempotentParameterMismatch`
(`transact_ops_wire_test.go`) drives the real `aws-sdk-go-v2` client through
two `TransactWriteItems` calls sharing one `ClientRequestToken` but different
items, asserts `errors.As` against `*types.IdempotentParameterMismatchException`,
and asserts the mismatched item was never written. Confirmed failing
(bare success, no error) against the pre-fix code by reverting `store.go`/
`janitor.go`/`transact_ops.go`/`errors.go` and re-running.

Gates: `go build`, `go vet ./...` (repo-wide, per this session's
signature-change caveat -- clean except an unrelated concurrently-edited
`services/apigateway` package), `go test -race -count=1 ./services/dynamodb/...`
(pass), `golangci-lint run --fix ./services/dynamodb/...` (0 issues).

## 2026-08-29: discarded-error sweep -- malformed ProjectionExpression/FilterExpression silently ignored, not rejected

Campaign-wide hunt for the class where a client-visible failure is
discarded (`_`) instead of reaching its designated place in the response --
distinct from the wrong-error-code sweep above.

**Confirmed bug, 5 call sites, one root cause**: `ParseProjector`
(`expressions.go`, wraps `expr.Parser.ParseProjection`) and `ParseConditionStr`
(wraps `expr.Parser.ParseCondition`) both return a real parse error for a
syntactically malformed `ProjectionExpression`/`FilterExpression` (e.g. an
unclosed `[` or a dangling operator) -- proven with `TestParser_Projection`-style
direct calls returning `err != nil`. Every caller discarded that error with
`_`, so `ParseProjector` fell back to a `Projector{}` and `ParseConditionStr`'s
nil `*ParsedCondition` (both explicitly treat nil as "no-op": `Project`
returns the item unchanged, `Evaluate` returns `true`, i.e. "matches
everything"). Net effect: a malformed `ProjectionExpression` silently returns
the **full unprojected item** (over-exposing attributes the caller asked to
exclude) and a malformed `FilterExpression` silently returns **every item
unfiltered**, instead of the `ValidationException` real DynamoDB raises. This
is reachable through the real typed SDK client -- confirmed against
`validateOpGetItemInput`/`validateOpQueryInput`/`validateOpScanInput`/
`validateOpBatchGetItemInput` in the pinned SDK's `validators.go`, none of
which parse expression syntax client-side.

`services/dynamodb/expressions.go:95`'s `projectItem` comment --
`// Return full item if projection fails? Or error? Standard seems to be
quiet.` -- was the source of the bug, not a description of correct
behaviour: the operation already has a designated place for this failure
(`ValidationException`, used by this same op's own `validateProjectionParams`
for the sibling ProjectionExpression/AttributesToGet-both-set case).

Fixed call sites, all now returning `NewValidationException("Invalid
ProjectionExpression: "+err)` / `"Invalid FilterExpression: "+err)`:
- `GetItem` via `projectItem` (`item_ops_crud.go`)
- `Query` via `collectQueryPage` (`item_ops_query.go`) -- both Projection and
  Filter
- `Scan` via `doScan` (`item_ops_scan.go`) -- both Projection and Filter
- `BatchGetItem` via `batchGetTable` (`item_ops_batch.go`) -- Projection only
  (BatchGetItem has no FilterExpression)
- `TransactGetItems` via `transactGetResponseItem` (`transact_ops.go`) --
  Projection only

`KeyConditionExpression` (Query) was already correct -- checked separately
(`item_ops_query.go:221`) and already returns `ValidationException` on parse
failure; only the *Filter*/*Projection* expressions on these five call sites
discarded their errors.

**Reviewed, not a bug**: `CalculateItemSize`'s error return is dead code
(`validation.go:140-152` -- every path returns `nil`), so its ~15 discarded
call sites across dynamodb are legitimate. `models.ToSDKItem`'s error
(malformed internally-stored attribute value) is discarded at several
Query/Scan/BatchGetItem/TransactGetItem read paths (`item_ops_query.go:562`,
`item_ops_scan.go:167,187`, `item_ops_batch.go:292`, `transact_ops.go:551`)
but is unreachable in practice: every write path (`FromSDKItem`,
`ValidateItemSize`) guarantees the wire-format invariant `ToSDKItem` assumes,
so this can only fail on an internal invariant violation elsewhere, not on
attacker-controlled input -- inconsistent with `GetItem`'s own `ToSDKItem`
call (which does check the error) but not a confirmed reachable bug. All
other `_`-discards found in `services/dynamodb` (~50 in total, grep count)
are comma-ok type assertions, non-error second/third return values
(`getPKAndSK`, `applyAutoScalingSettingsLocked`,
`contributorInsightsStateRLocked`), or best-effort logging/cleanup
(`json.Marshal` for debug logs, `gz.Close()`).

Proof: new table cases in `query_test.go` (`Malformed FilterExpression`,
`Malformed ProjectionExpression`), `scan_test.go` (same two), `batch_test.go`
(`MalformedProjectionExpression`), `transact_ops_test.go`
(`MalformedProjectionExpression`), and `projection_test.go`
(`TestProjection_MalformedExpression_ReturnsError`) -- each drives
`db.<Op>` with a real `aws-sdk-go-v2` input struct containing a syntactically
invalid expression and asserts the decoded error's message contains
`ValidationException`. Confirmed failing (silent full/unfiltered result, no
error) against the pre-fix code before the fix landed.

Gates: `go build ./services/dynamodb/...`, `go vet ./...` (repo-wide, clean),
`go test -race -count=1 ./services/dynamodb/...` (pass),
`golangci-lint run --fix ./services/dynamodb/...` then plain
`golangci-lint run ./services/dynamodb/...` (0 issues both times).

## 2026-08-29 pagination-helper arithmetic sweep (wrapper-key-sweep campaign)

Audited every pagination helper for pure arithmetic (boundary correctness, exact division,
single-page, empty, cursor stability, stale-cursor behaviour): `findStartIndex` (`table_ops.go`
— `ListTables`) is correct and deletion-tolerant by construction (first-name-strictly-greater
search, so a since-deleted `ExclusiveStartTableName` still resumes correctly). `encode`/
`decodePartiQLNextToken` (`partiql.go`) are a plain encode/decode of the real
`LastEvaluatedKey`, not offset arithmetic — nothing to verify there beyond round-trip, which
holds. No bug found or fixed in either; both newly boundary-tested directly
(`pagination_arithmetic_internal_test.go`).

**Recorded, not fixed:** `paginateBackupSummaries` (`backup_ops.go` — `ListBackups`) resolves
`ExclusiveStartBackupArn` by exact ARN match and falls back to `start = 0` when the named
backup has since been deleted, restarting pagination from the beginning rather than resuming
past it — diverges from `findStartIndex`'s deletion-tolerant `>`-search pattern elsewhere in
this same package. Not changed: unlike the equivalent bug fixed in `services/dax`/`services/omics`
this pass, this list is sorted by a composite `(CreationDateTime, BackupArn)` key and the
cursor carries only the ARN half, so reconstructing the correct resume position for a deleted
ARN isn't a like-for-like `==` → `>=` swap — it would need the cursor to also encode the
creation time, which AWS's own `LastEvaluatedBackupArn` (a bare ARN string) leaves no room
for. AWS does not document `ListBackups`' behaviour for a stale `ExclusiveStartBackupArn`, so
the current behaviour is pinned by a test (`TestPaginateBackupSummaries_StaleCursorRestartsFromZero`)
rather than asserted correct, per this pass's instruction to record undefined behaviour instead
of inventing a rule for it. Worth a follow-up if the cursor's shape is ever revisited.

Gates: `go build ./services/dynamodb/...`, `go vet ./...` (repo-wide, clean),
`go test -race -count=1 ./services/dynamodb/...` (pass),
`golangci-lint run ./services/dynamodb/...` (0 issues).

## 2026-08-30 cross-call pagination-reproducibility audit (wrapper-key-sweep campaign)

Re-audited every `List`/`Query`/`Scan` op for the class this campaign's brief distinguishes
from the arithmetic sweep above: is the *complete sorted order* reproducible between two
calls with nothing changed in between (a `store.Table.All()`/map walk feeding a sort whose
key can tie drops or duplicates a record at a page boundary), not just whether the pagination
arithmetic/limit handling is correct. `ListTables` (`sort.Strings` on table names, globally
unique), `ListStreams` (sorted by stream ARN, unique per table), `ListImports`/`ListExports`
(sorted by ImportArn/ExportArn, unique), `ListGlobalTables`/`ListContributorInsights` (sorted
by table/global-table name, unique), and `ListBackups` (sorted by `(CreationDateTime,
BackupArn)`, ARN tiebreak already present — see the "Recorded, not fixed" entry above, which
is about a *different* class: cursor resumption after a deleted backup, not cross-call
ordering) all sort by a field that is the same table's own unique key, so no walk-order tie
is reachable regardless of `store.Table.All()`'s unspecified iteration order. `Query`/`Scan`
draw their candidate items from `table.Items` — a plain Go slice under `table.mu`, not a map
— so their traversal order is already stable across calls with no writes in between,
independent of any tie in the requested sort/index key (confirmed for the GSI/LSI case too,
where duplicate `(index PK, index SK)` pairs are legitimately possible in real DynamoDB: the
existing "base-PK fusion" `LastEvaluatedKey` handling, already proven correct per the
`query_scan` row above, sits on top of that same stable slice source). `ListTagsOfResource`
is correctly non-paginated by design (real op has no `MaxResults`/page-size member) and sorts
by the tag map's own key via `collections.SortedKeys`. No pagination-reproducibility bug
found in `services/dynamodb`; nothing changed. This confirms the brief's own note that this
service's one known-bad cursor (`ListBackups`' ARN-only `ExclusiveStartBackupArn`, unable to
reconstruct a deleted backup's `CreationDateTime` half) is a distinct, already-recorded,
deliberately-unfixed gap — not an instance of the cross-call reproducibility class audited
here.

## 2026-08-30 enumcheck typed-response-struct extension: one confirmed bug, five false positives

`cmd/enumcheck` was extended to see an enum value carried on a named response
struct's own composite literal (`SomeType{Field: value}` / `&SomeType{...}`),
not only a `map[string]any` entry — its previously documented blind spot.
Run against `services/dynamodb`, it surfaced 6 findings (all needs-review,
none confident); hand-checked against the pinned dynamodb@v1.63.1 SDK:

- **Confirmed bug, fixed**: `partiql.go`'s `partiqlValidationExceptionCode`
  (`handleBatchExecuteStatement`'s parameter-conversion-failure branch) emitted
  `BatchStatementError.Code = "ValidationException"`. The real
  `BatchStatementErrorCodeEnum` (types/enums.go) has no such member — the
  correct value is `"ValidationError"`. Fixed; covered by
  `TestBatchExecuteStatement_ParameterConversionFailure_ErrorCode`, which
  asserts against `types.BatchStatementErrorCodeEnumValidationError`, not a
  hardcoded string.
- **False positive** (`transact_ops.go:131`, `transact_validation.go:227`):
  `CancellationReason{Code: "None"}` — the real SDK types `CancellationReason.Code`
  as a plain `*string`, not an enum at all (confirmed in types/types.go).
- **False positive** (`global_tables.go:170`, `global_tables.go:541`,
  `replication.go:40`): `Table{Status: statusActive, ...}` — this repo's
  internal `Table` struct's `json:"Status"` tag exists for
  `persistence.go`'s snapshot serialization (save/restore to disk), not the
  AWS wire response; the real `TableDescription` response is built
  separately via `models.FromSDKTableDescription`, whose `TableStatus` field
  carries the correct wire key and value. The checker cannot distinguish a
  same-package tagged struct built for persistence from one built for the
  wire — a real, structural false-positive class this extension can produce,
  disclosed in `cmd/enumcheck`'s package doc.

## 2026-08-30 value-semantics pass (gopherstack-uox6): ListBackups TimeRangeLowerBound inclusivity bug

Targeted pass for gopherstack-uox6 ("a parameter that is read, applied, and
WRONG" -- shape checks are blind to this class). Read every `ComparisonOperator`
member (types/enums.go: EQ/NE/LE/LT/GE/GT/BETWEEN/NOT_NULL/NULL/CONTAINS/
NOT_CONTAINS/BEGINS_WITH/IN, 13 total) against `legacy_conditions.go`'s
`renderComparison` -- all 13 handled correctly (6 via `legacyBinarySymbols`,
3 via `legacyUnaryFuncs`, 4 via the switch), default case rejects an
unrecognized operator with `ValidationException` rather than silently
matching everything or nothing. `ConditionalOperator`'s default (unset) is
AND per `legacyConditionalJoiner`, matching AWS's documented default.
Confirmed Query's `FilterExpression` is applied strictly after
`KeyConditionExpression` resolves candidates (item_ops_query.go:634, inside
`collectQueryPage`, downstream of `filterCandidatesForKeyCondition`) and that
`ConsumedCapacity`/`ScannedCount` are computed from the key-condition-matched
candidate count (item_ops_query.go:93, before the filter runs), not reduced
by the filter -- matches AWS's documented "filter does not reduce consumed
read capacity". `Select`'s four documented values (ALL_ATTRIBUTES/
ALL_PROJECTED_ATTRIBUTES/SPECIFIC_ATTRIBUTES/COUNT) and their interaction
with index projection type and ProjectionExpression/AttributesToGet are all
enforced correctly in `validateSelectConstraints` (validation.go).

**Bug found and fixed**: `ListBackups`' `TimeRangeLowerBound` is documented
inclusive ("Only backups created after this time are listed. TimeRangeLowerBound
is inclusive.", api_op_ListBackups.go) but `collectBackupSummaries`
(backup_ops.go) excluded a backup created at *exactly* that boundary --
`!createdAt.After(lower)` continues (excludes) whenever `createdAt <= lower`,
which wrongly drops the equal-to-bound case. `TimeRangeUpperBound` (documented
exclusive) was already correct. Fixed to `createdAt.Before(lower)` (excludes
only strictly-earlier backups). `TestCollectBackupSummaries_TimeRangeBoundsInclusivity`
(backup_timerange_internal_test.go, whitebox package `dynamodb`) constructs a
backup with a zero-fractional-second `CreationDateTime` so an exact-boundary
comparison is meaningful, and drives `collectBackupSummaries` directly;
hand-verified to fail against unfixed code (0 backups returned for the
inclusive-boundary case, expected 1). No prior test exercised
TimeRangeLowerBound/TimeRangeUpperBound at all.

Also examined and confirmed correct, no bug: `ScanIndexForward` default
(true/ascending) at item_ops_query.go:102; `contains`/`begins_with` string
comparison is case-sensitive (Go's `strings.Contains`/`HasPrefix`, matching
real DynamoDB expression-function semantics -- no case-insensitive mode is
documented for these); parallel-Scan `applySegmentFilter`'s FNV-hash-mod-
TotalSegments partitioning (item_ops_scan.go) gives every item exactly one
owning segment, matching AWS's documented total-coverage guarantee;
`filterGlobalTables`'s RegionName membership filter (global_tables.go)
matches ListGlobalTablesInput's documented "results only include global
tables which have replicas in the selected region."

Coverage is a slice, stated as one: the legacy Query/Scan/PutItem/UpdateItem/
DeleteItem parameter-translation layer (already extensively fixed in prior
lze5/yvs8 passes) and the modern `expr` evaluator's comparison/function
semantics, checked deeply; GSI/LSI-specific filter interactions beyond
projection-type handling, PartiQL's `WHERE`-clause evaluator
(`filterEAVByExpression`, partiql.go), and streams' `appendMatchingRecords`
were not re-examined this pass.

## 2026-08-31 unnamed-in-PARITY sweep (gopherstack-6flj/21my continuation)

Targeted the six `List*`/`Describe*` operations whose names appeared
nowhere in this file before today: `DescribeContinuousBackups`,
`DescribeEndpoints`, `DescribeImport`, `DescribeKinesisStreamingDestination`,
`DescribeLimits`, `DescribeTimeToLive`. Confirmed protocol from the
deserializer directly: `dynamodb@v1.63.1` is `awsAwsjson10_` (JSON RPC 1.0),
not XML -- no case-folding, so a casing mismatch here is a hard decode
failure rather than a latent one. All six read against their own
deserializer/type in `deserializers.go`/`types/types.go`, per op and per
nested item type.

**Bug found and fixed**: `DescribeImport`/`ImportTable`'s
`ImportTableDescription.InputCompressionType` (real member, confirmed at
`types/types.go:2005` and deserializer case `"InputCompressionType"` in
`awsAwsjson10_deserializeDocumentImportTableDescription`) was tracked on the
backend the whole time -- `ImportTable` stores the caller's
`InputCompressionType` on `storedImport.InputCompression` (`store.go:114`)
-- but neither wire converter (`importDescriptionFromRecord`,
`import_export_s3.go`; `importDescriptionWireFromSDK`,
`handler_import.go`) ever read it back out. Every `DescribeImport`/
`ImportTable` response reported an empty compression type regardless of
what GZIP/NONE the import was created with. `ImportSummary` (the
`ListImports` item type) genuinely has no such member, so this was
Describe/ImportTable-only, not a sibling disagreement.
Test: `TestDescribeImport_InputCompressionType`
(`import_input_compression_test.go`), drives the real
`aws-sdk-go-v2/service/dynamodb` client through `ImportTable` then
`DescribeImport` and asserts `InputCompressionType == GZIP` on both
responses. Verified failing pre-fix (`actual: ""`).

**Recorded, not fixed** -- real per-SDK gaps with no ready backing state:
- `DescribeImport`/`ImportTable`'s `ImportTableDescription` is also missing
  `TableCreationParameters` (`*types.TableCreationParameters`,
  `types/types.go:3323`, optional -- not `This member is required`). The
  backend only stores the request's `TableCreationParameters` transiently
  to drive `CreateTable`; `storedImport` never retains the struct itself,
  so echoing it back would need either a new stored field or a
  reconstruction from the resulting `TableDescription`. Left unfixed this
  pass; a straightforward correct fix is to store `input.TableCreationParameters`
  directly on `storedImport` at `ImportTable` time (it is the caller's own
  request value, not synthesized) and thread it through both wire
  converters and the corresponding wire struct.
- `DescribeKinesisStreamingDestination`'s `KinesisDataStreamDestination` is
  missing `DestinationStatusDescription` (`*string`, confirmed real member
  and deserializer case at `deserializers.go` around
  `awsAwsjson10_deserializeDocumentKinesisDataStreamDestination`). Real but
  currently unobservable: this backend's `DestinationStatus` is hardcoded
  to `ACTIVE` (`kinesisDestinationsRLocked`, `kinesis_streaming.go`) and
  never models a FAILED/DISABLING transition, and AWS only populates this
  description field for non-nominal states -- so no legal input through
  this backend would ever produce a non-empty value.

**Clean at both layers, no bug**: `DescribeContinuousBackups` (uses the
real SDK types directly as the backend's return type --
`ContinuousBackupsDescription`/`PointInTimeRecoveryDescription` -- and a
dedicated wire converter, `continuousBackupsOutputFromSDK`, correctly
re-encodes the two `*time.Time` fields as Unix-epoch-seconds floats
matching the JSON protocol's wire format rather than encoding/json's
default RFC3339 string); `DescribeEndpoints` (`Endpoint.Address`/
`CachePeriodInMinutes`, both required members, both present);
`DescribeLimits` (four flat int64 quota fields, all present under their
real names); `DescribeTimeToLive` (`TimeToLiveDescription.AttributeName`/
`TimeToLiveStatus`, both present, wrapper key correct).

Every list in this batch's scope was already correctly member-wrapped
(`DescribeEndpoints`' `Endpoints` list; no other list-shaped ops in this
batch's six).

Gates: `go build ./services/iam/... ./services/dynamodb/...`, `go vet ./...`
(repo-wide, clean), `go test -race -count=1 ./services/dynamodb/...` (pass),
`golangci-lint run ./services/dynamodb/...` (0 issues). No `nolint`
directives in either file touched (`handler_import.go`,
`import_export_s3.go`).

## 2026-09-11 gopherstack-l3vv: legacy Global Tables v1 RCU write-through, plus a stale bd issue

gopherstack-l3vv was filed 2026-08-14 against `services/dynamodb`'s legacy Global Tables v1
`ReplicaSettingsDescription`/`ReplicaSettingsUpdate` support, with three parts: (a) model
`ReplicaGlobalSecondaryIndexSettings`/`ReplicaGlobalSecondaryIndexSettingsUpdate`, (b) fix the
RCU write-through divergence between `UpdateGlobalTableSettings` and
`DescribeGlobalTableSettings`, (c) disclose (not fabricate) the autoscaling-policy gap. Before
touching any code, re-read `global_tables.go`/`store.go` against the issue's own description
and found part (a) had **already been fully implemented and tested** by an undocumented later
pass (commit `fb80d66cd`, 2026-08-17, and the 2026-08-23 "manifest-harvest pass" recorded above
as the `global_table_settings_autoscaling` family) -- `StoredReplicaGSISettings`,
`StoredReplicaSettings.GSISettings`, `replicaGSISettingsRLocked`, and
`applyGSISettingsUpdates` all exist and are exercised by
`TestGlobalTableSettings_GSISettings`/`TestGlobalTableSettings_AutoScaling`
(`global_table_settings_wire_test.go`), both green before this session started. Same shape as
the sibling `gopherstack-miw` (elb) finding this session: real work landed, the bd issue was
simply never closed against it. Re-verified against the pinned SDK anyway
(`dynamodb@v1.67.0` `types/types.go:2891` `ReplicaGlobalSecondaryIndexSettingsUpdate` has only
`IndexName`/`ProvisionedReadCapacityUnits`/`ProvisionedReadCapacityAutoScalingSettingsUpdate` --
no write field -- while `types/types.go:2851` `...SettingsDescription` has both read and write;
the existing code models exactly that asymmetry, landmine comment already correct).

Part (b) was genuinely still open and is fixed this pass -- see the
`global_table_settings_rcu_writethrough` family entry above for the full writeup, lock-order
finding (this file has no established db.mu-then-table.mu nested order; the one place that
looked like precedent, `ensureReplicaTablesLocked`, mutates `*Table` fields under db.mu
WITHOUT table.mu at all, which is a bypass, not a safe order to imitate), and citations.

Part (c) is disclosed, not modeled -- see the new gaps entry above
(`AutoScalingRoleArn`/`ScalingPolicies`, dynamodb@v1.67.0 `types.go:314`).

Gates: `go build ./...` (whole module) clean; `go vet ./...` clean;
`go test -count=1 ./services/elb/... ./services/dynamodb/... ./pkgs/persistence/...` ok;
`go test -race -count=1 ./services/dynamodb/...` ok; `golangci-lint run ./services/elb/...
./services/dynamodb/...` 0 issues. No persisted field added (`pendingReplicaCapacityWrite` is
an unexported, transient, non-persisted struct); `pkgs/persistence` snapshot-inventory guard
passed unchanged, confirming no version bump was needed.

## 2026-09-12 (gopherstack-n3zi)

Added `realclient_tags_streaming_and_global_tables_test.go`, covering this service's last 9
typed-client-blind ops (DescribeEndpoints, DescribeGlobalTable,
DescribeKinesisStreamingDestination, DescribeLimits,
DisableKinesisStreamingDestination, SearchVectors, TagResource,
UntagResource, UpdateGlobalTable) -- typed coverage 49/58 -> 58/58 (0
uncovered). Zero real bugs found: tag CRUD, the Kinesis streaming
destination enable/describe/disable lifecycle, and global table
describe/update (adding a replica region) all decoded correctly through the
real client. `SearchVectors`' disclosed honest-gap behavior (this backend
doesn't model vector indexes, so it always returns a real
`ResourceNotFoundException` naming the requested index rather than
fabricating similarity scores) confirmed correct via `errors.As` against
the real typed `*types.ResourceNotFoundException`. Gates: `go build ./...`
(whole module), `go vet`, `go test -race -count=1`, `golangci-lint run
--new-from-rev=HEAD` (0 issues) all clean. No persisted struct fields
changed; no version bump.

## 2026-09-12 (reqfielddiff, gopherstack-xhu2t)

17 tier-1 findings triaged. 14 were FALSE POSITIVES: reqfielddiff can't see
`services/dynamodb/models/types.go`, the file where this service's wire
decode structs actually live (separate from the handler/backend files it
resolves) -- `RequestItems`, `ReturnItemCollectionMetrics`, `ReturnValues`,
`ScanIndexForward`, `ConsistentRead`, `BackupType`, `Limit`,
`ProjectionExpression` were all already declared there and already read by
the backend (item_ops_crud.go, item_ops_query.go, item_ops_scan.go,
backup_ops.go). 1 fixed: **UpdateTable.MultiRegionConsistency** was
genuinely undeclared anywhere -- added to `models.UpdateTableInput` and
`models.TableDescription`, threaded through `ToSDKUpdateTableInput` and
`FromSDKTableDescription`, stored on `Table.MultiRegionConsistency`, applied
in `applyMultiRegionConsistency` (table_ops.go) when a Global Tables v2
promotion happens via `ReplicaUpdates` (explicit value wins; defaults to
EVENTUAL per SDK docs when omitted on first promotion), and echoed back on
both the `UpdateTable` response (`buildUpdateTableOutput`) and `DescribeTable`
(`buildTableDescription`). Proved via
`realclient_multi_region_consistency_test.go` driving the real typed client: explicit
STRONG survives, omitted defaults to EVENTUAL only when paired with a Create
replica action, and a plain (non-global) table leaves the field empty. 2
recorded (one items_still_open entry, both fields): RestoreTableFromBackup's
and RestoreTableToPointInTime's VectorIndexOverride are the same disclosed
vector-index gap as SearchVectors above -- see items_still_open. Tool
blind spot re-confirmed (gopherstack-99nj-class): reqfielddiff's tier-1
count for this service did not move after the MultiRegionConsistency fix
landed, for the same models/types.go-blind-spot reason as the 14 false
positives above -- confirmed correct by hand and by
`realclient_multi_region_consistency_test.go` against the real typed client.

Gates: `go build ./...` (whole module), `go vet ./...`, `go test -race
-count=1 ./services/dynamodb/... ./pkgs/persistence/...`, `golangci-lint run
--new-from-rev=HEAD ./services/dynamodb/...` all clean. No persisted field
removed/retyped (MultiRegionConsistency is a new `omitempty` string field on
an existing exported struct); `pkgs/persistence` snapshot-inventory guard
unaffected, no version bump.

## 2026-10-04: in-process metric inventory (gopherstack-4m1qr)

Emits AWS/DynamoDB (docs.aws.amazon.com/amazondynamodb/latest/developerguide/metrics-dimensions.html): ConsumedRead/WriteCapacityUnits (TableName, emitted at every capacity-charging site including on-demand tables), SuccessfulRequestLatency (TableName+Operation), ReturnedItemCount (Query/Scan), ThrottledRequests (TableName+Operation), ConditionalCheckFailedRequests (TableName) and UserErrors (account-level, no dimensions). Items fold per series per second into statistic sets; metrics are off until wired. Verified by internal/app/service_metrics_test.go (typed SDK, ListMetrics + GetMetricStatistics).

## 2026-10-04 (gopherstack-bn4vx, iterator region)

`ShardIteratorEntry.Region` carries the stream's region so GetRecords resolves non-home tables without a request region; see services/dynamodbstreams/PARITY.md.

## 2026-10-10 lifecycle dwell knob

`DYNAMODB_CREATE_DELAY` falls back to `--lifecycle-delay` when unset (default `0s`). Proof: root `TestLifecycleDelayWiring/dynamodb`.

## 2026-10-10 realism pass: disabled streams stay readable

Disabling a stream (UpdateTable `StreamEnabled=false` or `DisableStream`) now moves it to `Table.RetiredStreams` instead of dropping it: it stays in `ListStreams`/`DescribeStream` as DISABLING then DISABLED (`SetStreamDisablingDelay`, default 0) with every shard closed (`EndingSequenceNumber` set), and `GetShardIterator`/`GetRecords` read its records until the janitor drops it after 24h. Re-enabling creates a new ARN and label (never reuses a retired one). Iterators now carry their stream ARN, so an iterator taken before disabling keeps reading the old generation. UpdateTable disable also resets the live record ring and sequence (it left them behind before). Persisted via an additive `Table.RetiredStreams` field (no version bump). Tests: `TestRetiredStream_*` (streams_retired_internal_test.go). Not modeled: retention of a deleted table's stream.

## 2026-10-11 deep realism pass

PartiQL (regex-driven) rejected common real-world statements. Fixed in `partiql_literals.go`:

- Bare table/index names (`FROM Orders`, `Orders.gsi`); `IN [..]` lists; numeric, TRUE/FALSE and NULL literals in WHERE/SET (`WHERE sk = 1`, `v > 5`, `SET v = v + 1`); `<<set>>`, `[list]` and `{map}` literals in VALUE and SET; `set_add`/`set_delete`; repeated `SET` clauses.
- UPDATE/DELETE accept extra non-key WHERE conditions as a condition expression; UPDATE of a missing item is ConditionalCheckFailedException; `RETURNING ALL|MODIFIED OLD|NEW *` returns the item.
- Attribute names that DynamoDB expressions reserve (`name`, `status`, ...) and double-quoted names are aliased, since PartiQL has no such restriction.
- BatchExecuteStatement per-statement errors use the closed `BatchStatementErrorCodeEnum` (ResourceNotFound, ConditionalCheckFailed, DuplicateItem, ValidationError, ...) instead of the invented `StatementError`.

Proof: `TestPartiQLDialect`, `TestBatchExecuteStatementErrorCodes`. Probed and found correct: transactions with cancellation reasons and `ALL_OLD` items, conditional updates, streams GetRecords/iterators, TTL, billing-mode switches, GSI create/delete.

## 2026-10-30 Transaction conflicts

Source: Developer Guide "Transaction conflict handling in DynamoDB" and "Isolation levels for DynamoDB transactions" (transaction-apis.html), plus the TransactWriteItems/TransactGetItems/PutItem/UpdateItem/DeleteItem/BatchWriteItem/ExecuteTransaction API references.

Design: `txn_inflight.go` keeps an in-flight registry (item -> writing transaction; TransactGetItems is checked but never registered) guarded by the backend's single `db.mu`. A transaction registers its items atomically (check-then-mark under one `db.mu` hold) after request validation and idempotency-token handling, stays registered through its prepare/commit (which still run under the per-table locks, so commits stay atomic and isolated), and clears on return. Single-item ops check the registry before taking table locks (no db.mu inside table.mu). No delay and no randomness: conflicts occur only when requests truly overlap. With nothing in flight and no chaos rule, the check is two atomic loads.

| Documented conflict | Outcome here |
| --- | --- |
| PutItem/UpdateItem/DeleteItem (and ExecuteStatement writes) on an item in an in-flight TransactWriteItems | 400 TransactionConflictException "Transaction is ongoing for the item" |
| TransactWriteItems item in another in-flight TransactWriteItems | TransactionCanceledException, CancellationReasons Code=TransactionConflict at the conflicting entries, None elsewhere; message ends in the bracketed code list |
| TransactGetItems item in an in-flight TransactWriteItems | TransactionCanceledException, TransactionConflict |
| BatchWriteItem write on an item in an in-flight TransactWriteItems | docs are silent on the outcome (see below); returned in UnprocessedItems, rest of the batch written (inferred, see items_still_open) |
| TransactWriteItems overlapping an in-flight TransactGetItems | no conflict: not in the documented list; serializable ordering only (TransactGetItems is not registered in flight) |
| GetItem | never blocked; reads committed state |
| ExecuteTransaction | same as TransactWriteItems: reason TransactionConflict at the failing statement |
| Reused ClientRequestToken while the first call is running | TransactionInProgressException (retried by the SDK as a throttle code) |
| CloudWatch TransactionConflict (TableName) | +1 per failed item-level request |

Doc evidence (fetched 2026-10-30), developer guide transaction-apis.html#transaction-conflict-handling: "An item within a `TransactWriteItems` request is part of another ongoing `TransactWriteItems` request." and "An item within a `TransactGetItems` request is part of an ongoing `TransactWriteItems`, `BatchWriteItem`, `PutItem`, `UpdateItem`, or `DeleteItem` request." No scenario has a TransactWriteItems conflicting with an ongoing TransactGetItems; API_TransactWriteItems lists only "There is an ongoing `TransactWriteItems` operation that conflicts with a concurrent `TransactWriteItems` request" as a conflict cancellation, and API_TransactGetItems says "There is an ongoing `TransactGetItems` operation that conflicts with a concurrent `PutItem`, `UpdateItem`, `DeleteItem` or `TransactWriteItems` request" (the TGI is the one canceled). Isolation section: "There is serializable isolation ... Between a `TransactWriteItems` operation and a `TransactGetItems` operation." BatchWriteItem: "Although there is serializable isolation between transactional operations, and each individual standard write in a `BatchWriteItem` operation, there is no serializable isolation between the transaction and the `BatchWriteItem` operation as a unit."; the summary table marks BatchWriteItem "NOT Serializable". API_BatchWriteItem lists no TransactionConflictException and documents UnprocessedItems only for "provisioned throughput is exceeded or an internal processing failure". So the BatchWriteItem outcome against an in-flight TransactWriteItems is undocumented; per-item UnprocessedItems is the only reading compatible with its error list. URLs: https://docs.aws.amazon.com/amazondynamodb/latest/developerguide/transaction-apis.html , https://docs.aws.amazon.com/amazondynamodb/latest/APIReference/API_TransactWriteItems.html , .../API_TransactGetItems.html , .../API_BatchWriteItem.html .

SDK retry: `TransactionConflictException` and `TransactionCanceledException` are not in the SDK's retryable set (docs: "AWS SDKs do not retry the request"); `TransactionInProgressException` is. Proof: `TestTransactionConflict_SDKRetryBehaviour`.

Chaos: rule `{"effect":"dynamodb:transaction-conflict","operation":"PutItem","target":{"table":"orders","key":{"pk":"a"}},"probability":1,"holdOps":2,"holdMs":500}` on `POST /_gopherstack/chaos/faults` makes matching items behave as held by a phantom in-flight TransactWriteItems. `holdOps`/`holdMs` keep the item held for N further operations / N ms after the first forced conflict. Effect rules are never HTTP faults (`FaultStore.Match` skips them).

Tests: `txn_conflict_test.go` drives the real SDK client; `db.txnHook` (unexported field, in-package) parks a transaction mid-flight on channels, so overlap is deterministic with no sleeps. Persistence: in-flight state is transient and deliberately not in `backendSnapshot`.

## 2026-10-31 Exact Number semantics (gopherstack-akt8j)

N values were compared and computed as float64, so 38-digit values differing in the
last digits compared equal. They now use `pkgs/dynamonum` (normalised decimal: up to
38 significant digits, exact compare, big.Int add/sub with an int64 fast path).

- Documented (HowItWorks.NamingRulesDataTypes): 38 digits, range 1E-130..9.9999999999999999999999999999999999999E+125,
  "leading and trailing zeroes are trimmed", exceeding precision is an exception.
- Fixed sites: expression comparisons/BETWEEN/IN (evaluator and compiled), KeyConditionExpression,
  Query/Scan sort-key order and LastEvaluatedKey continuation, SET `+`/`-` and ADD arithmetic,
  NS de-dup/ADD/DELETE/contains, M/L nested N equality. N and NS values are canonicalised at
  request decode ("1.0" -> "1", "1E+3" -> "1000", "-0" -> "0"), so key strings match too.
- Errors (ValidationException) for >38 digits, overflow, underflow use the wording
  "Attempting to store more than 38 significant digits in a Number",
  "Number overflow. Attempting to store a number with magnitude larger than supported range",
  "Number underflow. Attempting to store a number with magnitude smaller than supported range".
  These strings are from memory of real DynamoDB/DynamoDB Local; not in the public docs (unverified verbatim).
- Unverified: whether real DynamoDB rounds rather than rejects an arithmetic result needing >38 digits;
  output is always plain decimal (never exponent form). "007"-style leading zeros are still rejected
  (existing behaviour).
- Not changed: PartiQL literal paths still pre-validate via ParseFloat.
- Tests: number_precision_sdk_test.go, expr/number_precision_test.go, pkgs/dynamonum.

## Primary-source checks (2026-11-13)
- dynamodb: HowItWorks.NamingRulesDataTypes.html confirms 38 digits of precision with an exception beyond it, the 1E-130 to 9.9999999999999999999999999999999999999E+125 range, and trimmed leading and trailing zeroes.

## Emulator choices where the vendor is silent

- Transaction conflicts: a plain PutItem/UpdateItem/DeleteItem/BatchWriteItem is atomic under the table lock and never registered in flight, so a TransactGetItems overlapping one conflicts only through the dynamodb:transaction-conflict chaos effect; ExecuteTransaction registers each statement's item as it runs and its SELECT-only form is not conflict-checked; BatchWriteItem reports conflicting writes as UnprocessedItems because its API reference lists no TransactionConflictException.
- Vector indexes: VectorCapacity (VectorSearchRequestBytes/VectorWriteRequestBytes) and the per-write VectorIndexes capacity members are not emitted; the pinned SDK doc strings give no byte-accounting formula (re-checked 2026-10-07).
- Number precision: N values compare, sort and compute exactly (pkgs/dynamonum). Not published (HowItWorks.NamingRulesDataTypes.html, Programming.Errors.html): the ValidationException texts for >38 significant digits, overflow and underflow; whether an arithmetic result needing >38 digits is rejected (as here) or rounded; that output is always plain decimal. PartiQL literals pre-validate with strconv.ParseFloat.

- Bulk operations (StartBulkPutItems/DescribeBulkOperation/CancelBulkOperation/ListBulkOperations): the in-process S3 accessor feeds DYNAMODB_JSON objects (NONE/GZIP/ZSTD) into PutItem. Start returns IN_PROGRESS and the work runs when the operation is next observed (Describe/List) or settles as CANCELLED if cancelled first, so the lifecycle is deterministic with no background goroutine. Outcomes: COMPLETED, COMPLETED_WITH_ERRORS (rejected items; ERROR output writes `AWSDynamoDB/bulk-operation/<id>/errors.json` under the output prefix), FAILED (ION input, unreadable/garbled input, no S3 backend, output write error), CANCELLED. CONDITION_CHECK_FAILURE output never triggers because bulk puts carry no conditions. Choices the SDK leaves silent: ARN `bulk-operation/<uuid>`, TotalInputBytes equals the processed bytes once finished, usage reports table bytes only (no per-index split), MaxWriteRequestUnits and PerformanceTier are stored and echoed but do not throttle, cancelling a finished operation is a ValidationException, ClientToken reuse with identical parameters within 8 hours returns the same operation.
