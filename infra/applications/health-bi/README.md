# Health BI

Health BI (`@moh-sso/dwh-visualization` on npm, source in
[mohuganda/dwh_visualization](https://github.com/mohuganda/dwh_visualization) `microfrontend/`)
runs inside the portal as a [hosted module](../../../docs/hosted-modules.md) at
`/apps/extensions/datawarehouse-report-browser`. The portal needs no code, build or release
for it: an administrator imports the manifest and the shell loads the module from jsDelivr.
The rail puts Health BI directly above Data & Statistics.

These files are copies of the ones in the Health BI repository, at module version **1.0.0**.
That repository stays the source: when it releases a new version, copy them here again.

| File | Use |
| --- | --- |
| [`production.yaml`](production.yaml) | The manifest for `portals.health.go.ug`: **Admin → Systems → Import manifest**. It creates the access role `report_browser_access`. |
| [`onboarding-draft.production.json`](onboarding-draft.production.json) | Sets the `datawarehouse-report-browser` Keycloak client's portal redirect URIs, web origins and logout URIs: **Admin → Clients → Onboard application → Import a draft**. |

## Before it works in production

1. **Portal CORS on the Health BI server.** When it mounts, the module fetches Health BI's page from
   `https://dashboards.health.go.ug/report-browser/`. The server must run a build with
   `PortalCORSMiddleware` (mohuganda/dwh_visualization#1245) and set
   `PORTAL_ALLOWED_ORIGINS=https://portals.health.go.ug`. Without that, the page shows
   *Unable to load @moh-extensions/datawarehouse-report-browser. Failed to fetch*. Check with:

   ```sh
   curl -sI -H "Origin: https://portals.health.go.ug" \
     https://dashboards.health.go.ug/report-browser/index.html | grep -i access-control-allow-origin
   ```

2. **Keycloak.** Import the onboarding draft first. Onboarding turns off the client's full scope, so
   assign the data-statistics roles Health BI reads under Clients → datawarehouse-report-browser →
   Client scopes → datawarehouse-report-browser-dedicated → Scope.
3. **Manifest.** Import `production.yaml`, take the system to active and enable it. A manifest that
   is already imported keeps its sort order; re-import to move it to a new version.
