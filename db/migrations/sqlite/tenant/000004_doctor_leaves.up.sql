-- SQLite mirror of postgres/tenant/000004_doctor_leaves.up.sql. Keep names identical.
CREATE TABLE doctor_leaves (
    id         INTEGER PRIMARY KEY,
    doctor_id  INTEGER   NOT NULL REFERENCES doctors (id),
    leave_date DATE      NOT NULL,
    start_time TIME,
    end_time   TIME,
    reason     VARCHAR(255),
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by INTEGER,
    CHECK ((start_time IS NULL AND end_time IS NULL) OR (start_time IS NOT NULL AND end_time > start_time))
);
CREATE INDEX doctor_leaves_doctor_id_leave_date_idx ON doctor_leaves (doctor_id, leave_date);
