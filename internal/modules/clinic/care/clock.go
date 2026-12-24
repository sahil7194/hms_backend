package care

import (
	"database/sql"
	"fmt"
	"time"

	"hms_backend/internal/core/format"
)

// Times of day are handled as minutes since midnight: "HH:mm" in the API, "HH:MM:SS" in the database.

// ParseClock reads "HH:mm".
func ParseClock(s string) (int, bool) {
	t, err := time.Parse(format.TimeLayout, s)
	if err != nil || len(s) != 5 {
		return 0, false
	}
	return t.Hour()*60 + t.Minute(), true
}

// Clock renders minutes as "HH:mm".
func Clock(m int) string { return fmt.Sprintf("%02d:%02d", m/60, m%60) }

// DBClock renders minutes for a TIME column.
func DBClock(m int) string { return Clock(m) + ":00" }

// NullDBClock is NULL for nil.
func NullDBClock(m *int) sql.NullString {
	if m == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: DBClock(*m), Valid: true}
}

// FromDBClock reads a TIME column.
func FromDBClock(s string) int {
	m, _ := ParseClock(s[:min(len(s), 5)]) // the column type rules out anything else
	return m
}

// NullClock renders a nullable TIME column as "HH:mm".
func NullClock(s sql.NullString) *string {
	if !s.Valid {
		return nil
	}
	v := Clock(FromDBClock(s.String))
	return &v
}
