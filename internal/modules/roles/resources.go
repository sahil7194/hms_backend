package roles

import (
	"hms_backend/internal/core/format"
	"hms_backend/internal/modules/identity"
	"hms_backend/internal/store/publicdb"
)

type PermissionRef struct {
	ID   int64  `json:"id"`
	Code string `json:"code"`
}

// Resource is the §A3.2 role object.
type Resource struct {
	ID          int64           `json:"id"`
	Code        string          `json:"code"`
	Name        string          `json:"name"`
	Description *string         `json:"description"`
	IsSystem    bool            `json:"is_system"`
	UsersCount  int64           `json:"users_count"`
	Permissions []PermissionRef `json:"permissions"`
	CreatedAt   string          `json:"created_at"`
	UpdatedAt   string          `json:"updated_at"`
}

type Permission struct {
	ID          int64   `json:"id"`
	Code        string  `json:"code"`
	Description *string `json:"description"`
}

// PermissionGroup is one module of GET /permissions (§A3.1).
type PermissionGroup struct {
	Module      string       `json:"module"`
	Permissions []Permission `json:"permissions"`
}

type GrantedPermission struct {
	ID        int64  `json:"id"`
	Code      string `json:"code"`
	Module    string `json:"module"`
	GrantedAt string `json:"granted_at"`
}

// PermissionsResource is GET / PUT /roles/{id}/permissions (§A3.3).
type PermissionsResource struct {
	Role        identity.RoleRef    `json:"role"`
	Permissions []GrantedPermission `json:"permissions"`
}

func newResource(r publicdb.Role, users int64, perms []publicdb.ListRolePermissionsRow, tz string) Resource {
	refs := make([]PermissionRef, len(perms))
	for i, p := range perms {
		refs[i] = PermissionRef{ID: p.ID, Code: p.Code}
	}
	return Resource{
		ID: r.ID, Code: r.Code, Name: r.Name, Description: format.NullString(r.Description), IsSystem: r.IsSystem,
		UsersCount: users, Permissions: refs,
		CreatedAt: format.Timestamp(r.CreatedAt, tz), UpdatedAt: format.Timestamp(r.UpdatedAt, tz),
	}
}
