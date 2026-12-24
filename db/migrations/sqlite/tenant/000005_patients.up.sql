-- SQLite mirror of postgres/tenant/000005_patients.up.sql. Keep names identical.
-- No sequences on SQLite: patient codes come from this counter table
-- (INSERT … RETURNING id), standing in for patient_code_seq.
CREATE TABLE patient_code_seq (id INTEGER PRIMARY KEY AUTOINCREMENT);

CREATE TABLE patients (
    id                      INTEGER PRIMARY KEY,
    patient_code            VARCHAR(30)  NOT NULL,
    first_name              VARCHAR(100) NOT NULL,
    last_name               VARCHAR(100),
    gender                  TEXT CHECK (gender IN ('male', 'female', 'other')),
    date_of_birth           DATE,
    age_years               SMALLINT CHECK (age_years IS NULL OR age_years BETWEEN 0 AND 150),
    phone_number            VARCHAR(20),
    email                   VARCHAR(255),
    blood_group             VARCHAR(5),
    address                 TEXT,
    city                    VARCHAR(100),
    pin_code                VARCHAR(10),
    abha_number             VARCHAR(20),
    emergency_contact_name  VARCHAR(150),
    emergency_contact_phone VARCHAR(20),
    allergies               TEXT,
    notes                   TEXT,
    created_at              TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at              TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at              TIMESTAMP,
    created_by              INTEGER,
    updated_by              INTEGER
);
CREATE UNIQUE INDEX patients_patient_code_key ON patients (patient_code) WHERE deleted_at IS NULL;
CREATE INDEX patients_phone_number_idx ON patients (phone_number);
