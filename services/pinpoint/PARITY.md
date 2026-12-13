---
# PARITY MANIFEST SCHEMA — copy to services/<svc>/PARITY.md, fill, keep updated.
# Purpose: record audit state so the NEXT audit diffs the delta instead of rescanning.
# Re-audit protocol: `git diff <last_audit_commit>..HEAD -- services/<svc>/` for local drift,
# AND check the SDK module for ops added since sdk_version. Only audit changed/new surface;
# trust rows marked ok whose files are unchanged since last_audit_commit.
service: pinpoint
sdk_module: aws-sdk-go-v2/service/pinpoint@v1.49.0
last_audit_commit: 24813b443 # re-verified this pass; original required-output-member sweep landed at 1b9f9d3d8
last_audit_date: 2026-10-10
overall: A            # 2026-09-19 required-output-member re-sweep (gopherstack-r80d follow-up): all
                      # 120 required members across 122 ops cross-checked against the pinned SDK's
                      # required-output-member census; found and fixed one real gap (CreateCampaign)
# Per-op or per-op-family status. Values: ok | partial | gap | deferred.
# wire=response/request shape vs SDK; errors=code+HTTP status; state=real mutate/read; persist=in backendSnapshot.
ops:
  CreateVoiceTemplate: {wire: ok, errors: ok, state: ok, persist: ok, note: "field-diffed to full parity: added TemplateType, LastModifiedDate, DefaultSubstitutions, LanguageCode, TemplateDescription, Version, VoiceId vs VoiceTemplateResponse/VoiceTemplateRequest — was missing all of these"}
  GetVoiceTemplate: {wire: ok, errors: ok, state: ok, persist: ok, note: "same field set fix as CreateVoiceTemplate"}
  UpdateVoiceTemplate: {wire: ok, errors: ok, state: ok, persist: ok, note: "now applies DefaultSubstitutions/LanguageCode/TemplateDescription/VoiceId and advances LastModifiedDate/Version, matching every other Update*Template"}
  DeleteVoiceTemplate: {wire: ok, errors: ok, state: ok, persist: ok, note: "was leaking its templateVersionHistory entry (only Delete{Email,InApp,Push,Sms}Template cleaned it up) — fixed; locked by TestDeleteVoiceTemplate_ReleasesVersionHistory"}
  CreateEmailTemplate: {wire: ok, errors: ok, state: ok, persist: ok, note: "DefaultSubstitutions was wire-typed as a nested JSON object (map[string]any); the real EmailTemplateRequest/Response serializers/deserializers treat it as a JSON-*encoded string* — fixed. Added missing required TemplateType field"}
  GetEmailTemplate: {wire: ok, errors: ok, state: ok, persist: ok, note: "same DefaultSubstitutions + TemplateType fixes; simplified to return the model directly instead of a hand-built map (cloneEmailTemplateToResponse deleted, now redundant)"}
  UpdateEmailTemplate: {wire: ok, errors: ok, state: fixed, persist: ok, note: "same DefaultSubstitutions fix; create-new-version (query) now decides whether the update overwrites the latest version or appends one (every update used to append); true together with version is BadRequestException. Same for the InApp/Push/Sms/Voice updates. Locked by TestUpdateTemplate_CreateNewVersion"}
  CreateInAppTemplate: {wire: ok, errors: ok, state: ok, persist: ok, note: "added missing TemplateType (required) and CustomConfig (map[string]string) fields vs InAppTemplateResponse/InAppTemplateRequest"}
  GetInAppTemplate: {wire: ok, errors: ok, state: ok, persist: ok, note: "same TemplateType/CustomConfig fix"}
  UpdateInAppTemplate: {wire: ok, errors: ok, state: ok, persist: ok, note: "now applies CustomConfig updates"}
  CreatePushTemplate: {wire: ok, errors: ok, state: ok, persist: ok, note: "DELETED invented top-level Body/Title fields — the real PushNotificationTemplateRequest/Response has no such fields, per-platform body/title live inside ADM/APNS/Baidu/Default/GCM only. Added missing ADM, Baidu, DefaultSubstitutions (string, same wire-type fix as email), RecommenderId, TemplateType"}
  GetPushTemplate: {wire: ok, errors: ok, state: ok, persist: ok, note: "same field set fix as CreatePushTemplate"}
  UpdatePushTemplate: {wire: ok, errors: ok, state: ok, persist: ok, note: "same field set fix; decomposed into applyPushTemplateUpdate to keep the op function's complexity down given the larger field set"}
  CreateSmsTemplate: {wire: ok, errors: ok, state: ok, persist: ok, note: "DELETED invented SenderId field — the real SMSTemplateRequest/Response has no SenderId (that's an SMS *channel* field, SMSChannelRequest, not a template field). Added missing DefaultSubstitutions (string), RecommenderId, TemplateType"}
  GetSmsTemplate: {wire: ok, errors: ok, state: ok, persist: ok, note: "same field set fix as CreateSmsTemplate"}
  UpdateSmsTemplate: {wire: ok, errors: ok, state: ok, persist: ok, note: "same field set fix"}
  UpdateSmsChannel: {wire: ok, errors: ok, state: ok, persist: ok, note: "DELETED PromotionalMessagesPerSecond/TransactionalMessagesPerSecond from the request type — real SMSChannelRequest has no such fields (they're SMSChannelResponse-only, AWS-computed account throughput); gopherstack was accepting and echoing back caller-supplied values for fields no real SDK client can send"}
  UpdateEmailChannel: {wire: ok, errors: ok, state: ok, persist: ok, note: "added missing OrchestrationSendingRoleArn field vs EmailChannelRequest/EmailChannelResponse"}
  GetCampaignVersion: {wire: ok, errors: ok, state: ok, persist: n/a, note: "was silently falling back to the CURRENT campaign when the requested version number wasn't in history, instead of 404 NotFoundException; AWS's own resource docs for /v1/apps/{appId}/campaigns/{campaignId}/versions/{version} document 404 NotFoundException as the response when \"the specified resource was not found\" — fixed to always 404 on an unknown version. Locked by TestGetCampaignVersion_UnknownVersionNotFound"}
  GetSegmentVersion: {wire: ok, errors: ok, state: ok, persist: n/a, note: "same fallback bug and fix as GetCampaignVersion. Locked by TestGetSegmentVersion_UnknownVersionNotFound"}
  CreateSegment: {wire: fixed, errors: ok, state: ok, persist: ok, note: "gopherstack-wksweep-pp-1 (2026-08-28, acceptguard): WriteSegmentRequest has no ImportDefinition member (pinpoint@v1.42.4 types/types.go:7240) -- it's derived only from CreateImportJob, which already materializes an IMPORT-type segment correctly (export_import_jobs.go). A prior version accepted ImportDefinition directly on CreateSegment/UpdateSegment and let a client set an IMPORT-typed segment a real client never could. Fixed by removing it from both request structs; the CreateImportJob derivation path is unchanged. Real client can't send the field, so proof is raw-body (TestCreateSegment_RawImportDefinitionFieldIgnored, wire_field_fixes_test.go) plus rewritten TestSegment_ImportType/TestSegment_UpdatePreservesType (segments_test.go) driving CreateImportJob instead."}
  UpdateSegment: {wire: fixed, errors: ok, state: ok, persist: ok, note: "same ImportDefinition fix as CreateSegment -- see that note."}
  CreateCampaign: {wire: fixed, errors: ok, state: ok, persist: ok, note: "2026-09-19 required-output-member re-sweep: CampaignResponse.SegmentId/SegmentVersion are both required (pinpoint@v1.42.4 types/types.go:1547-1555), but WriteCampaignRequest.SegmentId is optional on the request side and gopherstack copied it through with no validation; both response fields are JSON `omitempty`, so an omitted SegmentId silently dropped both keys from the wire instead of a typed client ever seeing them. No sensible default segment exists, so fixed by rejecting the request (400 BadRequestException) the same way real AWS requires a campaign to always target a segment. Locked by TestCreateCampaign_MissingSegmentID_RealClient (wire_output_required_r80d_test.go); UpdateCampaign already preserves a set SegmentId via leave-unchanged-when-empty merge semantics, so no change needed there."}
  DeleteUserEndpoints: {wire: ok, errors: ok, state: ok, persist: n/a, note: "gopherstack-r80d batch 5: DeleteUserEndpointsOutput.EndpointsResponse is required (pinpoint@v1.42.4 api_op_DeleteUserEndpoints.go:44-51) and the wire is the entire body deserialized directly into it (deserializers.go:5482), not a wrapper key. The handler wrote a bare 204 No Content; the real client's decoder treats the empty body as EOF (tolerated, deserializers.go:5472) so the call succeeded with EndpointsResponse left nil — same empty-body class as batch one's lambda DeleteCapacityProvider. Fixed to return the deleted endpoints as EndpointsResponse.Item with a 200 body, matching the sibling DeleteEndpoint (singular)'s existing pattern. Locked by TestDeleteUserEndpoints_EndpointsResponse_RealClient"}
  # ops carried forward unchanged from the 2026-07-12 pass (files not touched this pass, still trusted):
  CreateJourney: {wire: fixed, errors: ok, state: ok, persist: ok, note: "gopherstack-wksweep-pp-2 (2026-08-28, acceptguard): neither WriteJourneyRequest nor JourneyResponse has a Tags member at all (pinpoint@v1.42.4 types/types.go:7118, 4227) -- journeys are taggable only through the generic TagResource/ListTagsForResource ARN-based API (tags.go), same as every other Pinpoint resource. A prior version accepted a tags field on CreateJourney/UpdateJourney and echoed it back in journeyResponse -- fabricated on BOTH the request and response sides, matching this sweep's appstream Email precedent. Fixed by removing tags/Tags from createJourneyRequest, updateJourneyRequest, and journeyResponse; the real TagResource path (already correct, storage-only via the tagHolder interface) is untouched. Real client can't send/read the field, so proof is raw-body (TestCreateJourney_RawTagsFieldIgnored, wire_field_fixes_test.go), which also exercises the real TagResource/ListTagsForResource round trip on the same journey to prove tagging still works the real way."}
  UpdateJourney: {wire: ok, errors: fixed, state: ok, persist: ok, note: "gopherstack-os7o (2026-09-08): its only backend-emitted BadRequestException (ErrJourneyActive, rejecting an edit to an ACTIVE journey's fields) was wire-shape-declared but semantically wrong -- an ACTIVE-state rejection is a conflict with the resource's current state, not a malformed request, and botocore's per-op error docs for UpdateJourney say exactly that ('The request failed due to a conflict with the current state of the specified resource' for ConflictException vs 'The request contains a syntax error' for BadRequestException). UpdateJourney already legitimately declares ConflictException (confirmed gopherstack-uox6, 2026-08-31) but nothing emitted it. Fixed by rewiring ErrJourneyActive to awserr.ErrConflict and adding the 409 ConflictException branch in handleUpdateJourney. The other BadRequestException site (unmarshalBody's malformed-JSON path) is a real syntax error and is unchanged."}
  GetJourneyExecutionMetrics: {wire: ok, errors: ok, state: ok, persist: ok, note: "route fix from prior pass; now covered by full-state persistence too"}
  GetJourneyExecutionActivityMetrics: {wire: ok, errors: ok, state: ok, persist: ok}
  GetJourneyRunExecutionMetrics: {wire: ok, errors: ok, state: ok, persist: ok}
  GetJourneyRunExecutionActivityMetrics: {wire: ok, errors: ok, state: ok, persist: ok}
  RemoveAttributes: {wire: ok, errors: ok, state: ok, persist: n/a}
  SendMessages: {wire: ok, errors: ok, state: ok, persist: n/a, note: "gopherstack-lffs: request and response were both wrapped under a top-level MessageRequest/MessageResponse key that a real client never sends/reads (pinpoint@v1.42.4's awsRestjson1_serializeOpSendMessages/deserializeOpSendMessages both operate on the member's own fields flat, no wrapper) -- fixed both directions. Locked by TestSendMessages_RealClient"}
  SendUsersMessages: {wire: ok, errors: ok, state: ok, persist: n/a, note: "gopherstack-lffs: same flat-not-wrapped bug as SendMessages, both directions (SendUsersMessageRequest/SendUsersMessageResponse) -- fixed. Locked by TestSendUsersMessages_RealClient"}
  SendOTPMessage: {wire: ok, errors: ok, state: ok, persist: n/a, note: "gopherstack-lffs: response was wrapped under a MessageResponse key that a real client never reads -- fixed (request body was already unused/ignored by this op, no request-side bug). Locked by TestSendOTPMessage_RealClient"}
  VerifyOTPMessage: {wire: ok, errors: ok, state: ok, persist: n/a, note: "gopherstack-lffs: request was wrapped under a VerifyOTPMessageRequestParameters key a real client never sends, so a real client's Otp value never reached the backend and verification always fell back to the no-code has-pending-OTP check regardless of the code sent -- fixed (response was already flat/correct). Locked by TestVerifyOTPMessage_WrongCode_RealClient"}
  PhoneNumberValidate: {wire: ok, errors: ok, state: ok, persist: n/a, note: "gopherstack-lffs: request and response were both wrapped under a top-level NumberValidateRequest/NumberValidateResponse key that a real client never sends/reads -- fixed both directions. Locked by TestPhoneNumberValidate_RealClient"}
  PutEvents: {wire: ok, errors: ok, state: ok, persist: n/a, note: "gopherstack-lffs: request was wrapped under an EventsRequest key a real client never sends, so BatchItem was always read as empty and every event silently vanished for a real client (response was already flat/correct) -- fixed. Locked by TestPutEvents_RealClient"}
  GetInAppMessages: {wire: fixed, errors: ok, state: partial, persist: n/a, note: "gopherstack-ipmu: had zero test coverage and fabricated a fake InAppMessageCampaign (CampaignId = the template's name) for every in-app template that existed anywhere in the account, ignoring campaigns/endpoints entirely. Now returns real Campaign rows that target an in-app template via TemplateConfiguration.InAppTemplate.Name, rendering the referenced InAppTemplate's real Content/Layout/CustomConfig, plus Priority/SessionCap/DailyCap/TotalCap/Schedule sourced from the campaign. inAppMessageCampaign was also missing every member but CampaignId vs InAppMessageCampaign (pinpoint@v1.42.4 types/types.go) -- added. state: partial because gopherstack has no segment/dimension audience-matching engine anywhere in this service, so every non-paused in-app campaign in the app is returned regardless of endpointID -- a structural limitation (see in_app_messages.go's doc comment), not a fabrication; TreatmentId (multi-treatment targeting) is also not populated for the same reason. Locked by TestGetInAppMessages (table, HTTP layer) and TestGetInAppMessages_RealClient/TestGetInAppMessages_UnknownApp_RealClient (real SDK client)."}
  UpdateApnsChannel: {wire: fixed, errors: ok, state: ok, persist: ok, note: "gopherstack-tp8x (2026-08-21): APNSChannelResponse has no BundleId/Certificate/TeamId/TokenKey/TokenKeyId member at all (only HasCredential/HasTokenKey/DefaultAuthenticationMethod) -- all five were being echoed raw on the wire via toChannelResponse's blind maps.Copy(resp, ch.ExtraData). Same bug and fix for ApnsSandbox/ApnsVoip/ApnsVoipSandbox (shared parseAPNSChannelExtra/filterChannelExtraForEcho code path). Fixed by filtering ExtraData per channel type before echo. Raw-body-asserted (TestGetApnsChannel_NoRawSecretInBody) since a typed real-client decode can't observe an extraneous unknown key that has no struct field to land in."}
  GetApnsChannel: {wire: fixed, errors: ok, state: ok, persist: ok, note: "see UpdateApnsChannel's gopherstack-tp8x note -- same toChannelResponse fix. Locked by TestGetApnsChannel_NoCredentialLeak_RealClient (DefaultAuthenticationMethod/HasCredential round-trip) and TestGetApnsChannel_NoRawSecretInBody (raw secret absence)"}
  GetGcmChannel: {wire: fixed, errors: ok, state: ok, persist: ok, note: "gopherstack-tp8x (2026-08-21): GCMChannelResponse's real credential member is \"Credential\", not the request's \"ApiKey\" -- was echoed under the wrong key so a real client's Credential field was always nil. GCM's ServiceJson also has no response member at all (only the boolean HasFcmServiceCredentials, now tracked on Channel and derived in channelCredentialFlags). Fixed. Locked by TestGetGcmChannel_CredentialField_RealClient, TestGetGcmChannel_ServiceJSON_HasFcmServiceCredentials_RealClient"}
  UpdateGcmChannel: {wire: fixed, errors: ok, state: ok, persist: ok, note: "same fix as GetGcmChannel -- shared toChannelResponse"}
  GetBaiduChannel: {wire: fixed, errors: ok, state: ok, persist: ok, note: "gopherstack-tp8x (2026-08-21): BaiduChannelResponse's real credential member is \"Credential\" (required), not the request's \"ApiKey\"; SecretKey has no response member at all and was being echoed raw alongside it. Fixed. Locked by TestGetBaiduChannel_CredentialField_RealClient"}
  UpdateBaiduChannel: {wire: fixed, errors: ok, state: ok, persist: ok, note: "same fix as GetBaiduChannel"}
  GetAdmChannel: {wire: fixed, errors: ok, state: ok, persist: ok, note: "gopherstack-tp8x (2026-08-21): ADMChannelResponse has no ClientId/ClientSecret member at all (only HasCredential) -- both were being echoed raw on the wire. Fixed; raw-body-asserted (TestGetAdmChannel_NoRawSecretInBody) since a typed real-client decode can't observe an extraneous unknown key that has no struct field to land in."}
  UpdateAdmChannel: {wire: fixed, errors: ok, state: ok, persist: ok, note: "same fix as GetAdmChannel"}
  TagResource: {wire: ok, errors: ok, state: ok, persist: ok}
  UntagResource: {wire: ok, errors: ok, state: ok, persist: ok}
  ListTagsForResource: {wire: ok, errors: ok, state: ok, persist: ok}
  GetCampaignVersions: {wire: ok, errors: ok, state: ok, persist: n/a}
  GetSegmentVersions: {wire: ok, errors: ok, state: ok, persist: n/a}
families:
  App: {status: ok, note: "unchanged this pass; last verified 2026-07-12"}
  Campaign: {status: ok, note: "unchanged this pass except GetCampaignVersion fallback-to-current bug (see ops)"}
  Segment: {status: ok, note: "GetSegmentVersion fallback-to-current bug (prior pass) plus this pass's ImportDefinition phantom-field fix on CreateSegment/UpdateSegment (see ops, gopherstack-wksweep-pp-1)"}
  Endpoint: {status: ok, note: "gopherstack-r80d batch 5 fixed DeleteUserEndpoints (bare 204 dropped the required EndpointsResponse — see ops); prior 'unchanged, still trusted' note was stale for this one op. Rest of the family unchanged, now participates in full persistence (see Persistence section)"}
  EventStream: {status: ok, note: "unchanged this pass; now participates in full persistence"}
  Channels: {status: ok, note: "SMS channel PromotionalMessagesPerSecond/TransactionalMessagesPerSecond request-side hygiene fix + Email channel OrchestrationSendingRoleArn field addition (prior pass); gopherstack-tp8x (2026-08-21) found and fixed a credential-echo bug this 'no other gaps found' note had missed: toChannelResponse blindly echoed the raw request-side ExtraData map for every channel type, so GCM/Baidu's ApiKey was echoed under the wrong key (should be 'Credential') and ADM/APNS's ClientId/ClientSecret/BundleId/Certificate/TeamId/TokenKey/TokenKeyId/GCM's ServiceJson were echoed raw despite having no response member at all -- see ops for the per-op notes. Now participates in full persistence"}
  Tags: {status: ok, note: "unchanged this pass"}
  Template (email): {status: ok, note: "field-diffed this pass: DefaultSubstitutions wire-type bug + missing TemplateType fixed (see ops). Was previously marked ok on an incomplete field-diff — this pass caught what the prior pass missed"}
  Template (inapp): {status: ok, note: "field-diffed this pass: added missing TemplateType + CustomConfig (see ops)"}
  Template (push): {status: ok, note: "field-diffed this pass: DELETED invented top-level Body/Title, added ADM/Baidu/DefaultSubstitutions/RecommenderId/TemplateType (see ops). This family had the largest gap between gopherstack's shape and the real SDK's shape found this pass"}
  Template (sms): {status: ok, note: "field-diffed this pass: DELETED invented SenderId (real field lives on the SMS channel, not the template), added DefaultSubstitutions/RecommenderId/TemplateType (see ops)"}
  Template (voice): {status: ok, note: "was partial — now field-diffed to full parity against VoiceTemplateRequest/VoiceTemplateResponse: added TemplateType/LastModifiedDate/DefaultSubstitutions/LanguageCode/TemplateDescription/Version/VoiceId, plus fixed a templateVersionHistory leak on delete (see ops). Locked by TestVoiceTemplate_FullFieldSet"}
  Journey: {status: ok, note: "this pass fixed CreateJourney/UpdateJourney/journeyResponse's phantom Tags field, fabricated on both request and response sides (see ops, gopherstack-wksweep-pp-2). Otherwise unchanged; last verified 2026-07-12"}
  Job (export/import): {status: ok, note: "unchanged this pass"}
  Recommender: {status: ok, note: "unchanged this pass"}
  Messaging (SendMessages/SendUsersMessages/OTP/PutEvents): {status: ok, note: "gopherstack-lffs (2026-08-20): the '6flj sweep's own note that this family was 'unchanged this pass' meant it was never re-diffed against the flat/payload shape -- it wasn't. Found and fixed a request- and/or response-side top-level wrapper key on SendMessages, SendUsersMessages, SendOTPMessage, VerifyOTPMessage, and PutEvents (see ops). No further gaps found."}
  Phone: {status: ok, note: "gopherstack-lffs (2026-08-20): same wrapper-key bug as Messaging, both directions on PhoneNumberValidate (see ops)."}
  Route matcher: {status: ok, note: "gopherstack-jqh2: added TestExtractOperation_SDKRouteTable (handler_paths_sdk_diff_test.go), a permanent per-op method+path diff of all 122 real ops extracted from pinpoint@v1.42.4 serializers.go against ExtractOperation, including the generic {TemplateName}/{TemplateType}/versions and /active-version paths (discriminated from the per-type Create/Get/Update/Delete paths, which use a literal type segment, not a placeholder). 122/122 pass; no route-matcher bugs found, no duplicate op-resolution table, no query-flag-discriminated ops, no wrong-date-prefix paths."}
  Persistence: {status: ok, note: "was the biggest structural gap: persistRegistry() excluded voiceTemplates/endpoints/eventStreams/channels (all store.Table-backed — mechanical fix, just needed registering) and appSettings/campaignVersions/segmentVersions/templateVersionHistory/campaignActivities/journeyRuns/appEvents/sentMessages/otpCodes (map-shaped state, added as direct JSON fields on backendSnapshot since every value type is already plain-JSON-friendly). Snapshot version bumped 1->2 so an old on-disk snapshot is cleanly discarded (not partially misdecoded) rather than silently accepted with a shape mismatch. Locked by the rewritten TestSnapshotRestore_FullStateRoundTrip, which now asserts these resource kinds SURVIVE a restart instead of asserting they don't"}
  template_versions: {status: ok, note: "2026-10-07: older template versions keep their content (template_versions.go); Get/Update/Delete{Email,InApp,Push,Sms,Voice}Template honor ?version=, UpdateTemplateActiveVersion pins an existing version or 'latest', Update with a non-latest version is a 400, DeleteTemplate with a version removes only that version (the last one removes the template), ListTemplateVersions returns CreationDate/LastModifiedDate per version. Version 1 is active at creation and stays active when new versions are cut (docs.aws.amazon.com/pinpoint/latest/userguide/message-templates-versioning.html: new versions are created 'without affecting the active version'); 'latest' pins the current latest; deleting the active version re-pins to the new latest. Guarded by TestTemplateVersionSelection/TestTemplateVersionUpdateRules/TestTemplateVersionDelete."}
gaps: []
items_still_open: []
structural_gaps:
  - "Export and import jobs only track state: no S3 object is written or read, so exports produce no files, imports register no endpoints, and segment-scoped exports report no TotalProcessed. Campaigns stay SCHEDULED because nothing is delivered."
  - "PayloadTooLargeException is not enforced where it cannot fire: the 74 modeled ops with no request body (GET/DELETE) and the 9 ops that do not model it (Tag ops, Create*Template); the other 39 are enforced (gopherstack-coib)."
deferred:                 # consciously not audited this pass (scope) — next pass targets
  - "GetApplicationDateRangeKpi/GetCampaignDateRangeKpi/GetJourneyDateRangeKpi always return an empty KpiResult.Rows — acceptable stub-shaped-but-real-state pattern (queries real backend, returns AWS-accurate empty analytics), not re-flagged"
  - "SendMessages has thin per-channel-type payload assertions (SMS/EMAIL/push body shape) — response envelope itself is fully covered, but content-shape assertions per channel type could be deepened in a future pass"
  - "PushTemplate/APNSPushNotificationTemplate/AndroidPushNotificationTemplate/DefaultPushNotificationTemplate sub-objects (ADM/APNS/Baidu/Default/GCM) are stored as generic map[string]any rather than field-validated structs, consistent with the project's existing convention for nested platform-override objects elsewhere in this file (Campaign.MessageConfiguration, Journey.Activities, etc.) — round-tripped but not field-validated. Not re-flagged as a gap since gopherstack does not field-validate equivalent nested objects anywhere else in this service either"
leaks: {status: clean, note: "no goroutines/timers spawned by this service; purgeAppStateLocked correctly frees all per-app maps on DeleteApp (verified by reading the function and its purgeTableByAppID/deletePrefixed helpers, leak_test.go covers it). This pass additionally fixed DeleteVoiceTemplate leaking its templateVersionHistory entry (only Delete{Email,InApp,Push,Sms}Template cleaned theirs up — VoiceTemplate was the odd one out); locked by new TestDeleteVoiceTemplate_ReleasesVersionHistory"}
---

## Notes

### 2026-10-10 (realism pass)

- Export/import jobs now move CREATED -> PROCESSING -> COMPLETED over an opt-in window (`Backend.SetLifecycleDelay`, `--lifecycle-pinpoint`, default 0 completes on first read) with CompletionDate, TotalPieces, CompletedPieces, TotalFailures and (exports without a segment) TotalProcessed = the app's endpoint count. Previously every job stayed CREATED forever.
- Export Definition echoes SegmentId/SegmentVersion and import Definition echoes ExternalId/DefineSegment/RegisterEndpoints (all were dropped). Import requires Format (CSV|JSON) and both jobs require `s3://` locations.
- Campaign Schedule.Frequency must be a Frequency enum value and StartTime IMMEDIATE or ISO 8601; CreateJourney honours State (it was always DRAFT) and rejects unknown states; journey transition failures carry a message. BadRequestException from these paths is 400 (was 500) and error bodies carry both `message` and `Message` without repeating the code.
- Kept lenient: import jobs still always materialise an IMPORT segment, and campaign SegmentId/SegmentVersion are not checked against existing segments.

### 2026-10-05 (gopherstack-fb5ao): secret-echo audit

Re-checked every channel Get/Update/GetChannels/Delete response (all share `toChannelResponse`)
against pinpoint@v1.42.4 types/types.go. APNS*/ADM/GCM-ServiceJson/Baidu-SecretKey/Certificate/
PrivateKey/TokenKey are not response members and are not emitted (HasCredential/HasTokenKey/
HasFcmServiceCredentials are computed); `TestChannelResponses_NoSecretsInRawBody` locks all
three read paths. Ambiguous, kept: `GCMChannelResponse.Credential` (types.go:3334) and
`BaiduChannelResponse.Credential` (types.go:1207) are SDK output members documented as the API
key itself, so the stored ApiKey is still echoed there; real AWS masking is unverified.

### 2026-09-19 (later same day): required-output-member re-verification, no new findings

Independent re-read of the census (`cmd/requiredoutputfields`) against HEAD
confirmed the sweep below (already committed at `1b9f9d3d8`) still holds:
`CreateCampaign`'s `SegmentId`/`SegmentVersion` fix is in place
(`handler_campaigns.go`), and spot-checks of the wrapper-heavy response
shapes (`CampaignResponse`, template `*Response` families, `EndpointsResponse`)
found no regressions. 0 additional fixes needed this pass.

### 2026-09-19: required-output-member re-sweep (gopherstack-r80d follow-up)

Cross-checked all 120 required members across 122 ops (cmd/requiredoutputfields census)
by direct code reading, including every op not already covered by a prior field-diff
pass (channels, jobs, templates listing, endpoints, application settings). One real gap
found and fixed: CreateCampaign — see the ops table entry. Everything else confirmed
already always-populated. Gates: gofmt/build/vet/race-test/golangci-lint all clean.

### 2026-09-18 (reqfielddiff tier-1): UpdateApplicationSettings.WriteApplicationSettingsRequest -- false positive

Tool flags the httpPayload wrapper type name itself. handler_applications_settings.go's
`incoming` struct already reads every real member (CampaignHook/Limits/QuietTime/
JourneyLimits/CloudWatchMetricsEnabled/EventTaggingEnabled) -- types.go:6962-7002.

Protocol: **restjson1**, `/v1/...` paths, service alias `mobiletargeting` (checked via
`httputils.ExtractServiceFromRequest`). Tags on every taggable resource use a **lowercase**
`"tags"` JSON key (confirmed against `deserializers.go`/`serializers.go` `object.Key("tags")`
call sites) while every other field is PascalCase — this looks like a bug if you're skimming
but is AWS-accurate; don't re-flag it.

### gopherstack-lffs (2026-08-20): re-audit of the 6flj wrapper-key sweep, and 5 real wrapper-key bugs found outside its scope

gopherstack-6flj's pinpoint pass (documented in `services/_WRAPPER_KEY_SWEEP_REMAINDER.md`)
correctly identified that pinpoint is flat/payload service-wide (every op's generated
`deserializeOpDocument<Op>Output` wrapper is dead code, confirmed by `cmd/bodyclass`: 120
flat/payload, 2 void, 0 wrapped) and correctly avoided making any top-level-wrapper-key "fix" —
its 5 reported bugs are all genuinely below the top level (nested `Definition`, missing
required members). None of that pass's verdicts were void or need withdrawal.

But that pass's own scope note ("Messaging ... unchanged this pass", "Phone ... unchanged this
pass") meant the message/OTP/phone-validate family was never re-diffed against the flat shape at
all — and it turned out to be the one place in the service where gopherstack really had fallen
into the trap the sweep was designed to catch, on **both** the request and response sides:
`SendMessages`, `SendUsersMessages`, `SendOTPMessage`'s responses, and `PhoneNumberValidate`'s
request+response were wrapped under a top-level key (`MessageResponse`,
`SendUsersMessageResponse`, `NumberValidateRequest`/`NumberValidateResponse`) that pinpoint's
real `awsRestjson1_serializeOp*`/`deserializeOp*` functions never write or read (confirmed
file+line in `pinpoint@v1.42.4/deserializers.go` and `serializers.go` for each). `VerifyOTPMessage`
had the same bug on its request only (response was already flat) — a real client's `Otp` value
never reached the backend, so verification silently fell back to the no-code
"was an OTP ever sent?" path regardless of the code actually sent, and `PutEvents`'s request was
wrapped under an `EventsRequest` key, so a real client's `BatchItem` was always read as empty and
every event silently vanished. All 6 ops fixed in both directions where applicable; see the `ops:`
entries above. Two pre-existing tests (`TestSendMessages_ResponseEnvelope`,
`TestSendUsersMessages_*`/`TestPhoneNumberValidate_*` raw-body assertions) had actively encoded
the wrapped shape as correct — these were "ratifying tests" for the bug, not for a fix; rewritten
to assert the flat shape. 6 new real-SDK-client tests
(`services/pinpoint/messages_wrapper_fix_test.go`) lock the fix; each was hand-reverted
individually (file swap, not git) and confirmed to fail with the exact predicted symptom before
being restored.

No other void verdicts found: cross-checked every `member` name `cmd/bodyclass` reports against
every JSON struct tag in `wire.go` service-wide (`grep` for `json:"<Member>"` per member) — the
only wrapper-shaped response structs in the entire file were the 4 fixed above (now removed).
Response handlers for the other 116 flat ops all write their `to*Response`/`*Response` struct
directly (no wrapping map), confirmed by reading every `httputils.WriteJSON` call site.

### Highest-severity finding this pass: the template family had systematic wire-shape drift

Field-diffing every `Create/Get/Update*Template` op against
`aws-sdk-go-v2/service/pinpoint/types` (not just re-trusting the prior pass's "ok" status, per
the audit brief's explicit instruction not to mark a family ok on a no-stub basis alone) found
that **every one of the five template types had real bugs**, not just the previously-flagged
voice template:

- **`DefaultSubstitutions` was wire-typed wrong on every template that has it (email/push/sms/voice).**
  The real `EmailTemplateRequest`/`EmailTemplateResponse`/`PushNotificationTemplateRequest`/
  `PushNotificationTemplateResponse`/`SMSTemplateRequest`/`SMSTemplateResponse`/
  `VoiceTemplateRequest`/`VoiceTemplateResponse` types all declare `DefaultSubstitutions *string`
  — confirmed against the deserializer (`jtv, ok := value.(string)`) and serializer
  (`ok.String(*v.DefaultSubstitutions)`) for each. gopherstack stored/serialized it as a nested
  JSON object (`map[string]any`) instead of the JSON-encoded string a real SDK client actually
  sends/receives. Fixed on `EmailTemplate`/`PushTemplate`/`SmsTemplate`/`VoiceTemplate` to a plain
  `string` field; a real client is expected to pass an already-`json.Marshal`ed string, same as it
  would to the real API.
- **Every template response was missing the required `TemplateType` field.** All five
  `*TemplateResponse` types mark `TemplateType` "This member is required" (`EMAIL`/`SMS`/`VOICE`/
  `PUSH`/`INAPP`). None of gopherstack's five template model structs had it at all — a real SDK
  client reading `output.EmailTemplateResponse.TemplateType` (etc.) always got the zero value.
  Fixed by adding the field to every template struct and populating it at create time.
- **`PushTemplate` had two INVENTED fields (`Body`, `Title`) that don't exist on the real wire.**
  `PushNotificationTemplateRequest`/`PushNotificationTemplateResponse` have no top-level
  `Body`/`Title` — per-platform body/title live inside `ADM`/`APNS`/`Baidu`/`Default`/`GCM` only
  (confirmed against `awsRestjson1_serializeDocumentPushNotificationTemplateRequest`, which has no
  `Body`/`Title` cases). Deleted both fields per the audit brief's "delete gopherstack-invented
  fields" rule. Also added the two real fields gopherstack was missing entirely: `ADM` and `Baidu`
  (the same generic-map treatment already used for `APNS`/`Default`/`GCM`), plus
  `RecommenderId`.
- **`SmsTemplate` had an INVENTED field (`SenderId`) that doesn't exist on the real wire.**
  `SMSTemplateRequest`/`SMSTemplateResponse` have no `SenderId` at all (confirmed against
  `awsRestjson1_serializeDocumentSMSTemplateRequest`) — `SenderId` is a *channel* setting
  (`SMSChannelRequest`), not a template field; the channel-side `SenderId` (in `channels.go`/
  `handler_channels.go`) is unaffected and correct. Deleted the invented field from
  `SmsTemplate`/`createSmsTemplateRequest`; added the real missing `RecommenderId` field.
- **`VoiceTemplate` (previously flagged `partial`) was missing six real fields**:
  `TemplateType`, `LastModifiedDate`, `DefaultSubstitutions`, `LanguageCode`,
  `TemplateDescription`, `Version`, `VoiceId`. All added; `UpdateVoiceTemplate` now advances
  `Version`/`LastModifiedDate` the same way every other `Update*Template` does (it previously did
  neither).
- **`InAppTemplate` was missing `TemplateType` and `CustomConfig`** (`map[string]string`, a real
  field on `InAppTemplateRequest`/`InAppTemplateResponse`). Added both.

All test files under `templates_*_test.go` that exercised the invented fields (`TestSMSTemplate_SenderID`,
`TestSMSTemplate_UpdateSenderID`, the top-level `Body`/`Title` assertions in
`TestPushTemplate_PerPlatformOverrides`/`TestPushTemplate_UpdatePerPlatform`) were rewritten to
exercise the real fields instead (renamed to `TestSMSTemplate_RecommenderID`/
`TestSMSTemplate_UpdateRecommenderID`; push tests now nest `Body`/`Title` inside `Default`, and
also cover `ADM`/`Baidu`). New tests lock every added field:
`TestVoiceTemplate_FullFieldSet`, `TestEmailTemplate_TemplateType`,
`TestInAppTemplate_TemplateTypeAndCustomConfig`, and the rewritten
`TestEmailTemplate_DefaultSubstitutions` (now asserts the string wire shape instead of a nested
object).

### Second-highest-severity finding: persistRegistry() excluded most of the backend's state

The prior pass documented this as a known gap rather than fixing it (see the 2026-07-12 gaps
list, now empty). `voiceTemplates`/`endpoints`/`eventStreams`/`channels` are `store.Table`-backed
the same as every persisted resource kind — they simply weren't registered in
`persistRegistry()`. `appSettings`/`campaignVersions`/`segmentVersions`/
`templateVersionHistory`/`campaignActivities`/`journeyRuns`/`appEvents`/`sentMessages`/
`otpCodes` are map-shaped (`map[string][]T` / `map[string]T`, not `map[string]*T`) so they can't
go through `store.Table` (which requires a pure key function on one concrete pointer type), but
every value type is already a plain JSON-friendly struct, so they're persisted as direct fields
on `backendSnapshot` instead of a separate DTO. `pinpointSnapshotVersion` bumped 1→2 so an
old-shape snapshot is cleanly discarded (the existing version-mismatch path already did this —
`resetMapStateLocked`/`nonNil*Map` helpers added so the discard path and a snapshot from before
these fields existed both leave every map non-nil, never triggering a nil-map write panic).

### Third finding: GetCampaignVersion/GetSegmentVersion silently fell back to the current resource

Flagged as an open question in the prior pass ("low confidence on whether this is intentional
leniency vs a bug"). Resolved this pass by checking AWS's own API reference docs for
`/v1/apps/{appId}/campaigns/{campaignId}/versions/{version}`: the documented response table
lists `404 NotFoundException` as "The request failed because the specified resource was not
found" — a requested version number absent from history is exactly that case. Fixed both ops to
404 instead of substituting the current campaign/segment under the wrong `Version` number in the
response (which would be actively misleading to a caller who explicitly asked for e.g. version 3
and silently got version 7's content labeled `"Version": 7`).

### Fourth finding: SMS channel and Email channel wire hygiene

- `updateSMSChannelRequest` accepted `PromotionalMessagesPerSecond`/`TransactionalMessagesPerSecond`
  from the request body and echoed back whatever the caller sent. The real `SMSChannelRequest` has
  no such fields — they exist only on `SMSChannelResponse` as AWS-computed account throughput. No
  real SDK client can send them (there's no field on the Go request struct to set), so this was
  harmless in practice, but per the audit brief's field-diff instruction it's wire-shape noise
  that shouldn't exist. Deleted from the request type.
- `updateEmailChannelRequest` was missing `OrchestrationSendingRoleArn`, a real field on both
  `EmailChannelRequest` and `EmailChannelResponse`. Added.

### DeleteVoiceTemplate template-version-history leak

`DeleteVoiceTemplate` was the only one of the five `Delete*Template` ops that didn't clean up its
`templateVersionHistory[name+"/VOICE"]` entry — `Delete{Email,InApp,Push,Sms}Template` all
`delete()` their corresponding key, `DeleteVoiceTemplate` didn't. Fixed; locked by
`TestDeleteVoiceTemplate_ReleasesVersionHistory` in `leak_test.go`.

### funlen nolint removed

`Handler.GetSupportedOperations` carried `//nolint:funlen` over a ~140-line literal list of
operation-name strings. Decomposed into one small per-resource-family helper function each
(`supportedOpsAppFamily`, `supportedOpsCampaignFamily`, ...), concatenated by the now-short
`GetSupportedOperations`. No package-level state introduced — each helper returns a fresh local
slice, so there was no need for a `sync.OnceValue`/`gochecknoglobals` route-table pattern here
(that pattern is for lookup tables consulted per-request; this list is built once per call and is
cheap either way).

### Traps for the next auditor (looks-wrong-but-correct)

- `GetApplicationDateRangeKpi`/`GetCampaignDateRangeKpi`/`GetJourneyDateRangeKpi` always return
  an empty `KpiResult.Rows` slice. This is intentional — gopherstack has no analytics engine to
  compute real KPI rows, and an empty-but-correctly-shaped result is the honest emulation choice
  (not a disguised no-op, since the ops do validate the parent resource exists and return the
  real response envelope). Do not re-flag without a concrete plan for synthesizing KPI data.
- `UpdateTemplateActiveVersion` is a no-op on the version-history data structure (the last
  entry in `templateVersionHistory` is always the active version; its Version member is not read), but it still validates the template exists and returns
  `NotFoundException` correctly, and returns the real `202 Accepted` envelope. Confirmed correct,
  not a stub.
- `tags` uses a lowercase JSON key while everything else is PascalCase (see protocol note above)
  — this is real AWS behavior, not a bug.
- `ADM`/`APNS`/`Baidu`/`Default`/`GCM` on `PushTemplate`, and `Attributes`/`Dimensions`/etc.
  elsewhere in this service, are intentionally generic `map[string]any` rather than fully typed
  structs — this matches the project's existing convention for nested platform-override objects
  (`Campaign.MessageConfiguration`, `Journey.Activities`, ...) and is round-tripped, not
  field-validated, by design. Do not re-flag as a gap without a concrete plan to type every nested
  object in the service consistently.

### Persistence

`persistence.go`'s `Snapshot`/`Restore` now round-trips the ENTIRE backend: every
`store.Table`-backed resource (`apps`, `campaigns`, `channels`, `emailTemplates`, `endpoints`,
`eventStreams`, `exportJobs`, `importJobs`, `inAppTemplates`, `journeys`, `pushTemplates`,
`recommenders`, `segments`, `smsTemplates`, `voiceTemplates`) through `store.Registry`, plus the
map-shaped state (`appSettings`, `campaignVersions`, `segmentVersions`,
`templateVersionHistory`, `campaignActivities`, `journeyRuns`, `appEvents`, `sentMessages`,
`otpCodes`) as direct JSON fields on `backendSnapshot`. `pinpointSnapshotVersion` is `2`; an
older-version (or otherwise shape-mismatched) snapshot is discarded and the backend starts
empty rather than attempting a partial decode, same policy as before, now also resetting the
map-shaped state to non-nil empty maps on that path.

## 2026-08-30: paginated-listing reproducibility sweep (unstable page-boundary drop)

Targeted class: an offset-based cursor (`pkgs/page.New` for `GetApps`, the hand-rolled
`applyPageParams`/base64-offset scheme for `GetCampaigns`/`GetJourneys`/`GetSegments`)
over a listing re-sorted from a `*store.Table` map walk on every call. Read all 6
`sort.Slice` sites in the service.

**Found and fixed, 4 sites**: `GetApps` (`apps.go`), `GetCampaigns` (`campaigns.go`),
`GetJourneys` (`journeys.go`), `GetSegments` (`segments.go`) all sorted solely by `Name`.
None of `CreateApp`/`CreateCampaign`/`CreateJourney`/`CreateSegment` checks for an
existing `Name` -- real Pinpoint doesn't require these names to be unique either. Because
these four use *offset*-based pagination (not a value cursor), the bug isn't a
deterministic single-call drop like a Marker cursor -- it's that the full list gets
re-sorted from a fresh, differently-ordered map walk on every page request, so a tie
group's relative order can shuffle between the call serving page 1 and the call serving
page 2, silently dropping or duplicating members at the offset boundary. Proven with
`TestHandler_GetApps_DuplicateNames_NoDropOrDupAcrossPages` (`apps_test.go`),
`TestHandler_GetCampaigns_DuplicateNames_NoDropOrDupAcrossPages` (`campaigns_test.go`),
`TestHandler_GetJourneys_DuplicateNames_NoDropOrDupAcrossPages` (`journeys_test.go`), and
`TestHandler_GetSegments_DuplicateNames_NoDropOrDupAcrossPages` (`segments_test.go`),
each looped 30x (map-iteration-dependent, so it doesn't reproduce every run) -- all four
confirmed failing against unmodified code, passing after. Fixed by sorting on `(Name,
ID)` in all four functions, `ID` being each table's own unique key
(`appKeyFn`/`campaignKeyFn`/`journeyKeyFn`/`segmentKeyFn`).

**Confirmed safe**: `GetRecommenderConfigurations` sorts by `ID` (`recommenderKeyFn`,
unique) -- unaffected. The combined multi-type template listing (`templates.go`) sorts by
`(TemplateName, TemplateType)`; `TemplateName` is each per-type table's own key
(`emailTemplateKeyFn`/etc.), so within one type it's already unique, and the `TemplateType`
tiebreak disambiguates across types -- confirmed already correct, no fix needed.

**Confirmed ignoring pagination entirely** (a different, disclosed completeness gap, not
this pass's target -- can't drop a record at a page boundary that never truncates):
`GetExportJobs`, `GetImportJobs`, `ListTemplates`, `ListTemplateVersions`, `GetChannels`,
`GetUserEndpoints`, `GetRecommenderConfigurations` all return every item unbounded, with
no `maxResults`/`pageSize`/`NextToken` support at all (`grep -rln NextToken
services/pinpoint/*.go` finds only `handler_apps.go`, `handler_campaigns.go`,
`handler_journeys.go`, `handler_segments.go`). Real Pinpoint paginates several of these;
left as-is, out of this pass's scope.

**Test-suite gap this pass filled**: the pre-existing `TestHandler_GetAppsPagination` and
`TestHandler_GetAppsContinuation` only ever used distinct app names
(`app-a`/`app-b`/`app-c`) -- no existing test in the service constructed a tie or compared
item identity across a paginated walk before this pass.

Gate output (this pass, `services/pinpoint/` only): `go build ./services/pinpoint/...`
clean; `go vet ./services/pinpoint/...` clean; `go test ./services/pinpoint/... -race
-count=1` -- `ok`; `golangci-lint run ./services/pinpoint/...` -- `0 issues.`

## 2026-08-30 gopherstack-wlo1: error-envelope sweep, confirmed clean

Pinpoint is restjson1 (`aws-sdk-go-v2/service/pinpoint@v1.42.4`:
`awsRestjson1_` prefix). Read all 122 `deserializeOpError` functions in
`deserializers.go` (122-of-122, not sampled): all identically call
`restjson.GetErrorInfo(decoder)` (`aws-sdk-go-v2@v1.43.4`
`aws/protocol/restjson/decoder_util.go`) after checking the
`X-Amzn-ErrorType` response header, and `GetErrorInfo` itself checks body
key `Code` before `__type` (tag `json:"__type"`), with `Message`/`message`
for the message. `handler.go`'s `writeErrorResponse` writes
`{"message": ..., "__type": ...}` with no header -- satisfies the body
`__type` fallback (header absent -> `jsonCode` from body is used). Grepped
every `writeErrorResponse` call site (215) and every direct
`http.Status{Bad,NotFound,...}` use in the package: all route through
`writeErrorResponse`, no bypass found.

No bug found. Added `TestErrorEnvelope_GetAppNotFoundDecodesToTypedError`
(`error_envelope_test.go`), driving a real `pinpointsdk.Client` through
`GetApp` for a nonexistent app: asserts `errors.As` unwraps to the concrete
`*types.NotFoundException`, and separately asserts on the raw response
bytes for the same case (raw HTTP request needs an `Authorization` header
naming the SigV4 credential scope `mobiletargeting` -- Pinpoint's actual
signing name, not `pinpoint` -- since `RouteMatcher` reads it via
`httputils.ExtractServiceFromRequest`). Passed against unmodified code,
confirming this service's error envelope was already wire-correct.

Gates (this pass, `services/pinpoint/` only): `go build`, `go vet`,
`go test -race -count=1`, `golangci-lint run` -- all clean.

## 2026-08-31: error-envelope sweep (gopherstack-uox6, errtargetaudit)

`errtargetaudit -dir pinpoint` reported 5 class-A findings, all
`code=ConflictException mechanism=sentinel reference`, ops
`[CreateEmailTemplate CreateInAppTemplate CreatePushTemplate
CreateSmsTemplate CreateVoiceTemplate]`. This service's error matching is
`awsRestjson1_deserializeOpError<Op>` (per-op switch in
`deserializers.go`). Verified each op's own switch
(pinpoint@v1.42.4): all five declare exactly `[BadRequestException,
ForbiddenException, InternalServerErrorException,
MethodNotAllowedException, TooManyRequestsException]` — no
`ConflictException` at all. `UpdateJourney` is the package's only op that
legitimately declares `ConflictException`. All 5 real, 0 false positives.

**Root cause (1 shared call site, all 5 ops)**: `handleCreateTemplate`
(`handler_templates.go`) has a single `errors.Is(creationErr,
ErrAlreadyExists)` case shared by all five `CreateXTemplate` REST paths,
writing `409 ConflictException`. `ErrAlreadyExists` has exactly 5 emission
sites (`templates.go`, one per Create op) and this is its only consumer
in the package, so this is not really a "sentinel correct for most
callers" case — 0 legitimate callers exist for the code this site was
emitting. Fixed by changing the one shared case to `400
BadRequestException` (the closest declared client-error type, same
resolution as this campaign's other "no NotFound/Conflict type declared"
findings). `ErrAlreadyExists` itself is untouched.

5 existing tests asserted only the HTTP status
(`TestDuplicateEmailTemplate`, `TestDuplicateInAppTemplate`,
`TestVoiceTemplate_DuplicateRejected`, `TestDuplicatePushTemplate`,
`TestDuplicateSmsTemplate` — `templates_email_test.go`,
`templates_test.go`, `templates_push_test.go`), each a single
`assert.Equal(t, http.StatusConflict, rec2.Code)`; corrected in place to
`http.StatusBadRequest`, assertion count unchanged (1 each). New
`TestCreateTemplate_DuplicateName_RealClient`
(`errtargetaudit_duplicate_template_test.go`, 5 subtests) drives the real
`aws-sdk-go-v2/service/pinpoint` client and asserts `errors.As` unwraps to
`*types.BadRequestException`, not `*types.ConflictException`; confirmed
all 5 fail against unmodified code (`api error ConflictException`).

Gates: `go build`, `go vet` (repo-wide, clean), `go test -race -count=1`,
`golangci-lint run` — all clean (`./services/pinpoint/...`).

### gopherstack-coib (2026-09-06): PayloadTooLargeException wired for the ops with an observable request body

`PayloadTooLargeException` (`pinpoint@v1.42.4/types/errors.go:179`) is modeled by 113 of the
122 ops with a `deserializeOpError<Op>` function (digit-safe-extracted:
`awk "/^func awsRestjson1_deserializeOpError<Op>\(/,/^}/" deserializers.go | grep -oE
'"[A-Za-z0-9]+"'`) but the handler never emitted it. `types/errors.go`'s doc comment on the
type ("Provides information about an API request or response.") is generic boilerplate shared
verbatim by all 8 exception types in that file, not resource-specific documentation, so it
carries no numeric information.

The pinned SDK has no numeric size field to verify a threshold against, so the number is
**sourced from AWS documentation, not the SDK**: https://docs.aws.amazon.com/pinpoint/latest/developerguide/quotas.html,
API request quotas section, verbatim: "The maximum size of an invocation (request and response)
payload is 7 MB, unless otherwise specified for a particular type of resource." That qualifier
matters: the same page specifies smaller limits for two resource types --

- Event ingestion quotas: "Maximum size of a request | 4 MB" (supersedes the general 7 MB for
  `PutEvents`).
- Endpoint quotas: "Endpoint size | Maximum size 15 KB" (supersedes the general 7 MB for a
  single `UpdateEndpoint` body). The same table's `EndpointBatchItem`/`EndpointBatchRequest`
  row reaffirms the general 7 MB for `UpdateEndpointsBatch` rather than overriding it, so that
  op keeps the general limit.

A single blanket 7 MB check across every op would have contradicted the page it cites, so
implementation is scoped: the general 7 MB ceiling (`maxInvocationPayloadBytes`,
`payload_size.go`) applies to every op below that models the exception and has no more specific
documented limit; `PutEvents` and `UpdateEndpoint` get their own, smaller constants.

**39 ops enforced** (every write handler where `httputils.ReadBody`'s raw byte length is
observable before JSON-decoding): `CreateApp`, `CreateCampaign`, `CreateExportJob`,
`CreateImportJob`, `CreateJourney`, `CreateRecommenderConfiguration`, `CreateSegment`,
`PhoneNumberValidate`, `PutEventStream`, `PutEvents`, `RemoveAttributes`, `SendMessages`,
`SendOTPMessage`, `SendUsersMessages`, `Update{Adm,Apns,ApnsSandbox,ApnsVoip,ApnsVoipSandbox,
Baidu,Email,Gcm,Sms,Voice}Channel`, `UpdateApplicationSettings`, `UpdateCampaign`,
`UpdateEndpoint`, `UpdateEndpointsBatch`, `Update{Email,InApp,Push,Sms,Voice}Template`,
`UpdateJourney`, `UpdateJourneyState`, `UpdateRecommenderConfiguration`, `UpdateSegment`,
`UpdateTemplateActiveVersion`, `VerifyOTPMessage`.

**Deliberately left unenforced**, both disclosed as `gaps` above:

- The other 74 ops that model `PayloadTooLargeException` are GET/DELETE ops with no
  meaningful request body in this handler (an empty body can never exceed any positive
  threshold), plus the 9 ops the SDK does *not* model the exception on at all
  (`TagResource`/`UntagResource`/`ListTagsForResource`,
  `Create{Email,InApp,Push,Sms,Voice}Template`) are untouched. AWS's own exception applies to
  the response side too ("invocation (request **and response**) payload"), which would in
  principle apply to these read ops' output, but this backend has no chokepoint that measures
  an assembled response body's size before writing it, and retrofitting one is a materially
  larger change than wiring the modeled-but-unemitted exception this bug is about.
- `PutEvents`' per-individual-event quota (1,000 KB) is enforced by `putEventsExceedsEventQuota`, which measures each event's raw bytes.

7 MB / 4 MB are implemented as `7 * 1024 * 1024` / `4 * 1024 * 1024` bytes (binary, not decimal)
to match this repo's existing convention for AWS's own "MB" quota language
(`pkgs/httputils.MaxRequestBodyBytes` documents Lambda's "6 MB" synchronous-invoke limit as
6 MiB); 15 KB is `15 * 1024` bytes for the same reason.

Regression coverage: `payload_size_test.go` boundary-tests all three thresholds (at-limit
succeeds, one byte over is rejected with `PayloadTooLargeException`/413) via `CreateApp`
(general), `PutEvents` (event-specific, plus a case between 4 MB and 7 MB proving the specific
limit — not the general one — governs), and `UpdateEndpoint` (endpoint-specific, plus a case
between 15 KB and 7 MB proving the same). All three failed against pre-fix code (verified by
reverting the 15 touched files to `HEAD`, confirming the package still built, running the new
tests to see them fail with the exact predicted status-code mismatch, then restoring the fix
byte-for-byte).

## 2026-09-08: writeErrorResponse nil-on-write fall-through audit (gopherstack-246v) -- found and fixed

Part of the sweep following the elasticache fix (gopherstack-8haq): `writeErrorResponse`
(`handler.go:506`) writes the JSON error body and unconditionally `return nil`s. Any helper
that rejects via `return writeErrorResponse(...)` and is called by code storing and checking
the result would get a silent nil and fall through past the rejection.

**Method (mechanical).** A `go/parser`/`go/ast` script over every non-test file in this
package (26k lines, the largest in this batch after quicksight, flat, no subdirectories)
computed the fixed-point closure seeded with `writeErrorResponse`: find every function with a
bare `return <sink>(...)`, add it, repeat to convergence. `ServeHTTP` (`handler.go:383`,
returned as-is by `Handler()` and registered directly with echo) is pinpoint's dispatch
entry; its own unrecognized-path fallback and every `dispatchXxx` sub-router it calls end
their default cases in a direct `return writeErrorResponse(...)`, pulling them into the
closure automatically along with the ~85 `handleXxx` op handlers those routers call — no
separate dispatch/non-dispatch partition was needed, since the same call-site sweep covers
both.

The closure converged at 107 functions. Every call site of every one of those 107 was
re-walked and classified: 340 total call sites. 336 are `return <fn>(...)` (direct-return,
safe) -- this includes 3 sites where `writeErrorResponse`'s result is stored but explicitly
discarded (`_ = writeErrorResponse(...)`) inside a `bool`-returning checked-helper
(`unmarshalBody`, `checkPayloadSize`, mirroring mwaa's `decodeJSONBody` pattern), which is
safe: callers check the returned `bool`, never the discarded `error`.

**One broken instance found**, at `handler_templates.go:355` (now fixed) in
`handleUpdateTemplate`:

```go
if updateErr := h.applyTemplateUpdate(c, body, templateName, templateType); updateErr != nil {
    return updateErr
}
httputils.WriteJSON(c.Request().Context(), c.Response(), http.StatusAccepted,
    messageBodyResponse{Message: acceptedMessage})
return nil
```

`applyTemplateUpdate` and the five `update{Email,InApp,Push,SMS,Voice}TemplateFromBody`
functions it dispatched to each had exactly one caller and each rejected (unknown template
type, invalid JSON body, or a backend error such as the template not existing) via a direct
`return writeErrorResponse(...)` / `return writeNotFoundOrInternal(...)` — correct in
isolation, but that made `applyTemplateUpdate` return `nil` on *every* path, success or
rejected. `handleUpdateTemplate`'s `updateErr != nil` guard therefore never fired, and a
rejected `PUT /v1/templates/{name}/{type}` always fell through to writing a second, spurious
`202 Accepted` response on top of the already-committed rejection.

Unlike elasticache's instance, no double *backend* mutation results (none of the five
`update*FromBody` functions call the backend again after a rejection), so the observable
damage is a corrupted HTTP response body, not a phantom-created resource. Status code alone
does not distinguish fixed from broken: echo's own `Response.WriteHeader` guards on
`Committed` and silently drops the second status, so `rec.Code` is 404 either way. But the
`httptest.ResponseRecorder` used by this package's tests has no `Content-Length`
enforcement (unlike a real `net/http` server, which would return `http.ErrContentLength`
from the second `Write` and truncate it) — so the second write's bytes land in `rec.Body`
verbatim. `TestUpdateTemplate_RejectedUpdate_DoesNotDoubleWrite`
(`handler_templates_rejection_test.go`) asserts on that: against unmodified code it fails
with body
`{"__type":"NotFoundException","message":"NotFoundException: app not found"}{"Message":"Accepted"}`
(concatenated, invalid JSON; `json.Unmarshal` on it fails with `invalid character '{' after
top-level value`), and an `echo: response already written to client` ERROR log fires from
echo's own guard. Confirmed failing against the pre-fix tree before applying the fix, then
passing after.

**Fix** (one caller at each level, so per the elasticache pattern: raw unwritten error mapped
at the call site, no sentinel needed): `applyTemplateUpdate` and the five
`update*TemplateFromBody` functions no longer take `*echo.Context` or write anything — they
return the raw backend error, or the existing `errInvalidRequestBody` sentinel (already used
elsewhere in this file for the same "bad JSON" case) for a decode failure, or a new
`errUnknownTemplateType` sentinel for an unrecognized type. `handleUpdateTemplate` maps and
writes the result exactly once, directly returning in every branch.

Gates: `GOTOOLCHAIN=go1.27.0 golangci-lint run ./services/pinpoint/...` 0 issues;
`GOTOOLCHAIN=go1.27.0 go test -race ./services/pinpoint/...` ok (includes the new
regression test). No handler dispatch table changed, so no repo-wide blast-radius run was
needed beyond the package itself.

## 2026-09-08 gopherstack-os7o: UpdateJourney's BadRequestException on an ACTIVE journey retargeted to ConflictException

Filed title-only ("UpdateJourney returns BadRequestException where ConflictException may
fit"), hedged. Enumerated every `BadRequestException` emission reachable from
`UpdateJourney`: two sites. (1) `unmarshalBody` (`handler.go`), on malformed JSON --
a real syntax error, correct as-is, unchanged. (2) `handler_journeys.go`'s
`errors.Is(backendErr, awserr.ErrInvalidParameter)` branch in `handleUpdateJourney`,
wrapping `ErrJourneyActive` (`errors.go`), emitted from `journeys.go`'s
`UpdateJourney` when `j.State == journeyStateActive` -- the only condition that function
checks before applying field updates.

Read `UpdateJourney`'s full modeled error set from
`awsRestjson1_deserializeOpErrorUpdateJourney` (`pinpoint@v1.42.4` `deserializers.go:18741`,
switch at `18781-18800+`): `BadRequestException`, `ConflictException`,
`ForbiddenException`, `InternalServerErrorException`, `MethodNotAllowedException`,
`NotFoundException`, `PayloadTooLargeException`, plus `TooManyRequestsException` further
down (truncated in the read range but present per the errtargetaudit sweep's count).
Both `types/errors.go`'s `BadRequestException` and `ConflictException` doc comments are
identical generic boilerplate ("Provides information about an API request or response.") --
the Go SDK carries no per-type distinction, consistent with gopherstack-coib's finding on the
same file.

Second oracle, decisive: botocore's `pinpoint/2016-12-01/service-2.json.gz`. `UpdateJourney`'s
own `errors` list carries **per-operation** documentation distinct from the generic shape
docs: `BadRequestException` -- "The request contains a syntax error (BadRequestException)";
`ConflictException` -- "The request failed due to a conflict with the current state of the
specified resource (ConflictException)". Rejecting a structurally-valid `UpdateJourney`
request solely because the target journey is currently ACTIVE is exactly "a conflict with
the current state of the specified resource," not a syntax error -- the request body itself
is fine. This also lines up with gopherstack-uox6 (2026-08-31)'s finding that `UpdateJourney`
is the package's only op that legitimately declares `ConflictException`, which until this
fix nothing in the package ever emitted.

**Verdict: (a) wrong code, fixed.** `ErrJourneyActive` (`errors.go`) now wraps
`awserr.ErrConflict` instead of `awserr.ErrInvalidParameter`; `handleUpdateJourney`
(`handler_journeys.go`) gained an `errors.Is(backendErr, awserr.ErrConflict)` branch writing
`409 ConflictException`, following the exact pattern already used by `handleCreateApp`
(`handler_apps.go:98-99`).

**Pre-existing test asserted the old code**: `TestJourneyUpdate_BlockedWhenActive`
(`journeys_test.go`) asserted only `http.StatusBadRequest` on the update-while-ACTIVE path.
Updated in place to assert `http.StatusConflict` plus the response body's `__type` ==
`"ConflictException"`; confirmed it fails against unmodified code first, with the exact body
`{"__type":"BadRequestException","message":"BadRequestException: journey is ACTIVE and cannot
be modified"}`. Added `TestJourneyUpdate_BlockedWhenActive_RealClient`, driving the real
`aws-sdk-go-v2/service/pinpoint` client and asserting `errors.As` unwraps to
`*types.ConflictException` and explicitly does NOT unwrap to `*types.BadRequestException` --
the errors.As-matching concern this whole error-code campaign exists to catch.

Gates: `GOTOOLCHAIN=go1.27.0 golangci-lint run ./services/pinpoint/...` -- 0 issues;
`GOTOOLCHAIN=go1.27.0 go test -race ./services/pinpoint/...` -- ok.

## 2026-09-12 (gopherstack-n3zi: typed-client coverage)

Typed-coverage pass (not a general audit): drove 75 previously
typed-client-blind ops through the real `aws-sdk-go-v2/service/pinpoint`
client (`realclient_campaigns_and_channels_test.go`, 10 subtests) -- census
47/122 -> 122/122 typed-covered (0 remaining). Three real wire/logic bugs
found and fixed, every one caught only by a decoded typed-client value:

1. `UpdateEndpointsBatch`'s request decoder expected `Item` as a JSON
   object keyed by endpoint ID; real `EndpointBatchRequest.Item` is a JSON
   ARRAY of `EndpointBatchItem` (each carrying its own `Id` field --
   confirmed against `awsRestjson1_serializeDocumentEndpointBatchRequest`,
   which calls `...ListOfEndpointBatchItem`) -- every real client's batch
   update failed `json.Unmarshal` outright (array into a map), so this op
   never worked at all. Fixed the wire struct to a slice and converted to
   the backend's map keying inside the handler. Two pre-existing raw-body
   tests encoding the old (wrong) map shape were updated to the real array
   shape, not weakened. `wire.go`, `handler_endpoints.go`,
   `endpoints_test.go`.
2. `GetChannels`' response map was keyed by the lowercase URL path segment
   (`"email"`, copied verbatim from the REST path literal
   `/channels/email`) instead of the canonical uppercase channel-type
   constant (`"EMAIL"`) that real `ChannelsResponse.Channels` is keyed by
   -- a real client's `Channels["EMAIL"]` lookup always missed. Fixed by
   upper-casing the key; two pre-existing tests asserting the lowercase key
   updated to uppercase. `handler_channels.go`, `channels_test.go`.
3. `JourneyRunExecutionActivityMetricsResponse`'s activity-identifier field
   was wire-named `ActivityId`; the real field is `JourneyActivityId` --
   always decoded empty for a real client. `wire.go`.

Accept-and-drop, reconfirmed not fixed (already disclosed, out of scope):
`JourneyRunExecutionActivityMetricsResponse.ActivityType` (a required real
member) has no backing state in this emulator -- activities aren't
classified by type here -- GAP, not fabricated.

Gates: `go build ./...` clean, `go vet ./services/pinpoint/...` clean,
`go test -race -count=1 ./services/pinpoint/...` and
`./pkgs/persistence/...` pass, `golangci-lint run --new-from-rev=HEAD
./services/pinpoint/...` 0 issues, `go run ./cmd/paritylint` 0 FAIL. No
persisted-struct fields changed; no version bump.

## 2026-10-03 (gopherstack-uox6, value-semantics sweep)

Recorded: RemoveAttributes `Blacklist` says "a glob pattern that an attribute name must match" (`types.UpdateAttributesRequest`); only a trailing `*` is implemented because the SDK does not define the glob grammar (`?`, character classes, mid-string `*`).

## 2026-10-04 (gopherstack-jrfzw multi-region)

pinpoint is region-isolated: apps, campaigns, segments and journeys live per region. Per-region sibling handlers via `pkgs/regionpeers`; snapshots gain an additive `regions` key only when a sibling exists (no version bump; older snapshots restore). `NewHandler` alone stays single-region. Proof: `TestHandler_MultiRegionIsolation`, `TestHandler_MultiRegionPersistence`, `TestRegionIsolation/pinpoint`. Limitation: the dashboard shows the home region only. The tagging bridge lists the request region and resolves Tag/Untag by ARN region. `TestHandler_MultiRegionReset` covers Reset.

## 2026-10-05 (reqfielddiff tier-2 pagination)

GetApps, GetCampaigns, GetSegments, GetJourneys, GetCampaignActivities, GetCampaignVersions, GetSegmentVersions, GetExportJobs, GetImportJobs, GetSegmentExportJobs, GetSegmentImportJobs, GetJourneyRuns, GetRecommenderConfigurations, ListTemplates and ListTemplateVersions page through `pageSlice` (handler.go): query members `page-size` and `token` (`next-token` on the template ops), serializers.go:3485,6978 pinpoint@v1.42.4; default 100; NextToken only when truncated; malformed values return 400 BadRequestException. GetApps previously read the wrong key (`pageSize`) and is fixed. Export and import jobs sort by ID; export jobs now record the request SegmentId so GetSegmentExportJobs filters by segment. The *DateRangeKpi and Journey*ExecutionMetrics page members are documented "not supported for application, campaign, and journey metrics" (types doc), so those findings are recorded false positives. Proof: `TestRealClient_ListOpsHonourPageSize`, `TestRealClient_SegmentExportJobsFilterBySegment`, `TestRealClient_ListOpsRejectBadPaging`.

## 2026-10-05 (gopherstack-uox6 pass 6, value semantics)

CreateRecommenderConfiguration stores RecommendationProviderIdType PINPOINT_ENDPOINT_ID and RecommendationsPerMessage 5 when omitted (types.go:1900-1940). Campaign, segment, journey and application-settings updates were read against their shapes: the SDK doc comments state no further defaults.

## 2026-10-05 (reqfielddiff tier-1/2 pass 8)

RECORDED: the seven *DateRangeKpi / journey execution metrics ops ignore page-size/next-token; they always return empty rows (no analytics engine), so there is nothing to page.

## 2026-10-05 (reqfielddiff -adjudicated tier-2)

- GetApplicationDateRangeKpi.NextToken: always-empty, there is no analytics subsystem so the result carries no rows and no page is ever due.
- GetApplicationDateRangeKpi.PageSize: always-empty, there is no analytics subsystem so the result carries no rows and no page is ever due.
- GetCampaignDateRangeKpi.NextToken: always-empty, there is no analytics subsystem so the result carries no rows and no page is ever due.
- GetCampaignDateRangeKpi.PageSize: always-empty, there is no analytics subsystem so the result carries no rows and no page is ever due.
- GetJourneyDateRangeKpi.NextToken: always-empty, there is no analytics subsystem so the result carries no rows and no page is ever due.
- GetJourneyDateRangeKpi.PageSize: always-empty, there is no analytics subsystem so the result carries no rows and no page is ever due.
- GetJourneyExecutionActivityMetrics.NextToken: unmodeled subsystem, there is no analytics engine so the result is one fixed metrics map with no row list, so no page is ever due.
- GetJourneyExecutionActivityMetrics.PageSize: unmodeled subsystem, there is no analytics engine so the result is one fixed metrics map with no row list, so no page is ever due.
- GetJourneyExecutionMetrics.NextToken: unmodeled subsystem, there is no analytics engine so the result is one fixed metrics map with no row list, so no page is ever due.
- GetJourneyExecutionMetrics.PageSize: unmodeled subsystem, there is no analytics engine so the result is one fixed metrics map with no row list, so no page is ever due.
- GetJourneyRunExecutionActivityMetrics.NextToken: unmodeled subsystem, there is no analytics engine so the result is one fixed metrics map with no row list, so no page is ever due.
- GetJourneyRunExecutionActivityMetrics.PageSize: unmodeled subsystem, there is no analytics engine so the result is one fixed metrics map with no row list, so no page is ever due.
- GetJourneyRunExecutionMetrics.NextToken: unmodeled subsystem, there is no analytics engine so the result is one fixed metrics map with no row list, so no page is ever due.
- GetJourneyRunExecutionMetrics.PageSize: unmodeled subsystem, there is no analytics engine so the result is one fixed metrics map with no row list, so no page is ever due.

## 2026-10-05 (undeclared response members)

Dropped CloudWatchMetricsEnabled/EventTaggingEnabled from ApplicationSettingsResource and Arn from JourneyResponse; renamed CleansedPhoneNumberNationalFormat to CleansedPhoneNumberNational and ActivityId to JourneyActivityId to match the SDK.
