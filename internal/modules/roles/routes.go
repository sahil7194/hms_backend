// Package roles is A3 – permissions and roles: /permissions, /roles (own clinic)
// and /platform/roles (SSS). Both role paths share one service, see Scope.
package roles

import (
	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/middleware"
	"hms_backend/internal/core/perm"
	"hms_backend/internal/core/router"
)

// RegisterPermissions mounts GET /permissions, open to clinic and platform users.
func RegisterPermissions(authed *router.Router, svc *Service) {
	c := &Controller{svc: svc}
	authed.Handle("GET /permissions", httpx.H(c.Permissions))
}

// RegisterPlatform mounts /platform/roles.
func RegisterPlatform(r *router.Router, svc *Service) {
	register(r, svc, perm.PlatformRoleView, perm.PlatformRoleCreate, perm.PlatformRoleUpdate, perm.PlatformRoleDelete)
}

// RegisterClinic mounts /roles on the tenant group.
func RegisterClinic(r *router.Router, svc *Service) {
	register(r, svc, perm.RoleView, perm.RoleCreate, perm.RoleUpdate, perm.RoleDelete)
}

func register(r *router.Router, svc *Service, view, create, update, del string) {
	c := &Controller{svc: svc}
	r.Handle("GET /roles", httpx.H(c.Index), middleware.Require(view))
	r.Handle("POST /roles", httpx.H(c.Store), middleware.Require(create))
	r.Handle("GET /roles/{id}", httpx.H(c.Show), middleware.Require(view))
	r.Handle("PUT /roles/{id}", httpx.H(c.Update), middleware.Require(update))
	r.Handle("DELETE /roles/{id}", httpx.H(c.Destroy), middleware.Require(del))
	r.Handle("GET /roles/{id}/permissions", httpx.H(c.ShowPermissions), middleware.Require(view))
	r.Handle("PUT /roles/{id}/permissions", httpx.H(c.UpdatePermissions), middleware.Require(update))
	r.Handle("GET /roles/{id}/users", httpx.H(c.Users), middleware.Require(view))
}
