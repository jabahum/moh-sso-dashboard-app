# Mobile sign-in conformance suite

One test environment and one checklist ([CHECKLIST.md](CHECKLIST.md)) that every
portal mobile sign-in library must pass: `@moh-sso/mobile-auth` for React Native
today, Flutter and Kotlin libraries later.

**Test only.** Every password and client secret in this folder is a published
test value. Ports bind to `127.0.0.1`.

## What is in it

| Path | What |
| --- | --- |
| `compose.yaml` | Keycloak 26 (`:18180`) and the stand-in portal (`:18181`) |
| `keycloak/realm-mobile-conformance.json` | Realm `mobile-conformance`: public client `conformance-mobile` (PKCE S256 required, offline access), confidential `conformance-portal` (introspection and user admin), test users |
| `portal/server.mjs` | Stand-in portal (Node, no dependencies): the access-decision endpoint with the real portal's checks and answers, plus test controls to suspend, unassign and end sessions |
| `CHECKLIST.md` | The language-neutral checks (MC-01 … MC-09) |
| `runners/react-native/` | Runner for `@moh-sso/mobile-auth`: drives the library core with a headless adapter (`node --test`) |
| `run.sh` | Start the stack, build the library, run the runner, remove the stack |

## Run it

Needs Docker and Node 22.

```sh
sdk/mobile-conformance/run.sh
# or, from the library:
npm --prefix sdk/mobile-auth-react-native run conformance
```

`KEEP_STACK=1 sdk/mobile-conformance/run.sh` leaves the stack running, so the
runner can be repeated quickly:

```sh
node --test --test-reporter=spec sdk/mobile-conformance/runners/react-native/run.mjs
docker compose -f sdk/mobile-conformance/compose.yaml down -v
```

CI runs it in `.github/workflows/mobile-sdk.yml` on changes under `sdk/`.

## How the runner signs in without a phone

The library keeps every platform call behind an adapter (browser, secure
storage, fetch, clock). The runner supplies a headless adapter
(`runners/react-native/headless.mjs`):

- **Browser:** it does what a person does in the system browser, over plain HTTP.
  It opens the authorization URL (auth code, PKCE S256, state, nonce), reads
  Keycloak's login form, posts the username and password, and stops at the
  redirect to `ug.go.health.conformance:/oauth/callback`, checking the state. A
  cookie jar keeps the Keycloak browser session, so sign-out can check the
  session really ended. This was chosen over token exchange or the password
  grant because it uses the exact flow and client settings a phone uses (the
  client has direct access grants turned off) and needs no extra Keycloak
  features.
- **Secure storage:** an in-memory map the runner can inspect.
- **Network and clock:** a fetch wrapper that can cut the connection per host,
  and a clock the runner moves forward to pass token expiry or the offline limit.

Everything else (code exchange, refresh, revocation, access checks, error
mapping, offline limit) is the library's own code talking to the real Keycloak
and the stand-in portal.

## Adding a runner for another library

1. Build the library with the same adapter seams: a browser step that returns the
   redirect, a storage interface, and an injectable clock and HTTP client.
2. Port `headless.mjs` (the login-form walk is about 60 lines) and write one test
   per checklist item, named by its ID (`MC-01` …).
3. Put it in `runners/<platform>/` and add it to `run.sh` and the CI workflow.

A library passes when every item in the checklist passes against this stack.

## The stand-in portal

It answers `GET /api/v1/platform/applications/{clientId}/access` like the real
portal (`backend/internal/features/platform`): Keycloak introspection, the
`moh-platform-api` audience, the `identity:read` scope, a token issued to the
app's own client, then the person's roles. It returns the same envelope
(`{ success, data: { applicationId, subject, roles, permissions, healthContexts } }`)
and errors (`401 INVALID_IDENTITY`, `403 APPLICATION_ACCESS_DENIED`,
`503 PLATFORM_UNAVAILABLE`).

Suspending a person disables the Keycloak account, as the portal does. Ending a
person's sessions calls Keycloak's admin logout **and** revokes the mobile
client's offline tokens: admin logout alone leaves offline sessions (phones)
signed in. See the open point in the library README.
