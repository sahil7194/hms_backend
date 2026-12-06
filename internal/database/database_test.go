package database_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"hms_backend/internal/database"
	"hms_backend/internal/seed"
	"hms_backend/internal/store/publicdb"
	"hms_backend/internal/testutil"
)

func TestSQLiteDSN(t *testing.T) {
	got := database.SQLiteDSN("hms.db")
	want := "file:hms.db?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_txlock=immediate&_time_format=sqlite"
	if got != want {
		t.Fatalf("\n got %s\nwant %s", got, want)
	}
	if got := database.SQLiteDSN("file:x.db?_pragma=foreign_keys(0)"); got != "file:x.db?_pragma=foreign_keys(0)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_txlock=immediate&_time_format=sqlite" {
		t.Fatalf("override kept? %s", got)
	}
}

func TestMigrateDownAndUpAgain(t *testing.T) {
	cfg := testutil.Config(t)
	db := testutil.NewDB(t, cfg.DB)

	mg, err := database.NewMigrator(db, database.Public)
	if err != nil {
		t.Fatal(err)
	}
	if v, dirty, err := mg.Version(); err != nil || v == 0 || dirty {
		t.Fatalf("after up: v=%d dirty=%v err=%v", v, dirty, err)
	}
	if err := mg.Steps(-1); err != nil {
		t.Fatal(err)
	}
	if err := mg.Up(); err != nil {
		t.Fatal(err)
	}
	if err := mg.Up(); !errors.Is(err, database.ErrNoChange) { // nothing pending
		t.Fatalf("second up: %v", err)
	}
	if prev, ok := database.PreviousVersion(db.Driver, database.Public, 1); ok {
		t.Fatalf("version 1 has no previous, got %d", prev)
	}
}

func TestSeedPermissionsIsIdempotent(t *testing.T) {
	cfg := testutil.Config(t)
	db := testutil.NewDB(t, cfg.DB)
	ctx := context.Background()

	n1, err := seed.Permissions(ctx, db, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := seed.Permissions(ctx, db, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	all, err := publicdb.New(db.DB).ListPermissions(ctx, nullStr(""))
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != n1 || n1 == 0 {
		t.Fatalf("seeded %d, table has %d", n1, len(all))
	}
	platform, err := publicdb.New(db.DB).ListPermissions(ctx, nullStr("platform"))
	if err != nil {
		t.Fatal(err)
	}
	if len(platform) == 0 || len(platform) >= len(all) {
		t.Fatalf("platform filter: %d of %d", len(platform), len(all))
	}
}

func nullStr(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }
