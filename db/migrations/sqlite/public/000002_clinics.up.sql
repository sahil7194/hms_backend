-- SQLite mirror of postgres/public/000002_clinics.up.sql (tests / local dev). Keep names identical.
CREATE TABLE clinics (
    id                      INTEGER PRIMARY KEY,
    name                    VARCHAR(200) NOT NULL,
    slug                    VARCHAR(100) NOT NULL COLLATE NOCASE,
    org_type                TEXT         NOT NULL DEFAULT 'clinic' CHECK (org_type IN ('clinic', 'small_hospital')),
    schema_name             VARCHAR(63)  NOT NULL UNIQUE CHECK (schema_name GLOB 'clinic_[0-9]*'),
    status                  TEXT         NOT NULL DEFAULT 'provisioning' CHECK (status IN ('provisioning', 'active', 'suspended', 'closed')),
    timezone                VARCHAR(50)  NOT NULL DEFAULT 'Asia/Kolkata',
    -- FK to clinic_subscriptions: SQLite cannot add it later with ALTER TABLE,
    -- and a forward reference here would block inserts, so it is not enforced on SQLite.
    current_subscription_id INTEGER,
    email                   VARCHAR(255),
    phone_number            VARCHAR(20),
    address                 TEXT,
    city                    VARCHAR(100),
    state                   VARCHAR(100),
    pin_code                VARCHAR(10),
    gstin                   VARCHAR(15),
    created_at              TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at              TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at              TIMESTAMP
);
CREATE UNIQUE INDEX clinics_slug_key ON clinics (slug);
CREATE INDEX clinics_status_idx ON clinics (status);
