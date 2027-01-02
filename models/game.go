package models

import (
	"context"
	"fmt"
	"regexp"
	"time"

	"go.laravel.com/config"
)

type Game struct {
	ID         int64     `json:"id"`
	Identifier string    `json:"identifier"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// Lowercase only, so two games never share a world on a case-insensitive filesystem...
var gameIdentifier = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func IsValidGameIdentifier(identifier string) bool {
	return len(identifier) <= 64 && gameIdentifier.MatchString(identifier)
}

// WorldPath returns the private SQLite file that holds the game's world.
func (g Game) WorldPath(ctx context.Context) (string, error) {
	if !IsValidGameIdentifier(g.Identifier) {
		return "", fmt.Errorf("invalid game identifier %q", g.Identifier)
	}

	return config.From(ctx).App.StoragePath("games", g.Identifier, "world.sqlite"), nil
}
