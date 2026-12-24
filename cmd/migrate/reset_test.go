package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"hms_backend/internal/config"
	"hms_backend/internal/database"
	"hms_backend/internal/seed"
	"hms_backend/internal/testutil"
)

func TestResetTarget(t *testing.T) {
	pg := func(host string) config.DB {
		return config.DB{Driver: config.DriverPostgres, URL: "postgres://u:secret@" + host + "/hms"}
	}
	for _, tc := range []struct {
		env    string
		db     config.DB
		double bool
	}{
		{"local", pg("localhost:5432"), false},
		{"staging", pg("127.0.0.1"), false},
		{"local", config.DB{Driver: config.DriverSQLite, URL: "file:/tmp/hms.db?x=1"}, false},
		{"production", pg("localhost"), true},
		{"PROD", pg("localhost"), true},
		{"", pg("localhost"), true},
		{"local", pg("db.example.com"), true},
	} {
		got, err := resetTarget(tc.env, tc.db)
		if err != nil || (got.production != "") != tc.double {
			t.Errorf("env %q, %s: %+v %v, want double = %t", tc.env, tc.db.URL, got, err, tc.double)
		}
	}
}

func TestReset(t *testing.T) {
	ctx := context.Background()
	cfg := testutil.Config(t).DB
	db := testutil.NewDB(t, cfg)
	if err := seed.Demo(ctx, cfg, db, time.Now().UTC(), t.Logf); err != nil {
		t.Fatal(err)
	}
	clinics := func() (n int) {
		t.Helper()
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM clinics").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	target, err := resetTarget("production", cfg)
	if err != nil {
		t.Fatal(err)
	}
	reset := func(env, answers string) error {
		return runReset(ctx, env, cfg, db, strings.NewReader(answers), &bytes.Buffer{})
	}

	for _, tc := range []struct{ env, answers string }{
		{"local", "no\n"}, {"local", ""},
		{"production", "yes\nyes\n"},
		{"production", target.name + "\n"}, // second confirmation missing
		{"production", target.name + "\nyes\n"},
	} {
		if err := reset(tc.env, tc.answers); !errors.Is(err, errCancelled) {
			t.Fatalf("%s %q: %v, want cancelled", tc.env, tc.answers, err)
		}
		if n := clinics(); n != 2 {
			t.Fatalf("clinics after a cancelled reset = %d", n)
		}
	}

	if err := reset("production", target.name+"\n"+productionPhrase+"\n"); err != nil {
		t.Fatal(err)
	}
	if n := clinics(); n != 0 {
		t.Fatalf("clinics after reset = %d", n)
	}
	if db.IsPostgres() {
		var n int
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM pg_namespace WHERE nspname ~ '^clinic_[0-9]+$'").Scan(&n); err != nil || n != 0 {
			t.Fatalf("clinic schemas left: %d %v", n, err)
		}
	}
	// The database is usable again, and a second reset works.
	if err := seed.Demo(ctx, cfg, db, time.Now().UTC(), t.Logf); err != nil {
		t.Fatal(err)
	}
	if err := reset("test", "yes\n"); err != nil {
		t.Fatal(err)
	}
	if err := database.Wipe(ctx, db); err != nil {
		t.Fatal(err)
	}
}
