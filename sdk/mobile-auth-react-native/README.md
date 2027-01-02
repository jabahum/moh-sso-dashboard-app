# @moh-sso/mobile-auth (React Native)

Integrated Health Portal sign-in for React Native / Expo phone apps. It
implements the mobile contract (v1) in
[docs/platform-identity.md](../../docs/platform-identity.md): one public Keycloak
client per app, authorization code + PKCE S256 in the system browser, the
refresh token kept only in the Keystore/Keychain, a portal access check after
sign-in and on every refresh, an offline limit, and sign-out that revokes the
refresh token. The Flutter and Kotlin libraries use the same call names and error
codes, and all of them must pass the [conformance suite](../mobile-conformance/).

Works with Expo SDK 58 / React Native 0.88 (what POES and CLIMS mobile use).

> Status: 0.1.0, not yet published to npm. See [Publishing](#publishing).

## Install

```sh
npx expo install expo-auth-session expo-web-browser expo-secure-store expo-crypto
npm install @moh-sso/mobile-auth
```

Register the redirect scheme in `app.json`:

```json
{ "expo": { "scheme": "ug.go.health.poesgo" } }
```

## Use

```ts
import * as Auth from "@moh-sso/mobile-auth";

Auth.configure({
  issuer: "https://sso.health.go.ug/realms/MoH",
  clientId: "poesgo-mobile",
  redirectUri: "ug.go.health.poesgo:/oauth/callback",
  portalApiBase: "https://portals.health.go.ug",
  // scopes: default ["openid", "offline_access", "identity:read"]; add the
  //         platform audience scope if the realm does not give it by default
  // offlineLimitDays: default 30
});

Auth.onSessionEnded((error) => {
  // error.code: "suspended" | "session_ended" | "offline_too_long" | "not_assigned"
  showSignInScreen(error.message);
});

const user = await Auth.currentUser();       // stored session or null, no network
const signedIn = user ?? (await Auth.signIn()); // opens the system browser

// Calling your API
const token = await Auth.accessToken();      // refreshes itself, one refresh at a time
await fetch(`${API}/screenings`, { headers: { Authorization: `Bearer ${token}` } });

// What may this person do in this app?
const { roles, permissions, healthContexts, offline } = await Auth.access();

await Auth.signOut();
```

## API

| Call | Returns | Notes |
| --- | --- | --- |
| `configure({ issuer, clientId, redirectUri, portalApiBase, scopes?, offlineLimitDays? })` | `void` | Once at start. Also accepts `applicationId?` (see open points) and `requestTimeoutMs?` (default 15000). |
| `signIn()` | `Promise<MobileAuthUser>` | System browser, PKCE S256, then an access check. Nothing is stored unless the portal allows access. Rejects with `SignInCancelledError` if the person closes the browser. |
| `accessToken()` | `Promise<string>` | A valid access token. Refreshes when expired (30 s early); concurrent callers share one refresh; every refresh is followed by an access check. |
| `access()` | `Promise<MobileAuthAccess>` | `{ applicationId, subject, roles, permissions, healthContexts, activeContextId?, checkedAt, offline }`. While offline within the limit, the cached decision with `offline: true`. |
| `signOut()` | `Promise<void>` | Clears storage, revokes the refresh token, opens Keycloak's end-session page. Local state is cleared even offline. |
| `onSessionEnded(callback)` | unsubscribe function | Called when the session ends on its own (not on `signOut`). May be registered before `configure`. |
| `currentUser()` | `Promise<MobileAuthUser \| null>` | Extra to the contract (see open points): the stored person, no network. |

`MobileAuthUser` is `{ subject, username?, name?, email? }`, from the ID token.

### Errors

Every failure is a `MobileAuthError` with one of the fixed codes:

| Code | Meaning | Signed out? |
| --- | --- | --- |
| `suspended` | The account is disabled (suspended in the portal). | yes |
| `session_ended` | The Keycloak session is gone: ended by an administrator, expired, revoked. | yes |
| `offline_too_long` | The portal could not be reached and the last successful check is older than `offlineLimitDays`. | yes |
| `not_assigned` | The person has no access to this app in the portal. | yes |
| `network` | Keycloak or the portal could not be reached (or answered 5xx/429). | **no**: keep working offline |

When a code that signs out is raised by `accessToken()` or `access()`, the
library has already cleared storage and called `onSessionEnded`. `signIn()`
failures do not call `onSessionEnded` (there was no session).

### Offline

The limit counts from the last time both a refresh and an access check
succeeded (or sign-in). Within it, `accessToken()` rejects with `network` when it
needs a refresh it cannot get, and `access()` returns the cached decision with
`offline: true`, so the app can keep working on local data. If Keycloak answers
but the portal does not, `accessToken()` still returns the new token and
`access()` is marked offline. Past the limit the next attempt ends the session
with `offline_too_long`.

### Storage

Secure storage (`expo-secure-store`, `AFTER_FIRST_UNLOCK_THIS_DEVICE_ONLY`) holds
four items under `moh-sso.<clientId>.*`: the refresh token, the ID token (for
the end-session hint), the person and the last check time, and the cached access
decision. The access token is kept in memory only.

## Design

```
src/core/   plain TypeScript, no React Native imports
  client.ts   token lifecycle, single-flight refresh, offline limit, access checks
  errors.ts   the fixed codes and the Keycloak / portal error mapping
  http.ts     fetch with timeout; only "no answer" counts as a transport failure
src/expo/adapter.ts   expo-auth-session (PKCE, state), expo-web-browser, expo-secure-store
src/index.ts          the default instance: configure, signIn, accessToken, access, signOut, onSessionEnded
```

The core talks to the platform only through `PlatformAdapter`
(`authorize`, `endSession?`, `storage`, `fetch?`, `now?`). The Expo adapter does
the browser step with `AuthRequest` (PKCE S256, state check, nonce); the core
exchanges the code, refreshes, revokes and calls the portal with `fetch`, so all
of that is covered by unit tests and the conformance suite without a device.
`@moh-sso/mobile-auth/core` exports the core without Expo for custom adapters.

The ID token's claims are read without a signature check: it comes straight
from the token endpoint over TLS (OpenID Connect Core 3.1.3.7); issuer, audience
and nonce are checked. `issuer` and `portalApiBase` must be HTTPS, except
loopback hosts (`localhost`, `127.0.0.1`, `10.0.2.2`) for development.

## Develop

```sh
cd sdk/mobile-auth-react-native
npm ci
npm run check         # typecheck, unit tests (Vitest), build to dist/
npm run conformance   # Docker: Keycloak + stand-in portal + the checklist
```

This package lives outside the frontend npm workspace and is not part of the
portal's frontend release (not in `distribution.json` or changesets).

## Publishing

Not published yet. When the first app (POES or CLIMS mobile) is ready to adopt
it, it will be published to npm as `@moh-sso/mobile-auth` under the same
`@moh-sso` organisation as the portal packages:

1. A PR bumps `version` in `package.json` (semver; the contract version is
   recorded in the changelog entry), removes `"private": true` on the first
   release, and passes `npm run check` and the conformance job.
2. After merge, a maintainer tags `mobile-auth-rn-v<version>`; a release workflow
   (to be added with the first release) runs `npm run check` and the conformance
   suite again and then `npm publish --provenance --access public` from
   `sdk/mobile-auth-react-native` with the org's npm automation token.
3. Apps pin an exact version and upgrade deliberately; a change to the contract
   is a major version in every platform library at once.

Until then, apps can try it with `npm pack` from this folder and install the
tarball.

## Open points

- **Access-decision path for a separate mobile client.** The path uses
  `clientId` (`poesgo-mobile`). Today the portal accepts only tokens issued to the
  application's own client ID (or a hosted module's declared browser client), so
  either the mobile client becomes an accepted client of the application in the
  registry (Phase 2) or apps set `applicationId: "poesgo"`. The option exists for
  that case.
- **Suspended versus not assigned at the portal.** The portal answers both with
  `403 APPLICATION_ACCESS_DENIED`. Suspension is still reported correctly because
  the portal disables the Keycloak account and the next refresh says "User
  disabled". A distinct portal code (`ACCOUNT_SUSPENDED`) is already mapped if the
  portal adds one.
- **"End sessions" leaves phones signed in.** Keycloak's admin logout, which the
  portal's End sessions uses, does not end offline sessions, so a phone's refresh
  token keeps working. The suite shows it; the portal should also revoke the
  mobile clients' offline tokens (for example by deleting the client consent).
- **Contract additions.** `currentUser()` (needed to know at start whether
  someone is signed in) and `SignInCancelledError` (closing the browser is not one
  of the five codes) should be added to the contract so the other libraries match.
