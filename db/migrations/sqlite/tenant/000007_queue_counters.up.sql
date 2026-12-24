-- SQLite mirror of postgres/tenant/000007_queue_counters.up.sql. Keep names identical.
CREATE TABLE queue_counters (
    doctor_id  INTEGER NOT NULL REFERENCES doctors (id),
    queue_date DATE    NOT NULL,
    last_token INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (doctor_id, queue_date)
);
