# Notification delivery runbook

This runbook covers operational handling for notification delivery failures across in-app,
email, SMS, and future webhook channels. It is for operators and administrators with access to the delivery dashboard.

## Dashboard

Start at **Admin → Notifications** (`/admin/notifications`):

- **Cards**: sent and failed per channel. A card turns red when deliveries failed or have
  waited in Pending for more than 10 minutes. A banner names the channel with the most
  stuck deliveries, and **Show pending** filters Activity to them.
- **Activity**: notifications from the last 90 days, newest first, with each channel's
  status. **Group repeats** joins the same notification sent to the same recipient
  ("×4 in 3 days"). A row with a failed delivery has a **Retry** button. Open a title to
  retry or cancel any of its deliveries.
- **Rules**: which notifications email admins (see below).
- **Channels**: how each channel is set up, its totals, and buttons to send a test email or SMS.

The full delivery log, with bulk retry and cancel, is still at:

```text
/admin/notifications/deliveries
```

Required permissions:

- `notifications:read` to view the page, channel totals and rules
- `notifications:write` to see deliveries and activity, retry, cancel, change rules, or send a
  test email or SMS

## Which notifications send email

Admin alerts are emailed to `SYSTEM_ADMIN_EMAIL` only when someone has to act. Out of the box
these types are emailed (`adminAlertEmailTypes` in
`backend/internal/service/notification_email_policy.go`):

| Emailed | Type |
|---|---|
| New account request, with the answers | `ACCOUNT_REQUESTED` |
| Backup failed | `BACKUP_FAILED` |
| Client deleted, client secret rotated | `CLIENT_DELETED`, `CLIENT_SECRET_ROTATED` |
| Account locked, suspicious sign-in | `ACCOUNT_LOCKED`, `SUSPICIOUS_LOGIN` |
| Repeated failed sign-ins: 5 from one IP address within 15 minutes, one email per burst, counted across all backend replicas | `LOGIN_FAILED_REPEATED` |
| Application access removal incomplete | `IDENTITY_SYNC_REVOCATION_INCOMPLETE` |
| Import failed, surveillance alert import failed | `IMPORT_FAILED`, `SURVEILLANCE_ALERT_IMPORT_FAILED` |
| Policy violation | `POLICY_VIOLATION` |

Every other admin alert, such as documents, templates, users, roles and restarts, is in-app only.

Some emails go to the person concerned instead of the admin address, and the Rules do not apply
to them: the result of an access request (`ACCESS_REQUEST_APPROVED`, `ACCESS_REQUEST_REJECTED`),
and a rejected account request (`ACCOUNT_REQUEST_REJECTED`), which is emailed to the address on
the request with the reviewer's note. User administrators see the rejection in the portal.
Admins can change this per type in **Admin → Notifications → Rules**:

- **Every time**: email each one.
- **When it repeats**: email once the type has been sent a set number of times within a set
  window, for example 3 times in an hour, counting the notification being sent. It sends at most
  one email per window, even with several backend replicas, not one per notification after it.
- **In-app only**: never email.

Changes are saved in `notification_rules` and take effect within 30 seconds. **Use suggestion**
deletes the change and goes back to the built-in rule. Test emails (`EMAIL_TEST`) always send.
The **Noisiest notifications** panel on the Activity tab lists the four types admins received
most in the last 7 days, with a toggle and the suggested rule for each.
A single failed sign-in and an expired session are recorded in the audit log and raise no
notification. A restart leaves one "System started" notification.

Emails to other people, such as announcements, are sent as before. No email is sent to an
address whose owner turned off **Email notifications** in Settings → Notifications. The address
is saved when they save that page, so anyone who turned email off before this change must save
the page once more.

## Common checks

1. Filter by `FAILED` and the affected channel.
2. Open the delivery detail panel.
3. Review:
   - delivery ID
   - notification ID
   - channel
   - provider
   - provider message ID
   - last error
   - provider metadata
4. Check backend logs using the delivery ID and notification ID.

Do not paste phone numbers, email addresses, or message bodies into tickets unless explicitly
approved by the incident process.

## Retry a delivery

Use retry when:

- status is `FAILED`, `RETRY` or `PENDING` (the API refuses other statuses with
  `409 INVALID_DELIVERY_STATE`: a delivery being sent, already sent or cancelled cannot be retried)
- the underlying provider/network issue has been corrected

The dashboard action calls:

```http
POST /api/v1/admin/notifications/deliveries/:deliveryID/retry
```

Retry moves the delivery to `RETRY` and schedules immediate processing. A `FAILED` delivery starts
again with a fresh set of attempts.

## Cancel a delivery

Use cancel when:

- the message should not be delivered
- the delivery is still `PENDING` or `RETRY` (a delivery a worker is already sending cannot be
  stopped; the API refuses it with `409 INVALID_DELIVERY_STATE`)

The dashboard action calls:

```http
POST /api/v1/admin/notifications/deliveries/:deliveryID/cancel
```

`SENT` deliveries cannot be retried or cancelled, and `CANCELLED` ones cannot be retried.

## Send a test SMS

Use test SMS after provider configuration changes:

1. Open the admin delivery dashboard.
2. Click **Send test SMS**.
3. Enter a test phone number and message.
4. Confirm a new SMS delivery appears (the test also creates an in-app delivery).
5. Confirm it transitions to `SENT`.

The request is rejected with `503 SMS_DISABLED` when `SMS_ENABLED=false`.

## Stuck processing deliveries

A worker that is stopping finishes the delivery it is sending and hands back the rest, so a deploy
leaves nothing in `PROCESSING`. Deliveries left there for 15 minutes by a backend that died are
released automatically within a minute:

- an email goes back to `RETRY`, with the interrupted try counted;
- an SMS becomes `FAILED` with "Sending was interrupted", because it may already have gone out.
  Check before retrying it, so the person is not texted twice.

If a delivery stays in `PROCESSING` longer, check that the backend worker is running
(`NOTIFICATION_DELIVERY_WORKER_ENABLED`) and read the logs around its `locked_at` time.

## Provider outage

1. Confirm provider status externally.
2. Avoid repeated manual retries during a confirmed outage.
3. Let retries accumulate as `RETRY` or `FAILED`.
4. When provider recovers, retry failed deliveries in batches.
5. Confirm delivery metrics improve.

## Metrics to watch

The metrics endpoint groups deliveries by channel and provider and returns:

- total deliveries and per-status counts (pending, processing, sent, failed, retry, cancelled)
- average processing duration (`sent_at` minus `created_at`, over sent deliveries)

Metric labels must remain low-cardinality. Never add phone numbers, emails, user IDs,
notification IDs, or provider message IDs as metric labels.

## Audit events

Expected audit events:

- `notification_delivery.retry`
- `notification_delivery.cancel`
- `notification_delivery.test_sms_queued`
- `notification_delivery.test_email_queued`
- `notification_rule.update` and `notification_rule.reset`, with the type and the new rule
- `notification_delivery.sms_sent`
- `notification_delivery.sms_retry`
- `notification_delivery.sms_failed`
- `ANNOUNCEMENT_PUBLISHED` with SMS queue metadata
- `ANNOUNCEMENT_SCHEDULED` with SMS metadata

Audit records intentionally do not include full SMS body content.
