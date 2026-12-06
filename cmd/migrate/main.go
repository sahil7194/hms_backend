// Command migrate runs database migrations.
//
//	migrate up | down | status | force <version>   – public schema
//	migrate tenants                                – bring every clinic schema up to date
package main

import (
	"context"
	"fmt"
	"os"
	"strconv"

	"github.com/joho/godotenv"

	"hms_backend/internal/config"
	"hms_backend/internal/core/tenant"
	"hms_backend/internal/database"
	"hms_backend/internal/store/publicdb"
)

const usage = "usage: migrate up | down | status | force <version> | tenants"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf(usage)
	}
	_ = godotenv.Load()
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx := context.Background()
	db, err := database.Open(ctx, cfg.DB)
	if err != nil {
		return err
	}
	defer db.Close()

	if args[0] == "tenants" {
		return migrateTenants(ctx, cfg.DB, db)
	}

	mg, err := database.NewMigrator(db, database.Public)
	if err != nil {
		return err
	}
	switch args[0] {
	case "up":
		err = mg.Up()
	case "down":
		err = mg.Down()
	case "force":
		if len(args) < 2 {
			return fmt.Errorf("usage: migrate force <version>")
		}
		v, convErr := strconv.Atoi(args[1])
		if convErr != nil {
			return fmt.Errorf("version must be a number")
		}
		err = mg.Force(v)
	case "status":
	default:
		return fmt.Errorf(usage)
	}
	if err != nil {
		return err
	}
	v, dirty, err := mg.Version()
	if err != nil {
		return err
	}
	fmt.Printf("public: version %d, dirty: %v\n", v, dirty)
	return nil
}

func migrateTenants(ctx context.Context, cfg config.DB, db *database.DB) error {
	clinics, err := publicdb.New(db.DB).ListClinicSchemas(ctx)
	if err != nil {
		return err
	}
	if db.IsSQLite() {
		// One database: tenant tables exist once, whatever the number of clinics.
		if err := database.MigrateUp(db, database.Tenant); err != nil {
			return err
		}
		fmt.Println("tenant tables migrated (sqlite: shared database)")
		return nil
	}
	for _, c := range clinics {
		if err := tenant.Provision(ctx, cfg, db, c.SchemaName); err != nil {
			return fmt.Errorf("clinic %d (%s): %w", c.ID, c.SchemaName, err)
		}
		fmt.Printf("%s: up to date\n", c.SchemaName)
	}
	fmt.Printf("%d clinic schema(s) migrated\n", len(clinics))
	return nil
}
