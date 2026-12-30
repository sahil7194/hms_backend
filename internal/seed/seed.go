// Package seed writes data into a migrated database.
//
//	Reference(…)  permissions, platform roles, subscription plans – every environment, safe to re-run
//	Demo(…)       the demo world of the frontend mock (hms/frontend src/app/core/mock):
//	              platform users, 2 clinics with billing history, Sunrise Clinic staff, doctors, patients, medicines.
//	              Dev / staging only: the passwords are the published demo ones.
package seed

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"hms_backend/internal/core/perm"
	"hms_backend/internal/database"
	"hms_backend/internal/store/publicdb"
)

// Permissions upserts every code from internal/core/perm in one transaction.
func Permissions(ctx context.Context, db *database.DB, now time.Time) (int, error) {
	all := perm.All()
	err := inTx(ctx, db, func(q *publicdb.Queries) error {
		for _, p := range all {
			err := q.UpsertPermission(ctx, publicdb.UpsertPermissionParams{
				Code:        p.Code,
				Module:      p.Module,
				Scope:       publicdb.PermissionScope(p.Scope),
				Description: sql.NullString{String: describe(p.Code), Valid: true},
				Now:         now,
			})
			if err != nil {
				return err
			}
		}
		return nil
	})
	return len(all), err
}

// platformRoles mirror the frontend mock (identity.ts).
func platformRoles() []perm.RoleDef {
	var viewOnly []string
	for _, c := range perm.Codes(perm.ScopePlatform) {
		if strings.HasSuffix(c, ".view") {
			viewOnly = append(viewOnly, c)
		}
	}
	return []perm.RoleDef{
		{Code: "platform_admin", Name: "Platform Admin", Description: "Full access to the platform", Perms: perm.Codes(perm.ScopePlatform)},
		{Code: "platform_support", Name: "Platform Support", Description: "Read-only help desk", Perms: viewOnly},
		{Code: "platform_accounts", Name: "Platform Accounts", Description: "Plans, coupons, subscriptions and invoices", Perms: []string{
			perm.PlatformClinicView, perm.PlatformPlanView, perm.PlatformPlanCreate, perm.PlatformPlanUpdate,
			perm.PlatformCouponView, perm.PlatformCouponCreate, perm.PlatformCouponUpdate,
			perm.PlatformSubscriptionManage, perm.PlatformInvoiceView, perm.PlatformInvoiceManage,
		}},
	}
}

type planDef struct {
	code, name, description, price string
	months                         int16
	maxDoctors, maxUsers           int32 // 0 = unlimited
	features                       string
	active                         bool
}

// plans mirror the frontend mock (billing-store.ts).
var plans = []planDef{
	{"starter", "Starter", "Single-doctor clinics", "4999.00", 12, 1, 4, `{"online_booking":false,"sms_reminders":false,"multi_doctor_queue":false,"priority_support":false}`, true},
	{"pro", "Pro", "Up to 5 doctors", "11999.00", 12, 5, 15, `{"online_booking":true,"sms_reminders":false,"multi_doctor_queue":true,"priority_support":false}`, true},
	{"enterprise", "Enterprise", "Unlimited doctors and users", "29999.00", 12, 0, 0, `{"online_booking":true,"sms_reminders":true,"multi_doctor_queue":true,"priority_support":true}`, true},
	{"trial", "Trial", "All features, 30 days", "0.00", 1, 1, 3, `{"online_booking":true,"sms_reminders":true,"multi_doctor_queue":true,"priority_support":false}`, true},
	{"legacy_basic", "Basic (2025)", "Retired plan", "3499.00", 12, 1, 3, `{"online_booking":false,"sms_reminders":false,"multi_doctor_queue":false,"priority_support":false}`, false},
}

// Reference seeds what every environment needs. Safe to re-run.
func Reference(ctx context.Context, db *database.DB, now time.Time, log func(string, ...any)) error {
	n, err := Permissions(ctx, db, now)
	if err != nil {
		return err
	}
	log("permissions: %d upserted", n)

	err = inTx(ctx, db, func(q *publicdb.Queries) error {
		for _, def := range platformRoles() {
			if _, err := ensureRole(ctx, q, nil, def, true, now); err != nil {
				return err
			}
		}
		for _, p := range plans {
			_, err := q.UpsertPlan(ctx, publicdb.UpsertPlanParams{
				Code: p.code, Name: p.name, Description: sql.NullString{String: p.description, Valid: true},
				Price: p.price, ValidityMonths: p.months, MaxDoctors: limit(p.maxDoctors), MaxUsers: limit(p.maxUsers),
				Features: p.features, IsActive: p.active, Now: now,
			})
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	log("platform roles: %d, plans: %d", len(platformRoles()), len(plans))
	return nil
}

// ensureRole returns the role with def.Code (creating it with its permissions if missing).
func ensureRole(ctx context.Context, q *publicdb.Queries, clinicID *int64, def perm.RoleDef, system bool, now time.Time) (int64, error) {
	cid := sql.NullInt64{}
	if clinicID != nil {
		cid = sql.NullInt64{Int64: *clinicID, Valid: true}
	}
	r, err := q.GetRoleByCode(ctx, publicdb.GetRoleByCodeParams{ClinicID: cid, Code: def.Code})
	if err == nil {
		return r.ID, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	r, err = q.CreateRole(ctx, publicdb.CreateRoleParams{
		ClinicID: cid, Code: def.Code, Name: def.Name,
		Description: sql.NullString{String: def.Description, Valid: def.Description != ""},
		IsSystem:    system, Now: now,
	})
	if err != nil {
		return 0, err
	}
	for _, code := range def.Perms {
		if err := q.GrantPermission(ctx, publicdb.GrantPermissionParams{RoleID: r.ID, Code: code, Now: now}); err != nil {
			return 0, err
		}
	}
	return r.ID, nil
}

// describe turns "patient.create" into "Create patients" (same wording as the frontend).
func describe(code string) string {
	special := map[string]string{
		"patient.create": "Register patients", "doctor.schedule": "Manage doctor schedules", "doctor.leave": "Manage doctor leaves",
		"queue.manage": "Manage queue tokens", "queue.call_next": "Call next token", "vitals.record": "Record vitals",
		"platform.subscription.manage": "Manage subscriptions", "platform.invoice.manage": "Manage invoices and payments",
	}
	if s, ok := special[code]; ok {
		return s
	}
	nouns := map[string]string{
		"user": "users", "role": "roles", "settings": "clinic settings", "billing": "subscription & invoices",
		"doctor": "doctors", "patient": "patients", "appointment": "appointments", "queue": "queue",
		"consultation": "consultations", "vitals": "vitals", "medicine": "medicines",
		"clinic": "clinics", "plan": "plans", "coupon": "coupons", "lead": "leads", "campaign": "campaigns", "invoice": "invoices", "subscription": "subscriptions",
	}
	verbs := map[string]string{"view": "View", "create": "Create", "update": "Edit", "delete": "Delete", "cancel": "Cancel"}
	parts := strings.Split(strings.TrimPrefix(code, "platform."), ".")
	if len(parts) != 2 {
		return code
	}
	verb, noun := verbs[parts[1]], nouns[parts[0]]
	if verb == "" || noun == "" {
		return code
	}
	return verb + " " + noun
}

func limit(n int32) sql.NullInt32 { return sql.NullInt32{Int32: n, Valid: n > 0} }

func inTx(ctx context.Context, db *database.DB, fn func(q *publicdb.Queries) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after commit
	if err := fn(publicdb.New(tx)); err != nil {
		return err
	}
	return tx.Commit()
}
