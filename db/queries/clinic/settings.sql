-- Tenant queries: unqualified table names, resolved through the clinic's search_path
-- (clinic_<id>, public), so public tables such as users can be joined by name.

-- name: GetSettings :one
SELECT s.*, u.name AS updated_by_name
FROM settings s
LEFT JOIN users u ON u.id = s.updated_by
WHERE s.id = 1;

-- name: UpdateSettings :exec
UPDATE settings
SET patient_code_prefix  = sqlc.arg('patient_code_prefix'),
    default_slot_minutes = sqlc.arg('default_slot_minutes'),
    token_reset          = sqlc.arg('token_reset'),
    allow_online_booking = sqlc.arg('allow_online_booking'),
    prescription_header  = sqlc.narg('prescription_header'),
    prescription_footer  = sqlc.narg('prescription_footer'),
    updated_by           = sqlc.narg('updated_by'),
    updated_at           = sqlc.arg('now')
WHERE id = 1;
