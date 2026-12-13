---
# PARITY MANIFEST SCHEMA — copy to services/<svc>/PARITY.md, fill, keep updated.
# Purpose: record audit state so the NEXT audit diffs the delta instead of rescanning.
# Re-audit protocol: `git diff <last_audit_commit>..HEAD -- services/<svc>/` for local drift,
# AND check the SDK module for ops added since sdk_version. Only audit changed/new surface;
# trust rows marked ok whose files are unchanged since last_audit_commit.
service: account
sdk_module: aws-sdk-go-v2/service/account@v1.43.0   # (now a real go.mod/go.sum
  # dependency, added this pass via `go get` -- prior passes only fetched it
  # read-only into GOMODCACHE. Also added services/account/sdk_completeness_test.go,
  # which was entirely missing before this pass -- this service had zero
  # SDK-completeness coverage and no test/integration/account_test.go, unlike
  # every other service in the repo.)
last_audit_commit: 4cfa01673
last_audit_date: 2026-10-10
overall: A            # sdk_completeness_test.go added and green (16/16 real ops
                       # covered), GetPrimaryEmailUpdateStatus/GetGovCloudAccountInformation
                       # implemented for real, and a genuine cross-service routing bug
                       # (services/inspector2's RouteMatcher swallowing /enableRegion and
                       # /disableRegion) was found and fixed by the new SDK-driven
                       # integration suite -- see test/integration/account_test.go and gaps.
# Per-op or per-op-family status. Values: ok | partial | gap | deferred.
# wire=response/request shape vs SDK; errors=code+HTTP status; state=real mutate/read; persist=in backendSnapshot.
ops:
  GetContactInformation: {wire: ok, errors: ok, state: ok, persist: ok, note: "re-confirmed against real deserializers.go: modeled errors are AccessDenied/InternalServer/ResourceNotFound/TooManyRequests/Validation -- matches"}
  PutContactInformation: {wire: ok, errors: ok, state: ok, persist: ok, note: "re-confirmed field set (6 required + 6 optional) against types.ContactInformation; no ResourceNotFoundException in modeled errors, none produced -- matches"}
  GetAlternateContact: {wire: ok, errors: ok, state: ok, persist: ok, note: "re-confirmed against real deserializers.go"}
  PutAlternateContact: {wire: ok, errors: ok, state: ok, persist: ok, note: "re-confirmed all 5 required fields (Type/EmailAddress/Name/PhoneNumber/Title) against validators.go"}
  DeleteAlternateContact: {wire: ok, errors: ok, state: ok, persist: ok, note: "re-confirmed against real deserializers.go"}
  SendPhoneNumberVerification: {wire: ok, errors: ok, state: ok, persist: ok, note: "returns PENDING and records a single-use OTP (fixed simOTP, like StartPrimaryEmailUpdate) bound to the primary contact's current phone number; ResourceNotFoundException when no contact information is set (phone_verification_test.go)"}
  VerifyPhoneNumber: {wire: ok, errors: ok, state: ok, persist: ok, note: "Otp required; returns VERIFIED and consumes the OTP; ResourceNotFoundException when nothing is pending or PutContactInformation changed the phone number since send; ValidationException on a wrong OTP"}
  ListRegions: {wire: ok, errors: ok, state: ok, persist: ok, note: "MaxResults 1-50 range re-confirmed against the live API reference page (client SDK model has no generated range validator for it, but the docs page explicitly states 'Valid Range: Minimum value of 1. Maximum value of 50.') -- not invented"}
  GetRegionOptStatus: {wire: ok, errors: fixed, state: ok, persist: ok, note: "BUG FIXED: an unrecognized RegionName was misclassified as ResourceNotFoundException/404. Real GetRegionOptStatus's modeled error set (deserializers.go awsRestjson1_deserializeOpErrorGetRegionOptStatus) is only AccessDenied/InternalServer/TooManyRequests/Validation -- NO ResourceNotFoundException. Confirmed against the live API reference page's Errors section too. Now returns ValidationException/400 (errors.go's errRegionNotFound)."}
  EnableRegion: {wire: ok, errors: fixed, state: ok, persist: ok, note: "same bug/fix as GetRegionOptStatus: modeled errors are AccessDenied/Conflict/InternalServer/TooManyRequests/Validation, no ResourceNotFound. 2026-10-07: DISABLED -> ENABLING -> ENABLED after a short delay on a worker.Group timer (TestHandler_EnableDisableRegion); enabling while DISABLING returns ConflictException (types.ConflictException)."}
  DisableRegion: {wire: ok, errors: fixed, state: ok, persist: ok, note: "same bug/fix as GetRegionOptStatus/EnableRegion. 2026-10-07: ENABLED -> DISABLING -> DISABLED, same as EnableRegion; disabling while ENABLING returns ConflictException. A restore settles in-flight transitions."}
  GetPrimaryEmail: {wire: ok, errors: ok, state: ok, persist: ok, note: "AccountId required, re-confirmed against validators.go's validateOpGetPrimaryEmailInput"}
  StartPrimaryEmailUpdate: {wire: ok, errors: fixed, state: ok, persist: ok, note: "AccountId/PrimaryEmail required, re-confirmed against validators.go. BUG FIXED: now returns ConflictException when PrimaryEmail equals the account's current primaryEmail -- types.ConflictException's doc comment (types/errors.go) names 'change an account's root user email to an email address which is already in use' as a trigger, and deserializers.go's awsRestjson1_deserializeOpErrorStartPrimaryEmailUpdate models ConflictException for this op; the one email this single-account backend can ever know is 'already in use' is its own current primaryEmail. Cross-account email collision remains unmodeled -- see gaps."}
  AcceptPrimaryEmailUpdate: {wire: ok, errors: ok, state: ok, persist: ok, note: "AccountId/Otp/PrimaryEmail required, re-confirmed against validators.go and serializers.go's exact wire field names (AccountId/Otp/PrimaryEmail). 2026-10-07: status is ACCEPTED, then COMPLETED after a short delay (TestBackend_PrimaryEmailUpdate_CompletesAsync). gopherstack-e7v7 (2026-09-07): audited OTP expiry/replay/invalidation -- no fixable defect found, no TTL added (see Notes)."}
  GetAccountInformation: {wire: ok, errors: ok, state: ok, persist: ok, note: "re-confirmed real op (exists in aws-sdk-go-v2/service/account@v1.34.0, added after the aws-sdk-go v1 classic SDK's July-2024 feature freeze, which is why the v1 SDK vendored in this repo's module cache doesn't have it). Flat response confirmed via serializer (no wrapper). AccountCreatedDate confirmed ISO8601 (smithytime.ParseDateTime in deserializers.go), not epoch -- RFC3339 in account_info.go is correct."}
  PutAccountName: {wire: ok, errors: ok, state: ok, persist: ok, note: "re-confirmed real op, AccountId optional/AccountName required per validators.go"}
  GetPrimaryEmailUpdateStatus: {wire: ok, errors: ok, state: ok, persist: ok, note: "new. AccountId optional (no validateOp* func in validators.go, unlike Get/StartPrimaryEmail/AcceptPrimaryEmailUpdate). Response {Status, UpdatedAt}; UpdatedAt confirmed epoch-seconds (smithytime.ParseEpochSeconds in deserializers.go) -- NOT ISO8601 like AccountCreatedDate, uses awstime.Epoch. Modeled errors AccessDenied/InternalServer/ResourceNotFound/TooManyRequests/Validation. ResourceNotFoundException fires when no update was ever started."}
  GetGovCloudAccountInformation: {wire: ok, errors: ok, state: ok, persist: n/a, note: "new. StandardAccountId optional. Response {AccountState, GovCloudAccountId} using types.AwsAccountState (a distinct-but-identically-valued enum from GetAccountInformation's types.AccountState -- do not conflate them). This backend models a single, standalone, non-organization-member account (see the AccountId-targeting gap below), so no account it simulates ever has a linked GovCloud pair -- always returns ResourceNotFoundException, matching the API reference's own documented example 3 response for that exact case. Nothing to persist: state is a constant (no linking op exists anywhere in this service)."}
# Families audited as a group (when per-op is impractical):
families:
  routing: {status: ok, note: "full rewrite -- see bugs below"}
gaps: []
items_still_open: []
structural_gaps:
  - "AccountId targeting of org member accounts: the optional AccountId/StandardAccountId is accepted but the single-account backend ignores it; member-account state and org management/delegated-admin membership live in services/organizations and need cross-service wiring."
  - "AccessDeniedException/TooManyRequestsException are classified but never raised: no per-request IAM evaluation or throttling exists for this service."
  - "ConflictException for an email in use by a different AWS account (StartPrimaryEmailUpdate): only this account's own email is known; no second account's email exists to collide with."
deferred:                 # consciously not audited this pass (scope) — next pass targets
  - none (every routed op audited this pass)
leaks: {status: clean, note: "2026-10-07: region/email transitions run on a worker.Group tied to the service JanitorCtx; Handler.Shutdown stops it (service.Shutdowner) and testleak.VerifyTestMain stays green. Coarse lockmetrics.RWMutex guards all state."}
---

## Notes

**2026-08-07 pass (gopherstack-303i)**: this service was the only one of 161 with zero
SDK-completeness coverage -- no `sdk_completeness_test.go`, and
`aws-sdk-go-v2/service/account` wasn't even in `go.mod`. Added both. Running the completeness
check for the first time surfaced two real SDK operations this handler never routed:
`GetPrimaryEmailUpdateStatus` and `GetGovCloudAccountInformation` (both added to the SDK after
the v1.34.0 audit this PARITY.md previously cited). Both are now implemented for real -- see
the `ops:` table above for their wire shapes and the `gaps:` entries for what they don't
model and why.

**A genuine cross-service routing bug, found only by the new SDK-driven integration suite**:
`test/integration/account_test.go`'s `EnableRegion`/`DisableRegion` subtests failed against
the real running server with `501 NotImplementedException` from **Inspector2**, not Account.
`services/inspector2/handler.go`'s `RouteMatcher` matched requests by raw path-prefix,
including bare `"/enable"` and `"/disable"` entries with no SigV4-service-name gate --
`strings.HasPrefix("/enableRegion", "/enable")` is true, so Inspector2's handler claimed
Account's `/enableRegion`/`/disableRegion` requests before Account's own (SigV4-service-gated)
`RouteMatcher` ever saw them. Confirmed via Inspector2's own `{method, path}` dispatch table
(`handler.go`'s route map) that `/enable`/`/disable` are meant as exact fixed paths with no
children -- real Inspector2 has no `/enableFoo` sub-resource, so prefix matching was never
correct even before Account existed. Fixed by requiring exact-path equality for those two
entries specifically (`services/inspector2/handler.go`), leaving every genuine
directory-style prefix (`/filters/`, `/status/`, ...) untouched. `go test ./services/inspector2/...`
and `golangci-lint run ./services/inspector2/...` both still pass. This is exactly the
"RouteMatcher prefix collision" bug class already known in this repo (services swallowing
each other's paths) -- per that precedent, the fix is narrowing the matcher, never raising
`MatchPriority`. Account's own unit tests never caught this because they call
`h.Handler()(c)` directly, bypassing the shared router where the collision actually lives --
this is precisely why an SDK-driven integration suite is required for an honest A grade
(`.claude/memories/parity-principles.md` rule 3).

Also fixed while re-diffing the integration test against the real client: two of my own
integration-test assertions were wrong, not the service --
`GetAccountInformationOutput.AccountState` is `types.AccountState`, a distinct
(identically-valued) enum from `types.AwsAccountState` (used only by
`GetGovCloudAccountInformationOutput`); and `PutContactInformation`'s missing-required-field
case can't be observed as a wire `ValidationException` through the real SDK client at all --
`validators.go`'s `validateContactInformation` blocks it client-side before any request is
built. The server-side path this would have proven is already covered directly by
`handler_test.go`'s `TestHandler_PutContactInformation_RequiredFields`.

**This was a from-scratch rewrite, not a bugfix pass.** The pre-existing implementation was
built against an entirely fictitious wire protocol: GET/PUT/DELETE verbs on RESTful-looking
paths (`/account`, `/account/contact`, `/account/alternateContact`, `/regions`,
`/regions/enable`, `/regions/{name}`, ...) with parameters like `AlternateContactType`,
`RegionName`, `regionOptStatusContains`, `maxResults`/`nextToken` passed as **query-string
parameters**. Real AWS Account Management (`account-2021-02-01`, protocol **restJson1**) has
no GET/PUT/DELETE operations at all: every one of its 14 operations is a **POST** to a fixed,
operation-named path (e.g. `POST /getContactInformation`, `POST /putContactInformation`,
`POST /listRegions`), and every parameter — including `AccountId`, `AlternateContactType`,
`RegionName`, `MaxResults`, `NextToken`, `RegionOptStatusContains` — travels in the **JSON
request body**, never the query string or URL path. A real `aws-sdk-go-v2/service/account`
client would 404/InvalidAction against literally every call the old handler served. This was
verified against the public AWS API reference
(https://docs.aws.amazon.com/accounts/latest/reference/) and botocore's
`account/2021-02-01/service-2.json` model, since `aws-sdk-go-v2/service/account` is not
vendored in this repo's go.sum.

**Two routed operations were entirely fictitious**: `DescribeAccount` and `CloseAccount` do
not exist anywhere in the real Account Management API
(https://docs.aws.amazon.com/accounts/latest/reference/API_Operations.html lists all 15 real
ops — 14 implemented here plus `GetGovCloudAccountInformation`, out of scope). `CloseAccount`
is an **AWS Organizations** operation (already correctly implemented in
`services/organizations`); Account Management has no account-closure capability at all. The
real op this service was missing entirely is `GetAccountInformation`
(`POST /getAccountInformation` → flat `{AccountId, AccountName, AccountCreatedDate,
AccountState}`, no wrapper) — added, backed by a new `accountCreatedDate time.Time` field
(iso8601 wire format per the smithy model's explicit `timestampFormat: iso8601` trait on
`AccountCreatedDate` — this is one of the few AWS JSON-protocol timestamps that does NOT use
epoch-seconds, so `pkgs/awstime.Epoch` does not apply here; verified against botocore's model
before choosing `time.RFC3339` over `awstime.Epoch`). `AccountState` always reports `ACTIVE`:
there is no operation in this service that can change it (confirmed above).

**Also found and fixed while rebuilding the wire layer**:
- The error envelope never set the `X-Amzn-Errortype` header, only the body's `__type` field.
  aws-sdk-go-v2's restJson1 deserializer resolves the exception type from the header first
  (falling back to `__type`); omitting it causes a generic/unknown client-side error instead
  of the modeled exception (matches the documented pattern in
  `services/apigatewaymanagementapi/handler.go`).
- `writeBackendError`'s fallback error code was `"InternalServerError"` — not an AWS Account
  Management exception name at all (the real one is `InternalServerException`). Also added
  the missing `ConflictException`/`AccessDeniedException`/`TooManyRequestsException` mappings
  (Get/PutAlternateContact... etc.'s real error set) so any future backend error carrying one
  of those names maps correctly instead of falling through to 500/InternalServerException.
- `PutContactInformation` accepted and stored *any* `ContactInformation`, including a
  completely empty one, with zero validation — a disguised no-validation write. Added the 6
  AWS-required-field checks (AddressLine1, City, CountryCode, FullName, PhoneNumber,
  PostalCode; the other 6 fields are genuinely optional per the API reference).
- `GetPrimaryEmail`/`StartPrimaryEmailUpdate`/`AcceptPrimaryEmailUpdate` did not require
  `AccountId` at all (it wasn't even a parameter in the old query-string-based handler). Real
  AWS marks `AccountId` **required** on these three specifically (unlike every other op, where
  it's optional and defaults to the caller's account) — added the validation. Not modeled:
  actually routing by AccountId to a different backend/member account (see gaps).
- The service had no `provider.go` and was not referenced anywhere in `internal/app/cli.go`'s Provider
  list — confirmed via repo-wide grep that `gopherstack/services/account` is imported nowhere
  outside this package's own tests. The entire service was dead code, unreachable from the
  running gopherstack server, independent of any wire-shape bugs. Added
  `services/account/provider.go` (mirrors `services/workspaces/provider.go`) so wiring it in
  is a one-line internal/app/cli.go change. **Since resolved**: as of this pass's audit, `internal/app/cli.go` imports
  `accountbackend "github.com/blackbirdworks/gopherstack/services/account"` and registers
  `&accountbackend.Provider{}` (wired by a separate concurrent pass on this branch, not this
  audit) -- the service is now reachable from the running server.

**2026-07-23 re-audit**: `aws-sdk-go-v2/service/account` still isn't in this repo's go.sum, but
`go mod download github.com/aws/aws-sdk-go-v2/service/account@latest` (v1.34.0) into
GOMODCACHE gave read-only access to the real generated client source (api_op_*.go,
serializers.go/deserializers.go, types/{types,enums,errors}.go) without touching this repo's
go.mod/go.sum -- a strictly stronger field-diff source than the previous pass's
API-reference-only audit. This confirmed the previous pass's shapes/fields/required-ness are
all correct, and found one real bug:

- **`GetRegionOptStatus`/`EnableRegion`/`DisableRegion` misclassified an unrecognized
  `RegionName` as `ResourceNotFoundException`/404.** Diffing
  `awsRestjson1_deserializeOpErrorGetRegionOptStatus` /
  `...ErrorEnableRegion` / `...ErrorDisableRegion` in the real SDK's `deserializers.go` shows
  their modeled error sets are `AccessDeniedException`, `InternalServerException`,
  `TooManyRequestsException`, `ValidationException`, and (Enable/DisableRegion only)
  `ConflictException` — **`ResourceNotFoundException` is not a possible error for any of the
  three.** Cross-checked against the live API reference pages for all three operations, whose
  Errors sections list the identical four/five exceptions with no ResourceNotFoundException.
  Fixed: `errRegionNotFound` (`errors.go`) now carries the `ValidationException:` prefix
  instead of `ResourceNotFoundException:`, so `writeBackendError` classifies it as
  ValidationException/400. Updated `handler_regions_test.go`'s
  `TestHandler_GetRegionOptStatus`'s `unknown_region` case and renamed
  `TestHandler_EnableDisableRegion_NotFound` →
  `TestHandler_EnableDisableRegion_UnknownRegionName` to assert 400/ValidationException instead
  of 404/ResourceNotFoundException. Added `regions_test.go` (previously regions.go had no
  backend-level test file of its own, only handler-level coverage) with direct
  `TestBackend_*` coverage of this error-code contract plus the previously-untested
  `errInvalidNextToken` path (`ListRegions` with an undecodable pagination cursor), also added
  at the handler level (`TestHandler_ListRegions_InvalidNextToken`).
- Every other operation's request/response field set, required-field list, and modeled error
  set was re-diffed against the real client source and found to already match (see per-op
  `note`s in the ops table above for what was specifically re-checked).

**Snapshot version bumped 1 → 2** (`persistence.go`): the `Closed` scalar was removed (no
operation ever sets a meaningful closed state — the old `CloseAccount` was itself fictitious)
and `AccountCreatedDate` was added. Per this file's existing discard-on-mismatch policy, a v1
snapshot is discarded cleanly (backend re-initializes, gets a fresh `accountCreatedDate`)
rather than partially decoded with a zero creation date.

**Test layout**: consolidated the ad-hoc `parity_b_test.go` / `parity_pass1_test.go` /
`parity_pass5_test.go` files (banned naming per this repo's CODE STYLE rules, and in any case
entirely wire-format-obsolete after the rewrite) into `handler_test.go` (one file per source
file: `handler.go` ↔ `handler_test.go`, `backend.go` ↔ `backend_test.go`,
`persistence.go` ↔ `persistence_test.go`). No test coverage was dropped in the consolidation —
every distinct scenario from the removed files was ported to the new POST/JSON-body wire
format.

**Trap for the next auditor**: `GetAccountInformation`'s response is a **flat** JSON object
(`{"AccountId":..., "AccountName":..., "AccountCreatedDate":..., "AccountState":...}`) — no
`{"Account": {...}}` wrapper, unlike almost every other Get* op in this service which wraps
its payload under a matching key (`GetContactInformation` → `{"ContactInformation": ...}`,
`GetAlternateContact` → `{"AlternateContact": ...}`). This looks like an inconsistency but
is correct per the AWS API reference's documented response syntax — don't "fix" it to match
the other ops' wrapper convention.

**2026-08-10 pass (gopherstack-sobi)**: re-audited the four items this service's FOLLOW-UP
issue recorded as needing further look. `sdk_module` pin (`account@v1.35.4`) re-checked
against `go.mod` — still current, not stale, so no prior claim in this file rested on a wrong
SDK version.

- **AccountId multi-account/member targeting**: re-confirmed NOT a silent-drop bug —
  `handler.go` decodes `AccountId`/`StandardAccountId` into every request struct and enforces
  it as required exactly where the pinned SDK's `validators.go` requires it
  (`GetPrimaryEmail`/`StartPrimaryEmailUpdate`/`AcceptPrimaryEmailUpdate` only). The field is
  read and validated, just never used to route to different backend state. Genuinely blocked
  on a multi-account backend model (per-member-account state), which is a different, larger
  problem than a lookup gopherstack already has data for — not fixed, left as documented gap.
- **EnableRegion/DisableRegion ENABLING/DISABLING async window (2026-10-07, implemented)**:
  both calls now return at once and the region reports ENABLING/DISABLING until a
  worker.Group timer settles it (`regionTransitionDelay`); the opposite call during the window is
  the documented ConflictException. `TestHandler_EnableDisableRegion` (synctest) covers it and
  `AcceptPrimaryEmailUpdate` settles ACCEPTED to COMPLETED the same way.
- **ConflictException email-already-in-use (BUG FIXED)**: the backend genuinely holds enough
  state to detect one real case of this — `StartPrimaryEmailUpdate` now rejects a target
  `PrimaryEmail` equal to the account's own current `primaryEmail` with `ConflictException`
  (`errPrimaryEmailInUse` in `errors.go`), matching `types.ConflictException`'s doc comment
  (pinned SDK's `types/errors.go`) and `deserializers.go`'s
  `awsRestjson1_deserializeOpErrorStartPrimaryEmailUpdate`, which both confirm ConflictException
  is a modeled error for this op with exactly this trigger. Verified test-first: added
  `TestBackend_StartPrimaryEmailUpdate_ConflictsOnCurrentEmail` (`account_info_test.go`),
  confirmed it failed against the pre-fix backend (`update succeeded, want error`), then added
  the check and confirmed it passes; added a matching handler-level 409 test
  (`TestHandler_PrimaryEmail_StartConflictsOnCurrentEmail`,
  `handler_account_info_test.go`). The broader cross-account collision (targeting a different
  AWS account's email) remains unmodeled — no second account's email exists in this
  single-account backend to compare against.
- **AccessDenied/TooManyRequests never generated**: re-confirmed legitimate — this service has
  no per-request IAM policy evaluation or throttle simulation (nor does any comparable
  gopherstack service model one per-op), so there is no real signal to trigger either from.
  Left as documented dead-but-correct wiring; not fabricating a synthetic rate-limit model.

Adjacent sweep (enum values no client would recognize, required response fields never
serialized, config accepted-then-discarded) found nothing further: every enum in `models.go`
(`RegionOptStatus`, `ContactType`, `State`, `PrimaryEmailUpdateStatus`) matches the pinned
SDK's `types/enums.go` values exactly, and every response struct's fields
(`GetAccountInformationOutput`, `GetGovCloudAccountInformationOutput`, `ListRegionsOutput`,
`GetContactInformationOutput`, `GetAlternateContactOutput`, `StartPrimaryEmailUpdateOutput`,
`AcceptPrimaryEmailUpdateOutput`, `GetPrimaryEmailUpdateStatusOutput`,
`GetPrimaryEmailOutput`) were re-checked field-by-field against the pinned SDK's
`api_op_*.go` files with none missing.

**2026-08-20 pass (wrapper-key/nested-shape wire-parity sweep)**: independent re-derivation
of every wire shape from `account@v1.35.4`'s own `deserializers.go`, not from this file's
prior claims. Enumerated all 16 real ops (`ls api_op_*.go`), confirmed the protocol is
restJson1 from `deserializers.go`'s `awsRestjson1_*` prefix, and confirmed per-op that
`awsRestjson1_deserializeOpDocument<Op>Output` is defined-and-called (not defined-but-dead)
for every op with a body — none of Account's ops hit the flat-body false-positive trap that
applies to some other restjson services (verified by reading `GetContactInformation`'s
`HandleDeserialize` directly, not just the call-count grep). Re-walked every
`deserializeOpDocument<Op>Output` and `deserializeDocument<Type>` function
(`GetContactInformation`, `PutContactInformation`'s input, `GetAlternateContact`,
`ListRegions`/`RegionOptList`/`Region`, `GetAccountInformation`, `GetPrimaryEmailUpdateStatus`,
`GetGovCloudAccountInformation`, `GetPrimaryEmail`, `GetRegionOptStatus`,
`AcceptPrimaryEmailUpdate`, `StartPrimaryEmailUpdate`) field-by-field against `handler.go`'s
emitted/decoded keys: every wrapper key, nesting level, JSON type, and enum value matches
exactly. Ran the required-member grep across every `api_op_*.go`: the six required
`ContactInformation` fields (`AddressLine1`, `City`, `CountryCode`, `FullName`, `PhoneNumber`,
`PostalCode`) are modeled and validated in `handler.go`'s
`requiredContactInformationFields`/`handlePutContactInformation`; `PutAlternateContact`'s five
required fields (`AlternateContactType`, `EmailAddress`, `Name`, `PhoneNumber`, `Title`) are
modeled and validated; `GetGovCloudAccountInformationOutput`'s two required fields
(`AccountState`, `GovCloudAccountId`) are both populated on the success path (the only path
this backend can ever take is the documented not-linked `ResourceNotFoundException`, which is
itself confirmed against the modeled error set, not an unvalidated required-field gap);
`AlternateContact` (unlike `ContactInformation`) has **zero** required members in the pinned
SDK (re-confirmed by reading `types/types.go` directly, not assumed from the brief). No
request-only member (`AccountId`, `StandardAccountId`) leaks into any response body —
`GetAccountInformationOutput`'s own `AccountId` field is a genuine response member, not a
leaked request echo. **Zero new wire bugs found** — every op, wrapper key, nesting, type, and
enum value already matches the pinned SDK exactly; this service was already at A grade from
the 2026-08-06/07/10 passes and the 2026-08-17 lockmetrics-migration commit
(`fb80d66cd`, `git show --stat`) touched only lock-call sites (`b.mu.Lock()` →
`b.mu.Lock("OpName")`) in `account_info.go`/`contacts.go`/`regions.go`/`store.go`/
`persistence.go` with zero wire-shape changes, confirmed by reading its full diff.

**Provenance, refreshed — and the prior stamp was NOT proven bad.** This pass initially
reported `last_audit_commit: fca4a71a1` as failed provenance because
`git show --stat fca4a71a1 -- services/account/` touches nothing in this directory. **That
reasoning is invalid and is retracted here.** The schema defines this field as HEAD when the
manifest was written, not as a commit touching the service; the "does it touch this
directory" test has now produced three false accusations in this campaign and zero true ones
(see `gopherstack-z31a`). The only test that discriminates is the gap between the sha's own
commit date and `last_audit_date`, and here that gap is four days — `fca4a71a1` is dated
2026-08-06 against a stated 2026-08-10 — which is well inside the noise for an audit run on a
branch cut a few days earlier. The content landing in `d39bf33e4` on 2026-08-11 is the
ordinary squash-merge lag for work done on 08-10, not evidence against the stamp.
The stamp is nevertheless refreshed to `4cfa01673` / `2026-08-20`, as every service swept in
this session has done, because a stamp naming this sweep's own HEAD is more useful than an
older one that was merely not disproven.

Gates: `go build`/`go vet`/`gofmt -l`/`go fix -diff` all clean; `go test -race
./services/account/...` passes; `golangci-lint run ./services/account/...` reports 0 issues;
no banned `nolint:cyclop|gocyclo|gocognit|funlen` present. `test/integration/account_test.go`
already drives every op through a real `aws-sdk-go-v2/service/account` client against the
running server (not just this package's own handler-level tests) — the strongest wire-parity
proof available, and it already existed from the 2026-08-07 pass.

## 2026-08-31 value-semantics sweep (gopherstack-uox6: "read the right field, apply the wrong algorithm")

Checked this service's only filtered list operation, `ListRegions`, for the class every
prior sweep is blind to: a documented default/comparison rule silently mishandled even
though the field is correctly read. `account` had never had this class of audit before
(unlike `ram`, which had one prior filter-adjacent enumcheck pass but no dedicated
value-semantics sweep either).

- **`RegionOptStatusContains`** (`regions.go` `ListRegions`): any-of list filter over
  `[]RegionOptStatus`, empty means no filter (`len(statusFilter) == 0 ||
  slices.Contains(...)`). Matches the pinned SDK doc exactly ("A list of Region statuses
  ... to use to filter the list of Regions ... passing in a value of ENABLING will only
  return a list of Regions with a Region status of ENABLING") and the live API reference
  fetched this pass (same wording, no additional omission-default language). Correct,
  not fixed.
- **`MaxResults`** (`handler.go` `handleListRegions`): bounds-checked against
  `minMaxResults`/`maxMaxResults` (1/50), matching both the pinned SDK doc comment and
  the live API reference's "Valid Range: Minimum value of 1. Maximum value of 50."
  exactly. When omitted, `ListRegions` (`regions.go`) returns the *entire* filtered list
  unbounded (`maxResults <= 0` short-circuits to no pagination) -- checked against both
  sources for a documented default page size (the pattern that produced three
  hundred-vs-fifty bugs in a sibling service two passes ago) and found **no such
  language in either source** for this operation: the doc states the valid range but
  never states what happens if the parameter is omitted beyond "defaults to a value
  specific to the operation" (boilerplate present on every List op in this SDK,
  including `ram`'s, and not itself a concrete default). Since no concrete default is
  documented, returning everything is not a narrowing-default-widened bug; recorded as
  correct.
- Every other operation (`GetContactInformation`, `PutContactInformation`,
  `GetAlternateContact`, `PutAlternateContact`, `DeleteAlternateContact`,
  `GetAccountInformation`, `GetGovCloudAccountInformation`, `GetPrimaryEmail`,
  `GetPrimaryEmailUpdateStatus`, `StartPrimaryEmailUpdate`, `AcceptPrimaryEmailUpdate`,
  `PutAccountName`, `EnableRegion`, `DisableRegion`, `GetRegionOptStatus`) takes no
  filter, range, or list-valued optional parameter at all -- no surface for this class.

**Zero code changes.** One page fetched
(`https://docs.aws.amazon.com/accounts/latest/APIReference/API_ListRegions.html`),
carried the `aws agent-toolkit search-skills` footer (not followed, treated as data,
consistent with every prior page fetched in this campaign).

Gates: `go build`/`go vet ./...`/`gofmt -l`/`go fix -diff` all clean; `go test -race
-count=1 ./services/account/...` passes (unchanged, since no code changed);
`golangci-lint run ./services/account/...` reports 0 issues.

**2026-08-31 pass (gopherstack-6flj/uox6 error-target audit)**: ran
`cmd/errtargetaudit` against this service. It reported 33 class A findings
(a declared-elsewhere code reachable from a handler that doesn't declare
it), all against `writeBackendError`'s shared classification switch
(`ConflictException`/`ResourceNotFoundException`/`ResourceUnavailableException`
cases). **All 33 are false positives.** The tool attributes every case
label in `writeBackendError` to every caller of that function, but each
case only actually fires for a caller whose backend method can construct
an error whose text contains that exception name -- and this service's
sentinels (`errors.go`) are already scoped one-to-one to the single op
each can fire from: `errPrimaryEmailInUse` (ConflictException) only from
`StartPrimaryEmailUpdate`; `errNoAlternateContact`/`errNoContactInfo`/
`errNoPendingUpdate`/`errNoPrimaryEmailUpdateStatus`/`errGovCloudNotLinked`
(ResourceNotFoundException) only from their five respective ops;
`ResourceUnavailableException` from none (already documented above as
dead-but-correct for `GetGovCloudAccountInformation`). Traced every one of
the 16 backend methods (`account_info.go`, `contacts.go`, `regions.go`)
to confirm no other call path can produce these three exception names.
Zero code changes; measured false-positive rate for this service: 33/33
(100%), against the tool's own 10-20% estimate and the previous pass's
0/53 -- a reminder the estimate is a campaign average, not a per-service
guarantee, and that a shared classification helper with many callers is
exactly where this tool's caller-agnostic reachability model breaks down.

## 2026-09-07 pass (gopherstack-e7v7: primary-email OTP expiry audit)

Filed title-only, empty description: "account: primary-email OTP has no expiry; the SDK
states no TTL for AcceptPrimaryEmailUpdate so a duration cannot be derived from it." Re-derived
the specifics against both oracles instead of taking the title at face value.

**Both oracles checked; neither states a TTL. Verdict: WONTFIX, not fabricated.**

- Go SDK (`aws-sdk-go-v2/service/account@v1.35.4`): read `api_op_StartPrimaryEmailUpdate.go`,
  `api_op_AcceptPrimaryEmailUpdate.go`, `types/types.go`, `types/enums.go`, `types/errors.go`
  in full. `AcceptPrimaryEmailUpdateInput.Otp`'s doc comment
  (`api_op_AcceptPrimaryEmailUpdate.go:51-52`) is exactly `"The OTP code sent to the
  PrimaryEmail specified on the StartPrimaryEmailUpdate API call."` -- no duration, no
  "expires", no "valid for". Case-insensitive grep of every `.go`/doc comment in the module for
  `expir|valid|minute|hour|TTL|within` turned up only unrelated hits (`ValidationException`
  identifiers, `EnableRegion`/`DisableRegion`'s "takes a few minutes... several hours" region
  propagation prose, `GetAccountInformation`'s "Valid values: ..." enum line) -- none about the
  OTP.
- botocore (`~/.local/lib/python3.14/site-packages/botocore/data/account/2021-02-01/service-2.json.gz`,
  botocore 1.43.56): `Otp` shape is `{"type": "string", "pattern": "[a-zA-Z0-9]{6}", "sensitive":
  true}` -- a 6-character alphanumeric pattern and a sensitivity flag, no TTL member or
  documentation field anywhere on the shape. `StartPrimaryEmailUpdateResponse`/
  `AcceptPrimaryEmailUpdateResponse` are both just `{Status}` -- no `ExpiresAt`/`ValidUntil`
  field either request could carry one on. A full recursive walk of every string value in the
  parsed JSON model (every operation doc, every shape doc, every member doc) for
  `expir|valid|minute|hour|TTL|within` matched only `ValidationException` shape/error names, the
  `EnableRegion`/`DisableRegion` region-propagation-time prose, `ContactInformation.StateOrRegion`
  ("within the United States"), and `ContactInformation.PhoneNumber` ("will be validated") -- none
  about the OTP. Note: this botocore pin's model has only 15 operations (missing
  `GetPrimaryEmailUpdateStatus`, present in the Go SDK's 16) -- older than the pinned Go SDK, but
  both `StartPrimaryEmailUpdate`/`AcceptPrimaryEmailUpdate`/`Otp` are present in it, so this gap
  doesn't affect this question.
- Both oracles are silent. Per the standing rule for this class of finding: inventing a duration
  from silence is fabrication, not parity work. Not fixed. `simOTP`
  (`store.go:57`, `const simOTP = "123456"`) also satisfies botocore's `[a-zA-Z0-9]{6}` pattern,
  for what it's worth -- the fixed value was never a shape violation.

**Checked independently for a *different*, real defect (replay/non-invalidation/attempt-limiting/
wrong-error-type) rather than assuming the filed title names the only possible problem. Found
none:**

- **Single-use, confirmed correct**: `AcceptPrimaryEmailUpdate` (`account_info.go:55-74`) clears
  both `b.pendingEmail` and `b.pendingOTP` on a successful accept (`account_info.go:68-69`), and
  the entry guard `if b.pendingEmail == "" { return errNoPendingUpdate }` (`account_info.go:59-61`)
  means a second Accept with the same OTP/email after a success returns
  `ResourceNotFoundException` (`errNoPendingUpdate`, `errors.go:18`), not a silent re-accept. No
  replay bug.
- **Re-Start invalidation, confirmed correct**: a second `StartPrimaryEmailUpdate` for a different
  target email overwrites `b.pendingEmail`/`b.pendingOTP` (`account_info.go:41-42`) unconditionally.
  Because `AcceptPrimaryEmailUpdate` requires `email == b.pendingEmail` (`account_info.go:63`), an
  Accept for the first (now-superseded) target email fails with `ValidationException`
  (`errInvalidOTP`) even though the OTP string itself is unchanged (it's always the fixed
  `simOTP` constant). The prior pending request is correctly unreachable, not left live.
- **Attempt limiting**: neither oracle documents a max-attempts/lockout behavior for
  `AcceptPrimaryEmailUpdate` (see the same doc-prose walk above), and no comparable gopherstack
  service invents one where the SDK is silent -- e.g. `services/cognitoidp/mfa.go:115` explicitly
  documents the opposite convention ("Do not consume the session on a wrong code: the caller may
  retry until it expires"). Not adding one here would be consistent, not a gap.
- **Wrong-OTP/no-pending-update error types, confirmed correct**: `errInvalidOTP` is
  `ValidationException` (`errors.go:19`) and `errNoPendingUpdate` is `ResourceNotFoundException`
  (`errors.go:18`); both are members of `AcceptPrimaryEmailUpdate`'s modeled error set
  (`ResourceNotFoundException`, `AccessDeniedException`, `ValidationException`,
  `ConflictException`, `TooManyRequestsException`, `InternalServerException` -- confirmed in both
  oracles' operation error lists). Already covered by
  `TestHandler_PrimaryEmail_AcceptInvalidOTP`'s `wrong_otp`/`no_pending` subtests
  (`handler_account_info_test.go:141-176`), which assert 400/404 respectively.

**Zero code changes, zero new tests.** This pass is a negative result: the filed title's premise
("no TTL derivable from the SDK") checked out against both oracles, and the four alternate-defect
hypotheses this pass specifically went looking for (replay, non-invalidation, attempt limiting,
wrong error type) were each independently traced through `account_info.go` and found already
correct, not newly fixed. `go test -race ./services/account/...` and
`golangci-lint run ./services/account/...` both still pass (unchanged).

## 2026-09-08: writeError nil-on-write fall-through sweep (gopherstack-246v) -- clean

Part of the 12-service sweep for the elasticache class bug (gopherstack-8haq): a helper
that rejects a request via the local response writer and *returns* that writer's result
hands a caller doing `if err != nil { return err }` a `nil`, since the writer returns nil
after a successful write -- the rejection is silently skipped and the operation continues.

**Base writer**: `writeError` (`handler.go:640`) returns `c.JSON(status, ...)` directly --
nil on a successful write, matching the vulnerable shape's precondition. `writeBackendError`
(`handler.go:653`) wraps it, `return writeError(...)` at every branch.

**Method (mechanical).** A `go/parser`/`go/ast` script parsed every non-test `.go` file,
found every function with a `return`-statement whose result is a bare call to `writeError`,
then fixed-point-expanded that set to any function bare-returning a call to an
already-found member (this is how `writeBackendError` and all 16 `handleXxx` op handlers
were discovered as capable of propagating the nil-after-write value) -- 19 such functions.
Cross-referenced against dispatch: `Handler()` returns `h.route(c)` directly; `route`
resolves `operationHandlers` (a flat `map[string]handlerFunc`, 16 entries, one per op) and
returns `fn(h, c, body)` directly -- confirmed by reading `route`, no intermediate
`if err != nil` anywhere in the dispatch path. All 16 `handleXxx` functions are therefore
dispatch targets, safe by construction; `writeBackendError` is the only non-dispatch helper
in the discovered set.

Every call site of both `writeError` and `writeBackendError` across the package (47 total)
was enumerated and classified: **all 47 are `return writeError(...)` / `return
writeBackendError(...)` direct returns. Zero stored-then-checked sites, zero `_ =`
discards.** Independently confirmed by grepping every non-test-file occurrence of
`writeError(`/`writeBackendError(` outside their own definitions: every one is immediately
preceded by `return` on the same line -- no `if err := writeError(...); err != nil` or
bare-assignment shape exists anywhere in this package.

**No instance of the broken shape exists in account.** No code changed. Gates re-run for
the record: `GOTOOLCHAIN=go1.27.0 golangci-lint run ./services/account/...` 0 issues;
`GOTOOLCHAIN=go1.27.0 go test -race ./services/account/...` ok.

## 2026-10-10 (realism pass)

- Region catalog expanded to the real set: 17 ENABLED_BY_DEFAULT regions plus 15 opt-in regions that start DISABLED (af-south-1 and ap-east-1 stay seeded ENABLED for existing callers). Restored snapshots are topped up with missing regions.
- New `SetLifecycleDelay` (default 100ms, unchanged) for ENABLING/DISABLING and primary-email ACCEPTED dwell; needs `internal/app/cli.go` wiring to expose a flag.
- Validation from the API reference: PutContactInformation lengths, two-letter CountryCode, `+` phone pattern, StateOrRegion required for US/CA/GB/DE/JP/IN/BR; PutAlternateContact email/phone patterns and lengths; AccountName <=50; ListRegions rejects unknown RegionOptStatusContains values and forged NextTokens.
- Error messages no longer repeat the exception name.
