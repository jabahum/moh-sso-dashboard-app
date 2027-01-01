# Notifications

This page describes the notification and delivery model, the admin delivery dashboard, its API, and the audit and metrics rules. It is for developers and administrators; operators handling failures should use the [Notification Delivery Runbook](./operations/notification-delivery-runbook.md).

The portal notification system stores a notification record and one or more delivery records.
The notification record is the user-facing message; delivery records track channel-specific work
such as in-app display, email, SMS, or future webhook delivery.

## Who sees a notification

Each notification has an `audience`:

- `user:<id>`: one person, by Keycloak user ID.
- `role:<role>`: everyone holding that realm role. `role:admin` is everyone the portal treats as an
  admin, and `role:user` is everyone else.
- `permission:<permission>`: everyone holding that permission, for example
  `permission:documents:write`.

A sender sets `Audience` on `model.Notification`; without one it goes to `role:<TargetRole>`,
which is `role:admin` when no role is set. `UserID` is the person a notification is about (the
user who was created, the person who asked for access), not who receives it. Use the
helpers `model.UserAudience`, `model.RoleAudience` and `model.PermissionAudience`.

### Who each notification goes to

| Notification | Audience |
| --- | --- |
| Someone asks for an application role | `permission:rbac:roles:write`, the people who can decide it |
| An access request is approved or rejected | the requester (`user:<id>`), in their bell and by email |
| Account requests, user changes | `permission:users:write` |
| Application (client) changes | `permission:clients:write` |
| Uploads and document processing | `permission:documents:process` |
| Document templates, columns and sheets | `permission:document_templates:write` |
| Storage locations | `permission:storage_locations:write` |
| Surveillance alerts and diseases | `permission:surveillance:manage_alerts` |
| Surveillance locations and facilities | `permission:surveillance:manage_locations` |
| Surveillance epi weeks | `permission:surveillance:import` |
| An application's notification (`POST /api/v1/platform/notifications`) | the recipient's portal account (`user:<id>`) when exactly one enabled account has that email; otherwise email only |
| Security, audit and system events | `role:admin` |

Admins hold every permission, so they still see all of these. A feature's notify helper narrows its
admin notifications with `notification.AddressToPermission(...)`; a notification that already names
an audience, or targets a role other than admin, is left as it is. Who is emailed is decided
separately, by the rules in Admin → Notifications.

The bell lists the signed-in person's notifications from `/api/v1/me/notifications`. A notification
is in their feed when its audience is their user ID, one of their realm roles or one of their
permissions. The audience is matched when the feed is read, not when the notification is sent, so
someone given a role later also sees that role's earlier notifications.

Read and dismissed state is per person, in `notification_user_states`. Marking a notification
read, marking all read, or removing one from the bell changes only the caller's state. The old
shared `notifications.read` column is no longer written; a notification it already marked read
stays read for everyone. Notifications from connected applications (`application:<id>`) have no
audience yet and are sent by email only.

Everyone signed in has a bell, served by `/api/v1/me/notifications`. Delivery history and
technical details in the bell are shown only to people with `notifications:write`. The unread
count refreshes every two minutes while the portal tab is in view, and at once when the person
comes back to the tab. The overview's notifications table asks for `unread=true` when it is
filtered to unread, so the server returns unread notifications rather than the newest page.

A notification's deliveries (`GET /api/v1/admin/notifications/:id/deliveries`) are paged: `limit`
(default 50, at most 200) and `offset`, oldest first. The response is
`{"items": [...], "total": n, "limit": 50, "offset": 0}`; an announcement to everyone can have
thousands. The bell's detail view shows the first page and links to the rest in Deliveries.

## Delivery channels

- `in_app`: stored for the portal notification center (no worker processes these records).
- `email`: processed by the notification email delivery worker, which hands the message to the
  email outbox; the delivery is marked `SENT` with provider `email_queue` and provider status
  `QUEUED` once queued, and the outbox worker sends it later.
- `sms`: processed by the notification SMS delivery worker.
- `webhook`: reserved for future integrations; no worker processes it.

All the deliveries of one notification are stored in a single transaction: a notification to
thousands of people is queued in full or not at all, and a failure is returned to the caller
instead of being logged and skipped. Email attachments are stored once, by content, in
`email_attachment_blobs`; deliveries and email outbox rows carry only a `blob_id` reference, and
the bytes are read when the email is sent. A `blob_id` is set by the portal only: the email API
does not accept one.

Both delivery workers run only when `NOTIFICATION_DELIVERY_WORKER_ENABLED=true` (the default) and
the backend is not running in core-only mode; the SMS worker additionally requires
`SMS_ENABLED=true`. They poll every `NOTIFICATION_DELIVERY_WORKER_INTERVAL` (default `3s`) and claim
up to `NOTIFICATION_DELIVERY_BATCH_SIZE` (default `20`) due deliveries per channel
(`backend/internal/bootstrap/workers.go`, `backend/internal/config/config.go`).

## Delivery statuses

- `PENDING`: queued and ready when `scheduled_at` is due.
- `PROCESSING`: claimed by a worker.
- `SENT`: provider accepted or completed the delivery (for email: queued to the email outbox).
- `FAILED`: the failed attempt brought `attempts` to `max_attempts`.
- `RETRY`: an attempt failed with attempts remaining, or an admin queued a manual retry.
- `CANCELLED`: manually cancelled, or withdrawn because its announcement was deleted.

Deleting an announcement withdraws its email and SMS that have not gone out: `PENDING` and
`RETRY` deliveries become `CANCELLED`, and emails still waiting in the email outbox become
`CANCELLED` there too, so the delivery's outcome reads `CANCELLED`. Deliveries being sent at that
moment (`PROCESSING`) or already sent are not recalled. The delete response says how many were
withdrawn.

An in-app delivery is `SENT` as soon as the notification is stored, because the bell reads it from
the notifications table. Whether it reached anyone shows as reads instead: in a notification's
delivery list (`GET /api/v1/admin/notifications/:id/deliveries`), the in-app delivery carries
`read_count` (people who have read it) and `first_read_at`, and Delivery history shows them as
"Read by" and "First read".

### Outcome: what happened to an email

A `SENT` email delivery only means the email was handed to the email outbox. Every delivery
response therefore also carries `outcome`, the status the delivery actually reached. For an email
delivery handed to the outbox, `outcome` is the outbox email's status (`PENDING` reads as
`PROCESSING`, `RETRYING` as `RETRY`), so an email that could not be sent reads `FAILED`. For every
other delivery, `outcome` equals `status`. Email deliveries also carry `email`: the outbox email's
`outbox_id`, `status`, `attempts`, `max_attempts`, `last_error` and `sent_at`.

The `status` filter of the delivery list and the delivery metrics count by `outcome`, using the
database function `notification_delivery_outcome` (migration 77). The outbox email is found by the
`delivery_id` the delivery worker stores in its metadata.

### One log for every channel

Admin → Notifications → Deliveries is the one log for all channels: each channel is a filter, not
a page. Its channel, status and search filters are kept in the address (for example
`/admin/notifications/deliveries?channel=email&status=FAILED`), and each summary tile links to its
channel. An email delivery's details show its outbox email, with a link that opens it in the Email
outbox.

The Email outbox (Admin → Emails) lists every email the portal sends, including emails from Send
email that belong to no notification. Emails are retried and deleted there, not from Deliveries.
`/admin/emails?status=failed` opens it filtered, and `/admin/emails?email=<outbox id>` opens that
email's details. An email sent for a notification links back to that notification's deliveries.

The email worker sends each email with up to `max_attempts` tries (default 5), 30 seconds,
2 minutes, then 5 minutes apart. When the mail server cannot be reached or answers "try later" (a
4xx reply, or 5.4.5 when the sending quota is used up), only the email being tried uses an
attempt: the rest of its batch goes back to the queue unchanged and the worker waits 30 seconds
before claiming more, so a burst does not use up every email's attempts during an outage. An
address the server refuses for good fails at once. A worker told to stop finishes the email it is
sending and hands back the rest; emails left `PROCESSING` for 15 minutes are queued again with the
interrupted try counted.

### Quiet hours

People set quiet hours in Settings → Notifications ("HH:MM" start and end, read in
`NOTIFICATION_TIMEZONE`, default `Africa/Kampala`). A window whose end is before its start runs
overnight. An email to someone inside their quiet hours is queued with `scheduled_at` set to when
they end, so the worker sends it then. Critical notifications are sent straight away, and so are
deliveries the sender already scheduled. Quiet hours are matched by the email address saved with
the person's preferences; a failed lookup sends the email rather than holding it.

The email settings of every recipient of a notification (email turned off, quiet hours) are read
in one query, matched on the lower-cased address (index `idx_notification_preferences_lower_email`,
migration 91), so an announcement to many people does not look each address up on its own.

### Phone verification

SMS reaches only phone numbers their owner has verified. In Settings → Notifications, after saving a
number, the person asks for a code (`POST /api/v1/notifications/preferences/phone/verification`)
and enters it (`POST /api/v1/notifications/preferences/phone/verify` with `{"code":"123456"}`).

- The code has 6 digits, expires after 10 minutes and allows 5 wrong tries; then a new one is
  needed. Only a hash of it is stored (`phone_verification_codes`).
- A new code can be sent after 60 seconds, at most 5 times an hour (`429` with `Retry-After`
  otherwise). A failed send still counts. Each limit is checked in the same database step that
  records the send or the try, so parallel requests cannot get past them, and both endpoints are
  also limited to 10 requests a minute per person.
- Saving a different number clears the verification. A code sent before the number changed is
  refused.
- Without SMS configured (`SMS_ENABLED`), the endpoints answer `503` and nobody can verify.
- With `SMS_REQUIRE_VERIFIED_PHONE=true` (the default), announcement SMS (announcements module
  v0.7.0 and later) and connected applications' broadcast SMS skip numbers that are not verified; those people still get the email. With
  `false`, every saved number gets SMS and verifying is optional. Preferences responses carry
  `phone_verification_required` so the settings page can say which applies.

### Retention

The `notification-retention` worker deletes notifications older than `NOTIFICATION_RETENTION_DAYS`
(default 90) at startup and every 6 hours, 500 at a time. Their deliveries and per-person read
state are deleted with them. `0` keeps notifications forever.

A delivery's `max_attempts` defaults to 5 when the caller does not set one (test SMS uses 3). After
a failed attempt the worker schedules the next one 30 seconds, 2 minutes, then 5 minutes later
(`retryDelay` in `backend/internal/worker/notification_delivery_worker.go`). A worker that is told
to stop (a deploy or restart) finishes the delivery it is sending, records the outcome, and hands
the deliveries it has not tried back to the queue without using an attempt. Deliveries left in
`PROCESSING` for 15 minutes (a backend that died mid-send) are released once a minute: an email
goes back to `RETRY` with the interrupted try counted; an SMS becomes `FAILED`, because it may
already have gone out, and an admin decides whether to retry it.

## Admin dashboard

**Admin → Notifications** (`/admin/notifications`) shows each channel's sent and failed deliveries
over the last 7 days (by when their notification was created) and its waiting and stuck
deliveries of any age, an Activity list, the rules that decide which notifications email admins, and each channel's
setup. The rules are stored as overrides in `notification_rules`. A type without one uses the
built-in rule in `notification_email_policy.go`. Failed sign-ins and the "When it repeats" rule
are counted in Redis, so all backend replicas share one count and one email per window; if Redis
cannot be reached, each replica counts on its own. See the
[runbook](./operations/notification-delivery-runbook.md#which-notifications-send-email).

The full delivery log is at:

```text
/admin/notifications/deliveries
```

The dashboard supports:

- filtering by channel and status
- searching by recipient JSON, delivery ID, notification ID, or provider message ID
- viewing delivery details and safe provider metadata
- retrying `PENDING` or `RETRY` deliveries (sends them now) and `FAILED` ones (with a fresh set of
  attempts)
- cancelling `PENDING` or `RETRY` deliveries
- sending a test SMS

Delivery records show who was sent what, so the delivery list and detail, a notification's
deliveries and the activity feed require `notifications:write`, as do retries, cancellations and
test messages. `notifications:read` covers the delivery totals, channels and rules. Links into the
Email outbox (the Email outbox button, View email, Open in email outbox) are shown only to people
with `email:read`.

Bulk retry and cancel in Deliveries send one request at a time, because the notifications write
policy limits how many go through a minute. When the limit is reached the run stops and says how
many were done ("2 of 4 done; try the rest in a minute"). The search box waits 300 ms after typing
stops before it searches.

### Activity

`GET /api/v1/admin/notifications/activity` lists notifications newest first, grouping repeats of
one type unless `group=false`. Each item's `deliveries` has one entry per channel of its newest
notification, with counts rather than every delivery: `count`, `sent`, `failed`, `waiting`,
`cancelled` and `outcome` (`FAILED` if any failed, else `PENDING` if any are waiting, else `SENT`,
else `CANCELLED`). When a channel has a single delivery, the entry also carries its `id`, own
`status`, `attempts`, `max_attempts` and `last_error`, and the console offers retry and cancel for
it. A channel with several deliveries links to them in Deliveries.

The `status` filter matches the outcome (an email handed to the outbox matches its outbox email's
status). Matches are not counted: the response has `has_more` instead of a total, and the console
pages forward and back without a page count.

## API

```http
GET /api/v1/admin/notifications/deliveries
GET /api/v1/admin/notifications/deliveries/metrics
GET /api/v1/admin/notifications/deliveries/:deliveryID
POST /api/v1/admin/notifications/deliveries/:deliveryID/retry
POST /api/v1/admin/notifications/deliveries/:deliveryID/cancel
POST /api/v1/admin/notifications/test-sms
POST /api/v1/admin/notifications/test-email
GET /api/v1/admin/notifications/activity
GET /api/v1/admin/notifications/channels
GET /api/v1/admin/notifications/rules
PUT /api/v1/admin/notifications/rules/:type
POST /api/v1/admin/notifications/rules/reset
```

Supported delivery list query parameters:

- `channel`
- `status`
- `search` (matches delivery ID, notification ID, recipient JSON or provider message ID)
- `limit` (default 20)
- `offset` (default 0)

Retry accepts `PENDING`, `RETRY` and `FAILED` deliveries; cancel accepts `PENDING` and `RETRY`.
Any other state returns `409 INVALID_DELIVERY_STATE` with the reason, and an unknown delivery
`404`. A delivery a worker is sending cannot be retried or cancelled, and a cancelled one (including
an announcement's email or SMS withdrawn when it was deleted) cannot be retried, so neither action
can send a message twice or send one that was taken back. A retry sets the delivery to `RETRY`,
due immediately; a `FAILED` delivery starts again with `attempts` at 0. A worker's own outcome
(sent, retry, failed) applies only while it still holds the delivery. Retry, cancel and test SMS
are also rate limited by the notifications write policy (`429` once the limit is reached).

Saving preferences with a phone number that cannot be read as a Ugandan number, or quiet hours
that are not `HH:MM`, returns `400 VALIDATION_FAILED` with the reason.

Delivery responses include the recipient, template data and payload (so phone numbers, email
addresses and message bodies are visible to `notifications:write` holders) plus provider metadata.
Notifications are created by the portal and connected applications, never through this admin API.
For SMS, the stored provider metadata is limited to provider, message ID and status. Audit logs
must not contain secrets, credentials, full provider authentication responses or message bodies.

## Audit

The backend records audit events for:

- manual delivery retry
- manual delivery cancellation
- test SMS queueing
- SMS sent by worker
- SMS retry by worker
- SMS failure by worker
- announcement publish/schedule with SMS queue metadata
- phone verification code sent (`PHONE_VERIFICATION_SENT`) and phone verified (`PHONE_VERIFIED`)

Audit metadata intentionally excludes full SMS body content and phone numbers.

## Metrics

The operational metrics endpoint returns low-cardinality delivery aggregates grouped by channel
and provider. It is safe for dashboards because labels are limited to channel, provider, and
status-derived counts.

Do not add phone numbers, user IDs, emails, notification IDs, or provider message IDs as metric labels.

## Related docs

- [SMS Delivery](./sms-delivery.md)
- [Notification Delivery Runbook](./operations/notification-delivery-runbook.md)
