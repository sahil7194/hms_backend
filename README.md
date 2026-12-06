# HMS backend

Go API for the clinic SaaS. Contract: `requirements/api_contract_v2.md`, schema: `requirements/schema_v2.dbml`.

Stack: `net/http` (Go 1.22+ routing) · `database/sql` with **PostgreSQL** (pgx) or **SQLite** (modernc, pure Go) ·
[sqlc](https://sqlc.dev) · golang-migrate · JWT (HS256) · `log/slog`.

## Quick start

```bash
cp .env.example .env          # set JWT_SECRET (openssl rand -hex 32)
make db-up                    # PostgreSQL in docker (or set DB_DRIVER=sqlite DB_URL=hms.db)
make migrate && make seed
make run                      # http://localhost:8080/up
```

## Layout

```
cmd/
  api/            HTTP server
  migrate/        up | down | status | force <v> | tenants
  seed/           permissions (from internal/core/perm)
db/
  migrations/
    postgres/{public,tenant}/   source of truth (sqlc reads these)
    sqlite/{public,tenant}/     mirror for tests / local dev — keep names identical
  queries/
    public/       → internal/store/publicdb   (platform tables)
    clinic/       → internal/store/clinicdb   (tenant tables)
internal/
  config/         env → Config
  database/       Open (postgres|sqlite), migrations
  store/          sqlc output — generated, do not edit (make sqlc)
  core/
    httpx/        {success,message,data} envelope, error codes, Decode, ListQuery, DB error mapping
    auth/         JWT {sub, clinic_id, perms}, bcrypt, opaque tokens, Principal
    middleware/   Authenticate, PlatformOnly, Tenant, Require(perm), CORS, Recover, RequestLog
    tenant/       tenant.Tx (search_path per transaction), Provision (schema + migrations)
    router/       prefix groups + middleware on ServeMux
    perm/         permission codes (§D2)
    format/       DD-MM-YYYY, HH:mm, clinic-timezone timestamps, {id,name}
  modules/
    auth/ access/          Part A   (next)
    platform/…             Part B   (next)
    clinic/settings        Part C1  ← template for new modules
  app/            wires everything into one http.Handler
  testutil/       test DB, clinics, users, tokens, request helper
```

### A module

```
modules/clinic/<name>/
  routes.go       Register(r, deps): routes + middleware.Require(perm.X)
  controller.go   thin: httpx.Decode → tenant.Tx(...) → NewResource → httpx.OK / WriteError
  requests.go     body structs with Validate() httpx.Errors
  resources.go    response shapes
  service.go      business rules beyond CRUD (slots, queue tokens, plan limits)
```

Steps: write the migration (postgres **and** sqlite) → queries in `db/queries/<public|clinic>` → `make sqlc`
→ module files → `Register` it in `internal/app/app.go` → tests in `internal/app`.

## Multi-tenancy

* `users.clinic_id` null = platform (SSS) user, set = clinic user. The token carries `clinic_id`, never a schema.
* `middleware.Tenant` loads the clinic (403 `CLINIC_SUSPENDED` if not active) and stores its schema in the context.
* Every Part C query runs inside `tenant.Tx`, which on PostgreSQL sets
  `search_path = clinic_<id>, public` for that transaction only.
* New clinic: `tenant.Provision` creates the schema and runs `db/migrations/postgres/tenant` in it.
  After adding a tenant migration: `make migrate-tenants`.
* **SQLite has no schemas**: tenant tables sit next to the public ones, so there is one shared clinic dataset.
  Good for tests and local work; isolation between clinics is only exercised on PostgreSQL.

## SQL that runs on both databases

Queries are shared, so keep them portable:

| Don't | Do |
|---|---|
| `now()` | pass the time from Go (`sqlc.arg('now')`) |
| `x::text` | `CAST(x AS TEXT)` |
| `ILIKE` | `LOWER(a) LIKE LOWER(b)` |
| `enum_col = $1` with a text param | `CAST(enum_col AS TEXT) = $1` |
| `NULLS NOT DISTINCT` | unique index on `COALESCE(col, 0)` |

Name constraints `<table>_<column>_key` / `_fkey`: `httpx.FromDB` derives the field for 409/422 from them.

## Tests

```bash
make test        # SQLite (default) — a fresh database file per test, nothing to install
make test-pg     # the same tests on PostgreSQL (make db-up first)
```

The test database is set with `TEST_DB_DRIVER` (`sqlite` | `postgres`) and `TEST_DB_URL`.
For PostgreSQL the database name must contain `test`: `public` and all `clinic_*` schemas are dropped
before each test, so packages run one at a time (`-p 1`).
