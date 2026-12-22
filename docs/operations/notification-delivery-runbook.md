# Notification delivery runbook

This runbook covers operational handling for notification delivery failures across in-app,
email, SMS, and future webhook channels. It is for operators and administrators with access to the delivery dashboard.

## Dashboard

Open:

```text
/admin/notifications/deliveries
```

Required permissions:

- `notifications:read` to view deliveries and metrics
- `notifications:write` to retry, cancel, or send test SMS

## Which notifications send email

Admin alerts are emailed to `SYSTEM_ADMIN_EMAIL` only when someone has to act. The rule is in
`backend/internal/service/notification_email_policy.go`:

| Emailed | Type |
|---|---|
| New account request, with the answers | `ACCOUNT_REQUESTED` |
| Backup failed | `BACKUP_FAILED` |
| Client deleted, client secret rotated | `CLIENT_DELETED`, `CLIENT_SECRET_ROTATED` |
| Account locked, suspicious sign-in | `ACCOUNT_LOCKED`, `SUSPICIOUS_LOGIN` |
| Repeated failed sign-ins: 5 from one IP address within 15 minutes, one email per burst | `LOGIN_FAILED_REPEATED` |
| Application access removal incomplete | `IDENTITY_SYNC_REVOCATION_INCOMPLETE` |
| Import failed, surveillance alert import failed | `IMPORT_FAILED`, `SURVEILLANCE_ALERT_IMPORT_FAILED` |
| Policy violation | `POLICY_VIOLATION` |

Every other admin alert, such as documents, templates, users, roles and restarts, is in-app only.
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

- status is `FAILED`, `RETRY`, `PENDING`, or `CANCELLED` (the dashboard disables the button for
  other statuses; the API itself rejects only `SENT`)
- the underlying provider/network issue has been corrected

The dashboard action calls:

```http
POST /api/v1/admin/notifications/deliveries/:deliveryID/retry
```

Retry moves the delivery to `RETRY`, schedules immediate processing and increments `attempts`.
If the delivery had already reached `max_attempts`, it returns to `FAILED` after one more failed
attempt.

## Cancel a delivery

Use cancel when:

- the message should not be delivered
- the delivery is still `PENDING`, `RETRY`, or `PROCESSING` (the dashboard disables the button for
  other statuses; the API itself rejects only `SENT`)

The dashboard action calls:

```http
POST /api/v1/admin/notifications/deliveries/:deliveryID/cancel
```

`SENT` deliveries cannot be retried or cancelled; the API returns `409 INVALID_DELIVERY_STATE`.

## Send a test SMS

Use test SMS after provider configuration changes:

1. Open the admin delivery dashboard.
2. Click **Send test SMS**.
3. Enter a test phone number and message.
4. Confirm a new SMS delivery appears (the test also creates an in-app delivery).
5. Confirm it transitions to `SENT`.

The request is rejected with `503 SMS_DISABLED` when `SMS_ENABLED=false`.

## Stuck processing deliveries

Deliveries left in `PROCESSING` are not reclaimed automatically. If a delivery stays in
`PROCESSING`:

1. Check if the backend worker is running.
2. Check backend logs around the last `locked_at` timestamp.
3. If the delivery is safe to reprocess, cancel it and then retry it (the dashboard does not offer
   retry for `PROCESSING` deliveries; the retry API accepts them).
4. If the notification should no longer be sent, use cancel.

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
- `notification_delivery.sms_sent`
- `notification_delivery.sms_retry`
- `notification_delivery.sms_failed`
- `ANNOUNCEMENT_PUBLISHED` with SMS queue metadata
- `ANNOUNCEMENT_SCHEDULED` with SMS metadata

Audit records intentionally do not include full SMS body content.
