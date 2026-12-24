-- name: ListPatients :many
-- Every filter is optional; id or patient_code finds one patient. phone_digits is a phone typed in the
-- search box, matched from the start with or without +91.
-- sort: full_name | last_visit_date | created_at, "-" for descending (default -created_at).
SELECT p.*, v.visit_date AS last_visit_date, u.name AS created_by_name
FROM patients p
LEFT JOIN users u         ON u.id = p.created_by
LEFT JOIN consultations v ON v.id = (
    SELECT c.id FROM consultations c
    WHERE c.patient_id = p.id AND c.status = 'completed'
    ORDER BY c.visit_date DESC, c.id DESC LIMIT 1)
WHERE p.deleted_at IS NULL
  AND (CAST(sqlc.narg('id') AS BIGINT) IS NULL OR p.id = sqlc.narg('id'))
  AND (CAST(sqlc.narg('patient_code') AS TEXT) IS NULL OR LOWER(p.patient_code) = LOWER(sqlc.narg('patient_code')))
  AND (CAST(sqlc.narg('phone_number') AS TEXT) IS NULL OR p.phone_number = sqlc.narg('phone_number'))
  AND (CAST(sqlc.narg('gender') AS TEXT) IS NULL OR CAST(p.gender AS TEXT) = sqlc.narg('gender'))
  AND (CAST(sqlc.narg('search') AS TEXT) IS NULL
       OR LOWER(p.first_name || ' ' || COALESCE(p.last_name, '')) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR LOWER(p.patient_code) = LOWER(sqlc.narg('search'))
       OR p.phone_number LIKE '+' || sqlc.narg('phone_digits') || '%'
       OR p.phone_number LIKE '+91' || sqlc.narg('phone_digits') || '%')
ORDER BY
  CASE WHEN CAST(sqlc.arg('sort') AS TEXT) = 'full_name' THEN LOWER(p.first_name || ' ' || COALESCE(p.last_name, '')) END ASC,
  CASE WHEN CAST(sqlc.arg('sort') AS TEXT) = '-full_name' THEN LOWER(p.first_name || ' ' || COALESCE(p.last_name, '')) END DESC,
  CASE WHEN CAST(sqlc.arg('sort') AS TEXT) IN ('last_visit_date', '-last_visit_date') AND v.visit_date IS NULL THEN 1 ELSE 0 END,
  CASE WHEN CAST(sqlc.arg('sort') AS TEXT) = 'last_visit_date' THEN v.visit_date END ASC,
  CASE WHEN CAST(sqlc.arg('sort') AS TEXT) = '-last_visit_date' THEN v.visit_date END DESC,
  CASE WHEN CAST(sqlc.arg('sort') AS TEXT) = 'created_at' THEN p.created_at END ASC,
  CASE WHEN CAST(sqlc.arg('sort') AS TEXT) = 'created_at' THEN p.id END ASC,
  p.created_at DESC, p.id DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountPatientsMatching :one
SELECT COUNT(*) FROM patients p
WHERE p.deleted_at IS NULL
  AND (CAST(sqlc.narg('phone_number') AS TEXT) IS NULL OR p.phone_number = sqlc.narg('phone_number'))
  AND (CAST(sqlc.narg('gender') AS TEXT) IS NULL OR CAST(p.gender AS TEXT) = sqlc.narg('gender'))
  AND (CAST(sqlc.narg('search') AS TEXT) IS NULL
       OR LOWER(p.first_name || ' ' || COALESCE(p.last_name, '')) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR LOWER(p.patient_code) = LOWER(sqlc.narg('search'))
       OR p.phone_number LIKE '+' || sqlc.narg('phone_digits') || '%'
       OR p.phone_number LIKE '+91' || sqlc.narg('phone_digits') || '%');

-- name: ListPossibleDuplicates :many
-- Same phone, and the same first or last name.
SELECT id, patient_code, first_name, last_name, phone_number FROM patients
WHERE deleted_at IS NULL AND id <> sqlc.arg('id') AND phone_number = sqlc.arg('phone_number')
  AND (LOWER(first_name) = LOWER(sqlc.arg('first_name')) OR LOWER(last_name) = LOWER(sqlc.narg('last_name')))
ORDER BY id;

-- name: CountPatientCodes :one
-- Deleted patients count too: a code is never given out twice.
SELECT COUNT(*) FROM patients WHERE patient_code = sqlc.arg('patient_code');

-- name: CreatePatient :one
INSERT INTO patients (patient_code, first_name, last_name, gender, date_of_birth, age_years, phone_number, email,
                      blood_group, address, city, pin_code, abha_number, emergency_contact_name,
                      emergency_contact_phone, allergies, notes, created_at, updated_at, created_by, updated_by)
VALUES (sqlc.arg('patient_code'), sqlc.arg('first_name'), sqlc.narg('last_name'), sqlc.narg('gender'),
        sqlc.narg('date_of_birth'), sqlc.narg('age_years'), sqlc.narg('phone_number'), sqlc.narg('email'),
        sqlc.narg('blood_group'), sqlc.narg('address'), sqlc.narg('city'), sqlc.narg('pin_code'), sqlc.narg('abha_number'),
        sqlc.narg('emergency_contact_name'), sqlc.narg('emergency_contact_phone'), sqlc.narg('allergies'), sqlc.narg('notes'),
        sqlc.arg('now'), sqlc.arg('now'), sqlc.narg('actor'), sqlc.narg('actor'))
RETURNING id;

-- name: UpdatePatient :execrows
UPDATE patients
SET first_name = sqlc.arg('first_name'), last_name = sqlc.narg('last_name'), gender = sqlc.narg('gender'),
    date_of_birth = sqlc.narg('date_of_birth'), age_years = sqlc.narg('age_years'), phone_number = sqlc.narg('phone_number'),
    email = sqlc.narg('email'), blood_group = sqlc.narg('blood_group'), address = sqlc.narg('address'), city = sqlc.narg('city'),
    pin_code = sqlc.narg('pin_code'), abha_number = sqlc.narg('abha_number'),
    emergency_contact_name = sqlc.narg('emergency_contact_name'), emergency_contact_phone = sqlc.narg('emergency_contact_phone'),
    allergies = sqlc.narg('allergies'), notes = sqlc.narg('notes'), updated_at = sqlc.arg('now'), updated_by = sqlc.narg('actor')
WHERE id = sqlc.arg('id') AND deleted_at IS NULL;

-- name: SoftDeletePatient :execrows
UPDATE patients SET deleted_at = sqlc.arg('now'), updated_by = sqlc.narg('actor')
WHERE id = sqlc.arg('id') AND deleted_at IS NULL;
