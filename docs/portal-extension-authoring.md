# Writing portal extensions

This guide shows how to add a widget to a portal screen without changing that screen. An
extension is a small, independently loaded piece of UI that a module contributes to a
named place in a host screen, called a slot. The contract and the reasoning behind it are
in [portal-extension-system.md](portal-extension-system.md). For enabling and disabling
extensions in a deployment, see the
[operator runbook](operations/portal-extensions-runbook.md).

The extension API ships in two packages. `@moh-sso/extensions` holds the registry,
`ExtensionSlot`, the types and the parcel helpers, and depends only on React. A
module that only contributes or hosts extensions can depend on it alone.
`@moh-sso/microfrontend` re-exports all of it alongside the application lifecycle
helpers, so the `@moh-sso/microfrontend` imports in this guide work unchanged.
Both share one registry on the page.

The working reference is Report Scheduler's scheduled-reports summary:

| File | What it holds |
| --- | --- |
| `frontend/apps/report-scheduler/src/extensions.ts` | The definition: id, access, settings, default slot, loader. |
| `frontend/apps/report-scheduler/src/extensions/scheduled-reports-summary.tsx` | The widget and its parcel. |
| `frontend/apps/shell/src/app/extensions/extension-host.ts` | The shell's slot and its list of contributing modules. |
| `frontend/tests/browser/admin-widgets.spec.mjs` | Its browser tests. |

## Add an extension

The steps below add a second widget to the Admin Overview slot, `admin.home.widgets`: open
issues by programme, from the Issue Tracker. Replace the names with your own.

An action on the primary navigation bar follows the same steps, with
`slot: "shell.header.actions"` and a compact control instead of a card (see
[Navigation bar actions](portal-extension-system.md#navigation-bar-actions)).

### 1. Write the widget

A widget is an ordinary React component. It receives its settings and the host's services
as props (see [props](#props)). Put it in `src/extensions/` in your app:

```tsx
// frontend/apps/issue-tracker/src/extensions/open-issues.tsx
import { Button, InlineLoading, InlineNotification } from "@carbon/react";
import { createReactExtensionParcel, type ExtensionMountProps } from "@moh-sso/microfrontend";

import { useGetIssuesSummaryByProgramQuery } from "../api/issues.api";
import "./open-issues.scss";

export type OpenIssuesSettings = { limit: number };

const ISSUES_PATH = "/apps/dwh/issue-tracker";

export function OpenIssues({ settings, navigate }: ExtensionMountProps<OpenIssuesSettings>) {
  const { data, error, isLoading, refetch } = useGetIssuesSummaryByProgramQuery();
  const open = () => (navigate ? navigate(ISSUES_PATH) : window.location.assign(ISSUES_PATH));

  let body;
  if (isLoading) {
    body = <InlineLoading description="Loading open issues…" />;
  } else if (error) {
    body = (
      <>
        <InlineNotification kind="error" lowContrast hideCloseButton title="Open issues could not be loaded." />
        <Button kind="tertiary" size="sm" onClick={() => void refetch()}>
          Try again
        </Button>
      </>
    );
  } else {
    const programmes = (data ?? [])
      .filter((row) => row.open_count > 0)
      .sort((a, b) => b.open_count - a.open_count)
      .slice(0, settings.limit);
    body =
      programmes.length === 0 ? (
        <p>No open issues.</p>
      ) : (
        <ul aria-label="Open issues by programme">
          {programmes.map((row) => (
            <li key={row.program}>
              {row.program}: {row.open_count}
            </li>
          ))}
        </ul>
      );
  }

  return (
    <div className="moh-open-issues">
      <h3>Open issues</h3>
      {body}
      <Button kind="ghost" size="sm" onClick={open}>
        Open Issue Tracker
      </Button>
    </div>
  );
}

export const parcel = createReactExtensionParcel(OpenIssues);
```

```scss
// frontend/apps/issue-tracker/src/extensions/open-issues.scss
.moh-open-issues {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
  padding: 1rem;
  background: var(--cds-layer-01);
  min-width: 0;

  h3,
  ul,
  p {
    margin: 0;
  }

  ul {
    padding-left: 1rem;
  }
}
```

- **Data.** Use your app's existing RTK Query endpoints. The parcel's Redux provider is
  the portal's shared `@moh-sso/state` store, so requests share the signed-in session and
  the cache.
- **Navigation.** Call `navigate(path)` for portal links. The parcel renders outside the
  host's router, so `react-router` links and hooks don't work in it.
- **States.** Every widget handles loading, empty and error, and offers a retry on errors.
  If the API refuses the user (403), say so instead of offering a retry. The slot also
  shows its own loading line while your code downloads, and its own error with Try again
  if the code fails to load or the component throws while rendering.
- **Styles.** Prefix your classes, such as `.moh-open-issues`, and size the widget to the
  cell the slot gives it (see [CSS ownership](#css-ownership)).

### 2. Define it

`src/extensions.ts` holds metadata and a loader, and nothing else. The portal loads this
file to learn about your extensions without loading your app, so don't import the widget
here except through `load`.

```ts
// frontend/apps/issue-tracker/src/extensions.ts
import { EXTENSION_API_VERSION, type ExtensionDefinition } from "@moh-sso/microfrontend";

export const extensions: ExtensionDefinition[] = [
  {
    id: "issue-tracker.open-issues",
    module: "@moh-sso/issue-tracker",
    apiVersion: EXTENSION_API_VERSION,
    title: "Open issues",
    // The same access as the Issue Tracker route and its API.
    requirements: {
      requiredPermissions: ["issue_tracker:read"],
      requiredSystems: ["data-statistics"],
    },
    defaultSettings: { limit: 5 },
    validateSettings: ({ limit }) =>
      typeof limit === "number" && Number.isInteger(limit) && limit >= 1 && limit <= 20
        ? []
        : ["limit must be a whole number from 1 to 20"],
    defaultSlots: [{ slot: "admin.home.widgets", order: 20 }],
    load: () => import("./extensions/open-issues").then((module) => module.parcel),
  },
];
```

- **`id`** is permanent. Configuration refers to it, so renaming it breaks deployments
  that configure the old id. Use `<app>.<name>`.
- **`requirements`** decide who sees the widget. Copy them from the route and the backend
  guard of the API the widget calls; see [permissions](#permissions).
- **`defaultSettings`** must pass `validateSettings`. An instance whose merged settings
  fail validation is hidden and reported as `invalid-settings`.
- **`order`** places the widget among the slot's defaults: lower comes first. The
  scheduled-reports summary uses 10.

### 3. Publish the entry

Add the `./extensions` export to your app's `package.json`:

```json
"./extensions": {
  "types": "./dist/extensions.d.ts",
  "import": "./dist/extensions.js"
}
```

The build does the rest. When `src/extensions.ts` exists, it builds `dist/extensions.js`
and its declarations, keeps your app's styles out of that file, and adds them to the
widget chunk instead. `npm run generate:import-map` then adds
`@moh-sso/issue-tracker/extensions` to the import map. `npm run audit:publishability`
fails if the file and the export don't match.

### 4. Register the module with the shell

Add the entry to `EXTENSION_MODULES` in
`frontend/apps/shell/src/app/extensions/extension-host.ts`:

```ts
const EXTENSION_MODULES = [
  "@moh-sso/report-scheduler/extensions",
  "@moh-sso/issue-tracker/extensions",
];
```

The shell imports each entry through the import map when a page with a slot first opens.
A module that fails to load is skipped with a console warning, and the other
contributors still load.

### 5. Try it

With the dev server (`npm run dev` in `frontend/`), add the flag to `public/config.js`:

```js
window.__APP_CONFIG__ = { ...existing settings, dashboardExtensions: true };
```

Sign in as an administrator who has `issue_tracker:read`, then open `/admin/home`. Check:

- the widget appears after the scheduled-reports summary
- it shows its loading, empty and error states (use the browser's network throttling and
  blocking)
- a user without the permission doesn't see it, and their browser never downloads it
- it fits at 390px and on a wide screen

To try configuration, add `extensionSlots` to `config.js` (see [configure](#configure)).

### 6. Test and release

- **Browser tests.** Copy the pattern in `frontend/tests/browser/admin-widgets.spec.mjs`:
  mock the API, turn the flag on through `config.js`, and test the allowed, denied,
  loading, empty and error states. `extension-runtime.spec.mjs` checks every published
  extension entry against the contract automatically, yours included.
- **Changeset.** Add a minor changeset for your app.
- **Production.** A deployment shows the widget only once its pinned version of your app
  includes the entry, and its pinned `@moh-sso/microfrontend` includes the extension API.
  Before that, the import map has no entry for it and the slot simply doesn't show it.

## Add a slot

A host screen owns its slots. To add one in the shell:

1. **Name it** `<area>.<screen>.<place>`, such as `admin.home.widgets`. Add it to
   `SHELL_SLOTS` in `extension-host.ts`, with `owner: "@moh-sso/shell"`, a description
   and, where space is tight, `maxInstances`.
2. **Render it** where the widgets belong, as `AdminHomeWidgets` and
   `HeaderExtensionActions` do: `useShellExtensionSlot()` gives the slot component, an
   access context built from the signed-in user, the services and the deployment's
   configuration layer, or null while the slot is off. Render nothing when the slot has
   no instances, so the screen looks as it did without extensions.
3. **Gate it.** A new slot starts behind a disabled-by-default flag in `config.js`, as
   `dashboardExtensions` does.
4. **Document it** in [portal-extension-system.md](portal-extension-system.md):
   - name, owner and placement
   - the route policy it sits behind
   - its empty state
   - any `maxInstances`

A module that isn't the shell can host a slot as well: render `ExtensionSlot` from
`@moh-sso/microfrontend` and register the slot with `getExtensionRegistry()`. Inside a
microfrontend in orchestrated mode, the slot mounts instances through the application's
single-spa `mountParcel`.

## Reference

### Props

Every instance receives `ExtensionMountProps`:

| Prop | Meaning |
| --- | --- |
| `extensionId`, `instanceId`, `slotName` | Which instance is rendering. `instanceId` is `extensionId`, or `extensionId:key` for added instances. |
| `settings` | The instance's settings: `defaultSettings`, then the contribution's or `add`'s settings, then every `configure`, merged key by key. Validated before the widget mounts. |
| `navigate(path)` | Moves the portal through the host's router. |
| `apiBaseUrl` | The API base, for code that doesn't use `@moh-sso/api`. |
| `slotState` | JSON the host shares with every instance in the slot. Admin Overview shares none. |
| `auth`, `eventBus`, `healthContext` | Optional services. Admin Overview doesn't provide them; read the session from the shared store instead. |

When settings change, the instance updates in place; it isn't remounted. Settings are JSON
values only.

### Permissions

- A widget's `requirements` use the same rules as route guards:
  - `requiredPermissions`: all of them
  - `requiredAnyPermissions`: at least one
  - `requiredSystems`
  - `requiredSystemRoles`
  - `featureFlags`
- Make them at least as strict as the backend guard on every endpoint the widget calls.
  For example, the scheduled-reports summary reads `GET /report-scheduler/schedules`
  (`report_scheduler:read`), not the overview endpoint, which needs
  `report_scheduler:history`.
- These checks only decide what renders. The backend still authorizes every request, so
  handle a 403.
- The host checks access before it loads any of the widget's code, so a user without
  access never downloads it.
- Configuration can add or remove instances, but it can't loosen `requirements`.

### Version compatibility

- `apiVersion` must equal the portal's `EXTENSION_API_VERSION`, which is currently `1`.
  Use the imported constant rather than writing the number.
- A definition with another version is rejected (`incompatible-api-version`), and the
  slot leaves it out.
- Additions to the contract keep the version; a breaking change raises it. After a
  version change, contributors rebuild against the new `@moh-sso/microfrontend` and are
  released together with the shell.
- Settings are part of your public contract with operators. To change their meaning,
  add a new setting, or a new extension id.

### CSS ownership

- **The host owns the layout.** `ExtensionSlot` lays instances out in a responsive grid:
  cells are at least `--moh-extension-slot-min-width` wide (20rem by default), with
  `--moh-extension-slot-gap` between them. A host can tune these or pass `unstyled` and
  its own `className`.
- **The widget owns its content.** Fill the cell's width, and don't set fixed widths,
  fixed positioning or page-level styles. Prefix every class with your widget's name.
- **Styles load with the widget.** Your app's stylesheet is added to the widget's chunk,
  so it loads the first time a slot shows the widget, never with `extensions.js`.
  Because that stylesheet is your whole app's, keep your app's selectors scoped as
  well.

### Lifecycle cleanup

- The slot mounts each instance into its own element, and unmounts it when the instance
  leaves the slot (configuration or access changes), when the slot unmounts, or when the
  user leaves the page.
- `createReactExtensionParcel` unmounts the React root for you. Clean up anything else
  your component starts (timers, subscriptions, listeners) in effect cleanups, as in any
  React component.
- One parcel object serves every instance. If you write a parcel by hand rather than with
  `createReactExtensionParcel`:
  - keep per-instance state keyed by `domElement`
  - make `unmount` remove everything `mount` added
  - make `unmount` safe to call twice

### Error handling

| What fails | What the user sees |
| --- | --- |
| The widget's code doesn't load | That instance shows "\<title\> could not be shown." with Try again. The others keep working. |
| The component throws while rendering | The same, caught by the parcel's error boundary. |
| An API call fails | Whatever your widget renders. Show an error with a retry, or the no-access message for a 403. |
| A module's `extensions.js` doesn't load | Its extensions are missing, and the console shows a warning. The page and the other contributors are unaffected. |
| A definition or configuration is invalid | The affected instance is left out. Hosts can receive the diagnostics through `onDiagnostics`, or log them with `debug`. |

### Trusted-module loading policy

- Extensions are code from the portal's own `@moh-sso` modules: reviewed, released
  through the release workflow, and pinned in `frontend/module-sources.json`.
- The shell loads only the entries listed in `EXTENSION_MODULES`, resolved through the
  deployment's import map. Nothing loads code from configuration, user input or another
  origin.
- Configuration is JSON that chooses among registered extensions and passes settings. It
  is never evaluated.
- An extension runs with the signed-in user's session, like any module. Review it like
  route code: what it calls, what it shows, and who can see it.

## Configure

A deployment configures slots with `extensionSlots` in `config.js`, keyed by slot name.
Each slot takes up to four operations, applied in the order `remove`, `add`, `configure`,
`order`:

```js
extensionSlots: {
  "admin.home.widgets": {
    remove: ["issue-tracker.open-issues"],
    add: [{ extension: "report-scheduler.scheduled-reports-summary", key: "all", order: 0, settings: { enabledOnly: false } }],
    configure: { "report-scheduler.scheduled-reports-summary": { limit: 3 } },
    order: { "report-scheduler.scheduled-reports-summary": 30 },
  },
}
```

Operators set the same value through Helm or Docker Compose; see the
[runbook](operations/portal-extensions-runbook.md).

## Checklist

- [ ] The widget handles loading, empty, error (with retry) and 403.
- [ ] `requirements` match the route and the backend guards.
- [ ] `src/extensions.ts` holds metadata only, and `load` imports the widget.
- [ ] `package.json` exports `./extensions`, and `audit:publishability` passes.
- [ ] The module is listed in `EXTENSION_MODULES`.
- [ ] Classes are prefixed, and the widget fits at 390px and on a wide screen.
- [ ] Browser tests cover the allowed, denied, loading, empty and error states.
- [ ] A changeset is added.
