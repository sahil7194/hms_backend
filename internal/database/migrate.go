package database

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database"
	pgxmigrate "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	sqlitemigrate "github.com/golang-migrate/migrate/v4/database/sqlite"
	"github.com/golang-migrate/migrate/v4/source/iofs"

	"hms_backend/db"
)

// Set names a migration folder: db/migrations/<driver>/<set>.
type Set string

const (
	Public Set = "public"
	Tenant Set = "tenant"
)

// migrationsTable keeps the two sets apart; on SQLite they share one database.
func (s Set) migrationsTable() string {
	if s == Tenant {
		return "tenant_schema_migrations"
	}
	return "schema_migrations"
}

// Migrator wraps golang-migrate for one set on one connection pool.
//
// On PostgreSQL the pool decides where tables go: public uses the default
// search_path; for a clinic use a pool opened with search_path=clinic_<id>,public
// (see tenant.Provision).
type Migrator struct {
	m *migrate.Migrate
}

func NewMigrator(d *DB, set Set) (*Migrator, error) {
	src, err := fs.Sub(db.Migrations, "migrations/"+d.Driver+"/"+string(set))
	if err != nil {
		return nil, err
	}
	source, err := iofs.New(src, ".")
	if err != nil {
		return nil, fmt.Errorf("migrations %s/%s: %w", d.Driver, set, err)
	}
	driver, err := migrateDriver(d, set)
	if err != nil {
		return nil, err
	}
	m, err := migrate.NewWithInstance("iofs", source, d.Driver, driver)
	if err != nil {
		return nil, err
	}
	return &Migrator{m: m}, nil
}

func migrateDriver(d *DB, set Set) (database.Driver, error) {
	if d.IsSQLite() {
		return sqlitemigrate.WithInstance(d.DB, &sqlitemigrate.Config{MigrationsTable: set.migrationsTable()})
	}
	return pgxmigrate.WithInstance(d.DB, &pgxmigrate.Config{MigrationsTable: set.migrationsTable()})
}

// Up applies all pending migrations. No pending migrations is not an error.
func (mg *Migrator) Up() error { return ignoreNoChange(mg.m.Up()) }

// Down rolls back one migration.
func (mg *Migrator) Down() error { return ignoreNoChange(mg.m.Steps(-1)) }

// Force sets the version after a failed (dirty) migration has been fixed by hand.
func (mg *Migrator) Force(version int) error { return mg.m.Force(version) }

// Version reports the current version; 0 when nothing has run.
func (mg *Migrator) Version() (version uint, dirty bool, err error) {
	v, d, err := mg.m.Version()
	if errors.Is(err, migrate.ErrNilVersion) {
		return 0, false, nil
	}
	return v, d, err
}

func ignoreNoChange(err error) error {
	if errors.Is(err, migrate.ErrNoChange) {
		return nil
	}
	return err
}

// MigrateUp runs the given sets in order on d.
func MigrateUp(d *DB, sets ...Set) error {
	for _, s := range sets {
		mg, err := NewMigrator(d, s)
		if err != nil {
			return err
		}
		if err := mg.Up(); err != nil {
			return fmt.Errorf("migrate %s: %w", s, err)
		}
	}
	return nil
}
