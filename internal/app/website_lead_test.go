package app_test

import (
	"fmt"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"hms_backend/internal/app"
	"hms_backend/internal/core/format"
)

const websiteKey = "test-website-key-of-at-least-32-chars"

// sendLead posts a contact message as the website's server does; extra is more JSON fields. It returns the saved lead.
func (f *platformFixture) sendLead(extra string) object {
	f.t.Helper()
	body := `{"name":"Meera Joshi","organisation":"Joshi Clinic","email":"meera@example.com","phone":"+919876511223","role":"Doctor","topic":"Pricing","message":"Hello"` + extra + `}`
	req := httptest.NewRequest("POST", "/api/v1/website/leads", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Website-Key", websiteKey)
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	if rec.Code != 201 {
		f.t.Fatalf("POST /website/leads: %d: %s", rec.Code, rec.Body)
	}
	return f.list(f.sss, "/platform/leads")[0]
}

// wantLead checks the given fields of a lead.
func wantLead(t *testing.T, got, fields object) {
	t.Helper()
	for k, v := range fields {
		if got[k] != v {
			t.Errorf("%s = %v, want %v", k, got[k], v)
		}
	}
}

func TestWebsiteLeadPlanAndMetadata(t *testing.T) {
	f := setupPlatform(t)
	f.cfg.WebsiteAPIKey = websiteKey
	f.h = app.Handler(app.NewDeps(f.cfg, f.db))
	f.call(f.sss, "POST", "/platform/campaigns", fmt.Sprintf(`{"name":"SEO","slug":"seo","landing_path":"/pricing","utm_source":"web","utm_medium":"seo","utm_campaign":"new","starts_on":%q}`,
		format.Date(format.Today(format.PlatformTZ))), 201)

	tags := `"utm_source":"web","utm_medium":"SEO","utm_campaign":"new"`
	lead := f.sendLead(`,` + tags + `,"plan":"clinic","plan_users":3,"metadata":{` + tags + `,"utm_term":"bad<tag>","landing_page":"/pricing"}`)
	wantLead(t, lead, object{"plan": "clinic", "plan_users": 3.0, "utm_source": "web"})
	if c, ok := lead["campaign"].(object); !ok || c["slug"] != "seo" {
		t.Errorf("campaign = %v, want seo", lead["campaign"])
	}
	meta := object{"utm_source": "web", "utm_medium": "seo", "utm_campaign": "new", "landing_page": "/pricing"}
	if !reflect.DeepEqual(lead["metadata"], meta) {
		t.Errorf("metadata = %v, want %v", lead["metadata"], meta)
	}

	// Staff correct the campaign; what the link carried stays.
	path := fmt.Sprintf("/platform/leads/%d", id(lead))
	got := f.call(f.sss, "PUT", path+"/campaign", `{"campaign_slug":null,"utm_source":null}`, 200)
	if got["campaign"] != nil || !reflect.DeepEqual(got["metadata"], meta) {
		t.Errorf("after correction: %v", got)
	}

	// None of it is required, and bad values never lose the message.
	none := object{"plan": nil, "plan_users": nil, "metadata": nil, "campaign": nil}
	wantLead(t, f.sendLead(""), none)
	wantLead(t, f.sendLead(`,"plan":"<b>","plan_users":3,"metadata":{"utm_source":" ","landing_page":"https://evil.example"}`), none)
	wantLead(t, f.sendLead(`,"plan":"starter","plan_users":0`), object{"plan": "starter", "plan_users": nil})
}

func TestWebsiteSubscribers(t *testing.T) {
	f := setupPlatform(t)
	f.cfg.WebsiteAPIKey = websiteKey
	f.h = app.Handler(app.NewDeps(f.cfg, f.db))
	post := func(key, email string, want int) {
		t.Helper()
		req := httptest.NewRequest("POST", "/api/v1/website/subscribers", strings.NewReader(fmt.Sprintf(`{"email":%q}`, email)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Website-Key", key)
		rec := httptest.NewRecorder()
		f.h.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Errorf("subscribe %q: %d, want %d: %s", email, rec.Code, want, rec.Body)
		}
	}
	post("wrong", "meera@example.com", 401)
	post(websiteKey, "", 422)
	post(websiteKey, "not-an-email", 422)
	post(websiteKey, " Meera@Example.com ", 201)
	post(websiteKey, "meera@example.com", 201) // twice is fine, and saved once

	var count int
	var email string
	if err := f.db.QueryRow(`SELECT COUNT(*), MAX(email) FROM newsletter_subscribers`).Scan(&count, &email); err != nil {
		t.Fatal(err)
	}
	if count != 1 || email != "meera@example.com" {
		t.Errorf("saved %d, %q; want one meera@example.com", count, email)
	}
}
