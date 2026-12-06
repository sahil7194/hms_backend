package httpx_test

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"testing"
	"time"

	"hms_backend/internal/core/httpx"
	"hms_backend/internal/store/publicdb"
	"hms_backend/internal/testutil"
)

// Runs against the configured test database, so the mapping is checked for
// whichever driver TEST_DB_DRIVER selects.
func TestFromDB(t *testing.T) {
	cfg := testutil.Config(t)
	db := testutil.NewDB(t, cfg.DB)
	q := publicdb.New(db.DB)
	ctx := context.Background()
	now := time.Now().UTC()

	user := func(email string, clinicID int64) error {
		_, err := q.CreateUser(ctx, publicdb.CreateUserParams{
			ClinicID: sql.NullInt64{Int64: clinicID, Valid: clinicID != 0},
			Name:     "A", Email: email, PasswordHash: "x", IsActive: true, Now: now,
		})
		return err
	}
	if err := user("a@example.test", 0); err != nil {
		t.Fatal(err)
	}

	t.Run("unique, case-insensitive", func(t *testing.T) {
		e := httpx.FromDB(user("A@Example.test", 0))
		if e == nil || e.Status != http.StatusConflict || len(e.Fields["email"]) == 0 {
			t.Fatalf("got %+v", e)
		}
	})
	t.Run("expression index", func(t *testing.T) {
		_, err := db.ExecContext(ctx, `INSERT INTO roles (code, name) VALUES ('admin', 'A')`)
		if err != nil {
			t.Fatal(err)
		}
		_, err = db.ExecContext(ctx, `INSERT INTO roles (code, name) VALUES ('admin', 'B')`)
		e := httpx.FromDB(err)
		if e == nil || e.Status != http.StatusConflict || len(e.Fields["code"]) == 0 {
			t.Fatalf("got %+v (%v)", e, err)
		}
	})
	t.Run("foreign key", func(t *testing.T) {
		e := httpx.FromDB(user("b@example.test", 9999))
		if e == nil || (e.Status != http.StatusConflict && e.Status != http.StatusUnprocessableEntity) {
			t.Fatalf("got %+v", e)
		}
	})
	t.Run("no rows", func(t *testing.T) {
		_, err := q.GetUserByID(ctx, 9999)
		if e := httpx.FromDB(err); e == nil || e.Status != http.StatusNotFound {
			t.Fatalf("got %+v", e)
		}
	})
	t.Run("unknown error", func(t *testing.T) {
		if e := httpx.FromDB(fmt.Errorf("boom")); e != nil {
			t.Fatalf("got %+v", e)
		}
	})
}
