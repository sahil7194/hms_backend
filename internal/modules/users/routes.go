// Package users is A2 – user management: /users (own clinic) and /platform/users (SSS).
// Both paths share one service, see Scope.
package users

import (
	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/middleware"
	"hms_backend/internal/core/perm"
	"hms_backend/internal/core/router"
)

// RegisterPlatform mounts /platform/users.
func RegisterPlatform(r *router.Router, svc *Service) {
	register(r, svc, perm.PlatformUserView, perm.PlatformUserCreate, perm.PlatformUserUpdate, perm.PlatformUserDelete)
}

// RegisterClinic mounts /users on the tenant group.
func RegisterClinic(r *router.Router, svc *Service) {
	register(r, svc, perm.UserView, perm.UserCreate, perm.UserUpdate, perm.UserDelete)
}

func register(r *router.Router, svc *Service, view, create, update, del string) {
	c := &Controller{svc: svc}
	r.Handle("GET /users", httpx.H(c.Index), middleware.Require(view))
	r.Handle("POST /users", httpx.H(c.Store), middleware.Require(create))
	r.Handle("GET /users/{id}", httpx.H(c.Show), middleware.Require(view))
	r.Handle("PUT /users/{id}", httpx.H(c.Update), middleware.Require(update))
	r.Handle("PATCH /users/{id}/status", httpx.H(c.ChangeStatus), middleware.Require(update))
	r.Handle("DELETE /users/{id}", httpx.H(c.Destroy), middleware.Require(del))
	r.Handle("GET /users/{id}/roles", httpx.H(c.ShowRoles), middleware.Require(view))
	r.Handle("PUT /users/{id}/roles", httpx.H(c.UpdateRoles), middleware.Require(update))
	r.Handle("GET /users/{id}/sessions", httpx.H(c.Sessions), middleware.Require(update))
	r.Handle("DELETE /users/{id}/sessions", httpx.H(c.RevokeSessions), middleware.Require(update))
	r.Handle("POST /users/{id}/send-reset-link", httpx.H(c.SendResetLink), middleware.Require(update))
}
