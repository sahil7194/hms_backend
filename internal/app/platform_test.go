package app_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"hms_backend/internal/app"
	"hms_backend/internal/config"
	"hms_backend/internal/core/format"
	"hms_backend/internal/core/perm"
	"hms_backend/internal/database"
	"hms_backend/internal/seed"
	"hms_backend/internal/store/publicdb"
	"hms_backend/internal/testutil"
)

// platformFixture is a seeded database (permissions, platform roles, plans) and an SSS admin.
type platformFixture struct {
	t    *testing.T
	cfg  config.Config
	db   *database.DB
	q    *publicdb.Queries
	deps *app.Deps
	h    http.Handler
	sss  string
}

func setupPlatform(t *testing.T) *platformFixture {
	t.Helper()
	cfg := testutil.Config(t)
	db := testutil.NewDB(t, cfg.DB)
	if err := seed.Reference(context.Background(), db, time.Now().UTC(), func(string, ...any) {}); err != nil {
		t.Fatal(err)
	}
	deps := app.NewDeps(cfg, db)
	f := &platformFixture{t: t, cfg: cfg, db: db, q: publicdb.New(db.DB), deps: deps, h: app.Handler(deps)}
	f.sss = testutil.Bearer(t, cfg, testutil.CreateUser(t, db, nil, "Platform Admin"), perm.Codes(perm.ScopePlatform)...)
	return f
}

type object = map[string]any

// call sends a request, checks the status and returns data as an object (nil for lists).
func (f *platformFixture) call(authz, method, path, body string, status int) object {
	f.t.Helper()
	rec, resp := testutil.Do(f.t, f.h, method, "/api/v1"+path, body, authz)
	if rec.Code != status {
		f.t.Fatalf("%s %s: status %d, want %d: %s", method, path, rec.Code, status, rec.Body)
	}
	var data object
	_ = json.Unmarshal(resp.Data, &data)
	return data
}

// fail checks both the status and the error code.
func (f *platformFixture) fail(authz, method, path, body string, status int, code string) {
	f.t.Helper()
	rec, resp := testutil.Do(f.t, f.h, method, "/api/v1"+path, body, authz)
	if rec.Code != status || resp.ErrorCode != code {
		f.t.Fatalf("%s %s: got %d %s, want %d %s: %s", method, path, rec.Code, resp.ErrorCode, status, code, rec.Body)
	}
}

func (f *platformFixture) list(authz, path string) []object {
	f.t.Helper()
	rec, resp := testutil.Do(f.t, f.h, "GET", "/api/v1"+path, "", authz)
	var rows []object
	if err := json.Unmarshal(resp.Data, &rows); rec.Code != 200 || err != nil {
		f.t.Fatalf("GET %s: %d %v: %s", path, rec.Code, err, rec.Body)
	}
	return rows
}

func (f *platformFixture) planID(code string) int64 {
	f.t.Helper()
	p, err := f.q.GetPlanByCode(context.Background(), code)
	if err != nil {
		f.t.Fatal(err)
	}
	return p.ID
}

func (f *platformFixture) roleID(clinicID *int64, code string) int64 {
	f.t.Helper()
	for _, r := range f.roles(clinicID) {
		if r.Code == code {
			return r.ID
		}
	}
	f.t.Fatalf("no role %s", code)
	return 0
}

func (f *platformFixture) roles(clinicID *int64) []publicdb.ListRolesRow {
	f.t.Helper()
	p := publicdb.ListRolesParams{Limit: 50}
	if clinicID != nil {
		p.ClinicID.Int64, p.ClinicID.Valid = *clinicID, true
	}
	rows, err := f.q.ListRoles(context.Background(), p)
	if err != nil {
		f.t.Fatal(err)
	}
	return rows
}

// onboard creates a clinic through the API and returns its id and an admin token.
func (f *platformFixture) onboard(slug, plan string) (int64, string) {
	f.t.Helper()
	c := f.call(f.sss, "POST", "/platform/clinics", fmt.Sprintf(`{"name":"Clinic %[1]s","slug":"%[1]s","subscription_plan_id":%[2]d,
		"admin_user":{"name":"Admin","email":"admin@%[1]s.test","password":"Password@123"}}`, slug, f.planID(plan)), 201)
	if c["status"] != "active" {
		f.t.Fatalf("clinic not active: %v", c)
	}
	login := f.call("", "POST", "/auth/login", fmt.Sprintf(`{"login":"admin@%s.test","password":"Password@123"}`, slug), 200)
	return id(c), "Bearer " + login["access_token"].(string)
}

func id(o object) int64 { return int64(o["id"].(float64)) }

func TestPlatformRoles(t *testing.T) {
	f := setupPlatform(t)
	perms := f.list(f.sss, "/permissions")
	permID := id(perms[0]["permissions"].([]any)[0].(object))

	role := f.call(f.sss, "POST", "/platform/roles", fmt.Sprintf(`{"code":"auditor","name":"Auditor","permission_ids":[%d]}`, permID), 201)
	path := fmt.Sprintf("/platform/roles/%d", id(role))
	if n := len(role["permissions"].([]any)); n != 1 {
		t.Fatalf("permissions = %d, want 1", n)
	}
	f.call(f.sss, "PUT", path, `{"code":"auditor","name":"Senior Auditor"}`, 200)
	if got := f.call(f.sss, "GET", path+"/permissions", "", 200); len(got["permissions"].([]any)) != 1 {
		t.Fatalf("permissions changed: %v", got)
	}
	f.call(f.sss, "PUT", path+"/permissions", `{"permission_ids":[]}`, 200)
	f.call(f.sss, "GET", path+"/users", "", 200)
	f.call(f.sss, "DELETE", path, "", 200)

	admin := fmt.Sprintf("/platform/roles/%d", f.roleID(nil, "platform_admin"))
	f.fail(f.sss, "GET", path, "", 404, "NOT_FOUND")
	f.fail(f.sss, "POST", "/platform/roles", `{"code":"platform_admin","name":"Again"}`, 409, "CONFLICT")
	f.fail(f.sss, "POST", "/platform/roles", `{"code":"Bad Code","name":""}`, 422, "VALIDATION_ERROR")
	f.fail(f.sss, "DELETE", admin, "", 403, "FORBIDDEN")
	f.fail(f.sss, "PUT", admin+"/permissions", `{"permission_ids":[]}`, 422, "VALIDATION_ERROR")
}

func TestPlatformUsers(t *testing.T) {
	f := setupPlatform(t)
	admin, support := f.roleID(nil, "platform_admin"), f.roleID(nil, "platform_support")
	body := func(email string, role int64) string {
		return fmt.Sprintf(`{"name":"Asha","email":"%s","password":"Password@123","role_ids":[%d]}`, email, role)
	}
	u := f.call(f.sss, "POST", "/platform/users", body("asha@sss.test", admin), 201)
	path := fmt.Sprintf("/platform/users/%d", id(u))
	f.call("", "POST", "/auth/login", `{"login":"asha@sss.test","password":"Password@123"}`, 200)
	if n := len(f.list(f.sss, path+"/sessions")); n != 1 {
		t.Fatalf("sessions = %d, want 1", n)
	}
	if n := len(f.list(f.sss, "/platform/users?scope=platform&search=asha")); n != 1 {
		t.Fatalf("search found %d", n)
	}

	// She is the only platform_admin, so she must stay an active one.
	f.fail(f.sss, "PATCH", path+"/status", `{"is_active":false}`, 422, "VALIDATION_ERROR")
	f.fail(f.sss, "PUT", path+"/roles", fmt.Sprintf(`{"role_ids":[%d]}`, support), 422, "VALIDATION_ERROR")
	f.fail(f.sss, "DELETE", path, "", 422, "VALIDATION_ERROR")
	f.fail(f.sss, "POST", "/platform/users", body("ASHA@sss.test", support), 409, "CONFLICT")
	f.fail(f.sss, "POST", "/platform/users", `{"name":"x"}`, 422, "VALIDATION_ERROR")

	f.call(f.sss, "POST", "/platform/users", body("second@sss.test", admin), 201)
	f.call(f.sss, "PUT", path+"/roles", fmt.Sprintf(`{"role_ids":[%d]}`, support), 200)
	f.call(f.sss, "POST", path+"/send-reset-link", "", 200)
	f.call(f.sss, "PATCH", path+"/status", `{"is_active":false}`, 200)
	if n := len(f.list(f.sss, path+"/sessions")); n != 0 {
		t.Fatalf("sessions after deactivation = %d", n)
	}
	f.fail("", "POST", "/auth/login", `{"login":"asha@sss.test","password":"Password@123"}`, 403, "USER_INACTIVE")
	f.call(f.sss, "DELETE", path, "", 200)
	f.fail(f.sss, "GET", path, "", 404, "NOT_FOUND")
}

func TestClinicUsersAndRoles(t *testing.T) {
	f := setupPlatform(t)
	clinicID, admin := f.onboard("alpha", "starter") // starter: 4 users
	otherID, _ := f.onboard("beta", "starter")
	nurse := f.roleID(&clinicID, "nurse")
	create := func(n int, role int64) string {
		return fmt.Sprintf(`{"name":"Staff","email":"staff%d@alpha.test","password":"Password@123","role_ids":[%d]}`, n, role)
	}
	var last object
	for n := range 3 {
		last = f.call(admin, "POST", "/users", create(n, nurse), 201)
	}
	f.fail(admin, "POST", "/users", create(9, nurse), 409, "PLAN_LIMIT_REACHED")
	f.call(admin, "DELETE", fmt.Sprintf("/users/%d", id(last)), "", 200)
	f.fail(admin, "POST", "/users", create(9, f.roleID(&otherID, "nurse")), 422, "VALIDATION_ERROR")

	// Another clinic's users and roles do not exist for this clinic.
	others := f.list(f.sss, fmt.Sprintf("/platform/users?clinic_id=%d", otherID))
	f.fail(admin, "GET", fmt.Sprintf("/users/%d", id(others[0])), "", 404, "NOT_FOUND")
	f.fail(admin, "GET", fmt.Sprintf("/roles/%d", f.roleID(&otherID, "nurse")), "", 404, "NOT_FOUND")
	f.fail(admin, "GET", "/platform/users", "", 403, "FORBIDDEN")
	if n := len(f.list(admin, "/roles")); n != 4 {
		t.Fatalf("roles = %d, want the 4 default ones", n)
	}
}

func TestPlans(t *testing.T) {
	f := setupPlatform(t)
	body := `{"code":"basic","name":"Basic","price":1999.50,"validity_months":6,"max_doctors":2,"max_users":5,"features":{"online_booking":true}}`
	p := f.call(f.sss, "POST", "/platform/subscription-plans", body, 201)
	if p["price"] != 1999.5 || p["features"].(object)["online_booking"] != true {
		t.Fatalf("plan: %v", p)
	}
	path := fmt.Sprintf("/platform/subscription-plans/%d", id(p))
	f.call(f.sss, "PUT", path, `{"name":"Basic+","price":2499,"validity_months":6}`, 200)
	f.fail(f.sss, "PUT", path, `{"code":"other","name":"Basic+","price":2499,"validity_months":6}`, 422, "VALIDATION_ERROR")
	f.fail(f.sss, "POST", "/platform/subscription-plans", body, 409, "CONFLICT")
	f.fail(f.sss, "POST", "/platform/subscription-plans", `{"code":"x1","name":"X","price":1.999,"validity_months":0}`, 422, "VALIDATION_ERROR")
	f.call(f.sss, "DELETE", path, "", 200)

	f.onboard("alpha", "pro")
	f.fail(f.sss, "DELETE", fmt.Sprintf("/platform/subscription-plans/%d", f.planID("pro")), "", 409, "CONFLICT")
}

func TestSubscriptions(t *testing.T) {
	f := setupPlatform(t)
	clinicID, admin := f.onboard("alpha", "pro")
	path := fmt.Sprintf("/platform/clinics/%d/subscriptions", clinicID)
	subs := f.list(f.sss, path)
	if len(subs) != 1 || subs[0]["is_current"] != true {
		t.Fatalf("subscriptions after onboarding: %v", subs)
	}
	first := fmt.Sprintf("/platform/subscriptions/%d", id(subs[0]))
	today := format.Date(format.Today(format.PlatformTZ))
	assign := fmt.Sprintf(`{"subscription_plan_id":%d,"valid_from":"%s"}`, f.planID("starter"), today)

	f.call(admin, "GET", "/clinic/settings", "", 200)
	if cur := f.call(admin, "GET", "/clinic/subscription", "", 200); cur["usage"].(object)["users"] != 1.0 {
		t.Fatalf("usage: %v", cur)
	}
	f.fail(f.sss, "POST", path, assign, 409, "CONFLICT") // overlaps
	f.fail(f.sss, "PATCH", first, `{"valid_till":"01-01-2020"}`, 422, "VALIDATION_ERROR")
	f.call(f.sss, "PATCH", first, `{"auto_renew":true}`, 200)

	// Without a plan clinic data answers 402, billing pages still work.
	f.call(f.sss, "POST", first+"/cancel", "", 200)
	f.fail(f.sss, "POST", first+"/cancel", "", 409, "CONFLICT")
	f.fail(admin, "GET", "/clinic/settings", "", 402, "SUBSCRIPTION_EXPIRED")
	f.call(admin, "GET", "/clinic/subscription", "", 200)

	sub := f.call(f.sss, "POST", path, assign, 201)
	if sub["is_current"] != true {
		t.Fatalf("new subscription is not current: %v", sub)
	}
	f.call(admin, "GET", "/clinic/settings", "", 200)
	detail := f.call(f.sss, "GET", fmt.Sprintf("/platform/subscriptions/%d", id(sub)), "", 200)
	if len(detail["invoices"].([]any)) != 1 {
		t.Fatalf("no invoice raised: %v", detail)
	}
	if n := len(f.list(f.sss, "/platform/subscriptions?expiring_in_days=30")); n != 0 {
		t.Fatalf("expiring in 30 days = %d, want 0", n)
	}
	if n := len(f.list(f.sss, "/platform/subscriptions?expiring_in_days=400")); n != 1 {
		t.Fatalf("expiring in 400 days = %d, want 1", n)
	}
}

func TestExpiryJob(t *testing.T) {
	f := setupPlatform(t)
	clinicID, _ := f.onboard("alpha", "pro")
	path := fmt.Sprintf("/platform/clinics/%d/subscriptions", clinicID)
	f.call(f.sss, "POST", fmt.Sprintf("/platform/subscriptions/%d/cancel", id(f.list(f.sss, path)[0])), "", 200)
	f.call(f.sss, "POST", path, fmt.Sprintf(`{"subscription_plan_id":%d,"valid_from":"01-01-2025"}`, f.planID("starter")), 201)

	n, err := f.deps.Billing.ExpireDue(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("expired %d, %v; want 1", n, err)
	}
	if n := len(f.list(f.sss, path+"?status=expired")); n != 1 {
		t.Fatalf("expired rows = %d", n)
	}
	if n, err = f.deps.Billing.ExpireDue(context.Background()); err != nil || n != 0 {
		t.Fatalf("second run expired %d, %v; want 0", n, err)
	}
}

func TestInvoicesAndPayments(t *testing.T) {
	f := setupPlatform(t)
	clinicID, admin := f.onboard("alpha", "pro") // 11999.00 incl. GST
	inv := f.list(f.sss, fmt.Sprintf("/platform/invoices?clinic_id=%d", clinicID))[0]
	if inv["subtotal"] != 10168.64 || inv["tax_amount"] != 1830.36 || inv["balance"] != 11999.0 || inv["status"] != "issued" {
		t.Fatalf("invoice: %v", inv)
	}
	path := fmt.Sprintf("/platform/invoices/%d", id(inv))

	// Part payment, too much, the rest, refund.
	pay := f.call(f.sss, "POST", path+"/payments", `{"amount":5000,"payment_mode":"upi","gateway_ref":"UTR1"}`, 201)
	if got := f.call(f.sss, "GET", path, "", 200); got["status"] != "partially_paid" || got["balance"] != 6999.0 {
		t.Fatalf("after part payment: %v", got)
	}
	f.fail(f.sss, "POST", path+"/payments", `{"amount":7000,"payment_mode":"upi"}`, 422, "VALIDATION_ERROR")
	f.fail(f.sss, "POST", path+"/payments", `{"amount":1,"payment_mode":"upi","gateway_ref":"UTR1"}`, 422, "VALIDATION_ERROR")
	f.fail(f.sss, "POST", path+"/void", "", 409, "CONFLICT")
	f.call(f.sss, "POST", path+"/payments", `{"amount":6999,"payment_mode":"cash"}`, 201)
	if got := f.call(f.sss, "GET", path, "", 200); got["status"] != "paid" || got["paid_at"] == nil {
		t.Fatalf("after full payment: %v", got)
	}
	status := fmt.Sprintf("/platform/payments/%d/status", id(pay))
	f.fail(f.sss, "PATCH", status, `{"payment_status":"refunded"}`, 422, "VALIDATION_ERROR") // no reason
	f.call(f.sss, "PATCH", status, `{"payment_status":"refunded","reason":"duplicate"}`, 200)
	if got := f.call(f.sss, "GET", path, "", 200); got["status"] != "partially_paid" || got["amount_paid"] != 6999.0 {
		t.Fatalf("after refund: %v", got)
	}
	day := format.Date(format.Today(format.PlatformTZ))
	if n := len(f.list(f.sss, "/platform/payments?payment_status=success&from="+day+"&to="+day)); n != 1 {
		t.Fatalf("successful payments today = %d, want 1", n)
	}

	// Drafts: hidden from the clinic, editable until issued.
	draft := f.call(f.sss, "POST", "/platform/invoices", fmt.Sprintf(
		`{"clinic_subscription_id":%d,"subtotal":100,"tax_amount":18,"due_date":"31-12-2030","note":"Correction"}`, int64(inv["clinic_subscription_id"].(float64))), 201)
	dpath := fmt.Sprintf("/platform/invoices/%d", id(draft))
	own := fmt.Sprintf("/clinic/invoices/%d", id(draft))
	f.fail(admin, "GET", own, "", 404, "NOT_FOUND")
	f.call(f.sss, "PUT", dpath, `{"subtotal":200,"tax_amount":36,"due_date":"31-12-2030"}`, 200)
	f.call(f.sss, "POST", dpath+"/issue", "", 200)
	f.fail(f.sss, "PUT", dpath, `{"subtotal":1,"tax_amount":0,"due_date":"31-12-2030"}`, 409, "CONFLICT")
	if got := f.call(admin, "GET", own, "", 200); got["total_amount"] != 236.0 {
		t.Fatalf("clinic sees: %v", got)
	}
	f.call(f.sss, "POST", dpath+"/void", "", 200)

	req := httptest.NewRequest("GET", "/api/v1"+own+"/pdf", nil)
	req.Header.Set("Authorization", admin)
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "application/pdf" || !strings.HasPrefix(rec.Body.String(), "%PDF-") {
		t.Fatalf("pdf: %d %s", rec.Code, rec.Header())
	}

	_, other := f.onboard("beta", "starter")
	f.fail(other, "GET", fmt.Sprintf("/clinic/invoices/%d", id(inv)), "", 404, "NOT_FOUND")
}

func TestPaymentWebhook(t *testing.T) {
	f := setupPlatform(t)
	clinicID, _ := f.onboard("alpha", "starter")
	inv := f.list(f.sss, fmt.Sprintf("/platform/invoices?clinic_id=%d", clinicID))[0]
	send := func(gateway, body, secret string) (int, object) {
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte(body))
		req := httptest.NewRequest("POST", "/api/v1/webhooks/payments/"+gateway, strings.NewReader(body))
		req.Header.Set("X-Signature", hex.EncodeToString(mac.Sum(nil)))
		rec := httptest.NewRecorder()
		f.h.ServeHTTP(rec, req)
		var resp struct{ Data object }
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		return rec.Code, resp.Data
	}
	body := fmt.Sprintf(`{"invoice_number":"%s","amount":4999,"payment_mode":"card","payment_status":"success","gateway_ref":"pay_1"}`, inv["invoice_number"])

	if code, _ := send("testpay", body, "wrong secret"); code != 401 {
		t.Fatalf("bad signature: %d", code)
	}
	if code, _ := send("unknown", body, testutil.WebhookSecret); code != 404 {
		t.Fatalf("unknown gateway: %d", code)
	}
	code, first := send("testpay", body, testutil.WebhookSecret)
	if code != 200 {
		t.Fatalf("webhook: %d", code)
	}
	if code, again := send("testpay", body, testutil.WebhookSecret); code != 200 || again["id"] != first["id"] {
		t.Fatalf("repeat: %d %v", code, again)
	}
	got := f.call(f.sss, "GET", fmt.Sprintf("/platform/invoices/%d", id(inv)), "", 200)
	if got["status"] != "paid" || len(got["payments"].([]any)) != 1 {
		t.Fatalf("invoice after webhook: %v", got)
	}
}

func TestPlatformPermissionRequired(t *testing.T) {
	f := setupPlatform(t)
	none := testutil.Bearer(t, f.cfg, testutil.CreateUser(t, f.db, nil, "No Permissions"))
	for _, path := range []string{
		"/permissions", "/platform/users", "/platform/roles", "/platform/subscription-plans",
		"/platform/subscriptions", "/platform/invoices", "/platform/payments",
	} {
		f.fail(none, "GET", path, "", 403, "FORBIDDEN")
	}
}
