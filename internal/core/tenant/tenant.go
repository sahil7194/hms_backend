// Package tenant scopes clinic (Part C) work to the caller's clinic schema.
//
// PostgreSQL: one schema per clinic (clinic_<id>). Every tenant query runs in a
// transaction whose search_path is set to "<schema>, public" with set_config(..., true),
// so it resets on commit/rollback and never leaks to another request on a pooled connection.
//
// SQLite (tests, local dev): no schemas. Tenant tables live in the same database,
// so there is effectively one clinic and no isolation between clinics.
package tenant

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"

	"hms_backend/internal/database"
	"hms_backend/internal/store/clinicdb"
)

var schemaPattern = regexp.MustCompile(`^clinic_[0-9]+$`)

// Tenant is the clinic the current request works in.
type Tenant struct {
	ClinicID int64
	Schema   string
	Timezone string
}

type ctxKey struct{}

func With(ctx context.Context, t *Tenant) context.Context { return context.WithValue(ctx, ctxKey{}, t) }

// From returns the request's tenant; ok is false outside tenant routes.
func From(ctx context.Context) (*Tenant, bool) {
	t, ok := ctx.Value(ctxKey{}).(*Tenant)
	return t, ok && t != nil
}

// SchemaName is the schema for a clinic id: clinic_000123.
func SchemaName(clinicID int64) string { return fmt.Sprintf("clinic_%06d", clinicID) }

func ValidSchema(s string) bool { return schemaPattern.MatchString(s) }

// Tx runs fn in a transaction scoped to the request's clinic and commits when
// fn returns nil. Use it for every Part C read and write.
func Tx(ctx context.Context, d *database.DB, fn func(q *clinicdb.Queries) error) error {
	t, ok := From(ctx)
	if !ok {
		return fmt.Errorf("tenant.Tx called outside a tenant route")
	}
	return TxSchema(ctx, d, t.Schema, fn)
}

// TxSchema is Tx for a clinic named explicitly, for code outside tenant routes
// (login looking up the doctor profile, platform screens, the seeder).
func TxSchema(ctx context.Context, d *database.DB, schema string, fn func(q *clinicdb.Queries) error) error {
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after commit

	if err := scope(ctx, d, tx, schema); err != nil {
		return err
	}
	if err := fn(clinicdb.New(tx)); err != nil {
		return err
	}
	return tx.Commit()
}

// Bind points an open transaction at a clinic schema, for the few writes that touch
// public and clinic tables together. Public tables stay reachable by name.
func Bind(ctx context.Context, d *database.DB, tx *sql.Tx, schema string) (*clinicdb.Queries, error) {
	if err := scope(ctx, d, tx, schema); err != nil {
		return nil, err
	}
	return clinicdb.New(tx), nil
}

func scope(ctx context.Context, d *database.DB, tx *sql.Tx, schema string) error {
	if !d.IsPostgres() {
		return nil
	}
	if !ValidSchema(schema) {
		return fmt.Errorf("invalid tenant schema %q", schema)
	}
	_, err := tx.ExecContext(ctx, "SELECT set_config('search_path', $1, true)", schema+", public")
	return err
}
