-- SQLite mirror of postgres/public/000012_invoices.up.sql (tests / local dev). Keep names identical.
CREATE TABLE invoices (
    id                     INTEGER PRIMARY KEY,
    invoice_number         VARCHAR(30)   NOT NULL UNIQUE,
    clinic_id              INTEGER       NOT NULL REFERENCES clinics (id),
    clinic_subscription_id INTEGER       NOT NULL,
    billing_name           VARCHAR(200)  NOT NULL,
    billing_gstin          VARCHAR(15),
    subtotal               NUMERIC(12,2) NOT NULL,
    tax_amount             NUMERIC(12,2) NOT NULL DEFAULT 0,
    total_amount           NUMERIC(12,2) NOT NULL,
    amount_paid            NUMERIC(12,2) NOT NULL DEFAULT 0,
    currency               CHAR(3)       NOT NULL DEFAULT 'INR',
    status                 TEXT          NOT NULL DEFAULT 'issued' CHECK (status IN ('draft', 'issued', 'partially_paid', 'paid', 'void')),
    issued_at              TIMESTAMP,
    due_date               DATE,
    paid_at                TIMESTAMP,
    created_at             TIMESTAMP     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at             TIMESTAMP     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (clinic_subscription_id, clinic_id) REFERENCES clinic_subscriptions (id, clinic_id),
    CHECK (subtotal >= 0 AND tax_amount >= 0 AND total_amount >= 0 AND amount_paid >= 0)
);
CREATE INDEX invoices_clinic_id_created_at_idx ON invoices (clinic_id, created_at);
CREATE INDEX invoices_clinic_subscription_id_idx ON invoices (clinic_subscription_id);
CREATE INDEX invoices_status_idx ON invoices (status);
