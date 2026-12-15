# CLIMS

CLIMS (condom distribution, stock and hotspot management) is registered in the
portal only from the files in this folder. The portal's startup seed and realm
exports no longer define it, so deleting or changing CLIMS in the portal sticks.

| File | Use |
| --- | --- |
| [`production.yaml`](production.yaml) | The manifest for `portals.health.go.ug`: CLIMS as a [hosted module](../../../docs/hosted-modules.md) at `/apps/extensions/clims`, with its full navigation. |
| [`external.production.yaml`](external.production.yaml) | The alternative: a launcher tile opening `https://clims.health.go.ug` in a new tab, as the seed used to register it. Same id, so importing one replaces the other. |
| [`onboarding-draft.clims.production.json`](onboarding-draft.clims.production.json) | Creates the `clims` Keycloak client (confidential, CLIMS's API signs in with it) through **Admin → Clients → Onboard application → Import a draft**. |
| [`onboarding-draft.clims-portal.production.json`](onboarding-draft.clims-portal.production.json) | Creates the `clims-portal` public client the hosted module signs in with. |
| [`onboarding-draft.clims-identity-sync.production.json`](onboarding-draft.clims-identity-sync.production.json) | Creates the `clims-identity-sync` service client the dashboard's reconciler uses. |

The drafts are only for a realm that doesn't have these clients yet:
production's realm already has `clims` and `clims-identity-sync`, and onboarding
refuses a client that exists. The CLIMS repository's `infra/sso/` folder has
the same clients as Keycloak partial-import files, mappers included.

## What used to come from the seed

The seed entry is kept here so nothing is lost. A manifest carries the launch,
ownership, access role and navigation; the rest is set by hand, as below.

| Seed value | Now |
| --- | --- |
| System `clims`, external tile, `launchUrl` `https://clims.health.go.ug/api/v1/auth/sso/start`, category `laboratory`, launcher on, side navigation off, new tab | `external.production.yaml`. `production.yaml` replaces the tile with the hosted module. |
| Description "Laboratory orders, specimens and results." | Outdated; both manifests use CLIMS's own: "Condom distribution, stock and hotspot management". |
| Access role `clims_access` | `spec.access.roles` in both manifests. Import creates the role if missing. |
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

- **`clims`** (confidential): redirect URI
  `https://clims.health.go.ug/api/v1/auth/sso/callback`; client roles
  `clims_access` and `identity_sync`; a mapper putting its client roles in the
  `clims_roles` claim.
- **`clims-portal`** (public, PKCE): redirect URIs
  `https://portals.health.go.ug/silent-check-sso.html` and
  `https://portals.health.go.ug/apps/extensions/clims`, web origin
  `https://portals.health.go.ug`; mappers **CLIMS audience** (adds `clims` to
  `aud`) and **CLIMS access roles** (`clims` client roles into `clims_roles`).
  Onboarding can't add mappers: add them by hand or import the CLIMS
  repository's `clims-portal.keycloak-client.json`. If the client already has
  the redirect `/apps/extensions/clims-portal/*` from an earlier trial, replace
  it with `/apps/extensions/clims`.
- **CLIMS's API** needs `OIDC_CLIENT_ID=clims`, `OIDC_PORTAL_CLIENT_ID=clims-portal`
  and `OIDC_PORTAL_ORIGINS=https://portals.health.go.ug`. With `PORTAL_ORIGIN`
  set instead, uncomment `keycloakScope: identity:read` in `production.yaml`.

## Checklist

1. **Clients:** make sure the three clients above exist and are enabled (create
   any missing one from its draft, then add its roles and mappers).
2. **Check the module:**

   ```sh
   make module-check \
     URL=https://cdn.jsdelivr.net/npm/@moh-sso/clims@2.8.0/dist/single-spa.js \
     PORTAL=https://portals.health.go.ug MOUNT=1
   ```

3. **Retire the old entry:** if the portal still has the seeded `clims` tile,
   or a `clims-portal` entry from an earlier trial, suspend it first. An entry
   the seed created is updated in place by the import; a `clims-portal` entry
   has a different id, so retire it once the new one works.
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
