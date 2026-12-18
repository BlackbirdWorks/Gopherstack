---
service: lambda
sdk_module: aws-sdk-go-v2/service/lambda@v1.120.1
last_audit_commit: 51ea2ace0
last_audit_date: 2026-10-07
overall: A   # 2026-09-26: Invoke's durable-execution wiring closed the last two items_still_open entries; all gates green
protocol: REST-JSON
families:
  resource_policy: {status: ok, note: "PROVEN — RemovePermission StatementId from URI path, Qualifier scoping, EventSourceToken/PrincipalOrgID. This sweep closed the AddPermission deferred item: FunctionUrlAuthType/InvokedViaFunctionUrl are now accepted and rendered as IAM Condition entries (StringEquals lambda:FunctionUrlAuthType, Bool lambda:InvokedViaFunctionUrl — verified against real AWS docs/terraform-provider-aws issue #44829), and RevisionId optimistic concurrency is enforced on AddPermission/RemovePermission/GetPolicy (was hardcoded RevisionId:\"1\" — now a real content-hash of the statement-ID set, changing on every mutation, stable otherwise). Same RevisionId + duplicate-StatementId (ResourceConflictException) treatment extended to AddLayerVersionPermission/RemoveLayerVersionPermission/GetLayerVersionPolicy (layers.go), which had the identical hardcoded-\"1\" bug and silently overwrote a duplicate StatementId instead of rejecting it."}
  resource_based_policy_family: {status: ok, note: "NEW this sweep: Get/Put/DeleteResourcePolicy implemented (were notImplemented), REST-JSON1 at /2026-07-09/resource-policy/{ResourceArn} (a distinct control-plane root, not under /functions), verified against lambda@v1.107.0 api_op_{Get,Put,Delete}ResourcePolicy.go/serializers.go/deserializers.go. These read/write the SAME underlying policy document AddPermission/GetPolicy/RemovePermission already manage (PutResourcePolicy's own doc: replaces any existing policy, overwriting AddPermission-created statements) -- unified via effectivePolicyLocked (resource_policy.go), which GetPolicy now also calls instead of duplicating statement-rendering logic. PutResourcePolicy/DeleteResourcePolicy enforce RevisionId optimistic concurrency (PreconditionFailedException on mismatch, uuid-based revision on each Put, matching the declared error set); qualifier existence is checked on Put. Persisted additively via a new backendSnapshot.ResourcePolicyOverrides field (no version bump). Proven via TestResourcePolicy_RealSDKClient/TestResourcePolicy_ReplacesAddPermissionStatements (resource_policy_real_client_test.go) plus resource_policy_test.go and 3 new sdkRouteCases entries in handler_paths_sdk_diff_test.go."}
  event_source_mappings: {status: ok, note: unchanged since c3b5d46a; ARN parsing, pollers PROVEN — backoff, FilterCriteria, BisectBatchOnFunctionError, ReportBatchItemFailures, MaxRecordAge. Storage backing (b.eventSourceMappings) converted map->store.Table (ce30166a); re-verified — CreateEventSourceMapping/Get/List/Delete/Update and janitor.sweepESMs all correctly ported}
  datalayer_refactor: {status: ok, note: "ce30166a converted functions/functionURLConfigs/eventSourceMappings/aliases/permissions/codeSigningConfigs/capacityProviders/provisionedConcurrencies from raw maps to pkgs/store Table/Index (store_setup.go, new file). Re-verified every call site in backend.go, janitor.go, async_destinations.go, export_test.go: key derivation (functionURLConfigsKeyFn/aliasKeyFn/permissionKeyFn/provisionedConcurrencyKeyFn all pure + stable), index-returned-slice aliasing (ListAliases/GetPolicy copy into a fresh slice before returning, never leak the Index-owned backing slice), delete cascades (deleteAliasesForFunctionLocked/deletePermissionsForFunctionLocked/deleteProvisionedConcurrenciesForFunctionLocked). No behavior change found — mechanical, correct conversion. codeSigningConfigs/capacityProviders/provisionedConcurrencies correctly kept on b.ephemeralRegistry (not b.registry) preserving their pre-refactor not-persisted status; permissions correctly kept off both registries with a DTO round-trip (permissionSnapshot) since FunctionName/Qualifier are json:\"-\" on the live struct"}
  persistence:      {status: ok, note: "ce30166a added lambdaSnapshotVersion=1 gate (mirrors sqs/ec2 pilot) — an incompatible/absent Version discards to empty rather than partially decoding. Same known systemic trait as sqs/ec2: on a version-mismatch Restore, only b.registry + b.permissions are reset; raw non-Table fields (versions/layers/eventInvokeConfigs/layerPolicies/functionConcurrencies/accountID/region) are left as-is. Not a lambda-specific regression — identical to services/sqs and services/ec2's Restore; Restore only ever runs once against a freshly-constructed backend in practice. Not flagging as a new bug; tracked here for awareness only. Note: PublishVersion's new RevisionId precondition check deliberately reuses fn.RevisionID (already persisted as part of FunctionConfiguration) rather than adding new persisted state, so this is unaffected."}
  runtime_lifecycle: {status: ok, note: unchanged since c3b5d46a; PROVEN — LRU eviction, async cleanup semaphore, container stop/remove, port release, dir cleanup. Real Docker exec}
  function_crud_versions_aliases_layers_concurrency_urls_tags: {status: ok, note: "Field-diffed this sweep (was 'skimmed, not exhaustively re-verified'). Real bug found + fixed: FunctionEventInvokeConfig.LastModified was a time.Time (ISO8601-string wire shape) but the real deserializer (PutFunctionEventInvokeConfig/GetFunctionEventInvokeConfig 'LastModified' case in deserializers.go) parses a json.Number — unlike FunctionConfiguration.LastModified, which IS an ISO8601 string. Fixed to float64 via pkgs/awstime.Epoch, matching the exact bug class documented in parity-principles.md. Also found + fixed a latent double-write bug in handleUpdateFunctionCode/handleUpdateFunctionConfiguration: applyFunctionCodeUpdate returned h.writeError(...)'s own return value as its error signal, but c.JSON (and so writeError) returns nil on ANY successful write — including a written error response — so the `!= nil` check could never detect a validation failure and would silently fall through to a second, conflicting 200 write. Converted to the bool-return convention (see checkRevisionID's doc comment in handler.go). RevisionId optimistic concurrency (previously only on AddPermission) extended to UpdateFunctionConfiguration/UpdateFunctionCode (checked against fn.RevisionID before mutating), UpdateAlias (against alias.RevisionID), and PublishVersion (new PublishVersionWithRevision atomic backend method — kept the existing 2-arg PublishVersion signature untouched since it has ~20 call sites across tests + a CFN caller; the revision check and the publish happen under one lock acquisition via a shared internal publishVersion(name, description, revisionID) to avoid a check-then-act race). Other families (function URL configs, tags, reserved/provisioned concurrency, code signing) spot-checked against the SDK's Output shapes/timestamp wire formats — no further gaps found; CreateFunctionUrlConfig/GetFunctionUrlConfig's CreationTime/LastModifiedTime and ProvisionedConcurrencyConfig.LastModified are correctly ISO8601 strings (verified against deserializers.go), not epoch numbers. Re-checked this pass (wrapper-key sweep) against the sfn TagResource map/array bug class: lambda's own TagResourceInput/UntagResourceInput/ListTagsOutput all genuinely take Tags as map[string]string (api_op_TagResource.go:44, serializers.go:6822-6834) -- unlike sfn, a map here is correct and needed no change; confirmed via a real-client round-trip test (tag_resource_sdk_test.go)."}
  durable_execution: {status: ok, note: "CLOSED (was gap) — dedicated rewrite of durable_execution.go/handler_durable_execution.go, field-diffed against api_op_GetDurableExecution.go, api_op_GetDurableExecutionHistory.go, api_op_GetDurableExecutionState.go, api_op_ListDurableExecutionsByFunction.go, api_op_StopDurableExecution.go, api_op_CheckpointDurableExecution.go, api_op_SendDurableExecutionCallback{Success,Failure,Heartbeat}.go and their types.go/serializers.go/deserializers.go on the installed aws-sdk-go-v2/service/lambda@v1.101.2 module (unchanged for these ops/types between v1.97.0 and v1.101.2). All 9 ops confirmed present in the SDK (not a gopherstack-invented family). Fixed: (1) GetDurableExecutionOutput splits DurableExecutionArn/DurableExecutionName (was one merged ExecutionArn), uses Unix-epoch StartTimestamp/EndTimestamp (was ISO8601 StartTime/StopTime), and adds the previously-entirely-absent DurableConfig echo, Error, ExecutionDataIncluded (honors ?IncludeExecutionData=, default true), InputPayload, Result, TraceHeader, Version; (2) DurableExecutionStatus gained TIMED_OUT; (3) GetDurableExecutionHistory's Events use real types.Event field names/types (EventId/epoch EventTimestamp/EventType/Id/Name/ParentId/SubType + the 5 Execution*Details subtypes this emulator's checkpoint-driven state machine can produce), honors IncludeExecutionData (redacts payload/result/error sub-fields via fresh copies, never mutating the stored event) and ReverseOrder, paginates via Marker/MaxItems (pkgs/page) — previously emitted one invented 'Checkpoint' EventType (not a real enum value) with no pagination; (4) GetDurableExecutionState returns real types.Operation-shaped Operations (Id/Type/Status/StartTimestamp/EndTimestamp/Name/ParentId/SubType) tracked through a new CheckpointDurableExecution Updates state machine (Action START/SUCCEED/FAIL/CANCEL/RETRY on STEP/WAIT/CALLBACK/CONTEXT/CHAINED_INVOKE operations, each mapped to its real EventType via a verified (Type,Action)->EventType table) — CheckpointDurableExecutionInput/Output were previously dead types (handler read an untyped map and discarded it; GetDurableExecutionState always echoed only raw StateData with no Operations). Also found (via the required field-diff) and fixed two real ROUTING bugs beyond the named field-shape gap: StopDurableExecution was wired as DELETE on the bare execution path returning the full execution object — real wire is POST .../stop returning {StopTimestamp} (epoch), and an unknown-ARN Stop silently 200'd 'idempotent' — now 404 ResourceNotFoundException matching Get/GetState; ListDurableExecutionsByFunction was wired at GET /2025-12-01/durable-executions?FunctionArn= — the real op is GET /2025-12-01/functions/{FunctionName}/durable-executions, a completely different path family, now correctly routed with DurableExecutionName/Statuses/StartedAfter/StartedBefore/ReverseOrder/Marker/MaxItems all wired. Also fixed: SendDurableExecutionCallback{Success,Failure,Heartbeat} were routed under the durable-executions ARN prefix with suffixes /callback/success|failure|heartbeat — the real wire is a wholly separate resource, POST /2025-12-01/durable-execution-callbacks/{CallbackId}/{succeed|fail|heartbeat} (note succeed/fail, NOT success/failure) keyed by CallbackId alone; now correctly routed, resolved via a callbackOwner index populated when a checkpoint Update starts a CALLBACK operation, and 404s on an unknown CallbackId (previously silently 200'd regardless). Locking hardened as part of the rewrite: durableExecutionStore's raw sync.RWMutex replaced with lockmetrics.RWMutex (pkgs-catalog.md's 'one coarse instrumented mutex per invariant' rule — this file was the one remaining raw-mutex holdout in the package), and every read method now builds its complete wire response — deep-copying any *DurableOperation it returns — while still holding the lock, rather than handing the handler a live internal pointer to read unsynchronized (previously a genuine, if not test-triggered, data race between a concurrent Get and Checkpoint/Stop on the same execution). gopherstack has no StartDurableExecution entry point (correctly — neither does the real API; AWS starts an execution implicitly on Invoke); CheckpointDurableExecution called directly against an unknown ARN still auto-creates a bare execution record with empty FunctionArn/DurableConfig/InputPayload/Version, unchanged (a client-opaque ARN carries no function identity to assign). 2026-09-26 pass CLOSED the items_still_open Invoke gap: handleInvoke (handler_invocation.go) now reads the X-Amz-Durable-Execution-Name request header (serializers.go:4016-4017, awsRestjson1_serializeOpHttpBindingsInvokeInput) and, when the resolved function/version/alias has DurableConfig set, starts or reuses a DurableExecution via the new durableExecutionStore.startOrReuseExecution, assigning real FunctionArn (qualified with the RESOLVED version, e.g. "...:function:f:2") and Version, and returns the new DurableExecutionArn via the X-Amz-Durable-Execution-Arn response header (deserializers.go:9167-9169, awsRestjson1_deserializeOpHttpBindingsInvokeOutput). The synthesized DurableExecutionArn itself is the invoked (as-called, unresolved) qualified function ARN plus "/durable-execution/<uuid>/<uuid>", matching a real EventBridge "Durable Execution Status Change" event sample's shape exactly (durableExecutionArn "...:function:my-function:$LATEST/durable-execution/<uuid>/<uuid>" vs its own separate, differently-qualified functionArn field). Implements the full documented idempotency table (docs.aws.amazon.com/lambda/latest/dg/durable-execution-idempotency.html): no DurableExecutionName always starts a fresh execution; a name never seen before starts one under that name; a name whose existing execution has an IDENTICAL payload is reused WITHOUT re-invoking the function (the closed-execution case replays the stored Result/Error directly — proven in durable_invoke_test.go by a reuse succeeding with no Docker runtime configured, which only works if the function body is never actually called again); a name reused with a DIFFERENT payload returns DurableExecutionAlreadyStartedException (HTTP 409, confirmed against api/API_Invoke.html's Errors table) via the new ErrDurableExecutionAlreadyStarted sentinel. A synchronous (RequestResponse) invocation's real success/failure is recorded as the execution's completion (SUCCEEDED/FAILED, with an ExecutionSucceeded/ExecutionFailed history event) — this is the verbatim, already-known outcome of the one invocation this backend actually performed, not a fabricated replay result; DryRun never starts an execution at all, matching "validate only, don't execute". 2026-09-26 (second pass, same day) CLOSED the remaining Event-invocation gap: AWS documents async invocation of durable functions as fully supported (docs.aws.amazon.com/lambda/latest/dg/durable-invoking.html — "For asynchronous invocations, Lambda returns immediately and the execution continues independently. Use the durable execution APIs to track execution status and retrieve final results."), so an Event invocation's completion is now recorded on the durable execution once the async invoke actually finishes in the existing async retry loop (runAsyncInvocationRetryLoop, invocation.go): SUCCEEDED on the first successful attempt, FAILED only once MaximumRetryAttempts is exhausted (a container timeout counts as a function error for this purpose, same as the existing destinations/DLQ path). The durable execution ARN is threaded from handleInvoke into the background retry loop via a context value (durableExecARNKeyType) rather than by changing InvokeFunctionWithQualifier's signature, since that interface has call sites (event source pollers, the legacy InvokeAsync path) that have no durable-execution context of their own. GetDurableExecution/ListDurableExecutionsByFunction already correctly reflected RUNNING while an Event invocation was pending (DurableExecutionStatusRunning is the constructor default; only completion ever changed it) — that half of the gap required no fix, just the completion wiring. FIXED 2026-09-26 (third pass, same day): the real API's documented "durable functions support DLQs but don’t support Lambda destinations" restriction (same page) is now enforced -- async_destinations.go's resolveAsyncTargets skips OnSuccess/OnFailure destination delivery when the target function has DurableConfig set (DLQ delivery is untouched); AWS documents no error shape for configuring a destination on a durable function, so PutFunctionEventInvokeConfig still accepts one and this is enforced at delivery time instead, per this sweep's standing "prefer behavior-level enforcement over inventing an error" instruction. See the dated section below for the full third-pass writeup (also: Invoke now requires an explicit qualifier for durable functions, and DurableConfig.ExecutionTimeout/RetentionPeriodInDays/Runtime are now range- and allowlist-validated). Found and fixed one real bug blocking this: resolveQualifier's versionToFn (versions_aliases.go) dropped DurableConfig entirely when resolving a published version/alias, so invoking a durable function by anything other than $LATEST would never have been recognized as durable — fixed by copying it through, same as every other invocation-hot-path field. Also fixed a second real bug the new slash-bearing ARN shape exposed: extractDurableExecARN (handler_durable_execution.go) extracted {DurableExecutionArn} by splitting on the first "/", which truncated any ARN containing "/" itself (previously never triggered, since every ARN in this store was either client-supplied via CheckpointDurableExecution using colon-delimited test fixtures, or fabricated with no slashes) — now strips one of the four known trailing suffixes (/checkpoint, /stop, /history, /state) instead, so a real, slash-bearing ARN correctly round-trips through GetDurableExecution/History/State/Stop/Checkpoint. ListDurableExecutionsByFunction's Qualifier filter (previously accepted but never wired — see the former items_still_open entry) now resolves the given qualifier to a concrete version via resolveQualifier and filters on DurableExecution.Version; per the API reference (not the aws-sdk-go-v2 Go doc comment, which is wrong), an absent Qualifier means every version, not $LATEST. The FunctionName-based filter itself needed a fix too: DurableExecution.FunctionArn is always qualified (with the resolved version) while the FunctionName-derived filter ARN is bare, so a naive equality check would never match — durableExecutionMatchesFunction now compares the bare function identity, leaving Qualifier as the independent version filter. Also intentionally not populated: the ~19 CONTEXT/STEP/WAIT/CALLBACK/CHAINED_INVOKE *Details sub-objects the real types.Event/types.Operation declare (no step-function-style replay engine exists to produce their contents) — the generic Id/Name/ParentId/SubType/EventType/Status fields ARE populated for those operation types via the Updates state machine, only the type-specific Details payloads are omitted."}
  capacity_providers: {status: ok, note: "gopherstack-m53b (required-member sweep pass 4). CreateCapacityProvider read a top-level \"Name\" field that does not exist on the wire -- the real required field is CapacityProviderName (api_op_CreateCapacityProvider.go:28-45 vs the old models.go CreateCapacityProviderInput) -- so every real client request 400'd with \"Name is required\" before ever reaching the backend; PermissionsConfig and VpcConfig, both also required, were dropped entirely. Full-shape read (per this sweep's standing instruction) found the drop was worse than the three named fields: CapacityProvider/CreateCapacityProviderInput/UpdateCapacityProviderInput had a wholesale-fabricated shape -- a TargetOnDemandConcurrency field that appears nowhere in the real API (removed), Status/LastModifiedTime field names that are actually State/LastModified on the wire (renamed), an ACTIVE status value where the real CapacityProviderState enum is title-cased Active/Pending/Failed/Deleting (fixed), and CapacityProviderScalingConfig/InstanceRequirements/KmsKeyArn/PropagateTags/TelemetryConfig(partially)/VpcConfig were entirely un-modeled despite being real CapacityProvider members. Rebuilt CreateCapacityProviderInput/UpdateCapacityProviderInput/CapacityProvider field-for-field against types.CapacityProvider (types/types.go:206-249) and its nested types (CapacityProviderPermissionsConfig/VpcConfig/ScalingConfig/TelemetryConfig, InstanceRequirements, PropagateTags, TargetTrackingScalingPolicy); UpdateCapacityProvider (not itself one of the five named bugs, but sharing the same CapacityProvider model and left broken by a narrower fix) was corrected alongside it -- CapacityProviderName is a URI label there, not a body field (serializers.go:7098-7113), matching the existing name-from-path handler wiring. Get/List now correctly echo the real state instead of a fabricated shape. Existing tests (capacity_providers_test.go) encoded the broken \"Name\"/TargetOnDemandConcurrency shape end to end (3 create/update/list tests + 1 telemetry test); corrected to the real field names, and a Test_SDKRoundTrip_CreateCapacityProvider/Test_SDKRoundTrip_UpdateCapacityProvider pair added, driving the real aws-sdk-go-v2 lambda client end to end -- both fail against the unfixed decode (hand-reverted and confirmed). TestHandlerReset_ClearsState (dispatch_test.go) also encoded the old \"Name\" shape and was corrected. gopherstack-r80d (required-OUTPUT-member sweep): DeleteCapacityProvider returned bare 204 No Content, but DeleteCapacityProviderOutput.CapacityProvider is required on the wire (api_op_DeleteCapacityProvider.go:44-46) -- real AWS returns 200 with the deleted provider's state. The real SDK deserializer treats an empty 204 body as JSON-decode-EOF (not an error), so the old code produced a client-side success with CapacityProvider left nil -- exactly the zero-value-on-success-path bug class. Fixed: DeleteCapacityProvider now returns the pre-deletion snapshot, handler responds 200 with {CapacityProvider}. Test_SDKRoundTrip_DeleteCapacityProvider added, driving the real client; fails against the unfixed handler with 'Expected value not to be nil' on CapacityProvider (hand-reverted and confirmed). Full sweep of the other 20 required-output-member ops in this service's SDK surface (CheckpointDurableExecution, Create/Get/List/UpdateCapacityProvider, Create/Get/UpdateCodeSigningConfig, GetDurableExecution/-History/-State, GetFunctionCodeSigningConfig, Create/Get/List/UpdateFunctionUrlConfig, ListFunctionVersionsByCapacityProvider, PutFunctionCodeSigningConfig, PutRuntimeManagementConfig, StopDurableExecution) found all correctly populated on their success paths -- this was the only miss."}
  route_reachability: {status: ok, note: "gopherstack-l5ir (2026-08-13). All 85 real lambda ops extracted from serializers.go (request.Method + httpbinding.SplitURI in each op's awsRestjson1_serializeOp<Op>.HandleSerialize) and diffed against the route table. Found and fixed 12 ops that were unreachable or misrouted at their true path/method, beyond the two routing bugs durable_execution's rewrite already caught (see that family's note): GetLayerVersionByArn was wired to a fictional literal path /2018-10-31/layers-by-arn -- the real op shares ListLayers' bare /2018-10-31/layers path, disambiguated only by a ?find=LayerVersion query flag (the query-parameter-discriminator class this sweep was told to watch for specifically); ListFunctionEventInvokeConfigs checked a fictional plural suffix /event-invoke-configs instead of the real /event-invoke-config/list; GetFunctionRecursionConfig/PutFunctionRecursionConfig used date 2024-08-28 instead of the real 2024-08-31; GetFunctionScalingConfig/PutFunctionScalingConfig used date 2023-10-26 AND path segment scaling-config instead of the real 2025-11-30 and function-scaling-config (both wrong, independently); ListTags/TagResource/UntagResource used date 2015-03-31 instead of the real 2017-03-31 -- all three tagging operations were unreachable; InvokeAsync's suffix predicate required a trailing slash (/invoke-async/) the real client never sends (real path has none); ListLayerVersions/PublishLayerVersion resolved via a separate parallel implementation (extractLayerOperation, used by ExtractOperation and IAMAction, NOT by the real HTTP dispatch table which was already correct) that left its discriminating segment empty for exactly this path shape, so both ops always fell through to empty/Unknown -- a real IAM-action and CloudTrail-naming gap even though the request itself was correctly handled. Also corrected, not a bug: ExtractOperation previously returned the lambdaOpRoutes table's first-matching entry for POST .../invocations, which was the literal string \"InvokeFunction\" -- that is the correct IAM *action* name for this op (a documented AWS naming quirk where the IAM action differs from the API operation name) but the wrong *operation* name; ExtractOperation now special-cases this path to return the real op name \"Invoke\" while IAMAction is untouched and still correctly returns lambda:InvokeFunction. ExtractOperation, previously covering only ~30 of 85 ops (CRUD, layers, durable exec), was extended to mirror dispatchSpecialRoutes/lambdaOpRoutes/layerOpTable op-for-op so TestExtractOperation_SDKRouteTable (handler_paths_sdk_diff_test.go, one subtest per op) exercises the real dispatch tree directly -- 85/85 pass. Existing tests that encoded the old wrong paths/dates/expected-op-names (tags_test.go, handler_tags_iam_test.go, function_settings_test.go, event_invoke_config_test.go, layers_http_test.go, invocation_test.go, handler_routing_test.go) were corrected to the real shapes rather than preserved. VERIFIED 2026-09-11 (gopherstack-9coa re-audit): the IAMAction/ExtractOperation divergence described above was already fixed in this same pass; re-confirmed against lambda@v1.107.0's api_op_Invoke.go:65 (`c.invokeOperation(ctx, \"Invoke\", ...)` — the real SDK op name, which is also CloudTrail's eventName per https://docs.aws.amazon.com/lambda/latest/dg/logging-using-cloudtrail.html). What remained from that issue was cleanup only: lambdaOpRoutes (handler_dispatch.go) still carried the later, unreachable duplicate `{POST, hasSuffixInvocations, opInvoke}` entry the issue named (first-match-wins made it dead for both IAMAction and ExtractOperation's fallback loop) — removed, and a landmine comment added on the surviving \"InvokeFunction\" entry explaining the IAM-action/op-name split. New test TestHandler_InvokeOp_IAMActionVsExtractOperation (handler_tags_iam_test.go) drives both consumers off the same request table to prove the divergence and that other ops are unaffected."}
  function_urls: {status: ok, note: "FunctionUrl is https://<32-char url-id>.lambda-url.<region>.on.aws/; requests whose Host is that name (or .localhost) reaching the main router invoke the function via Lambda.RouteMatcher (payload format 2.0 event, statusCode/headers/cookies/body/isBase64Encoded response mapping, RESPONSE_STREAM prelude+NUL separator), AWS_IAM verifies lambda-scoped SigV4 against --sigv4-secret and exposes lambda:InvokeFunctionUrl to the IAM middleware, CORS only for allowed Origin. *.on.aws joins the transparent DNS/TLS zones. Per-function local listener kept for non-DNS use. With --enforce-iam the resource policy is authorised too (IAMRequestScope + iam.RequestScope): AWS_IAM accepts an identity allow OR a resource-policy statement naming the caller (account id, account root, user/role ARN, assumed-role session of a named role, or *) within an account, and requires BOTH across accounts; NONE URLs need an AddPermission lambda:InvokeFunctionUrl statement for principal * with FunctionUrlAuthType NONE or get 403 Forbidden. lambda:FunctionUrlAuthType and lambda:InvokedViaFunctionUrl conditions are evaluated; aws:SourceArn/SourceAccount/PrincipalOrgID are not populated for URL callers so statements conditioned on them never match. Without --enforce-iam NONE URLs stay open."}
gaps: []
# 2026-10-08: CreateFunction defaults an omitted PackageType to Zip (was Image).
items_still_open:
  - "CONTAINER_RUNTIME=kubernetes (Pod executor, gopherstack-49qct.87): EFS file systems, hot reload, layer extensions, LAMBDA_DOCKER_FLAGS and host DNS/CA injection are not supported on Pods; those functions fail to start or skip the feature. Tracked in gopherstack-49qct.88."
  - "Telemetry/Logs API (gopherstack-49qct.91): not emitted -- platform.restoreStart/RuntimeDone/Report (SnapStart is stored as configuration only, no snapshot is taken or restored, handler_functions.go applySnapStart), platform.fault (Logs API; no documented trigger or record shape), and spans on init events (telemetry-schema-reference defines no init span names); extensions of image functions without /bin/sh are not started and unclassified internal/external"
  - "--lambda-isolation=firecracker is rejected at startup: no firecracker binary is installed on the build host, so no microVM runner exists. Design: export the function image with `docker export` into an ext4 rootfs, boot it under firecracker with a configured kernel image (--lambda-firecracker-kernel), and reach the Runtime API over vsock (or a TAP device) instead of the docker bridge. Needs /dev/kvm access and a firecracker binary to build and test (gopherstack-cefu7.7)."
structural_gaps:
  - "Stream ESM ParallelizationFactor/TumblingWindowInSeconds: records are hashed by partition key (Kinesis) or item key (DynamoDB) onto N ordered lanes, drained concurrently; a retrying lane pauses reads for the whole shard, tumbling state is kept per lane, and windows close on the clock only once the shard is caught up (Kinesis's up-to-2-minute idle wait is not modeled)."
  - "ESM SchemaRegistryErrorCount and EventPollerUnit metrics: no Glue/Confluent schema-registry integration or poller-unit billing model exist to measure (ProvisionedPollers is emitted for SQS mappings with ProvisionedPollerConfig)."
  - "Kafka ESM LoggingConfig DEBUG offsets are logged on every commit, not once a minute, and omit endOffset; INFO/WARN omit securityProtocol, saslMechanism, networkConfig, assignedPartitions (no VPC/auth/rebalance model)."
  - "Invoke TenantId is validated (required for PER_TENANT, rejected otherwise) but does not route to a tenant-dedicated execution environment: one environment pool per function."
  - "Kafka ESM: MSK sources are polled only when services/kafka runs a real broker (--kafka-engine=docker); metadata-only MSK clusters stay unpolled with a warning, and MSK auth settings (IAM/SCRAM/TLS) are ignored (gopherstack-ce985)."
  - "MQ ESM: Amazon MQ sources are polled only when services/mq runs a real broker (--mq-engine=docker); metadata-only brokers stay unpolled with a warning. ActiveMQ is consumed over STOMP (AWS uses OpenWire/JMS), so brokerInTime is the message timestamp and messageType is inferred from STOMP content-length; one queue per mapping (Queues[0]); no TLS; the BASIC_AUTH secret must be JSON with username/password keys (the Lambda guide does not show its layout) and is read from services/secretsmanager in the secret ARN's region."
  - "Kafka ESM (self-managed): SourceAccessConfigurations (SASL/SCRAM, mTLS, TLS root CA, VPC) are ignored -- only plaintext brokers are reachable -- and per-partition concurrency is not modeled (gopherstack-ce985)."
  - "ESM SQS concurrency: with ScalingConfig.MaximumConcurrency (2..1000) or ProvisionedPollerConfig the mapping runs concurrent batch workers (cap = MaximumConcurrency, or pollers x 10 within Min..Max, doubling/halving with backlog). Without either, a mapping still processes one batch per tick, whereas AWS starts at 5 concurrent batches and scales up. Kafka/MSK ProvisionedPollerConfig and EventPollerUnit are stored only; the emulator's Kafka worker is one consumer per mapping."
  - "UpdateFunctionCode SourceKMSKeyArn is stored and echoed only: no deployment-package encryption exists to apply the key to. Function KMSKeyArn encryption of environment variables is real (see the 2026-10-25 note); KMS Decrypt grants/key policies are not consulted (the emulated KMS has no principal for Lambda), so KMSAccessDeniedException arises only for a non-encrypt/decrypt key or a ciphertext/encryption-context mismatch."
  - "FileSystemConfigs: mount-target subnet/AZ and security-group NFS reachability are checked only as VPC membership. EFSIO/EFSMount* exceptions are never raised. Deleting an access point a function references is allowed, as no EFS error documents otherwise. The access point PosixUser is applied by running the whole function process as that uid:gid (+ supplementary gids), not per-file NFS identity squashing, and RootDirectory CreationInfo ownership is chowned only when the emulator itself runs privileged (permissions are always applied)."
  - "Capacity providers (Lambda Managed Instances): execution environments are logical slots over the function's single local container, not separate containers or EC2 instances. Invocations are admitted per environment (PerExecutionEnvironmentMaxConcurrency; unset defaults per vCPU follow the runtime guides: nodejs 64, java/dotnet 32, python 16; runtimes with no documented default, e.g. provided/go/ruby, are uncapped per environment), environments scale out to FunctionScalingConfig max and the provider MaxVCpuCount (default 400), min defaults to 3; ScalingMode/ScalingPolicies, InstanceRequirements, VpcConfig and throttle-reason metrics (CPUThrottles/MemoryThrottles) are accepted and echoed but do not influence routing, and exhausted capacity is a synchronous 429 where AWS scales out asynchronously."
deferred: []
leaks: {status: ok, note: "gopherstack-9zx (2026-09-03): 2 real leak-class bugs found + fixed, see dated section below -- cleanupTimedOutRuntime silently dropped container/port/tempdir cleanup when b.cleanupSem was saturated (its two sibling call sites already fell back to inline cleanup; this one just returned), and a genuine async-invocation timeout skipped both retry and DLQ/on-failure destination delivery entirely (AWS treats a runtime timeout as a function error for async purposes). Everything else re-verified clean this pass: event-source pollers + janitor + container lifecycle otherwise leak-conscious; go test -race passes (3/3 clean runs). New PublishVersionWithRevision path adds no new goroutines/locks (reuses the existing PublishVersion lock); layerPolicyRevisionID/policyRevisionID are pure functions with no new backend state (derived from already-persisted b.permissions / b.layerPolicies, so no new persistence surface either). durable_execution rewrite: durableExecutionStore starts no goroutines and holds no live resources (pure in-memory map + mutex), so Shutdown has nothing to drain; every Lock/RLock is immediately followed by a deferred Unlock/RUnlock with no intervening early return; b.durableExecs.reset() (lifecycle.go) clears both the executions map and the callbackOwner index together, so no ghost callbackOwner entries survive a Reset."}
---

## Notes (2026-11-05 — Telemetry API, Logs API, image extensions, gopherstack-49qct.91)

Authority: AWS Lambda Developer Guide pages telemetry-api-reference (Subscribe), telemetry-schema-reference (event
schemas), telemetry-api (destinations, buffering), runtimes-logs-api (Logs API 2020-08-15), runtimes-extensions-api
(Register, internal extensions, shutdown phase), fetched 2026-11-05.

- `PUT /2022-07-01/telemetry` and `PUT /2020-08-15/logs` are served on the per-function Runtime API port
  (`telemetry_api.go`, `telemetry_wire.go`). Validation follows the documented bounds: schemaVersion
  2025-01-29|2022-12-13|2022-07-01 (Logs: 2020-08-15 default, 2021-03-18), types platform|function|extension,
  destination HTTP|TCP, http only, port required, 9001 reserved, host must be sandbox.localdomain (or loopback),
  maxItems 1000..10000, maxBytes 262144..1048576, timeoutMs 25..30000. Errors are 400 `{"errorType":"ValidationError"
  | "Logs.ValidationError","errorMessage":"a; b"}`; success is 200 `"OK"`. Subscribing is idempotent per extension;
  subscribing through the other API errors (docs). Late subscriptions (after Init) are refused.
- Doc discrepancy: the reference page lists maxItems default 1,000, the user-guide and Logs API pages 10,000; 1,000 is
  used (reference page is the one with the newest schema).
- Delivery (`telemetry_hub.go`): per-subscriber buffer flushed on maxItems, maxBytes or timeoutMs, POST of a JSON array
  (HTTP) or NDJSON (TCP), retry with backoff, `platform.logsDropped` when the subscriber falls behind. The emulator
  reaches the listener at the subscribing container's address (request remote address) instead of
  sandbox.localdomain. Buffers are flushed before SHUTDOWN is sent.
- Events: platform.initStart/initRuntimeDone/initReport (replayed to late subscribers), start, runtimeDone (status
  success|error|timeout, metrics, responseLatency/responseDuration spans and, once the runtime calls next, the runtimeOverhead span; published when the runtime calls next, before it waits for extensions; report follows once they are idle, tracing), report (durationMs,
  billedDurationMs, memorySizeMB, maxMemoryUsedMB read from the container cgroup, initDurationMs on the cold start),
  extension, telemetrySubscription, logsDropped, function and extension lines (JSON object records for LogFormat JSON
  on schema 2022-12-13+). Logs API: platform.start/end/report/extension/logsSubscription/logsDropped and runtimeDone
  at 2021-03-18. The doc example for platform.report omits `status` although the attribute list requires it; it is emitted.
- Init phase now ends only after every external extension registered and called Next (docs: Init completes after each
  extension signals via Next), so the first invocation never races a subscription.
- Container-image functions: `/opt/extensions` is listed and the executables are started through `docker exec`
  (`extension_image.go`); names found are the external set, any other registrant is internal and a SHUTDOWN
  registration is rejected (docs: internal extensions are not permitted to register for Shutdown). Zip functions use the
  layer listing for the same classification.
- Tests: `telemetry_internal_test.go` (validation, batching with synctest, doc-example golden JSON, delivery lifecycle
  over HTTP and TCP, timeout), `extension_image_internal_test.go`, docker-gated
  `internal/app/lambda_telemetry_docker_test.go` (zip+layer and container-image extension with a real Go binary).

## Notes (2026-10-25 — KMSKeyArn env encryption, EFS PosixUser)

Function `KMSKeyArn` now encrypts environment variables through the in-process KMS (`kms_env.go`, wired by
`internal/app/lambda_kms.go`; no resolver wired = previous store-only behaviour). Create/UpdateFunctionConfiguration
validate the key (exists, Enabled, ENCRYPT_DECRYPT) and encrypt each value with encryption context
`aws:lambda:FunctionArn`; failures are InvalidParameterValueException (the SDK models no KMS* error on those ops).
Ciphertext is kept per `$LATEST`/published version; `Snapshot` persists ciphertext only (`envCiphertext`, plaintext
blanked) and `Restore`/`GetFunction` re-hydrate lazily, reporting `Environment.Error` when decryption fails. Every
Invoke decrypts under the live key (also for warm containers) and fails with 502 KMSDisabledException,
KMSInvalidStateException (pending deletion), KMSNotFoundException or KMSAccessDeniedException.
FileSystemConfigs with an access point PosixUser run the function container as `uid:gid` with `GroupAdd` for
SecondaryGids; for zip functions the extracted code/layer dirs are made world-readable so the non-root user can load
them. Proof: `internal/app/lambda_kms_test.go`, `lambda_efs_test.go`, docker-gated `lambda_efs_docker_test.go`.


## Notes (2026-10-18 — Lambda debug mode, gopherstack-49qct.10)

LocalStack-style remote debugging (`LAMBDA_DEBUG_MODE`, see docs/services/lambda.md): per-function debugger port published to 127.0.0.1, Node/Java/Python flags injected, optional 1h invoke timeout. .NET/Go only get the port published; Python needs `debugpy` in the package. Not an AWS API surface.

## Notes (2026-10-07 — stream/Kafka error handling)

Kinesis and DynamoDB stream mappings now invoke synchronously and honour MaximumRetryAttempts (nil = -1, 0 = no retry),
MaximumRecordAgeInSeconds, BisectBatchOnFunctionError (splits do not consume retries) and DestinationConfig.OnFailure,
emitting DroppedEventCount / OnFailureDestinationDeliveredEventCount. A failing batch blocks its shard until it succeeds
or is dropped. Records follow kinesis-on-failure-destination.html / services-dynamodb-errors.html (KinesisBatchInfo,
DDBStreamBatchInfo; S3 adds `payload` and keys `aws/lambda/<uuid>/<shard>/YYYY/MM/DD/...`). Kafka mappings follow
kafka-on-failure-destination.html (one record per failed message, `kafka://topic` produced via the source cluster, infinite
retries capped at 10 when a destination exists); `condition` is `RetryAttemptsExhausted` for expiry too (only value
documented for streams). Kafka KafkaMetrics MaxOffsetLag/SumOffsetLag derive from the fetch high watermark of the committed
partitions. LoggingConfig writes esm-logging.html records to /aws/lambda/<fn>, stream `YYYY/MM/DD/<uuid>`.
Proven by `TestStreamRetryAndOnFailureDestination`, `TestDynamoDBStreamOnFailureDestination`,
`TestKafkaRetryExhaustionDestinations`, `TestKafkaRecordAgeAndBisect`, `TestESMSystemLogLevels`, `TestKafkaOffsetLagMetrics`.

## Notes (2026-10-03 — Amazon MQ event source mappings)

`arn:aws:mq:` mappings resolve the broker through `MQBrokerResolver` and the `BASIC_AUTH`
SourceAccessConfiguration secret through `MQSecretResolver` (both wired in `internal/app/cli.go` to services/mq and
services/secretsmanager). RabbitMQ uses github.com/rabbitmq/amqp091-go v1.15.0 (manual ack, prefetch =
BatchSize, `VIRTUAL_HOST` source config, default `/`); ActiveMQ uses github.com/go-stomp/stomp/v3 v3.1.5
(client-individual ack). Payloads follow https://docs.aws.amazon.com/lambda/latest/dg/with-mq.html: `aws:mq`
(`messages[]`) and `aws:rmq` (`rmqMessagesByQueue["queue::vhost"]`). Batching honors BatchSize (default
cap 10000), MaximumBatchingWindowInSeconds (default 500 ms) and the 6 MB payload limit. Messages are acked
only after the invocation succeeds; on failure they are requeued (RabbitMQ nack, ActiveMQ connection drop)
and redelivered with `redelivered: true`, after the shared retry backoff. FilterCriteria matches on `data`.
Proven by `TestMQWorkerBatching`, `TestMQEventPayloadShapes`, `TestMQSpecResolution` and the Docker-gated
`TestMQESMRealRabbitMQ` / `TestMQESMRealActiveMQ`.

## Notes (2026-10-01 — MSK event source mappings)

`arn:aws:kafka:` mappings resolve the cluster's bootstrap brokers through `MSKBrokerResolver`
(wired in `internal/app/cli.go` to `services/kafka`) and run the same franz-go worker with the documented
`aws:kafka` payload (`eventSourceArn` = cluster ARN, `bootstrapServers` = real brokers). A cluster
with no reachable broker (metadata-only, still CREATING, deleted) is not polled and warns once;
the worker follows the cluster, restarting when its broker address changes. Proven by
`TestMSKESMRealBroker` (skips without Docker) and `TestMSKESMFollowsClusterBroker`.

## Notes (2026-10-01 — Kafka event source mappings, gopherstack-ce985)

Self-managed Apache Kafka ESMs now poll a real broker (github.com/twmb/franz-go v1.22.1,
BSD-3-Clause). Sources: with-kafka.html (event shape), invocation-eventsourcemapping.html
(batching), with-kafka-configure.html (offset commit), kafka-esm-parameters.html,
kafka-starting-positions.html, kafka-filtering.html.

- `SelfManagedEventSource.Endpoints.KAFKA_BOOTSTRAP_SERVERS` + `Topics` start one worker
  goroutine per Enabled mapping (kafka_worker.go), reconciled each poller tick; disable,
  delete, config change and backend Close stop it and wait (no leaks). EventSourceArn is
  now optional when a self-managed source is given.
- Consumer group is `SelfManagedKafkaEventSourceConfig.ConsumerGroupId`, else the ESM UUID.
  StartingPosition TRIM_HORIZON/LATEST/AT_TIMESTAMP (`StartingPositionTimestamp`, epoch
  seconds, newly persisted additively).
- Batches fill to BatchSize (default 100, max 10000), the batching window
  (MaximumBatchingWindowInSeconds; 0/unset means the documented 500 ms default, so an
  explicit 0 cannot be expressed) or 6 MB. Delivery is synchronous (RequestResponse); a
  function error retries the whole batch with backoff and offsets are committed only after
  success, matched and filtered-out records alike.
- Event: `{eventSource:"SelfManagedKafka", bootstrapServers, records:{"topic-partition":
  [{topic, partition, offset, timestamp, timestampType, key, value, headers}]}}`, key/value
  base64, headers as byte arrays.
- FilterCriteria is matched on the `value` key (JSON object parsed, otherwise string; non
  UTF-8 values match metadata only).
- Proven by kafka_*_internal_test.go: unit tests (shaping, filter, chunking, synctest
  batching/retry/commit, lifecycle) and TestKafkaESMRealBroker against apache/kafka:3.9.1
  via testcontainers (skips without Docker).

## Notes (2026-09-26 third pass — durable-function restriction audit)

Audited every documented durable-function restriction/limit (durable-functions.html,
durable-invoking.html, durable-invoking-esm.html, durable-supported-runtimes.html,
API_DurableConfig.html, API_Invoke.html, gettingstarted-limits.html) against this
service and closed the four real gaps found:

- **Destinations vs DLQ** (durable-invoking.html: "durable functions support dead-letter
  queues (DLQs) for error handling, but don't support Lambda destinations"): the prior
  pass's items_still_open note flagged this as unenforced. Fixed at delivery time —
  `resolveAsyncTargets` (async_destinations.go) now skips OnSuccess/OnFailure destination
  resolution when the target function has `DurableConfig` set; DLQ delivery is untouched.
  AWS documents no error shape for configuring a destination on a durable function, so
  `PutFunctionEventInvokeConfig` still accepts one (behavior-level enforcement, not an
  invented rejection).
- **Qualified-ARN requirement** (durable-invoking.html#durable-invoking-qualified-arns):
  a durable function must be invoked with an explicit version, alias, or literal
  `$LATEST` — unlike a standard function, which silently defaults to `$LATEST` when no
  qualifier is given. `handleInvoke` previously defaulted an absent qualifier to
  `$LATEST` for every function, durable or not. New `requireDurableQualifier`
  (handler_invocation.go) rejects an unqualified Invoke of a durable function with
  `InvalidParameterValueException` (400) — the documented error for "one of the
  parameters in the request is not valid" (API_Invoke.html's Errors table has no
  durable-specific exception for this case).
- **DurableConfig range validation** (API_DurableConfig.html): `ExecutionTimeout`
  (1-31622400) and `RetentionPeriodInDays` (1-90) were accepted-and-echoed with no range
  check. Now validated on CreateFunction and UpdateFunctionConfiguration
  (`validateDurableConfigInput`, handler_functions.go), matching the existing
  MemorySize/Timeout/EphemeralStorage range-check pattern (same `InvalidParameterValueException`
  convention).
- **Supported runtimes** (durable-supported-runtimes.html): a Zip-packaged durable
  function must use one of nodejs22.x/nodejs24.x/python3.13/python3.14/java17/java21/java25/
  dotnet8/dotnet10 — container images have no such restriction ("additional runtime
  version flexibility"). Added `isDurableSupportedRuntime` (containers.go) and wired it
  into CreateFunction's Zip-code validation and UpdateFunctionConfiguration's effective
  (existing-fn-overlaid-with-input) Runtime/DurableConfig combination. This also
  surfaced that `runtimeBaseImages` was missing nodejs24.x/python3.14/java25/dotnet10
  entirely (rejected as unknown runtimes even outside the durable case) — added.

Checked and found already correct or out of scope, not changed:

- Event source mappings, function URLs, and InvokeWithResponseStream are NOT documented
  as unsupported for durable functions (durable-invoking-esm.html: "Durable functions
  work with all Lambda event source mappings"; configuration-response-streaming.html has
  no durable-function restriction at all) — no rejection added for any of these paths.
- The ESM execution-duration limit (15 min default / 90 min on Managed Instances) and the
  durable-functions-family quotas (3,000 operations/execution, 100 MB storage/execution,
  5-10M running executions/Region) are real per-Region service quotas, not
  request-shape validation — no documented exception name ties them to a specific API
  call, and enforcing them meaningfully would require modeling cumulative execution time/
  payload bytes across an execution's whole lifetime. Left unenforced as genuinely
  quota-shaped, not a wire-shape or validation gap.
- `DurableConfig.KMSKeyArn` has a documented pattern (`(arn:...)|()`) but this emulator
  performs no real KMS encryption of durable-execution payloads (pre-existing, unrelated
  to this pass) — not worth pattern-validating a field whose only consumer is echo-back.

Gates: `gofmt`, `go build ./...`, `go vet`, `go test -race`, `golangci-lint`, `go test
./pkgs/persistence/`, `cmd/parityfmtcheck` all clean; `go.mod`/`go.sum` unchanged.

## Notes (2026-09-26 pass — Invoke durable-execution wiring, closes items_still_open)

Closed both remaining durable_execution items_still_open entries by giving
Invoke (handler_invocation.go) real durable-execution awareness — see the
durable_execution family note above for the full description. Summary:

- `X-Amz-Durable-Execution-Name` request header and `X-Amz-Durable-Execution-Arn`
  response header wired (verified against lambda@v1.107.0
  serializers.go:4016-4017 / deserializers.go:9167-9169).
- `DurableExecution.FunctionArn`/`Version` now assigned from the resolved
  function/version/alias, unblocking `ListDurableExecutionsByFunction`'s
  FunctionName and Qualifier filters for any execution started via Invoke.
- Full idempotency table implemented (no name / new name / identical-payload
  reuse / conflicting-payload `DurableExecutionAlreadyStartedException`,
  HTTP 409) per docs.aws.amazon.com/lambda/latest/dg/
  durable-execution-idempotency.html and api/API_Invoke.html's Errors table.
  A payload-identical reuse against a closed execution never re-invokes the
  function — proven in `durable_invoke_test.go` by a reuse succeeding with
  no Docker runtime configured.
- Two real bugs found and fixed along the way: `versionToFn`
  (versions_aliases.go) dropped `DurableConfig` when resolving a published
  version/alias, so a durable function invoked by anything but `$LATEST`
  was never recognized as durable; `extractDurableExecARN`
  (handler_durable_execution.go) split on the first `/`, which truncates
  the real, slash-bearing ARN shape this pass introduces (fixed to strip a
  known trailing suffix instead).
- `CheckpointDurableExecution`-only-created executions are unaffected and
  still have an empty `FunctionArn` (a client-opaque ARN carries no function
  identity) — this remains a correct, narrower simplification, not a gap.

New tests: `durable_invoke_test.go` (`TestRealClient_DurableInvoke`, 5
table-driven subtests via the real SDK client over httptest, no Docker).
Gates: `gofmt -l`, `go build ./...`, `go vet ./services/lambda/...`,
`go test -race -count=1 ./services/lambda/...`, `golangci-lint run
./services/lambda/...`, `go test ./pkgs/persistence/...`, `go run
./cmd/parityfmtcheck -dir services` all clean; `git diff --stat go.mod
go.sum` empty. No persisted field changed (durable_execution is
intentionally not wired into Snapshot/Restore, unchanged by this pass).

## Notes (2026-09-26 second pass — async durable Invoke records completion)

Closed the remaining durable_execution gap noted above: an Event
(`InvocationType=Event`) invocation of a durable function started an
execution but never recorded its completion, leaving `Status` stuck at
`RUNNING` forever even after the backend's real async invoke actually
finished. Verified against AWS docs first
(docs.aws.amazon.com/lambda/latest/dg/durable-invoking.html) — async
invocation of durable functions is documented as fully supported ("Lambda
returns immediately and the execution continues independently. Use the
durable execution APIs to track execution status and retrieve final
results."), not a special-cased or unsupported combination, so the fix is
to make the emulator behave as documented rather than to reject it.

- `runAsyncInvocationRetryLoop` (invocation.go) — the existing async
  retry/destinations choke point (MaximumRetryAttempts,
  MaximumEventAgeInSeconds, DLQ/destination delivery) — now calls the new
  `completeAsyncDurableExecution` on the same terminal branch that already
  builds the `asyncOutcome` for DLQ/destination delivery: `SUCCEEDED` on
  the first non-error attempt, `FAILED` only once `attempt == maxRetries`
  (retries exhausted), matching this file's documented default of 2
  retries and any `PutFunctionEventInvokeConfig` override. A container
  timeout is treated as a function error for this purpose too, the same
  as it already is for destinations (see the `leaks` family note above).
- The durable execution ARN reaches that background goroutine via a new
  context key (`durableExecARNKeyType`, `withDurableExecARN`/
  `durableExecARNFromContext`) set by `handleInvoke` and read by
  `invokeEvent`/propagated through `scheduleAsyncRetry`'s retry
  `pendingInvocation`s — not by adding a parameter to
  `InvokeFunctionWithQualifier`, which has call sites (event source
  pollers, the legacy `InvokeAsync` API) with no durable-execution
  context and would have had to plumb an unused arg through all of them.
  `ctxWithAsyncDurableExecARN` factors the "only for Event" check out of
  `handleInvoke` to stay under cyclop's complexity budget.
- `GetDurableExecution`/`ListDurableExecutionsByFunction` already
  correctly reported `RUNNING` for a pending Event invocation before this
  fix (`DurableExecutionStatusRunning` is `newDurableExecution`'s
  constructor default, only ever changed by completion) — confirmed, not
  changed.
- Found but not fixed (pre-existing, unrelated to completion-recording):
  the same AWS page documents durable functions as supporting DLQs but
  **not** Lambda destinations; gopherstack does not enforce this —
  `PutFunctionEventInvokeConfig` still accepts a `DestinationConfig` on a
  durable function and `async_destinations.go` delivers to it
  unconditionally. Left as a separate, reported gap.

New test: `durable_async_invoke_test.go`
(`TestAsyncDurableInvoke_RecordsCompletion`), table-driven + `t.Parallel()`
in both the outer test and its subtests, 2 subtests (success,
failure-after-retries-exhausted). Drives the real `aws-sdk-go-v2` client
over `httptest` against a backend with a mock Docker client + a real
loopback runtime-API server (needed because a durable function's Event
invocation must actually execute and complete, unlike the Docker-less
`durable_invoke_test.go` cases which only prove the pre-invoke ARN
bookkeeping); uses `require.Eventually` to poll the runtime queue and the
execution's terminal status instead of a sleep, since this exercises real
loopback I/O across goroutines and can't be put in a synctest bubble
(same constraint as `TestBackend_InvokeFunction_RequestResponse_WithMockDocker`
in `handler_runtime_test.go`). No `export_test.go` additions — the test
drives the real Lambda Runtime API HTTP endpoints
(`/2018-06-01/runtime/invocation/next`, `.../response`, `.../error`)
directly, the same way a real container would.

Gates: `gofmt -l services/lambda` (no output), `go build ./...`, `go vet
./services/lambda/...`, `go test -race -count=2 ./services/lambda/...`,
`golangci-lint run ./services/lambda/...` (0 issues — the new
`ctxWithAsyncDurableExecARN` extraction was required to keep
`handleInvoke` under cyclop's limit), `go test ./pkgs/persistence/...`,
`go run ./cmd/parityfmtcheck -dir services` all clean; `git diff --stat
go.mod go.sum` empty. No persisted struct changed (`pendingInvocation`
and `asyncOutcome` are both purely in-memory/transient, never
snapshotted).

## Notes (2026-09-19 pass — terraform lambda-and-apigateway fixture)

Added real-provider fixture coverage for alias/code_signing_config/
function_event_invoke_config/function_recursion_config/function_url/
layer_version+permission/runtime_management_config (test/terraform/fixtures/
lambda-and-apigateway.tf, shares the file with apigateway coverage). All applied/
read/destroyed cleanly with no emulator change needed. aws_lambda_invocation
(the 9th census item) was left out: it requires a real container invoke
(services/lambda/containers.go's b.docker), which needs Docker-in-Docker
access the terraform test harness's gopherstack container doesn't have
(ErrLambdaUnavailable when b.docker is nil) -- a test-harness gap, not an
emulator bug.

## Notes (2026-09-19 pass — required-output-member census)

Checked every op with >=1 SDK-required output member (21 ops, 40 members;
`cmd/requiredoutputfields`), prioritizing the newest surfaces (durable
execution, capacity providers) and idempotent/secondary paths.
`StopDurableExecution.StopTimestamp` is set on both the running->stopped
transition and the already-stopped re-call; `DeleteCapacityProvider` already
returns the required `CapacityProvider` on 200 (not a bare 204, per its own
comment); `GetFunctionUrlConfig`/`CreateFunctionUrlConfig`/code-signing/
runtime-management wrappers all populate their required members
unconditionally. No fixes needed.

## Notes (2026-09-18 pass — zeroguard omitted-vs-zero sweep)

`cmd/zeroguard` flagged 19 rows across 5 Update/Put ops. 7 fields were real
bugs, pointer-ified: UpdateCodeSigningConfig.Description,
UpdateEventSourceMapping.KMSKeyArn, UpdateFunctionConfiguration.{Description,
Role,Handler}, UpdateAlias.{FunctionVersion,Description} — each proven in
`update_omitted_members_preserve_state_test.go` (typed real client). 12 false
positives: identifiers used only for lookup (UUID, RevisionId precondition
fields), or Put/replace-required fields (UpdateFunctionCode's
ImageUri/S3Bucket/S3Key, PutRuntimeManagementConfig.RuntimeVersionArn).

## Notes (2026-09-19 pass — Get/Put/DeleteResourcePolicy implemented)

Implemented the 3 previously-notImplemented ops at /2026-07-09/resource-policy/{ResourceArn}
(distinct root, not under /functions). They share AddPermission/GetPolicy's
policy document via effectivePolicyLocked; PutResourcePolicy fully replaces
AddPermission statements per its own SDK doc. Persisted additively.

## Notes (2026-09-19 pass — zeroguard int/int32 kind widening)

zeroguard's exact-type matching missed `int` vs `*int32`; widened to match by
kind (int32/int64/int; float32/float64). Fixed the 8 newly-flagged fields:
UpdateFunctionConfiguration.{MemorySize,Timeout} and
UpdateEventSourceMapping.{BatchSize,MaximumBatchingWindowInSeconds,
TumblingWindowInSeconds,MaximumRecordAgeInSeconds,MaximumRetryAttempts,
ParallelizationFactor} — all pointer-ified, proven in
`update_omitted_members_preserve_state_test.go`.

## Notes

## 2026-10-03: resource-policy lookup by ARN under --enforce-iam

- The internal/app/cli.go resource-policy adapter split `arn:aws:lambda:...:function:<name>` on every colon and read `function` as the name, so a function's AddPermission policy was never found for an ARN resource. It now resolves `<name>[:<qualifier>]`; EventBridge, SNS, S3, CloudWatch Logs and IoT deliveries rely on it.
- InvocationType is a type alias (type InvocationType = string) so lambda backend satisfies sns.LambdaInvoker directly.
- ARN-parsing anti-pattern "take last colon segment" recurs — watch for it elsewhere.
- Trap: RemovePermission wire = DELETE /2015-03-31/functions/{name}/policy/{StatementId} (path, not query).
- ce30166a (Parity sweep 3, unrelated commit that swept in a large dependency+datalayer PR) converted most lambda backend maps to pkgs/store Table/Index. eventInvokeConfigs, versions, layers, versionCounters, functionConcurrencies, layerVersionCounters, layerPolicies, activeConcurrencies, fnCodeSigningConfigs, fisFaults, runtimeManagementConfigs, functionRecursionConfigs, functionScalingConfigs, versionIndex, esmByFunctionARN, runtimes, functionURLServers were deliberately left as plain maps (documented per-field in store_setup.go's package doc) — each has a concrete reason (no pure identity in the value, one-to-many shape, or live non-serializable state). Read that doc comment before "fixing" any of them into a Table.
- pkgs/store.Table/Index perform NO internal locking (by design — see pkgs/store package doc); every lambda call site still takes b.mu itself. Index.Get() returns a slice OWNED BY THE INDEX — never return it directly from a public method without copying first (ListAliases/GetPolicy both copy correctly; verified).
- Policy RevisionId (function-policy and layer-version-policy) is deliberately a pure content-hash of the sorted StatementId set (policyRevisionID in permissions.go, layerPolicyRevisionID in layers.go), NOT a stored uuid.New()-per-mutation field like Function/Version/Alias RevisionID. This works because statement content is immutable once added (no UpdatePermission op exists — a StatementId can only be added once, then removed), so the ID set alone detects every real mutation, and it stays correct across Snapshot/Restore without adding new persisted state.
- writeError's return value is NOT a reliable "did this write an error response" signal — c.JSON (which it wraps) returns nil on any successful write, including a written error, so `if xErr := h.writeError(...); xErr != nil` can never trigger. Handler helpers that write an error and need the caller to stop must return bool (true=continue), matching validateMemoryAndTimeout/checkRevisionID/applyFunctionCodeUpdate. A stale `!= nil` check on such a helper is a latent double-write bug (found + fixed in applyFunctionCodeUpdate this sweep) — grep for this pattern before trusting any "returns error, checked with != nil" helper that calls writeError internally.
- Durable-execution family spans THREE independent path prefixes, not one — do not assume everything nests under `/2025-12-01/durable-executions/{DurableExecutionArn}/...`: GetDurableExecution/History/State + CheckpointDurableExecution + StopDurableExecution do; ListDurableExecutionsByFunction is `/2025-12-01/functions/{FunctionName}/durable-executions` (a `/functions` path, verified against api_op_ListDurableExecutionsByFunction.go); SendDurableExecutionCallback{Success,Failure,Heartbeat} is `/2025-12-01/durable-execution-callbacks/{CallbackId}/{succeed|fail|heartbeat}` keyed by CallbackId, not DurableExecutionArn (note succeed/fail, not success/failure — trap for anyone guessing the suffix). See handler_paths.go's prefix constants and handler_durable_execution.go's `isDurableExecPath`/`dispatchDurableExecRoutes`.
- Lambda's REST API is spread across a dozen+ date-versioned path prefixes (2015-03-31, 2017-03-31, 2017-10-31, 2018-10-31, 2019-09-25, 2019-09-30, 2020-04-22, 2020-06-30, 2021-07-20, 2021-10-31, 2021-11-15, 2024-08-31, 2025-11-30, 2025-12-01 all appear). gopherstack-l5ir found 4 of these constants carrying a wrong date (tags: 2015-03-31 vs real 2017-03-31; recursion-config: 2024-08-28 vs real 2024-08-31; scaling-config: 2023-10-26 vs real 2025-11-30) that made every op under that prefix unreachable. When adding or auditing any lambda op, verify its date prefix against `httpbinding.SplitURI(...)` in serializers.go directly -- do not assume a "close enough" date is correct, and do not trust an existing constant's date without checking it against the SDK source at least once.
- durable_execution is intentionally NOT wired into Snapshot/Restore (durableExecutionStore isn't touched by persistence.go) — this predates the wire-shape rewrite and is unrelated to it; durable executions were never persisted, only cleared on Reset (lifecycle.go's `b.durableExecs.reset()`). Not flagged as a bug: no entry point exists to repopulate FunctionArn/DurableConfig/InputPayload after a restore anyway (see durable_execution family note above), so persisting the store today would only round-trip empty shells.
- `ListLayers` and `ListLayerVersions` summary narrowing: `LayerVersion.Content` was previously populated on `ListLayers` and `ListLayerVersions` responses. In `aws-sdk-go-v2/service/lambda@v1.101.2`, `types.LayerVersionsListItem` does not contain `Content` (only `GetLayerVersion` / `PublishLayerVersion` returns `Content`). Fixed: `ListLayers` and `ListLayerVersions` omit `Content`.


## 2026-08-23: pagination bug sweep (ListLayerVersions, ListProvisionedConcurrencyConfigs, ListCodeSigningConfigs, ListFunctionsByCodeSigningConfig)

Discovered while auditing the pagination bug class found in medialive.
`handleListLayerVersions`, `handleListProvisionedConcurrencyConfigs`,
`handleListCodeSigningConfigs`, and `handleListFunctionsByCodeSigningConfig`
all ignored the real `Marker`/`MaxItems` request members (lambda@v1.101.2:
`ListLayerVersionsInput`, `ListProvisionedConcurrencyConfigsInput`,
`ListCodeSigningConfigsInput`, `ListFunctionsByCodeSigningConfigInput`) and
always returned every item in one unbounded page with no `NextMarker`,
despite `NextMarker` already existing (unused) on all four output structs.
Fixed using the existing `parsePaginationParams` + `pkgs/page.New` +
`lambdaDefaultMaxItems` pattern already used by `ListFunctions`/`ListLayers`
in this package. `ListLayerVersions`, `ListProvisionedConcurrencyConfigs`,
and `ListFunctionsByCodeSigningConfig` are unexported `*InMemoryBackend`
methods (not part of a public interface) but changed return type from a
bare slice to `page.Page[T]`; `go build ./...` confirmed clean, and two
pre-existing test call sites (persistence_test.go, layers_test.go) updated
for the new `ListLayerVersions` signature. Proven with four
`Test*_SDKRoundTrip_Pagination` tests (`list_pagination_ignored_test.go`),
each driving the real SDK client across two 10-item pages of 25 seeded
items and asserting the pages are disjoint; all four fail against the
unfixed handlers (`should have 10 item(s), but has 25`), hand-reverted
and confirmed.

Audited but NOT fixed: `handleListFunctionURLConfigs` also ignores
Marker/MaxItems, but the route is always called with a non-empty
`{name}` path segment, and the per-function code path
(`GetFunctionURLConfig(name)`) can only ever return 0 or 1 items — this
service's data model has no per-qualifier function URL configs, so the
unbounded branch is dead code with zero real blast radius. Not fixed.

## 2026-08-23: DeleteFunction's Qualifier discarded — every delete removed the whole function

Read `serializeOpHttpBindings<Op>Input` directly for `DeleteFunctionInput`
(lambda@v1.101.2 serializers.go:1690,
`awsRestjson1_serializeOpHttpBindingsDeleteFunctionInput`): `FunctionName`
is URI-bound, `Qualifier` is query-bound
(`encoder.SetQuery("Qualifier")`). `handleDeleteFunction`
(`handler_functions.go`) never read the query string at all — it called
`h.Backend.DeleteFunction(name)` unconditionally, so a client asking to
delete one published version (`DeleteFunctionInput{FunctionName,
Qualifier: "2"}`) instead had the entire function deleted: every version,
every alias, every event source mapping. `api_op_DeleteFunction.go`'s doc
comment is explicit: "To delete a specific function version, use the
Qualifier parameter. Otherwise, all versions and aliases are deleted", and
"You can't delete a version that an alias references." The backend already
tracked exactly the state this needed (`b.versionIndex`/`b.versions` for
published versions, `b.aliasesByFunction` for the alias-reference check) —
only `DeleteFunction`'s dispatch ignored the qualifier.

Fixed via the existing `QualifierInvoker`/`QualifierResolver`
optional-extension pattern (`store.go`) rather than changing
`StorageBackend.DeleteFunction`'s existing signature (would have required
touching `services/cloudformation/resources.go:2150`, the one out-of-package
caller, and running `task build-check`): added `QualifierDeleter` with
`DeleteFunctionVersion(name, qualifier string) error`, implemented on
`InMemoryBackend` (`functions.go`). `handleDeleteFunction` now reads
`Qualifier` off the query string; when present it type-asserts
`QualifierDeleter` and calls `DeleteFunctionVersion`, which deletes only the
targeted `b.versionIndex[name][qualifier]` entry (and its `b.versions[name]`
slice element) after checking `b.aliasesByFunction` for a referencing alias
(`ErrVersionReferencedByAlias`, new sentinel → 409 ResourceConflictException)
and rejecting `Qualifier=$LATEST` (`ErrInvalidParameterValue` → 400 — $LATEST
has no separate version resource; omit Qualifier to delete the whole
function). An empty Qualifier still calls the original unqualified
`DeleteFunction` path unchanged. Function tags are only released when the
whole function is deleted (`qualifier == ""`).

`TestDeleteFunction_Qualifier` (`delete_function_version_test.go`) drives
the real `aws-sdk-go-v2` lambda client, table-driven across three cases:
qualified delete removes only the targeted version ($LATEST and the other
version survive, `GetFunctionConfiguration(Qualifier: v1)` now 404s);
qualified delete is rejected with `ResourceConflictException` when an alias
still references that version (and the version survives the rejected
delete); unqualified delete still removes the whole function. Hand-reverted
`handleDeleteFunction` back to its pre-fix unconditional
`h.Backend.DeleteFunction(name)` call: both the "removes only that version"
and "blocked by alias reference" subtests failed exactly as predicted (the
whole function vanished instead of just the targeted version, so
`GetFunctionConfiguration` against the survivor 404'd and the
expected-error assertion against the alias-referenced delete saw no error
at all); restored and confirmed byte-identical via `md5sum`.

**Modelling gaps found in the same header sweep, not implemented**:
`InvokeInput`'s `TenantId` (lambda@v1.101.2 serializers.go:3859,
`awsRestjson1_serializeOpHttpBindingsInvokeInput`) is a real
`X-Amz-Tenant-Id` header for Lambda's multi-tenant-function feature —
gopherstack has no tenant concept anywhere in this service, so this is a
genuine unmodeled feature, not a discarded-but-tracked field; reported, not
attempted. `InvokeInput.DurableExecutionName` (request header) and
`InvokeOutput.DurableExecutionArn` (response header, deserializers.go:8744,
`awsRestjson1_deserializeOpHttpBindingsInvokeOutput`) are likewise never
wired on the `Invoke` path — consistent with, not a new instance of, the
already-documented durable_execution family gap above ("gopherstack has no
StartDurableExecution entry point... this emulator's Invoke path does not
model durable-execution semantics").

Gates: `go build ./...`, `go vet ./services/lambda/...`, `go test -race
-count=1 ./services/lambda/...`, `go fix -diff ./services/lambda/...` (no
diff), `gofmt -l services/lambda/` (no output), `golangci-lint run
./services/lambda/...` (1 finding — `godot` on the new
`DeleteFunctionVersion` doc comment's closing quoted sentence, fixed by
rewording so the comment's last line ends outside the quote; 0 issues after,
no `//nolint` added), `go test ./pkgs/persistence/...` (no persisted struct
changed) all clean. No exported method signature was changed —
`StorageBackend.DeleteFunction` is untouched — so `task build-check` was not
required; `go build ./...` (whole repo) confirmed clean regardless.


## 2026-08-28: UpdateAlias didn't validate FunctionVersion, unlike CreateAlias

gopherstack-huyl (Create-vs-Update precondition sweep). `UpdateAlias`
(versions_aliases.go) set `alias.FunctionVersion = input.FunctionVersion`
unconditionally, so an alias could be repointed at a version number that was
never published — `CreateAlias` validates the target version against
`b.versions[name]` (or accepts `$LATEST`), but `UpdateAlias` had no
equivalent check. lambda@v1.101.2 deserializers.go's
`deserializeOpErrorUpdateAlias` models `ResourceNotFoundException` (the same
code `ErrVersionNotFound` already maps to on the `CreateAlias` path), so the
fix mirrors `CreateAlias`'s `versionInList` check and reuses the existing
sentinel error. `handleUpdateAlias` (handler_versions_aliases.go) previously
had no `ErrVersionNotFound` case at all — added one, matching `handleCreateAlias`'s.
New real-SDK-client proof: `TestUpdateAlias_UnknownVersionSurfacesResourceNotFoundException`
(`$LATEST` still exempted, proven by `TestUpdateAlias_LatestVersionSucceeds`)
in `wire_field_fixes_test.go`; hand-reverted `versions_aliases.go` +
`handler_versions_aliases.go`, confirmed both tests fail
(`ResourceNotFoundException` never surfaced), restored.

## 2026-08-28: PutFunctionScalingConfig invented a flat MaximumConcurrency field (acceptguard)

acceptguard flagged `PutFunctionScalingConfigInput.MaximumConcurrency` (`models.go:130`, read
in `PutFunctionScalingConfig`) as matching no member of any real Input in the module. Confirmed
against lambda@v1.101.2's real shape (`api_op_PutFunctionScalingConfig.go`,
`api_op_GetFunctionScalingConfig.go`, `types/types.go:1614`): the real request nests a
`FunctionScalingConfig *types.FunctionScalingConfig` under the request body key
`"FunctionScalingConfig"`, and that nested type carries `MinExecutionEnvironments`/
`MaxExecutionEnvironments` (both `*int32`) — an unrelated concept (execution-environment
pool sizing for Lambda Managed Instances functions) to the flat concurrency-limit field a
prior version invented. `GetFunctionScalingConfigOutput` is also a different shape than what
gopherstack emulated: `AppliedFunctionScalingConfig`/`RequestedFunctionScalingConfig`/
`FunctionArn` as three top-level members, not a single flat struct.

Fixed by reshaping `FunctionScalingConfig` to the real nested type
(`MaxExecutionEnvironments`/`MinExecutionEnvironments`), `PutFunctionScalingConfigInput` to
nest it under `FunctionScalingConfig`, and adding real `PutFunctionScalingConfigOutput`
(`FunctionState`) and `GetFunctionScalingConfigOutput` (`AppliedFunctionScalingConfig`/
`RequestedFunctionScalingConfig`/`FunctionArn`) types (`models.go`). Backend methods
(`function_settings.go`) now return/accept the real Output/Input shapes directly. The
concurrency-throttling logic in `invocation.go` (`acquireConcurrencySlot`) that previously read
`sc.MaximumConcurrency` now reads `sc.MaxExecutionEnvironments` as its enforcement knob — a
reasonable emulation choice given execution-environment count is the real API's actual
concurrency-shaping lever for this operation, and no other field in the real shape serves an
analogous role.

Proven via a real `aws-sdk-go-v2/service/lambda` client round trip
(`TestPutFunctionScalingConfig_MinMaxExecutionEnvironments`, `wire_field_fixes_test.go`):
`PutFunctionScalingConfig` with `MinExecutionEnvironments`/`MaxExecutionEnvironments`, then
`GetFunctionScalingConfig` asserts both values round-trip through
`AppliedFunctionScalingConfig`/`RequestedFunctionScalingConfig`/`FunctionArn`. Hand-reverted
`function_settings.go`/`invocation.go`/`models.go`/`store_setup.go`, confirmed the test fails
(the real client's `FunctionScalingConfig` was never read; response fields empty), restored.

**Test judgement**: `function_settings_test.go`'s `TestFunctionScalingConfig_PutGet` sent a raw
body of `{"MaximumConcurrency":10}` and asserted it round-tripped — testing the invented field as
correct. Rewrote to send the real wire shape (`{"FunctionScalingConfig":{"MaxExecutionEnvironments":10}}`)
and assert against `AppliedFunctionScalingConfig.MaxExecutionEnvironments`.
`TestScalingConfig_MaximumConcurrency_Enforced`/`TestScalingConfig_ZeroConcurrency_Blocked`
constructed `PutFunctionScalingConfigInput{MaximumConcurrency: &n}` literals directly — updated
to the nested `FunctionScalingConfig{MaxExecutionEnvironments: &n}` shape; the concurrency
enforcement behavior itself (a limit of N blocks the N+1th concurrent invocation) was already
correct and is unchanged, only the field it reads moved.

Known gap noted, not fixed (out of scope for this finding): the real
`PutFunctionScalingConfigInput`/`GetFunctionScalingConfigInput` mark `Qualifier` as a required
member (a version/alias-scoped scaling config), but gopherstack's route
(`/2025-11-30/functions/{name}/function-scaling-config`) has no qualifier segment and the
backend stores one scaling config per function name regardless of qualifier. A real client must
still supply `Qualifier` (client-side SDK validation requires it), and gopherstack silently
ignores it rather than erroring or scoping by it. Worth a follow-up bd issue.

Gates: `go build`, `go vet`, `go test -race -count=1`, `golangci-lint run` — all clean
(`./services/lambda/...`).

### 2026-08-29 -- ERROR PATH sweep (wrong-error-code class)

Extracted ground truth from all 85 `awsRestjson1_deserializeOpError<Op>` switches
in `lambda@v1.101.2/deserializers.go` (REST-JSON, matched via `strings.EqualFold`
against `X-Amzn-ErrorType`/body `__type`) and diffed every literal exception-code
string used across `services/lambda/*.go` (both `errors.go` sentinels and
handler-inline `h.writeError(...)` literals) against both that per-op ground
truth and the 56 real shapes in `lambda@v1.101.2/types/errors.go`.

**Unlike ecs this same sweep, lambda's codes were already disciplined**: of 9
distinct literal exception-name strings hardcoded in handler files (outside the
`errors.go` sentinel table), only `MethodNotAllowedException` isn't a real
Lambda type -- and that one is a router-level HTTP-405 guard on unsupported
path/method combinations, not tied to any operation's error model (a real SDK
client can never trigger it), so it's out of this bug class and untouched.

**2 bugs found and fixed**, both the "two distinct exceptions are both modeled
by this exact op, and gopherstack always emits the wrong one" shape (same as
cloudformation's `DescribeStackInstance` this same sweep):

1. `PutFunctionCodeSigningConfig` (`code_signing.go`): when the function exists
   but the given `CodeSigningConfigArn` doesn't, the backend returned
   `ErrFunctionNotFound` ("ResourceNotFoundException") -- the *function*-not-found
   sentinel -- for the CSC-not-found case too (the handler's own error message
   literally said "Function or code signing config not found", indicating the
   two conditions were known but conflated). This op's own deserializer models
   `CodeSigningConfigNotFoundException` as a distinct shape from
   `ResourceNotFoundException`; fixed the backend to return
   `ErrCodeSigningConfigNotFound` for this branch and the handler to map it to
   the correct wire code.
2. `GetProvisionedConcurrencyConfig` (`concurrency.go`/`handler_concurrency.go`):
   the "config not found for this qualifier" branch already used a
   distinctly-named sentinel (`ErrProvisionedConcurrencyConfigNotFound`) but the
   handler mapped it to the generic `ResourceNotFoundException` wire code
   instead of `ProvisionedConcurrencyConfigNotFoundException`, which this op's
   own deserializer models as a separate shape. `DeleteProvisionedConcurrencyConfig`
   uses the same sentinel correctly -- its own deserializer does **not** model
   the specific exception, only `ResourceNotFoundException`, so that call site
   was left unchanged (verified from its own switch, not assumed from the
   sibling).

Pre-existing test asserting the wrong behavior as correct (found and fixed,
same shape as the iam `InvalidAction` test): `provisioned_concurrency_test.go`'s
`TestGetProvisionedConcurrencyConfig/config_not_found` asserted `wantErrType:
"ResourceNotFoundException"`; updated to `"ProvisionedConcurrencyConfigNotFoundException"`.

New tests: `error_code_fixes_lambdasweep_test.go`, both driving the real
`aws-sdk-go-v2/service/lambda` client and asserting via `errors.As` against the
SDK's own typed exception; both confirmed failing against the pre-fix code.

Gates: `go build ./services/lambda/...`, `go vet ./services/lambda/...` and
repo-wide `go vet ./...` (clean except a pre-existing, unrelated
`services/appconfig` failure from a concurrently-edited service), `go test
-race -count=1 ./services/lambda/...` (pass), `golangci-lint run --fix
./services/lambda/...` (0 issues).

## 2026-08-30 enumcheck typed-response-struct extension: 5 findings, all false positives

`cmd/enumcheck` was extended to see an enum value carried on a named
response struct's own composite literal, not only a `map[string]any` entry.
Run against `services/lambda`, it surfaced 5 needs-review findings, all
under an SDK-wide ambiguous wire key ("Status" or "Type" shared by
`OperationStatus`/`ExecutionStatus`/`ProvisionedConcurrencyStatusEnum` or
`KafkaSchemaRegistryAuthType`/`OperationType`/`SourceAccessType` in
`lambda@v1.101.2/types/enums.go`). Hand-checked against each site's true
field: `ProvisionedConcurrencyConfig.Status = "READY"` (legal
`ProvisionedConcurrencyStatusEnumReady`), `DurableExecution.Status =
"RUNNING"` (legal `ExecutionStatusRunning`), `DurableOperation.Type =
"EXECUTION"` (legal `OperationTypeExecution`), `DurableOperation.Status =
"STARTED"` (legal `OperationStatusStarted`), `TracingConfig.Mode =
"PassThrough"` (legal `TracingModePassThrough`). Every value is a real
member of its true single candidate; each only fails the ambiguous-key
tier's "legal in every candidate" check because the other enum(s) sharing
the wire key don't declare that member. No bug found; nothing changed in
this service.

## 2026-08-30 (gopherstack-uox6, value-semantics sweep): event_filter.go, 2 bugs

Audited eventFilterMatches/patternMatchesObject/fieldMatchesRule/operatorMatches
(event_filter.go) -- the FilterCriteria/Filter.Pattern event-pattern matcher shared
by SQS/Kinesis/DynamoDB event source mappings -- against the real AWS Lambda "Filter
rule syntax" comparison-operator table (docs.aws.amazon.com/lambda/latest/dg/
invocation-eventfiltering.html; the pinned SDK's types.go carries no prose for this
family, FilterCriteria.Filters[].Pattern is a bare *string). 2 bugs, both under-
matching:

- `$or` ("Or (multiple fields)" in AWS's own table, example `"$or": [
  {"Location":["New York"]}, {"Day":["Monday"]} ]`) was not special-cased at all --
  patternMatchesObject treated "$or" as a literal record field name, so
  `value["$or"]` was always absent and the clause could never match, silently
  discarding an entire documented operator. Fixed: patternMatchesObject now
  recognizes "$or", evaluating its array of sibling pattern fragments against the
  same value and ORing the results; a non-"$or" sibling key in the same object still
  ANDs against it normally.
- `exists`: AWS's own doc states plainly "the Exists operator only works on leaf
  nodes in your event source JSON. It doesn't match intermediate nodes," with a
  worked example (`{"person":{"address":[{"exists":true}]}}` does NOT match even
  though `address` is present, because its value is an object, not a leaf).
  existsMatches previously took only (arg, present bool) and had no way to see the
  field's value, so it matched purely on key-presence -- exists:true incorrectly
  matched an intermediate/nested-object field. Fixed: existsMatches now also takes
  fieldVal and returns false whenever the field is present but its value is a
  map[string]any (an intermediate node), matching the documented example exactly.

Gaps recorded, not fixed (documentation doesn't state these precisely enough to
implement without guessing): the page's own text says "Lambda supports the Amazon
EventBridge rules and uses the same syntax as EventBridge," but the page's
comparison-operator table lists only Null/Empty/Equals/Equals-ignore-case/And/Or/
$or/Not (anything-but)/Numeric/Exists/prefix/suffix -- no `wildcard`, no `cidr`, and
no nested anything-but forms (`{"anything-but":{"prefix":...}}` etc.) appear in that
table, even though EventBridge itself documents them. Whether Lambda's event
filtering actually honors those beyond the table is not stated on this page, so
`wildcard`/`cidr` remain unimplemented (singleOperatorMatches's default case returns
false, i.e. they always fail to match rather than being silently accepted) and a
nested-object arg to `anything-but` still falls through to
`!scalarMatches(...)` (always true, i.e. an unconditional match) rather than being
given real prefix/suffix/equals-ignore-case semantics -- left as-is rather than
fabricated.

New/changed tests (event_filter_test.go, table-driven, same TestLambda_EventFilterMatches
func): +4 cases (2 for $or matching/non-matching/AND-with-sibling, 1 for the
intermediate-node exists fix), all confirmed failing against unmodified code first
(2 actually fail pre-fix: "$or matches when second branch matches" and "exists true
does not match an intermediate object node"; the other 2 new $or cases pass either
way since their expected result is `false` under both the buggy and fixed logic, but
are kept as regression coverage for the AND-with-sibling-key and no-branch-matches
shapes). Assertion count: 26 -> 30 subtests, 0 dropped, all pre-existing cases
unchanged.

Gates: `go build ./services/lambda/...`, `go vet ./services/lambda/...` and repo-wide
`go vet ./...` (clean), `go test -race -count=1 ./services/lambda/...` (pass),
`golangci-lint run ./services/lambda/...` (0 issues).

## Handler-collision determinism re-audit (2026-08-31, gopherstack-id70)

Re-checked for damage from the handler-resolution defect fixed in
`ef0eef041`. Built the unpatched `cmd/reqfieldscan`/`cmd/reqfielddiff` from
`ef0eef041~1` in a worktree, ran both five times against this package, and
diffed against HEAD.

`cmd/reqfieldscan`: byte-identical across all 5 old runs and HEAD.
`cmd/reqfielddiff`: findings ranged 234-240 across the 5 old runs (234 at
HEAD), 6 op.field keys moving: `CreateFunctionUrlConfig`/`UpdateFunctionUrlConfig`
`.{AuthType,Cors}` and `CreateFunctionUrlConfig.InvokeMode`, all present in
some old (misresolved) run and absent at HEAD. The collision is
`FunctionUrlConfig`/`FunctionURLConfig`: `handleCreateFunctionURLConfig`/
`handleUpdateFunctionURLConfig` (the real handlers) each fold onto a
same-named exported `*InMemoryBackend` method. Read both handler bodies
(`handler_function_urls.go:14,160`): `AuthType` and `Cors` are genuinely
read on both Create and Update; `InvokeMode` is genuinely read on Create.
Over-reporting, safe direction.

**Real bug found and fixed while reading `handleUpdateFunctionURLConfig`
to settle the above** (not itself one of the 6 moved keys -- reqfielddiff
never flagged it, because `UpdateFunctionURLConfigInput` simply had no
`InvokeMode` field to be undeclared against): `UpdateFunctionUrlConfigInput.InvokeMode`
(lambda@v1.101.2 `api_op_UpdateFunctionUrlConfig.go:68`) was never declared
on this package's `UpdateFunctionURLConfigInput` (`models.go`, only had
`Cors`/`AuthType`), so a function URL created `BUFFERED` could never be
switched to `RESPONSE_STREAM` (or back) after creation -- `CreateFunctionUrlConfig`
already supported the field correctly, which is why a spot-check of Create
alone would have said parity was fine. Fixed: added `InvokeMode` to
`UpdateFunctionURLConfigInput`, threaded it through
`handleUpdateFunctionURLConfig` into `(*InMemoryBackend).UpdateFunctionURLConfig`
(new 4th parameter, applied non-destructively like `AuthType`/`Cors`: only
overwrites when non-empty), same pattern as the pre-existing `AuthType`/`Cors`
fields. Single in-package caller of the backend method; no other callers to
fix.

New test `TestUpdateFunctionUrlConfig_InvokeMode`
(`wire_field_fixes_test.go`) drives the real `aws-sdk-go-v2/service/lambda`
client: Create with `InvokeMode: BUFFERED`, Update with
`InvokeMode: RESPONSE_STREAM`, asserts the SDK-decoded `UpdateFunctionUrlConfigOutput`
and a follow-up `GetFunctionUrlConfig` both show `RESPONSE_STREAM`.
Confirmed failing (asserted `BUFFERED`, i.e. the update was dropped)
against the pre-fix code before applying the fix.

Gates: `go build ./services/lambda/...`, `go vet ./services/lambda/...`
(clean), `go test -race -count=1 ./services/lambda/...` (pass, existing
suite unweakened, one new test/3 new assertions added),
`golangci-lint run ./services/lambda/...` (0 issues, no `--fix` used).

## 2026-08-31: parity-targeting method correction re-derivation (gopherstack-6flj/21my)

Queue derivation: real `List*` ops in lambda@v1.101.2 (14 total, lambda has zero
`Describe*` ops) whose full name never appears (case-insensitive, glob-expanded) verbatim
anywhere in this file. Mechanical grep gave 3: `ListCapacityProviders`,
`ListEventSourceMappings`, `ListVersionsByFunction`.

`ListCapacityProviders` field-diffed clean: `types.CapacityProvider` (lambda@v1.101.2
`types/types.go`) has no `Name` member at all (identity is `CapacityProviderArn`-only, real
AWS design, matching this file's existing `UpdateCapacityProvider` URI-label note) --
gopherstack's `CapacityProvider` model carries all 10 real members and none of the
`json:"-"`-internal ones leak onto the wire. Recorded, not fixed (different axis): real
`ListCapacityProvidersInput` declares `Marker`/`MaxItems`/`State` (pagination + a state
filter); `Backend.ListCapacityProviders()` takes no parameters and always returns every
provider on one page, unfiltered -- same "pagination/filter ignored" class already
catalogued elsewhere in this campaign, not a naming bug.

`ListEventSourceMappings` and `ListVersionsByFunction` were NOT clean -- both are the
Get-right/List-wrong sibling shape, and both share the item builder with their respective
singular/publish operations (so the bug reached every caller of that builder, not just the
List op):

1. **`FunctionVersion` (shared by `ListVersionsByFunction`/`PublishVersion`/
   `GetFunction`-by-version) silently dropped 8 real, backend-tracked
   `types.FunctionConfiguration` members that the sibling `FunctionConfiguration`
   type (used by `GetFunctionConfiguration`) already carries correctly:
   `Architectures`/`EphemeralStorage`/`LoggingConfig`/`MasterArn`/`StateReason`/
   `StateReasonCode`/`LastUpdateStatus`/`LastUpdateStatusReason`. Both `fnToVersion` and
   `publishVersion` (`versions_aliases.go`) build `FunctionVersion` directly from a
   `*FunctionConfiguration` that already has every one of these fields populated -- the
   source struct had the data, the conversion never copied it. Fixed: added all 8 fields to
   `FunctionVersion` (`models.go`) with the same json tags `FunctionConfiguration` uses, and
   populated them in both builders. (Two real `types.FunctionConfiguration` members --
   `LastUpdateStatusReasonCode` and several capacity/signing/tenancy fields -- are absent
   from gopherstack's `FunctionConfiguration` too, i.e. a shared gap with no disagreement to
   detect; left as a recorded gap, not fixed this pass. `ReservedConcurrentExecutions`,
   present on gopherstack's `FunctionConfiguration` but not on the real
   `types.FunctionConfiguration` at all, is a separate, pre-existing possible issue on the
   Get side, out of this pass's List-sibling scope -- recorded, not touched.)

   `FunctionVersion` is part of `backendSnapshot` (`persistence.go`'s `Versions
   map[string][]*FunctionVersion`) -- the same struct serves both the wire and the
   persisted shape. The 8 new fields are purely additive (`omitempty`), so
   `TestSnapshotVersionGuard` correctly demanded a golden bookkeeping update rather than a
   version bump; ran with `-update`, confirmed the diff is additive-only, re-ran clean.

   Test: `TestListVersionsByFunction_SiblingFields_RealClient` (`wire_field_fixes_test.go`),
   creates a function with all 8 fields set to distinguishable values via
   `bk.CreateFunction`, publishes two versions, asserts all 8 round-trip through
   `ListVersionsByFunction`'s real SDK client for `$LATEST` and both published versions (3+
   items). Verified failing pre-fix (`Architectures`/`EphemeralStorage` decoded nil/empty).

2. **`ListEventSourceMappings`/`CreateEventSourceMapping`/`GetEventSourceMapping` (all
   sharing `toJSONESMResponse`) never emitted `LastModified`**, despite
   `EventSourceMapping.LastModified` (`event_source_mapping.go`) being real, tracked state
   set at creation. Real `types.EventSourceMappingConfiguration.LastModified` decodes via
   `smithytime.ParseEpochSeconds` on a JSON Number (confirmed against
   lambda@v1.101.2 `deserializers.go`'s
   `awsRestjson1_deserializeDocumentEventSourceMappingConfiguration` case `"LastModified"`)
   -- epoch-seconds, not RFC3339, the same timestamp-format bug class documented elsewhere
   in this campaign. Fixed: added `LastModified float64` to `jsonESMResponse`
   (`event_source_mapping.go`), populated via `awstime.Epoch(m.LastModified)` in
   `toJSONESMResponse`. `golangci-lint run --fix` additionally reordered the struct for `fieldalignment` and, as a
   side effect of that reorder, dropped all three pre-existing `//nolint:lll` directives on
   this struct. That drop was WRONG -- all three lines still exceed 120 characters after
   realignment (128/126/123 chars; the AWS field names themselves are the width, not the
   column position), and a subsequent full `golangci-lint run` (without `--fix`, across all
   three services together) caught the regression: 3 `lll` findings on exactly those lines.
   Restored all three `//nolint:lll // AWS field name` directives by hand; `golangci-lint
   run` back to 0 issues. Recorded here because it is a small but concrete instance of this
   session's own "never trust an artefact's prior verification" mandate applying to a tool's
   own `--fix` output, not just to hand-written notes.

   Recorded, not fixed (different axis, genuine unmodeled gaps):
   `EventSourceMappingArn`/`FilterCriteriaError`/`KMSKeyArn`/`LoggingConfig`/
   `MetricsConfig`/`ProvisionedPollerConfig`/`ScalingConfig`/`StartingPositionTimestamp`/
   `StateTransitionReason` are real `types.EventSourceMappingConfiguration` members with no
   backing state in this backend's `EventSourceMapping` model at all -- each would need new
   accept/store/read wiring, not a field-copy fix.

   Test: `TestListEventSourceMappings_LastModified_RealClient` (`wire_field_fixes_test.go`),
   creates a mapping via the real SDK client, asserts `LastModified` round-trips (non-nil,
   after a pre-call timestamp) on both `CreateEventSourceMapping`'s response and
   `ListEventSourceMappings`. Verified failing pre-fix (`LastModified` decoded nil on
   create).

Protocol: lambda is REST-JSON (`awsRestjson1`, confirmed from `deserializers.go`'s function
prefix) -- no case folding, so any naming mismatch here is a hard failure class.

No wrapper-key mismatches, no hard decode errors/panics, no transpositions, no invented
elements found this pass. Pages fetched: 0 (module cache used throughout).

Gates: `go build ./...` clean; `go vet ./...` clean;
`go test -race -count=1 ./services/lambda/...` clean; `go test -race -count=1
-run TestSnapshotVersionGuard ./pkgs/persistence/` clean (after `-update` refreshed the
additive-only golden, confirmed with `git diff --stat` showing an 8-line addition only);
`golangci-lint run ./services/transfer/... ./services/opensearch/... ./services/lambda/...`
0 issues (one `--fix` pass for `fieldalignment` on `event_source_mapping.go`, scoped to that
file, plus a hand restoration of 3 `nolint:lll` directives `--fix` incorrectly dropped -- see
above). `nolint` directives in files touched this pass: `event_source_mapping.go` has 3
(`//nolint:lll` x3, all pre-existing and now confirmed still necessary). No `nolint`
directives in `models.go`, `versions_aliases.go`, or `wire_field_fixes_test.go`.

## 2026-09-03: resource-leak-focused sweep (gopherstack-9zx), 2 bugs

Five-dimension audit (wire compliance, LocalStack parity, cross-service integration,
performance, resource leaks) with explicit focus on dimension 5 given this package's
long-lived event-source pollers and per-function container lifecycle. Read
`store.go`/`containers.go`/`runtime_api.go`/`invocation.go`/`event_source_poller.go`/
`janitor.go` end to end tracing every goroutine's start/stop and every semaphore's
acquire/release. Both bugs found are in the resource-leak dimension; wire/protocol
compliance was largely spot-checked against this file's existing extensive coverage
rather than re-derived from scratch (see caveat in the final report).

1. **`cleanupTimedOutRuntime` (`containers.go`) dropped cleanup entirely when
   `b.cleanupSem` (cap 64) was saturated.** The two sibling call sites with the
   identical "evict a runtime under `b.mu`, clean it up outside the lock via a bounded
   semaphore" shape -- `lookupOrRegisterRuntime`'s LRU eviction and `UpdateFunction`'s
   runtime eviction -- both fall back to running `cleanupRuntime` inline when the
   semaphore is full, so the container/port/temp-dirs are always released.
   `cleanupTimedOutRuntime` instead had a bare `default: return` on the saturated
   branch: since the timed-out `rt` had *already* been deleted from `b.runtimes` in the
   same function, nothing else in the codebase would ever revisit it, so the container
   was never stopped, the port never released, and `zipDir`/`layerDirs` never removed
   -- a genuine leak of all three, exactly the "concurrency-limit semaphore never
   released on error paths" class this audit was scoped to look for. Fixed to match
   the other two call sites' inline fallback.

2. **A genuine async-invocation timeout never reached the function's DLQ/on-failure
   destination, and was never retried.** `runAsyncInvocationRetryLoop` (`invocation.go`)
   treated `waitForAsyncResult`'s `ok=false` return (container never responded within
   `timeout+containerResponseGracePeriod`) as an unconditional `return` -- skipping
   both the retry loop (ignoring `MaximumRetryAttempts` entirely, even on attempt 0)
   and the terminal `dispatchAsyncOutcome` call that delivers to
   `DeadLetterConfig`/`DestinationConfig.OnFailure`. Verified against AWS's own docs
   (docs.aws.amazon.com/lambda/latest/dg/invocation-async-error-handling.html):
   "Function errors include errors returned by the function's code and errors returned
   by the function's runtime, such as timeouts" -- and "To capture records of failed
   invocations (such as timeouts or runtime errors), create an on-failure destination."
   A real client publishing an async function whose container hangs would see the
   event silently vanish with no DLQ/destination record and no retry, instead of the
   documented retry-then-deliver behavior. Fixed by folding the timeout case into the
   same `isError` path already used for a runtime-reported `/error` result, so a
   timeout is now retried (subject to `MaximumRetryAttempts`) and, once retries are
   exhausted, reaches the destination/DLQ with `functionError: "Unhandled"`.

   Known related limitation, not fixed (deeper architecture question, out of this
   fix's scope): a retry scheduled after a timeout re-enqueues onto the *same*
   `runtimeServer` whose runtime `cleanupTimedOutRuntime` just evicted, rather than
   re-resolving a fresh container via `getOrCreateRuntime` -- so each retry attempt is
   guaranteed to also time out (burning a full `timeout+grace` per attempt) rather than
   potentially succeeding on a fresh execution environment the way real AWS's retry
   would. The end state (eventual destination/DLQ delivery) is now correct; only the
   retry attempts' chance of succeeding is not. This pre-existing "retry reuses the
   same runtimeServer" design applies equally to plain function-error retries and was
   not introduced or changed by this fix.

Both regression tests drive the real bug via existing repo helpers
(`trackingDockerAPI`/`fakeAsyncDelivery`) rather than new mocks:
`TestCleanupTimedOutRuntime_SemSaturated_StillCleansUp` (`container_cleanup_test.go`)
saturates `b.cleanupSem` via a new `FillCleanupSem` export helper and a new
`CleanupTimedOutRuntimeForTest` export wrapper, then asserts the container is still
stopped; `TestEnqueueAsync_TimeoutDeliversToFailureDestination` (`async_invoke_test.go`)
starts a runtime server that never answers `/next` and asserts the configured
`OnFailure` destination is eventually invoked. Both confirmed failing against the
pre-fix code (hand-reverted via `git show HEAD:<path>`, not `git stash`, to avoid
disturbing a concurrent agent's uncommitted work elsewhere in the worktree) and passing
after; restored.

No other bugs found this pass. Also reviewed, no bug found: `enqueueAsyncInvocation`'s
fast/slow-path split and `asyncEnqueueWaiters` bound; `dispatchInvocationLog`'s
`logSem`; `EventSourcePoller`'s single-goroutine-for-the-whole-service design
(`sweepStaleIterators` correctly bounds `shardIterators`/`sqsBatchBuffers` growth on
delete); `Close()`'s poller-cancel + URL-server + runtime + `asyncWG.Wait()` shutdown
sequencing; `handleInvoke`'s status codes (202 Event, 204 DryRun,
X-Amz-Function-Error/X-Amz-Executed-Version/X-Amz-Log-Result headers) against
`awsRestjson1_deserializeOpHttpBindingsInvokeOutput`/`...DocumentInvokeOutput`
(lambda@v1.101.2 deserializers.go:8744-8793) -- `StatusCode` is read verbatim from the
HTTP response and all four headers are read exactly as this package sets them, no
mismatch.

FIXED (gopherstack-neiq, 2026-09-08): the observation below was correct on the
mechanism but the follow-up ("root-causing which specific test(s) leave an idle
connection open ... is a separate, broader change") turned out to be tractable.
`http.DefaultClient.Do` (`iam_enforcement_test.go:166`,
`handler_runtime_test.go:290,442,471,489,895`) and zero-Transport
`&http.Client{Timeout: ...}` literals (`handler_runtime_test.go:757`,
`store_test.go:696,787,854`) all shared `http.DefaultTransport`'s idle-connection
pool; response bodies were closed correctly but the parked
`persistConn.readLoop`/`writeLoop` (client side) and `(*conn).serve` (server side,
observed in this pass's own reproductions) goroutines raced `TestMain`'s
`goleak.VerifyTestMain` sample. Fixed by giving every such test its own
`http.Client{Transport: &http.Transport{}}` via a new `newHTTPClient(t, timeout)`
helper (`test_helpers_test.go`) that registers `t.Cleanup(c.CloseIdleConnections)`;
`iam_enforcement_test.go` uses `srv.Client()` instead (idiomatic since an
`httptest.Server` is already in play) -- confirmed by reading
`net/http/httptest/server.go` that `Server.Close` (already deferred via
`t.Cleanup(srv.Close)`) calls `s.client.Transport.CloseIdleConnections()` whenever
`s.client` is non-nil, so no extra close was needed there. Purely a client
construction swap -- no test assertion changed.

Verified with process-level repeat runs (each iteration a separate `go test`
process, since the leak is about process teardown): before the fix, 3/25 runs
(12%) failed on a genuine `goleak` leaked-goroutine report; after the fix, 0/30
runs failed on `goleak` (30 clean). The remaining flakiness this pass's own
baseline turned up -- a pre-existing, unrelated data race in
`(*mockBackend).InvokeFunction` (`handler_test.go:110`, unguarded
`m.invokeCount++` raced across `TestExtractOperation_SDKRouteTable`'s parallel
subtests, 4/30 post-fix runs) and one `bind: address already in use` port
collision -- are untouched by this fix and confirmed present in the unfixed
baseline too; out of this issue's scope, flagged for a follow-up issue.

The issue's suspected explanation for the branch's reported higher rate (60% vs
28% on main, "several hundred lines of new tests ... widening goleak's sampling
window") does NOT hold up under same-session remeasurement: this pass's own
`goleak`-only rate was 3/25 (12%) on this branch and 4/20 (20%) on `origin/main`
-- comparable, with main if anything higher, the opposite direction the
hypothesis predicts. The branch's new test files were confirmed (via `grep`) to
add zero new HTTP client/server call sites, and the branch's total `_test.go`
line count (23,762 -> 24,106) is only a 1.4% increase -- too small to plausibly
double a sampling-window-width effect even if that mechanism were real. The
60%/28% figures do not reproduce; environmental run-to-run variance (this VM's
load at measurement time) is the more likely explanation, not a structural
branch effect. Refuted, not confirmed.

Gates: `go build ./...`, `go vet ./services/lambda/...`, `gofmt -l services/lambda/`
(no output), `golangci-lint run ./services/lambda/...` (0 issues), `go test -race
-count=1 ./services/lambda/...` (0/30 goleak failures after the fix; see above for
the 4 unrelated pre-existing failures).

## 2026-09-06: Code.ImageUri never resolved against ECR (gopherstack-vrpy)

Confirmed real AWS validates an Image package-type function's `Code.ImageUri` at
`CreateFunction`/`UpdateFunctionCode` time, not only at pull time: a nonexistent
repository or tag is rejected immediately with `InvalidParameterValueException`
("Source image \<uri\> does not exist. Provide a valid source image."), reproduced
in multiple public bug reports (e.g. aws/aws-cdk#24648, aws/aws-sdk-go#3736). The
issue's own "possibly structural" caveat does not hold.

Added an optional cross-service seam, following `services/networkmanager`'s
`EC2Resolver` pattern exactly: `ECRResolver` (`crossservice.go`, one method,
`ResolveImage(imageURI string) bool`), a `SetECRResolver` setter and `ecrResolver`
field on `InMemoryBackend` (`store.go`), and an `ImageURIResolver` optional
extension of `StorageBackend` (alongside the existing `QualifierResolver` etc.)
that `Handler.validateImageURIResolves` type-asserts `h.Backend` against before
accepting a Image-type `CreateFunction`/`UpdateFunctionCode` call
(`handler_functions.go`). A nil resolver -- the default, and every existing test's
backend -- accepts every `ImageUri` unvalidated, matching this repo's convention
for unwired cross-service checks and preserving every pre-existing test that
creates an Image function with an arbitrary `ImageUri` like `"x"`.

**Not wired up**: internal/app/cli.go is out of scope for this pass (owned by a concurrent
agent). Wiring needs a `wireLambdaECR(lambdaReg, ecrReg service.Registerable)`
function mirroring `wireLambdaS3`/`wireLambdaCWLogs`, plus an adapter type (e.g.
`lambdaECRResolverAdapter`) whose `ResolveImage(imageURI string) bool` parses the
account/region/repository/tag-or-digest out of the ECR-style URI and calls
`services/ecr`'s already-exported `InMemoryBackend.DescribeImages(ctx, repositoryName,
[]ImageIdentifier{...})`, returning `true` only on a nil error. No changes needed in
services/ecr itself -- `DescribeImages` already returns `ErrRepositoryNotFound`/
`ErrImageNotFound` for exactly this check. Call site: alongside the other
`wireLambda*` calls in internal/app/cli.go's service-wiring sequence.

Regression tests (`ecr_resolver_test.go`): a fake `ECRResolver` proves both
directions (unknown image rejected with `InvalidParameterValueException` and not
persisted; known image accepted) for both `CreateFunction` and
`UpdateFunctionCode`, plus a no-resolver-wired test documenting the accept-all
default is unchanged. Each guard was neutered individually and confirmed to make
exactly its own regression test fail (and no others).

## 2026-09-08: Invoke reached the backend on a rejected header (gopherstack-3t96, P2) -- found and fixed

Part of the sweep following elasticache (gopherstack-8haq, P1), pinpoint (gopherstack-246v),
and apigatewayv2 (gopherstack-wsvb, P1). `validateInvocationHeaders` (handler_invocation.go:18)
rejected an invalid `X-Amz-Invocation-Type` or `X-Amz-Log-Type` header by writing the 400 via
`h.writeError` and returning that call's result, which is nil after a successful write.
`handleInvoke` stored that nil in `valErr` and tested `if valErr != nil`, which never fired, so
the function was invoked anyway and a second response (the invocation result) was written on top
of the already-committed 400.

**Tests first.** Added `invokeCount` to `mockBackend` (handler_test.go) -- incremented on every
`InvokeFunction` call -- and two new `TestInvoke` cases, `invalid_invocation_type_not_invoked` and
`invalid_log_type_not_invoked`, asserting `bk.invokeCount == 0`, not just the response status: no
pre-existing test covered either rejection branch at all (only valid `Event`/`DryRun` values were
exercised). Confirmed both FAIL against unmodified code (verbatim, `go test ./services/lambda/...
-run TestInvoke`):

```
{"level":"ERROR","msg":"echo: response already written to client"}
    handler_test.go:785:
        Error:      Not equal:
                    expected: 0
                    actual  : 1
        Test:       TestInvoke/invalid_invocation_type_not_invoked
        Messages:   a rejected invocation header must not reach the backend
    handler_test.go:789:
        Error:      Received unexpected error:
                    invalid character '{' after top-level value
        Test:       TestInvoke/invalid_invocation_type_not_invoked
--- FAIL: TestInvoke/invalid_invocation_type_not_invoked (0.00s)
--- FAIL: TestInvoke/invalid_log_type_not_invoked (0.00s)
```
The second failure is the double write corrupting the wire body: the mock's `{"answer":42}`-shaped
result (for `request_response`-style success) got concatenated onto the already-written 400 JSON,
so the response body was no longer valid JSON on its own -- worse than a clean second response,
since a real client's JSON decoder chokes on it outright rather than seeing a plausible-but-wrong
payload.

Fixed with the pinpoint raw-unwritten-error pattern: `validateInvocationHeaders` no longer writes;
it returns one of two new unexported static errors (`errInvalidInvocationType`, `errInvalidLogType`,
handler_invocation.go), and `handleInvoke` maps any non-nil error to `InvalidParameterValueException`/
400 via `h.writeError(c, http.StatusBadRequest, "InvalidParameterValueException", valErr.Error())`
and writes exactly once. `errname`/`err113` (this repo's golangci-lint config) require these as
static package-level sentinels, not inline `errors.New` at each call site.

Neuter-verified by reverting `handleInvoke`'s call site back to bare `return valErr` (in effect a
"forgot the write" regression, distinct from the original bug but on the same guard) and separately
back to the exact original write-then-return-nil shape: both still compile, and the latter
reproduces the `expected 0 actual 1` failures above verbatim.

Swept the rest of the package for the same shape (a `*echo.Context`-taking helper whose result is
stored and re-checked by a caller, rather than the handler's own final `return h.writeError(...)`):
the seven `validate*` helpers in handler_functions.go (`validateQualifier`,
`validateCreateFunctionInput`, `validateSnapStartInput`, `validateEphemeralStorageInput`,
`validateMemoryAndTimeout`, `validateImageURIResolves`, `validateCreateFunctionCode`) already use a
different, safe convention: they return `bool` and explicitly discard `h.writeError`'s result
(`_ = h.writeError(...)`; return `false`), so their callers' `if !h.validateXxx(...) { return nil }`
checks are not fooled by a nil error value. `dispatchSpecialRoutes` (handler_dispatch.go:552)
returns `(bool, error)` but is a pure pass-through dispatcher whose result is Echo's own terminal
handler return, never stored and re-checked. No other instance found.

`go test -race ./services/lambda/...` and `golangci-lint run ./services/lambda/...` both clean
after the fix. Full `go test ./services/...` also green (see gopherstack-3t96's cross-service
report for the combined blast-radius run covering lambda, securityhub, and organizations).

## 2026-09-09: mockBackend.InvokeFunction data race (gopherstack-cedf, P2) -- test-only, found and fixed

`(*mockBackend).InvokeFunction` (handler_test.go:104) did `m.invokeCount++` and then read
`m.functions[name]` while holding no lock, the sole outlier among the struct's methods --
every sibling (`CreateFunction`, `GetFunction`, `ListFunctions`, `DeleteFunction`,
`UpdateFunction`) takes `m.mu` correctly. `TestExtractOperation_SDKRouteTable`
(handler_paths_sdk_diff_test.go) shares one `mockBackend` across its parallel subtests and
drives one of them through the invoke path, so concurrent subtests raced on `invokeCount`.
Pre-existing and unrelated to any recent change; first surfaced (4/30 runs) by the
gopherstack-9zx goleak-fix pass's own baseline measurement, tracked separately as this issue.

**Test first.** Added `TestMockBackend_InvokeFunction_ConcurrentAccess` (handler_test.go): 50
goroutines call `InvokeFunction` on one shared `mockBackend`, joined by a `sync.WaitGroup`, then
the final count is asserted -- a deterministic reproducer rather than relying on the existing
parallel subtests to happen to interleave. Confirmed failing against the unmodified method,
verbatim (`go test -race -count=1 -run TestMockBackend_InvokeFunction_ConcurrentAccess
./services/lambda/...`):

```
==================
WARNING: DATA RACE
Read at 0x00c000144170 by goroutine 47:
  github.com/blackbirdworks/gopherstack/services/lambda_test.(*mockBackend).InvokeFunction()
      /home/agbishop/gopherstack/services/lambda/handler_test.go:110 +0x9a
  github.com/blackbirdworks/gopherstack/services/lambda_test.TestMockBackend_InvokeFunction_ConcurrentAccess.func1()
      /home/agbishop/gopherstack/services/lambda/handler_test.go:825 +0xd9

Previous write at 0x00c000144170 by goroutine 45:
  github.com/blackbirdworks/gopherstack/services/lambda_test.(*mockBackend).InvokeFunction()
      /home/agbishop/gopherstack/services/lambda/handler_test.go:110 +0xb2
  github.com/blackbirdworks/gopherstack/services/lambda_test.TestMockBackend_InvokeFunction_ConcurrentAccess.func1()
      /home/agbishop/gopherstack/services/lambda/handler_test.go:825 +0xd9
==================
--- FAIL: TestMockBackend_InvokeFunction_ConcurrentAccess (0.00s)
    testing.go:1865: race detected during execution of test
FAIL
```
20/20 separate process runs failed pre-fix (reliable, not occasional).

Fixed by taking `m.mu.Lock()` with a deferred `Unlock()` at the top of `InvokeFunction`, matching
its siblings -- it both writes `invokeCount` and reads `m.functions`, so the write lock is
required, not `RLock`. The method has several early returns, so the deferred-unlock shape (not a
manual unlock before each return) is what keeps every path covered.

Line 785's `assert.Equal(t, 0, bk.invokeCount, ...)` (in `TestInvoke`, unrelated to the shared-
backend race above -- each `TestInvoke` subtest gets its own `mockBackend` via `newHandler`) still
read the field directly with no lock: locking inside `InvokeFunction` alone does not make an
external, unlocked read of the same field race-free against any in-flight call. Added a locked
accessor, `(*mockBackend).InvokeCount() int` (`m.mu.RLock`/`RUnlock`), and pointed line 785 at it.
Grepped the rest of the package for other direct field access on `mockBackend`: every `bk.functions[...]
= ...` setup call (handler_test.go, invocation_test.go) runs synchronously in a subtest's own
`setup`/`setupMock` callback before the handler is invoked, against a `mockBackend` not shared with
any other goroutine -- no lock needed there. `TestHandleInvokeWithResponseStream_EventStreamEncoding`
(invocation_test.go:568-572) already wraps its direct `mb.functions[...]`/`mb.invokeResult` writes in
`mb.mu.Lock()`/`Unlock()`; left as-is.

No pre-existing assertion was weakened or removed -- line 785 still checks the same invariant
(a rejected invocation header must never reach the backend), just through a locked accessor.

Gates after the fix: `golangci-lint run ./services/lambda/...` 0 issues; 25 separate process
invocations of `go test -p 1 -race -count=1 ./services/lambda/...` (a shell loop, not
`-count=25`), 0/25 failures.

## 2026-09-12 (gopherstack-n3zi -- first typed-client coverage)

lambda: 45/85 (52.9%) -> 76/85 (89.4%) typed-covered (40 -> 9 uncovered),
31 ops newly covered, `realclient_config_and_invocation_test.go` added (one outer
`t.Parallel()` test, 13 subtests covering every named priority family:
permissions, aliases, code signing configs, concurrency, event invoke
config, function URL configs, account settings, layers, recursion config,
runtime management config, invoke (dry-run + legacy async; see below),
invoke-with-response-stream, event source mapping update). **Three real
bugs found and fixed**:

1. `GetFunctionConcurrency` 404'd with `ResourceNotFoundException` when a
   function had no reserved-concurrency configuration set, but real
   `GetFunctionConcurrencyOutput` documents no such error for this state --
   `ReservedConcurrentExecutions` is simply an optional field that comes
   back null. A real client's `GetFunctionConcurrency` on any function in
   its default (no-reservation) state always failed instead of decoding
   `nil`. Fixed to return 200 with the key omitted; three pre-existing
   tests that encoded the wrong 404 expectation (`TestGetFunctionConcurrency`,
   `TestConcurrency_PutGetDelete`, `TestDeleteFunction_ClearsSideState`)
   corrected to the real semantics, not weakened.

2. STRUCTURAL, HIGH BLAST RADIUS: the entire `FunctionEventInvokeConfig`
   family (Put/Get/Update/Delete/List, 5 ops) was completely unreachable by
   any real SDK client. `lambdaFunctionPrefixes`/`lambdaPathPrefixes`
   (handler_paths.go) had `lambda2019PathPrefix = "/2019-09-30/functions"`
   (the real date for `GetFunctionConcurrency`/provisioned-concurrency) but
   no entry at all for `/2019-09-25/functions` -- the real, distinct date
   for this whole family (confirmed against each op's own
   `awsRestjson1_serializeOp*FunctionEventInvokeConfig*`, lambda@v1.107.0
   serializers.go), five days off. Every real request 404'd before even
   reaching lambda's own router (`isLambdaPath` didn't recognize the path).
   Fixed by adding `lambda2019EventInvokeConfigPathPrefix` and registering
   it in both prefix tables.

3. `InvokeWithResponseStream` never read `X-Amz-Invocation-Type` at all
   (a real, optional header supporting `RequestResponse`/`DryRun`, same
   binding as plain `Invoke` -- confirmed against
   `awsRestjson1_serializeOpHttpBindingsInvokeWithResponseStreamInput`) --
   a `DryRun` request from a real client always ran a full invocation
   instead of validating only. Fixed to honor the header and return 204
   immediately for `DryRun`, matching `Invoke`'s existing behavior.

Remaining 9 uncovered ops are the entire `DurableExecution` family
(CheckpointDurableExecution, GetDurableExecution/-History/-State,
ListDurableExecutionsByFunction, SendDurableExecutionCallback{Success,
Failure,Heartbeat}, StopDurableExecution) -- not a named priority family
for this slice, deliberately not attempted; the wire shapes were already
rewritten and field-diffed in an earlier pass (see the `durable_execution`
family note above), so this is a coverage gap only, not a suspected bug.
Real `RequestResponse`-type `Invoke`/`InvokeWithResponseStream` (i.e. an
actual container execution, not `DryRun`) could not be typed-covered in
this unit-test harness either: this backend requires a real Docker
port allocator (`b.portAlloc`/`b.docker`), which every other unit test in
this package also deliberately constructs as `nil` ("no real HTTP servers
in unit tests") -- genuine sync execution is `test/integration`'s job, out
of scope for this pass.

Gates: `go build ./...` (whole module, clean), `go vet`,
`golangci-lint run --new-from-rev=HEAD` (0 issues), `go test -race
-count=1` (all pass, including the three corrected pre-existing tests).
`pkgs/persistence`'s `TestSnapshotVersionGuard` clean (no persisted-struct
fields changed by any of the three fixes). No version bump.

## 2026-09-12 (gopherstack-n3zi)

Drove the entire `DurableExecution` family (9 ops named as the prior entry's
remaining coverage gap above) through the real aws-sdk-go-v2 client for
the first time (`realclient_durable_execution_test.go`, 3 subtests: checkpoint
lifecycle, callbacks, list-by-function). `CheckpointDurableExecution` is
the only creation path available outside a real Docker `Invoke`, used as
documented rather than a fabricated backdoor.

**One real wire-shape bug, found and fixed**: `StopDurableExecutionInput.Error`
and `SendDurableExecutionCallbackFailureInput.Error` are each the
request's entire top-level JSON body (confirmed against serializers.go's
`awsRestjson1_serializeOpStopDurableExecution` /
`-CallbackFailure`, both of which stream
`awsRestjson1_serializeDocumentErrorObject`'s output directly as the
body — `ErrorType`/`ErrorMessage`/etc. at the top level, never wrapped).
Both handlers instead unmarshalled into a `struct{ Error *ErrorObject
}`-shaped wrapper expecting a nonexistent `"Error"` key, so a real
client's `Error` was silently dropped every time; `StopDurableExecution`
always fell back to its generic default `"Stopped"` / "The durable
execution was stopped by StopDurableExecution." message regardless of
what the caller sent. Fixed both handlers to parse the body directly as
`*ErrorObject` (new `isEmptyErrorObject` helper distinguishes a real
client's `{}` no-error body from an actual populated one, preserving the
existing default-message behavior for a bare stop). Two pre-existing
tests (`durable_execution_test.go`'s `TestDurableExecution_StopVariants`
and `TestDurableExecution_CallbackFailure`) had hand-crafted the wrong,
wrapped `{"Error":{...}}` body — only the pre-fix bug made that shape
"work" — corrected to the real unwrapped shape.
`SendDurableExecutionCallbackFailure`'s fix is not independently
observable: `CallbackFailedDetails` is one of the ~19 type-specific Event
`*Details` structs this emulator deliberately never populates (see the
`durable_execution` family note), so the parsed `Error` still has no
response field to surface in — fixed for wire-shape consistency with
`StopDurableExecution`'s identical bug, not because a test can assert a
difference. Hand-reverted `handler_durable_execution.go` and
`durable_execution.go` to `HEAD`, re-ran the new test — reproduced the
exact `"Stopped"` / generic-message failure verbatim — then restored the
fix byte-identical (diffed clean) and reconfirmed passing.

**Accept-and-drop / architecture-gap finding, disclosed in
`items_still_open`, not fixed**: `ListDurableExecutionsByFunction`
permanently returns zero `DurableExecutions` for any function on this
backend. Root cause: `DurableExecution.FunctionARN` (durable_execution.go)
is declared and read (`matchesListFilter`) but never assigned anywhere in
the package — confirmed by grepping every `FunctionARN` reference in
services/lambda, all reads, zero writes. `CheckpointDurableExecution`,
the only creation path, carries no function identity in its request at
all (`DurableExecutionArn` alone, deliberately treated as
"client-opaque, server-never-parses-structure-from-it" per
`deriveDurableExecutionName`'s own doc comment), so there is nothing to
derive `FunctionARN` from without the same Invoke-entry-point rewiring
the existing `durable_execution` family note already defers as
out-of-scope. The op still round-trips correctly through the real SDK
(empty list, no decode error) — proven in this slice's `list by function`
subtest — so this is a functional/architecture gap, not a wire-shape bug;
added to `items_still_open` since it was previously undisclosed there
(the family note only covered `GetDurableExecutionOutput.FunctionArn`
being empty on one execution, not that the List op can never match any).

Gates: `go build ./...` (whole module, clean). `go vet` clean. `go test
-race -count=1 ./services/lambda/...` clean (including the two corrected
pre-existing tests). `golangci-lint run --new-from-rev=HEAD` 0 issues
(one justified `//nolint:exhaustive` on a 2-case switch over
`types.EventType` in the new test — that op family produces ~20 real
enum values, only 2 are relevant here). `go run ./cmd/paritylint`: 0 FAIL
throughout. No `snapshot_inventory.json` changes (durable_execution is
not wired into persistence — pre-existing, documented in Notes above).
No version bump.

## reqfielddiff slice 4 (2026-09-12, bd gopherstack-xhu2t)

Worked all 26 tier-1 findings from `cmd/reqfielddiff -dir lambda`. This
service is restjson1; every finding below was checked against the pinned
`aws-sdk-go-v2/service/lambda@v1.107.0` serializer to confirm whether the
field is httpQuery/httpLabel/httpHeader or body before deciding where (and
whether) it should be read.

**21 false positives**, two distinct shapes:

- Query-param blind spot (gopherstack-99nj): `GetDurableExecution.IncludeExecutionData`,
  `GetDurableExecutionHistory.IncludeExecutionData`/`.MaxItems`/`.ReverseOrder`,
  `GetDurableExecutionState.MaxItems`, `ListDurableExecutionsByFunction.MaxItems`/`.ReverseOrder`
  are all httpQuery per the SDK serializer, and this package reads them via
  `c.Request().URL.Query().Get(...)`/`parsePaginationParams(c.Request())`
  (`handler_durable_execution.go`, `handler_functions.go`) -- a different
  literal shape from `c.QueryParam` but the same class of tool blind spot.
- httpHeader binding, already read from the exact header: `Invoke.InvocationType`
  (`X-Amz-Invocation-Type`, `handler_invocation.go:257`) and
  `InvokeWithResponseStream.InvocationType` (same header,
  `handler_invocation.go:257`, with its own comment citing the serializer).
- Plain tool misses on already-declared-and-applied body fields (type
  mismatch likely confuses the detector -- `int`/`bool` here vs `*int32`/`*bool`
  on the real SDK): `CreateEventSourceMapping`/`UpdateEventSourceMapping`'s
  `BatchSize`/`Enabled`/`MaximumBatchingWindowInSeconds`/`MaximumRecordAgeInSeconds`/
  `MaximumRetryAttempts` (event_source_mapping.go, handler_event_source_mappings.go),
  `PutFunctionRecursionConfig.RecursiveLoop`, `PutRuntimeManagementConfig.UpdateRuntimeOn`.

**3 dropped parameters fixed** (all restjson1 body fields):

- `CreateEventSourceMapping.KMSKeyArn`/`UpdateEventSourceMapping.KMSKeyArn`
  -- decoded nowhere; `EventSourceMapping` had no field for it at all. Added
  `EventSourceMapping.KMSKeyArn`, threaded through
  `CreateEventSourceMappingInput`/`UpdateEventSourceMappingInput`/`applyESMUpdate`,
  and echoed on `jsonESMResponse` (`KMSKeyArn`, matching
  `types.EventSourceMappingConfiguration.KMSKeyArn`). Observable via
  Create/Update's own response and a follow-up `GetEventSourceMapping`.
- `UpdateFunctionCode.S3ObjectStorageMode` -- decoded nowhere. Added
  `FunctionConfiguration.S3ObjectStorageMode` (internal bookkeeping,
  `json:"-"`, defaults to `COPY` when omitted per the documented default)
  and a new `FunctionCodeLocation.ResolvedS3Object`/`ResolvedS3Object`
  struct (matching the real, optional `types.ResolvedS3Object` --
  S3Bucket/S3Key -- populated only in `REFERENCE` mode, confirmed against
  `types.FunctionCodeLocation`). `UpdateFunctionCodeOutput` itself carries
  no `Code` member on the real API (it is `FunctionConfiguration`-shaped,
  not `GetFunctionOutput`-shaped), so the fix is observable via a follow-up
  `GetFunction` only, not on Update's own response -- confirmed by hand
  against `api_op_UpdateFunctionCode.go`'s output field list before writing
  the test this way, not assumed.

**2 recorded as gaps tied to a single existing, already-disclosed root
cause** (extended `items_still_open`'s existing entry rather than
duplicating it): `Invoke.DurableExecutionName` (an httpHeader,
`X-Amz-Durable-Execution-Name`, read nowhere -- Invoke has zero
durable-execution awareness, and `InvokeOutput.DurableExecutionArn` doesn't
exist anywhere in this package's response shape) and
`ListDurableExecutionsByFunction.Qualifier` (httpQuery, unobservable
because `DurableExecution.Version` is declared but never assigned, for the
identical "no Invoke entry point" reason `PARITY.md` already documents for
`ListDurableExecutionsByFunction`'s `FunctionARN` gap). Both would require
the same out-of-scope Invoke rewiring already deferred there -- not
standalone one-field fixes.

Proof: `realclient_event_source_mapping_kms_test.go`, driving the real
`aws-sdk-go-v2/service/lambda` typed client (`newTestLambdaClient`, shared
with `realclient_durable_execution_test.go`).

Gates: `go build ./services/lambda/...`, `go vet ./services/lambda/...`,
`go test -race -count=1 ./services/lambda/...`, `golangci-lint run
--new-from-rev=HEAD ./services/lambda/...` (0 issues). No persisted-struct
field changed (`EventSourceMapping.KMSKeyArn`/
`FunctionConfiguration.S3ObjectStorageMode` are both new fields on structs
already in the persistence snapshot -- see gate results below for the
`pkgs/persistence` inventory rows added), no version bump. `go build
./...`/`go vet ./...` at repo root currently fail, but only in
`services/quicksight` (`GetDashboardEmbedURL` arity mismatch) -- confirmed
via `git status` as a concurrent sibling agent's uncommitted in-progress
edit (16 modified quicksight files), not touched by this pass.

## 2026-10-01: hot reloading from a local directory (gopherstack-ncos0)

LocalStack-compatible (docs.localstack.cloud/aws/tooling/lambda-tools/hot-reloading/):
`Code{S3Bucket: "hot-reload", S3Key: "<absolute dir>"}` on CreateFunction/UpdateFunctionCode
bind-mounts that directory read-only at `/var/task`; `$VAR`/`${VAR}` placeholders in S3Key are
expanded and the result must be absolute. Relative paths, `..` segments, missing paths and
non-directories are rejected with InvalidParameterValueException.

- Change detection: stat-only fingerprint (path/size/mtime/mode) checked on invoke, at most once per
  `LAMBDA_HOT_RELOAD_INTERVAL_MS` (default 250); a change recycles the warm container (LocalStack
  documents up to 700ms detection and a runtime restart per change).
- Settings: `LAMBDA_HOT_RELOAD_BUCKET` (default `hot-reload`), `LAMBDA_DISABLE_HOT_RELOAD`
  (LocalStack enables it by default, so this does too).
- GetFunction reports `CodeSha256: "hot-reloading-hash-not-available"`, `CodeSize: 0` (recalled from
  LocalStack's source, not stated in its docs); `Code.Location` stays `s3://hot-reload/<path>`.
- Not modelled: the single-layer limit for hot-reloaded layers; tests prove recycling and the
  read-only mount through a mock Docker API, not a real runtime executing edited code.

Hot-reload hardening (2026-10-01): S3Key is symlink-resolved and rejected under `/`, `/proc`, `/sys`, `/dev`, `/run`, `/var/run`, `/boot`, `/etc`, `/root` and container-engine data dirs; trees containing sockets or device files are refused at create and at every invoke scan.

Hot-reload root allowlist (2026-10-02): after symlink resolution the mount path must lie under a directory in `LAMBDA_HOT_RELOAD_ROOTS` (`os.PathListSeparator`-separated; default the user home dir and `os.TempDir()`), else 400 InvalidParameterValueException. Deliberate deviation from LocalStack, which mounts any absolute path; it resolves CodeQL go/path-injection.

## 2026-10-04: in-process metric inventory (gopherstack-4m1qr)

Invocation metrics (Invocations/Errors/Duration/Throttles) and opt-in event source mapping metrics publish via pkgs/cwmetric (esm_metrics.go; test esm_metrics_test.go, kafka_metrics_internal_test.go).

## 2026-10-04: per-region Lambda (gopherstack-12q3n)

Lambda is region-isolated: each non-home region gets a lazily built sibling Handler and backend via `pkgs/regionpeers` (own functions, versions, aliases, layers, permissions, event source mappings, function URLs, concurrency, durable executions; region-correct ARNs, `AWS_REGION` and function URL host). Siblings share the home container runtime and port allocator and inherit the S3, ECR, DNS, async-destination and log wiring; each runs its own ESM poller and janitor, started with the worker context. The runtime cap `MaxRuntimes` applies per region backend, and the shared runtime pool stays bounded. `InvokeFunction` and `InvokeFunctionWithQualifier` on any backend resolve the function by the ARN region (else the context region), so SNS, SQS ESM, EventBridge, Step Functions, IoT, Firehose, CloudWatch Logs, S3, Cognito and API Gateway reach the function in its own region. The tagging bridge (`TagFunctionByARN`), the resource-policy adapter and CloudFormation resolve by ARN or stack region. Snapshots gain an additive `regions` key only when a sibling exists (no version bump; older snapshots restore). Proof: `TestHandler_MultiRegionIsolation`, `TestHandler_MultiRegionPersistence`, `TestBackend_InvokeResolvesFunctionByARNRegion`, `TestRegionIsolation/lambda`, `TestInitializeServices_SNSInvokesLambdaInARNRegion`, `TestInitializeServices_SQSEventSourceMappingInvokesLambdaInQueueRegion`, `TestInitializeServices_InProcessInvokersResolveFunctionByARNRegion`. Limitation: a Lambda ESM source and function must share a region; the shared container pool is not partitioned per region.

## 2026-10-04 (reqfielddiff tier-1: PutFunctionRecursionConfig / PutRuntimeManagementConfig)

Both required fields were already read (tool false positives: plain strings, not pointers). The real gap was missing validation and a fabricated mode: RecursiveLoop now accepts only Allow/Terminate and UpdateRuntimeOn only Auto/FunctionUpdate/Manual (Manual requires RuntimeVersionArn), each InvalidParameterValueException otherwise. The invocation guard keyed on a non-existent `Deny` value; it now stops a function already present 16 times in its invocation chain unless RecursiveLoop is Allow (`TestRecursiveLoop_TerminatesDeepLoops`, `TestRecursionConfig_RejectsUnknownValues`). The depth of 16 comes from Lambda's recursive-loop documentation, not the SDK.

## 2026-10-05 errcodeaudit note (gopherstack-r3pr)

- Function-URL "Forbidden" is the HTTP 403 body a real AWS_IAM function URL returns for an unsigned or badly signed request; it is not an SDK API error, so no SDK type exists.

## 2026-10-05 (reqfielddiff tier-1/2 pass 8)

ListCapacityProviders honours Marker, MaxItems and State (api_op_ListCapacityProviders.go:29-38; serializers.go query keys); it returned every provider unfiltered. RECORDED: ListFunctionUrlConfigs MaxItems/Marker have nothing to page (one URL config per function). Proof: `TestListCapacityProviders_PagingAndState`.

## 2026-10-05 errcodeaudit needs-review triage (gopherstack-r3pr)

Handled and Unhandled (invocation.go:211,215) are X-Amz-Function-Error header values, not error codes. Forbidden (errors.go:61) is the 403 body of an AWS_IAM function-URL data-plane request, not an API operation.

## 2026-10-05 (zeroguard omitted-vs-zero pass)

UpdateFunctionConfiguration, UpdateFunctionCode and UpdateAlias decode RevisionId as *string: omitted skips the check, an explicit empty value is a PreconditionFailedException (cmd/zeroguard). UpdateFunctionCode ImageUri/S3Bucket/S3Key and UpdateEventSourceMapping FunctionName/UUID rows are selectors with no clear semantics: tool false positives. Proof: `TestUpdate_RevisionIDOmittedVsEmpty`.

## 2026-10-09 (service realism pass)

CreateFunction/UpdateFunctionConfiguration now enforce FunctionName and Role patterns, Role required, reserved env keys (AWS_REGION, AWS_DEFAULT_REGION, _HANDLER, _X_AMZN_TRACE_ID), env key pattern and 4KB limit. CreateAlias rejects all-digit names and a missing version (404, was 500). AddPermission validates Action and StatementId patterns. A non-token List Marker returns InvalidParameterValueException. Duplicate-function and duplicate-statement messages match AWS wording. Role ARN accepts an empty account id (many in-repo fixtures use `arn:aws:iam:::role/x`). Left lenient: State is Active at create (Pending only with an activation delay configured); CreateEventSourceMapping does not verify the SQS source exists.

## 2026-10-10 lifecycle dwell knob

`--lifecycle-lambda-activation` (`LAMBDA_ACTIVATION_DELAY`) and `--lifecycle-lambda-provisioned-concurrency` (`LAMBDA_PROVISIONED_CONCURRENCY_DELAY`) make functions report `Pending` and provisioned concurrency `IN_PROGRESS` before settling; both fall back to `--lifecycle-delay`, default `0s`. Proof: root `TestLifecycleDelayWiring/lambda_*`.

## 2026-10-11 deep realism pass

CreateAlias/UpdateAlias validate weighted routing (unknown additional version -> ResourceNotFound; weight outside 0..1, primary equal to additional, or $LATEST primary -> InvalidParameterValue). PutFunctionConcurrency keeps the account's 100 unreserved executions (InvalidParameterValue). Invoke rejects a non-JSON payload with InvalidRequestContentException. CreateEventSourceMapping: SQS default BatchSize is 10, BatchSize above 10000 (10 for FIFO) or SQS standard above 10 without a batching window is rejected, a duplicate function+source is ResourceConflictException, StateTransitionReason is USER_INITIATED. The SQS poller now reads in chunks of at most 10 (SQS rejects larger MaxNumberOfMessages, so batch sizes above 10 never polled). Left lenient: mapping creation does not verify the source exists.

## Notes (2026-10-20 -- capacity providers, gopherstack-cefu7.71)

The pinned SDK (v1.107.0) has no "MicroVM" operations. The bd title maps to the capacity-provider (Lambda Managed Instances) family: Create/Get/List/Update/DeleteCapacityProvider and ListFunctionVersionsByCapacityProvider, all REST-JSON under /2025-11-30/capacity-providers. State follows the SDK enum: Create returns Pending, the first later observation reports Active, Delete returns the pre-delete snapshot as Deleting. Function CapacityProviderConfig must name an existing provider (ResourceNotFoundException), DeleteCapacityProvider on a provider still referenced by a function or published version is ResourceConflictException, and ListFunctionVersionsByCapacityProvider is derived from real function state (the old test-only seeding helper is gone). Tags on Create are readable through ListTags. Providers are now persisted in the backend snapshot.


## Notes (2026-10-25 -- ESM concurrency and capacity-provider routing, gopherstack-49qct.56)

SQS mappings now invoke the function synchronously (RequestResponse) so a mapping holds its concurrency slot until the function returns; a function error or throttle (reserved concurrency exhausted, TooManyRequestsException) leaves the messages in the queue to reappear after the visibility timeout. `ReportBatchItemFailures` now sees the real response body. Capacity-provider functions are admitted through per-environment slots (`capacity_routing.go`); a missing provider is ResourceNotFoundException and a non-Active provider is ResourceNotReadyException (502). Proof: `esm_sqs_fleet_internal_test.go`, `capacity_routing_internal_test.go` (both fail with the routing disabled).


## Notes (2026-10-31 -- Extensions API, runtimes endpoint, LAMBDA_DOCKER_FLAGS, gopherstack-49qct.82)

Extensions API 2020-01-01 (register, event/next, init/error, exit/error) is served on the per-function runtime port. Source: https://docs.aws.amazon.com/lambda/latest/dg/runtimes-extensions-api.html. INVOKE is fanned out when the runtime takes an invocation; as the docs say, the invoke response returns to the caller without waiting, but the runtime's next Next is held until every subscribed extension calls Next again (bounded by the invocation deadline). SHUTDOWN (reason spindown/timeout/failure, deadlineMs) is sent on environment teardown. The AWS base images only start /opt/extensions under the runtime interface emulator, which is skipped once AWS_LAMBDA_RUNTIME_API is set, so Zip functions whose layers carry executables in extensions/ get an entrypoint wrapper that starts them, and the runtime's first Next waits for them to register (10s init timeout).

LAMBDA_DOCKER_FLAGS / --lambda-docker-flags are tokenised (quotes and backslashes only, never shell-evaluated) into an allow-list: -e/--env, -v/--volume (bind or named; not onto /, /opt, /var/task, /var/runtime, /var/lang; not the docker/podman socket or /; options ro,rw,z,Z,delegated,cached,consistent), --add-host, --dns, --network/--net (not host or container:*), -m/--memory, --cpus, --platform. Everything else (--privileged, --pid, --ipc, --cap-add, --device, --user, --security-opt, ...) is dropped with a warning. Reserved Lambda variables cannot be overridden. Flag semantics: https://docs.localstack.cloud/aws/services/lambda/ (example `-e LOCALSTACK_INIT_LOG_LEVEL=debug`; no other flags documented).

## Primary-source checks (2026-11-13)
- lambda: lambda-runtime-environment.html confirms the 2,000 ms shutdown limit with external extensions; runtimes-extensions-api.html lists register status codes 200, 400, 403 and 500.
- lambda: the {"Runtimes": [...]} response shape and the supported (default), deprecated and all filters were checked against the reference implementation's published custom_endpoints.py.
- Extensions API: the error-type strings in register 4xx bodies (Extension.InvalidExtensionName, Extension.TooManyExtensions, Extension.RegistrationClosed, Extension.AlreadyRegistered, Extension.InvalidEventType) are not published: extensions-api.yaml and runtimes-extensions-api.html give the placeholder Extension.ErrorEnum and status codes 400, 403 and 500 only; SHUTDOWN waits until each extension took the event (up to 2s), not until the process exits
- Telemetry/Logs API: error-type strings and status codes for unknown/late subscribers, internal-extension SHUTDOWN rejection (400 Extension.InvalidEventType) and the tcp://host:port URI form are not published (the AWS docs list only status codes)
- GET /_aws/lambda/runtimes rejects an unknown filter value with an error rather than falling back to the supported list, a deliberate strict choice for a dev endpoint with no AWS counterpart; LOCALSTACK_INIT_LOG_LEVEL and LOCALSTACK_USER do not apply (no init binary), pass them through LAMBDA_DOCKER_FLAGS -e

## 2026-12-14 layer resources, durable pause/resume/delete

- CreateLayer/GetLayer/UpdateLayer/DeleteLayer: layer resources are a persisted table (`layerResources`) beside the version map. A name with versions but no resource is `None` (ListLayers `States=None`; GetLayer/UpdateLayer/DeleteLayer return ResourceNotFoundException, per the SDK docs); CreateLayer on such a name adopts its versions. State is Pending / LastUpdateStatus InProgress until first observed (the next read), then Active / Successful, so UpdateLayer needs no extra wait. DeleteLayer removes the resource, versions, version policies and tags at once and reports Deleting. Layer tags are stored on the resource and served through TagResource/UntagResource/ListTags on the layer ARN. Statuses 202/202/200/202; the error codes are ResourceNotFoundException, ResourceConflictException (duplicate create, update of a non-Active layer) and InvalidParameterValueException (name not `[a-zA-Z0-9_-]{1,140}` or a version ARN). The SDK lists no operation errors, so these are emulator choices.
- PauseDurableExecution/ResumeDurableExecution: a RUNNING execution with an invocation in flight (Invoke-started) becomes PAUSING; when that invocation returns, its outcome is held and the execution becomes PAUSED instead of completing, and ResumeDurableExecution applies the held outcome (SUCCEEDED or FAILED) and appends ExecutionResumed. With no invocation in flight (checkpoint-created) pause goes straight to PAUSED. Resume of PAUSING cancels the pause. Checkpoint calls on a PAUSED execution are ResourceConflictException; callbacks still apply while paused, as the SDK docs say pending operations keep completing. StopDurableExecution also stops a paused execution. Pause on a non-RUNNING execution, resume on a non-paused one, and delete of a non-terminal one are ResourceConflictException. A repeated pause or resume with the same ClientToken and parameters within 15 minutes is a no-op. ExecutionTimeoutPaused is recorded in PauseDetails and the ExecutionPaused event; execution timeouts are not enforced, so it has no further effect. ExpectedExecutionTimeoutTimestamp is not populated.
- DeleteDurableExecution removes a terminal execution, its history and callback ids immediately (DELETING is never observable) and frees its DurableExecutionName. Durable executions are now part of the Lambda snapshot (`durableExecutions`); in-flight invocations do not survive a restore.
