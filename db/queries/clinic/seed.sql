-- Inserts used by the demo seeder (cmd/seed demo). Module APIs bring their own queries.

-- name: SeedDoctor :one
INSERT INTO doctors (user_id, name, phone_number, email, specialization, qualification, registration_number,
                     consultation_fee, follow_up_fee, follow_up_days, is_active, created_at, updated_at)
VALUES (sqlc.narg('user_id'), sqlc.arg('name'), sqlc.narg('phone_number'), sqlc.narg('email'), sqlc.narg('specialization'),
        sqlc.narg('qualification'), sqlc.narg('registration_number'), sqlc.arg('consultation_fee'), sqlc.arg('follow_up_fee'),
        sqlc.arg('follow_up_days'), sqlc.arg('is_active'), sqlc.arg('now'), sqlc.arg('now'))
RETURNING id;

-- name: SeedDoctorSchedule :exec
INSERT INTO doctor_schedules (doctor_id, day_of_week, start_time, end_time, slot_minutes, created_at, updated_at)
VALUES (sqlc.arg('doctor_id'), sqlc.arg('day_of_week'), sqlc.arg('start_time'), sqlc.arg('end_time'),
        sqlc.narg('slot_minutes'), sqlc.arg('now'), sqlc.arg('now'));

-- name: SeedDoctorLeave :exec
INSERT INTO doctor_leaves (doctor_id, leave_date, start_time, end_time, reason, created_at, created_by)
VALUES (sqlc.arg('doctor_id'), sqlc.arg('leave_date'), sqlc.narg('start_time'), sqlc.narg('end_time'),
        sqlc.narg('reason'), sqlc.arg('now'), sqlc.narg('created_by'));

-- name: SeedPatient :exec
INSERT INTO patients (patient_code, first_name, last_name, gender, date_of_birth, age_years, phone_number, email,
                      blood_group, address, city, pin_code, abha_number, emergency_contact_name,
                      emergency_contact_phone, allergies, created_at, updated_at, created_by, updated_by)
VALUES (sqlc.arg('patient_code'), sqlc.arg('first_name'), sqlc.narg('last_name'), sqlc.narg('gender'),
        sqlc.narg('date_of_birth'), sqlc.narg('age_years'), sqlc.narg('phone_number'), sqlc.narg('email'),
        sqlc.narg('blood_group'), sqlc.narg('address'), sqlc.narg('city'), sqlc.narg('pin_code'), sqlc.narg('abha_number'),
        sqlc.narg('emergency_contact_name'), sqlc.narg('emergency_contact_phone'), sqlc.narg('allergies'),
        sqlc.arg('now'), sqlc.arg('now'), sqlc.narg('created_by'), sqlc.narg('created_by'));

-- name: SeedMedicine :exec
INSERT INTO medicines (name, generic_name, form, strength, default_dosage, default_frequency, default_duration_days,
                       is_active, created_at, updated_at)
VALUES (sqlc.arg('name'), sqlc.narg('generic_name'), sqlc.narg('form'), sqlc.narg('strength'), sqlc.narg('default_dosage'),
        sqlc.narg('default_frequency'), sqlc.narg('default_duration_days'), sqlc.arg('is_active'), sqlc.arg('now'), sqlc.arg('now'));
