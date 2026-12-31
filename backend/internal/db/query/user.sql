-- =====================================================
-- Users
-- =====================================================

-- name: UpsertUser :exec
INSERT INTO users (
    id,
    username,
    email,
    first_name,
    last_name,
    enabled,
    created_at,
    updated_at
)
VALUES (
    $1, $2, $3, $4, $5, $6, NOW(), NOW()
)
ON CONFLICT (id)
DO UPDATE SET
    username   = EXCLUDED.username,
    email      = EXCLUDED.email,
    first_name = EXCLUDED.first_name,
    last_name  = EXCLUDED.last_name,
    enabled    = EXCLUDED.enabled,
    updated_at = NOW();


-- name: GetUserByID :one
SELECT *
FROM users
WHERE id = $1;

-- name: GetUserByUsername :one
SELECT *
FROM users
WHERE LOWER(username) = LOWER(sqlc.arg(username))
LIMIT 1;

-- name: ListUsers :many
SELECT *
FROM users
ORDER BY created_at DESC;

-- name: UpdateUserEnabled :exec
UPDATE users
SET enabled = $2, updated_at = now()
WHERE id = $1;


-- name: DeleteUser :exec
DELETE FROM users
WHERE id = $1;

-- name: UserExists :one
SELECT EXISTS (
  SELECT 1 FROM users WHERE id = $1
);

-- name: RecordUserLogin :exec
-- Create a local row for a first sign-in; retain existing profile/access fields.
INSERT INTO users (id, username, email, first_name, last_name, enabled, last_login_at)
VALUES ($1, $2, $3, $4, $5, $6, NOW())
ON CONFLICT (id) DO UPDATE
SET last_login_at = GREATEST(users.last_login_at, EXCLUDED.last_login_at);
