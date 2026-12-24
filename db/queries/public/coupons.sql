-- name: ListCoupons :many
-- Newest first. used counts the uses that were not given back; status is worked out from it and today.
-- id and code pick a single coupon.
WITH c AS (
    SELECT cp.*, COALESCE(r.used, 0) AS used,
           CAST(CASE
             WHEN NOT cp.is_active THEN 'inactive'
             WHEN cp.valid_till < sqlc.arg('today') THEN 'expired'
             WHEN r.used >= cp.max_uses THEN 'used_up'
             WHEN cp.valid_from > sqlc.arg('today') THEN 'scheduled'
             ELSE 'active'
           END AS TEXT) AS status
    FROM coupons cp
    LEFT JOIN (SELECT coupon_id, COUNT(*) AS used FROM coupon_redemptions WHERE released_at IS NULL GROUP BY coupon_id) r
           ON r.coupon_id = cp.id
)
SELECT * FROM c
WHERE (CAST(sqlc.narg('id') AS BIGINT) IS NULL OR c.id = sqlc.narg('id'))
  AND (CAST(sqlc.narg('code') AS TEXT) IS NULL OR c.code = sqlc.narg('code'))
  AND (CAST(sqlc.narg('status') AS TEXT) IS NULL OR c.status = sqlc.narg('status'))
  AND (CAST(sqlc.narg('search') AS TEXT) IS NULL OR LOWER(c.code) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR LOWER(c.description) LIKE '%' || LOWER(sqlc.narg('search')) || '%')
ORDER BY c.id DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountCouponsByStatus :many
WITH c AS (
    SELECT cp.*, COALESCE(r.used, 0) AS used,
           CAST(CASE
             WHEN NOT cp.is_active THEN 'inactive'
             WHEN cp.valid_till < sqlc.arg('today') THEN 'expired'
             WHEN r.used >= cp.max_uses THEN 'used_up'
             WHEN cp.valid_from > sqlc.arg('today') THEN 'scheduled'
             ELSE 'active'
           END AS TEXT) AS status
    FROM coupons cp
    LEFT JOIN (SELECT coupon_id, COUNT(*) AS used FROM coupon_redemptions WHERE released_at IS NULL GROUP BY coupon_id) r
           ON r.coupon_id = cp.id
)
SELECT c.status, COUNT(*) AS total FROM c
WHERE (CAST(sqlc.narg('search') AS TEXT) IS NULL OR LOWER(c.code) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR LOWER(c.description) LIKE '%' || LOWER(sqlc.narg('search')) || '%')
GROUP BY c.status;

-- name: LockCoupon :execrows
-- Row lock until commit: two clinics cannot both take the last use.
UPDATE coupons SET updated_at = updated_at
WHERE code = sqlc.arg('code');

-- name: CreateCoupon :one
INSERT INTO coupons (code, description, discount_type, discount_value, max_discount, valid_from, valid_till, max_uses,
                     max_uses_per_clinic, is_active, created_at, updated_at)
VALUES (sqlc.arg('code'), sqlc.narg('description'), sqlc.arg('discount_type'), sqlc.arg('discount_value'),
        sqlc.narg('max_discount'), sqlc.arg('valid_from'), sqlc.narg('valid_till'), sqlc.narg('max_uses'),
        sqlc.narg('max_uses_per_clinic'), sqlc.arg('is_active'), sqlc.arg('now'), sqlc.arg('now'))
RETURNING id;

-- name: UpdateCoupon :exec
UPDATE coupons
SET description = sqlc.narg('description'), discount_type = sqlc.arg('discount_type'), discount_value = sqlc.arg('discount_value'),
    max_discount = sqlc.narg('max_discount'), valid_from = sqlc.arg('valid_from'), valid_till = sqlc.narg('valid_till'),
    max_uses = sqlc.narg('max_uses'), max_uses_per_clinic = sqlc.narg('max_uses_per_clinic'), is_active = sqlc.arg('is_active'),
    updated_at = sqlc.arg('now')
WHERE id = sqlc.arg('id');

-- name: DeleteCoupon :exec
DELETE FROM coupons WHERE id = sqlc.arg('id');

-- name: ListCouponPlans :many
SELECT p.id, p.code, p.name
FROM coupon_plans cp
JOIN subscription_plans p ON p.id = cp.subscription_plan_id
WHERE cp.coupon_id = sqlc.arg('coupon_id')
ORDER BY p.id;

-- name: AddCouponPlan :exec
INSERT INTO coupon_plans (coupon_id, subscription_plan_id)
VALUES (sqlc.arg('coupon_id'), sqlc.arg('plan_id'));

-- name: ClearCouponPlans :exec
DELETE FROM coupon_plans WHERE coupon_id = sqlc.arg('coupon_id');

-- name: CountCouponRedemptions :one
-- Every use ever, given back or not.
SELECT COUNT(*) FROM coupon_redemptions WHERE coupon_id = sqlc.arg('coupon_id');

-- name: CountClinicCouponUses :one
SELECT COUNT(*) FROM coupon_redemptions
WHERE coupon_id = sqlc.arg('coupon_id') AND clinic_id = sqlc.arg('clinic_id') AND released_at IS NULL;

-- name: CreateCouponRedemption :exec
INSERT INTO coupon_redemptions (coupon_id, clinic_id, invoice_id, created_at)
VALUES (sqlc.arg('coupon_id'), sqlc.arg('clinic_id'), sqlc.arg('invoice_id'), sqlc.arg('now'));

-- name: ReleaseCouponRedemption :exec
-- The invoice was voided: the use is available again.
UPDATE coupon_redemptions SET released_at = sqlc.arg('released_at')
WHERE invoice_id = sqlc.arg('invoice_id') AND released_at IS NULL;
