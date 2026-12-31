package app_test

import (
	"fmt"
	"testing"

	"hms_backend/internal/core/format"
	"hms_backend/internal/core/perm"
	"hms_backend/internal/testutil"
)

// coupon creates a coupon that starts today; extra is more JSON fields, e.g. `,"max_uses":1`.
func (f *platformFixture) coupon(code string, percent int, extra string) {
	f.t.Helper()
	f.call(f.sss, "POST", "/platform/coupons", fmt.Sprintf(`{"code":%q,"discount_type":"percent","discount_value":%d,"valid_from":%q,"plan_ids":[]%s}`,
		code, percent, format.Date(format.Today(format.PlatformTZ)), extra), 201)
}

// want checks the given fields of an API object.
func want(t *testing.T, got, fields object) {
	t.Helper()
	for k, v := range fields {
		if got[k] != v {
			t.Errorf("%s = %v, want %v", k, got[k], v)
		}
	}
}

func TestInvoiceCouponSuccess(t *testing.T) {
	f := setupPlatform(t)
	f.coupon("OFF20", 20, "")
	f.coupon("FREE100", 100, "")

	// 20% off an unpaid 11999.00 invoice.
	_, alpha := f.onboard("alpha", "pro")
	rows := f.list(alpha, "/clinic/invoices?page=1&per_page=100")
	if len(rows) != 1 {
		t.Fatalf("invoices = %d, want 1", len(rows))
	}
	path := fmt.Sprintf("/clinic/invoices/%d", id(rows[0]))
	want(t, f.call(alpha, "POST", path+"/coupon/preview", `{"coupon_code":" off20 "}`, 200), object{
		"code": "OFF20", "detail": "20% off", "discount_amount": 2399.80,
		"subtotal": 8134.92, "tax_amount": 1464.28, "total_amount": 9599.20, "to_pay": 9599.20,
	})
	want(t, f.call(alpha, "GET", path, "", 200), object{"total_amount": 11999.0, "coupon_code": nil}) // preview saved nothing
	want(t, f.call(alpha, "POST", path+"/coupon", `{"coupon_code":"OFF20"}`, 200), object{
		"status": "issued", "total_amount": 9599.20, "balance": 9599.20, "coupon_code": "OFF20",
	})

	// 100% off pays the invoice without a payment.
	_, beta := f.onboard("beta", "pro")
	path = fmt.Sprintf("/clinic/invoices/%d", id(f.list(beta, "/clinic/invoices")[0]))
	got := f.call(beta, "POST", path+"/coupon", `{"coupon_code":"FREE100"}`, 200)
	want(t, got, object{
		"status": "paid", "subtotal": 0.0, "tax_amount": 0.0, "total_amount": 0.0,
		"discount_amount": 11999.0, "amount_paid": 0.0, "balance": 0.0, "coupon_code": "FREE100",
	})
	lines := got["line_items"].([]any)
	if got["paid_at"] == nil || len(got["payments"].([]any)) != 0 || len(lines) != 2 {
		t.Fatalf("free invoice: %v", got)
	}
	want(t, lines[0].(object), object{"amount": 11999.0})
	want(t, lines[1].(object), object{"description": "Coupon FREE100", "detail": "100% off", "amount": -11999.0})

	// Money already paid is not discounted.
	_, gamma := f.onboard("gamma", "pro")
	inv := id(f.list(gamma, "/clinic/invoices")[0])
	f.call(f.sss, "POST", fmt.Sprintf("/platform/invoices/%d/payments", inv), `{"amount":5000,"payment_mode":"upi"}`, 201)
	want(t, f.call(gamma, "POST", fmt.Sprintf("/clinic/invoices/%d/coupon", inv), `{"coupon_code":"FREE100"}`, 200), object{
		"status": "paid", "discount_amount": 6999.0, "total_amount": 5000.0, "amount_paid": 5000.0, "balance": 0.0,
	})
}

func TestInvoiceCouponFail(t *testing.T) {
	f := setupPlatform(t)
	f.coupon("OFF20", 20, "")
	f.coupon("ONCE", 10, `,"max_uses":1`)
	f.coupon("STOPPED", 10, `,"is_active":false`)
	alphaID, alpha := f.onboard("alpha", "pro")
	_, beta := f.onboard("beta", "pro")
	path := fmt.Sprintf("/clinic/invoices/%d", id(f.list(alpha, "/clinic/invoices")[0]))
	betaPath := fmt.Sprintf("/clinic/invoices/%d", id(f.list(beta, "/clinic/invoices")[0]))
	f.call(beta, "POST", betaPath+"/coupon", `{"coupon_code":"ONCE"}`, 200)

	noPerm := testutil.Bearer(t, f.cfg, testutil.CreateUser(t, f.db, &alphaID, "Nurse"), perm.PatientView)
	for _, p := range []string{path + "/coupon/preview", path + "/coupon"} {
		for _, code := range []string{"", "NOPE", "STOPPED", "ONCE"} { // empty, wrong, inactive, used up
			f.fail(alpha, "POST", p, fmt.Sprintf(`{"coupon_code":%q}`, code), 422, "VALIDATION_ERROR")
		}
		f.fail("", "POST", p, `{"coupon_code":"OFF20"}`, 401, "UNAUTHENTICATED")
		f.fail(noPerm, "POST", p, `{"coupon_code":"OFF20"}`, 403, "FORBIDDEN")
		f.fail(beta, "POST", p, `{"coupon_code":"OFF20"}`, 404, "NOT_FOUND") // another clinic's invoice
	}

	f.call(alpha, "POST", path+"/coupon", `{"coupon_code":"OFF20"}`, 200)
	f.fail(alpha, "POST", path+"/coupon", `{"coupon_code":"OFF20"}`, 409, "CONFLICT") // already has one
	f.call(f.sss, "POST", fmt.Sprintf("/platform%s/void", path[len("/clinic"):]), "", 200)
	f.fail(alpha, "POST", path+"/coupon/preview", `{"coupon_code":"OFF20"}`, 409, "CONFLICT") // void
}
