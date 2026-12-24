package auth

import "context"

// Principal is the authenticated caller, built from the access token.
type Principal struct {
	UserID    int64
	ClinicID  *int64 // nil = platform (SSS) user
	SessionID int64  // 0 when the token carries no session
	perms     map[string]struct{}
}

func NewPrincipal(userID int64, clinicID *int64, perms []string, sessionID int64) *Principal {
	set := make(map[string]struct{}, len(perms))
	for _, p := range perms {
		set[p] = struct{}{}
	}
	return &Principal{UserID: userID, ClinicID: clinicID, SessionID: sessionID, perms: set}
}

func (p *Principal) IsPlatform() bool { return p.ClinicID == nil }

func (p *Principal) Can(perm string) bool {
	_, ok := p.perms[perm]
	return ok
}

type principalKey struct{}

func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

// PrincipalFrom returns the caller; ok is false on unauthenticated routes.
func PrincipalFrom(ctx context.Context) (*Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(*Principal)
	return p, ok && p != nil
}
