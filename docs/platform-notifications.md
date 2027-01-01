# Shared notification API v1

This page is the contract for application backends that send email through the
portal's shared notification API, and for the operators who run its workers. It
assumes a bound machine identity; see the [identity contract](platform-identity.md).

## Scope

This first shared notification adapter delivers plain-text email through the existing notification-delivery and email-outbox workers. It does not expose arbitrary templates, attachments, HTML, SMS, webhooks, or broadcast role audiences. Existing admin notification features keep their current behavior.

## Use email from an independently deployed application

Your backend can use this API without running inside the portal or opening a
portal browser session. It needs network access to the portal and Keycloak.

1. Register and activate your application, then bind a dedicated Keycloak
   service-account identity using the [platform client setup guide](integrations/platform-client.md#2-agree-the-identifiers-and-configure-the-portal).
   Grant `notifications:write` and `notifications:read` in both Keycloak and the
   portal binding. Add `identity:read` if you need identity/readiness checks.
2. The portal operator runs the full profile, configures its SMTP account and
   starts both delivery workers. SMTP credentials stay with the portal operator.
3. Your backend obtains a client-credentials token and submits the JSON below
   using the [Go client](integrations/platform-client.md) or any HTTP client.
   Keep its client secret on the backend. Authenticate and authorize your own
   users before allowing them to trigger an email.
4. Persist the returned notification ID alongside your business event. Reuse a
   stable event key and identical payload when retrying; poll the status resource
   to distinguish acceptance from SMTP completion. Treat 409 as a conflicting
   event payload, and respect `Retry-After` on 429.

Email uses the portal's configured sender. A caller cannot select another SMTP
account or override the sender. The public API currently accepts one recipient
and plain text; use links to your application's authenticated pages for detail.
See the [HTTP examples and error responses](integrations/platform-api.md#53-post-platformnotifications).

## Verify the complete email flow

Run `infra/scripts/test-platform-conformance.sh` with Docker and Go. Its isolated
full-profile portal, Keycloak, PostgreSQL, Redis and Mailpit exercise real machine
authentication, missing-scope denial, validation, idempotent replay, payload
conflicts and status reads. Notification checks must pass; they cannot silently
skip because email routes are absent. A separate Go-client test waits for
`status:SENT` and verifies the sender, recipient, plain-text body and one captured
SMTP message after replay. Mailpit keeps all fixture email local.

The CI workflow also runs this stack when shared email services, workers or their
configuration change. Unit tests guard against subjects, recipients and provider
errors leaking into platform queue diagnostics. Real-provider inbox delivery,
bounces and spam placement still need verification in your deployment; SMTP
acceptance is not an inbox receipt.

## Submit a notification

`POST /api/v1/platform/notifications`

Use a bound machine access token with `notifications:write` in both its Keycloak scope and registry grant. Send `Idempotency-Key` (1–128 letters/digits/dot/underscore/colon/hyphen, beginning with a letter/digit) and JSON:

```json
{
  "title": "Weekly report available",
  "message": "The test report is ready for review.",
  "recipient": {"email": "recipient@example.org", "name": "Report reviewer"}
}
```

The body is limited to 16 KiB, the title to 200 bytes, message to 10,000 bytes, name to 200 bytes, and email to 254 bytes. Titles/names cannot contain newlines; email must be a plain address. Leading/trailing whitespace is normalized. The authenticated binding determines application ownership; no caller-supplied application ID is used.

### Responses, idempotency and quota

The first submission returns 202 with the status resource and a Location header. Repeating the same application/key and normalized payload returns 200, the same ID, and `replayed:true`; a different payload returns 409. Different applications can independently use the same key. Up to 60 new requests per application per rolling minute are accepted; excess returns 429 and Retry-After. Replays do not consume new-request quota. Database locks serialize the quota and idempotency decisions across backend replicas, independently of Redis availability.

The application request, notification, delivery queue row and audit event commit together. An audit/queue failure rolls back everything. Submission rechecks current lifecycle, identity binding and write grant under transaction locks, so an already-authenticated request cannot enqueue after a completed suspension/revocation.

## Inspect delivery status

`GET /api/v1/platform/notifications/:id`

Requires `notifications:read`. Responses expose identifiers, channel, status, dispatch status, attempts and creation time, without message/recipient/provider-error details. A request owned by another application returns 404. Operators retain their existing admin delivery tooling.

### Status meanings and retries

A recipient who turned email off gets no email; the status is then `CANCELLED`. An email inside the recipient's quiet hours is held until they end (`PENDING` meanwhile).

`status` follows the existing delivery queue until email handoff, then follows the email outbox. `dispatchStatus:SENT` means handed to the email queue; it is not a claim that SMTP sent the message. `status:SENT` reflects the email worker's completed send, not a mailbox delivery/read receipt. `dispatchAttempts` and `deliveryAttempts` report the two retry stages separately. Both workers enforce bounded attempts, retry scheduling and failed-state handling. New rows allow five attempts at each stage. The email outbox waits 30 seconds, 2 minutes, then 5 minutes between SMTP attempts, so a short SMTP outage delays mail rather than failing it.

### Expiry and duplicate delivery

If existing cleanup removes delivery/outbox data, status becomes `EXPIRED`. The application request/idempotency mapping remains, and replay never recreates the message. There is no automatic expiry of idempotency keys in v1; operators must preserve these mappings for the required retry lifetime.

API retries do not duplicate queue inserts. The underlying worker/SMTP pipeline remains at-least-once: a worker crash after an external send or queue handoff can lead to duplicate transport delivery. Consumers must not treat email as an exactly-once business transaction.

## Operations and migration

The two notification routes are registered only in the full backend profile; with `PLATFORM_PROFILE=core` they are not served (`backend/internal/bootstrap/core_profile.go`). Apply migration 50 after identity migration 49. Enable the existing notification-delivery and email workers and configure SMTP before expecting delivery progress. Suspension prevents new submissions; previously accepted queue entries continue unless an operator cancels them through existing delivery controls. Never place patient details, tokens or secrets in operational audit fields.

The database integration tests cover concurrent replay, changed payload conflict, cross-application lookup, real outbox state, lifecycle/binding revocation, quota, retention and audit rollback. Run `make migrations-check` with Docker; this also runs in the `pr-check.yml` workflow.

Before rollback, stop producers and cancel/drain outstanding application deliveries, then roll back API consumers and migration 50. Queue records survive rollback, but the application ownership/idempotency table does not; preserve a database backup if rollback must retain those guarantees.
