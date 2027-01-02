package commands

import (
	"context"
	"strconv"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/db"

	gamemigrations "app/database/game/migrations"
)

// GameMigrationStatus shows one world's migration history.
type GameMigrationStatus struct{}

func (*GameMigrationStatus) Name() string { return "game:migrate:status" }
func (*GameMigrationStatus) Description() string {
	return "Show one world's migration history and pending migrations"
}

func (*GameMigrationStatus) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "GAME", Description: "The registered game to inspect", Required: true}}
}

func (*GameMigrationStatus) Run(ctx context.Context, c *console.Console) error {
	world, err := openWorld(ctx, c.Args[0])
	if err != nil {
		return err
	}
	defer world.Close()

	statuses, err := db.Migrator{DB: world, Migrations: gamemigrations.All}.Status(ctx)
	if err != nil {
		return err
	}
	rows := make([][]string, 0, len(statuses))
	for _, s := range statuses {
		batch, status := "", c.Paint(console.Warning, "pending")
		switch {
		case s.Batch > 0 && s.Registered:
			batch, status = strconv.Itoa(s.Batch), c.Paint(console.Success, "ran")
		case s.Batch > 0:
			batch, status = strconv.Itoa(s.Batch), c.Paint(console.Error, "ran, not registered")
		}
		rows = append(rows, []string{s.Name, batch, status})
	}
	c.Table([]string{"Migration", "Batch", "Status"}, rows)

	return nil
}
