# Mobile sign-in conformance checklist (contract v1)

Every portal mobile sign-in library (React Native, Flutter, Kotlin, …) must pass
this checklist against the suite's Keycloak realm and stand-in portal
(`compose.yaml`). The checks are written without reference to any language: a
runner drives the library's public calls (`configure`, `signIn`, `accessToken`,
`access`, `signOut`, `onSessionEnded`) and observes Keycloak, the portal and the
library's secure storage.

## Test environment

| Thing | Value |
| --- | --- |
| Issuer | `http://127.0.0.1:18180/realms/mobile-conformance` |
| Portal API base | `http://127.0.0.1:18181` |
| Client | `conformance-mobile` (public, auth code, PKCE S256 required) |
| Redirect URI | `ug.go.health.conformance:/oauth/callback` |
| Scopes | `openid offline_access identity:read` (platform audience is a default scope) |
| Access token lifetime | 300 s |
| Password (all users) | `conformance-test-only` |

| User | Starts with | Used by |
| --- | --- | --- |
| `field.worker` | role `screener` | MC-01, 02, 04, 05, 06, 09 |
| `suspend.me` | role `screener` | MC-03 |
| `unassign.me` | role `screener` | MC-07 |
| `end.sessions` | role `screener` | MC-08 |
| `never.assigned` | no role | MC-07 |

Stand-in portal control endpoints (POST): `/test/reset`,
`/test/users/{username}/suspend|reinstate|unassign|assign|end-sessions`.
Call `/test/reset` before each check.

A runner needs three test hooks in the library, all allowed by the contract's
adapter design: a **browser stand-in** (performs the authorization request and
returns the redirect), **inspectable secure storage**, and a **controllable clock
and network** (to pass token expiry or the offline limit without waiting, and to
simulate no connection). The runner must not bypass the library for the steps
under test.

"Advance past expiry" means moving the library's clock forward by more than the
access token lifetime (6 minutes), so the next `accessToken()` refreshes.

## Checks

### MC-01 Sign in

1. `signIn()` as `field.worker`.
2. The authorization request carries `response_type=code`, `code_challenge`,
   `code_challenge_method=S256`, `state`, the configured `redirect_uri`, and the
   scopes `openid offline_access identity:read`.
3. It resolves with a user whose subject is the Keycloak user ID and whose
   username is `field.worker`.
4. Secure storage holds the refresh token, and it is an offline token
   (`typ: Offline`). The access token is not written to storage.
5. The access token's audience includes `moh-platform-api`.
6. `access()` returns roles `[screener]`, permissions
   `[screening.read, screening.write]`, the same subject, and is not marked offline.
7. Exactly one access check was made.

**MC-01b** An authorization request without PKCE is refused by the realm
(redirect with `error=invalid_request`). This checks the realm, not the library,
and guards the test setup.

### MC-02 Refresh

1. Sign in; read `accessToken()`.
2. Advance past expiry; call `accessToken()` ten times concurrently.
3. All calls return the same new token; exactly one refresh request reached
   Keycloak (single flight) and exactly one access check followed it.
4. `access()` is not marked offline.

### MC-03 Suspended user locked out within one refresh

1. Sign in as `suspend.me`; suspend them (the portal disables the Keycloak account).
2. Advance past expiry; `accessToken()` fails with `suspended`.
3. `onSessionEnded` was called once with `suspended`; secure storage is empty;
   the current user is none.

### MC-04 Sign-out revokes the refresh token and ends the session

1. Sign in; keep a copy of the stored refresh token; `signOut()`.
2. Secure storage is empty.
3. A revocation request (`token_type_hint=refresh_token`) was sent, and the kept
   refresh token is refused by Keycloak (`invalid_grant`).
4. The end-session request redirected back to the app.
5. `accessToken()` fails with `session_ended`; `onSessionEnded` was **not** called
   (the person signed out themselves).
6. Signing in again shows the Keycloak login form (the browser session is gone).

**MC-04b** With no browser step available (a library whose platform cannot open
the end-session page), `signOut()` still revokes the refresh token and clears storage.

### MC-05 Offline within the limit

1. Sign in; cut the network; advance 29 days.
2. `accessToken()` fails with `network`; the session is kept (current user
   present, `onSessionEnded` not called).
3. `access()` returns the cached decision marked offline.
4. Restore the network: `accessToken()` succeeds and `access()` is no longer offline.

### MC-06 Offline limit enforced

1. Sign in; cut the network; advance 30 days and 1 minute (default limit 30 days).
2. `accessToken()` fails with `offline_too_long`; `onSessionEnded` was called
   with `offline_too_long`; secure storage is empty.
3. With `offlineLimitDays: 1`, Keycloak reachable but the portal not: after 12
   hours `accessToken()` succeeds and `access()` is marked offline; after 25 hours
   it fails with `offline_too_long`.

### MC-07 Not assigned

1. `signIn()` as `never.assigned` fails with `not_assigned` and stores nothing.
2. Sign in as `unassign.me`; remove their access in the portal; advance past expiry.
3. `accessToken()` fails with `not_assigned`; `onSessionEnded` was called with
   `not_assigned`; secure storage is empty; the old refresh token was revoked
   (Keycloak refuses it).

### MC-08 Session ended by an administrator

1. Sign in as `end.sessions`; end their sessions in the portal (Keycloak logout
   plus revoking the mobile client's offline tokens).
2. Advance past expiry; `accessToken()` fails with `session_ended`;
   `onSessionEnded` was called with `session_ended`.

### MC-09 Network errors

1. With the portal unreachable, `signIn()` fails with `network` and stores nothing.
2. With Keycloak unreachable, `signIn()` fails with `network` and stores nothing.

## Error mapping the checks rely on

| Situation | Code | Session |
| --- | --- | --- |
| Refresh answered `invalid_grant` with "disabled" in the description | `suspended` | ended |
| Portal 403 with `ACCOUNT_SUSPENDED` / `USER_SUSPENDED` | `suspended` | ended |
| Refresh answered any other 4xx (`invalid_grant` "Session not active", revoked, …) | `session_ended` | ended |
| Portal 401 `INVALID_IDENTITY` right after a refresh | `session_ended` | ended |
| Portal 403 `APPLICATION_ACCESS_DENIED` (or other 4xx) | `not_assigned` | ended |
| No answer, timeout, 5xx or 429 from Keycloak or the portal, within the offline limit | `network` | kept |
| Same, past the offline limit | `offline_too_long` | ended |
