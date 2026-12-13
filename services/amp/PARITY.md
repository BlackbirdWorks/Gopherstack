---
service: amp
sdk_module: aws-sdk-go-v2/service/amp@v1.56.0
last_audit_commit: c1af87ba3
last_audit_date: 2026-10-18
overall: B            # all 43 SDK operations and the Prometheus remote-write and query data plane are real and verified through the SDK client and raw HTTP; B until the open items close.
ops:
  CreateAlertManagerDefinition: {wire: ok, errors: ok, state: ok, persist: ok, note: "alertmanager_config must be a YAML string with a route whose receiver is defined in receivers"}
  CreateAnomalyDetector: {wire: ok, errors: ok, state: ok, persist: ok, note: "query must be wrapped by avg|count|group|max|min|quantile|stddev|stdvar|sum; defaults interval 60s, shingle 8, sample 256"}
  CreateLoggingConfiguration: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateQueryLoggingConfiguration: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateRuleGroupsNamespace: {wire: ok, errors: ok, state: ok, persist: ok, note: "YAML parsed and checked: groups list, unique group names, record xor alert, expr non-empty with balanced brackets, for duration; a rejected file is a synchronous ValidationException (reason CANNOT_PARSE), not an async CREATION_FAILED"}
  CreateScraper: {wire: ok, errors: ok, state: ok, persist: ok, note: "destination workspace must exist; EKS cluster checked against the EKS emulator when wired; scrape config must hold scrape_configs with unique job_name; role ARN is a service-linked role shape"}
  CreateWorkspace: {wire: ok, errors: ok, state: ok, persist: ok, note: "CREATING until the lifecycle dwell (500ms default), then ACTIVE; id ws-<uuid>; ClientToken replays; PrometheusEndpoint is the caller-facing base URL of the data plane"}
  DeleteAlertManagerDefinition: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteAnomalyDetector: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteLoggingConfiguration: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteQueryLoggingConfiguration: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteResourcePolicy: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteRuleGroupsNamespace: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteScraper: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteScraperLoggingConfiguration: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteWorkspace: {wire: ok, errors: ok, state: ok, persist: ok, note: "DELETING, then gone after the dwell with its namespaces, detectors and samples"}
  DescribeAlertManagerDefinition: {wire: ok, errors: ok, state: ok, persist: ok}
  DescribeAnomalyDetector: {wire: ok, errors: ok, state: ok, persist: ok}
  DescribeLoggingConfiguration: {wire: ok, errors: ok, state: ok, persist: ok}
  DescribeQueryLoggingConfiguration: {wire: ok, errors: ok, state: ok, persist: ok}
  DescribeResourcePolicy: {wire: ok, errors: ok, state: ok, persist: ok}
  DescribeRuleGroupsNamespace: {wire: ok, errors: ok, state: ok, persist: ok}
  DescribeScraper: {wire: ok, errors: ok, state: ok, persist: ok}
  DescribeScraperLoggingConfiguration: {wire: ok, errors: ok, state: ok, persist: ok}
  DescribeWorkspace: {wire: ok, errors: ok, state: ok, persist: ok}
  DescribeWorkspaceConfiguration: {wire: ok, errors: ok, state: ok, persist: ok}
  GetDefaultScraperConfiguration: {wire: ok, errors: ok, state: ok, persist: ok, note: "returns a fixed default scrape configuration document"}
  ListAnomalyDetectors: {wire: ok, errors: ok, state: ok, persist: ok}
  ListRuleGroupsNamespaces: {wire: ok, errors: ok, state: ok, persist: ok}
  ListScrapers: {wire: ok, errors: ok, state: ok, persist: ok, note: "filters alias, status, sourceArn, destinationArn from query parameters (OR within a key, AND across keys)"}
  ListTagsForResource: {wire: ok, errors: ok, state: ok, persist: ok}
  ListWorkspaces: {wire: ok, errors: ok, state: ok, persist: ok}
  PutAlertManagerDefinition: {wire: ok, errors: ok, state: ok, persist: ok}
  PutAnomalyDetector: {wire: ok, errors: ok, state: ok, persist: ok}
  PutResourcePolicy: {wire: ok, errors: ok, state: ok, persist: ok, note: "revision semantics: NO_POLICY or empty for the first policy, current revision afterwards, otherwise ConflictException"}
  PutRuleGroupsNamespace: {wire: ok, errors: ok, state: ok, persist: ok, note: "same validation; UPDATING then ACTIVE"}
  TagResource: {wire: ok, errors: ok, state: ok, persist: ok}
  UntagResource: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateLoggingConfiguration: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateQueryLoggingConfiguration: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateScraper: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateScraperLoggingConfiguration: {wire: ok, errors: ok, state: ok, persist: ok, note: "upsert: there is no Create operation for scraper logging in the SDK"}
  UpdateWorkspaceAlias: {wire: ok, errors: ok, state: ok, persist: ok, note: "204 with no body (the one bodyless success)"}
  UpdateWorkspaceConfiguration: {wire: ok, errors: ok, state: ok, persist: ok, note: "PATCH; retentionPeriodInDays and limitsPerLabelSet are enforced on ingest and query, outOfOrderTimeWindowInSeconds rejects samples older than the window on ingest"}
families:
  Workspace: {status: ok, note: "Singleton sub-resources (alert manager, logging, query logging, configuration, resource policy) live inside the workspace record; mutations need an ACTIVE workspace (ConflictException otherwise). Deleting workspaces purge lazily on the next write."}
  RuleGroupsNamespace: {status: ok, note: "YAML parsed, every expr parsed as PromQL; ARN arn:aws:aps:<region>:<account>:rulegroupsnamespace/<workspace>/<name>. Groups are evaluated per interval (default 1m, query_offset or ruleQueryOffsetInSeconds honoured): recording rules write series, alerting rules track pending, firing and resolved with for and keep_firing_for and write ALERTS and ALERTS_FOR_STATE, ended series get stale markers. Rule and alert state is derived and not persisted: the samples are, and after a restore the first evaluation resumes the for clock from ALERTS_FOR_STATE."}
  Scraper: {status: ok, note: "Region and account scoped; EKS source validated through internal/app/amp_wiring.go; scraper logging configuration is a child of the scraper."}
  AnomalyDetector: {status: ok, note: "Random Cut Forest configuration stored and returned; no model runs."}
  Tags: {status: ok, note: "Workspaces, rule groups namespaces, scrapers and anomaly detectors are taggable; keys starting with aws: are rejected. Also listed, tagged and untagged through the Resource Groups Tagging API (wired in internal/app/rgtapi_extra_wiring.go)."}
  RemoteWrite: {status: ok, note: "samples older than the workspace retention (default 150 days) are dropped on ingest, hidden from queries and pruned by the worker once a minute; a new series that would pass a limitsPerLabelSet maxSeries is refused and the request answers 400 after storing the rest; metric metadata (field 3) is stored per workspace and persisted; POST /workspaces/{id}/api/v1/remote_write: snappy block + protobuf WriteRequest decoded with klauspost/compress/snappy and protowire; samples kept in memory per series, ordered by time, a repeated timestamp is a duplicate; NaN and Inf values (including stale markers) are dropped; native histograms (field 4, integer delta or float counts, schema -4..8) are stored as samples and exemplars (field 3) per series; a sample older than the series newest sample by more than outOfOrderTimeWindowInSeconds (default 0) is refused and the request answers 400 after storing the rest; persisted in the snapshot (stale markers written by rule evaluation persist as staleAt timestamps)."}
  Query: {status: ok, note: "GET and POST (form body) of /api/v1/query, query_range, series, labels and label/{name}/values return Prometheus JSON envelopes (success, bad_data 400, execution 422, timeout 503); the timeout parameter bounds evaluation (capped at 2m); GET rules (type, rule_name[], rule_group[], file[] filters), alerts, metadata (ingested from remote write) and status/buildinfo are served, query_exemplars returns the exemplars ingested for the selectors of the query within start and end."}
  AlertManager: {status: ok, note: "One dispatcher per workspace built from the stored alertmanager_config: route tree with matchers, match, match_re, continue, group_by (including ...), group_wait, group_interval, repeat_interval; inhibit_rules; sns_configs delivered through the SNS seam wired in internal/app/amp_wiring.go (subject and message Go templates, attributes, send_resolved). Alerts come from rule evaluation or POST /workspaces/{id}/alertmanager/api/v2/alerts; GET lists them. Dispatcher state is derived and not persisted."}
  PromQL: {status: ok, note: "services/amp/promql (home-grown, not the upstream engine): subqueries, the @ modifier (timestamps plus start() and end()), histogram_quantile and histogram_fraction (classic buckets), holt_winters/double_exponential_smoothing, absent_over_time, sort_by_label(_desc), limitk and limit_ratio, label_replace, label_join, group_left and group_right, count_values, deriv, predict_linear, quantile_over_time, stddev/stdvar/present_over_time, the date and time functions and timestamp;  instant and range selectors with =, !=, =~, !~ (fully anchored) and offset; rate, irate, increase, delta, idelta, changes, resets and the *_over_time family with Prometheus extrapolation; abs, ceil, floor, sqrt, exp, ln, log2, log10, round, clamp*, absent, time, vector, scalar, sort, sort_desc; sum, avg, min, max, count, group, stddev, stdvar, quantile, topk, bottomk with by and without; + - * / % ^, comparisons with bool, and, or, unless with on and ignoring."}
gaps: []
items_still_open:
  - "PromQL: native histograms are queryable only through a bare selector (histogram_count/sum/avg/stddev/stdvar/quantile/fraction(metric) and the selector itself); rate, increase, sum, arithmetic and subqueries over native histograms are not implemented and treat them as absent; custom-bucket (NHCB, schema -53) histograms are rejected; the quantile, stddev and fraction maths follow the Prometheus histogram documentation from memory and are unverified against a real Prometheus; limit_ratio samples by an FNV hash of the label set, not Prometheus' hash, so the selected series differ from Prometheus (the positive/negative ratio complement property holds)."
  - "Authorization: with --validate-sigv4 the data plane requires an aps-scoped SigV4 signature checked against --sigv4-secret and evaluates the workspace resource policy by account only (the IAM evaluator ignores Principal); not published: checked AMP APIReference CommonErrors.html and the user guide troubleshooting page, which list IncompleteSignature and AccessDeniedException but not the data-plane codes for a missing or mis-scoped signature (emulator answers MissingAuthenticationToken and IncompleteSignatureException, 403); cross-account callers resolve workspaces in their own account, so a cross-account allow still answers 404"
structural_gaps:
  - "No ingestion at scale or durable storage: samples live in process memory (and the persistence snapshot), there is no compaction, replication or long-term object storage."
  - "The default scraper configuration document returned by GetDefaultScraperConfiguration is AWS-authored text; the emulator serves an equivalent Kubernetes service-discovery configuration."
deferred: []
leaks: {status: clean, note: "leak_main_test.go runs goleak over the package; transitions are lazy deadlines read under the backend lock. The only goroutine is the 1s evaluation ticker started by StartWorker, which stops with its context; tests drive Backend.Tick on an injected clock."}
---

## Notes

Protocol is REST-JSON (signing name `aps`); timestamps are epoch-seconds numbers (`awstime.Epoch`) and blobs are base64. Shapes, URIs and status codes were read from the pinned SDK `schemas/schemas.go` (this SDK has no `serializers.go`). Errors carry `X-Amzn-Errortype` plus `message` and `Message`; ResourceNotFound and Conflict add `resourceId` and `resourceType`.

Routing: control-plane paths (`/workspaces`, `/scrapers`, `/tags/{arn}`, `/scraperconfiguration`) match only a SigV4 signing name of `aps` or the SDK user agent, so Grafana, Bedrock Agent and Network Manager keep their own `/tags/` and `/workspaces` paths (`TestTagPathsStayWithTheirService`). The Prometheus data-plane paths under `/workspaces/{id}/api/v1/` also match unsigned requests, so plain `curl` and Prometheus without sigv4 work.

Region and account come from the request (SigV4 scope and access key), so workspaces and scrapers are isolated per region and account.

Emulator choices the SDK does not document: a rejected rules or alert manager file is an immediate ValidationException; the lifecycle dwell follows `AMP_LIFECYCLE_DELAY` (default 500ms); deleted resources disappear on the first write after their window; workspace retention defaults to 150 days; ClientToken replays CreateWorkspace, CreateRuleGroupsNamespace, CreateScraper, CreateAnomalyDetector and the alert manager and logging creates.

A Prometheus server can write to `<endpoint>api/v1/remote_write` (the `PrometheusEndpoint` of the workspace) and Grafana can query `<endpoint>`.

## Pass 2026-11-06 (gopherstack-znm9b)

Sources: UpdateWorkspaceConfiguration API reference (outOfOrderTimeWindowInSeconds: "Out of order samples older than this window are rejected", minimum 0); user guide CW-logs page (Alert Manager and Ruler warning and error events go to the configured log group; needs logs:* delivery permissions); remote-write protobuf layout (Histogram fields 1-15, Exemplar fields 1-3) and the Prometheus HTTP API histogram and query_exemplars JSON shapes from the Prometheus documentation, recalled rather than re-read. The AMP user guide pages for out-of-order ingestion and remote write could not be fetched, so the 0 default and the 400 status are unverified.

## Alert manager API, templates and Prometheus endpoints

Silences, status, receivers and alert groups are served under `/alertmanager/api/v2/` (AMP ListAlertManagerSilences, PutAlertManagerSilences, GetAlertManagerSilence, DeleteAlertManagerSilence, GetAlertManagerStatus, ListAlertManagerReceivers, ListAlertManagerAlertGroups); silences are persisted, mute notifications and mark alerts `suppressed`; DELETE expires a silence and it stays listed for 120h. `template_files` entries and the `sns.default.subject` and `sns.default.message` templates are available to subject and message. Source: AWS User Guide, Prometheus-compatible APIs list (docs.aws.amazon.com/prometheus/latest/userguide/AMP-APIReference-Prometheus-Compatible-Apis.html) names QueryMetrics, GetSeries, GetLabels, GetMetricMetadata, ListRules, ListAlerts, RemoteWrite and the alert manager operations only, so `targets` and `status/config|flags|runtimeinfo|tsdb` are not part of AMP and are correctly unrouted, and there is no alert manager v1 API. limitsPerLabelSet also refuses new series written by recording rules.

## Primary-source checks (2026-11-13)
- amp: out-of-order window is measured against the workspace's newest sample, default 0s (prometheus configuration.md out_of_order_time_window); exemplar 128-rune limit is the OpenMetrics spec limit; AMP_quotas.html lists the per-workspace quotas and the 1-hour age limit (enforced on RemoteWrite).
- amp: CommonErrors.html names IncompleteSignature and AccessDeniedException (403); no AMP page documents the data-plane signature failure bodies.

## Emulator choices where the vendor is silent

- LoggingConfiguration: the delivered log line layout (JSON with level, component, ts, msg) and the stream names ruler and alertmanager are not documented by AWS and are unverified; only rule evaluation failures and alert notification failures are delivered
- CreateWorkspace: a missing or disabled KMS key is a ValidationException; the real error code is unverified, and the key is not used to encrypt anything API_CreateWorkspace.html (checked 2026-11-13) lists no KMS-specific error and its kmsKeyArn pattern is the only constraint.
- AlertManagerDefinition: the `templates` list is not consulted (every template_files entry is loaded); AMP-alertmanager-config.html and yaml-AlertManagerDefinitionData.html (checked via search excerpts only) do not define it
- AlertManagerDefinition: only sns_configs receivers deliver (AMP supports SNS only, AMP-alert-manager.html); sigv4 settings are accepted and ignored because delivery goes to the in-process SNS service
- RemoteWrite: exemplars keep the newest 100 per series (Prometheus uses one circular buffer of max_exemplars=100000 across all series) and over-128-rune exemplars are silently dropped
- RemoteWrite: samples older than 1 hour are refused with ValidationException 400 after the remaining samples are stored (AMP_quotas.html, Additional limits on ingested data; the status code is the emulator's, matching the out-of-order refusal)
- RemoteWrite quotas: with `--amp-enforce-ingestion-quotas` a per-workspace token bucket on the backend clock (rate `--amp-ingestion-rate`, default 1,666,666; bucket `--amp-ingestion-burst`, default one second of rate) rejects a whole request with 429 `ingestion rate limit (N) exceeded while adding S samples and 0 metadata`, and series beyond `--amp-active-series` (default 50,000,000; active = sample in the last 2 hours) are refused with 400 `per-user series limit of N exceeded` (AMP-troubleshooting.html, 429 or limit exceeded errors); the burst size is not published, so it defaults to the rate; the dynamic 2M-50M active-series scaling is not modelled
- RemoteWrite: more than 150 labels per series or more than 7 KB of combined label names and values is always refused with ValidationException 400 (AMP_quotas.html, Labels per metric series and Label size); AWS publishes no separate label name or value length limit, so none is enforced
- AlertManagerDefinition: the notification log (last notified time and firing set per group and integration) is persisted in the snapshot, bounded to 10,000 groups, and swept after 120 hours on the backend clock; aggregation groups and received alerts are not persisted, so group_wait applies again after a restart while repeat_interval and already-notified alerts are honoured; silences persist as table rows

## External effects that are recorded, not performed

- Scrapers: lifecycle, validation and updates are real; a scraper reaching ACTIVE (and again after an update) is logged through pkgs/logger as "would scrape source" with the scraper id, source (EKS cluster ARN or VPC subnets) and destination, and DeleteScraper logs "would stop scraping source", because the EKS emulator exposes no pod or node metrics endpoints to pull from.
