# Application identity and authorization contract (v1)

This page defines how external applications, hosted modules, phone apps and machine identities
authenticate to the portal's platform APIs, for application developers and the
operators who configure Keycloak and the platform server. For the step-by-step
procedure, see the [onboarding handbook](platform-onboarding.md).
For a practical guide to calling these endpoints from another repository's backend
(tokens, examples, errors and retries), see
[Platform API for application backends](integrations/platform-api.md).

## Responsibilities

The portal remains the identity/governance entry point. External backends enforce their own business authorization. Hosted modules use the shell's existing `@moh-sso/auth` context and route guards; their backend endpoints also require permissions. No browser receives a service-account secret or the portal's administrative credentials.

## External applications

### Interactive client

Register one Keycloak interactive client per external application, with its client ID matching the application registry ID. Use authorization code flow with PKCE S256, exact redirect URI allowlists, state and nonce checks, and issuer/audience/signature/time validation in the application's OIDC library. Keep tokens in a backend session using Secure/HttpOnly/SameSite cookies where a backend is available. Use the realm's discovery document; do not copy another application's session cookie or access token storage.

### Access decisions

External backends can obtain a current application-specific access decision with:

`GET /api/v1/platform/applications/:clientId/access`

Supply the user's access token as a Bearer header. The token must:

- be active at Keycloak;
- have the configured issuer and platform API audience;
- contain `identity:read` in its scope;
- have been issued to this application's interactive client; for a hosted module, to
  the browser client its active manifest declares as `launch.config.keycloakClientId`;
  or, for a phone app, to a public client its active manifest lists under
  `spec.mobile.clients` (see [Mobile apps](#mobile-apps-v1)). A declared client is
  never another registered application's client, and a mobile client listed by two
  applications counts for neither.

Configure the application's Keycloak scope mappers to include a nonempty `sub` plus its resource roles/realm roles in introspection. Retain the default `basic` scope on current Keycloak realms, or add an explicit subject mapper when integrating an older/custom realm that lacks it. A valid issuer/audience alone is insufficient without the user subject.

The response contains the subject, access roles and permissions for this application only. Unknown, inactive, unassigned or machine identities are rejected. A realm-wide administrative permission does not automatically bypass application access roles here.

Make this decision for each protected operation when immediate portal suspension enforcement is needed. Fail closed when the decision service is unavailable. This endpoint is an authorization dependency, not an authentication callback or a token exchange service. Do not expose it as an unauthenticated proxy in your application.

### Logout and role changes

Log out through the OIDC library and end the application's local session. Portal logout alone cannot delete independently owned external sessions. Use back-channel logout where supported, or require fresh access decisions for operations. Changes to Keycloak role claims can remain visible in already issued tokens until token expiry/revocation; portal-side role mappings, identity grants and lifecycle status are read on every request. Do not promise that editing an identity-provider role rewrites an existing token.

## Mobile apps (v1)

This section is the contract every MoH phone app (React Native, Flutter or Kotlin)
follows to sign in through the portal's Keycloak and get its access from the portal.
The app's own backend, the portal's platform API and Keycloak all see the same
user token; no app keeps its own passwords once it follows this contract.

### Keycloak client

Register one **public** Keycloak client per phone app, named `<application>-mobile`
(for example `poesgo-mobile` and `clims-mobile`), separate from the application's web
client:

| Setting | Value |
| --- | --- |
| Client authentication | Off: a phone app cannot keep a secret, so the client has none |
| Flows | Standard flow (authorization code) only. Implicit, direct access (password) grants, device flow and service accounts off |
| PKCE | `S256`, required |
| Valid redirect URIs | Exact: `ug.go.health.<app>:/oauth/callback`, or a verified Android App Link / iOS Universal Link on the application's domain. No wildcards |
| Post-logout redirect URIs | Exact: `ug.go.health.<app>:/oauth/logout` (or the verified link) |
| Web origins | None |
| Full scope allowed | Off; scope only the application's access roles onto the client (Client scopes → dedicated scope → Scope) |
| Default client scopes | `basic`, `profile`, `email`, `roles` |
| Optional client scopes | `offline_access`, `identity:read` |
| Mappers | Audience `<application>` and audience of the platform API (`PLATFORM_AUTH_AUDIENCE`, default `moh-platform-api`); the application's client roles in the claim its backend reads (for example `poesgo_roles`); `sub` and `auth_time` (from `basic`, plus explicit subject and `AUTH_TIME` session-note mappers for realms without it). Access tokens must carry `sid` and `auth_time`, which app backends check revocation against: do not turn on lightweight access tokens |
| Offline session | Client attributes `client.offline.session.idle.timeout` and `client.offline.session.max.lifespan`; see [Offline limit](#offline-limit) |
| Back-channel logout | The application backend's back-channel logout URL, session required |

The app signs in in the **system browser** (Android Custom Tabs, iOS
`ASWebAuthenticationSession`), never in an embedded web view, so the person types the
password only into the portal's sign-in page and keeps one Keycloak session across apps.
Use the realm's discovery document; check `state`, and the ID token's issuer, audience,
`nonce` and expiry.

### Register the client with the application

List the client in the application's manifest and import it (see
[Application manifests](application-manifests.md#spec)):

```yaml
spec:
  mobile:
    clients:
      - keycloakClientId: poesgo-mobile
        platforms: [android]
```

`spec.mobile.clients` takes 1–4 clients, each with a lowercase Keycloak client ID and
`platforms` of `android`, `ios` or both. A mobile client cannot be the application's own
client, its hosted module's browser client, another registered application's client, or
a client another application already lists. Until the client is listed and the
application is active, the access decision refuses its tokens.

### Scopes

Request `openid offline_access identity:read`. The platform audience comes from the
client's audience mapper. `offline_access` gives a refresh token that survives the
browser session; `identity:read` lets the token call the access decision.

### Access decision

After sign-in, and again after **every** token refresh, call
`GET /api/v1/platform/applications/<application>/access` with the new access token (see
[Access decisions](#access-decisions)). Use the roles and permissions in the response;
they are this application's only. If the portal refuses (403 or 401), the person is
signed out: run [sign-out](#sign-out) and show the matching error below. The app's
backend accepts the same portal access token directly: it validates issuer, signature,
expiry and its own audience (or introspects), and may make the same access decision
itself. No token exchange and no second password.

### Token storage

Keep the refresh token only in the platform's hardware-backed store: Android Keystore
(for example through EncryptedSharedPreferences) or the iOS Keychain
(`kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly`). Never in plain preferences,
files, logs, crash reports or backups. Keep the access token in memory.

### Offline limit

A phone app can keep working without a network, but not forever. The limit is
configurable per client and defaults to **30 days**: the client's offline session
idle timeout and offline session max lifespan (`2592000` seconds). The realm's
**Offline Session Max Limited** must be on for the max lifespan to apply, and a client
value cannot exceed the realm's. Past the limit Keycloak refuses the refresh token and
the person signs in again (`offline_too_long`). Within it, a network failure keeps the
last access decision; the app refreshes and asks again as soon as it is online.

### Sign-out

Sign-out does all three, in this order, and finishes locally even when offline:

1. End the Keycloak session: open the end-session endpoint with `id_token_hint` and the
   registered post-logout redirect URI in the system browser.
2. Revoke the refresh token at the revocation endpoint
   (`token_type_hint=refresh_token`, `client_id`).
3. Clear the Keystore/Keychain entry and every cached token, decision and user data
   the app treats as private.

### Back-channel logout

Set the mobile client's back-channel logout URL to the application backend's endpoint,
with the session ID required. When the person's Keycloak session ends (portal
sign-out, an administrator's sign-out, or account suspension), Keycloak posts a logout
token whose `aud` is the mobile client; the backend ends the session or cached
decision it holds for that `sid` and `sub`, so the app's next call fails and the app
signs out (`session_ended`).

### Errors

Every library reports exactly these errors, so each app shows the same messages:

| Error | When |
| --- | --- |
| `suspended` | Keycloak refuses sign-in or refresh because the account is disabled |
| `session_ended` | The session was ended elsewhere: refresh refused as revoked or not active, back-channel logout, or the access decision returns 401 |
| `offline_too_long` | The refresh token passed the offline limit |
| `not_assigned` | The access decision returns 403: the person has no access role for this application, or the application is suspended in the portal |
| `network` | Keycloak or the portal cannot be reached, or the portal returns 503. Not a sign-out: the app keeps the last decision within the offline limit, but cannot complete a first sign-in |

Keycloak and portal answers map to these errors as follows:

| Answer | Error |
| --- | --- |
| Keycloak refresh returns `invalid_grant` with a description containing "disabled" | `suspended` |
| Keycloak refresh returns any other `invalid_grant` before the offline limit | `session_ended` |
| Any refusal or failure after the offline limit has passed | `offline_too_long` |
| Portal access decision returns 401 | `session_ended` |
| Portal access decision returns 403 | `not_assigned` |
| No answer, a 5xx or a 429, from Keycloak or the portal | `network` (or `offline_too_long` past the limit) |

### Library interface

Besides sign-in, refresh, the access decision and sign-out, every library offers:

- `currentUser()`: the stored user, or null when no one is signed in. It reads local
  storage only and never calls the network, so an app can draw its first screen offline.
- A distinct **sign-in cancelled** outcome when the person closes the browser without
  signing in (React Native: `SignInCancelledError`). It is not one of the five session
  errors above: nothing was signed out, and the app simply stays on its sign-in screen.

### Libraries

- **React Native:** `@moh-sso/mobile-auth` (planned first), wrapping the system-browser
  flow, secure storage, refresh, access decision, sign-out and the error list above.
- **Flutter:** `moh_portal_auth` (planned later).
- **Kotlin (Android):** `ug.go.health:portal-auth` (planned later).

Until a library exists for a stack, follow this section with a maintained OIDC library
(for example AppAuth) and the same error names.

## Machine identities

### Create the machine client

Create a separate confidential Keycloak client with service accounts enabled and browser/direct-access flows disabled. Its service-account subject must match the UUID assigned by Keycloak, and its username must be `service-account-<clientId>`. Do not grant it portal/admin roles. Obtain access tokens directly from Keycloak with client credentials, exclusively from a backend.

### Bind the client to an application

An operator with both `rbac:write` and `rbac:roles:write` binds that client to a registered application:

`PUT /api/v1/admin/platform/applications/:clientId/identities/:oauthClientId`

```json
{
  "subject": "00000000-0000-4000-8000-000000000001",
  "scopes": ["identity:read", "notifications:write", "notifications:read"],
  "enabled": true,
  "reason": "Approve the application's dedicated integration service account."
}
```

Use the actual Keycloak service-account subject, not the example UUID. A client binding cannot be reassigned to another application. Update the same endpoint with `enabled:false` to revoke it; empty scopes also remove all usable capabilities. Every mutation and its reason are audited in the same transaction. The registry never stores a client secret.

### Check identity and effective scopes

`GET /api/v1/platform/identity` returns the caller's application, service client, subject and effective scopes. Effective scopes are the intersection of the token's scopes and the registry grant. Applications must be enabled and `active`; suspended/retired applications and revoked bindings fail closed on the next request. There is no local positive authorization cache. In-flight operations can finish before a concurrent revocation.

### Authentication rules for platform endpoints

All platform service endpoints accept only Bearer access tokens. Browser cookies, development auth bypass, refresh tokens and arbitrary JWT claims are not authentication mechanisms for these endpoints. Token introspection validates active state, token type, issuer, audience, subject, client identity, expiry and not-before. Timeouts, oversized/malformed responses and redirects fail closed. Machine identities never gain portal permissions from these endpoints.

## Identity reconciliation (CLIMS, POES)

For onboarding CLIMS and POES end to end, start with [Connected applications](integrations/connected-applications.md), which has both applications' values side by side, the credentials each party holds, and the registration steps.

The backend CLI links accounts that already exist in an external application to their Keycloak users. `clims-identity-sync` and `poes-identity-sync` preview matches page by page and apply one reviewed link at a time; they never create Keycloak users.

Each application has a dedicated machine client, `clims-identity-sync` and `poesgo-identity-sync`, defined in that application repository's `infra/sso/` import files (the portal's realm exports no longer define them). These are confidential clients with only service accounts enabled and `fullScopeAllowed: false`. Each service account holds only its application's `identity_sync` client role, and an audience mapper adds the application's client ID (`clims` or `poesgo`) to the token's `aud`. The application's `/api/v1/internal/identity-sync` endpoints must require that audience and role. The role has no portal permissions and must not be assigned to people.

Configure the CLI with:

- `KEYCLOAK_BASE_URL` (HTTPS), `KEYCLOAK_REALM`, `KEYCLOAK_ADMIN_CLIENT_ID`, `KEYCLOAK_ADMIN_CLIENT_SECRET`: operator credentials used to look up users and grant `<clientId>_access`. `KEYCLOAK_BASE_URL` can be an internal address; admin API and token requests go there.
- `KEYCLOAK_EXTERNAL_URL` (HTTPS): the public Keycloak URL. The issuer written into each identity link is `<KEYCLOAK_EXTERNAL_URL>/realms/<realm>`, which must equal the `iss` claim in users' ID tokens at the application. When it is unset the CLI falls back to `KEYCLOAK_BASE_URL`, which is only correct when that is the public URL. The CLI prints the issuer it uses on stderr; check it before applying links.
- `CLIMS_SYNC_ORIGIN` / `POES_SYNC_ORIGIN`: the application's HTTPS origin, for example `https://clims.health.go.ug`.
- `CLIMS_SYNC_CLIENT_ID` + `CLIMS_SYNC_CLIENT_SECRET` / `POES_SYNC_CLIENT_ID` + `POES_SYNC_CLIENT_SECRET`: the identity-sync client's credentials. The CLI requests tokens from `<KEYCLOAK_BASE_URL>/realms/<realm>/protocol/openid-connect/token` with the client-credentials grant and caches each one until 30 seconds before it expires. Run Keycloak with a fixed public hostname (`KC_HOSTNAME`) so these tokens carry the public issuer even when requested through the internal URL.
- `CLIMS_SYNC_ACCESS_TOKEN` / `POES_SYNC_ACCESS_TOKEN` (optional fallback): a pre-minted token. It is used only when no sync client ID or secret is set.

```sh
moh-sso clims-identity-sync --limit 25                 # preview
moh-sso clims-identity-sync --after <cursor>           # next page
moh-sso clims-identity-sync --apply-account <id> --approved-subject <keycloak-user-id>
```

Apply re-runs the preview and refuses if the current match no longer equals the approved subject. Matching uses enabled Keycloak users with a verified email only. Rotate the sync client secret in Keycloak, outside this repository.

## Platform server setup

Configure these additional environment variables:

- `PLATFORM_AUTH_CLIENT_ID`: a dedicated confidential client that the backend uses to call token introspection. It has no default, and the checked-in realm exports do not define such a client; create it in Keycloak.
- `PLATFORM_AUTH_CLIENT_SECRET`: its secret, supplied through the deployment's secret mechanism. The backend container entrypoint (`infra/docker/backend/entrypoint.sh`) also reads it from the file named by `PLATFORM_AUTH_CLIENT_SECRET_FILE`.
- `PLATFORM_AUTH_AUDIENCE`: the audience every token must carry; defaults to `moh-platform-api`.

The issuer comes from `KEYCLOAK_EXTERNAL_URL` and `KEYCLOAK_REALM`. Introspection uses `KEYCLOAK_BASE_URL`/`KEYCLOAK_INTERNAL_URL` and the realm's `/protocol/openid-connect/token/introspect` endpoint. Use HTTPS or a protected internal transport consistent with the existing deployment. Never redirect the introspection endpoint. Configure the platform audience mapper and include the introspecting client's audience as required by your deployed Keycloak version. Configure the capability client scopes with **Include in token scope** enabled. Configure role mappers for external interactive access decisions.

Missing introspection credentials disable the new platform endpoints with 503; they do not prevent existing portal routes from starting. Migration 49 adds bindings without changing existing sessions or role assignments. Roll back new service consumers before dropping bindings.

Keycloak endpoint reference: https://www.keycloak.org/securing-apps/oidc-layers
