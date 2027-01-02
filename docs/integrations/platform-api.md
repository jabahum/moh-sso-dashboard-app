# Platform API for application backends

This page is for teams whose backend lives in another repository (CLIMS, POES,
Alerts Manager and others) and needs to call the portal. It covers everything in one
place: getting a token, being allowed to call, each endpoint, errors, and the rules
that keep integrations simple. The authorization model behind it is defined in the
[application identity and authorization contract](../platform-identity.md). The
machine-readable contract to build and test clients against is
[`backend/core/platform/contract/platform.openapi.yaml`](../../backend/core/platform/contract/platform.openapi.yaml),
generated from the portal's routes and checked in CI.

The portal also calls *your* backend through small contracts it defines, such as
[identity sync](identity-sync-contract.md). That direction is covered by the
[client onboarding guide](client-onboarding.md), not here, except for portal
events (§5.12), which you subscribe to through this API.

## 1. The rules

1. **Hub and spoke.** Call the portal's platform API for shared needs: who is calling,
   whether a user still has access to your application, sending notifications, recording
   audit events, giving people tasks, asking for roles. Don't
   route calls to another application through the portal; if you need another
   application's data, call that application's own API with the same token model.
2. **One authentication model.** Every call carries a Bearer access token from the
   portal's Keycloak realm. No API keys, shared secrets, cookies, shared databases or
   portal administrator credentials.
3. **Capabilities are granted.** Each endpoint needs a scope. A portal administrator
   grants scopes to your machine client, with a reason; they can be revoked at once.
4. **Fail closed.** If the portal can't answer, refuse the protected operation rather
   than allowing it.
5. **Additive changes only within `v1`.** See [section 8](#8-versioning-and-compatibility).

## 2. Endpoints at a glance

All paths are under `https://<portal>/api/v1` (production:
`https://portals.health.go.ug/api/v1`).

| Method and path | Caller | Scope | Purpose |
| --- | --- | --- | --- |
| `GET /platform/identity` | Machine client | `identity:read` | Who the portal thinks you are, and your effective scopes |
| `GET /platform/readiness` | Machine client | `identity:read` | Whether the portal and its background workers are healthy |
| `POST /platform/notifications` | Machine client | `notifications:write` | Send an email notification to one recipient |
| `GET /platform/notifications/{id}` | Machine client | `notifications:read` | Delivery status of a notification you sent |
| `GET /platform/applications/{clientId}/access` | A user's token, forwarded | `identity:read` in the user's token | The user's current roles and permissions for your application, and their work areas |
| `GET /platform/applications/{clientId}/access/context` | A user's token, forwarded | `identity:read` in the user's token | Whether a district, facility or other area is within the user's work areas |
| `POST /platform/audit-events` | Machine client | `audit:write` | Record your application's audit events in the portal's audit log |
| `PUT /platform/tasks/{id}` | Machine client | `tasks:write` | Create, update or close a task waiting for a person, shown on their portal Home |
| `PUT /platform/access-requests/{id}` | Machine client | `access-requests:write` | Ask for one of your roles for a person; portal reviewers decide |
| `GET /platform/access-requests/{id}` | Machine client | `access-requests:write` | What was decided on a request you filed |
| `POST /platform/notifications/broadcast` | Machine client | `notifications:broadcast` | Notify holders of your roles or listed people, in the bell, by email and by SMS |
| `GET /platform/users/{id}` | Machine client | `users:read` | Name, email and status of a person who uses your application |
| `GET /platform/users?search=` | Machine client | `users:read` | Search the people who use your application |
| `PUT /platform/status` | Machine client | `status:write` | Report your application's status, shown on its portal tile |
| `PUT /platform/events/subscription` | Machine client | `events:subscribe` | Receive signed portal events (accounts disabled or deleted, access changed) |
| `GET`, `DELETE /platform/events/subscription` | Machine client | `events:subscribe` | Read or remove your subscription |
| `GET /platform/events/deliveries` | Machine client | `events:subscribe` | Your 50 latest event deliveries and their outcome |

The notification routes (single and broadcast) exist only when the portal's delivery feature is enabled.

## 3. Before your first call

### 3.1 What the portal operator sets up once

The platform endpoints check every token with Keycloak token introspection. The
portal needs:

| Setting | Purpose |
| --- | --- |
| `PLATFORM_AUTH_CLIENT_ID` / `PLATFORM_AUTH_CLIENT_SECRET` (or `_FILE`) | A dedicated confidential client the portal uses to call introspection |
| `PLATFORM_AUTH_AUDIENCE` | The audience every token must carry. Default `moh-platform-api` |
| `PLATFORM_EVENT_SIGNING_KEY` (or `_FILE`) | At least 32 characters; the portal derives each system's event signing secret from it. Empty: portal event subscriptions answer 503 |

Without the introspection credentials every platform endpoint answers **503**, while
the rest of the portal keeps working. Details are in
[Platform server setup](../platform-identity.md#platform-server-setup).

In Keycloak, the operator also creates:

- an **audience mapper** that adds the platform audience (`moh-platform-api`) to the
  tokens your clients receive;
- a **client scope for each capability** in the
  [scope catalogue](#scope-catalogue), with **Include in token scope** enabled,
  assigned to the clients that may request it. The reconcile script creates and fixes
  them from the catalogue (dry run first, then `--apply`):

  ```sh
  # KEYCLOAK_BASE_URL, KEYCLOAK_REALM, KEYCLOAK_ADMIN_CLIENT_ID and KEYCLOAK_ADMIN_CLIENT_SECRET set
  python3 infra/scripts/reconcile-platform-scopes.py
  python3 infra/scripts/reconcile-platform-scopes.py --apply
  # and attach the scopes a machine client needs, as optional scopes:
  python3 infra/scripts/reconcile-platform-scopes.py --client alerts-platform \
    --scopes identity:read,notifications:write,notifications:read --apply
  ```

### Scope catalogue

Every capability scope is listed in
[`backend/internal/features/platform/scopes.json`](../../backend/internal/features/platform/scopes.json),
with what it allows, which tokens carry it and the endpoints that require it. The
portal serves it at `GET /api/v1/admin/platform/scopes` (`rbac:read`). Today:

| Scope | Allows | Carried by |
| --- | --- | --- |
| `identity:read` | Read the calling client's own identity and effective scopes, and the portal's readiness. In a signed-in user's token, it lets the application ask for that user's current access | Machine and user tokens |
| `notifications:write` | Queue email notifications to individual recipients on behalf of the application, within its quota | Machine tokens |
| `notifications:read` | Read the delivery status of notifications the application sent | Machine tokens |
| `audit:write` | Record the application's own audit events in the portal's audit log, within its quota | Machine tokens |
| `tasks:write` | Create, update and close the application's tasks for people, shown on their portal Home, within its quota | Machine tokens |
| `access-requests:write` | Ask for the application's own roles for people and read what was decided | Machine tokens |
| `notifications:broadcast` | Notify holders of the application's roles or listed people who use it, in the bell, by email and by SMS, within its quota | Machine tokens |
| `users:read` | Look up and search the people who have access to the application | Machine tokens |
| `status:write` | Report the application's own status, shown on its portal tile | Machine tokens |
| `events:subscribe` | Receive signed portal events about the people who use the application | Machine tokens |

Binding a client with a scope that isn't in the catalogue fails with
`400 UNKNOWN_SCOPE`, naming the scope and listing the known ones.

### 3.2 Your machine client

Create one confidential Keycloak client per backend and purpose, named
`<app>-<purpose>` (for example `alerts-platform`):

- **Service accounts** enabled; standard flow, direct access grants and implicit flow
  disabled.
- No portal or administrator roles.
- The capability client scopes it needs, and the platform audience mapper.
- Keycloak's default `basic` and `profile` client scopes. The portal identifies a
  machine client by the `sub` and `preferred_username` claims in introspection; a
  client without them is refused with `403` even when it is bound.

Its service-account user is `service-account-<clientId>`. Note that user's Keycloak
ID; it is the `subject` in the next step.

### 3.3 Bind the client to your application

Your application must already be registered in the portal, **active** and
**enabled**. A portal administrator with `rbac:write` and `rbac:roles:write` binds the
client and grants scopes:

```http
PUT /api/v1/admin/platform/applications/alerts/identities/alerts-platform
Content-Type: application/json

{
  "subject": "<Keycloak ID of service-account-alerts-platform>",
  "scopes": ["identity:read", "notifications:write", "notifications:read"],
  "enabled": true,
  "reason": "CHG-1234: Alerts backend sends notifications"
}
```

- A client can be bound to only one application, and the binding can't be moved.
- To revoke, send the same request with `"enabled": false` (or empty `scopes`). The
  next request fails; nothing is cached.
- Every change and its reason is audited. The registry never stores your secret.

The administrator can list bindings with
`GET /api/v1/admin/platform/applications/{clientId}/identities`.

## 4. Getting a token

Go backends can skip to [section 10](#10-go-client): the Go client handles tokens,
timeouts, retries and errors.

Request a token from Keycloak with the client-credentials grant, from your backend
only:

```bash
curl -s https://auth.health.go.ug/realms/MoH/protocol/openid-connect/token \
  -d grant_type=client_credentials \
  -d client_id=alerts-platform \
  --data-urlencode client_secret@/run/secrets/alerts_platform_secret \
  -d 'scope=identity:read notifications:write notifications:read'
```

- **Cache the token** and reuse it until about 30 seconds before `expires_in` runs
  out; don't request one per call.
- **Use the public issuer.** Tokens must carry exactly the portal's issuer
  (`<KEYCLOAK_EXTERNAL_URL>/realms/<realm>`). If you reach Keycloak through an internal
  address, Keycloak must run with a fixed public hostname (`KC_HOSTNAME`).
- **Keep the secret out of browsers, logs and URLs.** Rotate it in Keycloak.

### Which scopes you actually get

Your **effective scopes** are the scopes in the token *and* granted in the binding.
A scope in the token but not granted, or granted but not requested, is not usable.
`GET /platform/identity` shows the result.

## 5. Endpoints

All responses use the portal's standard envelope:

```json
{ "success": true, "data": { … }, "meta": { "requestId": "…" } }
```

Errors:

```json
{ "success": false, "error": { "code": "APPLICATION_ACCESS_DENIED", "message": "application access denied" }, "meta": { "requestId": "…" } }
```

Log the `requestId`; the portal's logs and audits use the same value.

### 5.1 `GET /platform/identity`

Checks your setup end to end. Call it at startup or from a health check.

```bash
curl -s -H "Authorization: Bearer $TOKEN" https://portals.health.go.ug/api/v1/platform/identity
```

```json
{
  "success": true,
  "data": {
    "applicationId": "alerts",
    "clientId": "alerts-platform",
    "subject": "6f0c…",
    "scopes": ["identity:read", "notifications:read", "notifications:write"]
  }
}
```

### 5.2 `GET /platform/readiness`

`200` with `"ready": true` when the portal core and every enabled background worker
are healthy; `503` with the same body shape and `"ready": false` otherwise.

```json
{ "success": true, "data": { "ready": true, "workers": [ { "name": "notification-email", "healthy": true, "lastSeen": "2026-11-28T09:00:00Z" }, { "name": "email-outbox", "healthy": true, "lastSeen": "2026-11-28T09:00:00Z" } ] } }
```

### 5.3 `POST /platform/notifications`

Queues one email notification. Requests are idempotent: send an
`Idempotency-Key` header, unique per notification (1–128 characters, starting with a
letter or digit, then letters, digits, `.`, `_`, `:` or `-`). Reusing the key returns
the original notification instead of sending a second one.

```bash
curl -s -X POST https://portals.health.go.ug/api/v1/platform/notifications \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -H "Idempotency-Key: alert-2026-0042-notify-dho" \
  -d '{"title":"New alert in Gulu","message":"A new suspected case was reported.","recipient":{"email":"dho@example.org","name":"District Health Officer"}}'
```

| Field | Rules |
| --- | --- |
| `title` | Required, at most 200 characters, no line breaks |
| `message` | Required, at most 10,000 characters |
| `recipient.email` | Required, one plain address (no display name), at most 254 characters |
| `recipient.name` | Optional, at most 200 characters, no line breaks |

The request body may be at most 16 KiB.

Responses:

| Status | Meaning |
| --- | --- |
| `202` | Accepted and queued. `Location` points to `/api/v1/platform/notifications/{id}` |
| `200` | Same `Idempotency-Key` and same body as an earlier request; `"replayed": true` and the original notification |
| `409 IDEMPOTENCY_CONFLICT` | Same key, different body |
| `429 APPLICATION_QUOTA_EXCEEDED` | More than 60 notifications from your application in the last minute. Wait for `Retry-After` (seconds) |

The response body is the notification status (next section).

The recipient's notification settings apply. Someone who turned email off gets
no email (the notification's status is `CANCELLED`), and an email to someone
inside their quiet hours waits until the quiet hours end. The notification also
shows in the recipient's portal bell when their account can open your
application.

Don't put patient-identifiable or other sensitive content in notifications; they
travel as email.

### 5.4 `GET /platform/notifications/{id}`

Returns the status of a notification your application sent. Another application's
IDs return `404`.

```json
{
  "success": true,
  "data": {
    "id": "0b6f…",
    "applicationId": "alerts",
    "channel": "email",
    "status": "PENDING",
    "dispatchStatus": "PENDING",
    "dispatchAttempts": 0,
    "deliveryAttempts": 0,
    "createdAt": "2026-11-28T09:00:00Z",
    "replayed": false
  }
}
```

| Field | Meaning |
| --- | --- |
| `dispatchStatus` | The portal's delivery queue: `PENDING`, `PROCESSING`, `RETRY`, `SENT` (handed to the email outbox), `FAILED` or `CANCELLED` |
| `status` | Overall: the same as `dispatchStatus` until it is `SENT`, then the email outbox's status (for example `PENDING` or `SENT`) |
| `dispatchAttempts` / `deliveryAttempts` | Attempts by the delivery queue (up to 5) and by the email outbox |
| `EXPIRED` | Either status, when the delivery record no longer exists (for example after retention clean-up) |

Poll sparingly (for example with backoff, up to a few minutes); delivery is
asynchronous.

### 5.5 `GET /platform/applications/{clientId}/access`

Asks the portal, at the moment of a sensitive operation, whether a signed-in user
still has access to your application and with which roles and permissions. This
enforces portal-side suspension and role changes immediately, without waiting for
the user's tokens to expire.

Send the **user's** access token, not your machine token:

```bash
curl -s -H "Authorization: Bearer $USER_ACCESS_TOKEN" \
  https://portals.health.go.ug/api/v1/platform/applications/alerts/access
```

```json
{
  "success": true,
  "data": {
    "applicationId": "alerts",
    "subject": "ab96ef82-…",
    "roles": ["alerts_access"],
    "permissions": ["alerts:read"],
    "activeContextId": "4b1d…",
    "healthContexts": [
      {
        "id": "4b1d…",
        "code": "KLA",
        "name": "Kampala",
        "type": "DISTRICT",
        "scopeMode": "NODE_AND_DESCENDANTS",
        "isDefault": true,
        "isActive": true,
        "aliases": [{ "namespace": "dhis2", "externalId": "aXmBzv61LbM" }]
      }
    ]
  }
}
```

`healthContexts` are the user's **work areas**, the places and units the portal
says they work in (assigned directly or through their groups), so you can show
each person the data for their area the way the portal does. `scopeMode` is
`NODE_ONLY` (this area only) or `NODE_AND_DESCENDANTS` (this area and everything
within it). `aliases` are the area's IDs in other systems, such as DHIS2 org
units; ask the portal operator which namespaces are kept. `activeContextId` is
the area the user chose to work in now. If the portal can't read work areas,
the call fails with `503` instead of returning none, so never treat an error as
"no area".

The token must be active, carry the platform audience and `identity:read` in its
scope, and have been issued to your application's interactive client (`{clientId}`).
A hosted module that signs in with its own public browser client may send that
client's token instead, when the application's active manifest declares it as
`launch.config.keycloakClientId` (`launch.mode: microfrontend`) and it is not
another registered application's client. A phone app sends the token of its public
client when the active manifest lists that client under `spec.mobile.clients` (see
[Mobile apps](../platform-identity.md#mobile-apps-v1)). Roles still come from `{clientId}`'s
client roles in the token. Configure that client's scope mappers to include a non-empty `sub` and the user's
roles. Machine tokens (`service-account-*`), unknown, inactive or unassigned users
are refused with `403`. A realm-wide administrator role does not bypass your
application's access roles.

Treat this as an authorization check, not a login or token exchange, and never
expose it through your own API as an unauthenticated proxy.

#### Is this record within the user's area?

To check one record, ask about its area rather than working out the hierarchy
yourself. A district officer is allowed the facilities within their district,
and the portal keeps that hierarchy:

```bash
curl -s -H "Authorization: Bearer $USER_ACCESS_TOKEN" \
  "https://portals.health.go.ug/api/v1/platform/applications/clims/access/context?namespace=dhis2&externalId=XYZ123"
```

```json
{
  "success": true,
  "data": {
    "allowed": true,
    "context": { "id": "9c2e…", "code": "MULAGO", "name": "Mulago NRH", "type": "FACILITY" },
    "grantedBy": { "id": "4b1d…", "code": "KLA", "name": "Kampala", "type": "DISTRICT" },
    "scopeMode": "NODE_AND_DESCENDANTS"
  }
}
```

Name the area by `contextId`, or by `namespace` and `externalId`. The rules for
the token are the same as for the access decision, and the user must have
access to your application. When the area is outside the user's work areas,
`allowed` is `false` and `reason` says why. `404 CONTEXT_NOT_FOUND` means no area
has that ID: treat it as not allowed.

### 5.6 `POST /platform/audit-events`

Records your application's audit events in the portal's audit log, so
administrators see what happened in every connected system in one place: the
portal's **Audit** app, next to the portal's own events. Send security and
business actions (sign-ins, approvals, role or permission changes, exports,
deletions), not page views.

Send 1–100 events per request. The portal records every event under your
application, taken from your token: an event can't claim to come from another
system. It stores the action as `<application>.<action>`, so `requisition.approved`
from CLIMS appears as `clims.requisition.approved`.

```bash
curl -s -X POST https://portals.health.go.ug/api/v1/platform/audit-events \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"events":[{"id":"req-42:approved","action":"requisition.approved","occurredAt":"2026-12-28T09:30:00Z","outcome":"success",
       "actor":{"userId":"6f1c2a4e-8b3d-4c5e-9f7a-1b2c3d4e5f60","username":"jdoe","ip":"196.43.0.10"},
       "resource":{"type":"requisition","id":"REQ-42"},"metadata":{"facility":"Gulu RRH"}}]}'
```

| Field | Rules |
| --- | --- |
| `id` | Required. Your own unique ID for the event: 1–128 characters, starting with a letter or digit, then letters, digits, `.`, `_`, `:` or `-` |
| `action` | Required. Two to six dot-separated lowercase words (letters, digits, `_`), at most 120 characters, for example `user.role_granted` |
| `occurredAt` | Required. RFC 3339 time, at most 7 days ago and at most 5 minutes ahead. The Audit app shows the event at this time |
| `outcome` | Required. `success` or `failure` (the Audit app's Outcome filter) |
| `actor.userId` | Optional. The person's Keycloak user ID (the `sub` claim). Links the event to their portal account when they have one |
| `actor.username` | Optional, at most 100 characters. Shown when the person has no portal account. An `actor` needs `userId` or `username`; leave `actor` out for actions your application took by itself |
| `actor.ip` | Optional. The address the person used |
| `resource.type` / `resource.id` | Optional. What the action was done to: a lowercase type (`a-z`, digits, `_ . -`, at most 64) and an ID of at most 200 characters |
| `metadata` | Optional. A JSON object of at most 4 KB, shown as the event's details |

The request body may be at most 1 MiB. Never put passwords, tokens or
patient-identifiable data in an event.

Resending is safe. An event the portal already has with the same `id` and
content is reported `replayed` and not stored again, so retry a failed batch
unchanged. The batch is stored whole or not at all.

Responses:

| Status | Meaning |
| --- | --- |
| `202` | At least one event was recorded. `data.events` lists each event as `recorded` or `replayed` |
| `200` | Every event was already recorded with the same content |
| `400 INVALID_REQUEST` | An event is invalid or appears twice; nothing was stored |
| `409 IDEMPOTENCY_CONFLICT` | An `id` was used before with different content; nothing was stored |
| `429 APPLICATION_QUOTA_EXCEEDED` | More than 600 new events from your application in the last minute. Wait for `Retry-After` (seconds) |

Send events in the background, from a queue or outbox, and never make a user's
action wait for the portal or fail because it is unreachable.

### 5.7 `PUT /platform/tasks/{id}`

Puts work waiting for a person on their portal Home: "Approve requisition
REQ-42", "Review the March DQA flags". People then see what every system is
waiting for in one place, and open the task in your application from there.

`{id}` is your own task ID (1–128 characters, starting with a letter or digit,
then letters, digits, `.`, `_`, `:` or `-`). Send the same ID again to change the
task, and set `status` to `done` or `cancelled` to take it off the person's list.
The portal records the task under your application, taken from your token.

```bash
curl -s -X PUT https://portals.health.go.ug/api/v1/platform/tasks/req-42:approve \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"assignee":{"userId":"6f1c2a4e-8b3d-4c5e-9f7a-1b2c3d4e5f60"},"title":"Approve requisition REQ-42",
       "url":"https://clims.health.go.ug/requisitions/42","priority":"high","status":"open",
       "dueAt":"2026-12-30T17:00:00Z","updatedAt":"2026-12-28T09:30:00Z"}'
```

| Field | Rules |
| --- | --- |
| `assignee.userId` | Required. The person's Keycloak user ID (the `sub` claim). One person per task; send the task again with another ID to reassign it |
| `title` | Required, at most 200 characters, no line breaks |
| `description` | Optional, at most 1,000 characters |
| `url` | Required. An HTTPS link that opens the task in your application. It must be on your application's registered launch address (same scheme and host), or the request fails with `400 TASK_URL_NOT_ALLOWED` |
| `priority` | `normal` (default) or `high`. High-priority tasks are listed first |
| `status` | Required. `open`, `done` or `cancelled` |
| `dueAt` | Optional RFC 3339 deadline. Open tasks are listed by it after priority |
| `updatedAt` | Required. When your application last changed the task (RFC 3339, at most 5 minutes ahead) |

The request body may be at most 16 KiB. Don't put patient-identifiable data in
a task: the title and description are shown on the portal.

Updates can arrive out of order when you retry. The portal keeps the update with
the latest `updatedAt` and ignores an older one, answering `"stale": true`, so a
late retry can't reopen a task that was already done.

Responses:

| Status | Meaning |
| --- | --- |
| `201` | The task was created |
| `200` | The task was updated, or the update was older than the stored one (`"stale": true`) |
| `400 TASK_URL_NOT_ALLOWED` | The link isn't on your application's registered address |
| `429 APPLICATION_QUOTA_EXCEEDED` | More than 600 task writes from your application in the last minute. Wait for `Retry-After` (seconds) |

People see their open tasks, and those done in the last 30 days, through
`GET /api/v1/tasks/me` in the portal. A task from an application that is
suspended or disabled leaves their list until it is active again.

### 5.8 `PUT /platform/access-requests/{id}` and `GET /platform/access-requests/{id}`

When someone opens your application without the role they need, ask for it
from where they are instead of sending them to find the portal. The request
joins those people make in the portal (**Settings → Access requests**): the
people who review access are told, and approving it gives the person the role
in Keycloak. The person is told the decision in their bell and by email.

`{id}` is your own request ID (same rules as task IDs). The role must be one of
your application's roles that people can be given; you can't ask for another
system's roles.

```bash
curl -s -X PUT https://portals.health.go.ug/api/v1/platform/access-requests/user-6f1c:clims_lab \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"userId":"6f1c2a4e-8b3d-4c5e-9f7a-1b2c3d4e5f60","role":"clims_lab","reason":"Runs the lab bench at Mulago"}'
```

| Field | Rules |
| --- | --- |
| `userId` | Required. The person's Keycloak user ID (the `sub` claim of their token) |
| `role` | Required. One of your application's roles |
| `reason` | Optional, at most 500 characters. Shown to reviewers; ask the person for it |

The answer carries `status` (`pending`, `approved`, `rejected` or `cancelled`)
and `portalUrl`, where the person can follow their requests. Filing the same ID
with the same content again returns the first request, so retries are safe.
Read the decision later with `GET /platform/access-requests/{id}`; another
application's request answers 404.

Responses:

| Status | Meaning |
| --- | --- |
| `201` | The request was filed |
| `200` | The same request was filed before |
| `400 ROLE_NOT_REQUESTABLE` | The role isn't one of your application's roles that can be requested |
| `404 USER_NOT_FOUND` | No account with this user ID |
| `409 ROLE_ALREADY_HELD` | The person already has the role. Their next sign-in carries it |
| `409 ACCESS_REQUEST_PENDING` | The person is already waiting for this role (asked in the portal, or under another ID) |
| `409 IDEMPOTENCY_CONFLICT` | The ID was used for a different request |
| `429 APPLICATION_QUOTA_EXCEEDED` | More than 60 new requests from your application in the last minute |

Only file a request when the person asks for it, not on every refused page.

### 5.9 `POST /platform/notifications/broadcast`

Tell many people at once: everyone who holds one of your roles, a list of
people, or both. Only people who can open your application, with enabled
accounts, are reached; anyone else in the list is counted as `skipped`.

```bash
curl -s -X POST https://portals.health.go.ug/api/v1/platform/notifications/broadcast \
  -H "Authorization: Bearer $TOKEN" \
  -H "Idempotency-Key: lab-closure-2026-12-28" \
  -H "Content-Type: application/json" \
  -d '{"title":"Lab closed","message":"Send samples to the regional lab until Monday.",
       "channels":["in_app","email","sms"],
       "audience":{"roles":["clims_lab"],"userIds":["6f1c2a4e-8b3d-4c5e-9f7a-1b2c3d4e5f60"]}}'
```

| Field | Rules |
| --- | --- |
| `title` | Required, at most 200 characters |
| `message` | Required, at most 2000 characters |
| `channels` | One or more of `in_app` (the portal bell), `email`, `sms` |
| `audience.roles` | Your application's own roles, at most 20 |
| `audience.userIds` | Keycloak user IDs, at most 500 |

Email skips people who turned email off in their notification settings, and
waits until the end of their quiet hours when it would arrive inside them. SMS
reaches only people who turned SMS on and gave a phone number (a confirmed one,
when the portal requires it); it carries the
title and message, cut to 459 characters (three messages). At most 500 people
are reached per broadcast and 20 broadcasts per application per hour. The
answer counts who was reached on each channel. The `Idempotency-Key` works as
for single notifications.

| Status | Meaning |
| --- | --- |
| `202` | Queued |
| `200` | The same key and body were accepted before (`replayed: true`) |
| `400 UNKNOWN_ROLE` | A role isn't one of your application's enabled roles |
| `400 AUDIENCE_TOO_LARGE` | More than 500 people; split by role or list |
| `400 CHANNEL_UNAVAILABLE` | `sms` was asked for, and this portal sends no SMS |
| `409 IDEMPOTENCY_CONFLICT` | The key was used for a different broadcast |
| `429 APPLICATION_QUOTA_EXCEEDED` | More than 20 broadcasts in the last hour |

### 5.10 `GET /platform/users/{id}` and `GET /platform/users?search=`

Show a person's name the way the portal does, without keeping your own copy.
Only people who can open your application are returned; anyone else answers
`404 USER_NOT_FOUND`, as if they did not exist.

```json
{
  "id": "6f1c2a4e-8b3d-4c5e-9f7a-1b2c3d4e5f60",
  "username": "gnakato",
  "firstName": "Grace",
  "lastName": "Nakato",
  "displayName": "Grace Nakato",
  "email": "grace.nakato@health.go.ug",
  "enabled": true
}
```

`GET /platform/users?search=nakato&limit=20` searches by username, name or
email (2–100 characters, `limit` 1–50) among the same people. Matches come from
the first 100 accounts the directory finds for the text, so search for
something specific. Cache names for a few minutes rather than asking on every
page.

### 5.11 `PUT /platform/status`

Tell people your application is having trouble before they click into it.
`degraded` and `down` show a tag on your tile in the portal, with your message;
`operational` shows nothing.

```bash
curl -s -X PUT https://portals.health.go.ug/api/v1/platform/status \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"status":"degraded","message":"Results are delayed by about an hour"}'
```

`status` is `operational`, `degraded` or `down`; `message` is at most 280
characters. Report at least every five minutes, from a job that checks your
real dependencies (database, queues). A report older than 15 minutes counts as
`unknown` and the tag disappears, so an application that stops reporting is
not shown as down by mistake, and not shown as working either.

### 5.12 Portal events: `/platform/events/subscription`

Instead of asking the portal again and again whether someone was disabled or
lost a role, let the portal tell you. Subscribe once:

```bash
curl -s -X PUT https://portals.health.go.ug/api/v1/platform/events/subscription \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"url":"https://clims.health.go.ug/portal/events","events":["user.disabled","user.deleted","user.access_changed"]}'
```

The answer (`201`) carries `secret`. It is shown only now, and again when you
send `"rotateSecret": true`; store it like a password. The portal does not
store it either: it derives it again from its own key for each delivery. The callback must be an
HTTPS link on your application's registered launch address that resolves to a
public address (`400 CALLBACK_URL_NOT_ALLOWED` otherwise).

| Event | Sent to | `data` |
| --- | --- | --- |
| `user.disabled` | Every application the person can open | `userId` |
| `user.enabled` | Every application the person can open | `userId` |
| `user.deleted` | Every application the person could open | `userId` |
| `user.access_changed` | The application whose roles changed, directly or through a portal group | `userId`, `addedRoles`, `removedRoles`; `groupId` when the change came through a group |
| `announcement.published` | Every subscribed application for an announcement to all users; only the named applications for one to specific systems | `announcementId`, `title`, `summary`, `level`, `publishedAt`; `linkUrl` and `expiresAt` when set |

Each event is a `POST` to your URL:

```http
POST /portal/events HTTP/1.1
Content-Type: application/json
X-Portal-Event-Id: 1f0e…
X-Portal-Event-Type: user.disabled
X-Portal-Signature: t=1767000000,v1=5d2c…

{"id":"1f0e…","type":"user.disabled","occurredAt":"2026-12-28T12:00:00Z","data":{"userId":"6f1c…"}}
```

Check the signature before trusting the body: compute HMAC-SHA256 of
`<t>.<raw body>` with the secret, compare it with `v1` in constant time, and
refuse a `t` more than five minutes old. The Go client's `client.VerifyEvent`
does all three. Answer `2xx` once you have handled the event; anything else is
retried after 30 seconds, then with growing gaps up to an hour, 10 attempts in
all. Events can arrive more than once and out of order, so handle each
`X-Portal-Event-Id` once and treat an event as a prompt to re-read (for
example `GET /platform/applications/{clientId}/access` on the person's next
request), not as the whole truth.

`GET /platform/events/deliveries` lists your 50 latest deliveries with their
status (`pending`, `delivered`, or `failed` after 10 attempts) and last error.
`DELETE /platform/events/subscription` stops events and drops undelivered ones.

A group change sends one `user.access_changed` per person: joining or leaving
a group lists the group's roles in your application, and adding or removing a
role on a group is sent to each of its members. The roles listed are what the
group gave or took; the person may still hold a removed role directly, so
re-read access rather than removing it yourself.

`announcement.published` is sent within about a minute of an announcement
going live. Announcements to particular people, roles, groups or work areas
send none, so their content is not shared with systems outside the audience.

If the portal has no event signing key configured, subscribing answers
`503 EVENTS_UNAVAILABLE`.

## 6. Errors

| Status | Code | Meaning | What to do |
| --- | --- | --- | --- |
| `400` | `INVALID_REQUEST` | Malformed body, path or `Idempotency-Key` | Fix the request; don't retry unchanged |
| `401` | `INVALID_IDENTITY` | Missing, expired or inactive token; wrong issuer or audience | Get a new token once; if it persists, check the client's audience mapper and issuer |
| `403` | `APPLICATION_ACCESS_DENIED` | Not bound, binding disabled, scope not effective, application not active and enabled, or the user has no access | Don't retry; check the binding and scopes with `GET /platform/identity`, or treat the user as denied |
| `404` | `NOT_FOUND` | Unknown resource, or one that belongs to another application | Don't retry |
| `409` | `IDEMPOTENCY_CONFLICT` | Key or audit event ID reused with a different body | Use a new key or ID for a new notification or event |
| `429` | `APPLICATION_QUOTA_EXCEEDED` | Notification, broadcast, audit event, task or access request quota exceeded | Wait for `Retry-After` |
| `503` | `PLATFORM_UNAVAILABLE` | Introspection or a portal dependency unavailable, or platform auth not configured | Retry with backoff for reads and idempotent writes; fail closed for authorization |
| `500` | `PLATFORM_ERROR` | Unexpected portal error | Retry with backoff a few times; report the `requestId` |

The platform routes also share a per-IP rate limit (120 requests per minute); keep
tokens cached and avoid tight polling loops.

## 7. Calling the portal well

- **Timeouts:** set a connect and total timeout on every call (for example 2 s and
  10 s). Never wait indefinitely.
- **Retries:** retry only `503`, `500` and network errors, and only for `GET` or for
  `POST /platform/notifications` with the same `Idempotency-Key`, or
  `POST /platform/audit-events` with the same events,
  `PUT /platform/tasks/{id}`, or `PUT /platform/access-requests/{id}`. Use exponential
  backoff with jitter, a few attempts at most.
- **Fail closed:** if an access decision can't be obtained, refuse the operation.
- **Don't follow redirects** to other hosts with your token.
- **Network:** the portal must be resolvable and reachable from your backend over
  HTTPS, and your backend must reach Keycloak. Check DNS from the server that runs
  your backend early: internal DNS often holds only some `health.go.ug` names.
- **Logs:** never log tokens or secrets. Log the `requestId` and the HTTP status.

## 8. Versioning and compatibility

- The platform API is versioned in the path (`/api/v1`).
- Within `v1` the portal makes **additive changes only**: new endpoints, new optional
  request fields, new response fields. Ignore response fields you don't know.
- Removing or renaming a field or endpoint, adding a required input, or changing a
  type or meaning is a breaking change. It ships as `v2` alongside `v1`, with a
  deprecation period announced to every application owner before `v1` is removed.
- New capabilities get new scopes; an existing scope never silently gains broader
  meaning.
- The contract's `info.version` follows semantic versioning (`1.x.y` for `/api/v1`).
  CI fails a portal change that would break clients of the current contract. The full
  policy is in the
  [contract README](../../backend/core/platform/contract/README.md).

### Adding a scope

A new capability is a routine, reviewed change in one pull request:

1. **Catalogue:** add the scope to `backend/internal/features/platform/scopes.json` with
   a `resource:action` name, a description of exactly what it allows, the token types
   that carry it and its endpoints. The backend refuses to start with an invalid
   catalogue.
2. **Endpoint:** protect each new route with `requireScope(...)`. The tests fail until
   every platform route is listed under a scope, every listed endpoint exists, and
   each machine endpoint refuses callers without its scope.
3. **Contract:** regenerate OpenAPI (`make contracts-generate`); the platform contract
   gains the endpoint as an additive change.
4. **Docs:** add the scope to the table above and document the endpoint in section 5.
5. **Keycloak, after deploying:** run `reconcile-platform-scopes.py --apply` in each
   environment, then grant the scope to the machine clients that need it (attach it
   with `--client` and add it to their portal binding).

## 9. Checklist for a new backend

- [ ] Application registered in the portal, active and enabled
- [ ] Portal has `PLATFORM_AUTH_CLIENT_ID` and its secret configured (`GET /platform/identity` doesn't return 503)
- [ ] Machine client `<app>-<purpose>` created with service accounts only, capability scopes and the platform audience mapper
- [ ] Client bound to the application with only the scopes it needs, and a reason
- [ ] Backend caches tokens, sets timeouts, retries only safe calls, and fails closed
- [ ] `GET /platform/identity` returns your application, client and expected scopes
- [ ] For access decisions: your interactive client's tokens carry the platform audience, `identity:read`, `sub` and roles
- [ ] For notifications: idempotency keys are unique per notification and content is not sensitive
- [ ] For audit events: an agreed list of actions, unique event IDs, sent in the background, no sensitive data
- [ ] For tasks: task links on the registered launch address, closed when the work is done, no sensitive data
- [ ] For access requests: filed only when the person asks, with their reason, and only for your own roles
- [ ] `moh-sso platform conformance` passes against the target portal with your client
- [ ] Secrets stored in your secret mechanism and rotation agreed

## 10. Go client

For a step-by-step integration in another repository, including startup checks,
user authorization, notifications and deployment verification, follow
[Connect another backend with the platform client](platform-client.md).

Go backends don't need to implement sections 4 to 7 themselves. The standard-library-only
package `github.com/mohuganda/moh-sso-dashboard/backend/core/platform/client` does it:

```go
import platform "github.com/mohuganda/moh-sso-dashboard/backend/core/platform/client"

portal, err := platform.New(platform.Config{
	PortalURL: "https://portals.health.go.ug",
	Tokens: &platform.ClientCredentials{
		TokenURL:     "https://auth.health.go.ug/realms/MoH/protocol/openid-connect/token",
		ClientID:     "alerts-platform",
		ClientSecret: os.Getenv("ALERTS_PLATFORM_SECRET"),
		Scopes:       []string{"identity:read", "notifications:write", "notifications:read"},
	},
})

id, err := portal.Identity(ctx)                                   // check the setup at startup
status, err := portal.Notify(ctx, "alert-2026-0042:dho", platform.Notification{…})
access, err := portal.Access(ctx, userAccessToken, "alerts")      // fail closed on error
result, err := portal.RecordAudit(ctx, platform.AuditEvent{       // needs audit:write
	ID: "alert-2026-0042:closed", Action: "alert.closed", OccurredAt: time.Now(),
	Outcome: platform.AuditSuccess, Actor: &platform.AuditActor{UserID: userID},
})
task, err := portal.PutTask(ctx, platform.Task{                    // needs tasks:write
	ID: "req-42:approve", AssigneeUserID: userID, Title: "Approve requisition REQ-42",
	URL: "https://clims.health.go.ug/requisitions/42", Status: platform.TaskOpen, UpdatedAt: changedAt,
})
```

What it does for you:

| Concern | Behaviour |
| --- | --- |
| Tokens | Client-credentials tokens cached until 30 seconds before expiry; concurrent callers share one request; a token the portal rejects is replaced once. `Access` sends the user's token and never the machine token |
| Timeouts | Every attempt is bounded (`Config.Timeout`, default 10 s) |
| Retries | Only GETs, `Notify` (same idempotency key) and `RecordAudit` (same events), `PutTask`, `RequestRole` and `CheckContext` are retried, on network errors, 5xx and 429 with `Retry-After` of 10 s or less; exponential backoff with jitter; `Config.MaxAttempts` (default 3) |
| Safety | HTTPS only (HTTP to loopback for tests); redirects are not followed; responses over 1 MiB are refused; notifications and audit events are validated before sending |
| Errors | `*Error` with `Status`, `Code`, `Message`, `RequestID` and `RetryAfter`, matching `ErrInvalid`, `ErrUnauthorized`, `ErrForbidden`, `ErrNotFound`, `ErrConflict`, `ErrRateLimited`, `ErrUnavailable`, `ErrUnexpected` or `ErrToken` with `errors.Is` |

`Readiness` returns `Ready: false` without an error when the portal answers 503 with a
readiness body. A token obtained elsewhere can be passed as
`platform.StaticToken(token)`, or any type implementing `TokenSource`.

Backends in other languages can generate a client from the platform contract and
follow sections 4 to 7.

## 11. Checking your integration: the conformance suite

The conformance suite (`backend/core/platform/conformance`, standard library only)
checks a portal's platform API the way your backend will use it, and reports each check
as pass, fail or skip:

| Area | Checks |
| --- | --- |
| Authentication | No token, a cookie without a token, an unverifiable token, a token without the platform audience or from another issuer (`401` with a `Bearer` challenge), a client with no binding (`403`) |
| Identity and scopes | Your client's application, client ID and effective scopes; a token without a scope sees it removed and is refused where it is needed |
| Readiness and access | Readiness shape; machine tokens refused by the access decision; a user's token answered |
| Notifications | Validation, queueing and replay with the same key, key conflict, status, unknown ID (only with a test recipient, and only where the portal serves notifications) |
| Revocation | Disabling the binding or suspending the application refuses the next request (portal CI only) |

Every check that passes over raw HTTP is repeated with the Go client. A check whose
input you didn't provide is skipped with the reason, never passed.

**Run it against your environment** with your own machine client, for example after
binding it (section 3.3) and before going live:

```sh
export PLATFORM_CLIENT_SECRET=...      # your client's secret; never a flag
cd backend
go run ./cmd/cli platform conformance \
  --portal https://portals.health.go.ug \
  --token-url https://auth.health.go.ug/realms/MoH/protocol/openid-connect/token \
  --client-id alerts-platform --application alerts \
  --scopes identity:read,notifications:read,notifications:write
```

It sends no notification unless you pass `--notification-recipient` with a test mailbox.
Optional tokens for the negative checks are read from `PLATFORM_NARROW_TOKEN`,
`PLATFORM_UNBOUND_TOKEN`, `PLATFORM_WRONG_AUDIENCE_TOKEN`, `PLATFORM_WRONG_ISSUER_TOKEN`
and `PLATFORM_USER_TOKEN`. Add `--json` for a machine-readable report. The command exits
non-zero when a check fails. Teams in other languages can run the same command against
the portal to confirm their Keycloak client and binding before testing their own code.

**In the portal's CI**, the *Platform API conformance* workflow runs the full suite,
including revocation and notification checks, against Keycloak and a full-profile
portal with local SMTP capture. A separate Go-client test verifies delivery through
both workers, the captured email content, and replay without duplicate queueing.
The stack is started by
`infra/scripts/test-platform-conformance.sh` (stack in
`infra/compose/platform-conformance`). Run the script locally with Docker and Go to
reproduce a failure; `KEEP_STACK=1` leaves the stack running.

## Related

- [Application identity and authorization contract](../platform-identity.md)
- [Onboarding a client application](client-onboarding.md)
- [Identity-sync contract](identity-sync-contract.md)
