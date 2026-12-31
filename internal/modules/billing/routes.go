package billing

import (
	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/middleware"
	"hms_backend/internal/core/perm"
	"hms_backend/internal/core/router"
)

// RegisterPlatform mounts the SSS routes on the /platform group.
func RegisterPlatform(r *router.Router, svc *Service) {
	c := &Controller{svc: svc}

	r.Handle("GET /subscription-plans", httpx.H(c.Plans), middleware.Require(perm.PlatformPlanView))
	r.Handle("POST /subscription-plans", httpx.H(c.CreatePlan), middleware.Require(perm.PlatformPlanCreate))
	r.Handle("GET /subscription-plans/{id}", httpx.H(c.Plan), middleware.Require(perm.PlatformPlanView))
	r.Handle("PUT /subscription-plans/{id}", httpx.H(c.UpdatePlan), middleware.Require(perm.PlatformPlanUpdate))
	r.Handle("DELETE /subscription-plans/{id}", httpx.H(c.DeletePlan), middleware.Require(perm.PlatformPlanDelete))

	r.Handle("GET /coupons", httpx.H(c.Coupons), middleware.Require(perm.PlatformCouponView))
	r.Handle("POST /coupons", httpx.H(c.CreateCoupon), middleware.Require(perm.PlatformCouponCreate))
	r.Handle("GET /coupons/counts", httpx.H(c.CouponCounts), middleware.Require(perm.PlatformCouponView))
	r.Handle("POST /coupons/preview", httpx.H(c.PreviewCoupon), middleware.RequireAny(perm.PlatformSubscriptionManage, perm.PlatformClinicCreate))
	r.Handle("GET /coupons/{id}", httpx.H(c.Coupon), middleware.Require(perm.PlatformCouponView))
	r.Handle("PUT /coupons/{id}", httpx.H(c.UpdateCoupon), middleware.Require(perm.PlatformCouponUpdate))
	r.Handle("DELETE /coupons/{id}", httpx.H(c.DeleteCoupon), middleware.Require(perm.PlatformCouponDelete))

	subs := middleware.Require(perm.PlatformSubscriptionManage)
	r.Handle("GET /subscriptions", httpx.H(c.Subscriptions), subs)
	r.Handle("GET /subscriptions/{id}", httpx.H(c.Subscription), subs)
	r.Handle("PATCH /subscriptions/{id}", httpx.H(c.PatchSubscription), subs)
	r.Handle("POST /subscriptions/{id}/cancel", httpx.H(c.CancelSubscription), subs)
	r.Handle("GET /clinics/{id}/subscriptions", httpx.H(c.ClinicHistory), subs)
	r.Handle("POST /clinics/{id}/subscriptions", httpx.H(c.Assign), subs)

	view, manage := middleware.Require(perm.PlatformInvoiceView), middleware.Require(perm.PlatformInvoiceManage)
	r.Handle("GET /invoices", httpx.H(c.Invoices), view)
	r.Handle("POST /invoices", httpx.H(c.CreateInvoice), manage)
	r.Handle("GET /invoices/{id}", httpx.H(c.Invoice), view)
	r.Handle("PUT /invoices/{id}", httpx.H(c.UpdateInvoice), manage)
	r.Handle("GET /invoices/{id}/pdf", httpx.H(c.InvoicePDF), view)
	r.Handle("POST /invoices/{id}/issue", httpx.H(c.IssueInvoice), manage)
	r.Handle("POST /invoices/{id}/void", httpx.H(c.VoidInvoice), manage)
	r.Handle("POST /invoices/{id}/payments", httpx.H(c.RecordPayment), manage)

	r.Handle("GET /payments", httpx.H(c.Payments), view)
	r.Handle("GET /payments/{id}", httpx.H(c.Payment), view)
	r.Handle("PATCH /payments/{id}/status", httpx.H(c.ChangePaymentStatus), manage)
}

// RegisterClinic mounts the clinic's own billing pages on the tenant group.
func RegisterClinic(r *router.Router, svc *Service) {
	c := &Controller{svc: svc}
	view := middleware.Require(perm.BillingView)
	r.Handle("GET /subscription-plans", httpx.H(c.PlansOnSale), view)
	r.Handle("GET /clinic/subscription", httpx.H(c.OwnSubscription), view)
	r.Handle("GET /clinic/subscriptions", httpx.H(c.OwnHistory), view)
	r.Handle("GET /clinic/invoices", httpx.H(c.OwnInvoices), view)
	r.Handle("GET /clinic/invoices/{id}", httpx.H(c.Invoice), view)
	r.Handle("GET /clinic/invoices/{id}/pdf", httpx.H(c.InvoicePDF), view)
	r.Handle("GET /clinic/invoices/{id}/payments", httpx.H(c.OwnInvoicePayments), view)
	r.Handle("POST /clinic/invoices/{id}/coupon/preview", httpx.H(c.PreviewInvoiceCoupon), view)
	r.Handle("POST /clinic/invoices/{id}/coupon", httpx.H(c.ApplyInvoiceCoupon), view)
}

// RegisterWebhooks mounts the gateway callback: no JWT, the signature is the check.
func RegisterWebhooks(v1 *router.Router, svc *Service) {
	c := &Controller{svc: svc}
	v1.Handle("POST /webhooks/payments/{gateway}", httpx.H(c.Webhook))
}
