// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

// Package gameschema embeds the generated SQLite baseline for one game world.
// It depends only on the standard library, so the engine, the historical
// importer and game migrations can share the same SQL.
package gameschema

import (
	_ "embed"
	"strings"
)

//go:embed schema.sql
var baseline string

// boundary separates tables and indexes from the write triggers.
var boundary = func() int {
	i := strings.Index(baseline, "-- Snapshot boundary:")
	if i < 0 {
		panic("gameschema: missing snapshot boundary")
	}
	return i
}()

// Baseline returns the complete schema: tables, indexes and triggers.
func Baseline() string {
	return baseline
}

// Split returns the baseline in two parts at the snapshot boundary.
// Executing tables, then triggers, produces the same schema as Baseline.
// A historical import loads rows between the two, so game triggers do not
// fire on imported state.
func Split() (tables, triggers string) {
	return baseline[:boundary], baseline[boundary:]
}
