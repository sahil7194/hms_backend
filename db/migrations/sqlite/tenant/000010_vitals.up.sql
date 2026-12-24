-- SQLite mirror of postgres/tenant/000010_vitals.up.sql. Keep names identical.
CREATE TABLE vitals (
    id               INTEGER PRIMARY KEY,
    consultation_id  INTEGER      NOT NULL UNIQUE REFERENCES consultations (id),
    height_cm        NUMERIC(5,1),
    weight_kg        NUMERIC(5,1),
    temperature_c    NUMERIC(4,1),
    pulse_bpm        SMALLINT,
    bp_systolic      SMALLINT,
    bp_diastolic     SMALLINT,
    spo2_percent     SMALLINT CHECK (spo2_percent IS NULL OR spo2_percent BETWEEN 0 AND 100),
    respiratory_rate SMALLINT,
    recorded_by      INTEGER,
    recorded_at      TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK (
        (height_cm IS NULL OR height_cm > 0) AND (weight_kg IS NULL OR weight_kg > 0) AND
        (pulse_bpm IS NULL OR pulse_bpm > 0) AND (bp_systolic IS NULL OR bp_systolic > 0) AND
        (bp_diastolic IS NULL OR bp_diastolic > 0) AND (respiratory_rate IS NULL OR respiratory_rate > 0)
    )
);
