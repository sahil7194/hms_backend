// Command seed writes the fixed reference data. Safe to re-run.
package main

import (
	"context"
	"fmt"
	"os"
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

	n, err := seed.Permissions(ctx, db, time.Now().UTC())
	if err != nil {
		fail(err)
	}
	fmt.Printf("permissions: %d upserted\n", n)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "seed:", err)
	os.Exit(1)
}
