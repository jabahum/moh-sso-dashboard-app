# Portal sign-in and back-channel logout for applications

:::info[New to connecting an application?]

Start with [Build a connected application](build-a-connected-application.md),
the step-by-step guide. For every flow core implements, see
[What core does: every flow](core-flows.md). This page is the reference for
two of the packages.

:::

This guide is for teams connecting a confidential application to the
Integrated Health Portal. It covers the two `backend/core` packages that hold
the rules for browser sign-in and Keycloak logout, so every application
applies them the same way instead of writing its own:

| Package | What it does |
|---|---|
| `appauth/signin` | The values a code flow needs (state, nonce, PKCE S256 verifier), the authorization URL, and the **gate**: the checks that decide whether a verified ID token opens a local account. |
| `appauth/backchannel` | An `http.Handler` for Keycloak's OpenID Connect back-channel logout, with the logout-token checks and replay protection. |

With [the identity-sync adapter](identity-sync-adapter.md), these give an
application the whole portal contract. The application supplies only its own
parts: accounts, sessions and an OIDC library to verify signatures. Like the
rest of the core module, the packages use the standard library only.

## What every connected application must do

From [the identity-sync contract](identity-sync-contract.md):

- Browser sign-in uses the authorization code flow with PKCE (S256) and checks
  state, nonce, issuer, audience and expiry.
- The ID token's `<client>_roles` claim must hold `<client>_access`.
- Sign-in opens **only** the local account that identity sync linked to the
  Keycloak identity, after an operator reviewed the match. It never links,
  creates or matches an account by email.
- An account that is no longer eligible, or whose sessions were revoked after
  the token was issued, is refused.
- Keycloak's back-channel logout ends the person's sessions.

`appauth/signin` and `appauth/backchannel` enforce these rules, and the
conformance suite checks the identity-sync side.

## Sign-in

### 1. Start: `signin.NewFlow` and `signin.AuthorizationURL`

```go
flow := signin.NewFlow()
// Keep flow.String() for signin.FlowMaxAge seconds in an HttpOnly,
// SameSite=Lax cookie scoped to the callback path, or in the server session.
http.Redirect(w, r, signin.AuthorizationURL(authEndpoint, clientID, redirectURI, []string{"openid"}, flow), http.StatusFound)
```

The URL carries `state`, `nonce` and `code_challenge` (S256). The verifier
never leaves the application.

### 2. Callback: exchange, verify, then `Gate.Admit`

```go
flow, err := signin.ParseFlow(cookieValue)            // delete the cookie first
if err != nil || !flow.MatchState(r.FormValue("state")) { /* refuse: invalid */ }
token, err := oauthConfig.Exchange(ctx, code, oauth2.VerifierOption(flow.Verifier))
idToken, err := verifier.Verify(ctx, rawIDToken)     // your OIDC library: signature, iss, aud, exp

accountID, refusal := gate.Admit(ctx, flow, signin.IDToken{
	Issuer: idToken.Issuer, Subject: idToken.Subject, Audience: idToken.Audience,
	AuthorizedParty: azp, Nonce: idToken.Nonce, SessionID: sid,
	IssuedAt: idToken.IssuedAt, Roles: claims[signin.RoleClaim(clientID)],
}, token.AccessToken)
```

`signin.Gate` is configured once:

```go
gate := signin.Gate{
	Issuer:   issuer,          // compared exactly
	ClientID: clientID,        // the access role defaults to <client>_access
	Accounts: accounts,        // your signin.Accounts
	Portal:   platformClient,  // optional: *client.Client asks the portal too
	OnError:  logError,
}
```

`Admit` checks, in order, and stops at the first failure:

| Check | Refusal |
|---|---|
| The gate is configured | `failed` |
| Issuer, subject, nonce, `aud` holds the client, `azp` rules | `invalid` |
| `<client>_roles` holds the access role | `denied` |
| The portal's access decision, when `Portal` is set (forbidden, or a different subject or role) | `denied` (an outage is `failed`) |
| `Accounts.SignInAccount` finds a linked, eligible account | `unavailable` (not linked or ineligible), `denied` (revoked), `failed` (error) |

Only an empty refusal returns an account ID. Show the person a short message
for each refusal, with no detail. Then start the application's normal session
exactly as a password sign-in would, renewing the session token.

### 3. `signin.Accounts`: the only lookup

```go
SignInAccount(ctx, issuer, subject string, issuedAt time.Time) (accountID string, err error)
```

Return the account linked to `(issuer, subject)` by identity sync, or:

- `signin.ErrNotLinked`: no link;
- `signin.ErrIneligible`: the account may not sign in today (disabled, no
  role);
- `signin.ErrRevoked`: `issuedAt` is at or before the account's last session
  revocation. Record the revoke time in `RevokeSessions` for this. Otherwise
  a sign-in that was under way when access was removed ends up with a live
  session.

## Back-channel logout

```go
logout, err := backchannel.New(backchannel.Config{
	Issuer:    issuer,
	ClientIDs: []string{clientID},
	Verifier:  logoutVerifier,   // signature and issuer with your OIDC library; skip exp
	Revoker:   backchannel.RevokerFunc(func(ctx context.Context, issuer, subject, sid string) error { ... }),
	OnError:   logError,
})
mux.Handle("POST /auth/sso/backchannel-logout", logout)
```

The handler requires the back-channel logout event, no `nonce`, a `jti`, a
`sub` or `sid`, the client in `aud`, and an `iat` within 5 minutes (1 minute
of skew is allowed). It refuses a replayed `jti`, and frees the `jti` again
when revoking fails so Keycloak's retry still works. The default replay store
is in memory. Use a shared `ReplayStore` when several instances serve the
application. Register the URL as the client's **Backchannel logout URL** and
turn on **Backchannel logout session required**: put it in the onboarding draft
as `backchannelLogoutUrl`, or for a live client run
`infra/scripts/reconcile-backchannel-logout.py` (see
[Client onboarding](client-onboarding.md#4-keycloak)).

## Worked example: Digital Timesheets

Digital Timesheets (Gin, scs sessions, PostgreSQL) was the first application
built on these packages. Its `internals/portalsso` package is about 500 lines
that only connect Timesheets to the core:

| Piece | Timesheets code |
|---|---|
| `adapter.Store` | Eligible = a user tied to an employee holding a role. Links live in `portal_identities (user_id, issuer, subject, revoked_at)`. |
| `RevokeSessions` | Bumps `users.token_version`, which every web session and mobile JWT is checked against, and records `revoked_at`. |
| `signin.Accounts` | Reads the link, eligibility and `revoked_at`. |
| Session probe | Creates and checks sessions through the same session manager and the same check the middleware uses. |

It passes all 46 conformance checks that apply to it, and the scripted
sign-in tests:
- an unlinked account is refused;
- a user without the access role is refused;
- a linked user signs in;
- back-channel logout ends the session;
- a portal revoke ends the session.

### Pitfalls

The mistakes found while building Timesheets, and their fixes, are in
[Build a connected application → Common mistakes](build-a-connected-application.md#8-common-mistakes).
