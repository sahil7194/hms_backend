-- SQLite mirror of postgres/tenant/000012_prescription_items.up.sql. Keep names identical.
CREATE TABLE prescription_items (
    id              INTEGER PRIMARY KEY,
    consultation_id INTEGER      NOT NULL REFERENCES consultations (id),
    medicine_id     INTEGER      REFERENCES medicines (id),
    medicine_name   VARCHAR(200) NOT NULL,
    dosage          VARCHAR(50),
    frequency       VARCHAR(50),
    duration_days   SMALLINT CHECK (duration_days IS NULL OR duration_days > 0),
    timing          VARCHAR(50),
    instructions    VARCHAR(255),
    sort_order      SMALLINT     NOT NULL DEFAULT 0,
    created_at      TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX prescription_items_consultation_id_idx ON prescription_items (consultation_id);
CREATE INDEX prescription_items_medicine_id_idx ON prescription_items (medicine_id);
