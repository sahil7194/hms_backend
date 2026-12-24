package roles

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"hms_backend/internal/core/format"
	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/null"
	"hms_backend/internal/core/perm"
	"hms_backend/internal/database"
	"hms_backend/internal/modules/identity"
	"hms_backend/internal/store/publicdb"
)

// Scope is whose roles a request works on: one clinic, or the platform when ClinicID is nil.
type Scope struct {
	ClinicID *int64
	Timezone string
	ActorID  int64
}

func (s Scope) permissionScope() string {
	if s.ClinicID == nil {
		return string(perm.ScopePlatform)
	}
	return string(perm.ScopeClinic)
}

// Service holds the §A3 rules, shared by /roles and /platform/roles.
type Service struct {
	db  *database.DB
	q   *publicdb.Queries
	now func() time.Time
}

func NewService(db *database.DB, q *publicdb.Queries) *Service {
	return &Service{db: db, q: q, now: func() time.Time { return time.Now().UTC() }}
}

// Permissions lists every permission of a scope, grouped by module.
func (s *Service) Permissions(ctx context.Context, scope perm.Scope) ([]PermissionGroup, error) {
	rows, err := s.q.ListPermissions(ctx, sql.NullString{String: string(scope), Valid: true})
	if err != nil {
		return nil, err
	}
	groups := []PermissionGroup{}
	for _, p := range rows { // ordered by module
		if n := len(groups); n == 0 || groups[n-1].Module != p.Module {
			groups = append(groups, PermissionGroup{Module: p.Module})
		}
		g := &groups[len(groups)-1]
		g.Permissions = append(g.Permissions, Permission{ID: p.ID, Code: p.Code, Description: format.NullString(p.Description)})
	}
	return groups, nil
}

type ListParams struct {
	Search        sql.NullString
	IsSystem      sql.NullBool
	Sort          string
	Limit, Offset int32
}

func (s *Service) List(ctx context.Context, sc Scope, p ListParams) ([]Resource, int64, error) {
	cid := null.ID(sc.ClinicID)
	rows, err := s.q.ListRoles(ctx, publicdb.ListRolesParams{
		ClinicID: cid, Search: p.Search, IsSystem: p.IsSystem, Sort: p.Sort, Limit: p.Limit, Offset: p.Offset,
	})
	if err != nil {
		return nil, 0, err
	}
	total, err := s.q.CountRoles(ctx, publicdb.CountRolesParams{ClinicID: cid, Search: p.Search, IsSystem: p.IsSystem})
	if err != nil {
		return nil, 0, err
	}
	out := make([]Resource, len(rows))
	for i, r := range rows {
		perms, err := s.q.ListRolePermissions(ctx, r.ID)
		if err != nil {
			return nil, 0, err
		}
		out[i] = newResource(publicdb.Role{
			ID: r.ID, Code: r.Code, Name: r.Name, Description: r.Description, IsSystem: r.IsSystem,
			CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		}, r.UsersCount, perms, sc.Timezone)
	}
	return out, total, nil
}

func (s *Service) Get(ctx context.Context, sc Scope, id int64) (Resource, error) {
	r, err := find(ctx, s.q, sc, id)
	if err != nil {
		return Resource{}, err
	}
	perms, err := s.q.ListRolePermissions(ctx, id)
	if err != nil {
		return Resource{}, err
	}
	users, err := s.q.CountRoleUsers(ctx, id)
	if err != nil {
		return Resource{}, err
	}
	return newResource(r, users, perms, sc.Timezone), nil
}

func (s *Service) Create(ctx context.Context, sc Scope, in Input) (Resource, error) {
	if errs := in.validateIdentity(); errs.Any() {
		return Resource{}, httpx.Validation(errs)
	}
	var id int64
	err := s.locked(ctx, sc, func(q *publicdb.Queries) error {
		now := s.now()
		r, err := q.CreateRole(ctx, publicdb.CreateRoleParams{
			ClinicID: null.ID(sc.ClinicID), Code: *in.Code, Name: null.String(in.Name).String,
			Description: null.String(in.Description), Now: now,
		})
		if err != nil {
			return codeTaken(err)
		}
		id = r.ID
		if in.PermissionIDs == nil {
			return nil
		}
		return setPermissions(ctx, q, sc, r, *in.PermissionIDs, now)
	})
	if err != nil {
		return Resource{}, err
	}
	return s.Get(ctx, sc, id)
}

// Update changes a role. The code and name of system roles are fixed.
func (s *Service) Update(ctx context.Context, sc Scope, id int64, in Input) (Resource, error) {
	err := s.locked(ctx, sc, func(q *publicdb.Queries) error {
		r, err := find(ctx, q, sc, id)
		if err != nil {
			return err
		}
		code, name := r.Code, r.Name
		if r.IsSystem {
			if (in.Code != nil && *in.Code != code) || (in.Name != nil && null.String(in.Name).String != name) {
				return httpx.Forbidden("the code and name of a system role cannot be changed")
			}
		} else {
			if errs := in.validateIdentity(); errs.Any() {
				return httpx.Validation(errs)
			}
			code, name = *in.Code, null.String(in.Name).String
		}
		now := s.now()
		err = q.UpdateRole(ctx, publicdb.UpdateRoleParams{
			ID: id, Code: code, Name: name, Description: null.String(in.Description),
			UpdatedBy: null.ID(&sc.ActorID), Now: now,
		})
		if err != nil {
			return codeTaken(err)
		}
		if in.PermissionIDs == nil {
			return nil
		}
		return setPermissions(ctx, q, sc, r, *in.PermissionIDs, now)
	})
	if err != nil {
		return Resource{}, err
	}
	return s.Get(ctx, sc, id)
}

func (s *Service) Delete(ctx context.Context, sc Scope, id int64) error {
	return s.locked(ctx, sc, func(q *publicdb.Queries) error {
		r, err := find(ctx, q, sc, id)
		if err != nil {
			return err
		}
		if r.IsSystem {
			return httpx.Forbidden("system roles cannot be deleted")
		}
		n, err := q.CountRoleUsers(ctx, id)
		if err != nil {
			return err
		}
		if n > 0 {
			return httpx.Conflict(httpx.CodeConflict, fmt.Sprintf("role is assigned to %d user(s); remove it from them first", n))
		}
		return q.SoftDeleteRole(ctx, publicdb.SoftDeleteRoleParams{ID: id, UpdatedBy: null.ID(&sc.ActorID), Now: null.Time(s.now())})
	})
}

func (s *Service) RolePermissions(ctx context.Context, sc Scope, id int64) (PermissionsResource, error) {
	r, err := find(ctx, s.q, sc, id)
	if err != nil {
		return PermissionsResource{}, err
	}
	rows, err := s.q.ListRolePermissions(ctx, id)
	if err != nil {
		return PermissionsResource{}, err
	}
	out := PermissionsResource{
		Role:        identity.RoleRef{ID: r.ID, Code: r.Code, Name: r.Name},
		Permissions: make([]GrantedPermission, len(rows)),
	}
	for i, p := range rows {
		out.Permissions[i] = GrantedPermission{ID: p.ID, Code: p.Code, Module: p.Module, GrantedAt: format.Timestamp(p.GrantedAt, sc.Timezone)}
	}
	return out, nil
}

// SetPermissions replaces the full set.
func (s *Service) SetPermissions(ctx context.Context, sc Scope, id int64, ids []int64) (PermissionsResource, error) {
	err := s.locked(ctx, sc, func(q *publicdb.Queries) error {
		r, err := find(ctx, q, sc, id)
		if err != nil {
			return err
		}
		now := s.now()
		if err := setPermissions(ctx, q, sc, r, ids, now); err != nil {
			return err
		}
		return q.UpdateRole(ctx, publicdb.UpdateRoleParams{ // touches updated_at / updated_by
			ID: id, Code: r.Code, Name: r.Name, Description: r.Description, UpdatedBy: null.ID(&sc.ActorID), Now: now,
		})
	})
	if err != nil {
		return PermissionsResource{}, err
	}
	return s.RolePermissions(ctx, sc, id)
}

// Users lists the holders of a role (§A2.2 objects).
func (s *Service) Users(ctx context.Context, sc Scope, id int64, limit, offset int32) ([]identity.User, int64, error) {
	if _, err := find(ctx, s.q, sc, id); err != nil {
		return nil, 0, err
	}
	role := null.ID(&id)
	rows, err := s.q.ListUsers(ctx, publicdb.ListUsersParams{RoleID: role, Sort: "name", Limit: limit, Offset: offset})
	if err != nil {
		return nil, 0, err
	}
	total, err := s.q.CountUsers(ctx, publicdb.CountUsersParams{RoleID: role})
	if err != nil {
		return nil, 0, err
	}
	out, err := identity.NewLoader(s.db, s.q).Users(ctx, rows)
	return out, total, err
}

// ---------- helpers ----------

// locked runs fn in a transaction that holds the clinic (or platform) lock, so role and
// user changes that check "last admin" or "role in use" cannot race each other.
func (s *Service) locked(ctx context.Context, sc Scope, fn func(q *publicdb.Queries) error) error {
	return s.db.InTx(ctx, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		if err := identity.Lock(ctx, q, sc.ClinicID); err != nil {
			return err
		}
		return fn(q)
	})
}

func find(ctx context.Context, q *publicdb.Queries, sc Scope, id int64) (publicdb.Role, error) {
	r, err := q.GetRole(ctx, publicdb.GetRoleParams{ID: id, ClinicID: null.ID(sc.ClinicID)})
	if errors.Is(err, sql.ErrNoRows) {
		return r, httpx.NotFound("role not found")
	}
	return r, err
}

// adminMustKeep stops an admin role from locking everyone out of user and role management.
var adminMustKeep = map[string][]string{
	"clinic_admin":   {perm.UserUpdate, perm.RoleUpdate},
	"platform_admin": {perm.PlatformUserUpdate, perm.PlatformRoleUpdate},
}

func setPermissions(ctx context.Context, q *publicdb.Queries, sc Scope, r publicdb.Role, ids []int64, now time.Time) error {
	all, err := q.ListPermissions(ctx, sql.NullString{String: sc.permissionScope(), Valid: true})
	if err != nil {
		return err
	}
	codes := make(map[int64]string, len(all))
	for _, p := range all {
		codes[p.ID] = p.Code
	}
	want := make(map[int64]bool, len(ids))
	wantCodes := make(map[string]bool, len(ids))
	for _, id := range ids {
		code, ok := codes[id]
		if !ok {
			return httpx.FieldError("permission_ids", fmt.Sprintf("permission %d does not exist or its scope does not match the role", id))
		}
		want[id], wantCodes[code] = true, true
	}
	if r.IsSystem {
		for _, code := range adminMustKeep[r.Code] {
			if !wantCodes[code] {
				return httpx.FieldError("permission_ids", r.Code+" must keep "+code)
			}
		}
	}

	// Only the difference is written, so granted_at of kept permissions stays.
	have, err := q.ListRolePermissions(ctx, r.ID)
	if err != nil {
		return err
	}
	for _, p := range have {
		if want[p.ID] {
			delete(want, p.ID)
			continue
		}
		if err := q.RevokePermission(ctx, publicdb.RevokePermissionParams{RoleID: r.ID, PermissionID: p.ID}); err != nil {
			return err
		}
	}
	for id := range want {
		if err := q.GrantPermissionByID(ctx, publicdb.GrantPermissionByIDParams{RoleID: r.ID, PermissionID: id, Now: now}); err != nil {
			return err
		}
	}
	return nil
}

// codeTaken names the field: the unique index is on an expression, which hides it.
func codeTaken(err error) error {
	if e := httpx.FromDB(err); e != nil && e.Code == httpx.CodeConflict {
		e.Message, e.Fields = "code already exists", httpx.Errors{"code": {"code already exists"}}
		return e
	}
	return err
}
