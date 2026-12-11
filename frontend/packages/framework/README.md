# @moh-sso/framework

One import for Integrated Health Portal modules. It re-exports the public API of
every `@moh-sso` shared package, as `@openmrs/esm-framework` does for OpenMRS:

```ts
import {
  createReactMicrofrontendLifecycle, // @moh-sso/microfrontend
  ExtensionSlot, // @moh-sso/extensions (through microfrontend)
  useAuthorization, // @moh-sso/auth
  baseApi, // @moh-sso/api
  API, // @moh-sso/config
  ErrorState, // @moh-sso/ui
} from "@moh-sso/framework";
```

| Re-exported package      | Provides                                                                                      |
| ------------------------ | --------------------------------------------------------------------------------------------- |
| `@moh-sso/api`           | `baseApi`, the shared RTK Query API and cache.                                                |
| `@moh-sso/auth`          | The signed-in user, permissions, `useAuthorization`, `PermissionGuard`, health context hooks. |
| `@moh-sso/config`        | `API` endpoint URLs, app metadata, error types.                                               |
| `@moh-sso/microfrontend` | Lifecycles, mount props, navigation, and the extension runtime from `@moh-sso/extensions`.    |
| `@moh-sso/state`         | The portal store types and shared slices.                                                     |
| `@moh-sso/types`         | Shared domain types.                                                                          |
| `@moh-sso/ui`            | Carbon-based components, the portal shell pieces and date formatting.                         |
| `@moh-sso/utils`         | General helpers.                                                                              |

`formatDateTime` and `formatRelativeTime` exist in both `@moh-sso/ui` and
`@moh-sso/utils`; the framework exports the `ui` versions, which also accept Unix
timestamps.

## How it loads

The package bundles nothing. Its `index.js` only re-exports the packages above,
which the portal's import map already provides, so a page still has one store,
one extension registry and one React tree. Mark `@moh-sso/framework` (and React,
React Router, Redux and Carbon) as external in a module's build; see the
[hosted microfrontend starter](../../../examples/hosted-microfrontend/README.md).

Install it as a dependency, at the version the target portal runs (its
`/import-map.json` and the repository's `distribution.json` list it):

```sh
npm install @moh-sso/framework
```

## Reporting errors

`reportError` logs an error and the portal shows it to the user as an error
toast, with the backend's message for portal API errors and the request id to
quote to support. It is the counterpart of OpenMRS's `esm-error-handling`.

```ts
import { createErrorHandler, reportError } from "@moh-sso/framework";

try {
  await saveReport(draft).unwrap();
} catch (error) {
  reportError(error, { source: "reports", title: "Could not save the report" });
}

refreshInBackground().catch(createErrorHandler("reports", { notify: false })); // log only
```

`describeError(error)` gives the message, backend `code` and `requestId` of any
thrown value (an RTK Query error, an `Error` or a string), and
`onReportedError(listener)` subscribes to every report on the page. Reports
travel as a `moh-sso:error` window event, so they reach the portal whatever
copy or version of the package a module bundles.

## API reference

Every export has a page in the generated API reference, built from the doc
comments in the packages' source. Build it with `npm run docs:api` in
`frontend/` and open `api-docs/index.html`; each pull request's CI run also
attaches it as the `framework-api-reference` artifact. The build fails when an
export has no page or a doc comment links to something that doesn't exist, so
write doc comments on what you export.

## Feature flags

Ship an unfinished or optional feature turned off, and let each deployment turn
it on, after OpenMRS's feature flags:

```ts
import { registerFeatureFlag, isFeatureEnabled, useFeatureFlag } from "@moh-sso/framework";

registerFeatureFlag({
  name: "reports.bulk-export", // prefix it with your module
  label: "Bulk export",
  description: "Export several reports at once.",
});

function Toolbar() {
  const bulkExport = useFeatureFlag("reports.bulk-export"); // re-renders when it changes
  return bulkExport ? <BulkExportButton /> : null;
}
```

A flag is on when, in order: this browser overrides it (only while the
deployment has developer tools on); the deployment sets it in
`portal-config.json` `features` ([portal configuration](../../../docs/portal-configuration.md));
or it was registered with `defaultEnabled: true`. Otherwise it is off.
`isFeatureEnabled(name)` reads it outside React, `getFeatureFlags()` lists every
flag with its value and where it comes from, and `setFeatureFlagOverride(name,
true | false | null)` sets this browser's override. The registry is shared by
every copy of the package on the page.

## Module configuration

Declare the settings your module reads, and each portal sets them in
`portal-config.json` without a rebuild, after OpenMRS's esm-config:

```ts
import { defineConfigSchema, Type, validators, useModuleConfig } from "@moh-sso/framework";

export const reportsConfig = defineConfigSchema("@partner/reports", {
  pageSize: { _type: Type.Number, _default: 25, _validators: [validators.range(5, 200)] },
  export: {
    formats: { _type: Type.Array, _elements: { _type: Type.String }, _default: ["csv"] },
  },
});

function ReportList() {
  const { pageSize, export: exportSettings } = useModuleConfig(reportsConfig); // typed from the schema
}
```

```json
{ "modules": { "@partner/reports": { "config": { "pageSize": 50 } } } }
```

Types: `String`, `Number`, `Boolean`, `Array` (with `_elements`) and `Object`;
group fields by nesting them. Validators: `range`, `oneOf`, `isUrl`, `matches`,
or any `(value) => message | undefined`. A value is taken from this browser's
override (developer tools only), then the deployment, then `_default`. A value
of the wrong type or that fails a validator is skipped, as is an undeclared key,
and the console says why; `getConfigProblems()` lists them. Outside React,
`reportsConfig.get()` reads the values, and `getConfigEntries()` lists every
module's settings with their sources. Call `defineConfigSchema` when the module
loads (in `bootstrap` or at the top of the entry), before anything reads it.

## Build settings: `@moh-sso/framework/vite`

The Vite settings a hosted module needs, kept in step with the portal's import
map: one ES module with relative URLs, the portal's libraries left out of the
bundle, CORS on the preview server.

```ts
// vite.config.ts
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";
import { hostedModuleConfig } from "@moh-sso/framework/vite";

export default defineConfig(({ mode }) =>
  hostedModuleConfig({ mode, entry: "src/single-spa.tsx", plugins: [react()] }),
);
```

Options: `entry`, `fileName` (default `single-spa.js`, the manifest's
`entryUrl`), `plugins`, `external` for more imports to leave out, and `cssGuard`.
`portalSharedLibraries` and `isPortalProvided(id)` are exported for other bundlers.

### CSS guard

`hostedModuleConfig` fails the build when a stylesheet would restyle the whole
portal, after OpenMRS's `carbon-css-guard`. A module's CSS stays on the page
after the user leaves it, so these rules change every page:

- selectors that start with an element, `*`, `:root`, `html` or `body`;
- selectors that start with a Carbon class (`.cds--btn`), usually from bundling
  Carbon's own stylesheet;
- `@font-face` rules for IBM Plex, which the portal already loads.

Start each rule with the module's own class (`.reports-app .cds--btn` passes).
Carbon Charts' classes (`.cds--cc--*`) pass. Options: `cssGuard: { scope:
".reports-app" }` requires every rule to start with that selector;
`cssGuard: { allow: [".lib-reset td"] }` accepts third-party selectors you have
checked; `cssGuard: false` turns the guard off. `portalCssGuard(options)` is the
plugin on its own, and `cssGuardProblems(css, options)` the check.

## Testing: `@moh-sso/framework/testing`

A harness for testing a module outside the portal, in any test runner. It uses
no runner-specific mocking.

```ts
import {
  createTestStore,
  mockApi,
  portalApiRoutes,
  TestProviders,
  testUser,
} from "@moh-sso/framework/testing";

const user = testUser({ permissions: ["reports:read"] });
const api = mockApi({ ...portalApiRoutes(user), "GET /reports": [{ id: "r1" }] });
const store = createTestStore({ user });

render(
  <TestProviders store={store} route="/apps/reports">
    <ReportsPage />
  </TestProviders>,
);
// ...assertions; api.calls lists every request.
api.restore();
```

| Export                                                 | Use                                                                                                                                                                                                                                                          |
| ------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `testUser(overrides)`, `testHealthContext(overrides)`  | A signed-in user (no permissions unless given) and a health context (Uganda, national).                                                                                                                                                                      |
| `createTestStore({ user, reducers })`                  | The portal's store with auth and the API cache, signed in as `user` (`null` for signed out). Add a module's own slices with `reducers`.                                                                                                                      |
| `mockApi(routes)`                                      | Replaces `fetch`. Keys are `"METHOD /path"` relative to `/api/v1`; values are wrapped in the portal's `{ success, data }` envelope, functions receive the request, a `Response` is returned as is, unmatched requests get 404. Returns `{ calls, restore }`. |
| `portalApiRoutes(user)`                                | The calls every signed-in page makes (the user's health contexts), to spread into `mockApi`.                                                                                                                                                                 |
| `TestProviders`                                        | Store, router (`route` sets the URL) and health context, as the shell provides them.                                                                                                                                                                         |
| `createMicrofrontendProps({ user, config, basename })` | The props the shell passes to a hosted module's lifecycle, with `config` entries also as top-level props.                                                                                                                                                    |
| `createTestEventBus()`                                 | An event bus that records `published` events.                                                                                                                                                                                                                |
