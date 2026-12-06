package app_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"hms_backend/internal/app"
	"hms_backend/internal/core/perm"
	"hms_backend/internal/store/publicdb"
	"hms_backend/internal/testutil"
)

type fixture struct {
	h      http.Handler
	admin  string // clinic user with settings.view + settings.update
	viewer string // clinic user with settings.view only
	sss    string // platform user
}

func setup(t *testing.T) fixture {
	t.Helper()
	cfg := testutil.Config(t)
	db := testutil.NewDB(t, cfg.DB)
	clinic := testutil.CreateClinic(t, cfg.DB, db, publicdb.ClinicStatusActive)

	admin := testutil.CreateUser(t, db, &clinic.ID, "Admin User")
	viewer := testutil.CreateUser(t, db, &clinic.ID, "Front Desk")
	sss := testutil.CreateUser(t, db, nil, "Platform Admin")

	return fixture{
		h:      app.Handler(app.NewDeps(cfg, db)),
		admin:  testutil.Bearer(t, cfg, admin, perm.SettingsView, perm.SettingsUpdate),
		viewer: testutil.Bearer(t, cfg, viewer, perm.SettingsView),
		sss:    testutil.Bearer(t, cfg, sss, perm.SettingsView, perm.SettingsUpdate),
	}
}

func TestHealth(t *testing.T) {
	f := setup(t)
	rec, _ := testutil.Do(t, f.h, "GET", "/up", "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
}

func TestUnknownRouteIsJSON404(t *testing.T) {
	f := setup(t)
	rec, resp := testutil.Do(t, f.h, "GET", "/api/v1/nope", "", f.admin)
	if rec.Code != http.StatusNotFound || resp.ErrorCode != "NOT_FOUND" {
		t.Fatalf("got %d %q", rec.Code, resp.ErrorCode)
	}
}

func TestSettingsGates(t *testing.T) {
	f := setup(t)
	cases := []struct {
		name, method, authz, body string
		status                    int
		code                      string
	}{
		{"no token", "GET", "", "", 401, "UNAUTHENTICATED"},
		{"bad token", "GET", "Bearer nope", "", 401, "UNAUTHENTICATED"},
		{"platform user on clinic route", "GET", f.sss, "", 403, "FORBIDDEN"},
		{"missing update permission", "PUT", f.viewer, `{}`, 403, "FORBIDDEN"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec, resp := testutil.Do(t, f.h, tc.method, "/api/v1/clinic/settings", tc.body, tc.authz)
			if rec.Code != tc.status || resp.ErrorCode != tc.code || resp.Success {
				t.Fatalf("got %d %q, want %d %q (body %s)", rec.Code, resp.ErrorCode, tc.status, tc.code, rec.Body)
			}
		})
	}
}

func TestSuspendedClinicIsBlocked(t *testing.T) {
	cfg := testutil.Config(t)
	db := testutil.NewDB(t, cfg.DB)
	clinic := testutil.CreateClinic(t, cfg.DB, db, publicdb.ClinicStatusSuspended)
	u := testutil.CreateUser(t, db, &clinic.ID, "Admin")
	h := app.Handler(app.NewDeps(cfg, db))

	rec, resp := testutil.Do(t, h, "GET", "/api/v1/clinic/settings", "", testutil.Bearer(t, cfg, u, perm.SettingsView))
	if rec.Code != http.StatusForbidden || resp.ErrorCode != "CLINIC_SUSPENDED" {
		t.Fatalf("got %d %q", rec.Code, resp.ErrorCode)
	}
}

func TestSettingsShowAndUpdate(t *testing.T) {
	f := setup(t)

	rec, resp := testutil.Do(t, f.h, "GET", "/api/v1/clinic/settings", "", f.viewer)
	if rec.Code != http.StatusOK || !resp.Success {
		t.Fatalf("show: %d %s", rec.Code, rec.Body)
	}
	var got map[string]any
	_ = json.Unmarshal(resp.Data, &got)
	if got["patient_code_prefix"] != "P-" || got["token_reset"] != "daily_per_doctor" || got["updated_by"] != nil {
		t.Fatalf("defaults: %v", got)
	}

	body := `{"patient_code_prefix":"SC-","default_slot_minutes":20,"token_reset":"daily_clinic",
	          "allow_online_booking":true,"prescription_header":"Sunrise Clinic","prescription_footer":null}`
	rec, resp = testutil.Do(t, f.h, "PUT", "/api/v1/clinic/settings", body, f.admin)
	if rec.Code != http.StatusOK {
		t.Fatalf("update: %d %s", rec.Code, rec.Body)
	}
	got = nil
	_ = json.Unmarshal(resp.Data, &got)
	if got["patient_code_prefix"] != "SC-" || got["default_slot_minutes"] != float64(20) ||
		got["allow_online_booking"] != true || got["prescription_footer"] != nil {
		t.Fatalf("updated: %v", got)
	}
	by, _ := got["updated_by"].(map[string]any)
	if by["name"] != "Admin User" {
		t.Fatalf("updated_by = %v", got["updated_by"])
	}
	if ts, _ := got["updated_at"].(string); len(ts) != len("2006-01-02T15:04:05") {
		t.Fatalf("updated_at format: %q", ts)
	}
}

func TestSettingsValidation(t *testing.T) {
	f := setup(t)
	cases := []struct {
		name, body string
		status     int
		fields     []string
	}{
		{"empty body", ``, 400, nil},
		{"bad json", `{`, 400, nil},
		{"missing fields", `{}`, 422, []string{"patient_code_prefix", "default_slot_minutes", "token_reset", "allow_online_booking"}},
		{"bad values", `{"patient_code_prefix":"ABCDEFGHIJK","default_slot_minutes":1,"token_reset":"weekly","allow_online_booking":false}`,
			422, []string{"patient_code_prefix", "default_slot_minutes", "token_reset"}},
		{"wrong type", `{"default_slot_minutes":"ten"}`, 422, []string{"default_slot_minutes"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec, resp := testutil.Do(t, f.h, "PUT", "/api/v1/clinic/settings", tc.body, f.admin)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tc.status, rec.Body)
			}
			for _, field := range tc.fields {
				if len(resp.Errors[field]) == 0 {
					t.Errorf("no error for %s: %v", field, resp.Errors)
				}
			}
		})
	}
}
