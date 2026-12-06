package database

import (
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"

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

// Results golang-migrate reports that are not failures; Up/Down/Version
// return them as is so callers can say "nothing to do".
var (
	ErrNoChange   = migrate.ErrNoChange   // Up/Down: nothing to apply or roll back
	ErrNilVersion = migrate.ErrNilVersion // Version: no migration applied yet
)

// Up applies all pending migrations; ErrNoChange when up to date.
func (mg *Migrator) Up() error { return mg.m.Up() }

// Down rolls back every applied migration; ErrNoChange when none is applied.
func (mg *Migrator) Down() error { return mg.m.Down() }

// Steps applies n migrations (n > 0) or rolls back -n (n < 0).
func (mg *Migrator) Steps(n int) error { return mg.m.Steps(n) }

// Force sets the version without running anything, to clear the dirty flag
// after a failed migration was fixed by hand. -1 means "nothing applied".
func (mg *Migrator) Force(version int) error { return mg.m.Force(version) }

// Version reports the current version; ErrNilVersion when nothing has run.
func (mg *Migrator) Version() (version uint, dirty bool, err error) { return mg.m.Version() }

// PreviousVersion returns the migration version just before v in the
// embedded files for driver/set; ok is false when v is the first one.
func PreviousVersion(driver string, set Set, v uint) (prev uint, ok bool) {
	entries, err := fs.ReadDir(db.Migrations, "migrations/"+driver+"/"+string(set))
	if err != nil {
		return 0, false
	}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".up.sql") {
			continue
		}
		n, err := strconv.ParseUint(strings.SplitN(name, "_", 2)[0], 10, 64)
		if err != nil {
			continue
		}
		if uint(n) < v && uint(n) >= prev {
			prev, ok = uint(n), true
		}
	}
	return prev, ok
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
		if err := ignoreNoChange(mg.Up()); err != nil {
			return fmt.Errorf("migrate %s: %w", s, err)
		}
	}
	return nil
}
