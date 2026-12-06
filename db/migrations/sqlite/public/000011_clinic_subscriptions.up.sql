-- SQLite mirror of postgres/public/000011_clinic_subscriptions.up.sql (tests / local dev). Keep names identical.
-- The PostgreSQL EXCLUDE constraint (one trial/active plan per clinic per day)
-- has no SQLite equivalent; the subscription service must check overlaps too.
CREATE TABLE clinic_subscriptions (
    id                   INTEGER PRIMARY KEY,
    clinic_id            INTEGER       NOT NULL REFERENCES clinics (id),
    subscription_plan_id INTEGER       NOT NULL REFERENCES subscription_plans (id),
    status               TEXT          NOT NULL DEFAULT 'active' CHECK (status IN ('trial', 'active', 'expired', 'cancelled')),
    price                NUMERIC(12,2) NOT NULL CHECK (price >= 0),
    max_doctors          INTEGER,
    max_users            INTEGER,
    valid_from           DATE          NOT NULL,
    valid_till           DATE          NOT NULL,
    auto_renew           BOOLEAN       NOT NULL DEFAULT 0,
    cancelled_at         TIMESTAMP,
    created_at           TIMESTAMP     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at           TIMESTAMP     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (id, clinic_id),
    CHECK (valid_till >= valid_from)
);
CREATE INDEX clinic_subscriptions_clinic_id_valid_till_idx ON clinic_subscriptions (clinic_id, valid_till);
CREATE INDEX clinic_subscriptions_status_valid_till_idx ON clinic_subscriptions (status, valid_till);
CREATE INDEX clinic_subscriptions_subscription_plan_id_idx ON clinic_subscriptions (subscription_plan_id);
