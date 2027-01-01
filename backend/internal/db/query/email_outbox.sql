-- name: CreateEmailOutbox :one
INSERT INTO email_outbox (
  message_id,
  from_address,
  to_addresses,
  cc_addresses,
  bcc_addresses,
  reply_to_addresses,
  subject,
  text_body,
  html_body,
  template_name,
  template_data,
  attachments,
  headers,
  metadata,
  status,
  attempts,
  max_attempts,
  scheduled_at
)
VALUES (
  sqlc.arg(message_id),
  sqlc.arg(from_address),
  sqlc.arg(to_addresses),
  sqlc.arg(cc_addresses),
  sqlc.arg(bcc_addresses),
  sqlc.arg(reply_to_addresses),
  sqlc.arg(subject),
  sqlc.arg(text_body),
  sqlc.arg(html_body),
  sqlc.arg(template_name),
  sqlc.arg(template_data),
  sqlc.arg(attachments),
  sqlc.arg(headers),
  sqlc.arg(metadata),
  COALESCE(sqlc.narg(status), 'PENDING'),
  COALESCE(sqlc.narg(attempts), 0),
  COALESCE(sqlc.narg(max_attempts), 5),
  sqlc.arg(scheduled_at)
)
RETURNING *;


-- name: GetEmailOutboxByID :one
SELECT *
FROM email_outbox
WHERE id = $1
LIMIT 1;


-- name: ListEmailOutbox :many
SELECT *
FROM email_outbox
ORDER BY created_at DESC
LIMIT $1 OFFSET $2;


-- name: ListEmailOutboxByStatus :many
SELECT *
FROM email_outbox
WHERE status = $1
ORDER BY created_at ASC
LIMIT $2 OFFSET $3;

-- name: ClaimEmailOutboxBatch :many
WITH picked AS (
  SELECT id
  FROM email_outbox
  WHERE status IN ('PENDING', 'RETRYING')
    AND (scheduled_at IS NULL OR scheduled_at <= now())
    AND attempts < max_attempts
  ORDER BY created_at ASC
  LIMIT $1
  FOR UPDATE SKIP LOCKED
)
UPDATE email_outbox eo
SET status = 'PROCESSING',
    locked_at = now(),
    updated_at = now()
FROM picked
WHERE eo.id = picked.id
RETURNING eo.*;

-- name: MarkEmailOutboxSent :exec
-- A private email (one carrying a link that works without signing in) keeps
-- no content once sent, so the link does not stay readable in the outbox.
UPDATE email_outbox
SET status = 'SENT',
    sent_at = now(),
    locked_at = NULL,
    text_body = CASE WHEN metadata->>'private' = 'true' THEN NULL ELSE text_body END,
    html_body = CASE WHEN metadata->>'private' = 'true' THEN NULL ELSE html_body END,
    template_data = CASE WHEN metadata->>'private' = 'true' THEN NULL ELSE template_data END,
    updated_at = now()
WHERE id = $1;

-- name: MarkEmailOutboxRetry :exec
-- The email is not claimed again until the backoff has passed, so a short SMTP
-- outage does not use up every attempt within a few polls.
UPDATE email_outbox
SET
  status = 'RETRYING',
  attempts = sqlc.arg(attempts),
  last_error = sqlc.arg(last_error),
  scheduled_at = now() + make_interval(secs => sqlc.arg(retry_after_seconds)::double precision),
  locked_at = NULL,
  updated_at = now()
WHERE id = sqlc.arg(id);

-- name: MarkEmailOutboxFailed :exec
UPDATE email_outbox
SET
  status = 'FAILED',
  attempts = sqlc.arg(attempts),
  last_error = sqlc.arg(last_error),
  locked_at = NULL,
  updated_at = now()
WHERE id = sqlc.arg(id);

-- name: RequeueFailedEmailOutbox :execrows
-- An administrator's retry puts a FAILED email back in the queue with a fresh
-- set of attempts. Only FAILED rows qualify, so retrying an email that is
-- queued, sending or already sent cannot send it twice.
UPDATE email_outbox
SET
  status = 'PENDING',
  attempts = 0,
  scheduled_at = NULL,
  locked_at = NULL,
  updated_at = now()
WHERE id = $1
  AND status = 'FAILED';

-- name: ReleaseEmailOutboxClaims :exec
-- Hands back emails the worker claimed but did not try, because it is stopping
-- or the mail server asked it to wait, without using an attempt.
UPDATE email_outbox
SET
  status = CASE WHEN attempts = 0 THEN 'PENDING' ELSE 'RETRYING' END,
  locked_at = NULL,
  updated_at = now()
WHERE id = ANY(sqlc.arg(ids)::uuid[])
  AND status = 'PROCESSING';

-- name: ResetStuckEmailOutboxJobs :execrows
-- Releases emails left PROCESSING by a worker that stopped mid-batch. The
-- interrupted send counts as an attempt, so an email that keeps crashing the
-- worker ends FAILED instead of looping; a batch never runs anywhere near 15
-- minutes (20 sends with a 15-second SMTP timeout each).
UPDATE email_outbox
SET
  status = CASE WHEN attempts + 1 >= max_attempts THEN 'FAILED' ELSE 'RETRYING' END,
  attempts = attempts + 1,
  last_error = 'Sending was interrupted: the worker stopped before finishing',
  locked_at = NULL,
  updated_at = now()
WHERE status = 'PROCESSING'
  AND COALESCE(locked_at, updated_at) < now() - interval '15 minutes';


-- name: DeleteEmailOutboxByID :exec
DELETE FROM email_outbox
WHERE id = $1;

-- name: DeleteFinishedEmailOutboxBatch :execrows
-- Deletes up to batch_size emails that finished before finished_before: SENT
-- ones by when they were sent, FAILED and CANCELLED ones by when they last
-- changed. A failed or cancelled email whose notification delivery still
-- exists is kept, because the delivery reads its outcome from it (a SENT one
-- reads the same without it).
DELETE FROM email_outbox
WHERE id IN (
  SELECT e.id
  FROM email_outbox e
  WHERE (e.status = 'SENT' AND e.sent_at < sqlc.arg(finished_before))
     OR (
       e.status IN ('FAILED', 'CANCELLED')
       AND e.updated_at < sqlc.arg(finished_before)
       AND NOT EXISTS (
         SELECT 1
         FROM notification_deliveries d
         WHERE d.id = CASE
           WHEN e.metadata->>'delivery_id' ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
           THEN (e.metadata->>'delivery_id')::uuid
         END
       )
     )
  LIMIT sqlc.arg(batch_size)
);
