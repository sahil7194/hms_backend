-- Next token, race-free:
--   INSERT INTO queue_counters (doctor_id, queue_date, last_token) VALUES ($1, $2, 1)
--   ON CONFLICT (doctor_id, queue_date) DO UPDATE SET last_token = queue_counters.last_token + 1
--   RETURNING last_token;
CREATE TABLE queue_counters (
    doctor_id  BIGINT  NOT NULL REFERENCES doctors (id),
    queue_date DATE    NOT NULL,
    last_token INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (doctor_id, queue_date)
);
