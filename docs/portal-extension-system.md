# Portal extension system

Modules contribute independently loaded UI features (**extensions**) to named places
in a host screen (**slots**). Configuration, which is data only, decides which
instances a slot shows, in what order and with what settings. Extensions mount as
single-spa parcels. The design follows the OpenMRS extension/slot pattern, but the
portal owns its contracts and permissions; it uses no OpenMRS packages.

Route-based applications keep owning their screens, and shared React controls are
still plain imports. Extensions are for features that one module places inside
another module's screen.

To write an extension, start with the [authoring guide](portal-extension-authoring.md).
To turn the pilot on or off in a deployment, see the
[operator runbook](operations/portal-extensions-runbook.md).

The plan and task list are in [PR #268](https://github.com/mohuganda/moh-sso-dashboard/pull/268)
(`docs/portal-extension-system-plan.md`). This document is the contract (EXT-01).
The registry, resolver, parcel lifecycle and `ExtensionSlot` are in their own
package, `@moh-sso/extensions` (`frontend/packages/extensions`), which needs only
React. A module outside this repository can install it from npm to declare
extensions and host slots. `@moh-sso/microfrontend` bundles it and re-exports it,
and adds the helpers that need the portal's store and theme
(`createReactExtensionParcel`, `useAppExtensionSlot`, `createExtensionAccessContext`).

## Status

| Task | | State |
| --- | --- | --- |
| EXT-01 | Contracts and pilot host | This document |
| EXT-02 | Shared registry and configuration resolver | Done |
| EXT-03 | Parcel lifecycle and runtime services | Done |
| EXT-04 | `ExtensionSlot` renderer | Done |
| EXT-05 | First dashboard extension | Done (behind `dashboardExtensions`) |
| EXT-06 | Production packaging and browser checks | Done |
| EXT-07 | Authoring guide and pilot flag | Done: [authoring guide](portal-extension-authoring.md), [operator runbook](operations/portal-extensions-runbook.md) |

Admin Overview has the pilot slot, `admin.home.widgets`, with Report Scheduler's
scheduled-reports summary as its first extension. The shell has five more slots:
`shell.header.actions` on the navigation bar (see [Navigation bar actions](#navigation-bar-actions)),
`admin.home.quick-actions` and `shell.account.links` (see
[Quick actions and account links](#quick-actions-and-account-links)), and
`settings.home.sections` (see [Settings sections](#settings-sections)), and
`shell.app-rail` in the application rail (see [Rail applications](#rail-applications)). All are off unless
the deployment sets `dashboardExtensions` (see [Pilot host](#pilot-host)).

## Example

```ts
import {
  EXTENSION_API_VERSION,
  createExtensionAccessContext,
  getExtensionRegistry,
} from "@moh-sso/microfrontend";

const registry = getExtensionRegistry();

// The host screen's module declares its slot.
registry.registerSlot({
  name: "admin.home.widgets",
  owner: "@moh-sso/shell",
  description: "Widgets on Admin Overview",
});

// A feature module registers an extension. Registration is metadata only:
// `load` is not called until a slot shows the extension to someone allowed to see it.
registry.registerExtension({
  id: "report-scheduler.scheduled-reports-summary",
  module: "@moh-sso/report-scheduler",
  apiVersion: EXTENSION_API_VERSION,
  title: "Scheduled reports",
  requirements: {
    requiredPermissions: ["report_scheduler:read"],
    requiredSystems: ["data-statistics"],
  },
  defaultSettings: { limit: 5 },
  validateSettings: (s) =>
    typeof s.limit === "number" && s.limit > 0 ? [] : ["limit must be a positive number"],
  defaultSlots: [{ slot: "admin.home.widgets", order: 10 }],
  load: () => import("./scheduled-reports-summary.parcel").then((m) => m.parcel),
});

// The host resolves what to render for this user and configuration.
const { instances, diagnostics } = registry.resolveSlot(
  "admin.home.widgets",
  createExtensionAccessContext(user, isFeatureEnabled),
  [
    {
      source: "deployment",
      slots: {
        "admin.home.widgets": {
          add: [
            {
              extension: "report-scheduler.scheduled-reports-summary",
              key: "failed",
              order: 20,
              settings: { status: "failed", limit: 3 },
            },
          ],
          order: { "report-scheduler.scheduled-reports-summary": 5 },
        },
      },
    },
  ],
);
// instances: the default instance (order 5), then "…summary:failed" (order 20),
// each with its own settings; empty if the user lacks report_scheduler:read.
```

`frontend/scripts/extension-registry.test.mjs` exercises all of this
(`npm run test:extensions`).

## Contracts

All types are exported from `@moh-sso/microfrontend`.

### Slots

`SlotDefinition` is `{ name, owner, description?, maxInstances? }`.

- `name` is dotted lowercase (`admin.home.widgets`): screen, then place.
- `owner` is the package whose screen renders the slot. Only one owner may register a
  name; the same definition registered again (a module evaluated twice) is accepted.
- `maxInstances` caps what is shown after access filtering and ordering; the rest
  are reported as `slot-full`.

### Extensions

`ExtensionDefinition` is
`{ id, module, apiVersion, title, requirements?, defaultSettings?, validateSettings?, defaultSlots?, load }`.

- `id` is dotted lowercase and starts with the module's short name
  (`report-scheduler.scheduled-reports-summary`). It is stable: configuration refers
  to it.
- Another module registering the same `id` is rejected (`duplicate-extension`). The
  same module registering again replaces its definition and drops its cached load,
  which keeps hot reload and module re-evaluation working.
- `load` returns the parcel. The registry calls it at most once at a time per
  extension, caches the result, and forgets a failed load so a retry loads again.
- `defaultSlots` are the extension's own contributions: where it appears when
  configuration says nothing.

### Instances

One extension can appear several times in a slot. Each appearance is an **instance**
with a stable id: the extension id, plus `:key` for extra instances
(`report-scheduler.scheduled-reports-summary:failed`). Each instance has its own
order and settings, and its own mounted parcel, element and React root.

### Parcels and lifecycle

`load` resolves to an `ExtensionParcel`:

| Lifecycle | Required | Behaviour |
| --- | --- | --- |
| `mount(props)` | yes | Render into `props.domElement`. |
| `unmount(props)` | yes | Remove everything `mount` created: roots, subscriptions, listeners. Must be safe to call after a mount that failed part-way. |
| `bootstrap(props)` | no | Setup before an instance's first mount. |
| `update(props)` | no | Apply new props in place. Without it, the instance is unmounted and mounted again when its props change. |

**One parcel object serves every instance of its extension at the same time**,
because `loadExtension` loads each extension once. A parcel therefore keeps its
per-instance state keyed by `props.domElement`, never in module-level variables.
`createReactExtensionParcel` and `createParcelRoots` do this for you.

A parcel that resolves without `mount` and `unmount` functions fails to load.

### Props and runtime services

Every lifecycle receives `ExtensionMountProps` plus `domElement`:

| Prop | |
| --- | --- |
| `extensionId`, `instanceId`, `slotName` | Which instance this is. |
| `settings` | The instance's resolved settings. |
| `auth` | `{ isAuthenticated, user }` of the signed-in user. |
| `apiBaseUrl` | Base URL of the portal API. |
| `eventBus` | The portal event bus (`publish`, `subscribe`). Unsubscribe in `unmount`, or in a React effect cleanup. |
| `healthContext` | The active health context and the user's contexts. |
| `navigate(to)` | Navigate the portal through the host's router. |
| `slotState` | JSON data the host shares with every instance in the slot, e.g. a selected period. |
| `onRenderError(error)` | Report an error caught while rendering. Supplied by the mounting adapter. |

A parcel renders in its own root, outside the host's React tree. It does not see the
host's React contexts or router, so it takes everything from these props. The
page's Redux store is shared (`@moh-sso/state`), so `useSelector` works inside a
React parcel.

### Writing a React extension

```tsx
import { createReactExtensionParcel, type ExtensionMountProps } from "@moh-sso/microfrontend";

function ScheduledReportsSummary({ settings, navigate }: ExtensionMountProps<{ limit: number }>) {
  // …fetch with the existing authorized API, render up to settings.limit items…
  return <button onClick={() => navigate?.("/apps/dwh/report-scheduler")}>Open</button>;
}

export const parcel = createReactExtensionParcel(ScheduledReportsSummary);
```

`createReactExtensionParcel(Component, options?)` gives each instance its own React
root and providers. `update` re-renders that root with the new props; `unmount`
removes it. Redux and the theme are provided by default. Modal, toast and
header-panel providers render their own containers, so they are off unless asked for
(`{ withToast: true }`). A render error stops at the instance and is reported through
`onRenderError`; siblings keep working.

### Mounting instances

`mountExtensionInstance({ host, extensionId, load, props, mountParcel?, onError?, onStateChange? })`
loads one instance and owns it until `handle.unmount()`. `ExtensionSlot` uses it;
it is exported for hosts with special needs.

- **Its own element.** The instance mounts into a new child element of `host` and
  removes it on unmount. Two instances, or a remount racing an earlier unmount, never
  share an element or a React root.
- **One queue.** Load, mount, update and unmount run in order, so races resolve
  safely. An instance unmounted while loading never mounts, even when the load
  arrives later. An unmount during mount waits for the mount, then unmounts. Props
  updated before the mount are used by the mount. Several quick updates become one
  update with the latest props.
- **React Strict Mode.** A host effect that mounts, unmounts and mounts again ends
  with exactly one mounted instance.
- **Failures.** A failed load, bootstrap, mount, update or render is reported once
  through `onError` with its stage. The instance is then released and its state
  is `failed`; the host shows an error and retries with a new handle. A failing
  `unmount` is reported too, and the element is removed regardless.
- **`handle.unmount()`** is safe at any point and more than once; it resolves when
  the instance is gone. Every path that removes a host (route change, logout,
  configuration removing the instance) calls it.

**Hybrid mode, or a slot in the shell:** the adapter calls the parcel's lifecycles
directly. It needs no single-spa, and nothing outlives `handle.unmount()`.

**Orchestrated mode:** single-spa passes each application an application-bound
`mountParcel`. `orchestrator.ts` already forwards it, and `createReactMicrofrontendLifecycle`
now provides it to the app's React tree, where `useMountParcel()` reads it. A slot
inside an orchestrated app passes it to the adapter, so single-spa tracks the
parcels and unmounts them with their application as well.

### Failures

`ExtensionFailure` is `{ stage, extensionId, instanceId?, error }`, where `stage` is
`load`, `bootstrap`, `mount`, `update`, `unmount` or `render`. `ExtensionSlot` shows a
failure on the failing instance only, with a retry, and its siblings keep working.

## Rendering a slot

```tsx
import { createExtensionAccessContext, ExtensionSlot } from "@moh-sso/microfrontend";

const access = useMemo(() => createExtensionAccessContext(user, isFeatureEnabled), [user, flags]);
const services = useMemo(() => ({ auth, apiBaseUrl, eventBus, healthContext, navigate }), [/* … */]);

<ExtensionSlot
  name="admin.home.widgets"
  label="Widgets"
  access={access}
  configuration={configurationLayers}
  services={services}
  fallback={null}
/>;
```

| Prop | |
| --- | --- |
| `name`, `label` | The registered slot, and the accessible name of its region. |
| `access` | Who is looking. Keep its identity stable and change it when the user, permissions or flags change: the slot re-resolves. |
| `configuration` | Configuration layers, lowest precedence first. |
| `services` | Runtime services for every instance (auth, API, event bus, health context, navigation). |
| `slotState` | JSON data shared with every instance. |
| `fallback` | Rendered instead of the slot when no instance is visible. Nothing by default, so an empty slot leaves the page as it was. |
| `renderLoading`, `renderError` | Replace the default per-instance loading text and error with retry, e.g. with Carbon components. |
| `onDiagnostics`, `debug` | Receive resolution problems; `debug` also logs them and every instance failure. |
| `className`, `itemClassName`, `unstyled` | Styling. By default the slot is a responsive grid. |
| `registry`, `mountParcel` | Default to the page's registry and the enclosing app's `mountParcel`. |

How it behaves:

- **Each instance on its own.** Every instance is a `<section>` named by the
  extension's title. It shows its own loading state (`aria-busy`), mounts, or shows
  its own error with **Try again**, which loads it again. A render error inside a
  React extension stays in that instance. One broken extension never affects its
  siblings.
- **Re-resolving.** The slot resolves again when `access`, `configuration` or the
  registry changes, including a registration that lands between the slot's first
  render and its subscription to the registry. Instances that stay are kept, and get `update` only when their
  settings, services or slot state actually change (settings are compared by
  content). Instances that leave are unmounted. Extensions become loaded only when
  they become visible.
- **Order and identity.** Instances are keyed by instance id, so reordering moves
  them without remounting; their state survives.
- **Cleanup.** Removing the slot, navigating away or signing out unmounts every
  instance, including one whose code is still loading.
- **Focus.** If the instance holding focus is removed, focus moves to the slot's
  region instead of being lost to the page.
- **Layout belongs to the host.** The default grid has columns at least
  `--moh-extension-slot-min-width` wide (20rem) with `--moh-extension-slot-gap` (1rem)
  between them, collapsing to one column on narrow screens. Extensions fill the cell
  they are given. Use `className` with `unstyled` for a different layout.
- **Diagnostics.** Each instance element carries `data-extension-slot`,
  `data-extension-id`, `data-extension-instance` and `data-extension-state`
  (`loading`, `mounted` or `failed`) for inspection. These hold ids only, never
  settings, tokens or user data.

## Access

`ExtensionRequirements` uses the same fields and meaning as `MicrofrontendRoute` and
the shell's `PermissionRoute`. Every listed condition must hold:

| Field | Meaning |
| --- | --- |
| `requiredPermissions` | all of these permissions |
| `requiredAnyPermissions` | at least one of these permissions |
| `requiredSystems` | access to every one of these systems |
| `requiredSystemRoles` | every one of these system roles |
| `featureFlags` | every one of these flags is enabled |

Permission names are the existing ones in `@moh-sso/auth` (`report_scheduler:read`);
there is no separate extension vocabulary. `createExtensionAccessContext(user,
isFeatureEnabled)` builds the check from the signed-in user with the same `@moh-sso/auth`
functions the route guards use. Without a flag checker, every flag counts as off.

`resolveSlot` filters by access **before** anything is loaded, so code for an
extension the user may not see is never fetched. Resolving is pure: hosts resolve
again when the user, permissions, flags or configuration change, and on registry
changes (`subscribe`). Access in the browser is for display only; the APIs an
extension calls still enforce their own authorization.

## Configuration

Configuration is JSON data; it never contains or evaluates code.

An `ExtensionConfigurationLayer` is `{ source, slots: { [slotName]: SlotConfiguration } }`,
and a `SlotConfiguration` has four optional operations:

| Operation | Shape | Effect |
| --- | --- | --- |
| `remove` | `[instanceId]` | Takes instances out of the slot. |
| `add` | `[{ extension, key?, order?, settings? }]` | Adds an instance. |
| `configure` | `{ instanceId: settings }` | Merges settings onto the instance's current settings, key by key. |
| `order` | `{ instanceId: number }` | Sets an instance's order. |

### Precedence

1. The extensions' own `defaultSlots`, in extension-id order.
2. Each layer, in the order passed to `resolveSlot`: later layers override earlier ones.
   In v1 the only layer is the deployment's runtime configuration (EXT-07);
   organization or administrator layers can be appended later without changing the
   resolver.
3. Within a layer: `remove`, then `add`, then `configure`, then `order`. A layer can
   therefore replace an instance (remove and add it) or restore one an earlier layer
   removed.

An instance's final settings are its extension's `defaultSettings`, overlaid by its
contribution or `add` settings and every `configure` in order.

### Ordering

Ascending `order`; instances without an order come last; ties break by instance id,
compared by code unit, so the result is the same in every browser and locale and
does not depend on which module registered first.

### Invalid configuration

Problems never break the slot or the page. They are returned as `diagnostics` with a
`code`, the `slot`, the offending id and the layer's `source`, and the bad part is
skipped:

| Code | Cause | Result |
| --- | --- | --- |
| `unknown-slot` | The slot is not registered. | Nothing is rendered. |
| `unknown-extension` | `add` names an unregistered extension. | That add is skipped. |
| `duplicate-instance` | `add` repeats an instance already in the slot. | Skipped; use `configure`. |
| `unknown-instance` | `remove`, `configure` or `order` names an instance not in the slot. | Skipped. |
| `invalid-settings` | `validateSettings` reports problems with the final settings. | The instance is hidden, not shown with bad settings. |
| `slot-full` | More instances than `maxInstances`. | The extra instances are not shown. |

Registration problems (`incompatible-api-version`, `duplicate-extension`,
`duplicate-slot`, `invalid-definition`) reject that registration and are listed by
`getDiagnostics()`. Diagnostics hold ids and messages only, never user data or
tokens, so they can be logged.

## Versioning

`EXTENSION_API_VERSION` (now `1`) is the contract version. An extension declares the
version it was built for in `apiVersion`, and the registry accepts only its own
version (`incompatible-api-version` otherwise). A breaking change to these contracts
raises the version; additions that existing extensions can ignore do not.

## One registry per page

`getExtensionRegistry()` returns the page's single registry, kept on `globalThis`
under `Symbol.for("@moh-sso/microfrontend/extension-registry")`. This matters
because `@moh-sso/microfrontend` is bundled into the shell, while modules loaded from
the import map can carry their own copy: every copy finds the same registry. If a
module built for a different API version asks for it, `getExtensionRegistry` throws
rather than starting a second registry, so that module's extensions are missing
(and the error says why) instead of silently invisible to every slot.

`createExtensionRegistry()` makes a separate registry, for tests.

## Production checks

These run in CI on every frontend change:

| Check | What it verifies |
| --- | --- |
| `audit:publishability` | Every package export resolves to a built file. An app with `src/extensions.ts` exports `./extensions` from `dist`, and only such an app does. |
| `audit:packed` | A consumer of the packed tarballs typechecks every subpath export. Each `./extensions` entry is assignable to `ExtensionDefinition[]`, and the packed `@moh-sso/microfrontend` exports the extension API. |
| `generate:import-map` | Names `@moh-sso/<app>/extensions` only when the module being staged exports it. An npm pin that predates an app's extensions gets no entry. |
| `runtime:verify` | Each extension entry in the staged import map is a staged file that loads no styles. Each staged entry is in the import map. The staged `@moh-sso/microfrontend` exports the API those entries import. |
| `tests/browser/extension-runtime.spec.mjs` | Covers the staged portal; see below. |

In the staged portal, `tests/browser/extension-runtime.spec.mjs` checks that:

- **Every published extension entry meets the contract.** Each definition registers without diagnostics, matches `EXTENSION_API_VERSION`, and loads a parcel with `mount` and `unmount`.
- **There is one runtime.** The shell's bundled copy and the import-mapped `@moh-sso/microfrontend` share the registry. One React DOM renderer is on the page. The widget's queries and the signed-in user are in the same `@moh-sso/state` store.
- **Leaving the route cleans up.** The widget's parcel unmounts and the route-based app mounts. Coming back mounts exactly one instance.
- **Failed loads stay contained.** A widget chunk that fails shows its own error and recovers on retry. A contributor whose `extensions` entry fails leaves the page as it was, with a warning.
- **The layout holds** at 390px and 1440px.
- **The local hybrid runtime** renders the widget and mounts route-based apps, as the production remote runtime does.

Multiple instances, access changes and configuration changes are covered by
`extension-slot.spec.mjs` (in isolation) and `admin-widgets.spec.mjs` (in the portal).

## Runtime modes (v1)

The shell mounts microfrontends in one of two ways (`orchestrator.ts`):

- **Hybrid** (the default, `microfrontendMountMode: "hybrid"`): the shell's React
  routes mount each app itself (`SingleSpaApp`), from local code
  (`microfrontendMode: "local"`) or remote modules (`"remote"`).
- **Orchestrated**: single-spa owns activation (`singleSpaOrchestration` on, mode
  `remote`, mount mode `orchestrated`), loading apps through the import map.

| | Hybrid | Orchestrated |
| --- | --- | --- |
| Registry | One page registry; the shell's bundled copy usually creates it. | The same registry, found through `globalThis` by every bundle. |
| Registration | A module registers when its small registration entry is imported. It holds metadata only, not the extension's UI. | Same. |
| Loading | `load` resolves a dynamic import: local code or a remote module. | `load` resolves through the import map. |
| Mounting | `mountExtensionInstance` calls the lifecycles directly; the slot unmounts every instance with its host. | A slot inside the app passes `useMountParcel()` to `mountExtensionInstance`, which mounts through single-spa. |

Resolution and access filtering are identical in both; only how `load` finds the
code and who owns the mounted parcel differ.

## Pilot host

The pilot slot is **`admin.home.widgets`** on **Admin Overview** (`/admin/home`,
`frontend/apps/shell/src/app/home/pages/home.component.tsx`).

- **Why this screen.** It is authenticated and already a dashboard of independent
  sections (at-a-glance tiles, quick actions, notifications, applications). The public
  news feed (`/apps/news`, and `/` for signed-out visitors) is deliberately not used:
  it serves anonymous visitors, and its layout and anonymous access stay as they are.
- **Route policy.** Unchanged: `ProtectedRoute` and `AdminRoute` (signed in), then
  `PermissionRoute` with `portal:access`. Each extension adds its own requirements on
  top; the pilot's scheduled-reports summary needs `report_scheduler:read` and the
  `data-statistics` system, the same as the Report Scheduler screen.
- **Placement.** One section after Quick actions and before Notifications, with the
  slot's own grid; widgets fill the cell they are given.
- **Empty state.** When the slot resolves to no instances, because of access, the
  pilot flag being off, or configuration, the section is not rendered at all and the
  page is exactly as it is today.
- **Flag.** The pilot is behind a disabled-by-default flag, `dashboardExtensions`, in
  the served `config.js`; turning it off restores the current page without a release.
  The [operator runbook](operations/portal-extensions-runbook.md) covers enabling,
  verifying, configuring and disabling it.

### The first extension: scheduled reports

`report-scheduler.scheduled-reports-summary` is a read-only card: the number of the
user's schedules and the next runs, with a link to the Report Scheduler. It reads the
existing `GET /report-scheduler/schedules` (guarded by `report_scheduler:read`), not the
overview endpoint, which needs `report_scheduler:history`.

| Setting | Default | Meaning |
| --- | --- | --- |
| `limit` | `5` | How many upcoming runs to list (1 to 20). |
| `enabledOnly` | `true` | Count and list only enabled schedules. |

Its states: a loading line while the request runs; "No active scheduled reports." when
there are none; "Scheduled reports could not be loaded." with **Try again** on an error;
and "You don't have access to scheduled reports." without a retry on a 403. A user
without the permission or system never loads its code or calls the API.

**How it is packaged.** An app that contributes extensions has `src/extensions.ts`,
exporting `extensions: ExtensionDefinition[]`. The build publishes it as a small entry,
`dist/extensions.js` (package export `./extensions`, import map
`@moh-sso/<app>/extensions`), that holds metadata only and no styles. Each `load` is a
dynamic import of the widget's own chunk, which brings the app's CSS when a slot first
shows it. The widget uses neither the app's routes nor its layout.

**How the shell loads it.** `frontend/apps/shell/src/app/extensions/extension-host.ts`
registers the slot, then imports each contributor's `extensions` entry through the
import map at run time. In the Vite dev server it uses `/@id/` instead. A contributor
that fails to load is skipped with a console warning. The shell builds against the
production-pinned `@moh-sso/microfrontend`, so it looks the extension API up instead of
importing it by name. Until a release that includes the API is pinned, production
renders no slot, even with the flag on.

**Configuring it.** `extensionSlots` in `config.js` is the deployment layer, keyed by
slot name. For example, to hide the widget:

```js
extensionSlots: { "admin.home.widgets": { remove: ["report-scheduler.scheduled-reports-summary"] } }
```

To list one run, and add a second instance that counts all schedules, placed first:

```js
extensionSlots: {
  "admin.home.widgets": {
    configure: { "report-scheduler.scheduled-reports-summary": { limit: 1 } },
    add: [{ extension: "report-scheduler.scheduled-reports-summary", key: "all", order: 0,
            settings: { enabledOnly: false } }],
  },
}
```

Docker Compose takes `FRONTEND_DASHBOARD_EXTENSIONS=true` and `FRONTEND_EXTENSION_SLOTS`
(a JSON object; an invalid one stops the container). Helm takes
`frontend.dashboardExtensions` and `frontend.extensionSlots`.

## Navigation bar actions

The second shell slot is **`shell.header.actions`**, on the primary navigation bar.

- **Where.** The header of every signed-in page: the admin layout (`/admin/*`,
  `admin-layout.component.tsx`) and the user layout (`/apps/*`, `ConnectedUserHeader`).
  It sits at the start of the global bar, before the portal's own actions: health
  context, notifications, application switcher, account and logout. The public header
  for signed-out visitors has no slot.
- **Route policy.** That of the page: both layouts need a signed-in user. Each extension
  adds its own requirements on top.
- **Size.** `maxInstances` is 4: the bar is 48px high and shares its width with the
  portal's own actions. Further instances are reported as `slot-full`.
- **Empty state.** With no instances, nothing is rendered and the bar is exactly as it
  was.
- **Loading and errors.** An instance shows nothing while it loads, so the bar's own
  actions do not move. One that fails shows a warning icon button,
  "*Title* could not be shown. Try again", which loads it again.
- **Flag.** The same `dashboardExtensions` switch as the Admin Overview widgets, with
  `extensionSlots["shell.header.actions"]` as the deployment layer.

**Writing a header action.** Render one 48px control that fills the item it is given:
an icon button with an `aria-label`, styled like the bar's own actions (Carbon's
`HeaderGlobalAction`, or a `button` with the `cds--header__action` class). Use
`navigate` to open a portal page. Keep anything bigger, such as a list or a form, out
of the bar: open a page, or a panel your extension renders itself.

```ts
registry.registerExtension({
  id: "issue-tracker.report-issue",
  module: "@moh-sso/issue-tracker",
  apiVersion: EXTENSION_API_VERSION,
  title: "Report an issue",
  requirements: { requiredPermissions: ["portal:access"] },
  defaultSlots: [{ slot: "shell.header.actions", order: 10 }],
  load: () => import("./report-issue-action.parcel").then((m) => m.parcel),
});
```

The shell's slot plumbing is shared by all its slots: `SHELL_SLOTS` in `extension-host.ts`
registers them, and `useShellExtensionSlot` supplies the host, access, services and
configuration to each host component. Slots inside applications use
`useAppExtensionSlot` instead (see [Slots in an application](#slots-in-an-application)).
`tests/browser/header-extensions.spec.mjs` covers placement in both layouts, access,
failures, configuration, the instance cap and the layout at 390px and 1440px.

## Quick actions and account links

Two slots for shortcuts that belong to a module but sit on a shell screen.

| | `admin.home.quick-actions` | `shell.account.links` |
| --- | --- | --- |
| Where | Admin Overview (`/admin/home`), in Quick actions, as a row after the portal's own cards | The "Your account" panel, opened from the header on every signed-in page, after the portal's own links and before **Sign out** |
| Route policy | That of Admin Overview (`portal:access`) | That of the page: a signed-in user |
| `maxInstances` | 6 | 6 |
| Empty state | Nothing is rendered. The section, with its heading, appears when the user has a built-in action or a contribution applies (`useSlotHasInstances`). | Nothing is rendered; the panel is as it was. |
| Loading | Nothing, so the grid does not jump | Nothing |
| Error | A warning card in the Quick actions style, "*Title* could not be shown", that retries | A tertiary button, "*Title* could not be shown. Try again" |
| Host component | `AdminQuickActionExtensions` | `AccountLinkExtensions` |

**Writing a quick action.** Render one card that fills its grid cell, with the shell's
Quick actions classes, which the shell's stylesheet provides:

```html
<button type="button" class="quick-action">
  <span class="quick-action__icon" aria-hidden="true"><!-- 20px icon --></span>
  <span class="quick-action__content">
    <span class="quick-action__label">Upload weekly data</span>
    <span class="quick-action__description">Send this week's surveillance CSV.</span>
  </span>
</button>
```

Use `navigate` to go to the task's page. A task that needs a form opens the module's own
page, or a panel the extension renders itself: an extension renders outside the shell's
React tree, so it cannot open the shell's side panels.

**Writing an account link.** Render one full-width Carbon tertiary button
(`<Button kind="tertiary" renderIcon={…}>`, or `button.cds--btn.cds--btn--tertiary`),
named for where it goes, such as "My scheduled reports". The slot's `navigate` closes the
panel before navigating, as the portal's own links do.

`tests/browser/quick-actions-account-extensions.spec.mjs` covers both slots: off by
default, placement, access, failures, the cap, navigation (the panel closes) and the
layout at 390px.

## Settings sections

**`settings.home.sections`** adds cards for module settings to the Settings overview
(`/apps/settings`), so a module's preferences live on its own page instead of in the
shell.

- **Where.** After the portal's own cards (Profile, Security, Notifications,
  Preferences), as a second block of the same two-column grid (one column on narrow
  screens). Host component: `SettingsSectionExtensions`.
- **Route policy.** That of Settings: a signed-in user with the `settings` system.
- **`maxInstances`** is 8. With no instances, nothing is rendered.
- **Loading and errors.** Nothing while a card loads. A failed card shows the
  extension's title, "This section could not be shown." and **Try again**.

**Writing a settings card.** Render one card with the overview's classes, and use
`navigate` for **Open**:

```html
<div class="cds--tile settings-card">
  <div class="settings-card__heading"><!-- 20px icon --><h3>Report delivery</h3></div>
  <p class="settings-card__text">Default formats and recipients for your scheduled reports.</p>
  <div class="settings-card__actions"><!-- ghost "Open" button calling navigate(...) --></div>
</div>
```

`tests/browser/settings-extensions.spec.mjs` covers the slot.

## Rail applications

The signed-in pages have an application rail on the left: Home, the user's
applications, an extension section, **More apps**, then Admin and Help. The rail
builds its applications from the registry systems the user may open, so most
applications need no slot:

- A portal application with pages (`navigation`) appears with a short label under its
  icon, and opens its pages in the application panel beside the rail: only that
  application's pages, as a folder tree where entries with `children` are folders. External
  systems appear too and open as their `launchMode` says. The first six in registry
  order fit; the rest are under **More apps**.
- A **hosted module imported from a manifest** (route `/apps/extensions/<id>`, such
  as the Partners Portal) appears in the extension section, up to four, as soon as
  it is active and the user has its access role. A module whose only page is the
  application itself opens without the panel, and so does one whose side
  navigation is off (`spec.sideNavigation: false` or **Show in the side
  navigation** off). That module gets no `navigation` prop and keeps its own menu.

**Health BI** (the hosted module `datawarehouse-report-browser`) is placed directly
above Data & Statistics, with the main applications, whatever the sort orders, unless
a rail placement is set for it.

**Choosing where a system goes.** Each system has a **rail placement**, set in
Admin → Systems next to "Show in the launcher" (`railPlacement` in the systems API
and in RBAC seed and export files):

| Placement    | Where the rail shows the system                                             |
| ------------ | --------------------------------------------------------------------------- |
| `auto`       | As above. This is the default.                                              |
| `main`       | With the main applications, even a hosted module or a launcher-off system   |
| `extensions` | In the extension section                                                    |
| `more`       | Only under **More apps**                                                    |
| `hidden`     | Not in the rail. The launcher, routes and access are unchanged.             |

Systems placed `main` or `extensions` take that section's places before `auto`
ones; past six (or four) they move to **More apps**. Each section lists its systems
in registry sort order. The placement is kept in the system's metadata, so Keycloak
sync and manifest re-imports leave it unchanged. It is not an access control: who
can open a system still comes from its access roles.

**`shell.app-rail`** adds entries that are not registry systems, after those hosted
modules:

- **Where.** The rail's extension section. Host component: `RailExtensionApps`.
- **Route policy.** Every signed-in user page; use `access` for who sees an entry.
- **`maxInstances`** is 4. With no instances, nothing is rendered.
- **Loading and errors.** Nothing while an entry loads or when it fails, so the rail
  does not shift.

**Writing a rail entry.** Render one link or button with the rail's classes, an icon
of 20px over a label of a word or two, and use `navigate` to open the page:

```html
<button type="button" class="app-rail__item">
  <!-- 20px icon -->
  <span class="app-rail__label">Reports</span>
</button>
```

`tests/browser/app-rail.spec.mjs` covers the rail and the slot.

## Slots in an application

An application hosts a slot with `useAppExtensionSlot` from `@moh-sso/microfrontend`:

```tsx
const slot = useAppExtensionSlot(
  { name: "users.user.actions", owner: "@moh-sso/users", maxInstances: 5 },
  { apiBaseUrl: API.base, onNavigate: closePanel },
);
// null while the deployment has extension slots off: render the screen as it was.
```

It registers the slot once per page and returns the registry, an access context for the
signed-in user, the deployment's configuration (`extensionSlots` in `config.js`) and the
services, whose `navigate` takes a portal path (`navigateToPortalUrl`), not one inside the
application's basename. Render `ExtensionSlot` with them, or use `useResolvedSlot(slot,
name)` to list the instances yourself, before any is loaded. Contributing modules are
registered by the shell, which loads every contributor's `extensions` entry on each
signed-in page once extension slots are on.

### Users: row actions

**`users.user.actions`** adds actions on a user to each row's menu in the Users list
(`/admin/users`).

- **Where.** Menu items after the app's own (Edit user, Manage roles, Enable/Disable,
  Reset password), named by the extension's title. Up to 5.
- **Shape.** An `OverflowMenu` only holds menu items, so the menu lists the resolved
  instances by title, without loading them. Choosing one opens a panel titled
  "*Title*: *username*" that renders the slot narrowed to that instance (a host
  configuration layer removes the others). The extension loads then.
- **`slotState`** is `{ user: { id, username, email, firstName, lastName, enabled } }`
  for the row the menu was opened on.
- **Route policy.** That of Users: `users:read`. Each extension adds its own
  requirements; an action the user may not see is not listed.
- **States.** The panel shows a loading line, then the action; a failure shows
  "*Title* could not be shown." with **Try again**. Navigating closes the panel.

`tests/browser/users-extension-actions.spec.mjs` covers it.

### Surveillance: disease panels

**`surveillance.disease.panels`** adds panels about a disease to its details page
(`/apps/dwh/surveillance/:disease`), such as Issue Tracker's open issues for the selected
district, or Documents' case definitions.

- **Where.** In the page's aside, after Disease alerts and Relevant documents, as tiles
  in the aside's own grid (one column on wide screens, two on medium, one on narrow).
  Up to 4.
- **`slotState`** follows the page's selection, and instances get `update` in place
  when it changes:

  ```json
  {
    "disease": { "id": "measles", "name": "Measles", "slug": "measles" },
    "epiWeek": { "id": "…", "year": 2026, "week": 2 },
    "location": { "regionId": "…", "districtId": "…", "subCountyId": null }
  }
  ```

  `epiWeek` is null until a reporting week is known; unset location levels are null.
  Implement `update` (React parcels do) so a week change does not remount the panel.
- **Route policy.** That of the page: `surveillance:read`. Each extension adds its own
  requirements.
- **States.** Nothing until the disease is known. Each panel shows a loading line,
  then its content; a failure shows its title, "This panel could not be shown." and
  **Try again**, and its siblings keep working.
- **Writing a panel.** Render an `h2` heading and the content; the host gives each
  panel the page's tile (`disease-details-page__tile`).

`tests/browser/surveillance-disease-panels.spec.mjs` covers it.

## Trust

Extensions are code from the portal's own reviewed and published `@moh-sso` modules,
loaded through the deployment's import map. Configuration can only choose among
registered extensions and pass them JSON settings; it cannot load arbitrary code.
