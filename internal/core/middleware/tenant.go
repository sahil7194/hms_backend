package middleware

import (
	"context"
	"database/sql"
	"errors"
	"net/http"

	"hms_backend/internal/core/auth"
	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/router"
	"hms_backend/internal/core/tenant"
	"hms_backend/internal/store/publicdb"
)

// ClinicLookup is the part of publicdb.Querier the tenant gate needs.
type ClinicLookup interface {
	GetClinicTenant(ctx context.Context, id int64) (publicdb.GetClinicTenantRow, error)
}

// Tenant is the Part C gate: clinic users only, clinic must exist and be active.
// It puts the clinic's schema in the context for tenant.Tx.
//
// TODO(billing): when clinic_subscriptions lands, answer 402 SUBSCRIPTION_EXPIRED
// for a clinic without a valid current subscription.
func Tenant(clinics ClinicLookup) router.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := auth.PrincipalFrom(r.Context())
			if !ok {
				httpx.WriteError(w, r, httpx.Unauthenticated("authentication required"))
				return
			}
			if p.IsPlatform() {
				httpx.WriteError(w, r, httpx.Forbidden("clinic users only"))
				return
			}
			c, err := clinics.GetClinicTenant(r.Context(), *p.ClinicID)
			if errors.Is(err, sql.ErrNoRows) {
				httpx.WriteError(w, r, httpx.Forbidden("clinic not found"))
				return
			}
			if err != nil {
				httpx.WriteError(w, r, err)
				return
			}
			if c.Status != publicdb.ClinicStatusActive {
				httpx.WriteError(w, r, httpx.NewError(http.StatusForbidden, httpx.CodeClinicSuspended, "clinic is not active"))
				return
			}
			t := &tenant.Tenant{ClinicID: c.ID, Schema: c.SchemaName, Timezone: c.Timezone}
			next.ServeHTTP(w, r.WithContext(tenant.With(r.Context(), t)))
		})
	}
}
