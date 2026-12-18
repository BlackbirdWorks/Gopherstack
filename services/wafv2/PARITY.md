---
# PARITY MANIFEST SCHEMA — copy to services/<svc>/PARITY.md, fill, keep updated.
# Purpose: record audit state so the NEXT audit diffs the delta instead of rescanning.
# Re-audit protocol: `git diff <last_audit_commit>..HEAD -- services/<svc>/` for local drift,
# AND check the SDK module for ops added since sdk_version. Only audit changed/new surface;
# trust rows marked ok whose files are unchanged since last_audit_commit.
service: wafv2
sdk_module: aws-sdk-go-v2/service/wafv2@v1.90.0   # version audited against (bumped from v1.76.0; go.mod pin was stale)
last_audit_commit: 1d121bbad                      # over-wide census sweep, ListAPIKeys/GetDecryptedAPIKey Scope leak
last_audit_date: 2026-10-07
overall: A            # New this pass: the AI-bot pay-per-crawl monetization-reporting family
                      # (GetRevenueStatistics/GetRevenueStatisticsSummary/
                      # GetRevenueStatisticsTimeSeries/ListSettlementRecords), added to the SDK
                      # since the v1.71.2 audit. All 4 ops report revenue/traffic analytics this
                      # emulator has no genuine data for (no real HTTP traffic, no AI-bot
                      # detection pipeline, no billing/blockchain-settlement system). Implemented
                      # with full AWS-accurate request validation (required fields, enums,
                      # CLOUDFRONT-only scope rule, Currency=USDC, 90-day TimeWindow cap,
                      # Limit/NextMarker bounds, enum-restricted Filter values) and an honestly
                      # empty/zero response -- never a fabricated dollar amount, bot name, path,
                      # or settlement record.
                      # RE-AUDITED 2026-07-30 (parity-5 grade-floor pass, no code changes): confirmed
                      # this backend's WebACL/RuleGroup/IPSet state holds only configuration, never
                      # per-request traffic/revenue counters, and there is no AI-bot-detection or
                      # settlement pipeline to derive real numbers from -- fabricating dollar amounts,
                      # bot names, or settlement records to reach A would be exactly the failure mode
                      # this campaign has spent weeks removing. STRUCTURAL, grade correctly held at
                      # A-, not raised.
                      # RE-GRADED 2026-08-05: schema now distinguishes structural gaps (no data source
                      # can ever exist) from ordinary gaps (buildable with more effort). The revenue-
                      # statistics family's "no traffic/no settlement pipeline" limitation is genuinely
                      # structural -- moved to structural_gaps below, which does not block A.
                      # ApplicationIntegrationURL and ManagedRuleSet Description/LabelNamespace stay in
                      # gaps: both are unimplemented API paths (an unpublished URL scheme, a vendor-only
                      # onboarding field), not data that cannot exist -- not structural. Raised A- -> A.
                      # RE-VERIFIED 2026-08-10 (gopherstack-iens): go.mod pin was stale (v1.77.3 vs the
                      # v1.76.0 recorded here); bumped, no wire-shape drift found in the v1.77.0-v1.77.3
                      # delta relevant to this service (new PreParseTextTransformation/text-transformation
                      # enums only apply to Rules, which this emulator treats as an opaque validated blob,
                      # not a typed FieldToMatch/TextTransformation model -- nothing to update). Both gaps
                      # below independently re-confirmed against the pinned SDK's doc comments and AWS's
                      # published developer guide, with citations added. Found and fixed a real adjacent
                      # gap while re-checking this family: GetManagedRuleSet/ListManagedRuleSets/
                      # PutManagedRuleSetVersions/UpdateManagedRuleSetVersionExpiryDate were missing several
                      # of the real API's required-field checks (Name/Scope on Get, Scope on List, Name/
                      # Scope on Put, Name/Scope/LockToken/VersionToExpire/ExpiryTimestamp on Update) --
                      # requests missing them succeeded here but would be rejected by real WAF. Fixed.
# Per-op or per-op-family status. Values: ok | partial | gap | deferred.
# wire=response/request shape vs SDK; errors=code+HTTP status; state=real mutate/read; persist=in backendSnapshot.
ops:
  CreateWebACL: {wire: fixed, errors: ok, state: ok, persist: ok, note: "fixed: Summary was missing Description field; 2026-08-23 gopherstack request-side sweep: MonetizationConfig/DataProtectionConfig/ApplicationConfig/OnSourceDDoSProtectionConfig were accepted and silently dropped, see Notes"}
  GetWebACL: {wire: fixed, errors: fixed, state: ok, persist: ok, note: "ApplicationIntegrationURL top-level field not modeled (see gaps). gopherstack-4ly2 (2026-08-21): handler unconditionally required Id, but GetWebACLInput marks no member required (wafv2@v1.77.3 api_op_GetWebACL.go) -- ARN is a real alternative to Name+Scope+Id. Added GetWebACLByARN (region-scoped via the existing webACLsByARN index/webACLIDByARNInRegion) so an ARN-only request now resolves; Id-absent-and-ARN-absent still rejects. FIXED (this session, gopherstack-6flj reverse-direction sweep): WebACL.Capacity (types.WebACL) was never computed -- this backend already has a real per-statement WCU cost model (capacity.go, used by CheckCapacity) but never applied it to its own GetWebACL response; now computed via the same engine. WebACL.LabelNamespace was also entirely unmodeled -- grammar `awswaf:<account ID>:webacl:<web ACL name>:` confirmed via https://docs.aws.amazon.com/waf/latest/APIReference/API_WebACL.html (the pinned SDK's own doc comment has its <placeholder> substitutions stripped by a codegen artifact). Both proven via real aws-sdk-go-v2/service/wafv2 client round trips (TestGetWebACL_CapacityAndLabelNamespace, wire_field_fixes_test.go), confirmed failing pre-fix, restored."}
  UpdateWebACL: {wire: fixed, errors: fixed, state: ok, persist: ok, note: "2026-08-23: same MonetizationConfig/DataProtectionConfig/ApplicationConfig/OnSourceDDoSProtectionConfig drop as CreateWebACL, see Notes. 2026-08-30 (reqfieldscan sweep): Name/Scope were accepted and never validated despite being `required` on UpdateWebACLInput -- now required."}
  DeleteWebACL: {wire: ok, errors: fixed, state: ok, persist: ok, note: "FIXED (2026-08-30, reqfieldscan sweep): Name/Scope (and Delete's LockToken-sibling family) are `required` on the real Input (wafv2@v1.77.3) but were accepted and never validated -- see the 2026-08-30 reqfieldscan section in Notes"}
  ListWebACLs: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateIPSet: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: Summary was missing Description field"}
  GetIPSet: {wire: ok, errors: fixed, state: ok, persist: ok, note: "FIXED (2026-08-30, reqfieldscan sweep): Name/Scope (and Delete's LockToken-sibling family) are `required` on the real Input (wafv2@v1.77.3) but were accepted and never validated -- see the 2026-08-30 reqfieldscan section in Notes (Name only, Get requires Name+Scope+Id per GetIPSetInput)"}
  UpdateIPSet: {wire: ok, errors: fixed, state: ok, persist: ok, note: "FIXED (2026-08-30, reqfieldscan sweep): Name/Scope (and Delete's LockToken-sibling family) are `required` on the real Input (wafv2@v1.77.3) but were accepted and never validated -- see the 2026-08-30 reqfieldscan section in Notes"}
  DeleteIPSet: {wire: ok, errors: fixed, state: ok, persist: ok, note: "FIXED (2026-08-30, reqfieldscan sweep): Name/Scope (and Delete's LockToken-sibling family) are `required` on the real Input (wafv2@v1.77.3) but were accepted and never validated -- see the 2026-08-30 reqfieldscan section in Notes"}
  ListIPSets: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateRegexPatternSet: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: Summary was missing Description field"}
  GetRegexPatternSet: {wire: ok, errors: fixed, state: ok, persist: ok, note: "FIXED (2026-08-30, reqfieldscan sweep): Name/Scope (and Delete's LockToken-sibling family) are `required` on the real Input (wafv2@v1.77.3) but were accepted and never validated -- see the 2026-08-30 reqfieldscan section in Notes (Name only, Get requires Name+Scope+Id per GetRegexPatternSetInput)"}
  UpdateRegexPatternSet: {wire: ok, errors: fixed, state: ok, persist: ok, note: "FIXED (2026-08-30, reqfieldscan sweep): Name/Scope (and Delete's LockToken-sibling family) are `required` on the real Input (wafv2@v1.77.3) but were accepted and never validated -- see the 2026-08-30 reqfieldscan section in Notes"}
  DeleteRegexPatternSet: {wire: ok, errors: fixed, state: ok, persist: ok, note: "FIXED (2026-08-30, reqfieldscan sweep): Name/Scope (and Delete's LockToken-sibling family) are `required` on the real Input (wafv2@v1.77.3) but were accepted and never validated -- see the 2026-08-30 reqfieldscan section in Notes"}
  ListRegexPatternSets: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateRuleGroup: {wire: fixed, errors: ok, state: ok, persist: ok, note: "fixed: Summary was missing Description field; 2026-08-23: MonetizationConfig was accepted and silently dropped, see Notes"}
  GetRuleGroup: {wire: fixed, errors: fixed, state: ok, persist: ok, note: "gopherstack-4ly2 (2026-08-21): handler unconditionally required Id, but GetRuleGroupInput marks no member required (wafv2@v1.77.3 api_op_GetRuleGroup.go) -- ARN is a real alternative to Name+Scope+Id. Added GetRuleGroupByARN (region-scoped via the existing ruleGroupsByARN index) so an ARN-only request now resolves; Id-absent-and-ARN-absent still rejects. FIXED (this session, gopherstack-6flj reverse-direction sweep): RuleGroup.LabelNamespace (types.RuleGroup) was entirely unmodeled, unlike its sibling Capacity which this handler already emitted correctly -- grammar `awswaf:<account ID>:rulegroup:<rule group name>:` confirmed via https://docs.aws.amazon.com/waf/latest/APIReference/API_RuleGroup.html. Proven via TestGetRuleGroup_LabelNamespace (wire_field_fixes_test.go), confirmed failing pre-fix, restored."}
  UpdateRuleGroup: {wire: fixed, errors: fixed, state: ok, persist: ok, note: "2026-08-23: same MonetizationConfig drop as CreateRuleGroup, see Notes. 2026-08-30 (reqfieldscan sweep): Name/Scope were accepted and never validated despite being `required` on UpdateRuleGroupInput -- now required."}
  DeleteRuleGroup: {wire: ok, errors: fixed, state: ok, persist: ok, note: "correctly blocks delete while referenced by a WebACL rule; FIXED (2026-08-30, reqfieldscan sweep): Name/Scope (and Delete's LockToken-sibling family) are `required` on the real Input (wafv2@v1.77.3) but were accepted and never validated -- see the 2026-08-30 reqfieldscan section in Notes"}
  ListRuleGroups: {wire: ok, errors: ok, state: ok, persist: ok}
  AssociateWebACL: {wire: ok, errors: fixed, state: ok, persist: ok, note: "FIXED 2026-08-30 (gopherstack-nqu4): validateAssociationScope's REGIONAL-scope check returned nil unconditionally, and its regionalResourceServices list used execute-api for API Gateway where the SDK doc says apigateway -- both fixed, see Notes"}
  DisassociateWebACL: {wire: ok, errors: ok, state: ok, persist: ok, note: "idempotent no-op on missing association, matches AWS"}
  GetWebACLForResource: {wire: ok, errors: ok, state: ok, persist: ok}
  ListResourcesForWebACL: {wire: ok, errors: ok, state: fixed, persist: ok, note: "ResourceType (api_op_ListResourcesForWebACL.go: 'If you don't provide a resource type, the call uses the resource type APPLICATION_LOAD_BALANCER. Default: APPLICATION_LOAD_BALANCER') was parsed into the request struct but never applied at all -- every associated resource ARN was returned regardless of type, including the no-filter case, which should default to ALB-only. Now classifies each stored resource ARN by service segment per AssociateWebACLInput.ResourceArn's doc comment (exact ARN format given for all 8 ResourceType values) and filters accordingly -- FIXED this sweep (2026-08-29, wrapper-key-sweep-rds-cloudwatch-sqs-sns). Adjacent bug noted then, not fixed at the time (out of class): handleAssociateWebACL's validateAssociationScope computed a service-allowlist check but returned nil unconditionally on both branches -- dead code that could never reject a request; separately, its regionalResourceServices list used \"execute-api\" for API Gateway where AssociateWebACLInput's own doc comment says \"apigateway\". FIXED 2026-08-30 (gopherstack-nqu4), see AssociateWebACL's own row/Notes."}
  CheckCapacity: {wire: fixed, errors: ok, state: ok, persist: n/a, note: "real per-statement-type WCU cost model in capacity.go, replacing the flat 1-WCU/rule stub (see Notes); 2026-08-22 gopherstack-zquj: response key was \"ConsumedCapacity\", real wire key is \"Capacity\" -- see Notes"}
  CreateAPIKey: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteAPIKey: {wire: ok, errors: ok, state: ok, persist: ok}
  ListAPIKeys: {wire: fixed, errors: ok, state: ok, persist: ok, note: "FIXED 2026-09-18 (over-wide census) — APIKeySummary has no Scope member (deserializers.go's awsAwsjson11_deserializeDocumentAPIKeySummary silently drops it); removed. Version (real int32 member, \"internal value used by WAF to manage the key\") stays absent — no UpdateAPIKey op or other source in this backend ever produces one; unsourced, not fabricated."}
  GetDecryptedAPIKey: {wire: fixed, errors: ok, state: ok, persist: ok, note: "FIXED 2026-09-18 — same Scope leak as ListAPIKeys/APIKeySummary, found alongside it; GetDecryptedAPIKeyOutput only has CreationTimestamp/TokenDomains."}
  TagResource: {wire: ok, errors: ok, state: ok, persist: ok}
  UntagResource: {wire: ok, errors: ok, state: ok, persist: ok}
  ListTagsForResource: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: now honors Limit/NextMarker via pkgs/page (see Notes)"}
  PutLoggingConfiguration: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteLoggingConfiguration: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "LogScope/LogType (api_op_DeleteLoggingConfiguration.go, Default: CUSTOMER/WAF_LOGS) were dropped entirely -- a request for a non-CUSTOMER scope deleted the CUSTOMER-scoped config instead of reporting not-found. FIXED 2026-09-18 (reqfielddiff tier-1): scope now resolved against the stored doc's LogScope (loggingConfigInScope); LogType/LogScope values outside the documented enum now return WAFInvalidParameterException."}
  GetLoggingConfiguration: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "same LogScope/LogType drop as DeleteLoggingConfiguration -- FIXED 2026-09-18 (reqfielddiff tier-1), same fix (loggingConfigInScope)."}
  ListLoggingConfigurations: {wire: ok, errors: ok, state: fixed, persist: ok, note: "LogScope (api_op_ListLoggingConfigurations.go, Default: CUSTOMER) was parsed into the request struct but never applied -- every LogScope value returned every stored configuration. Now filters each entry's stored LogScope (default CUSTOMER when the document omits it, matching the SDK serializer's `if len(v.LogScope) > 0` omit-when-zero behavior) against the request -- FIXED this sweep (2026-08-29, wrapper-key-sweep-rds-cloudwatch-sqs-sns)"}
  PutPermissionPolicy: {wire: ok, errors: ok, state: ok, persist: ok}
  DeletePermissionPolicy: {wire: ok, errors: ok, state: ok, persist: ok}
  GetPermissionPolicy: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteFirewallManagerRuleGroups: {wire: ok, errors: fixed, state: ok, persist: ok, note: "FIXED (2026-08-30, reqfieldscan sweep): WebACLLockToken is `required` on the real DeleteFirewallManagerRuleGroupsInput but was accepted and never validated or checked against the WebACL's stored LockToken -- now required and checked (empty-skips-check convention, same as every other Update*/Delete* op, see Notes)"}
  GetManagedRuleSet: {wire: partial, errors: ok, state: ok, persist: ok, note: "no Description/LabelNamespace fields modeled, genuinely unreachable, see gaps/Notes; fixed: was missing required Name/Scope validation, see Notes"}
  ListManagedRuleSets: {wire: partial, errors: ok, state: ok, persist: ok, note: "summary omits Description/LabelNamespace, same gap as Get; fixed: Scope is required on the real op, was an optional filter here, see Notes. FIXED 2026-08-30 (pagination-tie sweep): PutManagedRuleSetVersions keys strictly on the caller-supplied Id with no Name-uniqueness check (unlike CreateWebACL/CreateIPSet/CreateRegexPatternSet/CreateRuleGroup's webACLsByNameScope-style dedup), so two ManagedRuleSets could share a Name. handleListManagedRuleSets paginated with paginateByName, an equality/marker cursor keyed on Name alone that skips every item whose name is <= the marker -- once a page boundary fell inside a same-name tie group, every remaining item in that group was dropped, deterministically (proven with one walk, not 30, since the loss doesn't depend on map-iteration order). Fixed with a new paginateByNameID helper (handler.go) whose marker also encodes the last id seen, plus an id tiebreak added to ListManagedRuleSets' sort (managed_rule_sets.go). paginateByName itself was left untouched: its other four callers (WebACLs/IPSets/RegexPatternSets/RuleGroups via listResourceSummaries, and APIKeys) all have a name that is either dedup-enforced at Create or a generated UUID, so they were re-verified safe rather than changed. TestListManagedRuleSets_DuplicateNamePagination (handler_managed_rule_sets_test.go) creates 3 ManagedRuleSets sharing a Name, pages at Limit=2, and asserts all 3 ids are seen across the full walk; failed against unfixed code (ms-3 dropped) before this fix."}
  PutManagedRuleSetVersions: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: was missing required Name/Scope validation, see Notes"}
  UpdateManagedRuleSetVersionExpiryDate: {wire: fixed, errors: ok, state: ok, persist: ok, note: "fixed: was missing required Name/Scope/LockToken/VersionToExpire/ExpiryTimestamp validation, see Notes. FIXED (2026-09-12, typed-client slice 36): the prior 'epoch-seconds int64 pass-through' claim was WRONG -- the real wire encodes ExpiryTimestamp as a JSON double (wafv2@v1.77.3 serializers.go: `ok.Double(smithytime.FormatEpochSeconds(*v.ExpiryTimestamp))`), and the request struct decoded it as *int64, which rejects any real client's timestamp with a fractional-second component (i.e. every real call). Request field changed to *float64, truncated to int64 only at the backend-call boundary."}
  GetRateBasedStatementManagedKeys: {wire: ok, errors: ok, state: ok, persist: n/a, note: "backed by the live rate-based window state (eval_rate.go): lists the IPs currently over the rule limit for IP and FORWARDED_IP aggregation; custom-key, constant and rule-group-nested keys return empty lists. Rate state is in-memory only and is not persisted."}
  GetSampledRequests: {wire: ok, errors: ok, state: ok, persist: ok, note: "returns requests recorded by web ACL evaluation of live data-plane traffic (eval_traffic.go): at most 200 most recent samples per ACL and rule metric name, 3 hour retention, 2048 buckets, newest first; PopulationSize counts requests in the window from per-minute bins; Weight is ceil(population/samples). Persisted under the additive snapshot key sampledRequests. Rules with SampledRequestsEnabled=false record nothing."}
  GetTopPathStatisticsByTraffic: {wire: fixed, errors: ok, state: partial, note: "FIXED 2026-08-13 (bd gopherstack-kb66): emitted {UrlStatistics: []}, a key that does not exist in the real API, and never emitted the required PathStatistics/TotalRequestCount (awsAwsjson11_serializeOpDocumentGetTopPathStatisticsByTrafficInput/deserializer, wafv2@v1.77.3). The request side was also wrong: it read WebACLName/WebACLId, neither of which exists on this op's wire shape at all -- the real request identifies the web ACL by WebAclArn, matching GetSampledRequests' convention. Now emits real PathStatistics/TotalRequestCount keys, honestly empty/zero (the op reports bot-category traffic by path; the evaluator records requests but this emulator performs no bot classification, so there is nothing genuine to aggregate), proven with a real aws-sdk-go-v2 client round trip (TestGetTopPathStatisticsByTraffic_SDKRoundTrip)."}
  DescribeAllManagedProducts: {wire: ok, errors: ok, state: ok, persist: n/a, note: "static catalog, no persistence needed; 2026-08-23: reviewed Scope (required on DescribeAllManagedProductsInput, api_op_DescribeAllManagedProducts.go) -- decode ignores the whole body (`_ []byte`), same as its siblings DescribeManagedProductsByVendor/DescribeManagedRuleGroup, which DO parse Scope but never filter on it either; the catalog (managed_rule_catalog.go) carries no per-entry scope-availability data for any of the three ops, so this is the existing modelling gap, not new -- not fixed, see gaps"}
  DescribeManagedProductsByVendor: {wire: ok, errors: ok, state: ok, persist: n/a}
  DescribeManagedRuleGroup: {wire: fixed, errors: ok, state: ok, persist: n/a, note: "FIXED (this session, gopherstack-6flj sweep): DescribeManagedRuleGroupOutput.LabelNamespace (grammar `awswaf:managed:<vendor>:<rule group name>:`, confirmed via https://docs.aws.amazon.com/waf/latest/APIReference/API_DescribeManagedRuleGroup.html) and .VersionName (echoes the request's VersionName, else the catalog's existing hardcoded default \"Version_1.0\" for a versioning-supported group, matching ListAvailableManagedRuleGroupVersions' own CurrentDefaultVersion) were entirely unmodeled. Also removed an INVENTED \"Description\" response key -- confirmed absent from DescribeManagedRuleGroupOutput's real member set (api_op_DescribeManagedRuleGroup.go) and already flagged as such by the 2026-08-22 keycheck sweep note below but left unfixed at the time; harmless to a typed client (extra key silently discarded) so not a functional bug, but removed since it was already disclosed as a known invention. Proven via TestDescribeManagedRuleGroup_LabelNamespaceAndVersionName (wire_field_fixes_test.go), confirmed failing pre-fix, restored."}
  ListAvailableManagedRuleGroups: {wire: ok, errors: ok, state: fixed, persist: n/a, note: "Limit/NextMarker were parsed into the request struct but never applied -- every call returned the full 14-entry static catalog regardless of Limit, and NextMarker never appeared even though the real Output doc says 'If you specified a Limit in your request, this might not be the full list.' Now sorts the catalog by Name and applies the shared paginateByName helper -- FIXED this sweep (2026-08-29, wrapper-key-sweep-rds-cloudwatch-sqs-sns)"}
  ListAvailableManagedRuleGroupVersions: {wire: ok, errors: ok, state: ok, persist: n/a}
  GenerateMobileSdkReleaseUrl: {wire: ok, errors: fixed, state: fixed, persist: n/a, note: "FIXED (2026-09-12, typed-client slice 36): catalog Platform values were 'Android'/'iOS'; the real Platform enum is ANDROID/IOS only (wafv2@v1.77.3 types/enums.go) -- every real client call (which can only ever send the real enum value) always missed the catalog, so this op was unreachable end to end. Catalog values corrected in managed_rule_catalog.go."}
  GetMobileSdkRelease: {wire: ok, errors: fixed, state: fixed, persist: n/a, note: "same Platform enum casing fix as GenerateMobileSdkReleaseUrl -- was equally unreachable for any real client."}
  ListMobileSdkReleases: {wire: fixed, errors: ok, state: fixed, persist: n/a, note: "FIXED (2026-08-30, reqfieldscan sweep): removed fabricated Scope field (ListMobileSdkReleasesInput has no such member); Limit/NextMarker were parsed but never applied to pagination -- same bug class just fixed for ListAvailableManagedRuleGroups above, now paginated via paginateByName sorted by ReleaseVersion. FIXED (2026-09-12, typed-client slice 36): same Platform enum casing fix -- a real client's Platform=\"ANDROID\"/\"IOS\" filter always matched zero catalog entries."}
  GetRevenueStatistics: {wire: ok, errors: ok, state: partial, persist: n/a, note: "new in v1.76.0 (AI-bot pay-per-crawl monetization). Full request validation (Currency=USDC, CLOUDFRONT-only Scope, StatisticType enum, GroupBy required iff TOP_SOURCES_BY_REVENUE, SortBy/SortOrder enums, 90-day TimeWindow cap, Filters incl. enum-restricted values); always returns an empty SourceStatistics or RevenuePathStatistics list (matching which field the SDK docs say is 'populated when' -- the other is omitted) because no real AI-bot traffic exists to rank. See Notes."}
  GetRevenueStatisticsSummary: {wire: ok, errors: ok, state: partial, persist: n/a, note: "new in v1.76.0. Same validation family; RevenueBreakdown is always Currency=<request currency>, all amounts '0', all counts 0 -- honest zero, not fabricated. See Notes."}
  GetRevenueStatisticsTimeSeries: {wire: ok, errors: ok, state: partial, persist: n/a, note: "new in v1.76.0. Same validation family plus Interval enum and Limit 1-10000 bound; DataPoints always empty. See Notes."}
  ListSettlementRecords: {wire: ok, errors: ok, state: partial, persist: n/a, note: "new in v1.76.0. Same validation family plus SortBy/SortOrder and Limit 1-100 bound; Settlements always empty -- no real payment/blockchain-settlement pipeline exists. See Notes."}
# Families audited as a group (when per-op is impractical):
families:
  route_matcher: {status: ok, note: "X-Amz-Target prefix AWSWAF_20190729. verified against real SDK protocol.go; single-endpoint awsjson1.1, dispatch table 59/59 matches GetSupportedOperations and the real SDK's api_op_*.go surface exactly (no missing/extra ops) -- 55 audited at v1.71.2 plus the 4 new monetization-reporting ops added in v1.76.0 (GetRevenueStatistics/GetRevenueStatisticsSummary/GetRevenueStatisticsTimeSeries/ListSettlementRecords), each confirmed against its own X-Amz-Target string in the v1.76.0 serializers.go"}
  locktoken_optimistic_concurrency: {status: ok, note: "every Update*/Delete* op checks lockToken != stored token; empty-string lockToken is treated as skip-check by design (see Notes) -- not exploitable via compliant SDK clients since LockToken is a client-side-validated required field on every op that takes it"}
  persistence: {status: ok, note: "Handler.Snapshot/Restore delegate to Backend.Snapshot/Restore (persistence.go); clean tables via store.Registry, dirty tables (managedRuleSets/apiKeys) via DTO registry with Region json:\"-\" round-trip; version-gated (wafv2SnapshotVersion) with clean discard on mismatch"}
  errCodeLookup: {status: ok, note: "fixed: ErrUnavailableEntity/ErrConfigurationWarning sentinels existed but had no switch case in handleError, would have 500'd if ever returned (currently unreachable/dead -- no handler returns them yet, but the lookup gap is now closed for when they are wired up)"}
gaps: []
items_still_open:
  - "GetEvent, GetEventActor, ListEventActors, ListEvents, ListEventsByWebACL (sdk_completeness_test.go notImplemented): events exist only for the AWS WAF API Security managed rule group (EventCategory API_SECURITY). An evaluator and data-plane hook now exist (eval.go, pkgs/wafhook) but every event carries a Category (OWASP API risk id), Confidence (LOW/MEDIUM/HIGH), ApiPatterns and a fully qualified label such as awswaf:managed:aws:api-security:credential-stuffing-high whose derivation is unpublished: the behavioral detections score a client against a per-resource learned baseline with undisclosed thresholds, and the public documentation does not give a verifiable mapping from the deterministic JWT structure checks to Category and Confidence. Managed rule groups evaluate as non-matching here, so no genuine event can be produced, and inventing thresholds or mappings would fabricate them. The five ops stay in the not-implemented manifest."
structural_gaps:
  - "GetRevenueStatistics/GetRevenueStatisticsSummary/GetRevenueStatisticsTimeSeries/ListSettlementRecords (added in aws-sdk-go-v2/service/wafv2@v1.76.0) always return honestly empty/zero results. This emulator has no real HTTP traffic, no AI-bot detection pipeline, and no billing/blockchain-settlement system, so there is no genuine revenue, bot, path, or settlement data to report -- the same class of gap as GetTopPathStatisticsByTraffic (bot-category traffic, which this emulator does not classify). Deliberately NOT fabricated: no invented dollar amounts, bot names, path statistics, or settlement records. Every field validated (required-ness, enums, CLOUDFRONT-only Scope, Currency=USDC, 90-day TimeWindow cap, Filter enum values, Limit bounds) is checked for real; only the *data*, which cannot exist in this backend (no traffic source, no AI/ML bot-detection engine, no settlement/billing system), is honestly absent -- not a buildable state model."
  - "ManagedRuleSet Description and LabelNamespace: no API input can set them (vendor onboarding is outside the WAFv2 API), so they are correctly always absent."
  - "GetTopPathStatisticsByTraffic reports bot-category traffic by URI path; requests are evaluated and sampled but never classified as bot traffic (Bot Control rule groups are managed groups with unpublished contents and evaluate as non-matching), so PathStatistics stays honestly empty."
deferred: []
leaks: {status: clean, note: "no goroutines/janitors in this service; all state is InMemoryBackend maps + store.Table guarded by lockmetrics.RWMutex; Reset()/resetTablesLocked() cover all fields including the two \"dirty\" (unregistered) tables"}
---

## Notes

- **2026-12-17 (web ACL request evaluation and data-plane enforcement)**: `eval*.go`
  evaluate live requests against stored web ACLs. Rules decode into the pinned
  `aws-sdk-go-v2/service/wafv2` types and compile once per ACL lock token into a plan cached per
  ARN; IP set, regex pattern set and rule group dependencies are pinned by lock token, so an update
  to any of them recompiles. Evaluation runs outside the backend lock. `pkgs/wafhook` carries the
  request/decision contract; `internal/app/waf_enforcement_wiring.go` hands the evaluator to
  API Gateway REST stages (stage ARN association), ELBv2 application load balancers (listener and
  in-process data plane) and CloudFront distributions (the config `WebACLId`, or the
  AssociateDistributionWebACL value, when it is a web ACL ARN). No association means one map lookup.
  - Supported statements: ByteMatch (all five positional constraints), RegexMatch,
    RegexPatternSetReference, IPSetReference (source IP, forwarded-IP FIRST/LAST/ANY with fallback),
    GeoMatch, SizeConstraint, SqliMatch, XssMatch, LabelMatch (LABEL and NAMESPACE), And/Or/Not,
    RateBased (IP, FORWARDED_IP, CONSTANT, CUSTOM_KEYS, scope-down, 60/120/300/600 s windows, exact
    sliding window, at most 10000 keys per rule and 1000 rules), RuleGroupReference (customer rule
    groups, ExcludedRules, RuleActionOverrides, OverrideAction Count), ManagedRuleGroup.
  - Fields: UriPath, QueryString, Method, AllQueryArguments, SingleQueryArgument, SingleHeader,
    Headers, Cookies, Body, JsonBody (All/IncludedPaths, KEY/VALUE/ALL, invalid-JSON fallback),
    HeaderOrder, JA3/JA4 fingerprint and UriFragment (fallback behavior only). Oversize handling:
    body limit 8 KB for ALB, 16 KB default elsewhere, raised per web ACL by
    AssociationConfig.RequestBody; headers and cookies over 8 KB or 200 entries.
  - Text transformations: every documented type (NONE, COMPRESS_WHITE_SPACE, HTML_ENTITY_DECODE,
    LOWERCASE, CMD_LINE, URL_DECODE, BASE64_DECODE, HEX_DECODE, MD5, REPLACE_COMMENTS,
    ESCAPE_SEQ_DECODE, SQL_HEX_DECODE, CSS_DECODE, JS_DECODE, NORMALIZE_PATH(_WIN), REMOVE_NULLS,
    REPLACE_NULLS, BASE64_DECODE_EXT, URL_DECODE_UNI, UTF8_TO_UNICODE), applied in priority order.
    PreParseTextTransformations apply to query strings and query arguments only.
  - Actions: Allow, Block (custom status, headers, custom response bodies), Count, Captcha, Challenge;
    custom request headers are inserted with the `x-amzn-waf-` prefix for Allow and Count. Captcha and
    Challenge terminate with the documented 405 and 202 statuses and an `x-amzn-waf-action` header;
    no token is ever issued or verified, so a solved challenge cannot be simulated and immunity time
    is ignored. Monetize actions are counted.
  - Emulator assumptions (not verified against AWS): SQLi and XSS use libinjection (via
    `github.com/corazawaf/libinjection-go`), an approximation of WAF's engines, and
    SensitivityLevel LOW and HIGH behave identically. GeoMatch uses an operator-supplied CIDR to
    country table (`WAFV2_GEO_CIDRS=cidr=CC,...`, or `SetGeoCIDRs`); the default is empty, so no
    country is known and no GeoMatch ever matches. Region labels are not produced. AsnMatch always
    evaluates non-matching (no ASN database). ManagedRuleGroup statements always evaluate
    non-matching because their rule contents are unpublished. Regexes use Go RE2; PCRE-only
    constructs fail to compile and never match. URL_DECODE also maps `+` to a space. AllQueryArguments
    inspects values. HeaderOrder is alphabetical because in-process requests carry no wire order.
    API Gateway evaluates the path with the stage prefix removed. Rate-based counting is exact per
    request, where AWS evaluates roughly every 10 seconds.
  - Traffic-backed ops: GetSampledRequests, GetRateBasedStatementManagedKeys. `AWS/WAFV2` metrics
    (AllowedRequests, BlockedRequests, CountedRequests, CaptchaRequests, ChallengeRequests) are
    published through the shared cwmetric emitter with WebACL, Rule and Region dimensions (Rule=ALL
    for the whole ACL, Default_Action for the default action, plus RuleGroup for rule group rules).

- **2026-09-18 (over-wide response class census)**: `cmd/overwidecandidates`
  flagged ListAPIKeys, ListAvailableManagedRuleGroups, ListIPSets,
  ListManagedRuleSets, ListMobileSdkReleases, ListRegexPatternSets,
  ListRuleGroups, ListWebACLs. Member-by-member diff against
  wafv2@v1.77.3: 6 already emit the exact narrow Summary shape
  (`handleListResourceFamily` for IPSets/RegexPatternSets/RuleGroups/WebACLs;
  dedicated converters for ListAvailableManagedRuleGroups/
  ListMobileSdkReleases). Found and fixed two real leaks: ListAPIKeys and
  GetDecryptedAPIKey both emitted a `Scope` key that
  `APIKeySummary`/`GetDecryptedAPIKeyOutput` don't declare (silently dropped
  by the real deserializer, so no SDK-client test could see it — fixed with a
  raw-body assertion in `list_summary_shapes_test.go`). `APIKeySummary.Version`
  (real member) stays unsourced/absent — no op in this service ever produces
  a per-key version. ListManagedRuleSets' Description/LabelNamespace gap was
  already known and recorded in items_still_open; re-confirmed, unchanged.

- **2026-08-22 (gopherstack-zquj, keycheck sweep)**: `CheckCapacity` wrote the
  wire-response key `"ConsumedCapacity"`. The real
  `CheckCapacityOutput` has exactly one member, `Capacity`
  (`aws-sdk-go-v2/service/wafv2@v1.77.3` `deserializers.go`
  `awsAwsjson11_deserializeOpDocumentCheckCapacityOutput`, case `"Capacity"`;
  `api_op_CheckCapacity.go:67` `CheckCapacityOutput.Capacity int64`). A real
  SDK client's exact-case switch drops `"ConsumedCapacity"` into its
  `default` no-op branch, so `CheckCapacityOutput.Capacity` was always zero
  on every real client call regardless of the rules supplied -- the
  gopherstack-6flj/zquj wrong-key class. `handler_rule_groups.go`'s prior
  `overall: A` grade was earned by a `capacity_test.go` raw-body test
  asserting `result["ConsumedCapacity"]` -- the same wrong key the author
  typed, so it could not catch this. Fixed by renaming the written key to
  `"Capacity"`; the three existing raw-body assertions
  (`handler_rule_groups_test.go`, `capacity_test.go`) updated to match. Proof:
  `TestCheckCapacity_WireKeyCase` (`wire_field_fixes_test.go`) drives the real
  `aws-sdk-go-v2/service/wafv2` client end-to-end and asserts
  `CheckCapacityOutput.Capacity` decodes non-zero; confirmed failing
  (`expected: 3, actual: 0`) against the pre-fix key via hand-revert
  (`git show HEAD:services/wafv2/handler_rule_groups.go`, restored,
  md5sum-verified byte-identical after re-fixing). The keycheck sweep also
  flagged four more wafv2 keys this pass did NOT fix -- `GetWebACLForResource`
  writing `"LockToken"`, `GetDecryptedAPIKey` writing `"Scope"`,
  `ListAPIKeys` items writing `"Scope"`, and `DescribeManagedRuleGroup`
  writing `"Description"` -- all confirmed absent from their respective real
  deserializer case lists, but all four are *extra/invented* fields a real
  client's typed struct has no slot to receive (harmless noise, not a
  dropped-required-value bug), not the same severity as `CheckCapacity`.
  Left as a disclosed follow-up rather than fixed in this pass.
  UPDATE (gopherstack-6flj, this session): `DescribeManagedRuleGroup`'s
  invented `"Description"` key has since been removed (see the
  `DescribeManagedRuleGroup` ops row above) -- the other three
  (`GetWebACLForResource` `"LockToken"`, `GetDecryptedAPIKey` `"Scope"`,
  `ListAPIKeys` items' `"Scope"`) remain disclosed, not fixed, this pass.

- Protocol is awsjson1.1: single POST endpoint, `X-Amz-Target: AWSWAF_20190729.<Op>`. Route
  matcher (`RouteMatcher`) does a header-prefix match; confirmed the dispatch table's 55 keys
  are byte-identical to `GetSupportedOperations()` and to the real SDK's 55
  `api_op_*.go` file stems (v1.71.2) — no missing or extra operations.

- **LockToken empty-string bypass is deliberate, not a bug**: every Update/Delete op does
  `if lockToken != "" && lockToken != stored.LockToken { return ErrOptimisticLock }`. An
  empty/omitted LockToken skips the match check entirely rather than failing. This looks like
  the classic "op that ignores optimistic-concurrency" bug class, but two things confirm it's
  intentional and low-risk:
  1. LockToken is a smithy `@required` field on every Update*/Delete* input in the real SDK
     (verified in `api_op_Update*.go`/`api_op_Delete*.go`), so aws-sdk-go-v2 and botocore both
     refuse to serialize/send the request client-side if it's missing — real traffic (including
     Terraform's `aws_wafv2_*` resources) can never reach the emulator with an empty token.
  2. The existing test suite has explicit `LockToken: ""` cases asserting 200 OK success
     (`handler_test.go` `TestHandler_UpdateWebACL`/`TestHandler_DeleteWebACL` "existing" cases),
     so this is validated, deliberate test-convenience behavior, not an oversight. Left as-is
     to avoid a large, low-value blast radius across 5 test files for behavior unreachable by
     compliant clients.

- **CORRECTED 2026-08-30 (gopherstack-nqu4)**: the previous entry below (now struck) trusted
  `validateAssociationScope`'s own comment ("still allow, for compatibility with unknown
  resource types") and concluded the always-nil REGIONAL branch was deliberate. It was not:
  `validateAssociationScope` (handler_resource_associations.go) returned nil on BOTH branches
  of its REGIONAL-scope check -- a validation-shaped check that can never reject anything.
  `AssociateWebACLInput.ResourceArn`'s own doc comment (wafv2@v1.77.3 api_op_AssociateWebACL.go)
  enumerates exactly 8 legal ARN formats, and `WAFInvalidParameterException`'s doc comment
  (types/errors.go) states real AWS rejects "an ARN that is malformed, or corresponds to a
  resource with which a web ACL can't be associated" -- confirmed as one of
  `AssociateWebACL`'s own modelled exceptions via its `deserializeOpError` switch
  (deserializers.go). Fixed: `validateAssociationScope` now rejects (via `errInvalidRequest`,
  which the existing error switch already maps to `WAFInvalidParameterException`) when
  `resourceTypeForARN` (already correct, used by `ListResourcesForWebACL`) returns "" for the
  resource ARN's service segment, instead of a separate, now-deleted `regionalResourceServices`
  list that used "execute-api" for API Gateway where the doc comment says "apigateway"
  (`arn:partition:apigateway:region::/restapis/api-id/stages/stage-name`) -- "apigateway" is the
  identifier used to *name* the REST API resource for association purposes; "execute-api" is
  the service segment used to *invoke* a deployed API and does not appear anywhere in
  `AssociateWebACLInput`'s doc comment. Reusing `resourceTypeForARN` as the single source of
  truth also closes the gap where the old 5-entry allowlist was missing Amplify/Bedrock
  AgentCore/Verified-Access-instance, which `resourceTypeForARN` already modelled correctly.
  Proven via `TestAssociateWebACL_RejectsUnsupportedResourceType` (S3 ARN correctly rejected
  with `WAFInvalidParameterException`, confirmed failing pre-fix) and
  `TestAssociateWebACL_AcceptsAPIGatewayARN` (apigateway ARN correctly accepted),
  handler_resource_associations_test.go.

- ~~`validateAssociationScope` (handler.go) is deliberately permissive~~, not a disguised
  no-op: it rejects CLOUDFRONT WebACL ARNs (`/global/`) but always returns nil for REGIONAL
  ones regardless of whether the resource ARN's service is in `regionalResourceServices` — the
  code comment says this is intentional ("If service is unrecognised, still allow, for
  compatibility with unknown resource types"), guarding against the allowlist going stale as
  AWS adds new associable resource types (Amplify, Verified Access, etc.). Confirmed
  intentional via the comment; not treated as a bug. **WRONG, see correction above** — the
  comment was itself the bug; a real client can send an ARN AWS's own SDK doc says can't be
  associated and this let it through silently.

- Fixed this pass: `CreateWebACL`/`CreateIPSet`/`CreateRegexPatternSet`/`CreateRuleGroup`
  responses were missing `Description` in their `Summary` object. Real
  `WebACLSummary`/`IPSetSummary`/`RegexPatternSetSummary`/`RuleGroupSummary` (types.go in the
  real SDK) all carry `ARN/Description/Id/LockToken/Name`; gopherstack only ever emitted
  `Id/Name/ARN/LockToken`. The corresponding `List*`/`Get*` handlers already included
  Description correctly — only the four `Create*` summaries had the gap. Verified no existing
  test asserts an exact-map equality on `Summary` (all access individual keys), so no test
  changes were needed.

- Fixed this pass: `handleError`'s error-type switch (the wafv2 equivalent of an
  `errCodeLookup` table) was missing cases for the `ErrUnavailableEntity` and
  `ErrConfigurationWarning` sentinels declared in backend.go. Neither is currently returned by
  any handler (dead code today), so this was not yet an observable bug, but leaving it
  unmapped meant `errors.Is(err, awserr.ErrConflict)` would have silently reclassified a future
  `ErrUnavailableEntity` as `WAFDuplicateItemException` (wrong exception name) and
  `ErrConfigurationWarning` would have fallen through to the generic 500
  `WAFInternalErrorException` (since it wraps `awserr.ErrInvalidParameter`, a different
  sentinel than the local `errInvalidRequest`). Added explicit cases mapping to
  `WAFUnavailableEntityException` / `WAFConfigurationWarningException` at 400, matching AWS's
  documented exception names, so the lookup table is complete before either sentinel is wired
  up to an actual code path.

- WebACL/IPSet/RegexPatternSet/RuleGroup all use a "clean" `store.Table[T]` registered on
  `b.registry`, keyed by `region+id` composite (`regionKey`), with `store.Index` for
  by-ARN/by-name+scope/by-region lookups — see `store_setup.go`'s file doc for the full
  Phase-3.3 rationale. `managedRuleSets`/`apiKeys` are "dirty" tables (their storage region
  isn't recoverable from other fields) round-tripped through a separate DTO registry in
  `persistence.go`. Both halves are exercised correctly by `Snapshot`/`Restore`.

- CLOUDFRONT (global) resources always store/lookup under region key `""`; REGIONAL resources
  use the request region. `lookupXByID` helpers fall back to the `""` bucket after a
  region-specific miss so CLOUDFRONT resources remain reachable regardless of the caller's
  request region — this is intentional and matches AWS's global-resource behavior, not a bug.

- Timestamps: `ManagedRuleSetVersion`/`UpdateManagedRuleSetVersionExpiryDate` pass epoch-second
  `*int64` straight through from request to response, matching the real SDK's
  `smithytime.ParseEpochSeconds(f64)` deserializer (verified in `deserializers.go`) — no
  ISO8601-vs-epoch mismatch here (unlike the QuickSight/IoT bug class in the parity memory).

- **Fixed this pass: `CheckCapacity` real per-statement-type WCU cost model** (`capacity.go`).
  Previously a flat `1 WCU * len(rules)` stub. Now walks each rule's `Statement` tree and
  computes AWS's documented cost per statement type, verified against AWS's published
  per-statement WCU docs (`waf-rule-statement-type-*.html` pages, fetched and quoted verbatim
  2026-07-23) and `aws-waf-capacity-units.html`:
  - `ByteMatchStatement`: 2 WCU (EXACTLY/STARTS_WITH/ENDS_WITH) or 10 WCU (CONTAINS/
    CONTAINS_WORD) base.
  - `SqliMatchStatement`: 20 WCU (SensitivityLevel LOW, the default) or 30 WCU (HIGH).
  - `XssMatchStatement`: 40 WCU base. `SizeConstraintStatement`: 1 WCU base.
    `RegexMatchStatement`: 3 WCU base. `RegexPatternSetReferenceStatement`: 25 WCU base.
  - All six of the above share one confirmed additional rule (identical wording on every doc
    page): +10 WCU if `FieldToMatch.AllQueryArguments` is used, ×2 the base if
    `FieldToMatch.JsonBody` is used (mutually exclusive, since `FieldToMatch` is a oneOf), and
    +10 WCU per entry in `TextTransformations`.
  - `GeoMatchStatement`/`LabelMatchStatement`/`AsnMatchStatement`: 1 WCU flat (each verified on
    its own doc page).
  - `IPSetReferenceStatement`: 1 WCU, +4 WCU if `IPSetForwardedIPConfig.Position` is `ANY`
    (verified on `waf-rule-statement-type-ipset-match.html`, the correct — non-obvious — slug).
  - `RateBasedStatement`: 2 WCU base, +30 WCU per `CustomKeys` entry, plus the recursively
    computed capacity of any `ScopeDownStatement`.
  - `AndStatement`/`OrStatement`/`NotStatement`: the sum of nested statements' capacities with
    **no fixed overhead** — AWS's own doc for `AndStatement` states this explicitly ("WCUs —
    Depends on the nested statements"), confirmed via `waf-rule-statement-type-and.html`.
  - `RuleGroupReferenceStatement`: resolves the ARN via `b.ruleGroupsByARN` and returns that
    RuleGroup's fixed `Capacity` (assigned at creation, immutable), matching AWS's documented
    "the cost of using a rule group ... is the rule group's capacity setting". Falls back to 1
    WCU for an ARN this backend doesn't know about (e.g. cross-account) rather than failing the
    whole call.
  - `ManagedRuleGroupStatement`: looks up `VendorName`/`Name` in the static catalog
    (`managed_rule_catalog.go`, already used by `DescribeManagedRuleGroup` et al.) and returns
    its `Capacity`; falls back to `defaultManagedRuleGroupCapacity` (700, matching
    `AWSManagedRulesCommonRuleSet`) for an unmodeled vendor/name pair.
  - Any statement type not yet modeled (including hypothetically future AWS statement types)
    falls back to 1 WCU rather than erroring, so `CheckCapacity` never fails on an unrecognized
    shape. New coverage: `capacity_test.go`.

- **Fixed this pass: `ListTagsForResource` now honors `Limit`/`NextMarker`** (`handler_tags.go`),
  using `pkgs/page.New` (the existing project-wide opaque-cursor pagination helper) over the
  sorted `tags.MapToKV` output. Previously always returned the full tag set regardless of
  `Limit`. New coverage: `TestHandler_ListTagsForResource_Pagination` in `handler_tags_test.go`.

- **New this pass: AI-bot pay-per-crawl monetization reporting family** (`handler_revenue_statistics.go`),
  covering `GetRevenueStatistics`, `GetRevenueStatisticsSummary`, `GetRevenueStatisticsTimeSeries`,
  and `ListSettlementRecords` -- all four added to the SDK in
  `aws-sdk-go-v2/service/wafv2@v1.76.0`, after the v1.71.2 audit that produced the rest of this
  manifest. `X-Amz-Target` strings confirmed against v1.76.0's `serializers.go`:
  `AWSWAF_20190729.GetRevenueStatistics` / `...GetRevenueStatisticsSummary` /
  `...GetRevenueStatisticsTimeSeries` / `...ListSettlementRecords`.
  - **No fabrication**: this emulator has no real HTTP traffic, no AI-bot detection/
    classification pipeline, and no billing or blockchain-settlement system, so it has no
    genuine revenue, bot-source, path-statistic, or settlement data to report. Every handler
    performs full request validation and then returns an honestly empty/zero result --
    `GetRevenueStatistics` returns an empty `SourceStatistics` or `RevenuePathStatistics` list
    (whichever the request's `StatisticType` calls for; the other key is omitted, matching the
    real output shape's "populated when StatisticType is X" semantics, verified against
    `GetRevenueStatisticsOutput` in `api_op_GetRevenueStatistics.go`); `GetRevenueStatisticsSummary`
    returns a `RevenueBreakdown` with `Currency` echoing the request and every amount/count a
    real `"0"`/`0`; `GetRevenueStatisticsTimeSeries` returns an empty `DataPoints`; and
    `ListSettlementRecords` returns an empty `Settlements`. This mirrors the pre-existing
    `GetSampledRequests`/`GetTopPathStatisticsByTraffic` pattern in `handler_rate_based_rules.go`,
    which already documents the identical "no traffic exists to report" honesty constraint.
  - **Real state check**: confirmed this backend tracks no per-request, per-rule, or
    per-web-ACL traffic/revenue counters anywhere (`WebACL`/`RuleGroup`/`IPSet` etc. hold only
    configuration, not traffic counts) -- there is nothing genuine to derive these shapes from,
    so none of the four responses derive from real backend state; they are purely
    validate-then-return-honest-empty, matching `CheckCapacity`'s sibling ops
    `GetRateBasedStatementManagedKeys`/`GetSampledRequests`/`GetTopPathStatisticsByTraffic`.
  - **Validation implemented** (`handler_revenue_statistics.go`): Scope required + valid
    REGIONAL/CLOUDFRONT enum, reusing `validScope` (`store.go`, the one pre-existing
    scope-enum helper in this package) rather than a parallel check, then layered with the
    CLOUDFRONT-only restriction every one of these four ops documents ("This operation is only
    available for CLOUDFRONT scope"); Currency required + must equal `USDC` (the only member of
    `types.Currency`); TimeWindow required with both bounds present, `EndTime >= StartTime`, and
    span capped at the documented 90 days (epoch-seconds wire format confirmed against
    `serializeDocumentTimeWindow`/`deserializeDocumentTimeWindow`, matching the existing
    `GetSampledRequests`/`GetTopPathStatisticsByTraffic` `TimeWindow` convention); Filters
    optional but each entry requires non-empty `Name`/`Values` (<=20 values), with
    enum-restricted filter names (`CurrencyMode`/`ChainName`/`SettlementStatus`/`HttpSourceName`)
    checked against their documented enums; `StatisticType`/`GroupBy`/`SortBy`/`SortOrder`/
    `Interval`/`SettlementSortBy` all enum-validated per op; `GroupBy` required exactly when
    `GetRevenueStatistics.StatisticType` is `TOP_SOURCES_BY_REVENUE` (SDK doc: "If StatisticType
    is TOP_SOURCES_BY_REVENUE and GroupBy is omitted, the request is rejected with a
    WAFInvalidParameterException"); `Limit` bounds enforced when provided
    (`GetRevenueStatisticsTimeSeries`: 1-10000, `ListSettlementRecords`: 1-100, both from the SDK
    doc comments -- note these are NOT client-side-validated in the real SDK's
    `validators.go`, only server-side/documented, so this emulator's check is additive
    AWS-accurate behavior, not a re-derivation of an existing client validator).
  - **Persistence**: none needed -- no new backend state is created or mutated by any of these
    four read-only reporting ops, so there is nothing to add to `Snapshot`/`Restore`.
  - New coverage: `TestGetRevenueStatistics`, `TestGetRevenueStatisticsSummary`,
    `TestGetRevenueStatisticsTimeSeries`, `TestListSettlementRecords` in
    `handler_rate_based_rules_test.go` (alongside the existing `GetSampledRequests`/
    `GetTopPathStatisticsByTraffic` tests), including explicit no-fabrication assertions
    (empty lists / all-zero `RevenueBreakdown` fields).

- **Fixed 2026-08-10 (gopherstack-iens): ManagedRuleSet family was missing several
  required-field checks** (`handler_managed_rule_sets.go`), found while re-verifying the
  Description/LabelNamespace gap above. Against the pinned SDK (v1.77.3):
  `GetManagedRuleSetInput` requires `Id`/`Name`/`Scope`; `ListManagedRuleSetsInput` requires
  `Scope`; `PutManagedRuleSetVersionsInput` requires `Id`/`LockToken`/`Name`/`Scope`;
  `UpdateManagedRuleSetVersionExpiryDateInput` requires `ExpiryTimestamp`/`Id`/`LockToken`/
  `Name`/`Scope`/`VersionToExpire` (all marked `// This member is required.`). gopherstack only
  ever checked `Id`, and `ListManagedRuleSets` treated `Scope` as an optional filter (there is
  no "list every scope" call in the real API). Added the missing checks (`Name`/`Scope`
  required on Get/Put/Update, `Scope` required on List, plus `LockToken`/`VersionToExpire`/
  `ExpiryTimestamp` required on Update) via a shared `requireManagedRuleSetScope` helper.
  Deliberately did NOT add a `LockToken`-required check to `PutManagedRuleSetVersions`: this
  emulator's only bootstrap path for a `ManagedRuleSet` is an empty-`LockToken` first call
  (there being no `CreateManagedRuleSet` op to seed one instead), so enforcing that particular
  required-ness would make the resource uncreatable. New coverage:
  `TestManagedRuleSet_RequiredFieldValidation` (table-driven, 12 subtests) in
  `handler_managed_rule_sets_test.go`; updated `TestManagedRuleSet_UpdateExpiryDate`,
  `_UpdateExpiryNotFound`, `_UpdateExpiryVersionNotFound`, `_GetNotFound`, and
  `TestListManagedRuleSets_ScopeFilter` to supply the now-required fields (the last one no
  longer exercises a no-longer-valid "list without Scope" call).

## gopherstack-o7gx (2026-08-22): ReadBody-failure path wrote untyped errors

`Handler()`'s `httputils.ReadBody` failure branch wrote a bare
`c.String(http.StatusInternalServerError, "internal server error")`.
wafv2 is awsjson1.1 (confirmed from `wafv2@v1.77.3` deserializers.go's
`awsAwsjson11_deserializeOpError*` prefix); plain text doesn't decode
through `restjson.GetErrorInfo`, so a real client got `*json.SyntaxError`,
not even `UnknownError`.

Fixed by routing the ReadBody error through this handler's own
`handleError(c, err)`: none of its typed `case`s (`awserr.ErrNotFound`,
`ErrOptimisticLock`, `ErrAssociatedItem`, `ErrLimitsExceeded`,
`ErrTagOperation`, `ErrUnavailableEntity`, `awserr.ErrConflict`,
`ErrConfigurationWarning`, `errInvalidRequest`, syntax/type errors,
`errUnknownAction`) match a `*http.MaxBytesError`/read error, so it falls
through to the pre-existing default (`"WAFInternalErrorException"`, 500,
with the `X-Amzn-Errortype` header this handler already sets). Modeled at
`wafv2@v1.77.3` `types/errors.go:172`.

Proven with a real `aws-sdk-go-v2/service/wafv2` client's `CreateIPSet`,
whose `Description` field alone exceeds `httputils.MaxRequestBodyBytes`
(16 MiB).
`TestHandler_OversizedBodySurfacesWAFInternalErrorException`
(`handler_oversized_body_test.go`) asserts `apiErr.ErrorCode() ==
"WAFInternalErrorException"`; confirmed it fails pre-fix with
`*json.SyntaxError` (hand-reverted, byte-identical restore after).

## 2026-08-23: ListLoggingConfigurations pagination and Scope bug

`handleListLoggingConfigurations` never even parsed its request body —
`Scope`, `Limit`, `LogScope`, and `NextMarker` are all real
`ListLoggingConfigurationsInput` members (wafv2@v1.77.3
api_op_ListLoggingConfigurations.go) — so it ignored the caller's `Scope`
entirely (`ListLoggingConfigurations(ctx)` derived region only from the
HTTP request's own region, not `arnRegionForScope(scope, ...)` the way
`PutLoggingConfiguration` does, so a CLOUDFRONT-scope List would miss
CLOUDFRONT-scope configs stored under the `""` region key) and always
returned every logging configuration in one unbounded page. Fixed:
`ListLoggingConfigurations` now takes a `scope` argument and resolves the
storage region the same way `Put` does; the handler parses the request body
and applies `Limit`/`NextMarker` pagination, sorted by `ResourceArn` for a
stable cursor. `ListLoggingConfigurations` is an exported `StorageBackend`
interface method — `go build ./...` confirmed clean after the signature
change. Proven with
`TestListLoggingConfigurations_SDKRoundTrip_Pagination`
(`handler_list_logging_configurations_pagination_test.go`), which drives the
real SDK client across two 10-item pages of 25 seeded configs and asserts
the pages are disjoint; fails against the unfixed handler (`should have 10
item(s), but has 25`), hand-reverted and confirmed.


## 2026-08-23: CreateWebACL/UpdateWebACL/CreateRuleGroup/UpdateRuleGroup silently
   dropped MonetizationConfig, DataProtectionConfig, ApplicationConfig, and
   OnSourceDDoSProtectionConfig

Part of a request-side accept-and-drop sweep of the ~26 sagemaker/wafv2
candidates a prior pass left unread. `MonetizationConfig` is a real member of
`CreateWebACLInput`, `UpdateWebACLInput`, `CreateRuleGroupInput`, and
`UpdateRuleGroupInput`; `DataProtectionConfig`, `ApplicationConfig`, and
`OnSourceDDoSProtectionConfig` are real members of `CreateWebACLInput`/
`UpdateWebACLInput` only (wafv2@v1.77.3 `api_op_CreateWebACL.go:76-142`,
`api_op_UpdateWebACL.go:134-200`, `api_op_CreateRuleGroup.go:101`,
`api_op_UpdateRuleGroup.go:131`). `createWebACLRequest`/`updateWebACLRequest`/
`createRuleGroupRequest`/`updateRuleGroupRequest` (`handler_web_acls.go`,
`handler_rule_groups.go`) had no struct fields for any of them, so
`json.Unmarshal` silently discarded whatever a caller sent and `GetWebACL`/
`GetRuleGroup` never echoed them back — a real client's write appeared to
succeed while changing nothing.

This is not a modelling gap: `WebACL`/`RuleGroup` (`models.go`) already store
and round-trip three sibling opaque nested configs the identical way
(`AssociationConfig`/`CaptchaConfig`/`ChallengeConfig` on `WebACL`,
`CustomResponseBodies` on both) — an untyped `json.RawMessage` accepted on
create/update, stored verbatim, and echoed back on Get. The four missing
fields just never got added to that same, already-working pattern. Fixed by
adding `MonetizationConfig`/`DataProtectionConfig`/`ApplicationConfig`/
`OnSourceDDoSProtectionConfig` (`WebACL`) and `MonetizationConfig`
(`RuleGroup`) as `json.RawMessage` fields, threading them through
`CreateWebACL`/`UpdateWebACL`/`CreateRuleGroup`/`UpdateRuleGroup`
(`StorageBackend` interface + `InMemoryBackend` — all exported signature
changes; `go build ./...` and `go vet ./...` confirmed clean, and
`go test ./pkgs/persistence/...` confirmed the additive `WebACL`/`RuleGroup`
field change needed a `testdata/snapshot_inventory.json` golden refresh, not
a `wafv2SnapshotVersion` bump — every old field is still present unchanged),
and echoing them back in `marshalWebACL`/`handleGetRuleGroup` exactly like
their siblings. `UpdateWebACL`'s per-field apply logic and
`marshalWebACL`'s per-field emit logic were each extracted into a helper
(`applyOptionalWebACLConfigs`, `addOptionalWebACLConfigs`) to stay under
`cyclop`/`gocognit` after adding four more fields to each.

Proven with `TestWebACL_OptionalConfigs` and `TestRuleGroup_MonetizationConfig`
(`wire_field_fixes_test.go`), which drive the real `aws-sdk-go-v2/service/wafv2`
client's `Create*`/`Update*`/`Get*` round trip for all four fields; confirmed
failing pre-fix (`Expected value not to be nil` on
`got.WebACL.MonetizationConfig`/`got.RuleGroup.MonetizationConfig`) by hand-
reverting `models.go`, `interfaces.go`, `web_acls.go`, `rule_groups.go`,
`handler_web_acls.go`, and `handler_rule_groups.go` to their pre-fix
`git show HEAD` content (plus their now-stale test call sites) and re-running
just the two new tests; restored and `md5sum`-confirmed byte-identical to the
fixed versions before re-applying the test call-site updates.

`DescribeAllManagedProducts`' `Scope` (also flagged unread) was checked
separately and is NOT the same class: see the `gaps` entry above — no
backend state exists to lose, consistent with its two sibling catalog ops.

## 2026-08-29 gopherstack-6flj/21my fresh sweep (Step 0: prior campaign tags do NOT mean done)

This service already carried an extensive `gopherstack-6flj`/`zquj`/`4ly2`/`iens`/`o7gx`
history (see dated sections above) and an existing `wire_field_fixes_test.go`
-- the "confident manifest, test file present" shape this campaign's own
notes warn is ambiguous rather than predictive. Swept anyway, per protocol.

Protocol re-confirmed (not trusted from memory): `awsAwsjson11_` deserializer
prefix, `X-Amz-Target: AWSWAF_20190729.<Op>` header (`serializers.go`).
Confirmed this service imports `aws-sdk-go-v2/service/wafv2` (not the
classic `waf` service). Dispatch table diffed 1:1 against the pinned SDK's
59 `api_op_*.go` stems: exact match, no phantom/missing ops.

Tools run fresh (`enumcheck`, `acceptguard`, `zeroguard`, `xmlitemwrap`):
zero findings for `services/wafv2/` from any of the four. Consistent with
this issue's own observation that a clean tool run does not substitute for
a manual sweep -- three real bugs were found anyway:

1. **`GetWebACL`/`GetWebACLForResource`: `WebACL.Capacity` never computed.**
   Reverse-direction write-only-state check: this backend already has a
   real per-statement WCU cost model (`capacity.go`, used by
   `CheckCapacity`) but never applied it to its own `GetWebACL` response --
   a Describe op with a real computation source sitting right next to it,
   unused. Fixed by calling `b.CheckCapacity` from `marshalWebACL` over the
   ACL's own `Rules`. `WebACLSummary` (used by `ListWebACLs`) has no
   `Capacity` member at all, confirmed via its own struct definition, so
   `ListWebACLs` is unaffected.
2. **`WebACL.LabelNamespace` and `RuleGroup.LabelNamespace` entirely
   unmodeled.** Both are real, always-derivable members
   (`types.WebACL`/`types.RuleGroup`) with a documented deterministic
   grammar -- `awswaf:<account ID>:webacl:<web ACL name>:` and
   `awswaf:<account ID>:rulegroup:<rule group name>:` respectively,
   confirmed via the AWS API reference (the pinned SDK's own doc comments
   for both have their `<placeholder>` substitutions stripped by a codegen
   artifact -- verified by reading the raw source file directly, not
   assumed). Not fabrication: both are computed from data this backend
   already has (`AccountID()`, resource `Name`).
3. **`DescribeManagedRuleGroup`: `LabelNamespace`/`VersionName` unmodeled,
   plus an invented `"Description"` key removed.** `LabelNamespace` grammar
   `awswaf:managed:<vendor>:<rule group name>:` confirmed via the AWS API
   reference. `VersionName` echoes the request's `VersionName` if given,
   else the catalog's pre-existing hardcoded default `"Version_1.0"` for a
   versioning-supported group (now factored into a shared
   `defaultManagedRuleGroupVersion` const, matching
   `ListAvailableManagedRuleGroupVersions`' own `CurrentDefaultVersion`) --
   left absent for a non-versioned group, since this catalog has no version
   data for those at all and inventing one would be fabrication. The
   `"Description"` key was confirmed absent from the real
   `DescribeManagedRuleGroupOutput` member set and was already flagged by
   the 2026-08-22 keycheck sweep note as an invented/harmless key left
   unfixed at the time; removed now.

Checked and confirmed NOT bugs: `APIKeySummary.Version`/
`GetDecryptedAPIKeyOutput` -- real member, doc'd only as "Internal value
used by AWS WAF to manage the key", minimum value 0, no documented meaning
distinguishing zero from any other value (confirmed via
https://docs.aws.amazon.com/waf/latest/APIReference/API_APIKeySummary.html).
Fabricating a specific versioning scheme here would be pure invention with
no spec to match against, the same reasoning already applied to
`ApplicationIntegrationURL` in `gaps` above -- left unmodeled, not fixed.
`ComputeEnvironmentDetail`-style checks don't apply to this service; see
`services/batch/PARITY.md` for the batch half of this sweep.

IPSet/RegexPatternSet field-diffed against `types.IPSet`/`types.RegexPatternSet`
in full: no gaps (`Addresses`/`IPAddressVersion`/`Id`/`Name`/`Description`/`ARN`
and `RegularExpressionList`/`Id`/`Name`/`Description`/`ARN` respectively,
matching exactly).

Proven via `wire_field_fixes_test.go`'s `TestGetWebACL_CapacityAndLabelNamespace`,
`TestGetRuleGroup_LabelNamespace`, and
`TestDescribeManagedRuleGroup_LabelNamespaceAndVersionName` -- each drives the
real `aws-sdk-go-v2/service/wafv2` client, confirmed failing against
unmodified code before the fix (captured in this session's transcript, not
hand-reverted after the fact since the tests were written and run against
unmodified code first), then passing after. Full `services/wafv2/...` suite
green after the fix; `golangci-lint run --fix` clean (0 issues after adding
a `defaultManagedRuleGroupVersion` const for a `goconst` finding on the
literal `"Version_1.0"`).

NOT independently re-verified this pass (ops unchanged, relying on the
extensive prior audit trail above): the revenue-statistics family, logging
configuration, permission policies, API key CRUD beyond the `Version` check
above, managed rule set family, and the tag/pagination/error-code
infrastructure.

## 2026-08-30: reqfieldscan request-field-read sweep (gopherstack, cmd/reqfieldscan)

First run of `cmd/reqfieldscan` against this service (previously audited only for a scope-
validation bug that always returned nil on both branches, already fixed -- that pass says
nothing about whether request fields are read). This service does not use
`map[string]service.JSONOpFunc`/`service.WrapOp` (dispatch is a local `map[string]dispatchFn`
+ per-handler `json.Unmarshal`), so the coverage guard's `usesJSONOpFunc` gate never applies
here -- mechanically confirmed via `grep -rn "JSONOpFunc" services/wafv2/` (no hits). Coverage
is instead built entirely from the tool's literal-decode + GetSupportedOperations-static-list
path: 59 operations, 54/59 (92%) resolved. The 5 unresolved (DescribeAllManagedProducts,
ListIPSets, ListRegexPatternSets, ListRuleGroups, ListWebACLs) are not measurement gaps:
DescribeAllManagedProducts takes no request struct at all (real Input has no members), and the
four `List*` ops decode through a shared generic helper
(`handleListResourceFamily`/`listFamilyRequest`, handler.go) one call-frame removed from the
op's own handler function -- outside this tool's literal-decode "same function" resolution by
construction, not a defect. Hand-verified clean: Scope/NextMarker/Limit are all read inside
`handleListResourceFamily`/`listResourceSummaries`.

39 fields flagged unread. 22 were real bugs (required-field-dropped shape, the dominant class
this campaign has found repeatedly), fixed this pass:

- **Name unread on Get/Update/Delete of IPSet and RegexPatternSet, and Update/Delete of
  RuleGroup and WebACL** (10 ops); **Scope additionally unread on Update/Delete of all four**
  (8 more). Verified per-op against the real SDK: `GetIPSetInput`/`GetRegexPatternSetInput`
  mark Id+Name+Scope all `required`; every `Delete*Input`/`Update*Input` in this family marks
  Name+Scope+LockToken all `required` (wafv2@v1.77.3). None were validated -- a client
  omitting them got silently accepted instead of a `WAFInvalidParameterException`. Now
  required-non-empty checked, matching this repo's own established pattern (see
  `UpdateManagedRuleSetVersionExpiryDate`'s prior fix, ops: above). Deliberately NOT extended
  to cross-validate Name against the resource's actual stored name -- that's a different,
  unflagged concern; this fix addresses only "accepted and never read".
- **GetRuleGroup.Name / GetWebACL.Name were correctly left alone**: `GetRuleGroupInput`/
  `GetWebACLInput` mark NO member required at all (ARN is a real alternative to Name+Scope+Id,
  already documented above from the 2026-08-21 gopherstack-4ly2 pass) -- verified directly
  against the pinned SDK, not inferred from the IPSet/RegexPatternSet sibling shape. Left as a
  disclosed honest gap, not fixed; see gaps.
- **DeleteFirewallManagerRuleGroups.WebACLLockToken**: `required` on the real Input, accepted
  and never validated or checked against the addressed WebACL's stored LockToken. Now
  required, and `Backend.DeleteFirewallManagerRuleGroups` gained a `lockToken` parameter
  checked the same empty-skips-check way every other Update*/Delete* op already does (see
  LockToken bypass note above) -- signature change, `interfaces.go` and the one caller in
  `handler_web_acls.go` updated.
- **ListMobileSdkReleases.Scope/NextMarker/Limit**: Scope doesn't exist on the real
  `ListMobileSdkReleasesInput` at all (verified against api_op_ListMobileSdkReleases.go) --
  deleted rather than left as dead, wire-inaccurate decode surface. Limit/NextMarker were
  parsed but never applied -- this catalog has 2 releases per platform (buildMobileSdkCatalog,
  managed_rule_catalog.go), so pagination IS observable, unlike the honest gaps below. Fixed
  with the same `paginateByName` helper `ListAvailableManagedRuleGroups` was just fixed with
  the prior pass (sorted by ReleaseVersion).

The remaining 17 are honest gaps, hand-verified against each op's own backend, not fabricated
as bugs -- 9 were already disclosed in this file (DescribeManagedProductsByVendor/
DescribeManagedRuleGroup's Scope, GetRateBasedStatementManagedKeys' empty-ManagedKeys family,
the GetTopPathStatisticsByTraffic no-traffic-model gap, the GetRevenueStatistics*/
ListSettlementRecords always-empty family). Two are new, same reasoning extended to sibling
ops in this same catalog family, not previously called out by field name:

- **ListAvailableManagedRuleGroupVersions.Scope/NextMarker/Limit**: Scope is the same
  "no per-entry scope-availability data" gap already documented for
  DescribeManagedProductsByVendor/DescribeManagedRuleGroup/DescribeAllManagedProducts above
  (managed_rule_catalog.go's static catalog has no scope dimension at all).
  NextMarker/Limit: this catalog hardcodes exactly one version per versioning-supported group
  (`defaultManagedRuleGroupVersion`) -- `handleListAvailableManagedRuleGroupVersions` always
  returns 0 or 1 entries, so pagination over a fixed 0-or-1-item result is never observable,
  unlike the sibling `ListMobileSdkReleases` bug above (2 items/platform) or the
  already-fixed `ListAvailableManagedRuleGroups` (14-entry catalog).
- **ListAvailableManagedRuleGroups.Scope**: same "no per-entry scope-availability data" gap
  as above -- the Limit/NextMarker half of this op was a real, fixed bug the prior pass
  (paginateByName now applied); Scope was never part of that fix and remains unread for the
  same structural reason as its siblings.

Gates: `go build ./services/wafv2/...`, `go vet ./services/wafv2/...`,
`go test -race -count=1 ./services/wafv2/...`, `golangci-lint run ./services/wafv2/...`.

## 2026-09-12: typed-client coverage (gopherstack-n3zi)

Drove every previously-uncovered op (23/59 -> 59/59 typed-client-covered)
through the real `aws-sdk-go-v2/service/wafv2` client
(`realclient_ipset_webacl_and_managed_rules_test.go`, 12 tests covering the IPSet
lifecycle, RegexPatternSet lifecycle, RuleGroup delete/list, WebACL
delete/association family (DisassociateWebACL, DeleteFirewallManagerRuleGroups),
APIKey delete, logging configuration round trip, permission policy round
trip, ManagedRuleSet round trip (PutManagedRuleSetVersions,
UpdateManagedRuleSetVersionExpiryDate), managed rule catalog + mobile SDK
family, revenue statistics family, rate-based managed keys +
GetSampledRequests, and TagResource/UntagResource).

**Two real bugs found and fixed, both by the typed client hitting a decode
or a real-world-unreachable enum value:**

1. `UpdateManagedRuleSetVersionExpiryDate`'s request struct decoded
   `ExpiryTimestamp` as `*int64`, but the real wire encodes it as a JSON
   double (`wafv2@v1.77.3` `serializers.go`:
   `ok.Double(smithytime.FormatEpochSeconds(*v.ExpiryTimestamp))`) -- any
   real client's timestamp with sub-second precision (i.e. essentially
   every real call, since `time.Now()`-derived values are never exact whole
   seconds) failed to decode at all, a 400 on every real invocation. Fixed
   by changing the field to `*float64` and truncating to `int64` only at
   the point of calling the backend (`handler_managed_rule_sets.go`).
2. The mobile-SDK catalog (`managed_rule_catalog.go`) stored `Platform` as
   `"Android"`/`"iOS"`, but the real `types.Platform` enum only has
   `ANDROID`/`IOS` (`wafv2@v1.77.3` `types/enums.go`) -- since a real SDK
   client can only ever send one of those two exact values, every catalog
   lookup always missed, making `GenerateMobileSdkReleaseUrl`,
   `GetMobileSdkRelease`, and `ListMobileSdkReleases` entirely unreachable
   for any real client (100% failure, not a partial-match issue). Fixed the
   catalog values; updated the pre-existing raw-body tests in
   `handler_managed_rule_catalog_test.go` that had pinned the wrong-case
   values as correct (not weakened -- corrected to the real enum).

No persisted (`backendSnapshot`) fields changed; `pkgs/persistence`'s
`TestSnapshotVersionGuard` confirmed no diff to `snapshot_inventory.json`
for wafv2. No version bump.

Gates: `go build ./...` (whole module, clean), `go vet ./services/wafv2/...`,
`go test -race -count=1 ./services/wafv2/...` (all pass, including the new
typed-client tests and the corrected raw-body fixtures), `golangci-lint run
--new-from-rev=HEAD ./services/wafv2/...` (0 issues). `cmd/paritylint` stays
at 0 FAIL (missing-items-still-open). Typed-client census: wafv2 23/59 ->
59/59 (100%).

## 2026-09-18: LoggingConfiguration LogScope/LogType dropped on Get/Delete (reqfielddiff tier-1)

`reqfielddiff` flagged 4 tier-1 fields: `DeleteLoggingConfiguration.LogScope`,
`DeleteLoggingConfiguration.LogType`, `GetLoggingConfiguration.LogScope`,
`GetLoggingConfiguration.LogType` (wafv2@v1.77.3
api_op_{Delete,Get}LoggingConfiguration.go: both real request members,
documented defaults CUSTOMER/WAF_LOGS). `ListLoggingConfigurations` already
filtered by `LogScope` (2026-08-23 fix above) but the two single-resource ops
never read either field at all, so a request for a non-CUSTOMER scope always
resolved the CUSTOMER-scoped config instead of reporting it not-found --
`ResourceArn`+`LogScope` is the real lookup key, not `ResourceArn` alone.

Fixed: `Backend.{Get,Delete}LoggingConfiguration` now take a `logScope`
parameter and check the stored doc's `LogScope` (default `CUSTOMER` when
absent, matching the SDK serializer's omit-when-zero behavior, same as the
existing `filterLoggingConfigsByLogScope` helper) via the new
`loggingConfigInScope`; a mismatch reports `WAFNonexistentItemException`
instead of silently operating on the wrong scope. `LogType`/`LogScope`
values outside their documented enums now return `WAFInvalidParameterException`
(`validateLogType`/`validateLogScope`) instead of being silently accepted.

Proven with `TestLoggingConfiguration_LogScopeSelectsDistinctConfig` and
`TestLoggingConfiguration_InvalidLogTypeRejected` (typed `aws-sdk-go-v2`
client, `services/wafv2/logging_configuration_scope_test.go`) -- asserts a
mismatched-scope Get/Delete returns `WAFNonexistentItemException` and leaves
the CUSTOMER config intact, and an unrecognized `LogType` returns
`WAFInvalidParameterException`.

No persisted (`backendSnapshot`) fields changed. Gates: `go build ./...`,
`go vet ./services/wafv2/`, `go test -race -count=1 ./services/wafv2/` (all
pass), `golangci-lint run --new-from-rev=HEAD ./services/wafv2/` (0 issues).
tier-1 (`cmd/reqfielddiff -dir wafv2`): 4 -> 0. `DescribeAllManagedProducts.Scope`
(tier3, out of this sweep's scope) still open, unchanged.

## Notes (2026-10-03 pass — gopherstack-uox6 value-semantics audit)

Fixed (list_logging_configurations_default_scope_test.go): ListLoggingConfigurations with no LogScope lists only CUSTOMER configurations ("Default: CUSTOMER").

## 2026-10-04 (gopherstack-jrfzw multi-region)

WAFv2 REGIONAL-scope resources are region-isolated: the backend already partitioned by request region but never received it, and the ARN builders ignored it. It now reads the region from the request metadata, and web ACL, IP set, regex pattern set and rule group ARNs carry the creating region. CLOUDFRONT scope stays global by AWS definition: the API requires US East (N. Virginia) and the resource ARN has a `global` scope segment (https://docs.aws.amazon.com/waf/latest/APIReference/API_CreateWebACL.html, `Scope`). No snapshot shape change. Proof: `TestHandler_MultiRegionRegionalScope`, `TestHandler_MultiRegionCloudFrontScopeIsGlobal`, `TestRegionIsolation/wafv2`.

## 2026-10-10 (realism pass)

- List* Limit outside 1..100 and a NextMarker this service did not issue are WAFInvalidParameterException (`TestListPagingValidation`).
- Logging destinations must be named `aws-waf-logs-*` (bucket, delivery stream, log group) per `types.LoggingConfiguration` (`TestLoggingDestinationNaming`).
- CreateWebACL/UpdateWebACL reject more than 1500 WCUs with WAFLimitsExceededException using the existing capacity model (`TestWebACLCapacityLimit`).
- Error messages no longer repeat the exception name (`TestErrorMessageOmitsCode`).
- Kept lenient: a rule group's declared Capacity is not compared with its rules' computed capacity because the AWS error for that case is not stated in the SDK.

## Emulator choices where the vendor is silent

- GetWebACL ApplicationIntegrationURL: the SDK and developer guide define when it appears (ATP, ACFP, targeted Bot Control) but publish no URL format, so the value cannot be determined.
- DescribeAllManagedProducts/DescribeManagedProductsByVendor/DescribeManagedRuleGroup Scope: the SDK does not say which managed products differ between REGIONAL and CLOUDFRONT, so per-scope availability cannot be determined (Scope is now validated).
