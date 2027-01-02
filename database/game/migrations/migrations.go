// Package migrations holds the migration history of one game world. It is
// separate from the application's list, so the default migrate command never
// creates game tables and a world never receives application tables.
package migrations

import (
	"context"
	"database/sql"
	"net/url"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	modernc "modernc.org/sqlite"
)

var All = []db.Migration{
	{Name: "2027_01_02_040000_create_world_baseline", Run: createWorldBaseline},
}

// Open opens a dedicated pool for the world file at path, which must already
// be resolved and absolute. SQLite creates the file if it does not exist.
func Open(path string) (*db.DB, error) {
	return db.Open(db.Config{URL: "sqlite://" + path, Name: "world"}, worldDriver{sqlite.Driver.(laravelSQLite)})
}

// laravelSQLite is Laravel's SQLite driver, including the commit check its
// transactions look for beyond db.Driver.
type laravelSQLite interface {
	db.Driver
	CommitRejected(err error) bool
}

// worldDriver opens worlds like Laravel's SQLite driver, but keeps SQLite's
// default rollback journal instead of switching the file to WAL. A world then
// stays one file that can be copied, opened read-only, or opened without a
// write to its header.
type worldDriver struct{ laravelSQLite }

func (worldDriver) Open(cfg db.Config) (*sql.DB, db.Dialect, error) {
	params := url.Values{}
	// Game triggers rely on both settings, which SQLite keeps per connection.
	params.Add("_pragma", "foreign_keys(1)")
	params.Add("_pragma", "recursive_triggers(0)")
	params.Add("_pragma", "busy_timeout(5000)")
	params.Set("_time_format", "sqlite")
	params.Set("_timezone", "UTC")
	params.Set("_txlock", "immediate")
	params.Set("_dqs", "0")

	connector, err := modernc.NewConnector(strings.TrimPrefix(cfg.URL, "sqlite://") + "?" + params.Encode())
	if err != nil {
		return nil, 0, err
	}
	pool := sql.OpenDB(cfg.WrapConnector(connector))
	cfg.Apply(pool)

	return pool, db.SQLite, nil
}

// Migrate applies the pending game migrations to the world and returns how
// many ran.
func Migrate(ctx context.Context, world *db.DB) (int, error) {
	return db.Migrator{DB: world, Migrations: All}.Migrate(ctx)
}
