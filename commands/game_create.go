package commands

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/model"

	gamemigrations "app/database/game/migrations"
	"app/models"
)

// CreateGame creates and registers a world with an empty, migrated schema.
type CreateGame struct{}

func (*CreateGame) Name() string { return "game:create" }
func (*CreateGame) Description() string {
	return "Create and register a game world with an empty schema"
}

func (*CreateGame) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "GAME", Description: "The new game's identifier", Required: true}}
}

func (*CreateGame) Run(ctx context.Context, c *console.Console) error {
	game := models.Game{Identifier: c.Args[0]}
	path, err := game.WorldPath(ctx)
	if err != nil {
		return err
	}
	if _, err := model.Query[models.Game]().WhereEq("identifier", game.Identifier).First(ctx); err == nil {
		return fmt.Errorf("game %s is already registered", game.Identifier)
	} else if !db.IsNotFound(err) {
		return err
	}

	// Claiming the game's directory exclusively keeps us from opening, and so
	// overwriting, any file already there.
	dir := filepath.Dir(path)
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0o700); errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("%s already exists; move it aside to create game %s", dir, game.Identifier)
	} else if err != nil {
		return err
	}

	ran, err := createWorld(ctx, path)
	if err == nil {
		err = model.Create(ctx, &game)
	}
	if err != nil {
		return errors.Join(err, os.RemoveAll(dir))
	}

	c.Successf("Created game %s with %d migrations at %s.", game.Identifier, ran, path)
	c.Warn("The world has no lookup data or positions yet and cannot run a turn.")

	return nil
}

func createWorld(ctx context.Context, path string) (int, error) {
	world, err := gamemigrations.Open(path)
	if err != nil {
		return 0, err
	}
	ran, err := gamemigrations.Migrate(ctx, world)

	return ran, errors.Join(err, world.Close())
}
