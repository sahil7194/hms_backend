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
