// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schema string

// OpenDatabase opens a game file, creating an empty file if needed. Use
// CreateSchema once for a new game. The caller owns the returned pool.
func OpenDatabase(ctx context.Context, path string) (*sql.DB, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	// A standalone PRAGMA would only affect one connection in the pool.
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(abs), RawQuery: "_pragma=foreign_keys(1)&_pragma=recursive_triggers(0)"}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// copyWorld opens a new private working copy, never the source, for writes.
func copyWorld(ctx context.Context, source, out string) (*sql.DB, error) {
	abs, err := filepath.Abs(source)
	if err != nil {
		return nil, err
	}
	input, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: filepath.ToSlash(abs), RawQuery: "mode=ro"}).String())
	if err != nil {
		return nil, err
	}
	defer input.Close()
	if err := copyDatabase(ctx, input, out); err != nil {
		return nil, fmt.Errorf("copy source: %w", err)
	}
	db, err := OpenDatabase(ctx, out)
	if err != nil {
		os.Remove(out)
	}
	return db, err
}

// CreateSchema installs the empty game model atomically. It does not replace
// existing tables, migrate data or invent lookup rows for legacy zero IDs.
func CreateSchema(ctx context.Context, db *sql.DB) error {
	return CreateSnapshot(ctx, db, nil)
}

// CreateSnapshot loads historical rows between table and trigger creation.
// The load runs with deferred foreign keys, so cycles need no dummy records.
// Returning an error rolls back both data and schema.
func CreateSnapshot(ctx context.Context, db *sql.DB, load func(*sql.Tx) error) error {
	boundary := strings.Index(schema, "-- Snapshot boundary:")
	if boundary < 0 {
		return fmt.Errorf("missing schema snapshot boundary")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var enabled bool
	if err := tx.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&enabled); err != nil {
		return err
	}
	if !enabled {
		return fmt.Errorf("creating game schema requires SQLite foreign keys")
	}
	if _, err := tx.ExecContext(ctx, schema[:boundary]); err != nil {
		return fmt.Errorf("create game schema: %w", err)
	}
	if load != nil {
		if _, err := tx.ExecContext(ctx, "PRAGMA defer_foreign_keys=ON"); err != nil {
			return err
		}
		if err := load(tx); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, schema[boundary:]); err != nil {
		return fmt.Errorf("install game triggers: %w", err)
	}
	return tx.Commit()
}
