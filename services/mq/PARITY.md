service: mq
sdk_module: aws-sdk-go-v2/service/mq@v1.46.0   # audited against; go.mod pins this version
last_audit_commit: d4dc4a723
last_audit_date: 2026-10-10
overall: A                # genuine fixes found (reboot-gated staging, persistence data loss, missing pagination/fields, wrapper-key/nested-shape sweep this pass)

# 2026-09-12 (gopherstack-n3zi): drove the 13 typed-coverage-blind
# ops (CreateTags/CreateUser/DeleteConfiguration/DeleteTags/DeleteUser/
# DescribeBrokerEngineTypes/DescribeBrokerInstanceOptions/
# DescribeConfigurationRevision/DescribeSharedResources/DescribeUser/ListUsers/
# Promote/UpdateUser) through a real aws-sdk-go-v2 client for the first time.
# 1 real bug found and fixed: Promote (mq@v1.39.4 api_op_Promote.go: "Promotes a
# data replication replica broker to the primary broker role") accepted ANY
# broker regardless of CRDR replication state and never mutated
# DataReplicationRole, contradicting types.DataReplicationMetadataOutput's own
# doc ("When a replica broker is promoted to primary, this role is
# interchanged"). Fixed: Promote now rejects a broker whose
# DataReplicationMetadata.DataReplicationRole isn't REPLICA (400, ErrValidation)
# and flips it to the new DataReplicationRolePrimary ("PRIMARY") constant on
# success. Two pre-existing TestPromote subtests had encoded the wrong
# any-broker-succeeds shape as correct -- corrected to create a CRDR replica
# broker via CreateBroker's DataReplicationPrimaryBrokerArn field, and a new
# "promote_non_replica_broker" case added asserting the 400. All other 12 ops
# clean -- already had deep prior sweep history (2026-08-29 passes above).
# realclient_users_config_broker_test.go.

# 2026-08-29 (gopherstack-21my, parameter-honoring sweep, same-day continuation): measured all 12
# collection-returning ops. 2 real bugs found and fixed: (1) ListBrokers/ListConfigurations shared a
# wrong default page size (mqDefaultPageSize=100 where every mq List/Describe op's own SDK doc says
# "20 by default") -- ListUsers already had this right via its own mqUsersDefaultPageSize=20 constant,
# now ListBrokers/ListConfigurations match. (2) ListConfigurationRevisions ignored MaxResults/NextToken
# entirely (a previously-disclosed-but-unproven gap, now confirmed real: revision count is unbounded
# per-config state, unlike the tiny static catalogs below) -- wired through pkgs/page.New. Re-verified
# clean and left alone: DescribeBrokerEngineTypes/DescribeBrokerInstanceOptions' EngineType/
# HostInstanceType/StorageType filters (already correctly applied) and their still-unpaginated MaxResults/
# NextToken (confirmed genuinely tiny catalogs, 2-3 entries, restraint precedent same as medialive
# ListOfferings); DescribeSharedResources (confirmed structurally always-empty, no RAM-sharing state
# exists to paginate); ListUsers (already fully correct). See list_filter_params_test.go, real SDK
# client round trips, all confirmed failing pre-fix.

# 2026-08-29 (gopherstack-6flj/21my follow-up sweep): the 2026-08-20 pass explicitly
# disclosed (did not fix) storageSize/pendingStorageSize/resourceShareArns/BrokerInstance.ipAddress
# as "layer 3, not hunted as a rule" -- this pass hunted layer 3 and fixed four real
# silent-drop bugs: (1) CreateBrokerInput.StorageSize / UpdateBrokerInput.StorageSize had no
# slot anywhere (CreateBrokerOptions/UpdateBrokerOptions/brokerResponse/updateBrokerResponse) --
# now stages into Broker.PendingStorageSize on Update (promoted on reboot like EngineVersion)
# and round-trips through DescribeBroker.storageSize/pendingStorageSize and
# UpdateBrokerOutput.storageSize. (2) UpdateBrokerInput.ResourceShareArns was fully dropped
# (not even parsed) -- now accepted and echoed on UpdateBrokerOutput.ResourceShareArns
# (accept-and-echo only, same treatment already given to DataReplicationMode/CRDR -- this
# backend does not model AWS RAM resource sharing, see DescribeSharedResources). (3)
# Configuration (types/types.go) declares AuthenticationStrategy a required member on
# CreateConfigurationOutput/DescribeConfigurationOutput/ListConfigurationsOutput --
# gopherstack's Configuration model had no field at all; CreateConfiguration now accepts,
# validates (SIMPLE/LDAP/CONFIG_MANAGED, defaults SIMPLE) and stores it; Describe/List/Create
# all emit it (UpdateConfigurationInput/Output do NOT carry this member in the real SDK, so
# UpdateConfiguration intentionally does not touch it). (4) BrokerInstance.IpAddress
# (types/types.go, confirmed in deserializers.go's awsRestjson1_deserializeDocumentBrokerInstance
# case list) was missing from gopherstack's BrokerInstance struct entirely -- now synthesized
# deterministically for ActiveMQ brokers only (doc: "Does not apply to RabbitMQ brokers").
# Also fixed a fifth, smaller gap found while touching UpdateConfiguration: its response map
# had no "created" key at all, though UpdateConfigurationOutput.Created is a required member.
# See wire_field_fixes_test.go for all five real-SDK round-trip tests. ResourceShareArns'
# "target list" semantics (no DescribeBroker exposure at all, matches the real SDK) means it
# is intentionally NOT promoted into any "current" state on reboot -- there is nothing to
# promote it into. All other fields checked this pass (BrokerSummary, SharedResource, User/
# UserSummary/UserPendingChanges, ConfigurationRevision, DescribeBrokerEngineTypes/
# DescribeBrokerInstanceOptions, ListConfigurationRevisions/DescribeConfigurationRevision,
# ListTags/CreateTags/DeleteTags, Promote) matched the pinned SDK's wire shapes with no new
# findings. NOT re-verified member-by-member this pass (relied on 2026-08-20's coverage,
# spot-checked only): CreateUser/DescribeUser/UpdateUser/DeleteUser/ListUsers request-side
# validation beyond the wire shape already confirmed; DescribeBrokerEngineTypes/
# DescribeBrokerInstanceOptions pagination (both lack maxResults/nextToken handling in
# gopherstack -- static catalogs, small enough this likely doesn't matter in practice, but
# not proven); ListConfigurationRevisions/DescribeConfigurationRevision pagination (same
# caveat, capped at 50 revisions).

# Per-op status. wire=response/request shape vs SDK; errors=code+HTTP status;
# state=real mutate/read; persist=in backendSnapshot.
ops:
  CreateBroker: {wire: ok, errors: ok, state: ok, persist: ok, note: "HTTP status fixed 202->200 prior pass; this pass added dataReplicationMode/dataReplicationPrimaryBrokerArn acceptance (CreateBrokerInput fields that were previously silently dropped -- CreateBrokerOptions had no slot for them at all). FIXED this pass (gopherstack-7wz5 sweep): authenticationStrategy is now validated against SIMPLE/LDAP/CONFIG_MANAGED (was previously accepted verbatim, more permissive than AWS). FIXED 2026-08-20 wrapper-key sweep: DataReplicationMetadata.DataReplicationCounterpart, seeded here when dataReplicationPrimaryBrokerArn is set, was typed/emitted as a bare ARN string; the real wire shape (types.DataReplicationMetadataOutput.DataReplicationCounterpart, types/types.go) is a nested {brokerId, region} object and the real deserializer (deserializers.go's awsRestjson1_deserializeDocumentDataReplicationCounterpart) hard-errors on a JSON string there, failing DescribeBroker/UpdateBroker entirely for any broker created this way. Also seeded the previously-always-empty required DataReplicationRole=\"REPLICA\" field. See DataReplicationMetadata's doc comment (models.go) and parseDataReplicationCounterpart (brokers.go). FIXED 2026-08-23: LdapServerMetadata.ServiceAccountPassword carried json:\"-\", which blocks json.Unmarshal as well as json.Marshal -- gopherstack reuses LdapServerMetadata directly as the CreateBroker/UpdateBroker request body's ldapServerMetadata shape (handler_brokers.go createBrokerInput/updateBrokerInput), so a real client's serviceAccountPassword was silently discarded on ingest and never reached the backend at all (LdapServerMetadataInput.ServiceAccountPassword is \"This member is required\", types/types.go:322). The field now uses a real json tag (decodes on ingest) plus a MarshalJSON override that redacts it from every encode -- matching AWS's split between LdapServerMetadataInput (has the password) and LdapServerMetadataOutput (does not, types/types.go:375) -- so it is stored server-side but never leaks into a DescribeBroker response or a persistence snapshot. See TestLDAP_ServiceAccountPassword_RealSDKRoundTrip (ldap_password_ingest_test.go). FIXED 2026-09-11 (gopherstack-mven required-output nested-domain-struct sweep): RoleBase/RoleSearchMatching/UserBase/UserSearchMatching/ServiceAccountUsername/Hosts on LdapServerMetadata, and TimeOfDay on WeeklyStartTime, all carried omitempty despite being required whenever their parent struct is present (mq@v1.39.4 types/types.go); each is a *string/[]string on the real wire, so the client-side required check (validators.go:564-589, 615-631) only rejects nil, not an empty value -- a conformant client sending e.g. an empty roleSearchMatching had it silently dropped from DescribeBroker. omitempty removed from all seven."}
  DescribeBroker: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED 2026-08-20 wrapper-key sweep: Users ([]UserSummary) carried a fabricated consoleAccess key with no case in the real deserializer (types.UserSummary only has username/pendingChange, confirmed via deserializers.go's awsRestjson1_deserializeDocumentUserSummary) -- removed. Same pass incidentally fixed toBrokerResponse never setting UserSummary.PendingChange (ListUsers already did); DescribeBroker's Users list now reflects a staged create/update/delete like ListUsers does. FIXED 2026-08-29: storageSize/pendingStorageSize now emitted (see top-of-file note); BrokerInstances[].ipAddress now populated for ActiveMQ brokers."}
  ListBrokers: {wire: ok, errors: ok, state: ok, persist: ok, note: "opaque index pagination via pkgs/page. FIXED 2026-08-29 (gopherstack-21my, parameter-honoring sweep) -- default page size was mqDefaultPageSize=100; every mq List/Describe pagination op documents 'The maximum number of brokers/configurations/... that Amazon MQ can return per page (20 by default)' (own SDK input struct, e.g. api_op_ListBrokers.go), so a client sending no MaxResults got up to 100 brokers back with no NextToken where AWS would cap at 20 and hand back a continuation token. ListUsers already had this right (mqUsersDefaultPageSize=20); ListBrokers/ListConfigurations shared the wrong constant. Now 20, matching every sibling op's documented default."}
  UpdateBroker: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED this pass: EngineVersion/HostInstanceType/SecurityGroups/AuthenticationStrategy/LdapServerMetadata/Logs/Configuration/DataReplicationMode now stage into their Pending*/nested-.Pending slot and only take effect on the next successful reboot (promoteBrokerReboot, called from DescribeBroker/ListBrokers exactly like the existing REBOOT_IN_PROGRESS->RUNNING promotion). AutoMinorVersionUpgrade/MaintenanceWindowStartTime still apply immediately -- verified they have no Pending* counterpart in DescribeBrokerOutput. Also fixed a real wire-shape bug found while doing this: updateBrokerResponse.Logs was typed *LogsSummary (DescribeBrokerOutput's shape); UpdateBrokerOutput.Logs is the plain *types.Logs shape (no nested pending) -- see handler_brokers.go's toUpdateBrokerResponse doc for the full per-field TARGET-vs-CURRENT semantics verified against UpdateBrokerOutput's doc comments (dataReplicationMode is the one field that stays CURRENT, since it alone has a real pendingDataReplicationMode sibling in UpdateBrokerOutput). FIXED this pass (gopherstack-7wz5 sweep): authenticationStrategy is now validated against types.AuthenticationStrategy's enum (SIMPLE/LDAP/CONFIG_MANAGED, types/enums.go) on both CreateBroker and UpdateBroker instead of accepting any string -- more-permissive-than-AWS gap. FIXED 2026-08-20 wrapper-key sweep: shares DataReplicationMetadata with DescribeBroker, so the same DataReplicationCounterpart string->object fix applies here (both call this response's DataReplicationMetadata field from the same Broker.DataReplicationMetadata). FIXED 2026-08-29: storageSize now emitted (stages into pendingStorageSize until reboot, see top-of-file note); resourceShareArns now accepted and echoed (accept-and-echo, no RAM simulation)."}
  DeleteBroker: {wire: ok, errors: ok, state: ok, persist: ok, note: "async DELETION_IN_PROGRESS -> removed-on-next-read lifecycle, matches SDK poll pattern"}
  RebootBroker: {wire: ok, errors: ok, state: ok, persist: ok, note: "REBOOT_IN_PROGRESS -> RUNNING promoted on next Describe/List read; promotion now also atomically applies every staged broker Pending* field and every staged user Pending change (see promoteBrokerReboot/promoteBrokerUsers)"}
  Promote: {wire: ok, errors: ok, state: ok, persist: ok, note: "2026-09-12: now requires DataReplicationRole==REPLICA and flips it to PRIMARY on success, matching the real op's documented CRDR-only semantics; previously accepted any broker as a no-op"}
  CreateUser: {wire: ok, errors: ok, state: ok, persist: ok, note: "username charset fixed to allow '.' and '~' (ActiveMQ pattern); password validation fixed to reject ':' and '=' in addition to ','. FIXED this pass: a new ActiveMQ user is now visible immediately with pending.pendingChange=CREATE (matching real Amazon MQ's reboot-gated user activation) and only becomes fully live -- pending cleared -- on the next reboot, instead of applying instantly. FIXED this pass (gopherstack-7wz5): replicationUser (CreateUserInput.ReplicationUser, api_op_CreateUser.go:63) is now accepted and stored -- was previously silently dropped (accepted-then-discarded, not genuinely absent from the wire)."}
  DescribeUser: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED this pass: response now includes 'pending' (UserPendingChanges: pendingChange/consoleAccess/groups) whenever a create/update/delete is staged. FIXED this pass (gopherstack-7wz5): 'replicationUser' (DescribeUserOutput.ReplicationUser, api_op_DescribeUser.go:62) is now echoed -- previously always omitted even when set at create/update time, which was an accepted-then-dropped gap, not a genuine absence-from-wire."}
  UpdateUser: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED this pass: consoleAccess/groups changes now stage into pending (pendingChange=UPDATE) and only apply on the next reboot; DescribeUser's top-level consoleAccess/groups keep showing the pre-update values until then. password applies immediately -- verified no wire response ever echoes it, so there is no staged-vs-live distinction to model, and UserPendingChanges has no password field to stage it into. FIXED this pass (gopherstack-7wz5): replicationUser (UpdateUserInput.ReplicationUser, api_op_UpdateUser.go:56) is now accepted and applied immediately -- UserPendingChanges has no replicationUser slot to stage it into, same as password."}
  DeleteUser: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED this pass: was an immediate hard delete (404 on the very next DescribeUser); now stages pendingChange=DELETE and the user stays visible until the broker reboots, matching real Amazon MQ."}
  ListUsers: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED this pass: added maxResults/nextToken pagination via pkgs/page (ListUsersInput/Output both carry these fields in the real SDK; gopherstack previously always returned the full list). Each UserSummary now also carries pendingChange when a change is staged. FIXED 2026-08-20 wrapper-key sweep: removed the same fabricated UserSummary.consoleAccess key as DescribeBroker's Users list (see that op's note) -- this backend method (users.go ListUsers) was the one place that already built UserSummary directly and is what DescribeBroker's toBrokerResponse was missing the pendingChange logic from."}
  CreateConfiguration: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED this pass: configuration name now validated 1-150 chars, alphanumeric + dashes/periods/underscores/tildes (previously only a non-empty check existed). FIXED 2026-08-29: authenticationStrategy (CreateConfigurationInput/Output member) now accepted, validated (SIMPLE/LDAP/CONFIG_MANAGED, defaults SIMPLE), stored, and echoed -- was previously never modeled at all."}
  DescribeConfiguration: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED 2026-08-29: authenticationStrategy now emitted (see CreateConfiguration note)."}
  ListConfigurations: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED 2026-08-29: authenticationStrategy now emitted per-item (see CreateConfiguration note). FIXED 2026-08-29 (gopherstack-21my) -- same wrong-default-page-size fix as ListBrokers (see its note): mqDefaultPageSize 100->20."}
  UpdateConfiguration: {wire: ok, errors: ok, state: ok, persist: ok, note: "revision history capped at 50, matches AWS. FIXED 2026-08-29: response was missing the required 'created' key entirely (UpdateConfigurationOutput.Created) -- now emitted. UpdateConfigurationInput/Output do not carry authenticationStrategy in the real SDK (confirmed from api_op_UpdateConfiguration.go), so this op intentionally leaves it untouched -- it is Create-time-only."}
  DeleteConfiguration: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED this pass (gopherstack-7wz5): now rejects (ConflictException) deleting a configuration still referenced by a broker's Configurations.current/pending -- confirmed from the pinned SDK: DeleteConfiguration is the only Delete* op in aws-sdk-go-v2/service/mq/deserializers.go whose error list includes ConflictException (DeleteBroker/DeleteUser do not)."}
  DescribeConfigurationRevision: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED this pass: Data/Revision content now actually survives Snapshot/Restore (see persist notes below) -- previously correct only within a single process lifetime"}
  ListConfigurationRevisions: {wire: ok, errors: ok, state: ok, persist: ok, note: "same persistence fix as DescribeConfigurationRevision. FIXED 2026-08-29 (gopherstack-21my) -- previously disclosed as a deferred gap ('lack maxResults/nextToken handling ... not proven'), now fixed and proven: a config's revision count is real, unbounded backend state (grows one row per UpdateConfiguration call, unlike DescribeBrokerEngineTypes/InstanceOptions' fixed 2-3-entry static catalogs below, which remain deliberately unpaginated), so MaxResults/NextToken (api_op_ListConfigurationRevisions.go, '20 by default') were a real, observable gap. Wired through pkgs/page.New the same way ListBrokers/ListUsers already were. See TestListConfigurationRevisions_Pagination (list_filter_params_test.go), real SDK client round trip, confirmed failing pre-fix (git-stashed just this file)."}
  DescribeBrokerEngineTypes: {wire: ok, errors: ok, state: ok, persist: n/a, note: "static catalog, not persisted resource state. 2026-08-29 (gopherstack-21my) sweep: confirmed genuinely tiny (2 engine types) -- MaxResults/NextToken remain deliberately unhandled, matching medialive's 3-entry ListOfferings restraint precedent, not the ListConfigurationRevisions class above."}
  DescribeBrokerInstanceOptions: {wire: ok, errors: ok, state: ok, persist: n/a, note: "storageType filter/values fixed to uppercase EFS/EBS this pass. 2026-08-29 (gopherstack-21my) sweep: confirmed genuinely tiny (3 entries) -- MaxResults/NextToken remain deliberately unhandled, same restraint as DescribeBrokerEngineTypes above."}
  ListTags: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED this pass (gopherstack-7wz5): now returns NotFoundException for an ARN that names no broker or configuration, confirmed from ListTags's error list in the pinned SDK's deserializers.go (strings.EqualFold(\"NotFoundException\", errorCode) present)."}
  CreateTags: {wire: ok, errors: ok, state: ok, persist: ok, note: "HTTP status fixed 200->204 prior pass. FIXED this pass (gopherstack-7wz5): now returns NotFoundException instead of silently succeeding when resourceArn names no real broker or configuration -- same SDK error-list evidence as ListTags. A prior pass left this un-diffed for lack of evidence; the deserializer's error list settles it."}
  DeleteTags: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED this pass (gopherstack-7wz5): now returns NotFoundException for an unknown resourceArn, same SDK error-list evidence as ListTags/CreateTags. 2026-08-23 CORRECTED: the gaps entry claiming internal/app/cli.go's wireTaggingMQ discards this error is stale -- it was already fixed in commit d39bf33e4 (\"Chore/parity upgrade (#2414)\"), which replaced the error-discarding closure with a direct mqBk.DeleteTags reference. Current wireTaggingMQ (internal/app/cli.go) passes DeleteTags straight through wireTaggingARNResources's untagFn, which returns the error unmodified to the Resource Groups Tagging API."}
  DescribeSharedResources: {wire: ok, errors: ok, state: partial, persist: n/a, note: "NEW this pass (GET /v1/brokers/{BrokerId}/shared-resources, confirmed from serializers.go's awsRestjson1_serializeOpHttpBindingsDescribeSharedResourcesInput and the deserializer's 'nextToken'/'sharedResources' keys). Validates BrokerId against real backend broker state (404 NotFoundException via the same lookupBroker path as DescribeBroker) but this backend does not model AWS RAM resource sharing (cross-account VPC subnets/configurations shared through a resource share), so a valid broker always returns an honest, empty, non-null sharedResources array rather than a fabricated SharedResource entry. No new backend state added -- nothing to persist."}

families:
  route_matching: {status: ok, note: "parseRoute/parseBrokerRoute/parseUserRoute/parseConfigurationRoute/parseRevisionRoute/parseTagRoute verified path-prefix+method against every aws-sdk-go-v2/service/mq serializer (CreateBroker POST /v1/brokers, DescribeBroker GET /v1/brokers/{id}, reboot/promote/shared-resources POST/GET suffixes, users nested under brokers, revisions nested under configurations, tags keyed by escaped ARN). All 25 ops in the pinned SDK route correctly through the matcher, not just via direct Handler() calls in tests."}
  persistence: {status: ok, note: "Handler.Snapshot/Restore delegate to InMemoryBackend.Snapshot/Restore (persistence.go); registered generically via Provider in internal/app/cli.go. No silent-unregistration risk found. FIXED this pass: Broker.Users and Configuration.Data/Revisions carried json:\"-\" (a pre-existing bug predating the Phase 3.3 store.Table refactor, mechanically carried forward by it) which silently dropped every broker user and every non-latest configuration revision + its base64 data payload on every Snapshot/Restore round trip, even though the per-op table above claimed \"persist: ok\" for CreateUser/UpdateConfiguration. TestInMemoryBackend_SnapshotRestore_FullState (persistence_test.go) previously asserted the data-loss as correct behavior with an explanatory comment; both the code and the test are fixed now. User.Password deliberately keeps json:\"-\" (secrets stay out of the persisted blob, matching the pre-existing LdapServerMetadata.ServiceAccountPassword precedent), so a restored user's password is always blank."}

gaps: []

items_still_open:
structural_gaps:
  - "Docker engine (--mq-engine=docker): every ActiveMQ listener (OpenWire 61617/61616, AMQP 5671/5672, STOMP 61614/61613, MQTT 8883/1883, WSS 61619, console 8162/8161) and RabbitMQ listener (AMQP 5671/5672, management 15671/15672) is published on an allocator-chosen ephemeral host port (never the in-container port). Endpoints are reported in the AWS TLS forms (ssl://, amqp+ssl://, stomp+ssl://, mqtt+ssl://, wss://, amqps://) and ConsoleURL is the https console. Each container generates its own self-signed certificate at first start, so clients must skip verification; plaintext listeners stay published for the emulator's own probes but are not reported."
  - "Docker engine: ACTIVE_STANDBY_MULTI_AZ runs two ActiveMQ containers and CLUSTER_MULTI_AZ three RabbitMQ containers, each reported as a broker instance; the nodes are independent brokers (no shared store or cluster formation), so state is not replicated between them."
deferred:
  - "Full CRDR (cross-region data replication) simulation: Promote/DataReplicationMetadata population when dataReplicationMode=CRDR is not modeled beyond accepting/echoing the mode string, seeding DataReplicationMetadata.DataReplicationCounterpart from CreateBroker's dataReplicationPrimaryBrokerArn, and (2026-09-12) requiring/flipping DataReplicationRole REPLICA->PRIMARY on Promote -- no data actually moves between a simulated pair, and the counterpart broker's own role is not updated in tandem (this backend has no bidirectional pairing state to update it through). Considered explicitly this pass (gopherstack-7wz5) and ruled out of scope: a half-modelled cross-region replication state machine (pairing brokers, propagating data, promote semantics) would report a state no client could rely on, which is worse than the current honest non-implementation. User.ReplicationUser is now accepted/echoed (see CreateUser/UpdateUser/DescribeUser above) but its CRDR *effects* (actual replication) remain part of this same deferred surface. 2026-08-20 wrapper-key sweep fixed the WIRE SHAPE of what is emitted (DataReplicationCounterpart is now the real nested {brokerId, region} object, parsed best-effort from the given ARN since there is no real cross-region broker to look up) without expanding the deferred simulation itself -- see CreateBroker's note."

leaks: {status: clean, note: "stub mode (default) has no goroutines, tickers, or background janitors in services/mq (docker mode: one startup goroutine per broker, reaped on DeleteBroker/Reset/Restore/Close, see the 2026-10-03 note); purely synchronous in-memory backend guarded by a single lockmetrics.RWMutex. Verified this pass: DeleteBroker's lazy removal still drops the whole Broker value (Users map included) from the store.Table in one shot on the next Describe/List read -- no separate top-level user collection to leak. Reboot promotion (promoteBrokerReboot/promoteBrokerUsers) runs synchronously inside the already-held write lock taken by DescribeBroker/ListBrokers/RebootBroker; no new lock paths or goroutines introduced."}

## gopherstack-o7gx follow-up (2026-08-22): default error path emitted InternalError instead of the modeled fault

`handler.go`'s `dispatchMutating` (ReadBody-failure branch) and `writeError`
(default branch) both wrote `errType = "InternalError"` for any
unclassified 500. `mq@v1.39.4` `types/errors.go:98-121` models
`InternalServerErrorException` (`ErrorFault: FaultServer`) as the service's
5xx fault, wired into all 25 of 25 operation error switches in
`deserializers.go` -- universal. `"InternalError"` appears nowhere in
either file, so a real client's
`errors.As(&types.InternalServerErrorException{})` never matched.

Fixed both sites to `errType = "InternalServerErrorException"`.
`TestHandler_OversizedBodySurfacesInternalServerErrorException`
(`handler_oversized_body_test.go`, new) drives a real
`aws-sdk-go-v2/service/mq` client's `CreateBroker` with an oversized
`BrokerName` (exceeds `httputils.MaxRequestBodyBytes`), asserts
`apiErr.ErrorCode() == "InternalServerErrorException"` and
`errors.As(err, &types.InternalServerErrorException{})` with
`ErrorFault() == smithy.FaultServer`; confirmed it fails pre-fix with the
old `"InternalError"` code (hand-reverted, byte-identical restore after).

## 2026-09-13 (gopherstack-xhu2t reqfielddiff campaign, non-query-protocol slice)

`cmd/reqfielddiff` flagged 7 tier-1 fields, all `MaxResults`. Four were
false positives -- `ListBrokers`, `ListConfigurations`,
`ListConfigurationRevisions`, `ListUsers` already read `maxResults`/
`nextToken` via `c.Request().URL.Query()` (handler_brokers.go:112-121,
handler_configurations.go:78-86, handler_configuration_revisions.go:12-25,
handler_users.go:98-108) -- a query-read blind spot the tool can't see
through inline `q.Get("maxResults")` reads rather than a named decode
struct (same class as gopherstack-99nj).

The other three were real:

- `DescribeBrokerEngineTypes.MaxResults`/`DescribeBrokerInstanceOptions.
  MaxResults`: neither handler read any query parameter besides the
  existing `engineType`/`hostInstanceType`/`storageType` filters -- the
  full static catalog (2 engine types, 3 instance options) was always
  returned in one page. Unlike most MaxResults gaps in this campaign, this
  one has real, non-empty, multi-entry data to truncate, so it's a genuine
  observable bug, not just an unread field over always-empty state. Fixed:
  both now paginate via the shared `page.New` (new `mqPaginationParams`
  helper, mirroring `ListBrokers`'s existing inline pattern), page size
  bounded 5-100 per each op's own doc comment (`api_op_DescribeBroker*
  Types/InstanceOptions.go`), default `mqDefaultPageSize`.
- `DescribeSharedResources.MaxResults`/`NextToken`: this backend models no
  AWS RAM cross-account resource sharing (see the pre-existing
  `items_still_open` entry -- `sharedResources` is always `[]`), so
  `MaxResults` has nothing to truncate. `NextToken` is still validated now
  (`page.ValidateToken`): a malformed token is rejected instead of being
  silently ignored, the same "prove it's wired via rejection, not
  truncation" pattern used elsewhere in this campaign when the backing
  data can never exceed one page.

New assertions in the existing `TestRealClient_UsersConfigBroker`'s
"broker engine types and instance options and shared resources" case
(realclient_users_config_broker_test.go) prove `MaxResults=1` truncates
both the 2-entry engine-type list and the 3-entry instance-option list
with a real `NextToken`, and that a malformed `NextToken` on
`DescribeSharedResources` is now rejected.

Gates: `go build ./...` (whole module) clean; `go vet ./services/mq/...`
clean; `go test -race -count=1 -p 2 ./services/mq/...` `ok`; `golangci-lint
run --concurrency 2 --new-from-rev=HEAD ./services/mq/...` 0 issues; `go run
./cmd/paritylint` 0 FAIL. No persisted fields changed, no inventory rows,
no version bump.

## 2026-09-18 invented-field census (acceptguard)

CreateConfiguration's handler read a "description" field CreateConfigurationInput
(mq@v1.39.4) does not declare -- Description is only settable via UpdateConfiguration
(a new revision). Removed the read; the server now always synthesizes a
non-empty description at creation instead of trusting client input no real
client can send. See `TestCreateConfiguration_NoDescriptionMember`.

## 2026-10-03 -- optional Docker-backed brokers (--mq-engine)

`--mq-engine=docker` (`MQ_ENGINE`, default `stub`; `MQ_BROKER_HOST` overrides the advertised host; ports bind 127.0.0.1 unless it is non-loopback, then all interfaces) starts
one container per broker that has a user: `rabbitmq:3.13.7-management` (RABBITMQ) or
`apache/activemq-classic:5.18.7` (ACTIVEMQ), configured with `Users[0]`. The broker is
CREATION_IN_PROGRESS until a real AMQP/STOMP login succeeds, then RUNNING (CREATION_FAILED on start error
or timeout). DescribeBroker reports the real endpoints and, for RabbitMQ, the management console URL.
DeleteBroker, Reset, Restore and Close remove the containers. Container IDs, ports and passwords are
runtime state and are not persisted (no snapshot version bump): Restore relaunches an empty container per
broker with the first username and a random password, so queues, messages and credentials do not survive.
ActiveMQ credentials containing `/ & \ < > " '` are rejected (the image seds them into its config).
Lambda event source mappings consume from these brokers (see services/lambda/PARITY.md). Metadata-only
brokers (the default, or a broker with no users) behave as before. Proven by `broker_engine_test.go` and
the Docker-gated `TestMQESMRealRabbitMQ` / `TestMQESMRealActiveMQ` in services/lambda.

## 2026-10-04 (gopherstack-jrfzw multi-region)

Amazon MQ is region-isolated: each non-home region gets a lazily built sibling `Handler` (own brokers, configurations, users, tags; region-correct ARNs) via `pkgs/regionpeers`. Siblings inherit the docker broker-engine config; the runtime and the bounded port allocator are shared and only the home backend closes the runtime. Lambda MQ event source mappings resolve the broker in its ARN region (`mqRegionResolver`). Snapshots gain an additive `regions` key only when a sibling exists (no version bump; older snapshots restore). Proof: `TestHandler_MultiRegionIsolation`, `TestHandler_MultiRegionPersistence`, `TestHandler_MultiRegionLegacyRestore`, `TestHandler_MultiRegionDockerBrokers`, `TestMQRegionResolver_ResolvesBrokerInARNRegion`, `TestRegionIsolation/mq`.

## 2026-10-04 (reqfielddiff tier-1 pass)

`DescribeSharedResources.MaxResults` stays recorded: the op is structurally always empty (no AWS RAM sharing state), so there is nothing to page.

## 2026-10-09 -- docker ActiveMQ reconfiguration on reboot

`pkgs/container.Runtime` gained `Exec`. A docker-backed ActiveMQ broker (users and configuration are ActiveMQ-only in the MQ API) now applies its configuration revision once it is up, and on RebootBroker applies the promoted users (`simpleAuthenticationPlugin`, console users via `users.properties`/`groups.properties`) and configuration (`activemq.xml`) then restarts the container; the broker stays REBOOT_IN_PROGRESS until it is reachable again. Proof: `TestDockerBrokerReboot_AppliesUsersAndConfiguration`, `TestDockerBrokerReboot_ExecFailureStillPromotes`; verified by hand against the real `apache/activemq-classic:5.18.7` image.

## Notes (2026-10-10 realism pass)

CreateBroker rejects an unsupported engineVersion (ActiveMQ 5.15-5.19, RabbitMQ 3.8-3.13, any patch), a malformed hostInstanceType (also on UpdateBroker) and ActiveMQ user passwords that break the 12-250 character / 4 unique / no `,:=` rules. ListBrokers, ListUsers, ListConfigurations, ListConfigurationRevisions, DescribeBrokerEngineTypes and DescribeBrokerInstanceOptions return BadRequestException for a malformed nextToken. Messages no longer repeat the exception code. Tests: create_broker_input_realism_test.go. In stub mode a broker is RUNNING immediately (CREATION_IN_PROGRESS only with the docker engine); no flag is wired for a stub-mode delay.
