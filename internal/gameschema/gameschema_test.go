// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package gameschema_test

import (
	"database/sql"
	"slices"
	"strings"
	"testing"

	"github.com/mdhender/cairnage/internal/gameschema"
	_ "modernc.org/sqlite"
)

// definitions installs each script in a fresh database and lists its objects.
func definitions(t *testing.T, scripts ...string) []string {
	t.Helper()
	db, err := sql.Open("sqlite", "file::memory:?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	for _, script := range scripts {
		if _, err := db.Exec(script); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := db.Query(`SELECT type, name, coalesce(sql, '') FROM sqlite_schema
		WHERE name NOT LIKE 'sqlite\_%' ESCAPE '\' ORDER BY type, name`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var defs []string
	for rows.Next() {
		var typ, name, def string
		if err := rows.Scan(&typ, &name, &def); err != nil {
			t.Fatal(err)
		}
		defs = append(defs, typ+"\t"+name+"\t"+def)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return defs
}

func TestSplitMatchesBaseline(t *testing.T) {
	tables, triggers := gameschema.Split()
	if tables+triggers != gameschema.Baseline() {
		t.Fatal("split does not partition the baseline")
	}
	if strings.Contains(tables, "CREATE TRIGGER") {
		t.Fatal("a trigger precedes the snapshot boundary")
	}
	if strings.Contains(triggers, "CREATE TABLE") || strings.Contains(triggers, "CREATE INDEX") {
		t.Fatal("a table or index follows the snapshot boundary")
	}
	whole := definitions(t, gameschema.Baseline())
	if parts := definitions(t, tables, triggers); !slices.Equal(whole, parts) {
		t.Fatal("split installation differs from the complete baseline")
	}
	counts := map[string]int{}
	for _, def := range whole {
		counts[def[:strings.IndexByte(def, '\t')]]++
	}
	if counts["table"] != 564 || counts["trigger"] != 1339 {
		t.Fatalf("want 564 tables and 1339 triggers, got %v", counts)
	}
}
