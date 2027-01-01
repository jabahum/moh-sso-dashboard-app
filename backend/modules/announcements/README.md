# Announcements Go module

Module path: `github.com/mohuganda/moh-sso-dashboard/backend/modules/announcements`.
Requires Go 1.25.4, `github.com/google/uuid v1.6.0` and `github.com/lib/pq v1.10.9`.

Version `v0.3.0` is the current release under
`backend/modules/announcements/v0.3.0`. Hosts select this immutable Go
dependency with reviewed checksums; integrations upgrade independently.
Local/unversioned consumers report `dev`.

`v0.8.0` changes from `v0.7.0`:

- Feeds are filtered in the database: one query (`FeedCandidateLister`,
  implemented by the PostgreSQL repository) matches everyone, admin, user, role
  and client audiences and any role or client selector, in the stored order
  (pinned, then priority). Only group and health-context announcements are
  checked against the host, and their members are reused for one minute, so a
  membership change shows in feeds within a minute. Attachments for a feed page
  load in one query (`AttachmentBatchLister`). Other repositories keep the
  previous behaviour.
- Create needs `audience_type` (400 without it) instead of reaching everyone.
- Create and update refuse an expiry that is not after the publish time, and an
  update that would leave an announcement scheduled without a publish time.
- Unticking SMS clears the SMS text.
- Unused mappers and test helpers removed, and 34 repository methods that only
  passed calls through to the queries are gone; the adapter calls the queries
  directly. Errors from those calls no longer carry the extra description.
- New test: for every audience type, the people who see an announcement in
  their feed are the people emailed about it.
- The PostgreSQL package check now runs against the portal's migrations rather
  than a copy of them, and fails when a new announcement migration is not
  listed.

`v0.7.0` changes from `v0.6.0`:

- Related links must be `https://` or `http://` web addresses, `mailto:`
  addresses or portal paths starting with `/`; others, such as `javascript:`
  or `data:`, are rejected with `ErrInvalidAnnouncementLink` (400). A web
  address without a scheme (`www.who.int`) is stored with `https://`. Links
  saved before this check are normalized when shown, and dropped from
  responses and email when they are not acceptable. `NormalizeAnnouncementLink`
  is exported for hosts that validate earlier.
- An attachment's type comes from its file name, not from the uploader, both
  when stored and when downloaded or emailed; unknown extensions are served as
  `application/octet-stream`. Content that is really a web page or SVG is
  refused. With no allowlist configured, only
  `DefaultAnnouncementAttachmentTypes` are accepted (before, every type was).
  Downloads send `X-Content-Type-Options: nosniff` and a sandboxing
  `Content-Security-Policy`.
- New `Settings.SMS.RequireVerifiedPhone`: when set, announcement SMS goes
  only to phone numbers their owner has verified
  (`notification_preferences.phone_verified`); the others still get the email.
  Unset (the default), every saved number gets SMS, as before.
  `AnnouncementSMSRecipient` gains `PhoneVerified`.
- The public and signed-in feeds return `FeedAnnouncementResponse`: what a
  reader needs, without who created, updated or published an announcement,
  delivery state, SMS text, audience or attachment storage details. Admin
  routes still return `AnnouncementResponse`.

`v0.6.0` changes from `v0.5.0`:

- Editing a scheduled or published announcement needs
  `announcements:publish`, as changing its status already did: the edit
  changes what people receive. Drafts and archived announcements still need
  only `announcements:write`.
- Restoring a deleted announcement that was scheduled or published needs
  `announcements:publish`; restoring an unknown announcement returns 404. The
  check reads the deleted announcement's status through the new optional
  `DeletedStatusReader`, which the PostgreSQL repository implements; with a
  repository that does not, every restore needs `announcements:publish`.
- The feed routes (`/announcements/me`, `/user`, `/role/{role_name}`,
  `/client/{client_id}` and the attachment download) need only a signed-in
  user, not `announcements:read`: they return only announcements aimed at the
  caller. OpenAPI marks them `x-signed-in-only`. Admin routes are unchanged.
- Scheduled publishes are recorded in the audit log as
  `ANNOUNCEMENT_PUBLISHED` (with `scheduled: true`), attributed to whoever last
  saved the announcement.
- An update request without `audience_type` is rejected before the
  announcement is read.

`v0.5.0` changes from `v0.4.0`:

- Audiences are resolved as people, not email addresses. SMS reaches members
  with a phone number but no email; two people sharing an email address each
  get their SMS (the email goes once per address); one phone number gets one
  message.
- The email and SMS audience matches the feed: `ADMINS_ONLY` reaches `admin`
  and `super_admin`; role names match case-insensitively; each health context
  node is expanded with its own descendants setting.
- **Breaking:** `Service.DeleteAnnouncement` returns `(int, error)`: deleting
  withdraws the announcement's queued email and SMS through the new optional
  `ServicePorts.NotificationRecall` (`NotificationRecaller`,
  `NotificationRecallFunc`) and reports how many it withdrew. An unknown or
  already deleted announcement returns `ErrAnnouncementNotFound` (404); a failed
  withdrawal returns `ErrNotificationRecallFailed` (502) after deleting.
- Role audiences rely on the host's `GetUsersByRealmRole` returning everyone
  who effectively holds the role (directly, through groups and subgroups, and
  through composite roles), including users without an email address.

`v0.4.0` changes from `v0.3.0`:

- **Breaking:** `Repository` gains `ClaimDueNotifications`,
  `CompleteNotifications` and `SetEmailAttachmentsExcluded`, and the host
  schema needs `announcements.notifications_due_at` (TIMESTAMPTZ) and
  `announcements.email_attachments_excluded` (BOOLEAN NOT NULL DEFAULT FALSE).
- Publishing only changes the status. The admin notice, email and SMS are
  queued by the background sender (`SendDueNotifications`, also run by
  `RunScheduledPublisher`), so they go out within one interval of publishing.
- Each announcement is sent once: the sender claims it with a 15-minute lease,
  and records the queued channels only after the publisher accepts them. A
  publisher failure is returned, not swallowed, and retried when the lease
  ends, for up to a day after publishing.
- Publishing an announcement that is already published changes nothing and
  sends nothing. Publish requests no longer accept `attachments`; email uses
  the files uploaded to the announcement. `ServicePorts.EmailAttachments` is
  no longer called.

`v0.3.0` changes from `v0.2.0`:

- **Breaking:** `Repository` gains `ClaimDueScheduled`, and
  `Service.ListMyAnnouncements` (which ignored audience targeting) is removed.
- Scheduled announcements publish when due through `RunScheduledPublisher`,
  which hosts must run; scheduling no longer pre-queues email/SMS.
- Publish now clears a future `publish_at` and refuses expired announcements.
- Creating or updating to `PUBLISHED`/`SCHEDULED`/`ARCHIVED` needs the publish
  permission and runs the normal lifecycle path; `PUT` applies `status` and
  requires `audience_type`; `SPECIFIC_ROLES` needs a role.
- Publish/schedule reject request attachment `path`s, validate attachments
  before changing state, and mark email/SMS sent only after hand-off.
- One failing audience check hides only that announcement from a feed, and
  duplicate email attachments are no longer sent.

`v0.2.0` added standalone PostgreSQL persistence, HTTP routes and provider
composition.

## Public API

| API | Responsibility |
| --- | --- |
| `NewServiceWithSettings`, `Service` | Announcement creation, updates, lifecycle actions, listing and audience/delivery orchestration |
| `NewModule`, `Register`, `Module` | All 26 standard HTTP routes, DTOs, access/rate enforcement and OpenAPI metadata |
| `Repository`, `NewRepository(*sql.DB)` | All 54 persistence operations, package-owned SQL and audience transactions; caller-owned pool |
| `UserDirectory`, `GroupDirectory`, `HealthAudience` | User/group lookup and actor-scoped or stored health audience expansion |
| `AttachmentStorage` | Upload/download streams and deletion; resource ownership stays with the host |
| `NotificationPublisher` | Forward package-owned notification envelopes and delivery requests |
| `EmailAttachmentNormalizer` | Apply the host's attachment validation and normalization policy |
| `ServicePorts`, `Settings` | Explicit dependencies and non-secret branding, URL, SMS and attachment settings |
| `ModulePath`, `Version` | Build dependency identity; local replacements report `dev` |

The repository returns package-owned announcements, attachments, enums and
statistics. Standard-library nullable SQL values and UUID nullable values are
data values, preserving null versus zero semantics without a database driver.
Private SQL records and queries are internal implementation details. No public
SQLC aliases, Gin, Keycloak, Redis, SMTP or dashboard imports are included.

Compose the service using package persistence and the capabilities needed by
the chosen operations (a custom `Repository` remains supported):

```go
repo, err := announcements.NewRepository(primaryPool)
if err != nil {
    return err
}
core := announcements.NewServiceWithSettings(repo, announcements.ServicePorts{
    Users:            users,
    Groups:           groups,
    HealthContexts:   healthAudience,
    Storage:          storage,
    Notifications:    publisher,
    EmailAttachments: normalizer,
}, settings)
```

The package routes invoke verified platform authentication, administrator,
permission and per-user rate capabilities before accessing bodies or feature
dependencies. Direct service consumers remain responsible for authorization.
Health audience resolution keeps actor-scoped selection distinct from stored
expansion.

`POST /admin/announcements` needs the write permission. Creating with status
`PUBLISHED` or `SCHEDULED` also needs the publish permission: the announcement is
inserted as a draft, its audience is stored, and then it runs the same publish or
schedule path as the dedicated endpoints, so `published_at`/`published_by`, email
and SMS behave identically. `SCHEDULED` requires `publish_at`; `ARCHIVED` is
rejected.

Lifecycle notices other than publishing (created, drafted, archived, …) remain
best effort: a downstream publisher failure does not turn a successful change
into a failure. Publish notifications are sent by the background sender
described below. Delivering the queued email and SMS belongs to the host's
notification infrastructure.

### Scheduled publishing

Scheduling an announcement only records `publish_at`; it does not queue audience
email or SMS. Hosts must run the scheduled publisher, otherwise scheduled
announcements never go live:

```go
go module.RunScheduledPublisher(ctx, time.Minute, func(err error) { log.Println(err) })
```

Each tick claims due `SCHEDULED` announcements atomically (`FOR UPDATE SKIP
LOCKED`) and marks them `PUBLISHED`. It then runs the sender
(`SendDueNotifications`): every announcement published since the last tick,
now or on schedule, has its notifications due. The sender claims each one
with a 15-minute lease, queues the admin notice, email and SMS with the
audience and uploaded attachments current at that moment, and then records
the queued channels and ends the claim. A failed send keeps the claim and is
retried when the lease ends, for up to a day after publishing. Editing a live
announcement never makes notifications due. Several replicas can run it
safely. Because nothing is queued ahead of time, drafting, deleting, archiving,
rescheduling or re-targeting a scheduled announcement needs no cancellation.
Due announcements that have already expired are left unpublished. Direct
service consumers call `Service.RunScheduledPublisher`, `PublishDueScheduled`
or `SendDueNotifications`.

Publishing now (or scheduling with a past time) sets `publish_at` to now when it
was in the future, and refuses announcements whose `expires_at` has passed.
Publish and schedule requests do not accept request `attachments`; upload them
to the announcement instead. A publish request may set
`include_attachments_in_email: false` to leave the uploaded files out of its
email.

Attachment uploads retain configured count/type/byte limits, checksums, actor
metadata and orphan cleanup on persistence failure. Download streams must be
closed by the caller. Hosts supply settings appropriate to their deployment;
nil settings use the existing defaults rather than host configuration.

## Host ownership

Shared identity and permission verification, blob storage,
configuration/secrets, notification delivery workers, core audit recording and
migrations remain in the dashboard. The module
neither starts infrastructure nor applies migrations. Disabling announcement
routes does not cancel previously queued shared notifications.

`NewRepository` rejects a nil pool, honors request cancellation and preserves
wrapped SQL errors. It does not ping or close the pool. The caller must apply
the existing Announcements schema before using it, including audience and
attachment tables. SMS recipient lookup reads shared notification preferences;
group and health-context mappings reference platform-owned identity/context
rows. These dependencies are explicit schema prerequisites, not owned
infrastructure. All five audience replacements are transactional. Notification
markers and append-only audience snapshots retain existing behavior; they are
not an atomic delivery outbox.

## Verification

From the repository root:

```sh
python3 infra/scripts/test-announcements-package.py
python3 infra/scripts/test-announcements-postgres-package.py
python3 infra/scripts/test-announcements-http-package.py
make -C backend modules-check
```

The verifier copies this package outside the source tree, disables workspaces
and network module downloads, and seeds a private cache with only reviewed
pinned artifacts for UUID and lib/pq. It verifies checksums, the exact dependency
graph,
build/vet/uncached race checks and unchanged dependency metadata. It then
builds, vets and runs `testdata/consumer/main.go` in a separate module using
only public APIs. The consumer exercises lifecycle, notifications, nullable
values, attachment upload/download and repository error propagation.

The PostgreSQL verifier creates a disposable database from a test-only snapshot
of the existing schema. It builds a race-enabled public-API consumer outside
the repository with workspaces/downloads disabled and a private dependency
cache. It exercises all 54 operations, nullable values, audience isolation,
attachment scoping/deletion, append-only snapshots, cancellation and pool
ownership. All five audience replacement transactions are tested for rollback
after partial writes; clients/users use explicit test-only failure triggers.
The module never applies this fixture schema.

The HTTP/provider phase is independently verified. Host integration selects the
reviewed release and supplies shared capabilities at its composition root.
To verify the published dependency with a fresh module cache and no replacement,
run `python3 infra/scripts/test-announcements-release.py`.
This release check requires network access and verifies downloaded checksums,
selected version, source parity and an independent consumer.

## HTTP and capability composition

`NewModule(Dependencies{...})` composes the package-owned repository/service,
`ServicePorts` and HTTP handler. It implements `http.Handler`; `Patterns()`
returns 26 method/path registrations and `OpenAPI()` documents those exact
registrations. `Register` supports any registrar with `Handle(string,
http.Handler)`, including `http.ServeMux`. No Gin or dashboard imports are
required. Routes use `/announcements` and `/admin/announcements`; a dashboard
mounts them below `/api/v1`. Attachment response URLs retain that API prefix.

Provide exactly one database pool or repository. The actor, administrator,
permission and rate capabilities are required; missing callbacks reject
construction. Actor claims must come from verified platform context and contain
the subject UUID, realm roles and client IDs (include platform UUIDs for
UUID-based client audiences). Requests/headers cannot supply identity. Unknown
capability failures return 503; access failures use 401/403. Writes use
`announcements-write` (60/minute), publishing uses `announcements-publish`
(30/minute), and denials return 429 with retry metadata. These required policies
fail closed when enforcement is unavailable.

Audit recording, request IDs and stream-error reporting accept shared platform
capabilities. Audit and notification forwarding retain best-effort behavior.
Storage, user/group lookup, contextual expansion and attachment normalization
are supplied in `ServicePorts`; optional providers remain optional, and
operations requiring missing providers fail. The module owns no delivery worker
and never closes shared providers or the database pool.

Both public feeds expose only live `ALL_USERS` announcements. Signed-in feeds
apply verified user, role, client, group and health-context audience membership
before pagination. Explicit role/client selectors must belong to the caller.
Protected attachment downloads require visibility of the live announcement;
administrator routes use the separate administrator/permission checks.
This closes the old active-feed/me-feed and direct-download visibility gaps.
Missing group/context resolution fails closed.

JSON and multipart request bodies default to a 16 MiB transport limit, adjustable
through `MaxRequestBytes`; existing decoded attachment limits still apply.
Multipart temporary files are removed after handling. Downloads encode filenames
as MIME parameters, close streams and report partial-write failures without
appending an error response. Lifecycle timestamp inputs are normalized to UTC
before binding to the existing timestamp-without-time-zone columns.

The HTTP PostgreSQL consumer uses the same isolated fixture/cache harness and a
race-enabled binary. It verifies all 26 operations, JSON/multipart uploads,
stream downloads/deletion, verified identity/permissions, private-audience
isolation, shared audit, email/SMS payload forwarding and actor-scoped health
preview. Unit tests cover denials before dependencies, exact rate policies,
body bounds, stream errors, metadata inventory and pagination across private
pages. Hosts must verify their pin, shared capability wiring and module disablement
when integrating this release.

Functional providers (`UserDirectoryFuncs`, `GroupDirectoryFuncs`,
`NotificationPublisherFunc`, `EmailAttachmentNormalizerFunc`) allow the
composition root to map shared capability values without defining host feature
adapter types. Missing functions fail explicitly. Direct storage, health-context
and core audit interfaces need no wrapper when the provider already satisfies
the contract. Feature policy, DTOs, database operations and delivery orchestration
remain entirely package-owned.
