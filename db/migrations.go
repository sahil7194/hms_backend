// Package db holds the SQL migrations and sqlc queries.
//
//	migrations/<dialect>/public  – platform tables (one copy)
//	migrations/<dialect>/tenant  – per-clinic tables (run in every clinic schema)
//
// postgres is the source of truth and is what sqlc reads; sqlite mirrors it
// for tests and local development.
package db

import "embed"

//go:embed migrations
var Migrations embed.FS
