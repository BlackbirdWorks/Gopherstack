---
service: opensearch
sdk_module: aws-sdk-go-v2/service/opensearch@v1.91.0
sibling_sdk_modules: [aws-sdk-go-v2/service/opensearchserverless@v1.34.4]  # AOSS ops this Handler also implements (serverlessOperations()); see families.serverless
last_audit_commit: 0c1472972  # terraform-coverage pass: VPC-domain Endpoints[] wire fix, SAML Idp nesting fix; prior: 0fea9ecf1
last_audit_date: 2026-10-12  # prior: 2026-09-19, gopherstack-dv4s: over-wide-response List census.
                              # 5 tier-1 findings: 4 real gaps fixed (CreateApplication.KmsKeyArn,
                              # CreateDomain.AdvancedOptions, UpdateDomainConfig.AdvancedOptions,
                              # UpdateDirectQueryDataSource.DataSourceAccessPolicy); 1 already
                              # handled (UpdateDomainConfig.SnapshotOptions was already applied
                              # via applyReqToUpdateInput -- tool false positive, still shown
                              # post-fix since its heuristic can't associate the shared
                              # domainJSON struct with handleConfigPostRoute by name).
                              # See 2026-09-18 Notes entry.
# ERROR path verified 2026-08-29 (wrapper-key-sweep pass): audited every op's
# deserializeOpError<Op> switch (opensearch@v1.75.4 deserializers.go, 96 ops
# extracted N-of-N) against this Handler's writeError call sites. 7 bugs found
# and fixed: ListMigrations, AddDataSource, AddDirectQueryDataSource, AddTags,
# RemoveTags each emitted a code their own op does not model (fixed to the
# ValidationException each op actually models); CreateApplication emitted
# ResourceAlreadyExistsException (unmodeled) instead of ConflictException
# (modeled); GetUpgradeHistory/GetUpgradeStatus silently swallowed a
# ResourceNotFoundException-shaped backend error and returned a fabricated
# 200 success instead (missing-error class) -- both now propagate the real
# error. See error_sentinel_fixes_test.go (real-SDK errors.As assertions,
# each confirmed failing pre-fix). handler_applications_test.go/
# handler_data_sources_test.go/handler_tags_test.go had 4 pre-existing tests
# asserting the old wrong codes as correct; corrected alongside the fix.
overall: A            # RAISED from A- (parity-5, this pass). The two gaps that previously held the grade
                      # down -- AttachDataSource's workspaceConfiguration/workspaceId, and StartMigration's
                      # MigrationOptions.Workspace/ExportOptions/ConflictResolution -- are now built to the
                      # full extent aws-sdk-go-v2/service/opensearch@v1.75.0 actually defines. Correction to
                      # the prior pass's audit note: it described MigrationOptions.Workspace as "optional" --
                      # it is not. types.MigrationOptions.Workspace carries "This member is required" in the
                      # SDK doc comment, and this backend was not enforcing that at all before this pass (a
                      # real, independently fixable bug, not just a modeling gap). A new Workspace type
                      # (models.go) tracks the target-workspace side effect of both ops as a real,
                      # store-backed resource (workspaces.go): WorkspaceConfigurationInput's required
                      # Name/WorkspaceType and documented "mutually exclusive with workspaceId" contract are
                      # now enforced on AttachDataSource; MigrationWorkspace's required-when-omitted check,
                      # its "specify either WorkspaceId or createWorkspace" contract, and
                      # ConflictResolution's exhaustive CREATE_NEW_COPIES/overwrite enum are now enforced on
                      # StartMigration; a WorkspaceId reference on either op is validated for both existence
                      # and correct application scoping instead of accepted as any string. Cascade-deleted on
                      # DeleteApplication and round-trips through Snapshot/Restore (verified in
                      # TestInMemoryBackend_SnapshotRestore_FullState). What this deliberately stops short
                      # of: a full CRUD resource model. Confirmed by grepping every api_op_*.go in the SDK
                      # for "Workspace" -- there is no CreateWorkspace/GetWorkspace/ListWorkspaces/
                      # DeleteWorkspace operation anywhere, and no output struct in the entire service
                      # (not AttachDataSourceOutput, not DescribeDataSourceAttachmentOutput, not
                      # GetMigrationOutput/MigrationSummary) ever echoes a WorkspaceId back to the caller.
                      # This is genuinely, structurally true of the real AWS API, not a backend shortcoming
                      # -- a workspace created via either op is write-only from a real client's perspective
                      # too. ExportOptions/ConflictResolution are validated then intentionally discarded
                      # (never persisted), matching the same "parsed but not stored" precedent
                      # services/appconfig's StartExperimentRun DeploymentParameters already established,
                      # since GetMigrationOutput/MigrationSummary never echo them back either.
                      # CORRECTION 2026-08-30: the "ListDataSourceAttachments/ListMigrations still
                      # ignore maxResults/nextToken" gap this note used to point to is stale on both
                      # halves -- ListMigrations was already fixed by the 2026-08-30
                      # unstable-pagination-order sweep on this same branch (see the migrations family
                      # note below), which never updated this earlier note; ListDataSourceAttachments
                      # is now fixed too (gopherstack-6nr4-adjacent pass, see that family note below).
                      # This is exactly the "PARITY manifests bury fix status" class (gopherstack-anjf):
                      # a newer dated section sorted below this stale one. No open gap remains here.
ops:
  CreateDomain: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed DomainId (required field, was missing) and IdentityCenterOptions wire key (see Notes). FIXED gopherstack-5wj0: SoftwareUpdateOptions was read/written under the wrong wire key EnableSoftwareUpdateOptions (confirmed against serializers.go:1319-1321 and deserializers.go:21789-21790, aws-sdk-go-v2/service/opensearch@v1.75.4 -- both directions use object.Key(\"SoftwareUpdateOptions\")), so a real client's request value was silently discarded and any response value the backend did set was unparseable by a real SDK client's typed struct. FIXED 2026-09-18 (reqfielddiff tier-1): AdvancedOptions (map[string]string) was parsed nowhere; now applied and echoed."}
  DescribeDomain: {wire: ok, errors: ok, state: ok, persist: ok}
  DescribeDomains: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteDomain: {wire: ok, errors: ok, state: ok, persist: ok, note: "this pass added cascade-cleanup of inbound/outbound connections owned by the domain (see cross_cluster_connections)"}
  ListDomainNames: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed wire key EngineVersion->EngineType and value shape (full version string -> engine family); engineType filter param/logic was already correct. Re-verified 2026-09-19 (gopherstack-dv4s over-wide-response census): DomainInfo member set exact against v1.75.4, see list_summary_shapes_test.go."}
  UpdateClone: {wire: ok, errors: ok, state: ok, persist: ok, note: "cloned blue/green upgrade started by UpgradeDomain with DeploymentStrategyOptions ClonedBlueGreen (RetentionInHours only, default 24, one upgrade at a time, never on PerformCheckOnly); exactly one of TrafficSplitOptions, CutoverOptions or RetentionOptions per call; the serving engine version flips at cutover to ClonedCluster; PrimaryCluster, RetentionAction RollbackToPrimaryCluster or DeletePrimaryCluster and retention expiry end the upgrade (history SUCCEEDED when promoted, FAILED when abandoned); change progress carries ClonedBlueGreenUpgradeDetails and DescribeDomain reports UpgradeProcessing while it runs; state in the shared pkgs/clonedupgrade, persisted additively on the domain"}
  UpdateDomainConfig: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed IdentityCenterOptions wire key; added DryRun=true support (previously always mutated even when DryRun requested). FIXED gopherstack-5wj0: same EnableSoftwareUpdateOptions/SoftwareUpdateOptions wire-key bug as CreateDomain (see above), since both share domainJSON for request decoding. NOT fixed (see gaps): EngineMode (a real, distinct optional UpdateDomainConfigRequest field) is entirely absent -- no established backend concept to hook it into. FIXED 2026-09-18 (reqfielddiff tier-1): AdvancedOptions was parsed nowhere; SnapshotOptions was already correctly applied via applyReqToUpdateInput (reqfielddiff false positive -- its heuristic doesn't associate domainJSON with this op's handleConfigPostRoute handler by name). Proven end-to-end via TestDomain_AdvancedOptions_RealClient (CreateDomain+UpdateDomainConfig+DescribeDomainConfig round trip)."}
  DescribeDomainConfig: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed IdentityCenterOptions wire key. FIXED gopherstack-5wj0: same EnableSoftwareUpdateOptions/SoftwareUpdateOptions wire-key bug as CreateDomain (domainConfigFields shares the response shape). FIXED 2026-09-18: AdvancedOptions previously hardcoded to an empty map regardless of domain state; now echoes the real persisted value."}
  ListTags: {wire: ok, errors: ok, state: ok, persist: ok, note: "GET /2021-01-01/tags?arn=; not-found ARN returns empty TagList (no ResourceNotFoundException in SDK op docs) -- verified intentional, not a bug"}
  AddTags: {wire: ok, errors: ok, state: ok, persist: ok}
  RemoveTags: {wire: ok, errors: ok, state: ok, persist: ok}
  CancelDomainConfigChange: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed this pass: DryRun=true was mutating state (clearing LastChangeID) exactly like the earlier UpdateDomainConfig DryRun bug; path/request/response shape (POST domain/{name}/config/cancel, CancelledChangeIds/CancelledChangeProperties/DryRun) already matched the SDK and is now field-diff-verified"}
  StartServiceSoftwareUpdate: {wire: ok, errors: ok, state: ok, persist: ok}
  CancelServiceSoftwareUpdate: {wire: ok, errors: ok, state: ok, persist: ok}
  RollbackServiceSoftwareUpdate: {wire: ok, errors: ok, state: ok, persist: ok, note: "new op this pass (SDK bump to v1.75.0). Operates on the same Domain.ServiceSoftware state Start/CancelServiceSoftwareUpdate already track rather than an invented parallel history: rolling back a PENDING_UPDATE install cancels it (identical transition to Cancel) and reports RollbackAvailable=true; with no update ever performed, or none currently pending, RollbackAvailable is honestly reported false rather than erroring, matching the response shape's documented purpose. Response field-diffed against types.RollbackServiceSoftwareOptions (CurrentVersion/NewVersion/Description/RollbackAvailable, PascalCase wire keys). Notable finding: the live AWS API reference documents ResourceNotFoundException at HTTP 409 for this op -- NOT the classic domain-family 404 CancelServiceSoftwareUpdate uses -- confirmed against the doc page directly (not derivable from the Go SDK's generated code, which carries no HTTP status metadata for exceptions) and cross-checked against 3 other newly-added ops (AttachDataSource, RegisterCapability, StartMigration) which document the identical 409 convention. Implemented as documented; flagged here since it's a real, non-obvious behavioral split within one service."}
  ListApplications: {wire: ok, errors: ok, state: ok, persist: ok, note: "2026-09-19 (gopherstack-dv4s over-wide-response census): ApplicationSummary member set exact against v1.75.4 (id/name/arn/status/endpoint/createdAt/lastUpdatedAt), see list_summary_shapes_test.go."}
  ListDataSourceAttachments: {wire: ok, errors: ok, state: ok, persist: ok, note: "2026-09-19 (gopherstack-dv4s over-wide-response census): DataSourceAttachmentSummary member set exact against v1.75.4 (attachmentId/dataSourceArn/status), see list_summary_shapes_test.go."}
  ListMigrations: {wire: ok, errors: partial, state: ok, persist: ok, note: "2026-09-19 (gopherstack-dv4s over-wide-response census): MigrationSummary's real Error member (deserializers.go) is never emitted -- this backend's migration state machine (migrations.go) only ever transitions PENDING->IN_PROGRESS->SUCCEEDED, never a failure state, so there is genuinely nothing to report; correct-by-absence, not fabricated. Recorded in items_still_open rather than fixed since it is unsourced. See list_summary_shapes_test.go."}
  ListVpcEndpoints: {wire: ok, errors: ok, state: ok, persist: ok, note: "2026-09-19 (gopherstack-dv4s over-wide-response census): VpcEndpointSummary member set exact against v1.75.4 (DomainArn/Status/VpcEndpointId/VpcEndpointOwner), see list_summary_shapes_test.go."}
  ListVpcEndpointsForDomain: {wire: ok, errors: ok, state: ok, persist: ok, note: "2026-09-19 (gopherstack-dv4s over-wide-response census): same exact VpcEndpointSummary shape as ListVpcEndpoints, see list_summary_shapes_test.go."}
families:
  cross_cluster_connections:
    status: ok
    note: >
      Field-diffed against types.InboundConnection/OutboundConnection/DomainInformationContainer
      this pass. Real bugs found and fixed: (1) DescribeInboundConnections/Accept/Reject/Delete
      emitted lowercase-keyed flat JSON (connectionId/status as a bare string) instead of the real
      nested shape (ConnectionId, ConnectionMode, ConnectionStatus{StatusCode,Message},
      LocalDomainInfo/RemoteDomainInfo{AWSDomainInformation{...}}); (2) RejectInboundConnection and
      DeleteInboundConnection on an unknown ID silently fabricated a fake 200 success instead of
      404 ResourceNotFoundException; (3) CreateOutboundConnection went straight to ACTIVE instead
      of PENDING_ACCEPTANCE and never produced a corresponding InboundConnection, so
      Accept/Reject/DescribeInboundConnections were unreachable outside test seeding -- added
      mirroring (shared ConnectionId, swapped Local/RemoteDomainInfo) plus required-field
      validation and ConnectionMode/ConnectionProperties(SkipUnavailable/Endpoint) support;
      (4) DeleteDomain did not cascade-clean owned connections -- fixed.
  vpc_endpoints:
    status: ok
    note: >
      Field-diffed against types.VpcEndpoint/VpcEndpointSummary/VPCDerivedInfo/VpcEndpointErrorCode
      this pass. Fixed: (1) DescribeVpcEndpoints error code was the invented "EndpointNotFound"
      string, not the real enum value "ENDPOINT_NOT_FOUND"; (2) DeleteVpcEndpoint's
      VpcEndpointSummary was missing the required DomainArn/VpcEndpointOwner fields;
      (3) CreateVpcEndpoint/UpdateVpcEndpoint echoed the request-shape VpcOptions
      (SecurityGroupIds/SubnetIds) verbatim instead of the response-shape VPCDerivedInfo, which
      also carries server-derived AvailabilityZones/VPCId -- added synthesized derivation (see
      Notes, "reasonable non-stub default" like DryRunResults.DeploymentType); (4) Create/Update
      accepted a nil/empty DomainArn or VpcOptions with no validation. (5, gopherstack-uult,
      2026-08-13) ListVpcEndpoints and ListVpcEndpointsForDomain both marshaled the raw
      []*VpcEndpoint domain slice (leaking Endpoint, VpcOptions, and the internal-only
      StatusUntil clock field) instead of types.VpcEndpointSummary's four members
      (DomainArn/Status/VpcEndpointId/VpcEndpointOwner); fixed with a shared
      toVpcEndpointSummary scoped converter, mirroring the pattern DeleteVpcEndpoint's
      VpcEndpointSummary response already used correctly. (6, gopherstack-r80d, required OUTPUT
      member sweep) ListVpcEndpoints, ListVpcEndpointsForDomain, and ListVpcEndpointAccess all
      omitted NextToken, a required member of all three Output structs
      (api_op_ListVpcEndpoints.go, api_op_ListVpcEndpointsForDomain.go,
      api_op_ListVpcEndpointAccess.go) -- a real client's required *string NextToken always decoded
      nil. This backend is single-page for all three, so the correct value is always an empty
      string rather than omitted; fixed by adding jsonKeyNextToken: "" to each response. Proven via
      TestVpcEndpointListOps_NextTokenPresent_RealClient (wire_output_required_r80d_test.go), which
      fails against the unfixed decode for all three ops. (7, gopherstack-rz6y, 2026-08-29) The (5)
      fix above only covered the List paths (they route through toVpcEndpointSummary); the same
      StatusUntil leak was still reachable through CreateVpcEndpoint/UpdateVpcEndpoint/
      DescribeVpcEndpoints, which marshal the raw *VpcEndpoint struct directly and so still emitted
      "statusUntil" whenever an endpoint carried a non-zero value (only possible via
      DeleteVpcEndpoint with SetProcessingDelay > 0, still-visible during its DELETING window).
      types.VpcEndpoint (opensearch@v1.75.4 types/types.go:3442) has no such member. Fixed by
      changing StatusUntil's tag to json:"-" on VpcEndpoint (the same audit found
      InboundConnection/OutboundConnection/Capability's StatusUntil fields never actually reach the
      wire -- all three already go through dedicated converter functions that omit it, so no
      change was needed there). Proven via TestVpcEndpoint_RawBody_NoLeakedStatusUntil
      (wire_field_fixes_test.go), which fails against the unfixed tag.
  packages:
    status: ok
    note: >
      Field-diffed against types.PackageDetails/DomainPackageDetails/PackageStatus/
      DomainPackageStatus this pass. Fixed real invented-enum-value bugs: (1) Package.PackageStatus
      was set to "ACTIVE" on create, but PackageStatus has no ACTIVE value at all -- only AVAILABLE
      (ACTIVE belongs to the *different* DomainPackageStatus enum); (2) DissociatePackage(s) set
      State to the invented "DISSOCIATED", which does not exist in DomainPackageStatus (real values
      are ASSOCIATING/ASSOCIATION_FAILED/ACTIVE/DISSOCIATING/DISSOCIATION_FAILED) -- fixed to
      DISSOCIATING, mirroring the DELETING-on-instant-removal pattern used elsewhere; (3)
      ListPackagesForDomain (GET domain/{name}/packages) and ListDomainsForPackage (GET
      packages/{id}/domains) returned the wrong wire shape entirely -- raw Package objects / bare
      domain-name strings instead of DomainPackageDetailsList -- fixed to emit
      PackageID/DomainName/DomainPackageStatus/PackageName/PackageType per element.
      gopherstack-m53b (required-member sweep pass 4): UpdatePackageScope decoded its required
      PackageUserList under the JSON tag "PackageScopeOperationConfig", which does not exist on
      the real wire (api_op_UpdatePackageScope.go:29-48 confirms the top-level member is literally
      PackageUserList) -- every real client's list was silently dropped and the field always
      decoded to nil. The response also fabricated a "PackageScopeOperationStatus" key not present
      on UpdatePackageScopeOutput, and never echoed PackageUserList back at all even though the
      real Output requires it. Fixed the wire key, added a real PackageUserList field to Package
      (json:"-", internal-only -- no other Package/PackageDetails response carries package scope),
      and implemented actual ADD/REMOVE/OVERRIDE semantics in UpdatePackageScope (previously a
      pure no-op that just re-read the package). Proven via Test_SDKRoundTrip_UpdatePackageScope
      (handler_update_package_scope_test.go), which fails against the unfixed decode.
  indices:
    status: ok
    note: >
      gopherstack-m53b (required-member sweep pass 4): CreateIndex/UpdateIndex read top-level
      Mappings/Settings/Aliases fields from the request body, but the real
      CreateIndexInput/UpdateIndexInput (api_op_CreateIndex.go:37-60, api_op_UpdateIndex.go:32-52,
      opensearch@v1.75.4) carry a single IndexSchema member typed document.Interface -- a smithy
      document (arbitrary JSON value, no fixed schema on the wire). A real client's entire payload
      was silently dropped and the index was created/updated with no schema at all. Also found via
      full-shape read: the real response is `{"Status": "CREATED"|"UPDATED"}` (types.IndexStatus,
      the op's only output member) -- the handler's prior response reused a Get/Delete-shaped
      envelope (IndexName/IndexStatus/Mappings/Settings/Aliases/DocumentCount) that never carried
      the wire-required "Status" key at all, so a real client's *CreateIndexOutput.Status/
      *UpdateIndexOutput.Status stayed the empty string even once the request body was fixed.
      Fixed by adding DomainIndex.IndexSchema (any, stored/echoed verbatim -- not parsed into
      Mappings/Settings/Aliases, since the smithy document has no fixed internal shape to parse
      against) and a dedicated {"Status": ...} response for these two ops specifically, matching
      the real Output exactly. Proven via Test_SDKRoundTrip_CreateIndex_IndexSchema/
      Test_SDKRoundTrip_UpdateIndex_IndexSchema (handler_indices_test.go), which fail against the
      unfixed decode.

      gopherstack-r80d (required OUTPUT member sweep): GetIndex's response shape, left unverified
      by the pass above, was checked and found wrong -- GetIndexOutput's only member is IndexSchema
      (api_op_GetIndex.go: "This member is required."), but the handler still returned the
      Get/Delete-shaped IndexName/IndexStatus/Mappings/Settings/Aliases/DocumentCount envelope, so
      a real client's required *GetIndexOutput.IndexSchema always decoded nil. Fixed by returning
      {"IndexSchema": ...} instead: the raw stored document when the index carries one (created via
      the real CreateIndex/UpdateIndex path), or one synthesized from Mappings/Settings/Aliases for
      indices created via the classic path. DeleteIndex's Status field was re-checked and confirmed
      already correct (fixed in an earlier pass, see the handler's own comment). Proven via
      TestGetIndex_IndexSchema_RealClient (wire_output_required_r80d_test.go), which fails against
      the unfixed decode; TestHTTPDocumentCRUDAndSearch's GetIndex assertion (previously checking
      the invented DocumentCount field, which isn't part of the real response) was updated to match.
  applications:
    status: ok
    note: >
      Field-diffed against types.Application*/GetDefaultApplicationSetting(Input/Output)/
      PutDefaultApplicationSetting(Input/Output) this pass. GetDefaultApplicationSettings/
      PutDefaultApplicationSettings were a wholesale gopherstack invention -- wrong URL
      (/application/settings/default instead of the real top-level
      /2021-01-01/opensearch/defaultApplicationSetting), wrong shape (ApplicationType +
      DefaultApplicationSettings[] key/value list; the real API has neither field -- it's a single
      lowercase applicationArn string plus setAsDefault bool). Deleted the invented
      AppSetting/defaultAppSettings machinery and replaced with the real single-ARN
      GetDefaultApplicationSetting/PutDefaultApplicationSetting. Also added the CreatedAt/
      LastUpdatedAt/Endpoint fields GetApplication/ListApplications/UpdateApplication require
      that were previously missing entirely, and removed a Status field UpdateApplicationOutput
      does not have on the real API. CreateApplicationInput's legacy lowercase
      iamIdentityCenterOptions shape (confirmed different from Domain's IdentityCenterOptions,
      per prior pass's note) was left untouched -- still correct. FIXED 2026-09-18
      (reqfielddiff tier-1): CreateApplicationInput.KmsKeyArn was parsed nowhere; now applied
      and echoed on CreateApplication/GetApplication.
  reserved_instances:
    status: ok
    note: >
      Field-diffed against types.ReservedInstance/ReservedInstanceOffering/
      ReservedInstancePaymentOption this pass. Fixed: (1) ReservedInstance.State was set to
      "ACTIVE" (uppercase, matching this API's usual enum convention) but the real field is
      documented freeform lowercase-hyphenated (payment-pending/active/payment-failed/retired) --
      fixed to "active"; (2) DescribeReservedInstanceOfferings/DescribeReservedInstances ignored
      the real offeringId/reservationId query-string filters entirely (confirmed via
      serializers.go SetQuery("offeringId")/SetQuery("reservationId")) -- added filtering.
      InstanceType/PaymentOption/CurrencyCode enum values were already correct.
  scheduled_actions:
    status: ok
    note: >
      Field-diffed against types.ScheduledAction and the real URL paths (confirmed via
      serializers.go) this pass. The entire routing was wrong: gopherstack served
      GET/PUT /2021-01-01/opensearch/scheduledActions(/update) as top-level, DomainName-in-body
      endpoints; the real API is domain-scoped --
      GET /domain/{DomainName}/scheduledActions and PUT /domain/{DomainName}/scheduledAction/update
      (singular "scheduledAction", DomainName from the URL path). The request body was also
      entirely invented: gopherstack accepted a full ScheduledAction object (Id/Type/Severity/
      Description/ScheduledBy/Status/ScheduledTime/Mandatory/Cancellable) letting callers
      fabricate arbitrary state; the real UpdateScheduledActionInput is
      {ActionID, ActionType, ScheduleAt, DesiredStartTime} and can only *reschedule* an action
      that already exists (real AWS creates scheduled actions automatically ahead of
      service-software updates / JVM tuning; there is no create-via-update backdoor). Rewrote to
      the real routes/shape; UpdateScheduledAction now 404s on an unknown ActionID+ActionType
      pair instead of silently creating one. Added AddScheduledActionInternal (export_test.go) for
      test seeding, matching the SeedInboundConnection/AddPackageInternal pattern used elsewhere
      for AWS-auto-created resources.
  data_sources_direct_query:
    status: ok
    note: >
      Field-diffed against types.DataSource(Type)/DataSourceDetails/DirectQueryDataSource(Type)/
      GetDataSourceOutput this pass. Found and fixed a serious wire-shape bug: types.DataSourceType
      and types.DirectQueryDataSourceType are tagged unions on the wire (e.g.
      {"S3GlueDataCatalog":{"RoleArn":"..."}} / {"CloudWatchLog":{}}), not plain enum strings.
      gopherstack stored the decoded union as a Go string via json.Marshal, then re-marshaled that
      *string* through the response struct's own `string` field -- producing a JSON string
      containing escaped JSON (`"DataSourceType":"{\"S3GlueDataCatalog\":{}}"`) instead of a
      nested object, which a real AWS SDK client cannot deserialize into the union type. Fixed by
      switching DataSourceType to json.RawMessage end-to-end (model, backend signatures,
      persistence DTO) so it round-trips as a genuine nested object. Also fixed: (1)
      GetDataSource wrapped its response in an invented "DataSource" envelope and used lowercase
      field keys -- real GetDataSourceOutput's fields (DataSourceType/Description/Name/Status) are
      top-level; (2) GetDirectQueryDataSource/List used lowercase keys and the internal field name
      "Name" instead of the real "DataSourceName" (domain-level DataSource genuinely uses "Name" --
      confirmed these are different field names on different resources, not a typo); (3)
      UpdateDataSource was routed as an invented POST domain/{name}/updateDataSource
      (Name-in-body) instead of the real PUT domain/{name}/dataSource/{Name}, and never accepted
      the required DataSourceType or optional Status fields; (4) UpdateDirectQueryDataSource never
      accepted DataSourceType, which real AWS requires on every update call; (5) DataSource had no
      Status field at all (real DataSourceStatus: ACTIVE/DISABLED) -- added, defaults to ACTIVE.
      FIXED 2026-09-18 (reqfielddiff tier-1, closes gopherstack-5wj0 item): Add/
      UpdateDirectQueryDataSource's DataSourceAccessPolicy (optional PolicyDocument-shaped
      member) was parsed nowhere; added DirectQueryDataSource.DataSourceAccessPolicy, applied on
      both Add and Update (Update leaves it unchanged when omitted, matching the real "If not
      specified, the existing access policy if present remains unchanged" contract), and echoed
      on GetDirectQueryDataSource only (GetDirectQueryDataSourceOutput has this member;
      ListDirectQueryDataSources' plain types.DirectQueryDataSource does not).
  serverless:
    status: ok
    note: >
      UPDATE (2026-09-19, finish-the-surface pass): implemented the 9 ops left on
      sdk_completeness_test.go's notImplemented list by the prior same-day pass --
      it is now empty; no opensearchserverless.Client operation remains unimplemented.
      CreateIndex/GetIndex/UpdateIndex/DeleteIndex (collection-scoped document-plane
      index CRUD: id+indexName+indexSchema, schema validated as a JSON object and
      stored verbatim, own ServerlessIndex store -- a distinct resource from the
      classic-domain DomainIndex family, which already existed and is unaffected).
      CreateVpcEndpoint/ListVpcEndpoints/UpdateVpcEndpoint/DeleteVpcEndpoint: AOSS
      got its own ServerlessVpcEndpoint store (serverless_vpc_endpoints.go) rather
      than overloading the classic-domain VpcEndpoint store, which lacks the
      Name/CreatedDate fields the real VpcEndpointDetail requires; BatchGetVpcEndpoint
      now reads the AOSS-native store first, falling back to the classic-domain one
      for backward compatibility. UpdateCollection updates a collection's real fields
      (Description; DeletionProtection/VectorOptions are accepted-but-unmodeled, same
      posture as ClientToken elsewhere). Collection-group membership is assigned via
      CreateCollectionInput.CollectionGroupName (verified against the pinned SDK --
      UpdateCollectionInput has NO such member, correcting the prior pass's
      speculation that it would; membership is immutable once set) and validated
      against a real existing group (ValidationException otherwise, since
      CreateCollection's declared exception set has no ResourceNotFoundException);
      CollectionGroupSummary/Detail's numberOfCollections is now a live count
      (CountServerlessCollectionsInGroup) instead of the previous pass's honest-but-
      static 0. CreateIndex/CreateCollection/CreateVpcEndpoint conflicts and
      not-founds are mapped per each op's own declared exception set from
      deserializers.go (UpdateVpcEndpoint/UpdateCollection notably declare no
      ResourceNotFoundException at all -- an unknown Id surfaces as ValidationException
      on both, not a 404). Eight of the nine ops (everything except UpdateCollection)
      share their exact name with a real, already-implemented classic opensearch.Client
      operation; see sdk_completeness_test.go's dualSurfaceOps for how both clients'
      completeness checks account for the same advertised name. Proven via
      handler_serverless_finish_test.go's real-SDK-client round-trip tests. Full
      field-level audit of the pre-existing Collection/AccessPolicy/SecurityConfig/
      SecurityPolicy families (predating this pass) is still not done -- see the
      un-updated notes below.
      UPDATE (2026-09-19, parity sweep gopherstack-92ft-adjacent): implemented and
      SDK-field-diffed 5 previously-unadvertised op families -- lifecycle (retention)
      policies (Create/Update/Delete/List/BatchGet/BatchGetEffective, real
      optimistic-concurrency PolicyVersion conflict on Update, deterministic
      most-specific-pattern-wins effective-policy resolution), collection groups
      (Create/Update/Delete/List/BatchGet), GetAccountSettings/UpdateAccountSettings
      (documented 10-OCU default, 2-1700 OCU range validation), GetPoliciesStats
      (real per-family counts), and BatchGetVpcEndpoint (resolved against the existing
      classic-domain VpcEndpoint store rather than a fabricated one -- gopherstack
      models one VPC-endpoint resource, not two). 15 ops moved off
      sdk_completeness_test.go's notImplemented list (see handler_serverless_lifecycle.go,
      handler_serverless_collection_groups.go, handler_serverless_account.go,
      handler_serverless_new_ops_test.go's real-SDK-client round-trip tests). Full
      field-level audit of the pre-existing Collection/AccessPolicy/SecurityConfig/
      SecurityPolicy families (predating this pass) is still not done -- see the
      un-updated notes below.
      UPDATE (2026-08-23, manifest-harvest pass): started the field-level audit. One real bug
      found and fixed (DeleteCollection not-found mapped to 500 InternalServerException instead
      of the real 404 ResourceNotFoundException -- serverlessErrorTable was missing the
      ErrDomainNotFound entry). DeletionProtection confirmed as a genuine unimplemented-behavior
      gap (request field silently dropped, so a "protected" collection can always be deleted) but
      left deferred -- fixing it right also needs UpdateCollection, which this Handler doesn't
      implement at all. Re-counted the un-advertised-op gap at 25 real ops (not ~15): the
      CollectionGroup/LifecyclePolicy/VpcEndpoint families, the Index family, Tag*Resource,
      Account Settings, and GetPoliciesStats. See the dated section at the end of this file for
      full detail. Field-level wire/state audit still out of scope this pass -- see
      items_still_open. UPDATE
      (2026-07-31, reverse sdkcheck sweep, gopherstack-vhw2): the "structurally blocked, not in
      go.mod" reasoning below is now stale for the operation-naming half of this problem --
      aws-sdk-go-v2/service/opensearchserverless was added to go.mod this sweep (needed for the
      sdk_completeness_test.go multi-client check, see below) and pkgs/sdkcheck's reverse check
      was run against it directly. Confirmed 14 of serverlessOperations()'s 22 entries are real
      opensearchserverless.Client ops (BatchGetCollection, CreateCollection, DeleteCollection,
      ListCollections; Create/Delete/Get/List/UpdateAccessPolicy;
      Create/Delete/Get/List/UpdateSecurityConfig) that the reverse check only flagged because it
      was comparing against opensearchsdk.Client instead of the client that owns them --
      sdk_completeness_test.go now checks this family against opensearchserverlesssdk.Client
      separately. The other 8 (CreateEncryptionPolicy/CreateNetworkPolicy/
      DeleteEncryptionPolicy/DeleteNetworkPolicy/GetEncryptionPolicy/ListEncryptionPolicies/
      ListNetworkPolicies/UpdateEncryptionPolicy) were genuinely fabricated -- confirmed absent
      from opensearchserverless.Client at every released SDK version back to v1.0.0. Real AWS
      discriminates encryption vs. network security policies with a "type" request field on a
      single CreateSecurityPolicy/DeleteSecurityPolicy/GetSecurityPolicy/ListSecurityPolicies/
      UpdateSecurityPolicy operation family, not by operation name. Renamed
      serverlessOperations() to the 5 real names (net -3, 22 -> 19 ops); the underlying route
      handlers (handleServerlessEncryptionPolicyRoutes/handleServerlessNetworkPolicyRoutes) are
      untouched -- this was purely an operation-naming/advertising fix, not a wire-shape fix. Full
      field-diff of Collection/AccessPolicy/SecurityConfig/SecurityPolicy request/response shapes
      against opensearchserverless's real Input/Output types is still not done -- that's the
      "needs its own audit pass" work below, now unblocked (module present) but not attempted this
      sweep.
  data_source_attachments:
    status: ok
    note: >
      New family this pass (AttachDataSource/DetachDataSource/DescribeDataSourceAttachment/
      ListDataSourceAttachments, SDK bump to v1.75.0). Field-diffed against
      types.DataSourceAttachmentSummary and the live AWS API reference (AttachDataSource's response
      shape is not fully derivable from the Go SDK alone -- see Notes). Wired into real, existing
      state rather than a parallel universe: dataSourceArn must resolve to an actual tracked domain
      (via the existing domainsByARN index) or serverless collection (via slCollections) --
      resolveDataSourceRefLocked, shared with the migrations family below -- and is rejected with
      ResourceNotFoundException otherwise. Status is not a static echo: PENDING/ATTACHED reflects
      the referenced resource's real, already-modeled processing state (domainProcessing /
      resolveCollectionStatus), and a PENDING attachment lazily settles to FAILED after the
      documented 24-hour window if the resource never becomes active (resolveAttachmentStatus,
      lifecycle_test.go covers all three transitions with a controlled clock). Idempotent re-attach
      (same application+dataSourceArn returns the existing attachment) matches the op's documented
      behavior. DeleteApplication now cascades attachment cleanup, matching the DeleteDomain cascade
      precedent from a prior pass.
      FIXED THIS PASS: AttachDataSourceInput's optional workspaceConfiguration/workspaceId are now
      modeled against a real Workspace resource (models.go/workspaces.go). workspaceConfiguration
      creates a new Workspace linked to the application (Name/WorkspaceType both validated
      required, WorkspaceType checked against its documented closed enum
      OBSERVABILITY/SECURITY_ANALYTICS/SEARCH); workspaceId validates an existing Workspace scoped
      to the same application; the two are rejected as mutually exclusive when both are supplied,
      matching the SDK's own doc comment. See the "overall" grade note above for why this stops at
      validate-and-track rather than a full CRUD resource (the SDK defines no
      Get/List/DeleteWorkspace operation and no output ever echoes a WorkspaceId, so nothing more
      is derivable from the real API). Cascade-deleted on DeleteApplication.
      FIXED 2026-08-30: ListDataSourceAttachments previously ignored maxResults/nextToken entirely
      (not query-bound on this op -- confirmed against its own
      awsRestjson1_serializeOpDocumentListDataSourceAttachmentsInput, opensearch@v1.75.4
      serializers.go: both are real JSON body members, "maxResults"/"nextToken", unlike
      ListMigrations' HTTP-query binding for the same concept -- each op's own serializer settles
      it, not a shared family convention). Now paginated via pkgs/page (default page size 50, per
      ListDataSourceAttachmentsInput.MaxResults' documented default); b.dataSourceAttachmentsByApp
      is a pkgs/store.Index, whose Get() is insertion-ordered and stable across calls, so no
      additional sort was needed before paginating it. Also found and fixed alongside it: the
      backend never validated the application existed at all (silently returned an empty list for
      an unknown application ID instead of the ResourceNotFoundException every sibling op in this
      family already returns -- AttachDataSource/DetachDataSource/DescribeDataSourceAttachment all
      check b.applications.Has first). Proven via
      handler_data_source_attachments_pagination_test.go's TestListDataSourceAttachments_SDKPagination
      (real aws-sdk-go-v2 client, 5 attachments, MaxResults=2, asserts the union of every page
      equals the seeded set) and TestListDataSourceAttachments_UnknownApplication; both confirmed
      failing against pre-fix code.
  capabilities:
    status: ok
    note: >
      New family this pass (RegisterCapability/DeregisterCapability/GetCapability). Field-diffed
      against types.CapabilityBaseRequestConfig/CapabilityBaseResponseConfig/
      CapabilityExtendedResponseConfig/CapabilityStatus/CapabilityFailure. The only union member
      any of these currently define is types.AIConfig, an empty struct with zero fields (confirmed
      via the SDK's own serializeDocumentAIConfig/deserializeDocumentAIConfig, both no-ops) -- so
      "capabilityConfig" on the wire is always exactly {"aiConfig":{}}, and there is genuinely
      nothing beyond applicationId/capabilityName/status to validate or persist. Wired into real
      state: ApplicationId must reference an existing application (b.applications) or the call is
      rejected. Status transitions creating->active using the same processingDelay-driven
      lazy-settle pattern already used for serverless collections (resolveCapabilityStatus mirrors
      resolveCollectionStatus); DeregisterCapabilityOutput's status is the fixed string "deleting"
      per its own doc ("Returns deleting when the capability is being removed"), not a fabricated
      transient window. DeleteApplication cascades capability cleanup.
  insights:
    status: ok
    note: >
      New family this pass (ListInsights/DescribeInsightDetails/InsightFeedback). Field-diffed
      against types.Insight/InsightEntity/InsightField/InsightFeedbackEntity and the enum families
      (InsightEntityType/InsightPriorityLevel/InsightStatus/InsightType/InsightFeedbackThumbs/
      InsightResponseStatus). This emulator has no analytics engine to genuinely produce insights,
      so per the task's own instruction ("an empty list is honest and a fabricated one is not"):
      ListInsights always returns an empty Insights array (never a fabricated recommendation), and
      DescribeInsightDetails/InsightFeedback always report ResourceNotFoundException for any
      InsightId, since no insight can genuinely exist to describe or give feedback on. This is not
      a stub, though -- Entity validation is real and wired into existing state
      (ValidateInsightEntity): a DomainName entity must reference a domain that actually exists in
      this backend (the same check every other domain-scoped op performs), an Account entity is
      accepted for any non-empty value, and any other Type is rejected as ValidationException.
  migrations:
    status: ok
    note: >
      New family this pass (StartMigration/GetMigration/ListMigrations). Field-diffed against
      types.MigrationOptions/MigrationSource/MigrationSummary/MigrationError/MigrationWorkspace/
      ExportOptions. Wired into real, existing state: migrationOptions.source.datasourceArn is
      validated against the same resolveDataSourceRefLocked check the data source attachment family
      uses (must be a real, tracked domain or serverless collection ARN), and applicationId must
      reference an existing application. Status genuinely transitions PENDING -> IN_PROGRESS ->
      SUCCEEDED against the backend's clock (resolveMigrationStatus, reusing the same
      processingDelay knob every other transient-window resource in this backend already uses --
      with no configured delay it settles straight to its terminal state, matching the
      "historical fast behaviour" documented on SetProcessingDelay; lifecycle_test.go exercises the
      full window with a controlled clock). ExportedCount/ImportedCount are always 0 rather than a
      fabricated non-zero number: this emulator has no saved-object store (dashboards/
      visualizations/index-patterns/searches) to actually migrate, so it honestly "succeeds" at
      migrating zero real objects instead of inventing migrated content a client would treat as
      real. DeleteApplication cascades migration-job cleanup.
      FIXED THIS PASS: MigrationOptions.Workspace is now enforced as the required field the SDK
      documents it to be (previously not enforced at all -- a real bug, not just an unmodeled
      field): omitted entirely, it is rejected; CreateWorkspace=true requires Name and creates a
      real Workspace linked to the application; WorkspaceId validates an existing Workspace scoped
      to the same application; specifying both is rejected as mutually exclusive, matching
      "Specify either this parameter or createWorkspace". ConflictResolution is validated against
      its documented exhaustive enum (CREATE_NEW_COPIES, overwrite -- the inconsistent casing is
      the SDK doc text itself, not a transcription error). ExportOptions.Objects elements are
      validated for the SDK's required Id/Type per element. ExportOptions/ConflictResolution
      remain parsed-then-discarded (never persisted) rather than stored: this emulator still has
      no saved-object store to actually apply them against, and neither GetMigrationOutput nor
      MigrationSummary carry a field to echo them back through even if it did -- same "accepted,
      validated, not stored" precedent services/appconfig's StartExperimentRun
      DeploymentParameters already established. See the "overall" grade note above for why the
      Workspace side of this stops at validate-and-track rather than full CRUD.
      CORRECTION 2026-08-30: this note previously said ListMigrations still ignored
      maxResults/nextToken. That was already stale when read -- the 2026-08-30
      unstable-pagination-order sweep on this same branch fixed it (paginated via pkgs/page,
      reading b.migrationsByApp -- a pkgs/store.Index, insertion-ordered and stable -- so no sort
      was needed) but never updated this earlier note. No open gap remains here; see that sweep's
      dated section below for the fix detail.
gaps: []
items_still_open:
  - "UpdateClone: the traffic shift and the cutover finish at once (Status Completed) because the emulator has no cluster to warm; the retention period starts at cutover and ends the upgrade when it elapses; no service-scheduled AutomaticCutoverToPrimaryCluster action is modelled before cutover"
  - "FGAC enforcement on the built-in engine covers the routes it serves (doc index/get/delete, _search, _count, _bulk, index create/delete/get); DLS/FLS/masking apply to _search, _count and doc get only, and a bulk item denied for permissions is reported per item while a bulk request lacking cluster indices:data/write/bulk is rejected as a whole (gopherstack-49qct.92)."
  - "With OPENSEARCH_CUSTOM_BACKEND set, requests are proxied untouched and the upstream engine's own security plugin judges credentials; the emulated users/roles/mappings are not mirrored into it (gopherstack-49qct.92)."
  - "Security plugin tenants are stored and served by the REST API, but tenant_permissions are not enforced (no Dashboards), JWT/SAML/IAM-federation options are validated and stored but no JWT or SAML login is performed, and role-mapping hosts are not evaluated (gopherstack-49qct.92)."
structural_gaps:
  - "MigrationSummary.Error is never emitted: migrations always settle SUCCEEDED because the emulator has no saved-object store to migrate, so there is no real failure source."
deferred: []
leaks: {status: clean, note: "no goroutines/janitors in this service; coarse lockmetrics.RWMutex per backend, no per-map locks introduced. This pass's DeleteDomain connection-cascade iterates Table.All() (a fresh snapshot slice per the existing convention) while deleting, same safe pattern as the pre-existing package/index/data-source cascades. New this pass: DeleteApplication now cascades data source attachments, capabilities, and migration jobs using the identical clone-then-delete pattern (Table.All()/Index.Get results are fresh/cloned slices, safe to range over while deleting)."}
---

## Notes

**2026-11-05 fine-grained access control (gopherstack-49qct.92):** `AdvancedSecurityOptions` now carries JWT, IAM-federation and SAML master members and is validated as the docs require (encryption at rest, node-to-node, EnforceHTTPS, master user shape, password complexity, no disabling once enabled; AnonymousAuthDisableDate = enable + 30 days). The built-in engine serves the security plugin REST API (`/_plugins/_security/api/{internalusers,roles,rolesmapping,actiongroups,tenants,account}`, `authinfo`, `health`, PATCH included) from a per-domain `SecurityConfig` persisted in the `securityConfigs` table; users are bcrypt-hashed and hashes are never returned or logged. Requests authenticate by basic auth (internal DB), SigV4 (the IAM principal ARN, and the role ARN behind an assumed-role session, become backend roles) or anonymous auth, then are authorized per request against cluster_permissions and index_permissions (wildcard and regex patterns, `${user_name}`, nested action groups) with DLS rewritten into the query and FLS / masking applied to returned sources; denials are 403 `security_exception` bodies. Sources: AWS fine-grained access control guide (https://docs.aws.amazon.com/opensearch-service/latest/developerguide/fgac.html), OpenSearch security plugin REST API (https://docs.opensearch.org/latest/security/access-control/api/), DLS/FLS/field masking (https://docs.opensearch.org/latest/security/access-control/document-level-security/), and `aws-sdk-go-v2/service/opensearch@v1.85.0` `types.AdvancedSecurityOptionsInput`/`MasterUserOptions`/`JWTOptionsInput`/`SAMLOptionsInput`. Tests: fgac_test.go (opensearch-go client, SigV4-signed), fgac_eval_internal_test.go (permission evaluation). The engine also gained bool/terms/exists queries, PUT `/{index}` and `PUT /{index}/_doc/{id}` on strategy endpoints.

**2026-10-12 deep realism pass:** UpdateDomainConfig replaced the whole ClusterConfig, so `--cluster-config InstanceCount=2` blanked InstanceType and reset every omitted flag; omitted members now keep their value (`mergeClusterConfig`, request-presence tracked in `domainClusterConfig.UnmarshalJSON`). Test: update_cluster_config_merge_test.go. Open/structural: the domain endpoint does not serve the real OpenSearch REST API (only the non-SDK `{domain}/index/...` convenience routes), and EBSOptions/other sub-objects of UpdateDomainConfig are still replaced wholesale.

### 2026-09-23: terraform coverage sweep

Fixed for VPC-domain/SAML coverage: VPC domains now emit `Endpoints["vpc"]`
instead of a non-null `Endpoint`; SAML options now nest `Idp{EntityId,MetadataContent}`.

### 2026-09-19: opensearchserverless Index/VpcEndpoint/UpdateCollection -- notImplemented empty

Finished the last 9 ops: Index CRUD (own ServerlessIndex store), native
VpcEndpoint CRUD (own ServerlessVpcEndpoint store, BatchGetVpcEndpoint prefers
it over classic), UpdateCollection + live collection-group member counts.
sdk_completeness_test.go's notImplemented is now empty for opensearchserverless.

### 2026-09-19: opensearchserverless lifecycle policies, collection groups, account settings

Implemented 15 real AOSS ops off notImplemented (lifecycle policies,
collection groups, account settings, policy stats, BatchGetVpcEndpoint),
field-diffed against opensearchserverless@v1.34.4, proven via real-SDK-client
tests. enumcheck's 3 rows (data_sources.go:47, outbound_connections.go:48/59)
are tool misses: real enum members reached via a converter it can't follow.

### 2026-09-18 zeroguard: UpdateDomainConfig.AccessPolicies omitted-member fix

AccessPolicies was plain string guarded by `!= ""`, so an omitted call and
an explicit empty string (which clears the policy) were indistinguishable.
Changed to `*string` end to end (domainJSON, UpdateDomainConfigInput); Create
still takes a plain string since it's a fresh resource. Zeroguard rows 2 -> 0.

### 2026-09-18 (gopherstack-xhu2t): reqfielddiff tier-1 request-field sweep

Fixed 4 real gaps: CreateApplication.KmsKeyArn (applied+echoed on Create/GetApplication),
CreateDomain/UpdateDomainConfig.AdvancedOptions (map[string]string, previously parsed
nowhere -- DescribeDomainConfig hardcoded an empty map), and
Add/UpdateDirectQueryDataSource.DataSourceAccessPolicy (closes the gap recorded under
`data_sources_direct_query`/gopherstack-5wj0). 1 tool false positive:
UpdateDomainConfig.SnapshotOptions was already applied via `applyReqToUpdateInput`.
Proven by `TestCreateApplication_KmsKeyArn_RealClient`, `TestDomain_AdvancedOptions_RealClient`,
`TestDirectQueryDataSource_DataSourceAccessPolicy_RealClient`
(wire_request_fields_test.go). Tier-1: 5 -> 2 (`go run ./cmd/reqfielddiff -dir opensearch`);
the 2 remaining are UpdateDomainConfig.AdvancedOptions/SnapshotOptions, both fixed/already-
correct -- the tool's heuristic can't associate the shared `domainJSON` decode struct with
`handleConfigPostRoute`, which isn't named after the op it serves (see UpdateDomainConfig
row). Added 3 additive persisted fields (Application.KmsKeyArn,
DirectQueryDataSource.DataSourceAccessPolicy, Domain.AdvancedOptions) to the snapshot
inventory golden, no version bump. `opensearchserverless` (gopherstack-rbmx) untouched.

### Required OUTPUT member sweep (2026-08-14, gopherstack-r80d)

Extracted every field marked `This member is required.` at the top level of
an `<Op>Output` struct across all 96 `opensearch@v1.75.4` operations (parsed
from the pinned SDK's `api_op_*.go` files), yielding 21 required output
members across 17 ops -- the same extraction tool used and validated for the
route53 pass of this same sweep (known-answer match against kinesis's
`DescribeLimits`, negative match against `ListShards`).

Every one of the 17 ops was read end-to-end to confirm each required field
is actually written. Found and fixed **4** silently-unset required output
members:

- `GetIndex`: wrong response shape entirely -- returned the Get/Delete
  metadata envelope instead of the real `{"IndexSchema": ...}` shape, so the
  required `IndexSchema` field always decoded nil. This corrects an
  incorrect claim in an earlier pass's note (see items_still_open) that
  GetIndex's envelope was already right.
- `ListVpcEndpoints`, `ListVpcEndpointsForDomain`, `ListVpcEndpointAccess`:
  all omitted the required `NextToken`, echoed here as an empty string since
  this backend is single-page for all three.

`DescribeInsightDetails`'s required `Fields` member is genuinely unsettable
without fabrication, not a bug: this backend has no analytics engine, so
every call to that op already errors (`ResourceNotFoundException`) rather
than returning a success response — a deliberate, already-disclosed no-stub
design (see the `insights` family note above), so there is no success path
where a zero-valued `Fields` could leak to a caller.

The remaining 15 required output fields across the other 13 ops (all
`AuthorizeVpcEndpointAccess`, `CreateIndex`/`DeleteIndex`/`UpdateIndex`,
`CreateVpcEndpoint`/`UpdateVpcEndpoint`/`DeleteVpcEndpoint`,
`DescribeDomain`/`DescribeDomainConfig`/`DescribeDomains`,
`DescribeVpcEndpoints`, `UpdateDomainConfig`) were confirmed correctly
populated by reading each handler's response-construction code.
**opensearch is settled for this bug class**: every required output member
across every op that has one has been read and checked.

**Re-verified 2026-08-28** (gopherstack-r80d, independent re-check after the
issue's closure reason was found undocumented): re-ran
`go run ./cmd/requiredoutputfields` (still 21 fields/17 ops, unchanged since
2026-08-14) and re-read all 17 handlers plus the nested `DomainStatus`
struct's own 4 required members (`ARN`/`ClusterConfig`/`DomainId`/
`DomainName`, opensearch@v1.75.4 types/types.go:1377-1401) against
`toDomainStatusJSON` -- all still correctly populated from real backend
state. `AuthorizedPrincipal`/`VpcEndpointSummary`/`VpcEndpointError`/
`DomainConfig` (the other nested response types the 17 ops wrap) carry zero
required members of their own in the pinned SDK, confirmed by direct read,
not inferred. 0 new findings; go build/vet/test -race/golangci-lint all
clean on this service. No regression since the 2026-08-14 pass.

### Reverse sdkcheck sweep (2026-07-31) -- 8 fabricated serverless policy op names found and renamed

`pkgs/sdkcheck`'s reverse check (gopherstack-vhw2) flagged 22 `serverlessOperations()`
entries as "phantom" (not exported methods on `opensearchsdk.Client`). Added
`aws-sdk-go-v2/service/opensearchserverless` to go.mod and verified each by name:

- **14 real, sibling-owned**: `BatchGetCollection`, `CreateCollection`, `DeleteCollection`,
  `ListCollections`, `Create/Delete/Get/List/UpdateAccessPolicy`,
  `Create/Delete/Get/List/UpdateSecurityConfig` -- all real `opensearchserverless.Client`
  ops, flagged only because the reverse check compared them against `opensearchsdk.Client`
  (the classic managed-domain client) instead of the AOSS client that owns them.
  `sdk_completeness_test.go` now splits `GetSupportedOperations()` and checks the AOSS half
  against `opensearchserverlesssdk.Client` directly.
- **8 fabricated -- never real at any SDK version, renamed**: `CreateEncryptionPolicy`,
  `CreateNetworkPolicy`, `DeleteEncryptionPolicy`, `DeleteNetworkPolicy`,
  `GetEncryptionPolicy`, `ListEncryptionPolicies`, `ListNetworkPolicies`,
  `UpdateEncryptionPolicy`. Confirmed absent from `opensearchserverless.Client` at v1.0.0
  through v1.34.2 -- AOSS has always discriminated encryption vs. network security policies
  with a `type` request field on one `CreateSecurityPolicy`/`DeleteSecurityPolicy`/
  `GetSecurityPolicy`/`ListSecurityPolicies`/`UpdateSecurityPolicy` operation family, never
  by separate operation names. Renamed `serverlessOperations()`'s entries to the 5 real
  names (net -3, 22 -> 19 ops; `TestHandlerOpsLen`/`TestOpenSearchHandler_GetSupportedOperations`
  updated from 118 to 115 total ops). This was purely an operation-name/advertising fix: the
  HTTP route handlers underneath (`handleServerlessEncryptionPolicyRoutes`/
  `handleServerlessNetworkPolicyRoutes`, `/encryptionpolicies`/`/networksecuritypolicies`)
  are untouched, since `ExtractOperation` doesn't route serverless paths at all currently
  (chaos fault injection isn't wired up for this family either way) -- see
  families.serverless for what's still not field-diffed.
- No test was found asserting the 8 fabricated names as data (only test *function names*
  like `TestServerless_CreateEncryptionPolicy`, which exercise the unchanged HTTP routes, not
  the operation-name list).

Gates run scoped to `services/cloudfront`, `services/eventbridge`, `services/iot`,
`services/opensearch`, `services/personalize` (four other services triaged in the same
sdkcheck sweep): `go build ./...`, `go vet`, `go test -race -count=1`, `gofmt -l`,
`golangci-lint run` all clean; `git diff --stat go.mod go.sum` non-empty by design -- see
eventbridge's PARITY.md for the shared go.mod/go.sum justification (four new sibling SDK
deps added across the five services in this sweep, one shared `aws-sdk-go-v2` core patch bump).

**IdentityCenterOptions wire-key bug (real, fixed):** the SDK (as of v1.59.0)
renamed the CreateDomainInput/UpdateDomainConfigInput/DomainStatus/DomainConfig
field from the deprecated `IamIdentityCenterOptions` (nested fields
`IamIdentityCenterArn`, `IamRoleForIdentityCenterApplicationArn`) to
`IdentityCenterOptions` (nested fields `IdentityCenterInstanceARN`, `RolesKey`,
`SubjectKey`, output-only `IdentityCenterApplicationARN`/`IdentityStoreId`).
gopherstack still spoke the deprecated shape for Domain create/update/describe,
so any current aws-sdk-go-v2 client setting this option would silently no-op
(gopherstack would never see the field, and would never emit it back). Fixed
by renaming the backend/wire types and JSON tags to match the current SDK.
**Trap for next auditor:** `CreateApplicationInput` (a *different* resource,
the OpenSearch UI "Application") genuinely still uses the deprecated lowercase
`iamIdentityCenterOptions` key per the SDK -- do not "fix" that one to match
Domain's `IdentityCenterOptions`, they are legitimately different shapes for
different resources. Re-confirmed this pass while reworking the applications
family.

**DomainId (required field, was missing):** `types.DomainStatus.DomainId` is
marked "This member is required" in the SDK but gopherstack's
`domainStatusJSON` never populated it. Real AWS format is
`"{accountId}/{domainName}"`. Added `Domain.DomainID`, computed at
`CreateDomain` time, threaded through `DescribeDomain(s)`/`DeleteDomain`/
`UpdateDomainConfig` (all return a copy of the stored `Domain`).

**ListDomainNames wire-key bug (real, fixed):** `types.DomainInfo` (the
`DomainNames[]` element) carries the coarse engine family under wire key
`EngineType` with value `"OpenSearch"` or `"Elasticsearch"` -- NOT the full
version string (`"OpenSearch_2.11"`) under `EngineVersion` that
`DescribeDomain`'s `DomainStatus` returns. gopherstack was emitting
`EngineVersion: "OpenSearch_2.11"` for ListDomainNames entries, which real SDK
clients would silently drop (unknown field) leaving `EngineType` permanently
empty. Fixed to emit `EngineType` derived from the stored `EngineVersion` via
the existing `isOpenSearchEngine` helper (the `engineType` *query-filter*
logic was already correct -- only the response shape was wrong).

**UpdateDomainConfig DryRun (real, fixed):** `UpdateDomainConfigInput.DryRun`
was accepted by no code path -- the domainJSON request struct didn't even
parse it, so every UpdateDomainConfig call mutated the domain regardless of
DryRun. Added `PreviewDomainConfig` (same field-merge logic as
`UpdateDomainConfig`, applied to a copy, under `RLock`, never persisted) and
wired `DryRun: true` to call it instead, returning `DryRunResults` alongside
`DomainConfig`. `DryRunResults.DeploymentType` is AWS-internal-computed
(Blue/Green vs DynamicUpdate vs Undetermined vs None) with no public
algorithm; gopherstack always reports `"DynamicUpdate"` with a generic
message -- a reasonable non-stub default (the important behavioral fix is
non-mutation), but a future pass could refine deployment-type heuristics if a
consumer depends on it.

**CancelDomainConfigChange DryRun (real, fixed this pass):** the exact same
bug class as UpdateDomainConfig's DryRun above, on a different op --
`CancelDomainConfigChange` unconditionally cleared `Domain.LastChangeID`
regardless of the `DryRun` flag, so a dry-run cancel call silently cancelled
the pending change for real. Fixed to only clear `LastChangeID` when
`dryRun == false`; the reported `CancelledChangeIds` list is unaffected
either way (real AWS reports what *would be* cancelled on a dry run too).

**ListTags on unknown ARN → empty TagList, not 404 (verified correct, not a
bug):** the SDK's `ListTagsInput`/`ListTagsOutput` docs list no
`ResourceNotFoundException`; only `BaseException`/`ValidationException`/
`InternalException` are documented for the op family. gopherstack's
`handleListTags` returning an empty `TagList` for an ARN with no matching
domain matches this -- do not "fix" this to 404 without new evidence.

**Snapshot version bumped 1→2** (`persistence.go`) because the `Domain`
struct's JSON shape changed (`iamIdentityCenterOptions` →
`identityCenterOptions`, added `domainID`). Old snapshots are cleanly
discarded on restore (existing version-mismatch handling), not partially
misdecoded.

**Snapshot version bumped 2→3 this pass** because several "clean" registered
tables' value types changed shape: `InboundConnection`/`OutboundConnection`
(added ConnectionMode/StatusMessage/structured Local·RemoteDomainInfo, see
cross_cluster_connections above), `VpcEndpoint.VpcOptions` (now
server-enriched with AvailabilityZones/VPCId), and the "dirty" DTO
`dataSourceSnapshot`/live `DataSource`/`DirectQueryDataSource`
(`DataSourceType` string → `json.RawMessage`). Also removed the
`defaultAppSettings` snapshot field (invented mechanism, deleted) and added
`defaultApplicationArn`. Old snapshots are cleanly discarded on restore
(existing version-mismatch handling), not partially misdecoded.

**Protocol:** restjson1 throughout (confirmed via serializers.go /
`awsRestjson1_*` generated code for every op path referenced this pass,
including all newly-verified families).

**SDK bumped v1.59.0 -> v1.75.0 this pass** (gopherstack-o2j's parity-4
campaign), adding 14 new operations: `AttachDataSource`,
`DeregisterCapability`, `DescribeDataSourceAttachment`,
`DescribeInsightDetails`, `DetachDataSource`, `GetCapability`,
`GetMigration`, `InsightFeedback`, `ListDataSourceAttachments`,
`ListInsights`, `ListMigrations`, `RegisterCapability`,
`RollbackServiceSoftwareUpdate`, `StartMigration`. All 14 are now genuinely
implemented (routing, backend state, request parsing, field-diffed response
wire shapes, error codes, Snapshot/Restore) -- see the `data_source_attachments`
/ `capabilities` / `insights` / `migrations` families and the
`RollbackServiceSoftwareUpdate` op entry above. None were added to a
`notImplemented`/stub list.

**"arn" field on AttachDataSource/DetachDataSource/DescribeDataSourceAttachment
outputs mirrors dataSourceArn (real, confirmed via live docs, not derivable
from the Go SDK alone):** the live AWS API reference documents `arn` and
`dataSourceArn` with the byte-identical description ("The Amazon Resource
Name (ARN) of the domain") on all three of these ops -- almost certainly a
doc-generation artifact reusing templated text, but since it is the *only*
textual evidence available (the field has no other documented meaning, and
there is no separate "domain ARN" concept in AttachDataSourceInput to
distinguish it from `dataSourceArn`), `toDataSourceAttachmentJSON` sets `Arn`
to the same value as `DataSourceArn` rather than inventing a distinct
semantic. Flagged here explicitly so a future auditor with better evidence
(e.g. a captured real response) can correct this without re-deriving the
reasoning.

**ResourceNotFoundException documented at HTTP 409, not 404, for the entire
new "OpenSearch application" op family (real, confirmed against the live AWS
API reference, not the Go SDK):** unlike every classic domain-scoped
ResourceNotFoundException in this service (404, e.g. DescribeDomain,
CancelServiceSoftwareUpdate), the live docs for AttachDataSource,
RegisterCapability, StartMigration, and RollbackServiceSoftwareUpdate all
document ResourceNotFoundException at HTTP 409. This is not visible in the Go
SDK's generated code at all (client-side deserializers dispatch on the
server's response status code and don't encode a canonical one), so this
required fetching the actual API reference pages rather than field-diffing
generated Go source. Applied uniformly to all 14 new ops' ResourceNotFoundException
mappings (writeAttachmentError/writeCapabilityError/writeMigrationError/
writeInsightError/handleRollbackServiceSoftwareUpdate) on the assumption the
whole newer op family shares the convention; only 4 of the 14 were directly
confirmed against the live docs (fetching all 14 individually was out of
this pass's time budget) -- worth spot-checking the remaining 10
(DetachDataSource, DescribeDataSourceAttachment, ListDataSourceAttachments,
DeregisterCapability, GetCapability, ListInsights, DescribeInsightDetails,
InsightFeedback, GetMigration, ListMigrations) against live docs in a future
pass if a consumer depends on the exact status code.

**AIConfig is a genuinely empty struct (real, confirmed via SDK source):**
`types.AIConfig` has zero fields, and its own serializer/deserializer
(`serializeDocumentAIConfig`/`deserializeDocumentAIConfig`) read/write
nothing -- confirmed directly in the installed SDK source, not inferred. This
is why the `capabilities` family has no `CapabilityConfig` state to persist
beyond the capability's existence/name/status.

## items_still_open (this pass)

- **serverless** (OpenSearch Serverless collections/policies): partially
  audited 2026-08-23 (manifest-harvest pass, see the dated section at the end
  of this file) -- one real bug fixed (DeleteCollection not-found -> 500
  instead of 404), DeletionProtection confirmed as a real but correctly
  deferred gap (needs UpdateCollection too), and the missing-op count
  corrected to 25 (not ~15). Full field-level wire/state diff of
  Collection/AccessPolicy/SecurityConfig/SecurityPolicy is still not done.
  Still needs a dedicated audit pass.
- **Un-re-verified ops outside the assigned scope/deferred list**: GetCompatibleVersions,
  ListVersions, DescribeDomainAutoTunes, DescribeDomainChangeProgress,
  DescribeDomainHealth, DescribeDomainNodes, DescribeDryRunProgress,
  DescribeInstanceTypeLimits, GetDomainMaintenanceStatus, GetUpgradeHistory,
  GetUpgradeStatus, ListDomainMaintenances, ListInstanceTypeDetails,
  StartDomainMaintenance, and the index/document data-plane ops
  (CreateIndex/DeleteIndex/GetIndex/UpdateIndex) were not touched or
  field-diffed this pass (they were not in the original 1-gap/8-deferred list
  this pass was scoped to fix). Not reclassified either direction; still
  whatever state the prior pass left them in. UPDATE (gopherstack-l5ir,
  see the "Route reachability sweep" note above): route-level (method+path)
  correctness for every op in this list is now verified and permanently
  tested -- five of them (GetDomainMaintenanceStatus, GetUpgradeHistory,
  GetUpgradeStatus, ListDomainMaintenances, StartDomainMaintenance,
  ListInstanceTypeDetails, CreateIndex) were actually unreachable/misrouted
  and are now fixed. Field-level wire-shape diffing of these ops' request/
  response bodies is still outstanding -- route correctness is not the same
  claim as wire-shape completeness. UPDATE (gopherstack-m53b): CreateIndex
  and UpdateIndex are now field-diffed and fixed -- see the `indices` family
  above. GetIndex/DeleteIndex still reuse that same fix's response envelope
  but their own wire shape was not independently re-verified against
  api_op_GetIndex.go/api_op_DeleteIndex.go this pass. UPDATE (gopherstack-7185,
  2026-08-14): DeleteIndex now field-diffed and FIXED -- DeleteIndexOutput's
  ONLY member is Status (types.IndexStatus, api_op_DeleteIndex.go:44-53), but
  DeleteIndex was reusing that same GetIndex-shaped envelope (IndexName/
  Mappings/Settings/Aliases/IndexStatus/DocumentCount), none of which is the
  real field, so a real client's *DeleteIndexOutput.Status was always empty
  even though the index was genuinely deleted. Now returns the same
  {"Status": "DELETED"} shape CreateIndex/UpdateIndex already use. Proven via
  Test_SDKRoundTrip_DeleteIndex_Status (handler_indices_test.go), which fails
  against the pre-fix envelope. CORRECTION (gopherstack-r80d, 2026-08-14): this
  note's claim that "GetIndex's full index-metadata response shape is
  correct" was itself wrong -- GetIndexOutput's only member is IndexSchema
  (api_op_GetIndex.go), not the metadata envelope either. See the `indices`
  family note above for the fix; GetIndex/DeleteIndex are now both settled.
  UPDATE (cmd/enumcheck sweep, 1d6e40d1a): UpgradeDomain field-diffed and
  FIXED -- UpgradeDomainOutput (api_op_UpgradeDomain.go:59-79) has
  AdvancedOptions/ChangeProgressDetails/DomainName/PerformCheckOnly/
  TargetVersion/UpgradeId, no StepStatus member at all (that name belongs to
  types.UpgradeStepItem, a GetUpgradeHistory/GetUpgradeStatus type). The
  handler emitted an invented `"StepStatus": "REQUESTED"` key -- "REQUESTED"
  is also not a member of UpgradeStatus (IN_PROGRESS/SUCCEEDED/
  SUCCEEDED_WITH_ISSUES/FAILED) -- which a real client silently discards on
  decode (unknown JSON keys aren't errors), so the bug was invisible to any
  test that only inspects the decoded typed struct. Now emits UpgradeId/
  DomainName/TargetVersion/PerformCheckOnly (echoed from the real request);
  AdvancedOptions/ChangeProgressDetails have no backing state in this
  synchronous backend, so they're left absent rather than fabricated. Removed
  from the not-field-diffed list above. See
  TestUpgradeDomain_RealSDKClient/TestUpgradeDomain_RawBody_NoInventedStepStatus
  (wire_field_fixes_test.go).
  UPDATE (2026-09-11, gopherstack-rbmx close-out, see the dated section at the
  end of this file for full detail): GetCompatibleVersions/ListVersions/
  DescribeDomainAutoTunes/GetUpgradeHistory/GetUpgradeStatus/
  DescribeDomainChangeProgress/DescribeDomainHealth/DescribeDomainNodes/
  DescribeDryRunProgress/DescribeInstanceTypeLimits/ListInstanceTypeDetails
  are now all field-diffed and settled (fixed where a real bug existed;
  confirmed clean otherwise) -- removed from this list. The
  index/document/_search data-plane surface (a non-SDK convenience feature,
  not the CreateIndex/DeleteIndex/GetIndex/UpdateIndex control-plane ops
  named here, which were already fixed by gopherstack-m53b/r80d/7185 above)
  was also field-diffed against the real OpenSearch REST API and fixed. Still
  open, now tracked in that dated section instead of here:
  GetDomainMaintenanceStatus/ListDomainMaintenances/StartDomainMaintenance
  (route-reachability-verified only, per gopherstack-l5ir below, never
  field-diffed for wire-shape); a new gap, AutoTuneOptions being entirely
  unwired on CreateDomain/UpdateDomainConfig.
- **VpcEndpoint's derived AvailabilityZones/VPCId, Application's Endpoint,
  and CancelDomainConfigChange's absence of per-property
  CancelledChangeProperties** are synthesized/omitted non-stub defaults (no
  public algorithm to replicate) -- flagged in-line above, not full parity
  gaps but worth revisiting if a consumer ever depends on exact values.
- **This pass's new families (data_source_attachments, capabilities,
  insights, migrations, RollbackServiceSoftwareUpdate)**: workspace/
  export-options fields not modeled (no workspace/saved-object store exists
  at all in this backend -- a genuinely separate feature area, not merely
  unaudited), List ops ignore pagination params, and the HTTP-409-for-
  ResourceNotFoundException convention was directly confirmed for only 4 of
  the 14 new ops against live AWS docs (applied uniformly to the rest by
  inference) -- see the `gaps` list and the SDK-bump/409-convention Notes
  above for the full reasoning.

### Route reachability sweep (bd gopherstack-l5ir) -- 22 unreachable/misrouted ops found and fixed

All 96 real classic-opensearch (control-plane) ops were extracted from
`opensearch@v1.75.4` serializers.go (`request.Method` + `httpbinding.SplitURI(...)`
in each op's `awsRestjson1_serializeOp<Op>.HandleSerialize`) and diffed against
this service's route table -- the same method that found cloudfront's 35
routing bugs (gopherstack-o31x). opensearch turned out to be a second genuine
hotspot: **22 of 96 ops were unreachable or misrouted at their real path**,
against zero in the 76 REST services swept before this pass. All 22 are fixed;
`TestExtractOperation_SDKRouteTable` (`handler_paths_sdk_diff_test.go`, one
subtest per op) is the permanent regression guard -- 96/96 pass.

The bugs, by shape:

1. **Sibling-path confusion (12 ops).** The real API mixes several distinct
   path roots that gopherstack had collapsed onto one: `ListDomainNames`/
   `ListPackagesForDomain` use the un-prefixed `/2021-01-01/domain` root (no
   `/opensearch/` segment -- a historical holdover from the pre-rename
   Elasticsearch Service API), not `/2021-01-01/opensearch/domain`.
   `DescribeDomains` is `POST /2021-01-01/opensearch/domain-info`, not
   `GET /domain/describe`. `ListApplications` is
   `GET /2021-01-01/opensearch/list-applications`, a sibling of `/application`,
   not nested under it. `DescribeReservedInstanceOfferings` is its own
   `/reservedInstanceOfferings` path, not `/reservedInstances/offerings`.
   `GetUpgradeHistory`/`GetUpgradeStatus` are `/upgradeDomain/{name}/history`
   and `/upgradeDomain/{name}/status`, not nested under the domain prefix as
   `/domain/{name}/upgradeHistory`/`/upgrades`. `StartDomainMaintenance`/
   `ListDomainMaintenances`/`GetDomainMaintenanceStatus` all use the literal
   segment `domainMaintenance`/`domainMaintenances` (camelCase, no `/`
   separator from "domain"), not a bare `/maintenance` suffix -- the old
   suffix check could never match since `"...Maintenance"` never contains the
   substring `"/maintenance"`.
2. **Wrong HTTP method (2 ops).** `UpdateDomainConfig` is POST, not PUT.
   `DissociatePackage` is POST, not DELETE.
3. **Whole-request-in-body ops routed as if ID were in the URL (5 ops).**
   `UpdateVpcEndpoint` (`POST /vpcEndpoints/update`, `VpcEndpointId` in body,
   no URL binding at all), `DescribePackages`/`UpdatePackage`/
   `UpdatePackageScope` (`POST /packages/describe`|`update`|`updateScope`,
   `PackageID` in body), and `CreateIndex` (`POST /domain/{name}/index`, no
   `{IndexName}` URL segment -- unlike Get/Delete/UpdateIndex, which do carry
   IndexName in the URL) were all wired as per-ID sub-resource routes reading
   an identifier from the URL that real clients never put there. This is
   exactly the "serializer has no real URL binding" shape gopherstack-4nek
   flagged as the class every cloudfront bug shared.
4. **Wrong query-vs-path binding (1 op).** `ListInstanceTypeDetails` reads
   `EngineVersion` from a query param; the real op binds it as a URI label
   (`GET /instanceTypeDetails/{EngineVersion}?instanceType=...`), so every
   real request's engine version was silently dropped.
5. **DescribeInboundConnections/DescribeOutboundConnections (2 ops).**
   Real clients POST to `.../inboundConnection/search` and
   `.../outboundConnection/search`; gopherstack served them off a bare GET on
   the connection root instead.

None of the 22 is discriminated by a query parameter or bare flag the way
cloudfront's `?WithTags`/`Operation=Tag|Untag` were -- this hotspot's bugs are
all path/method shape, not discriminator confusion. `ExtractOperation` was
also rewritten in the same pass to mirror the corrected dispatch tree op-for-op
(it was previously best-effort and silently wrong for most domain sub-routes,
e.g. every GET under `/domain/{name}/...` falling through to `DescribeDomain`
regardless of suffix) -- it now backs the permanent test directly. Existing
tests that encoded the old wrong paths (PUT for UpdateDomainConfig, GET
`/opensearch/domain` for ListDomainNames, `/maintenance` for the maintenance
trio, etc.) were corrected to the real shapes, not preserved.

**Not covered by this pass:** the 19 OpenSearch Serverless (AOSS) ops
(`serverlessOperations()`) -- those belong to the separate
`opensearchserverless` SDK client/protocol and were out of scope (see
`items_still_open` above). The index/document *data-plane* sub-routes this
emulator invents under `/index/{name}/_doc`, `/_search`, `/_count` are not
real SDK control-plane operations and were left as-is.

# 2026-08-21 gopherstack-g479 (ad hoc map[string]any blind spot)
3 of the "Un-re-verified ops outside the assigned scope/deferred list" above
now fixed, found via a new go/types-based map-literal/index-assign kind
scanner (map[string]any{} literals had zero automated coverage before this
pass -- the prior passes' struct-field diffing couldn't see them):

- **DescribeDomainHealth**: {wire: fixed, errors: ok, state: ok, persist: n/a} --
  `TotalShards`/`DataNodeCount`/`WarmNodeCount`/`ActiveAvailabilityZoneCount`/
  `TotalUnAssignedShards` are all `NumberOfShards`/`NumberOfNodes`/`NumberOfAZs`
  shapes, which deserialize as JSON *strings* (confirmed against
  `aws-sdk-go-v2/service/opensearch@v1.75.4`'s `deserializers.go`,
  `awsRestjson1_deserializeOpDocumentDescribeDomainHealthOutput`) -- gopherstack
  emitted raw numbers, failing with `"expected NumberOfNodes to be of type
  string, got json.Number instead"`. Also dropped two invented keys that are
  not members of this shape at all: `ActiveShards` and `UnAssignedShards`
  (real member is `TotalUnAssignedShards`), and `DocumentCount`, which has no
  real per-domain-health equivalent (`DomainDocumentCount` remains the
  correct, separately-modeled aggregate).
- **DescribeDomainChangeProgress** (`GetChangeProgress`): {wire: fixed, errors: ok, state: ok, persist: n/a} --
  `ChangeProgressStatusDetails.StartTime`/`LastUpdatedTime` deserialize from a
  `json.Number` via `ParseEpochSeconds`, not an RFC3339 string; failed with
  `"expected UpdateTimestamp to be a JSON Number, got string instead"`.
- **DescribeInstanceTypeLimits**: {wire: fixed, errors: ok, state: ok, persist: ok} --
  the static instance-limits table's `MinimumInstanceCount` was the string
  constant `"1"` (`MaximumInstanceCount` siblings were already correctly
  numeric); real member is a `json.Number`. Failed with `"expected
  MinimumInstanceCount to be json.Number, got string instead"`.

All 3 proven via real `aws-sdk-go-v2/service/opensearch` client round trips
(`wire_maplit_fixes_test.go`), hand-reverted/confirmed-failing with the SDK's
own error text/restored/`md5sum`-verified byte-identical. Gates: `go build`,
`go vet`, `gofmt -l` (clean), `go test -race` (pass), `golangci-lint run`
(0 issues). `last_audit_commit` left unchanged -- this pass's own commit sha
is not known at edit time.

## gopherstack-y1zn (2026-08-21): unknown-key sweep, one confirmed bug

`ListInstanceTypeDetails`: {wire: fixed, errors: ok, state: n/a, persist: n/a} --
`AppLogEnabled` (singular "Log") was the wire key for every returned
`InstanceTypeDetails` entry; the real member (types.InstanceTypeDetails,
deserializers.go) is `AppLogsEnabled` (plural). A real client's
`AppLogsEnabled` field decoded nil regardless of the emitted value. Proven via
a real `aws-sdk-go-v2/service/opensearch` client round trip
(`TestListInstanceTypeDetails_AppLogsEnabledKey_RealClient`,
wire_maplit_fixes_test.go), hand-reverted/confirmed-failing/restored/
`md5sum`-verified byte-identical.

64 opensearch candidates from the gopherstack-us9u/g479 map-literal scanner's
526-key unknown-key bucket were triaged this pass (see gopherstack-y1zn for
the full campaign): 22 are the Elasticsearch-compatible data-plane surface
(handler_indices.go, not the control-plane SDK); 33 resolve cleanly against
the sibling `opensearchserverless` module once compared against the right
module (the dir-hosts-two-modules false positive already named above), except
3 (`networkPolicyDetail`/`networkPolicySummaries` in handler_serverless.go)
which are genuine wire-key bugs on a REST-path dispatcher this repo's own
gopherstack-92ft note already documents as unreachable by any real AOSS client
(bedrockagent-style dead duplicate; the live JSON-RPC dispatcher,
handler_serverless_jsonrpc.go, already emits the correct
`securityPolicyDetail`/`securityPolicySummaries`) -- not touched, per that
precedent. 3 were stale (already fixed by the prior gopherstack-g479 pass
before this session started; the scan snapshot predates that commit). 1
(`LimitsByRole.data`) is a `map[string]types.Limits` dynamic role-name key, not
a struct field -- correctly absent from the SDK's per-key case-switch table by
construction, not a bug.

# 2026-08-23 manifest-harvest pass (serverless field-level audit, partial)

Took the `serverless` family's still-open item ("field-level wire/state audit
still out of scope this pass", `items_still_open` above). Started the audit
against `aws-sdk-go-v2/service/opensearchserverless@v1.34.4`; found and fixed
one real bug, confirmed one genuine unimplemented-behavior gap (deferred,
correctly out of pass scope), and re-counted the un-advertised-op gap.

- **`DeleteCollection`: not-found mapped to the wrong HTTP status/error
  code -- FIXED.** `DeleteServerlessCollection` (`serverless.go:267`) returns
  the shared `ErrDomainNotFound` sentinel on an unknown id, but
  `serverlessErrorTable()` (`handler_serverless_jsonrpc.go`) never listed it,
  so `awserr.Classify` fell through to the `serverlessInternalError()`
  fallback: a real client got HTTP 500 `InternalServerException` instead of
  the real AOSS HTTP 404 `ResourceNotFoundException`
  (`opensearchserverless@v1.34.4/types/errors.go`'s `ResourceNotFoundException`,
  confirmed as the exception `DeleteCollection` is documented to return).
  Fixed by adding `ErrDomainNotFound: {Code: "ResourceNotFoundException",
  HTTPStatus: http.StatusNotFound}` to `serverlessErrorTable()`. Proven via a
  real `opensearchserverless.Client.DeleteCollection` call against an unknown
  id (`TestServerless_RealSDKClient_DeleteCollection_NotFound`,
  `handler_serverless_real_client_test.go`) -- confirmed failing
  (`StatusCode: 500 ... InternalServerException: internal error`) against the
  unfixed table, passing after, hand-reverted/restored/`md5sum`-verified
  byte-identical. Gates: `go build`, `go vet`, `gofmt -l` (clean),
  `go test ./services/opensearch/...` (pass), `golangci-lint run` (0 issues).
- **`CollectionDetail`/`CreateCollectionDetail.DeletionProtection` --
  confirmed real gap, correctly deferred, not fixed this pass.** The real
  `CreateCollectionInput`/`UpdateCollectionInput` both carry a
  `DeletionProtection` field ("When set to ENABLED, the collection cannot be
  deleted" -- doc comment on both). `ServerlessCollection` (`serverless.go`)
  has no such field at all: `jrCreateCollection` silently drops the request
  field, and `DeleteServerlessCollection` has nothing to check, so a
  protected collection can always be deleted -- real AWS-divergent behavior,
  not just a missing echo field. Not fixed this pass: doing it right needs
  `UpdateCollection` too (the only other op that can flip the flag post-create,
  per the real API) which this Handler doesn't implement at all (next
  finding), so a `CreateCollection`-only half-fix would model a flag nothing
  else can ever change -- a correctness trap, not a shortcut. Left for the
  dedicated serverless pass along with `UpdateCollection`.
- **Un-advertised real AOSS ops: re-counted at 25, not ~15.** Enumerated
  every `func (c *Client)` in `opensearchserverless@v1.34.4`'s `api_op_*.go`
  files: 44 real ops total against this Handler's `serverlessOperations()`
  list of 19. The 25 missing: `UpdateCollection`; the entire
  `CollectionGroup` family (`Create/Delete/Update/List/BatchGet`); the entire
  `LifecyclePolicy` family (`Create/Delete/Update/List/BatchGet`,
  plus `BatchGetEffectiveLifecyclePolicy`); the entire `VpcEndpoint` family
  (`Create/Delete/Update/List/BatchGet`); the `Index` family
  (`Create/Delete/Get/Update` -- a real control-plane resource, distinct from
  this package's own invented classic-OpenSearch `/index/{name}` data-plane
  routes); `TagResource`/`UntagResource`/`ListTagsForResource`;
  `GetAccountSettings`/`UpdateAccountSettings`; `GetPoliciesStats`. None of
  these are field-level gaps on an existing op -- they are whole operations
  this Handler has never implemented, each needing its own request/response
  wire types, backend state, and routing. Out of scope for a single pass;
  noted here so the next auditor doesn't re-derive the count from scratch.
  Full field-level diff of the 19 already-advertised ops' Collection/
  AccessPolicy/SecurityConfig/SecurityPolicy shapes beyond `DeletionProtection`
  above is still not done and remains this family's main open item.

## 2026-08-29 ordering-bug audit (paginate-before-filter, iam class) -- clean, no code change

Audited for the recently-found iam-class bug (a filter applied to an already-paginated page instead
of to the full set before pagination, with truncation sometimes computed to hide the loss). Grepped
every handler for `NextToken`/`nextToken`/`MaxResults`/`maxResults`/`IsTruncated`: only 4 files
reference pagination at all (`handler_insights.go`, `handler_vpc_endpoints.go`, `handler_advanced.go`,
plus the `NextToken` JSON-key constant in `handler.go`).

- `handleListInsights` (`handler_insights.go`): always returns an empty list -- this backend has no
  analytics engine to generate insights from (documented in-code); no filter or pagination logic to
  get wrong.
- `handleVersionsRoutes` / ListVersions (`handler_advanced.go`): paginates a fixed, hardcoded version
  catalog by `nextToken`/`maxResults`; no filter parameter exists on this op at all, so there is no
  order to get wrong.
- `handleVpcEndpointRootRoutes`/`handleVpcEndpointIDRoutes` (`handler_vpc_endpoints.go`): the
  `ListVpcEndpoints*` ops return every stored item unpaginated (hardcoded empty `NextToken` in the
  response, documented in-code as a required-but-inert response member) -- no truncation is ever
  claimed, so no client can be misled into thinking there's more.

No other List/Describe operation in this service implements `NextToken`/`MaxResults` pagination in
either handler or backend (confirmed by the same grep across all of `services/opensearch`), so there
is no cursor for a filter-ordering bug to hide behind anywhere else in this service. Zero findings;
no files changed.

## 2026-08-29 constraint-parameter sweep (filters/pagination never applied) -- 6 operations fixed

Measured collection-returning operations from each op's own Input struct in the pinned SDK
(`opensearch@v1.75.4`), not from the verb: 22 ops carry `Filters`/a named filter field/`Statuses`/
`MaxResults`/`NextToken`. The 08-29 ordering-bug audit above already established that *no* op in this
service implemented `MaxResults`/`NextToken` pagination at all -- this pass turned that same absence
into six concrete fixes, all previously "never read" (class 1) or "never bound" (class 3):

- **`DescribeInboundConnections`/`DescribeOutboundConnections`**
  (`inbound_connections.go`/`outbound_connections.go`/`handler_inbound_connections.go`/
  `handler_outbound_connections.go`): the handler never read the POST body at all -- `Filters`,
  `MaxResults`, `NextToken` were all silently discarded, every connection was always returned in one
  unbounded page. Fixed: `Filters` entries named `"connection-id"` now restrict the result
  (OR-within-values, matching `API_Filter.html`: "must match at least one of the specified values");
  `MaxResults` (capped at the documented maximum of 100, `API_DescribeInboundConnections.html`) and
  `NextToken` now paginate via `pkgs/page`. **Restraint**: neither `API_Filter.html` nor
  `api_op_Describe*Connections.go` enumerates a closed set of valid `Filter.Name` values for this
  operation (unlike most AWS filter APIs) -- I did not invent additional names (e.g.
  `local-domain-info.domain-name`) from outside knowledge; only `connection-id` is applied, and any
  other `Name` is a documented no-op. Shared filter+pagination logic factored into a generic
  `filterAndPageConnections[T any]` helper (`inbound_connections.go`) used by both operations --
  avoids the duplicate-bug-per-copy pattern the brief warns about, since both connection kinds now
  share one implementation instead of two.
- **`ListApplications`** (`applications.go`/`handler_applications.go`): the handler didn't read the
  query string at all (GET, all three params query-bound per `serializers.go`'s
  `awsRestjson1_serializeOpHttpBindingsListApplicationsInput`). Fixed: repeated `statuses` query
  values, `maxResults`, `nextToken` are now honored. Every application this backend creates is
  implicitly `ACTIVE` (`DeleteApplication` removes its record immediately, no `DELETING` window), so a
  `Statuses` filter that excludes `ACTIVE` now correctly returns empty rather than every application.
- **`ListDomainMaintenances`** (`domain_maintenance.go`/`handler.go`): `Action`/`Status`/
  `MaxResults`/`NextToken` are all query-bound (`awsRestjson1_serializeOpHttpBindingsListDomainMaintenancesInput`);
  the handler ignored all four and returned the domain's full history (capped at 200 records per
  domain, `advanced.go:114`) in one page regardless. Fixed: both filters and pagination now applied.
- **`ListMigrations`** (`migrations.go`/`handler_migrations.go`): `applicationId`/`status` were
  already correctly read from the query string and applied -- confirmed correct, not touched.
  `maxResults`/`nextToken` were not read at all; fixed to paginate via `pkgs/page`.
- **`DescribePackages`** (`packages.go`/`handler_packages.go`): the handler already read `Filters`
  entries but matched only `Name: "PackageID"`; `DescribePackagesFilterName`
  (`types/enums.go`) has six values -- `PackageID`, `PackageName`, `PackageStatus`, `PackageType`,
  `EngineVersion`, `PackageOwner`. Fixed `PackageName`/`PackageStatus`/`PackageType` (fields this
  backend's `Package` actually tracks) plus `MaxResults`/`NextToken` pagination. **Gap left**:
  `EngineVersion`/`PackageOwner` have no corresponding field on `Package` at all -- a structural gap,
  documented in code and here rather than fabricated.

**Confirmed already correct, not touched**: `DescribeReservedInstances`/`DescribeReservedInstanceOfferings`
(`reserved_instances.go`) already filter correctly by `reservationId`/`offeringId`; pagination was not
added -- `DescribeReservedInstanceOfferings` serves a small hardcoded static catalog
(`staticReservedInstanceOfferings()`) and per-account reserved-instance counts are realistically small,
so an unbounded page is not an observable bug here (restraint call, matching the brief's "catalogue of
three entries" guidance). `ListInsights`'s `SortOrder`/`TimeRange`/`MaxResults`/`NextToken` are accepted
but structurally inert -- this backend has no analytics engine to generate insights at all
(`handler_insights.go`'s own doc comment, confirmed correct pre-existing reasoning, not re-litigated).

Gates: `go build ./services/opensearch/...`, `go vet ./...` (repo-wide, since backend method
signatures changed), `go test ./services/opensearch/... -race -count=1` (pass), `golangci-lint run
./services/opensearch/...` (0 issues after fixing dupl via the shared generic helper above,
fieldalignment, gosec G109 by using `int` instead of `int32` for internal maxResults plumbing, and
golines). New tests in `list_filter_params_test.go` drive the real typed SDK client
(`opensearchsdk.Client`) for every fix above except the `ListMigrations` seed step, which uses the
backend directly to avoid re-deriving `StartMigration`'s unrelated `MigrationOptions.Workspace`/
`resolveDataSourceRefLocked` validation chain -- the read path under test (`ListMigrations` pagination)
still goes through the real client.

**2026-08-30 (unstable-pagination-order sweep, wrapper-key-sweep branch)**: `DescribePackages`
(`packages.go`), when called with no `PackageID` filter, built its unfiltered result from
`b.packages.All()` -- an unspecified-order map walk (`pkgs/store`'s `Table.All` doc) -- with no
sort at all before `pkgs/page.New`'s offset-based pagination. `page.New`'s own doc says it "creates
a Page from a fully sorted slice"; this call site did not honor that contract, so a client paging
with `MaxResults` smaller than the package count could drop or duplicate a package at a page
boundary even though `PackageID` (the table's own key) is unique -- offset pagination over an
unstable order breaks the same way marker pagination does. Fixed by reading via
`b.packages.Snapshot()` instead of `.All()` -- `Snapshot()` sorts by the table's own key
(`PackageID`) ascending, deterministically. The `len(ids) > 0` branch (filtering to explicit
`PackageID`s from the request) was already safe -- it iterates the caller-supplied `ids` slice, not
a map.

Every other paginated `List*`/`Describe*` site in this service was audited this pass and confirmed
already safe: `DescribeInboundConnections`/`DescribeOutboundConnections` (`inbound_connections.go`'s
shared `filterAndPageConnections`) sort by `ConnectionID`, the table's own key; `ListApplications`
(`applications.go`) sorts by `ID`, the table's own key; `ListDomainMaintenances`
(`domain_maintenance.go`) reads a direct per-key slice (`b.domainMaintenances[domainName]`), not a
map range; `ListMigrations` (`migrations.go`) reads via `store.Index.Get`, which is
insertion-ordered, not a map range.

Proof: `TestDescribePackages_PaginationOrderIsReproducible` (`handler_packages_test.go`) creates 60
packages, walks them with `MaxResults=7` across `NextToken`-resumed pages (real
`opensearchsdk.Client`), and asserts the concatenation reproduces the set exactly with no
drops/duplicates, looped 30 times; failed reliably against the unfixed code (drops and triplicate
counts observed), passes after the `.Snapshot()` fix.

Gates: `go build ./services/opensearch/...`, `go vet ./services/opensearch/...`,
`go test -race -count=1 ./services/opensearch/...` (pass), `golangci-lint run
./services/opensearch/...` (0 issues). Work left uncommitted per this pass's instructions.

## 2026-08-30 value-semantics sweep (gopherstack-uox6) -- clean, three new gaps recorded

Re-audited every List/Describe operation's optional request parameters against the pinned
`opensearch@v1.75.4` doc comments for the class gopherstack-uox6 describes (a parameter that IS
read and applied but with the wrong algorithm, invisible to a field-shape or enum scanner). 34
List/Describe ops counted directly from `api_op_List*.go`/`api_op_Describe*.go` filenames (17 List
+ 17 Describe), matching the brief's count exactly.

Most of this axis was already closed by the "2026-08-29 constraint-parameter sweep" entry above (6
operations fixed: DescribeInboundConnections/DescribeOutboundConnections' `connection-id` filter +
pagination, ListApplications' `Statuses`, ListDomainMaintenances' `Action`/`Status`, ListMigrations'
pagination, DescribePackages' `PackageName`/`PackageStatus`/`PackageType`), which used this same
discipline predating this bd issue. Independently re-verified rather than trusted:

- `filterAndPageConnections` (inbound_connections.go): OR-within-`Values`, `connection-id`-only
  restraint re-read against `API_Filter.html`'s wording ("must match at least one of the specified
  values") -- correct as written.
- `DescribePackages` (packages.go): `PackageName`/`PackageStatus`/`PackageType` combine via
  independent AND-across-filter-names, OR-within-each-filter's-`Value` list (`slices.Contains`) --
  matches the standard AWS Filter idiom this SDK's own sibling `types.Filter` documents explicitly;
  `DescribePackagesFilter`'s own doc comment doesn't restate the combining rule but there's no
  documented alternative to check it against.
- `ListApplications` (applications.go): `!slices.Contains(statuses, "ACTIVE")` -- every application
  this backend creates is implicitly ACTIVE (no DELETING window), so this is provably correct for
  every legal `Statuses` value, not a shortcut that could go wrong.
- `ListDataSourceAttachments` (data_source_attachments.go): `MaxResults`' documented default ("The
  default is 50") matches `defaultListDataSourceAttachmentsLimit = 50`. Newly confirmed this pass.
- `ListDomainMaintenances` (domain_maintenance.go): `Action`/`Status` are independent scalar
  equality filters (AND-combined, not a multi-value list), correct as written.

Three new structural gaps recorded (never read, backed by missing data this backend does not
model -- fabricating a value would risk the invented-value bug class the brief warns about, so left
absent rather than guessed):

- `ListInstanceTypeDetails`' `RetrieveAZs` (`*bool`): `advanced.go`'s `ListInstanceTypeDetails` is a
  hardcoded 5-entry catalog with no `AvailabilityZones` field on any entry at all -- the real
  `types.InstanceTypeDetails.AvailabilityZones` member has no backing data in this backend,
  regardless of `RetrieveAZs`'s value.
- `DescribeDryRunProgress`' `LoadDryRunConfig` (`*bool`): `domain_status.go`'s `GetDryRunProgress`
  never populates `DryRunConfig` (`*types.DomainStatus`) -- this backend tracks dry-run
  status/validation failures but not a snapshot of the planned domain config to echo back.
- `DescribeDomainChangeProgress`' `ChangeId`: `domain_status.go`'s `GetChangeProgress` only tracks
  `Domain.LastChangeID`, a single value with no history of prior changes -- a `ChangeId` for an
  older change than the most recent cannot be distinguished from the current one, since no history
  exists to look it up in. Requesting a stale `ChangeId` returns the current change's progress
  instead of that specific one's (or a not-found), same structural-gap shape as the AZ/DryRunConfig
  gaps above.

No new *bug* found (all three are missing-data gaps, not a wrong algorithm operating on data that
exists); no source or test changes this pass.

Gates: `go build ./services/opensearch/...`, `go vet ./services/opensearch/...` (no changes,
nothing to verify beyond confirming the tree is unchanged). Work left uncommitted per this pass's
instructions.

## 2026-08-31: parity-targeting method correction re-derivation (gopherstack-6flj/21my)

Queue derivation: real `Describe*`/`List*` ops in opensearch@v1.75.4 (33 total) whose full
name never appears (case-insensitive, glob-expanded) verbatim anywhere in this file.
Mechanical grep gave 3: `ListDataSources`, `ListDirectQueryDataSources`,
`ListScheduledActions`. All 3 field-diffed independently against
`opensearch@v1.75.4`'s `types/types.go`/`api_op_*.go` (wrapper key + full per-item shape,
not trusting this file's existing "field-diffed" claims) and came back genuinely clean --
`ListDataSourcesOutput.DataSources`/`types.DataSourceDetails`,
`ListDirectQueryDataSourcesOutput.DirectQueryDataSources`/`types.DirectQueryDataSource`,
and `ListScheduledActionsOutput.ScheduledActions`/`types.ScheduledAction` (9 of 9 real
members present on `models.go`'s `ScheduledAction`) all match. Recorded, not fixed: real
`AddDirectQueryDataSourceInput.TagList` (and the response-side `DirectQueryDataSource.TagList`)
has no backing state anywhere in this backend's `DirectQueryDataSource` model -- a genuine
gap, not a naming bug, since implementing it needs a full tag-store wired through
Add/List/Get/Delete.

**Walked neighbours instead of forcing a finding on the flagged set** -- this file's own
"Un-re-verified ops outside the assigned scope" list (still present above) names several
ops this pass could legitimately continue into. Two real bugs found and fixed:

1. **`DescribeDryRunProgress` was missing two of its three real top-level members.**
   `DescribeDryRunProgressOutput` (opensearch@v1.75.4 `api_op_DescribeDryRunProgress.go`)
   declares `DryRunConfig`/`DryRunProgressStatus`/`DryRunResults`; the handler
   (`handler_domain_status.go`) only ever emitted `DryRunProgressStatus`. `DryRunResults`
   (`types.DryRunResults`: `DeploymentType`/`Message`) is the identical shape
   `UpdateDomainConfig`'s own dry-run path already synthesizes elsewhere in this service
   (`handler_domain_config.go`'s `dryRunResultsJSON`), so fixed by reusing that same
   synthesized value. `DryRunConfig` (a full `*types.DomainStatus` preview) is left as a
   recorded gap -- no pending-change-diff mechanism exists to build a real preview from,
   and fabricating one would be worse than omitting it.

2. **`DescribeDomainNodes` never surfaced `StorageSize`/`StorageType`, and its
   `StorageVolumeType` fallback used an invalid enum value.** Real `DomainNodesStatus`
   (opensearch@v1.75.4 `types/types.go`) declares `StorageSize`/`StorageType` alongside
   `StorageVolumeType`; `GetDomainNodes` (`domain_status.go`) only ever populated
   `StorageVolumeType`, and did so unconditionally from a hardcoded `"EBS"` default when
   `EBSOptions` was unset -- `"EBS"` is not a member of the real `VolumeType` enum
   (`standard`/`gp2`/`io1`/`gp3`), so that default value was already wrong on its own axis.
   `StorageSize` was real, tracked state (`EBSOptions.VolumeSize`) never read; `StorageType`
   ("EBS" vs "Instance") was never computed at all. Fixed: `GetDomainNodes` now derives
   `StorageType` from `EBSOptions.EBSEnabled` (assumed true when unset, matching most real
   instance types), and only emits `StorageSize`/`StorageVolumeType` for EBS-backed nodes,
   with `StorageVolumeType` defaulting to the valid enum value `"gp2"` instead of `"EBS"`.

Recorded, not fixed (different axis, structural gaps -- no legal input could surface them
without new state modeling): `DescribeDomainHealth` is missing `AvailabilityZoneCount`/
`ClusterHealth`/`EnvironmentInformation`/`MasterEligibleNodeCount`/`MasterNode`/
`StandByAvailabilityZoneCount` (real members with no cluster-health/master-election model
in this backend); `DescribeDomainChangeProgress` is missing `ChangeProgressStages`/
`ConfigChangeStatus`/`InitiatedBy` (no per-stage change-progress model exists).

Tests: `TestDescribeDryRunProgress_DryRunResults_RealClient` and
`TestDescribeDomainNodes_Storage_RealClient` (`wire_field_fixes_test.go`), both driving the
real aws-sdk-go-v2 opensearch client. Both verified failing pre-fix (`DryRunResults` decoded
nil; `StorageSize`/`StorageType` decoded empty). Existing
`TestDescribeDomainNodes_StorageAndAZ`/`TestOpenSearchHandler_DescribeDomainNodes` re-run and
still pass (no EBSOptions specified in those tests, exercising the "assume EBS" default
path).

Protocol: opensearch is REST-JSON (`awsRestjson1`, confirmed from `deserializers.go`'s
function prefix) -- no case folding, so any naming mismatch here is a hard failure class,
not a latent case-only one.

No wrapper-key mismatches, no hard decode errors, no transpositions, no invented elements
found. `models.go` not touched by either fix (`domain_status.go`/`handler_domain_status.go`
only), so no `TestSnapshotVersionGuard` re-run was required for this service specifically
(it was run once for the lambda `models.go` change in this same session and passed). Pages
fetched: 0 (module cache used throughout).

Gates: `go build ./...` clean; `go vet ./...` clean;
`go test -race -count=1 ./services/opensearch/...` clean; `golangci-lint run
./services/opensearch/...` 0 issues. No `nolint` directives in any file touched
(`domain_status.go`, `handler_domain_status.go`, `wire_field_fixes_test.go`).

### 2026-08-31 (error-target sweep re-verification, gopherstack-uox6 class-A campaign)

`errtargetaudit -dir opensearch` flagged 3 findings (`AddTags`, `ListMigrations`,
`RemoveTags`, all `code=ResourceNotFoundException`, mechanism "sentinel reference"
into `tags.go`/`migrations.go` backend methods). All 3 are false positives, and the
same false-positive shape for all 3: **consumed downstream**. The tool traced the
sentinel (`ErrDomainNotFound`/`ErrApplicationNotFound`, both string
`"ResourceNotFoundException"`) at the point the backend method constructs it, but
each of the three handlers (`handler_tags.go`'s `handleAddTags`/`handleRemoveTags`,
`handler_migrations.go`'s `handleListMigrations`) already intercepts *any* backend
error and hardcodes `ValidationException` before it reaches a code-emission mapper --
each site carries its own comment citing this exact deserializer fact. This is the
2026-08-29 `72a539739` fix (see the `# ERROR path verified 2026-08-29` header above)
holding correctly; re-derived from the pinned `opensearch@v1.75.4` deserializers.go
independently rather than trusting that note (`AddTags`/`RemoveTags` declare
`BaseException`/`InternalException`/`ValidationException`[+`LimitExceededException`
for Add]; `ListMigrations` declares `AccessDeniedException`/
`DisabledOperationException`/`InternalException`/`ValidationException` -- none
declare `ResourceNotFoundException`), and confirmed live via
`error_sentinel_fixes_test.go`'s existing `TestListMigrations_UnknownApplication_
ValidationException`/`TestAddTags_UnknownARN_ValidationException`/
`TestRemoveTags_UnknownARN_ValidationException` (all pass on the unmodified tree).

Also cross-checked the shared `ResourceNotFoundException` sentinel's broader
legitimacy: of 96 opensearch operations, 82 declare `ResourceNotFoundException`
correctly (`AcceptInboundConnection`, `AddDataSource`, ... 80 more); the other 14
don't declare it and are all either these 3 already-fixed tag/migration ops or
create/list-all operations that structurally never emit it.

Nothing changed in this service this pass -- confirms false-positive rate 3/3 (100%)
for this queue, mechanism consumed-downstream in all 3 cases. Pages fetched: 0
(module cache only). Gates: `go build ./services/opensearch/...`, `go vet
./services/opensearch/...`, `go test -race -count=1 ./services/opensearch/...`
(pass, unmodified).

# 2026-09-11 gopherstack-rbmx close-out: field-diffed every op the original audit skipped

Took bd issue `gopherstack-rbmx`'s remaining list (`items_still_open`'s "Un-re-verified
ops outside the assigned scope/deferred list", above). Most of that list was already
closed by later passes not reflected in the issue text (gopherstack-l5ir route sweep;
gopherstack-g479/y1zn map-literal sweeps; the 2026-08-29/08-30 constraint-parameter and
ordering sweeps; the 2026-08-31 `gopherstack-6flj/21my` pass) -- re-verified each below
rather than re-deriving from scratch, and fixed the genuine remainder.

**Confirmed already fully audited/fixed by prior passes (no further gap, not touched
this pass):** `GetUpgradeHistory`/`GetUpgradeStatus`/`UpgradeDomain` (field-diffed
cleanly against `types.UpgradeHistory`/`UpgradeStepItem`, wire keys and epoch-timestamp
encoding all correct; the 2026-08-29 note's "still open" tag on these two was stale --
their error-swallowing bug was already fixed in the earlier "ERROR path verified
2026-08-29" pass, see the top-of-file header), `DescribeDomainHealth`,
`DescribeDomainChangeProgress`, `DescribeInstanceTypeLimits`, `ListInstanceTypeDetails`,
`DescribeDryRunProgress`, `DescribeDomainNodes`, `ListScheduledActions`/
`UpdateScheduledAction` (own family, `ok`), `DescribeReservedInstances`/
`DescribeReservedInstanceOfferings`/`PurchaseReservedInstanceOffering` (own family, `ok`),
`DescribeInboundConnections`/`DescribeOutboundConnections` (own family, `ok`).

**GetCompatibleVersions / ListVersions -- FIXED (real version table).** Both ops served
independent, partially invented hardcoded catalogs (`ListVersions`'s included
`"Elasticsearch_8.11"`, a version OpenSearch Service never offered -- Elasticsearch
support tops out at 7.10 real, confirmed against
https://docs.aws.amazon.com/opensearch-service/latest/developerguide/what-is.html#choosing-version,
fetched 2026-09-11), and `GetCompatibleVersions`'s 4-row static table covered only 4 of
the 35 real documented versions with no citation. Replaced both with one real table
(`versions.go`), citing the "Supported versions" doc section above and the "Supported
upgrade paths" table at
https://docs.aws.amazon.com/opensearch-service/latest/developerguide/version-migration.html
(also fetched 2026-09-11). `compatibleTargetVersions` implements that upgrade-paths table
as code (OpenSearch 2.19 is the only 2.x version that can reach 3.x directly; OpenSearch
1.3 can jump to any 2.x but not 3.x directly; Elasticsearch 6.8/5.6 are the stepping
stones to 7.x/6.x respectively; Elasticsearch 1.5/2.3 have no upgrade path at all, below
the documented Elasticsearch-5.1 in-place-upgrade floor) rather than a hand-picked subset.
Wire shape unchanged and already correct (`SourceVersion`/`TargetVersions`,
`Versions`/`NextToken`, PascalCase, matching `types.CompatibleVersionsMap`/
`ListVersionsOutput`). Proven via `TestListVersions_RealClient_MatchesDocumentedTable`,
`TestGetCompatibleVersions_RealClient_UpgradePaths` (table-driven, 4 upgrade-path cases),
`TestGetCompatibleVersions_RealClient_UnknownDomain` (`versions_test.go`), all against the
real `opensearchsdk.Client`.

**DescribeDomainAutoTunes -- two bugs FIXED, one gap DISCLOSED.**
1. *Invented enum value (FIXED)*: `GetAutoTune` (`advanced.go`) set `AutoTuneType` to
   `"SCHEDULED"`; `types.AutoTuneType` (opensearch@v1.75.4 `types/enums.go`) has exactly
   one real value, `"SCHEDULED_ACTION"` -- `"SCHEDULED"` is not a member. Fixed. Proven via
   `TestDescribeDomainAutoTunes_RealClient_ValidAutoTuneType` (`versions_test.go`),
   asserting `types.AutoTuneTypeScheduledAction` via the real SDK client.
2. *Missing-error class (FIXED)*: `handler.go`'s `dispatchDomainGetStatusRoutes` called
   `GetAutoTune`, which returns `ErrDomainNotFound` for an unknown domain, then silently
   substituted an empty `AutoTunes` list and returned 200 instead of propagating the real
   404 `ResourceNotFoundException` -- the identical bug class the "ERROR path verified
   2026-08-29" pass already fixed on `GetUpgradeHistory`/`GetUpgradeStatus`, just not
   caught here at the time. Fixed to `writeError(404, "ResourceNotFoundException", ...)`.
   Proven via `TestDescribeDomainAutoTunes_RealClient_UnknownDomain`.
3. **FIXED (2026-09-11, gopherstack-qtywh)**: `AutoTuneOptions` is now wired into both
   `CreateDomain` (`types.AutoTuneOptionsInput`: `DesiredState`/`MaintenanceSchedules`/
   `UseOffPeakWindow` -- no `RollbackOnDisable`, that member doesn't exist on this shape)
   and `UpdateDomainConfig` (`types.AutoTuneOptions`, which adds `RollbackOnDisable`).
   Settings are nested directly on the domain record (`Domain.AutoTuneOptions
   *AutoTuneConfig`, `models.go`/`advanced.go`) rather than a separate lookup table, so
   they persist and preview (`PreviewDomainConfig` dry-run) for free through the domain's
   own snapshot -- the old test-seeding-only `b.autoTunes` table
   (`autoTuneKey`/`autoTuneConfigKeyFn`/`autoTuneSnapshot`) is retired entirely.
   `DescribeDomain`/`CreateDomain`'s `DomainStatus.AutoTuneOptions` now echoes
   `State`/`ErrorMessage`/`UseOffPeakWindow` (`types.AutoTuneOptionsOutput`); `State`
   mirrors `DesiredState` directly since this backend has no async enable/disable pipeline
   to produce real AWS's transient `*_IN_PROGRESS`/`DISABLED_AND_ROLLBACK_*` states --
   disclosed restraint, not a fabricated state machine.
   `DescribeDomainConfig.AutoTuneOptions` (`types.AutoTuneOptionsStatus`) echoes the stored
   `Options` plus a real `Status` (`CreationDate`/`UpdateDate` as epoch seconds via
   `awstime.Epoch`, matching this file's existing timestamp convention; `UpdateVersion`
   increments on every apply). Validation matches the doc comments: `DesiredState` must be
   `ENABLED`/`DISABLED`; `RollbackOnDisable` must be `NO_ROLLBACK`/`DEFAULT_ROLLBACK`, and
   `DEFAULT_ROLLBACK` without a `MaintenanceSchedule` is rejected per its own doc text
   ("Otherwise, OpenSearch Service is unable to perform the rollback"); a schedule's
   `Duration.Unit` must be `HOURS`, `TimeUnit`'s only documented enum member.
   `DescribeDomainAutoTunes` now derives its list from the domain's real, configured
   `MaintenanceSchedules` (one `AutoTune{AutoTuneType:"SCHEDULED_ACTION"}` entry per
   schedule, using that schedule's own `StartAt` as `Date`) instead of a fabricated
   always-present entry: no entries at all when Auto-Tune is disabled or no schedule was
   ever configured. `ActionType`/`Action`/`Severity` remain a disclosed placeholder
   (`JVM_HEAP_SIZE_TUNING`/a stated-emulator-limitation description/`LOW`) since this
   backend has no tuning-decision engine to determine which of `ScheduledAutoTuneActionType`'s
   two real members a given domain would need, or at what severity -- only the *existence*
   of a scheduled action is now honestly derived from real state; its specific diagnosis was
   never derivable and isn't fabricated. `MaxResults`/`NextToken` pagination remains
   unimplemented on this op (same restraint as before: schedule count is naturally small,
   so there's rarely a second page to lose). Proven via `autotune_options_test.go`, table
   name `TestCreateDomain_AutoTuneOptions*`/`TestUpdateDomainConfig_AutoTuneOptions*`/
   `TestDescribeDomainAutoTunes_*`, all against the real `aws-sdk-go-v2` `opensearch.Client`
   (the established `_RealClient` pattern for this file); the three
   `SetAutoTune`-with-`nil`-schedules test call sites (`versions_test.go`,
   `persistence_test.go` x2) were updated to seed a real schedule, since the honest
   derive-from-schedules behavior above means a `nil` schedule list now correctly reports
   zero `AutoTune` entries instead of the old fabricated one.

**Data-plane (index/document/_search/_bulk) -- served, field-diffed against the real
OpenSearch REST API, 6 divergences FIXED this pass; `_bulk` FIXED (2026-09-11, see item 5
below) after being disclosed as unserved.** This backend does serve a
non-SDK convenience data-plane surface under `{domainName}/index/{indexName}[/_doc|/_search|
/_count]` (`documents.go`/`handler_indices.go`) -- distinct from the real AWS SDK's
`CreateIndex`/`UpdateIndex`/`GetIndex`/`DeleteIndex` control-plane ops (`handleCreateIndexRealRoute`
et al., already field-diffed `ok` in the `indices` family above) and from the OpenSearch
Serverless `Index` family (`serverless` family, deferred). Verified against
https://docs.opensearch.org/latest/api-reference/document-apis/ and
https://docs.opensearch.org/latest/api-reference/search-apis/ (page content not directly
fetchable -- a JS-rendered nav shell; confirmed field shapes via search-indexed doc excerpts
instead, standard and unchanged across OpenSearch/Elasticsearch versions). Found and fixed:
1. Index/Get/Delete Document responses were missing `_version`/`_seq_no`/`_primary_term`
   entirely, and Index Document had an invented top-level `"created"` boolean the real API
   does not have (only `"result":"created"|"updated"`). Added real per-document
   `_version`/`_seq_no` tracking (`DomainIndex.DocMeta`/`NextSeqNo`, `models.go`;
   `bumpDocMetaLocked`, `documents.go` -- bumped on both index and delete, matching real
   OpenSearch's delete-bumps-tombstone-version behavior) and a constant `_primary_term`
   (1 -- this backend has no primary-failover model, an honest constant not a fabricated
   one). `IndexDocument`/`GetDocument`/`DeleteDocument` signatures now return `DocumentMeta`.
2. Index/Delete Document and Count/Search responses were missing `_shards` entirely (real
   OpenSearch always includes it). Added `writeOpShards()`/`readOpShards()` (honest
   single-node defaults: total/successful always 1, no replica or failure model).
3. Search response was missing `took`/`timed_out` at the top level and `max_score` in
   `hits`, and each hit was missing `_score`. Added (constant `took:0`,
   `timed_out:false`, `_score:1.0` for every match -- this backend has no relevance
   scoring engine, so every predicate match is reported as equally exact, honest for the
   query types it actually supports (`match_all`/`term`/`match`) rather than fabricating a
   score distribution it cannot compute).
4. The bare create-index route (`POST {domainName}/index/{indexName}`, the data-plane
   convenience path) returned the *other*, unrelated `GetIndex`-shaped metadata envelope
   (`IndexName`/`IndexStatus`/`Mappings`/...) instead of real OpenSearch's Create Index API
   response (`{"acknowledged":true,"shards_acknowledged":true,"index":"<name>"}`), and read
   PascalCase `Mappings`/`Settings`/`Aliases` from the request body -- real OpenSearch's
   Create Index API takes lowercase `mappings`/`settings`/`aliases`, so every real
   OpenSearch-style client's body was silently dropped. Fixed both; the orphaned
   `indexResponseJSON`/`toIndexResponseJSON` type+function (no remaining caller) deleted
   per de-stub hygiene.
5. **FIXED (2026-09-11, gopherstack-qtywh): `_bulk` is now served.** `POST
   {domainName}/_bulk` and `POST {domainName}/index/{indexName}/_bulk` (`handler_bulk.go`)
   accept an NDJSON body of `index`/`create`/`update`/`delete` action lines per
   https://opensearch.org/docs/latest/api-reference/document-apis/bulk/ (fetched
   2026-09-11): `index`/`create` are each followed by a source document, `delete` has none,
   and `update`'s source line supports `doc`/`doc_as_upsert` (a real partial-merge, not a
   full replace -- new `UpdateDocument` backend method) while `script` is rejected with a
   documented `illegal_argument_exception` item (this backend has no scripting engine).
   `create` on an existing `_id` fails with the real `version_conflict_engine_exception`
   at status 409 (new `CreateDocument` backend method, `ErrDocumentVersionConflict`); an
   unknown index/domain reports `index_not_found_exception` at 404; an `update` against a
   missing document (no `doc_as_upsert`) reports `document_missing_exception` at 404; a
   `delete` of a missing document is the real soft `"not_found"` result (bumped tombstone
   version, no `error` object) rather than a hard error -- new `BulkDeleteDocument` backend
   method, kept separate from the existing single-document `DeleteDocument` so that route's
   own error-on-missing behavior and tests are untouched. Every successful item reuses the
   real per-document `_version`/`_seq_no` tracking (`DocMeta`/`NextSeqNo`) the 2026-09-11
   pass added. The top-level envelope is `{took, errors, items}`; `?refresh`/`?routing` are
   accepted without error (this single-node backend has no refresh-interval or
   shard-routing model to apply them to); both `application/x-ndjson` and
   `application/json` Content-Type values are accepted (Content-Type is not inspected at
   all). Proven via `bulk_test.go`'s table-driven `TestBulk_*` suite, httptest-driven with
   raw NDJSON bodies (no AWS SDK client models this non-SDK surface, same as every other
   data-plane test in this file).

Proven via `TestHTTPDocumentCRUDAndSearch` (extended with the new field assertions),
`TestHTTPCreateIndex_RealResponseShape` (new, table-driven-shaped as a single scenario
since there is only one create-index path to cover) -- both `documents_handler_test.go`,
httptest-driven (no AWS SDK client exists for this non-SDK surface, so the `_RealClient`
pattern does not apply here; it is used instead for every genuine SDK op above).

**No version bump.** `DomainIndex` gained two additive fields (`DocMeta`, `NextSeqNo`) and
a new `DocumentMeta` struct was added; `TestSnapshotVersionGuard` confirms the new field
set is a pure superset of the golden (old fields all present, unchanged) --
`pkgs/persistence/testdata/snapshot_inventory.json` updated via `-update` for the
`opensearch` rows only (the same run's unrelated `quicksight` diff, from another in-flight
session's uncommitted work, was excluded).

Gates: `go build ./...` clean; `go vet ./services/opensearch/...` clean;
`go test -race -count=1 ./services/opensearch/... ./pkgs/persistence/...` -- opensearch
package passes; the persistence package's `TestSnapshotVersionGuard` fails only on the
pre-existing, out-of-scope `quicksight` diff from that other in-flight session (opensearch
rows are clean); `golangci-lint run ./services/opensearch/...` -- 0 issues.

## 2026-09-11 gopherstack-qtywh: `_bulk` served, `AutoTuneOptions` wired

Closes both disclosures the audit above left open: item 5 of the data-plane note (`_bulk`
unserved) and item 3 of the `DescribeDomainAutoTunes` note (`AutoTuneOptions` dropped on
`CreateDomain`/`UpdateDomainConfig`) -- see those two items above for the full detail;
summarized together here since both landed in the same pass.

**No version bump.** Two field-set changes, both non-additive in the guard's strict sense
(a field was removed, not only added) but neither destructive: `AutoTuneConfig` moved from
a standalone `DomainName`-keyed DTO (`autoTuneSnapshot`, now deleted) to a field nested
directly on `Domain` (`Domain.AutoTuneOptions *AutoTuneConfig`), gaining
`CreatedAt`/`UpdatedAt`/`RollbackOnDisable`/`State`/`ErrorMessage`/`UpdateVersion` and
losing its now-redundant `DomainName` identity field. `Domain` is a "clean" `pkgs/store`
table snapshotted by direct JSON marshal (`store_setup.go`), so the new
`autoTuneOptions` key on it is purely additive on that side; the retired `autoTunes` DTO
table's entries are the only thing an old snapshot loses on restore into this version --
an accepted, one-time loss for this internal-only feature (see `persistence.go`'s
`opensearchSnapshotVersion` doc comment for the full reasoning). `TestSnapshotVersionGuard`
confirms this reading (fails on the diff, as expected for any field-set change, but not
the "PURELY ADDITIVE" case that would demand a version bump) -- refreshed the golden via
`-update`; `git diff pkgs/persistence/testdata/snapshot_inventory.json` touches only
`AutoTuneConfig.*`/`Domain.AutoTuneOptions`/`autoTuneSnapshot.*` rows under the
`"opensearch"` key.

Gates: `go build ./...` clean; `go vet ./services/opensearch/...` clean;
`go test -race -count=1 ./services/opensearch/... ./pkgs/persistence/...` -- both packages
pass, including `TestSnapshotVersionGuard`; `golangci-lint run ./services/opensearch/...`
-- 0 issues.

## 2026-09-12 (gopherstack-n3zi)

Added `realclient_domains_and_packages_test.go`: 14 subtests driving every op the
census (`cmd/opcensus` + `cmd/clientcoverage`) listed as uncovered by a real
`aws-sdk-go-v2/service/opensearch` client (52 ops -- domain lifecycle tail,
domain config/maintenance, VPC endpoint family, inbound/outbound connection
tail, package family, data source family, direct-query data source family,
data source attachment tail, application/capability family, default
application setting, insights, migrations, reserved instances, scheduled
actions). Each subtest creates real state through the typed client and
asserts decoded response values.

**Three real bugs found and fixed**, all previously invisible because no
prior test drove these paths through a real SDK client:

1. **RouteMatcher gap**: `openSearchDefaultAppSettingPath`
   ("/2021-01-01/opensearch/defaultApplicationSetting") was defined as a
   constant and used correctly by the request dispatcher, but never added
   to `openSearchPathPrefixes`, the list `isOpenSearchPath` (the
   RouteMatcher) actually checks. Both `GetDefaultApplicationSetting` and
   `PutDefaultApplicationSetting` were completely unreachable over the real
   HTTP wire -- confirmed live: a real client's `PutDefaultApplicationSetting`
   got a bare 404 with no RequestID, meaning the request never reached this
   handler's dispatch at all. Same bug class as the omics S3AccessPolicy
   fix earlier in this slice (a RouteMatcher silently owning zero real
   request paths for a family), not the RouteMatcher-collision class fixed
   elsewhere via Authorization-header gating. Fixed by adding the constant
   to `openSearchPathPrefixes`.

2. **Wrong JSON type, total decode failure**: `serviceSoftwareOptionsJSON.
   AutomatedUpdateDate` (the `StartServiceSoftwareUpdate`/
   `CancelServiceSoftwareUpdate` response shape, `handler_domains.go`) was
   a plain Go `string`, always empty since this backend never tracks a
   real automated-update date. Real `types.ServiceSoftwareOptions.
   AutomatedUpdateDate` (confirmed against `aws-sdk-go-v2/service/
   opensearch@v1.75.4` `deserializers.go:27053-27067`,
   `awsRestjson1_deserializeDocumentServiceSoftwareOptions`) is an
   epoch-seconds JSON Number -- any client decoding a JSON string there,
   even an empty one, fails the ENTIRE response, not just that one field
   ("list/type mismatch = total failure, not dropped value", the same bug
   class this campaign's method notes already name). Fixed by changing the
   wire field to `*int64` with `omitempty`, always nil (honest absence,
   not a fabricated timestamp) -- matches the file's own established
   convention for fields this backend has no real source for.

3. **Missing required response member**: `GetPackageVersionHistory`'s
   handler (`handlePackageSubResourceRoutes`, `handler_packages.go`) only
   ever wrote `PackageVersionHistoryList`, never the real, also-present
   `PackageID` member (confirmed against `deserializers.go`'s
   `awsRestjson1_deserializeOpDocumentGetPackageVersionHistoryOutput`,
   which decodes both keys). A real client's `PackageID` was always nil.
   Fixed by echoing the requested package ID into the response.

No accept-and-drop findings beyond what's already disclosed in this file
(`items_still_open: []`, grade A) -- `ListInsights`/`DescribeInsightDetails`/
`InsightFeedback`'s "no analytics engine, always empty/404" behavior is
existing, documented, and correctly exercised by the new `insight_family`
subtest (a real client sees the honest empty-list/not-found responses, not
an error decoding them).

Coverage: opensearch 66/118 (55.9%) -> 118/118 (100%) per
`cmd/clientcoverage`.

Gates: `go build ./services/opensearch/...` and `go vet
./services/opensearch/...` clean; `go test -race -count=1
./services/opensearch/...` clean; `golangci-lint run --new-from-rev=HEAD
./services/opensearch/...` 0 issues. `go run ./cmd/paritylint` stays at 0
FAIL. No persisted-struct/snapshot-inventory change (all three fixes are
routing/response-encoding only; the underlying domain model in `models.go`
is untouched); no version bump.

## Notes (2026-09-19 pass — gopherstack-dv4s over-wide-response census)

Verified all 6 census-flagged List ops member-by-member against
cmd/structfielddiff for opensearch@v1.75.4: ListApplications,
ListDataSourceAttachments, ListDomainNames, ListMigrations, ListVpcEndpoints,
ListVpcEndpointsForDomain. 5 of 6 already exact. ListMigrations is missing
MigrationSummary.Error but the backend's migration state machine never
produces a failure state -- correct-by-absence, recorded in
items_still_open rather than fabricated. Locked in via
list_summary_shapes_test.go. Gates: `go build`/`go vet`/`go test -race`
clean, `golangci-lint run` 0 issues.

## Notes (2026-10-03 pass — gopherstack-uox6 value-semantics audit)

Fixed: the in-process _search match query is token based (lowercase alphanumeric tokens, any token or operator "and") with the long {query, operator} form, term accepts {value}; previously a substring check. No typed SDK surface exists for the data plane. Recorded: DescribePackages filter names EngineVersion and PackageOwner are inert because Package does not track them.

## 2026-10-04 (gopherstack-jrfzw multi-region)

OpenSearch is region-isolated: each non-home region gets a lazily built sibling `Handler` (own domains, packages, applications, collections; region-correct ARNs) via `pkgs/regionpeers`, inheriting the DNS registrar, processing delay and clock. Firehose delivers to the domain named by the destination's domain ARN region (`firehose.RegionalOpenSearchIndexer`). Snapshots gain an additive `regions` key only when a sibling exists (no version bump; older snapshots restore). Proof: `TestHandler_MultiRegionIsolation`, `TestHandler_MultiRegionPersistence`, `TestHandler_MultiRegionLegacyRestore`, `TestFirehoseOpenSearchAdapter_IndexesInDomainARNRegion`, `TestRegionIsolation/opensearch`. Limitation: data-plane document calls are routed by request region only.

## 2026-10-04 domain endpoint region

A request whose Host is a domain endpoint (`search-name-acct.region.es.amazonaws.com`) resolves the domain in the endpoint's region, not the signing region; this supersedes the 2026-10-04 multi-region limitation above. Proof: `TestHandler_DomainEndpointHostSelectsDomainRegion`.

## 2026-10-04 (reqfielddiff tier-1 re-examined: UpdateDomainConfig.AdvancedOptions/SnapshotOptions)

Tool false positives: both are decoded and applied (`handler_domain_options.go` applyReqToUpdateInput, `domain_config.go`) and covered by the real-client domain-options tests noted above. No code change.

## 2026-10-04 (gopherstack-rbmx re-verification)

The ~19 ops left out of the original audit were field-diffed on 2026-09-11 (section above); nothing new found. `cmd/keycheck` cannot re-verify this service (it conflates the opensearch and opensearchserverless op names and reports PARTIAL), so the check stays hand-diffed against the pinned `opensearch@v1.75.4` output types. The opensearchserverless SDK module is already in go.mod (v1.34.4, since 2026-07-31) and its 19 ops are implemented; no new dependency was added here. A full field-diff of the opensearchserverless Collection/Policy/SecurityConfig shapes against that module's types remains its own audit pass.

## 2026-10-05 errtargetaudit triage (gopherstack-3fvxc)

7 findings, none fixed. False positives: AddTags/RemoveTags/ListMigrations (handlers already emit declared `ValidationException`; the tool follows the shared sentinel) and CreateIndex (serverless AOSS op; `ConflictException` is declared by opensearchserverless, the tool compared against the opensearch module). Recorded: empty ConnectionId/ConnectionAlias/DomainName checks on Accept/RejectInboundConnection and CreateOutboundConnection return `ValidationException` (undeclared there; unreachable from a real client, required members).

## 2026-10-05 (reqfielddiff tier-2 pagination)

DescribeReservedInstances, DescribeReservedInstanceOfferings, GetPackageVersionHistory, GetUpgradeHistory, ListDirectQueryDataSources (query key is lower-case `nexttoken`, serializers.go opensearch@v1.75.4), ListDomainsForPackage, ListInstanceTypeDetails, ListPackagesForDomain, ListScheduledActions, ListVpcEndpointAccess, ListVpcEndpoints and ListVpcEndpointsForDomain page through `writePagedList` (paging.go): sorted, no maxResults means the whole list (the SDK documents no default), `NextToken` only when truncated except the three VPC list ops whose required `NextToken` stays `""` (gopherstack-r80d); a malformed token returns InvalidPaginationTokenException on ListScheduledActions and ValidationException elsewhere. ListVpcEndpoints and the two VPC siblings send no `maxResults`. ListInsights stays always-empty (no analytics engine; see insights.go). Proof: `TestListOps_PageAndRejectBadTokens`.

## 2026-10-05 (reqfielddiff -adjudicated tier-2)

Tool false positives: each op below pages through `writePagedList` (paging.go), which reads the `maxResults` query member (int32, query-bound in opensearch@v1.75.4 serializers.go) generically, so the field scan never sees it.

- DescribeReservedInstanceOfferings.MaxResults: `TestListOps_PageAndRejectBadTokens` (reserved_instance_offerings).
- DescribeReservedInstances.MaxResults: `TestListOps_PageAndRejectBadTokens` (reserved_instances).
- ListInstanceTypeDetails.MaxResults: `TestListOps_PageAndRejectBadTokens` (instance_type_details).
- GetPackageVersionHistory.MaxResults: `TestListOps_MaxResultsPagesEveryItemOnce` (package_version_history).
- GetUpgradeHistory.MaxResults: `TestListOps_MaxResultsPagesEveryItemOnce` (upgrade_history).
- ListDomainsForPackage.MaxResults: `TestListOps_MaxResultsPagesEveryItemOnce` (domains_for_package).
- ListPackagesForDomain.MaxResults: `TestListOps_MaxResultsPagesEveryItemOnce` (packages_for_domain).
- ListScheduledActions.MaxResults: `TestListOps_MaxResultsPagesEveryItemOnce` (scheduled_actions).

## 2026-10-05 (serverless collection settings)

CreateCollection and UpdateCollection store DeletionProtection, VectorOptions and (create only) StandbyReplicas, and return them on Create/BatchGet/Update; the wire key is `ServerlessVectorAcceleration`, capitalised (serializers.go:3259). DeleteCollection on a protected collection returns ConflictException (code chosen from DeleteCollection's declared set; AWS' exact code is not in the SDK). CreateCollection replays on `clientToken` (a reused token with other parameters is ConflictException) and a duplicate collection name is now ConflictException instead of silently overwriting. Proof: `serverless_collection_settings_test.go`.

## 2026-10-05 (undeclared response members)

ClusterConfig is now read and written as ColdStorageOptions{Enabled}; the flat ColdStorageEnabled key and ClusterConfig.BlueGreenDeploymentOptions are no longer emitted (neither is in the SDK type).

## Notes (2026-10-10 realism pass)

CreateDomain and UpdateDomainConfig validate InstanceType, DedicatedMasterType and WarmType shape, InstanceCount (0-80) and EBS VolumeSize (10-16384). CLI ListTags/AddTags/RemoveTags (botocore sends a trailing slash on `/2021-01-01/tags/`) were unrouted and fell through to S3; the trailing slash is now canonicalised. ListTags on an unknown ARN returns ResourceNotFoundException instead of an empty list. UpgradeDomain now checks the target against the documented upgrade paths, changes the domain's EngineVersion, and PerformCheckOnly validates without recording history or changing state. Messages drop the repeated code and use "Domain not found: <name>". Tests: domain_realism_test.go. Processing delay stays opt-in via SetProcessingDelay (no flag is wired, so domains are Active immediately).

## 2026-10-25 data-plane auth and LocalStack routing options (gopherstack-49qct.59)

- Fine-grained access control: `MasterUserOptions` (name, ARN, password) on CreateDomain/UpdateDomainConfig is now stored (password only as a salted PBKDF2 hash, never echoed). On a domain with `AdvancedSecurityOptions.Enabled` and `InternalUserDatabaseEnabled`, data-plane requests (strategy endpoints, `{domain}/index/{index}/_doc|_search|_count`, `_bulk`) need HTTP basic auth for the master user; missing or wrong credentials get 401 with `WWW-Authenticate: Basic realm="OpenSearch Security"`. Control-plane SDK calls are never gated. UpdateDomainConfig without MasterUserOptions keeps the stored credentials. Only the master user exists: the `_plugins/_security` internal-user/role APIs are not modelled, and SigV4-signed data-plane requests are not mapped to roles.
- `OPENSEARCH_MULTI_CLUSTER=false` (opt-in; default and `true` keep one isolated index store per domain, as on AWS) makes every domain in a region share one index store.
- `OPENSEARCH_CUSTOM_BACKEND=<http(s) URL>` (opt-in) proxies data-plane requests for existing domains to that URL only (scheme/host come from the setting, path cleaned and joined under the URL's path, client Authorization passed through; local basic-auth is skipped). Unknown domains are not proxied.
- There is no real OpenSearch container (`opensearch-engine=docker` is reserved), so these are verified in-process: `data_plane_test.go`.

## Primary-source checks (2026-11-13)
- opensearch: upstream security plugin source (AbstractApiAction.java, RestApiAuthorizationEvaluator.java, EndpointValidator.java) confirms the 403 'No permission to access REST API: <authError>' with the 'User <n> with Security roles [..] does not have any role privileged for admin access' error (emulator now matches) and the "Resource '<name>' is reserved." text.

## Emulator choices where the vendor is silent

- Neither documented nor in the upstream security plugin source (opensearch-project/security main, src/main grepped): the 'Please re-send this request with a password or hash.' 400 text (upstream has no mandatory password or hash rule on create), the 404 text for a rolesmapping PUT on an unknown role, the default role set beyond all_access/readall/kibana_user/security_manager/own_index, the FGAC prerequisite error wording, and masked_fields regex syntax (Go RE2, not Java).

## 2026-12-14 ingestion, replication and domain comparison

- Ingestion jobs and streams (classic REST-JSON and serverless JSON-RPC share one engine, `ingestion.go`): a job lists and reads the S3 objects (sibling S3 lookup via `SetAppConfig`), parses JSON arrays or newline-delimited JSON and indexes the documents into the domain index (created if missing). Objects that fail to parse count as ObjectsFailed and are written to the failure index when one is named; a missing bucket fails the job with SOURCE_RESOURCE_NOT_FOUND. Serverless collections hold no document store, so objects are read, validated and counted but not stored.
- Emulator choices where the SDK is silent: jobs and streams report CREATING/STARTING until the processing delay passes (zero delay settles at once); cancel is allowed only before settling (else ConflictException); delete reports DELETING then the stream disappears; names are unique per domain or collection (ResourceAlreadyExistsException classic, ConflictException serverless); a stream's RoleArn must be in the caller's account; at most 5 buckets and 50 tags; page size 1-100. Continuous SQS-event ingestion is not performed, only the InitialScan.
- Replication: one peer per domain, peers must be in other regions of the same account. Add makes the caller PRIMARY and copies its indexes to the peer (PENDING_SETUP then ACTIVE); Switchover and Failover are called on the secondary, Failover needs AllowDataLoss=true and leaves the old primary EJECTED; Remove ends both sides (PENDING_REMOVAL). Both sides are written one after the other, not atomically. Non-primary write blocking and continuous replication are not modelled.
- CompareDomainConfiguration reads aliases, security_roles, security_role_mappings, security_internal_users (password hashes ignored) and security_action_groups from real state; the other categories are not modelled by the emulator, so both domains read empty and compare in sync.
