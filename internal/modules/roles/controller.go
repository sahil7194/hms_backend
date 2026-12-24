package roles

import (
	"net/http"

	coreauth "hms_backend/internal/core/auth"
	"hms_backend/internal/core/format"
	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/perm"
	"hms_backend/internal/core/tenant"
)

type Controller struct {
	svc *Service
}

// scopeOf: the clinic on tenant routes, the platform elsewhere (/platform is SSS only).
func scopeOf(r *http.Request) Scope {
	p, _ := coreauth.PrincipalFrom(r.Context())
	if t, ok := tenant.From(r.Context()); ok {
		return Scope{ClinicID: &t.ClinicID, Timezone: t.Timezone, ActorID: p.UserID}
	}
	return Scope{Timezone: format.PlatformTZ, ActorID: p.UserID}
}

// Permissions GET /permissions – the list for the caller's own scope.
func (c *Controller) Permissions(w http.ResponseWriter, r *http.Request) error {
	p, _ := coreauth.PrincipalFrom(r.Context())
	scope, need := perm.ScopeClinic, perm.RoleView
	if p.IsPlatform() {
		scope, need = perm.ScopePlatform, perm.PlatformRoleView
	}
	if !p.Can(need) {
		return httpx.Forbidden("missing permission " + need)
	}
	res, err := c.svc.Permissions(r.Context(), scope)
	if err != nil {
		return err
	}
	httpx.OK(w, "permissions fetched", res)
	return nil
}

// Index GET /roles?search=&is_system=
func (c *Controller) Index(w http.ResponseWriter, r *http.Request) error {
	lq := httpx.NewListQuery(r, "created_at", "name", "created_at")
	system := lq.Bool("is_system")
	if err := lq.Err(); err != nil {
		return err
	}
	rows, total, err := c.svc.List(r.Context(), scopeOf(r), ListParams{
		Search: lq.Search, IsSystem: system, Sort: lq.Sort(), Limit: lq.Limit(), Offset: lq.Offset(),
	})
	if err != nil {
		return err
	}
	httpx.List(w, "roles fetched", rows, lq.Meta(total))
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
	httpx.OK(w, "role fetched", res)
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
	httpx.Created(w, "role created", res)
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
	httpx.OK(w, "role updated", res)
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
	httpx.OK(w, "role deleted", nil)
	return nil
}

func (c *Controller) ShowPermissions(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	res, err := c.svc.RolePermissions(r.Context(), scopeOf(r), id)
	if err != nil {
		return err
	}
	httpx.OK(w, "role permissions fetched", res)
	return nil
}

func (c *Controller) UpdatePermissions(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var req PermissionsRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		return err
	}
	res, err := c.svc.SetPermissions(r.Context(), scopeOf(r), id, *req.PermissionIDs)
	if err != nil {
		return err
	}
	httpx.OK(w, "role permissions updated", res)
	return nil
}

func (c *Controller) Users(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	lq := httpx.NewListQuery(r, "name")
	if err := lq.Err(); err != nil {
		return err
	}
	rows, total, err := c.svc.Users(r.Context(), scopeOf(r), id, lq.Limit(), lq.Offset())
	if err != nil {
		return err
	}
	httpx.List(w, "users fetched", rows, lq.Meta(total))
	return nil
}
