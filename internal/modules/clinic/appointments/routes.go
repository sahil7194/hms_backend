// Package appointments is C4 – bookings (/api/v1/appointments) and a doctor's bookable slots (§C2.6).
package appointments

import (
	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/middleware"
	"hms_backend/internal/core/perm"
	"hms_backend/internal/core/router"
	"hms_backend/internal/database"
)

func Register(r *router.Router, db *database.DB) {
	c := &Controller{db: db}
	view := middleware.Require(perm.AppointmentView)
	r.Handle("GET /doctors/{id}/slots", httpx.H(c.Slots), middleware.RequireAny(perm.AppointmentView, perm.QueueManage))

	r.Handle("GET /appointments", httpx.H(c.Index), view)
	r.Handle("GET /appointments/calendar", httpx.H(c.Calendar), view)
	r.Handle("GET /appointments/{id}", httpx.H(c.Show), view)
	r.Handle("POST /appointments", httpx.H(c.Store), middleware.Require(perm.AppointmentCreate))
	r.Handle("PUT /appointments/{id}", httpx.H(c.Update), middleware.Require(perm.AppointmentUpdate))
	r.Handle("POST /appointments/{id}/cancel", httpx.H(c.Cancel), middleware.Require(perm.AppointmentCancel))
	r.Handle("POST /appointments/{id}/no-show", httpx.H(c.NoShow), middleware.Require(perm.AppointmentUpdate))
	r.Handle("POST /appointments/{id}/check-in", httpx.H(c.CheckIn), middleware.Require(perm.QueueManage))
	r.Handle("DELETE /appointments/{id}", httpx.H(c.Destroy), middleware.Require(perm.AppointmentCancel))
}
