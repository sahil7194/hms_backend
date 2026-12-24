// Package null builds sql.Null* values from optional request fields.
package null

import (
	"database/sql"
	"strings"
	"time"
)

// String is NULL for nil and blank; surrounding spaces are dropped.
func String(s *string) sql.NullString {
	if s == nil {
		return sql.NullString{}
	}
	v := strings.TrimSpace(*s)
	return sql.NullString{String: v, Valid: v != ""}
}

func ID(id *int64) sql.NullInt64 {
	if id == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: *id, Valid: true}
}

func Int32(n *int32) sql.NullInt32 {
	if n == nil {
		return sql.NullInt32{}
	}
	return sql.NullInt32{Int32: *n, Valid: true}
}

func Time(t time.Time) sql.NullTime { return sql.NullTime{Time: t, Valid: true} }

func Int16(n *int16) sql.NullInt16 {
	if n == nil {
		return sql.NullInt16{}
	}
	return sql.NullInt16{Int16: *n, Valid: true}
}
