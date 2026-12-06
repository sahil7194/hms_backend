-- Queries must run on both PostgreSQL and SQLite:
--   * pass times from Go (no now()), use CAST(x AS type) not x::type,
--   * LOWER(a) = LOWER(b) / LIKE instead of ILIKE.

-- name: CreateUser :one
INSERT INTO users (clinic_id, name, email, phone_number, password_hash, is_active, created_by, updated_by, created_at, updated_at)
VALUES (sqlc.narg('clinic_id'), sqlc.arg('name'), sqlc.arg('email'), sqlc.narg('phone_number'), sqlc.arg('password_hash'),
        sqlc.arg('is_active'), sqlc.narg('created_by'), sqlc.narg('created_by'), sqlc.arg('now'), sqlc.arg('now'))
RETURNING *;

-- name: GetUserByID :one
SELECT * FROM users
WHERE id = $1 AND deleted_at IS NULL;

-- name: GetUserByEmail :one
-- Login lookup: email alone identifies the user (unique among live rows).
SELECT * FROM users
WHERE LOWER(email) = LOWER(sqlc.arg('email')) AND deleted_at IS NULL;

-- name: TouchUserLogin :exec
UPDATE users SET last_login_at = sqlc.arg('now')
WHERE id = sqlc.arg('id');

-- name: ListUserPermissionCodes :many
-- Permission codes put in the access token at login / refresh.
SELECT DISTINCT p.code
FROM user_roles ur
JOIN roles r             ON r.id = ur.role_id AND r.deleted_at IS NULL
JOIN role_permissions rp ON rp.role_id = r.id
JOIN permissions p       ON p.id = rp.permission_id
WHERE ur.user_id = $1
ORDER BY p.code;
