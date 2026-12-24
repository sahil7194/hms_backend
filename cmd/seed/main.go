// Command seed writes data.
//
//	seed        reference data: permissions, platform roles, plans (safe to re-run)
//	seed demo   reference data + the frontend mock world (platform users, 2 clinics with
//	            their tenant schemas and billing history, Sunrise staff, doctors, patients, medicines);
//	            safe to re-run, adds only what is missing
package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/joho/godotenv"

	"hms_backend/internal/config"
	"hms_backend/internal/database"
	"hms_backend/internal/seed"
)

func main() {
	_ = godotenv.Load()
	cfg, err := config.Load()
	if err != nil {
		fail(err)
	}
	ctx := context.Background()
	db, err := database.Open(ctx, cfg.DB)
	if err != nil {
		fail(err)
	}
	defer db.Close()

	log := func(f string, a ...any) { fmt.Printf(f+"\n", a...) }
	now := time.Now().UTC()
	switch arg := strings.Join(os.Args[1:], " "); arg {
	case "":
		err = seed.Reference(ctx, db, now, log)
	case "demo":
		err = seed.Demo(ctx, cfg.DB, db, now, log)
	default:
		err = fmt.Errorf("unknown argument %q (use: seed | seed demo)", arg)
	}
	if err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "seed:", err)
	os.Exit(1)
}
