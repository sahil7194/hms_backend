-- name: CreateSession :one
INSERT INTO user_sessions (user_id, refresh_token_hash, user_agent, ip_address, expires_at, created_at)
VALUES (sqlc.arg('user_id'), sqlc.arg('refresh_token_hash'), sqlc.narg('user_agent'), sqlc.narg('ip_address'),
        sqlc.arg('expires_at'), sqlc.arg('now'))
RETURNING *;

-- name: GetActiveSessionByHash :one
SELECT * FROM user_sessions
WHERE refresh_token_hash = sqlc.arg('refresh_token_hash')
  AND revoked_at IS NULL AND expires_at > sqlc.arg('now');

-- name: RotateSession :exec
-- New refresh token on the same row, so the session id (and "is_current") stays stable.
UPDATE user_sessions
SET refresh_token_hash = sqlc.arg('refresh_token_hash'), expires_at = sqlc.arg('expires_at')
WHERE id = sqlc.arg('id') AND revoked_at IS NULL;

-- name: ListActiveSessions :many
SELECT * FROM user_sessions
WHERE user_id = sqlc.arg('user_id') AND revoked_at IS NULL AND expires_at > sqlc.arg('now')
ORDER BY created_at DESC, id DESC;

-- name: RevokeSession :execrows
UPDATE user_sessions SET revoked_at = sqlc.arg('now')
WHERE id = sqlc.arg('id') AND user_id = sqlc.arg('user_id') AND revoked_at IS NULL;

-- name: RevokeSessionByHash :execrows
UPDATE user_sessions SET revoked_at = sqlc.arg('now')
WHERE refresh_token_hash = sqlc.arg('refresh_token_hash') AND user_id = sqlc.arg('user_id') AND revoked_at IS NULL;

-- name: RevokeOtherSessions :execrows
UPDATE user_sessions SET revoked_at = sqlc.arg('now')
WHERE user_id = sqlc.arg('user_id') AND id <> sqlc.arg('keep_id') AND revoked_at IS NULL;

-- name: RevokeAllSessions :exec
UPDATE user_sessions SET revoked_at = sqlc.arg('now')
WHERE user_id = sqlc.arg('user_id') AND revoked_at IS NULL;
