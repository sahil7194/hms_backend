-- SQLite mirror of postgres/public/000015_coupons.up.sql (tests / local dev). Keep names identical.
-- Discount codes SSS staff enter when they assign or renew a plan.
CREATE TABLE coupons (
    id                  INTEGER PRIMARY KEY,
    code                VARCHAR(30)          NOT NULL,  -- upper case; cannot change after create
    description         VARCHAR(255),
    discount_type       TEXT                 NOT NULL CHECK (discount_type IN ('percent', 'flat')),
    discount_value      NUMERIC(12,2)        NOT NULL,  -- percent (20.00) or rupees
    max_discount        NUMERIC(12,2),                  -- percent only; null = no maximum
    valid_from          DATE                 NOT NULL,
    valid_till          DATE,                           -- null = no end date
    max_uses            INTEGER,                        -- null = no limit
    max_uses_per_clinic INTEGER,                        -- null = no limit
    is_active           BOOLEAN              NOT NULL DEFAULT 1,
    created_at          TIMESTAMP            NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          TIMESTAMP            NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT coupons_code_key UNIQUE (code),
    CONSTRAINT coupons_discount_value_check CHECK (discount_value > 0 AND (discount_type = 'flat' OR discount_value <= 100)),
    CONSTRAINT coupons_max_discount_check CHECK (max_discount IS NULL OR (discount_type = 'percent' AND max_discount > 0)),
    CONSTRAINT coupons_valid_till_check CHECK (valid_till IS NULL OR valid_till >= valid_from),
    CONSTRAINT coupons_max_uses_check CHECK (max_uses IS NULL OR max_uses > 0),
    CONSTRAINT coupons_max_uses_per_clinic_check CHECK (max_uses_per_clinic IS NULL OR max_uses_per_clinic > 0)
);

-- Plans a coupon works with; no rows = every plan.
CREATE TABLE coupon_plans (
    coupon_id            INTEGER NOT NULL REFERENCES coupons (id) ON DELETE CASCADE,
    subscription_plan_id INTEGER NOT NULL REFERENCES subscription_plans (id),
    PRIMARY KEY (coupon_id, subscription_plan_id)
);
CREATE INDEX coupon_plans_subscription_plan_id_idx ON coupon_plans (subscription_plan_id);

-- What the invoice was reduced by, copied in so later coupon edits never change it.
ALTER TABLE invoices ADD COLUMN discount_amount NUMERIC(12,2) NOT NULL DEFAULT 0 CHECK (discount_amount >= 0);
ALTER TABLE invoices ADD COLUMN coupon_code VARCHAR(30);
ALTER TABLE invoices ADD COLUMN coupon_detail VARCHAR(100);  -- "20% off, up to ₹3,000"

-- One row per discounted invoice. released_at is set when the invoice is voided: the use is given back.
CREATE TABLE coupon_redemptions (
    id          INTEGER PRIMARY KEY,
    coupon_id   INTEGER      NOT NULL REFERENCES coupons (id),
    clinic_id   INTEGER      NOT NULL REFERENCES clinics (id),
    invoice_id  INTEGER      NOT NULL REFERENCES invoices (id),
    released_at TIMESTAMP,
    created_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT coupon_redemptions_invoice_id_key UNIQUE (invoice_id)
);
CREATE INDEX coupon_redemptions_coupon_id_clinic_id_idx ON coupon_redemptions (coupon_id, clinic_id);
CREATE INDEX coupon_redemptions_clinic_id_idx ON coupon_redemptions (clinic_id);

-- Databases seeded before coupons existed: whoever may do something with plans may do the same
-- with coupons. On a new database there is nothing to copy; cmd/seed grants them.
INSERT INTO permissions (code, module, scope, description)
SELECT REPLACE(code, 'platform.plan.', 'platform.coupon.'), 'coupon', scope, REPLACE(description, 'plans', 'coupons')
FROM permissions WHERE code LIKE 'platform.plan.%'
ON CONFLICT (code) DO NOTHING;
INSERT INTO role_permissions (role_id, permission_id)
SELECT rp.role_id, c.id
FROM role_permissions rp
JOIN permissions p ON p.id = rp.permission_id AND p.code LIKE 'platform.plan.%'
JOIN permissions c ON c.code = REPLACE(p.code, 'platform.plan.', 'platform.coupon.')
WHERE true
ON CONFLICT (role_id, permission_id) DO NOTHING;
