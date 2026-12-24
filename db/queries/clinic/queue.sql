-- name: LockClinic :execrows
-- Held until commit by every booking, check-in and queue change, so two requests cannot take the same
-- slot, token number or last doctor seat.
UPDATE settings SET updated_at = updated_at WHERE id = 1;

-- name: ListTokens :many
-- Every filter is optional; id finds one token. In calling order, or newest first for history.
SELECT t.*, p.patient_code, p.first_name, p.last_name, p.gender, p.date_of_birth, p.age_years,
       d.name AS doctor_name, c.id AS consultation_id
FROM queue_tokens t
JOIN patients p           ON p.id = t.patient_id
JOIN doctors d            ON d.id = t.doctor_id
LEFT JOIN consultations c ON c.queue_token_id = t.id
WHERE (CAST(sqlc.narg('id') AS BIGINT) IS NULL OR t.id = sqlc.narg('id'))
  AND (CAST(sqlc.narg('doctor_id') AS BIGINT) IS NULL OR t.doctor_id = sqlc.narg('doctor_id'))
  AND (CAST(sqlc.narg('patient_id') AS BIGINT) IS NULL OR t.patient_id = sqlc.narg('patient_id'))
  AND (CAST(sqlc.narg('from_date') AS DATE) IS NULL OR t.queue_date >= sqlc.narg('from_date'))
  AND (CAST(sqlc.narg('to_date') AS DATE) IS NULL OR t.queue_date <= sqlc.narg('to_date'))
  AND (CAST(sqlc.narg('status') AS TEXT) IS NULL OR CAST(t.status AS TEXT) = sqlc.narg('status'))
ORDER BY
  CASE WHEN CAST(sqlc.arg('newest_first') AS BOOLEAN) THEN t.id END DESC,
  t.priority DESC, t.token_number, t.id
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountTokens :one
SELECT COUNT(*) FROM queue_tokens t
WHERE (CAST(sqlc.narg('doctor_id') AS BIGINT) IS NULL OR t.doctor_id = sqlc.narg('doctor_id'))
  AND (CAST(sqlc.narg('patient_id') AS BIGINT) IS NULL OR t.patient_id = sqlc.narg('patient_id'))
  AND (CAST(sqlc.narg('from_date') AS DATE) IS NULL OR t.queue_date >= sqlc.narg('from_date'))
  AND (CAST(sqlc.narg('to_date') AS DATE) IS NULL OR t.queue_date <= sqlc.narg('to_date'))
  AND (CAST(sqlc.narg('status') AS TEXT) IS NULL OR CAST(t.status AS TEXT) = sqlc.narg('status'));

-- name: CountOpenTokens :one
SELECT COUNT(*) FROM queue_tokens
WHERE queue_date = sqlc.arg('queue_date') AND status IN ('waiting', 'called', 'in_consultation')
  AND (CAST(sqlc.narg('doctor_id') AS BIGINT) IS NULL OR doctor_id = sqlc.narg('doctor_id'))
  AND (CAST(sqlc.narg('patient_id') AS BIGINT) IS NULL OR patient_id = sqlc.narg('patient_id'));

-- name: CreateToken :one
INSERT INTO queue_tokens (queue_date, doctor_id, patient_id, appointment_id, token_number, priority, status,
                          checked_in_at, created_at, updated_at, created_by, updated_by)
VALUES (sqlc.arg('queue_date'), sqlc.arg('doctor_id'), sqlc.arg('patient_id'), sqlc.narg('appointment_id'),
        sqlc.arg('token_number'), sqlc.arg('priority'), 'waiting', sqlc.arg('now'), sqlc.arg('now'), sqlc.arg('now'),
        sqlc.narg('actor'), sqlc.narg('actor'))
RETURNING id;

-- name: SetTokenStatus :exec
UPDATE queue_tokens
SET status = sqlc.arg('status'), called_at = sqlc.narg('called_at'), started_at = sqlc.narg('started_at'),
    completed_at = sqlc.narg('completed_at'), updated_at = sqlc.arg('now'), updated_by = sqlc.narg('actor')
WHERE id = sqlc.arg('id');

-- name: SetTokenPriority :exec
UPDATE queue_tokens SET priority = sqlc.arg('priority'), updated_at = sqlc.arg('now'), updated_by = sqlc.narg('actor')
WHERE id = sqlc.arg('id');

-- name: MoveToken :exec
UPDATE queue_tokens
SET doctor_id = sqlc.arg('doctor_id'), token_number = sqlc.arg('token_number'), updated_at = sqlc.arg('now'), updated_by = sqlc.narg('actor')
WHERE id = sqlc.arg('id');

-- name: ListQueueCounters :many
SELECT q.doctor_id, q.last_token, d.name AS doctor_name
FROM queue_counters q
JOIN doctors d ON d.id = q.doctor_id
WHERE q.queue_date = sqlc.arg('queue_date')
ORDER BY d.name, q.doctor_id;

-- name: SetQueueCounter :exec
INSERT INTO queue_counters (doctor_id, queue_date, last_token)
VALUES (sqlc.arg('doctor_id'), sqlc.arg('queue_date'), sqlc.arg('last_token'))
ON CONFLICT (doctor_id, queue_date) DO UPDATE SET last_token = excluded.last_token;
