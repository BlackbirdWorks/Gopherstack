---
service: ocievents
sdk_module: github.com/oracle/oci-go-sdk/v65@v65.133.0   # go.mod dependency (test-only): drives every operation in the service tests
last_audit_commit: 861afe5af
last_audit_date: 2026-10-29
overall: B
ops:
  CreateRule: {wire: ok, errors: partial, state: ok, persist: ok, note: "200 with the Rule body and etag. displayName, isEnabled, condition, compartmentId and 1 to 10 actions are required (docs.oracle.com/en-us/iaas/Content/Events/Task/managingrules.htm: at least one action, at most 10; action targets must already exist, so unknown topics and streams are 404 when Notifications or Streaming are wired). ONS needs topicId, OSS streamId, FAAS functionId. 50 live rules per tenancy (Events overview, docs.oracle.com/en-us/iaas/Content/Events/Concepts/eventsoverview.htm) then 400 LimitExceeded. The rule is ACTIVE at once, INACTIVE when isEnabled is false."}
  GetRule: {wire: ok, errors: ok, state: ok, persist: n/a, note: "etag header; DELETED rules are still readable with lifecycleState DELETED."}
  ListRules: {wire: ok, errors: ok, state: ok, persist: n/a, note: "compartmentId required; bare JSON array of RuleSummary (as the SDK deserializes it); displayName and lifecycleState filters; sortBy TIME_CREATED (default, newest first), ID, DISPLAY_NAME; sortOrder; limit and opc-next-page. DELETED rules are hidden unless filtered for."}
  UpdateRule: {wire: ok, errors: ok, state: ok, persist: ok, note: "200 with the Rule body and etag. displayName, description, isEnabled, condition, actions (replaces the whole list; new action ids), tags. If-Match mismatch is 412 NoEtagMatch."}
  DeleteRule: {wire: ok, errors: ok, state: ok, persist: ok, note: "204. The rule becomes DELETED immediately and stops matching events; deleting it again is 404."}
  ChangeRuleCompartment: {wire: ok, errors: ok, state: ok, persist: ok, note: "200 without a body; target compartment validated against OCI Identity when linked."}
families:
  auth: {status: ok, note: "pkgs/ociauth verifies draft-cavage signatures for API keys registered through POST /_gopherstack/oci/keys or OCI Identity; accept-any otherwise, --oci-events-enforce-auth rejects unsigned and unknown keys."}
  error_envelope: {status: partial, note: "Errors are {code,message} with opc-request-id: InvalidParameter, MissingParameter, NotAuthenticated, NotAuthorizedOrNotFound, NoEtagMatch, LimitExceeded, CannotParseRequest (OCI API error reference, docs.oracle.com/en-us/iaas/Content/API/References/apierrors.htm)."}
  condition: {status: partial, note: "Matching Events with Filters (docs.oracle.com/en-us/iaas/Content/Events/Concepts/filterevents.htm): the condition is a JSON object string; {} matches every event; fields not mentioned are ignored; a listed field must exist in the event with the same nesting; arrays match when any value matches; separate fields combine with AND; * is a wildcard in values only (start, middle or end), a lone * matches any value but not null. Rejected at create/update with 400 InvalidParameter: invalid JSON, non-object, trailing data, empty arrays, null, nested arrays or objects inside arrays, * in a field name."}
  event_envelope: {status: partial, note: "Events carry eventType, cloudEventsVersion 0.1, eventTypeVersion 2.0, source, eventTime, contentType application/json, eventID (UUID), extensions.compartmentId and data {compartmentId, resourceName, resourceId, availabilityDomain, additionalDetails}, shaped after the examples in Services that Produce Events (docs.oracle.com/en-us/iaas/Content/Events/Reference/eventsproducers.htm). The task brief said CloudEvents 1.0; the documented examples say 0.1, so 0.1 is emitted. data.compartmentName is omitted: the emulator does not resolve names."}
  producers: {status: partial, note: "Emitted through narrow sink hooks wired in internal/app. Object Storage (only for buckets with objectEventsEnabled, set on create or update bucket): com.oraclecloud.objectstorage.createobject (new name), updateobject (overwrite), deleteobject, from PutObject, CommitUploadedParts, CopyObject destination and DeleteObject/BatchDeleteObjects; additionalDetails eTag, namespace, archivalState (null), bucketName, bucketId; resourceId empty and availabilityDomain all as in the documented example. Functions: com.oraclecloud.functions.createapplication, deleteapplication, createfunction, deletefunction (resourceName, resourceId). Event type names are from the Services that Produce Events page."}
  scope: {status: partial, note: "A rule matches events from its compartment and child compartments (managingrules.htm); nesting comes from OCI Identity when linked, otherwise only the exact compartment matches. The tenancy root rule matches everything."}
  delivery: {status: partial, note: "Each matching enabled rule delivers to each enabled action once, on a goroutine: ONS publishes the event JSON as a JSON message to the topic through ocinotifications (its own subscription retry then applies), OSS appends the event JSON as one message (no key) to the stream through ocistreaming, FAAS invokes the function with the event JSON as body and content-type application/json through ocifunctions (a non-2xx status is a failure). Events does no retry of its own: every attempt is recorded in an in-memory log of the last 1000 deliveries (PENDING, DELIVERED, FAILED with error), readable at GET /_gopherstack/oci/events/deliveries on the Events port, and a failed delivery is not repeated. The log is not persisted."}
  lifecycle: {status: partial, note: "Rules change state immediately (no CREATING/UPDATING window); the injectable clock only stamps timeCreated and delivery records."}
  routing_isolation: {status: ok, note: "Own http.Server bound in StartWorker to --oci-events-port / OCI_EVENTS_PORT (default 8164); never on the shared AWS router; cli.go reserves the port in the shared pool."}
  observability: {status: ok, note: "telemetry.WrapEchoHandler feeds ExtractOperation/ExtractResource; one lockmetrics.RWMutex guards all state."}
items_still_open:
  - "Event producers cover Object Storage objects and buckets and Functions applications and functions (create, update, delete, changeapplicationcompartment). Other services emit nothing, including NoSQL, whose event names were not found in a reachable primary source; Object Storage RenameObject is not in the producer reference's object event list, so it emits nothing."
  - "IAM policy checks, resource principals and instance principals are not applied; only API-key signatures are verified. systemTags are never set. The dashboard has no OCI Events page."
---

## 2026-11-13

- Object Storage bucket events (createbucket, updatebucket, deletebucket, buckets emit regardless of objectEventsEnabled) and Functions updateapplication, updatefunction and changeapplicationcompartment now emit (Content/Events/Reference/eventsproducers.htm). Envelopes carry data.compartmentName (OCI Identity) and, for buckets, data.freeFormTags and data.definedTags, so filters on them match (the Functions examples on that page show no tags).
- The 50-rule tenancy limit and 10 actions per rule are confirmed (Content/Events/Concepts/eventsoverview.htm "Limits on Events Resources", Task/managingrules.htm); 400 LimitExceeded is listed in Content/API/References/apierrors.htm.

## Primary-source checks (2026-11-13)
- ocievents: filterevents.htm documents the condition matching the emulator implements (arrays, wildcards, null handling).

## Emulator choices where the vendor is silent

- Delivery is best effort and unordered across events with no retry on Events' side; eventsoverview.htm and managingrules.htm state no at-least-once or retry behaviour. Delivery to ONS, OSS and FAAS in other compartments is not restricted.

- Condition matching: case-sensitive value comparison, numbers and booleans compared by their text form, unknown top-level condition keys accepted and matched against the whole envelope, no rejection of conditions that can never match, and a rule displayName limit of 255 with no uniqueness rule. filterevents.htm documents arrays, wildcards and null handling only.

- Rule and action resources: eventrule and eventaction OCID prefixes, rules going ACTIVE with no CREATING state (the SDK enum has CREATING and UPDATING), 404 for a missing action target, an empty lifecycleMessage and DELETE answering 204 are emulator choices; eventsoverview.htm, filterevents.htm and the events SDK comments give enums only.
