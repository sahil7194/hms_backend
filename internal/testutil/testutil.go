// Package testutil gives tests a migrated database and logged-in callers.
//
// The test database is configurable:
//
//	TEST_DB_DRIVER=sqlite   (default) fresh SQLite file per test, no setup needed
//	TEST_DB_DRIVER=postgres TEST_DB_URL=postgres://…/hms_test
//	    The database name must contain "test": public and every clinic_* schema
//	    are dropped and recreated for each test. Run with -p 1 (make test-pg).
package testutil

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"hms_backend/internal/config"
	"hms_backend/internal/core/auth"
	"hms_backend/internal/core/format"
	"hms_backend/internal/core/tenant"
	"hms_backend/internal/database"
	"hms_backend/internal/store/publicdb"
)

// WebhookSecret signs payment webhooks of the "testpay" gateway in tests.
const WebhookSecret = "test-webhook-secret-0123456789"

const jwtSecret = "test-secret-0123456789abcdef0123456789"

// DBConfig reads TEST_DB_DRIVER / TEST_DB_URL. For SQLite without a URL it
// points at a new file in t.TempDir().
func DBConfig(t testing.TB) config.DB {
	t.Helper()
	c := config.DB{
		Driver: env("TEST_DB_DRIVER", config.DriverSQLite),
		URL:    os.Getenv("TEST_DB_URL"),
	}
	switch c.Driver {
	case config.DriverSQLite:
		if c.URL == "" {
			c.URL = filepath.Join(t.TempDir(), "test.db")
		}
	case config.DriverPostgres:
		if c.URL == "" {
			t.Fatal("TEST_DB_DRIVER=postgres needs TEST_DB_URL")
		}
		if !strings.Contains(strings.ToLower(dbName(c.URL)), "test") {
			t.Fatalf("refusing to reset %q: TEST_DB_URL database name must contain \"test\"", dbName(c.URL))
		}
		c.MaxOpenConns = 5
	default:
		t.Fatalf("TEST_DB_DRIVER must be sqlite or postgres, got %q", c.Driver)
	}
	return c
}

// Config is an app config for tests, using the test database.
func Config(t testing.TB) config.Config {
	return config.Config{
		App:  config.App{Name: "HMS", Env: "test", Port: "0", FrontendURL: "http://localhost:4200"},
		DB:   DBConfig(t),
		Auth: config.Auth{JWTSecret: jwtSecret, AccessTokenTTL: 15 * time.Minute, RefreshTokenTTL: 24 * time.Hour, PasswordResetTTL: time.Hour},

		PaymentWebhookSecrets: map[string]string{"testpay": WebhookSecret},
	}
}

// NewDB opens a clean database with the public migrations applied (on SQLite
// the tenant tables too, since they share the database). Closed on cleanup.
func NewDB(t testing.TB, c config.DB) *database.DB {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, c)
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	if db.IsPostgres() {
		resetPostgres(t, db)
		if err := database.MigrateUp(db, database.Public); err != nil {
			t.Fatalf("migrate: %v", err)
		}
		return db
	}
	if err := database.MigrateUp(db, database.Public, database.Tenant); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

func resetPostgres(t testing.TB, db *database.DB) {
	t.Helper()
	ctx := context.Background()
	rows, err := db.QueryContext(ctx, `SELECT nspname FROM pg_namespace WHERE nspname LIKE 'clinic\_%'`)
	if err != nil {
		t.Fatalf("list schemas: %v", err)
	}
	var schemas []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		schemas = append(schemas, s)
	}
	rows.Close()
	for _, s := range append(schemas, "public") {
		if _, err := db.ExecContext(ctx, `DROP SCHEMA IF EXISTS "`+s+`" CASCADE`); err != nil {
			t.Fatalf("drop schema %s: %v", s, err)
		}
	}
	if _, err := db.ExecContext(ctx, `CREATE SCHEMA public`); err != nil {
		t.Fatalf("create public: %v", err)
	}
}

var clinicSeq atomic.Int64

// CreateClinic inserts a clinic with the given status and provisions its schema.
func CreateClinic(t testing.TB, c config.DB, db *database.DB, status publicdb.ClinicStatus) publicdb.Clinic {
	t.Helper()
	ctx := context.Background()
	n := clinicSeq.Add(1)
	clinic, err := publicdb.New(db.DB).CreateClinic(ctx, publicdb.CreateClinicParams{
		Name:       fmt.Sprintf("Clinic %d", n),
		Slug:       fmt.Sprintf("clinic-%d", n),
		OrgType:    publicdb.OrgTypeClinic,
		SchemaName: tenant.SchemaName(n),
		Status:     status,
		Timezone:   "Asia/Kolkata",
		Now:        time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("create clinic: %v", err)
	}
	subscribe(t, db, clinic)
	if err := tenant.Provision(ctx, c, db, clinic.SchemaName); err != nil {
		t.Fatalf("provision %s: %v", clinic.SchemaName, err)
	}
	return clinic
}

// subscribe puts the clinic on an unlimited plan that is valid today.
func subscribe(t testing.TB, db *database.DB, c publicdb.Clinic) {
	t.Helper()
	ctx, q, now := context.Background(), publicdb.New(db.DB), time.Now().UTC()
	plan, err := q.UpsertPlan(ctx, publicdb.UpsertPlanParams{
		Code: "test_unlimited", Name: "Test", Price: "1180.00", ValidityMonths: 12, Features: "{}", IsActive: true, Now: now,
	})
	if err != nil {
		t.Fatalf("create plan: %v", err)
	}
	today := format.Today(c.Timezone)
	sub, err := q.CreateSubscription(ctx, publicdb.CreateSubscriptionParams{
		ClinicID: c.ID, SubscriptionPlanID: plan.ID, Status: publicdb.SubscriptionStatusActive, Price: plan.Price,
		ValidFrom: today, ValidTill: today.AddDate(1, 0, -1), Now: now,
	})
	if err != nil {
		t.Fatalf("create subscription: %v", err)
	}
	err = q.SetClinicCurrentSubscription(ctx, publicdb.SetClinicCurrentSubscriptionParams{
		ID: c.ID, SubscriptionID: sql.NullInt64{Int64: sub.ID, Valid: true}, Now: now,
	})
	if err != nil {
		t.Fatalf("set current subscription: %v", err)
	}
}

var userSeq atomic.Int64

// CreateUser inserts an active user; clinicID nil makes a platform user.
func CreateUser(t testing.TB, db *database.DB, clinicID *int64, name string) publicdb.User {
	t.Helper()
	n := userSeq.Add(1)
	u, err := publicdb.New(db.DB).CreateUser(context.Background(), publicdb.CreateUserParams{
		ClinicID:     nullInt(clinicID),
		Name:         name,
		Email:        fmt.Sprintf("user%d@example.test", n),
		PasswordHash: "not-a-real-hash",
		IsActive:     true,
		Now:          time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	return u
}

// Bearer returns an Authorization header value for the user with perms.
func Bearer(t testing.TB, cfg config.Config, u publicdb.User, perms ...string) string {
	t.Helper()
	var clinicID *int64
	if u.ClinicID.Valid {
		clinicID = &u.ClinicID.Int64
	}
	jwt := auth.NewJWTManager(cfg.Auth.JWTSecret, cfg.App.Name, cfg.Auth.AccessTokenTTL)
	token, _, err := jwt.Issue(u.ID, clinicID, perms, 0)
	if err != nil {
		t.Fatal(err)
	}
	return "Bearer " + token
}

func nullInt(v *int64) sql.NullInt64 {
	if v == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: *v, Valid: true}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func dbName(dsn string) string {
	if u, err := url.Parse(dsn); err == nil && u.Path != "" {
		return strings.TrimPrefix(u.Path, "/")
	}
	for _, kv := range strings.Fields(dsn) {
		if v, ok := strings.CutPrefix(kv, "dbname="); ok {
			return v
		}
	}
	return ""
}
