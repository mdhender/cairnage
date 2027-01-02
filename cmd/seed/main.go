// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

// Command seed creates private Game 10 positions on a clean world copy.
package main

import (
	"context"
	"encoding/json/v2"
	"flag"
	"fmt"
	"os"
	"os/signal"

	"github.com/mdhender/cairnage/internal/engine"
)

func main() {
	source := flag.String("source", "", "read-only clean Game 10 database")
	file := flag.String("positions", "", "JSON position list")
	out := flag.String("out", "", "new private directory for world.db and move templates")
	flag.Parse()
	if flag.NArg() != 0 || *source == "" || *file == "" || *out == "" {
		flag.Usage()
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	var positions []engine.SeedPosition
	data, err := os.ReadFile(*file)
	if err == nil {
		err = json.Unmarshal(data, &positions, json.RejectUnknownMembers(true))
	}
	if err == nil {
		err = engine.SeedWorld(ctx, *source, *out, positions)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "seed:", err)
		os.Exit(1)
	}
	fmt.Printf("Created %d positions in %s. Keep the world and move templates private.\n", len(positions), *out)
}
