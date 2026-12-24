-- name: UnlinkDoctorUser :exec
-- The login was deleted; the doctor profile stays.
UPDATE doctors SET user_id = NULL, updated_at = sqlc.arg('now')
WHERE user_id = sqlc.arg('user_id');

-- name: CountActiveDoctors :one
SELECT COUNT(*) FROM doctors WHERE deleted_at IS NULL AND is_active;
