-- SQLite mirror of postgres/public/000014_billing_notes.up.sql (tests / local dev). Keep names identical.
ALTER TABLE invoices ADD COLUMN note VARCHAR(255);
ALTER TABLE payments ADD COLUMN status_reason VARCHAR(255);
