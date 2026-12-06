-- Runs inside each clinic schema (search_path = clinic_<id>, public).
CREATE TABLE settings (
    id                   SMALLINT     PRIMARY KEY DEFAULT 1,
    patient_code_prefix  VARCHAR(10)  NOT NULL DEFAULT 'P-',
    default_slot_minutes SMALLINT     NOT NULL DEFAULT 15,
    token_reset          VARCHAR(20)  NOT NULL DEFAULT 'daily_per_doctor',
    allow_online_booking BOOLEAN      NOT NULL DEFAULT false,
    prescription_header  TEXT,
    prescription_footer  TEXT,
    created_at           TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at           TIMESTAMPTZ  NOT NULL DEFAULT now(),
    created_by           BIGINT,
    updated_by           BIGINT,
    CONSTRAINT settings_single_row CHECK (id = 1),
    CONSTRAINT settings_token_reset_check CHECK (token_reset IN ('daily_per_doctor', 'daily_clinic')),
    CONSTRAINT settings_default_slot_minutes_check CHECK (default_slot_minutes > 0)
);
INSERT INTO settings (id) VALUES (1);
