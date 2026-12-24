-- SQLite mirror of postgres/tenant/000003_doctor_schedules.up.sql. Keep names identical.
CREATE TABLE doctor_schedules (
    id           INTEGER PRIMARY KEY,
    doctor_id    INTEGER   NOT NULL REFERENCES doctors (id),
    day_of_week  SMALLINT  NOT NULL CHECK (day_of_week BETWEEN 0 AND 6),
    start_time   TIME      NOT NULL,   -- 'HH:MM:SS' text
    end_time     TIME      NOT NULL,
    slot_minutes SMALLINT  CHECK (slot_minutes IS NULL OR slot_minutes > 0),
    max_patients SMALLINT  CHECK (max_patients IS NULL OR max_patients > 0),
    is_active    BOOLEAN   NOT NULL DEFAULT 1,
    created_at   TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at   TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK (end_time > start_time)
);
CREATE INDEX doctor_schedules_doctor_id_day_of_week_idx ON doctor_schedules (doctor_id, day_of_week);
