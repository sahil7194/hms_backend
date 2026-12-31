// Package billing is B2–B5: subscription plans, coupons, clinic subscriptions, invoices and payments.
// They live together because they change together: assigning a plan raises an invoice, a
// payment settles it.
//
//	/platform/subscription-plans, /platform/coupons, /platform/subscriptions, /platform/invoices, /platform/payments   SSS
//	/subscription-plans, /clinic/subscription(s), /clinic/invoices                                  own clinic; read-only but for using a coupon
//	/webhooks/payments/{gateway}                                                                    signature, no JWT
package billing

import (
	"context"
	"database/sql"
	"time"

	"hms_backend/internal/core/format"
	"hms_backend/internal/database"
	"hms_backend/internal/store/publicdb"
)

const (
	gstPercent      = 18 // plan prices include GST
	invoiceDueDays  = 14
	manualGateway   = "manual" // payments.gateway of payments typed in by SSS staff
	invoiceNumberFm = "INV-%d-%06d"
)

type Service struct {
	db       *database.DB
	q        *publicdb.Queries
	webhooks map[string]string // gateway → signing secret
	now      func() time.Time
}

func NewService(db *database.DB, q *publicdb.Queries, webhookSecrets map[string]string) *Service {
	return &Service{db: db, q: q, webhooks: webhookSecrets, now: func() time.Time { return time.Now().UTC() }}
}

func (s *Service) inTx(ctx context.Context, fn func(q *publicdb.Queries) error) error {
	return s.db.InTx(ctx, func(tx *sql.Tx) error { return fn(s.q.WithTx(tx)) })
}

// dateIn is the calendar date of t in tz, as DATE columns are stored.
func dateIn(t time.Time, tz string) time.Time {
	y, m, d := t.In(format.Location(tz)).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
