---
# PARITY MANIFEST SCHEMA — copy to services/<svc>/PARITY.md, fill, keep updated.
# Purpose: record audit state so the NEXT audit diffs the delta instead of rescanning.
# Re-audit protocol: `git diff <last_audit_commit>..HEAD -- services/<svc>/` for local drift,
# AND check the SDK module for ops added since sdk_version. Only audit changed/new surface;
# trust rows marked ok whose files are unchanged since last_audit_commit.
service: neptune
sdk_module: aws-sdk-go-v2/service/neptune@v1.56.1
last_audit_commit: 0c1472972  # 2026-09-24 lakeformation-appsync-neptune-and-athena terraform coverage; prior: 064cc837d
last_audit_date: 2026-10-12  # prior: 2026-09-17
overall: A            # every previously-open gap this pass either genuinely fixed or re-verified as correct-as-is
                      # 2026-09-11 (gopherstack-jd33, both follow-up items closed): (1) the parameter
                      # catalog's "8-parameter representative approximation" deferred note is retired --
                      # neptuneClusterParameterCatalog/neptuneInstanceParameterCatalog (parameter_catalog.go)
                      # now transcribe AWS's actually-documented catalog verbatim from
                      # https://docs.aws.amazon.com/neptune/latest/userguide/parameters.html (fetched
                      # 2026-09-11): 13 cluster-level parameters (12 live + the still-documented deprecated
                      # neptune_enforce_ssl) and 4 instance-level parameters, as two genuinely separate
                      # catalogs instead of one 8-parameter list shared by both scopes (a real bug: e.g.
                      # neptune_streams is cluster-only and neptune_result_cache/UndoLogPurgeConfig are
                      # instance-only in real Neptune, but the old shared catalog let either scope modify
                      # the other's parameters). Also fixed two real validation gaps found while rebuilding
                      # the catalog: neptune_query_timeout and neptune_result_cache were modeled as
                      # ApplyType=dynamic, but parameters.html states both are static ("This parameter is
                      # static" under each one's own heading, and parameter-groups.html's blanket rule that
                      # only neptune_enable_slow_query_log/neptune_slow_query_log_threshold are the dynamic
                      # exceptions) -- ApplyMethod=immediate on either now correctly rejects. And
                      # Modify(DBCluster)ParameterGroup never checked a value against its parameter's
                      # documented AllowedValues at all (only name/modifiability), so e.g.
                      # neptune_result_cache=5 was silently stored -- validateParameterValue now enforces
                      # both enum (comma-list) and numeric-range ("min-max") AllowedValues forms, still
                      # under the existing InvalidParameterValue code (ModifyDBParameterGroup/
                      # ModifyDBClusterParameterGroup's declared error sets -- deserializers.go:6239/5849 --
                      # only name DBParameterGroupNotFound and InvalidDBParameterGroupState as typed faults,
                      # so a bad name or bad value both fall through to the generic-error path, matching the
                      # pre-existing convention). Parameter group families verified against
                      # https://docs.aws.amazon.com/neptune/latest/userguide/parameter-groups.html: added
                      # pgFamilyNeptune1 ("neptune1" -- for engine versions prior to 1.2.0.0) alongside the
                      # existing neptune1.2/1.3/1.4, though this backend's static engine-version catalog
                      # never models a version below 1.2.0.0 so no modeled cluster/instance defaults to it.
                      # Disclosed, not modeled: neptune_lookup_cache's documented default-flip to "1" when
                      # an R5d instance joins the cluster (this backend's override store isn't keyed by
                      # instance class). (2) GlobalCluster Failover/Switchover to an unresolvable
                      # TargetDbClusterIdentifier was a silent no-op (and, if resolvable to some real but
                      # unattached cluster, silently attached it as a surprise new writer) -- both
                      # operations' declared error sets are identical (DBClusterNotFoundFault,
                      # GlobalClusterNotFoundFault, InvalidDBClusterStateFault,
                      # InvalidGlobalClusterStateFault; verified against
                      # awsAwsquery_deserializeOpErrorFailoverGlobalCluster/...Switchover...,
                      # deserializers.go:5338/8147) and TargetDbClusterIdentifier's own doc comment names it
                      # "the secondary Neptune DB cluster" to promote. promoteGlobalClusterWriter now
                      # rejects: a target resolving to no DB cluster this backend tracks at all ->
                      # DBClusterNotFoundFault; a real cluster that is not a member of the named global
                      # cluster, or is already its writer -> InvalidDBClusterStateFault. The "no join-global-
                      # cluster op" limitation the original follow-up cited was already fixed in the
                      # 2026-08-29 pass below (CreateDBCluster's GlobalClusterIdentifier member registers
                      # real membership), so this pass only needed to make Failover/Switchover actually
                      # enforce membership against that already-real state rather than also building the
                      # join path. See parameter_catalog_test.go
                      # (TestParameterValueStore_DisallowedValueRejected,
                      # TestParameterValueStore_CrossScopeParameterRejected,
                      # TestDescribeEngineDefaultParameters_ReturnsCatalog),
                      # handler_global_clusters_test.go
                      # (TestGlobalCluster_FailoverGlobalCluster_UnknownTargetRejected,
                      # TestGlobalCluster_FailoverGlobalCluster_AlreadyPrimaryRejected), and the new
                      # handler_parameter_catalog_sdk_test.go / handler_global_cluster_failover_sdk_test.go
                      # (real aws-sdk-go-v2 client round-trips, including typed-fault assertions via
                      # errors.As(*types.DBClusterNotFoundFault)/(*types.InvalidDBClusterStateFault)).
                      # 2026-09-07 (gopherstack-qdqg): xmlDBInstance emitted DBSubnetGroup as a bare <DBSubnetGroup>name</DBSubnetGroup> string (the follow-up flagged by the 2026-09-07 gopherstack-ucus entry below), but types.DBInstance.DBSubnetGroup (neptune@v1.48.4 types/types.go:690) is a *types.DBSubnetGroup struct, unlike types.DBCluster.DBSubnetGroup (types/types.go:165), which really is a bare *string -- verified against both the type declarations and each type's deserializer (DBInstance's reads a nested DBSubnetGroup element via awsAwsquery_deserializeDocumentDBSubnetGroup, deserializers.go:16439; DBCluster's reads DBSubnetGroup as a scalar decoder.Value(), deserializers.go:11784 region). Fixed by resolving the instance's stored subnet-group name against the existing subnet-group store and rendering it with the same toXMLSubnetGroup helper the subnet-group endpoints already use, instead of duplicating the shape. Populated from real state: DBSubnetGroupName/DBSubnetGroupArn/DBSubnetGroupDescription/VpcId/SubnetGroupStatus, and Subnets>Subnet>SubnetIdentifier (one per stored subnet ID). Left unpopulated for lack of a source, same as the pre-existing subnet-group endpoints: Subnet.SubnetAvailabilityZone, Subnet.SubnetStatus, and DBSubnetGroup.SupportedNetworkTypes (this backend tracks subnets as opaque ID strings only, no AZ/CIDR data -- see the DBSubnetGroup gaps entry). DBCluster's own bare-string DBSubnetGroup emission was verified correct as-is and deliberately left untouched. See TestHandler_DescribeDBInstances_DBSubnetGroupShape (new) and TestHandler_DescribeDBClusters_DBSubnetGroupStaysBareString (new guard, passes both before and after this fix by design); TestHandler_CreateDBInstance_DBSubnetGroupName's two subtests asserting the old bare-string shape were corrected to assert the new nested shape (strengthened, not weakened -- they now fail against a bare string same as before, and additionally fail against an unpopulated/wrongly-shaped nested element).
                      # 2026-09-04 (gopherstack-12v delete-precondition sweep): swept all 9 Delete* ops against their SDK doc comments. Two real missing-precondition bugs found and fixed: (1) DeleteDBInstance never enforced DeletionProtection -- the field was entirely unmodeled on DBInstance (zero references anywhere), despite being a real member of types.DBInstance/CreateDBInstanceInput/ModifyDBInstanceInput (neptune@v1.48.4 types/types.go:705, "The instance can't be deleted when deletion protection is enabled") and named explicitly in DeleteDBInstance's own doc comment ("or if it has deletion protection enabled"); now modeled end-to-end (Create/Modify/Delete/wire) and enforced with the same ErrInvalidDBInstanceStateFault the sibling only-instance-in-cluster check already used. (2) DeleteGlobalCluster never inspected GlobalClusterMembers at all, despite its own doc comment ("The primary and all secondary clusters must already be detached or deleted first") and DeleteGlobalCluster's own deserializer modeling InvalidGlobalClusterStateFault as a typed error for this exact op -- now rejects deletion while members remain attached. Fixing (2) surfaced a real ghost-row bug as a direct consequence: DeleteDBCluster never cleared a departing member's entry from its global cluster's GlobalClusterMembers list (only RemoveFromGlobalCluster did), so a member cluster deleted directly (not via RemoveFromGlobalCluster) would have permanently blocked its global cluster from ever being deleted after fix (2) landed -- fixed via new detachDeletedClusterFromGlobalCluster, justified directly by the same doc sentence ("detached OR deleted" names deletion as a sufficient alternative to detaching). Separately, a tag-store ghost-row sweep (Create*/AddTagsToResource vs Delete* symmetry, same bug class as the pre-existing DBCluster/DBClusterParameterGroup/DBSubnetGroup/DBClusterSnapshot cascade-clean convention) found DeleteDBParameterGroup, DeleteDBClusterEndpoint, DeleteEventSubscription, and DeleteGlobalCluster all left their resource's tags behind on delete -- all four Create their resource with a deterministic (name-derived) ARN and support AddTagsToResource at create time, so a resource recreated under the same identifier would silently inherit the deleted resource's tags; all four fixed. DeleteDBClusterSnapshot's documented "must be in the available state" precondition was checked and found unenforceable-as-a-bug: every snapshot this backend ever creates is set to "available" synchronously and no code path ever assigns any other status, so the precondition can never actually fire -- same class of reasoning as the existing RebootDBInstance note (a synchronous emulator collapsing an async AWS status window). Not fixed, disclosed as a gap: CreateDBInstanceInput carries a real, optional DBSubnetGroupName member ("A DB subnet group to associate with this DB instance", api_op_CreateDBInstance.go:130) independent from the parent cluster's, but the handler never parses it (DBInstance.DBSubnetGroupName is only ever inherited from the cluster at create time) -- a discarded-parameter bug, not a delete-precondition bug, out of scope for this pass's focus; DeleteDBSubnetGroup's existing in-use check (against clusters, not instances) is a reasonable proxy given that gap, not a bug in its own right. See TestHandler_DeleteDBInstance_DeletionProtectionEnabled, TestDeleteGlobalCluster_MembersAttachedRoundTrip, TestDeleteGlobalCluster_MemberDeletedDirectlyRoundTrip, TestDelete_NoGhostTags.
                      # 2026-07-31 (browser parity pass): RouteMatcher checked only the User-Agent header for the "api/neptune" marker, which a browser cannot set (Fetch spec forbids scripts from setting User-Agent) -- the AWS SDK for JavaScript in a browser puts its SDK identification in X-Amz-User-Agent instead, so every browser dashboard Neptune request (@aws-sdk/client-neptune) fell through unmatched. Also confirmed the marker itself needed case-insensitive matching: the JS SDK's serviceId-derived marker is "api/Neptune" (PascalCase), not aws-sdk-go-v2's lowercase "api/neptune". Fixed via the new pkgs/service.MatchesUserAgentMarker helper, shared with the identical bug class fixed the same pass in mediastoredata/docdb/appsync. Grade held at A: fixed, not deferred.
                      # 2026-08-11 (gopherstack-gt9o NetworkType pass): closed the recorded NetworkType/SupportedNetworkTypes/NetworkTypeNotSupportedFault gap. NetworkType threaded end-to-end for DBCluster (CreateDBCluster/ModifyDBCluster input, IPV4 default, Describe echo) and DBInstance (inherited from parent cluster at create time, no input member of its own -- verified absent from CreateDBInstanceInput/ModifyDBInstanceInput). SupportedNetworkTypes modeled on DBSubnetGroup/OrderableDBInstanceOption but deliberately left empty (no CIDR data to derive it honestly) and NetworkTypeNotSupportedFault deliberately left unwired (no state to detect the real trigger condition) -- see gaps below for the reasoning on both. Snapshot version constant unchanged (1); additive omitempty fields only.
# Per-op or per-op-family status. Values: ok | partial | gap | deferred.
# wire=response/request shape vs SDK; errors=code+HTTP status; state=real mutate/read; persist=in backendSnapshot.
families:
  DBCluster: {wire: ok, errors: ok, state: ok, persist: ok, note: "ClusterCreateTime was hardcoded to a fixed 2024-01-01 literal for every cluster (fixed: real timestamp per creation, including restore paths which previously omitted it and DBClusterResourceID entirely). FailoverDBCluster was a disguised no-op (fixed: real writer/reader promotion via DBClusterMembers.IsClusterWriter, with TargetDBInstanceIdentifier support and InvalidDBClusterStateFault when no reader exists). PromoteReadReplicaDBCluster re-verified this pass against the SDK: its own doc comment on both the operation and its DBClusterIdentifier field says 'Not supported.' -- gopherstack's describe-only echo (no state mutation) is therefore the CORRECT behavior for a genuinely-unsupported op, not a stub; reclassified from gap to ok. NetworkType FIXED this pass: gained on CreateDBCluster/ModifyDBCluster input (neptune@v1.48.4 api_op_CreateDBCluster.go:171/api_op_ModifyDBCluster.go:136, plain *string wire member 'NetworkType') and echoed on Describe; unspecified-on-create defaults to IPV4 per the SDK's documented default (api_op_CreateDBCluster.go:161), matching real AWS always answering a concrete value. Accepted as any string, not validated against IPV4/DUAL (no smithy enum backs it). 2026-08-29 (write-only-state sweep): member-count check against types.DBCluster's own deserializer (awsAwsquery_deserializeDocumentDBCluster, 44 of 44 members enumerated) found GlobalClusterIdentifier -- a real DBCluster response member -- was completely unmodeled: zero struct field, so DescribeDBClusters could never echo it even though the GlobalCluster family already tracks membership relations on the other side (global_clusters.go's own doc comment even names this exact gap: 'real Neptune clusters join via CreateDBCluster's GlobalClusterIdentifier at creation time, which this backend does not model'). Worse, CreateDBClusterInput's real, optional GlobalClusterIdentifier member (api_op_CreateDBCluster.go:129) was entirely unparsed by CreateDBCluster -- discarded input, not just a missing echo. Fixed: DBCluster gained the field (json/xml GlobalClusterIdentifier,omitempty); CreateDBCluster now parses it, requires the named global cluster to already exist (GlobalClusterNotFound otherwise), and attaches the new cluster as a member (writer if the global cluster has no members yet, reader otherwise) via new attachClusterToGlobalClusterLocked. Reciprocal fixes to the write side found by the same sweep: CreateGlobalCluster's SourceDBClusterIdentifier path set the GlobalCluster's own member list but never the source DBCluster's new field (fixed); promoteGlobalClusterWriter's attach-an-unresolved-but-real-cluster path (Failover/SwitchoverGlobalCluster) had the same gap (fixed); RemoveFromGlobalCluster/DeleteGlobalCluster never cleared the field on departing/deleted members (fixed, via new clusterByARNLocked/clusterIdentifierFromARN ARN-to-cluster resolution). See TestCreateDBCluster_JoinsExistingGlobalCluster, TestCreateDBCluster_JoinNonexistentGlobalCluster, TestCreateGlobalCluster_WithSource_SetsMemberClusterField, TestRemoveFromGlobalCluster_ClearsMemberClusterField (wire_field_fixes_test.go). EngineMode (accepted on CreateDBCluster's opts and echoed on every DBCluster response) is NOT a real member of types.DBCluster or CreateDBClusterInput at all under any name (zero grep hits in types.go/api_op_CreateDBCluster.go/api_op_ModifyDBCluster.go) -- an invented field, but DORMANT: no real typed client can ever populate the request side (the field doesn't exist on CreateDBClusterInput to set), and an unrecognized response element is silently skipped by the real XML deserializer's default case, so it costs nothing to a real caller. Not removed this pass (unreachable, and removing it risks disturbing internal test helpers/AddClusterInternal that may reference it) -- flagged here rather than fixed. FIXED 2026-09-04 (gopherstack-12v): DeleteDBCluster never removed a departing global-cluster member from its global cluster's GlobalClusterMembers list (only RemoveFromGlobalCluster did) -- see the top-level 2026-09-04 note above. FIXED 2026-09-17 (gopherstack-xhu2t): DBInstanceParameterGroupName now propagates to every member instance's DBParameterGroupName; ApplyImmediately now read for wire-declaration parity (always-immediate simplification)."}
  DBInstance: {wire: ok, errors: ok, state: ok, persist: ok, note: "InstanceCreateTime field was entirely absent from the model/wire shape (fixed: added and populated on create). RebootDBInstance intentionally stays a state-preserving op (matches AWS's eventual-consistency behavior for reboot; DescribeDBInstances shows 'available' immediately either way). NetworkType FIXED this pass: CreateDBInstanceInput/ModifyDBInstanceInput carry no NetworkType member of their own (verified against the SDK -- absent from both input structs), matching the doc comment on DBInstance.NetworkType ('Inherited from the DB cluster'); now captured from the parent cluster's NetworkType at instance-create time and echoed on Describe. CreateDBInstance FIXED this pass (gopherstack-uhsb): Engine is a required CreateDBInstanceInput member documented 'Valid Values: neptune', but the handler never read it at all -- any value silently had zero effect since the backend hardcodes DBInstance.Engine to \"neptune\" regardless. Rather than continuing to ignore the field, an explicit Engine value that isn't \"neptune\" is now rejected with InvalidParameterValue (no typed exception exists for this in CreateDBInstance's error switch, so it falls through to the same generic-error path every other unmodeled InvalidParameterValue case already uses) -- same reasoning as the elasticache ApplyImmediately=false precedent: validating and rejecting the one AWS-documented illegal case is more faithful than silently accepting anything. Engine omitted or \"neptune\" is unaffected. FIXED 2026-09-04 (gopherstack-12v): DeletionProtection was entirely unmodeled and unenforced on DeleteDBInstance -- see the top-level 2026-09-04 note above. FIXED 2026-09-07 (gopherstack-qdqg): DBSubnetGroup was emitted as a bare string on every op returning a DBInstance -- see the top-level 2026-09-07 note above. FIXED 2026-09-17 (gopherstack-xhu2t): BackupRetentionPeriod/VpcSecurityGroups now inherited from the parent cluster (like NetworkType); DBSecurityGroups/MonitoringInterval/MonitoringRoleArn/Iops/DBPortNumber now real, tracked fields on Create/Modify. KmsKeyId verified correct-as-is (never populated by real AWS either, see items_still_open)."}
  DBClusterParameterGroup: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED 2026-09-04 (gopherstack-12v): ModifyDBClusterParameterGroup/ResetDBClusterParameterGroup were disguised no-ops -- they validated the group and the Parameters.Parameter.N.* the real client sends, then discarded every value, so DescribeDBClusterParameters always answered empty regardless of what was 'set'. Added a real per-group ParameterValue override store (parameter_catalog.go), enforcing the real static-parameter/pending-reboot ApplyMethod rule and the non-modifiable-parameter rule, with ResetAllParameters and per-parameter reset both wired to real state. DescribeEngineDefaultClusterParameters now returns that catalog instead of an always-empty list. Delete cascades the override store (no ghost rows). REBUILT 2026-09-11 (gopherstack-jd33): the catalog is now neptuneClusterParameterCatalog's 13 documented cluster-level parameters (parameters.html, fetched 2026-09-11) -- neptune_enable_audit_log, neptune_enable_slow_query_log, neptune_slow_query_log_threshold, neptune_lab_mode, neptune_query_timeout, neptune_streams, neptune_streams_expiry_days, neptune_lookup_cache, neptune_autoscaling_config, neptune_ml_iam_role, neptune_ml_endpoint, neptune_enable_inline_server_generated_edge_id, plus the still-documented-but-deprecated neptune_enforce_ssl -- replacing the old 8-parameter approximation shared with DBParameterGroup. ApplyType corrected to match the doc's blanket static/dynamic rule (only neptune_enable_slow_query_log/neptune_slow_query_log_threshold are dynamic; everything else, including neptune_query_timeout, is static). Modify now also enforces each parameter's documented AllowedValues (enum or numeric range), not just name/modifiability -- previously e.g. neptune_streams_expiry_days=999 was silently accepted. See the top-level 2026-09-11 note above."}
  DBParameterGroup: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED 2026-09-04 (gopherstack-12v): same disguised-no-op fix as DBClusterParameterGroup (see that entry); DeleteDBParameterGroup also left its tag-store entry behind on delete (ghost row) -- see the top-level 2026-09-04 note above. REBUILT 2026-09-11 (gopherstack-jd33): now backed by its own neptuneInstanceParameterCatalog -- the 4 documented instance-level parameters (parameters.html): neptune_dfe_query_engine, neptune_query_timeout, neptune_result_cache, UndoLogPurgeConfig -- genuinely independent from DBClusterParameterGroup's catalog (previously both scopes shared one 8-parameter list, so e.g. cluster-only neptune_streams could be 'set' through a DB parameter group). neptune_result_cache corrected from an invented ENABLED/DISABLED|dynamic shape to the documented 0/1|static shape. AllowedValues now enforced on Modify (see the top-level 2026-09-11 note above)."}
  DBSubnetGroup: {wire: ok, errors: ok, state: ok, persist: ok, note: "SupportedNetworkTypes modeled (real StringList wire shape) but never populated -- see the gaps entry below for why."}
  ClusterSnapshot: {wire: ok, errors: ok, state: ok, persist: ok, note: "Multiple real bugs fixed this pass: (1) SnapshotCreateTime/ClusterCreateTime fields were entirely absent from the model; (2) CopyDBClusterSnapshot silently dropped Port/AllocatedStorage/KmsKeyID/IAMDatabaseAuthenticationEnabled/PercentProgress instead of copying them from the source; (3) ModifyDBClusterSnapshotAttribute/DescribeDBClusterSnapshotAttributes were a disguised no-op pair (Modify validated params and discarded them; Describe always returned an empty attribute list) AND Modify's response body omitted the required *Result XML element entirely, which makes the real aws-sdk-go-v2 client fail every call with a smithy.DeserializationError even though gopherstack answered HTTP 200 -- both fixed with a real RestoreAttributeValues store on DBClusterSnapshot, correct list-item wire shape (AttributeValues is a repeated <AttributeValue> list, was a single string), and the correct ValuesToAdd.AttributeValue.N / ValuesToRemove.AttributeValue.N wire param names (was ValuesToAdd.member.N, which a real client never sends, so Modify's add/remove would have silently no-opped forever even after the rest of the fix). FIXED 2026-09-17 (gopherstack-xhu2t): CopyDBClusterSnapshot.CopyTags was never read -- a real client's CopyTags=true request was a silent no-op; now copies the source snapshot's tags onto the target when true."}
  EventSubscription: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "DescribeEvents FIXED this pass (see the top-level Events family below) -- it is dispatched from this family's handler file but is not itself an EventSubscription op, so it is tracked separately. 2026-08-15 (gopherstack-6flj): CustomerAwsId was never modeled (zero grep hits) despite the backend already tracking accountID for ARN construction -- fixed and emitted (CreateEventSubscription now sets it; wire converter carries it as omitempty). FIXED 2026-08-30 (gopherstack-2jj4): CreateEventSubscription never parsed EventCategories at all, see Notes. FIXED 2026-09-04 (gopherstack-12v): DeleteEventSubscription left its tag-store entry behind on delete (ghost row) -- see the top-level 2026-09-04 note above."}
  GlobalCluster: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED: ModifyGlobalCluster/FailoverGlobalCluster/SwitchoverGlobalCluster were disguised no-ops (validated the global cluster and returned an unchanged clone). ModifyGlobalCluster's interface signature didn't even accept the new values a caller sent -- now applies DeletionProtection/EngineVersion/NewGlobalClusterIdentifier (rename, including ARN) for real. CreateGlobalCluster/DescribeGlobalClusters/DeleteGlobalCluster/RemoveFromGlobalCluster were already real. 2026-08-15 (gopherstack-6flj): DatabaseName was never modeled anywhere in the service (zero grep hits) despite being a real, optional CreateGlobalClusterInput member -- fixed: threaded from CreateGlobalCluster's form value through the backend and echoed (omitempty) by every global-cluster response op. FailoverState (real, transient in-process failover/switchover record) intentionally left unmodeled -- this backend's Failover/Switchover apply member promotion synchronously with no in-process window to observe, so there is nothing honest to populate it with (same reasoning already applied to RebootDBInstance elsewhere in this file); fabricating a status would invent a transition this backend cannot distinguish. CreateGlobalClusterInput's EngineVersion/DeletionProtection/StorageEncrypted are also silently ignored at create time (only ever settable via ModifyGlobalCluster or derived from an attached source cluster) -- disclosed, not fixed this pass; each carries real validation/interaction surface deserving its own pass rather than a same-session bolt-on. 2026-08-29: CreateDBCluster's GlobalClusterIdentifier member is modeled (see the DBCluster family note above), so a cluster actually can join an existing global cluster as a first-class create-time op, registering real membership for Failover/Switchover to check. CreateGlobalCluster/RemoveFromGlobalCluster/DeleteGlobalCluster/promoteGlobalClusterWriter were also all missing the reciprocal write back to the member DBCluster's own (now-existing) GlobalClusterIdentifier field -- fixed, see the DBCluster family note. FIXED 2026-09-04 (gopherstack-12v): DeleteGlobalCluster never rejected a global cluster with attached members, and never cleaned up its own ARN's tag-store entry on delete -- see the top-level 2026-09-04 note above. FIXED 2026-09-11 (gopherstack-jd33): Failover/Switchover's member promotion (promoteGlobalClusterWriter, global_clusters.go) used to be a silent no-op for an unresolvable target, and would silently ATTACH a resolvable-but-unattached real cluster as a surprise new writer rather than rejecting it -- both real bugs, since TargetDbClusterIdentifier's own doc comment names it 'the secondary Neptune DB cluster' to promote, implying it must already be a member. Now: a target resolving to no DB cluster this backend tracks at all -> DBClusterNotFoundFault; a real cluster that is not a member of the named global cluster, or is already its writer (nothing to fail over to) -> InvalidDBClusterStateFault; both codes verified against the identical declared error sets of FailoverGlobalCluster and SwitchoverGlobalCluster (deserializers.go:5338/8147: DBClusterNotFoundFault, GlobalClusterNotFoundFault, InvalidDBClusterStateFault, InvalidGlobalClusterStateFault). See the top-level 2026-09-11 note above."}
  ClusterEndpoint: {wire: ok, errors: ok, state: ok, persist: ok, note: "2026-09-24 (lakeformation-appsync-neptune-and-athena): DescribeDBClusterEndpoints returned DBClusterEndpointNotFoundFault for an unmatched DBClusterEndpointIdentifier, but that op's own SDK error deserializer (awsAwsquery_deserializeOpErrorDescribeDBClusterEndpoints) only declares DBClusterNotFoundFault -- everything else, including that exact fault's own code string, decodes as an untyped smithy.GenericAPIError, so errors.As can never match it for this op. terraform-provider-aws's delete waiter relies on errors.As to recognize \"already gone\"; the undeliverable typed error made every aws_neptune_cluster_endpoint destroy hang until the provider's own delete timeout. Fixed: an unmatched identifier now returns an empty list, matching what the operation's declared error set implies real AWS actually does. DeleteDBClusterEndpoint returned an empty response body; the real DeleteDBClusterEndpointOutput echoes the deleted endpoint's fields as a flat (non-nested) payload and the SDK deserializer hard-fails without a *Result element -- fixed (backend now returns the deleted endpoint; handler renders it under DeleteDBClusterEndpointResult, matching CreateDBClusterEndpointResponse's existing flat-under-Result shape). ModifyDBClusterEndpoint FIXED this pass: it silently ignored StaticMembers.member.N/ExcludedMembers.member.N even though the real API accepts and applies them -- now replaces the respective member list when a non-empty list is supplied (nil vs explicitly-empty is indistinguishable on this wire format, matching CreateDBClusterEndpoint's existing convention for the same two fields). FIXED 2026-09-04 (gopherstack-12v): DeleteDBClusterEndpoint left its tag-store entry behind on delete (ghost row) -- see the top-level 2026-09-04 note above."}
  Tags: {wire: ok, errors: ok, state: ok, persist: ok}
  Events: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED this pass: DescribeEvents always returned an empty list -- there was no event log backing this backend at all, so the response was empty regardless of what a caller had actually done (a genuine gap, not a legitimate no-op: AWS's own DescribeEvents surfaces real account activity). Added a bounded per-region event log (events.go, maxEventsLogPerRegion=500) fed by recordEvent calls from the key cluster/instance/snapshot lifecycle mutators (create/delete/start/stop/failover), with SourceIdentifier/SourceType/StartTime/EndTime/Duration/EventCategories filtering matching DescribeEventsInput's real fields (AWS's default 60-minute lookback window is honored when neither StartTime nor Duration is given)."}
  Maintenance: {wire: ok, errors: ok, state: ok, persist: ok, note: "ApplyPendingMaintenanceAction's response body omitted the required ApplyPendingMaintenanceActionResult/ResourcePendingMaintenanceActions element -- same GetElement-hard-fail bug class as ModifyDBClusterSnapshotAttribute and DeleteDBClusterEndpoint above -- fixed (now echoes ResourceIdentifier back). FIXED FURTHER this pass: added a real pending-maintenance-action queue (maintenance.go), keyed by resource ARN -> action name, since real AWS populates this from system-side upgrade/security-patch availability data this backend has no equivalent of; AddPendingMaintenanceActionInternal seeds it for callers/tests the same way AddClusterInternal/AddSnapshotInternal/AddParameterGroupInternal seed their resources. ApplyPendingMaintenanceAction now genuinely mutates CurrentApplyDate/OptInStatus per AWS's immediate/next-maintenance/undo-opt-in semantics (validated as an enum), and DescribePendingMaintenanceActions returns genuinely-queued actions filtered by the db-cluster-id/db-instance-id Filters AWS documents, never emitting an empty ResourcePendingMaintenanceActions entry (matching AWS). Also corrected the DescribePendingMaintenanceActionsResult XML shape while touching these types: it was a flat single-level list wrongly tagging items as <ResourcePendingMaintenanceActions> with bare Action/Description fields; real AWS nests a per-resource <ResourcePendingMaintenanceActions><ResourceIdentifier/><PendingMaintenanceActionDetails><PendingMaintenanceAction>..., now also carrying AutoAppliedAfterDate/CurrentApplyDate/ForcedApplyDate/OptInStatus."}
  StaticCatalog: {status: ok, note: "DescribeDBEngineVersions, DescribeOrderableDBInstanceOptions, DescribeValidDBInstanceModifications -- correctly modeled as static/hardcoded catalog data (not a stub; there is no per-account mutable state for engine version catalogs). DescribeEngineDefault(Cluster)Parameters moved out of this family this pass: they now return the real parameter catalog (see DBParameterGroup/DBClusterParameterGroup above) instead of an always-empty list, which was a genuine gap masquerading as static-catalog behavior -- an empty catalog is not the same thing as a hardcoded non-empty one. FIXED this pass (gopherstack-uhsb): DescribeOrderableDBInstanceOptions took `_ url.Values` and ignored Engine/EngineVersion/DBInstanceClass entirely, so a filtered request always got the full unfiltered catalog back with a 200 -- now genuinely filters the static catalog by each non-empty parameter (no typed exception exists for an unmatched/unknown Engine in this op's error switch, so an empty result set is correct, not an invented error). DescribeValidDBInstanceModifications had two real bugs, also fixed this pass: (1) DBInstanceIdentifier is a required input (api_op_DescribeValidDBInstanceModifications.go) but was ignored -- neither required-ness nor instance existence was checked, so a nonexistent/omitted identifier silently got a 200 with fabricated data instead of the documented DBInstanceNotFound; now validated via the existing DescribeDBInstances existence check. (2) The response was wire-shape-wrong: types.ValidDBInstanceModificationsMessage (neptune@v1.48.4 types/types.go:1608) has exactly one field, `Storage []ValidStorageOptions` (IopsToStorageRatio/ProvisionedIops/StorageSize/StorageType, all doc'd 'Not applicable. In Neptune the storage type is managed at the DB Cluster level.') -- gopherstack was instead emitting a fabricated `ValidProcessorFeatures>AvailableProcessorFeature` list of DB instance classes, an element name that does not exist anywhere in the real deserializer's switch (deserializers.go:23143 only recognizes 'Storage'), so a real client's decoder silently skipped the entire payload via its default-case Skip() and always saw an empty message regardless of what gopherstack sent. Now emits the correctly-named (always-empty) Storage list -- matches Neptune's own 'not applicable' semantics honestly instead of a mislabeled, unreachable fake."}
gaps: []
items_still_open:
  - "DescribeServerlessV2PlatformVersions (not routed) lists AWS's Neptune Serverless platform versions with their description, status and NCU capacity limits; the SDK documents no version numbers or limits (just an example value) and DBCluster carries no ServerlessV2PlatformVersion here, so there is no real catalogue to list."
  - "Bulk loader (/loader): a chained iamRoleArn (comma-separated, sparql_loader.go roles) evaluates only the first hop (rds.amazonaws.com trust on the first role and its sts:AssumeRole permission on the second); later roles' trust and the final role's s3:GetObject/kms:Decrypt are not evaluated because pkgs/roleauth evaluates service principals only. This is IAM role evaluation and is out of scope for this pass."
  - "Cluster port serves plain HTTP/WebSocket and unencrypted Bolt unless NEPTUNE_TLS=true (front_tls.go, self-signed certificate); Neptune itself accepts only TLS, but a TLS default would break every http:// client and test in this repo. SPARQL explain returns a text/html rendering of this engine's own algebra (sparql_front.go serveSparqlExplain, sparql/explain.go), not Neptune's operator table: the evaluator picks the join order per binding while backtracking (sparql/bgp.go pickPattern) and has no operator pipeline, so per-operator Units In, Units Out and Time columns cannot be produced without restructuring evaluation. The Neptune ML endpoints of the neptunedata API (StartMLDataProcessingJob, StartMLModelTrainingJob, StartMLModelTransformJob, CreateMLEndpoint and their Get/List/Cancel/Delete operations) are not served: they drive SageMaker jobs and endpoints and are not wired from this service to services/sagemaker. With NEPTUNE_GREMLIN=container (docker mode only) Gremlin runs in a stock tinkerpop/gremlin-server container whose graph is separate from the in-process openCypher/Bolt graph and has no Neptune Streams (the default in-process mode shares one graph and one stream log). The RDF store is always separate from the property graph, as in Neptune."
  - "Bolt: explicit transactions hold the cluster graph exclusively until COMMIT/ROLLBACK/disconnect (Neptune uses MVCC, so a concurrent reader is not blocked there), and the executor computes a whole result before streaming starts (PULL n / has_more and DISCARD page over that row snapshot after the graph lock is released; rows are not produced lazily). No Go neo4j driver is in go.mod, so CI proves the protocol only with the pkgs/bolt tests and bolt_front_test.go; the neo4j Python driver 6.4.1 was run against the embedded cluster by hand (connect, auto-commit, parameters, node/relationship/path values, explicit transaction commit and rollback, execute_write, syntax and unsupported-operation errors)."
  - "openCypher subset (services/neptune/opencypher): neptune.read() (S3 access, Neptune 1.4.7.0+; it needs the unsupported CALL ... YIELD form) is not implemented; the extended datetime behaviour is served only when the cluster parameter group's neptune_lab_mode has DatetimeMillisecond=enabled (Neptune Analytics-style always-on behaviour is not offered); FOREACH, LOAD CSV, CALL[YIELD], shortestPath/allShortestPaths and MANDATORY MATCH answer UnsupportedOperationException as the compliance page documents."
  - "NEPTUNE_GREMLIN=container: the Gremlin Server container's graph is saved with the server's own GraphSON writer over a WebSocket script request on cluster stop and when a backend snapshot is taken, and loaded back once the container answers after a start or restore (gremlin_snapshot.go; verified against tinkerpop/gremlin-server:3.7.3 in engine_docker_snapshot_test.go). The transfer is whole-graph, a snapshot of a cluster whose container is unreachable keeps the last captured copy, DB cluster snapshots and clones do not capture container graphs (they capture the in-process graph and RDF store), and the container graph has no Neptune Streams. The writer and reader endpoints are the same host:port."
  - "Gremlin subset (services/neptune/gremlin): lambdas, the withSack split function (a UnaryOperator, which Gremlin only expresses as a lambda), io().read() from a presigned HTTPS URL (io() answers UnsupportedOperationException for both read and write), the 3.8 one-by()-only errors for sack()/sample()/dedup() (sample() enforces it), Neptune support for index() (absent from the Neptune step pages, implemented anyway) and the exact error text of math()/sack() failures (recalled, unverified), g.tx() inside a script string (Neptune also rejects it: manual transactions are bytecode-only), profile/explain and variable assignment in scripts are not implemented and return MalformedQueryException/UnsupportedOperationException. Sessions: a session holds the whole graph exclusively while a transaction is open (Neptune uses MVCC, so concurrent readers are not blocked there), all open sessions of a dropped WebSocket are rolled back, and a failed request rolls back the open transaction but keeps the session. The string steps (toLower, toUpper, trim, lTrim, rTrim, length, asString, split, concat, replace, substring) are TinkerPop 3.7.1+ and are enabled for every engine version; the first Neptune engine release carrying them is unverified. Integer and float widths are folded to Int64/Double on write; multi-valued (set cardinality) properties are stored as a list value, so a list-valued property literal is rejected; vertex property ids are derived, not stored."
structural_gaps:
  - "DescribeDBClusterSnapshots IncludePublic/IncludeShared add other accounts' snapshots; single-account emulator, so there are none to add (SnapshotType=public/shared are evaluated)."
  - "DeleteDBInstance SkipFinalSnapshot=false creates no snapshot: Neptune has no DB-instance snapshot resource in the pinned SDK."
deferred:                 # consciously not audited this pass (scope) — next pass targets
  - RESOLVED 2026-09-11 (gopherstack-jd33): "8-parameter representative approximation" catalog gap -- see the top-level 2026-09-11 note and the DBParameterGroup/DBClusterParameterGroup family notes above. Residual, still-disclosed gap: neptune_lookup_cache's documented default flip to "1" when an R5d instance joins the cluster is not modeled (this backend's parameter override store isn't keyed by instance class); neptune_slow_query_log_threshold has no documented AllowedValues range to enforce (only a default is documented).
  - RESOLVED 2026-09-11 (gopherstack-jd33): GlobalCluster Failover/Switchover silent-no-op-on-unresolvable-target gap -- see the top-level 2026-09-11 note and the GlobalCluster family note above.
leaks: {status: clean, note: "No goroutines, timers, or janitors in this service (still true after this pass's additions -- the new pending-maintenance-action queue and events log are plain maps/slices guarded by the existing coarse b.mu, not background workers). Handler exposes Snapshot(ctx)/Restore(ctx, []byte) with the exact required signatures, delegating straight to InMemoryBackend's own Snapshot/Restore (persistence.go); the compile-time `var _ StorageBackend = (*InMemoryBackend)(nil)` assertion in interfaces.go keeps this from silently drifting. All 9 region-qualified resource collections plus the global (partition-scoped) GlobalCluster table round-trip through backendSnapshot; clusterRoles/tags/parameterOverrides/clusterParameterOverrides/pendingMaintenanceActions/eventsLog (raw maps, not store.Table) persist directly. DeleteDBParameterGroup/DeleteDBClusterParameterGroup now cascade-delete their parameter override entry (parameterOverrides/clusterParameterOverrides) the same way DeleteDBCluster already cascaded instances/endpoints/tags -- no ghost override rows survive a deleted group."}
---

## Notes

### 2026-11-05 SPARQL 1.1 endpoint, Graph Store Protocol and RDF bulk loader (bd gopherstack-49qct.97)

Each cluster port now serves, over a per-cluster RDF quad store (`services/neptune/sparql`, persisted as N-Quads in `backendSnapshot.sparqlStores`, separate from the property graph), in both embedded and docker engine modes:

- `/sparql`: GET `?query=`, POST `application/x-www-form-urlencoded` (`query=` or `update=`, plus `default-graph-uri`, `named-graph-uri`, `using-graph-uri`, `using-named-graph-uri`), POST `application/sparql-query` and `application/sparql-update`. SELECT/ASK default to `application/sparql-results+json` (also XML, CSV, TSV, `text/boolean`); CONSTRUCT/DESCRIBE default to `application/n-quads` (also N-Triples, Turtle, N3, RDF/XML, TriG), per sparql-media-type-support.html. Errors use Neptune's `{requestId, code, detailedMessage}` JSON.
- SPARQL 1.1 query (BGP, OPTIONAL, UNION, MINUS, FILTER with EXISTS/NOT EXISTS/IN, BIND, VALUES, sub-selects, GRAPH, FROM/FROM NAMED, property paths `/ | ^ * + ? !`, GROUP BY/HAVING and all SPARQL aggregates, ORDER BY/LIMIT/OFFSET/DISTINCT, ASK/CONSTRUCT/DESCRIBE, the XPath builtins and the xsd:boolean/integer/double/float/decimal/long/unsignedLong constructors) and update (INSERT/DELETE DATA, DELETE/INSERT WHERE with WITH/USING, DELETE WHERE, LOAD from S3, CLEAR, DROP, CREATE, ADD, MOVE, COPY; a failing request rolls back as a unit).
- Neptune semantics from feature-sparql-compliance.html: every triple lives in a named graph, the default graph for queries is the union of all graphs with duplicates collapsed, writes without a graph go to `http://aws.amazon.com/neptune/vocab/v01/DefaultNamedGraph`, the default base IRI is `http://aws.amazon.com/neptune/default/`, `rdf/rdfs/owl/xsd` prefixes are predefined, dateTime values are stored in UTC, NaN equals NaN, and incomparable literals compare syntactically instead of erroring.
- `/sparql/gsp/` (sparql-graph-store-protocol.html): `?default` / `?graph=<iri>`; GET, HEAD, PUT, POST, DELETE; more than one graph parameter is 400; a PUT/POST of a quads body also writes every graph it names plus the URL graph.
- `/sparql/status` (list, `queryId`, POST `cancelQuery=true`) and `explain=static|dynamic|details`.
- `/loader` (load-api-reference-load.html, -status.html, loader-message.html): POST starts a job and returns `{"status":"200 OK","payload":{"loadId":...}}`; GET `/loader`, `/loader/{id}`, `?loadId=` return the documented `feedCount/overallStatus/failedFeeds/errors` layout (`details`, `errors`, `page`, `errorsPerPage`, `limit`, `includeQueuedLoads`); DELETE cancels. Sources are read from the in-process S3 backend (prefix match over `s3://bucket/prefix`), one job runs at a time with a 64-deep FIFO behind `queueRequest`, `dependencies`, `failOnError`, `parserConfiguration.namedGraphUri/baseUri` are honoured, and statuses use the documented LOAD_* strings.
- IAM: the same SigV4 `neptune-db` authentication as Gremlin/openCypher; queries need `neptune-db:ReadDataViaQuery`, updates additionally `WriteDataViaQuery` / `DeleteDataViaQuery` by operation kind, status/cancel `GetQueryStatus`/`CancelQuery`, and the loader its own actions.

Engine choice: no pure-Go SPARQL 1.1 query-and-update engine exists in the module graph (the Go RDF libraries are parsers/serialisers or SPARQL clients), so the engine is implemented in-process rather than adding a dependency or a docker triple store; an opt-in docker store was not wired because the in-process store must share the cluster snapshot and S3 loader. The neptunedata SDK client (which exposes loader jobs but no ExecuteSparql) is not in go.mod, so the tests drive the wire protocol over HTTP.

Proof: `services/neptune/sparql/*_test.go` (W3C-style feature tables over a fixture dataset, parsers, serialisers, updates), `sparql_front_test.go`, `sparql_gsp_test.go`, `sparql_loader_test.go`, `sparql_iam_test.go`.

### 2026-10-17 opt-in Gremlin engine (bd gopherstack-cefu7.55)

`--neptune-engine docker` (`NEPTUNE_ENGINE`) gives each cluster a real `tinkerpop/gremlin-server` container. CreateDBCluster, RestoreDBClusterFromSnapshot and RestoreDBClusterToPointInTime start it and hold the cluster in `creating` until a Gremlin `g.V().count()` over WebSocket succeeds; Endpoint, ReaderEndpoint, Port and every member instance then report the published host (`NEPTUNE_HOST`, default `127.0.0.1`) and port. Stop/Start stop and restart the container (`stopping`/`starting` states), Delete/Reset/Close/Shutdown remove it, and a persistence Restore relaunches a container per cluster (empty Gremlin graph; the openCypher graph is restored). Image mapping is approximate: engine 1.0/1.1 use TinkerPop 3.4.13, 1.2 uses 3.5.7, 1.3 uses 3.6.8, later versions use 3.7.3. Stub mode is unchanged. Remaining differences are listed in `items_still_open`.

### 2026-10-18 openCypher endpoint

With `--neptune-engine docker` (and `NEPTUNE_OPENCYPHER` not `false`) each cluster port is fronted by an in-process listener: `/openCypher` (also `/opencypher`; GET `?query=&parameters=`, POST form, or POST JSON `{"query"|"openCypherQuery", "parameters"}`) runs the `services/neptune/opencypher` engine and replies `{"results":[...]}` with Neptune's `~id`/`~entityType`/`~labels`/`~properties` (and `~start`/`~end`/`~type`) entity shapes; every other path, including the Gremlin WebSocket, is reverse-proxied to the container, which now publishes on a loopback-only inner port. Errors are HTTP 400 `{requestId, code, detailedMessage}` with MalformedQueryException, UnsupportedOperationException, ConstraintViolationException, InvalidParameterException or MissingParameterException; write queries are atomic. The endpoint answers 503 while the cluster is stopped or starting. Proven by `TestOpenCypherEndpoint` and the engine table tests in `opencypher/graph_test.go`.

### 2026-10-20 neptunedata openCypher operations

The cluster-port front also answers the neptunedata REST routes: `ExecuteOpenCypherExplainQuery` (POST/GET `/openCypher` with `explain`/`explainMode` = static|dynamic|details; plain-text operator table, dynamic/details also execute the query), `ListOpenCypherQueries` (GET `/opencypher/status`), `GetOpenCypherQueryStatus` (GET `/opencypher/status/{queryId}`) and `CancelOpenCypherQuery` (DELETE `/opencypher/status/{queryId}` -> `{"status":"200 OK","payload":true}`; the cancelled query returns `CancelledByUserException`). Only in-flight queries are listed; finished or unknown ids return InvalidParameterException (the neptunedata SDK is not in go.mod, so these shapes follow the AWS API reference, not an SDK-driven test). Explain output is gopherstack's own plan table, not Neptune's. Proven by `opencypher_queries_internal_test.go`.

### 2026-11-06 property-graph loader, mergeV/mergeE, sessions, openCypher UNION (bd gopherstack-fctrp)

Sources (fetched 2026-11-06): bulk-load-tutorial-format-gremlin.html, bulk-load-tutorial-format-opencypher.html, load-api-reference-load.html, load-api-reference-status-response.html, access-graph-gremlin-sessions.html, access-graph-gremlin-transactions.html, access-graph-gremlin-differences.html, gremlin-step-support.html, feature-opencypher-compliance.html (all under docs.aws.amazon.com/neptune/latest/userguide/).

- `/loader` now loads `format=csv` (Gremlin CSV: `~id`, `~label` with `;` multi-labels, `~from`/`~to`, `name:Type`, `Type[]` arrays split on unescaped `;`, `(single)`/`(set)` cardinality, Bool/Byte/Short/Int/Long/Float/Double/String/Date/Datetime, quoted fields with `""`) and `format=opencypher` (`:ID`, `name:ID(space)`, `:LABEL`, `:START_ID`, `:END_ID`, `:TYPE`, auto-cast types stored verbatim, `userProvidedEdgeIds`, `updateSingleCardinalityProperties`, `edgeOnlyLoad`, `parserConfiguration.allowEmptyStrings`). Vertex/node files load before edge files unless `edgeOnlyLoad`. Records count one per identity/label plus one per property value (the documented `P-1 label/name/team` = 3 records, a duplicated row = 6 records / 3 duplicates); duplicate and error classes map to `totalDuplicates`, `parsingErrors`, `datatypeMismatchErrors`, `insertErrors` and the documented error codes PARSING_ERROR, FROM_OR_TO_VERTEX_ARE_MISSING, ID_ASSIGNED_TO_MULTIPLE_EDGES, SINGLE_CARDINALITY_VIOLATION. `failOnError=TRUE` stops at the first error and keeps what was loaded. Proof: `pg_loader_test.go`, `pg_loader_sdk_test.go` (neptunedata SDK StartLoaderJob / GetLoaderJobStatus / ListLoaderJobs / ExecuteOpenCypherQuery). neptunedata is now in go.mod.
- Gremlin `mergeV()` / `mergeE()` (steps_merge.go): TinkerPop 3.6 semantics with `option(Merge.onCreate|onMatch, map)`, `Merge.outV|inV`, `T.id`/`T.label`/`Direction.OUT|IN` keys, a traversal or the incoming traverser as the merge map; documented as natively supported on gremlin-step-support.html. Proof: `gremlin/merge_test.go`, `gremlin_session_test.go` (gremlin-go).
- Gremlin sessions and transactions (session.go): script sessions (`processor=session`, `session` arg; close commits, failure rolls back, 10-minute lifetime) and bytecode `g.tx()` begin/commit/rollback over a session-bound connection (close without commit rolls back), per access-graph-gremlin-sessions.html and access-graph-gremlin-transactions.html. Proof: `gremlin/session_internal_test.go` (synctest), `gremlin_session_test.go` (gremlin-go Transaction and session client).
- openCypher: read-only `UNION` / `UNION ALL` (Neptune: mutation queries unsupported), list comprehensions, pattern predicates and `size(pattern)` (the last three UNVERIFIED against Neptune docs). `shortestPath`/`allShortestPaths`, `CALL`, `FOREACH` stay rejected as UnsupportedOperationException, matching the compliance page. Proof: `opencypher/extended_test.go`.

### Gremlin cardinality and script rules (gremlin-standards-compliance page)

Vertex `property(k, v)` defaults to `set` (adds v unless already present); `property(single, ...)` replaces; edge properties always replace; mergeV/mergeE apply `single` (recalled from TinkerPop, not on the page). `list` cardinality: the page lists only `set, single` as allowed short-form values and says "`List` is not supported", but names no error. Emulator choice: a text script using `list` fails to parse (MalformedQueryException); a bytecode `list` Cardinality answers UnsupportedOperationException. A non-String id in `property(T.id, ...)` answers InvalidParameterException (no documented code or message; emulator choice). `addV(label)` on an existing id with a new label adds the label and properties (the page's `label1::label2` example); the same label again is ConstraintViolationException. `program()`, `io()`, `g.tx()`, lambdas (`{...}`) and terminal calls inside a traversal argument (`from(__.V().next())`) answer UnsupportedOperationException (the page gives no code; this is the only documented-as-unsupported code in the engine error table). In a multi-statement script a non-final statement without a terminal call is not executed; final statement's result is returned. Traverser bulk: `barrier()` merges equal traversers (same object, loops, and sack unless a withSack merge Operator is set; also the path when the traversal uses path/select/as/tree/subgraph/match/from/to) summing bulk and applying the merge Operator; `barrier(normSack)` divides each sack by the bulk-weighted total as a double (width recalled, not documented); count, fold, groupCount and dedup read bulk directly and every other step receives expanded copies, bounded by the traverser limit. Property value types: the page says "Neptune does not accept `null`, `Map`, or `UUID` values as vertex or edge property values" and its vertex/edge property feature tables list `UniformListValues`, `MixedListValues`, `MapValues` and the array types as false, so those are rejected (MalformedQueryException; the error code is an emulator choice); strings, booleans, Byte/Short/Integer/Long/Float/Double (folded to Int64/Double) and Date (`g:Date` / GraphBinary 0x04, kept as a millisecond-precision UTC instant) are stored. Emulator choices the page does not state: an integer and a float of equal magnitude are distinct members of a set (`1` and `1.0` both stay), `drop()` of one multi-valued vertex property removes only that value, and exceeding the traverser limit answers ConstraintViolationException.

### 2026-09-30 items_still_open burn-down

RestoreDBClusterFromSnapshot/ToPointInTime now honor DBSubnetGroupName (DBSubnetGroupNotFound), Port, NetworkType, StorageType, EngineVersion, KmsKeyId, parameter group, AZs, VpcSecurityGroupIds, ServerlessV2 scaling, IAM auth, DeletionProtection, CopyTagsToSnapshot (snapshot only) and Tags; proven in `TestRestoreDBCluster_HonorsRequestOptions_RealClient`. CreateGlobalCluster honors DeletionProtection always and EngineVersion/StorageEncrypted when no source cluster is given (`TestCreateGlobalCluster_HonorsRequestOptions_RealClient`). CreateDBInstance.DBSubnetGroupName was already fixed (`TestHandler_CreateDBInstance_DBSubnetGroupName`).

### 2026-09-24 lakeformation-appsync-neptune-and-athena terraform coverage

DescribeDBClusterEndpoints wrongly returned a typed-but-undeclared NotFoundFault for an unmatched endpoint identifier, hanging every `aws_neptune_cluster_endpoint` destroy in terraform-provider-aws's own delete-timeout wait loop. Fixed to return an empty list; see the ClusterEndpoint ops note above. Also confirmed real (not a bug): DeleteDBInstance's "can't delete the only instance in a cluster" rule is genuine, documented AWS behavior -- a fixture that needs to destroy cleanly should give a cluster more than one instance, or none at all.

Protocol: **query/xml**, single POST with `Action=<OpName>&Version=2014-10-31` form
params (`RouteMatcher` checks `Content-Type: application/x-www-form-urlencoded`,
`api/neptune` present in either `User-Agent` or `X-Amz-User-Agent` -- see
`pkgs/service.MatchesUserAgentMarker` and the 2026-07-31 browser-parity note above --
and `Version=2014-10-31` in the parsed
body -- it does NOT check `Action` itself, so any Neptune-shaped POST is claimed
before dispatch validates the action name). Response root element name is
`<OpName>Response` with an `xmlns="http://rds.amazonaws.com/doc/2014-10-31/"`
attribute (Neptune's API reuses RDS's 2014-10-31 XML namespace verbatim -- this
is not a copy-paste bug, it's how the real service actually answers).

**List wire shape**: Neptune (like RDS) uses *named* list-item elements, not the
generic query-protocol `<member>` wrapper -- e.g. `<DBClusters><DBCluster>...`,
not `<DBClusters><member>...`. Verified against the SDK's generated
`deserializeDocument*List` functions op-by-op for DBCluster, DBInstance,
DBClusterSnapshot, DBSubnetGroup, DBClusterParameterGroup, DBClusterMember,
EventSubscription, GlobalCluster. All matched already; this is NOT the "10 ops
nested one level too deep" bug class RDS hit -- Neptune's response-root nesting
(`<XResponse><XResult><Field>...`) was already correct everywhere audited.

**The real, recurring bug class this pass**: several "void" response types
looked like legitimate no-payload query-protocol responses (an empty
`<OpResponse xmlns="..."/>`) but the real AWS operation is NOT void -- it wraps
a `<OpResult>` element the SDK's deserializer unconditionally fetches via
`decoder.GetElement("OpResult")`, and a *missing* element there is a hard
`smithy.DeserializationError` on the client side, not a zero-valued struct.
This is easy to miss by eyeballing gopherstack's own code (an empty struct
"looks" like a correct void response) and easy to miss by grepping ("stub
hunting" flags real logic that ends in an empty return as correct per
parity-principles rule #4) -- the only way to catch it is checking the SDK's
per-op Output struct AND its `HandleDeserialize` to see whether `GetElement`
is called unconditionally. Confirmed broken (now fixed) for
`ModifyDBClusterSnapshotAttribute`, `ApplyPendingMaintenanceAction`, and
`DeleteDBClusterEndpoint`. Confirmed genuinely void (left alone, verified no
`GetElement` call in the op's `HandleDeserialize`) for: `DeleteDBSubnetGroup`,
`DeleteDBClusterParameterGroup`, `DeleteDBParameterGroup`,
`AddTagsToResource`, `RemoveTagsFromResource`, `AddRoleToDBCluster`,
`RemoveRoleFromDBCluster`. A `Test_SDKRoundTrip_*` suite
(`handler_sdk_roundtrip_test.go`) now drives the real `aws-sdk-go-v2/service/neptune`
client against an `httptest.Server`-wrapped handler for the three fixed ops,
specifically to catch this class of bug in future regressions -- string-matching
the raw XML body (as most other tests in this package do) cannot catch it,
since the offending response *looks* fine as a string.

**Error code strings are NOT `TypeName` minus a mechanical suffix.** Neptune's
generated API model is inconsistent about keeping "Fault" on the wire `<Code>`
value: `DBClusterNotFoundFault` keeps it (`"DBClusterNotFoundFault"`), but
`DBInstanceNotFoundFault` drops it (`"DBInstanceNotFound"`). Verified every
code string against each fault type's `ErrorCode()` method in
`aws-sdk-go-v2/service/neptune/types/errors.go` AND cross-checked against the
actual per-operation `EqualFold` switch in `deserializers.go` (the type exists
doesn't mean every op error-switches on it). Fixed 9 wrong entries in
`neptuneErrorCode()`: `DBInstanceNotFound(Fault)`,
`DBInstanceAlreadyExists(Fault)`, `DBSubnetGroupAlreadyExists(Fault)`,
`SubscriptionNotFound(Fault)`, `SubscriptionAlreadyExist(Fault)`,
`InvalidDBInstanceState(Fault)`. The **cluster-parameter-group family is the
most surprising case**: there is no distinct
`DBClusterParameterGroupAlreadyExists`/`...NotFound` fault for
`CreateDBClusterParameterGroup`/`DeleteDBClusterParameterGroup`/
`ModifyDBClusterParameterGroup`/`ResetDBClusterParameterGroup` -- they all
reuse the plain (non-cluster) `DBParameterGroupAlreadyExists`/
`DBParameterGroupNotFound` codes. A `DBClusterParameterGroupNotFound` fault
does exist in the model, but only for *other* ops that reference a cluster's
parameter group by name (`CreateDBCluster`/`ModifyDBCluster`/
`RestoreDBCluster*`) -- this backend doesn't validate that reference, so it
never needs that code. Getting this wrong doesn't break the HTTP
status/message a client sees, but it silently breaks `errors.As(err,
&types.DBInstanceNotFoundFault{})`-style typed error matching in any caller
that relies on it, which is invisible to string-matching-based tests (exactly
why every test in this package that asserts on an error code was re-verified
against the corrected strings, not just left passing against the old wrong
ones).

**Timestamps** are emitted as ISO8601/RFC3339 strings (`ClusterCreateTime`,
`SnapshotCreateTime`, `InstanceCreateTime`), matching `smithytime.ParseDateTime`
on the client side -- Neptune's query/xml protocol does NOT use epoch-seconds
numbers (that's a json/rest-json protocol convention; `pkgs/awstime.Epoch` does
not apply here). `ClusterCreateTime` was previously a hardcoded
`"2024-01-01T00:00:00Z"` literal shared by every cluster ever created -- fixed
to `time.Now().UTC().Format(time.RFC3339)` at actual creation time (also
applied to the two restore paths, which previously omitted the field --
and `DBClusterResourceID` -- entirely).

**Looks-wrong-but-correct**: `RebootDBInstance` and `PromoteReadReplicaDBCluster`
returning state-preserving responses without registering a transient
"rebooting"/"available" status flip is intentional-ish, not a stub in the
disguised-no-op sense -- AWS's own reboot is asynchronous and a `Describe`
issued moments later typically already shows `available` again, so a
synchronous emulator collapsing that window to a no-op is a reasonable
approximation. `PromoteReadReplicaDBCluster` is listed as a gap above because
Neptune doesn't really have RDS-style standalone read-replica instances to
promote (its cross-region replication is entirely global-cluster-based), so
what this op should even mutate in this backend is genuinely unclear without
more real-AWS testing -- flagged for the next pass rather than guessed at.

## 2026-07-23 pass: closing the 6 gaps / 2 deferred items from 2026-07-12

All six gaps and both deferred items from the prior audit were re-examined
against the SDK and either genuinely fixed (real state mutation + correct
wire shape) or reclassified to `ok` with evidence -- none were reclassified
on a no-stub basis alone.

**PromoteReadReplicaDBCluster is not a stub -- the SDK says the op itself is
"Not supported."** `api_op_PromoteReadReplicaDBCluster.go`'s doc comment on
both `(*Client).PromoteReadReplicaDBCluster` and
`PromoteReadReplicaDBClusterInput.DBClusterIdentifier` reads exactly "Not
supported." -- this is RDS's shared Aurora API surface carried into Neptune's
model without a Neptune-specific implementation behind it. gopherstack's
existing describe-only echo (no state mutation) is therefore the *correct*
emulation of a genuinely-inert real operation, not a disguised no-op; this
was previously flagged as an open gap because the correct behavior was
"genuinely unclear without more real-AWS testing" -- reading the SDK's own
doc comment settles it without needing a live account.

**The parameter-value-store gap (DBParameterGroup/DBClusterParameterGroup)
required a real catalog, not just a map.** Modify/Reset validated the group
and parsed `Parameters.Parameter.N.{ParameterName,ParameterValue,ApplyMethod}`
(confirmed against `awsAwsquery_serializeDocumentParametersList` in the SDK's
serializers.go -- the list member wrapper is `Parameter`, not the generic
query-protocol `member`) but then discarded every value, so
DescribeDBParameters/DescribeDBClusterParameters and
DescribeEngineDefaultParameters/DescribeEngineDefaultClusterParameters always
answered with an empty list. Fixed with a per-group `ParameterValue` override
store (`region|groupName` -> parameter name -> value, following the same
plain-nested-map convention as `clusterRoles`/`tags`) merged against a new
canonical parameter catalog (`parameter_catalog.go`) on every Describe. The
catalog also let two more real AWS rules become enforceable for the first
time: static parameters require `ApplyMethod=pending-reboot`
(`ApplyMethod=immediate` is rejected, matching real AWS's
static/dynamic-ApplyMethod compatibility rule), and a caller-supplied value
outside a parameter's documented `AllowedValues` is rejected rather than
silently stored.

**2026-09-11 (gopherstack-jd33): the catalog was rebuilt from AWS's actual
documented parameter list, split into two genuinely independent catalogs.**
The original catalog (this file's earlier passes) was an explicitly-disclosed
"representative approximation" -- 8 parameters, shared verbatim between
DBParameterGroup (instance-level) and DBClusterParameterGroup
(cluster-level), because nobody had gone and read AWS's parameter
documentation yet. It turns out AWS *does* document the full catalog
(https://docs.aws.amazon.com/neptune/latest/userguide/parameters.html), just
not as an SDK-side enum -- `DescribeEngineDefaultParameters`'s response shape
is generic (`Parameter` structs), so the catalog contents live only in this
prose page, not in `types.go`. Transcribing it verbatim: 13 cluster-level
parameters (`neptuneClusterParameterCatalog`) --
`neptune_enable_audit_log`, `neptune_enable_slow_query_log`,
`neptune_slow_query_log_threshold`, `neptune_lab_mode`, `neptune_query_timeout`,
`neptune_streams`, `neptune_streams_expiry_days`, `neptune_lookup_cache`,
`neptune_autoscaling_config`, `neptune_ml_iam_role`, `neptune_ml_endpoint`,
`neptune_enable_inline_server_generated_edge_id`, and the still-documented
deprecated `neptune_enforce_ssl` -- and 4 instance-level parameters
(`neptuneInstanceParameterCatalog`) -- `neptune_dfe_query_engine`,
`neptune_query_timeout`, `neptune_result_cache`, `UndoLogPurgeConfig`. Real
Neptune's two catalogs are NOT the same set (`neptune_streams` is cluster-only,
`neptune_result_cache`/`UndoLogPurgeConfig` are instance-only), so the old
shared-8-parameter design was itself a bug independent of coverage: a DB
parameter group could accept `neptune_streams` and a DB cluster parameter
group could accept `neptune_result_cache`, neither of which real AWS permits
at that scope. Rebuilding surfaced two more concrete wire-shape bugs beyond
missing coverage: `neptune_query_timeout` and `neptune_result_cache` were
modeled `ApplyType=dynamic`, but the doc states both are static (and
`parameter-groups.html` names only `neptune_enable_slow_query_log`/
`neptune_slow_query_log_threshold` as the dynamic exceptions among cluster
parameters, with ALL instance-level parameters unconditionally static); and
`neptune_result_cache`'s allowed values were invented as `ENABLED`/`DISABLED`
rather than the documented `0`/`1`. Parameter-group family names
(`neptune1`/`neptune1.2`/`neptune1.3`/`neptune1.4`, one per engine-version
line) were verified against `parameter-groups.html`; `pgFamilyNeptune1` was
added for completeness even though no engine version this backend's static
catalog models falls below 1.2.0.0. Disclosed, not modeled: `neptune_lookup_cache`
defaults to `1` instead of `0` whenever an R5d instance is created in the
cluster (the override store isn't keyed by instance class);
`neptune_slow_query_log_threshold` has no documented `AllowedValues` range
(only a default), so none is enforced.

**GlobalCluster Modify/Failover/Switchover needed real member-list mutation,
not just an accepted request.** `ModifyGlobalCluster`'s *interface signature*
previously took only a `globalClusterID` -- it could not have applied a
caller's `DeletionProtection`/`EngineVersion` even if it wanted to, since
those values were never passed in. Fixed by adding `GlobalClusterModifyOptions`
(also covering `NewGlobalClusterIdentifier`, i.e. rename, which real
AWS's `ModifyGlobalClusterInput` also accepts) and real
`GlobalClusterMembers[].IsWriter` promotion in Failover/Switchover.
A DB cluster joins a global database via `CreateDBCluster`'s
`GlobalClusterIdentifier` parameter (`api_op_CreateDBCluster.go:129`); this
backend has modeled that join path (and its reciprocal `GlobalClusterMembers`
bookkeeping) since the 2026-08-29 pass. **2026-09-11 (gopherstack-jd33):**
Failover/Switchover themselves, however, still trusted an unverified
`TargetDbClusterIdentifier` -- an unresolvable target was a silent no-op, and
a real-but-unattached cluster was silently attached as a surprise new writer.
Both operations declare the identical error set (`DBClusterNotFoundFault`,
`GlobalClusterNotFoundFault`, `InvalidDBClusterStateFault`,
`InvalidGlobalClusterStateFault` -- `deserializers.go:5338`/`8147`), and
`TargetDbClusterIdentifier`'s doc comment names it "the secondary Neptune DB
cluster" to promote, i.e. it must already be a member. `promoteGlobalClusterWriter`
now rejects a target resolving to no tracked DB cluster at all with
`DBClusterNotFoundFault`, and a real cluster that either isn't a member of
the named global cluster or is already its writer with
`InvalidDBClusterStateFault`.

**ModifyDBClusterEndpoint's StaticMembers/ExcludedMembers gap was a pure
parsing omission.** The real API's `StaticMembers`/`ExcludedMembers` list
params serialize with the generic query-protocol `member` wrapper
(`awsAwsquery_serializeDocumentStringList`, confirmed against
serializers.go), same as most other Neptune list params elsewhere in this
codebase already handle via `parseMemberList` -- the handler simply never
called it for these two fields. Fixed.

**The pending-maintenance-action queue and the event log are the two
"structurally missing feature" gaps** (as opposed to "wrong wire shape" or
"discards input") -- there was no backing store for either at all, so
`DescribePendingMaintenanceActions`/`DescribeEvents` were always empty
regardless of real activity. Both AWS features are populated by data this
in-memory emulator doesn't generate on its own (system-side
upgrade/patch-availability data for maintenance actions; real account event
history for events), so both now have `AddPendingMaintenanceActionInternal`-
style seeding (maintenance.go) or are fed by `recordEvent` calls placed at
the point of real state changes this backend already performs (events.go:
cluster/instance create+delete, cluster start+stop+failover, snapshot
create) -- genuine, queryable, filterable state rather than a disguised
no-op in either direction.

**2026-08-22 (gopherstack-bahs) -- RouteMatcher's read-failure branch was
finally safe to flip, but only after a second real bug underneath it.**
gopherstack-3a8t found neptune was one of only 2 of 17 body-reading
RouteMatchers that already gate on a body-independent signal
(`service.MatchesUserAgentMarker(r.Header, "api/neptune")`, verified
against the pinned `neptune@v1.48.4/api_client.go:640` `AddSDKAgentKeyValue`
call) before ever reading the body -- so, unlike the other 15 (which are
form-urlencoded services indistinguishable from each other except by the
body's own `Action`/`Version`), claiming on a `ReadBody` failure here could
not misroute a sibling service's oversized request. That earlier pass tried
exactly that (`return false` -> `return true`) and reverted it: neptune's
`ExtractOperation`/`ExtractResource`/`Handler()` all called `r.ParseForm()`
directly, and `net/http`'s own `ParseForm` (`net/http/request.go`) sets
`r.PostForm` to a non-nil empty `url.Values` even when the underlying read
fails (`if r.PostForm == nil { r.PostForm = make(url.Values) }` runs
unconditionally after the failed `parsePostForm` call). The telemetry
wrapper (`pkgs/telemetry/echo_wrapper.go`) calls the observer's
`ExtractOperation` before `Handler()` runs, so that first `ParseForm` call
correctly saw the read error -- but the *second* call, inside `Handler()`,
found `r.PostForm` already non-nil and skipped re-parsing entirely,
returning `nil` with an empty form. `Handler()` then saw `Action == ""` and
answered `MissingAction` (400) instead of `InternalFailure` (500).

Verified this diagnosis two ways before touching anything: read
`net/http`'s `ParseForm`/`parsePostForm` source directly (confirmed the
non-nil-empty-`PostForm`-on-error caching), and reproduced it concretely by
applying only the matcher flip on top of the unmigrated `ParseForm` call
sites -- `TestHandler_OversizedBodySurfacesInternalFailure` failed with
`MissingAction`, matching the prior pass's report exactly.

**The fix**: migrated all three call sites
(`ExtractOperation`/`ExtractResource`/`Handler()`) from `r.ParseForm()` to
`httputils.ReadBody` + `url.ParseQuery`, mirroring elasticache's own
pattern from the 3a8t pass. `httputils.ReadBody` was already hardened (that
same pass) to cache a read failure on `r.Body` the same way it already
cached a success, so every one of these three calls -- however many run
before `Handler()` -- now sees the identical real error instead of a
silently-emptied form on the second-and-later calls. With that landmine
gone, `RouteMatcher`'s `ReadBody`-failure branch was changed from `return
false` to `return true`: safe unconditionally at that point in the function
since the `MatchesUserAgentMarker` check immediately above it has already
established ownership. `MatchPriority` untouched.

Proof: `TestHandler_OversizedBodySurfacesInternalFailure` in
`handler_oversized_body_test.go` drives a real neptune SDK client through
`service.NewRegistry`/`service.NewServiceRouter`, confirmed failing
pre-fix with `UnknownError` (matcher unchanged) and, at the
matcher-only-flip intermediate step, with `MissingAction` (ParseForm
caching bug); passes now with `InternalFailure`.
`TestHandler_NormalSizedBodyStillRoutes` is the regression guard for a
normal-sized request still routing and succeeding. Hand-reverted
`services/neptune/handler.go` to the pre-fix `git show HEAD:...` version
and back, confirmed byte-identical via `md5sum`. Gates run clean: `go build
./...`, `go vet`, `gofmt -l` (empty), `go test -race ./services/neptune/...`,
`golangci-lint run ./services/neptune/...` (0 issues after adding an
`unknownOp` constant elasticache already uses, to keep `goconst` happy with
the third `"Unknown"` literal the migration introduced).

**2026-08-29 (wire-key sweep, gopherstack-6flj/21my class):** Write-only-state
sweep of the DBCluster/GlobalCluster families, member counts derived from
types.DBCluster's own deserializer case list (44 of 44) rather than trusting
this file's prior "wire: ok" grade.

- Found and fixed: DBCluster.GlobalClusterIdentifier (real response member)
  was completely unmodeled -- no struct field at all, so it could never be
  echoed regardless of what the GlobalCluster family tracked on its own side.
  CreateDBClusterInput.GlobalClusterIdentifier (real, optional request
  member) was also entirely unparsed -- discarded input. Both fixed
  end-to-end, including the reciprocal write-back CreateGlobalCluster/
  RemoveFromGlobalCluster/DeleteGlobalCluster/promoteGlobalClusterWriter all
  needed once the field existed to write into. See DBCluster/GlobalCluster
  family notes above and TestCreateDBCluster_JoinsExistingGlobalCluster et
  al. in wire_field_fixes_test.go.
- Found, disclosed, not fixed: DBCluster.EngineMode is an invented field
  (zero grep hits anywhere in types.go or either Create/ModifyDBClusterInput)
  -- classified DORMANT, since no real typed client can ever set the request
  side and an unrecognized response element is silently skipped by the real
  deserializer.
- Not reached this pass: DBInstance/ClusterSnapshot/DBSubnetGroup/
  DBClusterParameterGroup/DBParameterGroup/ClusterEndpoint/EventSubscription/
  Events/Maintenance/StaticCatalog families -- PARITY.md already documents
  recent, detailed field-diffed passes for these (grade A, last_audit_date
  2026-08-11) and this session's time budget went to DBCluster/GlobalCluster
  instead of re-verifying already-recent work across the full 161-op surface.

- **ERROR path re-verified against `cmd/errcodeaudit`'s near-miss sweep (this session)**:
  the tool flags 12 `errors.go` sentinel literals (`DBClusterNotFound`,
  `DBClusterAlreadyExists`, `DBSubnetGroupNotFound`, `DBClusterParameterGroupAlreadyExists`,
  `DBClusterSnapshotNotFound`, `DBClusterSnapshotAlreadyExists`, `DBClusterEndpointNotFound`,
  `DBClusterEndpointAlreadyExists`, `SubscriptionAlreadyExists`, `GlobalClusterNotFound`,
  `GlobalClusterAlreadyExists`, `InvalidDBInstanceStateFault`) as absent from neptune's real
  type/deserializer set. All are **tool false positives**: every backend error routes
  through the single `handleOpError`→`neptuneErrorCode()` mapping table in handler.go, which
  already carries the SDK-verified code for each sentinel (documented inline with the exact
  Fault-suffix trap this campaign targets — e.g. `DBInstanceNotFound` genuinely has no
  `Fault` suffix while `DBClusterNotFoundFault` does) and is the sole path to the wire; the
  `errors.go` literal is only ever used for `errors.Is` identity. No new fix needed.

## 2026-08-29 -- exhaustive indexed-list/filter-key request-parameter sweep

Every request-side indexed-list or filter-key parse site enumerated against
its own operation's serializer in `neptune@v1.48.4` (a different surface from
the 2026-08-15 response-wrapper-key pass above: this is what the handler
*reads off incoming requests*, not what it *writes into responses*).

**30 of 30 call sites checked, all resolved by hand** (small enough surface
that scripting wasn't needed): 9 `parseMemberList` call sites, 6
`parseNeptuneFilterValue(s)` call sites, and 15 more through five small
fixed-key helpers (`parseTagEntries` x8, `parseTagKeyMembers` x1,
`parseSubnetIDMembers` x2, `parseSourceIDMembers` x1, `parseParameterEntries`
x3) -- each helper's hardcoded key verified once against its serializer,
since every call site shares the same literal key.

**Two real bugs found, both fixed:**

1. **Wrong inner element name (shape 3).** `ModifyEventSubscription` and
   `DescribeEvents` both read `EventCategories.member.N`. The real serializer
   (`awsAwsquery_serializeDocumentEventCategoriesList`, serializers.go:4971-4972)
   wraps each entry in `EventCategory`, not the generic `member` -- so a real
   client's `EventCategories` was silently dropped on both ops. Notably,
   the sibling `SourceIds` field on `CreateEventSubscription` was *already*
   fixed to `SourceIds.SourceId.N` (see the comment on `parseSourceIDMembers`)
   while this identically-shaped field was not -- confirms the "don't infer
   from a sibling fix" warning cuts both ways.
2. **Wrong cardinality, list read as scalar (shape 2).** `parseNeptuneFilterValue`
   read only `Filters.Filter.N.Values.Value.1`; the real serializer
   (`awsAwsquery_serializeDocumentFilterValueList`, serializers.go:5012-5013)
   makes `Values` a repeated `Value` list of arbitrary length, so a filter
   with 2+ values behaved like a 1-value filter and silently excluded
   matches on every value after the first. Affected `DescribeDBClusters`
   (engine/engine-version/status), `DescribeDBInstances` (db-cluster-id),
   and `DescribePendingMaintenanceActions` (db-cluster-id/db-instance-id).
   Renamed to `parseNeptuneFilterValues` (returns `[]string`); `DBClusterFilters`
   fields and the two other filter parameters widened to `[]string`, matched
   via `slices.Contains`.

**Everything else already correct**, including several call sites carrying
an inline comment citing the exact serializer line that had *already* fixed
this same bug class in an earlier pass (`SourceIds.SourceId.N`,
`StaticMembers`/`ExcludedMembers.member.N`, `SubnetIds.SubnetIdentifier.N`) --
those are why this pass found only 2 new bugs rather than the higher count
an untouched service would show.

**FIXED 2026-08-30 (gopherstack-2jj4)**, previously left alone as a missing
feature: `CreateEventSubscription` never parsed `EventCategories` from the
request at all (real, optional input member, confirmed on
`CreateEventSubscriptionInput`) -- a parameter never read, not a wrong key.
`CreateEventSubscriptionInput`'s own serializer
(`awsAwsquery_serializeOpDocumentCreateEventSubscriptionInput`,
serializers.go:5967-5972) calls the identical
`awsAwsquery_serializeDocumentEventCategoriesList` used by
`ModifyEventSubscription` -- confirmed on this op's own serializer, not
inferred from that sibling -- so the wire key is the same
`EventCategories.EventCategory.N` shape (a wrapped list, not a bare
`member.N`), not a bare-vs-wrapped mismatch requiring different handling.
`handleCreateEventSubscription` now parses it via the same `parseMemberList`
helper and threads it through a widened `CreateEventSubscription` backend
signature (`sourceIDs, eventCategories []string`) into
`EventSubscription.EventCategoriesList`. Proven via
`TestCreateEventSubscription_EventCategories`
(wire_field_fixes_indexedlist_test.go), confirmed failing pre-fix (empty
list) via a real SDK client asserting the decoded
`EventSubscription.EventCategoriesList` on both the immediate response and a
subsequent `DescribeEventSubscriptions`.

Tests: `wire_field_fixes_indexedlist_test.go`, all three driving the real
typed SDK client and asserting on the decoded response. Confirmed failing
against unmodified code first (`git stash` of just the fixed source files,
run, `git stash pop`).

Gates: `go build`, `go vet`, `go test -race -count=1`, `golangci-lint run`
all clean for `services/neptune`; repo-wide `go vet` clean except a
pre-existing, uncommitted route53 signature mismatch from a concurrently
active agent working in that directory (not touched here).

## gopherstack-21my per-item field pass (2026-08-31, paired with s3control)

Confirmed protocol from `deserializers.go` before starting:
`awsAwsquery_deserializeOpError*` functions everywhere in the pinned SDK, so
neptune is `awsAwsquery_` -- the case-only class is live.

Prior passes (2026-08-15/29, documented above) already ran a real per-item
member-count check for `DBCluster` (44/44 against
`awsAwsquery_deserializeDocumentDBCluster`) and a wrapping-shape sweep
across the whole named-list-item convention this service uses. This pass
extended the same member-count technique to the families PARITY.md had
previously graded `wire: ok` from older, less exhaustive audits rather than
a byte-for-byte deserializer diff: `DBInstance` (54 real members),
`DBClusterSnapshot` (20), `DBSubnetGroup` (7), `DBClusterParameterGroup`
(4), `Parameter` (9), `EventSubscription` (10), `DBClusterEndpoint` (10).

**BUG (fixed), hard-failure-adjacent: `DBInstance` never emitted the
top-level `DbInstancePort` member.** `types.DBInstance` (neptune@v1.48.4
types/types.go:694) carries `DbInstancePort *int32` as a field genuinely
distinct from the nested `Endpoint.Port` -- the real deserializer
case-switches on `"DbInstancePort"` separately from `"Endpoint"`
(`awsAwsquery_deserializeDocumentDBInstance`). `xmlDBInstance`
(handler_db_instances.go) only ever emitted the port nested under
`Endpoint>Port`; the top-level field was absent from the struct entirely
(not a naming bug -- the element was never there), so every real client's
`DBInstance.DbInstancePort` decoded `nil` regardless of the tracked port.
Since it's a pointer field in the client's type, this is the "pointer
decodes nil" signature this campaign has called out as more serious than a
blank string -- any caller dereferencing it without a nil check panics.
Fixed: `toXMLInstance` now also sets the new `DBInstancePort` field
(`xml:"DbInstancePort"`) from the same `inst.Port` value already used for
`Endpoint>Port` -- single shared conversion function, so `CreateDBInstance`,
`DescribeDBInstances`, and every other DBInstance-emitting op get it at
once; no sibling disagreement possible here since there's only one
converter. Test: `TestCreateDBInstance_DbInstancePort`
(wire_field_fixes_test.go), creates a cluster+instance via the real SDK
client, asserts `DbInstancePort` is non-nil and equals 8182 on both the
`CreateDBInstance` response and a subsequent `DescribeDBInstances`;
confirmed failing pre-fix (`require.NotNil` failed, field was nil).

**Everything else checked this pass came back clean at the per-item
layer**: `DBClusterSnapshot` (14 of 20 real members emitted; the other 6 --
`AvailabilityZones`, `LicenseModel`, `MasterUsername`,
`SourceDBClusterSnapshotArn`, `StorageType`, plus `DBClusterSnapshot`
itself already known -- have no backing field anywhere on the
`DBClusterSnapshot` backend model, genuine unmodeled gaps, not
tracked-but-dropped), `DBSubnetGroup` (6 of 7; `SupportedNetworkTypes` is
the pre-existing documented gap above), `DBClusterParameterGroup` (4 of 4),
`Parameter` (9 of 9), `EventSubscription` (10 of 10), `DBClusterEndpoint`
(10 of 10, including confirming the odd-looking but genuinely correct
per-item element name `DBClusterEndpointList` -- verified against
`awsAwsquery_deserializeDocumentDBClusterEndpointList`, which really does
case-switch on that literal string for each list member, not `member` or
`DBClusterEndpoint`).

No case-only mismatch found this pass. No sibling (singular vs. list)
disagreement found for any family checked -- neptune's DBInstance/
DBClusterSnapshot/DBClusterParameterGroup/Parameter/EventSubscription/
DBClusterEndpoint all route Create and Describe/List through the same
shared XML struct and, in most cases, the same converter function, which
structurally forecloses the "list emits a subset of what singular emits"
trap this campaign found repeatedly elsewhere.

Not reached this pass: `GlobalCluster` (already had its own 2026-08-29
member-count pass), `ClusterEndpoint`'s request-parsing side (already swept
2026-08-29), `Events`/`Maintenance`/`StaticCatalog` families.

Gates: see the combined s3control+neptune gate note in
`services/s3control/PARITY.md`'s matching 2026-08-31 entry -- both services
build/vet/test/lint clean; repo-wide `go vet ./...` currently fails only in
`services/ec2` (a different agent's concurrent in-progress, uncommitted
work, confirmed via `git status --short services/ec2`), not touched here.

## 2026-08-31 -- gopherstack-6flj/21my: ops never named in this file

Computed the queue directly: every `List*`/`Describe*` op in
`neptune@v1.48.4`'s `api_op_*.go` files whose literal name never appears
anywhere in this PARITY.md. Seven such ops: `DescribeDBClusterEndpoints`,
`DescribeDBClusterParameterGroups`, `DescribeDBClusterSnapshots`,
`DescribeDBParameterGroups`, `DescribeDBSubnetGroups`,
`DescribeEventCategories`, `ListTagsForResource`. Protocol re-confirmed:
`awsAwsquery_` throughout `deserializers.go` (query/XML,
`strings.EqualFold` case-folded), matching this file's existing Notes.

Four of the seven (`DescribeDBClusterEndpoints`, `DescribeDBClusterParameterGroups`,
`DescribeDBClusterSnapshots`, `DescribeDBSubnetGroups`) already had a
per-item member-count sweep against their family types (`DBClusterEndpoint`
10/10, `DBClusterParameterGroup` 4/4, `DBClusterSnapshot` 14/20 tracked,
`DBSubnetGroup` 6/7 tracked) recorded under the "gopherstack-21my per-item
field pass (2026-08-31, paired with s3control)" section above -- that pass
checked the type, this pass independently re-verified the wrapper key each
of these four *operations* emits it under (`DBClusterEndpoints`,
`DBClusterParameterGroups`, `DBClusterSnapshots`, `DBSubnetGroups`, all
confirmed against `awsAwsquery_deserializeOpDocumentDescribe*Output`) --
all four correct, no new findings.

`DescribeDBParameterGroups`, `DescribeEventCategories`,
`ListTagsForResource` had not been swept at either layer before. Full
wrapper-key and per-item sweep:

- `DescribeDBParameterGroups`: wraps `DBParameterGroups` (correct); item
  type `DBParameterGroup` has exactly 4 real members
  (`awsAwsquery_deserializeDocumentDBParameterGroup`,
  deserializers.go:15751-15790) -- `DBParameterGroupArn`,
  `DBParameterGroupFamily`, `DBParameterGroupName`, `Description`, all 4
  emitted correctly (`xmlDBParameterGroup`, handler_parameter_groups.go).
  Clean.
- `DescribeEventCategories`: wraps `EventCategoriesMapList` (correct); item
  wrapper `EventCategoriesMap` (correct) with `SourceType`+`EventCategories`
  (a nested `EventCategory`-wrapped list, correct) -- all confirmed against
  `awsAwsquery_deserializeDocumentEventCategoriesMapList`/
  `...EventCategoriesMap`/`...EventCategoriesList`. This op's response is
  static/hardcoded (4 source types), which is legitimate static-catalog
  behavior, same class already documented for `DescribeDBEngineVersions`
  elsewhere in this file -- not a stub. Clean.
- `ListTagsForResource`: wraps `TagList` (correct); item `Tag` has 2
  members, `Key`/`Value` (`awsAwsquery_deserializeDocumentTag`,
  deserializers.go:22863-22876), both emitted correctly via the shared
  `pkgs/tags.KV` type. Clean.

**No bugs found in this batch.** No wrapper-key mismatch, no per-item field
mismatch, no transposition, no case-only mismatch, no element emitted that
isn't a real member, no hard decode error. All seven ops in this queue are
genuinely clean at both layers -- consistent with this service's very
recent (same-day) deep per-item sweep already having covered most of the
adjacent surface (`DBInstance.DbInstancePort` fix, etc., documented above).

No web pages fetched this pass (SDK lookups went through the pinned module
cache only).

Gates: `go build ./services/neptune/...`, `go vet ./...` (repo-wide,
clean), `go test -race -count=1 ./services/neptune/...` (pass, no new
tests -- no bug found to write a regression test for), `golangci-lint run
./services/neptune/...` (0 issues). No source changes this pass.

## 2026-09-07 -- gopherstack-ucus: CreateDBInstance dropped DBSubnetGroupName

`handleCreateDBInstance` never read `DBSubnetGroupName` off the wire, so a
caller-supplied value was silently discarded and every instance reported
its cluster's subnet group instead, even when the request explicitly asked
for a different one.

`api_op_CreateDBInstance.go`'s doc comment for the field ("A DB subnet
group to associate with this DB instance. If there is no DB subnet group,
then it is a non-VPC DB instance.") does not itself document
inherit-from-cluster as the default for an omitted value -- so the
cluster-inheritance behavior already in this backend is this backend's own
reasonable interpretation (every Neptune instance belongs to a cluster),
not something asserted by the SDK doc. The real, doc-confirmed defect was
narrower: an *explicit* value being ignored outright. Verdict: bug is
"ignoring an explicit value", not "inheriting when omitted" -- the
omitted-value behavior is unchanged by this fix.

Fix: `DBInstanceCreateOptions` gained a `DBSubnetGroupName` field, the
handler now parses it off the form (`vals.Get("DBSubnetGroupName")`), and
`CreateDBInstance` validates it against the existing subnet-group store
(`ErrSubnetGroupNotFound`, wire code `DBSubnetGroupNotFoundFault`,
confirmed present in `deserializeOpErrorCreateDBInstance`) before letting
an explicit non-empty value win over the cluster's; an omitted value still
falls back to the cluster's, as before. The cluster-inherit branch was
extracted into `instanceClusterInherited` to keep `CreateDBInstance` under
the gocognit threshold.

Not touched: `xmlDBInstance.DBSubnetGroupName` still serializes as a bare
`<DBSubnetGroup>name</DBSubnetGroup>` string, while real
`types.DBInstance.DBSubnetGroup` is a full `*DBSubnetGroup` struct (name,
description, VPC ID, subnets). Resolving the stored name into that full
shape on `DescribeDBInstances`/`CreateDBInstance` responses is a separate,
larger gap this pass did not take on -- flagging for a follow-up issue.

Regression tests (`handler_db_instances_test.go`,
`TestHandler_CreateDBInstance_DBSubnetGroupName`, HTTP-handler level):
`explicit_name_overrides_cluster`, `omitted_defaults_to_cluster`,
`nonexistent_name_rejected`. Reverting the fix while keeping the tests
failed 2 of 3 (`explicit_name_overrides_cluster`,
`nonexistent_name_rejected`; `omitted_defaults_to_cluster` passed both
before and after, since that path was never broken).

Gates: `go test -race -count=1 ./services/neptune/...` (pass);
`golangci-lint run ./services/neptune/...` (0 issues). `go test -count=1
./pkgs/persistence/...` run read-only, unaffected -- no field was added to
a persisted struct (`DBInstanceCreateOptions` is a transient parameter
struct, never part of the persistence DTO registry).

## 2026-09-07 -- gopherstack-qdqg: DescribeDBInstances emitted DBSubnetGroup as a bare name

Follow-up to the gap flagged by the gopherstack-ucus entry above:
`xmlDBInstance` serialized `DBSubnetGroup` as a bare
`<DBSubnetGroup>name</DBSubnetGroup>` string on every op returning a
`DBInstance` (Create/Describe/Modify/Delete/RebootDBInstance).

Verified against the pinned SDK (`aws-sdk-go-v2/service/neptune@v1.48.4`):

- `types.DBInstance.DBSubnetGroup` (`types/types.go:690`) is
  `*types.DBSubnetGroup`, a struct:
  ```go
  type DBSubnetGroup struct {
      DBSubnetGroupArn         *string
      DBSubnetGroupDescription *string
      DBSubnetGroupName        *string
      SubnetGroupStatus        *string
      Subnets                  []Subnet
      SupportedNetworkTypes    []string
      VpcId                    *string
  }
  ```
- `types.DBCluster.DBSubnetGroup` (`types/types.go:165`) really is a bare
  `*string` -- the asymmetry in the issue was real, not a misreading.
  Confirmed against each type's deserializer, not just the struct decl:
  `awsAwsquery_deserializeDocumentDBInstance` dispatches its
  `DBSubnetGroup` case to
  `awsAwsquery_deserializeDocumentDBSubnetGroup` (a nested-element
  decoder, `deserializers.go:16439`), while
  `awsAwsquery_deserializeDocumentDBCluster`'s `DBSubnetGroup` case calls
  `decoder.Value()` directly (a scalar read,
  `deserializers.go:11784` region). `Subnets` is a real list member,
  wrapped `<Subnets><Subnet>...</Subnet></Subnets>` (confirmed via
  `awsAwsquery_deserializeDocumentSubnetList`, `deserializers.go:22490` --
  member name `Subnet`, not the generic `member`). `types.Subnet` has
  `SubnetIdentifier`, `SubnetStatus`, and `SubnetAvailabilityZone`
  (`*types.AvailabilityZone{Name *string}`).

What data actually exists: `subnet_groups.go`'s `DBSubnetGroup` model
(`models.go`) stores `DBSubnetGroupName`, `DBSubnetGroupArn`,
`DBSubnetGroupDescription`, `VpcID`, `Status`, and `SubnetIDs
([]string`, opaque identifiers only -- no AZ or CIDR data). This is richer
than the issue anticipated: not just the name.

Fix: `xmlDBInstance.DBSubnetGroupName string` (tag
`xml:"DBSubnetGroup,omitempty"`) replaced with `DBSubnetGroup
*xmlDBSubnetGroup`, reusing the same `xmlDBSubnetGroup` type and
`toXMLSubnetGroup` converter the `CreateDBSubnetGroup`/
`DescribeDBSubnetGroups`/`ModifyDBSubnetGroup` responses already use,
instead of duplicating the shape. `toXMLInstance` became a `*Handler`
method (`h.toXMLInstance(ctx, inst)`, all 5 call sites updated) so it can
resolve the instance's subnet-group name against the real store via a new
`h.xmlInstanceSubnetGroup(ctx, name)` helper (`nil` name or a lookup miss
both correctly omit the element, matching AWS's own optional field).

Populated from real state: `DBSubnetGroupName`, `DBSubnetGroupArn`,
`DBSubnetGroupDescription`, `VpcId`, `SubnetGroupStatus`, and
`Subnets>Subnet>SubnetIdentifier` (one per stored subnet ID). Left
unpopulated for lack of a source (same gap the subnet-group endpoints
already disclose): `Subnet.SubnetAvailabilityZone`, `Subnet.SubnetStatus`,
and `DBSubnetGroup.SupportedNetworkTypes` -- this backend tracks subnets
as opaque ID strings only, no AZ/CIDR data to compute them from honestly.

Not touched: `types.DBCluster.DBSubnetGroup` is confirmed a bare
`*string`, so `xmlDBCluster.DBSubnetGroupName` (`handler_db_clusters.go`,
tag `xml:"DBSubnetGroup,omitempty"`) is unchanged.

Regression tests (`handler_db_instances_test.go`, HTTP-handler level,
asserting the actual XML text, not backend state):
- `TestHandler_DescribeDBInstances_DBSubnetGroupShape` (new): creates a
  subnet group with a VPC ID, description, and 2 subnet IDs, attaches it
  to a cluster/instance, and asserts the nested
  `<DBSubnetGroup><DBSubnetGroupName>`/`<DBSubnetGroupDescription>`/
  `<VpcId>`/`<SubnetGroupStatus>`/`<Subnets><Subnet><SubnetIdentifier>`
  element text, plus a `NotContains` on the old bare-string form.
- `TestHandler_DescribeDBClusters_DBSubnetGroupStaysBareString` (new
  guard): asserts `DescribeDBClusters` still emits
  `<DBSubnetGroup>name</DBSubnetGroup>`. This test passes both before and
  after this change, by design -- it exists to catch a future "fix both
  for consistency" regression, not to prove this pass's fix.
- `TestHandler_CreateDBInstance_DBSubnetGroupName`'s
  `explicit_name_overrides_cluster` and `omitted_defaults_to_cluster`
  subtests (pre-existing, from gopherstack-ucus) asserted the bare-string
  shape (`<DBSubnetGroup>instance-sg</DBSubnetGroup>`) and would have kept
  passing against the bug forever; corrected to assert
  `<DBSubnetGroup><DBSubnetGroupName>instance-sg</DBSubnetGroupName>`
  instead -- strengthened, not weakened: still fails against a bare
  string, and now additionally fails if the nested element is missing or
  misnamed. `nonexistent_name_rejected` (input validation, not a wire-shape
  assertion) was unaffected.

Reverted `handler_db_instances.go` to its pre-fix content while keeping
all of the above tests: `TestHandler_DescribeDBInstances_DBSubnetGroupShape`
and both corrected `TestHandler_CreateDBInstance_DBSubnetGroupName`
subtests failed (6 total assertion failures across the 3 tests);
`TestHandler_DescribeDBClusters_DBSubnetGroupStaysBareString` passed, as
expected. Restored the fix afterward; full suite green again.

No field was added to any persisted struct (`xmlDBInstance` and
`xmlDBSubnetGroup` are wire-only types, never registered in
`persistence.go`'s DTO registry) -- the `pkgs/persistence` guard does not
apply to this change.

Gates: `go build ./services/neptune/...` (clean); `go test -race
-count=1 ./services/neptune/...` (pass); `golangci-lint run
./services/neptune/...` (0 issues, after moving the new
`*xmlDBSubnetGroup` field to the front of `xmlDBInstance` to satisfy
`fieldalignment`, which regressed the struct from 224 to 232 leading
pointer bytes when the field was appended after the existing string run).

## 2026-09-12 (typed client coverage, gopherstack-n3zi)

Drove all 38 previously-typed-client-uncovered ops through a real
aws-sdk-go-v2 client in `realclient_cluster_instance_paramgroup_test.go`: DB cluster
lifecycle and roles (ModifyDBCluster/StopDBCluster/StartDBCluster/
AddRoleToDBCluster/RemoveRoleFromDBCluster/PromoteReadReplicaDBCluster),
FailoverDBCluster (with a real writer+reader pair),
RestoreDBClusterToPointInTime, and ModifyDBClusterEndpoint, DB instance ops
(ModifyDBInstance/
RebootDBInstance/DescribeDBEngineVersions/
DescribeOrderableDBInstanceOptions/DescribeValidDBInstanceModifications/
DescribePendingMaintenanceActions), the DB cluster parameter group family
(CopyDBClusterParameterGroup/DeleteDBClusterParameterGroup/
DescribeDBClusterParameterGroups/DescribeDBClusterParameters/
ModifyDBClusterParameterGroup/ResetDBClusterParameterGroup), the DB
parameter group family (CopyDBParameterGroup/DeleteDBParameterGroup/
DescribeDBParameterGroups/DescribeDBParameters/ResetDBParameterGroup), the
DB cluster snapshot family (CopyDBClusterSnapshot/DeleteDBClusterSnapshot/
DescribeDBClusterSnapshots), the event subscription family
(AddSourceIdentifierToSubscription/
RemoveSourceIdentifierFromSubscription/DeleteEventSubscription/
DescribeEventCategories), the DB subnet group family
(DeleteDBSubnetGroup/DescribeDBSubnetGroups/ModifyDBSubnetGroup), and
AddTagsToResource/RemoveTagsFromResource.

**Zero bugs found** -- every op passed on the first correctly-shaped
request, decoded values asserted throughout (role ARNs after
Add/RemoveRoleToDBCluster, writer-flip after FailoverDBCluster, modified
parameter values round-tripping through DescribeDBClusterParameters,
subnet counts after ModifyDBSubnetGroup, tag presence/absence after
Add/RemoveTagsFromResource). Consistent with this service's own recorded
history of prior dedicated wire-fidelity passes (parameter-group,
DBSubnetGroup, and DBInstance shape audits already referenced above) --
the thick-prior-audit / thin-bug-yield correlation this campaign's notes
have repeatedly observed elsewhere.

No persisted struct field was added, removed, or retyped -- no
`snapshot_inventory.json` change needed, confirmed by
`TestSnapshotVersionGuard` staying green. No version bump.

Gates: `go build ./...` (whole module, clean). `go vet
./services/neptune/...` clean. `go test -race -count=1
./services/neptune/...` and `./pkgs/persistence/...` clean (no snapshot
diff). `golangci-lint run --new-from-rev=HEAD ./services/neptune/...` 0
issues. `go run ./cmd/paritylint` stayed at 0 FAIL
(missing-items-still-open) throughout. `items_still_open` unchanged (no
new gap disclosed; no listed gap touched).

## 2026-09-17 (bd gopherstack-xhu2t, reqfielddiff tier-1 sweep)

reqfielddiff tier-1 26 -> 4. Fixed, typed-client-proven: DBInstance
BackupRetentionPeriod/VpcSecurityGroups (cluster-inherited, like
NetworkType)/DBSecurityGroups/MonitoringInterval+MonitoringRoleArn/Iops/
DBPortNumber; ModifyDBCluster DBInstanceParameterGroupName (propagates to
member instances) and ApplyImmediately; DeleteDBInstance
SkipFinalSnapshot conflict validation; RestoreDBClusterToPointInTime
RestoreToTime/UseLatestRestorableTime exclusivity; CopyDBClusterSnapshot.
CopyTags; DescribeDBEngineVersions.DefaultOnly; Marker/MaxRecords wired on
8 Describe ops. Recorded: DescribeDBClusterSnapshots IncludePublic/
IncludeShared, DeleteDBInstance final-snapshot creation (see
items_still_open). False positive: CreateDBInstance.KmsKeyId/
VpcSecurityGroupIds (see items_still_open).

## 2026-10-03 (reqfielddiff tier-1 re-check)

DescribeDBClusterSnapshots IncludePublic/IncludeShared stay unenforced (no foreign-account snapshots exist in the
single-account backend) and CreateDBInstance VpcSecurityGroupIds/KmsKeyId stay cluster-inherited; no code change.

## 2026-10-03 (gopherstack-uox6, value-semantics sweep)

FIXED: DescribeDBClusters ignored the documented `db-cluster-id` filter (identifiers and ARNs) and DescribeDBInstances honoured `db-cluster-id` for identifiers only and had no `engine` filter (`api_op_DescribeDBClusters.go:43-53`, `api_op_DescribeDBInstances.go:48-58`). Proven by `describe_filters_test.go`. `DescribeDBInstances` now takes `DBInstanceFilters` instead of a bare cluster-id slice.
Recorded: DBClusterIdentifier/DBInstanceIdentifier are documented "not case-sensitive"; lookups here are exact-match (a lowercasing change touches every key and persisted state, not done).

## 2026-10-04 (gopherstack-jrfzw multi-region)

Audited for region isolation: same-named resources in two regions coexist and list per region; no code change. Proof: `TestRegionIsolation/neptune`.

## 2026-10-05 (reqfielddiff tier-2 filters)

FIXED: DescribeDBClusterEndpoints applies `db-cluster-endpoint-type`/`-custom-type`/`-id`/`-status` (neptune@v1.48.4 api_op_DescribeDBClusterEndpoints.go:42-51), results ordered by identifier. The other 14 flagged `Filters` members are false positives: the SDK documents them as not currently supported. Proof: `TestDescribeDBClusterEndpoints_Filters`.

## 2026-10-05 (gopherstack-1jkv Marker check)

applyNeptuneMarker restarts at page one on a malformed Marker. neptune@v1.48.4 declares no invalid-Marker error (types/errors.go has no InvalidParameterValue), so there is no documented code to return; recorded, not changed.

## 2026-10-05 (reqfielddiff tier-1/2 pass 8)

False positives: every flagged Describe*/ListTagsForResource Filters member is documented 'Not currently supported' in neptune@v1.48.4. IncludePublic/IncludeShared stay recorded (single account).

## 2026-10-05 (reqfielddiff -adjudicated tier-2)

- DescribeDBClusterParameterGroups.Filters: unsupported per SDK, documented "not currently supported" (neptune@v1.48.4 api_op_DescribeDBClusterParameterGroups.go:42).
- DescribeDBClusterParameters.Filters: unsupported per SDK, documented "not currently supported" (neptune@v1.48.4 api_op_DescribeDBClusterParameters.go:42).
- DescribeDBClusterSnapshots.Filters: unsupported per SDK, documented "not currently supported" (neptune@v1.48.4 api_op_DescribeDBClusterSnapshots.go:54).
- DescribeDBEngineVersions.Filters: unsupported per SDK, documented "not currently supported" (neptune@v1.48.4 api_op_DescribeDBEngineVersions.go:51).
- DescribeDBParameterGroups.Filters: unsupported per SDK, documented "not currently supported" (neptune@v1.48.4 api_op_DescribeDBParameterGroups.go:41).
- DescribeDBParameters.Filters: unsupported per SDK, documented "not currently supported" (neptune@v1.48.4 api_op_DescribeDBParameters.go:41).
- DescribeDBSubnetGroups.Filters: unsupported per SDK, documented "not currently supported" (neptune@v1.48.4 api_op_DescribeDBSubnetGroups.go:41).
- DescribeEngineDefaultClusterParameters.Filters: unsupported per SDK, documented "not currently supported" (neptune@v1.48.4 api_op_DescribeEngineDefaultClusterParameters.go:38).
- DescribeEngineDefaultParameters.Filters: unsupported per SDK, documented "not currently supported" (neptune@v1.48.4 api_op_DescribeEngineDefaultParameters.go:38).
- DescribeEventCategories.Filters: unsupported per SDK, documented "not currently supported" (neptune@v1.48.4 api_op_DescribeEventCategories.go:32).
- DescribeEventSubscriptions.Filters: unsupported per SDK, documented "not currently supported" (neptune@v1.48.4 api_op_DescribeEventSubscriptions.go:36).
- DescribeEvents.Filters: unsupported per SDK, documented "not currently supported" (neptune@v1.48.4 api_op_DescribeEvents.go:54).
- DescribeOrderableDBInstanceOptions.Filters: unsupported per SDK, documented "not currently supported" (neptune@v1.48.4 api_op_DescribeOrderableDBInstanceOptions.go:45).

## 2026-10-05 (pass 7, gopherstack-9x62)

FIXED: ModifyDBCluster/ModifyDBInstance NewDBClusterIdentifier/NewDBInstanceIdentifier rename (ARN, endpoints, tags, roles, members, custom endpoints and global-cluster membership follow). CreateDBCluster/RestoreDBCluster* EnableCloudwatchLogsExports and ModifyDBCluster CloudwatchLogsExportConfiguration persist and emit EnabledCloudwatchLogsExports. ModifyDBCluster enforces AllowMajorVersionUpgrade (InvalidParameterCombination). AddRoleToDBCluster keeps FeatureName. Copy*ParameterGroup/CopyDBClusterSnapshot apply Tags. ModifyDBInstance keeps CACertificateIdentifier. FailoverGlobalCluster rejects AllowDataLoss with Switchover. RestoreDBClusterToPointInTime validates RestoreType. DescribeDBEngineVersions applies Engine/EngineVersion/DBParameterGroupFamily; DescribeEventCategories applies SourceType. Proof: dropped_members_sdk_test.go.

Adjudicated (reqfielddiff -adjudicated), unchanged:
- CreateDBInstance.AllocatedStorage: documented "Not supported by Neptune." (api_op_CreateDBInstance.go:68).
- CreateDBInstance.MasterUsername: documented "Not supported by Neptune." (api_op_CreateDBInstance.go:194).
- CreateDBInstance.MasterUserPassword: documented "Not supported by Neptune." (api_op_CreateDBInstance.go:191).
- CreateDBInstance.CharacterSetName: documented "(Not supported by Neptune)" (api_op_CreateDBInstance.go:103).
- CreateDBInstance.DBName: documented "Not supported." (api_op_CreateDBInstance.go:110).
- CreateDBInstance.EnablePerformanceInsights: documented "(Not supported by Neptune)" (api_op_CreateDBInstance.go:159).
- CreateDBInstance.OptionGroupName: documented "(Not supported by Neptune)" (api_op_CreateDBInstance.go:219).
- CreateDBInstance.PerformanceInsightsKMSKeyId: documented "(Not supported by Neptune)" (api_op_CreateDBInstance.go:222).
- ModifyDBInstance.AllocatedStorage: documented "Not supported by Neptune." (api_op_ModifyDBInstance.go:43).
- ModifyDBInstance.StorageType: documented "Not applicable", storage type is managed by the DB cluster (api_op_ModifyDBInstance.go:293).
- ModifyDBInstance.VpcSecurityGroupIds: documented "Not applicable", managed by the DB cluster via ModifyDBCluster (api_op_ModifyDBInstance.go:311).
- ModifyDBInstance.Domain: documented "Not supported." (api_op_ModifyDBInstance.go:149).
- ModifyDBInstance.DomainIAMRoleName: documented "Not supported" (api_op_ModifyDBInstance.go:152).
- ModifyDBInstance.EnablePerformanceInsights: documented "(Not supported by Neptune)" (api_op_ModifyDBInstance.go:166).
- ModifyDBInstance.LicenseModel: documented "Not supported by Neptune." (api_op_ModifyDBInstance.go:183).
- ModifyDBInstance.MasterUserPassword: documented "Not supported by Neptune." (api_op_ModifyDBInstance.go:186).
- ModifyDBInstance.OptionGroupName: documented "(Not supported by Neptune)" (api_op_ModifyDBInstance.go:230).
- ModifyDBInstance.PerformanceInsightsKMSKeyId: documented "(Not supported by Neptune)" (api_op_ModifyDBInstance.go:233).
- RestoreDBClusterFromSnapshot.DatabaseName: documented "Not supported." (api_op_RestoreDBClusterFromSnapshot.go:98).
- RestoreDBClusterFromSnapshot.OptionGroupName: documented "(Not supported by Neptune)" (api_op_RestoreDBClusterFromSnapshot.go:149).
- RestoreDBClusterToPointInTime.OptionGroupName: documented "(Not supported by Neptune)" (api_op_RestoreDBClusterToPointInTime.go:130).
- CopyDBClusterSnapshot.PreSignedUrl: documented "Not currently supported" (api_op_CopyDBClusterSnapshot.go:94).
- CreateDBCluster.PreSignedUrl: documented "not currently supported" (api_op_CreateDBCluster.go:182).
- CreateDBCluster.CharacterSetName: documented "(Not supported by Neptune)" (api_op_CreateDBCluster.go:78).
- CreateDBCluster.MasterUserPassword: documented "Not supported by Neptune." (api_op_CreateDBCluster.go:157).
- CreateDBCluster.OptionGroupName: documented "(Not supported by Neptune)" (api_op_CreateDBCluster.go:174).
- ModifyDBCluster.MasterUserPassword: documented "Not supported by Neptune." (api_op_ModifyDBCluster.go:126).
- ModifyDBCluster.OptionGroupName: documented "Not supported by Neptune." (api_op_ModifyDBCluster.go:153).
- CopyDBClusterSnapshot.SourceRegion: only feeds the PreSignedUrl generation the SDK middleware performs; cross-region copy is not modeled.
- CreateDBCluster.SourceRegion: only feeds the PreSignedUrl generation the SDK middleware performs; cross-region replicas are not modeled.
- CreateDBCluster.ReplicationSourceIdentifier: read-replica clusters need replication between clusters, which is not modeled; accepting it would fabricate a replica.
- CreateDBInstance.Domain: Active Directory domain join is not modeled and the SDK gives no Neptune support statement; unverified against real AWS.
- CreateDBInstance.DomainIAMRoleName: same as Domain; unverified against real AWS.
- ModifyDBInstance.DomainIAMRoleName: see Domain; documented "Not supported".
- CreateDBInstance.LicenseModel: the SDK lists RDS license values and no Neptune statement; unverified against real AWS.
- CreateDBInstance.TdeCredentialArn: TDE key stores are not modeled; unverified against real AWS.
- CreateDBInstance.TdeCredentialPassword: TDE key stores are not modeled; unverified against real AWS.
- CreateDBInstance.Timezone: time zones are not modeled for Neptune; unverified against real AWS.
- ModifyDBInstance.TdeCredentialArn: TDE key stores are not modeled; unverified against real AWS.
- ModifyDBInstance.TdeCredentialPassword: TDE key stores are not modeled; unverified against real AWS.
- CreateDBInstance.EnableCloudwatchLogsExports: log exports are applied on the cluster (CreateDBCluster/ModifyDBCluster); the instance-level member is unverified against real AWS and left unapplied.
- ModifyDBInstance.CloudwatchLogsExportConfiguration: log exports are applied on the cluster (ModifyDBCluster); the instance-level member is unverified against real AWS and left unapplied.
- ModifyDBInstance.AllowMajorVersionUpgrade: engine versions are changed through ModifyDBCluster, where the flag is enforced; the instance-level flag is unverified against real AWS.
- RemoveRoleFromDBCluster.FeatureName: a role keeps one stored feature and removal ignores the name; real AWS likely answers DBClusterRoleNotFound for a mismatch, unverified.
- RebootDBInstance.ForceFailover: instances are never Multi-AZ here, so there is no failover to force.
- DescribeDBEngineVersions.ListSupportedCharacterSets: the catalog carries no character sets for Neptune.
- DescribeDBEngineVersions.ListSupportedTimezones: the catalog carries no time zones for Neptune.
- DescribeOrderableDBInstanceOptions.LicenseModel: orderable options emit no LicenseModel/Vpc values; real values are unverified, so none are invented or filtered.
- DescribeOrderableDBInstanceOptions.Vpc: see LicenseModel: orderable options emit no Vpc value, so the filter has nothing to match.

## 2026-10-05 (undeclared response members)

DBCluster no longer emits EngineMode or MasterUserManagedSecret; neither exists on neptune@v1.48.4 DBCluster or Create/ModifyDBClusterInput. The backend fields stay.

## 2026-10-10 realism pass

Same message/pagination/lifecycle changes as DocDB. CreateDBCluster rejects Engine other than neptune; DBInstanceClass and DBSubnetGroupName are validated; DbClusterResourceId is now random and instances carry DbiResourceId. DeleteDBCluster still cascades to instances (the backend forbids deleting a cluster's last instance, so rejecting would make clusters undeletable). `SetLifecycleDelay` needs root wiring. Proof: `TestSDK_CreateValidation`, `TestSDK_ResourceIDsAndNotFound`, `TestSDK_DescribePagination`, `TestSDK_CreateReportsCreatingUntilDelay`.

## 2026-10-12 deep realism pass

DeleteDBCluster/DeleteDBInstance return `deleting`. DBInstance reports `DBParameterGroups` with the group name (default `default.neptune1.3`) and `ParameterApplyStatus` (the empty `<DBParameterGroup/>` element is gone); `DBClusterMembers` carry `DBClusterParameterGroupStatus` and `PromotionTier`. A static parameter change on a cluster/instance parameter group, or switching a cluster/instance group, sets `pending-reboot` until RebootDBInstance. CreateDBCluster/ModifyDBCluster reject an unknown DBClusterParameterGroupName with `DBClusterParameterGroupNotFound`. No Gremlin/SPARQL endpoint is backed here; `neptune-graph` is not a service in this repo. Tests: param_reboot_flow_sdk_test.go.

### 2026-10-20 Bolt and openCypher persistence

The cluster port sniffs each connection: the Bolt preamble `60 60 B0 17` goes to `pkgs/bolt`, anything else to the HTTP front. `pkgs/bolt` serves Bolt 4.4 and 5.0-5.4 (version ranges, chunked messages with bounded sizes, bounded PackStream decoding, HELLO/LOGON/LOGOFF, RUN/PULL/DISCARD with `has_more`, BEGIN/COMMIT/ROLLBACK, RESET/GOODBYE/TELEMETRY, ROUTE returning the cluster endpoint). Nodes, relationships and paths map to Bolt structures (element ids from 5.0); failures carry `Neo.ClientError.*` codes with the Neptune exception name in the message. Each cluster's openCypher graph now lives on the backend and is saved in the snapshot as `openCypherGraphs` (additive, integer/float types preserved); it is dropped with the cluster. Proven by `pkgs/bolt/*_test.go`, `bolt_front_test.go` and `opencypher/persist_test.go`.

## 2026-10-22 (gopherstack-cefu7.95, in-process Gremlin)

ADDED: `services/neptune/gremlin`, an in-process Gremlin server over the same `opencypher.Graph` the openCypher and Bolt fronts use, so one property graph (vertex labels with `::`, edge types, properties) is visible to all three languages and is persisted with the cluster. `--neptune-engine=embedded` serves it with no container runtime; `--neptune-engine=docker` now uses it too unless `NEPTUNE_GREMLIN=container` keeps the stock Gremlin Server container (proxied at `/gremlin` as before).
Protocol: WebSocket `/gremlin` on the cluster port (alongside HTTP and Bolt), ops `eval` and `bytecode`, GraphBinary v1, GraphSON v3 and v2, statuses 200/204/206 (batched, `batchSize` honoured, default 64), 499/597/598/500 with a Neptune-shaped JSON status message; HTTP `GET|POST /gremlin` (GraphSON v3, v2 via Accept) with 400/500 `{requestId, code, detailedMessage}` errors; `/gremlin/status` list/get/cancel. Each request is one transaction: failures roll the graph back.
Proven by `services/neptune/gremlin/*_test.go` and, with the real `gremlin-go` v3.7.7 driver (GraphBinary bytecode and string eval) plus Bolt and openCypher HTTP cross-language checks, `services/neptune/gremlin_front_test.go`.

### 2026-10-29 data-plane IAM authentication

Clusters with IAMDatabaseAuthenticationEnabled require a SigV4 signature with service `neptune-db` (credential-scope region = cluster region, X-Amz-Date within 5 minutes) on Gremlin HTTP, Gremlin WebSocket (signed upgrade headers), openCypher HTTP, the status routes and Bolt (basic password = the documented JSON of Authorization/HttpMethod/X-Amz-Date/Host/X-Amz-Security-Token for GET /opencypher). Failures return 403 AccessDeniedException (Bolt: Neo.ClientError.Security.Unauthorized / Forbidden). With `--enforce-iam`, query steps map to neptune-db:ReadDataViaQuery / WriteDataViaQuery / DeleteDataViaQuery (per the "Using query actions" rules), status to GetQueryStatus and DELETE to CancelQuery, against `arn:aws:neptune-db:<region>:<account>:<DbClusterResourceId>/*`, with the `neptune-db:QueryLanguage` condition key. Without `--enforce-iam` any validly signed known caller is admitted. Not modelled: presigned-query signatures, SPARQL/loader/ML/export actions (routes absent), and WebSocket frames on the docker-proxied Gremlin Server (handshake needs read only).

## 2026-11-06 (gopherstack-fctrp, Gremlin math/sample/coin/tree/sack/subgraph/index)

ADDED to `services/neptune/gremlin`: `math()`, `sample()` (global with an optional weighting by(), and `local`), a real `coin(p)` (it was an always-true stub), `tree()`/`tree(key)` with per-depth by() rotation, `withSack()` plus `sack()`/`sack(Operator).by()`, `subgraph(key)` with multi-key `cap()`, and `index()`.

Evidence. Neptune `gremlin-step-support.html` (fetched 2026-11-06): `math`, `sample`, `coin`, `tree` are listed as supported and executed by the Gremlin server (never converted to native engine operations); `subgraph` is listed as always natively converted; `sack` is natively converted for numeric operators `+ - mult div min max` (other operators fall back to the server, still supported), and the page's own example uses `sack(assign).by(constant(10))` and `order().by(sack())`. The page states Neptune 1.5.0.0 follows TinkerPop 3.8.0. `index()` appears nowhere on the Neptune pages, so its support is unverified (it is a TinkerPop 3.4+ step the server engine would run). The bundled `gremlin-go` is v3.8.2: its `WithOptions.Indexer`/`List`(0)/`Map`(1) constants and `withSack` bytecode (int32 arguments) are what the tests drive.

Semantics: `math()` follows the exp4j grammar TinkerPop uses (`+ - * / % ^`, unary minus below `^`, functions abs acos asin atan cbrt ceil cos cosh exp floor log log10 log2 sin sinh sqrt tan tanh signum, `_` for the current object, other names resolved from a Map current object, then path labels, then side-effects; by() rotates across the variables in order of first appearance; the result is always a Double). `sample()` draws without replacement, weighted by the by() value (Efraimidis-Spirakis) and returns the picks in stream order; the random source is injectable through `gremlin.WithRand` (one fresh `*rand.Rand` per query). `tree()` serialises as `g:Tree` key/value entries in GraphSON and as a plain Map in GraphBinary (Tree extends HashMap, which GraphBinary writes as a Map). `subgraph()` results serialise in GraphSON as `tinker:graph` with `vertices` and `edges` carrying their properties.

UNVERIFIED (recalled from TinkerPop, not in fetched docs): the error texts for a missing math() variable, a non-numeric math() variable, a missing sack and a by() that yields nothing; the `tinker:graph` JSON field layout (vertices/edges with embedded properties); the index() map mode key/value orientation (index to element); math() having no named constants (pi, e); the order of by() consumption across math() variables; `sack()` without `withSack()` being an error rather than null.

## 2026-11-13 documented limits
Verified: loader IAM actions (https://docs.aws.amazon.com/neptune/latest/userguide/iam-dp-actions.html), neptune-db:QueryLanguage values Gremlin/OpenCypher/Sparql (https://docs.aws.amazon.com/neptune/latest/userguide/iam-data-condition-keys.html), the DefaultNamedGraph fallback and the 64-bit limit with InvalidNumericDataException (https://docs.aws.amazon.com/neptune/latest/userguide/feature-sparql-compliance.html). Loader mode defaults to AUTO and iamRoleArn is required per https://docs.aws.amazon.com/neptune/latest/userguide/load-api-reference-load.html; neither is enforced here.

## 2026-11-14 data plane pass
Added Neptune Streams, graph summary, fast reset, storage info, index rebuilds, JSON-LD containers, SERVICE in update WHERE, the documented openCypher extension functions and CALL subqueries, Gremlin container graph capture and graph data in DB cluster snapshots. Sources: streams-using-api-call.html, streams-using-api-reponse.html, streams-change-formats.html, streams-using-enabling.html, neptune-graph-summary.html, manage-console-fast-reset.html, feature-opencypher-compliance.html, access-graph-opencypher-extensions.html and the pinned aws-sdk-go-v2 neptunedata v1.27.3 schemas. neptunedata ML operations stay open: services/sagemaker exists but is not wired from this service.

## Emulator choices where the vendor is silent

- Gremlin meta-properties: the Neptune Gremlin differences page (access-graph-gremlin-differences.html, section Meta-properties and the vertex feature table: MetaProperties false) says Neptune does not support them and that attaching a property to a property does not persist it. The page names no error, so the emulator stores nothing and raises none: property(k, v, mk, mv, ...) keeps k=v, property(k, v) on a vertex-property traverser passes the traverser through, and properties()/values()/valueMap() of a vertex property are empty (valueMap(true) keeps the id, key and value tokens). An odd key/value argument count is a MalformedQueryException, as in TinkerPop's ElementHelper.
- GraphBinary subgraph(): cap() results are written as DataType.GRAPH (0x10) in the GraphSerializer layout of TinkerPop 3.7.3 (gremlin-core io/binary/DataType.java and types/GraphSerializer.java): vertex count, each vertex id, label, property count and its vertex properties (id, label, value, null parent, empty property list), then edge count and each edge (id, label, inV id, null, outV id, null, null parent, property list).
- JSON-LD @json literals are rdf:JSON with the RFC 8785 canonical form (keys sorted by UTF-16 code units, ECMAScript number formatting, minimal string escapes; a number outside the IEEE 754 double range or nesting past 512 levels is a parse error). A value object with @type and @language or @direction is an invalid value object; an @json term with @container @list yields a one-element list holding the whole JSON value. A value-object @direction must be ltr, rtl or null and is then dropped, as JSON-LD 1.1 toRdf does without the rdfDirection option; the option is not offered.
- openCypher with neptune_lab_mode DatetimeMillisecond=enabled: datetime() always renders milliseconds (2024-04-01T23:59:59.000Z) and keeps the input's zone offset (the compliance page states neither the output form nor offset handling); the accepted formats, the -14:00..+14:00 offset range and the 1400-01-01..9999-12-31 date range follow feature-opencypher-compliance.html, a +00:00 offset is treated as UTC, and year()/month()/day()/epochMillis() read the stored string as UTC. The setting takes effect as soon as the parameter group is modified or reset or the cluster is modified (not at reboot), is held per cluster graph so queries never take the backend lock, and shows in /status labMode.

- UNVERIFIABLE: OrderableDBInstanceOption.SupportedNetworkTypes stays empty; the pinned SDK states no per-instance-class network type support.
- UNVERIFIED (errors-engine-codes.html lists no UnsupportedMediaTypeException, no 415 or 406 status and no not-found code for a missing graph; its list is the only documented set of engine codes): the empty 200 body returned by a successful SPARQL update, the 415/406 error codes for unsupported request/Accept media types, 404 NotFound-style errors for missing Graph Store graphs, the 'Max concurrent load limit breached' message and DELETE templates without GRAPH or WITH targeting only the DefaultNamedGraph rather than every graph (the docs state the DefaultNamedGraph fallback for loading, inserting and updating triples without a named graph target).
- SPARQL result/RDF media types: TriX and RDF4J binary are written but not parsed (SPARQL UPDATE LOAD lists neither); the RDF4J binary RDF writer emits full values with no value-reference compression and the binary results table is version 3 with IRIs written in full (https://www.w3.org/2011/08/BinaryTableResults/, rdf4j.org/documentation/reference/rdf4j-binary); JSON-LD output is expanded form with rdf:type written as @type; JSON-LD input maps native numbers to xsd:integer/xsd:double.
- Query hints (https://docs.aws.amazon.com/neptune/latest/userguide/sparql-query-hints.html): hint triples are removed before evaluation; joinOrder, rangeSafe, useDFE and evaluationStrategy are validated and otherwise have no effect (hints are documented as semantics-preserving); queryTimeout must be below the fixed 120000 ms engine timeout (neptune_query_timeout is not read) and a timeout returns TimeLimitExceededException "Operation terminated (deadline exceeded)"; a queryId already in use returns BadRequestException (the docs state only that it must be unique); unknown hint:* terms stay ordinary triple patterns.
- DESCRIBE modes follow the documented algorithm; a named (IRI) rdf:Statement reification contributes only its rdf:subject triple and a blank-node one is expanded, which matches the documented sample output rather than the algorithm text; describeIterationLimit counts the initial subject expansion as the first iteration.
- SELECT REDUCED is evaluated as DISTINCT (SPARQL 1.1 section 15.4 permits eliminating duplicates). SPARQL-star syntax is rejected with MalformedQueryException; the Neptune SPARQL compliance page lists no RDF-star support. Bare decimal literals whose digits exceed int64 and double literals beyond float64 range return InvalidNumericDataException, applying the documented 64-bit limit (feature-sparql-compliance.html).
- SPARQL LOAD fetches http(s) documents (sparql-api-reference-update-load.html) with the response Content-Type choosing the format and the file extension as fallback; a fetch or syntax failure returns InvalidParameterException. LOAD and SERVICE dial loopback hosts only unless NEPTUNE_ALLOW_EXTERNAL_HTTP=true. A remote SERVICE failure returns 500 unless SILENT.
- Bulk loader: the iamRoleArn is evaluated under IAM enforcement with principal rds.amazonaws.com (bulk-load-tutorial-chain-roles.html); an unassumable role or denied s3:GetObject gives the feed LOAD_S3_ACCESS_DENIED_ERROR and an S3_ACCESS_DENIED_ERROR log entry, an SSE-KMS object whose role lacks kms:Decrypt gives the feed LOAD_FAILED (the docs state only LOAD_FAILED), and any failed feed makes the overall status LOAD_FAILED. RESUME with no earlier finished job from the identical source string returns 400 BadRequestException; a resumed job gets a new loadId, runNumber+1 and skips feeds the earlier job completed. parallelism sizes the worker pool as LOW cpus/8, MEDIUM cpus/2, HIGH cpus, OVERSUBSCRIBE cpus*2 (min 1). Only finished jobs are persisted.
- LOAD_COMMITTED_W_WRITE_CONFLICTS, LOAD_COMMIT_FAILED and LOAD_DATA_DEADLOCK are unreachable: the store applies each feed under one writer lock. RDF datatypeMismatchErrors and insertErrors stay 0 because the documentation defines no RDF case that raises them.
- /status reports role writer, dfeQueryEngine viaQueryHint, the gremlin label tinkerpop-3.7.1 and a Java-style startTime (access-graph-status.html); the documented labels per engine version are not published. Statistics endpoints (neptune-dfe-statistics.html) are always available regardless of the DFE parameter and report statisticsId as a string because the pinned neptunedata SDK types it String although the page shows a number.
- Neptune Streams (streams-using-api-call.html, streams-using-api-reponse.html, streams-change-formats.html): one commit log per cluster for the property graph (shared by openCypher, Bolt and in-process Gremlin, recorded at commit from a before/after diff) and one for SPARQL; the neptune_streams and neptune_streams_expiry_days cluster parameters are read when the cluster is provisioned and on RebootDBInstance (neptune_streams is static) and records expire after that many days. eventId/lastEventId carry commitNum and opNum as JSON strings because the pinned neptunedata SDK types them as a string map (a number fails SDK deserialisation). The docs state no error for a disabled stream (UnsupportedOperationException, 400), an empty log (200 with no records and zero ids), a sequence number past the newest record or an opNum that does not exist in its commit (StreamRecordsNotFoundException, 404) or a trimmed commit (ExpiredStreamException, 400). SPARQL stmt lines name the graph (the DefaultNamedGraph IRI for the default graph) although the docs sample shows a bare triple, a Gremlin list value yields one record per element, PG_JSON dataType is String, Boolean, Int, Long or Double, a SPARQL update, graph-store write or loader batch is one commit, and a failed or rolled-back transaction records nothing. GET only, optional gzip when Accept-Encoding asks for it, the 10 MB cap is applied after serialising each record.
- Graph summary (neptune-graph-summary.html): computed when statistics are refreshed, so it lags later writes like Neptune's DFE statistics, and answers StatisticsNotAvailableException until the first refresh because statistics start inactive here; nodeProperties, edgeProperties and predicates are ordered by count then name and the structure lists by count then key. A node counts as having an outgoing edge label per distinct relationship type.
- Fast reset (manage-console-fast-reset.html): the token lives in memory (a restart voids it, as documented), is single use and expires after 60 minutes; a reset empties the property graph, the RDF store, both stream logs and the statistics but restarts no instance, and the action is authorised as neptune-db:ResetDatabase.
- GetStorageInfo, StartIndexRebuild, CancelIndexRebuild, GetIndexRebuildStatus and ListIndexRebuilds have no narrative documentation beyond the SDK doc comments: storage sizes are estimates (32 bytes per index entry, dictionary terms by their UTF-8 length, blobs from 1 KiB), undo logs are always zero, the rebuild reconstructs the in-memory indexes (the DICTIONARIES scope has no dictionary to rebuild), concurrency is capped to the writer's vCPUs, clientToken is idempotent, a finished rebuild cannot be cancelled (InvalidParameterException) and an unknown id is ResourceNotFoundException.
- openCypher additions follow access-graph-opencypher-extensions.html and feature-opencypher-compliance.html: join(), removeKeyFromMap(), epochMillis(), textIndexOf() (-1 when absent), collToSet/collSubtract/collIntersection (the last two return sorted lists as in the doc examples), collSort/collSortMaps/collSortMulti/collSortNodes, day()/month()/year(), reduce() restricted to acc + x and acc * x with a long-overflow error, CALL subqueries (import-only WITH, read-only), percentileDisc/percentileCont/stDev/stDevP, toInteger saturation and the documented math functions. datetime() values are ISO-8601 UTC strings without milliseconds because the property store has no temporal value; unparseable input returns InvalidParameterException. UNVERIFIED and left as implemented from the openCypher 9 spec because the compliance page names neither: list comprehensions, pattern predicates in WHERE and size() of a pattern.
- JSON-LD input (https://www.w3.org/TR/json-ld11/ expansion and RDF conversion): @reverse, @nest, @index, language, index, id, type and graph containers, @set, @language defaults, keyword aliases, scoped term contexts and @protected are handled; a term definition without @id maps through @vocab; a graph object used as a property value becomes a blank-node-named graph.
- SERVICE inside an update WHERE runs on the update's PREFIX/BASE prologue, joins the remote rows locally and holds the store write lock for the remote call; SILENT behaves as in queries.
- DB cluster snapshots, copies and point-in-time restores carry the cluster's property graph and RDF store (the snapshot keeps a full copy; both restore types copy the data, copy-on-write included); a snapshot fails with InvalidDBClusterStateFault when an open transaction keeps the graph for more than 10 seconds.

## Emulator choices where the vendor is silent

- SPARQL JSON-LD: remote @context and @import URLs are never fetched (outbound document loading from untrusted input); @included, type-scoped contexts and @propagate are supported. SERVICE federation forwards no caller credentials and evaluates the remote sub-query unbound, joining locally; in an update, SERVICE endpoints and LOAD sources are fetched before the store write lock is taken, and a SERVICE whose endpoint is a variable is refused in an update WHERE clause.
- Property-graph CSV: Date, LocalDate, LocalDateTime, Duration, Char and Point are stored verbatim as strings and Float is rounded to 32-bit precision, as bulk-load-tutorial-format-opencypher.html states; DateTime is stored as a UTC ISO-8601 string because the property store has no temporal value; node IDs in an ID space are stored as the space name followed by the ID with no separator (feature-opencypher-compliance.html says "the namespace plus the ID" without naming a separator); edge files without a ~label/:TYPE column default the label to edge; quoted-empty and blank ~id/:ID values are a parsing error.
- openCypher: non-static SKIP/LIMIT values, dynamic property access such as list[1].name and UNION/CALL-subquery read-only rules follow the compliance page except that the first two are accepted although documented as unsupported (no error text is documented); a variable-length relationship whose property predicate is not a constant answers the documented UnsupportedOperationException message.
- openCypher: date() and spatial types are not provided because the compliance page lists only datetime() among temporal functions and no spatial functions.
