package billing

import (
	"bytes"
	"io"
	"net/http"

	"hms_backend/internal/core/format"
	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/null"
	"hms_backend/internal/core/tenant"
)

type Controller struct {
	svc *Service
}

// ---------- plans ----------

// Plans GET /platform/subscription-plans?is_active=&search=
func (c *Controller) Plans(w http.ResponseWriter, r *http.Request) error {
	lq := httpx.NewListQuery(r, "")
	active := lq.Bool("is_active")
	if err := lq.Err(); err != nil {
		return err
	}
	rows, total, err := c.svc.Plans(r.Context(), lq.Search, active, lq.Limit(), lq.Offset())
	if err != nil {
		return err
	}
	httpx.List(w, "plans fetched", rows, lq.Meta(total))
	return nil
}

// PlansOnSale GET /subscription-plans (clinic)
func (c *Controller) PlansOnSale(w http.ResponseWriter, r *http.Request) error {
	rows, err := c.svc.PlansOnSale(r.Context())
	if err != nil {
		return err
	}
	httpx.OK(w, "plans fetched", rows)
	return nil
}

func (c *Controller) Plan(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	res, err := c.svc.Plan(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.OK(w, "plan fetched", res)
	return nil
}

func (c *Controller) CreatePlan(w http.ResponseWriter, r *http.Request) error {
	var req PlanInput
	if err := httpx.Decode(w, r, &req); err != nil {
		return err
	}
	res, err := c.svc.CreatePlan(r.Context(), req)
	if err != nil {
		return err
	}
	httpx.Created(w, "plan created", res)
	return nil
}

func (c *Controller) UpdatePlan(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var req PlanInput
	if err := httpx.Decode(w, r, &req); err != nil {
		return err
	}
	res, err := c.svc.UpdatePlan(r.Context(), id, req)
	if err != nil {
		return err
	}
	httpx.OK(w, "plan updated", res)
	return nil
}

func (c *Controller) DeletePlan(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	if err := c.svc.DeletePlan(r.Context(), id); err != nil {
		return err
	}
	httpx.OK(w, "plan deleted", nil)
	return nil
}

// ---------- coupons ----------

// Coupons GET /platform/coupons?status=&search=
func (c *Controller) Coupons(w http.ResponseWriter, r *http.Request) error {
	lq := httpx.NewListQuery(r, "")
	if err := lq.Err(); err != nil {
		return err
	}
	rows, total, err := c.svc.Coupons(r.Context(), CouponFilter{Status: lq.Text("status"), Search: lq.Search, Limit: lq.Limit(), Offset: lq.Offset()})
	if err != nil {
		return err
	}
	httpx.List(w, "coupons fetched", rows, lq.Meta(total))
	return nil
}

// CouponCounts GET /platform/coupons/counts?search=
func (c *Controller) CouponCounts(w http.ResponseWriter, r *http.Request) error {
	res, err := c.svc.CouponCounts(r.Context(), httpx.NewListQuery(r, "").Search)
	if err != nil {
		return err
	}
	httpx.OK(w, "coupon counts fetched", res)
	return nil
}

func (c *Controller) Coupon(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	res, err := c.svc.Coupon(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.OK(w, "coupon fetched", res)
	return nil
}

func (c *Controller) CreateCoupon(w http.ResponseWriter, r *http.Request) error {
	var req CouponInput
	if err := httpx.Decode(w, r, &req); err != nil {
		return err
	}
	res, err := c.svc.CreateCoupon(r.Context(), req)
	if err != nil {
		return err
	}
	httpx.Created(w, "coupon created", res)
	return nil
}

func (c *Controller) UpdateCoupon(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var req CouponInput
	if err := httpx.Decode(w, r, &req); err != nil {
		return err
	}
	res, err := c.svc.UpdateCoupon(r.Context(), id, req)
	if err != nil {
		return err
	}
	httpx.OK(w, "coupon updated", res)
	return nil
}

func (c *Controller) DeleteCoupon(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	if err := c.svc.DeleteCoupon(r.Context(), id); err != nil {
		return err
	}
	httpx.OK(w, "coupon deleted", nil)
	return nil
}

// PreviewCoupon POST /platform/coupons/preview: checks a code and prices the invoice, saves nothing.
func (c *Controller) PreviewCoupon(w http.ResponseWriter, r *http.Request) error {
	var req CouponPreviewInput
	if err := httpx.Decode(w, r, &req); err != nil {
		return err
	}
	res, err := c.svc.PreviewCoupon(r.Context(), req)
	if err != nil {
		return err
	}
	httpx.OK(w, "coupon can be used", res)
	return nil
}

// ---------- subscriptions ----------

// Subscriptions GET /platform/subscriptions?clinic_id=&status=&plan_id=&expiring_in_days=
func (c *Controller) Subscriptions(w http.ResponseWriter, r *http.Request) error {
	sort := "-created_at"
	if r.URL.Query().Get("expiring_in_days") != "" {
		sort = "valid_till" // soonest first
	}
	lq := httpx.NewListQuery(r, sort, "created_at", "valid_till")
	f := subscriptionFilter(lq)
	f.ClinicID, f.PlanID = lq.ID("clinic_id"), lq.ID("plan_id")
	if n, ok := lq.Int("expiring_in_days"); ok {
		n = min(n, 36500)
		f.ExpiringInDays = &n
	}
	if err := lq.Err(); err != nil {
		return err
	}
	rows, total, err := c.svc.Subscriptions(r.Context(), f, format.PlatformTZ)
	if err != nil {
		return err
	}
	httpx.List(w, "subscriptions fetched", rows, lq.Meta(total))
	return nil
}

func (c *Controller) Subscription(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	res, err := c.svc.Subscription(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.OK(w, "subscription fetched", res)
	return nil
}

// ClinicHistory GET /platform/clinics/{id}/subscriptions
func (c *Controller) ClinicHistory(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	lq := httpx.NewListQuery(r, "-created_at", "created_at", "valid_till")
	f := subscriptionFilter(lq)
	if err := lq.Err(); err != nil {
		return err
	}
	rows, total, err := c.svc.ClinicSubscriptions(r.Context(), id, f)
	if err != nil {
		return err
	}
	httpx.List(w, "subscriptions fetched", rows, lq.Meta(total))
	return nil
}

// Assign POST /platform/clinics/{id}/subscriptions
func (c *Controller) Assign(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var req SubscriptionInput
	if err := httpx.Decode(w, r, &req); err != nil {
		return err
	}
	res, err := c.svc.Assign(r.Context(), id, req)
	if err != nil {
		return err
	}
	httpx.Created(w, "subscription created and invoice raised", res)
	return nil
}

func (c *Controller) PatchSubscription(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var req SubscriptionPatch
	if err := httpx.Decode(w, r, &req); err != nil {
		return err
	}
	res, err := c.svc.Patch(r.Context(), id, req)
	if err != nil {
		return err
	}
	httpx.OK(w, "subscription updated", res)
	return nil
}

func (c *Controller) CancelSubscription(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	res, err := c.svc.Cancel(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.OK(w, "subscription cancelled", res)
	return nil
}

// OwnSubscription GET /clinic/subscription
func (c *Controller) OwnSubscription(w http.ResponseWriter, r *http.Request) error {
	t, _ := tenant.From(r.Context())
	res, err := c.svc.Current(r.Context(), t)
	if err != nil {
		return err
	}
	if res == nil {
		httpx.OK(w, "no current subscription", nil)
		return nil
	}
	httpx.OK(w, "subscription fetched", res)
	return nil
}

// OwnHistory GET /clinic/subscriptions
func (c *Controller) OwnHistory(w http.ResponseWriter, r *http.Request) error {
	t, _ := tenant.From(r.Context())
	lq := httpx.NewListQuery(r, "-created_at", "created_at", "valid_till")
	f := subscriptionFilter(lq)
	f.ClinicID = null.ID(&t.ClinicID)
	if err := lq.Err(); err != nil {
		return err
	}
	rows, total, err := c.svc.Subscriptions(r.Context(), f, t.Timezone)
	if err != nil {
		return err
	}
	httpx.List(w, "subscriptions fetched", rows, lq.Meta(total))
	return nil
}

func subscriptionFilter(lq *httpx.ListQuery) SubscriptionFilter {
	return SubscriptionFilter{Status: lq.Text("status"), Sort: lq.Sort(), Limit: lq.Limit(), Offset: lq.Offset()}
}

// ---------- invoices ----------

// Invoices GET /platform/invoices?clinic_id=&status=&from=&to=&overdue=
func (c *Controller) Invoices(w http.ResponseWriter, r *http.Request) error {
	lq := httpx.NewListQuery(r, "")
	f := invoiceFilter(lq, format.PlatformTZ)
	f.ClinicID = lq.ID("clinic_id")
	return c.listInvoices(w, r, lq, f, format.PlatformTZ)
}

// OwnInvoices GET /clinic/invoices
func (c *Controller) OwnInvoices(w http.ResponseWriter, r *http.Request) error {
	t, _ := tenant.From(r.Context())
	lq := httpx.NewListQuery(r, "")
	f := invoiceFilter(lq, t.Timezone)
	f.ClinicID, f.HideDrafts = null.ID(&t.ClinicID), true
	return c.listInvoices(w, r, lq, f, t.Timezone)
}

func invoiceFilter(lq *httpx.ListQuery, tz string) InvoiceFilter {
	f := InvoiceFilter{Status: lq.Text("status"), Overdue: lq.Bool("overdue").Bool, Limit: lq.Limit(), Offset: lq.Offset()}
	f.From, f.To = lq.DayRange(tz)
	return f
}

func (c *Controller) listInvoices(w http.ResponseWriter, r *http.Request, lq *httpx.ListQuery, f InvoiceFilter, tz string) error {
	if err := lq.Err(); err != nil {
		return err
	}
	rows, total, err := c.svc.Invoices(r.Context(), f, tz)
	if err != nil {
		return err
	}
	httpx.List(w, "invoices fetched", rows, lq.Meta(total))
	return nil
}

// invoice loads {id}: any invoice on platform routes, the clinic's own on tenant routes.
func (c *Controller) invoice(r *http.Request) (InvoiceResource, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return InvoiceResource{}, err
	}
	if t, ok := tenant.From(r.Context()); ok {
		return c.svc.Invoice(r.Context(), id, &t.ClinicID, t.Timezone)
	}
	return c.svc.Invoice(r.Context(), id, nil, format.PlatformTZ)
}

// Invoice GET /platform/invoices/{id}, GET /clinic/invoices/{id}
func (c *Controller) Invoice(w http.ResponseWriter, r *http.Request) error {
	res, err := c.invoice(r)
	if err != nil {
		return err
	}
	httpx.OK(w, "invoice fetched", res)
	return nil
}

// InvoicePDF GET /platform/invoices/{id}/pdf, GET /clinic/invoices/{id}/pdf
func (c *Controller) InvoicePDF(w http.ResponseWriter, r *http.Request) error {
	res, err := c.invoice(r)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `inline; filename="`+res.InvoiceNumber+`.pdf"`)
	_, _ = w.Write(invoicePDF(res))
	return nil
}

// OwnInvoicePayments GET /clinic/invoices/{id}/payments
func (c *Controller) OwnInvoicePayments(w http.ResponseWriter, r *http.Request) error {
	res, err := c.invoice(r)
	if err != nil {
		return err
	}
	httpx.OK(w, "payments fetched", res.Payments)
	return nil
}

// PreviewInvoiceCoupon POST /clinic/invoices/{id}/coupon/preview: prices the invoice with a code, saves nothing.
func (c *Controller) PreviewInvoiceCoupon(w http.ResponseWriter, r *http.Request) error {
	id, code, t, err := invoiceCoupon(w, r)
	if err != nil {
		return err
	}
	res, err := c.svc.PreviewInvoiceCoupon(r.Context(), id, t.ClinicID, code)
	if err != nil {
		return err
	}
	httpx.OK(w, "coupon can be used", res)
	return nil
}

// ApplyInvoiceCoupon POST /clinic/invoices/{id}/coupon
func (c *Controller) ApplyInvoiceCoupon(w http.ResponseWriter, r *http.Request) error {
	id, code, t, err := invoiceCoupon(w, r)
	if err != nil {
		return err
	}
	res, err := c.svc.ApplyInvoiceCoupon(r.Context(), id, t.ClinicID, code, t.Timezone)
	if err != nil {
		return err
	}
	httpx.OK(w, "coupon applied", res)
	return nil
}

func invoiceCoupon(w http.ResponseWriter, r *http.Request) (int64, string, *tenant.Tenant, error) {
	t, ok := tenant.From(r.Context())
	if !ok {
		return 0, "", nil, httpx.Forbidden("clinic users only")
	}
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return 0, "", nil, err
	}
	var req InvoiceCouponInput
	if err := httpx.Decode(w, r, &req); err != nil {
		return 0, "", nil, err
	}
	return id, *req.Code, t, nil
}

func (c *Controller) CreateInvoice(w http.ResponseWriter, r *http.Request) error {
	var req InvoiceInput
	if err := httpx.Decode(w, r, &req); err != nil {
		return err
	}
	res, err := c.svc.CreateInvoice(r.Context(), req)
	if err != nil {
		return err
	}
	httpx.Created(w, "invoice created", res)
	return nil
}

func (c *Controller) UpdateInvoice(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var req InvoiceInput
	if err := httpx.Decode(w, r, &req); err != nil {
		return err
	}
	res, err := c.svc.UpdateInvoice(r.Context(), id, req)
	if err != nil {
		return err
	}
	httpx.OK(w, "invoice updated", res)
	return nil
}

func (c *Controller) IssueInvoice(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	res, err := c.svc.IssueInvoice(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.OK(w, "invoice issued", res)
	return nil
}

func (c *Controller) VoidInvoice(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	res, err := c.svc.VoidInvoice(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.OK(w, "invoice voided", res)
	return nil
}

// ---------- payments ----------

// Payments GET /platform/payments?invoice_id=&clinic_id=&payment_status=&payment_mode=&from=&to=
func (c *Controller) Payments(w http.ResponseWriter, r *http.Request) error {
	lq := httpx.NewListQuery(r, "")
	f := PaymentFilter{
		InvoiceID: lq.ID("invoice_id"), ClinicID: lq.ID("clinic_id"), Status: lq.Text("payment_status"), Mode: lq.Text("payment_mode"),
		Limit: lq.Limit(), Offset: lq.Offset(),
	}
	f.From, f.To = lq.DayRange(format.PlatformTZ)
	if err := lq.Err(); err != nil {
		return err
	}
	rows, total, err := c.svc.Payments(r.Context(), f)
	if err != nil {
		return err
	}
	httpx.List(w, "payments fetched", rows, lq.Meta(total))
	return nil
}

func (c *Controller) Payment(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	res, err := c.svc.Payment(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.OK(w, "payment fetched", res)
	return nil
}

// RecordPayment POST /platform/invoices/{id}/payments
func (c *Controller) RecordPayment(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var req PaymentInput
	if err := httpx.Decode(w, r, &req); err != nil {
		return err
	}
	res, err := c.svc.RecordPayment(r.Context(), id, req)
	if err != nil {
		return err
	}
	httpx.Created(w, "payment recorded", res)
	return nil
}

func (c *Controller) ChangePaymentStatus(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var req PaymentStatusRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		return err
	}
	res, err := c.svc.ChangePaymentStatus(r.Context(), id, *req.PaymentStatus, req.Reason)
	if err != nil {
		return err
	}
	httpx.OK(w, "payment marked "+*req.PaymentStatus, res)
	return nil
}

// Webhook POST /webhooks/payments/{gateway}, header X-Signature = hex HMAC-SHA256 of the raw body.
// The body is our own shape (WebhookEvent); a real gateway needs an adapter that maps its format.
func (c *Controller) Webhook(w http.ResponseWriter, r *http.Request) error {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		return httpx.BadRequest("request body could not be read")
	}
	gateway := r.PathValue("gateway")
	if err := c.svc.VerifyWebhook(gateway, r.Header.Get("X-Signature"), raw); err != nil {
		return err
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	var ev WebhookEvent
	if err := httpx.Decode(w, r, &ev); err != nil {
		return err
	}
	res, err := c.svc.HandleWebhook(r.Context(), gateway, ev, raw)
	if err != nil {
		return err
	}
	httpx.OK(w, "payment received", res)
	return nil
}
