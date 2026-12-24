-- name: ListMedicines :many
-- Names starting with the search text come first (autocomplete), then alphabetical.
SELECT * FROM medicines m
WHERE (CAST(sqlc.narg('is_active') AS BOOLEAN) IS NULL OR m.is_active = sqlc.narg('is_active'))
  AND (CAST(sqlc.narg('form') AS TEXT) IS NULL OR m.form = sqlc.narg('form'))
  AND (CAST(sqlc.narg('search') AS TEXT) IS NULL
       OR LOWER(m.name) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR LOWER(m.generic_name) LIKE '%' || LOWER(sqlc.narg('search')) || '%')
ORDER BY CASE WHEN LOWER(m.name) LIKE LOWER(sqlc.narg('search')) || '%' THEN 0 ELSE 1 END, LOWER(m.name), m.id
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountMedicines :one
SELECT COUNT(*) FROM medicines m
WHERE (CAST(sqlc.narg('is_active') AS BOOLEAN) IS NULL OR m.is_active = sqlc.narg('is_active'))
  AND (CAST(sqlc.narg('form') AS TEXT) IS NULL OR m.form = sqlc.narg('form'))
  AND (CAST(sqlc.narg('search') AS TEXT) IS NULL
       OR LOWER(m.name) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR LOWER(m.generic_name) LIKE '%' || LOWER(sqlc.narg('search')) || '%');

-- name: GetMedicine :one
SELECT * FROM medicines WHERE id = $1;

-- name: CountMedicinesNamed :one
SELECT COUNT(*) FROM medicines WHERE LOWER(name) = LOWER(sqlc.arg('name')) AND id <> sqlc.arg('except_id');

-- name: CreateMedicine :one
INSERT INTO medicines (name, generic_name, form, strength, default_dosage, default_frequency, default_duration_days,
                       is_active, created_at, updated_at)
VALUES (sqlc.arg('name'), sqlc.narg('generic_name'), sqlc.narg('form'), sqlc.narg('strength'), sqlc.narg('default_dosage'),
        sqlc.narg('default_frequency'), sqlc.narg('default_duration_days'), sqlc.arg('is_active'), sqlc.arg('now'), sqlc.arg('now'))
RETURNING *;

-- name: UpdateMedicine :one
UPDATE medicines
SET name = sqlc.arg('name'), generic_name = sqlc.narg('generic_name'), form = sqlc.narg('form'), strength = sqlc.narg('strength'),
    default_dosage = sqlc.narg('default_dosage'), default_frequency = sqlc.narg('default_frequency'),
    default_duration_days = sqlc.narg('default_duration_days'), is_active = sqlc.arg('is_active'), updated_at = sqlc.arg('now')
WHERE id = sqlc.arg('id')
RETURNING *;
