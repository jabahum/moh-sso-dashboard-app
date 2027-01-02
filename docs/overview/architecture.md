---
title: Portal architecture
description: How the Integrated Health Portal is built, how identity and access work, how other systems connect, and how it is deployed.
---

# MoH Integrated Health Portal — Architecture

The Integrated Health Portal is the Ministry of Health's single front door: one Keycloak identity signs a person into the portal and every connected system, and one access model decides what they see. Production runs at [portals.health.go.ug](https://portals.health.go.ug) on release backend 1.39.0 and frontend 1.39.0, with apps at 1.39.0 and shared packages at 1.40.0 (deployed 2027-01-02).

This page describes the system as built on `main` at that release: components, identity and access, how other systems connect, data, deployment and security. It is for engineers, system owners and reviewers. User procedures are in the [User SOP](./user-sop.md); the [portal presentation](./presentation.md) is the short version for system owners.

| Fact | Value |
| --- | --- |
| Repository | `mohuganda/moh-sso-dashboard` (monorepo: `backend/`, `frontend/`, `infra/`, `docs/`) |
| Portal domain | portals.health.go.ug (frontend and `/api`) |
| Identity | Keycloak at auth.health.go.ug, realm `MoH` |
| Backend | Go 1.25, Gin, PostgreSQL 15, Redis 7 |
| Frontend | React 19, Carbon, single-spa 6, Vite 7 |
| Connected systems | CLIMS, POES, Digital Timesheets, Partners Portal, Health BI |

## System overview

Every request enters through the host web server, which sends pages to the frontend and `/api` to the Go backend; Keycloak sits beside both and is the only place a password is checked.

```mermaid
flowchart LR
  B["Browsers of health workers and staff"] --> H["Host web server<br/>TLS, routes / and /api"]
  H -->|"/"| F["Portal frontend<br/>React shell, Carbon<br/>single-spa modules from npm<br/>nginx container"]
  H -->|"/api"| A["Go API<br/>sessions, RBAC, health context<br/>documents, jobs, notifications<br/>Platform API, identity sync"]
  B -. "signs in once" .-> K["Keycloak<br/>auth.health.go.ug<br/>realm MoH<br/>one account per person"]
  A --> K
  A --> D["Data<br/>PostgreSQL 15: portal data<br/>Redis 7: sessions, limits<br/>file storage: uploads"]
  A --> X["External databases<br/>data warehouse, DQA,<br/>Observatory, upload DB"]
  A -- "identity sync" --> C["Connected systems<br/>CLIMS, Partners (inside)<br/>POES, Timesheets (new tab)"]
  C -. "same sign-in" .-> K
```

The backend keeps its own data in PostgreSQL and Redis, reads the Ministry's other databases, and talks to Keycloak and the connected systems on the user's behalf. If the data warehouse refuses or cannot be reached, the portal still starts (since 1.38.1): only the warehouse-backed pages fail, `/health` shows the warehouse as unavailable, and it reconnects by itself.

## Components

The portal is two deployables, a static frontend and a Go API, plus PostgreSQL and Redis; Keycloak runs separately.

### Frontend

The shell (`frontend/apps/shell`, not published) is a React 19 app with Carbon, React Router 7 and Redux Toolkit. In production it runs single-spa orchestration (`FRONTEND_SINGLE_SPA_ORCHESTRATION=true`, `MICROFRONTEND_MODE=remote`) and mounts each module as a separate application.

| Module | Package | Purpose |
| --- | --- | --- |
| announcements | `@moh-sso/announcements` | Notices, scheduled announcements, attachments |
| audit | `@moh-sso/audit` | Platform activity and security events |
| clients | `@moh-sso/clients` | Keycloak client management and onboarding |
| data-validation | `@moh-sso/data-validation` | Data quality (DQA) rules and runs |
| data-visualizer | `@moh-sso/data-visualizer` | Data warehouse charting |
| documents | `@moh-sso/documents` | Document upload and processing |
| email | `@moh-sso/email` | Email outbox |
| issue-tracker | `@moh-sso/issue-tracker` | Data quality issues |
| rbac | `@moh-sso/rbac` | Systems, roles, lifecycle, access governance (permissions, access and change requests, role templates, policy simulator, health contexts, audit trail, import and export) |
| report-scheduler | `@moh-sso/report-scheduler` (0.35.0) | Scheduled Health BI reports |
| surveillance | `@moh-sso/surveillance` | Disease dashboards and imports |
| users | `@moh-sso/users` | Keycloak users |

Shared packages (all 1.40.0): `api`, `auth`, `config`, `extensions`, `framework` (re-exports the rest for module authors), `microfrontend`, `state`, `types`, `ui`, `utils`.

**How modules reach the browser.** A tagged frontend release publishes the modules to npm. Production pins exact versions in `distribution.json`, `frontend/module-sources.json` and `frontend/module-locks/production/`. The production image stages each pinned module at `/mf/<app>/single-spa.js` and each package at `/packages/<pkg>/index.js`, bundles shared vendors (React, Carbon, single-spa) into hashed files on the same origin, and inlines the import map in `index.html`. Only externally hosted modules (CLIMS, Partners) load from another origin. `/version-manifest.json` lists what is served.

### Backend

The API (`backend/cmd/server`) is Go 1.25 with Gin, golang-migrate, go-redis and sqlc. Background workers run inside the server process; there is no separate worker binary. A CLI (`backend/cmd/cli`, `moh-sso`) handles realm setup, clients, users, RBAC, identity sync and diagnostics.

| Feature package | Responsibility |
| --- | --- |
| `auth`, `authsession` | Login, callback, launch, logout; Redis-backed opaque session cookie |
| `clients`, `users`, `sessions` | Keycloak clients, users and sessions through the admin API |
| `rbac`, `system_rbac` | Systems registry, roles, groups, manifests, lifecycle, Keycloak sync, YAML seed |
| `health_context` | Context hierarchy (national, region, district, facility) and assignments |
| `documents`, `document_templates`, `storage_locations` | Uploads, templates, processing |
| `data_quality` | DQA rules, runs, schedules, issue tracker routes |
| `notifications`, `email` | In-app, email and SMS notifications; outbox |
| `platform` | Platform API for machines, service identities, identity-sync runs and revocations |
| `surveillance`, `visualiser` | Surveillance data and imports; data warehouse visualiser |

Separately versioned Go modules under `backend/modules/`: admin-units, announcements, audit, geojson, metrics, report-scheduler.

The audit module (v0.5.0, in 1.39.0) serves the Audit logs screen. Sign-in counts include the portal's `auth.login` events. The list and export filter on the server by date range (the last picked day included), action, actor, module, system, source, user ID, IP and outcome. An export returns at most 100,000 events, and CSV cells that start with `=`, `+`, `-` or `@` are prefixed with an apostrophe. An event's detail answers 404 only when it does not exist.

**Background jobs:** DQA scheduled runs, announcement scheduler, surveillance import (every 10 minutes), document worker and email outbox (every 3 seconds; at start the document worker fails imports a restart left `PROCESSING`, so they can be reprocessed; hourly, in batches of 500, the outbox deletes finished emails older than `EMAIL_OUTBOX_SENT_RETENTION_DAYS` when set, and stored attachment files nothing refers to a day after they were stored), notification email and SMS, report scheduler (every 30 seconds), bulk user import (queued jobs, processed in batches), notification retention (at start and every 6 hours; deletes notifications older than `NOTIFICATION_RETENTION_DAYS`, default 90), audit log retention (at start and every 6 hours; deletes audit rows older than `AUDIT_LOG_RETENTION_DAYS`, default 365). Platform events (every 5 seconds; signed callbacks to subscribed applications, finished deliveries kept 30 days) and platform announcement events (every 30 seconds; queues `announcement.published`). Both run only when `PLATFORM_EVENT_SIGNING_KEY` is set. Each records a heartbeat. Admin actions that touch many records in Keycloak run in batches or as background jobs, so they finish within the backend's 15-second write timeout. These include announcement audiences, ending a client's sessions, saving system access and bulk user changes.

**Contracts:** the API is described in `backend/docs/openapi.yaml`, served at `/swagger/`. The core module carries the Platform API and identity-sync contracts. The database has 82 migrations (`backend/internal/db/migrations`).

## Identity and access

Keycloak is the only identity: a person sees a system only when Keycloak puts its access role in their token and the portal lists that role for an active application.

### Sign-in

```mermaid
sequenceDiagram
  participant B as Browser
  participant P as Portal backend
  participant K as Keycloak
  participant A as Connected app
  B->>P: 1. Sign in (/auth/login)
  P->>K: 2. Redirect, password and MFA
  K->>P: 3. Code to /auth/callback
  P->>B: 4. sso_session cookie
  B->>A: 5. Open the app from a tile
  A->>K: 6. PKCE, session reused
  K->>A: 7. ID token, app roles
  A->>B: 8. Gate admits the linked account
```

The portal never hands tokens to the browser: after the callback it keeps them server-side and sets an opaque, HttpOnly `sso_session` cookie backed by Redis. A connected app runs its own code flow with PKCE; because the Keycloak session already exists, the person is not asked again. Launch links such as `/api/v1/auth/launch?returnTo=/apps/news` carry no token, and `returnTo` is checked against allowed origins.

**Token checks:** the backend accepts a Bearer token, then the session cookie, then a legacy cookie. It validates the token by calling Keycloak userinfo and reads roles from its claims. The Platform API uses token introspection instead.

### Keycloak realm

| Item | Production |
| --- | --- |
| Realm | `MoH` (local development uses `moh-realm`; other environments: `moh-dev`, `moh-test`, `moh-staging`) |
| Portal clients | `dashboard-web` (browser sign-in), `dashboard-admin` (admin API service account), `report-scheduler-worker` |
| Realm roles | `admin`, `manager`, `user` |
| Client roles | `<client>_access` opens a system (for example `clims_access`); plus portal roles such as `portal_user`, `portal_admin` |
| Default for every person | Realm role `user`: portal access, reports viewer, scheduler, issue tracker viewer, document viewer, settings |
| Groups | Three under `/MOH`, one per access tier, each building on the one before: **Portal Users** (every person, `user`), **Platform Managers** (`manager` plus `portal_manager`, `report_manager`, `surveillance_manager`, `issue_tracker_manager`, `document_manager`) and **Platform Administrators** (`admin`). More specific roles, such as `surveillance_officer` or `document_editor`, are assigned to a person directly. See [RBAC groups](../rbac-groups.md) |
| Lifetimes | Access token 5 min; SSO idle 30 min; SSO maximum 10 h |

### Authorization in the portal

Effective access = **permission** × **system access** × **health-context scope**.

- **Permissions** are `resource:action` strings (`portal:access`, `rbac:manage`, `report_scheduler:execute`…) mapped from realm and client roles in `internal/authz/policy.go`; route middleware enforces them. What a set of roles resolves to is cached for 10 seconds per backend replica and cleared at once on that replica by any change under Admin → RBAC or Admin → Users; a failed lookup is logged and never cached.
- **Systems** live in the registry (`ihp_systems`) with system roles, access roles, and Keycloak groups as a source of grants. Startup sync reads from Keycloak. The tiers are defined once in code (`authz.DefaultUserClientRoles`, `DefaultManagerClientRoles`, `DefaultAdminClientRoles`); the seed, the realm export and the `user` and `manager` realm-role defaults follow them, and `infra/scripts/reconcile-keycloak-platform-groups.py` aligns an existing realm's groups and memberships. The placeholder systems (Outbreak Management, eServices, Research & Studies, Reference Registers, Case Registers, Utilities) were removed in 1.32.0 by migration 000075; sync ignores their client IDs.
- **Health context** is a hierarchy (national → region → district → facility) stored with a closure table. People and groups are assigned a node alone or with its descendants; the active context travels as `X-Health-Context-ID`. Administrators manage the hierarchy and who has access to each node in RBAC → Governance → Health contexts. Its group mapping check lists Keycloak groups with no context, a disabled context, no Keycloak link or a disabled group. The first two are fixed on the same screen by picking a context, with a preview before applying; a picked context replaces a disabled one.
- **Lifecycle:** an application moves registered → configured → validated → approved → active, can be suspended and reactivated, and can be retired from any state. Approval and activation need approval authority, and so does changing where a live application opens (launch URL, type, launch mode). The portal's own clients and Keycloak's built-in clients are protected: they cannot be registered, moved through the lifecycle, switched off or deleted, and deleting any application's Keycloak client also needs `clients:write`.

### Onboarding and access requests

A person asks for an account on the public request form, or an administrator creates it directly. The person sets their own password from one emailed link and later asks for more roles in the portal. Live since 1.28.0.

| Step | How it works |
| --- | --- |
| Account request | Public, no sign-in: `GET /api/v1/account-requests/form` (districts, categories, partners, launcher apps with access roles; no role names) and `POST /api/v1/account-requests`, limited per IP to 60 and 5 a minute (enforced through Redis). Stored in `ihp_account_requests` (migrations 000070, 000084); one waiting request per email; repeats and bot submissions get the same 202. A new request is `unconfirmed` until the link emailed to its address is opened (`POST /api/v1/account-requests/confirm`; 24 hours; token stored as a SHA-256 hash; only the newest link works); only then is it `pending` and visible to reviewers. `ACCOUNT_REQUEST_EMAIL_CONFIRMATION=false` skips this step Admins get an `ACCOUNT_REQUESTED` notification and email for the first request in an hour; later ones wait in the list. Nothing is created in Keycloak yet. Approval creates the account and emails the set-password link; rejection emails the address the decision and the reviewer's note (`ACCOUNT_REQUEST_REJECTED`) unless the reviewer unticks it, without repeating the typed name |
| Account approval | Admin → Users → Account requests. `POST /admin/account-requests/:id/approve` (`users:write` + `users:roles:write`) creates the enabled Keycloak user with the invite, grants the chosen client roles and assigns the work area (prefilled from the district). If the account cannot be created the request stays pending; later failures are returned as `unfinished`. A guarded update stops two reviewers deciding the same request |
| Invite | Creating a user sends one Keycloak `execute-actions-email` (verify email, set password). The link lasts `KEYCLOAK_INVITE_LINK_HOURS`, default 72 h (range 1–720); password-reset links stay 12 h |
| Disabled accounts | Keycloak will not email a disabled user, so the invite is `deferred` and sent when the account is enabled (switch, bulk enable or edit form). The enable endpoint returns 200 with `{enabled, onboardingEmail}` |
| Applications column | The Users list shows the systems each person can open, directly or through an enabled portal group (`GET /admin/rbac/user-access/applications`). A registered system whose client or access role is missing from Keycloak counts as having no direct holders; it no longer hides everyone else's applications (fixed in 1.30.0) |
| Sign-up status | The Users list reads Keycloak's `UPDATE_PASSWORD` required action and shows Invite pending, Invited when enabled or Must set a new password, with an Invite pending filter |
| Request | `POST /api/v1/access-requests` (`portal:access`) files a request in the signed-in person's name only. Roles that cannot be requested, roles already held (directly or through groups) and duplicate waiting requests are refused; admins get an `ACCESS_REQUESTED` notification. The requester is told the decision in the app and by email (since 1.29.0). Settings → Access requests is the screen |
| Decide | `POST /admin/rbac/access-requests/:id/approve` (`rbac:roles:write`) grants the client role first, then marks the request approved with the reviewer recorded. A failed grant leaves it pending; a request already decided returns 409 `ACCESS_REQUEST_DECIDED` |

## Connected applications

A system joins the portal by importing an application manifest; it needs no change or release of the portal, only a Keycloak client and its access roles.

```mermaid
flowchart TB
  M["Admin imports the manifest<br/>no portal code change or release"]
  M --> T["Launcher tile (external)<br/>opens your app in a new tab<br/>your app runs OIDC + PKCE with its own client<br/>POES, Digital Timesheets"]
  M --> H["Hosted module (microfrontend)<br/>shell imports your entryUrl at /apps/extensions/id<br/>shares React and Carbon<br/>gets auth, health context, side-panel navigation<br/>CLIMS, Partners Portal"]
  M --> S["Identity sync (contract 1.1)<br/>portal links local accounts to Keycloak users<br/>on removal: drops the role, revokes app sessions<br/>back-channel logout too<br/>CLIMS, POES, Timesheets"]
  T & H & S --> R["All modes: a Keycloak client, its access roles,<br/>and the core Go module v0.2.0"]
```

### Manifest

A manifest (`apiVersion: portal.moh.go.ug/v1alpha1`, `kind: Application`) is a YAML file per environment, imported in **Admin → Systems → Import manifest**. `metadata.id` equals the Keycloak client ID; `spec.access.roles` lists the client roles that open it (any one is enough); `spec.navigation` gives side-panel pages. Import creates the registry entry and its access roles, then the application goes through the lifecycle review before it is active. An imported application's launch details and runtime settings (`launch.config`) are shown read-only in **Admin → RBAC → Settings → Launch & visibility**. See [Application manifests](../application-manifests.md).

| `launch.mode` | Becomes | Required fields |
| --- | --- | --- |
| `external` | Launcher tile, `new_tab` | `url` |
| `internal` | Built-in module route | `route`, `module` |
| `microfrontend` | Hosted module at `/apps/extensions/<id>` | `route`, `appName`, `entryUrl`, optional public `config` |

### How a hosted module renders

1. The person opens `/apps/extensions/<id>`.
2. The shell calls `GET /api/v1/applications/<id>/manifest`; the backend answers only for an active application the person can access.
3. The shell imports `entryUrl` with the portal's import map, so the module uses the portal's React, Carbon, router and `@moh-sso` packages.
4. The module's `bootstrap`, `mount` and `unmount` run with props: `domElement`, `basename`, `auth` (display only), `healthContext`, `navigation`, `config`, `apiBaseUrl`, `eventBus`.
   - The side panel shows the module's pages (the manifest's `spec.navigation`, or what the module sets with `navigation.set`).
   - With `spec.sideNavigation: false`, or **Show in the side navigation** off, the shell shows no panel and passes no `navigation`. The module then keeps its own menu.
5. The module calls its own backend with a token from its own Keycloak client (silent sign-in), which its backend validates.

Before go-live, `make module-check URL=<entryUrl>` checks CORS, content types, bundled React and global CSS. The starter is `examples/hosted-microfrontend/`. See [Hosted modules](../hosted-modules.md).

### Accounts and sign-out

The core Go module `github.com/mohuganda/moh-sso-dashboard/backend/core` (v0.2.0, 2026-12-16) gives connected apps three packages, each with a conformance suite:

- `appauth/signin`: a Gate that admits a person from the Keycloak ID token, finds the linked local account, and refuses as invalid, denied, unavailable or failed.
- `identitysync/adapter`: the app side of identity-sync contract 1.1 (link accounts, list, `POST /sessions/revoke`). The portal calls it with a dedicated service client whose token has the app as audience and the `identity_sync` role.
- `appauth/backchannel`: ends the app session when Keycloak signs the person out.

Removing access drops the person's `<app>_access` role in Keycloak, so new sign-ins fail, then revokes their open sessions in the app. See [Build a connected application](../integrations/build-a-connected-application.md).

### Applications today

| Application | Mode | Access role | Sign-in and sync |
| --- | --- | --- | --- |
| CLIMS | Hosted module (`@moh-sso/clims` 2.8.0 via jsDelivr) | `clims_access` | Core v0.2.0; password sign-in also kept for web and mobile |
| POES | External, `poes.health.go.ug` | `poesgo_access` | Core v0.2.0; in OIDC mode only portal sign-in is accepted |
| Digital Timesheets | External, `timesheet.health.go.ug` | from its manifest | Core v0.2.0 sign-in and sync in review |
| Partners Portal | Hosted module (`@moh-sso/partners-portal` 1.1.1) | `partners_portal_access` | Manifest ready |
| Health BI | Hosted module (`@moh-sso/dwh-visualization` 1.0.0 via jsDelivr; manifest in `infra/applications/health-bi`), server at dashboards.health.go.ug | `report_browser_access` | Own rail item, directly above Data & Statistics; replaced the Report Browser module, and `/apps/dwh/dashboards` redirects to it |

### Mobile apps

Both connected systems have Expo / React Native field apps, and neither signs in through the portal yet.

| App | Sign-in today | Constraint |
| --- | --- | --- |
| POES mobile (Point-of-Entry screening) | Password to POES, POES's own tokens | POES's `AUTH_PROVIDER` is `local` or `oidc`; in `oidc` mode password sign-in is refused, so the phone app needs a `local` server |
| CLIMS mobile (last-mile distribution) | Password to CLIMS, CLIMS's own tokens | None: password and portal sign-in run side by side |

**Direction:** one mobile contract and a thin library per platform, so any app (React Native, Flutter, Kotlin) connects the same way:

- **Contract:** a mobile section of the [application identity contract](../platform-identity.md): one public Keycloak client per app with PKCE, the system browser for sign-in, `openid offline_access identity:read`, the existing access-decision endpoint, a set offline limit, sign-out that revokes the refresh token, and one fixed error list.
- **Libraries:** each wraps the platform's standard AppAuth library and exposes the same calls (`configure`, `signIn`, `accessToken`, `access`, `signOut`, `onSessionEnded`): `@moh-sso/mobile-auth` for React Native first, then Flutter and Kotlin when an app needs them.
- **Backends** accept the portal token directly through the Go SDK; no per-app token exchange.
- **One shared test suite** (test Keycloak realm and a stand-in portal) that every library must pass.

| Phase | Work | Gate |
| --- | --- | --- |
| 0 | Decisions (offline limit, shared devices, who creates field accounts) and contract v1 | Contract reviewed by portal, POES and CLIMS teams |
| 1 | POES accepts portal sign-in and passwords at once | POES web on portal sign-in, phone app still works |
| 2 | Public mobile clients in Keycloak; mobile client in application registration | A phone sign-in returns tokens and an access decision |
| 3 | Go SDK, POES and CLIMS APIs accept portal tokens | Suspended users refused within one refresh |
| 4 | `@moh-sso/mobile-auth` and the shared test suite | The library passes the suite |
| 5 | POES and CLIMS phone apps add portal sign-in; store releases; pilot | A full field day, offline included, on portal sign-in |
| 6 | Link phone-only accounts; create missing portal accounts | Most active phone users linked |
| 7 | Retire password sign-in; POES back to plain `oidc` | No password sign-ins for 30 days |

## Data and integrations

The portal owns one PostgreSQL database and reads several others that belong to the Ministry's data platforms.

| Store | Owner | Holds | Reached by |
| --- | --- | --- | --- |
| `sso_dashboard` (PostgreSQL 15, in Compose) | Portal | Systems registry, RBAC, health contexts, lifecycle and audit events, notifications, report schedules | Backend, migrations 1–82 |
| Redis 7 (in Compose) | Portal | Browser sessions behind the opaque cookie, rate-limit counters, shared counts for failed sign-in alerts and the "when it repeats" notification rule | `authsession`, `ratelimit`, `cache` |
| File storage (`STORAGE_PROVIDER`: local, NFS, S3 or MinIO; production uses local at `/data/uploads`) | Portal | Uploaded documents | `documents` feature |
| Upload-management database (`REMOTE_DB_*`) | Data platform | Document and template records | `documents`, `document_templates` |
| Data warehouse (`DWH_*`) and DQA database (`DQA_DB_*`) | Data platform | Indicators, data quality results | `visualiser`, `data_quality` |
| Observatory database (`OBSERVATORY_DB_*`, schema `surveillance`) | Surveillance | Disease alerts and weekly data | `surveillance`, import every 10 minutes |

**Reports:** the Report Browser embeds Health BI at dashboards.health.go.ug/report-browser. The report scheduler runs reports with the `report-scheduler-worker` service client and delivers them to recipients.

**Messaging:** email goes through SMTP (or Gmail SMTP when configured); SMS goes through Africa's Talking and is off by default. Each notification has one record plus a delivery record per channel (in-app, email, SMS). Since 1.29.0 each notification has an audience: one person (`user:<id>`), a realm role or a permission, matched when a person's feed is read, and each person has their own read state. Feature notifications go to the people holding the permission that acts on them; access request decisions go to the requester. Emails wait out the person's quiet hours (Africa/Kampala time), except critical alerts. Which notification types email admins is set in Admin → Notifications → Rules (stored in `notification_rules`). Admin → Notifications → Deliveries is one log for every channel; an email delivery shows whether its email was sent, taken from the email outbox, and links to it. Delivery lists are paged (a notification's deliveries 50 at a time), and Activity shows each channel's counts and outcome instead of every delivery. The bell's unread count refreshes every 2 minutes while the tab is in view. Emails sent to groups or health contexts from Admin → Emails go out as one copy per person, and the outbox keeps attachments once as stored files. Issue-tracker emails are sent directly through the `SMTP_*_GM` account by default (`ISSUE_TRACKER_DIRECT_EMAIL=true`); set it to `false` to queue them in the outbox. There is no websocket or Redis publish/subscribe path: the browser reads notifications over HTTP. See [Notifications](../notifications.md).

**Platform API:** machine clients call `/platform/*` with Keycloak tokens checked by introspection against audience `moh-platform-api`; the Go client is `backend/core/platform/client`. Each capability is a scope bound to the application's machine client: notifications to one person or, with `notifications:broadcast`, to holders of the application's roles (bell, email, SMS, up to 500 people); audit events; tasks on Home; access requests; work areas in the access decision; `users:read` lookups limited to the application's own users; `status:write` reports shown as **Degraded**/**Down** on app tiles (stale after 15 minutes, read by the shell from `GET /api/v1/application-statuses`); and `events:subscribe` portal events. Events (`user.disabled`, `user.enabled`, `user.deleted`, `user.access_changed`, `announcement.published`) are queued in `ihp_application_event_deliveries` when an admin changes an account, its client roles, a group's members or a group's system roles, only for the applications the person uses, and for announcements to all users or to named systems (once each, tracked in `ihp_announcement_event_log`, migration 082). The `platform-events` worker POSTs them to the application's HTTPS callback signed with HMAC-SHA256, through a transport that refuses private addresses, retrying up to 10 times. Each signing secret is derived from `PLATFORM_EVENT_SIGNING_KEY` and a random salt stored with the subscription; the secret itself is never stored. See [Platform API](../integrations/platform-api.md).

## Deployment and operations

Production is one host running Docker Compose behind the host web server, and every release is a tagged, pinned image pair deployed by GitHub Actions.

### Runtime

| Service | Image | Exposed | Health check |
| --- | --- | --- | --- |
| `frontend` | `ghcr.io/mohuganda/moh-sso-dashboard-frontend` (nginx 1.30.6) | 127.0.0.1:3000 | `/nginx/health` |
| `backend` | `ghcr.io/mohuganda/moh-sso-dashboard-backend` (Alpine, Go 1.25.4, non-root) | 127.0.0.1:9000 | `/health/ready` |
| `backend-db` | `postgres:15-alpine` | not published | built in |
| `redis` | `redis:7-alpine` (append-only file on) | not published | built in |

The host web server (`infra/nginx/host/`) ends TLS and routes `/` to the frontend and `/api/`, `/swagger/`, `/health*` and `/version` to the backend (50 MiB body limit). Legacy `/portal/*` and `/ssobackend/*` paths return 308 redirects. Every service runs with `restart: unless-stopped` and `no-new-privileges`, and logs rotate at 10 MB × 5.

**Health and version endpoints:** `/health/live`, `/health/ready`, `/health` (may report `degraded`), `/version` (backend version and commit), and `/version-manifest.json` (every frontend module and version served).

### Release and deploy

1. `make release-prepare` opens a release PR that bumps versions and changelogs; it merges through the merge queue.
2. `make release` pushes `backend/vX` and `frontend/vX` tags. Backend Release builds images; Frontend Release publishes the modules to npm.
3. A pin PR moves `distribution.json` and the production module lock to the new versions; `check-npm-shell` proves the shell builds against what is on npm.
4. When the pin PR merges, Build & Push Images makes the deployment bundle, and `deploy-to-server.yaml` deploys production automatically if the commit differs from the tags only in pins and docs.
5. A failed rollout rolls back images and the environment snapshot automatically (`infra/scripts/cd_server.py`). Database migrations are not reverted.

**Settings:** every setting is in one of two templates, `infra/env/prod.env.example` and `infra/env/dev.env.example`, with a comment saying what it does. On each deploy the server adds any setting missing from `/etc/moh-sso/prod.env`, using the defaults in `infra/env/deployment-policy.json`. It never changes a value already set, and it stops if a required setting is empty. See [Configuration](../configuration.md).

Other workflows: PR Quality Checks (also runs in the merge queue), module releases for `backend/modules`, distribution, platform conformance, OpenAPI regeneration and documentation. Backups of the portal database run from an optional pre-deploy hook to `/var/backups/moh-sso`; the external databases need their own backups. See [Releasing](../releasing.md).

## Security

These are the controls in place. Open security findings are tracked privately by the portal team, not on this public site.

| Area | Control in place | Where |
| --- | --- | --- |
| Sign-in | Keycloak code flow; brute-force protection; passwords of 12+ characters with mixed classes; `sslRequired: external` | `infra/keycloak/realm-export-prod.json` |
| Sessions | Opaque HttpOnly session cookie backed by Redis; no token in browser storage or links; validated `returnTo` bound to OAuth state | `features/auth`, `authsession` |
| Token lifetimes | Access token 5 minutes; SSO idle 30 minutes, maximum 10 hours | Realm settings |
| Token checks | Each request's access token is checked against the realm's published signing keys, its expiry and issuer before any claim is used; Keycloak's userinfo then confirms the session | `internal/keycloak/token_verifier.go` |
| Authorization | `resource:action` permissions per role and system, enforced by middleware; health-context scope on data, including document previews and their exports | `internal/authz`, `internal/middleware/auth.go` |
| Rate limits | Per user 300/min; login 20/min by IP and username; public account request form 60/min (form) and 5/min (send) per IP; tighter limits on sensitive routes. Counted in Redis; if Redis cannot be reached, each backend process counts on its own, so limits stay in force | `internal/ratelimit` |
| Headers | `X-Frame-Options: SAMEORIGIN`, `nosniff`, `strict-origin-when-cross-origin`, request IDs; HSTS at the host server | `infra/docker/frontend/nginx.conf` |
| Uploaded files | Shown in the browser only as PDF, PNG, JPEG, GIF, WebP or plain text; everything else, including HTML and SVG, downloads. Every file carries a `Content-Security-Policy` that blocks scripts | `features/documents/file_response.go` |
| Secrets | Database and Keycloak client secrets mounted as Docker secrets (`*_FILE`); private env files ignored by git; production refuses to start with a credential published in the repository or a template placeholder; dev auth bypass refused outside development | `infra/docker/backend/entrypoint.sh`, `internal/config/production_secrets.go` |
| Audit | Every protected API call logged with request ID, IP, status, latency, the client its token was issued to, and whether it succeeded (status below 400); lifecycle and admin events recorded | `internal/middleware/audit.go`, `backend/modules/audit` |
| Logs | Web server and backend request logs omit query strings, cookies and auth headers; startup logs print no credentials; deploy errors never print the rendered configuration | `infra/nginx/host/http-common.conf`, `internal/middleware/request_context.go`, `infra/scripts/cd_server.py` |

## Known gaps and roadmap

The largest gaps are in user onboarding: getting a person from a new Keycloak account to working in a connected system takes about four manual handoffs.

| Gap | Today | Direction |
| --- | --- | --- |
| Request access | Settings → Access requests; approving grants the role (since 1.28.0) | None: since 1.29.0 the requester is told the decision in the app and by email |
| App accounts | Connected-app accounts must exist before identity sync links them; sync runs per person | Auto-link on grant (`IDENTITY_SYNC_AUTO_LINK_APPS`) and account creation |
| New access shows late | A new tile appears only after a fresh sign-in | Refresh claims without sign-out |
| Mobile apps | CLIMS and POES mobile apps use local passwords; POES runs either portal or password sign-in, not both | Portal sign-in for every mobile app: see [Mobile apps](#mobile-apps) |
| Back-channel logout | Handler in the core module; CLIMS, POES and Timesheets include it. Production drafts carry each URL and `reconcile-backchannel-logout.py` sets it on live clients | Run the script again once POES turns portal sign-in on and Timesheets serves the endpoint (it skips them until then) |
| Distribution | Installable modules and a Go gateway designed, paused 2026-12-06 | Resume when decisions are made |

## References

All paths are in the `mohuganda/moh-sso-dashboard` repository unless noted.

| Topic | Document |
| --- | --- |
| Cross-application SSO and launch URLs | [Cross-application SSO](../cross-application-sso.md) |
| Hosted modules | [Hosted modules](../hosted-modules.md), `examples/hosted-microfrontend/` |
| Application manifests | [Application manifests](../application-manifests.md) |
| Keycloak vs portal onboarding steps | [Onboarding in Keycloak and the portal](../onboarding-keycloak-and-portal.md) |
| Connected applications (CLIMS, POES) | [Connected applications](../integrations/connected-applications.md) |
| Building a connected application, core flows | [Build a connected application](../integrations/build-a-connected-application.md), [Core flows](../integrations/core-flows.md) |
| Identity sync contract and adapter | [Contract](../integrations/identity-sync-contract.md), [Adapter](../integrations/identity-sync-adapter.md) |
| Platform API and client | [Platform API](../integrations/platform-api.md), [Go client](../integrations/platform-client.md) |
| Health context | [Health context](../architecture/health-context.md) |
| RBAC | [Usage](../rbac-usage.md), [Groups](../rbac-groups.md), [Governance](../rbac-governance.md) |
| Notifications | [Notifications](../notifications.md) |
| Releases and deployment | [Releasing](../releasing.md), [CD pipeline](../cd-pipeline.md), [Deployment](../deployment.md), [Rollback](../rollback.md) |
| Hardening | [Portal hardening](../operations/portal-hardening.md) |
| Application repositories | `mohuganda/CLIMS`, `codecatalystlabs/poesGo`, `mohuganda/digital_timesheets` |
