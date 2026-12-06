package httpx

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// FromDB maps database errors from either driver to API errors; nil if err is
// not one it knows. Constraint names follow "<table>_<column>_key" so the
// field name can be derived the same way on PostgreSQL and SQLite.
func FromDB(err error) *Error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return NotFound("record not found")
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505": // unique_violation
			return taken(constraintField(pgErr.ConstraintName, pgErr.TableName))
		case "23503": // foreign_key_violation
			if strings.HasPrefix(strings.ToUpper(pgErr.Message), "UPDATE OR DELETE") {
				return inUse()
			}
			return missingRef(constraintField(pgErr.ConstraintName, pgErr.TableName))
		case "22001": // string_data_right_truncation
			return NewError(http.StatusUnprocessableEntity, CodeValidation, "a value is too long")
		case "23514": // check_violation
			return NewError(http.StatusUnprocessableEntity, CodeValidation, "a value is not allowed")
		}
		return nil
	}

	var sqErr *sqlite.Error
	if errors.As(err, &sqErr) {
		switch sqErr.Code() {
		case sqlite3.SQLITE_CONSTRAINT_UNIQUE, sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY:
			return taken(sqliteUniqueField(sqErr.Error()))
		case sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY:
			// SQLite does not say which column or which direction failed.
			return NewError(http.StatusConflict, CodeConflict, "a related record is missing or still in use")
		case sqlite3.SQLITE_CONSTRAINT_CHECK:
			return NewError(http.StatusUnprocessableEntity, CodeValidation, "a value is not allowed")
		}
	}
	return nil
}

func taken(field string) *Error {
	e := Conflict(CodeConflict, field+" has already been taken")
	e.Fields = Errors{field: {field + " has already been taken"}}
	return e
}

func missingRef(field string) *Error {
	return FieldError(field, "selected "+field+" does not exist")
}

func inUse() *Error {
	return Conflict(CodeConflict, "record is in use by other records and cannot be deleted")
}

// constraintField: "users_email_key" on "users" → "email", "users_clinic_id_fkey" → "clinic_id".
func constraintField(name, table string) string {
	name = strings.TrimPrefix(name, table+"_")
	for _, suffix := range []string{"_fkey", "_key", "_pkey"} {
		name = strings.TrimSuffix(name, suffix)
	}
	if name == "" {
		return "record"
	}
	return name
}

// sqliteUniqueField reads the column from SQLite's message:
//
//	"UNIQUE constraint failed: users.email"            → "email"
//	"UNIQUE constraint failed: index 'roles_code_key'" → "code" (expression index: last word of the name)
func sqliteUniqueField(msg string) string {
	// modernc wraps it: "constraint failed: UNIQUE constraint failed: users.email (2067)".
	i := strings.LastIndex(msg, "failed: ")
	if i < 0 {
		return "record"
	}
	detail := strings.TrimSpace(msg[i+len("failed: "):])
	if j := strings.LastIndex(detail, " ("); j >= 0 && strings.HasSuffix(detail, ")") {
		detail = detail[:j]
	}
	if after, ok := strings.CutPrefix(detail, "index '"); ok {
		name := strings.TrimSuffix(strings.TrimSuffix(after, "'"), "_key")
		if k := strings.LastIndex(name, "_"); k >= 0 {
			return name[k+1:]
		}
		return name
	}
	// "t.a, t.b" → first column of a composite key.
	first, _, _ := strings.Cut(detail, ",")
	if _, col, ok := strings.Cut(first, "."); ok {
		return col
	}
	return "record"
}
