-- SQLite mirror of postgres/tenant/000009_consultations.up.sql. Keep names identical.
CREATE TABLE consultations (
    id              INTEGER PRIMARY KEY,
    queue_token_id  INTEGER       NOT NULL UNIQUE REFERENCES queue_tokens (id),
    patient_id      INTEGER       NOT NULL REFERENCES patients (id),
    doctor_id       INTEGER       NOT NULL REFERENCES doctors (id),
    visit_date      DATE          NOT NULL,
    chief_complaint TEXT,
    history         TEXT,
    examination     TEXT,
    diagnosis       TEXT,
    advice          TEXT,
    follow_up_date  DATE,
    fee             NUMERIC(12,2) NOT NULL DEFAULT 0 CHECK (fee >= 0),
    status          TEXT          NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'completed', 'cancelled')),
    completed_at    TIMESTAMP,
    created_at      TIMESTAMP     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      TIMESTAMP     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by      INTEGER,
    updated_by      INTEGER
);
CREATE INDEX consultations_patient_id_visit_date_idx ON consultations (patient_id, visit_date);
CREATE INDEX consultations_doctor_id_visit_date_idx ON consultations (doctor_id, visit_date);
CREATE INDEX consultations_follow_up_date_idx ON consultations (follow_up_date);
