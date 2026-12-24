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
| [`onboarding-draft.development.json`](onboarding-draft.development.json) | The same for a local portal at `http://localhost:3000`. |

The portal entry and Keycloak client are named `partners`. The first production
entry, `partners-portal`, was retired on 2026-12-12. Retirement is permanent and
keeps that entry's id, route and single-spa name, so they can't be reused.

## What the module expects

Read from version 1.1.1 of the published package:

| Setting (`launch.config`) | Used for | Production value |
| --- | --- | --- |
| `apiBaseUrl` | Every call to the partners backend. | The partners API base URL (**to confirm**). |
| `assetsBaseUrl` | Maps (`data/*.geojson`, `data/*.csv`) and Excel templates (`templates/*.xlsm`). | The folder that holds the package's `dist/`. |
| `keycloakUrl`, `keycloakRealm`, `keycloakClientId` | keycloak-js sign-in for the partners backend. Without them the module falls back to `http://localhost:8080`, realm `moh-intranet`. | `https://auth.health.go.ug`, `MoH` (the portal's realm), `partners`. |

The module reads these as top-level props. The shell passes `launch.config` entries
both as top-level props and under `props.config`, from the portal release that
includes this folder. On an older shell only `apiBaseUrl` reaches the module.

From 1.1.0 the module also sets its own pages in the portal's side panel with
`props.navigation.set`, replacing the manifest's single entry, and clears them on
sign-out. With `sideNavigation: false` the portal passes no `navigation`, and the
module shows its own menu.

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

Each step says which system it changes: **Keycloak** (the client, its roles and
who holds them) or the **portal** (the application entry, its review and access
roles). Some portal screens change Keycloak for you. The role
`partners_portal_access` must exist in **both**, and the manifest import creates
only the portal's copy, so **don't skip step 1b**. Why, and how to check each
side: [Keycloak or portal: where each onboarding step happens](../../../docs/onboarding-keycloak-and-portal.md).

1. **Keycloak: create the client, its role, and enable it** (from the portal).

   **a. Create the client.**
   - Open **Admin → Clients → Onboard application**.
   - Under **Import a draft from another environment**, choose
     [`onboarding-draft.production.json`](onboarding-draft.production.json).
     It fills in a public client with PKCE (S256) and these exact URLs:
     - redirect URIs: the module's home and the portal's silent sign-in page.
       Keep them in that order: portal releases up to 1.27.6 compare them in
       the order Keycloak returns them, and fail the other way round (see
       [Troubleshooting](#troubleshooting));
     - logout URI: the portal;
     - web origin: the portal.

     Leave **Register an external portal launcher entry** off: the manifest
     creates the portal entry in step 3.
   - Continue to **Review**, confirm the URLs and apply. The result says
     *Provisioned and verified. Client is disabled*.

   **b. Create the client role.** Required. Portals after 1.27.6 also create it
   when you import the manifest (step 3) after this client exists, and refuse
   validation without it.
   - On the result screen under **Client roles** (on 1.27.6, expand **Configure
     client roles (optional)**), or later on **Admin → Clients → `partners` →
     Client roles**.
   - **Add role**, name `partners_portal_access` (exactly), a description such as
     *Opens the Partners Portal*, save.
   - Check it is listed. Without it, step 5 fails and no one sees the tile.

   **c. Enable the client.** **Admin → Clients**, switch on `partners`.
2. **Check the module against production** (no system changes):

   ```sh
   make module-check \
     URL=https://cdn.jsdelivr.net/npm/@moh-sso/partners-portal@1.1.1/dist/single-spa.js \
     PORTAL=https://portals.health.go.ug MOUNT=1
   ```

   Version 1.1.1 loads its shared imports from the portal, mounts and unmounts.
   The check still reports one problem and one warning, both in the package, not
   in these files:
   - **CSS that would restyle the portal.** The package's stylesheet has global
     rules (`*`, `ag-grid`, `body.evd-map-expanded`, …). The shell still loads the
     module, but while it is open those rules can change the portal's own pages.
     The fix is in the partners-portal repository: scope the rules under the
     module's root class and build with `hostedModuleConfig` from
     `@moh-sso/framework/vite`.
   - **`assets/leaflet.css` returns 404.** The module refers to it but the package
     doesn't ship it, so maps may render without Leaflet's styles.
3. **Portal: import the manifest.** Open **Admin → Systems → Import manifest**
   and paste `production.yaml`. The preview should show **Proposed create** for
   `partners`, with `partners_portal_access` as the access role and under
   **Local role definitions to create**: that is the portal's copy, not the
   Keycloak role from step 1b.
4. **Portal: review the application.** On **Admin → RBAC**, select `partners`. An
   import leaves it *registered*; in **Application lifecycle** take it through
   configured → validated → approved → active, one step at a time. Approving and
   activating need the RBAC roles-write permission as well as RBAC write.
   On 1.27.6, validation doesn't check Keycloak, so it passes even if step 1b was
   skipped. Later releases refuse it and offer **Create in Keycloak**.
5. **Keycloak: grant access.** **Admin → Users →** user **→ Roles and access →
   Application roles**, expand *Partners Portal*, tick `partners_portal_access`,
   save. The list shows only active applications, so do this after step 4.
   Saving writes to Keycloak and fails if the role from step 1b doesn't exist.
   For many users grant it to a group. Users who hold the realm role `user` (the
   default) need nothing else; otherwise map `portal:access`, `systems:read` and
   `systems:launch` to the role on **Admin → RBAC → System Roles** (portal).
   The module still applies its own permissions to each page.
6. **Check.** The user signs out and in again, the Partners tile appears, and
   `https://portals.health.go.ug/apps/extensions/partners` opens.

## Sign-in fallback

The portal's onboarding accepts only exact redirect URLs, with no wildcards. Silent
sign-in uses `/silent-check-sso.html` and works on every page of the module. If a
browser blocks the silent check (third-party cookies with Keycloak on another
site), keycloak-js falls back to a full-page sign-in. That fallback returns to the
page the user was on, which Keycloak accepts only for the module's home page. If
the partners team sees that case, add the other entry pages as redirect URIs on
the client.

## Updating

- **New module version:** change `1.1.1` in `entryUrl`, `assetsBaseUrl` and
  `metadata.version`, run `make module-check` on the new URL, then suspend the
  application, import the manifest and take it through review again
  (suspended → configured → validated → approved → active).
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
   step 1 of the checklist. It expects the portal at `http://localhost:3000`, as
   the dev stack runs it; otherwise change the four addresses in the draft first.
   Add the role `partners_portal_access` and assign it to your test user.
4. Import [`development.yaml`](development.yaml) into the local portal and activate it.
   Its `keycloakUrl` and `keycloakRealm` are the dev example's
   (`http://localhost:8081`, `moh-realm`). If your `infra/env/dev.env` uses
   another Keycloak address or the `moh-dev` realm, change them to match
   `KEYCLOAK_EXTERNAL_URL` and `KEYCLOAK_REALM`, or the module can't sign in.

This replaces wiring the package into the shell's build, as
[#479](https://github.com/mohuganda/moh-sso-dashboard/pull/479) proposed.

## Troubleshooting

Each entry below was reproduced against a disposable portal and Keycloak built
from the portal's release code, in production mode with the production realm
export, and in development mode.

### Onboarding

When onboarding stops at **Apply** with *Provisioning did not complete*, the
portal backend logs the reason on a line starting `[CLIENT ONBOARDING]`, and the
`client.onboarding_failed` audit event records it (from the release after
1.27.6; earlier releases log nothing).

| What you see | Cause | What to do |
| --- | --- | --- |
| **Apply:** *Provisioning did not complete. The client remains disabled; review its draft and retry.* Retrying fails the same way. | Releases up to 1.27.6 compare the redirect URIs in the order Keycloak returns them, and Keycloak reorders them. With the redirect URIs the other way round, Keycloak returns them reversed and verification fails. The log says `client security verification failed … redirects=false`. | Use the draft as it is in this folder (module home first). It also repairs a client left behind by a failed attempt: preview shows **update**, and apply succeeds. Later releases accept any order. |
| **Apply:** *Provisioning did not complete* and the log says `required client scope is missing: email` (or `profile`). | The realm has no `email` or `profile` client scope. Onboarding assigns both. | Create the missing client scope in Keycloak (**Client scopes**), then apply again. |
| **Preview:** *select this deployment's environment before reviewing* | The draft's `environment` isn't this portal's, for example the development draft on production. | Use the draft for this environment. |
| **Preview:** *URLs must be absolute HTTP(S) URLs without wildcards, credentials or fragments* | A redirect, logout or origin URL has `*`, `#…` or `user@`, or is relative. Plain `http://` is accepted only for loopback addresses on development and test portals. | List each exact URL. |
| **Apply:** *Configuration changed; preview and review it again* | The draft changed after preview, or the review is stale. | Preview again, then apply. |
| **Preview** shows **update** instead of **create** | A `partners` client already exists in the realm: an earlier attempt, or a confidential client created by a backend restart on releases up to 1.23.0. | A disabled client left by a failed attempt is updated in place. Delete a *Confidential* `partners` client first (see the checklist). |
| The Partners Portal tile doesn't appear | The user doesn't hold `partners_portal_access` on the `partners` client in Keycloak, the client is disabled, or the application isn't *active*. The portal's own copy of the role isn't enough. | Add the client role (Keycloak, step 1b), enable the client (Keycloak, 1c), activate the application (portal, step 4), and grant the role (Keycloak, step 5). The user then signs in again. |
| Saving the user's access fails with *Unable to update user access* | The Keycloak client role `partners_portal_access` doesn't exist (step 1b skipped). | Create it on **Admin → Clients → `partners` → Client roles**, then save again. |
| Partners isn't listed under the user's **Application roles** | The application isn't *active* in the portal. | Finish step 4. |
| **Validate** refused: *Keycloak client "partners" lacks the access roles partners_portal_access* (portals after 1.27.6) | Step 1b was skipped. | Click **Create in Keycloak** on the lifecycle panel, or add the role on **Admin → Clients**. |
| **Validate** refused: *Keycloak has no client "partners"* | Step 1a wasn't done in this realm. | Onboard the client, then **Create in Keycloak**. |

### Manifest import

| What you see | Cause | What to do |
| --- | --- | --- |
| *suspend the existing application before changing its manifest; retired applications cannot be updated* | The application is active and the manifest changed. | Suspend it, import, then review again. Importing an unchanged manifest does nothing and needs no review. |
| *invalid application lifecycle transition; reload the application* | A review step was skipped. After an import the application is *registered* (or still *suspended*), and the next step is *configured*. | Go one step at a time: configured → validated → approved → active. |
| *microfrontend requires a unique scoped appName and route /apps/extensions/<metadata.id>* | `launch.appName` is in the `@moh-sso` scope, the route isn't `/apps/extensions/partners`, or another application uses the same name or route. The retired `partners-portal` entry keeps its id, route and name. | Keep `appName: "@moh-extensions/partners"` and `route: /apps/extensions/partners`. |
| *launch.entryUrl: HTTPS is required, with loopback HTTP allowed for development and test* | An `http://` entry URL on production. | Use the `https://` jsDelivr URL, or your own HTTPS host. |
| *manifest environment must match this deployment* | `spec.environment` isn't this portal's, for example `development.yaml` on production. | Import `production.yaml` on production. |
| The module opens but its pages show errors | `apiBaseUrl` isn't set yet (screens-only trial), or the partners API refuses the portal's origin or token. | See [Values to confirm](#values-to-confirm-with-the-partners-portal-team). |
