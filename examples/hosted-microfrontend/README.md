# Hosted microfrontend starter

A module that lives in its own repository, is built and hosted by its own team,
and appears inside the MOH portal without any change to the portal's code. The
portal loads it from the `entryUrl` in its
[application manifest](../../docs/application-manifests.md) and mounts it at
`/apps/extensions/<id>`.

The [hosted modules guide](../../docs/hosted-modules.md) covers the same ground in
more depth: sample manifests for each environment, every prop the shell passes,
hosting and caching, calling your own backend, and troubleshooting.

Copy this folder to start a new module. It is not part of the portal's npm
workspaces or build.

```sh
npm install
npm run dev       # rebuilds on change and serves dist/ on http://localhost:4317 with CORS
npm run build     # type-checks and writes dist/
```

## The contract

A hosted module works in the portal when it does these seven things. The
[module check](#check-a-module) tests each one.

| #   | Rule                                                                                                                                                                                                                                                                                                                                            | How this starter does it                                                                                                                    |
| --- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | **One ES module entry** with named `bootstrap`, `mount` and `unmount` functions. That file's URL is the manifest's `launch.entryUrl`.                                                                                                                                                                                                           | `src/single-spa.tsx`, built to `dist/single-spa.js` with `createReactMicrofrontendLifecycle`.                                               |
| 2   | **Share the portal's libraries; don't bundle them.** React, React DOM, the router, Redux, Carbon, single-spa and every `@moh-sso/*` package come from the portal's import map, so there is one React and one auth and extension registry on the page. Any other dependency is bundled.                                                          | `external` in `vite.config.ts`.                                                                                                             |
| 3   | **Settings come from the manifest.** Read `props.config` (the manifest's `launch.config`) and `props.apiBaseUrl`; don't read portal environment variables or hard-code hosts. Never put secrets in config.                                                                                                                                      | `HostedExampleRoot` in `src/root.component.tsx`.                                                                                            |
| 4   | **Load your own files relative to the module**, never the page, because the page is the portal on another host.                                                                                                                                                                                                                                 | `assetUrl()` in `src/assets.ts` (uses `import.meta.url`); `public/` is copied next to the entry. CSS is loaded the same way in `bootstrap`. |
| 5   | **Serve with CORS** (`Access-Control-Allow-Origin: *` or the portal origin), JavaScript files as `text/javascript`, over HTTPS. Loopback HTTP is only accepted for `development` and `test` manifests.                                                                                                                                          | `preview.cors` for local work; configure your web server or CDN the same way.                                                               |
| 6   | **Stay in your container.** Render only into `props.domElement`, scope CSS under your root class (no rules that start with an element, `:root` or a Carbon class such as `.cds--btn`; the module check reports them), keep routes under `props.basename`, and clean up in `unmount`.                                                            | Scoped `.hosted-example` styles; the React lifecycle unmounts its root.                                                                     |
| 7   | **Leave the portal's own controls to the portal.** Inside the portal draw no top bar, application switcher, profile or sign-out, and no sidebar while `props.navigation` is set; `isHostedInPortal()` from `@moh-sso/framework` tells you where you are ([details](../../docs/hosted-modules.md#leave-the-portals-own-controls-to-the-portal)). | The starter draws only page content.                                                                                                        |

The shell also passes `auth` (the signed-in user), `eventBus` and
`healthContext`. Types are in `@moh-sso/framework` (`MicrofrontendRuntimeProps`),
the one portal package a module depends on: it re-exports every `@moh-sso`
package, and `@moh-sso/framework/testing` tests a module outside the portal
([package README](../../frontend/packages/framework/README.md)).
Your own API must check the user's token itself; showing a page in the portal
is not authorization.

## Register it

1. Host `dist/` somewhere the portal's users can reach, with CORS.
2. Edit `manifest.yaml`: `metadata.id`, `spec.environment`, owner, `entryUrl`,
   `config` and `access.roles`. Use one manifest per environment.
3. In the portal: **Admin → Systems → Import manifest**, review the preview, then
   take the application through configured → validated → approved → active.

Changing `config` or `entryUrl` later is a manifest change: suspend the
application, import the new manifest, and review it again.

## Check a module

From the portal repository, against any portal that runs the release you target:

```sh
make module-check URL=https://modules.example.org/hosted-example/single-spa.js \
  PORTAL=https://portal.example.org MOUNT=1 MODULE_CONFIG='{"apiBaseUrl":"https://api.example.org"}'
```

It reads that portal's `/import-map.json` and fetches the entry and its chunks
with the portal's origin. It reports:

- a missing CORS header or wrong content type;
- a bundled copy of React;
- an import the portal's map does not provide;
- with `MOUNT=1`, a top bar or sign-out control drawn inside the portal, on the
  screen the module shows before anyone signs in to it (check the signed-in
  screens by opening the module in the portal).

It then imports the entry in Chromium the way the shell does and checks the
three exports. With `MOUNT=1`, it also mounts the module with the given config
and unmounts it.

Run it before importing the manifest, and again after changing the module's
dependencies. The first run needs Playwright's browser:
`cd frontend && npx playwright install chromium`.
