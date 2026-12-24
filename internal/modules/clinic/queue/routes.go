// Package queue is C5 – check-in tokens and the live queue (/api/v1/queue).
package queue

import (
	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/middleware"
	"hms_backend/internal/core/perm"
	"hms_backend/internal/core/router"
	"hms_backend/internal/database"
)

func Register(r *router.Router, db *database.DB) {
	c := &Controller{db: db}
	view, manage := middleware.Require(perm.QueueView), middleware.Require(perm.QueueManage)
	r.Handle("GET /queue", httpx.H(c.Live), view)
	r.Handle("GET /queue/display", httpx.H(c.Display), view)
	r.Handle("GET /queue/counters", httpx.H(c.Counters), view)
	r.Handle("GET /queue/tokens", httpx.H(c.Index), view)
	r.Handle("GET /queue/tokens/{id}", httpx.H(c.Show), view)
	r.Handle("POST /queue/tokens", httpx.H(c.WalkIn), manage)
	r.Handle("POST /queue/call-next", httpx.H(c.CallNext), middleware.Require(perm.QueueCallNext))
	r.Handle("PATCH /queue/tokens/{id}/status", httpx.H(c.ChangeStatus), middleware.RequireAny(perm.QueueManage, perm.QueueCallNext))
	r.Handle("PATCH /queue/tokens/{id}/priority", httpx.H(c.ChangePriority), manage)
	r.Handle("PATCH /queue/tokens/{id}/doctor", httpx.H(c.ChangeDoctor), manage)
}
