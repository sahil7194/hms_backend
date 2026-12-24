// Package identity builds the user objects of api_contract_v2 §A1.1 / §A2.2
// (user + clinic + roles [+ permissions, doctor_id]) for auth and user screens.
package identity

import (
	"context"
	"database/sql"
	"errors"

	"hms_backend/internal/core/format"
	"hms_backend/internal/core/tenant"
	"hms_backend/internal/database"
	"hms_backend/internal/store/clinicdb"
	"hms_backend/internal/store/publicdb"
)

type ClinicRef struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Slug     string `json:"slug"`
	Timezone string `json:"timezone"`
	Status   string `json:"status"`
}

type RoleRef struct {
	ID   int64  `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

// User is the §A2.2 user object.
type User struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	Email       string     `json:"email"`
	PhoneNumber *string    `json:"phone_number"`
	IsActive    bool       `json:"is_active"`
	LastLoginAt *string    `json:"last_login_at"`
	CreatedAt   string     `json:"created_at"`
	UpdatedAt   string     `json:"updated_at"`
	Clinic      *ClinicRef `json:"clinic"`
	Roles       []RoleRef  `json:"roles"`
}

// Me is the §A1.1 login / §A1.4 me object: User plus permissions and doctor_id.
type Me struct {
	User
	Permissions []string `json:"permissions"`
	DoctorID    *int64   `json:"doctor_id"`
}

// Loader reads what the objects need. Clinic lookups are cached per Loader,
// so make one per request.
type Loader struct {
	DB      *database.DB
	Q       *publicdb.Queries
	clinics map[int64]*publicdb.GetClinicRow
}

func NewLoader(db *database.DB, q *publicdb.Queries) *Loader {
	return &Loader{DB: db, Q: q, clinics: map[int64]*publicdb.GetClinicRow{}}
}

func (l *Loader) clinic(ctx context.Context, id sql.NullInt64) (*publicdb.GetClinicRow, error) {
	if !id.Valid {
		return nil, nil
	}
	if c, ok := l.clinics[id.Int64]; ok {
		return c, nil
	}
	c, err := l.Q.GetClinic(ctx, id.Int64)
	if errors.Is(err, sql.ErrNoRows) {
		l.clinics[id.Int64] = nil
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	l.clinics[id.Int64] = &c
	return &c, nil
}

// User builds the §A2.2 object.
func (l *Loader) User(ctx context.Context, u publicdb.User) (User, error) {
	c, err := l.clinic(ctx, u.ClinicID)
	if err != nil {
		return User{}, err
	}
	tz := format.PlatformTZ
	var ref *ClinicRef
	if c != nil {
		tz = c.Timezone
		ref = &ClinicRef{ID: c.ID, Name: c.Name, Slug: c.Slug, Timezone: c.Timezone, Status: string(c.Status)}
	}
	rows, err := l.Q.ListUserRoles(ctx, u.ID)
	if err != nil {
		return User{}, err
	}
	roles := make([]RoleRef, len(rows))
	for i, r := range rows {
		roles[i] = RoleRef{ID: r.ID, Code: r.Code, Name: r.Name}
	}
	return User{
		ID:          u.ID,
		Name:        u.Name,
		Email:       u.Email,
		PhoneNumber: format.NullString(u.PhoneNumber),
		IsActive:    u.IsActive,
		LastLoginAt: format.NullTimestamp(u.LastLoginAt, tz),
		CreatedAt:   format.Timestamp(u.CreatedAt, tz),
		UpdatedAt:   format.Timestamp(u.UpdatedAt, tz),
		Clinic:      ref,
		Roles:       roles,
	}, nil
}

// Me builds the §A1.1 object. perms may be passed when already loaded.
func (l *Loader) Me(ctx context.Context, u publicdb.User, perms []string) (Me, error) {
	base, err := l.User(ctx, u)
	if err != nil {
		return Me{}, err
	}
	if perms == nil {
		if perms, err = l.Q.ListUserPermissionCodes(ctx, u.ID); err != nil {
			return Me{}, err
		}
	}
	me := Me{User: base, Permissions: perms}

	// doctor_id lives in the clinic schema; only active clinics have a usable one.
	c, _ := l.clinic(ctx, u.ClinicID)
	if c != nil && c.Status == publicdb.ClinicStatusActive {
		err := tenant.TxSchema(ctx, l.DB, c.SchemaName, func(q *clinicdb.Queries) error {
			id, err := q.GetDoctorIDByUser(ctx, sql.NullInt64{Int64: u.ID, Valid: true})
			if errors.Is(err, sql.ErrNoRows) {
				return nil
			}
			if err == nil {
				me.DoctorID = &id
			}
			return err
		})
		if err != nil {
			return Me{}, err
		}
	}
	return me, nil
}

// Users builds the §A2.2 object for each row.
func (l *Loader) Users(ctx context.Context, rows []publicdb.User) ([]User, error) {
	out := make([]User, len(rows))
	for i, u := range rows {
		var err error
		if out[i], err = l.User(ctx, u); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Lock serialises changes to the users and roles of one clinic (or of the platform when
// clinicID is nil) until the transaction ends. Take it before reading what you check.
func Lock(ctx context.Context, q *publicdb.Queries, clinicID *int64) error {
	if clinicID == nil {
		_, err := q.LockPlatformAdminRole(ctx)
		return err
	}
	_, err := q.LockClinic(ctx, *clinicID)
	return err
}
