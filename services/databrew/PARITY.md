service: databrew
sdk_module: aws-sdk-go-v2/service/databrew@v1.51.0
last_audit_commit: 75c14a90f
last_audit_date: 2026-10-10
overall: A            # 2026-07-23: genuine fixes found across recipe version history, job/dataset field gaps, and an invented UpdateProject field
                      # 2026-08-29 (gopherstack-6flj/21my follow-up sweep): three more silent-drop bugs found one layer below the 2026-08-15 sweep's JobRun snapshot fix and below CreateDataset's Input.*InputDefinition sub-shapes, which the 2026-08-15/2026-08-21 passes read at the wrapper-key/required-member layer but not member-by-member against every nested struct. (1) types.JobRun.ValidationConfigurations (deserializers.go's awsRestjson1_deserializeDocumentJobRun, full case list re-verified: Attempt/CompletedOn/DatabaseOutputs/DataCatalogOutputs/DatasetName/ErrorMessage/ExecutionTime/JobName/JobSample/LogGroupName/LogSubscription/Outputs/RecipeReference/RunId/StartedBy/StartedOn/State/ValidationConfigurations -- 18 total) was an 8th real member the 2026-08-15 sweep's list of 7 missed entirely; JobRun had no field for it at all. (2) types.JobRun.DatasetName -- the Go field already existed on gopherstack's JobRun struct, but StartJobRun's snapshot-from-parent-Job constructor never set it, so a real client's DescribeJobRun/ListJobRuns always saw an empty DatasetName regardless of the profile job's real dataset. Both fixed by extending StartJobRun's existing snapshot-from-Job pattern (jobs.go). (3) types.DataCatalogInputDefinition.CatalogId/TempDirectory and types.DatabaseInputDefinition.QueryString/TempDirectory (both confirmed real via deserializers.go's awsRestjson1_deserializeDocumentDataCatalogInputDefinition/awsRestjson1_deserializeDocumentDatabaseInputDefinition case lists) had no slot on gopherstack's DataCatalogInput/DatabaseInput structs (models.go) at all -- a real client's CreateDataset/UpdateDataset silently lost these four fields on ingest, with DescribeDataset/ListDatasets always reporting them empty. Fixed additively (new struct fields decode automatically since DatasetInput is unmarshaled as a whole Go struct, no handler plumbing needed). See wire_field_fixes_test.go for all three real-SDK round-trip tests. Also ran `go run ./cmd/acceptguard` this pass: it flagged CreateConfiguration's handler reading a "Description" JSON field that is genuinely not a member of the real mq CreateConfigurationInput (that's mq, not databrew -- see mq's PARITY.md) -- no databrew/acceptguard findings this pass. `enumcheck`/`zeroguard`/`xmlitemwrap` had zero databrew findings. Everything else checked this pass (Schedule, Recipe/RecipeStep/RecipeAction/ConditionExpression, DataCatalogOutput/DatabaseOutput/DatabaseTableOutputOptions/S3TableOutputOptions, PathOptions/DatasetParameter/FilesLimit/FilterExpression/DatetimeOptions) matched the pinned SDK's wire shapes with no new findings -- see "ops NOT reached" note below for what this pass did not re-verify member-by-member.
                      # 2026-07-31: pkgs/sdkcheck reverse check found DeleteRecipe wrongly advertised/documented as a real SDK op (it isn't -- see its ops-block note); corrected, route left wired as internal test/tooling scaffolding. Grade held at A: a documentation defect, not a served-client bug.
                      # 2026-08-10: typed JobSample/DataCatalogOutputs/DatabaseOutputs/CSV-Excel-Json FormatOptions (see families.job_extras_typing), which exposed unvalidated enums and missing required-field checks that were silently accepted before; fixed StartProjectSession/SendProjectSessionAction accepting a nonexistent project name. ProfileConfiguration judged genuinely deep and left opaque -- see families.job_extras_typing. Grade held at A.
                      # 2026-08-11: fixed CreateJob (CreateProfileJob/CreateRecipeJob) accepting a DatasetName/ProjectName/RecipeReference.Name that was never created (gopherstack-gvdm) -- see CreateProfileJob/CreateRecipeJob notes. CreateProject's DatasetName/RecipeName were re-checked against the same botocore error list and confirmed to NOT document ResourceNotFoundException, so CreateProject's existing unvalidated behavior is correct and was left unchanged. Grade held at A.
                      # 2026-08-15 (gopherstack-6flj wrapper-key/nested-shape sweep): full layer-1/2 sweep of the 16 List/Describe/Get ops against restjson1 deserializers.go (case-sensitive, confirmed no strings.EqualFold in any deserializeDocument* body switch). Wrapper keys themselves were already clean (prior gopherstack-4gzs/jqh2 passes had already caught the account_id_field/ruleset_list_shape layer-1 bugs); the finds here were one layer deeper -- three never-emitted real members and one fabricated member, none from a wrong top-level key: (1) Recipe.ProjectName never modeled at all -- derived at read time from the reverse Project.RecipeName link, see families.recipe_project_name; (2) Project.OpenDate never modeled -- now set by StartProjectSession, its real trigger; (3) Project carried a "SessionStatus" field with no such member in the real type at all (confirmed absent from awsRestjson1_deserializeDocumentProject's full case list) -- removed; (4) JobRun never emitted Attempt/DataCatalogOutputs/DatabaseOutputs/JobSample/LogSubscription/Outputs/RecipeReference (7 real members) -- now snapshotted from the parent Job at StartJobRun, the only backend state they could come from. Grade held at A.
                      # 2026-08-21 (gopherstack-r80d batch 11, required-OUTPUT-member cut): 43 required output fields across 44 ops read end to end against databrew@v1.42.4's api_op_*.go/types.go (AST-style struct walk, not a grep window), cross-checked against every domain struct (Dataset/Job/JobRun/Project/Recipe/Ruleset/Schedule) and every client-side validators.go entry point. 1 bug: Dataset.Input (DescribeDatasetOutput/types.Dataset, both "This member is required.") was tagged `json:"Input,omitzero"` -- validateInput (validators.go:1271-1296) validates whichever of S3InputDefinition/DataCatalogInputDefinition/DatabaseInputDefinition is set but never requires at least one to be present, and validateOpCreateDatasetInput/validateOpUpdateDatasetInput only require the *Input pointer itself non-nil -- so a real client can send `Input: &types.Input{}` (no branch), which passed client-side validation, and DatasetInput's resulting zero value made omitzero drop the whole required "Input" key from both DescribeDataset and ListDatasets. Fixed by dropping the ",omitzero" tag (models.go) so a genuinely-empty Input still serializes as `{}` rather than being omitted -- same "required-but-reachably-empty" shape this campaign has hit in cleanrooms/bedrockagent, applied here for the first time to a top-level required pointer whose own sub-fields are all optional. Proven via a real aws-sdk-go-v2/service/databrew client round trip (wire_output_required_r80d_test.go), hand-reverted/confirmed-failing/restored, md5sum-verified byte-identical. Everything else read clean: every List op's required array is built via `make(..., 0, len(...))` (never nil/omitempty-gated); Project.RecipeName/Schedule.Name/Recipe.Name/RulesetItem.TargetArn/Rule.Name+CheckExpression (all required, no omitempty) are always populated because CreateX's own request validation (or the real SDK's client-side validator for Output.Location/S3TableOutputOptions.Location/DataCatalogOutput/DatabaseOutput's required sub-fields) makes the empty state unreachable; JobRun's Attempt/DataCatalogOutputs/etc. (all optional per the real type, not required) were out of scope. Grade held at A.
                      # 2026-09-07 (gopherstack-04pg re-verification): investigated the claim that BatchDeleteRecipeVersion deletes LATEST_WORKING unconditionally instead of only when the recipe has no other versions. Claim was FALSE against current code: batchDeleteOneRecipeVersion (recipes.go) already guards on `len(versions[name]) > 0` before allowing a LATEST_WORKING delete, reporting a ValidationException partial failure otherwise -- this guard was already in place and already documented in the BatchDeleteRecipeVersion row below (added alongside the 2026-08-15-era version-history work). What was actually missing was HTTP-handler-level regression coverage of this exact guard for the batch op specifically (existing tests covered it only for singular DeleteRecipeVersion, and BatchDeleteRecipeVersion's own tests covered other-version-not-found/used-by-job partial failures but never a LATEST_WORKING-blocked-by-published-version case). Added TestHandlerBatchDeleteRecipeVersion_LatestWorkingOnly and TestHandlerBatchDeleteRecipeVersion_LatestWorkingBlockedByPublished (recipes_test.go), both driven through the HTTP handler; hand-neutered the guard (`len(versions[name]) > 0` -> `false && ...`), confirmed the blocked-by-published test fails, restored, confirmed both pass. Grade held at A -- no source change, no regression, issue closed as not reproducible against current code.
ops:
  CreateDataset: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: now accepts PathOptions (S3 wildcard-path dataset config: FilesLimit/LastModifiedDateCondition/Parameters, incl. DatasetParameter.DatetimeOptions) -- was previously silently discarded. Also fixed: Dataset now carries AccountId (aws-sdk-go-v2/service/databrew/types.Dataset has an AccountId member; ListDatasets items were always echoing it empty). FIXED 2026-08-29: DataCatalogInputDefinition.CatalogId/TempDirectory and DatabaseInputDefinition.QueryString/TempDirectory now round-trip -- previously silently dropped, no slot on DataCatalogInput/DatabaseInput at all."}
  DescribeDataset: {wire: fixed, errors: ok, state: ok, persist: ok, note: "gopherstack-4gzs: CORRECTED -- see families.account_id_field. Was leaking AccountId (DescribeDatasetOutput has no such member); handler now clears it on a shallow copy before marshaling. 2026-08-21 (gopherstack-r80d batch 11): CORRECTED again -- required Input was tagged omitempty(zero) and vanished from the response for a dataset created with a reachably-empty types.Input{}; see families below and PARITY's dated overall note. FIXED 2026-08-29: DataCatalogInputDefinition/DatabaseInputDefinition extra fields now emitted, see CreateDataset note."}
  ListDatasets: {wire: fixed, errors: ok, state: ok, persist: ok, note: "2026-08-21 (gopherstack-r80d batch 11): same Dataset.Input omitzero fix as DescribeDataset -- ListDatasetsOutput.Datasets is []types.Dataset, the same required-Input shape. FIXED 2026-08-29: same DataCatalogInputDefinition/DatabaseInputDefinition extra fields as DescribeDataset."}
  UpdateDataset: {wire: fixed, errors: ok, state: ok, persist: ok, note: "fixed: now accepts PathOptions, same gap as CreateDataset. 2026-08-21 (gopherstack-r80d batch 11): UpdateDatasetInput.Input is also required and reachably empty the same way as Create -- covered by the same Dataset.Input tag fix. FIXED 2026-08-29: same DataCatalogInputDefinition/DatabaseInputDefinition extra fields as CreateDataset."}
  DeleteDataset: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateRecipe: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: RecipeVersion on the working draft is now the literal string \"LATEST_WORKING\" (was \"0.1\", a gopherstack-invented value) -- aws-sdk-go-v2/service/databrew/types.Recipe's RecipeVersion doc comment documents only numeric X.Y or the literal LATEST_WORKING/LATEST_PUBLISHED; the codebase's own CreateRecipeJob handler already defaulted unpublished RecipeReference.RecipeVersion to \"LATEST_WORKING\", confirming this is the real value."}
  DescribeRecipe: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: RecipeVersion is now a real parameter (was previously accepted on the wire via the recipeVersion query param -- confirmed against awsRestjson1_serializeOpHttpBindingsDescribeRecipeInput -- but silently ignored, always returning the single tracked version). Resolves \"\"/LATEST_PUBLISHED/LATEST_WORKING/a numeric version against the new real per-recipe version history (see families.recipe_version_history below). 2026-08-15: now also emits ProjectName -- see families.recipe_project_name."}
  ListRecipes: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: RecipeVersion filter (query param \"recipeVersion\") is now read and applied. Default (no filter) now matches the documented real behavior -- \"If RecipeVersion is omitted, ListRecipes returns all of the LATEST_PUBLISHED recipe versions\" -- so a never-published recipe no longer appears in a default listing; RecipeVersion=LATEST_WORKING lists every recipe's working draft regardless of publish state. Previously this filter didn't exist at all and every recipe was always listed once. 2026-08-15: now also emits ProjectName per item -- see families.recipe_project_name."}
  PublishRecipe: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: now appends a new numbered version (\"N.0\") to the recipe's real version history on every call instead of overwriting a single tracked \"1.0\" -- see families.recipe_version_history."}
  UpdateRecipe: {wire: ok, errors: ok, state: ok, persist: ok}
  # DeleteRecipe is intentionally NOT listed as an advertised SDK op here.
  # 2026-07-31 CORRECTION: the row that used to live at this position ("wire:
  # ok, ...") was inaccurate -- DeleteRecipe is not a real AWS DataBrew SDK
  # operation at all (verified against botocore's databrew service-2.json:
  # the only DELETE route under /recipes is DELETE
  # /recipes/{name}/recipeVersion/{recipeVersion}, i.e. DeleteRecipeVersion;
  # there is no bare "DELETE /recipes/{name}". Real clients delete an entire
  # recipe by calling BatchDeleteRecipeVersion with every version including
  # LATEST_WORKING). Caught by pkgs/sdkcheck's reverse check (commit
  # 12cfe14d5; gopherstack-vhw2 category A). The route (DELETE /recipes/{name}
  # with no sub-path -> handleDeleteRecipe, which still cascades to delete the
  # recipe's entire published version history) stays wired as internal
  # test/tooling scaffolding -- parseRecipeOp matches the real
  # "recipeVersion/{version}" suffix first, so this fallback never shadows a
  # real client's DeleteRecipeVersion/BatchDeleteRecipeVersion call.
  # GetSupportedOperations() no longer advertises it; see opDeleteRecipe's doc
  # comment in handler.go. Same resolution as CloudFront's
  # GetFunctionAssociations/SetFunctionAssociations and EMR's
  # ListTagsForResource.
  ListRecipeVersions: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: now backed by a real per-recipe published-version history (see families.recipe_version_history) instead of echoing the single tracked recipe row; excludes LATEST_WORKING per the real op's doc comment (\"except for LATEST_WORKING\"); a never-published recipe now correctly returns an empty (non-nil) Recipes list instead of one containing the working draft -- confirmed via a real aws-sdk-go-v2 client round trip (Test_SDKRoundTrip_ListRecipeVersions_BarePath, updated this pass). 2026-08-15: now also emits ProjectName per item -- see families.recipe_project_name."}
  BatchDeleteRecipeVersion: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: now a real backend op (was previously a bare DescribeRecipe existence check with a no-op body) operating on the real version history. Implements the documented split between whole-request rejection (empty/oversized/duplicate/syntactically-invalid version list -> ValidationException, nothing deleted) and per-version partial failure (a version that doesn't exist, or LATEST_WORKING while other versions still exist -> reported in the response's Errors list, call still succeeds) -- confirmed against aws-sdk-go-v2/service/databrew's BatchDeleteRecipeVersionInput/Output doc comments and types.RecipeVersionErrorDetail (RecipeVersion/ErrorCode/ErrorMessage). state=ok (was state=partial): no longer a single-version simplification. 2026-09-07 (gopherstack-04pg): re-verified the LATEST_WORKING-only-deletable-when-no-other-versions guard was already correctly implemented; added HTTP-handler-level regression tests (TestHandlerBatchDeleteRecipeVersion_LatestWorkingOnly/_LatestWorkingBlockedByPublished) since only the singular DeleteRecipeVersion op previously had coverage of this exact condition."}
  DeleteRecipeVersion: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: now a real backend op deleting one entry from the real version history; 404s for a version that doesn't exist (previously always 200 no-op'd); rejects LATEST_PUBLISHED and syntactically invalid identifiers with ValidationException (\"LATEST_PUBLISHED is not supported\" per the real op's doc comment); LATEST_WORKING only deletes (removing the whole recipe) when no published versions remain. state=ok (was state=partial)."}
  CreateProject: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: Project now carries AccountId, same gap class as Dataset"}
  DescribeProject: {wire: fixed, errors: ok, state: ok, persist: ok, note: "gopherstack-4gzs: CORRECTED -- see families.account_id_field. Was leaking AccountId (DescribeProjectOutput has no such member); handler now clears it on a shallow copy before marshaling. 2026-08-15: CORRECTED again -- see families.session_status_fabrication. Was fabricating a \"SessionStatus\" field the real type does not have at all; removed, and now emits the real OpenDate member instead (set by StartProjectSession)."}
  ListProjects: {wire: ok, errors: ok, state: ok, persist: ok, note: "2026-08-15: see families.session_status_fabrication -- same SessionStatus removal / OpenDate addition as DescribeProject."}
  UpdateProject: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: DELETED a gopherstack-invented DatasetName field -- aws-sdk-go-v2/service/databrew's UpdateProjectInput has only Name/RoleArn/Sample, no DatasetName (a project's dataset is fixed at creation); the handler/backend previously accepted and applied a DatasetName update with no basis in the real wire shape, making a project's dataset appear mutable in our own emulation. Now DatasetName is immutable after CreateProject, matching the real API."}
  DeleteProject: {wire: ok, errors: ok, state: ok, persist: ok}
  StartProjectSession: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: now rejects a project name that doesn't exist (ResourceNotFoundException, a documented error for this op) instead of echoing Name back with a 200; also now returns ClientSessionId (previously always dropped). AssumeControl/view-frame session lifecycle still not modeled -- structural, not a stub gap: there is no interactive session state to model beyond an opaque ID. 2026-08-15: now also sets the target Project's OpenDate (a real types.Project member) -- previously this handler only ran an existence check and never mutated project state at all, see families.session_status_fabrication."}
  SendProjectSessionAction: {wire: fixed, errors: ok, state: ok, persist: ok, note: "fixed: same existence check as StartProjectSession (ResourceNotFoundException is a documented error for this op too). Applying the action's RecipeStep/ViewFrame to a live session remains unmodeled -- structural, same reasoning as StartProjectSession. 2026-08-30 (reqfieldscan fifth-dispatch-shape sweep): DELETED a gopherstack-invented \"Action\" field from the request decode -- the real SendProjectSessionActionInput (serializers.go:2746) has no such top-level member at all; its actual fields are ClientSessionId/Preview/RecipeStep/StepIndex/ViewFrame. \"Action\" was always nil and never read, but its presence implied this handler processed a caller-supplied action, which it never could since AWS never sends that key."}
  CreateProfileJob: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: now accepts and stores Configuration (-> Job.ProfileConfiguration), JobSample, ValidationConfigurations, EncryptionMode, EncryptionKeyArn, LogSubscription, MaxCapacity, MaxRetries, Timeout -- all previously either parsed into a local var and silently dropped (MaxCapacity/MaxRetries/Timeout -- CreateJob had no signature slot for them at all) or not parsed from the request body in the first place (the rest), despite Job already having matching JSON output fields. Also: Job now carries AccountId. 2026-08-10: JobSample is now a typed *JobSample (was map[string]any) with Mode validated against SampleMode's two real values; EncryptionMode/LogSubscription now validated against their real enums too, all before any state is stored. 2026-08-11: DatasetName is now validated to reference an existing dataset (ResourceNotFoundException, per deserializers.go:465 in awsRestjson1_deserializeOpErrorCreateProfileJob) before the job is stored -- was previously accepted unvalidated, leaving a job pointing at nothing (gopherstack-gvdm)."}
  CreateRecipeJob: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: same MaxCapacity/MaxRetries/Timeout-silently-dropped-on-create bug as CreateProfileJob, plus now accepts DataCatalogOutputs, DatabaseOutputs, EncryptionMode, EncryptionKeyArn, LogSubscription (previously not parsed from the request body at all). 2026-08-10: DataCatalogOutputs/DatabaseOutputs are now typed ([]DataCatalogOutput/[]DatabaseOutput, were []map[string]any) with their real required members (DatabaseName+TableName; GlueConnectionName+DatabaseOptions; DatabaseOptions.TableName) and DatabaseOutputMode's one real enum value validated before storage; DataCatalogOutput's documented \"Overwrite not supported with DatabaseOptions\" constraint is now enforced too. 2026-08-11: DatasetName/ProjectName/RecipeReference.Name are now each validated (when non-empty) to reference an existing dataset/project/recipe (ResourceNotFoundException, per deserializers.go:960 in awsRestjson1_deserializeOpErrorCreateRecipeJob) before the job is stored (gopherstack-gvdm). RecipeReference.RecipeVersion is still not threaded through to a per-version existence check -- CreateJob only receives a recipe name, and the stored RecipeReference always hardcodes RecipeVersion=\"LATEST_WORKING\" regardless of what the caller sent; that's a separate, pre-existing wire-shape gap, not addressed here."}
  DescribeJob: {wire: fixed, errors: ok, state: ok, persist: ok, note: "gopherstack-4gzs: CORRECTED -- see families.account_id_field. Was leaking AccountId (DescribeJobOutput has no such member); handler now clears it on a shallow copy before marshaling."}
  ListJobs: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateProfileJob: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: now accepts Configuration/JobSample/ValidationConfigurations/EncryptionMode/EncryptionKeyArn/LogSubscription, same gap as CreateProfileJob. 2026-08-10: same JobSample typing/validation as CreateProfileJob, and validation now runs before UpdateJob mutates any other field on the stored Job (previously RoleArn/Outputs/etc. would apply even when extras were nonsense, since nothing validated them)."}
  UpdateRecipeJob: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: now accepts DataCatalogOutputs/DatabaseOutputs/EncryptionMode/EncryptionKeyArn/LogSubscription, same gap as CreateRecipeJob. 2026-08-10: same DataCatalogOutputs/DatabaseOutputs typing/validation as CreateRecipeJob, applied before any other field mutates."}
  DeleteJob: {wire: ok, errors: ok, state: ok, persist: ok}
  StartJobRun: {wire: fixed, errors: ok, state: ok, persist: ok, note: "unchanged from prior audit: STARTING -> SUCCEEDED after 100ms via a tracked goroutine (Shutdown-aware, no leak). 2026-08-15: CORRECTED -- see families.jobrun_job_snapshot. The returned JobRun never emitted Attempt/DataCatalogOutputs/DatabaseOutputs/JobSample/LogSubscription/Outputs/RecipeReference (7 real types.JobRun members); now snapshotted from the parent Job at start time. FIXED 2026-08-29: DatasetName (field existed but was never set) and ValidationConfigurations (no field at all) now also snapshotted -- see families.jobrun_job_snapshot."}
  ListJobRuns: {wire: fixed, errors: ok, state: ok, persist: ok, note: "2026-08-15: see families.jobrun_job_snapshot -- same fields as StartJobRun/DescribeJobRun, since all three share the JobRun type. FIXED 2026-08-29: DatasetName/ValidationConfigurations, same as StartJobRun."}
  DescribeJobRun: {wire: fixed, errors: ok, state: ok, persist: ok, note: "2026-08-15: see families.jobrun_job_snapshot -- same fields as StartJobRun/ListJobRuns. FIXED 2026-08-29: DatasetName/ValidationConfigurations, same as StartJobRun."}
  StopJobRun: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateRuleset: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: Ruleset now carries AccountId AND RuleCount, kept in sync with Rules on every Create/Update -- see families.ruleset_list_shape below."}
  DescribeRuleset: {wire: fixed, errors: ok, state: ok, persist: ok, note: "gopherstack-4gzs: CORRECTED -- see families.ruleset_list_shape. Was emitting the internal Ruleset struct directly, leaking AccountId/RuleCount (DescribeRulesetOutput, api_op_DescribeRuleset.go:39-77, has neither). Now emits RulesetDescribeView via newRulesetDescribeView (models.go)."}
  ListRulesets: {wire: fixed, errors: ok, state: ok, persist: ok, note: "fixed (prior pass): see families.ruleset_list_shape -- the real ListRulesetsOutput.Rulesets is []types.RulesetItem, whose deserializer reads \"RuleCount\" (an int), not \"Rules\" (the full list); every ruleset was silently reporting as having 0 rules to a real client's ListRulesets call. gopherstack-4gzs: CORRECTED (this pass) -- the fix for that gap emitted the internal Ruleset struct directly, which fixed RuleCount but leaked the full Rules list (rule text/thresholds/column selectors) that types.RulesetItem (types.go:1020) does not have at all. Now emits RulesetListItem via newRulesetListItem (models.go), which carries RuleCount but not Rules."}
  UpdateRuleset: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: RuleCount now kept in sync with Rules on update, same gap as CreateRuleset"}
  DeleteRuleset: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateSchedule: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed: Schedule now carries AccountId, same gap class as Dataset"}
  DescribeSchedule: {wire: fixed, errors: ok, state: ok, persist: ok, note: "gopherstack-4gzs: CORRECTED -- see families.account_id_field. Was leaking AccountId (DescribeScheduleOutput has no such member); handler now clears it on a shallow copy before marshaling."}
  ListSchedules: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateSchedule: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteSchedule: {wire: ok, errors: ok, state: ok, persist: ok}
  TagResource: {wire: ok, errors: ok, state: ok, persist: ok}
  UntagResource: {wire: ok, errors: ok, state: ok, persist: ok}
  ListTagsForResource: {wire: ok, errors: ok, state: ok, persist: ok}
families:
  error_wire_shape: {status: ok, note: "unchanged from prior audit: emits {\"__type\": \"<Exception>\", \"message\": \"...\"}, confirmed via a real aws-sdk-go-v2 client round trip (Test_SDKRoundTrip_ErrorsAreTyped)."}
  recipe_version_history: {status: ok, note: "NEW this pass, replaces the prior single-tracked-version simplification. InMemoryBackend now holds a real per-region, per-recipe ordered list of published version snapshots (recipeVersions, same order-sensitive-map pattern as jobRuns -- see store.go/store_setup.go doc comments), persisted via backendSnapshot.RecipeVersions. PublishRecipe appends a new numbered snapshot (\"N.0\", N = prior published count + 1) each call instead of overwriting a single \"1.0\"; the working draft (b.recipes table row) always keeps RecipeVersion=\"LATEST_WORKING\" and is independent of publish state. DeleteRecipe cascades to delete the recipe's entire version history (no ghost rows). Field-diffed against CreateRecipe/DescribeRecipe/ListRecipes/PublishRecipe/UpdateRecipe/DeleteRecipeVersion/BatchDeleteRecipeVersion/ListRecipeVersions doc comments in aws-sdk-go-v2/service/databrew/api_op_*.go and types.Recipe's RecipeVersion doc comment."}
  ruleset_list_shape: {status: ok, note: "gopherstack-4gzs: CORRECTED -- this entry previously argued that sharing one Ruleset Go struct for both DescribeRuleset and ListRulesets was wire-safe both ways because restjson1 clients silently ignore unrecognized JSON keys. The premise is true but the conclusion was wrong: DescribeRulesetOutput (api_op_DescribeRuleset.go:39-77) and types.RulesetItem (types.go:1020, used by ListRulesetsOutput.Rulesets) are real, genuinely different, narrower types -- Describe has Rules with no AccountId/RuleCount at all, List's RulesetItem (deserializers.go:11521) has AccountId+RuleCount with no Rules field at all -- so emitting the shared superset struct on either response was a genuine wire-shape lie regardless of SDK-client tolerance: a raw-body or non-SDK caller sees the leak (Describe's fabricated AccountId/RuleCount, or List's full rule text/thresholds/column selectors that real AWS never sends). Now emits RulesetDescribeView (DescribeRuleset) and RulesetListItem (ListRulesets) via dedicated converters newRulesetDescribeView/newRulesetListItem (models.go); the shared Ruleset struct is now internal storage only, never marshaled directly."}
  account_id_field: {status: ok, note: "gopherstack-4gzs: CORRECTED -- this entry previously argued that also including AccountId on Dataset/Job/Project/Schedule Describe responses (which don't have it in their real output shape) was harmless, on the same silently-ignored-unknown-key reasoning as ruleset_list_shape, to avoid needing four more split marshal types. The premise is true but the conclusion was wrong: DescribeDatasetOutput/DescribeJobOutput/DescribeProjectOutput/DescribeScheduleOutput (api_op_Describe{Dataset,Job,Project,Schedule}.go) have no AccountId member at all, so a raw-body or non-SDK caller sees a fabricated field regardless of SDK-client tolerance. aws-sdk-go-v2/service/databrew/types' Dataset/Job/Project/RulesetItem/Schedule (NOT Recipe -- it has no AccountId member) carry AccountId only on their List item shape. Now populated from the backend's account ID at Create time on all five entities for List responses; each Describe{Dataset,Job,Project,Schedule} handler clears AccountId on a shallow copy before marshaling (handler_datasets.go/handler_jobs.go/handler_projects.go/handler_schedules.go) instead of adding four more split types, since these four Describe outputs otherwise match their entity struct exactly. Ruleset's Describe/List split is handled by ruleset_list_shape above since it also needs Rules/RuleCount to differ."}
  job_extras_typing: {status: ok, note: "NEW 2026-08-10: JobSample, DataCatalogOutputs, DatabaseOutputs, and DatasetFormatOptions.Csv/Excel/Json were typed structs replacing map[string]any pass-through. Depth measured against aws-sdk-go-v2/service/databrew/types (v1.42.4) before typing, per shape: JobSample (1 level, 2 fields, no nesting) -- typed. CsvOptions/ExcelOptions/JsonOptions (1 level each, flat) -- typed. DataCatalogOutput/DatabaseOutput (3 levels: self -> DatabaseTableOutputOptions/S3TableOutputOptions -> S3Location; no union/interface types) -- typed. ProfileConfiguration (4 levels, 6 shapes) was left opaque then and typed 2026-10-01. Typing exposed real validation gaps: EncryptionMode/LogSubscription/JobSample.Mode enums and DataCatalogOutput/DatabaseOutput's documented required members were previously accepted unchecked; see jobs.go's validateJobExtras and PARITY's CreateProfileJob/CreateRecipeJob notes above. S3Location also gained BucketOwner (real member, previously omitted repo-wide -- additive/omitempty, no persistence break)."}
  recipe_project_name: {status: ok, note: "NEW 2026-08-15 (gopherstack-6flj): types.Recipe.ProjectName (deserializers.go's awsRestjson1_deserializeDocumentRecipe, case \"ProjectName\") was never modeled at all. This backend does not store the association on the recipe itself; CreateProject already stores the reverse link (Project.RecipeName), so DescribeRecipe/ListRecipes/ListRecipeVersions now derive it at read time via InMemoryBackend.recipeProjectName, a scan for a project whose RecipeName references the recipe. If more than one project references the same recipe name, the first match in key order is returned -- this backend does not enforce recipe-to-project uniqueness, and neither does the real service."}
  session_status_fabrication: {status: ok, note: "NEW 2026-08-15 (gopherstack-6flj): Project carried a \"SessionStatus\" field (always \"READY\" from CreateProject, never changed) with no such member on the real types.Project at all -- confirmed absent from awsRestjson1_deserializeDocumentProject's full case list (AccountId/CreateDate/CreatedBy/DatasetName/LastModifiedBy/LastModifiedDate/Name/OpenDate/OpenedBy/RecipeName/ResourceArn/RoleArn/Sample/Tags, no others). A real SDK client silently ignores the unrecognized key (same tolerance ruleset_list_shape/account_id_field above already established doesn't excuse fabrication), but a raw-body or non-SDK caller saw a field real AWS never sends -- removed (TestHandlerDescribeProject_NoSessionStatusFabrication). Replaced with the two real members the field was a poor stand-in for: OpenDate, now set by StartProjectSession (its real trigger; that handler previously only ran an existence check and never mutated project state at all); OpenedBy stays unpopulated, disclosed below -- no caller-identity infrastructure to derive it from, same as CreatedBy/LastModifiedBy elsewhere in this package."}
  jobrun_job_snapshot: {status: ok, note: "NEW 2026-08-15 (gopherstack-6flj): JobRun never emitted Attempt/DataCatalogOutputs/DatabaseOutputs/JobSample/LogSubscription/Outputs/RecipeReference -- 7 real types.JobRun members (deserializers.go's awsRestjson1_deserializeDocumentJobRun) with zero coverage in any prior audit of this service. StartJobRun now snapshots them from the parent Job at the moment the run starts, the only backend state they could come from; Attempt is always 1 since this backend never retries a run (StartJobRun always transitions STARTING->SUCCEEDED, see jobRunTransitionDelay in jobs.go). ErrorMessage/StartedBy are also real members and stay unpopulated, disclosed below. UPDATED 2026-08-29 (gopherstack-6flj/21my follow-up): the 2026-08-15 case-list read missed an 18th case, ValidationConfigurations, and DatasetName (already a field on the Go struct) was never actually wired into the StartJobRun snapshot literal -- both fixed the same way as the other 7, see wire_field_fixes_test.go."}
  dataset_input_reachably_empty: {status: ok, note: "NEW 2026-08-21 (gopherstack-r80d batch 11): Dataset.Input is required on DescribeDatasetOutput/ListDatasetsOutput's types.Dataset (both 'This member is required.'), but validators.go's validateInput never requires at least one of S3InputDefinition/DataCatalogInputDefinition/DatabaseInputDefinition to be set -- only validateOpCreateDatasetInput/validateOpUpdateDatasetInput's own top-level Input!=nil check gates a real client, so Input: &types.Input{} (every branch nil) passes client-side validation and is a genuinely reachable state. models.go's Input field was tagged json:Input,omitzero, which dropped the whole required key whenever that reachable state occurred. Fixed by removing the omitzero tag; a bare Input now serializes as an empty object rather than vanishing. Proven via a real aws-sdk-go-v2 client round trip (wire_output_required_r80d_test.go)."}
  caller_identity_and_required_members: {status: ok, note: "2026-10-07: CreatedBy/LastModifiedBy on datasets, recipes, projects, jobs, rulesets and schedules, Project.OpenedBy, JobRun.StartedBy and Recipe.PublishedBy (was the fabricated literal 'admin') come from awsmeta.CallerArn and are omitted when the caller is unresolved. Request-side required members are enforced (Rule.Name/CheckExpression, RecipeStep.Action.Operation, ConditionExpression.Condition/TargetColumn, CreateRuleset TargetArn/Rules, UpdateRuleset Rules) and recipe/ruleset/tag/project-session request fields were checked member by member against databrew@v1.42.4. Guarded by TestCallerIdentityStamps/TestRequiredMemberValidation."}
gaps: []
items_still_open: []
structural_gaps:
  - "StartProjectSession/SendProjectSessionAction view frames and recipe-step preview/apply need a real data-prep engine; JobRun.ErrorMessage cannot occur because StartJobRun always succeeds."
leaks: {status: clean, note: "StartJobRun's delayed STARTING->SUCCEEDED transition runs on a b.wg-tracked goroutine gated by b.svcCtx; Shutdown cancels svcCtx and waits on wg bounded by the caller's ctx (see shutdown_test.go). This pass added no new goroutines/tickers. The new recipeVersions map follows jobRuns' existing lifecycle pattern (Reset/Snapshot/Restore-wired, see store.go) and DeleteRecipe now cascade-deletes it so no ghost rows survive a deleted recipe."}
---

## Notes

### 2026-10-10 (realism pass)

- `--lifecycle-databrew` / `DATABREW_LIFECYCLE_DELAY` sets the job run STARTING-to-SUCCEEDED window (0 keeps 100ms); runs now pass through RUNNING at the halfway point, and a run stopped while RUNNING stays STOPPED instead of being overwritten with SUCCEEDED.
- List tokens are opaque and validated; MaxResults outside 1..100 is ValidationException; empty `NextToken` is omitted.
- Error messages carry the resource ("Dataset ds1 not found") instead of a bare code, and no longer repeat the exception code.
- Dataset `Format` enum, CUSTOM_ROWS `JobSample.Size`, and a recipe job's `RecipeReference.RecipeVersion` are validated.
- Cross-service gap (not fixed here, owned by services/scheduler): scheduler's RouteMatcher claims `/schedules` at higher priority, so CreateSchedule/ListSchedules from the DataBrew SDK never reach this service.

**2026-10-07:** CreateRecipe now enforces the SDK-required `Steps` member (absent/null is ValidationException; an empty list is accepted, as `validateOpCreateRecipeInput` only rejects nil). Test: `TestHandlerCreateRecipe_StepsRequired`.

**2026-10-01 (items_still_open burn-down):** ProfileConfiguration,
ValidationConfigurations, Rule.Threshold and Rule.ColumnSelectors are typed
and validated (required members, ThresholdType/ThresholdUnit/ValidationMode
enums); ruleset and job reads return deep copies. Tests:
typed_config_roundtrip_test.go.

**2026-09-19 (required-output-member census):** checked every op with >=1
SDK-required output member (41 ops, 43 members; `cmd/requiredoutputfields`)
against handler code -- Name/CreateDate on Job/Recipe/Dataset/Project/
Schedule/Ruleset, JobName/RunId/State on JobRun, RunId on Start/StopJobRun.
All struct fields lack `omitempty` and every handler path sets them
unconditionally (verified via models.go's Dataset/Job/Recipe/Project/
Ruleset/Schedule/JobRun definitions and their handler_*.go call sites). No
fixes needed.

**2026-08-13 (gopherstack-jqh2 pass 3):** re-extracted all 44 ops' real
method+path directly from `databrew@v1.42.4` serializers.go and drove them
through `ExtractOperation` via the new `handler_sdk_route_table_test.go`
(`TestExtractOperation_SDKRouteTable`, one subtest per op, `t.Parallel()`).
All 44 resolved correctly, including the generic `/jobs/{Name}`
Delete/Describe path shared by both job subtypes (ProfileJob/RecipeJob use
type-specific paths only for Create/Update) and every
same-path/different-method collision. No pre-existing table existed to
check, and no new routing bugs found. This test is now the permanent
regression guard for route-table drift.

## gopherstack-wlo1 (2026-08-22): Handler()'s dispatch-miss branch was untyped

`Handler()`'s own `if action == opUnknown { return c.String(http.StatusNotFound,
"not found") }` guard (handler.go) wrote a bare text/plain 404 -- a
different site from the `httputils.ReadBody` failure `gopherstack-o7gx`
already fixed in this same file. databrew is restjson1
(`databrew@v1.42.4` `awsRestjson1_` prefix; error decode via
`restjson.GetErrorInfo`), so a real client saw
`smithy.GenericAPIError{Code:"UnknownError"}`.

Reachability: `RouteMatcher` (handler.go) unconditionally matches "recipes"
(among other unambiguous segments) as the request path's first segment,
without inspecting the HTTP method, while `parseRecipeOp`
(handler_recipes.go) classifies by exact method: PUT with an empty name
segment matches none of its cases and falls through to `opUnknown`. (A
corrupted *path* alone doesn't reach this branch for GET, the method
`ListRecipes` really uses -- `parseRecipeOp` maps every non-empty-name GET
to `DescribeRecipe` and every empty-name GET to `ListRecipes` -- only a
method a real client never sends does, unlike the path-corruption technique
that worked for cleanrooms/apigateway/scheduler.)

Fixed: routes through the existing `handleError(c, errUnknownAction)` --
`errUnknownAction` (handler.go) already maps to `errCodeResourceNotFound`
("ResourceNotFoundException") at 404 in `handleError`'s own switch, so no
new exception vocabulary was introduced.

Proof: `TestHandler_WrongMethodSurfacesResourceNotFoundException`
(`handler_dispatch_malformed_test.go`) drives a real DataBrew client's
`ListRecipes` through a Finalize-stage middleware that rewrites the
request's HTTP method to PUT post-signing, keeping its `/recipes` path (no
name segment) unchanged. Hand-reverted `handler.go` to `git show HEAD`,
confirmed the test fails with `*json.SyntaxError: "invalid character 'o' in
literal null (expecting 'u')"`, restored the fix, `md5sum`-confirmed
byte-identical.

## 2026-08-29 pagination-helper arithmetic sweep (wrapper-key-sweep campaign)

`paginateKeys` (`paginate_helper.go` — the sole flat-key-list pagination helper, shared by
`ListDatasets`, `ListJobs`, `ListProjects`, `ListRecipes`, `ListRulesets`, `ListSchedules` —
6 call sites) verified clean: boundary walk, exact division, single-page,
empty, deletion-tolerant cursor (`>`-search, matching `services/dynamodb`'s `findStartIndex`
pattern — the correct precedent, not the buggy `==`-match one found elsewhere this pass),
cursor-past-end, and the `maxResults<=0` default-to-100 fallback all correct
(`paginate_helper_internal_test.go`). No bug found.

Two more `List*` operations pursue the same shape but hand-roll it inline rather than call
`paginateKeys`, since they don't paginate a flat key list: `ListRecipeVersions`
(`recipes.go`) and `ListJobRuns` (`jobs.go`) both paginate structs by a value cursor
(`RecipeVersion`/`RunID`) with the same `>`-search-and-default-to-len(...)-on-no-match
pattern as `paginateKeys` — read and confirmed correct by inspection (not independently unit
tested this pass, given existing coverage in `recipes_test.go`/`jobs_test.go`).

Gates: `go build`, `go vet` (repo-wide), `go test -race -count=1`, `golangci-lint run` —
all clean (`./services/databrew/...`).

## 2026-08-30 reqfieldscan fifth-dispatch-shape sweep

Ran `cmd/reqfieldscan` (after its own method-receiver-binding fix) against this package's
anonymous-inline-struct request decodes (opsworks-style handlers implementing
`service.JSONOpFunc` directly). 2 fields flagged, both hand-verified against the pinned
`databrew@v1.42.4` serializers:

- `handleSendProjectSessionAction`'s `Action map[string]any` field: FABRICATED, not on the
  real wire at all -- deleted, see SendProjectSessionAction's own note above.
- `handleStartProjectSession`'s `AssumeControl bool` field: confirmed real
  (`StartProjectSessionInput.AssumeControl`) but an honest, already-documented structural gap
  -- there is no interactive session state for it to control beyond the opaque
  `ClientSessionId` this handler already returns. Left as-is; no new PARITY note needed beyond
  StartProjectSession's existing one.

Gates: `go build`, `go vet`, `go test -race -count=1`, `golangci-lint run` -- all clean
(`./services/databrew/...`).

## 2026-09-12 (gopherstack-n3zi)

Typed-client coverage 27/44 -> 44/44 (0 uncovered). Added
`realclient_dataset_job_and_schedule_lifecycle_test.go`, one table-driven
`t.Parallel()` test with 5 cases driving every previously-untested op through a real
`aws-sdk-go-v2/service/databrew` client: DeleteDataset, DeleteJob,
DeleteProject, DeleteRecipeVersion, DeleteRuleset, DeleteSchedule,
ListJobs, ListProjects, ListSchedules, SendProjectSessionAction,
StopJobRun, UpdateDataset, UpdateProject, UpdateRecipe, UpdateRecipeJob,
UpdateRuleset, UpdateSchedule. Zero bugs found -- every op decoded
correctly on the first well-formed request, consistent with this
service's prior audit depth. Reused the existing `newRoundTripClient`
helper (`handler_sdk_roundtrip_test.go`) rather than adding a new one.
StopJobRun's race against the 100ms `jobRunTransitionDelay` (STARTING ->
SUCCEEDED) follows this package's own established
`TestStopJobRun_Success` pattern: call StopJobRun immediately after
StartJobRun with no sleep, reliably landing in STARTING before the
delayed transition fires. No `items_still_open` changes; no
`snapshot_inventory.json` change; no version bump.

## 2026-10-04 (gopherstack-jrfzw multi-region)

databrew already region-isolated: same-named resources in two regions stay separate and each region lists only its own. No code change. Proof: `TestRegionIsolation/databrew`.

## 2026-10-04 (gopherstack-uox6 value-semantics)

ListSchedules now honours `jobName` (schedules whose JobNames contains it); the query parameter was never merged into the request body.

## 2026-10-05 (gopherstack-uox6 pass 11, value semantics)

UpdateProject keeps an omitted Sample, UpdateDataset keeps omitted Format/FormatOptions/PathOptions, and UpdateRecipeJob/UpdateProfileJob keep MaxRetries when omitted (the SDK's plain int32 cannot send 0, so every other update zeroed it). Interpretation: the SDK is silent on omission; this follows the package's own UpdateSchedule/UpdateJob convention. Proof: `TestPartialUpdatesKeepOmittedMembers`. Recorded, unchanged: UpdateProject's output omits LastModifiedDate (optional member).
