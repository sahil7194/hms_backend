package httpx

import (
	"net/http/httptest"
	"testing"
)

func TestListQuery(t *testing.T) {
	r := httptest.NewRequest("GET", "/x?page=3&per_page=10&search=+ravi+&sort=-name&is_active=false", nil)
	q := NewListQuery(r, "-created_at", "name", "created_at")
	active := q.Bool("is_active")
	if err := q.Err(); err != nil {
		t.Fatal(err)
	}
	if q.Page != 3 || q.PerPage != 10 || q.Offset() != 20 || q.Search.String != "ravi" ||
		q.SortField != "name" || !q.SortDesc || !active.Valid || active.Bool {
		t.Fatalf("parsed %+v", q)
	}
	if m := q.Meta(21); m.TotalPages != 3 {
		t.Fatalf("meta %+v", m)
	}

	r = httptest.NewRequest("GET", "/x?page=0&per_page=500&sort=password&is_active=maybe", nil)
	q = NewListQuery(r, "-created_at", "name")
	q.Bool("is_active")
	err, _ := q.Err().(*Error)
	if err == nil {
		t.Fatal("want validation error")
	}
	for _, f := range []string{"page", "per_page", "sort", "is_active"} {
		if !err.Fields.Has(f) {
			t.Errorf("no error for %s", f)
		}
	}

	q = NewListQuery(httptest.NewRequest("GET", "/x", nil), "-created_at", "name")
	if q.Err() != nil || q.SortField != "created_at" || !q.SortDesc || q.PerPage != DefaultPerPage {
		t.Fatalf("defaults %+v", q)
	}
}
