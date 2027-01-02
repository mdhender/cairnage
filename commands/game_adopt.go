package commands

import (
	"context"
	"errors"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/model"

	gamemigrations "app/database/game/migrations"
	"app/models"
)

// AdoptGame gives an existing world without migration history, such as one
// the historical importer made, that history and registers its game.
type AdoptGame struct{}

func (*AdoptGame) Name() string { return "game:adopt" }
func (*AdoptGame) Description() string {
	return "Verify and register an existing world without migration history"
}

func (*AdoptGame) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "GAME", Description: "The game whose storage/games/<game>/world.sqlite to adopt", Required: true}}
}

func (*AdoptGame) Run(ctx context.Context, c *console.Console) error {
	game := models.Game{Identifier: c.Args[0]}
	path, err := game.WorldPath(ctx)
	if err != nil {
		return err
	}
	registered, err := model.Query[models.Game]().WhereEq("identifier", game.Identifier).Exists(ctx)
	if err != nil {
		return err
	}
	if err := requireWorldFile(game.Identifier, path); err != nil {
		return err
	}

	world, err := gamemigrations.Open(path)
	if err != nil {
		return err
	}
	ran, err := gamemigrations.Adopt(ctx, world)
	if err = errors.Join(err, world.Close()); err != nil {
		return err
	}
	if ran == 0 {
		c.Infof("Game %s already has migration history and no pending migrations.", game.Identifier)
	} else {
		c.Successf("Adopted game %s and recorded %d migrations.", game.Identifier, ran)
	}
	if !registered {
		if err := model.Create(ctx, &game); err != nil {
			return err
		}
		c.Successf("Registered game %s.", game.Identifier)
	}

	return nil
}
