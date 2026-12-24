# Start the portal and Health BI together

This page explains how to run the portal and a local Health BI checkout together
with shared local Keycloak, how the Health BI clients are provisioned, and how to
check and stop the stack. It is for developers working on the report browser or
report scheduler.

## Requirements

Docker, Go, Python 3, and local Chrome/Chromium are required.

The sibling checkout defaults to `../dwh_visualization`. Override it with
`HEALTHBI_PROJECT_DIR=/path/to/dwh_visualization make sso-up`. Both checkouts must
contain the unified-startup changes.

## Start the stack

Run `make sso-up` from `moh-sso-dashboard` (it runs `infra/scripts/local-sso.py up`).
Plain `make dev` is `make compose-dev-up`: it builds and starts the development
Compose stack only and does not prepare or start Health BI. `make sso-up`:

1. starts the Docker SSO infrastructure (`keycloak-db`, `keycloak`, `backend-db`,
   `redis`, `mailhog`);
2. prepares Health BI's synthetic PostgreSQL database;
3. starts its host Go/Air server;
4. starts the portal backend and frontend.

Normal startup reads the imported clients and credential; it does not create or
update clients. It verifies a worker token against Health BI's protected API before
reporting success.

Existing development images are reused; missing images are built by Compose.
Use `SSO_BUILD=1 make sso-up` when Dockerfiles or image dependencies change.

Health BI's existing `make dev` remains usable on its own. `make dev-native`
retains the portal's former native backend/frontend command when infrastructure is
managed separately. The existing Kubernetes `make local-up` and `make dev-up`
targets retain their previous meanings.

## Upgrade a realm created before this change

For a persisted realm created before this change, run once:

```sh
make sso-reconcile-keycloak
make sso-up
```

The reconciliation command reads the same realm export and applies only the
Health BI clients and service-role mappings. It retains existing credentials,
redirects, user accounts, and realm data. It does not delete any other client, so a
`health-bi` browser client left in a realm reconciled while that name was in use
remains (with its sessions) until removed manually; current Health BI configuration
uses `datawarehouse-report-browser`. No database reset or full realm replacement is required.

## Check status and stop services

Use `make sso-status` to inspect services and `make sso-down` to stop them. Database
volumes and generated credentials are retained. A Health BI process started by
this helper is stopped with its process group; an already running developer-owned
Health BI server is reused and left running.

A startup failure is visible in the command output; Health BI build/runtime output
is in `.local-sso/healthbi.log` for a managed process, or the original terminal/log
for a reused process.

## Components and addresses

| Component                                  | Identity / address                                                     |
| ------------------------------------------ | ---------------------------------------------------------------------- |
| Portal report-browser module               | `/apps/dwh/dashboards`, permission `report_browser:read`               |
| Parent system and existing report roles    | Keycloak client `data-statistics`                                      |
| Health BI browser login                    | Public PKCE client `datawarehouse-report-browser`                      |
| Scheduled generation                       | Confidential client `report-scheduler-worker`                          |
| Worker grant                               | `data-statistics:report_scheduler_service`, audience `data-statistics` |
| Portal                                     | `http://localhost:3000`                                                |
| Portal API                                 | `http://localhost:9000`                                                |
| Health BI browser and signed artifact URLs | `http://localhost:8080`                                                |
| Health BI URL from the backend container   | `http://host.docker.internal:8080`                                     |
| Shared Keycloak                            | `http://localhost:8081`, realm `moh-realm`                             |

## Keycloak clients

`infra/keycloak/realm-export.json` owns the Health BI client definitions. On a fresh
Keycloak database, the existing `--import-realm` startup imports `datawarehouse-report-browser`, the
scheduler worker, its service-account role grant, and its audience/scope mappings.
Matching definitions are included in the production export and Helm dev realm.
No committed worker secret is needed: Keycloak generates it during import.

The realm export is the only canonical client configuration. Health BI's
`tools/keycloak/healthbi-local-client.json` is a standalone example, not another
startup source.

The report-browser frontend module and the Keycloak browser login client are
separate components. Reusing a confidential portal/worker client in browser code
would expose credentials. The public browser client reads the existing report
roles from `data-statistics`; the worker has no portal user permissions or launcher
entry. Both authentication clients explicitly opt out of the portal launcher;
the existing report-browser module remains the navigation entry.

### Local admin credentials

The helper uses the local Keycloak bootstrap admin settings only in memory to read
the worker credential (or apply an explicitly requested upgrade). If the existing
admin password was changed, supply `LOCAL_KEYCLOAK_ADMIN_USERNAME` and
`LOCAL_KEYCLOAK_ADMIN_PASSWORD` in the shell. The helper refuses non-loopback
Keycloak addresses and must not be used for production credential distribution.

## Generated local state

Generated state lives in ignored `.local-sso/` with private file permissions:
worker environment, Compose override, buildx metadata, managed Health BI PID, and startup log.

- The shared worker credential is only passed to the portal backend.
- Health BI's artifact signing key is generated once if missing and preserved on
  subsequent runs, so previously issued links remain valid.
- The original root environment files in either checkout are untouched. Only
  Health BI's isolated `.local-docker/.env` receives the aligned local auth
  settings; unrelated local settings are preserved.

## Embedding Health BI in the portal

Health BI permits embedding only from `http://localhost:3000` using
`PORTAL_FRAME_ANCESTORS`. Other origins remain blocked by CSP. Leaving the setting
empty preserves an unconfigured deployment's existing reverse-proxy framing
policy. Invalid explicit settings fail closed with `frame-ancestors 'none'` and
`X-Frame-Options: DENY`; the general security-header middleware also denies
framing by default. Configure the reverse proxy consistently if it sets its own
CSP or X-Frame-Options headers.

The portal iframe uses `VITE_HEALTH_BI_BASE_URL` for local development, or runtime
`window.__APP_CONFIG__.HEALTH_BI_BASE_URL` when configured. Its production default
remains `https://dashboards.health.go.ug/report-browser`. For deployed environments,
configure the actual portal origin and Health BI base URL explicitly; this local
helper does not change production credentials, Helm deployments, or warehouse data.

## Health BI as a hosted module

Health BI can also run without the iframe, as a hosted single-spa module at
`/apps/extensions/datawarehouse-report-browser` (`@moh-sso/dwh-visualization`, from the
`microfrontend/` folder of dwh_visualization). One Keycloak client does everything:
`datawarehouse-report-browser` is the portal entry (the manifest's `metadata.id`), holds the
access role `report_browser_access` and signs people in. Health BI accepts tokens only from
that client.

Import the manifest only. Don't onboard the client through **Admin → Clients**: onboarding
would turn off its full scope (Health BI reads the `data-statistics` roles from its tokens)
and replace the wildcard redirect URIs that standalone Health BI needs.

The bootstrap sets `PORTAL_ALLOWED_ORIGINS=http://localhost:3000` in Health BI's
`.local-docker/.env`, so the module can read the page and call the API from the portal. The
local realm's client allows the module's redirect URIs
(`http://localhost:3000/apps/extensions/datawarehouse-report-browser*`,
`http://localhost:3000/silent-check-sso.html`) and the portal's web origin, and declares the
client role. An existing realm picks up the URIs with `make sso-reconcile-keycloak`; the
manifest import creates the role if it is missing. Serve the module and import its manifest as
dwh_visualization's `microfrontend/README.md` describes. The production realm export
(`realm-export-prod.json`) has the same changes for `https://portals.health.go.ug`: the
redirect URIs `/apps/dwh/dashboards*`, `/apps/extensions/datawarehouse-report-browser*` and
`/silent-check-sso.html`, the web origin, the post-logout URI and the role. A realm that
already exists does not re-import the export: add them to the live client in Keycloak.

## Tests

Run `python3 infra/scripts/local-sso.test.py` for bootstrap contracts. Health BI's
`go test ./server -run TestPortalFrameHeaders` verifies framing restrictions.

To exercise a fresh import against the local Keycloak without touching the main
realm, run `TEST_KEYCLOAK_IMPORT=1 python3 infra/scripts/local-sso.test.py`. This creates
a uniquely named temporary realm from the export's Health BI definitions, checks
client-credentials authentication and audience/role claims, then removes only
that test realm.
