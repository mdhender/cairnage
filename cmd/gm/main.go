// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

// Command gm lists and completes the gamemaster tasks that special_action
// orders file. Run it between turns on the reviewed world the next turn
// starts from.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"

	"github.com/mdhender/cairnage/internal/engine"
)

func usage() {
	fmt.Fprintln(os.Stderr, `usage:
  gm -db world.db -game 10 tasks
  gm -db world.db -game 10 complete -task N -status 5|6|7 -minutes M [-text "English"] [-german "Deutsch"]`)
	flag.PrintDefaults()
	os.Exit(2)
}

func main() {
	path := flag.String("db", "", "reviewed world.db to update in place")
	game := flag.Int("game", 0, "game ID")
	flag.Usage = usage
	flag.Parse()
	if *path == "" || *game <= 0 || flag.NArg() == 0 {
		usage()
	}
	if _, err := os.Stat(*path); err != nil {
		fmt.Fprintln(os.Stderr, "gm:", err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	db, err := engine.OpenDatabase(ctx, *path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "gm:", err)
		os.Exit(1)
	}
	defer db.Close()
	switch flag.Arg(0) {
	case "tasks":
		if flag.NArg() != 1 {
			usage()
		}
		tasks, err := engine.OpenGamemasterTasks(ctx, db, *game)
		if err != nil {
			fmt.Fprintln(os.Stderr, "gm:", err)
			os.Exit(1)
		}
		for _, t := range tasks {
			fmt.Printf("Task %d | position %d | day %d | report %d\n%s\n\n", t.ID, t.Position, t.Day, t.Report, t.Text)
		}
		fmt.Printf("%d open task(s).\n", len(tasks))
	case "complete":
		f := flag.NewFlagSet("complete", flag.ExitOnError)
		task := f.Int("task", 0, "task ID from gm tasks")
		status := f.Int("status", 0, "result: 5 failed, 6 half successful, 7 successful")
		minutes := f.Float64("minutes", -1, "minutes spent")
		en := f.String("text", "", "optional English report text for the player")
		de := f.String("german", "", "optional German report text; either text serves both languages when the other is missing")
		if err := f.Parse(flag.Args()[1:]); err != nil || f.NArg() != 0 || *task <= 0 {
			usage()
		}
		if err := engine.CompleteGamemasterTask(ctx, db, *game, *task, *status, *minutes, *en, *de); err != nil {
			fmt.Fprintln(os.Stderr, "gm:", err)
			os.Exit(1)
		}
		fmt.Printf("Completed task %d. The special action finishes on the next simulated day.\n", *task)
	default:
		usage()
	}
}
