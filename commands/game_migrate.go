package commands

import (
	"context"
	"errors"
	"fmt"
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
	if err := requireWorldFile(identifier, path); err != nil {
		return nil, err
	}

	world, err := gamemigrations.Open(path)
	if err != nil {
		return nil, err
	}
	tracked, err := world.Schema().HasTable(ctx, "migrations")
	if err == nil && !tracked {
		err = fmt.Errorf("game %s's world has no migration history; adopt it with game:adopt", identifier)
	}
	if err != nil {
		return nil, errors.Join(err, world.Close())
	}

	return world, nil
}

// requireWorldFile refuses a missing world, which SQLite would create, and
// anything that is not a regular file.
func requireWorldFile(identifier, path string) error {
	if info, err := os.Stat(path); err != nil {
		return fmt.Errorf("game %s has no world: %w", identifier, err)
	} else if !info.Mode().IsRegular() {
		return fmt.Errorf("game %s's world %s is not a file", identifier, path)
	}

	return nil
}
