# DAX Data-Plane Emulation

This document describes gopherstack's emulation of the Amazon DAX **data plane** —
the binary wire protocol that the real DAX SDKs (`aws-dax-go` v1 and
`aws-dax-go-v2`) use for item operations. It is the implementation behind
`services/dax/dataplane`.

## Why a separate listener exists

DAX item operations (GetItem, PutItem, Query, ...) do **not** travel over HTTP.
The control plane (`CreateCluster`, `DescribeClusters`, ... under the
`AmazonDAXV3.*` HTTP target) is the only part the SDK sends to an HTTP endpoint.
For item traffic the SDK opens a raw TCP (optionally TLS) socket to the cluster
endpoint and exchanges CBOR-encoded, method-ID-framed messages. As a result, the
real DAX SDK never reaches gopherstack's HTTP handler for data-plane calls, which
is why this was the last open `docs/history/parity.md` item.

DAX is a write-through cache in front of DynamoDB. For emulation, the cache is a
pass-through: the listener decodes a request, delegates to the existing
gopherstack DynamoDB backend (`services/dynamodb.InMemoryDB`), and encodes the
DynamoDB result back into the DAX wire format. In the app the data plane
uses the same DynamoDB backend as the DynamoDB API (`Handler.SetDynamoDBBackend`),
scoped to the DAX region, so both clients see the same tables; deleting a cluster
never touches them. A standalone handler falls back to a private store, which is
not persisted. The only cache is the opt-in item cache described below.

## Running in a container

After connecting, the DAX client calls `Endpoints` and then dials the address the
server advertises, not the one it was configured with. aws-dax-go dials
`net.IP(address):port` and ignores the hostname field, so the server resolves the
advertised host to an IP before answering. By default it advertises its own bind
address (wildcards become `127.0.0.1`) and port, which only works when the
container publishes `8111:8111` and the client runs on the same host.

Otherwise set the advertised endpoint:

- `--dax-advertise-port` / `DAX_ADVERTISE_PORT`: the host port the container's
  data-plane port is published on.
- `--dax-advertise-host` / `DAX_ADVERTISE_HOST`: an IP the client can reach, or a
  name the emulator itself can resolve to one. The emulator resolves it, so a
  compose service name resolves to a container-network IP that is not reachable
  from the host; use an IP in that case.
- `--dax-listen-addr` / `DAX_LISTEN_ADDR`: change the bind address (default `:8111`).

When either advertise setting is set, `DescribeClusters` also reports it in
`ClusterDiscoveryEndpoint` and the node endpoints, so "DescribeClusters, then dial
`ClusterDiscoveryEndpoint`" works. Unset, those fields keep their AWS-shaped
synthetic values.

### Random mapped ports

A published port the caller does not choose (testcontainers) cannot be handled by
the server. The connection carries no hint of the address the client dialed, and
the server only sees its in-container local address, never the host-side mapping.
Both clients consume the `Endpoints` answer the same way: the seed connection is
used only for discovery and then closed, and every request goes to an advertised
node. Verified on v1.2.15 and v2 v1.0.3:

| Endpoints answer | Client behaviour |
| --- | --- |
| empty list | `New` succeeds, every call fails with "no routes found" (v1: `ServiceUnavailable`) |
| error | same; the seed is never used as a node |
| entry the client cannot dial | routes exist, each call fails on the dial; no fallback to the seed |

So no answer keeps a client on its seed, and the choices are:

1. A fixed host port: publish `P:8111` and set `DAX_ADVERTISE_PORT=P`.
2. Override the client dialer (the same knob in both libraries, also used for
   `daxs://` via `SecureDialContext`), so every dial, discovery included, goes to
   the mapped address:

   ```go
   hostPort := net.JoinHostPort(host, mappedPort)
   cfg := daxv2.NewConfig(awsCfg, "dax://"+hostPort)
   cfg.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
       return (&net.Dialer{}).DialContext(ctx, network, hostPort)
   }
   client, err := daxv2.New(cfg)
   ```

   For v1 set the same `DialContext` field on `daxgo.DefaultConfig()` (`HostPorts`
   holds the seed).

`test/integration/dax_dataplane_test.go` uses the dialer override because the
container's port is mapped at random.

## Protocol, as reverse-engineered from `amazon-dax-go`

### Transport framing

CBOR (RFC 7049) is the entire wire encoding. Our codec
(`dataplane/cbor.go`) is a self-contained re-implementation of
`github.com/aws/aws-dax-go/dax/internal/cbor`, so the runtime has no third-party
dependency. (`aws-dax-go` and `aws-dax-go-v2` are **test-only** dependencies,
used to drive the tests.) The two clients speak the same wire protocol:
handshake, authorizeConnection, method ids, optional-parameter ordinals and error
arrays are identical; only the user agent string and the Go-side types differ.

### Connection handshake

On connect the client writes, in order:

1. the magic CBOR string `"J7yne5G"`
2. a CBOR int `0` (layering)
3. a CBOR string session id
4. a CBOR map of header key/values (e.g. `{"UserAgent": "..."}`)
5. a CBOR int `0` (client mode)

The server consumes this preamble and then serves request frames.

### Request framing

Each call is `[serviceId:int=1, methodId:int, ...args]`. The client pipelines an
`authorizeConnection` call (method `1489122155`) ahead of the real method on the
same flush; the server consumes and accepts the auth args (any credentials are
accepted) and then reads the following real method frame. A single response
covers both.

Method IDs implemented:

| Method                | ID            | Purpose                              |
| --------------------- | ------------- | ------------------------------------ |
| authorizeConnection   | `1489122155`  | SigV4 auth (identity recorded per connection; IAM-checked under `--enforce-iam`) |
| endpoints             | `455855874`   | Cluster discovery / health check     |
| defineKeySchema       | `-742646399`  | Table key schema lookup              |
| defineAttributeListId | `-1230579644` | Register an ordered attr-name list   |
| defineAttributeList   | `670678385`   | Resolve an attr-list id to names     |
| GetItem               | `263244906`   | Implemented (delegates to DynamoDB)  |
| PutItem               | `-2106490455` | Implemented                          |
| DeleteItem            | `1013539361`  | Implemented                          |
| BatchGetItem          | `-697851100`  | Implemented                          |
| BatchWriteItem        | `116217951`   | Implemented                          |
| UpdateItem            | `1425579023`  | Implemented (expr blob + UPDATED_*)  |
| Query                 | `-931250863`  | Implemented (key/filter/projection)  |
| Scan                  | `-1875390620` | Implemented (filter/projection)      |
| TransactWriteItems    | `-1160037738` | Implemented (multi-section framing)  |
| TransactGetItems      | `1866287579`  | Implemented (multi-section framing)  |

### Response framing

Every response begins with a CBOR **error array**: empty (`[]`) means success,
non-empty carries `[codes...]`, message, and a `[requestId, errorCode,
statusCode]` info array. On success the operation-specific body follows.

### Item encoding specifics

- **Keys** are encoded as an opaque CBOR byte string. For a single hash key the
  bytes are the raw value (S/B) or a CBOR number (N). For a compound key the
  hash is CBOR-encoded and the range component is appended raw (S/B) or as a
  lexicographic decimal (N). `dataplane/itemkey.go` reverses this using the
  table's key schema (fetched via the DynamoDB backend's `DescribeTable`); the
  numeric range-key lexdecimal codec lives in `dataplane/lexdecimal.go`.
- **Expressions** (UpdateExpression / ConditionExpression /
  KeyConditionExpression / FilterExpression) arrive as a pre-parsed CBOR
  s-expression blob produced by the DAX client's expression parser, not as
  strings. `dataplane/expression.go` decodes that blob back into a DynamoDB
  expression string plus `ExpressionAttribute{Names,Values}`, which is then
  handed to the backend's normal expression-parsing path.
- **Non-key attributes** are sent as a byte-wrapped `[attrListId, values...]`
  payload, where `attrListId` references a previously registered, sorted list of
  attribute names. The server maintains the id<->names mapping
  (`dataplane/control.go`).
- **AttributeValues** map directly to AWS SDK v2 `types.AttributeValue`
  (`dataplane/attrval.go`): strings, numbers (int / big.Int / CBOR tag-4
  decimal), binary, bool, null, string/number/binary sets (CBOR tags
  3321/3322/3323), lists, and maps.
- **Projected attributes** (a `ProjectionExpression` on Query/Scan/GetItem/BatchGetItem, or
  `ReturnValues=UPDATED_*` on UpdateItem) use a distinct response sub-protocol
  (`dataplane/projection.go`). The server decodes the projection's pre-parsed
  blob into the same ordered document paths the client builds via
  `buildProjectionOrdinals`, resolves each path against the backend's returned
  item, and emits the ordinal-keyed shape the client expects: a bare
  `{ordinal: value}` map per item for Query/Scan/GetItem (`decodeProjection`) and per projected
  BatchGetItem table (an array of such maps, no key frames), or
  a byte-wrapped `[attrListId, {ordinal: value}]` payload for UpdateItem
  UPDATED_* (`decodeAttributeProjection`). Paths that do not resolve in the item
  are omitted, matching the real service.
- **Transactions** (`dataplane/transact.go`) arrive not as a per-item frame but
  as parallel arrays — operations / tableNames / keys / values /
  conditionExpressions / updateExpressions for writes; tableNames / keys /
  projectionExpressions for reads — exactly as `encodeTransactWriteItemsInput` /
  `encodeTransactGetItemsInput` emit them. The server rebuilds the SDK
  `TransactItems` (Put / Update / Delete / ConditionCheck for writes; Get for
  reads) and delegates to the backend's transaction path, so atomicity, the
  duplicate-item check, and condition-check rollback come from the real
  DynamoDB emulation. Responses are the multi-section
  `[returnValues, consumedCapacity, itemCollectionMetrics]` (write) and
  `[responses, consumedCapacity]` (read) shapes the client decodes.

## What works end to end

Verified with the **real `amazon-dax-go` client** in
`services/dax/dataplane_integration_test.go`:

- the full handshake + auth + `defineKeySchema` + `defineAttributeListId` flow,
- **PutItem -> GetItem** round-trip (string, number, bool attributes),
- **GetItem** of a missing key (returns an empty item),
- **DeleteItem** followed by a GetItem that no longer finds the item,
- **UpdateItem** with a `SET` UpdateExpression and expression attribute
  values/names, including `ReturnValues=ALL_NEW`,
- **Query** with a `KeyConditionExpression` over a numeric range key, with and
  without an additional `FilterExpression`,
- **Query / Scan** with a `ProjectionExpression` (including an
  `ExpressionAttributeNames` substitution), returning only the projected
  attributes via the projection response sub-protocol,
- **UpdateItem** with `ReturnValues=UPDATED_NEW` and `UPDATED_OLD` (in addition
  to `ALL_NEW`/`ALL_OLD`/`NONE`), returning the touched attributes,
- **Scan** with a `FilterExpression`,
- **TransactWriteItems** (Put + Update) followed by **TransactGetItems**, a
  TransactGetItems with a per-item `ProjectionExpression`, and a
  TransactWriteItems whose `ConditionCheck` fails (verifying the whole
  transaction is rolled back),
- a **numeric (N) range-key** round-trip across a hash+range table (negative,
  zero, integer and fractional sort keys), exercising the lexdecimal codec.

`BatchGetItem` and `BatchWriteItem` are implemented and decode/delegate using the
same key + attribute machinery. Protocol-level encode/decode is unit-tested in
`dataplane/codec_test.go`; the expression-blob decoder, the projection ordinal
decoder/resolver, the transact response writers, and the lexdecimal range-key
codec have dedicated unit tests in `dataplane/expression_test.go`,
`dataplane/transact_test.go` and `dataplane/lexdecimal_test.go`.

## Known gaps (honest status)

The full item read/write path — GetItem, PutItem, DeleteItem, BatchGetItem,
BatchWriteItem, **UpdateItem (including `UPDATED_OLD`/`UPDATED_NEW`), Query and
Scan (including `ProjectionExpression`)** — and the **TransactWriteItems /
TransactGetItems** transaction operations now work end to end against the real
client, including the pre-parsed expression sub-protocol, the ordinal-keyed
projection response sub-protocol, and numeric range keys. There are no remaining
data-plane operations served as `UnknownOperation`.

The remaining gaps are intentional emulator simplifications, not protocol
omissions:

1. **TLS / SigV4 verification.** The listener speaks plain TCP and never verifies
   the SigV4 signature (callers are identified by access key id, as on the HTTP
   path). `daxs://` (encrypted) endpoints are not served.
2. **ConsumedCapacity / ItemCollectionMetrics.** Responses report empty/zero
   values rather than computed capacity. (For transactions the client decodes
   these as empty arrays / an empty map, which is accepted.)

### Test-harness note

`aws-dax-go` (v1) parses expressions with the old ANTLR Go runtime, whose shared
ATN/DFA caches are not goroutine-safe, so expression-bearing v1 tests run
sequentially and `paralleltest` is excluded for those files in `.golangci.yml`.
`aws-dax-go-v2` uses `antlr4-go` and its tests run in parallel under `-race`.
The listener itself is concurrency-safe.

## IAM enforcement

Off by default: any credentials are accepted. With `--enforce-iam` (or `--iam-audit`) the
listener authorizes every call except `Endpoints`, using the HTTP path's engine
(`iam.KeyAuthorizer`: identity and boundary policies, SCP/RCP) with the access key id from
`authorizeConnection` stored per connection. Rule: the caller needs `dax:<Operation>`
(`GetItem`, `PutItem`, `UpdateItem`, `DeleteItem`, `Query`, `Scan`, `BatchGetItem`,
`BatchWriteItem`, `ConditionCheckItem`; transaction items map to their per-item action)
allowed on at least one cluster ARN (`arn:aws:dax:<region>:<account>:cache/<name>`) of the
listener's region; no cluster is denied. A caller no identity resolves for (a dummy key such as
`test`/`test`, or a connection that never sent `authorizeConnection`) is decided exactly as the
HTTP middleware decides it (`iam.unresolvedCallerAllowed`, shared): it passes, unless the
context names a non-default account (a 12-digit access key other than the default account),
which is denied. `aws:SourceIp` is the connection's remote IP. The cluster
service role's dynamodb permissions are not evaluated. A caller holding no dax action gets
the access-denied error and the connection is closed; a caller denied one operation gets the
error on that call and keeps the connection. Wire error: codes `[4, 23, 31, 33]`,
`AccessDeniedException`, status 400 (aws-dax-go surfaces it as an `Unknown` request failure
with the message). Peer-region clusters keep AWS-shaped endpoints: the listener serves only
the home region.

A caller admitted with at least one dax action can still learn whether a table exists and its key
schema: `DefineKeySchema` and table-lookup errors are not gated per action.

Under `--iam-audit` the data plane evaluates every call, records it in the IAM Policy Stream and
logs "IAM audit: request would be denied", but never denies (as on the HTTP path).

## Item cache

Off by default, so a plain setup never serves stale items; this deviates from AWS on purpose,
where `default.dax1.0` has `record-ttl-millis=300000`. It is active only while a live cluster
uses a custom parameter group whose `record-ttl-millis` was set above zero with
`UpdateParameterGroup` (`ParameterGroup.ExplicitParameters`; `ResetParameterGroup` clears it).
A listener serves every cluster of the region and connections name no cluster, so the smallest
such value governs. The TTL is read on every request, so parameter changes apply immediately
(AWS wants a node reboot) and turning it off drops the cache.

- Key is table plus primary key (length-prefixed). An eventually consistent GetItem or
  BatchGetItem (per key) fills it, a missing item as a negative entry; a hit is served after the
  same IAM check a backend call would face.
- `ConsistentRead: true` reads the table and neither reads nor fills the cache.
- Writes through DAX update the entry and restart its TTL: PutItem, BatchWriteItem and
  transactional puts store the written item, deletes store a negative entry, UpdateItem and
  transactional updates re-read the item with a consistent read (their result lacks the full item;
  AWS does the same for transactions). A failed write leaves the entry alone.
- Writes straight to DynamoDB do not touch it, so reads stay stale until the TTL passes.
- Entries carry the table's id and creation time, so a deleted and recreated table starts empty
  and a negative entry never masks a new table.
- LRU bound of 10000 entries; contents are not persisted. Query and Scan are always pass-through
  (`query-ttl-millis` is not modelled as a cache).
- The clock is injectable (`Server.SetClock`) so tests advance time without sleeping.

## Lifecycle wiring

`services/dax/dataplane_server.go` attaches the listener to the DAX `Handler`.
The provider enables it on `:8111` (the port `DescribeClusters` reports), and the
listener starts via the `service.BackgroundWorker` `StartWorker` hook and stops
via the `service.Shutdowner` `Shutdown` hook. Tests bind `127.0.0.1:0` for an
ephemeral port.
