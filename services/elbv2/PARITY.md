---
service: elbv2
sdk_module: aws-sdk-go-v2/service/elasticloadbalancingv2@v1.67.0   # bumped from v1.54.8 this pass (go.mod already pinned v1.58.5; PARITY.md was stale)
last_audit_commit: d522d763f  # 2026-09-19 leak-audit follow-up (gopherstack-1x2u0)
last_audit_date: 2026-10-11
                              # 5 tier-1 findings real, all fixed (CreateLoadBalancer/SetSubnets
                              # .EnablePrefixForIpv6SourceNat, CreateTargetGroup.IpAddressType,
                              # SetSecurityGroups.EnforceSecurityGroupInboundRulesOnPrivateLink
                              # Traffic, DescribeSSLPolicies.LoadBalancerType). Tier-1: 5 -> 0.
                              # See 2026-09-18 Notes entry.
overall: A            # this pass: re-verified the 2026-07-05 audit's claims and field-diffed the
                       # two items it had explicitly left deferred/gap'd. Found and fixed two real
                       # bugs: RegexValues (a real SDK field) was entirely unimplemented, and the
                       # AddTrustStoreRevocations request/response shape had a gopherstack-invented
                       # field (plain, non-S3 RevocationContents.member.N) plus a wrong scalar type
                       # (RevocationId modeled as string; real wire type is int64). Also surveyed the
                       # full types.go surface for fields added to the SDK since the last audit;
                       # several genuinely new (2024/2025-era) AWS features are not yet implemented
                       # here -- see deferred below, listed with reasons rather than silently ok'd.
                       # 2026-08-07 pass (bd gopherstack-q1z2): implemented Rule.Transforms
                       # (host-header-rewrite/url-rewrite) end to end on CreateRule/ModifyRule/
                       # DescribeRules -- see families.rule-transforms. Remaining deferred items
                       # (jwt-validation action, TargetHealth AnomalyDetection/AdministrativeOverride,
                       # LoadBalancer IPAM/Outposts fields, CreateTargetGroup default-attribute completeness)
                       # not touched this pass -- still real, still out of scope, see deferred/gaps.
ops:
  CreateLoadBalancer: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED 2026-09-18 (reqfielddiff tier-1): EnablePrefixForIpv6SourceNat (real, api_op_CreateLoadBalancer.go) was parsed nowhere; now applied (default off) and echoed."}
  DeleteLoadBalancer: {wire: ok, errors: ok, state: ok, persist: ok}
  DescribeLoadBalancers: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: NotFound errors were HTTP 404 (should be 400, see Notes)"}
  ModifyLoadBalancerAttributes: {wire: ok, errors: ok, state: ok, persist: ok}
  DescribeLoadBalancerAttributes: {wire: ok, errors: ok, state: ok, persist: ok}
  SetSecurityGroups: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED 2026-09-18 (reqfielddiff tier-1): EnforceSecurityGroupInboundRulesOnPrivateLinkTraffic (real, api_op_SetSecurityGroups.go) was parsed nowhere -- the response always hardcoded \"off\" regardless of request or the real \"on\" default. Now applied and echoed; an omitted flag on a later call leaves the current value unchanged rather than resetting it."}
  SetSubnets: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED 2026-09-18 (reqfielddiff tier-1): EnablePrefixForIpv6SourceNat was parsed nowhere -- the response always hardcoded \"off\". Now applied and echoed; an omitted flag leaves the load balancer's current value unchanged."}
  SetIpAddressType: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateTargetGroup: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED 2026-09-18 (reqfielddiff tier-1): IpAddressType (real, api_op_CreateTargetGroup.go, default ipv4) had no backing field on TargetGroup at all; added, applied, and echoed."}
  DeleteTargetGroup: {wire: ok, errors: fixed, state: ok, persist: ok, note: "FIXED (error-path sweep, 2026-08-29): raised TargetGroupNotFound for a missing target group, but DeleteTargetGroup's own deserializeOpError models only ResourceInUse -- no TargetGroupNotFound anywhere in its switch (unlike every other resource family's Delete op, which all model their own NotFound). Now idempotent on a missing target group, matching AWS. FIXED (gopherstack-avy, 2026-09-04): deleting a target group with a target still mid-initial-health-check or mid-drain never removed its entry from targetReadyAt/targetDrainingUntil (both keyed by tgArn) -- unbounded leak on repeated create/delete of churny target groups, persisted through Snapshot/Restore too. Now cleared in DeleteTargetGroup."}
  DescribeTargetGroups: {wire: ok, errors: ok, state: ok, persist: ok}
  ModifyTargetGroup: {wire: ok, errors: ok, state: ok, persist: ok}
  ModifyTargetGroupAttributes: {wire: ok, errors: ok, state: ok, persist: ok}
  DescribeTargetGroupAttributes: {wire: ok, errors: ok, state: ok, persist: ok}
  RegisterTargets: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: omitted Targets.member.N.Port was stored as 0 instead of defaulting to the target group's port (AWS behaviour), corrupting DescribeTargetHealth/Deregister lookups for any caller that omits Port"}
  DeregisterTargets: {wire: ok, errors: ok, state: ok, persist: ok, note: "same Port-defaulting fix as RegisterTargets"}
  DescribeTargetHealth: {wire: ok, errors: ok, state: ok, persist: ok, note: "Targets.member.N filter now also defaults omitted Port before matching against registered targets"}
  CreateListener: {wire: ok, errors: fixed, state: ok, persist: ok, note: "fixed: AlpnPolicy was modeled/serialized as a bare string; real wire shape is a list (AlpnPolicy.member.N request, <AlpnPolicy><member> response). ERRORS FIXED (error-path sweep, 2026-08-29): CreateListener models TargetGroupNotFound, but never validated that DefaultActions' forward target group references actually exist -- a listener could be created pointing at a target group that was never created (missing-error). Now validates via the new validateForwardTargetGroupsExist, shared with ModifyListener/CreateRule/ModifyRule."}
  DeleteListener: {wire: ok, errors: ok, state: ok, persist: ok}
  DescribeListeners: {wire: ok, errors: ok, state: ok, persist: ok, note: "AlpnPolicy list-shape fix applies here too. 2026-08-30: fixed a pagination-drop bug -- see Notes marker-cursor sweep."}
  ModifyListener: {wire: ok, errors: fixed, state: ok, persist: ok, note: "AlpnPolicy list-shape fix applies here too. ERRORS FIXED (error-path sweep, 2026-08-29): same missing forward-target-group-existence check as CreateListener, now validated when DefaultActions is supplied."}
  ModifyListenerAttributes: {wire: ok, errors: ok, state: ok, persist: ok}
  DescribeListenerAttributes: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateRule: {wire: ok, errors: fixed, state: ok, persist: ok, note: "ERRORS FIXED (error-path sweep, 2026-08-29): same missing forward-target-group-existence check as CreateListener (see below); added fallback to the legacy top-level Values.member.N field for host-header/path-pattern conditions when the modern HostHeaderConfig/PathPatternConfig is absent (both are valid on the real wire). NEW 2026-08-07: Transforms (types.RuleTransform, host-header-rewrite/url-rewrite) now parsed/validated/stored/returned -- see families.rule-transforms"}
  DeleteRule: {wire: ok, errors: ok, state: ok, persist: ok}
  DescribeRules: {wire: ok, errors: ok, state: ok, persist: ok, note: "2026-08-30: fixed a pagination-drop bug -- see Notes marker-cursor sweep."}
  ModifyRule: {wire: ok, errors: fixed, state: ok, persist: ok, note: "ERRORS FIXED (error-path sweep, 2026-08-29): same missing forward-target-group-existence check as CreateListener; same legacy-Values fallback as CreateRule. NEW 2026-08-07: Transforms/ResetTransforms now handled -- ResetTransforms clears Transforms, a non-empty Transforms replaces it, and specifying both is rejected (InvalidParameter), matching ModifyRuleInput's doc comment"}
  SetRulePriorities: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: the priority-conflict error code was fabricated (\"DuplicatePriority\"); real AWS code is \"PriorityInUse\" (PriorityInUseException)"}
  AddTags: {wire: ok, errors: fixed, state: ok, persist: ok, note: "ERRORS FIXED (error-path sweep, 2026-08-29): AddTags models LoadBalancerNotFound/TargetGroupNotFound/ListenerNotFound/RuleNotFound/TrustStoreNotFound for an unknown resource ARN, but the backend silently skipped any ARN it couldn't find instead of raising (missing-error). Now raises the resource-type-specific NotFound via the new notFoundErrorForResourceARN, matching AddTags/RemoveTags/DescribeTags' shared not-found set."}
  RemoveTags: {wire: ok, errors: fixed, state: ok, persist: ok, note: "ERRORS FIXED (error-path sweep, 2026-08-29): same missing-error as AddTags -- an unknown resource ARN was silently no-op'd instead of raising."}
  DescribeTags: {wire: ok, errors: fixed, state: ok, persist: ok, note: "ERRORS FIXED (error-path sweep, 2026-08-29): same missing-error as AddTags -- an unknown resource ARN returned an empty tag list under that key instead of raising."}
  AddListenerCertificates: {wire: ok, errors: ok, state: ok, persist: ok}
  DescribeListenerCertificates: {wire: ok, errors: ok, state: ok, persist: ok}
  RemoveListenerCertificates: {wire: ok, errors: ok, state: ok, persist: ok}
  AddTrustStoreRevocations: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed (2026-07-05): response never returned AddTrustStoreRevocationsResult.TrustStoreRevocations at all (empty body) despite the mutation succeeding - classic disguised-stub shape; now echoes the added revocations with RevocationId/RevocationType/NumberOfRevokedEntries/TrustStoreArn. fixed (2026-07-23): the request parser accepted a plain, non-S3 `RevocationContents.member.N` value (e.g. a bare string) as a complete revocation entry - this shape does NOT exist on the real wire (types.RevocationContent is always S3Bucket/S3Key/S3ObjectVersion/RevocationType, verified against serializers.go's awsAwsquery_serializeDocumentRevocationContent); DELETED per the no-invented-fields rule. Also fixed: RevocationId was generated client-request-side as a string (a literal echo of the invented plain field, or a `\"s3-<uuid>\"` for S3-structured entries) - real AWS RevocationId is int64, assigned server-side when AWS parses the uploaded file, never client-supplied (verified against types.TrustStoreRevocation.RevocationId *int64). Now backend-assigned via a monotonic int64 counter (InMemoryBackend.revocationIDCounter, persisted in Snapshot/Restore)."}
  CreateTrustStore: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED (2026-08-13, bd gopherstack-hl3h): the request parser never read CaCertificatesBundleS3Bucket/CaCertificatesBundleS3Key (both required on CreateTrustStoreInput, verified against elasticloadbalancingv2@v1.58.5 api_op_CreateTrustStore.go:34-42) or the optional CaCertificatesBundleS3ObjectVersion; wire: ok was false -- these were silently dropped on every real client call. Now read and stored on TrustStore (CaCertificatesBundleS3Bucket/Key/ObjectVersion, all inert: no real S3 backing to fetch the bundle from, so they never feed NumberOfCaCerts or bundle content -- see GetTrustStoreCaCertificatesBundle's own documented gap below). Not exposed on DescribeTrustStores' response (real AWS doesn't return them there either)."}
  DeleteSharedTrustStoreAssociation: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteTrustStore: {wire: ok, errors: ok, state: ok, persist: ok}
  DescribeAccountLimits: {wire: ok, errors: ok, state: ok, persist: n/a, note: "static limits table verified against AWS defaults"}
  DescribeCapacityReservation: {wire: ok, errors: ok, state: ok, persist: ok}
  DescribeSSLPolicies: {wire: ok, errors: ok, state: ok, persist: n/a, note: "static policy list verified against real AWS SSL policy names/ciphers. FIXED 2026-09-18 (reqfielddiff tier-1): LoadBalancerType was parsed nowhere; now applied for the one case with a solid AWS-documented answer -- Gateway Load Balancers operate at layer 3 and have no TLS listeners, so LoadBalancerType=gateway now returns an empty policy list. application/network are left unfiltered (both share the same predefined catalog); no per-policy app-vs-network metadata is modeled, since that finer split isn't confidently sourced."}
  DescribeTrustStoreAssociations: {wire: ok, errors: ok, state: ok, persist: ok, note: "2026-08-30: fixed a pagination-drop bug (no sort at all) -- see Notes marker-cursor sweep."}
  DescribeTrustStores: {wire: ok, errors: ok, state: ok, persist: ok}
  DescribeTrustStoreRevocations: {wire: ok, errors: ok, state: ok, persist: ok, note: "CRITICAL fix (2026-07-05): response list field was named RevocationContents; real wire field (verified against the SDK deserializer) is TrustStoreRevocations. A real SDK client parsing this response would have silently received an EMPTY list on every call despite the mock holding real revocation data. RevocationId is now int64 (see AddTrustStoreRevocations note, 2026-07-23)."}
  GetResourcePolicy: {wire: ok, errors: ok, state: ok, persist: ok}
  GetTrustStoreCaCertificatesBundle: {wire: partial, errors: ok, state: ok, persist: n/a, note: "Location is always empty string; there is no real S3-backed bundle to point to in this emulator. Documented gap, not fixed (see gaps)"}
  GetTrustStoreRevocationContent: {wire: ok, errors: ok, state: ok, persist: n/a, note: "same Location-always-empty gap as GetTrustStoreCaCertificatesBundle (see gaps). FIXED (2026-08-13, bd gopherstack-hl3h): the request parser never read RevocationId (required on GetTrustStoreRevocationContentInput, verified against api_op_GetTrustStoreRevocationContent.go:29-39) and never checked whether the revocation existed on the trust store -- any RevocationId, including one nobody ever assigned, silently returned 200. Now RevocationId is required and validated against the trust store's revocations, returning RevocationIdNotFound (400) when absent, matching the real deserializer's error switch."}
  ModifyCapacityReservation: {wire: ok, errors: ok, state: ok, persist: ok}
  ModifyIpPools: {wire: ok, errors: ok, state: ok, persist: ok}
  ModifyTrustStore: {wire: ok, errors: ok, state: ok, persist: ok, note: "CRITICAL fix (2026-08-13, bd gopherstack-einq): the request parser read a `Name` param that does not exist on ModifyTrustStoreInput at all (verified against elasticloadbalancingv2@v1.58.5 api_op_ModifyTrustStore.go:33-49 -- the only fields are TrustStoreArn, CaCertificatesBundleS3Bucket, CaCertificatesBundleS3Key, CaCertificatesBundleS3ObjectVersion) -- every real client's call was silently renaming trust stores based on a field AWS never sends, wire: ok was false. Name-reading removed; ModifyTrustStore is now a validating lookup (TrustStoreArn must exist). FIXED (2026-08-13, bd gopherstack-hl3h): CaCertificatesBundleS3Bucket/Key/ObjectVersion are now read and stored on TrustStore, same inert-content model as CreateTrustStore (line above) -- both ops wire the same shape consistently, neither validates the two required fields are non-empty (would break the many existing tests that create/modify trust stores without a bundle; AWS-side rejection of a missing required field is not modeled here, matching this emulator's general non-enforcement of SDK-level 'This member is required' constraints elsewhere)."}
  RemoveTrustStoreRevocations: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed (2026-07-23): RevocationIds.member.N is a list of int64 on the real wire (types.RemoveTrustStoreRevocationsInput.RevocationIds []int64); the mock previously treated each entry as an opaque string. Now parses each member as an int64 (ErrInvalidParameter on a non-numeric entry)."}
families:
  error-codes-and-http-status: {status: ok, note: "SYSTEMIC fix — see Notes. All *NotFound / Duplicate* / ResourceInUse / OperationNotPermitted / InvalidConfigurationRequest / PriorityInUse sentinel errors now map to HTTP 400, matching real AWS query-protocol behaviour (verified against the elasticloadbalancingv2 api-2.json model, which sets httpStatusCode=400 for every exception shape in this service). Previously NotFound errors returned 404 and AlreadyExists/DuplicateListener returned 409, which is REST-JSON-style, not query-protocol-style (EC2, also query-protocol, already uses 400-for-everything in this codebase - confirmed as the established, correct pattern)."
  actions (forward/redirect/fixed-response/authenticate-cognito/authenticate-oidc): {status: ok, note: "verified field-by-field against Action/RedirectActionConfig/FixedResponseActionConfig/ForwardActionConfig/AuthenticateCognitoActionConfig/AuthenticateOidcActionConfig; all wire field names and nesting correct, no changes needed"}
  conditions (host-header/path-pattern/http-header/query-string/source-ip/http-request-method): {status: ok, note: "verified nested *Config wire shapes (HostHeaderConfig.Values.member.N etc.) against RuleCondition; added legacy top-level Values.member.N fallback for host-header/path-pattern (see CreateRule/ModifyRule above). fixed (2026-07-23): RegexValues (types.RuleCondition.RegexValues / HostHeaderConditionConfig.RegexValues / PathPatternConditionConfig.RegexValues / HttpHeaderConditionConfig.RegexValues - valid only for host-header, path-pattern, http-header) is now parsed (nested *Config.RegexValues.member.N form, with a top-level Conditions.member.N.RegexValues.member.N fallback matching the Values precedent) and serialized back on CreateRule/ModifyRule/DescribeRules responses. Condition.RegexValues added to the backend model."}
  rule-transforms (host-header-rewrite/url-rewrite): {status: ok, note: "NEW 2026-08-07 (bd gopherstack-q1z2). Field-diffed against types.RuleTransform/HostHeaderRewriteConfig/UrlRewriteConfig/RewriteConfig and the query-protocol serializers/deserializers (Transforms.member.N.Type, .HostHeaderRewriteConfig.Rewrites.member.M.{Regex,Replace}, .UrlRewriteConfig.Rewrites.member.M.{Regex,Replace} on request; same nested shape under Rule.Transforms on response). CreateRule/ModifyRule/DescribeRules all round-trip Transforms. Validation matches the real API's documented constraints (verified against RuleTransform/ModifyRuleInput doc comments, not invented): Type restricted to host-header-rewrite/url-rewrite, at most one of each type per rule, each RewriteConfig requires both Regex and Replace (both 'This member is required' on the real type), and ModifyRule rejects specifying both Transforms and ResetTransforms in the same request (documented mutually exclusive). ResetTransforms clears Transforms entirely; a non-empty Transforms without ResetTransforms replaces the existing list (same optional-patch semantics as Actions/Conditions)."}
  listener-certificates / ssl-policies / trust-stores (association and revocation add/remove/describe): {status: ok, note: "AddTrustStoreRevocations and DescribeTrustStoreRevocations wire bugs fixed (see ops above); everything else in this family verified correct. FIXED (2026-08-13, bd gopherstack-hl3h): CreateTrustStore/ModifyTrustStore's CaCertificatesBundleS3Bucket/Key/ObjectVersion and GetTrustStoreRevocationContent's RevocationId (see ops above)."}
  target-health-lifecycle (initial-to-healthy transition / draining-to-removed transition / reason codes): {status: ok, note: "healthStateHealthy/unhealthy/initial/draining and Elb.InitialHealthChecking/Target.DeregistrationInProgress/Target.NotRegistered reason codes verified byte-for-byte against types.TargetHealthStateEnum/TargetHealthReasonEnum. Port-defaulting fix applies across Register/Deregister/DescribeTargetHealth (see ops above)."}
  load-balancer-attributes / target-group-attributes / listener-attributes (Modify/Describe): {status: partial, note: "load-balancer-attributes/listener-attributes unchanged this pass, previously verified against real AWS defaults. target-group-attributes: ModifyTargetGroupAttributes/DescribeTargetGroupAttributes wire shape and any explicitly-set key/value round-trip correctly, but CreateTargetGroup's default attribute map (target_groups.go, 5 keys: deregistration_delay.timeout_seconds/stickiness.enabled/stickiness.type/load_balancing.algorithm.type/slow_start.duration_seconds) is missing several attributes real AWS always pre-populates on DescribeTargetGroupAttributes (verified against types.TargetGroupAttribute's doc comment: proxy_protocol_v2.enabled, preserve_client_ip.enabled, stickiness.app_cookie.*, target_group_health.dns_failover.*/unhealthy_state_routing.*, target_health_state.unhealthy.*, deregistration_delay.connection_termination.enabled, load_balancing.algorithm.anomaly_mitigation, target_failover.on_deregistration/on_unhealthy, and lambda.multi_value_headers.enabled for Lambda target groups) - see deferred"}
  capacity-reservation / ip-pools / resource-policy / account-limits / ssl-policies: {status: ok, note: "unchanged this pass; verified op-by-op, all accurate"}
  data-plane (HTTP forwarding): {status: ok, note: "Application LB listeners route real HTTP at /_gopherstack/elbv2/<lb-name>/... or by Host header equal to the LB DNSName (or its .elb.localhost alias); see the 2026-10-11 data plane section. Tests: services/elbv2/dataplane_test.go, dataplane_lambda_test.go."}
gaps: []
items_still_open: []
structural_gaps:
  - "Default (--elbv2-listeners=routed) data plane has no real listener sockets or TLS: HTTPS listeners are served as plain HTTP on the emulator port and the client address is the TCP peer of the emulator. --elbv2-listeners=real binds a socket per listener (see 2026-10-29 section); HTTP/2, gRPC, mTLS, UDP proxy protocol and IAM-uploaded server certificates (no private key stored) are not served even there."
  - "GetTrustStoreCaCertificatesBundle/GetTrustStoreRevocationContent return an empty Location: the real value is a presigned URL to an AWS-owned copy of the bundle, which the emulator does not store. The ops still validate TrustStoreNotFound/RevocationIdNotFound."
deferred:
  - "TargetHealth.AnomalyDetection and AdministrativeOverride are never returned: no anomaly-mitigation or zonal-shift subsystem exists to source them, and the default values AWS reports when idle are unverified."
  - "authenticate-cognito, authenticate-oidc and jwt-validation actions are stored and echoed (including AuthenticationRequestExtraParams and JwtValidationConfig); the data plane answers 501 for them rather than executing them: no Cognito/OIDC redirect flow and no JWKS fetch or token validation exists."
leaks: {status: clean, note: "runHealthReconciler's ticker-based goroutine is unchanged and already correctly stopped by Close(); targetReadyAt/targetDrainingUntil maps were the one place persistence was incomplete (see Notes) - now both fully round-trip through Snapshot/Restore, including a nil-map defensive re-init on Restore for snapshots taken before targetDrainingUntil existed (assigning into a nil top-level map panics on next write, e.g. the next RegisterTargets/DeregisterTargets call after a restore). 2026-07-23: new revocationIDCounter field added under the same coarse b.mu lock as every other backend mutation (AddTrustStoreRevocations already held the write lock); no new lock paths, goroutines, or ghost rows introduced. elbv2SnapshotVersion bumped 1->2 (see Notes) because a v1 snapshot's trustStores table can hold string-shaped RevocationIds that would fail to unmarshal into the new int64 field - handled the same discard-cleanly-on-mismatch way as every other version bump in this codebase, not a partial-decode risk. FIXED (gopherstack-avy, 2026-09-04): the prior 'clean' verdict was wrong -- DeleteTargetGroup never cleared targetReadyAt[tgArn]/targetDrainingUntil[tgArn], so a target group deleted while a target was still mid-initial-health-check or mid-drain left a ghost entry under its now-dead ARN forever (unbounded growth under a create/delete-churn workload, and persisted through Snapshot/Restore). See ops.DeleteTargetGroup and TestDeleteTargetGroup_LifecycleMapsCleaned (target_groups_test.go). FIXED (gopherstack-cq0z, 2026-09-06): the same shape hit resourcePolicies -- DeleteLoadBalancer never cleared resourcePolicies[lbArn]. GetResourcePolicy has no existence check against the load balancer, so it still returned the stale policy for a deleted LB's own ARN, and resourcePolicies is persisted verbatim in Snapshot() regardless. Now cleared in DeleteLoadBalancer. See TestDeleteLoadBalancer_ClearsResourcePolicy."}
---

## Notes

**2026-10-07:** DescribeSSLPolicies now serves the 45 predefined policies from the ALB and NLB security-policy user guide pages (ssl_policy_catalog.go): ciphers and protocols per policy, SupportedLoadBalancerTypes from which page lists the policy (ELBSecurityPolicy-2015-05 is NLB only), and a LoadBalancerType filter. Fixes the invented ELBSecurityPolicy-TLS13-1-3-2022-11 (documented name is -2021-06) and the wrong cipher lists for 2016-08 and TLS13-1-2-2021-06. TestDescribeSSLPolicies_LoadBalancerType / _CatalogShape.

### 2026-09-19 leak-audit follow-up (gopherstack-1x2u0 Part 2)

`go b.runHealthReconciler()` (store.go) is a method-value launch the earlier
"go func" grep missed. `Close()` already existed but ~36 test call sites never
called it; retrofitted them with `t.Cleanup(b.Close)` and added
`leak_main_test.go`. `go test -race -count=1 ./services/elbv2/...` passes clean.

### 2026-09-18 zeroguard: ModifyListener/ModifyTargetGroup omitted-member fix

Form-encoded (awsquery): "omitted" means the form key is absent, not that
`vals.Get` returns "". ModifyListener.SslPolicy/.Port and ModifyTargetGroup's
HealthCheckPort/HealthCheckPath/HealthCheckIntervalSeconds/
HealthCheckTimeoutSeconds/HealthyThresholdCount/UnhealthyThresholdCount all
read via `vals.Get`/`parseOptionalInt32` (0-or-""-for-missing), so an
omitted field and an explicit empty/zero were indistinguishable. Fixed via
`vals.Has` (new `formStringPtr`/`bindOptionalInt32Field` helpers, mirroring
autoscaling's `formStringOrNil`) threaded through as `*string`/`*int32`.
ListenerArn/TargetGroupArn stay plain strings: required lookup identifiers,
never written back to state. Rows 11 -> 2.

### 2026-09-18 (gopherstack-xhu2t): reqfielddiff tier-1 request-field sweep

Fixed all 5 tier-1 findings, all real (awsquery form reads the tool can't see, so it
under-detects; every one of these was independently confirmed dropped by grepping the
handler before fixing): CreateLoadBalancer/SetSubnets.EnablePrefixForIpv6SourceNat,
CreateTargetGroup.IpAddressType, SetSecurityGroups.EnforceSecurityGroupInboundRules
OnPrivateLinkTraffic, DescribeSSLPolicies.LoadBalancerType (partial: only the
well-sourced gateway-has-no-TLS-listeners case). Proven by 4 new typed-client tests
(wire_request_fields_test.go). Tier-1: 5 -> 0. Added 3 additive persisted fields
(LoadBalancer.EnablePrefixForIpv6SourceNat/EnforceSGInboundRulesOnPrivateLink,
TargetGroup.IPAddressType) to the snapshot inventory golden, no version bump.

Protocol: ELBv2 uses the classic AWS "Query" protocol (form-urlencoded request,
`Version=2015-12-01`, XML response with `<OpNameResponse><OpNameResult>...`), the same
family as EC2 and Auto Scaling in this codebase. Verified against
`aws-sdk-go-v2/service/elasticloadbalancingv2@v1.54.8`'s `deserializers.go` /
`types/errors.go`, and cross-checked exact error codes + HTTP statuses against the
upstream `aws-sdk-go@v1.55.5` `models/apis/elasticloadbalancingv2/2015-12-01/api-2.json`
(every exception shape in that model declares `httpStatusCode: 400`, no exceptions).

### Highest-value finding: error HTTP status codes were REST-JSON-shaped, not query-protocol-shaped

Real AWS ELBv2 (and every other query-protocol service) returns **HTTP 400 for every
client error**, including NotFound and AlreadyExists conditions — the SDK's error
deserializer dispatches purely on the `<Code>` XML text (verified by reading
`awsAwsquery_deserializeOpErrorCreateLoadBalancer` etc.), never on HTTP status. Before
this pass, `elbv2ErrorCode` mapped `*NotFound` sentinels to `http.StatusNotFound` (404)
and `*AlreadyExists`/`DuplicateListener` to `http.StatusConflict` (409) — a REST-JSON
convention that doesn't apply here. This is invisible to a Go SDK client (which only
looks at the XML `<Code>`) but wire-inaccurate for anything that inspects the raw HTTP
status (curl-based tooling, non-SDK clients, some retry middlewares). Confirmed EC2 in
this same codebase (also query-protocol) already uses `http.StatusBadRequest`
uniformly for its entire `errCodeLookup` table — i.e. elbv2's 404/409 usage was the
anomaly relative to established codebase convention, not the norm. Fixed by changing
every `NotFound`/`AlreadyExists`/`DuplicateListener` mapping in `elbv2ErrorCode` to 400,
and updated ~45 test assertions across `handler_test.go`,
`handler_accuracy_batch1_test.go`, `handler_accuracy_batch2_test.go`, and
`parity_b_test.go` that had encoded the wrong (404/409) expectation.

### AlpnPolicy wire-shape bug (wrong list wrapper — parity-principles.md bug class #2)

`Listener.AlpnPolicy` was modeled as a bare `string`, parsed via
`vals.Get("AlpnPolicy.member.1")` and serialized as `<AlpnPolicy>value</AlpnPolicy>`.
Real AWS (`types.Listener.AlpnPolicy` is `[]string`, verified against the SDK's
`awsAwsquery_deserializeDocumentAlpnPolicyName` which decodes a `<member>`-wrapped
list) requires `AlpnPolicy.member.N` on requests and `<AlpnPolicy><member>...</member>
</AlpnPolicy>` on responses. Fixed end-to-end: `Listener.AlpnPolicy`,
`CreateListenerInput.AlpnPolicy`, `ModifyListenerInput.AlpnPolicy` are now `[]string`;
the handler parses all `AlpnPolicy.member.N` values; the XML projection uses a
`*xmlStringList` (nil when empty, omitted from the response, matching the
`Certificates` field's existing convention). Added `Test_AlpnPolicyWireShape`
(table-driven: single policy / multiple policies / no policy) covering
CreateListener + DescribeListeners round-trip.

### DescribeTrustStoreRevocations / AddTrustStoreRevocations wire-shape bugs

Two related bugs, same root cause (never checked the SDK deserializer for the exact
result field name):

1. `DescribeTrustStoreRevocationsResult`'s list field was named `RevocationContents`
   in the mock. The real field (verified against
   `awsAwsquery_deserializeOpDocumentDescribeTrustStoreRevocationsOutput`, which only
   recognizes `TrustStoreRevocations` and silently `Skip()`s anything else) is
   `TrustStoreRevocations`. A real SDK client would have received an **empty list on
   every call**, even though the mock's internal state held real revocation data —
   this is the "wrong root element" bug class from parity-principles.md #2, just one
   level deeper (correct outer `DescribeTrustStoreRevocationsResult` root, wrong inner
   list field).
2. `AddTrustStoreRevocations`'s response never included a Result section at all — the
   mutation succeeded server-side but the client got back an empty envelope. Real AWS
   returns `AddTrustStoreRevocationsResult.TrustStoreRevocations` describing exactly
   what was added (RevocationId/RevocationType/NumberOfRevokedEntries/TrustStoreArn).
   This is the "op returns real state but is missing the documented response shape"
   pattern flagged in parity-principles.md #4 — worth double-checking on any op whose
   test coverage only asserts `http.StatusOK` without decoding the body (which is
   exactly how this one stayed hidden: `TestELBv2_TrustStoreFullLifecycle` asserted
   `revRec.Code == 200` but never unmarshalled `revRec.Body`).

Both fixed; `xmlRevocationContent` gained a `TrustStoreArn` field (present on both real
AWS types `TrustStoreRevocation` and `DescribeTrustStoreRevocation`), and
`TestELBv2_TrustStoreFullLifecycle` was corrected to decode against
`TrustStoreRevocations` (not `RevocationContents`) and extended to assert the
`AddTrustStoreRevocations` response body content.

### PriorityInUse error code

`ErrDuplicateRulePriority` was wired to the fabricated code `"DuplicatePriority"`. Real
AWS (verified against `types.PriorityInUseException`/api-2.json) uses
`"PriorityInUse"`. Fixed in `backend.go` and `elbv2ErrorCode`; updated
`TestDuplicateRulePriorityErrorCode` (this test encoded the wrong behaviour, per
parity-principles.md's "fix tests only where they encoded wrong behavior" rule).

### Target port defaulting

`RegisterTargets`/`DeregisterTargets`/`DescribeTargetHealth`'s `Targets.member.N.Port`
is optional on the real wire (`types.TargetDescription.Port *int32`) — when omitted,
AWS defaults it to the target group's configured port. The mock previously stored/
matched on a bare `0` for any caller that omitted Port, which silently broke
`DescribeTargetHealth`/`DeregisterTargets` lookups for such targets (their registered
port would never match a later request's implicit-zero port unless the caller
"happened" to also omit Port every time). Fixed via a new
`Handler.resolveTargetGroupPort`/`defaultTargetPorts` pair applied in all three
handlers — additive, no `StorageBackend` interface signature change.

### Persistence gap: targetDrainingUntil never survived Restore

`InMemoryBackend.targetDrainingUntil` (tracks when a draining/deregistering target
should be actually removed from its target group) was entirely absent from
`backendSnapshot`. After a Restore, any target that was mid-drain at snapshot time
would keep its `HealthState="draining"` forever — `reconcileTargetHealth`'s expiry
goroutine had no record of when to remove it. Separately, `targetReadyAt` WAS in the
snapshot but `Restore()` was missing the standard nil-guard the other maps got,
meaning it could restore as a literal `nil` map for old/empty snapshots; the very next
`RegisterTargets` call assigning into `b.targetReadyAt[tgArn][key]` would then panic
("assignment to entry in nil map"). Both fixed: `targetDrainingUntil` added to the
snapshot type/Snapshot()/Restore(), and both `targetReadyAt`/`targetDrainingUntil` get
a defensive `make(...)` in `Restore()` when nil.

### Legacy top-level `Values` fallback for host-header/path-pattern conditions

AWS's `RuleCondition` has both a modern `HostHeaderConfig`/`PathPatternConfig` (list of
values) and a deprecated top-level `Values` field (single value, still accepted on the
wire per `types.go`'s doc comment). The mock only ever read the modern
`*Config.Values.member.N` form. Added a fallback to the legacy
`Conditions.member.N.Values.member.N` form when the modern form is empty — cheap,
additive, and closes a real (if rarely hit by modern SDKs/Terraform) parsing gap.

### RegexValues on rule conditions (2026-07-23)

`RuleCondition.RegexValues` (and the per-field `HostHeaderConditionConfig.RegexValues`
/ `PathPatternConditionConfig.RegexValues` / `HttpHeaderConditionConfig.RegexValues`)
lets host-header/path-pattern/http-header conditions match by regular expression
instead of exact/wildcard `Values`. Verified the wire shape against
`awsAwsquery_serializeDocumentRuleCondition`/`...HostHeaderConditionConfig` etc.: it's
a `RegexValues.member.N` list, sibling to `Values.member.N`, both at the nested
`*Config` level and (per `RuleCondition.RegexValues`) at the top level. Implemented
end-to-end: `Condition.RegexValues []string` added to the backend model; parsed via
`parseRegexValues` (nested `*Config.RegexValues.member.N` first, top-level
`Conditions.member.N.RegexValues.member.N` fallback, mirroring the existing legacy
`Values` fallback); serialized back via `xmlConditionValuesConfig.RegexValues` /
`xmlHTTPHeaderConfig.RegexValues` (both `*xmlStringList`, nil-when-empty, matching the
`AlpnPolicy` convention). `http-request-method`/`source-ip`/`query-string` conditions
don't support `RegexValues` on the real API and the parser never reads it for them.

### AddTrustStoreRevocations invented field + RevocationId wrong type (2026-07-23)

Two related bugs in the trust-store revocation family, both traced by field-diffing
`types.RevocationContent` / `types.TrustStoreRevocation` against the mock:

1. The request parser (`parseTrustStoreRevocations`, now
   `parseTrustStoreRevocationContents`) accepted a **plain, non-S3** form —
   `RevocationContents.member.N` as a bare string — as a complete revocation entry.
   This shape does not exist on the real wire; `types.RevocationContent` is always
   `S3Bucket`/`S3Key`/`S3ObjectVersion`/`RevocationType` (verified against
   `awsAwsquery_serializeDocumentRevocationContent`, which only ever writes those four
   keys). This was a gopherstack invention flagged in a prior pass's gaps list as
   "worth removing in a future cleanup pass" — deleted per the no-invented-fields rule.
2. `RevocationId` was modeled as a `string` — server-generated as `"s3-" +
   uuid.New().String()` for every entry (there being no plain caller-supplied ID left
   once (1) is deleted). Real AWS `RevocationId` is `*int64`, assigned by AWS itself
   when it parses the uploaded CRL/bundle — never client-supplied (verified against
   `types.TrustStoreRevocation.RevocationId` / `types.DescribeTrustStoreRevocation.
   RevocationId`, both `*int64`). A real SDK client unmarshalling this mock's old
   string-shaped `<RevocationId>s3-3fa8...</RevocationId>` into its generated
   `*int64` field would fail to decode. Fixed: `TrustStoreRevocation.RevocationID`
   is now `int64`; `InMemoryBackend.AddTrustStoreRevocations` assigns each new
   revocation an ID from a monotonic `revocationIDCounter` (same pattern as
   `ruleCounter`), under the existing write lock. `RemoveTrustStoreRevocations`'s
   `RevocationIds.member.N` request field is parsed as `int64` too (real wire type
   `[]int64`, verified against `RemoveTrustStoreRevocationsInput`).
   `elbv2SnapshotVersion` bumped 1→2 because this changes the JSON shape of the
   `trustStores` table (see leaks note above).

### Traps for the next auditor

- `probeTargetHTTP`'s "unreachable → treat as healthy" fallback (backend.go) looks
  backwards at first glance but is intentional: this emulator has no real backend
  server to health-check in the general case, so treating connection failures as
  healthy avoids every mock target group getting stuck "unhealthy" forever just
  because nothing is actually listening on the target's host:port. Don't "fix" this
  without re-reading the comment above it.
- `xmlRevocationContent` is now shared by both `AddTrustStoreRevocationsResult` and
  `DescribeTrustStoreRevocationsResult` — they are two *different* real AWS types
  (`TrustStoreRevocation` vs `DescribeTrustStoreRevocation`) that happen to have
  identical fields on the wire. This is intentional reuse, not a shortcut.
- The `RevocationContents.member.N` (S3Bucket/S3Key/RevocationType) request field name
  is correct and matches real AWS `RevocationContent` — don't confuse it with the
  *response*-side `TrustStoreRevocations` field name fixed this pass; they are
  different names for request vs. response despite both being about "revocation
  content".
- Every `errors: ok` HTTP status in `ops` above now means **400**, not "whatever seems
  RESTful" — re-verify against api-2.json (not intuition) before changing any status
  code in `elbv2ErrorCode`.

**2026-08-22 (gopherstack-ifzn) -- RouteMatcher swallowed a body-read failure as a 404,
masking Handler()'s already-typed InternalFailure**: same shape as autoscaling's entry
(see that entry or gopherstack-3a8t for the full survey/rationale). `RouteMatcher` now
falls back to `service.MatchesUserAgentMarker(r.Header, "api/elasticloadbalancingv2")`
(verified against the pinned `elasticloadbalancingv2@v1.58.5/api_client.go:638`
`AddSDKAgentKeyValue` call) only on the `ReadBody` failure branch. Migrated
`ExtractOperation`/`ExtractResource`/`Handler()` off `r.ParseForm()` onto
`httputils.ReadBody`+`url.ParseQuery`, per the docdb/neptune precedent (gopherstack-bahs).
Proof: `TestHandler_OversizedBodySurfacesInternalFailure` in `handler_oversized_body_test.go`
drives a real ELBv2 SDK client through `service.NewRegistry`/`service.NewServiceRouter`,
confirmed failing pre-fix with `UnknownError`; passes now with `InternalFailure`.
`TestHandler_NormalSizedBodyStillRoutes` is the regression guard. Gates: `go build`,
`go vet`, `gofmt -l` (clean), `go test -race ./services/elbv2/...` (pass),
`golangci-lint run ./services/elbv2/...` (0 issues).

## 2026-08-29 -- exhaustive indexed-list/filter-key request-parameter sweep

Every generic indexed-list parse site enumerated against its own operation's
serializer in `elasticloadbalancingv2@v1.58.5` (request-side parameter
reads -- this service's protocol is confirmed `awsAwsquery_*` / Query-XML,
not one of the two CBOR/hand-read exceptions).

**~40 call sites checked by hand, 0 new bugs found.** Generic single-level
lists (25 sites): `parseMembers` across `Certificates`/`ResourceArns`/
`AlpnPolicy`/`RuleArns`/`ListenerArns`/`Names` (checked independently for
`DescribeSSLPolicies`/`DescribeTargetGroups`/`DescribeLoadBalancers`/
`DescribeTrustStores` -- four different `serializeDocument*Names` functions
sharing only the field name `Names`, all confirmed `member`-wrapped)/
`TargetGroupArns`/`LoadBalancerArns`/`SecurityGroups`/`Subnets`
(`CreateLoadBalancer` and `SetSubnets` checked independently, same
serializer)/`RemoveIpamPools`/`TrustStoreArns`, plus `parseTagKeys`,
`parseCertArns`, and `parseRevocationIDs` (already correctly `int64`, per
the prior `RemoveTrustStoreRevocations` fix). Nested lists (~15 more sites):
`parseKVAttrs` (three independent `*Attributes` shapes --
`ListenerAttributes`/`LoadBalancerAttributes`/`TargetGroupAttributes`, each
its own serializer, all identically `Key`/`Value`/`member`), `parseActions`
(`DefaultActions` on `CreateListener`/`ModifyListener`, `Actions` on
`CreateRule`/`ModifyRule` -- same `awsAwsquery_serializeDocumentActions`,
confirmed on both op pairs independently), `parseForwardConfigTargetGroups`
(`ForwardConfig.TargetGroups.member.N.{TargetGroupArn,Weight}`),
`parseSubnetMappings`, `parseTargets` (`Register`/`Deregister`/
`DescribeTargetHealth`, same `TargetDescriptions`), and
`parseTrustStoreRevocationContents` (already correctly rejecting the
invented plain-content shape per the prior fix).

**Missing feature, left alone (not this bug class):** `SubnetMapping.
SourceNatIpv6Prefix` and `TargetDescription.{AvailabilityZone,QuicServerId}`
are real, unparsed request fields (confirmed on the types, not invented);
`DescribeTargetHealth.Include` is never parsed either.

**Not re-walked from scratch this pass** (already fixed/verified against
this identical bug class in prior, cited passes -- see the `CreateListener`/
`CreateRule`/`AddTrustStoreRevocations`/`RemoveTrustStoreRevocations`/
`RegisterTargets` family notes above): the `Conditions`/`RegexValues`/
`QueryStringPairs` chain (`parseConditions`/`parseConditionAt`/
`parseRegexValues`/`parseQueryStringPairs`), and the `Transforms`/
`RewriteConfig` chain (`parseTransforms`/`parseRewriteConfigs`). Spot-read
their outer wrapper calls this pass to confirm they still route through
`Actions.member`/`Conditions.member`/`Transforms.member` as documented
above; did not re-verify every leaf field a second time.

**Coverage: N-of-N for every site read this pass (40 of 40 freshly
checked); the Conditions/Transforms family (documented separately above,
not recounted here) was cross-referenced rather than re-verified.** No code
changes in this service this pass -- the enumeration found nothing to fix,
consistent with how much of this exact bug class this service's PARITY.md
already shows fixed from earlier campaigns.

## 2026-08-29 constraint-parameter sweep (filters/pagination never applied) -- 4 operations fixed

That prior pass audited request-body *field parsing* (Actions/Conditions/Transforms/etc.). This pass
covers a different surface: whether each Describe op's own constraint fields (filters, Marker/PageSize)
are read at all. Measured from each op's own Input struct in the pinned SDK
(`elasticloadbalancingv2@v1.58.5`): 10 ops carry `Names`/`*Arns`/`RevocationIds`/`Marker`/`PageSize`.

- **`DescribeTrustStores`** (`handler_trust_stores.go`): `TrustStoreArns`/`Names` were already correctly
  read and applied by the backend, but `Marker`/`PageSize` were never read at all -- every call returned
  every trust store in one unbounded page, with `describeTrustStoresResult.NextMarker` always empty.
  Fixed via a new generic `applyMarkerPage[T any]` helper (`handler.go`), reused by all three fixes below
  rather than copy-pasting the same marker-scan-then-cut logic a fourth time (avoiding the "no helper
  exists -> repeated bug" pattern the campaign brief flags).
- **`DescribeListenerCertificates`** (`handler_listener_certificates.go`): same gap -- `Marker`/
  `PageSize` never read despite the response struct already carrying an (always-empty) `NextMarker`
  field, which was the tell. Fixed.
- **`DescribeTrustStoreAssociations`** (`handler_trust_stores.go`): same gap, plus the response struct
  didn't even have a `NextMarker` field yet (added; confirmed against `DescribeTrustStoreAssociationsOutput`
  in the pinned SDK). Fixed. Not covered by a dedicated SDK-driven pagination test this pass -- the fix
  is mechanically identical to the two above via the same `applyMarkerPage` helper, and multi-listener
  trust-store-association fixtures are comparatively expensive to set up through the real client; verified
  by code review and the full existing suite passing, not by a new targeted test.
- **`DescribeTrustStoreRevocations`** (`trust_stores.go`/`handler_trust_stores.go`): `RevocationIds`
  (`api_op_DescribeTrustStoreRevocations.go`: "The revocation IDs of the revocation files you want to
  describe") was never read -- every call returned every revocation on the trust store regardless of the
  requested IDs. Fixed, reusing the existing `parseRevocationIDs` helper `RemoveTrustStoreRevocations`
  already had (found by grep before adding a second, duplicate parser of the same shape). Also added
  `Marker`/`PageSize` pagination, previously absent here too.

**Confirmed already correct, not touched**: `DescribeListeners` (`LoadBalancerArn`/`ListenerArns`/
pagination), `DescribeRules` (`ListenerArn`/`RuleArns`/pagination), `DescribeTargetGroups`
(`TargetGroupArns`/`Names`/`LoadBalancerArn`/pagination), and `DescribeLoadBalancers`
(`LoadBalancerArns`/`Names`/pagination) all already read and apply every documented constraint field.
**Restraint**: `DescribeSSLPolicies`'s `LoadBalancerType` filter (doc: "The default lists the SSL
policies for all load balancers") is not applied -- `allSSLPolicies()` is a hardcoded 6-entry static
catalog with no per-load-balancer-type availability modeled at all (a structural gap, not a filter
bug); implementing it would mean fabricating which of the 6 policies is "available" per LB type, which
this backend has no real basis for. Left alone and documented rather than invented.

Gates: `go build ./services/elbv2/...`, `go vet ./...` (repo-wide), `go test ./services/elbv2/...
-race -count=1` (pass), `golangci-lint run ./services/elbv2/...` (0 issues after fixing golines and two
variable-shadow warnings). New tests in `list_filter_params_test.go` drive the real typed SDK client
(`elbv2sdk.Client`) for every case covered.

- **2026-08-30 marker-cursor-over-a-tie-prone-key sweep, 3 real bugs found and fixed.**
  All 8 Marker-paginated Describe* ops go through the shared `applyMarkerPage`/inline
  offset-by-marker helpers in `handler.go`. `DescribeLoadBalancers` (marks by
  `LoadBalancerArn`), `DescribeTargetGroups` (`TargetGroupArn`), `DescribeTrustStores`
  (`TrustStoreArn`) all mark by the `store.Table`'s own key -- structurally unique, safe.
  `DescribeListenerCertificates` marks by `CertificateArn`; `AddListenerCertificates`
  already de-dupes by that field before appending -- safe.
  `DescribeTrustStoreRevocations` marks by `RevocationID`, a monotonically-increasing
  global counter -- safe.

  Two ops broke on a genuine tie: **`DescribeListeners`** sorts by `Port`, and
  **`DescribeRules`** sorts by `Priority` -- both fields are only required unique
  *per-load-balancer*/*per-listener* respectively (`checkDuplicateListenerPort` scopes to
  `b.listenersByLB`; `CreateRule`'s duplicate-priority check scopes to
  `b.rulesByListener`), so an unfiltered call (no `LoadBalancerArn`/`ListenerArn`, listing
  across every listener/rule in the account) routinely produces ties. Both source lists
  come from `b.listeners.All()`/`b.rules.All()` -- a map walk Go re-randomizes on every
  call -- so tied entries could reorder between the call that issued a Marker and the
  call that consumed it, silently dropping the reordered entry from the walk. Fixed by
  adding `ListenerArn`/`RuleArn` (the marker field itself) as the final sort comparison,
  making the order a stable total order regardless of input order. Reproduced first with
  a 30-trial paginated-walk test per op (`handler_describe_listeners_pagination_test.go`,
  `handler_describe_rules_pagination_test.go`) -- both fail reliably (trial 0, every run)
  against unmodified code, pass after the fix.

  A third op had no sort at all: **`DescribeTrustStoreAssociations`** builds its result by
  scanning `b.listeners.All()` for `MutualAuthentication.TrustStoreArn` matches and never
  sorted the resulting `[]string` before `applyMarkerPage` ran. Each `ListenerArn` in the
  result is unique (each listener visited once), but with zero sort the *order* itself was
  a fresh random permutation on every call, so the Marker-based resume could drop
  associations with no tie required at all. Fixed with `sort.Strings`. Reproduced with the
  same 30-trial pattern (`handler_describe_trust_store_associations_pagination_test.go`).

  **Refuting a prior claim**: the "Confirmed already correct, not touched" note above
  (this file, DescribeListeners/DescribeRules/DescribeTargetGroups/DescribeLoadBalancers)
  was about constraint-field filtering (`LoadBalancerArn`/`ListenerArns`/etc. being read
  and applied), which is still true -- but it did not cover cross-listener/cross-rule
  marker-resume correctness on the unfiltered path, which was broken. Existing pagination
  tests for these ops used a single load balancer/listener per test, so ties across
  siblings never arose and the bug went uncaught.

  `DescribeTargetGroups` (sorts by `TargetGroupName`) and `DescribeLoadBalancers` (sorts
  by name) were re-verified, not assumed safe: both names are checked for global
  uniqueness across every target group/load balancer at Create time (`b.targetGroups.All()`
  / `b.loadBalancers.All()` scans in `CreateTargetGroup`/`CreateLoadBalancer`), so neither
  sort key can tie.

**2026-08-30 — value-semantics sweep (gopherstack-uox6), no bug found.**
elbv2's optional-parameter surface is almost entirely ARN/name identifier
lists rather than predicate filters, and every one that is read matches its
SDK doc comment's stated absence-default of "list everything":
`DescribeLoadBalancers.{LoadBalancerArns,Names}` ("Describes the specified
load balancers or all of your load balancers"),
`DescribeTargetGroups.{TargetGroupArns,Names,LoadBalancerArn}` ("By default,
all target groups are described"), `DescribeTrustStores.{TrustStoreArns,Names}`
("Describes all trust stores for the specified account"), and
`DescribeSSLPolicies.Names` (no stated non-empty default; verified against
the sibling that does specify one, `LoadBalancerType`, see below).
`DescribeTargetHealth.Targets` is the one true optional filter with
documented match-narrowing semantics ("targets" absent → health of every
registered target) — `handleDescribeTargetHealth` (`handler_targets.go:97`)
gets this right, including synthesizing `unused`/`Target.NotRegistered` for
a requested-but-unregistered target, matching real AWS.

`DescribeSSLPoliciesInput.LoadBalancerType` ("The default lists the SSL
policies for all load balancers") and `DescribeTargetHealthInput.Include`
are never read at all — this backend's SSL-policy list is static and not
type-gated, and anomaly-detection inclusion isn't modeled. Both are the
wire-key/field-coverage axis already disclosed elsewhere in this campaign,
not this pass's value-semantics axis — recorded, not fixed.

`DescribeListeners`/`DescribeRules`, called with neither the scoping ARN
(`LoadBalancerArn`/`ListenerArn`) nor the ID list, return every
listener/rule in the account rather than the `ValidationError` their doc
comments imply ("You must specify either a load balancer or one or more
listeners" / "...a listener or rules"). That is a missing-rejection gap
(validation-shaped), not a wrong empty-case default — recorded separately,
per this campaign's discrimination between validation and semantics, not
fixed here.

No range/bound/date filters and no name/value filter pairing (hence no
unrecognized-key class) exist anywhere in elbv2's Describe surface.

Gates: `go build ./services/elbv2/...`, `go vet ./...` (repo-wide, clean),
`go test -race -count=1 ./services/elbv2/...` (pass, no tests changed —
0 added, 0 dropped), `golangci-lint run ./services/elbv2/...` (0 issues).

## Handler-collision determinism sweep (2026-08-31, gopherstack-id70)

Same defect and fix as the census in `cmd/reqfielddiff`/`cmd/reqfieldscan`
(ef0eef041, appsync e2643a6dd). This package's `Ip`/`IP` acronym casing
gives it 2 op/handler pairs needing the ambiguous fold, 2 of them
genuine collisions between an exported backend method and the real
unexported handler: `ModifyIpPools`, `SetIpAddressType`.

Verified directly rather than assumed: ran the unpatched tool from
`ef0eef041~1` five times and diffed against the fixed tool at HEAD, for
both `cmd/reqfieldscan` and `cmd/reqfielddiff`. Both were byte-identical
across all 5 old runs and HEAD (51 SDK operations compared) -- the
determinism defect never flipped a finding here, because the resolution
that actually mattered (this package's dispatch-table union) already
carried the correct field set regardless of which fold candidate won.

Verdict: confirmed zero damage, not merely predicted.

## 2026-09-12 (gopherstack-n3zi)

Added `realclient_target_group_and_listener_configuration_test.go`, covering this service's last 16
typed-client-blind ops (DeleteSharedTrustStoreAssociation, DeleteTrustStore,
DescribeAccountLimits, DescribeListenerAttributes, DescribeSSLPolicies,
DescribeTargetGroupAttributes, DescribeTrustStoreAssociations,
GetResourcePolicy, GetTrustStoreCaCertificatesBundle,
GetTrustStoreRevocationContent, ModifyListenerAttributes, ModifyRule,
ModifyTargetGroup, ModifyTargetGroupAttributes, ModifyTrustStore,
SetRulePriorities). **One real bug found and fixed**: `DescribeTrustStores`
silently filtered out an explicitly requested but nonexistent
`TrustStoreArn`/`Name` instead of erroring, the same "silent-omission on an
explicit id list" class this campaign has hit repeatedly elsewhere (ec2
slice 1/2) -- `DescribeTrustStores` declares `TrustStoreNotFoundException`
in its deserializer (elasticloadbalancingv2@v1.58.5), and this package's
own sibling `DescribeTargetGroups` already hard-fails via
`checkAllTGArnsFound`/`checkAllTGNamesFound`, so `DescribeTrustStores` was
the outlier, not the precedent. Added the matching
`checkAllTrustStoreArnsFound`/`checkAllTrustStoreNamesFound` helpers; no
pre-existing test asserted the old silent-empty-result behavior, so none
needed correcting. One test-authoring correction (not a bug): `ModifyRule`'s
response always nests `path-pattern` condition values under
`PathPatternConfig`, never the deprecated top-level `Values` field, even
when the request used the deprecated field -- confirmed correct by
hand-instrumented debug output before writing the final assertion. Gates:
`go build ./...` (whole module), `go vet`, `go test -race -count=1`,
`golangci-lint run --new-from-rev=HEAD` (0 issues) all clean. No persisted
struct fields changed; no version bump.

## 2026-10-03 (gopherstack-taq78 multi-region)

ELBv2 is region-isolated: each non-home region gets a lazily built sibling Handler (own load balancers, target groups, listeners, rules, trust stores, health reconciler; region-correct ARNs and DNS names) via `pkgs/regionpeers`; siblings inherit the EC2 and certificate resolvers. `Handler.BackendFor(region)` lets Auto Scaling and ECS register targets in the target group's ARN region. Same-named resources coexist per region. Snapshots gain an additive `regions` key only when a sibling exists (no version bump; older snapshots restore). `NewHandler` alone stays single-region. Proof: `TestHandler_MultiRegionIsolation`, `TestHandler_MultiRegionPersistence`, `TestRegionIsolation/elbv2`, `TestInitializeServices_ELBv2TargetRegistrationInGroupRegion`. Not bridged to the tagging API (no tagged-resource listing exists).

## 2026-10-05 (reqfielddiff tier-1/2 pass 8)

DescribeSSLPolicies and DescribeAccountLimits honour Marker/PageSize (default 400) and return NextMarker only when truncated (the ops declare no invalid-marker error; a stale marker restarts like the sibling Describe ops). Proof: `TestDescribeSSLPoliciesAndAccountLimits_PageSize`.

### 2026-10-05: PARITY burn-down pass 5 (gopherstack-9x62)

Removed stale open items: ASG and ECS already register and deregister ELBv2 targets (services/autoscaling/elbv2_targets_test.go, services/ecs/elbv2_targets_internal_test.go), and the EC2 and ACM resolvers already raise InvalidSubnet/SubnetNotFound/InvalidSecurityGroup/CertificateNotFound on create (crossservice_test.go). New: SetSecurityGroups and SetSubnets now validate through the resolver, SetSubnets applies IpAddressType, CreateLoadBalancer keeps IpamPools and CustomerOwnedIpv4Pool, CreateTargetGroup keeps TargetControlPort, DescribeLoadBalancers echoes EnforceSecurityGroupInboundRulesOnPrivateLinkTraffic, authenticate actions keep AuthenticationRequestExtraParams, and jwt-validation actions are accepted and echoed. Tests: services/elbv2/dropped_members_sdk_test.go.

## 2026-10-09 (service realism pass)

Load balancer and target group ARNs now carry random 16-hex ids (were a constant), LB ARNs use app/net/gwy by type, listener and rule ARNs derive from the LB/listener ARN, and DNS names use a numeric suffix. Target group names reject underscores; LB names reject the `internal-` prefix. Bare NotFound/Duplicate errors carry AWS messages. Left open: LB state is `active` immediately (no provisioning window); Marker values are not validated.

## 2026-10-11 deep realism pass (IaC flows)

- Wire bug: Matcher `HttpCode` was read/written as `HTTPCode`, so a custom health-check matcher (`200-399`) from a real SDK/CLI/Terraform was dropped and always reported 200. Request key and response element are now `HttpCode` (legacy request spelling still accepted). Test: TestTargetGroupMatcherHttpCodeWire.
- DescribeTargetHealth: instance targets on stopped/terminated EC2 instances report `unused`/`Target.InvalidState`, and every reason carries its Description (works with the existing elbEC2ResolverAdapter.InstanceStateName). Tests: TestTargetHealthFollowsInstanceState.
- CreateLoadBalancer: repeating identical settings returns the existing balancer (documented idempotency), different settings stay DuplicateLoadBalancerName. LB VpcId and AvailabilityZones ZoneName come from the subnets when the EC2 resolver implements SubnetPlacementResolver (needs internal/app/cli.go wiring: `SubnetVPC(id) string` and `SubnetAZ(id) string` on elbEC2ResolverAdapter; same bodies as efsEC2ResolverAdapter).
- Rule conditions: unknown Field, missing values/header name/query pairs, over-long values and path patterns with illegal characters are ValidationError. LB attributes: `.enabled` keys must be true/false, idle_timeout 1-4000, client_keep_alive 60-604800; unknown keys are still accepted.
- Kept lenient: a target group attached to no listener reports healthy instead of unused/Target.NotInUse (many in-repo tests and fixtures register targets without a listener); ALB needs two AZs is not enforced (fixtures and integration tests create both subnets in the default AZ); health-check threshold/timeout defaults stay 3/3/5 (the SDK docs and observed AWS values disagree).

## 2026-10-11 data plane (gopherstack-cefu7.26)

Access: `/_gopherstack/elbv2/<lb-name>/<path>` on the emulator port, or any request whose Host (port ignored) is the LB DNSName or `<name>-<id>.<region>.elb.localhost`. The listener is the one on the Host port or `X-Gopherstack-Listener-Port`, else port 80, else the lowest HTTP then HTTPS listener. Application load balancers only.

Rules run in numeric priority order with the default action last; conditions AND together, values within one OR. host-header and http-header match case-insensitively with `*`/`?` wildcards, path-pattern is case-sensitive, query-string matches decoded key/value, source-ip is the TCP peer, and RegexValues are honoured. Rule transforms (url-rewrite, host-header-rewrite) apply before forwarding. Actions run in Order: fixed-response, redirect (`#{protocol}/#{host}/#{port}/#{path}/#{query}`, HTTP_301/302, port always emitted), forward (weighted groups; weight 0 excluded unless all are 0), authenticate-* and jwt-validation answer 501.

Targets: only healthy targets receive traffic, failing open to every non-draining target when none is healthy (per the ELB docs: a group with only unhealthy targets routes to all of them); round-robin per group; lb_cookie (`AWSALB`) and source_ip stickiness from the group attributes. ip targets proxy to ip:port; instance targets proxy to the docker container IP of a docker-launched instance, else 503; lambda targets invoke the function (resolved at call time) with the ALB event (multi-value shape per `lambda.multi_value_headers.enabled`, base64 for non-text bodies) and map statusCode/headers/multiValueHeaders/body/isBase64Encoded, answering 502 on function errors or malformed responses. Link-local and unspecified targets, and groups with no targets, answer 503. X-Forwarded-For/Proto/Port and X-Amzn-Trace-Id are set; the request Host is passed through unchanged.

Not modelled: least_outstanding_requests and weighted-random routing algorithms, stickiness inside ForwardConfig (the model does not store TargetGroupStickinessConfig), app_cookie stickiness, preserve_host_header toggling, deregistration-delay connection draining of in-flight requests.

Fixed on the way: the HTTP health probe always hit the target group port instead of the registered target's own port when HealthCheckPort is traffic-port, so a target registered on a non-default port was always reported healthy.

## 2026-10-11 reserved ID-pinning tag (gopherstack-cefu7.23)

`CreateLoadBalancer` honours the emulator-only `gopherstack:id` tag to pin the ARN suffix (16 lowercase hex digits). The tag is consumed, never stored or listed; a malformed ID returns `ValidationError`, a reused ID `DuplicateLoadBalancerName`, and `AddTags` rejects the key. See docs/pinned-ids.md.

## 2026-10-29 real listeners (gopherstack-49qct.73)

`--elbv2-listeners=real` (`ELBV2_LISTENERS`, default `routed`; bind address `--elbv2-listener-host`, default 127.0.0.1) binds a local socket per listener.
Requested port >= 1024 and free binds directly; otherwise a port comes from the shared pool (`ctx.PortAlloc`, ephemeral when nil). The mapping is
`InMemoryBackend.ListenerEndpoint(s)` and `GET /_gopherstack/elbv2/_listeners`. Create/Modify (port or protocol change)/Delete listener, DeleteLoadBalancer,
Restore and Close reconcile sockets; policy and certificate changes apply on the next handshake without a rebind.

- ALB HTTP/HTTPS run the existing rule engine and target forwarding. HTTPS terminates TLS with ACM certs (`CertificateKeyPairResolver`; imported and
  emulator-issued certs both hold a private key). SNI: matching certificates among the listener list win (ECDSA before RSA, then latest expiry), no SNI or
  no match uses the default certificate, matches the client cannot use fail the handshake (docs: https-listener-certificates). The default certificate
  always takes part in SNI matching, a leniency over the docs (they require AddListenerCertificates).
- SslPolicy derives min/max version and TLS 1.2 suites from `ssl_policy_catalog.go`; suites Go lacks (ECDHE CBC-SHA384, RSA AES256-SHA256) are dropped;
  TLS 1.3 suites are not configurable in Go. Default policy ELBSecurityPolicy-2016-08.
- X-Forwarded-For honours `routing.http.xff_header_processing.mode` (append/preserve/remove) and `routing.http.xff_client_port.enabled` on the load
  balancer, in routed mode too. HTTPS adds X-Amzn-Tls-Version and X-Amzn-Tls-Cipher-Suite. WebSocket upgrades are tunnelled in both modes.
- NLB TCP, TLS (terminate, then plain or TLS to the target), UDP (120 s flow idle) and TCP_UDP proxy to the forward action's target group. TLS ALPN policy
  is honoured. `proxy_protocol_v2.enabled` prepends a PROXY v2 header (no TLVs) on TCP; not on UDP. NLB listener rules (source-ip) and TLS session resumption are not modelled.

## 2026-11-13

- LB VpcId/AvailabilityZone from the real subnet is wired (`elbEC2ResolverAdapter.SubnetVPC/SubnetAZ`, internal/app/cli.go); the former open item was stale.

## Emulator choices where the vendor is silent

- Target group health-check defaults (3/3/5 healthy/unhealthy/timeout) are kept: the API docs and observed AWS values disagree and the docs give no per-type table.
- Target health: a target group no listener or rule routes to reports unused/Target.NotInUse (API_TargetHealth.html Reason). An ALB whose resolved subnets cover fewer than two Availability Zones is rejected (API_CreateLoadBalancer.html Subnets requires two AZs); the check applies only when an EC2 resolver reports real placement.
- The two-AZ rejection returns `ValidationError` "At least two subnets in two different Availability Zones must be specified": the API reference lists no error for it and the SDK has no matching type, but Terraform users report that exact CreateLoadBalancer message with the `ValidationError` code (discuss.hashicorp.com thread 43860). SetSubnets uses the same code by analogy; no source shows it.
