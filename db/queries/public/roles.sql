-- name: CreateRole :one
INSERT INTO roles (clinic_id, code, name, description, is_system, created_at, updated_at)
VALUES (sqlc.narg('clinic_id'), sqlc.arg('code'), sqlc.arg('name'), sqlc.narg('description'), sqlc.arg('is_system'),
        sqlc.arg('now'), sqlc.arg('now'))
RETURNING *;

-- name: GetRoleByCode :one
-- clinic_id NULL = platform role.
SELECT * FROM roles
WHERE COALESCE(clinic_id, 0) = COALESCE(CAST(sqlc.narg('clinic_id') AS BIGINT), 0)
  AND code = sqlc.arg('code') AND deleted_at IS NULL;

-- name: GrantPermission :exec
-- Adds one permission (by code) to a role; unknown codes are ignored.
INSERT INTO role_permissions (role_id, permission_id, created_at)
SELECT sqlc.arg('role_id'), p.id, sqlc.arg('now')
FROM permissions p
WHERE p.code = sqlc.arg('code')
ON CONFLICT (role_id, permission_id) DO NOTHING;
