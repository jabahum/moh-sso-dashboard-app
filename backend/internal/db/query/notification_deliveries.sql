-- =====================================================
-- Notification Deliveries
-- =====================================================

-- name: CreateNotificationDelivery :one
INSERT INTO notification_deliveries (
  notification_id,
  channel,
  status,
  recipient,
  template_name,
  template_data,
  payload,
  scheduled_at,
  attempts,
  max_attempts
)
VALUES (
  $1,
  $2,
  COALESCE(sqlc.narg('delivery_status'), 'PENDING'),
  $3,
  $4,
  $5,
  $6,
  $7,
  0,
  COALESCE(sqlc.narg('delivery_max_attempts'), 5)
)
RETURNING *;


-- name: ListNotificationDeliveriesByNotificationID :many
-- One page of a notification's deliveries, oldest first. An announcement can
-- have thousands, so the list is always paged.
SELECT *
FROM notification_deliveries
WHERE notification_id = sqlc.arg(notification_id)
ORDER BY created_at ASC, id ASC
LIMIT sqlc.arg(row_limit)::int OFFSET sqlc.arg(row_offset)::int;


-- name: CountNotificationDeliveriesByNotificationID :one
SELECT COUNT(*)::bigint
FROM notification_deliveries
WHERE notification_id = $1;


-- name: GetNotificationDeliveryByID :one
SELECT *
FROM notification_deliveries
WHERE id = $1;


-- name: ClaimPendingNotificationDeliveries :many
WITH next_deliveries AS (
  SELECT nd.id
  FROM notification_deliveries nd
  WHERE
    nd.channel = $1
    AND nd.status IN ('PENDING', 'RETRY')
    AND (nd.scheduled_at IS NULL OR nd.scheduled_at <= now())
  ORDER BY nd.scheduled_at NULLS FIRST, nd.created_at ASC
  LIMIT $2
  FOR UPDATE SKIP LOCKED
)
UPDATE notification_deliveries nd
SET
  status = 'PROCESSING',
  locked_at = now(),
  updated_at = now()
FROM next_deliveries next
WHERE nd.id = next.id
RETURNING nd.*;


-- name: MarkNotificationDeliverySent :exec
UPDATE notification_deliveries
SET
  status = 'SENT',
  sent_at = now(),
  locked_at = NULL,
  last_error = NULL,
  updated_at = now()
WHERE id = $1
  AND status = 'PROCESSING';


-- name: MarkNotificationDeliveryRetry :exec
-- The worker's own outcome: it only applies while the worker still holds the
-- delivery, so it never overwrites a state set in the meantime.
UPDATE notification_deliveries
SET
  status = 'RETRY',
  attempts = attempts + 1,
  locked_at = NULL,
  last_error = $2,
  scheduled_at = now() + ($3::text)::interval,
  updated_at = now()
WHERE id = $1
  AND status = 'PROCESSING';


-- name: MarkNotificationDeliveryFailed :exec
UPDATE notification_deliveries
SET
  status = 'FAILED',
  attempts = attempts + 1,
  locked_at = NULL,
  last_error = $2,
  updated_at = now()
WHERE id = $1
  AND status = 'PROCESSING';


-- name: CancelNotificationDelivery :execrows
-- An administrator's cancel. Only a delivery still waiting qualifies: one a
-- worker is sending cannot be stopped, and one already finished stays as it is.
UPDATE notification_deliveries
SET
  status = 'CANCELLED',
  locked_at = NULL,
  updated_at = now()
WHERE id = $1
  AND status IN ('PENDING', 'RETRY');


-- name: RequeueNotificationDelivery :execrows
-- An administrator's retry: a waiting delivery is sent at once and a FAILED one
-- is queued again with a fresh set of attempts. A delivery being sent, already
-- sent or cancelled is left alone, so a retry can never send a message twice
-- or send one that was withdrawn.
UPDATE notification_deliveries
SET
  status = 'RETRY',
  attempts = CASE WHEN status = 'FAILED' THEN 0 ELSE attempts END,
  last_error = 'Manually queued for retry',
  scheduled_at = now(),
  locked_at = NULL,
  updated_at = now()
WHERE id = $1
  AND status IN ('PENDING', 'RETRY', 'FAILED');


-- name: ReleaseNotificationDeliveries :exec
-- Hands back deliveries a stopping worker claimed but did not try, without
-- using an attempt.
UPDATE notification_deliveries
SET
  status = CASE WHEN attempts = 0 THEN 'PENDING' ELSE 'RETRY' END,
  locked_at = NULL,
  updated_at = now()
WHERE id = ANY(sqlc.arg(ids)::uuid[])
  AND status = 'PROCESSING';


-- name: ResetStuckNotificationDeliveries :execrows
-- Releases deliveries of one channel left PROCESSING by a worker that died
-- mid-send. An email is queued again, counting the interrupted try as an
-- attempt. An SMS is marked FAILED instead: it may have gone out already, and
-- sending it again would text the person twice and cost twice, so an
-- administrator decides whether to retry it.
UPDATE notification_deliveries
SET
  status = CASE
    WHEN channel = 'sms' OR attempts + 1 >= max_attempts THEN 'FAILED'
    ELSE 'RETRY'
  END,
  attempts = attempts + 1,
  last_error = CASE
    WHEN channel = 'sms' THEN 'Sending was interrupted: the SMS may or may not have gone out, so it is not retried automatically'
    ELSE 'Sending was interrupted: the worker stopped before finishing'
  END,
  locked_at = NULL,
  updated_at = now()
WHERE channel = sqlc.arg(channel)
  AND status = 'PROCESSING'
  AND COALESCE(locked_at, updated_at) < now() - interval '15 minutes';


-- name: CountPendingNotificationDeliveriesByChannel :one
SELECT COUNT(*)::bigint
FROM notification_deliveries
WHERE
  channel = $1
  AND status IN ('PENDING', 'RETRY')
  AND (scheduled_at IS NULL OR scheduled_at <= now());


-- name: ListNotificationDeliveries :many
SELECT nd.*
FROM notification_deliveries nd
WHERE
  (
    sqlc.narg('filter_channel')::text IS NULL
    OR nd.channel = sqlc.narg('filter_channel')::text
  )
  AND (
    sqlc.narg('filter_status')::text IS NULL
    OR notification_delivery_outcome(nd.id, nd.channel, nd.status) = sqlc.narg('filter_status')::text
  )
  AND (
    sqlc.narg('filter_search')::text IS NULL
    OR nd.id::text ILIKE '%' || sqlc.narg('filter_search')::text || '%'
    OR nd.notification_id::text ILIKE '%' || sqlc.narg('filter_search')::text || '%'
    OR nd.recipient::text ILIKE '%' || sqlc.narg('filter_search')::text || '%'
    OR COALESCE(nd.provider_message_id, '') ILIKE '%' || sqlc.narg('filter_search')::text || '%'
  )
ORDER BY nd.created_at DESC
LIMIT $1 OFFSET $2;


-- name: CountNotificationDeliveries :one
SELECT COUNT(*)::bigint
FROM notification_deliveries nd
WHERE
  (
    sqlc.narg('filter_channel')::text IS NULL
    OR nd.channel = sqlc.narg('filter_channel')::text
  )
  AND (
    sqlc.narg('filter_status')::text IS NULL
    OR notification_delivery_outcome(nd.id, nd.channel, nd.status) = sqlc.narg('filter_status')::text
  )
  AND (
    sqlc.narg('filter_search')::text IS NULL
    OR nd.id::text ILIKE '%' || sqlc.narg('filter_search')::text || '%'
    OR nd.notification_id::text ILIKE '%' || sqlc.narg('filter_search')::text || '%'
    OR nd.recipient::text ILIKE '%' || sqlc.narg('filter_search')::text || '%'
    OR COALESCE(nd.provider_message_id, '') ILIKE '%' || sqlc.narg('filter_search')::text || '%'
  );


-- name: ListNotificationDeliveryMetrics :many
-- Counts each delivery by the outcome it reached (see notification_delivery_outcome).
SELECT
  d.channel,
  COALESCE(d.provider, '')::text AS provider,
  COUNT(*)::bigint AS total,
  COUNT(*) FILTER (WHERE d.outcome = 'PENDING')::bigint AS pending,
  COUNT(*) FILTER (WHERE d.outcome = 'PROCESSING')::bigint AS processing,
  COUNT(*) FILTER (WHERE d.outcome = 'SENT')::bigint AS sent,
  COUNT(*) FILTER (WHERE d.outcome = 'FAILED')::bigint AS failed,
  COUNT(*) FILTER (WHERE d.outcome = 'RETRY')::bigint AS retry,
  COUNT(*) FILTER (WHERE d.outcome = 'CANCELLED')::bigint AS cancelled,
  COALESCE(
    AVG(EXTRACT(EPOCH FROM (d.sent_at - d.created_at)))
      FILTER (WHERE d.sent_at IS NOT NULL),
    0
  )::double precision AS avg_processing_seconds
FROM (
  SELECT
    nd.channel,
    nd.provider,
    nd.sent_at,
    nd.created_at,
    notification_delivery_outcome(nd.id, nd.channel, nd.status)::text AS outcome
  FROM notification_deliveries nd
) d
GROUP BY d.channel, COALESCE(d.provider, '')
ORDER BY d.channel ASC, provider ASC;


-- name: ListEmailOutboxForDeliveries :many
-- The newest outbox email for each of the given email deliveries.
SELECT DISTINCT ON (e.metadata->>'delivery_id')
  (e.metadata->>'delivery_id')::text AS delivery_id,
  e.id,
  e.status,
  e.attempts,
  e.max_attempts,
  e.last_error,
  e.sent_at
FROM email_outbox e
WHERE e.metadata ? 'delivery_id'
  AND e.metadata->>'delivery_id' = ANY(sqlc.arg(delivery_ids)::text[])
ORDER BY e.metadata->>'delivery_id', e.created_at DESC;

-- name: RecallAnnouncementDeliveries :one
-- Withdraws the email and SMS of a deleted announcement that are not sent
-- yet: queued deliveries are cancelled, and emails already handed to the
-- outbox but not yet picked up are cancelled there. Deliveries a worker is
-- sending right now are left alone. Returns how many were withdrawn.
WITH targets AS (
  SELECT d.id
  FROM notification_deliveries d
  JOIN notifications n ON n.id = d.notification_id
  WHERE n.metadata ? 'announcement_id'
    AND n.metadata->>'announcement_id' = sqlc.arg(announcement_id)::text
    AND n.type = 'ANNOUNCEMENT_PUBLISHED'
    AND d.channel IN ('email', 'sms')
),
cancelled AS (
  UPDATE notification_deliveries
  SET status = 'CANCELLED', locked_at = NULL, updated_at = now()
  WHERE id IN (SELECT id FROM targets)
    AND status IN ('PENDING', 'RETRY')
  RETURNING id
),
outbox AS (
  UPDATE email_outbox
  SET status = 'CANCELLED',
      last_error = 'Withdrawn: the announcement was deleted',
      locked_at = NULL,
      updated_at = now()
  WHERE metadata ? 'delivery_id'
    AND metadata->>'delivery_id' IN (SELECT id::text FROM targets)
    AND status IN ('PENDING', 'RETRYING')
  RETURNING id
)
SELECT ((SELECT count(*) FROM cancelled) + (SELECT count(*) FROM outbox))::bigint AS withdrawn;
