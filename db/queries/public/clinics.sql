-- name: CreateClinic :one
INSERT INTO clinics (name, slug, org_type, schema_name, status, timezone, created_at, updated_at)
VALUES (sqlc.arg('name'), sqlc.arg('slug'), sqlc.arg('org_type'), sqlc.arg('schema_name'), sqlc.arg('status'),
        sqlc.arg('timezone'), sqlc.arg('now'), sqlc.arg('now'))
RETURNING *;

-- name: GetClinicTenant :one
-- Per-request tenant gate: the only clinic columns the middleware needs.
SELECT id, schema_name, status, timezone, current_subscription_id
FROM clinics
WHERE id = $1 AND deleted_at IS NULL;

-- name: ListClinicSchemas :many
-- Clinics whose schema must be kept migrated.
SELECT id, schema_name
FROM clinics
WHERE deleted_at IS NULL AND status <> 'closed'
ORDER BY id;
