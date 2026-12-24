package database

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// Wipe drops everything the app owns: every clinic_<id> schema and all tables, views, types and
// functions in public, migration history included. It is one transaction, so a failure leaves the
// database as it was. The public schema itself, its grants and extensions stay.
//
// There is no undo. The caller asks for confirmation (see cmd/migrate reset).
func Wipe(ctx context.Context, d *DB) error {
	if d.IsSQLite() {
		return wipeSQLite(ctx, d)
	}
	return d.InTx(ctx, func(tx *sql.Tx) error {
		// Fail instead of waiting forever behind a running API.
		if _, err := tx.ExecContext(ctx, "SET LOCAL lock_timeout = '10s'"); err != nil {
			return err
		}
		drops, err := column(ctx, tx, postgresDrops)
		if err != nil {
			return err
		}
		return execAll(ctx, tx, drops)
	})
}

// postgresDrops lists the DROP statements in order; IF EXISTS because CASCADE may get there first.
// Objects that belong to an extension (pg_depend 'e') are not ours to drop.
const postgresDrops = `
SELECT stmt FROM (
    SELECT 1 AS step, format('DROP SCHEMA IF EXISTS %I CASCADE', nspname) AS stmt
    FROM pg_namespace WHERE nspname ~ '^clinic_[0-9]+$'
  UNION ALL
    SELECT 2, format('DROP %s IF EXISTS public.%I CASCADE',
                     CASE relkind WHEN 'v' THEN 'VIEW' WHEN 'm' THEN 'MATERIALIZED VIEW' WHEN 'S' THEN 'SEQUENCE' ELSE 'TABLE' END, relname)
    FROM pg_class c
    WHERE relnamespace = 'public'::regnamespace AND relkind IN ('r', 'p', 'v', 'm', 'S')
      AND NOT EXISTS (SELECT 1 FROM pg_depend x WHERE x.classid = 'pg_class'::regclass AND x.objid = c.oid AND x.deptype IN ('e', 'i'))
  UNION ALL
    SELECT 3, format('DROP ROUTINE IF EXISTS %s CASCADE', p.oid::regprocedure)
    FROM pg_proc p
    WHERE pronamespace = 'public'::regnamespace
      AND NOT EXISTS (SELECT 1 FROM pg_depend x WHERE x.classid = 'pg_proc'::regclass AND x.objid = p.oid AND x.deptype = 'e')
  UNION ALL
    SELECT 4, format('DROP TYPE IF EXISTS public.%I CASCADE', typname)
    FROM pg_type t
    WHERE typnamespace = 'public'::regnamespace AND typtype IN ('e', 'd')
      AND NOT EXISTS (SELECT 1 FROM pg_depend x WHERE x.classid = 'pg_type'::regclass AND x.objid = t.oid AND x.deptype = 'e')
) s ORDER BY step, stmt`

func wipeSQLite(ctx context.Context, d *DB) error {
	conn, err := d.Conn(ctx) // the pragma belongs to one connection and cannot change inside a transaction
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys = OFF"); err != nil {
		return err
	}
	defer conn.ExecContext(context.WithoutCancel(ctx), "PRAGMA foreign_keys = ON") //nolint:errcheck // connection goes back to the pool
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after commit
	drops, err := column(ctx, tx, `
SELECT 'DROP ' || UPPER(type) || ' IF EXISTS "' || REPLACE(name, '"', '""') || '"'
FROM sqlite_master WHERE type IN ('table', 'view') AND name NOT LIKE 'sqlite\_%' ESCAPE '\'
ORDER BY type DESC, name`)
	if err != nil {
		return err
	}
	if err := execAll(ctx, tx, drops); err != nil {
		return err
	}
	return tx.Commit()
}

func column(ctx context.Context, tx *sql.Tx, query string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func execAll(ctx context.Context, tx *sql.Tx, stmts []string) error {
	for _, s := range stmts {
		if _, err := tx.ExecContext(ctx, s); err != nil {
			return fmt.Errorf("%s: %w", strings.TrimSpace(s), err)
		}
	}
	return nil
}
