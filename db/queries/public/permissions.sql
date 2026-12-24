-- name: UpsertPermission :exec
-- Seeded from internal/core/perm; safe to re-run.
INSERT INTO permissions (code, module, scope, description, created_at, updated_at)
VALUES (sqlc.arg('code'), sqlc.arg('module'), sqlc.arg('scope'), sqlc.narg('description'), sqlc.arg('now'), sqlc.arg('now'))
ON CONFLICT (code) DO UPDATE
SET module = excluded.module,
    scope = excluded.scope,
    description = excluded.description,
    updated_at = excluded.updated_at;

-- name: ListPermissions :many
SELECT * FROM permissions
WHERE (CAST(sqlc.narg('scope') AS TEXT) IS NULL OR CAST(scope AS TEXT) = sqlc.narg('scope'))
ORDER BY module, code;

-- name: ListRolePermissions :many
SELECT p.id, p.code, p.module, rp.created_at AS granted_at
FROM role_permissions rp
JOIN permissions p ON p.id = rp.permission_id
WHERE rp.role_id = sqlc.arg('role_id')
ORDER BY p.module, p.code;

-- name: GrantPermissionByID :exec
INSERT INTO role_permissions (role_id, permission_id, created_at)
VALUES (sqlc.arg('role_id'), sqlc.arg('permission_id'), sqlc.arg('now'))
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- name: RevokePermission :exec
DELETE FROM role_permissions
WHERE role_id = sqlc.arg('role_id') AND permission_id = sqlc.arg('permission_id');
