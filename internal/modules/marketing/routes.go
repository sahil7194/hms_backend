package marketing

import (
	"crypto/subtle"
	"net/http"

	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/middleware"
	"hms_backend/internal/core/perm"
	"hms_backend/internal/core/router"
)

// RegisterPlatform mounts the SSS routes on the /platform group.
func RegisterPlatform(r *router.Router, svc *Service) {
	c := &Controller{svc: svc}

	r.Handle("GET /leads", httpx.H(c.Leads), middleware.Require(perm.PlatformLeadView))
	r.Handle("GET /leads/summary", httpx.H(c.LeadSummary), middleware.Require(perm.PlatformLeadView))
	r.Handle("GET /leads/{id}", httpx.H(c.Lead), middleware.Require(perm.PlatformLeadView))
	r.Handle("PATCH /leads/{id}/status", httpx.H(c.SetLeadStatus), middleware.Require(perm.PlatformLeadUpdate))
	r.Handle("PUT /leads/{id}/campaign", httpx.H(c.SetLeadCampaign), middleware.Require(perm.PlatformLeadUpdate))

	r.Handle("GET /campaigns", httpx.H(c.Campaigns), middleware.Require(perm.PlatformCampaignView))
	r.Handle("POST /campaigns", httpx.H(c.CreateCampaign), middleware.Require(perm.PlatformCampaignCreate))
	r.Handle("GET /campaigns/summary", httpx.H(c.CampaignSummary), middleware.Require(perm.PlatformCampaignView))
	r.Handle("GET /campaigns/{id}", httpx.H(c.Campaign), middleware.Require(perm.PlatformCampaignView))
	r.Handle("PUT /campaigns/{id}", httpx.H(c.UpdateCampaign), middleware.Require(perm.PlatformCampaignUpdate))
	r.Handle("PATCH /campaigns/{id}/status", httpx.H(c.SetCampaignStatus), middleware.Require(perm.PlatformCampaignUpdate))
}

// RegisterWebsite mounts what the marketing website's server calls. The website checks reCAPTCHA first,
// so the shared key keeps everyone else from posting leads around it.
func RegisterWebsite(v1 *router.Router, svc *Service, key string) {
	c := &Controller{svc: svc}
	r := v1.Group("/website", websiteKey(key))
	r.Handle("POST /leads", httpx.H(c.CreateLead))
	r.Handle("POST /subscribers", httpx.H(c.Subscribe))
	r.Handle("POST /campaigns/{slug}/open", httpx.H(c.OpenLink))
}

func websiteKey(key string) router.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if key == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Website-Key")), []byte(key)) != 1 {
				httpx.WriteError(w, r, httpx.Unauthenticated("missing or wrong website key"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
