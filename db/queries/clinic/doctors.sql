-- name: UnlinkDoctorUser :exec
-- The login was deleted; the doctor profile stays.
UPDATE doctors SET user_id = NULL, updated_at = sqlc.arg('now')
WHERE user_id = sqlc.arg('user_id');

-- name: CountActiveDoctors :one
SELECT COUNT(*) FROM doctors WHERE deleted_at IS NULL AND is_active;

-- name: GetDoctorLimit :one
-- Active doctors the clinic's current plan allows; NULL is unlimited. No row: no current plan.
SELECT cs.max_doctors
FROM clinics c
JOIN clinic_subscriptions cs ON cs.id = c.current_subscription_id
WHERE c.id = sqlc.arg('clinic_id');

-- name: ListDoctors :many
-- Every filter is optional; id finds one doctor.
SELECT d.*, u.name AS user_name, u.email AS user_email
FROM doctors d
LEFT JOIN users u ON u.id = d.user_id
WHERE d.deleted_at IS NULL
  AND (CAST(sqlc.narg('id') AS BIGINT) IS NULL OR d.id = sqlc.narg('id'))
  AND (CAST(sqlc.narg('is_active') AS BOOLEAN) IS NULL OR d.is_active = sqlc.narg('is_active'))
  AND (CAST(sqlc.narg('specialization') AS TEXT) IS NULL OR LOWER(d.specialization) = LOWER(sqlc.narg('specialization')))
  AND (CAST(sqlc.narg('search') AS TEXT) IS NULL
       OR LOWER(d.name) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR LOWER(d.registration_number) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR d.phone_number LIKE '%' || sqlc.narg('search') || '%')
ORDER BY LOWER(d.name), d.id
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountDoctorsMatching :one
SELECT COUNT(*) FROM doctors d
WHERE d.deleted_at IS NULL
  AND (CAST(sqlc.narg('is_active') AS BOOLEAN) IS NULL OR d.is_active = sqlc.narg('is_active'))
  AND (CAST(sqlc.narg('specialization') AS TEXT) IS NULL OR LOWER(d.specialization) = LOWER(sqlc.narg('specialization')))
  AND (CAST(sqlc.narg('search') AS TEXT) IS NULL
       OR LOWER(d.name) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR LOWER(d.registration_number) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR d.phone_number LIKE '%' || sqlc.narg('search') || '%');

-- name: CreateDoctor :one
INSERT INTO doctors (user_id, name, phone_number, email, specialization, qualification, registration_number,
                     consultation_fee, follow_up_fee, follow_up_days, is_active, created_at, updated_at, created_by, updated_by)
VALUES (sqlc.narg('user_id'), sqlc.arg('name'), sqlc.narg('phone_number'), sqlc.narg('email'), sqlc.narg('specialization'),
        sqlc.narg('qualification'), sqlc.narg('registration_number'), sqlc.arg('consultation_fee'), sqlc.arg('follow_up_fee'),
        sqlc.arg('follow_up_days'), sqlc.arg('is_active'), sqlc.arg('now'), sqlc.arg('now'), sqlc.narg('actor'), sqlc.narg('actor'))
RETURNING id;

-- name: UpdateDoctor :exec
UPDATE doctors
SET user_id = sqlc.narg('user_id'), name = sqlc.arg('name'), phone_number = sqlc.narg('phone_number'), email = sqlc.narg('email'),
    specialization = sqlc.narg('specialization'), qualification = sqlc.narg('qualification'),
    registration_number = sqlc.narg('registration_number'), consultation_fee = sqlc.arg('consultation_fee'),
    follow_up_fee = sqlc.arg('follow_up_fee'), follow_up_days = sqlc.arg('follow_up_days'), is_active = sqlc.arg('is_active'),
    updated_at = sqlc.arg('now'), updated_by = sqlc.narg('actor')
WHERE id = sqlc.arg('id');

-- name: SetDoctorActive :exec
UPDATE doctors SET is_active = sqlc.arg('is_active'), updated_at = sqlc.arg('now'), updated_by = sqlc.narg('actor')
WHERE id = sqlc.arg('id');

-- name: SoftDeleteDoctor :exec
-- The login is freed, so it can be linked to another profile.
UPDATE doctors SET deleted_at = sqlc.arg('now'), user_id = NULL, is_active = FALSE, updated_by = sqlc.narg('actor')
WHERE id = sqlc.arg('id');

-- name: CountDoctorsWithRegistration :one
SELECT COUNT(*) FROM doctors
WHERE deleted_at IS NULL AND id <> sqlc.arg('except_id')
  AND LOWER(registration_number) = LOWER(sqlc.arg('registration_number'));

-- name: CountDoctorsWithUser :one
SELECT COUNT(*) FROM doctors
WHERE user_id = sqlc.arg('user_id') AND id <> sqlc.arg('except_id');

-- name: CountClinicLogins :one
SELECT COUNT(*) FROM users
WHERE id = sqlc.arg('user_id') AND clinic_id = sqlc.arg('clinic_id') AND deleted_at IS NULL;

-- ---------- weekly schedule ----------

-- name: ListDoctorSchedules :many
SELECT * FROM doctor_schedules
WHERE doctor_id = sqlc.arg('doctor_id')
ORDER BY day_of_week, start_time, id;

-- name: CreateDoctorSchedule :one
INSERT INTO doctor_schedules (doctor_id, day_of_week, start_time, end_time, slot_minutes, max_patients, is_active, created_at, updated_at)
VALUES (sqlc.arg('doctor_id'), sqlc.arg('day_of_week'), sqlc.arg('start_time'), sqlc.arg('end_time'),
        sqlc.narg('slot_minutes'), sqlc.narg('max_patients'), sqlc.arg('is_active'), sqlc.arg('now'), sqlc.arg('now'))
RETURNING *;

-- name: UpdateDoctorSchedule :one
UPDATE doctor_schedules
SET day_of_week = sqlc.arg('day_of_week'), start_time = sqlc.arg('start_time'), end_time = sqlc.arg('end_time'),
    slot_minutes = sqlc.narg('slot_minutes'), max_patients = sqlc.narg('max_patients'), is_active = sqlc.arg('is_active'),
    updated_at = sqlc.arg('now')
WHERE id = sqlc.arg('id') AND doctor_id = sqlc.arg('doctor_id')
RETURNING *;

-- name: DeleteDoctorSchedule :execrows
DELETE FROM doctor_schedules WHERE id = sqlc.arg('id') AND doctor_id = sqlc.arg('doctor_id');

-- name: ClearDoctorSchedules :exec
DELETE FROM doctor_schedules WHERE doctor_id = sqlc.arg('doctor_id');

-- ---------- leaves ----------

-- name: ListDoctorLeaves :many
SELECT l.*, d.name AS doctor_name, u.name AS created_by_name
FROM doctor_leaves l
JOIN doctors d    ON d.id = l.doctor_id AND d.deleted_at IS NULL
LEFT JOIN users u ON u.id = l.created_by
WHERE (CAST(sqlc.narg('id') AS BIGINT) IS NULL OR l.id = sqlc.narg('id'))
  AND (CAST(sqlc.narg('doctor_id') AS BIGINT) IS NULL OR l.doctor_id = sqlc.narg('doctor_id'))
  AND (CAST(sqlc.narg('from_date') AS DATE) IS NULL OR l.leave_date >= sqlc.narg('from_date'))
  AND (CAST(sqlc.narg('to_date') AS DATE) IS NULL OR l.leave_date <= sqlc.narg('to_date'))
ORDER BY l.leave_date, l.start_time, l.id;

-- name: CreateDoctorLeave :one
INSERT INTO doctor_leaves (doctor_id, leave_date, start_time, end_time, reason, created_at, created_by)
VALUES (sqlc.arg('doctor_id'), sqlc.arg('leave_date'), sqlc.narg('start_time'), sqlc.narg('end_time'),
        sqlc.narg('reason'), sqlc.arg('now'), sqlc.narg('actor'))
RETURNING id;

-- name: UpdateDoctorLeave :exec
UPDATE doctor_leaves
SET leave_date = sqlc.arg('leave_date'), start_time = sqlc.narg('start_time'), end_time = sqlc.narg('end_time'), reason = sqlc.narg('reason')
WHERE id = sqlc.arg('id');

-- name: DeleteDoctorLeave :execrows
DELETE FROM doctor_leaves WHERE id = sqlc.arg('id') AND doctor_id = sqlc.arg('doctor_id');
