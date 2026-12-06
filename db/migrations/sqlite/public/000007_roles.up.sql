-- SQLite mirror of postgres/public/000007_roles.up.sql (tests / local dev). Keep names identical.
CREATE TABLE roles (
    id          INTEGER PRIMARY KEY,
    clinic_id   INTEGER      REFERENCES clinics (id),
    code        VARCHAR(50)  NOT NULL,
    name        VARCHAR(100) NOT NULL,
    description VARCHAR(255),
    is_system   BOOLEAN      NOT NULL DEFAULT 0,
    created_at  TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at  TIMESTAMP,
    created_by  INTEGER,
    updated_by  INTEGER
);
CREATE UNIQUE INDEX roles_code_key ON roles (COALESCE(clinic_id, 0), code) WHERE deleted_at IS NULL;
