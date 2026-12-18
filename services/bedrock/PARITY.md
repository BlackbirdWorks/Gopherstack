service: bedrock
sdk_module: aws-sdk-go-v2/service/bedrock@v1.76.0
last_audit_commit: d9715a7fd
last_audit_date: 2026-10-07
overall: A            # RESTORED A-->A (parity-5, 2026-07-31, follow-up pass): the
                      # dispatchDocumentOps routing bug that caused the prior A->A- downgrade
                      # is fixed and proven. Re-verified both real wire shapes against the
                      # vendored SDK's request snapshots (aws-sdk-go-v2/service/bedrockagent
                      # IngestKnowledgeBaseDocuments.request.snap: PUT to the base
                      # .../documents path; ListKnowledgeBaseDocuments.request.snap: POST to
                      # that same base path; DeleteKnowledgeBaseDocuments.request.snap: POST
                      # to .../documents/deleteDocuments) before touching dispatch, per
                      # .claude/memories/parity-principles.md #2. dispatchDocumentOps now
                      # routes PUT-on-base to real Ingest and POST-on-base (GET too, as
                      # harmless leniency) to real List; DeleteKnowledgeBaseDocuments is now
                      # carved out by its real /deleteDocuments sub-path in
                      # dispatchDataSourceIDRoutes (handler_data_sources.go), alongside the
                      # pre-existing GetKnowledgeBaseDocuments /getDocuments carve-out --
                      # matching the fabricated-op finding below: the PUT-means-Update
                      # convenience route this bug shared a method with (handleUpdateKBDocuments
                      # / Backend.UpdateKnowledgeBaseDocuments) was itself fabricated (no such
                      # real operation) and is now deleted rather than left dead, per
                      # .claude/memories/parity-principles.md #5 (de-stub hygiene).
                      # TestKBDocumentsCRUD was rewritten to drive Ingest/List/Delete by their
                      # real method+path instead of the emulator's-own-wrong POST/GET/PUT/DELETE
                      # convention it previously encoded; TestKBDocumentsRealWireRouting was
                      # added as a dedicated regression test and confirmed failing against the
                      # pre-fix code (POST to base 404'd as a Validation error, not reaching a
                      # list) before applying the fix. See the 2026-09-17 Notes entry for the
                      # AgentsHandler deletion. Everything else: every named gap fixed for real;
                      # ARP sub-resource path model is a documented, still-open exception that
                      # did not block the prior A grade either. parity-4 (SDK v1.56.0 -> v1.66.0 bump): 10 new ops implemented for real, field-diffed against v1.66.0; grade held at A, see families.AdvancedPromptOptimizationJob/AccountDataRetention/ResourcePolicy below.

# Per-op status. wire=response/request shape vs SDK; errors=code+HTTP status;
# state=real mutate/read; persist=in backendSnapshot.
ops:
  CreateGuardrail: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed — policy configs (contentPolicyConfig etc.) were nested under a fabricated \"policies\" wrapper object; real SDK sends them as top-level fields. Was silently dropping every guardrail's actual content/topic/word/PII/grounding config for real clients."}
  GetGuardrail: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed — output nesting (same bug, output side uses \"contentPolicy\" not \"contentPolicyConfig\", still top-level not nested). Also now honors ?guardrailVersion= to return the immutable numbered-version snapshot instead of always returning DRAFT."}
  ListGuardrails: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateGuardrail: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed — same policies-wrapper bug on input. Also removed a fabricated ConflictException gate that rejected updates once any numbered version existed; real AWS always allows editing DRAFT regardless of published versions."}
  DeleteGuardrail: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed — now honors ?guardrailVersion= (delete one numbered version vs. delete DRAFT+all versions), and no longer leaks orphaned GuardrailVersion rows when the whole guardrail is deleted."}
  CreateGuardrailVersion: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed — GuardrailVersion now snapshots name/messaging/policies/arn at creation time (was only {guardrailId, version, description}), so numbered versions are actually immutable and independently retrievable via GetGuardrail(id, version)."}
  ListFoundationModels: {wire: ok, errors: ok, state: ok, persist: n/a, note: "seeded static catalog; shape verified against types.FoundationModelSummary"}
  GetFoundationModel: {wire: ok, errors: ok, state: ok, persist: n/a}
  GetFoundationModelAvailability: {wire: ok, errors: ok, state: ok, persist: n/a, note: "fixed — response only included agreementAvailability; authorizationStatus, entitlementAvailability, modelId, and regionAvailability are ALL required GetFoundationModelAvailabilityOutput fields and were silently zero-valued for any real client that inspects them. Now returns all five."}
  CreateFoundationModelAgreement: {wire: ok, errors: ok, state: ok, persist: ok}
  ListFoundationModelAgreementOffers: {wire: ok, errors: ok, state: ok, persist: n/a, note: "fixed — this is a per-model OFFER CATALOG lookup keyed by a required modelId PATH parameter (real path: GET /list-foundation-model-agreement-offers/{modelId}), NOT a list of agreements the account has already created. gopherstack previously served it from the invented path \"/foundation-model-agreement-offers\" (no modelId) and returned {modelId} entries for every CreateFoundationModelAgreement call — a completely different resource, missing the required offerToken/termDetails fields. Now returns one deterministic, wire-shape-valid offer (offerToken/offerId/termDetails) per requested modelId."}
  DeleteFoundationModelAgreement: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed — was routed as DELETE /delete-foundation-model-agreement/{modelId} (path-param, wrong method); real SDK sends POST /delete-foundation-model-agreement with modelId in the JSON body. Also removed a fabricated no-op-on-empty-id 204 short-circuit; missing modelId is now a ValidationException."}
  CreateProvisionedModelThroughput: {wire: ok, errors: ok, state: ok, persist: ok}
  GetProvisionedModelThroughput: {wire: ok, errors: ok, state: ok, persist: ok}
  ListProvisionedModelThroughputs: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed — took only nextToken; statusEquals/modelArnEquals/nameContains/creationTimeAfter/creationTimeBefore/sortOrder/maxResults were parsed nowhere, so a real client's filter was silently ignored and every call returned every PMT. Same shape as ListModelCopyJobs/ListModelImportJobs/ListCustomModelDeployments below (see comment there) -- no shared list-filter helper across this family, so the bug repeated four times (this pass)."}
  UpdateProvisionedModelThroughput: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed — was routed on PUT (real SDK sends PATCH, so real clients could never reach this op); also accepted a fabricated \"modelId\"/\"modelUnits\" body (AWS has no unit-resize capability on Update, only desiredModelId + desiredProvisionedModelName, wrong JSON keys too). Now PATCH + desiredModelId/desiredProvisionedModelName, with name-uniqueness enforced on rename."}
  DeleteProvisionedModelThroughput: {wire: ok, errors: ok, state: ok, persist: ok}
  GetModelInvocationLoggingConfiguration: {wire: fixed, errors: ok, state: ok, persist: ok, note: "FIXED 2026-08-23 — see PutModelInvocationLoggingConfiguration entry for the full shape bug. Additionally, an unconfigured account previously got a fabricated non-nil, present-but-zeroed loggingConfig object back (Get never returned nil); LoggingConfig is optional on the real GetModelInvocationLoggingConfigurationOutput, so the key is now omitted entirely until the first Put, matching this service's convention elsewhere for absent-vs-empty-required state."}
  PutModelInvocationLoggingConfiguration: {wire: fixed, errors: ok, state: ok, persist: fixed, note: "FIXED 2026-08-23 — ModelInvocationLoggingConfiguration's wire shape was 100% fabricated: {s3BucketName, loggingEnabled} flat fields, neither of which exists anywhere on the real types.LoggingConfig (bedrock@v1.66.4 types/types.go:5159-5183, serializers.go:12146/deserializers.go). The real shape is cloudWatchConfig{logGroupName,roleArn,largeDataDeliveryS3Config}/s3Config{bucketName,keyPrefix}/five independent *DataDeliveryEnabled booleans (audio/embedding/image/text/video), and PutModelInvocationLoggingConfigurationInput wraps it under a required top-level \"loggingConfig\" key that the handler's parseBody never expected at all (it decoded the flat fields straight off the request body root). A real aws-sdk-go-v2 client's Put therefore silently no-op'd (its actual body's only top-level key, loggingConfig, hit the handler's json default-ignore path, so LoggingEnabled/S3BucketName stayed at their zero values), and Get could never return any of the six real optional members, all silently dropped, no matter what was configured. Now modeled as real nested Go types (ModelInvocationLoggingConfiguration/CloudWatchLoggingConfig/S3LoggingConfig, models.go) with the request unwrapped from its required loggingConfig envelope (ValidationException if absent, matching this member's \"This member is required\" status on PutModelInvocationLoggingConfigurationInput). Proven via a real-SDK-client-shaped round trip covering both the s3Config and cloudWatchConfig variants (TestAccuracy_LoggingConfig_RoundTrip / TestAccuracy_LoggingConfig_CloudWatchConfigRoundTrip, handler_model_invocation_logging_test.go), confirmed failing against the unfixed handler (asserted the real nested keys were entirely absent from the response) before the fix; hand-reverted models.go/model_invocation_logging.go/handler_model_invocation_logging.go via cp, symptom reproduced, restored, md5sum-verified byte-identical. bedrockSnapshotVersion bumped 2->3 (persistence.go) since a v2 snapshot's flat s3BucketName/loggingEnabled keys no longer match any field on the new type and would silently decode as an empty config on restore."}
  DeleteModelInvocationLoggingConfiguration: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateEvaluationJob: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED 2026-08-11 -- request field was wire-tagged tags; the real CreateEvaluationJobRequest field is jobTags, so every real client's tags were silently discarded. FIXED 2026-08-21 (gopherstack-39ps) -- evaluationConfig/inferenceConfig are polymorphic unions (types.EvaluationConfig, types/types.go:2850; types.EvaluationInferenceConfig, types/types.go:2964) that smithy-go encodes as a single-key object naming the variant (serializers.go:10697-10719, 10795-10817); gopherstack's parser instead expected evaluationConfig as a bare ARRAY and inferenceConfig as a flat object with unrelated field names, so a real aws-sdk-go-v2 client sending genuine union content got a 400 ValidationException (\"invalid request body\") outright -- confirmed against the unmodified handler before this fix. Now modeled as real Go unions (EvaluationConfig{Automated,Human}, EvaluationInferenceConfig{Models,RagConfigs}, models.go) dispatched via encoding/json's own field-presence matching on the single-key struct tags, which mirrors smithy-go's single-key-object mechanism directly rather than flattening the variants into one shape. Also fixed in passing: the old flat shape's inferenceConfig.ragConfig key was singular; the real field is ragConfigs (plural, serializers.go:10806-10810) -- this alone meant a real client's RAG evaluation jobs silently vanished on the wire even before the union bug, since the client always sent the plural key and gopherstack's decoder never matched it. Proven via a real-SDK-client round trip covering both EvaluationConfig variants and both InferenceConfig variants (evaluation_job_unions_test.go), including a RagConfigs entry whose nested union (KnowledgeBaseConfig->RetrieveConfig) round-trips back through the real client's own decoder. NOT modeled, disclosed rather than fabricated: AutomatedEvaluationConfig.CustomMetricConfig (wraps AutomatedEvaluationCustomMetricSource, types/types.go:196, itself a union, plus a nested CustomMetricEvaluatorModelConfig) and RAGConfig's two variant payloads (KnowledgeBaseConfig/PrecomputedRagSourceConfig, each themselves unions bottoming out in a recursive ~12-variant RetrievalFilter tree, types/types.go:6165-6344) are stored verbatim as received (json.RawMessage) rather than field-by-field modeled -- gopherstack's evaluation-job store is inert (never runs a real evaluation, never interprets retrieval filters or custom-metric prompts), so opaque, byte-for-byte round-trip storage is honest and the RAG round-trip test above confirms it is faithful; modeling those trees field-by-field would be pure surface area with no behavior depending on it. See gaps for the full list."}
  GetEvaluationJob: {wire: fixed, errors: ok, state: ok, persist: ok, note: "FIXED 2026-08-20 (gopherstack-r80d, required-output sweep) -- OutputDataConfig (required, api_op_GetEvaluationJob.go:78) had no input parsing, no model field, and no response key at all; RoleArn was present but conditionally omitted when empty (harmless in practice: CreateEvaluationJob's real SDK client already requires roleArn, so it is always set by the time Get runs). Now OutputDataConfig round-trips Create->Get (empty {validators:[]}-style present-not-absent when omitted on Create) and roleArn is unconditional. FIXED 2026-08-21 (gopherstack-39ps) -- JobType (required, api_op_GetEvaluationJob.go:72) previously had no counterpart anywhere. Once CreateEvaluationJob's EvaluationConfig union was modeled (see that op's entry above), JobType fell out for free: real AWS's EvaluationJobType enum is literally \"Automated\"|\"Human\" (types/enums.go:548-551), the same two tags naming the EvaluationConfig variant the caller supplied on Create -- no new state, just EvaluationConfig.JobType() reading which of the two struct pointers is set. Verified: real-client GetEvaluationJob now returns the correct JobType for both variants (evaluation_job_unions_test.go)."}
  ListEvaluationJobs: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed — took zero params and always returned the full unbounded table in one page, ignoring nextToken entirely (unlike every sibling List op). Now supports nextToken/statusEquals/nameContains/creationTimeAfter/creationTimeBefore query filters via a real ListEvaluationJobsInput, mirroring ListModelInvocationJobs' filter pattern. applicationTypeEquals/sortBy/sortOrder still unhandled — see gaps."}
  BatchDeleteEvaluationJob: {wire: ok, errors: ok, state: ok, persist: ok}
  StopEvaluationJob: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed — was routed as DELETE /evaluation-jobs/{id} (plural); real SDK sends POST /evaluation-job/{id}/stop (SINGULAR, different HTTP verb). Completely unreachable by real clients before this fix — a route-matcher-class bug."}
  CreateModelCustomizationJob: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "fixed — customModelName (required, distinct from jobName per bedrock@v1.66.4 CreateModelCustomizationJobRequest) was accepted nowhere and silently dropped; the job's output model was never materialized as a CustomModel at all, so it could never be listed/gotten. Now validated as required and, on job completion, becomes a real CustomModel with a real baseModelArn (gopherstack-2wuv). FIXED 2026-08-13 (gopherstack-ii4c): three more required members -- RoleArn, OutputDataConfig, TrainingDataConfig (api_op_CreateModelCustomizationJob.go:66,75,80) -- were also accepted nowhere; the job had no IAM role, no output location, and no training data. Now validated (OutputDataConfig.S3Uri is itself required) and echoed on Get/List."}
  GetModelCustomizationJob: {wire: fixed, errors: ok, state: ok, persist: ok, note: "FIXED 2026-08-20 (gopherstack-r80d) -- ValidationDataConfig (required, api_op_GetModelCustomizationJob.go:85) had no counterpart anywhere: not parsed from the optional CreateModelCustomizationJobInput.ValidationDataConfig, not tracked on the model, not in the response shape at all (the \"member with no struct field at all\" class, matching iam's JobCompletionDate from the input-side sweep). Now parsed (validators[].s3Uri) and always emitted present, even {validators:[]} when the caller supplied none -- required-but-inapplicable means present-and-empty, not absent, matching this campaign's established convention."}
  ListModelCustomizationJobs: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed — per-item summaries reused GetModelCustomizationJob's outputModelArn/outputModelName wire keys; real ListModelCustomizationJobs uses customModelArn/customModelName instead (bedrock@v1.66.4 ModelCustomizationJobSummary via botocore), so those two fields silently deserialized to nil for every real SDK caller. Split into a dedicated summary shape (gopherstack-2wuv). sortBy/sortOrder still don't vary the sort field (always CreationTime) — see gaps."}
  StopModelCustomizationJob: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateCustomModel: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED 2026-08-11 -- request field was wire-tagged tags; the real CreateCustomModelRequest field is modelTags, so every real client's tags were silently discarded"}
  GetCustomModel: {wire: ok, errors: ok, state: ok, persist: ok, note: "now returns baseModelArn/customizationType/jobArn/jobName for customization-job output models (jobArn/jobName NULL for CreateCustomModel imports, matching bedrock@v1.66.4 GetCustomModelResponse) (gopherstack-2wuv)"}
  ListCustomModels: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed — baseModelArnEquals/foundationModelArnEquals now implemented: they match a completed CreateModelCustomizationJob's output model (real baseModelArn from baseModelIdentifier) and correctly never match a CreateCustomModel import, which has no base model in its wire input to filter on (gopherstack-2wuv). sortBy/sortOrder still don't vary the sort field (always CreationTime) — see gaps."}
  DeleteCustomModel: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateCustomModelDeployment: {wire: ok, errors: ok, state: fixed, persist: ok, note: "gopherstack-muzq (2026-08-21): Status was stamped Creating and nothing else in this backend ever advanced it -- confirmed via GetCustomModelDeployment, which echoes the stored value verbatim; the pre-existing TestAccuracy_CustomModelDeployment_StatusIsActive was named after the terminal state but its own assertion checked Creating and stopped there. Fixed via a new AdvanceCustomModelDeploymentStatuses, wired into the existing janitor.go tick alongside the identically-shaped AdvanceProvisionedModelThroughputStatuses -- no new infrastructure."}
  GetCustomModelDeployment: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed — List/Get/Update/Delete were routed under a fabricated \"/custom-model-deployments\" path; real SDK uses the SAME base path as Create (\"/model-customization/custom-model-deployments\") for all five ops. Completely unreachable by real clients before this fix."}
  ListCustomModelDeployments: {wire: ok, errors: ok, state: ok, persist: ok, note: "same fix as GetCustomModelDeployment. this pass: also fixed -- ListCustomModelDeployments() took no arguments at all, so statusEquals/modelArnEquals/nameContains/createdAfter/createdBefore/sortOrder/maxResults were all silently ignored. Now filters/sorts/paginates per ListCustomModelDeploymentsInput."}
  UpdateCustomModelDeployment: {wire: ok, errors: ok, state: ok, persist: ok, note: "same path fix, PLUS: the shared Handler() body-reader only read request bodies for POST/PUT, never PATCH — so even with the path fixed, this PATCH op's body was silently discarded (fabricated no-op). Both fixed. gopherstack-n3zi (2026-09-12): a THIRD bug on top -- the PATCH body was reachable but handleUpdateCustomModelDeployment never called parseBody at all, so the real, required ModelArn field (the whole point of the op: point the deployment at a new model) was silently dropped regardless of body-reading. Found by a real aws-sdk-go-v2 client asserting the new ModelArn round-tripped through GetCustomModelDeployment. Fixed."}
  DeleteCustomModelDeployment: {wire: ok, errors: ok, state: ok, persist: ok, note: "same path fix as GetCustomModelDeployment"}
  CreateInferenceProfile: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "FIXED 2026-08-13 (gopherstack-ii4c) -- required member ModelSource (api_op_CreateInferenceProfile.go:48, the CopyFrom ARN this profile tracks) was accepted nowhere; the profile got a name but no model link. Now validated as required and echoed back on Get/List as the required Models list (api_op_GetInferenceProfile.go:62); this backend does not expand a system-defined profile's CopyFrom into its per-region constituent models, so Models always has exactly one entry."}
  GetInferenceProfile: {wire: ok, errors: ok, state: ok, persist: ok}
  ListInferenceProfiles: {wire: ok, errors: ok, state: ok, persist: ok, note: "nextToken pagination only; real AWS's sole extra filter (typeEquals: SYSTEM_DEFINED|APPLICATION) not implemented — see gaps"}
  DeleteInferenceProfile: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateModelCopyJob: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "FIXED (gopherstack-4sov) -- required member TargetModelName (api_op_CreateModelCopyJob.go:44) was accepted nowhere; the handler never read it and the backend fabricated its own target name (\"custom-model/copy-\"+id) instead, the opposite failure from a dropped field. Now validated as required (400 if missing) and used verbatim to build TargetModelArn (\"custom-model/\"+targetModelName) and stored on ModelCopyJob.TargetModelName. Proven via a real aws-sdk-go-v2 client round trip (TestParity_ModelCopyJob_TargetModelNameRoundTrip) that fails against the unfixed handler."}
  GetModelCopyJob: {wire: fixed, errors: ok, state: ok, persist: ok, note: "FIXED 2026-08-20 (gopherstack-r80d) -- SourceAccountId (required, api_op_GetModelCopyJob.go:55-59) was dropped entirely. Derived honestly from the account segment already embedded in the stored SourceModelArn (this backend's own ARNs, never fabricated), not a new tracked field."}
  ListModelCopyJobs: {wire: ok, errors: ok, state: ok, persist: ok, note: "this pass: fixed -- ListModelCopyJobs() took no arguments at all, so creationTimeAfter/creationTimeBefore/statusEquals/sourceAccountEquals/sourceModelArnEquals/outputModelNameContains (real wire key for TargetModelNameContains -- NOT targetModelNameContains)/sortOrder/maxResults were all silently ignored regardless of what a real client sent. Now filters/sorts/paginates per ListModelCopyJobsInput."}
  CreateModelImportJob: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed — accepted only {jobName,tags}, silently dropping importedModelName, roleArn, and modelDataSource, all three \"This member is required\" on the real CreateModelImportJobInput. GetModelImportJob/ListModelImportJobs responses were therefore always missing importedModelName/roleArn/modelDataSource too. Now parses and stores all three; response includes them."}
  GetModelImportJob: {wire: ok, errors: ok, state: ok, persist: ok}
  ListModelImportJobs: {wire: fixed, errors: ok, state: ok, persist: ok, note: "gopherstack-uult: reused modelImportJobToOutput (the Get-shape converter) unscoped, leaking roleArn/modelDataSource/tags -- none of which types.ModelImportJobSummary declares (creationTime/jobArn/jobName/status/endTime/importedModelArn/importedModelName/lastModifiedTime only). Fixed with a dedicated modelImportJobToSummary. this pass: also fixed -- ListModelImportJobs() took no arguments at all, so statusEquals/nameContains/creationTimeAfter/creationTimeBefore/sortOrder/maxResults were all silently ignored. Now filters/sorts/paginates per ListModelImportJobsInput."}
  GetImportedModel: {wire: ok, errors: ok, state: ok, persist: n/a, note: "fixed — response invented a \"status\" field with no basis in the real GetImportedModelOutput shape (ImportedModel has no lifecycle status of its own), and used \"createdAt\" instead of the real \"creationTime\" key, while omitting the required modelArn/modelName/jobArn/jobName fields entirely. Now matches the real shape (modelArn, modelName, jobArn, jobName, creationTime, modelDataSource); the invented status field is deleted."}
  ListImportedModels: {wire: ok, errors: ok, state: ok, persist: n/a, note: "same field-shape fix as GetImportedModel (per-item). Also fixed: previously took zero params and returned every imported model unfiltered/unpaginated; now supports nameContains + creationTimeAfter/Before + nextToken. FIXED 2026-09-06 (gopherstack-kkfs): maxResults (api_op_ListImportedModels.go:42-46, *int32, no client-side range validator anywhere in bedrock@v1.66.4's validators.go) was accepted nowhere -- the handler never parsed it and the backend always paginated at the fixed bedrockDefaultPageSize (100) via paginateBedrockSlice, same gap ListModelImportJobs had before its own fix above. Now backed by a new ListImportedModelsInput (mirroring ListModelImportJobsInput's shape minus StatusEquals/SortBy/SortOrder, which this op never modeled either before or after this fix) and paginate(), matching the sibling exactly. SortBy/SortOrder (real fields on ListImportedModelsInput, types.SortModelsBy/types.SortOrder) remain unmodeled -- out of scope, this op has always sorted CreationTime-ascending only; not a regression."}
  DeleteImportedModel: {wire: ok, errors: ok, state: ok, persist: n/a, note: "status code fixed 204 -> 200 for consistency with DeleteImportedModelOutput's empty (non-204-specified) real shape, matching this service's other verified-ok Delete ops."}
  CreateModelInvocationJob: {wire: fixed, errors: ok, state: ok, persist: ok, note: "was routed under the PLURAL \"/model-invocation-jobs\" path; real SDK uses the SINGULAR \"/model-invocation-job\" for Create/Get/Stop (List alone is plural). Completely unreachable by real clients before that fix. gopherstack-7ux2: the handler also silently dropped modelId/roleArn/inputDataConfig/outputDataConfig/clientRequestToken from the request body even though the backend already accepted them via CreateModelInvocationJobInput opts -- so Get/List could never honestly source them either. Now parses and stores all five."}
  GetModelInvocationJob: {wire: fixed, errors: ok, state: ok, persist: ok, note: "same singular-path fix as Create. gopherstack-7ux2: response omitted modelId/inputDataConfig/outputDataConfig/roleArn/submitTime, all five \"This member is required\" on the real GetModelInvocationJobOutput (bedrock@v1.66.4 api_op_GetModelInvocationJob.go), and emitted a \"creationTime\" key the real shape doesn't have at all (harmless to a real client, which discards unknown keys, but still wrong). Fixed via a shared modelInvocationJobToSummary converter: submitTime reuses the existing CreationTime domain field (no separate creationTime key on the wire), the other four are now sourced from the Create fix above."}
  ListModelInvocationJobs: {wire: fixed, errors: ok, state: ok, persist: ok, note: "fixed — handler called Backend.ListModelInvocationJobs(nil), silently discarding every query param (statusEquals/nameContains/sortBy/sortOrder/nextToken/submitTimeAfter/submitTimeBefore) even though the backend already implements the full filter/sort/paginate logic. Classic disguised no-op: real-looking op, dead capability. Now parses and wires all of them. gopherstack-7ux2: summary also omitted modelId/inputDataConfig/outputDataConfig/roleArn/submitTime, all five required on types.ModelInvocationJobSummary (types/types.go:5592-5722) -- same converter and same Create-side fix as GetModelInvocationJob above. Confirmed types.ModelInvocationJobSummary carries no tags member, so job.Tags correctly stays off both Get and List (unlike ListModelImportJobs' summary just above, this shape needed members added, not removed)."}
  StopModelInvocationJob: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed — was DELETE on the plural list path; real SDK sends POST /model-invocation-job/{id}/stop (singular + /stop suffix, same pattern as StopEvaluationJob)."}
  CreateMarketplaceModelEndpoint: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed — EndpointConfig (SageMaker execution role/instance type/instance count/KMS key) is a required CreateMarketplaceModelEndpointInput field and was previously not parsed/stored at all, so every Get/List response was missing the required endpointConfig field. Now parsed, stored, and round-tripped."}
  GetMarketplaceModelEndpoint: {wire: ok, errors: ok, state: ok, persist: ok, note: "now includes endpointConfig — see CreateMarketplaceModelEndpoint. gopherstack-n3zi (2026-09-12): TWO more bugs found by a real aws-sdk-go-v2 client — (1) the response was returned flat with no wrapper; real GetMarketplaceModelEndpointOutput requires the whole endpoint nested under a \"marketplaceModelEndpoint\" key (deserializers.go:9536), so a real client's required output field always decoded nil. (2) the shared marketplaceEndpointOutput struct never emitted the real, required \"endpointStatus\" member at all (only the separate, optional \"status\") — always decoded empty. Both fixed; fixes apply to Create/Get/List/Register/Update via the shared builder/wrapper."}
  ListMarketplaceModelEndpoints: {wire: ok, errors: ok, state: ok, persist: ok, note: "now includes endpointConfig per item; nextToken pagination only, real AWS's sole extra filter (modelSourceEquals) not implemented — see gaps. Already used the correct \"marketplaceModelEndpoints\" wrapper key (unlike Get/Update, see their notes) and now also carries endpointStatus (gopherstack-n3zi, 2026-09-12)."}
  UpdateMarketplaceModelEndpoint: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed — request body's required EndpointConfig field was accepted but never parsed/applied (the op only bumped updatedAt, a disguised no-op). Now parses {\"endpointConfig\":{\"sageMaker\":{...}}} and applies it to the stored endpoint; omitting endpointConfig on PATCH now correctly preserves the existing config rather than erroring. gopherstack-n3zi (2026-09-12): same unwrapped-response + missing-endpointStatus bugs as GetMarketplaceModelEndpoint, fixed together."}
  DeleteMarketplaceModelEndpoint: {wire: ok, errors: ok, state: ok, persist: ok}
  RegisterMarketplaceModelEndpoint: {wire: ok, errors: ok, state: ok, persist: ok, note: "gopherstack-n3zi (2026-09-12): output already used the \"marketplaceModelEndpoint\" wrapper; also gained endpointStatus via the shared builder fix (see GetMarketplaceModelEndpoint)."}
  DeregisterMarketplaceModelEndpoint: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed — was routed as POST /.../deregistration (a path AWS doesn't have); real SDK sends DELETE on the SAME /.../registration path Register uses (method-only disambiguation). Completely unreachable by real clients before this fix."}
  ListTagsForResource: {wire: ok, errors: ok, state: ok, persist: n/a}
  TagResource: {wire: ok, errors: ok, state: ok, persist: ok}
  UntagResource: {wire: ok, errors: ok, state: ok, persist: ok}
  GetUseCaseForModelAccess: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed — full redesign. Real GetUseCaseForModelAccessOutput.FormData is a required raw []byte payload wire-encoded as {\"formData\":\"<base64>\"}; gopherstack previously served a fabricated {useCaseType,useCaseDescription} JSON object from the typo'd path \"/usecase-for-model-access\". Now GET /use-case-for-model-access returns base64(storedBytes)."}
  PutUseCaseForModelAccess: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed — same redesign as Get, PLUS method: real SDK sends POST, gopherstack previously used PUT. Was 100% unreachable by real clients (wrong path AND method AND body shape) before this fix."}
  ListEnforcedGuardrailsConfiguration: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed — full redesign. Real AWS models this as a ConfigId-keyed catalog of AccountEnforcedGuardrailOutputConfiguration entries (guardrailIdentifier/guardrailVersion/inputTags HONOR|IGNORE/modelEnforcement/owner/createdBy/updatedBy) at GET /enforcedGuardrailsConfiguration with nextToken pagination; gopherstack previously modeled it as bare guardrailId+guardrailVersion pairs at the invented kebab-case path \"/enforced-guardrail-configuration\" with no pagination. New backend validates guardrailIdentifier resolves to a real guardrail."}
  PutEnforcedGuardrailConfiguration: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed — same redesign as List. Real PUT body is {configId?, guardrailInferenceConfig:{guardrailIdentifier,guardrailVersion,modelEnforcement?}}; omitting configId creates a new config, supplying an existing one updates in place. 2026-09-12 (gopherstack-n3zi): inputTags used to be REQUIRED and validated to HONOR|IGNORE, but the real AccountEnforcedGuardrailInferenceInputConfiguration (bedrock@v1.66.4 serializers.go's awsRestjson1_serializeDocumentAccountEnforcedGuardrailInferenceInputConfiguration) has no inputTags member at all -- it is a deprecated field that exists only on the OUTPUT shape -- so every real client's call failed unconditionally with ValidationException. Now optional, defaulting to HONOR when omitted; still rejected if present and not HONOR/IGNORE."}
  DeleteEnforcedGuardrailConfiguration: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed — real AWS takes ConfigId as a PATH parameter (DELETE /enforcedGuardrailsConfiguration/{configId}); gopherstack previously took guardrailId as a QUERY parameter on the invented path. 100% unreachable by real clients before this fix (in addition to modeling the wrong resource)."}
  # parity-4: 10 ops added by the aws-sdk-go-v2/service/bedrock bump from
  # v1.56.0 to v1.66.0. All implemented for real (routing, backend state,
  # request parsing, response wire shape, error codes/HTTP status,
  # Snapshot/Restore persistence) and field-diffed against v1.66.0's
  # api_op_*.go/serializers.go/deserializers.go — none were dumped into a
  # notImplemented list.
  CreateAdvancedPromptOptimizationJob: {wire: ok, errors: ok, state: ok, persist: ok, note: "field-diffed against CreateAdvancedPromptOptimizationJobInput/Output. Real AWS returns HTTP 200 with only {jobArn}; validates the 4 required fields (jobName, inputConfig.s3Uri, outputConfig.s3Uri, modelConfigurations 1-5 items each with a modelId) as ValidationException."}
  GetAdvancedPromptOptimizationJob: {wire: ok, errors: ok, state: ok, persist: ok, note: "field-diffed against GetAdvancedPromptOptimizationJobOutput. Real AWS's response has NO field for the optimized prompt text at all — results are written to the caller's S3 OutputConfig location, entirely outside the API. Never fabricates one; see AdvancedPromptOptimizationJob's doc comment in models.go and TestHandler_AdvancedPromptOptimizationJobLifecycle's 'never fabricates a result' case."}
  ListAdvancedPromptOptimizationJobs: {wire: ok, errors: ok, state: ok, persist: n/a, note: "field-diffed against ListAdvancedPromptOptimizationJobsInput/Output. Real AWS has no name/status filter for this op (unlike sibling List ops) — only sortBy(CreationTime)/sortOrder/maxResults/nextToken, all implemented via paginate (honors real MaxResults, unlike paginateBedrockSlice used by some sibling Lists)."}
  StopAdvancedPromptOptimizationJob: {wire: ok, errors: ok, state: ok, persist: ok, note: "real AWS returns HTTP 200 empty body. Transitions InProgress -> Stopped directly, skipping the real intermediate 'Stopping' status — same simplification this service already makes for StopModelCustomizationJob/StopEvaluationJob/StopModelInvocationJob (see advanced_prompt_optimization_jobs.go doc comment); not a new gap class."}
  BatchDeleteAdvancedPromptOptimizationJob: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed proactively — real path is POST /advanced-prompt-optimization-job/batch-delete, SINGULAR, distinct from the PLURAL /advanced-prompt-optimization-jobs every other op in this family uses (same bug class this campaign already fixed for StopEvaluationJob/CreateModelInvocationJob elsewhere in this service; caught during field-diffing, not via a bug report, since this op is new). Validates 1-25 jobIdentifiers per real AWS; real HTTP 202 modeled as 202."}
  CreateProject: {wire: ok, errors: ok, state: ok, persist: ok, note: "name required; mode defaults to inherit; tags readable through ListTagsForResource"}
  GetProject: {wire: ok, errors: ok, state: ok, persist: ok, note: "id or ARN; a foreign-account or foreign-Region ARN is ValidationException"}
  ListProjects: {wire: ok, errors: ok, state: ok, persist: ok, note: "statusFilter, pagination; includes the account's default project"}
  UpdateProject: {wire: ok, errors: ok, state: ok, persist: ok, note: "name and data retention; an archived project is ConflictException"}
  ArchiveProject: {wire: ok, errors: ok, state: ok, persist: ok, note: "the default project cannot be archived; archiving twice returns the project unchanged"}
  GetTrustedAccessProgram: {wire: ok, errors: ok, state: ok, persist: ok, note: "resolves status for the account or an optional named project (organization, account, project inheritance); the default project is ValidationException"}
  ListTrustedAccessPrograms: {wire: ok, errors: ok, state: ok, persist: n/a, note: "all seeded programs ordered by programId; maxResults/nextToken are reserved and ignored, as documented"}
  GetTrustedAccessProgramAccountEnrollment: {wire: ok, errors: ok, state: ok, persist: ok, note: "a missing enrollment is inherit without updatedAt"}
  GetTrustedAccessProgramOrganizationEnrollment: {wire: ok, errors: ok, state: ok, persist: ok, note: "the emulator has one implicit organization; management-account authority is not checked"}
  GetTrustedAccessProgramProjectEnrollment: {wire: ok, errors: ok, state: ok, persist: ok, note: "named project only; archived projects stay readable"}
  PutTrustedAccessProgramAccountEnrollment: {wire: ok, errors: ok, state: ok, persist: ok, note: "enabled needs approval and no revocation, else ConflictException; disabled/inherit always allowed; repeating a preference keeps updatedAt"}
  PutTrustedAccessProgramOrganizationEnrollment: {wire: ok, errors: ok, state: ok, persist: ok, note: "enabled needs an organization-scope approval (account approval is insufficient)"}
  PutTrustedAccessProgramProjectEnrollment: {wire: ok, errors: ok, state: ok, persist: ok, note: "archived project is ValidationException"}
  StartTrustedAccessProgramAccountApplication: {wire: ok, errors: ok, state: ok, persist: n/a, note: "returns a providerHandoff with a fresh token each call and Cache-Control: no-store; submits nothing and changes no state, per the SDK docs"}
  StartTrustedAccessProgramOrganizationApplication: {wire: ok, errors: ok, state: ok, persist: n/a, note: "same handoff; a program without an enrollment URL is ValidationException"}
  StartTrustedAccessProgramProjectApplication: {wire: ok, errors: ok, state: ok, persist: n/a, note: "named, active project required"}
  PutAccountDataRetentionStorage: {wire: ok, errors: ok, state: ok, persist: ok, note: "date-time timestamps; customer_managed needs storageConfiguration, amazon_managed forbids it; kmsKeyStatus is access_denied when the KMS key cannot be resolved, else active"}
  GetAccountDataRetentionStorage: {wire: ok, errors: ok, state: ok, persist: ok, note: "date-time timestamps; customer_managed needs storageConfiguration, amazon_managed forbids it; kmsKeyStatus is access_denied when the KMS key cannot be resolved, else active"}
  DeleteAccountDataRetentionStorage: {wire: ok, errors: ok, state: ok, persist: ok, note: "date-time timestamps; customer_managed needs storageConfiguration, amazon_managed forbids it; kmsKeyStatus is access_denied when the KMS key cannot be resolved, else active"}
  PutOrganizationDataRetentionStorage: {wire: ok, errors: ok, state: ok, persist: ok, note: "date-time timestamps; customer_managed needs storageConfiguration, amazon_managed forbids it; kmsKeyStatus is access_denied when the KMS key cannot be resolved, else active"}
  GetOrganizationDataRetentionStorage: {wire: ok, errors: ok, state: ok, persist: ok, note: "date-time timestamps; customer_managed needs storageConfiguration, amazon_managed forbids it; kmsKeyStatus is access_denied when the KMS key cannot be resolved, else active"}
  DeleteOrganizationDataRetentionStorage: {wire: ok, errors: ok, state: ok, persist: ok, note: "date-time timestamps; customer_managed needs storageConfiguration, amazon_managed forbids it; kmsKeyStatus is access_denied when the KMS key cannot be resolved, else active"}
  PutProjectDataRetentionStorage: {wire: ok, errors: ok, state: ok, persist: ok, note: "date-time timestamps; customer_managed needs storageConfiguration, amazon_managed forbids it; kmsKeyStatus is access_denied when the KMS key cannot be resolved, else active"}
  GetProjectDataRetentionStorage: {wire: ok, errors: ok, state: ok, persist: ok, note: "date-time timestamps; customer_managed needs storageConfiguration, amazon_managed forbids it; kmsKeyStatus is access_denied when the KMS key cannot be resolved, else active"}
  DeleteProjectDataRetentionStorage: {wire: ok, errors: ok, state: ok, persist: ok, note: "date-time timestamps; customer_managed needs storageConfiguration, amazon_managed forbids it; kmsKeyStatus is access_denied when the KMS key cannot be resolved, else active"}
  GetAccountDataRetention: {wire: ok, errors: ok, state: ok, persist: ok, note: "field-diffed against GetAccountDataRetentionOutput. Mode is a required field on the real shape; an account that never called Put still gets a value back, defaulting to \"default\" (types.DataRetentionModeDefault) rather than a zero value."}
  PutAccountDataRetention: {wire: ok, errors: ok, state: ok, persist: ok, note: "field-diffed against PutAccountDataRetentionInput/Output. Validates mode is one of default|none|provider_data_share|inherit (types.DataRetentionMode's 4 enum values) as ValidationException."}
  GetResourcePolicy: {wire: ok, errors: ok, state: ok, persist: ok, note: "core-bedrock flavor (POST/GET/DELETE /resource-policy, field name \"resourcePolicy\", no revisionId) — DISTINCT operation from bedrock-agent's own GetResourcePolicy (PUT/GET/DELETE /resourcepolicy, no hyphen, field name \"policy\", WITH revisionId, scoped to knowledge bases only); see resource_policy.go's package doc comment for the full field-diff of both flavors against their respective SDKs. Real AWS docs the target only as \"a Bedrock resource\" with no documented ARN-pattern allowlist; this backend validates the ARN is Bedrock-shaped AND resolves to a resource it actually models (guardrail/custom model/custom model deployment/provisioned model throughput/automated reasoning policy/prompt router/inference profile/marketplace endpoint) rather than accepting any string. Agent-domain resources (agents/flows/prompts/knowledge bases) are out of this validation's reach by construction: this backend never models them at all (see the 2026-09-17 Notes entry -- the dead-code AgentsHandler sub-API that used to model them was deleted)."}
  PutResourcePolicy: {wire: ok, errors: ok, state: ok, persist: ok, note: "core-bedrock flavor — see GetResourcePolicy entry. Real AWS returns HTTP 201 (verified against the AWS API Reference, not just the SDK — an unusual deviation from this service's other Put-op convention of 200), which the response op models correctly."}
  DeleteResourcePolicy: {wire: ok, errors: ok, state: ok, persist: ok, note: "core-bedrock flavor — see GetResourcePolicy entry. Real AWS returns HTTP 200 empty body."}

families:
  AdvancedPromptOptimizationJob: {status: ok, note: "new family, parity-4. See the 5 ops entries above. Backend models the real job lifecycle (InProgress -> Completed via the janitor, or -> Stopped) honestly; produces no fabricated optimization result, matching the real wire shape's total absence of one."}
  AccountDataRetention: {status: ok, note: "new family, parity-4. See GetAccountDataRetention/PutAccountDataRetention ops entries."}
  ResourcePolicy: {status: ok, note: "new family, parity-4, core bedrock flavor only (guardrails/custom models/etc. resource ARNs). See GetResourcePolicy/PutResourcePolicy/DeleteResourcePolicy ops entries and resource_policy.go's package doc comment. The sibling bedrock-agent flavor (knowledge bases only, with optimistic-concurrency revisionId) that used to live here on AgentsHandler was deleted 2026-09-17 -- see Notes; that flavor lives on in services/bedrockagent, unaffected."}
  AutomatedReasoningPolicy: {status: partial, note: "high-value route-reachability bugs fixed this pass: UpdateAutomatedReasoningPolicy, UpdateAutomatedReasoningPolicyTestCase, and UpdateAutomatedReasoningPolicyAnnotations were all routed on PUT; real SDK sends PATCH for all three, so all three were 100% unreachable by real clients before this fix (same bug class as UpdateProvisionedModelThroughput/UpdateMarketplaceModelEndpoint, fixed in earlier passes). NOT fixed this pass, and NOT reclassified to ok — see gaps: the build-workflow-scoped sub-resource path model (annotations, next-scenario, test-results, ExportAutomatedReasoningPolicyVersion) has deeper invented-path issues than a route fix can address; UpdateAutomatedReasoningPolicyTestCase's handler doesn't parse its request body at all (disguised no-op even now that it's reachable). FIXED (gopherstack-lx5h) — GetAutomatedReasoningPolicy's response (handler_automated_reasoning_policies.go handleGetAutomatedReasoningPolicy) dropped definitionHash and version, both required per GetAutomatedReasoningPolicyOutput and already tracked on the model (policy.DefinitionHash/policy.Version); now emitted. Also dropped the required policyId, not tracked as its own field on the model — derived honestly via policyIDFromARN, the path segment CreateAutomatedReasoningPolicy itself embedded when building policy.PolicyArn (arn.Build(..., \"automated-reasoning-policy/\"+id)), not fabricated. Also removed a \"status\" key the handler emitted that has no counterpart anywhere in the real GetAutomatedReasoningPolicyOutput (verified against its full deserializer switch: createdAt/definitionHash/description/kmsKeyArn/name/policyArn/policyId/updatedAt/version, no status) — harmless to any real client (unknown keys are ignored) but wrong wire shape. kmsKeyArn remains correctly absent: the model tracks no per-policy KMS key at all, and the real doc says the field is omitted entirely when none was provided at creation, so an absent field here is honest, not a gap. FIXED (gopherstack-4sov) — this note previously named only UpdateAutomatedReasoningPolicyTestCase's disguised no-op; the identical drops-the-defining-field defect existed in three more ops, undercounted here until now. StartAutomatedReasoningPolicyBuildWorkflow never read the request body at all, dropping both required members BuildWorkflowType and SourceContent (api_op_StartAutomatedReasoningPolicyBuildWorkflow.go:37-53) — worse, gopherstack's own route for it was also wrong (bare .../build-workflows POST; real path is .../build-workflows/{buildWorkflowType}/start, serializers.go:8008), so no real client's Start request had ever reached the handler regardless of body parsing. UpdateAutomatedReasoningPolicy dropped required PolicyDefinition (its input struct held only Description) and its response returned a fabricated \"status\" key instead of the real required definitionHash. UpdateAutomatedReasoningPolicyAnnotations dropped BOTH required body members (Annotations, LastUpdatedAnnotationSetHash) and answered with an empty 200 body instead of the real required annotationSetHash/buildWorkflowId/policyArn/updatedAt — Annotations had been invisible to a literal-match scanner because sibling op GetAutomatedReasoningPolicyAnnotations independently emits its own \"annotations\" response key, a false-negative mechanism documented as recurring across this campaign. All three now read their full request body, validate the required members, and return the real response shape. GetAutomatedReasoningPolicyAnnotations also gained the required annotationSetHash it was missing (it doubles as the concurrency token Update's LastUpdatedAnnotationSetHash checks against; validated as present but not matched, same non-enforcement already established for CreateAutomatedReasoningPolicyVersion's lastUpdatedDefinitionHash). Get/ListAutomatedReasoningPolicyBuildWorkflow also gained buildWorkflowType, now real backing state captured at Start. Proven via real aws-sdk-go-v2 client round trips (handler_automated_reasoning_policies_typed_test.go) that fail against each unfixed handler when hand-reverted. NOT fixed, left deliberately inert and documented: GetAutomatedReasoningPolicyBuildWorkflowResultAssets still ignores the required AssetType filter, but buildWorkflowAssets is always omitted regardless (no result-asset content generator in this backend), so the filter miss is currently unobservable by any test, real-client or otherwise — revisit only if this backend starts producing real result-asset content. FIXED 2026-08-21 (gopherstack-y1zn, unknown-key sweep): the response key itself was wrong -- \"resultAssets\": [] -- and doubly so: the real member is \"buildWorkflowAssets\", and it is a union object (types.AutomatedReasoningPolicyBuildResultAssets), not a list, so a real client's decode failed outright on the array where it expected an object. Now omitted (correct empty state for a union with no content) under the correct key. UpdateAutomatedReasoningPolicyTestCase remains the disguised no-op already named above, not touched by this pass; the build-workflow-scoped sub-resource path gaps already named above also remain open. FIXED 2026-08-20 (gopherstack-r80d, required-output-member sweep): six more required-output-member bugs in this family, all confirmed via real-client round trips (wire_output_required_r80d_test.go) that fail against each unfixed handler. GetAutomatedReasoningPolicyBuildWorkflow/ListAutomatedReasoningPolicyBuildWorkflows dropped required CreatedAt/UpdatedAt (api_op_GetAutomatedReasoningPolicyBuildWorkflow.go:59-78) -- the model tracked neither field at all; now set at Start and bumped at Cancel. GetAutomatedReasoningPolicyAnnotations dropped 4 of its 6 required members (BuildWorkflowId/Name/PolicyArn/UpdatedAt, api_op_GetAutomatedReasoningPolicyAnnotations.go:62-80), returning only annotations/annotationSetHash; UpdatedAt is now lazily minted and persisted the same way annotationSetHash already was (new arpAnnotationsUpdatedAt map, store.go, intentionally not snapshotted for the same reason). GetAutomatedReasoningPolicyBuildWorkflowResultAssets dropped required PolicyArn (api_op_GetAutomatedReasoningPolicyBuildWorkflowResultAssets.go:67-70). GetAutomatedReasoningPolicyTestCase returned the test case's fields inlined at the top level instead of wrapped under the required \"testCase\" key (deserializers.go:7223-7233) -- a real client's required TestCase decoded nil regardless of PolicyArn happening to be present. GetAutomatedReasoningPolicyTestResult/ListAutomatedReasoningPolicyTestResults returned a flat, differently-keyed object with no \"testResult\"/wrapped-item shape at all (types.go:2055-2092 requires policyArn/testCase/testRunStatus/updatedAt nested under each result) -- same wrong-response-shape class as opensearch's GetIndex from the input-side sweep. All six fixed without fabricating data: CreatedAt/UpdatedAt/PolicyArn/BuildWorkflowId were either already-tracked real state or derivable from function parameters; testRunStatus is hardcoded to COMPLETED, the same simplification this family already made pre-fix (backend never runs a real test)."}
  PromptRouter: {status: ok, note: "fixed — field-diffed for real this pass (previously only spot-checked). CreatePromptRouterInput's required FallbackModel/Models/RoutingCriteria fields (and optional Description) were silently dropped entirely, so every Get/List response was missing them (all required on GetPromptRouterOutput/PromptRouterSummary) and Type was never set. ListPromptRouters returned the wrong top-level key (\"promptRouters\" vs real \"promptRouterSummaries\"), had no pagination, and ignored the real typeEquals filter. DeletePromptRouter used 204 instead of this service's established 200-for-empty-Delete convention. All fixed."}
  ImportedModel: {status: ok, note: "fixed — field-diffed for real this pass (previously only spot-checked). See GetImportedModel/ListImportedModels/DeleteImportedModel/CreateModelImportJob ops entries above for the specific wire-shape and filter/pagination fixes."}
  UseCaseForModelAccess: {status: ok, note: "fixed — full redesign this pass, see GetUseCaseForModelAccess/PutUseCaseForModelAccess ops entries."}
  EnforcedGuardrailConfiguration: {status: ok, note: "fixed — full redesign this pass, see List/Put/DeleteEnforcedGuardrailConfiguration ops entries."}
  FoundationModelAgreement: {status: ok, note: "fixed — field-diffed for real this pass (previously only spot-checked, and the note itself was wrong: ListFoundationModelAgreementOffers is NOT a resource-shape question, it's a completely different operation than gopherstack implemented). See ListFoundationModelAgreementOffers/DeleteFoundationModelAgreement ops entries."}
  FoundationModelAvailability: {status: ok, note: "fixed — field-diffed for real this pass. See GetFoundationModelAvailability ops entry."}

gaps: []

items_still_open: []
structural_gaps:
  - "EvaluationJob AutomatedEvaluationConfig.CustomMetricConfig and RAGConfig's knowledgeBaseConfig/precomputedRagSourceConfig are stored verbatim as json.RawMessage (round trip: evaluation_job_unions_test.go): they wrap recursive unions (types/types.go:196, 6165-6344) that only an evaluation engine would interpret, and the job store never runs an evaluation."
  - "List-summary members with no domain source (no job engines, so no per-phase status, record counts or capability detection): EvaluationSummary.ModelIdentifiers/RagIdentifiers/CustomMetricsEvaluatorModelIdentifiers/InferenceConfigSummary; ImportedModelSummary.InstructSupported/ModelArchitecture; ModelCopyJobSummary.SourceModelName; ModelCustomizationJobSummary.StatusDetails; ModelInvocationJobSummary error/processed/total record counts and JobExpirationTime; CustomModelDeploymentSummary.FailureMessage."
  - "Write-only request members with no output member to observe: CreateMarketplaceModelEndpoint.AcceptEula, CreateCustomModel RoleArn/ModelSourceConfig/CustomModelDataSource."
deferred: []
# Every item previously listed here (AutomatedReasoningPolicy full wire re-verification,
# PromptRouter, ImportedModel, FoundationModelAgreement / FoundationModelAvailability) was
# field-diffed for real this pass. AutomatedReasoningPolicy is downgraded from a blanket
# "spot-checked, ok" to "partial" (see families) rather than reclassified to ok, since its
# sub-resource path model has real, documented gaps above -- not silently marked done.

leaks: {status: clean, note: "no new goroutines, tickers, or unregistered maps introduced this pass. enforcedGuardrailConfigs remains a single store.Table (now ConfigID-keyed instead of guardrailID-keyed) with no cascade-cleanup requirement (real AWS does not cascade-delete AccountEnforcedGuardrailConfig rows when the referenced guardrail is deleted, so gopherstack doesn't either). All new/changed backend methods (PutEnforcedGuardrailConfiguration, PutUseCaseForModelAccess, CreatePromptRouter, ListImportedModels, CreateModelImportJob, UpdateMarketplaceModelEndpoint, ListFoundationModelAgreementOffers, DeleteFoundationModelAgreement) acquire b.mu.Lock/RLock and release via defer on every path, including early-return validation-error paths. janitor.go's single ticker is unchanged.

  parity-4: advancedPromptOptimizationJobs and resourcePolicies are both real
  store.Table registrations (store_setup.go), reset via registry.ResetAll
  like every other table, with no cascade-cleanup requirement (deleting a
  guardrail/custom model/etc. does not cascade-delete its resourcePolicies
  row, matching real AWS's lack of documented cascade behavior here either).
  accountDataRetention is a single-pointer field (same shape as
  loggingConfig), reset to nil in both resetAuxState (core Handler.Reset)
  and Restore's resetRawState. All new/changed backend methods
  (CreateAdvancedPromptOptimizationJob, GetAdvancedPromptOptimizationJob,
  ListAdvancedPromptOptimizationJobs, StopAdvancedPromptOptimizationJob,
  BatchDeleteAdvancedPromptOptimizationJob, GetAccountDataRetention,
  PutAccountDataRetention, PutResourcePolicy, GetResourcePolicy,
  DeleteResourcePolicy, PutKnowledgeBaseResourcePolicy,
  GetKnowledgeBaseResourcePolicy, DeleteKnowledgeBaseResourcePolicy)
  acquire b.mu.Lock/RLock and release via defer on every path, including
  early-return validation-error paths. janitor.go's single ticker gained one
  more per-tick call (AdvanceAdvancedPromptOptimizationJobStatuses); no new
  ticker was added. AgentsHandler.Reset() additionally resets
  resourcePolicyRevisionCounter now (the table itself was already covered by
  registry.ResetAll, but the standalone revision counter needed an explicit
  reset alongside this method's other manually-listed counters).

  FIXED (gopherstack-cq0z, 2026-09-06): DeleteAgent never cleared
  agentTags[AgentArn] -- TagAgentResource/ListAgentResourceTags have no
  existence check against the agent, so ListAgentResourceTags on a deleted
  agent's own ARN still returned its tags, and agentTags is persisted
  verbatim in Snapshot(). See TestAgentsHandler_DeleteAgent_ClearsTags."}

## 2026-10-10 realism pass

- Errors no longer repeat the code; list `nextToken` is opaque (pkgs/page) and rejected when malformed; `maxResults` outside 1..1000 is a ValidationException.
- Import jobs completed as `Complete`, which is not in `ModelImportJobStatus`; now `Completed`.
- Evaluation jobs complete and invocation jobs walk Submitted, Validating, Scheduled, InProgress, Completed (janitor, quarter of the delay per phase). Stop goes through `Stopping` and the janitor settles to `Stopped`; stopping a non-running customization job is a ValidationException instead of overwriting its status.
- CreateModelCustomizationJob validates job/model names, role ARN and S3 URIs against the documented patterns. Base model IDs are not checked (fixtures use ids outside the catalog).
- `SetJobCompletionDelay(d)` overrides the 5s dwell (0 keeps it); root wiring is not done.

## 2026-08-21 (gopherstack-hjdd): snapshot-version guard, unbumped retype

`bedrockSnapshotVersion` bumped 1 -> 2. `f16063cd2` retagged `Flow.FlowID`/`FlowArn`,
`FlowAlias.FlowAliasID`/`FlowAliasArn`, `FlowVersion.FlowID`, and `Prompt.PromptID`/
`PromptArn` (all registered tables' value types: `flows`, `flowAliases`,
`flowVersions:<id>`, `prompts`) from `flowId`/`flowArn`/`flowAliasId`/`flowAliasArn`/
`promptId`/`promptArn` to the real deserializer's flat `id`/`arn`, without bumping the
snapshot version. A pre-fix (v1) snapshot's old keys no longer match at all, so these
identity fields silently decode empty on restore -- and since `flowsKeyFn`/`promptsKeyFn`
key their table on exactly these fields, every restored flow/prompt would collide onto the
same empty key, silently discarding all but one.

Found via `pkgs/persistence`'s snapshot-version guard, extended this session
(gopherstack-hjdd) to recursively expand fields of every type reached through a
`store.Register`/`store.New` table registration.

**Proof:** `TestInMemoryBackend_RestoreV1FlowIDDiscarded` (persistence_test.go) builds a
v1-shaped `flows` snapshot tagged `flowId`/`flowArn` and asserts `ListFlows` returns empty
after restore (clean wholesale discard) -- not a `GetFlow` miss alone, since a corrupted
restore also fails that lookup (the flow is misfiled under key `""`, not the real id), so
`ListFlows` is the assertion that actually distinguishes a clean discard from silent
corruption. Hand-reverted to version 1: the same snapshot decodes with a single flow whose
`FlowID`/`FlowArn` are silently empty while `Name` (never renamed) restores correctly --
confirming the predicted symptom; restored and `md5sum`-verified byte-identical.

**Gates:** `go build`, `go vet` (default/e2e/integration), `gofmt -l` (clean), `go test -race`
(pass), `golangci-lint run` (0 issues).

## 2026-08-30 sort-totality sweep (wrapper-key-sweep-rds-cloudwatch-sqs-sns branch)

Audited every `sort.Slice` call for whether its comparator is a *total*
order, not just whether the surrounding pagination arithmetic is correct.
Every collection in this backend is a `store.Table[V]`, whose `.All()`
returns map-iteration order — Go randomises the range start per call, not
per map instance — so a comparator that treats two distinct records as equal
(no secondary key) can reorder them differently across two calls in the same
paginated walk, dropping or duplicating a record across a page boundary with
nothing changed in between.

**Fixed (non-total sort, tiebreak added) — string-keyed, tie is possible
because no create-time uniqueness check exists:**

- `ListAgentActionGroups` — sorted on `ActionGroupName` alone;
  `CreateAgentActionGroup` never checks for an existing action group with the
  same name on the same agent (real AWS presumably would reject the
  duplicate; this backend's Create path doesn't). Added `ActionGroupID`
  tiebreak.
- `ListDataSources` — sorted on `Name` alone; `CreateDataSource` has no
  per-knowledge-base name uniqueness check. Added `DataSourceID` tiebreak.
- `ListFlowAliases` — sorted on `Name` alone; `CreateFlowAlias` has no
  per-flow name uniqueness check. Added `FlowAliasID` tiebreak.
- `ListAgentAliases` — sorted on `AgentAliasName` alone; `CreateAgentAlias`
  has no per-agent name uniqueness check. Added `AgentAliasID` tiebreak.

**Fixed (non-total sort, tiebreak added) — `CreationTime`-based, ten call
sites sharing the exact same shape:**

`ListCustomModels`, `ListEvaluationJobs`, `ListCustomModelDeployments`,
`ListModelCopyJobs`, `ListModelInvocationJobs`, `ListModelImportJobs`,
`ListImportedModels`, `ListModelCustomizationJobs`,
`ListProvisionedModelThroughputs`, `ListAdvancedPromptOptimizationJobs` — all
sorted purely on `CreationTime` (ascending or descending per `SortOrder`,
neither branch had a fallback), with no tiebreak. Two records created in the
same instant (or seeded identically) tie with nothing to break the tie.
Fixed by falling back to each type's own unique ARN
(`ModelArn`/`JobArn`/`CustomModelDeploymentArn`/`ImportedModelArn`/`ProvisionedModelArn`
as appropriate) when `CreationTime` compares equal, in both the ascending
and descending branches (the tiebreak itself is always ascending — only the
primary key honors `SortOrder`).

Note: `ListCustomModels`/`ListModelCustomizationJobs`'s existing gaps entry
("sortBy is parsed but never changes the sort field, always CreationTime")
is unrelated and still accurate — that's about `SortBy` not being honored,
not about totality; not touched by this pass.

**Also fixed — earlier-class bug found while auditing these same call
sites:** the shared `paginate[T]` helper (`store.go`), used by ~20 List
ops including four above, parsed `nextToken` via `strconv.Atoi` with no
lower-bound check (`parseNextToken`, its sibling used by
`paginateBedrockSlice`, does clamp negative values to 0 — `paginate` did
not). A forged or stale token like `"-1"` parsed to `startIdx = -1`, which
then passed the `startIdx >= len(list)` bounds check and panicked on
`list[-1:end]`. Fixed by requiring `n >= 0` alongside `err == nil` before
accepting the parsed offset. `TestPaginateRejectsNegativeToken`
(pagination_sort_totality_test.go) reproduces the panic pre-fix and asserts
it's gone.

**Confirmed correct, left unfixed (evidence, not presumption):**

- Every remaining single-field string/ARN/version sort (`ListPromptRouters`
  on `PromptRouterName`, `ListAutomatedReasoningPolicies` family on
  `Name`/`BuildWorkflowID`/`TestCaseID`, `ListAgentKnowledgeBaseAssociations`
  on `KnowledgeBaseID`, `ListAgentCollaborators` on `CollaboratorID`,
  `ListGuardrails` on `GuardrailID`, `ListMarketplaceModelEndpoints` on
  `EndpointArn`, `ListIngestionJobs` on `IngestionJobID`, `ListFlows`/
  `ListKnowledgeBases`/`ListPrompts` on `Name`, `ListInferenceProfiles` on
  `InferenceProfileArn`, `ListKnowledgeBaseDocuments` on `DocumentID`,
  `ListAgentVersions`/`ListFlowVersions`/`ListPromptVersions` on `Version`)
  sorts on either the exact field the backing `store.Table`'s `keyFn` uses
  as the primary key, or a field a real create-time uniqueness check
  enforces (`flowsByName`/`kbByName`/`promptsByName`/`agentsByName`/
  `arpByName`/`promptRoutersByName`/`customModelsByName`, verified against
  each `Create*` function). No tie is possible; nothing to fix.

**Existing test-suite weakness confirmed:** no existing pagination test in
this package constructed a tie group and compared item identity across a
full multi-page walk — the closest coverage was arithmetic-only (page-size
and continuation-token assertions). New tests
(`pagination_sort_totality_test.go`) fill that gap for every fixed op above,
looping each 30x per the reasoning that map-iteration instability shows up
across separate calls, not within one; the `CreationTime`-based tests that
use `paginateBedrockSlice` (fixed 100-item page size, no caller-controlled
page size) seed 105 tied items to force a real two-page boundary.

Gates: `go build`, `go vet`, `go test -race -count=1`, `golangci-lint run` —
all clean (`./services/bedrock/...`).

## 2026-08-30 reqfieldscan fifth-dispatch-shape sweep

This package is REST-routed (`dispatchOps`/path-based, not a `map[string]service.JSONOpFunc`
table) so `cmd/reqfieldscan`'s dispatch-table ground truth only reaches the subset of handlers
that decode into an anonymous inline struct and are also named in `GetSupportedOperations`'s
static list (19 of 77 ops; the rest are legitimately outside this scan's ground truth, not a
coverage failure -- see the tool's own package doc). After the tool's method-receiver-binding
fix, 1 field flagged in that subset:

- `handleUpdateAgentActionGroup`'s `ActionGroupName string`: REAL bug. The real
  `UpdateAgentActionGroupInput.ActionGroupName` (bedrockagent SDK) is a REQUIRED member --
  "Specifies a new name for the action group" -- decoded here but never forwarded to
  `Backend.UpdateAgentActionGroupWithSchemas`, which had no parameter slot for it at all, so
  UpdateAgentActionGroup could never actually rename an action group. Fixed: added an
  `actionGroupName` parameter to `UpdateAgentActionGroup`/`UpdateAgentActionGroupWithSchemas`
  (`agent_action_groups.go`), applied when non-empty (same tolerance as the existing
  `description` field, for callers/tests predating this parameter), wired from the handler.
  Proven via `TestAgentsHandler_UpdateActionGroup_RenamesActionGroup`
  (`handler_agent_action_groups_test.go`).

Gates: `go build`, `go vet`, `go test -race -count=1`, `golangci-lint run` -- all clean
(`./services/bedrock/...`).

## 2026-08-31 directed sweep: request-key/silent-empty-default compound bug (gopherstack-uox6 territory), CLEAN

Regenerated the campaign's plural-heuristic candidate list against
`bedrock@v1.66.4/serializers.go` from non-test `.go` files only:
`instruction`/`instructions`, `message`/`messages`, `policy`/`policies` (the
originally-supplied list's `model` does not appear as a quoted literal
anywhere in this package's non-test source -- it only occurs as a test
fixture string value, e.g. `b.CreateAgent(..., "model", ...)` -- so it was
noise from a test-inclusive grep, not reproducible from source alone).
`instruction`/`message`/`policy` are all substrings inside longer real field
names (`instructions` as part of e.g. `AgentInstruction`,
`messages`/policy-document fields) rather than standalone request keys --
spot-checked against their surrounding call sites and confirmed non-issues,
consistent with this file's existing note that this service's request-field
scan legitimately undercounts because it is REST-routed (path-keyed
dispatch, not a decode-target table the scanner's ground truth reaches).

Went beyond the heuristic since the plural check is REST-routing-blind here:
read every `parseList*Query` filter-decode function against its operation's
own `awsRestjson1_serializeOpHttpBindings*Input` in the pinned SDK --
`ListCustomModels`, `ListModelCustomizationJobs`, `ListModelCopyJobs`,
`ListModelImportJobs`, `ListModelInvocationJobs`, `ListEvaluationJobs`,
`ListProvisionedModelThroughputs`, `ListCustomModelDeployments`,
`ListGuardrails`. Every query-parameter name matched exactly, including the
one sibling-trap-shaped field in this set:
`ListModelCopyJobsInput.TargetModelNameContains` serializes under the query
name `outputModelNameContains` (not `targetModelNameContains`), and
`parseListModelCopyJobsQuery` already reads exactly that real name
correctly.

One pagination-only (not filter-narrowing) gap noted, not fixed:
`ListGuardrails`'s real `maxResults` query parameter is never read by
`handleListGuardrails`, so page size isn't capped -- this doesn't cause
wrong *records* to come back (no filter is silently defeated), only an
uncapped page, so it's a different axis from this compound bug and left
alone as out of this pass's scope.

No code changes this pass -- service verdict is CLEAN on this specific axis
across the ops checked (the bedrock-agent REST surface -- agents, flows,
prompts, knowledge bases -- was not re-swept here; see this file's REST-routed
coverage note above, unchanged from the prior pass). Gates re-run to confirm
no regression: `go build`, `go vet` (repo-wide), `go test -race -count=1`,
`golangci-lint run` -- all clean (`./services/bedrock/...`), 0 diff.

## 2026-08-31 error-envelope-shape sweep (gopherstack-6flj/gopherstack-uox6 axis), 4 bugs

covledger had no `error_envelope_shape` row for this service; `git log
--oneline -- services/bedrock/` and this file's own history show no prior
pass on this specific axis either (the closest neighbour, the 2026-08-31
entry above, covers request-key/silent-empty-default, a different bug
class). So this is genuinely first coverage, not a re-derivation.

This package hosts TWO distinct real AWS operation families in one Go
package: core bedrock (`*Handler`, bedrock@v1.66.4, 108 restjson1 ops --
`handler_sdk_route_table_test.go`) and, separately, an in-package
`AgentsHandler` sub-API emulating bedrock-agent.amazonaws.com
(bedrockagent@v1.58.4, 67 restjson1 ops -- `handler_agent_sdk_route_table_test.go`).
Both speak `awsRestjson1`, confirmed per-op from each SDK's own
`awsRestjson1_deserializeOpError<Op>`, not assumed service-wide. Both
route ALL error responses through one shared per-domain mapper
(`Handler.writeError` / `AgentsHandler`'s equivalent), which converts a
small set of sentinel errors (`ErrNotFound`->ResourceNotFoundException,
`ErrAlreadyExists`->ConflictException, `ErrValidation`->ValidationException)
uniformly across every operation in that domain -- the shared-sentinel
hazard this campaign has flagged before.

Extracted every op's declared error codes from both pinned SDKs'
`deserializers.go` (regex over each `awsRestjson1_deserializeOpError<Op>`
body for `EqualFold("<Code>"`) and cross-checked every `ErrNotFound` (138
call sites core+agent), `ErrAlreadyExists` (34), and `ErrValidation` (58)
call site against its op's own declared set. 108 core ops + 67 agent ops
checked for this axis; the two ops the real bedrockagent SDK does not
expose at all (`bedrock-agent-runtime`'s `GetAgentMemory`/`DeleteAgentMemory`,
already documented in `handler_agents_dispatch.go`) were not re-verified --
no pinned SDK for that client exists in this module cache to check against.

FOUR REAL BUGS, all core-bedrock, all the same shape: a shared sentinel
correct for most Create/Update ops in its domain but wrong for these four,
whose OWN deserializer declares no `ConflictException`/`ResourceNotFoundException`
at all -- verified directly against `bedrock@v1.66.4/deserializers.go`, not
inferred.

1. `CreateCustomModelDeployment` duplicate name: emitted ConflictException
   (`ErrAlreadyExists`); declares AccessDenied/InternalServer/ResourceNotFound/
   ServiceQuotaExceeded/Throttling/TooManyTags/Validation -- no Conflict.
2. `CreateProvisionedModelThroughput` duplicate name: same shape, same
   declared set (minus ResourceNotFound... no, RNF is declared; Conflict is
   not).
3. `UpdateProvisionedModelThroughput` duplicate rename target: same shape.
4. `PutResourcePolicy` (core bedrock domain -- bedrock-agent's OWN
   PutResourcePolicy for knowledge bases, in the same file, DOES declare
   ConflictException and was left alone) on an unrecognized resourceArn:
   emitted ResourceNotFoundException (`ErrNotFound`); core PutResourcePolicy
   declares AccessDenied/Conflict/InternalServer/Throttling/Validation -- no
   ResourceNotFound.

Fix: per-call-site override to `ErrValidation` (declared by all four, and
the closest documented semantic match -- "Input validation failed" per
`types/errors.go`'s doc comment, versus ConflictException's vaguer "conflict
while performing an operation") rather than changing the shared sentinels,
which would have broken every other correctly-typed caller of
`ErrAlreadyExists`/`ErrNotFound` in this package (dozens of sites, spot-checked
clean -- see e.g. `CreateGuardrail`/`CreateAgent`/`DeleteAgent`, which DO
declare ConflictException and were left on the shared sentinel).

RESTRAINT: `CreateModelCopyJob`'s two required-field checks also return
`ErrValidation`, but that op's declared set (AccessDenied/InternalServer/
ResourceNotFound/TooManyTags) has no ValidationException either -- no
declared code fits "field required" here. Left as-is with a comment
recording the gap; inventing a replacement would be the exact bug this
sweep removes.

TESTS: added `error_envelope_shape_test.go`, 4 new `_RealClient` tests
driving the real `aws-sdk-go-v2` client and asserting `errors.As` into
`*types.ValidationException` -- each confirmed to fail against the
unmodified code first (all four failed with the old ConflictException/
ResourceNotFoundException `*smithy.GenericAPIError` in the chain, exactly
as the bug predicts). Corrected 3 existing tests that asserted only the
raw HTTP status code and therefore could not have detected this class:
`handler_custom_model_deployments_test.go` ("duplicate deployment name",
409->400), `handler_provisioned_throughput_test.go` ("duplicate name",
409->400), `handler_test.go` (`TestHandler_ResourcePolicy`, "put on a
nonexistent resource is not found" -> renamed "...is a validation error",
404->400). All three: 1 status-code assertion each, value corrected,
assertion count unchanged (1 before, 1 after, all three).

`errcodeaudit` (gopherstack-r3pr/r08q) reports ZERO findings, confident or
needs-review, for either `services/bedrock` or `services/iotwireless` --
consistent with this being class-A envelope-shape bugs (a real SDK-defined
code used on the wrong operation), not class-B fabricated codes (a string
the SDK never defines anywhere), which is what that tool targets.

Gates: `go build`, `go vet` (repo-wide, clean), `go test -race -count=1`,
`golangci-lint run` (0 issues after one `golines -m 120` pass on the new
test file) -- all clean on `./services/bedrock/...`. No new
cyclop/gocyclo/gocognit/funlen nolints (0 in this package, unchanged).

## 2026-09-06 ListImportedModels maxResults fix (gopherstack-kkfs)

Verified against `bedrock@v1.66.4/api_op_ListImportedModels.go` before
touching anything, per the issue's own instruction: `ListImportedModelsInput`
does declare `MaxResults *int32` (line 46), alongside `NextToken`,
`NameContains`, `CreationTimeAfter`/`CreationTimeBefore`, `SortBy`
(`types.SortModelsBy`), `SortOrder` (`types.SortOrder`). `validators.go` has
no `validateOpListImportedModelsInput` at all -- no client-side range check
on `MaxResults`, same as every other List op in this service; a large or
negative value is neither clamped nor rejected by the real SDK, so gopherstack
doesn't invent that behavior either.

The premise held: `ListImportedModels` (model_import_jobs.go) took four bare
positional params (nameContains, creationTimeAfter, creationTimeBefore,
nextToken), had no `MaxResults`/Input struct, and the handler
(handler_model_import_jobs.go) never even read the `maxResults` query
param -- it always paginated at the fixed `bedrockDefaultPageSize` (100) via
`paginateBedrockSlice`. Exact same shape `ListModelImportJobs` had before its
own earlier fix (see that op's entry above): its sibling was already
Input-struct-backed (`ListModelImportJobsInput`), so this fix follows suit
rather than inventing a new pattern -- added `ListImportedModelsInput`
(models.go) mirroring `ListModelImportJobsInput` minus `StatusEquals`/
`SortBy`/`SortOrder` (this op never modeled those, before or after; out of
scope here -- it has always sorted CreationTime-ascending only, tie-broken
by ImportedModelArn, and still does). The backend now threads
`in.MaxResults`/`in.NextToken` through the existing `paginate()` helper
(same one `ListModelImportJobs`/`ListEvaluationJobs`/etc. use) instead of
`paginateBedrockSlice`, which defaults an absent/non-positive `MaxResults`
to `bedrockDefaultPageSize` -- i.e. today's behavior is unchanged for an
absent `maxResults` (still page-100-by-default, not literally unbounded,
since that was already true before this fix), while an explicit smaller or
larger value is now honored instead of silently ignored.

Declared errors (`awk`+`grep` on `deserializeOpErrorListImportedModels`,
deserializers.go): `UnknownError`, `AccessDeniedException`,
`InternalServerException`, `ThrottlingException`, `ValidationException` --
unchanged by this fix, no error-path behavior touched.

Ordering stability: `TestListImportedModelsSortIsTotal`
(pagination_sort_totality_test.go, pre-existing, updated only for the new
call signature) already walks 105 tied-CreationTime items 30 times and
confirms zero drops/duplicates/reordering across repeated calls; new
`TestListImportedModels_MaxResults/ordering_is_stable_across_calls` adds a
direct two-call comparison scoped to this fix.

TESTS: `model_import_jobs_maxresults_test.go` (new) --
`TestListImportedModels_MaxResults` covers `smaller_page_returns_exactly_that_many_plus_a_token`,
`resuming_with_the_token_returns_the_remainder`, `absent_maxresults_still_returns_everything`,
`ordering_is_stable_across_calls`. `handler_list_maxresults_test.go` gained a
`ListImportedModels` table entry (HTTP-level maxResults=1 query-string
check). Confirmed failing against the unmodified backend: hand-reverted
`ListImportedModels`'s pagination call from `paginate(models, maxResults,
nextToken)` back to `paginateBedrockSlice(models, nextToken)` (ignoring
`in.MaxResults` entirely, matching the original bug) -- the two page-size
subtests and the new handler-table entry failed exactly as predicted
(`"...should have 2 item(s), but has 5"`, `"...should have 1 item(s), but
has 3"`), while `absent_maxresults_still_returns_everything` and
`ordering_is_stable_across_calls` still passed (correctly -- those aspects
were never broken); restored, all gates re-run clean.

Gates: `go build`, `go test -race -count=1 ./services/bedrock/...`,
`golangci-lint run services/bedrock/...` -- 0 issues, all clean.

## 2026-09-06 second-pass audit sweep (gopherstack-wg7i): 2 ghost-row bugs fixed, 3 filed

Second pass over the four items the 2026-09-04 bedrock audit ran out of
budget for: janitor-interval/completion-delay mismatch, goroutine/timer
leaks, unbounded map growth, and a dedicated ghost-row sweep of
guardrail-versions / knowledge-base-data-sources / agent-aliases.

**Sweep 1 -- janitor interval vs completion delay: CLEAN.** Read
bedrockruntime's PARITY.md first for the prior bug's shape (its `StartWorker`
hardcoded a 1-hour tick against a 5s `defaultAsyncInvokeCompletionDelay`, so
a real running server left jobs unadvanced for up to an hour). bedrock's
`janitor.go` defines both `defaultJobCompletionDelay` and
`defaultJanitorInterval` as the same literal (`5 * time.Second`) in one
`const` block; `Handler.StartWorker` (handler.go) passes
`defaultJanitorInterval` to `RunJanitor`, and every advancer that takes a
delay (`AdvanceCustomizationJobStatuses`, `AdvanceCopyImportJobStatuses`,
`AdvanceAdvancedPromptOptimizationJobStatuses`) is called from
`runJanitorTick` with `defaultJobCompletionDelay` -- a single shared source
of truth, not two independently hardcoded numbers. The other two advancers
(`AdvanceProvisionedModelThroughputStatuses`, `AdvanceCustomModelDeploymentStatuses`)
take no delay parameter at all -- they advance any resource in `Creating` on
the very next tick, so there is no delay for an interval to outpace.

**Sweep 2 -- goroutine and timer leaks: CLEAN.** Grepped
`go func(|time.NewTicker|time.NewTimer|time.After(` across every non-test
`.go` file in this package: exactly one hit, `handler.go`'s `StartWorker`
goroutine, which calls `Backend.RunJanitor` and participates in this
package's `service.BackgroundWorker`/`service.Shutdowner` convention --
`Shutdown` cancels `janitorCancel` and blocks on `janitorDone` (or the
passed-in ctx). `RunJanitor` builds a `pkgs/worker.Group` and calls
`g.Ticker(...)`, which internally does `ticker := time.NewTicker(interval);
defer ticker.Stop()` (pkgs/worker/group.go:91-92) and returns only after
`<-ctx.Done()`; `RunJanitor` itself blocks on `<-ctx.Done()` then calls
`g.Stop()`. No hand-rolled ticker, no unstoppable goroutine.

**Sweep 3 -- unbounded map growth: 2 genuine findings, both fixed.** Walked
`InMemoryBackend`'s per-resource maps (store.go) against every `Delete*`
method:
  - `agentVersions`/`agentVersionCounters` (map[string]\*store.Table /
    map[string]int, keyed by agentID) and `agentCollaborators`
    (map[string]\*store.Table, keyed by agentID) were never touched by
    `DeleteAgent` -- only `agentsByName`/`agentTags` were pruned there
    (gopherstack-cq0z, 2026-09-06, fixed the latter). **FIXED**: `DeleteAgent`
    (agents.go) now deletes `agentVersionCounters[agentID]` outright and
    calls `.Reset()` (not `delete()`, see the added code comment) on the
    agent's `agentVersions`/`agentCollaborators` tables if present --
    `Reset()` because `agentVersionsStore`/`agentCollaboratorsStore`
    (store_setup.go) register each per-agent table under
    `"agentVersions:"+agentID` in `b.registry` exactly once; deleting the
    outer map entry would make a later call to either accessor (e.g. from
    `persistence.go`'s Restore, which pre-registers every
    (prefix, parentID) pair present in an incoming snapshot) call
    `store.Register` on that same name again and panic (`store: table ...
    already registered`, registry.go:46). This is also a sweep-4 ghost-row
    fix, see below. Test: `TestDeleteAgent_ClearsVersionsAndCollaborators`
    (ghost_row_wg7i_test.go).
  - `agentTags` (map[string]map[string]string, keyed by an entirely
    caller-supplied `resourceArn` string) backs the generic
    `/tags/{resourceArn}` REST route (`dispatchTagRoutes`, handler_agents.go)
    shared by every agent-domain resource type (agent, agent alias,
    knowledge base, data source, flow, flow alias, prompt, ...).
    `TagAgentResource` (agents.go) does zero existence validation against
    `resourceArn` -- any string, including one that names no real resource,
    creates a permanent entry. Only `DeleteAgent` prunes its own resource's
    entry (`agentTags[ag.AgentArn]`, gopherstack-cq0z); `DeleteKnowledgeBase`,
    `DeleteDataSource`, `DeleteFlow`, `DeleteFlowAlias`, `DeletePrompt`,
    `DeleteAgentAlias`, `DeleteAgentActionGroup` prune none of theirs. **NOT
    FIXED this pass** -- a correct fix needs either a resourceArn-existence
    check at Tag-time or a prune call added to every taggable resource's
    Delete* across ~7 files, wider than this pass's two-fix budget. Filing
    for gopherstack to track separately.
  - Also noticed but not independently fixed (same shape, smaller/rarer):
    `flowVersions`/`flowVersionCounters` (keyed by flowID) and `flowAliases`
    entries are never pruned by `DeleteFlow`; `promptVersions`/
    `promptVersionCounters` (keyed by promptID) are never pruned by
    `DeletePrompt`; `arpVersionCountByPolicy` (keyed by policyARN) and
    `arpAnnotations`/`arpAnnotationSetHash`/`arpAnnotationsUpdatedAt` (keyed
    by `policyARN+":"+buildWorkflowID`) are never pruned by
    `DeleteAutomatedReasoningPolicy`/`deleteARPArtifacts` or
    `DeleteAutomatedReasoningPolicyBuildWorkflow`. Filing as a follow-up
    (same root cause as the agentTags finding: this backend's "delete the
    parent, forget the child index" pattern recurs across flows/prompts/ARP,
    not just agents). `ingestionJobs`/`agentKBAssociations`/`kbDocuments`
    orphan the same way on `DeleteKnowledgeBase` -- see sweep 4.

**Sweep 4 -- ghost-row ish ick on named parent-child relationships:**
  - **Guardrail versions: CLEAN.** `DeleteGuardrail` (guardrails.go), when
    called with no version (full delete), already ranges
    `b.guardrailVersions` and deletes every `GuardrailID+":"+Version` entry
    belonging to the guardrail being removed. Pre-existing, correct.
  - **Knowledge-base data sources: BUG, FIXED.** `bedrockagent@v1.58.4
    api_op_DeleteKnowledgeBase.go`'s doc comment: "Deletes a knowledge base.
    Before deleting a knowledge base, you should disassociate the knowledge
    base from any agents that it is associated with by making a
    DisassociateAgentKnowledgeBase request." -- no cascade documented, but no
    finding here rests on an invented cascade: `CreateDataSourceWithConfiguration`
    (data_sources.go) already validates the parent KB exists at creation
    time, so `GetDataSource`/`ListDataSources`/`UpdateDataSourceWithConfiguration`
    silently *not* re-checking that the KB still exists is this backend's
    own internal inconsistency, not a missing AWS-documented cascade. Before
    the fix, `GetDataSource(kbID, dsID)` and `ListDataSources(kbID, ...)`
    both kept returning a data source after its parent KB was deleted.
    **FIXED**: `DeleteKnowledgeBase` (knowledge_bases.go) now ranges
    `b.dataSources` and deletes every entry whose `KnowledgeBaseID` matches,
    mirroring `DeleteGuardrail`'s existing pattern exactly. Test:
    `TestDeleteKnowledgeBase_RemovesDataSources` (ghost_row_wg7i_test.go).
    `ingestionJobs` and `kbDocuments` (also keyed off kbID) have the identical
    gap and were deliberately left alone this pass -- filing separately
    rather than widening this fix.
  - **Agent aliases: CLEAN (by construction).** `DeleteAgent` (agents.go)
    already refuses deletion outright (`ErrAlreadyExists`, "has active
    aliases and cannot be deleted") whenever `b.agentAliases` has any row
    for that agentID, so an agent can never be deleted out from under a
    live alias -- there is no code path that orphans one. Noted in passing,
    not fixed: gopherstack does not implement real AWS's
    `DeleteAgentInput.SkipResourceInUseCheck` bool
    (`bedrockagent@v1.58.4 api_op_DeleteAgent.go:36-39`) at all, so this
    block can never be bypassed even when a real caller sets that flag --
    a parity gap in the opposite direction (too strict, not a leak), out of
    this audit's scope; filing separately.

Files changed: `services/bedrock/knowledge_bases.go` (DeleteKnowledgeBase
cascades to data sources), `services/bedrock/agents.go` (DeleteAgent clears
agentVersionCounters and Resets agentVersions/agentCollaborators),
`services/bedrock/ghost_row_wg7i_test.go` (new -- both regression tests,
each confirmed failing against the unmodified code before the fix, per
commit history).

Filed for tracking (not fixed this pass, all same discovered-but-out-of-budget
shape): agentTags leak for every non-Agent taggable resource type;
flowVersions/flowVersionCounters/flowAliases never pruned by DeleteFlow;
promptVersions/promptVersionCounters never pruned by DeletePrompt;
arpVersionCountByPolicy/arpAnnotations/arpAnnotationSetHash/
arpAnnotationsUpdatedAt never pruned by DeleteAutomatedReasoningPolicy or
DeleteAutomatedReasoningPolicyBuildWorkflow; ingestionJobs/kbDocuments never
pruned by DeleteKnowledgeBase; DeleteAgent doesn't implement
SkipResourceInUseCheck.

**All five of the above (except SkipResourceInUseCheck, which is unrelated --
too strict, not a leak) are now fixed: see gopherstack-jkiu below.**

Gates: `GOTOOLCHAIN=go1.26.6 go test -race ./services/bedrock/...` and
`GOTOOLCHAIN=go1.26.6 golangci-lint run services/bedrock/...` -- 0 issues,
both clean.

## 2026-09-07 (gopherstack-jkiu): 5 filed-not-fixed leaks from the wg7i sweep, closed

Follow-up to the 2026-09-06 sweep above, which filed five parent-delete prune
gaps rather than fixing them (over budget that pass). All five premises held
up under re-verification, with one correction on item 1's resource list.

1. **agentTags leak for non-Agent taggable resources -- GHOST ROW, fixed.**
   `ListAgentResourceTags` (agents.go) does zero existence validation on
   `resourceArn`, so a resource's tags stay visible via `GET /tags/{arn}`
   after the resource itself is deleted -- not merely a leak. Verified which
   agent-domain resource types actually have an ARN a client could tag:
   Agent (already pruned by DeleteAgent, gopherstack-cq0z), AgentAlias
   (`AgentAliasArn`), KnowledgeBase (`KnowledgeBaseArn`), Flow (`FlowArn`),
   FlowAlias (`FlowAliasArn`), Prompt (`PromptArn`). **Correction to the
   filed premise:** `DataSource` has no ARN field at all (models.go:898-909)
   -- `CreateDataSourceWithConfiguration` never mints one -- so there is no
   natural ARN for `DeleteDataSource` to prune; it was never really "leaking"
   in the sense the other five are, only nameable by a client passing an
   arbitrary string (true of any nonexistent resource, not specific to data
   sources). **FIXED**: `DeleteAgentAlias` (agent_aliases.go), `DeleteFlow`
   (flows.go), `DeleteFlowAlias` (flow_aliases.go), `DeletePrompt`
   (prompts.go), and `DeleteKnowledgeBase` (knowledge_bases.go) now each
   `delete(b.agentTags, <ownArn>)` before returning, mirroring `DeleteAgent`'s
   existing prune of `agentTags[ag.AgentArn]`.

2. **flowVersions/flowVersionCounters/flowAliases orphaned by DeleteFlow --
   mixed, fixed.** `flowVersions[flowID]` is a lazily-registered
   `*store.Table[FlowVersion]` (store_setup.go's `flowVersionsStore`,
   registered under `"flowVersions:"+flowID`); `GetFlowVersion`/
   `ListFlowVersions` don't check the parent flow still exists, so this is a
   GHOST ROW, proven by `TestDeleteFlow_PrunesTagsVersionsAndAliases`.
   `flowAliases` is the single global `*store.Table[FlowAlias]` (not
   per-parent); `GetFlowAlias`/`ListFlowAliases` likewise return rows for a
   deleted flow -- also a GHOST ROW, same test. `flowVersionCounters` is a
   plain `map[string]int` (store_setup.go's registerAllTables doc comment) --
   a MEMORY LEAK ONLY, since flow IDs are never reused (monotonic counter),
   so a stale counter entry is never observed by any accessor. **Reset-vs-
   delete**: `flowVersions[flowID]` gets `.Reset()` (landmine: it is
   registered once on `b.registry` under a composite name; `delete()`-ing the
   map entry would make a later accessor re-`Register` the same name and
   panic -- exact mirror of `DeleteAgent`'s existing comment in agents.go).
   `flowAliases` gets a range-and-delete of matching entries (it is the
   single global table, not a lazy per-parent one -- `Reset()` would wipe
   every flow's aliases, not just this one -- mirrors `DeleteKnowledgeBase`'s
   existing `dataSources` cascade). `flowVersionCounters[flowID]` gets a
   plain `delete()` (ordinary map, no registry involvement).

3. **promptVersions/promptVersionCounters orphaned by DeletePrompt -- mixed,
   fixed.** Same shape as item 2's flow half: `promptVersions[promptID]` is a
   lazily-registered per-parent `store.Table` -- GHOST ROW via
   `GetPromptVersion`/`ListPromptVersions`, proven by
   `TestDeletePrompt_PrunesTagsAndVersions`, fixed with `.Reset()` (same
   landmine). `promptVersionCounters[promptID]` is a plain counter map --
   MEMORY LEAK ONLY (prompt IDs are never reused), fixed with `delete()`.
   Prompts have no alias concept in this API, so there is no third leg here
   (unlike flows).

4. **ARP annotation and version-count maps orphaned by
   DeleteAutomatedReasoningPolicy and DeleteAutomatedReasoningPolicyBuildWorkflow
   -- MEMORY LEAK ONLY, fixed.** `arpVersionCountByPolicy`,
   `arpAnnotations`, `arpAnnotationSetHash`, and `arpAnnotationsUpdatedAt` are
   all plain maps (store_setup.go's registerAllTables doc comment
   explicitly lists them as not `store.Table`-backed), so `delete()` is
   correct throughout -- no Reset-vs-delete landmine applies. None is a
   ghost row: every annotation accessor (`GetAutomatedReasoningPolicyAnnotations`,
   `UpdateAutomatedReasoningPolicyAnnotations`, ...) calls
   `mustGetARPBuildWorkflow` first, which 404s once the build workflow is
   gone, so a stale `arpAnnotations` entry is never read back.
   **Correction/refinement to the filed premise**: `arpVersionCountByPolicy`
   is keyed by `policyARN` alone (not by build workflow), so it can only be
   orphaned by `DeleteAutomatedReasoningPolicy`, not by
   `DeleteAutomatedReasoningPolicyBuildWorkflow` -- fixed with a `delete()`
   in `DeleteAutomatedReasoningPolicy` only. The three annotation-state maps
   are keyed by `policyARN+":"+buildWorkflowID` and are genuinely orphaned by
   *both* delete paths (a whole-policy delete implicitly deletes every one of
   its build workflows via `deleteARPArtifacts`, and a single build-workflow
   delete removes just that key) -- fixed by extracting a shared
   `deleteARPAnnotationState(policyARN, buildWorkflowID)` helper, called from
   both `deleteARPArtifacts`'s per-workflow loop and
   `DeleteAutomatedReasoningPolicyBuildWorkflow` directly. Tests:
   `TestDeleteAutomatedReasoningPolicy_PrunesVersionCounterAndAnnotations`,
   `TestDeleteAutomatedReasoningPolicyBuildWorkflow_PrunesAnnotations`.

5. **ingestionJobs/kbDocuments orphaned by DeleteKnowledgeBase -- GHOST ROW,
   fixed.** Same root cause as gopherstack-wg7i's `dataSources` fix in this
   exact function: `ingestionJobs` and `kbDocuments` are both single global
   `store.Table`s filtered by `KnowledgeBaseID`/`DataSourceID` in their List
   accessors, with no check that the parent KB still exists.
   `GetIngestionJob`/`ListIngestionJobs` and `ListKnowledgeBaseDocuments` all
   kept returning rows for a deleted KB before this fix -- proven by
   `TestDeleteKnowledgeBase_PrunesAgentTagsAndIngestionArtifacts`. **FIXED**:
   `DeleteKnowledgeBase` now also ranges `b.ingestionJobs` and `b.kbDocuments`
   and deletes every entry whose `KnowledgeBaseID` matches, mirroring the
   existing `dataSources` cascade in the same function. Not extended to
   `DeleteDataSource` (deleting a single data source without deleting its
   parent KB) -- that path has the identical gap but is not one of this
   issue's five items; noted for a future pass rather than silently widening
   scope. **Fixed 2026-09-07, see gopherstack-y0to below.**

Files changed: `services/bedrock/agent_aliases.go` (DeleteAgentAlias prunes
agentTags), `services/bedrock/flow_aliases.go` (DeleteFlowAlias prunes
agentTags), `services/bedrock/flows.go` (DeleteFlow prunes agentTags, Resets
flowVersions, clears flowVersionCounters, cascades to flowAliases),
`services/bedrock/prompts.go` (DeletePrompt prunes agentTags, Resets
promptVersions, clears promptVersionCounters),
`services/bedrock/knowledge_bases.go` (DeleteKnowledgeBase prunes agentTags,
cascades to ingestionJobs and kbDocuments),
`services/bedrock/automated_reasoning_policies.go` (DeleteAutomatedReasoningPolicy
clears arpVersionCountByPolicy; new `deleteARPAnnotationState` helper shared
by DeleteAutomatedReasoningPolicy's `deleteARPArtifacts` and
DeleteAutomatedReasoningPolicyBuildWorkflow), `services/bedrock/export_test.go`
(new test-only bridges: FlowVersionCounterForTest, PromptVersionCounterForTest,
ARPVersionCountForTest, ARPAnnotationStateExistsForTest),
`services/bedrock/ghost_row_jkiu_test.go` (new -- seven regression tests, each
confirmed failing against the unmodified code before the fix, then restored;
see commit history).

Gates: `GOTOOLCHAIN=go1.26.6 go test -race ./services/bedrock/...` and
`GOTOOLCHAIN=go1.26.6 golangci-lint run services/bedrock/...` -- 0 issues,
both clean.

## 2026-09-07 (gopherstack-y0to): DeleteDataSource had the same ghost row one level down

`DeleteKnowledgeBase` cascades to `ingestionJobs`/`kbDocuments` as of
gopherstack-jkiu above, which explicitly declined to extend the fix to
`DeleteDataSource` and filed this issue instead.

**GHOST ROW, fixed.** `GetIngestionJob`/`ListIngestionJobs`
(ingestion_jobs.go) and `ListKnowledgeBaseDocuments`
(knowledge_base_documents.go) do zero existence check on the data source --
they filter the single global `ingestionJobs`/`kbDocuments` tables by
`KnowledgeBaseID`/`DataSourceID` fields alone -- so all three kept returning
rows for a `DataSourceID` that `DeleteDataSource` had already removed. Same
root cause as jkiu's item 5, one level down. (`GetKnowledgeBaseDocuments` is
unaffected: it already existence-checks `b.dataSources` before reading, so
it 404s correctly.)

**FIXED**: `DeleteDataSource` (data_sources.go) now also ranges
`b.ingestionJobs` and `b.kbDocuments` and deletes every entry whose
`KnowledgeBaseID` and `DataSourceID` both match, mirroring
`DeleteKnowledgeBase`'s existing cascade in knowledge_bases.go. No
Reset-vs-delete landmine here: both are single global `store.Table`s, not
lazily-registered per-parent ones, so range-and-delete is correct (same
reasoning as jkiu item 5).

**Sibling check**: nothing else is orphaned by `DeleteDataSource`.
`DataSource` (models.go:898-909) still has no ARN field, confirming jkiu's
finding that it cannot leak into `agentTags`. No other map in the backend is
keyed by `DataSourceID` (store.go's field list checked).

**Composition with `DeleteKnowledgeBase`**: the two cascades are independent
range-and-delete passes over the same tables with no shared state or
call-through -- `DeleteKnowledgeBase` does not call `DeleteDataSource`, so
there is no double-delete or double-lock. Verified by
`TestDeleteKnowledgeBase_StillCascadesAfterDataSourceCascadeFix` (KB deleted
directly, without deleting its data source first, still cascades) alongside
the new `DeleteDataSource`-path tests.

Files changed: `services/bedrock/data_sources.go` (`DeleteDataSource`
cascades to `ingestionJobs` and `kbDocuments`),
`services/bedrock/ghost_row_y0to_test.go` (new -- three regression tests;
the ghost-row assertion confirmed failing against the unmodified code before
the fix, then restored; see commit history).

Gates: `GOTOOLCHAIN=go1.26.6 go test -race ./services/bedrock/...` and
`GOTOOLCHAIN=go1.26.6 golangci-lint run services/bedrock/...` -- 0 issues,
both clean.

## 2026-09-07 (gopherstack-kr6t): DeleteAgent ignored SkipResourceInUseCheck

**TOO STRICT, fixed.** `DeleteAgentInput.SkipResourceInUseCheck` (a plain
`bool`, not `*bool`; bedrockagent@v1.58.4 api_op_DeleteAgent.go:38, doc:
"By default, this value is false and deletion is stopped if the resource is
in use. If you set it to true , the resource will be deleted even if the
resource is in use.") was declared in the SDK but never read on this
backend's `DeleteAgent` path, so a caller who legitimately asked to bypass
the alias-in-use precondition was refused with `ConflictException`
unconditionally.

Only the query param is wire-observable: `serializers.go:1564-1565`
serializes it with `if v.SkipResourceInUseCheck { encoder.SetQuery(...) }`,
so "absent" and "explicit false" are indistinguishable on the wire and both
mean "perform the check" -- there is no separate "explicit false" case to
get wrong at the plain-`bool` level despite the field not being a pointer.

**Sibling check**: five `Delete*Input` structs in bedrockagent@v1.58.4 carry
`SkipResourceInUseCheck` -- `DeleteAgent`, `DeleteAgentVersion`,
`DeleteAgentActionGroup`, `DeleteFlow`, `DeleteFlowVersion` (grepped across
the module's `api_op_Delete*.go`). `DeleteAgentAlias`, named as a candidate
in the issue, does **not** carry the field at all -- its `Input` has only
`AgentAliasId`/`AgentId`. Of the five, only `DeleteAgent` has an existing
in-use gate in this backend (the alias check); `DeleteAgentVersion`,
`DeleteAgentActionGroup`, `DeleteFlowVersion` delete unconditionally with no
gate to skip, and `DeleteFlow` already unconditionally cascades its aliases
with no gate either. So `DeleteAgent` is the only op with the omission this
issue describes; the other four were left alone.

**Alias fate when skipped**: skipping the check must not leave the
bypassed aliases addressable as ghost rows -- gopherstack-wg7i's commit
message had recorded "agent aliases are clean by construction since
DeleteAgent refuses while any exist," an invariant this fix breaks on
purpose. Matched this package's own cascade convention (`DeleteFlow`
unconditionally deletes `flowAliases` for the flow being deleted;
`DeleteKnowledgeBase`/`DeleteDataSource` cascade their dependents the same
way): `DeleteAgent`, when `skipResourceInUseCheck` is true and aliases
exist, now deletes every `AgentAlias` for that agent (and its `agentTags`
entry, matching `DeleteAgentAlias`'s own per-item cleanup) instead of
leaving them behind. Proven by
`TestDeleteAgent_SkipResourceInUseCheck_True_CascadesAliases`, which creates
two aliases on the deleted agent plus one on a sibling agent and asserts the
sibling's alias survives untouched.

**FIXED**: `DeleteAgent` (agents.go) takes a new `skipResourceInUseCheck
bool` parameter; the alias-in-use guard is skipped when true, and the
alias cascade above runs whenever the agent is deleted. `handleDeleteAgent`
(handler_agents.go) reads `c.QueryParam("skipResourceInUseCheck")` via
`strconv.ParseBool`, so a missing or unparsable value defaults to `false`
(check performed), matching the SDK's own absent-means-false wire
semantics.

Files changed: `services/bedrock/agents.go` (`DeleteAgent` signature and
alias-cascade), `services/bedrock/handler_agents.go` (reads the query
param), `services/bedrock/ghost_row_wg7i_test.go` (updated the one existing
caller for the new signature), `services/bedrock/ghost_row_kr6t_test.go`
(new -- six regression tests; the two behavior-asserting ones confirmed
failing against the unmodified guard/cascade before the fix, then
restored; see commit history).

Gates: `GOTOOLCHAIN=go1.26.6 go test -race ./services/bedrock/...` and
`GOTOOLCHAIN=go1.26.6 golangci-lint run services/bedrock/...` -- 0 issues,
both clean.

## gopherstack-okok: Delete* invented-"status"-member sweep (2026-09-11)

Verified at HEAD: the specific claim (DeletePromptVersion/DeleteFlow/
DeleteFlowVersion emitting a fabricated `status: "Deleting"` member) was
**already fixed** by c78177958 (2026-09-02), which predates this issue
being filed (2026-08-29) but landed after. Confirmed by reading the current
handlers plus `bedrockagent@v1.58.4` deserializers.go's
`awsRestjson1_deserializeOpDocumentDelete{Prompt,Flow,FlowVersion,FlowAlias}Output`
-- none declare a status member, and none of gopherstack's current outputs
emit one.

Full sweep of every `Delete*` op in `services/bedrock` and
`services/bedrockagent` (AgentsHandler/Handler's Agent, AgentAlias,
AgentVersion, AgentActionGroup, Flow, FlowVersion, FlowAlias,
KnowledgeBase, DataSource, KnowledgeBaseDocuments, Prompt, PromptVersion,
plus the core-bedrock control-plane Delete ops, all of which have empty
SDK outputs) found one real bug, not the status-fabrication class:

**Bug found and fixed**: `services/bedrock/handler_agents.go`'s
`handleDeleteAgentVersion` emitted the deleted version under the wire key
`"version"` instead of the real `DeleteAgentVersionOutput` member
`"agentVersion"` (confirmed: `bedrockagent@v1.58.4` deserializers.go's
`awsRestjson1_deserializeOpDocumentDeleteAgentVersionOutput`, case
`"agentVersion"`). A typed client's `AgentVersion` field was always nil.
Fixed by using the existing `respAgentVersion` constant. The sibling
`bedrockagent` package's own `handleDeleteAgentVersion` already used the
correct key.

Every other swept op's emitted key set matches its SDK deserializer's
declared member set exactly (including the legitimate `status`/
`agentStatus`/`agentAliasStatus`/`dataSourceId`+`knowledgeBaseId`+`status`
members on `DeleteAgent`/`DeleteAgentAlias`/`DeleteAgentVersion`/
`DeleteDataSource`/`DeleteKnowledgeBase`, which really do exist on those
outputs -- only Delete{Prompt,PromptVersion,Flow,FlowVersion,FlowAlias,
AgentActionGroup} and the empty-output core-bedrock ops have no status-like
member).

Locked by `TestDeleteOps_ExactWireKeySet` in both
`services/bedrock/delete_output_shape_test.go` and
`services/bedrockagent/delete_output_shape_test.go`: table-driven,
raw-body (`map[string]any`) exact-key-set assertions per op (a typed client
can't observe either a missing real key or an extra fabricated one, so the
raw body is the only way to prove the set is exact).

## gopherstack-n3zi: typed-client coverage sweep (2026-09-12)

Typed-client census (`cmd/opcensus` + `cmd/clientcoverage`): 48/179 (26.8%) ->
105/179 (58.7%) ops driven by a real aws-sdk-go-v2 client anywhere in this
repo's tests. `services/bedrock/realclient_guardrails_evaluation_and_model_governance_test.go` added, 15
subtests covering guardrail versions, model invocation logging, account
data retention, evaluation jobs, model import jobs, inference profiles,
foundation model agreements, use-case-for-model-access, marketplace model
endpoints, prompt routers, custom model deployment/customization/invocation
job stops, advanced prompt optimization jobs, automated reasoning policies,
and tags/resource policy -- the named priority families for this pass.
The bedrock-agent (AgentsHandler) family -- CreateAgent/Flow/Prompt/
KnowledgeBase/DataSource and their Get/List/Update/Delete siblings, 74 ops
-- was deliberately not attempted: it was not among this slice's named
priority families.

**Bugs found and fixed, all by a decoded typed-client value, none by status
code alone (every call returned 200/201/204):**

1. `UpdateCustomModelDeployment` never called `parseBody` at all --
   confirmed via `handler_custom_model_deployments.go`. The real, required
   `ModelArn` field (the entire point of the op: point a deployment at a
   new model) was silently dropped on every request. Fixed by threading
   `body []byte` through `routeStubDeploymentOps`/`routeStubMiscOps` and
   parsing it; `custom_model_deployments.go`'s `UpdateCustomModelDeployment`
   now takes and applies `modelARN`.
2. `GetMarketplaceModelEndpoint`/`UpdateMarketplaceModelEndpoint` returned
   the endpoint flat with no wrapper; real `GetMarketplaceModelEndpointOutput`/
   `UpdateMarketplaceModelEndpointOutput` require the whole endpoint nested
   under `"marketplaceModelEndpoint"` (bedrock@v1.66.4 deserializers.go:9536,
   :18574) -- a real client's required output field always decoded nil.
   Fixed by reusing the existing `createMarketplaceModelEndpointOutput`
   wrapper for both.
3. The shared `marketplaceEndpointOutput` wire struct never emitted the
   real, required `endpointStatus` member (types.go:5208) at all -- only
   the separate, optional `status` -- so a real client's `EndpointStatus`
   always decoded empty regardless of lifecycle state. Fixed by emitting
   both from the same backend field.
4. `CancelAutomatedReasoningPolicyBuildWorkflow` stamped the workflow
   status `"Cancelled"`, and `StartAutomatedReasoningPolicyBuildWorkflow`
   stamped a freshly-created workflow `"Running"` -- neither is a real
   `AutomatedReasoningPolicyBuildWorkflowStatus` enum value
   (bedrock@v1.66.4 types/enums.go:267-274 declares only SCHEDULED /
   CANCEL_REQUESTED / PREPROCESSING / BUILDING / TESTING / COMPLETED /
   FAILED / CANCELLED). Fixed to `"CANCELLED"`/`"BUILDING"`; existing tests
   hardcoding the old values were corrected, not weakened.

**Accept-and-drop / disclosed, not fixed:** `DeleteAutomatedReasoningPolicyTestCase`/
`UpdateAutomatedReasoningPolicyTestCase`/`DeleteAutomatedReasoningPolicyBuildWorkflow`'s
real, required `LastUpdatedAt` optimistic-concurrency token is accepted by
the SDK client-side validator but this backend has no per-record revision
tracking to check it against (same class as several other services'
revisionId fields) -- not fixed this pass, consistent with this file's
existing precedent for unenforced concurrency tokens elsewhere.

Gates: `go build ./...`, `go vet ./services/bedrock/...`,
`golangci-lint run --new-from-rev=HEAD ./services/bedrock/...` (0 issues),
`go test -race -count=1 ./services/bedrock/... ./pkgs/persistence/...` --
all clean. No persisted-struct field changed in bedrock this pass; no
version bump.

## gopherstack-n3zi: AgentsHandler typed-client coverage sweep (2026-09-12)

Typed-client census (`cmd/opcensus` + `cmd/clientcoverage`): bedrock 105/179
(58.7%) -> 177/179 (98.9%) ops driven by a real aws-sdk-go-v2 client
somewhere in this repo's tests. `services/bedrock/realclient_agents_flows_and_knowledge_bases_test.go`
added, 16 cases, drives all 74 of the prior pass's deliberately-skipped
AgentsHandler (bedrock-agent sub-API) family except GetAgentMemory/
DeleteAgentMemory (72 of 74) through the real `bedrockagent` client (plus
`PutEnforcedGuardrailConfiguration`/`ListEnforcedGuardrailsConfiguration`/
`DeleteEnforcedGuardrailConfiguration` through the core `bedrock` client):
agent lifecycle, action groups, aliases, collaborators, knowledge-base
associations, versions, knowledge bases, data sources, ingestion jobs,
knowledge-base documents, flows, flow aliases, flow versions, prompts,
prompt versions, enforced guardrail config.

**Six real wire bugs found and fixed, all by a decoded typed-client value
never asserted before:**

1. `IngestKnowledgeBaseDocuments`/`GetKnowledgeBaseDocuments`/
   `DeleteKnowledgeBaseDocuments`/`ListKnowledgeBaseDocuments` decoded a
   flat `documentIds: []string` request/response shape; the real wire
   (bedrockagent@v1.58.4 serializers.go:9157/8192, types.DocumentContent/
   DocumentIdentifier) is a `dataSourceType` + `s3.s3Location.uri` (or
   `custom.customDocumentIdentifier.id`) union, and the response's
   `KnowledgeBaseDocumentDetail.identifier` is the same union nested one
   level deeper, plus required `status`/`updatedAt`. A real client's
   request never decoded any document at all. Fixed with `KBDocumentIdentifier`
   (knowledge_base_documents.go) and matching wire structs
   (handler_knowledge_base_documents.go); `KnowledgeBaseDocument` gained
   `DataSourceType`/`StatusReason`/`UpdatedAt`.
2. `AssociateAgentCollaborator`/`UpdateAgentCollaborator`/
   `GetAgentCollaborator`/`ListAgentCollaborators` decoded the collaborator
   reference from an invented flat `collaboratorArn` field; the real wire
   (serializers.go:112, types.AgentDescriptor) nests it under
   `agentDescriptor.aliasArn`, and the real, required
   `collaborationInstruction`/`collaboratorName` request fields were
   dropped entirely. The response was also missing the required
   `agentDescriptor`/`collaborationInstruction`/`collaboratorName`/
   `lastUpdatedAt` members (deserializers.go:14971). Fixed end to end
   (agent_collaborators.go, handler_agent_collaborators.go, models.go);
   `AgentCollaborator.AgentAliasArn`'s persistence json tag was also fixed
   from `"-"` (never persisted!) to `"agentAliasArn"`.
3. `CreateFlow`/`GetFlow`/`UpdateFlow` never stored or emitted
   `executionRoleArn` or `version`, both required `CreateFlowOutput`/
   `GetFlowOutput` members (a real client's ExecutionRoleArn/Version
   fields were always nil). Fixed by threading `executionRoleArn` through
   Create/UpdateFlow and stamping the Flow resource's own top-level
   version as `"DRAFT"` (flowDraftVersion, distinct from CreateFlowVersion's
   numbered snapshots).
4. `AssociateAgentKnowledgeBase`/`GetAgentKnowledgeBase`/
   `UpdateAgentKnowledgeBase` dropped the required `createdAt`/`updatedAt`
   AgentKnowledgeBase output members entirely. Fixed
   (agent_knowledge_base_associations.go); also wired the previously-dropped
   optional `knowledgeBaseState` request field on Associate.
5. `GetAgentVersion`/`ListAgentVersions` emitted the version number under
   `agentVersion` instead of the real flat `version` key
   (deserializers.go's AgentVersion case list) -- a real client's `Version`
   field always decoded nil, the one field the op exists to return. Also
   missing required `agentArn`/`agentName`/`agentResourceRoleArn`/
   `updatedAt`. Fixed (agents.go, models.go).
6. `CreatePromptVersion` wrapped its response in a fabricated
   `"promptVersion"` envelope; the real `CreatePromptVersionOutput` has no
   httpPayload member (deserializers.go:2388 reads flat top-level
   `id`/`arn`/`createdAt`/... keys, the same no-wrapper convention already
   documented for Flow/Prompt). Every real client's CreatePromptVersion
   decoded every field to its zero value. Fixed by returning the
   `PromptVersion` struct flat (handler_prompt_versions.go); `PromptVersion`
   gained `PromptArn`/`UpdatedAt` and its `PromptID` tag moved from the
   fabricated `promptId` to the real `id`.

A seventh bug (`PutEnforcedGuardrailConfiguration` requiring `inputTags`,
a field the real request never sends) was found on the *core*, non-shadowed
`bedrock.Handler` and is live in production; see its own `ops:` entry above.

Three non-additive persisted-field changes (`AgentCollaborator.CollaboratorArn`
removed, `AgentVersion`'s and `PromptVersion`'s version/id tags renamed) got
tolerant `UnmarshalJSON` overrides (accepting the old wire-wrong keys as a
fallback) instead of a version bump, per this task's guidance; the other
three struct changes (`Flow`, `AgentKnowledgeBaseAssociation`,
`KnowledgeBaseDocument`) are purely additive. `pkgs/persistence/testdata/snapshot_inventory.json`'s
`bedrock` row refreshed via `-update`; diff confirmed limited to that one
row, version held at 3.

Gates: `go build ./...` (whole module), `go vet ./services/bedrock/...`,
`golangci-lint run --new-from-rev=HEAD ./services/bedrock/...` (0 issues),
`go test -race -count=1 ./services/bedrock/... ./pkgs/persistence/...` --
all clean. `go run ./cmd/paritylint`: 0 FAIL. No version bump.

## 2026-09-13 (gopherstack-xhu2t reqfielddiff campaign, non-query-protocol slice)

`cmd/reqfielddiff` flagged 6 tier-1 fields. Five were false positives,
already declared and applied: `CreateAdvancedPromptOptimizationJob.
EncryptionKeyArn` (handler_advanced_prompt_optimization_jobs.go:68-89,
stored+echoed), `CreateModelInvocationJob.RoleArn`
(handler_model_invocation_jobs.go:61-80, stored+echoed via the variadic
opts pattern), `CreatePromptRouter.FallbackModel`
(handler_prompt_routers.go:79-99, applied), `CreateProvisionedModelThroughput.
ModelUnits` (handler_provisioned_throughput.go:53-72, range-validated and
stored), and `ListPromptRouters.Type`
(handler_prompt_routers.go:152-154, `q.Get("type")` applied as a real
filter in `ListPromptRouters` -- a query-read blind spot, same class as
gopherstack-99nj).

The sixth, `CreatePromptRouter.ClientRequestToken`, was recorded rather
than fixed -- see `items_still_open`.

No code changes this pass. Gates unaffected: `go build ./...` clean; `go
vet ./services/bedrock/...` clean; `go test -race -count=1 -p 2
./services/bedrock/...` `ok`; `go run ./cmd/paritylint` 0 FAIL.

## 2026-09-17 (gopherstack-m2eiu): AgentsHandler deleted, dead code

AgentsHandler and its whole agent/flow/prompt/knowledge-base/data-source/
ingestion-job domain (models, backend, handler, tests) are deleted: every
route it registered lost to services/bedrockagent.Handler (MatchPriority 87
vs 85), so its ops never executed in production. Two ops it advertised,
GetAgentMemory/DeleteAgentMemory, belong to bedrock-agent-runtime, a module
this repo doesn't vendor -- not a bedrock or bedrockagent gap, dropped with
the rest. bedrockSnapshotVersion bumped 3->4. `go build ./...`/`go vet ./...`
clean; `go test -race -count=1 ./services/bedrock/` `ok`.

## 2026-09-18 (over-wide List-summary sweep, gopherstack-dv4s)

All 17 census-flagged List ops verified member by member against the
pinned SDK. 9 needed a fix: ListAdvancedPromptOptimizationJobs leaked
jobDescription/encryptionKeyArn/failureMessage/inputConfig/outputConfig/
modelConfigurations (narrowed to `advancedPromptOptimizationJobSummaryOutput`);
ListAutomatedReasoningPolicies leaked a phantom `status` and lacked
required `policyId`/`version`; ListCustomModels leaked `tags` and lacked
`ownerAccountId` (this is a single-account emulator, so always the
backend's own account -- not fabricated); ListEvaluationJobs lacked the
two required members `jobType`/`evaluationTaskTypes` (both derived from
the stored EvaluationConfig, same pattern as the pre-existing JobType
derivation) plus the optional `evaluatorModelIdentifiers`;
ListImportedModels leaked `jobArn`/`jobName` (Get-only; a new
`importedModelToSummaryWire` replaces the shared Get/List function for
List); ListMarketplaceModelEndpoints leaked `endpointConfig`/
`endpointName`/`endpointStatus` (`endpointName` isn't a real member of
either shape at all -- narrowed to `marketplaceEndpointSummaryOutput`,
existing tests asserting its presence fixed to match real AWS);
ListModelCopyJobs leaked a phantom `lastModifiedTime`, used the wrong key
`tags` instead of `targetModelTags`, and lacked `targetModelName` (a new
`modelCopyJobToSummaryOutput` replaces the shared Get/List function for
List, leaving Get's own pre-existing gaps untouched -- out of this pass's
scope); ListModelCustomizationJobs lacked `endTime` (already tracked on
the domain model, just never surfaced); ListModelInvocationJobs lacked
`clientRequestToken`/`message` (both already tracked). 8 ops
(ListAutomatedReasoningPolicyBuildWorkflows, ListCustomModelDeployments,
ListFoundationModels, ListGuardrails, ListInferenceProfiles,
ListModelImportJobs, ListPromptRouters, ListProvisionedModelThroughputs)
were already exactly the real Summary shape and needed no change.
Unsourced Summary members recorded in `items_still_open`, not fabricated.
Proof: `list_summary_shapes_test.go`. `go build ./...`/`go vet
./services/bedrock/...` clean; `go test -race -count=1
./services/bedrock/...` `ok`; `golangci-lint run ./services/bedrock/...`
0 issues; no `backendSnapshot` field changed (persistence guard
unaffected).

## 2026-09-19 (enumcheck sweep): MarketplaceModelEndpoint status/endpointStatus conflation

MarketplaceModelEndpoint's wire "status" was set from the endpoint's
lifecycle (Creating/Active/Deregistered) -- that's the real, distinct
`endpointStatus` free-string member (required, previously duplicated onto
both keys); the real `status` is `types.Status`
(REGISTERED/INCOMPATIBLE_ENDPOINT). Fixed `marketplaceEndpointToOutput`/
`marketplaceEndpointToSummaryOutput` to emit `status: "REGISTERED"`
(constant -- no path here ever produces INCOMPATIBLE_ENDPOINT) and keep
`endpointStatus` on the lifecycle value. Proof: typed assertion on
`types.StatusRegistered` added to
`TestRealClient_GuardrailsEvaluationAndModelGovernance`; existing wire
tests updated to match.

## 2026-09-30: items_still_open burn-down

Fixed, proven through the typed SDK client in `realclient_list_filters_test.go`:
ListAutomatedReasoningPolicies now honours `policyArn` (lists that policy's
versions, ResourceNotFoundException when absent) and `maxResults`/`nextToken`;
ListFoundationModels applies `byProvider`/`byCustomizationType`/`byInferenceType`/
`byOutputModality` (enum-validated) and returns copies; every List op with a
`sortBy`/`sortOrder` binding now rejects values outside the SDK enums
(only `CreationTime`, `Ascending`, `Descending`) with ValidationException.

Already fixed at HEAD, items removed: UpdateAutomatedReasoningPolicyTestCase body
(`handler_automated_reasoning_policies_test.go:923`), ListEvaluationJobs
applicationTypeEquals (`handler_evaluation_jobs_test.go:878`) and sortOrder
(`TestRealClient_ListEvaluationJobsSortOrder`), RegisterMarketplaceModelEndpoint
body (`handler_marketplace_model_endpoints_test.go:100`), plus the stale
ListInferenceProfiles/ListMarketplaceModelEndpoints filter note and the
completed gopherstack-7znk path-model note.

## 2026-10-04 (gopherstack-jrfzw multi-region)

bedrock is region-isolated: guardrails, custom models, jobs, provisioned throughput and policies live per region. Each region runs its own status janitor, stopped on Reset, Shutdown or restore. Per-region sibling handlers via `pkgs/regionpeers`; snapshots gain an additive `regions` key only when a sibling exists (no version bump; older snapshots restore). `NewHandler` alone stays single-region. Proof: `TestHandler_MultiRegionIsolation`, `TestHandler_MultiRegionPersistence`, `TestSiblingJanitorStopsWithSibling`, `TestRegionIsolation/bedrock`. Limitation: the dashboard shows the home region only.

## 2026-10-04 (reqfielddiff tier-1 pass)

CreatePromptRouter now honours ClientRequestToken as an idempotency token: replaying a token with identical parameters returns the original router, changed parameters under the same token return ConflictException, and a new token with an existing name still conflicts. The token persists additively on the router (`clientRequestToken`). Proof: `TestCreatePromptRouter_ClientRequestToken`.

## 2026-10-05 (reqfielddiff tier-2 pagination)

FIXED: ListGuardrails, ListInferenceProfiles, ListMarketplaceModelEndpoints, ListPromptRouters honour maxResults (bedrock@v1.66.4 serializers.go:6585-7285); ListAutomatedReasoningPolicyBuildWorkflows, ListAutomatedReasoningPolicyTestCases and ListAutomatedReasoningPolicyTestResults now page through maxResults/nextToken (they returned everything). paginateBedrockSlice is folded into the generic `paginate`. RECORDED: a malformed nextToken still restarts at page one on every bedrock list op (shared `paginate`); the 1-100 range of the AR ops is not enforced. Proof: `TestListOps_HonourMaxResultsAndNextToken`.

## 2026-10-05 (undeclared response members)

GetCustomModel, GetGuardrail and GetModelCustomizationJob no longer emit tags (read them via ListTagsForResource), and marketplace endpoint outputs drop endpointName.

## 2026-10-12 (deep realism pass)

ListGuardrails with a guardrailIdentifier (ID or ARN) lists the DRAFT and every numbered version, as the SDK doc states (`TestListGuardrails_IdentifierListsAllVersions`). GetModelCustomizationJob returns endTime once the job is terminal (`TestGetModelCustomizationJob_EndTimeOnCompletion`). The foundation-model catalogue stays at the five seeded models. bedrock-agent lives in services/bedrockagent and was not part of this pass.

## Emulator choices where the vendor is silent

- CreateModelInvocationJob/CreateEvaluationJob client-token replays are remembered for 5 minutes; the pinned SDK does not state how long AWS keeps a token, so the window is unverified.

- Projects: ids are `proj_` plus 17 hex characters and ARNs are `arn:aws:bedrock:<region>:<account>:project/<id>`; the SDK documents neither format. The account's `default` project always exists, is listed first, accepts UpdateProject but never ArchiveProject, and is rejected by project-scoped retention storage calls.
- UpdateProject with neither name nor dataRetention returns the project unchanged.
- Data retention storage: S3BucketStatus is `active` once the bucket ARN parses; the bucket is not looked up. Organization scope is stored without checking that the account belongs to an organization.

## 2026-12-17: trusted access programs

All 11 trusted access program operations are implemented (SDK schemas read from bedrock@v1.76.0: routes under `/trusted-access-programs`, timestamps `date-time`, error set Validation/NotFound/Conflict).

Emulator choices, not AWS facts:
- Program catalog is a seeded default (`trustedAccessCatalog` in trusted_access_programs.go), five generic `demo-*` programs on example.com URLs covering approved-at-account, approved-at-organization, requestable, no-self-service and revoked. Real AWS programs, approvals and revocations are provider-owned and no operation creates them; no real program identifier was verifiable, so none is claimed. There is no configuration hook (the foundation-model catalog has none either).
- Status resolution follows the SDK enum docs: revoked beats approval; no approval is requestable (source program_default); otherwise the most specific non-inherit enrollment (project, account, organization) decides enabled/disabled, and no preference is eligible. Approval at the organization scope reaches accounts and projects; account approval reaches projects but not the organization.
- Start*Application never changes state or status (the SDK docs say it submits nothing and grants nothing), so there is no application lifecycle to progress. Each call mints a fresh opaque token valid one hour. Programs without an enrollment URL return ValidationException.
- Organization-scoped ops act on one implicit organization: the emulator has no cross-service organization-membership hook in bedrock, and management-account or delegated-administrator authority is not checked.
- Enrollments persist in the `trustedAccessEnrollments` registry table (additive; snapshot version unchanged).
