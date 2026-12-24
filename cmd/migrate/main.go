// Command migrate runs database migrations for the public schema and for clinic (tenant) schemas.
//
//	migrate up | down | status | force <version>          public schema
//	migrate reset                                         ERASE everything, create empty tables again
//	migrate tenant up     [all | <clinic_id>]             default all
//	migrate tenant status [all | <clinic_id>]             default all
//	migrate tenant down   <all | clinic_id>               target required
//	migrate tenant force  <version> <clinic_id>           one clinic only
//
// On SQLite there are no schemas: "tenant" acts once on the shared database.
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"

	"github.com/joho/godotenv"

	"hms_backend/internal/config"
	"hms_backend/internal/core/tenant"
	"hms_backend/internal/database"
	"hms_backend/internal/store/publicdb"
)

const usage = `usage:
  migrate up | down | status | force <version>
  migrate reset
  migrate tenant up     [all | <clinic_id>]
  migrate tenant status [all | <clinic_id>]
  migrate tenant down   <all | clinic_id>
  migrate tenant force  <version> <clinic_id>`

var errUsage = errors.New(usage)

func main() {
	if err := godotenv.Load(); err != nil {
		fmt.Println("Error loading .env:", err)
	}
	if len(os.Args) < 2 {
		fmt.Println("please pass argument like up, down, status, force or tenant")
		fmt.Println(usage)
		os.Exit(1)
	}

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	ctx := context.Background()
	db, err := database.Open(ctx, cfg.DB)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer db.Close()

	if err := run(ctx, cfg.DB, db, os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		db.Close()
		os.Exit(1)
	}
}

func run(ctx context.Context, cfg config.DB, db *database.DB, args []string, out io.Writer) error {
	if len(args) == 0 {
		return errUsage
	}
	if args[0] == "reset" {
		if !isTerminal(os.Stdin) {
			return errors.New("reset must be confirmed by a person: run it in a terminal")
		}
		return runReset(ctx, os.Getenv("APP_ENV"), cfg, db, os.Stdin, out)
	}
	if args[0] == "tenant" {
		return runTenant(ctx, cfg, db, args[1:], out)
	}

	mg, err := database.NewMigrator(db, database.Public)
	if err != nil {
		return err
	}
	return execute(mg, db.Driver, database.Public, args, out, "make migrate-force v=%d")
}

// execute runs one command on one migrator. forceHint is the command to print
// for a dirty version (with %d for the version).
func execute(mg *database.Migrator, driver string, set database.Set, args []string, out io.Writer, forceHint string) error {
	switch args[0] {
	case "up":
		if err := mg.Up(); err != nil {
			if errors.Is(err, database.ErrNoChange) {
				fmt.Fprintln(out, "nothing to migrate: database is up to date")
				return nil
			}
			return err
		}
		fmt.Fprintln(out, "migration successfully up done")

	case "down":
		if err := mg.Down(); err != nil {
			if errors.Is(err, database.ErrNoChange) {
				fmt.Fprintln(out, "nothing to roll back: no migrations applied")
				return nil
			}
			return err
		}
		fmt.Fprintln(out, "migration successfully down done")

	case "status":
		version, dirty, err := mg.Version()
		if errors.Is(err, database.ErrNilVersion) {
			fmt.Fprintln(out, "no migrations applied")
			return nil
		}
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "version: %d, dirty: %t\n", version, dirty)
		if dirty {
			fmt.Fprintf(out, "migration %d failed half-way. Fix the cause, then run:\n", version)
			if prev, ok := database.PreviousVersion(driver, set, version); ok {
				fmt.Fprintf(out, "  "+forceHint+"\n", prev)
			} else {
				fmt.Fprintf(out, "  "+forceHint+"   (it was the first migration)\n", -1)
			}
		}

	case "force":
		// Clears a dirty state after a failed migration: pass the last version that applied cleanly.
		if len(args) < 2 {
			return errors.New("usage: force <version>  (the last migration that applied cleanly)")
		}
		version, err := strconv.Atoi(args[1])
		if err != nil {
			return fmt.Errorf("version must be a number: %w", err)
		}
		if err := mg.Force(version); err != nil {
			return err
		}
		fmt.Fprintf(out, "forced version to %d (dirty flag cleared)\n", version)

	default:
		return fmt.Errorf("invalid argument %q\n%s", args[0], usage)
	}
	return nil
}

// ---------- tenant ----------

func runTenant(ctx context.Context, cfg config.DB, db *database.DB, args []string, out io.Writer) error {
	if len(args) == 0 {
		return errUsage
	}
	cmd, target, cmdArgs := args[0], "all", args[:1]
	switch cmd {
	case "up", "status":
		if len(args) > 1 {
			target = args[1]
		}
	case "down":
		if len(args) < 2 {
			return errors.New("usage: migrate tenant down <all | clinic_id>  (rolls back every tenant migration)")
		}
		target = args[1]
	case "force":
		if len(args) < 3 {
			return errors.New("usage: migrate tenant force <version> <clinic_id>")
		}
		cmdArgs, target = args[:2], args[2]
		if target == "all" {
			return errors.New("force works on one clinic at a time: pass a clinic_id")
		}
	default:
		return fmt.Errorf("invalid argument %q\n%s", cmd, usage)
	}

	clinics, err := resolveClinics(ctx, db, target)
	if err != nil {
		return err
	}

	if db.IsSQLite() {
		// One database: tenant tables exist once, whatever the number of clinics.
		fmt.Fprintln(out, "sqlite: tenant tables live in the shared database")
		mg, err := database.NewMigrator(db, database.Tenant)
		if err != nil {
			return err
		}
		return execute(mg, db.Driver, database.Tenant, cmdArgs, out, "make tenant-force v=%d clinic=<id>")
	}

	if len(clinics) == 0 {
		fmt.Fprintln(out, "no clinics to migrate")
		return nil
	}
	failed := 0
	for _, c := range clinics {
		fmt.Fprintf(out, "%s (clinic %d): ", c.SchemaName, c.ID)
		if err := runOnClinic(ctx, cfg, db, c, cmdArgs, out); err != nil {
			fmt.Fprintf(out, "FAILED: %v\n", err)
			failed++
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d clinic(s) failed", failed, len(clinics))
	}
	return nil
}

func runOnClinic(ctx context.Context, cfg config.DB, db *database.DB, c publicdb.ListClinicSchemasRow, args []string, out io.Writer) error {
	if args[0] == "up" {
		if err := tenant.CreateSchema(ctx, db, c.SchemaName); err != nil {
			return err
		}
	} else {
		exists, err := tenant.SchemaExists(ctx, db, c.SchemaName)
		if err != nil {
			return err
		}
		if !exists {
			if args[0] == "status" {
				fmt.Fprintln(out, "schema missing (run: make tenant-up)")
				return nil
			}
			return errors.New("schema missing")
		}
	}
	sd, err := tenant.OpenScoped(ctx, cfg, db, c.SchemaName)
	if err != nil {
		return err
	}
	defer sd.Close()
	mg, err := database.NewMigrator(sd, database.Tenant)
	if err != nil {
		return err
	}
	hint := "make tenant-force v=%d clinic=" + strconv.FormatInt(c.ID, 10)
	return execute(mg, db.Driver, database.Tenant, args, out, hint)
}

// resolveClinics turns "all" or a clinic id into the clinics to work on.
func resolveClinics(ctx context.Context, db *database.DB, target string) ([]publicdb.ListClinicSchemasRow, error) {
	q := publicdb.New(db.DB)
	if target == "all" {
		return q.ListClinicSchemas(ctx)
	}
	id, err := strconv.ParseInt(target, 10, 64)
	if err != nil || id <= 0 {
		return nil, fmt.Errorf("clinic must be \"all\" or a clinic id, got %q", target)
	}
	c, err := q.GetClinicTenant(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("clinic %d not found", id)
	}
	if err != nil {
		return nil, fmt.Errorf("clinic %d: %w", id, err)
	}
	return []publicdb.ListClinicSchemasRow{{ID: c.ID, SchemaName: c.SchemaName}}, nil
}
