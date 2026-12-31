package billing

import (
	"encoding/json"
	"fmt"

	"hms_backend/internal/core/format"
	"hms_backend/internal/core/money"
	"hms_backend/internal/store/publicdb"
)

// PlanResource is the §B2.1 plan object. ClinicsCount is left out on clinic-facing lists.
type PlanResource struct {
	ID             int64           `json:"id"`
	Code           string          `json:"code"`
	Name           string          `json:"name"`
	Description    *string         `json:"description"`
	Price          money.Amount    `json:"price"`
	ValidityMonths int16           `json:"validity_months"`
	MaxDoctors     *int32          `json:"max_doctors"`
	MaxUsers       *int32          `json:"max_users"`
	Features       json.RawMessage `json:"features"`
	IsActive       bool            `json:"is_active"`
	ClinicsCount   *int64          `json:"clinics_count,omitempty"`
	CreatedAt      string          `json:"created_at"`
	UpdatedAt      string          `json:"updated_at"`
}

func newPlan(p publicdb.SubscriptionPlan, clinics *int64) PlanResource {
	return PlanResource{
		ID: p.ID, Code: p.Code, Name: p.Name, Description: format.NullString(p.Description), Price: money.FromDB(p.Price),
		ValidityMonths: p.ValidityMonths, MaxDoctors: format.NullInt32(p.MaxDoctors), MaxUsers: format.NullInt32(p.MaxUsers),
		Features: json.RawMessage(p.Features), IsActive: p.IsActive, ClinicsCount: clinics,
		CreatedAt: format.Timestamp(p.CreatedAt, format.PlatformTZ), UpdatedAt: format.Timestamp(p.UpdatedAt, format.PlatformTZ),
	}
}

// CouponResource is the §B2a.1 object. No plans = every plan.
type CouponResource struct {
	ID               int64         `json:"id"`
	Code             string        `json:"code"`
	Description      *string       `json:"description"`
	DiscountType     string        `json:"discount_type"`
	DiscountValue    money.Amount  `json:"discount_value"`
	MaxDiscount      *money.Amount `json:"max_discount"`
	ValidFrom        string        `json:"valid_from"`
	ValidTill        *string       `json:"valid_till"`
	MaxUses          *int32        `json:"max_uses"`
	MaxUsesPerClinic *int32        `json:"max_uses_per_clinic"`
	UsedCount        int64         `json:"used_count"`
	Plans            []PlanRef     `json:"plans"`
	IsActive         bool          `json:"is_active"`
	Status           string        `json:"status"`
	CreatedAt        string        `json:"created_at"`
	UpdatedAt        string        `json:"updated_at"`
}

func newCoupon(c publicdb.ListCouponsRow, plans []publicdb.ListCouponPlansRow) CouponResource {
	refs := make([]PlanRef, len(plans))
	for i, p := range plans {
		refs[i] = PlanRef(p)
	}
	res := CouponResource{
		ID: c.ID, Code: c.Code, Description: format.NullString(c.Description), DiscountType: string(c.DiscountType),
		DiscountValue: money.FromDB(c.DiscountValue), ValidFrom: format.Date(c.ValidFrom), ValidTill: format.NullDate(c.ValidTill),
		MaxUses: format.NullInt32(c.MaxUses), MaxUsesPerClinic: format.NullInt32(c.MaxUsesPerClinic), UsedCount: c.Used,
		Plans: refs, IsActive: c.IsActive, Status: c.Status,
		CreatedAt: format.Timestamp(c.CreatedAt, format.PlatformTZ), UpdatedAt: format.Timestamp(c.UpdatedAt, format.PlatformTZ),
	}
	if c.MaxDiscount.Valid {
		top := money.FromDB(c.MaxDiscount.String)
		res.MaxDiscount = &top
	}
	return res
}

// CouponPreview is the invoice a plan would get with the coupon. Amounts as on the invoice.
type CouponPreview struct {
	Code           string       `json:"code"`
	Detail         string       `json:"detail"`
	PlanPrice      money.Amount `json:"plan_price"`
	DiscountAmount money.Amount `json:"discount_amount"`
	Subtotal       money.Amount `json:"subtotal"`
	TaxAmount      money.Amount `json:"tax_amount"`
	TotalAmount    money.Amount `json:"total_amount"`
}

// InvoiceCouponPreview is an issued invoice as it would be with a coupon.
type InvoiceCouponPreview struct {
	Code           string       `json:"code"`
	Detail         string       `json:"detail"`
	DiscountAmount money.Amount `json:"discount_amount"`
	Subtotal       money.Amount `json:"subtotal"`
	TaxAmount      money.Amount `json:"tax_amount"`
	TotalAmount    money.Amount `json:"total_amount"`
	ToPay          money.Amount `json:"to_pay"` // less payments made or being confirmed

	couponID int64
}

type PlanRef struct {
	ID   int64  `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

// SubscriptionResource is the §B3.1 object.
type SubscriptionResource struct {
	ID          int64         `json:"id"`
	Clinic      format.IDName `json:"clinic"`
	Plan        PlanRef       `json:"plan"`
	Status      string        `json:"status"`
	Price       money.Amount  `json:"price"`
	MaxDoctors  *int32        `json:"max_doctors"`
	MaxUsers    *int32        `json:"max_users"`
	ValidFrom   string        `json:"valid_from"`
	ValidTill   string        `json:"valid_till"`
	AutoRenew   bool          `json:"auto_renew"`
	CancelledAt *string       `json:"cancelled_at"`
	IsCurrent   bool          `json:"is_current"`
	CreatedAt   string        `json:"created_at"`
	UpdatedAt   string        `json:"updated_at"`
}

// SubscriptionDetail adds the invoices (GET /platform/subscriptions/{id}).
type SubscriptionDetail struct {
	SubscriptionResource
	Invoices []InvoiceResource `json:"invoices"`
}

type Usage struct {
	Doctors int64 `json:"doctors"`
	Users   int64 `json:"users"`
}

// CurrentSubscription is GET /clinic/subscription: the plan and how much of it is used.
type CurrentSubscription struct {
	SubscriptionResource
	Usage Usage `json:"usage"`
}

func newSubscription(s publicdb.GetSubscriptionRow, tz string) SubscriptionResource {
	return SubscriptionResource{
		ID: s.ID, Clinic: format.IDName{ID: s.ClinicID, Name: s.ClinicName},
		Plan:   PlanRef{ID: s.SubscriptionPlanID, Code: s.PlanCode, Name: s.PlanName},
		Status: string(s.Status), Price: money.FromDB(s.Price),
		MaxDoctors: format.NullInt32(s.MaxDoctors), MaxUsers: format.NullInt32(s.MaxUsers),
		ValidFrom: format.Date(s.ValidFrom), ValidTill: format.Date(s.ValidTill), AutoRenew: s.AutoRenew,
		CancelledAt: format.NullTimestamp(s.CancelledAt, tz),
		IsCurrent:   s.CurrentSubscriptionID.Valid && s.CurrentSubscriptionID.Int64 == s.ID,
		CreatedAt:   format.Timestamp(s.CreatedAt, tz), UpdatedAt: format.Timestamp(s.UpdatedAt, tz),
	}
}

// InvoiceResource is the §B4.1 object.
type InvoiceResource struct {
	ID             int64             `json:"id"`
	InvoiceNumber  string            `json:"invoice_number"`
	Clinic         format.IDName     `json:"clinic"`
	SubscriptionID int64             `json:"clinic_subscription_id"`
	BillingName    string            `json:"billing_name"`
	BillingGstin   *string           `json:"billing_gstin"`
	Subtotal       money.Amount      `json:"subtotal"`
	TaxAmount      money.Amount      `json:"tax_amount"`
	TotalAmount    money.Amount      `json:"total_amount"`
	DiscountAmount money.Amount      `json:"discount_amount"` // GST included; already off total_amount
	CouponCode     *string           `json:"coupon_code"`
	AmountPaid     money.Amount      `json:"amount_paid"`
	Balance        money.Amount      `json:"balance"`
	Currency       string            `json:"currency"`
	Status         string            `json:"status"`
	IssuedAt       *string           `json:"issued_at"`
	DueDate        *string           `json:"due_date"`
	PaidAt         *string           `json:"paid_at"`
	Note           *string           `json:"note"`
	LineItems      []LineItem        `json:"line_items"`
	Payments       []PaymentResource `json:"payments"`
	CreatedAt      string            `json:"created_at"`
	UpdatedAt      string            `json:"updated_at"`
}

// LineItem amounts are before GST and add up to subtotal; on an invoice with a coupon they
// include GST and add up to total_amount, so the discount reads as it was promised.
type LineItem struct {
	Description string       `json:"description"`
	Detail      *string      `json:"detail"`
	Amount      money.Amount `json:"amount"`
}

func newInvoice(i publicdb.GetInvoiceRow, payments []publicdb.ListInvoicePaymentsRow, tz string) InvoiceResource {
	pays := make([]PaymentResource, len(payments))
	for n, p := range payments {
		pays[n] = newPayment(publicdb.GetPaymentRow(p), tz)
	}
	limit := func(n *int32, word string) string {
		if n == nil {
			return "Unlimited " + word
		}
		return fmt.Sprintf("%d %s", *n, word)
	}
	detail := limit(format.NullInt32(i.MaxDoctors), "doctors") + ", " + limit(format.NullInt32(i.MaxUsers), "users")
	discount := money.FromDB(i.DiscountAmount)
	lines := []LineItem{{
		Description: fmt.Sprintf("%s plan, %s to %s", i.PlanName, format.Date(i.ValidFrom), format.Date(i.ValidTill)),
		Detail:      &detail, Amount: money.FromDB(i.Subtotal),
	}}
	if i.CouponCode.Valid {
		lines[0].Amount = money.FromDB(i.TotalAmount) + discount
		lines = append(lines, LineItem{
			Description: "Coupon " + i.CouponCode.String, Detail: format.NullString(i.CouponDetail), Amount: -discount,
		})
	}
	return InvoiceResource{
		ID: i.ID, InvoiceNumber: i.InvoiceNumber, Clinic: format.IDName{ID: i.ClinicID, Name: i.ClinicName},
		SubscriptionID: i.ClinicSubscriptionID, BillingName: i.BillingName, BillingGstin: format.NullString(i.BillingGstin),
		Subtotal: money.FromDB(i.Subtotal), TaxAmount: money.FromDB(i.TaxAmount), TotalAmount: money.FromDB(i.TotalAmount),
		AmountPaid: money.FromDB(i.AmountPaid), Balance: balance(i), Currency: i.Currency, Status: string(i.Status),
		IssuedAt: format.NullTimestamp(i.IssuedAt, tz), DueDate: format.NullDate(i.DueDate), PaidAt: format.NullTimestamp(i.PaidAt, tz),
		Note:           format.NullString(i.Note),
		DiscountAmount: discount, CouponCode: format.NullString(i.CouponCode), LineItems: lines,
		Payments: pays, CreatedAt: format.Timestamp(i.CreatedAt, tz), UpdatedAt: format.Timestamp(i.UpdatedAt, tz),
	}
}

// balance is what is still owed; nothing on a void invoice, never negative.
func balance(i publicdb.GetInvoiceRow) money.Amount {
	if i.Status == publicdb.InvoiceStatusVoid {
		return 0
	}
	return max(0, money.FromDB(i.TotalAmount)-money.FromDB(i.AmountPaid))
}

type InvoiceRef struct {
	ID            int64  `json:"id"`
	InvoiceNumber string `json:"invoice_number"`
}

// PaymentResource is the §B5.1 object, safe for clinics (no gateway payload).
type PaymentResource struct {
	ID            int64         `json:"id"`
	InvoiceID     int64         `json:"invoice_id"`
	Invoice       InvoiceRef    `json:"invoice"`
	Clinic        format.IDName `json:"clinic"`
	Amount        money.Amount  `json:"amount"`
	PaymentMode   string        `json:"payment_mode"`
	PaymentStatus string        `json:"payment_status"`
	Gateway       *string       `json:"gateway"`
	GatewayRef    *string       `json:"gateway_ref"`
	PaidAt        *string       `json:"paid_at"`
	CreatedAt     string        `json:"created_at"`
}

// PaymentDetail is GET /platform/payments/{id}, for SSS only.
type PaymentDetail struct {
	PaymentResource
	StatusReason   *string         `json:"status_reason"`
	GatewayPayload json.RawMessage `json:"gateway_payload"` // null when nil
}

func newPayment(p publicdb.GetPaymentRow, tz string) PaymentResource {
	return PaymentResource{
		ID: p.ID, InvoiceID: p.InvoiceID, Invoice: InvoiceRef{ID: p.InvoiceID, InvoiceNumber: p.InvoiceNumber},
		Clinic: format.IDName{ID: p.ClinicID, Name: p.ClinicName}, Amount: money.FromDB(p.Amount),
		PaymentMode: string(p.PaymentMode), PaymentStatus: string(p.PaymentStatus),
		Gateway: format.NullString(p.Gateway), GatewayRef: format.NullString(p.GatewayRef),
		PaidAt: format.NullTimestamp(p.PaidAt, tz), CreatedAt: format.Timestamp(p.CreatedAt, tz),
	}
}

func newPaymentDetail(p publicdb.GetPaymentRow, tz string) PaymentDetail {
	d := PaymentDetail{PaymentResource: newPayment(p, tz), StatusReason: format.NullString(p.StatusReason)}
	if p.GatewayPayload.Valid {
		d.GatewayPayload = json.RawMessage(p.GatewayPayload.String)
	}
	return d
}
