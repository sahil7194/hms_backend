-- SQLite mirror of postgres/public/000001_auth_access.up.sql (used by tests / local dev).
-- Keep table, column and index names identical: error mapping relies on them.
-- Enums become TEXT + CHECK; timestamptz becomes TIMESTAMP; identities become INTEGER PRIMARY KEY.

CREATE TABLE clinics (
    id                      INTEGER PRIMARY KEY,
    name                    VARCHAR(200) NOT NULL,
    slug                    VARCHAR(100) NOT NULL COLLATE NOCASE,
    org_type                TEXT         NOT NULL DEFAULT 'clinic' CHECK (org_type IN ('clinic', 'small_hospital')),
    schema_name             VARCHAR(63)  NOT NULL UNIQUE,
    status                  TEXT         NOT NULL DEFAULT 'provisioning' CHECK (status IN ('provisioning', 'active', 'suspended', 'closed')),
    timezone                VARCHAR(50)  NOT NULL DEFAULT 'Asia/Kolkata',
    current_subscription_id INTEGER,
    email                   VARCHAR(255),
    phone_number            VARCHAR(20),
    address                 TEXT,
    city                    VARCHAR(100),
    state                   VARCHAR(100),
    pin_code                VARCHAR(10),
    gstin                   VARCHAR(15),
    created_at              TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at              TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at              TIMESTAMP
);
CREATE UNIQUE INDEX clinics_slug_key ON clinics (slug);
CREATE INDEX clinics_status_idx ON clinics (status);

CREATE TABLE users (
    id            INTEGER PRIMARY KEY,
    clinic_id     INTEGER REFERENCES clinics (id),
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

CREATE TABLE user_sessions (
    id                 INTEGER PRIMARY KEY,
    user_id            INTEGER      NOT NULL REFERENCES users (id),
    refresh_token_hash VARCHAR(255) NOT NULL UNIQUE,
    user_agent         VARCHAR(255),
    ip_address         VARCHAR(45),
    expires_at         TIMESTAMP    NOT NULL,
    revoked_at         TIMESTAMP,
    created_at         TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX user_sessions_user_id_idx ON user_sessions (user_id);
CREATE INDEX user_sessions_expires_at_idx ON user_sessions (expires_at);

CREATE TABLE password_resets (
    id         INTEGER PRIMARY KEY,
    user_id    INTEGER      NOT NULL REFERENCES users (id),
    token_hash VARCHAR(255) NOT NULL UNIQUE,
    expires_at TIMESTAMP    NOT NULL,
    used_at    TIMESTAMP,
    created_at TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX password_resets_user_id_idx ON password_resets (user_id);

CREATE TABLE permissions (
    id          INTEGER PRIMARY KEY,
    code        VARCHAR(100) NOT NULL UNIQUE,
    module      VARCHAR(50)  NOT NULL,
    scope       TEXT         NOT NULL CHECK (scope IN ('platform', 'clinic')),
    description VARCHAR(255),
    created_at  TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX permissions_module_idx ON permissions (module);

CREATE TABLE roles (
    id          INTEGER PRIMARY KEY,
    clinic_id   INTEGER REFERENCES clinics (id),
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

CREATE TABLE role_permissions (
    role_id       INTEGER   NOT NULL REFERENCES roles (id),
    permission_id INTEGER   NOT NULL REFERENCES permissions (id),
    created_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (role_id, permission_id)
);
CREATE INDEX role_permissions_permission_id_idx ON role_permissions (permission_id);

CREATE TABLE user_roles (
    user_id    INTEGER   NOT NULL REFERENCES users (id),
    role_id    INTEGER   NOT NULL REFERENCES roles (id),
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by INTEGER,
    PRIMARY KEY (user_id, role_id)
);
CREATE INDEX user_roles_role_id_idx ON user_roles (role_id);
