// Package medicines is C7 – the clinic's own medicine list (/api/v1/medicines).
package medicines

import (
	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/middleware"
	"hms_backend/internal/core/perm"
	"hms_backend/internal/core/router"
	"hms_backend/internal/database"
)

func Register(r *router.Router, db *database.DB) {
	c := &Controller{db: db}
	r.Handle("GET /medicines", httpx.H(c.Index), middleware.Require(perm.MedicineView))
	r.Handle("GET /medicines/{id}", httpx.H(c.Show), middleware.Require(perm.MedicineView))
	r.Handle("POST /medicines", httpx.H(c.Store), middleware.Require(perm.MedicineCreate))
	r.Handle("PUT /medicines/{id}", httpx.H(c.Update), middleware.Require(perm.MedicineUpdate))
	r.Handle("DELETE /medicines/{id}", httpx.H(c.Destroy), middleware.Require(perm.MedicineUpdate))
}
