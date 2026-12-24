package users

import (
	"database/sql"
	"net/http"

	coreauth "hms_backend/internal/core/auth"
	"hms_backend/internal/core/format"
	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/tenant"
)

type Controller struct {
	svc *Service
}

// scopeOf: the clinic on tenant routes, everyone elsewhere (/platform is SSS only).
func scopeOf(r *http.Request) Scope {
	p, _ := coreauth.PrincipalFrom(r.Context())
	if t, ok := tenant.From(r.Context()); ok {
		return Scope{ClinicID: &t.ClinicID, Timezone: t.Timezone, ActorID: p.UserID}
	}
	return Scope{Timezone: format.PlatformTZ, ActorID: p.UserID}
}

// Index GET /users?search=&is_active=&role_id=
// /platform/users also takes clinic_id and scope=platform|clinic.
func (c *Controller) Index(w http.ResponseWriter, r *http.Request) error {
	lq := httpx.NewListQuery(r, "-created_at", "name", "created_at")
	p := ListParams{
		Search: lq.Search, IsActive: lq.Bool("is_active"), RoleID: lq.ID("role_id"), ClinicID: lq.ID("clinic_id"),
		Sort: lq.Sort(), Limit: lq.Limit(), Offset: lq.Offset(),
	}
	if err := lq.Err(); err != nil {
		return err
	}
	switch v := lq.Text("scope"); v.String {
	case "":
	case "platform", "clinic":
		p.IsPlatform = sql.NullBool{Bool: v.String == "platform", Valid: true}
	default:
		return httpx.FieldError("scope", "scope must be one of: platform, clinic")
	}
	rows, total, err := c.svc.List(r.Context(), scopeOf(r), p)
	if err != nil {
		return err
	}
	httpx.List(w, "users fetched", rows, lq.Meta(total))
	return nil
}

func (c *Controller) Show(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	res, err := c.svc.Get(r.Context(), scopeOf(r), id)
	if err != nil {
		return err
	}
	httpx.OK(w, "user fetched", res)
	return nil
}

func (c *Controller) Store(w http.ResponseWriter, r *http.Request) error {
	var req Input
	if err := httpx.Decode(w, r, &req); err != nil {
		return err
	}
	res, err := c.svc.Create(r.Context(), scopeOf(r), req)
	if err != nil {
		return err
	}
	httpx.Created(w, "user created", res)
	return nil
}

func (c *Controller) Update(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var req Input
	if err := httpx.Decode(w, r, &req); err != nil {
		return err
	}
	res, err := c.svc.Update(r.Context(), scopeOf(r), id, req)
	if err != nil {
		return err
	}
	httpx.OK(w, "user updated", res)
	return nil
}

func (c *Controller) ChangeStatus(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var req StatusRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		return err
	}
	res, err := c.svc.SetActive(r.Context(), scopeOf(r), id, *req.IsActive)
	if err != nil {
		return err
	}
	msg := "user activated"
	if !*req.IsActive {
		msg = "user deactivated"
	}
	httpx.OK(w, msg, res)
	return nil
}

func (c *Controller) Destroy(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	if err := c.svc.Delete(r.Context(), scopeOf(r), id); err != nil {
		return err
	}
	httpx.OK(w, "user deleted", nil)
	return nil
}

func (c *Controller) ShowRoles(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	res, err := c.svc.Roles(r.Context(), scopeOf(r), id)
	if err != nil {
		return err
	}
	httpx.OK(w, "roles fetched", res)
	return nil
}

func (c *Controller) UpdateRoles(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var req RolesRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		return err
	}
	res, err := c.svc.SetRoles(r.Context(), scopeOf(r), id, req.RoleIDs)
	if err != nil {
		return err
	}
	httpx.OK(w, "roles updated", res)
	return nil
}

func (c *Controller) Sessions(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	res, err := c.svc.Sessions(r.Context(), scopeOf(r), id)
	if err != nil {
		return err
	}
	httpx.OK(w, "sessions fetched", res)
	return nil
}

func (c *Controller) RevokeSessions(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	n, err := c.svc.RevokeSessions(r.Context(), scopeOf(r), id)
	if err != nil {
		return err
	}
	httpx.OK(w, "sessions revoked", map[string]int64{"revoked": n})
	return nil
}

func (c *Controller) SendResetLink(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	if err := c.svc.SendResetLink(r.Context(), scopeOf(r), id); err != nil {
		return err
	}
	httpx.OK(w, "reset link sent", nil)
	return nil
}
