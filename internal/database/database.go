// Package database opens the configured database (PostgreSQL or SQLite) and
// runs migrations. Everything above this package talks to *sql.DB through the
// sqlc-generated stores, so the driver is a config choice.
package database

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib" // registers "pgx"
	_ "modernc.org/sqlite"             // registers "sqlite" (pure Go, no cgo)

	"hms_backend/internal/config"
)

// DB wraps the pool with the dialect it speaks.
type DB struct {
	*sql.DB
	Driver string
}

func (d *DB) IsPostgres() bool { return d.Driver == config.DriverPostgres }
func (d *DB) IsSQLite() bool   { return d.Driver == config.DriverSQLite }

// Open connects and pings the database.
func Open(ctx context.Context, c config.DB) (*DB, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	driverName, dsn := "pgx", c.URL
	if c.Driver == config.DriverSQLite {
		driverName, dsn = "sqlite", SQLiteDSN(c.URL)
	}

	pool, err := sql.Open(driverName, dsn)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", c.Driver, err)
	}
	if c.MaxOpenConns > 0 {
		pool.SetMaxOpenConns(c.MaxOpenConns)
	}
	if c.MaxIdleConns > 0 {
		pool.SetMaxIdleConns(c.MaxIdleConns)
	}
	pool.SetConnMaxIdleTime(5 * time.Minute)

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.PingContext(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping %s: %w", c.Driver, err)
	}
	return &DB{DB: pool, Driver: c.Driver}, nil
}

// SQLiteDSN turns a path or file: DSN into one with the pragmas the app relies on:
// foreign keys on, a busy timeout instead of instant "database is locked", WAL,
// and BEGIN IMMEDIATE so a write transaction takes its lock up front.
func SQLiteDSN(url string) string {
	dsn := url
	if !strings.HasPrefix(dsn, "file:") {
		dsn = "file:" + dsn
	}
	// Each default is skipped when the URL already sets it.
	defaults := []struct{ key, param string }{
		{"_pragma=foreign_keys(", "_pragma=foreign_keys(1)"},
		{"_pragma=busy_timeout(", "_pragma=busy_timeout(5000)"},
		{"_pragma=journal_mode(", "_pragma=journal_mode(WAL)"},
		{"_txlock=", "_txlock=immediate"},
		{"_time_format=", "_time_format=sqlite"},
	}
	for _, d := range defaults {
		if strings.Contains(dsn, d.key) {
			continue
		}
		sep := "?"
		if strings.Contains(dsn, "?") {
			sep = "&"
		}
		dsn += sep + d.param
	}
	return dsn
}
