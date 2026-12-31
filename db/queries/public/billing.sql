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

-- ---------- plans ----------

-- name: ListPlans :many
SELECT p.*,
       (SELECT COUNT(DISTINCT cs.clinic_id) FROM clinic_subscriptions cs
        WHERE cs.subscription_plan_id = p.id AND cs.status IN ('trial', 'active')) AS clinics_count
FROM subscription_plans p
WHERE p.deleted_at IS NULL
  AND (CAST(sqlc.narg('is_active') AS BOOLEAN) IS NULL OR p.is_active = sqlc.narg('is_active'))
  AND (CAST(sqlc.narg('search') AS TEXT) IS NULL
       OR LOWER(p.name) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR LOWER(p.code) LIKE '%' || LOWER(sqlc.narg('search')) || '%')
ORDER BY p.id
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountPlans :one
SELECT COUNT(*) FROM subscription_plans p
WHERE p.deleted_at IS NULL
  AND (CAST(sqlc.narg('is_active') AS BOOLEAN) IS NULL OR p.is_active = sqlc.narg('is_active'))
  AND (CAST(sqlc.narg('search') AS TEXT) IS NULL
       OR LOWER(p.name) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR LOWER(p.code) LIKE '%' || LOWER(sqlc.narg('search')) || '%');

-- name: CountPlanClinics :one
-- Clinics with a running or upcoming subscription on this plan.
SELECT COUNT(DISTINCT clinic_id) FROM clinic_subscriptions
WHERE subscription_plan_id = sqlc.arg('plan_id') AND status IN ('trial', 'active');

-- name: CreatePlan :one
INSERT INTO subscription_plans (code, name, description, price, validity_months, max_doctors, max_users, features,
                                is_active, created_at, updated_at)
VALUES (sqlc.arg('code'), sqlc.arg('name'), sqlc.narg('description'), sqlc.arg('price'), sqlc.arg('validity_months'),
        sqlc.narg('max_doctors'), sqlc.narg('max_users'), sqlc.arg('features'), sqlc.arg('is_active'),
        sqlc.arg('now'), sqlc.arg('now'))
RETURNING *;

-- name: UpdatePlan :exec
UPDATE subscription_plans
SET name = sqlc.arg('name'), description = sqlc.narg('description'), price = sqlc.arg('price'),
    validity_months = sqlc.arg('validity_months'), max_doctors = sqlc.narg('max_doctors'), max_users = sqlc.narg('max_users'),
    features = sqlc.arg('features'), is_active = sqlc.arg('is_active'), updated_at = sqlc.arg('now')
WHERE id = sqlc.arg('id') AND deleted_at IS NULL;

-- name: SoftDeletePlan :exec
UPDATE subscription_plans SET deleted_at = sqlc.arg('now'), updated_at = sqlc.arg('now')
WHERE id = sqlc.arg('id') AND deleted_at IS NULL;

-- ---------- subscriptions ----------

-- name: GetSubscription :one
SELECT cs.*, c.name AS clinic_name, c.current_subscription_id, p.code AS plan_code, p.name AS plan_name
FROM clinic_subscriptions cs
JOIN clinics c            ON c.id = cs.clinic_id
JOIN subscription_plans p ON p.id = cs.subscription_plan_id
WHERE cs.id = sqlc.arg('id');

-- name: ListSubscriptions :many
-- sort: valid_till | -valid_till | created_at | -created_at (default newest first).
SELECT cs.*, c.name AS clinic_name, c.current_subscription_id, p.code AS plan_code, p.name AS plan_name
FROM clinic_subscriptions cs
JOIN clinics c            ON c.id = cs.clinic_id
JOIN subscription_plans p ON p.id = cs.subscription_plan_id
WHERE c.deleted_at IS NULL
  AND (CAST(sqlc.narg('clinic_id') AS BIGINT) IS NULL OR cs.clinic_id = sqlc.narg('clinic_id'))
  AND (CAST(sqlc.narg('plan_id') AS BIGINT) IS NULL OR cs.subscription_plan_id = sqlc.narg('plan_id'))
  AND (CAST(sqlc.narg('status') AS TEXT) IS NULL OR CAST(cs.status AS TEXT) = sqlc.narg('status'))
  AND (CAST(sqlc.narg('expiring_till') AS DATE) IS NULL
       OR (cs.status IN ('trial', 'active') AND cs.valid_till >= sqlc.arg('today') AND cs.valid_till <= sqlc.narg('expiring_till')))
ORDER BY
  CASE WHEN CAST(sqlc.arg('sort') AS TEXT) = 'valid_till' THEN cs.valid_till END ASC,
  CASE WHEN CAST(sqlc.arg('sort') AS TEXT) = '-valid_till' THEN cs.valid_till END DESC,
  CASE WHEN CAST(sqlc.arg('sort') AS TEXT) = 'created_at' THEN cs.created_at END ASC,
  cs.created_at DESC, cs.id DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountSubscriptions :one
SELECT COUNT(*)
FROM clinic_subscriptions cs
JOIN clinics c            ON c.id = cs.clinic_id
JOIN subscription_plans p ON p.id = cs.subscription_plan_id
WHERE c.deleted_at IS NULL
  AND (CAST(sqlc.narg('clinic_id') AS BIGINT) IS NULL OR cs.clinic_id = sqlc.narg('clinic_id'))
  AND (CAST(sqlc.narg('plan_id') AS BIGINT) IS NULL OR cs.subscription_plan_id = sqlc.narg('plan_id'))
  AND (CAST(sqlc.narg('status') AS TEXT) IS NULL OR CAST(cs.status AS TEXT) = sqlc.narg('status'))
  AND (CAST(sqlc.narg('expiring_till') AS DATE) IS NULL
       OR (cs.status IN ('trial', 'active') AND cs.valid_till >= sqlc.arg('today') AND cs.valid_till <= sqlc.narg('expiring_till')));

-- name: ListClinicSubscriptions :many
-- All rows of one clinic, latest start first: overlap checks and picking the current one.
SELECT * FROM clinic_subscriptions
WHERE clinic_id = sqlc.arg('clinic_id')
ORDER BY valid_from DESC, id DESC;

-- name: HasValidSubscription :one
-- Per-request plan gate. Reads the rows, not clinics.current_subscription_id, so a renewal
-- starting today counts before the nightly job has moved the pointer.
SELECT EXISTS (
    SELECT 1 FROM clinic_subscriptions
    WHERE clinic_id = sqlc.arg('clinic_id') AND status IN ('trial', 'active')
      AND valid_from <= sqlc.arg('today') AND valid_till >= sqlc.arg('today')
);

-- name: UpdateSubscriptionTerms :exec
UPDATE clinic_subscriptions
SET auto_renew = sqlc.arg('auto_renew'), valid_till = sqlc.arg('valid_till'), updated_at = sqlc.arg('now')
WHERE id = sqlc.arg('id');

-- name: CancelSubscription :exec
UPDATE clinic_subscriptions
SET status = 'cancelled', cancelled_at = sqlc.arg('cancelled_at'), auto_renew = FALSE, updated_at = sqlc.arg('now')
WHERE id = sqlc.arg('id');

-- name: ListEndedSubscriptions :many
-- Candidates for the expiry job; the caller compares with "today" in the clinic's timezone.
SELECT cs.id, cs.clinic_id, cs.valid_till, c.timezone
FROM clinic_subscriptions cs
JOIN clinics c ON c.id = cs.clinic_id
WHERE cs.status IN ('trial', 'active') AND cs.valid_till <= sqlc.arg('on_or_before')
ORDER BY cs.id;

-- name: ExpireSubscription :execrows
UPDATE clinic_subscriptions SET status = 'expired', updated_at = sqlc.arg('now')
WHERE id = sqlc.arg('id') AND status IN ('trial', 'active') AND valid_till < sqlc.arg('today');

-- name: ListClinicsWithUpcoming :many
-- Clinics whose current subscription is not the one running today.
SELECT DISTINCT cs.clinic_id
FROM clinic_subscriptions cs
JOIN clinics c ON c.id = cs.clinic_id AND c.deleted_at IS NULL
WHERE cs.status IN ('trial', 'active') AND cs.valid_from <= sqlc.arg('today')
  AND (c.current_subscription_id IS NULL OR c.current_subscription_id <> cs.id);

-- ---------- invoices ----------

-- name: CreateInvoice :one
-- invoice_number is set right after with SetInvoiceNumber (it is derived from the id).
INSERT INTO invoices (invoice_number, clinic_id, clinic_subscription_id, billing_name, billing_gstin, subtotal, tax_amount,
                      total_amount, discount_amount, coupon_code, coupon_detail, status, issued_at, due_date, paid_at, note,
                      created_at, updated_at)
VALUES (sqlc.arg('invoice_number'), sqlc.arg('clinic_id'), sqlc.arg('clinic_subscription_id'), sqlc.arg('billing_name'),
        sqlc.narg('billing_gstin'), sqlc.arg('subtotal'), sqlc.arg('tax_amount'), sqlc.arg('total_amount'),
        sqlc.arg('discount_amount'), sqlc.narg('coupon_code'), sqlc.narg('coupon_detail'), sqlc.arg('status'),
        sqlc.narg('issued_at'), sqlc.narg('due_date'), sqlc.narg('paid_at'), sqlc.narg('note'), sqlc.arg('now'), sqlc.arg('now'))
RETURNING id;

-- name: SetInvoiceNumber :exec
UPDATE invoices SET invoice_number = sqlc.arg('invoice_number')
WHERE id = sqlc.arg('id');

-- name: LockInvoice :execrows
-- Row lock until commit; taken before reading an invoice that is about to change.
UPDATE invoices SET updated_at = updated_at
WHERE id = sqlc.arg('id');

-- name: GetInvoice :one
SELECT i.*, c.name AS clinic_name, cs.valid_from, cs.valid_till, cs.max_doctors, cs.max_users, p.name AS plan_name
FROM invoices i
JOIN clinics c               ON c.id = i.clinic_id
JOIN clinic_subscriptions cs ON cs.id = i.clinic_subscription_id
JOIN subscription_plans p    ON p.id = cs.subscription_plan_id
WHERE i.id = sqlc.arg('id');

-- name: GetInvoiceIDByNumber :one
SELECT id FROM invoices WHERE invoice_number = sqlc.arg('invoice_number');

-- name: ListInvoices :many
SELECT i.*, c.name AS clinic_name, cs.valid_from, cs.valid_till, cs.max_doctors, cs.max_users, p.name AS plan_name
FROM invoices i
JOIN clinics c               ON c.id = i.clinic_id
JOIN clinic_subscriptions cs ON cs.id = i.clinic_subscription_id
JOIN subscription_plans p    ON p.id = cs.subscription_plan_id
WHERE (CAST(sqlc.narg('clinic_id') AS BIGINT) IS NULL OR i.clinic_id = sqlc.narg('clinic_id'))
  AND (CAST(sqlc.narg('subscription_id') AS BIGINT) IS NULL OR i.clinic_subscription_id = sqlc.narg('subscription_id'))
  AND (CAST(sqlc.narg('status') AS TEXT) IS NULL OR CAST(i.status AS TEXT) = sqlc.narg('status'))
  AND (CAST(sqlc.arg('hide_drafts') AS BOOLEAN) = FALSE OR i.status <> 'draft')
  AND (CAST(sqlc.narg('from_time') AS TIMESTAMPTZ) IS NULL OR i.issued_at >= sqlc.narg('from_time'))
  AND (CAST(sqlc.narg('to_time') AS TIMESTAMPTZ) IS NULL OR i.issued_at < sqlc.narg('to_time'))
  AND (CAST(sqlc.narg('overdue_on') AS DATE) IS NULL
       OR (i.status IN ('issued', 'partially_paid') AND i.due_date < sqlc.narg('overdue_on')))
ORDER BY i.id DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountInvoices :one
SELECT COUNT(*) FROM invoices i
WHERE (CAST(sqlc.narg('clinic_id') AS BIGINT) IS NULL OR i.clinic_id = sqlc.narg('clinic_id'))
  AND (CAST(sqlc.narg('subscription_id') AS BIGINT) IS NULL OR i.clinic_subscription_id = sqlc.narg('subscription_id'))
  AND (CAST(sqlc.narg('status') AS TEXT) IS NULL OR CAST(i.status AS TEXT) = sqlc.narg('status'))
  AND (CAST(sqlc.arg('hide_drafts') AS BOOLEAN) = FALSE OR i.status <> 'draft')
  AND (CAST(sqlc.narg('from_time') AS TIMESTAMPTZ) IS NULL OR i.issued_at >= sqlc.narg('from_time'))
  AND (CAST(sqlc.narg('to_time') AS TIMESTAMPTZ) IS NULL OR i.issued_at < sqlc.narg('to_time'))
  AND (CAST(sqlc.narg('overdue_on') AS DATE) IS NULL
       OR (i.status IN ('issued', 'partially_paid') AND i.due_date < sqlc.narg('overdue_on')));

-- name: UpdateDraftInvoice :exec
UPDATE invoices
SET subtotal = sqlc.arg('subtotal'), tax_amount = sqlc.arg('tax_amount'), total_amount = sqlc.arg('total_amount'),
    due_date = sqlc.narg('due_date'), note = sqlc.narg('note'), updated_at = sqlc.arg('now')
WHERE id = sqlc.arg('id') AND status = 'draft';

-- name: DiscountInvoice :exec
-- A coupon used on an invoice that was already issued.
UPDATE invoices
SET subtotal = sqlc.arg('subtotal'), tax_amount = sqlc.arg('tax_amount'), total_amount = sqlc.arg('total_amount'),
    discount_amount = sqlc.arg('discount_amount'), coupon_code = sqlc.arg('coupon_code'),
    coupon_detail = sqlc.arg('coupon_detail'), updated_at = sqlc.arg('now')
WHERE id = sqlc.arg('id');

-- name: UpdateInvoiceState :exec
UPDATE invoices
SET status = sqlc.arg('status'), amount_paid = sqlc.arg('amount_paid'), issued_at = sqlc.narg('issued_at'),
    paid_at = sqlc.narg('paid_at'), updated_at = sqlc.arg('now')
WHERE id = sqlc.arg('id');

-- ---------- payments ----------

-- name: CreatePayment :one
INSERT INTO payments (invoice_id, amount, payment_mode, payment_status, gateway, gateway_ref, gateway_payload, paid_at,
                      status_reason, created_at, updated_at)
VALUES (sqlc.arg('invoice_id'), sqlc.arg('amount'), sqlc.arg('payment_mode'), sqlc.arg('payment_status'), sqlc.arg('gateway'),
        sqlc.narg('gateway_ref'), sqlc.narg('gateway_payload'), sqlc.narg('paid_at'), sqlc.narg('status_reason'),
        sqlc.arg('now'), sqlc.arg('now'))
RETURNING id;

-- name: GetPayment :one
SELECT pay.*, i.invoice_number, i.clinic_id, c.name AS clinic_name
FROM payments pay
JOIN invoices i ON i.id = pay.invoice_id
JOIN clinics c  ON c.id = i.clinic_id
WHERE pay.id = sqlc.arg('id');

-- name: GetPaymentByRef :one
SELECT * FROM payments
WHERE gateway = sqlc.arg('gateway') AND gateway_ref = sqlc.arg('gateway_ref');

-- name: ListPayments :many
SELECT pay.*, i.invoice_number, i.clinic_id, c.name AS clinic_name
FROM payments pay
JOIN invoices i ON i.id = pay.invoice_id
JOIN clinics c  ON c.id = i.clinic_id
WHERE (CAST(sqlc.narg('invoice_id') AS BIGINT) IS NULL OR pay.invoice_id = sqlc.narg('invoice_id'))
  AND (CAST(sqlc.narg('clinic_id') AS BIGINT) IS NULL OR i.clinic_id = sqlc.narg('clinic_id'))
  AND (CAST(sqlc.narg('payment_status') AS TEXT) IS NULL OR CAST(pay.payment_status AS TEXT) = sqlc.narg('payment_status'))
  AND (CAST(sqlc.narg('payment_mode') AS TEXT) IS NULL OR CAST(pay.payment_mode AS TEXT) = sqlc.narg('payment_mode'))
  AND (CAST(sqlc.narg('from_time') AS TIMESTAMPTZ) IS NULL OR COALESCE(pay.paid_at, pay.created_at) >= sqlc.narg('from_time'))
  AND (CAST(sqlc.narg('to_time') AS TIMESTAMPTZ) IS NULL OR COALESCE(pay.paid_at, pay.created_at) < sqlc.narg('to_time'))
ORDER BY COALESCE(pay.paid_at, pay.created_at) DESC, pay.id DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountPayments :one
SELECT COUNT(*)
FROM payments pay
JOIN invoices i ON i.id = pay.invoice_id
JOIN clinics c  ON c.id = i.clinic_id
WHERE (CAST(sqlc.narg('invoice_id') AS BIGINT) IS NULL OR pay.invoice_id = sqlc.narg('invoice_id'))
  AND (CAST(sqlc.narg('clinic_id') AS BIGINT) IS NULL OR i.clinic_id = sqlc.narg('clinic_id'))
  AND (CAST(sqlc.narg('payment_status') AS TEXT) IS NULL OR CAST(pay.payment_status AS TEXT) = sqlc.narg('payment_status'))
  AND (CAST(sqlc.narg('payment_mode') AS TEXT) IS NULL OR CAST(pay.payment_mode AS TEXT) = sqlc.narg('payment_mode'))
  AND (CAST(sqlc.narg('from_time') AS TIMESTAMPTZ) IS NULL OR COALESCE(pay.paid_at, pay.created_at) >= sqlc.narg('from_time'))
  AND (CAST(sqlc.narg('to_time') AS TIMESTAMPTZ) IS NULL OR COALESCE(pay.paid_at, pay.created_at) < sqlc.narg('to_time'));

-- name: ListInvoicePayments :many
SELECT pay.*, i.invoice_number, i.clinic_id, c.name AS clinic_name
FROM payments pay
JOIN invoices i ON i.id = pay.invoice_id
JOIN clinics c  ON c.id = i.clinic_id
WHERE pay.invoice_id = sqlc.arg('invoice_id')
ORDER BY pay.id DESC;

-- name: UpdatePaymentStatus :exec
UPDATE payments
SET payment_status = sqlc.arg('payment_status'), status_reason = sqlc.narg('status_reason'), paid_at = sqlc.narg('paid_at'),
    updated_at = sqlc.arg('now')
WHERE id = sqlc.arg('id');
