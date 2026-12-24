package billing

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"hms_backend/internal/core/format"
	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/null"
	"hms_backend/internal/store/publicdb"
)

type PaymentFilter struct {
	InvoiceID, ClinicID sql.NullInt64
	Status, Mode        sql.NullString
	From, To            sql.NullTime
	Limit, Offset       int32
}

func (s *Service) Payments(ctx context.Context, f PaymentFilter) ([]PaymentResource, int64, error) {
	rows, err := s.q.ListPayments(ctx, publicdb.ListPaymentsParams{
		InvoiceID: f.InvoiceID, ClinicID: f.ClinicID, PaymentStatus: f.Status, PaymentMode: f.Mode,
		FromTime: f.From, ToTime: f.To, Limit: f.Limit, Offset: f.Offset,
	})
	if err != nil {
		return nil, 0, err
	}
	total, err := s.q.CountPayments(ctx, publicdb.CountPaymentsParams{
		InvoiceID: f.InvoiceID, ClinicID: f.ClinicID, PaymentStatus: f.Status, PaymentMode: f.Mode, FromTime: f.From, ToTime: f.To,
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]PaymentResource, len(rows))
	for i, r := range rows {
		out[i] = newPayment(publicdb.GetPaymentRow(r), format.PlatformTZ)
	}
	return out, total, nil
}

func (s *Service) Payment(ctx context.Context, id int64) (PaymentDetail, error) {
	p, err := findPayment(ctx, s.q, id)
	if err != nil {
		return PaymentDetail{}, err
	}
	return newPaymentDetail(p, format.PlatformTZ), nil
}

// RecordPayment stores money SSS received outside a gateway and settles the invoice.
func (s *Service) RecordPayment(ctx context.Context, invoiceID int64, in PaymentInput) (PaymentResource, error) {
	var id int64
	_, err := s.changeInvoice(ctx, invoiceID, func(q *publicdb.Queries, i publicdb.GetInvoiceRow, now time.Time) error {
		if i.Status == publicdb.InvoiceStatusDraft || i.Status == publicdb.InvoiceStatusVoid {
			return httpx.Conflict(httpx.CodeConflict, "cannot record a payment on a "+string(i.Status)+" invoice")
		}
		if owed := balance(i); in.amount > owed {
			return httpx.FieldError("amount", "amount cannot exceed the balance "+owed.String())
		}
		ref := null.String(in.GatewayRef)
		if ref.Valid {
			_, err := q.GetPaymentByRef(ctx, publicdb.GetPaymentByRefParams{Gateway: gatewayName(manualGateway), GatewayRef: ref})
			if err == nil {
				return httpx.FieldError("gateway_ref", "this reference is already recorded")
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}
		var err error
		id, err = q.CreatePayment(ctx, publicdb.CreatePaymentParams{
			InvoiceID: invoiceID, Amount: in.amount.String(), PaymentMode: publicdb.PaymentMode(*in.PaymentMode),
			PaymentStatus: publicdb.PaymentStatusSuccess, Gateway: gatewayName(manualGateway), GatewayRef: ref,
			PaidAt: null.Time(in.paidAt), Now: now,
		})
		if err != nil {
			return err
		}
		return settle(ctx, q, invoiceID, false, now)
	})
	if err != nil {
		return PaymentResource{}, err
	}
	p, err := s.Payment(ctx, id)
	return p.PaymentResource, err
}

// ChangePaymentStatus applies §B5.2: pending → success | failed, success → refunded.
func (s *Service) ChangePaymentStatus(ctx context.Context, id int64, to string, reason *string) (PaymentDetail, error) {
	p, err := findPayment(ctx, s.q, id)
	if err != nil {
		return PaymentDetail{}, err
	}
	_, err = s.changeInvoice(ctx, p.InvoiceID, func(q *publicdb.Queries, _ publicdb.GetInvoiceRow, now time.Time) error {
		if p, err = findPayment(ctx, q, id); err != nil { // again, under the lock
			return err
		}
		target := publicdb.PaymentStatus(to)
		if !canChange(p.PaymentStatus, target) {
			return httpx.FieldError("payment_status", "a "+string(p.PaymentStatus)+" payment cannot become "+to)
		}
		return moveTo(ctx, q, p.ID, p.InvoiceID, target, p.PaidAt, null.String(reason), now)
	})
	if err != nil {
		return PaymentDetail{}, err
	}
	return s.Payment(ctx, id)
}

// VerifyWebhook checks the hex HMAC-SHA256 of the raw body with the gateway's secret.
func (s *Service) VerifyWebhook(gateway, signature string, body []byte) error {
	secret, ok := s.webhooks[gateway]
	if !ok || secret == "" {
		return httpx.NotFound("unknown payment gateway")
	}
	got, err := hex.DecodeString(signature)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	if err != nil || !hmac.Equal(got, mac.Sum(nil)) {
		return httpx.NewError(http.StatusUnauthorized, httpx.CodeUnauthenticated, "invalid webhook signature")
	}
	return nil
}

// HandleWebhook records a gateway payment. The same gateway_ref again returns the existing
// payment; it only changes when the event moves it on (pending → success, success → refunded).
// The money has already moved, so unlike RecordPayment nothing about the invoice refuses it.
func (s *Service) HandleWebhook(ctx context.Context, gateway string, ev WebhookEvent, raw []byte) (PaymentResource, error) {
	invoiceID, err := s.q.GetInvoiceIDByNumber(ctx, *ev.InvoiceNumber)
	if errors.Is(err, sql.ErrNoRows) {
		return PaymentResource{}, httpx.FieldError("invoice_number", "invoice does not exist")
	}
	if err != nil {
		return PaymentResource{}, err
	}
	var id int64
	target := publicdb.PaymentStatus(*ev.PaymentStatus)
	_, err = s.changeInvoice(ctx, invoiceID, func(q *publicdb.Queries, i publicdb.GetInvoiceRow, now time.Time) error {
		ref := null.String(ev.GatewayRef)
		old, err := q.GetPaymentByRef(ctx, publicdb.GetPaymentByRefParams{Gateway: gatewayName(gateway), GatewayRef: ref})
		if err == nil {
			if old.InvoiceID != invoiceID {
				return httpx.FieldError("gateway_ref", "this reference belongs to another invoice")
			}
			id = old.ID
			if !canChange(old.PaymentStatus, target) {
				return nil
			}
			return moveTo(ctx, q, id, invoiceID, target, old.PaidAt, null.String(ev.Reason), now)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		var paidAt sql.NullTime
		if target == publicdb.PaymentStatusSuccess {
			paidAt = null.Time(now)
			if i.Status == publicdb.InvoiceStatusVoid || i.Status == publicdb.InvoiceStatusDraft || ev.amount > balance(i) {
				slog.WarnContext(ctx, "gateway payment does not fit the invoice", "invoice", i.InvoiceNumber,
					"status", i.Status, "gateway", gateway, "ref", ref.String)
			}
		}
		id, err = q.CreatePayment(ctx, publicdb.CreatePaymentParams{
			InvoiceID: invoiceID, Amount: ev.amount.String(), PaymentMode: publicdb.PaymentMode(*ev.PaymentMode), PaymentStatus: target,
			Gateway: gatewayName(gateway), GatewayRef: ref, GatewayPayload: sql.NullString{String: string(raw), Valid: true},
			PaidAt: paidAt, StatusReason: null.String(ev.Reason), Now: now,
		})
		if err != nil {
			return err
		}
		return settle(ctx, q, invoiceID, false, now)
	})
	if err != nil {
		return PaymentResource{}, err
	}
	p, err := s.Payment(ctx, id)
	return p.PaymentResource, err
}

// ---------- helpers ----------

func canChange(from, to publicdb.PaymentStatus) bool {
	switch from {
	case publicdb.PaymentStatusPending:
		return to == publicdb.PaymentStatusSuccess || to == publicdb.PaymentStatusFailed
	case publicdb.PaymentStatusSuccess:
		return to == publicdb.PaymentStatusRefunded
	}
	return false
}

func moveTo(ctx context.Context, q *publicdb.Queries, id, invoiceID int64, to publicdb.PaymentStatus,
	paidAt sql.NullTime, reason sql.NullString, now time.Time,
) error {
	if to == publicdb.PaymentStatusSuccess && !paidAt.Valid {
		paidAt = null.Time(now)
	}
	err := q.UpdatePaymentStatus(ctx, publicdb.UpdatePaymentStatusParams{ID: id, PaymentStatus: to, StatusReason: reason, PaidAt: paidAt, Now: now})
	if err != nil {
		return err
	}
	return settle(ctx, q, invoiceID, false, now)
}

func findPayment(ctx context.Context, q *publicdb.Queries, id int64) (publicdb.GetPaymentRow, error) {
	p, err := q.GetPayment(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return p, httpx.NotFound("payment not found")
	}
	return p, err
}

func gatewayName(g string) sql.NullString { return sql.NullString{String: g, Valid: true} }
