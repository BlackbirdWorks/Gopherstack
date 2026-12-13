---
# PARITY MANIFEST SCHEMA — copy to services/<svc>/PARITY.md, fill, keep updated.
# Purpose: record audit state so the NEXT audit diffs the delta instead of rescanning.
# Re-audit protocol: `git diff <last_audit_commit>..HEAD -- services/<svc>/` for local drift,
# AND check the SDK module for ops added since sdk_version. Only audit changed/new surface;
# trust rows marked ok whose files are unchanged since last_audit_commit.
service: transfer
sdk_module: aws-sdk-go-v2/service/transfer@v1.87.0   # version audited against (go.mod)
last_audit_commit: 1940758f8
last_audit_date: 2026-10-12                          # requiredoutputfields census: all 69 required output
                                                       # members across 51 ops checked, all always populated
                                                       # on the success path; see 2026-09-19 Notes entry.
                                                       # 2026-09-18: reqfielddiff tier-1 request-field audit: 5 tier-1
                                                       # findings, all real (CreateAgreement/UpdateAgreement x
                                                       # EnforceMessageSigning+PreserveFilename,
                                                       # UpdateServer.IdentityProviderType), all fixed and
                                                       # proven by typed-client tests; see 2026-09-18 Notes entry.
overall: A                # WebApp create/wire rewrite to real shape, SecurityPolicy catalog rewrite to real names/algos, Start* op wire fixes, epoch-timestamp bug class fixed across Certificate/HostKey/SSHPublicKey
                           # 2026-08-29 wrapper-key sweep (query/path/header key hunt, cross-service with
                           # apigateway/efs/appconfig): the class this sweep hunts (a handler reading a
                           # query/path/header parameter under a name the real wire never sends) is
                           # STRUCTURALLY N/A here -- grepped every awsAwsjson11_serializeOpHttpBindings*
                           # func in transfer@v1.75.4 serializers.go: zero SetURI/SetQuery calls exist
                           # anywhere in the file (confirmed by exact grep count), only SetHeader for
                           # Content-Type and X-Amz-Target. Transfer is JSON-RPC 1.1, not REST -- every
                           # request member (filters, pagination NextToken/MaxResults, ServerId, etc.)
                           # travels as a JSON body field decoded via encoding/json into a typed Go
                           # struct, matched by struct tag against the real member name, not by an
                           # ad-hoc query/path lookup under a hand-copied key string. No source of the
                           # bug class exists to audit. (JSON body field-name mismatches are a related
                           # but distinct bug class, out of this sweep's scope.)
                           # 2026-08-29 filter/pagination parameter audit (continuation of the
                           # eks/cleanrooms pass, commit 9f7b9d67e): read all 14 List op Input shapes
                           # (api_op_List*.go, transfer@v1.75.4) for constraining parameters. Only ONE
                           # real filter exists across the whole family -- ListProfiles.ProfileType
                           # (LOCAL/PARTNER) -- and it was already correctly honoured. Pagination
                           # (MaxResults/NextToken) already went through one shared helper
                           # (applyNextTokenItems, pkgs/page) for 12 of 14 ops; the other 2
                           # (ListFileTransferResults, ListTagsForResource) declared MaxResults/
                           # NextToken but never applied them -- both FIXED, see the ListFileTransferResults
                           # and Tags family rows below. ServerId/WorkflowId/ConnectorId "By-X" selectors
                           # (ListAccesses/ListAgreements/ListHostKeys/ListUsers/ListExecutions) were
                           # already correctly plumbed to their backend methods. No nested filter
                           # objects and no parsed-then-discarded values found anywhere in this family.
# Per-op or per-op-family status. Values: ok | partial | gap | deferred.
# wire=response/request shape vs SDK; errors=code+HTTP status; state=real mutate/read; persist=in backendSnapshot.
families:
  RouteMatcher: {status: ok, note: "X-Amz-Target prefix \"TransferService.\" matches every real SDK serializer target (verified against all 66 api_op_*.go files in the vendored module); MatchPriority is header-exact. No unreachable ops."}
  Server: {status: ok, note: "CreateServer/DescribeServer/ListServers/StartServer/StopServer/DeleteServer/UpdateServer audited op-by-op (unchanged since 2026-07-12 audit; re-confirmed no timestamp fields exist on DescribedServer in the pinned SDK, so the epoch-seconds bug class does not apply here). FIXED 2026-09-18 (reqfielddiff tier-1): UpdateServerInput.IdentityProviderType was parsed nowhere -- a real client could never change a server's identity provider type after creation. Now applied via UpdateServerFull's SetIdentityProviderType. FIXED 2026-09-20: reverses the 2026-07-12 'creates OFFLINE, StartServer required' claim below -- a real Terraform apply of aws_transfer_server showed the provider only calls CreateServer then DescribeServer while waiting for state ONLINE, never StartServer; a permanent initial OFFLINE fails that wait immediately. CreateServer now seeds STARTING and self-transitions to ONLINE the same way an explicit StartServer does. See 2026-09-20 Notes entry."}
  User: {status: ok, note: "CreateUser/DescribeUser/ListUsers/DeleteUser/UpdateUser audited (unchanged since 2026-07-12). FIXED this pass: DescribeUser's embedded SshPublicKeys[].DateImported was a Format(time.RFC3339) string; real SshPublicKey.DateImported deserializes via smithytime.ParseEpochSeconds (JSON number) -- a real aws-sdk-go-v2 client would fail to parse the string. Now emits awstime.Epoch(...)."}
  Access: {status: ok, note: "CreateAccess/DescribeAccess/ListAccesses/UpdateAccess/DeleteAccess audited (unchanged since 2026-07-12). No Tags/ARN in real AWS for Access -- confirmed still correct."}
  Agreement: {status: ok, note: "unchanged since 2026-07-12 audit. FIXED 2026-09-12 (typed slice 32): ListAgreements' per-item map omitted the real ServerId member (types.ListedAgreement); added, see dated section below. FIXED 2026-09-18 (reqfielddiff tier-1): CreateAgreementInput/UpdateAgreementInput's EnforceMessageSigning/PreserveFilename were parsed nowhere and every agreement silently got the DISABLED default; now applied and echoed on DescribeAgreement."}
  Connector: {status: ok, note: "CreateConnector/DescribeConnector/ListConnectors/UpdateConnector/DeleteConnector unchanged since 2026-07-12. TestConnection/StartFileTransfer/StartDirectoryListing/StartRemoteDelete/StartRemoteMove field-diffed 2026-07-24 -- see the dedicated Start* family entry below (was previously 'deferred'). FIXED this pass: IpAddressType (types.ConnectorsIpAddressType: IPV4/DUALSTACK, added to CreateConnectorInput/UpdateConnectorInput/DescribedConnector since v1.69.4) is now accepted on Create/UpdateConnector and echoed on DescribeConnector; not validated as an enum, matching the sibling Server.IpAddressType field in this same package, which also accepts any string. ListedConnector has no IpAddressType field in real AWS (confirmed via types.go and the deserializer), so ListConnectors correctly omits it."}
  Profile: {status: ok, note: "unchanged since 2026-07-12 audit."}
  Workflow: {status: ok, note: "unchanged since 2026-07-12 audit."}
  Certificate: {status: ok, note: "FIXED this pass (field-diffed against types.DescribedCertificate/ListedCertificate/ImportCertificateInput/UpdateCertificateInput): (1) epoch-seconds bug class -- NotBeforeDate/NotAfterDate were Format(time.RFC3339) strings, now awstime.Epoch(...) JSON numbers, matching the real smithytime.ParseEpochSeconds deserializer; (2) ActiveDate/InactiveDate existed on the backend Certificate struct but were never accepted by Import/UpdateCertificate nor surfaced on the wire -- both are now real ImportCertificateInput/UpdateCertificateInput fields (via new ImportCertificateFull/UpdateCertificateFull) and Status is computed the way AWS docs describe (ActiveDate/InactiveDate override NotBefore/NotAfter when set); (3) CertificateChain and PrivateKey were entirely unaccepted real ImportCertificateInput fields -- now accepted, with PrivateKey presence surfaced as the real 'Type' field (CERTIFICATE vs CERTIFICATE_WITH_PRIVATE_KEY) on Describe/List; (4) Serial is now extracted from parsed PEM certs and surfaced on Describe; (5) ListCertificates was emitting an invented 'Usage' field -- real ListedCertificate has no Usage member at all (only DescribedCertificate does) -- removed, and added the real ActiveDate/InactiveDate/Description/Type fields that were missing from the list response."}
  HostKey: {status: ok, note: "FIXED this pass: DateImported was a Format(time.RFC3339) string in both DescribeHostKey and ListHostKeys; real DescribedHostKey/ListedHostKey.DateImported deserializes via smithytime.ParseEpochSeconds (JSON number) -- same epoch-seconds bug class as sagemaker/glue/ssm/iot/cloudtrail. Now emits awstime.Epoch(hk.CreatedAt)."}
  Tags: {status: ok, note: "unchanged since 2026-07-12 audit. FIXED 2026-08-29 (filter/pagination parameter audit): ListTagsForResource declared real MaxResults/NextToken members (api_op_ListTagsForResource.go) but the handler never applied them, always returning every tag in one unbounded page. Now routed through the existing applyNextTokenItems shared helper (pkgs/page), same as every other List op in this service. Proven via TestListTagsForResource_SDKRoundTrip_Pagination (list_filter_params_test.go), hand-reverted/confirmed-failing/restored."}
  WebApp: {status: ok, note: "FIXED this pass (gaps gopherstack-h2aa, closed): CreateWebApp previously only accepted Tags and silently dropped the *required* CreateWebAppInput.IdentityProviderDetails field; the backend WebApp model had no EndpointDetails/AccessEndpoint/WebAppEndpointPolicy/WebAppUnits fields at all. Rewrote the whole family against the real SDK: (1) DELETED the invented WebAppIdentityProviderDetails shape (IdentityProviderType/InstanceArn/Role/Url/Directory/Function) -- real Transfer web apps support ONLY IdentityCenterConfig{InstanceArn,Role} as an identity provider (a completely different, narrower shape than the multi-IdP-type shape Transfer *servers* use, which this code had copy-pasted); replaced with WebAppIdentityCenterConfig matching real IdentityCenterConfig (create)/DescribedIdentityCenterConfig (describe, adds server-generated ApplicationArn)/UpdateWebAppIdentityCenterConfig (update, Role only -- InstanceArn is immutable post-creation). (2) Added WebAppVpcConfig (SecurityGroupIds/SubnetIds/VpcId on create, server-generates VpcEndpointId; DescribedWebAppVpcConfig on describe deliberately omits SecurityGroupIds -- confirmed via real SDK type, not a bug) plus AccessEndpoint/WebAppEndpoint(synthesized)/WebAppEndpointPolicy(STANDARD default)/WebAppUnits(Provisioned, defaults to 1)/EndpointType(PUBLIC/VPC derived from VpcConfig presence). (3) CreateWebApp now validates IdentityProviderDetails.IdentityCenterConfig{InstanceArn,Role} as required, matching the real 'This member is required' contract. (4) UpdateWebApp now only allows updating the real-AWS-mutable subset: AccessEndpoint, VPC SubnetIds (not VpcId/SecurityGroupIds), IdentityCenterConfig.Role (not InstanceArn), WebAppUnits. (5) DescribeWebApp/ListWebApps now emit DescribedIdentityProviderDetails.IdentityCenterConfig / DescribedEndpointDetails.Vpc under their real nested-union wire keys instead of the old flat invented shape. FIXED this pass: WebAppVpcConfig (create) and UpdateWebAppVpcConfig (update) both gained IpAddressType (types.WebAppVpcEndpointIpAddressType: IPV4/DUALSTACK) since v1.69.4; now accepted on both CreateWebApp's EndpointDetails.Vpc and UpdateWebApp's EndpointDetails.Vpc, stored on the backend's WebAppVpcConfig. DescribedWebAppVpcConfig (the Describe-side shape) genuinely has no IpAddressType member in real AWS -- same asymmetry already documented above for SecurityGroupIds -- so it is deliberately never echoed on DescribeWebApp/ListWebApps; pinned by TestHandler_CreateWebAppVpcEndpoint and TestHandler_UpdateWebAppVpcIPAddressType."}
  SSHPublicKey: {status: ok, note: "FIXED this pass (gap gopherstack-ujj5, closed): ImportSshPublicKey now validates UserName is an existing user on ServerId (ResourceNotFoundException / ErrUserNotFound) before importing a key, matching the same not-found-parent validation pattern used by CreateAccess/CreateAgreement elsewhere in this service. 50-key-per-user limit and duplicate-body dedup (audited 2026-07-12) remain correct."}
  SecurityPolicy: {status: ok, note: "FULLY REWRITTEN this pass against the current AWS docs (docs.aws.amazon.com/transfer/latest/userguide/security-policies.html and .../security-policies-connectors.html, fetched live 2026-07). FOUND AND DELETED gopherstack-invented catalog entries that never existed in real AWS: 'TransferSecurityPolicy-Connector-2023-05' and 'TransferSecurityPolicy-FIPS-Connector-2023-05' used the wrong naming pattern entirely -- real SFTP-connector security policies use the 'TransferSFTPConnectorSecurityPolicy-' prefix, not 'TransferSecurityPolicy-*Connector*'; 'TransferSecurityPolicy-PQ-SSH-2023-04'/'-PQ-SSH-FIPS-2023-04' used fabricated KEX algorithm names (e.g. a made-up 'ecdh-sha2-nistp256-kyber-512r3-sha256-d00@openquantumsafe.org' identifier) -- the real (now-deprecated) names were '-PQ-SSH-Experimental-2023-04'/'-PQ-SSH-FIPS-Experimental-2023-04' and are superseded by the real 2025 mlkem-hybrid-KEX policies, which are what the catalog now contains. Catalog now has 12 real SERVER policies (2018-11 through 2025-03, plus AS2Restricted-2025-07 and SshAuditCompliant-2025-02) and 3 real CONNECTOR policies (2023-07/2024-03/FIPS-2024-10), each with SshCiphers/SshKexs/SshMacs/TlsCiphers (or SshHostKeyAlgorithms for connectors) transcribed field-for-field from the real per-policy JSON documented by AWS. Also added ContentEncryptionCiphers/HashAlgorithms (AS2) to SERVER policy responses -- these exist in real AWS's actual wire JSON but are not yet modeled as typed fields on the pinned go SDK's DescribedSecurityPolicy struct (SDK modeling lag), so they're additive/harmless extra JSON, not a wire break."}
  StartOperations: {status: ok, note: "FULLY WIRE-DIFFED this pass (previously deferred, un-diffed) against api_op_Start{FileTransfer,DirectoryListing,RemoteDelete,RemoteMove}.go. FOUND AND FIXED real wire-shape bugs, not just stub-vs-real: StartDirectoryListingInput.RemoteDirectoryPath is singular+required (gopherstack had an invented plural 'RemoteDirectoryPaths' array, unvalidated); output key is 'ListingId' (gopherstack returned 'DirectoryListingId', which does not exist in real AWS) and was missing the required 'OutputFileName' field entirely (now synthesized as '<connectorId>-<listingId>.json' per AWS docs). StartRemoteDeleteInput.DeletePath is singular+required (gopherstack had an invented plural 'DeletePaths' array); output key is 'DeleteId' (gopherstack returned 'TransferId', which does not exist on StartRemoteDeleteOutput). StartRemoteMoveInput.SourcePath/TargetPath are singular+required (gopherstack had an invented plural 'SourcePaths' array); output key is 'MoveId' (gopherstack returned 'TransferId', which does not exist on StartRemoteMoveOutput). All four ops now validate their real required fields and return InvalidRequestException when missing. StartFileTransfer was already correct (TransferId matches real StartFileTransferOutput)."}
  Execution/SendWorkflowStepState: {status: ok, note: "FIXED this pass (2026-08-28, gopherstack-wrapper-key-sweep): audited op-by-op for the first time -- this family had zero mentions anywhere in this manifest before this pass despite being real, routed ops. ListExecutions/DescribeExecution per-item maps carried an invented 'WorkflowId' key not on types.ListedExecution/DescribedExecution (transfer@v1.75.4 -- WorkflowId is only a sibling top-level response field, confirmed via api_op_ListExecutions.go/api_op_DescribeExecution.go); harmless to a typed client (unknown keys ignored) but removed for wire accuracy. InitialFileLocation/ServiceMetadata/Results/ExecutionRole/LoggingConfiguration/PosixProfile (all real DescribedExecution/ListedExecution members) remain unmodeled -- the backend's Execution.InitialFileLocation field exists but is never populated anywhere (executions are only ever created via the CreateExecution test-seed helper, not a real upload-triggered pipeline), so there is no real state to surface; left as an honest gap rather than fabricated. Proven via TestListExecutionsAndDescribeExecution_NoFabricatedWorkflowId (wire_field_fixes_test.go), hand-reverted/confirmed-failing/restored."}
  TestIdentityProvider: {status: ok, note: "audited for the first time this pass (2026-08-28) -- zero prior mentions in this manifest. StatusCode/Message/Response/Url all present on the wire and match types.TestIdentityProviderOutput (transfer@v1.75.4); Url is emitted as an empty string since this backend has no real API-Gateway/Lambda endpoint to report -- correct (present, not fabricated) rather than omitted or invented."}
  WebAppCustomization: {status: fixed, note: "audited for the first time this pass (2026-08-28) -- zero prior mentions in this manifest despite DeleteWebAppCustomization/DescribeWebAppCustomization/UpdateWebAppCustomization being real, routed ops. FIXED: (1) DescribeWebAppCustomization was missing the required 'Arn' member of types.DescribedWebAppCustomization entirely -- a real client always got a nil Arn; now built via the existing webAppARN(accountID, region, webAppID) helper already used by DescribeWebApp/ListWebApps. (2) UpdateWebAppCustomization returned an empty struct instead of the required 'WebAppId' member of types.UpdateWebAppCustomizationOutput -- a real client always got a nil WebAppId back regardless of which web app was updated; now returns it from the backend's UpdateWebAppCustomization result, which already carried it and was simply being discarded. Proven via TestDescribeWebAppCustomization_Arn_RealClient and TestUpdateWebAppCustomization_WebAppId_RealClient (wire_field_fixes_test.go), both hand-reverted/confirmed-failing/restored."}
  ListFileTransferResults: {status: ok, note: "gopherstack-tp8x (2026-08-21), fixed: was one row per TRANSFER with a 'FilePaths' array of every file (this backend's r.Files); real types.ConnectorFileTransferResult's member is the singular 'FilePath' -- one row per file, not a list. Also: TransferId is a required ListFileTransferResultsInput member (api_op_ListFileTransferResults.go) and the handler was ignoring it entirely, listing every transfer for the connector instead of the one specified -- added GetFileTransferResult(connectorID, transferID) and required-field validation for both ConnectorId and TransferId. Locked by TestListFileTransferResults_OneRowPerFile_RealClient (3-file transfer, real SDK client), TestListFileTransferResults_SingleFile_RealClient, TestHandler_StartFileTransferPersistsRecord. FIXED 2026-08-29 (filter/pagination parameter audit): MaxResults/NextToken (also real ListFileTransferResultsInput members) were read into the handler's input struct but never applied -- every call returned every file in the transfer regardless of MaxResults, with no NextToken ever emitted. Now routed through applyNextTokenItems. In practice the real per-transfer file count is capped at 10 (StartFileTransfer's own SendFilePaths/RetrieveFilePaths limit, per that op's docs), so this bounds how much truncation ever mattered, but the parameter is real and is now honoured rather than silently ignored. Proven via TestListFileTransferResults_SDKRoundTrip_Pagination, hand-reverted/confirmed-failing/restored."}
  Persistence: {status: ok, note: "unchanged since 2026-07-12 audit; new WebApp/Certificate fields ride the existing store.Table[T] generic Snapshot/Restore, no manual persistence.go wiring needed (confirmed via TestPersistence_FullStateRoundTrip)."}
gaps: []
items_still_open: []
structural_gaps:
  - "No FTP/FTPS/AS2 listener exists, and workflows (WorkflowDetails OnUpload) never run on SFTP upload. SFTP is real but opt-in (sftp.go, EnableSFTP): ONLINE SFTP servers bind a loopback SSH listener (dynamic port, SFTPAddress) mapped onto S3 (Domain=S3) or an EFS file system's host directory (Domain=EFS). SERVICE_MANAGED key auth, AWS_LAMBDA key/password auth and API_GATEWAY key/password auth work; SftpAuthenticationMethods *_AND_PASSWORD is unsupported, host-key changes apply on the next listener (re)start, directory rename is unsupported."
  - "AWS_DIRECTORY_SERVICE logins are refused: the Directory Service emulator models directories but no users or credentials, so there is nothing to authenticate against (Access/ExternalId group resolution is likewise unmodeled)."
  - "SFTP role enforcement runs only when the IAM emulator knows the user's role; an unknown role is unrestricted (emulated setups often use placeholder roles). Known roles are evaluated with services/iam EvaluatePolicies (role policies AND the session Policy, with ${transfer:UserName/HomeDirectory/HomeBucket/HomeFolder} substituted): read=s3:GetObject, write/mkdir=s3:PutObject, delete/rmdir=s3:DeleteObject, list=s3:ListBucket (s3:prefix/s3:delimiter context), root listing=s3:ListAllMyBuckets; EFS: elasticfilesystem:ClientMount for read/list, ClientWrite for write/delete/mkdir. Stat is not gated. FTPS is not implemented."
  - "StartFileTransfer.CustomHttpHeaders is accepted but cannot be applied: the emulator never sends AS2 messages and no SDK output (ListFileTransferResults) echoes request headers."
deferred: []
leaks: {status: clean, note: "Shutdown(ctx) stops the backend's worker (StartServer/StopServer async-transition timer) via Backend.Close(); no goroutine or timer outlives the service. leak_test.go / leak_main_test.go already cover this. No new goroutines/tickers were introduced this pass."}
---

## Notes

### 2026-10-19 (gopherstack-49qct.30): SFTP identity providers, role enforcement, EFS

API_GATEWAY IdP calls GET {Url}/servers/{id}/users/{user}/config?protocol=SFTP&sourceIp=... with a Password header (sftp_apigw.go); app wiring resolves execute-api hosts and /restapis/ URLs in-process via InvokeStage, anything else goes through pkgs/httpclient. Responses share the Lambda shape (Role, Policy, HomeDirectory, HomeDirectoryDetails, PublicKeys). Role/session-policy enforcement in sftp_authz.go; Domain=EFS homes in sftp_efs.go over efs.FileSystemHostDir. Proven by real pkg/sftp client tests (sftp_idp_authz_test.go).

### 2026-10-12 (deep realism pass)

Server, user, key, workflow and connector flows turned up four deviations (user_and_idp_validation_test.go,
resource_id_shape_test.go):
- Resource IDs other than servers were `<prefix><uuid[:20]>` with hyphens (`w-2ba81091-9fd4-4a58-9`), violating the SDK
  patterns (`w-[a-z0-9]{17}`, `c-`/`p-`/`a-`/`cert-`/`webapp-`/`hostkey-`/`key-` + 17 hex, UUID execution IDs) that
  terraform-provider-aws checks on workflow_id; all IDs now come from one generator.
- CreateServer accepted API_GATEWAY / AWS_DIRECTORY_SERVICE / AWS_LAMBDA without the IdentityProviderDetails member the
  SDK docs make mandatory (Url / DirectoryId / Function), and SERVICE_MANAGED with details; both now return
  InvalidRequestException.
- CreateUser/UpdateUser accepted LOGICAL without mappings, mappings without LOGICAL, and HomeDirectory together with
  mappings (the CreateUserInput docs forbid each).
- DescribeUser/ListUsers emitted `HomeDirectory: ""` for LOGICAL users; the member is omitted now.

Lenient on purpose: the user Role ARN and HomeDirectory target are not resolved against IAM/S3 (CreateUser accepts a
role that does not exist), and server state transitions complete after a fixed 100ms rather than modeling real startup time.

### 2026-09-20: transferfamily-and-msk Terraform coverage -- 3 real Server bugs found

Wiring `aws_transfer_server`/`_user`/`_access` for real Terraform-fixture
coverage (transferfamily-and-msk), all found via actual `tofu apply`/`destroy` +
TF_LOG=trace, none of which unit tests alone had caught:

1. CreateServer hung the apply: the provider calls only CreateServer then
   DescribeServer while polling for state ONLINE, never StartServer. Fixed:
   CreateServer now seeds STARTING (self-transitions to ONLINE via the same
   async path StartServer uses) instead of a permanent OFFLINE.
2. Server IDs (`"s-" + uuid.NewString()[:20]`) contained hyphens; the
   provider's own `server_id` argument validation on aws_transfer_user/
   _access rejects anything but lowercase alphanumeric and errored before
   any request was even sent. Fixed: IDs are now `"s-"` + 17 lowercase hex
   chars, hyphen-free.
3. DeleteServer required OFFLINE (ConflictException otherwise), but the
   provider destroys aws_transfer_server via DescribeServer + DeleteServer
   only, never StopServer -- a fabricated precondition that would make a
   normal (ONLINE) server undeletable via Terraform. Removed; ErrServerOnline
   sentinel deleted as dead code.

### 2026-09-19 (gopherstack-r80d): requiredoutputfields census, 0 findings

Read the success-path wire construction for all 51 ops with >=1 required output
member (69 members total, per `cmd/requiredoutputfields`): Access/Agreement/
Connector/Profile/Server/User/WebApp/Workflow/Certificate/HostKey/SSHKey/
SecurityPolicy families plus Start*/TestIdentityProvider/ListFileTransferResults.
Every required member is always present on success (identifiers echoed from
created/looked-up state, list members always non-nil slices, error paths return
before the response is built). No fixes needed.

### 2026-09-18 zeroguard census: omitted-member blanking on 6 ops (12 fields)

UpdateAccess/UpdateUser (Role, HomeDirectory, Policy -- Policy was hidden
behind a `SetPolicy` flag itself derived from `!= ""`, same bug one layer
up), UpdateCertificate (Description), UpdateConnector (Url, AccessRole,
LoggingRole, SecurityPolicyName), UpdateServer (Certificate, HostKey,
LoggingRole, PreAuthenticationLoginBanner, PostAuthenticationLoginBanner,
SecurityPolicyName) and UpdateWebApp (AccessEndpoint) decoded these as
plain strings, so an update omitting the field blanked stored state. Fixed
by decoding as `*string` and applying only when non-nil. zeroguard rows
25 -> 9; the rest are required lookup identifiers (ServerId/ExternalId/
CertificateId/ConnectorId/ProfileId/UserName/WebAppId).

### 2026-09-18 (gopherstack-xhu2t): reqfielddiff tier-1 request-field sweep

Fixed all 5 tier-1 findings: CreateAgreement/UpdateAgreement's EnforceMessageSigning and
PreserveFilename (both previously parsed nowhere, silently defaulting to DISABLED) and
UpdateServer's IdentityProviderType (previously never applied). Proven by
`TestAgreement_EnforceMessageSigningAndPreserveFilename_RealClient` and
`TestUpdateServer_IdentityProviderType_RealClient` (wire_field_fixes_test.go). Tier-1:
5 -> 0 (`go run ./cmd/reqfielddiff -dir transfer`). Added 2 additive persisted fields
(Agreement.EnforceMessageSigning/PreserveFilename) to the snapshot inventory golden, no
version bump.

### 2026-09-12 (gopherstack-n3zi): typed-client round trips for the 42-op tail, 29/71 -> 71/71

Added `realclient_access_agreement_and_connector_test.go`: 16 tests, each building a real
`transfer` SDK client against `Handler` and round-tripping every previously-
untyped op (Access/Agreement/Certificate/Connector/HostKey/Profile/WebApp/
Workflow lifecycles, SshPublicKey import+delete, TestConnection,
StartDirectoryListing/StartRemoteDelete/StartRemoteMove, ListExecutions,
StartServer/StopServer/UpdateServer with `require.Eventually` for the async
STARTING->ONLINE/STOPPING->OFFLINE transition, TestIdentityProvider,
DescribeSecurityPolicy/ListSecurityPolicies, TagResource/UntagResource, and
UpdateUser). Transfer typed coverage: 29/71 -> 71/71.

**Real bug found and fixed**: `handleListAgreements` (handler_agreements.go)
omitted `ServerId` from each summary entry, even though `DescribeAgreement`'s
own per-item map includes it and real `types.ListedAgreement` (confirmed
against transfer@v1.75.4/types/types.go:1843, `ServerId *string`) declares
the member. Fixed by adding `"ServerId": ag.ServerID` to the list's per-item
map. Locked by `TestRealClient_AgreementLifecycle`, which asserts
`listed.Agreements[0].ServerId` decodes to the real value.

**Accept-and-drop finding, not fixed**: `TagResource`/`UntagResource`
(tags.go) never validate that the given `resourceArn` corresponds to a real
resource -- tagging a fabricated ARN silently succeeds and creates a
`tagsStore` entry with no owner. This is a pre-existing, permissive design
already consistent with how this file's `ListTagsForResource` behaves (an
unknown ARN returns an empty tag map rather than an error), so left as-is
rather than introducing new FK validation as a side effect of a coverage
pass.

`go build ./...`, `go vet ./...` clean repo-wide. `go test -race -count=1
./services/transfer/...` and `./pkgs/persistence/...` pass. `golangci-lint
run --new-from-rev=HEAD services/transfer/...` 0 issues. No persistence
schema/version change. `go run ./cmd/paritylint` stays at 0 FAIL.

- **Server initial state**: AWS creates Transfer servers in the `OFFLINE` state; `StartServer` is
  required to transition to `ONLINE` (confirmed via
  https://docs.aws.amazon.com/transfer/latest/userguide/create-server.html). This is easy to get
  backwards because it "feels" like a newly-created server should be usable immediately -- it
  isn't, in real AWS. `AddServerInternal` (a test-only seed helper, not a routed op) intentionally
  still seeds `ONLINE` for test convenience and was left as-is.

- **Tags-creation-visibility bug class**: `InMemoryBackend` keeps two separate copies of a
  resource's tags: the resource struct's own `.Tags` field (used by that resource's own
  Describe/List handler) and a generic `tagsStore map[arn]map[string]string` (used only by the
  cross-resource `TagResource`/`UntagResource`/`ListTagsForResource` ops). `initTagsStore` seeds
  the latter from the former at creation time. Because these are two independent copies, a
  resource's own Describe output can look completely correct while `ListTagsForResource` on the
  same resource's ARN returns nothing -- exactly the "real-looking op may be a disguised stub"
  trap called out in parity-principles.md #4. Before this pass only Server/Connector/Workflow
  called `initTagsStore`; Agreement/Profile/User/WebApp/Certificate/HostKey did not. Any *new*
  taggable resource type added to this service must call `initTagsStore` at creation or reintroduce
  this bug. The mirror-image delete-side bug (a `Delete*` removes the resource's own row but
  leaves its `tagsStore[ARN]` entry behind forever) is fixed for all 8 types as of the
  2026-09-04 pass below -- any *new* taggable resource type must also clear `tagsStore` on
  delete, or reintroduce that bug instead.

- **Access has no ARN and no Tags in real AWS.** `CreateAccessInput`/`DescribedAccess`/
  `ListedAccess` in the real SDK have no `Tags` member and Access is not independently taggable
  (it's identified by `ServerId`+`ExternalId`, no ARN). gopherstack's `createAccessInput` still
  accepts a `Tags` field and the backend stores it, but since real SDK clients never populate that
  field, this is inert surface rather than a wire break -- left as-is rather than removed, to avoid
  unnecessary churn.

- **`ListedX` vs `DescribedX` shapes are intentionally different in real AWS** for
  Certificate/HostKey/Agreement (list variants omit `Tags`; some omit fields present on Describe).
  Don't "fix" a list handler to add `Tags` just because the matching Describe handler has it --
  check the real `ListedX` struct first. `ListedWebApp` and `ListedAccess` are exceptions worth
  remembering: `ListedWebApp.Arn` is *required* (fixed this pass) but `ListedAccess` has no `Arn`
  at all (correctly absent in gopherstack already).

- **Route matching**: transfer is single-endpoint AWS JSON 1.1 (`X-Amz-Target: TransferService.<Op>`,
  `Content-Type: application/x-amz-json-1.1`). `RouteMatcher` does a header-prefix match, which is
  the correct/only discriminator for this protocol (verified against all 66 real SDK serializers) --
  there is no path/method dimension to get wrong here, unlike REST-XML/REST-JSON services.

- **Epoch-seconds timestamp bug class (2026-07-24 pass)**: transfer is awsjson1.1, and every
  `time.Time`-typed field on this service's real SDK response types (`Certificate.ActiveDate` /
  `InactiveDate` / `NotBeforeDate` / `NotAfterDate`, `HostKey.DateImported`, `SshPublicKey.DateImported`)
  deserializes via `smithytime.ParseEpochSeconds` (confirmed by reading `deserializers.go` in the
  vendored SDK module) -- i.e. the wire value must be a JSON *number* of seconds since epoch, not an
  RFC3339 string. gopherstack had `.Format(time.RFC3339)` on all of these; a real `aws-sdk-go-v2`
  client hitting this mock would fail every `DescribeCertificate`/`DescribeHostKey`/`ListHostKeys`/
  `DescribeUser` (embedded SshPublicKeys) call with "expected X to be a JSON Number, got string
  instead". Fixed via `pkgs/awstime.Epoch(...)`, the same helper used to fix this exact bug class in
  sagemaker/glue/ssm/iot/cloudtrail. `Server`/`Connector`/`Agreement`/`Profile`/`Workflow` have no
  timestamp fields on their real Described*/Listed* SDK types (confirmed), so this bug class does
  NOT apply to them despite each having an internal `CreatedAt` -- don't "fix" those by inventing a
  `CreatedDate` wire field that doesn't exist in real AWS.

- **WebApp identity provider is IdentityCenterConfig-only, NOT the server multi-IdP shape.**
  Transfer *servers* support SERVICE_MANAGED/API_GATEWAY/AWS_DIRECTORY_SERVICE/AWS_LAMBDA identity
  providers (see `IdentityProviderDetails` in models.go, still correct for servers). Transfer *web
  apps* are a completely separate, narrower resource that supports only IAM Identity Center as an
  identity provider (`WebAppIdentityProviderDetails` is a smithy union with exactly one member,
  `IdentityCenterConfig`). The pre-2026-07-24 code had copy-pasted the server's multi-field
  IdentityProviderDetails shape onto WebApp, which doesn't correspond to anything in the real SDK.
  If a future audit needs to touch WebApp identity again: Create takes
  `IdentityCenterConfig{InstanceArn,Role}` (both required), Describe returns
  `DescribedIdentityCenterConfig{ApplicationArn,InstanceArn,Role}` (ApplicationArn is
  server-assigned), Update takes `UpdateIdentityCenterConfig{Role}` only -- InstanceArn is immutable
  post-creation.

- **Real AWS security-policy names for SFTP connectors use a different prefix than server
  policies**: `TransferSFTPConnectorSecurityPolicy-*`, not `TransferSecurityPolicy-*Connector*`.
  The pre-2026-07-24 catalog had invented names in the latter (wrong) pattern that never existed in
  real AWS. If extending the catalog again, get the exact current name/algorithm list from
  `docs.aws.amazon.com/transfer/latest/userguide/security-policies.html` (servers) or
  `.../security-policies-connectors.html` (connectors) -- the per-policy JSON blocks on those pages
  are the ground truth; don't guess at names or algorithm lists.

## gopherstack-y1zn (2026-08-21): unknown-key sweep, 1 fixed, 1 deferred, 2 false positives

Part of the gopherstack-us9u/g479 map-literal scanner's 526-key unknown-key
bucket triage.

- `CreateWorkflow`/`DescribeWorkflow`: {wire: fixed} -- workflowStepToMap
  emitted "Timeout" for a CUSTOM step; real member
  (types.CustomStepDetails) is "TimeoutSeconds". Proven via
  `TestDescribeWorkflow_CustomStepTimeoutSecondsKey_RealClient`
  (wire_field_fixes_test.go), hand-reverted/confirmed-failing/restored/
  `md5sum`-verified byte-identical.
- `ListFileTransferResults`: {wire: fixed, note: "confirmed real bug, then
  deferred, now fixed by gopherstack-tp8x (2026-08-21) -- see the
  ListFileTransferResults family entry above for the full fix and its
  multi-file-cardinality proof."}
- `DescribeSecurityPolicy`: rejected, not a bug. `ContentEncryptionCiphers`/
  `HashAlgorithms` (AS2) look unknown to the pinned SDK's
  `types.DescribedSecurityPolicy` struct, but a prior pass (see
  `securityPolicyDef`'s doc comment, handler_security_policies.go) already
  verified against current AWS documentation that real AWS sends these
  fields on the wire -- the pinned SDK's Go struct just hasn't caught up yet.
  Left as-is per that prior, already-documented decision.

## gopherstack-fabricated-enum sweep (2026-08-23): 1 fixed, request-side fabricated enum values

Part of a repo-wide sweep for enum *values* gopherstack invents that don't
exist in the pinned SDK's `types/enums.go` (distinct from the field-name/
map-key class above) -- see `iam`'s `SummaryKeyType: "SAMLProviders"` for
the instance that started the campaign.

- `SendWorkflowStepState`: {wire: fixed, severity: unmatchable state --
  highest}. `SendWorkflowStepStateInput.Status` is `types.CustomStepStatus`
  (transfer@v1.75.4 `api_op_SendWorkflowStepState.go`), whose only real
  values are `SUCCESS`/`FAILURE`. gopherstack required `COMPLETE`/
  `EXCEPTION` instead -- values `CustomStepStatus` does not define -- so
  **no real client could ever successfully call this operation**: the SDK
  can only send `CustomStepStatusSuccess`/`CustomStepStatusFailure`, and
  gopherstack rejected both with a 400 `InvalidRequestException`. A prior
  test (`workflows_test.go`) had this backwards, explicitly commenting
  `SUCCESS`/`FAILURE` as "old non-AWS value[s]". Fixed in `models.go`
  (`workflowStepStatusSuccess`/`workflowStepStatusFailure` constants) and
  `workflows.go`. Proven via
  `TestSendWorkflowStepState_CustomStepStatus_RealClient`
  (wire_field_fixes_test.go), a real `transfersdk.Client` round-trip
  asserting `DescribedExecution.Status` decodes to
  `types.ExecutionStatusCompleted`; hand-reverted, confirmed failing
  against unfixed code (`InvalidRequestException: Status must be COMPLETE
  or EXCEPTION, got "SUCCESS"`), restored, `md5sum`-verified
  byte-identical.

## Handler-collision determinism sweep (2026-08-31, gopherstack-id70)

Same defect and fix as the census in `cmd/reqfielddiff`/`cmd/reqfieldscan`
(ef0eef041, appsync e2643a6dd). This package's `Ssh`/`SSH` acronym casing
gives it 2 op/handler pairs needing the ambiguous fold, 2 of them
genuine collisions between an exported backend method and the real
unexported handler: `DeleteSshPublicKey`, `ImportSshPublicKey`.

Verified directly rather than assumed: ran the unpatched tool from
`ef0eef041~1` five times and diffed against the fixed tool at HEAD, for
both `cmd/reqfieldscan` and `cmd/reqfielddiff`. Both were byte-identical
across all 5 old runs and HEAD (71 SDK operations compared) -- the
determinism defect never flipped a finding here, because the resolution
that actually mattered (this package's dispatch-table union) already
carried the correct field set regardless of which fold candidate won.

Verdict: confirmed zero damage, not merely predicted.

## 2026-08-31: parity-targeting method correction re-derivation (gopherstack-6flj/21my)

Queue derivation: real `Describe*`/`List*` ops in transfer@v1.75.4 (27 total) whose full
name never appears (case-insensitive, glob-expanded) verbatim anywhere in this file.
Mechanical grep gave 4: `DescribeAgreement`, `DescribeProfile`, `ListSecurityPolicies`,
`ListWorkflows`. All 4 turned out to be false positives -- this file names them only via
their family rows (`Agreement:`, `Profile:`, `SecurityPolicy:`, `Workflow:`), consistent
with the 2026-08-30 wrapper-key-sweep note's grouped-family notation. Independently
re-verified all 4 field-by-field against transfer@v1.75.4's `types.go`/`deserializers.go`
(both wrapper key and per-item shape) rather than trusting the "ok" status: all 4 confirmed
genuinely clean (`DescribedAgreement`/`ListedAgreement`, `DescribedProfile`/`ListedProfile`,
`ListSecurityPoliciesOutput`, `ListedWorkflow` all field-exact).

**Walked neighbours instead of forcing a finding on the flagged set.** Spot-checked the
Certificate family (recently rewritten, per the "FIXED this pass" note above) and found one
real bug:

**`ListCertificates` omitted the real `Usage` member.** `types.ListedCertificate`
(transfer@v1.75.4 `deserializers.go`, `awsAwsjson11_deserializeDocumentListedCertificate`,
case `"Usage"`) declares `Usage` identically to `types.DescribedCertificate`'s -- backed by
real, tracked state (`Certificate.Usage`) and already emitted correctly by
`DescribeCertificate` (`handler_certificates.go`) -- but `ListCertificates`' per-item map
never carried it through, so a real client's `ListCertificates().Certificates[i].Usage` was
always empty regardless of what the certificate was imported with. The existing PARITY note
above (this file, `Certificate:` row) claims "real `ListedCertificate` has no Usage member
at all" -- that claim does not hold against the currently pinned SDK (confirmed via
`deserializers.go`'s `case "Usage":` in `awsAwsjson11_deserializeDocumentListedCertificate`);
either the note was wrong when written or the SDK gained the field since. Fixed:
`handler_certificates.go`'s `handleListCertificates` now includes `"Usage": c.Usage`.

Test: `TestListCertificates_Usage_RealClient` (`wire_field_fixes_test.go`), imports two
certificates with distinct `Usage` values via the real SDK client, asserts both round-trip
through `ListCertificates`. Verified failing pre-fix (`Usage` decoded empty for both).

Protocol: transfer is JSON-RPC 1.1 (`awsAwsjson11`, confirmed from
`deserializers.go`'s function prefix) -- no case folding, so any naming mismatch found here
would be a hard failure, not a case-only latent bug.

No wrapper-key mismatches, no hard decode errors, no transpositions, no invented elements
found in the 4 flagged families or the Certificate family this pass. Pages fetched: 0
(module cache used throughout).

Gates: `go build ./...` clean; `go vet ./...` clean;
`go test -race -count=1 ./services/transfer/...` clean; `golangci-lint run
./services/transfer/...` 0 issues. No `nolint` directives in any file touched
(`handler_certificates.go`, `wire_field_fixes_test.go`).

## 2026-09-04: ghost tagsStore rows after delete (8 resource types, resource-leak + wire bug)

`DeleteUser` was fixed (b8484292f) to clear its `tagsStore` entry so a recreated user
doesn't inherit a dead one's tags. That fix covered only the direct `DeleteUser` call --
every other resource type that calls `initTagsStore` at creation
(`Agreement`/`Certificate`/`Connector`/`Profile`/`HostKey`/`Server`/`WebApp`/`Workflow`)
had no matching cleanup on its own `Delete*` path, and `DeleteServer`'s cascade deletes
users/agreements/host keys by manipulating their tables directly (`b.users.Delete(...)`
etc.), bypassing `DeleteUser`/`DeleteAgreement`/`DeleteHostKey` entirely -- so even a
correct per-resource fix would not have covered a server-cascade delete.

Effect: `tagsStore` (a plain `map[string]string` keyed by ARN, separate from each
resource's own `.Tags` field, persisted via `Snapshot()`) never shrinks as resources are
deleted -- an unbounded map growth over the backend's lifetime (dimension 5, resource
leaks), and a wire-correctness bug: `ListTagsForResource` and the cross-service
`TaggedResources()` (Resource Groups Tagging API) keep reporting tags for an ARN whose
resource no longer exists, which real AWS never does once the resource is gone.

Fixed: each of `DeleteAgreement` (`agreements.go`), `DeleteCertificate`
(`certificates.go`), `DeleteConnector` (`connectors.go`), `DeleteProfile`
(`profiles.go`), `DeleteHostKey` (`host_keys.go`), `DeleteWebApp` (`web_apps.go`),
`DeleteWorkflow` (`workflows.go`) now clears its own `tagsStore[ARN]` entry.
`DeleteServer` (`servers.go`) now clears its own server ARN entry plus, inline in its
existing cascade loops, the ARN entries for every cascaded user/agreement/host key
(access and SSH keys have no ARN/Tags in real AWS -- confirmed already in this file's
Notes section -- so nothing to clear there).

Test: `TestDelete_ClearsTagsStore` (`delete_tags_test.go`, table-driven, one subtest per
resource type) and `TestDeleteServer_ClearsCascadedTags` (same file, covers the cascade
path specifically). Each of the 8 fix lines was individually neutered, confirmed to make
its corresponding (sub)test fail with the stale tag map still present, then restored.

Gates: `go build ./...` clean; `go test -race -count=1 ./services/transfer/...` clean;
`golangci-lint run ./services/transfer/...` 0 issues. No snapshot-shape change (only a
persisted map's contents change, not `backendSnapshot`'s fields), so no
`TestSnapshotVersionGuard` re-run was needed -- confirmed by running
`TestPersistence_FullStateRoundTrip` anyway, which passed unchanged.

## Notes (2026-10-03 pass — gopherstack-uox6 value-semantics audit)

Audited clean: ListProfiles ProfileType ("If not supplied in the request, the command lists all types of profiles") and the other list ops. No change.

## 2026-10-04 (gopherstack-jrfzw multi-region)

transfer is region-isolated: Servers, users, connectors, agreements and workflows live per region; each sibling schedules its own server state timers. Tagging bridge covers every region. Per-region sibling handlers via `pkgs/regionpeers`; snapshots gain an additive `regions` key only when a sibling exists (no version bump; older snapshots restore). `NewHandler` alone stays single-region. Proof: `TestHandler_MultiRegionIsolation`, `TestHandler_MultiRegionPersistence`, `TestRegionIsolation/transfer`. Limitation: the dashboard shows the home region only.

## 2026-10-05 (gopherstack-uox6 pass 7, value semantics)

CreateServer defaults IpAddressType IPV4 (api_op_CreateServer.go:162) and, for FTP/FTPS, ProtocolDetails.PassiveIp AUTO and, for FTPS, TlsSessionResumptionMode ENFORCED (types.go:2236, 2280); UpdateServer merges supplied ProtocolDetails members instead of replacing the struct. SetStatOption DEFAULT is only in the AWS API docs, not modelled. Users, access, connectors, agreements and web apps round-trip clean.

## 2026-10-05 (zeroguard omitted-vs-zero audit)

Tool false positives (cmd/zeroguard): required path/identifier members (Name, *Id, *Arn), Put* operations that replace the whole resource (PutRule, PutPermission, PutResourcePolicy, PutCodeBinding), and PatchOperations-based Update* ops.

## 2026-10-05 (undeclared response members)

SshPublicKey no longer emits KeyType (SDK type has only DateImported/SshPublicKeyBody/SshPublicKeyId).

## 2026-10-10 (realism pass)

- UserName must be 3-100 of `[\w@.-]` and not start with `-`/`.`/`@` per `CreateUserInput.UserName` (`TestUserNameValidation`); ImportSshPublicKey requires an RSA/ECDSA/ED25519 key line (`TestImportSSHPublicKeyFormat`).
- CreateServer with FTP/FTPS requires a VPC endpoint and a non-SERVICE_MANAGED identity provider, enforced at the API boundary (`TestFTPServerRequirements`).
- List* ops reject an invalid NextToken (InvalidNextTokenException) and MaxResults outside 1..1000 (`TestListPagingValidation`).
- TagResource/UntagResource on an ARN with no matching resource is ResourceNotFoundException (`TestTagResourceUnknownARN`); messages no longer repeat the exception name.
- Kept lenient: the SSH key check is structural (type plus base64 body), not a full parse, because in-repo fixtures use truncated keys; FTP rules are not applied to backend-level callers.
