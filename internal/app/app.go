// Package app wires config, database and modules into one http.Handler.
package app

import (
	"context"
	"net/http"
	"time"

	"hms_backend/internal/config"
	coreauth "hms_backend/internal/core/auth"
	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/mail"
	mw "hms_backend/internal/core/middleware"
	"hms_backend/internal/core/router"
	"hms_backend/internal/database"
	"hms_backend/internal/modules/auth"
	"hms_backend/internal/modules/billing"
	"hms_backend/internal/modules/clinic/appointments"
	"hms_backend/internal/modules/clinic/consultations"
	"hms_backend/internal/modules/clinic/doctors"
	"hms_backend/internal/modules/clinic/medicines"
	"hms_backend/internal/modules/clinic/patients"
	"hms_backend/internal/modules/clinic/queue"
	"hms_backend/internal/modules/clinic/settings"
	"hms_backend/internal/modules/marketing"
	"hms_backend/internal/modules/platform/clinics"
	"hms_backend/internal/modules/roles"
	"hms_backend/internal/modules/users"
	"hms_backend/internal/store/publicdb"
)

// Deps is what modules may use. Build it once in main (or in tests).
type Deps struct {
	Cfg    config.Config
	DB     *database.DB
	Public *publicdb.Queries
	JWT    *coreauth.JWTManager
	Mailer mail.Sender

	Billing *billing.Service // also runs the expiry job, see cmd/api
}

func NewDeps(cfg config.Config, db *database.DB) *Deps {
	public := publicdb.New(db.DB)
	return &Deps{
		Cfg:    cfg,
		DB:     db,
		Public: public,
		JWT:    coreauth.NewJWTManager(cfg.Auth.JWTSecret, cfg.App.Name, cfg.Auth.AccessTokenTTL),
		Mailer: mail.LogSender{},

		Billing: billing.NewService(db, public, cfg.PaymentWebhookSecrets),
	}
}

// Handler builds the router. Route groups follow api_contract_v2 §0.1:
//
//	/api/v1/auth/*      public + authenticated            (Part A1)
//	/api/v1/...         authenticated (users, roles)      (Part A2–A3)
//	/api/v1/platform/*  SSS users only                    (Part B)
//	/api/v1/...         clinic users, tenant-scoped       (Part C)
//	/api/v1/webhooks/*  gateway signature, no JWT
//	/api/v1/website/*   the marketing website's server, X-Website-Key, no JWT
func Handler(d *Deps) http.Handler {
	r := router.New()
	r.Handle("GET /up", health(d.DB))

	v1 := r.Group("/api/v1")
	authed := v1.Group("", mw.Authenticate(d.JWT))

	clinicSvc := clinics.NewService(d.Cfg.DB, d.DB, d.Public)

	// Part A – auth & access.
	authSvc := auth.NewService(d.Cfg, d.DB, d.Public, d.JWT, d.Mailer)
	userSvc := users.NewService(d.DB, d.Public, authSvc)
	roleSvc := roles.NewService(d.DB, d.Public)
	auth.Register(v1, authed, authSvc)
	roles.RegisterPermissions(authed, roleSvc)

	// Part B – platform.
	platform := authed.Group("/platform", mw.PlatformOnly)
	clinics.RegisterPlatform(platform, clinicSvc)
	users.RegisterPlatform(platform, userSvc)
	roles.RegisterPlatform(platform, roleSvc)
	billing.RegisterPlatform(platform, d.Billing)
	billing.RegisterWebhooks(v1, d.Billing)
	marketingSvc := marketing.NewService(d.Public)
	marketing.RegisterPlatform(platform, marketingSvc)
	marketing.RegisterWebsite(v1, marketingSvc, d.Cfg.WebsiteAPIKey)

	// Clinic users on their own clinic's public data; works without a valid plan.
	clinic := authed.Group("", mw.Tenant(d.Public))
	clinics.RegisterClinic(clinic, clinicSvc)
	users.RegisterClinic(clinic, userSvc)
	roles.RegisterClinic(clinic, roleSvc)
	billing.RegisterClinic(clinic, d.Billing)

	// Part C – clinic (tenant) data; needs a valid plan (402 otherwise).
	care := clinic.Group("", mw.Subscribed(d.Public))
	settings.Register(care, d.DB)
	doctors.Register(care, d.DB)
	patients.Register(care, d.DB)
	appointments.Register(care, d.DB)
	queue.Register(care, d.DB)
	consultations.Register(care, d.DB)
	medicines.Register(care, d.DB)

	// Unknown /api routes get the JSON envelope, not net/http's text 404.
	r.Handle("GET /api/", notFound)
	r.Handle("POST /api/", notFound)
	r.Handle("PUT /api/", notFound)
	r.Handle("PATCH /api/", notFound)
	r.Handle("DELETE /api/", notFound)

	return router.Chain(r,
		mw.Recover,
		mw.RequestLog,
		mw.CORS(d.Cfg.App.CORSAllowedOrigins, d.Cfg.App.IsLocal()),
	)
}

func notFound(w http.ResponseWriter, r *http.Request) {
	httpx.WriteError(w, r, httpx.NotFound("route not found"))
}

func health(db *database.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := db.PingContext(ctx); err != nil {
			httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "down", "database": db.Driver})
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"status": "ok", "database": db.Driver})
	}
}
