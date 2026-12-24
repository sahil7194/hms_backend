// Package middleware holds the per-request gates from api_contract_v2 §0.1.
package middleware

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"hms_backend/internal/core/auth"
	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/router"
)

// Authenticate requires "Authorization: Bearer <access token>" and stores the
// principal in the context.
func Authenticate(jwt *auth.JWTManager) router.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			scheme, token, found := strings.Cut(r.Header.Get("Authorization"), " ")
			token = strings.TrimSpace(token)
			if !found || !strings.EqualFold(scheme, "Bearer") || token == "" {
				httpx.WriteError(w, r, httpx.Unauthenticated("missing or malformed authorization header"))
				return
			}
			claims, err := jwt.Parse(token)
			if errors.Is(err, auth.ErrTokenExpired) {
				httpx.WriteError(w, r, httpx.NewError(http.StatusUnauthorized, httpx.CodeTokenExpired, "token expired"))
				return
			}
			if err != nil {
				httpx.WriteError(w, r, httpx.Unauthenticated("invalid token"))
				return
			}
			userID, _ := claims.UserID() // checked by Parse
			p := auth.NewPrincipal(userID, claims.ClinicID, claims.Perms, claims.SessionID)
			next.ServeHTTP(w, r.WithContext(auth.WithPrincipal(r.Context(), p)))
		})
	}
}

// PlatformOnly lets only SSS users (clinic_id = null) through.
func PlatformOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := auth.PrincipalFrom(r.Context())
		if !ok || !p.IsPlatform() {
			httpx.WriteError(w, r, httpx.Forbidden("platform users only"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireAny checks that the token carries at least one of the listed permissions.
func RequireAny(perms ...string) router.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := auth.PrincipalFrom(r.Context())
			if !ok {
				httpx.WriteError(w, r, httpx.Unauthenticated("authentication required"))
				return
			}
			if !slices.ContainsFunc(perms, p.Can) {
				httpx.WriteError(w, r, httpx.Forbidden("missing permission "+strings.Join(perms, " or ")))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// Require checks that the token carries every listed permission.
func Require(perms ...string) router.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := auth.PrincipalFrom(r.Context())
			if !ok {
				httpx.WriteError(w, r, httpx.Unauthenticated("authentication required"))
				return
			}
			for _, code := range perms {
				if !p.Can(code) {
					httpx.WriteError(w, r, httpx.Forbidden("missing permission "+code))
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}
