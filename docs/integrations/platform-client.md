# Connect another backend with the platform client

Use this guide when an independently deployed backend needs the portal's shared
identity, current application access, readiness, or email-notification services.
The Go client lives in
[`backend/core/platform/client`](../../backend/core/platform/client/client.go).
It calls supported HTTP endpoints; your backend keeps its own database, business
rules, and deployment.

For endpoint schemas and server configuration, use the
[Platform API reference](platform-api.md). This guide walks through consuming
that API from another repository.

## 1. Choose the connection you need

| Connection | What you implement | Credentials |
| --- | --- | --- |
| Your backend calls portal shared services | The platform client described here | Your backend's machine client, bound to its registered application |
| A person opens your application from the portal | Your application's OIDC authorization-code flow and session management | Its separate interactive Keycloak client and the person's tokens |
| The portal lists, links, or revokes accounts in your backend | The [identity-sync contract and adapter](identity-sync-adapter.md) | The portal's identity-sync client, with your backend as its audience |
| A hosted frontend calls your backend | An authenticated application API and, where needed, a reverse-proxy route | User authentication; machine secrets remain on the backend |

These connections can coexist. Installing the platform client does not register
an application, implement OIDC login, add a launcher tile, proxy your business
API, or implement the identity-sync endpoints the portal calls.

```mermaid
sequenceDiagram
    participant Browser
    participant App as Your backend
    participant KC as Keycloak
    participant Portal as Portal platform API
    Browser->>App: Authenticated application request
    App->>Portal: Access(user access token, application ID)
    Portal-->>App: Current subject, roles and permissions
    App->>App: Check local account and business/data policy
    App->>KC: Client credentials (cached by the client)
    KC-->>App: Machine access token
    App->>Portal: Notify(machine token, stable event key)
    Portal-->>App: Accepted notification ID
```

The access decision uses the user's token. Machine credentials are used for the
shared-service calls, not to impersonate the user.

## 2. Agree the identifiers and configure the portal

This example uses an application named `alerts`; replace it consistently with
your application's registered client ID.

| Value | Example | Owner |
| --- | --- | --- |
| Registered application / interactive client ID | `alerts` | Application and portal teams |
| Machine client ID | `alerts-platform` | Identity administrator |
| Portal origin | `https://portal.example.org` | Portal operator |
| Realm issuer | `https://sso.example.org/realms/moh-test` | Identity administrator |
| Token URL | `<issuer>/protocol/openid-connect/token` | Issuer discovery / identity administrator |
| Platform audience | `moh-platform-api`, unless the operator configured another value | Portal operator |
| Machine subject | Keycloak's ID for `service-account-alerts-platform` | Identity administrator |

Use values from the same environment. For containers, the portal and token URLs
must be reachable from the backend container; its `localhost` is not the host
machine. Keep the public issuer stable when using internal network addresses.

Before writing the integration:

1. Follow the [onboarding handbook](../platform-onboarding.md) to register,
   validate, approve, activate, and enable `alerts`, and configure its roles and
   access. An enabled Keycloak client alone is insufficient.
2. The portal operator configures the dedicated introspection client through
   `PLATFORM_AUTH_CLIENT_ID` and `PLATFORM_AUTH_CLIENT_SECRET` (or its `_FILE`
   form), and the expected `PLATFORM_AUTH_AUDIENCE`. Without the introspection
   credentials, the platform endpoints return 503.
3. Create `alerts-platform` as a confidential Keycloak client with service
   accounts enabled, interactive/password flows disabled, and no administrator
   roles. Configure the platform audience and the required capability scopes.
   Preserve the `basic` and `profile` scopes, or equivalent mappers, so the
   service-account subject and preferred username are available to introspection.
4. An administrator with `rbac:write` and `rbac:roles:write` binds the machine
   identity to `alerts`. The subject is the service-account **user UUID**, not
   the client ID or the client object's UUID.

```http
PUT /api/v1/admin/platform/applications/alerts/identities/alerts-platform
Content-Type: application/json

{
  "subject": "<service-account-user-uuid>",
  "scopes": ["identity:read", "notifications:write", "notifications:read"],
  "enabled": true,
  "reason": "CHG-1234: approve Alerts backend shared services"
}
```

Send this through an approved admin API session. Your application backend does
not need the administrator's credentials. Configure Keycloak scopes as described
in [the API setup instructions](platform-api.md#3-before-your-first-call).
Effective machine scopes are the intersection of the scopes in the token and
those granted by this binding. A binding cannot be moved to another application.

For user access decisions, configure the interactive `alerts` client separately:
its user access tokens need the platform audience, `identity:read`, the subject,
and the application's roles. Do not use an ID token or the machine token for
`Access`.

## 3. Install the Go package in your backend repository

The module is `github.com/mohuganda/moh-sso-dashboard/backend/core`; import its
`platform/client` package. Match the module's Go toolchain requirement (currently
Go 1.25.4 in the checked-in `go.mod`).

From your own Go module, select a reviewed release or commit that includes this
package, replacing the placeholder below:

```sh
go get github.com/mohuganda/moh-sso-dashboard/backend/core@<approved-tag-or-commit>
go list github.com/mohuganda/moh-sso-dashboard/backend/core/platform/client
go doc github.com/mohuganda/moh-sso-dashboard/backend/core/platform/client.Config
```

The repository's `backend/core/v0.1.0` tag does **not** contain
`platform/client`; the [core changelog](../../backend/core/CHANGELOG.md) lists it
under the unreleased `v0.2.0` changes. Do not assume it is sufficient because it contains the
identity-sync adapter. Until a release includes the platform client, use a
reviewed commit containing the package; Go records a pseudo-version in your
`go.mod`. Commit `go.mod` and `go.sum`. Do not copy the host backend's `v0.0.0`
and local `replace ... => ./core` into an independently deployed service.

## 4. Construct one shared client

Supply these settings through your backend's configuration/secret manager. The
Go client does not load `.env` files itself.

```dotenv
PORTAL_ORIGIN=https://portal.example.org
KEYCLOAK_TOKEN_URL=https://sso.example.org/realms/moh-test/protocol/openid-connect/token
PLATFORM_APPLICATION_ID=alerts
PLATFORM_CLIENT_ID=alerts-platform
PLATFORM_CLIENT_SECRET=<injected-secret>
```

`PortalURL` takes an **origin**, without `/api`, `/api/v1`, a query, or a portal
frontend path. The client adds `/api/v1/platform/...`. This differs from the
[Python pilot configuration](../../examples/platform/python/config.env.example),
whose `PLATFORM_BASE_URL` includes `/api/v1`.

The following Go snippets form a small `integration` package in your backend.
This constructor checks the binding and required scopes before returning a
usable integration:

```go
package integration

import (
    "context"
    "fmt"
    "os"
    "time"

    platform "github.com/mohuganda/moh-sso-dashboard/backend/core/platform/client"
)

type Integration struct {
    Portal        *platform.Client
    ApplicationID string
}

func New(ctx context.Context) (*Integration, error) {
    keys := []string{"PORTAL_ORIGIN", "KEYCLOAK_TOKEN_URL", "PLATFORM_APPLICATION_ID", "PLATFORM_CLIENT_ID", "PLATFORM_CLIENT_SECRET"}
    for _, key := range keys {
        if os.Getenv(key) == "" {
            return nil, fmt.Errorf("missing integration configuration: %s", key)
        }
    }
    scopes := []string{"identity:read", "notifications:write", "notifications:read"}
    portal, err := platform.New(platform.Config{
        PortalURL: os.Getenv("PORTAL_ORIGIN"),
        Tokens: &platform.ClientCredentials{
            TokenURL:     os.Getenv("KEYCLOAK_TOKEN_URL"),
            ClientID:     os.Getenv("PLATFORM_CLIENT_ID"),
            ClientSecret: os.Getenv("PLATFORM_CLIENT_SECRET"),
            Scopes:       scopes,
        },
        Timeout:     5 * time.Second,
        MaxAttempts: 3,
        UserAgent:   "alerts-backend/1",
    })
    if err != nil {
        return nil, err
    }
    checkCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
    defer cancel()
    identity, err := portal.Identity(checkCtx)
    if err != nil {
        return nil, fmt.Errorf("verify portal identity: %w", err)
    }
    if identity.ApplicationID != os.Getenv("PLATFORM_APPLICATION_ID") || identity.ClientID != os.Getenv("PLATFORM_CLIENT_ID") {
        return nil, fmt.Errorf("portal identity does not match the configured application and client")
    }
    for _, scope := range scopes {
        if !identity.HasScope(scope) {
            return nil, fmt.Errorf("platform capability not granted: %s", scope)
        }
    }
    return &Integration{Portal: portal, ApplicationID: identity.ApplicationID}, nil
}
```

Call `New` once during startup and inject the result into your services. The
client and token source support concurrent callers. Do not construct a new
client per HTTP request: that loses the token cache. If your backend only needs
identity, remove notification scopes from the requested and required lists and
from the binding. Decide whether a failed startup check stops the service or
marks the optional integration unavailable; never turn a failed authorization
check into permission to perform a protected operation.

HTTPS is required outside loopback development. Use trusted certificates and
consistent issuer configuration. Do not disable certificate verification to
connect to a local TLS setup.

## 5. Check user access before protected operations

Obtain the user's access token and subject from your application's authenticated,
server-side OIDC session. The application still owns login, callback validation,
refresh, logout, CSRF protection, and the link from `(issuer, subject)` to its
local account. Do not expose an unauthenticated endpoint that forwards arbitrary
client-supplied tokens to this helper.

```go
func (i *Integration) RequirePermission(ctx context.Context, userToken, sessionSubject, permission string) (platform.UserAccess, error) {
    if sessionSubject == "" {
        return platform.UserAccess{}, fmt.Errorf("%w: authenticated session required", platform.ErrForbidden)
    }
    access, err := i.Portal.Access(ctx, userToken, i.ApplicationID)
    if err != nil {
        return platform.UserAccess{}, fmt.Errorf("verify current application access: %w", err)
    }
    if access.Subject != sessionSubject || !access.HasPermission(permission) {
        return platform.UserAccess{}, fmt.Errorf("%w: operation not permitted", platform.ErrForbidden)
    }
    return access, nil
}
```

For example, call `RequirePermission` with a request-derived timeout and your
application's real permission key before changing a record. After it succeeds,
check the linked local account's enabled state, local role, and record/data scope.
The portal decision does not authorize arbitrary records in another database.
Do not cache an allow decision across protected operations if immediate portal
suspension or role revocation must take effect.

The Go client does not propagate or enforce a health-context header. If your
backend handles context-scoped data, implement the
[contextual authorization contract](../security/contextual-authorization.md),
validate the selected scope, and constrain its queries independently.

## 6. Queue a notification and inspect delivery

Use the machine client after applying your application's own authorization. Keep
the same event key **and payload** across retries; store them with a durable
business event or outbox record rather than generating a random key per attempt.

```go
func (i *Integration) QueueReviewNotice(ctx context.Context, eventKey string, recipient platform.Recipient) (platform.NotificationStatus, error) {
    return i.Portal.Notify(ctx, eventKey, platform.Notification{
        Title:     "Review required",
        Message:   "An item is awaiting review in Alerts Manager. Open the application for details.",
        Recipient: recipient,
    })
}

func (i *Integration) Delivery(ctx context.Context, notificationID string) (platform.NotificationStatus, error) {
    return i.Portal.Notification(ctx, notificationID)
}

func (i *Integration) CheckReadiness(ctx context.Context) error {
    readiness, err := i.Portal.Readiness(ctx)
    if err != nil {
        return err
    }
    if !readiness.Ready {
        return fmt.Errorf("portal workers are not ready")
    }
    return nil
}
```

An example event key is `alerts:review-required:000042`. Acceptance into the
queue is not delivery. Persist the returned notification ID and poll with a
bounded deadline and backoff. The same key with a changed payload returns a
conflict; another application's notification IDs return not found. SMTP and the
portal's notification/email workers must be configured for delivery. Keep
patient-identifiable content out of notifications.

`Readiness` can return `Ready: false` with **no error** when the endpoint returns
a valid readiness body with HTTP 503. Check the boolean as the example does.

### Record audit events

With `audit:write` bound and requested, send your application's security and
business actions to the portal's audit log with `RecordAudit`. Administrators then
see them in the portal's Audit app, filtered by your application. Build each event
from a durable record (an outbox row, for example) so its `ID` and content stay the
same across retries; a retry of the same events is reported replayed, not stored
twice.

```go
func (i *Integration) AuditApproval(ctx context.Context, outboxID, userID, requisitionID string, at time.Time) error {
    _, err := i.Portal.RecordAudit(ctx, platform.AuditEvent{
        ID:         "approval:" + outboxID,
        Action:     "requisition.approved",
        OccurredAt: at,
        Outcome:    platform.AuditSuccess,
        Actor:      &platform.AuditActor{UserID: userID},
        Resource:   &platform.AuditResource{Type: "requisition", ID: requisitionID},
    })
    return err
}
```

Send from a background worker, up to 100 events per call, and keep the outbox row
until the call succeeds. A user's action must never wait for, or fail because of,
the audit call. Field rules and quotas are in
[the platform API guide](platform-api.md#56-post-platformaudit-events).

### Give people tasks

With `tasks:write` bound and requested, put work waiting for someone on their
portal Home with `PutTask`, and close it when it's done. Send the time the task
last changed in your application as `UpdatedAt`: the portal keeps the latest
version, so retries from a queue are safe even out of order.

```go
func (i *Integration) ApprovalWaiting(ctx context.Context, req Requisition, approverID string) error {
    _, err := i.Portal.PutTask(ctx, platform.Task{
        ID:             "requisition:" + req.ID + ":approve",
        AssigneeUserID: approverID,
        Title:          "Approve requisition " + req.Number,
        URL:            "https://clims.health.go.ug/requisitions/" + req.ID,
        Status:         platform.TaskOpen,
        UpdatedAt:      req.UpdatedAt,
    })
    return err
}

// When it is approved or withdrawn: the same ID with Status TaskDone or TaskCancelled.
```

The link must be on your application's registered launch address. Send tasks
from a background worker, and keep the user's action independent of the call.
Field rules and quotas are in
[the platform API guide](platform-api.md#57-put-platformtasksid).

### Scope data to the user's work areas

`Access` also returns the user's work areas. Use them to filter lists, and
`CheckContext` to check a single record:

```go
access, err := i.Portal.Access(ctx, userToken, "clims")
if err != nil {
    return err // fail closed
}
if area, ok := access.ActiveContext(); ok {
    orgUnit, _ := area.Alias("dhis2") // filter lists by this org unit
    _ = orgUnit
}

check, err := i.Portal.CheckContext(ctx, userToken, "clims",
    platform.ContextQuery{Namespace: "dhis2", ExternalID: sample.OrgUnit})
if err != nil || !check.Allowed {
    return ErrNotYourArea
}
```

### Ask for a role for someone

With `access-requests:write`, let a person who lacks a role ask for it from
your application. Portal reviewers decide; approving gives the role.

```go
status, err := i.Portal.RequestRole(ctx, platform.RoleRequest{
    ID:     "user:" + userID + ":clims_lab",
    UserID: userID,
    Role:   "clims_lab",
    Reason: reasonTheyTyped,
})
var apiErr *platform.Error
switch {
case err == nil:
    // Show "Request sent" and link to status.PortalURL.
case errors.As(err, &apiErr) && apiErr.Code == "ACCESS_REQUEST_PENDING":
    // Already waiting for review.
case errors.As(err, &apiErr) && apiErr.Code == "ROLE_ALREADY_HELD":
    // Ask them to sign in again.
}
```

`RoleRequest(ctx, id)` reads what was decided. Details in
[the platform API guide](platform-api.md#58-put-platformaccess-requestsid-and-get-platformaccess-requestsid).

### Notify everyone who holds a role

With `notifications:broadcast`, tell many people at once. Only people who use
your application are reached.

```go
result, err := i.Portal.Broadcast(ctx, "lab-closure-"+day, platform.Broadcast{
    Title:    "Lab closed",
    Message:  "Send samples to the regional lab until Monday.",
    Channels: []string{platform.ChannelInApp, platform.ChannelEmail, platform.ChannelSMS},
    Audience: platform.BroadcastAudience{Roles: []string{"clims_lab"}},
})
// result.Recipients, result.Email, result.SMS count who was reached.
```

Use a key that names the occasion, so a retry doesn't notify people twice.

### Show people's names

With `users:read`, read a person's name and email by Keycloak ID instead of
keeping your own copy. People without access to your application are
`ErrNotFound`.

```go
person, err := i.Portal.Person(ctx, record.CreatedBy)
if err == nil {
    label = person.DisplayName
}
matches, err := i.Portal.SearchPeople(ctx, "nakato", 10)
```

### Report your status

With `status:write`, report from a job that checks your real dependencies, at
least every five minutes. `degraded` and `down` show on your portal tile.

```go
status := platform.StatusOperational
message := ""
if err := db.PingContext(ctx); err != nil {
    status, message = platform.StatusDown, "The database is unreachable"
}
_, _ = i.Portal.ReportStatus(ctx, status, message)
```

### Receive portal events

With `events:subscribe`, the portal tells you when someone you serve is
disabled, enabled or deleted, when their roles in your application change
(directly or through a portal group), and when an announcement for everyone or
for your system is published.
Subscribe once (for example from a setup command) and store the secret:

```go
sub, err := i.Portal.Subscribe(ctx, "https://clims.health.go.ug/portal/events",
    []string{platform.EventUserDisabled, platform.EventUserDeleted, platform.EventAccessChanged}, false)
// Store sub.Secret; it is shown only now.
```

Verify each delivery before acting on it:

```go
func (h *Handler) PortalEvents(w http.ResponseWriter, r *http.Request) {
    body, _ := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
    event, err := platform.VerifyEvent(h.EventSecret, r.Header, body, time.Now())
    if err != nil {
        http.Error(w, "invalid signature", http.StatusUnauthorized)
        return
    }
    if h.Seen(event.ID) {
        w.WriteHeader(http.StatusNoContent)
        return
    }
    switch event.Type {
    case platform.EventUserDisabled, platform.EventUserDeleted:
        h.EndSessions(r.Context(), event.Data.UserID)
    case platform.EventAccessChanged:
        h.ForgetCachedAccess(r.Context(), event.Data.UserID)
    case platform.EventAnnouncementPublished:
        h.ShowBanner(r.Context(), event.Data.Title, event.Data.LinkURL)
    }
    w.WriteHeader(http.StatusNoContent)
}
```

Deliveries are retried, so handle each event ID once. Details in
[the platform API guide](platform-api.md#512-portal-events-platformeventssubscription).

## 7. Handle failures without widening access

Use `errors.Is` to classify client errors and `errors.As` to extract
`*platform.Error`. Record its `Code`, `Status`, `RequestID`, and `RetryAfter` for
support; never log tokens, client secrets, or the full authenticated session.

| Client result | Backend response/action |
| --- | --- |
| `ErrUnauthorized` | Reject the protected operation; renew/re-authenticate the user's session through its normal OIDC flow if appropriate |
| `ErrForbidden` | Refuse access; check binding, effective scopes, application lifecycle, and user assignment |
| `ErrUnavailable`, `ErrToken`, or a cancelled context | Refuse protected operations; report temporary dependency failure rather than an empty or successful access decision |
| `ErrInvalid` | Correct the request; do not retry unchanged |
| `ErrConflict` | Reconcile the stored event key and payload; do not create a new key to hide the conflict |
| `ErrRateLimited` | Honor `RetryAfter`; reschedule through the backend's bounded retry/outbox policy |
| `ErrNotFound` | Treat an unknown or foreign notification as unavailable to this application |
| `ErrUnexpected` | Inspect the returned status and endpoint/proxy configuration; redirects are refused |

The client retries safe GETs and notification submissions with their existing
idempotency key. `Timeout` bounds each portal HTTP attempt, not the entire
operation. Also pass an overall context deadline to bound token acquisition,
retries, and backoff. `MaxAttempts: 1` disables automatic request retries. See
[Go client transport behavior](platform-api.md#10-go-client) for the exact limits.

## 8. Verify the connection before enabling it

Run the portal CLI's conformance suite with your own client binding. These
commands run from this portal repository; the secret is supplied to the process
through `PLATFORM_CLIENT_SECRET`, never a command-line flag.

```sh
cd backend
go run ./cmd/cli platform conformance \
  --portal https://portal.example.org \
  --token-url https://sso.example.org/realms/moh-test/protocol/openid-connect/token \
  --client-id alerts-platform --application alerts \
  --scopes identity:read,notifications:read,notifications:write --json
```

By default it sends no email. Add `--notification-recipient` with a test mailbox
to explicitly exercise delivery-contract calls. Optional negative/user tokens
are read from the environment; absent inputs are reported as **skipped**, not
passed. Use the [conformance reference](platform-api.md#11-checking-your-integration-the-conformance-suite)
for those variables and full-suite CI reproduction.

For handover, verify these outcomes in the target environment:

1. `Identity` matches the expected application/client and required scopes.
2. A permitted user succeeds; an unlinked, disabled, or unassigned user is refused
   under the application's account-linking and access policies.
3. A missing permission or mismatched session subject blocks the operation.
4. Removing a machine scope or disabling its binding denies the next relevant
   machine call. It does not replace the separate user-token access test.
5. Suspending the application denies access; a portal outage never permits a
   protected operation to continue unchecked.
6. A repeated notification key/payload returns the original notification; a
   changed payload conflicts; an ID from another application is inaccessible.
7. The application verifies local data scopes after the portal decision.

Test changes to bindings/lifecycle in a dedicated test environment and restore
only the grants changed for that test. The platform client cannot create missing
roles, account links, scopes, audience mappers, or bindings itself.

## 9. Test against the local dev stack

`infra/scripts/local-platform-api.py` sets the platform API up in the local dev
realm, so an application backend that uses this client can be tested end to end
on one machine. It refuses any Keycloak, issuer or portal that is not local.

Start the dev stack with its local HTTPS issuer first (`make dev-https-up`, or
`LOCAL_HTTPS=1` on other dev commands; see
[the local HTTPS stack](../../infra/compose/local-https/README.md)). The script's
default issuer is `https://localhost:8443/realms/moh-realm`.

```sh
python3 infra/scripts/local-platform-api.py             # show what would change
python3 infra/scripts/local-platform-api.py --apply \
  --app-origin clims=http://localhost:8080 --app-origin poesgo=http://localhost:8082
```

For each application in `--apps` (default `clims,poesgo`) it:

- adds the capability scopes, a `platform-audience` scope and, when the realm
  predates Keycloak 25, the standard `basic` scope;
- gives the interactive client the `basic`, `roles` and `platform-audience`
  scopes, with `identity:read` as an optional scope;
- creates and binds a `<app>-platform` machine client;
- creates the `platform.test` user with every application's access role.

Without `basic`, introspection omits `sub` and the portal returns 401. Without
`roles`, the token carries no application roles and the portal returns 403.

It writes `PLATFORM_AUTH_*` (the portal's introspection client) into
`infra/env/dev.env`. It also writes owner-only env files to the gitignored
`.local-platform/`:

| File | Contents |
| --- | --- |
| `portal.env` | The portal's introspection client |
| `<app>.env` | `PORTAL_ORIGIN`, the app's `OIDC_*` sign-in settings (with `--app-origin`), and its machine client for the conformance suite |
| `test-user.env` | The test user's name, password and subject, written only when the user is created |

No secret is printed. Re-running reuses existing clients and keeps their
secrets. Restart the dashboard backend after the first run.

To test:

- **Machine client.** Run the [conformance suite](#8-verify-the-connection-before-enabling-it)
  inside the backend container, which trusts the local CA. Go on macOS ignores
  `SSL_CERT_FILE`.

  ```sh
  docker exec -w /app moh-sso-dashboard-dev-backend-1 go build -o /tmp/moh-sso ./cmd/cli
  set -a; . .local-platform/clims.env; set +a
  docker exec -e PLATFORM_CLIENT_SECRET moh-sso-dashboard-dev-backend-1 /tmp/moh-sso platform conformance \
    --allow-http --portal http://localhost:9000 \
    --token-url https://keycloak:8443/realms/moh-realm/protocol/openid-connect/token \
    --client-id "$PLATFORM_CLIENT_ID" --application "$PLATFORM_APPLICATION_ID" --scopes "$PLATFORM_SCOPES"
  ```

- **Sign-in check.** Start the application with the values from its env file.
  Inside a container, `PORTAL_ORIGIN` must reach the portal on loopback, for
  example through a proxy in the container's network namespace. Then link the
  test user to an account in the application and drive a real portal sign-in:

  ```sh
  python3 infra/scripts/local-platform-signin.py http://localhost:8080
  python3 infra/scripts/local-platform-signin.py http://localhost:8080 --expect sso_error=denied
  ```

  It runs the application's `/api/v1/auth/sso/start`, the Keycloak login form
  and the callback as the test user, and prints where the callback sends them.

## 10. Troubleshooting

| Symptom | Check |
| --- | --- |
| `go list` cannot find `platform/client` | Your pinned core revision includes the client; the original `v0.1.0` tag does not |
| `New` rejects the portal URL | Use an origin without `/api/v1` or another path; HTTP is allowed only for loopback |
| Token acquisition fails (`ErrToken`) | Token endpoint, realm, service accounts enabled, secret, requested scopes, DNS and trust from the backend's own runtime |
| Platform call returns 401 | Active access token, exact issuer, platform audience, introspection credentials/configuration |
| Machine call returns 403 | Application active/enabled, correct service-account subject, enabled binding, scope in both token and binding, preferred username identifying a service account |
| `Access` returns 401 though the user token has the audience and `identity:read` | Introspection has no `sub`: the interactive client lacks Keycloak's `basic` scope (realms imported before Keycloak 25 have none) |
| `Access` returns 403 while machine calls work | Forward the authenticated user's access token issued to the interactive application client; check its `identity:read`, audience, roles and assignment |
| Readiness is false with no error | Inspect the worker report and the portal's configured dependencies |
| Notifications remain pending | Notification/email worker health, SMTP configuration, queue status and returned request/notification IDs |
| Client works on the host but not in Docker | Container DNS, published/internal ports, trusted certificates, stable public issuer; `localhost` inside the container addresses that container |

## Related guides

- [Application and system onboarding](../platform-onboarding.md)
- [Platform API reference](platform-api.md)
- [Client application onboarding and SSO](client-onboarding.md)
- [Identity-sync adapter and conformance](identity-sync-adapter.md)
- [Existing Python pilot](../../examples/platform/README.md)
