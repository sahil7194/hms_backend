// Package patients is C3 – patient records and their history (/api/v1/patients).
package patients

import (
	"net/http"

	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/middleware"
	"hms_backend/internal/core/perm"
	"hms_backend/internal/core/router"
	"hms_backend/internal/database"
)

func Register(r *router.Router, db *database.DB) {
	c := &Controller{db: db}
	view, visits := middleware.Require(perm.PatientView), middleware.Require(perm.ConsultationView)
	r.Handle("GET /patients", httpx.H(c.Index), view)
	r.Handle("GET /patients/{id}", httpx.H(c.Show), view)
	r.Handle("GET /patients/by-code/{patient_code}", httpx.H(c.ByCode), view)
	r.Handle("POST /patients", httpx.H(c.Store), middleware.Require(perm.PatientCreate))
	r.Handle("PUT /patients/{id}", httpx.H(c.Update), middleware.Require(perm.PatientUpdate))
	r.Handle("DELETE /patients/{id}", httpx.H(c.Destroy), middleware.Require(perm.PatientDelete))

	// ServeMux refuses /patients/{id}/vitals next to /patients/by-code/{patient_code}: both would match
	// /patients/by-code/vitals. So the history lists share one pattern.
	r.Handle("GET /patients/{id}/{list}", byName(map[string]http.Handler{
		"consultations": visits(httpx.H(c.Consultations)),
		"appointments":  middleware.Require(perm.AppointmentView)(httpx.H(c.Appointments)),
		"vitals":        visits(httpx.H(c.Vitals)),
		"prescriptions": visits(httpx.H(c.Prescriptions)),
	}))
}

func byName(lists map[string]http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		h, ok := lists[r.PathValue("list")]
		if !ok {
			httpx.WriteError(w, r, httpx.NotFound("route not found"))
			return
		}
		h.ServeHTTP(w, r)
	}
}
