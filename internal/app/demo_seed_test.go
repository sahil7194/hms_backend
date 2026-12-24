package app_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"hms_backend/internal/seed"
)

// The three platform demo accounts sign in, see the seeded data and are held to their role.
func TestDemoPlatformAccounts(t *testing.T) {
	f := setupPlatform(t)
	run := func() {
		t.Helper()
		if err := seed.Demo(context.Background(), f.cfg.DB, f.db, time.Now().UTC(), t.Logf); err != nil {
			t.Fatal(err)
		}
	}
	run()
	login := func(email, password string) string {
		t.Helper()
		data := f.call("", "POST", "/auth/login", fmt.Sprintf(`{"login":"%s","password":"%s"}`, email, password), 200)
		return "Bearer " + data["access_token"].(string)
	}
	admin := login("admin@platform.test", "Platform@123")
	support := login("support@platform.test", "Support@123")
	finance := login("finance@platform.test", "Finance@123")

	check := func() {
		t.Helper()
		for path, want := range map[string]int{
			"/platform/clinics":                                   2,
			"/platform/clinics?status=suspended":                  1,
			"/platform/subscriptions":                             4,
			"/platform/subscriptions?status=active":               1,
			"/platform/subscriptions?status=cancelled":            1,
			"/platform/invoices?status=draft":                     1,
			"/platform/invoices?status=void":                      1,
			"/platform/invoices?status=partially_paid":            1,
			"/platform/invoices?status=paid":                      3,
			"/platform/invoices?overdue=true":                     1,
			"/platform/payments":                                  6,
			"/platform/payments?payment_status=refunded":          1,
			"/platform/payments?payment_status=pending":           1,
			"/platform/users?scope=platform&search=platform.test": 4,
		} {
			if got := len(f.list(admin, path)); got != want {
				t.Errorf("%s: %d rows, want %d", path, got, want)
			}
		}
	}
	check()
	run() // a second run changes nothing
	check()

	plan := `{"code":"mini","name":"Mini","price":999,"validity_months":1}`
	for _, path := range []string{"/platform/clinics", "/platform/subscription-plans", "/platform/invoices", "/platform/users"} {
		f.list(support, path)
	}
	f.fail(support, "POST", "/platform/subscription-plans", plan, 403, "FORBIDDEN")
	f.fail(finance, "GET", "/platform/users", "", 403, "FORBIDDEN")
	f.call(finance, "POST", "/platform/subscription-plans", plan, 201)

	pending := f.list(finance, "/platform/payments?payment_status=pending")[0]
	f.call(finance, "PATCH", fmt.Sprintf("/platform/payments/%d/status", id(pending)), `{"payment_status":"success"}`, 200)
}
