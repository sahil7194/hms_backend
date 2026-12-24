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
-- Email alone identifies the user (unique among live rows).
SELECT * FROM users
WHERE LOWER(email) = LOWER(sqlc.arg('email')) AND deleted_at IS NULL;

-- name: GetUserByLogin :one
-- Login with email (case-insensitive) or E.164 phone number.
SELECT * FROM users
WHERE (LOWER(email) = LOWER(sqlc.arg('login')) OR phone_number = sqlc.arg('login'))
  AND deleted_at IS NULL
ORDER BY id
LIMIT 1;

-- name: TouchUserLogin :exec
UPDATE users SET last_login_at = sqlc.arg('now')
WHERE id = sqlc.arg('id');

-- name: UpdateUserPassword :exec
UPDATE users SET password_hash = sqlc.arg('password_hash'), updated_at = sqlc.arg('now')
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

-- name: ListUserRoles :many
SELECT r.id, r.code, r.name
FROM user_roles ur
JOIN roles r ON r.id = ur.role_id AND r.deleted_at IS NULL
WHERE ur.user_id = $1
ORDER BY r.id;

-- name: AssignUserRole :exec
INSERT INTO user_roles (user_id, role_id, created_at, created_by)
VALUES (sqlc.arg('user_id'), sqlc.arg('role_id'), sqlc.arg('now'), sqlc.narg('created_by'))
ON CONFLICT (user_id, role_id) DO NOTHING;

-- name: ListClinicUsers :many
SELECT * FROM users
WHERE clinic_id = sqlc.arg('clinic_id') AND deleted_at IS NULL
  AND (CAST(sqlc.narg('search') AS TEXT) IS NULL
       OR LOWER(name) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR LOWER(email) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR phone_number LIKE '%' || sqlc.narg('search') || '%')
  AND (CAST(sqlc.narg('is_active') AS BOOLEAN) IS NULL OR is_active = sqlc.narg('is_active'))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountClinicUsers :one
SELECT COUNT(*) FROM users
WHERE clinic_id = sqlc.arg('clinic_id') AND deleted_at IS NULL
  AND (CAST(sqlc.narg('search') AS TEXT) IS NULL
       OR LOWER(name) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR LOWER(email) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR phone_number LIKE '%' || sqlc.narg('search') || '%')
  AND (CAST(sqlc.narg('is_active') AS BOOLEAN) IS NULL OR is_active = sqlc.narg('is_active'));
