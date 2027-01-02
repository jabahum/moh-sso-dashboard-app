# CLIMS

CLIMS (condom distribution, stock and hotspot management) is registered in the
portal only from the files in this folder, and only as a [hosted
module](../../../docs/hosted-modules.md): users reach it inside the portal at
`/apps/extensions/clims`, never through an external launcher tile. The portal's
startup seed and realm exports no longer define it, so deleting or changing
CLIMS in the portal sticks.

| File | Use |
| --- | --- |
| [`production.yaml`](production.yaml) | The manifest for `portals.health.go.ug`: CLIMS as a hosted module at `/apps/extensions/clims`, with its full navigation. The only CLIMS manifest. |
| [`onboarding-draft.clims.production.json`](onboarding-draft.clims.production.json) | Creates the `clims` Keycloak client through **Admin → Clients → Onboard application → Import a draft**. It holds the `clims_access` and `identity_sync` roles and is the audience CLIMS's API checks. |
| [`onboarding-draft.clims-portal.production.json`](onboarding-draft.clims-portal.production.json) | Creates the `clims-portal` public client the hosted module signs in with. |
| [`onboarding-draft.clims-identity-sync.production.json`](onboarding-draft.clims-identity-sync.production.json) | Creates the `clims-identity-sync` service client the dashboard's reconciler uses. |
| [`keycloak-client.clims-mobile.production.json`](keycloak-client.clims-mobile.production.json) | The `clims-mobile` public client the phone app signs in with, as a Keycloak partial-import file; see [Mobile app](#mobile-app). |

The drafts are only for a realm that doesn't have these clients yet:
production's realm already has `clims` and `clims-identity-sync`, and onboarding
refuses a client that exists. The CLIMS repository's `infra/sso/` folder has
the same clients as Keycloak partial-import files, mappers included.

## What used to come from the seed

The seed entry is kept here so nothing is lost. A manifest carries the launch,
ownership, access role and navigation; the rest is set by hand, as below.

| Seed value | Now |
| --- | --- |
| System `clims`, external tile, `launchUrl` `https://clims.health.go.ug/api/v1/auth/sso/start`, category `laboratory`, launcher on, side navigation off, new tab | Dropped: CLIMS is now a hosted module only. Importing `production.yaml` turns the seeded entry (same id) into the module. |
| Description "Laboratory orders, specimens and results." | Outdated; the manifest uses CLIMS's own: "Condom distribution, stock and hotspot management". |
| Access role `clims_access` | `spec.access.roles` in the manifest. Import creates the portal's copy of the role if missing; it does not create it in Keycloak. |
| `clims_access` permissions `portal:access`, `systems:read`, `systems:launch` | **By hand:** a manifest can't set permissions. On **Admin → RBAC**, give `clims_access` these three, or a user whose only role is `clims_access` can't use the portal. |
| Service-only role `identity_sync` ("CLIMS Identity Sync", no permissions) | **In Keycloak:** a client role of `clims`, held only by `service-account-clims-identity-sync` (in the CLIMS repository's `clims-identity-sync.keycloak-import.json`). A manifest can't declare service-only roles. |
| Service client `clims-identity-sync`, audience `clims`, role `clims/identity_sync` | `onboarding-draft.clims-identity-sync.production.json` creates the client; then add the audience mapper and service-account role as in [Connected applications](../../../docs/integrations/connected-applications.md#4-keycloak). |

## Navigation

`production.yaml` lists every CLIMS page, generated from CLIMS's
`src/navigation/workspaces.ts` at `@moh-sso/clims` 2.8.0:

- one folder per workspace (**Ministry of Health**, **District focal person**,
  **Warehouse**);
- inside it, one folder per section (Overview, Oversight, Fulfilment, …);
- inside that, each item: a page, or a folder of its tabs when it has several.

Everyone with `clims_access` sees every entry; CLIMS applies its own
permissions on each page. Detail pages open from their lists, so they have no
entry. When a CLIMS release adds, moves or renames pages, regenerate the
entries and import the manifest again.

## Keycloak

- **`clims`** (confidential): client roles `clims_access` and `identity_sync`.
  It is the audience CLIMS's API checks and the client users get
  `clims_access` on. Its redirect URI
  `https://clims.health.go.ug/api/v1/auth/sso/callback` serves only sign-in on
  CLIMS's own site; the portal doesn't use it.
- **`clims-portal`** (public, PKCE): redirect URIs
  `https://portals.health.go.ug/silent-check-sso.html` and
  `https://portals.health.go.ug/apps/extensions/clims`, web origin
  `https://portals.health.go.ug`. CLIMS's API accepts the module's token only
  with `clims` in `aud` and `clims_access` in `clims_roles` (or
  `resource_access.clims.roles`). Onboarding creates the client without
  either, so on `clims-portal` → Client scopes → `clims-portal-dedicated`:
  - **Scope:** turn on Full scope allowed, or assign the `clims` role
    `clims_access`, so roles of `clims` can reach the token;
  - **Mapper, User Client Role:** name `CLIMS access roles`, client ID
    `clims`, multivalued, claim name `clims_roles`, access token only;
  - **Mapper, Audience:** name `CLIMS audience`, included client audience
    `clims`, access token only.

  Or partial-import the CLIMS repository's `clims-portal.keycloak-client.json`
  with **Overwrite**, which has all three. Check with Client scopes →
  **Evaluate** → Generated access token: it should show `clims` in `aud`,
  `azp` `clims-portal` and `"clims_roles": ["clims_access"]`. If the client already has
  the redirect `/apps/extensions/clims-portal/*` from an earlier trial, replace
  it with `/apps/extensions/clims`.
- **CLIMS's API** needs `OIDC_CLIENT_ID=clims`, `OIDC_PORTAL_CLIENT_ID=clims-portal`
  and `OIDC_PORTAL_ORIGINS=https://portals.health.go.ug`. With `PORTAL_ORIGIN`
  set instead, uncomment `keycloakScope: identity:read` in `production.yaml`.

## Mobile app

The CLIMS phone app signs in through the portal with its own public client,
`clims-mobile`, following [Mobile apps](../../../docs/platform-identity.md#mobile-apps-v1).
The portal's reconcile and onboarding scripts don't create public mobile clients, so
this is a manual step:

1. **Create the client:** in Keycloak, Realm settings → Partial import
   [`keycloak-client.clims-mobile.production.json`](keycloak-client.clims-mobile.production.json)
   (skip if it exists). It arrives disabled: public, standard flow with PKCE S256
   only, redirect `ug.go.health.clims:/oauth/callback`, audiences `clims` and
   `moh-platform-api`, the `clims_roles` claim, `sub`, `sid` and `auth_time` in the
   access token (the `basic` scope plus explicit mappers), a 30-day offline limit, and
   back-channel logout to CLIMS's API.
2. **Scope the role (required, by hand):** on `clims-mobile` → Client scopes →
   `clims-mobile-dedicated` → Scope, assign the `clims` client role `clims_access`
   (Full scope allowed stays off). Partial import doesn't apply scope mappings
   (checked on Keycloak 26.0.5), so without this step the token has no
   `clims_roles` and CLIMS's API and the portal refuse the person. If `identity:read`
   or `offline_access` didn't attach on import, add them as optional client scopes.
3. **Realm:** Realm settings → Sessions: **Offline Session Max Limited** on, with a
   max of at least 30 days, or the client's offline max lifespan has no effect.
4. **Register:** `production.yaml` lists `clims-mobile` under `spec.mobile.clients`.
   Suspend the application, import the manifest, review and activate it again.
5. **Enable** the client when the app release that uses it ships. Check with
   Client scopes → Evaluate: `azp` `clims-mobile`, `aud` with `clims` and
   `moh-platform-api`, and `"clims_roles": ["clims_access"]`.

## Checklist

1. **Clients:** make sure the three clients above exist and are enabled (create
   any missing one from its draft, then add its roles and mappers).
2. **Check the module:**

   ```sh
   make module-check \
     URL=https://cdn.jsdelivr.net/npm/@moh-sso/clims@2.8.0/dist/single-spa.js \
     PORTAL=https://portals.health.go.ug MOUNT=1
   ```

3. **Suspend the old entry:** if the portal still has the seeded `clims` tile,
   suspend it; the import turns it into the hosted module in place. Retire any
   `clims-portal` entry from an earlier trial once the new one works.
4. **Import** `production.yaml` in **Admin → Systems → Import manifest**, check the
   preview (`clims_access` as the access role, the navigation tree), then take
   the application through configured → validated → approved → active.
5. **Permissions:** give `clims_access` `portal:access`, `systems:read` and
   `systems:launch` on **Admin → RBAC**, if it doesn't have them.
6. **Grant access:** give users or groups `clims_access` on the `clims` client.
7. **Open** `https://portals.health.go.ug/apps/extensions/clims`.

## Updating

- **New module version:** change `2.8.0` in `entryUrl` and `metadata.version`,
  run `make module-check` on the new URL, regenerate the navigation if pages
  changed, then suspend the application, import the manifest and review it
  again. No portal release is needed.
