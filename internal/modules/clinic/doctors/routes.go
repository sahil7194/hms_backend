// Package doctors is C2 – doctors, weekly schedules and leaves (/api/v1/doctors).
package doctors

import (
	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/middleware"
	"hms_backend/internal/core/perm"
	"hms_backend/internal/core/router"
	"hms_backend/internal/database"
)

func Register(r *router.Router, db *database.DB) {
	c := &Controller{db: db}
	view := middleware.Require(perm.DoctorView)
	update := middleware.Require(perm.DoctorUpdate)

	// Booking and queue screens pick a doctor, so their users may list them too.
	r.Handle("GET /doctors", httpx.H(c.Index), middleware.RequireAny(perm.DoctorView, perm.AppointmentView, perm.QueueView))
	r.Handle("GET /doctors/{id}", httpx.H(c.Show), view)
	r.Handle("POST /doctors", httpx.H(c.Store), middleware.Require(perm.DoctorCreate))
	r.Handle("PUT /doctors/{id}", httpx.H(c.Update), update)
	r.Handle("PATCH /doctors/{id}/status", httpx.H(c.SetStatus), update)
	r.Handle("DELETE /doctors/{id}", httpx.H(c.Destroy), middleware.Require(perm.DoctorDelete))

	schedule := middleware.Require(perm.DoctorSchedule)
	r.Handle("GET /doctors/{id}/schedules", httpx.H(c.Schedules), view)
	r.Handle("PUT /doctors/{id}/schedules", httpx.H(c.ReplaceSchedules), schedule)
	r.Handle("POST /doctors/{id}/schedules", httpx.H(c.AddSchedule), schedule)
	r.Handle("PUT /doctors/{id}/schedules/{schedule_id}", httpx.H(c.UpdateSchedule), schedule)
	r.Handle("DELETE /doctors/{id}/schedules/{schedule_id}", httpx.H(c.DeleteSchedule), schedule)

	leave := middleware.Require(perm.DoctorLeave)
	r.Handle("GET /doctors/{id}/leaves", httpx.H(c.Leaves), view)
	r.Handle("POST /doctors/{id}/leaves", httpx.H(c.AddLeave), leave)
	r.Handle("PUT /doctors/{id}/leaves/{leave_id}", httpx.H(c.UpdateLeave), leave)
	r.Handle("DELETE /doctors/{id}/leaves/{leave_id}", httpx.H(c.DeleteLeave), leave)
	r.Handle("GET /doctor-leaves", httpx.H(c.AllLeaves), middleware.RequireAny(perm.DoctorView, perm.AppointmentView))
}
