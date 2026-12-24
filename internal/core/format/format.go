// Package format renders values the way api_contract_v2 §0.3 expects.
package format

import (
	"database/sql"
	"sync"
	"time"
)

const (
	DateLayout      = "02-01-2006"          // DD-MM-YYYY
	TimeLayout      = "15:04"               // HH:mm
	TimestampLayout = "2006-01-02T15:04:05" // in clinic timezone
	PlatformTZ      = "Asia/Kolkata"
)

var locations sync.Map // name → *time.Location

// Location loads a timezone once; unknown names fall back to PlatformTZ, then UTC.
func Location(name string) *time.Location {
	if name == "" {
		name = PlatformTZ
	}
	if l, ok := locations.Load(name); ok {
		return l.(*time.Location)
	}
	l, err := time.LoadLocation(name)
	if err != nil {
		if name != PlatformTZ {
			return Location(PlatformTZ)
		}
		l = time.UTC
	}
	locations.Store(name, l)
	return l
}

// IDName is the nested reference shape: { "id": 1, "name": "Admin User" }.
type IDName struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func Timestamp(t time.Time, tz string) string { return t.In(Location(tz)).Format(TimestampLayout) }

func NullTimestamp(t sql.NullTime, tz string) *string {
	if !t.Valid {
		return nil
	}
	s := Timestamp(t.Time, tz)
	return &s
}

func NullString(s sql.NullString) *string {
	if !s.Valid {
		return nil
	}
	return &s.String
}

// Ref builds an {id, name} when the id is set; name may be missing for a deleted row.
func Ref(id sql.NullInt64, name sql.NullString) *IDName {
	if !id.Valid {
		return nil
	}
	return &IDName{ID: id.Int64, Name: name.String}
}

// Date renders a DATE column as DD-MM-YYYY.
func Date(t time.Time) string { return t.Format(DateLayout) }

func NullDate(t sql.NullTime) *string {
	if !t.Valid {
		return nil
	}
	s := Date(t.Time)
	return &s
}

// ParseDate reads DD-MM-YYYY.
func ParseDate(s string) (time.Time, error) { return time.Parse(DateLayout, s) }

// Today is the calendar date now in tz, as a UTC midnight time (how DATE columns are stored).
func Today(tz string) time.Time {
	y, m, d := time.Now().In(Location(tz)).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// StartOfDay is midnight of the calendar date d in tz, in UTC.
func StartOfDay(d time.Time, tz string) time.Time {
	y, m, day := d.Date()
	return time.Date(y, m, day, 0, 0, 0, 0, Location(tz)).UTC()
}

// ParseTimestamp reads YYYY-MM-DDTHH:mm[:ss] written in tz.
func ParseTimestamp(s, tz string) (time.Time, error) {
	t, err := time.ParseInLocation(TimestampLayout, s, Location(tz))
	if err != nil {
		t, err = time.ParseInLocation("2006-01-02T15:04", s, Location(tz))
	}
	return t.UTC(), err
}

// AddMonths adds n months, clamped to the month end: 31-01 + 1 month = 28-02.
func AddMonths(d time.Time, n int) time.Time {
	y, m, day := d.Date()
	last := time.Date(y, m+time.Month(n)+1, 0, 0, 0, 0, 0, time.UTC)
	return time.Date(last.Year(), last.Month(), min(day, last.Day()), 0, 0, 0, 0, time.UTC)
}

// NullInt32 renders a nullable integer column.
func NullInt32(n sql.NullInt32) *int32 {
	if !n.Valid {
		return nil
	}
	return &n.Int32
}

// NullInt16 renders a nullable small integer column.
func NullInt16(n sql.NullInt16) *int16 {
	if !n.Valid {
		return nil
	}
	return &n.Int16
}
