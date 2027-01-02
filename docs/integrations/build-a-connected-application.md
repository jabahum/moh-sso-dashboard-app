# Build a connected application (start here)

**Read this first** if you are a developer connecting an application that has
its own user accounts to the Integrated Health Portal: sign-in with the
portal's Keycloak, identity sync with the dashboard, and logout. It takes you
from nothing to an application that passes the conformance suite, step by
step. Digital Timesheets was built this way, and is the example throughout.

:::tip[The one rule]

**Use the portal's core module. Don't write sign-in, identity sync or logout
yourself.**

Core holds every security rule: what to check in a token, in which order,
what to refuse, and what each answer must look like. You write only what is
specific to your application: where your accounts live, what makes one
eligible, and how your sessions end. That keeps every application behaving the
same, and a rule fixed in core is fixed for everyone.

:::

CLIMS and POES were connected before core had these packages, so they wrote
their own. Don't copy their sign-in or sync code. Copy the Timesheets pattern
below.

## 1. How it fits together

```mermaid
sequenceDiagram
    autonumber
    actor P as Person
    participant Portal as Portal / dashboard
    participant KC as Keycloak
    participant App as Your application

    Note over Portal,App: Once per account: identity sync (core identitysync/adapter)
    Portal->>App: GET /accounts (sync client token)
    App-->>Portal: eligible accounts with email and current link
    Portal->>App: PUT /accounts/{id}/identity, after an operator reviews the match
    App-->>Portal: linked (Keycloak subject is stored against the account)

    Note over P,App: Every sign-in (core appauth/signin)
    P->>App: open /auth/sso/start
    App->>KC: redirect: code flow, PKCE S256, state, nonce
    KC-->>App: /auth/sso/callback?code=...
    App->>KC: exchange code (client secret + PKCE verifier)
    App->>App: Gate: token checks, access role, linked eligible account
    App-->>P: your normal session

    Note over KC,App: Logout and access removal
    KC->>App: POST /auth/sso/backchannel-logout (core appauth/backchannel)
    Portal->>App: POST /sessions/revoke (access removed)
    App->>App: end that person's sessions
```

**Who owns what:**
- **Your application** owns accounts and local roles.
- **Keycloak** owns identities and the `<app>_access` role.
- **The dashboard** decides which Keycloak identity belongs to which account,
  and records that link in your application through identity sync.

Sign-in only *uses* the link. It never makes one.

## 2. What core gives you, and what you write

| Piece | Core package | You write |
| --- | --- | --- |
| Identity-sync API (`/api/v1/internal/identity-sync`) | `identitysync/adapter`: all HTTP, auth checks, validation, limits, status codes | `adapter.Store` (3 methods over your tables), and a token verifier using your OIDC library |
| Sign-in | `appauth/signin`: `NewFlow`, `AuthorizationURL`, `ParseFlow`, `Gate.Admit` | Two routes (start, callback), `signin.Accounts` (one lookup), starting your session |
| Back-channel logout | `appauth/backchannel`: the whole handler | A function that ends a person's sessions |
| Test session probe | `identitysync/adapter` mounts it | `adapter.SessionProbe` (create and check a session) |
| Phone app tokens on your API | `appauth/bearer`: signature, claims, portal decision, error codes | Wrapping your API routes, and the same `signin.Accounts` |
| Proving it works | `identitysync/conformance`, `infra/scripts/app-auth-lab.py` | Fixture accounts in your test database |

Core uses the Go standard library only, so it brings no third-party code into
your application. You pick the OIDC library (Timesheets uses
`github.com/coreos/go-oidc/v3` and `golang.org/x/oauth2`).

For an application that isn't written in Go, see [section 9](#9-not-written-in-go).

To see each flow step by step, with what core does and what you do at each
step, read [What core does: every flow](core-flows.md).

## 3. Agree the names first

Every name derives from your Keycloak client ID, written `<app>` below (for
example `digital-timesheets`). Agree these with the portal administrators
before writing code:

| Name | Example | What it is |
| --- | --- | --- |
| `<app>` | `digital-timesheets` | Confidential Keycloak client your application signs in with |
| `<app>-identity-sync` | `digital-timesheets-identity-sync` | Service client the dashboard calls your sync API with |
| `<app>_access` | `digital-timesheets_access` | Client role on `<app>`: who may sign in from the portal |
| `<app>_roles` | `digital-timesheets_roles` | ID-token claim that carries the person's `<app>` roles |
| `identity_sync` | | Client role on `<app>`, held only by the sync client's service account |
| Callback | `https://<host>/auth/sso/callback` | Exact redirect URI |
| Back-channel logout | `https://<host>/auth/sso/backchannel-logout` | Called by Keycloak, server to server |
| Sync base | `https://<host>/api/v1/internal/identity-sync` | Called by the dashboard |
| `<app>-mobile` | `poesgo-mobile` | Public Keycloak client your phone app signs in with (only if you have one) |
| `<app>-api` | `poesgo-api` | Audience your API requires in phone tokens |

## 4. Build it, step by step

Each step names the Timesheets file that does it, in the Timesheets
repository's `clinician/internals/` folder.

### Step 1: Add the core module

```sh
go get github.com/mohuganda/moh-sso-dashboard/backend/core@v0.2.0
go get github.com/coreos/go-oidc/v3/oidc golang.org/x/oauth2
```

Core needs Go 1.25.4 or later. To try unreleased core changes, point at a
checkout of this repository with a `replace` line in `go.mod`. A `replace` to
a local path builds only on your machine, so swap it for a released version
before you push.

### Step 2: Store the links

Add a table for links and a way to revoke sessions. Timesheets
(`models/portal_identity.go`):

```sql
CREATE TABLE IF NOT EXISTS portal_identities (
    user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    issuer     TEXT NOT NULL,
    subject    TEXT NOT NULL CHECK (char_length(subject) BETWEEN 1 AND 255),
    linked_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked_at TIMESTAMPTZ,              -- last session revocation
    PRIMARY KEY (user_id, issuer),       -- one identity per account
    UNIQUE (issuer, subject)             -- one account per identity
);
```

You also need a way to end **every** session of an account at once, including
mobile tokens and refresh tokens. Timesheets bumps a `users.token_version`
column that its session middleware and JWT middleware check on every request.

Decide what **eligible** means for your application, and use the same
definition everywhere. Timesheets: "a user tied to an employee who holds a
role". Disabled, locked or role-less accounts are not eligible.

### Step 3: Implement `adapter.Store`

Three methods. Timesheets: `portalsso/store.go`.

```go
type syncStore struct{ db *sql.DB; issuer string }

// Eligible accounts in ascending ID order, after cursor, at most limit, each
// with its link for this issuer. NextCursor is empty on the last page.
func (s *syncStore) ListEligibleAccounts(ctx context.Context, cursor string, limit int) (identitysync.AccountPage, error)

// In ONE transaction: the account exists and is eligible, then link it.
// nil if linked now or already linked to exactly this identity;
// identitysync.ErrAccountNotFound if missing or ineligible;
// identitysync.ErrLinkConflict for any other existing link. Never replace a
// link, never grant roles.
func (s *syncStore) LinkIdentity(ctx context.Context, accountID string, id identitysync.Identity) error

// End every session and token of the account linked to id and record the
// time (revoked_at). nil when the identity isn't linked. Keep the link.
func (s *syncStore) RevokeSessions(ctx context.Context, id identitysync.Identity) error
```

Return `adapter.ErrInvalidCursor` for a cursor you can't read, and
`adapter.ErrUnavailable` when the database is down (the adapter answers 503
with `Retry-After`). The adapter checks what your store returns, and answers
500 rather than send the dashboard a page that breaks the contract.

### Step 4: Verify access tokens and mount the adapter

The adapter needs your OIDC library to check the signature. It then applies
the contract's rules itself (audience, `azp`, `typ`, the `identity_sync`
role). Timesheets: `portalsso/verify.go`, `portalsso/portalsso.go`.

```go
verifier := provider.Verifier(&oidc.Config{SkipClientIDCheck: true, SupportedSigningAlgs: []string{oidc.RS256}})

sync, err := adapter.New(adapter.Config{
	Application:     "digital-timesheets",
	Issuer:          issuer, // exactly the discovery document's issuer, https
	SyncClientID:    "digital-timesheets-identity-sync",
	AccountIDFormat: identitysync.AccountIDPositiveInteger, // or AccountIDUUID / AccountIDOpaque
	Store:           store,
	Verifier: adapter.TokenVerifierFunc(func(ctx context.Context, raw string) (adapter.Claims, error) {
		tok, err := verifier.Verify(ctx, raw)
		if err != nil {
			return adapter.Claims{}, err // 401
		}
		// Copy iss, aud, azp, typ, exp, nbf and resource_access into adapter.Claims.
		...
	}),
	ProbeEnabled: adapter.ProbeEnabledFromEnv(os.Getenv), // step 8
	Probe:        probe,
})
mux.Handle(adapter.BasePath, sync)
mux.Handle(adapter.BasePath+"/", sync)
```

Mount it on both paths, with no redirect between them and no session cookies.

### Step 5: Sign-in routes

Timesheets: `portalsso/signin.go`.

```go
gate := signin.Gate{Issuer: issuer, ClientID: "digital-timesheets", Accounts: accounts, OnError: logError}

// GET /auth/sso/start
flow := signin.NewFlow()
http.SetCookie(w, &http.Cookie{Name: "app_sso_flow", Value: flow.String(), Path: "/auth/sso",
	MaxAge: signin.FlowMaxAge, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
http.Redirect(w, r, signin.AuthorizationURL(oauth.Endpoint.AuthURL, oauth.ClientID, oauth.RedirectURL, []string{"openid"}, flow), http.StatusFound)

// GET /auth/sso/callback
cookie, _ := r.Cookie("app_sso_flow")      // then delete the cookie straight away
flow, err := signin.ParseFlow(cookie.Value)
if err != nil || r.FormValue("code") == "" || !flow.MatchState(r.FormValue("state")) {
	refuse(w, r, signin.RefuseInvalid); return
}
token, err := oauth.Exchange(ctx, r.FormValue("code"), oauth2.VerifierOption(flow.Verifier))
raw, _ := token.Extra("id_token").(string)
idt, err := idVerifier.Verify(ctx, raw)    // signature, iss, aud, exp
accountID, refusal := gate.Admit(ctx, flow, signin.IDToken{
	Issuer: idt.Issuer, Subject: idt.Subject, Audience: idt.Audience, Nonce: idt.Nonce,
	AuthorizedParty: azp, IssuedAt: idt.IssuedAt,
	Roles: rolesFrom(idt, signin.RoleClaim("digital-timesheets")),
}, token.AccessToken)
if refusal != "" { refuse(w, r, refusal); return }
// Start your normal session for accountID, renewing the session token, as a
// password sign-in would. Then redirect to the home page.
```

Show a short message for each refusal, with no technical detail:

| Refusal | Tell the person |
| --- | --- |
| `invalid` | Sign-in didn't complete. Start again from the portal. |
| `denied` | Your account doesn't have access to this application. Ask your administrator. |
| `unavailable` | No account here is linked to your portal account yet. Ask your administrator to link it. |
| `failed` | Sign-in is unavailable right now. Try again in a moment. |

Never put tokens in URLs. Never accept a Keycloak token as your application's
own session.

### Step 6: `signin.Accounts`: the only lookup sign-in may do

```go
func (a *accounts) SignInAccount(ctx context.Context, issuer, subject string, issuedAt time.Time) (string, error) {
	// Find the account linked to (issuer, subject).
	//   no link                              -> signin.ErrNotLinked
	//   account not eligible today           -> signin.ErrIneligible
	//   issuedAt <= the account's revoked_at -> signin.ErrRevoked
	// Never look the person up by email. Never create or link an account here.
}
```

The `ErrRevoked` check stops a sign-in that was already under way when access
was removed from ending up with a live session.

### Step 7: Back-channel logout, and logout

Timesheets: `portalsso/portalsso.go`, `handlers/home.go`.

```go
logout, err := backchannel.New(backchannel.Config{
	Issuer: issuer, ClientIDs: []string{"digital-timesheets"},
	Verifier: logoutVerifier, // signature and issuer; logout tokens have no exp, so skip that check
	Revoker: backchannel.RevokerFunc(func(ctx context.Context, issuer, subject, sid string) error {
		return endAllSessions(ctx, issuer, subject) // the same as RevokeSessions
	}),
})
mux.Handle("POST /auth/sso/backchannel-logout", logout)
```

When your application runs several instances, give the handler a shared
`ReplayStore` (the default one is in memory).

When a person who signed in through the portal logs out of your application,
end your session, then redirect to Keycloak's `end_session_endpoint` with
`id_token_hint`, `client_id` and `post_logout_redirect_uri`. Keep the ID token
in the session for this.

### Step 8: The test-only session probe

The conformance suite uses the probe to prove that a revoke really ends a
session. It is mounted only when `IDENTITY_SYNC_TEST_PROBE=1`. Set that in
test environments only, never in production.

```go
type probe struct{ ... }
// Create a real session for the linked account, exactly as sign-in does; return its token.
func (p *probe) CreateTestSession(ctx context.Context, id identitysync.Identity) (string, error)
// Answer exactly what your session middleware would decide for this token.
func (p *probe) CheckTestSession(ctx context.Context, token string) (bool, error)
```

To make sure the probe and the middleware can't disagree, move the
middleware's check into a function that both call. Timesheets calls
`middleware.CheckSession` from both places. If your session middleware runs
on every route, read the probe's session from a fresh context; see
[section 8](#8-common-mistakes).

### Step 9: Configuration, and fail closed

| Setting | Value |
| --- | --- |
| `PORTAL_SSO_ENABLED` | `true` turns everything above on |
| `OIDC_ISSUER` | Exactly the realm's issuer. Must be `https://` |
| `OIDC_CLIENT_ID` / `OIDC_CLIENT_SECRET` | `<app>` and its secret. Only your server holds the secret |
| `IDENTITY_SYNC_CLIENT_ID` | `<app>-identity-sync` |
| `APP_BASE_URL` | Your origin, scheme and host only. HTTPS outside loopback |
| `OIDC_CA_FILE` | Optional PEM bundle for a Keycloak behind an internal CA |
| `IDENTITY_SYNC_TEST_PROBE` | `1` in test environments only |

When portal sign-in is on but a setting is missing or the issuer can't be
discovered, refuse to start. Don't start half-configured.

### Step 10: Accept tokens from your phone app

Skip this step if your application has no phone app.

Your phone app signs the person in through the portal's Keycloak with its own
public client, `<app>-mobile`, and sends the access token on every API call
as `Authorization: Bearer <token>`. Your API accepts that token directly with
`appauth/bearer`; there is no token exchange, and the phone never holds one of
your own tokens.

```go
phone, err := bearer.New(bearer.Config{
	Issuer:            issuer,                   // the same https issuer as sign-in
	Audience:          "poesgo-api",             // must be in the token's aud
	AuthorizedParties: []string{"poesgo-mobile"}, // the token's azp
	ApplicationID:     "poesgo",                 // your registry ID and web client
	Portal:            platformClient,           // *client.Client; asks the access decision
	AccessRole:        signin.AccessRole("poesgo"),
	Accounts:          accounts,                 // the same signin.Accounts as step 6
	HTTPClient:        keycloakClient,           // trusts OIDC_CA_FILE, if you use one
	OnError:           func(err error) { log.Print(err) },
})
```

Create one `Verifier` when the application starts and reuse it: it caches the
issuer's keys and the portal's decisions.

With `net/http`, wrap the phone API and read the person in handlers:

```go
mux.Handle("/api/mobile/", phone.Middleware(mobileAPI))

person, _ := bearer.FromContext(r.Context())
// person.AccountID, person.Subject, person.Roles, person.HasPermission("...")
```

With Fiber (POES, CLIMS) or any other framework, call `Authenticate` and
answer refusals with `ErrorResponse`. This is Fiber v3; with v2, take a
`*fiber.Ctx` and pass `c.UserContext()`:

```go
func phoneAuth(v *bearer.Verifier) fiber.Handler {
	return func(c fiber.Ctx) error {
		person, err := v.Authenticate(c.Context(), c.Get("Authorization"))
		if err != nil {
			status, challenge, body := bearer.ErrorResponse(err)
			c.Set("Cache-Control", "no-store")
			if challenge != "" {
				c.Set("WWW-Authenticate", challenge)
			}
			c.Set("Content-Type", "application/json")
			return c.Status(status).Send(body)
		}
		c.Locals("person", person)
		return c.Next()
	}
}
```

Every refusal is a JSON body `{"error":"<code>"}` with one of the mobile
contract's codes. The phone app acts on the code:

| Code | Status | When | The phone app |
| --- | --- | --- | --- |
| `invalid_token` | 401 | No token, bad signature, unknown key, wrong issuer, audience, `azp` or type (an ID or refresh token), not yet valid | Signs the person in again |
| `token_expired` | 401 | A correctly signed token past `exp` (30 s leeway by default) | Refreshes the token and retries once |
| `session_ended` | 401 | The portal no longer accepts the token (signed out, session ended by an administrator, or account disabled in Keycloak), or your `Accounts` says `ErrRevoked` | Signs the person in again |
| `suspended` | 403 | Your `Accounts` says `ErrIneligible`: the linked account is disabled or locked in your application | Shows that the account is suspended |
| `not_assigned` | 403 | The portal refuses the access decision, the person lacks `<app>_access`, or no account is linked (`ErrNotLinked`) | Shows that the person has no access to the application |
| `unavailable` | 503 | The portal, the issuer's keys or your account store did not answer | Retries later |

The portal answers the same for an account disabled in Keycloak and for an
ended session, so both reach your API as `session_ended`. When the phone app
then tries to refresh, Keycloak tells it which one it was.

**Revocation and refreshed tokens.** Your `Accounts` receives the token's
`auth_time`, the moment the person signed in, as `issuedAt`. Keycloak keeps
`auth_time` when the phone refreshes its token, while `iat` changes on every
refresh, so a phone can't outlive a revocation by refreshing: a token whose
sign-in is at or before the account's `revoked_at` is `session_ended` however
recently it was refreshed. Only when a token has no `auth_time` is its `iat`
used. `Result.AuthTime` gives the same time.

**How fast a suspension takes effect.** The portal's access decision is asked
with the person's own token and cached per token for `DecisionTTL` (60 s by
default, at most 5 minutes, never past the token's expiry). A person
suspended or unassigned in the portal is refused within that time. Without
`Portal`, only the token's own roles and lifetime apply, so removing access
waits for the token to expire: keep `Portal` set in production.

**When the portal is down.** The API fails closed: `unavailable`. If your
field workflow can't tolerate that, set `Grace` (for example 15 minutes): a
person whose last positive decision is at most that old keeps working, and
`Result.Grace` tells you the decision is not fresh. A refusal from the portal
ends the grace at once.

What the phone token must carry, set up by the portal administrators on
`<app>-mobile`:

- an audience mapper adding `<app>-api`, and the platform API's audience when
  `Portal` is set;
- the `identity:read` scope when `Portal` is set, which the portal's access
  decision needs;
- your `<app>` client roles in `resource_access` when you use `AccessRole`
  without `Portal`.

:::caution[The portal must know the phone client]

The portal's access decision accepts a person's token only when it was issued
to the application's own client (`<app>`), or to a client the application is
registered with. Until your application's registration includes
`<app>-mobile`, the portal answers 403 and every phone request is refused as
`not_assigned`. Ask the portal administrators to register the phone client
before you turn on `Portal`.

:::

In your tests, `appauth/bearer/bearertest` runs an https issuer in the test
process and signs tokens with any claims you need:

```go
iss := bearertest.NewIssuer(t)
v, _ := bearer.New(bearer.Config{Issuer: iss.URL, HTTPClient: iss.Client, Audience: "poesgo-api", AuthorizedParties: []string{"poesgo-mobile"}})
token := iss.Token(iss.Claims("subject-1", "poesgo-mobile", "poesgo-api"))
```

Against a test deployment, `appauth/bearer/conformance` checks your API's
answers over HTTP: a valid token, no token, another scheme, a token in the
query string, malformed, tampered, unsigned, expired, wrong-audience,
other-client and ID tokens, and, when you supply their tokens, an ended
session, an unassigned person and a suspended account. It reports pass, fail
or skip for each of its 16 checks.

## 5. Test it on your laptop

`infra/scripts/app-auth-lab.py` starts a throwaway Keycloak over HTTPS with
your clients, roles, mappers and test users already set up. It needs Docker,
openssl and Go. Every secret in it is a fake.

```sh
# 1. Keycloak for your app (writes .app-auth-lab/<app>/app.env, git-ignored)
python3 infra/scripts/app-auth-lab.py up --app digital-timesheets --origin http://127.0.0.1:8081

# 2. Start your application with those settings
source .app-auth-lab/digital-timesheets/app.env
#    ...plus your own database settings, then run the app

# 3. In your test database, create three synthetic accounts:
#    two eligible and unlinked, one that exists but is not eligible

# 4. Run the conformance suite
python3 infra/scripts/app-auth-lab.py conformance --app digital-timesheets \
    --origin http://127.0.0.1:8081 --linkable 18,19 --ineligible 20

# 5. Stop and remove everything
python3 infra/scripts/app-auth-lab.py down --app digital-timesheets
```

Every check must pass. `transport.https` is skipped on an `http://` origin and
is checked in the test environment instead.

Then try sign-in in a browser. The lab users are `lab.user` (holds
`<app>_access`) and `lab.noaccess`, both with password `Lab-Fixture-Only-1`.
The suite links the two linkable accounts to synthetic subjects, so first
delete those links from your table. Then check each row:

| Do | Expect |
| --- | --- |
| Sign in as `lab.user` before any link | Refused: `unavailable` |
| Link `lab.user`'s Keycloak ID (Admin console → Users → lab.user → ID) to an eligible account with `PUT /accounts/{id}/identity` | 204 |
| Sign in as `lab.noaccess` | Refused: `denied` |
| Sign in as `lab.user` | Signed in to the linked account |
| Admin console → Users → `lab.user` → Sessions → Sign out | Your session ends on the next request (back-channel logout) |
| Sign in again, then `POST /sessions/revoke` for that identity | Your session ends on the next request |

Add the conformance run to your CI against a test deployment. Timesheets
also keeps a database test for its link rules
(`models/portal_identity_db_test.go`).

## 6. Keycloak and portal setup

The portal administrators do this, using the drafts and manifest you ship:

1. Onboard `<app>` (profile **Confidential server web application**) and
   `<app>-identity-sync` (profile **Service**) from onboarding drafts.
2. In Keycloak, add what onboarding doesn't:
   - the roles `<app>_access` and `identity_sync`;
   - the `<app>_roles` ID-token mapper;
   - the back-channel logout URL;
   - the sync client's audience mapper and service-account role.
3. Import your application manifest and take it through the lifecycle.
4. Register identity sync, run it, review and link accounts, and grant
   `<app>_access`.

The full procedure is in [Onboarding a client application](client-onboarding.md)
(sections 4 to 8). See Timesheets' drafts and README in
`infra/applications/digital-timesheets/` for a complete set.

## 7. Go-live gate

Don't ask for production until each of these holds:

- [ ] Sign-in, sync and logout use the core packages: no hand-written token
      checks.
- [ ] Sign-in never matches, links or creates an account by email.
- [ ] Conformance passes with no failures against an **HTTPS** test
      deployment, with `--probe`.
- [ ] The browser checks in section 5 pass in the test environment.
- [ ] The application refuses to start when misconfigured, and the probe is
      off in production.
- [ ] Revoke and back-channel logout end mobile and refresh tokens too, not
      only web sessions.
- [ ] A phone app's API accepts portal tokens through `appauth/bearer` with
      `Portal` set, and `appauth/bearer/conformance` passes against it.
- [ ] Onboarding drafts, manifest, and a README listing settings and Keycloak
      steps are shipped.

## 8. Common mistakes

| Symptom | Cause and fix |
| --- | --- |
| The app won't start: `Issuer must be an absolute https URL` | Core refuses an `http://` issuer, even locally. Use the lab script's HTTPS Keycloak. |
| `x509: certificate signed by unknown authority` on macOS | Go on macOS ignores `SSL_CERT_FILE`. Set `OIDC_CA_FILE`, and use it as the HTTP client for discovery, keys and the code exchange (`oidc.ClientContext`, `oauth2.HTTPClient`). |
| The probe says a session it just created is inactive (`sessions.probe-active` fails) | Global session middleware already put an empty session in the request context, and scs `Load` reuses it. Load probe sessions from a context that holds no session. |
| A Gin panic: `catch-all wildcard '*any' ... conflicts with ... 'internal'` | The app has an `/api/v1/*any` route for some method (often a CORS `OPTIONS`). Mount the adapter on every other method. The adapter answers unsupported methods itself. |
| Link fails with a conflict right after a conformance run | The suite linked those accounts to synthetic subjects. Delete the links, or use other accounts. |
| `authorization.user-token` gets 401 rather than 403 | The test user token lacks `<app>` in `aud`. Add an audience mapper (the lab script does). |
| No `missing-role` token for the suite | Make the `roles` client scope optional on the sync client in the test realm. A token requested with `scope=roles` then has the role, and one requested without it doesn't. |
| Signed in at Keycloak but refused as `denied` | The ID token has no `<app>_roles` claim. Check the mapper is on `<app>`'s dedicated scope with **ID token** on. Use Client scopes → Evaluate → Generated ID token. |
| Refused as `unavailable` for a linked person | The account is no longer eligible, or the link's issuer differs from `OIDC_ISSUER`. |
| Back-channel logout never arrives | The logout URL isn't reachable from Keycloak (`127.0.0.1` inside a container is the container itself), or **Backchannel logout session required** is off. |

## 9. Not written in Go?

The rules are the same. Your application must pass the same conformance
suite.
- [The identity-sync contract](identity-sync-contract.md) gives every request
  and response.
- [Onboarding a client application, section 3](client-onboarding.md#3-what-the-application-team-builds)
  lists the sign-in checks in order.
- The lab script and the suite work for any language.

Use a maintained OIDC library and copy the check order exactly.

## 10. Reference

| Page | For |
| --- | --- |
| [What core does: every flow](core-flows.md) | Every flow step by step: sign-in, sync, revoke and logout, probe, platform client, conformance |
| [Portal sign-in and back-channel logout](app-sign-in.md) | `appauth/signin` and `appauth/backchannel` in detail |
| [Step 10](#step-10-accept-tokens-from-your-phone-app) | `appauth/bearer`: phone app tokens on your API |
| [Identity-sync adapter and conformance suite](identity-sync-adapter.md) | `identitysync/adapter`, the store, the probe, running the suite |
| [Identity-sync contract (v1.1)](identity-sync-contract.md) | The exact HTTP contract |
| [Onboarding a client application](client-onboarding.md) | Keycloak, portal registration, linking people, operations |
| [Platform API](platform-api.md), [Go client](platform-client.md) | Calling the portal from your backend |
