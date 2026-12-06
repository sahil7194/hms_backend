-- SQLite mirror of postgres/tenant/000001_settings.up.sql.
-- SQLite has no schemas: tenant tables live in the same database as public ones.
CREATE TABLE settings (
    id                   INTEGER     PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    patient_code_prefix  VARCHAR(10) NOT NULL DEFAULT 'P-',
    default_slot_minutes SMALLINT    NOT NULL DEFAULT 15 CHECK (default_slot_minutes > 0),
    token_reset          VARCHAR(20) NOT NULL DEFAULT 'daily_per_doctor' CHECK (token_reset IN ('daily_per_doctor', 'daily_clinic')),
    allow_online_booking BOOLEAN     NOT NULL DEFAULT 0,
    prescription_header  TEXT,
    prescription_footer  TEXT,
    created_at           TIMESTAMP   NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at           TIMESTAMP   NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by           INTEGER,
    updated_by           INTEGER
);
INSERT INTO settings (id) VALUES (1);
