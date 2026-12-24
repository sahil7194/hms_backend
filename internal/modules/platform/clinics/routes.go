// Package clinics is B1 – clinic onboarding and management (/api/v1/platform/clinics)
// and the clinic's own profile (/api/v1/clinic/profile).
package clinics

import (
	"errors"

	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/middleware"
	"hms_backend/internal/core/perm"
	"hms_backend/internal/core/router"
)

// RegisterPlatform mounts the SSS routes on the /platform group.
func RegisterPlatform(r *router.Router, svc *Service) {
	c := &Controller{svc: svc}
	r.Handle("GET /clinics", c.Index, middleware.Require(perm.PlatformClinicView))
	r.Handle("POST /clinics", c.Store, middleware.Require(perm.PlatformClinicCreate))
	r.Handle("GET /clinics/{id}", c.Show, middleware.Require(perm.PlatformClinicView))
	r.Handle("PUT /clinics/{id}", c.Update, middleware.Require(perm.PlatformClinicUpdate))
	r.Handle("PATCH /clinics/{id}/status", c.ChangeStatus, middleware.Require(perm.PlatformClinicUpdate))
	r.Handle("POST /clinics/{id}/retry-provisioning", c.RetryProvisioning, middleware.Require(perm.PlatformClinicCreate))
	r.Handle("DELETE /clinics/{id}", c.Destroy, middleware.Require(perm.PlatformClinicDelete))
	r.Handle("GET /clinics/{id}/users", c.Users, middleware.Require(perm.PlatformUserView))
}

// RegisterClinic mounts /clinic/profile on the tenant group.
func RegisterClinic(r *router.Router, svc *Service) {
	c := &Controller{svc: svc}
	r.Handle("GET /clinic/profile", c.ShowProfile, middleware.Require(perm.SettingsView))
	r.Handle("PUT /clinic/profile", c.UpdateProfile, middleware.Require(perm.SettingsUpdate))
}

func asAPIError(err error, target **httpx.Error) bool { return errors.As(err, target) }
