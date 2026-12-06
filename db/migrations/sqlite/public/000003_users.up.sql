-- SQLite mirror of postgres/public/000003_users.up.sql (tests / local dev). Keep names identical.
CREATE TABLE users (
    id            INTEGER PRIMARY KEY,
    clinic_id     INTEGER      REFERENCES clinics (id),
    name          VARCHAR(150) NOT NULL,
    email         VARCHAR(255) NOT NULL COLLATE NOCASE,
    phone_number  VARCHAR(20),
    password_hash VARCHAR(255) NOT NULL,
    is_active     BOOLEAN      NOT NULL DEFAULT 1,
    last_login_at TIMESTAMP,
    created_at    TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at    TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at    TIMESTAMP,
    created_by    INTEGER,
    updated_by    INTEGER
);
CREATE UNIQUE INDEX users_email_key ON users (email) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX users_phone_number_key ON users (phone_number) WHERE deleted_at IS NULL;
CREATE INDEX users_clinic_id_idx ON users (clinic_id);
