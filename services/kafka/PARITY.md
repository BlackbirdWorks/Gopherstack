---
service: kafka
sdk_module: aws-sdk-go-v2/service/kafka@v1.67.0
last_audit_commit: 7480cad08
last_audit_date: 2026-10-12
overall: A            # topic/replicator field-name/shape gaps closed; two prior "ok" families had a real wire bug each, now fixed
                       # 2026-08-21 (gopherstack-1vv2): fixed UpdateReplicationInfo wholesale-
                       # replacing stored TopicReplication with the narrower Update payload,
                       # destroying StartingPositionType/TopicNameConfigurationType (immutable
                       # after Create, so a real client's Update can never resend them). See the
                       # UpdateReplicationInfo op row.
                       # 2026-08-21 (gopherstack-r80d batch 27): fixed ListConfigurations/
                       # ListConfigurationRevisions dropping required Configuration.CreationTime/
                       # LatestRevision and ConfigurationRevision.CreationTime (structurally
                       # absent fields, not just omitempty). last_audit_commit intentionally left
                       # unchanged -- this pass's own sha is unknown to the sweep agent, which
                       # cannot run git; see the dated Notes entry below for the real prior sha
                       # this work sits on top of.
ops:
  UpdateBrokerCount: {wire: ok, errors: gap, state: ok, persist: ok, note: "route fixed: was under /api/v2/clusters (wrong, unreachable), now /v1/clusters/{arn}/nodes/count. CurrentVersion now advances on success (see cluster_current_version_advance). ERRORS (found, NOT fixed, error-path sweep 2026-08-29): raises NotFoundException for a missing clusterArn, but this op's own deserializeOpError models only BadRequestException/ForbiddenException/InternalServerErrorException/ServiceUnavailableException/UnauthorizedException -- no not-found-shaped exception at all, unlike 8 of 11 sibling Update-cluster-by-ARN ops in this file which do model NotFoundException. No confirmed replacement code exists in this op's own switch; left per this sweep's restraint rule."}
  UpdateBrokerStorage: {wire: ok, errors: gap, state: ok, persist: ok, note: "route fixed: now /v1/clusters/{arn}/nodes/storage. ERRORS (found, NOT fixed, error-path sweep 2026-08-29): same shape as UpdateBrokerCount above -- raises NotFoundException for a missing clusterArn though this op's own switch models no not-found-shaped exception."}
  UpdateBrokerType: {wire: ok, errors: ok, state: ok, persist: ok, note: "route fixed: now /v1/clusters/{arn}/nodes/type the operation records source/target instanceType."}
  UpdateClusterConfiguration: {wire: ok, errors: ok, state: ok, persist: ok, note: "route fixed: now /v1/clusters/{arn}/configuration the operation records source/target configurationInfo."}
  UpdateClusterKafkaVersion: {wire: ok, errors: ok, state: ok, persist: ok, note: "route fixed: now /v1/clusters/{arn}/version configurationInfo is applied to the cluster, and the operation records source/target kafkaVersion and configurationInfo."}
  UpdateConnectivity: {wire: ok, errors: ok, state: ok, persist: ok, note: "route fixed: now /v1/clusters/{arn}/connectivity zookeeperAccess is accepted and recorded on the operation target only: no cluster description carries it."}
  UpdateMonitoring: {wire: ok, errors: gap, state: ok, persist: ok, note: "route fixed: now /v1/clusters/{arn}/monitoring. ERRORS (found, NOT fixed, error-path sweep 2026-08-29): same shape as UpdateBrokerCount/UpdateBrokerStorage -- raises NotFoundException for a missing clusterArn though this op's own switch models no not-found-shaped exception."}
  UpdateRebalancing: {wire: ok, errors: ok, state: ok, persist: ok, note: "route fixed: now /v1/clusters/{arn}/rebalancing. Fixed (gopherstack-h910): dropped both CurrentVersion (optimistic-lock check every sibling Update op enforces) and Rebalancing.Status, behind a false comment claiming AWS exposes no per-field rebalancing configuration -- types.Rebalancing.Status is real and persistable. Now enforces CurrentVersion via requireCurrentVersion and persists Status onto Cluster.Rebalancing, echoed by DescribeCluster/DescribeClusterV2's new rebalancing field."}
  UpdateSecurity: {wire: ok, errors: ok, state: ok, persist: ok, note: "route fixed: now /v1/clusters/{arn}/security, method corrected PUT->PATCH"}
  UpdateStorage: {wire: ok, errors: ok, state: ok, persist: ok, note: "route fixed: now /v1/clusters/{arn}/storage"}
  RejectClientVpcConnection: {wire: ok, errors: gap, state: ok, persist: ok, note: "route+wire fixed: PUT /v1/clusters/{arn}/client-vpc-connection (singular), vpcConnectionArn read from JSON body not path. Verified against SDK: no separate AcceptClientVpcConnection op exists in this SDK version -- Reject is the only client-VPC-connection mutation, so the family is complete, not partial. ERRORS (found, NOT fixed, error-path sweep 2026-08-29): delegates to DeleteVpcConnection's backend method, which raises NotFoundException for a missing vpcConnectionArn -- but RejectClientVpcConnection's own deserializeOpError models only BadRequestException/ForbiddenException/InternalServerErrorException/ServiceUnavailableException/UnauthorizedException, no not-found-shaped exception. No confirmed replacement; left per this sweep's restraint rule."}
  ListVpcConnections: {wire: ok, errors: ok, state: ok, persist: ok, note: "route fixed: GET /v1/vpc-connections (plural root, distinct from singular Create/Describe/Delete root). Item shape (types.VpcConnection) field-diffed: targetClusterArn/vpcConnectionArn/authentication/creationTime/state/vpcId all present; creationTime added this pass (was missing)."}
  GetCompatibleKafkaVersions: {wire: fixed, errors: ok, state: ok, persist: n/a, note: "route fixed previously: top-level GET /v1/compatible-kafka-versions?clusterArn=..., was wrongly nested under /v1/clusters/{arn}/.... 2026-08-22 (gopherstack-35gu): even once reachable, the response body itself was the wrong shape entirely -- backend returned a flat []*MSKVersion{Version,Status}, but the real GetCompatibleKafkaVersionsOutput.CompatibleKafkaVersions is []types.CompatibleKafkaVersion{SourceVersion,TargetVersions[]} (types/types.go:576; deserializers.go:15252 keys sourceVersion/targetVersions), grouped by the version being upgraded FROM. Every real client decoded compatibleKafkaVersions as empty regardless of backend computation. Fixed: new CompatibleKafkaVersion model type, GetCompatibleKafkaVersions now returns a single-element []*CompatibleKafkaVersion{SourceVersion: cluster's current version, TargetVersions: the KRaft-or-ZooKeeper target list}. See TestGetCompatibleKafkaVersions_SDKRoundTrip."}
  DescribeTopicPartitions: {wire: ok, errors: ok, state: ok, persist: n/a, note: "route ok. Response body reworked to the real {nextToken, partitions:[{partition,leader,replicas,isr}]} shape (types.TopicPartitionInfo), field-diffed against deserializers.go. Backend synthesizes a round-robin leader/replica assignment over the cluster's broker IDs (1..NumberOfBrokerNodes) with the full replica set always reported in-sync (isr==replicas) -- this in-memory emulator has no real broker/ISR divergence to model; documented simplification, not a wire-shape gap."}
  UpdateReplicationInfo: {wire: ok, errors: ok, state: ok, persist: fixed, note: "route ok. Request/response now match the real UpdateReplicationInfoInput/Output: currentVersion/sourceKafkaClusterArn/targetKafkaClusterArn (required) + optional topicReplication/consumerGroupReplication updates applied to the matching ReplicationInfoConfig flow; response is replicatorArn/replicatorState only. Optimistic-lock currentVersion check added (mismatch -> BadRequestException); unknown (source,target) flow -> NotFoundException. 2026-08-21 (gopherstack-1vv2): persist was accept-and-corrupt — types.TopicReplicationUpdate (UpdateReplicationInfo) declares no startingPosition/topicNameConfiguration at all (both immutable after Create, unlike Create-side types.TopicReplication), but the shared topicReplicationDTO decoded both create and update requests into the same TopicReplicationConfig, and the backend wholesale-replaced the stored TopicReplication with it -- so a real client's Update payload (which can never carry either field) silently erased both on every call. Fixed: topicReplicationUpdateDTO now mirrors only the real Update fields, and UpdateReplicationInfo merges them in while explicitly preserving the flow's existing StartingPositionType/TopicNameConfigurationType. See TestUpdateReplicationInfo_PreservesStartingPositionAndTopicNameConfig. ConsumerGroupReplicationUpdate's one narrower field (ConsumerGroupOffsetSyncMode, missing vs Create-side ConsumerGroupReplication) is not modeled by this backend at either Create or Update, so no data is destroyed there -- separate accept-and-drop gap, not fixed this pass. logDelivery replaces the replicator log delivery when sent."}
  CreateCluster: {wire: ok, errors: ok, state: ok, persist: ok, note: "2026-08-29 (wire-key sweep): discarded-input bug found and fixed -- CreateClusterInput (api_op_CreateCluster.go) has 13 real members; this handler only parsed 6 (tags/clientAuthentication/clusterName/kafkaVersion/brokerNodeGroupInfo/numberOfBrokerNodes). configurationInfo/encryptionInfo/enhancedMonitoring/loggingInfo/openMonitoring/rebalancing/storageMode were silently dropped at creation time on every call -- a caller supplying any of them got a cluster that reported empty/zero values for that field until a follow-up UpdateClusterConfiguration/UpdateSecurity/UpdateMonitoring/UpdateStorage/UpdateRebalancing call, even though DescribeCluster already correctly echoes all seven once set by an Update op. Fixed: new ClusterCreateOptions carries all 7, CreateCluster takes it as a variadic trailing param (keeps existing positional call sites, including services/cloudformation's cross-package CreateCluster call, at their original arity). See TestCreateCluster_V1_AcceptsOptionalCreateFields."}
  CreateClusterV2: {wire: ok, errors: ok, state: ok, persist: ok, note: "2026-08-29: same bug as CreateCluster above, in the provisionedInput arm -- types.ProvisionedRequest (types.go:1362) has 11 members, only 4 were parsed. Same 7 fields fixed the same way. See TestCreateClusterV2_Provisioned_AcceptsEncryptionAndMonitoring."}
  DescribeCluster: {wire: ok, errors: ok, state: ok, persist: ok, note: "CREATING->ACTIVE lazy transition on first poll confirmed correct, not a stuck-CREATING bug. Echoes rebalancing (gopherstack-h910). 2026-08-15 (gopherstack-6flj): prior 'wire: ok' was wrong despite being marked field-diffed for other passes -- this session's fresh per-field diff against deserializers.go's awsRestjson1_deserializeDocumentClusterInfo found: fabricated top-level kafkaVersion/configurationInfo (neither is a real ClusterInfo member; KafkaVersion only exists nested under currentBrokerSoftwareInfo, ConfigurationInfo belongs to MutableClusterInfo/ClusterOperation, a different type) now removed; missing real, backend-tracked storageMode/creationTime now added; missing zookeeperConnectStringTls added (extends the existing zookeeperConnectStringFor synthesis, which was V1-only, to both ports). Cluster.CreationTime was also never actually SET anywhere (always empty) -- fixed at CreateCluster/CreateClusterV2/CreateServerlessCluster/AddClusterInternal. 2026-08-29: CurrentBrokerSoftwareInfo (nested under this response) was also undermodeled -- see its own note below."}
  DescribeClusterV2: {wire: ok, errors: ok, state: ok, persist: ok, note: "Provisioned.rebalancing echoed (gopherstack-h910). 2026-08-15 (gopherstack-6flj): top-level Cluster shape (types.Cluster, NOT named ClusterInfoV2 in the real SDK) was missing activeOperationArn/creationTime/stateInfo despite all three being backend-tracked and already correctly emitted by the V1 sibling -- added. Provisioned arm (types.Provisioned) had 3 fabricated fields (configurationInfo, kafkaVersion, state -- state only exists on the top-level Cluster, not nested under Provisioned) removed, and was missing zookeeperConnectString/zookeeperConnectStringTls (real Provisioned members) -- added, reusing the same helper V1 uses. customerActionStatus (Provisioned) and Serverless.connectivityInfo remain disclosed gaps: neither is tracked by this backend and there's no existing synthesis precedent to extend. 2026-08-29: CurrentBrokerSoftwareInfo (shared with DescribeCluster/ListClusters/ListClustersV2 via brokerSoftwareInfoFor) is types.BrokerSoftwareInfo, 3 of 3 members per its deserializer -- this handler's brokerSoftwareInfo DTO modeled only kafkaVersion, dropping configurationArn/configurationRevision even though the cluster's own ConfigurationInfo (set via UpdateClusterConfiguration, now also at CreateCluster/CreateClusterV2) already carries the same data. Fixed: brokerSoftwareInfo now has all 3 members, brokerSoftwareInfoFor takes the cluster's ConfigurationInfo and populates both."}
  ListClusters: {wire: ok, errors: ok, state: ok, persist: ok, note: "Shares clusterInfoV1/toClusterInfoV1 with DescribeCluster -- inherits the 2026-08-15 gopherstack-6flj fixes above."}
  ListClustersV2: {wire: ok, errors: ok, state: ok, persist: ok, note: "Shares clusterInfoV2/toClusterInfoV2 with DescribeClusterV2 -- inherits the 2026-08-15 gopherstack-6flj fixes above."}
  DeleteCluster: {wire: ok, errors: ok, state: ok, persist: ok, note: "a currentVersion query value that is not current is BadRequestException."}
  GetBootstrapBrokers: {wire: ok, errors: gap, state: ok, persist: n/a, note: "field-diffed this pass against deserializers.go's switch on awsRestjson1_deserializeOpDocumentGetBootstrapBrokersOutput -- found and fixed 4 wrong JSON field names (see notes below). Was marked wire:ok pre-existing without ever being field-diffed; the bug predates this pass. ERRORS (found, NOT fixed, error-path sweep 2026-08-29): delegates to DescribeCluster for a missing clusterArn, which raises NotFoundException -- but GetBootstrapBrokers's own deserializeOpError models BadRequestException/ConflictException/ForbiddenException/InternalServerErrorException/UnauthorizedException, no not-found-shaped exception (ConflictException doesn't fit either). No confirmed replacement; left per this sweep's restraint rule."}
  CreateConfiguration: {wire: ok, errors: ok, state: ok, persist: ok, note: "CreateConfigurationOutput itself marks no member required (Smithy leaves Arn/CreationTime/LatestRevision/Name/State all optional at this op's own level), so this op was never in the required-output-member bug's scope; unaffected by the 2026-08-21 fix below."}
  DescribeConfiguration: {wire: ok, errors: ok, state: ok, persist: ok, note: "same as CreateConfiguration: DescribeConfigurationOutput's own fields carry zero required annotations in the real SDK, out of this bug class's scope."}
  ListConfigurations: {wire: fixed, errors: ok, state: ok, persist: ok, note: "2026-08-21 (gopherstack-r80d batch 27): ListConfigurationsOutput.Configurations is []types.Configuration -- the real domain struct, marshaled directly by this handler -- and types.Configuration requires CreationTime (*time.Time) and LatestRevision (*types.ConfigurationRevision), neither of which existed as a field on gopherstack's Configuration model at all (not an omitempty tag, a structurally absent member -- the 'member with no struct field at all' class). Every ListConfigurations call therefore decoded both as nil on a real client despite the SDK's required-field contract, 100% of the time, not an edge case. Fixed: added both fields, populated at CreateConfiguration/UpdateConfiguration/AddConfigurationInternal and propagated through cloneConfiguration. types.Configuration.State (ConfigurationState, non-pointer enum) was also structurally absent -- fixed alongside (harmless either way) but NOT counted as a proven bug per the campaign's provability rule: a non-pointer enum's omitted-vs-zero-value states decode identically to a real client, so no test can distinguish them. Description (*string, required, was tagged omitempty and reachably empty since CreateConfigurationInput.Description is optional) also had its omitempty tag removed so the key is always present, matching the 'required-but-inapplicable means present-and-empty, not absent' convention. Proven via TestListConfigurations_RequiredFields (wire_output_required tests, configuration_field_fixes_test.go), hand-reverted/confirmed-failing/restored, md5sum-verified byte-identical."}
  DeleteConfiguration: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateConfiguration: {wire: fixed, errors: ok, state: ok, persist: ok, note: "route was already correct: PUT /v1/configurations/{arn}. UpdateConfigurationOutput itself marks no member required either (same as Create/Describe above) -- out of this bug class's scope directly, but now also keeps the backing Configuration.LatestRevision in sync so ListConfigurations reflects a post-update Description/ServerProperties (see ListConfigurations note). FIXED (2026-09-12, gopherstack-n3zi slice 35): the local wire response struct (shared with CreateConfiguration/DescribeConfiguration) omitted LatestRevision.CreationTime entirely, a real required member of types.ConfigurationRevision (types.go:653) -- every real client's LatestRevision.CreationTime came back nil despite this backend already tracking it."}
  DescribeConfigurationRevision: {wire: fixed, errors: ok, state: ok, persist: n/a, note: "DescribeConfigurationRevisionOutput duplicates ConfigurationRevision's fields directly on its own (unrequired) Output struct rather than embedding types.ConfigurationRevision, so this op's own CreationTime is not required by the wire contract -- out of the counted bug's scope, though the backend now populates it anyway via the shared revisionOf helper (see ListConfigurationRevisions note), so the gap closed as a side effect without being separately proven. FIXED (2026-09-12, gopherstack-n3zi slice 35): the response was marshaling the persisted *ConfigurationRevision model directly, whose on-disk tag is \"configurationArn\" -- but the real wire key is \"arn\" (deserializers.go:4297); every real client's Arn came back empty. Now builds a dedicated wire-only describeConfigurationRevisionOutput struct (keyed \"arn\"), leaving the persisted model's tag untouched (no snapshot-version bump needed)."}
  ListConfigurationRevisions: {wire: fixed, errors: ok, state: ok, persist: n/a, note: "2026-08-21 (gopherstack-r80d batch 27): Revisions is []types.ConfigurationRevision -- the real domain struct, marshaled directly -- and types.ConfigurationRevision requires CreationTime (*time.Time, provable), structurally absent from gopherstack's ConfigurationRevision model (same class as ListConfigurations above, same fix commit). Every call unconditionally omitted the key. Fixed by adding the field, threaded through a new revisionOf(c *Configuration) helper CreateConfiguration/UpdateConfiguration/DescribeConfigurationRevision/ListConfigurationRevisions/AddConfigurationInternal all now share, so the one revision this stub models (see the pre-existing 'single revision' doc comments) always carries the same CreationTime as its owning Configuration. Proven via TestListConfigurationRevisions_CreationTime, hand-reverted/confirmed-failing/restored, md5sum-verified byte-identical."}
  TagResource: {wire: ok, errors: ok, state: ok, persist: ok}
  UntagResource: {wire: ok, errors: ok, state: ok, persist: ok}
  ListTagsForResource: {wire: ok, errors: ok, state: ok, persist: n/a}
  BatchAssociateScramSecret: {wire: ok, errors: ok, state: ok, persist: ok}
  BatchDisassociateScramSecret: {wire: ok, errors: ok, state: ok, persist: ok}
  ListScramSecrets: {wire: ok, errors: ok, state: ok, persist: n/a}
  RebootBroker: {wire: ok, errors: ok, state: ok, persist: ok}
  ListNodes: {wire: ok, errors: ok, state: ok, persist: n/a, note: "2026-08-29 (gopherstack-mk3t item 3, fixed): real types.NodeInfo (7 of 7 members per deserializers.go's awsRestjson1_deserializeDocumentNodeInfo) is now modeled: addedToClusterTime (approximated as the owning cluster's CreationTime -- this backend doesn't track a broker's individual added-to-cluster time distinct from a later UpdateBrokerCount scale-out, disclosed simplification), brokerNodeInfo (nested NodeBrokerInfo: brokerId as float64/clientSubnet round-robined from the cluster's BrokerNodeGroupInfo.ClientSubnets/currentBrokerSoftwareInfo reusing brokerSoftwareInfoFor -- attachedENIId/clientVpcIpAddress/endpoints left unmodeled, no per-broker network resource concept exists), instanceType (unchanged, was already correct), nodeARN (new, synthesized broker/{clusterArn}/{brokerId} pattern), nodeType (always \"BROKER\", the only real enum value). controllerNodeInfo/zookeeperNodeInfo always nil (this backend only tracks broker-type nodes). Previously: only instanceType (real) and an invented top-level brokerId (json:\"brokerId\", not a real NodeInfo member under any name, deserializers.go silently drops unknown keys via its default case) were emitted -- six of seven real members absent. See TestListNodes_SDKRoundTrip."}
  ListKafkaVersions: {wire: ok, errors: ok, state: ok, persist: n/a}
  GetClusterPolicy: {wire: ok, errors: ok, state: ok, persist: ok, note: "returns currentVersion, a token that changes on every PutClusterPolicy."}
  PutClusterPolicy: {wire: ok, errors: gap, state: ok, persist: ok, note: "ERRORS (found, NOT fixed, error-path sweep 2026-08-29): raises NotFoundException for a missing clusterArn, but PutClusterPolicy's own deserializeOpError models only BadRequestException/ForbiddenException/InternalServerErrorException -- no not-found-shaped exception, unlike its DeleteClusterPolicy/GetClusterPolicy siblings which both model NotFoundException. No confirmed replacement; left per this sweep's restraint rule. currentVersion is checked against the stored policy version when a policy exists (BadRequestException on mismatch; unverified for a first put) and the new version is returned."}
  DeleteClusterPolicy: {wire: ok, errors: ok, state: ok, persist: ok}
  DescribeClusterOperation: {wire: ok, errors: ok, state: ok, persist: ok, note: "2026-08-29: types.ClusterOperationInfo has 12 real members (deserializers.go's awsRestjson1_deserializeDocumentClusterOperationInfo); the domain ClusterOperation struct this op serializes directly modeled only 6 (sourceClusterInfo/targetClusterInfo/operationArn/clusterArn/operationType/operationState). creationTime/endTime/clientRequestId (3 of the missing 6) were structurally absent, not just omitted -- every DescribeClusterOperation/ListClusterOperations call decoded all three as nil on a real client, 100% of the time. Fixed: added and populated at newClusterOperationLocked/AddClusterOperationInternal -- CreationTime/EndTime both use the operation's creation instant (every operation here completes synchronously as UPDATE_COMPLETE, no in-process pending window to distinguish the two), ClientRequestId is a synthesized UUID (server-generated in real MSK; no client-supplied value exists on any Update*/RebootBroker input to thread through instead). errorInfo/operationSteps/vpcConnectionInfo (the remaining 3) stay unmodeled and disclosed: operations here never fail so there's no honest error to report, step-by-step progress isn't tracked, and CreateVpcConnection/DeleteVpcConnection don't create a ClusterOperation record at all in this backend. See TestDescribeClusterOperation_V1_TimesAndClientRequestId."}
  DescribeClusterOperationV2: {wire: ok, errors: ok, state: ok, persist: ok, note: "2026-08-29 (gopherstack-mk3t item 2, fixed): real types.ClusterOperationV2 (10 of 10 members per its deserializer) is genuinely different from V1's ClusterOperationInfo -- no top-level sourceClusterInfo/targetClusterInfo (those nest under provisioned/serverless, each its own type), plus clusterType. This op previously forwarded straight to DescribeClusterOperation and serialized the V1 *ClusterOperation struct verbatim, so a real V2-typed client saw sourceClusterInfo/targetClusterInfo at the wrong (top) level -- decoded as zero values every time, since types.ClusterOperationV2 has no such top-level fields to receive them -- and clusterType was always absent. Fixed: new clusterOperationV2Output wraps source/target under a Provisioned arm (types.ClusterOperationV2Provisioned, 4 of 4 members: operationSteps/vpcConnectionInfo remain unmodeled, same reasons as DescribeClusterOperation above) and resolves clusterType by looking up the owning cluster (falls back to PROVISIONED if the cluster was since deleted -- every operation this backend ever creates targets a provisioned cluster, so serverless is never fabricated). errorInfo also always omitted (never a real error to report). See TestDescribeClusterOperationV2_ProvisionedShape. 2026-09-11: re-verified field-by-field against kafka@v1.57.2 deserializers.go's awsRestjson1_deserializeDocumentClusterOperationV2/awsRestjson1_deserializeDocumentClusterOperationV2Provisioned -- no drift; added TestClusterOperationV2_WireShape asserting the raw body itself carries provisioned and never top-level sourceClusterInfo/targetClusterInfo, confirmed it fails hard against the pre-08-29 shape (reverted in place, re-tested, restored). gopherstack-mk3t item 2 closed."}
  ListClusterOperations: {wire: ok, errors: gap, state: ok, persist: n/a, note: "2026-08-14 (gopherstack-dv4s batch five): verified NOT a candidate for the over-wide List sweep -- real ListClusterOperationsOutput.ClusterOperationInfoList is []types.ClusterOperationInfo, the exact same type DescribeClusterOperationOutput uses (kafka@v1.57.2 api_op_ListClusterOperations.go/api_op_DescribeClusterOperation.go). AWS itself doesn't narrow V1, so reusing *ClusterOperation for both here is correct, unlike V2 below. ERRORS (found, NOT fixed, error-path sweep 2026-08-29): raises NotFoundException for a missing clusterArn via the shared collectClusterChildrenLocked helper, but this op's own deserializeOpError models only BadRequestException/ForbiddenException/InternalServerErrorException/UnauthorizedException, no not-found-shaped exception. No confirmed replacement; left per this sweep's restraint rule."}
  ListClusterOperationsV2: {wire: ok, errors: ok, state: ok, persist: n/a, note: "2026-08-14 (gopherstack-dv4s batch five): FIXED an over-wide leak -- unlike V1, the real API declares a genuinely narrower ClusterOperationV2Summary (clusterArn/clusterType/endTime/operationArn/operationState/operationType/startTime, 7 of 7 members) distinct from ClusterOperationV2. This handler was marshaling the same *ClusterOperation domain struct DescribeClusterOperationV2 uses, leaking sourceClusterInfo/targetClusterInfo wholesale. Now builds a dedicated clusterOperationV2SummaryOutput. 2026-08-23: re-verified gopherstack-mk3t item 1 (Describe/V1 emitting the wrong key clusterOperationArn) -- STALE, already fixed by commit fb80d66c. 2026-08-29: clusterType/startTime/endTime (the 3 members left absent in the 08-14 pass because they weren't tracked) are now populated -- clusterType via the same owning-cluster lookup DescribeClusterOperationV2 uses, startTime/endTime from the ClusterOperation's now-tracked CreationTime/EndTime (see DescribeClusterOperation's note). gopherstack-mk3t items 2 and 3 are both now fixed (see DescribeClusterOperationV2 and ListNodes). See TestListClusterOperationsV2_SummaryShape. 2026-09-11: see also TestClusterOperationV2_WireShape's raw-body check (no top-level sourceClusterInfo/targetClusterInfo)."}
  CreateVpcConnection: {wire: ok, errors: ok, state: ok, persist: ok, note: "field-diffed against api_op_CreateVpcConnection.go this pass: clientSubnets/securityGroups are REQUIRED real-API input fields gopherstack silently dropped entirely (not stored, not echoed back) -- now accepted, stored, and echoed. Fixed CreateVpcConnectionOutput to drop the extra targetClusterArn field the real output does not have and add clientSubnets/securityGroups/creationTime/tags, which it does."}
  DescribeVpcConnection: {wire: ok, errors: ok, state: ok, persist: ok, note: "field-diffed: real DescribeVpcConnectionOutput adds securityGroups/subnets/tags/creationTime on top of the ListVpcConnections item shape -- all four were missing; now a dedicated describeVpcConnectionOutput DTO matches."}
  DeleteVpcConnection: {wire: fixed, errors: ok, state: ok, persist: ok, note: "FIXED (2026-09-12, gopherstack-n3zi slice 35) -- returned an empty body (NoContent) though the real DeleteVpcConnectionOutput carries state/vpcConnectionArn; every real client's response fields came back permanently absent. Now returns {state: \"DELETING\", vpcConnectionArn: <input arn>} -- both values already known, not fabricated."}
  ListClientVpcConnections: {wire: ok, errors: gap, state: ok, persist: n/a, note: "REAL BUG FOUND AND FIXED this pass (was marked wire:ok without ever being field-diffed): response used the wrong envelope key (vpcConnections instead of the real clientVpcConnections) and the wrong item shape (reused the full VpcConnection/targetClusterArn+vpcId shape instead of the real, narrower types.ClientVpcConnection: vpcConnectionArn/authentication/creationTime/owner/state). A real aws-sdk-go-v2 client's ListClientVpcConnections call got an empty list on every call before this fix, regardless of how many client VPC connections actually existed -- complete functional breakage, not a cosmetic field gap. owner is populated from the backend's AccountID as a best-effort placeholder (gopherstack has no cross-account VPC-connection-owner modeling). ERRORS (found, NOT fixed, error-path sweep 2026-08-29): raises NotFoundException for a missing clusterArn via the shared collectClusterChildrenLocked helper, but this op's own deserializeOpError models only BadRequestException/ForbiddenException/InternalServerErrorException/ServiceUnavailableException/UnauthorizedException, no not-found-shaped exception. No confirmed replacement; left per this sweep's restraint rule."}
  CreateReplicator: {wire: ok, errors: ok, state: ok, persist: ok, note: "gap closed: kafkaClusters ([]KafkaCluster: amazonMskCluster+vpcConfig) and replicationInfoList ([]ReplicationInfo: source/target ARN, targetCompressionType, topicReplication, consumerGroupReplication) are now accepted, validated field-for-field against types.KafkaCluster/types.ReplicationInfo, and fully persisted. Not hard-required server-side (real aws-sdk-go-v2 client-side validation middleware never sends a request missing either, so a real client can never trigger a missing-field rejection here) -- see kafka::replicators.go CreateReplicator doc comment. 2026-08-15 (gopherstack-6flj): discarded-input bug found and fixed -- the real, optional CreateReplicatorInput.LogDelivery member (api_op_CreateReplicator.go) was parsed nowhere, silently dropped on every call. Now accepted, stored (Replicator.LogDelivery, deep-cloned), and echoed by DescribeReplicator."}
  DescribeReplicator: {wire: ok, errors: ok, state: ok, persist: ok, note: "now reflects real topology: kafkaClusters as []KafkaClusterDescription with kafkaClusterAlias resolved from the referenced MSK cluster's live ClusterName (falling back to the ARN's trailing resource segment if the cluster doesn't exist in this backend), replicationInfoList as []ReplicationInfoDescription with sourceKafkaClusterAlias/targetKafkaClusterAlias resolved the same way, plus currentVersion/creationTime/replicatorResourceArn/isReplicatorReference/stateInfo/tags. 2026-08-15 (gopherstack-6flj): logDelivery (real DescribeReplicatorOutput member, field-diffed against deserializers.go) added -- see CreateReplicator note."}
  ListReplicators: {wire: ok, errors: ok, state: ok, persist: n/a, note: "now returns real ReplicatorSummary shape: kafkaClustersSummary/replicationInfoSummaryList (alias-only, no VPC config or full replication settings) plus currentVersion/creationTime/replicatorResourceArn."}
  DeleteReplicator: {wire: fixed, errors: ok, state: ok, persist: ok, note: "FIXED (2026-09-12, gopherstack-n3zi slice 35) -- same empty-body bug as DeleteVpcConnection: real DeleteReplicatorOutput carries replicatorArn/replicatorState, response was NoContent. Now returns {replicatorArn: <input arn>, replicatorState: \"DELETING\"}. a currentVersion query value that is not current is BadRequestException."}
  CreateTopic: {wire: ok, errors: fixed, state: ok, persist: ok, note: "gap closed: wire fields reworked to partitionCount/replicationFactor/configs (opaque Base64 string, stored/echoed verbatim, never interpreted) on input and status/topicArn/topicName on output, field-diffed against api_op_CreateTopic.go. topicArn built as arn:{partition}:kafka:{region}:{account}:topic/{clusterName}/{clusterUUID}/{topicName}, reusing the owning cluster's own ARN resource path the way real MSK topic ARNs do. Status is ACTIVE immediately (topic creation has no CREATING-poll protocol exposed by the real API the way cluster creation does); documented simplification. ERRORS FIXED (error-path sweep, 2026-08-29): a duplicate topic name raised the generic ConflictException; CreateTopic's own deserializeOpError also models the specific TopicExistsException, so it now emits that instead. Separately (NOT fixed, reported): CreateTopic raises NotFoundException for a missing clusterArn, but CreateTopic's own switch models no not-found-shaped exception at all (ClusterConnectivityException/ControllerMovedException/GroupSubscribedToTopicException/KafkaRequestException/KafkaTimeoutException/NotControllerException/ReassignmentInProgressException/UnknownTopicOrPartitionException -- none fit 'cluster missing'); left per this sweep's restraint rule since no confirmed replacement exists."}
  DescribeTopic: {wire: ok, errors: ok, state: ok, persist: ok, note: "gap closed: response is configs/partitionCount/replicationFactor/status/topicArn/topicName only (clusterArn, needed internally for the primary key/topicsByCluster index, is intentionally excluded from the wire DTO -- see describeTopicOutputFrom in handler_topics.go)."}
  ListTopics: {wire: ok, errors: gap, state: ok, persist: n/a, note: "gap closed: element shape is now the real, distinct TopicInfo (topicArn/topicName/partitionCount/replicationFactor/outOfSyncReplicaCount -- no configs/status, unlike DescribeTopic). topicNameFilter query param now supported (was silently ignored before). ERRORS (found, NOT fixed, error-path sweep 2026-08-29): raises NotFoundException for a missing clusterArn, but ListTopics's own deserializeOpError models only BadRequestException/ForbiddenException/InternalServerErrorException/ServiceUnavailableException/UnauthorizedException, no not-found-shaped exception. No confirmed replacement; left per this sweep's restraint rule."}
  UpdateTopic: {wire: ok, errors: fixed, state: ok, persist: ok, note: "gap closed: same partitionCount/configs input rework as CreateTopic; response is status/topicArn/topicName only. ERRORS FIXED (error-path sweep, 2026-08-29): an unknown topic name raised the generic NotFoundException; UpdateTopic's own deserializeOpError also models the specific UnknownTopicOrPartitionException (the real Kafka protocol's own name for a missing topic), so it now emits that instead."}
  DeleteTopic: {wire: ok, errors: fixed, state: ok, persist: ok, note: "ERRORS FIXED (error-path sweep, 2026-08-29): an unknown topic name (on a cluster that DOES exist) raised the generic NotFoundException; DeleteTopic's own deserializeOpError also models the specific UnknownTopicOrPartitionException, so it now emits that instead. The missing-cluster case is unchanged (NotFoundException), which DeleteTopic's switch does model."}
  CreateAssessment: {wire: ok, errors: ok, state: ok, persist: ok, note: "POST /v1/clusters/{ClusterArn}/assessments. Scans live cluster and topic state for an UPDATE_BROKER_TYPE change and stores findings; IN_PROGRESS until the lifecycle delay passes. Wire verified against kafka@v1.67.0 schemas.go."}
  DescribeAssessment: {wire: ok, errors: ok, state: ok, persist: ok, note: "GET /v1/clusters/{ClusterArn}/assessments/{AssessmentArn}; summary is returned only once COMPLETE."}
  DeleteAssessment: {wire: ok, errors: ok, state: ok, persist: ok, note: "Removes the assessment and answers DELETING."}
  ListAssessments: {wire: ok, errors: ok, state: ok, persist: ok, note: "assessmentType query filter, maxResults/nextToken paging."}
  ListAssessmentFindings: {wire: ok, errors: ok, state: ok, persist: ok, note: "category and severity query filters validated against the SDK enums; paged."}
  StartTopicReassignment: {wire: ok, errors: ok, state: ok, persist: ok, note: "Include/exclude regex patterns are matched against the cluster's topic names; ReassignmentInProgressException while one is active; clientToken is idempotent."}
  DescribeTopicReassignment: {wire: ok, errors: ok, state: ok, persist: ok, note: "Progress (completedTopics, migratedPartitions) is derived from the clock over the lifecycle delay."}
  StopTopicReassignment: {wire: ok, errors: ok, state: ok, persist: ok, note: "PENDING/IN_PROGRESS goes to STOPPING then STOPPED; progress freezes at the stop time."}
  ListTopicReassignments: {wire: ok, errors: ok, state: ok, persist: ok, note: "statusFilter validated against TopicReassignmentStatus; paged."}
  CreateChannel: {wire: ok, errors: ok, state: ok, persist: ok, note: "new in v1.57. POST /v1/clusters/{ClusterArn}/channels, ClusterArn URI-templated (validated against serializers.go's awsRestjson1_serializeOpCreateChannel/awsRestjson1_serializeOpHttpBindingsCreateChannelInput). Response is channelArn/clusterOperationArn only (awsRestjson1_deserializeOpDocumentCreateChannelOutput). Full required-field validation implemented server-side per validators.go's validateOpCreateChannelInput/validateIcebergDestinationConfiguration/validateS3DestinationConfiguration chains, plus a server-side 'exactly one of s3DestinationConfiguration/icebergDestinationConfiguration' check the client-side validator itself does not enforce (neither field is marked required there) but CreateChannelInput's doc comments describe as mutually exclusive. errCodeLookup covers BadRequestException/ConflictException/ForbiddenException/InternalServerErrorException/NotFoundException/ServiceUnavailableException/TooManyRequestsException/UnauthorizedException per awsRestjson1_deserializeOpErrorCreateChannel."}
  DeleteChannel: {wire: ok, errors: ok, state: ok, persist: ok, note: "new in v1.57. DELETE /v1/clusters/{ClusterArn}/channels/{ChannelArn}, both ARNs URI-templated. Response is channelArn/clusterOperationArn (awsRestjson1_deserializeOpDocumentDeleteChannelOutput). Cluster-scope check: a channelArn that exists under a different clusterArn 404s, matching the cluster-scoped resource model DescribeChannel/UpdateChannel also enforce."}
  DescribeChannel: {wire: ok, errors: ok, state: ok, persist: ok, note: "new in v1.57. GET /v1/clusters/{ClusterArn}/channels/{ChannelArn}. Response field-diffed against awsRestjson1_deserializeOpDocumentDescribeChannelOutput: channelArn/channelName/clusterOperationArn/creationTime/destinationType/encryptionConfiguration/icebergDestinationConfiguration/loggingInfo/s3DestinationConfiguration/stateInfo/status/tags/topicConfigurationList, all field-name-matched including every nested type (Catalog/DeadLetterQueueS3/DestinationTable/PartitionSpec/PartitionSource/RecordConverter/RecordSchema/S3Storage/SchemaEvolution/TableCreation) verified against types.go + their respective serializeDocument*/deserializeDocument* pairs. clusterArn (internal only, load-bearing for the ClusterArn-scope check and channelsByCluster index) is excluded from the wire DTO via describeChannelOutputFrom, the same pattern describeTopicOutputFrom uses for Topic."}
  ListChannels: {wire: ok, errors: ok, state: ok, persist: n/a, note: "new in v1.57. GET /v1/clusters/{ClusterArn}/channels, maxResults/nextToken/topicNameFilter as query params (awsRestjson1_serializeOpHttpBindingsListChannelsInput), reusing the package's existing base64url offset-token pagination helpers (kafkaPageSize/encodeKafkaPageToken/decodeKafkaPageToken). Element shape is the real, distinct types.ChannelInfo (channelArn/channelName/clusterOperationArn/creationTime/destinationType/status only -- no destination-configuration/logging/tags/topicConfigurationList detail), field-diffed against awsRestjson1_deserializeDocumentChannelInfo."}
  UpdateChannel: {wire: ok, errors: ok, state: ok, persist: ok, note: "new in v1.57. PUT /v1/clusters/{ClusterArn}/channels/{ChannelArn}, body is icebergDestinationUpdate/s3DestinationUpdate (mutually exclusive, exactly one required -- api_op_UpdateChannel.go's doc comment: 'You must update the same destination type the channel was created with; the destination type cannot be changed.'). Response is channelArn/clusterOperationArn only. Server-side validation rejects a destination-type mismatch (e.g. s3DestinationUpdate against an ICEBERG channel) with BadRequestException, since neither update field is marked client-side required in validators.go -- only the service, which knows the channel's actual DestinationType, can reject that."}
families:
  channels: {status: ok, note: "New MSK Channels family (aws-sdk-go-v2/service/kafka v1.57, streams an Express cluster topic to S3 or Apache Iceberg): CreateChannel/DeleteChannel/DescribeChannel/ListChannels/UpdateChannel all implemented against real backend state (services/kafka/channels.go), routed under /v1/clusters/{ClusterArn}/channels(/{ChannelArn}) alongside the existing Topic sub-resource (services/kafka/routes.go's parseClusterResourceV1Channels), and persisted through a new channels store.Table + channelsByCluster index (store_setup.go), included automatically in Snapshot/RestoreAll. Unlike Cluster/Configuration/Replicator/VpcConnection, Channel.Tags carries a normal (not json:\"-\") JSON tag, since the real DescribeChannelOutput wire shape genuinely includes tags -- see the Channel doc comment in models.go -- so Channel tags survive a Snapshot/Restore round trip without the persistence gap those four resources have. TagResource/UntagResource/ListTagsForResource (services/kafka/tags.go) were extended to recognize channel ARNs too, since CreateChannel accepts tags at creation and leaving the generic tag ops unable to retag a channel afterward would have been a real, if narrow, regression. See services/kafka/channels_test.go and services/kafka/handler_channels_test.go for full lifecycle, validation-failure, not-found, cross-cluster-scope, and Snapshot/Restore round-trip coverage, driven through the real HTTP wire path/JSON body per services/kafka/handler_channels_test.go's s3ChannelCreateBody helper."}
  cluster_v1_v2_crud: {status: ok, note: "CreateCluster(V2)/DescribeCluster(V2)/ListClusters(V2)/DeleteCluster verified wire-accurate; CREATING->ACTIVE lazy-poll transition confirmed correct"}
  cluster_update_ops: {status: ok, note: "10 Update* ops were 100% unreachable pre-fix (routed under wrong /api/v2/clusters prefix while the real SDK sends them to /v1/clusters/{arn}/...); fixed. CurrentVersion optimistic-lock token now advances on every successful update (see cluster_current_version_advance) -- a second Update* call against the same cluster must fetch the version the first call left behind, matching real MSK; TestClusterOperationTracking_V1 and TestUpdateOpsRequireCurrentVersion cover both the advance and the stale-version rejection."}
  cluster_current_version_advance: {status: ok, note: "Cluster.CurrentVersion (and Replicator.CurrentVersion, same mechanism) now advances via nextVersionToken() on every successful mutating operation (newClusterOperationLocked for clusters; UpdateReplicationInfo for replicators), closing the gap where a second update against the same resource incorrectly succeeded while reusing a stale version."}
  configuration_crud_and_revisions: {status: ok, note: "2026-08-21 (gopherstack-r80d batch 27): fixed required-output-member gaps in the List* ops' domain-struct item shapes (Configuration.CreationTime/LatestRevision, ConfigurationRevision.CreationTime) -- see ListConfigurations/ListConfigurationRevisions op notes."}
  tags: {status: ok}
  scram_secrets: {status: ok}
  vpc_connection: {status: ok, note: "ListClientVpcConnections had a real wire-envelope/shape bug (wrong JSON key + wrong item shape, returning an empty list to every real client) found and fixed this pass despite being marked ok previously -- see the ListClientVpcConnections op note. CreateVpcConnection/DescribeVpcConnection field-diffed and closed (clientSubnets/securityGroups/creationTime were missing). ListVpcConnections and RejectClientVpcConnection route fixes from the prior pass reconfirmed correct."}
  cluster_operations: {status: ok}
  cluster_policy: {status: ok}
  nodes_versions_bootstrap: {status: ok, note: "GetCompatibleKafkaVersions was unreachable pre-fix (wrong nesting); fixed. GetBootstrapBrokers field-diffed this pass (previously only spot-checked, not adversarially verified) -- 4 wrong JSON field names found and fixed, see the op note. ListNodes/ListKafkaVersions verified. 2026-08-22 (gopherstack-35gu): GetCompatibleKafkaVersions' response body shape itself was also wrong (flat []MSKVersion{Version,Status} instead of the real grouped CompatibleKafkaVersion{SourceVersion,TargetVersions[]}) -- see the op note."}
  replicator: {status: ok, note: "full ReplicationInfo/KafkaCluster topology now implemented end-to-end: CreateReplicator accepts and persists kafkaClusters/replicationInfoList; DescribeReplicator/ListReplicators resolve real KafkaClusterAlias/SourceKafkaClusterAlias/TargetKafkaClusterAlias from the live cluster table; UpdateReplicationInfo enforces the real currentVersion/source/target contract against a specific replication flow. See services/kafka/replicators_test.go TestCreateReplicator_TopologyAndAliasResolution and TestUpdateReplicationInfo_Backend."}
  topic: {status: ok, note: "CreateTopic/DescribeTopic/ListTopics/UpdateTopic field-name divergence closed (partitionCount/configs, topicArn/status, distinct TopicInfo list shape). DescribeTopicPartitions now returns the real {nextToken, partitions} shape with synthesized round-robin leader/replica placement. See services/kafka/topics_test.go and services/kafka/handler_topics_test.go."}
gaps: []
  # All 5 gaps from the 2026-07-12 audit (topic field names, DescribeTopicPartitions
  # shape, UpdateReplicationInfo shape, CreateReplicator missing topology fields,
  # Cluster.CurrentVersion never advancing) are closed -- see the op/family notes
  # above for exactly what changed and where. Two NEW real wire bugs were found and
  # fixed while closing out the deferred items below (GetBootstrapBrokers field
  # names, ListClientVpcConnections envelope+shape) plus a missing-required-field
  # gap on CreateVpcConnection/DescribeVpcConnection (clientSubnets/securityGroups).
  #
  # Documented simplifications (not wire-shape gaps -- these are internal-model
  # choices that do not diverge from any real MSK response field or type):
  #   - Topic.Status is always ACTIVE immediately on Create/Update; real MSK's
  #     TopicState enum also has CREATING/UPDATING/DELETING but topic creation
  #     exposes no polling protocol the way cluster creation does, so there is no
  #     externally observable "stuck CREATING" behavior to get wrong.
  #   - DescribeTopicPartitions' Isr is always == Replicas (fully in-sync); this
  #     in-memory emulator has no real per-broker replication lag to diverge from.
  #   - ClientVpcConnection.Owner is populated from the backend's own AccountID as
  #     a best-effort placeholder; gopherstack has no cross-account VPC-connection
  #     ownership model to draw a different value from.
items_still_open:
  - "UpdateSecurity relaunches the docker broker as a fresh container: topics and messages written before the update are lost (BrokerRuntime in broker.go has no volume support, so there is no persistent log dir to carry across the relaunch)"
  - "IAM / resource-policy evaluation: ListGroups, DescribeCluster, DescribeLogDirs and transactional/ACL APIs are not gated by the per-API IAM check; a partially denied multi-topic request is rejected as a whole; denied AlterConfigs/CreatePartitions/DescribeConfigs/OffsetFetch/DescribeGroups/DeleteGroups requests close the connection instead of returning an authorization error; Metadata with a null topic list is not filtered"
structural_gaps:
  - "Docker engine (--kafka-engine=docker) runs ONE single-node KRaft broker per provisioned cluster (apache/kafka 3.9.1); serverless clusters and the MSK Topic API metadata are not backed by a real multi-broker cluster. Clusters with no explicit encryption/auth settings keep the original single plaintext listener; any explicit EncryptionInfo or ClientAuthentication switches to MSK-style listeners (see 2026-10-18 section)."
deferred: []
  # Both prior deferred items are now resolved:
  #   - GetBootstrapBrokers: field-diffed against deserializers.go this pass (see
  #     the op note) -- found and fixed 4 wrong JSON field names.
  #   - ClientVpcConnection accept/reject: verified against the vendored SDK
  #     module directory listing (api_op_*.go for kafka@v1.49.0) -- there is no
  #     AcceptClientVpcConnection (or similarly named) operation in this SDK
  #     version. RejectClientVpcConnection is the only client-VPC-connection
  #     mutation the real API exposes, so gopherstack's coverage is complete.
leaks: {status: clean, note: "no goroutines/timers introduced or found this pass; all new Channels logic (channelARN derivation, deep-clone helpers, destination-update validation) is synchronous, computed under the existing coarse b.mu per call via the new channels store.Table, with no new background work."}
---

## 2026-10-01: optional real broker (docker engine)

`--kafka-engine=docker` (`KAFKA_ENGINE`, default `stub`; the port binds 127.0.0.1 unless `KAFKA_BROKER_HOST` is non-loopback, then all interfaces) starts a pinned `apache/kafka:3.9.1`
KRaft container per provisioned cluster on a free host port (`broker.go`). The cluster is
CREATING until a Kafka ping succeeds, then ACTIVE; a start failure or timeout is FAILED with
`StateInfo` and the container is removed. GetBootstrapBrokers returns only the real
`bootstrapBrokerString` (empty while CREATING); DeleteCluster, Reset, Shutdown and capacity
eviction remove the container. Container IDs and ports are runtime state and are not persisted:
Restore relaunches an empty broker for each restored provisioned cluster (state CREATING again,
topics/messages are lost). Default stub mode is unchanged. Covered by `broker_test.go` (fake
runtime, no Docker) and `lambda.TestMSKESMRealBroker` (Docker).

## Notes

**2026-09-19 (list-summary-shapes sweep, CLEAN -- no bug found):** member-by-member
diffed the 7 census-flagged List ops (ListChannels, ListClusterOperations,
ListClusterOperationsV2, ListClusters, ListNodes, ListReplicators, ListTopics)
against their real SDK item types via `cmd/structfielddiff`. All 7 already
emit the exact real shape: ListClusters/ListClusterOperations correctly reuse
the same full type Describe uses (the real SDK has no narrower Summary for
either); ListClusterOperationsV2's `clusterOperationV2SummaryOutput` (7/7
members), ListChannels' `channelInfoOutput` (6/6), ListNodes' `NodeInfo`
(7/7), ListReplicators' `replicatorSummaryOutput` (9/9), and ListTopics'
`topicInfoOutput` (5/5) all match their real narrow Summary types exactly, no
leaks or gaps.

**2026-08-22 (gopherstack-35gu): GetCompatibleKafkaVersions returned the
wrong item shape entirely.** Filed during the zquj keycheck sweep as
structural (not a tag fix): the real
`GetCompatibleKafkaVersionsOutput.CompatibleKafkaVersions` is
`[]types.CompatibleKafkaVersion{SourceVersion *string, TargetVersions
[]string}` (`types/types.go:576`), and the deserializer keys on
`"sourceVersion"`/`"targetVersions"` (`deserializers.go:15252`,
`awsRestjson1_deserializeDocumentCompatibleKafkaVersion`) -- grouped by the
version being upgraded FROM, with the list of versions upgradeable TO.
gopherstack's `Backend.GetCompatibleKafkaVersions` (`nodes.go`) instead
returned a flat `[]*MSKVersion{Version, Status}`: neither the field names nor
the shape (flat vs. grouped) matched, so every real client decoded
`compatibleKafkaVersions` as an empty list regardless of what the backend
computed.

Fixed: added a new `CompatibleKafkaVersion{SourceVersion, TargetVersions}`
model type (`models.go`), changed `Backend.GetCompatibleKafkaVersions`'s
return type (interface signature change in `interfaces.go`) to
`[]*CompatibleKafkaVersion`, and now returns a single-element slice grouping
the cluster's current `KafkaVersion` as `SourceVersion` with the
KRaft-or-ZooKeeper-appropriate target list as `TargetVersions`. This value is
computed on the fly from `Cluster.KafkaVersion` at call time -- it is not
part of the persisted `backendSnapshot` (confirmed absent from
`persistence.go`), so no snapshot version bump applies.

Proven end-to-end via a real `aws-sdk-go-v2` kafka client
(`TestGetCompatibleKafkaVersions_SDKRoundTrip`,
`services/kafka/handler_nodes_test.go`): CreateCluster with a known
KafkaVersion, then GetCompatibleKafkaVersions, asserting
`CompatibleKafkaVersions[0].SourceVersion`/`TargetVersions` decode non-nil
and correct. Hand-reverted (`nodes.go`/`models.go`/`interfaces.go`/
`handler_nodes.go` restored from `git show HEAD:...`) and confirmed the
package fails to *compile* against the new test (the old `MSKVersion` type
has neither field the test needs) -- the strongest possible confirmation
that this is a structural gap, not a value bug; restored, md5sum
byte-identical.

Two existing backend-level tests
(`TestGetCompatibleKafkaVersions_KRaftOnly`,
`TestGetCompatibleKafkaVersions_ZooKeeperNoKRaft`) asserted the old flat
`[]*MSKVersion` shape directly (`v.Version` per element); both corrected to
the new grouped shape (`groups[0].SourceVersion`/`TargetVersions`).

**2026-08-21 (gopherstack-r80d batch 27, required-output-member sweep):**
Module confirmed as `aws-sdk-go-v2/service/kafka@v1.57.2` directly (no
`dirModuleOverride` entry; only one `kafka` directory/module exists in this
repo, no `kafkaconnect`/near-name sibling to confuse it with). `git status`
clean for `services/kafka/` before starting.

`cmd/requiredoutputfields` flags 9 required fields across 4 ops, all the
Channel family: `CreateChannel`/`DeleteChannel`/`UpdateChannel` (`ChannelArn`,
`*string`) and `DescribeChannel` (`ChannelArn`/`ChannelName`/`CreationTime`/
`DestinationType`/`Status`/`TopicConfigurationList`). Independently
reproduced via a fresh `go/parser` AST walk (scratch tool, not committed)
with zero disagreement.

**Channel family: 0 bugs, 1 candidate rejected.** `ChannelArn`/`ChannelName`/
`DestinationType`/`Status`/`TopicConfigurationList` all carry no `omitempty`
in `describeChannelOutput`/`channelOperationOutput` (`handler_channels.go`)
-- always emitted regardless of value. `CreationTime` (`*time.Time` in the
SDK, provable) IS tagged `omitempty` here and looked like a live candidate,
but is **disqualified under the "populated on every write path" ground**:
`CreateChannel` (`channels.go:77`) always sets it via
`time.Now().UTC().Format(time.RFC3339)`, `cloneChannel` (`channels.go:372`)
always preserves it, and `UpdateChannel` mutates through `cloneChannel` too
-- there is no code path that ever persists a `Channel` with an empty
`CreationTime`, so the `omitempty` tag is structurally dead, not a live gap.
The one path that *does* construct a zero-`CreationTime` `Channel`
(`DeleteChannel`'s return value, `channels.go:236`) is never rendered
through `describeChannelOutput` -- `handleDeleteChannel` uses the separate
`channelOperationOutput` shape, which has no `CreationTime` field at all.
Looked one level deeper via `ListChannels`' `types.ChannelInfo` item shape
(0 required fields at `ListChannelsOutput`'s own op level, but `ChannelInfo`
itself requires the same 5 members as `DescribeChannelOutput`) -- same
conclusion: `channelInfoOutput.CreationTime` is also `omitempty` but also
always populated by the same `Channel`-store invariant.

**Configuration family: 2 bugs found and fixed, both "member with no struct
field at all" (not merely `omitempty`).** Unlike the Channel family, this
family's op-level Output structs (`CreateConfigurationOutput`,
`DescribeConfigurationOutput`, `DescribeConfigurationRevisionOutput`,
`UpdateConfigurationOutput`) mark **zero** members required in the real SDK
-- Smithy leaves them all optional at that op's own level, confirmed by
reading each `api_op_*.go` directly, so those four ops are out of this bug
class's scope entirely regardless of what gopherstack does. But
`ListConfigurationsOutput.Configurations` is typed `[]types.Configuration`
and `ListConfigurationRevisionsOutput.Revisions` is `[]types.ConfigurationRevision`
-- the real domain structs, marshaled directly by gopherstack's handlers,
not a per-op DTO -- and those domain structs *do* carry real required
members (`types.Configuration`: `Arn`/`CreationTime`/`Description`/
`KafkaVersions`/`LatestRevision`/`Name`/`State`; `types.ConfigurationRevision`:
`CreationTime`/`Revision`), invisible to the flat per-op scan since the
wrapping `Configurations`/`Revisions` fields themselves aren't required.
gopherstack's `Configuration`/`ConfigurationRevision` models had no
`CreationTime` or `LatestRevision` field **at all** (not an `omitempty`
choice -- structurally absent, the same class as a prior pass's iam
`JobCompletionDate` finding), so both `List*` ops omitted these unconditionally,
on every call, not as an edge case. Fixed: added both fields to the models,
populated at `CreateConfiguration`/`UpdateConfiguration`/
`AddConfigurationInternal` and threaded through a new shared `revisionOf`
helper so `DescribeConfigurationRevision`/`ListConfigurationRevisions` stay
consistent with the owning `Configuration`'s own timestamp (this backend
already documented a "single revision" simplification predating this fix;
not expanded here). `State` (`ConfigurationState`, non-pointer enum) was
also structurally absent and fixed alongside for correctness, but is **not**
counted as a proven bug: a non-pointer enum's omitted-vs-zero-value states
decode identically to a real client, so no test distinguishes them (same
provability rule the campaign has applied throughout). `Description`
(`*string`, required, reachably empty since `CreateConfigurationInput.Description`
is optional) had its `omitempty` tag removed too, so the key is always
present per the "required-but-inapplicable means present-and-empty"
convention. Both counted fixes proven via real `aws-sdk-go-v2/service/kafka`
client round trips (`configuration_field_fixes_test.go`:
`TestListConfigurations_RequiredFields`, `TestListConfigurationRevisions_CreationTime`),
hand-reverted against `git show HEAD:services/kafka/{models,configurations}.go`
(confirmed both tests fail against the pre-fix code), restored, md5sum-verified
byte-identical. No exported function signatures changed (only new fields on
existing exported structs); `go build ./...`, `go vet -tags e2e ./...`, and
`go vet -tags integration ./...` all clean repo-wide.

**2026-08-15 (gopherstack-6flj wrapper-key sweep):** kafka was already
heavily audited under other issue classes (h910, jqh2, dv4s, mk3t) with
almost every op marked `wire: ok` and "field-diffed" -- but no dedicated
6flj-class pass had re-verified the Cluster family specifically against the
real deserializer's own case list, and it turned out the prior confidence
was wrong. Fresh per-field diff of `ClusterInfo`/`Cluster`(V2 top)/
`Provisioned` against `kafka@v1.57.2` deserializers.go found:

- **Fabricated members** (invented, not in the real type at all): top-level
  `kafkaVersion`/`configurationInfo` on `ClusterInfo` (DescribeCluster/
  ListClusters), and `configurationInfo`/`kafkaVersion`/`state` on
  `Provisioned` (DescribeClusterV2/ListClustersV2's nested arm). All five
  removed. Harmless to a real client (unknown JSON keys are ignored), but
  still wrong -- confirmed via the real `ClusterInfo`/`Provisioned`
  deserializer switches, which have no such cases.
- **Real fields, but they belong on a different type**: `configurationInfo`/
  `kafkaVersion` genuinely exist on the real API -- as members of
  `MutableClusterInfo` (used by `ClusterOperationInfo`'s
  `sourceClusterInfo`/`targetClusterInfo`, i.e. the operation-tracking family,
  not `ClusterInfo`/`Provisioned`). gopherstack's `MutableClusterInfo`/
  `ClusterOperation` types don't model `configurationInfo`/`kafkaVersion`
  either, and the family already carries a disclosed, deliberately-deferred
  note about a wider `ClusterOperation`/V2 remodel (see
  `clusterOperationV2SummaryOutput`'s doc comment on the `operationArn` vs
  `clusterOperationArn` key bug). Relocating these two fields there is left
  disclosed, not fixed, to avoid conflating with that already-tracked larger
  gap.
- **Backend-tracked but never emitted** (layer 3): `storageMode`/
  `creationTime` on `ClusterInfo`; `activeOperationArn`/`creationTime`/
  `stateInfo` on the V2 top-level `Cluster` (all already correctly emitted
  by the V1 sibling, a "one sibling correct beside the broken one" case).
  `Cluster.CreationTime` was also discovered to never actually be *set*
  anywhere (always `""`) despite having a real field/tag -- fixed at
  `CreateCluster`/`CreateClusterV2`/`CreateServerlessCluster`/
  `AddClusterInternal`, matching the `time.Now().UTC().Format(time.RFC3339)`
  pattern already used for Configuration/Replicator/VpcConnection/Channel.
- **Missing real fields, fixed via an existing synthesis precedent**:
  `zookeeperConnectStringTls` (V1) and `zookeeperConnectString`/
  `zookeeperConnectStringTls` (V2 Provisioned, which had neither) -- extends
  the pre-existing `zookeeperConnectStringFor` synthetic-ARN-derived helper
  (already a documented simplification, not new fabrication) to the TLS port
  (2182, vs the existing 2181 plaintext) and to the V2 response, which never
  had it wired at all.
- **Discarded input** (6th instance of this bug class across the campaign,
  after apigatewayv2/ce/vpclattice/emr(x2)): `CreateReplicatorInput`'s real,
  optional `LogDelivery` member (`ReplicatorLogDelivery.CloudWatchLogs`/
  `Firehose`/`S3`) was parsed nowhere -- silently dropped on every call, not
  stored, not echoed by `DescribeReplicator` (whose real output also carries
  it). Fixed: accepted, stored (`Replicator.LogDelivery`, deep-cloned via a
  new `cloneLogDelivery`), and echoed. Reused the existing `CloudWatchLogs`/
  `Firehose`/`S3Logs` types as-is -- their wire field names are identical to
  the real `ReplicatorCloudWatchLogs`/`ReplicatorFirehose`/`ReplicatorS3`.
- **Ratifying test found and fixed**: `TestUpdateClusterConfiguration_V2Path`
  asserted `provisioned["configurationInfo"]["arn"]` as the correct shape --
  a raw-body test that only passed because the handler and the test agreed
  on the fabricated field. Rewritten to assert the field is genuinely absent
  (`assert.NotContains`), with the persisted-configuration behavior itself
  still covered by the sibling domain-level tests
  (`TestUpdateClusterConfiguration_PersistsConfig`/`_HTTP`).
- **Spot-checked clean** (per-field diffed against the real deserializer,
  no changes needed): Topics family (`DescribeTopic`/`ListTopics`/
  `topicInfoOutput` match `types.TopicInfo`/`DescribeTopicOutput` exactly),
  `ListKafkaVersions`/`ListNodes` (their `nextToken`
  pagination member was unmodeled here; fixed 2026-10-05, see Notes). `ListNodes`' pre-existing "wire: partial" note
  (see `ops.ListNodes`, filed under gopherstack-mk3t) was re-confirmed still
  accurate and is not duplicated here.

9 real-aws-sdk-go-v2-client tests added (`services/kafka/cluster_field_fixes_test.go`
x4, `services/kafka/replicator_log_delivery_test.go` x1) plus the 1 ratifying
test rewrite, covering every fix above except `ActiveOperationArn` (never set
to a non-empty value anywhere in this backend, matching the pre-existing
`CreationTime` gap it was found alongside -- fixed to propagate whatever the
backend has, but genuinely untestable for a non-empty value without also
inventing when an operation becomes "active," which is out of this sweep's
scope). Every fix hand-reverted individually (no git, per this session's hard
no-git-mutation constraint), confirmed to fail with the exact predicted
symptom (quoted in the PR/commit), then restored and diffed byte-identical
against the pre-revert file. Protocol reconfirmed `awsRestjson1_`,
case-sensitive (all `EqualFold` hits in `deserializers.go` are `errorCode`
matching or NaN/Infinity float parsing, none in a body-field switch); dead-
deserializer trap checked and does not apply (`HandleDeserialize` calls
`awsRestjson1_deserializeOpDocument<Op>Output` directly, confirmed for
`ListClustersV2`). Phantom-op check: all ops in `GetSupportedOperations`
correspond to a real `api_op_*.go` file in kafka@v1.57.2; none missing.
Gates (build/vet/`-race`/`go fix -diff`/golangci-lint 0 issues incl.
`fieldalignment`, no cyclop/gocyclo/gocognit/funlen nolints) all green for
`services/kafka` and `go test -race ./pkgs/...`.

**2026-08-13 (gopherstack-jqh2 pass 3):** re-extracted all 64 ops' real
method+path directly from `kafka@v1.57.2` serializers.go and drove them
through `ExtractOperation` via the new `handler_sdk_route_table_test.go`
(`TestExtractOperation_SDKRouteTable`, one subtest per op, `t.Parallel()`).
All 64 resolved correctly, including the singular/plural
`/v1/vpc-connection` vs `/v1/vpc-connections` split and every
suffix-discriminated collision (`/nodes` vs `/nodes/{count,storage,type}`,
`/scram-secrets` POST/PATCH/GET). Also spot-checked with a real
slash-embedded MSK cluster ARN (`arn:aws:kafka:...:cluster/name/uuid-1`) on
four representative ops to confirm the string-suffix-based parser (not
segment-count-based) handles embedded slashes correctly — it does. No
pre-existing table existed to check, and no new routing bugs found. This
test is now the permanent regression guard for route-table drift.

Kafka (MSK) is restjson1, with request paths split across four independent
roots: `/v1/clusters/...` (legacy "V1" surface -- also where **every** cluster
Update* op actually lives), `/api/v2/clusters/...` ("V2" surface -- only
Create/Describe/List/ListOperations, no updates), `/replication/v1/replicators/...`,
and `/v1/configurations/...` + `/v1/tags/{arn}` + `/v1/vpc-connection(s)` +
`/v1/kafka-versions` + `/v1/compatible-kafka-versions` as flat top-level roots.

### This pass: SDK bump to v1.57.2 exposed a new Channels family

`aws-sdk-go-v2/service/kafka` v1.49.0 -> v1.57.2 added a fifth resource
family, Channels (streams an MSK Express cluster topic to Amazon S3 or Apache
Iceberg), which made `TestSDKCompleteness` fail: `CreateChannel`,
`DeleteChannel`, `DescribeChannel`, `ListChannels`, `UpdateChannel` all
implement real backend state (`services/kafka/channels.go`), routed under the
existing `/v1/clusters/{ClusterArn}/channels(/{ChannelArn})` prefix as a
sibling of the Topic sub-resource (`services/kafka/routes.go`'s new
`parseClusterResourceV1Channels`, checked before the generic
Describe/DeleteCluster fallback the same way `parseClusterResourceV1Topics`
already is). Every field name, HTTP method, URI path, and error-code switch
was verified against the vendored `aws-sdk-go-v2/service/kafka@v1.57.2`
module's `api_op_*Channel*.go`, `serializers.go`, `deserializers.go`, and
`validators.go` (`$(go env GOMODCACHE)/github.com/aws/aws-sdk-go-v2/service/kafka@v1.57.2`).

Two path segments deserve a specific callout: `DeleteChannel`/
`DescribeChannel`/`UpdateChannel` URI-template **both** `{ClusterArn}` and
`{ChannelArn}` on the same path
(`/v1/clusters/{ClusterArn}/channels/{ChannelArn}`) -- unlike every other
nested-ARN case in this file (topics, VPC connections), where only one side
of the path is an ARN. The real SDK's `httpbinding.Encoder.SetURI` percent-
encodes any `/` inside either ARN, so both ARNs arrive at the server as
opaque, slash-free segments before `parseClusterResourceV1`'s single
`url.PathUnescape(remainder)` call runs -- splitting on the literal
`"/channels/"` marker is therefore unambiguous, the same reasoning that
already justifies `"/topics/"` splitting for `parseClusterResourceV1Topics`.

`Channel.Tags` is the one resource field in this file that intentionally
breaks the `json:"-"` convention every other MSK resource
(Cluster/Configuration/Replicator/VpcConnection) uses for `Tags`: those four
resources' real `Describe*Output` never embeds tags (fetched separately via
`ListTagsForResource`), but `DescribeChannelOutput`'s wire shape genuinely
includes a `"tags"` key (field-diffed against
`awsRestjson1_deserializeOpDocumentDescribeChannelOutput`). Tagging
`Channel.Tags` with `json:"-"` to match the other four would have been a wire
bug, not consistency; it uses a normal `json:"tags,omitempty"` tag instead,
which also means Channel tags survive a Snapshot/Restore round trip without
the `fixNilTags` persistence gap the other four have (though `fixNilTags`
still guards the narrower zero-tags-omitted-by-`omitempty` case, see
`persistence.go`). `TagResource`/`UntagResource`/`GetTags`
(`services/kafka/tags.go`) were extended to recognize channel ARNs alongside
the existing four, since `CreateChannel` accepts tags at creation and leaving
the generic tag ops unable to retag a channel afterward would have been a
real functional gap, not just a documentation one.

See `services/kafka/channels_test.go` (backend-level lifecycle, validation
failures, not-found, cross-cluster-scope, tag lifecycle, Snapshot/Restore
round trip) and `services/kafka/handler_channels_test.go` (the same lifecycle
driven through the real HTTP wire path and JSON body, plus pagination and
invalid-body handling) for coverage.

### Prior pass: closing the topic/replicator field-name gaps + two new wire bugs

The 2026-07-12 audit fixed route-matcher bugs but left five real gaps and two
deferred items. This pass closed all of them:

- **Topic family** (`CreateTopic`/`DescribeTopic`/`ListTopics`/`UpdateTopic`/
  `DescribeTopicPartitions`): `services/kafka/models.go`'s `Topic` struct now
  matches `DescribeTopicOutput` field-for-field (`configs`/`partitionCount`/
  `replicationFactor`/`status`/`topicArn`/`topicName`); `ClusterArn` stays on
  the struct (required for the primary key and `topicsByCluster` index -- see
  the "ClusterArn json tag" trap below) but is excluded from the wire DTO
  built in `handler_topics.go`. `ListTopics` uses the real, smaller
  `TopicInfo` shape. `DescribeTopicPartitions` synthesizes per-partition
  leader/replica placement from the cluster's broker count.
- **Replicator family**: `CreateReplicator` now accepts and persists
  `kafkaClusters`/`replicationInfoList` (new `KafkaClusterConfig`/
  `ReplicationInfoConfig`/`TopicReplicationConfig`/
  `ConsumerGroupReplicationConfig` model types in `models.go`).
  `DescribeReplicator`/`ListReplicators` resolve `KafkaClusterAlias`/
  `SourceKafkaClusterAlias`/`TargetKafkaClusterAlias` from the live cluster
  table (`InMemoryBackend.clusterAliasForArn`), matching how real MSK derives
  these aliases from the referenced cluster's actual name rather than storing
  them at creation time. `UpdateReplicationInfo` now requires
  `currentVersion`/`sourceKafkaClusterArn`/`targetKafkaClusterArn` and mutates
  the matching flow, with a real optimistic-lock version check.
- **Cluster/Replicator CurrentVersion advancement**: `nextVersionToken()`
  (`store.go`) generates a new 14-char opaque token on every successful
  mutating operation (`newClusterOperationLocked` for clusters,
  `UpdateReplicationInfo` for replicators), so a second update against the
  same resource must supply the version the first update left behind --
  matching real MSK's optimistic-lock contract instead of letting a client
  reuse a stale version indefinitely.
- **GetBootstrapBrokers** (closing the first deferred item): field-diffed
  against `deserializers.go`'s
  `awsRestjson1_deserializeOpDocumentGetBootstrapBrokersOutput` switch and
  found 4 wrong JSON field names in `getBootstrapBrokersOutput`
  (`handler_clusters.go`) -- `bootstrapBrokerStringTlsPublic` should be
  `bootstrapBrokerStringPublicTls` (real MSK puts "Public" *before* the
  auth-method suffix), same for the SASL/SCRAM and SASL/IAM public variants,
  plus `bootstrapBrokerStringVpcConnectivityTLS` had the wrong casing
  (`...VpcConnectivityTls`, lowercase `ls`). A real SDK client's JSON
  unmarshal silently drops any key it doesn't recognize, so all four fields
  were unreachable by a real `aws-sdk-go-v2` client before this fix, despite
  the op being marked `wire: ok`.
- **ClientVpcConnection accept/reject** (closing the second deferred item):
  confirmed via the vendored SDK module's file listing
  (`aws-sdk-go-v2/service/kafka@v1.49.0`, `api_op_*.go`) that no
  `AcceptClientVpcConnection` operation exists in this SDK version --
  `RejectClientVpcConnection` is the only client-VPC-connection mutation the
  real API exposes, so no additional op needed implementing.
- **New bug found while investigating the above**: `ListClientVpcConnections`
  was reusing `ListVpcConnections`' response shape (`{"vpcConnections": [...]}`
  of full `VpcConnection` items) instead of the real, distinct
  `{"clientVpcConnections": [...]}` of narrower `ClientVpcConnection` items
  (`vpcConnectionArn`/`authentication`/`creationTime`/`owner`/`state` --
  no `targetClusterArn`/`vpcId`). A real client got an **empty list on every
  call**, regardless of how many client VPC connections existed, since the
  envelope key never matched. Fixed with a dedicated
  `listClientVpcConnectionsOutput`/`clientVpcConnectionOutput` DTO pair in
  `handler_vpc_connections.go`.
- **New gap found**: `CreateVpcConnection`'s real input requires
  `clientSubnets`/`securityGroups` (`api_op_CreateVpcConnection.go`);
  gopherstack silently dropped both. Now accepted, stored on `VpcConnection`,
  and echoed back by `CreateVpcConnection`/`DescribeVpcConnection`.
  `CreateVpcConnectionOutput` also incorrectly echoed `targetClusterArn`
  (the real output doesn't have it) and was missing `creationTime`/`tags`.

### The route-matcher bug from the prior pass (2026-07-12, unchanged)

Every one of the 10 cluster Update* operations (UpdateBrokerCount,
UpdateBrokerStorage, UpdateBrokerType, UpdateClusterConfiguration,
UpdateClusterKafkaVersion, UpdateConnectivity, UpdateMonitoring,
UpdateRebalancing, UpdateSecurity, UpdateStorage) was routed under
`/api/v2/clusters/{ClusterArn}/<suffix>`. The real aws-sdk-go-v2 serializers
(verified directly against `serializers.go` in the vendored SDK module) send
every one of these to `/v1/clusters/{ClusterArn}/<suffix>` instead -- the V2
surface only has DescribeClusterV2/ListClustersV2/ListClusterOperationsV2.
This meant a real SDK client calling e.g. `UpdateBrokerCount` would 404
every time, no matter what gopherstack's handler/backend implementation did
(and the backend implementation was in fact correct -- this was purely a
route-matcher bug, not a stub). `UpdateSecurity` additionally uses PATCH, not
PUT, on the real API; gopherstack had it under a PUT-only map.

Five more independent route-matcher bugs of the same shape were found:
`RejectClientVpcConnection` (wrong path shape entirely --
`/reject-client-vpc-connection/{arn}` doesn't exist; real path is
`/v1/clusters/{arn}/client-vpc-connection` with the target ARN in the JSON
body, not the path), `ListVpcConnections` (real root is the *plural*
`/v1/vpc-connections`, distinct from the singular `/v1/vpc-connection` used by
Create/Describe/Delete -- gopherstack only recognized the singular for both),
`GetCompatibleKafkaVersions` (real path is the flat top-level
`/v1/compatible-kafka-versions?clusterArn=...`, not nested under
`/v1/clusters/{arn}/...`), `DescribeTopicPartitions` (real suffix is
`/topics/{topicName}/partitions`, nested under `/topics`; gopherstack looked
for a sibling `/topic-partitions/{topicName}`), and `UpdateReplicationInfo`
(the real path is `.../replicators/{arn}/replication-info`; gopherstack's
parser accepted any PUT to `.../replicators/{arn}` but never stripped the
`/replication-info` suffix, so the "ARN" it extracted always had that literal
suffix glued onto it, guaranteeing an ErrNotFound on every real call).

All six are fixed under `services/kafka/handler.go`'s path-parsing functions
only; no backend.go changes were needed since the backend implementations
were already real (state-mutating, not stubs) -- they were simply
unreachable. Regression coverage lives in `services/kafka/routes_test.go`,
driven through the full `Handler()`/`RouteMatcher()` stack (not direct
handler calls) per the parity route-matcher-check protocol.

### Traps for the next auditor

- `/v1/vpc-connection` (singular, POST only) vs `/v1/vpc-connections` (plural,
  GET only) are two *separate* roots on the real API, not a
  trailing-slash/pluralization quirk -- don't "fix" this back to one root.
- `/v1/clusters/{arn}/storage` (UpdateStorage) is a *suffix* of
  `/v1/clusters/{arn}/nodes/storage` (UpdateBrokerStorage) --
  `parseClusterResourceV1BrokerUpdates` (checks the `/nodes/...` suffixes)
  MUST run before `parseClusterResourceV1ClusterUpdates` (checks the bare
  `/storage` suffix) or `strings.HasSuffix` will misroute broker-storage
  updates to UpdateStorage.
- Persistence (`Snapshot`/`Restore`) delegation from `Handler` to
  `InMemoryBackend` was already correctly wired (`services/kafka/persistence.go`
  lines ~172-180) -- checked per the silent-unregistration bug class, no issue
  found.
- **`json:"-"` on a field that also drives a persistence primary key or
  secondary index is a live bug, not just a wire-purity nicety.** This pass
  briefly introduced exactly this bug on `Topic.ClusterArn` (tagged `json:"-"`
  to keep it out of the `DescribeTopic` response, matching the real wire
  shape) and caught it via `TestBackend_SnapshotRestoreFullState`: after any
  Snapshot->Restore round-trip, every topic's `ClusterArn` silently reverted
  to `""`, which is fed into both `topicKeyFn` (the primary key) and
  `topicClusterIndexKeyFn` (the `topicsByCluster` index) -- so `DescribeTopic`
  and `ListTopics` both failed to find any restored topic by its real
  `clusterArn`. The fix: keep `ClusterArn` on the persisted struct with a real
  JSON tag, and build a dedicated response DTO (`describeTopicOutputFrom`)
  that omits it, instead of tagging the model field itself `json:"-"`. Same
  principle already applies (correctly) to `Tags` on
  Cluster/Configuration/Replicator/VpcConnection, which is a documented,
  *intentional* exception: `Tags` drives no key/index anywhere, so `json:"-"`
  there only costs a known, separately-tracked persistence gap (tags don't
  survive Restore), not a functional lookup break.
- `Cluster.CurrentVersion`/`Replicator.CurrentVersion` now change on every
  successful update (see `cluster_current_version_advance`). Tests that issue
  two sequential updates against the *same* cluster/replicator in one test
  case must re-fetch the version between calls (via Describe) rather than
  reusing `DefaultClusterVersion`/the value captured at creation --
  `TestClusterOperationTracking_V1` needed exactly this fix this pass.
- **A confident wrong comment is worse than no comment** -- `UpdateRebalancing`
  carried "AWS MSK exposes no per-field rebalancing configuration to persist"
  next to code that dropped `CurrentVersion`/`Rebalancing.Status`, when
  `types.Rebalancing.Status` is a real, persistable field (gopherstack-h910).
  The comment read as a verified fact and stopped this bug from being caught
  earlier. Don't trust an existing comment's premise over reading the pinned
  SDK's own struct.

**2026-08-29 (wire-key sweep, gopherstack-6flj/21my class, verifying
gopherstack-mk3t):** Write-only-state sweep of the Cluster/ClusterOperation/
Nodes families, member counts derived from each type's own deserializer case
list rather than a prior pass's hand-built list (see the databrew
JobRun/ValidationConfigurations lesson this method exists to catch).

- gopherstack-mk3t item 1 (wrong `clusterOperationArn` key): confirmed STALE,
  already fixed by commit fb80d66c.
- gopherstack-mk3t item 2 (V2 cluster-operation shape reuses V1's): CONFIRMED
  and FIXED -- see DescribeClusterOperationV2/ListClusterOperationsV2 notes
  above.
- gopherstack-mk3t item 3 (ListNodes' BrokerNode missing six NodeInfo
  members): CONFIRMED and FIXED -- see ListNodes note above.
- New bugs found beyond mk3t's list, by reading each shape's own deserializer
  rather than trusting "wire: ok": CreateCluster/CreateClusterV2 silently
  dropped 7 of their real optional members entirely (never parsed, not just
  never stored) -- discarded input, the read side (DescribeCluster) was
  already correct, so the bug was invisible to any check that only reads
  responses. ClusterOperationInfo was missing half its real members
  (creationTime/endTime/clientRequestId structurally absent as Go fields, not
  just omitted). CurrentBrokerSoftwareInfo modeled 1 of 3 real members.
- Not reached this pass: Configuration/Topic/Replicator/Channel/VpcConnection/
  ScramSecret/ClusterPolicy families -- PARITY.md already documents recent
  (2026-08-21/22) field-diffed "gap closed" passes for these with specific
  SDK line references, and this session's time budget went to the
  Cluster/ClusterOperation/Nodes families named in the mk3t lead instead of
  re-verifying already-recent work.

**2026-08-30 (negative-continuation-token sweep)**: `handler.go`'s `decodeKafkaPageToken`
JSON-decoded a base64url token's `{"o": int}` payload and returned the offset verbatim,
including a negative one; all 8 call sites (`handler_clusters.go` x2, `handler_channels.go`,
`handler_configurations.go` x2, `handler_topics.go` x2, `handler_replicators.go`) only clamp
the upper bound via `min(offset, len(all))`, which does not catch a negative offset, so
`all[offset:]` panicked given a token encoding `{"o":-5}`. Fixed at the decode site:
`decodeKafkaPageToken` now returns 0 for a negative offset, matching its existing
malformed-JSON/malformed-base64 handling, so all 8 callers inherit the fix. No existing test
file covered a hostile `nextToken` for any of these listings before this pass.

Proof: `TestListClusters_NegativeOffsetToken` (`handler_clusters_test.go`) confirmed
panicking pre-fix, passes now. Gates: `go build ./services/kafka/...`, `go vet
./services/kafka/...`, `go test -race -count=1 ./services/kafka/...`, `golangci-lint run
./services/kafka/...` (0 issues). Work left uncommitted per this pass's instructions.

## 2026-09-12 (gopherstack-n3zi: typed-client coverage)

`realclient_cluster_ops_test.go` added: 9 subtests driving all 34
previously typed-coverage-blind ops (30/64 -> 64/64) through the real
aws-sdk-go-v2 client -- cluster update ops (RebootBroker/UpdateBrokerStorage/
UpdateBrokerType/UpdateClusterConfiguration/UpdateClusterKafkaVersion/
UpdateConnectivity/UpdateMonitoring/UpdateSecurity), cluster listing v2 and
operations (ListClustersV2/ListClusterOperations), configuration update and
revision (UpdateConfiguration/DescribeConfigurationRevision), cluster policy
(PutClusterPolicy/GetClusterPolicy/DeleteClusterPolicy), scram secrets
(BatchAssociateScramSecret/BatchDisassociateScramSecret/ListScramSecrets),
topics (DescribeTopic/DescribeTopicPartitions/ListTopics), replicator
(DeleteReplicator/ListReplicators/UpdateReplicationInfo), VPC connections
(DeleteVpcConnection/DescribeVpcConnection/ListVpcConnections/
ListClientVpcConnections/RejectClientVpcConnection), channels
(CreateChannel/DeleteChannel/DescribeChannel/ListChannels/UpdateChannel).

Four real bugs found and fixed, every one caught only by asserting on the
decoded typed-client value:

1. **`DeleteReplicator`/`DeleteVpcConnection` returned an empty body**
   (handler_replicators.go/handler_vpc_connections.go) -- both real outputs
   (`DeleteReplicatorOutput`/`DeleteVpcConnectionOutput`) carry the resource's
   ARN and a transitional state, but both handlers called `c.NoContent(200)`,
   so every real client's response fields came back permanently absent.
   Fixed: both now return `{arn: <input arn>, state: "DELETING"}` -- both
   values already known from the request/this backend's synchronous-delete
   convention, not fabricated.
2. **`UpdateConfiguration`/`CreateConfiguration`/`DescribeConfiguration`'s
   shared local wire struct omitted `LatestRevision.CreationTime` entirely**
   (handler_configurations.go) -- `types.ConfigurationRevision.CreationTime`
   is a real *required* member (types.go:653), but the local
   `configurationRevision` struct only had `Description`/`Revision`. Every
   real client's `LatestRevision.CreationTime` came back nil despite this
   backend already tracking `Configuration.CreationTime`. Fixed by adding the
   field and populating it at all three call sites -- found while testing
   `UpdateConfiguration` (this slice's target op), fixed as a side effect for
   `CreateConfiguration`/`DescribeConfiguration` too (not independently
   proven for those, per this campaign's usual side-effect-fix convention).
3. **`DescribeConfigurationRevision` marshaled the persisted model directly,
   using the wrong wire key** (handler_configurations.go/models.go) --
   `DescribeConfigurationRevisionOutput`'s real key is `"arn"`
   (deserializers.go:4297), but the handler returned
   `*ConfigurationRevision` as-is, whose on-disk/wire tag is
   `"configurationArn"` (shared with the unrelated
   `ListConfigurationRevisions` item shape, `types.ConfigurationRevision`,
   which has no ARN member at all). Every real client's `Arn` came back
   empty. Fixed by building a dedicated `describeConfigurationRevisionOutput`
   wire-only struct (keyed `"arn"`) for this one op instead of renaming the
   persisted model's tag -- renaming it directly would have silently dropped
   the field from every existing on-disk snapshot on restore (confirmed by
   `TestSnapshotVersionGuard` catching the first attempt at this fix), the
   same "tag rename = destructive" case
   `pkgs/persistence/snapshotversion_guard_test.go`'s own doc comment
   describes.

No accept-and-drop findings beyond ones already disclosed in
`items_still_open`.

Gates: `go build ./...` (whole module) clean. `go vet ./services/kafka/...`
clean. `go test -race -count=1 ./services/kafka/...` and
`./pkgs/persistence/...` both `ok`, including
`TestSnapshotVersionGuard` (confirms the `describeConfigurationRevisionOutput`
fix above did not change `backendSnapshot`'s on-disk shape). `golangci-lint
run --new-from-rev=HEAD ./services/kafka/...` 0 issues. No version bump;
`pkgs/persistence/testdata/snapshot_inventory.json` unaffected for this
service. `cmd/paritylint` re-verified 0 missing-items-still-open FAIL.

## 2026-10-04 (gopherstack-jrfzw multi-region)

Audited for region isolation: same-named resources in two regions coexist and list per region; no code change. Proof: `TestRegionIsolation/kafka`.

## 2026-10-05 (reqfielddiff tier-2 pagination)

ListNodes, ListKafkaVersions, ListScramSecrets, ListVpcConnections, ListClientVpcConnections, ListClusterOperations and ListClusterOperationsV2 now honour maxResults/nextToken (`kafkaPage`, handler_paging.go) and ListReplicators applies ReplicatorNameFilter as a name prefix (api_op_ListReplicators.go:40). Proof: `TestList_HonoursMaxResultsAndNextToken`, `TestListReplicators_NameFilterIsPrefix`. Supersedes the earlier "nextToken unmodeled" disclosure for ListKafkaVersions/ListNodes.

## 2026-10-05 (gopherstack-uox6 pass 5, value semantics)

UpdateConfiguration creates a new revision (LatestRevision, ListConfigurationRevisions and DescribeConfigurationRevision keep history); CreateCluster stores EnhancedMonitoring DEFAULT and BrokerAZDistribution DEFAULT when omitted (types.BrokerNodeGroupInfo).

## 2026-10-10 realism pass

Bare NotFound/Conflict errors now carry a descriptive message; cluster names (1-64, alnum/-/_), Kafka version format and `kafka.`/`express.` instance types are validated; maxResults must be 1..100; node ARNs are `broker/<name>/<uuid>/<id>`. Left lenient: broker-count vs subnet-count multiple (many fixtures), Kafka version catalog membership, and invalid nextToken restarting at page one (asserted by existing tests). Proof: `TestSDK_CreateClusterValidation`, `TestSDK_ErrorMessagesAreDescriptive`, `TestSDK_ListNodesARNShape`, `TestSDK_ListClustersMaxResultsBounds`.

## 2026-10-12 deep realism pass

GetBootstrapBrokers returns one `b-N.<name>.<id>.c2.kafka.<region>.amazonaws.com:<port>` entry per broker (follows UpdateBrokerCount) and honours EncryptionInTransit.ClientBroker (default TLS: no plaintext string; TLS_PLAINTEXT: both); serverless clusters return only `BootstrapBrokerStringSaslIam`. Batch(Dis)AssociateScramSecret echo `clusterArn`. New `SetLifecycleDelay`/`SetClock`: with a non-zero delay a new cluster reports CREATING and every update operation reports UPDATE_IN_PROGRESS + cluster UPDATING (ActiveOperationArn set) before UPDATE_COMPLETE; default `0s` is unchanged. Wiring needed in internal/app/lifecycle.go: a `Kafka` LifecycleSettings field and `bk.SetLifecycleDelay(l.effective(l.Kafka))` for `*kafkabackend.InMemoryBackend`. Tests: bootstrap_brokers_flow_test.go, lifecycle_flow_sdk_test.go, scram_flow_sdk_test.go.

Not verifiable from the pinned SDK (left lenient): UpdateBrokerCount decreases, per-secret `UnprocessedScramSecrets` error codes / `AmazonMSK_` prefix and existence checks, rejecting updates while UPDATING, configuration property validation.

## 2026-10-18 (gopherstack-49qct.20 client authentication)

Docker engine brokers now honour the cluster's EncryptionInfo and ClientAuthentication (broker.go, broker_plan.go).

- Listeners follow the client-broker mode and auth settings: PLAINTEXT, TLS (SSL, PEM keystore signed by the engine CA from pkgs/devtls, mounted read-only), SASL_SSL SCRAM-SHA-512, and SASL IAM. Each gets its own published host port; a loopback-only ADMIN listener is used for readiness probing and SCRAM administration. Clusters with neither setting keep the legacy single plaintext listener (existing consumers such as Lambda MSK mappings are unchanged).
- GetBootstrapBrokers on a docker-backed cluster returns the real `host:port` for each enabled mode (`bootstrapBrokerString`, `...Tls`, `...SaslScram`, `...SaslIam`), empty until the broker is reachable. The broker CA is served at `/_gopherstack/kafka/ca.pem`; `--persist` keeps it under `<data>/kafka-ca`.
- SCRAM: BatchAssociateScramSecret reads each secret from the emulator's Secrets Manager (JSON `username`/`password`), rejects names without the `AmazonMSK_` prefix (`InvalidSecret`) and missing secrets (`SecretNotFound`) as per-secret ScramSecretError entries, and creates/removes the SCRAM-SHA-512 users on the live broker via the Kafka admin API (AlterUserScramCredentials). Disassociate removes them; users are also applied when the broker becomes ACTIVE. Metadata-only mode is unchanged. The ScramSecretError code strings are best-effort: AWS does not publish the vocabulary.
- IAM: apache/kafka cannot speak AWS_MSK_IAM, so gopherstack runs a TLS SASL proxy (iam_proxy.go) in front of a SASL/PLAIN-only internal listener. The proxy relays ApiVersions, answers SaslHandshake/SaslAuthenticate for `AWS_MSK_IAM`, verifies the SigV4 payload (version 2020_10_22, service `kafka-cluster`, action `kafka-cluster:Connect`) against emulator IAM users or STS sessions (iam_auth.go), optionally evaluating policies when `--enforce-iam` is on, then authenticates upstream with a per-broker random credential and splices bytes. Real clients derive the region from the broker hostname; against a loopback endpoint set `AWS_REGION`.
- Proof: `TestBroker_ClientAuthenticationDocker` (real broker, franz-go SCRAM and IAM clients over TLS, wrong credentials rejected, disassociate revokes access; skips without docker), `TestAuthenticateIAMPayload`, `TestBroker_ScramSecretsSyncToBroker`, `TestBroker_SecureSpecAndEndpoints`, `TestPlanListeners`.

## 2026-10-19 (gopherstack-49qct.38 MSK follow-ups)

- UpdateSecurity on a docker-backed cluster detaches the running broker and launches a new one from the updated EncryptionInfo/ClientAuthentication (security_update.go). The cluster reports UPDATING with `ActiveOperationArn` set and the UPDATE_SECURITY operation stays UPDATE_IN_PROGRESS until the new broker answers, then ACTIVE / UPDATE_COMPLETE; a failed relaunch yields FAILED / UPDATE_FAILED. Topics are not carried over (listed in `items_still_open`). Metadata-only clusters keep the instant-complete behaviour.
- Mutual TLS: `tls.enabled` with a non-empty `certificateAuthorityArnList` sets `ssl.client.auth=required` on the TLS listener (`requested` when `unauthenticated` is also enabled) and mounts a PEM truststore. CA certificates come from `SetClientCAResolver`; the app wires it to the ACM PCA emulator (`CertificatePEMForARN`: CA certificate plus chain, unknown or certificate-less CAs fail the launch with FAILED/BROKER_START_FAILED). Without a resolver the broker trusts only the engine CA. TLS auth with no CA list stays server-TLS only.
- Per-API IAM (iam_gate.go, iam_actions.go, iam_replies.go): with `--enforce-iam` the AWS_MSK_IAM proxy parses each request after authentication and evaluates `kafka-cluster:*` actions against the caller's policies on cluster, topic, group and transactional-id ARNs (`arn:aws:kafka:<region>:<acct>:topic/<cluster>/<uuid>/<topic>`). Gated: Produce/WriteData, Fetch/ReadData, Metadata and ListOffsets/DescribeTopic, CreateTopics/CreateTopic, DeleteTopics/DeleteTopic, CreatePartitions/AlterTopic, InitProducerId/WriteDataIdempotently (AlterTransactionalId for transactional ids), Join/Sync/Heartbeat/LeaveGroup and OffsetCommit/AlterGroup (+ReadData), OffsetFetch and DescribeGroups/DescribeGroup, DeleteGroups/DeleteGroup, Describe/Alter(Incremental)Configs dynamic-configuration actions. Denials answer with TOPIC_AUTHORIZATION_FAILED, GROUP_AUTHORIZATION_FAILED, CLUSTER_AUTHORIZATION_FAILED or TRANSACTIONAL_ID_AUTHORIZATION_FAILED, in order with upstream responses. The proxy caps Produce and Fetch (v12) and OffsetCommit (v9) in the ApiVersions response because newer versions address topics by ID, which cannot be mapped to policy ARNs.
- Lambda: `MSKConnectionResolver` (services/lambda) lets the poller dial TLS and SASL/SCRAM clusters; the SCRAM credential is read from the secret named by the mapping's `SASL_SCRAM_512_AUTH` SourceAccessConfiguration through the cluster's SCRAM resolver. `InMemoryBackend.ClientEndpointFor` picks plaintext, then SCRAM, then server-TLS.
- Not done: Connect IAM jar, Connect TLS test and capacity scaling (services/kafkaconnect, tracked on gopherstack-49qct.38).
- Proof: `TestUpdateSecurity_RelaunchesBroker`, `TestBroker_MutualTLS`, `TestBroker_UpdateSecurityEnablesMutualTLSDocker` (real broker, client certificate accepted, no certificate rejected), `TestBroker_IAMPerAPIActionsDocker`, `TestGate_*`, `TestCapVersions`, `TestMSKESMUsesSecureConnection`, `TestCertificatePEMForARN`.

## Emulator choices where the vendor is silent

- Lambda MSK event source mappings dial plaintext, server-TLS, SASL/SCRAM, AWS_MSK_IAM (the function execution role, re-issued before expiry) and mutual-TLS clusters (client certificate and key from the CLIENT_CERTIFICATE_TLS_AUTH secret, JSON {"certificate","privateKey"}); the secret layout is not published, so it is the emulator's choice. A cluster offering IAM is dialled with IAM before server-TLS.

## Assessments and topic reassignments (emulator choices where the vendor is silent)

- Assessment and operation ARNs reuse the cluster path: `...:assessment/{name}/{uuid}/{id}` and `...:topic-reassignment/{name}/{uuid}/{id}` (the SDK documents no format).
- The scan is deterministic over stored state: not-ACTIVE cluster (ERROR), same target type (INFO), Standard/Express family switch (WARNING), topics with replication factor below 2 (ERROR), and partitions per broker above the size's recommended limit (WARNING). ERROR findings set hasBlockingFindings.
- ListAssessmentFindings on an assessment that is still IN_PROGRESS answers ConflictException.
- Both families settle instantly at lifecycle delay 0 and otherwise follow the cluster lifecycle delay; a reassignment never FAILS, so DescribeTopicReassignment never returns errorInfo.
- StartTopicReassignment accepts a target instance type that is the cluster's current type or one it was moved away from by UpdateBrokerType (the emulator has no mixed-mode node groups); patterns are anchored full-name regular expressions.
