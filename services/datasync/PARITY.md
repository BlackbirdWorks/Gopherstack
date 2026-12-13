---
# PARITY MANIFEST SCHEMA — see services/_PARITY_TEMPLATE.md for the schema doc.
service: datasync
sdk_module: aws-sdk-go-v2/service/datasync@v1.71.1
last_audit_commit: bfdb308be  # terraform-coverage sweep (datasync-and-sesv2): FSx/EFS LocationUri fixes; prior 49cff86c4
last_audit_date: 2026-10-10
overall: A            # systemic field-diff sweep: 20+ genuine wire-shape bugs found & fixed
ops:
  CreateAgent: {wire: ok, errors: ok, state: ok, persist: ok, note: "SecurityGroupArns/SubnetArns/VpcEndpointId are stored (max one each); a VPC endpoint makes EndpointType PRIVATE_LINK. DescribeAgent echoes them in PrivateLinkConfig, minus PrivateLinkEndpoint (a real-AWS-assigned address, not fabricated)."}
  DescribeAgent: {wire: ok, errors: ok, state: ok, persist: ok, note: "PrivateLinkConfig echoed for PRIVATE_LINK agents."}
  UpdateAgent: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteAgent: {wire: ok, errors: ok, state: ok, persist: ok}
  ListAgents: {wire: ok, errors: ok, state: ok, persist: ok, note: "Re-verified this pass (over-wide-response sweep) against AgentListEntry (datasync@v1.61.4): AgentArn/Name/Status match exactly, no leaks. Optional Platform (Platform{Version}) is never emitted -- the Agent model tracks no platform/version data (see items_still_open)."}
  CreateLocationS3: {wire: fixed, errors: fixed, state: ok, persist: ok, note: "added AgentArns (Outposts) input, real member (prior sweep); AgentArns now validated to reference agents that actually exist in this backend instead of accepting any ARN and succeeding -- FIXED this sweep"}
  DescribeLocationS3: {wire: fixed, errors: ok, state: ok, persist: ok, note: "removed invented S3BucketArn/Subdirectory fields (not on real wire), added AgentArns -- FIXED this sweep"}
  UpdateLocationS3: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "FIXED 2026-09-11 (gopherstack-mven required-output sweep): backend unconditionally overwrote the stored S3Config with whatever zero-valued config the handler built for an S3Config-omitting update (real UpdateLocationS3Input.S3Config is optional/leave-unchanged), silently wiping the required BucketAccessRoleArn on every Subdirectory/StorageClass-only update. DescribeLocationS3 then gated the whole S3Config object on BucketAccessRoleArn != \"\", so it vanished from the response entirely. Both fixed."}
  DeleteLocation: {wire: ok, errors: ok, state: ok, persist: ok}
  ListLocations: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "removed invented 'CreationTime' field from each LocationListEntry -- real types.LocationListEntry (datasync@v1.61.4 api_op_ListLocations.go) has exactly two members, LocationArn and LocationUri; harmless to a typed client (unknown JSON keys ignored) but not on the real wire -- FIXED prior sweep (2026-08-28, gopherstack-wrapper-key-sweep). Filters (LocationFilter: Name/Operator/Values, types.go) was declared on the input but never read at all -- every filter silently ignored, returning all locations regardless of the request. Now applies LocationUri/LocationType by Operator (Equals/NotEquals/In/Contains/NotContains/BeginsWith/Less*/Greater*) before pagination; CreationTime is compared as a UTC RFC3339 string since neither the SDK nor its doc comments settle the filter value's wire format -- FIXED this sweep (2026-08-29, wrapper-key-sweep-rds-cloudwatch-sqs-sns). RE-CONFIRMED 2026-08-30 (redshift/personalize/datasync leg of this sweep): re-diffed against ListLocationsInput and LocationFilterName's enum (LocationUri/LocationType/CreationTime) -- filter names, cardinality, and Operator handling all still correct, no regression. Re-verified this pass (over-wide-response sweep): locationListEntryOutput's two members (LocationArn/LocationUri) are exactly LocationListEntry's full member set -- no leaks, no gaps."}
  CreateLocationAzureBlob: {wire: fixed, errors: fixed, state: ok, persist: ok, note: "added required AuthenticationType field + validation; added CmkSecretConfig/CustomSecretConfig (real, previously silently dropped) + mutual-exclusion validation; AgentArns now validated to reference existing agents -- FIXED this sweep"}
  DescribeLocationAzureBlob: {wire: fixed, errors: ok, state: ok, persist: ok, note: "removed invented ContainerUrl field (not on real wire; LocationUri IS the container URL), added AuthenticationType; added CmkSecretConfig/CustomSecretConfig echo -- FIXED this sweep"}
  UpdateLocationAzureBlob: {wire: fixed, errors: fixed, state: ok, persist: ok, note: "added AuthenticationType; added CmkSecretConfig/CustomSecretConfig; AgentArns existence validation -- FIXED this sweep"}
  CreateLocationEfs: {wire: fixed, errors: ok, state: ok, persist: ok, note: "FIXED 2026-09-19 (terraform-coverage sweep, datasync-and-sesv2): LocationUri was \"efs://<fs-id>/<sub>\" -- no dot in the host segment. The real AWS provider's resourceLocationEFSRead splits the host on \".\" expecting an AZ-qualifier prefix (real format \"efs://<az>.<fs-id>.efs.<region>.amazonaws.com/...\") and panics (\"index out of range [1] with length 1\") on anything without one; confirmed via a real aws_datasync_location_efs apply, which crashed the whole provider process (collateral-damaging every other resource creating concurrently in the same apply). Now emits <region>a.<fs-id>.efs.<region>.amazonaws.com, matching this package's established region+\"a\" synthetic-AZ convention (services/efs/mount_targets.go)."}
  DescribeLocationEfs: {wire: fixed, errors: ok, state: ok, persist: ok, note: "removed invented EfsFilesystemArn/Subdirectory fields (not on real wire) -- FIXED this sweep. FIXED 2026-09-11 (gopherstack-mven required-output sweep): Ec2Config.SecurityGroupArns carried omitempty despite being required whenever Ec2Config is present (types/types.go:115); as a []string, the client-side required check (validators.go:1260-1261) only rejects nil, not an empty slice, so a conformant client's empty-but-present SecurityGroupArns was silently dropped."}
  UpdateLocationEfs: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateLocationFsxLustre: {wire: fixed, errors: ok, state: ok, persist: ok, note: "FIXED 2026-09-19 (terraform-coverage sweep, datasync-and-sesv2): LocationUri embedded the full FsxFilesystemArn verbatim (\"fsxl://arn:aws:fsx:...:file-system/fs-xxx/<sub>\") -- a URI host containing raw ARN colons. Same class of bug as CreateLocationEfs (see its note); real format per the confirmed-correct OpenZFS sibling doc example is \"<scheme><region>.<short-id>/<sub>\". Now extracts the short file-system ID and builds fsxl://<region>.<fs-id>/<sub> (shared fsxShortResourceID helper, locations.go)."}
  DescribeLocationFsxLustre: {wire: fixed, errors: ok, state: ok, persist: ok, note: "removed invented FsxFilesystemArn/Subdirectory fields (not on real wire); LocationUri scheme fixed \"lustre://\" -> \"fsxl://\" (bare \"lustre://\" definitively violates AWS's published LocationUri pattern ^(efs|nfs|s3|smb|hdfs|fsx[a-z0-9-]+)://...$ -- confirmed via API doc page; \"fsxl://\" chosen by analogy with confirmed \"fsxz://\" for OpenZFS, not independently confirmed, see gaps) -- FIXED this sweep"}
  UpdateLocationFsxLustre: {wire: fixed, errors: ok, state: ok, persist: ok, note: "LocationUri scheme fix propagates to Update path -- FIXED this sweep"}
  CreateLocationFsxOntap: {wire: fixed, errors: ok, state: ok, persist: ok, note: "now derives FsxFilesystemArn from StorageVirtualMachineArn (real API never accepts FsxFilesystemArn on Create, only returns it on Describe); LocationUri scheme fixed \"ontap://\" (also violates the published pattern) -> protocol-driven \"nfs://\"/\"smb://\" (ONTAP has no distinct fsx-prefixed scheme like Lustre/OpenZFS -- it reuses the underlying NFS/SMB protocol's own scheme, matching how FSx Windows reuses \"smb://\") -- FIXED this sweep. FIXED 2026-09-19 (terraform-coverage sweep, datasync-and-sesv2): LocationUri also embedded the full StorageVirtualMachineArn verbatim (same raw-ARN-in-URI class as CreateLocationEfs/CreateLocationFsxLustre); now <scheme><region>.<svm-id>/<sub>. Confirmed via a real aws_datasync_location_fsx_ontap_file_system apply chained off aws_fsx_ontap_storage_virtual_machine (see services/fsx's paired svmARN fix, PARITY.md StorageVirtualMachine family)."}
  DescribeLocationFsxOntap: {wire: fixed, errors: ok, state: ok, persist: ok, note: "removed invented Subdirectory field, added FsxFilesystemArn (real field, was entirely missing) -- FIXED this sweep"}
  UpdateLocationFsxOntap: {wire: fixed, errors: ok, state: ok, persist: ok, note: "LocationUri scheme now recomputed on protocol change (NFS<->SMB flips nfs://<->smb://) -- FIXED this sweep"}
  CreateLocationFsxOpenZfs: {wire: fixed, errors: ok, state: ok, persist: ok, note: "FIXED 2026-09-19 (terraform-coverage sweep, datasync-and-sesv2): the code's own doc comment already cited the real format (\"fsxz://us-west-2.fs-.../fsx/folderA/folder\"), but the implementation still embedded the full raw FsxFilesystemArn instead of following it -- same class of bug as CreateLocationEfs/CreateLocationFsxLustre. Now actually builds fsxz://<region>.<fs-id>/<sub>."}
  DescribeLocationFsxOpenZfs: {wire: fixed, errors: ok, state: ok, persist: ok, note: "removed invented FsxFilesystemArn/Subdirectory fields (not on real wire) -- FIXED this sweep"}
  UpdateLocationFsxOpenZfs: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateLocationFsxWindows: {wire: fixed, errors: ok, state: ok, persist: ok, note: "added CmkSecretConfig/CustomSecretConfig (real, previously silently dropped) + mutual-exclusion validation -- FIXED this sweep. FIXED 2026-09-19 (terraform-coverage sweep, datasync-and-sesv2): LocationUri also embedded the full FsxFilesystemArn verbatim (same raw-ARN-in-URI class as the other three FSx-backed locations plus EFS); now smb://<region>.<fs-id>/<sub>."}
  DescribeLocationFsxWindows: {wire: fixed, errors: ok, state: ok, persist: ok, note: "removed invented FsxFilesystemArn/Subdirectory fields (not on real wire); added CmkSecretConfig/CustomSecretConfig echo -- FIXED this sweep"}
  UpdateLocationFsxWindows: {wire: fixed, errors: ok, state: ok, persist: ok, note: "added CmkSecretConfig/CustomSecretConfig -- FIXED this sweep"}
  CreateLocationHdfs: {wire: fixed, errors: fixed, state: ok, persist: ok, note: "added CmkSecretConfig/CustomSecretConfig (real, previously silently dropped) + mutual-exclusion validation; AgentArns now validated to reference existing agents -- FIXED this sweep"}
  DescribeLocationHdfs: {wire: fixed, errors: ok, state: ok, persist: ok, note: "removed invented Subdirectory field (not on real wire); added CmkSecretConfig/CustomSecretConfig echo -- FIXED this sweep"}
  UpdateLocationHdfs: {wire: fixed, errors: fixed, state: ok, persist: ok, note: "added CmkSecretConfig/CustomSecretConfig; AgentArns existence validation -- FIXED this sweep"}
  CreateLocationNfs: {wire: ok, errors: fixed, state: ok, persist: ok, note: "OnPremConfig.AgentArns (already correctly nested, not flat -- see corrected gaps note) now validated to reference agents that actually exist in this backend instead of accepting any ARN and succeeding -- FIXED this sweep"}
  DescribeLocationNfs: {wire: fixed, errors: ok, state: ok, persist: ok, note: "removed invented ServerHostname/Subdirectory fields (not on real wire; real output is CreationTime/LocationArn/LocationUri/MountOptions/OnPremConfig only) -- FIXED this sweep. FIXED 2026-09-11 (gopherstack-mven required-output sweep): OnPremConfig was gated on len(AgentArns) > 0 instead of the config's actual presence, so a caller who cleared AgentArns to an empty-but-present list via UpdateLocationNfs (passes real client-side validation, which nil-checks only) saw OnPremConfig vanish from the response entirely instead of being returned with an empty AgentArns."}
  UpdateLocationNfs: {wire: fixed, errors: fixed, state: ok, persist: ok, note: "OnPremConfig.AgentArns existence validation; added missing ServerHostname member, now rebuilds LocationUri (previously silently dropped) -- FIXED this sweep"}
  CreateLocationObjectStorage: {wire: fixed, errors: fixed, state: ok, persist: ok, note: "added CmkSecretConfig/CustomSecretConfig (real, previously silently dropped) + mutual-exclusion validation; AgentArns now validated to reference existing agents -- FIXED this sweep. ServerCertificate is stored, updated and echoed."}
  DescribeLocationObjectStorage: {wire: fixed, errors: ok, state: ok, persist: ok, note: "removed invented ServerHostname/BucketName/Subdirectory fields (not on real wire); added CmkSecretConfig/CustomSecretConfig echo -- FIXED this sweep. ServerCertificate is stored, updated and echoed."}
  UpdateLocationObjectStorage: {wire: fixed, errors: fixed, state: ok, persist: ok, note: "added CmkSecretConfig/CustomSecretConfig; AgentArns existence validation; added missing ServerHostname member, now rebuilds LocationUri (previously silently dropped) -- FIXED this sweep. ServerCertificate is stored, updated and echoed."}
  CreateLocationSmb: {wire: fixed, errors: fixed, state: ok, persist: ok, note: "added AuthenticationType field (defaults NTLM); added DnsIpAddresses/KerberosPrincipal/KerberosKeytab/KerberosKrb5Conf (real, previously silently dropped) and CmkSecretConfig/CustomSecretConfig + mutual-exclusion validation; AuthenticationType now validated against the real NTLM|KERBEROS enum instead of accepting any string; AgentArns now validated to reference existing agents -- FIXED this sweep"}
  DescribeLocationSmb: {wire: fixed, errors: ok, state: ok, persist: ok, note: "removed invented ServerHostname/Subdirectory fields (not on real wire), added AuthenticationType (real field, was entirely missing); added DnsIpAddresses/KerberosPrincipal echo (KerberosKeytab/KerberosKrb5Conf correctly stay write-only, matching the real response) and CmkSecretConfig/CustomSecretConfig echo -- FIXED this sweep"}
  UpdateLocationSmb: {wire: fixed, errors: fixed, state: ok, persist: ok, note: "added AuthenticationType; added DnsIpAddresses/KerberosPrincipal/KerberosKeytab/KerberosKrb5Conf and CmkSecretConfig/CustomSecretConfig; AuthenticationType enum validation; AgentArns existence validation; added missing ServerHostname member, now rebuilds LocationUri (previously silently dropped) -- FIXED this sweep"}
  CreateTask: {wire: fixed, errors: ok, state: ok, persist: ok, note: "added Options/Schedule/Excludes/Includes/ManifestConfig/TaskReportConfig/TaskMode -- all real CreateTaskInput members that were previously silently dropped on the floor -- FIXED this sweep"}
  DescribeTask: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "ScheduleDetails (USER-disabled via UpdateTask, StatusUpdateTime) emitted -- TestDescribeTask_ScheduleDetails; added same fields to output, echoed verbatim; Status still tracks RUNNING/AVAILABLE execution lifecycle (prior sweep). Re-verified this sweep: ErrorCode/ErrorDetail/Source+DestinationNetworkInterfaceArns omission is still correct -- the backend holds no execution-failure text anywhere (CancelTaskExecution only sets a coarse ERROR status enum, never a message) and no ENI state at all, so populating them would mean fabricating content, not surfacing state the backend already has"}
  UpdateTask: {wire: fixed, errors: ok, state: ok, persist: ok, note: "added same fields with AWS's \"only supplied fields change\" semantics (nil = untouched, non-nil = replace, matching the documented \"specify empty to remove\" behavior for ManifestConfig/TaskReportConfig) -- FIXED this sweep"}
  DeleteTask: {wire: ok, errors: ok, state: ok, persist: ok}
  ListTasks: {wire: ok, errors: ok, state: fixed, persist: ok, note: "Filters (TaskFilter: Name/Operator/Values, types.go) was declared on the input but never read -- every filter silently ignored. Now applies LocationId (matches either SourceLocationArn or DestinationLocationArn) and CreationTime (UTC RFC3339 string comparison, format not settled by the SDK) by Operator before pagination -- FIXED this sweep (2026-08-29, wrapper-key-sweep-rds-cloudwatch-sqs-sns). RE-CONFIRMED 2026-08-30: re-diffed against ListTasksInput and TaskFilterName's enum (LocationId/CreationTime) -- still correct, no regression. Re-verified this pass (over-wide-response sweep): taskListEntryOutput's four members (TaskArn/Name/Status/TaskMode) are exactly TaskListEntry's full member set -- no leaks, no gaps."}
  StartTaskExecution: {wire: ok, errors: ok, state: ok, persist: ok}
  CancelTaskExecution: {wire: ok, errors: fixed, state: fixed, persist: ok, note: "now rejects cancelling an execution already in a terminal state (SUCCESS/ERROR) with InvalidRequestException instead of silently overwriting it to ERROR, matching the identical guard UpdateTaskExecution already had -- FIXED this sweep (gopherstack-g8k9)"}
  DescribeTaskExecution: {wire: ok, errors: ok, state: ok, persist: ok}
  ListTaskExecutions: {wire: ok, errors: ok, state: ok, persist: ok, note: "Re-verified this pass (over-wide-response sweep): taskExecutionListEntryOutput's three members (TaskExecutionArn/Status/TaskMode) are exactly TaskExecutionListEntry's full member set -- no leaks, no gaps."}
  UpdateTaskExecution: {wire: ok, errors: ok, state: ok, persist: ok}
  TagResource: {wire: ok, errors: ok, state: fixed, persist: ok, note: "storedLocation.Tags/storedTask.Tags now kept in sync (previously only storedAgent.Tags was, leaving a dead-code asymmetry) -- FIXED this sweep"}
  UntagResource: {wire: ok, errors: ok, state: fixed, persist: ok, note: "same Tags-sync fix as TagResource -- FIXED this sweep"}
  ListTagsForResource: {wire: ok, errors: ok, state: ok, persist: ok, note: "Re-verified this pass (over-wide-response sweep): tagInput's two members (Key/Value) are exactly TagListEntry's full member set -- no leaks, no gaps."}
families:
  Agent: {status: ok, note: "CRUD + list verified against real SDK; AgentStatus/EndpointType wire-accurate"}
  Location: {status: fixed, note: "systemic field-diff sweep across all 11 location types found the prior audit's \"partial: extra Subdirectory field\" note was only the tip of the iceberg: 7 of 11 DescribeLocation*Output types also had OTHER invented fields not on the real wire (S3BucketArn, EfsFilesystemArn, FsxFilesystemArn x3, BucketName, ServerHostname x3, ContainerUrl), 3 types were missing real fields entirely (AgentArns on S3, AuthenticationType on AzureBlob+Smb, FsxFilesystemArn on Ontap), and 2 LocationUri schemes (Lustre \"lustre://\", ONTAP \"ontap://\") definitively violated AWS's own published LocationUri regex. All fixed this sweep; ObjectStorage/AzureBlob scheme prefixes remain unconfirmed (see gaps). This sweep additionally found CmkSecretConfig/CustomSecretConfig -- real, settable CreateLocation*/UpdateLocation* members for AzureBlob/FsxWindows/Hdfs/ObjectStorage/Smb -- were unmodeled entirely (accepted then silently dropped, no error); now stored and echoed on Describe with mutual-exclusion validation. SMB DnsIpAddresses/KerberosPrincipal/KerberosKeytab/KerberosKrb5Conf were the same class of gap for the KERBEROS auth flow; now modeled (Keytab/Krb5Conf correctly stay write-only, matching the real Describe response)"}
  Task: {status: fixed, note: "CreateTask/UpdateTask/DescribeTask previously modeled only 4 of 11 real CreateTaskInput members (SourceLocationArn/DestinationLocationArn/Name/CloudWatchLogGroupArn) -- Options, Schedule, Excludes, Includes, ManifestConfig, TaskReportConfig, and TaskMode were silently accepted-and-dropped on Create and never appeared on Describe. Now modeled as pass-through fields (opaque map[string]any for Options/ManifestConfig/TaskReportConfig, typed FilterRule/TaskSchedule for Excludes/Includes/Schedule) with AWS's documented Update semantics"}
  TaskExecution: {status: fixed, note: "single-in-flight-execution guard, Task.Status RUNNING/AVAILABLE lifecycle, CancelTaskExecution enum handling, ListTaskExecutions all-tasks listing unchanged (fixed in the prior 2026-07-12 sweep); this sweep (gopherstack-g8k9) closed the terminal-state re-cancel gap -- CancelTaskExecution now rejects an already-SUCCESS/ERROR execution instead of silently overwriting it, matching UpdateTaskExecution's existing identical guard"}
  Tags: {status: fixed, note: "TagResource/UntagResource now sync storedLocation.Tags and storedTask.Tags in addition to storedAgent.Tags and the canonical b.tags map, closing the dead-code asymmetry flagged (but not fixed) in the prior sweep"}
gaps: []
items_still_open: []
structural_gaps:
  - "AgentListEntry.Platform (agent software Version) is never emitted: it describes the real agent appliance, and CreateAgent has no input to source it from."
  - "ManagedSecretConfig stays absent from DescribeLocation*: AWS auto-provisions a service-owned Secrets Manager secret for plaintext credentials, so there is no SecretArn to honestly report."
  - "DescribeTask ErrorCode/ErrorDetail (UNAVAILABLE tasks) and Source/DestinationNetworkInterfaceArns are never emitted: they come from real agent connectivity failures and ENIs provisioned during real transfers."
deferred:
  - "StorageSystem / DiscoveryJob / TaskReport-as-standalone-ops: not present in aws-sdk-go-v2/service/datasync v1.59.2 at all (re-verified this sweep: full api_op_*.go listing has no such ops -- grepped for storagesystem/discoveryjob/taskreport case-insensitively across services/datasync/*.go, zero matches). TaskReportConfig itself IS a real member of CreateTaskInput/UpdateTaskInput/DescribeTaskOutput and is now modeled (see Task family fix) -- it's a configuration blob on the task, not a standalone set of ops. The family mentioned in the audit brief (dedicated StorageSystem/DiscoveryJob CRUD + Start/Stop/DescribeDiscoveryJob ops) does not exist in the pinned SDK."
leaks: {status: clean, note: "no goroutines/timers/janitors in this service; all ops synchronous under the single lockmetrics.RWMutex; Snapshot/Restore round-trip covers every store.Table plus the raw tags map (persistence_test.go, extended this sweep to also cover Task Options/Schedule/Excludes)"}
---

## Notes

### 2026-10-10 realism pass
Probed with the AWS CLI. Fixed: resource ids are now `loc-`/`task-`/`agent-`/`exec-` plus 17 hex (execution ARN `task/task-x/execution/exec-y`); bare not-found errors name the ARN and no longer echo the code as the message; `S3BucketArn`, task `Name` (`[a-zA-Z0-9\s+=._:@/-]+`), `Schedule.ScheduleExpression` (`cron(...)`/`rate(...)`) and task `Options` enums are validated on create/update/start/update-execution; bad `NextToken` rejected on every list; DescribeTaskExecution reports LAUNCHING, PREPARING, TRANSFERRING, VERIFYING, SUCCESS one phase per call, with the parent task RUNNING until SUCCESS. Tests: `validation_test.go`, `TestDataSync_TaskExecutionPhases`.
Kept lenient: `ActivationKey` format (`XXXXX-XXXXX-XXXXX-XXXXX-XXXXX`) is not enforced because `test/terraform/fixtures/datasync-and-sesv2.tf` and integration tests use arbitrary keys.

### 2026-09-19 (terraform-coverage sweep, datasync-and-sesv2)

CreateLocationEfs/FsxLustre/FsxOpenZfs/FsxOntap/FsxWindows all embedded the full
raw ARN (colons included) in LocationUri instead of a short region-qualified ID.
This crashed the real AWS provider outright (a client-side panic in
resourceLocationEFSRead, or a garbled "S3 on Outposts ARN" parse error for the
FSx family) -- found via real terraform applies, not unit tests. All five fixed.

### 2026-09-19 over-wide-response sweep

cmd/overwidecandidates flagged all 5 List ops. All 5 already used a narrow
*ListEntry-shaped output struct matching the real Summary member set exactly
(verified via structfielddiff against datasync@v1.61.4) -- no leaks. One
unsourced gap found: AgentListEntry.Platform is never emitted (see
items_still_open). See list_summary_shapes_test.go.

- **Protocol**: awsjson1.1, single POST endpoint, `X-Amz-Target: FmrsService.<Op>` --
  confirmed byte-for-byte against `aws-sdk-go-v2/service/datasync@v1.59.2/serializers.go`
  (every operation's `SetHeader("X-Amz-Target").String("FmrsService.<Op>")`). gopherstack's
  `datasyncTargetPrefix = "FmrsService."` in handler.go matches exactly.
- **Timestamps**: epoch-seconds JSON numbers (`smithytime.ParseEpochSeconds` in the real
  deserializer), matching gopherstack's `CreationTime.Unix()` / `StartTime.Unix()` on the
  wire. No `awstime.Epoch` usage needed since the handler already emits raw epoch ints.
- **Default internal error type fixed this sweep**: `handler.go`'s fallback 500 response
  emitted `__type: "InternalServiceError"`, a string that does not exist in the real
  DataSync API surface. The real, documented value (present on literally every operation's
  error list) is `InternalException`. Fixed to `internalExceptionType = "InternalException"`.
  Low real-world impact (this path only fires on genuine internal bugs, not normal error
  flows -- ResourceNotFoundException/InvalidRequestException were already correct), but a
  genuine wire-shape bug per the audit brief's error-code-exactness requirement.
- **Systemic "extra field on Describe" bug class found and fixed this sweep**: the prior
  2026-07-12 audit found and flagged (but left unfixed pending a "next audit") that every
  DescribeLocation*Output except AzureBlob had an invented `Subdirectory` field not on the
  real wire. This sweep's full field-diff against the vendored SDK found that bug class was
  far more widespread than just `Subdirectory`: S3 (`S3BucketArn`), EFS
  (`EfsFilesystemArn`), FSx Lustre/OpenZFS/Windows (`FsxFilesystemArn` x3), ObjectStorage
  (`ServerHostname`, `BucketName`), and NFS/SMB (`ServerHostname` x2) all had additional
  invented fields that don't exist on the corresponding real `DescribeLocation*Output`
  struct -- the underlying storage-system identifier is *always* folded into `LocationUri`
  only, never echoed as a separate top-level field, across every location type. All were
  stripped this sweep; see the `ops` block for the per-operation list.
- **LocationUri scheme validation via AWS's own published pattern**: every
  `DescribeLocation*Output.LocationUri` doc page publishes the identical constraint pattern
  `^(efs|nfs|s3|smb|hdfs|fsx[a-z0-9-]+)://[a-zA-Z0-9.:/\-]+$`. This directly disproves two
  scheme prefixes gopherstack was emitting: FSx Lustre's `"lustre://"` and FSx ONTAP's
  `"ontap://"` -- neither matches any alternative in the pattern (not a literal `hdfs`-style
  match, and doesn't start with `fsx`). Fixed to `"fsxl://"` (Lustre, by analogy with the
  already-confirmed `"fsxz://"` for OpenZFS) and a protocol-driven `"nfs://"`/`"smb://"`
  (ONTAP, since it has a real NFS-or-SMB protocol choice to key off of, matching how FSx
  Windows already correctly reuses `"smb://"` rather than a distinct `fsx`-prefixed scheme).
  ObjectStorage's `"object-storage://"` and AzureBlob's `"azure-blob://"` *also* technically
  violate the same pattern, but were left unchanged -- see gaps for why.
- **AzureBlob AuthenticationType**: the prior sweep's gaps note flagged this as "larger than
  a validation-only fix, deferred." Implemented this sweep: `AuthenticationType` (required
  on Create per the real SDK's `"This member is required"` annotation, `SAS`/`NONE` enum) is
  now accepted, validated, persisted (`storedAzureBlobConfig.AuthenticationType`), and
  returned on Describe -- plumbed through `CreateLocationAzureBlob`/`UpdateLocationAzureBlob`
  backend signatures per the prior sweep's own assessment of what the fix required.
- **Smb AuthenticationType**: added as a new field (real SDK: `SmbAuthenticationType`,
  `NTLM`/`KERBEROS`, defaults to `NTLM` when omitted per the real API doc's "DataSync
  supports NTLM (default) and KERBEROS authentication"). Only the NTLM flow is functionally
  implemented end-to-end (User/Password); see gaps for the Kerberos-specific fields that
  remain unmodeled.
- **CreateTask/UpdateTask/DescribeTask real member coverage**: the prior sweep's ops table
  marked all three `ok`/`fixed` on a wire basis, but that was never actually field-diffed
  against the real `CreateTaskInput`/`UpdateTaskInput`/`DescribeTaskOutput` structs -- doing
  so this sweep found 7 of 11 real `CreateTaskInput` members were completely unmodeled
  (`Options`, `Schedule`, `Excludes`, `Includes`, `ManifestConfig`, `TaskReportConfig`,
  `TaskMode`): a client sending any of them got no error, but the value was silently
  discarded and never appeared on `DescribeTask`. This is the largest fix in this sweep.
  Implementation approach: `Options`/`ManifestConfig`/`TaskReportConfig` are stored and
  echoed as opaque `map[string]any` (these AWS shapes are deep --  e.g. `TaskReportConfig`
  nests `Destination.S3`/`Overrides` -- and advisory/config-only rather than FK-validated by
  DataSync itself, so round-tripping the client's exact JSON verbatim is both simpler and
  more wire-accurate than hand-modeling every nested field and risking a name mismatch);
  `Excludes`/`Includes`/`Schedule` are typed (`FilterRule{FilterType,Value}`,
  `TaskSchedule{ScheduleExpression,Status}`) since those shapes are small and stable.
  `UpdateTask` follows the real API's documented "only supplied fields change" semantics,
  which Go's JSON decoding gives for free: a `nil` map/slice/pointer means the JSON key was
  absent (leave unchanged), a non-nil (possibly empty) value means it was explicitly
  supplied (replace) -- this also correctly implements the documented "specify this
  parameter as empty to remove" behavior for `ManifestConfig`/`TaskReportConfig` without
  needing extra pointer-wrapping.
  `TaskMode` defaults to `BASIC` on Create (the real API's documented default) and, per the
  real `UpdateTaskInput` (confirmed: no `TaskMode` member), cannot be changed via Update --
  gopherstack's `UpdateTask` wire input has no `TaskMode` field either.
- **Tags dead-code asymmetry fixed**: the prior sweep flagged (but didn't fix)
  `storedLocation.Tags`/`storedTask.Tags` not being kept in sync by `TagResource`/
  `UntagResource` (only `storedAgent.Tags` was). Fixed for consistency; still harmless in
  practice since `ListTagsForResource` sources from the canonical `b.tags` map for every
  resource type, not from the per-resource `.Tags` field.
- **TaskExecutionStatus enum**: real AWS values are exactly `QUEUED, CANCELLING, LAUNCHING,
  PREPARING, TRANSFERRING, VERIFYING, SUCCESS, ERROR` -- there is **no `CANCELLED` value**
  (fixed in the prior 2026-07-12 sweep, unchanged this sweep).
- **CurrentTaskExecutionArn semantics**: "the ARN of **the most recent** task execution", not
  "the currently running" one (fixed in the prior sweep, unchanged this sweep).
- **Task.Status lifecycle**: `RUNNING` while executing, `AVAILABLE` when idle (fixed in the
  prior sweep, unchanged this sweep).
- **One execution per task**: `StartTaskExecution` rejects starting a second execution while
  one is non-terminal (fixed in the prior sweep, unchanged this sweep).
- **ListTaskExecutions without TaskArn**: lists across every task, since `TaskArn` is an
  optional filter (fixed in the prior sweep, unchanged this sweep).
- **DescribeLocationAzureBlob secret leak**: `SasConfiguration` never echoed back (fixed in
  the prior sweep, unchanged this sweep -- and now additionally has `ContainerUrl` removed
  and `AuthenticationType` added, see above).
- **Required-field validation**: cross-checked in the prior sweep for all 11
  `CreateLocation*Input` types (unchanged this sweep).
- **CmkSecretConfig/CustomSecretConfig now modeled** (AzureBlob, FsxWindows, Hdfs,
  ObjectStorage, Smb): confirmed via the botocore datasync 2018-11-09 model that both are
  real, settable members of every one of these five `CreateLocation*Request`/
  `UpdateLocation*Request` shapes (plus `DescribeLocation*Response`) -- previously entirely
  absent from gopherstack's input structs, so a client supplying either got no error and the
  value vanished (classic accepted-then-silently-dropped). Now parsed, stored
  (`storedCmkSecretConfig`/`storedCustomSecretConfig`, `omitempty`, additive -- no snapshot
  version bump needed), and echoed on Describe, plus request-level mutual-exclusion
  validation ("Do not provide both ... parameters for the same request", repeated verbatim
  on every one of these shapes in the model). `ManagedSecretConfig` deliberately still
  absent -- see gaps.
- **SMB KERBEROS fields now modeled**: `DnsIpAddresses`, `KerberosPrincipal`,
  `KerberosKeytab`, `KerberosKrb5Conf` are real members of
  `CreateLocationSmbRequest`/`UpdateLocationSmbRequest` (confirmed in the botocore model)
  that were completely absent from gopherstack's SMB input structs even though
  `AuthenticationType: "KERBEROS"` was already accepted -- the auth mode was selectable but
  none of its supporting fields existed. `DnsIpAddresses`/`KerberosPrincipal` now round-trip
  through Describe; `KerberosKeytab`/`KerberosKrb5Conf` are stored but correctly stay
  write-only (the real `DescribeLocationSmbResponse` has neither).
- **AgentArns existence validation added** (CreateLocationS3/AzureBlob/Hdfs/ObjectStorage/Smb/Nfs
  and their Update counterparts): none of these operations checked that a supplied
  `AgentArns` entry referred to an agent this backend actually knows about -- any string
  succeeded and was stored/echoed verbatim, the same "operation accepting an ARN for a
  resource that doesn't exist and reports success" bug class as `CreateTask`'s
  source/destination location check (already enforced before this sweep, and the model this
  fix follows). Now rejected with `InvalidRequestException` before any state mutation via a
  shared `validateAgentArns` helper, called immediately after acquiring the lock and before
  building/writing the stored location -- keeps state-mutated-before-validation out of these
  paths too. FSx Windows/ONTAP/OpenZFS/Lustre and EFS were not touched: none of their real
  `CreateLocation*Request`/`UpdateLocation*Request` shapes have an `AgentArns` member (they
  connect over VPC security groups instead), so there was nothing to validate. NFS was fixed
  in the same pass, correcting a prior sweep's gaps note that mischaracterized this as a
  wire-shape problem ("NFS carries a flat AgentArns the real request nests under
  OnPremConfig"): `createLocationNfsInput`/`updateLocationNfsInput` in
  `handler_locations_nfs.go` already correctly required `OnPremConfig.AgentArns` (confirmed
  against `aws-sdk-go-v2/service/datasync@v1.61.4` `types.OnPremConfig`, an `AgentArns
  []string` member required on both `CreateLocationNfsInput.OnPremConfig` and, when present,
  `UpdateLocationNfsInput.OnPremConfig`); the only real gap was that `CreateLocationNfs`/
  `UpdateLocationNfs` never called `validateAgentArns` on the (correctly nested) value, the
  same missing call the other five had. Covered by table-driven tests in
  `handler_locations_agentarns_test.go`
  (`TestDataSync_AgentArns_RejectsPhantomAgent`/`_UpdateRejectsPhantomAgent`/
  `_AcceptsRealAgent`, now six cases including `nfs`, whose Describe response extracts
  `AgentArns` from `OnPremConfig` instead of the top level); verified by neutering
  `validateAgentArns` to `return nil` unconditionally and confirming the reject-path tests
  fail for all six location types (the accept-path positive control keeps the suite from
  passing on a validator that rejects everything, or one whose call sites have been silently
  unwired).
- **SmbAuthenticationType enum validation added**: `AuthenticationType` on
  `CreateLocationSmb`/`UpdateLocationSmb` previously accepted and echoed any string.
  `SmbAuthenticationType`'s real enum is exactly `["NTLM", "KERBEROS"]` (botocore model);
  any other value (including empty, which now explicitly defaults to `NTLM`) is now rejected
  with `InvalidRequestException` instead of silently succeeding -- a more-permissive-than-AWS
  bug class.

## 2026-08-30 wire-key-read sweep, continued (remaining Describe/List operations)

Completed the wire-key-read sweep across all 19 Describe/List operations (derived from
`handler.go`'s dispatch-table registrations). The prior pass on this branch fixed ListLocations and
ListTasks (dropped Filters, both re-confirmed still correct earlier this same pass, see the
`ListLocations`/`ListTasks` rows above). This pass audited the remaining 17 and found no bugs.

All 12 `DescribeLocation*` ops, `DescribeAgent`, `DescribeTask`, and `DescribeTaskExecution` have
exactly one real Input field each (a single scoping ARN); every handler struct tags it under the
correct PascalCase wire key (confirmed against `awsAwsjson11_serializeOpDocumentDescribeAgentInput`
for a sample -- datasync's JSON1.1 wire keys are PascalCase, unlike personalize's camelCase) and
reads it before calling the backend. `ListAgents` has no filter field in the real API (MaxResults/
NextToken only) -- confirmed correctly unscoped. `ListTagsForResource` reads ResourceArn correctly,
backend paginates over sorted tag keys. `ListTaskExecutions` reads its real `TaskArn` scoping field
(`listTaskExecutionsInput.TaskArn`, `json:"TaskArn"`) and the backend filters by it via
`executionsByTask` before pagination -- confirmed correct, not previously covered by name in this
file. No dropped filter, no wrong key, no wrong cardinality found across any of these 17.

Gates: `go build ./services/datasync/...` (no changes made, nothing to build-verify beyond
confirming the tree is unchanged). Work left uncommitted per this pass's instructions.

### 2026-09-12 — typed-client coverage sweep (gopherstack-n3zi)

Added `realclient_location_agent_and_task_test.go` (its own `newRealClient`
wraps `newTestDataSyncClient` from `wire_field_fixes_test.go`): one
table-driven `t.Parallel()` test, 9 cases
(all also parallel) driving every one of this service's 30
typed-client-uncovered ops (per `cmd/clientcoverage`) — every location
family's Create/Describe/Update trio (AzureBlob, FsxLustre, FsxOntap,
FsxOpenZfs, FsxWindows, Hdfs, Smb), ObjectStorage/Efs updates, location
delete + untag, agent/task updates, and task-execution update/cancel. Typed
coverage: 23/53 -> 53/53 (30 -> 0 uncovered).

All 30 ops passed against the existing handler/backend on the first
correctly-shaped request — no wire-shape bug found. Two test-authoring
corrections along the way, not bugs (both confirmed by reading the real
SDK's output structs field-by-field): `DescribeLocationFsxLustreOutput` and
`DescribeLocationObjectStorageOutput` have no `FsxFilesystemArn`/
`ServerHostname` fields respectively — those values are only recoverable
from the response's `LocationUri`, matching what gopherstack's handlers
already correctly emit (`handler_locations_objectstorage.go`'s
`describeLocationObjectStorageOutput` has no `ServerHostname` key, matching
the real absence, not a bug).

Gates: `go build ./...`, `go vet`, `go test -race -count=1`
(services/datasync + pkgs/persistence), `golangci-lint run
--new-from-rev=HEAD` (0 issues). `cmd/paritylint` stays at 0
missing-items-still-open FAIL. No persisted-struct fields changed; no
version bump.

## 2026-10-03 (gopherstack-uox6, value-semantics sweep)

FIXED: ListTasks `LocationId` with NotEquals/NotContains matched a task when EITHER location differed (source != x OR destination != x), so excluding a location still returned its own tasks; negative operators now require both locations to pass. Proven by `list_tasks_negated_filter_test.go`.
Recorded: the SDK docs give no semantics for `LocationId` against a task's two locations or for CreationTime string comparison (`types.TaskFilter`); either-side matching and RFC3339 ordering are kept.

## 2026-10-04 (gopherstack-jrfzw multi-region)

datasync is region-isolated: agents, locations, tasks and executions live per region. The tagging bridge and CloudFormation (`forRegion`) follow the region. Per-region sibling handlers via `pkgs/regionpeers`; snapshots gain an additive `regions` key only when a sibling exists (no version bump; older snapshots restore). `NewHandler` alone stays single-region. Proof: `TestHandler_MultiRegionIsolation`, `TestHandler_MultiRegionPersistence`, `TestRegionIsolation/datasync`. Limitation: the dashboard shows the home region only.

## 2026-10-05 (gopherstack-uox6 pass 6, value semantics)

CreateTask/UpdateTask store the Options defaults documented on types.Options (Atime BEST_EFFORT, TransferMode CHANGED, VerifyMode POINT_IN_TIME_CONSISTENT for BASIC and ONLY_FILES_TRANSFERRED otherwise, and so on); UpdateTask overlays supplied options and no longer clears CloudWatchLogGroupArn when omitted; UpdateAgent keeps the name when omitted; NFS/SMB locations default MountOptions.Version to AUTOMATIC. Not modelled: Options.LogLevel and BytesPerSecond have no documented default.

## 2026-10-05 (input enum validation)

15 request members typed as SDK enums are now checked against `Values()` and an unknown value is InvalidRequestException: AuthenticationType, AccessTier and BlobType on Azure Blob locations, HDFS AuthenticationType, EFS InTransitEncryption, object-storage ServerProtocol, S3StorageClass and CreateTask TaskMode (Create and Update where the op takes them). Proof: `TestSDK_EnumInputValidation`.

## Primary-source checks (2026-11-13)
- datasync: LocationUri pattern ^(efs|nfs|s3|smb|hdfs|fsx[a-z0-9-]+)://... and TYPE://GLOBAL_ID/SUBDIR format confirmed on API_DescribeLocationFsxLustre.html and API_LocationListEntry.html.

## Emulator choices where the vendor is silent

- LocationUri schemes "object-storage://" and "azure-blob://" violate the published LocationUri pattern (^(efs|nfs|s3|smb|hdfs|fsx[a-z0-9-]+)://...$ in API_DescribeLocationObjectStorage.html), and no AWS doc or SDK text names the scheme real AWS returns for these two types (re-checked 2026-10-07); not changed to a guessed scheme.
- LocationUri scheme "fsxl://" for FSx Lustre matches the published pattern fsx[a-z0-9-]+ but no page gives the exact scheme (API_DescribeLocationFsxLustre.html, API_LocationListEntry.html, API_DescribeLocationFsxOntap.html and the CloudFormation LocationFSxLustre page checked); the emulator keeps the pattern-compliant choice.
