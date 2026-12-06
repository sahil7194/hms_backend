CREATE TABLE role_permissions (
    role_id       BIGINT      NOT NULL REFERENCES roles (id),
    permission_id BIGINT      NOT NULL REFERENCES permissions (id),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (role_id, permission_id)
);
CREATE INDEX role_permissions_permission_id_idx ON role_permissions (permission_id);
