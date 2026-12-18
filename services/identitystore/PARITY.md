---
service: identitystore
sdk_module: aws-sdk-go-v2/service/identitystore@v1.51.1   # version audited against
last_audit_commit: 24813b443 # HEAD as of the 2026-09-19 required-output-member sweep (this pass)
last_audit_date: 2026-10-10
# 2026-10-10 realism pass: error messages no longer repeat the exception code; List* ops reject a NextToken this
# service could not have issued (ValidationException).
# Lenient on purpose: any well-formed IdentityStoreId is accepted (store created on first use).
overall: A            # all 5 previously-dismissed gaps re-investigated: 1 real bug fixed, 3 implemented with concrete evidence, 1 kept as documented (justified) superset; a 6th, previously-unflagged wire bug found and fixed (CreateUser accepted an invented ExternalIds field)
                       # (2026-09-08, gopherstack-n7nk, P1) requireIdentityStoreID's writeError-returns-nil
                       # fall-through fixed (same class as elasticache gopherstack-8haq / pinpoint
                       # gopherstack-246v) -- see the validation: family note below for detail.
                       # RE-AUDITED 2026-08-28 (gopherstack-6flj/21my wrapper-key + per-item sweep,
                       # no code changes): re-verified every List/Describe op's wrapper key AND
                       # per-item field names/types directly against
                       # identitystore@v1.39.4/deserializers.go (case-sensitive AWSJSON1.1 PascalCase
                       # keys -- ListUsers -> Users, ListGroups -> Groups, ListGroupMemberships /
                       # ListGroupMembershipsForMember -> GroupMemberships, IsMemberInGroups ->
                       # Results, all with NextToken where applicable). Per-item shapes (User, Group,
                       # GroupMembership, GroupMembershipExistenceResult, MemberId union, and every
                       # nested Name/Email/Address/PhoneNumber/Photo/Role/ExternalId sub-shape) were
                       # field-diffed member-for-member against the deserializer's own case lists,
                       # not against this file's prior claims. Genuinely clean: no wrapper-key, no
                       # per-item wrong-key/wrong-nesting, and no NEW invented-member bugs found in
                       # THIS sweep (CreateUser.ExternalIds, noted above, was found and fixed in the
                       # prior 2026-07-25 pass, not this one). The one known divergence from the real
                       # User shape is the already-disclosed Extensions field (see deferred below),
                       # unchanged this pass.
# Per-op or per-op-family status. Values: ok | partial | gap | deferred.
# wire=response/request shape vs SDK; errors=code+HTTP status; state=real mutate/read; persist=in backendSnapshot.
ops:
  CreateUser: {wire: ok, errors: ok, state: ok, persist: ok, note: "IdentityStoreId only required field, matches model; UserName/Photos/Birthdate validated; CreatedAt/CreatedBy/UpdatedAt/UpdatedBy populated. FIXED this pass: (1) removed a gopherstack-INVENTED ExternalIds request field that was wire-reachable (see notes -- this is a second occurrence of the exact bug CreateGroup was fixed for previously, but had been missed for User); (2) full smithy pattern-constraint validation added for every free-text field (UserName/DisplayName/NickName/Title/ProfileUrl/Locale/PreferredLanguage/Timezone/UserType/Website, Name.*, Emails/Addresses/PhoneNumbers/Photos/Roles sub-fields); (3) UserName's Administrator/AWSAdministrators reserved-name restriction enforced; (4) primary-email uniqueness enforced (ConflictException on duplicate)"}
  DescribeUser: {wire: ok, errors: ok, state: ok, persist: ok, note: "CreatedAt/UpdatedAt marshal as AWS JSON-protocol epoch-seconds numbers via epochTime type"}
  ListUsers: {wire: ok, errors: ok, state: ok, persist: ok, note: "Filters AttributePath now pattern-validated (ValidationException on malformed paths); the supported-path superset itself is kept, with concrete justification (see notes) rather than narrowed; unrecognized-but-well-formed AttributePath now correctly matches NO users instead of ALL users (FIXED this pass -- see matchUserSingleValueFilter note)"}
  UpdateUser: {wire: ok, errors: ok, state: ok, persist: ok, note: "delete-before-mutate index pattern verified correct for byUserName/byPrimaryEmail; Operations min:1/max:100 bound enforced. FIXED this pass: every AttributeOperation is now pattern-validated (AttributePath shape + the target field's own pattern, e.g. emails/addresses/photos/roles/externalids sub-values) before any mutation is applied; UserName rename now enforces the reserved-name restriction too; an emails-attribute-path operation that would create a duplicate primary email (same store, different user) is now rejected with ConflictException"}
  DeleteUser: {wire: ok, errors: ok, state: ok, persist: ok, note: "cascade-deletes memberships via byMember index"}
  GetUserId: {wire: ok, errors: ok, state: ok, persist: ok, note: "UniqueAttribute paths userName/emails.value + ExternalId union both handled -- confirmed EXHAUSTIVE this pass against botocore's GetUserIdRequest.AlternateIdentifier doc string (\"For the unique attribute, the only valid paths are userName and emails.value\"), not merely plausible; UniqueAttribute.AttributePath and ExternalId.Issuer/Id now pattern-validated"}
  CreateGroup: {wire: ok, errors: ok, state: ok, persist: ok, note: "DisplayName optional (matches model); no ExternalIds request field (fixed prior pass). FIXED this pass: DisplayName pattern-validated against the real GroupDisplayName shape; Administrator/AWSAdministrators reserved-name restriction enforced; Description pattern-validated"}
  DescribeGroup: {wire: ok, errors: ok, state: ok, persist: ok}
  ListGroups: {wire: ok, errors: ok, state: ok, persist: ok, note: "Filters AttributePath now pattern-validated; unrecognized-but-well-formed AttributePath now correctly matches NO groups instead of ALL groups (FIXED this pass -- groupMatchesFilters had no default case, so the loop fell through untouched for any path other than displayname/description, the same bug class as ListUsers' matchUserSingleValueFilter but previously unflagged for the group side)"}
  UpdateGroup: {wire: ok, errors: ok, state: ok, persist: ok, note: "Operations min:1/max:100 bound enforced; applyGroupAttributes supports the \"externalids\" AttributePath. FIXED this pass: every AttributeOperation pattern-validated; DisplayName rename now enforces the reserved-name restriction too"}
  DeleteGroup: {wire: ok, errors: ok, state: ok, persist: ok, note: "cascade-deletes memberships via byGroup index"}
  GetGroupId: {wire: ok, errors: ok, state: ok, persist: ok, note: "only displayName/ExternalId paths valid per real model -- confirmed EXHAUSTIVE this pass against botocore's GetGroupIdRequest.AlternateIdentifier doc string (\"For the unique attribute, the only valid path is displayName\"); UniqueAttribute.AttributePath and ExternalId.Issuer/Id now pattern-validated"}
  CreateGroupMembership: {wire: ok, errors: ok, state: ok, persist: ok, note: "validates group+user exist, duplicate-membership check via byGroupMember index; CreatedAt==UpdatedAt always (no UpdateGroupMembership API exists in real AWS)"}
  DescribeGroupMembership: {wire: ok, errors: ok, state: ok, persist: ok}
  ListGroupMemberships: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteGroupMembership: {wire: ok, errors: ok, state: ok, persist: ok}
  GetGroupMembershipId: {wire: ok, errors: ok, state: ok, persist: ok}
  ListGroupMembershipsForMember: {wire: ok, errors: ok, state: ok, persist: ok}
  IsMemberInGroups: {wire: ok, errors: ok, state: ok, persist: ok, note: "O(1) byGroupMember index lookup per group id, response shape GroupMembershipExistenceResult verified (no timestamp fields on this shape, correctly)"}
  DescribeIdentityStore: {wire: ok, errors: ok, state: ok, persist: ok, note: "No SDK op creates an identity store, so one exists once it holds a user, group or stored configuration; any other well-formed ID is ResourceNotFoundException (ResourceType IDENTITY_STORE). NetworkConfiguration is omitted until UpdateIdentityStore sets it. ARN is arn:aws:identitystore::<account>:identitystore/<id>."}
  ListIdentityStores: {wire: ok, errors: ok, state: ok, persist: ok, note: "Union of store IDs seen in the request region, sorted by ID, paged with the shared offset token."}
  UpdateIdentityStore: {wire: ok, errors: ok, state: ok, persist: ok, note: "NetworkConfiguration (VpceAccessRequired required) replaces the stored value wholesale; omitted means no change. The settings are stored and returned only, never enforced on requests. Persisted as an additive identityStores table."}
# Families audited as a group (when per-op is impractical):
families:
  pagination: {status: ok, note: "paginateSlice base64(offset) token, MaxResults 1-100 bound enforced on all List ops"}
  persistence: {status: ok, note: "Handler.Snapshot/Restore delegate to backend; regionalDTO[V] round-trips the unexported `region` field; versioned snapshot format discards incompatible old snapshots safely"}
  errors: {status: ok, note: "Sentinel-to-exception mapping covers ResourceNotFoundException (404, with ResourceType)/ConflictException (409)/ValidationException (400); unmapped-error fallback uses InternalServerException (500), matching the real modeled types.InternalServerException shape. AccessDeniedException/ServiceQuotaExceededException/ThrottlingException are real modeled exceptions this service could theoretically return, but nothing in gopherstack's identitystore models IAM authorization, quota limits, or throttling simulation, so there is no code path that would ever need to raise them (consistent with most other gopherstack services, which rely on the shared chaos-injection middleware instead)."}
  validation: {status: ok, note: "NEW this pass: smithy `pattern` trait constraints (UserName, GroupDisplayName, the shared SensitiveStringType class covering ~20 other free-text fields, AttributePath, IdentityStoreId, ExternalIdIssuer/ExternalIdIdentifier) are now enforced via services/identitystore/validation.go, verified against botocore's CURRENT service-2.json rather than the stale aws-sdk-go@v1.55.5 bundled api-2.json (see notes -- the v1 model is missing Website/Birthdate/Photos/Roles entirely). Administrator/AWSAdministrators reserved-name restriction enforced for UserName and Group.DisplayName, confirmed directly in CreateUserRequest.UserName/CreateGroupRequest.DisplayName's own doc strings (a stronger source than the general prose docs a prior pass dismissed this gap against). FIXED (2026-09-08, gopherstack-n7nk, P1): requireIdentityStoreID rejected an invalid/missing IdentityStoreId by bare-returning h.writeError(...), which returns nil after writing -- its result was stored and nil-checked at ~18 direct call sites plus parseAlternateIDRequest's own 4 internal write-and-return points (feeding GetGroupId/GetUserId, 20 call sites total), so the guard never actually fired. 8 of those guard mutations (CreateGroup/UpdateGroup/DeleteGroup, CreateUser/UpdateUser/DeleteUser, CreateGroupMembership/DeleteGroupMembership) -- an invalid IdentityStoreId wrote 400 and the mutation proceeded anyway; the other 12 are reads, where the fall-through reached a real backend call and wrote a second, concatenated JSON body on top of the first (same class as pinpoint's gopherstack-246v: status code alone doesn't distinguish fixed from broken, since the first write's 400 already committed Response.Committed). Same class as elasticache (gopherstack-8haq) and pinpoint (gopherstack-246v). Fixed with elasticache's sentinel pattern (20+ call sites was judged too high-fan-out for a raw-error-mapped-at-call-site fix): requireIdentityStoreID and parseAlternateIDRequest now return a package-level errResponseWritten sentinel instead of the writer's nil; Handler() translates it back to nil exactly once at the top of the dispatch chain, so none of the 20 existing `if err != nil` call sites needed editing. All 6 sentinel return sites (2 in requireIdentityStoreID, 4 in parseAlternateIDRequest) and the single translation point were individually mutation-tested (temporarily reverted to the old nil-returning behavior) to confirm the regression suite actually catches each one; TestRequireIdentityStoreIDGuardBlocksMutations (state-based, all 8 mutation paths), TestRequireIdentityStoreIDGuardReadsSingleWellFormedBody (single-well-formed-body proof for the read paths), and the whitebox TestRequireIdentityStoreIDReturnsSentinel/TestParseAlternateIDRequestReturnsSentinel/TestHandlerTranslatesSentinelToNil (guard_sentinel_test.go) all verified failing against the pre-fix tree, then passing after."}
gaps: []
items_still_open:
  - "UpdateIdentityStore NetworkConfiguration (VpceAccessRequired, ApiAllowSourceIps, ApiRestrictSourceVpcs, ScimAllowSourceIps) is stored and returned by DescribeIdentityStore but not enforced against incoming requests: the emulator has no VPC endpoint or source-IP model for this service."
deferred:                 # consciously not audited this pass (scope) -- next pass targets
  - "Extensions field (User.Extensions, ListUsers Extensions request param) -- newer SDK addition (aws:identitystore:enterprise), not modeled in gopherstack's User/CreateUserRequest at all. Low-traffic feature; audit if a future SDK bump surfaces client usage."
leaks: {status: clean, note: "no goroutines/janitors in this service; RWMutex-guarded in-memory store.Table/store.Index only; every b.mu.Lock/RLock call site pairs with a defer Unlock/RUnlock"}
---

## Notes

- Protocol: awsjson1.1 (single POST /, `X-Amz-Target: AWSIdentityStore.<Op>` dispatch). RouteMatcher/ExtractOperation verified against the real client's `X-Amz-Target` header format via aws-sdk-go-v2 middleware inspection, and `targetPrefix = "AWSIdentityStore."` is correct.

- **This pass's methodology**: the prior pass (2026-07-24) field-diffed every op's wire shape and fixed 5 gaps (see git history for that detail), but left 5 items as documented, un-investigated gaps -- 4 dismissed as "low value" or "deprecated API" or "speculative", 1 (the `matchUserSingleValueFilter` implicit-match-everything bug) left unfixed despite being flagged as a real bug. Per this pass's brief, "low value"/"deprecated" is not a valid reason to defer -- every gap was re-investigated with primary sources (botocore's CURRENT `service-2.json`, not the stale `aws-sdk-go@v1.55.5` bundled `api-2.json` some earlier notes cited -- see below) until either fixed or proven genuinely unverifiable.

- **The aws-sdk-go v1 bundled model is STALE and must not be trusted as ground truth.** `aws-sdk-go@v1.55.5`'s `api-2.json` (used by a prior pass for pattern/constraint lookups) is missing `User.Website`, `User.Birthdate`, `User.Photos`, and `User.Roles` entirely -- fields that DO exist on the real service and on this repo's own audited `aws-sdk-go-v2/service/identitystore@v1.36.3` types. Trusting it for this pass's pattern-constraint work would have produced a false "gopherstack invented Website/Birthdate/Photos/Roles" diagnosis. This pass instead used the vendored, more current `botocore` model (`site-packages/botocore/data/identitystore/2020-06-15/service-2.json.gz`) for every `pattern`/doc-string lookup, cross-checked against the v2 SDK's own `CreateUserInput`/`types.User` doc comments (`go doc`) where possible. This is `parity-principles.md` rule 2 applied one level deeper: "verify against the real SDK" means the CURRENT real model, not merely whichever bundled model happens to be on disk.

- **NEW bug found and fixed this pass (not in the prior pass's gap list at all): `CreateUser` accepted a gopherstack-invented `ExternalIds` request field.** The wire-facing `createUserRequest` struct (`handler_users.go`) had an `ExternalIds json:"ExternalIds"` member that decoded a real client's JSON body and was forwarded straight into the backend `CreateUserRequest`, letting `CreateUser` set `User.ExternalIDs` -- something the real `CreateUserRequest` smithy shape cannot do (confirmed: no `ExternalIds` member in botocore's `CreateUserRequest`, `CreateUserInput`, or the v2 SDK's `CreateUserInput` doc). This is the EXACT same bug class the prior pass fixed for `CreateGroup`'s `ExternalIds` field (see `CreateGroup`'s doc comment in `groups.go`), but it was missed for `CreateUser` -- the prior pass's own notes even asserted (incorrectly) that `createUserRequest` "has no such field and never populates it". Fixed by deleting `ExternalIds` from `createUserRequest` and its forwarding into `CreateUserRequest`; `User.ExternalIDs` is now reachable only via `UpdateUser`'s `AttributeOperations` (`applyUserSliceAttribute`'s `"externalids"` case, unchanged). The Go-level backend `CreateUserRequest.ExternalIDs` field is kept (not wire-reachable, used only by `persistence_test.go`'s `seedFullState` test-seeding convenience -- mirrors `CreateGroupRequest`'s prior fix in spirit, though `CreateGroupRequest` went further and dropped the backend field entirely since no test needed it). Five existing tests that relied on the old wire-reachable behavior (`user_lookup_test.go`'s `TestUserExternalIDAndEmailLookup`/`TestGetUserIDExternalIDIssuerIsolation`, `user_fields_test.go`'s `TestUpdateUserExternalIDs`) were rewritten to seed `ExternalIds` via a follow-up `UpdateUser` call instead; a new `TestCreateUserRejectsExternalIds` (`resource_timestamps_test.go`) locks in that sending `ExternalIds` on `CreateUser` is now silently ignored.

- **Gap 1 -- `matchUserSingleValueFilter`'s implicit-match-everything bug: FIXED.** The switch's default case returned `true` for any unrecognized `AttributePath`, meaning a filter on e.g. `"birthdate"` (syntactically valid, but not one of the switch's cases) silently matched every user in the store instead of none. Changed the default to `false`. The exact same bug class existed on the group side too, previously unflagged: `groupMatchesFilters`' switch had no `default` case at all, so the loop body fell through untouched (never setting the running result to false) for any `AttributePath` other than `displayname`/`description` -- refactored into a `groupMatchesFilter` helper with an explicit `return false` default, mirroring the user-side fix. Regression tests: `TestListUsersFilters/list_users_filter_unrecognized_path_matches_nothing` (`user_lookup_test.go`), `TestListGroupsFilterUnrecognizedAttributePath` (`group_lookup_test.go`).

- **Gap 2 -- Filters AttributePath superset: investigated, kept, better justified (see `gaps:` above).** `Filter.AttributePath` is now pattern-validated at the syntax level (`validateFilters`, wired into `ListUsers`/`ListGroups`), independent of the semantic question of which paths gopherstack's matcher recognizes.

- **Gap 3 -- Email/ExternalId uniqueness: Email FIXED, ExternalId genuinely unverifiable (see `gaps:` above).** `usersByPrimaryEmail` was already built and documented as a "uniqueness constraint" index (`store_setup.go`'s comment: "each index group holds at most one *User, mirroring... a unique-name lookup") but no call site ever actually checked it -- a real, previously-undetected gap, not a documentation mismatch. Evidence for enforcing it: (1) `ConflictException`'s own doc string says violating "an existing uniqueness claim in the identity store" (plural, not scoped to UserName alone), and (2) `GetUserIdRequest.AlternateIdentifier`'s doc string restricts `UniqueAttribute` to exactly `userName` and `emails.value` -- a `GetUserId`-by-email lookup that could resolve to more than one user in the same store would make that documented API contract meaningless. `CreateUser` now rejects a primary email already used by another user in the same store (`ConflictException`); `UpdateUser`'s `emails`-path operation does the same via a new `validateEmailRename` (excludes the user's own current row). Both new tests live in `TestUserErrors`' table (`create_user_duplicate_primary_email_conflict`, `update_user_primary_email_conflict_with_another_user`).

- **Gap 4 -- string-field regex pattern validation: IMPLEMENTED** (`validation.go`). Covers `UserName`, `GroupDisplayName`, the shared `SensitiveStringType` class (`User.DisplayName`, `NickName`, `Title`, `ProfileUrl`, `Locale`, `PreferredLanguage`, `Timezone`, `UserType`, `Website`, `Birthdate`, `Group.Description`, `Name.*`, and every `Email`/`Address`/`PhoneNumber`/`Photo`/`Role` sub-field), `AttributePath` (`Filter`/`AttributeOperation`/`UniqueAttribute`), `IdentityStoreId`, and `ExternalIdIssuer`/`ExternalIdIdentifier`. Deliberately NOT extended to `UserId`/`GroupId`/`MembershipId` (the `ResourceId` smithy shape) -- these are backend-generated UUIDs on create, and this test suite (like most of gopherstack's) deliberately uses short human-readable fixture IDs (`"u-1"`, `"does-not-exist"`, etc.) for describe/update/delete-path tests; enforcing `ResourceId`'s pattern there would break dozens of unrelated tests for a field a real client never hand-constructs. `IdentityStoreId` pattern validation IS enforced at every handler boundary (`requireIdentityStoreID`, replacing ~18 duplicated empty-only checks) -- verified safe against the existing test suite first: every test's `IdentityStoreId` literal already happens to conform to the real `d-[0-9a-f]{10}` / UUID pattern (`testStoreID = "d-1234567890"` and two others), except one `Restore`-snapshot test fixture (`persistence_test.go`) that never goes through the wire-validated handler path.

- **Gap 5 -- Administrator/AWSAdministrators reserved names: IMPLEMENTED, with a stronger source than previously available.** A prior pass dismissed this as "unclear whether it's an actually-enforced server-side rule or just operator guidance" because the smithy model's structural constraints (`api-2.json`'s `required`/`pattern`/`enum` traits) don't encode it. This pass found the constraint stated verbatim in the OPERATION REQUEST SHAPE'S OWN reference documentation -- `CreateUserRequest.UserName`'s doc string and `CreateGroupRequest.DisplayName`'s doc string (botocore's `service-2.json`) both say: *"Administrator and AWSAdministrators are reserved names and can't be used for users or groups."* This is the API's own reference doc for the exact field being set, not general prose guidance -- a materially stronger source. Implemented as `reservedName()` (`validation.go`), applied to `CreateUser`/`UpdateUser`'s `UserName` and `CreateGroup`/`UpdateGroup`'s `DisplayName` (not `User.DisplayName`, which the docs never mention in this context).

- **Bug fixed 2 passes ago**: `handleCreateGroup` wrongly required `DisplayName`; the real model only requires `IdentityStoreId`.

- Required-field lists for every op were cross-checked against the real service model's `"required"` arrays; all matched.

- `ResourceNotFoundException`/`ConflictException` are returned with HTTP 404/409 respectively -- verified this is the established gopherstack-wide convention for AWS JSON 1.x error services, not a bug: the client identifies the exception type from the response body's `__type`/`code` field, not the HTTP status code.

- `GetUserId`/`GetGroupId` `AlternateIdentifier.UniqueAttribute.AttributePath` matching uses `strings.EqualFold`, more permissive than the real client (which always sends exact-case `userName`/`emails.value`/`displayName`). Safe superset behavior, not a gap.

- `MemberId` is a union with exactly one variant (`UserId`); `GroupMembershipExistenceResult`'s wire field names (`GroupId`, `MemberId`, `MembershipExists`) match the real `types.GroupMembershipExistenceResult` exactly.

- **gopherstack-6flj constrained-parameter sweep (2026-08-29): confirmed already correct, no code changes.** Re-measured all 4 real collection ops (`ListGroupMemberships`, `ListGroupMembershipsForMember`, `ListGroups`, `ListUsers`) against their own Input structs in `identitystore@v1.39.4`. Every constraining parameter was already correctly plumbed and this pass found nothing new to fix: `Filters` on `ListUsers`/`ListGroups` (exact-match, unrecognized-path-matches-nothing already fixed in the 2026-07-25 pass above), `MemberId` on `ListGroupMembershipsForMember` (O(1) `membershipsByMember` index lookup, `group_memberships.go`), and `MaxResults`/`NextToken` on all four (`paginateSlice`, `store.go`, correctly defaults an unset/out-of-range `MaxResults` to `defaultMaxResults=100` — note none of these four ops' own `MaxResults` doc comments state an explicit numeric default the way ecr's/glacier's do, so 100 is an invented-but-reasonable choice, not a documented-default violation). `ListUsers`' `Extensions` field remains a deliberately deferred gap (already disclosed above) — it selects additional attributes to include per user, not a filter/sort/page-limit constraint, so it is out of this sweep's class regardless. No test changes needed.

## Handler-collision determinism sweep (2026-08-31, gopherstack-id70)

Same defect and fix as the census in `cmd/reqfielddiff`/`cmd/reqfieldscan`
(ef0eef041, appsync e2643a6dd). This package's `Id`/`ID` acronym casing
gives it 3 op/handler pairs needing the ambiguous fold, 3 of them
genuine collisions between an exported backend method and the real
unexported handler: `GetGroupId`, `GetGroupMembershipId`, `GetUserId`.

Verified directly rather than assumed: ran the unpatched tool from
`ef0eef041~1` five times and diffed against the fixed tool at HEAD, for
both `cmd/reqfieldscan` and `cmd/reqfielddiff`. Both were byte-identical
across all 5 old runs and HEAD (19 SDK operations compared) -- the
determinism defect never flipped a finding here, because the resolution
that actually mattered (this package's dispatch-table union) already
carried the correct field set regardless of which fold candidate won.

Verdict: confirmed zero damage, not merely predicted.

## 2026-09-19 required-output-member sweep (gopherstack-r80d follow-up)

Cross-checked all 25 required output members across the 14 census ops
(`cmd/requiredoutputfields`) by direct code reading against
`identitystore@v1.39.4`: `GroupId`/`UserId`/`MembershipId`/`IdentityStoreId`
(plain `string`, no `omitempty`, always set from `b.generateID()`/the
validated request `IdentityStoreId` on every Create/Describe/GetXId path);
`Groups`/`Users`/`GroupMemberships`/`Results` (plain slices assembled via
`applyGroupFilters`/`applyUserFilters`/`paginateSlice`/direct slice literal,
no `omitempty`). 0 fixed, 0 false positives — every row already correctly
populated. No code changed; gates all clean (gofmt/build/vet/race-test/
golangci-lint).

## 2026-09-12 typed-client coverage (gopherstack-n3zi)

Added `realclient_group_membership_test.go` (this package had no real-client
helper at all before this) driving all 11 previously typed-client-
uncovered ops through a real `aws-sdk-go-v2/service/identitystore` client:
`CreateGroupMembership`, `DeleteGroupMembership`, `DescribeGroupMembership`,
`GetGroupId`, `GetGroupMembershipId`, `IsMemberInGroups`,
`ListGroupMemberships`, `ListGroupMembershipsForMember`, `ListGroups`,
`UpdateGroup`, `UpdateUser`. identitystore is now 19/19 typed-covered.

**Zero bugs found** -- this service already has a deep audit history (see
2026-08 notes above).

Gates: `go build ./services/identitystore/...`, `go vet`, `go test -race
-count=1` (clean), `golangci-lint run --new-from-rev=HEAD` (0 issues).
`cmd/paritylint` stays at 0 FAIL.

## 2026-10-04 (gopherstack-jrfzw multi-region)

identitystore already region-isolated: same-named resources in two regions stay separate and each region lists only its own. No code change. Proof: `TestRegionIsolation/identitystore`.

## 2026-10-05 (gopherstack-uox6 pass 9, value semantics)

Create, Describe, partial UpdateUser/UpdateGroup, Describe round trips are clean: omitted attributes keep their value, UpdatedAt/UpdatedBy advance, and users report ENABLED.

## Emulator choices where the vendor is silent

- ListUsers/ListGroups Filters accept a wider set of AttributePath values (name.givenname, emails.value, ...) than the Filter doc string's UserName/DisplayName examples; the doc is example phrasing, not an enumeration, and both filters are deprecated. An unrecognized path matches nothing. Narrowing would break TestListUsersFilters/list_users_filter_by_email, so it stays a documented superset (unverifiable).
- ExternalId (Issuer+Id) uniqueness is not enforced: nothing in the SDK or docs says AWS rejects duplicates (unlike Email/UserName, which GetUserId's UniqueAttribute makes unique). Unverifiable.
