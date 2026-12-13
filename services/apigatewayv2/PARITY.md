---
service: apigatewayv2
sdk_module: aws-sdk-go-v2/service/apigatewayv2@v1.47.1
last_audit_commit: 22b4f068c
last_audit_date: 2026-10-11
overall: A            # 2026-09-11 (gopherstack-mven, required-OUTPUT-member sweep, apigatewayv2
                       # 2026-10-09 realism pass: error messages no longer repeat the exception name ("BadRequestException: ..."); 404
                       # bodies say "Invalid API identifier specified <acct>:<id>" / "Invalid <Resource> identifier specified <id>"
                       # instead of "Not Found"; CreateStage enforces the documented stage-name charset/length; CreateIntegration
                       # rejects a PayloadFormatVersion other than 1.0/2.0.
                       # nested-candidate batch): hand-verified the 31 apigatewayv2 candidates
                       # from zero_nested_candidates.json (RoutingRule/List*/Portal family).
                       # Most were false positives (Create* client-side-validates the required
                       # nested member, Update* never clears it -- RoutingRule.Actions[].InvokeApi,
                       # DomainName/Api/Authorizer/Model/RouteResponse/Route/Stage/VpcLink List
                       # items, CreateProductPage's DisplayContent, which unlike
                       # ProductRestEndpointPage's shares one symmetric types.DisplayContent shape
                       # for both request and response). GetPortal/UpdatePortal.Preview remains the
                       # already-disclosed unmodeled gap (see gaps below, confirmed still accurate).
                       # Five real fixes: (1) CreateProductRestEndpointPage echoed the raw request
                       # map (None/Overrides union, types.go:521) verbatim as the response
                       # DisplayContent, but the real response type is the DIFFERENTLY-SHAPED
                       # EndpointDisplayContentResponse (types.go:534, Endpoint required, server-
                       # synthesized from RestEndpointIdentifier unless overrides.endpoint replaces
                       # it) -- Endpoint was always absent. Fixed via renderEndpointDisplayContent
                       # (portals.go), applied at Create and Update. (2) ProductRestEndpointPageArn/
                       # Status/TryItState/top-level Endpoint (ProductRestEndpointPageSummaryNoBody,
                       # types.go:1096-1126, used by ListProductRestEndpointPages) were never
                       # modeled at all; TryItState is also a real, silently-dropped Create/Update
                       # input member. Added all four (Status defaults AVAILABLE -- this backend
                       # creates/updates synchronously; TryItState defaults ENABLED when the client
                       # omits it). (3) ProductPageArn/PageTitle (ProductPageSummaryNoBody,
                       # types.go:1075/1080, used by ListProductPages) were likewise never modeled;
                       # PageTitle mirrors DisplayContent's "title" key. (4) Portal.
                       # IncludedPortalProductArns had `omitempty` despite being required on
                       # PortalSummary (types.go:985, ListPortals) -- optional on CreatePortalInput,
                       # so a portal created with none went through Go's slice-omitempty (which
                       # drops on len==0, unlike a nil *pointer*) and silently dropped the required
                       # key. (5) Same class: PortalProduct.Description, required on
                       # PortalProductSummary (types.go:941, ListPortalProducts) but optional on
                       # CreatePortalProductInput. All five proven via wire_field_fixes_respsweep_test.go
                       # and an updated TestCreateProductRestEndpointPage_DisplayContent (its prior
                       # assertion on a "title" key was itself wrong -- that key never existed on
                       # the real EndpointDisplayContentResponse shape). productPageSnapshot/
                       # productREPageSnapshot (persistence.go) extended with the new fields so they
                       # survive a snapshot round trip; Portal/PortalProduct themselves remain
                       # ENTIRELY UNPERSISTED (b.portals/b.portalProducts have no snapshot DTO at
                       # all, pre-existing and out of this pass's scope -- newly disclosed, see
                       # gaps).
                       # ---- prior pass's note follows ----
                       # 2026-09-08 (gopherstack-wsvb, P1): enforceRouteThrottle/enforceRouteAuth
                       # (http_proxy.go) and enforceIAMAuth/enforceRequestAuthorizer/
                       # finishAuthDecision (authorizers.go) rejected a request by writing its
                       # 429/401/403 via writeErr and returning that call's result -- c.JSON
                       # returns nil after a successful write, so applyRouteControls' and
                       # handleHTTPAPIProxy's "if ctrlErr != nil" checks never fired and a
                       # throttled or unauthorized (JWT/CUSTOM/AWS_IAM) request was forwarded to
                       # the real integration anyway, even though the client already received a
                       # 429/401/403. Same class as elasticache (gopherstack-8haq) and pinpoint
                       # (gopherstack-246v). Fixed with the pinpoint raw-unwritten-error pattern:
                       # every enforce* helper in the chain now returns one of a small set of
                       # unwritten sentinel errors (errRoute{Unauthorized,Forbidden,ExplicitDeny,
                       # MissingAuthToken,AuthConfigInvalid}, errors.go), and a single new
                       # writeRouteControlRejection maps and writes the response exactly once, at
                       # handleHTTPAPIProxy -- no sentinel-plus-inline-write shape (elasticache's
                       # errResponseWritten) was introduced; the fan-out didn't warrant it.
                       # enforceRouteThrottle's fail-open default branch (an unexpected backend
                       # error still returns nil, allowing the request) is preserved unchanged --
                       # a separate, deliberate design decision, not part of this bug. New and
                       # strengthened tests prove the integration was NOT invoked, not just that
                       # the right status code came back -- a status-only assertion passes against
                       # this bug, since c.JSON's first WriteHeader call wins the response and the
                       # integration's later write only corrupts the body underneath it. Covers
                       # every write site in the chain: route throttled
                       # (TestHTTPAPIProxy_RouteThrottle_TooManyRequests, strengthened), JWT
                       # authorizer missing (new
                       # TestHTTPAPIProxy_JWTAuthorizerMissing_DoesNotInvokeIntegration), JWT
                       # validation failure (TestHTTPAPIProxy_JWTAuthorizer, strengthened),
                       # AWS_IAM unsigned request (TestRouteAuth_AWSIAM, strengthened), and the
                       # CUSTOM/REQUEST authorizer paths found to share the same shape: missing
                       # authorizerId, missing identity source, and explicit/implicit deny in both
                       # the simple-response and IAM-policy-response shapes (all in
                       # handler_authorizers_test.go, strengthened). See Notes.
                       # ---- prior pass's note follows ----
                       # route-throttle enforcement pass (this pass, 2026-09-06, gopherstack-dv44).
                       # RouteSettings/DefaultRouteSettings.Throttling{Rate,Burst}Limit were
                       # stored (CreateStage/UpdateStage) and echoed back, but handleHTTPAPIProxy
                       # dispatched straight to the integration with no limiter ever consulted --
                       # a configured limit had zero effect. Fixed: a new per-(api,stage,routeKey)
                       # token-bucket limiter (throttle.go), enforced in applyRouteControls before
                       # the route authorizer (mirrors apigateway v1's gopherstack-91f2 stage-
                       # throttle-before-authorizer precedence), returning AWS's real 429
                       # TooManyRequestsException shape. RouteSettings[routeKey] fully replaces
                       # DefaultRouteSettings when present (not merged), matching v1's
                       # MethodSettings "*/*" override convention; a zero/unset
                       # ThrottlingRateLimit means unlimited, also matching v1. Bucket state is
                       # ephemeral (not persisted, like v1's usageTracker) and is evicted on
                       # DeleteStage, DeleteAPI (cascade), DeleteRoute, and UpdateRoute route-key
                       # rename, closing the same ghost-row class v1 closed for DeleteStage.
                       # ---- prior pass's note follows ----
                       # data-plane sweep pass (2026-09-04, gopherstack-vli). Focused
                       # on the data plane (handleProxy/handleHTTPAPIProxy/invokeWSRoute), not
                       # re-covered here: control-plane wire-shape/pagination/leak ground already
                       # swept by prior passes below. Found and fixed three real bugs: (1)
                       # handleProxy never checked the URL's stage-name segment against the
                       # backend at all -- any string, including a stage that was never created
                       # via CreateStage, routed straight through to the live route/integration
                       # (proxy.go); now gated with a GetStage check returning 404 before protocol
                       # dispatch, closing this for both HTTP and WebSocket APIs. (2)
                       # CreateIntegration/UpdateIntegration accepted AWS/HTTP/MOCK integration
                       # types on HTTP-protocol APIs with no protocol check at all, even though
                       # api_op_CreateIntegration.go's IntegrationType doc comment states each of
                       # those three is "Supported only for WebSocket APIs" -- an HTTP API could
                       # accept e.g. MOCK at CreateIntegration time and only fail opaquely (500)
                       # at invoke time; now rejected with BadRequestException at Create/Update.
                       # (3) invokeWSRoute (WebSocket data plane) recognized only AWS_PROXY and
                       # rejected every other integration type with ErrUnsupportedType --
                       # including MOCK, a genuinely valid WebSocket integration type whose SDK
                       # doc comment says it is "a 'loopback' endpoint without invoking any
                       # backend"; a $connect route on a MOCK integration therefore always failed
                       # with 403 Forbidden. Now MOCK short-circuits to success without invoking
                       # anything, matching the doc verbatim. See Notes #16-18 and the per-
                       # integration-type verdict table in the audit report. Deliberately NOT
                       # fixed (see gaps): a stage only gates on *existing*, not on ever having
                       # been deployed (DeploymentId != "") or on serving a point-in-time
                       # snapshot rather than the API's live current config -- see gaps for why.
                       # ---- prior pass's note follows ----
                       # write-only-state sweep pass (2026-08-28). Existing
                       # wire_field_fixes_test.go (ListRoutingRules wrapper key, Portal
                       # PublishStatus) was a PARTIAL prior pass, not a finished one -- per this
                       # campaign's protocol, treated as a signal to dig deeper rather than skip.
                       # Ran the write-only-state method (what does each backend persist, what real
                       # op reads it back) across the Api/Stage/Route/Integration/Authorizer/
                       # Deployment/DomainName/VpcLink/RoutingRule families. Found one real bug:
                       # UpdateAuthorizer's AuthorizerResultTtlInSeconds/EnableSimpleResponses were
                       # plain int32/bool with a truthy/nonzero guard (not *int32/*bool like the
                       # real SDK), so a client's documented way to explicitly disable caching
                       # (TTL=0) or simple responses (false) was silently dropped -- fixed, see
                       # UpdateAuthorizer row and Notes. enumcheck: 0 findings in this service.
                       # apigatewayv2 is REST-shaped (path-bound members via echo routes in
                       # handler.go, e.g. /v2/apis/{apiId}/authorizers/{authorizerId}), confirmed
                       # against the vendored SDK's httpBindingEncoder-based serializers.go/
                       # api_op_*.go for the ops this pass touched. Did not re-verify every op in
                       # this large service (24k lines) -- see gaps for scope not reached.
                       # ---- query/header-to-non-string-field sweep (this pass, 2026-08-29) ----
                       # Hunted for query/header values fed into a non-string Go field without
                       # conversion (the apigateway-v1 Limit-into-JSON-body class). No merging
                       # pattern here (nothing merges query values into the JSON body) and no
                       # hard-fail found. Inventoried every non-string query/header/path member
                       # across all 103 ops: MaxResults is *string on every Get*/List sibling
                       # except ListRoutingRules (*int32, serializers.go:6988) -- all correctly
                       # parsed via apigwPaginationParams/strconv. Found and fixed two inert
                       # (SILENT) params: ExportApi's IncludeExtensions (*bool) and
                       # ListRoutingRules' MaxResults/NextToken were declared but never read. See
                       # ExportApi/ListRoutingRules rows.
                       # ---- prior pass's note follows ----
                       # gopherstack-0xs7 follow-up pass. Verified against live code (not
                       # PARITY.md prose) that gopherstack-e81/2tx/jni0 were all still genuinely
                       # open, then closed the real parts of each: RoutingRule Actions/Conditions
                       # are now typed unions (gopherstack-e81, see Notes #12); UpdateRoute now
                       # blocks route-key changes and UpdateStage blocks all changes on
                       # quick-create-managed resources (gopherstack-2tx, partial -- see gaps);
                       # ImportApi/ReimportApi now read+validate basepath/failOnWarnings and
                       # implement basepath=prepend (gopherstack-jni0, partial -- see gaps). Also
                       # swept for and fixed three "state mutated before validation" bugs
                       # (UpdateRoute, UpdateAPI, UpdateDomainName -- see Notes #13) and two
                       # under-validated RoutingRule inputs (priority range, action/condition
                       # required sub-fields and API/stage FK existence). Portal/PortalProduct/
                       # ProductPage/ProductRestEndpointPage family re-counted against botocore:
                       # 26 operations (31 including RoutingRule's 5), all 26 already implemented
                       # with real backend state (not stubs) -- the family is NOT the large
                       # unmodelled surface a prior pass's note speculated it might be.
                       # ---- prior pass's note follows ----
                       # re-audit pass (parity-3 campaign). The previously recorded
                       # last_audit_commit (d6fae6df) was a ledger bug, not a valid baseline: that
                       # commit's own message is "parity(apigateway): ..." and its diffstat touches
                       # only services/apigateway (the v1 REST API service), never
                       # services/apigatewayv2 -- it was almost certainly pasted from the wrong
                       # session. The real predecessor commit (the one that last wrote this file)
                       # is efc42cbc4 ("Parity 4"), confirmed via `git log -- services/apigatewayv2/
                       # PARITY.md`; corrected here. Diffing efc42cbc4..HEAD showed zero local drift
                       # to apigatewayv2/*.go (the two intervening commits touching this repo were a
                       # docs/gendocs rewrite and a pure-reorg refactor of *other* services), same
                       # pinned SDK version. Independent field-diff of the in-scope surface (Apis,
                       # Stages, Routes, Integrations (+responses), RouteResponses, Authorizers,
                       # Deployments, DomainNames (+ApiMappings), VpcLinks, Models, ExportApi, Tags)
                       # against aws-sdk-go-v2/service/apigatewayv2@v1.33.7/types/types.go and the
                       # per-op api_op_*.go input/output structs turned up five more genuinely
                       # missing wire fields the prior pass's field-diff missed (Integration.
                       # CredentialsArn, Api.IpAddressType, CreateApi/UpdateApi's quick-create-only
                       # CredentialsArn, Api.ImportInfo/Warnings, DomainName.RoutingMode) plus a real
                       # fix for the previously-deferred authorizerCache leak (bd gopherstack-wmh,
                       # now closed) and a newly-found ImportApi/ReimportApi query-param gap (bd
                       # gopherstack-jni0, deferred -- see gaps). All fixed for real except the
                       # newly-filed gap. RoutingRule wire:partial rows, the quick-create
                       # immutability gap (gopherstack-2tx), and the Portal/PortalProduct family
                       # (out of this pass's declared scope, per the task's op list) were
                       # re-confirmed as still accurate/deliberately out of scope, not re-touched.
                       # ---- sort-totality sweep, Class F/G (this pass, 2026-08-30) ----
                       # Reviewed every sort.Slice call site across every paginated listing in this
                       # service (apis/api_mappings/api_models/authorizers/deployments/domain_names
                       # incl. RoutingRules/integrations/integration_responses/routes/
                       # route_responses/portals/portal_products/stages/vpc_links). Every one sorts
                       # on that resource's own real unique ID (APIID/ModelID/APIMappingID/
                       # AuthorizerID/DeploymentID/RoutingRuleID/DomainNameValue/IntegrationID/
                       # IntegrationResponseID/RouteID/RouteResponseID/PortalID/PortalProductID/
                       # StageName/VpcLinkID) -- confirmed each is that resource's primary/unique
                       # identifier, not assumed from the field name. No non-unique sort key found;
                       # no Class F bug. Confirmed no listing in this service returns two-or-more
                       # collections the API defines as one ordered sequence truncated
                       # independently -- no Class G candidate found. No code changes.
ops:
  CreateApi: {wire: fixed, errors: fixed, state: ok, persist: ok, note: "routeKey+target quick-create shortcut was entirely unimplemented -- CreateAPIInput had no such fields at all, so real quick-create requests silently created a bare API with no route/integration/stage (fixed by a prior pass, see Notes #6). This pass: ipAddressType and quick-create's credentialsArn were ALSO entirely absent from CreateAPIInput -- fixed, see Notes #8-9."}
  GetApi: {wire: fixed, errors: ok, state: ok, persist: ok, note: "Api.ipAddressType/importInfo/warnings were entirely absent -- fixed, see Notes #8"}
  GetApis: {wire: fixed, errors: ok, state: ok, persist: ok, note: "same Api shape fix as GetApi"}
  UpdateApi: {wire: fixed, errors: fixed, state: fixed, persist: ok, note: "routeKey/target (\"part of quick create\" per SDK doc comments) were also entirely absent from UpdateAPIInput (fixed by a prior pass, see Notes #6). This pass: ipAddressType and quick-create's credentialsArn were ALSO entirely absent from UpdateAPIInput -- fixed, see Notes #8-9. Also: was mutating Name/Description/etc. before validating ipAddressType and the quick-create routeKey/target/credentialsArn fields, so a rejected update could leave those partially applied -- fixed, see Notes #13."}
  DeleteApi: {wire: ok, errors: ok, state: ok, persist: ok, note: "now also purges authorizerCache entries for the API's authorizers on cascade delete -- see Notes #11"}
  ImportApi: {wire: fixed, errors: fixed, state: ok, persist: ok, note: "basepath and failOnWarnings query params (SetQuery in serializers.go, not body fields) are now read and validated instead of silently ignored; basepath=prepend now prefixes route paths with the spec's declared base path. basepath=split and failOnWarnings-triggered rollback remain unimplemented -- bd gopherstack-jni0, narrowed, see gaps. Api.importInfo/warnings shape itself is correct (Notes #8) but always empty since the emulator never generates import warnings, so failOnWarnings has no observable effect yet."}
  ReimportApi: {wire: fixed, errors: fixed, state: ok, persist: ok, note: "same basepath/failOnWarnings fix as ImportApi -- bd gopherstack-jni0, narrowed"}
  ExportApi: {wire: ok, errors: ok, state: ok, persist: ok, note: "fixed (gopherstack-h910): OutputType (required query param 'outputType', verified against validateOpExportApiInput/serializeOpHttpBindingsExportApiInput) was ignored and JSON was always returned. Now required (400 if missing/invalid) and YAML actually serializes via gopkg.in/yaml.v3 when requested. Also fixed (query/header wrapper-key sweep, this pass): IncludeExtensions (real *bool query param, api_op_ExportApi.go:52, serializers.go:3975) was never read, so AWS extension keys (x-amazon-apigateway-authtype and friends) were always emitted; now defaults true (AWS's documented default) and false strips them recursively. StageName/ExportVersion remain unwired -- StageName would need per-stage route filtering this backend's route model doesn't support (routes are API-level, not stage-scoped); ExportVersion is a cosmetic knob on the exported doc's own metadata, not state this backend tracks. Left absent rather than fabricated."}
  CreateRoute: {wire: ok, errors: ok, state: ok, persist: ok, note: "HTTP routeKey format + WS $connect/$disconnect/$default/custom validated; auth type NONE/AWS_IAM/JWT/CUSTOM enforced"}
  GetRoute: {wire: ok, errors: ok, state: ok, persist: ok}
  GetRoutes: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateRoute: {wire: ok, errors: fixed, state: fixed, persist: ok, note: "was mutating RouteKey before validating AuthorizationType, so a rejected update (bad auth type) could still leave a changed route key -- fixed by validating the whole input before mutating anything, see Notes #13. Also now rejects a route-key change on a quick-create $default route (gopherstack-2tx, see Notes #14)."}
  DeleteRoute: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateIntegration: {wire: fixed, errors: fixed, state: ok, persist: ok, note: "was missing tlsConfig, hardcoded 29000ms ceiling/default for HTTP APIs (should be 30000ms), no connectionType default/validation (fixed by a prior pass). credentialsArn was ALSO entirely absent -- fixed, see Notes #7. This pass (gopherstack-vli): AWS/HTTP/MOCK integrationType were accepted on HTTP-protocol APIs with no protocol check at all, though each is 'Supported only for WebSocket APIs' per the SDK doc comment -- fixed, see Notes #16."}
  GetIntegration: {wire: fixed, errors: ok, state: ok, persist: ok, note: "credentialsArn fix, see Notes #7"}
  GetIntegrations: {wire: fixed, errors: ok, state: ok, persist: ok, note: "same Integration shape fix as GetIntegration"}
  UpdateIntegration: {wire: fixed, errors: fixed, state: ok, persist: ok, note: "same protocol-aware timeout + connectionType validation applied (prior pass); credentialsArn fixed this pass, see Notes #7. This pass (gopherstack-vli): same AWS/HTTP/MOCK-on-HTTP-API rejection as CreateIntegration, see Notes #16."}
  DeleteIntegration: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateIntegrationResponse: {wire: ok, errors: ok, state: ok, persist: ok}
  GetIntegrationResponse: {wire: ok, errors: ok, state: ok, persist: ok}
  GetIntegrationResponses: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED 2026-08-29 (cursor-pagination sweep): GetIntegrationResponsesOutput.NextToken (declared on both input and output, apigatewayv2@v1.37.4) was never populated -- the shared nestedResponseOps.wrapList closure took only the item slice, dropping the cursor entirely. handleGetChildList now applies pkgs/page.New (via apigwPaginationParams) like every other list op in this package."}
  UpdateIntegrationResponse: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteIntegrationResponse: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateRouteResponse: {wire: ok, errors: ok, state: ok, persist: ok}
  GetRouteResponse: {wire: ok, errors: ok, state: ok, persist: ok}
  GetRouteResponses: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED 2026-08-29 (cursor-pagination sweep): same nestedResponseOps.wrapList gap as GetIntegrationResponses -- NextToken never populated. Fixed alongside it."}
  UpdateRouteResponse: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteRouteResponse: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateStage: {wire: fixed, errors: ok, state: ok, persist: ok, note: "was missing clientCertificateId (WS-only) and Tags -- fixed"}
  GetStage: {wire: fixed, errors: ok, state: ok, persist: ok}
  GetStages: {wire: fixed, errors: ok, state: ok, persist: ok}
  UpdateStage: {wire: fixed, errors: fixed, state: ok, persist: ok, note: "now rejects any modification of a quick-create $default stage (gopherstack-2tx, see Notes #14)"}
  DeleteStage: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteAccessLogSettings: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteRouteSettings: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "FIXED (2026-09-12, gopherstack-n3zi, first typed-client coverage): the sole apigatewayv2 op whose real URI embeds a RouteKey as a path label (\".../stages/{StageName}/routesettings/{RouteKey}\", apigatewayv2@v1.37.4 serializers.go:3532) rather than an opaque ID. A RouteKey routinely contains its own \"/\" (e.g. \"GET /users\"); net/http's URL parsing decodes that segment's percent-encoded \"/\" back into a literal \"/\" in Request.URL.Path before this handler's naive strings.Split(path, \"/\") ever sees it, producing one extra path segment -- the dispatch table's segment-count match always missed, so every real client's DeleteRouteSettings 404'd unconditionally for any route whose key contained a \"/\" (i.e. almost every real HTTP-API route). Fixed in pathSegments (handler.go): when the path matches .../stages/{x}/routesettings/{y...}, everything after \"routesettings\" is rejoined into one RouteKey segment before dispatch. Proven via TestRealClient_APIManagement/delete_settings_families (real aws-sdk-go-v2 client, route key \"GET /s9\")."}
  DeleteRouteRequestParameter: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteCorsConfiguration: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateDeployment: {wire: ok, errors: ok, state: fixed, persist: fixed, note: "autoDeploy interaction verified. FIXED 2026-09-06 (gopherstack-cfr1): now snapshots the API's current routes and integrations onto the created Deployment (internal-only fields, not on the wire) -- see gaps and Notes #19."}
  GetDeployment: {wire: ok, errors: ok, state: ok, persist: ok}
  GetDeployments: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateDeployment: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteDeployment: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateAuthorizer: {wire: ok, errors: ok, state: ok, persist: ok, note: "JWT issuer/audience + REQUEST identitySource/payloadFormatVersion/enableSimpleResponses/TTL all modeled and enforced on the data plane (http_proxy.go, authorizer.go)"}
  GetAuthorizer: {wire: ok, errors: ok, state: ok, persist: ok}
  GetAuthorizers: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateAuthorizer: {wire: fixed, errors: fixed, state: fixed, persist: ok, note: "write-only-state bug (gopherstack-wire-sweep, this pass): AuthorizerResultTtlInSeconds/EnableSimpleResponses were plain int32/bool (not *int32/*bool like the real SDK's UpdateAuthorizerInput, api_op_UpdateAuthorizer.go) with a truthy/nonzero guard, so a real client's documented way to disable caching (TTL=0) or simple responses (false) via Update was silently dropped, leaving the previous value forever. The Authorizer response shape also carried omitempty on both fields, which would have hidden a real 0/false value as an absent key on GetAuthorizer/ListAuthorizers -- also fixed. Round-trip test in wire_field_fixes_test.go. Follow-up sweep (this pass, wrapper-key sweep): the same != \"\" guard bug also affected the other four string fields of UpdateAuthorizerInput. Fixed three (AuthorizerURI, AuthorizerCredentialsArn, AuthorizerPayloadFormatVersion): none is required at CreateAuthorizer time (unlike Name), so a client explicitly clearing one -- e.g. dropping AuthorizerCredentialsArn to switch to resource-based Lambda permissions, per its own doc ('don't specify this parameter') -- is a legitimate state, not an error; converted to *string with a nil check. Response side (Authorizer.AuthorizerURI/AuthorizerCredentialsArn/AuthorizerPayloadFormatVersion, models.go) intentionally kept omitempty, unlike TTL/EnableSimpleResponses above -- these three are commonly N/A altogether (e.g. a JWT authorizer never sets AuthorizerURI at all), and stripping omitempty would put spurious empty keys on the common case rather than only the rare explicit-clear case. Left Name unfixed as a silent-ignore: unlike the other three, Name IS required at CreateAuthorizer ('This member is required'), so no authorizer has a valid empty-Name state -- converted to *string too, but an explicit empty value is now rejected with a BadRequestException (fixed handleUpdate's generic error mapping in handler.go, which had never routed ErrBadRequest to 400 for any Update op, to make this correct) instead of either silently ignored or silently applied. Round-trip tests: wire_field_fixes_test.go (TestUpdateAuthorizer_URICredentialsAndPayloadVersionCanBeCleared, TestUpdateAuthorizer_EmptyNameRejected)."}
  DeleteAuthorizer: {wire: ok, errors: ok, state: ok, persist: ok, note: "now purges authorizerCache entries for this authorizer -- see Notes #11 (bd gopherstack-wmh, closed)"}
  ResetAuthorizersCache: {wire: ok, errors: ok, state: ok, persist: n/a, note: "cache is in-memory only by design"}
  CreateModel: {wire: ok, errors: ok, state: ok, persist: ok}
  GetModel: {wire: ok, errors: ok, state: ok, persist: ok}
  GetModels: {wire: ok, errors: ok, state: ok, persist: ok}
  GetModelTemplate: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateModel: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteModel: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateDomainName: {wire: fixed, errors: ok, state: ok, persist: ok, note: "was missing mutualTlsAuthentication and domainNameArn (fixed by a prior pass). This pass: routingMode was ALSO entirely absent -- fixed, see Notes #10."}
  GetDomainName: {wire: fixed, errors: ok, state: ok, persist: ok, note: "routingMode fix, see Notes #10"}
  GetDomainNames: {wire: fixed, errors: ok, state: ok, persist: ok, note: "same DomainName shape fix as GetDomainName. FIXED 2026-08-29 (cursor-pagination sweep): GetDomainNamesOutput.NextToken was never populated -- handler called h.Backend.GetDomainNames() and returned the full slice with no pagination at all. Now routed through apigwPaginationParams + pkgs/page.New like GetAPIs/GetDeployments/etc."}
  UpdateDomainName: {wire: fixed, errors: fixed, state: fixed, persist: ok, note: "routingMode fix, see Notes #10. This pass: was also mutating Tags/DomainNameConfigurations/MutualTLSAuthentication before validating RoutingMode, so a rejected update could leave those partially applied -- fixed, see Notes #13."}
  DeleteDomainName: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateApiMapping: {wire: ok, errors: ok, state: ok, persist: ok}
  GetApiMapping: {wire: ok, errors: ok, state: ok, persist: ok}
  GetApiMappings: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED 2026-08-29 (cursor-pagination sweep): GetApiMappingsOutput.NextToken was never populated -- no pagination applied at all. Now routed through apigwPaginationParams + pkgs/page.New."}
  UpdateApiMapping: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteApiMapping: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateVpcLink: {wire: ok, errors: ok, state: ok, persist: ok}
  GetVpcLink: {wire: ok, errors: ok, state: ok, persist: ok}
  GetVpcLinks: {wire: ok, errors: ok, state: ok, persist: ok, note: "FIXED 2026-08-29 (cursor-pagination sweep): GetVpcLinksOutput.NextToken was never populated -- no pagination applied at all. Now routed through apigwPaginationParams + pkgs/page.New."}
  UpdateVpcLink: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteVpcLink: {wire: ok, errors: ok, state: ok, persist: ok}
  CreateRoutingRule: {wire: fixed, errors: fixed, state: ok, persist: ok, note: "Actions/Conditions are now typed AWS union shapes (RoutingRuleAction/RoutingRuleActionInvokeAPI, RoutingRuleCondition/RoutingRuleMatchBasePaths/RoutingRuleMatchHeaders/RoutingRuleMatchHeaderValue) instead of []map[string]any passthrough, with required-subfield and FK (target api/stage must exist) validation, plus RoutingRulePriority's modeled [1,1000000] range -- gopherstack-e81, closed, see Notes #12."}
  GetRoutingRule: {wire: fixed, errors: ok, state: ok, persist: ok, note: "same typed-shape fix as CreateRoutingRule"}
  ListRoutingRules: {wire: fixed, errors: ok, state: ok, persist: ok, note: "same typed-shape fix as CreateRoutingRule. Also fixed (query/header wrapper-key sweep, this pass): MaxResults/NextToken (real *int32/*string query params, api_op_ListRoutingRules.go:40-45, serializers.go:6988 -- the one List op in this service where MaxResults is int32, unlike every Get*/List sibling's *string MaxResults) were never read at all, so every rule always came back in one page regardless of the limit a client asked for. Now paginates via the shared apigwPaginationParams/page.New path like every other List/Get collection op."}
  PutRoutingRule: {wire: fixed, errors: fixed, state: ok, persist: ok, note: "same typed-shape + validation fix as CreateRoutingRule"}
  DeleteRoutingRule: {wire: ok, errors: ok, state: ok, persist: ok}
  TagResource: {wire: fixed, errors: fixed, state: ok, persist: ok, note: "now supports stage ARNs (arn:.../apis/{id}/stages/{name}) in addition to apis/vpclinks/domainnames; 404s were surfacing as 500 for stage ARNs before the errStageNotFound check was added to the handler"}
  UntagResource: {wire: fixed, errors: fixed, state: ok, persist: ok}
  GetTags: {wire: fixed, errors: fixed, state: ok, persist: ok}
families:
  Portal/PortalProduct/ProductPage/ProductRestEndpointPage (preview APIGW "portals" feature): {status: ok, note: "gopherstack-0xs7 pass counted the family against botocore apigatewayv2/2018-11-29: 26 operations (CreatePortal/GetPortal/ListPortals/UpdatePortal/DeletePortal/PreviewPortal/PublishPortal/DisablePortal, the same 5 for PortalProduct, Create/List/Get/Update/Delete for ProductPage and ProductRestEndpointPage, Get/Put/DeletePortalProductSharingPolicy). All 26 are implemented with real backend state in portals.go/handler_portals.go (confirmed via GetSupportedOperations() and backend method presence) -- NOT a large unmodelled surface as a prior pass's note speculated. PreviewPortal returns the live Portal (a reasonable preview simulation, not a stub). 2026-08-23 (manifest harvest): did the field-level wire audit this note deferred, against aws-sdk-go-v2/service/apigatewayv2@v1.37.4's api_op_{Create,Update,Get}Portal.go/types.PortalSummary. Found and fixed 3 real accept-and-drop bugs on the Portal type: CreatePortalInput/UpdatePortalInput.IncludedPortalProductArns (a *required* PortalSummary member) and .RumAppMonitorName were decoded off the wire into nothing (no backing field existed) and silently dropped on both Create and Update; PublishPortalInput.Description ('When the portal is published, this description becomes the last published description' -- api_op_PublishPortal.go) was decoded but never used, and GetPortalOutput.LastPublished/LastPublishedDescription had no backing field at all. Added Portal.IncludedPortalProductArns/RumAppMonitorName/LastPublished/LastPublishedDescription (models.go), wired through CreatePortal/UpdatePortal/handlePublishPortal (portals.go/handler_portals.go). GetPortalOutput.Preview/StatusException remain correctly unmodeled -- see gaps. UpdatePortalInput is ALSO missing Authorization/EndpointConfiguration/PortalContent entirely (all three real, optional UpdatePortalInput members -- api_op_UpdatePortal.go); NOT fixed this pass, newly disclosed as a gap (see below) rather than rushed alongside the three accept-and-drop fixes. FIXED (constraint sweep, this pass): ListPortals/ListPortalProducts/ListProductPages/ListProductRestEndpointPages all declare real maxResults/nextToken query params (query-bound, confirmed via each op's own httpBindings serializer) but the handlers called the backend with no pagination args at all -- every item always came back on one page. Wired through apigwPaginationParams/page.New, the same pattern GetApis etc. already use. ListPortalProducts/ListProductPages/ListProductRestEndpointPages' ResourceOwner/ResourceOwnerAccountId query params remain unfiltered: PortalProduct/ProductPage/ProductRestEndpointPage carry no ownership-account field to filter on, so honoring them would mean inventing a model field -- left as a disclosed gap, not fixed."}
  WebSocket @connections data plane (apigatewaymanagementapi): {status: ok, note: "delegated to services/apigatewaymanagementapi via SetManagementAPIBackend; out of scope for this apigatewayv2-only sweep"}
gaps: []
items_still_open: []
structural_gaps:
  - "ProductRestEndpointPage StatusException: failure statuses come from resolving the referenced REST API, which lives in services/apigateway and needs internal/app/cli.go cross-wiring."
deferred: []
leaks: {status: clean, note: "portalProductSharingPolicies cleanup on DeletePortalProduct already covered by leak_internal_test.go from a prior sweep; authorizerCache entries are now purged on DeleteAuthorizer/DeleteApi (bd gopherstack-wmh, fixed and closed this pass -- see Notes #11), not merely TTL-bounded; no goroutines/janitors in this package"}
---

## WebSocket integrations, templates and response selection

HTTP_PROXY forwards the client message to the integration URI via pkgs/httpclient and returns the upstream body unmodified, any status. HTTP, AWS (Lambda) and MOCK map the message through `requestTemplates` (VTL via pkgs/vtl; `$context.connectionId`, `routeKey`, `eventType`, `connectedAt` plus `$input`/`$util`) and select an integration response by `integrationResponseKey` (`/regex/` or literal against the status code, or the Lambda `errorMessage` for AWS; `$default` fallback), then a `responseTemplates` entry by the response `templateSelectionExpression`. The result reaches the client only when the route has a `$default` route response.

Sources: docs.aws.amazon.com/apigateway/latest/developerguide/ apigateway-websocket-api-integration-requests.html (integration types); apigateway-websocket-api-integration-responses.html (proxy has no integration response; `$default` plus `/regex/` keys; HTTP matches status code); apigateway-websocket-api-selection-expressions.html (selection grammar, `\$default` escape, route response key is `$default` only); websocket-api-data-transformations.html (supported variables per expression; response key per integration type).

Emulator choices (docs silent): an empty template selection expression selects `$default`; no matching request template follows PassthroughBehavior (WHEN_NO_MATCH default passes the raw body, NEVER and WHEN_NO_TEMPLATES-with-templates fail); no matching response template returns the backend body unchanged; a MOCK integration with request templates takes `statusCode` from the rendered template (default 200); no matching integration response, a failing request/response template or a backend error sends `{"message":"Internal server error","connectionId","requestId"}` on routes with a route response, and nothing otherwise; HTTP calls use POST (or the integration method), `Content-Type: application/json`, and `timeoutInMillis`.

## 2026-10-07 (items_still_open burn-down)

AWS/ApiGateway now also emits DataProcessed (bytes) for HTTP APIs, IntegrationError for WebSocket integration failures, and the ApiId+Stage+Route dimension set when the route's RouteSettings enable DetailedMetricsEnabled (TestHTTPAPIProxy_Metrics, TestWSMetrics_RoutedDimensionsAndErrors). WebSocket routing now resolves routes and integrations from the stage's pinned deployment like HTTP APIs (TestInvokeWSRoute_DeploymentSnapshot). Resource/Method dimensions belong to REST APIs (services/apigateway), not v2.

## 2026-10-05 (gap burn-down pass 3, gopherstack-9x62)

UpdatePortal now applies Authorization/EndpointConfiguration/PortalContent (validated like Create); PortalProduct round-trips DisplayOrder (Create has none; Update/Get/Create outputs echo it, List summary omits it); ListProductRestEndpointPages summaries carry operationName. Portal/PortalProduct persistence was already wired (clean tables), now proven by `TestPortalAndPortalProduct_SurviveSnapshotRestore`. Proof: update_portal_config_members_test.go.

## Notes (2026-10-24 LocalStack invoke URLs and custom IDs)

Data plane also answers LocalStack's documented invoke forms (docs.localstack.cloud/aws/services/apigateway; HTTP/WebSocket APIs):
`{apiId}.execute-api.<host>[:port]/[{stage}/]{path}` and `/_aws/execute-api/{apiId}/[{stage}/]{path}`,
claimed only when the API id exists (pkgs/executeapi). `_custom_id_` is accepted as an alias of
`gopherstack:id` on CreateApi; pinned ids may now be 1-32 lowercase alphanumerics or hyphens
(the LocalStack docs state no format; the previous 10-char rule was gopherstack-only).
Tests: execute_api_url_test.go, custom_id_test.go. Custom-domain Host routing: bd gopherstack-49qct.40.

The stage segment is optional: a first segment naming no stage routes to `$default`.

## Notes (2026-09-24 inbound-activity fix)

wsReadLoop never refreshed the connection's LastActiveAt in
apigatewaymanagementapi, so a client sending frames but never receiving a
PostToConnection was wrongly evicted by that service's idle janitor after 10
minutes. Now calls the new TouchConnection per inbound frame.

## Notes (2026-09-19 gopherstack-op3e census)

cmd/routecollisions flags ecr (Docker Registry v2, registry enabled) and
appsync (User-Agent-gated /v2/apis) as unguarded winners over
apigatewayv2's "/v2/..." endpoints -- false positive. Both guards are
real; confirmed with real apigatewayv2 SDK calls (apis/domainnames/
vpclinks/portals/portalproducts) through a shared registry with ecr's
local registry enabled (v2_routing_cross_service_test.go). No code
change.

## Notes (2026-09-18 pass — zeroguard omitted-vs-zero sweep)

`cmd/zeroguard` flagged 48 rows across 10 Update ops. 44 were real bugs: 30
fields pointer-ified (Model/Deployment/IntegrationResponse/RouteResponse/
VpcLink/Portal/PortalProduct/Route/Integration/Stage), each proven in
`update_omitted_members_preserve_state_test.go` (typed real client). 4 false
positives: TimeoutInMillis (min 50ms, 0 never legitimate), PutRoutingRule.Priority (full-replace PUT).

## Notes

Protocol = REST-JSON (`awsRestjson1` in the SDK's serializers/deserializers, confirmed by
reading `aws-sdk-go-v2/service/apigatewayv2@v1.33.7/serializers.go`). Timestamps use
`__timestampIso8601` (RFC3339 string), not epoch seconds — see `models.go` `isoTime` — this is
correct for apigatewayv2 and should NOT be "fixed" to `awstime.Epoch()`; that would be a
regression (epoch-seconds is a `json-1.0`/query-XML pattern from unrelated services, not REST-JSON
timestampIso8601).

Genuine bugs found and fixed this pass (all confirmed against `aws-sdk-go-v2/service/apigatewayv2@v1.33.7/types/types.go`):

1. **Integration.TlsConfig was entirely absent.** Real `Integration`/`CreateIntegrationInput`/
   `UpdateIntegrationInput` carry a `tlsConfig{serverNameToVerify}` for private (VPC_LINK)
   integrations. Added `IntegrationTLSConfig` and wired it through Create/Update with a
   deep-copy helper (`cloneIntegrationTLSConfig`) so backend state can't alias caller memory.

2. **Integration timeout ceiling/default was NOT protocol-aware.** The backend hardcoded
   29,000ms (`integrationTimeoutMax`) as both the validation ceiling and the zero-value default
   for every API, regardless of protocol. Real AWS: HTTP APIs allow up to 30,000ms (default
   30,000ms), WebSocket APIs allow up to 29,000ms (default 29,000ms) — see the SDK's doc comment
   on `Integration.TimeoutInMillis`. Before this fix, HTTP API integrations with an unset timeout
   were under-defaulted to 29000 instead of 30000, and a valid HTTP API timeout of e.g. 29500ms
   was wrongly rejected as `BadRequestException`. Fixed via `integrationTimeoutMaxFor(protocolType)`
   threaded through `CreateIntegration`/`UpdateIntegration`/`validateTimeoutInMillis`.

3. **Integration.ConnectionType had no default and no validation.** Real AWS defaults
   `connectionType` to `INTERNET` when unset and validates the enum (`INTERNET`|`VPC_LINK`),
   requiring `connectionId` when `VPC_LINK` is specified. Before this fix, `GetIntegration`
   on an integration created without an explicit connectionType returned `""` instead of
   `"INTERNET"`, and a `VPC_LINK` integration with no `connectionId` silently succeeded.

4. **Stage.ClientCertificateID (WebSocket-only) and Stage.Tags were entirely absent.** Real
   `Stage` carries `clientCertificateId` and its own `tags` map (a Stage is independently
   taggable via `arn:aws:apigateway:{region}::/apis/{apiId}/stages/{stageName}`, confirmed by
   the `Tags` field on the SDK's `Stage` type). Added both fields, wired `clientCertificateId`
   through Create/UpdateStage, and extended `TagResource`/`UntagResource`/`GetTags` to resolve
   the nested stage ARN shape (`parseStageARN` + `lookupStageLocked`) since stages — unlike
   APIs/VPC links/domain names — need two path segments (apiId + stageName), not one, to
   resolve. The tag handlers in `handler.go` were also missing an `ErrStageNotFound` → 404
   mapping, so a not-found stage tag lookup would have surfaced as a 500 instead of 404 (the
   exact bug class called out in `parity-principles.md` #2).

5. **DomainName.MutualTlsAuthentication and DomainName.DomainNameArn were entirely absent.**
   Real `DomainName` carries `mutualTlsAuthentication{truststoreUri,truststoreVersion,
   truststoreWarnings}` and `domainNameArn`. Added both, wired through Create/UpdateDomainName
   (`domainNameArn` is computed once at creation and stable across updates, matching AWS
   behavior since it is not settable). `truststoreWarnings` is always empty because the
   emulator has no S3 truststore object to validate — this matches the "no warnings" case for
   a well-formed request; it does not represent unvalidated input.

6. **CreateApi's `routeKey`+`target` "quick create" shortcut was entirely unimplemented** (this
   pass's re-audit, commit range ce30166a..d6fae6df — the ledger's prior gap description
   ("Integration ApiGatewayManaged / Stage ApiGatewayManaged not tracked", bd gopherstack-2tx)
   understated the actual severity: the SDK's `CreateApiInput` carries `RouteKey *string` and
   `Target *string` ("The route target must always be prefixed with `integrations/`..."; "For
   Lambda integrations, specify a function ARN. The type of the integration will be HTTP_PROXY
   or AWS_PROXY, respectively"), but gopherstack's `CreateAPIInput` had no such fields at all —
   `encoding/json` silently dropped them on decode, so a real quick-create request (e.g. `aws
   apigatewayv2 create-api --target ...`, one of the most common ways to stand up an HTTP API)
   succeeded but produced an API with *no* route, integration, or stage whatsoever. Fixed:
   - Added `RouteKey`/`Target` to `CreateAPIInput` (wire keys `routeKey`/`target`, confirmed
     against `serializers.go`).
   - Added `ApiGatewayManaged` → **`APIGatewayManaged`** (Go naming, `revive` var-naming) bool
     field, wire key `apiGatewayManaged`, to `Route`, `Stage`, and `Integration` (confirmed
     present on all four AWS types — `API`, `Integration`, `Route`, `Stage` — in `types.go`;
     `API.ApiGatewayManaged` was deliberately NOT added since nothing in this emulator ever
     marks an *API* itself managed — that flag covers a different mechanism, CloudFormation/SAM
     tooling-created APIs, not quick create).
   - `CreateAPI` now validates routeKey/target (HTTP-only, both-or-neither, valid HTTP route key
     format) and, when both are set, calls new `quickCreateLocked` to auto-provision: an
     integration (`HTTP_PROXY` for a URL target, `AWS_PROXY` for a Lambda ARN target, detected
     by `isLambdaFunctionARN`), a `$default` route targeting `integrations/{id}`, and an
     auto-deployed `$default` stage — all three marked `apiGatewayManaged: true`. Extracted
     `CreateIntegration`'s validation/defaulting body into `buildIntegration` so quick-create
     reuses the exact same AWS-realistic defaults (payload format version, passthrough
     behavior, connection type, protocol-aware timeout ceiling) instead of a second,
     drift-prone copy.
   - `UpdateApi` also carries `RouteKey`/`Target` in the real SDK ("This property is part of
     quick create... you can update a quick-created target, but you can't remove it from an
     API"), also entirely absent from `UpdateAPIInput`. Fixed the same way: each field
     independently updates the API's existing managed route/integration (found via
     `APIGatewayManaged`, since AWS doesn't expose an explicit back-reference and there is at
     most one of each per quick-created API), and returns `ErrBadRequest` if the API has no
     managed route/integration to update (rather than silently no-opping).
   - Added `APIGatewayManaged` to the `stageSnapshot`/`routeSnapshot`/`integrationSnapshot`
     persistence DTOs (`persistence.go`) — additive field, snapshot version not bumped (see the
     version-bump criterion in that file's doc comment: only breaking shape changes need a
     bump).
   - Deliberately NOT implemented this pass (see `gaps`): enforcing that a managed
     route/stage/integration actually rejects mutation/deletion the way real AWS does. The SDK
     doc comments describe the restriction in prose but the exact error code/HTTP status isn't
     derivable from `serializers.go`/`deserializers.go` (it's server-side validation, not part
     of the wire format), and guessing at it would be the same "fabricated behavior" failure
     mode `parity-principles.md` warns against for stubs.

7. **Integration.CredentialsArn was entirely absent.** Real `Integration`/`CreateIntegrationInput`/
   `UpdateIntegrationInput` all carry `credentialsArn` (confirmed at `types.go:614` and in
   `api_op_CreateIntegration.go`/`api_op_UpdateIntegration.go`/`api_op_GetIntegration.go`) --
   the IAM role ARN (or `arn:aws:iam::*:user/*` passthrough sentinel) API Gateway assumes to
   invoke an `AWS`/`AWS_PROXY` integration's backend. `encoding/json` silently dropped it on
   decode; `GetIntegration` always returned `""` regardless of what a caller sent. Added the
   field to `Integration`/`CreateIntegrationInput`/`UpdateIntegrationInput`, wired it through
   `buildIntegration` (so `CreateIntegration` and `CreateApi`'s quick-create path share it) and
   `applyIntegrationUpdate`, and added it to the `integrationSnapshot` persistence DTO.

8. **Api.IpAddressType, Api.ImportInfo, and Api.Warnings were entirely absent.** Real `Api`
   carries `ipAddressType` (`ipv4`|`dualstack`, confirmed in `types.go:104` and
   `CreateApiInput`/`UpdateApiInput`/`ImportApiOutput`/`ReimportApiOutput`), `importInfo`
   (validation feedback from `ImportApi`/`ReimportApi` about ignored OpenAPI properties), and
   `warnings` (warning messages when `failOnWarnings` is set). `ipAddressType` was silently
   dropped on `CreateApi`/`UpdateApi` decode and `GetApi` always returned `""` instead of AWS's
   default (`"ipv4"`). Added all three fields to `API`, `ipAddressType` to
   `CreateAPIInput`/`UpdateAPIInput` with default-to-`ipv4` + enum validation
   (`validateIPAddressType`). `ImportInfo`/`Warnings` are always empty: `API` is a "clean"
   (non-DTO) persisted table so no `persistence.go` change was needed, and the emulator's
   `parseOpenAPISpec`/`applyOpenAPIToAPI` never generates import warnings, which correctly
   represents the "well-formed input" response case (same precedent as `TruststoreWarnings` in
   Notes #5) rather than a stub -- see gaps for the related `basepath`/`failOnWarnings`
   query-param gap this uncovered (gopherstack-jni0).

9. **CreateApiInput's and UpdateApiInput's quick-create-only CredentialsArn were entirely
   absent.** Real `CreateApiInput`/`UpdateApiInput` both carry `credentialsArn` ("part of quick
   create... specifies the credentials required for the integration"), independent of the
   `routeKey`/`target` fields a prior pass already fixed (Notes #6). Added `CredentialsArn` to
   both inputs; `CreateAPI`'s quick-create path (`quickCreateLocked`) now threads it into the
   auto-provisioned integration's `CredentialsArn`, and `UpdateAPI` independently replaces the
   managed integration's credentials via the new `applyQuickCreateCredentialsUpdateLocked`
   (mirroring `applyQuickCreateUpdateLocked`'s existing routeKey/target handling, including the
   same `ErrBadRequest` when the API has no quick-create integration to update).

10. **DomainName.RoutingMode was entirely absent.** Real `DomainName`/`CreateDomainNameInput`/
    `UpdateDomainNameInput` all carry `routingMode` (`API_MAPPING_ONLY`|`ROUTING_RULE_ONLY`|
    `ROUTING_RULE_THEN_API_MAPPING`, confirmed in `types.go:297-304` and the two input structs).
    Added the field with default-to-`API_MAPPING_ONLY` + enum validation
    (`validateRoutingMode`). The `ROUTING_RULE_*` modes only take semantic effect together with
    RoutingRule resources on the domain name, which are explicitly out of this pass's scope
    (RoutingRule's typed-union gap is tracked separately, gopherstack-e81) -- this fix is wire
    completeness (store/return the field correctly) only, not RoutingRule enforcement.

11. **authorizerCache entries were never purged on delete (bd gopherstack-wmh, now fixed and
    closed).** `authorizerCache` (`authorizers.go`) caches REQUEST-authorizer allow/deny
    decisions keyed by `authorizerId + "\n" + identity-source-values`, but neither
    `DeleteAuthorizer` nor `DeleteApi`'s cascade delete purged entries for the deleted
    authorizer(s) -- they only self-healed via TTL expiry or lazy eviction on `get`. Added
    `authorizerCache.purge(authorizerID)` (prefix-matches and deletes every cached entry for
    that authorizer, across all identity-source values) and wired it into
    `handleDeleteAuthorizer` (purge the one authorizer) and `handleDeleteAPI` (snapshot the
    API's authorizer IDs via `GetAuthorizers` before the cascade delete removes them, then purge
    each afterward). This was a leak-adjacent correctness gap, not a wire bug -- a stale cached
    `allow` decision could keep authorizing requests against a route for up to
    `authorizerResultTtlInSeconds` (max 3600s) after the authorizer or its API was deleted.

Genuine bugs found and fixed in the `gopherstack-0xs7` follow-up pass (confirmed against
`aws-sdk-go-v2/service/apigatewayv2@v1.37.4/types/types.go` and
`botocore/data/apigatewayv2/2018-11-29/service-2.json.gz`):

12. **`RoutingRule.Actions`/`Conditions` were untyped `[]map[string]any` instead of AWS's
    modeled union shapes (bd gopherstack-e81, closed).** Sized first per this session's appmesh
    precedent: the real shapes are only 6 small structs at max depth 3 (`RoutingRuleAction` ->
    `RoutingRuleActionInvokeApi{ApiId,Stage,StripBasePath}`; `RoutingRuleCondition` ->
    `RoutingRuleMatchBasePaths{AnyOf}` and/or `RoutingRuleMatchHeaders{AnyOf
    []RoutingRuleMatchHeaderValue{Header,ValueGlob}}`) -- shallow enough to model properly rather
    than leave opaque. Added the 6 types plus `validateRoutingRuleActions`/
    `validateRoutingRuleConditions` (required-subfield checks per `types.go:1280-1353`'s
    `// This member is required` doc comments) and `validateRoutingRulePriority` (the modeled
    `RoutingRulePriority` range, min 1 max 1,000,000, `service-2.json` shape `RoutingRulePriority`
    -- previously unvalidated entirely). Also added `validateRoutingRuleActionTargetsLocked`: each
    action's `InvokeApi.ApiId`/`Stage` must reference an API/stage that actually exists (previously
    any string succeeded, an "operation accepting an ID for a resource that does not exist and
    reporting success" bug). `CreateRoutingRule`/`PutRoutingRule` validate before mutating/writing
    (`PutRoutingRule` previously mutated the existing rule's Priority/Actions/Conditions with zero
    validation). `routingRuleSnapshot`'s persistence DTO field types were updated to match; no
    snapshot version bump (JSON field names unchanged, only the Go type of two existing fields).
    2026-09-11 re-verification: re-checked the union shapes against
    `aws-sdk-go-v2/service/apigatewayv2@v1.37.4`'s `types.go`/`validators.go`/`deserializers.go` --
    confirmed `RoutingRuleAction` has exactly one member, `InvokeApi` (no `UpdateHeaderAction`,
    which the original issue text claimed but which does not exist anywhere in this pinned SDK
    version -- issue text was stale), and `StripBasePath` is structurally a field of
    `RoutingRuleActionInvokeApi` itself, not something settable on a "non-InvokeApi" action (there
    is no other action variant to set it on). `RoutingRuleCondition.MatchBasePaths`/`MatchHeaders`
    are both optional at the client-validator level (`validateRoutingRuleCondition`,
    `validators.go:2690`) -- a condition with neither set passes the real SDK's own client-side
    validation, so gopherstack correctly does not reject it either (no such validation to model).
    Added two client-level tests exercising the real typed SDK (`wire_field_fixes_test.go`):
    `TestGetRoutingRule_TypedRoundTrip` (Create with InvokeApi + both condition kinds ->
    GetRoutingRule, typed fields asserted) and `TestCreateRoutingRule_MalformedActionRejected` (an
    action with non-nil `InvokeApi` but empty `ApiId`/`Stage` -- passes the SDK's own client-side
    nil-check but is still malformed -- rejected with `BadRequestException`, `ErrorCode()` asserted).
    Backend-level validation tests (`domain_names_test.go`) and the snapshot/restore round-trip
    (`persistence_full_test.go`) already existed and needed no changes.

13. **Three `Update*` backends mutated fields before validating the whole input, so a rejected
    request could still leave earlier fields in the same call changed.** The session's most
    recurrent bug class. `UpdateRoute` set `r.RouteKey` before validating `AuthorizationType`, so
    e.g. `{routeKey: "POST /x", authorizationType: "BOGUS"}` returned `BadRequestException` but
    left the route key changed. `UpdateAPI` mutated `Name`/`Description`/etc. before validating
    `IPAddressType` and the quick-create `routeKey`/`target`/`credentialsArn` fields (which
    themselves validate against the API's existing managed route/integration). `UpdateDomainName`
    mutated `Tags`/`DomainNameConfigurations`/`MutualTLSAuthentication` before validating
    `RoutingMode`. Fixed by splitting each into a pure-validation pass (no mutation) that runs
    first, then a mutation pass that runs only once every field validates --
    `validateRouteKeyUpdate`/`validateRouteAuthUpdate`/`applyRouteUpdate` (routes.go),
    `validateQuickCreateUpdateLocked`/`applyQuickCreateUpdateMutateLocked` (apis.go, replacing the
    old `applyQuickCreateUpdateLocked`/`applyQuickCreateCredentialsUpdateLocked` which validated
    and mutated in the same pass), and reordering `UpdateDomainName`'s `RoutingMode` check ahead of
    its other field mutations.

14. **Quick-create managed-resource immutability, narrowed (bd gopherstack-2tx).** Real AWS:
    "You can't modify the $default route key" (`Route.ApiGatewayManaged` doc) and "You can't
    modify the $default stage" (`Stage.ApiGatewayManaged` doc). `UpdateRoute` now rejects a
    route-key change when `r.APIGatewayManaged` (other fields on a managed route remain
    updatable, matching the doc's route-*key*-specific wording); `UpdateStage` now rejects any
    modification of a managed stage (matching the doc's unqualified "can't modify"). Both return
    `BadRequestException`, which is in `UpdateRoute`/`UpdateStage`'s modeled error set
    (`service-2.json`). `DeleteRoute`/`DeleteStage`/`DeleteIntegration` remain unenforced: their
    modeled error sets contain only `NotFoundException`/`TooManyRequestsException`, no error code
    that fits "rejected because managed" -- guessing one would be the same fabrication risk this
    gap's original deferral (2026-07-05) correctly flagged.

15. **Route reachability (bd gopherstack-l5ir).** Every one of the 103 real apigatewayv2 ops was
    extracted from `apigatewayv2@v1.37.4` serializers.go (`request.Method` +
    `httpbinding.SplitURI(...)` in each op's `awsRestjson1_serializeOp<Op>.HandleSerialize`) and
    diffed against this service's route table. Zero mismatches -- all 103 method+path pairs
    resolve to the correct op via `ExtractOperation`, including the shared-path/method-only
    disambiguation used by `GetTags`/`TagResource`/`UntagResource` (all `/v2/tags/{ResourceArn}`)
    and `PublishPortal`/`DisablePortal` (both `/v2/portals/{id}/publish`, POST vs DELETE) -- unlike
    cloudfront's `TagResource`/`UntagResource` bug (both `POST /tagging` distinguished only by an
    `Operation=` query param the router ignored), apigatewayv2's tag ops are genuinely
    method-disambiguated in the real SDK, so switching on method here is correct, not a latent bug.
    No op in this service is distinguished by a query parameter or bare flag. Added as a permanent
    test, `TestExtractOperation_SDKRouteTable` in `handler_paths_sdk_diff_test.go` (one subtest per
    op), rather than left as a one-off audit.

Genuine bugs found and fixed in the data-plane sweep (`gopherstack-vli`, this pass, 2026-09-04;
confirmed against `aws-sdk-go-v2/service/apigatewayv2@v1.37.4/api_op_CreateIntegration.go`):

16. **`buildIntegration`/`UpdateIntegration` accepted `AWS`/`HTTP`/`MOCK` integrationType on
    HTTP-protocol APIs with no protocol check at all.** `api_op_CreateIntegration.go`'s
    `IntegrationType` doc comment states, verbatim, for each of the three: `AWS: ... Supported
    only for WebSocket APIs.`; `HTTP: ... Supported only for WebSocket APIs.`; `MOCK: ...
    Supported only for WebSocket APIs.` -- only `AWS_PROXY`/`HTTP_PROXY` are valid on HTTP APIs.
    `buildIntegration`'s `validTypes` map accepted all five regardless of the API's
    `protocolType`, and `applyIntegrationIdentityUpdate` set `i.IntegrationType` from
    `UpdateIntegrationInput` with the same no-check pattern. Concretely: `CreateIntegration`
    with `integrationType: MOCK` on an HTTP API previously succeeded (201), and only failed
    opaquely (500 `Unsupported integration type`) the first time a client actually invoked the
    route -- an "accepted but never done" bug (a request that should have been rejected at
    Create/Update time with `BadRequestException` instead silently created broken state).
    Fixed via `validateIntegrationTypeForProtocol` (`integrations.go`), called from both
    `buildIntegration` (covers `CreateIntegration` and quick-create, which never generates these
    three types itself so is unaffected) and `UpdateIntegration`. Test:
    `TestHandler_CreateIntegration_InvalidType` (`handler_integrations_test.go`) now covers both
    directions (HTTP API rejects AWS/HTTP/MOCK; WebSocket API accepts HTTP/MOCK).

17. **`invokeWSRoute` (the WebSocket data plane) rejected `MOCK` integrations with
    `ErrUnsupportedType`, even though MOCK is a real, valid WebSocket integration type.**
    `api_op_CreateIntegration.go`: `MOCK: for integrating the route or method request with API
    Gateway as a "loopback" endpoint without invoking any backend. Supported only for WebSocket
    APIs.` A `$connect` route (or any other) backed by a MOCK integration therefore always failed
    -- for `$connect` specifically, `handleWebSocketProxy` maps any `invokeWSRoute` error to a
    403 Forbidden, so a client's WebSocket handshake was rejected outright for a configuration
    real AWS explicitly supports and documents as a no-op success. Fixed: `invokeWSRoute` now
    short-circuits `MOCK` to `nil` (success, no backend invocation) before the AWS_PROXY check,
    implementing exactly what the doc comment describes -- not a fabricated response shape, since
    "no backend invoked" has no payload to construct. `AWS`/`HTTP` (the two remaining WebSocket-
    only custom-integration types, which require Velocity-Template-style request/response mapping
    the emulator has no engine for) remain `ErrUnsupportedType` -- left as a disclosed, structural
    gap rather than a guessed template-execution implementation. Test:
    `TestInvokeWSRoute_MockIntegrationIsLoopback` (`proxy_internal_test.go`, white-box: calls
    `invokeWSRoute` directly since WebSocket upgrade isn't needed to exercise this code path).

18. **`handleProxy` never checked the URL's stage-name segment against the backend at all.**
    Both data-plane entry points (`/v2proxy/{apiId}/{stageName}/...` and
    `/restapis/{apiId}/{stageName}/_user_request_/...`) parse a `stageName` out of the URL and
    pass it to `handleProxy`, which used it only to best-effort look up stage variables
    (`handleHTTPAPIProxy`'s `if stage, err := h.Backend.GetStage(...); err == nil` -- errors
    silently ignored) and, for WebSocket APIs, didn't even pass `stageName` to
    `handleWebSocketProxy` at all. This meant ANY string in the URL's stage-name slot --
    including a stage name that was never created via `CreateStage` -- still routed a request
    through to the API's live route/integration and executed it. Confirmed AWS requires a
    deployed stage to invoke an API ("Deployments are an immutable snapshot of the API, and to
    make your API callable, you must create a stage and deploy an API snapshot into it" -- AWS
    public documentation, weaker evidence than the pinned SDK since data-plane invoke behavior
    isn't part of apigatewayv2's modeled control-plane wire shapes). Fixed: `handleProxy` now
    calls `h.Backend.GetStage(apiID, stageName)` before the protocol switch and returns 404
    (`{"message":"Not Found"}` via the existing `writeErr` helper, matching the JSON shape real
    HTTP APIs return for an unmatched route) if the stage doesn't exist, for both HTTP and
    WebSocket protocols in one chokepoint. This closes the "nonexistent stage still serves
    traffic" case but deliberately does NOT gate on the stage having ever been deployed
    (`DeploymentID != ""`) or on serving a deployment-time snapshot rather than live state -- see
    gaps for why those two are disclosed but left open. Test:
    `TestHTTPAPIProxy_NonexistentStage_NotFound` (`http_proxy_test.go`). This fix also required
    updating the shared `doProxyRequest` test helper to provision a `$default` stage before
    issuing a data-plane request (`ensureDefaultStage`) -- every existing proxy test had been
    unknowingly relying on the absence of this check, since none of them called `CreateStage`.

19. **`handleHTTPAPIProxy` never froze a per-deployment routing snapshot -- an `autoDeploy=false`
    stage saw route/integration edits with no new deployment (gopherstack-cfr1).** `CreateDeployment`
    and `autoDeployLocked` (`deployments.go`) created a `Deployment` record with no capture of the
    API's routes/integrations at all, and `handleHTTPAPIProxy` (`http_proxy.go:124,146` pre-fix)
    called `h.Backend.GetRoutes(apiID)`/`h.Backend.GetIntegration(apiID, integrationID)` on every
    request regardless of which deployment a stage was nominally pinned to -- an `autoDeploy=true`
    and an `autoDeploy=false` stage were indistinguishable at the data plane; both always served
    the API's live current state. Fixed: `Deployment` gained internal-only `Routes []Route` /
    `Integrations []Integration` fields (`json:"-"` -- not part of the real `GetDeploymentOutput`
    wire shape, verified against `aws-sdk-go-v2/service/apigatewayv2`'s `api_op_GetDeployment.go`).
    `CreateDeployment` and `autoDeployLocked` now both call a shared `snapshotRoutingLocked`
    helper to copy the API's current routes/integrations onto the deployment they create.
    `handleHTTPAPIProxy` resolves the routes to match against, and the integration a matched
    route's target names, via new `resolveHTTPAPIRoutes`/`resolveHTTPAPIIntegration` helpers: when
    `stage.DeploymentID != ""` and that deployment still exists, both resolve from its frozen
    snapshot; otherwise (no deployment yet, or the pinned deployment was since deleted) both fall
    back to the API's live state, unchanged from pre-fix behavior -- deliberately sidestepping the
    `DeploymentID==""` gating question left open in gaps (#2) rather than resolving it. Persisted
    via `deploymentSnapshot`'s new `Routes []routeSnapshot`/`Integrations []integrationSnapshot`
    fields (`persistence.go`), reusing the existing `routeSnapshot`/`integrationSnapshot` DTOs so
    the nested entries round-trip identically to the top-level route/integration tables; additive
    fields, no `apigatewayv2SnapshotVersion` bump. Scope, disclosed not guessed at: a route's
    `AuthorizerID` is captured by the route snapshot, but the *referenced* `Authorizer`'s own
    definition is still resolved live via `h.Backend.GetAuthorizer` -- `autoDeployLocked` has
    never triggered on authorizer or CORS mutations either, a pre-existing incompleteness this fix
    didn't introduce or widen. WebSocket routing (`invokeWSRoute`) is untouched -- it doesn't even
    take a `stageName` parameter, a separate, larger gap. apigateway v1's identical bug
    (`bd gopherstack-fum`) was left unfixed: v1 has no `autoDeploy` model, and its data plane
    matches a resource TREE via a cached `routingTrie` (`proxy_routing.go`), not v2's flat
    route/integration lists -- the same fix shape does not transfer. Tests:
    `TestHTTPAPIProxy_DeploymentSnapshot` (table over `autoDeploy` true/false, asserting through
    the proxy path -- not the stored record -- that an `autoDeploy=false` stage keeps serving a
    stale integration after an edit until a fresh `CreateDeployment`, while `autoDeploy=true`
    reflects the edit immediately) and `TestHTTPAPIProxy_NoDeploymentYet_ServesLiveState` (a stage
    that exists but was never deployed still serves live state, not a 500). The pre-existing
    `TestAutoDeploy_RouteAndIntegrationChangesDeploy` (`handler_deployments_test.go`) was left
    unchanged rather than extended: it already covered the deployment *record* correctly
    (`autoDeployLocked` firing per stage), a genuinely separate concern from the proxy *routing*
    bug this note fixes.

Traps for the next auditor (don't re-flag):

- Every data-plane proxy test now depends on `doProxyRequest` (`http_proxy_test.go`) calling
  `ensureDefaultStage` first, which POSTs `/v2/apis/{apiId}/stages` and tolerates a 409 (idempotent
  across repeat calls with the same apiID in one test). Don't "clean this up" by removing it or
  by making `createAPI`/`buildHTTPAPIWithLambda` auto-create a stage instead -- `createAPI` is
  shared by ~50+ control-plane tests across the package that don't want a stage as a side effect,
  and quick-create APIs (`CreateApi` with `routeKey`+`target`) already get their own `$default`
  stage from `quickCreateLocked`, so `ensureDefaultStage`'s 409-tolerance is load-bearing there.
- Per-integration-type data-plane verdict (this pass, gopherstack-vli): HTTP API AWS_PROXY
  (`invokeHTTPAPILambda`) and HTTP_PROXY/HTTP (`forwardHTTPAPIHTTPIntegration`) both genuinely
  execute. HTTP API MOCK/AWS/HTTP are now correctly NOT ACCEPTED at CreateIntegration (Notes #16;
  previously accepted-but-never-done). WebSocket AWS_PROXY genuinely executes (`invokeWSRoute`).
  WebSocket MOCK is now a genuine no-op success/loopback (Notes #17). WebSocket AWS/HTTP (custom,
  template-mapped integrations) remain ACCEPTED BUT NEVER EXECUTE -- `invokeWSRoute` still returns
  `ErrUnsupportedType` for them; implementing real VTL-style template execution is a structural
  gap, not fixed this pass (no test asserts otherwise; don't assume these work).
- `arnResourceType` (single `type/id` suffix) intentionally does NOT handle Stage ARNs — Stage
  tagging goes through the separate `parseStageARN` (4-segment `apis/{id}/stages/{name}`) checked
  *before* falling through to `arnResourceType` in `TagResource`/`UntagResource`/`GetTags`. This
  is correct, not a missed generalization — Stages are the only nested (parent + child) taggable
  resource in this API.
- The hand-formatted `"arn:aws:apigateway:" + region + "::/..."` ARN construction (not
  `pkgs/arn`) is a pre-existing convention in this file (see `RoutingRuleARN`, now also
  `DomainNameArn`); left as-is for consistency rather than partially migrating one call site.
- `Portal`/`PortalProduct` preview-feature code was spot-checked in the parity-3 pass and
  confirmed fully operation-complete (26/26 ops, see `families`) in the `gopherstack-0xs7`
  follow-up; field-level wire-shape depth still not audited — don't assume "26/26 present" means
  "every field on those 26 is correct."
- `RoutingRule` `Actions`/`Conditions` are typed as of `gopherstack-0xs7` (Notes #12) — do not
  revert to `[]map[string]any` "for round-trip fidelity." That reasoning was evaluated and
  superseded: `RoutingRuleAction`/`RoutingRuleActionInvokeApi`/`RoutingRuleCondition`/
  `RoutingRuleMatchBasePaths`/`RoutingRuleMatchHeaders`/`RoutingRuleMatchHeaderValue` are only
  6 small structs at a max depth of 3 (confirmed by reading `types.go:1259-1353`,
  `aws-sdk-go-v2/service/apigatewayv2@v1.37.4`) — well inside "shallow enough to model properly,"
  not the "genuinely deep nested union" case where opaque passthrough is the right call.
- `quickCreateLocked`'s auto-created `$default` stage name reuses the existing `routeKeyDefault`
  constant (`proxy.go`) for its literal value rather than a new stage-specific constant — same
  string (`"$default"`), and introducing a second constant with the identical value would have
  tripped `goconst`. The name is a slight misnomer when read at the stage call site; this is
  intentional, not an oversight.
- `API.ImportInfo`/`API.Warnings` (Notes #8) always marshal as omitted/empty. This is NOT an
  unfinished stub to "complete" by inventing warning-generation heuristics — real AWS only
  populates them when its (unspecified, business-logic) OpenAPI validation actually finds
  something to flag, and the emulator's `parseOpenAPISpec` tolerates any input it's given, so
  "nothing to flag" is the correct, non-fabricated response for every import this emulator can
  currently perform. Do not add speculative warning text.
- If a future auditor's ledger baseline (`last_audit_commit`) is not an ancestor of the current
  branch, don't assume it was merely rebased/squashed — check whether the commit even touches
  `services/apigatewayv2/` at all (`git show --stat <hash>`). This pass's recorded baseline
  (`d6fae6df`) belonged entirely to the sibling `services/apigateway` (v1 REST API) service; the
  real baseline was recovered via `git log -- services/apigatewayv2/PARITY.md`.

## 2026-08-29 cursor-pagination audit (declares-but-never-sets class)

Enumerated every response struct declaring `NextToken` (17 total, in `models.go`) against
this package's two shared pagination mechanisms: `handleGetList` (generic helper,
`handler.go`) and direct `page.New(...)` calls (`pkgs/page`, the repo's shared opaque-cursor
paginator). 12 of 17 were already correctly wired through one of the two. 5 were not:
`GetDomainNames`, `GetApiMappings`, `GetIntegrationResponses`, `GetRouteResponses`,
`GetVpcLinks` -- all real, genuinely-paginated ops (`apigatewayv2@v1.37.4`: each declares
`MaxResults *string`/`NextToken *string` on input and `NextToken *string` on output) whose
handlers called the backend and returned the full, unbounded result with no pagination logic
at all -- not even a broken attempt, just absent. `GetIntegrationResponses`/
`GetRouteResponses` share a generic `nestedResponseOps[T,U]` helper (two-levels-nested
"response" resources under an integration/route); its `wrapList` closures took only the item
slice, with no way to carry a cursor, so `handleGetChildList` (its backing implementation)
never had a token to set. Widened `wrapList`'s signature to `func([]T, string) any` and moved
the `apigwPaginationParams`/`page.New` call into `handleGetChildList` itself, matching
`handleGetList`'s existing shape -- one fix covers both ops.

Every one of these 5 also had the request-side `MaxResults`/`NextToken` completely unread
(no query-string parsing at all before this fix), the same broken-both-sides pattern the
brief predicted.

No provably-bounded gaps found in this service -- every declared cursor corresponds to a
genuinely user-growable collection (domain names, API mappings, integration/route responses,
VPC links all accumulate via Create* calls with no compile-time cap).

Tests: new `services/apigatewayv2/pagination_cursor_test.go`
(`TestGetDomainNames_Limit`, `TestGetApiMappings_Limit`, `TestGetIntegrationResponses_Limit`,
`TestGetRouteResponses_Limit`, `TestGetVpcLinks_Limit`), all driving the real
`aws-sdk-go-v2/service/apigatewayv2` client via the existing `newTestAPIGatewayV2Client`
helper, all confirmed failing against unmodified code before the fix.

Gates: `go build ./...`, `go vet ./...` (repo-wide, clean), `go test -race -count=1
./services/apigatewayv2/...` (pass), `golangci-lint run ./services/apigatewayv2/...`
(0 issues after `gofmt -w` on `handler.go`).

## Notes (2026-08-30 pass — pagination map-order audit)

Audited every `pkgs/page.New`/`NewHMAC` call site in this service (11 literal call
sites, covering 17 list operations via `handleGetList`/`handleGetChildList`/
`nestedResponseOps`) for the class of bug confirmed in `services/opsworks`: a
paginator consuming `Table.All()`/`Table.Range()` (an unspecified-order Go map
walk, per `pkgs/store.Table.All`'s doc comment) with no total sort, so a
cursor-token round-trip drops/duplicates records.

Verdict: 0 bugs. Every call site is safe by construction, by one of two
mechanisms:
- filtered to a single parent via a `pkgs/store.Index.Get` lookup (stable,
  insertion-derived order, not a map walk) -- `ListRoutingRules`,
  `GetApiMappings`, `GetModels`, `GetDeployments`, `GetIntegrations`,
  `GetRoutes`, `GetStages`, `GetAuthorizers`, `GetIntegrationResponses`,
  `GetRouteResponses`, `ListProductPages`, `ListProductRestEndpointPages`; and
- `Table.All()` re-sorted by the table's own primary key (`sort.Slice` on the
  same field the table's `keyFn` returns), which is definitionally unique --
  `GetDomainNames` (sorted by `DomainNameValue`, the `domainNames` table key),
  `GetVpcLinks` (`VpcLinkID`), `GetAPIs` (`APIID`), `ListPortals` (`PortalID`),
  `ListPortalProducts` (`PortalProductID`).

Empirically proved the riskiest case (`GetDomainNames`, `Table.All()` + sort)
with a new full-walk test rather than trusting the reasoning alone: added
`pagination_full_walk_test.go`'s `TestGetDomainNames_FullWalk_NoDropsOrDuplicates`,
which seeds 25 domain names via the real `aws-sdk-go-v2` client, walks
`GetDomainNames` to completion at `MaxResults=5`, and asserts the union of
every page is exactly the seed set with no drop or duplicate. Passed 10/10
runs under `-race -count=10`. Existing `pagination_cursor_test.go` tests
(`TestGetDomainNames_Limit` etc.) only ever fetch one page and assert
`len==1`/`NextToken != ""` -- structurally unable to see a map-order
drop/duplicate, since that only manifests across a second `GetDomainNames`
call re-walking the same (re-randomized) map iteration.

No sort found non-total on a call site sourced from a map walk (the actual bug
condition); no filter-after-pagination; no MaxResults/NextToken-accepting op
found that silently returns everything untruncated. `PARITY.md` claims not
re-verified beyond what this pass touched. Gates on `./services/apigatewayv2/...`:
`go build`, `go vet`, `go test -race -count=1` (all pass, existing suite
unmodified/ungrown-except-the-1-new-file), `golangci-lint run` (0 issues).

## Handler-collision determinism sweep (2026-08-31, gopherstack-id70)

`cmd/reqfielddiff`/`cmd/reqfieldscan` used to break ties among
case-insensitive handler-name matches by whichever Go's randomized map
iteration visited first (ef0eef041 fixed it repo-wide; appsync, e2643a6dd,
was the first measured victim). This package's REST-path dispatch (no
`service.JSONOpFunc` table at all) means `reqfielddiff` relies entirely on
name-convention resolution here, and its `Api`/`API` acronym casing gives it
39 op/handler pairs that need the ambiguous fold, 10 of them genuine
collisions between an exported `*InMemoryBackend` method and the real
unexported handler: `CreateApi`, `DeleteApi`, `DeleteApiMapping`,
`ExportApi`, `GetApi`, `GetApiMapping`, `GetApiMappings`, `GetApis`,
`UpdateApi`, `UpdateApiMapping`.

Verified the damage directly: ran the unpatched tool from `ef0eef041~1` five
times and diffed against the fixed tool at HEAD. `cmd/reqfieldscan` was
byte-identical across all 5 runs and HEAD -- zero damage (this service's
dispatch table has no `WrapOp` entries for `reqfieldscan` to resolve
ambiguously at all). `cmd/reqfielddiff` was not: findings ranged 245-253
across the 5 old runs (5 distinct counts) vs 238 at HEAD, with 31 op.field
keys flickering.

29 of the 31 were the safe direction -- present in some old (misresolved)
run, never at HEAD: `CreateApi.{ApiKeySelectionExpression, CorsConfiguration,
Description, DisableExecuteApiEndpoint, DisableSchemaValidation,
IpAddressType, Name, ProtocolType, RouteSelectionExpression, Tags,
Version}`, `ExportApi.{IncludeExtensions, OutputType}`, `GetApi.ApiId`,
`GetApiMapping.ApiMappingId`, most of `UpdateApi`'s flickering fields, and
`UpdateApiMapping.{ApiId, ApiMappingId, ApiMappingKey, Stage}`. Read the
source for every one of these (apis.go:13-90's `CreateAPI`/`UpdateAPI`,
handler_apis.go's `ExportApi`/`GetApi` query- and path-param handling,
handler_api_mappings.go's `GetAPIMapping`/`UpdateAPIMapping`): all genuinely
declared and threaded to the backend. The tool's own "declared" signal for
`CreateApi`/`UpdateApi` is itself an artifact of `matchReturnsStructCall`
picking up the `*API` domain struct `h.Backend.CreateAPI`/`.UpdateAPI`
returns (which happens to mirror most Input field names) rather than genuine
recognition of the `json.NewDecoder(...).Decode(&input)` call this tool's
`decodeCallVerbs` list doesn't match at all -- but the underlying claim
(field genuinely handled) checks out by direct source read regardless.

2 of the 31 went the other way -- present at HEAD, absent from some old
(misresolved) runs, the direction that would hide a real bug:
`UpdateApi.RouteKey`, `UpdateApi.Target`. Investigated specifically for that
reason. Confirmed genuine and fully applied: `UpdateAPIInput.RouteKey`/
`.Target` (models.go:250-256, wire keys `routeKey`/`target`, matching
apigatewayv2@v1.37.4 api_op_UpdateApi.go:80,93's "part of quick create"
fields) are validated and applied by
`validateQuickCreateUpdateLocked`/`applyQuickCreateUpdateMutateLocked`
(apis.go:363-431). Not a bug -- the same tool artifact in reverse (the
exported `UpdateAPI`'s return-type match doesn't happen to carry these two
quick-create-only field names, since they're not mirrored onto the `API`
struct itself).

Verdict: zero real bugs. Every moved finding traces to either the
determinism fix (safe direction, now resolved) or a separate, pre-existing
`reqfielddiff` blind spot (`Decode` not in `decodeCallVerbs`) that reading
the actual source -- rather than trusting either tool -- neutralizes.

## 2026-09-08: route-throttle/authorization nil-on-write fall-through fix (gopherstack-wsvb, P1) -- found and fixed

Part of the sweep following the elasticache fix (gopherstack-8haq) and the pinpoint audit
(gopherstack-246v). `writeErr`/`writeErrType` (errors.go) write the JSON error body via
`c.JSON` and return its result, which is nil after a successful write. `enforceRouteThrottle`
and `enforceRouteAuth` (http_proxy.go) rejected a request via `return writeErr(...)`, so
`applyRouteControls`' and `handleHTTPAPIProxy`'s `if ctrlErr != nil` checks never fired and a
throttled or unauthorized request was forwarded to the real integration anyway, even though
the client had already received the 429/401/403. The same shape was independently present in
`enforceIAMAuth`, `enforceRequestAuthorizer`, and `finishAuthDecision` (authorizers.go), all
reached from `enforceRouteAuth`'s AWS_IAM/CUSTOM branches -- same call chain, same bug.

**Tests first.** Following gopherstack-246v's lesson that a status-only assertion passes
against this bug (echo's `Response.WriteHeader` is a no-op after the first call, so the
committed rejection status stays on the wire even when the integration is invoked
underneath it -- only the body gets corrupted, or in this package's case, since the mock
integration Lambda usually still returns a clean `{"statusCode":200,...}` envelope that
`writeHTTPAPILambdaResponse` writes into the already-committed response, the body). Every
test below therefore asserts a mock Lambda invocation counter, not just the response status.
Confirmed each FAILS against unmodified code before fixing (verbatim, `go test -race
./services/apigatewayv2/...`):

```
=== NAME  TestHTTPAPIProxy_RouteThrottle_TooManyRequests
    http_proxy_throttle_test.go:64:
        Error Trace:    /home/agbishop/gopherstack/services/apigatewayv2/http_proxy_throttle_test.go:64
        Error:          Not equal:
                        expected: 1
                        actual  : 2
        Test:           TestHTTPAPIProxy_RouteThrottle_TooManyRequests
        Messages:       a throttled request must not reach the integration (gopherstack-wsvb)
--- FAIL: TestHTTPAPIProxy_RouteThrottle_TooManyRequests (0.00s)

=== NAME  TestHTTPAPIProxy_JWTAuthorizerMissing_DoesNotInvokeIntegration
    http_proxy_test.go:574:
        Error Trace:    /home/agbishop/gopherstack/services/apigatewayv2/http_proxy_test.go:574
        Error:          Not equal:
                        expected: 0
                        actual  : 1
        Test:           TestHTTPAPIProxy_JWTAuthorizerMissing_DoesNotInvokeIntegration
        Messages:       a JWT route with an unresolvable authorizerId must not reach the integration (gopherstack-wsvb)
--- FAIL: TestHTTPAPIProxy_JWTAuthorizerMissing_DoesNotInvokeIntegration (0.00s)

=== NAME  TestHTTPAPIProxy_JWTAuthorizer
    http_proxy_test.go:513: Error Trace ... expected: 0, actual: 1, Messages: a missing JWT must not reach the integration
    http_proxy_test.go:519: Error Trace ... expected: 0, actual: 2, Messages: an invalid JWT must not reach the integration
--- FAIL: TestHTTPAPIProxy_JWTAuthorizer (0.00s)

=== NAME  TestRouteAuth_AWSIAM/unsigned_request_rejected
    handler_authorizers_test.go:653: Error Trace ... expected: 0, actual: 1
--- FAIL: TestRouteAuth_AWSIAM (0.00s)
    --- FAIL: TestRouteAuth_AWSIAM/unsigned_request_rejected (0.00s)
    --- PASS: TestRouteAuth_AWSIAM/sigv4_signed_allowed (0.00s)
    --- PASS: TestRouteAuth_AWSIAM/presigned_query_allowed (0.00s)
```

The CUSTOM/REQUEST-authorizer paths (`enforceRequestAuthorizer`/`finishAuthDecision`,
authorizers.go), reached from the same `enforceRouteAuth` call chain, share the identical
shape and were also caught pre-fix, each an existing test strengthened from a status-only
assertion to also assert non-invocation (see "modified pre-existing tests" below):

```
--- FAIL: TestRequestAuthorizer_SimpleResponse (0.00s)
    --- PASS: TestRequestAuthorizer_SimpleResponse/simple_allow (0.00s)
    --- FAIL: TestRequestAuthorizer_SimpleResponse/simple_deny (0.00s)
        Error: Not equal: expected: 0, actual: 1

--- FAIL: TestRequestAuthorizer_IAMPolicyResponse (0.00s)
    --- PASS: TestRequestAuthorizer_IAMPolicyResponse/policy_allow_wildcard (0.00s)
    --- FAIL: TestRequestAuthorizer_IAMPolicyResponse/policy_explicit_deny (0.00s)
        Error: Not equal: expected: 0, actual: 1
    --- FAIL: TestRequestAuthorizer_IAMPolicyResponse/policy_no_matching_resource_implicit_deny (0.00s)
        Error: Not equal: expected: 0, actual: 1

--- FAIL: TestRequestAuthorizer_MissingIdentitySource (0.00s)
        Error: Not equal: expected: 0, actual: 1

--- FAIL: TestRequestAuthorizer_MissingAuthorizerRejected (0.00s)
        Error: Not equal: expected: 0, actual: 1
```

Echo's own instrumentation independently corroborates the double write on several of these
runs, logged alongside the failures above: `{"level":"ERROR","msg":"echo: response already
written to client"}`.

**Fix.** Following the pinpoint pattern (handler_templates.go's `applyTemplateUpdate`), not
elasticache's `errResponseWritten` sentinel-plus-inline-write shape -- the fan-out here (two
`http_proxy.go` enforce helpers plus three `authorizers.go` helpers, all funneling into one
`applyRouteControls` and one `handleHTTPAPIProxy`) doesn't warrant a sentinel. Every helper in
the chain (`enforceRouteThrottle`, `enforceRouteAuth`, `enforceIAMAuth`,
`enforceRequestAuthorizer`, `finishAuthDecision`) now returns a raw, unwritten error: either
the existing `ErrThrottled`, or one of five new package-private sentinels in errors.go
(`errRouteUnauthorized`, `errRouteForbidden`, `errRouteExplicitDeny`,
`errRouteMissingAuthToken`, `errRouteAuthConfigInvalid`). A single new
`writeRouteControlRejection` (errors.go) maps each to its AWS-accurate status/body and writes
it exactly once, called only at `handleHTTPAPIProxy`'s `applyRouteControls` check.
`enforceRouteThrottle`'s `default:` branch (an unexpected backend enforcement error) still
returns nil and allows the request through -- that fail-open behavior is preserved unchanged;
it's a separate, deliberate design decision from this bug, not part of it.

**Modified pre-existing tests** (all strengthened from a status-only assertion to also assert
the integration was not invoked -- exactly the class of assertion that let this bug hide):
`TestHTTPAPIProxy_RouteThrottle_TooManyRequests`, `TestHTTPAPIProxy_JWTAuthorizer`,
`TestRouteAuth_AWSIAM`, `TestRequestAuthorizer_SimpleResponse`,
`TestRequestAuthorizer_IAMPolicyResponse`, `TestRequestAuthorizer_MissingIdentitySource`,
`TestRequestAuthorizer_MissingAuthorizerRejected`. `setupRequestAuthAPI`
(handler_authorizers_test.go) gained a second atomic counter, `integrationCalls`, alongside
its existing `authCalls`, distinguishing the two Lambdas the same way the existing mock
already did by ARN substring (`auth-fn` vs the route's own integration function) -- it just
wasn't being counted before. `TestRequestAuthorizer_CachingTTL` (already passing pre-fix, not
a bug site) also gained an `integrationCalls` assertion for completeness since the counter
was threaded through its call site anyway.

**New test**: `TestHTTPAPIProxy_JWTAuthorizerMissing_DoesNotInvokeIntegration`
(http_proxy_test.go) -- a JWT route whose `authorizerId` doesn't resolve to a stored
authorizer, the JWT-authorizer counterpart of `TestRequestAuthorizer_MissingAuthorizerRejected`
(CUSTOM).

**Scope check**: grepped every `writeErr`/`writeErrType`/`c.JSON`/`c.String` call site in the
package (~180) against every checked `if xErr := h.foo(...); xErr != nil` call site (~10).
Outside the enforcement chain above, every other writer call is either the final `return` of
its own echo-registered handler (never re-checked by another function in this package) or an
already-safe direct passthrough (`return writeErr(...)`/`return c.JSON(...)`, not stored and
rechecked). No other instance of this shape exists in `services/apigatewayv2/`.

**Verification**: `golangci-lint run ./services/apigatewayv2/...` → 0 issues.
`go test -race ./services/apigatewayv2/...` → ok. Full `go test ./services/...` → ok, 169
packages, zero failures (`services/stepfunctions`, owned by another concurrent change, also
passed unaffected).

## 2026-09-12 (gopherstack-n3zi -- first typed-client coverage)

apigatewayv2: 66/103 (64.1%) -> 103/103 (100%) typed-covered (37 -> 0
uncovered), 37 ops newly covered, `realclient_api_management_test.go` added
(one table-driven `t.Parallel()` test, 7 cases covering every named priority
family: models, integration responses, route responses, deployments +
domain names + API mappings, the delete-settings family (CORS/access-log/
route-request-parameter/route-settings + reset-authorizers-cache), routing
rules, and the full portal family added the day before this pass -- create/
list/preview portals and portal products, product pages and product REST
endpoint pages, sharing policy). **One real bug found and fixed** (see
DeleteRouteSettings op entry above): the only op in this service whose
real URI embeds a RouteKey (not an opaque ID) as a path label broke
routing for any route key containing its own "/" -- i.e. almost every
real HTTP-API route key ("GET /users" and friends) -- previously
undetected because DeleteRouteSettings is the sole op with this shape and
no prior test drove it with a realistic, slash-containing route key.
Gates: `go build ./...` (whole module, clean), `go vet`, `golangci-lint
run --new-from-rev=HEAD` (0 issues), `go test -race -count=1` (all pass).
`pkgs/persistence`'s `TestSnapshotVersionGuard` clean (no persisted-struct
fields changed). No version bump.

## 2026-09-12 (reqfielddiff, gopherstack-xhu2t)

23 tier-1 findings triaged; 22 FALSE POSITIVES, 1 FIXED, 0 recorded gaps.
21 of the false positives are the "named decode struct in a different file"
blind spot (gopherstack-99nj): `DisableExecuteApiEndpoint`, `RouteKey`,
`RouteSelectionExpression`, `Target`, `EnableSimpleResponses`,
`ConnectionType`, `TimeoutInMillis`, `EndpointConfiguration`, `AutoDeploy`,
`DefaultRouteSettings`, and `FailOnWarnings` are all declared in
`models.go`/read via `c.QueryParam` and applied in `apis.go`/`integrations.go`/
`authorizers.go`/`stages.go`/`portals.go`/`handler_apis.go`, just not visible
from wherever the tool resolves each op's decode target. The other 2 are a
DIFFERENT tool blind spot worth flagging: `ResetAuthorizersCache.StageName`
and `UpdateStage.StageName` are httpLabel (URI path) members on the real SDK
input (confirmed via `serializers.go`'s `awsRestjson1_serializeOpHttpBindings*`
functions), not body fields -- both are already correctly read from the
route's path segment (`handler.go`'s route table -> `resourceID`), so there
was never a JSON field to decode in the first place. **Fixed**:
`ExportApi.ExportVersion` is a real httpQuery param (confirmed same way) that
was read nowhere -- AWS docs say "Currently, the only supported version is
1.0"; `handleExportAPI` (handler_apis.go) now rejects any other value with a
400, proven via `realclient_export_api_version_test.go` against the real typed
client (1.0 and omitted succeed, 2.0 is rejected).

Gates: `go build ./...` (whole module), `go vet`, `go test -race -count=1
./services/apigatewayv2/... ./pkgs/persistence/...`, `golangci-lint run
--new-from-rev=HEAD ./services/apigatewayv2/...` all clean. No persisted
field changed; no version bump.

## 2026-09-20 (apigatewayv2-apprunner-and-macie terraform coverage)

New Terraform coverage (test/terraform/fixtures/apigatewayv2-apprunner-and-macie.tf,
apigatewayv2_apprunner_and_macie_test.go) for api_mapping, authorizer, deployment, domain_name,
integration_response, model, route_response, vpc_link -- all 8 resources
the census flagged as uncovered. Zero bugs found; confirms the existing
`ops:` table verdicts.

## 2026-10-01 (gopherstack-m46co): REQUEST authorizer cache

- v2 already keyed on identity-source values; but IAM-policy decisions were cached without the route ARN (a cached Allow for GET /a allowed GET /b). The key now includes the route ARN unless simple responses are used.
- Authorizers with no identity source are never cached (a shared key would span callers); the decision cache is bounded at 1024 entries with expired-first eviction.

## 2026-10-03 (gopherstack-1izbr multi-region)

API Gateway v2 is region-isolated: each non-home region gets a lazily built sibling `Handler` (own APIs, routes, stages, domain names, portals, authorizer cache) via `pkgs/regionpeers`; siblings inherit the Lambda/JWKS/management-API/HTTP wiring. Data-plane invokes (`/v2proxy/...`, `_user_request_`) find the API by id across regions and run in its region, so authorizer route ARNs and event `domainName` name that region; portal ARNs and endpoints use the backend region. `Handler.Reset` now also resets the backend and siblings. Snapshots gain an additive `regions` key only when a sibling exists (no version bump). Proof: `TestHandler_MultiRegionIsolation`, `TestHandler_InvokeResolvesAPIInOwningRegion`, `TestHandler_MultiRegionPersistence`, `TestRegionIsolation/apigatewayv2`. Limitation: WebSocket connections share one management-API backend across regions.

## 2026-10-04: in-process metric inventory (gopherstack-4m1qr)

Emits HTTP API Count, 4xx, 5xx, Latency, IntegrationLatency and WebSocket ConnectCount, MessageCount, Count, ClientError, ExecutionError, IntegrationLatency under AWS/ApiGateway with ApiId and ApiId+Stage dimensions (http-api-metrics.html, apigateway-websocket-api-logging.html). Points fold per second into statistic sets. Verified by internal/app/service_metrics_test.go (typed SDK, ListMetrics + GetMetricStatistics).

## 2026-10-04 (gopherstack-jrfzw multi-region)

WebSocket connections register with the Management API backend of the API's region (`SetManagementAPIResolver`), so `@connections` calls from another region report the connection gone. Proof: `TestHandler_WebSocketConnectionsLandInAPIRegion`.

## 2026-10-05 (reqfielddiff tier-2 pagination)

All 20 flagged members (GetAuthorizers, GetDeployments, GetIntegrationResponses, GetIntegrations, GetModels, GetRouteResponses, GetRoutes, GetStages, GetVpcLinks, ListRoutingRules maxResults/nextToken) were false positives: every list already pages through `apigwPaginationParams` (query members, serializers.go:4218 apigatewayv2@v1.37.4) over stable-sorted backend lists. The one real gap was a malformed token or non-positive maxResults silently restarting at page 1; `validateAPIGWPaging` now returns 400 BadRequestException. Proof: `TestRealClient_GetOpsPageAndRejectBadTokens`.

## 2026-10-05 (reqfielddiff tier-2 pagination, follow-up)

GetIntegrationResponses, GetRouteResponses, GetVpcLinks and ListRoutingRules were re-checked: all page through `validateAPIGWPaging`/`page.New` and are covered by `TestGetIntegrationResponses_Limit`, `TestGetRouteResponses_Limit`, `TestGetVpcLinks_Limit` and `TestListRoutingRules_MaxResultsAndNextToken`; false positives.

## 2026-10-05 (reqfielddiff -adjudicated tier-2)

- GetIntegrationResponses.MaxResults: tool false positive, the handler pages through the shared `listConfig` closure (handler.go:926) that the field scan cannot follow; `TestGetIntegrationResponses_Limit`.
- GetRouteResponses.MaxResults: tool false positive, same `listConfig` closure (handler.go:944); `TestGetRouteResponses_Limit`.
- GetVpcLinks.MaxResults: tool false positive, handler_vpc_links.go:59 pages via `page.New` over a helper-read query param; `TestGetVpcLinks_Limit`.

## 2026-10-05 errcodeaudit needs-review triage (gopherstack-r3pr)

InternalServerErrorException (errors.go:30) is a generic 500 fallback; the pinned SDK models no internal-error type, so no replacement exists.

## 2026-10-05 (zeroguard omitted-vs-zero pass)

UpdateIntegration TimeoutInMillis is a pointer: omitted keeps the stored value, an explicit 0 is range-checked and rejected (cmd/zeroguard). PutRoutingRule is full-replace with required Priority: tool false positive. Proof: `TestUpdateIntegration_TimeoutOmittedVsZero`.

## 2026-10-11 deep realism pass (data plane)

- Lambda proxy responses: payload 2.0 returns any non-envelope JSON (object without statusCode, string) as a 200 JSON body; 1.0 without statusCode, a function error payload and an invalid statusCode are 500 `{"message":"Internal Server Error"}`; Content-Type defaults to application/json; multiValueHeaders (1.0) and isBase64Encoded are honoured. Previously a non-envelope object produced an empty 200.
- Events: 1.0 carries version, resource (the route path, not "GET /path"), multiValueHeaders, multiValueQueryStringParameters and a fuller requestContext; 2.0 rawPath/http.path include the stage for named stages; greedy `{proxy+}` pathParameters have no leading slash; isBase64Encoded is always present.
- Authorizers: requestContext.authorizer carries `jwt.claims/scopes` for JWT authorizers and `lambda` (the authorizer context) for Lambda authorizers, including cached decisions; JWT routes enforce AuthorizationScopes (403); audience also matches `client_id` (Cognito access tokens); a Cognito issuer written as `https://cognito-idp.<region>.amazonaws.com/<pool>` matches the emulator-hosted pool of the same id.
- HTTP_PROXY: integration method ANY forwards the client method; `{id}`/`{proxy}` placeholders in the integration URI are substituted from the route's path parameters.
- CORS: headers only for an allowed Origin; Allow-Methods/Headers/Max-Age only on preflight; credentials echo the origin. Gateway errors (404, 500) are `{"message":...}` JSON.
- CreateApi with Target and no RouteKey creates the `$default` route (CreateApiInput.RouteKey doc). Tests: http_proxy_flows_test.go, Test_CreateAPI_QuickCreate_DefaultRouteKey.
- Not probed: WebSocket $connect/@connections (needs a Lambda runtime; covered by existing unit tests).

## 2026-10-11 reserved ID-pinning tag (gopherstack-cefu7.23)

`CreateApi` honours the emulator-only `gopherstack:id` tag to pin the API ID (10 lowercase alphanumerics). The tag is consumed, never stored or listed; a malformed ID returns `BadRequestException`, a reused ID `ConflictException` (409), and `TagResource` rejects the key. See docs/pinned-ids.md.

## 2026-10-25 WebSocket data plane (gopherstack-49qct.58)

Verified end to end with gorilla/websocket and the apigatewayv2/apigatewaymanagementapi SDK clients through the real service router (`ws_realclient_test.go`, `ws_route_selection_internal_test.go`). Doc sources: developer guide pages for WebSocket selection expressions, Lambda REQUEST authorizers and Lambda proxy input format.

Before: the route key was hardcoded to the body's `action` (routeSelectionExpression ignored); no $connect authorizer; every event carried eventType MESSAGE and lacked domainName/stage/messageId; a $default fallback and the "Forbidden" frame for unmatched keys were missing; Lambda output was never returned to the client; `routeResponseSelectionExpression` was dropped on CreateRoute/UpdateRoute; `/{stage}/@connections/{id}` (the endpoint form the SDK produces for `https://{domainName}/{stage}`) never reached the Management API.

Now: `$request.body.<path>` / `${request.body.<path>}` / `\$default` expressions select the route, falling back to `$default`, else a `{"message":"Forbidden","connectionId","requestId"}` frame; $connect CUSTOM authorizers use `route.request.querystring.*`/`header.*` identity sources (missing -> 401, deny -> 403, IAM policy evaluated against `arn:...:api/stage/$connect`, context exposed as `requestContext.authorizer`); $connect integration status codes other than 200 reject the upgrade; CONNECT/MESSAGE/DISCONNECT events carry the documented requestContext (connectionId, routeKey, eventType, domainName, stage, apiId, messageId, connectedAt, identity, disconnectStatusCode/Reason); the Lambda payload is sent back only when the route has a `routeResponseSelectionExpression` and a `$default` route response.


## 2026-11-13 open-item verification

- DeleteRoute/DeleteStage on quick-create resources: API reference apis-apiid-routes-routeid and apis-apiid-stages-stagename list only 204/404/429 for DELETE, so deletion is not rejected (matches code).
- ProductRestEndpointPage RawDisplayContent: apis-apiid-productrestendpointpage page re-fetched 2026-11-13; it carries no display-content format, so the item stays open.

## Emulator choices where the vendor is silent

- Not-found wording for Stage/Deployment/Authorizer/Model/Route follows the "Invalid <X> identifier specified" convention but is not pinned by the SDK; only the API form is certain.
- ImportApi/ReimportApi failOnWarnings escalates only unsupported integration types (docs: HTTP APIs support only Lambda proxy and HTTP proxy); other warning classes and ImportInfo texts are not enumerated in the docs, so none are produced (gopherstack-jni0).
- GetProductRestEndpointPage never returns RawDisplayContent: the SDK describes it only as 'the raw display content' and the API reference page carries no format or example.
- A stage with no deployment serves live routes, and authorizer/CORS config is resolved live rather than from the deployment snapshot: the developer guide says a deployment is a snapshot and changes need deploying but not what an undeployed stage returns or whether authorizers/CORS are frozen; live serving is a deliberate dev-flow choice.
- WebSocket non-proxy (AWS) integrations whose URI names a non-Lambda service are sent to the in-process service registry (same invoker as REST APIs: JSON-protocol services and s3 path style); integration responses are then selected by the backend HTTP status, since the Lambda errorMessage subject does not exist for them.
- WebSocket $connect rejects the upgrade with the upstream status when an HTTP or HTTP_PROXY integration answers outside 2xx; the vendor pages describe rejection only for Lambda statusCode, so this follows the same rule.
- WebSocket non-proxy templates on $connect and $disconnect see $context.eventType, and on $disconnect $context.disconnectStatusCode and $context.disconnectReason; the body is empty because the client sends none.
- WebSocket AWS-service integration responses larger than the documented 128 KB message payload quota (apigateway-execution-service-websocket-limits-table) are treated as an integration failure and the client gets the "Internal server error" message; the quotas page documents close code 1009 only for received messages, not for backend responses.
