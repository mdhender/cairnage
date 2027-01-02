package commands

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/model"

	gamemigrations "app/database/game/migrations"
	"app/models"
)

// MigrateGame applies pending game migrations to one registered world.
type MigrateGame struct{}

func (*MigrateGame) Name() string        { return "game:migrate" }
func (*MigrateGame) Description() string { return "Apply pending game migrations to one world" }

func (*MigrateGame) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "GAME", Description: "The registered game to migrate", Required: true}}
}

func (*MigrateGame) Run(ctx context.Context, c *console.Console) error {
	world, err := openWorld(ctx, c.Args[0])
	if err != nil {
		return err
	}
	defer world.Close()

	ran, err := gamemigrations.Migrate(ctx, world)
	if err != nil {
		return err
	}
	if ran == 0 {
		c.Infof("Game %s has no pending migrations.", c.Args[0])
	} else {
		c.Successf("Applied %d migrations to game %s.", ran, c.Args[0])
	}

	return nil
}

// openWorld opens a registered game's existing world, refusing any world
// without a migration history instead of replaying the baseline over it.
func openWorld(ctx context.Context, identifier string) (*db.DB, error) {
	if !models.IsValidGameIdentifier(identifier) {
		return nil, fmt.Errorf("invalid game identifier %q", identifier)
	}
	game, err := model.Query[models.Game]().WhereEq("identifier", identifier).First(ctx)
	if db.IsNotFound(err) {
		return nil, fmt.Errorf("game %s is not registered", identifier)
	} else if err != nil {
		return nil, err
	}
	path, err := game.WorldPath(ctx)
	if err != nil {
		return nil, err
	}
	// SQLite would create a missing file.
	if info, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("game %s has no world: %w", identifier, err)
	} else if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("game %s's world %s is not a file", identifier, path)
	}

	if tracked, err := hasMigrationHistory(ctx, path); err != nil {
		return nil, err
	} else if !tracked {
		return nil, fmt.Errorf("game %s's world has no migration history", identifier)
	}

	return gamemigrations.Open(path)
}

// hasMigrationHistory reads the world without writing, since opening it for
// migrations switches its journal to WAL.
func hasMigrationHistory(ctx context.Context, path string) (bool, error) {
	conn, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro"}).String())
	if err != nil {
		return false, err
	}
	defer conn.Close()

	var tracked bool
	err = conn.QueryRowContext(ctx, `select count(*) > 0 from sqlite_schema where type = 'table' and name = 'migrations'`).Scan(&tracked)

	return tracked, err
}
