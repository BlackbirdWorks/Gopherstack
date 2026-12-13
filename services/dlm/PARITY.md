---
service: dlm
sdk_module: aws-sdk-go-v2/service/dlm@v1.47.1   # version audited against (go.mod pin)
last_audit_commit: ed6ef1a53
last_audit_date: 2026-10-10
overall: A            # gopherstack-x009: DefaultPolicy echo + LimitExceededException quota added; StatusMessage confirmed honest
ops:
  CreateLifecyclePolicy: {wire: ok, errors: ok, state: ok, persist: ok, note: "rejects missing Description/ExecutionRoleArn with InvalidRequestException (both are required members of the real CreateLifecyclePolicyInput). PolicyDetails is stored as an opaque map[string]any and round-tripped verbatim, so every nested member documented in the real types.PolicyDetails (Actions, CopyTags, CreateInterval, CrossRegionCopyTargets, EventSource, Exclusions, ExtendDeletion, Parameters, PolicyLanguage, PolicyType, ResourceLocations, ResourceType, ResourceTypes, RetainInterval, Schedules[].{CreateRule,RetainRule,FastRestoreRule,ArchiveRule,CrossRegionCopyRules,DeprecateRule,ShareRules,TagsToAdd,VariableTags}, TargetTags) survives Create->Get unmodified; ResourceTypes/TargetTags/Schedules[].TagsToAdd are additionally decoded for GetLifecyclePolicies filtering (see models.go). FIXED 2026-08-08 (gopherstack-ks2s.12): the top-level [Default policies only] request members (CopyTags, CreateInterval, CrossRegionCopyTargets, DefaultPolicy, Exclusions, ExtendDeletion, RetainInterval -- aws-sdk-go-v2/service/dlm@v1.39.4/api_op_CreateLifecyclePolicy.go:65-138) were entirely absent from the handler's request struct and silently dropped. Now accepted and folded into the stored PolicyDetails document under the identical member names types.PolicyDetails documents for them (types/types.go:512-648), with DefaultPolicy (VOLUME/INSTANCE) mapped to PolicyDetails.ResourceType (types/types.go:614-622, same enum) plus PolicyLanguage=SIMPLIFIED -- see defaultPolicyFields in models.go. FIXED 2026-08-10 (gopherstack-x009): now enforces LimitExceededException once the backend already holds maxPoliciesPerRegion (100) policies -- AWS's documented default \"Policies per Region\" quota (adjustable; quota code L-5407D8DA, docs.aws.amazon.com/general/latest/gr/dlm.html), matching the modeled error catalog (types/errors.go:70, LimitExceededException.ErrorFault==FaultClient)."}
  GetLifecyclePolicy: {wire: ok, errors: ok, state: ok, persist: ok, note: "full LifecyclePolicy shape; DateCreated/DateModified are ISO8601 strings on the wire (smithytime.ParseDateTime), not epoch-seconds -- Go's default time.Time JSON marshaling already matches, do not re-flag. StatusMessage field added 2026-08-07 (gopherstack-x009): threaded through storedPolicy/Policy/wire response; always empty since this backend's state machine never produces GettablePolicyStateValuesError, but now present on the wire rather than entirely absent, matching the real LifecyclePolicy shape -- verified as an honest gap, not a stub: StatusMessage is real AWS's free-text description of why a policy landed in ERROR (types/types.go:432-433), a state this backend's create/update/delete state machine (ENABLED/DISABLED only) never produces. FIXED 2026-08-10 (gopherstack-x009): the response now also carries the top-level DefaultPolicy bool (types/types.go:405-411), derived (not separately stored) from whether the stored PolicyDetails.PolicyLanguage equals SIMPLIFIED -- the same signal defaultPolicyFields.applyTo sets on every default-policy Create, so there is no separate piece of state that could drift out of sync with it."}
  GetLifecyclePolicies: {wire: ok, errors: ok, state: ok, persist: ok, note: "policyIds/resourceTypes/targetTags/tagsToAdd all correctly read as repeated query keys via q[key]; PolicyType present on every summary. FIXED 2026-08-10 (gopherstack-x009): LifecyclePolicySummary also carries a top-level DefaultPolicy bool (types/types.go:449), same derivation as GetLifecyclePolicy."}
  UpdateLifecyclePolicy: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED this sweep: Description/ExecutionRoleArn are now *string end-to-end (StorageBackend interface, handler request struct, backend), so an explicit empty string (\"Description\":\"\") clears the field while an omitted key leaves it unchanged -- matches the real UpdateLifecyclePolicyInput, whose serializer (awsRestjson1_serializeOpDocumentUpdateLifecyclePolicyInput) only omits a wire key when the *string pointer itself is nil. State intentionally stays a plain string: SettablePolicyStateValues is a non-pointer value type on the wire and the real serializer only emits it `if len(State) > 0`, so an explicit empty State is not constructible even by the real SDK -- no gap there. FIXED 2026-08-08 (gopherstack-ks2s.12): the same top-level [Default policies only] members as Create (minus DefaultPolicy, which UpdateLifecyclePolicyInput has no member for -- api_op_UpdateLifecyclePolicy.go:39-97, policy type can't change post-creation) are now accepted and merged into the existing stored PolicyDetails under lock (StorageBackend.UpdateLifecyclePolicy's new defaultPolicyOverrides param), so a PATCH that omits PolicyDetails entirely can still patch e.g. RetainInterval without clobbering Schedules/other nested fields."}
  DeleteLifecyclePolicy: {wire: ok, errors: ok, state: ok, persist: ok}
  TagResource: {wire: ok, errors: ok, state: ok, persist: ok}
  UntagResource: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED this sweep: tagKeys query values were read via a manual strings.SplitSeq(rawQuery, \"&\") + CutPrefix loop that never percent-decoded the value, unlike the real SDK wire format (encoder.AddQuery(\"tagKeys\") -> url.Values.Encode(), standard percent/plus escaping per encode.go's Encoder.Encode). A tag key containing a space, '=', '&', or '%' would silently fail to match the stored (decoded) key and UntagResource would no-op. Switched to c.Request().URL.Query()[\"tagKeys\"], which decodes correctly."}
  ListTagsForResource: {wire: ok, errors: ok, state: ok, persist: ok}
families:
  routing: {status: ok, note: "FIXED this sweep: RouteMatcher's /tags/{arn} branch hardcoded an \"arn:aws:dlm:\" prefix check, but pkgs/arn.Build (used by this same backend's CreateLifecyclePolicy to mint PolicyArn) derives the ARN partition from the region (aws-us-gov, aws-cn, aws-iso, aws-iso-b via arn.PartitionForRegion) -- a backend constructed with a GovCloud/China/ISO region produced PolicyArn values the router would then refuse to accept on TagResource/UntagResource/ListTagsForResource, a self-inconsistency within the service (Create/Get worked, Tag* silently 404/unrouted). Replaced with isDLMResourceARN, a partition-agnostic arn:<partition>:dlm:... check. classifyPath/RouteMatcher otherwise correctly disambiguate GET /policies (list) vs GET /policies/{id} (get), and PATCH for UpdateLifecyclePolicy, per generated serializers.go opPath templates."}
gaps: []
items_still_open: []
deferred: []
leaks: {status: clean, note: "one scheduler ticker goroutine per region handler (scheduler.go) started via worker.SingleRun in StartWorker and stopped in Shutdown; store.Table + lockmetrics.RWMutex only; TagResource/UntagResource/ListTagsForResource operate on the policy's own Tags map (no secondary tag-store row to leak on delete) -- DeleteLifecyclePolicy removes the whole storedPolicy row, tags included"}
---

## Notes

### 2026-10-10 realism pass

- State must be ENABLED or DISABLED (SettablePolicyStateValues) on create and update.
- Custom EBS snapshot policies validate ResourceTypes (VOLUME/INSTANCE), at most 50 TargetTags and 4 schedules, CreateRule (Interval 1/2/3/4/6/8/12/24 with HOURS, not both Interval and CronExpression, Times as hh:mm) and RetainRule (exactly one of Count 1-1000 or Interval with a DAYS/WEEKS/MONTHS/YEARS unit). Default, image and event-based policies are not inspected.
- PolicyId now has 17 hex digits like real ids (`policy-0123456789abcdef0`); existing ids restore unchanged.
- Error messages drop the duplicated code prefix.
- Kept lenient: PolicyDetails is optional and TargetTags/RetainRule are not required, matching the many in-repo fixtures that create bare policies.
- Tests: policy_validation_test.go.

### 2026-09-19 (gopherstack-op3e census): "/tags/" prefix shadow (amplify/eks/accessanalyzer) -- false positive

cmd/routecollisions flags amplify/eks/accessanalyzer as unguarded winners
over dlm's "/tags/" claim; each actually scopes by ARN service segment
(isDLMResourceARN's counterpart on their side). Confirmed with a real
dlm SDK client through a shared registry with all three registered ahead
of it (tags_routing_cross_service_test.go): still gets dlm's own
ResourceNotFoundException. No code change.

### 2026-09-18 (gopherstack-21my): per-item response field sweep -- clean

Diffed all 8 dlm ops' response item fields against the pinned
`dlm@v1.39.4` SDK (`cmd/structfielddiff`, cross-checked wire key casing
against `deserializers.go`'s `case "..."` switches directly). `PolicySummary`
(GetLifecyclePolicies' item) carries exactly the 6 real
`types.LifecyclePolicySummary` members (DefaultPolicy, Description,
PolicyId, PolicyType, State, Tags) under the exact same PascalCase wire
keys; `Policy` (GetLifecyclePolicy) carries exactly the 11 real
`types.LifecyclePolicy` members. No fabricated members, no dropped
members, no case/name mismatches -- the prior sweeps (x009, ks2s.12)
already closed this service's per-item gaps as a side effect of their
top-level field work. `cmd/overwidecandidates` reports no candidates for
dlm. No bugs found this pass; no code changes.

### 2026-09-18 (reqfielddiff tier-1): GetLifecyclePolicies.DefaultPolicyType -- false positive

Already read: handler.go:281 decodes the `defaultPolicyType` query param and
lifecycle_policies.go:113 filters on it via matchesDefaultPolicyType.

- Protocol: restjson1. Base paths: `POST /policies` (Create), `GET /policies`
  (list summaries), `GET /policies/{policyId}` (get one), `PATCH
  /policies/{policyId}` (Update), `DELETE /policies/{policyId}` (Delete),
  `/tags/{resourceArn}` (POST/DELETE/GET for Tag/Untag/ListTags).

- **Repeated-query-key wire format**: DLM's list-valued query filters
  (`policyIds`, `resourceTypes`, `targetTags`, `tagsToAdd`) are all serialized
  by the real SDK as the *same query key repeated once per value*
  (`encoder.AddQuery("policyIds")` in a loop), never comma-joined. A handler
  reading these via `url.Values.Get(key)` will silently see only the first
  value. Use `url.Values` map-index (`q["policyIds"]`) to get all of them.
  This was the core bug found this sweep (`handler.go`'s
  `handleGetLifecyclePolicies`), and it had NOT been caught by the pre-existing
  unit tests because none of them exercised more than one filter ID over HTTP.

- **targetTags / tagsToAdd wire format**: each entry is a `"key=value"`
  string (not JSON), matched against `PolicyDetails.TargetTags` ({Key,Value}
  pairs) and against every `PolicyDetails.Schedules[*].TagsToAdd` ({Key,Value}
  pairs) respectively. AWS semantics are ANY-of-list-of-filters against
  ANY-of-the-policy's-tags (i.e. a policy matches if at least one filter pair
  is present somewhere in the relevant tag list); confirmed against
  `types.LifecyclePolicySummary`/`types.PolicyDetails` in the vendored SDK
  (`aws-sdk-go-v2/service/dlm@v1.37.2/types/types.go`).

- **LifecyclePolicySummary vs LifecyclePolicy**: the summary shape used by
  GetLifecyclePolicies additionally carries `PolicyType` (missing before this
  sweep) but does NOT carry `PolicyArn`/`ExecutionRoleArn`/`PolicyDetails`/
  `StatusMessage`/`DateCreated`/`DateModified` -- those are exclusive to the
  full `LifecyclePolicy` shape returned by GetLifecyclePolicy. Do not merge
  the two response builders.

- **Timestamps are ISO8601, not epoch-seconds**: confirmed directly against
  `deserializers.go`'s `awsRestjson1_deserializeDocumentLifecyclePolicy`,
  which calls `smithytime.ParseDateTime` (RFC3339/RFC3339Nano) on
  `DateCreated`/`DateModified`. Go's default `time.Time` JSON marshaling
  (RFC3339Nano) is directly compatible, so `handler.go` emitting `time.Time`
  values as-is is already wire-correct -- do not "fix" this to epoch-seconds
  in a future pass.

- PolicyID format `policy-<16-hex-digit-counter>` (monotonic, not
  cryptographically random) is an intentional, accepted simplification
  consistent with other services in this codebase; AWS's own IDs are opaque
  and clients must not assume a specific format beyond the `policy-` prefix
  (which round-trips correctly).

- Required-field validation added in a prior sweep (`ExecutionRoleArn` and
  `Description` on CreateLifecyclePolicy) was verified against
  `validators.go`'s `validateOpCreateLifecyclePolicyInput`: those two plus
  `State` are `smithy.NewErrParamRequired` on the client side. `State` was
  deliberately left lenient (defaults to `ENABLED`) to preserve pre-existing,
  intentional behavior documented in this backend and exercised by existing
  tests.

- **UntagResource tagKeys must be percent-decoded, not read as a raw
  substring**: confirmed against `encode.go`'s `Encoder.Encode`
  (`req.URL.RawQuery = e.query.Encode()`) -- the real SDK's tagKeys query
  values are standard `url.Values`-encoded (percent/plus escaping), the same
  as every other query parameter DLM sends. The pre-sweep handler read them
  with a manual `strings.SplitSeq(rawQuery, "&")` + `CutPrefix("tagKeys=")`
  loop that never decoded the value -- functionally correct only for tag
  keys containing no characters requiring escaping. Fixed by switching to
  `c.Request().URL.Query()["tagKeys"]` (same repeated-key-safe accessor
  already used for `policyIds`/`resourceTypes`/etc., which also decodes).

- **RouteMatcher's tag-ARN check must be partition-agnostic**: `pkgs/arn.Build`
  (used by `CreateLifecyclePolicy` to mint `PolicyArn`) derives the ARN
  partition from the backend's region via `arn.PartitionForRegion` --
  `aws-us-gov`, `aws-cn`, `aws-iso`, `aws-iso-b`, not always `aws`. The
  pre-sweep `RouteMatcher` hardcoded a `strings.HasPrefix(arn, "arn:aws:dlm:")`
  check on the `/tags/{arn}` branch, so a GovCloud/China/ISO-region backend's
  own `PolicyArn` would fail to route into `TagResource`/`UntagResource`/
  `ListTagsForResource` -- Create/Get worked, tagging silently didn't. Fixed
  with `isDLMResourceARN`, which checks only that segment 2 (0-indexed) of
  the colon-split ARN is `"dlm"`, independent of the partition segment.

- **UpdateLifecyclePolicy Description/ExecutionRoleArn are `*string` end to
  end**: confirmed against `serializers.go`'s
  `awsRestjson1_serializeOpDocumentUpdateLifecyclePolicyInput`, which emits
  `"Description"`/`"ExecutionRoleArn"` on the wire `if v.Description != nil`
  / `if v.ExecutionRoleArn != nil` -- i.e. the real SDK type is a pointer
  specifically so an explicit `""` (clear the field) is representable and
  distinct from an omitted key (no change). `StorageBackend.UpdateLifecyclePolicy`,
  the handler's request struct, and `InMemoryBackend.UpdateLifecyclePolicy`
  all now take `*string` for these two fields. `State` was deliberately left
  as a plain `string`: `SettablePolicyStateValues` is a non-pointer value
  type in the same struct, and its serializer only emits it `if len(v.State)
  > 0` -- the real SDK itself cannot construct a request with an explicit
  empty `State`, so there is no wire state to distinguish.

- **`StatusMessage` is a genuine, correctly-empty field, not a stub**:
  `types.LifecyclePolicy.StatusMessage` (types/types.go:432-433) is "the
  description of the status" -- populated by the real service when a policy
  transitions to `GettablePolicyStateValues.Error` (types/enums.go:103), a
  state that only occurs when the DLM control plane itself fails to run a
  scheduled action (e.g. the customer's `ExecutionRoleArn` loses
  `dlm.amazonaws.com` trust, or hits an EC2-side failure applying the
  policy). This backend's state machine only ever assigns `ENABLED`/
  `DISABLED` (`stateEnabled`/`stateDisabled` in models.go) -- there is no
  code path that could produce `ERROR`, so `StatusMessage` staying always
  empty here matches what real AWS would also return for every policy this
  emulator can construct, not an unmodeled feature.

- **`DefaultPolicy` top-level bool is derived, not separately stored**: real
  AWS's `LifecyclePolicy`/`LifecyclePolicySummary` both carry a top-level
  `DefaultPolicy *bool` (types/types.go:411,449), wire key `"DefaultPolicy"`
  (`deserializers.go:2473-2479,2577-2583`). Rather than adding a second,
  independently-settable field that could drift from the nested
  `PolicyDetails.PolicyLanguage` value, `policyDetailsIsDefaultPolicy`
  (models.go) computes it at read time from whether
  `PolicyDetails["PolicyLanguage"] == "SIMPLIFIED"` -- the exact signal
  `defaultPolicyFields.applyTo` sets on every default-policy Create. One
  source of truth, no persisted duplicate, no snapshot version bump needed.

- **`LimitExceededException` quota has a real, deterministic trigger**:
  unlike account-level infrastructure limits with no reproducible trigger in
  an emulator, DLM publishes a stable, documented default quota -- "Policies
  per Region": 100, adjustable, quota code `L-5407D8DA`
  (docs.aws.amazon.com/general/latest/gr/dlm.html) -- and
  `LimitExceededException` is in the real `CreateLifecyclePolicy` error
  catalog (`types/errors.go:70`, `ErrorFault() == FaultClient`).
  `CreateLifecyclePolicy` now rejects the 101st policy in a single backend
  with `LimitExceededException`, matching this codebase's existing
  convention for documented default quotas (e.g. `services/glue`'s
  `maxDevEndpointsPerAccount`, `services/applicationautoscaling`'s
  `ErrLimitExceeded`).

## 2026-09-12 (typed-client coverage sweep, gopherstack-n3zi)

Added `realclient_lifecycle_policy_test.go` covering dlm's last three typed-
client-uncovered ops: `GetLifecyclePolicies`, `GetLifecyclePolicy`,
`UpdateLifecyclePolicy`. No real-client test helper existed for dlm at all
previously (its only prior typed coverage came from
`test/integration/tag_routing_test.go`'s tag family, driven against a live
container); added a local `newTestDLMClient` following this repo's
standard httptest-server-plus-registry pattern. Creates a policy, lists
and describes it, updates its description/state, and re-describes to
assert the change persisted, all through the real aws-sdk-go-v2 client.
Zero bugs found.

Typed-client coverage: 5/8 -> 8/8 (100%).

Gates: `go build ./...`, `go vet ./services/dlm/...`, `go test -race
-count=1 ./services/dlm/...` (pass), `golangci-lint run --new-from-rev=HEAD
./services/dlm/...` (0 issues). No persisted struct fields changed, no
version bump. `cmd/paritylint` stays at 0 FAIL.

## 2026-10-04 (gopherstack-jrfzw multi-region)

dlm is region-isolated: lifecycle policies live per region. The tagging bridge follows the region. Per-region sibling handlers via `pkgs/regionpeers`; snapshots gain an additive `regions` key only when a sibling exists (no version bump; older snapshots restore). `NewHandler` alone stays single-region. Proof: `TestHandler_MultiRegionIsolation`, `TestHandler_MultiRegionPersistence`, `TestRegionIsolation/dlm`. Limitation: the dashboard shows the home region only.

## 2026-10-05 (gopherstack-uox6 pass 11, value semantics)

CreateLifecyclePolicy with DefaultPolicy now stores the documented defaults CopyTags false, CreateInterval 1, ExtendDeletion false and RetainInterval 7 (api_op_CreateLifecyclePolicy.go:65-137); partial updates keep the rest. Proof: `TestDefaultPolicy_DocumentedDefaultsAndPartialUpdate`. Recorded, unchanged: custom (non-default) policy PolicyDetails stays an opaque document; the SDK states no defaults for it.

### 2026-10-25 policy execution (gopherstack-cefu7.100)

- An ENABLED policy now creates snapshots (VOLUME targets, or every attached volume of INSTANCE targets) or AMIs (IMAGE_MANAGEMENT and INSTANCE default policies) through the EC2 backend of its own region, on its CreateRule schedule. DISABLED policies do nothing, including no expiry.
- Targets are resources carrying any TargetTags pair; default policies target every volume/instance minus Exclusions.ExcludeTags/ExcludeVolumeTypes.
- Created resources carry TagsToAdd, VariableTags (`$(instance-id)`, `$(timestamp)`), CopyTags tags, `aws:dlm:lifecycle-policy-id`, `aws:dlm:lifecycle-schedule-name`, `aws:dlm:timestamp` and `dlm:managed=true`.
- RetainRule deletes the oldest DLM-created sets beyond Count, or older than Interval, per target. Resources deleted elsewhere are dropped from the managed table. Deleting a policy forgets its managed resources without deleting them, as AWS does.
- Persistence: additive `managed` table and per-schedule `lastEvaluated` on the policy; no version bump. Tests: policy_execution_test.go.

## 2026-11-13 (documented limits)

- FastRestoreRule.AvailabilityZoneIds resolve to the region's zone names and are enabled like AvailabilityZones; FastRestoreRule bounds follow API_FastRestoreRule.html (Count 1-1000, 1-10 zones, name/ID patterns).
- RetentionArchiveTier follows API_RetentionArchiveTier.html: exactly one of Count (1-1000) or Interval+IntervalUnit, and at least 90 days in the archive tier (Count checked against an Interval-based CreateRule; cron schedules are not checked). Violations answer InvalidRequestException; the page names no code.

## Emulator choices where the vendor is silent

- Snapshots are created as completed instantly and AMIs are created without backing snapshots because the EC2 backend models them that way; the creation window AWS spreads over an hour after the scheduled time is not modeled.
- The 500-snapshot fast-snapshot-restore quota is not enforced: no AWS documentation page publishes a per-policy number for it.
- Default-policy Exclusions.ExcludeBootVolumes excludes a volume attached at the instance's root device name; ExtendDeletion=false keeps the newest set of a deleted source and a disabled policy stops expiring, ExtendDeletion=true removes both limits (API_CreateLifecyclePolicy.html ExtendDeletion).

## External effects that are recorded, not performed

- CreateRule.Scripts (pre/post scripts run through SSM) are stored with the policy and logged as would-run at each due schedule; no SSM command is sent.
- Event-based policies (EVENT_BASED_POLICY, EventSource MANAGED_CWE, EventType shareSnapshot) run synchronously inside the EC2 ModifySnapshotAttribute call that adds the policy account to a snapshot's create-volume permission, when the snapshot owner is in SnapshotOwner and its description matches DescriptionRegex; each Actions[].CrossRegionCopy entry copies the snapshot to Target and the copy expires after its RetainRule. AWS delivers the event through managed CloudWatch Events rules asynchronously; the emulator calls the policy engine in process and does not publish the event on the EventBridge bus (EC2 publishes no events there). Retention is enforced on the scheduler tick. At most 1000 managed copies per policy.
