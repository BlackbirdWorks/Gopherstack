---
service: azurequeue
sdk_module: azure-sdk-for-go/sdk/storage/azqueue@v1.0.1
last_audit_commit: 707a48c80
last_audit_date: 2026-12-18
overall: A
# Per-op or per-op-family status. Values: ok | partial | gap | deferred.
# wire=response/request shape vs SDK; errors=code+HTTP status; state=real mutate/read; persist=in backendSnapshot.
ops:
  ListQueues: {wire: ok, errors: ok, state: ok, persist: ok, note: "GET /<account>?comp=list with prefix, marker, maxresults (1-5000, else 400 OutOfRangeQueryParameterValue) and include=metadata. Paging goes through pkgs/page; NextMarker is an opaque cursor and Prefix/Marker/MaxResults are echoed in the response."}
  CreateQueue: {wire: ok, errors: ok, state: ok, persist: ok, note: "PUT /<account>/<queue> with optional x-ms-meta-*. Name validated server-side: 3-63 chars else 400 OutOfRangeInput; lowercase letters/digits/hyphens, alnum start/end, no consecutive hyphens else 400 InvalidResourceName. Existing queue with equal metadata -> 204, different metadata -> 409 QueueAlreadyExists."}
  SetQueueMetadata: {wire: ok, errors: ok, state: ok, persist: ok, note: "PUT /<account>/<queue>?comp=metadata replaces x-ms-meta-* (400 InvalidMetadata for non-identifier names); 204."}
  GetQueueMetadata: {wire: ok, errors: ok, state: ok, persist: n/a, note: "GET/HEAD /<account>/<queue>?comp=metadata returns x-ms-meta-* and x-ms-approximate-messages-count (non-expired messages, visible or in flight). Metadata names are lowercased."}
  DeleteQueue: {wire: ok, errors: ok, state: ok, persist: ok, note: "DELETE /<account>/<queue>. No lease/If-Match conditional support."}
  PutMessage: {wire: ok, errors: ok, state: ok, persist: ok, note: "POST /<account>/<queue>/messages. visibilitytimeout/messagettl query params supported; messagettl=-1 stores a message that never expires (ExpirationTime 9999-12-31T23:59:59Z) and survives the janitor. MessageText is stored verbatim -- never base64 decoded/re-encoded."}
  GetMessages: {wire: ok, errors: ok, state: ok, persist: n/a, note: "GET /<account>/<queue>/messages?numofmessages=N&visibilitytimeout=T. Dequeues up to numofmessages (1-32) visible, non-expired messages in insertion order, hiding each until its new visibilitytimeout elapses, rotating PopReceipt, and incrementing DequeueCount."}
  PeekMessages: {wire: ok, errors: ok, state: ok, persist: n/a, note: "GET /<account>/<queue>/messages?peekonly=true&numofmessages=N. Read-only: no visibility change, no PopReceipt assigned/returned, DequeueCount unchanged."}
  DeleteMessage: {wire: ok, errors: ok, state: ok, persist: ok, note: "DELETE /<account>/<queue>/messages/<id>?popreceipt=. popreceipt is mandatory (400 InvalidQueryParameterValue if absent); a stale/wrong value is rejected with 400 PopReceiptMismatch, an unknown message id with 404 MessageNotFound."}
  UpdateMessage: {wire: ok, errors: ok, state: ok, persist: ok, note: "PUT /<account>/<queue>/messages/<id>?popreceipt=&visibilitytimeout=. Both query params are mandatory. Rotates PopReceipt and returns it plus TimeNextVisible via x-ms-popreceipt/x-ms-time-next-visible response headers. An optional body replaces MessageText."}
  ClearMessages: {wire: ok, errors: ok, state: ok, persist: ok, note: "DELETE /<account>/<queue>/messages (no sub-path). Removes every message from the queue unconditionally."}
  GetServiceProperties: {wire: ok, errors: ok, state: ok, persist: ok, note: "GET /<account>?restype=service&comp=properties returns the stored Logging/HourMetrics/MinuteMetrics/Cors document (pkgs/azsvcprops defaults until set)."}
  SetServiceProperties: {wire: ok, errors: ok, state: ok, persist: ok, note: "PUT /<account>?restype=service&comp=properties replaces Logging, HourMetrics, MinuteMetrics and Cors (max 5 rules, retention days 1-365 when enabled) and returns 202; omitted elements keep their stored value; invalid documents are 400 InvalidXmlDocument."}
  GetServiceStats: {wire: ok, errors: ok, state: ok, persist: n/a, note: "GET /<account>?restype=service&comp=stats returns GeoReplication Status=live with LastSyncTime=now. Assumption: real accounts only serve it from the -secondary endpoint of RA-GRS accounts; the emulator is its own secondary and serves it for every account."}
  SetQueueACL: {wire: ok, errors: ok, state: ok, persist: ok, note: "PUT /<account>/<queue>?comp=acl stores up to 5 SignedIdentifiers (id <= 64 chars, permissions from raup in order, no duplicates, ISO8601 times); 204. An empty body clears the policies."}
  GetQueueACL: {wire: ok, errors: ok, state: ok, persist: n/a, note: "GET /<account>/<queue>?comp=acl returns the stored SignedIdentifiers; 404 QueueNotFound for a missing queue."}
  QueueExists: {wire: ok, errors: ok, state: ok, persist: n/a, note: "GET /<account>/<queue> (bare, no sub-path). Added in M8 (AZURE.md section 10.8 finding (9)) to satisfy azurerm_storage_queue's create-then-read existence check -- 200 if the queue exists, 404 QueueNotFound otherwise. No response body/headers beyond the standard common ones."}
families:
  auth: {status: ok, note: "Opt-in via --azure-queue-verify-signatures (AZURE_QUEUE_VERIFY_SIGNATURES) and --azure-queue-account-keys (AZURE_QUEUE_ACCOUNT_KEYS); default off, so unsigned and dummy-signed clients are unaffected. When on, pkgs/azureauth verifies SharedKey/SharedKeyLite signatures (15 minute date skew), service SAS (sv 2015-04-05 to 2026-12-06, stored access policy fields, start/expiry, spr, sip, per-operation permissions r/a/u/p) and account SAS (service/resource-type letters). Anonymous requests are refused 403 AuthenticationFailed (differs from azureblob, which falls to public-access rules; queues have no public access). Bearer tokens are accepted without validation. Assumption: Clear Messages accepts the p or d permission."}
  queue_body_headers: {status: ok, note: "x-ms-version, x-ms-request-id, and Date are set on every response (success and error paths) via setCommonHeaders, so azure-sdk-for-go's response parsing does not error on missing headers. Every error response also carries x-ms-error-code, matching real Azure Storage."}
  routing_isolation: {status: ok, note: "Runs on its own dedicated *http.Server, bound synchronously in StartWorker to a fixed port (default 10001 via --azure-queue-port/AZURE_QUEUE_PORT, matching Azurite's own Queue service port; no fallback pool -- fails fast if unavailable, mirroring services/azureblob and services/iot's MQTT broker), never registered into the shared AWS single-port Router or multiplexed onto Azure Blob's own dedicated port -- see provider.go's Provider doc comment and AZURE.md section 4 for the full rationale. cli.go's reserveFixedServicePorts additionally reserves this port in the shared PortAlloc pool (pkgs/portalloc.Allocator.Reserve) at startup, since 10001 sits inside --port-range-start/--port-range-end's own default range and would otherwise be handed to an unrelated Acquire caller."}
  visibility_and_ttl: {status: ok, note: "Visibility timeout (default 30s on Get Messages, 0/immediate on Put Message) and message TTL (default 7 days) are modeled with an injectable clock (InMemoryBackend.nowFunc, see export_test.go's SetNowFunc) rather than wall-clock sleeps, so unit tests exercise expiry/visibility deterministically. A Janitor background sweep (janitor.go, mirroring services/sqs's MessageRetentionPeriod sweeper) removes TTL-expired messages across all queues on a timer; visibility-timeout expiry itself is checked lazily at read time (Get/Peek), not swept."}
  observability: {status: ok, note: "StartWorker wraps its Echo handler with telemetry.WrapEchoHandler so ExtractOperation/ExtractResource feed Prometheus metrics, and derives its listener logger via logger.WithWorker(ctx, \"azurequeue\", \"listener\"). InMemoryBackend and the server-lifecycle mutex both use *lockmetrics.RWMutex instead of raw sync.RWMutex/Mutex, matching repo convention."}
items_still_open: []
structural_gaps: []
deferred:
  - "Initial implementation pass (2026-09-04): seeded this service from scratch per AZURE.md M1 (see AZURE.md section 8). Structurally mirrors services/azureblob's M0 implementation and PARITY.md format; no prior audit history to reconcile."
leaks: {status: clean, note: "The dedicated *http.Server started by StartWorker is stopped by Shutdown via srv.Shutdown(ctx) (falling back to srv.Close() on a graceful-shutdown error, both logged), mirroring services/azureblob and cli.go's own top-level server lifecycle. The Janitor's single background goroutine (started from StartWorker, mirroring services/xray's WithJanitor pattern) runs on a worker.Group ticker that stops when its context is cancelled -- verified by TestStartWorker_WithJanitorRuns starting and immediately tearing one down without leaking."}
---

## Notes

### Why Azure Queue gets its own port, separate from Azure Blob's
Azure Queue's REST path shape (`/<account>/<queue>[/messages[/<id>]]`) shares
the same `/<account>/<resource>` ambiguity with Azure Blob and Table that
motivated Azure Blob's own dedicated port in the first place (see
`services/azureblob/PARITY.md`'s identical note and AZURE.md section 4) --
multiplexing Queue onto Blob's port would reintroduce exactly that
collision. `StartWorker` synchronously binds a fixed port (default `10001`,
Azurite's own Queue-service default, overridable via
`--azure-queue-port`/`AZURE_QUEUE_PORT`) before standing up its own
`*echo.Echo` + `*http.Server`, with no fallback into the shared
`--port-range-start`/`--port-range-end` `PortAlloc` pool if the bind fails
(`StartWorker` returns the bind error directly instead). `cli.go`'s
`reserveFixedServicePorts` additionally reserves `10001` in that shared pool
at startup so an unrelated `Acquire` caller never collides with it.

### Auth
Identical stance to `services/azureblob`: the `Authorization` header is
parsed via `pkgs/azureauth.ParseAuthorizationHeader` (structural only), but a
malformed or absent header is still accepted -- matching this repo's
permissive-by-default philosophy. Real HMAC verification
(`azureauth.VerifySharedKey`) exists and is unit-tested but is not called
from `checkAuth` yet.

### Message text is opaque
Every real Azure SDK base64-encodes `MessageText` client-side by default
before sending it, and decodes it client-side on the way back. This backend
never touches that encoding either way -- it stores and returns exactly the
bytes it received in `<MessageText>`, so a round-trip through a real SDK
still decodes correctly (the SDK undoes its own encoding), while a raw XML
client sending plain text also gets exactly that text back unchanged.

### Visibility timeout and pop receipts
`PutMessage`/`GetMessages`/`UpdateMessage` all thread through
`InMemoryBackend.nowFunc` (`store.go`), an injectable clock overridable via
`export_test.go`'s `SetNowFunc`, so tests can assert visibility-timeout and
TTL-expiry behavior by advancing a fake clock instead of sleeping in real
time (`TestInMemoryBackend_GetMessages_HidesUntilVisibilityTimeoutElapses`,
`TestInMemoryBackend_SweepExpired`). Every `GetMessages`/`UpdateMessage` call
rotates a message's `PopReceipt`; `DeleteMessage`/`UpdateMessage` reject a
stale or mismatched value with `PopReceiptMismatch` rather than silently
accepting it.

### M8: Terraform-provisioned coverage
`test/terraform/azure/storage_dataplane_test.go`'s `TestTerraform_Azure_StorageDataPlane` provisions an `azurerm_storage_queue` (via an unmodified `hashicorp/azurerm` Terraform provider against `services/azurearm`'s Storage RP, M7) and sends/receives a message through it with `azure-sdk-for-go/sdk/storage/azqueue` (Terraform itself has no message resource), alongside this service's existing Go-SDK integration coverage (`test/integration/azurequeue_test.go`) -- see `AZURE.md` section 10.10's M8 entry for current pass/skip status, which can depend on the running host's TLS-trust behavior independent of this service.

Getting real (unmodified) `terraform-provider-azurerm` traffic to reach this service at all required a new addressing layer -- see `services/azurestoragevhost` and `AZURE.md` section 10.8 finding (9) -- since the provider's data-plane SDK hard-requires virtual-hosted-style URLs (`{account}.queue.{suffix}`) that this service's path-style listener never produced on its own. Reaching this service through that path for the first time surfaced one REST-surface gap: **Queue Exists** (a bare `GET /{queue}`, used by `azurerm_storage_queue`'s create-then-read existence check), now implemented.

## More

- [Full parity audit](PARITY.md)
- [All services](../../README.md#services)
