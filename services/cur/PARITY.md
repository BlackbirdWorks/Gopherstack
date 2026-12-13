---
service: cur
sdk_module: aws-sdk-go-v2/service/costandusagereportservice@v1.44.0
last_audit_commit: 4ae40e79e
last_audit_date: 2026-10-18
overall: B            # all 7 SDK operations are state-backed and SDK-driven in-package; B until a Docker integration test runs and the open items close.
ops:
  PutReportDefinition: {wire: ok, errors: ok, state: ok, persist: ok, note: "ReportName/S3Prefix patterns, TimeUnit, Format+Compression combos, S3Region enum, AdditionalArtifacts rules (ATHENA alone, Parquet + OVERWRITE_REPORT; REDSHIFT/QUICKSIGHT need textORcsv + GZIP), 10-report limit, duplicate name, S3 bucket must exist when S3 is wired; defaults RefreshClosedReports=true, ReportVersioning=CREATE_NEW_REPORT"}
  ModifyReportDefinition: {wire: ok, errors: ok, state: ok, persist: ok, note: "same validation; tags and delivery status kept; definition name must equal ReportName"}
  DescribeReportDefinitions: {wire: ok, errors: ok, state: ok, persist: ok, note: "page.Page, default and max 5; ReportStatus omitted until the first delivery"}
  DeleteReportDefinition: {wire: ok, errors: ok, state: ok, persist: ok, note: "ResponseMessage returned; delivered objects stay in S3"}
  TagResource: {wire: ok, errors: ok, state: ok, persist: ok}
  UntagResource: {wire: ok, errors: ok, state: ok, persist: ok}
  ListTagsForResource: {wire: ok, errors: ok, state: ok, persist: ok}
families:
  delivery: {status: ok, note: "worker ticker (1m) delivers each report once per HOURLY/DAILY/MONTHLY slot; writes CSV .csv.gz/.csv.zip or .snappy.parquet plus name-Manifest.json under prefix/name/yyyymmdd-yyyymmdd/[assemblyId/] (OVERWRITE_REPORT drops the assembly directory, ATHENA uses prefix/name/name/year=/month=/); REDSHIFT, QUICKSIGHT and ATHENA artifacts written and listed in additionalArtifactKeys; ReportStatus lastStatus SUCCESS, ERROR_NO_BUCKET, ERROR_PERMISSIONS"}
  rows: {status: ok, note: "rows come from the Cost Explorer ledger via GetCostAndUsage (daily); HOURLY splits each day into 24 equal rows, MONTHLY sums per service/region/usage type/account; with no Cost Explorer wired the file holds headers only"}
items_still_open: []
gaps: []
structural_gaps: []
deferred: []
leaks: {status: clean, note: "StartWorker group is stopped on context cancel; testleak.VerifyTestMain in package tests"}
---

## Notes
Protocol awsjson1.1, target prefix AWSOrigamiServiceGatewayService., homed in us-east-1 (ChaosRegions reports only that region).
Every error is HTTP 400 except InternalErrorException; codes: DuplicateReportNameException, ReportLimitReachedException,
ResourceNotFoundException, ValidationException.

## 2026-11-13 lastDelivery

ReportStatus.lastDelivery uses the documented layout 20060102T150405Z (API_cur_ReportStatus: pattern [0-9]{8}[T][0-9]{6}([Z]|[+-][0-9]{4})); snapshot values stored as RFC 3339 are re-rendered on read.

## Verified against documentation
- Athena status table: `status STRING` Parquet under `<prefix>/<report>/cost_and_usage_data_status/` with values READY/UPDATING (docs.aws.amazon.com/cur/latest/userguide/create-manual-cur-table.html); the file name inside the directory is not published.
- MANUAL_DISCOUNT_COMPATIBILITY removes the discount/EdpDiscount and discount/TotalDiscount columns, mirroring the CUR 2.0 removal of `discount` and `discount_total_discount` (table-dictionary-cur2.html); BundledDiscount stays.
- lineItem/Operation, AvailabilityZone, product/instanceType and productFamily, LineItemType and resourceTags/user:* come from ledger fields (ce CostEntry via billingexport.CostLine).

## Metered resource ids and tags
lineItem/ResourceId and resourceTags/user:* carry the resource id and tags of rows metered from emulated EC2 instances and volumes, S3 buckets, Lambda functions and DynamoDB tables; seed catalogue rows have no resource id (internal/app/ce_metering_wiring_test.go, TestMeteredResourceAndTagReachCostAndUsageReport).

## Emulator choices where the vendor is silent

- product/* attribute columns beyond instanceType, productFamily, servicename, servicecode, usagetype, region and location are absent because the Cost Explorer ledger carries no further product attributes.
- ATHENA artifacts: the crawler-cfn.yml template holds only the Glue database and crawler; the real template's three IAM roles, two Lambda functions and S3 notification are not published beyond that resource list.
- costCategory/<name> columns: one column per Cost Explorer cost category, valued by the first matching rule (REGULAR rule expressions over dimensions, tags and other categories; INHERITED_VALUE from a dimension or tag), else the category default value; rule evaluation lives in services/ce (cost_category_eval.go) and match options support EQUALS, STARTS_WITH, ENDS_WITH, CONTAINS, ABSENT and CASE_SENSITIVE.

## Absent-service effects that are logged, not performed

- BillingViewArn is format-checked (arn: prefix) and echoed back. AWS Billing Conductor, which owns billing views, is not emulated, so a view cannot be resolved to its member accounts: each delivery logs "would resolve billing view" with the report name and ARN and writes the unscoped ledger (all accounts the Cost Explorer ledger holds) to S3.
