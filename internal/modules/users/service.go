package users

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"time"

	coreauth "hms_backend/internal/core/auth"
	"hms_backend/internal/core/format"
	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/null"
	"hms_backend/internal/core/tenant"
	"hms_backend/internal/database"
	"hms_backend/internal/modules/identity"
	"hms_backend/internal/store/clinicdb"
	"hms_backend/internal/store/publicdb"
)

// Scope is which users a request may touch: one clinic's, or everyone's when ClinicID is nil (SSS).
type Scope struct {
	ClinicID *int64
	Timezone string
	ActorID  int64
}

// ResetSender emails a password reset link (auth.Service).
type ResetSender interface {
	SendResetLink(ctx context.Context, u publicdb.User) error
}

// Service holds the §A2 rules, shared by /users and /platform/users.
type Service struct {
	db    *database.DB
	q     *publicdb.Queries
	reset ResetSender
	now   func() time.Time
}

func NewService(db *database.DB, q *publicdb.Queries, reset ResetSender) *Service {
	return &Service{db: db, q: q, reset: reset, now: func() time.Time { return time.Now().UTC() }}
}

type ListParams struct {
	Search        sql.NullString
	IsActive      sql.NullBool
	RoleID        sql.NullInt64
	ClinicID      sql.NullInt64 // platform only
	IsPlatform    sql.NullBool  // platform only
	Sort          string
	Limit, Offset int32
}

func (s *Service) List(ctx context.Context, sc Scope, p ListParams) ([]identity.User, int64, error) {
	if sc.ClinicID != nil {
		p.ClinicID, p.IsPlatform = null.ID(sc.ClinicID), sql.NullBool{}
	}
	rows, err := s.q.ListUsers(ctx, publicdb.ListUsersParams{
		ClinicID: p.ClinicID, IsPlatform: p.IsPlatform, Search: p.Search, IsActive: p.IsActive, RoleID: p.RoleID,
		Sort: p.Sort, Limit: p.Limit, Offset: p.Offset,
	})
	if err != nil {
		return nil, 0, err
	}
	total, err := s.q.CountUsers(ctx, publicdb.CountUsersParams{
		ClinicID: p.ClinicID, IsPlatform: p.IsPlatform, Search: p.Search, IsActive: p.IsActive, RoleID: p.RoleID,
	})
	if err != nil {
		return nil, 0, err
	}
	out, err := identity.NewLoader(s.db, s.q).Users(ctx, rows)
	return out, total, err
}

func (s *Service) Get(ctx context.Context, sc Scope, id int64) (identity.User, error) {
	u, err := find(ctx, s.q, sc, id)
	if err != nil {
		return identity.User{}, err
	}
	return identity.NewLoader(s.db, s.q).User(ctx, u)
}

func (s *Service) Create(ctx context.Context, sc Scope, in Input) (identity.User, error) {
	if in.Password == nil {
		return identity.User{}, httpx.FieldError("password", "password is required")
	}
	clinicID := sc.ClinicID
	if clinicID == nil && in.ClinicID != nil {
		c, err := s.q.GetClinicTenant(ctx, *in.ClinicID)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && c.Status == publicdb.ClinicStatusClosed) {
			return identity.User{}, httpx.FieldError("clinic_id", "selected clinic does not exist or is closed")
		}
		if err != nil {
			return identity.User{}, err
		}
		clinicID = in.ClinicID
	}
	hash, err := coreauth.HashPassword(*in.Password)
	if err != nil {
		return identity.User{}, err
	}
	active := in.IsActive == nil || *in.IsActive

	var id int64
	err = s.db.InTx(ctx, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		if err := identity.Lock(ctx, q, clinicID); err != nil {
			return err
		}
		if active {
			if err := checkUserLimit(ctx, q, clinicID); err != nil {
				return err
			}
		}
		now := s.now()
		u, err := q.CreateUser(ctx, publicdb.CreateUserParams{
			ClinicID: null.ID(clinicID), Name: *in.Name, Email: *in.Email, PhoneNumber: null.String(in.PhoneNumber),
			PasswordHash: hash, IsActive: active, CreatedBy: null.ID(&sc.ActorID), Now: now,
		})
		if err != nil {
			return err
		}
		id = u.ID
		return setRoles(ctx, q, u, in.RoleIDs, sc.ActorID, now)
	})
	if err != nil {
		return identity.User{}, err
	}
	return s.Get(ctx, sc, id)
}

// Update saves the full user. A new password or deactivation signs the user out everywhere.
func (s *Service) Update(ctx context.Context, sc Scope, id int64, in Input) (identity.User, error) {
	var hash string
	if in.Password != nil {
		var err error
		if hash, err = coreauth.HashPassword(*in.Password); err != nil {
			return identity.User{}, err
		}
	}
	err := s.change(ctx, sc, id, "role_ids", func(q *publicdb.Queries, u publicdb.User, now time.Time) error {
		if sc.ClinicID == nil && in.ClinicID != nil && (!u.ClinicID.Valid || u.ClinicID.Int64 != *in.ClinicID) {
			return httpx.FieldError("clinic_id", "a user cannot be moved to another clinic")
		}
		active := u.IsActive
		if in.IsActive != nil {
			active = *in.IsActive
		}
		if err := s.checkActive(ctx, q, sc, u, active); err != nil {
			return err
		}
		err := q.UpdateUser(ctx, publicdb.UpdateUserParams{
			ID: id, Name: *in.Name, Email: *in.Email, PhoneNumber: null.String(in.PhoneNumber), IsActive: active,
			UpdatedBy: null.ID(&sc.ActorID), Now: now,
		})
		if err != nil {
			return err
		}
		if err := setRoles(ctx, q, u, in.RoleIDs, sc.ActorID, now); err != nil {
			return err
		}
		if in.Password != nil {
			if err := q.UpdateUserPassword(ctx, publicdb.UpdateUserPasswordParams{ID: id, PasswordHash: hash, Now: now}); err != nil {
				return err
			}
		}
		if in.Password != nil || !active {
			return q.RevokeAllSessions(ctx, publicdb.RevokeAllSessionsParams{UserID: id, Now: null.Time(now)})
		}
		return nil
	})
	if err != nil {
		return identity.User{}, err
	}
	return s.Get(ctx, sc, id)
}

func (s *Service) SetActive(ctx context.Context, sc Scope, id int64, active bool) (identity.User, error) {
	err := s.change(ctx, sc, id, "is_active", func(q *publicdb.Queries, u publicdb.User, now time.Time) error {
		if err := s.checkActive(ctx, q, sc, u, active); err != nil {
			return err
		}
		err := q.UpdateUser(ctx, publicdb.UpdateUserParams{
			ID: id, Name: u.Name, Email: u.Email, PhoneNumber: u.PhoneNumber, IsActive: active,
			UpdatedBy: null.ID(&sc.ActorID), Now: now,
		})
		if err != nil || active {
			return err
		}
		return q.RevokeAllSessions(ctx, publicdb.RevokeAllSessionsParams{UserID: id, Now: null.Time(now)})
	})
	if err != nil {
		return identity.User{}, err
	}
	return s.Get(ctx, sc, id)
}

// Delete soft-deletes the user, signs them out and unlinks their doctor profile.
func (s *Service) Delete(ctx context.Context, sc Scope, id int64) error {
	if id == sc.ActorID {
		return invalid("you cannot delete yourself")
	}
	u, err := find(ctx, s.q, sc, id)
	if err != nil {
		return err
	}
	schema := "" // clinic schema to unlink the doctor in, when it exists
	if u.ClinicID.Valid {
		c, err := s.q.GetClinicTenant(ctx, u.ClinicID.Int64)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err == nil && c.Status != publicdb.ClinicStatusProvisioning {
			schema = c.SchemaName
		}
	}
	return s.changeTx(ctx, sc, id, "", func(tx *sql.Tx, q *publicdb.Queries, _ publicdb.User, now time.Time) error {
		if err := q.SoftDeleteUser(ctx, publicdb.SoftDeleteUserParams{ID: id, UpdatedBy: null.ID(&sc.ActorID), Now: null.Time(now)}); err != nil {
			return err
		}
		if err := q.RevokeAllSessions(ctx, publicdb.RevokeAllSessionsParams{UserID: id, Now: null.Time(now)}); err != nil {
			return err
		}
		if schema == "" {
			return nil
		}
		tq, err := tenant.Bind(ctx, s.db, tx, schema)
		if err != nil {
			return err
		}
		return tq.UnlinkDoctorUser(ctx, clinicdb.UnlinkDoctorUserParams{UserID: null.ID(&id), Now: now})
	})
}

func (s *Service) Roles(ctx context.Context, sc Scope, id int64) (RolesResource, error) {
	if _, err := find(ctx, s.q, sc, id); err != nil {
		return RolesResource{}, err
	}
	rows, err := s.q.ListUserRoleAssignments(ctx, id)
	if err != nil {
		return RolesResource{}, err
	}
	out := RolesResource{UserID: id, Roles: make([]AssignedRole, len(rows))}
	for i, r := range rows {
		out.Roles[i] = AssignedRole{
			ID: r.ID, Code: r.Code, Name: r.Name, AssignedAt: format.Timestamp(r.AssignedAt, sc.Timezone),
			AssignedBy: format.Ref(r.AssignedBy, r.AssignedByName),
		}
	}
	return out, nil
}

// SetRoles replaces the full set. New permissions apply at the user's next token refresh.
func (s *Service) SetRoles(ctx context.Context, sc Scope, id int64, roleIDs []int64) (RolesResource, error) {
	err := s.change(ctx, sc, id, "role_ids", func(q *publicdb.Queries, u publicdb.User, now time.Time) error {
		return setRoles(ctx, q, u, roleIDs, sc.ActorID, now)
	})
	if err != nil {
		return RolesResource{}, err
	}
	return s.Roles(ctx, sc, id)
}

func (s *Service) Sessions(ctx context.Context, sc Scope, id int64) ([]SessionResource, error) {
	if _, err := find(ctx, s.q, sc, id); err != nil {
		return nil, err
	}
	rows, err := s.q.ListActiveSessions(ctx, publicdb.ListActiveSessionsParams{UserID: id, Now: s.now()})
	if err != nil {
		return nil, err
	}
	out := make([]SessionResource, len(rows))
	for i, r := range rows {
		out[i] = newSession(r, sc.Timezone)
	}
	return out, nil
}

// RevokeSessions logs the user out everywhere and returns how many sessions that closed.
func (s *Service) RevokeSessions(ctx context.Context, sc Scope, id int64) (int64, error) {
	if _, err := find(ctx, s.q, sc, id); err != nil {
		return 0, err
	}
	// No session has id 0, so "all except 0" is all of them.
	return s.q.RevokeOtherSessions(ctx, publicdb.RevokeOtherSessionsParams{UserID: id, KeepID: 0, Now: null.Time(s.now())})
}

func (s *Service) SendResetLink(ctx context.Context, sc Scope, id int64) error {
	u, err := find(ctx, s.q, sc, id)
	if err != nil {
		return err
	}
	if !u.IsActive {
		return httpx.Conflict(httpx.CodeConflict, "user is inactive; activate them first")
	}
	return s.reset.SendResetLink(ctx, u)
}

// ---------- helpers ----------

func find(ctx context.Context, q *publicdb.Queries, sc Scope, id int64) (publicdb.User, error) {
	u, err := q.GetUserByID(ctx, id)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && sc.ClinicID != nil && u.ClinicID != null.ID(sc.ClinicID)) {
		return publicdb.User{}, httpx.NotFound("user not found")
	}
	return u, err
}

type changeFn func(q *publicdb.Queries, u publicdb.User, now time.Time) error

func (s *Service) change(ctx context.Context, sc Scope, id int64, field string, fn changeFn) error {
	return s.changeTx(ctx, sc, id, field, func(_ *sql.Tx, q *publicdb.Queries, u publicdb.User, now time.Time) error {
		return fn(q, u, now)
	})
}

// changeTx runs fn on a user under the clinic/platform lock and rolls back when it would
// leave them without an active admin. field is where that error is reported ("" = no field).
func (s *Service) changeTx(ctx context.Context, sc Scope, id int64, field string,
	fn func(tx *sql.Tx, q *publicdb.Queries, u publicdb.User, now time.Time) error,
) error {
	u, err := find(ctx, s.q, sc, id)
	if err != nil {
		return err
	}
	var org *int64
	if u.ClinicID.Valid {
		org = &u.ClinicID.Int64
	}
	return s.db.InTx(ctx, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		if err := identity.Lock(ctx, q, org); err != nil {
			return err
		}
		if u, err = find(ctx, q, sc, id); err != nil { // again, now that nobody else can change it
			return err
		}
		before, err := q.CountActiveAdmins(ctx, null.ID(org))
		if err != nil {
			return err
		}
		if err := fn(tx, q, u, s.now()); err != nil {
			return err
		}
		after, err := q.CountActiveAdmins(ctx, null.ID(org))
		if err != nil {
			return err
		}
		if before > 0 && after == 0 {
			msg := "the platform must keep at least one active platform admin"
			if org != nil {
				msg = "the clinic must keep at least one active clinic admin"
			}
			if field == "" {
				return invalid(msg)
			}
			return httpx.FieldError(field, msg)
		}
		return nil
	})
}

func (s *Service) checkActive(ctx context.Context, q *publicdb.Queries, sc Scope, u publicdb.User, active bool) error {
	if !active && u.ID == sc.ActorID {
		return httpx.FieldError("is_active", "you cannot deactivate yourself")
	}
	if active && !u.IsActive && u.ClinicID.Valid {
		return checkUserLimit(ctx, q, &u.ClinicID.Int64)
	}
	return nil
}

// checkUserLimit: one more active user must fit in the clinic's plan (max_users null = unlimited).
func checkUserLimit(ctx context.Context, q *publicdb.Queries, clinicID *int64) error {
	if clinicID == nil {
		return nil
	}
	c, err := q.GetClinicTenant(ctx, *clinicID)
	if err != nil {
		return err
	}
	if !c.CurrentSubscriptionID.Valid {
		return nil
	}
	sub, err := q.GetSubscription(ctx, c.CurrentSubscriptionID.Int64)
	if err != nil || !sub.MaxUsers.Valid {
		return err
	}
	n, err := q.CountUsers(ctx, publicdb.CountUsersParams{ClinicID: null.ID(clinicID), IsActive: sql.NullBool{Bool: true, Valid: true}})
	if err != nil {
		return err
	}
	if n >= int64(sub.MaxUsers.Int32) {
		return httpx.Conflict(httpx.CodePlanLimitReached,
			fmt.Sprintf("the plan allows %d active users; deactivate a user or upgrade the plan", sub.MaxUsers.Int32))
	}
	return nil
}

// setRoles makes roleIDs the user's full set. Each must belong to the user's own clinic
// (or be a platform role for a platform user).
func setRoles(ctx context.Context, q *publicdb.Queries, u publicdb.User, roleIDs []int64, actor int64, now time.Time) error {
	want := make(map[int64]bool, len(roleIDs))
	for _, id := range roleIDs {
		_, err := q.GetRole(ctx, publicdb.GetRoleParams{ID: id, ClinicID: u.ClinicID})
		if errors.Is(err, sql.ErrNoRows) {
			msg := "platform users can only hold platform roles"
			if u.ClinicID.Valid {
				msg = "role does not belong to this clinic"
			}
			return httpx.FieldError("role_ids", msg)
		}
		if err != nil {
			return err
		}
		want[id] = true
	}
	have, err := q.ListUserRoles(ctx, u.ID)
	if err != nil {
		return err
	}
	for _, r := range have {
		if want[r.ID] {
			delete(want, r.ID) // keeps assigned_at
			continue
		}
		if err := q.RemoveUserRole(ctx, publicdb.RemoveUserRoleParams{UserID: u.ID, RoleID: r.ID}); err != nil {
			return err
		}
	}
	for id := range want {
		if err := q.AssignUserRole(ctx, publicdb.AssignUserRoleParams{UserID: u.ID, RoleID: id, CreatedBy: null.ID(&actor), Now: now}); err != nil {
			return err
		}
	}
	return nil
}

func invalid(msg string) error {
	return httpx.NewError(http.StatusUnprocessableEntity, httpx.CodeValidation, msg)
}
