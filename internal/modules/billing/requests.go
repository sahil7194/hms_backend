package billing

import (
	"database/sql"
	"encoding/json"
	"regexp"
	"strings"
	"time"

	"hms_backend/internal/core/format"
	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/money"
	"hms_backend/internal/core/null"
)

var (
	planCodePattern   = regexp.MustCompile(`^[a-z][a-z0-9_]{1,49}$`)
	couponCodePattern = regexp.MustCompile(`^[A-Z0-9]{3,30}$`)
)

// PlanInput is POST and PUT /platform/subscription-plans (§B2.1).
type PlanInput struct {
	Code           *string         `json:"code"`
	Name           *string         `json:"name"`
	Description    *string         `json:"description"`
	Price          *json.Number    `json:"price"`
	ValidityMonths *int16          `json:"validity_months"`
	MaxDoctors     *int32          `json:"max_doctors"`
	MaxUsers       *int32          `json:"max_users"`
	Features       map[string]bool `json:"features"`
	IsActive       *bool           `json:"is_active"`

	price money.Amount
}

func (r *PlanInput) Validate() httpx.Errors {
	errs := httpx.Errors{}
	if errs.Required("name", r.Name) {
		*r.Name = strings.TrimSpace(*r.Name)
		errs.MaxLen("name", r.Name, 100)
	}
	errs.MaxLen("description", r.Description, 1000)
	r.price = amount(errs, "price", r.Price)
	if r.ValidityMonths == nil || *r.ValidityMonths < 1 || *r.ValidityMonths > 60 {
		errs.Add("validity_months", "validity_months must be between 1 and 60")
	}
	limit := func(field string, v *int32) {
		if v != nil && *v < 1 {
			errs.Add(field, field+" must be 1 or more, or null for unlimited")
		}
	}
	limit("max_doctors", r.MaxDoctors)
	limit("max_users", r.MaxUsers)
	if r.MaxDoctors != nil && r.MaxUsers != nil && *r.MaxUsers < *r.MaxDoctors {
		errs.Add("max_users", "max_users must be at least max_doctors")
	}
	return errs
}

// CouponInput is POST and PUT /platform/coupons (§B2a.1). No plan_ids = every plan; null limits = no limit.
type CouponInput struct {
	Code             *string      `json:"code"`
	Description      *string      `json:"description"`
	DiscountType     *string      `json:"discount_type"`
	DiscountValue    *json.Number `json:"discount_value"`
	MaxDiscount      *json.Number `json:"max_discount"`
	ValidFrom        *string      `json:"valid_from"`
	ValidTill        *string      `json:"valid_till"`
	MaxUses          *int32       `json:"max_uses"`
	MaxUsesPerClinic *int32       `json:"max_uses_per_clinic"`
	PlanIDs          []int64      `json:"plan_ids"`
	IsActive         *bool        `json:"is_active"`

	value       money.Amount // percent × 100, or paise
	maxDiscount sql.NullString
	from        time.Time
	till        sql.NullTime
}

func (r *CouponInput) Validate() httpx.Errors {
	errs := httpx.Errors{}
	if r.Code != nil {
		*r.Code = couponCode(*r.Code)
	}
	errs.MaxLen("description", r.Description, 255)
	if errs.Required("discount_type", r.DiscountType) {
		errs.OneOf("discount_type", r.DiscountType, "percent", "flat")
	}
	percent := r.DiscountType != nil && *r.DiscountType == "percent"
	r.value = amount(errs, "discount_value", r.DiscountValue)
	if !errs.Has("discount_value") {
		switch {
		case r.value == 0:
			errs.Add("discount_value", "discount_value must be more than 0")
		case percent && r.value > 100_00:
			errs.Add("discount_value", "a percentage cannot be more than 100")
		}
	}
	if r.MaxDiscount != nil && *r.MaxDiscount != "" {
		top := amount(errs, "max_discount", r.MaxDiscount)
		switch {
		case errs.Has("max_discount"):
		case !percent:
			errs.Add("max_discount", "max_discount works only with a percentage")
		case top == 0:
			errs.Add("max_discount", "max_discount must be more than 0, or null for no maximum")
		}
		r.maxDiscount = sql.NullString{String: top.String(), Valid: true}
	}
	r.from = date(errs, "valid_from", r.ValidFrom)
	if r.ValidTill != nil && *r.ValidTill != "" {
		r.till = null.Time(date(errs, "valid_till", r.ValidTill))
		if !errs.Has("valid_from") && !errs.Has("valid_till") && r.till.Time.Before(r.from) {
			errs.Add("valid_till", "valid_till cannot be before valid_from")
		}
	}
	limit := func(field string, v *int32) {
		if v != nil && *v < 1 {
			errs.Add(field, field+" must be 1 or more, or null for no limit")
		}
	}
	limit("max_uses", r.MaxUses)
	limit("max_uses_per_clinic", r.MaxUsesPerClinic)
	if !errs.Has("max_uses") && !errs.Has("max_uses_per_clinic") && r.MaxUses != nil && r.MaxUsesPerClinic != nil && *r.MaxUsesPerClinic > *r.MaxUses {
		errs.Add("max_uses_per_clinic", "max_uses_per_clinic cannot be more than max_uses")
	}
	if len(r.PlanIDs) > httpx.MaxPerPage {
		errs.Add("plan_ids", "too many plans")
	}
	return errs
}

// CouponPreviewInput is POST /platform/coupons/preview. clinic_id is left out while onboarding.
type CouponPreviewInput struct {
	Code     *string `json:"coupon_code"`
	PlanID   *int64  `json:"subscription_plan_id"`
	ClinicID *int64  `json:"clinic_id"`
}

func (r *CouponPreviewInput) Validate() httpx.Errors {
	errs := httpx.Errors{}
	if errs.Required("coupon_code", r.Code) {
		*r.Code = couponCode(*r.Code)
	}
	if r.PlanID == nil || *r.PlanID <= 0 {
		errs.Add("subscription_plan_id", "subscription_plan_id is required")
	}
	return errs
}

// InvoiceCouponInput is POST /clinic/invoices/{id}/coupon and its preview.
type InvoiceCouponInput struct {
	Code *string `json:"coupon_code"`
}

func (r *InvoiceCouponInput) Validate() httpx.Errors {
	errs := httpx.Errors{}
	if errs.Required("coupon_code", r.Code) {
		*r.Code = couponCode(*r.Code)
	}
	return errs
}

// couponCode is a code as it is stored: codes are typed in any case.
func couponCode(s string) string { return strings.ToUpper(strings.TrimSpace(s)) }

// SubscriptionInput is POST /platform/clinics/{id}/subscriptions (§B3.1).
type SubscriptionInput struct {
	PlanID    *int64  `json:"subscription_plan_id"`
	Status    *string `json:"status"`
	ValidFrom *string `json:"valid_from"`
	AutoRenew bool    `json:"auto_renew"`
	Coupon    *string `json:"coupon_code"` // optional: discounts the invoice this raises

	from time.Time
}

func (r *SubscriptionInput) Validate() httpx.Errors {
	errs := httpx.Errors{}
	if r.PlanID == nil || *r.PlanID <= 0 {
		errs.Add("subscription_plan_id", "subscription_plan_id is required")
	}
	if r.Status == nil {
		def := "active"
		r.Status = &def
	}
	errs.OneOf("status", r.Status, "active", "trial")
	r.from = date(errs, "valid_from", r.ValidFrom)
	return errs
}

// SubscriptionPatch is PATCH /platform/subscriptions/{id}: auto_renew and / or a later valid_till.
type SubscriptionPatch struct {
	AutoRenew *bool   `json:"auto_renew"`
	ValidTill *string `json:"valid_till"`

	till time.Time
}

func (r *SubscriptionPatch) Validate() httpx.Errors {
	errs := httpx.Errors{}
	if r.AutoRenew == nil && r.ValidTill == nil {
		errs.Add("valid_till", "send auto_renew or valid_till")
	}
	if r.ValidTill != nil {
		r.till = date(errs, "valid_till", r.ValidTill)
	}
	return errs
}

// InvoiceInput is POST and PUT /platform/invoices (§B4.2). On PUT only the amounts,
// due_date and note are used.
type InvoiceInput struct {
	SubscriptionID *int64       `json:"clinic_subscription_id"`
	Subtotal       *json.Number `json:"subtotal"`
	TaxAmount      *json.Number `json:"tax_amount"`
	DueDate        *string      `json:"due_date"`
	Status         *string      `json:"status"`
	Note           *string      `json:"note"`

	subtotal, tax money.Amount
	due           time.Time
}

func (r *InvoiceInput) Validate() httpx.Errors {
	errs := httpx.Errors{}
	r.subtotal = amount(errs, "subtotal", r.Subtotal)
	r.tax = amount(errs, "tax_amount", r.TaxAmount)
	if r.subtotal+r.tax > money.Max {
		errs.Add("subtotal", "the total is too large")
	}
	r.due = date(errs, "due_date", r.DueDate)
	if r.Status == nil {
		def := "draft"
		r.Status = &def
	}
	errs.OneOf("status", r.Status, "draft", "issued")
	errs.MaxLen("note", r.Note, 255)
	return errs
}

var paymentModes = []string{"cash", "upi", "card", "net_banking", "cheque", "bank_transfer"}

// PaymentInput is POST /platform/invoices/{id}/payments (§B5.1). paid_at defaults to now.
type PaymentInput struct {
	Amount      *json.Number `json:"amount"`
	PaymentMode *string      `json:"payment_mode"`
	GatewayRef  *string      `json:"gateway_ref"`
	PaidAt      *string      `json:"paid_at"`

	amount money.Amount
	paidAt time.Time
}

func (r *PaymentInput) Validate() httpx.Errors {
	errs := httpx.Errors{}
	r.amount = amount(errs, "amount", r.Amount)
	if !errs.Has("amount") && r.amount == 0 {
		errs.Add("amount", "amount must be more than 0")
	}
	if errs.Required("payment_mode", r.PaymentMode) {
		errs.OneOf("payment_mode", r.PaymentMode, paymentModes...)
	}
	errs.MaxLen("gateway_ref", r.GatewayRef, 100)
	now := time.Now().UTC()
	r.paidAt = now
	if r.PaidAt != nil && *r.PaidAt != "" {
		t, err := format.ParseTimestamp(*r.PaidAt, format.PlatformTZ)
		switch {
		case err != nil:
			errs.Add("paid_at", "paid_at must be in YYYY-MM-DDTHH:mm:ss format")
		case t.After(now.Add(time.Minute)): // a minute of clock difference is fine
			errs.Add("paid_at", "paid_at cannot be in the future")
		}
		r.paidAt = t
	}
	return errs
}

// PaymentStatusRequest is PATCH /platform/payments/{id}/status (§B5.2).
type PaymentStatusRequest struct {
	PaymentStatus *string `json:"payment_status"`
	Reason        *string `json:"reason"`
}

func (r *PaymentStatusRequest) Validate() httpx.Errors {
	errs := httpx.Errors{}
	if errs.Required("payment_status", r.PaymentStatus) {
		errs.OneOf("payment_status", r.PaymentStatus, "success", "failed", "refunded")
		if *r.PaymentStatus != "success" {
			errs.Required("reason", r.Reason)
		}
	}
	errs.MaxLen("reason", r.Reason, 255)
	return errs
}

// WebhookEvent is the body of POST /webhooks/payments/{gateway}.
type WebhookEvent struct {
	InvoiceNumber *string      `json:"invoice_number"`
	Amount        *json.Number `json:"amount"`
	PaymentMode   *string      `json:"payment_mode"`
	PaymentStatus *string      `json:"payment_status"`
	GatewayRef    *string      `json:"gateway_ref"`
	Reason        *string      `json:"reason"`

	amount money.Amount
}

func (r *WebhookEvent) Validate() httpx.Errors {
	errs := httpx.Errors{}
	errs.Required("invoice_number", r.InvoiceNumber)
	r.amount = amount(errs, "amount", r.Amount)
	if !errs.Has("amount") && r.amount == 0 {
		errs.Add("amount", "amount must be more than 0")
	}
	if errs.Required("payment_mode", r.PaymentMode) {
		errs.OneOf("payment_mode", r.PaymentMode, paymentModes...)
	}
	if errs.Required("payment_status", r.PaymentStatus) {
		errs.OneOf("payment_status", r.PaymentStatus, "pending", "success", "failed", "refunded")
	}
	if errs.Required("gateway_ref", r.GatewayRef) {
		errs.MaxLen("gateway_ref", r.GatewayRef, 100)
	}
	errs.MaxLen("reason", r.Reason, 255)
	return errs
}

func amount(errs httpx.Errors, field string, v *json.Number) money.Amount {
	if v == nil || *v == "" {
		errs.Add(field, field+" is required")
		return 0
	}
	a, err := money.Parse(v.String())
	if err != nil || a < 0 || a > money.Max {
		errs.Add(field, field+" must be 0 or more, with at most 2 decimals")
		return 0
	}
	return a
}

func date(errs httpx.Errors, field string, v *string) time.Time {
	if !errs.Required(field, v) {
		return time.Time{}
	}
	d, err := format.ParseDate(*v)
	if err != nil {
		errs.Add(field, field+" must be in DD-MM-YYYY format")
	}
	return d
}
