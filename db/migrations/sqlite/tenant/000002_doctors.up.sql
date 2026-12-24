-- SQLite mirror of postgres/tenant/000002_doctors.up.sql. Keep names identical.
CREATE TABLE doctors (
    id                  INTEGER PRIMARY KEY,
    user_id             INTEGER UNIQUE,
    name                VARCHAR(150)  NOT NULL,
    phone_number        VARCHAR(20),
    email               VARCHAR(255),
    specialization      VARCHAR(150),
    qualification       VARCHAR(255),
    registration_number VARCHAR(50),
    consultation_fee    NUMERIC(12,2) NOT NULL DEFAULT 0,
    follow_up_fee       NUMERIC(12,2) NOT NULL DEFAULT 0,
    follow_up_days      SMALLINT      NOT NULL DEFAULT 7,
    is_active           BOOLEAN       NOT NULL DEFAULT 1,
    created_at          TIMESTAMP     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          TIMESTAMP     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at          TIMESTAMP,
    created_by          INTEGER,
    updated_by          INTEGER,
    CHECK (consultation_fee >= 0 AND follow_up_fee >= 0 AND follow_up_days >= 0)
);
CREATE INDEX doctors_is_active_idx ON doctors (is_active);
