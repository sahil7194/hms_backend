package auth

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"

	"hms_backend/internal/config"
	coreauth "hms_backend/internal/core/auth"
	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/mail"
	"hms_backend/internal/database"
	"hms_backend/internal/modules/identity"
	"hms_backend/internal/store/publicdb"
)

// Service holds the auth rules (api_contract_v2 §A1). Controllers stay thin.
type Service struct {
	db     *database.DB
	q      *publicdb.Queries
	jwt    *coreauth.JWTManager
	cfg    config.Config
	mailer mail.Sender
	now    func() time.Time
}

func NewService(cfg config.Config, db *database.DB, q *publicdb.Queries, jwt *coreauth.JWTManager, mailer mail.Sender) *Service {
	return &Service{db: db, q: q, jwt: jwt, cfg: cfg, mailer: mailer, now: func() time.Time { return time.Now().UTC() }}
}

var (
	errInvalidCredentials = httpx.NewError(http.StatusUnauthorized, httpx.CodeInvalidCredentials, "invalid login or password")
	errUserInactive       = httpx.NewError(http.StatusForbidden, httpx.CodeUserInactive, "user is inactive")
	errClinicSuspended    = httpx.NewError(http.StatusForbidden, httpx.CodeClinicSuspended, "clinic is not active")
	errSessionInvalid     = httpx.NewError(http.StatusUnauthorized, httpx.CodeUnauthenticated, "session expired or revoked")
)

// dummyHash makes a failed lookup cost as much as a wrong password (no user enumeration by timing).
var dummyHash, _ = coreauth.HashPassword("not-a-real-password")

// Client is where the request came from, stored on the session.
type Client struct {
	UserAgent string
	IP        string
}

// Login checks credentials, opens a session and returns tokens + the user.
func (s *Service) Login(ctx context.Context, login, password string, client Client) (LoginResource, error) {
	u, err := s.q.GetUserByLogin(ctx, login)
	if errors.Is(err, sql.ErrNoRows) {
		coreauth.CheckPassword(dummyHash, password)
		return LoginResource{}, errInvalidCredentials
	}
	if err != nil {
		return LoginResource{}, err
	}
	if !coreauth.CheckPassword(u.PasswordHash, password) {
		return LoginResource{}, errInvalidCredentials
	}
	if err := s.canSignIn(ctx, u); err != nil {
		return LoginResource{}, err
	}

	perms, err := s.q.ListUserPermissionCodes(ctx, u.ID)
	if err != nil {
		return LoginResource{}, err
	}
	now := s.now()
	refresh, refreshHash, err := coreauth.NewOpaqueToken()
	if err != nil {
		return LoginResource{}, err
	}

	var session publicdb.UserSession
	err = s.inTx(ctx, func(q *publicdb.Queries) error {
		session, err = q.CreateSession(ctx, publicdb.CreateSessionParams{
			UserID:           u.ID,
			RefreshTokenHash: refreshHash,
			UserAgent:        text(truncate(client.UserAgent, 255)),
			IpAddress:        text(truncate(client.IP, 45)),
			ExpiresAt:        now.Add(s.cfg.Auth.RefreshTokenTTL),
			Now:              now,
		})
		if err != nil {
			return err
		}
		return q.TouchUserLogin(ctx, publicdb.TouchUserLoginParams{ID: u.ID, Now: nt(now)})
	})
	if err != nil {
		return LoginResource{}, err
	}
	u.LastLoginAt = sql.NullTime{Time: now, Valid: true}

	tokens, err := s.issue(u, perms, session.ID, refresh)
	if err != nil {
		return LoginResource{}, err
	}
	me, err := identity.NewLoader(s.db, s.q).Me(ctx, u, perms)
	if err != nil {
		return LoginResource{}, err
	}
	return LoginResource{TokenResource: tokens, User: me}, nil
}

// Refresh rotates the refresh token and issues a new access token. Permissions
// are read again, so role changes apply here.
func (s *Service) Refresh(ctx context.Context, refreshToken string) (TokenResource, error) {
	now := s.now()
	session, err := s.q.GetActiveSessionByHash(ctx, publicdb.GetActiveSessionByHashParams{
		RefreshTokenHash: coreauth.HashOpaqueToken(refreshToken), Now: now,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return TokenResource{}, errSessionInvalid
	}
	if err != nil {
		return TokenResource{}, err
	}
	u, err := s.q.GetUserByID(ctx, session.UserID)
	if errors.Is(err, sql.ErrNoRows) {
		return TokenResource{}, errSessionInvalid
	}
	if err != nil {
		return TokenResource{}, err
	}
	if err := s.canSignIn(ctx, u); err != nil {
		return TokenResource{}, err
	}
	perms, err := s.q.ListUserPermissionCodes(ctx, u.ID)
	if err != nil {
		return TokenResource{}, err
	}
	refresh, refreshHash, err := coreauth.NewOpaqueToken()
	if err != nil {
		return TokenResource{}, err
	}
	err = s.q.RotateSession(ctx, publicdb.RotateSessionParams{
		ID: session.ID, RefreshTokenHash: refreshHash, ExpiresAt: now.Add(s.cfg.Auth.RefreshTokenTTL),
	})
	if err != nil {
		return TokenResource{}, err
	}
	return s.issue(u, perms, session.ID, refresh)
}

// Logout revokes the session of refreshToken, or the caller's current one.
func (s *Service) Logout(ctx context.Context, p *coreauth.Principal, refreshToken string) error {
	now := s.now()
	if refreshToken != "" {
		_, err := s.q.RevokeSessionByHash(ctx, publicdb.RevokeSessionByHashParams{
			RefreshTokenHash: coreauth.HashOpaqueToken(refreshToken), UserID: p.UserID, Now: nt(now),
		})
		return err
	}
	if p.SessionID == 0 {
		return nil
	}
	_, err := s.q.RevokeSession(ctx, publicdb.RevokeSessionParams{ID: p.SessionID, UserID: p.UserID, Now: nt(now)})
	return err
}

// Me returns the caller's user object.
func (s *Service) Me(ctx context.Context, p *coreauth.Principal) (identity.Me, error) {
	u, err := s.q.GetUserByID(ctx, p.UserID)
	if errors.Is(err, sql.ErrNoRows) {
		return identity.Me{}, httpx.Unauthenticated("user no longer exists")
	}
	if err != nil {
		return identity.Me{}, err
	}
	return identity.NewLoader(s.db, s.q).Me(ctx, u, nil)
}

// ForgotPassword emails a reset link when the email belongs to an active user.
// It never says whether it did.
func (s *Service) ForgotPassword(ctx context.Context, email string) error {
	u, err := s.q.GetUserByEmail(ctx, email)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !u.IsActive) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.SendResetLink(ctx, u)
}

// SendResetLink makes older links of the user useless and emails a new one.
func (s *Service) SendResetLink(ctx context.Context, u publicdb.User) error {
	token, hash, err := coreauth.NewOpaqueToken()
	if err != nil {
		return err
	}
	now := s.now()
	err = s.inTx(ctx, func(q *publicdb.Queries) error {
		if err := q.InvalidatePasswordResets(ctx, publicdb.InvalidatePasswordResetsParams{UserID: u.ID, Now: nt(now)}); err != nil {
			return err
		}
		return q.CreatePasswordReset(ctx, publicdb.CreatePasswordResetParams{
			UserID: u.ID, TokenHash: hash, ExpiresAt: now.Add(s.cfg.Auth.PasswordResetTTL), Now: now,
		})
	})
	if err != nil {
		return err
	}
	link := s.cfg.App.FrontendURL + "/reset-password/" + token
	return s.mailer.Send(ctx, mail.Message{
		To:      u.Email,
		Subject: s.cfg.App.Name + ": reset your password",
		Body: "Hello " + u.Name + ",\n\nOpen this link to set a new password (valid for " +
			s.cfg.Auth.PasswordResetTTL.String() + "):\n" + link + "\n\nIf you did not ask for this, ignore this email.",
	})
}

// CheckResetToken backs GET /auth/reset-password/{token}.
func (s *Service) CheckResetToken(ctx context.Context, token string) (ResetTokenResource, error) {
	r, err := s.validReset(ctx, token)
	if err != nil {
		return ResetTokenResource{}, err
	}
	return ResetTokenResource{Email: MaskEmail(r.Email), ExpiresAt: tsPlatform(r.ExpiresAt)}, nil
}

// ResetPassword sets the new password, uses up the token and signs the user out everywhere.
func (s *Service) ResetPassword(ctx context.Context, token, password string) error {
	r, err := s.validReset(ctx, token)
	if err != nil {
		return err
	}
	hash, err := coreauth.HashPassword(password)
	if err != nil {
		return err
	}
	now := s.now()
	return s.inTx(ctx, func(q *publicdb.Queries) error {
		if err := q.UpdateUserPassword(ctx, publicdb.UpdateUserPasswordParams{ID: r.UserID, PasswordHash: hash, Now: now}); err != nil {
			return err
		}
		if err := q.MarkPasswordResetUsed(ctx, publicdb.MarkPasswordResetUsedParams{ID: r.ID, Now: nt(now)}); err != nil {
			return err
		}
		return q.RevokeAllSessions(ctx, publicdb.RevokeAllSessionsParams{UserID: r.UserID, Now: nt(now)})
	})
}

// ChangePassword checks the current password, sets the new one and signs out other devices.
func (s *Service) ChangePassword(ctx context.Context, p *coreauth.Principal, current, password string) error {
	u, err := s.q.GetUserByID(ctx, p.UserID)
	if err != nil {
		return err
	}
	if !coreauth.CheckPassword(u.PasswordHash, current) {
		return httpx.FieldError("current_password", "current password is incorrect")
	}
	hash, err := coreauth.HashPassword(password)
	if err != nil {
		return err
	}
	now := s.now()
	return s.inTx(ctx, func(q *publicdb.Queries) error {
		if err := q.UpdateUserPassword(ctx, publicdb.UpdateUserPasswordParams{ID: u.ID, PasswordHash: hash, Now: now}); err != nil {
			return err
		}
		_, err := q.RevokeOtherSessions(ctx, publicdb.RevokeOtherSessionsParams{UserID: u.ID, KeepID: p.SessionID, Now: nt(now)})
		return err
	})
}

// Sessions lists the caller's active sessions.
func (s *Service) Sessions(ctx context.Context, p *coreauth.Principal) ([]SessionResource, error) {
	rows, err := s.q.ListActiveSessions(ctx, publicdb.ListActiveSessionsParams{UserID: p.UserID, Now: s.now()})
	if err != nil {
		return nil, err
	}
	tz, err := s.timezone(ctx, p)
	if err != nil {
		return nil, err
	}
	out := make([]SessionResource, len(rows))
	for i, r := range rows {
		out[i] = NewSessionResource(r, p.SessionID, tz)
	}
	return out, nil
}

// RevokeSession logs out one of the caller's devices.
func (s *Service) RevokeSession(ctx context.Context, p *coreauth.Principal, id int64) error {
	n, err := s.q.RevokeSession(ctx, publicdb.RevokeSessionParams{ID: id, UserID: p.UserID, Now: nt(s.now())})
	if err != nil {
		return err
	}
	if n == 0 {
		return httpx.NotFound("session not found")
	}
	return nil
}

// LogoutOthers revokes every session of the caller except the current one.
func (s *Service) LogoutOthers(ctx context.Context, p *coreauth.Principal) (int64, error) {
	return s.q.RevokeOtherSessions(ctx, publicdb.RevokeOtherSessionsParams{UserID: p.UserID, KeepID: p.SessionID, Now: nt(s.now())})
}

// ---------- helpers ----------

// canSignIn: active user, and for clinic users an active clinic.
func (s *Service) canSignIn(ctx context.Context, u publicdb.User) error {
	if !u.IsActive {
		return errUserInactive
	}
	if !u.ClinicID.Valid {
		return nil
	}
	c, err := s.q.GetClinicTenant(ctx, u.ClinicID.Int64)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && c.Status != publicdb.ClinicStatusActive) {
		return errClinicSuspended
	}
	return err
}

func (s *Service) issue(u publicdb.User, perms []string, sessionID int64, refresh string) (TokenResource, error) {
	var clinicID *int64
	if u.ClinicID.Valid {
		clinicID = &u.ClinicID.Int64
	}
	access, _, err := s.jwt.Issue(u.ID, clinicID, perms, sessionID)
	if err != nil {
		return TokenResource{}, err
	}
	return TokenResource{
		AccessToken:  access,
		RefreshToken: refresh,
		TokenType:    "Bearer",
		ExpiresIn:    int64(s.jwt.TTL().Seconds()),
	}, nil
}

func (s *Service) validReset(ctx context.Context, token string) (publicdb.GetValidPasswordResetRow, error) {
	r, err := s.q.GetValidPasswordReset(ctx, publicdb.GetValidPasswordResetParams{
		TokenHash: coreauth.HashOpaqueToken(token), Now: s.now(),
	})
	if errors.Is(err, sql.ErrNoRows) {
		return r, httpx.FieldError("token", "reset link is invalid, expired or already used")
	}
	return r, err
}

func (s *Service) timezone(ctx context.Context, p *coreauth.Principal) (string, error) {
	if p.ClinicID == nil {
		return "", nil // format falls back to the platform timezone
	}
	c, err := s.q.GetClinicTenant(ctx, *p.ClinicID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return c.Timezone, err
}

func (s *Service) inTx(ctx context.Context, fn func(q *publicdb.Queries) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after commit
	if err := fn(s.q.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit()
}

func text(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func tsPlatform(t time.Time) string { return t.In(formatLocation()).Format("2006-01-02T15:04:05") }

func nt(t time.Time) sql.NullTime { return sql.NullTime{Time: t, Valid: true} }
