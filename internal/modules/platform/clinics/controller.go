package clinics

import (
	"net/http"

	coreauth "hms_backend/internal/core/auth"
	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/tenant"
)

type Controller struct {
	svc *Service
}

// Index GET /platform/clinics?search=&status=&org_type=&sort=&page=&per_page=
func (c *Controller) Index(w http.ResponseWriter, r *http.Request) {
	lq := httpx.NewListQuery(r, "-created_at", "name", "created_at")
	status, orgType := lq.Text("status"), lq.Text("org_type")
	if err := lq.Err(); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	sort := lq.SortField
	if lq.SortDesc {
		sort = "-" + sort
	}
	rows, total, err := c.svc.List(r.Context(), ListParams{
		Search: lq.Search, Status: status, OrgType: orgType, Sort: sort, Limit: lq.Limit(), Offset: lq.Offset(),
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.List(w, "clinics fetched", rows, lq.Meta(total))
}

// Show GET /platform/clinics/{id}
func (c *Controller) Show(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	res, err := c.svc.Get(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, "clinic fetched", res)
}

// Store POST /platform/clinics – onboarding (§B1.1).
func (c *Controller) Store(w http.ResponseWriter, r *http.Request) {
	var req CreateRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	p, _ := coreauth.PrincipalFrom(r.Context())
	in := OnboardInput{
		Profile: req.ProfileFields,
		Slug:    *req.Slug,
		PlanID:  *req.SubscriptionPlanID,
		Coupon:  req.CouponCode,
		Admin: AdminUser{
			Name:     *req.AdminUser.Name,
			Email:    *req.AdminUser.Email,
			Password: *req.AdminUser.Password,
		},
		CreatedBy: &p.UserID,
	}
	if req.AdminUser.PhoneNumber != nil {
		in.Admin.PhoneNumber = *req.AdminUser.PhoneNumber
	}
	id, provisionErr, err := c.svc.Onboard(r.Context(), in)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	res, err := c.svc.resource(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	msg := "clinic created"
	if provisionErr != nil {
		msg = "clinic created, but setting up its database failed; use retry-provisioning"
	}
	httpx.Created(w, msg, res)
}

// Update PUT /platform/clinics/{id}
func (c *Controller) Update(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var req UpdateRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	res, err := c.svc.Update(r.Context(), id, req.ProfileFields, false)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, "clinic updated", res)
}

// ChangeStatus PATCH /platform/clinics/{id}/status
func (c *Controller) ChangeStatus(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var req StatusRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	reason := ""
	if req.Reason != nil {
		reason = *req.Reason
	}
	res, err := c.svc.ChangeStatus(r.Context(), id, *req.Status, reason)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, "clinic status updated", res)
}

// RetryProvisioning POST /platform/clinics/{id}/retry-provisioning
func (c *Controller) RetryProvisioning(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if _, err := c.svc.Get(r.Context(), id); err != nil { // 404 for unknown ids
		httpx.WriteError(w, r, err)
		return
	}
	if err := c.svc.Provision(r.Context(), id); err != nil {
		var e *httpx.Error
		if !asAPIError(err, &e) {
			err = httpx.NewError(http.StatusInternalServerError, httpx.CodeServer, "setting up the clinic database failed again; see server logs")
		}
		httpx.WriteError(w, r, err)
		return
	}
	res, err := c.svc.resource(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, "clinic provisioned", res)
}

// Destroy DELETE /platform/clinics/{id}
func (c *Controller) Destroy(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := c.svc.Delete(r.Context(), id); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, "clinic deleted", nil)
}

// Users GET /platform/clinics/{id}/users?search=&is_active=&page=&per_page=
func (c *Controller) Users(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	lq := httpx.NewListQuery(r, "-created_at", "created_at")
	active := lq.Bool("is_active")
	if err := lq.Err(); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	rows, total, err := c.svc.Users(r.Context(), id, lq.Search, active, lq.Limit(), lq.Offset())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.List(w, "users fetched", rows, lq.Meta(total))
}

// ShowProfile GET /clinic/profile – the caller's own clinic.
func (c *Controller) ShowProfile(w http.ResponseWriter, r *http.Request) {
	t, _ := tenant.From(r.Context())
	res, err := c.svc.resource(r.Context(), t.ClinicID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, "clinic profile fetched", res)
}

// UpdateProfile PUT /clinic/profile – cannot change status, slug or org_type.
func (c *Controller) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	var req ProfileRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	t, _ := tenant.From(r.Context())
	res, err := c.svc.Update(r.Context(), t.ClinicID, req.ProfileFields, true)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, "clinic profile updated", res)
}
