# Portal configuration

`portal-config.json` customises one portal deployment without rebuilding the
image: its branding, which frontend modules it offers, and which modules
contribute extensions. [`distribution.json`](../distribution.json) decides
which module versions are built in; this file decides how a deployment uses them.

## Files

The files live in [`infra/portal/`](../infra/portal/), which Compose mounts
read-only into the frontend container at `/etc/moh-sso/portal` (set
`PORTAL_CONFIG_DIR` to use another folder):

| File | Purpose |
| --- | --- |
| `portal-config.json` | This deployment's settings. Not committed; copy the example. |
| `portal-config.example.json` | A complete example. |
| `portal-config.schema.json` | JSON schema, for editor completion and checks. |
| `assets/` | Branding files, served at `/portal-assets/<file>`. |

Without `portal-config.json` the portal looks and behaves as built.

## Settings

Every key is optional.

```json
{
  "branding": {
    "name": "Partner Health Portal",
    "prefix": "MOH",
    "logo": "/portal-assets/logo.png",
    "favicon": "/portal-assets/favicon.png"
  },
  "modules": {
    "@moh-sso/issue-tracker": { "enabled": false },
    "@partner/reports": { "config": { "pageSize": 50 } }
  },
  "extensions": {
    "enabled": true,
    "modules": ["@moh-sso/report-scheduler", "@moh-sso/audit"],
    "slots": {}
  },
  "features": {
    "reports.bulk-export": true
  }
}
```

- **`branding`**: `name` and `prefix` replace "MOH Integrated Health Portal" in the
  admin header, the user header, the page title and the About page. An empty
  `prefix` hides it. `logo` replaces the admin header logo, and `favicon` the
  browser tab icon. Put the files in `assets/` and refer to them as
  `/portal-assets/<file>`.
- **`modules`**: a frontend module set to `"enabled": false` leaves the navigation,
  is not loaded, and its pages say it is not available in this portal. Modules
  that are not listed stay on. Only modules in `distribution.json` can be named.
  This does not turn off the module's backend API; use `DISABLED_MODULES` for that.
  `config` sets the module's own settings, the ones it declares with
  `defineConfigSchema` (see the [framework](../frontend/packages/framework/README.md#module-configuration)).
  Hosted modules, which are not in `distribution.json`, can be given `config`
  but not turned off here. The browser ignores a value of the wrong type or a
  key the module doesn't declare, uses the module's default, and logs why in the
  console.
- **`extensions`**: `enabled` shows extension slots and `slots` configures them;
  both override `FRONTEND_DASHBOARD_EXTENSIONS` and `FRONTEND_EXTENSION_SLOTS`.
  `modules` lists the modules whose extensions load, instead of the built-in list.
  Each must export `./extensions`.
- **`features`**: turns feature flags on (`true`) or off (`false`). A module
  ships an unfinished or optional feature behind a named flag
  (`registerFeatureFlag`, see the [framework](../frontend/packages/framework/README.md#feature-flags));
  flags not listed keep the module's default, which is usually off. Names are
  lowercase words joined by `.` or `-`. Helm: `frontend.features`.

Developer tools are a container setting, not part of this file:
`FRONTEND_DEVTOOLS=true` (Helm: `frontend.devtools: true`) lets developers load
their own build of a module in this portal
([hosted modules](hosted-modules.md#test-against-a-deployed-portal)), and try
feature flags and module settings in their own browser from the console:
`portalFeatures.list()`, `portalFeatures.set("reports.bulk-export")`,
`portalFeatures.reset(...)`, and `portalConfig.show()`,
`portalConfig.set("@partner/reports", "pageSize", 10)`, `portalConfig.reset(...)`
and `portalConfig.problems()`. Keep it off in production.

Home sample data is a container setting too: `FRONTEND_HOME_SAMPLE_DATA=true`
fills the parts of the signed-in Home that have no backend yet (data-check
tasks, access requests, due dates, the systems a notice affects) with sample
rows, and the page says so under the greeting. Use it for demos and reviews;
keep it off in production, where people would read the samples as their own work.

## Apply a change

1. Copy `portal-config.example.json` to `portal-config.json` and edit it.
2. Check it against the repository: `make portal-config-check`
   (`python3 infra/scripts/portal_config.py check [FILE]`). It confirms that every
   module is in `distribution.json`, every extension module exports
   `./extensions` and every `/portal-assets/` file exists.
3. Restart the frontend container: `sh infra/scripts/compose.sh <env> up -d frontend`.

The container applies the file when it starts. A file with the wrong shape stops
the container with a `portal-config.json: ...` error rather than half-applying.
In development (`COMPOSE_ENV=dev`) the settings apply too, but `/portal-assets/`
is served only by the production image's nginx.

The sign-in page and the user header still show the built-in logo and name.
`@moh-sso/ui` 1.21.0 adds `logoSrc` and `brandPrefix` to those headers; the shell
passes `branding` to them once a release pins that version.

Helm deployments mount their own `config.js`, so the container leaves it alone;
put the `portal` settings in that `config.js` instead.

## Related

- [Configuration reference](configuration.md): environment and runtime settings.
- [Modular distribution](modular-distribution.md) and
  [`distribution.json`](../distribution.json): which module versions a release
  includes.
- [Portal extensions runbook](operations/portal-extensions-runbook.md): slot
  configuration in detail.
- [Hosted modules](hosted-modules.md): modules added by manifest, which this file
  does not list.
