-- SQLite mirror of postgres/public/000010_subscription_plans.up.sql (tests / local dev). Keep names identical.
CREATE TABLE subscription_plans (
    id              INTEGER PRIMARY KEY,
    code            VARCHAR(50)   NOT NULL UNIQUE,
    name            VARCHAR(100)  NOT NULL,
    description     TEXT,
    price           NUMERIC(12,2) NOT NULL CHECK (price >= 0),
    validity_months SMALLINT      NOT NULL CHECK (validity_months > 0),
    max_doctors     INTEGER       CHECK (max_doctors IS NULL OR max_doctors > 0),
    max_users       INTEGER       CHECK (max_users IS NULL OR max_users > 0),
    features        TEXT          NOT NULL DEFAULT '{}' CHECK (json_valid(features)),
    is_active       BOOLEAN       NOT NULL DEFAULT 1,
    created_at      TIMESTAMP     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      TIMESTAMP     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at      TIMESTAMP
);
