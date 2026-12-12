# Partners Portal

The Partners Portal (`@moh-sso/partners-portal` on npm) runs inside the portal as a
[hosted module](../../../docs/hosted-modules.md). The portal needs no code, build or
release for it: an administrator imports a manifest from this folder and the shell
loads the module from its entry URL at `/apps/extensions/partners`.

| File | Use |
| --- | --- |
| [`production.yaml`](production.yaml) | The manifest for `portals.health.go.ug`, ready for a screens-only trial: it has no `apiBaseUrl` yet and uses the portal's support contact. |
| [`development.yaml`](development.yaml) | The manifest for a local portal, with the module and its API on the developer's machine. |
| [`development-cdn.yaml`](development-cdn.yaml) | The manifest for a local portal with the published module from jsDelivr, to try it without the partners-portal repository (screens only). |
| [`onboarding-draft.production.json`](onboarding-draft.production.json) | Creates the `partners` Keycloak client through **Admin → Clients → Onboard application → Import a draft**. |
| [`onboarding-draft.development.json`](onboarding-draft.development.json) | The same for a local portal at `http://localhost:5173`. |

The portal entry and Keycloak client are named `partners`. The first production
entry, `partners-portal`, was retired on 2026-12-12. Retirement is permanent and
keeps that entry's id, route and single-spa name, so they can't be reused.

## What the module expects

Read from version 1.0.3 of the published package:

| Setting (`launch.config`) | Used for | Production value |
| --- | --- | --- |
| `apiBaseUrl` | Every call to the partners backend. | The partners API base URL (**to confirm**). |
| `assetsBaseUrl` | Maps (`data/*.geojson`, `data/*.csv`) and Excel templates (`templates/*.xlsm`). | The folder that holds the package's `dist/`. |
| `keycloakUrl`, `keycloakRealm`, `keycloakClientId` | keycloak-js sign-in for the partners backend. Without them the module falls back to `http://localhost:8080`, realm `moh-intranet`. | `https://auth.health.go.ug`, `MoH` (the portal's realm), `partners`. |

The module reads these as top-level props. The shell passes `launch.config` entries
both as top-level props and under `props.config`, from the portal release that
includes this folder. On an older shell only `apiBaseUrl` reaches the module.

The entry URL points at the published package on jsDelivr, a public CDN that mirrors
npm. Each version's files there never change, and the CDN sends the CORS and
content-type headers the portal needs. To host the files yourself instead, copy the
package's `dist/` folder to a server and change `entryUrl` and `assetsBaseUrl`.

## Values to confirm with the Partners Portal team

1. **The partners API base URL** (`apiBaseUrl`). Its server must allow CORS from
   `https://portals.health.go.ug`, including the `Authorization` header.
2. **The realm the partners API trusts** (`keycloakRealm`). With `MoH`, the portal's realm, users
   already signed in to the portal get a token silently. The package's default,
   `moh-intranet`, is a separate realm: users would sign in a second time inside the
   module.
3. **Whether the API checks the token audience.** If it does, add an audience mapper
   for the API to the `partners` client.
4. **The support mailbox and page** (`owner.email`, `supportUrl`).

## Onboarding checklist

Portal releases up to 1.23.0 had a bug. When a backend restarted after the manifest
import, it created the client itself, as a **confidential** client with no PKCE or
redirect URIs, and onboarding then failed because the client already existed. If
**Admin → Clients** shows `partners` as *Confidential*, delete that client first,
then follow step 1. Later releases leave the client to onboarding.

1. **Create the Keycloak client from the portal.**
   - Open **Admin → Clients → Onboard application**.
   - Under **Import a draft from another environment**, choose
     [`onboarding-draft.production.json`](onboarding-draft.production.json).
     It fills in a public client with PKCE (S256) and these exact URLs:
     - redirect URIs: the portal's silent sign-in page and the module's home;
     - logout URI: the portal;
     - web origin: the portal.

     Leave **Register an external portal launcher entry** off: the manifest
     creates the portal entry in step 3.
   - Continue to **Review**, confirm the URLs and apply.
   - Under **Configure client roles**, add `partners_portal_access`.
   - Enable the client from **Clients**.
2. **Check the module against production:**

   ```sh
   make module-check \
     URL=https://cdn.jsdelivr.net/npm/@moh-sso/partners-portal@1.0.3/dist/single-spa.js \
     PORTAL=https://portals.health.go.ug MOUNT=1
   ```

   Version 1.0.3 passes, mounts and unmounts.
3. **Import the manifest.** In the portal, open **Admin → Systems → Import manifest**
   and paste `production.yaml`. The preview should show **Proposed create** for
   `partners`, with `partners_portal_access` as the access role.
4. **Review the application** through configured → validated → approved → active.
5. **Grant access.** Give users or groups the `partners_portal_access` role on the
   `partners` client. The module still applies its own permissions to each
   page.
6. **Open** `https://portals.health.go.ug/apps/extensions/partners`.

## Sign-in fallback

The portal's onboarding accepts only exact redirect URLs, with no wildcards. Silent
sign-in uses `/silent-check-sso.html` and works on every page of the module. If a
browser blocks the silent check (third-party cookies with Keycloak on another
site), keycloak-js falls back to a full-page sign-in. That fallback returns to the
page the user was on, which Keycloak accepts only for the module's home page. If
the partners team sees that case, add the other entry pages as redirect URIs on
the client.

## Updating

- **New module version:** change `1.0.3` in `entryUrl`, `assetsBaseUrl` and
  `metadata.version`, run `make module-check` on the new URL, then suspend the
  application, import the manifest and take it through review again.
- **Other manifest changes** (API URL, realm, roles, navigation) follow the same
  suspend, import and review steps.
- **No portal release is needed** for either.

## Local development

1. In the partners-portal repository, build the module and serve `dist/` with CORS
   on port 4116 (for example `vite preview --port 4116`, with `preview.cors` set as
   in the [hosted starter](../../../examples/hosted-microfrontend/vite.config.ts)).
2. Run its API on port 7088.
3. In the local portal, onboard the client from
   [`onboarding-draft.development.json`](onboarding-draft.development.json), as in
   step 1 of the checklist. If your local portal does not run at
   `http://localhost:5173`, change the four addresses in the draft first. Add the
   role `partners_portal_access` and assign it to your test user.
4. Import [`development.yaml`](development.yaml) into the local portal and activate it.

This replaces wiring the package into the shell's build, as
[#479](https://github.com/mohuganda/moh-sso-dashboard/pull/479) proposed.
