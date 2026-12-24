// Package consultations is C6 – visits, vitals and prescriptions (/api/v1/consultations).
package consultations

import (
	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/middleware"
	"hms_backend/internal/core/perm"
	"hms_backend/internal/core/router"
	"hms_backend/internal/database"
)

func Register(r *router.Router, db *database.DB) {
	c := &Controller{db: db}
	view, update := middleware.Require(perm.ConsultationView), middleware.Require(perm.ConsultationUpdate)
	r.Handle("GET /queue/tokens/{id}/consultation", httpx.H(c.ByToken), view)

	r.Handle("GET /consultations", httpx.H(c.Index), view)
	r.Handle("GET /consultations/follow-ups", httpx.H(c.FollowUps), view)
	r.Handle("GET /consultations/{id}", httpx.H(c.Show), view)
	r.Handle("POST /consultations", httpx.H(c.Start), middleware.Require(perm.ConsultationCreate))
	r.Handle("PUT /consultations/{id}", httpx.H(c.Update), update)
	r.Handle("POST /consultations/{id}/complete", httpx.H(c.Complete), update)
	r.Handle("POST /consultations/{id}/cancel", httpx.H(c.Cancel), middleware.Require(perm.ConsultationCancel))
	r.Handle("GET /consultations/{id}/prescription.pdf", httpx.H(c.PDF), view)

	r.Handle("GET /consultations/{id}/vitals", httpx.H(c.Vitals), view)
	r.Handle("PUT /consultations/{id}/vitals", httpx.H(c.SaveVitals), middleware.Require(perm.VitalsRecord))

	r.Handle("GET /consultations/{id}/prescription-items", httpx.H(c.Items), view)
	r.Handle("PUT /consultations/{id}/prescription-items", httpx.H(c.ReplaceItems), update)
	r.Handle("POST /consultations/{id}/prescription-items", httpx.H(c.AddItem), update)
	r.Handle("PATCH /consultations/{id}/prescription-items/order", httpx.H(c.OrderItems), update)
	r.Handle("PUT /consultations/{id}/prescription-items/{item_id}", httpx.H(c.UpdateItem), update)
	r.Handle("DELETE /consultations/{id}/prescription-items/{item_id}", httpx.H(c.DeleteItem), update)
	r.Handle("POST /consultations/{id}/copy-prescription", httpx.H(c.CopyPrescription), update)
}
