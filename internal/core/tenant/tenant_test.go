package tenant

import "testing"

func TestSchemaName(t *testing.T) {
	if s := SchemaName(123); s != "clinic_000123" || !ValidSchema(s) {
		t.Fatalf("got %q", s)
	}
	for _, bad := range []string{"public", "clinic_", "clinic_1; DROP SCHEMA public", "Clinic_1"} {
		if ValidSchema(bad) {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestWithSearchPath(t *testing.T) {
	got := WithSearchPath("postgres://u:p@localhost:5432/hms?sslmode=disable", "clinic_000001,public")
	if got != "postgres://u:p@localhost:5432/hms?search_path=clinic_000001%2Cpublic&sslmode=disable" {
		t.Errorf("url: %s", got)
	}
	if got := WithSearchPath("host=localhost dbname=hms", "clinic_000001,public"); got != "host=localhost dbname=hms search_path=clinic_000001,public" {
		t.Errorf("kv: %s", got)
	}
}
