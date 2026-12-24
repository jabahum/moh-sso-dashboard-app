# Import maps

Import maps prepare the shell for independently deployed microfrontends. This page describes the generated maps, how to enable remote mode, and how to audit, cache and roll back import-map deployments. It is for frontend developers and operators.

## Files

```text
frontend/public/import-map.json
frontend/public/import-map.local.json
```

`import-map.json` is the production-style map. `import-map.local.json` maps apps to local dev server ports.

`scripts/generate-import-map.mjs` writes `public/import-map.json`. Without `FRONTEND_ASSET_BASE_URL` (the committed map) it points to:

```text
/mf/<app>/single-spa.js
/packages/<package>/index.js
```

The production Docker images (`infra/docker/frontend/Dockerfile`, `Dockerfile.nginx`, `Dockerfile.npm-modules`) set `FRONTEND_ASSET_BASE_URL=/` and `FRONTEND_BASE_PATH=/`, so the generated map points to `/mf/<app>/single-spa.js` and `/packages/<package>/index.js`, served alongside the root-based shell.

## Vendor dependencies

The import map shares these platform dependencies, so every microfrontend and package uses one instance of each:

- `react`
- `react/jsx-runtime`
- `react/jsx-dev-runtime`
- `react-dom`
- `react-dom/client`
- `react-redux`
- `react-router-dom`
- `@carbon/react`
- `@carbon/react/icons`
- `@reduxjs/toolkit`
- `single-spa`
- `single-spa-react`

`public/import-map.json` points them at `esm.sh`. Production builds don't use those URLs. After staging, `scripts/build-vendor-modules.mjs` bundles each one from the installed lockfile into a single file, `dist/assets/vendor/<name>-<hash>.js`, and rewrites `dist/import-map.json` before it is inlined into `index.html`. So production runs the dependency versions that the apps were built and tested with, from the portal's own origin, in one request per dependency.

- Each bundle keeps the other shared dependencies external, so the page still resolves a single React, Carbon, Redux and router.
- CommonJS packages such as `react-dom/client` call `require()` for their peers. The script bridges those calls to the shared ESM instances.
- `@carbon/react` and `@carbon/react/icons` contain only the exports that the staged shell, `dist/mf` and `dist/packages` bundles import. If a bundle references either module in any other way (a namespace, default, dynamic or `export *` import), the script bundles the whole module instead.
- File names carry a content hash, so nginx serves them with `Cache-Control: public, max-age=31536000, immutable`.

The shell uses the same copies. `npm run build:shell` sets `FRONTEND_SHARED_VENDORS=true`, so `vite.config.ts` leaves every non-`@moh-sso` entry of `public/import-map.json` as a bare import instead of bundling it. It does the same for the shared packages, so the shell and the apps use one `@moh-sso/state` store, one `@moh-sso/api` cache and one token-refresh path. Two packages stay bundled into the shell:

- `@moh-sso/ui`, because its styles reach the page only through the shell's CSS. `/packages/ui/index.js` doesn't load `ui.css`.
- `@moh-sso/microfrontend`, because it imports `@moh-sso/ui`. Loading it from `/packages/` would add a second copy of `@moh-sso/ui` to every page, for helpers the shell needs only a few bytes of.
 The script also scans the shell's `dist/assets` for the Carbon exports it needs, and fails the build if the shell imports a bare module that the import map doesn't provide. A shell built without the flag (for example the shell package's own `npm run build`) bundles its dependencies and runs without an import map.

`scripts/inline-import-map.mjs` adds a `<link rel="modulepreload">` after the inlined map for each self-hosted dependency that the shell entry imports statically, and for the dependencies those import in turn. The browser then fetches them in parallel with the entry. The links must follow the import map, because a module fetch that starts before the map is parsed makes browsers ignore the map.

The same script writes a `moh-microfrontend-preloads` JSON block after the links. For each app, it lists the static module graph needed to mount it (the entry and its chunks, the packages and vendor files they import, and `single-spa`/`single-spa-react`), minus what the shell already loads, plus the stylesheets the entry adds. When `main.tsx` starts, `preloadActiveMicrofrontend()` matches the current URL against the registered routes and preloads that app's files. The app then downloads while the shell authenticates, instead of after. The manifest only lists files that exist in `dist`, and the function does nothing outside orchestrated mode or without the manifest.

In `public/import-map.json`, entries for packages with a React peer dependency carry `?external=react,react-dom` (or `?external=react`). Without it, esm.sh embeds its own React and a second instance breaks hooks.

## App and package entries

App bundles in the default non-versioned map:

```text
/mf/<app>/single-spa.js
```

Production Docker builds use these root paths unchanged.

The staged app folder also contains related chunks, CSS, route files, and declarations. Remote hosts must serve the whole `/mf/<app>/` folder, not only `single-spa.js`.

Shared packages:

```text
/packages/<package>/index.js
```

Production Docker builds use these root paths unchanged.

The staged package folder may contain CSS or related files. Remote hosts should serve the whole `/packages/<package>/` folder.

## Versioned import map mode

Default mode writes local/static paths:

```text
/mf/users/single-spa.js
/packages/api/index.js
```

Versioned mode writes CDN/base URLs with module versions. The script uses the `production` module selection with source `workspace` unless `FRONTEND_MODULE_SOURCE` says otherwise, so versions come from each `package.json`, or from the `production` npm pins in `module-sources.json` when `FRONTEND_MODULE_SOURCE=npm`. It only applies when `FRONTEND_ASSET_BASE_URL` is set:

```bash
FRONTEND_ASSET_BASE_URL=https://cdn.example.com FRONTEND_VERSIONED_IMPORTS=true npm run generate:import-map
```

Example:

```json
{
  "imports": {
    "@moh-sso/users": "https://cdn.example.com/mf/users/1.5.1/single-spa.js",
    "@moh-sso/documents": "https://cdn.example.com/mf/documents/1.5.1/single-spa.js",
    "@moh-sso/api": "https://cdn.example.com/packages/api/1.6.0/index.js"
  }
}
```

Environment variables:

- `FRONTEND_VERSIONED_IMPORTS=true`
- `FRONTEND_ASSET_BASE_URL=https://cdn.example.com`

## Local import map

`public/import-map.local.json` points apps to dev servers (it is maintained by hand, not generated):

- users: `http://localhost:4101/single-spa.js`
- clients: `http://localhost:4102/single-spa.js`
- announcements: `http://localhost:4103/single-spa.js`
- audit: `http://localhost:4104/single-spa.js`
- email: `http://localhost:4105/single-spa.js`
- documents: `http://localhost:4106/single-spa.js`
- surveillance: `http://localhost:4107/single-spa.js`
- data-visualizer: `http://localhost:4108/single-spa.js`
- issue-tracker: `http://localhost:4109/single-spa.js`
- e-services: `http://localhost:4111/single-spa.js`
- utilities: `http://localhost:4112/single-spa.js`
- data-validation: `http://localhost:4114/single-spa.js`
- report-scheduler: `http://localhost:4115/single-spa.js`

It has no entry for rbac, although `npm run dev:mf:rbac` serves it on port `4113`. It contains no `@moh-sso/<package>` entries and its vendor URLs lack the `?external=` queries used in `import-map.json`.

## Enable remote mode

The shell `index.html` loads the import map before the shell module. To enable remote/orchestrated mode:

1. Set `window.__APP_CONFIG__.singleSpaOrchestration = true`.
2. Set `window.__APP_CONFIG__.microfrontendMode = "remote"`.
3. Set `window.__APP_CONFIG__.microfrontendMountMode = "orchestrated"`.
4. Make sure the import map script is present before the shell module.

   Production builds keep `import-map.json` on disk and inline the same map into `dist/index.html`.
   This avoids relying on external import-map loading, which is not consistently supported by browsers.

   Production Docker builds run `node scripts/use-runtime-config.mjs production`, which activates `public/config.production.js` with these runtime flags. At container start, `40-runtime-config.sh` rewrites `config.js` from `API_BASE_URL` and the `FRONTEND_*` variables.

5. Optionally enable import-map-overrides:

```html
<script async src="https://unpkg.com/import-map-overrides@6.1.0/dist/import-map-overrides.js"></script>
```

See [templates/index.remote.html](templates/index.remote.html) for a remote-mode HTML template.

## Import map overrides

`import-map-overrides` can replace one deployed app with a local dev bundle. This is useful when testing a single app against deployed shell/config.

## Import map audit

After staging remote bundles, run:

```bash
npm run audit:import-map
```

This checks that bare imports in `dist/mf` and `dist/packages` are present in `public/import-map.json`.

## Cache busting

Use one of these strategies:

- versioned bundle URLs
- hashed deployment folders
- immutable CDN assets plus mutable import map

## Self-hosted vendors

Production builds self-host the shared dependencies (see [Vendor dependencies](#vendor-dependencies)). To share another dependency, add it to `scripts/generate-import-map.mjs` and to the `external` lists in `build/vite.microfrontend.config.ts` and `build/vite-package.config.ts`.

## Rollback

Rollback is import-map driven:

1. Point the affected app entry back to a previous versioned bundle URL.
2. Redeploy the import map or shell config.
3. Clear CDN/browser cache if required.
