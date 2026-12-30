# HMS backend

Go API for the clinic SaaS. Contract: `requirements/api_contract_v2.md`, schema: `requirements/schema_v2.dbml`.

Stack: `net/http` (Go 1.22+ routing) · `database/sql` with **PostgreSQL** (pgx) or **SQLite** (modernc, pure Go) ·
[sqlc](https://sqlc.dev) · golang-migrate · JWT (HS256) · `log/slog`.

## Quick start

```bash
cp .env.example .env          # set JWT_SECRET (openssl rand -hex 32)
make db-up                    # PostgreSQL in docker (or set DB_DRIVER=sqlite DB_URL=hms.db)
make migrate-up && make seed        # add `make seed-demo` for the frontend demo logins
make run                      # http://localhost:8080/up
```

`make seed-demo` adds two demo clinics: Sunrise (active, with staff and patients) and Shanti (suspended).

`make db-reset` **erases the whole database** and recreates empty tables. Locally you type `yes`. On production you
type the database name and then a fixed phrase. Production means `APP_ENV` is missing or anything other than
`local` / `test` / `staging`, or the database is not on this machine. It never runs without a terminal.

## Layout

```
cmd/
  api/            HTTP server
  migrate/        up | down | status | force <v> | reset, and the same under "tenant"
  seed/           reference data (permissions, roles, plans) + demo world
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
    middleware/   Authenticate, PlatformOnly, Tenant, Subscribed, Require(perm), CORS, Recover, RequestLog
    tenant/       tenant.Tx (search_path per transaction), Provision (schema + migrations)
    router/       prefix groups + middleware on ServeMux
    perm/         permission codes (§D2)
    format/       DD-MM-YYYY, HH:mm, clinic-timezone timestamps, {id,name}
  modules/
    auth/                  A1  login, tokens, sessions, passwords
    users/ roles/          A2–A3  one service each for /… (own clinic) and /platform/… (SSS)
    platform/clinics       B1  onboarding, clinic profile
    billing/               B2–B5  plans, subscriptions, invoices, payments, webhook, expiry job
    marketing/             B6–B7  website leads, campaigns and their links
    identity/              user objects shared by the modules above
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
* `middleware.Subscribed` answers 402 `SUBSCRIPTION_EXPIRED` on Part C routes when no plan covers today. The API
  process expires ended subscriptions hourly (`billing.RunExpiry`).
* Every Part C query runs inside `tenant.Tx`, which on PostgreSQL sets
  `search_path = clinic_<id>, public` for that transaction only.
* New clinic: `tenant.Provision` creates the schema and runs `db/migrations/postgres/tenant` in it.
  After adding a tenant migration: `make tenant-up`.
* **SQLite has no schemas**: tenant tables sit next to the public ones, so there is one shared clinic dataset.
  Good for tests and local work; isolation between clinics is only exercised on PostgreSQL.

## Migrations

| Public schema | Clinic schemas | |
|---|---|---|
| `make migrate-up` | `make tenant-up [clinic=<id>]` | apply pending (default: every clinic) |
| `make migrate-status` | `make tenant-status [clinic=<id>]` | version + dirty flag |
| `make migrate-down` | `make tenant-down clinic=<id\|all>` | roll back **all** migrations |
| `make migrate-force v=<n>` | `make tenant-force v=<n> clinic=<id>` | clear dirty flag after a failed migration |

* Tenant commands go through `clinics` (not deleted, not closed) and report each clinic; one failing clinic
  doesn't stop the rest, and the command exits non-zero at the end.
* `tenant-up` creates a missing clinic schema; the others report "schema missing".
* When `status` shows `dirty: true` it prints the exact force command, with the last version that applied cleanly.
* SQLite: tenant commands act once on the shared database.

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
