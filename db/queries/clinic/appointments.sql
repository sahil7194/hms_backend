-- name: ListAppointments :many
-- Every filter is optional; id finds one appointment. In time order, or newest first for a patient's history.
SELECT a.*, p.patient_code, p.first_name, p.last_name, p.phone_number, d.name AS doctor_name,
       t.id AS token_id, t.token_number, t.status AS token_status, u.name AS created_by_name
FROM appointments a
JOIN patients p          ON p.id = a.patient_id
JOIN doctors d           ON d.id = a.doctor_id
LEFT JOIN queue_tokens t ON t.appointment_id = a.id
LEFT JOIN users u        ON u.id = a.created_by
WHERE a.deleted_at IS NULL
  AND (CAST(sqlc.narg('id') AS BIGINT) IS NULL OR a.id = sqlc.narg('id'))
  AND (CAST(sqlc.narg('doctor_id') AS BIGINT) IS NULL OR a.doctor_id = sqlc.narg('doctor_id'))
  AND (CAST(sqlc.narg('patient_id') AS BIGINT) IS NULL OR a.patient_id = sqlc.narg('patient_id'))
  AND (CAST(sqlc.narg('from_date') AS DATE) IS NULL OR a.appointment_date >= sqlc.narg('from_date'))
  AND (CAST(sqlc.narg('to_date') AS DATE) IS NULL OR a.appointment_date <= sqlc.narg('to_date'))
  AND (CAST(sqlc.narg('status') AS TEXT) IS NULL OR CAST(a.status AS TEXT) = sqlc.narg('status'))
  AND (CAST(sqlc.narg('source') AS TEXT) IS NULL OR CAST(a.source AS TEXT) = sqlc.narg('source'))
ORDER BY
  CASE WHEN CAST(sqlc.arg('newest_first') AS BOOLEAN) THEN a.appointment_date END DESC,
  CASE WHEN CAST(sqlc.arg('newest_first') AS BOOLEAN) THEN a.start_time END DESC,
  a.appointment_date, CASE WHEN a.start_time IS NULL THEN 1 ELSE 0 END, a.start_time, a.id
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountAppointments :one
SELECT COUNT(*) FROM appointments a
WHERE a.deleted_at IS NULL
  AND (CAST(sqlc.narg('doctor_id') AS BIGINT) IS NULL OR a.doctor_id = sqlc.narg('doctor_id'))
  AND (CAST(sqlc.narg('patient_id') AS BIGINT) IS NULL OR a.patient_id = sqlc.narg('patient_id'))
  AND (CAST(sqlc.narg('from_date') AS DATE) IS NULL OR a.appointment_date >= sqlc.narg('from_date'))
  AND (CAST(sqlc.narg('to_date') AS DATE) IS NULL OR a.appointment_date <= sqlc.narg('to_date'))
  AND (CAST(sqlc.narg('status') AS TEXT) IS NULL OR CAST(a.status AS TEXT) = sqlc.narg('status'))
  AND (CAST(sqlc.narg('source') AS TEXT) IS NULL OR CAST(a.source AS TEXT) = sqlc.narg('source'));

-- name: ListTakenTimes :many
-- What holds a doctor's day: everything not cancelled or missed (same rule as appointments_slot_key).
SELECT id, start_time, end_time, status FROM appointments
WHERE doctor_id = sqlc.arg('doctor_id') AND appointment_date = sqlc.arg('appointment_date')
  AND status NOT IN ('cancelled', 'no_show') AND deleted_at IS NULL
ORDER BY start_time, id;

-- name: CountAppointmentsByDay :many
SELECT appointment_date, status, COUNT(*) AS total FROM appointments
WHERE deleted_at IS NULL
  AND (CAST(sqlc.narg('doctor_id') AS BIGINT) IS NULL OR doctor_id = sqlc.narg('doctor_id'))
  AND (CAST(sqlc.narg('from_date') AS DATE) IS NULL OR appointment_date >= sqlc.narg('from_date'))
  AND (CAST(sqlc.narg('to_date') AS DATE) IS NULL OR appointment_date <= sqlc.narg('to_date'))
GROUP BY appointment_date, status
ORDER BY appointment_date;

-- name: CreateAppointment :one
INSERT INTO appointments (patient_id, doctor_id, appointment_date, start_time, end_time, type, source, reason,
                          created_at, updated_at, created_by, updated_by)
VALUES (sqlc.arg('patient_id'), sqlc.arg('doctor_id'), sqlc.arg('appointment_date'), sqlc.narg('start_time'), sqlc.narg('end_time'),
        sqlc.arg('type'), sqlc.arg('source'), sqlc.narg('reason'), sqlc.arg('now'), sqlc.arg('now'), sqlc.narg('actor'), sqlc.narg('actor'))
RETURNING id;

-- name: UpdateAppointment :exec
UPDATE appointments
SET patient_id = sqlc.arg('patient_id'), doctor_id = sqlc.arg('doctor_id'), appointment_date = sqlc.arg('appointment_date'),
    start_time = sqlc.narg('start_time'), end_time = sqlc.narg('end_time'), type = sqlc.arg('type'), source = sqlc.arg('source'),
    reason = sqlc.narg('reason'), updated_at = sqlc.arg('now'), updated_by = sqlc.narg('actor')
WHERE id = sqlc.arg('id');

-- name: SetAppointmentStatus :exec
-- cancel_reason is kept when none is given.
UPDATE appointments
SET status = sqlc.arg('status'), cancel_reason = COALESCE(sqlc.narg('cancel_reason'), cancel_reason),
    updated_at = sqlc.arg('now'), updated_by = sqlc.narg('actor')
WHERE id = sqlc.arg('id');

-- name: SoftDeleteAppointment :exec
UPDATE appointments SET deleted_at = sqlc.arg('now'), updated_by = sqlc.narg('actor')
WHERE id = sqlc.arg('id');
