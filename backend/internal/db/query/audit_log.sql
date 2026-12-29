	-- =====================================================
	-- AuditLogs
	-- =====================================================

-- name: CreateAuditLog :exec
INSERT INTO audit_logs (
    user_id, action, metadata
) VALUES (
    $1, $2, $3
);


-- name: FailedLoginsByUserInRange :many
SELECT user_id, COUNT(*) AS failure_count
FROM audit_logs
WHERE action = 'login'
  AND COALESCE((metadata->>'success')::boolean, false) = false
  AND created_at BETWEEN sqlc.arg(start_time) AND sqlc.arg(end_time)
GROUP BY user_id;


-- name: TopTenantsByLogins :many
SELECT
  metadata->>'tenant_id' AS tenant_id,
  COUNT(*) AS login_count
FROM audit_logs
WHERE action = 'login'
  AND (metadata->>'success')::boolean = true
  AND created_at BETWEEN sqlc.arg(start_time) AND sqlc.arg(end_time)
GROUP BY tenant_id
ORDER BY login_count DESC
LIMIT sqlc.arg(row_limit);


-- name: DeleteAuditLogsCreatedBefore :execrows
-- Deletes one batch of audit rows older than the cutoff, oldest first.
DELETE FROM audit_logs
WHERE id IN (
  SELECT old.id
  FROM audit_logs old
  WHERE old.created_at < sqlc.arg(created_before)::timestamptz
  ORDER BY old.created_at
  LIMIT sqlc.arg(batch_size)::int
);


-- name: FirstLoginForUser :one
SELECT created_at
FROM audit_logs
WHERE user_id = sqlc.arg(user_id)::uuid
  AND action = 'login'
ORDER BY created_at ASC
LIMIT 1;


-- name: InactiveUsersSince :many
SELECT u.*
FROM users u
LEFT JOIN LATERAL (
    SELECT created_at
    FROM audit_logs a
    WHERE a.user_id = u.id
      AND a.action = 'login'
      AND (a.metadata->>'success')::boolean = true
    ORDER BY created_at DESC
    LIMIT 1
) last_login ON TRUE
WHERE last_login.created_at IS NULL
   OR last_login.created_at < NOW() - INTERVAL '30 days';


-- name: ActiveUsersPerClientThisWeek :many
SELECT
  metadata->>'client_id' AS client_id,
  COUNT(DISTINCT user_id) AS active_users
FROM audit_logs
WHERE action = 'login'
  AND COALESCE((metadata->>'success')::boolean, false) = true
  AND created_at >= DATE_TRUNC('week', CURRENT_DATE)
GROUP BY client_id;


-- name: UserAgentStatsInRange :many
SELECT
  metadata->>'user_agent' AS user_agent,
  COUNT(*) AS count
FROM audit_logs
WHERE action = 'login'
  AND created_at BETWEEN sqlc.arg(start_time) AND sqlc.arg(end_time)
GROUP BY user_agent
ORDER BY count DESC;


-- name: RecentFailedSignIns :many
-- Include the current event name and historical login events; require an explicit failure.
SELECT a.id, a.created_at,
       COALESCE(NULLIF(u.username, ''), NULLIF(a.metadata->>'username', ''), 'Unknown user')::text AS username,
       COALESCE(a.metadata->>'client_id', '')::text AS client_id,
       COALESCE(a.metadata->>'ip', '')::text AS ip,
       COUNT(*) OVER()::bigint AS total
FROM audit_logs a
LEFT JOIN users u ON u.id = a.user_id
WHERE a.action IN ('auth.login', 'login')
  AND a.metadata->>'success' = 'false'
  AND a.created_at >= sqlc.arg(start_time)::timestamptz
  AND a.created_at < sqlc.arg(end_time)::timestamptz
ORDER BY a.created_at DESC, a.id DESC
LIMIT 20;
