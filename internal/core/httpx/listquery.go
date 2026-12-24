package httpx

import (
	"database/sql"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"hms_backend/internal/core/format"
)

const (
	DefaultPerPage = 20
	MaxPerPage     = 100
)

// ListQuery parses the list params shared by every list endpoint (§0.4):
// page, per_page, search, sort, is_active. Collect values, then call Err().
type ListQuery struct {
	values url.Values
	errs   Errors

	Page    int
	PerPage int
	Search  sql.NullString
	// SortField is the API field name; SortDesc is true for a "-" prefix.
	SortField string
	SortDesc  bool
}

// NewListQuery reads the common params. sortable lists the fields the endpoint
// allows in ?sort=; defaultSort is used when sort is absent (e.g. "-created_at").
func NewListQuery(r *http.Request, defaultSort string, sortable ...string) *ListQuery {
	q := &ListQuery{values: r.URL.Query(), errs: Errors{}, Page: 1, PerPage: DefaultPerPage}

	if n, ok := q.positiveInt("page"); ok {
		q.Page = n
	}
	if n, ok := q.positiveInt("per_page"); ok {
		if n > MaxPerPage {
			q.errs.Add("per_page", "per_page must be between 1 and 100")
		} else {
			q.PerPage = n
		}
	}
	q.Search = q.Text("search")

	sort := strings.TrimSpace(q.values.Get("sort"))
	if sort == "" {
		sort = defaultSort
	}
	q.SortDesc = strings.HasPrefix(sort, "-")
	q.SortField = strings.TrimPrefix(sort, "-")
	if q.SortField != "" && !contains(sortable, q.SortField) && sort != defaultSort {
		q.errs.Add("sort", "sort must be one of: "+strings.Join(sortable, ", "))
	}
	return q
}

func (q *ListQuery) Limit() int32  { return int32(q.PerPage) }
func (q *ListQuery) Offset() int32 { return int32((q.Page - 1) * q.PerPage) }

func (q *ListQuery) Meta(total int64) *Meta { return NewMeta(q.Page, q.PerPage, total) }

// Text reads an optional trimmed string filter.
func (q *ListQuery) Text(key string) sql.NullString {
	v := strings.TrimSpace(q.values.Get(key))
	return sql.NullString{String: v, Valid: v != ""}
}

// Bool reads an optional true/false filter, e.g. is_active.
func (q *ListQuery) Bool(key string) sql.NullBool {
	v := q.values.Get(key)
	if v == "" {
		return sql.NullBool{}
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		q.errs.Add(key, key+" must be true or false")
		return sql.NullBool{}
	}
	return sql.NullBool{Bool: b, Valid: true}
}

// ID reads an optional positive integer filter, e.g. doctor_id.
func (q *ListQuery) ID(key string) sql.NullInt64 {
	n, ok := q.positiveInt(key)
	return sql.NullInt64{Int64: int64(n), Valid: ok}
}

// Int reads an optional positive whole number, e.g. expiring_in_days.
func (q *ListQuery) Int(key string) (int, bool) { return q.positiveInt(key) }

// Date reads an optional DD-MM-YYYY filter as midnight UTC.
func (q *ListQuery) Date(key string) sql.NullTime {
	v := strings.TrimSpace(q.values.Get(key))
	if v == "" {
		return sql.NullTime{}
	}
	d, err := format.ParseDate(v)
	if err != nil {
		q.errs.Add(key, key+" must be in DD-MM-YYYY format")
		return sql.NullTime{}
	}
	return sql.NullTime{Time: d, Valid: true}
}

// DayRange reads ?from=&to= (both inclusive days in tz) as UTC instants: from <= t < to.
func (q *ListQuery) DayRange(tz string) (from, to sql.NullTime) {
	from, to = q.Date("from"), q.Date("to")
	if from.Valid {
		from.Time = format.StartOfDay(from.Time, tz)
	}
	if to.Valid {
		to.Time = format.StartOfDay(to.Time.AddDate(0, 0, 1), tz)
	}
	return from, to
}

// Sort is the sort param as the queries take it: "name" or "-name".
func (q *ListQuery) Sort() string {
	if q.SortDesc {
		return "-" + q.SortField
	}
	return q.SortField
}

// Err returns a 422 when any param was invalid.
func (q *ListQuery) Err() error {
	if q.errs.Any() {
		return Validation(q.errs)
	}
	return nil
}

func (q *ListQuery) positiveInt(key string) (int, bool) {
	v := q.values.Get(key)
	if v == "" {
		return 0, false
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		q.errs.Add(key, key+" must be a positive integer")
		return 0, false
	}
	return n, true
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
