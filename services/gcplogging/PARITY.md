---
service: gcplogging
sdk_module: cloud.google.com/go/logging@v1.21.1
last_audit_commit: b1f3fa139
last_audit_date: 2026-10-21
overall: B
# Per-op or per-op-family status. Values: ok | partial | gap | deferred.
# wire=response/request shape vs SDK; errors=code+HTTP status; state=real mutate/read; persist=in backendSnapshot.
ops:
  WriteLogEntries: {wire: ok, errors: partial, state: ok, persist: ok, note: "log_name, resource and labels defaults from the request; entry labels win. insert_id defaults to a random id, timestamp to now, receive_timestamp is always set. A duplicate (log_name, insert_id, timestamp) is stored once per bucket. partial_success writes the valid entries and returns INVALID_ARGUMENT with a WriteLogEntriesPartialErrors detail keyed by index; without it any invalid entry fails the whole request. dry_run validates only. Entries are routed through every enabled sink of the log's parent, counted by log-based metrics and fed to tails. Limits: 10000 entries per request, 256 KiB per entry (512 KiB for AuditLog payloads), 64 labels; label keys over 512 bytes and values over 64 KiB are truncated; a timestamp more than 1 day in the future is INVALID_ARGUMENT, older ones are accepted (docs.cloud.google.com/logging/quotas). The exact messages of the live service were not available."}
  ListLogEntries: {wire: ok, errors: partial, state: ok, persist: n/a, note: "resource_names: projects/P (reads _Default and _Required), or a bucket view name (reads that bucket, narrowed by the view filter). order_by is timestamp asc (default) or desc. page_size defaults to 50, a negative value or one above 1000 is INVALID_ARGUMENT (loggingpb ListLogEntriesRequest.page_size), offset-based tokens via pkgs/page. Without a timestamp restriction in the filter only the last 24h is searched, as in the live service. Entries past bucket retention are hidden."}
  ListLogs: {wire: ok, errors: ok, state: ok, persist: n/a, note: "Distinct full log names that hold entries, sorted, paged."}
  DeleteLog: {wire: ok, errors: ok, state: ok, persist: ok, note: "Removes the log's entries from every bucket of the parent; NOT_FOUND when it holds none."}
  TailLogEntries: {wire: ok, errors: ok, state: ok, persist: n/a, note: "Bidirectional gRPC stream; the first request carries resource_names (up to 100) and filter. New entries of those parents that match the filter are batched (up to 100) into responses; a full 1024-entry buffer drops entries and reports suppression_info RATE_LIMIT. buffer_window is validated (0 to 60000 ms) but otherwise ignored, and keepalive responses are not sent. At most 10 concurrent tails. Not available over REST (the live service has no REST tail either)."}
  ListMonitoredResourceDescriptors: {wire: ok, errors: ok, state: ok, persist: n/a, note: "A static catalog of 23 common resource types (global, gce_instance, k8s_container, cloud_run_revision, cloud_function, gcs_bucket, pubsub_topic ...), paged."}
  CreateSink: {wire: ok, errors: partial, state: ok, persist: ok, note: "Name [A-Za-z0-9_.-]{1,100}; destination must be pubsub.googleapis.com/projects/P/topics/T, storage.googleapis.com/BUCKET, bigquery.googleapis.com/projects/P/datasets/D or logging.googleapis.com/projects/P[/locations/L/buckets/B]. Filter and exclusions are parsed. writer_identity is the shared cloud-logs service account or, with unique_writer_identity, a stable derived gcp-sa-logging account. Destination existence is not checked. name is returned as the short id."}
  GetSink: {wire: ok, errors: ok, state: ok, persist: n/a, note: "Includes the built-in _Default and _Required sinks of each parent."}
  ListSinks: {wire: ok, errors: ok, state: ok, persist: n/a, note: "Sorted by name, paged."}
  UpdateSink: {wire: ok, errors: ok, state: ok, persist: ok, note: "update_mask paths: destination, filter, description, disabled, exclusions, include_children, output_version_format, bigquery_options(.use_partitioned_tables); an empty mask replaces the mutable fields. _Required cannot be modified."}
  DeleteSink: {wire: ok, errors: ok, state: ok, persist: ok, note: "_Required cannot be deleted."}
  CreateExclusion: {wire: ok, errors: ok, state: ok, persist: ok, note: "Project, folder, organization and billing account parents. Exclusions drop entries from the _Default sink's bucket only; entries still reach user-defined sinks."}
  GetExclusion: {wire: ok, errors: ok, state: ok, persist: n/a, note: "name is returned as the short id."}
  ListExclusions: {wire: ok, errors: ok, state: ok, persist: n/a, note: "Sorted by name, paged."}
  UpdateExclusion: {wire: ok, errors: ok, state: ok, persist: ok, note: "update_mask required: description, filter, disabled."}
  DeleteExclusion: {wire: ok, errors: ok, state: ok, persist: ok, note: "NOT_FOUND for unknown names."}
  CreateBucket: {wire: ok, errors: ok, state: ok, persist: ok, note: "retention_days 1..3650 (default 30), locked, restricted_fields, index_configs, analytics_enabled and cmek_settings are stored. Every bucket gets an _AllLogs view. Each parent has _Default (30 days) and _Required (400 days, locked) buckets created on first use."}
  CreateBucketAsync: {wire: ok, errors: ok, state: ok, persist: ok, note: "Applies the change synchronously and returns an already finished longrunning Operation (BucketMetadata SUCCEEDED, response LogBucket) that the Operations service can also return."}
  GetBucket: {wire: ok, errors: ok, state: ok, persist: n/a, note: "Full resource name."}
  ListBuckets: {wire: ok, errors: ok, state: ok, persist: n/a, note: "Location - lists every location."}
  UpdateBucket: {wire: ok, errors: ok, state: ok, persist: ok, note: "update_mask required. A locked bucket cannot shorten retention or unlock; _Required cannot be updated."}
  UpdateBucketAsync: {wire: ok, errors: ok, state: ok, persist: ok, note: "As CreateBucketAsync."}
  DeleteBucket: {wire: ok, errors: ok, state: ok, persist: ok, note: "Marks the bucket DELETE_REQUESTED (its entries stop being listed and routed to); it is removed after 7 days. _Default, _Required and locked buckets cannot be deleted."}
  UndeleteBucket: {wire: ok, errors: ok, state: ok, persist: ok, note: "Restores a DELETE_REQUESTED bucket inside the 7 day window."}
  CreateView: {wire: ok, errors: ok, state: ok, persist: ok, note: "Filter is parsed; reading through a view applies its filter."}
  GetView: {wire: ok, errors: ok, state: ok, persist: n/a, note: "Includes _AllLogs."}
  ListViews: {wire: ok, errors: ok, state: ok, persist: n/a, note: "Sorted by name."}
  UpdateView: {wire: ok, errors: ok, state: ok, persist: ok, note: "Mask paths description, filter. _AllLogs is immutable."}
  DeleteView: {wire: ok, errors: ok, state: ok, persist: ok, note: "_AllLogs cannot be deleted."}
  GetCmekSettings: {wire: ok, errors: ok, state: ok, persist: n/a, note: "Empty settings until updated."}
  UpdateCmekSettings: {wire: ok, errors: ok, state: ok, persist: ok, note: "kms_key_name is format-checked and stored with a derived service_account_id; it is never used to encrypt anything or checked against Cloud KMS."}
  GetSettings: {wire: ok, errors: ok, state: ok, persist: n/a, note: "Empty settings until updated."}
  UpdateSettings: {wire: ok, errors: ok, state: ok, persist: ok, note: "kms_key_name, storage_location and disable_default_sink; disable_default_sink disables the parent's _Default sink."}
  CreateLogMetric: {wire: ok, errors: ok, state: ok, persist: ok, note: "Filter is parsed. metric_descriptor is filled with DELTA, INT64 (DISTRIBUTION when a value_extractor is set), unit 1, type logging.googleapis.com/user/NAME and name. EXTRACT(field) and REGEXP_EXTRACT(field, regex) extractors are compiled; distribution metrics need linear, exponential or explicit bucket_options."}
  GetLogMetric: {wire: ok, errors: ok, state: ok, persist: n/a, note: "Short id in name."}
  ListLogMetrics: {wire: ok, errors: ok, state: ok, persist: n/a, note: "Sorted by name, paged."}
  UpdateLogMetric: {wire: ok, errors: ok, state: ok, persist: ok, note: "Replaces the metric and creates it when missing. Series are kept unless the extractor or buckets change."}
  DeleteLogMetric: {wire: ok, errors: ok, state: ok, persist: ok, note: "NOT_FOUND for unknown names."}
  CreateLink: {wire: ok, errors: partial, state: ok, persist: ok, note: "LRO that finishes at once. Needs analytics_enabled on the bucket (FAILED_PRECONDITION otherwise); link_id [A-Za-z0-9_]{1,100}; creates the BigQuery dataset link_id in the bucket project through the wired gcpbigquery backend (AlreadyExists when present). A bucket with links cannot be deleted. Links are persisted under links in the snapshot. The dataset is empty: log entries are not mirrored into it."}
  GetLink: {wire: ok, errors: ok, state: ok, persist: n/a, note: "Link name BUCKET/links/ID with description, create_time, ACTIVE and bigquery_dataset.dataset_id bigquery.googleapis.com/projects/P/datasets/ID."}
  ListLinks: {wire: ok, errors: ok, state: ok, persist: n/a, note: "Ordered by name, paged."}
  DeleteLink: {wire: ok, errors: ok, state: ok, persist: ok, note: "LRO with Empty response; deletes the linked dataset."}
  CopyLogEntries: {wire: ok, errors: partial, state: ok, persist: n/a, note: "name is a bucket, destination storage.googleapis.com/BUCKET (the gcloud logging copy form), optional filter (20000 chars). Writes ndjson to the sink export object layout in the wired gcpstorage and returns log_entries_copied_count; the LRO finishes at once. FAILED_PRECONDITION when no Cloud Storage emulator is wired."}
families:
  filter_language: {status: partial, note: "Lexer and parser for the Logging query language: comparisons = != < <= > >= : =~ !~ on any field path (camelCase JSON names, quoted segments such as labels.\"a.b\", [n] indexes, arrays match on any element), AND, OR, NOT and -, implicit AND, parentheses, value groups like field:(a OR b), bare and quoted text, -- comments, and the functions LOG_ID(), SEARCH() and sample(). OR binds tighter than AND as documented. String comparison is case-insensitive, =~ is case-sensitive RE2. severity compares by level, timestamp by instant (RFC3339 or a date). A missing field makes != and !~ true. protoPayload fields are searchable only when the Any type is registered in the binary."}
  sink_routing: {status: partial, note: "WriteLogEntries evaluates each enabled sink of the parent synchronously. Pub/Sub: one message per entry, data is the LogEntry JSON, attribute logging.googleapis.com/timestamp. Cloud Storage: newline-delimited LogEntry JSON appended to an hourly object LOG_ID/YYYY/MM/DD/HH:00:00_HH:59:59_S0.json (the live export batches per hour with a delay; the emulator appends immediately). BigQuery: rows in LOG_ID_YYYYMMDD tables (the LOG_ID table when use_partitioned_tables), created on first use with a fixed schema in which payloads, resource, labels and httpRequest are JSON columns. Log buckets: entries are stored in the bucket. Export failures are logged and never fail the write. Destinations come from the in-process Pub/Sub, Storage and BigQuery emulators wired in internal/app."}
  retention: {status: ok, note: "Entries older than the bucket's retention_days (by receive time) are dropped on write and hidden on read; each bucket keeps at most 50000 entries."}
  log_metrics: {status: ok, note: "Counter and distribution metrics are evaluated on every write after creation. The accumulated series persist and are readable through InMemoryBackend.MetricPoints; internal/app exposes them to the Cloud Monitoring emulator as logging.googleapis.com/user/NAME time series."}
  routing_isolation: {status: ok, note: "Own gRPC server bound in StartWorker to --gcp-logging-port / GCP_LOGGING_PORT (default 8131, fails fast if taken); pkgs/gcprest serves the same API as REST/JSON (/v2/...) on that port. Never registered on the shared AWS router; cli.go reserves the port in the shared PortAlloc pool. Go clients use option.WithEndpoint with insecure credentials; terraform uses logging_custom_endpoint = http://localhost:8131/v2/."}
  auth: {status: partial, note: "No request is authenticated or authorised; writer identities receive no permissions."}
  observability: {status: partial, note: "One lockmetrics.RWMutex guards all state. RPC failures are logged at debug; gRPC calls are not fed to the shared telemetry operation metrics."}
  audit_logs: {status: ok, note: "ObserveEntries lets Eventarc see every entry after it is stored; audit-log entries written by other emulators (pkgs/gcpaudit) are ordinary entries of the cloudaudit.googleapis.com/activity and data_access logs."}
items_still_open:
  - "Sinks on billing accounts store include_children, but the project-to-billing-account association is not modelled, so only entries written to the billing account's own logs are routed. Folder and organization sinks aggregate through the Resource Manager emulator when it is wired."
  - "Cloud Storage export appends to the hourly object immediately instead of batching with the live service's delay; BigQuery tables use a fixed schema with JSON columns instead of the live typed schema, and partitioned tables are plain tables."
  - "restricted_fields hide fields only from principals without logging.fields.access, which needs IAM evaluation (out of scope), and analytics_enabled does not enable Log Analytics SQL queries; index_configs have no effect on query results (that indexing only changes performance is from memory, not a page read)."
leaks: {status: clean, note: "The only background resource is the grpc.Server (and its gcprest bridge), stopped and joined by Shutdown; tail streams end when the server stops. goleak runs in TestMain."}
---

Verified 2026-11-13: entry timestamp, label and entry size limits (docs.cloud.google.com/logging/quotas); ListLogEntries page_size and Tail buffer_window rules (loggingpb v1.20 field comments); sink writer identity rules, same-project destination rule and the true-to-false update error, with folder and organization sinks always unique (docs.cloud.google.com/logging/docs/reference/v2/rest/v2/projects.sinks/create and /update). The sinks.create page says nothing about destination existence, so no existence check is made.

Initial implementation (2026-10-21): LoggingServiceV2, ConfigServiceV2 and MetricsServiceV2 verified through the official cloud.google.com/go/logging client, logadmin and the generated apiv2 clients in the package tests, REST/JSON transcoding through resttest, sink routing against fake and real Pub/Sub, Storage and BigQuery emulators, and hashicorp/google in test/terraform/gcp (google_logging_project_sink, google_logging_metric, google_logging_project_exclusion).

Pass 2026-11-13: CMEK keys on log buckets, UpdateCmekSettings and UpdateSettings.kms_key_name resolve against gcpkms when wired: the key must exist, be ENCRYPT_DECRYPT with an enabled primary version and match the bucket location (settings: storage_location when set); log buckets in `global` cannot use CMEK (docs.cloud.google.com/logging/docs/routing/managed-encryption). INVALID_ARGUMENT/FAILED_PRECONDITION codes are the emulator's choice.

Quotas enforced (docs.cloud.google.com/logging/quotas): 60 ListLogEntries requests per minute per parent, 10 open tail sessions and 60000 tailed entries per minute per parent (entries over the rate are counted as RATE_LIMIT suppression; entries a slow client could not take are NOT_CONSUMED), 1000 distinct logs and 10 MB per WriteLogEntries, 200 sinks, 100 log buckets, 30 views per bucket and 500 log-based metrics per parent (the built-in _Default and _Required sinks and buckets and the _AllLogs view are not counted), 20 restricted fields of up to 800 bytes (eligible roots textPayload, jsonPayload, protoPayload, httpRequest, labels, sourceLocation per the LogBucket.restricted_fields comment) and 20 index_configs per bucket; index_configs.create_time is server-set and analytics cannot be disabled once enabled (LogBucket field comments).

Reads of a bucket whose Cloud KMS key, or of an organization whose Log Router key, is no longer usable fail with FAILED_PRECONDITION because queries stop functioning (docs.cloud.google.com/logging/docs/routing/managed-encryption).

Tail holds entries for buffer_window (default 2000 ms, 0 to 60000 ms) and releases them together in timestamp order (loggingpb TailLogEntriesRequest.buffer_window field comment).

include_children: a folder or organization sink also receives entries of projects below it, resolved through gcpresourcemanager project and folder parents.

## Emulator choices where the vendor is silent

- Tail sessions are capped at 1000 server-wide and per-parent quota counters are swept after a minute; the quotas page states neither, they only bound emulator memory. The gRPC receive limit is 11 MB for every Logging method.

- A sink destination that does not exist is not rejected at create time and only logs a warning on export: the sinks.create reference does not say the destination must exist, and the live failure report goes through the sink writer permission.
- Routing keeps working when a CMEK key is unavailable: the managed-encryption page only says Logging cannot write temporary files and that routing to Cloud Storage "might also be affected".
- RESOURCE_EXHAUSTED and INVALID_ARGUMENT for the quota and count limits, FAILED_PRECONDITION for an unreadable CMEK bucket, and all error message texts are the emulator's choice: the quotas page names a status only for ingestion over quota and future timestamps.
- Tail sends no keepalive responses and the SaveStatus details of WriteLogEntries are not modelled: the loggingpb comments and the quotas page describe neither (this rests on the earlier audit, not a fresh page read).
