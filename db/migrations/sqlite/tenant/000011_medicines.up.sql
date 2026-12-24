-- SQLite mirror of postgres/tenant/000011_medicines.up.sql. Keep names identical.
CREATE TABLE medicines (
    id                    INTEGER PRIMARY KEY,
    name                  VARCHAR(200) NOT NULL COLLATE NOCASE,
    generic_name          VARCHAR(200),
    form                  VARCHAR(30),
    strength              VARCHAR(50),
    default_dosage        VARCHAR(50),
    default_frequency     VARCHAR(50),
    default_duration_days SMALLINT CHECK (default_duration_days IS NULL OR default_duration_days > 0),
    is_active             BOOLEAN      NOT NULL DEFAULT 1,
    created_at            TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX medicines_name_key ON medicines (name);
