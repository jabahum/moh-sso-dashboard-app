# Configuration reference

The portal is configured in two places:

- **Backend and infrastructure:** environment files under `infra/env/`.
- **Frontend runtime:** a `window.__APP_CONFIG__` script served as `config.js`.

This page explains which file to use and what each group of settings controls. The
example files are the authoritative list of variables and defaults. Copy them; do not
edit the examples with real values.

## Which environment file to use

There are two templates, one per environment:

| File (copy from `*.example`) | Use it for |
| --- | --- |
| `infra/env/dev.env` | **Development.** Local development with `make compose-dev-up` or `make dev`; copy to `backend/app.env` instead when running Go outside Docker, and point DB/Redis hosts at `localhost` and the published ports. Its closing sections cover development against the production Keycloak (`external` mode), the local Observatory database port, the frontend dev server's `VITE_*` proxy settings (which go in `frontend/.env.local`) and Health BI's development scheduler settings. |
| `infra/env/prod.env` | **Production**, for every server mode (`prod`, `remote`, `gateway`, `distribution`). The database password and Keycloak admin/web client secrets are read from files (`infra/secrets/*.txt` by default, or the `*_SECRET_FILE` paths); other credentials stay in this file. Its closing sections cover Nginx on a separate machine (`APP_BIND_ADDRESS`), the core-only profile, Health BI's production scheduler settings and the operator-only Keycloak bootstrap settings. See [deployment](deployment.md#production-and-development-environments). |

Commented sections hold settings that another program reads: Health BI's own
scheduler settings and the Keycloak bootstrap credentials. Keep them commented in
the portal's file, because the backend loads the whole file into its container;
copy the block you need into that program's private file.

Never commit populated copies of these files.

In production the backend refuses to start when a password, client secret or API
key is a value published in this repository (the development template, the local
Keycloak realm import, common defaults such as `postgres`) or is still a
`replace-with-…` placeholder. The error names the setting, never its value.

## Backend settings by group

Groups follow the section headings of both templates, in the same order. Each
setting in the templates has a comment saying what it does.

| Group | Main variables | More detail |
| --- | --- | --- |
| Application runtime | `ENVIRONMENT`, `GIN_MODE`, `SERVER_PORT`, `APP_BASE_URL`, `PLATFORM_PROFILE`, `DISABLED_MODULES`, `DEV_AUTH_BYPASS`, `ALLOW_INSECURE_HTTP` | [Startup profiles](platform-core.md#startup-profiles), [module operations](module-operations.md), [portal hardening](operations/portal-hardening.md) |
| Portal addresses and browser sign-in | `FRONTEND_BASE_URL`, `FRONTEND_REDIRECT_URI`, `AUTH_RETURN_URL_ALLOWED_ORIGINS`, `API_BASE_URL`, `COOKIE_DOMAIN`, `DOCS_URL` | [Cookie domain](#cookie-domain-in-local-development), [cross-application SSO](cross-application-sso.md) |
| Local Keycloak container (development only) | `KEYCLOAK_VERSION`, `KEYCLOAK_DB*`, `KEYCLOAK_ADMIN`, `KEYCLOAK_ADMIN_PASSWORD`, `KEYCLOAK_HOSTNAME` | [Deployment](deployment.md) |
| Keycloak: sign-in and the portal's two clients | `KEYCLOAK_EXTERNAL_URL`, `KEYCLOAK_BASE_URL`, `KEYCLOAK_INTERNAL_URL`, `KEYCLOAK_REALM`, `IDENTITY_ENVIRONMENT_REALM`, `KEYCLOAK_ADMIN_CLIENT_*`, `KEYCLOAK_WEB_CLIENT_*`, `KEYCLOAK_REDIRECT_URI`, `KEYCLOAK_INVITE_LINK_HOURS` (how long the emailed link to set a password lasts; default 72, password resets stay 12) | [Identity environments](identity-environments.md), [identity contract](platform-identity.md) |
| Roles and permissions synced at startup | `RBAC_STARTUP_SYNC_ENABLED`, `RBAC_STARTUP_SEED_*`, `RBAC_STARTUP_SYNC_*` | [RBAC and Keycloak sync](rbac-keycloak-sync.md#startup-sync) |
| Portal database | `DB_DRIVER`, `DB_HOST`, `DB_PORT`, `DB_NAME`, `DB_USER`, `DB_PASSWORD`, `DB_ENABLE_SSL` | |
| Redis (sign-in sessions, shared caches) | `REDIS_HOST`, `REDIS_PORT`, `REDIS_PASSWORD` | |
| Upload database (uploaded documents, template data) | `REMOTE_DB_HOST`, `REMOTE_DB_PORT`, `REMOTE_DB_USER`, `REMOTE_DB_PASSWORD`, `REMOTE_DB_NAME` | |
| Data warehouse (visualizer, admin units, data quality, report recipients) | `DWH_HOST`, `DWH_PORT`, `DWH_USERNAME`, `DWH_PASSWORD`, `DWH_DB`, `DQA_DB_USERNAME`, `DQA_DB_PASSWORD` | Blank values use the Compose defaults (the upload database); `DQA_DB_*` falls back to the DWH credentials. |
| File storage | `STORAGE_PROVIDER` (`local`, `nfs`, `s3` or `minio`), `LOCAL_BASE_PATH`, `NFS_BASE_PATH`, `S3_*`, `MINIO_*` | [Storage provider](#storage-provider) |
| Email | `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_FROM_EMAIL`, `SMTP_FROM_NAME`, `SMTP_CONNECT_TIMEOUT`, `SMTP_SEND_TIMEOUT` | Used for platform email unless `SMTP_HOST_GM` is set. Each SMTP step waits up to `SMTP_CONNECT_TIMEOUT`, and a whole send up to `SMTP_CONNECT_TIMEOUT` + `SMTP_SEND_TIMEOUT`. `SMTP_FROM_NAME` is the display name in either case. |
| Email: optional second account | `SMTP_*_GM` | Same fields as the primary SMTP group. When `SMTP_HOST_GM` is set, all platform email (the outbox, notifications, the admin send endpoint and issue-tracker mail) goes through this account, sent from `SMTP_FROM_EMAIL_GM` (or `SMTP_USERNAME_GM`). Unset port and timeouts fall back to 587 and the primary timeouts. `go run ./cmd/cli doctor` (in `backend`) shows which account is in use. Empty `SMTP_HOST_GM` (the production template default) uses the primary account. |
| Email attachment limits | `EMAIL_MAX_ATTACHMENTS`, `EMAIL_MAX_ATTACHMENT_BYTES`, `EMAIL_ALLOWED_ATTACHMENT_TYPES`, `EMAIL_ATTACHMENT_BASE_DIR` | [Attachment limits](#attachment-limits) |
| Issue-tracker email | `ISSUE_TRACKER_DIRECT_EMAIL`, `SMTP_FROM_NAME_GM` | `true` (the default) sends issue assignment and resolution emails straight away through the `SMTP_*_GM` account (or the primary account when `SMTP_HOST_GM` is empty), named `SMTP_FROM_NAME_GM`, and through the portal sender if that send fails. `false` queues them in the email outbox instead, one copy per recipient, so the outbox worker sends and retries them. |
| Email outbox retention | `EMAIL_OUTBOX_SENT_RETENTION_DAYS` | Deletes finished emails this many days after they finished: `SENT` ones by when they were sent, `FAILED` and `CANCELLED` ones by when they last changed. A failed or cancelled email whose notification delivery still exists is kept, so the delivery keeps its outcome. The email worker checks hourly and deletes 500 at a time. `0` (the default) keeps them. Deleted sent emails show as `EXPIRED` in the platform notification status API. Attachment files no email or notification delivery refers to any more are deleted a day after they were last stored, whatever this is set to. |
| Announcement attachment limits | `ANNOUNCEMENT_MAX_ATTACHMENTS`, `ANNOUNCEMENT_MAX_ATTACHMENT_BYTES`, `ANNOUNCEMENT_ALLOWED_ATTACHMENT_TYPES` | [Attachment limits](#attachment-limits) |
| SMS notifications | `SMS_ENABLED`, `SMS_PROVIDER`, `SMS_*`, `AFRICASTALKING_*` | [SMS delivery](sms-delivery.md) |
| Notifications: delivery worker | `NOTIFICATION_DELIVERY_WORKER_ENABLED`, `NOTIFICATION_DELIVERY_WORKER_INTERVAL`, `NOTIFICATION_DELIVERY_BATCH_SIZE` | [Notification delivery runbook](operations/notification-delivery-runbook.md) |
| Notification timezone | `NOTIFICATION_TIMEZONE` | IANA zone that people's quiet hours are read in. Default `Africa/Kampala`. |
| Notification retention | `NOTIFICATION_RETENTION_DAYS` | Deletes notifications, with their deliveries and read state, this many days after they were created. Runs at startup and every 6 hours. Default `90`; `0` keeps them. |
| Audit log retention | `AUDIT_LOG_RETENTION_DAYS` | Deletes audit log rows this many days after they were recorded, 5,000 at a time. Runs at startup and every 6 hours. Default `365`; `0` keeps them. |
| Names and contacts in emails and announcements | `PLATFORM_NAME`, `SYSTEM_ADMIN_NAME`, `SYSTEM_ADMIN_EMAIL`, `ADMIN_DASHBOARD_URL` | |
| Report Scheduler: portal side | `HEALTH_BI_BASE_URL`, `HEALTH_BI_KEYCLOAK_CLIENT_*`, `HEALTH_BI_TIMEOUT`, `REPORT_SCHEDULER_*` | [Scheduler configuration](scheduler-configuration.md) |
| Connected applications: platform API (optional) | `PLATFORM_AUTH_CLIENT_ID`, `PLATFORM_AUTH_CLIENT_SECRET`, `PLATFORM_AUTH_AUDIENCE` | [Identity contract](platform-identity.md) |
| Connected applications: portal events (optional) | `PLATFORM_EVENT_SIGNING_KEY` (32+ characters; empty turns event subscriptions off; changing it changes every system's signing secret) | [Platform API](integrations/platform-api.md#512-portal-events-platformeventssubscription) |
| Connected applications: identity sync | `IDENTITY_SYNC_ALLOWED_PRIVATE_HOSTS`, `IDENTITY_SYNC_AUTO_LINK_APPS` | [Connected applications](integrations/connected-applications.md) |
| Surveillance: Observatory database (required) | `OBSERVATORY_DB_*` | [Surveillance database](surveillance-database.md) |
| Server and Compose (production template only) | `APP_ENV_FILE`, `APP_BIND_ADDRESS`, `BACKEND_TAG`, `FRONTEND_TAG`, `NGINX_*`, `DISTRIBUTION_*` | Read by Docker Compose, not the backend. [Deployment](deployment.md) |

### Cookie domain in local development

Leave `COOKIE_DOMAIN` empty when developing on `localhost`:

```env
COOKIE_DOMAIN=
```

Do not set `COOKIE_DOMAIN=localhost`. Browsers reject or ignore cookies with
`Domain=localhost`, so sign-in appears to succeed but the session cookie is never sent
back.

### Storage provider

The backend validates the provider's settings at startup (`backend/internal/config/config.go`); an empty `STORAGE_PROVIDER` skips the check:

| `STORAGE_PROVIDER` | Required settings |
| --- | --- |
| `local` | `LOCAL_BASE_PATH`, `APP_BASE_URL` |
| `nfs` | `NFS_BASE_PATH`, `APP_BASE_URL` |
| `s3` | `S3_BUCKET`, `S3_REGION` (set `S3_ACCESS_KEY_ID` and `S3_SECRET_ACCESS_KEY` for the bucket; they are not checked at startup) |
| `minio` | `MINIO_ENDPOINT`, `MINIO_BUCKET` (set `MINIO_ACCESS_KEY_ID` and `MINIO_SECRET_ACCESS_KEY`; they are not checked at startup) |

### Attachment limits

If email or announcement attachments are rejected, check the matching
`*_MAX_ATTACHMENTS`, `*_MAX_ATTACHMENT_BYTES` and `*_ALLOWED_ATTACHMENT_TYPES` values.
Email attachment payloads must provide exactly one of `path` or `data_base64`; see the
[API reference](api-reference.md).

Server-file (`path`) attachments are disabled unless `EMAIL_ATTACHMENT_BASE_DIR` is set.
When it is set, a `path` must be relative to that directory or an absolute path inside
it; anything resolving outside it (including through symlinks) is rejected, and the
file's own extension must be an allowed type. Announcement publish and schedule
requests never accept `path`: upload the attachment or send `data_base64`.

## Frontend runtime configuration

The shell reads `window.__APP_CONFIG__` from `config.js` at runtime, so one build can run
in different modes. Select a config from `frontend/`:

```bash
npm run config:dev            # public/config.development.js
npm run config:prod           # public/config.production.js
npm run config:local-remote   # public/config.local-remote.js
```

The keys that decide how microfrontends load:

| Mode | `microfrontendMode` | `singleSpaOrchestration` | `microfrontendMountMode` | Use |
| --- | --- | --- | --- | --- |
| Local / hybrid (`config.development.js`) | `"local"` | `false` | `"hybrid"` | Fast local development with workspace imports. |
| Local remote (`config.local-remote.js`) | `"remote"` | `false` | `"hybrid"` | Workspace shell loading separately served module bundles without single-spa orchestration. |
| Remote / orchestrated (`config.production.js`) | `"remote"` | `true` | `"orchestrated"` | Production-style single-spa orchestration with import maps and separately staged bundles. |

`API_BASE_URL` in the same object sets where the shell sends API requests.
`dashboardExtensions` (default `false`) shows the Admin Overview's extension widgets, and
`extensionSlots` configures them; see the
[portal extensions runbook](operations/portal-extensions-runbook.md). A blank page
at `/` usually means the wrong config is active; see
[frontend troubleshooting](../frontend/docs/troubleshooting.md) and
[import maps](../frontend/docs/import-maps.md).

### Per-deployment portal settings

`infra/portal/portal-config.json` sets one deployment's branding, which frontend
modules it offers and which modules contribute extensions, without a rebuild. The
container merges it into `config.js` at startup, and its values win over the
`FRONTEND_*` variables. See [Portal configuration](portal-configuration.md).
