package seed

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"hms_backend/internal/core/format"
	"hms_backend/internal/core/money"
	"hms_backend/internal/database"
	"hms_backend/internal/modules/billing"
	"hms_backend/internal/store/publicdb"
)

// Billing history of the demo clinics, modelled on the frontend mock (billing-store.ts): every
// subscription, invoice and payment status is there for the platform accounts to look at.
// Days are relative to today, so "active" and "overdue" stay true.

type demoSub struct {
	key, clinic, plan string
	from, till        int
	status            publicdb.SubscriptionStatus
	autoRenew         bool
	cancelled         int // day it was cancelled, 0 = not
}

type demoInvoice struct {
	key, sub, total string
	status          publicdb.InvoiceStatus // draft, void, or issued: paid / partially_paid follow from the payments
	issued, due     int
	note            string
}

type demoPayment struct {
	invoice, amount, mode string
	status                publicdb.PaymentStatus
	gateway, ref          string
	day                   int
	clock                 time.Duration
	reason                string
}

var demoSubs = []demoSub{
	{"shanti-old", "shanti", "legacy_basic", -500, -136, publicdb.SubscriptionStatusCancelled, false, -370},
	{"shanti", "shanti", "starter", -369, -4, publicdb.SubscriptionStatusExpired, false, 0},
	{"sunrise-trial", "sunrise", "trial", -36, -6, publicdb.SubscriptionStatusExpired, false, 0},
	{"sunrise", "sunrise", "pro", -5, 359, publicdb.SubscriptionStatusActive, true, 0},
}

var demoInvoices = []demoInvoice{
	{"shanti-old", "shanti-old", "3499.00", publicdb.InvoiceStatusIssued, -500, -486, ""},
	{"shanti", "shanti", "4999.00", publicdb.InvoiceStatusIssued, -369, -355, ""},
	{"sunrise-trial", "sunrise-trial", "0.00", publicdb.InvoiceStatusIssued, -36, -22, ""},
	{"shanti-renewal", "shanti", "4999.00", publicdb.InvoiceStatusIssued, -18, -4, "Renewal, Starter plan"},
	{"sunrise-void", "sunrise", "11999.00", publicdb.InvoiceStatusVoid, -5, 9, "Replaced by a corrected invoice (wrong GSTIN)"},
	{"sunrise", "sunrise", "11999.00", publicdb.InvoiceStatusIssued, -5, 9, ""},
	{"sunrise-draft", "sunrise", "2360.00", publicdb.InvoiceStatusDraft, -1, 14, "SMS reminders add-on"},
}

func clock(h, m int) time.Duration { return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute }

var demoPayments = []demoPayment{
	{"shanti-old", "3499.00", "upi", publicdb.PaymentStatusSuccess, "manual", "UTR778812", -499, clock(11, 0), ""},
	{"shanti", "4999.00", "card", publicdb.PaymentStatusSuccess, "razorpay", "pay_Nq55rd", -368, clock(16, 40), ""},
	{"shanti", "4999.00", "card", publicdb.PaymentStatusRefunded, "razorpay", "pay_Nq55re", -368, clock(16, 41), "duplicate payment"},
	{"sunrise", "5000.00", "upi", publicdb.PaymentStatusSuccess, "manual", "UTR123456789", -3, clock(12, 30), ""},
	{"sunrise", "6999.00", "card", publicdb.PaymentStatusFailed, "razorpay", "pay_Nx81kq", -1, clock(18, 2), "card declined"},
	{"sunrise", "3000.00", "cheque", publicdb.PaymentStatusPending, "manual", "CHQ 004512", -1, clock(10, 20), ""},
}

// demoBilling replaces the single subscription and invoice that onboarding gave each demo clinic
// with the history above. If anybody has worked with those rows it changes nothing.
func demoBilling(ctx context.Context, db *database.DB, now time.Time, log func(string, ...any)) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after commit
	q := publicdb.New(tx)

	clinics := map[string]publicdb.Clinic{}
	for _, s := range demoSubs {
		if _, ok := clinics[s.clinic]; ok {
			continue
		}
		c, err := q.GetClinicBySlug(ctx, s.clinic)
		if errors.Is(err, sql.ErrNoRows) {
			log("billing history: skipped, clinic %q was deleted", s.clinic)
			return nil
		}
		if err != nil {
			return err
		}
		fresh, err := freshlyOnboarded(ctx, tx, c.ID)
		if err != nil {
			return err
		}
		if !fresh {
			log("billing history: already there or in use, left as it is")
			return nil
		}
		clinics[s.clinic] = c
	}
	for _, c := range clinics {
		for _, stmt := range []string{
			"UPDATE clinics SET current_subscription_id = NULL WHERE id = $1",
			"DELETE FROM invoices WHERE clinic_id = $1",
			"DELETE FROM clinic_subscriptions WHERE clinic_id = $1",
		} {
			if _, err := tx.ExecContext(ctx, stmt, c.ID); err != nil {
				return err
			}
		}
	}

	today := format.Today(format.PlatformTZ)
	day := func(n int) time.Time { return today.AddDate(0, 0, n) }
	at := func(n int, t time.Duration) time.Time {
		return format.StartOfDay(day(n), format.PlatformTZ).Add(t).UTC()
	}
	morning := clock(10, 0)

	subs, started := map[string]publicdb.ClinicSubscription{}, map[string]bool{}
	for _, s := range demoSubs {
		plan, err := q.GetPlanByCode(ctx, s.plan)
		if err != nil {
			return fmt.Errorf("plan %s: %w", s.plan, err)
		}
		c, start := clinics[s.clinic], at(s.from, morning)
		sub, err := q.CreateSubscription(ctx, publicdb.CreateSubscriptionParams{
			ClinicID: c.ID, SubscriptionPlanID: plan.ID, Status: s.status, Price: plan.Price, MaxDoctors: plan.MaxDoctors,
			MaxUsers: plan.MaxUsers, ValidFrom: day(s.from), ValidTill: day(s.till), AutoRenew: s.autoRenew, Now: start,
		})
		if err != nil {
			return err
		}
		subs[s.key] = sub
		if s.cancelled != 0 {
			when := at(s.cancelled, clock(15, 0))
			err := q.CancelSubscription(ctx, publicdb.CancelSubscriptionParams{ID: sub.ID, CancelledAt: sql.NullTime{Time: when, Valid: true}, Now: when})
			if err != nil {
				return err
			}
		}
		// Subscriptions are listed oldest first: the last one is current, the first one dates the clinic.
		err = q.SetClinicCurrentSubscription(ctx, publicdb.SetClinicCurrentSubscriptionParams{
			ID: c.ID, SubscriptionID: sql.NullInt64{Int64: sub.ID, Valid: true}, Now: now,
		})
		if err != nil {
			return err
		}
		if !started[s.clinic] {
			started[s.clinic] = true
			if _, err := tx.ExecContext(ctx, "UPDATE clinics SET created_at = $1 WHERE id = $2", start, c.ID); err != nil {
				return err
			}
		}
	}

	invoices, issuedAt := map[string]int64{}, map[string]time.Time{}
	for _, i := range demoInvoices {
		sub, total, when := subs[i.sub], money.FromDB(i.total), at(i.issued, morning)
		subtotal, tax := money.SplitGST(total, 18)
		p := publicdb.CreateInvoiceParams{
			ClinicID: sub.ClinicID, ClinicSubscriptionID: sub.ID, Subtotal: subtotal.String(), TaxAmount: tax.String(),
			TotalAmount: total.String(), Status: i.status, DueDate: sql.NullTime{Time: day(i.due), Valid: true}, Note: ns(i.note), Now: when,
		}
		for _, c := range clinics {
			if c.ID == sub.ClinicID {
				p.BillingName, p.BillingGstin = c.Name, c.Gstin
			}
		}
		if i.status != publicdb.InvoiceStatusDraft {
			p.IssuedAt = sql.NullTime{Time: when, Valid: true}
		}
		id, err := billing.InsertInvoice(ctx, q, p)
		if err != nil {
			return fmt.Errorf("invoice %s: %w", i.key, err)
		}
		invoices[i.key], issuedAt[i.key] = id, when
	}

	for _, d := range demoPayments {
		when := at(d.day, d.clock)
		p := publicdb.CreatePaymentParams{
			InvoiceID: invoices[d.invoice], Amount: d.amount, PaymentMode: publicdb.PaymentMode(d.mode), PaymentStatus: d.status,
			Gateway: ns(d.gateway), GatewayRef: ns(d.ref), StatusReason: ns(d.reason), Now: when,
		}
		if d.status == publicdb.PaymentStatusSuccess || d.status == publicdb.PaymentStatusRefunded {
			p.PaidAt = sql.NullTime{Time: when, Valid: true}
		}
		if d.gateway != "manual" {
			raw, err := json.Marshal(map[string]any{"id": d.ref, "amount": int64(money.FromDB(d.amount)), "currency": "INR", "method": d.mode, "status": d.status})
			if err != nil {
				return err
			}
			p.GatewayPayload = ns(string(raw))
		}
		if _, err := q.CreatePayment(ctx, p); err != nil {
			return fmt.Errorf("payment %s: %w", d.ref, err)
		}
	}
	for key, id := range invoices {
		if err := billing.Settle(ctx, q, id, false, issuedAt[key]); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	log("billing history: %d subscriptions, %d invoices, %d payments", len(demoSubs), len(demoInvoices), len(demoPayments))
	return nil
}

// freshlyOnboarded: at most the one subscription and invoice from onboarding, never edited.
func freshlyOnboarded(ctx context.Context, tx *sql.Tx, clinicID int64) (bool, error) {
	var used int
	err := tx.QueryRowContext(ctx, `
SELECT CASE WHEN (SELECT COUNT(*) FROM clinic_subscriptions WHERE clinic_id = $1) > 1
              OR (SELECT COUNT(*) FROM invoices WHERE clinic_id = $1) > 1
              OR EXISTS (SELECT 1 FROM payments p JOIN invoices i ON i.id = p.invoice_id WHERE i.clinic_id = $1)
              OR EXISTS (SELECT 1 FROM clinic_subscriptions WHERE clinic_id = $1 AND updated_at <> created_at)
              OR EXISTS (SELECT 1 FROM invoices WHERE clinic_id = $1 AND updated_at <> created_at)
            THEN 1 ELSE 0 END`, clinicID).Scan(&used)
	return used == 0, err
}
