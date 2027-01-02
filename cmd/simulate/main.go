// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

// Command simulate runs local days without modifying the input world or moves.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"

	"github.com/mdhender/cairnage/internal/engine"
)

func main() {
	source := flag.String("source", "", "read-only SQLite game database or cycle checkpoint")
	game := flag.Int("game", 0, "game ID")
	days := flag.Int("days", 1, "consecutive days to simulate")
	inbox := flag.String("inbox", "", "optional directory of local .txt moves (copied, not consumed)")
	out := flag.String("out", "", "new private directory for world.db, checkpoints and reports")
	flag.Parse()
	if flag.NArg() != 0 || *source == "" || *out == "" || *game <= 0 || *days <= 0 {
		flag.Usage()
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := engine.RunOffline(ctx, *source, *inbox, *out, *game, *days); err != nil {
		fmt.Fprintln(os.Stderr, "simulate:", err)
		os.Exit(1)
	}
	fmt.Printf("Game %d: completed %d day(s) in %s. Keep the world, moves and reports private.\n", *game, *days, *out)
}
