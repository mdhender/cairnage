// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

// Command clean builds the Game 10 starting world from the imported snapshot
// without modifying it.
package main

import (
	"context"
	"flag"
	"fmt"
	"maps"
	"os"
	"os/signal"
	"slices"

	"github.com/mdhender/cairnage/internal/engine"
)

// The approved Batch 1 plan for Game 10: release scenario characters 93007,
// 93012 and 93018 and keep 93032 as the independent lord of estate 92113
// with its two garrison units. His travel group moves from map 1 to the
// estate's area (#174).
var game10 = engine.CleanPlan{
	Game:      10,
	Release:   []int{93007, 93012, 93018, 93032},
	KeepUnits: []int{92126, 92127},
	Relocate:  []engine.GroupArea{{Group: 93008, Map: 10, X: 22, Y: 15}},
}

func main() {
	source := flag.String("source", "", "read-only imported Game 10 snapshot")
	out := flag.String("out", "", "new private SQLite file for the starting world")
	flag.Parse()
	if flag.NArg() != 0 || *source == "" || *out == "" {
		flag.Usage()
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	r, err := engine.CleanWorld(ctx, *source, *out, game10)
	if err != nil {
		fmt.Fprintln(os.Stderr, "clean:", err)
		os.Exit(1)
	}
	fmt.Printf("Removed %d positions, %d characters, %d groups, %d soldier units, %d texts and %d equipment sets.\n",
		r.Positions, r.Characters, r.Groups, r.Units, r.Texts, r.Equipment)
	fmt.Printf("Released %d characters, moved %d out of removed groups and cleared %d building owners.\n", r.Released, r.Moved, r.Buildings)
	for _, table := range slices.Sorted(maps.Keys(r.Cleared)) {
		if n := r.Cleared[table]; n > 0 {
			fmt.Printf("cleared %s: %d\n", table, n)
		}
	}
	fmt.Printf("Wrote %s. Keep it private.\n", *out)
}
