-- =====================================================
-- Notifications
-- =====================================================

-- name: CreateNotification :one
INSERT INTO notifications (
  type,
  title,
  message,
  severity,
  target_role,
  metadata,
  audience
)
VALUES (
  $1, $2, $3, $4, $5, $6, $7
)
RETURNING *;


-- name: GetNotificationByID :one
SELECT *
FROM notifications
WHERE id = $1;








-- name: DeleteOldNotifications :exec
DELETE FROM notifications
WHERE created_at < NOW() - INTERVAL '90 days';



-- name: DeleteNotificationByID :exec
DELETE FROM notifications
WHERE id = $1;

-- =====================================================
-- A person's feed: notifications whose audience matches them, with their
-- own read and dismissed state.
-- =====================================================

-- name: ListInboxNotifications :many
SELECT
  n.id, n.type, n.title, n.message, n.severity, n.target_role, n.metadata,
  n.audience, n.created_at,
  (n.read OR s.read_at IS NOT NULL)::boolean AS is_read
FROM notifications n
LEFT JOIN notification_user_states s
  ON s.notification_id = n.id AND s.user_id = sqlc.arg(user_id)::text
WHERE n.audience = ANY(sqlc.arg(audiences)::text[])
  AND s.dismissed_at IS NULL
  AND (NOT sqlc.arg(unread_only)::boolean OR (NOT n.read AND s.read_at IS NULL))
ORDER BY n.created_at DESC, n.id DESC
LIMIT sqlc.arg(row_limit)::int OFFSET sqlc.arg(row_offset)::int;

-- name: CountInboxNotifications :one
SELECT COUNT(*)::bigint
FROM notifications n
LEFT JOIN notification_user_states s
  ON s.notification_id = n.id AND s.user_id = sqlc.arg(user_id)::text
WHERE n.audience = ANY(sqlc.arg(audiences)::text[])
  AND s.dismissed_at IS NULL
  AND (NOT sqlc.arg(unread_only)::boolean OR (NOT n.read AND s.read_at IS NULL));

-- name: GetInboxNotification :one
SELECT
  n.id, n.type, n.title, n.message, n.severity, n.target_role, n.metadata,
  n.audience, n.created_at,
  (n.read OR s.read_at IS NOT NULL)::boolean AS is_read
FROM notifications n
LEFT JOIN notification_user_states s
  ON s.notification_id = n.id AND s.user_id = sqlc.arg(user_id)::text
WHERE n.id = sqlc.arg(id)
  AND n.audience = ANY(sqlc.arg(audiences)::text[])
  AND s.dismissed_at IS NULL;

-- name: MarkInboxNotificationRead :execrows
INSERT INTO notification_user_states (notification_id, user_id, read_at)
SELECT n.id, sqlc.arg(user_id)::text, now()
FROM notifications n
WHERE n.id = sqlc.arg(id)
  AND n.audience = ANY(sqlc.arg(audiences)::text[])
ON CONFLICT (notification_id, user_id) DO UPDATE
SET read_at = COALESCE(notification_user_states.read_at, EXCLUDED.read_at),
    updated_at = now();

-- name: MarkAllInboxNotificationsRead :execrows
INSERT INTO notification_user_states (notification_id, user_id, read_at)
SELECT n.id, sqlc.arg(user_id)::text, now()
FROM notifications n
LEFT JOIN notification_user_states s
  ON s.notification_id = n.id AND s.user_id = sqlc.arg(user_id)::text
WHERE n.audience = ANY(sqlc.arg(audiences)::text[])
  AND NOT n.read
  AND s.read_at IS NULL
  AND s.dismissed_at IS NULL
ON CONFLICT (notification_id, user_id) DO UPDATE
SET read_at = COALESCE(notification_user_states.read_at, EXCLUDED.read_at),
    updated_at = now();

-- name: DismissInboxNotification :execrows
INSERT INTO notification_user_states (notification_id, user_id, read_at, dismissed_at)
SELECT n.id, sqlc.arg(user_id)::text, now(), now()
FROM notifications n
WHERE n.id = sqlc.arg(id)
  AND n.audience = ANY(sqlc.arg(audiences)::text[])
ON CONFLICT (notification_id, user_id) DO UPDATE
SET read_at = COALESCE(notification_user_states.read_at, EXCLUDED.read_at),
    dismissed_at = COALESCE(notification_user_states.dismissed_at, EXCLUDED.dismissed_at),
    updated_at = now();


-- name: DeleteNotificationsCreatedBefore :execrows
-- Deletes one batch of notifications older than the cutoff, oldest first.
-- Deliveries and per-person read state go with them (ON DELETE CASCADE).
DELETE FROM notifications
WHERE id IN (
  SELECT old.id
  FROM notifications old
  WHERE old.created_at < sqlc.arg(created_before)::timestamptz
  ORDER BY old.created_at
  LIMIT sqlc.arg(batch_size)::int
);

-- name: GetNotificationReads :one
-- How many people have read a notification, and when it was first read.
-- first_read_at is meaningless when read_count is 0.
SELECT
  COUNT(*)::int AS read_count,
  COALESCE(MIN(read_at), now())::timestamptz AS first_read_at
FROM notification_user_states
WHERE notification_id = sqlc.arg(notification_id)
  AND read_at IS NOT NULL;
