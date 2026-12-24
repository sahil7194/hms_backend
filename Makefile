APP_NAME=hms_api
TEST_PG_URL ?= postgres://hms:hms@localhost:5432/hms_test?sslmode=disable

.PHONY: build run migrate-up migrate-down migrate-status migrate-force \
        tenant-up tenant-status tenant-down tenant-force seed seed-demo db-reset \
        sqlc test test-pg cover lint db-up db-down clean

build:
	@mkdir -p bin
	@go build -o bin/$(APP_NAME) ./cmd/api
	@go build -o bin/migrate ./cmd/migrate

run:
	@go run ./cmd/api

# ---------- database: public schema ----------
migrate-up:         ## apply public migrations
	@go run ./cmd/migrate up
migrate-down:       ## roll back ALL public migrations
	@go run ./cmd/migrate down
migrate-status:     ## version + dirty flag (prints the force command when dirty)
	@go run ./cmd/migrate status
migrate-force:      ## after a failed migration: make migrate-force v=<last good version>
	@test -n "$(v)" || (echo "usage: make migrate-force v=<version>" && exit 1)
	@go run ./cmd/migrate force $(v)

# ---------- database: clinic (tenant) schemas ----------
# clinic=<id> for one clinic; default all (down needs it spelled out).
tenant-up:          ## make tenant-up [clinic=<id>]
	@go run ./cmd/migrate tenant up $(or $(clinic),all)
tenant-status:      ## make tenant-status [clinic=<id>]
	@go run ./cmd/migrate tenant status $(or $(clinic),all)
tenant-down:        ## make tenant-down clinic=<id|all>  (rolls back ALL tenant migrations)
	@test -n "$(clinic)" || (echo "usage: make tenant-down clinic=<id|all>" && exit 1)
	@go run ./cmd/migrate tenant down $(clinic)
tenant-force:       ## make tenant-force v=<version> clinic=<id>
	@test -n "$(v)" -a -n "$(clinic)" || (echo "usage: make tenant-force v=<version> clinic=<id>" && exit 1)
	@go run ./cmd/migrate tenant force $(v) $(clinic)

seed:               ## permissions, platform roles, plans (safe to re-run)
	@go run ./cmd/seed

seed-demo:          ## reference data + frontend mock clinics/users/billing (adds what is missing)
	@go run ./cmd/seed demo

db-reset:           ## ERASE the whole database and recreate empty tables (asks; twice on production)
	@go run ./cmd/migrate reset

sqlc:               ## regenerate internal/store from db/queries
	@sqlc generate

db-up:              ## local PostgreSQL in docker (hms + hms_test)
	@docker compose up -d postgres
db-down:
	@docker compose down

# ---------- tests ----------
test:               ## SQLite, no setup needed
	@go test ./...

test-pg:            ## same tests on PostgreSQL (database name must contain "test")
	@TEST_DB_DRIVER=postgres TEST_DB_URL="$(TEST_PG_URL)" go test -p 1 -count=1 ./...

cover:
	@go test -coverprofile=coverage.out ./... && go tool cover -func=coverage.out | tail -1

lint:
	@gofmt -l . | (! grep .) || (echo "run gofmt -w ." && exit 1)
	@go vet ./...

clean:
	@rm -rf bin coverage.out
