-- name: CountDoctors :one
SELECT COUNT(*) FROM doctors WHERE deleted_at IS NULL;

-- name: CountPatients :one
SELECT COUNT(*) FROM patients WHERE deleted_at IS NULL;

-- name: GetDoctorIDByUser :one
SELECT id FROM doctors WHERE user_id = $1 AND deleted_at IS NULL;
