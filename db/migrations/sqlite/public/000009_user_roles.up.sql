-- SQLite mirror of postgres/public/000009_user_roles.up.sql (tests / local dev). Keep names identical.
CREATE TABLE user_roles (
    user_id    INTEGER   NOT NULL REFERENCES users (id),
    role_id    INTEGER   NOT NULL REFERENCES roles (id),
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by INTEGER,
    PRIMARY KEY (user_id, role_id)
);
CREATE INDEX user_roles_role_id_idx ON user_roles (role_id);

-- A clinic user may only hold that clinic's roles; a platform user only platform roles.
CREATE TRIGGER user_roles_same_clinic_insert BEFORE INSERT ON user_roles
WHEN (SELECT clinic_id FROM roles WHERE id = NEW.role_id) IS NOT (SELECT clinic_id FROM users WHERE id = NEW.user_id)
BEGIN
    SELECT RAISE(ABORT, 'role does not belong to the user''s clinic');
END;

CREATE TRIGGER user_roles_same_clinic_update BEFORE UPDATE ON user_roles
WHEN (SELECT clinic_id FROM roles WHERE id = NEW.role_id) IS NOT (SELECT clinic_id FROM users WHERE id = NEW.user_id)
BEGIN
    SELECT RAISE(ABORT, 'role does not belong to the user''s clinic');
END;
