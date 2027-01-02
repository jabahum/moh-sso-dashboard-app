# backend/core changelog

Release tags use the `backend/core/vX.Y.Z` prefix. Below 1.0 a minor version
may contain breaking changes. Check IDs in `identitysync/conformance` are
stable within a minor version.

## Unreleased

### Phone app tokens

- `appauth/bearer`: a `Verifier` lets an application's API accept a portal
  access token that its phone app sends as `Authorization: Bearer`. It checks
  the RS256 signature with the issuer's keys (JWKS, cached and refetched on
  key rotation, at most once per `KeysRefresh`), the issuer, `exp`/`nbf`/`iat`
  with a small leeway, `typ` `Bearer`, an `aud` containing the API's audience
  and an `azp` in the allowlist of the application's phone clients. As
  configured it then asks the portal's access decision with the same token
  (cached per token for `DecisionTTL`, default 60 s, at most 5 minutes;
  concurrent requests share one call; fails closed unless `Grace` is set),
  checks the access role, and finds the linked account through
  `signin.Accounts`, passing the token's `auth_time` (the original sign-in,
  kept across refreshes; `iat` only when `auth_time` is absent) so a
  refreshed token can't outlive a revocation. `Result.AuthTime` exposes it. Refusals are `*bearer.Error` with the mobile contract's
  codes `invalid_token`, `token_expired`, `session_ended`, `suspended`,
  `not_assigned` and `unavailable`. `Authenticate(ctx, header)` and
  `ErrorResponse` work with any web framework; `Middleware`, `FromContext`
  and `WriteError` serve `net/http`. Standard library only.
- `appauth/bearer/bearertest`: an in-process https issuer publishing a
  Keycloak-style JWKS and signing test tokens, for applications' own tests.
- `appauth/bearer/conformance`: checks a running API's answers to valid,
  malformed, tampered, unsigned, expired, wrong-audience, other-client, ID,
  ended-session, unassigned and suspended tokens over HTTP (16 checks).

### Platform client

- `platform/client`: `RecordAudit` sends up to 100 of the application's audit
  events (`AuditEvent`: ID, action, time, outcome, optional actor, resource and
  metadata) to `POST /api/v1/platform/audit-events`, which needs `audit:write`.
  Events are checked before sending, and a retry is safe: an event already
  recorded with the same ID and content comes back `replayed`. Platform API
  contract 1.1.0.
- `platform/client`: `PutTask` creates, updates or closes one of the
  application's tasks for a person (`Task`: ID, assignee's Keycloak user ID,
  title, link, priority, status, due date, last-change time) through
  `PUT /api/v1/platform/tasks/{id}`, which needs `tasks:write`. An update older
  than the one the portal has comes back `Stale` and changes nothing. Platform
  API contract 1.2.0.
- `platform/client`: `RequestRole` asks for one of the application's roles for
  a person from inside the application (`RoleRequest`: ID, the person's
  Keycloak user ID, role, reason) through
  `PUT /api/v1/platform/access-requests/{id}`, and `RoleRequest` reads what was
  decided. Both need `access-requests:write`. Portal reviewers decide the
  request; approving gives the role. Platform API contract 1.3.0.
- `platform/client`: `UserAccess` from `Access` now carries the user's work
  areas (`HealthContexts`, each with type, scope mode and outside IDs such as
  DHIS2 org units) and `ActiveContextID`, with `ActiveContext()` and
  `HealthContext.Alias(namespace)`. `CheckContext` asks whether the user may
  work with one context, by ID or outside ID; the portal resolves the
  hierarchy. Platform API contract 1.4.0.
- `platform/client`: `Broadcast` notifies holders of the application's roles
  or listed people who use it, in the portal bell, by email and by SMS.
  `Person` and `SearchPeople` read names and emails of people with access to
  the application. `ReportStatus` reports operational, degraded or down for
  the portal tile. `Subscribe`, `Subscription`, `Unsubscribe` and
  `EventDeliveries` manage portal events, and `VerifyEvent` checks a
  delivery's signature and age. Events cover accounts being disabled, enabled
  or deleted, role changes made directly or through portal groups (`GroupID`),
  and announcements to all users or to the application
  (`EventAnnouncementPublished`). Platform API contract 1.5.0.

## v0.2.0 (2026-12-16)

### Application sign-in

- `appauth/signin`: the code flow values (`NewFlow`, with state, nonce and a
  PKCE S256 verifier; `ParseFlow`; constant-time `MatchState`/`MatchNonce`),
  `AuthorizationURL`, and `Gate.Admit`, which checks a verified ID token's
  issuer, subject, nonce, audience and `azp`, the `<client>_roles` access
  role, the portal's access decision (optional, through `platform/client`)
  and the linked account from the application's `Accounts`. It returns the
  account ID or a refusal (`invalid`, `denied`, `unavailable`, `failed`).
  `ErrRevoked` refuses a token issued before the account's sessions were
  revoked.
- `appauth/backchannel`: an `http.Handler` for OpenID Connect back-channel
  logout. It checks the event, the absence of a nonce, `jti`, `sub`/`sid`,
  audience and `iat`, refuses replays (in-memory `ReplayStore` by default)
  and frees the `jti` when revoking fails so a retry works.

### Platform API conformance

- `platform/conformance`: checks a portal's platform API against its contract
  and authorization rules over real HTTP: authentication (no token, cookie
  only, unverifiable, wrong audience, wrong issuer, unbound client), identity
  and effective scopes, readiness, the access decision, notifications, and
  revocation through caller-supplied controls. Response objects are checked
  against `Shapes`, which a dashboard test keeps identical to the contract;
  passing raw checks are repeated with `platform/client`. Missing inputs skip
  a check with the reason.

### Platform API client

- Reject line breaks in recipient email addresses before sending, matching the
  server validation even when a line break is trailing whitespace.

- `platform/client`: a standard-library-only client for the portal's platform
  API (`Identity`, `Readiness`, `Notify`, `Notification`, `Access`).
  `ClientCredentials` obtains Keycloak client-credentials tokens and caches
  them until 30 seconds before expiry, sharing one request between concurrent
  callers; a rejected token is replaced once. Every attempt has a timeout;
  only GETs and idempotency-keyed notifications are retried, on network
  errors, 5xx and 429 with a short `Retry-After`, with exponential backoff and
  jitter. Redirects, plain HTTP outside loopback and responses over 1 MiB are
  refused. Failures are `*Error` values matching `ErrInvalid`,
  `ErrUnauthorized`, `ErrForbidden`, `ErrNotFound`, `ErrConflict`,
  `ErrRateLimited`, `ErrUnavailable`, `ErrUnexpected` or `ErrToken`.

### Platform core

- `Platform`: the standard set of trusted host capabilities offered to every
  compiled module (verified access, `AuthorizeAny`, `RequireAdmin`,
  `RequireSystem`, per-user `Limit`, `RequestID`, `ReportError` and `Audit`),
  with `Require` so a module fails at construction when the host omits a
  capability it needs (`ErrMissingCapability`).

### Module migration streams

- `ModuleDefinition.Migrations` (an `fs.FS` of golang-migrate files) gives a
  module its own schema history. `Runtime.UseMigrator` supplies the host
  `Migrator`; `Runtime.Initialize` applies enabled modules' streams in order
  before initializing any module, and returns `ErrMigratorRequired` if an
  enabled module ships migrations without one. `Runtime.MigrationStreams` lists
  them.
- `ValidateModuleMigrations` checks naming, unique versions, paired up/down
  files and that written tables carry `ModuleTablePrefix`;
  `ModuleMigrationsTable` names each stream's history table.

## v0.1.0 (2026-11-23)

First published version, MIT licensed (`LICENSE`). Standard library only;
requires Go 1.25.

### Identity sync (contract 1.1)

- `identitysync`: contract types and validation (`Descriptor`, `Account`,
  `AccountPage`, `Identity`, `ValidAccountID`, `ValidCursor`,
  `ValidIdentity`), capability constants and the legacy 1.0 descriptor.
- `identitysync/contract/identity-sync.openapi.yaml`: the machine-readable
  contract; `docs/integrations/identity-sync-contract.md` is normative.
- `identitysync/adapter`: a `net/http` handler implementing the whole
  application side (descriptor, paginated accounts, idempotent linking with
  both conflict cases, session revocation, the 401/403 token rules, and the
  test-only session probe behind `IDENTITY_SYNC_TEST_PROBE=1`).
  `identitysync/adapter/memory` is an in-memory reference store.
- `identitysync/conformance`: checks any application over real HTTP for
  authorization, descriptor, pagination, linking, sessions, retry safety
  (`retries.*`: repeated page reads, concurrent duplicate links and revokes,
  `Retry-After` on overload) and transport rules.

### Platform core

- Module inventory, dependency validation and lifecycle contracts; verified
  claim identity, session-store and authorization-resolver contracts;
  application descriptor and lifecycle predicates; contextual authorization
  and scope-assignment contracts; worker status.
