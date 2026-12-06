-- SQLite mirror of postgres/public/000006_permissions.up.sql (tests / local dev). Keep names identical.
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
