---
# PARITY MANIFEST SCHEMA — copy to services/<svc>/PARITY.md, fill, keep updated.
# Purpose: record audit state so the NEXT audit diffs the delta instead of rescanning.
# Re-audit protocol: `git diff <last_audit_commit>..HEAD -- services/<svc>/` for local drift,
# AND check the SDK module for ops added since sdk_version. Only audit changed/new surface;
# trust rows marked ok whose files are unchanged since last_audit_commit.
service: ses
sdk_module: aws-sdk-go-v2/service/ses@v1.44.0   # version audited against (query-XML, 2010-12-01); verified == go.mod this pass
last_audit_commit: bfdb308be                      # HEAD at audit time (2026-09-19, terraform-coverage
                       # sweep iot-and-ses: VerifyDomainDkim DkimEnabled default fix); prior b1905140e
last_audit_date: 2026-10-12
                       # (ListTemplates default page size, DescribeConfigurationSet attribute gating,
                       # ListCustomVerificationEmailTemplates + ListReceiptRuleSets pagination never
                       # plumbed through the call chain at all) -- see the four rows' notes.
overall: A            # gopherstack-mhnk pass fixed: (1) GetSendStatistics Bounces/Complaints were hardcoded
                       # zero even though the AWS mailbox simulator addresses are a real, documented,
                       # deterministic trigger AWS publishes -- now genuinely reachable; (2) NotificationType
                       # enum unvalidated on Set{IdentityHeadersInNotificationsEnabled,IdentityNotificationTopic}
                       # (silent no-op + 200 for garbage input); (3) EventDestination.MatchingEventTypes
                       # (required member, 8-value enum) completely unvalidated on Create/Update; (4)
                       # ListIdentities IdentityType filter parsed by nothing, always returned every identity.
                       # LimitExceeded/MailFromDomainNotVerified/MaxSendRate/FromArn/TemplateArn re-investigated
                       # per campaign task and confirmed correctly gapped, not silently broken -- see gaps below
                       # for the specific evidence per item (this pass added citations, changed no behavior there).
                       # 2026-09-11 (gopherstack-uve/ssk/nbp): LimitExceededException and
                       # MailFromDomainNotVerifiedException, both listed above as "correctly gapped", are now
                       # FIXED (real code, not fabricated) -- see families.limit_exceeded_enforcement and
                       # families.mail_from_domain_not_verified; the mailbox-simulator quota/label handling
                       # (gopherstack-uve) was also refined -- see families.mailbox_simulator_quota_exemption.
                       # FromArn/TemplateArn/Rejects remain genuinely gapped -- see gaps.
# Per-op or per-op-family status. Values: ok | partial | gap | deferred.
# wire=response/request shape vs SDK; errors=code+HTTP status; state=real mutate/read; persist=in backendSnapshot.
ops:
  PutIdentityPolicy: {wire: ok, errors: ok, state: ok, persist: ok, note: "wire fixed prior pass; this pass added Policy JSON-validity check -> InvalidPolicy (ErrInvalidPolicy), matching real AWS InvalidPolicyException code — was previously accepted unvalidated (no wire error existed for malformed Policy at all)"}
  DeleteIdentityPolicy: {wire: ok, errors: ok, state: ok, persist: ok, note: "wire fixed this pass"}
  SetIdentityDkimEnabled: {wire: ok, errors: ok, state: ok, persist: ok, note: "wire fixed this pass"}
  SetIdentityFeedbackForwardingEnabled: {wire: ok, errors: ok, state: ok, persist: ok, note: "wire fixed this pass"}
  SetIdentityHeadersInNotificationsEnabled: {wire: ok, errors: ok, state: ok, persist: ok, note: "wire fixed prior pass; gopherstack-mhnk pass added NotificationType enum validation (Bounce/Complaint/Delivery only, matching aws-sdk-go-v2/service/ses/types/enums.go NotificationType) -> ValidationError (ErrValidation, previously declared but dead code, now wired into sesErrorCode) — an unrecognised NotificationType previously silently no-op'd and returned 200"}
  SetIdentityMailFromDomain: {wire: ok, errors: ok, state: ok, persist: ok, note: "wire fixed + BehaviorOnMXFailure now accepted/validated/persisted/returned (was silently dropped). gopherstack-nbp (2026-09-11): MailFromDomain must now be a strict subdomain of the identity's own domain -> InvalidParameterValue otherwise, matching api_op_SetIdentityMailFromDomain.go's doc comment ('The MAIL FROM domain must 1) be a subdomain of the verified identity'); see families.mail_from_domain_not_verified."}
  SetIdentityNotificationTopic: {wire: ok, errors: ok, state: ok, persist: ok, note: "wire fixed prior pass; gopherstack-mhnk pass added the same NotificationType enum validation as SetIdentityHeadersInNotificationsEnabled (see its note) -- same silent-no-op-then-200 bug"}
  UpdateReceiptRule: {wire: ok, errors: partial, state: ok, persist: ok, note: "wire fixed prior pass; gopherstack-6xj6 (2026-09-08) added the same required-member validation as CreateReceiptRule (see its note -- both ops share validateReceiptAction/hasPrefixedKey), same errors: partial reasoning (InvalidSnsTopicException/InvalidS3ConfigurationException/InvalidLambdaFunctionException still gapped, cross-service existence checks out of scope). gopherstack-ssk (2026-09-11): now also enforces the actions-per-rule (10) and recipients-per-rule (500) caps -> LimitExceededException; see families.limit_exceeded_enforcement."}
  ReorderReceiptRuleSet: {wire: ok, errors: ok, state: ok, persist: ok, note: "wire fixed this pass"}
  SetReceiptRulePosition: {wire: ok, errors: ok, state: ok, persist: ok, note: "wire fixed this pass"}
  PutConfigurationSetDeliveryOptions: {wire: ok, errors: ok, state: ok, persist: ok, note: "wire fixed this pass"}
  UpdateConfigurationSetEventDestination: {wire: ok, errors: ok, state: ok, persist: ok, note: "wire fixed prior pass; gopherstack-mhnk pass added MatchingEventTypes validation (see CreateConfigurationSetEventDestination note — same fix applied to both ops, they share validateMatchingEventTypes)"}
  UpdateConfigurationSetTrackingOptions: {wire: ok, errors: ok, state: ok, persist: ok, note: "wire fixed this pass"}
  VerifyEmailAddress: {wire: ok, errors: ok, state: ok, persist: ok, note: "confirmed zero-member output shape — no Result wrapper, verified against SDK deserializer (body discarded)"}
  DeleteVerifiedEmailAddress: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateAccountSendingEnabled: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateCustomVerificationEmailTemplate: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateConfigurationSetReputationMetricsEnabled: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateConfigurationSetSendingEnabled: {wire: ok, errors: ok, state: ok, persist: ok}
  SendEmail: {wire: ok, errors: ok, state: ok, persist: ok, note: "prior pass added AccountSendingPausedException + 24h-quota + ConfigurationSetDoesNotExist enforcement; this pass added the ReturnPathArn input member (SendEmailInput.ReturnPathArn), which was silently dropped -- now captured on the stored Email record like the sibling SourceArn/ReturnPath members. gopherstack-nbp (2026-09-11): now calls checkMailFromLocked, which real-code-paths MailFromDomainNotVerifiedException (declared for this op, deserializers.go) -- see families.mail_from_domain_not_verified for why it's unreachable from any real client today."}
  SendRawEmail: {wire: ok, errors: ok, state: ok, persist: ok, note: "delegates to SendEmail, inherits the same fixes; this pass added ReturnPathArn parsing (SendRawEmailInput.ReturnPathArn, confirmed real member via api_op_SendRawEmail.go). gopherstack-x0sl (2026-08-13): fixed -- Destinations (wire key \"Destinations.member.N\", serializers.go:6682-6684 / AddressList array encoding at 4982-4990) was parsed nowhere; recipients came only from the raw message's To: header, silently dropping Bcc-only recipients (Destinations is the documented mechanism for delivering to addresses deliberately absent from the headers, which is exactly how Bcc works). Now: Destinations, when present, is the actual envelope SES delivers to and takes precedence over the headers; each address is classified To/Cc/Bcc by whether it's visible in the raw message's To/Cc header, with anything not visible landing in Bcc. Cc is now also parsed from the header (previously only To was) as a direct consequence. SendRawEmailInput.FromArn remains unhandled -- see gaps. gopherstack-nbp (2026-09-11): inherits checkMailFromLocked via SendEmail -- see that row. gopherstack-n3zi slice 18 (2026-09-12), first ever real-client exercise of this op: RawMessage.Data was never base64-decoded even though the real query-protocol serializer always base64-encodes Blob members (serializers.go: awsAwsquery_serializeDocumentRawMessage) -- every real client's raw message failed to parse (From/Subject/To all silently lost). Fixed with a tolerant decode; op had never worked from a real client before this fix."}
  SendTemplatedEmail: {wire: ok, errors: ok, state: ok, persist: ok, note: "same enforcement added as SendEmail; this pass added ReturnPathArn (see SendEmail note). gopherstack-nbp (2026-09-11): now also calls checkMailFromLocked -- see SendEmail row."}
  SendBulkTemplatedEmail: {wire: ok, errors: ok, state: ok, persist: ok, note: "prior pass fixed ConfigurationSetName/ReplyToAddresses/ReturnPath/SourceArn. This pass: (1) added ReturnPathArn; (2) added DefaultTags and per-destination BulkEmailDestination.ReplacementTags, both real SendBulkTemplatedEmailInput members that were entirely unparsed by the handler (Tags on bulk-send silently vanished) -- ReplacementTags overrides (not merges with) DefaultTags per destination; (3) refactored the backend method's 8-positional-argument signature into SendBulkTemplatedEmailInput (struct, mirrors SendEmailInput/SendTemplatedEmailInput) so future members don't grow the param list further. TemplateArn remains unhandled -- see gaps. gopherstack-nbp (2026-09-11): each destination inherits checkMailFromLocked via sendTemplatedEmailChecked -- see SendEmail row."}
  SendBounce: {wire: ok, errors: ok, state: ok, persist: ok, note: "was a disguised stub (no field validation, no sender-verification check, deterministic fabricated MessageId); now validates BounceSender + BouncedRecipientInfoList as required (matching SendBounceInput), enforces sender verification, real unique MessageId"}
  SendCustomVerificationEmail: {wire: ok, errors: ok, state: ok, persist: ok, note: "was a disguised stub (never checked template existed, never registered/verified the identity, fabricated deterministic MessageId); now validates template + optional ConfigurationSetName, registers+verifies the identity, real unique MessageId"}
  VerifyEmailIdentity: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteIdentity: {wire: ok, errors: ok, state: ok, persist: ok}
  ListIdentities: {wire: ok, errors: ok, state: ok, persist: ok, note: "gopherstack-mhnk pass: IdentityType (EmailAddress/Domain) filter param, confirmed a real optional ListIdentitiesInput member (aws-sdk-go-v2/service/ses/api_op_ListIdentities.go), was parsed by nothing -- silently ignored, always returning every identity. Fixed: filter applied before pagination (matching AWS's NextToken-continuation contract, which requires re-supplying the same IdentityType); an unrecognised IdentityType value now returns ValidationError. Backend signature changed (ListIdentities gained an identityType string param) -- StorageBackend interface and ~7 test call sites updated; no root-package callers exist."}
  GetIdentityVerificationAttributes: {wire: ok, errors: ok, state: ok, persist: ok, note: "entry/key/value map shape verified against SDK deserializer"}
  GetIdentityDkimAttributes: {wire: ok, errors: ok, state: ok, persist: ok}
  GetIdentityMailFromDomainAttributes: {wire: ok, errors: ok, state: ok, persist: ok, note: "BehaviorOnMXFailure now actually reflects the persisted value. gopherstack-r80d batch 24 (2026-08-21): FIXED -- required *string member MailFromDomain (types.IdentityMailFromDomainAttributes, ses@v1.37.4 types/types.go:557-577) was tagged xml omitempty; an identity with no custom MailFrom domain configured (the default state, before SetIdentityMailFromDomain is ever called) decoded it as a nil pointer on a real client instead of a pointer to \"\". BehaviorOnMXFailure's own omitempty was also removed as harmless cleanup (non-pointer enum on the real type, so omitted vs present-empty decode identically -- not a distinguishable bug, unlike MailFromDomain)."}
  GetIdentityNotificationAttributes: {wire: ok, errors: ok, state: ok, persist: ok, note: "gopherstack-r80d batch 24 (2026-08-21): FIXED -- required *string members BounceTopic/ComplaintTopic/DeliveryTopic (types.IdentityNotificationAttributes, ses@v1.37.4 types/types.go) were tagged xml omitempty; an identity with no SNS topic configured for a given notification type (the default state before SetIdentityNotificationTopic is called) decoded each as a nil pointer instead of a pointer to \"\". Also fixed, not part of this cut (HeadersIn* are optional, not required): the xmlNotificationAttributes.HeadersInBounce/HeadersInComplaint/HeadersInDelivery XML tags didn't match the real deserializer's key names (HeadersInBounceNotificationsEnabled/HeadersInComplaintNotificationsEnabled/HeadersInDeliveryNotificationsEnabled, deserializers.go's IdentityNotificationAttributes case-switch) -- these three were always silently dropped by a real client regardless of value, now correctly keyed."}
  GetIdentityPolicies: {wire: ok, errors: ok, state: ok, persist: ok, note: "2026-09-05 pass: PolicyNames is a required member (api_op_GetIdentityPolicies.go: \"This member is required\"; client-side validateOpGetIdentityPoliciesInput also enforces v.PolicyNames != nil) -- gopherstack instead treated an absent/empty PolicyNames as \"return every policy for this identity\", a fabricated mode the real op doesn't have (its own doc even directs callers who don't know the names to call ListIdentityPolicies first). Fixed: empty/nil PolicyNames now returns InvalidParameterValue (ErrInvalidParameter, same convention as this op's own \"Identity is required\" check). Confirmed safe against errtargetaudit: GetIdentityPolicies's own deserializeOpError switch declares only the default case (no typed exceptions at all), so any wire code is passed through as a generic smithy.GenericAPIError verbatim -- unlike the DeleteReceiptRule-class bug, there's no risk of colliding with a real typed exception this op does declare."}
  ListIdentityPolicies: {wire: ok, errors: ok, state: ok, persist: ok}
  VerifyDomainIdentity: {wire: ok, errors: ok, state: ok, persist: ok}
  VerifyDomainDkim: {wire: ok, errors: ok, state: fixed, persist: ok, note: "deterministic tokens per identity, stable across calls. FIXED 2026-09-19 (terraform-coverage sweep, iot-and-ses): never set DkimEnabled -- real GetIdentityDkimAttributesOutput's own doc comment says DkimEnabled's 'default value is true', but a fresh VerifyDomainDkim call left it at its Go zero value (false); confirmed via a real aws_ses_domain_dkim apply (GetIdentityDkimAttributes came back DkimEnabled=false with no way to have set it otherwise). Now sets DkimEnabled=true on both the new- and existing-identity branches."}
  ListVerifiedEmailAddresses: {wire: ok, errors: ok, state: ok, persist: ok}
  GetAccountSendingEnabled: {wire: ok, errors: ok, state: ok, persist: ok}
  GetSendQuota: {wire: ok, errors: ok, state: ok, persist: ok, note: "SentLast24Hours logic factored into sentLast24HoursLocked(), now also used to enforce the quota on send ops"}
  GetSendStatistics: {wire: ok, errors: ok, state: ok, persist: ok, note: "gopherstack-mhnk pass: DeliveryAttempts was already accurate (real sends), but Bounces/Complaints were HARDCODED zero even for sends that would deterministically bounce/complain per real AWS's documented mailbox simulator (bounce@/complaint@/suppressionlist@/success@simulator.amazonses.com — https://docs.aws.amazon.com/ses/latest/dg/send-an-email-from-console.html#send-email-simulator). Fixed: SendEmail/SendTemplatedEmail (and SendRawEmail/SendBulkTemplatedEmail, which delegate to them) now classify recipients against these addresses and set Email.Bounced/Email.Complained; GetSendStatistics buckets these into real Bounces/Complaints counts. Rejects remains 0 — no content/virus-scanning concept exists anywhere in this backend, no documented deterministic trigger exists for it (unlike Bounces/Complaints), so it is left honestly at 0 rather than fabricated. gopherstack-uve (2026-09-11): re-verified against the dev guide's 'Using the mailbox simulator manually' section (fetched live) -- confirmed suppressionlist@ is documented as producing 'a hard bounce as if the recipient's address is on the global suppression list', i.e. genuinely a Bounce, not a Reject (the issue's own premise that it might be a Reject was stale/unverified — it is not); confirmed there is no Reject-triggering simulator address at all (the doc's own 'Testing Reject events' section requires an EICAR antivirus test attachment instead, which needs a content scanner this backend doesn't have — Rejects staying 0 remains correct, not merely undecided). Also added: (1) label support (bounce+label@simulator.amazonses.com behaves like bounce@, per the doc's 'supports labeling' note) via simulatorLocalPart (email_sending.go); (2) simulator-only sends (every recipient a simulator address) are excluded from the 24-hour Max24HourSend quota but remain subject to the per-second MaxSendRate, per the doc's own distinction ('are limited by your account's maximum sending rate, but they don't affect your daily sending quota') — see families.mailbox_simulator_quota_exemption."}
  CreateTemplate: {wire: ok, errors: ok, state: ok, persist: ok, note: "gopherstack-ssk (2026-09-11): enforces the 20,000-templates-per-region cap -> LimitExceededException; see families.limit_exceeded_enforcement."}
  UpdateTemplate: {wire: ok, errors: ok, state: ok, persist: ok}
  GetTemplate: {wire: ok, errors: ok, state: ok, persist: ok}
  ListTemplates: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED (gopherstack wrapper-key sweep, 2026-08-29): MaxItems defaulted to sesDefaultMaxItems (100) when absent -- real ListTemplatesInput.MaxItems documents 10 as its default (own doc comment, api_op_ListTemplates.go) and a distinct 100 cap for oversized requests, both now enforced via listTemplatesDefaultMaxItems/listTemplatesMaxItemsCap (templates.go)."}
  DeleteTemplate: {wire: ok, errors: ok, state: ok, persist: ok}
  TestRenderTemplate: {wire: ok, errors: ok, state: ok, persist: ok, note: "{{key}} substitution against real stored template parts"}
  CreateConfigurationSet: {wire: ok, errors: ok, state: ok, persist: ok, note: "gopherstack-ssk (2026-09-11): enforces the 10,000-configuration-sets cap -> LimitExceededException; see families.limit_exceeded_enforcement."}
  DeleteConfigurationSet: {wire: ok, errors: ok, state: ok, persist: ok, note: "cascades event destinations + tracking options"}
  ListConfigurationSets: {wire: ok, errors: ok, state: ok, persist: ok}
  DescribeConfigurationSet: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED (gopherstack wrapper-key sweep, 2026-08-29): ConfigurationSetAttributeNames (api_op_DescribeConfigurationSet.go: 'A list of configuration set attributes to return') was read by nothing -- EventDestinations/TrackingOptions/DeliveryOptions/ReputationOptions were unconditionally included regardless of what was requested, matching real AWS SES behavior of only returning the attribute groups named in the request. Now gated via parseSESMemberList (handler_configuration_sets.go)."}
  CreateConfigurationSetEventDestination: {wire: ok, errors: ok, state: ok, persist: ok, note: "gopherstack-mhnk pass: EventDestination.MatchingEventTypes is a required member restricted to the 8-value EventType enum (send/reject/bounce/complaint/delivery/open/click/renderingFailure — confirmed required via botocore ses/2010-12-01 service-2.json EventDestination.required, and the enum via aws-sdk-go-v2/service/ses/types/enums.go EventType), but was completely unvalidated: absent, empty, wrong-case (\"Send\"), or nonsense values all succeeded. Added validateMatchingEventTypes (shared with UpdateConfigurationSetEventDestination) -> InvalidParameterValue. Several existing tests/fixtures across this service used capitalized event-type strings (\"Send\"/\"Bounce\") that no real AWS client would ever send (the wire enum is lowercase-only) or omitted MatchingEventTypes entirely; all were corrected to real lowercase values rather than the validation being loosened to accommodate them. gopherstack-ssk (2026-09-11): now also enforces the 10-event-destinations-per-configuration-set cap -> LimitExceededException; see families.limit_exceeded_enforcement."}
  DeleteConfigurationSetEventDestination: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateConfigurationSetTrackingOptions: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteConfigurationSetTrackingOptions: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateCustomVerificationEmailTemplate: {wire: ok, errors: ok, state: ok, persist: ok, note: "gopherstack-ssk (2026-09-11): enforces the 50-custom-verification-templates-per-account cap (dev guide FAQ, quotas.html omits this one) -> LimitExceededException; see families.limit_exceeded_enforcement."}
  DeleteCustomVerificationEmailTemplate: {wire: ok, errors: ok, state: ok, persist: ok}
  GetCustomVerificationEmailTemplate: {wire: ok, errors: ok, state: ok, persist: ok, note: "gopherstack-n3zi slice 18 (2026-09-12): fixed a wrapper-key bug -- response wrapped every field inside a nonexistent CustomVerificationEmailTemplate element; real output is flat. Every field decoded empty on a real client until this pass, first ever real-client exercise of this op."}
  ListCustomVerificationEmailTemplates: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED (gopherstack wrapper-key sweep, 2026-08-29): MaxResults/NextToken were never plumbed through the call chain at all -- handleListCustomVerificationEmailTemplates took no query params and the backend method took none either, so ListCustomVerificationEmailTemplatesOutput.NextToken was always empty and every template was returned in one page regardless of MaxResults. Now paginated (own documented 1-50 range, default+cap 50, api_op_ListCustomVerificationEmailTemplates.go) via page.New (custom_verification.go)."}
  CreateReceiptRuleSet: {wire: ok, errors: ok, state: ok, persist: ok, note: "gopherstack-ssk (2026-09-11): enforces the 40-receipt-rule-sets-per-account cap -> LimitExceededException; see families.limit_exceeded_enforcement."}
  CloneReceiptRuleSet: {wire: ok, errors: ok, state: ok, persist: ok, note: "gopherstack-ssk (2026-09-11): also creates a new rule set, so shares the same 40-per-account cap as CreateReceiptRuleSet."}
  DeleteReceiptRuleSet: {wire: ok, errors: ok, state: ok, persist: ok, note: "BEHAVIOR BUG FIXED this pass: previously allowed deleting the active rule set and silently cleared the active pointer. Real AWS SES explicitly forbids this (\"The currently active rule set cannot be deleted.\", api_op_DeleteReceiptRuleSet.go doc comment) via CannotDeleteException (wire code \"CannotDelete\", confirmed in deserializers.go). Added ErrReceiptRuleSetActive -> CannotDelete; the active pointer is no longer touched by delete and callers must SetActiveReceiptRuleSet to something else (or \"\") first."}
  ListReceiptRuleSets: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED (gopherstack wrapper-key sweep, 2026-08-29): NextToken was never plumbed through the call chain -- handleListReceiptRuleSets took no query params and the backend method took none either, so ListReceiptRuleSetsOutput.NextToken was always empty and every rule set was returned in one page. Now paginated at the real 100-per-page default (own doc comment, api_op_ListReceiptRuleSets.go) via page.New (receipt_rule_sets.go)."}
  DescribeReceiptRuleSet: {wire: ok, errors: ok, state: ok, persist: ok}
  SetActiveReceiptRuleSet: {wire: ok, errors: ok, state: ok, persist: ok}
  DescribeActiveReceiptRuleSet: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateReceiptRule: {wire: ok, errors: partial, state: ok, persist: ok, note: "gopherstack-6xj6 (2026-09-08): added required-member validation for ReceiptAction subtypes (S3Action.BucketName, SNSAction.TopicArn, LambdaAction.FunctionArn, BounceAction.{SmtpReplyCode,Message,Sender}, AddHeaderAction.{HeaderName,HeaderValue} -- all required per ses@v1.37.4 types/types.go / botocore ses/2010-12-01 service-2.json 'required' lists) -> InvalidParameterValue (ErrInvalidParameter, validateReceiptAction in receipt_rules.go). Also fixed a compounding parse-layer bug (handler_receipt_rules.go): parseReceiptActions detected each action type by testing presence of ONE specific subfield -- usually the very field now known to be required, e.g. S3Action detected via BucketName != \"\" -- so an S3Action submitted WITHOUT BucketName was invisible to the parser (not merely unvalidated), and its Type == \"\" sentinel silently terminated the entire Rule.Actions.member.N enumeration loop, dropping every later action in the same rule too. Detection now uses hasPrefixedKey (any key under the action's own namespace), so a malformed action reaches validateReceiptAction instead of vanishing along with its siblings. errors: partial, not ok -- CreateReceiptRule's declared error set (botocore CreateReceiptRule.errors) additionally includes InvalidSnsTopicException/InvalidS3ConfigurationException/InvalidLambdaFunctionException, which real AWS emits only after verifying the referenced SNS topic/S3 bucket/Lambda function actually exists and grants SES permission -- that requires a cross-service existence check (services/sns, services/s3, services/lambda), explicitly out of scope for this pass; left gapped, see the ReceiptAction gaps entry below. gopherstack-ssk (2026-09-11): now also enforces rules-per-rule-set (200), actions-per-rule (10), and recipients-per-rule (500) -> LimitExceededException; see families.limit_exceeded_enforcement."}
  DescribeReceiptRule: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteReceiptRule: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateReceiptFilter: {wire: ok, errors: ok, state: ok, persist: ok, note: "gopherstack-ssk (2026-09-11): enforces the 100-IP-filters-per-account cap -> LimitExceededException; see families.limit_exceeded_enforcement."}
  ListReceiptFilters: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteReceiptFilter: {wire: ok, errors: fixed, state: ok, persist: ok, note: "gopherstack-yatn orphan-code triage FIX: not-found rejection emitted the fabricated FilterDoesNotExist, which exists nowhere in ses@v1.37.4 (deserializers.go's empty error switch for this op) or in botocore's ses/2010-12-01 service-2.json (no \"errors\" key on this op at all -- fewer than sibling DeleteReceiptRule's RuleSetDoesNotExist). Made idempotent (missing filter is now a no-op success) to match this op's own declared error set and the sibling DeleteReceiptRule/DeleteReceiptRuleSet precedent already established in undeclared_delete_errors_test.go. Deleted the now-dead ErrReceiptFilterNotFound sentinel (single raiser). Verified via TestDeleteOps_MissingTarget_Idempotent/receipt_filter (real SDK client) and TestDeleteReceiptFilter_NotFound_IsIdempotent; both pre-existing tests asserting the old 400/FilterDoesNotExist behavior corrected."}
families:
  mailbox_simulator_quota_exemption: {status: ok, note: "gopherstack-uve (2026-09-11): the mailbox simulator's own dev-guide page ('Using the mailbox simulator manually' -> 'Important considerations', fetched live) documents two DISTINCT exemptions that were conflated in the original issue text: simulator sends 'are limited by your account's maximum sending rate, but they don't affect your daily sending quota.' Implemented precisely: Email gained a SimulatorOnly bool (models.go, new omitempty field, additive -- no sesSnapshotVersion bump, see pkgs/persistence/testdata/snapshot_inventory.json), set true when every recipient (To+Cc+Bcc) is a simulator address (allRecipientsAreSimulator, email_sending.go). sentLast24HoursLocked (sending_stats.go) now excludes SimulatorOnly rows -- this feeds BOTH the Max24HourSend enforcement gate (checkAccountAndQuotaLocked) and GetSendQuota's reported SentLast24Hours, so a simulator-only send neither consumes the quota nor can itself be blocked by an already-exhausted one. sentLastSecondLocked deliberately does NOT exclude them -- MaxSendRate still applies, per the doc's own wording. A message mixing a simulator address with a real recipient is treated as an ordinary (quota-consuming) send: the doc's guarantee is scoped to the simulator address itself, not to any message that happens to mention one -- a disclosed simplification, since AWS doesn't document per-recipient accounting within a single message. Also added: simulatorLocalPart (email_sending.go) recognizes the documented label suffix ('supports labeling ... bounce+label1@simulator.amazonses.com') on all 5 simulator addresses, not just exact matches -- previously only exact-match bounce@/suppressionlist@/complaint@ were recognised at all. Re-verified suppressionlist@ against the live doc: it is documented as producing 'a hard bounce ... as if the recipient's address is on the global suppression list' -- a genuine Bounce, not a Reject as the original issue speculated; left unchanged (already correctly bucketed as Bounces before this pass). See GetSendStatistics's own row and the Rejects gap entry (gaps) for what remains unfixed."}
  limit_exceeded_enforcement: {status: ok, note: "gopherstack-ssk (2026-09-11) FIX. Previously LimitExceededException (types/errors.go: ErrorCode() returns unsuffixed 'LimitExceeded') was never returned by any op, despite 9 ops declaring it in their own deserializeOpError switch (aws-sdk-go-v2/service/ses@v1.37.4/deserializers.go, verified per-op by reading each awsAwsquery_deserializeOpError<Op> function body, not assumed from symmetry): CloneReceiptRuleSet, CreateConfigurationSet, CreateConfigurationSetEventDestination, CreateCustomVerificationEmailTemplate, CreateReceiptFilter, CreateReceiptRule, CreateReceiptRuleSet, CreateTemplate, UpdateReceiptRule. Deliberately did NOT enforce a cap on VerifyEmailIdentity/VerifyDomainIdentity (the real 10,000-identities-per-region cap exists per the dev guide FAQ) because neither op's own error switch declares LimitExceededException -- enforcing a cap the SDK's own error model doesn't recognise for that op would itself be a fabrication, per the no-invented-errors rule. Caps and citations (limits.go): receiptRuleSets=40, rulesPerRuleSet=200, actionsPerRule=10, recipientsPerRule=500, receiptFilters=100 (all quotas.html), eventDestinationsPerSet=10 (quotas.html), configurationSets=10000 (quotas.html), emailTemplates=20000 (quotas.html), customVerificationTemplates=50 (quotas.html omits this one entirely -- sourced from the dev guide FAQ instead, creating-identities.html#send-email-verify-address-custom-faq-q1: 'You can create up to 50 custom verification email templates per Amazon SES account.'). All 9 caps are named constants in one place (limits.go) rather than scattered magic numbers, and are overridable per-backend via WithResourceLimits (store.go, ResourceLimits struct) -- the same constructor-option pattern WithEmailTTL already established, survives Reset() via the same configuredEmailTTL-style precedent (configuredLimits) -- so tests exercising the 10,000/20,000-sized caps (limits_test.go) don't create that many real resources. CreateReceiptRule/UpdateReceiptRule additionally enforce the two per-rule sub-limits (actionsPerRule/recipientsPerRule) via a shared validateReceiptRuleLimitsLocked (receipt_rules.go) -- UpdateReceiptRule does NOT re-check rulesPerRuleSet since it replaces an existing rule rather than adding one. One pre-existing test (TestListReceiptRuleSets_Pagination, handler_sdk_roundtrip_test.go) needed WithResourceLimits to raise its cap to 200: it creates 101 rule sets purely to exercise the unrelated 100-per-page pagination boundary, which the real 40-per-account cap would otherwise make unreachable -- a genuine real-AWS inconsistency (you can never fill a 100-item page under a 40-item cap), not a test bug."}
  mail_from_domain_not_verified: {status: ok, note: "gopherstack-nbp (2026-09-11) FIX, two parts. (a) SetIdentityMailFromDomain now enforces 'The MAIL FROM domain must 1) be a subdomain of the verified identity' (api_op_SetIdentityMailFromDomain.go doc comment, ses@v1.37.4) via isStrictSubdomainOf/identityDomain (identities.go) -> InvalidParameterValue for an equal, unrelated, or superdomain value; an empty MailFromDomain (clearing the setting) is exempt, matching the same doc's 'A value of null disables the custom MAIL FROM setting'. (b) checkMailFromLocked (identities.go) is now real code, called from sendEmailLocked/sendTemplatedEmailLocked (and therefore SendRawEmail/SendBulkTemplatedEmail, which delegate to them) after the existing isVerifiedLocked check: when the resolved identity's MailFromStatus is not Success and BehaviorOnMXFail is RejectMessage, it returns ErrMailFromDomainNotVerified (wire code MailFromDomainNotVerifiedException, confirmed declared for all four Send* ops via deserializers.go). This service's identity verification is instant everywhere (VerifyEmailIdentity/VerifyDomainIdentity/VerifyDomainDkim all skip the real Pending window, a deliberate documented convention -- see Notes below) and SetIdentityMailFromDomain follows the same convention (always sets MailFromStatus to Success immediately), so in normal client-driven operation this branch is DEAD CODE -- there is no client-reachable path to a non-Success MailFromStatus, and per the campaign instructions no config flag was invented to create one. It is nonetheless real, tested code, not a stub: TestSendEmail_MailFromDomainNotVerified (mail_from_internal_test.go, package ses -- a white-box test, not an export_test.go export) reaches into b.identities directly (the same internal field-access pattern every other backend method in this package already uses) to force a non-Success status, proving the branch fires correctly and that BehaviorOnMXFailure=UseDefaultValue stays permissive on the same non-Success status. Also refactored: isVerifiedLocked now delegates to a new shared resolveVerifiedIdentityLocked (identities.go) so checkMailFromLocked applies the identical exact-then-domain-fallback identity resolution order -- zero behavior change to isVerifiedLocked itself (traced case-by-case against the original inline logic)."}
  mailbox_simulator_bounces_complaints: {status: ok, note: "gopherstack-mhnk: GetSendStatistics reported real DeliveryAttempts alongside permanently-hardcoded-zero Bounces/Complaints/Rejects -- a statistics call stating a fact (0% bounce rate) it had not established. Investigated whether this backend has any bounce/complaint concept at all: it did not (no SendBounce-to-stats wiring, no simulator addresses recognised anywhere in services/ses or services/sesv2 -- grepped for bounce@/complaint@/success@/suppressionlist@simulator.amazonses.com, zero hits before this pass). AWS's mailbox simulator addresses are the documented, deterministic, real mechanism for this (AWS SES Developer Guide, mailbox simulator page) -- not invented. Fixed: SendEmail/SendTemplatedEmail (recipient union of To/Cc/Bcc) now recognise bounce@/suppressionlist@simulator.amazonses.com -> Email.Bounced and complaint@simulator.amazonses.com -> Email.Complained (both new omitempty Email fields, round-trip through Snapshot/Restore for free per the existing ReturnPathArn precedent, no sesSnapshotVersion bump); GetSendStatistics buckets these into real per-hour Bounces/Complaints counts. success@/ooto@ are recognised as no-ops (correctly non-bouncing/non-complaining) but not otherwise modeled (no delivery-notification or auto-responder concept exists to hang them on). Rejects is NOT fixed -- no publicly documented client-triggerable path to a post-acceptance SES-side rejection exists, and no content/virus-scanning concept exists in this backend to hang one on; left at 0 rather than fabricated (see gaps)."}
  notification_type_enum_validation: {status: ok, note: "gopherstack-mhnk: SetIdentityHeadersInNotificationsEnabled/SetIdentityNotificationTopic both switched on notificationType with no default case -- an unrecognised value (anything other than Bounce/Complaint/Delivery) silently matched nothing and returned 200 success with no state change, more permissive than real AWS SES's NotificationType enum constraint (aws-sdk-go-v2/service/ses/types/enums.go). Added isValidNotificationType, wired to the previously dead-code ErrValidation sentinel (declared in errors.go, never returned or mapped by any wire code before this pass) -> ValidationError, now mapped in sesErrorCode."}
  event_destination_matching_event_types_validation: {status: ok, note: "gopherstack-mhnk: EventDestination.MatchingEventTypes is a required member (botocore ses/2010-12-01 service-2.json: EventDestination.required = [Name, MatchingEventTypes]) restricted to an 8-value enum (send/reject/bounce/complaint/delivery/open/click/renderingFailure, aws-sdk-go-v2/service/ses/types/enums.go EventType) on both CreateConfigurationSetEventDestination and UpdateConfigurationSetEventDestination, but was entirely unvalidated -- absent, empty, and garbage/wrong-case values (several EXISTING tests in this service used \"Send\"/\"Bounce\", which no real lowercase-only AWS wire value ever matches) all silently succeeded. Added validateMatchingEventTypes (shared by both ops) -> InvalidParameterValue for empty or unrecognised entries. Corrected the wrong-case/missing fixtures across event_destinations_test.go, configuration_sets_test.go, persistence_test.go, store_test.go to real lowercase enum values rather than loosening validation to match their prior (incorrect) expectations, per the campaign's do-not-trust-existing-tests directive. Note: this backend still only models an SNS event destination (EventDestination.SNSTopicARN) -- CloudWatchDestination/KinesisFirehoseDestination, and the real \"exactly one destination type\" constraint, are structurally unmodeled; left out of scope for this pass (bd: none filed, tracked here for a future pass)."}
  sns_notification_delivery: {status: ok, note: "gopherstack-y6rv FIXED. Configuration-set EventDestinations and identity notification topics (SetIdentityNotificationTopic) were validated/stored/returned but never published to over SNS. Added an SNSPublisher interface (services/ses/interfaces.go, same PublishToTopic(topicARN, message string) error shape as cloudwatch's) + SetSNSPublisher (store.go), wired in internal/app/cli.go's wireSESSNS (SES x SNS, alongside the other 5 SNSPublisher call sites: cloudwatch/eventbridge/pipes/s3/scheduler). SendEmail/SendTemplatedEmail (and their SendRawEmail/SendBulkTemplatedEmail delegates) now, after appending the Email record, publish exactly one notification per send: Bounce/Complaint per classifySimulatedRecipients (see mailbox_simulator_bounces_complaints), otherwise Delivery. SDK-VERIFIED pieces: EventDestination.SNSTopicARN/MatchingEventTypes (models.go, already validated -- see event_destination_matching_event_types_validation) and IdentityRecord.BounceTopic/ComplaintTopic/DeliveryTopic (GetIdentityNotificationAttributes-backed, see that row) gate which topics receive a publish; no new SDK-facing wire shape was touched. DOCUMENTATION-SOURCED, NOT SDK-verified (disclosed both here and in notifications.go's doc comments): the SNS notification JSON payload itself (notificationType/eventType, mail.{timestamp,messageId,source,destination}, bounce.{bounceType,bounceSubType,bouncedRecipients[].emailAddress}, complaint.complainedRecipients[].emailAddress, delivery.{timestamp,recipients}) is sourced verbatim from the AWS SES Developer Guide (https://docs.aws.amazon.com/ses/latest/dg/notification-contents.html) -- SNS notification bodies are consumed by SNS subscribers, never decoded by the ses SDK client, so no pinned aws-sdk-go-v2 type exists to verify field names against; this is the documentation-sourced exception this campaign has already accepted elsewhere (CloudFormation EmptyOnDelete, CloudTrail log-file key layout, Athena query-result object). Kept deliberately minimal per that precedent: only fields every documented example includes are modeled (headers, DSN diagnostics, feedback-report fields, sourceArn/sourceIp/sendingAccountId, processingTimeMillis/smtpResponse/reportingMTA/remoteMtaIp are omitted, not fabricated); bounceType/bounceSubType are always the doc's \"Permanent\"/\"General\" hard-bounce values since classifySimulatedRecipients does not distinguish subtypes; the doc's explicit eventType-vs-notificationType top-level field distinction (\"If you set up event publishing, this field is named eventType\") is honoured -- identity topics use notificationType, configuration-set event destinations use eventType. The identity notification-topic lookup is an exact match on the From address (unlike isVerifiedLocked, no fallback to a verified domain identity) -- a disclosed simplification, not SDK-relevant. An unwired SNSPublisher (SetSNSPublisher never called, matching ~150 services' unwired-hook norm) is a silent no-op, proven by TestSendEmail_NoSNSPublisherWired_StaysPermissive (notifications_test.go)."}
  list_identities_identity_type_filter: {status: ok, note: "gopherstack-mhnk: ListIdentitiesInput.IdentityType (EmailAddress|Domain, aws-sdk-go-v2/service/ses/api_op_ListIdentities.go) was parsed by nothing in handleListIdentities -- always returned every identity regardless of the filter, more permissive than real AWS. Fixed: ListIdentities backend signature gained an identityType parameter (filter applied pre-pagination, matching AWS's own doc note that NextToken continuation requires re-supplying the same IdentityType used in the original call); an unrecognised IdentityType value now returns ValidationError. StorageBackend interface and all in-repo test call sites updated (~7 sites, all within services/ses -- confirmed no root-package caller via grep, go vet . at repo root passes)."}
  void_result_ops: {status: ok, note: "SEVERE FIX — 13 void-result ops (PutIdentityPolicy, DeleteIdentityPolicy, SetIdentityDkimEnabled, SetIdentityFeedbackForwardingEnabled, SetIdentityHeadersInNotificationsEnabled, SetIdentityMailFromDomain, SetIdentityNotificationTopic, UpdateReceiptRule, ReorderReceiptRuleSet, SetReceiptRulePosition, PutConfigurationSetDeliveryOptions, UpdateConfigurationSetEventDestination, UpdateConfigurationSetTrackingOptions) emitted a literal '<*Result></*Result>' XML element (a hardcoded xml:\"*Result\" tag on a struct{} field is not a Go/encoding-xml templating mechanism — it marshals as a literal element named '*Result'). Real aws-sdk-go-v2 client deserializers call decoder.GetElement(\"<Action>Result\") before parsing the body; the mismatched wrapper caused every real AWS SDK client to fail with a client-side DeserializationError even though the emulator's backend mutation succeeded — i.e. these 19 ops were unusable from a real SDK despite passing this repo's own unit tests. Fixed by replacing the generic emptyResponse.Result struct{} field with a nested emptyResult{XMLName xml.Name} whose name is set per-op at construction (newEmptyResponseWithResult for the 13 ops verified via the SDK deserializer to require a <Action>Result wrapper; newEmptyResponse — no wrapper — for the other 6 ops (VerifyEmailAddress, DeleteVerifiedEmailAddress, UpdateAccountSendingEnabled, UpdateCustomVerificationEmailTemplate, UpdateConfigurationSetReputationMetricsEnabled, UpdateConfigurationSetSendingEnabled) whose real output shape has zero members, so the SDK deserializer never looks for a Result element at all — confirmed by reading both deserializers.go code paths line-by-line, not guessing)."}
  account_sending_paused: {status: ok, note: "UpdateAccountSendingEnabled(false)/GetAccountSendingEnabled were stored/toggled/persisted but never enforced anywhere — a paused account could still send unboundedly. Added ErrAccountSendingPaused -> AccountSendingPausedException (exact code, verified against aws-sdk-go-v2/service/ses/types/errors.go), enforced in checkSendingAllowedLocked (shared by SendEmail/SendTemplatedEmail/SendRawEmail/SendBulkTemplatedEmail)."}
  send_quota_enforcement: {status: ok, note: "GetSendQuota advertised Max24HourSend=200 (the real AWS SES sandbox default) but nothing enforced it — accounts could send arbitrarily many emails despite reporting a 200/24h cap. Added enforcement in checkSendingAllowedLocked using the same sentLast24HoursLocked() counting logic GetSendQuota already used (factored out, not duplicated). FIXED 2026-09-11 (gopherstack-a6y): MaxSendRate (1 msg/sec) is now also enforced, via the same maxSendRate constant GetSendQuota reports (checkSendRateLocked, sentInWindowLocked(time.Second) -- shares the sliding-window helper sentLast24HoursLocked already used, just parameterized on window duration; no new persisted or transient state, no injected clock -- the window is derived from b.emails' own Timestamp, same source of truth as Max24HourSend). Deliberate design choice, not a gap: the rate check runs once per SendEmail/SendTemplatedEmail/SendRawEmail call, but SendBulkTemplatedEmail checks it exactly ONCE per call (not once per destination) -- real AWS returns a per-destination BulkEmailStatus (including a dedicated AccountThrottled value, ses@v1.37.4/types/enums.go:61) rather than failing an entire bulk request over one rate-limited destination, and this backend's SendBulkTemplatedEmailOutput doesn't model that per-destination status shape (pre-existing gap, not introduced here) -- so throttling per destination inside one bulk call would incorrectly fail legitimate multi-destination requests this backend can't otherwise partially-report. Each destination still separately consumes the 24-hour quota, unchanged. Error shape: HTTP 400, code \"Throttling\", message \"Maximum sending rate exceeded.\" verbatim (no typed exception exists for this in ses@v1.37.4/types/errors.go -- confirmed absent -- so this follows https://docs.aws.amazon.com/ses/latest/dg/manage-sending-quotas.html's documented generic error code, the same treatment this backend already gives other untyped SES errors)."}
  config_set_existence_validation: {status: ok, note: "ConfigurationSetName was accepted and stored on the Email record by SendEmail/SendTemplatedEmail/SendBulkTemplatedEmail but never validated to exist — real AWS SES returns ConfigurationSetDoesNotExist for an unknown name. Fixed via the same checkSendingAllowedLocked helper; SendBulkTemplatedEmail additionally gained ReplyToAddresses/ReturnPath/SourceArn plumbing it was silently dropping."}
  identity_dkim_notification_ops: {status: ok, note: "reviewed GetIdentity{Dkim,MailFromDomain,Notification}Attributes + Set* counterparts; all read/write real per-identity state under the coarse lock; no stubs found beyond the BehaviorOnMXFailure gap (fixed)."}
  receipt_rules_filters: {status: ok, note: "reviewed CRUD + ordering (CreateReceiptRule after=, ReorderReceiptRuleSet, SetReceiptRulePosition) — real slice manipulation, deep-copies on read to prevent aliasing, verified index math by tracing each function; no bugs found."}
  templates_rendering: {status: ok, note: "{{key}} substitution verified against templated_render_test.go table cases; TemplateData JSON parse errors correctly surfaced as InvalidParameterValue; SendBulkTemplatedEmail default/replacement merge semantics verified (replacement overrides default per-destination)."}
  persistence_janitor: {status: ok, note: "Snapshot/Restore cover every map (identities, templates, configSets, receiptRuleSets, receiptFilters, eventDestinations, trackingOptions, customVerifTemplates, policies) with correct deep-copies; Restore re-applies the TTL/maxRetainedEmails bound immediately; janitor uses pkgs/worker ticker + lockmetrics coarse lock; no goroutine or map leaks found. This pass: confirmed the new Email.ReturnPathArn field round-trips through Snapshot/Restore for free (Email is JSON-encoded directly in backendSnapshot.Emails, no DTO to update, no sesSnapshotVersion bump needed for an additive omitempty field)."}
  invented_error_removed: {status: ok, note: "ErrIdentityNotFound (\"IdentityNotFound\") was DEAD CODE -- defined in errors.go and mapped to wire code \"NoSuchEntity\" in handler.go's sesErrorCode, but never returned by any backend method (grepped every source file; zero call sites). Worse, \"NoSuchEntity\" is not a real SES v1 error code at all -- confirmed by enumerating every case in aws-sdk-go-v2/service/ses/deserializers.go's error-code switch (72-op full list), which has no such entry; IAM has NoSuchEntity, SES does not. Deleted both the sentinel and the wire mapping per the no-invented-errors rule."}
  tracking_options_error_code_wire_bug: {status: ok, note: "SEVERE FIX -- gopherstack sent wire error codes \"TrackingOptionsDoesNotExist\" / \"TrackingOptionsAlreadyExists\" for CreateConfigurationSetTrackingOptions/DeleteConfigurationSetTrackingOptions/UpdateConfigurationSetTrackingOptions failures. Real AWS SES's TrackingOptions{DoesNotExist,AlreadyExists}Exception.ErrorCode() (types/errors.go) returns the Exception-suffixed forms (\"TrackingOptionsDoesNotExistException\" / \"TrackingOptionsAlreadyExistsException\") -- confirmed against deserializers.go's `strings.EqualFold(\"TrackingOptionsDoesNotExistException\", errorCode)` case, the only match real SDK clients recognize. Every sibling *DoesNotExist/*AlreadyExists error in this service omits the suffix, which is why this one was missed by symmetry-based review; it is a genuine SDK-model asymmetry, not a copy-paste target. A real AWS SDK client hitting the old unsuffixed code would fail typed-exception matching and fall back to a generic error. Fixed both the sentinel error strings (errors.go) and the wire mapping (handler.go)."}
  putidentitypolicy_policy_validation: {status: ok, note: "PutIdentityPolicy accepted any string (including empty) as Policy with no validation. Real SES requires Policy as a required, well-formed-JSON member and returns InvalidPolicyException (wire code \"InvalidPolicy\", confirmed in deserializers.go) for malformed input. Added json.Valid() check -> ErrInvalidPolicy; this backend still does not evaluate policy semantics (no sending-authorization enforcement exists anywhere in this emulator, consistent with SourceArn/ReturnPathArn being stored-but-unenforced elsewhere), only well-formedness."}
  receipt_action_sqs_removed: {status: ok, note: "gopherstack-brmq (2026-09-08) FIX: removed the fabricated SQS receipt action (ReceiptActionTypeSQS, xmlSQSAction, the Rule.Actions.member.N.SqsAction.{QueueArn,TopicArn} parser branch, and the receiptActionToXML serialization case) -- ses@v1.37.4's types.ReceiptAction union has exactly 8 members (AddHeaderAction/BounceAction/ConnectAction/LambdaAction/S3Action/SNSAction/StopAction/WorkmailAction) and none is SQS; a case-insensitive search for 'sqsaction' across the whole pinned SDK module returns nothing, so no real client could ever send or receive this shape. CreateReceiptRule/UpdateReceiptRule now silently drop an SqsAction submission (same as any other unrecognized action key, e.g. WorkmailAction/ConnectAction today) instead of accepting and round-tripping it. ReceiptAction.SQSQueueARN/SQSTopicARN struct fields were deliberately left in place (models.go), now dead code documented as vestigial: removing them would change backendSnapshot's persisted shape (confirmed present in pkgs/persistence/testdata/snapshot_inventory.json) without a version bump being warranted for a P2 cleanup of an inert, unreachable-from-any-real-client shape -- sesSnapshotVersion was NOT bumped. Verified via TestSnapshotVersionGuard (0 ses violations after the change) and TestReceiptActionSQS_NotAWireShape (neutered pre-fix: produced `<SqsAction><QueueArn>...` in the DescribeReceiptRule XML body). One pre-existing test, TestReceiptActionToXML_AllTypes's \"sqs_action\" subtest, asserted the fabrication round-tripped through CreateReceiptRule->DescribeReceiptRule (wantContains: \"QueueArn\") -- removed, not weakened: it was asserting behavior that shouldn't exist. WorkmailAction/ConnectAction (real union members gopherstack does not model) are out of scope for this fix -- see gaps."}
  required_output_members_r80d: {status: ok, note: "gopherstack-r80d batch 24 (2026-08-21): swept all 13 required-output-member ops (13 required fields per cmd/requiredoutputfields, module `ses` not `sesv2` -- sesv2 already settled batch 21, separate module/version). Cross-referenced every domain struct reachable through those ops against ses@v1.37.4/types/types.go's own required-member annotations (31 structs carry at least one, mostly request-side action types): the 4 Get*Attributes ops (Dkim/MailFromDomain/Notification/Verification) each wrap a map to one of these domain structs one level deeper than the flat op-level scan sees. Found 2 findings / 4 member-level fixes, both the dominant 'required member tagged omitempty in a reachable zero state' class -- see GetIdentityMailFromDomainAttributes/GetIdentityNotificationAttributes rows above. All other required members (ConfigurationSet.Name, ReceiptRule.Name, EventDestination.Name/MatchingEventTypes, MessageId across all Send* ops, DkimTokens, VerificationToken, PolicyNames/Identities lists) confirmed always emitted unconditionally, no omitempty on a required member left. DkimEnabled/DkimVerificationStatus/VerificationStatus/ForwardingEnabled are non-pointer required members on the real SDK type -- omitted vs present-empty decode identically for those, so no bug is even possible there regardless of tagging; none carried omitempty anyway. Proven via real aws-sdk-go-v2/service/ses client round trips (wire_output_required_r80d_test.go), hand-reverted/confirmed-failing/restored, md5sum-verified byte-identical."}
gaps: []
items_still_open: []
structural_gaps:
  - "GetSendStatistics Rejects is always 0: AWS rejects only via virus scan and there is no content scanner."
  - "SendRawEmail FromArn and SendTemplatedEmail/SendBulkTemplatedEmail TemplateArn are accepted but not acted on: no cross-account identity/policy/template model, and the SDK models no format to validate."
  - "SendBounce is addressed to the bounced recipients: there is no inbound mailbox to resolve the original sender or OriginalMessageId."
deferred:                 # consciously not audited this pass (scope) — next pass targets
  - "services/sesv2/ — separate REST-JSON service, out of scope this pass per task constraints (bd: gopherstack-029)"
leaks: {status: clean, note: "janitor sweep uses pkgs/worker.Group ticker with proper ctx cancellation via WithJanitor/StartWorker/Shutdown; sweepExpiredEmails is O(k) amortized (slice prefix trim, not full rescan); emailsByID map kept in sync on every eviction path (appendEmailLocked cap-eviction, sweepExpiredEmails, Restore pruning); maxRetainedEmails (10000) bounds the emails slice; no unbounded identity/template/config-set/receipt-rule maps found (all are keyed by caller-supplied names with no synthetic churn); no goroutines leaked outside the single janitor ticker."}
---

## Notes

**2026-10-18 inbound SMTP (gopherstack-49qct.17):** opt-in listener (`--ses-inbound-enabled`, `--ses-inbound-addr` default 127.0.0.1:2525, `--ses-inbound-max-size`) accepts EHLO/MAIL/RCPT/DATA/STARTTLS (self-signed cert), refuses unverified recipients or ones no enabled rule of the active set matches (550), and applies receipt IP filters (most specific CIDR wins, block wins ties). Matching rules run in order against the recipients they match: AddHeader, S3 (key `prefix/messageId`, then TopicArn notification), SNS (UTF-8/Base64 `content`), Lambda (Event or RequestResponse with STOP_RULE/STOP_RULE_SET/CONTINUE dispositions), Bounce (SMTP rejection with the rule's code), Stop. Notification JSON follows the SES receipt-notification doc shape (documentation-sourced, not SDK-verified). TlsPolicy=Require rules match only after STARTTLS;  Accepted messages are kept in a bounded in-memory log (`ListInboundMessages`), not persisted. **2026-10-19 (gopherstack-49qct.31):** Bounce action also records an RFC 3464 multipart/report DSN (From the action Sender, To the envelope sender; relayed when an SMTP relay is configured). spf/dkim/dmarc verdicts are computed from TXT records (`InboundTXTResolver`; the app wires Route 53 hosted zones): SPF on the MAIL FROM domain and client IP, DKIM rsa-sha256/ed25519-sha256 with simple/relaxed canonicalization, DMARC alignment (adkim/aspf) with `dmarcPolicy` in the payload; p=reject plus DMARC FAIL refuses the message with 550 5.7.1. No resolver or no record gives GRAY. S3 actions with KmsKeyArn envelope-encrypt (KMS data key, AES-256-GCM) and set the S3 encryption-client v2 metadata (x-amz-key-v2, x-amz-iv, x-amz-matdesc with aws:ses:message-id and aws:ses:rule-name, x-amz-cek-alg, x-amz-wrap-alg); without a KMS backend the action errors rather than storing plaintext. `SES_INBOUND_REGIONS=region=host:port,...` starts extra listeners that run that region's active rule set. Code: `inbound*.go`; S3/Lambda wiring in `internal/app/ses_inbound.go`.

**2026-10-12 deep realism pass:** `Template.HtmlPart` (the SDK wire key) was read as `Template.HTMLPart`, so CreateTemplate/UpdateTemplate silently dropped the HTML body; friendly-from sources (`Alice <a@example.com>`, also SendRawEmail's From header) failed identity verification (now compared on the bare address); configuration-set SNS event destinations published a lowercase `eventType`, no `Send` event, and no `mail.tags`/`sendingAccountId` (now `Send`/`Delivery`/`Bounce`/`Complaint` per the SES developer guide event examples). Tests: deep_flows_sdk_test.go. Lenient: the sandbox rule that recipients must be verified is not enforced (would reject most in-repo senders); a missing template variable renders the literal `{{var}}` rather than a MissingRenderingAttribute failure; CloudWatch/Firehose/EventBridge destinations are not delivered in v1.

- 2026-10-01: receipt actions now round-trip WorkmailAction, ConnectAction, LambdaAction.InvocationType, SNSAction.Encoding and S3Action.IamRoleArn/KmsKeyArn (previously dropped).

### 2026-09-19 (terraform-coverage sweep, iot-and-ses)

VerifyDomainDkim never set DkimEnabled (real default is true per the SDK's own doc
comment); found via a real `aws_ses_domain_dkim` terraform apply, fixed.

### 2026-09-18 (gopherstack-xhu2t reqfielddiff tier-1 sweep)

2 tier-1 undeclared request fields, both recorded as a missing feature, 0 fixed: `SendBounce.Explanation`
and `.MessageDsn` are accepted-then-silently-dropped, but SendBounce's own backend method stores no
bounce-message content at all (no email/message record, unlike SendEmail), so there is nothing for
either field to alter -- see items_still_open. tier1 count 2 -> 2 (structural, not code changes).

**Protocol**: SES v1, AWS query-XML protocol (`Version=2010-12-01`, `Action=<Op>` form-encoded
POST, XML response). A separate `services/sesv2/` exists implementing the modern SESv2
REST-JSON API — that is a **different wire protocol and separate audit surface**, deliberately
out of scope this pass (see `deferred`, bd: gopherstack-029).

**The `emptyResponse` XMLName trick is legitimate, not a bug pattern to flag.** Both the outer
`emptyResponse.XMLName xml.Name` (no tag) and the new `emptyResult.XMLName xml.Name` (no tag)
rely on a real `encoding/xml` behavior: when a struct's `XMLName xml.Name` field has **no**
tag (or an empty tag string), `xml.Marshal` uses the runtime value stored in that field as the
element name, rather than requiring a hardcoded tag. This is different from the bug class
called out in `.claude/memories/parity-principles.md` ("a hardcoded `xml:"StubResponse"`
XMLName tag silently overriding every runtime root") — that bug is a **non-empty** literal tag
clobbering the runtime value; an **empty** tag correctly defers to the runtime value. Don't
re-flag `newEmptyResponseWithResult`/`newEmptyResponse` as suspicious; they were specifically
verified against `aws-sdk-go-v2/service/ses/deserializers.go` (see `families.void_result_ops`).

**Which void-result ops need a `<Action>Result` wrapper vs. none at all is NOT a style choice
— it's determined by the real AWS SES service model.** Ops whose output shape has at least a
theoretical member (even if none are ever populated in this emulator) always get a
`<Action>Result>` wrapper in the real wire format, and the generated SDK client's
deserializer explicitly calls `decoder.GetElement("<Action>Result")`. Ops whose output shape
has **zero members at all** skip body parsing entirely on the client (`io.Copy(io.Discard,
response.Body)`), and real AWS omits the wrapper. The 6 no-wrapper ops found this pass
(`VerifyEmailAddress`, `DeleteVerifiedEmailAddress`, `UpdateAccountSendingEnabled`,
`UpdateCustomVerificationEmailTemplate`, `UpdateConfigurationSetReputationMetricsEnabled`,
`UpdateConfigurationSetSendingEnabled`) were confirmed by reading the corresponding
`awsAwsquery_deserializeOp<Action>` function bodies in the SDK, not guessed from symmetry.
If a new void-result op is added, check the SDK deserializer for a `GetElement(...)` call
before assuming a wrapper is needed.

**Instant-verification is a deliberate, consistent design convention across this entire
service**, not a bug: `VerifyEmailIdentity`, `VerifyDomainIdentity`, `VerifyDomainDkim`,
`SetIdentityMailFromDomain`, and (as of this pass) `SendCustomVerificationEmail` all mark
their target `Success`/`Verified` immediately rather than modeling AWS's real
Pending-until-DNS/click-through window. Don't "fix" any one of these in isolation to add a
Pending state — that would make it *inconsistent* with the rest of the service. If a future
pass wants real Pending-window simulation, it should be applied uniformly across all of
these, as a deliberate feature, not a bug fix.

**AWS SES sandbox defaults are already correct constants in this codebase**:
`maxSendQuota24Hours = 200` and `maxSendRate = 1` match the real default SES sandbox
quota/rate for a fresh account. This pass didn't invent numbers to enforce — it wired the
*already-correct* advertised quota value into actual enforcement.

**2026-07-23 pass**: this was an independent field-diff against
`aws-sdk-go-v2/service/ses@v1.34.20` source directly (types/errors.go, deserializers.go,
api_op_*.go structs), not a trust of the prior pass's `ok` markings, per campaign
instructions. Found and fixed: (1) a dead, invented error code (`ErrIdentityNotFound` /
`"NoSuchEntity"` -- never returned by any backend method, and `"NoSuchEntity"` is not a
real SES error at all); (2) a wire error-code bug affecting real SDK clients
(`TrackingOptions{DoesNotExist,AlreadyExists}` sent without the required `Exception`
suffix real AWS uses for just these two error types, unlike every sibling error in this
service); (3) a missing AWS restriction (`DeleteReceiptRuleSet` allowed deleting the
active rule set instead of rejecting with `CannotDeleteException`); (4) silently-dropped
request members across `SendEmail`/`SendTemplatedEmail`/`SendRawEmail`/
`SendBulkTemplatedEmail` (`ReturnPathArn`, and for bulk-send specifically `DefaultTags`
+ per-destination `ReplacementTags`, which the handler never parsed at all); (5) no
JSON-validity check on `PutIdentityPolicy`'s `Policy` member (`InvalidPolicyException`
now enforced). `git` commands are off-limits for this campaign task; `last_audit_commit`
above was intentionally left unchanged rather than updated with an unverifiable value
(one read-only `git rev-parse` was run in error mid-pass — flagged, not repeated).

**Test-only `AppendEmailForTest` helper** (`export_test.go`) was added because the new 24h
send-quota enforcement is incompatible with the pre-existing retention/eviction-cap tests
that send `maxRetainedEmails+N` (10000+) emails through `SendEmail` in a loop to exercise
`appendEmailLocked`'s eviction path — a real account would never accumulate 10000 sends
within a 200/day quota. `AppendEmailForTest` calls the same internal `appendEmailLocked` path
`SendEmail` uses (so eviction/O(1)-map-sync is still exercised for real) while bypassing the
business-rule preconditions (verification, quota, account-paused) that are orthogonal to what
those specific tests assert. Don't be alarmed seeing it used for high-volume tests instead of
`SendEmail` — that's intentional now, not a regression.

**2026-08-22 (gopherstack-ifzn) -- RouteMatcher swallowed a body-read failure as a 404,
masking Handler()'s already-typed InternalFailure**: same shape as autoscaling's entry
(see that entry or gopherstack-3a8t for the full survey/rationale). `RouteMatcher` now
falls back to `service.MatchesUserAgentMarker(r.Header, "api/ses")` (verified against the
pinned `ses@v1.37.4/api_client.go:638` `AddSDKAgentKeyValue` call) only on the `ReadBody`
failure branch, leaving the existing `Version`+`Action` matching untouched. Migrated
`ExtractOperation`/`ExtractResource`/`Handler()` off `r.ParseForm()` onto
`httputils.ReadBody`+`url.ParseQuery`, per the docdb/neptune precedent (gopherstack-bahs).
Proof: `TestHandler_OversizedBodySurfacesInternalFailure` in `handler_oversized_body_test.go`
drives a real SES SDK client through `service.NewRegistry`/`service.NewServiceRouter`,
confirmed failing pre-fix with `UnknownError`; passes now with `InternalFailure`.
`TestHandler_NormalSizedBodyStillRoutes` is the regression guard. Gates: `go build`,
`go vet`, `gofmt -l` (clean), `go test -race ./services/ses/...` (pass),
`golangci-lint run ./services/ses/...` (0 issues).

### 2026-08-31 (response-element-naming re-verification, gopherstack-uox6 trigger)

Triggered by the rds `DBParameterGroups` bug (`e2a4d084a`): a response list whose
per-item XML wrapper was named for the wrong type, decoding empty for every real
client. ses already found and fixed the same *class* of bug on the 2026-08-29 sweep
(the `<*Result></*Result>` literal-tag void-response wrapper, see `void_result_ops`
above) -- that was a scalar envelope-naming bug, not a list one, so it doesn't cover
the list-wrapper axis specifically. Re-checked that axis here.

Checked `SendBulkTemplatedEmail`'s response, the one op in this service whose output
carries a list of per-item structs (`BulkEmailDestinationStatus`, one entry per
destination) rather than a flat collection of scalars or a map -- the shape closest to
rds's bug. `aws-sdk-go-v2/service/ses@v1.37.4` (matches `go.mod`)
`awsAwsquery_deserializeDocumentBulkEmailDestinationStatusList`
(deserializers.go:9728) matches `strings.EqualFold("member", t.Name.Local)`, i.e. the
generic wrapper, not a custom name; `handler_email_sending.go`'s `xmlBulkStatusList`
emits `xml:"member"` per item -- correct. Per-item fields
(`awsAwsquery_deserializeDocumentBulkEmailDestinationStatus`, deserializers.go:9653:
`MessageId`, `Status`, `Error`) match `xmlBulkEmailDestStatus{MessageID, Status}`
exactly; `Error` is genuinely never populated by this backend (SES send failures are
modeled as an early-return, not a per-destination error field) -- a real-but-unobservable
gap, recorded not fixed. No `*StatusList` shape (rds's specific pattern) exists
elsewhere in this service's deserializers -- confirmed by grep, only the one match
above. **Zero new bugs found; nothing changed in this service.** `go build`, `go vet`
(repo-wide, clean), `go test -race ./services/ses/...` all pass on the unmodified
tree. No AWS documentation was fetched this pass.

### 2026-08-31 (error-target sweep, gopherstack-uox6 class-A campaign)

`errtargetaudit -dir ses` flagged 3 findings, all real. Verified each op's own
`awsAwsquery_deserializeOpError<Op>` switch in `ses@v1.37.4` deserializers.go:

- `DeleteCustomVerificationEmailTemplate`: switch has `default:` only (zero declared
  exceptions) -- was emitting `CustomVerificationEmailTemplateDoesNotExist` (declared
  correctly by 3 siblings: `GetCustomVerificationEmailTemplate`,
  `SendCustomVerificationEmail`, `UpdateCustomVerificationEmailTemplate`). Fixed by
  deletion, not remapping: an op with no declared exception at all can't signal
  not-found via any typed code, so a missing template is now treated as
  already-deleted (idempotent), consistent with common AWS delete semantics.
- `DeleteReceiptRule`: declares only `RuleSetDoesNotExist` -- was also emitting
  `RuleDoesNotExist` (declared correctly by `CreateReceiptRule`'s after-rule lookup,
  `DescribeReceiptRule`, `ReorderReceiptRuleSet`, `SetReceiptRulePosition`,
  `UpdateReceiptRule`) for a rule missing within an existing set. The rule-set
  not-found check stays (it's genuinely declared); only the rule-not-found branch was
  deleted, making a missing rule name idempotent.
- `DeleteReceiptRuleSet`: declares only `CannotDelete` -- was also emitting
  `RuleSetDoesNotExist` (declared correctly by `CloneReceiptRuleSet`,
  `CreateReceiptRule`, `DeleteReceiptRule`, `DescribeReceiptRule`,
  `DescribeReceiptRuleSet`, and others) for a missing rule set name. Deleted; the
  active-rule-set `CannotDelete` check (genuinely declared) stays. A missing rule set
  is now idempotent.

None of the three shared sentinels (`ErrCustomVerifTemplateNotFound`,
`ErrReceiptRuleNotFound`, `ErrReceiptRuleSetNotFound`) were changed -- each stays
correct for its other legitimate callers listed above; only the three offending call
sites were edited.

Test-first: `undeclared_delete_errors_test.go` (real SDK client, `errors.As`-free —
asserts `NoError` since none of these three ops can produce a typed not-found error)
confirmed failing against the unmodified tree (all three returned the undeclared
typed error), then passing after the fix. Two pre-existing table-driven tests
(`custom_verification_test.go`'s `template_not_found`, `receipt_rule_sets_test.go`'s
`not_found`, `receipt_rules_test.go`'s `rule_not_found`) asserted the old wrong
400/exception-name pairing as correct; corrected to assert 200/success.

Gates: `go build ./services/ses/...`, `go vet ./services/ses/...`,
`go test -race -count=1 ./services/ses/...` (pass), `golangci-lint run
./services/ses/...` (0 issues).

### 2026-09-05 (parity re-audit, chore/parity-sweep-2026-09-03)

`last_audit_commit: a40e7cc1` turned out not to be an ancestor of this branch
(`git merge-base --is-ancestor a40e7cc1 HEAD` fails) -- it predates a squash-history
rewrite, consistent with this repo's documented squash-merge behavior
(`CLAUDE.md`: "this repo squash-merges ... only 8 of 155 Closes trailers survive
into main"). Re-audit protocol fell back to `last_audit_date` (2026-08-29): every
commit touching `services/ses/` after that date was inspected directly rather than
diffed against the stale hash.

Two such commits existed: `c78177958` (2026-09-02, part of a 222-bug cross-service
campaign PR) and `b8484292f` (2026-09-04, a ghost-row-after-delete sweep). Both
were read in full (`git show <sha> -- services/ses/`) and confirmed to be exactly
what this file's existing 2026-08-31 sections already describe (idempotent-delete
fixes, `ConfigurationSetAttributeNames` gating, `ListReceiptRuleSets`/
`ListCustomVerificationEmailTemplates` pagination) plus one new fix not yet
recorded here: `DeleteIdentity` left a `policies[identity]` ghost row for a
recreated identity to inherit (`b8484292f`, regression test
`TestDeleteIdentity_ClearsPoliciesOnRecreate` in `identities_test.go`) -- already
fixed on this branch, re-verified correct (only `policies` is a side map keyed by
identity outside the `identities` table itself; DKIM/mail-from/notification-topic
state lives on `IdentityRecord` and is wiped by `b.identities.Delete` already).

Bug classes named across the recent repo-wide campaign but not previously checked
by name for `ses` were re-derived from source, not trusted:

- **Tie-prone sorts** (a `sort.Slice` comparator with no tiebreak, over a map-walk
  source): every paginated `List*` op in this service (`ListIdentities`,
  `ListConfigurationSets`, `ListReceiptRuleSets`, `ListTemplates`,
  `ListCustomVerificationEmailTemplates`) sorts on the field that is also the
  underlying `store.Table`'s own unique key, so no tie can exist structurally --
  same "clean by structure" class as iam/cleanrooms/medialive in the campaign's own
  commit messages. `ListReceiptFilters`/`ListVerifiedEmailAddresses`/
  `ListIdentityPolicies` sort similarly but aren't paginated at all in the real API,
  so no page-boundary loss is possible either way.
- **Negative-continuation-token panic**: every paginated op here goes through the
  shared `pkgs/page.New`, which already guards `idx < 0` (`pkgs/page/page.go:68`) --
  confirmed by reading the helper directly, not assumed from the service using it.
- **Equality-cursor restart-to-zero**: doesn't apply -- `pkgs/page` cursors are
  plain offsets, not identity-matched, so there's no "cursor no longer found, so
  resume at 0" branch to have this bug in the first place.

New finding this pass, unrelated to the campaign's named classes:
`GetIdentityPolicies` treated an absent/empty `PolicyNames` as "return every policy
for this identity" -- `PolicyNames` is a required member
(`api_op_GetIdentityPolicies.go`) with no such mode in the real op; the doc itself
says to call `ListIdentityPolicies` first if you don't know the names. Fixed to
return `InvalidParameterValue`; see the `GetIdentityPolicies` row for the full
citation and the errtargetaudit cross-check. Regression test:
`TestGetIdentityPolicies_EmptyNamesList_IsRejected` (backend-level) and
`TestHandler_GetIdentityPolicies/missing_policy_names_param` (wire-level, since a
real SDK client's own client-side validator would refuse to build this request at
all -- only a raw/non-Go-SDK client can reach it). Both neutered (guard commented
out, restored from a saved copy) and confirmed failing pre-fix: the backend test
got `nil` instead of an error, the wire test got `200`/`GetIdentityPoliciesResponse`
instead of `400`/`InvalidParameterValue`.

One new **gap** recorded (not fixed, see `gaps` above for full citations and
reasoning): receipt-rule S3/SNS/Lambda/SQS/Bounce actions are inert
configuration with no inbound-mail entry point in this backend to ever
trigger them -- judged structural/unfixable, same class as the already-accepted
`MailFromDomainNotVerified` gap.

2026-09-06 (gopherstack-y6rv): the configuration-set `EventDestinations` /
identity notification-topic SNS gap recorded above on 2026-09-05 is FIXED --
see `sns_notification_delivery` in `families` for the full account (SDK-verified
vs. documentation-sourced pieces, exact payload provenance, and the
unwired-stays-permissive proof).

Also checked, confirmed already correct, no changes: `MessageRejected` reachability
for unverified-sender sends (yes, all four `Send*` paths); `GetSendStatistics`/
`sentLast24HoursLocked` hot-path shape (bounded by `maxRetainedEmails`, no O(n²));
`DeleteConfigurationSet`'s cascade (event destinations + tracking options; delivery/
reputation options are plain struct fields wiped by `configSets.Delete`, not a
separate map, so no further ghost-row risk there); LocalStack parity -- **NOT
CHECKED**, no LocalStack instance or repo harness available in this sandbox to
compare against.

Baseline (pre-fix, this pass): `golangci-lint run ./services/ses/...` → `0 issues`;
`go test -race -count=1 ./services/ses/...` → `ok`; `go build ./services/ses/...`
→ clean. Same three gates green after the fix. `go run ./cmd/errtargetaudit -dir
ses` → `0 class A findings` both before and after (this fix doesn't touch error
targeting). `go run ./cmd/requiredoutputfields` was not re-run repo-wide this pass
(no `-dir` flag exists on the current binary, and a repo-wide run would have read
`services/sagemakerruntime/`, off-limits this pass per a concurrent editor there);
the existing `wire_output_required_r80d_test.go` sweep for this service was
trusted as unchanged and still green.

2026-09-08 (gopherstack-brmq): removed the fabricated SQS receipt action --
see `receipt_action_sqs_removed` in `families` for the full account. Assessed
persistence impact first: `ReceiptAction.SQSQueueARN`/`SQSTopicARN` are listed
in `pkgs/persistence/testdata/snapshot_inventory.json`, so removing those
struct fields (not just the wire code) would be a backendSnapshot shape
change; decided to remove only the live wire surface (constant, XML struct,
parser branch, serializer case) and leave the two struct fields in place,
undocumented dead weight now explicitly commented as vestigial-for-persistence-
compat, rather than bump `sesSnapshotVersion` for a P2 cleanup of an inert
shape. `TestSnapshotVersionGuard` confirms this: 0 ses violations before or
after. WorkmailAction/ConnectAction (real `ReceiptAction` union members
gopherstack does not model at all) are unchanged by this fix and remain a gap
-- a candidate for a separate follow-up issue, not folded into this one.

### 2026-09-11 (gopherstack-uve/ssk/nbp: three previously-deferred issues made real)

Three issues carried in `gaps` as "deferred as low value" were re-investigated
against the pinned SDK (`ses@v1.37.4`) and the live AWS SES dev guide, per this
pass's instructions to make each real to the extent it can be honestly
sourced and disclose precisely what remains:

- **gopherstack-uve** (mailbox simulator quota/label handling) -- FIXED, see
  `families.mailbox_simulator_quota_exemption`. Simulator-only sends are now
  excluded from the 24-hour `Max24HourSend` quota but remain subject to the
  per-second `MaxSendRate` (the dev guide draws exactly this distinction);
  label suffixes (`bounce+label@simulator.amazonses.com`) are now recognised
  on all 5 simulator addresses, not just exact matches. `suppressionlist@`
  was re-verified live as a genuine Bounce (not a Reject as the issue text
  speculated) -- no code change needed there, already correct. `Rejects`
  remains honestly 0 (RE-CONFIRMED structural: the dev guide's own "Testing
  Reject events" section requires an EICAR-file virus-scan trigger this
  backend has no scanner to honor -- see `gaps`).
- **gopherstack-ssk** (`LimitExceededException`) -- FIXED, see
  `families.limit_exceeded_enforcement`. 9 ops now enforce their real,
  non-adjustable SES v1 caps (receipt rule sets, rules/actions/recipients per
  rule, IP filters, configuration sets, event destinations per set, email
  templates, custom verification templates), each cited to
  `quotas.html` or (for the one value that page omits) the dev guide FAQ.
  Deliberately NOT enforced: the 10,000-identity cap on
  `VerifyEmailIdentity`/`VerifyDomainIdentity`, because neither op's own SDK
  error switch declares `LimitExceededException` -- confirmed absent, not
  assumed.
- **gopherstack-nbp** (`MailFromDomainNotVerifiedException`) -- FIXED, see
  `families.mail_from_domain_not_verified`. Rule (a), MAIL FROM domain must
  be a strict subdomain of the identity, is now enforced unconditionally.
  Rule (b) is real, exercised code with no client-reachable trigger (this
  service's instant-verification convention means `MailFromStatus` is always
  `Success`) -- proven via a white-box internal test
  (`mail_from_internal_test.go`, `package ses`) that pokes the unexported
  field directly, the same seam every other backend method in this package
  already uses. No config flag was invented.

Gates: `go build ./...` (whole module, clean), `go vet ./services/ses/...`
(clean), `go test -race -count=1 ./services/ses/...` (pass, including the new
`limits_test.go`/`mail_from_test.go`/`mail_from_internal_test.go`/
`mailbox_simulator_test.go`), `golangci-lint run ./services/ses/...` (0
issues), `go test -count=1 ./pkgs/persistence/...` (pass after
`-run TestSnapshotVersionGuard -update`; the only golden diff is the new
additive `Email.SimulatorOnly` field plus pre-existing `mgn` rows from a
concurrent, unrelated agent's uncommitted work in this tree -- left
untouched, not reverted). `sesSnapshotVersion` was NOT bumped -- the new
field is `omitempty` and additive, matching the guard's own "bookkeeping,
not a version-bump case" message. One pre-existing test
(`TestListReceiptRuleSets_Pagination`) needed a `WithResourceLimits` override
to keep creating >100 rule sets for an unrelated pagination assertion now
that the real 40-per-account cap is enforced -- see
`families.limit_exceeded_enforcement` for why.

## 2026-09-12 (typed-client coverage, gopherstack-n3zi)

Added `realclient_identity_and_email_test.go` covering all 44 of ses's
typed-client-uncovered ops (per `cmd/clientcoverage`): identity
verification/DKIM/policies, legacy verified-email-address ops, account
sending/quota, custom verification templates, template render,
configuration-set delivery/event-destination/reputation/sending/tracking
updates, receipt rule set/rule lifecycle (describe/update/reorder/
position/active set/filters), and the whole Send* family (SendEmail,
SendRawEmail, SendTemplatedEmail, SendBulkTemplatedEmail, SendBounce).

**Two real bugs found and fixed, both invisible to every prior pass**
because none drove these ops through the real SDK client:

1. `SendRawEmail`'s `RawMessage.Data` is a Blob member. The real
   query-protocol serializer always base64-encodes blob members
   (ses@v1.37.4 `serializers.go`:
   `awsAwsquery_serializeDocumentRawMessage` ->
   `objectKey.Base64EncodeBytes(v.Data)`), but `handleSendRawEmail`
   (`handler_email_sending.go`) read `RawMessage.Data` straight off the
   form with no decode step at all -- every real client's `SendRawEmail`
   call handed the handler base64 text instead of a MIME message, so
   `mail.ReadMessage` silently failed to parse headers and From/Subject/
   To were never extracted correctly (fell through to the `err != nil`
   branch, `subject = "raw"`, source stayed whatever `Source` was
   explicitly set to or empty). This op had never worked from any real
   client. Fixed with a tolerant decode (try base64, fall back to the
   literal value) so the many pre-existing hand-crafted unit tests across
   `email_sending_test.go`/`handler_test.go`/
   `handler_send_raw_email_destinations_test.go` that POST literal
   (non-base64) MIME text directly, simulating the wire body by hand,
   keep passing unchanged -- raw MIME headers contain `:`/`@`/space,
   none of which are in the base64 alphabet, so a literal payload never
   base64-decodes successfully by accident.
2. `GetCustomVerificationEmailTemplate`'s response wrapped every field
   (`TemplateName`, `FromEmailAddress`, `TemplateSubject`,
   `TemplateContent`, `SuccessRedirectionURL`, `FailureRedirectionURL`)
   inside a `<CustomVerificationEmailTemplate>` element, but the real
   `GetCustomVerificationEmailTemplateOutput` has no such wrapper --
   confirmed against ses@v1.37.4 `deserializers.go`'s
   `awsAwsquery_deserializeOpDocumentGetCustomVerificationEmailTemplateOutput`,
   whose case labels (`FromEmailAddress`, `TemplateSubject`, etc.) read
   directly off the `GetCustomVerificationEmailTemplateResult` node with
   no parent case for a wrapper element at all. Every field decoded empty
   on a real client regardless of backend state. Fixed by making
   `getCustomVerificationEmailTemplateResult` a flat alias of
   `xmlCustomVerifTemplate` (`handler_custom_verification.go`) instead of
   nesting it under a `Template` field.

No persisted struct fields changed; no version bump; no
`snapshot_inventory.json` changes needed for this service this pass.

Typed-client coverage: 27/71 -> 71/71 (100%).

Gates: `go build ./...` (whole module, clean). `go vet
./services/ses/...` (clean). `go test -race -count=1 ./services/ses/...`
(pass, including all pre-existing SendRawEmail tests unmodified).
`golangci-lint run --new-from-rev=HEAD ./services/ses/...` (0 issues).
`cmd/paritylint` stays at 0 FAIL.

## 2026-10-03: optional real SMTP delivery (gopherstack-frq01)

When `SMTP_HOST` is set (optional `SMTP_USER`/`SMTP_PASS`; port defaults to 25),
accepted SendEmail, SendRawEmail, SendTemplatedEmail and SendBulkTemplatedEmail
messages are additionally relayed over `net/smtp` by `pkgs/smtprelay`, beside
the unchanged mailbox simulator (which still feeds `/_aws/ses`). Same env
interface as LocalStack: https://docs.localstack.cloud/aws/services/ses/ and
https://docs.localstack.cloud/aws/capabilities/config/configuration/ (Emails
section: `SMTP_HOST`, `SMTP_USER`, `SMTP_PASS`; `SMTP_EMAIL` is Cognito-only
there and is not read by SES).

- Delivery is async (bounded queue, one worker, stopped on Shutdown); failures
  are logged without credentials or bodies and never change the API response.
- STARTTLS is used when offered; AUTH PLAIN is sent only over TLS or to
  localhost. Bcc is in RCPT TO only; raw messages pass through verbatim.
- Mailbox-simulator recipients are never relayed; messages the backend rejects
  (unverified source, quota, missing template) are never queued.
- No persisted fields changed; no version bump.

## 2026-10-04 (gopherstack-jrfzw multi-region)

SES v1 is region-isolated: each non-home region gets a lazily built sibling `Handler` (own identities, configuration sets, templates, receipt rules, sent mail) via `pkgs/regionpeers`; siblings share the home SMTP relay and SNS publisher and run their own email janitor. `Handler.MailBackends()` feeds `/_aws/ses` retrospection so it aggregates every region. The provider now takes its region and account from the configured defaults. Snapshots gain an additive `regions` key only when a sibling exists (no version bump; older snapshots restore). Proof: `TestHandler_MultiRegionIsolation`, `TestHandler_MultiRegionSendIdentityPerRegion`, `TestHandler_MultiRegionPersistence`, `TestRegionIsolation/ses`.

## 2026-10-04 (reqfielddiff tier-1: SendBounce.Explanation / MessageDsn)

SendBounce now records the bounce as a captured Email (retrievable by the returned MessageId): From is BounceSender, To the bounced recipients, subject "Delivery Status Notification (Failure)", body the Explanation (or an auto-generated text naming the original message and recipients) followed by Reporting-MTA (default `dns; inbound-smtp.<region>.amazonaws.com`, as the SDK documents), Arrival-Date and the MessageDsn extension fields. Proof: `TestSendBounce_ExplanationAndMessageDsn_RealClient`. Per-recipient BounceType/RecipientDsnFields are still not read.

## 2026-10-05 errcodeaudit note (gopherstack-r3pr)

- ErrEmailNotFound ("EmailNotFound") comes from GetEmailByID, which no handler routes; never written to the wire (dead sentinel, tool false positive).

## 2026-10-05 (gopherstack-uox6 pass 5, value semantics)

ListTemplates reports TemplateMetadata.CreatedTimestamp, set at CreateTemplate and kept across UpdateTemplate.

## 2026-10-10 realism pass
- XML error `<Message>` no longer starts with the code ("MessageRejected: ..."); not-found names are worded like SES ("Configuration set <x> does not exist.", "Rule set does not exist: x"). `TestOperationErrors_CodeAndMessage`.
- CreateConfigurationSet validates the name (1-64 of letters, digits, `_`, `-`) -> `InvalidConfigurationSet`.
- SendEmail rejects recipients without `@domain` (InvalidParameterValue).
- Left lenient on purpose: identity verification settles to Success immediately (no click-through link to emulate); VerifyEmailIdentity/VerifyDomainIdentity accept malformed identities, list MaxItems/NextToken are clamped/ignored rather than rejected (in-repo callers and earlier tests rely on it).

## Emulator choices where the vendor is silent

- Inbound SMTP spam and virus verdicts are PASS or DISABLED by ScanEnabled alone: the emulator has no content scanner.
- Inbound SPF a/mx/ptr/exists mechanisms need a resolver implementing InboundDNSResolver (the app wires Route 53 hosted zones); a TXT-only resolver skips them. A null MAIL FROM is checked as postmaster@HELO and %{h} is the HELO name; the exp modifier (explanation text only, SES never rejects on SPF) and the %{p} macro are not evaluated.

## External effects that are recorded, not performed

- Inbound receipt-rule WorkMail and Connect actions are recorded with the receipt and not delivered to those services.
