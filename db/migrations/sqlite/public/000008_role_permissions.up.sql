-- SQLite mirror of postgres/public/000008_role_permissions.up.sql (tests / local dev). Keep names identical.
CREATE TABLE role_permissions (
    role_id       INTEGER   NOT NULL REFERENCES roles (id),
    permission_id INTEGER   NOT NULL REFERENCES permissions (id),
    created_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (role_id, permission_id)
);
CREATE INDEX role_permissions_permission_id_idx ON role_permissions (permission_id);
