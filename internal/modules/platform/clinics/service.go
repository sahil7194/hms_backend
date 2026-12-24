package clinics

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"strconv"
	"time"

	"hms_backend/internal/config"
	coreauth "hms_backend/internal/core/auth"
	"hms_backend/internal/core/format"
	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/perm"
	"hms_backend/internal/core/tenant"
	"hms_backend/internal/database"
	"hms_backend/internal/modules/identity"
	"hms_backend/internal/store/clinicdb"
	"hms_backend/internal/store/publicdb"
)

// Service is clinic onboarding and management (api_contract_v2 §B1).
type Service struct {
	cfg config.DB
	db  *database.DB
	q   *publicdb.Queries
	now func() time.Time
}

func NewService(cfg config.DB, db *database.DB, q *publicdb.Queries) *Service {
	return &Service{cfg: cfg, db: db, q: q, now: func() time.Time { return time.Now().UTC() }}
}

// AdminUser is the clinic's first user (role clinic_admin).
type AdminUser struct {
	Name        string
	Email       string
	PhoneNumber string
	Password    string
}

// OnboardInput is everything needed to create a clinic.
type OnboardInput struct {
	Profile   ProfileFields
	Slug      string
	PlanID    int64
	Admin     AdminUser
	CreatedBy *int64 // platform user doing it; nil from the seeder
}

// Onboard creates the clinic and everything it starts with, then its schema:
//
//  1. one transaction in public: clinic (status provisioning), first subscription,
//     default roles with permissions, admin user with role clinic_admin;
//  2. tenant.Provision: CREATE SCHEMA clinic_<id> + tenant migrations (settings row included);
//  3. status → active.
//
// If step 2 fails the clinic stays "provisioning" and the error is returned as
// provisionErr (the clinic exists; POST …/retry-provisioning finishes it).
func (s *Service) Onboard(ctx context.Context, in OnboardInput) (clinicID int64, provisionErr, err error) {
	plan, err := s.q.GetPlan(ctx, in.PlanID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !plan.IsActive) {
		return 0, nil, httpx.FieldError("subscription_plan_id", "selected plan does not exist or is no longer sold")
	}
	if err != nil {
		return 0, nil, err
	}
	hash, err := coreauth.HashPassword(in.Admin.Password)
	if err != nil {
		return 0, nil, err
	}
	now := s.now()
	p := in.Profile

	err = s.inTx(ctx, func(q *publicdb.Queries) error {
		// schema_name is derived from the id, which only exists after the insert:
		// insert with a unique placeholder, then set the real name.
		placeholder, err := placeholderSchema()
		if err != nil {
			return err
		}
		c, err := q.CreateClinic(ctx, publicdb.CreateClinicParams{
			Name:        *p.Name,
			Slug:        in.Slug,
			OrgType:     publicdb.OrgType(*p.OrgType),
			SchemaName:  placeholder,
			Status:      publicdb.ClinicStatusProvisioning,
			Timezone:    *p.Timezone,
			Email:       text(p.Email),
			PhoneNumber: text(p.PhoneNumber),
			Address:     text(p.Address),
			City:        text(p.City),
			State:       text(p.State),
			PinCode:     text(p.PinCode),
			Gstin:       text(p.Gstin),
			Now:         now,
		})
		if err != nil {
			return err
		}
		clinicID = c.ID
		if err := q.SetClinicSchemaName(ctx, publicdb.SetClinicSchemaNameParams{ID: c.ID, SchemaName: tenant.SchemaName(c.ID)}); err != nil {
			return err
		}
		if err := s.firstSubscription(ctx, q, c, plan, now); err != nil {
			return err
		}
		adminRole, err := CreateDefaultRoles(ctx, q, c.ID, now)
		if err != nil {
			return err
		}
		admin, err := q.CreateUser(ctx, publicdb.CreateUserParams{
			ClinicID:     sql.NullInt64{Int64: c.ID, Valid: true},
			Name:         in.Admin.Name,
			Email:        in.Admin.Email,
			PhoneNumber:  text(&in.Admin.PhoneNumber),
			PasswordHash: hash,
			IsActive:     true,
			CreatedBy:    nullID(in.CreatedBy),
			Now:          now,
		})
		if err != nil {
			return adminUserError(err)
		}
		return q.AssignUserRole(ctx, publicdb.AssignUserRoleParams{
			UserID: admin.ID, RoleID: adminRole, CreatedBy: nullID(in.CreatedBy), Now: now,
		})
	})
	if err != nil {
		return 0, nil, err
	}
	return clinicID, s.Provision(ctx, clinicID), nil
}

// Provision creates/updates the clinic schema and activates the clinic. Only for
// clinics still "provisioning"; safe to repeat.
func (s *Service) Provision(ctx context.Context, clinicID int64) error {
	c, err := s.q.GetClinic(ctx, clinicID)
	if err != nil {
		return err
	}
	if c.Status != publicdb.ClinicStatusProvisioning {
		return httpx.Conflict(httpx.CodeConflict, "clinic is already provisioned")
	}
	if err := tenant.Provision(ctx, s.cfg, s.db, c.SchemaName); err != nil {
		slog.ErrorContext(ctx, "clinic provisioning failed", "clinic_id", c.ID, "schema", c.SchemaName, "err", err)
		return fmt.Errorf("provision %s: %w", c.SchemaName, err)
	}
	return s.q.UpdateClinicStatus(ctx, publicdb.UpdateClinicStatusParams{
		ID: c.ID, Status: publicdb.ClinicStatusActive, Now: s.now(),
	})
}

func (s *Service) firstSubscription(ctx context.Context, q *publicdb.Queries, c publicdb.Clinic, plan publicdb.SubscriptionPlan, now time.Time) error {
	from := format.Today(c.Timezone)
	till := from.AddDate(0, int(plan.ValidityMonths), -1)
	status := publicdb.SubscriptionStatusActive
	if price, _ := strconv.ParseFloat(plan.Price, 64); price == 0 {
		status = publicdb.SubscriptionStatusTrial
	}
	sub, err := q.CreateSubscription(ctx, publicdb.CreateSubscriptionParams{
		ClinicID:           c.ID,
		SubscriptionPlanID: plan.ID,
		Status:             status,
		Price:              plan.Price,
		MaxDoctors:         plan.MaxDoctors,
		MaxUsers:           plan.MaxUsers,
		ValidFrom:          from,
		ValidTill:          till,
		AutoRenew:          false,
		Now:                now,
	})
	if err != nil {
		return err
	}
	return q.SetClinicCurrentSubscription(ctx, publicdb.SetClinicCurrentSubscriptionParams{
		ID: c.ID, SubscriptionID: sql.NullInt64{Int64: sub.ID, Valid: true}, Now: now,
	})
}

// CreateDefaultRoles copies the §D2 role templates into a clinic and returns
// the clinic_admin role id. Used by onboarding and the seeder.
func CreateDefaultRoles(ctx context.Context, q *publicdb.Queries, clinicID int64, now time.Time) (adminRoleID int64, err error) {
	for _, def := range perm.DefaultClinicRoles() {
		role, err := q.CreateRole(ctx, publicdb.CreateRoleParams{
			ClinicID:    sql.NullInt64{Int64: clinicID, Valid: true},
			Code:        def.Code,
			Name:        def.Name,
			Description: sql.NullString{String: def.Description, Valid: def.Description != ""},
			IsSystem:    true,
			Now:         now,
		})
		if err != nil {
			return 0, err
		}
		for _, code := range def.Perms {
			if err := q.GrantPermission(ctx, publicdb.GrantPermissionParams{RoleID: role.ID, Code: code, Now: now}); err != nil {
				return 0, err
			}
		}
		if def.Code == "clinic_admin" {
			adminRoleID = role.ID
		}
	}
	return adminRoleID, nil
}

// Get returns one clinic with stats.
func (s *Service) Get(ctx context.Context, id int64) (DetailResource, error) {
	c, err := s.q.GetClinic(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return DetailResource{}, httpx.NotFound("clinic not found")
	}
	if err != nil {
		return DetailResource{}, err
	}
	res := DetailResource{Resource: NewResource(c)}
	if res.Stats.Users, err = s.q.CountClinicUsers(ctx, publicdb.CountClinicUsersParams{ClinicID: sql.NullInt64{Int64: id, Valid: true}}); err != nil {
		return DetailResource{}, err
	}
	// The clinic schema exists once provisioning finished (it is kept after closing).
	if c.Status != publicdb.ClinicStatusProvisioning {
		err = tenant.TxSchema(ctx, s.db, c.SchemaName, func(q *clinicdb.Queries) error {
			var err error
			if res.Stats.Doctors, err = q.CountDoctors(ctx); err != nil {
				return err
			}
			res.Stats.Patients, err = q.CountPatients(ctx)
			return err
		})
		if err != nil {
			return DetailResource{}, err
		}
	}
	return res, nil
}

// ListParams are the §B1.3 list filters.
type ListParams struct {
	Search, Status, OrgType sql.NullString
	Sort                    string
	Limit, Offset           int32
}

func (s *Service) List(ctx context.Context, p ListParams) ([]Resource, int64, error) {
	rows, err := s.q.ListClinics(ctx, publicdb.ListClinicsParams{
		Search: p.Search, Status: p.Status, OrgType: p.OrgType, Sort: p.Sort, Limit: p.Limit, Offset: p.Offset,
	})
	if err != nil {
		return nil, 0, err
	}
	total, err := s.q.CountClinics(ctx, publicdb.CountClinicsParams{Search: p.Search, Status: p.Status, OrgType: p.OrgType})
	if err != nil {
		return nil, 0, err
	}
	out := make([]Resource, len(rows))
	for i, r := range rows {
		out[i] = NewResource(publicdb.GetClinicRow(r))
	}
	return out, total, nil
}

// Update saves the profile fields. keepOrgType is set for /clinic/profile, where
// org_type cannot change.
func (s *Service) Update(ctx context.Context, id int64, f ProfileFields, keepOrgType bool) (Resource, error) {
	c, err := s.q.GetClinic(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return Resource{}, httpx.NotFound("clinic not found")
	}
	if err != nil {
		return Resource{}, err
	}
	orgType := c.OrgType
	if !keepOrgType && f.OrgType != nil {
		orgType = publicdb.OrgType(*f.OrgType)
	}
	_, err = s.q.UpdateClinic(ctx, publicdb.UpdateClinicParams{
		ID:          id,
		Name:        *f.Name,
		OrgType:     orgType,
		Timezone:    *f.Timezone,
		Email:       text(f.Email),
		PhoneNumber: text(f.PhoneNumber),
		Address:     text(f.Address),
		City:        text(f.City),
		State:       text(f.State),
		PinCode:     text(f.PinCode),
		Gstin:       text(f.Gstin),
		Now:         s.now(),
	})
	if err != nil {
		return Resource{}, err
	}
	return s.resource(ctx, id)
}

// ChangeStatus applies §B1.4: active ↔ suspended, anything → closed. Closed is final.
func (s *Service) ChangeStatus(ctx context.Context, id int64, to, reason string) (Resource, error) {
	c, err := s.q.GetClinic(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return Resource{}, httpx.NotFound("clinic not found")
	}
	if err != nil {
		return Resource{}, err
	}
	from := c.Status
	target := publicdb.ClinicStatus(to)
	switch {
	case from == target:
		return Resource{}, httpx.Conflict(httpx.CodeConflict, "clinic is already "+to)
	case from == publicdb.ClinicStatusClosed:
		return Resource{}, httpx.Conflict(httpx.CodeConflict, "a closed clinic cannot change status")
	case target == publicdb.ClinicStatusClosed:
	case from == publicdb.ClinicStatusProvisioning:
		return Resource{}, httpx.Conflict(httpx.CodeConflict, "clinic is still provisioning; use retry-provisioning")
	}
	if err := s.q.UpdateClinicStatus(ctx, publicdb.UpdateClinicStatusParams{ID: id, Status: target, Now: s.now()}); err != nil {
		return Resource{}, err
	}
	slog.InfoContext(ctx, "clinic status changed", "clinic_id", id, "from", from, "to", target, "reason", reason)
	return s.resource(ctx, id)
}

// Delete soft-deletes a closed clinic. Its schema is kept.
func (s *Service) Delete(ctx context.Context, id int64) error {
	c, err := s.q.GetClinic(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return httpx.NotFound("clinic not found")
	}
	if err != nil {
		return err
	}
	if c.Status != publicdb.ClinicStatusClosed {
		return httpx.Conflict(httpx.CodeConflict, "close the clinic before deleting it")
	}
	return s.q.SoftDeleteClinic(ctx, publicdb.SoftDeleteClinicParams{ID: id, Now: sql.NullTime{Time: s.now(), Valid: true}})
}

// Users lists a clinic's staff (§A2.2 objects).
func (s *Service) Users(ctx context.Context, clinicID int64, search sql.NullString, active sql.NullBool, limit, offset int32) ([]identity.User, int64, error) {
	if _, err := s.q.GetClinicTenant(ctx, clinicID); errors.Is(err, sql.ErrNoRows) {
		return nil, 0, httpx.NotFound("clinic not found")
	} else if err != nil {
		return nil, 0, err
	}
	cid := sql.NullInt64{Int64: clinicID, Valid: true}
	rows, err := s.q.ListClinicUsers(ctx, publicdb.ListClinicUsersParams{ClinicID: cid, Search: search, IsActive: active, Limit: limit, Offset: offset})
	if err != nil {
		return nil, 0, err
	}
	total, err := s.q.CountClinicUsers(ctx, publicdb.CountClinicUsersParams{ClinicID: cid, Search: search, IsActive: active})
	if err != nil {
		return nil, 0, err
	}
	loader := identity.NewLoader(s.db, s.q)
	out := make([]identity.User, len(rows))
	for i, u := range rows {
		if out[i], err = loader.User(ctx, u); err != nil {
			return nil, 0, err
		}
	}
	return out, total, nil
}

func (s *Service) resource(ctx context.Context, id int64) (Resource, error) {
	c, err := s.q.GetClinic(ctx, id)
	if err != nil {
		return Resource{}, err
	}
	return NewResource(c), nil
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

// adminUserError points unique clashes at the admin_user.* fields of the request.
func adminUserError(err error) error {
	e := httpx.FromDB(err)
	if e == nil || e.Status != http.StatusConflict {
		return err
	}
	for _, f := range []string{"email", "phone_number"} {
		if e.Fields.Has(f) {
			msg := f + " is already used by another user"
			return httpx.Validation(httpx.Errors{"admin_user." + f: {msg}})
		}
	}
	return err
}

// placeholderSchema is a valid, unique-enough schema name used for a moment
// inside the onboarding transaction.
func placeholderSchema() (string, error) {
	n, err := rand.Int(rand.Reader, new(big.Int).Exp(big.NewInt(10), big.NewInt(18), nil))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("clinic_9%018d", n), nil
}

func text(s *string) sql.NullString {
	if s == nil || *s == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: *s, Valid: true}
}

func nullID(id *int64) sql.NullInt64 {
	if id == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: *id, Valid: true}
}
