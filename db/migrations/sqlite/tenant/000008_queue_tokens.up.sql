-- SQLite mirror of postgres/tenant/000008_queue_tokens.up.sql. Keep names identical.
CREATE TABLE queue_tokens (
    id             INTEGER PRIMARY KEY,
    queue_date     DATE      NOT NULL,
    doctor_id      INTEGER   NOT NULL REFERENCES doctors (id),
    patient_id     INTEGER   NOT NULL REFERENCES patients (id),
    appointment_id INTEGER   UNIQUE REFERENCES appointments (id),
    token_number   INTEGER   NOT NULL,
    priority       SMALLINT  NOT NULL DEFAULT 0,
    status         TEXT      NOT NULL DEFAULT 'waiting'
                   CHECK (status IN ('waiting', 'called', 'in_consultation', 'completed', 'skipped', 'cancelled')),
    checked_in_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    called_at      TIMESTAMP,
    started_at     TIMESTAMP,
    completed_at   TIMESTAMP,
    created_at     TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at     TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by     INTEGER,
    updated_by     INTEGER,
    UNIQUE (doctor_id, queue_date, token_number)
);
CREATE INDEX queue_tokens_live_idx ON queue_tokens (doctor_id, queue_date, status, priority);
CREATE INDEX queue_tokens_patient_id_idx ON queue_tokens (patient_id);
