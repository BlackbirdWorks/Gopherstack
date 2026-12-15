---
service: signin
sdk_module: aws-sdk-go-v2/service/signin@v1.15.0
last_audit_commit: 7b35a020d
last_audit_date: 2026-10-24
overall: B            # all 11 SDK operations are real, state-backed and driven through the SDK client behind the production router; B until the open items close.
ops:
  CreateOAuth2Token: {wire: ok, errors: ok, state: ok, persist: ok, note: "bare httpPayload body both ways (camelCase); also accepts snake_case JSON and form bodies. authorization_code: single-use code, 10 min, client/redirect match and PKCE S256 verified, replay revokes the session; refresh_token: stable refresh token, credentials reissued only after their 15 min lifetime. Issued credentials resolve to the signed-in principal through the principal resolver chain"}
  CreateOAuth2TokenWithIAM: {wire: ok, errors: ok, state: ok, persist: ok, note: "HMAC-signed JWT bound to the caller identity (awsmeta principal, else account root) and the requested resource; 3600 s; grant_type must be client_credentials"}
  IntrospectOAuth2TokenWithIAM: {wire: ok, errors: ok, state: ok, persist: ok, note: "active only while unexpired (backend clock), unrevoked and owned by the caller's account; otherwise exactly {active:false}; refresh tokens report the refresh lifetime"}
  RevokeOAuth2TokenWithIAM: {wire: ok, errors: ok, state: ok, persist: ok, note: "refresh tokens only (ASOR prefix, else ValidationException); idempotent, foreign or unknown tokens succeed without effect; revoked sessions fail refresh and stop resolving credentials"}
  PutConsoleAuthorizationConfiguration: {wire: ok, errors: ok, state: ok, persist: ok, note: "targetId defaults to the caller account; account, organization (o-) and root (r-) targets; another account's ID is AccessDeniedException"}
  GetConsoleAuthorizationConfiguration: {wire: ok, errors: ok, state: ok, persist: ok, note: "ResourceNotFoundException until configured"}
  DeleteConsoleAuthorizationConfiguration: {wire: ok, errors: ok, state: ok, persist: ok, note: "returns consoleAuthorizationEnabled=false; ResourceNotFoundException when absent"}
  GetResourcePolicy: {wire: ok, errors: ok, state: ok, persist: ok, note: "consolidated per-account policy built from the stored statements; ResourceNotFoundException when none exist"}
  PutResourcePermissionStatement: {wire: ok, errors: ok, state: ok, persist: ok, note: "patterns from the API reference (vpc, vpce, region, principal ARN, IP/CIDR); requestedRegion required with sourceVpc or a VPC endpoint; at least one condition; clientToken replay returns the same 64-char statementId, a token reused with other parameters or the same parameters under another token within 24 h is ConflictException"}
  DeleteResourcePermissionStatement: {wire: ok, errors: ok, state: ok, persist: ok, note: "ResourceNotFoundException for an unknown statement; malformed ID is ValidationException"}
  ListResourcePermissionStatements: {wire: ok, errors: ok, state: ok, persist: ok, note: "page.Page tokens, MaxResults, oldest first; empty list when no statements exist"}
gaps: []
items_still_open:
  - "CreateOAuth2TokenWithTokenExchange jwt-bearer Scope: the IAM managed policy ARNs are validated and echoed but not applied as session policies to the issued token (no IAM evaluation exists to scope it)."
  - "IAM / resource-policy evaluation: permission statements are stored and rendered by GetResourcePolicy but never evaluated (out of scope)."
structural_gaps:
  - "No browser authorize flow or console session: /_gopherstack/signin/authorize is an emulator-only endpoint that mints a code for the calling identity in place of the interactive sign-in page."
deferred: []
leaks: {status: clean, note: "no goroutines; expired codes, sessions and tokens are swept on token issuance"}
---

## Notes

Protocol: REST-JSON (awsRestjson1), signing name `signin`. CreateOAuth2Token is the only
operation whose request and response bodies are the bare httpPayload document, and the SDK
sends it unsigned, so routing also accepts the `api/signin` user agent and the sign-in hosts.
Errors carry `X-Amzn-Errortype` plus the OAuth2ErrorCode in the `error` member.

## Primary-source checks (2026-11-13)
- signin: SDK types confirm credentials valid for 15 minutes and expires_in at most 900 seconds; cli-configure-sign-in.html confirms the CLI refreshes the session for up to 12 hours.

## Emulator choices where the vendor is silent

- Statement rendering: Effect, Principal, Action and the condition operators (StringNotEquals, NotIpAddress, ArnNotLike, StringEquals) of the rendered policy are inferred; the SDK documents only the shape.
- ConsoleAuthorizationConfiguration scope values (ACCOUNT, ORGANIZATION, ROOT) are inferred from the targetId forms; the SDK documents only 'automatic scope detection'. Organization and root targets are checked against the Organizations emulator when wired (unknown IDs are ResourceNotFoundException, an assumption).
- ServiceQuotaExceededException, TooManyRequestsError and InternalServerException are never returned: no statement quota or rate limit is published.
- DPoP key binding of refresh tokens (cnf.jkt) is not modelled: the CreateOAuth2Token SDK shape carries no proof header, so there is nothing to bind.
- Authorization code lifetime (10 min), id_token JWT lifetime (1 h) and error HTTP statuses (401 for expired tokens, 403 for other access denials) are not published (checked the signin SDK doc comments and the AWS CLI cli-configure-sign-in page).

## External effects that are recorded, not performed

- Client limitation: SDK endpoint rules ignore BaseEndpoint / AWS_ENDPOINT_URL for signin control-plane and OAuth operations; clients set EndpointResolverV2 or resolve signin.<region>.api.aws to the emulator.

- BatchRevokeSessions/GetSession/ListSessions treat two kinds of record as sessions: OAuth sign-in sessions (refresh token, SessionArn `arn:aws:signin:<region>:<account>:session/<id>`, ExpiresAt is the 12-hour refresh expiry, LastUsedAt moves on every refresh, UserAgent is the CreateOAuth2Token caller's) and access-token sessions minted by CreateOAuth2TokenWithIAM, CreateBearerToken and token exchange (Resource is the audience; revoking one makes introspection report it inactive). Expired sessions are not listed or fetched. Status is ACTIVE or REVOKED. ClientType is MCP when the client id contains "mcp", otherwise CLI; Role is the principal ARN of a role or the role behind an assumed-role ARN. OriginSessionArn is never set (no session is derived from another). Sessions are scoped to the caller's account: another account's principalArn or account wildcard returns AccessDeniedException, a session of another identity or account is ResourceNotFound (BatchRevokeSessions reports it per session with code RESOURCE_NOT_FOUND). ListSessions pages 50 by default, up to 100, oldest first.
- CreateBearerToken: grant_type client_credentials, resource an AWS service principal (`*.amazonaws.com`), duration 300-43200 seconds (default 43200); the token is a signed JWT recorded as an access-token session and introspectable with IntrospectOAuth2TokenWithIAM.
- CreateOAuth2TokenWithTokenExchange accepts only tokens this service issued (a foreign JWT cannot be verified and returns invalid_grant). token-exchange needs a service-principal resource and the jwt subject token type; jwt-bearer needs a resource URI (from the request or the assertion's resource claim), and checks client_id, resource and scope against the assertion's claims only when the assertion carries them (tokens minted here carry none); scope must list IAM managed policy ARNs and is echoed but not enforced (no IAM evaluation). The issued token lives for the shorter of the subject token's remaining life and one hour.
