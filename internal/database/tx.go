package database

import (
	"context"
	"database/sql"
)

// InTx runs fn in a transaction and commits when it returns nil.
// Inside fn use only queries bound to tx: on SQLite another connection would wait for its lock.
func (d *DB) InTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after commit
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}
