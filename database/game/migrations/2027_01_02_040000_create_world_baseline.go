package migrations

import (
	"context"

	"go.laravel.com/db"

	"app/internal/gameschema"
)

// createWorldBaseline installs the released baseline in the migration's own
// transaction, so the schema and its migration record commit together. The
// baseline is frozen: change the schema with a later migration.
func createWorldBaseline(ctx context.Context) error {
	_, err := db.Unprepared(ctx, gameschema.Baseline())

	return err
}
