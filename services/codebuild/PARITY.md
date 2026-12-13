---
service: codebuild
sdk_module: aws-sdk-go-v2/service/codebuild@v1.80.0   # version audited against
last_audit_commit: d522d763f  # 2026-09-19 leak-audit follow-up (gopherstack-1x2u0); prior: 0627d5d3                             # HEAD when the PRIOR manifest was written;
                                                          # this pass ran under the "no git" constraint
                                                          # and could not read/update this hash
last_audit_date: 2026-10-09
overall: A                # 2026-09-11 pass (gopherstack-9ckk, BuildBatch redesign): BuildBatch
                           # was previously a 7-field placeholder (see gopherstack-8mcb/-to8g class
                           # notes and bd memory) -- unmodeled capability, not a fixable field gap.
                           # Modeled it the way AWS models it: full types.BuildBatch shape,
                           # buildspec `batch:` (build-list/build-graph) parsing, real per-group
                           # child Builds with BuildBatchArn, dependency-gated group start via the
                           # existing Janitor tick, derived batch status, MaximumBuildsAllowed
                           # enforcement, and the real "no batch section" InvalidInputException.
                           # Disclosed (not cheap, see gaps below): CombineArtifacts/BatchReportMode
                           # are carried as passthrough config only (no real artifact merging or
                           # source-provider status reporting is simulated anywhere in this
                           # service). 2026-10-07: build-matrix is now expanded and
                           # RetryBuildBatch enforces failed-only and RetryType. snapshot: purely additive field changes to
                           # Build/BuildBatch and a new backendSnapshot.buildBatchNumbers map --
                           # codebuildSnapshotVersion unchanged (confirmed via
                           # TestSnapshotVersionGuard -update; see pkgs/persistence/testdata/
                           # snapshot_inventory.json diff).
                           # 2026-09-04 pass (parity sweep): 2 genuine bugs found and fixed.
                           # (1) DeleteProject cascade-deleted a project's builds; the real doc
                           # comment (api_op_DeleteProject.go) says plainly builds are NOT deleted.
                           # A prior pass had (incorrectly) recorded the cascade as intentional in
                           # this very file, and janitor_test.go asserted it -- that test was
                           # rewritten, not just the code; see DeleteProject/Notes below.
                           # (2) closed the 2026-08-31 (gopherstack-uox6) gaps: entry --
                           # ListBuildsForProject now rejects sortOrder when the project has more
                           # than 100 builds, per that op's own SortOrder doc comment. Both fixed
                           # with regression tests; golangci-lint 0 issues before and after.
                           # 2026-08-28 pass (gopherstack-6flj write-only-state sweep): 7 genuine
                           # bugs found and fixed via the write-only-state method (backend-persisted
                           # fields with no read path, or request fields accepted then silently
                           # dropped before reaching the backend at all) -- see Notes. All fixed
                           # with real-client round-trip tests in wire_field_fixes_test.go.
                           # 2026-07-23 pass: deleted 3 invented ops, implemented pagination,
                           # sourceVersion, extended Webhook fields (see below). 2026-07-25 pass #1:
                           # field-diffed Fleet against real types.Fleet -- found+fixed a real gap
                           # (id/overflowBehavior/imageId/fleetServiceRole silently unsupported on
                           # Create/UpdateFleet); ComputeConfiguration/ProxyConfiguration/VpcConfig/
                           # ScalingConfiguration were left genuinely unmodeled, holding this at A-.
                           # 2026-07-25 pass #2: implemented all four nested Fleet configuration
                           # objects end to end (request parsing, backend state, response wire
                           # shape, persistence via the existing store.Table JSON round trip) --
                           # gaps: is now empty. DescribeCodeCoverages/DescribeTestCases/
                           # GetReportGroupTrend's empty report-content data remains a genuinely
                           # out-of-scope items_still_open entry (not a gaps: blocker -- see below),
                           # so this reaches A.
                           # 2026-08-11 pass (gopherstack-3y6x follow-up): field-diffed
                           # DescribeCodeCoverages/DescribeTestCases/GetReportGroupTrend's
                           # error sets against botocore -- confirmed the empty-content verdict
                           # is still correct (no report-execution pipeline exists to source real
                           # numbers from) but found the *validation* half was two more bugs:
                           # DescribeTestCases/GetReportGroupTrend accepted a nonexistent
                           # reportArn/reportGroupArn and returned success (real AWS declares
                           # ResourceNotFoundException for both; DescribeCodeCoverages correctly
                           # does not); GetReportGroupTrend's trendField was parsed and never
                           # validated against its 9-value enum. Also field-diffed
                           # CodeCoverage/TestCase against real types -- both had invented field
                           # names. Swept Delete* ops repo-wide for the same existence-check
                           # pattern and found the inverse bug in 5 places: DeleteProject/
                           # DeleteBuildBatch/DeleteReport/DeleteReportGroup/DeleteFleet all
                           # rejected a nonexistent resource with ResourceNotFoundException, but
                           # real AWS declares no such exception for any of the five (idempotent
                           # delete) -- fixed all five. ListReportsForReportGroup was missing the
                           # same reportGroupArn existence check as GetReportGroupTrend/
                           # DescribeTestCases -- fixed.
                           # 2026-08-30 pass (gopherstack-6flj wrapper-key sweep,
                           # workspaces/codebuild/elasticbeanstalk batch): type-aware field-usage
                           # scan of all 59 request structs (90 named XxxInput types minus dupes)
                           # flagged 2 declared-but-never-referenced fields. Hand-verified against
                           # the pinned SDK per this sweep's own rule: DeleteReportGroup.DeleteReports
                           # was a genuine bug (fixed, see ops below); ImportSourceCredentials.Username
                           # was NOT a bug on inspection -- already correctly disclosed as a
                           # deliberate non-fix in the 2026-08-23 gopherstack-secp note below (real
                           # SourceCredentialsInfo has no Username member to round-trip through any
                           # response, same as the sibling Token field already discarded by design).
                           # No other unread fields found across workspaces (0/90) or codebuild
                           # (2/59, one real, one already-disclosed non-bug).
# Per-op or per-op-family status. Values: ok | partial | gap | deferred.
# wire=response/request shape vs SDK; errors=code+HTTP status; state=real mutate/read; persist=in backendSnapshot.
ops:
  CreateProject:   {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED 2026-08-28: badgeEnabled, Source.buildStatusConfig/gitSubmodulesConfig, Environment.computeConfiguration/dockerServer/fleet/hostKernel were all silently dropped; see Notes. Prior fix: now threads top-level sourceVersion, see gaps fixed below"}
  UpdateProject:   {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED 2026-08-28, same fields as CreateProject (badgeEnabled/Source/Environment gaps). Prior fix: same as CreateProject"}
  DeleteProject:   {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED 2026-09-04: no longer cascade-deletes the project's builds -- api_op_DeleteProject.go states plainly 'When you delete a project, its builds are not deleted', but the backend deleted them via the buildsByProject index anyway; a prior pass's PARITY note had misdescribed this as an intentional cleanup. The stale janitor_test.go assertion of the cascade (TestDeleteProject_CleanupBuilds) was rewritten to TestDeleteProject_DoesNotCleanupBuilds asserting the correct survive-deletion behavior. Also idempotent on a nonexistent name -- real AWS declares no ResourceNotFoundException for this op, gopherstack previously invented one"}
  BatchGetProjects: {wire: ok, errors: ok, state: ok, persist: ok, note: "includes webhook and sourceVersion fields"}
  ListProjects:    {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED this pass: nextToken/sortBy(NAME|CREATED_TIME|LAST_MODIFIED_TIME)/sortOrder all implemented via ListProjectsSortedBy + paginateIDs, 100-item default page matching real AWS"}
  StartBuild:      {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED 2026-08-28: sourceVersion override was corrupting Source.Location (Build had no SourceVersion field at all); artifactsOverride was parsed off the wire then silently dropped, never reaching the backend; ~20 more real override fields (cacheOverride/environmentTypeOverride/fleetOverride/etc.) were entirely unmodeled. AutoRetryConfig (real Build field) added. env var override uses correct AWS replace-by-name-else-append merge semantics"}
  StopBuild:       {wire: ok, errors: ok, state: ok, persist: ok}
  BatchGetBuilds:  {wire: ok, errors: ok, state: ok, persist: ok, note: "accepts both build ID and ARN via buildsByARN index"}
  ListBuilds:      {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED this pass: nextToken/sortOrder via paginateIDs (ListBuilds has no sortBy/maxResults in the real request shape)"}
  ListBuildsForProject: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED this pass: nextToken/sortOrder via paginateIDs. FIXED 2026-09-04: sortOrder is now rejected with InvalidInputException when the project has more than 100 builds, per api_op_ListBuildsForProject.go's SortOrder doc comment ('If the project has more than 100 builds, setting the sort order will result in an error') -- previously accepted and silently sorted anyway; see former gaps: entry (gopherstack-uox6), now closed"}
  RetryBuild:      {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED 2026-08-28: now maintains the real AutoRetryConfig chain (AutoRetryNumber/PreviousAutoRetry/NextAutoRetry), a real Build field with no prior model support. inherits env/source/artifacts/role/timeouts from original build, matching AWS"}
  BatchDeleteBuilds: {wire: ok, errors: ok, state: ok, persist: ok}
  StartBuildBatch: {wire: ok, errors: ok, state: ok, persist: ok, note: "REDESIGNED 2026-09-11 (gopherstack-9ckk): BuildBatch was previously 7 fields (id/arn/projectName/status/tags/startTime/endTime) -- a placeholder, not a model. Now carries the full types.BuildBatch shape (Environment/Source/Artifacts/Cache/LogConfig/VpcConfig/BuildBatchConfig/BuildGroups/Phases/ServiceRole/timeouts/ResolvedSourceVersion/...), defaulting from the project and divergeable via StartBuildBatch's *Override fields exactly like StartBuild (batchspec.go, build_batches.go). The buildspec's `batch:` section (build-list, build-graph) is now parsed and enforced -- StartBuildBatch returns the real InvalidInputException when it's absent, previously always accepted silently. Each BuildGroup starts a real child Build (Build.BuildBatchArn set) once its DependsOn groups reach a terminal, non-blocking state; dependency ordering rides the existing Janitor tick (see janitor: below). BuildBatchConfig.Restrictions.MaximumBuildsAllowed is now enforced at start time. IdempotencyToken replays the original batch for five minutes (a changed parameter is InvalidInputException -- the mismatch error code is not documented, so the declared InvalidInputException is used); LogsConfigOverride replaces the project logs configuration and is reported as BuildBatch.LogConfig."}
  StopBuildBatch:  {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED 2026-09-11 (gopherstack-9ckk): now stops every in-progress child Build, not just the top-level status field (there was no group/child concept before)."}
  RetryBuildBatch: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED 2026-09-11 (gopherstack-9ckk): previously created a blank new BuildBatch with none of the original's fields (a fabricated-empty-record bug). Now re-runs the batch definition from the retried batch's own resolved fields. Retry is rejected with InvalidInputException unless the batch is failed (FAILED/STOPPED/TIMED_OUT/FAULT); RETRY_FAILED_BUILDS carries succeeded groups forward and re-runs the rest, and every re-run group records its earlier build in PriorBuildSummaryList. IdempotencyToken replays the original retry for five minutes (same token cache and mismatch error as StartBuildBatch)."}
  BatchGetBuildBatches: {wire: ok, errors: ok, state: ok, persist: ok, note: "now returns the full BuildBatch shape (see StartBuildBatch note); BuildGroups is deep-cloned per call so a caller can't mutate backend state through a nested CurrentBuildSummary pointer"}
  DeleteBuildBatch: {wire: ok, errors: ok, state: ok, persist: ok, note: "idempotent on a nonexistent id, same real-AWS error-contract fix as DeleteProject"}
  ListBuildBatches: {wire: ok, errors: ok, state: ok, persist: ok, note: "filter.status/nextToken/sortOrder/maxResults implemented"}
  ListBuildBatchesForProject: {wire: ok, errors: ok, state: ok, persist: ok, note: "same as ListBuildBatches"}
  CreateReportGroup: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateReportGroup: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteReportGroup: {wire: ok, errors: ok, state: ok, persist: ok, note: "idempotent on a nonexistent arn, same real-AWS error-contract fix as DeleteProject. FIXED 2026-08-30 (gopherstack-6flj wrapper-key sweep): DeleteReportGroupInput.DeleteReports (real, api_op_DeleteReportGroup.go) was parsed off the wire and never passed to the backend -- deleting a group with existing reports always silently succeeded (real AWS: 'If you call DeleteReportGroup for a report group that contains one or more reports, an exception is thrown' when DeleteReports is false) and DeleteReports=true never cascade-deleted the group's reports, leaving them orphaned. Now: DeleteReports=false + existing reports -> InvalidInputException; DeleteReports=true -> reports deleted along with the group."}
  BatchGetReportGroups: {wire: ok, errors: ok, state: ok, persist: ok, note: "accepts ARN or bare name"}
  ListReportGroups: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED this pass: nextToken/sortBy(NAME|CREATED_TIME|LAST_MODIFIED_TIME)/sortOrder/maxResults via ListReportGroupsSortedBy + paginateIDs"}
  BatchGetReports: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteReport:    {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED this pass: now idempotent on a nonexistent arn, same real-AWS error-contract fix as DeleteProject"}
  ListReports:     {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED this pass: filter.status/nextToken/sortOrder/maxResults implemented"}
  ListReportsForReportGroup: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED this pass: pagination (as before), plus a real gap found this audit -- a nonexistent reportGroupArn returned an empty list instead of ResourceNotFoundException (real AWS declares that exception for this op, unlike ListReports/ListReportGroups)"}
  GetReportGroupTrend: {wire: ok, errors: ok, state: ok, persist: n/a, note: "FIXED this pass: reportGroupArn existence and trendField enum (9 real values) are now validated (both were previously accepted-then-ignored -- ResourceNotFoundException/InvalidInputException respectively); rawData (a real response field, previously missing entirely) is now present as an empty list. Content itself (stats map) remains empty -- no report-execution data is modeled, and none can be fabricated; see items_still_open"}
  DescribeCodeCoverages: {wire: ok, errors: ok, state: ok, persist: n/a, note: "FIXED this pass: reportArn is now required (was unchecked); CodeCoverage's field names were fixed to match the real type (id/reportARN/lineCoveragePercentage/branchCoveragePercentage/linesCovered/linesMissed/branchesCovered/branchesMissed/expired -- previously invented filePath/branchCoverage/lineCoverage). Confirmed (not changed) that a nonexistent reportArn correctly still returns an empty list rather than ResourceNotFoundException -- real AWS declares no such exception for this op, unlike DescribeTestCases/GetReportGroupTrend. Content is populated from parsed buildspec reports in docker engine mode (JUNITXML/COBERTURAXML); filter/sort/min-max coverage supported"}
  DescribeTestCases: {wire: ok, errors: ok, state: ok, persist: n/a, note: "FIXED this pass: reportArn is now required and validated to exist (real AWS declares ResourceNotFoundException for this op; previously accepted any ARN and returned an empty list); TestCase's field names were fixed to match the real type (reportArn/testRawDataPath/prefix/name/status/durationInNanoSeconds/message/testSuiteName/expired -- previously invented duration). Content is populated from parsed buildspec reports in docker engine mode (JUNITXML/COBERTURAXML); filter/sort/min-max coverage supported"}
  CreateFleet:     {wire: ok, errors: ok, state: ok, persist: ok, note: "id (Fleet had no separate id field at all -- now uuid-generated), overflowBehavior, imageId, fleetServiceRole fixed in the earlier 2026-07-25 pass. Second 2026-07-25 pass: computeConfiguration/proxyConfiguration/vpcConfig/scalingConfiguration now also accepted, stored, and echoed back (scalingConfiguration's desiredCapacity is populated from baseCapacity, matching AWS's no-scaling-event-yet behavior -- see fleets.go's outputScalingConfiguration doc comment)"}
  UpdateFleet:     {wire: ok, errors: ok, state: ok, persist: ok, note: "computeType/environmentType/overflowBehavior/imageId/fleetServiceRole fixed in the earlier 2026-07-25 pass. Second 2026-07-25 pass: computeConfiguration/proxyConfiguration/vpcConfig/scalingConfiguration now also updatable (nil pointer leaves the existing value unchanged, non-nil overwrites -- matches real UpdateFleetInput's partial-update semantics)"}
  DeleteFleet:     {wire: ok, errors: ok, state: ok, persist: ok, note: "accepts ARN or bare name. FIXED this pass: now idempotent on a nonexistent name/arn, same real-AWS error-contract fix as DeleteProject"}
  BatchGetFleets:  {wire: ok, errors: ok, state: ok, persist: ok}
  ListFleets:      {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED this pass: nextToken/sortBy(NAME|CREATED_TIME|LAST_MODIFIED_TIME)/sortOrder/maxResults via ListFleetsSortedBy + paginateIDs; also fixed default ordering to be NAME-ascending (was ARN-string-ascending, an internal artifact with no real-AWS basis)"}
  CreateWebhook:   {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED this pass: adds manualCreation/scopeConfiguration/pullRequestBuildPolicy request fields and status/secret/lastModifiedSecret/statusMessage response fields, see gaps fixed below"}
  UpdateWebhook:   {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED this pass: adds pullRequestBuildPolicy/rotateSecret request fields (rotateSecret regenerates secret+lastModifiedSecret)"}
  DeleteWebhook:   {wire: ok, errors: ok, state: ok, persist: ok, note: "clears Project.Webhook"}
  ImportSourceCredentials: {wire: ok, errors: ok, state: ok, persist: ok, note: "re-audited 2026-08-23 (gopherstack-secp): Token and Username are now stored (never listed or logged) and used by the docker engine to clone GITHUB/GITLAB/BITBUCKET sources"}
  DeleteSourceCredentials: {wire: ok, errors: ok, state: ok, persist: ok}
  ListSourceCredentials: {wire: ok, errors: ok, state: ok, persist: ok}
  PutResourcePolicy: {wire: ok, errors: ok, state: ok, persist: ok}
  GetResourcePolicy: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteResourcePolicy: {wire: ok, errors: ok, state: ok, persist: ok, note: "idempotent, matches AWS"}
  UpdateProjectVisibility: {wire: ok, errors: ok, state: ok, persist: ok, note: "generates/clears publicProjectAlias correctly on PUBLIC_READ toggle ResourceAccessRole is stored on the project."}
  InvalidateProjectCache: {wire: ok, errors: ok, state: ok, persist: n/a, note: "docker engine mode: removes the project's local cache directory and empties its S3 cache archive; stub mode validates existence only"}
  StartSandbox:    {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED 2026-08-28: Sandbox never inherited environment/source/vpcConfig/serviceRole/encryptionKey/sourceVersion/secondarySources/fileSystemLocations/timeouts from the project (types.Sandbox carries the same project-derived field set as types.Build); Sandbox.Environment/Source/etc. were always nil regardless of project config"}
  StopSandbox:     {wire: ok, errors: ok, state: ok, persist: ok}
  BatchGetSandboxes: {wire: ok, errors: ok, state: ok, persist: ok}
  ListSandboxes:   {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED this pass: nextToken/sortOrder/maxResults via paginateIDs"}
  ListSandboxesForProject: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED this pass, same as ListSandboxes"}
  StartSandboxConnection: {wire: partial, errors: ok, state: ok, persist: n/a, note: "2026-09-12 (gopherstack-n3zi): FIXED a real wire bug -- response was {\"endpoint\": \"wss://...\"}, a field the real StartSandboxConnectionOutput does not have at all (real member: ssmSession, an SSMSession{sessionId,streamUrl,tokenValue} object, codebuild@v1.72.4 api_op_StartSandboxConnection.go:38-41); a real client's out.SsmSession was always nil. Now emits the documented shape with synthesized placeholder values. Still partial: no real Session Manager streaming is simulated, same as before -- real interactive terminal not modeled, acceptable for an emulator."}
  StartCommandExecution: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED 2026-08-28: ExitCode was modeled as int32; real wire type is string (deserializer: expected NonEmptyString to be of type string) -- latent hard-decode-error risk once ever populated (it never was, pre-fix). standardErrContent wire key was misspelled standardErrorContent, so real AWS's field was always nil"}
  BatchGetCommandExecutions: {wire: ok, errors: ok, state: ok, persist: ok}
  ListCommandExecutionsForSandbox: {wire: ok, errors: ok, state: ok, persist: ok, note: "correctly returns full CommandExecution objects, not just IDs. FIXED 2026-08-29 (wrapper-key sweep): maxResults/nextToken/sortOrder were real ListCommandExecutionsForSandboxInput fields (aws-sdk-go-v2 api_op_ListCommandExecutionsForSandbox.go) that listCommandExecutionsForSandboxInput didn't even declare -- json.Unmarshal silently dropped them, so every call returned every execution, unpaginated, always ascending-ID order. Now uses a new paginateCommandExecutions helper (pagination.go), the same nextToken/sortOrder semantics as every other List op's shared paginateIDs, generalized to page full objects since this op (unlike its siblings) returns CommandExecution records directly rather than bare IDs for a separate BatchGet* step. See TestCodeBuild_CommandExecutionsForSandbox/pagination_and_sort_order."}
  ListCuratedEnvironmentImages: {wire: ok, errors: n/a, state: ok, persist: n/a, note: "hardcoded minimal image catalog, acceptable (AWS's own catalog is also effectively static reference data)"}
  ListSharedProjects: {wire: ok, errors: n/a, state: ok, persist: n/a, note: "correctly empty — no cross-account project sharing modeled"}
  ListSharedReportGroups: {wire: ok, errors: n/a, state: ok, persist: n/a, note: "correctly empty, same reasoning"}
families:
  errors: {status: ok, note: "handleError maps ErrNotFound/ErrAlreadyExists/ErrValidation to ResourceNotFoundException/ResourceAlreadyExistsException/InvalidInputException at 400, matching real AWS; all backend ErrNotFound paths reach errCodeLookup correctly; invalid nextToken now also maps to InvalidInputException via ErrValidation"}
  persistence: {status: ok, note: "Handler.Snapshot/Restore delegate to InMemoryBackend.Snapshot/Restore, versioned (codebuildSnapshotVersion), backed by store.Registry across all store.Table-based resource maps plus a plain resourcePolicies map"}
  janitor: {status: ok, note: "janitor.tick runs sweepCompletedBuilds (TTL eviction) then advanceInProgressBuilds (status advancement) every tick. FIXED 2026-09-11 (gopherstack-9ckk): advanceInProgressBuilds used to unconditionally flip every IN_PROGRESS BuildBatch straight to SUCCEEDED, ignoring groups entirely. Now advances plain builds (batch children included) as before, then calls reconcileBatch per IN_PROGRESS batch, which starts any build-graph group whose dependencies just went terminal and derives the batch's real status from its groups."}
  tags: {status: ok, note: "REMOVED this pass: TagResource/UntagResource/ListTagsForResource were gopherstack-invented operations with no counterpart on the real aws-sdk-go-v2/service/codebuild Client (verified: the SDK module has no api_op_TagResource.go/api_op_UntagResource.go/api_op_ListTagsForResource.go, and Client's exported method set — grepped directly from api_op_*.go — has no such methods). Real AWS CodeBuild only supports tagging inline via the `tags` field on CreateProject/CreateReportGroup/CreateFleet/UpdateProject (already implemented and unaffected). Deleted services/codebuild/tags.go, handler_tags.go, tags_test.go; removed the 3 ops from GetSupportedOperations()/dispatchTable(); TestHandler_GetSupportedOperations now asserts their absence."}
items_still_open: []
structural_gaps:
  - "BuildBatchConfig.CombineArtifacts and BatchReportMode are round-tripped config only: no artifact store to merge into and no Git host to report status to."
  - "Default (stub) engine mode runs no build commands, so reports/test cases/coverage are only produced in docker engine mode."
gaps: []
                           # ComputeConfiguration/ProxyConfiguration/VpcConfig/ScalingConfiguration
                           # (found genuinely unmodeled in the first 2026-07-25 pass) were
                           # implemented end to end in the second 2026-07-25 pass -- see Notes.
deferred:                 # consciously not audited this pass (scope) — next pass targets
  - "Report-content ingestion (DescribeCodeCoverages/DescribeTestCases/GetReportGroupTrend real data) — see structural_gaps above for why this is a substantially larger feature (build artifact parsing), not a quick fix."
leaks: {status: clean, note: "janitor.Run selects on ctx.Done() and calls worker.Group.Stop(); TestCodeBuildJanitor_RunContext passes under -race. paginateIDs/ListProjectsSortedBy/ListFleetsSortedBy/ListReportGroupsSortedBy are pure functions under the existing RLock scope — no new goroutines, no new lock paths, all backend locks remain defer-released."}
---

## Notes

### 2026-09-19 leak-audit follow-up (gopherstack-1x2u0 Part 2)

Audited the method-value goroutine launch site(s) here; added `leak_main_test.go` and `go test -race -count=1` passes clean with no code change (false alarm).

### 2026-08-23 audit of `gopherstack-secp` (ImportSourceCredentials Username)

Confirmed real: `ImportSourceCredentialsInput.Username` exists (pinned SDK
`codebuild@v1.72.4/api_op_ImportSourceCredentials.go:57-59`, `*string`, not
required -- doc comment: "The Bitbucket username when the authType is
BASIC_AUTH. This parameter is not valid for other types of source providers
or connections"). `handler_source_credentials.go`'s
`importSourceCredentialsInput` parses it off the wire but
`handleImportSourceCredentials` never passes it to
`InMemoryBackend.ImportSourceCredentials` (`source_credentials.go`), and the
backend's `SourceCredentials` struct (`models.go`) has no field for it.

Not fixed, reclassified as a modelling gap rather than accept-and-drop data
loss, for two reasons:

1. **No API surface can ever observe it either way.** The real
   `SourceCredentialsInfo` (the only type any codebuild op returns for stored
   credentials -- `types/types.go:2785-2802`) has exactly four members
   (Arn/AuthType/Resource/ServerType) and no `Username`. AWS itself never
   returns Bitbucket usernames back through any op; a black-box parity test
   cannot distinguish "gopherstack stores Username but never serializes it"
   from "gopherstack drops Username on the floor" -- there is no
   `ListSourceCredentials` (or any other) response shape a real SDK client
   could assert against, so the round-trip proof the issue proposed is not
   constructible against the real API surface.
2. **The existing design already discards the sibling required field the
   same way.** `ImportSourceCredentials`'s `Token` -- the actual auth
   secret, always required -- is accepted and explicitly discarded
   (`source_credentials.go`: `_ = token`) for the identical reason: nothing
   in this emulator ever authenticates to a real Git host, and no op
   surfaces stored credential material back. Adding a `Username` field that
   is stored but that no real op will ever read would be exactly the
   "fabricated/never-read field" anti-pattern this pass was warned against,
   not a fix for it.

No code changed for this issue.

Protocol: awsjson1.1 (single POST endpoint, `X-Amz-Target: CodeBuild_20161006.<Op>`).
Route matcher (`RouteMatcher`) is a simple `X-Amz-Target` prefix check — verified every
op in `GetSupportedOperations()` round-trips through `doRequest`'s header-based dispatch
in the existing handler_test.go/codebuild_ops_test.go/aws_accuracy_test.go suites, not just
via `Handler()` direct calls that could bypass the matcher.

Timestamps (`created`, `lastModified`, `startTime`, `endTime`, etc.) are plain `float64`
Unix-seconds fields that marshal as bare JSON numbers — this is wire-compatible with the
real deserializer's `case "created": ... jtv.(json.Number) -> smithytime.ParseEpochSeconds`
path (confirmed by reading `codebuild@v1.68.11/deserializers.go`), even though the field
isn't typed via `pkgs/awstime.Epoch`. Not a bug; noted so a future auditor doesn't "fix" it.

Pagination: `services/codebuild/pagination.go`'s `paginateIDs` applies nextToken/maxResults/
sortOrder uniformly across every List* op, using `pkgs/page.New` for the opaque-offset token
(matching the pattern already used by e.g. `services/acm`). `defaultListPageSize = 100` matches
real AWS's documented page cap. `ListProjects`/`ListFleets`/`ListReportGroups` additionally
support `sortBy` (NAME|CREATED_TIME|LAST_MODIFIED_TIME) via dedicated
`List*SortedBy(sortBy string)` backend methods, since real AWS's request shape for exactly
these three ops includes a `sortBy` field (confirmed by field-diffing
`api_op_ListProjects.go`/`api_op_ListFleets.go`/`api_op_ListReportGroups.go`
against `api_op_ListBuilds.go` et al, which have no `sortBy`). `ListBuildBatches(ForProject)`/
`ListReports(ForReportGroup)` additionally support `filter.status`, matching real AWS's
`BuildBatchFilter`/`ReportFilter` request shapes (each a single optional `status` field).

### Invented-ops deletion this pass

**TagResource / UntagResource / ListTagsForResource were gopherstack inventions, not real AWS
CodeBuild operations.** Field-diffed against `aws-sdk-go-v2/service/codebuild@v1.68.11`: the
module directory has no `api_op_TagResource.go`, `api_op_UntagResource.go`, or
`api_op_ListTagsForResource.go`, and grepping every `func (c *Client) ...` across all
`api_op_*.go` files in the module yields exactly 59 operations — none of which are these three.
Real CodeBuild only exposes tagging inline via the `tags` field on `CreateProject`/
`UpdateProject`/`CreateReportGroup`/`CreateFleet` (cross-service ARN-based tag discovery is the
job of the separate `resourcegroupstaggingapi` service on real AWS, which CodeBuild does not
duplicate). Deleted `tags.go` (backend `TagResource`/`UntagResource`/`ListTagsForResource`
methods), `handler_tags.go` (the three op handlers), and `tags_test.go` (12 tests exercising the
invented API). Removed the three names from `GetSupportedOperations()`/`dispatchTable()` in
`handler.go`. `TestHandler_GetSupportedOperations` now asserts these three are absent, so a
future accidental reintroduction gets caught immediately. `janitor_test.go`'s
`TestJanitor_SweepCleansARNIndex` (which used `TagResource` on an evicted build's ARN purely as
a convenient "does an ARN-based op see this as gone" probe) was rewritten to use `BatchGetBuilds`
instead — same assertion (no ghost row after eviction), real op.

### Bugs fixed this pass

1. **Missing pagination wire shape on every List\* operation** (`services/codebuild/pagination.go`,
   `handler_projects.go`, `handler_builds.go`, `handler_build_batches.go`, `handler_reports.go`,
   `handler_fleets.go`, `handler_sandboxes.go`). Every List* op previously accepted but silently
   ignored `nextToken`/`sortBy`/`sortOrder`/`maxResults`, always returning the full unpaginated
   result set with `nextToken` always omitted. A real client relying on the SDK paginator's
   `HasMorePages()` (which checks the returned `nextToken`, not result-set size) would still
   terminate correctly, but a client testing "at least 100 items on this page then a token"
   load-testing/pagination-contract scenario, or a client using `sortOrder=DESCENDING` to see
   newest-first results, would silently get wrong data. Fixed by adding a shared
   `paginateIDs(all []string, nextToken, sortOrder string, maxResults int32) (page.Page[string], error)`
   helper (using `pkgs/page`, matching the pattern in `services/acm`) and wiring it into every
   List* handler. `ListProjects`/`ListFleets`/`ListReportGroups` (the three ops whose real
   request shape has `sortBy`) got new `List*SortedBy(sortBy string)` backend methods;
   `ListFleets`'s default order was also corrected from ARN-string-ascending (an internal
   implementation artifact) to NAME-ascending, consistent with `ListProjects`/`ListReportGroups`
   and with `sortBy=NAME`.

2. **`Project` missing the top-level `sourceVersion` field** (`services/codebuild/models.go`,
   `projects.go`, `handler_projects.go`). Real AWS's `Project` shape has a `sourceVersion` field
   distinct from `secondarySourceVersions` (confirmed via `codebuild@v1.68.11/types/types.go`);
   `CreateProjectInput`/`UpdateProjectInput` also carry it. Nothing threaded it through before —
   a client setting `sourceVersion` on `CreateProject` would silently have it dropped. Fixed by
   adding `Project.SourceVersion`, `ProjectConfig.SourceVersion`, and wiring it through
   `CreateProject`/`UpdateProject`/`applyProjectOptionalFields` (update semantics: non-empty
   value overwrites, matching every other optional string field on this resource) and the
   `createProjectInput`/`updateProjectInput` wire structs.

3. **`Webhook` missing `status`/`statusMessage`/`manualCreation`/`lastModifiedSecret`/`secret`/
   `pullRequestBuildPolicy`/`scopeConfiguration`** (`services/codebuild/models.go`,
   `webhooks.go`, `handler_webhooks.go`). Field-diffed against
   `codebuild@v1.68.11/types/types.go`'s `Webhook` struct. Since this emulator never performs a
   real GitHub/GitLab/Bitbucket round-trip, `CreateWebhook` now synthesizes a terminal
   `status: "ACTIVE"` immediately (the state a client would eventually observe on real AWS after
   webhook provisioning completes) plus a generated `secret` and `lastModifiedSecret` timestamp;
   `manualCreation`/`scopeConfiguration` are accepted on `CreateWebhook` and echoed back;
   `pullRequestBuildPolicy` is accepted on both `CreateWebhook` and `UpdateWebhook`; `UpdateWebhook`
   also gained `rotateSecret` (regenerates `secret` + bumps `lastModifiedSecret` when true, leaves
   both untouched otherwise, matching real AWS's `UpdateWebhookInput.rotateSecret` semantics).

Covered by new table-driven tests: `TestHandler_ListProjects_SortOrderDescending`,
`TestHandler_ListProjects_InvalidNextToken`, `TestHandler_ListProjects_SortByCreatedTime`,
`TestHandler_ListFleets_MaxResultsPagination`, `TestHandler_ListBuildBatches_FilterByStatus`,
`TestHandler_ListReports_FilterByStatus` (`pagination_test.go`); `TestHandler_Project_SourceVersion`
(`projects_test.go`); `TestHandler_CreateWebhook_ExtendedFields`,
`TestHandler_UpdateWebhook_RotateSecret` (`webhooks_test.go`).

Prior-pass fixes (builds/build batches stuck IN_PROGRESS forever; `Project.Webhook` not mirrored
after `CreateWebhook`) remain in place and are covered by `TestJanitor_AdvanceInProgressBuilds` /
`TestJanitor_AdvanceInProgressBuilds_LeavesTerminalBuildsAlone` (`janitor_test.go`) and
`TestHandler_Webhook_MirroredOnProject` (`webhooks_test.go`).

### 2026-07-25 pass: Fleet field-diff

Field-diffed `Fleet`/`CreateFleetInput`/`UpdateFleetInput` against
`aws-sdk-go-v2/service/codebuild@v1.68.11/types/types.go` and
`awsAwsjson11_deserializeDocumentFleet` directly (not against gopherstack's own
output, per parity-principles.md rule 2). Found and fixed a real, previously-unflagged
gap: `Fleet` had no `id` field at all (a real, separate field from `name`/`arn` on
`types.Fleet`), and `CreateFleetInput`/`UpdateFleetInput`'s wire structs had no
`overflowBehavior`/`imageId`/`fleetServiceRole` members, so a real client setting any
of these had them silently dropped on create and had **no way at all** to change them
(or `computeType`/`environmentType`) after creation via `UpdateFleet`, which previously
only ever touched `baseCapacity`. Fixed by adding `Fleet.ID`/`Fleet.ImageID`, generating
a UUID `id` at `CreateFleet` time (mirroring how other resources in this service
generate IDs), and refactoring `CreateFleet`/`UpdateFleet`'s backend signatures to take
`CreateFleetOptions`/`UpdateFleetOptions` structs (the growing flat-positional-parameter
lists were becoming unwieldy) wired through from new `createFleetInput`/
`updateFleetInput` JSON fields. `UpdateFleet`'s "empty string leaves field unchanged"
semantics mirror the existing `applyProjectOptionalFields` convention for optional
string-field updates on this service.

**STALE CLAIM, FIXED in the very next section (2026-07-25 pass #2 below) -- flagged by
`cmd/staleclaims`, gopherstack-anjf: this paragraph was dispatch-bait for a reader who
stopped at the first match.** Original text follows, kept for history: "Also found, NOT
fixed in this pass": `Fleet.ComputeConfiguration`/`ProxyConfiguration`/
`VpcConfig`/`ScalingConfiguration` (all real fields on `types.Fleet`) remained entirely
unmodeled -- these are nested objects (attribute-based-compute vCPU/memory/disk specs,
subnet/security-group VPC config, scaling-type semantics) that would require real design
work, not a wire-shape passthrough fix. Documented as a new `gaps:` entry rather than
silently left unflagged like the id/overflowBehavior/imageId/fleetServiceRole gap was
before this pass. **Closed in the second 2026-07-25 pass immediately below.**

Covered by new tests: `TestHandler_CreateFleet_ExtendedFields`,
`TestHandler_UpdateFleet_ExtendedFields` (`fleets_test.go`).

### 2026-07-25 pass #2: Fleet nested configuration objects (closes the gap above)

Implemented `ComputeConfiguration`/`ProxyConfiguration`/`VpcConfig`/`ScalingConfiguration`
end to end, field-diffed against `aws-sdk-go-v2/service/codebuild@v1.68.11`'s
`types.ComputeConfiguration`/`types.ProxyConfiguration`/`types.VpcConfig`/
`types.FleetProxyRule`/`types.TargetTrackingScalingConfiguration`/
`types.ScalingConfigurationInput`/`types.ScalingConfigurationOutput` directly (`go doc`
plus reading `serializers.go`'s `awsAwsjson11_serializeOpDocumentCreateFleetInput`/
`UpdateFleetInput` for exact request field names, and `deserializers.go`'s
`awsAwsjson11_deserializeDocumentFleet` for the response). Added new model types
(`models.go`): `ComputeConfiguration`, `ProxyConfiguration`, `FleetProxyRule`,
`TargetTrackingScalingConfig`; extended the existing (previously dead-field) `ScalingConfiguration`
type with `TargetTrackingScalingConfigs`. `Fleet.VpcConfig` deliberately reuses the
existing `VpcConfig` type already defined for `Project` -- the real
`aws-sdk-go-v2/service/codebuild/types.VpcConfig` used by both `Fleet` and `Project` has
the identical shape (`securityGroupIds`/`subnets`/`vpcId`), so a second, duplicate type
would have been pure duplication.

Wired through `CreateFleetOptions`/`UpdateFleetOptions` (fleets.go) -- extending the
existing options structs from the prior pass rather than inventing a parallel path, per
this pass's instructions -- and the `createFleetInput`/`updateFleetInput` JSON wire
structs (handler_fleets.go). `UpdateFleet`'s nested-object semantics: a non-nil pointer
overwrites, `nil` (absent from the request) leaves the existing value unchanged, matching
real `UpdateFleetInput`'s partial-update contract (distinct from the string fields' "empty
string leaves unchanged" convention, since a nested object has no equivalent "empty"
sentinel).

`ScalingConfiguration.DesiredCapacity` is response-only on real AWS (`types.
ScalingConfigurationOutput` has it; `types.ScalingConfigurationInput`, the request shape,
does not) -- confirmed by diffing the two types separately in `types/types.go`. Since this
emulator does not model live auto-scaling telemetry, `outputScalingConfiguration`
(`fleets.go`) populates it with the fleet's `baseCapacity` on every `Create`/`UpdateFleet`
response, matching real AWS's own value immediately after a create/update, before any
scaling event has occurred -- not a fabricated number, the literal correct value for that
moment.

**Disguised-stub pattern found and fixed while doing this**: `Fleet.ScalingConfiguration`
already existed as a model field (with a real JSON tag) before this pass, but nothing
anywhere ever set it -- a stray leftover from an earlier partial attempt, matching the
"field exists, no write-sites" bug class documented in `parity-principles.md`. It is now
genuinely wired end to end.

Covered by a new table test, `TestHandler_Fleet_NestedConfiguration` (`fleets_test.go`,
cases: `create_computeConfiguration`, `create_proxyConfiguration`, `create_vpcConfig`,
`create_scalingConfiguration_desiredCapacityMatchesBase`,
`update_overwrites_nested_configuration`,
`update_without_nested_configuration_leaves_it_unchanged`).

### 2026-08-11 pass: report-content follow-up (gopherstack-3y6x)

Re-examined the `items_still_open` premise that `DescribeCodeCoverages`/`DescribeTestCases`/
`GetReportGroupTrend` "always return empty, blamed on no report-content ingestion pipeline."
Confirmed the content verdict is still correct (no build-artifact/report-content pipeline
exists to source real numbers from, and fabricating them would be worse than an empty
response per `parity-principles.md`) -- but the *validation* half of each op was checked
against `aws-sdk-go-v2/service/codebuild@v1.72.4`'s botocore source
(`codebuild/2016-10-06/service-2.json`'s per-operation `errors` list, which is the
authoritative declared-exception contract each op's real deserializer is generated from)
and two of the three had a real bug:

- **`DescribeTestCases`/`GetReportGroupTrend` accepted a nonexistent `reportArn`/
  `reportGroupArn` and returned 200 with empty content.** Real AWS declares
  `ResourceNotFoundException` for both ops. Fixed: both now look up the resource first and
  return `ErrNotFound` if absent (`reports.go`'s `DescribeTestCases`/`GetReportGroupTrend`).
  **`DescribeCodeCoverages` does *not* declare `ResourceNotFoundException`** (only
  `InvalidInputException`) -- confirmed by reading the same errors list -- so its identical
  "accept anything, return empty" behavior was already correct and was left unchanged; a new
  test (`describe_code_coverages_nonexistent_report_still_returns_empty`) documents this
  asymmetry so a future pass doesn't "fix" it into a regression.
- **`GetReportGroupTrend`'s `trendField` was parsed and never validated.** Real AWS's
  `ReportGroupTrendFieldType` is a 9-value enum (`types/enums.go:895-926`); any string,
  including garbage, was silently accepted. Fixed: `handler_reports.go` now checks
  `trendField` against the real enum via `slices.Contains`, rejecting with
  `InvalidInputException` otherwise.
- **`reportArn`/`reportGroupArn` were never checked for presence** on any of the three ops
  (nor was `GetReportGroupTrend`'s `reportGroupArn`) -- all are `required` members on the real
  input shapes. Fixed: added the standard `in.X == ""` → `errInvalidRequest` check already
  used throughout this file (see `handleDeleteReport` etc.) to all three.
- **`GetReportGroupTrend`'s response was missing `rawData`**, a real member of
  `GetReportGroupTrendOutput` (`api_op_GetReportGroupTrend.go`) — the handler only ever
  returned `stats`. Fixed: `rawData` is now present as an empty list (structurally correct,
  not fabricated — there is no report data to populate it with).
- **`CodeCoverage`/`TestCase` had invented field names**, not matching
  `aws-sdk-go-v2/service/codebuild@v1.72.4/types.CodeCoverage`/`types.TestCase` (verified via
  `deserializers.go`'s `awsAwsjson11_deserializeDocumentCodeCoverage`). `CodeCoverage` had
  only `filePath`/`branchCoverage`/`lineCoverage`; real AWS has 10 fields including
  `id`/`reportARN`/`lineCoveragePercentage`/`branchCoveragePercentage`/`linesCovered`/
  `linesMissed`/`branchesCovered`/`branchesMissed`/`expired`. `TestCase` had only
  `name`/`status`/`duration`; real AWS has 9 fields including `reportArn`/`testRawDataPath`/
  `prefix`/`durationInNanoSeconds`/`message`/`testSuiteName`/`expired` (no `duration` field
  exists on the real type at all). Fixed both models to match; `handler_reports.go` now
  marshals the real slices directly instead of hand-building `map[string]any` with the wrong
  keys. Since both lists remain always-empty (per the content verdict above), this has no
  observable effect today, but is now correct for whenever report-content ingestion is
  eventually implemented.

**Deliberately not implemented**: `DescribeCodeCoverages`'s `sortBy`/`sortOrder`/`maxResults`/
`nextToken`/`minLineCoveragePercentage`/`maxLineCoveragePercentage` and `DescribeTestCases`'s
`filter`/`maxResults`/`nextToken` request fields. Unlike the pagination/filter parameters
fixed on `ListReports`/`ListBuildBatches`/etc in the 2026-07-23 pass (which silently returned
wrong results against *real, non-empty* data), these parameters would have zero observable
effect: the result set they'd sort/filter/paginate is provably always empty (see above), so
accepting-and-ignoring them is behaviorally identical to not accepting them at all. Revisit
this decision if/when report-content ingestion is ever implemented.

**Swept the rest of the service for the same two bug classes** (nonexistent-resource
accepted; hand-written checks vs the real error contract) and found:

- **The inverse bug in five `Delete*` ops.** `DeleteProject`/`DeleteBuildBatch`/`DeleteReport`/
  `DeleteReportGroup`/`DeleteFleet` all rejected a nonexistent resource with
  `ResourceNotFoundException` (400) — but real AWS declares no such exception for *any* of the
  five (`DeleteProject.errors`/`DeleteBuildBatch.errors`/`DeleteReport.errors`/
  `DeleteReportGroup.errors`/`DeleteFleet.errors`: all just `["InvalidInputException"]`),
  meaning all five are idempotent deletes on real AWS. This matches the precedent already
  established (and already correctly implemented) by `DeleteResourcePolicy`
  ("idempotent, matches AWS" in `ops:` above). Fixed all five to no-op on a missing resource
  instead of erroring. Cross-checked the two `Delete*` ops that legitimately keep erroring —
  `DeleteWebhook`/`DeleteSourceCredentials` — both *do* declare `ResourceNotFoundException`
  for real, so they were correctly left unchanged.
- **`ListReportsForReportGroup` had the same missing-existence-check bug** as
  `DescribeTestCases`/`GetReportGroupTrend` above: a nonexistent `reportGroupArn` returned an
  empty list instead of `ResourceNotFoundException` (real AWS declares it for this op,
  confirmed via the same botocore errors list — unlike `ListReports`/`ListReportGroups`, which
  correctly don't and were correctly left alone). Fixed the same way: existence check before
  listing, `ListReportsForReportGroup`'s backend signature gained an `error` return (no
  external call sites outside `services/codebuild`, confirmed by repo-wide grep; `go vet .`
  clean at the repository root).

New/updated tests: `reports_test.go` (`TestCodeBuild_ReportExtras`,
`TestCodeBuild_Reports`, `TestCodeBuild_ReportGroups`), `fleets_test.go`
(`delete_missing_fleet_is_idempotent`), `build_batches_test.go`
(`delete_missing_is_idempotent`), `projects_test.go` (`not_found_is_idempotent`),
`handler_test.go` (`TestHandler_ErrorTypeMapping`'s `delete_project_missing_is_idempotent`/
`delete_fleet_missing_is_idempotent`), `pagination_test.go`/`persistence_test.go` (updated to
create real report groups instead of hand-constructing ARNs that were never registered, which
the new `ListReportsForReportGroup` existence check would otherwise correctly reject).

**2026-08-22 (gopherstack-r80d, batch 34 -- required-OUTPUT-member sweep, wrapped-type-shape
candidate, 0 bugs):** every codebuild op's `<Op>Output` declares zero required members at its
own top level (confirmed via `cmd/requiredoutputfields`), invisible to every ranking this
campaign used through batch 33. Selected as one of the two candidates named by batch 33's
"ops with zero required fields wrapping richly-required domain types" mechanism test (`services/
_REQUIRED_OUTPUT_CANDIDATES.md`'s batch-33 section) and given the full hand audit that batch
left undone.

Walked every non-slice field of every `<Op>Output` one hop into its own type
(`aws-sdk-go-v2/service/codebuild@v1.72.4/types/types.go`); the only wrapped types declaring
>=2 required members of their own are `ProjectEnvironment` (`ComputeType`, `Image`, `Type` --
`Project`/`Build`/`BuildBatch`/`Sandbox` each nest it via a field named `Environment`) and
`ScopeConfiguration` (`Name`, `Scope` -- nested one hop inside `Webhook`). Of those, only
`Image` (`*string`) and `Name` (`*string`) are provable per this campaign's pointer-vs-enum
rule; `ComputeType`/`Type`/`Scope` are non-pointer enums and not provable regardless of
gopherstack's behavior.

All confirmed correctly emitted, no bugs:
- `Environment` on `Build`/`BuildBatch`/`Sandbox` (`*ProjectEnvironment`, `omitempty`) is always
  populated in practice: `StartBuild` (`builds.go`) copies it from the project via
  `applyBuildOverrides`/`env`, never leaves it nil. `ProjectEnvironment.Image` has no
  `omitempty` tag in gopherstack's own wire struct (`models.go`), so even a hypothetically
  empty value would still serialize the key.
- `ScopeConfiguration` on `Webhook` is not itself Smithy-required (only present for GitHub/
  GitHub Enterprise org-scoped webhooks, matching real AWS's documented restriction) and is
  threaded straight through from `CreateWebhookInput.ScopeConfiguration` to the response with
  no fabrication or dropping (`handler_webhooks.go`/`webhooks.go`); `Name`/`Scope` in
  gopherstack's `ScopeConfiguration` struct carry no `omitempty`, so whatever a real client's
  own required-field validator already guaranteed on the way in survives to the response
  unmodified.
- One hop further: `ProjectSourceVersion` (`SourceIdentifier`, `SourceVersion`, both
  `*string` and provable, nested in `Project`/`Build`'s `SecondarySourceVersions` slice) is
  passed through verbatim from the request with no `omitempty` on either field in gopherstack's
  struct -- clean, same reasoning as `ScopeConfiguration`.
- Also checked one hop further into `Fleet`/`ReportGroup`/`CommandExecution`/`Sandbox`'s other
  nested types (`ComputeConfiguration`, `ProxyConfiguration`, `ScalingConfigurationOutput`,
  `FleetStatus`, `LogsLocation`, `SandboxSession`, `LogsConfig`, `VpcConfig`, `ProjectSource`):
  all declare zero required members of their own except `ProjectSource.Type` (`SourceType`, a
  non-pointer enum) -- not provable, not pursued further.

**Wrapped-type-shape hypothesis verdict for codebuild: did not hold.** Every candidate this
mechanism surfaced was either already correctly wired or not provable under this campaign's own
rules. See `services/_REQUIRED_OUTPUT_CANDIDATES.md`'s batch-34 section for the cross-service
verdict (the paired candidate, fsx, did find a bug this way).

### 2026-08-28 pass (gopherstack-6flj): write-only-state sweep, 7 bugs found

An existing `wire_field_fixes_test.go` (1 test, StartBuild inheriting
Cache/VpcConfig/FileSystemLocations) marked this service PARTIAL, not
finished, per this campaign's own established rule. Ran the write-only-state
method first: for every write op (CreateProject/UpdateProject/CreateFleet/
UpdateFleet/CreateWebhook/UpdateWebhook/PutResourcePolicy/StartBuild/
StartSandbox/StartCommandExecution/RetryBuild), field-diffed the real
`aws-sdk-go-v2/service/codebuild@v1.72.4` request/response types directly
against gopherstack's wire structs and backend models (never against
gopherstack's own prior output). All 7 bugs found this way; none via a
key-diff pass alone (every key gopherstack already emitted was correctly
named).

1. **`Project.BadgeEnabled`/`Badge` — accepted from the request, never
   stored at all.** `CreateProjectInput`/`UpdateProjectInput.BadgeEnabled
   *bool` is real (`api_op_CreateProject.go:65`, `api_op_UpdateProject.go:48`;
   `types.ProjectBadge{BadgeEnabled, BadgeRequestUrl}` on the response,
   `deserializers.go:11042`'s `"badge"` case), but gopherstack's
   `projectConfigFields` wire struct had no `badgeEnabled` field at all —
   the value never reached the backend. Fixed: `projectConfigFields`,
   `ProjectConfig.BadgeEnabled *bool`, `InMemoryBackend.applyBadge`
   (`projects.go`) generates a stable synthesized `badgeRequestUrl` the
   first time badging is enabled, matching real AWS not rotating it on
   every subsequent `UpdateProject`.

2. **`ProjectSource` missing `buildStatusConfig`/`gitSubmodulesConfig`
   entirely.** Both are real fields on `types.ProjectSource`
   (`serializers.go:4299,4311`; `deserializers.go:12083,12101`) affecting
   `Source`/`SecondarySources` on `CreateProject`/`UpdateProject` and (by
   inheritance) `Build.Source`. Silently dropped since gopherstack's
   `ProjectSource` model had neither field. Fixed: added `BuildStatusConfig`/
   `GitSubmodulesConfig` types and fields to `ProjectSource` (`models.go`);
   flows through automatically via the existing `Source *ProjectSource`
   request/response wiring, no handler changes needed.

3. **`ProjectEnvironment` missing `computeConfiguration`/`dockerServer`/
   `fleet`/`hostKernel` entirely.** All four are real fields on
   `types.ProjectEnvironment` (`deserializers.go:10075,11705,11719,11729,
   11734`). Most notably `fleet` (`types.ProjectFleet{FleetArn}`) — the
   field that assigns a project to a reserved-capacity compute fleet, the
   exact feature this service's own Fleet API already models end to end —
   was silently discarded on every `Create`/`UpdateProject`. Fixed: added
   `ComputeConfiguration`/`DockerServer`/`DockerServerStatus`/`ProjectFleet`
   types and the four fields to `ProjectEnvironment` (`models.go`).

4. **`StartBuild`'s `sourceVersion` override corrupted `Source.Location`.**
   Real `types.Build` has a `SourceVersion *string` field distinct from both
   `Source.Location` and `ResolvedSourceVersion`
   (`types/types.go`'s `Build` struct) — the requested commit/branch/tag
   to build, not the source URL. Gopherstack's `Build` model had no
   `SourceVersion` field at all, and `applyBuildOverrides` wrote the
   version string directly into `src.Location`, corrupting the project's
   real source URL on every build that set a sourceVersion. Fixed: added
   `Build.SourceVersion`; `StartBuild` now sets it (and a best-effort
   `ResolvedSourceVersion`, mirroring the requested version since this
   emulator does no real git resolution) without touching `Source.Location`.

5. **`StartBuildInput.ArtifactsOverride` — parsed off the wire, then
   silently dropped before reaching the backend.** `handler_builds.go`'s
   `startBuildInput` already declared `ArtifactsOverride *ProjectArtifacts`
   with a correct JSON tag, but `handleStartBuild` never forwarded it into
   `StartBuildConfig` — a textbook accept-then-drop bug. Swept the rest of
   `StartBuildInput` (`api_op_StartBuild.go`) against gopherstack's handler
   and found ~20 more real override fields entirely unmodeled
   (`cacheOverride`, `registryCredentialOverride`, `fleetOverride`,
   `sourceAuthOverride`, `buildStatusConfigOverride`,
   `gitSubmodulesConfigOverride`, `insecureSslOverride`,
   `reportBuildStatusOverride`, `privilegedModeOverride`,
   `gitCloneDepthOverride`, `sourceTypeOverride`, `sourceLocationOverride`,
   `environmentTypeOverride`, `certificateOverride`,
   `imagePullCredentialsTypeOverride`, `hostKernelOverride`,
   `encryptionKeyOverride`, `secondaryArtifactsOverride`,
   `secondarySourcesOverride`, `secondarySourcesVersionOverride`,
   `queuedTimeoutInMinutesOverride`, `autoRetryLimitOverride`). Fixed: all
   now accepted and applied (`builds.go`'s `applySourceOverrides`/
   `applyEnvironmentOverrides`/`applyEnvironmentScalarOverrides`/
   `applyBuildOverrides`, `handler_builds.go`). `idempotencyToken` and
   `logsConfigOverride` are deliberately still not modeled: neither has any
   observable effect through a real read op (this emulator doesn't
   deduplicate submissions, and `Build` has no `logsConfig` field of its
   own — `Build.Logs`, the actual log-delivery-location field, isn't
   populated by this emulator regardless, since no real log delivery is
   simulated).

6. **`Build`/no model support for `AutoRetryConfig` at all.** Real
   `types.Build.AutoRetryConfig *types.AutoRetryConfig{AutoRetryLimit,
   AutoRetryNumber, NextAutoRetry, PreviousAutoRetry}` lets a client detect
   its own retry chain — a documented real use of `RetryBuild`. Gopherstack
   modeled neither the field nor the chain. Fixed: added `AutoRetryConfig`
   to `Build`; `StartBuild` sets `AutoRetryLimit` from the project (or
   `autoRetryLimitOverride`) with `AutoRetryNumber: 0`; `RetryBuild`
   increments `AutoRetryNumber`, sets `PreviousAutoRetry` to the original
   build's ARN, and (mutating the still-live in-store original) sets the
   original's `NextAutoRetry` to the new build's ARN.

7. **`StartSandbox` never inherited any project configuration.** Real
   `types.Sandbox` carries the identical project-derived field set as
   `types.Build` (`environment`/`source`/`vpcConfig`/`serviceRole`/
   `encryptionKey`/`sourceVersion`/`secondarySources`/
   `secondarySourceVersions`/`fileSystemLocations`/`timeoutInMinutes`/
   `queuedTimeoutInMinutes` — confirmed via
   `awsAwsjson11_deserializeDocumentSandbox`), but gopherstack's `Sandbox`
   model only ever had `id`/`arn`/`projectName`/`status`/`startTime`/
   `endTime` — `StartSandbox` created a sandbox with none of a real
   project's configuration attached. Fixed: added the matching fields to
   `Sandbox` and wired `StartSandbox` to copy them from the project, the
   same way `StartBuild` already does for `Build`. `currentSession` and
   `logConfig` deliberately not modeled: `StartSandboxConnection` already
   documents (see its `ops:` row above) that a real interactive terminal
   isn't simulated, and `logConfig` has the identical no-observable-effect
   reasoning as `StartBuildConfig`'s `LogsConfigOverride` above.

Also fixed while sweeping sandbox command execution wire shapes:

8. **`CommandExecution.ExitCode` was `int32`; real wire type is `string`.**
   `deserializers.go:9084`'s `"exitCode"` case requires a JSON string
   (`"expected NonEmptyString to be of type string"`) — a real client's
   decoder would reject a numeric value outright. Never actually triggered
   pre-fix because the field was never populated (zero value + `omitempty`
   omits the key), but a latent hard-decode-error landmine per this
   campaign's failure-signature #2. Fixed: retyped to `string`,
   `StartCommandExecution` now sets it to `"0"` (the emulator always
   completes commands synchronously and successfully).
9. **`CommandExecution`'s stderr field used the wrong wire key.**
   Gopherstack emitted `standardErrorContent`; real AWS's key is
   `standardErrContent` (`deserializers.go:9125`) — a silent drop, a real
   client's `StandardErrContent` was always nil. Fixed: renamed the field
   and its JSON tag (`StandardErrContent`).

**Not reached this pass** (documented, not fabricated as covered):
`ImportSourceCredentials`, `DeleteSourceCredentials`, `ListSourceCredentials`,
`InvalidateProjectCache`, `UpdateProjectVisibility`,
`ListCuratedEnvironmentImages`, `ListSharedProjects`/`ListSharedReportGroups`,
`DescribeCodeCoverages`/`DescribeTestCases`/`GetReportGroupTrend` (re-verified
still correctly empty-content per the 2026-08-11 pass, not re-audited further),
all List* pagination paths (unchanged this pass), `StartSandboxConnection`
(already documented `partial`, unchanged). `enumcheck` (`go run
./cmd/enumcheck`) reports 0 findings for codebuild.

Round-trip tests (`wire_field_fixes_test.go`, all driving the real
`aws-sdk-go-v2/service/codebuild` client against this handler): each of the 9
bugs above has a dedicated `*_RealClient` test; each was hand-verified to
fail against the pre-fix code (via `git stash` of only the fix files, never
the test file) and pass after.

Gates: `go build`, `go vet`, `go test -race -count=1`, `golangci-lint run` —
all clean (`./services/codebuild/...`).

## 2026-08-29 (pagination-arithmetic sweep, wrapper-key-sweep-rds-cloudwatch-sqs-sns branch)

Census: `paginateIDs` and `paginateCommandExecutions` (`pagination.go`) both delegate
straight to `pkgs/page.New` after an optional descending-order reversal — an offset
token `pkgs/page` itself clamps to the collection length. No equality-scan cursor
anywhere in this service. Re-checked every `List*` handler for a bypass of the shared
paginator (per this campaign's specific warning that `ListCommandExecutionsForSandbox`
had one, fixed 2026-08-29 in `4cc1b6238`/an adjacent commit on this same branch, already
reflected above as `paginateCommandExecutions`): every remaining `List*` op either calls
`paginateIDs`/`paginateCommandExecutions`, or has no real-AWS pagination fields at all
(`ListSharedProjects`, `ListSharedReportGroups`, `ListSourceCredentials`,
`ListCuratedEnvironmentImages`, all `BatchGet*`). No further bypasses found. Verdict:
correct, no bug found.

Added `pagination_arithmetic_test.go`: a real `aws-sdk-go-v2` typed-client boundary walk
over `ListProjects` (N=7, page implicit default, `assert.ElementsMatch` against the full
set).

Gates: `go build`, `go vet`, `go test -race -count=1`, `golangci-lint run` — all clean
(`./services/codebuild/...`).

## 2026-08-31 (value-semantics sweep, gopherstack-uox6): re-derived clean, zero code changed

Dispatched by targeting ("no `filter_default_semantics` covledger row"); `covledger -service codebuild`
in fact credits only `request_field_never_read` (`0c9b33a27`) and `wrong_wire_key` (`e50f52dce`) — a
different labeling of what four prior passes on this branch (`e50f52dce`, `4cc1b6238`, `0c9b33a27`, plus
the original `wire_field_fixes_test.go` sweep) already substantially covered as wire-key, request-field,
pagination-cursor, and first-element-only-list bugs. Read all four commits' full diffs and PARITY notes
before doing new work, per this campaign's "twice already" precedent for a service the ledger calls
unaudited that was in fact already audited.

**The brief's own lead (documented `sortBy`/`sortOrder` defaults) does not hold for codebuild.** Checked
every `List*` operation's own doc comment in the pinned SDK (`api_op_ListBuilds.go`,
`ListBuildsForProject`, `ListBuildBatches(ForProject)`, `ListProjects`, `ListReportGroups`, `ListReports
(ForReportGroup)`, `ListSandboxes(ForProject)`, `ListCommandExecutionsForSandbox`, `ListFleets`,
`ListSharedProjects`, `ListSharedReportGroups`) plus the live AWS API Reference pages for `ListBuilds`,
`ListProjects`, and `ListReportGroups` (3 pages fetched, all three carried the injected "aws
agent-toolkit search-skills" footer, treated as data and ignored) — none document a default sort order or
a default `sortBy` criterion. Correctly recorded as documentation being SILENT, not a bug: gopherstack's
`paginateIDs`/`paginateCommandExecutions` (`pagination.go`) treat omitted `sortOrder` as ascending and
omitted `sortBy` as name-ascending (`ListFleetsSortedBy`/`ListProjectsSortedBy`/`ListReportGroupsSortedBy`
switch defaults), which is a reasonable convention but not something the doc contradicts either way.

**Swept every genuine filter-typed field in the service** (not just sortBy/sortOrder scalars), all
correctly implemented, re-verified from source:
- `ListReportsInput.Filter`/`ListReportsForReportGroupInput.Filter` (`types.ReportFilter{Status}`) —
  `handler_reports.go`'s `reportFilter{Status string}` correctly decodes the nested `{"filter":
  {"status": ...}}` wire shape (not a flat field), compared by exact equality against `Report.Status` in
  `reports.go`'s `ListReports`/`ListReportsForReportGroup`, matching the doc's "You can filter using one
  status only."
- `ListBuildBatchesInput.Filter`/`ListBuildBatchesForProjectInput.Filter` (`types.BuildBatchFilter{Status}`)
  — same nested-object decode, compared against `BuildBatch.BuildBatchStatus`, matching "Only batch builds
  that have this status will be retrieved."
- `ListFleetsInput.SortBy` (`CREATED_TIME|LAST_MODIFIED_TIME|NAME`) — `ListFleetsSortedBy` implements all
  three (NAME is the natural construction order, the other two sort explicitly).
- `DescribeTestCasesInput.Filter` (`types.TestCaseFilter{Keyword,Status}`) and
  `DescribeCodeCoveragesInput.{MinLineCoveragePercentage,MaxLineCoveragePercentage,SortBy,SortOrder}` are
  **provably inert, not merely unimplemented**: grepped the whole package for `TestCase{`/`CodeCoverage{`
  construction sites — the only ones are the two `return []TestCase{}, nil` / `return []CodeCoverage{},
  nil` unconditional-empty returns in `reports.go`. No write path anywhere populates either type (matches
  `items_still_open` above, already correctly recorded as a content gap, re-confirmed rather than
  re-derived from the note alone). No legal filter value can change an always-empty result — same
  reasoning as this campaign's other "provably inert" retirements — so `DescribeTestCasesInput.Filter`
  being undeclared in `describeTestCasesInput` is the never-declared axis, not a fixable value-semantics
  bug, and is correctly left alone.

**One new gap found and recorded (not fixed)**: `ListBuildsForProjectInput.SortOrder`'s own doc states
setting it on a project with more than 100 builds must error; `handleListBuildsForProject` never checks
build count before sorting. Missing rejection — validation axis, kept separate from this pass's
value-semantics remit per the campaign's own discipline; see `gaps:` above.

**Strengthened coverage rather than fixed a bug**: the confirmed first-element-only-list shape doesn't
apply anywhere in codebuild's current filter surface — every real `Filter` type here (`ReportFilter`,
`BuildBatchFilter`, `TestCaseFilter`) carries a single-value `Status`/`Keyword` scalar, not a `Values
[]string` list, so no test addition was needed for that specific blind spot (unlike fsx, same pass,
`services/fsx/PARITY.md`). No code or test changes made to this service this pass.

Gates: `go build ./services/codebuild/...`, `go vet ./...` (repo-wide, clean), `go test -race -count=1
./services/codebuild/...`, `golangci-lint run ./services/codebuild/...` (0 issues).

## 2026-09-04 parity sweep: 2 bugs found and fixed (DeleteProject cascade, ListBuildsForProject sort-order limit)

Ran the standard mechanical checks (sentinel round-trip, parsed-then-dropped fields,
lifecycle preconditions, ghost rows after delete, fabricated/unreachable error codes)
across the whole package before pursuing leads. Baseline before any edit: `go build`
clean, `golangci-lint run ./services/codebuild/...` reported 0 issues.

**Bug 1 — DeleteProject cascade-deleted a project's builds; real AWS does not.**
`api_op_DeleteProject.go` (pinned `codebuild@v1.72.4`): "Deletes a build project. When
you delete a project, its builds are not deleted." `projects.go`'s `DeleteProject`
walked the `buildsByProject` index and called `b.builds.Delete(id)` for every build of
the deleted project — the opposite of the documented behavior. This file's own prior
`DeleteProject` PARITY note had (incorrectly) described the cascade as a deliberate
cleanup rather than flagging it, and `janitor_test.go`'s
`TestDeleteProject_CleanupBuilds` asserted the cascade outright — a case of a test
encoding the bug, called out per this campaign's own instructions rather than quietly
rewritten: the test is now `TestDeleteProject_DoesNotCleanupBuilds` and asserts builds
survive project deletion (`BuildCount`/`BuildARNIndexSize`/`BuildsByProjectSize` all stay
at 2, not 0). Fix: `DeleteProject` now only calls `b.projects.Delete(name)`; idempotency
on a nonexistent name is preserved because `store.Table.Delete` is a safe no-op on a
missing key. `DeleteProject` models only `InvalidInputException`
(`botocore codebuild/2016-10-06/service-2.json operations.DeleteProject.errors`) so no
error-path change was needed.
Fail-before: neutered by re-inserting the cascade-delete loop under `if true {}` in
`DeleteProject` (verified by printing the function body post-edit); rerunning
`TestDeleteProject_DoesNotCleanupBuilds` failed with:
`Not equal: expected: 2 actual: 0` on all three assertions (BuildCount,
BuildARNIndexSize, BuildsByProjectSize). Restored from a scratchpad copy and reverified
`0 issues` / all package tests green.

**Bug 2 — ListBuildsForProject didn't enforce its own documented sortOrder limit.**
`api_op_ListBuildsForProject.go`'s `SortOrder` field doc: "If the project has more than
100 builds, setting the sort order will result in an error." (Already correctly
identified as an open gap by the 2026-08-31 gopherstack-uox6 pass but left unfixed.)
`handleListBuildsForProject` (`handler_builds.go`) called `paginateIDs` with whatever
`sortOrder` the client sent regardless of how many builds the project had. Fix: added a
check right after fetching the project's build IDs — `sortOrder != "" && len(ids) >
defaultListPageSize` now returns `%w: sortOrder cannot be set...` wrapping
`ErrValidation` (→ `InvalidInputException`, matching the only error
`ListBuildsForProject` models).
New test `TestHandler_ListBuildsForProject_SortOrderBuildCountLimit`
(`pagination_test.go`) covers three cases: 101 builds + sortOrder → 400; 100 builds +
sortOrder → 200 (boundary); 101 builds + no sortOrder → 200 (unaffected). Fail-before:
neutered the guard's condition to `if false && ...` (verified by printing the line
post-edit and confirming the build still compiled); only the
`over_100_builds_rejects_sort_order` subtest failed, with `Not equal: expected: 400
actual: 200` — the other two subtests correctly still passed, proving the guard's single
condition is exactly what the test exercises. Restored from a scratchpad copy and
reverified `0 issues` / all package tests green.

**Other mechanical checks, no further bugs found**: sentinel round-trip (all three
package sentinels — `ResourceNotFoundException`/`ResourceAlreadyExistsException`/
`InvalidInputException` — are both defined and reachable via `handleError`; no handler
returns any of the other three real CodeBuild error types
(`AccountLimitExceededException`/`OAuthProviderException`/`AccountSuspendedException`),
which is correct since none of those conditions (account-level resource limits, OAuth
provider handshake failures, account suspension) are modeled anywhere in this emulator
and fabricating them would be worse than omitting them. `StatusType`'s `FAILED`/`FAULT`/
`TIMED_OUT` values are declared but structurally unreachable — the janitor's
`advanceInProgressBuilds` only ever advances `IN_PROGRESS` builds to `SUCCEEDED`,
because no build-execution/failure semantics exist in this emulator to source a real
failure from; this is the same category of structural gap as the already-documented
`items_still_open` report-content entries, not a fixable per-op bug, and is left
unfixed here for the same reason. `BuildBatch`'s deeper lifecycle gaps are the
previously-identified unmodelled-capability structural gap (full batch group/environment
lifecycle design), not touched this pass.

Gates: `go build ./services/codebuild/...`, `go test -race -count=1
./services/codebuild/...`, `golangci-lint run ./services/codebuild/...` (0 issues before
and after). Cross-service check: `services/cloudformation/resources_codebuild.go` calls
`InMemoryBackend.DeleteProject` with an unchanged signature — `go test -race -count=1 .
./services/cloudformation/...` passes.

### 2026-09-11 pass (gopherstack-9ckk): BuildBatch redesign

`gopherstack-9ckk` recorded that `BuildBatch` carried a small fraction of the real
`types.BuildBatch` shape (7 fields: id/arn/projectName/status/tags/startTime/endTime) —
unmodeled capability, not a field-copying fix, per the bd note ("no sibling here quietly
getting it right, and no existing state to surface"). This pass modeled it the way AWS
models it, confirmed member-by-member against the pinned SDK
(`aws-sdk-go-v2/service/codebuild@v1.72.4`).

**The AWS model, cited.** `types.BuildBatch` (`types/types.go:302`): `Arn`, `Artifacts
*BuildArtifacts` (gopherstack reuses `*ProjectArtifacts` for this, the same
simplification `Build.Artifacts` already makes — see that field's own doc comment),
`BuildBatchConfig *ProjectBuildBatchConfig` (`types/types.go:1707`: `BatchReportMode`,
`CombineArtifacts`, `Restrictions *BatchRestrictions`, `ServiceRole`, `TimeoutInMins`),
`BuildBatchNumber`, `BuildBatchStatus StatusType` (`types/enums.go:1127`:
`SUCCEEDED|FAILED|FAULT|TIMED_OUT|IN_PROGRESS|STOPPED`), `BuildGroups []BuildGroup`
(`types/types.go:519`), `BuildTimeoutInMinutes`, `Cache`, `Complete`, `CurrentPhase`,
`DebugSessionEnabled`, `EncryptionKey`, `EndTime`, `Environment *ProjectEnvironment`,
`FileSystemLocations`, `Id`, `Initiator`, `LogConfig *LogsConfig`, `Phases
[]BuildBatchPhase` (`types/types.go:464`: `Contexts`, `DurationInSeconds`, `EndTime`,
`PhaseStatus StatusType`, `PhaseType BuildBatchPhaseType`, `StartTime`), `ProjectName`,
`QueuedTimeoutInMinutes`, `ReportArns`, `ResolvedSourceVersion`, `SecondaryArtifacts`,
`SecondarySourceVersions`, `SecondarySources`, `ServiceRole`, `Source *ProjectSource`,
`SourceVersion`, `StartTime`, `VpcConfig`. `BuildGroup` (`types/types.go:519`):
`CurrentBuildSummary *BuildSummary`, `DependsOn []string`, `Identifier`,
`IgnoreFailure`, `PriorBuildSummaryList []BuildSummary`. `BuildSummary`
(`types/types.go:650`): `Arn`, `BuildStatus StatusType`, `PrimaryArtifact
*ResolvedArtifact` (`types/types.go:2468`: `Identifier`, `Location`, `Type`),
`RequestedOn`, `SecondaryArtifacts []ResolvedArtifact`. `Build.BuildBatchArn`
(`types/types.go:67`) links a child build back to its batch.
`StartBuildBatchInput` (`api_op_StartBuildBatch.go:28`) carries the *Override fields
gopherstack's `StartBuildBatchConfig` mirrors 1:1 (see its own doc comment for the three
fields it deliberately omits: `IdempotencyToken`, `LogsConfigOverride`, and the
`FleetOverride`/`HostKernelOverride`/`AutoRetryLimitOverride` `StartBuildInput` has that
`StartBuildBatchInput` simply doesn't declare). This confirms the issue's own framing:
a batch's `Environment`/`Source`/`Artifacts`/`Cache` default to the project's and can
diverge via these overrides, exactly like `StartBuild` already does for a plain build —
that divergence is now real, not just theoretically possible.

**Batch definition parsing** (`batchspec.go`, new file): the buildspec `batch:` section
is now actually parsed (YAML, `gopkg.in/yaml.v3`, already a direct dependency elsewhere
in this repo — `cloudformation/template.go`, `apigateway/import.go`, etc.). `build-list`
(flat, no dependencies) and `build-graph` (`depend-on` ordering, cycle-checked) are
fully implemented, including each node's own `buildspec`/`env` (compute-type, image,
type, privileged-mode, variables) overrides, layered onto the batch's own environment.
`build-matrix` is expanded (static env layered under the cross product of dynamic
image/compute-type/type/privileged-mode/variables lists, max 100 builds); `build-fanout` isn't a real CodeBuild
buildspec keyword (confirmed: AWS's own "Batch build buildspec reference" documents
exactly `build-list`/`build-matrix`/`build-graph`) so it was not modeled. A buildspec
with no `batch:` section at all returns the real error: `InvalidInputException` (`ErrValidation`) —
verified as the right exception *type* (StartBuildBatch's `deserializers.go` handler
is the same generic `awsAwsjson11_deserializeOpErrorStartBuildBatch` shape used by every
op, driven entirely by the server's runtime `__type`/`message`, not a per-op enumerated
list — AWS doesn't publish the exact server-side message text in the client SDK, so
`errNoBatchConfig`'s message string is descriptive, not a verified literal, same
disclosure this pass makes explicit in the code comment next to it).

**How children are spawned and dependencies ordered.** Builds in this emulator don't
complete synchronously inside `StartBuild` — they stay `IN_PROGRESS` until the
`Janitor`'s tick advances them (`janitor.go`, pre-existing). So a build-graph's
dependency ordering rides that same mechanism rather than anything new:
`StartBuildBatch` starts every group with no unmet dependencies immediately
(`startBatchChildBuild`, a real `Build` with `BuildBatchArn` set, sharing the batch's
resolved environment); a group with dependencies is left with no `CurrentBuildSummary`
until they resolve. `reconcileBatch` (called both at `StartBuildBatch`/
`RetryBuildBatch` and, critically, from the Janitor's `advanceBuildsLocked` after it
flips a tick's `IN_PROGRESS` builds to `SUCCEEDED`) refreshes each started group's
summary from its live child, starts any now-eligible group, and derives the batch's
overall status. No extra backend-only scheduling state was needed for this: `BuildGroup`
already carries `Identifier`/`DependsOn`/`IgnoreFailure`/`CurrentBuildSummary`, which is
enough to resume purely from the persisted `BuildBatch` record (see snapshot decision
below) — restart-safe by construction, not by extra bookkeeping.

**How batch status derives.** `deriveBatchStatus` (`build_batches.go`) matches the
issue's own framing: `IN_PROGRESS` while any group is neither terminal nor permanently
blocked, `SUCCEEDED` once every group has (or ignored its own failure via
`IgnoreFailure`), otherwise `FAILED`. A group whose dependency failed (and didn't
ignore it) is classified `blocked` — it will never get a `CurrentBuildSummary`, so it
must still count toward `FAILED` rather than stall the batch at `IN_PROGRESS` forever.
`StopBuildBatch` is the one status transition NOT derived: it force-stops every
in-progress child and sets `STOPPED` directly, matching the issue's own framing exactly.

**Disclosed** (see `structural_gaps:` above): `CombineArtifacts`/`BatchReportMode` are
passthrough config only, no real effect.

**Snapshot decision.** All `Build`/`BuildBatch` changes are additive fields — no
existing field's JSON key or type changed. `backendSnapshot` gained one new additive
map field, `buildBatchNumbers` (tracks each project's next `BuildBatchNumber`, matching
real AWS's per-project monotonic numbering that survives individual batch deletion —
`types/types.go:313`'s doc comment). `codebuildSnapshotVersion` (currently `2`) was left
unchanged: `go test ./pkgs/persistence/... -run TestSnapshotVersionGuard` failed exactly
as its own message predicts for a purely-additive change ("every old field is still
present unchanged, so the diff is additive only and needs no bump") and was accepted via
`-update`. Inventory diff (`pkgs/persistence/testdata/snapshot_inventory.json`): one new
`Build` field (`BuildBatchArn`), four new types (`BuildGroup`, `BuildSummary`,
`BuildBatchPhase`, `ResolvedArtifact`), `BuildBatch` grew from 7 fields to the full
shape above, and `backendSnapshot` gained `buildBatchNumbers` — no existing entry in
that file changed or was removed.

**Tests.** `build_batches_graph_test.go` (new, through the real typed
`aws-sdk-go-v2/service/codebuild` client, matching this package's
`newTestCodeBuildClient` convention): `TestStartBuildBatch_BuildGraph` drives a 3-node
build-graph (`c` depends on `a`, `b`) to `SUCCEEDED`, asserting `BuildGroups`'
`DependsOn`/`CurrentBuildSummary` shape, a real child's `BuildBatchArn` +
inherited environment via `BatchGetBuilds`, and `ListBuildsForProject` including all 3
children. `TestStartBuildBatch_EnvironmentOverride` proves an environment override
reaches the batch's child but never mutates the project (`BatchGetProjects` after).
`TestStartBuildBatch_MaximumBuildsAllowedExceeded` and
`TestStartBuildBatch_NoBatchSection` (table: missing section, empty buildspec) assert
the real `InvalidInputException`. `TestStopBuildBatch_StopsInProgressChildren` asserts
every started child reads `STOPPED` after `StopBuildBatch`. `runJanitorUntilBatchTerminal`
drives the Janitor's `SweepOnce` (no `time.Sleep`, no real timer) inside
`require.Eventually` until the batch leaves `IN_PROGRESS`. All five fail against the
pre-fix code: the old `BuildBatch` had no `BuildGroups`/`Environment` fields at all (the
SDK response simply decodes them as empty/nil, so every `require.Len`/`require.NotNil`
above them fails), `StartBuildBatch` never validated the buildspec (so the two
error-path tests get a 200 where they expect 400), and `StopBuildBatch` never touched
children (though `TestStopBuildBatch_StopsInProgressChildren`'s own pre-stop
`require.Len(startOut.BuildBatch.BuildGroups, 3)` already fails there independently).
Existing tests updated for the new "a project's buildspec needs a `batch:` section to
start a batch" precondition: `build_batches_test.go`/`pagination_test.go` (added
`createBatchProject`/`testSingleNodeBatchSpec`, a single-node `build-list`, to
`handler_test.go`), `janitor_test.go`/`persistence_test.go` (added the same buildspec to
their direct-backend project setup and threaded `StartBuildBatch`'s new
`StartBuildBatchConfig` parameter). `persistence_test.go`'s full-state round-trip test
now expects 2 builds for `proj1` (the standalone `StartBuild` plus the batch's 1
build-list child) rather than 1 — a real behavior change (batch children are now real,
listable `Build` records), not a loosened assertion.

Gates: `go build ./...` (whole module), `go vet ./...`, `go test -count=1
./services/codebuild/... ./pkgs/persistence/...`, `go test -race -count=1
./services/codebuild/...`, `golangci-lint run ./services/codebuild/...` — 0 issues
before code existed and 0 issues after (`fieldalignment -fix` applied to the four new
structs; `unused`/`goconst`/`golines`/`nolintlint`/`govet-shadow` findings during
development were all fixed, not suppressed).

## 2026-09-12 (typed client coverage sweep, gopherstack-n3zi)

Drove the 38 previously-typed-client-uncovered ops through a real aws-sdk-go-v2
client in `realclient_fleet_build_and_report_management_test.go`: fleet lifecycle
(CreateFleet/BatchGetFleets/ListFleets/UpdateFleet/DeleteFleet), report group +
report lifecycle (DeleteReport/DescribeCodeCoverages/DescribeTestCases/
GetReportGroupTrend/ListReportGroups/ListReports/ListReportsForReportGroup/
ListSharedReportGroups/UpdateReportGroup, reports seeded via the existing
`AddReportInternal` test helper since CodeBuild has no direct report-create
API), build batch + build lifecycle (DeleteBuildBatch/ListBuildBatches/
ListBuildBatchesForProject/RetryBuildBatch/ListBuilds/StopBuild/
BatchDeleteBuilds), sandbox + command execution lifecycle
(BatchGetCommandExecutions/ListCommandExecutionsForSandbox/ListSandboxes/
ListSandboxesForProject/StartSandboxConnection/StopSandbox),
ImportSourceCredentials/ListSourceCredentials, CreateWebhook/UpdateWebhook/
DeleteWebhook, PutResourcePolicy/GetResourcePolicy/DeleteResourcePolicy,
ListCuratedEnvironmentImages, UpdateProjectVisibility/ListSharedProjects, and
InvalidateProjectCache.

**One real wire bug found and fixed**: `StartSandboxConnection`'s response was
a fabricated `{"endpoint": "wss://..."}` object -- a field the real
`StartSandboxConnectionOutput` does not have at all. The real member is
`ssmSession`, an `SSMSession{sessionId,streamUrl,tokenValue}` object
(codebuild@v1.72.4 `api_op_StartSandboxConnection.go:38-41`,
`types/types.go:2805`, confirmed against the deserializer's own
`case "ssmSession"` at `deserializers.go:16919`). A real client's
`out.SsmSession` was always `nil` regardless of what gopherstack sent --
this op's wire grade was already disclosed as `partial` in PARITY.md's ops
table for a different, legitimate reason (no real Session Manager streaming
is simulated), but the *shape* itself being wrong was undiscovered until
decoded through a real typed client. Fixed by adding an `SSMSession` type
(models.go) and emitting it with synthesized placeholder values; the
"no real interactive terminal" limitation remains and is unchanged (see
ops-table note). This is not a persisted (`backendSnapshot`) field --
`StartSandboxConnection`'s output is ephemeral, not stored on `Sandbox` --
so no `snapshot_inventory.json` change was needed for this fix, confirmed by
`TestSnapshotVersionGuard` staying green throughout.

No other bugs found across the remaining 37 ops; all passed on the first
correctly-shaped request, consistent with this service's dense prior audit
history (2026-08-13/23/29/31, 2026-09-04 passes already listed above).

Gates: `go build ./...` (whole module, clean). `go vet ./services/codebuild/...`
clean. `go test -race -count=1 ./services/codebuild/...` and
`./pkgs/persistence/...` clean (no snapshot diff). `golangci-lint run
--new-from-rev=HEAD ./services/codebuild/...` 0 issues. `go run
./cmd/paritylint` stayed at 0 FAIL (missing-items-still-open) throughout. No
version bump; no `items_still_open` changes needed (the one bug found was
fixed outright, not disclosed as a new gap).

## 2026-09-13 (gopherstack-xhu2t reqfielddiff campaign, non-query-protocol slice)

`cmd/reqfielddiff` flagged 7 tier-1 fields. Three were false positives,
already declared and applied: `CreateProject.SourceVersion`/
`UpdateProject.SourceVersion` (handler_projects.go, projects.go:215-216) and
`CreateProject.TimeoutInMinutes` (handler_projects.go:31, projects.go:246-247).

The other four were real:

- `ImportSourceCredentials.ShouldOverwrite`: decoded nowhere before this
  pass, so any value (including the real default of `true`) had no effect
  -- a re-import for a serverType that already had stored credentials always
  silently overwrote them. Now decoded and enforced:
  `ShouldOverwrite=false` against an existing serverType credential rejects
  with `ResourceAlreadyExistsException` (`ErrAlreadyExists`); unset or
  `true` still overwrites, matching the real documented default.
- `DescribeTestCases.MaxResults`/`NextToken`, `ListSharedProjects.
  MaxResults`, `ListSharedReportGroups.MaxResults`: none of the three input
  structs decoded pagination at all. All three operate over lists this
  backend can never grow past zero/one page today (no test-case-content
  ingestion pipeline for DescribeTestCases; no cross-account resource-
  sharing model at all for the two ListShared* ops -- both pre-existing,
  disclosed gaps, see `items_still_open`/the `ListSharedProjects`/
  `ListSharedReportGroups` op rows above), so truncation itself can't be
  demonstrated with real data. Wired anyway (via the existing
  `paginateIDs`/new `paginateTestCases` helpers in pagination.go) because
  the fields are real, and correctly proven via the other observable
  effect available: a malformed `NextToken` is now rejected
  (`page.ValidateToken`) instead of being silently ignored, which was the
  actual pre-fix behavior for all three.

New tests: `TestImportSourceCredentials_ShouldOverwrite` and
`TestPaginationParams_HonourMalformedNextToken` (table-driven, covering all
three pagination ops) in
realclient_fleet_build_and_report_management_test.go, driven through the
real `aws-sdk-go-v2/service/codebuild` client.

Gates: `go build ./...` (whole module) clean; `go vet
./services/codebuild/...` clean; `go test -race -count=1 -p 2
./services/codebuild/...` `ok`; `golangci-lint run --concurrency 2
--new-from-rev=HEAD ./services/codebuild/...` 0 issues; `go run
./cmd/paritylint` 0 FAIL. No persisted fields changed, no inventory rows,
no version bump.

## Notes (2026-10-03 pass — gopherstack-uox6 value-semantics audit)

Audited clean: sortOrder/sortBy, build-batch and report status filters. No change.

## 2026-10-04 (gopherstack-jrfzw multi-region)

codebuild is region-isolated: Projects, builds, batches, report groups and source credentials live per region; each sibling runs its own build janitor. CodePipeline Build actions start builds in the pipeline region. Tagging bridge not wired (none before). Per-region sibling handlers via `pkgs/regionpeers`; snapshots gain an additive `regions` key only when a sibling exists (no version bump; older snapshots restore). `NewHandler` alone stays single-region. Proof: `TestHandler_MultiRegionIsolation`, `TestHandler_MultiRegionPersistence`, `TestRegionIsolation/codebuild`. Limitation: the dashboard shows the home region only.

## 2026-10-05 (reqfielddiff tier-2 pagination)

FIXED: DescribeCodeCoverages now takes maxResults/nextToken and rejects a malformed token with InvalidInputException (`TestPaginationParams_HonourMalformedNextToken`). RECORDED: DescribeCodeCoverages min/max coverage and sort members and DescribeTestCases Filter are unsupported because both ops always return an empty list (no coverage/test-case ingestion), so a filter has nothing to act on.

## 2026-10-05 (reqfielddiff, dropped request members)

StartBuild, RetryBuild, StartBuildBatch, RetryBuildBatch and StartSandbox honour IdempotencyToken: a repeat within five minutes returns the original resource, a repeat with different parameters is InvalidInputException (the real mismatch code is undocumented), and the memo is capped at 1024 entries. StartBuild and StartBuildBatch apply LogsConfigOverride; builds report the effective CloudWatch/S3 logs configuration in `logs` and batches in `logConfig`. UpdateProjectVisibility stores ResourceAccessRole. Proof: `dropped_members_sdk_test.go`. The memo is not persisted; Build.Logs gains additive omitempty `cloudWatchLogs`/`s3Logs`.

## 2026-10-05 (input enum validation)

40 request members typed as SDK enums are now checked against the SDK `Values()` and an unknown value is InvalidInputException (Create/UpdateFleet compute/environment/overflow, CreateReportGroup type, Create/UpdateWebhook buildType, DescribeCodeCoverages sortBy/sortOrder, ImportSourceCredentials, RetryBuildBatch, StartBuild/StartBuildBatch overrides, UpdateProjectVisibility, shared-resource sortBy and every List* sortOrder). Proof: `TestSDK_EnumInputValidation` (rejects an invalid value, accepts every `Values()` entry). RECORDED: StartCommandExecution type is not validated because existing tests send `COMMAND` while `types.CommandType` only lists `SHELL`; DescribeCodeCoverages sortBy/sortOrder are validated but have no effect (the op always returns an empty list).

## 2026-10-09 realism pass

Build IDs are `project:<uuid>`. When the janitor completes a build it records the full phase timeline (QUEUED through FINALIZING, then COMPLETED). StopBuild on a finished build returns it unchanged instead of rewriting SUCCEEDED to STOPPED. Create/UpdateProject validate the name pattern, timeouts (5-2160, queued 5-480) and environment/source/artifacts enums; StartBuild bounds timeoutInMinutesOverride. NotFound/AlreadyExists carry AWS-style messages and no code prefix. Lenient on purpose: serviceRole is not ARN-checked (fixtures use placeholders). Tests: realism_validation_test.go.

## 2026-10-17 docker build engine (gopherstack-49qct.14)

Opt-in `--codebuild-engine=docker` (`CODEBUILD_ENGINE`; default `stub`, behaviour unchanged) makes
`StartBuild` run the buildspec in a container via `pkgs/container` (`--codebuild-engine-image`
stands in for `aws/codebuild/*`; custom images are used as-is).

- Source: S3 zip/object (emulator S3), CODECOMMIT (emulator codecommit tree at `sourceVersion`),
  NO_SOURCE / CODEPIPELINE; buildspec from `buildspecOverride`, inline project buildspec, an
  `arn:aws:s3:::` buildspec, a path in the source, or `buildspec.yml`.
- Phases: QUEUED, PROVISIONING, DOWNLOAD_SOURCE, INSTALL, PRE_BUILD, BUILD, POST_BUILD,
  UPLOAD_ARTIFACTS, FINALIZING, COMPLETED with real start/end/duration and failure contexts
  (`COMMAND_EXECUTION_ERROR`, `YAML_FILE_ERROR`, `CLIENT_ERROR`, `BUILD_TIMED_OUT`). Buildspec 0.2
  shares one shell per phase (cwd and exports persist across phases); 0.1 runs one shell per command.
  `finally` always runs; `on-failure: CONTINUE` proceeds (build still ends FAILED), `ABORT` stops.
  Unset on-failure: install/pre_build failure skips the rest, a build failure still runs post_build.
  These transition rules are from the CodeBuild docs as recalled, not SDK-verified.
- Env: buildspec variables < project < `environmentVariablesOverride`; PARAMETER_STORE and
  SECRETS_MANAGER (`id:json-key:stage:version`) resolve from the emulator's ssm/secretsmanager and are
  masked in logs; `CODEBUILD_*`, `AWS_REGION` set; `CODEBUILD_BUILD_SUCCEEDING` per phase.
- Logs: CloudWatch group/stream default `/aws/codebuild/<project>` / build uuid, S3 logs `.gz`.
- Artifacts: files / discard-paths / base-directory / name, NONE or ZIP packaging, BUILD_ID namespace,
  secondary-artifacts, to the emulator's S3.
- `StopBuild` kills the container (STOPPED); `timeoutInMinutes` yields TIMED_OUT. The janitor skips
  builds the engine is executing. Open items are in `items_still_open`.

### 2026-11-13

- Reports follow the Quotas page (limits.html, Reports): at most 500 test cases are stored per report and Report.truncated is set beyond that (the summary still counts every parsed case); a report and its test cases/coverage rows carry expired = created + 30 days and an expired report is no longer listed or readable (types.Report.Expired doc).
- GetReportGroupTrend computes stats (average/max/min) and rawData over the group's newest reports (NumOfReports, default and cap 100) from the stored summaries. Unverified: DURATION is reported in nanoseconds (summary durationInNanoSeconds), PASS_RATE as succeeded/total*100, values are plain decimal strings, rawData is newest first, and a field of the other report kind is skipped rather than rejected; the SDK documents none of these.

## Emulator choices where the vendor is silent

- Git sources are cloned with the host git CLI (not inside the build container), so git must be installed on the emulator host; file:// locations are rejected unless EngineConfig.AllowFileGitSources is set (deliberate restriction, no CLI flag); PR refs map pr/N to GitHub refs/pull, GitLab refs/merge-requests and Bitbucket Server refs/pull-requests (Bitbucket Cloud exposes no PR refs); gitCloneDepth 0 is a full clone.
- Engine logs stream line by line when the container runtime implements container.StreamExecer (DockerRuntime does); any other EngineRuntime falls back to buffered per-script output.
- Reports: LCOV INFO is not parsed (the buildspec file-format list documents only CLOVERXML, COBERTURAXML, JACOCOXML and SIMPLECOV for coverage). Raw-data export keys are `<path>/<report id>/<file>` (or `<path>/<report id>.zip` for ZIP packaging); the docs state the settings (bucket, path, packaging, encryption) but not the key layout; encryption settings are stored, not applied.
- Cache: keyed entries and local caches are never evicted (caching-s3.html and caching-local.html document no expiry); without a key one archive per project is used (S3: <prefix>/<project>/cache.tar.gz); absolute cache paths archive the directory before the first glob character; caches are saved only when no phase failed; LOCAL_DOCKER_LAYER_CACHE mounts /var/lib/docker for privileged builds only; LOCAL_SOURCE_CACHE applies to git sources only, as caching-local.html states.
- Batch builds: BuildBatchConfig.CombineArtifacts is config-only because the batch-build and create-project pages say only that artifacts are combined "into a single location" and give no layout; batch-level reports/artifacts are not aggregated.
- Buildspec: proxy is parsed and ignored (no explicit proxy server exists to route uploads and logs through); runtime-versions logs the selection and installs nothing because curated images map onto EngineConfig.DefaultImage, and no error for an unsupported runtime version is documented; an exported variable unset at the end of the build is skipped silently; env.shell powershell.exe/cmd.exe are accepted and ignored on Linux containers; AWS_ENDPOINT_URL and credentials are injected only when the app wires the endpoint, service-specific AWS_ENDPOINT_URL_* are deliberately not set.

## External effects that are recorded, not performed

- reportBuildStatus/buildStatusConfig and BatchReportMode: the commit status CodeBuild would send to the Git host is logged ("would report build status", engine_status_report.go) at build start and end; no Git-host API is called.

## Source auth resolution

ProjectSource.auth (primary and secondary sources, StartBuild sourceAuthOverride) is validated: type is required and one of OAUTH, CODECONNECTIONS, SECRETS_MANAGER; the resource of the last two must be a connection or Secrets Manager secret ARN (ImportSourceCredentialsInput.Token docs: connectionArn / secretArn). ImportSourceCredentials with those auth types stores the ARN as SourceCredentialsInfo.resource, not as a bearer token.

- SECRETS_MANAGER: the docker engine reads the secret from the emulated Secrets Manager (same account and Region as the project) and requires the documented JSON object {ServerType, AuthType (PERSONAL_ACCESS_TOKEN or BASIC_AUTH), Token, Username} (docs.aws.amazon.com/codebuild/latest/userguide/asm-create-secret.html); a mismatch fails the build in DOWNLOAD_SOURCE without echoing the token.
- CODECONNECTIONS: the connection must exist in the emulated CodeConnections and be AVAILABLE, else the build fails in DOWNLOAD_SOURCE.
- OAUTH: the OAuth credential is console-created (ImportSourceCredentials docs), so the clone uses the credentials imported for the source server type.
- No `auth` or OAUTH: the clone uses the credentials imported for the source server type; an imported SECRETS_MANAGER or CODECONNECTIONS credential (stored as `resource`) is resolved like a project-level auth of that type. The secret or connection ARN must be in the project's account and Region.

## Emulator choices where the vendor is silent

- A CODECONNECTIONS connection yields no provider token: neither the SDK documentation (types.SourceAuth) nor the CodeConnections API says how CodeBuild obtains one, and services/codeconnections holds none. The clone proceeds without a token after logging "would obtain a provider token from the connection".
