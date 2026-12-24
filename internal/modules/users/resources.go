package users

import (
	"hms_backend/internal/core/format"
	"hms_backend/internal/store/publicdb"
)

type AssignedRole struct {
	ID         int64          `json:"id"`
	Code       string         `json:"code"`
	Name       string         `json:"name"`
	AssignedAt string         `json:"assigned_at"`
	AssignedBy *format.IDName `json:"assigned_by"`
}

// RolesResource is GET / PUT /users/{id}/roles (§A2.5).
type RolesResource struct {
	UserID int64          `json:"user_id"`
	Roles  []AssignedRole `json:"roles"`
}

// SessionResource is §A1.8 without is_current (§A2.6).
type SessionResource struct {
	ID        int64   `json:"id"`
	UserAgent *string `json:"user_agent"`
	IPAddress *string `json:"ip_address"`
	CreatedAt string  `json:"created_at"`
	ExpiresAt string  `json:"expires_at"`
	RevokedAt *string `json:"revoked_at"`
}

func newSession(s publicdb.UserSession, tz string) SessionResource {
	return SessionResource{
		ID: s.ID, UserAgent: format.NullString(s.UserAgent), IPAddress: format.NullString(s.IpAddress),
		CreatedAt: format.Timestamp(s.CreatedAt, tz), ExpiresAt: format.Timestamp(s.ExpiresAt, tz),
		RevokedAt: format.NullTimestamp(s.RevokedAt, tz),
	}
}
