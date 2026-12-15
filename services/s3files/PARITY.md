---
service: s3files
sdk_module: aws-sdk-go-v2/service/s3files@v1.12.0
last_audit_commit: d52fe4ac6
last_audit_date: 2026-10-18
overall: B            # all 21 SDK operations are real and driven through the SDK client behind the production router; B until the open items close.
ops:
  CreateAccessPoint: {wire: ok, errors: ok, state: ok, persist: ok, note: "idempotent on ClientToken; uid/gid, path and octal permissions validated; Name taken from the Name tag"}
  CreateFileSystem: {wire: ok, errors: ok, state: ok, persist: ok, note: "Bucket must be an arn:aws:s3:::name ARN naming a bucket that exists in the S3 emulator (when wired); RoleArn must be an IAM role ARN naming an existing role and KmsKeyId an existing enabled KMS key (when wired); ClientToken replays, a changed parameter set is ConflictException"}
  CreateMountSession: {wire: ok, errors: ok, state: ok, persist: n/a, note: "one endpoint per available mount target (with an IPv4 or IPv6 address) of an available file system, port 2049, a fresh random mount token per endpoint, preferred AZ endpoints first; ConflictException when the file system is not available (SDK silent, mirrors EFS); tokens are not stored and nothing validates them because there is no NFS data plane; EXTERNAL_NETWORK is ValidationException (the SDK says it is unsupported)"}
  CreateMountTarget: {wire: ok, errors: ok, state: ok, persist: ok, note: "file system must be available; subnet resolved against EC2 when wired (VPC, AZ id, CIDR); when wired a real EC2 network interface is created (described as the mount target's, IPv4 from EC2) and deleted with the mount target; omitted SecurityGroups use the VPC default group, supplied ones must exist (ResourceNotFoundException) and be in the subnet VPC (ValidationException); one mount target per file system and subnet"}
  DeleteAccessPoint: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteFileSystem: {wire: ok, errors: ok, state: ok, persist: ok, note: "ConflictException while mount targets or access points remain, unless ForceDelete deletes them and their network interfaces first"}
  DeleteFileSystemPolicy: {wire: ok, errors: ok, state: ok, persist: ok, note: "ResourceNotFoundException when no policy is set"}
  DeleteMountTarget: {wire: ok, errors: ok, state: ok, persist: ok}
  GetAccessPoint: {wire: ok, errors: ok, state: ok, persist: ok}
  GetFileSystem: {wire: ok, errors: ok, state: ok, persist: ok, note: "accepts a file system ID or ARN"}
  GetFileSystemPolicy: {wire: ok, errors: ok, state: ok, persist: ok, note: "ResourceNotFoundException when no policy is set"}
  GetMountTarget: {wire: ok, errors: ok, state: ok, persist: ok}
  GetSynchronizationConfiguration: {wire: ok, errors: ok, state: ok, persist: ok, note: "ResourceNotFoundException until a configuration is put"}
  ListAccessPoints: {wire: ok, errors: ok, state: ok, persist: ok, note: "page.Page tokens, MaxResults"}
  ListFileSystems: {wire: ok, errors: ok, state: ok, persist: ok, note: "filters by bucket ARN, page.Page tokens, MaxResults"}
  ListMountTargets: {wire: ok, errors: ok, state: ok, persist: ok, note: "filters by file system and/or access point (ID or ARN)"}
  ListTagsForResource: {wire: ok, errors: ok, state: ok, persist: ok, note: "file systems and access points; capitalised MaxResults/NextToken query keys per the SDK"}
  PutFileSystemPolicy: {wire: ok, errors: ok, state: ok, persist: ok, note: "policy must be a JSON object with a Statement, at most 20 KiB"}
  PutSynchronizationConfiguration: {wire: ok, errors: ok, state: ok, persist: ok, note: "LatestVersionNumber is optimistic concurrency: omitted on first put, then must equal the current version"}
  TagResource: {wire: ok, errors: ok, state: ok, persist: ok, note: "at most 50 tags, aws: prefix reserved"}
  UntagResource: {wire: ok, errors: ok, state: ok, persist: ok, note: "absent keys ignored"}
  UpdateMountTarget: {wire: ok, errors: ok, state: ok, persist: ok, note: "replaces security groups, 1 to 5 sg- IDs, also on the EC2 network interface"}
gaps: []
items_still_open: []
structural_gaps:
  - "No NFS/file data plane: files are not served from or exported to the S3 bucket, and no import or expiration rule is ever evaluated."
deferred: []
leaks: {status: clean, note: "lifecycle transitions are lazy deadlines read under the backend lock; no goroutines or timers."}
---

## Notes

Protocol: **restjson1**, unversioned paths (`/file-systems`, `/access-points`, `/mount-targets`, `/resource-tags/{id}`), SigV4 signing name `s3files`. The paths carry no service prefix, so the route matcher requires the `s3files` signing name or an `s3files.` endpoint host; unsigned requests to these paths fall through to S3.

Timestamps are epoch-seconds numbers. IDs are `fs-`, `fsap-`, `fsmt-` plus 17 hex characters; any input that takes an ID also takes the ARN (URL-escaped in the path).

Cross-service: bucket existence is checked against the S3 emulator and mount-target subnets, security groups and network interfaces against EC2, role ARNs against IAM and KMS keys against KMS (`internal/app/s3files_wiring.go`); unwired backends accept any of them.

### 2026-11-13

- Verified against API_S3Files_CreateFileSystem.html / CreateAccessPoint.html: statuses 400/404/409/500/402/429 and ConflictException resourceId/resourceType; ARNs are file-system/<fs-id> and file-system/<fs-id>/access-point/<fsap-id> (access point ARN previously lacked the file-system segment).
- Quotas from s3-files-quotas.html now enforced with ServiceQuotaExceededException (402): 1,000 file systems per account and region, 25,000 access points per file system, one mount target per Availability Zone and one VPC per file system; the file system policy limit is 20,000 characters (was 20,480 bytes).

## Emulator choices where the vendor is silent

- CreateFileSystem: AcceptBucketWarning is accepted but no bucket warnings exist; the error code for a missing role or key (ValidationException) is inferred, the SDK does not pin it.
- GetSynchronizationConfiguration returns ResourceNotFoundException until a configuration is put; the real service may seed a default configuration at creation, which the SDK docs do not state.
- ThrottlingException and InternalServerException are never returned: s3-files-quotas.html lists no request-rate limits and nothing triggers a server fault.
- CreateMountTarget never allocates IPv6: the EC2 emulator models no requester-managed flag on the mount target network interface.
- The creating/deleting dwell is zero by default and not a CLI lifecycle setting; tests drive it with SetLifecycleDelay.
