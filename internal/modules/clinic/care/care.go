// Package care is what the clinic (Part C) modules share: the per-request transaction, clinic-local
// time, and the small shapes that appear in several responses.
package care

import (
	"context"
	"database/sql"
	"net/http"
	"strings"
	"time"

	"hms_backend/internal/core/auth"
	"hms_backend/internal/core/format"
	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/null"
	"hms_backend/internal/core/tenant"
	"hms_backend/internal/database"
	"hms_backend/internal/store/clinicdb"
)

// All is the limit for lists that are not paginated.
const All = 1 << 30

// Scope is one request's transaction in its clinic schema.
type Scope struct {
	Q        *clinicdb.Queries
	Tx       *sql.Tx
	SQLite   bool
	ClinicID int64
	TZ       string
	Actor    sql.NullInt64
	Now      time.Time
	Today    time.Time // the clinic's date
}

// Lock holds the clinic's booking desk until commit. Take it before reading anything that decides a
// slot, a token number, a token's next status or the number of active doctors.
func (s *Scope) Lock(ctx context.Context) error {
	_, err := s.Q.LockClinic(ctx)
	return err
}

// MinutesNow is the clinic's wall clock as minutes since midnight.
func (s *Scope) MinutesNow() int {
	t := s.Now.In(format.Location(s.TZ))
	return t.Hour()*60 + t.Minute()
}

// Do runs fn in a transaction bound to the caller's clinic and commits when it returns nil.
func Do[T any](r *http.Request, db *database.DB, fn func(ctx context.Context, s *Scope) (T, error)) (T, error) {
	var out T
	ctx := r.Context()
	t, _ := tenant.From(ctx)
	p, _ := auth.PrincipalFrom(ctx)
	err := db.InTx(ctx, func(tx *sql.Tx) error {
		q, err := tenant.Bind(ctx, db, tx, t.Schema)
		if err != nil {
			return err
		}
		out, err = fn(ctx, &Scope{
			Q: q, Tx: tx, SQLite: db.IsSQLite(), ClinicID: t.ClinicID, TZ: t.Timezone, Actor: null.ID(&p.UserID),
			Now: time.Now().UTC(), Today: format.Today(t.Timezone),
		})
		return err
	})
	return out, err
}

// OK runs fn and answers 200 with its result.
func OK[T any](w http.ResponseWriter, r *http.Request, db *database.DB, msg string, fn func(ctx context.Context, s *Scope) (T, error)) error {
	out, err := Do(r, db, fn)
	if err == nil {
		httpx.OK(w, msg, out)
	}
	return err
}

// Created runs fn and answers 201 with its result.
func Created[T any](w http.ResponseWriter, r *http.Request, db *database.DB, msg string, fn func(ctx context.Context, s *Scope) (T, error)) error {
	out, err := Do(r, db, fn)
	if err == nil {
		httpx.Created(w, msg, out)
	}
	return err
}

// List runs fn, which returns one page and the total, and answers with pagination.
func List[T any](w http.ResponseWriter, r *http.Request, db *database.DB, msg string, lq *httpx.ListQuery,
	fn func(ctx context.Context, s *Scope) ([]T, int64, error),
) error {
	if err := lq.Err(); err != nil {
		return err
	}
	var total int64
	rows, err := Do(r, db, func(ctx context.Context, s *Scope) ([]T, error) {
		rows, n, err := fn(ctx, s)
		total = n
		return rows, err
	})
	if err == nil {
		httpx.List(w, msg, rows, lq.Meta(total))
	}
	return err
}

// Dates reads ?date= (one day) or ?from=&to=.
func Dates(lq *httpx.ListQuery) (from, to sql.NullTime) {
	if d := lq.Date("date"); d.Valid {
		return d, d
	}
	return lq.Date("from"), lq.Date("to")
}

// OneOf reads an optional filter that takes a fixed set of values.
func OneOf(lq *httpx.ListQuery, errs httpx.Errors, key string, allowed ...string) sql.NullString {
	v := lq.Text(key)
	if v.Valid {
		errs.OneOf(key, &v.String, allowed...)
	}
	return v
}

// Invalid is Validation when any error was added.
func Invalid(errs httpx.Errors) error {
	if errs.Any() {
		return httpx.Validation(errs)
	}
	return nil
}

// FullName joins a patient's names; the last name is optional.
func FullName(first string, last sql.NullString) string {
	return strings.TrimSpace(first + " " + last.String)
}

// Age is the age in whole years: from the date of birth when known, else as told at reception.
func Age(dob sql.NullTime, told sql.NullInt16, today time.Time) int {
	if !dob.Valid {
		return int(told.Int16)
	}
	age := today.Year() - dob.Time.Year()
	if today.Month() < dob.Time.Month() || (today.Month() == dob.Time.Month() && today.Day() < dob.Time.Day()) {
		age--
	}
	return max(age, 0)
}

// Gender renders the nullable column.
func Gender(g clinicdb.NullGender) *string {
	if !g.Valid {
		return nil
	}
	v := string(g.Gender)
	return &v
}
