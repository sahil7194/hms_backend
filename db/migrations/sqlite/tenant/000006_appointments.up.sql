-- SQLite mirror of postgres/tenant/000006_appointments.up.sql. Keep names identical.
CREATE TABLE appointments (
    id               INTEGER PRIMARY KEY,
    patient_id       INTEGER   NOT NULL REFERENCES patients (id),
    doctor_id        INTEGER   NOT NULL REFERENCES doctors (id),
    appointment_date DATE      NOT NULL,
    start_time       TIME,
    end_time         TIME,
    type             TEXT      NOT NULL DEFAULT 'new_visit' CHECK (type IN ('new_visit', 'follow_up')),
    source           TEXT      NOT NULL DEFAULT 'walk_in' CHECK (source IN ('walk_in', 'phone', 'online')),
    status           TEXT      NOT NULL DEFAULT 'booked'
                     CHECK (status IN ('booked', 'checked_in', 'in_consultation', 'completed', 'cancelled', 'no_show')),
    reason           VARCHAR(255),
    cancel_reason    VARCHAR(255),
    created_at       TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at       TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at       TIMESTAMP,
    created_by       INTEGER,
    updated_by       INTEGER,
    CHECK (end_time IS NULL OR start_time IS NULL OR end_time > start_time)
);
CREATE UNIQUE INDEX appointments_slot_key ON appointments (doctor_id, appointment_date, start_time)
    WHERE status NOT IN ('cancelled', 'no_show') AND deleted_at IS NULL;
CREATE INDEX appointments_doctor_id_appointment_date_start_time_idx ON appointments (doctor_id, appointment_date, start_time);
CREATE INDEX appointments_patient_id_appointment_date_idx ON appointments (patient_id, appointment_date);
CREATE INDEX appointments_appointment_date_status_idx ON appointments (appointment_date, status);
