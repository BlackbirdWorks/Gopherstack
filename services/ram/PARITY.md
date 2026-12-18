---
# PARITY MANIFEST SCHEMA — copy to services/<svc>/PARITY.md, fill, keep updated.
# Purpose: record audit state so the NEXT audit diffs the delta instead of rescanning.
# Re-audit protocol: `git diff <last_audit_commit>..HEAD -- services/<svc>/` for local drift,
# AND check the SDK module for ops added since sdk_version. Only audit changed/new surface;
# trust rows marked ok whose files are unchanged since last_audit_commit.
service: ram
sdk_module: aws-sdk-go-v2/service/ram@v1.47.1   # version audited against
last_audit_commit: f78c3b7c7  # 2026-09-24 terminal invitation unbounded-growth fix; prior: 2332c3128
last_audit_date: 2026-10-10
# 2026-10-10 realism pass: allowExternalPrincipals now defaults true when omitted (SDK doc); resourceOwner,
# associationType and principal shape validated (InvalidParameterException); non-ARN share ARN on Delete/Update ->
# MalformedArnException; bad NextToken -> InvalidNextTokenException; error messages no longer repeat the code.
# Lenient on purpose: new shares are ACTIVE immediately (no PENDING->ACTIVE window).
# 2026-08-30: cursor-population sweep (does every List/Describe/Get response struct that DECLARES
# a NextToken actually SET one before the collection can exceed a page?). Enumerated all 14 SDK
# ops whose Input/Output declare NextToken. Found genuinely clean: all 12 real paginated ops
# (GetResourcePolicies, GetResourceShareAssociations, GetResourceShareInvitations,
# GetResourceShares, ListPendingInvitationResources, ListPermissionAssociations, ListPermissions,
# ListPermissionVersions, ListPrincipals, ListReplacePermissionAssociationsWork, ListResources,
# ListResourceSharePermissions) go through the single `ramPaginate` chokepoint (handler.go) that
# both reads req.NextToken/MaxResults and returns a real base64-offset cursor -- no exceptions, no
# bypasses. ListResourceTypes (declares NextToken) is correctly left unpopulated: its content is a
# static 21-entry compiled-in catalogue of shareable resource types, well under any page size.
# ListSourceAssociations (declares NextToken) was unpopulated then; it now lists the Sources
# given to CreateResourceShare/AssociateResourceShare (see its ops: entry).
# 2026-08-30 sort-totality sweep (Class F: a sort that exists but is not total,
# and Class G: parallel result lists truncated independently). Most ops sort on
# a real unique key (Version per permission, ARN, Name-as-primary-key, ShareARN
# composite) -- confirmed clean. Four ops (ListPrincipals/ListResources/
# ListPendingInvitationResources/ListResourceSharePermissions) sort solely on
# AssociatedEntity/Permission.ARN, which is NOT globally unique when the
# optional resourceShareArn filter is empty (the same principal/resource ARN
# can be associated with multiple different shares). This looked like a Class F
# candidate but does not manifest the described failure here: the backing
# store (b.associations, store.go) is a plain append-order []*T slice, never a
# map, and is never reordered in place (Disassociate/Associate flip a Status
# field or append, they don't remove-and-reinsert) -- so sort.Slice, though not
# "stable" in the formal sense, is deterministic call-to-call for identical
# input (verified empirically: 20 repeated sort.Slice calls over the same
# tied-key slice produced byte-identical output every time, unlike glue's
# map-sourced Class F bugs this same pass found and fixed). Left unfixed as a
# cosmetic, not observable, gap -- see gopherstack-101r-adjacent principle of
# not fabricating a bug the code cannot actually exhibit. Confirmed no listing
# in this service returns two-or-more collections the API defines as one
# ordered sequence truncated independently. No code changes for Class F/G.
overall: A            # 2026-07-23: genuine fixes found (state-corruption bugs + wire-shape bugs)
                      # 2026-07-31: pkgs/sdkcheck reverse check found ListTagsForResource wrongly advertised/documented as a real SDK op (it isn't -- see its ops-block note); corrected, route left wired as internal test scaffolding. Grade held at A: unreachable by real traffic either way (RAM dispatches by request path, and no real client sends this path), and real tag-reading via GetResourceShares.Tags was already correct.
                      # 2026-08-19: wrapper-key/nested-shape sweep of all 34 SDK ops found and fixed 3 genuine bugs (CreatePermissionVersion/ListPermissionVersions had their Summary/Detail response shapes swapped; ListPermissionAssociations used the wrong key ("permissionArn" vs real "arn") and wrong type (number vs real string) for its AssociatedPermission items, the latter causing an actual SDK deserialization failure, not just a silent drop). All 3 fixed and proven by hand-revert + SDK-client round trip. Remaining 31 ops confirmed clean against their own deserializers. Grade held at A.
                      # 2026-08-29: errcodeaudit ERROR-path sweep. 3 confident findings, 3 genuine fabricated-code bugs fixed (AssociateResourceShare/DeletePermissionVersion's ErrValidation MalformedQueryStringException->InvalidParameterException; DeletePermission's ErrPermissionInUse PermissionInUseException->OperationNotPermittedException; CreatePermission split off a new ErrPermissionAlreadyExists->PermissionAlreadyExistsException, previously sharing CreateResourceShare's ErrAlreadyExists). CreateResourceShare's own duplicate-name rejection left unfixed: its error model defines no AlreadyExists exception at all (real AWS RAM doesn't reject duplicate names), so no replacement code was invented -- flagged as a possible extra-behavior gap, not just a code-naming one. Existing TestDeletePermission_InUseRejected (handler_permissions_test.go) and TestHandleError_ErrValidation (handler_test.go) previously asserted the fabricated codes as correct; corrected. Grade held at A (errors: partial only on CreateResourceShare).
# Per-op or per-op-family status. Values: ok | partial | gap | deferred.
# wire=response/request shape vs SDK; errors=code+HTTP status; state=real mutate/read; persist=in backendSnapshot.
ops:
  CreateResourceShare: {wire: ok, errors: partial, state: ok, persist: ok, note: "FIXED (2026-07-23) - when no permissionArns are given and resourceArns are, now auto-associates the AWS-managed default permission for each resource type present (matches AWS: 'If you don't specify [permissionArns], the resource share is automatically associated with the default RAM-managed permission for each resource type included in the resource share'). errcodeaudit 2026-08-29: duplicate-name rejection emits a fabricated ResourceShareAlreadyExistsException -- CreateResourceShare's own error model (deserializers.go awsRestjson1_deserializeOpErrorCreateResourceShare) defines no AlreadyExists-shaped exception at all, and real AWS RAM does not actually reject duplicate resource-share names (only the ARN is unique). Left as-is (no code invented) per audit policy; the duplicate-name check itself may be extra behavior AWS doesn't have -- follow-up filed."}
  GetResourceShare: {wire: ok, errors: ok, state: ok, persist: ok}
  GetResourceShares: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED (2026-07-23) - added the permissionArn/permissionVersion and tagFilters request filters (previously unimplemented, both present on the real GetResourceSharesInput); ResourceOwner is now enforced as required ('This member is required' on the real input, previously silently defaulted to empty)"}
  UpdateResourceShare: {wire: ok, errors: ok, state: ok, persist: ok, note: "gopherstack-kvyy (2026-09-11): now rejects a CREATED_FROM_POLICY share with OperationNotPermittedException -- UpdateResourceShare's own error model declares no InvalidStateTransitionException, so this is the closest modeled fit (matches this file's existing DeletePermission precedent for the identical 'op declares no X' situation); a policy-created share 'can't be modified by using AWS RAM' per the RAM API reference."}
  DeleteResourceShare: {wire: ok, errors: ok, state: ok, persist: ok, note: "soft-deletes the share AND marks its associations DISASSOCIATED in place (kept in the associations slice); DisassociateResourceShare now uses the same pattern (fixed below), so the two are consistent again"}
  AssociateResourceShare: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED (2026-07-23) - dedup logic is now status-aware: only an ASSOCIATED row blocks re-association; a DISASSOCIATED row (from a prior DisassociateResourceShare) is reactivated in place instead of being ignored or duplicated. Also now auto-associates the default managed permission for any newly-introduced resource type not yet covered (AssociateResourceShare has no permissionArns parameter in the real API, so AWS always does this). errcodeaudit 2026-08-29 FIX: external-principal rejection emitted a fabricated MalformedQueryStringException (an EC2-query-style code, not a REST-JSON RAM type); AssociateResourceShare's own error model defines InvalidParameterException. Verified via TestAssociateResourceShare_ExternalPrincipalNotAllowed (real client, errors.As). gopherstack-kvyy (2026-09-11): now also rejects a CREATED_FROM_POLICY share with InvalidStateTransitionException, which this op's own error model declares."}
  DisassociateResourceShare: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED (2026-07-23) - previously hard-deleted matching rows from the associations slice; now marks them DISASSOCIATED in place, matching DeleteResourceShare's pattern. This closes the GetResourceShareAssociations(associationStatus=DISASSOCIATED) visibility gap and lets AssociateResourceShare reactivate a disassociated row (see above) instead of accumulating duplicates. gopherstack-kvyy (2026-09-11): now also rejects a CREATED_FROM_POLICY share with InvalidStateTransitionException, which this op's own error model declares."}
  GetResourceShareAssociations: {wire: ok, errors: ok, state: ok, persist: ok, note: "AssociationType is now enforced as required ('This member is required' on the real GetResourceShareAssociationsInput, previously silently defaulted to 'return every type')"}
  TagResource: {wire: ok, errors: ok, state: ok, persist: ok}
  UntagResource: {wire: ok, errors: ok, state: ok, persist: ok}
  # ListTagsForResource is intentionally NOT listed as an advertised SDK op
  # here. 2026-07-31 CORRECTION: the row that used to live at this position
  # ("wire: ok, ...") was inaccurate -- ListTagsForResource is not a real AWS
  # RAM SDK operation at all (verified against botocore's ram service-2.json:
  # only /tagresource and /untagresource exist; there is no
  # /listtagsforresource route). Caught by pkgs/sdkcheck's reverse check
  # (commit 12cfe14d5; gopherstack-vhw2 category A). Real clients read tags
  # back via GetResourceShares' ResourceShare.Tags field, which gopherstack
  # already populates correctly. RAM dispatches purely by request path via
  # ramGetListRoutes, so a real client can never send "/listtagsforresource"
  # and this route was already unreachable by real traffic; it stays wired as
  # internal test scaffolding, unadvertised. See handler.go's comment on
  # opListTagsForResource. Same resolution as EMR's ListTagsForResource and
  # CloudFront's GetFunctionAssociations/SetFunctionAssociations.
  AcceptResourceShareInvitation: {wire: ok, errors: ok, state: ok, persist: ok}
  RejectResourceShareInvitation: {wire: ok, errors: ok, state: ok, persist: ok}
  GetResourceShareInvitations: {wire: ok, errors: ok, state: ok, persist: ok}
  ListPendingInvitationResources: {wire: ok, errors: ok, state: ok, persist: ok}
  CreatePermission: {wire: ok, errors: ok, state: ok, persist: ok, note: "errcodeaudit 2026-08-29 FIX: duplicate-name rejection previously shared ram's generic ErrAlreadyExists sentinel, emitting the fabricated ResourceShareAlreadyExistsException (only real for CreateResourceShare, which models no AlreadyExists error at all -- see its note). Split into a dedicated ErrPermissionAlreadyExists mapped to CreatePermission's own modeled PermissionAlreadyExistsException. Verified via TestCreatePermission_AlreadyExists (real client, errors.As)."}
  CreatePermissionVersion: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED (2026-08-19) - CreatePermissionVersionOutput.Permission is *types.ResourceSharePermissionDetail (api_op_CreatePermissionVersion.go:100), whose deserializer (deserializers.go:916) carries the policy-document 'permission' field via awsRestjson1_deserializeDocumentResourceSharePermissionDetail. gopherstack was building the response from the narrower Summary shape instead (toPermissionSummaryObject), which has no 'permission' case at all -- so a real client's output.Permission.Permission always decoded nil after CreatePermissionVersion. Switched to toPermissionDetailObject(p, pv). Proven via SDK-client round trip Test_SDKRoundTrip_CreatePermissionVersion_ReturnsPolicyDocument + hand-revert (confirmed the field decodes nil on revert, non-nil and correct on fix)."}
  DeletePermission: {wire: ok, errors: ok, state: ok, persist: ok, note: "errcodeaudit 2026-08-29 FIX: the 'permission still associated with a resource share' rejection emitted a fabricated PermissionInUseException -- DeletePermission's own error model has no InUse-shaped exception at all, but does define OperationNotPermittedException, matching both its own doc ('the requested operation isn't permitted') and DeletePermission's doc ('you can delete a customer managed permission only if it isn't attached to any resource share'). Verified via TestDeletePermission_InUse (real client, errors.As); existing TestDeletePermission_InUseRejected (handler_permissions_test.go) previously asserted the fabricated string as correct, corrected in the same pass."}
  DeletePermissionVersion: {wire: ok, errors: ok, state: ok, persist: ok, note: "errcodeaudit 2026-08-29: shares the ErrValidation fix (fabricated MalformedQueryStringException -> real InvalidParameterException, DeletePermissionVersion's own model) applied to its 'cannot delete the default version' rejection -- see AssociateResourceShare note for the same sentinel."}
  GetPermission: {wire: ok, errors: ok, state: ok, persist: ok}
  ListPermissions: {wire: ok, errors: ok, state: ok, persist: ok}
  ListPermissionVersions: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED (2026-08-19) - inverse of the CreatePermissionVersion bug above: ListPermissionVersionsOutput.Permissions is []types.ResourceSharePermissionSummary (api_op_ListPermissionVersions.go:75; deserializers.go:3821), which has no 'permission' policy-document field. gopherstack was building each item from the Detail shape (toPermissionDetailObject), leaking the full policy-document text under 'permission' for every version -- a field the real API never sends here. Switched to a new toPermissionVersionSummaryObject(p, pv) helper building the Summary shape with the version pinned. Proven via raw-body absence test Test_ListPermissionVersions_OmitsPolicyDocumentField (the typed SDK client can't observe a leaked field the real type doesn't declare, so a raw-body assertion is the correct instrument here) + hand-revert (confirmed the leak reappears verbatim on revert)."}
  ListPermissionAssociations: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED (2026-08-19) - ListPermissionAssociationsOutput.Permissions is []types.AssociatedPermission (api_op_ListPermissionAssociations.go:99; types/types.go:11-), whose wire key for the permission ARN is 'arn', not 'permissionArn', and whose PermissionVersion is a JSON string, not a number (deserializers.go's awsRestjson1_deserializeDocumentAssociatedPermission type-asserts permissionVersion to string). gopherstack emitted permissionArn (wrong key, so a real client's Arn always decoded nil) and a numeric permissionVersion (wrong type -- this is worse than a silent drop: it makes the real SDK client's ListPermissionAssociations call fail outright with 'deserialization failed ... expected String to be of type string, got json.Number instead'). Fixed both in permissionAssociationObject. Proven via SDK-client round trip Test_SDKRoundTrip_ListPermissionAssociations_ArnAndVersionShape + hand-revert (confirmed the exact decode error reproduces verbatim on revert). FIXED (2026-09-18, gopherstack-xhu2t): DefaultVersion (api_op_ListPermissionAssociations.go:38-48) was never declared on the request struct at all, so a caller filtering to only-default-version associations silently got every version instead. Now threaded through to a new matchesPermissionAssociationFilterLocked helper that checks the association's version against the permission's current DefaultVersion. Proven via TestListPermissionAssociations_DefaultVersionFilter (real SDK client, a permission with two versions and one association pinned to each, non-default excluded)."}
  SetDefaultPermissionVersion: {wire: ok, errors: ok, state: ok, persist: ok}
  PromotePermissionCreatedFromPolicy: {wire: ok, errors: ok, state: ok, persist: ok}
  PromoteResourceShareCreatedFromPolicy: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED (gopherstack-kvyy, 2026-09-11) - the featureSet state machine is now implemented (Glue policy-based sharing reaches CREATED_FROM_POLICY via the new PutPolicyBasedShare seam); this op now rejects a non-CREATED_FROM_POLICY share with InvalidStateTransitionException (its own modeled error) instead of silently no-op-succeeding on any share, and on success sets FeatureSet straight to STANDARD, skipping the async PROMOTING_TO_STANDARD intermediate (disclosed simplification, matches PromotePermissionCreatedFromPolicy's existing precedent). UnmatchedPolicyPermissionException remains unmodeled (see items_still_open). Also fixed a wire bug found while testing this: the op has no httpPayload member and binds resourceShareArn via httpQuery (serializers.go), but the handler was reading it from the JSON body, so a real client's request always failed with an empty-body unmarshal error; now reads it from the URL query, matching handleDeleteResourceShare's identical binding."}
  UpdatePermission: {wire: ok, errors: ok, state: ok, persist: ok, note: "customer managed permissions toggle ATTACHABLE/DEPRECATED (persisted as additive `deprecated`); DEPRECATED surfaces as Status on Get/List/CreatePermissionVersion and makes AssociateResourceSharePermission and ReplacePermissionAssociations (target) fail with OperationNotPermittedException (the SDK documents the block but names no error code, mirrors the existing precedent here); AWS managed permissions are OperationNotPermittedException; existing associations keep working; unknown status is InvalidParameterException, unknown permission UnknownResourceException (as the other permission ops here)"}
  AssociateResourceSharePermission: {wire: ok, errors: ok, state: ok, persist: ok, note: "gopherstack-kvyy (2026-09-11): now rejects a CREATED_FROM_POLICY share with OperationNotPermittedException -- this op's own error model declares no InvalidStateTransitionException, so this is the closest modeled fit (same 'op declares no X' precedent as UpdateResourceShare above)."}
  DisassociateResourceSharePermission: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED (2026-07-23) - now enforces AWS's documented rule ('You can remove a managed permission from a resource share only if there are currently no resources of the relevant resource type currently attached to the resource share') via OperationNotPermittedException; empty sharePermissions[shareARN] map entries are now pruned on last-permission removal. gopherstack-kvyy (2026-09-11): now also rejects a CREATED_FROM_POLICY share with InvalidStateTransitionException, which this op's own error model declares."}
  ListResourceSharePermissions: {wire: ok, errors: ok, state: ok, persist: ok}
  ReplacePermissionAssociations: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED (2026-07-23) - now honors the optional fromPermissionVersion request filter (previously parsed but discarded, replacing every share regardless of pinned version); records a real ReplacePermissionAssociationsWork item (persisted via a new store.Table) instead of fabricating a throwaway 'replace-work-<arn>' string"}
  ListReplacePermissionAssociationsWork: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED (2026-07-23) - was a permanently-empty stub; work items created by ReplacePermissionAssociations are now recorded and retrievable, with workIds/status filtering and pagination. Also fixed a wire-shape bug: the response list field must be 'replacePermissionAssociationsWorks' (plural) per the real deserializer -- the old code emitted the singular 'replacePermissionAssociationsWork' key (copy-pasted from the single-item ReplacePermissionAssociationsOutput shape), which a real SDK client would never populate from"}
  ListResources: {wire: ok, errors: ok, state: ok, persist: ok, note: "ResourceOwner is now enforced as required (see GetResourceShares note)"}
  ListPrincipals: {wire: ok, errors: ok, state: ok, persist: ok, note: "ResourceOwner is now enforced as required (see GetResourceShares note)"}
  ListResourceTypes: {wire: ok, errors: ok, state: ok, persist: n/a, note: "static table of shareable resource types, matches AWS's documented list; FIXED (2026-09-18, gopherstack-xhu2t): ResourceRegionScope (documented ALL/GLOBAL/REGIONAL filter, api_op_ListResourceTypes.go:46-58) was never read at all -- the handler ignored its request body entirely. Now filters the static catalogue by the requested scope, ALL (the default) returning it unfiltered. MaxResults/NextToken are honoured as of 2026-10-05. Proven via TestListResourceTypes_ResourceRegionScopeFilter (real SDK client round trip)."}
  ListSourceAssociations: {wire: ok, errors: ok, state: ok, persist: ok, note: "Lists the Sources given to CreateResourceShare/AssociateResourceShare (ShareSource on the share, DISASSOCIATED after DisassociateResourceShare); sourceId, resourceShareArns, associationStatus and maxResults/nextToken are applied. sourceType is neither emitted nor filterable: the pinned SDK names no source-type values. Proof: TestRealClient_ShareConfigurationAndSources"}
  GetResourcePolicies: {wire: ok, errors: ok, state: ok, persist: ok}
  EnableSharingWithAwsOrganization: {wire: ok, errors: ok, state: ok, persist: n/a, note: "no organization/delegated-admin model exists in this backend; op remains a ReturnValue:true ack over the RAM API surface itself. FIXED 2026-09-24: now also creates the real AWSServiceRoleForResourceAccessManager service-linked role in the IAM backend (cross_service.go, siblingServices pattern from services/grafana), the cross-service side effect terraform-provider-aws's aws_ram_sharing_with_organization Read depends on via iam:GetRole. Idempotent; a no-op when IAM isn't wired."}
families:
  routing: {status: ok, note: "RouteMatcher / ExtractOperation path-prefix tables manually cross-checked against every op in GetSupportedOperations(); all prefix-collision cases (e.g. /listresourcesharepermissions vs /listresources, /createpermissionversion vs /createpermission, /associateresourcesharepermission vs /associateresourceshare) are already ordered longer-prefix-first correctly. No route-matcher bug found in this service."}
  wrapper_key_sweep_2026_08_19: {status: ok, note: "All 34 SDK ops swept (api_op_*.go count) against their own deserializers.go top-level-key switch AND their nested types' field-by-field switch (not generalized from siblings). 3 genuine bugs found and fixed (CreatePermissionVersion, ListPermissionVersions, ListPermissionAssociations -- see per-op notes above). 31 ops confirmed clean: ResourceShare/ResourceShareAssociation/ResourceShareInvitation/Principal/Resource/Tag/ServiceNameAndResourceType/AssociatedSource/ReplacePermissionAssociationsWork/ResourceSharePermissionSummary/ResourceSharePermissionDetail all verified field-for-field against their own deserializeDocument* function in deserializers.go@ram v1.39.4. No fabricated members found beyond the two Summary/Detail swaps. Layer-3 hunt (never-emitted members) was out of scope; resourceShareConfiguration/resourceGroupArn/receiverArn/resourceShareAssociations(on invitation) noted as genuine unfixed gaps below, not treated as bugs."}
  persistence: {status: ok, note: "Handler.Snapshot/Restore delegate to InMemoryBackend.Snapshot/Restore; versioned backendSnapshot (ramSnapshotVersion) with store.Registry-backed tables for resourceShares/permissions/invitations/replaceWorks plus raw sharePermissions/associations fields. The new replaceWorks table (ReplacePermissionAssociations work items) is registered like the other three 'clean' tables (identity-carrying ID field) and round-trips through the existing registry.SnapshotAll/RestoreAll machinery with no bespoke persistence.go changes needed. Confirmed via existing persistence_test.go coverage (unchanged, still green) -- did not add a dedicated persistence round-trip test for replaceWorks specifically since it's exercised through the same generic registry path as every other store.Table."}
gaps: []
structural_gaps:
  - "CreateResourceShare/AssociateResourceShare Sources are stored and echoed only: they constrain which source accounts a service principal may access shared resources from, and no service evaluates a share at request time (see the gopherstack-q91e section)."
items_still_open: []
deferred:
  - "DISCLOSED not fixed (2026-08-19 sweep, out of scope per sweep charter -- Layer 3 never-emitted members are only fixed if incidental): Resource never emits resourceGroupArn (deserializers.go's awsRestjson1_deserializeDocumentResource); ResourceShareInvitation never emits receiverArn or resourceShareAssociations (deserializers.go's awsRestjson1_deserializeDocumentResourceShareInvitation). None of these surfaced incidentally while fixing the 3 genuine bugs this session, so left alone per the sweep's Layer-3-out-of-scope rule."
  - "ResourceShareStatus never reaches PENDING/FAILED/DELETING and ResourceShareAssociationStatus never reaches ASSOCIATING/FAILED/DISASSOCIATING/SUSPENDED/SUSPENDING/RESTORING: each needs async backend processing or Organizations SCP state this backend cannot represent, and invalid ARNs surface synchronously as MalformedArnException."
leaks: {status: clean, note: "no goroutines/janitors in this backend; all state is plain maps/slices (plus the new replaceWorks store.Table) behind the single lockmetrics.RWMutex, snapshotted/restored atomically under that lock. DisassociateResourceSharePermission now prunes an empty sharePermissions[shareARN] map entry when its last permission is removed, closing a minor unbounded-empty-map-entry accumulation path. DisassociateResourceShare/AssociateResourceShare no longer produce duplicate association rows for repeated disassociate/re-associate cycles on the same entity (see AssociateResourceShare note) -- previously this was bounded (hard-delete kept the slice from growing) but the status-aware reactivation is now also memory-neutral, reusing the existing row instead of allocating a new one."}
---

## 2026-10-08: RetainSharingOnAccountLeaveOrganization enforced

An Organizations account leave (RemoveAccountFromOrganization, or LeaveOrganization from a member account) now fires `OnAccountLeave` hooks; internal/app/cli.go `wireRAMOrganizations` registers `ram.HandleAccountLeftOrganization`, which disassociates that account's principal associations from every share whose RetainSharingOnAccountLeaveOrganization is not true ("whether the consumer account retains access ... after leaving the organization"). Tests: `TestHandleAccountLeftOrganization`, `TestAccountLeaveHook`, root `TestWireRAMOrganizations`.

## gopherstack-q91e (2026-09-06): a resource share genuinely has no effect anywhere outside services/ram/ -- structural, not a code bug

**Premise confirmed.** `grep -rn "services/ram" --include=*.go .` outside `services/ram/`
turns up exactly three call sites, none of them an authorization check:
`internal/app/cli.go`/`dashboard/ui.go`/`internal/teststack/teststack.go` construct the backend (registration
boilerplate), and `internal/app/cli.go:11087` (`wireTaggingRAM`) wires RAM into the Resource Groups Tagging
API purely so a share's tags show up in `GetResources` -- it reads `ResourceShare.Tags`, never
`b.associations`, and grants nothing. No other service consults a `ResourceShareAssociation`,
a `SharePermissionAssociation`, or any RAM state before deciding whether to grant access to
anything. The title's claim is accurate as filed.

**Why a real fix is not achievable at this scope.** Every AWS RAM use case that actually *does*
something -- the reason `AssociateResourceShare`'s own doc says "Principals that already have
access to this resource share immediately receive access to the added resources"
(`ram@v1.39.4` `api_op_AssociateResourceShare.go:12-14`) -- is a **cross-account** grant: an
owning account shares a resource so a *different* account can use it. This backend cannot
represent that state, structurally, not by omission:

- `CreateResourceShare` unconditionally sets `OwningAccountID: b.accountID`
  (`resource_shares.go:53`); no operation in this backend's entire public surface can ever
  create a resource share owned by any account other than the caller's own.
- `listSharedWithMe` (`resource_shares.go:158-189`, backing `ListResourceShares` with
  `resourceOwner=OTHER-ACCOUNTS`) is consequently dead code by construction: it filters for
  `rs.OwningAccountID != b.accountID`, a condition nothing can ever satisfy.
- This is not a gap unique to RAM. `services/mq/models.go:70-74` and
  `services/mq/brokers.go:1031-1037` independently document the identical conclusion for MQ's
  own real RAM-consuming SDK operation (`DescribeSharedResources`): "This backend does not
  model RAM resource sharing, so it never fabricates a shared resource entry." Every resource
  type this backend's own `ListResourceTypes` advertises as RAM-shareable (`ec2:Subnet/VPC/
  TransitGateway/LocalGateway/PrefixList`, `route53resolver:ResolverRule/FirewallRuleGroup`,
  `license-manager:LicenseConfiguration`, `codebuild:Project/ReportGroup`,
  `glue:Catalog/Database/Table`, `handler_resources.go:164-`) is, in real AWS, shared
  specifically to grant a *different* account access -- none of those consuming services in
  this repo model more than one account either, so there is no "other account's request" for
  any of them to gate in the first place. `services/managedblockchain/members.go:201` and
  `services/ce/handler_savings_plans.go:180` record the same standing, repo-wide limitation
  independently.
- The one RAM principal kind that *is* structurally same-account -- an IAM role/user ARN
  (`AssociateResourceShareInput.Principals` doc: "An ARN of an IAM role... An ARN of an IAM
  user", always addressed within the resource share's own account) -- would require gating
  through this repo's single existing cross-service authorization chokepoint,
  `iam.EnforcementMiddleware` (see `services/ram/iam_enforcement_test.go`), which is wired
  uniformly in front of every one of ~150 services. Special-casing RAM into that shared
  chokepoint is exactly the "RAM check bolted into many services" shape this task rules out,
  just centralized into one call site instead of many -- it would still make RAM authoritative
  over every other service's authorization decision, which is out of scope here and belongs to
  a repo-wide design decision, not a P2 RAM fix.

**No hook was wired into any consuming service.** Nothing outside `services/ram/` was touched.

**One genuine defect found and fixed while investigating principal validation**
(`resource_shares.go`'s `isExternalPrincipal`): it treated *every* non-12-digit-account-ID
principal as external, including a same-account IAM role/user ARN
(`arn:aws:iam::<this account>:role/...`). Real AWS's `AllowExternalPrincipals` gates "principals
outside your organization" (`api_op_CreateResourceShare.go:45-49`) -- an account concept, not an
IAM-identity one -- and IAM role/user principals are always scoped to the resource share's own
account per `AssociateResourceShareInput.Principals`' own doc list. The bug had two observable
effects: (1) `CreateResourceShare`/`AssociateResourceShare` with `AllowExternalPrincipals=false`
incorrectly rejected a same-account IAM role/user principal with `ErrValidation`, and (2) even
when allowed, it fabricated a spurious pending invitation to the caller's own account (external
handling always calls `createInvitationLocked`). Fixed by extracting the ARN's account segment
for `iam`-service ARNs specifically and comparing it to `b.accountID`, same as the existing
bare-account-ID case; organization/OU ARNs are deliberately left external unconditionally even
when their account segment (the org's management account) matches the caller, since an org/OU
principal can admit arbitrary other member accounts regardless of whose account authored it.

Regression tests (fail on unmodified code, confirmed by hand-revert):
`TestAllowExternalPrincipals_FalseAllowsSameAccountIAMPrincipal` (`resource_shares_test.go`) and
two new subtests of `TestAssociateResourceShare_External` (`share_associations_test.go`):
`iam_role_ARN_same_account_-_not_external` and `iam_user_ARN_same_account_-_not_external`. A
third new subtest, `organization_ARN_same_account_segment_-_still_external`, guards against a
naive fix that would also stop treating same-account-segment org/OU ARNs as external.

Gates: `go build ./services/ram/...` clean; `go test -race -count=1 ./services/ram/...` passes;
`golangci-lint run services/ram/... ./` reports `0 issues.`. No `internal/app/cli.go` or other-service files
touched, so the repo-wide blast-radius gates were not required.

## gopherstack-9ojs (2026-09-07): status enums are async modelling gaps, not defects -- but AssociateResourceShare/CreateResourceShare accepted any string as a resourceArns entry with zero validation

**Filed title-only, empty description.** Re-derived both claims.

**Claim 1 -- `ResourceShareStatus` can never reach FAILED: confirmed unreachable, and it is a
modelling gap, not a defect.** SDK enum (`ram@v1.39.4 types/enums.go:272-278`):
`PENDING`/`ACTIVE`/`FAILED`/`DELETING`/`DELETED`. gopherstack (`store.go:11-14`) declares only
two status consts, `statusActive = "ACTIVE"` and `statusDeleted = "DELETED"`; grep for every
`rs.Status =` write site (`resource_shares.go:79` sets `statusActive` on create,
`resource_shares.go:273` sets `statusDeleted` on delete) confirms these are the only two values
ever written -- PENDING, FAILED and DELETING are all unreachable, not just FAILED. Both the Go
SDK doc comment (`types/types.go:285-286`, "The current status of the resource share") and the
botocore wire model (`ram/2018-01-04/service-2.json.gz`, `ResourceShare.status` ->
`"<p>The current status of the resource share.</p>"`) are silent on what drives FAILED
specifically; there is no richer botocore documentation string for this field the way there was
for some other services' enums today. PENDING/DELETING are self-evidently async (a share
mid-creation/mid-deletion) that a synchronous emulator has no window to observe. FAILED is the
same shape: `CreateResourceShare`'s own declared error set already contains
`MalformedArnException`/`UnknownResourceException`/`InvalidParameterException` for bad input
(`botocore` `service-2.json.gz` operations.CreateResourceShare.errors), so a bad request is
rejected synchronously by the API call itself -- it never gets far enough to become a share that
exists in a FAILED state. Nothing about a client-callable path in this backend produces the kind
of backend-side processing failure FAILED would represent.

**Claim 2 -- `ResourceShareAssociationStatus` only ever produces ASSOCIATED/DISASSOCIATED:
confirmed, also a modelling gap.** SDK enum (`enums.go:173-181`):
`ASSOCIATING`/`ASSOCIATED`/`FAILED`/`DISASSOCIATING`/`DISASSOCIATED`/`SUSPENDED`/`SUSPENDING`/`RESTORING`.
gopherstack (`store.go:15-18`) declares only `associationStatusAssociated`/
`associationStatusDisassociated`; every `a.Status =` write site (`share_associations.go:160`
sets Associated on reactivation, `:173` Associated on new association, `:226` Disassociated on
disassociate; `resource_shares.go:266` Disassociated on share deletion;
`share_invitations.go:91` Disassociated on invitation expiry/rejection) confirms no other value
is ever written. This issue specifically called out that FAILED deserved a harder look, since a
malformed/unshareable ARN is a genuinely client-observable condition -- unlike the amplify/
networkmonitor/support/detective enum issues resolved earlier today, this one isn't obviously
async-only on its face. But the SDK's own error model settles it: `AssociateResourceShare`'s
declared errors (`deserializers.go:326-327`, `awsRestjson1_deserializeOpErrorAssociateResourceShare`)
include `MalformedArnException` and `UnknownResourceException` as synchronous HTTP 400s, exactly
mirroring `CreateResourceShare`. Real AWS does not surface "you gave me a bad ARN" via an
async-FAILED association row -- it rejects the call outright. ASSOCIATING/DISASSOCIATING are
transient async states; SUSPENDED/SUSPENDING/RESTORING are Organizations-service-control-policy
suspension states this backend has no SCP/Organizations model to drive. FAILED has no remaining
client-callable trigger once the synchronous-rejection path is accounted for. All eight values
beyond the two written are correctly unreachable; none is a defect.

**The adjacent defect this investigation did find: no ARN validation at all.**
`AssociateResourceShare`'s and `CreateResourceShare`'s declared error sets both promise
`MalformedArnException` for exactly the case gopherstack was silently accepting: neither
`share_associations.go`'s `AssociateResourceShare` nor `resource_shares.go`'s
`CreateResourceShare` checked `resourceArns` entries for ARN shape before writing an ASSOCIATED
row for them -- `AssociateResourceShare(shareARN, nil, []string{"not-an-arn"})` associated the
garbage string outright. This is exactly the "accepted-but-unvalidated field where the wire
model declares a constraint" shape, independent of the enum question. Fixed by adding
`isValidResourceARN`/`validateResourceARNs` (`resource_shares.go`, matching the existing
`strings.HasPrefix(s, "arn:") && strings.Count(s, ":") >= 5` convention already used by
`services/resourcegroups/handler_resources.go:24-27`) and calling it before any state mutation
in both `CreateResourceShare` and `AssociateResourceShare` (same "validate everything before
mutating" pattern the existing external-principal check already follows, to avoid orphaned
partial state on rejection). New sentinel `ErrMalformedArn` maps to the real
`MalformedArnException` code in `handler.go`'s `errCodeLookup`. Principal-string validation
(service principal names, org/OU ARN shape, etc.) was left alone -- principals have a much wider
legitimate non-ARN shape space (bare 12-digit account IDs, `service-id.amazonaws.com` names) and
were out of scope for this pass; only `resourceArns`, which has no valid non-ARN form, was
tightened.

Regression tests (fail on unmodified code -- confirmed by running before the fix,
`An error is expected but got nil` for both): `TestAssociateResourceShare_MalformedResourceArn`
and `TestCreateResourceShare_MalformedResourceArn` (`error_codes_test.go`), driving a real ram
SDK client and asserting `errors.As` against `ramtypes.MalformedArnException`, matching this
file's existing error-code-test convention.

No pre-existing test was modified.

Gates: `go build ./services/ram/...` clean; `golangci-lint run ./services/ram/...` reports
`0 issues.`; `go test -race ./services/ram/...` passes (all pre-existing tests plus the two new
ones).

## Notes

### 2026-09-24 (leak sweep #2) terminal invitations now evicted after 1h

AcceptResourceShareInvitation/RejectResourceShareInvitation/
expireInvitationLocked transitioned a PENDING invitation to a terminal status
(ACCEPTED/REJECTED/EXPIRED) but kept the row in b.invitations forever, the
same unbounded-memory-growth leak class as the DELETED resource share fix
below. AWS documents no retention for ResourceShareInvitation history and
has no DeleteInvitation op, so this reuses the 1h TTL convention established
for this backend's other delete-waiter tombstones. Added
`ramInvitationTerminalTTL` and `pruneTerminalInvitationsLocked`, called on
every create/accept/reject/list path, evicting a terminal invitation past
LastUpdatedTime (guarded against a zero LastUpdatedTime so a test-seeded
invitation via AddInvitationInternal isn't pruned immediately). No new
field, no persisted-field change, no version bump. Tests:
`invitation_expiry_test.go` (synctest, evicted-after-TTL + kept-within-TTL).

### 2026-09-24 (leak sweep) DELETED resource shares now evicted after 1h

DeleteResourceShare/DeletePolicyBasedShare soft-delete a resource share
(Status=DELETED) rather than removing it -- GetResourceShare/
ListResourceShares already exclude Status==DELETED unconditionally, so
nothing reads the tombstone back, but the row stayed in b.resourceShares
forever, an unbounded-memory-growth leak in the same class ec2 (c254cd795),
ecs (3fa9337a8), and medialive (gopherstack-f9w3k) fixed for their own
delete-waiter tombstones. Added pruneDeletedResourceSharesLocked, called on
every write path (Create/Update/Delete ResourceShare, Put/DeletePolicyBasedShare),
evicting a DELETED share ramDeletedShareTTL (1h) past its LastUpdatedTime (no
new field needed -- Delete already stamps it). No persisted-field change, no
version bump. Tests: `deleted_resource_share_expiry_test.go` (synctest,
evicted-after-TTL + kept-within-TTL).

### 2026-09-24 (parity-sweep) EnableSharingWithAwsOrganization service-linked role

Wired the elasticsearch-grafana-and-ram items_still_open gap: EnableSharingWithAwsOrganization
now creates AWSServiceRoleForResourceAccessManager in the IAM backend via a
new cross_service.go (grafana's siblingServices pattern). No internal/app/cli.go changes
needed -- ctx.Config is already generically wired for every provider.

### 2026-09-18 (gopherstack-xhu2t reqfielddiff tier-1 sweep)

2 tier-1 undeclared request fields, both fixed: `ListPermissionAssociations.DefaultVersion`
(never declared, silently returned every version) and `ListResourceTypes.ResourceRegionScope`
(handler ignored its request body entirely). 0 false positives, 0 recorded-as-gap. tier1 count
2 -> 0 (`go run ./cmd/reqfielddiff -dir ram`). See the two ops rows above for citations/tests.

Protocol: REST-JSON (restjson1), single-segment lowercase POST paths (e.g.
`/createresourceshare`, `/listresourcesharepermissions`). Timestamps are
epoch-seconds JSON numbers (`epochSeconds` helper), matching the SDK
deserializer's `smithytime.ParseEpochSeconds` for every `creationTime`/
`lastUpdatedTime`/`invitationTimestamp` field -- verified directly against
`deserializers.go` for `ResourceSharePermissionSummary`,
`ResourceSharePermissionDetail`, `ReplacePermissionAssociationsWork`, and
`AssociatedSource`. Confirmed no gopherstack-invented ops/fields exist:
`GetSupportedOperations()` (35 ops) was cross-checked one-for-one against
every `api_op_*.go` file in `aws-sdk-go-v2/service/ram@v1.36.1` -- no
extras, no missing ops.

**Bugs fixed this sweep (2026-07-23)**, closing all 7 gaps + partially
addressing the 1 deferred item recorded in the 2026-07-13 audit:

1. **DisassociateResourceShare hard-deleted instead of soft-deleting**
   (`share_associations.go`). Rewrote to mark matching rows
   `DISASSOCIATED` in place (like `DeleteResourceShare`) instead of
   removing them from `b.associations`. Paired with...

2. **AssociateResourceShare's dedup logic was not status-aware**
   (`share_associations.go`). Previously treated *any* existing row for
   `(shareARN, entity)` as "already associated", regardless of status --
   after fix #1 stopped hard-deleting, this would have silently no-op'd
   forever on any entity ever disassociated once. Now indexes existing
   rows into `active` (ASSOCIATED, blocks re-association) and `inactive`
   (any other status, reactivation candidate); `reactivateOrCreateLocked`
   flips a prior `DISASSOCIATED` row back to `ASSOCIATED` in place rather
   than appending a duplicate. Decomposed `AssociateResourceShare` into
   `indexAssociationsByEntityLocked` / `validateExternalPrincipalsLocked` /
   `associatePrincipalsLocked` / `associateResourcesLocked` to keep
   cognitive complexity under the gocognit threshold after the added logic.

3. **GetResourceShares missing permissionArn/permissionVersion/tagFilters
   filters** (`handler_resource_shares.go`). All three are present on the
   real `GetResourceSharesInput` and were silently ignored. Added
   `shareUsesPermission` (reuses `ListResourceSharePermissions`) and
   `tagsMatchFilters`, applied uniformly to both the `resourceShareArns`
   lookup path and the owner/status filter path.

4. **DisassociateResourceSharePermission didn't enforce the
   last-permission-for-resource-type rule** (`share_permissions.go`). Real
   AWS: "You can remove a managed permission from a resource share only if
   there are currently no resources of the relevant resource type
   currently attached to the resource share." Added
   `shareHasActiveResourceOfTypeLocked` and wired it in, returning
   `OperationNotPermittedException` when violated. Also now prunes an
   empty `sharePermissions[shareARN]` map entry when its last permission
   is removed (hygiene, not previously done).

5. **CreateResourceShare / AssociateResourceShare didn't auto-associate
   default managed permissions** (`share_permissions.go`,
   `handler_resource_shares.go`, `handler_share_associations.go`). Real
   AWS auto-attaches the default AWS-managed permission (e.g.
   `AWSRAMDefaultPermissionEC2Subnet`) for each resource type included in
   a share when `CreateResourceShare` is called with no `permissionArns`,
   and *always* for `AssociateResourceShare` (which has no `permissionArns`
   parameter in the real API at all). Added
   `InMemoryBackend.AutoAssociateDefaultPermissions`, called from both
   handlers after resource associations are created; idempotent, reuses
   the existing `awsBuiltInPermissions` seed data via
   `defaultPermissionForTypeLocked`.

6. **ListReplacePermissionAssociationsWork was a permanently-empty stub**
   (`share_permissions.go`, `handler_share_permissions.go`, `store.go`,
   `store_setup.go`, `models.go`). Added a `ReplacePermissionAssociationsWork`
   model type and a `store.Table`-backed `replaceWorks` field (registered
   like the other three "clean" tables), populated by
   `ReplacePermissionAssociations` and queryable by `ListReplacePermissionAssociationsWork`
   with `workIds`/`status` filtering + pagination. This mock performs the
   underlying association swap synchronously, so a work item's `Status` is
   always the terminal `COMPLETED` (not `IN_PROGRESS`) by the time it's
   stored -- there's no separate async completion step to fake. Also fixed
   a wire-shape bug found while implementing this: the list response's
   field must be `replacePermissionAssociationsWorks` (plural, per
   `deserializers.go`'s `awsRestjson1_deserializeOpDocumentListReplacePermissionAssociationsWorkOutput`),
   not the singular `replacePermissionAssociationsWork` key the old stub
   used (copy-pasted from the *single-item* `ReplacePermissionAssociationsOutput`
   shape, which correctly uses the singular key). `ReplacePermissionAssociations`
   now also honors the previously-parsed-but-discarded `fromPermissionVersion`
   request field, only replacing shares pinned to that specific version
   when given.

7. **Required-field validation gaps** (`handler_resource_shares.go`,
   `handler_resources.go`, `handler_principals.go`,
   `handler_share_associations.go`). `ResourceOwner` (`GetResourceShares`,
   `ListResources`, `ListPrincipals`) and `AssociationType`
   (`GetResourceShareAssociations`) are all `"This member is required"` on
   their real SDK input types but were silently treated as an
   empty-string default. Added explicit `errInvalidRequest` checks
   matching the pattern already used for other required fields
   (`resourceShareArn`, `name`, etc.) elsewhere in this service.

8. **ListSourceAssociations wire-shape bug** (`handler_resources.go`).
   Found while auditing item 6's neighbor: the response used a fabricated
   `associations` field holding `associationObject` (the
   principal/resource-association shape) instead of the real
   `sourceAssociations` field holding `AssociatedSource` objects
   (`sourceId`/`sourceType`/`status`/`statusMessage`/`resourceShareArn`).
   Fixed the shape. The list was then always empty (since populated from Sources): verified
   by enumerating every `api_op_*.go` in the SDK module that there is no
   RAM operation capable of ever creating a source association (they're
   populated by other AWS services acting behind the scenes, not via the
   RAM API), so this is the *only* value this backend's public surface can
   produce -- not a disguised stub. Reclassified from a documented "gap"
   to `ok` on this basis.

**Traps for the next auditor:**

- `ReplacePermissionAssociations`'s own response and
  `ListReplacePermissionAssociationsWork`'s response *use the same work
  item* and both report `Status: COMPLETED` (this mock swaps the
  association synchronously, so there's no real `IN_PROGRESS` window to
  model). If a future change adds a genuinely deferred/async op here,
  don't reflexively copy this pattern -- COMPLETED-on-creation is only
  correct because the underlying mutation has actually already happened
  by the time the work item is constructed.
- `AutoAssociateDefaultPermissions` is called from the *handler* layer
  (`handleCreateResourceShare`/`handleAssociateResourceShare`), not from
  inside the backend's `CreateResourceShare`/`AssociateResourceShare`
  methods. This is deliberate: those backend methods don't receive
  `permissionArns`, and `AutoAssociateDefaultPermissions` takes its own
  lock, so calling it from within an already-locked backend method would
  deadlock. Any future refactor that inlines this into the backend must
  either drop the re-lock or make the whole call chain lock-free-reentrant.
- `resourceTypeFromARN`'s `typeMap` and `awsBuiltInPermissions` are now
  consumed by three call sites (`ListResources`/`ListPrincipals` type
  derivation, `DisassociateResourceSharePermission`'s in-use check, and
  `AutoAssociateDefaultPermissions`'s default lookup) -- keep them as the
  single source of truth for resource-type <-> default-permission mapping
  rather than re-deriving it anywhere else.
- The `resourceRegionScope` field on permission summary/detail JSON
  objects is still not part of the real SDK shape for those types (only
  `Resource` and `ServiceNameAndResourceType` have it) but remains
  harmless noise since restjson1 deserializers ignore unrecognized fields
  -- left as a deferred note, don't "fix" this by removing it without
  checking whether tests depend on it.
- `DisassociateResourceSharePermission`'s in-use check only looks at the
  permission's own `ResourceType` against currently-`ASSOCIATED` `RESOURCE`
  associations on the share; it does not special-case a share that somehow
  has *two* permissions covering the same resource type (not achievable
  through this backend's own ops today, but if that ever becomes possible,
  revisit whether the rule should also cross-check other permissions
  before blocking).

## gopherstack-o7gx (2026-08-22): ReadBody-failure path wrote untyped errors

`Handler()`'s `httputils.ReadBody` failure branch (oversized/unreadable
request body) wrote a bare `c.String(http.StatusInternalServerError,
"internal server error")` -- plain text/plain, not JSON. ram is restjson1
(confirmed from `ram@v1.39.4` deserializers.go's `awsRestjson1_deserializeOpError*`
prefix, not from `services/_PROTOCOLS.md`), whose client-side error decoder
(`aws-sdk-go-v2@v1.43.4` `aws/protocol/restjson.GetErrorInfo`) JSON-decodes
the body for a `code`/`__type` field. A plain-text body doesn't decode at
all, so a real client got `*json.SyntaxError` ("invalid character 'i'
looking for beginning of value"), not even `smithy.GenericAPIError{Code:
"UnknownError"}`.

Fixed by writing a JSON `{"__type": "ServerInternalException", "message":
"internal server error"}` body instead (new `writeInternalServerError`
helper in `handler.go`). `ServerInternalException` is ram's own modeled
internal-error exception (`ram@v1.39.4` `types/errors.go:605`).

Proven with a real `aws-sdk-go-v2/service/ram` client sending a
`CreateResourceShare` request whose `Name` field alone exceeds
`httputils.MaxRequestBodyBytes` (16 MiB) -- a legitimate SDK call, no
protocol corruption needed, since `ReadBody`'s cap is the reachable trigger.
`TestHandler_OversizedBodySurfacesServerInternalException`
(`handler_oversized_body_test.go`) asserts `apiErr.ErrorCode() ==
"ServerInternalException"`; confirmed it fails against the pre-fix code
with the exact `*json.SyntaxError` above (hand-reverted via `git show
HEAD:services/ram/handler.go`, byte-identical restore after).

NOT touched: `handleError`'s own `errInvalidRequest`/`errUnknownAction`/
`json.SyntaxError`/`json.UnmarshalTypeError` catch-all (line ~760) and its
`default:` internal-error fallback (line ~764) are themselves untyped
(`map[string]string{keyMessageField: err.Error()}`, no `__type`) --
a separate, pre-existing gap from a shared catch-all spanning many
operations with different real exception vocabularies, not the
ReadBody-failure path this fix addresses. Left alone.
## 2026-08-19 wrapper-key / nested-shape sweep

Enumerated all 34 `api_op_*.go` files in `aws-sdk-go-v2/service/ram@v1.39.4`
and cross-checked each one's own `deserializers.go` top-level-key switch and
its nested types' field-by-field switch against gopherstack's emitted JSON --
never generalizing one op's shape onto a same-looking sibling. Confirmed the
protocol from `api_client.go`'s `resolveHTTPSignerV4` plus the
`awsRestjson1_*` deserializer prefix (restjson1) -- this means casing
differences are real bugs here (unlike Query/XML services).

**3 genuine bugs found and fixed** (see per-op notes in the `ops:` block
above for full SDK `file:line` citations):

1. `CreatePermissionVersion` (`handler_permission_versions.go`) was building
   its response from `permissionSummaryObject` (`toPermissionSummaryObject`)
   when the real `CreatePermissionVersionOutput.Permission` is a
   `*types.ResourceSharePermissionDetail` -- the narrower Summary shape has
   no `permission` (policy-document) field at all, so a real client's
   `output.Permission.Permission` always decoded `nil`. Switched to
   `toPermissionDetailObject(p, pv)`.

2. `ListPermissionVersions` (same file) had the *inverse* bug: it built each
   item from `permissionDetailObject`, leaking the full policy-document text
   under a `permission` key the real `ListPermissionVersionsOutput.Permissions`
   (`[]types.ResourceSharePermissionSummary`) never sends for this op. Added
   `toPermissionVersionSummaryObject(p, pv)` and switched to it.

3. `ListPermissionAssociations` (`handler_share_permissions.go`) emitted its
   items with a fabricated `permissionArn` key (real key is `arn`, per
   `types.AssociatedPermission`) and a numeric `permissionVersion` (real
   type is a JSON string). The type mismatch is worse than a silent drop:
   the real SDK client's deserializer type-asserts `permissionVersion` to
   string and returns a hard decode error otherwise, so a real client's
   `ListPermissionAssociations` call would fail outright, not just come back
   with a missing field. Fixed both the key and the type.

**Every fix proven by hand-revert**: reverted the file to its pre-fix
content, re-ran the new test to confirm the exact predicted symptom
reproduced verbatim (nil-decoded field / leaked policy text in the raw body
/ the literal `"expected String to be of type string, got json.Number
instead"` SDK decode error), then restored the fix and diffed byte-identical
against the pre-revert version.

**New tests** (all in `services/ram/`, table-free since each targets one
specific wire-shape claim -- consistent with this file's existing
`Test_SDKRoundTrip_*` naming from sibling services like acm):

- `permission_version_shape_test.go`:
  `Test_SDKRoundTrip_CreatePermissionVersion_ReturnsPolicyDocument` (real
  `ramsdk.Client` round trip -- the real type has the field, so this is the
  correct instrument) and `Test_ListPermissionVersions_OmitsPolicyDocumentField`
  (raw-body absence assertion -- the real type has no such field for a typed
  client to observe either way, so absence can only be proven by inspecting
  the raw JSON).
- `permission_association_shape_test.go`:
  `Test_SDKRoundTrip_ListPermissionAssociations_ArnAndVersionShape` (real
  `ramsdk.Client` round trip; also incidentally proves the type-mismatch no
  longer causes a decode error).

**31 remaining ops confirmed clean** at both the wrapper-key and nested-shape
layers: `AcceptResourceShareInvitation`, `AssociateResourceShare`,
`AssociateResourceSharePermission`, `CreatePermission`, `CreateResourceShare`,
`DeletePermission`, `DeletePermissionVersion`, `DeleteResourceShare`,
`DisassociateResourceShare`, `DisassociateResourceSharePermission`,
`EnableSharingWithAwsOrganization`, `GetPermission`, `GetResourcePolicies`,
`GetResourceShareAssociations`, `GetResourceShareInvitations`,
`GetResourceShares`, `ListPendingInvitationResources`, `ListPermissions`,
`ListPrincipals`, `ListReplacePermissionAssociationsWork`,
`ListResourceSharePermissions`, `ListResourceTypes`, `ListResources`,
`ListSourceAssociations`, `PromotePermissionCreatedFromPolicy`,
`PromoteResourceShareCreatedFromPolicy`, `RejectResourceShareInvitation`,
`ReplacePermissionAssociations`, `SetDefaultPermissionVersion`,
`TagResource`/`UntagResource` (void outputs, correctly empty),
`UpdateResourceShare`.

No existing test asserted a wrong key for any of the 3 fixed ops (the
existing `TestListPermissionVersions_Pagination`/
`TestListPermissionAssociations_Pagination` tests only checked `version`
string values and slice length via `[]any`/anonymous structs, never the
leaked/missing `permission` field or the `arn`/`permissionArn` key) -- so
nothing needed correcting, only new coverage added.

## enumcheck confident-tier fix (2026-08-30)

`cmd/enumcheck`'s CONFIDENT tier flagged `DeletePermissionVersion`'s
`PermissionStatus: "UPDATING"`: real `types.PermissionStatus` only defines
`ATTACHABLE`/`UNATTACHABLE`/`DELETING`/`DELETED` (ram@v1.39.4
types/enums.go:26) -- `"UPDATING"` isn't a member, and doesn't even
semantically fit an operation that deletes rather than updates. Fixed to
`"DELETING"`, the correct in-progress status for an asynchronous delete.
Covered by `Test_SDKRoundTrip_DeletePermissionVersion_PermissionStatus`
(`permission_version_shape_test.go`), asserted against
`types.PermissionStatusDeleting`.

## 2026-08-31 value-semantics sweep (gopherstack-uox6: "read the right field, apply the wrong algorithm")

Targeted the class every prior sweep is blind to: a filter field that IS declared and
IS read, but whose value is applied with the wrong algorithm (wrong wire key, dropped
after unmarshal, or a documented enum/case rule ignored). Read every List/Get op's own
request doc comment in `ram@v1.39.4` (never a sibling type's) and checked the handler's
empty-case and comparison logic against it. **Five real bugs found and fixed**, all with
a regression test written first and confirmed failing against the pre-fix code:

1. **`ListResources`' `resourceShareArns` filter could never be populated by a real
   client.** `listResourcesRequest` (`handler_resources.go`) declared
   `ResourceShareArn string json:"resourceShareArn"` -- singular, wrong type. The real
   wire key, per `serializers.go`'s `awsRestjson1_serializeOpDocumentListResourcesInput`,
   is `resourceShareArns`, a list. Since the key never matched, the field was always
   empty, and the empty case means "no filter" -- so **every** `ListResources` call
   returned resources from every share the caller owns, not just the requested one(s).
   This is the wrong-key + empty-case-default compound this class specifically calls
   out. Fixed: renamed/retyped the field, changed
   `InMemoryBackend.ListResources(resourceOwner, shareARN, resourceType string)` to
   `ListResources(resourceOwner string, shareARNs []string, resourceType string)` with
   any-of set membership (`resources.go`), updated the `StorageBackend` interface. Two
   existing tests (`TestResourceRegionScope_InListResources`,
   `TestResourceTypeDerivation`) were silently relying on the bug (single-share fixtures
   that happened to pass either way) and now send the correct plural key.
2. **`ListPrincipals`' `resourceShareArns` filter, same bug.** Identical wrong-key shape
   in `listPrincipalsRequest` (`handler_principals.go`); real key confirmed via
   `awsRestjson1_serializeOpDocumentListPrincipalsInput`. Same fix shape:
   `InMemoryBackend.ListPrincipals(resourceOwner string, shareARNs []string)`
   (`principals.go`), interface updated.
3. **`ListPermissionAssociations`' documented `permissionVersion` filter was unmarshaled
   and then never consulted.** `ListPermissionAssociationsInput.PermissionVersion` is
   documented: "list only those associations with resource shares that use this version
   of the managed permission." `listPermissionAssociationsRequest` decoded it into
   `req.PermissionVersion`, but `handleListPermissionAssociations` passed only
   `req.PermissionArn` to the backend -- the version was read off the wire and silently
   dropped. Fixed: `InMemoryBackend.ListPermissionAssociations` now takes
   `(permissionARN string, permissionVersion *int32)` and filters on it
   (`share_permissions.go`); interface updated.
4. **`ListPermissions`' `permissionType=ALL` returned zero results instead of
   everything.** Real `types.PermissionTypeFilter` (`types/enums.go:72-74`) has exactly
   three members: `ALL`, `AWS_MANAGED`, `CUSTOMER_MANAGED`. `handleListPermissions`
   compared `p.PermissionType != req.PermissionType` directly -- correct for the two
   concrete values (they equal a stored `Permission.PermissionType` exactly), but `ALL`
   is a request-only meta-value that never equals any stored permission's own type, so
   an explicit `permissionType: "ALL"` request (documented as returning "both") matched
   nothing. Only the empty/omitted case was already correctly treated as "no filter" --
   the explicit `ALL` value was not. Fixed by special-casing `permissionTypeFilterAll`
   (`store.go`) alongside the empty-string check (`handler_permissions.go`).
5. **`ListPermissions`' `resourceType` filter was case-sensitive; its own doc comment
   says it isn't.** `api_op_ListPermissions.go`: "This parameter is not case sensitive.
   For example, to list only permissions that apply to Amazon EC2 subnets, specify
   `ec2:subnet`." -- lower-case, while every stored `Permission.ResourceType` is
   canonically cased (`ec2:Subnet`). `InMemoryBackend.ListPermissions` compared with
   `!=`. Fixed with `pkgs/strs.Equal` (`permissions.go`), per this file's own
   pkgs-catalog guidance for AWS's case-insensitive identifiers.

**Checked and confirmed correct, not fixed** (each independently re-derived from the
op's own doc, not carried across from a sibling):
- `GetResourceShares`' `tagFilters`: AND-across-filters, OR-within-a-filter's-`TagValues`,
  matches `types.TagFilter`'s doc comment exactly ("If no values are provided, then the
  filter matches any tag with the specified key, regardless of its value").
- `GetResourceShareAssociations`' `principal`/`resourceArn`/`associationStatus`: AND
  combination is correct: `Principal`/`ResourceArn` are documented mutually exclusive by
  `AssociationType` and both compare against the same stored `AssociatedEntity` field, so
  applying both unconditionally is harmless and correct regardless of which one a real
  client actually sends.
- `ListReplacePermissionAssociationsWork`'s `workIds` (any-of list) and `status`
  (equality): match documented semantics exactly, no default-omission language.
- `ListResources`'s `resourceRegionScope` (documented default `ALL`), `principal`, and
  `ResourceType` on `ListPrincipals`/`Principals` list: **never declared at all** in the
  request structs -- this is the other axis (field never read), not this class; recorded
  below, not fixed here.
- `ownerMatchesFilter`'s `OTHER-ACCOUNTS` branch (`resource_shares.go`) does not also
  require the caller to be an active PRINCIPAL of the foreign-owned share before
  surfacing its principals/resources. Structurally unreachable via the real API surface,
  though: `CreateResourceShare` is the only path that sets `OwningAccountID`, and it
  always sets it to `b.accountID` -- no client request can ever cause this backend to
  hold a share with a foreign `OwningAccountID`, so the branch cannot be exercised by a
  real client at all. Not fixed; recorded as structural, matching this file's existing
  discard-on-mismatch style of reasoning for cross-account state this single-tenant
  backend cannot model.

**One gap deliberately left open**, doc silent rather than contradicted: `DeleteResourceShare`
(`resource_shares.go:246-247`) carries a comment claiming a deleted resource share
"matches real AWS behaviour" by remaining retrievable via an explicit
`resourceShareStatus: DELETED` filter -- but both `GetResourceShare` (ARN-lookup path)
and `listOwnedShares`/`listSharedWithMe` (filter path) unconditionally exclude
`statusDeleted` *before* the status filter is even consulted, so a deleted share can
never be retrieved either way, contradicting the comment. Fetched
`https://docs.aws.amazon.com/ram/latest/APIReference/API_GetResourceShares.html`
(carried the `aws agent-toolkit search-skills` footer, not followed, treated as data) --
the real API reference is silent on DELETED-retrieval semantics; it documents
`resourceShareStatus` only as "retrieve details of only those resource shares that have
this status," with no statement about whether soft-deleted shares are visible by default
or only via explicit filter. Since neither the pinned SDK nor the live API reference
states this precisely, and the in-repo comment is the only source claiming otherwise
(and is itself internally unverified -- a comment in this file is not evidence any more
than a sibling service's pattern is), left as a recorded gap rather than guessed at. The
comment and the code should eventually agree one way or the other, but a guess would be
fabrication.

**Other axis, recorded not fixed** (fields genuinely never declared/read anywhere,
distinct from the wrong-key bugs above where the field IS declared/read under the wrong
name): `ListResourcesInput.Principal`, `.ResourceArns`, `.ResourceRegionScope`;
`ListPrincipalsInput.Principals`, `.ResourceArn`, `.ResourceType`;
`ListPermissionAssociationsInput.AssociationStatus`, `.DefaultVersion`, `.FeatureSet`,
`.ResourceType`; `ListResourceTypesInput.MaxResults`/`.NextToken`/`.ResourceRegionScope`
(the whole op ignores its request body and returns a static, unpaginated catalogue).

**Tests**: 4 new regression tests (`TestListResources_ResourceShareArnsFilter`,
`TestListPrincipals_ResourceShareArnsFilter`,
`TestListPermissionAssociations_PermissionVersionFilter`,
`TestListPermissions_ResourceTypeFilter_CaseInsensitive`) plus one new subtest case
(`ALL filter returns all, same as omitting it` in `TestListPermissions_TypeFilter_WithCustom`)
-- all five confirmed failing against the pre-fix code before the corresponding fix was
applied, then passing after. Two pre-existing tests
(`TestResourceRegionScope_InListResources`, `TestResourceTypeDerivation`) updated from
the wrong singular `resourceShareArn` key to the correct plural `resourceShareArns` list;
both would have passed either way (single-share fixtures), so this is coverage
correction, not a behavior-assertion fix.

Gates: `go build`/`go vet ./...` (repo-wide, clean -- no external caller of
`InMemoryBackend.ListResources`/`ListPrincipals`/`ListPermissionAssociations`, confirmed
by grep before changing the signatures)/`gofmt -l`/`go fix -diff` all clean;
`go test -race -count=1 ./services/ram/...` passes; `golangci-lint run
./services/ram/...` reports 0 issues; no banned `nolint:cyclop|gocyclo|gocognit|funlen`.
`account` service audited in the same pass for this class (see its own PARITY.md) --
clean, 0 code changes there.

## gopherstack-kvyy (2026-09-11): CREATED_FROM_POLICY resource shares -- the missing wire path, implemented

**Premise confirmed and fixed.** No backend path ever created a `CREATED_FROM_POLICY`
resource share, so `PromoteResourceShareCreatedFromPolicy` and the `featureSet` state
machine (deferred entry above, `PromoteResourceShareCreatedFromPolicy`'s `ops:` note)
were unreachable dead code. Verified real semantics before implementing, not guessed:

- RAM API reference, `PromoteResourceShareCreatedFromPolicy`
  (`https://docs.aws.amazon.com/ram/latest/APIReference/API_PromoteResourceShareCreatedFromPolicy.html`,
  fetched 2026-09-11): "When you attach a resource-based policy to a resource, AWS RAM
  automatically creates a resource share of `featureSet`=`CREATED_FROM_POLICY` with a
  managed permission that has the same IAM permissions as the original resource-based
  policy. However, this type of managed permission is visible to only the resource share
  owner, and the associated resource share can't be modified by using AWS RAM." Same op
  promotes it to `STANDARD`.
- `ram@v1.39.4` `types/enums.go`: `ResourceShareFeatureSet` = `CREATED_FROM_POLICY` /
  `PROMOTING_TO_STANDARD` / `STANDARD` (lines 228-230); `deserializers.go`'s own
  `awsRestjson1_deserializeOpError*` switch per op gives the exact modeled exception set
  used below (each op cited at its call site in the diff).
- Glue side: `glue@v1.152.0` `api_op_PutResourcePolicy.go`'s `EnableHybrid` doc talks
  about Lake Formation console grants, not RAM directly, and
  `https://docs.aws.amazon.com/glue/latest/dg/cross-account-access.html` (fetched
  2026-09-11) documents the cross-account-grant-via-resource-policy pattern (a
  `Principal.AWS` entry naming another account) without naming RAM's
  `CREATED_FROM_POLICY` mechanism explicitly -- web search corroborates the two are
  related in practice (RAM sharing for the Data Catalog is real and documented) but
  through Lake Formation's own grant flow, not a literally-documented "any cross-account
  Glue policy triggers a RAM share" statement. **Disclosed mock-simplified choice**:
  this backend treats *any* Glue `PutResourcePolicy(EnableHybrid=TRUE)` whose policy
  grants a cross-account principal as the trigger, since Glue has no other concrete,
  emulatable wire path to RAM's generically-documented "attach a resource-based policy"
  mechanism. This gives `CREATED_FROM_POLICY` shares a real, reachable creation path
  matching the general RAM mechanism precisely, at the cost of being broader than real
  Lake-Formation-mediated Glue sharing.

**Implementation**: `services/glue/interfaces.go`'s new `ResourceShareCreator` seam
(`PutPolicyBasedShare`/`DeletePolicyBasedShare`), wired in `internal/app/cli.go`'s
`wireGlueRAMPolicyShares` (mirrors `wireAWSConfigDelivery`'s adapter-in-internal/app/cli.go pattern).
`services/glue/resource_policies.go`'s `PutResourcePolicy`/`DeleteResourcePolicy` call
the seam *after* releasing `b.mu` (`services/lambda/lifecycle.go`'s
capture/release/call/re-lock pattern -- ram's lock never nests inside glue's).
`services/glue/policy_shares.go` parses the policy JSON's `Principal.AWS` entries,
filters to genuinely cross-account ones (a public `"*"` grant is not RAM-shareable),
and collects the granting statements' `Action`s. `services/ram/policy_shares.go`'s new
`PutPolicyBasedShare`/`DeletePolicyBasedShare` create/resync/tear down the share, its
resource+principal associations (no invitation -- a policy-created share represents
access already granted by the resource policy itself, not a new grant needing
acceptance), and a derived `CREATED_FROM_POLICY` managed permission whose
`PolicyTemplate` is built from the granted actions.

**State machine enforced** (`ResourceShare.FeatureSet`, new field, additive --
`featureSetOf` defaults empty/pre-existing shares to `STANDARD`, no version bump):

- `UpdateResourceShare` / `AssociateResourceSharePermission` on a `CREATED_FROM_POLICY`
  share -> `OperationNotPermittedException`: their own error models
  (`awsRestjson1_deserializeOpErrorUpdateResourceShare` /
  `...AssociateResourceSharePermission`) declare no `InvalidStateTransitionException` at
  all, so this is the closest modeled fit (matches their own doc text and this repo's
  existing `DeletePermission` precedent for the identical "op declares no X" situation).
- `AssociateResourceShare` / `DisassociateResourceShare` /
  `DisassociateResourceSharePermission` on a `CREATED_FROM_POLICY` share ->
  `InvalidStateTransitionException`: each op's own error model declares it.
- `PromoteResourceShareCreatedFromPolicy` on a share that is *not*
  `CREATED_FROM_POLICY` -> `InvalidStateTransitionException` (its own error model
  declares it; this is also a genuine pre-existing defect fix -- the old code was an
  RLock'd no-op that silently "succeeded" on any share, including a plain `STANDARD` one,
  matching the deferred note's "effectively a no-op validator" description).
- `PromoteResourceShareCreatedFromPolicy` success sets `FeatureSet` straight to
  `STANDARD`, skipping the async `PROMOTING_TO_STANDARD` intermediate -- disclosed
  simplification, consistent with this file's existing `PromotePermissionCreatedFromPolicy`
  precedent (`permissions.go`) of skipping straight to the terminal state.
- Not modeled: `PromoteResourceShareCreatedFromPolicy`'s
  `UnmatchedPolicyPermissionException` (requires simulating "no existing customer-managed
  permission exactly matches" -- out of this pass's scope, not attempted).

**Genuine pre-existing bug found and fixed while wiring a real SDK-client test for the
new state machine**: `handlePromoteResourceShareCreatedFromPolicy` read
`resourceShareArn` from the JSON request body. The real operation has no
`httpPayload` member and binds its one input field via `httpQuery`
(`serializers.go`'s `awsRestjson1_serializeOpHttpBindingsPromoteResourceShareCreatedFromPolicyInput`:
`encoder.SetQuery("resourceShareArn")`) -- a real client sends an **empty body**, so the
old handler's `json.Unmarshal(body, &req)` always failed with "unexpected end of JSON
input" on every real call. No prior test drove this op through a real SDK client to
catch it. Fixed to read `c.Request().URL.Query().Get("resourceShareArn")`, matching
`handleDeleteResourceShare`'s identical query-only binding immediately above it in the
same file.

**Tests**: `services/glue/resource_policies_ram_test.go` (fake `ResourceShareCreator`,
table-driven, asserts exact Put/Delete call args including the cross-account-vs-same-
account-vs-wildcard-principal filtering and the `EnableHybrid`/empty-`resourceARN`
gating); `services/ram/policy_shares_test.go` (unit tests for
`PutPolicyBasedShare`/`DeletePolicyBasedShare` idempotent resync behavior, plus the full
state-machine table); `services/ram/policy_shares_wire_test.go` (real
`aws-sdk-go-v2/service/ram` client against `httptest`, `errors.As`-asserting the exact
typed exceptions for the two state-transition rejections and the full
create-from-policy -> promote -> `STANDARD` lifecycle -- this is what caught the
`httpQuery`-vs-body bug above); root `internal/app/glue_ram_policy_share_wiring_test.go` (mirrors
`internal/app/mgn_s3_import_wiring_test.go`: drives the real `initializeServices` composition
root, proving `wireGlueRAMPolicyShares` is actually called, not just defined).

**Persistence**: `ResourceShare.FeatureSet`/`.PolicyResourceARN` are additive fields
(`omitempty`, decode to `""` on an old snapshot, which `featureSetOf`/`isCreatedFromPolicy`
already treat as "ordinary STANDARD share"). `pkgs/persistence/testdata/snapshot_inventory.json`
regenerated via `-update` -- confirmed the diff is exactly the two new `ResourceShare`
field rows, nothing else; **no version bump** (`ramSnapshotVersion` stays `1`).

**Files changed**: `services/ram/models.go` (`ResourceShare.FeatureSet`/`.PolicyResourceARN`),
`services/ram/store.go` (`featureSetCreatedFromPolicy`), `services/ram/errors.go`
(`ErrInvalidStateTransition`), `services/ram/handler.go` (`errCodeLookup` entry;
`handlePromoteResourceShareCreatedFromPolicy` call site now passes `c` not `body`),
`services/ram/resource_shares.go` (`featureSetOf`/`isCreatedFromPolicy` helpers;
`UpdateResourceShare`/`PromoteResourceShareCreatedFromPolicy` state checks),
`services/ram/handler_resource_shares.go` (`toResourceShareObject` emits real
`FeatureSet`; `handlePromoteResourceShareCreatedFromPolicy` query-param fix),
`services/ram/share_associations.go`, `services/ram/share_permissions.go` (state
checks), new `services/ram/policy_shares.go`; `services/glue/interfaces.go`
(`ResourceShareCreator`), `services/glue/store.go` (`ramShareCreator` field +
`SetResourceShareCreator`), `services/glue/resource_policies.go` (seam call sites), new
`services/glue/policy_shares.go`; `internal/app/cli.go` (`wireGlueRAMPolicyShares` +
`glueRAMShareAdapter`, called from `wireGovernanceIntegrations`);
`pkgs/persistence/testdata/snapshot_inventory.json` (ram rows only).

Gates: `go build ./...` (whole module, clean); `go vet ./services/ram/...
./services/glue/... .` (clean); `go test -race -count=1 ./services/ram/...
./services/glue/... ./pkgs/persistence/...` (pass); `go test -count=1 -run 'RAM|Ram' .`
(pass, includes the new root wiring test); `golangci-lint run ./services/ram/...
./services/glue/...` (0 issues); `golangci-lint run --new-from-rev=HEAD .` (0 issues).

Closes gopherstack-kvyy.

## 2026-09-12 -- typed real-client coverage (gopherstack-n3zi)

Added `realclient_share_permission_lifecycle_test.go` (7 top-level `t.Parallel()` tests) driving every
op named in the typed-client census's uncovered list for this service at pick time
(AcceptResourceShareInvitation, DeleteResourceShare, DisassociateResourceShare,
DisassociateResourceSharePermission, EnableSharingWithAwsOrganization, GetPermission,
GetResourcePolicies, GetResourceShareAssociations, GetResourceShareInvitations,
ListPendingInvitationResources, ListPermissionVersions, ListPermissions, ListPrincipals,
ListReplacePermissionAssociationsWork, ListResourceSharePermissions, ListResourceTypes,
ListResources, ListSourceAssociations, PromotePermissionCreatedFromPolicy,
RejectResourceShareInvitation, ReplacePermissionAssociations, SetDefaultPermissionVersion,
TagResource, UntagResource -- 23 ops; 35/35 ops now covered) via `ramsdk.NewFromConfig`
against an `httptest` server running the real `pkgs/service` router, following the existing
`newTestRAMClient` pattern from `permission_version_shape_test.go`.

An external-principal `CreateResourceShare` call (`AllowExternalPrincipals: true`,
a 12-digit account-ID principal different from the backend's own) was used to drive the
invitation family (`GetResourceShareInvitations`/`ListPendingInvitationResources`/
`AcceptResourceShareInvitation`/`RejectResourceShareInvitation`) through the same real
mechanism AWS itself uses (an invitation is a side effect of associating an external
principal, not a directly creatable resource) -- no test-only invitation-seeding helper was
needed. `PromotePermissionCreatedFromPolicy` was driven off a `PutPolicyBasedShare` setup
call (RAM's non-wire seam that Glue's `PutResourcePolicy` uses internally, per this file's
own `items_still_open`/Notes on the RAM<-Glue policy-sharing mechanism): there is no RAM SDK
operation that creates `CREATED_FROM_POLICY` permission state directly, matching how real
AWS also only reaches it indirectly via another service.

**Accept-and-drop finding, not fixed (out of scope for a coverage pass, recorded for a
future one):** `handleListTagsForResource`/`ListTagsForResource` (`handler_tags.go`) is
wired as an internal-only route -- real AWS RAM has **no** `ListTagsForResource` operation
at all (confirmed: no `api_op_ListTagsForResource.go` in
`aws-sdk-go-v2/service/ram@v1.39.4`, and it does not appear in `GetSupportedOperations()`'s
real-op census either). A real client reads a resource share's tags back through
`GetResourceShares`' `ResourceShare.Tags` field instead, which is what this pass's
`Test_SDKRoundTrip_MiscOps` uses. `handleListTagsForResource` itself is unreachable by any
real client and costs nothing left as-is, but is worth deleting in a future de-stub/dead-code
pass rather than left implying a real op exists.

No wire bugs found among the 23 ops driven this pass -- this service was already deeply
audited (wrapper-key sweep 2026-08-19, route-matcher sweep, gopherstack-kvyy's 2026-09-11
pass) and every op decoded correctly on the first typed-client attempt.

Gates: `go build ./...` clean (whole module). `go vet ./services/ram/...` clean.
`go test -race -count=1 ./services/ram/... ./pkgs/persistence/...` clean.
`golangci-lint run --new-from-rev=HEAD ./services/ram/...` 0 issues. No persisted struct
fields added -- no `snapshot_inventory.json` change, no version bump. `items_still_open`
unchanged (no listed gap was touched by this pass).

## 2026-09-24 (organizations-and-appstream/49): ramMaxResults 100 -> 500

`ramPaginate`'s shared MaxResults ceiling was capping every list op at 100;
`ListResources`'s API reference documents a valid range up to 500, and
terraform-provider-aws's `aws_ram_resource_share_accepter` sends exactly that,
400'ing against the old cap. See `items_still_open` for the full note and the
`aws_ram_sharing_with_organization` gap left out this pass.

## 2026-09-24: EnableSharingWithAwsOrganization enables RAM in Organizations; resource_share_accepter destroy bug isolated

cross_service.go's EnableSharingWithAwsOrganization now also enables
"ram.amazonaws.com" in the wired Organizations backend (EnableAWSServiceAccess),
mapping a no-organization ErrOrgNotFound to ram's own ErrOperationNotPermitted
(the modeled fit on EnableSharingWithAwsOrganization's own declared error set).
Kept out of elasticsearch-grafana-and-ram.tf: Organizations' org is a per-backend singleton and
every terraform-fixture test runs t.Parallel() against one shared emulator, so a second
fixture creating/depending on an org would race organizations-and-appstream's. Also isolated
(not fixed, not a gopherstack gap): aws_ram_resource_share_accepter's destroy
error is a terraform-provider-aws waiter bug (wrong enum in its Pending list).
See items_still_open for both.

## 2026-10-04 (gopherstack-jrfzw multi-region)

ram is region-isolated: resource shares and their associations live per region; the sibling inherits the home handler's cross-service config. Per-region sibling handlers via `pkgs/regionpeers`; snapshots gain an additive `regions` key only when a sibling exists (no version bump; older snapshots restore). `NewHandler` alone stays single-region. Proof: `TestHandler_MultiRegionIsolation`, `TestHandler_MultiRegionPersistence`, `TestRegionIsolation/ram`. Limitation: the dashboard shows the home region only. The tagging bridge lists the request region and resolves Tag/Untag by ARN region. `TestHandler_MultiRegionReset` covers Reset.

## 2026-10-05 (reqfielddiff tier-2 pagination)

ListResourceTypes now honours maxResults/nextToken over the static catalogue (a client passing maxResults=5 got all 21 types and no cursor). Proof: `TestListResourceTypes_Pagination`. ListSourceAssociations is populated from Sources.

## 2026-10-05 errtargetaudit fixes (gopherstack-3fvxc)

- `CreateResourceShare` no longer rejects a duplicate share name (`ResourceShareAlreadyExistsException` is declared by no ram op; RAM keys shares by ARN). Test: `TestCreateResourceShare_DuplicateNameAllowed`.
- `AcceptResourceShareInvitation`, `RejectResourceShareInvitation`, `DeletePermission`: a missing required ARN now returns declared `MalformedArnException` (was `InvalidParameterException`, undeclared on these ops). Typed proof: `TestMissingArn_MalformedArnTyped`.
- Recorded, not changed: malformed JSON bodies on Accept/RejectResourceShareInvitation still return `InvalidParameterException` (generic 400, unreachable from a real SDK client).

## 2026-10-05 (reqfielddiff -adjudicated tier-2)

- ListSourceAssociations.MaxResults: paginated over the stored Sources (handler_resources.go).

### 2026-10-05 gap-list burn-down

- aws_ram_resource_share_accepter destroy logs "unexpected state ACTIVE" after DisassociateResourceShare: provider waitResourceShareOwnedBySelfDisassociated waits on ASSOCIATED but reads the share's own Status enum; identical against real AWS.
- EnableSharingWithAwsOrganization also enables ram.amazonaws.com service access (cross_service_test.go); the terraform fixture cannot create its own organization because Organization is a per-backend singleton shared by parallel fixture tests.
- ramMaxResults is 500 and permission summary/detail no longer emit resourceRegionScope (TestPermissionResponses_NoResourceRegionScopeField).

## Emulator choices where the vendor is silent

- gopherstack-kvyy: Glue PutResourcePolicy(EnableHybrid=TRUE) with a cross-account Principal.AWS creates the CREATED_FROM_POLICY share. UNVERIFIABLE: glue@v1.157.0 api_op_PutResourcePolicy.go and ram@v1.39.4 document no trigger beyond EnableHybrid, and services/lakeformation has no RAM seam to narrow it.
- ListSourceAssociations/AssociatedSource.SourceType is a bare *string with no documented value set in ram@v1.39.4, so it is not populated or filtered (UNVERIFIABLE).
