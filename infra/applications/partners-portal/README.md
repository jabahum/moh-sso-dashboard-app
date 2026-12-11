# Partners Portal

The Partners Portal (`@moh-sso/partners-portal` on npm) runs inside the portal as a
[hosted module](../../../docs/hosted-modules.md). The portal needs no code, build or
release for it: an administrator imports a manifest from this folder and the shell
loads the module from its entry URL at `/apps/extensions/partners-portal`.

| File | Use |
| --- | --- |
| [`production.yaml`](production.yaml) | The manifest for `portals.health.go.ug`. Replace the values marked `CONFIRM` first. |
| [`development.yaml`](development.yaml) | The manifest for a local portal, with the module and its API on the developer's machine. |
| [`keycloak-client.production.json`](keycloak-client.production.json) | The `partners-portal` client, for **Clients → Import client** in Keycloak's `moh-realm`. |

## What the module expects

Read from version 1.0.3 of the published package:

| Setting (`launch.config`) | Used for | Production value |
| --- | --- | --- |
| `apiBaseUrl` | Every call to the partners backend. | The partners API base URL (**to confirm**). |
| `assetsBaseUrl` | Maps (`data/*.geojson`, `data/*.csv`) and Excel templates (`templates/*.xlsm`). | The folder that holds the package's `dist/`. |
| `keycloakUrl`, `keycloakRealm`, `keycloakClientId` | keycloak-js sign-in for the partners backend. Without them the module falls back to `http://localhost:8080`, realm `moh-intranet`. | `https://auth.health.go.ug`, `moh-realm`, `partners-portal`. |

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
2. **The realm the partners API trusts** (`keycloakRealm`). With `moh-realm`, users
   already signed in to the portal get a token silently. The package's default,
   `moh-intranet`, is a separate realm: users would sign in a second time inside the
   module.
3. **Whether the API checks the token audience.** If it does, add an audience mapper
   for the API to the `partners-portal` client.
4. **The support mailbox and page** (`owner.email`, `supportUrl`).

## Onboarding checklist

1. **Keycloak (`moh-realm`).**
   - Import [`keycloak-client.production.json`](keycloak-client.production.json):
     a public client with PKCE (S256), the portal's silent sign-in page and the
     module's routes as redirect URIs, and the portal as web origin.
   - On that client, create the role `partners_portal_access`.
2. **Check the module against production:**

   ```sh
   make module-check \
     URL=https://cdn.jsdelivr.net/npm/@moh-sso/partners-portal@1.0.3/dist/single-spa.js \
     PORTAL=https://portals.health.go.ug MOUNT=1
   ```

   Version 1.0.3 passes, mounts and unmounts.
3. **Import the manifest.** In the portal, open **Admin → Systems → Import manifest**
   and paste `production.yaml`. The preview should show **Proposed create** for
   `partners-portal`, with `partners_portal_access` as the access role.
4. **Review the application** through configured → validated → approved → active.
5. **Grant access.** Give users or groups the `partners_portal_access` role on the
   `partners-portal` client. The module still applies its own permissions to each
   page.
6. **Open** `https://portals.health.go.ug/apps/extensions/partners-portal`.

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
3. In the local Keycloak (`moh-dev` realm), create the `partners-portal` public
   client with `http://localhost:5173/silent-check-sso.html` and
   `http://localhost:5173/apps/extensions/partners-portal/*` as redirect URIs, and
   `http://localhost:5173` as web origin. Use your local portal's address if it
   differs. Add the role `partners_portal_access` and assign it to your test user.
4. Import [`development.yaml`](development.yaml) into the local portal and activate it.

This replaces wiring the package into the shell's build, as
[#479](https://github.com/mohuganda/moh-sso-dashboard/pull/479) proposed.
