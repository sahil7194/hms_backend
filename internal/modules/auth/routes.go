// Package auth is A1 – login, tokens, sessions and passwords (/api/v1/auth).
package auth

import (
	"hms_backend/internal/core/router"
)

// Register mounts the routes: public ones on v1, the rest on authed (behind Authenticate).
func Register(v1, authed *router.Router, svc *Service) {
	c := &Controller{svc: svc}

	v1.Handle("POST /auth/login", c.Login)
	v1.Handle("POST /auth/refresh", c.Refresh)
	v1.Handle("POST /auth/forgot-password", c.ForgotPassword)
	v1.Handle("GET /auth/reset-password/{token}", c.CheckResetToken)
	v1.Handle("POST /auth/reset-password", c.ResetPassword)

	authed.Handle("GET /auth/me", c.Me)
	authed.Handle("POST /auth/logout", c.Logout)
	authed.Handle("POST /auth/logout-all", c.LogoutAll)
	authed.Handle("POST /auth/change-password", c.ChangePassword)
	authed.Handle("GET /auth/sessions", c.Sessions)
	authed.Handle("DELETE /auth/sessions/{id}", c.RevokeSession)
}
