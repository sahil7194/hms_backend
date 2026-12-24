-- name: CreatePasswordReset :exec
INSERT INTO password_resets (user_id, token_hash, expires_at, created_at)
VALUES (sqlc.arg('user_id'), sqlc.arg('token_hash'), sqlc.arg('expires_at'), sqlc.arg('now'));

-- name: InvalidatePasswordResets :exec
-- A new link makes older unused ones useless.
UPDATE password_resets SET used_at = sqlc.arg('now')
WHERE user_id = sqlc.arg('user_id') AND used_at IS NULL;

-- name: GetValidPasswordReset :one
SELECT pr.id, pr.user_id, pr.expires_at, u.email
FROM password_resets pr
JOIN users u ON u.id = pr.user_id AND u.deleted_at IS NULL AND u.is_active
WHERE pr.token_hash = sqlc.arg('token_hash') AND pr.used_at IS NULL AND pr.expires_at > sqlc.arg('now');

-- name: MarkPasswordResetUsed :exec
UPDATE password_resets SET used_at = sqlc.arg('now')
WHERE id = sqlc.arg('id');
