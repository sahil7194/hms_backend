package auth

import (
	"strings"

	"hms_backend/internal/core/httpx"
)

type LoginRequest struct {
	Login    *string `json:"login"`
	Password *string `json:"password"`
}

func (r *LoginRequest) Validate() httpx.Errors {
	errs := httpx.Errors{}
	if errs.Required("login", r.Login) {
		*r.Login = strings.TrimSpace(*r.Login)
	}
	errs.Required("password", r.Password)
	return errs
}

type RefreshRequest struct {
	RefreshToken *string `json:"refresh_token"`
}

func (r *RefreshRequest) Validate() httpx.Errors {
	errs := httpx.Errors{}
	errs.Required("refresh_token", r.RefreshToken)
	return errs
}

// LogoutRequest: refresh_token is optional; without it the current session is closed.
type LogoutRequest struct {
	RefreshToken *string `json:"refresh_token"`
}

type ForgotPasswordRequest struct {
	Email *string `json:"email"`
}

func (r *ForgotPasswordRequest) Validate() httpx.Errors {
	errs := httpx.Errors{}
	if errs.Required("email", r.Email) {
		*r.Email = strings.TrimSpace(*r.Email)
		errs.Email("email", r.Email)
	}
	return errs
}

type ResetPasswordRequest struct {
	Token           *string `json:"token"`
	Password        *string `json:"password"`
	ConfirmPassword *string `json:"confirm_password"`
}

func (r *ResetPasswordRequest) Validate() httpx.Errors {
	errs := httpx.Errors{}
	errs.Required("token", r.Token)
	errs.Password("password", r.Password, "confirm_password", r.ConfirmPassword)
	return errs
}

type ChangePasswordRequest struct {
	CurrentPassword *string `json:"current_password"`
	Password        *string `json:"password"`
	ConfirmPassword *string `json:"confirm_password"`
}

func (r *ChangePasswordRequest) Validate() httpx.Errors {
	errs := httpx.Errors{}
	errs.Required("current_password", r.CurrentPassword)
	errs.Password("password", r.Password, "confirm_password", r.ConfirmPassword)
	if !errs.Has("password") && r.CurrentPassword != nil && *r.CurrentPassword == *r.Password {
		errs.Add("password", "password must be different from the current password")
	}
	return errs
}
