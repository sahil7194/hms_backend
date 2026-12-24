package auth

import (
	"net"
	"net/http"

	coreauth "hms_backend/internal/core/auth"
	"hms_backend/internal/core/httpx"
)

type Controller struct {
	svc *Service
}

// Login POST /auth/login
func (c *Controller) Login(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	res, err := c.svc.Login(r.Context(), *req.Login, *req.Password, clientOf(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, "login successful", res)
}

// Refresh POST /auth/refresh
func (c *Controller) Refresh(w http.ResponseWriter, r *http.Request) {
	var req RefreshRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	res, err := c.svc.Refresh(r.Context(), *req.RefreshToken)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, "token refreshed", res)
}

// Logout POST /auth/logout (body optional)
func (c *Controller) Logout(w http.ResponseWriter, r *http.Request) {
	var req LogoutRequest
	if r.ContentLength != 0 {
		if err := httpx.Decode(w, r, &req); err != nil {
			httpx.WriteError(w, r, err)
			return
		}
	}
	token := ""
	if req.RefreshToken != nil {
		token = *req.RefreshToken
	}
	if err := c.svc.Logout(r.Context(), principal(r), token); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, "logged out", nil)
}

// Me GET /auth/me
func (c *Controller) Me(w http.ResponseWriter, r *http.Request) {
	me, err := c.svc.Me(r.Context(), principal(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, "user fetched", me)
}

// ForgotPassword POST /auth/forgot-password
func (c *Controller) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	var req ForgotPasswordRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := c.svc.ForgotPassword(r.Context(), *req.Email); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, "if the email exists, a reset link has been sent", nil)
}

// CheckResetToken GET /auth/reset-password/{token}
func (c *Controller) CheckResetToken(w http.ResponseWriter, r *http.Request) {
	res, err := c.svc.CheckResetToken(r.Context(), r.PathValue("token"))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, "token valid", res)
}

// ResetPassword POST /auth/reset-password
func (c *Controller) ResetPassword(w http.ResponseWriter, r *http.Request) {
	var req ResetPasswordRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := c.svc.ResetPassword(r.Context(), *req.Token, *req.Password); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, "password reset successful", nil)
}

// ChangePassword POST /auth/change-password
func (c *Controller) ChangePassword(w http.ResponseWriter, r *http.Request) {
	var req ChangePasswordRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := c.svc.ChangePassword(r.Context(), principal(r), *req.CurrentPassword, *req.Password); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, "password changed", nil)
}

// Sessions GET /auth/sessions
func (c *Controller) Sessions(w http.ResponseWriter, r *http.Request) {
	res, err := c.svc.Sessions(r.Context(), principal(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, "sessions fetched", res)
}

// RevokeSession DELETE /auth/sessions/{id}
func (c *Controller) RevokeSession(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := c.svc.RevokeSession(r.Context(), principal(r), id); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, "session revoked", nil)
}

// LogoutAll POST /auth/logout-all
func (c *Controller) LogoutAll(w http.ResponseWriter, r *http.Request) {
	n, err := c.svc.LogoutOthers(r.Context(), principal(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, "logged out of other devices", map[string]int64{"revoked": n})
}

func principal(r *http.Request) *coreauth.Principal {
	p, _ := coreauth.PrincipalFrom(r.Context()) // routes using this sit behind Authenticate
	return p
}

// clientOf reads the caller's address. Only RemoteAddr is trusted; put the real
// client IP there at the proxy (or add trusted-proxy handling) before relying on it.
func clientOf(r *http.Request) Client {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}
	return Client{UserAgent: r.UserAgent(), IP: ip}
}
