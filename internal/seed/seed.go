// Package seed writes reference data shared by every environment.
package seed

import (
	"context"
	"database/sql"
	"time"

	"hms_backend/internal/core/perm"
	"hms_backend/internal/database"
	"hms_backend/internal/store/publicdb"
)

// Permissions upserts every code from internal/core/perm in one transaction.
func Permissions(ctx context.Context, db *database.DB, now time.Time) (int, error) {
	all := perm.All()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback() //nolint:errcheck
	q := publicdb.New(tx)
	for _, p := range all {
		err := q.UpsertPermission(ctx, publicdb.UpsertPermissionParams{
			Code:        p.Code,
			Module:      p.Module,
			Scope:       publicdb.PermissionScope(p.Scope),
			Description: sql.NullString{},
			Now:         now,
		})
		if err != nil {
			return 0, err
		}
	}
	return len(all), tx.Commit()
}
