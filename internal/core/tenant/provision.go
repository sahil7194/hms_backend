package tenant

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"hms_backend/internal/config"
	"hms_backend/internal/database"
)

// Provision creates the clinic schema (PostgreSQL) and runs the tenant
// migrations in it. Safe to re-run: it brings an existing schema up to date.
func Provision(ctx context.Context, cfg config.DB, d *database.DB, schema string) error {
	if err := CreateSchema(ctx, d, schema); err != nil {
		return err
	}
	sd, err := OpenScoped(ctx, cfg, d, schema)
	if err != nil {
		return err
	}
	if sd != d {
		defer sd.Close()
	}
	return database.MigrateUp(sd, database.Tenant)
}

// CreateSchema creates the clinic schema if it is missing (no-op on SQLite).
func CreateSchema(ctx context.Context, d *database.DB, schema string) error {
	if !ValidSchema(schema) {
		return fmt.Errorf("invalid tenant schema %q", schema)
	}
	if d.IsSQLite() {
		return nil
	}
	// schema is validated against ^clinic_[0-9]+$, so quoting is enough here.
	if _, err := d.ExecContext(ctx, `CREATE SCHEMA IF NOT EXISTS "`+schema+`"`); err != nil {
		return fmt.Errorf("create schema %s: %w", schema, err)
	}
	return nil
}

// SchemaExists reports whether the clinic schema is there (always true on SQLite).
func SchemaExists(ctx context.Context, d *database.DB, schema string) (bool, error) {
	if d.IsSQLite() {
		return true, nil
	}
	var ok bool
	err := d.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pg_namespace WHERE nspname = $1)`, schema).Scan(&ok)
	return ok, err
}

// OpenScoped opens a one-connection pool whose search_path is "<schema>,public",
// for running tenant migrations in that schema. On SQLite it returns d itself
// (one shared database): do not close it then.
func OpenScoped(ctx context.Context, cfg config.DB, d *database.DB, schema string) (*database.DB, error) {
	if !ValidSchema(schema) {
		return nil, fmt.Errorf("invalid tenant schema %q", schema)
	}
	if d.IsSQLite() {
		return d, nil
	}
	scoped := cfg
	scoped.URL = WithSearchPath(cfg.URL, schema+",public")
	scoped.MaxOpenConns, scoped.MaxIdleConns = 1, 1
	return database.Open(ctx, scoped)
}

// WithSearchPath adds search_path to a PostgreSQL URL or key=value DSN.
func WithSearchPath(dsn, searchPath string) string {
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		u, err := url.Parse(dsn)
		if err == nil {
			q := u.Query()
			q.Set("search_path", searchPath)
			u.RawQuery = q.Encode()
			return u.String()
		}
	}
	return dsn + " search_path=" + searchPath
}
