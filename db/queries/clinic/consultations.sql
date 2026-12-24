-- name: ListConsultations :many
-- Every filter is optional; id or queue_token_id finds one. Newest visit first, or by follow-up date.
SELECT c.*, p.patient_code, p.first_name, p.last_name, p.gender, p.date_of_birth, p.age_years, p.allergies,
       d.name AS doctor_name, d.qualification, d.registration_number,
       t.token_number, t.queue_date, t.appointment_id, a.type AS appointment_type,
       v.id AS vitals_id, v.height_cm, v.weight_kg, v.temperature_c, v.pulse_bpm, v.bp_systolic, v.bp_diastolic,
       v.spo2_percent, v.respiratory_rate, v.recorded_by, v.recorded_at, r.name AS recorded_by_name,
       u.name AS created_by_name
FROM consultations c
JOIN patients p          ON p.id = c.patient_id
JOIN doctors d           ON d.id = c.doctor_id
JOIN queue_tokens t      ON t.id = c.queue_token_id
LEFT JOIN appointments a ON a.id = t.appointment_id
LEFT JOIN vitals v       ON v.consultation_id = c.id
LEFT JOIN users r        ON r.id = v.recorded_by
LEFT JOIN users u        ON u.id = c.created_by
WHERE (CAST(sqlc.narg('id') AS BIGINT) IS NULL OR c.id = sqlc.narg('id'))
  AND (CAST(sqlc.narg('queue_token_id') AS BIGINT) IS NULL OR c.queue_token_id = sqlc.narg('queue_token_id'))
  AND (CAST(sqlc.narg('doctor_id') AS BIGINT) IS NULL OR c.doctor_id = sqlc.narg('doctor_id'))
  AND (CAST(sqlc.narg('patient_id') AS BIGINT) IS NULL OR c.patient_id = sqlc.narg('patient_id'))
  AND (CAST(sqlc.narg('from_date') AS DATE) IS NULL OR c.visit_date >= sqlc.narg('from_date'))
  AND (CAST(sqlc.narg('to_date') AS DATE) IS NULL OR c.visit_date <= sqlc.narg('to_date'))
  AND (CAST(sqlc.narg('follow_up_from') AS DATE) IS NULL OR c.follow_up_date >= sqlc.narg('follow_up_from'))
  AND (CAST(sqlc.narg('follow_up_to') AS DATE) IS NULL OR c.follow_up_date <= sqlc.narg('follow_up_to'))
  AND (CAST(sqlc.narg('status') AS TEXT) IS NULL OR CAST(c.status AS TEXT) = sqlc.narg('status'))
  AND (CAST(sqlc.narg('search') AS TEXT) IS NULL
       OR LOWER(p.first_name || ' ' || COALESCE(p.last_name, '')) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR LOWER(p.patient_code) LIKE '%' || LOWER(sqlc.narg('search')) || '%')
ORDER BY
  CASE WHEN CAST(sqlc.arg('by_follow_up') AS BOOLEAN) THEN c.follow_up_date END ASC,
  c.visit_date DESC, c.id DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountConsultations :one
SELECT COUNT(*) FROM consultations c
JOIN patients p ON p.id = c.patient_id
WHERE (CAST(sqlc.narg('doctor_id') AS BIGINT) IS NULL OR c.doctor_id = sqlc.narg('doctor_id'))
  AND (CAST(sqlc.narg('patient_id') AS BIGINT) IS NULL OR c.patient_id = sqlc.narg('patient_id'))
  AND (CAST(sqlc.narg('from_date') AS DATE) IS NULL OR c.visit_date >= sqlc.narg('from_date'))
  AND (CAST(sqlc.narg('to_date') AS DATE) IS NULL OR c.visit_date <= sqlc.narg('to_date'))
  AND (CAST(sqlc.narg('follow_up_from') AS DATE) IS NULL OR c.follow_up_date >= sqlc.narg('follow_up_from'))
  AND (CAST(sqlc.narg('follow_up_to') AS DATE) IS NULL OR c.follow_up_date <= sqlc.narg('follow_up_to'))
  AND (CAST(sqlc.narg('status') AS TEXT) IS NULL OR CAST(c.status AS TEXT) = sqlc.narg('status'))
  AND (CAST(sqlc.narg('search') AS TEXT) IS NULL
       OR LOWER(p.first_name || ' ' || COALESCE(p.last_name, '')) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR LOWER(p.patient_code) LIKE '%' || LOWER(sqlc.narg('search')) || '%');

-- name: LockConsultation :execrows
-- Row lock until commit; taken before reading a consultation that is about to change.
UPDATE consultations SET updated_at = updated_at WHERE id = sqlc.arg('id');

-- name: CountPaidVisits :one
-- Completed visits to a doctor in a date range, to decide the follow-up fee.
SELECT COUNT(*) FROM consultations
WHERE patient_id = sqlc.arg('patient_id') AND doctor_id = sqlc.arg('doctor_id') AND status = 'completed'
  AND visit_date >= sqlc.arg('from_date') AND visit_date <= sqlc.arg('to_date');

-- name: CreateConsultation :one
INSERT INTO consultations (queue_token_id, patient_id, doctor_id, visit_date, chief_complaint, fee, status,
                           created_at, updated_at, created_by, updated_by)
VALUES (sqlc.arg('queue_token_id'), sqlc.arg('patient_id'), sqlc.arg('doctor_id'), sqlc.arg('visit_date'),
        sqlc.narg('chief_complaint'), sqlc.arg('fee'), 'draft', sqlc.arg('now'), sqlc.arg('now'), sqlc.narg('actor'), sqlc.narg('actor'))
RETURNING id;

-- name: UpdateConsultation :exec
UPDATE consultations
SET chief_complaint = sqlc.narg('chief_complaint'), history = sqlc.narg('history'), examination = sqlc.narg('examination'),
    diagnosis = sqlc.narg('diagnosis'), advice = sqlc.narg('advice'), follow_up_date = sqlc.narg('follow_up_date'),
    fee = sqlc.arg('fee'), updated_at = sqlc.arg('now'), updated_by = sqlc.narg('actor')
WHERE id = sqlc.arg('id');

-- name: TouchConsultation :exec
UPDATE consultations SET updated_at = sqlc.arg('now'), updated_by = sqlc.narg('actor') WHERE id = sqlc.arg('id');

-- name: CloseConsultation :exec
UPDATE consultations
SET status = sqlc.arg('status'), completed_at = sqlc.narg('completed_at'), cancel_reason = sqlc.narg('cancel_reason'),
    updated_at = sqlc.arg('now'), updated_by = sqlc.narg('actor')
WHERE id = sqlc.arg('id');

-- name: SaveVitals :exec
INSERT INTO vitals (consultation_id, height_cm, weight_kg, temperature_c, pulse_bpm, bp_systolic, bp_diastolic,
                    spo2_percent, respiratory_rate, recorded_by, recorded_at)
VALUES (sqlc.arg('consultation_id'), sqlc.narg('height_cm'), sqlc.narg('weight_kg'), sqlc.narg('temperature_c'), sqlc.narg('pulse_bpm'),
        sqlc.narg('bp_systolic'), sqlc.narg('bp_diastolic'), sqlc.narg('spo2_percent'), sqlc.narg('respiratory_rate'),
        sqlc.narg('actor'), sqlc.arg('now'))
ON CONFLICT (consultation_id) DO UPDATE SET
    height_cm = excluded.height_cm, weight_kg = excluded.weight_kg, temperature_c = excluded.temperature_c,
    pulse_bpm = excluded.pulse_bpm, bp_systolic = excluded.bp_systolic, bp_diastolic = excluded.bp_diastolic,
    spo2_percent = excluded.spo2_percent, respiratory_rate = excluded.respiratory_rate,
    recorded_by = excluded.recorded_by, recorded_at = excluded.recorded_at;

-- ---------- prescription items ----------

-- name: ListPrescriptionItems :many
SELECT * FROM prescription_items WHERE consultation_id = sqlc.arg('consultation_id') ORDER BY sort_order, id;

-- name: ListPatientPrescriptions :many
-- Items across a patient's visits, newest visit first; cancelled visits are left out.
SELECT i.*, c.visit_date, c.doctor_id, d.name AS doctor_name
FROM prescription_items i
JOIN consultations c ON c.id = i.consultation_id AND c.status <> 'cancelled'
JOIN doctors d       ON d.id = c.doctor_id
WHERE c.patient_id = sqlc.arg('patient_id')
ORDER BY c.visit_date DESC, c.id DESC, i.sort_order, i.id;

-- name: CreatePrescriptionItem :one
INSERT INTO prescription_items (consultation_id, medicine_id, medicine_name, dosage, frequency, duration_days, timing,
                                instructions, sort_order, created_at)
VALUES (sqlc.arg('consultation_id'), sqlc.narg('medicine_id'), sqlc.arg('medicine_name'), sqlc.narg('dosage'), sqlc.narg('frequency'),
        sqlc.narg('duration_days'), sqlc.narg('timing'), sqlc.narg('instructions'), sqlc.arg('sort_order'), sqlc.arg('now'))
RETURNING *;

-- name: UpdatePrescriptionItem :one
UPDATE prescription_items
SET medicine_id = sqlc.narg('medicine_id'), medicine_name = sqlc.arg('medicine_name'), dosage = sqlc.narg('dosage'),
    frequency = sqlc.narg('frequency'), duration_days = sqlc.narg('duration_days'), timing = sqlc.narg('timing'),
    instructions = sqlc.narg('instructions'), sort_order = sqlc.arg('sort_order')
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: SetPrescriptionItemOrder :exec
UPDATE prescription_items SET sort_order = sqlc.arg('sort_order') WHERE id = sqlc.arg('id');

-- name: DeletePrescriptionItem :execrows
DELETE FROM prescription_items WHERE id = sqlc.arg('id') AND consultation_id = sqlc.arg('consultation_id');

-- name: ClearPrescriptionItems :exec
DELETE FROM prescription_items WHERE consultation_id = sqlc.arg('consultation_id');
