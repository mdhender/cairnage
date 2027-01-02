// Package migrations holds the migration history of one game world. It is
// separate from the application's list, so the default migrate command never
// creates game tables and a world never receives application tables.
package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
)

var All = []db.Migration{
	{Name: "2027_01_02_040000_create_world_baseline", Run: createWorldBaseline},
}

// Open opens a dedicated pool for the world file at path, which must already
// be resolved and absolute. SQLite creates the file if it does not exist.
func Open(path string) (*db.DB, error) {
	return db.Open(db.Config{
		URL:  "sqlite://" + path,
		Name: "world",
		// Game triggers rely on both settings, which SQLite keeps per connection.
		Init: []string{"pragma foreign_keys = on", "pragma recursive_triggers = off"},
	}, sqlite.Driver)
}

// Migrate applies the pending game migrations to the world and returns how
// many ran.
func Migrate(ctx context.Context, world *db.DB) (int, error) {
	return db.Migrator{DB: world, Migrations: All}.Migrate(ctx)
}
