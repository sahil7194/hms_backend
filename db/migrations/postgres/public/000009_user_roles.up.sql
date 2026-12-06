-- Many roles per user (owner-doctor = clinic_admin + doctor).
CREATE TABLE user_roles (
    user_id    BIGINT      NOT NULL REFERENCES users (id),
    role_id    BIGINT      NOT NULL REFERENCES roles (id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by BIGINT,
    PRIMARY KEY (user_id, role_id)
);
CREATE INDEX user_roles_role_id_idx ON user_roles (role_id);

-- A clinic user may only hold that clinic's roles; a platform user only platform roles.
CREATE FUNCTION user_roles_same_clinic() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF (SELECT clinic_id FROM roles WHERE id = NEW.role_id)
       IS DISTINCT FROM (SELECT clinic_id FROM users WHERE id = NEW.user_id) THEN
        RAISE EXCEPTION 'role does not belong to the user''s clinic'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'user_roles_role_id_check';
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER user_roles_same_clinic
BEFORE INSERT OR UPDATE ON user_roles
FOR EACH ROW EXECUTE FUNCTION user_roles_same_clinic();
