# Digital Timesheets (Health Workforce Portal)

The Timesheet and Clinical Training application signs users in with the portal's
Keycloak, takes part in identity sync, and appears in the portal as a launcher tile. Both are created only from
the files in this folder. The portal's startup seed and realm exports no longer
define it, and the dedicated reconcile script and client files are gone: the
portal's own onboarding creates the client.

| File | Use |
| --- | --- |
| [`onboarding-draft.production.json`](onboarding-draft.production.json) | Creates the confidential `digital-timesheets` client through **Admin → Clients → Onboard application → Import a draft**. |
| [`onboarding-draft.identity-sync.production.json`](onboarding-draft.identity-sync.production.json) | Creates the `digital-timesheets-identity-sync` service client the dashboard's reconciler uses. |
| [`onboarding-draft.test.json`](onboarding-draft.test.json), [`onboarding-draft.identity-sync.test.json`](onboarding-draft.identity-sync.test.json) | The same pair for the laptop test realm (`moh-test`, `ENVIRONMENT=test`), on the loopback address: `digital-timesheets-test` and `digital-timesheets-test-identity-sync`. |
| [`production.yaml`](production.yaml) | The launcher tile for `portals.health.go.ug`, as the seed used to register it. Import in **Admin → Systems → Import manifest**. |

## How Timesheets connects

Timesheets follows the [identity-sync contract](../../../docs/integrations/identity-sync-contract.md)
and uses the portal's core module for every rule, like any connected
application should:

- **Identity sync**, through `identitysync/adapter`: the portal lists
  Timesheets accounts, links a Keycloak identity to an account after an
  operator reviews the match, and ends an account's sessions when access is
  removed.
- **Sign-in**, through `appauth/signin`: code flow with PKCE S256, then a
  gate that opens only the account identity sync linked, and only while the
  ID token's `digital-timesheets_roles` holds `digital-timesheets_access` and
  the account is eligible (an employee holding a Timesheets role).
  **There is no email matching.** Sign-in never links or creates an account.
- **Logout**, through `appauth/backchannel`: Keycloak's back-channel logout
  ends the person's Timesheets sessions and mobile tokens.

See [Portal sign-in and back-channel logout](../../../docs/integrations/app-sign-in.md)
for the packages, and the Timesheets repository's `internals/portalsso` for
the application side. Password sign-in keeps working alongside.

## Client contract

| Setting | Production | Laptop test |
| --- | --- | --- |
| Client ID | `digital-timesheets` | `digital-timesheets-test` |
| Redirect URI, exact | `https://timesheet.health.go.ug/auth/sso/callback` | `http://127.0.0.1:8081/auth/sso/callback` |
| Post-logout URI, exact | `https://timesheet.health.go.ug/login` | `http://127.0.0.1:8081/login` |
| Web origin | `https://timesheet.health.go.ug` | `http://127.0.0.1:8081` |
| Back-channel logout URL | `https://timesheet.health.go.ug/auth/sso/backchannel-logout` | `http://127.0.0.1:8081/auth/sso/backchannel-logout` |
| Identity-sync base | `https://timesheet.health.go.ug/api/v1/internal/identity-sync` | `http://127.0.0.1:8081/api/v1/internal/identity-sync` |

The **Confidential server web application** profile creates the client with
code flow, S256 PKCE and RS256 tokens. Implicit flow, password grants,
service accounts and front-channel logout are off. Onboarding doesn't add the
parts below; set them **in Keycloak** (shown for production; for the test
realm, replace `digital-timesheets` with `digital-timesheets-test`):

1. **Client roles** on `digital-timesheets`: `digital-timesheets_access` (users
   get it) and `identity_sync` (only the sync client's service account gets it).
2. **Mapper, User Client Role** on `digital-timesheets` → Client scopes →
   `digital-timesheets-dedicated`: client ID `digital-timesheets`, multivalued,
   claim name `digital-timesheets_roles`, **ID token on**, access token off.
3. **Back-channel logout** on `digital-timesheets` → Settings → Logout settings:
   the URL above, **Backchannel logout session required** on. The production
   draft carries the URL, and
   `infra/scripts/reconcile-backchannel-logout.py --environment production --apply`
   sets it once the endpoint answers.
4. **`digital-timesheets-identity-sync`**: an **Audience** mapper with included
   client audience `digital-timesheets` (access token only). On Service account
   roles, assign the `digital-timesheets` role `identity_sync`. See
   [Connected applications](../../../docs/integrations/connected-applications.md#4-keycloak).

Check with `digital-timesheets` → Client scopes → **Evaluate** for a user who
holds the role: the generated ID token should show
`"digital-timesheets_roles": ["digital-timesheets_access"]`.

**Production already has `digital-timesheets` as a public client**, and
onboarding refuses a client that exists. Switch it by hand. Under Settings,
turn **Client authentication** on and save. Then copy the new secret from
Credentials into the Timesheet server, and replace the redirect URI with the
one above. Then do steps 1–4.

### Timesheet server settings

| Variable | Value |
| --- | --- |
| `PORTAL_SSO_ENABLED` | `true` |
| `OIDC_ISSUER` | `https://auth.health.go.ug/realms/MoH` |
| `OIDC_CLIENT_ID` / `OIDC_CLIENT_SECRET` | `digital-timesheets` and its secret |
| `IDENTITY_SYNC_CLIENT_ID` | `digital-timesheets-identity-sync` (the default) |
| `APP_BASE_URL` | `https://timesheet.health.go.ug` |
| `OIDC_CA_FILE` | Only for a Keycloak behind an internal CA |

`IDENTITY_SYNC_TEST_PROBE=1` is for test environments only: it mounts the
conformance suite's session probe.

## What used to come from the seed

| Seed value | Now |
| --- | --- |
| System `digital-timesheets` ("Health Workforce Portal", "Digital timesheets and clinical training."), external tile, `launchUrl` `https://timesheet.health.go.ug`, category `workforce`, launcher on, side navigation off, new tab | `production.yaml`. |
| Access role `digital-timesheets_access` | `spec.access.roles`. Import creates the portal's copy of the role; it does not create it in Keycloak. |
| `digital-timesheets_access` permissions `portal:access`, `systems:read`, `systems:launch` | **By hand:** a manifest can't set permissions. On **Admin → RBAC**, give the role these three. |

## Checklist

1. **Clients:** create `digital-timesheets` (or switch the existing public
   client, above) and `digital-timesheets-identity-sync` from their drafts,
   then do Keycloak steps 1–4. Enable both.
2. **Timesheet server:** set the variables above and restart. It logs
   `Portal sign-in: enabled`.
3. **Conformance:** in the test environment, run the suite against the
   Timesheet server (see the [adapter guide](../../../docs/integrations/identity-sync-adapter.md#any-language-running-the-conformance-suite)).
   Every check must pass. HTTPS is checked only on an `https://` URL.
4. **Import** `production.yaml`. If the portal still has the seeded tile,
   suspend it first; the import updates it in place. Take it through
   configured → validated → approved → active.
5. **Permissions:** give `digital-timesheets_access` `portal:access`,
   `systems:read` and `systems:launch` on **Admin → RBAC**.
6. **Register identity sync** for `digital-timesheets` and run a sync, then
   review the matches and link the accounts in the dashboard.
7. **Grant access:** assign `digital-timesheets_access` on
   `digital-timesheets` to users or groups in **Admin → Users**.

## Laptop test realm

Onboard the two `*.test.json` drafts on a portal running with
`ENVIRONMENT=test` against the `moh-test` realm. Loopback HTTP is accepted only
there. Onboarding doesn't create users. Create synthetic users by hand in
`moh-test`, give them `digital-timesheets-test_access`, and link them through
identity sync to synthetic Timesheets accounts. A user without the role, and
a user with the role but no linked account, must both be refused at sign-in.
