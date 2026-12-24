// Package settings is C1 – clinic settings (/api/v1/clinic/settings).
// It is the template for the other modules:
//
//	routes.go      – which URLs, which permissions
//	controller.go  – thin HTTP layer: decode → work in tenant.Tx → resource → respond
//	requests.go    – request bodies + Validate
//	resources.go   – response shapes
//	service.go     – (bigger modules) business rules that are not plain CRUD
package settings

import (
	"hms_backend/internal/core/middleware"
	"hms_backend/internal/core/perm"
	"hms_backend/internal/core/router"
	"hms_backend/internal/database"
)

// Register mounts the routes on a group that already runs the tenant gate.
func Register(r *router.Router, db *database.DB) {
	c := &Controller{db: db}
	// Doctors print prescriptions with the clinic's header and footer.
	r.Handle("GET /clinic/settings", c.Show, middleware.RequireAny(perm.SettingsView, perm.ConsultationView))
	r.Handle("PUT /clinic/settings", c.Update, middleware.Require(perm.SettingsUpdate))
}
