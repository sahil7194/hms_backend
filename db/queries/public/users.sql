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

-- name: ListUsers :many
-- Every filter is optional. sort: name | -name | created_at | -created_at (default -created_at).
SELECT u.* FROM users u
WHERE u.deleted_at IS NULL
  AND (CAST(sqlc.narg('clinic_id') AS BIGINT) IS NULL OR u.clinic_id = sqlc.narg('clinic_id'))
  AND (CAST(sqlc.narg('is_platform') AS BOOLEAN) IS NULL OR (u.clinic_id IS NULL) = sqlc.narg('is_platform'))
  AND (CAST(sqlc.narg('search') AS TEXT) IS NULL
       OR LOWER(u.name) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR LOWER(u.email) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR u.phone_number LIKE '%' || sqlc.narg('search') || '%')
  AND (CAST(sqlc.narg('is_active') AS BOOLEAN) IS NULL OR u.is_active = sqlc.narg('is_active'))
  AND (CAST(sqlc.narg('role_id') AS BIGINT) IS NULL
       OR EXISTS (SELECT 1 FROM user_roles ur WHERE ur.user_id = u.id AND ur.role_id = sqlc.narg('role_id')))
ORDER BY
  CASE WHEN CAST(sqlc.arg('sort') AS TEXT) = 'name' THEN u.name END ASC,
  CASE WHEN CAST(sqlc.arg('sort') AS TEXT) = '-name' THEN u.name END DESC,
  CASE WHEN CAST(sqlc.arg('sort') AS TEXT) = 'created_at' THEN u.created_at END ASC,
  u.created_at DESC, u.id DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountUsers :one
SELECT COUNT(*) FROM users u
WHERE u.deleted_at IS NULL
  AND (CAST(sqlc.narg('clinic_id') AS BIGINT) IS NULL OR u.clinic_id = sqlc.narg('clinic_id'))
  AND (CAST(sqlc.narg('is_platform') AS BOOLEAN) IS NULL OR (u.clinic_id IS NULL) = sqlc.narg('is_platform'))
  AND (CAST(sqlc.narg('search') AS TEXT) IS NULL
       OR LOWER(u.name) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR LOWER(u.email) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR u.phone_number LIKE '%' || sqlc.narg('search') || '%')
  AND (CAST(sqlc.narg('is_active') AS BOOLEAN) IS NULL OR u.is_active = sqlc.narg('is_active'))
  AND (CAST(sqlc.narg('role_id') AS BIGINT) IS NULL
       OR EXISTS (SELECT 1 FROM user_roles ur WHERE ur.user_id = u.id AND ur.role_id = sqlc.narg('role_id')));

-- name: UpdateUser :exec
UPDATE users
SET name = sqlc.arg('name'), email = sqlc.arg('email'), phone_number = sqlc.narg('phone_number'),
    is_active = sqlc.arg('is_active'), updated_by = sqlc.narg('updated_by'), updated_at = sqlc.arg('now')
WHERE id = sqlc.arg('id') AND deleted_at IS NULL;

-- name: SoftDeleteUser :exec
UPDATE users SET deleted_at = sqlc.arg('now'), updated_by = sqlc.narg('updated_by'), updated_at = sqlc.arg('now')
WHERE id = sqlc.arg('id') AND deleted_at IS NULL;

-- name: ListUserRoleAssignments :many
SELECT r.id, r.code, r.name, ur.created_at AS assigned_at, ur.created_by AS assigned_by, b.name AS assigned_by_name
FROM user_roles ur
JOIN roles r      ON r.id = ur.role_id AND r.deleted_at IS NULL
LEFT JOIN users b ON b.id = ur.created_by
WHERE ur.user_id = sqlc.arg('user_id')
ORDER BY r.id;

-- name: RemoveUserRole :exec
DELETE FROM user_roles
WHERE user_id = sqlc.arg('user_id') AND role_id = sqlc.arg('role_id');

-- name: CountActiveAdmins :one
-- Active holders of clinic_admin (one clinic) or platform_admin (clinic_id NULL).
SELECT COUNT(DISTINCT u.id)
FROM users u
JOIN user_roles ur ON ur.user_id = u.id
JOIN roles r       ON r.id = ur.role_id AND r.deleted_at IS NULL
WHERE u.deleted_at IS NULL AND u.is_active
  AND COALESCE(u.clinic_id, 0) = COALESCE(CAST(sqlc.narg('clinic_id') AS BIGINT), 0)
  AND r.code IN ('clinic_admin', 'platform_admin') AND r.is_system;
