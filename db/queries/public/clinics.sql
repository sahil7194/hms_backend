-- name: CreateClinic :one
-- schema_name is set right after with SetClinicSchemaName (it is derived from the id).
INSERT INTO clinics (name, slug, org_type, schema_name, status, timezone, email, phone_number, address, city, state,
                     pin_code, gstin, created_at, updated_at)
VALUES (sqlc.arg('name'), sqlc.arg('slug'), sqlc.arg('org_type'), sqlc.arg('schema_name'), sqlc.arg('status'),
        sqlc.arg('timezone'), sqlc.narg('email'), sqlc.narg('phone_number'), sqlc.narg('address'), sqlc.narg('city'),
        sqlc.narg('state'), sqlc.narg('pin_code'), sqlc.narg('gstin'), sqlc.arg('now'), sqlc.arg('now'))
RETURNING *;

-- name: SetClinicSchemaName :exec
UPDATE clinics SET schema_name = sqlc.arg('schema_name')
WHERE id = sqlc.arg('id');

-- name: SetClinicCurrentSubscription :exec
UPDATE clinics SET current_subscription_id = sqlc.arg('subscription_id'), updated_at = sqlc.arg('now')
WHERE id = sqlc.arg('id');

-- name: GetClinicTenant :one
-- Per-request tenant gate: the only clinic columns the middleware needs.
SELECT id, schema_name, status, timezone, current_subscription_id
FROM clinics
WHERE id = $1 AND deleted_at IS NULL;

-- name: GetClinic :one
SELECT c.*,
       cs.status     AS sub_status,
       cs.valid_from AS sub_valid_from,
       cs.valid_till AS sub_valid_till,
       p.id          AS plan_id,
       p.code        AS plan_code,
       p.name        AS plan_name
FROM clinics c
LEFT JOIN clinic_subscriptions cs ON cs.id = c.current_subscription_id
LEFT JOIN subscription_plans p    ON p.id = cs.subscription_plan_id
WHERE c.id = $1 AND c.deleted_at IS NULL;

-- name: GetClinicBySlug :one
SELECT * FROM clinics
WHERE LOWER(slug) = LOWER(sqlc.arg('slug')) AND deleted_at IS NULL;

-- name: ListClinics :many
-- sort: name | -name | created_at | -created_at (default -created_at).
SELECT c.*,
       cs.status     AS sub_status,
       cs.valid_from AS sub_valid_from,
       cs.valid_till AS sub_valid_till,
       p.id          AS plan_id,
       p.code        AS plan_code,
       p.name        AS plan_name
FROM clinics c
LEFT JOIN clinic_subscriptions cs ON cs.id = c.current_subscription_id
LEFT JOIN subscription_plans p    ON p.id = cs.subscription_plan_id
WHERE c.deleted_at IS NULL
  AND (CAST(sqlc.narg('search') AS TEXT) IS NULL
       OR LOWER(c.name) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR LOWER(c.slug) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR LOWER(c.city) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR LOWER(c.email) LIKE '%' || LOWER(sqlc.narg('search')) || '%')
  AND (CAST(sqlc.narg('status') AS TEXT) IS NULL OR CAST(c.status AS TEXT) = sqlc.narg('status'))
  AND (CAST(sqlc.narg('org_type') AS TEXT) IS NULL OR CAST(c.org_type AS TEXT) = sqlc.narg('org_type'))
ORDER BY
  CASE WHEN CAST(sqlc.arg('sort') AS TEXT) = 'name' THEN c.name END ASC,
  CASE WHEN CAST(sqlc.arg('sort') AS TEXT) = '-name' THEN c.name END DESC,
  CASE WHEN CAST(sqlc.arg('sort') AS TEXT) = 'created_at' THEN c.created_at END ASC,
  c.created_at DESC, c.id DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountClinics :one
SELECT COUNT(*) FROM clinics c
WHERE c.deleted_at IS NULL
  AND (CAST(sqlc.narg('search') AS TEXT) IS NULL
       OR LOWER(c.name) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR LOWER(c.slug) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR LOWER(c.city) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR LOWER(c.email) LIKE '%' || LOWER(sqlc.narg('search')) || '%')
  AND (CAST(sqlc.narg('status') AS TEXT) IS NULL OR CAST(c.status AS TEXT) = sqlc.narg('status'))
  AND (CAST(sqlc.narg('org_type') AS TEXT) IS NULL OR CAST(c.org_type AS TEXT) = sqlc.narg('org_type'));

-- name: UpdateClinic :execrows
UPDATE clinics
SET name = sqlc.arg('name'), org_type = sqlc.arg('org_type'), timezone = sqlc.arg('timezone'),
    email = sqlc.narg('email'), phone_number = sqlc.narg('phone_number'), address = sqlc.narg('address'),
    city = sqlc.narg('city'), state = sqlc.narg('state'), pin_code = sqlc.narg('pin_code'), gstin = sqlc.narg('gstin'),
    updated_at = sqlc.arg('now')
WHERE id = sqlc.arg('id') AND deleted_at IS NULL;

-- name: UpdateClinicStatus :exec
UPDATE clinics SET status = sqlc.arg('status'), updated_at = sqlc.arg('now')
WHERE id = sqlc.arg('id') AND deleted_at IS NULL;

-- name: SoftDeleteClinic :exec
UPDATE clinics SET deleted_at = sqlc.arg('now'), updated_at = sqlc.arg('now')
WHERE id = sqlc.arg('id') AND deleted_at IS NULL;

-- name: ListClinicSchemas :many
-- Clinics whose schema must be kept migrated.
SELECT id, schema_name
FROM clinics
WHERE deleted_at IS NULL AND status <> 'closed'
ORDER BY id;

-- name: LockClinic :execrows
-- Row lock until commit (works on both databases, unlike FOR UPDATE). Taken first by every
-- write that checks a per-clinic rule: plan limits, last admin, subscription overlap.
UPDATE clinics SET updated_at = updated_at
WHERE id = sqlc.arg('id') AND deleted_at IS NULL;
