package billing

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"hms_backend/internal/core/format"
	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/money"
	"hms_backend/internal/core/null"
	"hms_backend/internal/core/pdf"
	"hms_backend/internal/store/publicdb"
)

type InvoiceFilter struct {
	ClinicID, SubscriptionID sql.NullInt64
	Status                   sql.NullString
	From, To                 sql.NullTime
	Overdue                  bool
	HideDrafts               bool // clinics never see drafts
	Limit, Offset            int32
}

func (s *Service) Invoices(ctx context.Context, f InvoiceFilter, tz string) ([]InvoiceResource, int64, error) {
	var overdue sql.NullTime
	if f.Overdue {
		overdue = null.Time(dateIn(s.now(), format.PlatformTZ))
	}
	rows, err := s.q.ListInvoices(ctx, publicdb.ListInvoicesParams{
		ClinicID: f.ClinicID, SubscriptionID: f.SubscriptionID, Status: f.Status, HideDrafts: f.HideDrafts,
		FromTime: f.From, ToTime: f.To, OverdueOn: overdue, Limit: f.Limit, Offset: f.Offset,
	})
	if err != nil {
		return nil, 0, err
	}
	total, err := s.q.CountInvoices(ctx, publicdb.CountInvoicesParams{
		ClinicID: f.ClinicID, SubscriptionID: f.SubscriptionID, Status: f.Status, HideDrafts: f.HideDrafts,
		FromTime: f.From, ToTime: f.To, OverdueOn: overdue,
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]InvoiceResource, len(rows))
	for i, r := range rows {
		pays, err := s.q.ListInvoicePayments(ctx, r.ID)
		if err != nil {
			return nil, 0, err
		}
		out[i] = newInvoice(publicdb.GetInvoiceRow(r), pays, tz)
	}
	return out, total, nil
}

// Invoice returns one invoice. With clinicID set it must be that clinic's and not a draft.
func (s *Service) Invoice(ctx context.Context, id int64, clinicID *int64, tz string) (InvoiceResource, error) {
	i, err := findInvoice(ctx, s.q, id)
	if err != nil {
		return InvoiceResource{}, err
	}
	if clinicID != nil && (i.ClinicID != *clinicID || i.Status == publicdb.InvoiceStatusDraft) {
		return InvoiceResource{}, httpx.NotFound("invoice not found")
	}
	pays, err := s.q.ListInvoicePayments(ctx, id)
	return newInvoice(i, pays, tz), err
}

// CreateInvoice makes a manual or corrected invoice; clinic and billing details come from
// the subscription's clinic.
func (s *Service) CreateInvoice(ctx context.Context, in InvoiceInput) (InvoiceResource, error) {
	if in.SubscriptionID == nil {
		return InvoiceResource{}, httpx.FieldError("clinic_subscription_id", "clinic_subscription_id is required")
	}
	var id int64
	err := s.inTx(ctx, func(q *publicdb.Queries) error {
		sub, err := q.GetSubscription(ctx, *in.SubscriptionID)
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.FieldError("clinic_subscription_id", "selected subscription does not exist")
		}
		if err != nil {
			return err
		}
		c, err := findClinic(ctx, q, sub.ClinicID)
		if err != nil {
			return err
		}
		now := s.now()
		id, err = InsertInvoice(ctx, q, publicdb.CreateInvoiceParams{
			ClinicID: c.ID, ClinicSubscriptionID: sub.ID, BillingName: c.Name, BillingGstin: c.Gstin,
			Subtotal: in.subtotal.String(), TaxAmount: in.tax.String(), TotalAmount: (in.subtotal + in.tax).String(),
			Status: publicdb.InvoiceStatusDraft, DueDate: null.Time(in.due), Note: null.String(in.Note), Now: now,
		})
		if err != nil || *in.Status == "draft" {
			return err
		}
		return issue(ctx, q, id, now)
	})
	if err != nil {
		return InvoiceResource{}, err
	}
	return s.Invoice(ctx, id, nil, format.PlatformTZ)
}

func (s *Service) UpdateInvoice(ctx context.Context, id int64, in InvoiceInput) (InvoiceResource, error) {
	return s.changeInvoice(ctx, id, func(q *publicdb.Queries, i publicdb.GetInvoiceRow, now time.Time) error {
		if i.Status != publicdb.InvoiceStatusDraft {
			return httpx.Conflict(httpx.CodeConflict, "only draft invoices can be edited")
		}
		return q.UpdateDraftInvoice(ctx, publicdb.UpdateDraftInvoiceParams{
			ID: id, Subtotal: in.subtotal.String(), TaxAmount: in.tax.String(), TotalAmount: (in.subtotal + in.tax).String(),
			DueDate: null.Time(in.due), Note: null.String(in.Note), Now: now,
		})
	})
}

func (s *Service) IssueInvoice(ctx context.Context, id int64) (InvoiceResource, error) {
	return s.changeInvoice(ctx, id, func(q *publicdb.Queries, i publicdb.GetInvoiceRow, now time.Time) error {
		if i.Status != publicdb.InvoiceStatusDraft {
			return httpx.Conflict(httpx.CodeConflict, "only draft invoices can be issued")
		}
		return issue(ctx, q, id, now)
	})
}

// VoidInvoice cancels an unpaid invoice. A coupon on it can be used again.
func (s *Service) VoidInvoice(ctx context.Context, id int64) (InvoiceResource, error) {
	return s.changeInvoice(ctx, id, func(q *publicdb.Queries, i publicdb.GetInvoiceRow, now time.Time) error {
		if i.Status == publicdb.InvoiceStatusVoid {
			return httpx.Conflict(httpx.CodeConflict, "invoice is already void")
		}
		pays, err := q.ListInvoicePayments(ctx, id)
		if err != nil {
			return err
		}
		for _, p := range pays {
			if p.PaymentStatus == publicdb.PaymentStatusSuccess {
				return httpx.Conflict(httpx.CodeConflict, "invoice has a successful payment; refund it first")
			}
		}
		if err := q.ReleaseCouponRedemption(ctx, publicdb.ReleaseCouponRedemptionParams{InvoiceID: id, ReleasedAt: null.Time(now)}); err != nil {
			return err
		}
		return q.UpdateInvoiceState(ctx, publicdb.UpdateInvoiceStateParams{
			ID: id, Status: publicdb.InvoiceStatusVoid, AmountPaid: i.AmountPaid, IssuedAt: i.IssuedAt, Now: now,
		})
	})
}

// ---------- helpers ----------

// raiseInvoice bills a new subscription. Plan prices include GST, so a coupon comes off first and
// GST is worked out on the rest. An invoice for nothing is settled right away.
func raiseInvoice(ctx context.Context, q *publicdb.Queries, c Clinic, sub publicdb.ClinicSubscription, d discount, now time.Time) error {
	total := money.FromDB(sub.Price) - d.amount
	subtotal, tax := money.SplitGST(total, gstPercent)
	id, err := InsertInvoice(ctx, q, publicdb.CreateInvoiceParams{
		ClinicID: c.ID, ClinicSubscriptionID: sub.ID, BillingName: c.Name, BillingGstin: c.Gstin,
		Subtotal: subtotal.String(), TaxAmount: tax.String(), TotalAmount: total.String(),
		DiscountAmount: d.amount.String(), CouponCode: null.String(&d.code), CouponDetail: null.String(&d.detail),
		Status:  publicdb.InvoiceStatusDraft,
		DueDate: null.Time(dateIn(now, format.PlatformTZ).AddDate(0, 0, invoiceDueDays)), Now: now,
	})
	if err != nil {
		return err
	}
	if d.couponID != 0 {
		err := q.CreateCouponRedemption(ctx, publicdb.CreateCouponRedemptionParams{CouponID: d.couponID, ClinicID: c.ID, InvoiceID: id, Now: now})
		if err != nil {
			return err
		}
	}
	return issue(ctx, q, id, now)
}

// InsertInvoice numbers the invoice after its id: INV-2026-000041. No DiscountAmount is 0.
func InsertInvoice(ctx context.Context, q *publicdb.Queries, p publicdb.CreateInvoiceParams) (int64, error) {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return 0, err
	}
	if p.DiscountAmount == "" {
		p.DiscountAmount = "0"
	}
	p.InvoiceNumber = "TMP-" + hex.EncodeToString(b) // unique until the next statement
	id, err := q.CreateInvoice(ctx, p)
	if err != nil {
		return 0, err
	}
	number := fmt.Sprintf(invoiceNumberFm, p.Now.In(format.Location(format.PlatformTZ)).Year(), id)
	return id, q.SetInvoiceNumber(ctx, publicdb.SetInvoiceNumberParams{ID: id, InvoiceNumber: number})
}

func issue(ctx context.Context, q *publicdb.Queries, id int64, now time.Time) error {
	return Settle(ctx, q, id, true, now)
}

// Settle recomputes amount_paid, status and paid_at from the payments. Drafts (unless being
// issued) and void invoices keep their status.
func Settle(ctx context.Context, q *publicdb.Queries, id int64, issuing bool, now time.Time) error {
	i, err := q.GetInvoice(ctx, id)
	if err != nil {
		return err
	}
	pays, err := q.ListInvoicePayments(ctx, id)
	if err != nil {
		return err
	}
	var paid money.Amount
	var lastPaid sql.NullTime
	for _, p := range pays {
		if p.PaymentStatus != publicdb.PaymentStatusSuccess {
			continue
		}
		paid += money.FromDB(p.Amount)
		if p.PaidAt.Valid && (!lastPaid.Valid || p.PaidAt.Time.After(lastPaid.Time)) {
			lastPaid = p.PaidAt
		}
	}
	out := publicdb.UpdateInvoiceStateParams{ID: id, Status: i.Status, AmountPaid: paid.String(), IssuedAt: i.IssuedAt, Now: now}
	if issuing {
		out.IssuedAt = null.Time(now)
	}
	open := i.Status != publicdb.InvoiceStatusVoid && (i.Status != publicdb.InvoiceStatusDraft || issuing)
	if open {
		switch {
		case paid >= money.FromDB(i.TotalAmount):
			out.Status, out.PaidAt = publicdb.InvoiceStatusPaid, lastPaid
			if !lastPaid.Valid {
				out.PaidAt = null.Time(now)
			}
		case paid > 0:
			out.Status = publicdb.InvoiceStatusPartiallyPaid
		default:
			out.Status = publicdb.InvoiceStatusIssued
		}
	}
	return q.UpdateInvoiceState(ctx, out)
}

// changeInvoice runs fn on the invoice while holding its row lock.
func (s *Service) changeInvoice(ctx context.Context, id int64,
	fn func(q *publicdb.Queries, i publicdb.GetInvoiceRow, now time.Time) error,
) (InvoiceResource, error) {
	err := s.inTx(ctx, func(q *publicdb.Queries) error {
		if _, err := q.LockInvoice(ctx, id); err != nil {
			return err
		}
		i, err := findInvoice(ctx, q, id)
		if err != nil {
			return err
		}
		return fn(q, i, s.now())
	})
	if err != nil {
		return InvoiceResource{}, err
	}
	return s.Invoice(ctx, id, nil, format.PlatformTZ)
}

func findInvoice(ctx context.Context, q *publicdb.Queries, id int64) (publicdb.GetInvoiceRow, error) {
	i, err := q.GetInvoice(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return i, httpx.NotFound("invoice not found")
	}
	return i, err
}

// invoicePDF draws a one-page invoice.
func invoicePDF(i InvoiceResource) []byte {
	const left, right = 50.0, 545.0
	or := func(s *string) string {
		if s == nil {
			return "-"
		}
		return *s
	}
	day := func(ts *string) string { // "2026-12-01T10:00:00" → "01-12-2026"
		if ts == nil || len(*ts) < 10 {
			return "-"
		}
		return (*ts)[8:10] + "-" + (*ts)[5:7] + "-" + (*ts)[:4]
	}
	p := &pdf.Page{}
	p.Text(left, 70, 22, true, "INVOICE")
	p.TextRight(right, 70, 12, true, i.InvoiceNumber)
	p.Text(left, 100, 10, false, "Status: "+i.Status)
	p.Text(left, 116, 10, false, "Issued: "+day(i.IssuedAt))
	p.Text(left, 132, 10, false, "Due: "+or(i.DueDate))

	p.Text(left, 165, 10, true, "Billed to")
	p.Text(left, 181, 10, false, i.BillingName)
	p.Text(left, 197, 10, false, "GSTIN: "+or(i.BillingGstin))

	p.Text(left, 240, 10, true, "Description")
	amountLabel, subtotalLabel := "Amount ("+i.Currency+")", "Subtotal"
	if i.CouponCode != nil {
		amountLabel, subtotalLabel = "Amount incl. GST ("+i.Currency+")", "Subtotal before GST"
	}
	p.TextRight(right, 240, 10, true, amountLabel)
	p.Line(left, right, 248)
	y := 266.0
	for _, l := range i.LineItems {
		p.Text(left, y, 10, false, l.Description)
		p.TextRight(right, y, 10, false, l.Amount.String())
		if l.Detail != nil {
			y += 14
			p.Text(left, y, 9, false, strings.ReplaceAll(*l.Detail, "₹", "Rs ")) // the PDF fonts have no ₹
		}
		y += 20
	}
	p.Line(left, right, y-6)
	row := func(label string, a money.Amount, bold bool) {
		y += 14
		p.Text(360, y, 10, bold, label)
		p.TextRight(right, y, 10, bold, a.String())
		y += 4
	}
	row(subtotalLabel, i.Subtotal, false)
	row("GST", i.TaxAmount, false)
	row("Total", i.TotalAmount, true)
	row("Paid", i.AmountPaid, false)
	row("Balance due", i.Balance, true)
	if i.Note != nil {
		// 255 characters at most: wrapped by length onto up to 3 lines.
		note := []rune("Note: " + *i.Note)
		y += 30
		for len(note) > 0 {
			n := min(len(note), 95)
			p.Text(left, y, 9, false, string(note[:n]))
			note = note[n:]
			y += 13
		}
	}
	return p.Bytes()
}
