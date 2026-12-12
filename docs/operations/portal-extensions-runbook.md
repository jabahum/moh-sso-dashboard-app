# Portal extensions: operator runbook

This runbook covers enabling, configuring and disabling the extension slots (the
widgets on the Admin Overview, `/admin/home`, and the actions on the primary navigation
bar) without editing application source or rebuilding. For how
the system works, see [portal-extension-system.md](../portal-extension-system.md); for
writing extensions, see [portal-extension-authoring.md](../portal-extension-authoring.md).

## What it controls

The pilot slot, `admin.home.widgets`, sits on the Admin Overview after Quick actions. Its
first widget is Report Scheduler's scheduled-reports summary. Each widget appears only to
users who meet its requirements; for the summary, that is `report_scheduler:read` and the
`data-statistics` system.

The other slots, and what the portal's own modules put in them. A slot with no
contribution yet changes nothing until one arrives:

| Slot | Where | Shows at most | Contributed by default |
| --- | --- | --- | --- |
| `shell.header.actions` | The primary navigation bar of every signed-in page, before the portal's own actions | 4 | `issue-tracker.assigned-to-me`: "Issues assigned to me", with a count of open issues (`issue_tracker:read`, `data-statistics`) |
| `admin.home.quick-actions` | Admin Overview, in Quick actions, after the portal's own cards | 6 | `report-scheduler.schedule-report`: "Schedule a report" (`report_scheduler:create`, `data-statistics`) |
| `shell.account.links` | The "Your account" panel, after the portal's own links | 6 | `report-scheduler.my-scheduled-reports`: "My scheduled reports" (`report_scheduler:read`, `data-statistics`) |
| `settings.home.sections` | The Settings overview, after the portal's own sections | 8 | — |
| `shell.app-rail` | The application rail's extension section, after hosted modules from the registry | 4 | — |
| `users.user.actions` | The Users list's row menu, after the app's own actions | 5 | `audit.user-activity`: "Recent activity" (`audit:read`) |
| `surveillance.disease.panels` | A disease's surveillance page, in its aside, after the page's own resources | 4 | — |

To hide one of these, add its id to the slot's `remove` list in `extensionSlots` (below).

Two runtime settings in the served `config.js` control it:

| Setting | Default | Effect |
| --- | --- | --- |
| `dashboardExtensions` | `false` | `true` shows the slots. `false` leaves the Admin Overview and the navigation bar exactly as they were before extensions. |
| `extensionSlots` | `{}` | Per-slot configuration: hide, add, configure and reorder widgets. Ignored while `dashboardExtensions` is `false`. |

`config.js` is served with `Cache-Control: no-store`, so a change takes effect when users
reload the page. Neither setting needs a new image or release.

## Before enabling in a deployment

The deployment's pinned modules must include the extension code: a frontend release that
contains EXT-01 to EXT-05, with its pins in `frontend/module-sources.json`. Check the
running site's import map:

```bash
curl -s https://<portal-host>/import-map.json | grep report-scheduler/extensions
```

If there's no match, the pinned modules predate extensions. Turning the flag on is then
harmless but shows nothing; wait for a release that includes them.

Enable it in a non-production environment first, and verify it as described in
[Verify](#verify), before you turn it on in production. The shipped defaults stay off.

## Enable

Set the flag in whichever way the environment is deployed.

**Helm**: in the values file:

```yaml
frontend:
  dashboardExtensions: true
```

Apply it with your usual `helm upgrade`. The value reaches the browser through the
`<release>-frontend-config` ConfigMap, which is mounted as `config.js`.

**Docker Compose**: in the environment file:

```bash
FRONTEND_DASHBOARD_EXTENSIONS=true
```

Then recreate the frontend container (`docker compose up -d frontend`). Its entrypoint
writes `config.js` at startup.

**Static hosting**: edit the served `config.js`:

```js
window.__APP_CONFIG__ = { /* existing settings */ dashboardExtensions: true };
```

## Verify

1. Sign in as an administrator who has `report_scheduler:read` and access to Data &
   Statistics. Open `/admin/home` and reload.
2. A "Scheduled reports" card appears after Quick actions. It shows the number of active
   schedules and the next runs, or "No active scheduled reports."
3. **Open Report Scheduler** opens `/apps/dwh/report-scheduler`, and the Report
   Scheduler works as before.
4. Sign in as an administrator without `report_scheduler:read`. The Admin Overview shows
   no card and is otherwise unchanged.
5. The browser console shows no `[extensions]` warnings.

To confirm the running configuration:

```bash
curl -s https://<portal-host>/config.js
```

## Configure

`extensionSlots` is a JSON object keyed by slot name. Widget ids:

| Id | Widget |
| --- | --- |
| `report-scheduler.scheduled-reports-summary` | Scheduled reports. Settings: `limit` (1 to 20, default 5), `enabledOnly` (default `true`). |

Examples:

```js
// Hide the scheduled-reports card but keep the slot on for other widgets.
{ "admin.home.widgets": { "remove": ["report-scheduler.scheduled-reports-summary"] } }

// List three upcoming runs instead of five.
{ "admin.home.widgets": { "configure": { "report-scheduler.scheduled-reports-summary": { "limit": 3 } } } }

// Add a second card that counts all schedules, placed first.
{ "admin.home.widgets": { "add": [{ "extension": "report-scheduler.scheduled-reports-summary",
  "key": "all", "order": 0, "settings": { "enabledOnly": false } }] } }
```

Set the value as follows:

- **Helm**: `frontend.extensionSlots`, as YAML.
- **Docker Compose**: `FRONTEND_EXTENSION_SLOTS`, as one line of JSON. Invalid JSON stops
  the frontend container at startup, so check it with `jq . <<<"$FRONTEND_EXTENSION_SLOTS"`
  first.
- **Static hosting**: `extensionSlots` in `config.js`.

A configuration entry that names an unknown widget, or settings that fail validation, is
skipped: the affected card is hidden and the rest of the page is unaffected.

## Disable

Set `dashboardExtensions` back to `false`, in the same place you enabled it:

- **Helm**: `frontend.dashboardExtensions: false`, then `helm upgrade`.
- **Docker Compose**: `FRONTEND_DASHBOARD_EXTENSIONS=false`, then
  `docker compose up -d frontend`.
- **Static hosting**: `dashboardExtensions: false` in `config.js`.

After users reload, the Admin Overview is exactly as it was before extensions. No widget
code is downloaded, and no widget API calls are made. You don't need to clear
`extensionSlots`. To hide a single widget instead, remove it through `extensionSlots`.

## Troubleshooting

| Symptom | Check |
| --- | --- |
| No card, for anyone | `config.js` has `dashboardExtensions: true`; the import map has `@moh-sso/report-scheduler/extensions`; the console shows no `[extensions] … could not be loaded` warning. |
| No card for one user | The user has `report_scheduler:read` and access to the `data-statistics` system. |
| The card says "Scheduled reports could not be loaded." | The schedules API: backend logs for `GET /api/v1/report-scheduler/schedules`. Try again retries it. |
| The card says "You don't have access to scheduled reports." | The backend refused the user (403). Their role in Keycloak and the portal disagree; see [RBAC usage](../rbac-usage.md). |
| The card says "Scheduled reports could not be shown." | The widget's code failed to download, or it failed while rendering. Check the network tab and the console. Try again reloads it. |
| The frontend container exits at startup | `FRONTEND_EXTENSION_SLOTS` isn't valid JSON. |
