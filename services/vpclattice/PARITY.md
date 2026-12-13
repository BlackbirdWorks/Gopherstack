service: vpclattice
sdk_module: aws-sdk-go-v2/service/vpclattice@v1.35.0
last_audit_commit: 2bc650bf9
last_audit_date: 2026-10-10
# 2026-08-21 gopherstack-r80d batch 13 (required-output cut): last_audit_commit
# left unchanged per this campaign's convention (the orchestrator, not this
# pass, creates the commit; see gopherstack-z31a). 1 bug found and fixed,
# proven via a real aws-sdk-go-v2/service/vpclattice client round trip
# (wire_field_fixes_test.go), hand-reverted/confirmed-failing/restored,
# md5sum-verified byte-identical: ListAccessLogSubscriptions dropped the
# required lastUpdatedAt member on every summary item. Full required-output
# surface (37 fields / 16 ops-with-required, plus AccessLogSubscriptionSummary
# and DomainVerificationSummary's nested required members) read end to end;
# see the dated note at the bottom of this file.
# 2026-08-28 wrapper-key/layer-2 sweep (bug class gopherstack-6flj/21my):
# 2 silent drops found and fixed, both proven via real SDK client round
# trips (wire_field_fixes_test.go), fail-before/pass-after confirmed.
# GetResourceConfiguration/CreateResourceConfiguration were missing
# amazonManaged/domainVerificationArn/domainVerificationStatus/failureReason
# (deserializers.go's awsRestjson1_deserializeOpDocumentGetResourceConfigurationOutput,
# api_op_CreateResourceConfiguration.go's Output struct); ListResourceConfigurations'
# summary was missing amazonManaged (types.ResourceConfigurationSummary).
# GetResourceGateway was missing serviceManaged
# (awsRestjson1_deserializeOpDocumentGetResourceGatewayOutput). amazonManaged/
# serviceManaged are always false (this backend never creates AWS- or
# service-managed resources -- a real, not fabricated, value);
# domainVerificationArn/domainVerificationStatus are resolved live against
# the referenced DomainVerification record via the new
# resolveDomainVerificationInfo helper (domain_verifications.go).
# failureReason stays unset (same disclosed-gap pattern as
# GetServiceOutput.failureCode/failureMessage below -- this backend's Create
# paths are synchronous and never fail post-validation).
# Full op-gap sweep also run this pass per the campaign's zero-mention
# protocol: every one of the 73 routed ops already had >=1 PARITY.md mention
# (this manifest enumerates every op as its own `ops:` key), so there was no
# zero-hit primary-target set here the way ssm/transfer had one -- targets
# were instead picked by re-reading each family's own SDK Output struct
# field-for-field against the handler's JSON emission (layer 2), which is
# how the two bugs above were found. ResourceConfiguration/ResourceGateway
# families swept this way; BatchUpdateRule/TargetGroupConfig/Rule-match
# families spot-checked and found clean but not exhaustively re-verified
# field-for-field this pass.
overall: A            # gopherstack-lx2k: Resource Gateway/ResourceConfiguration/
                      # ServiceNetworkResourceAssociation/DomainVerification families
                      # (20 SDK ops) implemented for real against v1.25.5; PutAuthPolicy/
                      # PutResourcePolicy ARN-normalization orphan bug fixed; SNVA DnsOptions
                      # field (previously silently dropped) now round-trips. See ops/gaps below.
ops:
  CreateService: {wire: ok, errors: ok, state: ok, persist: ok, note: "dnsEntry now includes hostedZoneId alongside domainName, matching real DnsEntry shape"}
  GetService: {wire: ok, errors: ok, state: ok, persist: ok, note: "same dnsEntry.hostedZoneId fix as Create"}
  UpdateService: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteService: {wire: ok, errors: ok, state: ok, persist: ok, note: "now rejects with ConflictException while an SNSA references the service, and cascades through listeners/rules/resourcePolicy/authPolicy/accessLogSubscriptions on success, matching the DeleteService doc comment in api_op_DeleteService.go"}
  ListServices: {wire: ok, errors: ok, state: ok, persist: ok, note: "summary dnsEntry now includes hostedZoneId too"}
  CreateServiceNetwork: {wire: ok, errors: ok, state: ok, persist: ok}
  GetServiceNetwork: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateServiceNetwork: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteServiceNetwork: {wire: ok, errors: ok, state: ok, persist: ok, note: "now rejects with ConflictException while any SNSA or SNVA references the service network, and cascades through resourcePolicy/authPolicy/accessLogSubscriptions on success, matching the DeleteServiceNetwork doc comment in api_op_DeleteServiceNetwork.go"}
  ListServiceNetworks: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateServiceNetworkServiceAssociation: {wire: ok, errors: ok, state: ok, persist: ok, note: "added missing customDomainName/dnsEntry fields; dnsEntry now also carries hostedZoneId"}
  GetServiceNetworkServiceAssociation: {wire: ok, errors: ok, state: ok, persist: ok, note: "same fix as Create"}
  DeleteServiceNetworkServiceAssociation: {wire: ok, errors: ok, state: ok, persist: ok}
  ListServiceNetworkServiceAssociations: {wire: ok, errors: ok, state: ok, persist: ok, note: "summary also missing customDomainName/dnsEntry, now fixed; dnsEntry now also carries hostedZoneId"}
  CreateServiceNetworkVpcAssociation: {wire: fixed, errors: ok, state: ok, persist: ok, note: "accepts and echoes privateDnsEnabled; FIXED this pass (gopherstack-lx2k) -- dnsOptions (privateDnsPreference + privateDnsSpecifiedDomains) was accepted on the wire and silently discarded, now stored and echoed back"}
  GetServiceNetworkVpcAssociation: {wire: ok, errors: ok, state: ok, persist: ok, note: "same privateDnsEnabled fix as Create; dnsOptions now round-trips too"}
  UpdateServiceNetworkVpcAssociation: {wire: ok, errors: ok, state: ok, persist: ok, note: "field-diffed against UpdateServiceNetworkVpcAssociationInput/Output: only securityGroupIds is accepted/echoed by the real op, no privateDnsEnabled param -- correctly left untouched"}
  DeleteServiceNetworkVpcAssociation: {wire: ok, errors: ok, state: ok, persist: ok}
  ListServiceNetworkVpcAssociations: {wire: ok, errors: ok, state: ok, persist: ok, note: "summary now carries privateDnsEnabled too"}
  CreateListener: {wire: ok, errors: ok, state: ok, persist: ok}
  GetListener: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateListener: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteListener: {wire: ok, errors: ok, state: ok, persist: ok}
  ListListeners: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateRule: {wire: ok, errors: ok, state: ok, persist: ok}
  GetRule: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateRule: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteRule: {wire: ok, errors: ok, state: ok, persist: ok}
  ListRules: {wire: ok, errors: ok, state: ok, persist: ok, note: "RuleSummary was missing createdAt/lastUpdatedAt"}
  BatchUpdateRule: {wire: ok, errors: ok, state: ok, persist: ok, note: "failure entries used code/message instead of failureCode/failureMessage"}
  CreateTargetGroup: {wire: ok, errors: ok, state: ok, persist: ok, note: "config missing ipAddressType/lambdaEventStructureVersion in response"}
  GetTargetGroup: {wire: ok, errors: ok, state: ok, persist: ok, note: "same config fix as Create"}
  UpdateTargetGroup: {wire: ok, errors: ok, state: ok, persist: ok, note: "same config fix as Create"}
  DeleteTargetGroup: {wire: ok, errors: ok, state: ok, persist: ok, note: "now rejects with ConflictException while any listener rule (including a listener's default action, materialized as its default rule) still forwards to the target group, matching the DeleteTargetGroup doc comment in api_op_DeleteTargetGroup.go"}
  ListTargetGroups: {wire: ok, errors: ok, state: ok, persist: ok, note: "summary used vpcId instead of vpcIdentifier wire key; missing lastUpdatedAt/ipAddressType/lambdaEventStructureVersion"}
  RegisterTargets: {wire: ok, errors: ok, state: ok, persist: ok, note: "response was missing the successful[] list entirely; TargetFailure used code/message instead of failureCode/failureMessage"}
  DeregisterTargets: {wire: ok, errors: ok, state: ok, persist: ok, note: "same two fixes as RegisterTargets"}
  ListTargets: {wire: ok, errors: ok, state: ok, persist: ok, note: "TargetSummary reasonCode/status/port/id already correct"}
  CreateAccessLogSubscription: {wire: ok, errors: ok, state: ok, persist: ok}
  GetAccessLogSubscription: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateAccessLogSubscription: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteAccessLogSubscription: {wire: ok, errors: ok, state: ok, persist: ok}
  ListAccessLogSubscriptions: {wire: fixed, errors: ok, state: ok, persist: ok, note: "fixed 2026-08-21 (gopherstack-r80d batch 13) -- alsSummaryToJSON (handler_access_log_subscriptions.go) dropped the required lastUpdatedAt member (types.go's AccessLogSubscriptionSummary, deserializers.go's awsRestjson1_deserializeDocumentAccessLogSubscriptionSummary confirms the wire key); a real client's typed field on every list item was always nil despite GetAccessLogSubscription already emitting it correctly. Prior verdict here was wire: ok, unverified against a real client."}
  PutAuthPolicy: {wire: ok, errors: ok, state: fixed, persist: ok, note: "FIXED this pass (gopherstack-lx2k) -- now normalizes resourceID (ID or ARN) to the resource's canonical ARN via resolvePolicyResourceARN before keying authPolicies, matching how DeleteService/DeleteServiceNetwork's cascade delete looks entries up. Previously a Put using the short ID left the entry permanently orphaned once the parent resource was deleted by ARN."}
  GetAuthPolicy: {wire: ok, errors: ok, state: fixed, persist: ok, note: "returns 404 when unset (fixed in a prior audit pass, see parity_a_test.go); now shares the same ARN normalization as PutAuthPolicy"}
  DeleteAuthPolicy: {wire: ok, errors: ok, state: fixed, persist: ok, note: "same ARN normalization fix"}
  PutResourcePolicy: {wire: ok, errors: ok, state: fixed, persist: ok, note: "same orphan fix as PutAuthPolicy"}
  GetResourcePolicy: {wire: ok, errors: ok, state: fixed, persist: ok, note: "same ARN normalization fix"}
  DeleteResourcePolicy: {wire: ok, errors: ok, state: fixed, persist: ok, note: "same ARN normalization fix"}
  TagResource: {wire: ok, errors: ok, state: ok, persist: ok}
  UntagResource: {wire: ok, errors: ok, state: ok, persist: ok}
  ListTagsForResource: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateResourceGateway: {wire: ok, errors: ok, state: ok, persist: ok, note: "NEW this pass (gopherstack-lx2k). Note the real API's field-name inconsistency preserved verbatim: Create/Summary echo vpcIdentifier, but Get/Update/Delete echo vpcId (verified against api_op_*ResourceGateway.go/types.ResourceGatewaySummary directly, not assumed)"}
  GetResourceGateway: {wire: fixed, errors: ok, state: ok, persist: ok, note: "NEW previous pass; FIXED this pass -- serviceManaged was missing entirely, now always false (this backend never creates service-managed gateways)"}
  UpdateResourceGateway: {wire: ok, errors: ok, state: ok, persist: ok, note: "NEW this pass -- only securityGroupIds is accepted, matching UpdateResourceGatewayInput"}
  DeleteResourceGateway: {wire: ok, errors: ok, state: ok, persist: ok, note: "NEW this pass -- rejects with ConflictException while any resource configuration still references the gateway"}
  ListResourceGateways: {wire: ok, errors: ok, state: ok, persist: ok, note: "NEW this pass"}
  CreateResourceConfiguration: {wire: fixed, errors: ok, state: ok, persist: ok, note: "NEW previous pass -- resourceConfigurationDefinition union (arnResource/dnsResource/ipResource) round-trips; CHILD type inherits ResourceGatewayId from its GROUP parent per the real API's documented behavior. FIXED this pass -- amazonManaged/domainVerificationArn/failureReason were missing entirely"}
  GetResourceConfiguration: {wire: fixed, errors: ok, state: ok, persist: ok, note: "NEW previous pass; FIXED this pass -- amazonManaged/domainVerificationArn/domainVerificationStatus/failureReason were missing entirely, see dated note above"}
  UpdateResourceConfiguration: {wire: ok, errors: ok, state: ok, persist: ok, note: "NEW this pass -- allowAssociationToShareableServiceNetwork/portRanges/resourceConfigurationDefinition, matching UpdateResourceConfigurationInput"}
  DeleteResourceConfiguration: {wire: ok, errors: ok, state: ok, persist: ok, note: "NEW this pass -- rejects with ConflictException while any SNRA or CHILD configuration references it"}
  ListResourceConfigurations: {wire: fixed, errors: ok, state: ok, persist: ok, note: "NEW previous pass; FIXED this pass -- summary was missing amazonManaged (types.ResourceConfigurationSummary), now always false"}
  CreateServiceNetworkResourceAssociation: {wire: ok, errors: ok, state: ok, persist: ok, note: "NEW this pass -- both DeleteServiceNetwork and DeleteResourceConfiguration now also check for a referencing SNRA before allowing delete"}
  GetServiceNetworkResourceAssociation: {wire: ok, errors: ok, state: ok, persist: ok, note: "NEW this pass"}
  DeleteServiceNetworkResourceAssociation: {wire: ok, errors: ok, state: ok, persist: ok, note: "NEW this pass"}
  ListServiceNetworkResourceAssociations: {wire: ok, errors: ok, state: ok, persist: ok, note: "NEW this pass"}
  StartDomainVerification: {wire: ok, errors: ok, state: ok, persist: ok, note: "NEW this pass -- status is always PENDING and never advances to VERIFIED, see gaps: this backend has no DNS to observe a caller-provisioned TXT record with, and fabricating VERIFIED would be worse than honestly staying PENDING"}
  GetDomainVerification: {wire: ok, errors: ok, state: ok, persist: ok, note: "NEW this pass"}
  DeleteDomainVerification: {wire: ok, errors: ok, state: ok, persist: ok, note: "NEW this pass"}
  ListDomainVerifications: {wire: ok, errors: ok, state: ok, persist: ok, note: "NEW this pass"}
  ListResourceEndpointAssociations: {wire: ok, errors: ok, state: ok, persist: n/a, note: "Lists EC2 Resource VPC endpoints bound to the resource configuration (EndpointDirectory seam wired from internal/app/cli.go to EC2 VpcEndpointsByResourceConfigurationArn); resourceConfigurationIdentifier is required; filters resourceEndpointAssociationIdentifier/vpcEndpointId/vpcEndpointOwner. Ids are rea-<vpce suffix>, derived, not stored."}
  DeleteResourceEndpointAssociation: {wire: ok, errors: ok, state: ok, persist: n/a, note: "Disassociates the resource configuration from the EC2 endpoint (clears its ResourceConfigurationArn; the endpoint remains, per the SDK doc); 200 with arn/id/resourceConfigurationArn/resourceConfigurationId/vpcEndpointId. Unknown id is ResourceNotFoundException."}
  ListServiceNetworkVpcEndpointAssociations: {wire: ok, errors: ok, state: ok, persist: n/a, note: "Lists EC2 ServiceNetwork VPC endpoints bound to the service network (EC2 VpcEndpointsByServiceNetworkArn); serviceNetworkIdentifier is required, unknown is ResourceNotFoundException. Ids are snea-<vpce suffix>; state is the endpoint state."}
families:
  routing: {status: ok, note: "handleREST (was a ~50-case switch, nolint:gocyclo,cyclop,funlen, gocyclo=57) and classifyPath (was a flat switch, nolint:gocyclo,cyclop,funlen, gocyclo=31) were both decomposed into sync.OnceValue-built lookup tables (op-name -> handler adapter; path-collection -> create/list op + sub-classifier; method -> op for the auth-policy/resource-policy/tags singleton routes), matching the inspector2/apigatewayv2 onceOpTable convention already used elsewhere in the fleet. Both banned nolints are gone; gocyclo/cyclop/funlen all report 0 issues on the package now. Every (method, path, op) triple was preserved verbatim during the refactor -- the full existing routing/handler test suite (handler_test.go, handler_routing coverage via ExtractOperation/ExtractResource, and all handler_*_test.go CRUD tests) passes unchanged, confirming no method/path collisions or unreachable-op regressions were introduced. RouteMatcher is unchanged (still a boolean prefix chain for route eligibility, not a method/path->op mapping, so the same treatment doesn't apply there)."
  timestamps: {status: ok, note: "all createdAt/lastUpdatedAt use time.Time.Format(\"2006-01-02T15:04:05.000Z\") which smithytime.ParseDateTime (restjson1 DateTime shape) accepts; not epoch, correctly ISO-8601."}
gaps: []
items_still_open: []
structural_gaps:
  - "failureCode/failureMessage on Service, ServiceNetworkVpcAssociation and ServiceNetworkResourceAssociation are never set: creates settle after an optional lifecycle delay and never reach a *_FAILED state."
  - "DomainVerification.Status never advances past PENDING: AWS polls public DNS for the TXT record (name/value are emulator-derived), and there is no DNS to observe."
  - "GetResourceGateway managedBy stays unset: no other AWS service provisions gateways here."
leaks: {status: clean, note: "no goroutines/timers/background workers in this backend; Reset()/Snapshot()/Restore() all take the single lockmetrics.RWMutex and touch only in-memory maps/store.Table instances. No janitor loop to check. DeleteService/DeleteServiceNetwork now also cascade-delete their dependent listeners/rules/resourcePolicy/authPolicy/accessLogSubscriptions/tags instead of leaving ghost rows behind (previously: only tags were cleaned up on these two deletes; DeleteListener/DeleteTargetGroup already cascaded correctly and are unchanged)."

### 2026-09-19: terraform s3control-and-vpclattice coverage (13 previously-uncovered resources)

Real terraform apply/verify/destroy of all 13 previously-uncovered vpclattice
resource types (access_log_subscription, auth_policy, listener(+rule),
resource_configuration, resource_gateway, resource_policy, service,
service_network_resource_association, service_network_service_association,
service_network_vpc_association, target_group(+attachment)) against real
aws-sdk-go-v2 Get/List calls end to end -- 0 emulator bugs found, every
resource applied and read back correctly on the first real attempt.

### 2026-09-19 (required-output-members reverification)

Re-read all 37 required output fields across the 16 census ops
(`cmd/requiredoutputfields`) end to end against the current handlers:
CreateAccessLogSubscription/GetAccessLogSubscription/UpdateAccessLogSubscription
(`alsToJSON`), StartDomainVerification/GetDomainVerification
(`domainVerificationToJSON`), and all 9 `List*` ops' top-level `Items`. All
37 already correctly populated on every path -- no regressions since the
r80d batch-13 fix (ListAccessLogSubscriptions' `lastUpdatedAt`) or the
2026-08-28 wrapper-key sweep. 0 fixed, 0 false positives this pass. No code
changed.

### 2026-09-19 (gopherstack-op3e census): "/tags" prefix shadow (accessanalyzer) -- false positive

cmd/routecollisions flags accessanalyzer as an unguarded winner over
vpc-lattice's "/tags" claim; accessanalyzer actually scopes by ARN
service segment. Confirmed with a real vpclattice SDK client through a
shared registry (tags_routing_cross_service_test.go): still succeeds via
vpc-lattice's own handler. No code change.

### 2026-09-18 (over-wide List-summary sweep, gopherstack-dv4s)

All 14 census-flagged List ops verified member by member against their
real Summary type. 9 already matched exactly. 5 were dropping members
that were already sitting on the storedX type, just never copied onto the
List-facing Summary struct: DomainVerificationSummary.Tags,
ServiceNetworkResourceAssociationSummary.CreatedBy/PrivateDnsEnabled,
ServiceNetworkServiceAssociationSummary.CreatedBy,
ServiceNetworkVpcAssociationSummary.CreatedBy/LastUpdatedAt,
ServiceNetworkSummary.LastUpdatedAt -- all fixed, each proven via a real
aws-sdk-go-v2 client round trip (`list_summary_shapes_test.go`). Unsourced
members (TxtMethodConfig, DnsEntry/FailureCode/IsManagedAssociation/
PrivateDnsEntry) recorded in items_still_open rather than fabricated.

### 2026-09-12 (reqfielddiff, gopherstack-xhu2t)

Worked all 13 tier-1 findings. **3 real fixes**: `CreateService`/
`UpdateService.IdleTimeoutSeconds` (undeclared; added to `storedService`,
validated to the documented 60-600 second range, defaults to 60, round-trips
on both ops). `ListServiceNetworkResourceAssociations.IncludeChildren`
(undeclared -- and a genuine `httpQuery`-bound field, not a body field,
confirmed against `serializers.go`'s
`awsRestjson1_serializeOpHttpBindingsListServiceNetworkResourceAssociationsInput`:
`encoder.SetQuery("includeChildren")` alongside `serviceNetworkIdentifier`/
`resourceConfigurationIdentifier`, which this handler already read via
`c.QueryParam`; `includeChildren` was simply never read at all): its own
doc comment is "Include service network resource associations of the child
resource configuration with the grouped resource configuration... default
value is false" -- now, when set, associations of `CHILD`-type resource
configurations are also matched against their `GROUP` parent's identifier
via the existing `ResourceConfigurationGroupID` field. **10 false
positives**, all already read via this service's hand-decoded
`map[string]any` body + named-helper-read shape (the gopherstack-99nj third
blind-spot class: `extractRuleAction`/`extractRuleMatch`/`bodyInt32`/`bodyStringSlice`
reads in a different file from the tool's declaration search):
`CreateListener`/`UpdateListener.DefaultAction`, `CreateListener.Port`,
`CreateResourceConfiguration.AllowAssociationToShareableServiceNetwork`,
`CreateRule.Action`, `CreateService`/`UpdateService`/`CreateServiceNetwork`/
`UpdateServiceNetwork.AuthType`, `CreateServiceNetworkVpcAssociation.SecurityGroupIds`.
No recorded gaps. Proven via `realclient_service_field_defaults_test.go` driving
the real `vpclattice` client. `go build/vet/test -race`, `golangci-lint`,
and `cmd/paritylint` all clean; no persistence-schema version bump (new
`storedService.IdleTimeoutSeconds` field is additive with `omitempty`, old
fields unchanged; 1 inventory row added by hand).

### 2026-09-12 (gopherstack-n3zi): typed-client round trips for the remaining 42 ops, 31/73 -> 73/73

Added `realclient_service_network_and_listener_test.go`: 17 tests, each building a real
`vpclattice` SDK client against `Handler` and round-tripping every
previously-untyped op -- ServiceNetwork/Listener/Rule/TargetGroup+Targets/
AccessLogSubscription lifecycles, ServiceNetworkServiceAssociation/
ServiceNetworkVpcAssociation/ServiceNetworkResourceAssociation Get+List+
Update+Delete, BatchUpdateRule (success and per-rule failure), resource and
auth policy Put/Get/Delete, UpdateResourceConfiguration/UpdateResourceGateway/
UpdateService, ListDomainVerifications, TagResource/UntagResource, and the
ResourceEndpointAssociation/ServiceNetworkVpcEndpointAssociation
families (empty without an EndpointDirectory; populated from EC2 endpoints when wired). vpclattice typed coverage: 31/73 -> 73/73.

No new bugs found -- this package had already been through 13+ dated
wire-fidelity passes (the entries below), all field-diffed against
`vpclattice@v1.25.5`'s real Output structs, so a fresh typed-client sweep
corroborates rather than supersedes that history.

`go build ./...`, `go vet ./...` clean repo-wide. `go test -race -count=1
./services/vpclattice/...` and `./pkgs/persistence/...` pass. `golangci-lint
run --new-from-rev=HEAD services/vpclattice/...` 0 issues. No persistence
schema/version change. `go run ./cmd/paritylint` stays at 0 FAIL.

### 2026-08-21 gopherstack-r80d batch 13: required-output cut, 1 bug

Selected as the largest remaining candidate after sagemaker (off-limits,
concurrent gopherstack-oc9v conversion in flight) per
`services/_REQUIRED_OUTPUT_CANDIDATES.md`'s ranked table: 37 required
output fields / 73 ops (16 with at least one), confirmed with a fresh
`go run ./cmd/requiredoutputfields` run against `vpclattice@v1.25.5` and
cross-checked against the candidates file, which agreed vpclattice was next
after inspector2 settled batch 12.

vpclattice's wire shape is neither the "one wrapper key" pattern nor
map-literal responses -- every flagged op's required members sit directly
on its own `<Op>Output` struct. All 16 ops-with-required funnel through
exactly two domain families: `AccessLogSubscription`
(Arn/DestinationArn/Id/ResourceArn/ResourceId, +CreatedAt/LastUpdatedAt on
Get) and `DomainVerification` (Arn/DomainName/Id/Status, +CreatedAt on
Get). Read all 16 ops end to end against their handlers, plus an AST-style
walk of every `*Summary`/list-item type in `types/types.go` reachable
through a List op's `Items` field (`AccessLogSubscriptionSummary`,
`DomainVerificationSummary`, `ListenerSummary`,
`ResourceEndpointAssociationSummary`, `RuleSummary`,
`ServiceNetworkResourceAssociationSummary`,
`ServiceNetworkServiceAssociationSummary`,
`ServiceNetworkVpcAssociationSummary`, `ServiceNetworkEndpointAssociation`,
`ServiceNetworkSummary`, `TargetSummary`, `ResourceGatewaySummary`,
`ResourceConfigurationSummary`, `ServiceSummary`, `TargetGroupSummary`) to
catch the nested-domain-struct undercount class this campaign has already
named for pinpoint/bedrockagent/cleanrooms/inspector2 -- here it turned up
only two candidates with any required members at all
(`AccessLogSubscriptionSummary`: 7, `DomainVerificationSummary`: 5), both
already covered by their sibling Get ops' required sets, so no additional
undercounted surface existed beyond what the flat per-op scan found.

1 bug found and fixed, proven via a real `aws-sdk-go-v2/service/vpclattice`
client round trip (`wire_field_fixes_test.go`,
`TestListAccessLogSubscriptions_LastUpdatedAt`), hand-reverted/confirmed-
failing/restored, md5sum-verified byte-identical:

1. **`ListAccessLogSubscriptions`** (`alsSummaryToJSON`,
   `handler_access_log_subscriptions.go`) dropped required `lastUpdatedAt`
   on every summary item (`types/types.go`'s `AccessLogSubscriptionSummary`;
   confirmed against `deserializers.go`'s
   `awsRestjson1_deserializeDocumentAccessLogSubscriptionSummary`, whose
   `case "lastUpdatedAt":` switch arm matches exactly). The domain model
   (`storedALS`/`AccessLogSubscriptionSummary` in `models.go`/`interfaces.go`)
   already tracked the value correctly and `GetAccessLogSubscription`'s
   sibling `alsToJSON` already emitted it -- only the List summary's JSON
   serializer omitted the key, so a real client's typed `LastUpdatedAt`
   field on every list item was always `nil` regardless of what was
   created. The PARITY.md verdict for this op had read `wire: ok`; this is
   another instance of a verdict that was never checked against a real
   client -- this service already has a prior wire-shape sweep
   (`wire_field_fixes_test.go`'s six other tests, all real-SDK-client) that
   fixed the exact same shape of bug for `ListServices.LastUpdatedAt`
   (non-required there) without catching this required sibling in the ALS
   family.

Zero other bugs. Every List op's array-of-summaries construction already
emits required-but-empty fields correctly where applicable (no
`omitempty`/`omitzero` misuse found); `StartDomainVerification` and
`GetDomainVerification`'s required set (`Arn`/`DomainName`/`Id`/`Status`,
+`CreatedAt` on Get) were both already complete via `domainVerificationToJSON`.
`ServiceNetworkLogType`/`Status`/enum fields are all emitted as bare Go
strings on the wire (matching the SDK's plain-enum-as-string shape), not
fabricated objects -- checked explicitly per this batch's "wrong-type
member" directive; none found.

Gates green: `go build ./...`, `go vet ./services/vpclattice/...`,
`gofmt -l services/vpclattice/` (0 output), `go test -race
./services/vpclattice/...`, `golangci-lint run ./services/vpclattice/...`
(0 issues) all pass. No `//nolint` added or removed. Repo-wide `go build
./...`/`go vet ./...` show only the pre-existing, unrelated,
concurrently-in-flight `services/sagemaker` breakage (gopherstack-oc9v,
off-limits this pass, untouched here) -- confirmed via `git status` and
`git diff --stat` that `services/sagemaker/notebook_instances.go` was
modified by a concurrent process during this batch, not by this pass.

# 2026-08-22 gopherstack-wlo1: error envelope is wire shape too. 12 call
sites across this package wrote a 400/404 JSON body (via the direct
required-field checks in handler_access_log_subscriptions.go,
handler_domain_verifications.go, handler_listeners.go,
handler_resource_configurations.go, handler_resource_gateways.go,
handler_rules.go, handler_service_network_associations.go (x2),
handler_service_networks.go, handler_target_groups.go, plus handler.go's
"invalid JSON body" and "unknown operation" dispatch-failure paths) without
ever setting X-Amzn-Errortype or a body code/__type field. vpclattice's own
handleError already did this correctly for genuine backend errors (see the
existing amznErrorTypeHeader comment) -- these 12 sites bypass handleError
entirely, so they were mute. aws-sdk-go-v2/service/vpclattice@v1.25.5's
awsRestjson1_deserializeOpError* functions (e.g. deserializers.go's
CreateService error path) read X-Amzn-ErrorType first, falling back to a
body "code"/"__type" field only if the header is absent -- with neither
present, every one of these 12 responses decoded client-side as
smithy.GenericAPIError{Code:"UnknownError"}, discarding the real
ValidationException/ResourceNotFoundException classification (though the
message text itself did survive, since these paths used the correct
"message" key).

Fixed via a shared `validationError(c, msg)` helper (sets
X-Amzn-Errortype: ValidationException, matching handleError's
awserr.ErrInvalidParameter mapping) for the 11 required-field/malformed-body
sites, and an explicit header set for "unknown operation" using
ResourceNotFoundException (matching the 404 status already in use, and
handleError's awserr.ErrNotFound mapping).

Proof: TestCreateService_EmptyNameSurfacesValidationException
(handler_error_type_test.go) drives a real vpclatticesdk.Client with an
explicit empty (not nil) Name -- validateOpCreateServiceInput
(validators.go:1946-1958) only rejects a nil Name client-side, so the empty
string reaches the server and exercises handleCreateService's own check.
Confirmed failing against the unfixed code (asserted "UnknownError" instead
of "ValidationException") via hand-revert of all 11 touched files, restored
byte-identical (md5sum-verified). This is the same bug class already fixed
in mediatailor (f41d5b42f) and confirmed again in vpclattice's sibling
GetService test (TestGetService_UnknownServiceSurfacesResourceNotFoundException,
gopherstack-ifni) -- this pass found and fixed the remaining 12 direct
validation call sites that neither of those two prior fixes touched.

`services/_REQUIRED_OUTPUT_CANDIDATES.md` updated: vpclattice moved from
the ranked table into "Already examined" (settled-services count now 27,
2043 required output fields read end to end).

## Error-discard sweep (2026-08-29): verified clean, no bugs found

Audited every discarded-error/discarded-return-value assignment
(`x, _ := ...`, bare `_ = ...`) in non-test `.go` files -- 107 sites --
looking for the sesv2 `SendBulkEmail` class of bug: a call whose failure had
a designated place to be reported and wasn't.

The non-type-assertion sites are exclusively `x, _ := b.<store>.Get(id)`
calls, every one of them immediately preceded in the same function by a
`resolve<X>ID`/`Has` existence check whose miss branch already returns
`ErrNotFound` -- the discarded `ok` is provably always true by the time
`Get` runs. `BatchUpdateRule` (rules.go:218, handler_rules.go:90) -- the one
per-item-status operation in this service -- is fully wired: both
`successes` and `failures` flow into the response's `successful`/
`unsuccessful` keys.

No test changes; no source changes. Recorded as genuinely clean for this bug
class.

## Notes (2026-10-03 pass — gopherstack-uox6 value-semantics audit)

Audited clean: SNRA IncludeChildren, ListTargets target filter, association filters accept ID or ARN. No change.

## 2026-10-04 (gopherstack-jrfzw multi-region)

vpclattice is region-isolated: Service networks, services, listeners, rules and target groups live per region. Tagging bridge covers every region. Per-region sibling handlers via `pkgs/regionpeers`; snapshots gain an additive `regions` key only when a sibling exists (no version bump; older snapshots restore). `NewHandler` alone stays single-region. Proof: `TestHandler_MultiRegionIsolation`, `TestHandler_MultiRegionPersistence`, `TestRegionIsolation/vpclattice`. Limitation: the dashboard shows the home region only.

## 2026-10-05 (gopherstack-uox6 pass 6, value semantics)

CreateTargetGroup stores the documented defaults (ProtocolVersion HTTP1, IP ipAddressType IPV4, LAMBDA lambdaEventStructureVersion V1, port 80/443 by protocol, health check interval 30, timeout 5, healthy 5, unhealthy 2, path /, protocol HTTP); UpdateTargetGroup applies the same health-check defaults; UpdateService keeps CertificateArn when omitted. Not modelled: HealthCheckConfig.Enabled has no documented default.

## 2026-10-05 (dropped members: clientToken, SharingConfig, domain-verification filter)

The twelve creates that document `clientToken` (CreateService, CreateServiceNetwork, CreateListener, CreateRule, CreateTargetGroup, CreateAccessLogSubscription, CreateResourceGateway, CreateResourceConfiguration, CreateServiceNetwork{Resource,Service,Vpc}Association, StartDomainVerification) replay on a reused token and return ConflictException when it is reused with other parameters. CreateServiceNetwork stores and returns `sharingConfig`. ListResourceConfigurations applies `domainVerificationIdentifier` (a CHILD inherits its group's). Proof: `client_token_test.go`.

### 2026-10-10: realism pass

- Names validated per the API reference (3-40/63/128 chars, a-z0-9 and hyphens, no leading/trailing/doubled hyphen, `svc-`/`tg-`/`listener-`/`rule-` prefixes rejected; service networks have no prefix rule). Listener port 1-65535, rule priority 1-2000 and unique per listener, target port 1-65535, forward actions must reference an existing target group. Lenient: other create paths keep their prior checks.
- Opt-in `SetLifecycleDelay` (default 0, `--lifecycle-vpclattice`): services, target groups and service-network associations report CREATE_IN_PROGRESS then ACTIVE; deleting a service or target group reports DELETE_IN_PROGRESS before removal; registered targets are INITIAL then HEALTHY and deregistered ones DRAINING. Progression is lazy (settled on the next read or write), not janitor-driven. DeleteService now always answers DELETE_IN_PROGRESS.
- Bare sentinel errors get readable messages; ResourceNotFoundException names the resource (and resourceId/resourceType) when the request addressed a single one. Malformed `nextToken` and `maxResults` outside 1-100 are ValidationException.

## Emulator choices where the vendor is silent

- ServiceNetworkResourceAssociation dnsEntry is never emitted: neither the SDK, the API reference nor the VPC Lattice user guide (resource-configuration, service-network-associations) documents how its domain name or hosted zone is derived. privateDnsEntry is served from the resource configuration's custom domain (TestServiceNetworkResourceAssociation_PrivateDNSEntry).
