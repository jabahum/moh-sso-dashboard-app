# POES (Poesgo)

POES (point-of-entry screening) is registered in the portal only from the files
in this folder. The portal's startup seed and realm exports no longer define it,
so deleting or changing POES in the portal sticks.

| File | Use |
| --- | --- |
| [`production.yaml`](production.yaml) | The manifest for `portals.health.go.ug`: a launcher tile opening `https://poes.health.go.ug` in a new tab, as the seed used to register it. |
| [`onboarding-draft.poesgo.production.json`](onboarding-draft.poesgo.production.json) | Creates the `poesgo` Keycloak client (confidential, POES's API signs in with it) through **Admin → Clients → Onboard application → Import a draft**. |
| [`onboarding-draft.poesgo-identity-sync.production.json`](onboarding-draft.poesgo-identity-sync.production.json) | Creates the `poesgo-identity-sync` service client the dashboard's reconciler uses. |

The drafts are only for a realm that doesn't have these clients yet:
production's realm already has both, and onboarding refuses a client that
exists. The poesGo repository's `infra/sso/` folder has the same clients as
Keycloak partial-import files, mappers included.

**No navigation:** POES has no hosted module, and the portal accepts navigation
only for hosted modules and internal applications. When POES ships a module,
change `launch` to `mode: microfrontend` and add its pages under `navigation`,
as [`../clims/production.yaml`](../clims/production.yaml) does.

## What used to come from the seed

| Seed value | Now |
| --- | --- |
| System `poesgo` ("Poesgo", "Point-of-entry screening."), external tile, `launchUrl` `https://poes.health.go.ug/api/v1/auth/sso/start`, category `surveillance`, launcher on, side navigation off, new tab | `production.yaml`. |
| Access role `poesgo_access` | `spec.access.roles`. Import creates the role if missing. |
| `poesgo_access` permissions `portal:access`, `systems:read`, `systems:launch` | **By hand:** a manifest can't set permissions. On **Admin → RBAC**, give `poesgo_access` these three, or a user whose only role is `poesgo_access` can't use the portal. |
| Service-only role `identity_sync` ("Poesgo Identity Sync", no permissions) | **In Keycloak:** a client role of `poesgo`, held only by `service-account-poesgo-identity-sync` (in the poesGo repository's `poesgo-identity-sync.keycloak-import.json`). A manifest can't declare service-only roles. |
| Service client `poesgo-identity-sync`, audience `poesgo`, role `poesgo/identity_sync` | `onboarding-draft.poesgo-identity-sync.production.json` creates the client; then add the audience mapper and service-account role as in [Connected applications](../../../docs/integrations/connected-applications.md#4-keycloak). |

## Keycloak

- **`poesgo`** (confidential): redirect URI
  `https://poes.health.go.ug/api/v1/auth/sso/callback`; client roles
  `poesgo_access` and `identity_sync`; a mapper putting its client roles in the
  `poesgo_roles` claim. Onboarding can't add the mapper: add it by hand or
  import the poesGo repository's `poesgo.keycloak-client.json`.

## Checklist

1. **Clients:** make sure `poesgo` and `poesgo-identity-sync` exist and are
   enabled (create a missing one from its draft, then add its roles and mapper).
2. **Suspend the old entry:** if the portal still has the seeded `poesgo` tile,
   suspend it; the import updates it in place.
3. **Import** `production.yaml` in **Admin → Systems → Import manifest**, check the
   preview, then take the application through configured → validated →
   approved → active.
4. **Permissions:** give `poesgo_access` `portal:access`, `systems:read` and
   `systems:launch` on **Admin → RBAC**, if it doesn't have them.
5. **Grant access:** give users or groups `poesgo_access` on the `poesgo` client.
