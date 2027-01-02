// Package migrations holds the migration history of one game world. It is
// separate from the application's list, so the default migrate command never
// creates game tables and a world never receives application tables.
package migrations

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	modernc "modernc.org/sqlite"

	"app/internal/gameschema"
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

// Adopt gives history to a world that the historical importer or the engine
// created with the baseline but no migration history. It records the baseline
// as applied without running its DDL, then applies the pending migrations, and
// returns how many it recorded or ran. A world that already has the baseline
// in its history is only migrated.
//
// Before writing anything, Adopt rejects a world whose schema differs from the
// baseline or that fails SQLite's integrity or foreign key checks.
func Adopt(ctx context.Context, world *db.DB) (int, error) {
	want, err := baselineDefinitions(ctx)
	if err != nil {
		return 0, err
	}
	matches := func(conn *db.DB) error {
		got, err := definitions(ctx, conn)
		if err != nil {
			return err
		}
		if diff := difference(got, want); diff != "" {
			return fmt.Errorf("the world's schema differs from the game baseline: %s", diff)
		}
		return nil
	}

	tracked, err := world.Schema().HasTable(ctx, "migrations")
	if err != nil {
		return 0, err
	}
	if !tracked {
		if err := matches(world); err != nil {
			return 0, err
		}
		if err := checkIntegrity(ctx, world); err != nil {
			return 0, err
		}
	}

	// The check runs again under the write lock that records the baseline, so
	// nothing can change the schema between the check and the record.
	adopted := slices.Clone(All)
	adopted[0].Run = func(ctx context.Context) error { return matches(db.From(ctx)) }

	return db.Migrator{DB: world, Migrations: adopted}.Migrate(ctx)
}

// definitions maps each game schema object, by type and name, to its SQL,
// leaving out SQLite internals and Laravel's migration history.
func definitions(ctx context.Context, conn interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}) (map[string]string, error) {
	rows, err := conn.QueryContext(ctx, `select type, name, tbl_name, coalesce(sql, '') from sqlite_schema
		where name not like 'sqlite\_%' escape '\' and tbl_name <> 'migrations'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	defs := map[string]string{}
	for rows.Next() {
		var typ, name, table, def string
		if err := rows.Scan(&typ, &name, &table, &def); err != nil {
			return nil, err
		}
		defs[typ+" "+name] = table + "\n" + def
	}

	return defs, rows.Err()
}

// baselineDefinitions installs the baseline in a private in-memory database
// and lists its objects.
func baselineDefinitions(ctx context.Context) (map[string]string, error) {
	memory, err := sql.Open("sqlite", "file::memory:")
	if err != nil {
		return nil, err
	}
	defer memory.Close()
	memory.SetMaxOpenConns(1)
	if _, err := memory.ExecContext(ctx, gameschema.Baseline()); err != nil {
		return nil, err
	}

	return definitions(ctx, memory)
}

// difference describes the first object, in name order, where got and want
// differ, or returns "" when they match.
func difference(got, want map[string]string) string {
	for _, object := range slices.Sorted(maps.Keys(want)) {
		if def, ok := got[object]; !ok {
			return object + " is missing"
		} else if def != want[object] {
			return object + " has a different definition"
		}
	}
	for _, object := range slices.Sorted(maps.Keys(got)) {
		if _, ok := want[object]; !ok {
			return object + " is not in the baseline"
		}
	}

	return ""
}

func checkIntegrity(ctx context.Context, world *db.DB) error {
	var integrity string
	if err := world.QueryRowContext(ctx, `pragma integrity_check(1)`).Scan(&integrity); err != nil {
		return err
	}
	if integrity != "ok" {
		return fmt.Errorf("the world fails SQLite's integrity check: %s", integrity)
	}
	var violations int
	if err := world.QueryRowContext(ctx, `select count(*) from pragma_foreign_key_check`).Scan(&violations); err != nil {
		return err
	}
	if violations > 0 {
		return fmt.Errorf("the world has %d foreign key violations", violations)
	}

	return nil
}
