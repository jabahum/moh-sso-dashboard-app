# What core does for connected applications: every flow

This page lists every flow the core module
(`github.com/mohuganda/moh-sso-dashboard/backend/core`) implements for an
application connected to the portal. For each one it shows the steps, and
marks which steps **core** does and which **your application** does. Read it
to understand what you get before you build, or to find where a behaviour
comes from when you debug.

To build an application, follow
[Build a connected application](build-a-connected-application.md). For exact
request and response formats, see the
[identity-sync contract](identity-sync-contract.md) and the
[platform API](platform-api.md).

:::note[Two halves of core]

Core has two audiences:

- **Connected applications** (this page): applications deployed on their own,
  with their own accounts, such as Timesheets, CLIMS and POES. They use
  `identitysync`, `appauth` and `platform/client`.
- **Modules compiled into the portal**: the module runtime, migrations,
  workers, the `Platform` capabilities and the authorization contracts in the
  root `core` package. See [Platform core](../platform-core.md).

:::

In the diagrams on this page, the blue blocks are done by core and the
unshaded steps are done by your application.

## The flows at a glance

| # | Flow | Started by | Core package | Your application supplies |
| --- | --- | --- | --- | --- |
| 1 | [Sign-in](#1-sign-in) | A person, from the portal | `appauth/signin` | The two routes, the code exchange, ID-token signature check, one account lookup, your session |
| 2 | [Identity sync: authorizing each call](#2-identity-sync-authorizing-each-call) | The dashboard | `identitysync/adapter` | A token signature check |
| 3 | [Identity sync: describe, list, link](#3-identity-sync-describe-list-link) | The dashboard | `identitysync/adapter` | `adapter.Store`: list and link over your tables |
| 4 | [Ending sessions: revoke and back-channel logout](#4-ending-sessions-revoke-and-back-channel-logout) | The dashboard, or Keycloak | `identitysync/adapter`, `appauth/backchannel` | One function that ends a person's sessions |
| 5 | [Test session probe](#5-test-session-probe) | The conformance suite | `identitysync/adapter` | Create and check a session |
| 6 | [Calling the portal](#6-calling-the-portal-platform-client) | Your backend | `platform/client` | Portal URL and machine-client credentials |
| 7 | [Proving it works](#7-proving-it-works-conformance) | You, or CI | `identitysync/conformance`, `platform/conformance`, `appauth/bearer/conformance` | A test deployment and fixture accounts |
| 8 | [Phone app tokens](#8-phone-app-tokens) | Your phone app, on every API call | `appauth/bearer` | Wrapping your API routes, `signin.Accounts` |

`appauth` is new in `backend/core` v0.2.0. Everything else was in v0.1.0.
`appauth/bearer` is not yet in a release.

## 1. Sign-in

A person who holds `<app>_access` opens your application from the portal and
lands in their own linked account.

```mermaid
sequenceDiagram
    autonumber
    actor P as Person
    participant App as Your application
    participant Core as core appauth/signin
    participant KC as Keycloak

    P->>App: GET /auth/sso/start
    rect rgb(225, 238, 255)
    App->>Core: NewFlow()
    Core-->>App: state, nonce, PKCE verifier
    App->>Core: AuthorizationURL(...)
    Core-->>App: URL with response_type=code, state, nonce, code_challenge S256
    end
    App-->>P: flow in an HttpOnly cookie (5 min), redirect to Keycloak
    P->>KC: sign in
    KC-->>P: redirect to /auth/sso/callback?code&state
    P->>App: GET /auth/sso/callback
    rect rgb(225, 238, 255)
    App->>Core: ParseFlow(cookie), MatchState(state)
    end
    App->>KC: exchange code with client secret and PKCE verifier
    KC-->>App: ID token, access token
    App->>App: verify ID token signature, iss, aud, exp (OIDC library)
    rect rgb(225, 238, 255)
    App->>Core: Gate.Admit(flow, ID token claims, access token)
    Core->>Core: issuer, subject, nonce, aud, azp
    Core->>Core: role claim holds the access role
    Core->>App: Accounts.SignInAccount(issuer, subject, issued at)
    App-->>Core: account ID, or not linked / ineligible / revoked
    Core-->>App: account ID, or a refusal
    end
    App-->>P: start your session, or show the refusal message
```

### What `Gate.Admit` checks

The checks run in this order, and the first failure decides the refusal.

| # | Check | Refusal |
| --- | --- | --- |
| 1 | The gate has an issuer, client ID and `Accounts` | `failed` |
| 2 | `iss` equals the configured issuer exactly | `invalid` |
| 3 | `sub` is present | `invalid` |
| 4 | `nonce` matches the flow (constant-time comparison) | `invalid` |
| 5 | `aud` contains your client. When `azp` is present it is your client, and with several audiences it must be present | `invalid` |
| 6 | The `<app>_roles` claim contains `<app>_access` | `denied` |
| 7 | *Only when `Gate.Portal` is set:* the portal's live access decision allows the person, for the same subject and with the access role | `denied`; a portal outage gives `failed` |
| 8 | `Accounts.SignInAccount` returns an account | `unavailable` for not linked or ineligible, `denied` for a token issued before the last revoke, `failed` for an error |

Only an empty refusal comes with an account ID.

| Refusal | Means | Show |
| --- | --- | --- |
| `invalid` | A bad or replayed flow or token, or a stale tab | "Start again from the portal" |
| `denied` | No access role, the portal refused, or access was removed after the token was issued | "You don't have access. Ask your administrator" |
| `unavailable` | No linked account, or the linked account may not sign in | "No account is linked yet. Ask your administrator" |
| `failed` | A misconfiguration, or a database or portal outage | "Try again in a moment" |

**Never done by sign-in:** matching an account by email, creating an account,
linking an identity.

## 2. Identity sync: authorizing each call

The dashboard calls your application at `/api/v1/internal/identity-sync` with
a Keycloak token for `<app>-identity-sync`. Every request passes the same gate
before any route runs.

```mermaid
flowchart TD
    A[Request] --> B{"Exactly one Authorization: Bearer header?"}
    B -- no --> U[401]
    B -- yes --> C["App's TokenVerifier: signature (RS256)"]
    C -- keys unreachable --> S["503 + Retry-After"]
    C -- invalid --> U
    C -- verified --> D{"iss equal, not expired, nbf passed (30 s skew), aud has the app"}
    D -- no --> U
    D -- yes --> E{"typ is Bearer, azp is the sync client, identity_sync role on the app"}
    E -- no --> F[403]
    E -- yes --> G[Route]
    classDef core fill:#e1eeff,stroke:#5b8def;
    class B,D,E core;
```

Only the signature check (`TokenVerifier`) is done by your application, with
your OIDC library. Cookies and API keys are never accepted. Every response,
including errors, has `Cache-Control: no-store` and a JSON error body:
`{"error": {"code": "...", "message": "..."}}`, where `code` is `invalid_request`, `account_ineligible`, `link_conflict`, `rate_limited` or `unavailable`. (Back-channel logout errors use the OAuth shape `{"error": "...", "error_description": "..."}` instead.)

## 3. Identity sync: describe, list, link

```mermaid
sequenceDiagram
    autonumber
    participant D as Dashboard
    participant Core as core identitysync/adapter
    participant Store as Your adapter.Store

    D->>Core: GET /
    rect rgb(225, 238, 255)
    Core-->>D: descriptor: contract 1.1, application, account ID format, max page size, capabilities
    end
    loop until no nextCursor
        D->>Core: GET /accounts?limit&after
        rect rgb(225, 238, 255)
        Core->>Core: validate limit (1-100) and cursor
        end
        Core->>Store: ListEligibleAccounts(cursor, limit)
        Store-->>Core: accounts with email and current link, next cursor
        rect rgb(225, 238, 255)
        Core->>Core: check order, ID format, link issuer
        Core-->>D: page (or 500 if the store broke the contract)
        end
    end
    Note over D: an operator reviews each proposed match
    D->>Core: PUT /accounts/{id}/identity with issuer and subject
    rect rgb(225, 238, 255)
    Core->>Core: validate ID format, 4 KiB JSON body, issuer equal, subject 1-255
    end
    Core->>Store: LinkIdentity(id, identity), in one transaction
    Store-->>Core: nil, account not found, or conflict
    rect rgb(225, 238, 255)
    Core-->>D: 204, 404 account_ineligible, or 409 link_conflict
    end
```

| Call | Success | Refusals |
| --- | --- | --- |
| `GET /` | 200 descriptor | |
| `GET /accounts` | 200 `{accounts, nextCursor}` | 400 bad `limit` or `after` |
| `PUT /accounts/{id}/identity` | 204 (also when repeated with the same identity) | 400 bad body or issuer; 404 `account_ineligible`; 409 `link_conflict` (the account has another identity, or the identity is on another account) |
| Any call, from your store | | 429 `rate_limited` and 503 `unavailable` with `Retry-After: 5` when the store returns `ErrRateLimited` or `ErrUnavailable` (or times out); 500 for any other error |
| Unknown path, or wrong method | | 404, or 405 |

Your store decides what **eligible** means and keeps the two uniqueness rules:
one identity per account, and one account per identity. A link is never
replaced and never grants roles.

## 4. Ending sessions: revoke and back-channel logout

Two triggers end a person's sessions. Both should call the **same** function
in your application.

```mermaid
sequenceDiagram
    autonumber
    participant D as Dashboard
    participant KC as Keycloak
    participant A as core identitysync/adapter
    participant B as core appauth/backchannel
    participant App as Your application

    Note over D,App: Access removed in the portal
    D->>A: POST /sessions/revoke with issuer and subject
    rect rgb(225, 238, 255)
    A->>A: authorize, validate body
    end
    A->>App: Store.RevokeSessions(identity)
    App->>App: end every session and token, record revoked_at, keep link and roles
    rect rgb(225, 238, 255)
    A-->>D: 204 (also when not linked)
    end

    Note over KC,App: Person signs out of Keycloak, or an admin ends their session
    KC->>B: POST /auth/sso/backchannel-logout with logout_token
    rect rgb(225, 238, 255)
    B->>B: POST only, 16 KiB form
    end
    B->>App: TokenVerifier: signature and issuer (OIDC library)
    rect rgb(225, 238, 255)
    B->>B: iss, aud, backchannel event, no nonce, jti, sub or sid, iat within 5 min
    B->>B: reserve jti (refuse a replay)
    end
    B->>App: Revoker(issuer, subject, sid)
    App->>App: end that person's sessions
    rect rgb(225, 238, 255)
    B-->>KC: 200, 400 invalid or already used, or 500 (jti released so the retry works)
    end
```

The `revoked_at` time closes the last gap. A sign-in that was already under
way when access was removed holds an ID token issued *before* the revoke, so
`Accounts.SignInAccount` returns `ErrRevoked` and the gate refuses it
(flow 1, check 8).

Back-channel logout stores used `jti` values in memory by default. With
several instances, supply a shared `ReplayStore`.

## 5. Test session probe

The probe exists only to let the conformance suite prove that revoking really
ends sessions. It is mounted only when the app sets `ProbeEnabled` from
`IDENTITY_SYNC_TEST_PROBE=1`. **It must never be on in production.**

| Call | Core does | Your `SessionProbe` does |
| --- | --- | --- |
| `POST /test/sessions` with issuer and subject | Authorizes the call and validates the body. Answers 201 `{sessionToken}`, or 404 when not linked | `CreateTestSession`: a real session for the linked account, as sign-in creates |
| `GET /test/sessions/check`, header `X-Test-Session` | Authorizes the call. Answers 200 `{active: true}` or 401 | `CheckTestSession`: exactly what your session middleware would decide |

## 6. Calling the portal: platform client

Your backend calls the portal's `/api/v1/platform/*` endpoints with
`platform/client`.

| Method | Endpoint | Token used | Use it to |
| --- | --- | --- | --- |
| `Identity` | `GET /api/v1/platform/identity` | Machine client | See who the portal thinks your backend is, and its scopes |
| `Readiness` | `GET /api/v1/platform/readiness` | Machine client | Check the portal's shared services are up |
| `Notify` | `POST /api/v1/platform/notifications` | Machine client, with an idempotency key | Send an email or notice through the portal |
| `Notification` | `GET /api/v1/platform/notifications/{id}` | Machine client | Check a notification's status |
| `Access` | `GET /api/v1/platform/applications/{client}/access` | **The person's own** access token | Get the person's current roles and permissions in your application. `Gate.Portal` uses it at sign-in |

What the client handles for you:

- **Machine tokens.** `ClientCredentials` gets client-credentials tokens from
  Keycloak and caches each one until 30 seconds before it expires.
  Concurrent callers share one token request. A rejected token is replaced
  once.
- **Timeouts and retries.** Each attempt times out after 10 seconds by
  default. Only GETs and idempotency-keyed notifications are retried, honouring
  `Retry-After` up to 10 seconds.
- **Typed errors.** `ErrUnauthorized`, `ErrForbidden`, `ErrNotFound`,
  `ErrConflict`, `ErrRateLimited`, `ErrUnavailable`, `ErrInvalid` and
  `ErrUnexpected`. When an access check fails, refuse access.

Details: [Platform API](platform-api.md), [Go client](platform-client.md).

## 7. Proving it works: conformance

| Suite | Checks | Run it with |
| --- | --- | --- |
| `identitysync/conformance` | Flows 2–5 against your running application: descriptor, every authorization refusal, pagination (limits 1, 7 and 100), linking and both conflict cases, revocation through the probe, concurrent retries, headers, body and response limits, HTTPS. 47 checks | `moh-sso identity-sync conformance`. On a laptop, use `infra/scripts/app-auth-lab.py conformance`, which sets up Keycloak and every token |
| `platform/conformance` | A portal's platform API against its contract | The dashboard's own tests |
| `appauth/bearer/conformance` | Flow 8 against your running API: valid, missing, malformed, tampered, unsigned, expired, wrong-audience, other-client and ID tokens, ended session, unassigned and suspended people, refusal headers, HTTPS. 16 checks | `conformance.Run` from a Go test against your test deployment |

The suite reports pass, fail or skip for each check. A check whose input is
missing is skipped, never passed. An application is ready for production
only when no check fails against an HTTPS test deployment.

## 8. Phone app tokens

Your phone app signs the person in through Keycloak with its own public
client (`<app>-mobile`) and sends the access token to your API on every call.

```mermaid
sequenceDiagram
    autonumber
    participant Phone as Your phone app
    participant App as Your API
    participant Core as core appauth/bearer
    participant KC as Keycloak (JWKS)
    participant Portal as Portal

    Phone->>App: GET /api/... Authorization: Bearer <access token>
    rect rgb(225, 238, 255)
    App->>Core: Authenticate(ctx, header)
    Core->>KC: signing keys (cached; refetched on rotation)
    Core->>Core: RS256 signature, iss, exp/nbf/iat, typ, aud, azp
    Core->>Portal: access decision with the same token (cached DecisionTTL)
    Core->>Core: access role
    end
    Core->>App: signin.Accounts: linked account (issuer, subject, auth_time)
    Core-->>App: Result, or an error code
    App-->>Phone: your answer, or {"error":"<code>"}
```

| Step | Refused as |
| --- | --- |
| No `Bearer` token, or the signature, key, issuer, `typ`, `aud` or `azp` is wrong, or the token is not yet valid | `invalid_token` (401) |
| Past `exp`, beyond the leeway | `token_expired` (401) |
| The portal answers 401, or `Accounts` says `ErrRevoked` for the token's `auth_time` | `session_ended` (401) |
| The portal answers 403, the access role is missing, or `Accounts` says `ErrNotLinked` | `not_assigned` (403) |
| `Accounts` says `ErrIneligible` | `suspended` (403) |
| The issuer's keys, the portal or the account store can't answer (and no `Grace` applies) | `unavailable` (503) |

Setup, configuration and the Fiber example are in
[Build a connected application, step 10](build-a-connected-application.md#step-10-accept-tokens-from-your-phone-app).

## What core doesn't do today

Core uses the standard library only, so it can't include an OIDC library.
`appauth/bearer` verifies RS256 phone tokens itself, but for web sign-in,
sync and logout each application still writes these parts itself:

| Part | Where Timesheets does it |
| --- | --- |
| Discovery, and verifying token signatures, for sign-in, sync and logout tokens (phone tokens are verified by `appauth/bearer`) | `portalsso/verify.go`, `portalsso.go` |
| The code exchange with the PKCE verifier | `portalsso/signin.go` |
| Reading claims into `signin.IDToken`, `adapter.Claims` and `backchannel.Claims` | `portalsso/signin.go`, `verify.go` |
| An HTTP client that trusts an internal CA | `keycloakClient` in `portalsso.go` |
| RP-initiated logout (the `end_session_endpoint` URL) | `LogoutURL` in `portalsso/signin.go` |
| Reading settings and refusing to start when misconfigured | `ConfigFromEnv`, `New` in `portalsso.go` |
| Session creation, the flow cookie, refusal pages | `portalsso/signin.go` |

Copy these from Timesheets until core provides them.

The rest is always your application's own:
- your tables, and what eligible means;
- how your sessions end;
- your router.

## Where each flow lives

| Flow | Code | Tests | Reference |
| --- | --- | --- | --- |
| Sign-in | `appauth/signin/flow.go`, `gate.go` | `signin_test.go` | [Sign-in reference](app-sign-in.md) |
| Back-channel logout | `appauth/backchannel/backchannel.go` | `backchannel_test.go` | [Sign-in reference](app-sign-in.md#back-channel-logout) |
| Identity sync, probe | `identitysync/adapter/adapter.go`; a reference store in `adapter/memory` | `adapter_test.go` | [Adapter guide](identity-sync-adapter.md), [contract](identity-sync-contract.md) |
| Platform client | `platform/client` | `client_test.go` | [Go client](platform-client.md) |
| Phone app tokens | `appauth/bearer`; a test issuer in `bearer/bearertest` | `bearer_test.go` | [Step 10](build-a-connected-application.md#step-10-accept-tokens-from-your-phone-app) |
| Conformance | `identitysync/conformance`, `platform/conformance`, `appauth/bearer/conformance` | `conformance_test.go` | [Adapter guide](identity-sync-adapter.md#any-language-running-the-conformance-suite) |
