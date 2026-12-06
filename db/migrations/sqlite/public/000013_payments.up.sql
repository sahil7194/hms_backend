-- SQLite mirror of postgres/public/000013_payments.up.sql (tests / local dev). Keep names identical.
CREATE TABLE payments (
    id              INTEGER PRIMARY KEY,
    invoice_id      INTEGER       NOT NULL REFERENCES invoices (id),
    amount          NUMERIC(12,2) NOT NULL CHECK (amount > 0),
    payment_mode    TEXT          NOT NULL CHECK (payment_mode IN ('cash', 'upi', 'card', 'net_banking', 'cheque', 'bank_transfer')),
    payment_status  TEXT          NOT NULL DEFAULT 'pending' CHECK (payment_status IN ('pending', 'success', 'failed', 'refunded')),
    gateway         VARCHAR(50),
    gateway_ref     VARCHAR(100),
    gateway_payload TEXT          CHECK (gateway_payload IS NULL OR json_valid(gateway_payload)),
    paid_at         TIMESTAMP,
    created_at      TIMESTAMP     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      TIMESTAMP     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (gateway, gateway_ref)
);
CREATE INDEX payments_invoice_id_idx ON payments (invoice_id);
