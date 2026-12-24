-- Free text shown on a manual / corrected invoice, and why a payment failed or was refunded.
ALTER TABLE invoices ADD COLUMN note VARCHAR(255);
ALTER TABLE payments ADD COLUMN status_reason VARCHAR(255);
