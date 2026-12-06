package settings

import (
	"database/sql"
	"net/http"
	"strings"
	"time"

	"hms_backend/internal/core/auth"
	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/tenant"
	"hms_backend/internal/database"
	"hms_backend/internal/store/clinicdb"
)

type Controller struct {
	db *database.DB
}

// Show GET /clinic/settings
func (c *Controller) Show(w http.ResponseWriter, r *http.Request) {
	t, _ := tenant.From(r.Context())
	var s clinicdb.GetSettingsRow
	err := tenant.Tx(r.Context(), c.db, func(q *clinicdb.Queries) error {
		var err error
		s, err = q.GetSettings(r.Context())
		return err
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, "settings fetched", NewResource(s, t.Timezone))
}

// Update PUT /clinic/settings
func (c *Controller) Update(w http.ResponseWriter, r *http.Request) {
	var req UpdateRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	t, _ := tenant.From(r.Context())
	p, _ := auth.PrincipalFrom(r.Context())

	var s clinicdb.GetSettingsRow
	err := tenant.Tx(r.Context(), c.db, func(q *clinicdb.Queries) error {
		err := q.UpdateSettings(r.Context(), clinicdb.UpdateSettingsParams{
			PatientCodePrefix:  strings.TrimSpace(*req.PatientCodePrefix),
			DefaultSlotMinutes: int16(*req.DefaultSlotMinutes),
			TokenReset:         *req.TokenReset,
			AllowOnlineBooking: *req.AllowOnlineBooking,
			PrescriptionHeader: optText(req.PrescriptionHeader),
			PrescriptionFooter: optText(req.PrescriptionFooter),
			UpdatedBy:          sql.NullInt64{Int64: p.UserID, Valid: true},
			Now:                time.Now().UTC(),
		})
		if err != nil {
			return err
		}
		s, err = q.GetSettings(r.Context())
		return err
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, "settings updated", NewResource(s, t.Timezone))
}

func optText(s *string) sql.NullString {
	if s == nil || *s == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: *s, Valid: true}
}
