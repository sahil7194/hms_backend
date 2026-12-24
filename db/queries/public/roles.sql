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

-- name: GetRole :one
-- clinic_id NULL = platform role; a role of another clinic is not found.
SELECT * FROM roles
WHERE id = sqlc.arg('id') AND deleted_at IS NULL
  AND COALESCE(clinic_id, 0) = COALESCE(CAST(sqlc.narg('clinic_id') AS BIGINT), 0);

-- name: LockPlatformAdminRole :execrows
-- Same job as LockClinic, for platform users and roles.
UPDATE roles SET updated_at = updated_at
WHERE clinic_id IS NULL AND code = 'platform_admin' AND deleted_at IS NULL;

-- name: ListRoles :many
-- sort: name | -name | created_at | -created_at.
SELECT r.*,
       (SELECT COUNT(*) FROM user_roles ur JOIN users u ON u.id = ur.user_id AND u.deleted_at IS NULL
        WHERE ur.role_id = r.id) AS users_count
FROM roles r
WHERE r.deleted_at IS NULL
  AND COALESCE(r.clinic_id, 0) = COALESCE(CAST(sqlc.narg('clinic_id') AS BIGINT), 0)
  AND (CAST(sqlc.narg('search') AS TEXT) IS NULL
       OR LOWER(r.name) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR LOWER(r.code) LIKE '%' || LOWER(sqlc.narg('search')) || '%')
  AND (CAST(sqlc.narg('is_system') AS BOOLEAN) IS NULL OR r.is_system = sqlc.narg('is_system'))
ORDER BY
  CASE WHEN CAST(sqlc.arg('sort') AS TEXT) = 'name' THEN r.name END ASC,
  CASE WHEN CAST(sqlc.arg('sort') AS TEXT) = '-name' THEN r.name END DESC,
  CASE WHEN CAST(sqlc.arg('sort') AS TEXT) = '-created_at' THEN r.created_at END DESC,
  r.created_at, r.id
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountRoles :one
SELECT COUNT(*) FROM roles r
WHERE r.deleted_at IS NULL
  AND COALESCE(r.clinic_id, 0) = COALESCE(CAST(sqlc.narg('clinic_id') AS BIGINT), 0)
  AND (CAST(sqlc.narg('search') AS TEXT) IS NULL
       OR LOWER(r.name) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR LOWER(r.code) LIKE '%' || LOWER(sqlc.narg('search')) || '%')
  AND (CAST(sqlc.narg('is_system') AS BOOLEAN) IS NULL OR r.is_system = sqlc.narg('is_system'));

-- name: CountRoleUsers :one
SELECT COUNT(*) FROM user_roles ur
JOIN users u ON u.id = ur.user_id AND u.deleted_at IS NULL
WHERE ur.role_id = sqlc.arg('role_id');

-- name: UpdateRole :exec
UPDATE roles
SET code = sqlc.arg('code'), name = sqlc.arg('name'), description = sqlc.narg('description'),
    updated_by = sqlc.narg('updated_by'), updated_at = sqlc.arg('now')
WHERE id = sqlc.arg('id') AND deleted_at IS NULL;

-- name: SoftDeleteRole :exec
UPDATE roles SET deleted_at = sqlc.arg('now'), updated_by = sqlc.narg('updated_by'), updated_at = sqlc.arg('now')
WHERE id = sqlc.arg('id') AND deleted_at IS NULL;
