APP_NAME=hms_api
TEST_PG_URL ?= postgres://hms:hms@localhost:5432/hms_test?sslmode=disable

.PHONY: build run migrate migrate-down migrate-status migrate-force migrate-tenants seed \
        sqlc test test-pg cover lint db-up db-down clean

build:
	@mkdir -p bin
	@go build -o bin/$(APP_NAME) ./cmd/api
	@go build -o bin/migrate ./cmd/migrate

run:
	@go run ./cmd/api

# ---------- database ----------
migrate:            ## apply public migrations
	@go run ./cmd/migrate up
migrate-down:       ## roll back one public migration
	@go run ./cmd/migrate down
migrate-status:
	@go run ./cmd/migrate status
migrate-force:      ## after a failed migration: make migrate-force v=<last good version>
	@test -n "$(v)" || (echo "usage: make migrate-force v=<version>" && exit 1)
	@go run ./cmd/migrate force $(v)
migrate-tenants:    ## bring every clinic schema up to date
	@go run ./cmd/migrate tenants
seed:               ## permissions (safe to re-run)
	@go run ./cmd/seed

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
