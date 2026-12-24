-- name: UpsertPlan :one
-- Seeded plans; safe to re-run.
INSERT INTO subscription_plans (code, name, description, price, validity_months, max_doctors, max_users, features,
                                is_active, created_at, updated_at)
VALUES (sqlc.arg('code'), sqlc.arg('name'), sqlc.narg('description'), sqlc.arg('price'), sqlc.arg('validity_months'),
        sqlc.narg('max_doctors'), sqlc.narg('max_users'), sqlc.arg('features'), sqlc.arg('is_active'),
        sqlc.arg('now'), sqlc.arg('now'))
ON CONFLICT (code) DO UPDATE
SET name = excluded.name, description = excluded.description, price = excluded.price,
    validity_months = excluded.validity_months, max_doctors = excluded.max_doctors, max_users = excluded.max_users,
    features = excluded.features, is_active = excluded.is_active, updated_at = excluded.updated_at
RETURNING *;

-- name: GetPlan :one
SELECT * FROM subscription_plans
WHERE id = $1 AND deleted_at IS NULL;

-- name: GetPlanByCode :one
SELECT * FROM subscription_plans
WHERE code = $1 AND deleted_at IS NULL;

-- name: CreateSubscription :one
INSERT INTO clinic_subscriptions (clinic_id, subscription_plan_id, status, price, max_doctors, max_users,
                                  valid_from, valid_till, auto_renew, created_at, updated_at)
VALUES (sqlc.arg('clinic_id'), sqlc.arg('subscription_plan_id'), sqlc.arg('status'), sqlc.arg('price'),
        sqlc.narg('max_doctors'), sqlc.narg('max_users'), sqlc.arg('valid_from'), sqlc.arg('valid_till'),
        sqlc.arg('auto_renew'), sqlc.arg('now'), sqlc.arg('now'))
RETURNING *;
