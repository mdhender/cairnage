package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createGamesTable(ctx context.Context) error {
	return schema.Create(ctx, "games", func(table *schema.Blueprint) {
		table.ID()
		table.String("identifier").Length(64).Unique()
		table.Timestamps()
	})
}
