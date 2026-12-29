# Hosted modules

A **hosted module** is a frontend that another team builds, deploys and hosts on its
own server, and that appears inside the portal as if it were built in. The portal
needs no code change, rebuild or release to add one: an administrator imports the
module's [application manifest](application-manifests.md), and the shell loads the
module from the manifest's `entryUrl` at `/apps/extensions/<id>`.

This guide is for the developers of such a module. It covers the manifest, what the
shell gives the module, how to build and host it, how it calls its own backend, and
how to check it before it goes live. Start from the
[hosted microfrontend starter](../examples/hosted-microfrontend/README.md), which
already follows every rule here.

## Choose the right kind of integration

| You are building                                                           | Use                                                                       | Portal change                                 |
| -------------------------------------------------------------------------- | ------------------------------------------------------------------------- | --------------------------------------------- |
| A web application with its own pages and sign-in, opened from the launcher | An `external` manifest ([onboarding handbook](platform-onboarding.md))    | None                                          |
| UI that should render **inside** the portal, built and hosted by your team | A hosted module (this guide): a `microfrontend` manifest                  | None                                          |
| A module owned and released with the portal itself                         | A workspace app ([module development](module-development.md))             | A portal PR and release                       |
| A widget in an existing portal screen                                      | An extension ([writing portal extensions](portal-extension-authoring.md)) | Built-in modules only (see [limits](#limits)) |

## How the portal loads a hosted module

```mermaid
sequenceDiagram
  participant U as User
  participant S as Portal shell
  participant B as Portal backend
  participant M as Module host
  U->>S: Opens /apps/extensions/partners
  S->>B: GET /applications/partners/manifest
  B-->>S: launch: entryUrl, appName, config (only if the user has access)
  S->>M: import(entryUrl) with the portal's import map
  M-->>S: bootstrap, mount, unmount
  S->>S: mount(props) into the page
```

The backend answers only for an **active** application that the user can access, so
the manifest's `access.roles` gate the page as well as the launcher tile.

## Sample manifests

Import one manifest per environment. Only `spec.environment`, the URLs and `config`
usually differ between them.

### Production

```yaml
apiVersion: portal.moh.go.ug/v1alpha1
kind: Application
metadata:
  # Lowercase letters, digits and dashes. Must equal the Keycloak client ID.
  id: partners
  name: Partners portal
  # Your module's version. Bump it when you change the manifest.
  version: 1.4.0
  description: Implementing partner registration and reporting
spec:
  # Must equal the backend's ENVIRONMENT setting exactly.
  environment: production
  owner:
    team: Partnerships unit
    name: Partners portal administrator
    email: partners-support@example.org
  supportUrl: https://partners.example.org/support
  icon: partnership
  category: Partners
  launch:
    mode: microfrontend
    # Always /apps/extensions/<metadata.id>.
    route: /apps/extensions/partners
    # Scoped, unique, and not in the @moh-sso scope.
    appName: "@moh-extensions/partners"
    # The built entry file. HTTPS, no query or fragment.
    entryUrl: https://partners.example.org/portal/single-spa.js
    # Public settings, passed to the module as props.config. Strings only;
    # never secrets. apiBaseUrl also becomes props.apiBaseUrl.
    config:
      apiBaseUrl: https://partners.example.org/api
      keycloakUrl: https://sso.health.go.ug
      keycloakRealm: moh
      keycloakClientId: partners
  access:
    # Client roles on the Keycloak client "partners". A user needs any one.
    roles: [partners_viewer, partners_editor]
  # true: the portal's side panel shows the navigation below. false: no panel, and
  # the module keeps its own navigation.
  sideNavigation: true
  navigation:
    # Side navigation entries; every path stays under the route.
    - id: partners-home
      label: Partners
      path: /apps/extensions/partners
    - id: partners-reports
      label: Partner reports
      path: /apps/extensions/partners/reports
      # Optional. Each permission must already exist and be active.
      requiredPermissions: [surveillance:read]
```

### Development

The same module running on a developer's machine. Loopback HTTP URLs are accepted
only when `environment` is `development` or `test`.

```yaml
apiVersion: portal.moh.go.ug/v1alpha1
kind: Application
metadata:
  id: partners
  name: Partners portal
  version: 1.4.0
spec:
  environment: development
  owner:
    team: Partnerships unit
    name: Partners portal developer
    email: partners-dev@example.org
  supportUrl: https://partners.example.org/support
  launch:
    mode: microfrontend
    route: /apps/extensions/partners
    appName: "@moh-extensions/partners"
    entryUrl: http://localhost:4317/single-spa.js
    config:
      apiBaseUrl: http://localhost:4318/api
      keycloakUrl: https://localhost:8443
      keycloakRealm: moh
      keycloakClientId: partners
  access:
    roles: [partners_viewer]
```

The full field rules are in the [manifest field reference](application-manifests.md#field-reference).
The microfrontend-specific ones:

| Field                    | Rule                                                                                                                                                                                       |
| ------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `metadata.id`            | `^[a-z][a-z0-9-]{1,99}$`; equals the Keycloak client ID.                                                                                                                                   |
| `launch.route`           | Exactly `/apps/extensions/<metadata.id>`.                                                                                                                                                  |
| `launch.appName`         | `@scope/name` in lowercase, outside `@moh-sso/`, unique across manifests.                                                                                                                  |
| `launch.entryUrl`        | Absolute HTTPS without credentials, query or fragment; loopback HTTP in development and test.                                                                                              |
| `launch.config`          | Optional; at most 32 camelCase keys with one-line string values. Keys that look like secrets are rejected. See [runtime settings](application-manifests.md#runtime-settings-launchconfig). |
| `spec.navigation[].path` | Under `launch.route`.                                                                                                                                                                      |
| `spec.sideNavigation`    | Optional; `false` keeps the module's own navigation. See [keep your own navigation](#keep-your-own-navigation).                                                                            |

## What the shell passes to the module

`bootstrap`, `mount` and `unmount` each receive these props. The types are in
`@moh-sso/framework` (`MicrofrontendRuntimeProps`).

| Prop            | Type                                           | Contents                                                                                                                                                                                             |
| --------------- | ---------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `domElement`    | `HTMLElement`                                  | The container to render into. Render nothing outside it.                                                                                                                                             |
| `basename`      | `string`                                       | `/apps/extensions/<id>`; root your router here.                                                                                                                                                      |
| `config`        | `Record<string, string>`                       | The manifest's `launch.config`. Each entry is also passed as a top-level prop (`props.keycloakUrl`), as single-spa does with customProps, unless it names a prop in this table.                      |
| `apiBaseUrl`    | `string \| undefined`                          | `config.apiBaseUrl`, if set.                                                                                                                                                                         |
| `auth`          | `{ isAuthenticated, user? }`                   | The signed-in portal user. Display only: it is not a credential (see [calling your backend](#call-your-own-backend)).                                                                                |
| `healthContext` | `{ activeContext?, contexts, selectContext? }` | The user's selected health context (national, region, district) and the ones they can choose. When the user switches context, the shell also fires a `moh:health-context-changed` event on `window`. |
| `eventBus`      | `{ publish, subscribe }`                       | The portal's application event bus, for events between modules.                                                                                                                                      |
| `navigation`    | `{ set(items), clear() }`                      | Sets the module's pages in the portal's side panel. See [side panel pages](#side-panel-pages).                                                                                                       |

### Side panel pages

While the module is open, the side panel shows the manifest's `navigation` as a tree:
items with `children` are folders with a +/− toggle, and the others are pages. Top-level
folders and the folders that lead to the current page start open. A module whose pages
depend on who is signed in to it (roles of its own) can replace them at run time with
`props.navigation.set(items)`: each item has an `id`, a `label`, and a `path` under
`basename`, or `children` for a folder of pages and further folders. The shell drops
items outside `basename` and folders more than four levels deep, and keeps at most 200
items. Call
`props.navigation.clear()` to show the manifest's pages again, for example when the
person signs out of the module. The menu stays while the person moves to other
portal pages and is gone on reload until the module sets it again.

```ts
props.navigation?.set([
  {
    id: "overview",
    label: "Overview",
    children: [
      {
        id: "analytics",
        label: "Analytics",
        path: `${props.basename}/analytics`,
      },
    ],
  },
  { id: "orders", label: "Orders", path: `${props.basename}/orders` },
]);
```

A module that sets its own pages hides its own sidebar inside the portal (see
[leave the portal's own controls to the portal](#leave-the-portals-own-controls-to-the-portal)).
Portals released before this prop pass no `navigation`: keep your own menu then.

### Keep your own navigation

To keep the module's own sidebar and menus instead of the portal's side panel, set
`sideNavigation: false` under `spec` in the manifest:

```yaml
spec:
  sideNavigation: false
  navigation: # still stored, and shown again if the panel is turned back on
    - id: partners-home
      label: Partners
      path: /apps/extensions/partners
```

The rail keeps the application, but the portal shows no application panel for it
and passes no `navigation` prop, so the module shows its own menu, as it does in
older portals. An administrator can change the same setting later with **Show in
the side navigation** (Admin → RBAC → the application → Settings, or Admin →
Systems). Importing the manifest again sets it back to what the manifest says.

## Leave the portal's own controls to the portal

The portal already shows a top bar with the portal name, the application switcher,
the user's profile and sign-out, and a side panel with the module's pages. A module
that draws its own copies inside the portal shows everything twice. Many modules
are also standalone websites that need those controls, so draw them only outside
the portal:

- **Inside the portal, draw no top bar, application switcher, profile or sign-out
  control.** Start the module at its page content: a page title, breadcrumbs or
  tabs are fine.
- **Draw no sidebar while `props.navigation` is set.** Give the portal your pages
  instead (manifest `navigation`, or `props.navigation.set()`). To keep your own
  sidebar, set `spec.sideNavigation: false`; the portal then shows no panel and
  passes no `navigation`.
- **Check `isHostedInPortal()`** from `@moh-sso/framework` (or `@moh-sso/ui`) to
  decide. It is true on the portal's page, because the shell sets the
  `data-moh-portal` attribute on `<html>` before it loads any module, so it also
  works before `mount`, outside React, and in modules that do not use the framework
  (`document.documentElement.hasAttribute("data-moh-portal")`).

```tsx
import { ExternalAppHeader, isHostedInPortal } from "@moh-sso/framework";

export function Layout({ navigation, children }: LayoutProps) {
  const inPortal = isHostedInPortal();
  return (
    <div className="partners-app">
      {!inPortal && <ExternalAppHeader {...headerProps} />}
      {!(inPortal && navigation) && <Sidebar />}
      <main>{children}</main>
    </div>
  );
}
```

`ExternalAppHeader` already renders nothing inside the portal, so a module that
uses it for its standalone site needs no check for the header itself. Portals
released before this rule do not set the attribute: there `isHostedInPortal()` is
false and the module behaves as before.

`make module-check MOUNT=1` mounts the module on a page marked as the portal and
fails when it draws a top bar (`role="banner"`, a Carbon header, or a `<header>`
that is not inside a section of the page) or a sign-out control. It warns about a
sidebar drawn while `navigation` is set.

The check sees only what the module draws **before anyone signs in to it**: it
mounts the module without a user, so a module that waits for its own Keycloak
sign-in shows its loading or sign-in screen, and a layout drawn only for a
signed-in user is never checked. A pass therefore does not prove the module is
clean. Before registering a module, also open it in the portal while signed in
and confirm the portal shows one header, one sign-out and one menu.

## Build the module

The module is one browser ES module (the entry) plus any chunks, CSS and data files
next to it.

- **Ship the entry as a native ES module.** The shell loads it with the browser's
  own `import(entryUrl)` and gives it the portal's import map for the shared
  libraries. The shell has no SystemJS, Webpack Module Federation, UMD or CommonJS
  loader, and will not get one: every user would download it for the sake of one
  module. So an entry built as a `System.register` bundle, a Federation
  `remoteEntry.js`, a UMD file or `require()` calls does not load.
  - With Vite, Rollup or esbuild, build with `format: "es"`, as the
    configuration below does.
  - With Webpack, build an ES module library (`experiments.outputModule: true`,
    `output.library.type: "module"`) and mark the shared libraries as externals.
  - If a bundle cannot be rebuilt, put a small ES module entry in front of it.
    The entry exports the lifecycle and loads the old bundle in `bootstrap`,
    using a loader it bundles itself: for example the Federation runtime or
    SystemJS. The loader then runs only while your module is open, and only for
    your module. Shared libraries loaded this way are separate copies, so React
    and `@moh-sso/*` must still come from the portal's import map as described
    below.

- **Depend on `@moh-sso/framework`.** It re-exports every `@moh-sso` shared package
  (auth, API, config, UI, the microfrontend and extension runtime), so a module
  needs one portal dependency instead of nine. Its `@moh-sso/framework/testing`
  entry tests a module outside the portal, `@moh-sso/framework/vite` gives the
  build settings below, and `reportError` shows errors the portal's way; see the
  [package README](../frontend/packages/framework/README.md).

- **Export the lifecycle by name** from the entry: `bootstrap`, `mount` and
  `unmount`. `createReactMicrofrontendLifecycle(Root)` from `@moh-sso/framework`
  builds them for a React component.
- **Use the portal's shared libraries instead of bundling them.** The portal's import
  map already provides React, React DOM, React Router, React Redux, Redux Toolkit,
  Carbon (`@carbon/react`), single-spa, single-spa-react and every `@moh-sso/*`
  package. Mark them external so the page has one React (a second copy breaks hooks)
  and one auth and extension registry. Bundle everything else, such as
  `keycloak-js`, chart libraries or date libraries.

  ```ts
  // vite.config.ts (excerpt; the starter has the full file)
  const shared = [
    "react",
    "react-dom",
    "react-redux",
    "react-router-dom",
    "@reduxjs/toolkit",
    "@carbon/react",
    "single-spa",
    "single-spa-react",
  ];
  export default defineConfig({
    base: "./",
    build: {
      lib: {
        entry: "src/single-spa.tsx",
        formats: ["es"],
        fileName: () => "single-spa.js",
      },
      rollupOptions: {
        external: (id) =>
          id.startsWith("@moh-sso/") ||
          shared.some((name) => id === name || id.startsWith(`${name}/`)),
      },
    },
  });
  ```

- **Match the portal's versions.** Build against the React and `@moh-sso/*`
  versions the target portal runs. Its `/import-map.json` lists them, and
  [`distribution.json`](../distribution.json) pins the `@moh-sso/*` versions of each
  release.
- **Load your own files relative to the module**, never the page. The page is the
  portal, on another host:

  ```ts
  const url = new URL("data/regions.json", import.meta.url);
  ```

- **Stay in your container.** Scope CSS under a root class, keep routes under
  `basename`, and remove timers, listeners and DOM in `unmount`.
- **Ship no CSS that restyles the portal.** While the module is open, its
  stylesheet applies to the whole page, so a rule such as `.cds--btn { ... }`,
  `.page-header { ... }` or `body { ... }` changes the portal around it. When
  the user leaves, the portal turns off the stylesheets loaded from the entry's
  folder and from `assetsBaseUrl`, and turns them back on when the module opens
  again. Styles the module adds another way (a `<style>` element, a stylesheet
  from elsewhere) stay on. Start each rule with your own class
  (`.reports-app .cds--btn`), and don't bundle Carbon's stylesheet or IBM Plex
  fonts: the portal loads them. The CSS guard in `hostedModuleConfig`
  (`@moh-sso/framework/vite`) fails the build on such rules, and
  `make module-check` checks a deployed module's stylesheets the same way.

## Host the module

Serve the build output from any static host or CDN:

- `Access-Control-Allow-Origin: *`, or the portal's origin, on every file;
- `.js` files as `text/javascript`;
- HTTPS outside development.

Keep `entryUrl` stable and let the entry file revalidate, while hashed chunks are
cached long-term. A new deployment then reaches users without a manifest change:

```nginx
location /portal/ {
    add_header Access-Control-Allow-Origin "*" always;
    location = /portal/single-spa.js {
        add_header Access-Control-Allow-Origin "*" always;
        add_header Cache-Control "no-cache" always;
    }
    location ~* \.(js|css)$ {
        add_header Access-Control-Allow-Origin "*" always;
        add_header Cache-Control "public, max-age=31536000, immutable" always;
    }
}
```

Change the manifest only when `entryUrl`, `config`, roles or navigation change.

## Call your own backend

The portal keeps its session in a server-side cookie and gives modules no access
token. `props.auth.user` says who is signed in, but your backend cannot trust
anything the browser sends about the user. Get a token of your own:

1. **Use the application's Keycloak client** (the one whose client ID is
   `metadata.id`) as a **public** client with the standard flow and PKCE S256. Set:
   - **Valid redirect URIs:** `https://<portal host>/silent-check-sso.html`
   - **Web origins:** `https://<portal host>`
   - An audience mapper for your backend, if it checks `aud`.
2. **Sign in silently with `keycloak-js`** (bundled in your module). The user
   already has a Keycloak session from signing in to the portal, so `check-sso`
   returns a token without a prompt. The portal serves `/silent-check-sso.html` for
   this.

   ```ts
   import Keycloak from "keycloak-js";

   const keycloak = new Keycloak({
     url: props.config.keycloakUrl,
     realm: props.config.keycloakRealm,
     clientId: props.config.keycloakClientId,
   });
   await keycloak.init({
     onLoad: "check-sso",
     pkceMethod: "S256",
     silentCheckSsoRedirectUri: `${window.location.origin}/silent-check-sso.html`,
     checkLoginIframe: false,
   });

   async function api(path: string, init: RequestInit = {}) {
     await keycloak.updateToken(30);
     return fetch(`${props.apiBaseUrl}${path}`, {
       ...init,
       headers: { ...init.headers, Authorization: `Bearer ${keycloak.token}` },
     });
   }
   ```

3. **Validate the token in your backend:** signature, issuer, audience, expiry, and
   your client roles for each operation. The
   [identity contract](platform-identity.md#interactive-client) covers token
   validation. Its [access decision endpoint](platform-identity.md#access-decisions)
   makes a portal suspension take effect at once. It accepts your module client's
   token because the manifest declares it as `keycloakClientId`; ask for
   `identity:read` (`keycloakScope`) and give the client the platform audience.

Keep tokens in memory; never store them in `localStorage`. Never use, request or
forward the portal's own cookies or tokens.

If Keycloak is on a different **site** from the portal (another registrable domain,
not just another subdomain), browsers that block third-party cookies can make
`check-sso` return "not authenticated". Then call `keycloak.login()` from a button,
or host Keycloak and the portal on the same site.

## Test against a deployed portal

A portal with developer tools on loads chosen modules from another URL, such as
your machine, while everything else stays as deployed. Developer tools are off
unless the deployment sets `FRONTEND_DEVTOOLS=true`;
keep them off in production.

1. Serve your build with CORS: `npm run dev` in the starter serves
   `http://localhost:4317/single-spa.js`.
2. In the portal, open the browser console and run
   `localStorage.setItem("devtools", "true")`, then reload. A dev tools button
   appears at the bottom left.
3. Add an override. The module name is your manifest's `entryUrl` (for a portal
   app or package, its import map name, such as `@moh-sso/users`); the URL is your
   local build. Or from the console:

   ```js
   importMapOverrides.addOverride(
     "https://partners.example.org/portal/single-spa.js",
     "http://localhost:4317/single-spa.js",
   );
   ```

4. Reload. The portal now imports your local build. Remove the override in the
   panel, or with `importMapOverrides.resetOverrides()`, to go back.

Overrides live in your browser only. They need a browser that accepts more than
one import map on a page, such as current Chrome or Edge (133 or later).

## Register and release

Each step is labelled with the system it changes; see
[where each step happens](onboarding-keycloak-and-portal.md) for the full walkthrough.

1. **Keycloak:** create the client (`metadata.id`) from **Admin → Clients →
   Onboard application**, enable it, and create a client role for **each** role in
   `spec.access.roles` (**Client roles** tab). Since 1.27.7
   the import in step 3 creates missing roles once the client exists, and
   validation refuses without them.
2. Check the deployed module against the target portal:

   ```sh
   make module-check URL=https://partners.example.org/portal/single-spa.js \
     PORTAL=https://portal.example.org MOUNT=1 \
     MODULE_CONFIG='{"apiBaseUrl":"https://partners.example.org/api"}'
   ```

   It reports missing CORS, a wrong content type, a bundled React, imports the
   portal does not provide, CSS that would restyle the portal, and missing
   lifecycle exports. With `MOUNT=1` it also mounts and unmounts the module and
   fails if the module draws its own top bar or sign-out inside the portal
   ([leave the portal's own controls to the portal](#leave-the-portals-own-controls-to-the-portal)).
   It mounts the module without a signed-in user, so also open the module in a
   test portal while signed in and check that the portal shows one header, one
   sign-out and one menu.

3. **Portal:** **Admin → Systems → Import manifest**. Review the preview, import,
   then move the application through configured → validated → approved → active.
4. **Keycloak:** grant the access roles to users or groups (**Admin → Users →**
   user **→ Roles and access → Application roles**, which writes to Keycloak).

To change the manifest later, suspend the application, import the new manifest
and take it through review again. Releasing new module code at the same
`entryUrl` needs no portal step.

## Limits

- The route is always `/apps/extensions/<id>`.
- `config` values are public strings. Keep credentials in your backend.
- Hosted modules cannot yet contribute extensions to portal screens:
  [`portal-config.json`](portal-configuration.md) loads extensions only from
  modules in `distribution.json`.
- The shell mounts a hosted module directly, not through single-spa orchestration,
  so `props.mountParcel` is not set.

## Troubleshooting

| Symptom                                                                   | Cause and fix                                                                                                                                                                                                   |
| ------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| "Application unavailable" in the portal                                   | The application is not active, the user lacks every `access.roles` role, or the manifest's `route` does not match. Check its lifecycle status and the user's roles in Admin → RBAC.                             |
| "Unable to load @scope/name. Failed to fetch dynamically imported module" | The entry is unreachable or CORS blocks it. Run `make module-check`; the browser console shows the blocked URL.                                                                                                 |
| "The application must export bootstrap, mount and unmount functions."     | The entry does not export all three as named functions, or it is not an ES module: a SystemJS, Module Federation, UMD or CommonJS bundle loads with no exports. See [build the module](#build-the-module).      |
| The portal shows two headers, two sign-out buttons or two menus           | The module draws its own top bar or sidebar inside the portal. Hide them when `isHostedInPortal()` is true; see [leave the portal's own controls to the portal](#leave-the-portals-own-controls-to-the-portal). |
| "Invalid hook call" or two Reacts in the console                          | React was bundled into the module. Mark it external. `make module-check` reports `contains a bundled copy of React`.                                                                                            |
| `Failed to resolve module specifier "x"`                                  | The module imports a library the portal's import map does not provide. Bundle it.                                                                                                                               |
| Data or CSS 404s on the portal's host                                     | A path was resolved against the page. Use `new URL(path, import.meta.url)`.                                                                                                                                     |
| `check-sso` never authenticates                                           | The redirect URI or web origin is missing on the Keycloak client, or third-party cookies are blocked (see [calling your backend](#call-your-own-backend)).                                                      |
| Import rejects `launch.config`                                            | See the [manifest errors](application-manifests.md#errors-and-fixes).                                                                                                                                           |

## Worked example

[`infra/applications/partners-portal/`](../infra/applications/partners-portal/README.md)
onboards the Partners Portal, an existing single-spa module published to npm. It has
production and development manifests that load the module from jsDelivr,
onboarding drafts that create its Keycloak client in **Admin → Clients**, and the
checklist the administrators follow.

## Related

- [Application manifests](application-manifests.md): every field, the import
  workflow and the errors.
- [Hosted microfrontend starter](../examples/hosted-microfrontend/README.md).
- [Onboarding handbook](platform-onboarding.md): registry, roles and lifecycle.
- [Identity and authorization contract](platform-identity.md).
- [Portal configuration](portal-configuration.md): branding, modules and extensions
  per deployment.
