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
	if !ValidSchema(schema) {
		return fmt.Errorf("invalid tenant schema %q", schema)
	}
	if d.IsSQLite() {
		return database.MigrateUp(d, database.Tenant)
	}

	// schema is validated against ^clinic_[0-9]+$, so quoting is enough here.
	if _, err := d.ExecContext(ctx, `CREATE SCHEMA IF NOT EXISTS "`+schema+`"`); err != nil {
		return fmt.Errorf("create schema %s: %w", schema, err)
	}
	scoped := cfg
	scoped.URL = WithSearchPath(cfg.URL, schema+",public")
	scoped.MaxOpenConns, scoped.MaxIdleConns = 1, 1
	sd, err := database.Open(ctx, scoped)
	if err != nil {
		return err
	}
	defer sd.Close()
	return database.MigrateUp(sd, database.Tenant)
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
