---
# PARITY MANIFEST SCHEMA — copy to services/<svc>/PARITY.md, fill, keep updated.
# Purpose: record audit state so the NEXT audit diffs the delta instead of rescanning.
# Re-audit protocol: `git diff <last_audit_commit>..HEAD -- services/<svc>/` for local drift,
# AND check the SDK module for ops added since sdk_version. Only audit changed/new surface;
# trust rows marked ok whose files are unchanged since last_audit_commit.
service: acmpca
sdk_module: aws-sdk-go-v2/service/acmpca@v1.59.1   # version audited against
last_audit_commit: 2332c3128  # 2026-09-24 DELETED CA unbounded-growth fix; prior: 3cec3729
last_audit_date: 2026-10-10
overall: A            # gopherstack-cq4o: ASN.1-heavy ApiPassthrough residuals implemented for real (see Notes)
# Per-op or per-op-family status. Values: ok | partial | gap | deferred.
# wire=response/request shape vs SDK; errors=code+HTTP status; state=real mutate/read; persist=in backendSnapshot.
ops:
  CreateCertificateAuthority: {wire: ok, errors: ok, state: ok, persist: ok, note: "ROOT auto-signs+activates; SUBORDINATE -> PENDING_CERTIFICATE. IdempotencyToken deduplicated (5-min window); KeyStorageSecurityStandard/UsageMode/RevocationConfiguration accepted, validated, stored, and echoed. FIXED gopherstack-cq4o (2026-09-11): RevocationConfiguration.CrlConfiguration.CustomCname/OcspConfiguration.OcspCustomCname now validated against the documented RFC2396 Pattern + 253-char cap + no-protocol-prefix rule (API_CrlConfiguration.html/API_OcspConfiguration.html); S3BucketName now validated against both its own documented Pattern/length (3-255, [-a-zA-Z0-9._/]+) and the real Amazon S3 bucket naming rules its doc comment defers to (3-63, lowercase, no leading/trailing hyphen, no consecutive periods); ExpirationInDays now bounded to the documented 1-5000 range; CrlDistributionPointExtensionConfiguration.OmitExtension now rejected when combined with a CustomCname ('This configuration cannot be enabled with a custom CNAME set.'). Previously all of these were accepted as any non-empty string/int32. 2026-10-05: the full ASN1Subject (SerialNumber, GivenName, Surname, Title, Initials, Pseudonym, GenerationQualifier, DistinguishedNameQualifier, CustomAttributes) and CsrExtensions (KeyUsage, SubjectInformationAccess) are stored, validated, echoed by Describe/List and embedded in the CA subject and CSR."}
  DescribeCertificateAuthority: {wire: ok, errors: ok, state: ok, persist: ok, note: "reports RestorableUntil, LastStateChangeAt (new field, fixed this pass), KeyStorageSecurityStandard, UsageMode, RevocationConfiguration (omitted entirely when unconfigured, matching a nil *types.RevocationConfiguration). A CA past its RestorableUntil deadline now correctly returns ResourceNotFoundException (fixed this pass -- see gaps)."}
  ListCertificateAuthorities: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED THIS PASS: ResourceOwner now validated and enforced -- SELF/empty lists this account's CAs, OTHER_ACCOUNTS returns an empty page (no cross-account sharing modeled), anything else is InvalidArgsException (corrected gopherstack-r3pr, 2026-08-30 -- was previously the fabricated InvalidParameterException). Also now filters out CAs past their RestorableUntil deadline. gopherstack-wksw (2026-08-29, constraint-not-honoured sweep): MaxResults' documented ceiling (api_op_ListCertificateAuthorities.go: 'Although the maximum value is 1000, the action only returns a maximum of 100 items.') was not applied -- a caller-requested MaxResults above 100 (up to the accepted max of 1000) returned that many items in one page instead of AWS's hard 100-item page cap. Fixed: certificate_authorities.go's ListCertificateAuthorities now clamps to defaultMaxItems (100) whenever the requested value is <=0 or >100, matching the doc comment exactly (not just the omitted-parameter default). TestInMemoryBackend_ListCertificateAuthorities_MaxResultsCappedAt100 (list_certificate_authorities_maxresults_test.go) confirmed failing pre-fix for MaxResults=500 and MaxResults=1000 (both returned the full requested count against 105 seeded CAs)."}
  DeleteCertificateAuthority: {wire: ok, errors: ok, state: ok, persist: ok, note: "tracks RestorableUntil (default 30d) and sets LastStateChangeAt (new field, fixed this pass)."}
  UpdateCertificateAuthority: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED THIS PASS (gopherstack-5xc, state-machine sweep): the op's own doc comment ('Your private CA must be in the ACTIVE or DISABLED state before you can update it') was never enforced -- a CA in CREATING/PENDING_CERTIFICATE/DELETED could be flipped straight to ACTIVE via UpdateCertificateAuthority, bypassing ImportCertificateAuthorityCertificate/RestoreCertificateAuthority entirely. Now rejects with InvalidStateException unless the CA's current status is ACTIVE or DISABLED. Prior pass: accepts RevocationConfiguration (omitting the field leaves the CA's existing configuration unchanged, matching the real API's documented semantics -- distinguished from an explicit null via a custom UnmarshalJSON tracking which wire keys were present); sets LastStateChangeAt on status change."}
  RestoreCertificateAuthority: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED THIS PASS: clears RestorableUntil and now correctly rejects a restore attempted after the RestorableUntil deadline (ResourceNotFoundException, matching real AWS permanently removing the CA once its restoration window ends) -- see caGet/casInRegion in store.go, the single choke point every CA read/write goes through."}
  GetCertificateAuthorityCsr: {wire: ok, errors: ok, state: ok, persist: ok}
  ImportCertificateAuthorityCertificate: {wire: ok, errors: ok, state: ok, persist: ok, note: "sets LastStateChangeAt (fixed this pass)."}
  GetCertificateAuthorityCertificate: {wire: ok, errors: ok, state: ok, persist: ok}
  IssueCertificate: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED gopherstack-cq4o (2026-09-11): ApiPassthrough.Extensions.CertificatePolicies now hand-encodes the real RFC 5280 certificatePolicies extension (2.5.29.32, CertPolicyId OID + CPS PolicyQualifiers -- the SDK's only supported qualifier); ASN1Subject's full field set (DistinguishedNameQualifier, GenerationQualifier, GivenName, Initials, Pseudonym, Surname, Title, CustomAttributes) now maps to its RFC 5280/RFC 4519 OID via pkix.Name.ExtraNames; GeneralName's exotic variants (OtherName, DirectoryName, EdiPartyName, RegisteredId, UniformResourceIdentifier) now hand-build the whole subjectAltName extension (2.5.29.17) since crypto/x509 cannot emit them itself; TemplateArn now resolves a real per-family fixed-extension profile (KeyUsage/ExtendedKeyUsage/BasicConstraints per template-definitions.md, including Critical-EKU CodeSigning/OCSPSigning and non-critical-BasicConstraints Blank leaf variants) applied with template-highest-priority over ApiPassthrough/CSR per template-order-of-operations.md; an unrecognized/malformed TemplateArn is now rejected with InvalidArgsException instead of silently defaulting. Also FIXED: the issued cert's CRLDistributionPoints now reflects the issuing CA's RevocationConfiguration (CustomCname when set, else the S3 bucket; omitted when OmitExtension is set or the template is RootCACertificate-family, since a self-signed cert cannot be revoked). Prior-pass fixes retained: certificate ARN embeds the serial in decimal, IdempotencyToken dedup, UsageMode=SHORT_LIVED_CERTIFICATE's 7-day cap. END_DATE validity type is still treated as epoch seconds like ABSOLUTE rather than true UTCTime/GeneralizedTime -- pre-existing intentional simplification, unchanged this pass (see Traps). 2026-10-05: Validity END_DATE is read as UTCTime (YYMMDDHHMMSS, YY>=50 is 19YY) or GeneralizedTime (YYYYMMDDHHMMSS); other digit counts and impossible dates are InvalidArgsException. Expiry is still truncated to whole days."}
  GetCertificate: {wire: ok, errors: ok, state: ok, persist: ok}
  RevokeCertificate: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED THIS PASS (gopherstack-5xc, state-machine sweep): RevokeCertificate's own deserializeOpError uniquely models RequestAlreadyProcessedException ('Your request has already been completed') among every op in this service -- no other op declares it -- evidence a repeat revocation must be rejected. Previously a second RevokeCertificate call on an already-REVOKED certificate silently succeeded and overwrote RevokedAt/RevocationReason; now rejected. Prior pass CORRECTED: the older manifest's gap note ('does not require CRL/OCSP to be enabled before revoking') was a misdiagnosis -- re-checked against the real SDK's RevokeCertificate doc comment, which describes CRL/OCSP as purely optional side-effects of revocation, not a precondition for it. No such requirement exists in the real API; that was never actually a gap and no fix was needed there."}
  ListPermissions: {wire: ok, errors: ok, state: ok, persist: ok}
  CreatePermission: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED THIS PASS: Principal now validated to be exactly 'acm.amazonaws.com', the only value the real API accepts per CreatePermissionInput.Principal's doc comment ('At this time, the only valid principal is acm.amazonaws.com')."}
  DeletePermission: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateCertificateAuthorityAuditReport: {wire: ok, errors: ok, state: ok, persist: ok, note: "SUCCESS immediately by default; opt-in SetAuditReportDelay models CREATING->SUCCESS."}
  DescribeCertificateAuthorityAuditReport: {wire: ok, errors: ok, state: ok, persist: ok}
  GetPolicy: {wire: ok, errors: ok, state: ok, persist: ok}
  PutPolicy: {wire: ok, errors: ok, state: ok, persist: ok}
  DeletePolicy: {wire: ok, errors: ok, state: ok, persist: ok}
  TagCertificateAuthority: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED THIS PASS: enforces the real API's 50-tag-per-CA limit, returning TooManyTagsException (mapped to the real exception's ErrorCode) when exceeded."}
  UntagCertificateAuthority: {wire: ok, errors: ok, state: ok, persist: ok}
  ListTags: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED THIS PASS: MaxResults/NextToken now paginate for real (via pkgs/page, same pattern as every other list op in this service) instead of always returning the full tag set in one page. The invented 'ListTagsForCertificateAuthority' op alias was DELETED (see Notes) -- it does not exist anywhere in aws-sdk-go-v2; the real op is ListTags only."}
gaps: []
items_still_open: []
structural_gaps:
  - "CertificateAuthorityStatus FAILED and CertificateAuthority.FailureReason: CA creation is synchronous and generates keys locally, so no request times out and no algorithm is rejected after acceptance."
deferred: []              # both prior deferred items (ApiPassthrough, TemplateArn) now substantially implemented -- remaining edges tracked under gaps above
leaks: {status: clean, note: "no goroutines/janitors in this service; all state lives in store.Table/store.Index behind the coarse b.mu lockmetrics.RWMutex, matching pkgs-catalog guidance. FIXED 2026-09-24 (leak sweep): DELETED CAs past their RestorableUntil deadline were hidden from every read path but never physically freed from b.cas, an unbounded-growth leak in the same class ec2/ecs/medialive/ram fixed for their own delete-waiter tombstones. pruneExpiredCertificateAuthoritiesLocked now evicts them on the next write-locked op (Create/Delete/RestoreCertificateAuthority); no new goroutine, no new lock."}
---

## Notes
Service certificates: IssueCertificate takes an in-process WithIssueCertServiceProfile option (explicit NotBefore/NotAfter, empty subject, one URI SAN) that STS GetCertificate uses for X.509-SVIDs; it has no wire member and cannot be set through the API.

### 2026-10-10 realism pass

- KeyAlgorithm/SigningAlgorithm validated against the SDK enums and key/signing family (RSA keys with RSA/RSA_PSS, EC with ECDSA, ML_DSA_n and SM2 paired); InvalidArgsException otherwise.
- Opt-in `SetAuditReportDelay` keeps new audit reports in CREATING for the delay (default 0: SUCCESS immediately). No S3 write happens, so the bucket is not checked (needs internal/app/cli.go wiring to S3).
- ListCertificateAuthorities/ListPermissions reject malformed NextToken with InvalidNextTokenException (the only declared code for those ops); ListTags declares none and stays lenient.
- Error messages no longer repeat the code ("InvalidArgsException: InvalidArgsException: ...").
- Kept lenient: ROOT CAs still auto-activate (real AWS leaves them PENDING_CERTIFICATE until a cert is imported) because Terraform/CDK fixtures in this repo rely on it; CA keys are always P-256 whatever KeyAlgorithm says.
- Tests: realism_test.go.

### 2026-09-24 (leak sweep) DELETED CAs now evicted after their restoration window

caGet/casInRegion already hid a DELETED CA past its RestorableUntil deadline
from every read, matching real AWS's "permanently and irrevocably deletes a
CA once its restoration window ends," but the row itself stayed in b.cas
forever -- an unbounded-memory-growth leak in the same class ec2 (c254cd795),
ecs (3fa9337a8), medialive (gopherstack-f9w3k), and ram fixed for their own
delete-waiter tombstones. Added pruneExpiredCertificateAuthoritiesLocked,
called from CreateCertificateAuthority/DeleteCertificateAuthority/
RestoreCertificateAuthority. No new field (RestorableUntil already tracked
it), no persistence impact, no version bump. Tests:
`TestRestorableUntil_PastWindowIsEvictedFromStore` in restorable_until_test.go.

### 2026-09-11 ASN.1-heavy ApiPassthrough residuals (gopherstack-cq4o)

Implemented the five residuals this bd issue tracked, each verified against
`acmpca@v1.50.0`'s `types/types.go` doc comments and AWS's UsingTemplates
userguide pages (template-varieties.md, template-order-of-operations.md,
template-definitions.md), with real-SDK-client integration tests that
asn1-decode the issued certificate's raw DER (not just gopherstack's own
JSON wire assertions).

1. **CertificatePolicies** (`certificate_extensions.go`'s
   `applyCertificatePolicies`): hand-builds the real RFC 5280 §4.2.1.4
   certificatePolicies extension (2.5.29.32) via `encoding/asn1` --
   `PolicyInformation{PolicyIdentifier, PolicyQualifiers}` with the CPS
   qualifier (`id-qt-cps` 1.3.6.1.5.5.7.2.1; verified `PolicyQualifierId`'s
   only enum value is `"CPS"` via `enums.go`). Left in `ExtraExtensions`
   (not `x509.Certificate.Policies`/`PolicyIdentifiers`, which cannot
   express qualifiers) -- verified this does not also trigger a duplicate
   auto-generated extension by reading `x509.go`'s `buildCertExtensions`,
   which checks `oidInExtensions` against `ExtraExtensions` before emitting
   its own copy of any extension. Proven by `TestIssueCertificate_
   CertificatePolicies_RealClient`: parses the issued cert with
   `crypto/x509` (`PolicyIdentifiers` contains the OID) and separately
   asn1-decodes the raw extension with a from-scratch local struct (not
   gopherstack's own encoder) to confirm the CPS URI qualifier round-trips.

2. **Subject exotic RDN types**: every `ASN1Subject` field (previously only
   7 of 15 were modeled) now maps to its RFC 5280 Appendix A.1 / RFC 4519
   OID -- pseudonym 2.5.4.65, generationQualifier 2.5.4.44, dnQualifier
   2.5.4.46, title 2.5.4.12, initials 2.5.4.43, givenName 2.5.4.42, surname
   2.5.4.4 -- via `pkix.Name.ExtraNames` (`apiPassthroughSubjectToPKIX` in
   `certificate_extensions.go`), which `pkix.Name.ToRDNSequence` appends as
   individual RDNs alongside the standard fields. `CustomAttributes`
   (arbitrary OID + value) uses the same mechanism. Proven by
   `TestIssueCertificate_ExoticSubjectRDNs_RealClient`, which re-parses the
   issued cert's raw `RawSubject` RDNSequence independently of
   `pkix.Name`'s own (incomplete, for exotic OIDs) field parsing.

3. **SAN GeneralName exotic variants**: `OtherName`, `DirectoryName`,
   `EdiPartyName`, `RegisteredId` (crypto/x509 cannot emit any of these) now
   hand-build the whole subjectAltName extension (2.5.29.17), merged with
   the simple variants (DnsName/IpAddress/Rfc822Name/
   UniformResourceIdentifier) in the same pass -- `applySubjectAlternativeNames`
   always hand-builds when any `SubjectAlternativeNames` entry is present,
   clearing `tmpl.DNSNames`/`IPAddresses`/`EmailAddresses`/`URIs` so
   crypto/x509 does not also try to emit its own copy. `OtherName`'s
   ANY-DEFINED-BY value is encoded as UTF8String (RFC 5280 does not fix a
   type here, and neither does the SDK doc comment -- a documented design
   choice, not a verified fact). `DirectoryName`/`EdiPartyName`'s inner
   [N] tags are EXPLICIT rather than IMPLICIT because their underlying
   types (`Name`, `DirectoryString`) are themselves CHOICE types, which
   X.680 forbids tagging IMPLICITly even under RFC 5280's IMPLICIT-tagging
   module default. `decodeGeneralName` (`handler_certificates.go`) now
   enforces the SDK doc comment's "Providing more than one option results
   in an InvalidArgsException" rule across all 8 variants, not just the
   3 previously modeled. Proven by `TestIssueCertificate_ExoticSAN_RealClient`,
   which asn1-decodes the raw subjectAltName extension from scratch (a
   local decoder, not gopherstack's own `reTagImplicit`) and independently
   re-encodes each context-tagged CHOICE alternative as a universal
   SEQUENCE to decode its contents through ordinary Go structs.

4. **TemplateArn per-template extension profiles**
   (`certificate_templates.go`): `resolveTemplateArn` parses a TemplateArn
   into its family (EndEntityCertificate, EndEntityClientAuthCertificate,
   EndEntityServerAuthCertificate, CodeSigningCertificate,
   OCSPSigningCertificate, RootCACertificate, SubordinateCACertificate_
   PathLenN, and the Blank* variants) and passthrough kind
   (""/CSRPassthrough/APIPassthrough/APICSRPassthrough), then
   `templateProfileFor` maps the family to its documented fixed KeyUsage/
   ExtendedKeyUsage/BasicConstraints (template-definitions.md), including
   two fidelity details crypto/x509 cannot express through its ordinary
   template fields: a **Critical** ExtendedKeyUsage for CodeSigningCertificate/
   OCSPSigningCertificate (crypto/x509's `marshalExtKeyUsage` always emits
   non-critical; hand-built via `criticalExtKeyUsageExtension`), and a
   **non-critical** BasicConstraints for the plain (non-
   `_CriticalBasicConstraints`) Blank end-entity family (crypto/x509's
   `marshalBasicConstraints` always emits critical; hand-built via
   `basicConstraintsExtension`). `applyTemplateFixedExtensions` runs after
   ApiPassthrough/CSR application so the template's fixed values always win,
   per template-order-of-operations.md's documented precedence ("the
   template definition has highest priority, followed by API passthrough
   values, followed by CSR passthrough extensions") -- proven by
   `TestIssueCertificate_TemplateProfiles_APIPassthroughOverriddenByFixedEKU`,
   which supplies a conflicting ApiPassthrough EKU against a fixed-EKU
   template and confirms the template's value wins while Subject (not
   template-fixed) still applies from ApiPassthrough. An ApiPassthrough
   on a non-passthrough template is still silently ignored, not rejected --
   verified against `IssueCertificateInput.ApiPassthrough`'s doc comment,
   which says "this parameter is ignored" (not that it errors); a
   genuinely malformed/unrecognized TemplateArn (unknown family, missing
   or forbidden PathLenN suffix) is rejected with InvalidArgsException
   (IssueCertificate's own `deserializeOpError` models it -- verified via
   `deserializers.go`). Proven by
   `TestIssueCertificate_TemplateProfiles_FixedExtensions`'s 9 subtests
   spanning every family, each asserting KeyUsage/ExtKeyUsage/
   BasicConstraints/Critical-flags on a real-client-issued, real-client-parsed
   certificate. 2026-10-07: `*CSRPassthrough`/`*APICSRPassthrough` templates now also honor the
   CSR's SAN, KeyUsage, EKU and CRL distribution points (CA revocation config wins, CSR is
   the fallback; csr_passthrough.go), and a CA certificate's pathLenConstraint must stay
   below the issuing CA's own (checkIssuerPathLen).

5. **RevocationConfiguration validation** (`certificate_authorities.go`):
   `CrlConfiguration.CustomCname`/`OcspConfiguration.OcspCustomCname` now
   validated against the exact documented Pattern
   (`[-a-zA-Z0-9;/?:@&=+$,%_.!~*()']*`, 253-char cap) plus the documented
   "must not include a protocol prefix such as http:// or https://" rule
   (`validateCname`); `S3BucketName` validated against both its own
   documented Pattern/length (`API_CrlConfiguration.html`: `[-a-zA-Z0-9._/]+`,
   3-255 chars) and the real Amazon S3 bucket naming rules its doc comment
   separately defers to (3-63 chars, lowercase, must start/end with a
   letter or digit, no consecutive periods); `ExpirationInDays` bounded to
   the documented Valid Range (1-5000); `CrlDistributionPointExtensionConfiguration.
   OmitExtension` (flattened into `CrlConfiguration.OmitExtension`) now
   rejected when combined with a `CustomCname`, per its own doc comment
   ("This configuration cannot be enabled with a custom CNAME set"). Also
   fixed: the issued certificate's cRLDistributionPoints extension
   (2.5.29.31, via `x509.Certificate.CRLDistributionPoints` -- a field
   `x509.CreateCertificate` supports natively, so no hand-built extension
   was needed here) now actually reflects the issuing CA's
   RevocationConfiguration (the CustomCname when set, else the S3 bucket
   host; omitted entirely when CRLs are disabled, `OmitExtension` is set,
   or the template is RootCACertificate-family, matching
   template-definitions.md's "No CRL information is specified because a
   self-signed certificate cannot be revoked"). Previously every issued
   certificate had no CRL distribution point at all, regardless of the
   CA's configuration. Proven by
   `TestInMemoryBackend_RevocationConfiguration_FieldValidation` (13
   subtests covering every new rejection/acceptance case) and
   `TestInMemoryBackend_IssueCertificate_CRLDistributionPoint` (5 subtests
   parsing the actual issued certificate's `CRLDistributionPoints` field).

**Also fixed incidentally**: the default (no TemplateArn) certificate's
ExtendedKeyUsage was missing `ClientAuth` -- `EndEntityCertificate/V1`'s
documented EKU is "TLS web server authentication, TLS web client
authentication" (both), but gopherstack's prior hardcoded default set only
`ServerAuth`. Found while building the EndEntityCertificate template
profile and cross-checking it against the prior default; fixed as part of
`templateProfileFor`'s `"EndEntityCertificate"` case, which is now also the
default profile.

**Test correction**: `api_passthrough_test.go`'s
`TestACMPCAHandler_IssueCertificate_ApiPassthrough_UnsupportedFieldsRejected`
asserted that CertificatePolicies/Subject.Title/SubjectAlternativeNames.
RegisteredId were rejected -- exactly the residuals this pass implements.
Replaced with `TestACMPCAHandler_IssueCertificate_ApiPassthrough_
InvalidFieldsRejected`, which asserts the fields are accepted but malformed
*values* within them (bad OIDs, unsupported PolicyQualifierId, two
GeneralName variants on one entry) are still rejected -- confirmed by
running the original test unmodified against the new code first and
observing it fail exactly as expected (200 instead of 400) before rewriting
it, so the correction is a genuine behavior change, not a rewrite chasing a
red test.

### 2026-09-04 state-machine sweep (gopherstack-5xc)

Targeted the CA state machine and revocation-semantics bug classes specifically
(brief patterns #1 and #3), per-op doc comments read in full against
`acmpca@v1.50.0`. **2 real bugs found and fixed**, both confirmed by
neutering the fix and observing the new regression test fail with the
predicted error before restoring.

1. **`UpdateCertificateAuthority` never enforced its own documented
   precondition.** `api_op_UpdateCertificateAuthority.go`: "Your private CA
   must be in the ACTIVE or DISABLED state before you can update it. You can
   disable a private CA that is in the ACTIVE state or make a CA that is in
   the DISABLED state active again." The backend checked only that the
   *target* status was ACTIVE/DISABLED, never the CA's *current* status --
   so a SUBORDINATE CA still in PENDING_CERTIFICATE (no certificate ever
   imported) could be flipped straight to ACTIVE via
   `UpdateCertificateAuthority(status=ACTIVE)`, and a DELETED-but-restorable
   CA could likewise be resurrected to ACTIVE directly, bypassing
   `RestoreCertificateAuthority` and leaving `RestorableUntil` stale. Fixed
   in `certificate_authorities.go`'s `UpdateCertificateAuthority`: now
   rejects with `InvalidStateException` (modeled by this op's own
   deserializer) unless the CA's current status is ACTIVE or DISABLED --
   applies to every update (status change or RevocationConfiguration-only
   change), matching the doc comment's unqualified "before you can update
   it". Regression tests:
   `TestInMemoryBackend_CertificateAuthorityValidation/updateCA_on_a_PENDING_CERTIFICATE_CA_returns_InvalidStateException`
   and `.../updateCA_on_a_DELETED-but-restorable_CA_returns_InvalidStateException`
   (`certificate_authorities_test.go`), both confirmed failing pre-fix.

2. **`RevokeCertificate` allowed silent double-revocation.** Its own
   `awsAwsjson11_deserializeOpErrorRevokeCertificate` uniquely models
   `RequestAlreadyProcessedException` ("Your request has already been
   completed") among all 23 ops in this service -- grepped every other op's
   deserializer, none declare it -- direct evidence a repeat
   `RevokeCertificate` call on an already-revoked certificate must be
   rejected, per this campaign's "a modelled error is evidence of a
   precondition" rule. The backend previously re-applied the revocation
   unconditionally, silently overwriting `RevokedAt`/`RevocationReason` on a
   second call. Fixed in `certificates.go`'s `RevokeCertificate`: returns
   the new `ErrRequestAlreadyProcessed` sentinel
   (`RequestAlreadyProcessedException`, wired into `handleOpError`) when the
   certificate's status is already `REVOKED`, before mutating state.
   Regression test:
   `TestInMemoryBackend_CertificateValidation/revoking_an_already-revoked_certificate_returns_RequestAlreadyProcessedException`
   (`certificates_test.go`), confirmed failing pre-fix and confirming
   `RevocationReason` is not overwritten by the rejected second call.

**Investigated, no fix (déjà-vu of an already-disclosed gap)**:
`DeleteCertificateAuthority`'s doc comment ("A private CA can be deleted if
it is in the PENDING_CERTIFICATE, CREATING, EXPIRED, DISABLED, or FAILED
state... A private CA deleted in the CREATING or FAILED state has no
assigned restoration period and cannot be restored") implies CREATING/FAILED
deletions should skip setting `RestorableUntil`. `DeleteCertificateAuthority`
does allow deleting a CREATING-status CA and always sets `RestorableUntil`
regardless -- but this is dead code, not a live bug: `CreateCertificateAuthority`
holds `b.mu.Lock()` for its entire duration and transitions every CA out of
CREATING (to ACTIVE for ROOT, PENDING_CERTIFICATE for SUBORDINATE) before
releasing it, so no caller can ever observe or act on a CA in CREATING
status. `EXPIRED` is now reported once an ACTIVE CA's certificate lapses (currentStatus);
`FAILED` remains structural. Not fixed:
fixing dead code adds no observable behavior change and risks the "reverting
a file that defines a sentinel another file uses" trap for no benefit; left
as a documented trap instead (see below).

**Also checked, confirmed correct, no fix needed**: `IssueCertificate`'s
`ca.Status != caStatusActive` gate (matches "must be ACTIVE"); ghost-row
risk on CA deletion for permissions/policies/tags (`permissions.go`,
`ca_policy.go`) -- all correctly remain queryable through a soft-deleted
(DELETED-but-restorable) CA via `caGet`, matching real
`DescribeCertificateAuthority`'s documented behavior of still reporting on a
DELETED CA within its restoration window, and correctly become unreachable
once the CA passes `RestorableUntil` (same `caGet` choke point everything
else goes through) -- not a new ghost-row leak, `CreatePermission`/`PutPolicy`
on a DELETED-but-restorable CA is a lower-confidence question left **NOT
CHECKED** (no explicit doc-comment precondition found for those two ops
specifically, unlike `UpdateCertificateAuthority`'s unambiguous text).
`ListCertificateAuthorities`/`ListCertificates`/`ListPermissions` sort keys
(`ARN`, `ARN`, `Principal+SourceAccount`) re-confirmed unique
(ARNs embed a fresh UUID/serial per resource; a CA's permission key is one
per (CA, principal, sourceAccount) tuple by construction) -- no unstable-sort
bug.

Gates: `GOTOOLCHAIN=go1.26.6 go build ./services/acmpca/...` clean;
`go test -race -count=1 ./services/acmpca/...` pass (all pre-existing
assertions unchanged, 2 new regression tests added); `golangci-lint run
./services/acmpca/...` → `0 issues.`; dependents
`go test -race -count=1 ./services/cloudformation/... ./services/acm/...`
pass.


Protocol: awsjson1.1 (single POST, `X-Amz-Target: ACMPrivateCA.<Op>`; RouteMatcher prefix
`"ACMPrivateCA."` confirmed against the SDK's `ServiceID`/operation names — correct).

### 2026-08-30 fabricated-error-code sweep (gopherstack-r3pr)

**Real bug, confirmed and fixed**: every "invalid parameter" path in this service emitted
the wire code `InvalidParameterException` via a single sentinel (`ErrInvalidParameter`)
and one central `handleOpError` mapping. `InvalidParameterException` names no type in the
pinned SDK (`acmpca@v1.50.0`) -- grepping every `awsAwsjson11_deserializeOpError*` switch
in `deserializers.go` confirms it appears in none of the 23 operations' modeled error sets.
A typed client's `errors.As` against any acm-pca exception type therefore always missed,
falling through to `*smithy.GenericAPIError` -- confirmed both by reading the deserializers
and by 4 new SDK-driven tests (`error_code_fixes_test.go`) that fail against the unmodified
code with exactly that fallthrough.

Fix: replaced the one flat sentinel with per-operation-correct sentinels, chosen by reading
each emitting operation's own `deserializeOpError` (not a sibling's): `ErrInvalidArgs`
("InvalidArgsException", CreateCertificateAuthority/UpdateCertificateAuthority business-rule
validation and CreateCertificateAuthorityAuditReport/DescribeCertificateAuthorityAuditReport
non-ARN fields), `ErrInvalidArn` ("InvalidArnException", every `*Arn`-field required-check --
modeled by every op except CreateCertificateAuthority/ListCertificateAuthorities),
`ErrInvalidRequest` ("InvalidRequestException", RevokeCertificate's RevocationReason),
`ErrInvalidPolicy` ("InvalidPolicyException", PutPolicy's empty-Policy check),
`ErrMalformedCertificate` ("MalformedCertificateException", ImportCertificateAuthorityCertificate's
PEM decode/parse failures), `ErrMalformedCSR` ("MalformedCSRException", IssueCertificate's Csr
field). A few call sites (CreatePermission's Principal/Actions checks, DeletePermission's
Principal check) have no matching code in their own operation's modeled set at all -- best
effort `ErrInvalidArgs` used there since it is at minimum a real acm-pca exception type,
flagged here as unconfirmed against that specific operation's deserializer.

Also corrected: `DeleteCertificateAuthority`'s out-of-range `PermanentDeletionTimeInDays`
and `ListCertificateAuthorities`'s invalid `ResourceOwner` both map to `ErrInvalidArgs` as a
best-effort choice (neither operation's own deserializer models `InvalidArgsException` or
any other "bad argument" code -- `DeleteCertificateAuthority` models only
`ConcurrentModificationException`/`InvalidArnException`/`InvalidStateException`/
`ResourceNotFoundException`, `ListCertificateAuthorities` only `InvalidNextTokenException`).
25 existing test assertions across 15 files, asserting the fabricated `InvalidParameterException`
(some via `acmpca.ErrInvalidParameter`, some via the literal wire string), were updated to the
corrected code. 4 new SDK-driven tests were added (`error_code_fixes_test.go`), each confirmed
to fail against the unmodified code before this fix.

### 2026-08-29 constraint-not-honoured sweep (gopherstack-wksw)

New bug class for this campaign: a parameter constraining a result (filter/page-limit)
present in the real Input but not correctly honoured -- distinct from the wire-shape bugs
the 2026-08-20 sweep covered. All 3 collection-returning ops (`ListCertificateAuthorities`,
`ListPermissions`, `ListTags`) re-read against their own `api_op_List*.go` in
`acmpca@v1.50.0`. **1 real bug found and fixed** -- `ListCertificateAuthorities`'s
100-item hard page cap (see its ops entry above for detail). `ListPermissions` and
`ListTags` were re-confirmed clean: both share the same `pkgs/page.New(items, nextToken,
maxItems, defaultMaxItems)` call shape, but neither op's own doc comment documents a
lower-than-requested actual-return ceiling the way `ListCertificateAuthorities`'s does (each
just says "specify the maximum number of items to return" with no "only returns a maximum
of N" caveat), so `page.New`'s plain `limit <= 0 -> defaultLimit` fallback with no upper
clamp is correct behavior for those two, not a second instance of the same bug. This also
confirms the "family is never the unit of truth" rule directly: three ops share one
pagination helper and one `defaultMaxItems` constant, but only one of the three has a
documented ceiling below what a caller can request.

`ListCertificateAuthorities.ResourceOwner` (already fixed by a prior pass, per its own ops
entry) re-verified still correct -- SELF/empty scope to the account, OTHER_ACCOUNTS empty,
anything else rejected.

Test style: real backend method call (`b.ListCertificateAuthorities`), not a hand-built
request, since `MaxResults` already decodes correctly as a plain Go int at the handler --
the bug is entirely in the backend's page-size resolution, the narrow exception this
campaign's brief allows for skipping a full SDK-client round trip. Seeded via
`CreateCertificateAuthority` (105 real CAs, EC key gen, ~30ms total) rather than fabricating
`CertificateAuthority` structs directly, since acmpca has no existing whitebox test file for
that pattern and the real creation path is fast enough here.

### 2026-08-20 re-audit: wrapper-key / nested-shape sweep (zero new wire bugs)

Scope: this pass targeted the wrapper-key/nesting-level/JSON-type/enum-value bug class
specifically (not a full re-audit of state/errors/persist, which the 2026-07-23 pass
already covered in depth). All 23 ops in `GetSupportedOperations()` were enumerated and
cross-checked 1:1 against `ls $(go env GOMODCACHE)/.../acmpca@v1.50.0/api_op_*.go` (23
files, exact match, no drift since the last pass).

**Protocol reconfirmed independently**: `grep -c '^func awsAwsjson11_deserializeOp'
deserializers.go` → 35 (defined and called; JSON-RPC, not the restjson flat-body false-
positive trap the brief warned about — that trap does not apply here, confirmed rather
than assumed).

**Every op's Input/Output struct** (`api_op_*.go`) was read directly and diffed field-by-
field against gopherstack's wire structs in `handler_certificate_authorities.go`,
`handler_certificates.go`, `handler_audit_reports.go`, `handler_ca_policy.go`,
`handler_permissions.go`, `handler_tags.go`. Every wrapper key, nesting level, and JSON
type matched exactly. Every emitted enum value (`CertificateAuthorityStatus`,
`CertificateAuthorityType`, `KeyStorageSecurityStandard`, `CertificateAuthorityUsageMode`,
`CrlType`, `S3ObjectAcl`, `ResourceOwner`, `RevocationReason`, `AuditReportStatus`,
`AuditReportResponseFormat`, `ActionType`) was grepped in `models.go`/`permissions.go` and
compared byte-for-byte against `types/enums.go` — all exact matches, no invented values,
no case mismatches.

**GeneralName** (the 8-member mutually-exclusive union: `DnsName`, `IpAddress`,
`Rfc822Name`, `DirectoryName`, `EdiPartyName`, `OtherName`, `UniformResourceIdentifier`,
`RegisteredId` — confirmed 8, not 9, against `types.go:594-628`) never appears on any
response shape in the real SDK; it exists only inside
`IssueCertificateInput.ApiPassthrough.Extensions.SubjectAlternativeNames`, which
gopherstack never echoes back anywhere. So the "request-only field leaking into a
response" bug class does not apply to `GeneralName` here — verified by grep, not assumed.
On the request side (`generalNameWire`/`decodeGeneralName`, `handler_certificates.go`),
all 8 variants are represented in the wire struct; the 3 Terraform actually uses
(`DnsName`/`IpAddress`/`Rfc822Name`) are implemented, the other 5 are explicitly rejected
with `InvalidArgsException` (corrected gopherstack-r3pr, was the fabricated `InvalidParameterException`)
rather than silently dropped — correct treatment, no change needed.

**Request-only-field-in-response check**: `ApiPassthrough` (the other main
request/response-shared-shape risk named in the brief) is `IssueCertificateInput`-only —
`IssueCertificateOutput` has just `CertificateArn`, confirmed by reading the real
`api_op_IssueCertificate.go` struct directly — and gopherstack's `issueCertificateOutput`
correctly has no `ApiPassthrough`-derived fields. Clean.

**Two new (small, pre-existing) gaps found and disclosed** — see `structural_gaps` above:
`FailureReason`/`FAILED` (the field is correctly never emitted since no CA ever fails;
`EXPIRED` was implemented 2026-10-07), and `CertificateAuthorityConfiguration.CsrExtensions` (silently dropped on
input rather than explicitly rejected like the sibling exotic-field gaps get). Both are
Layer 3 in nature (missing feature depth), surfaced incidentally while diffing
`CertificateAuthority`'s and `CertificateAuthorityConfiguration`'s full field lists against
`types/types.go:160-266`, not from a dedicated Layer-3 hunt.

**Existing tests**: every wire-key assertion in `handler_certificate_authorities_test.go`,
`handler_certificates_test.go`, `handler_tags_test.go`, `handler_permissions_test.go`,
`handler_audit_reports_test.go`, `handler_ca_policy_test.go`, `handler_sdk_route_table_test.go`,
and `api_passthrough_test.go` was spot-checked against the real SDK structs; none assert a
wrong key/nesting/type/value. No test correction was needed this pass (contrast with
redshiftdata's three wrong-key tests the same session).

**Added**: `wire_sdk_roundtrip_test.go` —
`TestDescribeCertificateAuthority_SDKRoundTrip`, this service's first *typed* real-SDK-
client round-trip test (prior coverage was raw-JSON-map assertions via
`handler_*_test.go`'s `doACMPCARequest`, which can't detect a case-sensitive key miss the
way a typed client's deserializer can). It creates a CA with a full
`CertificateAuthorityConfiguration.Subject` and `RevocationConfiguration`
(`CrlConfiguration`+`OcspConfiguration`), describes it back through the real
`acmpcasdk.Client`, and asserts every nested field survived. **Proven meaningful by hand-
revert**: changed `certAuthorityOutput.RevocationConfiguration`'s JSON tag from
`"RevocationConfiguration"` to `"revocationConfiguration"` (lowercase r) — the test failed
exactly as predicted (`ca.RevocationConfiguration` came back `nil` through the real
client, since `awsAwsjson11_deserializeOpDocumentDescribeCertificateAuthorityOutput`'s case
switch is case-sensitive and only matches the capitalized key); reverted, confirmed
`git diff` byte-identical and the test green again.

**last_audit_commit provenance re-checked**: the prior manifest's `last_audit_commit:
1c4ee34e` is dated `Sun Jul 19 14:07:07 2026` (`git show -s --format=%ad`), 4 days before
`last_audit_date: 2026-07-23` — not the days-to-weeks-stale pattern the re-audit protocol
warns about; `git diff 1c4ee34e..<pre-this-pass-HEAD> --stat -- services/acmpca/` showed
~2,658 insertions across 28 files, matching the prior manifest's own extensive "FIXED THIS
PASS" narrative line-for-line. Provenance is genuine, not a copy-paste sha. No prose/header
SDK-version mismatch found (`sdk_module` header says `v1.50.0`; `go.mod` pins the identical
`v1.50.0`; no other version number appears anywhere in this file's prose). Every prior
"FIXED THIS PASS" claim in `ops:` was spot-verified still true by reading the current code
(`RevocationConfiguration` round-trips, `KeyStorageSecurityStandard`/`UsageMode` echo
correctly, `LastStateChangeAt` present, issued-cert ARN uses the decimal serial, etc.) — no
regressions, no stale claims.

### Bugs fixed this pass (real, high-impact)

1. **Issued certificate ARNs embedded the wrong ID.** aws-sdk-go-v2's
   `IssueCertificateOutput` doc comment gives a concrete example ARN ending in
   `.../certificate/286535153982981100925020015808220737245` — that trailing
   number is the certificate's own serial number in decimal. gopherstack instead
   generated an unrelated 16-byte `crypto/rand` ID for that path segment, so
   every issued certificate's ARN was wrong-shaped relative to real AWS (a
   client parsing the ARN to recover the serial, or comparing it against a
   value obtained elsewhere, would get a mismatch). Fixed in
   `certificates.go` (`signAndStoreCertificateLocked`): the ARN is now built
   from `big.Int` decimal formatting of the same hex serial already stored on
   `IssuedCertificate.Serial`.

2. **`ListTagsForCertificateAuthority` was an invented operation** — it does
   not exist anywhere in `aws-sdk-go-v2/service/acmpca` (no
   `api_op_ListTagsForCertificateAuthority.go`; only `ListTags` is real).
   Deleted from `GetSupportedOperations()` and the dispatch switch in
   `handler.go`; a request naming it now correctly gets `InvalidAction` like
   any other unrecognized op, instead of silently succeeding as an alias for
   `ListTags`.

3. **`CertificateAuthority` was missing three real SDK fields entirely**
   (`KeyStorageSecurityStandard`, `UsageMode`, `LastStateChangeAt`) — none of
   the create/describe/list wire shapes carried them at all, which is a gap
   beyond what the prior manifest tracked (that pass's field-diff didn't reach
   these). Added: `KeyStorageSecurityStandard` (validated against the 3-value
   enum, default `FIPS_140_2_LEVEL_3_OR_HIGHER`), `UsageMode` (validated
   against the 2-value enum, default `GENERAL_PURPOSE`, and now enforces the
   real API's 7-day certificate-validity cap for
   `SHORT_LIVED_CERTIFICATE`-mode CAs on `IssueCertificate`), and
   `LastStateChangeAt` (set on every status/certificate-material transition:
   Create, self-sign-activate, Import, Update, Delete, Restore).

4. **`RevocationConfiguration` (CRL/OCSP) was entirely unmodeled** — the
   biggest of the 8 pre-existing gaps. `CreateCertificateAuthority` and
   `UpdateCertificateAuthority` now accept a real `RevocationConfiguration`
   input (validated per the documented constraints: a disabled
   `CrlConfiguration`/`OcspConfiguration` must set only `Enabled=false`; an
   *enabled* `CrlConfiguration` must specify `S3BucketName`; `CrlType` and
   `S3ObjectAcl` are validated against their enums), and
   `DescribeCertificateAuthority`/`ListCertificateAuthorities` now report it
   back — omitting the field entirely when unconfigured, matching how the real
   SDK omits a nil `*types.RevocationConfiguration` rather than emitting an
   empty object. `UpdateCertificateAuthority`'s "omit the field to leave
   existing config unchanged" semantics required a custom `UnmarshalJSON` on
   the wire input type to distinguish "key absent" from "key present with a
   null/zero value", since both unmarshal a Go pointer field to `nil`.

5. **`ApiPassthrough`/`TemplateArn` were both silently ignored** (the two
   prior deferred items). Both are now substantially implemented:
   `TemplateArn` gates `ApiPassthrough` exactly as the real API's doc comment
   describes ("An APIPassthrough or APICSRPassthrough template variant must be
   selected, or else this parameter is ignored"); when gated-in,
   `ApiPassthrough.Subject` (the 6 common X.500 fields + `SerialNumber`) and
   `ApiPassthrough.Extensions` (`KeyUsage`'s 9 bits, `ExtendedKeyUsage` —
   standard types via `crypto/x509` constants where they exist,
   Microsoft/CT-EKU OIDs via `UnknownExtKeyUsage` where they don't, plus
   arbitrary custom OIDs; `SubjectAlternativeNames` for DNS/IP/email;
   `CustomExtensions` via raw `pkix.Extension` passthrough) now really alter
   the signed certificate (see `crypto.go`'s `applyAPIPassthrough`). The
   sub-fields not implemented (`CertificatePolicies`, exotic `ASN1Subject` RDN
   types, exotic `GeneralName` variants) are explicitly **rejected** with
   `InvalidArgsException` (corrected gopherstack-r3pr, was the fabricated
   `InvalidParameterException`) when a caller sets them, rather than silently
   dropped — see `handler_certificates.go`'s `decodeASN1Subject`/
   `decodeExtensions`/`decodeGeneralName`, and parity-principles.md's
   no-silent-gaps rule.

6. **`RestorableUntil` was tracked but never enforced.** A DELETED CA now
   becomes invisible (`ResourceNotFoundException`) to every read path once its
   restoration window passes, and `RestoreCertificateAuthority` correctly
   rejects a restore attempted after the deadline — both via a single choke
   point, `caGet`/`casInRegion` in `store.go`, rather than scattered checks
   across every CA-touching function. This is a lazy read-time filter, not a
   background sweep (see leaks note above): no new goroutine was introduced.

7. **`CreateCertificateAuthority`/`IssueCertificate` `IdempotencyToken` was
   accepted but never deduplicated.** Both now recognize repeated calls
   bearing the same token within a 5-minute window (matching the real API's
   documented behavior) and return the original resource's ARN instead of
   creating a duplicate, via a small `(region, op, token) -> (resourceARN,
   expiresAt)` cache on the backend (`store.go`'s `idempotentResourceARN`/
   `rememberIdempotency`) — deliberately not persisted through Snapshot/Restore,
   since it's a short-lived dedup cache, not durable resource state.

8. **`ListCertificateAuthorities`'s `ResourceOwner` was accepted but
   ignored.** Now validated against the real 2-value enum: `SELF`/empty lists
   this account's CAs (unchanged behavior), `OTHER_ACCOUNTS` returns an empty
   page (no cross-account CA sharing is modeled, so no CA is ever owned by
   another account), and any other value is `InvalidArgsException` (corrected gopherstack-r3pr,
   best-effort -- ListCertificateAuthorities' own deserializer does not model
   InvalidArgsException; was the fabricated `InvalidParameterException`).

9. **`TagCertificateAuthority` never enforced the 50-tag-per-CA limit.** Now
   returns `TooManyTagsException` when tagging would exceed it (checked
   without mutating state first, via `tagCountAfterMerge` in
   `handler_tags.go`).

10. **`ListTags` never paginated.** `MaxResults`/`NextToken` now behave like
    every other list op in this service (`pkgs/page`), instead of always
    returning the full tag set in one page.

11. **`CreatePermission` accepted any `Principal` string.** Now validated to
    be exactly `"acm.amazonaws.com"`, the only value
    `CreatePermissionInput.Principal`'s doc comment says the real API accepts.

12. **CA/audit-report resource IDs used a flat 32-char hex string with no
    dashes.** `newRandomID` now formats the same entropy as a dashed UUID
    (8-4-4-4-12), matching the shape of real ACM PCA resource IDs (see
    `CreateCertificateAuthorityOutput`'s doc comment example).

### Traps for the next auditor (looks-wrong-but-intentional)

- `RevokeCertificate` does **not** check whether CRL/OCSP is enabled on the CA
  before revoking — this was flagged as a gap in the prior manifest under the
  theory that real AWS requires it, but re-reading the real SDK's doc comment
  this pass found no such precondition: CRL/OCSP are described purely as
  optional side-effects of revocation (the CRL gets updated, OCSP responses
  change), never as a requirement for the `RevokeCertificate` call to succeed.
  That prior gap note was a misdiagnosis; no fix was needed.
- `DeleteCertificateAuthority`'s `caStatusCreating` branch (allowed states:
  DISABLED, CREATING, PENDING_CERTIFICATE) is unreachable dead code, not a
  bug: `CreateCertificateAuthority` holds `b.mu.Lock()` for its whole
  duration and always transitions a new CA out of CREATING before releasing
  the lock, so no caller can ever call `DeleteCertificateAuthority` while a
  CA is actually in that status. Consequently the doc comment's "CREATING
  deletions get no restoration period" nuance (`api_op_DeleteCertificateAuthority.go`)
  can never manifest either -- confirmed 2026-09-04, left as-is (gopherstack-5xc).
- `RestorableUntil`-past-deadline CAs are hidden by `caGet`/`casInRegion`
  filtering, not physically deleted from `b.cas`/`b.casByRegion` — see the
  `leaks` note above for why this is an accepted tradeoff, not a regression.
- Outbound blob fields the SDK models as `*string` (e.g.
  `GetCertificate`/`GetCertificateAuthorityCertificate`/`GetCertificateAuthorityCsr`'s
  `Certificate`/`CertificateChain`/`Csr` **output** fields) are intentionally
  plain PEM strings, not base64 — this asymmetry (blob on input, string on
  output) is a real AWS API quirk, confirmed against `deserializers.go`, not a
  gopherstack bug. (Carried over from the prior pass's notes; still accurate.)

### Follow-ups for bd (not fixed — out of scope / lower value this pass)

- `ApiPassthrough.Extensions.CertificatePolicies` (OID/PolicyQualifier ASN.1 encoding).
- `ApiPassthrough.Subject`'s exotic RDN types and `SubjectAlternativeNames`'s exotic
  `GeneralName` variants (both explicitly rejected rather than silently dropped).
- `TemplateArn`'s per-template default X.509 extension profiles (path-length
  constraints, OCSP/code-signing presets) beyond the APIPassthrough-gating behavior.
- `RevocationConfiguration`'s CNAME/S3-bucket-name format validation (RFC2396,
  S3 bucket naming rules) — currently any non-empty string is accepted.
- `CertificateAuthorityStatus`'s `FAILED` value and `CertificateAuthority.FailureReason`
  stay unmodeled (no CA ever fails creation).

## 2026-08-31 Error-envelope sweep (gopherstack-6flj/uox6, errtargetaudit)

`errtargetaudit -dir acmpca` reported 6 class-A findings, all resolving to
3 distinct call sites (`CreatePermission`'s 4 validation checks share one
finding per domain; `DeleteCertificateAuthority`; `ListCertificateAuthorities`).
Verified each against the pinned SDK's own per-op `deserializeOpError`
switch (acmpca@v1.50.0 deserializers.go) — all 3 are real: a
correctly-declared-elsewhere code (`InvalidArgsException`) reaching an
operation whose own switch does not include it.

**No fix applied to any of the three** — recorded, not substituted, per the
no-invented-code rule:

- `CreatePermission` (Principal-required / Principal-must-be-acm.amazonaws.com
  / Actions-required / unsupported-action checks, `permissions.go`): declares
  `InvalidArn`, `InvalidState`, `LimitExceeded`, `PermissionAlreadyExists`,
  `RequestFailed`, `ResourceNotFound` — no validation-shaped exception at all.
- `DeleteCertificateAuthority` (`PermanentDeletionTimeInDays` 7–30 range
  check, `certificate_authorities.go`): declares `ConcurrentModification`,
  `InvalidArn`, `InvalidState`, `ResourceNotFound`. `InvalidArnException`'s
  own doc ("does not refer to an existing resource") does not describe a
  day-count range violation, so it was not substituted despite being the
  closest-sounding declared type.
- `ListCertificateAuthorities` (bad `ResourceOwner` enum value,
  `certificate_authorities.go`): declares only `InvalidNextTokenException`.

All three: no `ValidationException` type exists anywhere in this SDK
module (grepped), so there is no generic fallback either — reason is "the
operation's own model declares no type for this condition", not a
reachability or infrastructure gap.

Gates: `go build ./services/acmpca/...`, `go vet ./...` (repo-wide, clean),
`go test -race -count=1 ./services/acmpca/...` (pass, unchanged assertion
counts), `golangci-lint run ./services/acmpca/...` (0 issues). No code
changed in this pass — comments only.

### 2026-08-31 Error-envelope re-run (gopherstack-uox6, post-reachability-fix)

`errtargetaudit -dir acmpca` re-run after the tool's unreachable-branch
false-positive fix (773bfa8b7): still 6 class-A findings, identical to the
2026-08-31 sweep above (`CreatePermission` x4 sites, `DeleteCertificateAuthority`,
`ListCertificateAuthorities`) -- confirming this service's findings were
never the reachability-defect shape. Not re-derived from scratch: this is
the same previously-recorded refusal (all 3 distinct sites, none fixed, per
the earlier entry's own per-op `deserializeOpError` verification and its
"no `ValidationException` type exists anywhere in this SDK module" finding).
No code changed.

### 2026-09-07 Error-envelope re-run, third confirmation (gopherstack-qrnq, errtargetaudit)

`errtargetaudit` filed 6 fresh class-A findings for acmpca; same 3 call
sites as the two entries above (`CreatePermission` x4 sites,
`DeleteCertificateAuthority`, `ListCertificateAuthorities`), same
`InvalidArgsException` code, same `sentinel reference` mechanism. Re-verified
independently rather than trusting the prior write-up:

- Re-extracted each op's declared set straight from
  `aws-sdk-go-v2/service/acmpca@v1.50.0/deserializers.go`
  (`awk '/deserializeOpError<Op>\(/,/^}/'` + code-string grep):
  `CreatePermission` -> `InvalidArnException, InvalidStateException,
  LimitExceededException, PermissionAlreadyExistsException,
  RequestFailedException, ResourceNotFoundException`;
  `DeleteCertificateAuthority` -> `ConcurrentModificationException,
  InvalidArnException, InvalidStateException, ResourceNotFoundException`;
  `ListCertificateAuthorities` -> `InvalidNextTokenException`. None include
  `InvalidArgsException` (`errors.go`'s `ErrInvalidArgs` sentinel) --
  confirms all 3 findings are real declared-set mismatches, not tool noise.
- Confirmed the two false-positive classes this repeat sweep would most
  likely hit both don't apply: no shared helper with `services/acm/`
  (`acm/` and `acmpca/` import neither package, confirmed by grep -- acmpca's
  parity issue gopherstack-ftkd covered a structurally unrelated SDK
  module) and no handler-level override -- `jsonCreatePermission`,
  `jsonDeleteCA`, `jsonListCAs` (`handler_permissions.go`,
  `handler_certificate_authorities.go`) pass backend errors straight to
  `handleOpError`'s `errors.Is(opErr, ErrInvalidArgs) -> "InvalidArgsException"`
  switch (`handler.go`) with no call-site remap.
- Protocol: awsjson1.1. `handleOpError` writes `{"__type": code, "message":
  ...}` via `writeJSONError` at HTTP 400 (500 only for the unmapped-sentinel
  `InternalFailure` default case) -- confirmed by reading `handler.go`
  directly, not assumed.
- Pre-existing tests (`certificate_authorities_test.go`,
  `list_certificate_authorities_resource_owner_test.go`,
  `permissions_test.go`) already assert `require.ErrorIs(t, err,
  acmpca.ErrInvalidArgs)` for these three call sites -- correct, since
  `ErrInvalidArgs`/`InvalidArgsException` is what the handler actually
  emits and no better code exists; none needed correcting.

**No fix applied** -- unchanged from the two prior entries. This is the
third independent audit pass (`gopherstack-6flj`/`uox6`, then a
reachability re-run, now `gopherstack-qrnq`) to land on the same
conclusion: the operation's own declared error set has no member that
fits the validation failure, so no code substitution is correct. Left as a
landmine (see `permissions.go:26-33`, `certificate_authorities.go:384-389`,
`certificate_authorities.go:427-433`) rather than guessed at a fourth time.

Gates: `go test -race -count=1 ./services/acmpca/...` pass (unchanged
assertion counts, no new tests needed since no behavior changed);
`golangci-lint run services/acmpca/...` 0 issues. `errtargetaudit` re-run
post-pass: still 6 class-A findings, identical sites -- expected, since no
code changed.

## 2026-09-12 (gopherstack-n3zi)

Drove all 15 of this package's typed-coverage-blind ops through a real
`aws-sdk-go-v2/service/acmpca` client for the first time
(`realclient_ca_lifecycle_permissions_test.go`): audit report create+describe, CA
certificate/CSR retrieval, permissions CRUD, resource policy CRUD, CA tags
(Tag/Untag/List), and a delete+restore lifecycle -- all against a ROOT CA,
which this backend auto-self-signs and activates on creation
(newCertificateAuthorityLocked's own doc comment), so no separate Csr/Import
round trip was needed to reach ACTIVE for most subtests. Zero bugs --
confirms the `ops:` table's existing verdicts.

## 2026-09-24: unbounded-map audit (gopherstack parity-sweep)

**leaks:** `idempotency` (store.go/models.go) cached (resourceARN, expiresAt) for
CreateCertificateAuthority/IssueCertificate's documented 5-minute idempotency
window, but `idempotentResourceARN` only checked expiry on read -- nothing ever
deleted an expired entry, so a long-running backend fed unique idempotency tokens
leaked memory forever. Fixed: `rememberIdempotency` now calls
`sweepIdempotencyLocked` to purge expired entries on every write (lazy
prune-on-write, no new goroutine). `idempotency` is deliberately not persisted
(see models.go), so no snapshot change. Regression test:
`TestIdempotency_TTLBoundsMapGrowth` (idempotency_ttl_internal_test.go), proves an
entry is kept and resolves inside the window and is swept/forgotten after it.

## 2026-10-04 (gopherstack-jrfzw multi-region)

acmpca already keys its resources by region; same-named resources in two regions coexist with region-correct ARNs. Proof: `TestRegionIsolation/acmpca`. No code change to the resource store.

## 2026-10-05 errtargetaudit re-triage (gopherstack-3fvxc)

6 findings, the same 3 sites recorded 2026-08-31 (`InvalidArgsException` on CreatePermission, DeleteCertificateAuthority, ListCertificateAuthorities). `InvalidArgsException` is a real ACM PCA code returned for bad arguments although those ops do not model it; no declared code fits, so left unchanged.

### Multi-Region replicas and service-affiliated associations

- UsageMode SERVICE_AFFILIATED with ServiceAffiliation.ServiceAffiliationCode is now accepted (one requires the other: InvalidArgsException) and echoed by DescribeCertificateAuthority. The affiliation code is not checked against a service list, and IssueCertificate is not restricted for these CAs because no API text says how a direct call must fail.
- Associations (Create/Delete/ListCertificateAuthorityAssociations) are stored per Region and CA. Create is idempotent and needs a live service-affiliated CA (otherwise InvalidRequestException, an emulator choice: the docs name no error); Delete of a missing association succeeds as documented; the List response carries ServiceAffiliation. The associated resource is only checked to be an ARN. Associations are dropped when their CA is purged.
- Replicas: the SDK has no create-time multi-Region flag, so any ACTIVE CA that is not itself a replica can be replicated and then reports MultiRegionType PRIMARY (a replica reports REPLICA). A replica is a second CA record in the replica Region with the primary's ARN except the Region, sharing its key and certificate material, ACTIVE on the next read after the CREATING response. Replicas can be described, tagged, issued from and deleted in their own Region; ListCertificateAuthorityReplicas (primary Region only) skips DELETED replicas and sorts by Region. Create fails with ConflictException (CONFLICT in the batch) for a Region that already has a replica, InvalidTagException (INVALID_TAG) for reserved/oversized tags, and OTHER/InvalidRequestException for an invalid Region name or the primary's own Region. LIMIT_EXCEEDED, REQUEST_IN_PROGRESS and REQUEST_TIMED_OUT are never produced: there is no per-Region CA quota and creation is instantaneous. Tags are not copied from the primary and the replica Region is not checked for opt-in enablement. The idempotency token is scoped by primary, Region and token.
