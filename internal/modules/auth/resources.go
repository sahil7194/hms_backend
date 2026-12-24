package auth

import (
	"strings"
	"time"

	"hms_backend/internal/core/format"
	"hms_backend/internal/modules/identity"
	"hms_backend/internal/store/publicdb"
)

// TokenResource is the refresh response; login adds the user.
type TokenResource struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"` // seconds
}

type LoginResource struct {
	TokenResource
	User identity.Me `json:"user"`
}

type SessionResource struct {
	ID        int64   `json:"id"`
	UserAgent *string `json:"user_agent"`
	IPAddress *string `json:"ip_address"`
	IsCurrent bool    `json:"is_current"`
	CreatedAt string  `json:"created_at"`
	ExpiresAt string  `json:"expires_at"`
	RevokedAt *string `json:"revoked_at"`
}

func NewSessionResource(s publicdb.UserSession, currentID int64, tz string) SessionResource {
	return SessionResource{
		ID:        s.ID,
		UserAgent: format.NullString(s.UserAgent),
		IPAddress: format.NullString(s.IpAddress),
		IsCurrent: s.ID == currentID,
		CreatedAt: format.Timestamp(s.CreatedAt, tz),
		ExpiresAt: format.Timestamp(s.ExpiresAt, tz),
		RevokedAt: format.NullTimestamp(s.RevokedAt, tz),
	}
}

type ResetTokenResource struct {
	Email     string `json:"email"`
	ExpiresAt string `json:"expires_at"`
}

// MaskEmail: "test@user.com" → "te***@user.com".
func MaskEmail(email string) string {
	local, domain, ok := strings.Cut(email, "@")
	if !ok {
		return "***"
	}
	keep := 2
	if len(local) <= 2 {
		keep = 1
	}
	if len(local) < keep {
		keep = len(local)
	}
	return local[:keep] + "***@" + domain
}

func formatLocation() *time.Location { return format.Location(format.PlatformTZ) }
